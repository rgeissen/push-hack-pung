package main

import (
	"encoding/json"
	"image"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

const handScreen = `
push.compartment({ id: "band", label: "Band", keys: ["cut", "res", "env", "vol", "x", "arm:lfo2", "goto:hand"] });
`

// handRig: a strip of a device whose map is kept (nothing behind it is asked), what it says to the module caught
func handRig(t *testing.T) (*winView, *surface, chan assignWrite) {
	t.Helper()
	u := segView(t, handScreen)
	u.focused.Store(true)
	u.rec, u.look = true, lookStrip
	w := &winView{u: u, done: make(chan struct{}), subs: map[*winSub]bool{}, dragEnc: -1, hostOpen: map[string]int{}}
	u.sink = w.publish
	m := parseModMap(`{"sources":[{"id":"lfo2","name":"LFO 2"},{"id":"vel","name":"Velocity"}],"dests":["cut","res"],"full":true,
		"routes":[{"src":"vel","dst":"res","amount":0.3,"all":false,"on":true}],"hand":{"src":"vel","dst":"res","amount":0.3}}`)
	ch := make(chan assignWrite, 256)
	u.mu.Lock()
	cm := u.meta["live|seg"]
	cm.Params["env"].Type, cm.Params["env"].Options = "enum", []string{"A", "B", "C"}
	u.asg.m, u.asg.readAt, u.asg.writes = m, time.Now().Add(time.Hour), ch
	u.win = &device{c: &sclass{Class: &livedevice.Class{}}}
	u.mu.Unlock()
	return w, u, ch
}

func said(t *testing.T, ch chan assignWrite) (out []modRoute) {
	t.Helper()
	for {
		select {
		case a := <-ch:
			var r modRoute
			if !strings.HasSuffix(a.key, ":mod_set") || json.Unmarshal([]byte(a.value), &r) != nil {
				t.Fatalf("said %q %q", a.key, a.value)
			}
			out = append(out, r)
		default:
			return out
		}
	}
}

// With a source in the hand a turn of a control is how far the source moves it; the control stays. What the source cannot
// reach is turned as ever, and nothing is left of a route let go of at nothing.
func TestASourceInTheHand(t *testing.T) {
	_, u, ch := handRig(t)
	u.mu.Lock()
	defer u.mu.Unlock()
	p, _, _ := u.currentBank()
	was := u.vals[u.valKey(p, "cut")]
	if u.handTurn(0, 5) {
		t.Fatal("no source in the hand, and a turn was a depth")
	}
	u.win.inHand.Store(&modHand{Src: "lfo2", Name: "LFO 2", at: time.Now()})
	for i := 0; i < 4; i++ {
		if !u.handTurn(0, 5) {
			t.Fatal("a turn of a control the source reaches was not a depth")
		}
	}
	if q := said(t, ch); len(q) != 4 || q[3].Src != "lfo2" || q[3].Dst != "cut" || math.Abs(q[3].Amount-0.2) > 1e-9 {
		t.Fatalf("said: %+v", q)
	}
	if u.vals[u.valKey(p, "cut")] != was {
		t.Fatalf("the control itself went from %q to %q", was, u.vals[u.valKey(p, "cut")])
	}
	if h := u.win.hand(); h.Dst != "cut" || h.Routes != 1 || h.Amount != 0.2 {
		t.Fatalf("the hand: %+v", h)
	}
	if u.handTurn(2, 1) || u.handTurn(3, 1) || len(said(t, ch)) > 0 {
		t.Fatal("a list, or a control the source cannot reach, took a depth")
	}
	u.shift = true
	u.handTurn(0, 1)
	u.shift = false
	if q := said(t, ch); len(q) != 1 || math.Abs(q[0].Amount-0.203) > 0.0011 {
		t.Fatalf("Shift is a quarter: %+v", q)
	}
	u.handTurn(0, -21) // back through nothing: the route is kept while it is held, and gone when let go of there
	u.handSet(u.win.hand(), u.meta["live|seg"], "cut", 0, true)
	if q := said(t, ch); len(q) == 0 || q[len(q)-1].Amount != 0 || !q[len(q)-1].Keep {
		t.Fatalf("on its way through nothing: %+v", q)
	}
	if u.asg.m.route("lfo2", "cut") == nil {
		t.Fatal("the route went while it was held")
	}
	u.handLetGo()
	if q := said(t, ch); len(q) != 1 || q[0].Amount != 0 || q[0].Keep || u.asg.m.route("lfo2", "cut") != nil {
		t.Fatalf("let go of at nothing: %+v", q)
	}
	u.handTurn(1, 9)
	said(t, ch)
	u.resetParam(1)
	if q := said(t, ch); len(q) != 1 || q[0].Dst != "res" || q[0].Amount != 0 || u.asg.m.route("vel", "res") == nil {
		t.Fatalf("a double click takes this source's route and no other's: %+v", q)
	}
	h := *u.win.hand()
	h.at = time.Now().Add(-2 * handRest)
	u.win.inHand.Store(&h)
	if u.win.hand() != nil || u.handTurn(0, 1) {
		t.Fatal("a source forgotten in the hand still takes the turns")
	}
}

// The cells that are no control stand on a strip, and on a Push in the new look (pushcells_test.go): in the earlier look a page has the
// eight it can turn.
func TestCellsAreAStripsAlone(t *testing.T) {
	_, u, _ := handRig(t)
	u.mu.Lock()
	p, cm, _ := u.currentBank()
	set := u.ov.get(u.h.modulesDir, p.Module)
	base := *cm
	keys := func(cells bool) string {
		return strings.Join(withCells(&base, set.compartments, set.unused, cells).Banks[0].Keys, " ")
	}
	push, strip := keys(false), keys(true)
	u.mu.Unlock()
	if strings.Contains(push, ":") || !strings.Contains(strip, "arm:lfo2 goto:hand") {
		t.Fatalf("the Push has %q, a strip %q", push, strip)
	}
}

// What an instrument says of a control's reach and its voices, in parts of the control's range
func TestHowFarAControlIsMoved(t *testing.T) {
	q := parseModLive(`{"cut":[20,80,50,64],"bad":[1]}`)
	if len(q) != 1 {
		t.Fatalf("read: %v", q)
	}
	lo, hi, vs := reachIn(&paramMeta{Type: "float", Min: 0, Max: 200}, q["cut"])
	if lo != 0.1 || hi != 0.4 || len(vs) != 2 || vs[0] != 0.25 || vs[1] != 0.32 {
		t.Fatalf("%v %v %v", lo, hi, vs)
	}
	if parseModLive("nothing") != nil {
		t.Fatal("something read from nothing")
	}
	for a, want := range map[float64]string{0.2: "+20", -0.3: "-30", 0.005: "+0.5", 0: "+0"} {
		if got := handText(a); got != want {
			t.Errorf("%v is said %q, want %q", a, got, want)
		}
	}
}

// An LFO's playhead held in a picture: the module is told every place, round and round, and that it was let go; what the
// LFO moves is marked meanwhile.
func TestAPlayheadIsHeld(t *testing.T) {
	w, u, ch := handRig(t)
	u.mu.Lock()
	gr := &winGrab{g: picGrip{Hold: "lfo2_hand", Src: "vel", SX: 0.01, Turns: 2, At: 0.9}, ax: 0.9, fx: 0.9, col: -1}
	w.grab = gr
	u.scrubTo(gr)
	if sc := u.scrubOf(); sc == nil || sc.Src != "vel" || u.asg.m.route(sc.Src, "res") == nil {
		t.Errorf("what it moves is not marked: %+v", sc)
	}
	u.mu.Unlock()
	for _, x := range []float64{20, 500, -500} {
		w.grabMove(winEvent{X: x})
	}
	w.grabEnd()
	var at []string
	for len(ch) > 0 {
		a := <-ch
		if a.key != "synth:lfo2_hand" {
			t.Fatalf("said to %s", a.key)
		}
		at = append(at, a.value)
	}
	if got := strings.Join(at, " "); got != "0.9000 0.1000 0.9999 0.0000 " {
		t.Fatalf("said %q", got)
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.scrubOf() != nil || u.held != nil || u.ptrHeld != nil {
		t.Fatal("let go, and something is still held")
	}
}

// A playhead's place keeps its scale on its way from the picture to the pointer (it holds no control, and lost it once).
func TestAPlayheadsPlaceKeepsItsScale(t *testing.T) {
	img := newFrame()
	recBegin(img).strip = true
	grip(img, picGrip{X: 50, Y: 30, Zone: image.Rect(40, 10, 60, 50), Hold: "lfo2_hand", SX: 0.01, Turns: 2})
	_, u, _ := handRig(t)
	gs := u.usableGrips(recOf(img).grips)
	recEnd(img)
	if len(gs) != 1 || gs[0].Hold != "lfo2_hand" || gs[0].SX != 0.01 {
		t.Fatalf("the place: %+v", gs)
	}
}

// A counted number is a stepper however far it goes; without the word a long one is a knob
func TestACountedNumberIsAStepper(t *testing.T) {
	m := &paramMeta{Type: "int", Min: 1, Max: 16, Step: 1}
	if rowKindOf(m) != rowKnob {
		t.Fatal("sixteen values without the word: a knob")
	}
	if m.Stepper = true; rowKindOf(m) != rowStepper {
		t.Fatal("with it: a stepper")
	}
	if !cellKey("do:trim_shuffle|Shuffle") {
		t.Fatal("a button is a cell of its own")
	}
}
