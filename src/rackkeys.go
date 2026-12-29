package main

// Pung's own keyboard, finger by finger (site/docs/KEYBOARD.md). A key that is only on or off is a call of its own
// (rack.note); here a finger is followed from its touch to its lift: which key, how hard, and how far it has bent the
// note since. A request carries what happened in order, for one or several fingers, and the hand that sent it.
//
// An instrument that reads MPE hears each finger on a channel of its own (2 to 15: 16 speaks for all in an upper zone) with its own bend. Any other hears
// one channel, on which the newest finger leads (mpefold.h). The bends come in semitones: how a semitone is written is
// known only here, 48 to a full bend for MPE's member channels (or what the instrument says of itself: note_bend), 2 on
// an ordinary channel; an instrument set to another range there bends as far as it was set.

import (
	"encoding/json"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	keysMPERange  = 48.0
	keysBendRange = 2.0
)

// keyEvent: what one finger did. On: it struck Note at Vel; else Off: it lifted; else it moved: its note is Bend semitones
// from where it is in tune, and where the hand plays them, its slide (CC 74, 64 in the middle) and its pressure are these.
type keyEvent struct {
	Finger string  `json:"f"`
	Note   int     `json:"note"`
	Vel    int     `json:"vel"`
	On     bool    `json:"on"`
	Off    bool    `json:"off"`
	Bend   float64 `json:"bend"`
	Slide  *int    `json:"slide"` // 0 to 127; nil: this hand plays none
	Press  *int    `json:"press"`
}

type keyFinger struct {
	note, ch int
	mpe      bool // as it was struck: it is let go the same way
	chain    int
	bend     int // the 14 bits last sent
	slide    int // and these; -1: never
	press    int
	up       bool    // no finger is on it: it is kept (keyHand)
	rng      float64 // semitones to a full bend, as it was struck
}

// keyHands: the fingers down on this rack's own keyboards, and the notes they left sounding.
type keyHands struct {
	mu     sync.Mutex
	down   map[string]*keyFinger
	order  []string          // the ids of down, the oldest first
	next   int               // the member channel tried first: the one longest free, so a release keeps its bend
	folded map[int]*midiFold // per chain, for an instrument on one channel
	hands  map[string]*keyHand
	tone   map[int]*keyTone // per chain, where a hand slides or presses
}

// keyHand: how one keyboard keeps its notes. Pung keeps them, not the instrument: it is the same with every one of them.
type keyHand struct {
	hold    string // see keyHolds
	sustain bool   // the pedal: what is let go sounds until it is let up
}

// keyTone: what Pung does itself with a hand's slide and pressure on a chain, because the sound does nothing with them.
type keyTone struct {
	slot         int
	slide, press bool // Pung's to do
	s, p         float64
	looked       time.Time // when the sound was last asked (another may have been loaded since)
}

// keyHolds: off; on: a key sounds until it is pressed again; one: until another is pressed; next: what was played together
// sounds until something new is played with no finger down.
var keyHolds = map[string]bool{"off": true, "on": true, "one": true, "next": true}

// keyMsg: a message for a chain (0: every chain).
type keyMsg struct {
	chain int
	msg   []byte
}

func (k *keyHands) hand(id string) *keyHand {
	if k.hands == nil {
		k.hands, k.down, k.folded = map[string]*keyHand{}, map[string]*keyFinger{}, map[int]*midiFold{}
	}
	h := k.hands[id]
	if h == nil {
		h = &keyHand{hold: "off"}
		k.hands[id] = h
	}
	return h
}

func (h *keyHand) keeps() bool { return h.sustain || h.hold != "off" }

// put: a message of a finger's, on its own channel, or folded into the one the instrument hears.
func (k *keyHands) put(out *[]keyMsg, chain int, mpe bool, m ...byte) {
	if mpe {
		*out = append(*out, keyMsg{chain, m})
		return
	}
	if k.folded[chain] == nil {
		k.folded[chain] = newMidiFold()
	}
	for _, x := range k.folded[chain].say(m, 0) {
		*out = append(*out, keyMsg{chain, x})
	}
}

func (k *keyHands) end(out *[]keyMsg, id string) {
	if f := k.down[id]; f != nil {
		k.put(out, f.chain, f.mpe, 0x80|byte(f.ch), byte(f.note), 64)
		delete(k.down, id)
		k.order = slices.DeleteFunc(k.order, func(s string) bool { return s == id })
	}
}

// letGo ends a hand's notes: those no finger is on, or (all) every one. note: that one only; -1: any.
func (k *keyHands) letGo(out *[]keyMsg, hand string, all bool, note int) (n int) {
	for _, id := range slices.Clone(k.order) {
		if f := k.down[id]; strings.HasPrefix(id, hand+"/") && (all || f.up) && (note < 0 || f.note == note) {
			k.end(out, id)
			n++
		}
	}
	return n
}

// set: how a hand keeps its notes from now on ("" and nil: as before).
func (k *keyHands) set(hand, hold string, sustain *bool) (out []keyMsg) {
	h := k.hand(hand)
	if keyHolds[hold] {
		h.hold = hold
	}
	if sustain != nil {
		h.sustain = *sustain
	}
	if !h.keeps() {
		k.letGo(&out, hand, false, -1)
	}
	return out
}

// wheel: the bend (-1 to 1, of the instrument's own range) and the mod wheel, for every note.
func (k *keyHands) wheel(hand string, chain int, mpe bool, bend, mod *float64) (out []keyMsg) {
	k.hand(hand)
	if bend != nil {
		b := bend14(*bend, 1)
		k.put(&out, chain, mpe, 0xE0, byte(b&127), byte(b>>7))
	}
	if mod != nil {
		k.put(&out, chain, mpe, 0xB0, 1, byte(clampi(int(math.Round(*mod*127)), 0, 127)))
	}
	return out
}

func bend14(semis, rng float64) int {
	return clampi(int(math.Round(8192+semis/rng*8192)), 0, 16383)
}

// play turns one event into messages. mpe: how that chain hears now.
func (k *keyHands) play(hand string, chain int, mpe bool, rng float64, e keyEvent) (out []keyMsg) {
	h := k.hand(hand)
	id := hand + "/" + e.Finger
	f := k.down[id]
	bend := func(f *keyFinger, semis float64, always bool) {
		if b := bend14(semis, f.rng); b != f.bend || always {
			f.bend = b
			k.put(&out, f.chain, f.mpe, 0xE0|byte(f.ch), byte(b&127), byte(b>>7))
		}
	}
	touch := func(f *keyFinger, always bool) {
		if e.Press != nil || always {
			p := 0
			if e.Press != nil {
				p = clampi(*e.Press, 0, 127)
			}
			if p != f.press || always {
				f.press = p
				k.put(&out, f.chain, f.mpe, 0xD0|byte(f.ch), byte(p))
			}
		}
		if e.Slide != nil {
			if s := clampi(*e.Slide, 0, 127); s != f.slide {
				f.slide = s
				k.put(&out, f.chain, f.mpe, 0xB0|byte(f.ch), 74, byte(s))
			}
		}
	}
	switch {
	case e.On:
		if e.Note < 0 || e.Note > 127 || f != nil {
			return nil // (a finger is one key at a time: it lifts first)
		}
		switch {
		case h.hold == "one", h.hold == "next" && !k.touched(hand):
			k.letGo(&out, hand, false, -1)
		case k.letGo(&out, hand, false, e.Note) > 0 && h.hold == "on":
			return out // the key that was kept, pressed again: let go, and nothing struck
		}
		f = &keyFinger{note: e.Note, mpe: mpe, chain: chain, ch: k.channel(), rng: keysBendRange, slide: -1}
		if mpe {
			f.rng = keysMPERange
			if rng > 0 {
				f.rng = rng
			}
		}
		k.down[id] = f
		k.order = append(k.order, id)
		bend(f, e.Bend, true) // before the note, so it begins where it is meant to
		touch(f, mpe || e.Press != nil)
		k.put(&out, f.chain, f.mpe, 0x90|byte(f.ch), byte(f.note), byte(clampi(e.Vel, 1, 127)))
	case f == nil || f.up:
		return out
	case e.Off:
		if h.keeps() {
			f.up = true
		} else {
			k.end(&out, id)
		}
	default:
		bend(f, e.Bend, false)
		touch(f, false)
	}
	if !e.Off {
		k.feel(chain, e)
	}
	return out
}

// feel: the newest finger's slide and pressure, for the tone behind the instrument. It stays as the finger left it: a
// note that is held or dies away keeps its colour, and the next finger brings its own.
func (k *keyHands) feel(chain int, e keyEvent) {
	t := k.tone[chain]
	if t == nil {
		return
	}
	if e.Slide != nil && t.slide {
		if t.s = float64(*e.Slide-64) / 63; t.s < -1 {
			t.s = -1
		}
	}
	if e.Press != nil && t.press {
		t.p = float64(*e.Press) / 127
	}
}

// touched: a finger of this hand is on a key.
func (k *keyHands) touched(hand string) bool {
	for id, f := range k.down {
		if !f.up && strings.HasPrefix(id, hand+"/") {
			return true
		}
	}
	return false
}

// channel: a member channel no finger is on, going round; with fourteen down, the next all the same.
func (k *keyHands) channel() int {
	used := map[int]bool{}
	for _, f := range k.down {
		used[f.ch] = true
	}
	for range 14 {
		c := 1 + k.next%14
		k.next++
		if !used[c] {
			return c
		}
	}
	return 1 + k.next%14
}

// chainExpression: how a chain's instrument hears single fingers: "on", "off" (it can, its own switch is off) or
// "none". A MIDI effect in front plays its own notes, so nothing of a finger is left behind it.
func (r *rack) chainExpression(id int) (state string, d *device, key string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.chains {
		if c.ID != id {
			continue
		}
		for _, rd := range c.Devices {
			switch {
			case rd.Kind == "midi_fx" && !rd.Bypass:
				return "none", nil, ""
			case rd.Kind == "instrument" && rd.d != nil && rd.d.c != nil && rd.d.c.inCh < 0:
				d = rd.d
			}
		}
	}
	if d == nil {
		return "none", nil, ""
	}
	return "on", d, ""
}

// soundUses: whether the sound does something of its own with slide and with pressure, as far as it says: its own
// modulation (mod_map) has a route from it that is on, or one of its controls for it stands at more than nothing.
// said: the instrument's own answer for all of a sound (expression_used: "slide", "press", "slide press" or "none"; the
// family's have it, whose map is one layer's); it settles it. "": an instrument that knows no such key.
func soundUses(said, modMap string, params map[string]string) (slide, press bool) {
	if w := strings.Fields(said); len(w) > 0 {
		return slices.Contains(w, "slide"), slices.Contains(w, "press")
	}
	if m := parseModMap(modMap); m != nil {
		for _, r := range m.Routes {
			if r.Amount == 0 || r.On != nil && !*r.On {
				continue
			}
			name := r.Src + " " + m.sourceName(r.Src)
			slide = slide || slideSource.MatchString(name)
			press = press || pressSource.MatchString(name)
		}
	}
	for key, v := range params {
		if n, err := strconv.ParseFloat(strings.Fields(v + " x")[0], 64); err == nil && math.Abs(n) > 1e-3 {
			press = press || pressControl(key)
			slide = slide || slideControl.MatchString(key)
		}
	}
	return slide, press
}

var (
	slideSource  = regexp.MustCompile(`(?i)\b(slide|timbre|cc ?74|mpe_?y)\b`)
	pressSource  = regexp.MustCompile(`(?i)\b(press|pressure|aftertouch|poly_?at|chan_?at|at)\b`)
	slideControl = regexp.MustCompile(`(^|_)(slide|cc74)_(bright|cut|cutoff|depth|amt|amount)$`)
	atControl    = regexp.MustCompile(`(^|_)(at|press|pressure|aftertouch)_(cut|cutoff|bright|vib|vibrato|wave|bow|bend|vol|volume|depth|amt|amount)$`)
	atChoice     = regexp.MustCompile(`preset|dest|target|routing|_src`)
)

func pressControl(key string) bool { return atControl.MatchString(key) && !atChoice.MatchString(key) }

// toneFor: whether Pung makes a hand's slide and pressure heard on a chain itself. Asks the instrument, so never with the
// rack's or the hands' lock held.
func (r *rack) toneFor(chain int, slide, press bool) *keyTone {
	r.mu.Lock()
	var d *device
	for _, c := range r.chains {
		for _, rd := range c.Devices {
			if c.ID == chain && rd.Kind == "instrument" && !rd.Bypass && rd.d != nil {
				d = rd.d
			}
		}
	}
	r.mu.Unlock()
	if d == nil || (!slide && !press) {
		return nil
	}
	mm := ""
	said, _ := d.s.Get("synth:expression_used")
	vals := map[string]string{}
	if said == "" {
		mm, _ = d.s.Get("synth:mod_map")
	}
	if d.c != nil && said == "" {
		for i := range d.c.keyIdx {
			if k, ok := strings.CutPrefix(i, "synth:"); ok && (pressControl(k) || slideControl.MatchString(k)) {
				vals[k], _ = d.s.Get(i)
			}
		}
	}
	s, p := soundUses(said, mm, vals)
	return &keyTone{slot: d.s.Index, slide: slide && !s, press: press && !p, looked: time.Now()}
}

// setTone: a hand slides or presses on a chain from now on, or (both false) no more.
func (r *rack) setTone(chain int, slide, press bool) *keyTone {
	t := r.toneFor(chain, slide, press)
	r.hands.mu.Lock()
	defer r.hands.mu.Unlock()
	if r.hands.tone == nil {
		r.hands.tone = map[int]*keyTone{}
	}
	for id, was := range r.hands.tone { // one hand plays one chain: what another was given ends
		if t == nil || id != chain || was.slot != t.slot {
			r.rt.tone(was.slot, 0, 0)
			delete(r.hands.tone, id)
		}
	}
	if t != nil {
		if was := r.hands.tone[chain]; was != nil {
			t.s, t.p = was.s, was.p
			if !t.slide {
				t.s = 0
			}
			if !t.press {
				t.p = 0
			}
			r.rt.tone(t.slot, t.s, t.p)
		}
		r.hands.tone[chain] = t
	}
	return t
}

// expression is chainExpression with the instrument's own MPE switch asked (outside the rack's lock: an engine answers).
func (r *rack) expression(id int) (string, *device, string) {
	state, d, _ := r.chainExpression(id)
	if d == nil {
		return state, nil, ""
	}
	for _, k := range keySwitches {
		if v, ok := d.s.Get(k); ok && v != "" {
			return keySwitch(k, v), d, k
		}
	}
	return "on", d, ""
}

// keySwitches: how instruments call what makes them hear single fingers. midi_channels is the name in Pung's own newer instruments:
// Auto, MPE, Each Channel, One; the last two are not MPE.
var keySwitches = []string{"synth:mpe_enabled", "synth:mpe", "synth:midi_channels"}

func keySwitch(key, v string) string {
	if key == "synth:midi_channels" {
		if v == "2" || v == "3" || strings.EqualFold(v, "each channel") || strings.EqualFold(v, "one") {
			return "off"
		}
		return "on"
	}
	if v == "0" || strings.EqualFold(v, "off") {
		return "off"
	}
	return "on"
}

// noteRange: semitones to a full bend of one finger, where the instrument has a control for it; 0: MPE's 48.
func (d *device) noteRange() float64 {
	if d == nil {
		return 0
	}
	v, ok := d.s.Get("synth:note_bend")
	if !ok {
		return 0
	}
	n, err := strconv.ParseFloat(strings.Fields(v + " x")[0], 64)
	if err != nil || n < 1 || n > 96 {
		return 0
	}
	return n
}

// sendKeys gives messages to the blocks, in order. With r.hands.mu held.
// panicAll: silence, whatever sounds and whoever struck it: the notes Pung's keyboards keep (Hold, the pedal) are forgotten, then
// every instrument and MIDI effect is told by itself (rack_rt.c, hush)
func (r *rack) panicAll() {
	r.wake("a panic")
	r.hands.mu.Lock()
	var ms []keyMsg
	for _, id := range slices.Clone(r.hands.order) {
		r.hands.end(&ms, id)
	}
	for _, t := range r.hands.tone {
		t.s, t.p = 0, 0
		r.rt.tone(t.slot, 0, 0)
	}
	r.sendKeys(ms)
	r.hands.mu.Unlock()
	r.rt.panic()
}

func (r *rack) sendKeys(ms []keyMsg) {
	for i := 0; i < len(ms); {
		at := r.rtIndexOf(ms[i].chain)
		for c := ms[i].chain; i < len(ms) && ms[i].chain == c; i++ {
			if at >= 0 {
				r.rt.midiTo(-1, ms[i].msg, at)
			} else {
				midiInject(ms[i].msg)
			}
		}
	}
}

func rackKeysRoutes(mux *http.ServeMux, base string, rk func(*http.Request) *rack) {
	// what the chain makes of a finger; {"mpe":true|false} turns the instrument's own switch
	mux.HandleFunc("POST "+base+"/keys/expression", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Chain int   `json:"chain"`
			MPE   *bool `json:"mpe"`
			Slide bool  `json:"slide"` // this hand slides and presses: where the sound does nothing with it, Pung does
			Press bool  `json:"press"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in) != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "error": "that request could not be read"})
			return
		}
		state, d, key := rk(r).expression(in.Chain)
		if in.MPE != nil && key != "" && *in.MPE != (state == "on") {
			to := map[bool]string{true: "1", false: "0"}[*in.MPE]
			if key == "synth:midi_channels" && !*in.MPE {
				to = "3"
			}
			d.SetOutside(key, to)
			state = map[bool]string{true: "on", false: "off"}[*in.MPE]
		}
		t := rk(r).setTone(in.Chain, in.Slide, in.Press)
		writeJSON(w, 200, map[string]any{"ok": true, "tone_slide": t != nil && t.slide, "tone_press": t != nil && t.press, "expression": state, "switch": key != "", "range": d.noteRange()})
	})
	// {"hand":"…","chain":3,"mpe":true,"ev":[…]}; how the hand keeps its notes: "hold", "sustain"; "wheel":{"bend","mod"};
	// "lift":true lets go every note of that hand. In that order.
	mux.HandleFunc("POST "+base+"/keys", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Hand    string     `json:"hand"`
			Chain   int        `json:"chain"`
			MPE     bool       `json:"mpe"`   // as /keys/expression answered
			Range   float64    `json:"range"` // and this: 0 is MPE's 48
			Hold    string     `json:"hold"`
			Sustain *bool      `json:"sustain"`
			Ev      []keyEvent `json:"ev"`
			Wheel   struct {
				Bend *float64 `json:"bend"`
				Mod  *float64 `json:"mod"`
			} `json:"wheel"`
			Lift bool `json:"lift"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&in) != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "error": "that request could not be read"})
			return
		}
		k := rk(r)
		k.wake("Pung's keyboard")
		k.hands.mu.Lock()
		ms := k.hands.set(in.Hand, in.Hold, in.Sustain)
		for _, e := range in.Ev {
			ms = append(ms, k.hands.play(in.Hand, in.Chain, in.MPE, in.Range, e)...)
		}
		ms = append(ms, k.hands.wheel(in.Hand, in.Chain, in.MPE, in.Wheel.Bend, in.Wheel.Mod)...)
		if in.Lift {
			k.hands.letGo(&ms, in.Hand, true, -1)
			for _, t := range k.hands.tone {
				t.s, t.p = 0, 0
				k.rt.tone(t.slot, 0, 0)
			}
		}
		k.sendKeys(ms)
		if t := k.hands.tone[in.Chain]; t != nil && len(in.Ev) > 0 {
			k.rt.tone(t.slot, t.s, t.p)
			if time.Since(t.looked) > 2*time.Second && in.Ev[0].On { // another sound may have been loaded
				t.looked = time.Now()
				go k.setTone(in.Chain, in.Ev[0].Slide != nil, in.Ev[0].Press != nil)
			}
		}
		k.hands.mu.Unlock()
		writeJSON(w, 200, map[string]any{"ok": true})
	})
}
