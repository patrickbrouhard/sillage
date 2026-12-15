import { useLayoutEffect } from 'react'

type ScrollPosition = { y: number; card?: string; top?: number }
const storagePrefix = 'sillage:library-scroll:'

/** Identifie une ouverture directe avant que le routeur lui attribue sa clé implicite. */
export function initializeLibraryHistoryEntry() {
  if (location.pathname === '/' && !history.state?.key) {
    // Une nouvelle entrée native doit avoir son propre défilement, même dans le même onglet.
    const key = crypto.getRandomValues(new Uint32Array(2)).join('-')
    history.replaceState({ ...history.state, key }, '')
  }
}

/** Désactive la restauration native sur la bibliothèque, dont la hauteur dépend d'une requête. */
export function useLibraryHistory(key: string, ready: boolean, replacementKey?: string) {
  useLayoutEffect(() => {
    const previous = history.scrollRestoration
    history.scrollRestoration = 'manual'
    return () => { history.scrollRestoration = previous }
  }, [])

  useLayoutEffect(() => {
    if (!ready) return

    const storageKey = storagePrefix + key
    let restored: ScrollPosition | undefined
    try {
      // Après une suppression, l'entrée de départ sert uniquement au premier retour.
      const value = sessionStorage.getItem(storageKey)
        ?? (replacementKey ? sessionStorage.getItem(storagePrefix + replacementKey) : null)
      if (value) restored = JSON.parse(value)
    } catch { /* Le stockage peut être indisponible en navigation privée. */ }

    // Une carte encore visible dans les résultats prime sur une coordonnée absolue.
    const element = restored?.card ? document.getElementById(restored.card) : null
    if (restored) {
      const y = element && restored.top !== undefined
        ? scrollY + element.getBoundingClientRect().top - restored.top
        : restored.y
      window.scrollTo({ top: y, behavior: 'instant' })
    } else {
      window.scrollTo({ top: 0, behavior: 'instant' })
    }

    let position: ScrollPosition = { y: scrollY }
    function measure() {
      const cards = document.querySelectorAll<HTMLElement>('.video-grid .video-card')
      const firstVisible = Array.from(cards).find(card => card.getBoundingClientRect().bottom > 0)
      position = {
        y: scrollY,
        card: firstVisible?.id,
        top: firstVisible?.getBoundingClientRect().top,
      }
    }
    function save() {
      // La mesure précède la disparition de la grille, qui peut ramener scrollY à zéro.
      try { sessionStorage.setItem(storageKey, JSON.stringify(position)) } catch { /* Stockage facultatif. */ }
    }
    const beforeLink = (event: MouseEvent) => {
      if (event.target instanceof Element && event.target.closest('.video-grid a')) {
        measure()
        save()
      }
    }
    measure()
    window.addEventListener('scroll', measure, { passive: true })
    window.addEventListener('pagehide', save)
    document.addEventListener('click', beforeLink, true)
    return () => {
      window.removeEventListener('scroll', measure)
      window.removeEventListener('pagehide', save)
      document.removeEventListener('click', beforeLink, true)
      save()
    }
  }, [key, ready, replacementKey])
}
