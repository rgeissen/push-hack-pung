package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestGuideShots draws the makers' guide's first picture (pung.live, guide-instruments.html): Stereoid's first page with no
// screen file at all. Drawn as every other picture (TestCardShots, scripts/draw-shots.py): PUNG_GUIDE_SHOTS=<out dir>;
// site/guide-shots.sh runs it and keeps it. (Its second, the page with a theme, is a Push's: a theme is seen there alone.)
func TestGuideShots(t *testing.T) {
	out := os.Getenv("PUNG_GUIDE_SHOTS")
	if out == "" {
		t.Skip("PUNG_GUIDE_SHOTS not set")
	}
	const id = "stereoid"
	t.Setenv("PUNG_GALLERY_LOOK", lookStrip)
	probes := cardShotProbes(t)
	screenMu.Lock()
	screenResults = probes
	screenMu.Unlock()
	initFaces()
	os.MkdirAll(out, 0o755) //nolint:errcheck
	os.WriteFile(filepath.Join(out, "faces.json"), windowFaces(), 0o644)
	galleryKinds[id], galleryNames[id] = cardShotKinds()[id].Kind, cardShotKinds()[id].Name
	const name = "stereoid-default"
	g := openGallery(t, t.TempDir(), id, probes[id].Probe, cardShotValues(id, probes[id].Probe))
	if g == nil {
		t.Fatal("no gallery")
	}
	g.put()
	g.u.rowsUntil, g.u.strip.shown = time.Time{}, nil
	g.u.render(0)
	os.MkdirAll(filepath.Join(out, name), 0o755) //nolint:errcheck
	if err := os.WriteFile(filepath.Join(out, name, "panel.json"), opFrame(g.u.lastOps, newOpHave()), 0o644); err != nil {
		t.Fatal(err)
	}
	index := map[string]any{name: cardShotIndex{Panel: "panel.png", Look: lookStrip, Light: true}}
	raw, _ := json.MarshalIndent(index, "", " ")
	os.WriteFile(filepath.Join(out, "index.json"), raw, 0o644)
}
