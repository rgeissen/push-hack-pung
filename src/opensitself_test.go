package main

import (
	"testing"
	"time"
)

// An instrument whose picture has the display to itself (a front panel, cards, a maker's band) is open once it is loaded: the rows are over
// it for a moment and then gone. Only front panels opened, so the track's devices stood over the top of every instrument in cards
// for good (the owner, on a Push, 2026-12-30). A page Pung draws itself stays at the track's level, where nothing is covered. Left by its
// button it stays left, until another device is selected.
func TestAPictureIsOpenOnceItsInstrumentIsLoaded(t *testing.T) {
	n := map[string]int{}
	hwRigs(t, func(id string, g *galleryRig) {
		u := g.u
		u.leaveSegments()
		u.open, u.autoOpen, u.rowsUntil = false, true, time.Time{} // as enterSelection leaves it
		// a view's first frame puts the look on, after the device is read, and made its state anew: on a Push nothing opened
		u.hw = hwUI{}
		u.refreshLive()
		if u.hwSync(); !u.hw.on {
			t.Fatal("the test's view is not in the new look")
		}
		g.put()
		u.render(-12)
		p, cm, b := u.currentBank()
		if cm == nil || b == nil {
			return
		}
		comp := u.ov.get(u.h.modulesDir, p.Module).compartment(b.Compartment)
		kind := "pung's"
		switch {
		case comp != nil && comp.cards:
			kind = "cards"
		case comp != nil && comp.takeover:
			kind = "panel"
		case comp != nil:
			if f, _ := comp.pageScreen(b.Page); f != nil {
				kind = "band"
			}
		}
		n[kind]++
		if want := kind != "pung's"; want && !u.open {
			t.Errorf("%s (%s): loaded, and the rows stay over its picture", id, kind)
		} else if want {
			u.top(0)
			g.put()
			u.render(-12)
			u.refreshLive()
			u.render(-12)
			if u.open {
				t.Errorf("%s (%s): left by its button, and it opened again", id, kind)
			}
		}
	})
	t.Logf("%v", n)
	if n["cards"] == 0 || n["panel"] == 0 {
		t.Errorf("no instrument in cards, or none with a panel: %v", n)
	}
}
