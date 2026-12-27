package web

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"luduslog/internal/store"
)

func TestPrivacyLabelsAndListEditorCopy(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	alice, _ := st.CreateUser(ctx, "privacyeditor", "privacyeditor@example.test", "hash", false)
	client, _ := authedClient(t, ts, st, alice)

	code, privacy := getBody(t, client, ts.URL+"/settings?tab=privacy")
	if code != http.StatusOK {
		t.Fatalf("privacy settings = %d", code)
	}
	for _, want := range []string{">Everyone<", ">Friends<", ">No one<"} {
		if !strings.Contains(privacy, want) {
			t.Errorf("privacy settings missing option %q", want)
		}
	}
	for _, gone := range []string{">Followers<", ">Nobody<"} {
		if strings.Contains(privacy, gone) {
			t.Errorf("privacy settings still contains old option %q", gone)
		}
	}

	list, err := st.CreateList(ctx, store.ListInput{UserID: alice.ID, Title: "Editor List", Privacy: "public"})
	if err != nil {
		t.Fatal(err)
	}
	code, edit := getBody(t, client, ts.URL+"/lists/"+strconv.FormatInt(list.ID, 10)+"/edit")
	if code != http.StatusOK {
		t.Fatalf("edit list = %d", code)
	}
	for _, want := range []string{">Save<", ">Everyone<", ">Friends<", ">No one<", "Ranked list (numbered)", `for="default_sort"`, `for="sort_dir"`} {
		if !strings.Contains(edit, want) {
			t.Errorf("list editor missing %q", want)
		}
	}
	for _, gone := range []string{">Save list<", "Unlisted", "Public —", "Personal —", "Private —", "Search for a game, then drag covers", "(Markdown)"} {
		if strings.Contains(edit, gone) {
			t.Errorf("list editor still contains removed copy %q", gone)
		}
	}
	rankedAt := strings.Index(edit, "Ranked list (numbered)")
	sortAt := strings.Index(edit, `for="default_sort"`)
	dirAt := strings.Index(edit, `for="sort_dir"`)
	if rankedAt < 0 || sortAt < 0 || dirAt < 0 || !(rankedAt < sortAt && sortAt < dirAt) {
		t.Errorf("list editor order wrong: ranked=%d sorting=%d direction=%d", rankedAt, sortAt, dirAt)
	}

	retired, err := st.CreateList(ctx, store.ListInput{UserID: alice.ID, Title: "Retired Unlisted", Privacy: "unlisted"})
	if err != nil {
		t.Fatal(err)
	}
	if retired.Privacy != "private" {
		t.Errorf("unlisted list became %q, want private", retired.Privacy)
	}
}
