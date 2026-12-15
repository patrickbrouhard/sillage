import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { useLocation } from 'react-router'
import { deleteVideo } from './deletionApi'
import { libraryDeletionState } from './deletionHistory'

/** Affiche le résultat au retour et attache chaque réessai à sa visite et à sa vidéo. */
export function DeletionNotice() {
  const location = useLocation()
  const state = libraryDeletionState(location)
  const entry = state?.libraryDeletionEntry ?? location.key
  const deletion = state?.videoDeletion
  const [flash, setFlash] = useState<{ entry: string }>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const retrying = useRef<AbortController | null>(null)

  useLayoutEffect(() => {
    setBusy(false)
    setError('')
    function cancel() {
      retrying.current?.abort()
      retrying.current = null
    }
    // Un aller-retour natif invalide aussi un réessai si la clé réapparaît.
    window.addEventListener('popstate', cancel)
    return () => {
      window.removeEventListener('popstate', cancel)
      cancel()
    }
  }, [location.key, deletion?.id])

  useLayoutEffect(() => {
    setFlash(current => current?.entry === entry ? current : undefined)
  }, [entry])

  function complete(id: number) {
    const current = libraryDeletionState(location)
    if (history.state?.key !== location.key || current?.videoDeletion?.id !== id) return
    const { videoDeletion: _, ...next } = current
    // Consommer le message sans changer l'URL, la clé ni le contexte de repositionnement.
    history.replaceState({ ...history.state, usr: { ...next, libraryDeletionEntry: entry } }, '')
    setFlash({ entry })
  }

  useLayoutEffect(() => {
    if (deletion && !deletion.pending) complete(deletion.id)
  }, [location.key, deletion?.id, deletion?.pending])

  useEffect(() => {
    if (!flash) return
    const timer = window.setTimeout(() => setFlash(undefined), 5_000)
    return () => window.clearTimeout(timer)
  }, [flash])

  async function retry(id: number) {
    if (retrying.current) return
    const controller = new AbortController()
    retrying.current = controller
    setBusy(true)
    setError('')
    const active = () => !controller.signal.aborted && retrying.current === controller &&
      history.state?.key === location.key && libraryDeletionState(location)?.videoDeletion?.id === id
    try {
      const result = await deleteVideo(id, controller.signal)
      if (active() && result === 'complete') complete(id)
    } catch {
      if (active()) setError('Nettoyage non confirmé. Vous pouvez réessayer ; la vidéo reste supprimée.')
    } finally {
      if (retrying.current === controller) {
        retrying.current = null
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
    {pending && <button className="button" disabled={busy} onClick={() => void retry(deletion.id)}>
      {busy ? 'Nettoyage en cours…' : 'Réessayer le nettoyage'}
    </button>}
    {error && <p role="alert">{error}</p>}
  </aside>
}
