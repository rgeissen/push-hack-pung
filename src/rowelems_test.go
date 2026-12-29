package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// What each control is in the row: an amount a knob, two states a switch, named values a list, a small whole number
// a stepper, what cannot change a fact.
func TestTheRowSaysWhatEachControlIs(t *testing.T) {
	for _, c := range []struct {
		m    paramMeta
		want int
	}{
		{paramMeta{Type: "float", Min: 0, Max: 1}, rowKnob},
		{paramMeta{Type: "float", Min: 1, Max: 1}, rowFact},
		{paramMeta{Type: "float", Min: 0, Max: 1, ReadOnly: true}, rowFact},
		{paramMeta{Type: "enum", Options: []string{"Off", "On"}}, rowSwitch},
		{paramMeta{Type: "enum", Options: []string{"Saw", "Square", "Tri"}}, rowList},
		{paramMeta{Type: "enum", Options: []string{"Only"}}, rowFact},
		{paramMeta{Type: "bool"}, rowSwitch},
		{paramMeta{Type: "int", Min: 0, Max: 1}, rowSwitch},
		{paramMeta{Type: "int", Min: 1, Max: 6, Step: 1}, rowStepper},
		{paramMeta{Type: "int", Min: 1, Max: 16, Step: 1}, rowKnob},
		{paramMeta{Type: "int", Min: -24, Max: 24, Step: 1}, rowKnob},
		{paramMeta{Type: "int", Min: 0, Max: 3, Labels: []string{"A", "B", "C", "D"}}, rowList},
		{paramMeta{Type: "int", Min: 0, Max: 127}, rowKnob},
		{paramMeta{Type: "string"}, rowFact},
		{paramMeta{Type: "enum", Options: []string{"C4", "C4", "C4"}}, rowKnob},
	} {
		if got := rowKindOf(&c.m); got != c.want {
			t.Errorf("%+v: %d, want %d", c.m, got, c.want)
		}
	}
}

const rowScreen = `
push.compartment({ id: "band", label: "Band", keys: ["cut", "res", "env", "vol", "x"] });
`

// rowRig: a window's view in the strip look on a page Pung draws, its controls each another element: cut a switch,
// res a list of five, env a stepper 1..7, vol a fact, x a knob
func rowRig(t *testing.T) (*winView, *surface, position) {
	t.Helper()
	u := segView(t, rowScreen)
	u.focused.Store(true)
	u.rec, u.look = true, lookStrip
	u.mu.Lock()
	cm := u.meta["live|seg"]
	cm.Params["cut"].Type, cm.Params["cut"].Options = "enum", []string{"Off", "On"}
	cm.Params["res"].Type, cm.Params["res"].Options = "enum", []string{"LP", "HP", "BP", "Notch", "Comb"}
	cm.Params["env"].Type, cm.Params["env"].Min, cm.Params["env"].Max, cm.Params["env"].Step = "int", 1, 7, 1
	cm.Params["vol"].ReadOnly = true
	p, _, _ := u.currentBank()
	u.vals[u.valKey(p, "cut")], u.vals[u.valKey(p, "res")], u.vals[u.valKey(p, "env")] = "Off", "HP", "4"
	u.mu.Unlock()
	w := &winView{u: u, done: make(chan struct{}), subs: map[*winSub]bool{}, dragEnc: -1, hostOpen: map[string]int{}}
	u.sink = w.publish
	rowFrame(t, w)
	return w, u, p
}

// cellX: the middle of the strip's i-th cell, rowMid the middle of its element
func cellX(i int) float64 { return stripPad + (float64(i)+0.5)*stripCellW }

const rowMid = rowCY

func rowFrame(t *testing.T, w *winView) {
	t.Helper()
	u := w.u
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

func tap(w *winView, x, y float64) {
	w.input(winEvent{E: "down", X: x, Y: y, Clicks: 1, Rad: 8})
	w.input(winEvent{E: "up", X: x, Y: y})
}

// In a window a tap does what the element says: the switch turns over, the stepper's plus and minus step, the list
// opens with the control's options and a press on one chooses it and closes it; a fact and a knob do nothing on a tap;
// a drag on any of them still turns it; and a press that moved is no tap.
func TestATapDoesWhatTheElementSays(t *testing.T) {
	w, u, p := rowRig(t)
	val := func(k string) string { u.mu.Lock(); defer u.mu.Unlock(); return u.vals[u.valKey(p, k)] }
	col := cellX
	// the switch
	tap(w, col(0), rowMid)
	if got := val("cut"); got != "On" {
		t.Fatalf("a tap on the switch: %q", got)
	}
	tap(w, col(0), rowMid)
	if got := val("cut"); got != "Off" {
		t.Fatalf("a tap on the switch again: %q", got)
	}
	// a press that moves is a drag, not a tap: the switch is turned as an encoder turns it, never turned over by the tap
	w.input(winEvent{E: "down", X: col(0), Y: rowMid, Clicks: 1})
	w.input(winEvent{E: "move", X: col(0), Y: rowMid - 10, DY: -10})
	w.input(winEvent{E: "up", X: col(0), Y: rowMid - 10})
	if got := val("cut"); got != "Off" {
		t.Fatalf("a short drag on the switch turned it over as a tap would: %q", got)
	}
	// the stepper: plus at its right, minus at its left, nothing in its middle
	tap(w, col(2)+40, rowMid)
	if got := val("env"); got != "5" {
		t.Fatalf("plus: %q", got)
	}
	tap(w, col(2)-40, rowMid)
	tap(w, col(2)-40, rowMid)
	if got := val("env"); got != "3" {
		t.Fatalf("minus twice: %q", got)
	}
	tap(w, col(2), rowMid)
	if got := val("env"); got != "3" {
		t.Fatalf("a tap in the stepper's middle stepped it: %q", got)
	}
	// a fact and a knob: a tap does nothing
	x0 := val("x")
	tap(w, col(3), rowMid)
	tap(w, col(4), rowMid)
	if val("x") != x0 || u.pick != nil {
		t.Fatalf("a tap on a fact or a knob did something: x %q, list %v", val("x"), u.pick != nil)
	}
	// the list: opened, its options pressed where they are drawn, the one chosen closes it
	tap(w, col(1), rowMid)
	if u.pick == nil || u.pick.key != "res" {
		t.Fatal("a tap on a list did not open it")
	}
	rowFrame(t, w)
	u.mu.Lock()
	chips := append([]int(nil), len(u.pick.chips))
	notch := u.pick.chips[3]
	u.mu.Unlock()
	if chips[0] != 5 {
		t.Fatalf("the list shows %d options, want 5", chips[0])
	}
	w.mu.Lock()
	hit := string(w.hit)
	w.mu.Unlock()
	if want := `"press":[[` + strconv.Itoa(u.pick.chips[0].Min.X); len(hit) == 0 || !strings.Contains(hit, want) {
		t.Fatalf("the pointer's shape is not told where the options are: %s", hit)
	}
	tap(w, float64(notch.Min.X+5), float64(notch.Min.Y+5))
	if got := val("res"); got != "Notch" || u.pick != nil {
		t.Fatalf("the option pressed: %q, the list still open %v", got, u.pick != nil)
	}
	// Escape closes it; so does a press off the options; neither changes anything
	tap(w, col(1), rowMid)
	rowFrame(t, w)
	w.input(winEvent{E: "key", K: "Escape", On: true, X: -1, Y: -1})
	if u.pick != nil {
		t.Fatal("Escape did not close the list")
	}
	tap(w, col(1), rowMid)
	rowFrame(t, w)
	tap(w, 900, float64(u.pick.box.Min.Y-20)) // (the strip seen above the list)
	if u.pick != nil || val("res") != "Notch" {
		t.Fatalf("a press off the options: open %v, %q", u.pick != nil, val("res"))
	}
	// in the Push's look nothing of this: a tap is a touch, as it was
	u.mu.Lock()
	u.look = lookPush
	u.mu.Unlock()
	tap(w, col(0), rowMid)
	if got := val("cut"); got != "Off" {
		t.Fatalf("a tap turned a switch over in the Push's look: %q", got)
	}
}

// A long list is scrolled: the wheel and the arrow keys move its rows, and the option it has is in view when it opens.
func TestALongListOpensAtItsOption(t *testing.T) {
	w, u, p := rowRig(t)
	u.mu.Lock()
	m := u.meta["live|seg"].Params["res"]
	m.Options = nil
	for i := 0; i < 100; i++ {
		m.Options = append(m.Options, "Wave "+strconv.Itoa(i+1))
	}
	u.vals[u.valKey(p, "res")] = "Wave 90"
	u.mu.Unlock()
	tap(w, cellX(1), rowMid)
	rowFrame(t, w)
	u.mu.Lock()
	pk := u.pick
	in := false
	for j := range pk.chips {
		if pk.first+j == 89 {
			in = true
		}
	}
	scroll := pk.scroll
	u.mu.Unlock()
	if !in {
		t.Fatalf("the option it has (90) is not in view when the list opens: rows from %d", scroll)
	}
	w.input(winEvent{E: "key", K: "ArrowUp", On: true, X: -1, Y: -1})
	w.input(winEvent{E: "wheel", X: 400, Y: 80, DY: -float64(winWheelPx) * 4})
	rowFrame(t, w)
	u.mu.Lock()
	moved := u.pick.scroll
	u.mu.Unlock()
	if moved >= scroll {
		t.Fatalf("the arrow and the wheel did not scroll the list up: %d -> %d", scroll, moved)
	}
}

// Every control of every page of every module of the pack, tapped in a window in the strip look, does what its
// element says and nothing else: a switch turns over, a list opens and a press on another of its options chooses it
// and closes it, a stepper's plus (or minus at its top) takes one step, a knob and a fact do nothing; no other control
// moves and the device's pages stay. A column a picture covers is not tapped into anything.
func TestWindowEveryElement(t *testing.T) {
	probes := cardShotProbes(t)
	initFaces()
	screenMu.Lock()
	screenResults = probes
	screenMu.Unlock()
	only := gripOnly()
	count := map[int]int{}
	rests := map[string]int{}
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
		for pass := 0; pass < len(cm.Banks)*2; pass++ {
			b := pass % len(cm.Banks)
			if b == 0 && pass > 0 {
				gripValues(vals, cm, v.Probe.Initial, id, 2) // (and once more with values at random)
			}
			reset := func() {
				u.mu.Lock()
				u.leaveSegments()
				u.closePick()
				u.mu.Unlock()
				u.setBank(b)
				g.put()
				rowFrame(t, w)
			}
			reset()
			u.mu.Lock()
			p, _, bk := u.currentBank()
			keys := append([]string(nil), u.encKeys(bk)...)
			panel := u.strip.panel
			u.mu.Unlock()
			for i, key := range keys {
				m := cm.Params[key]
				if i > 7 || key == "" || m == nil || m.Type == "file" {
					continue
				}
				reset()
				u.mu.Lock()
				if there, _ := u.strip.at(cellX(i), rowMid); there == "" && !panel { // its maker says it does nothing now ("-"): it is not in the row, and a tap finds nothing in its place
					u.mu.Unlock()
					tap(w, cellX(i), rowMid)
					u.mu.Lock()
					rests[id+" "+key]++
					if u.pick != nil {
						t.Errorf("%s: %s is not in the row, and a tap on its place opened its list", id, key)
					}
					u.mu.Unlock()
					continue
				}
				u.mu.Unlock()
				u.mu.Lock()
				all := map[string]string{}
				for k, x := range u.vals {
					all[k] = x
				}
				vk := u.valKey(p, key)
				before, known := u.vals[vk]
				u.mu.Unlock()
				kind := rowKindOf(m)
				x, y := cellX(i), rowMid
				if panel {
					x, y = float64(i*colW+colW/2), 120
				}
				if kind == rowStepper {
					x += 40
					if f := m.frac(before); f >= 1 {
						x -= 80
					}
				}
				tap(w, x, y)
				where := id + ", page " + cm.Banks[b].Name + ", " + key
				u.mu.Lock()
				after, pick, view := u.vals[vk], u.pick, u.view
				u.mu.Unlock()
				const shown = true
				switch {
				case view != "chain":
					t.Fatalf("%s: a tap left the device's pages (%q)", where, view)
				case !shown || kind == rowKnob || kind == rowFact || !known:
					if after != before || pick != nil {
						t.Errorf("%s: a tap on a %s did something (%q -> %q, list %v)", where, map[bool]string{true: "control drawn as such", false: "covered column"}[shown], before, after, pick != nil)
					}
				case kind == rowSwitch:
					if after == before {
						t.Errorf("%s: a tap on the switch did not turn it over (%q)", where, before)
					}
				case kind == rowStepper && !panel:
					if after == before {
						t.Errorf("%s: a tap on the stepper's end did not step it (%q)", where, before)
					}
				case kind == rowStepper:
				case kind == rowList:
					if pick == nil || pick.key != key {
						u.mu.Lock()
						_, _, now := u.currentBank()
						open, stands := "none", u.encKeys(now)
						if pick != nil {
							open = pick.key
						}
						u.mu.Unlock()
						t.Errorf("%s: a tap on the list did not open it (open: %s; the row: %v, was %v)", where, open, stands, keys)
						continue
					}
					rowFrame(t, w)
					u.mu.Lock()
					cur := optionOf(m, before, true)
					var at []int
					for j, r := range u.pick.chips {
						if u.pick.first+j != cur {
							at = []int{r.Min.X + 4, r.Min.Y + 4, u.pick.first + j}
							break
						}
					}
					u.mu.Unlock()
					if at == nil {
						t.Errorf("%s: the list shows no other option", where)
						continue
					}
					tap(w, float64(at[0]), float64(at[1]))
					u.mu.Lock()
					after, pick = u.vals[vk], u.pick
					u.mu.Unlock()
					if pick != nil || optionOf(m, after, true) != at[2] {
						t.Errorf("%s: option %d pressed: %q (%d), the list still open %v", where, at[2], after, optionOf(m, after, true), pick != nil)
					}
				}
				count[kind]++
				u.mu.Lock()
				for k, x := range u.vals {
					if k != vk && all[k] != x {
						t.Errorf("%s: a tap moved %s too: %q -> %q", where, k, all[k], x)
					}
				}
				u.mu.Unlock()
			}
		}
	}
	t.Logf("tapped: %d knobs, %d switches, %d lists, %d steppers, %d facts", count[rowKnob], count[rowSwitch], count[rowList], count[rowStepper], count[rowFact])
	t.Logf("not in the row as things stood: %v", rests)
	if only == nil && (count[rowSwitch] < 100 || count[rowList] < 100 || count[rowStepper] < 20) {
		t.Fatalf("too few of each element were tapped: %v", count)
	}
}

// An option whose name reads as a number with a sign is that option, not a position: Eucalypso's octave range
// ("+1", "-1", "+-1", "+2", "-2", "+-2") answered "+1" and Pung took it for the second option, on the Push too.
func TestAnOptionsOwnNameIsNotAPosition(t *testing.T) {
	m := &paramMeta{Type: "enum", Options: []string{"+1", "-1", "+-1", "+2", "-2", "+-2"}}
	for v, want := range map[string]int{"+1": 0, "-1": 1, "+-1": 2, "+2": 3, "2": 2, "0": 0, "5": 5} {
		if i, ok := m.enumIndex(v); !ok || i != want {
			t.Errorf("%q: option %d (%v), want %d", v, i, ok, want)
		}
	}
	if nv, ok := m.step("+1", 1, false); !ok || nv != "-1" {
		t.Errorf("a turn on from +1: %q, want -1", nv)
	}
}
