-- Couvre les recherches par compte et les sondes d'existence par compte et vidéo.
CREATE INDEX ix_video_sources_publisher_video
    ON video_sources(publisher_id, video_id);

DROP INDEX ix_video_sources_publisher_id;
