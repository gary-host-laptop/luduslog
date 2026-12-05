-- Removing a game from a shelf is not a feed post. Drop historical removal
-- events and their canonical posts; the status handler no longer records them.
DELETE FROM comments
WHERE subject_type = 'post'
  AND subject_id IN (
    SELECT p.id FROM posts p
    WHERE p.subject_type = 'activity'
      AND p.subject_id IN (
        SELECT a.id FROM activities a
        WHERE a.type = 'status' AND a.target_name = 'shelf:0'
      )
  );

DELETE FROM posts
WHERE subject_type = 'activity'
  AND subject_id IN (
    SELECT id FROM activities WHERE type = 'status' AND target_name = 'shelf:0'
  );

DELETE FROM activities WHERE type = 'status' AND target_name = 'shelf:0';
