CREATE TABLE IF NOT EXISTS domain_allows (
  domain     TEXT PRIMARY KEY,
  reason     TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);

ALTER TABLE users DROP COLUMN federation;
ALTER TABLE users DROP COLUMN fed_statuses;
ALTER TABLE users DROP COLUMN fed_reviews;
ALTER TABLE users DROP COLUMN fed_lists;
