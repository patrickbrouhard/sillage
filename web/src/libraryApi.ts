import { apiFetch } from './auth'
import type { Tag, VideoSource } from './api'

/** Identité d'un compte de publication, y compris sans nom affichable. */
export interface LibraryPublisher {
  id: number
  provider: string
  external_id: string
  name: string | null
}

/** Résumé REST indépendant du détail de la fiche. */
export interface LibraryVideo {
  id: number
  created_at: string
  sources: (Pick<VideoSource, 'id' | 'provider' | 'title' | 'duration_ms' | 'thumbnail_url'> & {
    publisher: LibraryPublisher | null
  })[]
  tags: Tag[]
  has_media: boolean
  has_transcript: boolean
  has_note: boolean
}

/** Résultats et compteurs calculés sur la même lecture. */
export interface LibraryPage {
  items: LibraryVideo[]
  page: number
  page_size: number
  total: number
  has_more: boolean
}

/** Lit une page de bibliothèque issue exclusivement des paramètres de consultation. */
export async function browseLibrary(query: string, signal: AbortSignal): Promise<LibraryPage> {
  const response = await apiFetch('/api/v1/library' + (query ? '?' + query : ''), { signal })
  if (response.status === 400) throw new Error('Un paramètre de bibliothèque est invalide.')
  if (!response.ok) throw new Error('Impossible de charger la bibliothèque. Réessayez dans un instant.')
  const body: LibraryPage = await response.json()
  if (!Array.isArray(body.items)) throw new Error('La réponse du serveur est invalide.')
  return body
}

/** Charge indépendamment le catalogue des comptes de publication. */
export async function listLibraryPublishers(signal: AbortSignal): Promise<LibraryPublisher[]> {
  const response = await apiFetch('/api/v1/publishers', { signal })
  if (!response.ok) throw new Error('Impossible de charger les comptes de publication.')
  const body: { publishers: LibraryPublisher[] } = await response.json()
  if (!Array.isArray(body.publishers)) throw new Error('La réponse du serveur est invalide.')
  return body.publishers
}
