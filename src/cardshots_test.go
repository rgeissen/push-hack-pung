package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The pictures the Modules page shows of a module's own interface (its card
// and its detail sheet), drawn at release time (make screens) from what is
// kept in the repository: each module's probe record and a sound of its
// own (scripts/screens/). The emulators' records carry no values: their
// panels show what Pung draws without the player's firmware or factory
// sounds, which never go into a package or a public page.

// Every module with a front panel can be drawn for its card: its probe
// record is kept (a new screen needs one: copy it from the Push's
// module-screen.json into scripts/screens/probes.json, and a sound of its
// own into values/, never an emulator's).
func TestCardShotInputs(t *testing.T) {
	probes := cardShotProbes(t)
	for _, id := range cardShotModules() {
		v, ok := probes[id]
		if !ok || v.Probe == nil || v.Probe.Meta["chain_params"] == "" {
			t.Errorf("%s draws a front panel, but scripts/screens/probes.json has no probe record of it", id)
		}
	}
	for id := range cardShotEmulators {
		if _, err := os.Stat(filepath.Join(cardShotDir, "values", id+".json")); err == nil {
			t.Errorf("%s: an emulator's values come from the player's firmware and factory sounds: none in scripts/screens/values", id)
		}
		if v, ok := probes[id]; ok && v.Probe != nil && len(v.Probe.Initial) > 0 {
			t.Errorf("%s: an emulator's probe record keeps no values (%d)", id, len(v.Probe.Initial))
		}
	}
}

// neutralValues: an emulator's panel without a sound of the player's: each
// parameter at its declared default, else a list at its first option and a
// number in the middle of its range (a sound list at its first place): an
// instrument at rest, made up by Pung, not read from any firmware.
func neutralValues(cm *compMeta) map[string]string {
	out := map[string]string{}
	if cm == nil {
		return out
	}
	out["preset_name"] = "Init" // (a sound with nothing in it, and called that)
	for k, m := range cm.Params {
		switch {
		case m.ReadOnly || m.Type == "string" || m.Type == "file" || m.Type == "canvas":
		case m.Default != nil:
			out[k] = strconv.FormatFloat(*m.Default, 'f', -1, 64)
		case m.Type == "enum":
			out[k] = "0"
		case k == "preset" || k == "performance":
			out[k] = strconv.FormatFloat(math.Max(m.Min, 0), 'f', -1, 64)
		case m.Type == "int":
			out[k] = strconv.Itoa(int(math.Round((m.Min + m.Max) / 2)))
		case m.Max > m.Min:
			out[k] = strconv.FormatFloat((m.Min+m.Max)/2, 'f', -1, 64)
		}
	}
	for _, k := range []string{"preset", "performance"} { // (its default can be "none": -1)
		if strings.HasPrefix(out[k], "-") {
			out[k] = "0"
		}
	}
	return out
}

type cardShotPage struct {
	File  string `json:"file"`
	Label string `json:"label"`
}

type cardShotIndex struct {
	Panel string         `json:"panel,omitempty"`
	Pages []cardShotPage `json:"pages,omitempty"`
	// Default: a module without a front panel of its own: the first of the
	// pages Pung draws for it (Pages: the first few)
	Default string `json:"default,omitempty"`
	// Look: what the pictures are drawn in: "strip", the one every window, the Rack and the apps have (strip.go). A
	// catalog and the website refuse pictures of another (scripts/catalog-ui.py, the site's build.py)
	Look string `json:"look"`
	// Light: every picture has one for a light page beside it, "<name>-light.png"
	Light bool `json:"light"`
}

// how many of a module's pictures are kept: the compartments of one with screens of its own, and the first pages of one
// that Pung draws (they are alike: its controls, eight to a page)
const (
	cardShotComps        = 24
	cardShotDefaultPages = 4
)

// cardShotKinds: what each instrument is and is called (scripts/screens/kinds.json)
func cardShotKinds() map[string]struct{ Kind, Name string } {
	kinds := map[string]struct{ Kind, Name string }{}
	if raw, err := screenList("kinds.json"); err == nil {
		json.Unmarshal(raw, &kinds) //nolint:errcheck
	}
	return kinds
}

// cardShotValues: the sound a picture shows: the module's own as it starts; one kept for it (values), or made up for the
// front page (hero-values: Pung's own, never one of a firmware's); and for an emulator that has none, a neutral one.
func cardShotValues(id string, rec *probeRecord) map[string]string {
	vals := map[string]string{}
	for k, x := range rec.Initial {
		vals[k] = x
	}
	if cardShotEmulators[id] {
		cm := buildMeta(id, func(k string) (string, bool) { s, ok := rec.Meta[k]; return s, ok })
		for k, x := range neutralValues(cm) {
			if _, ok := vals[k]; !ok {
				vals[k] = x
			}
		}
	}
	for _, d := range []string{"hero-values", "values"} {
		if raw, err := os.ReadFile(filepath.Join(cardShotDir, d, id+".json")); err == nil {
			json.Unmarshal(raw, &vals) //nolint:errcheck
		}
	}
	return vals
}

// TestCardShots writes what the pictures are drawn from (make screens; scripts/draw-shots.py draws them, as a window does):
// PUNG_CARD_SHOTS=<out dir> gets faces.json, index.json, and for each instrument the steps of its front panel
// (<id>/panel.json) and of each other compartment, or of the first pages Pung makes for it (<id>/p-NN.json).
func TestCardShots(t *testing.T) {
	out := os.Getenv("PUNG_CARD_SHOTS")
	if out == "" {
		t.Skip("PUNG_CARD_SHOTS not set")
	}
	t.Setenv("PUNG_GALLERY_LOOK", lookStrip)
	probes := cardShotProbes(t)
	screenMu.Lock()
	screenResults = probes
	screenMu.Unlock()
	initFaces()
	os.MkdirAll(out, 0o755)
	if err := os.WriteFile(filepath.Join(out, "faces.json"), windowFaces(), 0o644); err != nil {
		t.Fatal(err)
	}
	kinds := cardShotKinds()
	custom := map[string]bool{}
	for _, id := range cardShotModules() {
		custom[id] = true
	}
	var ids []string
	for id := range probes {
		if custom[id] || !cardShotEmulators[id] {
			ids = append(ids, id)
		}
	}
	for id := range custom {
		if _, ok := probes[id]; !ok {
			t.Errorf("%s: no probe record", id)
		}
	}
	if only := os.Getenv("PUNG_CARD_ONLY"); only != "" { // (a new instrument's pictures alone: id,id)
		ids = strings.Split(only, ",")
	}
	sort.Strings(ids)
	index := map[string]cardShotIndex{}
	empty, _ := filepath.Abs(t.TempDir())
	own := 0
	for _, id := range ids {
		v := probes[id]
		if v.Probe == nil || v.Probe.Meta["chain_params"] == "" && v.Probe.Meta["ui_hierarchy"] == "" {
			if custom[id] {
				t.Errorf("%s: no probe record", id)
			}
			continue
		}
		vals := cardShotValues(id, v.Probe)
		ovDir := empty
		if _, err := os.Stat(filepath.Join("../overrides", id, "push_ui.js")); err == nil {
			ovDir, _ = filepath.Abs("../overrides")
		} else if _, err := os.Stat(filepath.Join("../native", id, "push_ui.js")); err == nil || custom[id] {
			ovDir, _ = filepath.Abs("../native") // (its units and its theme, where Pung draws its pages)
		}
		if !custom[id] {
			galleryKinds[id], galleryNames[id] = kinds[id].Kind, kinds[id].Name
		}
		g := openGallery(t, ovDir, id, v.Probe, vals)
		if g == nil || len(g.cm.Banks) == 0 {
			continue
		}
		dir := filepath.Join(out, id)
		os.MkdirAll(dir, 0o755)
		u, ix := g.u, cardShotIndex{Look: lookStrip, Light: true}
		// one picture: what the strip shows now, as the steps that draw it
		frame := func(file string) {
			g.put()
			u.rowsUntil, u.strip.shown = time.Time{}, nil
			u.render(0)
			if u.lastOps == nil || !u.strip.on {
				t.Errorf("%s: %s is not drawn as a strip", id, file)
				return
			}
			if err := os.WriteFile(filepath.Join(dir, strings.TrimSuffix(file, ".png")+".json"), opFrame(u.lastOps, newOpHave()), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		p, cm, _ := u.currentBank()
		if cm == nil {
			t.Errorf("%s: no pages", id)
			continue
		}
		comps := stripComps(cm, p.Name)
		if !custom[id] && len(comps) == 1 { // Pung's own pages, a tab each
			u.stripSync(p, cm)
			for i := 0; i < len(u.strip.tabs) && i < cardShotDefaultPages; i++ {
				u.stripGo(i)
				fn := fmt.Sprintf("p-%02d.png", i)
				frame(fn)
				ix.Pages = append(ix.Pages, cardShotPage{File: fn, Label: u.strip.tabs[i].label})
			}
		} else {
			for i, c := range comps {
				if len(ix.Pages) >= cardShotComps {
					t.Logf("%s: %d compartments, the first %d drawn", id, len(comps), i)
					break
				}
				u.stripSync(p, cm)
				u.stripToComp(i)
				if oc := g.set.compartment(c.id); oc != nil && oc.takeover && ix.Panel == "" {
					ix.Panel = "panel.png"
					frame(ix.Panel)
					continue
				}
				fn := fmt.Sprintf("p-%02d.png", i)
				frame(fn)
				ix.Pages = append(ix.Pages, cardShotPage{File: fn, Label: c.label})
			}
		}
		if ix.Panel == "" && len(ix.Pages) > 0 {
			ix.Default = ix.Pages[0].File
		}
		if custom[id] && ix.Panel == "" {
			t.Errorf("%s: no front panel drawn", id)
			continue
		}
		if ix.Panel != "" {
			own++
		}
		index[id] = ix
	}
	t.Logf("%d modules with a front panel of their own, %d with Pung's own pages", own, len(index)-own)
	raw, _ := json.MarshalIndent(index, "", " ")
	if err := os.WriteFile(filepath.Join(out, "index.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

// A front panel in a strip ends above its foot, which is Pung's (docs/overrides.md): nothing it writes is cut off by the
// tabs. Orbit Rooms' row of controls was, in every window and in the Rack (2026-12-22): it asked for the segment mode's
// two names and not for a strip's.
func TestAPanelsRowStandsAboveTheFoot(t *testing.T) {
	t.Setenv("PUNG_GALLERY_LOOK", lookStrip)
	probes := cardShotProbes(t)
	screenMu.Lock()
	screenResults = probes
	screenMu.Unlock()
	initFaces()
	for _, id := range cardShotModules() {
		if probes[id].Probe == nil {
			continue
		}
		vals := map[string]string{}
		for k, x := range probes[id].Probe.Initial {
			vals[k] = x
		}
		ovDir, _ := filepath.Abs("../overrides")
		if _, err := os.Stat(filepath.Join(ovDir, id, "push_ui.js")); err != nil {
			ovDir, _ = filepath.Abs("../native")
		}
		g := openGallery(t, ovDir, id, probes[id].Probe, vals)
		if g == nil {
			continue
		}
		p, cm, _ := g.u.currentBank()
		if cm == nil {
			continue
		}
		for i, c := range stripComps(cm, p.Name) {
			if oc := g.set.compartment(c.id); oc == nil || !oc.takeover {
				continue
			}
			g.u.stripSync(p, cm)
			g.u.stripToComp(i)
			g.put()
			g.u.rowsUntil, g.u.strip.shown = time.Time{}, nil
			g.u.render(0)
			var msg any
			json.Unmarshal(opFrame(g.u.lastOps, newOpHave()), &msg) //nolint:errcheck
			var cut []string
			var walk func(any)
			walk = func(x any) {
				switch x := x.(type) {
				case map[string]any:
					for _, y := range x {
						walk(y)
					}
				case []any:
					if len(x) > 4 {
						kind, _ := x[0].(string)
						at, isAt := x[2].(float64)
						if s, ok := x[3].(string); ok && isAt && (kind == "t" || kind == "s") && at > stripFootY+1 && strings.TrimSpace(s) != "" {
							cut = append(cut, fmt.Sprintf("%q at %g", s, at))
						}
					}
					for _, y := range x {
						walk(y)
					}
				}
			}
			walk(msg)
			if len(cut) > 0 {
				t.Errorf("%s, %s: written into the strip's foot, which begins at %g: %s", id, c.label, stripFootY, strings.Join(cut[:min(4, len(cut))], ", "))
			}
		}
	}
}
