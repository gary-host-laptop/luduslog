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

func TestIssue79ReviewPermalinkAndDeletion(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	user, _ := st.CreateUser(ctx, "reviewlog", "reviewlog@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{IGDBID: -7901, Slug: "review-log", Title: "Review Log", Category: "main_game", ReleaseStatus: "released"})
	log, err := st.CreateLog(ctx, store.LogInput{
		UserID: user.ID, GameID: game.ID, Name: "First run", ReviewTitle: "A proper review",
		Review: "Body text", Status: "completed", Rating: 8,
	})
	if err != nil {
		t.Fatal(err)
	}
	client, sess := authedClient(t, ts, st, user)

	path := "/users/reviewlog/reviews/" + itoa(log.ID)
	code, body := getBody(t, client, ts.URL+path)
	if code != http.StatusOK || !strings.Contains(body, "A proper review") || !strings.Contains(body, "Body text") {
		t.Fatalf("review permalink = %d, missing review content", code)
	}
	if !strings.Contains(body, `action="/logs/`+itoa(log.ID)+`/like"`) || !strings.Contains(body, `value="log"`) {
		t.Error("review page is not using log interactions")
	}

	// The review belongs to the log, so deleting the log deletes the review.
	if got := postStatus(t, noRedirectClient(client), ts.URL+"/logs/"+itoa(log.ID)+"/delete", url.Values{"_csrf": {sess.CSRF}}); got != http.StatusSeeOther {
		t.Fatalf("delete log = %d", got)
	}
	if code, _ := getBody(t, client, ts.URL+path); code != http.StatusNotFound {
		t.Fatalf("review after log delete = %d, want 404", code)
	}
}

func TestIssue79TabsAndGameStripReturnTo(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	user, _ := st.CreateUser(ctx, "tablog", "tablog@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{IGDBID: -7902, Slug: "tab-log", Title: "Tab Log", Category: "main_game", ReleaseStatus: "released"})
	log, err := st.CreateLog(ctx, store.LogInput{UserID: user.ID, GameID: game.ID, Name: "Run", Status: "played"})
	if err != nil {
		t.Fatal(err)
	}
	client, _ := authedClient(t, ts, st, user)

	// ?tab=game is the old Game tab and resolves to Logs.
	code, body := getBody(t, client, ts.URL+"/games/tab-log/log?log="+itoa(log.ID)+"&tab=game")
	if code != http.StatusOK {
		t.Fatalf("?tab=game = %d", code)
	}
	if !strings.Contains(body, `data-log-tab="logs"`) || !strings.Contains(body, `aria-controls="log-panel-logs"`) || !strings.Contains(body, `aria-selected="true"`) {
		t.Error("?tab=game did not open the Logs tab")
	}
	if !strings.Contains(body, `data-log-panel="logs"`) || strings.Contains(body, `data-log-panel="play"`) {
		t.Error("?tab=game rendered a separate Game/Play panel")
	}

	// The review tab opens and the game strip keeps it in return_to.
	_, body = getBody(t, client, ts.URL+"/games/tab-log/log?log="+itoa(log.ID)+"&tab=review")
	if !strings.Contains(body, `data-log-tab="review"`) || !strings.Contains(body, `aria-controls="log-panel-review"`) || !strings.Contains(body, `aria-selected="true"`) {
		t.Error("?tab=review did not open the Review tab")
	}
	if !strings.Contains(body, `value="/games/tab-log/log?log=`+itoa(log.ID)+`&amp;tab=review"`) {
		t.Error("the game strip's return_to does not preserve the active tab")
	}
	if !strings.Contains(body, `action="/logs/`+itoa(log.ID)+`/review"`) {
		t.Error("the Review panel does not submit to the log review route")
	}
}

func TestIssue79PinFromLogsTabChangesGameRating(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	user, _ := st.CreateUser(ctx, "pinlog", "pinlog@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{IGDBID: -7903, Slug: "pin-log", Title: "Pin Log", Category: "main_game", ReleaseStatus: "released"})
	first, _ := st.CreateLog(ctx, store.LogInput{UserID: user.ID, GameID: game.ID, Name: "First", Rating: 8, Status: "completed"})
	if _, err := st.CreateLog(ctx, store.LogInput{UserID: user.ID, GameID: game.ID, Name: "Second", Rating: 4, Status: "replayed"}); err != nil {
		t.Fatal(err)
	}
	if got := st.RatingForUser(ctx, user.ID, game.ID); got != 4 {
		t.Fatalf("default game rating = %v, want 4", got)
	}
	client, sess := authedClient(t, ts, st, user)

	if got := postStatus(t, noRedirectClient(client), ts.URL+"/logs/"+itoa(first.ID)+"/edit", url.Values{
		"_csrf": {sess.CSRF}, "name": {"First"}, "status": {"completed"}, "rating": {"8"}, "primary_rating": {"1"},
	}); got != http.StatusSeeOther {
		t.Fatalf("pin first log = %d", got)
	}
	if got := st.RatingForUser(ctx, user.ID, game.ID); got != 8 {
		t.Fatalf("pinned game rating = %v, want 8", got)
	}

	// Unchecking the pin falls back to the newest rated log.
	if got := postStatus(t, noRedirectClient(client), ts.URL+"/logs/"+itoa(first.ID)+"/edit", url.Values{
		"_csrf": {sess.CSRF}, "name": {"First"}, "status": {"completed"}, "rating": {"8"}, "primary_rating": {"0"},
	}); got != http.StatusSeeOther {
		t.Fatalf("unpin first log = %d", got)
	}
	if got := st.RatingForUser(ctx, user.ID, game.ID); got != 4 {
		t.Fatalf("game rating after unpin = %v, want 4", got)
	}
}
