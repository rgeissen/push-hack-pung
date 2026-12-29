package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// What the family's instruments share stands once in native/family and as a copy in each of them (an instrument is built
// from its own folder alone): no copy differs, and nothing shared knows the instrument it is in. native/family/sync.py writes them.
func TestTheFamilysPartsAreTheSameEverywhere(t *testing.T) {
	root := filepath.Join("..", "native")
	if _, err := os.Stat(filepath.Join(root, "family")); err != nil {
		t.Skip("the family's instruments are not checked out here (scripts/instruments.py)")
	}
	engines, _ := filepath.Glob(filepath.Join(root, "family", "dsp", "*"))
	if len(engines) == 0 {
		t.Fatal("native/family/dsp is empty")
	}
	parts := regexp.MustCompile(`(?s)// <family:(\w+)>\n(.*?)// </family:(\w+)>`)
	dirs, _ := os.ReadDir(root)
	seen := map[string]bool{}
	for _, d := range dirs {
		if st, err := os.Stat(filepath.Join(root, d.Name())); err != nil || !st.IsDir() || d.Name() == "family" { // (Stat: an instrument may be a link to a private checkout)
			continue
		}
		for _, e := range engines {
			b, err := os.ReadFile(filepath.Join(root, d.Name(), "dsp", filepath.Base(e)))
			if err != nil {
				continue
			}
			seen[filepath.Base(e)] = true
			if w, _ := os.ReadFile(e); string(w) != string(b) {
				t.Errorf("%s: dsp/%s is not what native/family has: run native/family/sync.py", d.Name(), filepath.Base(e))
			}
		}
		ui, _ := os.ReadFile(filepath.Join(root, d.Name(), "push_ui.js"))
		for _, m := range parts.FindAllStringSubmatch(string(ui), -1) {
			seen[m[1]] = true
			w, err := os.ReadFile(filepath.Join(root, "family", "ui", m[1]+".js"))
			if err != nil || m[1] != m[3] || string(w) != m[2] {
				t.Errorf("%s: the screen's part %q is not what native/family has: run native/family/sync.py", d.Name(), m[1])
			}
			for _, x := range dirs {
				if x.IsDir() && x.Name() != "family" && strings.Contains(strings.ToLower(m[2]), x.Name()) {
					t.Errorf("the family's part %q names %s", m[1], x.Name())
				}
			}
		}
	}
	for _, k := range []string{"fam_routes.h", "fam_panel.h", "fx_reverb.h", "fx_chorus.h", "fx_phaser.h", "fx_delay.h", "fx_drive.h", "fx_eq.h", "fam_arp.h", "fam_chord.h", "base", "mod", "reverb", "chorus", "phaser", "delay", "drive", "eq", "arp", "chord"} {
		if !seen[k] {
			t.Errorf("no instrument has the family's %s", k)
		}
	}
}
