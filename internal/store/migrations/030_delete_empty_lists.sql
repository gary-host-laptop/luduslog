DELETE FROM activities
WHERE list_id IN (SELECT l.id FROM lists l WHERE NOT EXISTS (SELECT 1 FROM list_entries le WHERE le.list_id=l.id));
DELETE FROM lists
WHERE NOT EXISTS (SELECT 1 FROM list_entries le WHERE le.list_id=lists.id);
