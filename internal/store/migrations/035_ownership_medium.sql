-- Split the mixed ownership field into two fields: ownership (Owned, Rented,
-- Borrowed, Subscription, Watched) and medium (Physical, Digital, Lost/Sold).
ALTER TABLE logs ADD COLUMN medium TEXT NOT NULL DEFAULT '';
ALTER TABLE library_entries ADD COLUMN medium TEXT NOT NULL DEFAULT '';

UPDATE logs SET ownership='owned', medium=CASE WHEN ownership IN ('digital','physical') THEN ownership ELSE '' END
WHERE ownership IN ('digital','physical','emulated');

UPDATE library_entries SET ownership='owned', medium=CASE WHEN ownership IN ('digital','physical') THEN ownership ELSE '' END
WHERE ownership IN ('digital','physical','emulated');
