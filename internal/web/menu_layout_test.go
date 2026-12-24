package web

import (
	"context"
	"strings"
	"testing"
)

func TestDropdownRowsShareHeightAndSpacing(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	user, _ := st.CreateUser(ctx, "menurows", "menurows@example.test", "hash", false)
	client, _ := authedClient(t, ts, st, user)

	_, body := getBody(t, client, ts.URL+"/")

	contentStart := strings.Index(body, `id="account-menu"`)
	if contentStart < 0 {
		t.Fatal("account menu content is missing")
	}
	contentTagStart := strings.LastIndex(body[:contentStart], "<div")
	contentTagEnd := strings.Index(body[contentStart:], ">")
	if contentTagStart < 0 || contentTagEnd < 0 {
		t.Fatal("could not isolate account menu content tag")
	}
	contentTag := body[contentTagStart : contentStart+contentTagEnd+1]
	for _, want := range []string{"flex", "flex-col", "gap-0.5"} {
		if !strings.Contains(contentTag, want) {
			t.Errorf("dropdown menu content missing %q: %s", want, contentTag)
		}
	}

	submitStart := strings.Index(body, `menu-submit-button`)
	if submitStart < 0 {
		t.Fatal("account menu has no submit row")
	}
	buttonStart := strings.LastIndex(body[:submitStart], "<button")
	if buttonStart < 0 {
		t.Fatal("could not isolate logout button")
	}
	buttonTagEnd := strings.Index(body[submitStart:], ">")
	if buttonTagEnd < 0 {
		t.Fatal("logout button is not closed")
	}
	buttonTag := body[buttonStart : submitStart+buttonTagEnd+1]
	for _, want := range []string{"leading-[inherit]", "font-medium", "text-[0.82rem]"} {
		if !strings.Contains(buttonTag, want) {
			t.Errorf("submit menu row missing %q: %s", want, buttonTag)
		}
	}
	if strings.Contains(buttonTag, "leading-[1.2]") {
		t.Errorf("submit menu row retains the shorter line-height: %s", buttonTag)
	}

	if !strings.Contains(menuFallbackClass(""), "gap-0.5") {
		t.Error("noscript menu fallback is missing the row gap")
	}
}
