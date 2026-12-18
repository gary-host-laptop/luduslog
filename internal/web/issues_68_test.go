package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"luduslog/internal/models"
	"luduslog/internal/store"
)

func TestUnifiedTimelinePagesAndFilters(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	alice, _ := st.CreateUser(ctx, "alice", "alice@example.test", "hash", false)
	bob, _ := st.CreateUser(ctx, "bob", "bob@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{IGDBID: -6811, Slug: "timeline-web", Title: "Timeline Web", ReleaseStatus: "released"})

	review, err := st.CreateLog(ctx, store.LogInput{UserID: alice.ID, GameID: game.ID, Review: "Timeline review body", Rating: 8, Status: "played"})
	if err != nil {
		t.Fatal(err)
	}
	bare, err := st.CreateLog(ctx, store.LogInput{UserID: alice.ID, GameID: game.ID, Status: "completed"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateSession(ctx, store.SessionInput{LogID: bare.ID, Note: "Timeline session body", NotePrivacy: "everyone", Playtime: 2, Days: []string{"2026-03-02"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddActivity(ctx, alice.ID, "status", &game.ID, nil, nil, "backlog:1", "public"); err != nil {
		t.Fatal(err)
	}
	if err := st.AddActivity(ctx, alice.ID, "liked", &game.ID, nil, nil, "", "public"); err != nil {
		t.Fatal(err)
	}
	if err := st.AddActivity(ctx, alice.ID, "rated", &game.ID, nil, nil, "8", "public"); err != nil {
		t.Fatal(err)
	}
	if err := st.Follow(ctx, alice.ID, bob.ID); err != nil {
		t.Fatal(err)
	}
	client, sess := authedClient(t, ts, st, alice)

	code, body := getBody(t, client, ts.URL+"/users/alice")
	if code != http.StatusOK {
		t.Fatalf("profile overview = %d", code)
	}
	for _, want := range []string{
		"Activity", "reviewed <a href=\"/games/timeline-web\">Timeline Web</a>", "completed <a href=\"/games/timeline-web\">Timeline Web</a>", "played a session",
		"added <a href=\"/games/timeline-web\">Timeline Web</a> to Backlog",
		"liked <a href=\"/games/timeline-web\">Timeline Web</a>",
		"rated <a href=\"/games/timeline-web\">Timeline Web</a>",
		"Timeline review body", "Timeline session body",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("activity page missing %q", want)
		}
	}
	if strings.Contains(body, ">Journal<") || strings.Contains(body, ">Activity</a>") || strings.Contains(body, "tab=activity") || strings.Contains(body, "journal_view") {
		t.Error("Journal or Activity tab still rendered")
	}

	noRedirect := &http.Client{Jar: client.Jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	redirect, err := noRedirect.Get(ts.URL + "/users/alice?tab=activity&kind=sessions")
	if err != nil {
		t.Fatal(err)
	}
	redirect.Body.Close()
	if redirect.StatusCode != http.StatusFound || redirect.Header.Get("Location") != "/users/alice?kind=sessions" {
		t.Fatalf("legacy activity redirect = %d %q", redirect.StatusCode, redirect.Header.Get("Location"))
	}
	redirect, err = noRedirect.Get(ts.URL + "/users/alice?tab=logs")
	if err != nil {
		t.Fatal(err)
	}
	redirect.Body.Close()
	if redirect.StatusCode != http.StatusFound || redirect.Header.Get("Location") != "/users/alice?kind=logs" {
		t.Fatalf("legacy journal redirect = %d %q", redirect.StatusCode, redirect.Header.Get("Location"))
	}

	_, reviews := getBody(t, client, ts.URL+"/users/alice?kind=reviews")
	if !strings.Contains(reviews, "Timeline review body") || strings.Contains(reviews, "Timeline session body") {
		t.Error("review filter included the wrong kinds")
	}
	_, logs := getBody(t, client, ts.URL+"/users/alice?kind=logs")
	if !strings.Contains(logs, "completed <a href=\"/games/timeline-web\">Timeline Web</a>") || strings.Contains(logs, "Timeline review body") {
		t.Error("log filter included the wrong kinds")
	}
	_, sessions := getBody(t, client, ts.URL+"/users/alice?kind=sessions")
	if !strings.Contains(sessions, "Timeline session body") || strings.Contains(sessions, "Timeline review body") {
		t.Error("session filter included the wrong kinds")
	}
	_, calendar := getBody(t, client, ts.URL+"/users/alice?view=calendar&month=2026-03")
	if !strings.Contains(calendar, " played") || strings.Contains(calendar, "Timeline session body") {
		t.Error("calendar toggle did not render only the month grid")
	}

	// Shelf events carry their on/off state and render old rows generically.
	if got := postStatus(t, noRedirect, ts.URL+"/games/timeline-web/status", url.Values{"_csrf": {sess.CSRF}, "flag": {"playing"}, "on": {"1"}}); got != http.StatusSeeOther {
		t.Fatalf("status post = %d", got)
	}
	var target string
	st.DB.QueryRowContext(ctx, `SELECT target_name FROM activities WHERE user_id=? AND type='status' ORDER BY id DESC LIMIT 1`, alice.ID).Scan(&target)
	if target != "playing:1" {
		t.Fatalf("status activity target = %q", target)
	}

	// The review URL stays valid after the fold.
	if _, err := st.LogByID(ctx, review.ID); err != nil {
		t.Fatal(err)
	}
}

func TestTimelineFeedVisibilityAndPrivacySettings(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	alice, _ := st.CreateUser(ctx, "alice", "alice@example.test", "hash", false)
	bob, _ := st.CreateUser(ctx, "bob", "bob@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{IGDBID: -6812, Slug: "bob-private-game", Title: "Bob Private Game", ReleaseStatus: "released"})
	if err := st.Follow(ctx, alice.ID, bob.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateLog(ctx, store.LogInput{UserID: bob.ID, GameID: game.ID, Status: "completed"}); err != nil {
		t.Fatal(err)
	}
	aliceClient, aliceSess := authedClient(t, ts, st, alice)

	_, home := getBody(t, aliceClient, ts.URL+"/feed")
	if !strings.Contains(home, "Bob Private Game") {
		t.Fatal("feed did not include an approved follow")
	}
	if err := st.SetActivityVisibility(ctx, bob.ID, map[string]string{"log": "private"}); err != nil {
		t.Fatal(err)
	}
	_, home = getBody(t, aliceClient, ts.URL+"/feed")
	if strings.Contains(home, "Bob Private Game") {
		t.Fatal("private log leaked into the feed")
	}

	// Privacy settings save all seven kinds and reject invalid values.
	noRedirect := &http.Client{Jar: aliceClient.Jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	values := url.Values{"_csrf": {aliceSess.CSRF}, "activity_review": {"everyone"}, "activity_log": {"followers"}, "activity_session": {"private"}, "activity_list": {"everyone"}, "activity_rating": {"private"}, "activity_like": {"followers"}, "activity_shelf": {"everyone"}}
	if got := postStatus(t, noRedirect, ts.URL+"/settings/privacy", values); got != http.StatusSeeOther {
		t.Fatalf("privacy save = %d", got)
	}
	visibility, err := st.ActivityVisibility(ctx, alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if visibility["log"] != "followers" || visibility["session"] != "private" {
		t.Fatalf("visibility not saved: %+v", visibility)
	}
	if _, ok := visibility["follow"]; ok {
		t.Fatalf("follow visibility should be gone: %+v", visibility)
	}
	_, settings := getBody(t, aliceClient, ts.URL+"/settings?tab=privacy")
	if !strings.Contains(settings, "Activity visibility") || !strings.Contains(settings, `name="activity_review"`) {
		t.Error("privacy settings matrix missing")
	}
	if strings.Contains(settings, `name="activity_follow"`) || strings.Contains(settings, `name="hide_activity"`) || strings.Contains(settings, `name="adult_optin"`) {
		t.Error("privacy settings still contain removed controls")
	}
	if !strings.Contains(settings, `data-align-trigger="false"`) || strings.Contains(settings, `data-align-trigger="true"`) {
		t.Error("settings selects should open below their trigger instead of overlaying it")
	}
	_, prefs := getBody(t, aliceClient, ts.URL+"/settings?tab=preferences")
	if !strings.Contains(prefs, `name="adult_optin"`) {
		t.Error("preferences missing adult content opt-in")
	}
	bad := url.Values{"_csrf": {aliceSess.CSRF}}
	for _, kind := range store.ActivityKinds {
		bad.Set("activity_"+kind, "everyone")
	}
	bad.Set("activity_log", "friends")
	if got := postStatus(t, noRedirect, ts.URL+"/settings/privacy", bad); got != http.StatusSeeOther {
		t.Fatalf("invalid privacy save = %d", got)
	}
	if got, _ := st.ActivityVisibility(ctx, alice.ID); got["log"] != "followers" {
		t.Fatalf("invalid value overwrote visibility: %+v", got)
	}
}

func TestFeedTabShowsFollowedTimeline(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	alice, _ := st.CreateUser(ctx, "alice", "alice@example.test", "hash", false)
	bob, _ := st.CreateUser(ctx, "bob", "bob@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{IGDBID: -6814, Slug: "feed-tab-game", Title: "Feed Tab Game", ReleaseStatus: "released"})
	if err := st.Follow(ctx, alice.ID, bob.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateLog(ctx, store.LogInput{UserID: bob.ID, GameID: game.ID, Status: "completed"}); err != nil {
		t.Fatal(err)
	}
	client, _ := authedClient(t, ts, st, alice)

	code, body := getBody(t, client, ts.URL+"/feed")
	if code != http.StatusOK {
		t.Fatalf("feed = %d", code)
	}
	for _, want := range []string{
		`>Home</a>`, "Activity from you and the people you follow",
		"Feed Tab Game", "completed <a href=\"/games/feed-tab-game\">Feed Tab Game</a>", `kind=sessions`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("feed missing %q", want)
		}
	}

	if err := st.SetActivityVisibility(ctx, bob.ID, map[string]string{"log": "private"}); err != nil {
		t.Fatal(err)
	}
	_, body = getBody(t, client, ts.URL+"/feed")
	if strings.Contains(body, "Feed Tab Game") {
		t.Fatal("private followed activity leaked into the feed")
	}

	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := noRedirect.Get(ts.URL + "/feed")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login?next=/feed" {
		t.Fatalf("anonymous feed = %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestGamePageSessionCreatesAutoLog(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	alice, _ := st.CreateUser(ctx, "alice", "alice@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{IGDBID: -6813, Slug: "session-entry-game", Title: "Session Entry Game", ReleaseStatus: "released"})
	client, sess := authedClient(t, ts, st, alice)
	_, page := getBody(t, client, ts.URL+"/games/session-entry-game")
	for _, unwanted := range []string{"Log a play session", "Play sessions", `action="/games/session-entry-game/sessions"`} {
		if strings.Contains(page, unwanted) {
			t.Fatalf("game page still exposes a session entry: %q", unwanted)
		}
	}
	noRedirect := &http.Client{Jar: client.Jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := noRedirect.PostForm(ts.URL+"/games/session-entry-game/sessions", url.Values{
		"_csrf": {sess.CSRF}, "note": {"Session from the game page"}, "playtime": {"1.5"},
		"privacy": {"everyone"}, "days": {"2026-04-01"}, "tags": {"first"},
	})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("game session create = %d", resp.StatusCode)
	}
	l, err := st.SessionLogFor(ctx, alice.ID, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !l.AutoCreated {
		t.Fatal("game page session did not create an auto log")
	}
	sessions, _ := st.SessionsFor(ctx, l.ID)
	if len(sessions) != 1 || sessions[0].Note != "Session from the game page" {
		t.Fatalf("sessions = %+v", sessions)
	}
	_, activity := getBody(t, client, ts.URL+"/users/alice?kind=logs")
	if strings.Contains(activity, "logged a game") {
		t.Error("auto-created container log rendered as a log card")
	}
	_, sessionsPage := getBody(t, client, ts.URL+"/users/alice?kind=sessions")
	if !strings.Contains(sessionsPage, "Session from the game page") {
		t.Error("game-page session missing from Activity")
	}
}

func TestFeedSkipsBareLogsAndLabelsOutcomes(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	alice, _ := st.CreateUser(ctx, "alice", "alice@example.test", "hash", false)
	bob, _ := st.CreateUser(ctx, "bob", "bob@example.test", "hash", false)
	bareGame := mustSaveGame(t, st, &models.Game{IGDBID: -6815, Slug: "bare-log-game", Title: "Bare Log Game", ReleaseStatus: "released"})
	doneGame := mustSaveGame(t, st, &models.Game{IGDBID: -6816, Slug: "done-log-game", Title: "Done Log Game", ReleaseStatus: "released"})
	if err := st.Follow(ctx, alice.ID, bob.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateLog(ctx, store.LogInput{UserID: bob.ID, GameID: bareGame.ID, Status: "playing"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateLog(ctx, store.LogInput{UserID: bob.ID, GameID: doneGame.ID, Status: "completed"}); err != nil {
		t.Fatal(err)
	}
	client, _ := authedClient(t, ts, st, alice)

	code, feed := getBody(t, client, ts.URL+"/feed")
	if code != http.StatusOK {
		t.Fatalf("feed = %d", code)
	}
	if strings.Contains(feed, "/users/bob/logs/bare-log-game") {
		t.Error("bare played log rendered as a feed card")
	}
	if !strings.Contains(feed, `completed <a href="/games/done-log-game">Done Log Game</a>`) {
		t.Error("completed log is missing its outcome-aware action")
	}
	if !strings.Contains(feed, "/users/bob/logs/done-log-game") {
		t.Error("completed log is missing its log link")
	}

	code, logs := getBody(t, client, ts.URL+"/feed?kind=logs")
	if code != http.StatusOK {
		t.Fatalf("logs feed = %d", code)
	}
	if strings.Contains(logs, "/users/bob/logs/bare-log-game") {
		t.Error("bare played log rendered in the logs filter")
	}
	if !strings.Contains(logs, `completed <a href="/games/done-log-game">Done Log Game</a>`) {
		t.Error("logs filter dropped the completed log")
	}
}
