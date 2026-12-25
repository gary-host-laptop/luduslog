package web

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"luduslog/internal/auth"
	"luduslog/internal/models"
	"luduslog/internal/store"
)

func TestGameTagPillsRenderTheirNames(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	game, err := st.SaveGame(ctx, &models.Game{
		IGDBID: -9941, Slug: "tagged-game", Title: "Tagged Game", ReleaseStatus: "released",
		Tags: []string{"indie", "puzzle"},
	})
	if err != nil {
		t.Fatal(err)
	}
	code, body := getBody(t, http.DefaultClient, ts.URL+"/games/"+game.Slug)
	if code != http.StatusOK {
		t.Fatalf("game page = %d", code)
	}
	for _, want := range []string{`href="/games?tag=indie"`, `>indie</a>`, `href="/games?tag=puzzle"`, `>puzzle</a>`} {
		if !strings.Contains(body, want) {
			t.Errorf("game tag pills missing %q", want)
		}
	}
	if strings.Contains(body, `>tag</a>`) {
		t.Error("game tag pills still render the literal word tag")
	}
}

func TestListCommentsAndReviewEditStyle(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	owner, _ := st.CreateUser(ctx, "listowner", "listowner@example.test", "hash", false)
	viewer, _ := st.CreateUser(ctx, "listviewer", "listviewer@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{IGDBID: -9942, Slug: "list-comment-game", Title: "List Comment Game", ReleaseStatus: "released"})
	list, err := st.CreateList(ctx, store.ListInput{UserID: owner.ID, Title: "Commented List", Privacy: "public"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddListEntry(ctx, list.ID, game.ID, ""); err != nil {
		t.Fatal(err)
	}

	ownerClient, _ := authedClient(t, ts, st, owner)
	listURL := ts.URL + listPath(owner, list)
	code, body := getBody(t, ownerClient, listURL)
	if code != http.StatusOK {
		t.Fatalf("list page = %d", code)
	}
	for _, want := range []string{
		`class="log-actions review-edit inline-flex h-7 flex-none items-center justify-center rounded-[6px] border border-border bg-background px-2.5 text-[0.8rem] font-medium text-card-foreground no-underline transition-colors hover:border-primary hover:text-foreground"`,
		`href="/lists/` + itoa(list.ID) + `/edit"`,
		`review-comments mt-[2rem] border-t border-border pt-[1rem]`,
		`id="comment-form"`,
		`action="/comments"`,
		`name="subject_type" value="list"`,
		`name="subject_id" value="` + itoa(list.ID) + `"`,
		`name="return_to" value="` + listPath(owner, list) + `"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("list page missing %q", want)
		}
	}

	viewerClient, viewerSess := authedClient(t, ts, st, viewer)
	plain := noRedirectClient(viewerClient)
	queryURL := listURL + "?view=list"
	_, body = getBody(t, viewerClient, queryURL)
	if strings.Contains(body, `class="log-actions review-edit`) || strings.Contains(body, `href="/lists/`+itoa(list.ID)+`/edit"`) {
		t.Error("non-owner list page exposed the Edit link")
	}
	if !strings.Contains(body, `name="return_to" value="`+listPath(owner, list)+`?view=list"`) {
		t.Error("list comment form did not preserve the list query string")
	}
	if got := postStatus(t, plain, ts.URL+"/comments", url.Values{
		"_csrf": {viewerSess.CSRF}, "subject_type": {"list"}, "subject_id": {itoa(list.ID)},
		"body": {"A comment on the list"}, "return_to": {listPath(owner, list)},
	}); got != http.StatusSeeOther {
		t.Fatalf("list comment post = %d", got)
	}
	_, body = getBody(t, viewerClient, listURL)
	if !strings.Contains(body, "A comment on the list") {
		t.Error("list page did not render the new comment")
	}
	if strings.Index(body, "A comment on the list") < strings.Index(body, "review-comments") {
		t.Error("list comment rendered outside the comment section")
	}
	notes, _ := st.Notifications(ctx, owner.ID, 10, 0)
	found := false
	for _, n := range notes {
		if n.Type == "comment" && n.ObjectType == "list" && n.ObjectID == list.ID {
			found = true
		}
	}
	if !found {
		t.Error("list owner did not receive a comment notification")
	}
}

func TestSettingsCompactCopyAndSoleAdminGuard(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	admin, _ := st.CreateUser(ctx, "soleadmin", "soleadmin@example.test", "hash", true)
	hash, _ := auth.HashPassword("password123")
	if err := st.SetUserPassword(ctx, admin.ID, hash); err != nil {
		t.Fatal(err)
	}
	client, sess := authedClient(t, ts, st, admin)
	plain := noRedirectClient(client)

	_, settings := getBody(t, client, ts.URL+"/settings")
	for _, gone := range []string{
		"Edit favourite games", `data-widget-content="favourites"`,
		"(Markdown)", "Images are cropped and resized locally",
		"(one per line, optionally site:url)", "Choose what appears on your profile Overview.",
		"Shown on your Overview when Favourite games is selected as a widget.",
	} {
		if strings.Contains(settings, gone) {
			t.Errorf("profile settings still contains removed copy %q", gone)
		}
	}
	for _, want := range []string{`id="highlights"`, `id="overview-widgets"`, `id="favourites"`, `action="/settings/profile"`} {
		if !strings.Contains(settings, want) {
			t.Errorf("profile settings missing %q", want)
		}
	}

	_, account := getBody(t, client, ts.URL+"/settings?tab=account")
	if !strings.Contains(account, "You are the last active administrator. Promote another account before deleting this one.") {
		t.Fatal("sole-admin warning missing")
	}
	buttonGuard := regexp.MustCompile(`<button[^>]*\bdisabled\b[^>]*>Delete account permanently</button>`)
	if !buttonGuard.MatchString(account) {
		t.Error("sole-admin delete button is not disabled")
	}
	for _, id := range []string{"delete-password", "delete-username"} {
		inputGuard := regexp.MustCompile(`<input[^>]*id="` + id + `"[^>]*\bdisabled\b[^>]*>`)
		if !inputGuard.MatchString(account) {
			t.Errorf("sole-admin %s input is not disabled", id)
		}
	}

	// Even bypassing the disabled controls and posting directly must leave the
	// last active administrator in place.
	if got := postStatus(t, plain, ts.URL+"/settings/delete", url.Values{
		"_csrf": {sess.CSRF}, "password": {"password123"}, "username": {"soleadmin"},
	}); got != http.StatusSeeOther {
		t.Fatalf("direct sole-admin delete = %d", got)
	}
	if _, err := st.UserByID(ctx, admin.ID); err != nil {
		t.Fatal("sole active administrator was deleted")
	}
	_, account = getBody(t, client, ts.URL+"/settings?tab=account")
	if !strings.Contains(account, "The instance needs at least one administrator. Promote another account first.") {
		t.Error("sole-admin delete did not report the server-side guard")
	}
}
