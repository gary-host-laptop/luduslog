package web

import (
	"context"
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

	alpha := mustSaveGame(t, st, &models.Game{IGDBID: -981, Slug: "alpha-quest", Title: "Alpha Quest", Category: "main_game", ReleaseStatus: "released"})
	beta := mustSaveGame(t, st, &models.Game{IGDBID: -982, Slug: "beta-blast", Title: "Beta Blast", Category: "main_game", ReleaseStatus: "released"})
	gamma := mustSaveGame(t, st, &models.Game{IGDBID: -983, Slug: "gamma-grind", Title: "Gamma Grind", Category: "main_game", ReleaseStatus: "released"})
	delta := mustSaveGame(t, st, &models.Game{IGDBID: -984, Slug: "delta-drift", Title: "Delta Drift", Category: "main_game", ReleaseStatus: "released"})

	if _, err := st.CreateLog(ctx, store.LogInput{UserID: alice.ID, GameID: alpha.ID, Name: "Alpha run", Status: "completed", Rating: 9, Review: "Great", Playtime: 10, StartedAt: "2024-03-01"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateLog(ctx, store.LogInput{UserID: alice.ID, GameID: beta.ID, Name: "Beta run", Status: "played", Rating: 4, Playtime: 30, StartedAt: "2025-06-01"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateLog(ctx, store.LogInput{UserID: alice.ID, GameID: gamma.ID, Name: "Gamma run", Status: "abandoned", Rating: 7, Playtime: 5, StartedAt: "2023-01-01"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveLibraryEntry(ctx, alice.ID, alpha.ID, &platform, "owned", "Steam", "Deluxe"); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveLibraryEntry(ctx, alice.ID, beta.ID, nil, "digital", "GOG", "Standard"); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveLibraryEntry(ctx, alice.ID, delta.ID, nil, "rented", "", ""); err != nil {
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
		"Alpha Quest", "Beta Blast", "Delta Drift", "Steam", "Deluxe", "GOG", "Standard", "Rented",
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
	if strings.Contains(games, "Edit library") || strings.Contains(games, "Deluxe") {
		t.Error("games view exposed library-only controls")
	}
	if !strings.Contains(games, "User rating") || !strings.Contains(games, "Played year") || !strings.Contains(games, "Has review") {
		t.Error("sort/filter menu is missing the rating, year, or review controls")
	}
	if strings.Contains(games, `name="tag"`) || strings.Contains(games, `name="playtime"`) {
		t.Error("removed tag/playtime filters are still present")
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

	// Rating, played-year, and review filters are inside the sort menu and apply.
	_, byRating := getBody(t, client, ts.URL+"/users/alice?tab=games&rating=8")
	if !strings.Contains(byRating, "Alpha Quest") || strings.Contains(byRating, "Gamma Grind") {
		t.Error("user rating filter did not apply")
	}
	_, byYear := getBody(t, client, ts.URL+"/users/alice?tab=games&year=2024")
	if !strings.Contains(byYear, "Alpha Quest") || strings.Contains(byYear, "Beta Blast") || strings.Contains(byYear, "Gamma Grind") {
		t.Error("played year filter did not apply")
	}
	_, byReview := getBody(t, client, ts.URL+"/users/alice?tab=games&review=1")
	if !strings.Contains(byReview, "Alpha Quest") || strings.Contains(byReview, "Beta Blast") {
		t.Error("has review filter did not apply")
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
