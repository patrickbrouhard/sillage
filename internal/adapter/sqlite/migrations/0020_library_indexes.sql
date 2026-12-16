-- Couvre le tri d'ajout dans les deux sens et les tests de présence par vidéo.
CREATE INDEX ix_videos_created_at_id
    ON videos(created_at, id);

CREATE INDEX ix_media_files_video_id
    ON media_files(video_id);
