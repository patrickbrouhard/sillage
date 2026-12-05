package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/patrickbrouhard/sillage/internal/video"
)

// ReplaceChapters publie la liste et son état dans la même transaction d'écriture.
func (r *VideoRepository) ReplaceChapters(ctx context.Context, videoID video.VideoID, sourceID video.VideoSourceID, set video.ChapterSet) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := replaceChapters(ctx, tx, videoID, sourceID, set); err != nil {
		return err
	}
	return tx.Commit()
}

// replaceChapters vérifie l'appartenance avant de toucher aux lignes de la source.
func replaceChapters(ctx context.Context, tx *sql.Tx, videoID video.VideoID, sourceID video.VideoSourceID, set video.ChapterSet) error {
	status := set.State()
	if (status == video.ChaptersAvailable) != (len(set.Items) > 0) {
		return fmt.Errorf("chapter state does not match list")
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE video_sources
		SET chapter_status = ?
		WHERE video_id = ? AND id = ?
	`, status, videoID, sourceID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return video.ErrVideoSourceNotFound
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM video_chapters WHERE video_source_id = ?", sourceID); err != nil {
		return err
	}
	for _, chapter := range set.Items {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO video_chapters (video_source_id, start_ms, end_ms, title)
			VALUES (?, ?, ?, ?)
		`, sourceID, chapter.StartMS, chapter.EndMS, chapter.Title); err != nil {
			return err
		}
	}
	return nil
}

// readChapters complète les sources déjà chargées, sans les croiser avec les associations.
func readChapters(ctx context.Context, tx *sql.Tx, v *video.Video) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT
			s.id,
			s.chapter_status,
			c.start_ms,
			c.end_ms,
			c.title
		FROM video_sources s
		LEFT JOIN video_chapters c
			ON c.video_source_id = s.id
		WHERE s.video_id = ?
		ORDER BY
			s.id,
			c.start_ms
	`, v.ID)
	if err != nil {
		return err
	}
	defer rows.Close()

	// L'instantané contient les mêmes sources par ID croissant que queryVideos.
	i := 0
	for rows.Next() {
		var sourceID video.VideoSourceID
		var status video.ChapterStatus
		var start sql.NullInt64
		var end *int64
		var title *string
		if err := rows.Scan(&sourceID, &status, &start, &end, &title); err != nil {
			return err
		}
		if v.Sources[i].ID != sourceID {
			i++
		}
		set := &v.Sources[i].Chapters
		// La valeur zéro et l'état stocké unchecked représentent le même résultat.
		if status != video.ChaptersUnchecked {
			set.Status = status
		}
		// Une ligne de jointure suffit à représenter les sources sans chapitres.
		if start.Valid {
			set.Items = append(set.Items, video.Chapter{StartMS: start.Int64, EndMS: end, Title: title})
		}
	}
	return rows.Err()
}
