package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"luduslog/internal/models"
)

// A log's rating seeds the game rating, while the game page quick rating is
// manual and does not rewrite the playthrough's own rating.
func TestIssue78EditorAndQuickRatingStayIndependent(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	user, _ := st.CreateUser(ctx, "rateuser", "rateuser@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{IGDBID: -7801, Slug: "rating-sync", Title: "Rating Sync", Category: "main_game", ReleaseStatus: "released"})
	client, sess := authedClient(t, ts, st, user)
	plain := noRedirectClient(client)

	save := url.Values{
		"_csrf":  {sess.CSRF},
		"name":   {"First run"},
		"status": {"played"},
		"rating": {"7"},
	}
	if got := postStatus(t, plain, ts.URL+"/games/rating-sync/log", save); got != http.StatusSeeOther {
		t.Fatalf("editor save = %d", got)
	}
	if got := st.RatingForUser(ctx, user.ID, game.ID); got != 7 {
		t.Fatalf("game rating from log = %v, want 7", got)
	}
	logs, _ := st.UserGameLogs(ctx, user.ID, game.ID, true)
	if len(logs) != 1 || logs[0].Rating != 7 {
		t.Fatalf("log rating = %+v, want 7", logs)
	}

	_, editorBody := getBody(t, client, ts.URL+"/games/rating-sync/log?tab=logs")
	if !strings.Contains(editorBody, `value="7" checked`) {
		t.Fatal("editor did not show the playthrough rating")
	}
	if !strings.Contains(editorBody, `name="primary_rating"`) {
		t.Fatal("editor is missing the game-rating pin")
	}

	// The game page quick rating changes only the game-level value.
	if got := postStatus(t, plain, ts.URL+"/games/rating-sync/rate", url.Values{"_csrf": {sess.CSRF}, "rating": {"9"}}); got != http.StatusSeeOther {
		t.Fatalf("quick rating = %d", got)
	}
	if got := st.RatingForUser(ctx, user.ID, game.ID); got != 9 {
		t.Fatalf("quick rating = %v, want 9", got)
	}
	after, _ := st.LogByID(ctx, logs[0].ID)
	if after.Rating != 7 {
		t.Fatalf("quick rating rewrote the log rating to %v", after.Rating)
	}

	// Clearing the only log's rating leaves the manual game rating alone.
	clear := url.Values{
		"_csrf":  {sess.CSRF},
		"name":   {"First run"},
		"status": {"played"},
		"rating": {"0"},
	}
	if got := postStatus(t, plain, ts.URL+"/logs/"+itoa(logs[0].ID)+"/edit", clear); got != http.StatusSeeOther {
		t.Fatalf("editor clear = %d", got)
	}
	cleared, _ := st.LogByID(ctx, logs[0].ID)
	if cleared.Rating != 0 {
		t.Fatalf("log rating after clear = %v, want 0", cleared.Rating)
	}
	if got := st.RatingForUser(ctx, user.ID, game.ID); got != 9 {
		t.Fatalf("clearing the last log rating changed the game rating to %v", got)
	}
}
