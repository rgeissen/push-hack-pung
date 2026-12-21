package main

import (
	"image"
	"math"
	"strings"
	"testing"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// How far Pung's own modulation takes a control from where it is set: a route one way adds its depth to that side,
// both ways to both, routes add up, the ends stay in the control's range, and a control without a route has none.
func TestPungsModulationRange(t *testing.T) {
	pm := newPungMod(&Slot{}, false)
	pm.conf.Store(&pmodConf{Routes: []pmodRoute{
		{Src: "p_lfo_a", Key: "synth:cut", Amount: 0.3},
		{Src: "p_lfo_b", Key: "synth:res", Amount: 0.25, Bipolar: true},
		{Src: "p_wheel", Key: "synth:res", Amount: -0.1},
		{Src: "p_press", Key: "synth:env", Amount: 0.9},
	}})
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
	for _, c := range []struct {
		key    string
		root   float64
		lo, hi float64
		ok     bool
	}{
		{"synth:cut", 0.5, 0.5, 0.8, true},
		{"synth:res", 0.5, 0.15, 0.75, true}, // both ways 0.25, and 0.1 more down
		{"synth:env", 0.5, 0.5, 1, true},     // (its end the control's)
		{"synth:vol", 0.5, 0, 0, false},
	} {
		lo, hi, ok := pm.rangeOf(c.key, c.root)
		if ok != c.ok || ok && (!near(lo, c.lo) || !near(hi, c.hi)) {
			t.Errorf("%s from %v: %v..%v (%v), want %v..%v (%v)", c.key, c.root, lo, hi, ok, c.lo, c.hi, c.ok)
		}
	}
	var none *pungMod
	if _, _, ok := none.rangeOf("synth:cut", 0.5); ok {
		t.Error("no modulation at all has a range")
	}
}

// framed: the recorded frame's steps, its groups' too
func framed(t *testing.T, u *surface) string {
	t.Helper()
	u.mu.Lock()
	defer u.mu.Unlock()
	u.dirty.Store(true)
	u.render(0)
	if u.lastOps == nil {
		t.Fatal("the frame was not recorded")
	}
	var b strings.Builder
	var walk func(g *opGroup)
	walk = func(g *opGroup) {
		b.Write(g.raw)
		for _, k := range g.kids {
			walk(k)
		}
	}
	walk(u.lastOps)
	return b.String()
}

// In the strip look a knob that Pung's own modulation reaches shows how far, in magenta outside it, on a page Pung
// draws and on a front panel's own row, where the cyan mark of where it is now is added too; the Push's look draws
// none of it (its frames stay as they were until the Push moves).
func TestNowAndRangeOnTheKnob(t *testing.T) {
	for _, page := range []string{"band", "plain"} {
		u := segView(t, segScreen)
		u.focused.Store(true)
		u.rec, u.look = true, lookStrip
		d := &device{c: &sclass{Class: &livedevice.Class{Name: "Seg"}, module: "seg"}, s: &Slot{}}
		pm := newPungMod(d.s, false)
		d.s.pm.Store(pm)
		u.mu.Lock()
		u.win, u.open = d, true
		for i, b := range u.meta["live|seg"].Banks {
			if b.Compartment == page {
				u.bank = i
			}
		}
		key := map[string]string{"band": "y", "plain": "x"}[page]
		u.mu.Unlock()
		strip0 := framed(t, u)
		pm.conf.Store(&pmodConf{Routes: []pmodRoute{{Src: "p_lfo_a", Key: d.c.component() + ":" + key, Amount: 0.25, Bipolar: true, Min: 0, Max: 1}}})
		strip1 := framed(t, u)
		if strip0 == strip1 {
			t.Errorf("%s: a route of Pung's own modulation changed nothing on the knob in the strip look", page)
		}
		u.mu.Lock()
		vals := u.ovValues(u.positions[u.pos], u.meta["live|seg"], []string{key})
		u.mu.Unlock()
		if e := vals[key]; !e.HasRange || math.Abs(e.RangeLo-0.25) > 1e-6 || math.Abs(e.RangeHi-0.75) > 1e-6 {
			t.Errorf("%s: a screen is told the range %+v, want 0.25..0.75", page, e)
		}
		u.mu.Lock()
		u.look = lookPush
		u.mu.Unlock()
		push1 := framed(t, u)
		pm.conf.Store(&pmodConf{})
		push0 := framed(t, u)
		if push0 != push1 {
			t.Errorf("%s: the Push's look drew Pung's range", page)
		}
	}
}

// A front panel's own ring gets the cyan mark of where the sound has the value now (the module's modulation, or
// Pung's: live_mod) and Pung's range, in the strip look and not in the Push's.
func TestAPanelsRingSaysWhereTheValueIsNow(t *testing.T) {
	u := segView(t, segScreen)
	set := u.ov.get(u.h.modulesDir, "seg")
	comp := set.compartment("plain")
	if comp == nil {
		t.Fatal("no plain panel")
	}
	draw := func(strip bool, e ovValue) string {
		img := image.NewNRGBA(image.Rect(0, 0, scrW, scrH))
		recBegin(img).strip = strip
		pl := placement{w: &ovWidget{keys: comp.screenKeys(), draw: comp.screen}, full: true,
			info: map[string]any{"$knobs": []string{"x"}}}
		if !set.render(img, pl, map[string]ovValue{"x": e}, "", slotColor(0)) {
			t.Fatal("the panel did not draw")
		}
		r := recEnd(img)
		var b strings.Builder
		var walk func(g *opGroup)
		walk = func(g *opGroup) {
			b.Write(g.raw)
			for _, k := range g.kids {
				walk(k)
			}
		}
		walk(r.seal())
		return b.String()
	}
	at := ovValue{Value: "0.3", Display: "30", Frac: 0.3, Known: true, Name: "x"}
	now := at
	now.Now, now.HasNow = 0.9, true
	ranged := at
	ranged.RangeLo, ranged.RangeHi, ranged.HasRange = 0.1, 0.5, true
	if draw(true, at) == draw(true, now) {
		t.Error("the panel's ring says nothing of where the value is now")
	}
	if draw(true, at) == draw(true, ranged) {
		t.Error("the panel's ring says nothing of how far Pung's modulation takes it")
	}
	if draw(false, at) != draw(false, now) || draw(false, at) != draw(false, ranged) {
		t.Error("the Push's look drew the panel's now or range")
	}
}
