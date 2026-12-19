package web

import (
	"context"
	"net/http"
	"os"
	"strings"
	"testing"

	"luduslog/internal/models"
	"luduslog/internal/store"
)

func TestCanonicalListCardCSS(t *testing.T) {
	var b strings.Builder
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".templ") {
			continue
		}
		data, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		b.Write(data)
	}
	tpl := b.String()
	for _, want := range []string{
		"[--cover-w:120px] [--cover-h:160px] [--cover-stack:calc(var(--cover-w)*3)]",
		"flex h-full min-w-0 flex-col gap-[0.55rem]! border-x-0! border-t-0! border-b border-border pb-4",
		"aspect-[3/4]",
		"list-covers relative flex min-h-[var(--cover-h)] w-[var(--cover-stack)] flex-none items-center",
		"list-covers-empty flex items-center justify-center rounded-[6px] border border-dashed",
		"list-card-title m-0 line-clamp-2 text-[1.15rem] leading-[1.25]",
		"list-card-tags pill-row mt-auto min-h-[1.6rem] flex-nowrap overflow-hidden",
		"[&_.list-covers]:h-auto! [&_.list-covers]:min-h-0! [&_.list-covers]:w-auto!",
	} {
		if !strings.Contains(tpl, want) {
			t.Errorf("list card styles missing %q", want)
		}
	}
}

// cardFor returns the markup of the list card whose title is title.
func cardFor(t *testing.T, body, title string) string {
	t.Helper()
	titleAt := strings.Index(body, ">"+title+"<")
	if titleAt < 0 {
		t.Fatalf("card %q not found", title)
	}
	marker := strings.LastIndex(body[:titleAt], "list-card flex h-full min-w-0")
	if marker < 0 {
		t.Fatalf("card %q has no list-card wrapper", title)
	}
	start := strings.LastIndex(body[:marker], "<div")
	if start < 0 {
		t.Fatalf("card %q has no list-card wrapper", title)
	}
	tagsAt := strings.Index(body[start:], `class="list-card-tags`)
	if tagsAt < 0 {
		t.Fatalf("card %q has no tag row", title)
	}
	closeAt := strings.Index(body[start+tagsAt:], "</div>")
	if closeAt < 0 {
		t.Fatalf("card %q is not closed", title)
	}
	return body[start : start+tagsAt+closeAt+len("</div>")]
}

func TestCanonicalListCardSlots(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	owner, err := st.CreateUser(ctx, "cardowner", "cardowner@example.test", "hash", false)
	if err != nil {
		t.Fatal(err)
	}
	rich, err := st.CreateList(ctx, store.ListInput{
		UserID:      owner.ID,
		Title:       "Slotted Discovery",
		Description: "A description long enough to fill the reserved description slot on a canonical list card.",
		Tags:        []string{"coop", "retro", "puzzle", "indie", "long"},
		Privacy:     "public",
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		slug := "slot-game-" + itoa(int64(i))
		g, err := st.SaveGame(ctx, &models.Game{Slug: slug, Title: "Slot Game " + itoa(int64(i))})
		if err != nil {
			t.Fatal(err)
		}
		if err := st.AddListEntry(ctx, rich.ID, g.ID, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.CreateList(ctx, store.ListInput{UserID: owner.ID, Title: "Uncovered Discovery", Privacy: "public"}); err != nil {
		t.Fatal(err)
	}
	if err != nil {
		t.Fatal(err)
	}

	// The home page moved to the templ views and has its own list card.
	pages := []string{
		"/lists",
		"/search?q=Discovery&tab=lists",
		"/users/cardowner?tab=lists",
	}
	for _, path := range pages {
		code, body := getBody(t, http.DefaultClient, ts.URL+path)
		if code != http.StatusOK {
			t.Fatalf("%s = %d", path, code)
		}
		for _, title := range []string{"Slotted Discovery", "Uncovered Discovery"} {
			card := cardFor(t, body, title)
			for _, want := range []string{
				`class="list-card-title `,
				`class="list-card-meta muted `,
				`class="list-card-tags pill-row `,
			} {
				if !strings.Contains(card, want) {
					t.Errorf("%s card %q missing %s", path, title, want)
				}
			}
			if strings.Contains(card, "list-card-desc") {
				t.Errorf("%s card %q still renders a description slot", path, title)
			}
			if path != "/users/cardowner?tab=lists" {
				for _, want := range []string{
					`class="list-card-author `, `href="/users/cardowner"`,
					`list-card-avatar `, `data-slot="avatar"`,
				} {
					if !strings.Contains(card, want) {
						t.Errorf("%s card %q missing %s", path, title, want)
					}
				}
			}
			titleAt := strings.Index(card, `class="list-card-title `)
			coversAt := strings.Index(card, `class="list-covers`)
			metaAt := strings.Index(card, `class="list-card-meta muted `)
			if titleAt < 0 || coversAt < titleAt || metaAt < coversAt {
				t.Errorf("%s card %q is not ordered title, covers, then author", path, title)
			}
		}

		richCard := cardFor(t, body, "Slotted Discovery")
		if strings.Contains(richCard, "list-covers-empty") {
			t.Errorf("%s rendered an empty cover slot for a list with covers", path)
		}
		coverPart := strings.Split(richCard, `class="list-card-meta`)[0]
		if got := strings.Count(coverPart, "<img "); got != 5 {
			t.Errorf("%s rendered %d covers, want 5", path, got)
		}
		t.Logf("RICH CARD: %s", richCard)
		if !strings.Contains(richCard, `data-slot="badge"`) || !strings.Contains(richCard, ` pill"`) || !strings.Contains(richCard, `>&#43;2</span>`) {
			t.Errorf("%s did not clamp tags to three plus a +N pill", path)
		}
		if strings.Contains(richCard, "likes") {
			t.Errorf("%s card still renders the like counter", path)
		}

		emptyCard := cardFor(t, body, "Uncovered Discovery")
		if !strings.Contains(emptyCard, `list-covers-empty`) {
			t.Errorf("%s missing the empty cover placeholder for a list without covers", path)
		}
		if !strings.Contains(emptyCard, "list-cover-fallback") {
			t.Errorf("%s missing the fallback icon for an empty cover area", path)
		}
	}
}

func TestTagPreviewHelper(t *testing.T) {
	if got := tagPreview(nil); len(got) != 0 {
		t.Fatalf("tagPreview(nil) = %v", got)
	}
	if got := tagPreview([]string{"a", "b", "c"}); len(got) != 3 {
		t.Fatalf("tagPreview with three tags = %v", got)
	}
	got := tagPreview([]string{"a", "b", "c", "d", "e"})
	want := []string{"a", "b", "c", "+2"}
	if len(got) != len(want) {
		t.Fatalf("tagPreview with five tags = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("tagPreview with five tags = %v, want %v", got, want)
		}
	}
}
