package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"luduslog/internal/models"
)

func TestIssue81ShelfDropdown(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	user, _ := st.CreateUser(ctx, "shelfdropdown", "shelfdropdown@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{IGDBID: -8101, Slug: "shelf-dropdown", Title: "Shelf Dropdown", Category: "main_game", ReleaseStatus: "released"})
	client, sess := authedClient(t, ts, st, user)
	plain := noRedirectClient(client)

	_, body := getBody(t, client, ts.URL+"/games/shelf-dropdown")
	start := strings.Index(body, `class="status-bar`)
	if start < 0 {
		t.Fatal("game page has no status bar")
	}
	end := strings.Index(body[start:], "</form>")
	if end < 0 {
		t.Fatal("status bar form is not closed")
	}
	status := body[start : start+end]
	for _, want := range []string{
		`shelf-menu shelf-none`, `data-shelf-menu`, `name="shelf"`,
		`Not on a shelf`, `value="playing"`, `value="played"`, `value="backlog"`, `value="wishlist"`,
		`value=""`, `aria-current="true"`, `shelf-option-icon`,
	} {
		if !strings.Contains(status, want) {
			t.Errorf("shelf dropdown missing %q", want)
		}
	}
	if got := strings.Count(status, `shelf-option-icon`); got != 5 {
		t.Errorf("shelf menu has %d option icons, want 5", got)
	}
	if got := strings.Count(status, `menu-submit-button`); got != 5 {
		t.Errorf("shelf menu has %d compact submit rows, want 5", got)
	}
	for i := 0; ; {
		idx := strings.Index(status[i:], `menu-submit-button`)
		if idx < 0 {
			break
		}
		pos := i + idx
		start := strings.LastIndex(status[:pos], "<button")
		end := strings.Index(status[pos:], ">")
		if start >= 0 && end >= 0 {
			tag := status[start : pos+end+1]
			if !strings.Contains(tag, "h-auto") || !strings.Contains(tag, "justify-start") || strings.Contains(tag, "h-8") || strings.Contains(tag, "justify-center") {
				t.Errorf("shelf option button retains fixed height or centered content: %s", tag)
			}
		}
		i = pos + len(`menu-submit-button`)
	}
	topStart := strings.Index(body, `class="library-card-top`)
	if topStart < 0 {
		t.Fatal("library card top row is missing")
	}
	topEnd := strings.Index(body[topStart:], "</div>")
	if topEnd < 0 {
		t.Fatal("library card top row is not closed")
	}
	top := body[topStart : topStart+topEnd]
	for _, want := range []string{`class="played-count`, `ph-light ph-check-circle`, `heart`} {
		if !strings.Contains(top, want) {
			t.Errorf("played count is not next to the like icon: missing %q", want)
		}
	}
	if strings.Contains(body, `<a class="played-count`) || strings.Contains(body, `title="Edit your log to change the played count"`) {
		t.Error("played counter is still a link/button")
	}
	if strings.Contains(status, `title="Remove from shelf"`) || strings.Contains(status, "<select") {
		t.Error("status bar should show the shelf menu and no native select or shelf tiles")
	}
	triggerAt := strings.Index(status, `data-shelf-menu`)
	shelfTrigger := status[:triggerAt]
	shelfTrigger = shelfTrigger[strings.LastIndex(shelfTrigger, "<button"):] + status[triggerAt:]
	shelfTrigger = shelfTrigger[:strings.Index(shelfTrigger, ">")+1]
	if !strings.Contains(shelfTrigger, "bg-secondary") || strings.Contains(shelfTrigger, "bg-popover") {
		t.Errorf("shelf trigger should keep its secondary button surface: %s", shelfTrigger)
	}

	if got := postStatus(t, plain, ts.URL+"/games/shelf-dropdown/status", url.Values{
		"_csrf": {sess.CSRF}, "shelf": {"backlog"},
	}); got != http.StatusSeeOther {
		t.Fatalf("set shelf = %d", got)
	}
	statusRow, _ := st.StatusFor(ctx, user.ID, game.ID)
	if statusRow.Shelf != "backlog" {
		t.Fatalf("shelf = %q, want backlog", statusRow.Shelf)
	}
	_, body = getBody(t, client, ts.URL+"/games/shelf-dropdown")
	if !strings.Contains(body, `value="backlog"`) || !strings.Contains(body, `aria-current="true"`) || !strings.Contains(body, `shelf-menu shelf-backlog`) {
		t.Error("game page does not preselect the saved shelf and its icon")
	}

	if got := postStatus(t, plain, ts.URL+"/games/shelf-dropdown/status", url.Values{
		"_csrf": {sess.CSRF}, "shelf": {""},
	}); got != http.StatusSeeOther {
		t.Fatalf("clear shelf = %d", got)
	}
	statusRow, _ = st.StatusFor(ctx, user.ID, game.ID)
	if statusRow.Shelf != "" {
		t.Fatalf("shelf = %q, want it cleared", statusRow.Shelf)
	}
}
