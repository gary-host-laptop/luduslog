package web

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"luduslog/internal/models"
	"luduslog/internal/store"
)

func TestIssue73EditorPage(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	user, _ := st.CreateUser(ctx, "editoruser", "editoruser@example.test", "hash", false)
	platform := mustSaveGamePlatform(t, st, "PC")
	mustSaveGamePlatform(t, st, "Nintendo 3DS")
	game := mustSaveGame(t, st, &models.Game{IGDBID: -7302, Slug: "editor-game", Title: "Editor Game", Category: "main_game", ReleaseStatus: "released", Platforms: []models.Platform{{Name: "PC"}}})
	first, _ := st.CreateLog(ctx, store.LogInput{UserID: user.ID, GameID: game.ID, Name: "First run", ReviewTitle: "A full review", Status: "completed", Rating: 8, Review: "Body", PlatformID: &platform})
	second, _ := st.CreateLog(ctx, store.LogInput{UserID: user.ID, GameID: game.ID, Name: "Second run", Status: "replayed", Rating: 6, Mastered: true})
	client, sess := authedClient(t, ts, st, user)

	code, body := getBody(t, client, ts.URL+"/games/editor-game/log")
	if code != http.StatusOK {
		t.Fatalf("log editor = %d", code)
	}
	for _, want := range []string{
		`class="log-editor-head `, `data-log-tabs`,
		`data-log-tab="logs"`, `data-log-panel="logs"`, `data-log-tab="journal"`, `data-log-panel="journal"`,
		`data-log-tab="review"`, `data-log-panel="review"`, `data-log-tab="library"`, `data-log-panel="library"`,
		`name="rating"`, `name="primary_rating"`, `name="status"`,
		`name="review_title"`, `name="review"`, `name="spoiler"`, `name="draft"`,
		`name="platform_id"`, `name="played_on_id"`, `name="language"`,
		`name="playtime_hours"`, `name="playtime_minutes"`,
		`name="time_to_finish_hours"`, `name="time_to_finish_minutes"`,
		`name="time_to_extras_hours"`, `name="time_to_extras_minutes"`,
		`name="time_to_master_hours"`, `name="time_to_master_minutes"`, `name="sync_sessions"`,
		`name="difficulty"`, `name="replay"`, `name="mastered"`,
		`class="game-strip `, `action="/games/editor-game/status"`, `action="/games/editor-game/game"`,
		`name="shelf"`, `name="played"`, `data-played-stepper`, `data-played-step="-1"`, `data-played-step="1"`, `data-played-input`,
		">Log</button>", ">Log</h2>", "Edit this particular log",
		">Review</h2>", `log-review-form grid gap-4`,
		"Journal", ">Session</h2>", `data-journal-calendar`, `data-calendar-month`, `data-calendar-year`,
		`data-calendar-prev`, `data-calendar-next`, `id="session-day-dialog"`, `data-session-save-switch`,
		"Nintendo 3DS",
		`action="/logs/` + itoa(first.ID) + `/edit"`,
		`action="/logs/` + itoa(first.ID) + `/review"`,
		`action="/logs/` + itoa(first.ID) + `/delete"`,
		`href="/logs/` + itoa(first.ID) + `/edit?tab=logs" aria-current="page"`,
		`href="/logs/` + itoa(second.ID) + `/edit?tab=logs"`,
		`class="log-chip log-chip-add `, "Add log",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("editor missing %q", want)
		}
	}
	for _, unwanted := range []string{"No logs yet", `data-log-tab="play"`, `data-log-panel="play"`, `name="game_shelf"`, `name="edition_game_id"`, `log-chip-more`, `<option value="playing"`, `<option value="backlog"`, `<option value="wishlist"`, "Game tab"} {
		if strings.Contains(body, unwanted) {
			t.Errorf("editor still renders old layout: %q", unwanted)
		}
	}
	if strings.Index(body, `class="log-chipbar `) > strings.Index(body, `log-tabs `) {
		t.Error("log chips are not above the tabs")
	}
	if strings.Index(body, `class="game-strip `) > strings.Index(body, `log-tabs `) {
		t.Error("the game strip is not outside the tabs")
	}
	if strings.Index(body, `name="rating"`) > strings.Index(body, `data-log-panel="journal"`) {
		t.Error("rating is not in the Logs panel")
	}
	if strings.Index(body, `name="review_title"`) < strings.Index(body, `data-log-panel="review"`) {
		t.Error("review fields are not in the Review panel")
	}
	if strings.Index(body, ">Review</h2>") > strings.Index(body, `log-review-form grid gap-4`) {
		t.Error("review heading is inside the card")
	}
	if !hasCheckedInput(body, `value="8"`) {
		t.Error("editor is not showing this playthrough's rating")
	}
	if hasCheckedInput(body, `value="6"`) {
		t.Error("editor is showing another playthrough's rating")
	}
	if strings.Index(body, `href="/logs/`+itoa(first.ID)+`/edit?tab=logs"`) > strings.Index(body, `href="/logs/`+itoa(second.ID)+`/edit?tab=logs"`) {
		t.Error("log chips are not oldest first")
	}

	// Log-bar rename changes only the title.
	if got := postStatus(t, noRedirectClient(client), ts.URL+"/logs/"+itoa(second.ID)+"/rename", url.Values{
		"_csrf": {sess.CSRF}, "name": {"  Renamed run  "},
	}); got != http.StatusSeeOther {
		t.Fatalf("rename = %d", got)
	}
	renamed, _ := st.LogByID(ctx, second.ID)
	if renamed.Name != "Renamed run" {
		t.Fatalf("renamed log = %q", renamed.Name)
	}
	if renamed.Status != "replayed" || renamed.Rating != 6 {
		t.Fatalf("rename changed other fields: %+v", renamed)
	}

	// The default played status fills in when a create omits the field.
	if err := st.UpdateProfile(ctx, user.ID, store.ProfileUpdate{DefaultPlayedStatus: "shelved"}); err != nil {
		t.Fatal(err)
	}
	if got := postStatus(t, noRedirectClient(client), ts.URL+"/games/editor-game/log", url.Values{
		"_csrf": {sess.CSRF}, "name": {"Default status run"},
	}); got != http.StatusSeeOther {
		t.Fatalf("create with default status = %d", got)
	}
	latest, _ := st.LatestLogFor(ctx, user.ID, game.ID)
	if latest.Status != "shelved" {
		t.Fatalf("default status = %q, want shelved", latest.Status)
	}

	// Session tags are capped at eight.
	if got := postStatus(t, noRedirectClient(client), ts.URL+"/logs/"+itoa(second.ID)+"/sessions", url.Values{
		"_csrf": {sess.CSRF}, "note": {"Ten tags"}, "days": {"2026-06-01"}, "tags": {"a,b,c,d,e,f,g,h,i,j"},
	}); got != http.StatusSeeOther {
		t.Fatalf("session create = %d", got)
	}
	sessions, _ := st.SessionsFor(ctx, second.ID)
	if len(sessions) != 1 || len(sessions[0].Tags) != 8 {
		t.Fatalf("session tags = %+v, want 8", sessions)
	}

	// Delete all data clears logs, sessions, library and status.
	if err := st.SaveLibraryEntry(ctx, user.ID, game.ID, &platform, "owned", "physical", "Steam", "Deluxe"); err != nil {
		t.Fatal(err)
	}
	if got := postStatus(t, noRedirectClient(client), ts.URL+"/logs/"+itoa(second.ID)+"/delete-all", url.Values{
		"_csrf": {sess.CSRF},
	}); got != http.StatusSeeOther {
		t.Fatalf("delete all = %d", got)
	}
	if logs, _ := st.UserGameLogs(ctx, user.ID, game.ID, true); len(logs) != 0 {
		t.Fatalf("delete all left %d logs", len(logs))
	}
	if _, err := st.LibraryEntry(ctx, user.ID, game.ID); err == nil {
		t.Fatal("delete all left a library entry")
	}
	if status, _ := st.StatusFor(ctx, user.ID, game.ID); status.Played != 0 || status.Playing || status.Backlog || status.Wishlist {
		t.Fatalf("delete all left status %+v", status)
	}
}

func divBlockContaining(s, marker string) string {
	markerAt := strings.Index(s, marker)
	if markerAt < 0 {
		return ""
	}
	start := strings.LastIndex(s[:markerAt], "<div")
	if start < 0 {
		return ""
	}
	depth := 0
	for i := start; i < len(s); {
		switch {
		case strings.HasPrefix(s[i:], "<div"):
			depth++
			i += len("<div")
		case strings.HasPrefix(s[i:], "</div>"):
			depth--
			i += len("</div>")
			if depth == 0 {
				return s[start:i]
			}
		default:
			i++
		}
	}
	return ""
}

func TestIssue73EditorSheetLayout(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	user, _ := st.CreateUser(ctx, "sheetuser", "sheetuser@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{IGDBID: -7308, Slug: "sheet-game", Title: "Sheet Game", Category: "main_game", ReleaseStatus: "released"})
	client, _ := authedClient(t, ts, st, user)

	code, body := getBody(t, client, ts.URL+"/games/"+game.Slug+"/log")
	if code != http.StatusOK {
		t.Fatalf("log editor = %d", code)
	}
	logsStart := strings.Index(body, `data-log-panel="logs"`)
	logsEnd := strings.Index(body, `data-log-panel="journal"`)
	libraryStart := strings.Index(body, `data-log-panel="library"`)
	libraryEnd := strings.Index(body, `data-log-panel="review"`)
	if logsStart < 0 || logsEnd < logsStart || libraryStart < 0 || libraryEnd < libraryStart {
		t.Fatal("editor panels were not rendered in the expected order")
	}
	logs, library := body[logsStart:logsEnd], body[libraryStart:libraryEnd]
	for _, panel := range []struct {
		name string
		html string
	}{{"logs", logs}, {"library", library}} {
		for _, want := range []string{`log-sheet`, `log-fields`} {
			if !strings.Contains(panel.html, want) {
				t.Errorf("%s panel missing %q", panel.name, want)
			}
		}
	}
	if !strings.Contains(logs, `class="log-band `) {
		t.Error("logs panel missing its band")
	}
	card := strings.Index(logs, `log-sheet log-sheet-card `)
	actions := strings.Index(logs, `class="log-panel-actions `)
	if card < 0 || actions < 0 || actions > card {
		t.Error("the Log save and delete actions should sit in the Log header, not below the card")
	}
	if strings.Contains(logs, `data-slot="button-group"`) {
		t.Error("the Log actions should not use a joined button group")
	}
	if !strings.Contains(library, `log-sheet log-sheet-card `) {
		t.Error("the Library panel should use the editor content card")
	}
	if strings.Contains(library, `name="cover_url"`) || strings.Contains(library, "Custom cover") {
		t.Error("the Library panel should not render the custom cover field yet")
	}
	if !strings.Contains(logs, `name="sync_sessions"`) {
		t.Error("logs panel missing the session playtime option")
	}
	primaryAt := strings.Index(logs, `name="primary_rating"`)
	syncAt := strings.Index(logs, `name="sync_sessions"`)
	replayAt := strings.Index(logs, `name="replay"`)
	masteredAt := strings.Index(logs, `name="mastered"`)
	if primaryAt < 0 || syncAt < 0 || replayAt < 0 || masteredAt < 0 || !(primaryAt < replayAt && replayAt < masteredAt) {
		t.Errorf("edit toggles out of order: primary=%d sync=%d replay=%d mastered=%d", primaryAt, syncAt, replayAt, masteredAt)
	}
	for _, want := range []string{`class="log-rating-row `, `class="log-rating flex h-8`, `class="quick-rate log-rate m-0 flex h-8`, `log-rating-clear relative m-0`} {
		if !strings.Contains(logs, want) {
			t.Errorf("rating control missing %q", want)
		}
	}
	for _, want := range []string{`class="log-toggle-row log-toggle-field col-span-4 grid grid-cols-4`, `class="col-start-3 max-[640px]:col-span-2`, `class="col-start-4 grid grid-cols-2`, `log-sync-field`} {
		if !strings.Contains(logs, want) {
			t.Errorf("toggle row missing %q", want)
		}
	}
	if !strings.Contains(logs, `<span class="log-field-label m-0 text-sm font-bold tracking-[0.04em] text-muted-foreground" aria-hidden="true">&nbsp;</span>`) {
		t.Error("sync sessions toggle is missing its alignment spacer")
	}
	if !strings.Contains(library, `class="log-panel-actions `) || !strings.Contains(library, `form="library-form"`) {
		t.Error("library panel missing its header save action")
	}
	for _, want := range []string{`log-title-field`, `class="log-rating-row `, `class="log-toggle-row `, `class="log-duration-pair `, `focus-visible:ring-0`, `name="primary_rating"`} {
		if !strings.Contains(logs, want) {
			t.Errorf("logs panel missing %q", want)
		}
	}
	if got := strings.Count(logs, "focus-visible:ring-0"); got < 8 {
		t.Errorf("duration inputs missing focus-ring reset: count=%d, want 8", got)
	}
	if got := strings.Count(logs, "composer-time-part "); got != 8 {
		t.Errorf("log editor split duration fields = %d, want 8", got)
	}
	if got := strings.Count(logs, "h-full"); got != 8 {
		t.Errorf("log duration inputs not filling their wrappers: count=%d, want 8", got)
	}
	if got := strings.Count(logs, "log-duration-part "); got != 8 {
		t.Errorf("log editor duration field markers = %d, want 8", got)
	}
	for _, unit := range []string{`>hours</span>`, `>minutes</span>`} {
		if !strings.Contains(logs, unit) {
			t.Errorf("log duration fields missing unit %q", unit)
		}
	}
	if strings.Contains(logs, `class="log-band-row `) {
		t.Error("the Logs panel still pairs game-level bands with playthrough bands")
	}
	order := []string{
		`for="log-name"`, `name="rating"`, `name="primary_rating"`, `name="replay"`, `name="mastered"`,
		`for="started_at"`, `for="finished_at"`, `for="played_on_id"`, `for="status"`,
		`name="time_to_finish_hours"`, `name="time_to_extras_hours"`, `for="platform_id"`, `for="language"`,
		`name="time_to_master_hours"`, `name="playtime_hours"`, `name="sync_sessions"`, `for="difficulty"`,
	}
	prev := -1
	for _, want := range order {
		at := strings.Index(logs, want)
		if at <= prev {
			t.Errorf("log field %q is missing or out of order", want)
			break
		}
		prev = at
	}
	for _, gone := range []string{`>This playthrough</h2>`, `>Time</h2>`, `>Play details</h2>`} {
		if strings.Contains(logs, gone) {
			t.Errorf("Logs panel still has separate section %s", gone)
		}
	}
	for _, gone := range []string{"Add to list", "Delete all data", "<h2>Your copy</h2>", "Your copy's edition label"} {
		if strings.Contains(library, gone) {
			t.Errorf("library panel still renders %q", gone)
		}
	}
	strip := body[strings.Index(body, `class="game-strip `):logsStart]
	if !strings.Contains(strip, `action="/games/`+game.Slug+`/status"`) || !strings.Contains(strip, `action="/games/`+game.Slug+`/game"`) {
		t.Error("the game strip does not post to the status and game-save routes separately")
	}
	if !strings.Contains(strip, `name="shelf"`) || !strings.Contains(strip, `name="played"`) {
		t.Error("the game strip is missing the shelf menu or Times played")
	}
	header := body[strings.Index(body, `class="log-editor-head `):strings.Index(body, `class="log-chipbar `)]
	if !strings.Contains(header, `data-game-save`) || !strings.Contains(header, `data-game-save-status`) {
		t.Error("the Times played form is not set up to save on change")
	}
	if !strings.Contains(header, `class="game-played-stepper `) || strings.Contains(header, `data-slot="button-group"`) {
		t.Error("the Times played counter is not a single integrated control")
	}
	if strings.Index(header, `class="log-editor-actions `) > strings.Index(header, `class="game-strip `) {
		t.Error("the game strip is not below the header actions")
	}
	if strings.Index(header, "<h1") > strings.Index(header, "log-editor-crumb") {
		t.Error("the game title/year/log crumb is not below the log title")
	}
	if strings.Contains(header, "Save review") {
		t.Error("the header still has a Save review button")
	}
	if !strings.Contains(body, `data-unsaved-guard`) || !strings.Contains(body, `id="unsaved-dialog"`) {
		t.Error("the editor is not set up to warn about unsaved changes")
	}
	if strings.Contains(body, "relative m-auto") || !strings.Contains(body, "game-action-dialog") {
		t.Error("unsaved dialog should stay centered via the shared action dialog surface")
	}
	if strings.Contains(body, `class="dialog-close `) {
		t.Error("the unsaved-changes dialog still has a close button")
	}
	if !strings.Contains(body, "Use as game rating") || strings.Contains(body, "Use this rating as the game rating") {
		t.Error("the game rating checkbox label is wrong")
	}
}

func TestIssue73JournalCalendarAndSessionDays(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	user, _ := st.CreateUser(ctx, "journaluser", "journaluser@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{IGDBID: -7399, Slug: "journal-game", Title: "Journal Game", Category: "main_game", ReleaseStatus: "released", ReleaseYear: 2024})
	log, err := st.CreateLog(ctx, store.LogInput{UserID: user.ID, GameID: game.ID, Status: "completed"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateSession(ctx, store.SessionInput{LogID: log.ID, Note: "Boss day", Playtime: 2, Days: []string{"2024-02-02"}}); err != nil {
		t.Fatal(err)
	}
	client, sess := authedClient(t, ts, st, user)

	_, body := getBody(t, client, ts.URL+"/logs/"+itoa(log.ID)+"/edit?tab=journal")
	for _, want := range []string{
		`data-journal-calendar`, `data-calendar-month`, `data-calendar-year`,
		`data-calendar-prev`, `data-calendar-next`, `data-min-year="2024"`,
		`data-journal-days="2024-02-02"`, `data-day="2024-02-02"`,
		`data-session-entry`, `data-session-days="2024-02-02"`, `id="session-day-dialog"`,
		`data-session-save-switch`, `value="2024"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("journal editor missing %q", want)
		}
	}
	if strings.Contains(body, "Add a session") {
		t.Error("journal still has the old Add a session panel")
	}
	for _, unwanted := range []string{"Days played", `type="date" name="days"`} {
		if strings.Contains(body, unwanted) {
			t.Errorf("journal editor still shows %q", unwanted)
		}
	}
	if !strings.Contains(body, `type="hidden" name="days" value="2024-02-02"`) {
		t.Error("journal session form does not carry its day as a hidden field")
	}

	noRedirect := noRedirectClient(client)
	values := url.Values{"_csrf": {sess.CSRF}, "note": {"No day"}}
	if got := postStatus(t, noRedirect, ts.URL+"/logs/"+itoa(log.ID)+"/sessions", values); got != http.StatusSeeOther {
		t.Fatalf("session without a day = %d", got)
	}
	sessions, _ := st.SessionsFor(ctx, log.ID)
	if len(sessions) != 1 {
		t.Fatalf("session without a day was saved: %+v", sessions)
	}

	fetchValues := url.Values{"_csrf": {sess.CSRF}, "note": {"Fetch day"}, "days": {"2024-02-03"}}
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/logs/"+itoa(log.ID)+"/sessions", strings.NewReader(fetchValues.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Requested-With", "fetch")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	reply, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(reply), `"id":`) || !strings.Contains(string(reply), "2024-02-03") {
		t.Fatalf("fetch session create = %d %s", resp.StatusCode, reply)
	}
	sessions, _ = st.SessionsFor(ctx, log.ID)
	var fetched *models.Session
	for i := range sessions {
		if sessions[i].Note == "Fetch day" {
			fetched = &sessions[i]
		}
	}
	if len(sessions) != 2 || fetched == nil || len(fetched.Days) != 1 || fetched.Days[0] != "2024-02-03" {
		t.Fatalf("fetch session days = %+v", sessions)
	}
}

func TestIssue73GameStripSavesShelfAndPlayed(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	user, _ := st.CreateUser(ctx, "gamestatususer", "gamestatususer@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{IGDBID: -7307, Slug: "gamestatus-game", Title: "Game Status Game", Category: "main_game", ReleaseStatus: "released"})
	log, err := st.CreateLog(ctx, store.LogInput{UserID: user.ID, GameID: game.ID, Status: "played"})
	if err != nil {
		t.Fatal(err)
	}
	client, sess := authedClient(t, ts, st, user)
	plain := noRedirectClient(client)
	back := "/games/" + game.Slug + "/log?log=" + itoa(log.ID) + "&tab=logs"

	// The shelf menu saves on selection without touching the play counter.
	if got := postStatus(t, plain, ts.URL+"/games/"+game.Slug+"/status", url.Values{
		"_csrf": {sess.CSRF}, "shelf": {"playing"}, "return_to": {back},
	}); got != http.StatusSeeOther {
		t.Fatalf("save shelf = %d", got)
	}
	status, _ := st.StatusFor(ctx, user.ID, game.ID)
	if status.Shelf != "playing" || status.Played != 1 || status.Backlog || status.Wishlist {
		t.Fatalf("shelf not saved: %+v", status)
	}

	// Save game changes only Times played.
	if got := postStatus(t, plain, ts.URL+"/games/"+game.Slug+"/game", url.Values{
		"_csrf": {sess.CSRF}, "played": {"3"}, "return_to": {back},
	}); got != http.StatusSeeOther {
		t.Fatalf("save game = %d", got)
	}
	status, _ = st.StatusFor(ctx, user.ID, game.ID)
	if status.Played != 3 || status.Shelf != "playing" {
		t.Fatalf("game save did not keep the shelf or set the count: %+v", status)
	}

	// The editor's auto-save posts the same form without navigating away.
	ajaxValues := url.Values{"_csrf": {sess.CSRF}, "played": {"4"}, "return_to": {back}}
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/games/"+game.Slug+"/game", strings.NewReader(ajaxValues.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Requested-With", "fetch")
	resp, err := plain.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("auto-save game = %d", resp.StatusCode)
	}
	status, _ = st.StatusFor(ctx, user.ID, game.ID)
	if status.Played != 4 || status.Shelf != "playing" {
		t.Fatalf("auto-save did not keep the shelf or set the count: %+v", status)
	}

	// Saving the playthrough does not change the game-level shelf or count.
	if got := postStatus(t, plain, ts.URL+"/logs/"+itoa(log.ID)+"/edit", url.Values{
		"_csrf": {sess.CSRF}, "name": {"First run"}, "status": {"completed"}, "rating": {"8"},
	}); got != http.StatusSeeOther {
		t.Fatalf("save log = %d", got)
	}
	status, _ = st.StatusFor(ctx, user.ID, game.ID)
	if status.Played != 4 || status.Shelf != "playing" {
		t.Fatalf("saving a log changed game-level data: %+v", status)
	}

	// Not on a shelf clears the shelf and keeps the count.
	if got := postStatus(t, plain, ts.URL+"/games/"+game.Slug+"/status", url.Values{
		"_csrf": {sess.CSRF}, "shelf": {""}, "return_to": {back},
	}); got != http.StatusSeeOther {
		t.Fatalf("clear shelf = %d", got)
	}
	status, _ = st.StatusFor(ctx, user.ID, game.ID)
	if status.Shelf != "" || status.Played != 4 {
		t.Fatalf("shelf was not cleared without changing the play count: %+v", status)
	}
}

func TestIssue73MinutePrecisionDurations(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	user, _ := st.CreateUser(ctx, "minutesuser", "minutesuser@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{IGDBID: -7309, Slug: "minutes-game", Title: "Minutes Game", Category: "main_game", ReleaseStatus: "released"})
	client, sess := authedClient(t, ts, st, user)

	values := url.Values{
		"_csrf":                  {sess.CSRF},
		"status":                 {"completed"},
		"playtime_hours":         {"1"},
		"playtime_minutes":       {"30"},
		"time_to_finish_hours":   {"12"},
		"time_to_finish_minutes": {"15"},
		"time_to_extras_hours":   {"20"},
		"time_to_extras_minutes": {"45"},
		"time_to_master_hours":   {"30"},
		"time_to_master_minutes": {"45"},
	}
	if got := postStatus(t, noRedirectClient(client), ts.URL+"/games/"+game.Slug+"/log", values); got != http.StatusSeeOther {
		t.Fatalf("submit with minute durations = %d", got)
	}
	log, err := st.LatestLogFor(ctx, user.ID, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if log.Playtime != 1.5 || log.TimeToFinish != 12.25 || log.TimeToExtras != 20.75 || log.TimeToMaster != 30.75 {
		t.Fatalf("durations = %v / %v / %v / %v, want 1.5 / 12.25 / 20.75 / 30.75", log.Playtime, log.TimeToFinish, log.TimeToExtras, log.TimeToMaster)
	}

	_, body := getBody(t, client, ts.URL+"/logs/"+itoa(log.ID)+"/edit?tab=logs")
	for _, want := range []string{
		`name="playtime_hours" value="1"`, `name="playtime_minutes" value="30"`,
		`name="time_to_finish_hours" value="12"`, `name="time_to_finish_minutes" value="15"`,
		`name="time_to_extras_hours" value="20"`, `name="time_to_extras_minutes" value="45"`,
		`name="time_to_master_hours" value="30"`, `name="time_to_master_minutes" value="45"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("edit form missing %q", want)
		}
	}
}

func TestIssue73LogChipsEmptyAndAddStates(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	user, _ := st.CreateUser(ctx, "chipuser", "chipuser@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{IGDBID: -7306, Slug: "chip-game", Title: "Chip Game", Category: "main_game", ReleaseStatus: "released"})
	client, _ := authedClient(t, ts, st, user)

	code, body := getBody(t, client, ts.URL+"/games/chip-game/log")
	if code != http.StatusOK {
		t.Fatalf("empty editor = %d", code)
	}
	for _, want := range []string{
		`class="log-chip active `,
		"Log 1", `aria-disabled="true"`, "Save this log before adding another",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("empty editor missing %q", want)
		}
	}
	if strings.Contains(body, "No logs yet") {
		t.Error("empty editor still offers No logs yet")
	}

	if _, err := st.CreateLog(ctx, store.LogInput{UserID: user.ID, GameID: game.ID, Name: "Saved", Status: "played"}); err != nil {
		t.Fatal(err)
	}
	_, body = getBody(t, client, ts.URL+"/games/chip-game/log?new=1&tab=journal")
	if !strings.Contains(body, `>New log</a>`) || !strings.Contains(body, "Save this log before adding another") {
		t.Error("new-log editor does not show an active unsaved chip with a disabled add button")
	}
	_, body = getBody(t, client, ts.URL+"/games/chip-game/log")
	if !strings.Contains(body, `class="log-chip log-chip-add `) {
		t.Error("saved-log editor does not offer Add log")
	}
	if strings.Contains(body, "Save this log before adding another") {
		t.Error("saved-log editor still disables Add log")
	}
}

func TestIssue73LogPageFiltersAndProfileGames(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	user, _ := st.CreateUser(ctx, "filteruser", "filteruser@example.test", "hash", false)
	platform := mustSaveGamePlatform(t, st, "Switch")
	game := mustSaveGame(t, st, &models.Game{IGDBID: -7303, Slug: "filter-game", Title: "Filter Game", Category: "main_game", ReleaseStatus: "released", Platforms: []models.Platform{{Name: "Switch"}}, Tags: []string{"coop"}})
	if _, err := st.CreateLog(ctx, store.LogInput{UserID: user.ID, GameID: game.ID, Name: "Completed run", Status: "completed", Rating: 9, Review: "great", PlatformID: &platform}); err != nil {
		t.Fatal(err)
	}
	replay, _ := st.CreateLog(ctx, store.LogInput{UserID: user.ID, GameID: game.ID, Name: "Replay run", Status: "replayed", Rating: 4})
	client, _ := authedClient(t, ts, st, user)

	_, body := getBody(t, client, ts.URL+"/users/filteruser/logs/filter-game?status=replayed")
	if !strings.Contains(body, "Replay run") || strings.Contains(body, "Completed run") {
		t.Fatal("status filter did not isolate the replayed log")
	}
	_, listed := getBody(t, client, ts.URL+"/users/filteruser/logs/filter-game")
	if strings.Count(listed, "2 / 5") != 1 || strings.Contains(listed, "4.5 / 5") {
		t.Fatal("log page should show the central game rating once, not a per-log rating")
	}

	// The profile Games tab exposes status/rating/platform filters and rows.
	code, gamesTab := getBody(t, client, ts.URL+"/users/filteruser?tab=games")
	if code != http.StatusOK {
		t.Fatalf("games tab = %d", code)
	}
	for _, want := range []string{"Filter Game", `name="status"`, `name="played"`, `name="released_platform"`, `name="played_platform"`, `name="logged_platform"`, `name="ownership"`, `name="mastered"`, `name="custom_cover"`, `name="release_year"`, `name="release_status"`, `name="category"`, `name="tag"`, "User rating", "Played year", "Release year", "Release status", "Tags", "Open log"} {
		if !strings.Contains(gamesTab, want) {
			t.Errorf("games tab missing %q", want)
		}
	}
	for _, unwanted := range []string{`name="playtime"`, `name="review"`, "Has review", "Session tag", "Min playtime"} {
		if strings.Contains(gamesTab, unwanted) {
			t.Errorf("games tab still has removed filter %q", unwanted)
		}
	}
	_, filtered := getBody(t, client, ts.URL+"/users/filteruser?tab=games&status=played")
	if strings.Contains(filtered, "Filter Game") {
		t.Fatal("games shelf filter ignored played status")
	}
	_ = replay
}

func TestIssue73ExportImportRoundTrip(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	user, _ := st.CreateUser(ctx, "exportuser", "exportuser@example.test", "hash", false)
	platform := mustSaveGamePlatform(t, st, "PC")
	game := mustSaveGame(t, st, &models.Game{IGDBID: -7304, Slug: "export-game", Title: "Export Game", Category: "main_game", ReleaseStatus: "released", Platforms: []models.Platform{{Name: "PC"}}})
	log, err := st.CreateLog(ctx, store.LogInput{
		UserID: user.ID, GameID: game.ID, Name: "Export title", Status: "completed", Rating: 7,
		Review: "Full body", Spoiler: true, Replay: true, Mastered: true, Difficulty: "hard",
		PlatformID: &platform, PlayedOnID: &platform, Ownership: "owned", Medium: "digital", Storefront: "Steam",
		StartedAt: "2024-02-01", FinishedAt: "2024-02-09", TimeToFinish: 12, TimeToMaster: 30,
		Playtime: 14, SyncSessions: true, Language: "Japanese",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateSession(ctx, store.SessionInput{LogID: log.ID, Note: "Boss down", NotePrivacy: "everyone", Playtime: 2, Days: []string{"2024-02-02"}, Tags: []string{"boss", "coop"}}); err != nil {
		t.Fatal(err)
	}
	client, sess := authedClient(t, ts, st, user)
	code, exported := getBody(t, client, ts.URL+"/settings/export")
	if code != http.StatusOK {
		t.Fatalf("export = %d", code)
	}
	for _, want := range []string{`"format":"luduslog"`, `"played_on"`, `"sync_sessions"`, `"sessions"`, `"note_privacy"`, `"edition"`} {
		if !strings.Contains(exported, want) {
			t.Errorf("export missing %q", want)
		}
	}
	if got := postStatus(t, noRedirectClient(client), ts.URL+"/logs/"+itoa(log.ID)+"/delete-all", url.Values{"_csrf": {sess.CSRF}}); got != http.StatusSeeOther {
		t.Fatalf("clear before import = %d", got)
	}

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := mw.WriteField("_csrf", sess.CSRF); err != nil {
		t.Fatal(err)
	}
	part, _ := mw.CreateFormFile("file", "luduslog-export.json")
	part.Write([]byte(exported))
	mw.Close()
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/settings/import", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := noRedirectClient(client).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("import = %d", resp.StatusCode)
	}
	restored, err := st.LatestLogFor(ctx, user.ID, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Name != "Export title" || restored.Rating != 7 || restored.Status != "completed" ||
		restored.PlayedOnID == nil || *restored.PlayedOnID != platform || restored.Ownership != "owned" || restored.Medium != "digital" ||
		restored.Storefront != "Steam" || restored.Language != "Japanese" || !restored.SyncSessions ||
		restored.StartedAt != "2024-02-01" || restored.FinishedAt != "2024-02-09" || restored.TimeToFinish != 12 {
		t.Fatalf("restored log lost fields: %+v", restored)
	}
	sessions, _ := st.SessionsFor(ctx, restored.ID)
	if len(sessions) != 1 || sessions[0].Note != "Boss down" || sessions[0].NotePrivacy != "everyone" ||
		len(sessions[0].Days) != 1 || len(sessions[0].Tags) != 2 {
		t.Fatalf("restored sessions = %+v", sessions)
	}
}

func TestIssue73FederatesStatusChanges(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	user, _ := st.CreateUser(ctx, "feduser", "feduser@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{IGDBID: -7305, Slug: "fed-status-game", Title: "Fed Status Game", Category: "main_game", ReleaseStatus: "released"})
	if err := st.SaveRemoteActor(ctx, &store.RemoteActor{
		ActorURI: "https://remote.example/users/bob", Domain: "remote.example", Username: "bob",
		Name: "Bob", Inbox: "https://remote.example/users/bob/inbox",
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddRemoteFollow(ctx, "https://remote.example/users/bob", user.ID); err != nil {
		t.Fatal(err)
	}
	client, sess := authedClient(t, ts, st, user)
	if got := postStatus(t, noRedirectClient(client), ts.URL+"/games/"+game.Slug+"/status", url.Values{
		"_csrf": {sess.CSRF}, "shelf": {"playing"},
	}); got != http.StatusSeeOther {
		t.Fatalf("status = %d", got)
	}
	var jobs int
	if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM jobs WHERE kind='deliver'`).Scan(&jobs); err != nil {
		t.Fatal(err)
	}
	if jobs != 1 {
		t.Fatalf("delivery jobs = %d, want 1", jobs)
	}
}

func TestIssue73ProfileDefaultStatusScanned(t *testing.T) {
	_, st := testServer(t)
	ctx := context.Background()
	user, _ := st.CreateUser(ctx, "statususer", "statususer@example.test", "hash", false)
	if user.DefaultPlayedStatus != "played" {
		t.Fatalf("new user default = %q", user.DefaultPlayedStatus)
	}
	if err := st.UpdateProfile(ctx, user.ID, store.ProfileUpdate{DefaultPlayedStatus: "retired"}); err != nil {
		t.Fatal(err)
	}
	updated, _ := st.UserByID(ctx, user.ID)
	if updated.DefaultPlayedStatus != "retired" {
		t.Fatalf("stored default = %q", updated.DefaultPlayedStatus)
	}
}
