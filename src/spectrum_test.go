package main

import (
	"bytes"
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// g.spectrum: a maker's own picture gets the sound behind it, over g.filter's axis. Silent it draws nothing and says so;
// with a tone sounding, the tone stands where the axis has it. A strip's card gets one area, not a step a pixel.
func TestASpectrumBehindAMakersOwnPicture(t *testing.T) {
	initFaces()
	root, ov := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(root, "sound_generators", "spec"), 0o755)
	os.WriteFile(filepath.Join(root, "sound_generators", "spec", "module.json"), []byte(`{"id":"spec","component_type":"sound_generator"}`), 0o644)
	os.MkdirAll(filepath.Join(ov, "spec"), 0o755)
	os.WriteFile(filepath.Join(ov, "spec", "push_ui.js"), []byte(`
push.compartment({ id: "own", label: "Own", pages: [{ label: "One", keys: ["a"] }],
  screen: function (g, v) { g.filter(0, 0, g.w, 60, { cutoff: "a" }); } });
push.compartment({ id: "main", label: "Main", pages: [{ label: "One", keys: ["a"] }],
  screen: function (g, v) { if (g.spectrum(0, 0, g.w, 60)) g.fill(0, 70, 10, 10, "#ff0000"); } });`), 0o644)
	set := newOverrides(ov).get(root, "spec")
	if set == nil || set.failed != "" {
		t.Fatalf("the screen did not load: %+v", set)
	}
	c := set.compartment("main")
	w := &ovWidget{keys: []string{"a"}, draw: c.screen}
	vals := map[string]ovValue{"a": {Value: "0", Name: "a", Known: true, Max: 1}}
	s := &Slot{}
	ls := &liveSession{slot: s, pics: map[string]*livePic{}, subs: map[chan []byte]bool{}}
	draw := func(img *image.NRGBA, card bool) {
		pl := placement{w: w, col: 0, span: 8, live: ls, liveOut: ls.frame(), liveKey: "t/spec", card: card}
		if !set.render(img, pl, vals, "", slotColor(0)) {
			t.Fatalf("not drawn: %s", set.failed)
		}
	}
	marked := func(img *image.NRGBA) bool { // the screen heard that there was a sound to draw
		for y := 0; y < scrH; y++ {
			for x := 0; x < scrW; x++ {
				if p := img.NRGBAAt(x, y); p.R > 200 && p.G < 40 && p.B < 40 {
					return true
				}
			}
		}
		return false
	}
	silent := image.NewNRGBA(image.Rect(0, 0, scrW, scrH))
	draw(silent, false) // (registers the wish with the session)
	if marked(silent) {
		t.Error("nothing has sounded, and the screen was told a spectrum was drawn")
	}
	ph := 0.0
	for i := 0; i < 8; i++ {
		s.live.feedAudio(block(0.5, 1000, 1470, &ph))
	}
	time.Sleep(20 * time.Millisecond)
	ls.tick()
	if len(ls.frame().Spec) != liveSpecCols {
		t.Fatalf("the screen's wish did not reach the session: %d columns", len(ls.frame().Spec))
	}
	loud := image.NewNRGBA(image.Rect(0, 0, scrW, scrH))
	draw(loud, false)
	if !marked(loud) {
		t.Fatal("a tone sounds, and the screen was told nothing was drawn")
	}

	// where the tone stands: the highest point of the edge the picture is drawn from
	line := spectrumLine(ls.frame().Spec, 0, 600, 0, 60)
	at, top := 0.0, 60.0
	for i := 0; i < len(line); i += 2 {
		if line[i+1] < top {
			at, top = line[i], line[i+1]
		}
	}
	if f := 20 * math.Pow(10, fltDecades*at/600); f < 900 || f > 1110 {
		t.Errorf("a tone of 1 kHz stands at %.0f Hz", f)
	}
	if line[0] != 0 || line[len(line)-2] != 600 {
		t.Errorf("the edge runs from %.0f to %.0f, not over the whole width", line[0], line[len(line)-2])
	}

	// Pung's own filter picture wakes the same way: drawn while nothing sounds, it is drawn anew once something does
	fw := &ovWidget{keys: []string{"a"}, draw: set.compartment("own").screen}
	filter := func(out liveOut) []byte {
		img := image.NewNRGBA(image.Rect(0, 0, scrW, scrH))
		if !set.render(img, placement{w: fw, col: 0, span: 8, live: ls, liveOut: out, liveKey: "t/own"}, vals, "", slotColor(0)) {
			t.Fatalf("not drawn: %s", set.failed)
		}
		return img.Pix
	}
	before := filter(liveOut{})
	if after := filter(ls.frame()); bytes.Equal(before, after) {
		t.Error("the filter's picture kept from the silence stayed when the sound began")
	}
}
