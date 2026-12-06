import type { Chapter } from './api'
import { temporalReference, temporalReferenceURI } from './temporalReference'
import { formatDuration } from './videoPresentation'

/** Retourne le titre affichable sur une ligne, avec le rang comme libellé de repli. */
export function chapterTitle(chapter: Chapter, index: number): string {
  return chapter.title?.replace(/[\r\n\u0085\u2028\u2029]+/g, ' ').trim() || 'Chapitre ' + (index + 1)
}

/** Protège le texte du titre dans les deux positions en ligne du Markdown. */
function escapeInlineTitle(title: string): string {
  // Les liens, le code et l'emphase peuvent se former au milieu du texte.
  // Une esperluette ou un chevron ordinaires ne requièrent pas d'échappement.
  // Encadrée de caractères de mot, une suite de soulignements ne délimite aucune emphase.
  return title.replace(
    /(?<=[\p{L}\p{M}\p{N}])(_+)(?=[\p{L}\p{M}\p{N}])|[\\[\]*_`~]|<(?=\S)|&(?=(?:#[xX][\da-fA-F]+|#\d+|[A-Za-z][A-Za-z\d]*);)/gu,
    (marker, insideWord: string | undefined) => insideWord ?? '\\' + marker,
  )
}

/** Garde les adresses en texte dans la liste, hors du libellé déjà lié. */
function escapeListTitle(title: string): string {
  // GFM peut relire le texte après le décodage des antislashs et des entités.
  // Un commentaire coupe le texte pour cette détection et reste invisible en Lecture.
  // Couper dès le préfixe Web couvre aussi les domaines internationalisés.
  return escapeInlineTitle(title).replace(
    /(?<![\p{L}\p{N}])(?:https?(?=:\/\/\S)|www(?=\.\S))|(?<=[\w.+-])@(?=[\w-]+\.[\w-]+)/giu,
    marker => marker === '@' ? '<!---->@' : marker + '<!---->',
  )
}

/** Produit une référence individuelle avec le libellé du chapitre et sa position exacte. */
export function chapterReference(videoID: number, sourceID: number, chapter: Chapter, index: number): string {
  const start = chapter.start_ms
  // Un libellé peut aussi être inséré dans une cellule de tableau GFM.
  const title = escapeInlineTitle(chapterTitle(chapter, index)).replaceAll('|', '\\|')
  return '[' + formatDuration(start) + ' — ' + title + '](' +
    temporalReferenceURI(videoID, sourceID, start) + ')'
}

/** Produit un sommaire Markdown autonome à insérer comme un seul bloc. */
export function chapterList(videoID: number, sourceID: number, chapters: Chapter[]): string {
  return '## Chapitres\n\n' + chapters.map((chapter, index) =>
    '- ' + temporalReference(videoID, sourceID, chapter.start_ms) + ' — ' + escapeListTitle(chapterTitle(chapter, index)),
  ).join('\n')
}
