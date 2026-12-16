import { Link } from 'react-router'
import { catalogID } from './libraryID'
import type { LibraryVideo } from './libraryApi'
import { VideoThumbnail } from './VideoThumbnail'
import { providerLabel } from './videoPresentation'

const indicators = [
  ['has_media', 'Média local enregistré', 'M3 5h18v13H3z M9 22h6 M12 18v4'],
  ['has_transcript', 'Transcription acquise', 'M4 4h16v13H9l-5 4z M8 8h8 M8 12h6'],
  ['has_note', 'Note non vide', 'M5 3h10l4 4v14H5z M14 3v5h5 M8 12h8 M8 16h6'],
] as const

/** Présente la première source et signale les correspondances sur une autre source. */
export function VideoCard({ video, publisherID, origin }: {
  video: LibraryVideo
  publisherID: string | null
  origin: { search: string; key: string }
}) {
  const source = video.sources[0]
  const title = source?.title || 'Vidéo sans titre'
  const publisher = source?.publisher
  const publisherLinkID = catalogID(publisher?.id)
  const publisherName = publisher?.name ?? (publisher ? 'Compte de publication sans nom' : 'Compte de publication non renseigné')
  const alternate = publisherID && publisherLinkID !== publisherID
    ? video.sources.find(item => catalogID(item.publisher?.id) === publisherID)?.publisher
    : null
  const available = indicators.filter(([key]) => video[key])

  return (
    <article id={'library-video-' + video.id} className="video-card">
      <div className="library-thumbnail">
        <VideoThumbnail source={source} />
        <span className="provider-badge">{providerLabel(source?.provider)}</span>
      </div>
      <div className="card-content">
        <h2>
          <Link className="card-link" to={'/videos/' + video.id} aria-label={'Consulter : ' + title}
            state={{ libraryOrigin: origin }}>
            {title}
          </Link>
        </h2>
        <div className="card-metadata">
          <p className="publisher">{publisherLinkID
            ? <Link to={'/?publisher_id=' + publisherLinkID}>{publisherName}</Link>
            : publisherName}</p>
          {available.length > 0 && <ul className="card-indicators" aria-label="Contenus de la vidéo">
            {available.map(([key, label, icon]) => <li key={key} title={label}>
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor"
                strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                <path d={icon} />
              </svg>
              <span className="sr-only">{label}</span>
            </li>)}
          </ul>}
        </div>
        {alternate && <p className="publisher">Autre source · <Link to={'/?publisher_id=' + alternate.id}>
          {alternate.name ?? 'Compte de publication sans nom'}
        </Link></p>}
        {video.tags.length > 0 && (
          <ul className="tags" aria-label="Tags">
            {video.tags.map((tag) => <li key={tag.id}>
              {catalogID(tag.id) ? <Link to={'/?tag_id=' + tag.id}>{tag.name}</Link> : tag.name}
            </li>)}
          </ul>
        )}
      </div>
    </article>
  )
}
