package web

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestLegacyStylingCleanup guards against reintroducing the old marker-class
// styling model, parent descendant overrides for primitives, or style-nova.
// It scans every template (including shared components), app Go sources, and
// app.js, not only simple quoted class attributes.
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
	addFile := func(path string) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		sources[path] = string(data)
	}
	for _, root := range []string{".", "../../components"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			name := d.Name()
			switch {
			case strings.HasSuffix(name, ".templ"):
				addFile(path)
			case root == "." && strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") && !strings.HasSuffix(name, "_templ.go"):
				addFile(path)
			case root == "." && strings.HasSuffix(name, ".js"):
				addFile(path)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	literal := regexp.MustCompile(`"([^"\n]*)"|` + "`([^`]*)`")
	directClass := regexp.MustCompile(`(?:class=|Class:\s*|className\s*[:=]\s*|classList\.\w+\(\s*|class=\{\s*)$`)
	markers := map[string]bool{
		"btn": true, "btn-sm": true, "btn-danger": true, "btn-primary": true,
		"card": true, "pill": true, "field-hint": true, "check": true,
		"form-row": true, "stack": true, "section-head": true, "muted": true,
	}
	markerOverride := regexp.MustCompile(`\[&[^\]]*\.(?:btn|btn-sm|btn-danger|btn-primary|card|pill|field-hint|check|form-row|stack|section-head|muted)(?:[\s.>\]:]|$)`)
	for name, src := range sources {
		for _, m := range literal.FindAllStringSubmatchIndex(src, -1) {
			val := ""
			if m[2] >= 0 {
				val = src[m[2]:m[3]]
			} else if m[4] >= 0 {
				val = src[m[4]:m[5]]
			}
			tokens := strings.Fields(val)
			var bad []string
			for _, tok := range tokens {
				if markers[tok] {
					bad = append(bad, tok)
				}
			}
			if len(bad) == 0 {
				continue
			}
			prefix := src[max(0, m[0]-40):m[0]]
			if len(tokens) < 2 && !directClass.MatchString(prefix) {
				continue
			}
			for _, tok := range bad {
				t.Errorf("%s still uses legacy marker class %q in %q", name, tok, val)
			}
		}
		if m := markerOverride.FindString(src); m != "" {
			t.Errorf("%s still uses a parent marker override %q", name, m)
		}
	}
}
