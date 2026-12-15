/** Position absolue et, si elle existe, carte repère de l'entrée d'historique. */
export interface LibraryScrollPosition { y: number; card?: string; top?: number }

const prefix = 'sillage:library-scroll:'
const capacity = 64
let generation = 0

/** Identifie la session de mémorisation, notamment pendant le démontage à la déconnexion. */
export const libraryScrollGeneration = () => generation

/** Énumère uniquement les clés de positions du même onglet. */
function positionKeys(storage: Storage) {
  const keys: string[] = []
  for (let index = 0; index < storage.length; index++) {
    const key = storage.key(index)
    if (key?.startsWith(prefix)) keys.push(key)
  }
  return keys
}

/** Ignore les données corrompues tout en conservant les anciennes positions valides. */
function read(storage: Storage, key: string): (LibraryScrollPosition & { savedAt?: number }) | undefined {
  try {
    const raw = storage.getItem(key)
    if (!raw) return
    const position = JSON.parse(raw)
    if (!Number.isFinite(position?.y) || position.y < 0) return
    const savedAt = Number.isSafeInteger(position.savedAt) && position.savedAt >= 0 ? position.savedAt : undefined
    if (typeof position.card === 'string' && Number.isFinite(position.top)) {
      return { y: position.y, card: position.card, top: position.top, savedAt }
    }
    return { y: position.y, savedAt }
  } catch { /* Donnée illisible ou stockage inaccessible. */ }
}

/** Retrouve la position d'une entrée, y compris au rechargement. */
export function readLibraryScroll(key: string) {
  try { return read(sessionStorage, prefix + key) } catch { /* Stockage facultatif. */ }
}

/** Garde les 64 positions écrites le plus récemment dans cet onglet. */
export function saveLibraryScroll(key: string, position: LibraryScrollPosition, visitGeneration: number) {
  if (visitGeneration !== generation) return
  try {
    const storage = sessionStorage
    const target = prefix + key
    const entries = positionKeys(storage).filter(item => item !== target)
      .map(item => ({ key: item, savedAt: read(storage, item)?.savedAt ?? 0 }))
      .sort((a, b) => b.savedAt - a.savedAt)
    // Un compteur monotone départage les écritures effectuées à la même milliseconde.
    const last = Math.max(entries[0]?.savedAt ?? 0, read(storage, target)?.savedAt ?? 0)
    const savedAt = Math.max(Date.now(), last < Number.MAX_SAFE_INTEGER ? last + 1 : last)
    for (const old of entries.slice(capacity - 1)) storage.removeItem(old.key)
    storage.setItem(target, JSON.stringify({ ...position, savedAt }))
  } catch { /* Un quota ou un refus n'empêche jamais de quitter la page. */ }
}

/** Efface seulement la bibliothèque et invalide les écritures de la session quittée. */
export function clearLibraryScroll() {
  generation++
  try {
    const storage = sessionStorage
    for (const key of positionKeys(storage)) storage.removeItem(key)
  } catch { /* La déconnexion ne dépend pas du stockage local. */ }
}
