package web

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestLegacyStylingCleanup guards against reintroducing the old marker-class
// styling model, parent descendant overrides for primitives, or style-nova.
func TestLegacyStylingCleanup(t *testing.T) {
	if _, err := os.Stat("../../assets/css/style-nova.css"); err == nil {
		t.Error("assets/css/style-nova.css should be removed")
	}
	globals, err := os.ReadFile("../../assets/css/globals.css")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(globals), "style-nova") {
		t.Error("globals.css still references style-nova.css")
	}

	sources := map[string]string{}
	templates, err := filepath.Glob("*.templ")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range templates {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		sources[name] = string(data)
	}
	for _, name := range []string{"templ_helpers.go", "static/app.js"} {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		sources[name] = string(data)
	}

	classAttr := regexp.MustCompile(`(?:class="([^"]*)"|Class:\s*"([^"]*)")`)
	markers := map[string]bool{
		"btn": true, "btn-sm": true, "btn-danger": true, "btn-primary": true,
		"card": true, "pill": true, "field-hint": true, "check": true,
		"form-row": true, "stack": true, "section-head": true, "muted": true,
	}
	markerOverride := regexp.MustCompile(`\[&[^\]]*\.(?:btn|btn-sm|btn-danger|btn-primary|card|pill|field-hint|check|form-row|stack|section-head|muted)(?:[\s.\]:]|$)`)
	for name, src := range sources {
		for _, m := range classAttr.FindAllStringSubmatch(src, -1) {
			val := m[1]
			if val == "" {
				val = m[2]
			}
			for _, tok := range strings.Fields(val) {
				if markers[tok] {
					t.Errorf("%s still uses legacy marker class %q", name, tok)
				}
			}
		}
		if m := markerOverride.FindString(src); m != "" {
			t.Errorf("%s still uses a parent marker override %q", name, m)
		}
	}
}
