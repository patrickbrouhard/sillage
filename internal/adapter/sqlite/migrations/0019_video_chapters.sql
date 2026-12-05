ALTER TABLE video_sources
    ADD COLUMN chapter_status TEXT NOT NULL DEFAULT 'unchecked'
    CHECK (chapter_status IN ('unchecked', 'none', 'available'));

CREATE TABLE video_chapters (
    video_source_id INTEGER NOT NULL REFERENCES video_sources(id),
    start_ms INTEGER NOT NULL CHECK (start_ms >= 0),
    end_ms INTEGER CHECK (end_ms > start_ms),
    title TEXT,
    PRIMARY KEY (video_source_id, start_ms)
) WITHOUT ROWID;
