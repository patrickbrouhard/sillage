import { createPortal } from 'react-dom'
import { useEffect, useMemo, useState } from 'react'
import { Link, useLocation, useSearchParams } from 'react-router'
import { errorMessage } from './api'
import { libraryDeletionState } from './deletionHistory'
import { DeletionNotice } from './DeletionNotice'
import { LibraryFilters } from './LibraryFilters'
import { LibraryCombobox } from './LibraryCombobox'
import { browseLibrary, listLibraryPublishers } from './libraryApi'
import type { LibraryPage, LibraryPublisher } from './libraryApi'
import { catalogID, libraryID } from './libraryID'
import { useLibraryHistory } from './libraryHistory'
import { useTagCatalog } from './useTagCatalog'
import { VideoCard } from './VideoCard'

const sortOptions = [
  ['newest', 'Ajout le plus récent'],
  ['oldest', 'Ajout le plus ancien'],
  ['title_asc', 'Titre de A à Z'],
  ['title_desc', 'Titre de Z à A'],
  ['duration_asc', 'Durée croissante'],
  ['duration_desc', 'Durée décroissante'],
] as const

const presenceFilters = [
  ['has_media', 'Média local'],
  ['has_transcript', 'Transcription'],
  ['has_note', 'Note'],
] as const

const filterKeys = ['tag_id', 'publisher_id', ...presenceFilters.map(([key]) => key)]
const libraryKeys = [...filterKeys, 'sort', 'page']
const maxTags = 32

type LibraryState =
  | { status: 'loading' }
  | { status: 'ready'; page: LibraryPage }
  | { status: 'error'; message: string }

function publisherLabel(publisher: LibraryPublisher | undefined, id: string) {
  if (!publisher) return 'Compte de publication n° ' + id
  return publisher.name ?? ('Compte sans nom · ' + publisher.external_id)
}

/** Garde le catalogue des publishers indépendant de la grille et des tags. */
function useLibraryPublishers() {
  const [values, setValues] = useState<LibraryPublisher[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    const controller = new AbortController()
    setLoading(true)
    setError('')
    void listLibraryPublishers(controller.signal).then(result => {
      if (!controller.signal.aborted) setValues(result)
    }, reason => {
      if (!controller.signal.aborted) setError(errorMessage(reason))
    }).finally(() => {
      if (!controller.signal.aborted) setLoading(false)
    })
    return () => controller.abort()
  }, [attempt])
  return { values, loading, error, refresh: () => setAttempt(value => value + 1) }
}

/** Charge la page URL et maintient les contrôles pendant les lectures asynchrones. */
export function Library({ actionsHost }: { actionsHost: HTMLDivElement | null }) {
  const location = useLocation()
  const [params, setParams] = useSearchParams()
  const query = new URLSearchParams([...params].filter(([key]) => libraryKeys.includes(key))).toString()
  const rawTagKey = JSON.stringify(params.getAll('tag_id'))
  const rawTagIDs = useMemo(() => JSON.parse(rawTagKey) as string[], [rawTagKey])
  const tagsSelected = useMemo(() => new Set(rawTagIDs.map(value => libraryID(value) ?? value)), [rawTagIDs])
  const tagIDs = [...tagsSelected]
  const publisherValue = params.get('publisher_id')
  const publisherID = publisherValue === null ? null : libraryID(publisherValue)
  const publisherSelected = useMemo(() => new Set(publisherID === null ? [] : [publisherID]), [publisherID])
  const tagLimit = tagIDs.length >= maxTags || rawTagIDs.length > maxTags
  const catalog = useTagCatalog()
  const publishers = useLibraryPublishers()
  const [attempt, setAttempt] = useState(0)
  const [result, setResult] = useState<{ query: string; state: LibraryState }>()
  const state: LibraryState = result?.query === query ? result.state : { status: 'loading' }
  const page = state.status === 'ready' ? state.page : undefined

  const activeTagOptions = useMemo(() =>
    catalog.tags.filter(tag => catalogID(tag.id) !== null).map(tag => ({ id: tag.id, label: tag.name })), [catalog.tags])
  const publisherOptions = useMemo(() => publishers.values.filter(publisher => catalogID(publisher.id) !== null).map(publisher => ({
    id: publisher.id,
    label: publisherLabel(publisher, String(publisher.id)),
    detail: publisher.provider + ' · ' + publisher.external_id,
  })), [publishers.values])
  const criteria: { key: string; value?: string; label: string }[] = [
    ...tagIDs.map(value => ({
      key: 'tag_id', value, label: catalog.tags.find(tag => catalogID(tag.id) === value)?.name ?? ('Tag n° ' + value),
    })),
    ...(params.has('publisher_id') ? [{
      key: 'publisher_id', label: publisherLabel(publishers.values.find(p => publisherID !== null && catalogID(p.id) === publisherID), publisherID ?? publisherValue ?? ''),
    }] : []),
    ...presenceFilters.filter(([key]) => params.has(key)).map(([key, label]) => ({
      key, label: params.get(key) === 'true' ? 'Avec ' + label.toLocaleLowerCase('fr')
        : params.get(key) === 'false' ? 'Sans ' + label.toLocaleLowerCase('fr') : label,
    })),
  ]

  useEffect(() => {
    const controller = new AbortController()
    void browseLibrary(query, controller.signal).then(
      page => {
        if (!controller.signal.aborted) setResult({ query, state: { status: 'ready', page } })
      },
      error => {
        if (!controller.signal.aborted) setResult({ query, state: { status: 'error', message: errorMessage(error) } })
      },
    )
    return () => controller.abort()
  }, [attempt, query])

  function update(change: (next: URLSearchParams) => void) {
    // Une seconde interaction peut arriver avant le rendu du changement précédent.
    if (window.location.pathname !== location.pathname) return
    const current = new URLSearchParams(window.location.search)
    const next = new URLSearchParams(current)
    next.delete('page')
    change(next)
    if (next.toString() !== current.toString()) setParams(next)
  }

  /** Canonicalise la sélection avant d'ajouter un critère à une URL fournie manuellement. */
  function addTag(value: string) {
    update(next => {
      const raw = next.getAll('tag_id')
      const distinct = new Set(raw.map(id => libraryID(id) ?? id))
      if (raw.length > maxTags || distinct.size >= maxTags || distinct.has(value)) return
      if (raw.length !== distinct.size) {
        next.delete('tag_id')
        distinct.forEach(id => next.append('tag_id', id))
      }
      next.append('tag_id', value)
    })
  }

  function setCriterion(key: string, value: string) {
    update(next => {
      if (value) next.set(key, value)
      else next.delete(key)
    })
  }

  function pageURL(number: number) {
    const next = new URLSearchParams(params)
    if (number === 1) next.delete('page')
    else next.set('page', String(number))
    return { pathname: '/', search: next.toString() }
  }

  const deletion = libraryDeletionState(location)
  const deletionEntry = deletion?.libraryDeletionEntry ?? (deletion?.videoDeletion ? location.key : undefined)
  const originKey = deletion?.libraryRestoreKey
  const lastPage = page ? Math.max(1, Math.ceil(page.total / page.page_size)) : 1
  const relocate = Boolean(deletionEntry && page && page.page > lastPage)
  useEffect(() => {
    if (relocate && history.state?.key === location.key) {
      // Relire le reçu après la consommation éventuelle du succès par la notification.
      setParams(pageURL(lastPage).search, {
        replace: true,
        state: { ...libraryDeletionState(location), libraryDeletionEntry: deletionEntry },
      })
    }
  }, [relocate, lastPage, location.key, deletionEntry])

  useLibraryHistory(location.key, Boolean(page && !relocate), originKey)

  return (
    <>
      {/* Seul le repositionnement automatique conserve la même notification. */}
      {deletionEntry && <DeletionNotice key={deletionEntry} />}
      <title>Bibliothèque · Sillage</title>
      <h1 className="sr-only">Bibliothèque</h1>
      {actionsHost && createPortal(<>
        <LibraryFilters count={criteria.length}>
          <LibraryCombobox label="Filtrer par tag" placeholder="Rechercher un tag…"
            options={activeTagOptions} excluded={tagsSelected} disabled={tagLimit}
            onSelect={addTag} />
          {tagLimit && <p className="muted">Limite de 32 tags sélectionnés.</p>}
          {catalog.loading && <p className="muted">Chargement des tags…</p>}
          {catalog.error && <div role="alert" className="notice error">
            <p>{catalog.error}</p>
            <button type="button" className="button" onClick={catalog.refresh}>Réessayer les tags</button>
          </div>}
          <LibraryCombobox label="Filtrer par compte de publication" placeholder="Nom ou identifiant externe…"
            options={publisherOptions} excluded={publisherSelected}
            onSelect={value => setCriterion('publisher_id', value)} />
          {publishers.loading && <p className="muted">Chargement des comptes de publication…</p>}
          {publishers.error && <div role="alert" className="notice error">
            <p>{publishers.error}</p>
            <button type="button" className="button" onClick={publishers.refresh}>Réessayer les comptes de publication</button>
          </div>}
          <div className="library-presence">
            {presenceFilters.map(([key, label]) => <label key={key}>{label}
              <select value={params.get(key) ?? ''} onChange={event => setCriterion(key, event.target.value)}>
                <option value="">Tous</option>
                <option value="true">Avec</option>
                <option value="false">Sans</option>
              </select>
            </label>)}
          </div>
          {criteria.length > 0 && <button className="button" onClick={event => {
            event.currentTarget.closest('.library-filter')?.querySelector('input')?.focus({ preventScroll: true })
            update(next => filterKeys.forEach(key => next.delete(key)))
          }}>Réinitialiser</button>}
        </LibraryFilters>
        <Link className="button primary library-add" to="/videos/new" aria-label="Ajouter une vidéo">
          <span className="library-add-label">Ajouter une vidéo</span><span className="library-add-symbol" aria-hidden="true">+</span>
        </Link>
      </>, actionsHost)}
      <div className="library-summary">
        {page && <p className="library-count" role="status">{page.total} vidéo{page.total > 1 ? 's' : ''}</p>}
        <label className="library-sort">Trier par
          <select value={params.get('sort') ?? 'newest'} onChange={event =>
            setCriterion('sort', event.target.value === 'newest' ? '' : event.target.value)}>
            {sortOptions.map(([value, label]) => <option key={value} value={value}>{label}</option>)}
          </select>
        </label>
        {criteria.map(({ key, value, label }) => <div className="active-filter" key={key + ':' + (value ?? '')}>
          <span>{key === 'tag_id' ? 'Tag : ' : ''}<strong>{label}</strong></span>
          <button type="button" aria-label={key === 'tag_id' ? 'Retirer le filtre de tag : ' + label : 'Retirer le filtre : ' + label}
            onClick={() => {
              actionsHost?.querySelector<HTMLButtonElement>('.library-filter-trigger')?.focus({ preventScroll: true })
              update(next => {
                if (value === undefined) next.delete(key)
                else {
                  // Les variantes décimales d'un même tag constituent un seul critère.
                  for (const raw of next.getAll(key)) {
                    if ((libraryID(raw) ?? raw) === value) next.delete(key, raw)
                  }
                }
              })
            }}>
            <span aria-hidden="true"><svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor"
              strokeWidth="1.7" strokeLinecap="round" aria-hidden="true"><path d="m6 6 12 12 M6 18 18 6" /></svg></span>
          </button>
        </div>)}
      </div>
      {(state.status === 'loading' || relocate) && <div className="state-panel" role="status">Chargement de la bibliothèque…</div>}
      {state.status === 'error' && <div className="state-panel error" role="alert">
        <h2>La bibliothèque n’a pas pu être chargée</h2>
        <p>{state.message}</p>
        <button className="button" onClick={() => {
          setResult(undefined)
          setAttempt(value => value + 1)
        }}>Réessayer</button>
      </div>}
      {page && !relocate && <>
        {page.items.length ? <div className="video-grid">
          {page.items.map(video => <VideoCard key={video.id} video={video} publisherID={publisherID}
            origin={{ search: location.search, key: location.key }} />)}
        </div> : <div className="state-panel">
          <h2>{page.total ? 'Aucune vidéo sur cette page' :
            criteria.length === 1 && tagIDs.length === 1 ? 'Aucune vidéo pour ce tag' :
              criteria.length ? 'Aucune vidéo pour ces filtres' : 'Votre bibliothèque est encore vide'}</h2>
          {page.page > lastPage && <Link className="button" to={pageURL(lastPage)}>Voir la dernière page</Link>}
        </div>}
        {lastPage > 1 && page.page <= lastPage && <nav className="library-pages" aria-label="Pagination de la bibliothèque">
          {page.page > 1 && <Link className="button" to={pageURL(page.page - 1)} rel="prev">Précédente</Link>}
          <span>Page {page.page} sur {lastPage}</span>
          {page.has_more && <Link className="button" to={pageURL(page.page + 1)} rel="next">Suivante</Link>}
        </nav>}
      </>}
      {/* Le dégagement reste attaché à l'entrée, y compris après expiration du message. */}
      {deletionEntry && <div className="library-deletion-clearance" aria-hidden="true" />}
    </>
  )
}
