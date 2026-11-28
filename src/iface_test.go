package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func ifaceMeta() *compMeta {
	p := func(k, typ string) *paramMeta {
		return &paramMeta{Key: k, Name: strings.ToUpper(k[:1]) + k[1:], Type: typ, Max: 1}
	}
	cm := &compMeta{Params: map[string]*paramMeta{}}
	for _, k := range []string{"wave", "pw", "cutoff", "res", "attack", "decay", "level", "pan", "glide"} {
		cm.Params[k] = p(k, "float")
		cm.Order = append(cm.Order, k)
	}
	cm.Params["wave"].Type, cm.Params["wave"].Options = "enum", []string{"Saw", "Square"}
	return cm
}

// Segments are a front panel's: the description names them where a panel
// declares them, and a compartment or a page without a panel has none.
func TestIfaceSegmentsAreAPanels(t *testing.T) {
	// no screen file: every page a compartment of its own, without segments
	cm := ifaceMeta()
	cm.Banks = []bank{{Name: "Osc", Keys: []string{"wave", "pw"}}, {Name: "Filter", Keys: []string{"cutoff", "res", ""}}}
	got := ifaceComps(cm, nil)
	if len(got) != 2 || got[0].ID != "bank1" || got[1].Label != "Filter" || len(got[0].Segments)+len(got[1].Segments) != 0 {
		t.Fatalf("pages: %+v", got)
	}
	// its page is what modulation is assigned on
	if pg := got[1].Pages; len(pg) != 1 || pg[0].Name != "Filter" || strings.Join(pg[0].Keys, ",") != "cutoff,res" {
		t.Fatalf("a page: %+v", pg)
	}
	// a panel with segments: its own, a segment's assign list where it has
	// one; a compartment beside it and a page no compartment names: none
	panel := &ovCompartment{id: "panel", label: "Panel", takeover: true, segments: []*ovSegment{
		{id: "osc", label: "OSC", rect: [4]int{0, 0, 200, 140}, keys: []string{"wave", "", "pw"}, assign: []string{"pw"}},
		{id: "flt", label: "FILTER", rect: [4]int{200, 0, 200, 140}, keys: []string{"cutoff", "res"}}}}
	env := &ovCompartment{id: "env", label: "Envelopes"}
	cm.Banks = []bank{
		{Name: "Panel", Keys: []string{"wave", "pw", "cutoff", "res"}, Compartment: "panel", CompLabel: "Panel"},
		{Name: "Amp", Keys: []string{"attack", "decay"}, Compartment: "env", CompLabel: "Envelopes"},
		{Name: "Out", Keys: []string{"level", "pan"}, Compartment: "env", CompLabel: "Envelopes", Page: 1},
		{Name: "Voice", Keys: []string{"glide"}}}
	got = ifaceComps(cm, []*ovCompartment{panel, env})
	if len(got) != 3 || !got[0].Takeover || len(got[0].Segments) != 2 || got[1].ID != "env" || got[2].ID != "bank4" ||
		len(got[1].Segments)+len(got[2].Segments) != 0 {
		t.Fatalf("compartments: %+v", got)
	}
	if pg := got[1].Pages; len(pg) != 2 || pg[1].Name != "Out" || strings.Join(pg[1].Keys, ",") != "level,pan" || len(got[0].Pages) != 1 {
		t.Fatalf("a compartment's pages: %+v", pg)
	}
	osc, flt := got[0].Segments[0], got[0].Segments[1]
	if strings.Join(osc.Keys, ",") != "wave,pw" || strings.Join(osc.Assign, ",") != "pw" || osc.Rect[2] != 200 || strings.Join(flt.Assign, ",") != "cutoff,res" {
		t.Fatalf("a panel's segments: %+v %+v", osc, flt)
	}
	// the screens switched off: the same compartments, no panel and no segments
	off := ifaceComps(cm, nil)
	if len(off) != 3 || off[0].Takeover || len(off[0].Segments) != 0 {
		t.Fatalf("with the screens off: %+v", off)
	}
	b, _ := json.Marshal(ifaceComps(&compMeta{}, nil))
	if string(b) != "[]" {
		t.Fatalf("no pages: %s", b)
	}
	if b, _ = json.Marshal(off[0]); !strings.Contains(string(b), `"segments":[]`) {
		t.Fatalf("no segments is an empty list: %s", b)
	}
}

// The description names the sources, the module's then Pung's, what the
// chosen one may move, and what no segment offers of it.
func TestIfaceDescribe(t *testing.T) {
	cm := ifaceMeta()
	cm.Banks = []bank{{Name: "Osc", Keys: []string{"wave", "pw"}}, {Name: "Filter", Keys: []string{"cutoff", "res"}}}
	useFakeChain(t, map[string]string{"synth:mod_map": `{"sources":[{"id":"lfo1","name":"LFO 1"}],"dests":["cutoff","pitch"],"names":{"pitch":"Pitch"},
	  "routes":[{"src":"lfo1","dst":"cutoff","amount":0.4}]}`})
	s := &Slot{}
	d := ifaceDescribe(cm, nil, modMapOf(s, "synth"), s.pmod().conf.Load().LFO, "synth", "")
	src := d["sources"].([]ifaceSource)
	if len(src) != 5 || src[0].ID != "lfo1" || src[0].Color != "#3cc8e6" || !src[1].Pung || src[1].Color != "#ff7ae2" || src[1].LFO == nil || *src[2].LFO != 1 || src[3].LFO != nil {
		t.Fatalf("sources: %+v", src)
	}
	if d["src"] != "lfo1" || strings.Join(d["reach"].([]string), ",") != "cutoff,pitch" {
		t.Fatalf("the module's LFO reaches %v", d["reach"])
	}
	// what no segment offers of it: the module's pages it reaches, then what has no knob
	if more := d["more"].([]ifacePage); len(more) != 2 || more[0].Name != "Filter" || strings.Join(more[0].Keys, ",") != "cutoff" ||
		more[1].Name != "Global" || strings.Join(more[1].Keys, ",") != "pitch" {
		t.Fatalf("more: %+v", d["more"])
	}
	// one of Pung's: every level, no choice (wave), nothing without a knob
	d = ifaceDescribe(cm, nil, modMapOf(s, "synth"), s.pmod().conf.Load().LFO, "synth", "p_lfo_a")
	if r := strings.Join(d["reach"].([]string), ","); r != "pw,cutoff,res,attack,decay,level,pan,glide" {
		t.Fatalf("LFO A reaches %s", r)
	}
	if _, err := json.Marshal(d); err != nil {
		t.Fatal(err)
	}
}

// A route set from outside the Push's view: Pung's own at once and with the
// polarity it had; the module's through its mod_set; a refusal in words.
func TestModSetFromAnInterface(t *testing.T) {
	cm := ifaceMeta()
	f := useFakeChain(t, map[string]string{"synth:cutoff": "0.5", "synth:mod_map": `{"sources":[{"id":"lfo1","name":"LFO 1"}],"dests":["cutoff"]}`})
	s := &Slot{}
	yes := true
	none := func(k, v string) { t.Fatalf("Pung's own route went to the module: %s", k) }
	m, took, why := modSet(s, "synth", cm, "p_lfo_a", "cutoff", 0.3004, &yes, none)
	if r := m.route("p_lfo_a", "cutoff"); !took || why != "" || r == nil || r.Amount != 0.3 || !*r.Bipolar {
		t.Fatalf("LFO A on cutoff: %v %q %+v", took, why, m.Routes)
	}
	// a new depth with no word on the polarity keeps it
	if m, _, _ = modSet(s, "synth", cm, "p_lfo_a", "cutoff", -2, nil, none); m.route("p_lfo_a", "cutoff").Amount != -1 || !*m.route("p_lfo_a", "cutoff").Bipolar {
		t.Fatalf("changed: %+v", m.Routes)
	}
	// a switch drawn as a knob is a choice for Pung's sources; a list is out of any source's reach
	cm.Params["pan"].Step = 1
	if m, took, why = modSet(s, "synth", cm, "p_lfo_a", "pan", 0.5, nil, none); took || why != "Pan is a choice, not a level: Pung's sources move levels" || m.route("p_lfo_a", "pan") != nil {
		t.Fatalf("a choice: %v %q", took, why)
	}
	if _, took, why = modSet(s, "synth", cm, "p_lfo_a", "wave", 0.5, nil, none); took || why != "LFO A cannot reach this one" {
		t.Fatalf("a list: %v %q", took, why)
	}
	if _, took, why = modSet(s, "synth", cm, "lfo1", "res", 0.5, nil, none); took || why != "LFO 1 cannot reach this one" {
		t.Fatalf("beyond the module's destinations: %v %q", took, why)
	}
	if _, took, why = modSet(s, "synth", cm, "nobody", "cutoff", 0.5, nil, none); took || why != "no source nobody" {
		t.Fatalf("an unknown source: %v %q", took, why)
	}
	// below half a percent is nothing: the route is gone
	if m, took, _ = modSet(s, "synth", cm, "p_lfo_a", "cutoff", 0.004, nil, none); !took || m.route("p_lfo_a", "cutoff") != nil {
		t.Fatalf("removed: %+v", m.Routes)
	}
	// the module's own: sent as its mod_set, taken when its map shows it
	var sent modRoute
	takes := func(k, v string) {
		if k != "synth:mod_set" || json.Unmarshal([]byte(v), &sent) != nil {
			t.Fatalf("sent %s = %s", k, v)
		}
		f.set("synth:mod_map", `{"sources":[{"id":"lfo1","name":"LFO 1"}],"dests":["cutoff"],"routes":[{"src":"lfo1","dst":"cutoff","amount":0.25}]}`)
	}
	if m, took, why = modSet(s, "synth", cm, "lfo1", "cutoff", 0.25, nil, takes); !took || sent.Amount != 0.25 || sent.Bipolar != nil || m.amount("lfo1", "cutoff") != 0.25 {
		t.Fatalf("the module's route: %v %q %+v", took, why, sent)
	}
	// a synth whose matrix is full keeps none, and the answer says so
	f.set("synth:mod_map", `{"sources":[{"id":"lfo1","name":"LFO 1"}],"dests":["cutoff"]}`)
	defer func(d time.Duration) { modTakes = d }(modTakes)
	modTakes = 120 * time.Millisecond
	if _, took, why = modSet(s, "synth", cm, "lfo1", "cutoff", 0.25, nil, func(k, v string) {}); took || !strings.Contains(why, "no free slot") {
		t.Fatalf("a full matrix: %v %q", took, why)
	}
}

// Pung's LFOs set from an interface, within what the Push's encoders reach.
func TestLFOSetFromAnInterface(t *testing.T) {
	useFakeChain(t, map[string]string{})
	s := &Slot{}
	rate, div, shape := 100.0, 3, 99
	if !lfoSet(s, 1, nil, &div, &shape) || lfoSet(s, 2, nil, nil, nil) {
		t.Fatal("which LFO")
	}
	if l := s.pmod().conf.Load().LFO[1]; l.Div != 3 || l.Shape != len(pmodShapes)-1 {
		t.Fatalf("division and shape: %+v", l)
	}
	lfoSet(s, 1, &rate, nil, nil) // a rate of its own: free running
	if l := s.pmod().conf.Load().LFO[1]; l.Div != 0 || l.Rate != 30 {
		t.Fatalf("rate: %+v", l)
	}
}
