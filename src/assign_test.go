package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/push3"
)

// The module's modulation map: what a route may reach, a route's depth, a
// change the screen makes before the module answers.
func TestModMap(t *testing.T) {
	m := parseModMap(`{"sources":[{"id":"lfo_1","name":"LFO 1"},{"id":"env_2","name":"Env 2"}],
	  "dests":["cut","res"],"routes":[{"src":"lfo_1","dst":"cut","amount":0.5}]}`)
	if m == nil || !m.can("cut") || m.can("type") || m.amount("lfo_1", "cut") != 0.5 || m.amount("env_2", "cut") != 0 {
		t.Fatalf("got %+v", m)
	}
	m.set("env_2", "cut", -0.25)
	m.set("lfo_1", "cut", 0)
	if m.amount("env_2", "cut") != -0.25 || m.amount("lfo_1", "cut") != 0 || len(m.Routes) != 1 {
		t.Fatalf("after set: %+v", m.Routes)
	}
	if m.sourceName("env_2") != "Env 2" || m.sourceName("x") != "x" {
		t.Fatal("names")
	}
	// no dests: every knob
	if a := parseModMap(`{"sources":[{"id":"a","name":"A"}]}`); a == nil || !a.can("anything") {
		t.Fatal("a map without dests reaches every knob")
	}
	// no sources: no map (the nudge keeps its old meaning)
	if parseModMap(`{"sources":[]}`) != nil || parseModMap(`nonsense`) != nil {
		t.Fatal("an empty or broken map is none")
	}
}

// More than eight sources: seven to a page, the eighth button turns it, and
// the pages come round.
func TestAssignSourcePages(t *testing.T) {
	var src []string
	for i := 1; i <= 16; i++ {
		src = append(src, fmt.Sprintf(`{"id":"s%d","name":"S%d"}`, i, i))
	}
	u := &surface{}
	u.asg.m = parseModMap(`{"sources":[` + strings.Join(src, ",") + `]}`)
	ids, more := u.assignSlots()
	if !more || len(ids) != 7 || ids[0] != "s1" {
		t.Fatalf("page 1: %v %v", ids, more)
	}
	u.assignBottom(7)
	if ids, _ = u.assignSlots(); ids[0] != "s8" {
		t.Fatalf("page 2: %v", ids)
	}
	u.assignBottom(2)
	if u.asg.src != "s10" {
		t.Fatalf("chosen: %s", u.asg.src)
	}
	u.assignBottom(7)
	u.assignBottom(7) // past the last page: the first again
	if ids, _ = u.assignSlots(); ids[0] != "s1" {
		t.Fatalf("round: %v", ids)
	}
	// eight or fewer: no page turn, all eight buttons sources
	u.asg = assignState{m: parseModMap(`{"sources":[` + strings.Join(src[:8], ",") + `]}`)}
	if ids, more = u.assignSlots(); more || len(ids) != 8 {
		t.Fatalf("eight: %v %v", ids, more)
	}
}

// A route found by its source and destination, with its polarity (the flip
// itself, assignFlip, is checked on the Push: it needs a segment shown).
func TestModRoute(t *testing.T) {
	yes, no := true, false
	u := &surface{touched: -1}
	u.asg.m = parseModMap(`{"sources":[{"id":"lfo_1","name":"LFO 1"}]}`)
	u.asg.m.Routes = []modRoute{{Src: "lfo_1", Dst: "a", Amount: 0.2, Bipolar: &yes}, {Src: "lfo_1", Dst: "b", Amount: 0.3, Bipolar: &yes},
		{Src: "lfo_1", Dst: "z", Amount: 0.3, Bipolar: &no}}
	if r := u.asg.m.route("lfo_1", "b"); r == nil || !*r.Bipolar {
		t.Fatal("route b")
	}
	if r := u.asg.m.route("lfo_1", "z"); r == nil || *r.Bipolar || u.asg.m.route("env_2", "a") != nil {
		t.Fatal("route z, or a route that is not there")
	}
}

// MORE: what a route may reach, by the module's pages, eight to a page, a
// control once, switches and what the map cannot reach left out. ROUTES:
// the chosen source's routes, or every source's.
func TestAssignMoreAndRoutes(t *testing.T) {
	cm := &compMeta{Params: map[string]*paramMeta{}}
	var many []string
	for i := 0; i < 10; i++ {
		k := fmt.Sprintf("lfo_%d", i)
		many = append(many, k)
		cm.Params[k] = &paramMeta{Key: k, Name: k, Type: "float", Max: 1}
	}
	for _, k := range []string{"cut", "res"} {
		cm.Params[k] = &paramMeta{Key: k, Name: k, Type: "float", Max: 1}
	}
	cm.Params["mode"] = &paramMeta{Key: "mode", Type: "enum", Options: []string{"a", "b"}}
	cm.Banks = []bank{{Name: "Filter", Keys: []string{"cut", "res", "mode", "fixed"}}, {Name: "LFOs", Keys: many}, {Name: "Again", Keys: []string{"cut"}}}
	cm.Params["fixed"] = &paramMeta{Key: "fixed", Type: "float", Max: 1}
	m := parseModMap(`{"sources":[{"id":"lfo_1","name":"LFO 1"},{"id":"env_2","name":"Env 2"}],
	  "dests":["cut","res","lfo_0","lfo_1","lfo_2","lfo_3","lfo_4","lfo_5","lfo_6","lfo_7","lfo_8","lfo_9"],
	  "routes":[{"src":"lfo_1","dst":"cut","amount":0.2},{"src":"env_2","dst":"res","amount":0.3}]}`)
	u := &surface{touched: -1}
	pages := u.morePages(cm, m)
	if len(pages) != 3 || pages[0].name != "Filter" || strings.Join(pages[0].keys, ",") != "cut,res" ||
		pages[1].name != "LFOs" || len(pages[1].keys) != 8 || pages[2].name != "LFOs 2" || len(pages[2].keys) != 2 {
		t.Fatalf("pages: %+v", pages)
	}
	u.asg.src = "lfo_1"
	if rs := u.routesOf(m); len(rs) != 1 || rs[0].Dst != "cut" {
		t.Fatalf("lfo_1's routes: %+v", rs)
	}
	u.asg.all = true
	if rs := u.routesOf(m); len(rs) != 2 {
		t.Fatalf("every route: %+v", rs)
	}
}

// A source with a list of its own reaches only those controls (the Nord's
// fixed routes); one without reaches the map's.
func TestModMapSourceDests(t *testing.T) {
	m := parseModMap(`{"sources":[{"id":"lfo2","name":"LFO 2","dests":["cutoff"]},{"id":"lfo1","name":"LFO 1"}],"dests":["cutoff","pw"]}`)
	if !m.canFrom("lfo2", "cutoff") || m.canFrom("lfo2", "pw") || !m.canFrom("lfo1", "pw") || m.canFrom("lfo1", "res") {
		t.Fatal("per-source destinations")
	}
}

// A segment's assign list puts its destinations on the encoders in place of
// its keys; MORE starts with the panel's assign_pages and ends with the
// knobless destinations no segment placed.
func TestAssignSegmentListsAndKnobless(t *testing.T) {
	cm := &compMeta{Params: map[string]*paramMeta{}}
	for _, k := range []string{"o1_semi", "o1_pw", "f2_cut", "lfo_rate", "cut"} {
		cm.Params[k] = &paramMeta{Key: k, Name: k, Type: "float", Max: 1}
	}
	cm.Params["o1_shape"] = &paramMeta{Key: "o1_shape", Type: "enum", Options: []string{"a", "b"}}
	cm.Banks = []bank{{Name: "Osc", Keys: []string{"o1_shape", "o1_semi", "o1_pw"}}, {Name: "Filter", Keys: []string{"cut", "f2_cut"}}, {Name: "LFO", Keys: []string{"lfo_rate"}}}
	m := parseModMap(`{"sources":[{"id":"s1","name":"LFO 1"}],"dests":["o1_semi","o1_pw","cut","f2_cut","lfo_rate","pitch","lfo1_level"],
	  "names":{"pitch":"Pitch","lfo1_level":"LFO 1 Level"}}`)
	if !m.knobless(cm, "pitch") || m.knobless(cm, "o1_semi") || !assignable(cm, m, "pitch") || assignable(cm, m, "o1_shape") {
		t.Fatal("knobless destinations")
	}
	c := &ovCompartment{
		segments:    []*ovSegment{{id: "osc", keys: []string{"o1_shape", "o1_semi"}, assign: []string{"pitch", "o1_semi", "o1_pw"}}, {id: "flt", keys: []string{"cut"}}},
		assignPages: []assignPage{{"Filter 2", []string{"f2_cut", "cut"}}},
	}
	pages := morePagesOf(c, cm, m, "s1")
	var got []string
	for _, p := range pages {
		got = append(got, p.name+":"+strings.Join(p.keys, ","))
	}
	if strings.Join(got, " ") != "Filter 2:f2_cut LFO:lfo_rate Global:lfo1_level" {
		t.Fatalf("MORE: %v", got)
	}
}

// A notice about one of ASSIGN's columns goes with them: another view, page,
// source or segment drops it for good; any other notice keeps its time.
func TestAssignNoticeGoesWithItsColumns(t *testing.T) {
	u := &surface{}
	u.asg.on, u.asg.src, u.segComp, u.segID = true, "p_lfo_a", "panel", "filter"
	u.sayOnCols("4-POLE IS A CHOICE, NOT A LEVEL")
	if !u.toastShown(time.Second) {
		t.Fatal("the notice is up over its columns")
	}
	u.asg.view = asMore
	if u.toastShown(time.Second) {
		t.Fatal("MORE: the notice about the segment's column is gone")
	}
	u.asg.view = ""
	if u.toastShown(time.Second) {
		t.Fatal("back on the segment: the old notice stays gone")
	}
	u.say("SAVED")
	u.asg.src = "p_lfo_b"
	if !u.toastShown(time.Second) {
		t.Fatal("a notice about nothing on the screen keeps its time")
	}
}

// Every module reaches Pung's modulation the same way: one nudge right
// below its eight controls. On a panel that is a segment; on a page of a
// module without segments it is the page itself. The same screen, the same
// buttons, the same way out.
func TestAssignFromAnyPage(t *testing.T) {
	u := segView(t, segScreen)
	u.focused.Store(true)
	_, cm, _ := u.currentBank()
	theMap := func() *modMap {
		m := &modMap{Dests: []string{}, dests: map[string]bool{}}
		m.Sources = append(m.Sources, pmodSources...)
		return m
	}
	arm := func() {
		u.asg = assignState{m: theMap(), readAt: time.Now().Add(time.Hour), pm: newPungMod(&Slot{}, false)}
	}
	bankOf := func(comp string) int {
		for i, b := range cm.Banks {
			if b.Compartment == comp {
				return i
			}
		}
		t.Fatalf("no page of %s", comp)
		return -1
	}
	lit := func(cc byte) uint8 { u.paintLEDs(); return u.leds[uint16(cc)] }

	// a panel with segments: the nudge goes into a segment first, never
	// straight into ASSIGN from the overview
	arm()
	press(u, push3.CCJogClickRight)
	if u.asg.on || u.segMode != segSegment || u.segID != "osc" {
		t.Fatalf("on a panel of segments the nudge enters a segment: assign %v, mode %q, segment %q", u.asg.on, u.segMode, u.segID)
	}
	press(u, push3.CCJogClickRight)
	if !u.assignActive() || u.asg.onPage {
		t.Fatalf("in a segment the next nudge opens ASSIGN on it: on %v, from a page %v", u.asg.on, u.asg.onPage)
	}
	if home, keys, _ := u.assignHome(); home != "Osc" || strings.Join(keys, ",") != "osc_wave,osc_tune,,osc_mix" {
		t.Fatalf("ASSIGN in a segment is on %q %v", home, keys)
	}
	// the lights are ASSIGN's: the views over upper 2-4, EXIT, the four sources below
	if lit(upper(1)) != ledChosen || lit(upper(2)) == 0 || lit(upper(2)) == ledChosen || lit(upper(segmentsButton)) != ledChosen ||
		lit(lower(0)) != ledChosen || lit(lower(3)) == 0 || lit(lower(4)) != 0 {
		t.Fatalf("ASSIGN's lights in a segment: upper %d %d %d, lower %d %d %d", lit(upper(1)), lit(upper(2)), lit(upper(segmentsButton)), lit(lower(0)), lit(lower(3)), lit(lower(4)))
	}
	press(u, push3.CCJogClickLeft)
	press(u, push3.CCJogClickLeft)
	if u.asg.on || u.segMode != "" || !u.open {
		t.Fatalf("two nudges left: back on the overview (assign %v, mode %q, open %v)", u.asg.on, u.segMode, u.open)
	}

	// a page with no segments (a band's page, and a front panel without
	// segments): the same nudge opens the same screen on the page's controls
	for _, comp := range []string{"band", "plain"} {
		u.setBank(bankOf(comp))
		arm()
		press(u, push3.CCJogClickRight)
		if !u.assignActive() || !u.asg.onPage || u.asg.src != "p_lfo_a" {
			t.Fatalf("%s: the nudge did not open ASSIGN on the page (on %v, from a page %v, source %q)", comp, u.asg.on, u.asg.onPage, u.asg.src)
		}
		_, cmNow, b := u.currentBank()
		home, keys, _ := u.assignHome()
		if home != b.Name || strings.Join(keys, ",") != strings.Join(b.Keys, ",") {
			t.Fatalf("%s: ASSIGN is on %q %v, the page is %q %v", comp, home, keys, b.Name, b.Keys)
		}
		cols, title := u.assignCols(cmNow, u.readModMap(false))
		if title != b.Name || len(cols) != len(b.Keys) || cols[0].key != b.Keys[0] || cols[0].src != "p_lfo_a" {
			t.Fatalf("%s: the encoders are on %v under %q", comp, cols, title)
		}
		// the screen is ASSIGN's own, with the page's name where a segment's stands
		img := u.render(0)
		if img == nil {
			t.Fatalf("%s: no picture", comp)
		}
		// the same buttons: a source below, MORE above, the same lights
		press(u, lower(1))
		if u.asg.src != "p_lfo_b" || lit(lower(1)) != ledChosen || lit(lower(0)) == ledChosen {
			t.Fatalf("%s: lower 2 chooses LFO B (source %q)", comp, u.asg.src)
		}
		press(u, upper(2))
		if u.asg.view != asMore || lit(upper(2)) != ledChosen {
			t.Fatalf("%s: upper 3 is MORE (view %q)", comp, u.asg.view)
		}
		// MORE offers what the page does not: never the page's own controls again
		for _, pg := range u.morePages(cmNow, u.readModMap(false)) {
			for _, k := range pg.keys {
				if k == b.Keys[0] {
					t.Fatalf("%s: MORE repeats the page's own %s", comp, k)
				}
			}
		}
		press(u, upper(1))
		// EXIT (upper 7) and a nudge left both go back to the page, the device still open
		press(u, upper(segmentsButton))
		if u.asg.on || !u.open || u.bank != bankOf(comp) {
			t.Fatalf("%s: EXIT leaves ASSIGN for the page (assign %v, open %v, page %d)", comp, u.asg.on, u.open, u.bank)
		}
		press(u, push3.CCJogClickRight)
		press(u, push3.CCJogClickLeft)
		if u.asg.on || !u.open {
			t.Fatalf("%s: a nudge left leaves ASSIGN for the page (assign %v, open %v)", comp, u.asg.on, u.open)
		}
	}

	// the wheel: the next page's controls, as it is the next segment's on a panel;
	// onto the panel of segments it ends (that one is entered through a segment)
	u.setBank(bankOf("band"))
	arm()
	press(u, push3.CCJogClickRight)
	before := u.bank
	u.jog(-1)
	if _, _, b := u.currentBank(); u.bank == before || !u.assignActive() || b.Compartment != "plain" {
		t.Fatalf("the wheel in ASSIGN from a page: page %d (was %d), assign %v", u.bank, before, u.asg.on)
	}
	if home, _, _ := u.assignHome(); home != cm.Banks[u.bank].Name {
		t.Fatalf("ASSIGN follows the page: on %q", home)
	}
	u.setBank(bankOf("panel"))
	if u.assignActive() {
		t.Fatal("on the panel of segments ASSIGN from a page is over")
	}
	// leaving the device ends it
	u.setBank(bankOf("band"))
	arm()
	press(u, push3.CCJogClickRight)
	press(u, upper(0))
	if u.open || u.assignActive() {
		t.Fatalf("back: the device closed and ASSIGN with it (open %v, assign %v)", u.open, u.asg.on)
	}
}
