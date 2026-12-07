import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import type { Ref } from 'react'
import { errorMessage, refreshChapters } from './api'
import type { VideoSource } from './api'
import { chapterList, chapterReference, chapterTitle } from './chapterMarkdown'
import { Icon, IconButton } from './IconButton'
import { formatDuration } from './videoPresentation'

/** Conserve le dernier résultat publié pour cette source, même lorsque le popover est fermé. */
export function PlayerChapters({ open, id, container, videoID, source, reading, readTime, navigate, insert, close }: {
  open: boolean
  id: string
  container: Ref<HTMLDivElement>
  videoID: number
  source: VideoSource
  reading: boolean
  readTime: () => number | null
  navigate: (startMs: number) => string
  insert: (markdown: string, block: boolean) => void
  close: (restoreFocus: boolean) => void
}) {
  const [result, setResult] = useState({
    chapter_status: source.chapter_status ?? 'unchecked',
    chapters: source.chapters ?? [],
  })
  const [busy, setBusy] = useState(false)
  const [refreshError, setRefreshError] = useState('')
  const [actionError, setActionError] = useState('')
  const [position, setPosition] = useState<number | null>(null)
  const request = useRef<AbortController | null>(null)
  const searchButton = useRef<HTMLButtonElement>(null)
  const refreshButton = useRef<HTMLButtonElement>(null)
  const restoreSearchFocus = useRef(false)
  useEffect(() => () => request.current?.abort(), [])

  useEffect(() => {
    if (!open) {
      setActionError('')
      setPosition(null)
      return
    }
    // Interroge la même position admissible que les commandes temporelles, même en pause.
    const sample = () => setPosition(readTime())
    sample()
    const timer = window.setInterval(sample, 150)
    return () => window.clearInterval(timer)
  }, [open, readTime])

  useLayoutEffect(() => {
    if (restoreSearchFocus.current && open && document.activeElement === document.body) {
      // Le bouton de recherche a disparu à la publication. Le remplacement
      // ne reprend pas un focus déjà déplacé vers une autre commande.
      refreshButton.current?.focus({ preventScroll: true })
    }
    restoreSearchFocus.current = false
  }, [open, result])

  async function refresh() {
    if (request.current) return
    const controller = new AbortController()
    request.current = controller
    setBusy(true)
    setRefreshError('')
    try {
      const next = await refreshChapters(videoID, source.id, controller.signal)
      if (!controller.signal.aborted) {
        restoreSearchFocus.current = searchButton.current === document.activeElement
        setResult(next)
      }
    } catch (error) {
      if (!controller.signal.aborted) setRefreshError(errorMessage(error))
    } finally {
      if (!controller.signal.aborted) {
        request.current = null
        setBusy(false)
      }
    }
  }

  function insertMarkdown(build: () => string, block: boolean) {
    try {
      insert(build(), block)
      close(false)
    } catch (error) {
      setActionError(errorMessage(error))
    }
  }

  if (!open) return null
  const { chapters, chapter_status: status } = result
  return <div ref={container} id={id} role="dialog" aria-label="Chapitres" tabIndex={-1}
    className="player-information player-chapters">
    <header className="chapters-header">
      <h2>Chapitres</h2>
      {status !== 'unchecked' && <span role="status">{chapters.length} {chapters.length === 1 ? 'chapitre' : 'chapitres'}</span>}
      <IconButton ref={refreshButton} icon="refresh" label="Actualiser les chapitres" aria-disabled={busy} onClick={() => void refresh()} />
      <IconButton icon="clear" label="Fermer les chapitres" onClick={() => close(true)} />
    </header>
    {busy && <p role="status">Recherche des chapitres en cours…</p>}
    {refreshError && <p role="alert">{refreshError}</p>}
    {actionError && <p role="alert">{actionError}</p>}
    {status === 'unchecked' && <button ref={searchButton} className="button chapters-search" type="button" aria-disabled={busy} onClick={() => void refresh()}>
      Rechercher les chapitres
    </button>}
    {status === 'none' && <p>Aucun chapitre fourni</p>}
    {status === 'available' && <>
      <ol className="chapters-list">
        {chapters.map((chapter, index) => {
          const active = position !== null && position >= chapter.start_ms &&
            (chapter.end_ms === null || position < chapter.end_ms)
          const title = chapterTitle(chapter, index)
          return <li key={chapter.start_ms}>
            <button type="button" className="button chapter-navigate" aria-current={active || undefined}
              onClick={event => {
                event.currentTarget.focus({ preventScroll: true })
                setActionError(navigate(chapter.start_ms))
              }}>
              <span className="chapter-time">{formatDuration(chapter.start_ms)}</span>
              <span>{title}</span>
            </button>
            {!reading && <IconButton icon="clock-plus" className="chapter-insert"
              label={'Insérer ' + title + ' à ' + formatDuration(chapter.start_ms) + ' dans la note'}
              onClick={() => insertMarkdown(() => chapterReference(videoID, source.id, chapter, index), false)} />}
          </li>
        })}
      </ol>
      {!reading && <button className="button chapters-insert-all" type="button"
        onClick={() => insertMarkdown(() => chapterList(videoID, source.id, chapters), true)}>
        <Icon name="list-plus" /> Insérer tous les chapitres dans la note
      </button>}
    </>}
  </div>
}
