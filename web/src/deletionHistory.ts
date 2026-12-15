import type { Location } from 'react-router'

/** État propre à la suppression sur une entrée de bibliothèque. */
export interface DeletionState {
  libraryDeletionEntry?: string
  libraryDeletionPreviousKey?: string
  libraryRestoreKey?: string
  videoDeletion?: { id: number; pending: boolean }
}

/** Relit l'état après consommation locale du message, sans changer l'entrée du routeur. */
export function libraryDeletionState(location: Location): DeletionState | undefined {
  const state = history.state?.key === location.key ? history.state.usr : location.state
  const notice = state?.videoDeletion
  if (notice && (!Number.isSafeInteger(notice.id) || notice.id <= 0)) {
    const { videoDeletion: _, ...context } = state
    return context
  }
  return state
}
