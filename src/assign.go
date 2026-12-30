package main

// assign.go: assigning modulation in context. In a front panel's segment, a
// jog nudge right opens ASSIGN for the segment's controls: the lower buttons
// are the module's modulation sources, each encoder the depth of the chosen
// source on the control above it (source first, as the best software
// instruments do it: one LFO swept into eight controls at once). The wheel
// still walks the segments, and the chosen source stays: hold LFO 1 and
// dial it into the oscillators, the filter, the amp. A turn is additive (the
// source pushes the control one way from the knob), a turn with Shift
// bipolar (both ways around it): the turn sets the route's polarity with its
// depth. With Select held a turn moves the control itself (its knob, the
// root the routes start from). A nudge left goes back to the segment; EXIT (upper 7) leaves both.
// Delete + an encoder's touch removes that route. UX-GUIDELINES.md,
// "Assigning modulation".
//
// Beyond the segment: MORE (upper 3) puts the encoders on every other control
// a route may reach, eight at a time by the module's own pages, the wheel
// going on past the last segment into them; ROUTES (upper 4) on the routes
// the chosen source has (with Shift: every source's), so one is changed or
// removed without looking for its control. Upper 2 is the segment again.
//
// The module describes its modulation (get_param("mod_map")):
//
//   {"sources": [{"id": "lfo_1", "name": "LFO 1"}, ...],
//    "dests":   ["filter_1_cutoff", ...],      what a route may reach (absent: every knob)
//    "routes":  [{"src": "lfo_1", "dst": "filter_1_cutoff", "amount": 0.42}, ...],
//    "names":   {"pitch": "Pitch"}}           destinations with no knob of their own
//
// an amount being -1..1 of the destination's range, and sets one route
// (set_param("mod_set", {"src", "dst", "amount"}); 0 removes it). A module
// without mod_map keeps the nudge for the next segment, as before.
//
// What a segment offers: its keys, or the segment's own assign list (a
// section's destinations in place of its switches), and a destination with
// no knob of its own (the Waldorfs' and the Nord's pitch of both
// oscillators, an LFO's depth) where the screen file names it. MORE starts
// with the panel's assign_pages (its key destinations that no section has),
// then the module's pages, then the knobless ones no segment named.
// UX-GUIDELINES.md, "The destinations that matter".

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

type modSource struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Dests: the controls this source can reach, where it has a list of its
	// own (a synth of fixed routes: the Nord's LFO 2 reaches the filter alone)
	Dests []string `json:"dests,omitempty"`
	// Pung: one of Pung's own sources (pungmod.go), after the module's: it
	// reaches any numeric control, for the whole sound, in a colour of its own
	Pung bool `json:"-"`
}

type modRoute struct {
	Src    string  `json:"src"`
	Dst    string  `json:"dst"`
	Amount float64 `json:"amount"`
	// Bipolar: the source swings the control both ways around the knob (an
	// LFO's natural way), else one way (an envelope's); nil: the module did not say
	Bipolar *bool `json:"bipolar,omitempty"`
	// and of a module whose map says "full": a second source that scales it, one value for all voices or each its own,
	// on or off. Keep: a depth of nothing leaves the route (a hand on its way through it)
	By  string `json:"by,omitempty"`
	All *bool  `json:"all,omitempty"`
	// (its shape and what stays of it with the scaling source at rest: kept for the way back, undo.go)
	Shape *int     `json:"shape,omitempty"`
	Floor *float64 `json:"floor,omitempty"`
	On    *bool    `json:"on,omitempty"`
	Keep  bool     `json:"keep,omitempty"`
}

// modKnob: a depth that is a knob of the panel's own (a filter's envelope amount)
type modKnob struct {
	Src string `json:"src"`
	Dst string `json:"dst"`
	Key string `json:"key"`
}

type modMap struct {
	Sources []modSource `json:"sources"`
	Dests   []string    `json:"dests"`
	Routes  []modRoute  `json:"routes"`
	// Names: destinations with no knob of their own, by their names (a
	// synth's pitch of every oscillator, an LFO's level): on the screen a
	// depth around the middle, no knob to turn
	Names map[string]string `json:"names,omitempty"`
	Knobs []modKnob         `json:"knobs,omitempty"`
	Full  bool              `json:"full,omitempty"`
	Hand  *modRoute         `json:"hand,omitempty"`  // the route the module's own list has in hand
	Look  string            `json:"look,omitempty"`  // the source its page of several looks at ("arm:look")
	Looks map[string]string `json:"looks,omitempty"` // and of other such pages, by the control that chooses ("arm:look:nt_source")
	dests map[string]bool
}

// knobless: a destination the module names that has no parameter of its own
func (m *modMap) knobless(cm *compMeta, key string) bool {
	return m != nil && key != "" && m.Names[key] != "" && (cm == nil || cm.Params[key] == nil)
}

// can: a route from a source may reach key
func (m *modMap) can(key string) bool {
	if m == nil || key == "" {
		return false
	}
	if m.Dests == nil {
		return true
	}
	return m.dests[key]
}

// canFrom: a route from src may reach key (the map's destinations, and the
// source's own list where it has one)
func (m *modMap) canFrom(src, key string) bool {
	if isPungSource(src) { // Pung's own: any control with a value of its own
		return key != "" && m.Names[key] == ""
	}
	if !m.can(key) {
		return false
	}
	for _, s := range m.Sources {
		if s.ID == src && s.Dests != nil {
			for _, d := range s.Dests {
				if d == key {
					return true
				}
			}
			return false
		}
	}
	return true
}

// destRank: how much a destination matters (UX-GUIDELINES.md, "The
// destinations that matter"), 1 most, by the words its key is made of; 0:
// not one of them. The voice's, and of an effect its mix alone (an EQ
// band's cutoff, a delay's filter or an LFO's keytracking are not what a
// player reaches for). MORE orders the module's pages by it; the ASSIGN
// audit (assign_audit_test.go) wants each offered in a segment or
// assign_pages.
var (
	destRanks = []*regexp.Regexp{
		regexp.MustCompile(`(^|_)cutoff\d?(_|$)`),
		regexp.MustCompile(`(^|_)(pitch|semi|semitone|tune|transpose)(_|$)`),
		regexp.MustCompile(`(^|_)(wave_frame|start_w|shape|spectral_morph_amount)(_|$)`),
		regexp.MustCompile(`(^|_)(pw|pulse_?width)(_|$)`),
		regexp.MustCompile(`(^|_)(level|volume)(_|$)`),
		regexp.MustCompile(`(^|_)(res|resonance|env_?amt|env_?amount|filter_env|drive|distortion_amount)(_|$)`),
		regexp.MustCompile(`(^|_)(fm(_amount)?|xmod|cross_?mod)(_|$)`),
		regexp.MustCompile(`(^|_)(pan|panorama)(_|$)`),
		regexp.MustCompile(`(^|_)(rate|frequency|speed)(_|$)`),
		regexp.MustCompile(`(^|_)(dry_wet|send|mix)(_|$)`),
	}
	fxDest = regexp.MustCompile(`^(chorus|delay|reverb|eq|loweq|mideq|higheq|flanger|phaser|compressor|distortion|filter_fx|filter_bank)_`)
	fxMix  = regexp.MustCompile(`(dry_wet|send|mix)$`)
	notTop = regexp.MustCompile(`keytrack|formant|blend_transpose|bend_range|attack|decay|sustain|release|_time$`)
)

func destRank(k string) int {
	if notTop.MatchString(k) || (fxDest.MatchString(k) && !fxMix.MatchString(k)) {
		return 0
	}
	for i, rx := range destRanks {
		if rx.MatchString(k) {
			return i + 1
		}
	}
	return 0
}

func destMatters(k string) bool { return destRank(k) > 0 }

// reaches: a route from src may move key: the map lets it (canFrom), the
// control takes one (assignable), and from one of Pung's own sources it is
// a level, not a choice (pmodLevel). What does not is drawn FIXED.
func (m *modMap) reaches(cm *compMeta, src, key string) bool {
	if !m.canFrom(src, key) || !assignable(cm, m, key) {
		return false
	}
	return !isPungSource(src) || (cm != nil && pmodLevel(cm.Params[key]))
}

// amount: the route from src to dst (0: none)
func (m *modMap) amount(src, dst string) float64 {
	for _, r := range m.Routes {
		if r.Src == src && r.Dst == dst {
			return r.Amount
		}
	}
	return 0
}

// route: the route from src to dst (nil: none)
func (m *modMap) route(src, dst string) *modRoute {
	for i := range m.Routes {
		if m.Routes[i].Src == src && m.Routes[i].Dst == dst {
			return &m.Routes[i]
		}
	}
	return nil
}

// set: the route as the screen shows it at once (the module's answer follows)
func (m *modMap) set(src, dst string, a float64) {
	for i, r := range m.Routes {
		if r.Src == src && r.Dst == dst {
			if a == 0 {
				m.Routes = append(m.Routes[:i], m.Routes[i+1:]...)
			} else {
				m.Routes[i].Amount = a
			}
			return
		}
	}
	if a != 0 {
		m.Routes = append(m.Routes, modRoute{Src: src, Dst: dst, Amount: a})
	}
}

func (m *modMap) sourceName(id string) string {
	for _, s := range m.Sources {
		if s.ID == id {
			return s.Name
		}
	}
	return id
}

func parseModMap(raw string) *modMap {
	var m modMap
	if raw == "" || json.Unmarshal([]byte(raw), &m) != nil || len(m.Sources) == 0 {
		return nil
	}
	if m.Dests != nil {
		m.dests = make(map[string]bool, len(m.Dests))
		for _, k := range m.Dests {
			m.dests[k] = true
		}
	}
	return &m
}

// assignState: the screen's, on the surface (under u.mu)
type assignState struct {
	on bool
	// onPage: up from a page of a module that has no panel of segments, not
	// from a segment: the first view's controls are the shown page's eight
	// (pageMod: the module it was opened on)
	onPage  bool
	pageMod string
	view    string    // what the encoders are on: the segment (""), MORE or ROUTES
	src     string    // the chosen source
	page    int       // the sources' page on the lower buttons
	vpage   int       // MORE's or ROUTES' page (the wheel)
	all     bool      // ROUTES of every source (Shift held when it was pressed)
	m       *modMap   // as last read (and as the screen changed it since)
	readAt  time.Time // when it was read
	writeAt time.Time // the last change from here: the module's answer may lag it
	gen     uint64    // the device's modGen when it was read
	writes  chan assignWrite
	// a new route sent, until the module's map says it took it: a synth
	// whose matrix is full keeps none, and the screen says so
	pending   *modRoute
	pendingAt time.Time
	// pm: Pung's modulation where no device has one (the gallery's)
	pm *pungMod
}

// pmodOf: the shown device's own modulation (pungmod.go), or nil
func (u *surface) pmodOf() *pungMod {
	if u.asg.pm != nil {
		return u.asg.pm
	}
	if d, _ := u.pungDevice(); d != nil {
		return d.s.pmod()
	}
	return nil
}

type assignWrite struct {
	d          *device
	key, value string
}

const assignPerPage = 7 // sources on the lower buttons; the eighth turns the page when there are more

// readModMap: the shown Pung device's modulation, read again after a while
// (and never over a change of our own the module may not have answered yet).
func (u *surface) readModMap(force bool) *modMap {
	a := &u.asg
	gen := a.gen
	if u.win != nil {
		gen = u.win.modGen.Load()
	}
	if !force && a.m != nil && (gen == a.gen && time.Since(a.readAt) < 700*time.Millisecond || time.Since(a.writeAt) < 600*time.Millisecond) {
		return a.m
	}
	a.gen = gen
	d, prefix := u.pungDevice()
	if d == nil {
		if a.pm != nil && a.m != nil {
			return a.m // (the gallery's and the tests': a map with no device behind it)
		}
		return nil
	}
	m := modMapOf(d.s, prefix) // (iface.go: what every interface reads)
	a.readAt = time.Now()
	a.m = m
	if p := a.pending; p != nil && time.Since(a.pendingAt) > 500*time.Millisecond {
		if m.route(p.Src, p.Dst) == nil {
			u.say("NO FREE SLOT IN THE INSTRUMENT: " + strings.ToUpper(m.sourceName(p.Src)) + " WAS NOT ADDED. PUNG'S LFO A STILL CAN")
		}
		a.pending = nil
	}
	return a.m
}

// assignEnter: a nudge right at the deepest level of a device: in a
// panel's segment, or on a page of a module that has no segments (every
// module reaches Pung's modulation the same way: one level deeper than its
// eight controls). false: there is nothing to open it on (a panel of
// segments is entered through one of them; a page without a control; no
// Pung device).
func (u *surface) assignEnter() bool {
	_, s := u.segSync()
	p, _, b := u.currentBank()
	onPage := s == nil
	if onPage && (u.segPanel() != nil && !u.hw.on || b == nil || len(named(b.Keys)) == 0) {
		return false
	}
	m := u.readModMap(true)
	if m == nil {
		return false
	}
	a := &u.asg
	a.on, a.view, a.vpage = true, "", 0
	a.onPage, a.pageMod = onPage, p.Module
	found := false
	for i, s := range m.Sources {
		if s.ID == a.src {
			found, a.page = true, i/assignPerPage
		}
	}
	if !found {
		a.src, a.page = m.Sources[0].ID, 0
	}
	u.peekUntil = time.Time{}
	return true
}

func (u *surface) assignLeave() { u.asg.on = false }

// assignScope: what ASSIGN's encoders are on ("" when it is not up): a
// notice about one of them (sayOnCols) is gone once this changes, as on a
// page turn, another source, MORE or ROUTES, another segment
func (u *surface) assignScope() string {
	if !u.asg.on {
		return ""
	}
	home := u.segComp + "|" + u.segID
	if u.asg.onPage {
		home = fmt.Sprintf("page|%d", u.bank)
	}
	return fmt.Sprintf("assign|%s|%d|%s|%s", u.asg.view, u.asg.vpage, u.asg.src, home)
}

// assignHome: what ASSIGN's first view is on, and its name: the segment
// (its own list of destinations where it has one), or, opened from a page,
// the page now shown. false: neither is there any more.
func (u *surface) assignHome() (label string, keys []string, ok bool) {
	if _, s := u.segSync(); s != nil {
		if len(s.assign) > 0 {
			return s.label, s.assign, true
		}
		return s.label, s.keys, true
	}
	if !u.asg.onPage || !u.open || u.view != "chain" || u.segPanel() != nil && !u.hw.on { // (the new look opens it on a panel's page too: pushlook.go)
		return "", nil, false
	}
	p, _, b := u.currentBank()
	if b == nil || p.Module != u.asg.pageMod {
		return "", nil, false
	}
	return b.Name, noCells(b.Keys), true
}

// noCells: a page's keys with the cells that are no parameter left empty: each stays over its encoder, and no route reaches one
func noCells(keys []string) []string {
	if !slices.ContainsFunc(keys, cellKey) {
		return keys
	}
	out := slices.Clone(keys)
	for i, k := range out {
		if cellKey(k) {
			out[i] = ""
		}
	}
	return out
}

// sayOnCols: a notice about a column of ASSIGN's
func (u *surface) sayOnCols(msg string) {
	u.say(msg)
	u.toastOn = u.assignScope()
}

// assignActive: the screen is up, and what it was opened on is still shown
// (a segment of the shown panel, or a page of the same module)
func (u *surface) assignActive() bool {
	if !u.asg.on {
		return false
	}
	if _, _, ok := u.assignHome(); !ok {
		u.asg.on = false
		return false
	}
	return true
}

// the views beyond the segment
const (
	asMore   = "more"
	asRoutes = "routes"
	asLFO    = "lfo" // one of Pung's LFOs, its settings (its button pressed again)
)

// assignCol: what an encoder is on: a control, and the source whose route it sets
type assignCol struct{ key, src string }

// assignPage: a page of MORE: a module page's name and its controls
type assignPage struct {
	name string
	keys []string
}

// morePages: what MORE offers for the chosen source
func (u *surface) morePages(cm *compMeta, m *modMap) []assignPage {
	c, _ := u.segSync()
	if c == nil && u.asg.onPage { // from a page: everything but that page's own controls
		if _, keys, ok := u.assignHome(); ok {
			c = &ovCompartment{segments: []*ovSegment{{keys: keys}}}
		}
	}
	return morePagesOf(c, cm, m, u.asg.src)
}

// morePagesOf: every destination a route from src may reach that no segment
// of the panel offers: the panel's assign_pages first, then the module's
// pages in order (eight to a page), then the knobless ones
func morePagesOf(c *ovCompartment, cm *compMeta, m *modMap, src string) []assignPage {
	seen := map[string]bool{}
	if c != nil {
		for _, sg := range c.segments {
			for _, k := range sg.keys {
				seen[k] = true
			}
			for _, k := range sg.assign {
				seen[k] = true
			}
		}
	}
	var out []assignPage
	add := func(name string, keys []string) {
		var ks []string
		for _, k := range keys {
			if k == "" || seen[k] || !m.reaches(cm, src, k) {
				continue
			}
			seen[k] = true
			ks = append(ks, k)
		}
		for i := 0; i < len(ks); i += 8 {
			n := name
			if i > 0 {
				n += fmt.Sprintf(" %d", i/8+1)
			}
			out = append(out, assignPage{n, ks[i:min(len(ks), i+8)]})
		}
	}
	if c != nil {
		for _, pg := range c.assignPages {
			add(pg.name, pg.keys)
		}
	}
	// then the module's pages, by the destination that matters most on each
	// (Nodal Red's slots' output gain and bend range no longer first; OB-Xd's
	// pitch envelope before its voices' pans), the rest after them, each
	// rank in the module's order
	best := func(b bank) int {
		r := len(destRanks) + 1
		for _, k := range b.Keys {
			if d := destRank(k); d > 0 && d < r && !seen[k] && m.reaches(cm, src, k) {
				r = d
			}
		}
		return r
	}
	order := make([]int, len(cm.Banks))
	ranks := make([]int, len(cm.Banks))
	for i, b := range cm.Banks {
		order[i], ranks[i] = i, best(b)
	}
	sort.SliceStable(order, func(i, j int) bool { return ranks[order[i]] < ranks[order[j]] })
	for _, i := range order {
		add(cm.Banks[i].Name, cm.Banks[i].Keys)
	}
	var rest []string // the knobless the panel did not place, in the module's order
	for _, k := range m.Dests {
		if m.knobless(cm, k) {
			rest = append(rest, k)
		}
	}
	add("Global", rest)
	return out
}

// routesOf: the routes ROUTES shows: the chosen source's, or every source's
func (u *surface) routesOf(m *modMap) []modRoute {
	var out []modRoute
	for _, r := range m.Routes {
		if u.asg.all || r.Src == u.asg.src {
			out = append(out, r)
		}
	}
	return out
}

// assignCols: what the eight encoders are on now, and what the header says it is
func (u *surface) assignCols(cm *compMeta, m *modMap) (cols []assignCol, title string) {
	cols, title, _ = u.assignColsPaged(cm, m)
	return cols, title
}

// assignColsPaged: assignCols, and the page count of MORE or ROUTES ("2/7"),
// apart: a header cut to fit keeps it
func (u *surface) assignColsPaged(cm *compMeta, m *modMap) (cols []assignCol, title, count string) {
	a := &u.asg
	switch a.view {
	case asMore:
		pages := u.morePages(cm, m)
		if len(pages) == 0 {
			return nil, "NOTHING ELSE TO MODULATE", ""
		}
		a.vpage = max(0, min(len(pages)-1, a.vpage))
		for _, k := range pages[a.vpage].keys {
			cols = append(cols, assignCol{k, a.src})
		}
		return cols, pages[a.vpage].name, fmt.Sprintf("%d/%d", a.vpage+1, len(pages))
	case asLFO:
		return nil, m.sourceName(a.src), ""
	case asRoutes:
		rs := u.routesOf(m)
		who := m.sourceName(a.src)
		if a.all {
			who = "EVERY SOURCE"
		}
		if len(rs) == 0 {
			return nil, "NO ROUTES FROM " + who, ""
		}
		n := (len(rs) + 7) / 8
		a.vpage = max(0, min(n-1, a.vpage))
		for _, r := range rs[a.vpage*8 : min(len(rs), a.vpage*8+8)] {
			cols = append(cols, assignCol{r.Dst, r.Src})
		}
		if n > 1 {
			count = fmt.Sprintf("%d/%d", a.vpage+1, n)
		}
		return cols, "ROUTES OF " + who, count
	}
	home, keys, ok := u.assignHome()
	if !ok {
		return nil, "", ""
	}
	for _, k := range keys {
		cols = append(cols, assignCol{k, a.src})
	}
	return cols, home, ""
}

// assignTop: an upper button while ASSIGN is up: 2 the segment (or the
// page it was opened on), 3 MORE, 4 ROUTES (Shift: every source's). false:
// not one of these.
func (u *surface) assignTop(i int) bool {
	a := &u.asg
	switch i {
	case 1:
		a.view = ""
	case 2:
		if a.view == asMore {
			a.view = ""
		} else {
			a.view, a.vpage = asMore, 0
		}
	case 3:
		if a.view == asRoutes && a.all == u.shift {
			a.view = ""
		} else {
			a.view, a.vpage, a.all = asRoutes, 0, u.shift
		}
	default:
		return false
	}
	u.peekUntil = time.Time{}
	return true
}

// assignWheel: the jog wheel while ASSIGN is up: past the last segment into
// MORE's pages and back; ROUTES' pages. false: the segments' own stepping.
func (u *surface) assignWheel(d int, cm *compMeta) bool {
	a := &u.asg
	m := u.readModMap(false)
	if m == nil || cm == nil {
		return false
	}
	switch a.view {
	case asMore:
		if a.vpage+d < 0 { // back before the first page: the last segment
			a.view = ""
			return true
		}
		a.vpage = min(a.vpage+d, max(0, len(u.morePages(cm, m))-1))
		return true
	case asRoutes:
		a.vpage = max(0, a.vpage+d)
		return true
	}
	c, _ := u.segSync()
	if d > 0 && c != nil && u.segCur(c) == len(c.segments)-1 && len(u.morePages(cm, m)) > 0 {
		a.view, a.vpage = asMore, 0 // past the last segment: the rest
		return true
	}
	return false
}

// assignSend: a route to the module, in order (one writer: turns never overtake each other)
func (u *surface) assignSend(src, dst string, amount float64, bipolar *bool) {
	u.assignSendKeep(src, dst, amount, bipolar, false)
}

// assignSendKeep: assignSend; keep: a depth of nothing leaves the route where it is (modhand.go)
func (u *surface) assignSendKeep(src, dst string, amount float64, bipolar *bool, keep bool) {
	d, prefix := u.pungDevice()
	if d == nil {
		return
	}
	a := &u.asg
	if isPungSource(src) { // Pung's own modulation: no message to the module (pungmod.go)
		_, cm, _ := u.currentBank()
		var mm *paramMeta
		if cm != nil {
			mm = cm.Params[dst]
		}
		d.changingRoute(prefix, src, dst)
		pungRoute(d.s, prefix, mm, a.m.route(src, dst), src, dst, amount, bipolar) // (iface.go)
		d.touch()                                                                  // the device's state is filed again (keptstate.go)
		a.writeAt = time.Time{}
		d.modSaid()
		return
	}
	b, _ := json.Marshal(modRoute{Src: src, Dst: dst, Amount: math.Round(amount*1000) / 1000, Bipolar: bipolar, Keep: keep})
	u.assignSay(assignWrite{d, prefix + ":mod_set", string(b)})
	a.writeAt = time.Now()
}

// assignSay: a word to the module, in order with every other. Caller holds u.mu.
func (u *surface) assignSay(w assignWrite) {
	a := &u.asg
	if a.writes == nil {
		a.writes = make(chan assignWrite, 256)
		go func(ch chan assignWrite) {
			for w := range ch {
				w.d.SetOutside(w.key, w.value)
				if strings.HasSuffix(w.key, ":mod_set") { // (a playhead drawn along changes no route)
					w.d.modSaid()
				}
			}
		}(a.writes)
	}
	select {
	case a.writes <- w:
	default: // a flood: the next turn says it again; a hand that lets go says it once, and is heard
		if w.value == "" {
			go func() { a.writes <- w }()
		}
	}
}

// assignCol: the encoder's column, or false
func (u *surface) assignColAt(enc int) (assignCol, *modMap, bool) {
	_, cm, _ := u.currentBank()
	m := u.readModMap(false)
	if m == nil || cm == nil {
		return assignCol{}, nil, false
	}
	cols, _ := u.assignCols(cm, m)
	if enc < 0 || enc >= len(cols) || cols[enc].key == "" {
		return assignCol{}, m, false
	}
	return cols[enc], m, true
}

// assignTurn: an encoder: its source's depth on the control above it (add a
// route from 0, change it, turn it back to 0 and it is gone), additive, or
// with Shift bipolar
func (u *surface) assignTurn(enc, delta int) {
	if u.asg.view == asLFO {
		u.pmodTurn(enc, delta)
		return
	}
	col, m, ok := u.assignColAt(enc)
	if !ok {
		return
	}
	_, cm, _ := u.currentBank()
	if !m.reaches(cm, col.src, col.key) {
		if isPungSource(col.src) && cm != nil && cm.Params[col.key] != nil && assignable(cm, m, col.key) {
			mm := cm.Params[col.key]
			// a switch or a mode: say why, it has a knob like the others
			u.sayOnCols(strings.ToUpper(mm.Name) + " IS A CHOICE, NOT A LEVEL: PUNG'S SOURCES MOVE LEVELS")
			return
		}
		u.sayOnCols(strings.ToUpper(m.sourceName(col.src)) + " CANNOT REACH THIS ONE")
		return
	}
	const step = 1.0 / 100 // a detent a percent of the control's range
	bip := u.shift         // the turn says the polarity: Shift both ways, else one way
	cur := m.amount(col.src, col.key)
	nv := math.Max(-1, math.Min(1, cur+float64(delta)*step))
	if math.Abs(nv) < step/2 {
		nv = 0
	}
	r := m.route(col.src, col.key)
	if r == nil && nv != 0 { // a new route: watch that the synth takes it
		u.asg.pending, u.asg.pendingAt = &modRoute{Src: col.src, Dst: col.key}, time.Now()
	}
	samePol := r == nil || r.Bipolar == nil || *r.Bipolar == bip
	if nv == cur && samePol {
		return
	}
	m.set(col.src, col.key, nv)
	if nv == 0 {
		u.clearPending(col.src, col.key) // taken back before the module answered: no full matrix to report
		u.assignSend(col.src, col.key, 0, nil)
		return
	}
	if r = m.route(col.src, col.key); r != nil {
		b := bip
		r.Bipolar = &b
	}
	u.assignSend(col.src, col.key, nv, &bip)
}

// assignClear: Delete + an encoder's touch: the route on it removed
func (u *surface) assignClear(enc int) {
	col, m, ok := u.assignColAt(enc)
	if !ok || m.amount(col.src, col.key) == 0 {
		return
	}
	m.set(col.src, col.key, 0)
	u.clearPending(col.src, col.key)
	u.assignSend(col.src, col.key, 0, nil)
}

// clearPending: a new route the player took back: no longer watched
func (u *surface) clearPending(src, dst string) {
	if p := u.asg.pending; p != nil && p.Src == src && p.Dst == dst {
		u.asg.pending = nil
	}
}

// assignable: a control a route may move: a number of the module's, not a
// switch, a menu or a value it only reads (what drawAssign shows FIXED), or
// a destination the module names that has no knob
func assignable(cm *compMeta, m *modMap, key string) bool {
	if m.knobless(cm, key) {
		return true
	}
	if cm == nil {
		return false
	}
	mm := cm.Params[key]
	return mm != nil && mm.Type != "enum" && !mm.ReadOnly
}

// assignSlots: the lower buttons: the sources of the page, and the page turn
func (u *surface) assignSlots() (ids []string, more bool) {
	m := u.asg.m
	if m == nil {
		return nil, false
	}
	more = len(m.Sources) > 8
	per := 8
	if more {
		per = assignPerPage
	}
	pages := (len(m.Sources) + per - 1) / per
	if u.asg.page >= pages {
		u.asg.page = 0
	}
	for i := u.asg.page * per; i < len(m.Sources) && i < (u.asg.page+1)*per; i++ {
		ids = append(ids, m.Sources[i].ID)
	}
	return ids, more
}

// assignBottom: a lower button: a source, or the next page of them
func (u *surface) assignBottom(i int) {
	ids, more := u.assignSlots()
	switch {
	case more && i == 7:
		u.asg.page++
		u.assignSlots() // (wraps)
	case i < len(ids):
		if ids[i] == u.asg.src && (ids[i] == "p_lfo_a" || ids[i] == "p_lfo_b") {
			// the chosen LFO of Pung's again: its settings, and again back
			if u.asg.view == asLFO {
				u.asg.view = ""
			} else {
				u.asg.view = asLFO
			}
			return
		}
		u.asg.src = ids[i]
		u.asg.vpage = 0 // (ROUTES: the new source's from the start)
		if u.asg.view == asLFO {
			u.asg.view = ""
		}
	}
}

// srcColor: a source's colour: the module's in the modulation colour, Pung's in its own
func srcColor(id string) color.NRGBA {
	if isPungSource(id) {
		return cPMod
	}
	return cMod
}

// ---- drawing ------------------------------------------------------------------

// drawAssign: the whole screen while ASSIGN is up. Pung's own, in the
// module's theme: over each encoder its control, the range the source sweeps
// it through in the modulation colour, where the sound has it now
// (live_mod), and which other sources reach it; the views over the upper
// buttons; the sources below.
func (u *surface) drawAssign(img *image.NRGBA, p position, cm *compMeta, sc color.NRGBA) {
	if r := recOf(img); u.hw.on && r != nil {
		u.hwAssign(r, p, cm)
		return
	}
	home, _, ok := u.assignHome()
	m := u.readModMap(false)
	if !ok || m == nil {
		return
	}
	a := &u.asg
	cols, title, count := u.assignColsPaged(cm, m)
	set := u.ov.get(u.h.modulesDir, p.Module)
	P := palOf(set.theme(sc))
	rect(img, 0, 0, scrW, scrH, P.ground)
	// the header: the way back, the three views over upper 2-4, what is shown, EXIT
	rect(img, 0, 0, scrW, topH, cBlack)
	rect(img, 0, 0, scrW, 2, sc)
	drawBack(img, strings.ToUpper(p.Name), sc)
	views := []struct{ name, view string }{{strings.ToUpper(home), ""}, {"MORE", asMore}, {"ROUTES", asRoutes}}
	for i, v := range views {
		x, w := (i+1)*colW+7, colW-14
		t := fitLabel(v.name, w-12)
		if a.view == v.view && stripOf(img) { // the strip look: a plate and an underline (look.go)
			rect(img, x, 4, w, 15, cPlate)
			rect(img, x+6, 17, w-12, 2, cMod)
			label(img, x+w/2, 15, t, cFg, 0)
		} else if a.view == v.view {
			rect(img, x, 4, w, 15, cMod)
			label(img, x+w/2, 16, t, cBlack, 0)
		} else {
			label(img, x+w/2, 16, t, cMod, 0)
		}
	}
	who := strings.ToUpper(m.sourceName(a.src))
	if isPungSource(a.src) {
		who = "PUNG " + who // the whole sound's, not a voice's
	}
	what := who + " INTO " + strings.ToUpper(title)
	switch {
	case a.view == asLFO:
		what = who + ": THE WHOLE SOUND"
	case a.view == asRoutes || a.view == asMore && len(cols) == 0:
		what = strings.ToUpper(title)
	}
	// the page count stays whole; the words before it are cut to fit
	room := 2*colW - 16
	if count != "" {
		count = "  " + count
		room -= textWidth(count, nil)
	}
	label(img, 4*colW+10, 16, fitLabel(what, room)+count, srcColor(a.src), -1)
	label(img, segmentsButton*colW+colW/2, 17, "EXIT", sc, 0)
	if a.view == asLFO {
		u.drawPmodLFO(img, P)
	} else if len(cols) == 0 {
		label(img, scrW/2, 84, strings.ToUpper(title), P.dim, 0)
	}
	// a short name twice in the row (two oscillators' SEMI): whose it is too
	short := map[string]int{}
	for _, c := range cols {
		if mm := cm.Params[c.key]; mm != nil {
			short[strings.ToUpper(mm.rowName())]++
		}
	}
	for i := 0; i < 8 && i < len(cols); i++ {
		key, src := cols[i].key, cols[i].src
		if key == "" {
			continue
		}
		cx := i*colW + colW/2
		mm := cm.Params[key]
		free := m.knobless(cm, key) // no knob: a depth around the middle
		if mm == nil && !free {
			continue
		}
		touched := u.touched == i
		nameCol := P.dim
		if touched {
			nameCol = P.fg
			rect(img, cx-16, 43, 32, 2, sc)
		}
		var name string
		f, bipKnob := 0.5, true
		if free {
			name = m.Names[key]
		} else {
			name = mm.rowName() // in a segment its name says enough
			if a.view != "" || short[strings.ToUpper(name)] > 1 {
				name = mm.Name // elsewhere, or beside another of its name, whose it is too
			}
			f, bipKnob = math.Max(0, math.Min(1, mm.frac(u.vals[u.valKey(p, key)]))), mm.Bipolar
		}
		label(img, cx, 38, fitLabel(strings.ToUpper(name), colW-10), nameCol, 0)
		if !m.reaches(cm, src, key) {
			// nothing can reach it: the knob, faint, and why
			gaugeP(img, cx, knobCY, f, bipKnob, P.faint, true, false, P)
			label(img, cx, 127, "FIXED", P.faint, 0)
			continue
		}
		if free { // no knob to stand on: the depth swings from a ring of its own
			arc(img, float64(cx), float64(knobCY), float64(knobR), gaugeA0, gaugeSW, 1.5, P.faint)
			mid := gaugeA0 + gaugeSW/2
			disc(img, float64(cx)+math.Cos(mid)*float64(knobR), float64(knobCY)+math.Sin(mid)*float64(knobR), 2, P.dim)
		} else {
			gaugeP(img, cx, knobCY, f, bipKnob, P.mix(P.accentOr(sc), 0.55), false, false, P)
		}
		amt := m.amount(src, key)
		bip := false
		if rt := m.route(src, key); rt != nil && rt.Bipolar != nil {
			bip = *rt.Bipolar
		}
		x, y, r := float64(cx), float64(knobCY), float64(knobR)+6
		// the source's sweep: from where the knob stands as far as its depth
		// takes it; a bipolar route both ways around the knob
		if amt != 0 {
			lo, hi := f, math.Max(0, math.Min(1, f+amt))
			if hi < lo {
				lo, hi = hi, lo
			}
			if bip {
				lo, hi = math.Max(0, f-math.Abs(amt)), math.Min(1, f+math.Abs(amt))
			}
			c := srcColor(src)
			if touched {
				c = sc
			}
			if hi-lo > 0.003 {
				arc(img, x, y, r, gaugeA0+gaugeSW*lo, gaugeSW*(hi-lo), 3.5, c)
			}
			e := gaugeA0 + gaugeSW*math.Max(0, math.Min(1, f+amt))
			disc(img, x+math.Cos(e)*r, y+math.Sin(e)*r, 2.8, c)
			if bip { // and the other end
				e2 := gaugeA0 + gaugeSW*math.Max(0, math.Min(1, f-amt))
				disc(img, x+math.Cos(e2)*r, y+math.Sin(e2)*r, 2.8, c)
			}
		}
		// where the sound has it now
		if now, ok := u.modNow(key); ok && !free {
			nf := math.Max(0, math.Min(1, mm.frac(now)))
			an := gaugeA0 + gaugeSW*nf
			disc(img, x+math.Cos(an)*(r+6), y+math.Sin(an)*(r+6), 3.6, P.ground)
			disc(img, x+math.Cos(an)*(r+6), y+math.Sin(an)*(r+6), 2.6, P.fg)
		}
		// the depth; under the knob the route's source (ROUTES of every
		// source), else the other sources that reach it
		valCol := P.dim
		txt := "--"
		if amt != 0 {
			txt, valCol = fmt.Sprintf("%+.0f%%", amt*100), srcColor(src)
			if math.Abs(amt) < 0.1 {
				txt = fmt.Sprintf("%+.1f%%", amt*100)
			}
			if bip { // both ways around the knob: which way it starts first
				txt = "+-" + strings.TrimLeft(txt, "+-")
				if amt < 0 {
					txt = "-+" + strings.TrimLeft(txt, "+-")
				}
			}
		}
		if touched {
			valCol = sc
		}
		styled(img, cx, 133, txt, valCol, faceValue, 0)
		if a.view == asRoutes && a.all {
			label(img, cx, 116, fitLabel(strings.ToUpper(m.sourceName(src)), colW-12), srcColor(src), 0)
			continue
		}
		var others []string
		for _, rt := range m.Routes {
			if rt.Dst == key && rt.Src != src {
				others = append(others, strings.ToUpper(m.sourceName(rt.Src)))
			}
		}
		if len(others) > 0 {
			t := others[0]
			if len(others) > 1 {
				t += fmt.Sprintf(" +%d", len(others)-1)
			}
			label(img, cx, 116, fitLabel(t, colW-12), P.dim, 0)
		}
	}
	// the sources over the lower buttons: the chosen one filled, one with a
	// route on the encoders marked
	ids, more := u.assignSlots()
	here := map[string]bool{}
	for _, c := range cols {
		for _, rt := range m.Routes {
			if c.key != "" && rt.Dst == c.key {
				here[rt.Src] = true
			}
		}
	}
	rect(img, 0, botY, scrW, scrH-botY, cBlack)
	y, h := botY+3, scrH-botY-6
	for j, id := range ids {
		x, w := j*colW+7, colW-14
		name := fitLabel(strings.ToUpper(m.sourceName(id)), w-16)
		col := srcColor(id)
		strip := stripOf(img)
		switch {
		case id == a.src && strip: // the strip look: a plate, an underline in the source's colour, its name bright
			rect(img, x, y, w, h, cPlate)
			rect(img, x+6, y+h-2, w-12, 2, col)
			label(img, x+8, y+h-5, name, cFg, -1)
		case id == a.src:
			rect(img, x, y, w, h, col)
			label(img, x+8, y+h-3, name, cBlack, -1)
		default:
			label(img, x+8, y+h-3, name, col, -1)
		}
		if here[id] {
			c := col
			if id == a.src && !strip {
				c = cBlack
			}
			disc(img, float64(x+w-7), float64(y+h/2), 2.5, c)
		}
	}
	if more {
		arrowCell(img, 7, y+h/2, 1, cMod)
	}
}

// ---- Pung's LFOs, their settings (pungmod.go) -----------------------------------

// pmodLFOIndex: the chosen source's LFO (0, 1), or -1
func (u *surface) pmodLFOIndex() int {
	switch u.asg.src {
	case "p_lfo_a":
		return 0
	case "p_lfo_b":
		return 1
	}
	return -1
}

// pmodTurn: the LFO's settings on the first three encoders: its tempo
// division (Free: its own rate), its rate in Hz, its shape
func (u *surface) pmodTurn(enc, delta int) {
	i := u.pmodLFOIndex()
	d, _ := u.pungDevice()
	if i < 0 || d == nil || delta == 0 {
		return
	}
	d.s.pmod().update(func(c *pmodConf) {
		l := &c.LFO[i]
		switch enc {
		case 0:
			l.Div = max(0, min(len(pmodDivs)-1, l.Div+sign(delta)))
		case 1:
			if l.Div != 0 {
				l.Div = 0 // a rate of its own: free running from where it is
			}
			l.Rate = math.Max(0.02, math.Min(30, l.Rate*math.Pow(2, float64(delta)/24))) // an octave in 24 detents
		case 2:
			l.Shape = (l.Shape + sign(delta) + len(pmodShapes)) % len(pmodShapes)
		}
	})
	d.touch()
}

// drawPmodLFO: the LFO's three settings and its shape, playing
func (u *surface) drawPmodLFO(img *image.NRGBA, P *palette) {
	i := u.pmodLFOIndex()
	pm := u.pmodOf()
	if i < 0 || pm == nil {
		return
	}
	l := pm.conf.Load().LFO[i]
	rate := fmt.Sprintf("%.2f HZ", l.Rate)
	if l.Rate >= 10 {
		rate = fmt.Sprintf("%.1f HZ", l.Rate)
	}
	rateCol := P.fg
	if l.Div != 0 {
		rateCol = P.faint // the tempo sets it
	}
	items := []struct {
		name, val string
		col       color.NRGBA
	}{{"SYNC", strings.ToUpper(pmodDivs[max(0, min(len(pmodDivs)-1, l.Div))].name), P.fg}, {"RATE", rate, rateCol},
		{"SHAPE", strings.ToUpper(pmodShapes[max(0, min(len(pmodShapes)-1, l.Shape))]), P.fg}}
	for j, it := range items {
		cx := j*colW + colW/2
		nameCol := P.dim
		if u.touched == j {
			nameCol = P.fg
			rect(img, cx-16, 43, 32, 2, cPMod)
		}
		label(img, cx, 38, it.name, nameCol, 0)
		styled(img, cx, 92, fitLabel(it.val, colW-12), it.col, faceValue, 0)
	}
	if pm.emulated() && pmodHz(l) > pmodEmuSmoothHz {
		// an emulated synth takes about 50 changes a second: a faster sweep steps
		label(img, 3*colW/2, 127, fitLabel("STEPS: AN EMULATOR TAKES 50 CHANGES A SECOND", 3*colW-16), P.dim, 0)
	}
	// the shape over a cycle, where it is now
	x0, w, cy, hh := 3*colW+20, 5*colW-40, 82, 40.0
	rect(img, x0, cy, w, 1, P.faint)
	for k := 0; k <= w; k++ {
		ph := float64(k) / float64(w)
		v := pmodShape(l.Shape, ph, math.Sin(ph*37)) // Random: a picture of steps
		if l.Shape == 4 {
			v = math.Sin(math.Floor(ph*6) * 2.1)
		}
		disc(img, float64(x0+k), float64(cy)-v*hh, 1.2, P.mix(cPMod, 0.55))
	}
	ph := math.Float64frombits(pm.phase[i].Load())
	v := math.Float64frombits(pm.src[i].Load())
	disc(img, float64(x0)+ph*float64(w), float64(cy)-v*hh, 4, cPMod)
}
