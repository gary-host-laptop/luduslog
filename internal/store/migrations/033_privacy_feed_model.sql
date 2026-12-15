-- Follow events no longer produce public timeline entries.
DELETE FROM activities WHERE type = 'follow';

-- Users who used the old master switch keep their whole stream private.
INSERT OR IGNORE INTO activity_visibility(user_id, kind, visibility)
SELECT u.id, k.kind, 'private'
FROM users u
JOIN (
  SELECT 'review' AS kind UNION ALL
  SELECT 'log' UNION ALL
  SELECT 'session' UNION ALL
  SELECT 'list' UNION ALL
  SELECT 'rating' UNION ALL
  SELECT 'like' UNION ALL
  SELECT 'shelf'
) k
WHERE u.hide_activity = 1;

DELETE FROM activity_visibility WHERE kind = 'follow';

ALTER TABLE users DROP COLUMN hide_activity;
