package web

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"luduslog/internal/models"
	"luduslog/internal/store"
)

func TestSettingsHierarchyCopyAndPrivacyLayout(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	alice, _ := st.CreateUser(ctx, "alice", "alice@example.test", "hash", false)
	client, _ := authedClient(t, ts, st, alice)

	code, profile := getBody(t, client, ts.URL+"/settings")
	if code != http.StatusOK {
		t.Fatalf("settings = %d", code)
	}
	for _, gone := range []string{
		"Optional. Your handle stays " + alice.Username,
		"Optional. Your handle stays",
		"(games played)",
	} {
		if strings.Contains(profile, gone) {
			t.Errorf("profile settings still contains removed copy %q", gone)
		}
	}
	if !strings.Contains(profile, `<h1 class="mb-0">Settings</h1>`) {
		t.Error("settings page missing h1")
	}
	for _, h2 := range []string{
		`<h2 class="mb-2 text-[1.15rem]">Profile</h2>`,
		`<h2 class="m-0 text-[1.15rem]">Highlights</h2>`,
	} {
		if !strings.Contains(profile, h2) {
			t.Errorf("profile settings missing %s", h2)
		}
	}
	for _, field := range []string{"display_name", "bio", "avatar_upload", "header_upload", "links"} {
		re := regexp.MustCompile(`(?s)<h3[^>]*>\s*<label[^>]*for="` + field + `"[^>]*>.*?</label>\s*</h3>`)
		if !re.MatchString(profile) {
			t.Errorf("profile field %s is not wrapped in an h3 heading", field)
		}
	}
	for _, title := range []string{"Trophy", "Widgets", "Favourite games"} {
		if !strings.Contains(profile, ">"+title+"</h3>") {
			t.Errorf("profile settings missing h3 %q", title)
		}
	}
	for _, field := range []string{"overview_widget_1", "overview_widget_2"} {
		re := regexp.MustCompile(`(?s)<h4[^>]*>\s*<label[^>]*for="` + field + `"[^>]*>.*?</label>\s*</h4>`)
		if !re.MatchString(profile) {
			t.Errorf("widget field %s is not wrapped in an h4 heading", field)
		}
	}
	for _, slug := range []string{"widget_1_review_id", "widget_1_list_id"} {
		re := regexp.MustCompile(`(?s)<h4[^>]*>\s*<label[^>]*for="` + slug + `"[^>]*>.*?</label>\s*</h4>`)
		if !re.MatchString(profile) {
			t.Errorf("widget subfield %s is not wrapped in an h4 heading", slug)
		}
	}

	code, account := getBody(t, client, ts.URL+"/settings?tab=account")
	if code != http.StatusOK {
		t.Fatalf("account settings = %d", code)
	}
	if strings.Contains(account, "Signed in as") {
		t.Error("account settings still shows the signed-in-as line")
	}
	emailLabel := regexp.MustCompile(`(?s)<label[^>]*for="email"[^>]*>.*?</label>`).FindString(account)
	if !strings.Contains(emailLabel, "Email") || !strings.Contains(emailLabel, "unverified") {
		t.Errorf("email label should carry the verification badge: %q", emailLabel)
	}

	code, privacy := getBody(t, client, ts.URL+"/settings?tab=privacy")
	if code != http.StatusOK {
		t.Fatalf("privacy settings = %d", code)
	}
	for _, gone := range []string{
		"Private means only you. Followers means approved followers. Everyone means anyone on this instance and federated followers. Hiding likes does not remove them from game like counts.",
		"Default session note privacy",
		`name="note_privacy"`,
		"Journal logs",
		"Play sessions",
	} {
		if strings.Contains(privacy, gone) {
			t.Errorf("privacy settings still contains removed content %q", gone)
		}
	}
	order := []string{
		`for="activity-log"`,
		`for="activity-session"`,
		`for="activity-shelf"`,
		`for="activity-rating"`,
		`for="activity-review"`,
		`for="activity-list"`,
		`for="activity-like"`,
		`for="comment_privacy"`,
	}
	last := -1
	for _, token := range order {
		i := strings.Index(privacy, token)
		if i < 0 {
			t.Fatalf("privacy settings missing %q", token)
		}
		if i <= last {
			t.Errorf("privacy settings order wrong at %q", token)
		}
		last = i
	}
	if !strings.Contains(privacy, ">Logs</label>") || !strings.Contains(privacy, ">Sessions</label>") {
		t.Error("activity visibility labels were not renamed to Logs and Sessions")
	}

	code, prefs := getBody(t, client, ts.URL+"/settings?tab=preferences")
	if code != http.StatusOK {
		t.Fatalf("preferences settings = %d", code)
	}
	for _, gone := range []string{
		"Set a target for games played this year. Use 0 to hide the goal from your profile.",
		"Used when you create a new log without choosing a status.",
		"(games played)",
	} {
		if strings.Contains(prefs, gone) {
			t.Errorf("preferences settings still contains removed copy %q", gone)
		}
	}
}

func TestSessionPrivacyFollowsActivityVisibility(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	alice, _ := st.CreateUser(ctx, "alice", "alice@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{IGDBID: -6840, Slug: "session-privacy-game", Title: "Session Privacy Game", ReleaseStatus: "released"})
	log, err := st.CreateLog(ctx, store.LogInput{UserID: alice.ID, GameID: game.ID, Status: "playing"})
	if err != nil {
		t.Fatal(err)
	}
	client, sess := authedClient(t, ts, st, alice)
	plain := noRedirectClient(client)

	setVisibility := func(sessionVisibility string) {
		t.Helper()
		values := url.Values{"_csrf": {sess.CSRF}, "comment_privacy": {"everyone"}}
		for _, kind := range store.ActivityKinds {
			visibility := "everyone"
			if kind == "session" {
				visibility = sessionVisibility
			}
			values.Set("activity_"+kind, visibility)
		}
		if got := postStatus(t, plain, ts.URL+"/settings/privacy", values); got != http.StatusSeeOther {
			t.Fatalf("privacy save = %d", got)
		}
	}
	createSession := func(note string) string {
		t.Helper()
		values := url.Values{"_csrf": {sess.CSRF}, "note": {note}, "playtime": {"1"}, "days": {"2026-05-01"}}
		if got := postStatus(t, plain, ts.URL+"/logs/"+itoa(log.ID)+"/sessions", values); got != http.StatusSeeOther {
			t.Fatalf("session create = %d", got)
		}
		sessions, err := st.SessionsFor(ctx, log.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(sessions) == 0 {
			t.Fatal("session was not saved")
		}
		return sessions[len(sessions)-1].NotePrivacy
	}

	setVisibility("private")
	if got := createSession("private session"); got != "none" {
		t.Errorf("private Session visibility produced note privacy %q, want none", got)
	}
	setVisibility("followers")
	if got := createSession("followers session"); got != "friends" {
		t.Errorf("followers Session visibility produced note privacy %q, want friends", got)
	}
	setVisibility("everyone")
	if got := createSession("everyone session"); got != "everyone" {
		t.Errorf("everyone Session visibility produced note privacy %q, want everyone", got)
	}

	// Saving privacy without the removed note_privacy field must not erase the
	// legacy column used by exports/imports.
	if _, err := st.DB.ExecContext(ctx, `UPDATE users SET note_privacy='none' WHERE id=?`, alice.ID); err != nil {
		t.Fatal(err)
	}
	setVisibility("everyone")
	var stored string
	if err := st.DB.QueryRowContext(ctx, `SELECT note_privacy FROM users WHERE id=?`, alice.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != "none" {
		t.Errorf("privacy save erased stored note_privacy: %q", stored)
	}
}
