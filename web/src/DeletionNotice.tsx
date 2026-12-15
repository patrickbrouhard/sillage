import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { useLocation } from 'react-router'
import { deleteVideo } from './deletionApi'
import { libraryDeletionState } from './deletionHistory'
import type { DeletionState } from './deletionHistory'

type Visit = { key: string; entry: string; retrying: boolean }

/** Un remplacement explicite de page conserve la visite et son opération. */
function continuesVisit(visit: Visit, key: string, state: DeletionState | undefined) {
  return visit.entry === (state?.libraryDeletionEntry ?? key) &&
    (visit.key === key || visit.key === state?.libraryDeletionPreviousKey)
}

/** Affiche le résultat au retour et attache chaque réessai à sa visite et à sa vidéo. */
export function DeletionNotice() {
  const location = useLocation()
  const state = libraryDeletionState(location)
  const entry = state?.libraryDeletionEntry ?? location.key
  const deletion = state?.videoDeletion
  const [flash, setFlash] = useState<{ entry: string }>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const visit = useRef<Visit | null>(null)
  const retryButton = useRef<HTMLButtonElement>(null)

  useLayoutEffect(() => {
    function leave() {
      // Un aller-retour invalide la visite même si le navigateur réutilise la clé.
      visit.current = null
      setBusy(false)
      setError('')
      setFlash(undefined)
    }
    window.addEventListener('popstate', leave, true)
    return () => {
      window.removeEventListener('popstate', leave, true)
      visit.current = null
    }
  }, [])

  useLayoutEffect(() => {
    if (visit.current && continuesVisit(visit.current, location.key, state)) {
      visit.current.key = location.key
      return
    }
    visit.current = { key: location.key, entry, retrying: false }
    setBusy(false)
    setError('')
    setFlash(undefined)
  }, [location.key, entry, state?.libraryDeletionPreviousKey])

  /** Relit l'entrée native, y compris si React n'a pas encore rendu le remplacement. */
  function activeState(current: Visit, id: number): DeletionState | undefined {
    const native = history.state
    const receipt: DeletionState | undefined = native?.usr
    if (visit.current === current && continuesVisit(current, native?.key, receipt) &&
      receipt?.videoDeletion?.id === id) return receipt
  }

  function complete(current: Visit, id: number) {
    const receipt = activeState(current, id)
    if (!receipt) return
    const { videoDeletion: _, ...next } = receipt
    // Consommer le message sans changer l'URL, la clé ni le contexte de repositionnement.
    history.replaceState({ ...history.state, usr: { ...next, libraryDeletionEntry: current.entry } }, '')
    // Si l'action qui disparaît avait le focus, le rendre à la grille sans la déplacer.
    if (retryButton.current && document.activeElement === retryButton.current) {
      document.getElementById('main')?.focus({ preventScroll: true })
    }
    setFlash({ entry: current.entry })
  }

  useLayoutEffect(() => {
    if (visit.current && deletion && !deletion.pending) complete(visit.current, deletion.id)
  }, [location.key, deletion?.id, deletion?.pending])

  useEffect(() => {
    if (!flash) return
    const timer = window.setTimeout(() => setFlash(undefined), 5_000)
    return () => window.clearTimeout(timer)
  }, [flash])

  async function retry(id: number) {
    const current = visit.current
    if (!current || current.retrying || !activeState(current, id)) return
    current.retrying = true
    setBusy(true)
    setError('')
    try {
      // Quitter la vue invalide la réponse pour l'interface, pas le travail de purge.
      if (await deleteVideo(id) === 'complete') complete(current, id)
    } catch {
      if (activeState(current, id)) setError('Nettoyage non confirmé. Vous pouvez réessayer ; la vidéo reste supprimée.')
    } finally {
      if (visit.current === current) {
        current.retrying = false
        setBusy(false)
      }
    }
  }

  const pending = deletion?.pending === true
  if (!pending && flash?.entry !== entry) return null
  return <aside className="deletion-notice" aria-label="Résultat de suppression">
    <p role="status">{pending
      ? 'Vidéo supprimée. Le nettoyage des fichiers reste à terminer ; il sera aussi retenté au démarrage du serveur.'
      : 'Vidéo supprimée définitivement.'}</p>
    {pending && <button ref={retryButton} className="button" aria-disabled={busy} onClick={() => void retry(deletion.id)}>
      {busy ? 'Nettoyage en cours…' : 'Réessayer le nettoyage'}
    </button>}
    {error && <p role="alert">{error}</p>}
  </aside>
}
