-- Reviews belong to a playthrough again. Each log may carry its own review,
-- with a title independent of the log name. Ratings stay per log too; the
-- game-level rating is synced from the chosen log in application code.

ALTER TABLE logs ADD COLUMN review_title TEXT NOT NULL DEFAULT '';

DROP VIEW IF EXISTS review_logs;
DROP TABLE IF EXISTS review_likes;
DROP TABLE IF EXISTS review_legacy_logs;
DROP TABLE IF EXISTS game_reviews;

UPDATE games SET reviews = (
  SELECT COUNT(*) FROM logs l
  WHERE l.game_id = games.id AND l.review <> '' AND l.draft = 0 AND l.deleted_at IS NULL
);

UPDATE games SET popularity = (
  SELECT COUNT(*) FROM statuses st
  WHERE st.game_id = games.id AND (COALESCE(st.shelf, '') <> '' OR st.played > 0)
) + 2 * (
  SELECT COUNT(*) FROM game_likes gl WHERE gl.game_id = games.id
) + 3 * (
  SELECT COUNT(*) FROM logs l
  WHERE l.game_id = games.id AND l.review <> '' AND l.draft = 0 AND l.deleted_at IS NULL
);
