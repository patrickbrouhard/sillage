import type { Chapter } from './api'
import { temporalReference, temporalReferenceURI } from './temporalReference'
import { formatDuration } from './videoPresentation'

/** Retourne le titre affichable sur une ligne, avec le rang comme libellé de repli. */
export function chapterTitle(chapter: Chapter, index: number): string {
  return chapter.title?.replace(/[\r\n\u0085\u2028\u2029]+/g, ' ').trim() || 'Chapitre ' + (index + 1)
}

/** Échappe la ponctuation Markdown pour qu’un titre importé reste du texte littéral. */
function literalTitle(chapter: Chapter, index: number): string {
  // CommonMark autorise l’échappement de toute ponctuation ASCII, y compris les
  // délimiteurs de lien et les signes qui déclenchent les extensions GFM.
  return chapterTitle(chapter, index).replace(/[!-/:-@[-\x60{-~]/g, '\\$&')
}

/** Produit une référence individuelle avec le libellé du chapitre et sa position exacte. */
export function chapterReference(videoID: number, sourceID: number, chapter: Chapter, index: number): string {
  const start = chapter.start_ms
  return '[' + formatDuration(start) + ' — ' + literalTitle(chapter, index) + '](' +
    temporalReferenceURI(videoID, sourceID, start) + ')'
}

/** Produit un sommaire Markdown autonome à insérer comme un seul bloc. */
export function chapterList(videoID: number, sourceID: number, chapters: Chapter[]): string {
  return '## Chapitres\n\n' + chapters.map((chapter, index) =>
    '- ' + temporalReference(videoID, sourceID, chapter.start_ms) + ' — ' + literalTitle(chapter, index),
  ).join('\n')
}
