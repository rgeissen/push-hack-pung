package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every kind a Pung says it runs on is named by the page's place switcher and
// counted as a computer or a Push where the page's wording differs: a PC's own
// page called it "This Push" (2026-12-04), as places.js knew a Push and a Mac; a Move's called itself "Your Push"
// (2026-12-08).
func TestEveryKindIsNamedOnThePage(t *testing.T) {
	read := func(f string) string {
		b, err := os.ReadFile(filepath.Join("web", f))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	places, app, mods, css := read("places.js"), read("app.js"), read("modules.js"), read("app.css")
	for _, k := range []deploymentKind{kindPush, kindMac, kindPC, kindMove} {
		if !strings.Contains(places, " "+k.Kind+": { label:") {
			t.Errorf("places.js does not name the kind %q", k.Kind)
		}
		if k.Kind == "push" || k.Kind == "move" { // (a Move is no computer: its page is a Push's in wording)
			continue
		}
		for name, src := range map[string]string{"app.js": app, "modules.js": mods, "app.css": css} {
			if !strings.Contains(src, `"`+k.Kind+`"`) {
				t.Errorf("%s does not count the computer kind %q", name, k.Kind)
			}
		}
	}
}
