package web

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"luduslog/internal/models"
	"luduslog/internal/store"
)

func TestSearchGamesToolbarAndFilters(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	alice, _ := st.CreateUser(ctx, "alice", "alice@example.test", "hash", false)
	platform := mustSaveGamePlatform(t, st, "PC")

	fireEmblem := mustSaveGame(t, st, &models.Game{IGDBID: -991, Slug: "fire-emblem", Title: "Fire Emblem", Category: "main_game", ReleaseStatus: "released", ReleaseYear: 2003, Platforms: []models.Platform{{Name: "PC"}}, Tags: []string{"tactics"}})
	mustSaveGame(t, st, &models.Game{IGDBID: -992, Slug: "firewatch", Title: "Firewatch", Category: "main_game", ReleaseStatus: "released", ReleaseYear: 2016, Platforms: []models.Platform{{Name: "PC"}}, Tags: []string{"adventure"}})
	if _, err := st.CreateLog(ctx, store.LogInput{UserID: alice.ID, GameID: fireEmblem.ID, Name: "FE run", Status: "completed", Rating: 9, Playtime: 25}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveLibraryEntry(ctx, alice.ID, fireEmblem.ID, &platform, "owned", "physical", "Steam", "Deluxe"); err != nil {
		t.Fatal(err)
	}

	client, _ := authedClient(t, ts, st, alice)
	_, games := getBody(t, client, ts.URL+"/search?q=fire&tab=games")
	for _, want := range []string{
		"profile-games-toolbar",
		`action="/search"`,
		`name="q" value="fire"`,
		`name="tab" value="games"`,
		`data-profile-options-toggle`,
		`data-profile-rating-slider`,
		"Released on", "Shelf", "Played year", "Category", "Played on", "Played status",
		"Release year", "Mastered", "Logged on", "Ownership", "Medium", "Release status",
		"Uses custom cover", "User rating", "Tags", "Reset", "Apply", "2 games shown",
		"profile-games-view",
		"Fire Emblem", "Firewatch",
	} {
		if !strings.Contains(games, want) {
			t.Errorf("search games toolbar missing %q", want)
		}
	}
	// The toolbar must follow the search tabs and precede the results heading.
	tabsAt := strings.Index(games, `data-slot="link-tabs"`)
	toolbarAt := strings.Index(games, "profile-games-toolbar")
	resultsAt := strings.Index(games, "<h2>Games</h2>")
	if tabsAt < 0 || toolbarAt < 0 || resultsAt < 0 || !(tabsAt < toolbarAt && toolbarAt < resultsAt) {
		t.Errorf("search toolbar position wrong: tabs=%d toolbar=%d results=%d", tabsAt, toolbarAt, resultsAt)
	}

	// Other search tabs must not render the games toolbar.
	for _, tab := range []string{"reviews", "people", "lists"} {
		_, other := getBody(t, client, ts.URL+"/search?q=fire&tab="+tab)
		if strings.Contains(other, "profile-games-toolbar") {
			t.Errorf("%s tab rendered the games toolbar", tab)
		}
	}

	// Library view and user-specific filters apply across the whole result set.
	_, library := getBody(t, client, ts.URL+"/search?q=fire&tab=games&view=library")
	if !strings.Contains(library, "Fire Emblem") || strings.Contains(library, "Firewatch") {
		t.Error("search library view did not restrict results to the user's library")
	}
	if !strings.Contains(library, `name="view" value="library"`) || !strings.Contains(library, "1 game shown") {
		t.Error("search library view did not preserve view state or count")
	}
	_, tagged := getBody(t, client, ts.URL+"/search?q=fire&tab=games&tag=tactics")
	if !strings.Contains(tagged, "Fire Emblem") || strings.Contains(tagged, "Firewatch") {
		t.Error("search tag filter did not narrow results")
	}
	_, empty := getBody(t, client, ts.URL+"/search?q=fire&tab=games&tag=adventure&ownership=owned")
	if strings.Contains(empty, "Fire Emblem") || strings.Contains(empty, "Firewatch") {
		t.Error("search ownership filter did not narrow results")
	}
	if !strings.Contains(empty, "No games match these filters") || !strings.Contains(empty, "resetting") {
		t.Error("empty filtered search did not explain how to reset filters")
	}

	// Reset preserves q/tab but drops view and filters; view links preserve them.
	_, filtered := getBody(t, client, ts.URL+"/search?q=fire&tab=games&view=library&tag=tactics")
	if !strings.Contains(filtered, `href="/search?q=fire&amp;tab=games"`) {
		t.Error("reset link did not preserve only query and tab")
	}
	if !strings.Contains(filtered, `href="/search?q=fire&amp;tab=games&amp;tag=tactics"`) || !strings.Contains(filtered, `href="/search?q=fire&amp;tab=games&amp;tag=tactics&amp;view=library"`) {
		t.Error("search view toggle links did not preserve filters")
	}

	// A signed-out visitor still sees catalog filters but not the library view switch.
	req, err := http.NewRequest(http.MethodGet, ts.URL+"/search?q=fire&tab=games&release_year=2016", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("guest search status = %d", resp.StatusCode)
	}
	body := readBody(t, resp)
	if !strings.Contains(body, "profile-games-toolbar") || !strings.Contains(body, "Firewatch") || strings.Contains(body, "Fire Emblem") {
		t.Error("guest search toolbar/filter did not work as expected")
	}
	if strings.Contains(body, "profile-games-view") {
		t.Error("guest search exposed the library view switch")
	}
}
