package sqlite

import (
	"context"
	"database/sql"
	"database/sql/driver"

	"github.com/patrickbrouhard/sillage/internal/video"
	sqliteDriver "modernc.org/sqlite"
)

func init() {
	sqliteDriver.MustRegisterFunction("sillage_canonical_name", &sqliteDriver.FunctionImpl{
		NArgs:         1,
		Deterministic: true,
		VolatileArgs:  true,
		Scalar: func(_ *sqliteDriver.FunctionContext, args []driver.Value) (driver.Value, error) {
			name, _ := args[0].(string)
			// Restituer les octets pour préserver un éventuel NUL dans le nom.
			return []byte(video.CanonicalName(name)), nil
		},
	})
}

// DiscoverTags lit le catalogue complet, compteurs vidéo compris uniquement pour la page.
func (r *TagRepository) DiscoverTags(ctx context.Context, query string, page int64) (video.CatalogPage[video.TagDiscovery], error) {
	predicate, ranking := "1 = 1", "t.id ASC"
	var args []any
	if query != "" {
		// INSTR compare littéralement la clé : % et _ ne sont pas des jokers.
		predicate = "INSTR(t.identity_key, ?1) > 0"
		ranking = "(t.identity_key = ?1) DESC, (INSTR(t.identity_key, ?1) = 1) DESC, t.identity_key ASC, t.id ASC"
		args = []any{query}
	}
	// Le classement borne les entrées avant la lecture des associations.
	return readCatalog(ctx, r.db, page, "tags t", predicate, args, `
		WITH selected AS MATERIALIZED (
			SELECT
				t.id,
				t.name,
				t.identity_key
			FROM tags t
			WHERE `+predicate+`
			ORDER BY `+ranking+`
			LIMIT ? OFFSET ?
		)
		SELECT
			t.id,
			t.name,
			(SELECT COUNT(*) FROM video_tags vt WHERE vt.tag_id = t.id)
		FROM selected t
		ORDER BY `+ranking, func(rows *sql.Rows) (item video.TagDiscovery, err error) {
		err = rows.Scan(&item.ID, &item.Name, &item.VideoCount)
		return
	})
}

// DiscoverPublishers distingue les homonymes et compte chaque vidéo une seule fois.
func (r *PublisherRepository) DiscoverPublishers(ctx context.Context, query, nameKey string, page int64) (video.CatalogPage[video.PublisherDiscovery], error) {
	predicate, ranking := "1 = 1", "p.id ASC"
	var args []any
	if query != "" {
		predicate = `INSTR(p.external_id, ?1) > 0
			OR INSTR(CAST(sillage_canonical_name(p.name) AS TEXT), ?2) > 0`
		ranking = `
			(p.external_id = ?1 OR CAST(sillage_canonical_name(p.name) AS TEXT) = ?2) DESC,
			(INSTR(p.external_id, ?1) = 1 OR INSTR(CAST(sillage_canonical_name(p.name) AS TEXT), ?2) = 1) DESC,
			p.id ASC
		`
		args = []any{query, nameKey}
	}
	return readCatalog(ctx, r.db, page, "publishers p", predicate, args, `
		WITH selected AS MATERIALIZED (
			SELECT
				p.id,
				p.provider,
				p.external_id,
				p.name
			FROM publishers p
			WHERE `+predicate+`
			ORDER BY `+ranking+`
			LIMIT ? OFFSET ?
		)
		SELECT
			p.id,
			p.provider,
			p.external_id,
			p.name,
			(SELECT COUNT(DISTINCT s.video_id) FROM video_sources s WHERE s.publisher_id = p.id)
		FROM selected p
		ORDER BY `+ranking, func(rows *sql.Rows) (item video.PublisherDiscovery, err error) {
		var name sql.NullString
		err = rows.Scan(&item.ID, &item.Provider, &item.ExternalID, &name, &item.VideoCount)
		item.Name = name.String
		return
	})
}

// readCatalog partage l'instantané du total et de la page, sans verrou d'écriture.
func readCatalog[T any](
	ctx context.Context,
	db *sql.DB,
	number int64,
	table, predicate string,
	args []any,
	selectPage string,
	scan func(*sql.Rows) (T, error),
) (video.CatalogPage[T], error) {
	page := video.CatalogPage[T]{Items: make([]T, 0), Number: number}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return page, err
	}
	defer tx.Rollback()

	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM `+table+`
		WHERE `+predicate, args...).Scan(&page.Total); err != nil {
		return page, err
	}
	offset := (number - 1) * video.CatalogPageSize
	if offset >= page.Total {
		return page, tx.Commit()
	}

	rows, err := tx.QueryContext(ctx, selectPage, append(args, video.CatalogPageSize, offset)...)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return page, err
		}
		page.Items = append(page.Items, item)
	}
	if err := rows.Err(); err != nil {
		return page, err
	}
	return page, tx.Commit()
}
