-- Playthrough timing now distinguishes the main story from a completionist
-- run. Total playtime and the existing finish/master timings stay as they are.

ALTER TABLE logs ADD COLUMN time_to_extras REAL NOT NULL DEFAULT 0;
