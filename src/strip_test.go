package main

import (
	"image"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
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
				if !comeToTab(t, w, i) {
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
			if c != nil && b.Page < len(c.pages) && c.pages[b.Page].noTab { // (`strip: false`: taken elsewhere, by its own word)
				if seen[i] {
					t.Errorf("%s: page %q says it has no tab and has one", id, b.Name)
				}
				continue
			}
			if c != nil && b.Page < len(c.pages) && c.pages[b.Page].when != nil && !seen[i] { // a page that is there while a control says so: say so, and it is a tab one stays on
				wn, m := c.pages[b.Page].when, cm.Params[c.pages[b.Page].when.key]
				if m == nil {
					t.Errorf("%s: page %q asks a control there is not: %s", id, b.Name, wn.key)
					continue
				}
				val := wn.val
				for _, o := range m.Options {
					if wn.not && !strings.EqualFold(o, wn.val) {
						val = o
						break
					}
				}
				u.mu.Lock()
				u.vals[u.valKey(u.positions[u.pos], wn.key)] = val
				u.setBank(i)
				u.mu.Unlock()
				rowFrame(t, w)
				u.mu.Lock()
				ok := u.bank == i && slices.ContainsFunc(u.strip.tabs, func(q stripTab) bool { return q.seg == "" && q.bank == i })
				delete(u.vals, u.valKey(u.positions[u.pos], wn.key))
				u.mu.Unlock()
				if !ok {
					t.Errorf("%s: page %q is not a tab while %s says %s", id, b.Name, wn.key, val)
				}
				continue
			}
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

// g.tag(text, key): the word at a card's head is a button; a press on it opens that choice's list over the panel, a press
// on an option sets it. A word without a key stays a word (a synth's filters name their circuit that way, 2026-12-24).
func TestACardsWordOpensItsList(t *testing.T) {
	u := segView(t, `
push.compartment({ id: "main", label: "Main", shown: true, pages: [
  { label: "One", keys: ["cut", "res"], card: { weight: 500, keys: ["env"], draw: function (g, v) { g.tag("CIRCUIT", "env"); } } },
  { label: "Two", keys: ["vol"], card: { weight: 500, draw: function (g, v) { g.tag("A WORD"); } } } ] });
`)
	u.focused.Store(true)
	u.rec, u.look = true, lookStrip
	u.mu.Lock()
	cm := u.meta["live|seg"]
	m := cm.Params["env"]
	m.Type, m.Options, m.Min, m.Max = "enum", []string{"Ladder", "Cascade", "Expander"}, 0, 0
	p, _, _ := u.currentBank()
	u.vals[u.valKey(p, "env")] = "0"
	u.mu.Unlock()
	w := &winView{u: u, done: make(chan struct{}), subs: map[*winSub]bool{}, dragEnc: -1, hostOpen: map[string]int{}}
	rowFrame(t, w)
	open := func() *picGrip {
		for i := range u.lastOps.grips {
			if u.lastOps.grips[i].Open {
				return &u.lastOps.grips[i]
			}
		}
		return nil
	}
	g, n := open(), 0
	for _, q := range u.lastOps.grips {
		if q.Open {
			n++
		}
	}
	if g == nil || n != 1 || g.KY != "env" {
		t.Fatalf("one word with a key, one without: %d buttons (%+v)", n, g)
	}
	tap(w, g.X, g.Y)
	rowFrame(t, w)
	if u.pick == nil || u.pick.key != "env" || len(u.pick.chips) != 3 {
		t.Fatalf("a press on the word opened no list of its choice: %+v", u.pick)
	}
	c := u.pick.chips[2]
	tap(w, float64(c.Min.X+4), float64(c.Min.Y+4))
	rowFrame(t, w)
	u.mu.Lock()
	got := u.vals[u.valKey(p, "env")]
	u.mu.Unlock()
	if u.pick != nil || (got != "2" && got != "Expander") {
		t.Fatalf("the third option pressed: %q, list open %v", got, u.pick != nil)
	}
}

// A map's threads: a curve handed over once is held anywhere along it, the thing of the list it stands for comes into the
// hand first, and the depth then turned starts from that one's, not from the last one's. A page whose card stands by itself
// has the line alone, without a heading when it asks for none; the others share theirs without it (2026-12-24).
func TestAThreadIsHeldAlongItsCurve(t *testing.T) {
	u := segView(t, `
var one, two;
push.compartment({ id: "main", label: "Main", shown: true, pages: [
  { label: "Map", keys: ["res"], card: { weight: 1000, own: true, bare: true, keys: ["env", "vol"], draw: function (g, v) {
    one = one || g.curve([[20, 10], [200, 10], [400, 50]]); two = two || g.curve([[20, 60], [400, 70]]);
    g.poly(one, 2, "mod"); g.poly(two, 2, "mod"); g.bead(one, 0.5, 2, "fg");
    g.grip(0, 0, g.w, g.h, { up: "cut", pick: 0, travel: 1e9 });
    g.grip(one, { up: "env", of: "vol", item: 1, at: 0.75, travel: 100 }); g.grip(two, { up: "env", of: "vol", item: 2, at: 0.5, travel: 100 });
  } } },
  { label: "Two", keys: ["cut"], card: { weight: 500, draw: function (g) { g.tag("A"); } } },
  { label: "Three", keys: ["env"], card: { weight: 500, draw: function (g) { g.tag("B"); } } } ] });
`)
	u.focused.Store(true)
	u.rec, u.look = true, lookStrip
	u.mu.Lock()
	cm := u.meta["live|seg"]
	cm.Params["vol"].Type, cm.Params["vol"].Min, cm.Params["vol"].Max = "int", 0, 10
	p, _, _ := u.currentBank()
	for k, v := range map[string]string{"env": "0.1", "vol": "7", "cut": "0.6"} {
		u.vals[u.valKey(p, k)] = v
	}
	u.mu.Unlock()
	w := &winView{u: u, done: make(chan struct{}), subs: map[*winSub]bool{}, dragEnc: -1, hostOpen: map[string]int{}}
	val := func(k string) string { u.mu.Lock(); defer u.mu.Unlock(); return u.vals[u.valKey(p, k)] }
	rowFrame(t, w)
	if n := len(u.strip.stripCardLine(false)); n != 1 {
		t.Fatalf("the map does not have the line alone: %d cards", n)
	}
	var threads []picGrip
	for _, g := range u.lastOps.grips {
		if len(g.Path) > 0 {
			threads = append(threads, g)
		}
	}
	if len(threads) != 2 {
		t.Fatalf("%d curves to hold", len(threads))
	}
	pull := func(x, y, dy float64) {
		w.input(winEvent{E: "down", X: x, Y: y, Clicks: 1, Rad: 8})
		w.input(winEvent{E: "move", X: x, Y: y + dy/2})
		w.input(winEvent{E: "move", X: x, Y: y + dy})
		w.input(winEvent{E: "up", X: x, Y: y + dy})
		rowFrame(t, w)
	}
	a, b := threads[0].Path, threads[1].Path
	pull((a[1][0]+a[2][0])/2, (a[1][1]+a[2][1])/2+2, -10) // between two of its points, a little beside it
	if f, _ := strconv.ParseFloat(val("env"), 64); val("vol") != "1" || math.Abs(f-0.85) > 0.02 {
		t.Fatalf("the first thread pulled up by a tenth from 0.75: item %s, %s", val("vol"), val("env"))
	}
	pull(b[1][0]-60, b[1][1]-1, 20)
	if f, _ := strconv.ParseFloat(val("env"), 64); val("vol") != "2" || math.Abs(f-0.3) > 0.02 {
		t.Fatalf("the second pulled down by a fifth from 0.5: item %s, %s", val("vol"), val("env"))
	}
	if val("cut") != "0.6" {
		t.Fatalf("the ground behind the threads was turned: %s", val("cut"))
	}
	pull(a[0][0]+300, a[0][1]+38, -15) // beside both: the ground, which a drag never turns
	if val("cut") != "0.6" || val("vol") != "2" {
		t.Fatalf("a drag beside the threads: ground %s, item %s", val("cut"), val("vol"))
	}
	pressHit(t, w, "tab", 1)
	if n := len(u.strip.stripCardLine(false)); n != 2 {
		t.Fatalf("the two other pages do not share their line: %d cards", n)
	}
}

// comeToTab: tab i by presses on the foot alone: its own name, or the name it stands under pressed again
func comeToTab(t *testing.T, w *winView, i int) bool {
	t.Helper()
	if pressHit(t, w, "tab", i) {
		return true
	}
	for _, g := range w.u.strip.tabGroups(func(i int) string { return w.u.strip.tabs[i].label }) {
		if !slices.Contains(g, i) {
			continue
		}
		if w.u.strip.tab != g[0] && !slices.Contains(g, w.u.strip.tab) && !pressHit(t, w, "tab", g[0]) {
			return false
		}
		for range g {
			if w.u.strip.tab == i {
				return true
			}
			at := slices.Index(g, w.u.strip.tab)
			if !pressHit(t, w, "tab", g[(at+1)%len(g)]) {
				return false
			}
		}
		return w.u.strip.tab == i
	}
	return false
}

// The pages of one element share a name only where the names do not all fit; a press on the one shown goes to its next page, round
// to the first (the owner, 2026-12-27).
func TestAnElementsPagesShareANameWhereTheyMust(t *testing.T) {
	for _, q := range []struct {
		label, head string
		want        bool
	}{{"Filter 1 +", "Filter 1", true}, {"Osc 1 Table", "Osc 1", true}, {"P 01: RAND", "P 01", true}, {"LFO 1 2", "LFO 1", true}, {"OSC 1 2/2", "OSC 1 1/2", true},
		{"Distortion 2", "Distortion", false}, {"Osc 2", "Osc 1", false}, {"LFO 1+2 +", "LFO 1", false}, {"Filters", "Filter", false}, {"OSC 2 1/2", "OSC 1 1/2", false}, {"Slots 3-4", "Slots 1-2", false}} {
		if got := pageOf(q.label, q.head); got != q.want {
			t.Errorf("%q is a page of %q: %v", q.label, q.head, got)
		}
	}
	plain, shared := 0, 0
	stripEach(t, func(id string, w *winView, u *surface, cm *compMeta) {
		rowFrame(t, w)
		for c := range u.strip.comps {
			u.mu.Lock()
			u.stripToComp(c)
			u.stripGo(0)
			u.mu.Unlock()
			rowFrame(t, w)
			s := &u.strip
			where, foot := id+", "+s.comps[c].label, 0
			for _, h := range s.hits {
				if h.kind == "tab" && h.y > stripFootY-3 {
					foot++
				}
			}
			if foot == len(s.tabs) {
				plain++
				pressHit(t, w, "tab", 0)
				if s.tab != 0 {
					t.Errorf("%s: every name fits, and a press on the one shown went to %d", where, s.tab)
				}
				continue
			}
			g := s.tabGroups(func(i int) string { return cm.Banks[s.tabs[i].bank].Name })[0]
			if len(g) < 2 {
				continue
			}
			shared++
			for k := range g {
				if s.tab != g[k] {
					t.Fatalf("%s: press %d is on %d, want %d", where, k, s.tab, g[k])
				}
				if !pressHit(t, w, "tab", g[(k+1)%len(g)]) {
					t.Fatalf("%s: no way from page %d of %d to the next", where, k+1, len(g))
				}
			}
			if s.tab != g[0] {
				t.Errorf("%s: round its pages: %d", where, s.tab)
			}
		}
	})
	if gripOnly() == nil && (plain < 480 || shared < 3) {
		t.Errorf("%d compartments whose names fit, %d with a shared name first", plain, shared)
	}
}
