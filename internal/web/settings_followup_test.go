package web

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"luduslog/internal/models"
)

func TestSettingsHeadingLabelsMatchSectionHeadings(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	alice, _ := st.CreateUser(ctx, "alice", "alice@example.test", "hash", false)
	if _, err := st.DB.ExecContext(ctx, `UPDATE users SET avatar='avatar.png', header='header.png' WHERE id=?`, alice.ID); err != nil {
		t.Fatal(err)
	}
	client, _ := authedClient(t, ts, st, alice)

	code, profile := getBody(t, client, ts.URL+"/settings")
	if code != http.StatusOK {
		t.Fatalf("settings = %d", code)
	}
	for _, field := range []string{"display_name", "bio", "avatar_upload", "header_upload", "links"} {
		re := regexp.MustCompile(`(?s)<h3 class="[^"]*">\s*<label[^>]*for="` + field + `"[^>]*class="([^"]*)"`)
		m := re.FindStringSubmatch(profile)
		if len(m) == 0 {
			t.Errorf("profile field %s heading is not wrapped in an h3 label", field)
			continue
		}
		if !strings.Contains(m[1], "text-[0.8rem]") || !strings.Contains(m[1], "font-medium") || strings.Contains(m[1], "font-bold") || strings.Contains(m[1], "text-base") {
			t.Errorf("profile field %s label does not use the light small heading style: %q", field, m[1])
		}
	}
	for _, title := range []string{"Trophy", "Widgets", "Favourite games"} {
		re := regexp.MustCompile(`<h3 class="([^"]*)">` + title + `</h3>`)
		m := re.FindStringSubmatch(profile)
		if len(m) == 0 {
			t.Errorf("profile section %q missing its h3", title)
			continue
		}
		if !strings.Contains(m[1], "text-[0.8rem]") || !strings.Contains(m[1], "font-medium") || strings.Contains(m[1], "font-bold") || strings.Contains(m[1], "text-base") {
			t.Errorf("profile section %q does not use the light small heading style: %q", title, m[1])
		}
	}
	for _, field := range []string{"overview_widget_1", "overview_widget_2", "widget_1_review_id", "widget_1_list_id"} {
		re := regexp.MustCompile(`(?s)<h4 class="[^"]*">\s*<label[^>]*for="` + field + `"[^>]*class="([^"]*)"`)
		m := re.FindStringSubmatch(profile)
		if len(m) == 0 {
			t.Errorf("widget field %s heading is not wrapped in an h4 label", field)
			continue
		}
		if !strings.Contains(m[1], "text-[0.8rem]") || !strings.Contains(m[1], "font-medium") || strings.Contains(m[1], "font-bold") {
			t.Errorf("widget field %s does not use the light small heading style: %q", field, m[1])
		}
	}
	for _, name := range []string{"remove_avatar", "remove_header"} {
		if !strings.Contains(profile, `name="`+name+`"`) || !strings.Contains(profile, `role="switch"`) {
			t.Errorf("profile media removal %q is not a toggle switch", name)
		}
	}
	if strings.Contains(profile, `data-slot="checkbox"`) {
		t.Error("settings profile still renders a checkbox control")
	}

	code, privacy := getBody(t, client, ts.URL+"/settings?tab=privacy")
	if code != http.StatusOK {
		t.Fatalf("privacy settings = %d", code)
	}
	for _, want := range []string{
		"Profile access", "Activity visibility",
		`text-[0.8rem] font-medium leading-snug">Profile access</h3>`,
		`text-[0.8rem] font-medium leading-snug">Activity visibility</h3>`,
	} {
		if !strings.Contains(privacy, want) {
			t.Errorf("privacy heading missing %q", want)
		}
	}
	if strings.Contains(privacy, `"text-base">Profile access`) || strings.Contains(privacy, `"text-base">Activity visibility`) {
		t.Error("privacy subsection headings are still large/bold")
	}
	rowAt := strings.Index(privacy, `class="profile-access-checks flex flex-wrap items-center`)
	if rowAt < 0 {
		t.Fatal("profile access controls are not in a horizontal row")
	}
	row := privacy[rowAt:]
	row = row[:strings.Index(row, "</div>")]
	for _, want := range []string{
		`name="private_profile"`, "Private profile",
		`name="manually_approves"`, "Manually approve followers",
		`name="hide_social_graph"`, "Hide followers and following",
		"h-8", "rounded-[6px]", "rounded-[5px]", "rounded-[3px]", `role="switch"`,
		`bg-[#13141c]`,
		`peer-checked:[&_.toggle-thumb]:translate-x-[14px]`,
		`peer-checked:[&_.toggle-thumb]:bg-[#7aa2f7]`,
		`bg-[#24283b]`, `bg-[#565f89]`,
		`transition-[translate,background-color]`, "duration-200", "ease-out",
	} {
		if !strings.Contains(row, want) {
			t.Errorf("profile access row missing %q", want)
		}
	}
	if strings.Contains(row, "only approved followers see your logs and lists") || strings.Contains(row, "Manually approve follow requests") || strings.Contains(row, `data-slot="checkbox"`) || strings.Contains(row, "#9ece6a") {
		t.Error("profile access row still contains old labels, checkbox controls, or the green thumb")
	}
	if got := strings.Count(row, `role="switch"`); got != 3 {
		t.Errorf("profile access row has %d switches, want 3", got)
	}

	code, prefs := getBody(t, client, ts.URL+"/settings?tab=preferences")
	if code != http.StatusOK {
		t.Fatalf("preferences settings = %d", code)
	}
	for _, name := range []string{"high_contrast", "adult_optin"} {
		if !strings.Contains(prefs, `name="`+name+`"`) || !strings.Contains(prefs, `role="switch"`) {
			t.Errorf("preference %q is not a toggle switch", name)
		}
	}
	if strings.Contains(prefs, `data-slot="checkbox"`) {
		t.Error("preferences still render a checkbox control")
	}
}

func TestGameAveragePlaytimeDisplayPreference(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	alice, _ := st.CreateUser(ctx, "alice", "alice@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{
		IGDBID: -6841, Slug: "playtime-pref-game", Title: "Playtime Pref Game", ReleaseStatus: "released",
		TimeToBeat: &models.TimeToBeat{Hastily: 19800, Normally: 28800, Completely: 54000},
	})
	client, _ := authedClient(t, ts, st, alice)
	setPreference := func(value string) {
		t.Helper()
		if _, err := st.DB.ExecContext(ctx, `UPDATE users SET time_display=? WHERE id=?`, value, alice.ID); err != nil {
			t.Fatal(err)
		}
	}

	setPreference("always")
	code, body := getBody(t, client, ts.URL+"/games/"+game.Slug)
	if code != http.StatusOK {
		t.Fatalf("game page = %d", code)
	}
	if !strings.Contains(body, `class="time-blocks`) || strings.Contains(body, `class="time-reveal`) || strings.Contains(body, "ph-eye-closed") || !strings.Contains(body, "Completionist") {
		t.Error("Always should show all three average playtime blocks directly")
	}

	setPreference("click")
	code, body = getBody(t, client, ts.URL+"/games/"+game.Slug)
	if code != http.StatusOK {
		t.Fatalf("game page = %d", code)
	}
	if strings.Contains(body, "Show playtimes") || strings.Contains(body, "<details open") {
		t.Error("On click should not render a separate Show playtimes card")
	}
	if got := strings.Count(body, `class="time-reveal group absolute inset-0"`); got != 3 {
		t.Errorf("On click disclosures = %d, want one per playtime card", got)
	}
	if got := strings.Count(body, "ph-light ph-eye-closed"); got != 3 {
		t.Errorf("closed-eye icons = %d, want 3", got)
	}
	if got := strings.Count(body, "ph-light ph-eye "); got != 3 {
		t.Errorf("open-eye icons = %d, want 3", got)
	}
	if !strings.Contains(body, `class="time-blocks`) {
		t.Error("On click should keep the playtime cards rendered")
	}
	// Anonymous visitors are not subject to the viewer's preference.
	code, anon := getBody(t, http.DefaultClient, ts.URL+"/games/"+game.Slug)
	if code != http.StatusOK {
		t.Fatalf("anonymous game page = %d", code)
	}
	if strings.Contains(anon, `class="time-reveal`) || strings.Contains(anon, "ph-eye-closed") || !strings.Contains(anon, `class="time-blocks`) {
		t.Error("anonymous visitors should always see average playtimes")
	}

	setPreference("played")
	code, body = getBody(t, client, ts.URL+"/games/"+game.Slug)
	if code != http.StatusOK {
		t.Fatalf("game page = %d", code)
	}
	if strings.Contains(body, `class="time-blocks`) || strings.Contains(body, "Show playtimes") || strings.Contains(body, "Completionist") || strings.Contains(body, "ph-eye-closed") {
		t.Error("Only played should hide average playtimes for an unplayed game")
	}
	if err := st.SetShelf(ctx, alice.ID, game.ID, "played"); err != nil {
		t.Fatal(err)
	}
	code, body = getBody(t, client, ts.URL+"/games/"+game.Slug)
	if code != http.StatusOK {
		t.Fatalf("game page = %d", code)
	}
	if !strings.Contains(body, `class="time-blocks`) || strings.Contains(body, `class="time-reveal`) {
		t.Error("Only played should show average playtimes directly once the game is marked played")
	}
}

func TestEveryCheckboxUsesToggleSwitch(t *testing.T) {
	files, err := filepath.Glob("*.templ")
	if err != nil {
		t.Fatal(err)
	}
	checkboxInput := regexp.MustCompile(`(?s)<input[^>]*type="checkbox"`)
	for _, name := range files {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		src := string(data)
		if name == "ui_bits.templ" {
			if strings.Count(src, `type="checkbox"`) != 1 {
				t.Errorf("ui_bits.templ should contain the single shared native toggle input")
			}
			if strings.Contains(src, "checkbox.Checkbox") {
				t.Error("ui_bits.templ should not use the checkbox primitive")
			}
			continue
		}
		if strings.Contains(src, "checkbox.Checkbox") {
			t.Errorf("%s still uses the checkbox primitive", name)
		}
		if loc := checkboxInput.FindStringIndex(src); loc != nil {
			t.Errorf("%s still renders a raw checkbox input at byte %d", name, loc[0])
		}
	}
}
