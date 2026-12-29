package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func rackSays(r *rack) string {
	var out []string
	for _, c := range r.chains {
		s := fmt.Sprintf("%d:%s", c.ID, c.Name)
		for _, rd := range c.Devices {
			s += fmt.Sprintf(" %d.%s", rd.ID, rd.Module)
			if rd.Bypass {
				s += "(off)"
			}
		}
		out = append(out, s)
	}
	m := ""
	for _, rd := range r.master {
		m += fmt.Sprintf(" %d.%s", rd.ID, rd.Module)
	}
	return strings.Join(out, " | ") + " ||" + m
}

// Everything the Rack can be done to goes back to the shape before it, and forward to the one after, with the very same devices.
func TestTheRackGoesBackAndForward(t *testing.T) {
	r := testRack(t)
	r.clear()
	r.hist = rackHist{}
	yes, name, four, deep, one := true, "Low end", 4, -7.5, 0
	var ids struct{ a, b, fx int }
	do := []func(){
		func() { c, _ := r.addChain("braids"); ids.a = c.ID },
		func() { rd, _ := r.addDevice(ids.a, "freeverb", "audio_fx"); ids.fx = rd.ID },
		func() { r.addDevice(ids.a, "chorus", "audio_fx") }, //nolint:errcheck
		func() { r.moveDevice(ids.fx, 2) },                  //nolint:errcheck
		func() { r.setDevice(ids.fx, &yes) },                //nolint:errcheck
		func() { c, _ := r.duplicateChain(ids.a); ids.b = c.ID },
		func() { r.setChain(ids.b, rackChainSet{Name: &name}) },    //nolint:errcheck
		func() { r.setChain(ids.b, rackChainSet{Channel: &four}) }, //nolint:errcheck
		func() { r.setChain(ids.b, rackChainSet{GainDB: &deep}) },  //nolint:errcheck
		func() { r.setChain(ids.b, rackChainSet{Mute: &yes}) },     //nolint:errcheck
		func() { r.setChain(ids.b, rackChainSet{To: &one}) },       //nolint:errcheck
		func() { r.addDevice(0, "limit", "audio_fx") },             //nolint:errcheck
		func() { r.setChain(0, rackChainSet{GainDB: &deep}) },      //nolint:errcheck
		func() { r.setTempo(97) },
		func() { r.removeDevice(ids.fx) }, //nolint:errcheck
		func() { r.removeChain(ids.a) },   //nolint:errcheck
		func() { r.clear() },
	}
	var was []*rackShape
	for i, f := range do {
		was = append(was, r.shapeLocked())
		f()
		if n := len(r.hist.undo); n != i+1 {
			t.Fatalf("after change %d there are %d steps (%s)", i, n, rackSays(r))
		}
	}
	end := r.shapeLocked()
	for i := len(do) - 1; i >= 0; i-- {
		label := r.step(false)
		if !r.shapeLocked().same(was[i]) {
			t.Fatalf("%q taken back: %s", label, rackSays(r))
		}
	}
	if r.step(false) != "" {
		t.Fatal("a step before the first")
	}
	for range do {
		r.step(true)
	}
	if !r.shapeLocked().same(end) || r.step(true) != "" {
		t.Fatalf("all of it again: %s", rackSays(r))
	}
}

func TestAFaderIsOneStepAndNothingIsNone(t *testing.T) {
	r := testRack(t)
	a, _ := r.addChain("")
	b, _ := r.addChain("")
	r.hist = rackHist{}
	set := func(id int, db float64) { r.setChain(id, rackChainSet{GainDB: &db}) } //nolint:errcheck
	for i := 1; i < 30; i++ {
		set(a.ID, -float64(i))
	}
	if len(r.hist.undo) != 1 || r.hist.undo[0].label != "Level of "+a.Name {
		t.Fatalf("a fader drawn: %d steps", len(r.hist.undo))
	}
	set(a.ID, -29) // where it is
	set(b.ID, -3)  // another chain's
	if len(r.hist.undo) != 2 {
		t.Fatalf("%d steps, want 2", len(r.hist.undo))
	}
	r.hist.undo[1].made = time.Now().Add(-time.Minute)
	set(b.ID, -4)
	if len(r.hist.undo) != 3 {
		t.Fatal("a fader taken up again later is a step of its own")
	}
	r.step(false)
	r.step(false)
	r.step(false)
	if r.chainByID(a.ID).GainDB != 0 || r.chainByID(b.ID).GainDB != 0 {
		t.Fatal("the levels are not back")
	}
}

// A key names neither the rack nor a device: it takes back the last thing done, wherever.
func TestTheLastThingDoneWherever(t *testing.T) {
	d, vals := undoRig(t)
	r := testRack(t)
	c, _ := r.addChain("")
	c.Devices = []*rackDevice{{ID: 90, Module: "m", Kind: "instrument", d: d}}
	r.hist = rackHist{}
	name := "Lead"
	r.setChain(c.ID, rackChainSet{Name: &name}) //nolint:errcheck
	time.Sleep(3 * time.Millisecond)
	d.turn("cut", "70")
	time.Sleep(3 * time.Millisecond)
	yes := true
	r.setChain(c.ID, rackChainSet{Mute: &yes}) //nolint:errcheck
	got := []string{r.stepLast(false), r.stepLast(false), r.stepLast(false), r.stepLast(false)}
	if want := []string{"Mute Lead", "Cutoff", "Rename Chain 1", ""}; strings.Join(got, ",") != strings.Join(want, ",") || vals["cut"] != "50" {
		t.Fatalf("taken back %q, want %q", got, want)
	}
	time.Sleep(2 * time.Millisecond)
	if a, b := r.stepLast(true), r.stepLast(true); a != "Rename Chain 1" || b != "Cutoff" || vals["cut"] != "70" {
		t.Fatalf("again: %q %q, cut %s", a, b, vals["cut"])
	}
}
