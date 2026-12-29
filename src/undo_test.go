package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
	"github.com/federico-pepe/ableton-push-hack/core/push3"
)

// undoRig: a device over a chain that is a map: two levels, a choice, an action that changes everything, a state that is all of
// it, and routes of its own
func undoRig(t *testing.T) (*device, map[string]string) {
	t.Helper()
	vals := map[string]string{"cut": "50", "res": "10", "mode": "A", "route": "1"}
	routes := map[string]modRoute{}
	state := func() string {
		b, _ := json.Marshal([]any{vals["cut"], vals["res"], vals["mode"], routes})
		return string(b)
	}
	get, set, beside := chainGet, chainSet, chainGetBeside
	t.Cleanup(func() { chainGet, chainSet, chainGetBeside = get, set, beside })
	chainGet = func(_ int, k string) (string, bool) {
		switch k = strings.TrimPrefix(k, "synth:"); k {
		case "state":
			return state(), true
		case "undo_keys":
			return `{"skip":["route"]}`, true
		case "mod_map":
			rs := []modRoute{}
			for _, r := range routes {
				rs = append(rs, r)
			}
			b, _ := json.Marshal(map[string]any{"sources": []map[string]string{{"id": "lfo", "name": "LFO"}}, "dests": []string{"cut"}, "routes": rs})
			return string(b), true
		}
		v, ok := vals[k]
		return v, ok
	}
	chainSet = func(_ int, k, v string) {
		switch k = strings.TrimPrefix(k, "synth:"); k {
		case "state":
			var a []json.RawMessage
			json.Unmarshal([]byte(v), &a) //nolint:errcheck
			for i, q := range []string{"cut", "res", "mode"} {
				var s string
				json.Unmarshal(a[i], &s) //nolint:errcheck
				vals[q] = s
			}
			clear(routes)
			json.Unmarshal(a[3], &routes) //nolint:errcheck
		case "res":
			vals["res"] = v
			if v == "99" { // (a control that moves another)
				vals["cut"] = "1"
			}
		case "randomize":
			vals["cut"], vals["res"] = "77", "88"
		case "mod_set":
			var r modRoute
			json.Unmarshal([]byte(v), &r) //nolint:errcheck
			if r.Amount == 0 && !r.Keep {
				delete(routes, r.Src+">"+r.Dst)
			} else {
				routes[r.Src+">"+r.Dst] = r
			}
		default:
			vals[k] = v
		}
	}
	level := func(k, name string) *paramMeta { return &paramMeta{Key: k, Name: name, Type: "float", Max: 100} }
	c := &sclass{Class: &livedevice.Class{}, keyIdx: map[string]int{"synth:cut": 0, "synth:res": 1, "synth:mode": 2, "synth:route": 3}, module: "m",
		meta: []*paramMeta{level("cut", "Cutoff"), level("res", "Resonance"), {Key: "mode", Name: "Mode", Type: "enum", Options: []string{"A", "B"}}, level("route", "Route")}}
	d := &device{c: c, s: &Slot{}, norms: make([]atomic.Uint64, 4), reports: map[int]float64{}, resync: time.NewTimer(time.Hour)}
	return d, vals
}

func (d *device) turn(k, v string) { d.changing("synth:"+k, v); d.s.Set("synth:"+k, v) }

func (d *device) rest() { // a hand that paused: the next change is another gesture
	d.hist.mu.Lock()
	defer d.hist.mu.Unlock()
	if s := d.hist.last(); s != nil {
		s.at = time.Now().Add(-time.Minute)
	}
}

func TestAStepIsAGesture(t *testing.T) {
	d, vals := undoRig(t)
	for i := 51; i <= 80; i++ {
		d.turn("cut", fmt.Sprint(i))
	}
	d.rest()
	for i := 11; i < 30; i++ { // a point that moves two
		d.turn("res", fmt.Sprint(i))
		d.turn("cut", fmt.Sprint(90-i))
	}
	d.rest()
	d.turn("mode", "B")
	if v := d.hist.view(); v.Undo != "Mode" || v.Redo != "" || len(d.hist.undo) != 3 {
		t.Fatalf("%+v, %d steps, want 3", v, len(d.hist.undo))
	}
	want := func(what, cut, res, mode string) {
		t.Helper()
		if vals["cut"] != cut || vals["res"] != res || vals["mode"] != mode {
			t.Fatalf("%s: cut %s res %s mode %s, want %s %s %s", what, vals["cut"], vals["res"], vals["mode"], cut, res, mode)
		}
	}
	d.step(false)
	want("one back", "61", "29", "A")
	d.step(false)
	want("the point", "80", "10", "A")
	d.step(false)
	want("the first", "50", "10", "A")
	if d.step(false) != "" {
		t.Fatal("a step before the first")
	}
	d.step(true)
	d.step(true)
	want("forward twice", "61", "29", "A")
	d.rest()
	d.turn("cut", "5")
	if v := d.hist.view(); v.Redo != "" {
		t.Fatalf("a new change leaves a way forward: %+v", v)
	}
	d.rest()
	n := len(d.hist.undo)
	d.turn("route", "4") // only what is looked at
	d.turn("cut", "5")   // nothing new
	if len(d.hist.undo) != n {
		t.Fatal("looking, or setting what is set, was a step")
	}
}

func TestWhatNobodyKnowsGoesBackWhole(t *testing.T) {
	d, vals := undoRig(t)
	d.turn("randomize", "1")
	d.rest()
	d.turn("cut", "3")
	d.step(false)
	d.step(false)
	if vals["cut"] != "50" || vals["res"] != "10" {
		t.Fatalf("after the random patch was taken back: %v", vals)
	}
	d.step(true)
	if vals["cut"] != "77" || vals["res"] != "88" {
		t.Fatalf("and done again: %v", vals)
	}
	d.rest()
	n := len(d.hist.undo)
	d.turn("panic", "1") // (an action that changes nothing of the sound)
	s := d.hist.last()
	s.at = time.Now().Add(-time.Minute)
	d.looked(s)
	if len(d.hist.undo) != n {
		t.Fatal("an action that changed nothing is a step")
	}
}

func TestARouteGoesBack(t *testing.T) {
	d, _ := undoRig(t)
	route := func() *modRoute { return modMapOf(d.s, "synth").route("lfo", "cut") }
	on := true
	b, _ := json.Marshal(modRoute{Src: "lfo", Dst: "cut", Amount: 0.2, By: "wheel", On: &on})
	d.turn("mod_set", string(b))
	if v := d.hist.view(); v.Undo != "LFO to Cutoff" {
		t.Fatalf("called %q", v.Undo)
	}
	d.rest()
	d.turn("mod_set", `{"src":"lfo","dst":"cut","amount":0}`)
	d.step(false)
	if r := route(); r == nil || r.Amount != 0.2 || r.By != "wheel" {
		t.Fatalf("a route taken away came back as %+v", r)
	}
	d.step(false)
	if route() != nil {
		t.Fatal("before it was made there was none")
	}
	d.step(true)
	if r := route(); r == nil || r.Amount != 0.2 || r.By != "wheel" {
		t.Fatalf("made again: %+v", r)
	}
}

// Sounds heard in the list are no steps; the one kept is, with the name the device had.
func TestASoundIsOneStep(t *testing.T) {
	d, vals := undoRig(t)
	old := &soundRef{Source: "factory", Name: "Brass"}
	d.snd.current = old
	before, _ := d.s.Get("synth:state")
	was := d.soundNow()
	d.hist.browsing.Store(true)
	for i := 0; i < 5; i++ {
		d.turn("state", fmt.Sprintf(`["%d","1","A",{}]`, i))
		d.rest()
	}
	d.snd.current = &soundRef{Source: "factory", Name: "Bass"}
	d.soundKept(before, was)
	d.hist.browsing.Store(false)
	if len(d.hist.undo) != 1 || vals["cut"] != "4" {
		t.Fatalf("%d steps, cut %s", len(d.hist.undo), vals["cut"])
	}
	d.step(false)
	if vals["cut"] != "50" || d.snd.current != old {
		t.Fatalf("back: cut %s, the sound %+v", vals["cut"], d.snd.current)
	}
	d.step(true)
	if vals["cut"] != "4" || d.snd.current.Name != "Bass" {
		t.Fatalf("forward: cut %s, the sound %+v", vals["cut"], d.snd.current)
	}
}

// A control that moves another takes it back along.
func TestWhatMovedAlongGoesBackToo(t *testing.T) {
	d, vals := undoRig(t)
	d.turn("res", "99")
	if vals["cut"] != "1" {
		t.Fatal("the rig does not move cut along")
	}
	d.rest()
	d.turn("mode", "B")
	d.step(false)
	d.step(false)
	if vals["cut"] != "50" || vals["res"] != "10" {
		t.Fatalf("back: %v", vals)
	}
	d.step(true)
	if vals["cut"] != "1" || vals["res"] != "99" {
		t.Fatalf("forward: %v", vals)
	}
}

// The Push's Undo is Pung's while its view is up, and not Live's as well (one press would take back two things); Shift goes
// forward. Every other editing button stays Live's.
func TestThePushsUndoIsPungs(t *testing.T) {
	if isLiveButton(push3.CCUndo) {
		t.Fatal("Undo is Live's too")
	}
	for _, b := range []byte{push3.CCDelete, push3.CCDuplicate, push3.CCQuantize, push3.CCCapture} {
		if !isLiveButton(b) {
			t.Fatalf("button %d is not Live's any more", b)
		}
	}
	d, vals := undoRig(t)
	u := segView(t, handScreen)
	u.mu.Lock()
	u.win = d
	u.mu.Unlock()
	press := func(shift bool) {
		u.mu.Lock()
		u.shift = shift
		u.cc(push3.CCUndo, 127)
		u.cc(push3.CCUndo, 0)
		u.mu.Unlock()
	}
	says := func(what string) {
		t.Helper()
		eventually(t, "the view says "+what, func() bool { u.mu.Lock(); defer u.mu.Unlock(); return u.toast == what })
	}
	d.turn("cut", "70")
	d.rest()
	press(false)
	says("TAKEN BACK: CUTOFF")
	if vals["cut"] != "50" {
		t.Fatalf("cut is %s", vals["cut"])
	}
	press(true)
	says("DONE AGAIN: CUTOFF")
	press(false)
	says("TAKEN BACK: CUTOFF")
	press(false)
	says("NOTHING TO TAKE BACK IN PUNG")
}

// twoRig: an instrument whose controls are about the thing in hand (a layer), with buttons that do something to it, a switch
// while which playing changes it, and a setting its state does not carry
func twoRig(t *testing.T) (*device, map[string]string) {
	t.Helper()
	d, _ := undoRig(t)
	vals := map[string]string{"edit": "A", "A": "50", "B": "50", "x": "0", "y": "0", "fx": "Chorus", "rec": "Off", "notes": "", "keep": "0"}
	carried := []string{"A", "B", "x", "y", "fx", "notes"}
	chainGet = func(_ int, k string) (string, bool) {
		switch k = strings.TrimPrefix(k, "synth:"); k {
		case "state":
			b, _ := json.Marshal(vals)
			m := map[string]string{}
			json.Unmarshal(b, &m) //nolint:errcheck
			delete(m, "edit")
			delete(m, "rec")
			delete(m, "keep")
			b, _ = json.Marshal(m)
			return string(b), true
		case "undo_keys":
			return fmt.Sprintf(`{"skip":["look"],"state":["pt_","fx_","rec","keep"],"plain":["keep"],"sets":{"tap":"keep"},"whole":%v,"lasts":["rec"],"where":["edit"],"with":"smooth"}`, vals["edit"] == "Both"), true
		case "cut":
			if vals["edit"] == "B" {
				return vals["B"], true
			}
			return vals["A"], true
		case "pt_x", "pt_y":
			return vals[k[3:]], true
		case "fx_empty":
			return "0", true
		}
		v, ok := vals[k]
		return v, ok
	}
	chainSet = func(_ int, k, v string) {
		switch k = strings.TrimPrefix(k, "synth:"); k {
		case "smooth", "state":
			m := map[string]string{}
			json.Unmarshal([]byte(v), &m) //nolint:errcheck
			for _, q := range carried {
				vals[q] = m[q]
			}
		case "cut":
			if vals["edit"] != "B" {
				vals["A"] = v
			}
			if vals["edit"] != "A" {
				vals["B"] = v
			}
		case "pt_x", "pt_y":
			vals[k[3:]] = v
		case "fx_empty":
			vals["fx"] = "Empty"
		case "tap":
			vals["keep"] = "120"
		default:
			vals[k] = v
		}
	}
	level := func(k string) *paramMeta { return &paramMeta{Key: k, Name: k, Type: "float", Max: 100} }
	d.c.keyIdx, d.c.meta = map[string]int{}, nil
	for i, m := range []*paramMeta{level("cut"), level("pt_x"), level("pt_y"), {Key: "keep", Name: "MIDI Channel", Type: "int", Max: 16},
		{Key: "edit", Name: "Edit", Type: "enum", Options: []string{"A", "B", "Both"}},
		{Key: "fx_empty", Name: "This Place", Type: "enum", Options: []string{"Off", "On"}},
		{Key: "rec", Name: "Record", Type: "enum", Options: []string{"Off", "On"}}} {
		d.c.keyIdx["synth:"+m.Key] = i
		d.c.meta = append(d.c.meta, m)
	}
	d.norms = make([]atomic.Uint64, len(d.c.meta))
	return d, vals
}

func (d *device) lookedNow() { // the moment after an action has passed
	d.hist.mu.Lock()
	s := d.hist.last()
	if s != nil {
		s.at = time.Now().Add(-time.Minute)
	}
	d.hist.mu.Unlock()
	if s != nil {
		d.looked(s)
	}
}

// A button that does something is taken back by what it did, not by its own value (the owner's iPad, build 30: an effect
// emptied in a place did not come back).
func TestAButtonGoesBackByWhatItDid(t *testing.T) {
	d, vals := twoRig(t)
	d.turn("fx_empty", "1")
	d.lookedNow()
	if v := d.hist.view(); vals["fx"] != "Empty" || v.Undo != "This Place" {
		t.Fatalf("%v, %+v", vals, v)
	}
	if d.step(false); vals["fx"] != "Chorus" {
		t.Fatalf("the effect did not come back: %v", vals)
	}
	if d.step(true); vals["fx"] != "Empty" {
		t.Fatalf("and again: %v", vals)
	}
}

// A control of the layer in hand goes back in that layer, whichever is in hand by then; and the one of the other layer,
// turned a moment later, is a step of its own.
func TestAStepGoesBackWhereItWasMade(t *testing.T) {
	d, vals := twoRig(t)
	d.turn("cut", "70")
	d.turn("edit", "B")
	d.turn("cut", "20")
	d.turn("edit", "A")
	want := func(what, a, b, edit string) {
		t.Helper()
		if vals["A"] != a || vals["B"] != b || vals["edit"] != edit {
			t.Fatalf("%s: A %s B %s, %s in hand; want %s %s %s", what, vals["A"], vals["B"], vals["edit"], a, b, edit)
		}
	}
	if n := len(d.hist.undo); n != 2 {
		t.Fatalf("%d steps, want 2", n)
	}
	d.step(false)
	want("one back", "70", "50", "B")
	d.step(false)
	want("two back", "50", "50", "A")
	d.turn("edit", "B")
	d.step(true)
	want("forward", "70", "50", "A")
	d.step(true)
	want("forward twice", "70", "20", "B")
	d.rest()
	d.turn("edit", "Both") // one hand on both: each goes back to its own
	d.turn("cut", "90")
	d.step(false)
	want("both", "70", "20", "Both")
	d.step(true)
	want("both again", "90", "90", "Both")
}

func TestTheOtherLayersControlsAreNoPartOfAStep(t *testing.T) {
	d, vals := twoRig(t)
	vals["B"] = "10"
	d.turn("pt_x", "3")
	d.rest()
	d.turn("keep", "1") // (its look at the other controls is due, and the other layer is taken in hand)
	d.turn("edit", "B")
	d.lookedNow()
	d.step(false)
	if vals["A"] != "50" || vals["B"] != "10" || vals["keep"] != "0" {
		t.Fatalf("%v", vals)
	}
}

// A point drawn over a picture moves two controls that go back whole: one step for the whole way, not one for each value.
func TestAPointDrawnIsOneStep(t *testing.T) {
	d, vals := twoRig(t)
	for i := 1; i < 60; i++ {
		d.turn("pt_x", fmt.Sprint(i))
		d.turn("pt_y", fmt.Sprint(2*i))
	}
	if n := len(d.hist.undo); n != 1 {
		t.Fatalf("%d steps, want 1", n)
	}
	if d.step(false); vals["x"] != "0" || vals["y"] != "0" {
		t.Fatalf("%v", vals)
	}
	if d.step(true); vals["x"] != "59" || vals["y"] != "118" {
		t.Fatalf("%v", vals)
	}
}

// What is played into a pattern while it records goes back with the switch that began it; a recording nothing was played
// into is no step, and neither is an action that changed nothing, even with another change right behind it.
func TestARecordingGoesBack(t *testing.T) {
	d, vals := twoRig(t)
	d.turn("rec", "On")
	d.lookedNow()
	vals["notes"] = "C E G"
	d.rest()
	d.turn("rec", "Off")
	d.lookedNow()
	d.step(false)
	if vals["notes"] != "" {
		t.Fatalf("the notes recorded are still there: %v", vals)
	}
	if d.step(true); vals["notes"] != "C E G" {
		t.Fatalf("%v", vals)
	}
	d, vals = twoRig(t)
	d.turn("rec", "On")
	d.lookedNow()
	d.rest()
	d.turn("rec", "Off")
	d.rest()
	d.turn("cut", "60")
	if n := len(d.hist.undo); n != 1 {
		t.Fatalf("%d steps, want 1", n)
	}
	d.rest()
	d.turn("rec", "On") // pressed back before anything was played: the press is for what is behind it
	if took := d.step(false); took != "cut" || vals["A"] != "50" {
		t.Fatalf("took %q: %v", took, vals)
	}
}

// A setting the state does not carry goes back by its own value, though it is called like the controls that go back whole.
func TestASettingBesideTheStateGoesBack(t *testing.T) {
	d, vals := twoRig(t)
	d.turn("keep", "1")
	d.lookedNow()
	if d.step(false); vals["keep"] != "0" {
		t.Fatalf("%v", vals)
	}
}

// A button that sets another control: that one goes back (a tempo tapped).
func TestAButtonThatSetsAnotherControl(t *testing.T) {
	d, vals := twoRig(t)
	d.turn("tap", "1")
	d.turn("tap", "1")
	if len(d.hist.undo) != 1 || vals["keep"] != "120" {
		t.Fatalf("%d steps, %v", len(d.hist.undo), vals)
	}
	if d.step(false); vals["keep"] != "0" {
		t.Fatalf("%v", vals)
	}
	if d.step(true); vals["keep"] != "120" {
		t.Fatalf("%v", vals)
	}
}

// A knob drawn away and back is where it was: the press is for the step before it.
func TestAKnobBackWhereItWasIsNoStep(t *testing.T) {
	d, vals := twoRig(t)
	d.turn("pt_x", "7")
	d.rest()
	d.turn("cut", "80")
	d.turn("cut", "50")
	if took := d.step(false); took != "pt_x" || vals["x"] != "0" {
		t.Fatalf("took %q: %v", took, vals)
	}
}

// A route made with one hand on both layers goes back by the whole state: each layer had its own.
func TestARouteOnBothGoesBackWhole(t *testing.T) {
	d, vals := twoRig(t)
	d.turn("edit", "Both")
	d.changing("synth:mod_set", `{"src":"a","dst":"b","amount":0.5}`)
	vals["x"] = "routed"
	d.lookedNow()
	if len(d.hist.undo) != 1 {
		t.Fatalf("%d steps", len(d.hist.undo))
	}
	if d.step(false); vals["x"] != "0" {
		t.Fatalf("%v", vals)
	}
}
