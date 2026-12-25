package web

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"luduslog/internal/models"
	"luduslog/internal/store"
)

func TestProfileGamesLibraryViewSortAndFilters(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	alice, _ := st.CreateUser(ctx, "alice", "alice@example.test", "hash", false)
	bob, _ := st.CreateUser(ctx, "bob", "bob@example.test", "hash", false)
	platform := mustSaveGamePlatform(t, st, "PC")
	switchPlatform := mustSaveGamePlatform(t, st, "Switch")

	alpha := mustSaveGame(t, st, &models.Game{IGDBID: -981, Slug: "alpha-quest", Title: "Alpha Quest", Category: "main_game", ReleaseStatus: "released", ReleaseYear: 2024, Platforms: []models.Platform{{Name: "PC"}}, Tags: []string{"indie", "puzzle"}})
	beta := mustSaveGame(t, st, &models.Game{IGDBID: -982, Slug: "beta-blast", Title: "Beta Blast", Category: "dlc_addon", ReleaseStatus: "released", ReleaseYear: 2025, Platforms: []models.Platform{{Name: "Switch"}}, Tags: []string{"indie", "coop"}})
	gamma := mustSaveGame(t, st, &models.Game{IGDBID: -983, Slug: "gamma-grind", Title: "Gamma Grind", Category: "main_game", ReleaseStatus: "upcoming", ReleaseYear: 2024, Platforms: []models.Platform{{Name: "PC"}}, Tags: []string{"puzzle"}})
	delta := mustSaveGame(t, st, &models.Game{IGDBID: -984, Slug: "delta-drift", Title: "Delta Drift", Category: "remake", ReleaseStatus: "released", ReleaseYear: 2023, Platforms: []models.Platform{{Name: "Switch"}}})

	if _, err := st.CreateLog(ctx, store.LogInput{UserID: alice.ID, GameID: alpha.ID, Name: "Alpha run", Status: "completed", Rating: 9, Review: "Great", Playtime: 10, StartedAt: "2024-03-01", PlatformID: &platform, PlayedOnID: &platform}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateLog(ctx, store.LogInput{UserID: alice.ID, GameID: beta.ID, Name: "Beta run", Status: "played", Rating: 4, Playtime: 30, StartedAt: "2025-06-01", Mastered: true, PlatformID: &platform, PlayedOnID: &switchPlatform}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateLog(ctx, store.LogInput{UserID: alice.ID, GameID: gamma.ID, Name: "Gamma run", Status: "abandoned", Rating: 7, Playtime: 5, StartedAt: "2023-01-01", PlatformID: &switchPlatform, PlayedOnID: &platform}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetCover(ctx, alice.ID, alpha.ID, "/covers/alpha.png"); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveLibraryEntry(ctx, alice.ID, alpha.ID, &platform, "owned", "physical", "Steam", "Deluxe"); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveLibraryEntry(ctx, alice.ID, beta.ID, nil, "owned", "digital", "GOG", "Standard"); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveLibraryEntry(ctx, alice.ID, delta.ID, nil, "rented", "", "", ""); err != nil {
		t.Fatal(err)
	}

	client, _ := authedClient(t, ts, st, alice)

	// The standalone library URL redirects to the profile's Library view.
	noRedirect := &http.Client{Jar: client.Jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := noRedirect.Get(ts.URL + "/library")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/users/alice?tab=games&view=library" {
		t.Fatalf("GET /library = %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}

	// Library view shows only owned entries with their metadata and edit dialog.
	_, library := getBody(t, client, ts.URL+"/users/alice?tab=games&view=library")
	for _, want := range []string{
		"Alpha Quest", "Beta Blast", "Delta Drift", "Steam", "Deluxe", "GOG", "Standard", "Rented", "Physical", "Digital",
		"Edit library", `action="/library"`, `action="/library/remove"`,
		`value="/users/alice?tab=games&amp;view=library"`,
		"profile-games-view-btn",
	} {
		if !strings.Contains(library, want) {
			t.Errorf("library view missing %q", want)
		}
	}
	if strings.Contains(library, "Gamma Grind") {
		t.Error("library view included a game that is not in the library")
	}

	// Games view includes the non-library game and hides library-only metadata.
	_, games := getBody(t, client, ts.URL+"/users/alice?tab=games")
	if !strings.Contains(games, "Gamma Grind") {
		t.Error("games view is missing a logged game outside the library")
	}
	if strings.Count(games, `data-slot="slider-thumb"`) < 2 {
		t.Error("profile rating filter did not use the two-thumb range slider")
	}
	if strings.Contains(games, "Edit library") || strings.Contains(games, "Deluxe") {
		t.Error("games view exposed library-only controls")
	}
	for _, want := range []string{
		`name="released_platform"`, `name="played_platform"`, `name="logged_platform"`,
		`name="status"`, `name="played"`, `name="ownership"`, `name="medium"`,
		`name="year"`, `name="release_year"`, `name="release_status"`,
		`name="rating"`, `name="max_rating"`, `name="mastered"`, `name="custom_cover"`, `name="category"`, `name="tag"`,
		"Released on", "Played on", "Logged on", "Shelf", "Played status", "Ownership", "Medium",
		"Played year", "Release year", "Release status", "User rating", "Mastered",
		"Uses custom cover", "Any category", "Main game", "Tags", "Any tag", "coop",
	} {
		if !strings.Contains(games, want) {
			t.Errorf("games filters missing %q", want)
		}
	}
	for _, unwanted := range []string{`name="playtime"`, `name="review"`, "Has review", "Session tag", "Min playtime"} {
		if strings.Contains(games, unwanted) {
			t.Errorf("games tab still has removed filter %q", unwanted)
		}
	}
	if strings.Contains(games, "ph-sliders-horizontal") || strings.Contains(games, " Options</button>") {
		t.Error("games toolbar still renders the old text Options button")
	}
	for _, want := range []string{
		`data-profile-options-toggle`,
		`ph-caret-down`,
		`h-[38px]! w-[38px]!`,
		`aria-expanded=false`,
		`rotate-180`,
		`data-profile-rating-slider`,
		`range-slider relative flex h-8 items-center`,
	} {
		if !strings.Contains(games, want) {
			t.Errorf("games toolbar/filter markup missing %q", want)
		}
	}
	ratingAt := strings.Index(games, `data-profile-rating`)
	if ratingAt < 0 {
		t.Fatal("rating filter markup missing")
	}
	ratingEnd := strings.Index(games[ratingAt:], `data-profile-rating-slider`)
	if ratingEnd < 0 {
		t.Fatal("rating filter slider missing")
	}
	ratingHTML := games[ratingAt : ratingAt+ratingEnd]
	if strings.Contains(ratingHTML, "h-4") || strings.Contains(ratingHTML, "leading-4") {
		t.Error("rating filter still uses a shorter label than the other filter fields")
	}

	// HTMX swaps must not activate the no-JS fallback controls, which would
	// duplicate form field names after the first in-place update.
	req, err := http.NewRequest(http.MethodGet, ts.URL+"/users/alice?tab=games", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("HX-Request", "true")
	htmxResp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	htmxBody, _ := io.ReadAll(htmxResp.Body)
	htmxResp.Body.Close()
	if strings.Contains(string(htmxBody), `<select name="release_status"`) || strings.Contains(string(htmxBody), `<select name="mastered"`) {
		t.Error("HTMX response included no-JS fallback controls")
	}

	rowMarker := func(slug, title string) string {
		return `href="/games/` + slug + `">` + title + `</a></h2>`
	}
	assertOrder := func(name, body string, first, second [2]string) {
		t.Helper()
		a := strings.Index(body, rowMarker(first[0], first[1]))
		b := strings.Index(body, rowMarker(second[0], second[1]))
		if a < 0 || b < 0 || a >= b {
			t.Errorf("%s: expected %s before %s (indexes %d, %d)", name, first[1], second[1], a, b)
		}
	}

	_, ratingDesc := getBody(t, client, ts.URL+"/users/alice?tab=games&sort=rating")
	assertOrder("rating desc", ratingDesc, [2]string{"alpha-quest", "Alpha Quest"}, [2]string{"gamma-grind", "Gamma Grind"})
	_, ratingAsc := getBody(t, client, ts.URL+"/users/alice?tab=games&sort=rating&dir=asc")
	assertOrder("rating asc", ratingAsc, [2]string{"beta-blast", "Beta Blast"}, [2]string{"gamma-grind", "Gamma Grind"})
	_, titleDesc := getBody(t, client, ts.URL+"/users/alice?tab=games&sort=title&dir=desc")
	assertOrder("title desc", titleDesc, [2]string{"gamma-grind", "Gamma Grind"}, [2]string{"alpha-quest", "Alpha Quest"})
	_, playtimeDesc := getBody(t, client, ts.URL+"/users/alice?tab=games&sort=playtime")
	assertOrder("playtime desc", playtimeDesc, [2]string{"beta-blast", "Beta Blast"}, [2]string{"alpha-quest", "Alpha Quest"})

	// Switching sort keys keeps the effective direction, and the arrow flips it.
	_, titleAscBody := getBody(t, client, ts.URL+"/users/alice?tab=games&sort=title")
	if !strings.Contains(titleAscBody, "dir=asc&amp;sort=rating") {
		t.Error("sort options did not preserve the current ascending direction for rating")
	}
	if !strings.Contains(titleAscBody, "Sorting ascending; click to sort descending") {
		t.Error("direction control did not reflect ascending order")
	}
	_, ratingBody := getBody(t, client, ts.URL+"/users/alice?tab=games&sort=rating")
	if !strings.Contains(ratingBody, "dir=asc&amp;sort=rating") {
		t.Error("direction arrow did not target the flipped rating direction")
	}

	// The visible filter grid applies across platforms, years, status,
	// categories, rating, mastered and custom cover.
	contains := func(body, title string) bool { return strings.Contains(body, title) }
	cases := []struct {
		name  string
		query string
		want  []string
		not   []string
	}{
		{"rating", "rating=8", []string{"Alpha Quest"}, []string{"Gamma Grind", "Beta Blast"}},
		{"rating max", "max_rating=7", []string{"Beta Blast", "Gamma Grind"}, []string{"Alpha Quest", "Delta Drift"}},
		{"rating range", "rating=7&max_rating=9", []string{"Alpha Quest", "Gamma Grind"}, []string{"Beta Blast", "Delta Drift"}},
		{"ownership", "ownership=rented", []string{"Delta Drift"}, []string{"Alpha Quest", "Beta Blast"}},
		{"medium", "medium=digital", []string{"Beta Blast"}, []string{"Alpha Quest", "Delta Drift"}},
		{"played year", "year=2024", []string{"Alpha Quest"}, []string{"Beta Blast", "Gamma Grind"}},
		{"released platform", "released_platform=Switch", []string{"Beta Blast", "Delta Drift"}, []string{"Alpha Quest"}},
		{"played platform", "played_platform=Switch", []string{"Beta Blast"}, []string{"Alpha Quest", "Gamma Grind"}},
		{"logged platform", "logged_platform=PC", []string{"Alpha Quest", "Beta Blast"}, []string{"Gamma Grind"}},
		{"release year", "release_year=2024", []string{"Alpha Quest", "Gamma Grind"}, []string{"Beta Blast"}},
		{"release status", "release_status=upcoming", []string{"Gamma Grind"}, []string{"Alpha Quest", "Beta Blast"}},
		{"category", "category=main_game", []string{"Alpha Quest", "Gamma Grind"}, []string{"Beta Blast", "Delta Drift"}},
		{"category multi", "category=main_game&category=remake", []string{"Alpha Quest", "Gamma Grind", "Delta Drift"}, []string{"Beta Blast"}},
		{"tag", "tag=indie", []string{"Alpha Quest", "Beta Blast"}, []string{"Gamma Grind", "Delta Drift"}},
		{"tag multi", "tag=indie&tag=puzzle", []string{"Alpha Quest"}, []string{"Beta Blast", "Gamma Grind", "Delta Drift"}},
		{"mastered only", "mastered=only", []string{"Beta Blast"}, []string{"Alpha Quest"}},
		{"mastered none", "mastered=none", []string{"Alpha Quest", "Gamma Grind", "Delta Drift"}, []string{"Beta Blast"}},
		{"custom cover only", "custom_cover=only", []string{"Alpha Quest"}, []string{"Gamma Grind"}},
		{"custom cover none", "custom_cover=none", []string{"Beta Blast", "Gamma Grind", "Delta Drift"}, []string{"Alpha Quest"}},
		{"review removed", "review=1", []string{"Alpha Quest", "Beta Blast", "Gamma Grind", "Delta Drift"}, nil},
	}
	for _, tc := range cases {
		_, body := getBody(t, client, ts.URL+"/users/alice?tab=games&"+tc.query)
		for _, title := range tc.want {
			if !contains(body, title) {
				t.Errorf("%s: missing %q", tc.name, title)
			}
		}
		for _, title := range tc.not {
			if contains(body, title) {
				t.Errorf("%s: unexpected %q", tc.name, title)
			}
		}
	}

	// Reset clears filters while keeping the view and sort direction.
	_, resetBody := getBody(t, client, ts.URL+"/users/alice?tab=games&view=library&sort=title&dir=desc&mastered=only")
	if !strings.Contains(resetBody, "/users/alice?dir=desc&amp;sort=title&amp;tab=games&amp;view=library") {
		t.Error("reset did not preserve view and sort direction")
	}

	// Another viewer gets the public Games view: no library toggle or edit controls.
	bobClient, _ := authedClient(t, ts, st, bob)
	_, public := getBody(t, bobClient, ts.URL+"/users/alice?tab=games&view=library")
	if strings.Contains(public, "profile-games-view") || strings.Contains(public, "Edit library") {
		t.Error("non-owner profile exposed library view controls")
	}
	if !strings.Contains(public, "Gamma Grind") {
		t.Error("non-owner view=library did not fall back to the public games list")
	}
}
