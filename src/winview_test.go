package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// winRig: a window's view on the segment test's device: a front panel with
// three segments, a front panel without, and a page without a screen.
func winRig(t *testing.T) (*winView, *surface) {
	t.Helper()
	u := segView(t, segScreen)
	u.focused.Store(true)
	u.rec = true
	w := &winView{u: u, done: make(chan struct{}), subs: map[*winSub]bool{}, dragEnc: -1, hostOpen: map[string]int{}}
	u.sink = w.publish
	return w, u
}

func (w *winView) valOf(t *testing.T, key string) float64 {
	t.Helper()
	w.u.mu.Lock()
	defer w.u.mu.Unlock()
	p, _, _ := w.u.currentBank()
	f, err := strconv.ParseFloat(w.u.vals[w.u.valKey(p, key)], 64)
	if err != nil {
		t.Fatalf("%s has no value: %v", key, err)
	}
	return f
}

// What is where on a window's screen is the Push's own layout: the buttons'
// rows, a panel's sections, the controls' columns.
func TestWindowZones(t *testing.T) {
	_, u := winRig(t)
	u.mu.Lock()
	defer u.mu.Unlock()
	for _, c := range []struct {
		x, y int
		kind string
		i    int
	}{
		{60, 10, "top", 0}, {950, 5, "top", 7}, {60, 150, "bot", 0}, {500, 139, "bot", 4},
		{100, 60, "seg", 0}, {400, 60, "seg", 1}, {700, 99, "seg", 2},
		{940, 60, "", -1},                         // the panel's own picture, where it has no section
		{60, 120, "enc", 0}, {500, 110, "enc", 4}, // its controls' row
		{-1, 10, "", -1}, {100, 200, "", -1},
	} {
		if kind, i := u.winZone(c.x, c.y); kind != c.kind || i != c.i {
			t.Errorf("at %d, %d: %q %d, want %q %d", c.x, c.y, kind, i, c.kind, c.i)
		}
	}
	// in a segment, that section is no longer a way in: its controls are in the row
	u.segMode, u.segComp, u.segID = segSegment, "panel", "flt"
	if kind, _ := u.winZone(400, 60); kind == "seg" {
		t.Error("the section the encoders play is still offered as a way in")
	}
	if kind, i := u.winZone(100, 60); kind != "seg" || i != 0 {
		t.Errorf("another section in segment mode: %q %d", kind, i)
	}
	// a front panel without sections: every column between the rows is its control too
	u.leaveSegments()
	for i, b := range u.meta["live|seg"].Banks {
		if b.Compartment == "plain" {
			u.bank = i
		}
	}
	if kind, i := u.winZone(300, 40); kind != "enc" || i != 2 {
		t.Errorf("on a panel without sections: %q %d", kind, i)
	}
	// a page Pung draws: every column between the rows is its control
	for i, b := range u.meta["live|seg"].Banks {
		if b.Compartment == "band" {
			u.bank = i
		}
	}
	if kind, i := u.winZone(60, 40); kind != "enc" || i != 0 {
		t.Errorf("on a page of Pung's own: %q %d", kind, i)
	}
}

// A pointer and a keyboard do what the Push's controls do: a drag is an
// encoder, the keys held are Shift, Select and Delete, the other button and
// the arrows are the jog wheel's nudges.
func TestWindowInput(t *testing.T) {
	w, u := winRig(t)
	at := func(e string, x, y float64) winEvent { return winEvent{E: e, X: x, Y: y} }
	// a drag up on the second control (res), ten detents
	v0 := w.valOf(t, "res")
	w.input(winEvent{E: "down", X: 180, Y: 120, Clicks: 1})
	if u.touched != 1 {
		t.Fatalf("a pointer down on a control is a hand on its encoder: touched %d", u.touched)
	}
	w.input(winEvent{E: "move", X: 180, Y: 110, DY: -10})
	w.input(winEvent{E: "move", X: 180, Y: 95, DY: -15})
	w.input(at("up", 180, 95))
	if got := w.valOf(t, "res"); math.Abs(got-(v0+10.0/128)) > 0.004 || u.touched != -1 {
		t.Fatalf("a drag of 25 points up is 10 detents: %v -> %v, touched %d", v0, got, u.touched)
	}
	// with Shift the same way is finer
	v1 := w.valOf(t, "res")
	w.input(winEvent{E: "down", X: 180, Y: 120, Clicks: 1, Shift: true})
	w.input(winEvent{E: "move", X: 180, Y: 95, DY: -25, Shift: true})
	w.input(winEvent{E: "up", X: 180, Y: 95, Shift: true})
	if got := w.valOf(t, "res"); !(got > v1 && got-v1 < 5.0/128) {
		t.Fatalf("Shift is fine steps: %v -> %v", v1, got)
	}
	w.input(at("move", 180, 95)) // (the key is up again)
	// the wheel over a control turns it; a double click puts it back to its default
	w.input(winEvent{E: "wheel", X: 180, Y: 120, DY: -36})
	if got := w.valOf(t, "res"); math.Abs(got-(w.valOf(t, "res"))) > 1 || got <= v1 {
		t.Fatalf("the wheel: %v", got)
	}
	w.input(winEvent{E: "down", X: 180, Y: 120, Clicks: 2})
	w.input(at("up", 180, 120))
	if got := w.valOf(t, "res"); math.Abs(got-0.25) > 0.004 {
		t.Fatalf("a double click is Delete and the touch: the default, got %v", got)
	}
	if u.del {
		t.Fatal("Delete was left held")
	}
	// a choice goes by the way, not by the hand's speed: one option every 14 points, at once
	u.mu.Lock()
	u.meta["live|seg"].Params["env"].Type, u.meta["live|seg"].Params["env"].Options = "enum", []string{"A", "B", "C", "D", "E"}
	p, _, _ := u.currentBank()
	u.vals[u.valKey(p, "env")] = "A"
	u.mu.Unlock()
	w.input(winEvent{E: "down", X: 300, Y: 120, Clicks: 1})
	w.input(winEvent{E: "move", X: 300, Y: 90, DY: -30}) // two options' way, in one move
	w.input(winEvent{E: "move", X: 300, Y: 76, DY: -14}) // and a third right after
	w.input(at("up", 300, 76))
	u.mu.Lock()
	got := u.vals[u.valKey(p, "env")]
	u.mu.Unlock()
	if got != "D" {
		t.Fatalf("a drag over three options' way on a list: %q, want D", got)
	}
	w.input(winEvent{E: "wheel", X: 300, Y: 120, DY: 40})
	u.mu.Lock()
	got = u.vals[u.valKey(p, "env")]
	u.mu.Unlock()
	if got != "C" {
		t.Fatalf("the wheel over a list: one option a notch: %q, want C", got)
	}
	// a click on a section: that segment; on another: that one
	w.input(winEvent{E: "down", X: 400, Y: 60, Clicks: 1})
	w.input(at("up", 400, 60))
	if u.segMode != segSegment || u.segID != "flt" {
		t.Fatalf("a click on a section: %q %q", u.segMode, u.segID)
	}
	w.input(winEvent{E: "down", X: 100, Y: 60, Clicks: 1})
	w.input(at("up", 100, 60))
	if u.segID != "osc" {
		t.Fatalf("a click on another section: %q", u.segID)
	}
	// the other button: one level deeper, ASSIGN for the segment's controls
	m := &modMap{Dests: []string{}, dests: map[string]bool{}}
	m.Sources = append(m.Sources, pmodSources...)
	u.asg = assignState{m: m, readAt: time.Now().Add(time.Hour), pm: newPungMod(&Slot{}, false)}
	w.input(winEvent{E: "down", X: 500, Y: 60, B: 2, Clicks: 1})
	w.input(at("up", 500, 60))
	if !u.assignActive() || u.asg.src != "p_lfo_a" {
		t.Fatalf("the other button in a segment opens ASSIGN: on %v, source %q", u.asg.on, u.asg.src)
	}
	// there a drag is the chosen source's depth: a percent a detent, one way; with Shift both ways
	tune := w.valOf(t, "osc_tune")
	w.input(winEvent{E: "down", X: 180, Y: 80, Clicks: 1})
	w.input(winEvent{E: "move", X: 180, Y: 30, DY: -50})
	w.input(at("up", 180, 30))
	if r := u.asg.m.route("p_lfo_a", "osc_tune"); r == nil || math.Abs(r.Amount-0.20) > 0.001 || (r.Bipolar != nil && *r.Bipolar) || w.valOf(t, "osc_tune") != tune {
		t.Fatalf("a drag in ASSIGN: %+v, the control at %v (was %v)", r, w.valOf(t, "osc_tune"), tune)
	}
	w.input(winEvent{E: "down", X: 180, Y: 80, Clicks: 1, Shift: true})
	w.input(winEvent{E: "move", X: 180, Y: 55, DY: -25, Shift: true})
	w.input(winEvent{E: "up", X: 180, Y: 55, Shift: true})
	if r := u.asg.m.route("p_lfo_a", "osc_tune"); r == nil || r.Bipolar == nil || !*r.Bipolar || math.Abs(r.Amount-0.30) > 0.001 {
		t.Fatalf("with Shift, both ways: %+v", r)
	}
	// with Command the control itself, and the route stays
	w.input(winEvent{E: "down", X: 180, Y: 80, Clicks: 1, Meta: true})
	w.input(winEvent{E: "move", X: 180, Y: 55, DY: -25, Meta: true})
	w.input(winEvent{E: "up", X: 180, Y: 55, Meta: true})
	if got := w.valOf(t, "osc_tune"); math.Abs(got-(tune+10.0/128)) > 0.004 || math.Abs(u.asg.m.amount("p_lfo_a", "osc_tune")-0.30) > 0.001 {
		t.Fatalf("with Command the control moves (%v -> %v) and the depth stays (%v)", tune, got, u.asg.m.amount("p_lfo_a", "osc_tune"))
	}
	w.input(at("move", 180, 55))
	if u.sel {
		t.Fatal("Select was left held")
	}
	// a source under the screen, a view over it
	w.input(winEvent{E: "down", X: 180, Y: 150, Clicks: 1})
	w.input(at("up", 180, 150))
	if u.asg.src != "p_lfo_b" {
		t.Fatalf("a click on the second source: %q", u.asg.src)
	}
	w.input(winEvent{E: "down", X: 300, Y: 10, Clicks: 1})
	w.input(at("up", 300, 10))
	if u.asg.view != asMore {
		t.Fatalf("a click on MORE: %q", u.asg.view)
	}
	// Escape: out of ASSIGN, out of the segment, and never out of the device
	for i, want := range []func() bool{
		func() bool { return !u.asg.on && u.segMode == segSegment },
		func() bool { return u.segMode == "" && u.open },
		func() bool { return u.open && u.view == "chain" },
	} {
		w.input(winEvent{E: "key", K: "Escape", On: true, X: -1, Y: -1})
		w.input(winEvent{E: "key", K: "Escape", On: false, X: -1, Y: -1})
		if !want() {
			t.Fatalf("Escape %d: assign %v, segment mode %q, open %v", i+1, u.asg.on, u.segMode, u.open)
		}
	}
	// the way back over the screen leads out of a level, not out of the device
	w.input(winEvent{E: "down", X: 30, Y: 10, Clicks: 1})
	w.input(at("up", 30, 10))
	if !u.open {
		t.Fatal("a click on the way back closed the device: a window is its device")
	}
	// a page's name under the screen; the arrow keys are the wheel
	w.input(winEvent{E: "down", X: 180, Y: 150, Clicks: 1})
	w.input(at("up", 180, 150))
	if u.bank != 1 {
		t.Fatalf("a click on the second page's name: page %d", u.bank)
	}
	w.input(winEvent{E: "key", K: "ArrowDown", On: true, X: -1, Y: -1})
	if u.bank != 2 {
		t.Fatalf("the down key is the wheel: page %d", u.bank)
	}
	w.input(winEvent{E: "wheel", X: 500, Y: 10, DY: -60})
	if u.bank != 1 {
		t.Fatalf("the wheel away from a control: page %d", u.bank)
	}
}

// A window is sent each frame as steps, with the pieces it has not been
// handed yet, and what is where under the pointer.
func TestWindowFramesAndHits(t *testing.T) {
	w, u := winRig(t)
	sub := &winSub{ch: make(chan winMsg, 8), have: newOpHave()}
	w.subs[sub] = true
	draw := func() map[string]winMsg {
		t.Helper()
		u.mu.Lock()
		u.render(0)
		u.paintLEDs()
		ops := u.lastOps
		u.mu.Unlock()
		if ops == nil {
			t.Fatal("the frame was not recorded")
		}
		w.publish(nil, ops) //nolint:errcheck
		out := map[string]winMsg{}
		for len(sub.ch) > 0 {
			m := <-sub.ch
			out[m.event] = m
		}
		return out
	}
	first := draw()
	var f struct {
		Defs map[string][]json.RawMessage `json:"defs"`
		Drop []string                     `json:"drop"`
		Ops  []json.RawMessage            `json:"ops"`
	}
	if err := json.Unmarshal(first["frame"].data, &f); err != nil || len(f.Ops) == 0 || len(f.Defs) == 0 {
		t.Fatalf("the first frame: %v, %d steps, %d groups", err, len(f.Ops), len(f.Defs))
	}
	var hit struct {
		Top, Bot, Enc [8]bool
		Segs          [][4]int
		KnobsY        int `json:"knobs_y"`
	}
	if err := json.Unmarshal(first["hit"].data, &hit); err != nil {
		t.Fatalf("what is where: %v (%s)", err, first["hit"].data)
	}
	if hit.Top[0] || !hit.Top[segmentsButton] || !hit.Bot[0] || !hit.Bot[1] || hit.Bot[7] || !hit.Enc[0] || hit.Enc[7] || len(hit.Segs) != 3 || hit.KnobsY != panelKnobsY {
		t.Fatalf("on the panel's overview: %+v", hit)
	}
	// the same frame again: its groups are named, not handed over again, and nothing new is said of where things are
	again := draw()
	f.Defs = nil // (a map is added to, not replaced)
	if err := json.Unmarshal(again["frame"].data, &f); err != nil || len(f.Defs) != 0 {
		t.Fatalf("the same frame again hands over %d groups", len(f.Defs))
	}
	if _, said := again["hit"]; said {
		t.Fatal("nothing moved, and where things are was said again")
	}
	// in a segment: its section is no way in any more, the way back is one
	press(u, upper(segmentsButton))
	press(u, lower(1))
	seg := draw()
	if err := json.Unmarshal(seg["hit"].data, &hit); err != nil || len(hit.Segs) != 2 || !hit.Top[0] || !hit.Enc[1] || hit.Enc[2] {
		t.Fatalf("in a segment: %v %+v", err, hit)
	}
	if !strings.Contains(string(seg["frame"].data), `"ops":[`) {
		t.Fatal("no steps")
	}
	// a window that is behind is not sent a frame, and nothing counts as handed to it
	slow := &winSub{ch: make(chan winMsg, 8), have: newOpHave()}
	for i := 0; i < 6; i++ {
		slow.ch <- winMsg{"frame", nil}
	}
	w.subs[slow] = true
	draw()
	if len(slow.ch) != 6 || len(slow.have.at) != 0 {
		t.Fatalf("a window that is behind: %d waiting, %d groups counted as handed over", len(slow.ch), len(slow.have.at))
	}
}

// Every control of every module can be taken with the pointer: on each page
// of each module of the pack (the probe records kept for the pictures), a
// drag in a control's column turns that control. A page whose controls a
// pointer cannot reach, or reaches as another's, shows here.
func TestWindowEveryControl(t *testing.T) {
	probes := cardShotProbes(t)
	initFaces()
	screenMu.Lock()
	screenResults = probes
	screenMu.Unlock()
	mods, pages, controls, skipped := 0, 0, 0, 0
	for id, v := range probes {
		if v.Probe == nil {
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
		mods++
		u, cm := g.u, g.cm
		u.focused.Store(true)
		w := &winView{u: u, done: make(chan struct{}), subs: map[*winSub]bool{}, dragEnc: -1, hostOpen: map[string]int{}}
		for b := range cm.Banks {
			u.setBank(b)
			g.put()
			pages++
			u.mu.Lock()
			_, _, bk := u.currentBank()
			keys := append([]string(nil), u.encKeys(bk)...)
			p, _, _ := u.currentBank()
			y := 80
			if c := u.takeoverComp(p, bk); c != nil && len(c.segments) > 0 {
				y = 120 // a panel with sections: its controls' row
			}
			u.mu.Unlock()
			for i, key := range keys {
				m := cm.Params[key]
				if i > 7 || key == "" || m == nil || m.ReadOnly || m.File != nil || m.Type == "string" || m.Type == "canvas" {
					continue
				}
				x := i*colW + colW/2
				u.mu.Lock()
				kind, at := u.winZone(x, y)
				vk := u.valKey(p, key)
				before, known := u.vals[vk]
				u.mu.Unlock()
				if kind != "enc" || at != i {
					t.Errorf("%s, page %q: control %d (%s) is not under the pointer at %d, %d: %q %d", id, cm.Banks[b].Name, i+1, key, x, y, kind, at)
					continue
				}
				if !known {
					skipped++ // (no value was read for it in the probe: nothing to step from)
					continue
				}
				controls++
				moved := false
				for _, dy := range []float64{-40, 80} { // up, and where it stood at its top, down
					w.input(winEvent{E: "down", X: float64(x), Y: float64(y), Clicks: 1})
					w.input(winEvent{E: "move", X: float64(x), Y: float64(y), DY: dy})
					w.input(winEvent{E: "up", X: float64(x), Y: float64(y)})
					u.mu.Lock()
					after := u.vals[vk]
					view := u.view
					u.toast = ""
					u.mu.Unlock()
					if view != "chain" {
						t.Fatalf("%s, page %q: a drag on %s left the device's pages (%q)", id, cm.Banks[b].Name, key, view)
					}
					if after != before {
						moved = true
						break
					}
				}
				if !moved && !(m.Type == "enum" && len(m.Options) < 2) && m.Max > m.Min {
					t.Errorf("%s, page %q: a drag on control %d (%s, %s %v..%v, at %q) did not turn it", id, cm.Banks[b].Name, i+1, key, m.Type, m.Min, m.Max, before)
				}
				u.mu.Lock()
				u.vals[vk] = before
				u.mu.Unlock()
			}
		}
	}
	t.Logf("%d modules, %d pages, %d controls dragged (%d without a value to step from)", mods, pages, controls, skipped)
	if mods < 100 || controls < 2000 {
		t.Fatalf("only %d modules and %d controls were tried", mods, controls)
	}
}

// Several windows draw at the same moment, each on a thread of its own: what they share is safe to share. (Two instruments'
// windows open at once ended Pung on 2026-12-28: the lights' cache was one plain map.) `go test -race` sees the rest.
func TestSeveralWindowsDrawAtOnce(t *testing.T) {
	const windows = 4
	var us [windows]*surface
	for i := range us {
		_, us[i] = winRig(t)
	}
	start, done := make(chan struct{}), make(chan struct{}, windows)
	for i := range us {
		go func(u *surface, no int) {
			defer func() { done <- struct{}{} }()
			<-start
			for k := 0; k < 40; k++ {
				u.mu.Lock()
				u.render(0)
				u.paintLEDs()
				u.mu.Unlock()
				for c := 1; c < 24; c++ {
					ledOption(c<<16 | k<<8 | no)
				}
			}
		}(us[i], i)
	}
	close(start)
	for range us {
		<-done
	}
}
