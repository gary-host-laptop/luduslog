-- Backfill: games on the playing shelf should always have a playthrough log.
-- Create a minimal auto-created log for any playing-shelf game that has no
-- non-draft log. auto_created keeps it out of the feed/timeline.
INSERT INTO logs (
  user_id, game_id, name, status, auto_created, draft, created_at, updated_at
)
SELECT
  st.user_id,
  st.game_id,
  COALESCE(g.title, 'Game') || ' log',
  'playing',
  1,
  0,
  strftime('%Y-%m-%dT%H:%M:%SZ', 'now'),
  strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
FROM statuses st
JOIN games g ON g.id = st.game_id
WHERE st.shelf = 'playing'
  AND NOT EXISTS (
    SELECT 1 FROM logs l
    WHERE l.user_id = st.user_id
      AND l.game_id = st.game_id
      AND l.deleted_at IS NULL
      AND l.draft = 0
  );
