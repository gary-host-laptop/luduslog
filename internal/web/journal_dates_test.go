package web

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"luduslog/internal/models"
	"luduslog/internal/store"
)

func journalDayTag(t *testing.T, body, day string) string {
	t.Helper()
	marker := `data-day="` + day + `"`
	idx := strings.Index(body, marker)
	if idx < 0 {
		t.Fatalf("calendar has no day %s", day)
	}
	start := strings.LastIndex(body[:idx], "<")
	end := strings.Index(body[idx:], ">")
	if start < 0 || end < 0 {
		t.Fatalf("could not isolate day tag for %s", day)
	}
	return body[start : idx+end+1]
}

func journalFetch(t *testing.T, client *http.Client, target string, values url.Values) (*http.Response, map[string]any) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, target, strings.NewReader(values.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Requested-With", "fetch")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return resp, out
}

func TestJournalDatesMarkersAndNavigation(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	user, _ := st.CreateUser(ctx, "journaldates", "journaldates@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{IGDBID: -7410, Slug: "journal-dates-game", Title: "Journal Dates Game", Category: "main_game", ReleaseStatus: "released", ReleaseYear: 2019})
	log, err := st.CreateLog(ctx, store.LogInput{
		UserID: user.ID, GameID: game.ID, Name: "First run", Status: "completed",
		StartedAt: "2024-03-01", FinishedAt: "2024-03-20",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateSession(ctx, store.SessionInput{LogID: log.ID, Note: "Boss day", Playtime: 2, Days: []string{"2024-03-05"}}); err != nil {
		t.Fatal(err)
	}
	client, sess := authedClient(t, ts, st, user)

	_, body := getBody(t, client, ts.URL+"/logs/"+itoa(log.ID)+"/edit?tab=journal")
	currentYear := time.Now().UTC().Year()
	for _, want := range []string{
		`data-journal-dates-form`, `data-journal-set-date="started"`, `data-journal-set-date="finished"`,
		`data-journal-clear-dates`, `data-journal-day-label`,
		`data-calendar-today`, `data-calendar-latest`, `data-calendar-start`, `data-calendar-finish`,
		`data-today="` + time.Now().UTC().Format("2006-01-02") + `"`,
		`data-latest="2024-03-20"`, `data-started-at="2024-03-01"`, `data-finished-at="2024-03-20"`,
		`data-min-year="2019"`, `data-max-year="` + itoa(int64(currentYear)) + `"`,
		`action="/logs/` + itoa(log.ID) + `/dates"`,
		`>Played</span>`, `>Started</span>`, `>Finished</span>`,
		`Select a day to add or edit its sessions`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("journal calendar missing %q", want)
		}
	}
	// The Log tab still owns the visible date inputs and reflects stored values.
	if !strings.Contains(body, `name="started_at"`) || !strings.Contains(body, `value="2024-03-01"`) ||
		!strings.Contains(body, `name="finished_at"`) || !strings.Contains(body, `value="2024-03-20"`) {
		t.Error("Log tab date inputs do not reflect the stored started/finished dates")
	}
	// Server-rendered cells carry distinct played/started/finished classes.
	for day, class := range map[string]string{
		"2024-03-05": "played",
		"2024-03-01": "started",
		"2024-03-20": "finished",
	} {
		tag := journalDayTag(t, body, day)
		if !strings.Contains(tag, "calendar-day") || !strings.Contains(tag, class) {
			t.Errorf("day %s tag missing %s marker: %s", day, class, tag)
		}
	}
	if tag := journalDayTag(t, body, "2024-03-01"); !strings.Contains(tag, "Started") {
		t.Errorf("started day is missing its title: %s", tag)
	}
	if tag := journalDayTag(t, body, "2024-03-20"); !strings.Contains(tag, "Finished") {
		t.Errorf("finished day is missing its title: %s", tag)
	}
	if !strings.Contains(body, `data-session-summary="2.0h · Boss day"`) {
		t.Error("existing session summary is not rendered for the calendar session choice")
	}

	// JS wiring for markers, jumps, date editing and zero-time played marks.
	js, err := os.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	script := string(js)
	for _, want := range []string{
		`data-calendar-today`, `data-calendar-latest`, `data-calendar-start`, `data-calendar-finish`,
		`data-journal-set-date`, `requestJournalDay`, `saveJournalDates`,
		`[&.started]`, `[&.finished]`,
	} {
		if !strings.Contains(script, want) {
			t.Errorf("app.js missing journal dates hook %q", want)
		}
	}
	for _, gone := range []string{"postJournalSession", "markJournalDay", "data-session-create-url"} {
		if strings.Contains(script, gone) {
			t.Errorf("app.js still auto-marks played days on click via %q", gone)
		}
	}

	plain := noRedirectClient(client)
	fetchURL := ts.URL + "/logs/" + itoa(log.ID) + "/dates"

	// Saving dates through the calendar endpoint changes only the dates.
	resp, got := journalFetch(t, client, fetchURL, url.Values{
		"_csrf": {sess.CSRF}, "started_at": {"2024-04-02"}, "finished_at": {"2024-04-10"},
	})
	if resp.StatusCode != http.StatusOK || got["started_at"] != "2024-04-02" || got["finished_at"] != "2024-04-10" {
		t.Fatalf("date update fetch = %d %v", resp.StatusCode, got)
	}
	updated, err := st.LogByID(ctx, log.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.StartedAt != "2024-04-02" || updated.FinishedAt != "2024-04-10" || updated.Name != "First run" || updated.Status != "completed" {
		t.Fatalf("date update changed unexpected fields: %+v", updated)
	}

	// Finish before start is rejected and leaves the stored dates untouched.
	resp, got = journalFetch(t, client, fetchURL, url.Values{
		"_csrf": {sess.CSRF}, "started_at": {"2024-04-10"}, "finished_at": {"2024-04-02"},
	})
	errText, _ := got["error"].(string)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(errText, "before") {
		t.Fatalf("reversed dates = %d %v", resp.StatusCode, got)
	}
	resp, got = journalFetch(t, client, fetchURL, url.Values{
		"_csrf": {sess.CSRF}, "started_at": {"not-a-date"},
	})
	errText, _ = got["error"].(string)
	if resp.StatusCode != http.StatusBadRequest || errText == "" {
		t.Fatalf("invalid date = %d %v", resp.StatusCode, got)
	}
	unchanged, _ := st.LogByID(ctx, log.ID)
	if unchanged.StartedAt != "2024-04-02" || unchanged.FinishedAt != "2024-04-10" {
		t.Fatalf("rejected date writes changed stored dates: %+v", unchanged)
	}

	// Clearing both dates works from the calendar.
	resp, got = journalFetch(t, client, fetchURL, url.Values{
		"_csrf": {sess.CSRF}, "started_at": {""}, "finished_at": {""},
	})
	if resp.StatusCode != http.StatusOK || got["started_at"] != "" || got["finished_at"] != "" {
		t.Fatalf("clear dates = %d %v", resp.StatusCode, got)
	}
	cleared, _ := st.LogByID(ctx, log.ID)
	if cleared.StartedAt != "" || cleared.FinishedAt != "" {
		t.Fatalf("cleared dates still stored: %+v", cleared)
	}

	// Non-fetch posts redirect back to the journal.
	values := url.Values{
		"_csrf": {sess.CSRF}, "started_at": {"2024-05-01"}, "finished_at": {"2024-05-03"},
		"return_to": {"/logs/" + itoa(log.ID) + "/edit?tab=journal"},
	}
	if code := postStatus(t, plain, fetchURL, values); code != http.StatusSeeOther {
		t.Fatalf("date form post = %d", code)
	}
	saved, _ := st.LogByID(ctx, log.ID)
	if saved.StartedAt != "2024-05-01" || saved.FinishedAt != "2024-05-03" {
		t.Fatalf("form date post not stored: %+v", saved)
	}

	// Adding a session with no time or note marks the day played.
	resp, got = journalFetch(t, client, ts.URL+"/logs/"+itoa(log.ID)+"/sessions", url.Values{
		"_csrf": {sess.CSRF}, "days": {"2024-05-02"},
	})
	if resp.StatusCode != http.StatusOK || got["id"] == nil {
		t.Fatalf("zero-time played mark = %d %v", resp.StatusCode, got)
	}
	sessions, _ := st.SessionsFor(ctx, log.ID)
	foundStub := false
	for _, item := range sessions {
		if len(item.Days) == 1 && item.Days[0] == "2024-05-02" && item.Playtime == 0 && item.Note == "" {
			foundStub = true
		}
	}
	if !foundStub {
		t.Fatalf("played mark did not create a zero-time session: %+v", sessions)
	}
	_, body = getBody(t, client, ts.URL+"/logs/"+itoa(log.ID)+"/edit?tab=journal")
	if !strings.Contains(body, `data-session-summary="Played"`) || !strings.Contains(body, `data-session-days="2024-05-02"`) {
		t.Error("zero-time played session is not shown as a Played entry")
	}
	for day, class := range map[string]string{"2024-05-01": "started", "2024-05-02": "played", "2024-05-03": "finished"} {
		tag := journalDayTag(t, body, day)
		if !strings.Contains(tag, class) {
			t.Errorf("updated calendar day %s missing %s marker: %s", day, class, tag)
		}
	}
}
