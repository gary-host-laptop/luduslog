-- Unify genres and themes into a single tag concept. kind keeps provenance
-- (genre/theme from IGDB or manual import) without exposing it in the UI.
CREATE TABLE IF NOT EXISTS game_tags (
  game_id INTEGER NOT NULL REFERENCES games(id) ON DELETE CASCADE,
  tag     TEXT NOT NULL,
  kind    TEXT NOT NULL DEFAULT 'tag',
  PRIMARY KEY (game_id, tag)
);
CREATE INDEX IF NOT EXISTS idx_game_tags_tag ON game_tags(tag);
CREATE INDEX IF NOT EXISTS idx_game_tags_kind ON game_tags(kind);

INSERT OR IGNORE INTO game_tags(game_id, tag, kind)
SELECT game_id, genre, 'genre' FROM game_genres WHERE TRIM(genre) <> '';

INSERT OR IGNORE INTO game_tags(game_id, tag, kind)
SELECT game_id, theme, 'theme' FROM game_themes WHERE TRIM(theme) <> '';

DROP TABLE IF EXISTS game_genres;
DROP TABLE IF EXISTS game_themes;
