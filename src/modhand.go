package main

// modhand.go: modulation made and read where it acts, on an instrument's strips (site/docs/MODULATION.md, "Routes").
//
// A source in the hand. "Touch a control" (a cell a page names "arm:<source>", a place a picture gives with
// g.grip(..., {arm: source}), the page's own calls) puts a source into the player's hand: every strip of the device
// marks what it can move, and turning a control sets how far the source moves it, heard at once; the control itself
// stays where it is. Done, Escape, the same place pressed again, or a minute and a half without a touch puts it down.
// It is the device's, not a strip's: the strips are windows of their own (strips.go), and the source is armed in one
// and used in another.
//
// What moves a control. A module that answers get_param("mod_live") says for each control something moves from where to
// where all of it together can take it and where every sounding voice has it now: {"cutoff": [lo, hi, voice, voice...]},
// in the control's own units. The knob draws both: the band beside its arc, a tick a voice. A page may ask for one
// control's card (GET .../strips/moves): each source that moves it, with its depth and the rest of the route.

import (
	"encoding/json"
	"fmt"
	"image/color"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	armKey   = "arm:"  // a cell of a strip's row that arms a source: "arm:lfo2"
	doKey    = "do:"   // a cell that presses: "do:trim_shuffle|Shuffle" gives the control 1 (its name over the button, the word on it)
	gotoKey  = "goto:" // a cell that shows a control on the panel: "goto:hand" (the route in hand's), "goto:cutoff"
	handRest = 90 * time.Second
	handStep = 1.0 / 100 // a detent's part of a depth, as in ASSIGN; with Shift a quarter of it
)

// cellKey: a key a page may name in its row that is no parameter of the module's
func cellKey(k string) bool {
	return strings.HasPrefix(k, armKey) || strings.HasPrefix(k, gotoKey) || strings.HasPrefix(k, doKey)
}

// modHand: the source in the player's hand, and the depth last turned with it
type modHand struct {
	Src, Name string
	Dst       string
	DstName   string
	Amount    float64
	Routes    int // how many controls the source moves
	at        time.Time
}

// hand: the source in the hand, or nil
func (d *device) hand() *modHand {
	h := d.inHand.Load()
	if h == nil || time.Since(h.at) > handRest {
		return nil
	}
	return h
}

// arm: src into the hand ("" puts down what is in it). false: the instrument has no such source
func (d *device) arm(src string) bool {
	defer d.modSaid()
	if src == "" {
		d.inHand.Store(nil)
		return true
	}
	m := modMapOf(d.s, d.c.component())
	for _, s := range m.Sources {
		if s.ID == src {
			d.inHand.Store(&modHand{Src: src, Name: s.Name, Routes: m.from(src), at: time.Now()})
			return true
		}
	}
	return false
}

// modSaid: something of the modulation changed: every window of the device reads it again and draws
func (d *device) modSaid() {
	d.modGen.Add(1)
	d.redraw()
}

// redraw: every window of the device draws
func (d *device) redraw() {
	if l := d.win.Load(); l != nil {
		for _, w := range *l {
			w.u.dirty.Store(true)
			w.u.wake()
		}
	}
}

// from: how many controls a source moves
func (m *modMap) from(src string) (n int) {
	for _, r := range m.Routes {
		if r.Src == src && r.Amount != 0 {
			n++
		}
	}
	return n
}

// handOf: the hand of the device a strip shows, or nil. Only in a window's strips: the Push has ASSIGN.
func (u *surface) handOf() *modHand {
	if u.win == nil || u.look != lookStrip {
		return nil
	}
	return u.win.hand()
}

// handReaches: the source in the hand may move key. Caller holds u.mu.
func (u *surface) handReaches(h *modHand, cm *compMeta, key string) bool {
	m := u.readModMap(false)
	return h != nil && m != nil && key != "" && m.reaches(cm, h.Src, key)
}

// handSet: the depth from the source in the hand to key, -1..1. Caller holds u.mu.
func (u *surface) handSet(h *modHand, cm *compMeta, key string, amount float64, held bool) {
	m := u.readModMap(false)
	if m == nil {
		return
	}
	amount = math.Round(math.Max(-1, math.Min(1, amount))*1000) / 1000
	was := m.route(h.Src, key)
	if was == nil && amount == 0 || was != nil && was.Amount == amount && (amount != 0 || held) {
		return
	}
	var bip *bool
	if was != nil {
		bip = was.Bipolar
	} else if isPungSource(h.Src) && strings.HasPrefix(h.Src, "p_lfo") {
		both := true
		bip = &both // (an LFO of Pung's swings both ways about the knob, as the instrument's own do)
	}
	if was != nil {
		was.Amount = amount // (kept at nothing while the hand is on it: a depth on its way through nothing is not a route gone)
	} else {
		m.set(h.Src, key, amount)
		if r := m.route(h.Src, key); r != nil {
			r.Bipolar = bip
		}
		u.asg.pending, u.asg.pendingAt = &modRoute{Src: h.Src, Dst: key}, time.Now()
	}
	if amount == 0 && !held {
		m.set(h.Src, key, 0)
		u.clearPending(h.Src, key)
	}
	u.assignSendKeep(h.Src, key, amount, bip, amount == 0 && held && m.Full)
	n := *h
	n.Dst, n.DstName, n.Amount, n.Routes, n.at = key, key, amount, m.from(h.Src), time.Now()
	if mm := cm.Params[key]; mm != nil {
		n.DstName = mm.Name
	} else if s := m.Names[key]; s != "" {
		n.DstName = s
	}
	u.win.inHand.Store(&n)
	u.dirty.Store(true)
}

// handTurn: a control turned with a source in the hand. true: the turn was a depth (or nothing). Caller holds u.mu.
func (u *surface) handTurn(enc, delta int) bool {
	h := u.handOf()
	if h == nil || u.sel {
		return false
	}
	_, cm, b := u.currentBank()
	keys := u.encKeys(b)
	if cm == nil || enc >= len(keys) || keys[enc] == "" || !u.handReaches(h, cm, keys[enc]) {
		return false // (a list, a switch, the source's own rate: turned as ever)
	}
	step := handStep
	if u.shift {
		step /= 4
	}
	u.handSet(h, cm, keys[enc], u.asg.m.amount(h.Src, keys[enc])+float64(delta)*step, true)
	return true
}

// handLetGo: the pointer let go of a control: a depth of nothing is a route gone. Caller holds u.mu.
func (u *surface) handLetGo() {
	h := u.handOf()
	if h == nil || h.Dst == "" || h.Amount != 0 || u.asg.m == nil {
		return
	}
	if r := u.asg.m.route(h.Src, h.Dst); r != nil && r.Amount == 0 {
		if _, cm, _ := u.currentBank(); cm != nil {
			u.handSet(h, cm, h.Dst, 0, false)
		}
	}
}

// scrubTo: what a pointer holds that is no control, an LFO's playhead: the module told where it is. Caller holds u.mu.
func (u *surface) scrubTo(gr *winGrab) {
	d, prefix := u.pungDevice()
	if d == nil {
		return
	}
	u.assignSay(assignWrite{d, prefix + ":" + gr.g.Hold, strconv.FormatFloat(gr.fx-math.Floor(gr.fx), 'f', 4, 64)})
	if u.win != nil && gr.g.Src != "" {
		if was := u.win.inScrub.Load(); was == nil || *was != gr.g.Src {
			src := gr.g.Src
			u.win.inScrub.Store(&src)
			u.win.redraw()
		}
	}
	u.held = map[string]any{"key": gr.g.Hold, "at": gr.fx}
	u.dirty.Store(true)
}

// scrubDone: let go: the LFO runs on from where it is. Caller holds u.mu.
func (u *surface) scrubDone(gr *winGrab) {
	u.held = nil
	d, prefix := u.pungDevice()
	if d == nil {
		return
	}
	u.assignSay(assignWrite{d, prefix + ":" + gr.g.Hold, ""})
	if u.win != nil {
		u.win.inScrub.Store(nil)
		u.win.redraw()
	}
}

// scrubOf: the source whose playhead is held, as a hand for the cells it moves; nil: none
func (u *surface) scrubOf() *modHand {
	if u.win == nil || u.look != lookStrip {
		return nil
	}
	src := u.win.inScrub.Load()
	m := u.readModMap(false)
	if src == nil || m == nil {
		return nil
	}
	return &modHand{Src: *src, Name: m.sourceName(*src)}
}

// handClear: a double click with a source in the hand: its route to the control in this column is gone. true: it was
// the hand's to answer. Caller holds u.mu.
func (u *surface) handClear(enc int) bool {
	h := u.handOf()
	_, cm, b := u.currentBank()
	keys := u.encKeys(b)
	if h == nil || cm == nil || enc >= len(keys) || !u.handReaches(h, cm, keys[enc]) {
		return false
	}
	u.handSet(h, cm, keys[enc], 0, false)
	return true
}

// armSrc: the source an "arm:" cell takes into the hand: the one it names, or ("arm:look") the one its page looks at
func (u *surface) armSrc(key string) string {
	src := strings.TrimPrefix(key, armKey)
	if k, ok := strings.CutPrefix(src, "look:"); ok {
		if m := u.readModMap(false); m != nil {
			return m.Looks[k]
		}
		return ""
	}
	if src == "look" {
		if m := u.readModMap(false); m != nil {
			return m.Look
		}
		return ""
	}
	return src
}

// cellGo: a tap on a cell that is no parameter. Caller holds u.mu; what it sets off runs beside it. true: it was one.
func (u *surface) cellGo(key string) bool {
	d := u.win
	switch {
	case d == nil:
		return cellKey(key)
	case strings.HasPrefix(key, armKey):
		u.asg.readAt = time.Time{} // (what is looked at may just have changed)
		src := u.armSrc(key)
		if h := d.hand(); h != nil && h.Src == src {
			src = ""
		}
		go d.arm(src)
		return true
	case strings.HasPrefix(key, doKey):
		k, _, _ := strings.Cut(key[len(doKey):], "|")
		if pd, prefix := u.pungDevice(); pd != nil {
			u.assignSay(assignWrite{pd, prefix + ":" + k, "1"})
		}
		return true
	case strings.HasPrefix(key, gotoKey):
		dst := key[len(gotoKey):]
		if m := u.readModMap(false); dst == "hand" {
			dst = ""
			if m != nil && m.Hand != nil {
				dst = m.Hand.Dst
			}
		}
		if dst != "" {
			go u.h.showControl(d, dst)
		}
		return true
	}
	return false
}

// showControl: the strip that holds a control, on the control's page; a page of strips that does not show it brings it in
func (h *Host) showControl(d *device, key string) {
	w0 := h.winViewFor(d)
	w0.u.mu.Lock()
	p, cm, _ := w0.u.currentBank()
	comp, tab := "", 0
	if cm != nil {
		for _, c := range stripComps(cm, p.Name) {
			for i, t := range w0.u.stripTabs(p, cm, c) {
				for _, k := range t.keys {
					if k == key && comp == "" {
						comp, tab = stripID(c.id), i
					}
				}
			}
		}
	}
	w0.u.mu.Unlock()
	if comp == "" {
		return
	}
	d.stripTab.Store(comp, tab)
	b, _ := json.Marshal(map[string]any{"comp": comp, "key": key})
	if l := d.win.Load(); l != nil {
		for _, w := range *l {
			w.u.mu.Lock()
			if w.u.only == comp && w.u.strip.on {
				w.u.stripGo(tab)
				w.u.seek, w.u.seekAt = key, time.Now()
			}
			w.u.mu.Unlock()
			w.u.wake()
			w.tell("goto", b)
		}
	}
}

// tell: a word to the pages at this view (not one that is behind)
func (w *winView) tell(event string, data []byte) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for s := range w.subs {
		select {
		case s.ch <- winMsg{event, data}:
		default:
		}
	}
}

// cardAsked: a control's card wanted (the other button; a finger held still): said to the page. true: there is a control
// there that something can move
func (w *winView) cardAsked(zone string, i int, x, y float64) bool {
	u := w.u
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.look != lookStrip || u.view != "chain" || u.win == nil {
		return false
	}
	_, cm, b := u.currentBank()
	key := ""
	if zone == "enc" {
		if keys := u.encKeys(b); i >= 0 && i < len(keys) {
			key = keys[i]
		}
	} else if h := u.ptrHeld; h != nil {
		key = h.KX
		if key == "" || u.ptrKey == h.KY && h.KY != "" {
			key = h.KY
		}
	}
	m := u.readModMap(false)
	if cm == nil || m == nil || cm.Params[key] == nil || !assignable(cm, m, key) || !m.any(cm, key) {
		return false
	}
	data, _ := json.Marshal(map[string]any{"key": key, "x": math.Round(x), "y": math.Round(y)})
	go w.tell("card", data)
	return true
}

// any: some source of the instrument's or of Pung's may move key
func (m *modMap) any(cm *compMeta, key string) bool {
	for _, s := range m.Sources {
		if m.reaches(cm, s.ID, key) {
			return true
		}
	}
	return false
}

// ---- where the voices have it ------------------------------------------------------------

// modReach: how far everything the instrument has moves a control, and where each voice has it (the control's own units)
type modReach struct {
	Lo, Hi float64
	Voices []float64
}

// parseModLive: {"cutoff": [lo, hi, voice, ...]}
func parseModLive(raw string) map[string]modReach {
	var m map[string][]float64
	if json.Unmarshal([]byte(raw), &m) != nil {
		return nil
	}
	out := make(map[string]modReach, len(m))
	for k, v := range m {
		if len(v) >= 2 {
			out[k] = modReach{v[0], v[1], v[2:]}
		}
	}
	return out
}

// reachIn: a reach in parts of a control's range
func reachIn(m *paramMeta, q modReach) (lo, hi float64, voices []float64) {
	f := func(x float64) float64 {
		return math.Max(0, math.Min(1, m.frac(strconv.FormatFloat(x, 'f', -1, 64))))
	}
	lo, hi = f(q.Lo), f(q.Hi)
	if lo > hi {
		lo, hi = hi, lo
	}
	for _, x := range q.Voices {
		voices = append(voices, f(x))
	}
	return lo, hi, voices
}

// withReach: each value the instrument moves gets how far and where its voices have it. Caller holds u.mu.
func (u *surface) withReach(vals map[string]ovValue, cm *compMeta) {
	if u.modPrefix == "" || len(u.liveOut.Reach) == 0 {
		return
	}
	for k, e := range vals {
		q, ok := u.liveOut.Reach[u.modPrefix+":"+k]
		m := cm.Params[k]
		if !ok || m == nil || m.Type == "enum" || m.Max <= m.Min {
			continue
		}
		e.ModLo, e.ModHi, e.Voices = reachIn(m, q)
		e.HasMod = e.ModHi-e.ModLo >= 0.004
		vals[k] = e
	}
}

// pungInfo: Pung's own routes on the shown component, for a picture (v.$pung). Caller holds u.mu.
func (u *surface) pungInfo() []map[string]any {
	out := []map[string]any{}
	d, prefix := u.pungDevice()
	if d == nil || d.s == nil {
		return out
	}
	pm := d.s.pm.Load()
	if pm == nil {
		return out
	}
	_, rs := pm.mapFor(prefix)
	for _, r := range rs {
		q := map[string]any{"source": r.Src, "name": pungSourceName(r.Src), "key": r.Dst, "amount": r.Amount, "both": r.Bipolar != nil && *r.Bipolar}
		if !pm.unheard.Load() {
			q["now"] = math.Round(pm.srcVal(r.Src)*100) / 100
		} else {
			q["now"] = 0.0
		}
		out = append(out, q)
	}
	return out
}

func pungSourceName(id string) string {
	for _, s := range pmodSources {
		if s.ID == id {
			return s.Name
		}
	}
	return id
}

// ---- a control's card -------------------------------------------------------------------

type moveRow struct {
	Src     string  `json:"src"`
	Name    string  `json:"name"`
	Pung    bool    `json:"pung,omitempty"`
	Amount  float64 `json:"amount"`
	By      string  `json:"by,omitempty"`
	All     bool    `json:"all"`
	On      bool    `json:"on"`
	Bipolar *bool   `json:"bipolar,omitempty"`
	// Key: its depth is a knob of the panel's own: that knob, by its name, its value and its range
	Key   string  `json:"key,omitempty"`
	Knob  string  `json:"knob,omitempty"`
	Value float64 `json:"value,omitempty"`
	Min   float64 `json:"min,omitempty"`
	Max   float64 `json:"max,omitempty"`
}

type moveSrc struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Pung bool   `json:"pung,omitempty"`
}

type movesDoc struct {
	OK      bool      `json:"ok"`
	Key     string    `json:"key"`
	Name    string    `json:"name"`
	Section string    `json:"section"`
	Full    bool      `json:"full"` // its routes have a second source, a say for all or each voice, and a switch
	Routes  []moveRow `json:"routes"`
	Sources []moveSrc `json:"sources"` // what may be added
	Scalers []moveSrc `json:"scalers"`
	Now     *moveNow  `json:"now"`
}

// moveNow: what moves on the card: the control's setting, its band, its voices; and those in words
type moveNow struct {
	Key    string    `json:"key"`
	Frac   float64   `json:"frac"`
	Text   string    `json:"text"`
	Unit   string    `json:"unit"`
	Lo     float64   `json:"lo"`
	Hi     float64   `json:"hi"`
	Has    bool      `json:"has"`
	PLo    float64   `json:"plo"`
	PHi    float64   `json:"phi"`
	PHas   bool      `json:"phas"`
	Voices []float64 `json:"voices"`
	Range  string    `json:"range"` // from where to where the voices have it now ("3.75 kHz - 11.2 kHz")
	Mid    float64   `json:"mid"`   // where its arc begins (a control that swings about a middle)
}

// movesNow: the moving part of a control's card
func (h *Host) movesNow(d *device, key string) *moveNow {
	w := h.winViewFor(d)
	w.u.mu.Lock()
	defer w.u.mu.Unlock()
	p, cm, _ := w.u.currentBank()
	if cm == nil || cm.Params[key] == nil {
		return nil
	}
	m, comp := cm.Params[key], d.c.component()
	raw, ok := d.s.Get(comp + ":" + key)
	_ = p
	e := ovValuesOf(cm, []string{key}, func(string) (string, bool) { return raw, ok })[key]
	n := &moveNow{Key: key, Frac: e.Frac, Text: unPM(strings.TrimSpace(e.Display)), Unit: e.Unit, Voices: []float64{}}
	if n.Unit == "" {
		n.Text, n.Unit = splitUnit(n.Text)
	}
	if bipolar(m) {
		n.Mid = bipolarMid(m)
	}
	if live, ok := d.s.Get(comp + ":mod_live"); ok {
		if q, ok := parseModLive(live)[key]; ok {
			n.Lo, n.Hi, n.Voices = reachIn(m, q)
			n.Has = true
			if n.Voices == nil {
				n.Voices = []float64{}
			}
			if len(q.Voices) > 0 {
				lo, hi := math.Inf(1), math.Inf(-1)
				for _, x := range q.Voices {
					lo, hi = math.Min(lo, x), math.Max(hi, x)
				}
				say := func(x float64) string {
					v := ovValuesOf(cm, []string{key}, func(string) (string, bool) { return strconv.FormatFloat(x, 'f', 4, 64), true })[key]
					return unPM(strings.TrimSpace(v.Display + " " + v.Unit))
				}
				if n.Range = say(lo); say(hi) != n.Range {
					n.Range += " \u2013 " + say(hi)
				}
			}
		}
	}
	if lo, hi, ok := d.s.pm.Load().rangeOf(comp+":"+key, n.Frac); ok {
		n.PLo, n.PHi, n.PHas = lo, hi, true
	}
	return n
}

func (h *Host) movesDoc(d *device, key string) *movesDoc {
	now := h.movesNow(d, key)
	if now == nil {
		return nil
	}
	comp := d.c.component()
	mm := modMapOf(d.s, comp)
	w := h.winViewFor(d)
	w.u.mu.Lock()
	defer w.u.mu.Unlock()
	p, cm, _ := w.u.currentBank()
	doc := &movesDoc{OK: true, Key: key, Name: cm.Params[key].Name, Full: mm.Full, Routes: []moveRow{}, Sources: []moveSrc{}, Scalers: []moveSrc{}, Now: now}
	for _, c := range stripComps(cm, p.Name) {
		for _, b := range c.banks {
			for _, k := range cm.Banks[b].Keys {
				if k == key && doc.Section == "" {
					doc.Section = c.label
				}
			}
		}
	}
	for _, k := range mm.Knobs { // the panel's own depths first: they are what a player turned before any route
		m := cm.Params[k.Key]
		if k.Dst != key || m == nil {
			continue
		}
		raw, _ := d.s.Get(comp + ":" + k.Key)
		v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
		if err != nil || v == 0 {
			continue
		}
		doc.Routes = append(doc.Routes, moveRow{Src: k.Src, Name: mm.sourceName(k.Src), On: true, Key: k.Key, Knob: m.Name, Value: v, Min: m.Min, Max: m.Max, Amount: m.frac(raw)})
	}
	has := map[string]bool{}
	for _, r := range mm.Routes {
		if r.Dst != key || r.Amount == 0 && (r.On == nil || *r.On) && !mm.Full {
			continue
		}
		has[r.Src] = true
		q := moveRow{Src: r.Src, Name: mm.sourceName(r.Src), Pung: isPungSource(r.Src), Amount: r.Amount, By: r.By, On: r.On == nil || *r.On, Bipolar: r.Bipolar}
		if r.All != nil {
			q.All = *r.All
		}
		doc.Routes = append(doc.Routes, q)
	}
	for _, s := range mm.Sources {
		q := moveSrc{s.ID, s.Name, isPungSource(s.ID)}
		if !has[s.ID] && mm.reaches(cm, s.ID, key) {
			doc.Sources = append(doc.Sources, q)
		}
		if mm.Full && !q.Pung {
			doc.Scalers = append(doc.Scalers, q)
		}
	}
	return doc
}

// moveSet: one route to key changed from its card
type moveSet struct {
	Key    string   `json:"key"`
	Src    string   `json:"src"`
	Amount *float64 `json:"amount"`
	By     *string  `json:"by"`
	All    *bool    `json:"all"`
	On     *bool    `json:"on"`
	Remove bool     `json:"remove"`
}

func (h *Host) moveSet(d *device, in moveSet) string {
	comp := d.c.component()
	mm := modMapOf(d.s, comp)
	was := mm.route(in.Src, in.Key)
	amount := 0.0
	if was != nil {
		amount = was.Amount
	}
	if in.Amount != nil {
		amount = math.Max(-1, math.Min(1, *in.Amount))
	}
	if in.Remove {
		amount = 0
	}
	h.winViewFor(d).u.mu.Lock()
	_, cm, _ := h.winViewFor(d).u.currentBank()
	h.winViewFor(d).u.mu.Unlock()
	if cm == nil {
		return "the instrument is not ready"
	}
	if !in.Remove {
		if why := modRefusal(cm, mm, in.Src, in.Key); why != "" {
			return why
		}
	}
	if was == nil && amount == 0 {
		return ""
	}
	defer d.modSaid()
	d.touch()
	if isPungSource(in.Src) {
		var bip *bool
		if both := was == nil && strings.HasPrefix(in.Src, "p_lfo"); both {
			bip = &both
		}
		if amount == 0 && !in.Remove {
			amount = 0.001 // (on its way through nothing: the row stays under the hand)
		}
		d.changingRoute(comp, in.Src, in.Key)
		pungRoute(d.s, comp, cm.Params[in.Key], was, in.Src, in.Key, amount, bip)
		return ""
	}
	q := modRoute{Src: in.Src, Dst: in.Key, Amount: math.Round(amount*1000) / 1000}
	if was != nil {
		q.Bipolar = was.Bipolar
	}
	if mm.Full {
		q.All, q.On, q.Keep = in.All, in.On, !in.Remove
		if in.By != nil {
			if q.By = *in.By; q.By == "" {
				q.By = "none"
			}
		}
	}
	b, _ := json.Marshal(q)
	d.SetOutside(comp+":mod_set", string(b))
	return ""
}

func (h *Host) modHandRoutes(mux *http.ServeMux) {
	read := func(w http.ResponseWriter, r *http.Request, to any) bool {
		if json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(to) != nil {
			fail(w, 400, "not JSON")
			return false
		}
		return true
	}
	mux.HandleFunc("POST /api/devices/{n}/strips/arm", func(w http.ResponseWriter, r *http.Request) {
		d, ok := h.deviceFromPath(w, r)
		var in struct {
			Src string `json:"src"`
		}
		if !ok || !read(w, r, &in) {
			return
		}
		if !d.arm(in.Src) {
			fail(w, 404, "no source %s", in.Src)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	})
	mux.HandleFunc("GET /api/devices/{n}/strips/moves", func(w http.ResponseWriter, r *http.Request) {
		d, ok := h.deviceFromPath(w, r)
		if !ok {
			return
		}
		doc := h.movesDoc(d, r.URL.Query().Get("key"))
		if doc == nil {
			fail(w, 404, "no such control")
			return
		}
		writeJSON(w, 200, doc)
	})
	mux.HandleFunc("POST /api/devices/{n}/strips/moves", func(w http.ResponseWriter, r *http.Request) {
		d, ok := h.deviceFromPath(w, r)
		var in moveSet
		if !ok || !read(w, r, &in) {
			return
		}
		if why := h.moveSet(d, in); why != "" {
			fail(w, 409, "%s", why)
			return
		}
		doc := h.movesDoc(d, in.Key)
		if doc == nil {
			fail(w, 404, "no such control")
			return
		}
		writeJSON(w, 200, doc)
	})
}

// handSaid: the hand for the page's bar
func (h *modHand) said() string {
	if h == nil {
		return "null"
	}
	b, _ := json.Marshal(map[string]any{"src": h.Src, "name": h.Name, "dst": h.DstName, "amount": handText(h.Amount), "routes": h.Routes, "pung": isPungSource(h.Src)})
	return string(b)
}

func handText(a float64) string {
	x := math.Round(a*1000) / 10
	if x == math.Trunc(x) {
		return fmt.Sprintf("%+.0f", x)
	}
	return fmt.Sprintf("%+.1f", x)
}

// ---- drawn --------------------------------------------------------------------------------

// sourceSign: a source's sign and number at x (its left) about cy; what it takes of the width
func (r *opRec) sourceSign(x, cy float64, h *modHand, c color.NRGBA) float64 {
	id := strings.TrimPrefix(h.Src, "p_")
	if strings.HasPrefix(id, "lfo") {
		pts := []float64{}
		for i := 0; i <= 12; i++ {
			t := float64(i) / 12
			pts = append(pts, x+t*11, cy-3.6*math.Sin(2*math.Pi*t))
		}
		r.curve(pts, 1.4, c, 0, 0)
		no := strings.ToUpper(strings.Trim(id[3:], "_"))
		return 14 + r.mono(x+14, cy+2.9, no, c, 8, 600, -1)
	}
	t := cutTo(strings.ToUpper(asciiOnly(h.Name)), 34, func(s string) float64 { return monoW(s, 7.4, 0) })
	return r.mono(x, cy+2.6, t, c, 7.4, 600, -1)
}

func handColor(src string) color.NRGBA {
	if isPungSource(src) {
		return cPMod
	}
	return cMod
}

// handCell: a control a source in the hand can move: its knob with the band, the source's sign, the depth and a bar of it
func (u *surface) handCell(r *opRec, x float64, m *paramMeta, key string, e ovValue, h *modHand, hot bool) {
	x0, c := x+rowInX, handColor(h.Src)
	rt := u.asg.m.route(h.Src, key)
	last := h.Dst == key
	if rt != nil || hot || last {
		ring := alpha(c, 0.7)
		if hot || last {
			ring = colInst
		}
		r.plate(x, stripRowY, stripCellW, stripRowH, stripCardR, csPlate, csPlate, ring)
	}
	r.knob(x0+rowKnobR, rowCY, 1, m, e, hot)
	vx := x0 + 2*rowKnobR + 6
	w := x + stripCellW - 8 - vx
	if rt == nil {
		ink := csFaint
		if hot {
			ink = csHot
		}
		r.arc(vx+w/2, rowCY, 5, 0, 2*math.Pi, 1.1, ink) // (a place for a route: nothing there yet)
		r.curve([]float64{vx + w/2 - 2.4, rowCY, vx + w/2 + 2.4, rowCY}, 1.1, ink, 0, 0)
		r.curve([]float64{vx + w/2, rowCY - 2.4, vx + w/2, rowCY + 2.4}, 1.1, ink, 0, 0)
		return
	}
	sw := r.sourceSign(vx, rowCY-5.5, h, c)
	ink := csInk
	if hot || last {
		ink = csHot
	}
	r.mono(vx+w, rowCY-1.2, handText(rt.Amount), ink, fitAt(handText(rt.Amount), w-sw-3, 11.4), 600, 1)
	y, mid := rowCY+8.5, vx+w/2
	at := mid + math.Max(-1, math.Min(1, rt.Amount))*w/2
	r.plate(vx, y-1, w, 2, 1, csTrack, csTrack, csNone)
	r.plate(math.Min(mid, at), y-1, math.Max(1.2, math.Abs(at-mid)), 2, 1, c, c, csNone)
	r.disc(at, y, 3.6, csBot)
	r.disc(at, y, 2.7, ink)
}

func fitAt(s string, w, size float64) float64 {
	for size > 7.4 && monoW(s, size, 0) > w {
		size -= 0.4
	}
	return size
}

// cellButton: a cell that is no parameter: "Touch a control", "Go to"
func (u *surface) cellButton(r *opRec, i int, key string) {
	x := stripPad + float64(i)*stripCellW
	x0, w := x+rowInX, stripCellW-rowInX-6
	name, text, on := "On the panel", "Go to", false
	if strings.HasPrefix(key, armKey) {
		name, text = "Route", "Touch a control"
		if h := u.handOf(); h != nil && h.Src == u.armSrc(key) {
			text, on = "Done", true
		}
	} else if strings.HasPrefix(key, doKey) {
		k, word, _ := strings.Cut(key[len(doKey):], "|")
		name, text = k, word
		if _, cm, _ := u.currentBank(); cm != nil && cm.Params[k] != nil {
			name = cm.Params[k].Name
		}
		if text == "" {
			text = name
		}
	} else if m := u.readModMap(false); key == gotoKey+"hand" && (m == nil || m.Hand == nil || m.Hand.Dst == "") {
		return // (no route in hand)
	}
	u.strip.hit(x, stripRowY-1.5, stripCellW, stripFootY-stripRowY, "enc", i)
	r.sans(x0, rowNameY, name, csInk2, 9.7, 600, -1)
	bg, ink := alpha(colInst, 0.18), csHot
	if on {
		bg, ink = colInst, csOnInst
	}
	r.plate(x0, rowCY-11.8, w, 23.6, 5.9, bg, bg, csNone)
	r.sans(x0+w/2, rowCY+3.6, fitSans(text, w-6, 10), ink, 10, 700, 0)
}

// ---- the same cells on a Push -------------------------------------------------------------

// cellRest: how long an encoder is still before a turn of it is a new one: one gesture does a cell's work once
const cellRest = 700 * time.Millisecond

// cellWords: what stands under an encoder that holds such a cell: its name, and what a turn does. "": nothing (no route in hand)
func (u *surface) cellWords(key string) (name, text string) {
	_, cm, _ := u.currentBank()
	switch {
	case strings.HasPrefix(key, armKey):
		return "Route it", "Turn: choose"
	case strings.HasPrefix(key, doKey):
		k, word, _ := strings.Cut(key[len(doKey):], "|")
		if word == "" && cm != nil && cm.Params[k] != nil {
			word = cm.Params[k].Name
		}
		if word == "" {
			word = k
		}
		return word, "Turn: do it"
	case strings.HasPrefix(key, gotoKey):
		dst, name := u.cellDst(key)
		if dst == "" {
			return "", ""
		}
		return "Go to", name
	}
	return "", ""
}

// cellDst: the control a "goto:" cell leads to, and its name; "": there is none now
func (u *surface) cellDst(key string) (dst, name string) {
	dst = key[len(gotoKey):]
	m := u.readModMap(false)
	if dst == "hand" {
		if dst = ""; m != nil && m.Hand != nil {
			dst = m.Hand.Dst
		}
	}
	if dst == "" {
		return "", ""
	}
	if _, cm, _ := u.currentBank(); cm != nil && cm.Params[dst] != nil {
		return dst, cm.Params[dst].Name
	}
	if m != nil && m.Names[dst] != "" {
		return dst, m.Names[dst]
	}
	return dst, dst
}

// cellTurn: a cell on a Push, where nothing is pressed under the picture: its encoder turned is the press, once a gesture. A source
// goes into ASSIGN, with the destinations that matter on the encoders; a button's control is given 1; "Go to" opens the
// page the control is on. (They stood there by their bare keys, "arm:lfo1", and a turn said READ ONLY, 2026-12-30.)
// Caller holds u.mu.
func (u *surface) cellTurn(enc int, key string) {
	now := time.Now()
	last := u.celled[enc&7]
	u.celled[enc&7] = now
	if now.Sub(last) < cellRest {
		return
	}
	switch {
	case strings.HasPrefix(key, armKey):
		u.asg.readAt = time.Time{} // (what is looked at may just have changed)
		src := u.armSrc(key)
		if src == "" {
			return
		}
		u.asg.src = src
		if u.segMode == segSelect {
			u.leaveSegments()
		}
		if u.assignEnter() {
			u.asg.view, u.asg.vpage = asMore, 0
		}
	case strings.HasPrefix(key, doKey):
		k, _, _ := strings.Cut(key[len(doKey):], "|")
		if pd, prefix := u.pungDevice(); pd != nil {
			u.assignSay(assignWrite{pd, prefix + ":" + k, "1"})
		}
	case strings.HasPrefix(key, gotoKey):
		dst, name := u.cellDst(key)
		if dst == "" {
			return
		}
		_, cm, _ := u.currentBank()
		for i, b := range cm.Banks {
			for _, k := range b.Keys {
				if k == dst {
					u.setBank(i)
					return
				}
			}
		}
		u.say(strings.ToUpper(name) + " HAS NO KNOB OF ITS OWN")
	}
}
