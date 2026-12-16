package sqlite

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"strings"
	"sync"

	"github.com/patrickbrouhard/sillage/internal/library"
	"github.com/patrickbrouhard/sillage/internal/video"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	sqliteDriver "modernc.org/sqlite"
)

func init() {
	// Un collateur possède un tampon mutable. Chaque comparaison emprunte son instance.
	collators := sync.Pool{New: func() any { return collate.New(language.Und, collate.IgnoreCase, collate.Numeric) }}
	sqliteDriver.MustRegisterCollationUtf8("sillage_library_title", func(left, right string) int {
		order := collators.Get().(*collate.Collator)
		defer collators.Put(order)
		return order.CompareString(left, right)
	})
	// Consulter la valeur avec sa longueur SQLite, y compris si le Markdown contient U+0000.
	// Le prédicat ne conserve aucune référence vers le tampon de la connexion.
	sqliteDriver.MustRegisterFunction("sillage_note_nonblank", &sqliteDriver.FunctionImpl{
		NArgs:         1,
		Deterministic: true,
		VolatileArgs:  true,
		Scalar: func(_ *sqliteDriver.FunctionContext, args []driver.Value) (driver.Value, error) {
			return strings.TrimSpace(args[0].(string)) != "", nil
		},
	})
}

// LibraryRepository assemble uniquement les données nécessaires aux listes.
type LibraryRepository struct{ db *sql.DB }

// NewLibraryRepository prépare les lectures locales de la bibliothèque.
func NewLibraryRepository(db *sql.DB) *LibraryRepository { return &LibraryRepository{db: db} }

const libraryHasMedia = `EXISTS (
	SELECT 1 FROM media_files m WHERE m.video_id = v.id
)`

const libraryHasTranscript = `EXISTS (
	SELECT 1
	FROM video_sources ts
	JOIN transcripts t
		ON t.video_source_id = ts.id
	WHERE ts.video_id = v.id
)`

const libraryHasNote = `EXISTS (
	SELECT 1
	FROM notes n
	WHERE n.video_id = v.id AND sillage_note_nonblank(CAST(n.content_md AS TEXT))
)`

// libraryPredicate n'assemble que des fragments SQL internes ; les valeurs restent liées.
func libraryPredicate(q library.Query) (string, []any) {
	where := []string{"1 = 1"}
	var args []any
	for _, id := range q.TagIDs {
		where = append(where, `EXISTS (
			SELECT 1
			FROM video_tags vt
			WHERE vt.video_id = v.id AND vt.tag_id = ?
		)`)
		args = append(args, id)
	}
	if q.PublisherID != nil {
		where = append(where, `EXISTS (
			SELECT 1
			FROM video_sources ps
			WHERE ps.video_id = v.id AND ps.publisher_id = ?
		)`)
		args = append(args, *q.PublisherID)
	}
	for _, filter := range []struct {
		expression string
		value      *bool
	}{
		{libraryHasMedia, q.HasMedia},
		{libraryHasTranscript, q.HasTranscript},
		{libraryHasNote, q.HasNote},
	} {
		if filter.value != nil {
			where = append(where, filter.expression+" = ?")
			args = append(args, *filter.value)
		}
	}
	return strings.Join(where, "\n AND "), args
}

// libraryOrder joint la première source uniquement lorsque le tri en dépend.
func libraryOrder(sort library.Sort) (join, sortValue, ordering string) {
	const firstSource = `
		LEFT JOIN video_sources first
			ON first.id = (
				SELECT s.id
				FROM video_sources s
				WHERE s.video_id = v.id
				ORDER BY s.id ASC
				LIMIT 1
			)
	`
	const title = "COALESCE(NULLIF(first.title, ''), 'Vidéo sans titre')"
	switch sort {
	case library.Oldest:
		return "", "v.created_at", " ASC, v.id ASC"
	case library.TitleAsc:
		return firstSource, title, " COLLATE sillage_library_title ASC, v.id ASC"
	case library.TitleDesc:
		return firstSource, title, " COLLATE sillage_library_title DESC, v.id ASC"
	case library.DurationAsc:
		return firstSource, "first.duration_ms", " ASC NULLS LAST, v.id ASC"
	case library.DurationDesc:
		return firstSource, "first.duration_ms", " DESC NULLS LAST, v.id ASC"
	default:
		return "", "v.created_at", " DESC, v.id DESC"
	}
}

// Browse lit le total, les indicateurs et les relations sous une transaction différée.
func (r *LibraryRepository) Browse(ctx context.Context, q library.Query) (library.Page, error) {
	predicate, args := libraryPredicate(q)
	return r.browse(ctx, q, predicate, args)
}

// browse applique le même prédicat au total et à la sélection des vidéos.
func (r *LibraryRepository) browse(ctx context.Context, q library.Query, predicate string, args []any) (library.Page, error) {
	page := library.Page{Items: make([]library.Item, 0, library.PageSize), Number: q.Page}
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return library.Page{}, err
	}
	defer tx.Rollback()

	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM videos v
		WHERE `+predicate, args...).Scan(&page.Total); err != nil {
		return library.Page{}, err
	}
	offset := (q.Page - 1) * library.PageSize
	if offset >= page.Total {
		return page, tx.Commit()
	}

	join, sortValue, ordering := libraryOrder(q.Sort)
	// La CTE borne les lectures de disponibilité et évite de paginer des relations.
	rows, err := tx.QueryContext(ctx, `
		WITH selected AS MATERIALIZED (
			SELECT
				v.id,
				v.created_at,
				`+sortValue+` AS sort_value
			FROM videos v
			`+join+`
			WHERE `+predicate+`
			ORDER BY sort_value`+ordering+`
			LIMIT ? OFFSET ?
		)
		SELECT
			v.id,
			v.created_at,
			`+libraryHasMedia+`,
			`+libraryHasTranscript+`,
			`+libraryHasNote+`
		FROM selected v
		ORDER BY sort_value`+ordering,
		append(args, library.PageSize, offset)...)
	if err != nil {
		return library.Page{}, err
	}
	defer rows.Close()

	indices := make(map[video.VideoID]int, library.PageSize)
	ids := make([]any, 0, library.PageSize)
	for rows.Next() {
		item := library.Item{Sources: []library.Source{}, Tags: []video.Tag{}}
		var date string
		if err := rows.Scan(&item.ID, &date, &item.HasMedia, &item.HasTranscript, &item.HasNote); err != nil {
			return library.Page{}, err
		}
		item.CreatedAt, err = parseDate(date)
		if err != nil {
			return library.Page{}, err
		}
		indices[item.ID] = len(page.Items)
		ids = append(ids, item.ID)
		page.Items = append(page.Items, item)
	}
	if err := rows.Err(); err != nil {
		return library.Page{}, err
	}

	// Charger en deux lots garde chaque relation complète et indépendante.
	if err := loadLibraryRelations(ctx, tx, page.Items, indices, ids); err != nil {
		return library.Page{}, err
	}
	return page, tx.Commit()
}

// loadLibraryRelations préserve l'ordre de la page et l'ordre REST des sources.
func loadLibraryRelations(ctx context.Context, tx *sql.Tx, items []library.Item, indices map[video.VideoID]int, ids []any) error {
	in := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	rows, err := tx.QueryContext(ctx, `
		SELECT
			s.video_id,
			s.id,
			s.provider,
			s.title,
			s.duration_ms,
			s.thumbnail_url,
			p.id,
			p.provider,
			p.external_id,
			p.name,
			EXISTS (SELECT 1 FROM media_files m WHERE m.origin_source_id = s.id),
			EXISTS (SELECT 1 FROM transcripts t WHERE t.video_source_id = s.id)
		FROM video_sources s
		LEFT JOIN publishers p
			ON p.id = s.publisher_id
		WHERE s.video_id IN (`+in+`)
		ORDER BY s.id ASC
	`, ids...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id video.VideoID
		var source library.Source
		var publisherID sql.NullInt64
		var provider, externalID, name sql.NullString
		if err := rows.Scan(&id, &source.ID, &source.Provider, &source.Title, &source.DurationMS,
			&source.ThumbnailURL, &publisherID, &provider, &externalID, &name,
			&source.HasMedia, &source.HasTranscript); err != nil {
			return err
		}
		if publisherID.Valid {
			source.Publisher = &video.Publisher{
				ID: video.PublisherID(publisherID.Int64), Provider: provider.String,
				ExternalID: externalID.String, Name: name.String,
			}
		}
		item := &items[indices[id]]
		item.Sources = append(item.Sources, source)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	tags, err := tx.QueryContext(ctx, `
		SELECT
			vt.video_id,
			t.id,
			t.name
		FROM video_tags vt
		JOIN tags t
			ON t.id = vt.tag_id
		WHERE vt.video_id IN (`+in+`)
		ORDER BY t.id ASC
	`, ids...)
	if err != nil {
		return err
	}
	defer tags.Close()
	for tags.Next() {
		var id video.VideoID
		var tag video.Tag
		if err := tags.Scan(&id, &tag.ID, &tag.Name); err != nil {
			return err
		}
		item := &items[indices[id]]
		item.Tags = append(item.Tags, tag)
	}
	return tags.Err()
}
