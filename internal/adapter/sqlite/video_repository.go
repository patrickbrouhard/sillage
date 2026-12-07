package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/patrickbrouhard/sillage/internal/video"
	driver "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// VideoRepository implémente le port de persistance sur une base ouverte par Open.
type VideoRepository struct {
	db *sql.DB
}

var _ video.VideoRepository = (*VideoRepository)(nil)

// NewVideoRepository utilise la base migrée fournie sans en prendre la propriété.
func NewVideoRepository(db *sql.DB) *VideoRepository {
	return &VideoRepository{db: db}
}

// Create crée atomiquement une nouvelle vidéo et toutes ses sources.
// Les identités sont attribuées par SQLite ; l'argument n'est pas modifié.
func (r *VideoRepository) Create(ctx context.Context, v video.Video) (video.Video, error) {
	if v.ID != 0 || v.CreatedAt.IsZero() || len(v.Sources) == 0 {
		return video.Video{}, fmt.Errorf("create requires a new, dated video with sources")
	}
	for _, source := range v.Sources {
		if source.ID != 0 || source.VideoID != 0 ||
			strings.TrimSpace(source.Provider) == "" || strings.TrimSpace(source.Title) == "" {
			return video.Video{}, fmt.Errorf("create requires new sources with provider and title")
		}
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return video.Video{}, fmt.Errorf("begin video creation: %w", err)
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, "INSERT INTO videos (created_at) VALUES (?)", formatDate(v.CreatedAt))
	if err != nil {
		return video.Video{}, fmt.Errorf("insert video: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return video.Video{}, fmt.Errorf("read video ID: %w", err)
	}
	created := video.Video{
		ID:        video.VideoID(id),
		CreatedAt: time.UnixMilli(v.CreatedAt.UnixMilli()).UTC(),
		Sources:   make([]video.VideoSource, 0, len(v.Sources)),
		Tags:      make([]video.Tag, 0),
		PersonIDs: make([]video.PersonID, 0),
	}
	for _, source := range v.Sources {
		var publisherID *video.PublisherID
		if source.Publisher != nil {
			if source.Publisher.Provider != source.Provider {
				return video.Video{}, video.ErrInvalidInput
			}
			// Le compte est partagé, mais sa création participe au rollback de la vidéo.
			result, err := findOrCreatePublisher(ctx, tx, *source.Publisher)
			if err != nil {
				return video.Video{}, err
			}
			source.Publisher = &video.Publisher{
				ID:         result.Publisher.ID,
				Provider:   result.Publisher.Provider,
				ExternalID: result.Publisher.ExternalID,
				Name:       result.Publisher.Name,
			}
			publisherID = &result.Publisher.ID
		}
		result, err := tx.ExecContext(ctx, `
			INSERT INTO video_sources (
				video_id,
				provider,
				external_id,
				canonical_url,
				title,
				description,
				publisher_id,
				duration_ms,
				thumbnail_url,
				original_audio_language
			)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`,
			id,
			source.Provider,
			nullableText(source.ExternalID),
			nullableText(source.CanonicalURL),
			source.Title,
			nullableText(source.Description),
			publisherID,
			source.DurationMS,
			nullableText(source.ThumbnailURL),
			nullableText(source.OriginalAudioLanguage),
		)
		if err != nil {
			var sqliteErr *driver.Error
			// Cet INSERT ne fournit aucun ID ; son seul conflit UNIQUE possible
			// dans le schéma actuel est l'identité externe de la source.
			if errors.As(err, &sqliteErr) && sqliteErr.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE {
				return video.Video{}, fmt.Errorf("insert video source: %w", video.ErrSourceAlreadyExists)
			}
			return video.Video{}, fmt.Errorf("insert video source: %w", err)
		}
		sourceID, err := result.LastInsertId()
		if err != nil {
			return video.Video{}, fmt.Errorf("read source ID: %w", err)
		}
		source.ID = video.VideoSourceID(sourceID)
		source.VideoID = created.ID
		if source.Chapters.State() != video.ChaptersUnchecked || len(source.Chapters.Items) != 0 {
			if err := replaceChapters(ctx, tx, created.ID, source.ID, source.Chapters); err != nil {
				return video.Video{}, err
			}
		}
		created.Sources = append(created.Sources, source)
	}
	if err := rebuildSearchVideo(ctx, tx, created.ID); err != nil {
		return video.Video{}, err
	}
	if err := tx.Commit(); err != nil {
		return video.Video{}, fmt.Errorf("commit video creation: %w", err)
	}
	return created, nil
}

// Get relit une vidéo avec toutes ses sources, ordonnées par identité interne.
func (r *VideoRepository) Get(ctx context.Context, id video.VideoID) (video.Video, error) {
	return r.read(ctx, "v.id = ?", id)
}

// RequireVideo vérifie le parent sans charger l'agrégat.
func (r *VideoRepository) RequireVideo(ctx context.Context, id video.VideoID) error {
	return requireVideo(ctx, r.db, id)
}

// GetMediaSource lit la provenance et la durée requises pour servir ou acquérir un média.
func (r *VideoRepository) GetMediaSource(ctx context.Context, id video.VideoID, sourceID video.VideoSourceID) (video.VideoSource, error) {
	var present sql.NullInt64
	var provider, externalID, canonicalURL sql.NullString
	var duration *int64

	// La jointure distingue le parent absent de la source absente ou étrangère dans une seule lecture.
	err := r.db.QueryRowContext(ctx, `
		SELECT
			s.id,
			s.provider,
			s.external_id,
			s.canonical_url,
			s.duration_ms
		FROM videos v
		LEFT JOIN video_sources s
			ON s.video_id = v.id AND s.id = ?
		WHERE v.id = ?
	`, sourceID, id).Scan(&present, &provider, &externalID, &canonicalURL, &duration)
	if errors.Is(err, sql.ErrNoRows) {
		return video.VideoSource{}, video.ErrVideoNotFound
	}
	if err != nil {
		return video.VideoSource{}, err
	}
	if !present.Valid {
		return video.VideoSource{}, video.ErrVideoSourceNotFound
	}
	return video.VideoSource{
		ID:           sourceID,
		VideoID:      id,
		Provider:     provider.String,
		ExternalID:   externalID.String,
		CanonicalURL: canonicalURL.String,
		DurationMS:   duration,
	}, nil
}

// FindBySource retrouve la vidéo entière via une identité externe renseignée.
func (r *VideoRepository) FindBySource(ctx context.Context, provider, externalID string) (video.Video, error) {
	if externalID == "" {
		return video.Video{}, video.ErrVideoNotFound
	}
	return r.read(ctx, `v.id = (SELECT video_id FROM video_sources WHERE provider = ? AND external_id = ?)`,
		provider, externalID)
}

// List charge la bibliothèque avec ses sources et ses tags, sans requête par vidéo.
func (r *VideoRepository) List(ctx context.Context) ([]video.Video, error) {
	return r.query(ctx, "1 = 1")
}

// ListByTag utilise l'association uniquement pour sélectionner les vidéos.
func (r *VideoRepository) ListByTag(ctx context.Context, tagID video.TagID) ([]video.Video, error) {
	return r.query(ctx, `EXISTS (
		SELECT
			1
		FROM video_tags filter
		WHERE filter.video_id = v.id AND filter.tag_id = ?
	)`, tagID)
}

// read charge le détail dans un instantané commun, sans réserver le verrou d’écriture.
func (r *VideoRepository) read(ctx context.Context, predicate string, args ...any) (video.Video, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return video.Video{}, err
	}
	defer tx.Rollback()
	videos, err := queryVideos(ctx, tx, predicate, args...)
	if err != nil {
		return video.Video{}, err
	}
	if len(videos) == 0 {
		return video.Video{}, video.ErrVideoNotFound
	}
	v := videos[0]
	if err := readChapters(ctx, tx, &v); err != nil {
		return video.Video{}, err
	}
	return v, tx.Commit()
}

// query regroupe les lignes jointes dans l'ordre du contrat de bibliothèque.
// predicate est exclusivement fourni par les méthodes du repository.
func (r *VideoRepository) query(ctx context.Context, predicate string, args ...any) ([]video.Video, error) {
	return queryVideos(ctx, r.db, predicate, args...)
}

// videoReader permet une lecture par lots dans le même instantané que la recherche.
type videoReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// queryVideos regroupe sources et relations dans un nombre constant de lectures.
func queryVideos(ctx context.Context, reader videoReader, predicate string, args ...any) ([]video.Video, error) {
	rows, err := reader.QueryContext(ctx, `
		SELECT
			v.id,
			v.created_at,
			s.id,
			s.provider,
			s.external_id,
			s.canonical_url,
			s.title,
			s.description,
			p.id,
			p.provider,
			p.external_id,
			p.name,
			s.duration_ms,
			s.thumbnail_url,
			s.original_audio_language
		FROM videos v
		LEFT JOIN video_sources s
			ON s.video_id = v.id
		LEFT JOIN publishers p
			ON p.id = s.publisher_id
		WHERE `+predicate+`
		ORDER BY
			v.created_at DESC,
			v.id DESC,
			s.id ASC
	`, args...)
	if err != nil {
		return nil, fmt.Errorf("query videos: %w", err)
	}
	defer rows.Close()

	videos := make([]video.Video, 0)

	// Une vidéo peut apparaître sur plusieurs lignes, une par source jointe.
	for rows.Next() {
		var id video.VideoID
		var createdAtText string
		var sourceID, duration sql.NullInt64
		var provider, externalID, canonicalURL, title, description, thumbnail sql.NullString
		var publisherID sql.NullInt64
		var publisherProvider, publisherExternalID, publisherName sql.NullString
		var originalLanguage sql.NullString

		if err := rows.Scan(
			&id,
			&createdAtText,
			&sourceID,
			&provider,
			&externalID,
			&canonicalURL,
			&title,
			&description,
			&publisherID,
			&publisherProvider,
			&publisherExternalID,
			&publisherName,
			&duration,
			&thumbnail,
			&originalLanguage,
		); err != nil {
			return nil, fmt.Errorf("scan video: %w", err)
		}

		// L'ordre SQL garantit que toutes les sources d'une vidéo sont contiguës.
		if len(videos) == 0 || videos[len(videos)-1].ID != id {
			createdAt, err := parseDate(createdAtText)
			if err != nil {
				return nil, fmt.Errorf("read video creation date: %w", err)
			}
			videos = append(videos, video.Video{
				ID:        id,
				CreatedAt: createdAt,
				Sources:   make([]video.VideoSource, 0),
				Tags:      make([]video.Tag, 0),
				PersonIDs: make([]video.PersonID, 0),
			})
		}

		// Le LEFT JOIN peut produire une ligne sans source associée.
		if sourceID.Valid {
			source := video.VideoSource{
				ID:                    video.VideoSourceID(sourceID.Int64),
				VideoID:               id,
				Provider:              provider.String,
				ExternalID:            externalID.String,
				CanonicalURL:          canonicalURL.String,
				Title:                 title.String,
				Description:           description.String,
				ThumbnailURL:          thumbnail.String,
				OriginalAudioLanguage: originalLanguage.String,
			}
			if publisherID.Valid {
				source.Publisher = &video.Publisher{
					ID:         video.PublisherID(publisherID.Int64),
					Provider:   publisherProvider.String,
					ExternalID: publisherExternalID.String,
					Name:       publisherName.String,
				}
			}

			// La durée est optionnelle en base.
			if duration.Valid {
				source.DurationMS = &duration.Int64
			}

			v := &videos[len(videos)-1]
			v.Sources = append(v.Sources, source)
		}
	}

	// rows.Err couvre les erreurs survenues pendant l'itération.
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read video rows: %w", err)
	}

	if err := rows.Close(); err != nil {
		return nil, err
	}
	if len(videos) == 0 {
		return videos, nil
	}
	// Charger les tags en lot évite de multiplier les lignes sources × tags et
	// de faire une requête par vidéo. Fermer les sources libère aussi la connexion.
	indices := make(map[video.VideoID]int, len(videos))
	for i, v := range videos {
		indices[v.ID] = i
	}
	tagRows, err := reader.QueryContext(ctx, `
		SELECT
			vt.video_id,
			t.id,
			t.name
		FROM videos v
		JOIN video_tags vt
			ON vt.video_id = v.id
		JOIN tags t
			ON t.id = vt.tag_id
		WHERE `+predicate+`
		ORDER BY
			t.id ASC
	`, args...)
	if err != nil {
		return nil, err
	}
	defer tagRows.Close()
	for tagRows.Next() {
		var id video.VideoID
		var tag video.Tag
		if err := tagRows.Scan(&id, &tag.ID, &tag.Name); err != nil {
			return nil, err
		}
		// Une vidéo créée entre les lectures ne fait pas partie de cette sélection.
		if i, ok := indices[id]; ok {
			videos[i].Tags = append(videos[i].Tags, tag)
		}
	}
	if err := tagRows.Err(); err != nil {
		return nil, err
	}
	if err := tagRows.Close(); err != nil {
		return nil, err
	}
	// Les personnes directes sont chargées séparément pour éviter le produit sources × tags × personnes.
	personRows, err := reader.QueryContext(ctx, `
		SELECT
			vp.video_id,
			vp.person_id
		FROM videos v
		JOIN video_persons vp
			ON vp.video_id = v.id
		WHERE `+predicate+`
		ORDER BY
			vp.person_id ASC
	`, args...)
	if err != nil {
		return nil, err
	}
	defer personRows.Close()
	for personRows.Next() {
		var id video.VideoID
		var person video.PersonID
		if err := personRows.Scan(&id, &person); err != nil {
			return nil, err
		}
		if i, ok := indices[id]; ok {
			videos[i].PersonIDs = append(videos[i].PersonIDs, person)
		}
	}
	return videos, personRows.Err()
}

// nullableText traduit la convention métier « chaîne vide = absente » en NULL.
func nullableText(value string) any {
	if value == "" {
		return nil
	}
	return value
}
