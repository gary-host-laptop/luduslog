package web

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"luduslog/internal/models"
)

func TestLogEditorDatePickersAndClearableDropdowns(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	user, _ := st.CreateUser(ctx, "refineuser", "refineuser@example.test", "hash", false)
	mustSaveGamePlatform(t, st, "PC")
	mustSaveGamePlatform(t, st, "PlayStation 5")
	game := mustSaveGame(t, st, &models.Game{IGDBID: -7411, Slug: "refine-game", Title: "Refine Game", Category: "main_game", ReleaseStatus: "released"})
	client, _ := authedClient(t, ts, st, user)

	code, body := getBody(t, client, ts.URL+"/games/"+game.Slug+"/log")
	if code != http.StatusOK {
		t.Fatalf("log editor = %d", code)
	}
	logsStart := strings.Index(body, `data-log-panel="logs"`)
	logsEnd := strings.Index(body, `data-log-panel="journal"`)
	if logsStart < 0 || logsEnd <= logsStart {
		t.Fatal("logs panel was not rendered")
	}
	logs := body[logsStart:logsEnd]

	for _, want := range []string{
		`data-date-picker>`, `data-date-picker-trigger`, `data-date-picker-popup`,
		`data-date-picker-grid`, `data-date-picker-prev`, `data-date-picker-next`,
		`data-date-picker-today`, `data-date-picker-clear`,
		`name="started_at"`, `name="finished_at"`, `type="date"`,
		`bg-popover p-2 text-popover-foreground shadow-md ring-1 ring-foreground/10`,
		`date-picker-trigger flex h-8 w-full`,
		`date-picker-popup fixed z-50`,
	} {
		if !strings.Contains(logs, want) {
			t.Errorf("logs panel missing date picker markup %q", want)
		}
	}
	if got := strings.Count(logs, `data-date-picker-trigger`); got != 2 {
		t.Errorf("date picker triggers = %d, want 2", got)
	}
	if got := strings.Count(logs, `data-date-picker-popup`); got != 2 {
		t.Errorf("date picker popups = %d, want 2", got)
	}

	if got := strings.Count(logs, `data-clear-on-reselect`); got != 3 {
		t.Errorf("clear-on-reselect selects = %d, want 3", got)
	}
	if strings.Contains(logs, `data-templ-value=""`) {
		t.Error("logs panel still renders an empty placeholder option")
	}
	if strings.Contains(logs, `data-templ-placeholder="—"`) {
		t.Error("logs panel still renders an em-dash placeholder")
	}
}

func TestLogEditorToggleAndRatingAlignment(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	user, _ := st.CreateUser(ctx, "toggleuser", "toggleuser@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{IGDBID: -7412, Slug: "toggle-game", Title: "Toggle Game", Category: "main_game", ReleaseStatus: "released"})
	client, _ := authedClient(t, ts, st, user)

	code, body := getBody(t, client, ts.URL+"/games/"+game.Slug+"/log")
	if code != http.StatusOK {
		t.Fatalf("log editor = %d", code)
	}
	logsStart := strings.Index(body, `data-log-panel="logs"`)
	logsEnd := strings.Index(body, `data-log-panel="journal"`)
	if logsStart < 0 || logsEnd <= logsStart {
		t.Fatal("logs panel was not rendered")
	}
	logs := body[logsStart:logsEnd]

	toggleLabel := regexp.MustCompile(`<label[^>]*class="[^"]*inline-flex h-8[^"]*"[^>]*>`)
	matches := toggleLabel.FindAllString(logs, -1)
	if len(matches) == 0 {
		t.Fatal("no toggle fields rendered")
	}
	for _, label := range matches {
		for _, want := range []string{"justify-start", "text-sm", "font-normal"} {
			if !strings.Contains(label, want) {
				t.Errorf("toggle label missing %q: %s", want, label)
			}
		}
		for _, unwanted := range []string{"justify-center", "text-[0.72rem]", "text-[0.68rem]", "font-medium"} {
			if strings.Contains(label, unwanted) {
				t.Errorf("toggle label still has override %q: %s", unwanted, label)
			}
		}
	}

	for _, want := range []string{
		`log-rating-main col-span-2`,
		`<span class="log-band-head m-0 block text-sm font-bold leading-snug text-muted-foreground">Rating</span>`,
		`log-toggle-row log-toggle-field col-span-4 grid grid-cols-4 max-[640px]:col-span-2`,
	} {
		if !strings.Contains(logs, want) {
			t.Errorf("logs panel missing rating alignment markup %q", want)
		}
	}
	if ratingBlock := divBlockContaining(logs, "log-rating-main"); strings.Contains(ratingBlock, `gap-[0.55rem]`) || strings.Contains(ratingBlock, `[&_h2]:text-base`) {
		t.Error("rating field kept its mismatched heading gap or sizing")
	}
}
