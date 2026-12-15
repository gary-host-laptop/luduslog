-- IGDB exposes a company's country as an ISO 3166-1 numeric code. Keep it
-- alongside the credit so stats can group games by development country.
ALTER TABLE game_companies ADD COLUMN country INTEGER NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS idx_game_companies_country ON game_companies(country);
