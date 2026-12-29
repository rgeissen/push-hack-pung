package main

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"image"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// A grip rides on the recording as the steps do: a picture laid in at a place
// brings its grips to that place, a frame laid in whole or a layer replaces
// what was there, and a picture nobody records holds none.
func TestGripsRideTheRecording(t *testing.T) {
	inner := image.NewNRGBA(image.Rect(0, 0, 100, 50))
	r := recBegin(inner)
	grip(inner, picGrip{X: 10, Y: 20, KX: "a", SX: 0.1})
	grip(inner, picGrip{X: 1, Y: 2, KX: "#attack", SX: 0.1}) // a number the screen gave: no control
	grip(inner, picGrip{X: 1, Y: 2, KY: "b"})                // a way that moves nothing
	grip(inner, picGrip{Zone: image.Rect(5, 5, 15, 45), KY: "c", SY: 0.02})
	recEnd(inner)
	g := r.seal()
	if len(g.grips) != 2 {
		t.Fatalf("grips kept: %+v", g.grips)
	}
	outer := image.NewNRGBA(image.Rect(0, 0, 960, 160))
	o := recBegin(outer)
	defer recEnd(outer)
	o.group(124, 30, 100, 50, false, g)
	if a := o.grips[0]; a.X != 134 || a.Y != 50 {
		t.Fatalf("a point laid in at 124, 30: %+v", a)
	}
	if z := o.grips[1].Zone; z != image.Rect(129, 35, 139, 75) {
		t.Fatalf("a zone laid in at 124, 30: %v", z)
	}
	if g := o.seal(); len(g.grips) != 2 {
		t.Fatalf("the frame's grips: %+v", g.grips)
	}
	o.layer(&opGroup{id: "x"})
	if len(o.grips) != 0 {
		t.Fatal("a layer replaces what the picture held, its grips too")
	}
	o.group(0, 0, 100, 50, false, g)
	o.group(0, 0, 960, 160, true, &opGroup{id: "y"})
	if len(o.grips) != 0 {
		t.Fatal("a frame laid in whole replaces what was there, its grips too")
	}
	plain := image.NewNRGBA(image.Rect(0, 0, 10, 10))
	grip(plain, picGrip{X: 1, Y: 1, KX: "a", SX: 1}) // (the Push's frames: nothing is kept, nothing panics)
	if got, ok := gripAt(g.grips, 12, 19, 8); !ok || got.KX != "a" {
		t.Fatalf("a press near the point: %+v %v", got, ok)
	}
	if got, ok := gripAt(g.grips, 8, 40, 2); !ok || got.KY != "c" {
		t.Fatalf("a press in the zone: %+v %v", got, ok)
	}
	if _, ok := gripAt(g.grips, 60, 40, 8); ok {
		t.Fatal("a press away from every grip took hold of one")
	}
}

// An envelope's corners are where it draws them, each with the keys that
// move it, and the way across a time moves its corner is the corner's own
// way: a value moved by what a pixel is worth puts the corner a pixel on.
func TestAnEnvelopesCornersAreWhereItDrawsThem(t *testing.T) {
	vals := map[string]ovValue{}
	keys := map[string]string{"attack": "a", "decay": "d", "sustain": "s", "release": "r"}
	set := func(k string, f float64) {
		vals[k] = ovValue{Frac: f, Known: true, Value: strconv.FormatFloat(f, 'f', 4, 64)}
	}
	for _, k := range keys {
		set(k, 0.5)
	}
	draw := func() []picGrip {
		img := image.NewNRGBA(image.Rect(0, 0, 300, 70))
		r := recBegin(img)
		e := envShapeWith(keys, vals, "", false)
		e.Labels = false
		drawEnvelope(img, img.Bounds(), e, cFg)
		recEnd(img)
		return r.grips
	}
	gs := draw()
	if len(gs) != 4 {
		t.Fatalf("an ADSR has three corners and a line that move: %+v", gs)
	}
	want := []struct{ kx, ky string }{{"a", ""}, {"d", "s"}, {"r", "s"}, {"", "s"}}
	for i, w := range want {
		if gs[i].KX != w.kx || gs[i].KY != w.ky {
			t.Errorf("corner %d moves %q across and %q up, want %q and %q", i+1, gs[i].KX, gs[i].KY, w.kx, w.ky)
		}
	}
	// the decay's corner: 10 pixels on is the decay 10 pixels' worth longer
	d0, s0 := gs[1].X, gs[1].Y
	set("d", 0.5+10*gs[1].SX)
	set("s", 0.5+10*gs[1].SY)
	gs2 := draw()
	if math.Abs(gs2[1].X-(d0+10)) > 0.01 || math.Abs(gs2[1].Y-(s0-10)) > 0.01 {
		t.Fatalf("the corner moved from %.2f,%.2f to %.2f,%.2f, want 10 across and 10 up", d0, s0, gs2[1].X, gs2[1].Y)
	}
	// the release is held where it begins, which is what moves with its time (its end stands at the picture's edge):
	// 10 pixels to the left is 10 pixels' worth longer; and the plateau's line is the sustain, 10 up is 10 pixels up
	set("d", 0.5)
	set("s", 0.5)
	gs = draw()
	if r, l := gs[2], gs[3]; r.SX >= 0 || !r.Lock || !l.Line || l.Zone.Min.X < int(gs[1].X) || l.Zone.Max.X > int(r.X)+1 || float64(l.Zone.Min.Y) > l.Y-8 || float64(l.Zone.Max.Y) < l.Y+8 {
		t.Fatalf("the release's corner %+v, the plateau's line %+v", r, l)
	}
	set("r", 0.5-10*gs[2].SX)
	set("s", 0.5+10*gs[3].SY)
	if g3 := draw(); math.Abs(g3[2].X-(gs[2].X-10)) > 0.01 || math.Abs(g3[3].Y-(gs[3].Y-10)) > 0.01 || math.Abs(g3[1].X-gs[1].X) > 0.01 {
		t.Fatalf("the release 10 to the left and the sustain 10 up: %+v, before %+v", g3, gs)
	}
	set("r", 0.5)
	set("s", 0.5)
	// a finger is wide: the line's middle is the line's, its ends the corners'
	for _, c := range []struct {
		x  float64
		kx string
	}{{gs[1].X + 3, "d"}, {gs[3].X, ""}, {gs[2].X - 3, "r"}} {
		if g, ok := gripAt(gs, c.x, gs[3].Y+5, 26); !ok || g.KX != c.kx {
			t.Errorf("a finger at %.0f on the plateau (%.0f to %.0f) takes %+v", c.x, gs[1].X, gs[2].X, g)
		}
	}
	// rates are speeds: across is the other way
	rk := map[string]string{"rate1": "r1", "level1": "l1", "rate2": "r2", "level2": "l2"}
	for _, k := range rk {
		set(k, 0.5)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 300, 70))
	r := recBegin(img)
	drawEnvelope(img, img.Bounds(), envShapeWith(rk, vals, "", false), cFg)
	recEnd(img)
	if len(r.grips) == 0 || r.grips[0].KX != "r1" || r.grips[0].SX >= 0 || r.grips[0].KY != "l1" {
		t.Fatalf("a rate's corner: %+v", r.grips)
	}
	// an envelope Pung cannot read yet offers nothing to take hold of
	delete(vals, "a")
	if gs := draw(); len(gs) != 0 {
		t.Fatalf("an unread envelope: %+v", gs)
	}
}

const gripScreen = `
push.compartment({ id: "panel", label: "Panel", front_panel: true,
  pages: [ { label: "Main", keys: ["cut", "res", "env", "vol"] } ],
  segments: [
    { id: "eg", label: "Env", rect: [10, 30, 300, 70], keys: ["osc_wave", "osc_tune", "osc_mix", "env"] },
    { id: "flt", label: "Filter", rect: [320, 30, 300, 70], keys: ["cut", "res"] },
    { id: "amp", label: "Amp", rect: [630, 30, 300, 70], keys: ["vol"] }
  ],
  screen: function (g, v) {
    g.envelope(10, 30, 300, 70, { attack: "osc_wave", decay: "osc_tune", sustain: "osc_mix", release: "env" });
    g.filter(320, 30, 300, 70, { cutoff: "cut", resonance: "res" });
    g.mix(630, 30, 300, 70, ["vol", 0.5]);
    g.knobs({});
  } });
`

// In a window, a picture's points are taken hold of and dragged: the
// envelope's decay corner across is the decay and up the sustain, in a
// section that is not the encoders' yet (it becomes theirs, as a press on it
// would); the filter's point across is the cutoff; a fader anywhere on its
// travel. A press that does not move writes nothing, Shift is fine, a double
// click puts the point back, and the point's control shows as touched while
// it is held. A kept frame keeps its grips.
func TestTheWindowDragsAPicturesPoints(t *testing.T) {
	u := segView(t, gripScreen)
	u.focused.Store(true)
	u.rec = true
	w := &winView{u: u, done: make(chan struct{}), subs: map[*winSub]bool{}, dragEnc: -1, hostOpen: map[string]int{}}
	u.sink = w.publish
	frame := func() {
		t.Helper()
		u.mu.Lock()
		u.dirty.Store(true)
		u.render(0)
		ops := u.lastOps
		u.mu.Unlock()
		if ops == nil {
			t.Fatal("the frame was not recorded")
		}
		w.publish(nil, ops) //nolint:errcheck
	}
	gripOf := func(key string) picGrip {
		t.Helper()
		frame()
		w.mu.Lock()
		defer w.mu.Unlock()
		for _, g := range w.grips {
			if g.KX == key || (g.KX == "" && g.KY == key) {
				return g
			}
		}
		t.Fatalf("no grip moves %s: %+v", key, w.grips)
		return picGrip{}
	}
	frame()
	w.mu.Lock()
	n := len(w.grips)
	w.mu.Unlock()
	frame() // (the screen is kept now: the script does not run)
	w.mu.Lock()
	if len(w.grips) != n || n != 6 {
		t.Fatalf("grips: %d, then %d from the kept screen; want the envelope's four, the filter's point and a fader", n, len(w.grips))
	}
	w.mu.Unlock()

	// the plateau's line: the sustain alone, however the hand goes; the release's corner: the way it goes first
	line := picGrip{}
	w.mu.Lock()
	for _, g := range w.grips {
		if g.Line {
			line = g
		}
	}
	w.mu.Unlock()
	drag := func(g picGrip, dx, dy float64) {
		w.input(winEvent{E: "down", X: g.X, Y: g.Y, Clicks: 1, Rad: 22})
		w.input(winEvent{E: "move", X: g.X + dx/2, Y: g.Y - dy/2})
		w.input(winEvent{E: "move", X: g.X + dx, Y: g.Y - dy})
		w.input(winEvent{E: "up", X: g.X + dx, Y: g.Y - dy})
	}
	stands := func(what string, a, d, s, r float64) {
		t.Helper()
		for k, want := range map[string]float64{"osc_wave": a, "osc_tune": d, "osc_mix": s, "env": r} {
			if got := w.valOf(t, k); math.Abs(got-want) > 0.0002 {
				t.Errorf("%s: %s is %.4f, want %.4f", what, k, got, want)
			}
		}
	}
	drag(line, 6, 12)
	stands("the line 12 up", 0.5, 0.5, 0.5+12*line.SY, 0.5)
	drag(line, -6, -12) // (from where it was: a held value is what a drag begins from)
	stands("and 12 down", 0.5, 0.5, 0.5, 0.5)
	rel := gripOf("env")
	drag(rel, -12, 5)
	stands("the release's corner to the left", 0.5, 0.5, 0.5, 0.5-12*rel.SX)
	rel = gripOf("env")
	drag(rel, 12, 5)
	stands("and back", 0.5, 0.5, 0.5, 0.5)
	drag(rel, 4, 12)
	stands("the release's corner up", 0.5, 0.5, 0.5+12*rel.SY, 0.5)
	drag(rel, 4, -12)

	// the decay's corner, 10 across and 10 up
	d := gripOf("osc_tune")
	w.input(winEvent{E: "down", X: d.X, Y: d.Y, Clicks: 1, Rad: 8})
	u.mu.Lock()
	seg, touched := u.segID, u.touched
	u.mu.Unlock()
	if seg != "eg" || touched != 1 {
		t.Fatalf("taking hold of a point in another section: segment %q, touched %d (want eg and its decay's encoder)", seg, touched)
	}
	w.input(winEvent{E: "move", X: d.X + 1, Y: d.Y})
	if got := w.valOf(t, "osc_tune"); got != 0.5 {
		t.Fatalf("a point moved before the pointer had gone two points: %v", got)
	}
	w.input(winEvent{E: "move", X: d.X + 10, Y: d.Y - 10})
	if got := w.valOf(t, "osc_tune"); math.Abs(got-(0.5+10*d.SX)) > 0.0002 {
		t.Fatalf("the decay after 10 across: %v, want %v", got, 0.5+10*d.SX)
	}
	if got := w.valOf(t, "osc_mix"); math.Abs(got-(0.5+10*d.SY)) > 0.0002 {
		t.Fatalf("the sustain after 10 up: %v, want %v", got, 0.5+10*d.SY)
	}
	// beside the point, while it is held: its controls' names and values, in the frame the window is sent
	u.mu.Lock()
	u.dirty.Store(true)
	u.render(0)
	raw := string(u.lastOps.raw)
	for _, k := range u.lastOps.kids {
		raw += string(k.raw)
	}
	u.mu.Unlock()
	if !strings.Contains(raw, `"OSC_TUNE"`) || !strings.Contains(raw, `"OSC_MIX"`) || !strings.Contains(raw, strconv.FormatFloat(0.5+10*d.SX, 'f', 2, 64)[:3]) {
		t.Fatalf("nothing beside the held point names its controls and values: %.400s", raw)
	}
	w.input(winEvent{E: "move", X: d.X + 11, Y: d.Y - 30}) // mostly up now: the sustain is the one shown
	u.mu.Lock()
	ptr, touched := u.ptrKey, u.touched
	u.mu.Unlock()
	if ptr != "osc_mix" || touched != 2 {
		t.Fatalf("a way mostly up shows the sustain: %q, touched %d", ptr, touched)
	}
	w.input(winEvent{E: "up", X: d.X + 11, Y: d.Y - 30})
	u.mu.Lock()
	ptr, touched = u.ptrKey, u.touched
	u.mu.Unlock()
	if ptr != "" || touched != -1 || w.grab != nil {
		t.Fatalf("let go: %q, touched %d, held %v", ptr, touched, w.grab != nil)
	}
	u.mu.Lock()
	u.dirty.Store(true)
	u.render(0)
	gone := !strings.Contains(string(u.lastOps.raw), `"OSC_MIX"`)
	u.mu.Unlock()
	if !gone {
		t.Fatal("let go: the plate beside the point stays")
	}

	// a press that does not move writes nothing; a double click puts the point's values back
	a := gripOf("osc_wave")
	w.input(winEvent{E: "down", X: a.X + 3, Y: a.Y + 3, Clicks: 1, Rad: 8})
	w.input(winEvent{E: "up", X: a.X + 3, Y: a.Y + 3})
	if got := w.valOf(t, "osc_wave"); got != 0.5 {
		t.Fatalf("a press that did not move wrote %v", got)
	}
	w.input(winEvent{E: "down", X: a.X, Y: a.Y, Clicks: 2, Rad: 8})
	w.input(winEvent{E: "up", X: a.X, Y: a.Y})
	if got := w.valOf(t, "osc_wave"); math.Abs(got-0.25) > 0.0002 {
		t.Fatalf("a double click on the attack's corner: %v, want its default", got)
	}

	// the filter's point, with Shift: a quarter of the way
	f := gripOf("cut")
	if f.KY != "res" {
		t.Fatalf("the filter's point moves the resonance up: %+v", f)
	}
	w.input(winEvent{E: "down", X: f.X, Y: f.Y, Clicks: 1, Rad: 22, Shift: true})
	w.input(winEvent{E: "move", X: f.X + 40, Y: f.Y, Shift: true})
	w.input(winEvent{E: "up", X: f.X + 40, Y: f.Y, Shift: true})
	if got := w.valOf(t, "cut"); math.Abs(got-(0.5+40*f.SX*gripFine)) > 0.0002 {
		t.Fatalf("Shift: the cutoff after 40 across is %v, want %v", got, 0.5+40*f.SX*gripFine)
	}
	if got := w.valOf(t, "res"); got != 0.5 {
		t.Fatalf("a way across moved the resonance: %v", got)
	}

	// a fader, taken anywhere on its travel
	v := gripOf("vol")
	if v.Zone.Empty() {
		t.Fatal("a fader holds its whole travel")
	}
	w.input(winEvent{E: "down", X: v.X, Y: float64(v.Zone.Max.Y - 6), Clicks: 1, Rad: 8})
	w.input(winEvent{E: "move", X: v.X, Y: float64(v.Zone.Max.Y - 16)})
	w.input(winEvent{E: "up", X: v.X, Y: float64(v.Zone.Max.Y - 16)})
	if got := w.valOf(t, "vol"); math.Abs(got-(0.5+10*v.SY)) > 0.0002 {
		t.Fatalf("the fader after 10 up: %v, want %v", got, 0.5+10*v.SY)
	}

	// the page is told where they are, for the pointer's shape
	frame()
	w.mu.Lock()
	hit := string(w.hit)
	w.mu.Unlock()
	if !strings.Contains(hit, `"grab":[[`) {
		t.Fatalf("the hit map names no grip: %s", hit)
	}
	// away from every point a press is what it was: a press on a section
	before := w.valOf(t, "osc_tune")
	w.input(winEvent{E: "down", X: 200, Y: 40, Clicks: 1, Rad: 8})
	w.input(winEvent{E: "move", X: 230, Y: 20})
	w.input(winEvent{E: "up", X: 230, Y: 20})
	u.mu.Lock()
	seg = u.segID
	u.mu.Unlock()
	if seg != "eg" || w.valOf(t, "osc_tune") != before {
		t.Fatalf("a press on a section away from its points: segment %q, the decay %v", seg, w.valOf(t, "osc_tune"))
	}
}

// Every point of every picture on every page of every module of the pack can
// be taken hold of in a window and moves what it says it moves: on the
// screens Pung ships (the probe records kept for the pictures), each grip a
// frame offers lies between the buttons' rows, names keys the module has,
// and a drag on it changes one of them, leaving the device's pages where
// they were and nothing held afterwards.
func TestWindowEveryPicturePoint(t *testing.T) {
	probes := cardShotProbes(t)
	initFaces()
	screenMu.Lock()
	screenResults = probes
	screenMu.Unlock()
	mods, pages, points := 0, 0, 0
	only := gripOnly()
	for id, v := range probes {
		if v.Probe == nil || (only != nil && !only[id]) {
			continue
		}
		ovDir := "../overrides"
		if _, err := os.Stat(filepath.Join("..", "native", id, "push_ui.js")); err == nil {
			ovDir = "../native"
		}
		ovDir, _ = filepath.Abs(ovDir)
		vals := map[string]string{}
		for k, x := range v.Probe.Initial {
			vals[k] = x
		}
		g := openGallery(t, ovDir, id, v.Probe, vals)
		if g == nil {
			continue
		}
		u, cm := g.u, g.cm
		u.focused.Store(true)
		u.rec, u.look = true, lookStrip
		w := &winView{u: u, done: make(chan struct{}), subs: map[*winSub]bool{}, dragEnc: -1, hostOpen: map[string]int{}}
		had := false
		// each page as the probe left it, then in two more states: a sound of the module's where the pack has one,
		// and values drawn at random (what the probe never shows: a mode switched on, a section that appears; and
		// the emulators, whose probe holds none of the player's firmware's values)
		for pass := 0; pass < len(cm.Banks)*gripSets; pass++ {
			b := pass % len(cm.Banks)
			if b == 0 && pass > 0 {
				gripValues(vals, cm, v.Probe.Initial, id, pass/len(cm.Banks))
			}
			fresh := func() []picGrip {
				u.mu.Lock()
				u.leaveSegments()
				u.mu.Unlock()
				u.setBank(b)
				g.put()
				u.mu.Lock()
				u.rowsUntil = time.Time{}
				u.dirty.Store(true)
				u.render(0)
				ops := u.lastOps
				u.mu.Unlock()
				if ops == nil {
					t.Fatalf("%s: the frame was not recorded", id)
				}
				w.publish(nil, ops) //nolint:errcheck
				w.mu.Lock()
				defer w.mu.Unlock()
				return append([]picGrip(nil), w.grips...)
			}
			// a maker's g.grip where a window still shows the Push's look (a computer until its own check): between the
			// top bar and the encoders' row, clear of the sound's tag in the corner
			u.look = lookPush
			for _, gp := range fresh() {
				if z := gp.Zone; gp.Tap && (z.Min.X < 0 || z.Max.X > scrW || z.Min.Y < 20 || z.Max.Y > panelKnobsY || z.Overlaps(image.Rect(850, 0, scrW, 42))) {
					t.Errorf("%s, page %q: g.grip at %v (%s, %s) reaches where it must not (the top bar, the tag's corner, the encoders' row)", id, cm.Banks[b].Name, z, gp.KX, gp.KY)
				}
			}
			u.look = lookStrip
			gs := fresh()
			pages++
			for i := range gs {
				if gs[i].Open || gs[i].Cell != "" { // a card's word, a button: pressed, never dragged (TestACardsWordOpensItsList)
					continue
				}
				if q := gs[i]; q.Pick != nil && math.Abs(q.SX) < 1e-6 && math.Abs(q.SY) < 1e-6 { // a place that is only tapped (travel out of reach)
					continue
				}
				gs := fresh()
				if i >= len(gs) {
					t.Errorf("%s, page %q: the frame offered %d points, then fewer", id, cm.Banks[b].Name, i+1)
					break
				}
				gp := gs[i]
				had = true
				points++
				if z := gp.Zone; gp.Tap && (z.Min.X < 0 || z.Max.X > scrW || z.Min.Y < 0 || float64(z.Max.Y) > stripFootY) {
					t.Errorf("%s, page %q: a stretch at %v (%s, %s) reaches out of the strip or into its foot", id, cm.Banks[b].Name, z, gp.KX, gp.KY)
				}
				if gp.X < 0 || gp.X >= scrW || gp.Y < 0 || gp.Y >= stripFootY {
					t.Errorf("%s, page %q: a point at %.0f, %.0f (%s, %s) is outside where a press reaches it", id, cm.Banks[b].Name, gp.X, gp.Y, gp.KX, gp.KY)
					continue
				}
				u.mu.Lock()
				p, _, _ := u.currentBank()
				before := map[string]string{gp.KX: u.vals[u.valKey(p, gp.KX)], gp.KY: u.vals[u.valKey(p, gp.KY)]}
				all := make(map[string]string, len(u.vals))
				for k, x := range u.vals {
					all[k] = x
				}
				own := map[string]bool{u.valKey(p, gp.KX): true, u.valKey(p, gp.KY): true, u.valKey(p, gp.Of): true} // (one of a list: taking hold of it says which, by its own word)
				u.mu.Unlock()
				moved := false
				for _, way := range []float64{1, -1} {
					dx, dy := 0.0, 0.0
					if gp.KX != "" {
						dx = way * 60 * math.Copysign(1, gp.SX)
					}
					if gp.KY != "" {
						dy = -way * 60 * math.Copysign(1, gp.SY)
					}
					w.input(winEvent{E: "down", X: gp.X, Y: gp.Y, Clicks: 1, Rad: 4})
					w.input(winEvent{E: "move", X: gp.X + dx, Y: gp.Y + dy})
					w.input(winEvent{E: "up", X: gp.X + dx, Y: gp.Y + dy})
					u.mu.Lock()
					p, _, _ := u.currentBank()
					for k, was := range before {
						if k != "" && u.vals[u.valKey(p, k)] != was {
							moved = true
						}
					}
					for k, x := range u.vals {
						if !own[k] && all[k] != x {
							t.Errorf("%s, page %q: a drag on the point (%s, %s) moved %s too: %q -> %q", id, cm.Banks[b].Name, gp.KX, gp.KY, k, all[k], x)
							u.vals[k] = all[k]
						}
					}
					view, ptr, touched := u.view, u.ptrKey, u.touched
					for k, was := range before {
						if k != "" {
							u.vals[u.valKey(p, k)] = was
						}
					}
					u.toast = ""
					u.mu.Unlock()
					if view != "chain" || ptr != "" || touched != -1 || w.grab != nil {
						t.Fatalf("%s, page %q: after a drag on a point (%s, %s): view %q, shown %q, touched %d, held %v", id, cm.Banks[b].Name, gp.KX, gp.KY, view, ptr, touched, w.grab != nil)
					}
					if moved {
						break
					}
				}
				if !moved {
					t.Errorf("%s, page %q: a drag on the point at %.0f, %.0f (%s across, %s up) moved nothing", id, cm.Banks[b].Name, gp.X, gp.Y, gp.KX, gp.KY)
				}
			}
		}
		if had {
			mods++
		}
	}
	t.Logf("%d modules with points, %d pages in %d states each, %d points dragged", mods, pages/gripSets, gripSets, points)
	if only == nil && (mods < 40 || points < 500) {
		t.Fatalf("only %d modules and %d points were tried", mods, points)
	}
}

// A point under the pointer comes before what is drawn over it: the sound's
// tag over the panel's corner steps aside while the pointer is on a point it
// covers (Dexed's third operator's envelope lies under it), and a press there
// takes hold of the point; anywhere else on the tag a press is the tag's.
func TestTheTagStepsAsideForAPoint(t *testing.T) {
	w, u := winRig(t)
	u.h.sounds = &soundLib{store: &soundStore{root: t.TempDir()}}
	d := &device{c: &sclass{Class: &livedevice.Class{Name: "Seg"}, module: "seg"}}
	d.snd.current = &soundRef{Source: "factory", Bank: "A", Index: 4, Name: "Glass Ladder"}
	u.mu.Lock()
	u.win, u.open = d, true
	u.editedAt = time.Now()
	u.mu.Unlock()
	w.input(winEvent{E: "move", X: 400, Y: 60, Rad: 6})
	u.mu.Lock()
	img := newFrame()
	u.drawSoundTag(img)
	tag := u.tagR
	u.mu.Unlock()
	// a point of the panel's under the tag's name
	c := tag[1].Min.Add(image.Pt(tag[1].Dx()/2, tag[1].Dy()/2))
	g := picGrip{X: float64(c.X), Y: float64(c.Y), KX: "cut", SX: 0.01}
	u.mu.Lock()
	u.winGrips = []picGrip{g}
	u.mu.Unlock()
	w.mu.Lock()
	w.grips = []picGrip{g}
	w.mu.Unlock()
	shown := func() bool { u.mu.Lock(); defer u.mu.Unlock(); return u.tagShown() }
	if !shown() {
		t.Fatal("the pointer in the window, away from the point: the tag is there")
	}
	w.input(winEvent{E: "move", X: g.X + 2, Y: g.Y, Rad: 6})
	if shown() {
		t.Fatal("the pointer on a point the tag covers: the tag stays over it")
	}
	// (the rig's device is not a running one: the press is looked at, not a value written into it)
	w.input(winEvent{E: "down", X: g.X + 2, Y: g.Y, Clicks: 1, Rad: 6})
	u.mu.Lock()
	view, ptr := u.view, u.ptrKey
	u.mu.Unlock()
	if view != "chain" || w.grab == nil || ptr != "cut" {
		t.Fatalf("a press on the point under the tag: view %q, held %v, shown %q", view, w.grab != nil, ptr)
	}
	w.input(winEvent{E: "up", X: g.X + 2, Y: g.Y})
	// off the point, the tag is back, and its name opens the sounds as before
	n := tag[1].Min.Add(image.Pt(3, tag[1].Dy()/2))
	if math.Hypot(float64(n.X)-g.X, float64(n.Y)-g.Y) < 12 {
		t.Fatalf("the test's point is too near the tag's edge: %v %v", n, g)
	}
	w.input(winEvent{E: "move", X: float64(n.X), Y: float64(n.Y), Rad: 6})
	if !shown() {
		t.Fatal("the pointer left the point: the tag is not back")
	}
}

const gripCallScreen = `
push.compartment({ id: "panel", label: "Panel", front_panel: true,
  pages: [ { label: "Main", keys: ["cut", "res", "env", "vol"] } ],
  segments: [
    { id: "a", label: "A", rect: [10, 30, 450, 70], keys: ["cut", "res"] },
    { id: "b", label: "B", rect: [470, 30, 460, 70], keys: ["env", "vol"] }
  ],
  screen: function (g, v) {
    g.fill(20, 40, 40, 50, "line"); // a fader the maker draws
    g.grip(20, 40, 40, 50, { up: "cut" });
    g.grip(100, 40, 200, 20, { across: "res", travel: 100 });
    g.grip(500, 40, 30, 30, { up: "env" }); // a switch
    g.grip(600, 40, 30, 30, { up: "nokey" }); // a key the screen was not given: nothing
    g.grip(700, 40, 40, 50, { up: "vol", travel: -50 }); // a drawbar: pulled down for more
    g.knobs({});
  } });
`

// A maker's own drawing holds its controls through g.grip: dragged where it
// stands (up, across, a travel of its own), a switch turned over by a tap, a
// control that is not a switch only selected by one, and a key the screen
// was not given offers nothing.
func TestAMakersGripIsDraggedWhereItStands(t *testing.T) {
	u := segView(t, gripCallScreen)
	u.focused.Store(true)
	u.rec = true
	u.mu.Lock()
	cm := u.meta["live|seg"]
	cm.Params["env"].Type, cm.Params["env"].Options = "enum", []string{"Off", "On"}
	p, _, _ := u.currentBank()
	u.vals[u.valKey(p, "env")] = "Off"
	u.mu.Unlock()
	w := &winView{u: u, done: make(chan struct{}), subs: map[*winSub]bool{}, dragEnc: -1, hostOpen: map[string]int{}}
	u.sink = w.publish
	frame := func() []picGrip {
		u.mu.Lock()
		u.dirty.Store(true)
		u.render(0)
		ops := u.lastOps
		u.mu.Unlock()
		w.publish(nil, ops) //nolint:errcheck
		w.mu.Lock()
		defer w.mu.Unlock()
		return w.grips
	}
	if gs := frame(); len(gs) != 4 {
		t.Fatalf("the maker's grips: %+v", gs)
	}
	str := func(k string) string { u.mu.Lock(); defer u.mu.Unlock(); return u.vals[u.valKey(p, k)] }
	drag := func(x, y, dx, dy float64) {
		frame()
		w.input(winEvent{E: "down", X: x, Y: y, Clicks: 1, Rad: 8})
		if dx != 0 || dy != 0 {
			w.input(winEvent{E: "move", X: x + dx, Y: y + dy})
		}
		w.input(winEvent{E: "up", X: x + dx, Y: y + dy})
	}
	drag(40, 80, 0, -10)
	if got := w.valOf(t, "cut"); math.Abs(got-(0.5+10.0/50)) > 0.0002 {
		t.Fatalf("the maker's fader 10 up of 50: %v", got)
	}
	drag(150, 50, 20, 0)
	if got := w.valOf(t, "res"); math.Abs(got-(0.5+20.0/100)) > 0.0002 {
		t.Fatalf("across, 20 of a travel of 100: %v", got)
	}
	drag(515, 55, 0, 0)
	if got := str("env"); got != "On" {
		t.Fatalf("a tap on the switch: %q", got)
	}
	drag(515, 55, 0, 0)
	if got := str("env"); got != "Off" {
		t.Fatalf("a tap on the switch again: %q", got)
	}
	drag(720, 50, 0, 10)
	if got := w.valOf(t, "vol"); math.Abs(got-(0.5+10.0/50)) > 0.0002 {
		t.Fatalf("a travel below 0: 10 down of 50 is more, got %v", got)
	}
	before := str("cut")
	drag(40, 80, 0, 0)
	if got := str("cut"); got != before {
		t.Fatalf("a tap on a fader moved it: %q -> %q", before, got)
	}
}

const bothWaysScreen = `
push.compartment({ id: "panel", label: "Panel", front_panel: true,
  pages: [ { label: "Main", keys: ["cut", "res", "env", "vol"] } ],
  segments: [ { id: "a", label: "A", rect: [10, 30, 920, 70], keys: ["cut", "res", "env", "vol"] } ],
  screen: function (g, v) {
    g.grip(20, 40, 300, 50, { up: "cut", across: "cut", travel: 100 }); // one control, followed across OR up
    g.knobs({});
  } });
`

// One control followed both ways (a place in a wavetable: across or up): a drag across moves it, a drag up
// moves it, and a slanted one moves it by both. Until 2026-12-28 each way wrote the control by itself from where it
// was taken hold of, the way up last, so a drag across was undone in the same step: the picture stood where the knob
// said. The owner found it on the iPad; every test until then dragged up or slanted.
func TestOneControlFollowedBothWays(t *testing.T) {
	u := segView(t, bothWaysScreen)
	u.focused.Store(true)
	u.rec = true
	w := &winView{u: u, done: make(chan struct{}), subs: map[*winSub]bool{}, dragEnc: -1, hostOpen: map[string]int{}}
	u.sink = w.publish
	frame := func() {
		u.mu.Lock()
		u.dirty.Store(true)
		u.render(0)
		ops := u.lastOps
		u.mu.Unlock()
		w.publish(nil, ops) //nolint:errcheck
	}
	drag := func(dx, dy float64) float64 {
		frame()
		was := w.valOf(t, "cut")
		w.input(winEvent{E: "down", X: 100, Y: 60, Clicks: 1, Rad: 8})
		w.input(winEvent{E: "move", X: 100 + dx/2, Y: 60 + dy/2})
		w.input(winEvent{E: "move", X: 100 + dx, Y: 60 + dy})
		w.input(winEvent{E: "up", X: 100 + dx, Y: 60 + dy})
		return w.valOf(t, "cut") - was
	}
	if got := drag(20, 0); math.Abs(got-0.2) > 0.0002 {
		t.Errorf("20 across of a travel of 100: moved by %v", got)
	}
	if got := drag(0, -10); math.Abs(got-0.1) > 0.0002 {
		t.Errorf("10 up of a travel of 100: moved by %v", got)
	}
	if got := drag(-10, 5); math.Abs(got+0.15) > 0.0002 {
		t.Errorf("10 back and 5 down: moved by %v", got)
	}
}

// two controls on one place, one at a time where the maker says so (g.grip's lock): a slanted drag moves the one it began with, the
// other stands where it stood.
func TestALockedGripMovesOneControl(t *testing.T) {
	for _, lock := range []bool{true, false} {
		u := segView(t, strings.Replace(bothWaysScreen, `up: "cut", across: "cut", travel: 100`, fmt.Sprintf(`up: "cut", across: "res", travel: 100, lock: %v`, lock), 1))
		u.focused.Store(true)
		u.rec = true
		w := &winView{u: u, done: make(chan struct{}), subs: map[*winSub]bool{}, dragEnc: -1, hostOpen: map[string]int{}}
		u.sink = w.publish
		drag := func(dx, dy float64) (float64, float64) {
			u.mu.Lock()
			u.dirty.Store(true)
			u.render(0)
			ops := u.lastOps
			u.mu.Unlock()
			w.publish(nil, ops) //nolint:errcheck
			cut, res := w.valOf(t, "cut"), w.valOf(t, "res")
			w.input(winEvent{E: "down", X: 100, Y: 60, Clicks: 1, Rad: 8})
			w.input(winEvent{E: "move", X: 100 + dx/2, Y: 60 + dy/2})
			w.input(winEvent{E: "move", X: 100 + dx, Y: 60 + dy})
			w.input(winEvent{E: "up", X: 100 + dx, Y: 60 + dy})
			return w.valOf(t, "cut") - cut, w.valOf(t, "res") - res
		}
		up, over := drag(6, -20)
		if up < 0.15 || (over != 0) == lock {
			t.Errorf("lock %v, mostly up: the way up moved by %v, the way across by %v", lock, up, over)
		}
		up, over = drag(20, 6)
		if over < 0.15 || (up != 0) == lock {
			t.Errorf("lock %v, mostly across: the way up moved by %v, the way across by %v", lock, up, over)
		}
	}
}

// PUNG_REACH=1: how much of each front panel a pointer reaches on the plate
// itself (a picture's point or a maker's g.grip), against the controls its
// sections hold. Not a gate: the list of what is owed, measured.
func TestFaceplateReach(t *testing.T) {
	if os.Getenv("PUNG_REACH") == "" {
		t.Skip("PUNG_REACH=1 to measure")
	}
	probes := cardShotProbes(t)
	initFaces()
	screenMu.Lock()
	screenResults = probes
	screenMu.Unlock()
	type row struct {
		id         string
		held, all  int
		notHeldYet []string
	}
	var rows []row
	only := gripOnly()
	for id, v := range probes {
		if v.Probe == nil || (only != nil && !only[id]) {
			continue
		}
		ovDir := "../overrides"
		if _, err := os.Stat(filepath.Join("..", "native", id, "push_ui.js")); err == nil {
			ovDir = "../native"
		}
		ovDir, _ = filepath.Abs(ovDir)
		vals := map[string]string{}
		for k, x := range v.Probe.Initial {
			vals[k] = x
		}
		g := openGallery(t, ovDir, id, v.Probe, vals)
		if g == nil {
			continue
		}
		u, cm := g.u, g.cm
		u.focused.Store(true)
		u.rec = true
		w := &winView{u: u, done: make(chan struct{}), subs: map[*winSub]bool{}, dragEnc: -1, hostOpen: map[string]int{}}
		seen := map[string]bool{}
		for b := range cm.Banks {
			u.setBank(b)
			g.put()
			u.mu.Lock()
			p, _, bk := u.currentBank()
			c := u.takeoverComp(p, bk)
			if c == nil || len(c.segments) == 0 || seen[c.id] {
				u.mu.Unlock()
				continue
			}
			seen[c.id] = true
			u.dirty.Store(true)
			u.render(0)
			ops := u.lastOps
			u.mu.Unlock()
			w.publish(nil, ops) //nolint:errcheck
			held := map[string]bool{}
			for _, gp := range w.grips {
				held[gp.KX], held[gp.KY] = true, true
			}
			r := row{id: id + "/" + c.id}
			for _, s := range c.segments {
				for _, k := range s.keys {
					if k == "" || !gripWritable(cm, k) {
						continue
					}
					r.all++
					if held[k] {
						r.held++
					} else {
						r.notHeldYet = append(r.notHeldYet, k)
					}
				}
			}
			rows = append(rows, r)
		}
	}
	held, all := 0, 0
	slices.SortFunc(rows, func(a, b row) int { return strings.Compare(a.id, b.id) })
	for _, r := range rows {
		held += r.held
		all += r.all
		t.Logf("%-28s %3d of %3d on the plate", r.id, r.held, r.all)
		if only != nil {
			t.Logf("    not on the plate: %s", strings.Join(r.notHeldYet, " "))
		}
	}
	t.Logf("%d front panels: %d of %d section controls reached on the plate", len(rows), held, all)
}

// gripOnly: PUNG_GRIP_ONLY=a,b: the module ids the every-point and reach tests look at (nil: all)
func gripOnly() map[string]bool {
	v := os.Getenv("PUNG_GRIP_ONLY")
	if v == "" {
		return nil
	}
	m := map[string]bool{}
	for _, id := range strings.Split(v, ",") {
		m[strings.TrimSpace(id)] = true
	}
	return m
}

// A choice dragged through (a hundred presets) is walked, not jumped: no
// faster than an option every gripPickPx points whatever the maker's travel,
// written no more often than an encoder steps one (a sound to load is loaded
// in turn), and the option the pointer lets go on is the one that stays.
func TestAChoiceIsWalkedNotJumped(t *testing.T) {
	u := segView(t, gripCallScreen)
	u.focused.Store(true)
	u.rec = true
	u.mu.Lock()
	cm := u.meta["live|seg"]
	cm.Params["res"].Type, cm.Params["res"].Min, cm.Params["res"].Max = "int", 0, 99
	p, _, _ := u.currentBank()
	u.vals[u.valKey(p, "res")] = "0"
	u.mu.Unlock()
	w := &winView{u: u, done: make(chan struct{}), subs: map[*winSub]bool{}, dragEnc: -1, hostOpen: map[string]int{}}
	u.sink = w.publish
	u.mu.Lock()
	u.dirty.Store(true)
	u.render(0)
	ops := u.lastOps
	u.mu.Unlock()
	w.publish(nil, ops) //nolint:errcheck
	str := func() string { u.mu.Lock(); defer u.mu.Unlock(); return u.vals[u.valKey(p, "res")] }
	w.input(winEvent{E: "down", X: 150, Y: 50, Clicks: 1, Rad: 8})
	w.input(winEvent{E: "move", X: 158, Y: 50}) // 8 points: 2 options at 4 a point (the travel of 100 asked for 8)
	if got := str(); got != "2" {
		t.Fatalf("the first step is written at once, at an option every %v points: %q", gripPickPx, got)
	}
	w.input(winEvent{E: "move", X: 190, Y: 50}) // at once after: it waits its turn
	if got := str(); got != "2" {
		t.Fatalf("a second option within %v was written at once: %q", gripPickGap, got)
	}
	time.Sleep(gripPickGap + 60*time.Millisecond)
	if got := str(); got != "10" {
		t.Fatalf("the option asked for was not written when its time came: %q", got)
	}
	w.input(winEvent{E: "move", X: 230, Y: 50})
	w.input(winEvent{E: "up", X: 230, Y: 50})
	if got := str(); got != "20" {
		t.Fatalf("the option the pointer let go on: %q, want 20", got)
	}
}

// gripSets: the states each page is dragged in (TestWindowEveryPicturePoint)
const gripSets = 3

// gripValues: the values of state n: the module's own sound (scripts/screens/values/<id>.json) for 1 where there
// is one, else values drawn at random from n and the module's id (the same every run)
func gripValues(vals map[string]string, cm *compMeta, initial map[string]string, id string, n int) {
	clear(vals)
	for k, x := range initial {
		vals[k] = x
	}
	if n == 1 {
		if b, err := os.ReadFile(filepath.Join("..", "scripts", "screens", "values", id+".json")); err == nil {
			var own map[string]string
			if json.Unmarshal(b, &own) == nil && len(own) > 0 {
				for k, x := range own {
					vals[k] = x
				}
				return
			}
		}
	}
	h := fnv.New64a()
	h.Write([]byte(id)) //nolint:errcheck
	r := rand.New(rand.NewSource(int64(h.Sum64()) + int64(n)))
	keys := make([]string, 0, len(cm.Params))
	for k := range cm.Params {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		m := cm.Params[k]
		if m == nil || m.ReadOnly || m.Type == "string" || m.Type == "file" || m.Type == "canvas" || m.File != nil {
			continue
		}
		if m.Type == "enum" && len(m.Options) == 0 || m.Type != "enum" && m.Max <= m.Min {
			continue
		}
		vals[k] = m.fromNorm(r.Float64())
	}
}

// An LFO's point is the end of its first cycle: across, its rate (a shorter
// cycle a faster one), up its wave; a value moved by what a few pixels are
// worth puts the point that far on.
func TestAnLFOsCycleEndIsItsPoint(t *testing.T) {
	draw := func(rate float64) []picGrip {
		img := image.NewNRGBA(image.Rect(0, 0, 240, 70))
		r := recBegin(img)
		drawLFO(img, img.Bounds(), lfoShape{Known: true, Wave: "sine", WaveName: "Sine", Rate: rate, RateKey: "rate", ShapeKey: "wave"}, cFg)
		recEnd(img)
		return r.grips
	}
	g := draw(0.25)
	if len(g) != 1 || g[0].KX != "rate" || g[0].SX >= 0 || g[0].KY != "wave" {
		t.Fatalf("the LFO's point: %+v", g)
	}
	x0, n := 6.0, lfoCycles(0.25)
	if math.Abs(g[0].X-(x0+(240-12)/n)) > 0.01 {
		t.Fatalf("the point is not at the end of the first cycle: %v", g[0].X)
	}
	g2 := draw(0.25 + 3*g[0].SX) // three pixels' worth: the cycle's end three pixels on
	if d := g2[0].X - g[0].X; math.Abs(d-3) > 0.3 {
		t.Fatalf("three pixels' worth of rate moved the point %v", d)
	}
}

// g.grip's pick: of a choice's pictures standing side by side, a tap takes the one it is on (Sextant's 32 algorithms), and
// a value beyond the control's range is held to it.
func TestATapPicksTheOneItIsOn(t *testing.T) {
	u := segView(t, `
push.compartment({ id: "panel", label: "Panel", front_panel: true,
  pages: [ { label: "Main", keys: ["cut", "res", "env", "vol"] } ],
  segments: [ { id: "a", label: "A", rect: [10, 30, 450, 70], keys: ["cut", "res"] } ],
  screen: function (g, v) {
    g.grip(100, 40, 60, 40, { across: "res", travel: 400, pick: 7 });
    g.grip(200, 40, 60, 40, { across: "res", travel: 400, pick: 400 });
    g.grip(300, 40, 60, 40, { up: "env", pick: 2 });
    g.knobs({});
  } });
`)
	u.focused.Store(true)
	u.rec = true
	u.mu.Lock()
	cm := u.meta["live|seg"]
	cm.Params["res"].Type, cm.Params["res"].Min, cm.Params["res"].Max = "int", 1, 32
	p, _, _ := u.currentBank()
	u.vals[u.valKey(p, "res")] = "20"
	u.mu.Unlock()
	w := &winView{u: u, done: make(chan struct{}), subs: map[*winSub]bool{}, dragEnc: -1, hostOpen: map[string]int{}}
	u.sink = w.publish
	draw := func() {
		u.mu.Lock()
		u.dirty.Store(true)
		u.render(0)
		ops := u.lastOps
		u.mu.Unlock()
		w.publish(nil, ops) //nolint:errcheck
	}
	str := func() string { u.mu.Lock(); defer u.mu.Unlock(); return u.vals[u.valKey(p, "res")] }
	for _, c := range []struct {
		x    float64
		want string
	}{{130, "7"}, {230, "32"}, {130, "7"}} {
		draw()
		w.input(winEvent{E: "down", X: c.x, Y: 60, Clicks: 1, Rad: 8})
		w.input(winEvent{E: "up", X: c.x, Y: 60})
		if got := str(); got != c.want {
			t.Fatalf("a tap at %v: %q, want %s", c.x, got, c.want)
		}
	}
	// a list of names, which states no range: a synth's four waves (their chips turned nothing until 2026-12-24)
	u.mu.Lock()
	u.meta["live|seg"].Params["env"].Type, u.meta["live|seg"].Params["env"].Options = "enum", []string{"Saw", "Pulse", "Triangle", "Sine"}
	u.meta["live|seg"].Params["env"].Min, u.meta["live|seg"].Params["env"].Max = 0, 0
	u.vals[u.valKey(p, "env")] = "1"
	u.mu.Unlock()
	draw()
	w.input(winEvent{E: "down", X: 330, Y: 60, Clicks: 1, Rad: 8})
	w.input(winEvent{E: "up", X: 330, Y: 60})
	u.mu.Lock()
	got := u.vals[u.valKey(p, "env")]
	u.mu.Unlock()
	if got != "2" && got != "Triangle" {
		t.Fatalf("a tap on a list's third option: %q", got)
	}
}

const paintScreen = `
push.compartment({ id: "panel", label: "Panel", front_panel: true,
  pages: [ { label: "Main", keys: ["cut", "res", "env", "vol"] } ],
  segments: [ { id: "a", label: "A", rect: [10, 30, 900, 70], keys: ["cut", "res", "env", "vol"] } ],
  screen: function (g, v) {
    for (var i = 0; i < 8; i++) g.grip(100 + i * 50, 30, 50, 60, { up: "cut", of: "res", item: i / 8, at: 0.5, paint: true, lo: 0, hi: 1, tap: "env", tapAt: i === 2 ? 1 : 0 });
    g.knobs({});
  } });
`

// One stroke paints a row of a list's things: each it comes over is set to where the pointer stands in it, those it leapt
// over on the straight way between; a tap turns the switch of the one it hits, by where that one's switch stands.
func TestAStrokePaintsItsNeighbours(t *testing.T) {
	u := segView(t, paintScreen)
	u.focused.Store(true)
	u.rec = true
	u.mu.Lock()
	cm := u.meta["live|seg"]
	cm.Params["env"].Type, cm.Params["env"].Options = "enum", []string{"Off", "On"}
	p, _, _ := u.currentBank()
	u.vals[u.valKey(p, "env")] = "Off"
	u.mu.Unlock()
	w := &winView{u: u, done: make(chan struct{}), subs: map[*winSub]bool{}, dragEnc: -1, hostOpen: map[string]int{}}
	u.sink = w.publish
	frame := func() {
		u.mu.Lock()
		u.dirty.Store(true)
		u.render(0)
		ops := u.lastOps
		u.mu.Unlock()
		w.publish(nil, ops) //nolint:errcheck
	}
	frame()
	type wrote struct{ item, v float64 }
	var got []wrote
	see := func() {
		x := wrote{w.valOf(t, "res"), w.valOf(t, "cut")}
		if len(got) == 0 || got[len(got)-1] != x {
			got = append(got, x)
		}
	}
	w.input(winEvent{E: "down", X: 125, Y: 60, Clicks: 1, Rad: 8})
	for _, q := range [][2]float64{{130, 45}, {180, 75}, {330, 45}} { // the first, the second, then a leap to the fifth
		w.input(winEvent{E: "move", X: q[0], Y: q[1]})
		see()
	}
	w.input(winEvent{E: "up", X: 330, Y: 45})
	want := []wrote{{0, 0.75}, {1.0 / 8, 0.25}, {4.0 / 8, 0.75}}
	if len(got) != len(want) {
		t.Fatalf("a stroke over a row: %v, want %v", got, want)
	}
	for i := range want {
		if math.Abs(got[i].item-want[i].item) > 0.01 || math.Abs(got[i].v-want[i].v) > 0.02 {
			t.Fatalf("a stroke over a row: %v, want %v", got, want)
		}
	}
	frame()
	str := func(k string) string { u.mu.Lock(); defer u.mu.Unlock(); return u.vals[u.valKey(p, k)] }
	w.input(winEvent{E: "down", X: 225, Y: 60, Clicks: 1, Rad: 8}) // the third, whose switch is on
	w.input(winEvent{E: "up", X: 225, Y: 60})
	if str("env") != "Off" || math.Abs(w.valOf(t, "res")-2.0/8) > 0.01 {
		t.Fatalf("a tap on the third, whose switch is on, turns it off: %q, item %v", str("env"), w.valOf(t, "res"))
	}
}
