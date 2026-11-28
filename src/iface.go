package main

// iface.go: one description of a device's interface, for every interface
// that shows it (UX-GUIDELINES.md, "One interface for every module"): its
// compartments, each compartment's segments, and its modulation: the
// sources, what each may reach, the routes. Segments are what a front panel
// declares (override.go): a compartment without them has none here either.
// Modulation is offered on the eight controls an interface has in hand: a
// panel's chosen segment, and where a compartment has no segments the page
// shown (assign.go, assignHome): the same on every module.
//
// It is what Pung's view on the Push works from (segments.go, assign.go),
// stated without a Push: a device's window in a host (docs/PUNG-MACOS.md,
// "The device's window") reads it and sets a route through the same
// functions, so both show the same routes at the same moment.
//
//   GET  /api/devices/{n}/interface[?src=<source>]
//   POST /api/devices/{n}/mod      {"src","dst","amount"[,"bipolar"]}
//   POST /api/devices/{n}/mod/lfo  {"lfo":0|1[,"rate"][,"div"][,"shape"]}
//
// Modulation here is the device's own (the module's matrix, and Pung's
// sources): it reaches every control, is part of the device's state and
// travels with it. What a host does with the parameters a device gives it
// (automation, mappings, the host's own modulators) is beside it, not in
// place of it.

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"
)

type ifaceSegment struct {
	ID    string   `json:"id"`
	Label string   `json:"label"`
	Keys  []string `json:"keys"`
	// Assign: the controls a source's depth is set on in this segment: its
	// keys, unless the panel names others (an oscillator's pulse width and
	// pitch where its knobs are the wave and the octave)
	Assign []string `json:"assign"`
	// Rect: its place on the front panel (x, y, w, h in 960 x 160)
	Rect [4]int `json:"rect"`
}

type ifaceComp struct {
	ID       string         `json:"id"`
	Label    string         `json:"label"`
	Custom   bool           `json:"custom,omitempty"`   // it has a screen of its own
	Takeover bool           `json:"takeover,omitempty"` // ... a front panel
	Segments []ifaceSegment `json:"segments"`           // a front panel's; none: the compartment has no segments
	// Pages: its pages of eight controls, in order. Where it has no
	// segments, modulation is assigned on the page shown.
	Pages []ifacePage `json:"pages"`
}

type ifaceSource struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Pung  bool   `json:"pung,omitempty"`  // one of Pung's own: any level, the whole sound
	Color string `json:"color"`           // as the Push draws its routes
	LFO   *int   `json:"lfo,omitempty"`   // Pung's LFO it is (0, 1): it has settings (mod/lfo)
	Dests bool   `json:"dests,omitempty"` // it has a list of its own of what it reaches
}

type ifacePage struct {
	Name string   `json:"name"`
	Keys []string `json:"keys"`
}

// ifaceComps: the compartments with their segments. cm is the module's
// metadata with its compartments' pages in (withCompartments); comps what
// its screen file declares (nil: none, or its screens are switched off).
func ifaceComps(cm *compMeta, comps []*ovCompartment) []ifaceComp {
	out := []ifaceComp{}
	if cm == nil {
		return out
	}
	decl := map[string]*ovCompartment{}
	for _, c := range comps {
		decl[c.id] = c
	}
	at := map[string]int{}
	for i, b := range cm.Banks {
		id, label := b.Compartment, b.CompLabel
		if id == "" { // a page no compartment names: one of its own (as showCompartment names it)
			id, label = fmt.Sprintf("bank%d", i+1), b.Name
		}
		if _, ok := at[id]; !ok {
			ic := ifaceComp{ID: id, Label: label, Segments: []ifaceSegment{}, Pages: []ifacePage{}}
			if c := decl[id]; c != nil {
				ic.Custom, ic.Takeover = c.screen != nil, c.takeover
				for _, sg := range c.segments {
					s := ifaceSegment{ID: sg.id, Label: sg.label, Keys: named(sg.keys), Assign: named(sg.assign), Rect: sg.rect}
					if len(s.Assign) == 0 {
						s.Assign = s.Keys
					}
					ic.Segments = append(ic.Segments, s)
				}
			}
			out = append(out, ic)
			at[id] = len(out) - 1
		}
		if keys := named(b.Keys); len(keys) > 0 {
			n := at[id]
			out[n].Pages = append(out[n].Pages, ifacePage{Name: b.Name, Keys: keys})
		}
	}
	return out
}

// named: the keys without the empty columns (never nil: a list in JSON)
func named(keys []string) []string {
	out := []string{}
	for _, k := range keys {
		if k != "" {
			out = append(out, k)
		}
	}
	return out
}

// modMapOf: a device's modulation as every interface reads it: the module's
// own map (none: an empty one), then Pung's sources and their routes
func modMapOf(s *Slot, prefix string) *modMap {
	var m *modMap
	if raw, ok := s.Get(prefix + ":mod_map"); ok {
		m = parseModMap(raw)
	}
	if m == nil { // no matrix of the module's: Pung's sources alone
		m = &modMap{Dests: []string{}, dests: map[string]bool{}}
	}
	ps, pr := s.pmod().mapFor(prefix)
	m.Sources = append(m.Sources, ps...)
	m.Routes = append(m.Routes, pr...)
	return m
}

// pungRoute: a route from one of Pung's own sources made, changed or
// (amount 0) removed. bipolar nil: as the route was (was), else one way.
func pungRoute(s *Slot, prefix string, mm *paramMeta, was *modRoute, src, dst string, amount float64, bipolar *bool) {
	b := bipolar != nil && *bipolar
	if bipolar == nil && was != nil && was.Bipolar != nil {
		b = *was.Bipolar
	}
	s.pmod().setRoute(prefix+":"+dst, src, math.Round(amount*1000)/1000, b, mm)
}

// modRefusal: why a route from src cannot move dst, in the words the Push
// uses ("" when it can)
func modRefusal(cm *compMeta, m *modMap, src, dst string) string {
	known := false
	for _, s := range m.Sources {
		known = known || s.ID == src
	}
	if !known {
		return "no source " + src
	}
	if m.reaches(cm, src, dst) {
		return ""
	}
	if isPungSource(src) && cm != nil && cm.Params[dst] != nil && assignable(cm, m, dst) {
		return cm.Params[dst].Name + " is a choice, not a level: Pung's sources move levels"
	}
	return m.sourceName(src) + " cannot reach this one"
}

// modAmount: a depth as a route keeps it: within -1..1, a thousandth fine,
// and nothing below half a percent (the Push's detent)
func modAmount(a float64) float64 {
	a = math.Max(-1, math.Min(1, a))
	if math.Abs(a) < 0.005 {
		return 0
	}
	return math.Round(a*1000) / 1000
}

// modSet: a route set from an interface that is not the Push's view.
// toModule sends the module its own (mod_set); the answer is the map after
// it, and false when a new route of the module's was not taken (a synth
// whose matrix is full keeps none).
func modSet(s *Slot, prefix string, cm *compMeta, src, dst string, amount float64, bipolar *bool, toModule func(key, value string)) (*modMap, bool, string) {
	m := modMapOf(s, prefix)
	amount = modAmount(amount)
	was := m.route(src, dst)
	if amount != 0 || was == nil {
		if why := modRefusal(cm, m, src, dst); why != "" {
			return m, false, why
		}
	}
	if isPungSource(src) {
		var mm *paramMeta
		if cm != nil {
			mm = cm.Params[dst]
		}
		pungRoute(s, prefix, mm, was, src, dst, amount, bipolar)
		return modMapOf(s, prefix), true, ""
	}
	b, _ := json.Marshal(modRoute{Src: src, Dst: dst, Amount: amount, Bipolar: bipolar})
	toModule(prefix+":mod_set", string(b))
	if amount == 0 || was != nil {
		m.set(src, dst, amount) // the module's answer may lag: what was asked, at once
		if r := m.route(src, dst); r != nil && bipolar != nil {
			r.Bipolar = bipolar
		}
		return m, true, ""
	}
	// a new route: the module's map says whether it took it
	for end := time.Now().Add(modTakes); ; time.Sleep(50 * time.Millisecond) {
		if m = modMapOf(s, prefix); m.route(src, dst) != nil {
			return m, true, ""
		}
		if time.Now().After(end) {
			return m, false, "no free slot in the synth: " + m.sourceName(src) + " was not added. Pung's LFO A still can"
		}
	}
}

// modTakes: how long a module may take to show a new route in its map
var modTakes = 600 * time.Millisecond

// lfoSet: one of Pung's LFOs set (nil: as it is), within what the Push's
// encoders reach. A rate of its own makes it free running.
func lfoSet(s *Slot, i int, rate *float64, div, shape *int) bool {
	if i < 0 || i > 1 {
		return false
	}
	s.pmod().update(func(c *pmodConf) {
		l := &c.LFO[i]
		if div != nil {
			l.Div = max(0, min(len(pmodDivs)-1, *div))
		}
		if rate != nil {
			if div == nil {
				l.Div = 0
			}
			l.Rate = math.Max(0.02, math.Min(30, *rate))
		}
		if shape != nil {
			l.Shape = max(0, min(len(pmodShapes)-1, *shape))
		}
	})
	return true
}

// moduleMeta: a module's metadata as its device in Live has it, with its
// compartments' pages in, and what its screen file declares (nil: nothing,
// or its screens are off). Caller holds u.mu.
func (u *surface) moduleMeta(module string) (*compMeta, []*ovCompartment) {
	m, ok := findModule(u.h.modulesDir, module)
	if !ok {
		return nil, nil
	}
	set := u.ov.get(u.h.modulesDir, m.ID)
	if set != nil && (set.failed != "" || len(set.compartments) == 0) {
		set = nil
	}
	var shown []*ovCompartment
	if set != nil && !set.off {
		shown = set.compartments
	}
	k := "live|" + m.ID
	if cm, ok := u.meta[k]; ok {
		return cm, shown
	}
	cm, ok := u.h.probeMeta(m)
	cm = liveBanks(cm)
	if set != nil {
		cm = withCompartments(cm, set.compartments, set.unused)
	}
	if ok { // a probe that could not run is asked again
		u.meta[k] = cm
	}
	return cm, shown
}

// ifaceOf: the description of d's interface; src: the source whose reach
// and further pages are wanted ("": the first)
func (u *surface) ifaceOf(d *device, src string) map[string]any {
	u.mu.Lock()
	cm, comps := u.moduleMeta(d.c.module)
	u.mu.Unlock()
	prefix := d.c.component()
	return ifaceDescribe(cm, comps, modMapOf(d.s, prefix), d.s.pmod().conf.Load().LFO, prefix, src)
}

func ifaceDescribe(cm *compMeta, comps []*ovCompartment, m *modMap, lfo [2]pmodLFO, prefix, src string) map[string]any {
	ics := ifaceComps(cm, comps)
	sources := []ifaceSource{}
	found := false
	for _, s := range m.Sources {
		is := ifaceSource{ID: s.ID, Name: s.Name, Pung: s.Pung, Color: hexOf(srcColor(s.ID)), Dests: s.Dests != nil}
		switch s.ID {
		case "p_lfo_a":
			i := 0
			is.LFO = &i
		case "p_lfo_b":
			i := 1
			is.LFO = &i
		}
		sources = append(sources, is)
		found = found || s.ID == src
	}
	if !found && len(sources) > 0 {
		src = sources[0].ID
	}
	// what the chosen source may move, and what no segment offers of it (the
	// Push's MORE): the panel's own further pages first
	reach, more := []string{}, []ifacePage{}
	if cm != nil {
		for _, k := range cm.Order {
			if m.reaches(cm, src, k) {
				reach = append(reach, k)
			}
		}
		for _, k := range m.Dests {
			if m.knobless(cm, k) && m.reaches(cm, src, k) {
				reach = append(reach, k)
			}
		}
		all := &ovCompartment{}
		for _, ic := range ics {
			for _, sg := range ic.Segments {
				all.segments = append(all.segments, &ovSegment{id: sg.ID, keys: sg.Keys, assign: sg.Assign})
			}
		}
		for _, c := range comps {
			all.assignPages = append(all.assignPages, c.assignPages...)
		}
		for _, pg := range morePagesOf(all, cm, m, src) {
			more = append(more, ifacePage{Name: pg.name, Keys: pg.keys})
		}
	}
	routes := m.Routes
	if routes == nil {
		routes = []modRoute{}
	}
	names := m.Names
	if names == nil {
		names = map[string]string{}
	}
	divs := make([]string, len(pmodDivs))
	for i, d := range pmodDivs {
		divs[i] = d.name
	}
	return map[string]any{"ok": true, "component": prefix, "compartments": ics, "sources": sources, "routes": routes,
		"names": names, "src": src, "reach": reach, "more": more,
		"lfo": lfo, "lfo_shapes": pmodShapes, "lfo_divs": divs}
}

func hexOf(c interface{ RGBA() (r, g, b, a uint32) }) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
}

func (h *Host) ifaceRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/devices/{n}/interface", func(w http.ResponseWriter, r *http.Request) {
		d, ok := h.deviceFromPath(w, r)
		if !ok {
			return
		}
		if h.ui == nil {
			fail(w, 503, "no view")
			return
		}
		writeJSON(w, 200, h.ui.ifaceOf(d, r.URL.Query().Get("src")))
	})
	mux.HandleFunc("POST /api/devices/{n}/mod", func(w http.ResponseWriter, r *http.Request) {
		d, ok := h.deviceFromPath(w, r)
		if !ok {
			return
		}
		var body struct {
			Src     string   `json:"src"`
			Dst     string   `json:"dst"`
			Amount  *float64 `json:"amount"`
			Bipolar *bool    `json:"bipolar"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body) != nil || body.Src == "" || body.Dst == "" || body.Amount == nil ||
			math.IsNaN(*body.Amount) || strings.Contains(body.Dst, ":") {
			fail(w, 400, "body must be {\"src\",\"dst\",\"amount\"[,\"bipolar\"]}")
			return
		}
		if h.ui == nil {
			fail(w, 503, "no view")
			return
		}
		h.ui.mu.Lock()
		cm, _ := h.ui.moduleMeta(d.c.module)
		h.ui.mu.Unlock()
		m, took, why := modSet(d.s, d.c.component(), cm, body.Src, body.Dst, *body.Amount, body.Bipolar, d.SetOutside)
		if took {
			d.touch() // the device's state is filed again (keptstate.go)
			h.ui.forgetModMap()
		}
		routes := m.Routes
		if routes == nil {
			routes = []modRoute{}
		}
		code := 200
		if !took {
			code = 409
		}
		writeJSON(w, code, map[string]any{"ok": took, "error": why, "routes": routes})
	})
	mux.HandleFunc("POST /api/devices/{n}/mod/lfo", func(w http.ResponseWriter, r *http.Request) {
		d, ok := h.deviceFromPath(w, r)
		if !ok {
			return
		}
		var body struct {
			LFO   *int     `json:"lfo"`
			Rate  *float64 `json:"rate"`
			Div   *int     `json:"div"`
			Shape *int     `json:"shape"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body) != nil || body.LFO == nil || (body.Rate != nil && math.IsNaN(*body.Rate)) ||
			!lfoSet(d.s, *body.LFO, body.Rate, body.Div, body.Shape) {
			fail(w, 400, "body must be {\"lfo\":0|1[,\"rate\"][,\"div\"][,\"shape\"]}")
			return
		}
		d.touch()
		writeJSON(w, 200, map[string]any{"ok": true, "lfo": d.s.pmod().conf.Load().LFO})
	})
}

// forgetModMap: the view reads the modulation again at its next frame (a
// route was set from elsewhere)
func (u *surface) forgetModMap() {
	u.mu.Lock()
	u.asg.readAt = time.Time{}
	u.mu.Unlock()
}
