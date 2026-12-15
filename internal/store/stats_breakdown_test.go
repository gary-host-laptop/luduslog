package store

import (
	"context"
	"testing"

	"luduslog/internal/models"
)

// TestStatsBreakdowns exercises the Filmaffinity-style aggregations: shelf
// counts, every log for play status, ten valuation buckets, and the decade,
// country (developer, publisher fallback) and genre sections.
func TestStatsBreakdowns(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)
	alice, err := st.CreateUser(ctx, "breakdownalice", "breakdown@example.test", "hash", false)
	if err != nil {
		t.Fatal(err)
	}
	save := func(g *models.Game) *models.Game {
		saved, err := st.SaveGame(ctx, g)
		if err != nil {
			t.Fatal(err)
		}
		return saved
	}
	rpgUS := save(&models.Game{IGDBID: -801, Slug: "breakdown-rpg-us", Title: "RPG US", ReleaseStatus: "released",
		ReleaseYear: 2015, Genres: []string{"RPG"}, Tags: []string{"RPG"},
		Companies: []models.CompanyRole{{Name: "US Dev", Role: "developer", Country: 840}}})
	actionUS := save(&models.Game{IGDBID: -802, Slug: "breakdown-action-us", Title: "Action US", ReleaseStatus: "released",
		ReleaseYear: 2012, Genres: []string{"RPG", "Action"}, Tags: []string{"RPG", "Action"},
		Companies: []models.CompanyRole{{Name: "US Dev", Role: "developer", Country: 840}}})
	actionJP := save(&models.Game{IGDBID: -803, Slug: "breakdown-action-jp", Title: "Action JP", ReleaseStatus: "released",
		ReleaseYear: 1999, Genres: []string{"Action"}, Tags: []string{"Action"},
		Companies: []models.CompanyRole{{Name: "JP Dev", Role: "developer", Country: 392}}})
	backlog := save(&models.Game{IGDBID: -804, Slug: "breakdown-backlog", Title: "Backlog", ReleaseStatus: "released",
		ReleaseYear: 2018, Genres: []string{"RPG"}, Tags: []string{"RPG"},
		Companies: []models.CompanyRole{{Name: "JP Dev", Role: "developer", Country: 392}}})
	publisherFR := save(&models.Game{IGDBID: -805, Slug: "breakdown-publisher", Title: "Publisher Only", ReleaseStatus: "released",
		ReleaseYear: 2021, Genres: []string{"Action"}, Tags: []string{"Action"},
		Companies: []models.CompanyRole{{Name: "FR Publisher", Role: "publisher", Country: 250}}})

	log := func(game *models.Game, status string, rating float64) {
		if _, err := st.CreateLog(ctx, LogInput{UserID: alice.ID, GameID: game.ID, Status: status, Rating: rating}); err != nil {
			t.Fatal(err)
		}
	}
	setShelf := func(game *models.Game, shelf string) {
		if err := st.SetShelf(ctx, alice.ID, game.ID, shelf); err != nil {
			t.Fatal(err)
		}
	}

	log(rpgUS, "completed", 8)
	log(rpgUS, "replayed", 0)
	setShelf(rpgUS, "played")
	log(actionUS, "abandoned", 6)
	setShelf(actionUS, "played")
	log(actionJP, "shelved", 10)
	setShelf(actionJP, "played")
	log(backlog, "played", 4)
	setShelf(backlog, "backlog")
	log(publisherFR, "played", 5)
	setShelf(publisherFR, "played")

	stats, err := st.StatsFor(ctx, alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stats.GamesPlayed != 4 || stats.GamesBacklog != 1 || stats.ShelfTotal != 5 {
		t.Fatalf("shelf counts = played %d backlog %d total %d", stats.GamesPlayed, stats.GamesBacklog, stats.ShelfTotal)
	}

	// Play status counts every log, including two runs of the same game.
	if stats.PlayStatusTotal != 6 {
		t.Fatalf("play status total = %d, want 6", stats.PlayStatusTotal)
	}
	statusCount := map[string]int{}
	for _, b := range stats.PlayStatuses {
		statusCount[b.Key] = b.Count
	}
	if statusCount["completed"] != 1 || statusCount["replayed"] != 1 || statusCount["abandoned"] != 1 ||
		statusCount["shelved"] != 1 || statusCount["played"] != 2 {
		t.Fatalf("play status counts = %+v", stats.PlayStatuses)
	}

	if len(stats.Valuation) != 10 {
		t.Fatalf("valuation has %d buckets, want 10", len(stats.Valuation))
	}
	valuation := map[int]int{}
	for _, b := range stats.Valuation {
		valuation[b.Value] = b.Count
	}
	if stats.ValuationTotal != 4 || valuation[5] != 1 || valuation[6] != 1 || valuation[8] != 1 || valuation[10] != 1 || valuation[4] != 0 {
		t.Fatalf("valuation = %+v total %d", stats.Valuation, stats.ValuationTotal)
	}

	sections := map[string]StatSection{}
	for _, s := range stats.Sections {
		sections[s.Column] = s
	}
	check := func(column, label string, wantCount int, wantAvg float64) {
		t.Helper()
		for _, row := range sections[column].Rows {
			if row.Label != label {
				continue
			}
			if row.Count != wantCount || row.AvgRating != wantAvg {
				t.Fatalf("%s %q = count %d avg %.2f, want %d %.2f", column, label, row.Count, row.AvgRating, wantCount, wantAvg)
			}
			return
		}
		t.Fatalf("%s missing %q in %+v", column, label, sections[column].Rows)
	}
	check("Years", "2010 – 2019", 2, 7)
	check("Years", "1990 – 1999", 1, 10)
	check("Years", "2020 – 2029", 1, 5)
	check("Country", "United States", 2, 7)
	check("Country", "Japan", 1, 10)
	check("Country", "France", 1, 5) // publisher fallback
	check("Genre", "RPG", 2, 7)
	check("Genre", "Action", 3, 7)
}
