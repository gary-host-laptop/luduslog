package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"

	"luduslog/internal/models"
	"luduslog/internal/store"
)

func TestListTagSearchAndEditor(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	alice, _ := st.CreateUser(ctx, "tagalice", "tagalice@example.test", "hash", false)
	bob, _ := st.CreateUser(ctx, "tagbob", "tagbob@example.test", "hash", false)

	if _, err := st.CreateList(ctx, store.ListInput{UserID: bob.ID, Title: "Bob Public", Tags: []string{"Co-op", "Retro", "RPG", "Puzzle"}, Privacy: "public"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateList(ctx, store.ListInput{UserID: bob.ID, Title: "Bob Private", Tags: []string{"Secret"}, Privacy: "private"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateList(ctx, store.ListInput{UserID: alice.ID, Title: "Alice Private", Tags: []string{"Cozy"}, Privacy: "private"}); err != nil {
		t.Fatal(err)
	}

	client, sess := authedClient(t, ts, st, alice)
	plain := noRedirectClient(client)

	resp, err := client.Get(ts.URL + "/lists/tag-search?q=co")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("tag search = %d", resp.StatusCode)
	}
	var tags []string
	if err := json.NewDecoder(resp.Body).Decode(&tags); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(tags, ",")
	if !strings.Contains(joined, "Co-op") || !strings.Contains(joined, "Cozy") {
		t.Fatalf("co matches = %v", tags)
	}
	if strings.Contains(joined, "Secret") || strings.Contains(joined, "Retro") {
		t.Fatalf("unexpected matches = %v", tags)
	}

	_, privateBody := getBody(t, client, ts.URL+"/lists/tag-search?q=secret")
	if strings.Contains(privateBody, "Secret") {
		t.Fatal("private list tags leaked into suggestions")
	}
	_, ownBody := getBody(t, client, ts.URL+"/lists/tag-search?q=coz")
	if !strings.Contains(ownBody, "Cozy") {
		t.Fatal("owner's private list tags missing from suggestions")
	}

	// Catalog game tags from the database are also valid tags.
	if _, err := st.SaveGame(ctx, &models.Game{IGDBID: -990, Slug: "tag-source", Title: "Tag Source", ReleaseStatus: "released", Tags: []string{"Deckbuilder"}}); err != nil {
		t.Fatal(err)
	}
	_, catalogBody := getBody(t, client, ts.URL+"/lists/tag-search?q=de")
	if !strings.Contains(catalogBody, "Deckbuilder") {
		t.Fatalf("catalog game tag missing from suggestions: %s", catalogBody)
	}

	// New list: token editor markup and no Cancel button.
	code, newBody := getBody(t, client, ts.URL+"/lists/new")
	if code != http.StatusOK {
		t.Fatalf("new list = %d", code)
	}
	for _, want := range []string{`data-tag-editor`, `data-tag-box`, `data-tag-input`, `data-tag-results`, `data-tag-value-input`, `name="tags"`, ">Create list<", `py-0 transition-colors focus-within:border-primary`} {
		if !strings.Contains(newBody, want) {
			t.Errorf("new list missing %q", want)
		}
	}
	if strings.Contains(newBody, "(comma separated)") || strings.Contains(newBody, ">Cancel<") {
		t.Error("new list still has old tags hint or Cancel button")
	}
	if strings.Contains(newBody, `data-slot="button-group"`) {
		t.Error("list editor actions are still wrapped in a button group")
	}

	game, err := st.SaveGame(ctx, &models.Game{IGDBID: -991, Slug: "tag-game", Title: "Tag Game", ReleaseStatus: "released"})
	if err != nil {
		t.Fatal(err)
	}
	if got := postStatus(t, plain, ts.URL+"/lists/new", url.Values{
		"_csrf": {sess.CSRF}, "title": {"Tag List"}, "description": {""},
		"tags": {"RPG, Co-op, rpg,  , Puzzle, Invented"}, "privacy": {"public"},
		"default_sort": {"user"}, "sort_dir": {"asc"}, "game_id": {strconv.FormatInt(game.ID, 10)},
	}); got != http.StatusSeeOther {
		t.Fatalf("create tagged list = %d", got)
	}
	lists, _ := st.ListsForUser(ctx, alice.ID, true, 10, 0)
	var created *models.List
	for _, l := range lists {
		if l.Title == "Tag List" {
			created = l
			break
		}
	}
	if created == nil {
		t.Fatal("tagged list was not created")
	}
	if got := strings.Join(created.Tags, ","); got != "RPG,Co-op,Puzzle" {
		t.Fatalf("saved tags = %q", got)
	}

	// Edit list: existing tags render as pills and Delete precedes Save.
	code, editBody := getBody(t, client, ts.URL+"/lists/"+strconv.FormatInt(created.ID, 10)+"/edit")
	if code != http.StatusOK {
		t.Fatalf("edit list = %d", code)
	}
	for _, want := range []string{`data-tag-pill`, `data-tag-value="RPG"`, `data-tag-value="Co-op"`, `value="RPG, Co-op, Puzzle"`, ">Edit list<", ">Save list<"} {
		if !strings.Contains(editBody, want) {
			t.Errorf("edit list missing %q", want)
		}
	}
	if strings.Contains(editBody, ">New list<") {
		t.Error("edit list still renders New list title")
	}
	if strings.Contains(editBody, ">Cancel<") {
		t.Error("edit list still renders Cancel")
	}
	deleteAt := strings.Index(editBody, ">Delete<")
	saveAt := strings.Index(editBody, ">Save list<")
	if deleteAt < 0 || saveAt < 0 || deleteAt > saveAt {
		t.Fatalf("header button order wrong: delete=%d save=%d", deleteAt, saveAt)
	}
}

func TestGameSearchDropdownOverlayAndAlignment(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	alice, _ := st.CreateUser(ctx, "dropalice", "dropalice@example.test", "hash", false)
	client, _ := authedClient(t, ts, st, alice)

	_, listBody := getBody(t, client, ts.URL+"/lists/new")
	if !strings.Contains(listBody, `class="game-picker-results absolute left-0 right-0 top-full z-30 mt-[0.35rem]"`) {
		t.Error("list editor game results are not an absolute overlay dropdown")
	}
	_, settingsBody := getBody(t, client, ts.URL+"/settings")
	if !strings.Contains(settingsBody, `class="game-picker-results absolute left-0 right-0 top-full z-30 mt-[0.35rem]"`) {
		t.Error("favourites game results are not an absolute overlay dropdown")
	}
	js, err := os.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	script := string(js)
	for _, banned := range []string{"hover:bg-secondary", "hover:border-border", "hover:bg-background/40", "focus-visible:bg-secondary", "focus-visible:border-border"} {
		if strings.Contains(script, banned) {
			t.Errorf("invented highlight class %q still present in app.js", banned)
		}
	}
	if !strings.Contains(script, "hover:border-primary") {
		t.Error("regular border-primary hover highlight missing from app.js dropdowns")
	}
	if strings.Contains(script, `"Add \u201c"`) || strings.Contains(script, "addTag(input.value") {
		t.Error("tag editor still allows arbitrary custom tags")
	}
	if strings.Contains(listBody, "focus-within:ring-ring/50") {
		t.Error("tags field still uses non-standard focus ring")
	}
	if strings.Count(script, "querySelectorAll(\"[data-game-manager]\")") != 1 {
		t.Error("list game manager has duplicate initializers")
	}
	if strings.Contains(script, "game-manager-row flex") {
		t.Error("obsolete compact game manager row rendering still present")
	}
	titleAt := strings.Index(listBody, `for="title"`)
	privacyAt := strings.Index(listBody, `for="privacy"`)
	descAt := strings.Index(listBody, `for="description"`)
	if titleAt < 0 || privacyAt < 0 || descAt < 0 || !(titleAt < privacyAt && privacyAt < descAt) {
		t.Errorf("expected Privacy beside Title before Description: title=%d privacy=%d description=%d", titleAt, privacyAt, descAt)
	}
	if strings.Contains(listBody, `game-pick-cover h-[42px] w-8`) {
		t.Error("game search results still use undersized rows")
	}
}
