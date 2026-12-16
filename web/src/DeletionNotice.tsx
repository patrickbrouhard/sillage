import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { useLocation } from 'react-router'
import { deleteVideo } from './deletionApi'
import { libraryDeletionState } from './deletionHistory'
import type { DeletionState } from './deletionHistory'

/** Affiche le résultat au retour et attache chaque réessai à sa visite et à sa vidéo. */
export function DeletionNotice() {
  const location = useLocation()
  const state = libraryDeletionState(location)
  const entry = state?.libraryDeletionEntry ?? location.key
  const deletion = state?.videoDeletion
  const [flash, setFlash] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const retrying = useRef<symbol | null>(null)
  const retryButton = useRef<HTMLButtonElement>(null)

  useLayoutEffect(() => {
    function leave() {
      // Deux popstate peuvent se suivre sans rendu intermédiaire. Seul le réessai
      // en cours devient caduc, le prochain clic reste possible sur la même entrée.
      retrying.current = null
      setBusy(false)
      setError('')
      setFlash(false)
    }
    window.addEventListener('popstate', leave, true)
    return () => {
      window.removeEventListener('popstate', leave, true)
      retrying.current = null
    }
  }, [])

  /** Relit l'entrée native, y compris si React n'a pas encore rendu le remplacement. */
  function activeState(id: number): DeletionState | undefined {
    const native = history.state
    const receipt: DeletionState | undefined = native?.usr
    if ((receipt?.libraryDeletionEntry ?? native?.key) === entry &&
      receipt?.videoDeletion?.id === id) return receipt
  }

  function complete(id: number) {
    const receipt = activeState(id)
    if (!receipt) return
    const { videoDeletion: _, ...next } = receipt
    // Consommer le message sans changer l'URL, la clé ni le contexte de repositionnement.
    history.replaceState({ ...history.state, usr: { ...next, libraryDeletionEntry: entry } }, '')
    // Si l'action qui disparaît avait le focus, le rendre à la grille sans la déplacer.
    if (retryButton.current && document.activeElement === retryButton.current) {
      document.getElementById('main')?.focus({ preventScroll: true })
    }
    setFlash(true)
  }

  useLayoutEffect(() => {
    if (deletion && !deletion.pending) complete(deletion.id)
  }, [location.key, deletion?.id, deletion?.pending])

  useEffect(() => {
    if (!flash) return
    const timer = window.setTimeout(() => setFlash(false), 5_000)
    return () => window.clearTimeout(timer)
  }, [flash])

  async function retry(id: number) {
    if (retrying.current || !activeState(id)) return
    const attempt = Symbol()
    retrying.current = attempt
    setBusy(true)
    setError('')
    try {
      // Quitter la vue invalide la réponse pour l'interface, pas le travail de purge.
      if (await deleteVideo(id) === 'complete' && retrying.current === attempt) complete(id)
    } catch {
      if (retrying.current === attempt && activeState(id)) {
        setError('Nettoyage non confirmé. Vous pouvez réessayer ; la vidéo reste supprimée.')
      }
    } finally {
      if (retrying.current === attempt) {
        retrying.current = null
        setBusy(false)
      }
    }
  }

  const pending = deletion?.pending === true
  if (!pending && !flash) return null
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
