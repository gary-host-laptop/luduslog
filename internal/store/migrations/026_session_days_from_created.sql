-- Sessions are days of play, so backfill older rows that were saved without
-- an explicit day. The creation timestamp is the closest known day.
INSERT OR IGNORE INTO play_session_days(session_id, day)
SELECT ps.id, date(ps.created_at)
FROM play_sessions ps
WHERE ps.created_at IS NOT NULL
  AND ps.created_at <> ''
  AND NOT EXISTS (
    SELECT 1 FROM play_session_days psd WHERE psd.session_id = ps.id
  );
