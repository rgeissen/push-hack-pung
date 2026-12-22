package main

import (
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stripEach: every module of the pack with a probe record, as a window in the strip look, its frame drawn
func stripEach(t *testing.T, do func(id string, w *winView, u *surface, cm *compMeta)) {
	t.Helper()
	probes := cardShotProbes(t)
	initFaces()
	screenMu.Lock()
	screenResults = probes
	screenMu.Unlock()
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
		g.u.focused.Store(true)
		g.u.rec, g.u.look = true, lookStrip
		w := &winView{u: g.u, done: make(chan struct{}), subs: map[*winSub]bool{}, dragEnc: -1, hostOpen: map[string]int{}}
		do(id, w, g.u, g.cm)
	}
}

// pressHit: a press in the middle of the strip's place of a kind (and number)
func pressHit(t *testing.T, w *winView, kind string, i int) bool {
	t.Helper()
	w.u.mu.Lock()
	var at *stripHit
	for j := range w.u.strip.hits {
		if h := w.u.strip.hits[j]; h.kind == kind && h.i == i && h.y > stripFootY-3 {
			at = &h
		}
	}
	w.u.mu.Unlock()
	if at == nil {
		return false
	}
	tap(w, at.x+at.w/2, at.y+at.h/2)
	rowFrame(t, w)
	return true
}

// Every compartment of every instrument is one press of the foot's arrow after another, and in each every page and
// every segment is a tab one gets to by the foot alone; the row then plays what the tab says; the places a press does
// something never lie on one another; and what Pung writes stays in its element.
func TestTheStripReachesEverything(t *testing.T) {
	mods, comps, tabs, cells := 0, 0, 0, 0
	stripEach(t, func(id string, w *winView, u *surface, cm *compMeta) {
		mods++
		rowFrame(t, w)
		seen := map[int]bool{}
		n := len(u.strip.comps)
		for c := 0; c < n; c++ {
			if c > 0 && !pressHit(t, w, "comp", 1) {
				t.Fatalf("%s: no way to the next compartment", id)
			}
			if u.strip.comp != c {
				t.Fatalf("%s: the arrow led to compartment %d, want %d", id, u.strip.comp, c)
			}
			comps++
			for i := 0; i < len(u.strip.tabs); i++ {
				if !pressHit(t, w, "tab", i) {
					t.Fatalf("%s, %s: tab %d (%s) is not at the foot when one before it is chosen", id, u.strip.comps[c].label, i, u.strip.tabs[i].label)
				}
				tb := u.strip.tabs[u.strip.tab]
				if u.strip.tab != i {
					t.Fatalf("%s, %s: tab %d (%s) pressed, %d is shown", id, u.strip.comps[c].label, i, u.strip.tabs[i].label, u.strip.tab)
				}
				tabs++
				where := id + ", " + u.strip.comps[c].label + ", " + tb.label
				u.mu.Lock()
				_, _, b := u.currentBank()
				keys := u.encKeys(b)
				if tb.seg == "" {
					seen[u.bank] = true
				}
				if tb.seg != u.segID || len(keys) != len(tb.keys) {
					t.Errorf("%s: the row plays segment %q, page %d", where, u.segID, u.bank)
				}
				enc := 0
				hits := append([]stripHit(nil), u.strip.hits...)
				u.mu.Unlock()
				for a, h := range hits {
					if h.kind == "enc" {
						enc++
					}
					if h.x < -1 || h.y < 0 || h.x+h.w > scrW+6 || h.y+h.h > scrH+1 {
						t.Errorf("%s: a place (%s %d) reaches out of the strip: %.0f %.0f %.0f %.0f", where, h.kind, h.i, h.x, h.y, h.w, h.h)
					}
					for _, o := range hits[a+1:] {
						over := math.Min(h.x+h.w, o.x+o.w)-math.Max(h.x, o.x) > 2.5 && math.Min(h.y+h.h, o.y+o.h)-math.Max(h.y, o.y) > 2.5
						if over && h.y > stripFootY-3 && o.y > stripFootY-3 && !(h.kind == "name" && o.kind == "dot") {
							t.Errorf("%s: %s %d and %s %d lie on one another at the foot", where, h.kind, h.i, o.kind, o.i)
						}
					}
				}
				want := 0
				for j, k := range keys {
					if j < 8 && k != "" {
						want++
					}
				}
				if enc > want || enc < want && u.strip.panel {
					t.Errorf("%s: %d cells for %d controls", where, enc, want)
				}
				cells += enc
				// what the strip writes itself: inside the frame, nothing over anything
				u.mu.Lock()
				boxes := spy(func() { u.render(0) })
				panel := u.strip.panel
				u.mu.Unlock()
				var own []textBox
				for _, q := range boxes {
					if float64(q.r.Min.Y) > stripFootY || !panel && float64(q.r.Min.Y) >= stripRowY {
						own = append(own, q)
					}
				}
				within(t, where, own, image.Rect(0, 0, scrW, scrH))
				apart(t, where, own)
			}
		}
		set := u.ov.get(u.h.modulesDir, u.positions[u.pos].Module)
		for i, b := range cm.Banks { // (a page that says no more than a segment has no tab of its own)
			c := set.compartment(b.Compartment)
			if !seen[i] && (c == nil || pageSeg(c.segments, stripTab{label: b.Name, keys: b.Keys}, i == 0 || cm.Banks[i-1].Compartment != b.Compartment) == "") {
				t.Errorf("%s: page %q is not reached by the foot", id, b.Name)
			}
		}
	})
	t.Logf("%d instruments, %d compartments, %d tabs, %d cells", mods, comps, tabs, cells)
}

// A control's cell is dragged up or across alike, each its own control's and no other's, its whole range a hand's way.
func TestAStripsKnobTurnsUpAndAcross(t *testing.T) {
	w, u, p := rowRig(t)
	val := func() float64 {
		u.mu.Lock()
		defer u.mu.Unlock()
		return u.meta["live|seg"].Params["x"].frac(u.vals[u.valKey(p, "x")])
	}
	drag := func(dx, dy float64) float64 {
		x := cellX(4)
		at := val()
		w.input(winEvent{E: "down", X: x, Y: rowMid, Clicks: 1})
		for i := 1; i <= 10; i++ {
			w.input(winEvent{E: "move", X: x + dx*float64(i)/10, Y: rowMid + dy*float64(i)/10, DX: dx / 10, DY: dy / 10})
		}
		w.input(winEvent{E: "up", X: x + dx, Y: rowMid + dy})
		return val() - at
	}
	up, down := drag(0, -45), drag(0, 45)
	right, left := drag(45, 0), drag(-45, 0)
	if up < 0.18 || right < 0.18 || down > -0.18 || left > -0.18 {
		t.Errorf("45 points: up %.2f, right %.2f, down %.2f, left %.2f: want about a quarter of the range each", up, right, down, left)
	}
	if math.Abs(up-right) > 0.03 {
		t.Errorf("the same way is not worth the same up (%.2f) and across (%.2f)", up, right)
	}
}

// A press on a card makes its page or segment the row's; the compartment's name opens the list of all of them, and a
// press on one puts it in this strip's place, on the tab it had last.
func TestAStripsNameOpensItsCompartments(t *testing.T) {
	tried := 0
	stripEach(t, func(id string, w *winView, u *surface, cm *compMeta) {
		rowFrame(t, w)
		if len(u.strip.comps) < 3 {
			return
		}
		tried++
		if len(u.strip.tabs) > 1 {
			pressHit(t, w, "tab", 1)
		}
		had := u.strip.tab
		if !pressHit(t, w, "name", 0) && u.pick == nil {
			// (the dots lie over the name's place where the map is dots: press the name itself)
			t.Fatalf("%s: the compartment's name is no place", id)
		}
		if u.pick == nil {
			u.mu.Lock()
			for _, h := range u.strip.hits {
				if h.kind == "name" {
					u.mu.Unlock()
					tap(w, h.x+6, h.y+h.h/2)
					u.mu.Lock()
					break
				}
			}
			u.mu.Unlock()
			rowFrame(t, w)
		}
		if u.pick == nil || !u.pick.comps || len(u.pick.chips) < 3 {
			t.Fatalf("%s: a press on the compartment's name opened no list of them", id)
		}
		c := u.pick.chips[2]
		tap(w, float64(c.Min.X+4), float64(c.Min.Y+4))
		rowFrame(t, w)
		if u.pick != nil || u.strip.comp != 2 {
			t.Fatalf("%s: the third compartment pressed: compartment %d, list open %v", id, u.strip.comp, u.pick != nil)
		}
		u.mu.Lock()
		u.stripToComp(0)
		u.mu.Unlock()
		rowFrame(t, w)
		if u.strip.tab != had {
			t.Errorf("%s: back in the first compartment on tab %d, it was on %d", id, u.strip.tab, had)
		}
	})
	if tried < 30 && gripOnly() == nil {
		t.Fatalf("only %d instruments tried", tried)
	}
}

// stripLive: the strip as it stands, and as it is while the sound moves: a note in every envelope, every LFO running,
// a spectrum, and the controls in mod where a modulation has them
func stripLive(t *testing.T, u *surface, mod map[string]string) (still, live *opGroup) {
	t.Helper()
	ls := &liveSession{pics: map[string]*livePic{}}
	draw := func() *opGroup {
		img := newFrame()
		recBegin(img).strip = true
		p, cm, b := u.currentBank()
		if !u.drawStrip(img, p, cm, b, ls) {
			t.Fatal("no strip was drawn")
		}
		r := recEnd(img)
		r.corners(stripR)
		return r.seal()
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.modPrefix, u.liveOut = "synth", liveOut{}
	still = draw()
	out := liveOut{Seq: 7, Active: true, Envs: map[string]*envLive{}, LFOs: map[string]*lfoLive{}, Mod: map[string]string{}}
	for k, p := range ls.pics {
		switch p.g.kind {
		case "env":
			e := envShapeOf(p.g.keys, p.vals, "")
			v := envVoice{Age: 1.4, Off: -1, Vel: 0.9, T: make([]float64, len(e.Segs))}
			for i, s := range e.Segs {
				if !s.Plateau {
					v.T[i] = 1
				}
			}
			out.Envs[k] = &envLive{Source: "stated", Voices: []envVoice{v}}
		case "lfo":
			out.LFOs[k] = &lfoLive{Phase: 0.3}
		case "filter":
			out.Spec = make([]float64, 64)
			for i := range out.Spec {
				out.Spec[i] = -20 - float64(i)*0.7 - 8*math.Abs(math.Sin(float64(i)*0.9))
			}
		}
	}
	for k, x := range mod {
		out.Mod["synth:"+k] = x
	}
	u.liveOut = out
	return still, draw()
}

func opsOf(g *opGroup) string {
	s := string(g.raw)
	for _, k := range g.kids {
		s += opsOf(k)
	}
	return s
}

// While the sound plays the strip moves with it: a note is a dot on its envelope, an LFO's place a dot on its wave, a
// value the sound moves is drawn where it is now, with a dashed line where it is set; and the knob says both.
func TestAStripMovesWithTheSound(t *testing.T) {
	dir := os.Getenv("PUNG_GALLERY")
	done := map[string]bool{}
	stripEach(t, func(id string, w *winView, u *surface, cm *compMeta) {
		mod := map[string]map[string]string{"amino": {"cutoff": "96", "osc1_wave": "52"}, "mono-voice": {"flt1": "60", "syn2": "70"},
			"tinypro5": {}, "bizar": {}}[id]
		if mod == nil {
			return
		}
		rowFrame(t, w)
		for i := range u.strip.tabs {
			u.mu.Lock()
			u.stripGo(i)
			u.mu.Unlock()
			still, live := stripLive(t, u, mod)
			if dir != "" {
				os.WriteFile(filepath.Join(dir, "live-"+id+"-"+itoa(i)+".json"), opFrame(live, newOpHave()), 0o644) //nolint:errcheck
			}
			if len(mod) > 0 && opsOf(still) == opsOf(live) {
				t.Errorf("%s, %s: the strip stands still while the sound moves", id, u.strip.tabs[i].label)
			}
			if id == "amino" && !strings.Contains(opsOf(live), ",2.6]") {
				t.Errorf("amino, %s: where the cutoff is set is not drawn beside where it is", u.strip.tabs[i].label)
			}
		}
		done[id] = true
	})
	if !done["amino"] || !done["mono-voice"] {
		t.Fatalf("tried: %v", done)
	}
}
