package main

// undo.go: undo and redo, for every instrument, effect and MIDI effect, made once.
//
// Every change made on Pung's side of a device passes through one place (device.SetOutside), whatever makes it: a knob on a
// strip, a picture's point, a control's card, the page, the list of sounds. There, before it is made, what it is about to
// change is written down. An instrument has nothing to do for it.
//
// A step is a gesture, not a value: a control drawn for ten seconds goes back in one press, a point that moves two controls
// takes both. How a step is taken back depends on what it was:
//
//	a control    the control, to the value it had; and any other control that moved with it (a delay's division sets its
//	             time): the instrument's controls are read before a gesture and once it is over
//	a route      the route, as it was, whole (or gone, where there was none)
//	a sound      the instrument as it was before it, and the name it had; sounds only heard in the list are no steps, the
//	             one kept is
//	the rest     an action that changes who knows what (a random patch, a list edited through one row): the instrument's
//	             whole state; a step only if the state came out another
//
// The way forward again is worked out as one goes back: what stands then is what redo returns to. A new change ends it. The
// steps are the device's, of this session: they are not saved. What a host changes (automation, its own controls) is the
// host's to take back and is no step here; what a hand sets in a host's window is one here too.
//
// An instrument may say more, with get_param("undo_keys"):
//	{"skip": ["map_", ...],     keys (or how they begin) that only say what is looked at: never a step
//	 "state": ["rt_", ...],     controls that edit something behind them: taken back by the whole state
//	 "plain": ["seq_keep"],     controls taken back by their own value though "state" or "whole" would have them: a setting of
//	                            the instrument its state does not carry
//	 "whole": true,             every control is taken back by the whole state for now (one hand on two layers at once)
//	 "sets": {"tap": "tempo"},  a button that sets another control: that control is taken back
//	 "lasts": ["seq_record"],   a switch while which playing changes the sound: its step waits for what is played
//	 "where": ["ly_edit", ...], what chooses the thing the other controls are about (a layer, a step, a place), in the order
//	                            they are to be set: a step back goes to the one the change was made on, and shows it
//	 "with": "state_smooth"}    a key that takes a state without ending the notes that sound ("state" ends them)
//
// It is asked at each new step: what it says may depend on how it stands (its layers).

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	histMost     = 200                    // steps kept
	histStates   = 40                     // of them with a whole state
	histGesture  = 800 * time.Millisecond // a control moved again within this is the same gesture
	histTogether = 70 * time.Millisecond  // another control within this of the last value is moved by the same hand
	histReadMost = 8 * time.Millisecond   // the instrument's controls are read before a gesture only where that takes no longer
	histLook     = 900 * time.Millisecond // an action's state is looked at again after this: did it change anything?
)

type histChange struct {
	key    string // the chain's key ("synth:cutoff"), or a route's name ("src>dst")
	before string
	route  *modRoute // a route as it was (nil with isRoute: there was none)
	src    string
	dst    string
	comp   string
	isRt   bool
}

// histSound: which sound the device was (devSounds)
type histSound struct {
	current *soundRef
	hash    string
	lineage *soundLineage
}

type histStep struct {
	label   string
	changes []histChange
	state   string // the whole state from before ("": the changes say it)
	comp    string
	snd     *histSound
	at      time.Time         // the last value of the gesture
	made    time.Time         // when it was done, or taken back
	others  map[string]string // the instrument's other controls as they were before (nil: not read, or looked at since)
	where   []histChange      // what chose the thing it was made on (undoKeys.Where)
	seen    bool              // whether it changed anything was looked at
}

type undoKeys struct {
	Skip  []string          `json:"skip"`
	State []string          `json:"state"`
	Plain []string          `json:"plain"`
	Whole bool              `json:"whole"`
	Sets  map[string]string `json:"sets"`
	Lasts []string          `json:"lasts"`
	Where []string          `json:"where"`
	With  string            `json:"with"`
	mute  bool              // the instrument does not know the question: not asked again
}

// byState: a step on this control is taken back by the whole state, whatever kind of control it is
func (k *undoKeys) byState(key string) bool {
	return (k.Whole || k.in(k.State, key)) && !k.in(k.Plain, key)
}

func (k *undoKeys) in(list []string, key string) bool {
	for _, p := range list {
		if key == p || strings.HasSuffix(p, "_") && strings.HasPrefix(key, p) {
			return true
		}
	}
	return false
}

type history struct {
	mu         sync.Mutex // the lists. Never held while devSounds' lock is asked for
	undo, redo []*histStep
	keys       *undoKeys    // what the instrument said (nil: not asked yet)
	quiet      atomic.Int32 // steps being taken: what they set is no change
	browsing   atomic.Bool  // sounds are being heard in the list: the one kept is the step
	gen        atomic.Uint64
	taking     sync.Mutex // one step at a time
	turned     bool       // another thing was chosen since the last step: what comes is no part of it. Under mu
	slow       bool       // its controls take too long to read for a look at all of them (an emulator). Under mu
}

// histView: what the buttons say: the step each would take ("": none)
type histView struct {
	Undo string `json:"undo"`
	Redo string `json:"redo"`
}

func (h *history) view() histView {
	h.mu.Lock()
	defer h.mu.Unlock()
	v := histView{}
	if n := len(h.undo); n > 0 {
		v.Undo = h.undo[n-1].label
	}
	if n := len(h.redo); n > 0 {
		v.Redo = h.redo[n-1].label
	}
	return v
}

// changing: key is about to be set on Pung's side (SetOutside)
func (d *device) changing(full, value string) {
	h := &d.hist
	if d.s == nil || h.quiet.Load() > 0 || h.browsing.Load() {
		return
	}
	comp, key, ok := strings.Cut(full, ":")
	if !ok || key == "" {
		return
	}
	if key == "mod_set" {
		var r modRoute
		if json.Unmarshal([]byte(value), &r) == nil && r.Src != "" && r.Dst != "" {
			d.changingRoute(comp, r.Src, r.Dst)
		}
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	last := h.last()
	if last != nil && last.others != nil && now.Sub(last.at) >= histGesture { // the gesture before is over: looked at now, or never
		h.sideways(d, last)
	}
	k, button := h.keys, ""
	if k == nil {
		k = h.said(d, comp)
	}
	if to := k.Sets[key]; to != "" {
		button, key, full = full, to, comp+":"+to
	}
	fresh := last != nil && now.Sub(last.at) < histGesture && !(h.turned && last.state == "") // (a whole state is right for both)
	if fresh {
		for _, c := range last.changes {
			if c.key == full {
				last.at, last.made = now, now // the same gesture: what it was before is known
				return
			}
		}
	}
	k = h.said(d, comp)
	if k.in(k.Where, key) {
		if v, ok := d.s.Get(full); !ok || v != value {
			if last != nil && last.others != nil { // (the controls are another thing's from here on)
				h.sideways(d, last)
			}
			h.turned = true
		}
		return
	}
	if k.in(k.Skip, key) {
		return
	}
	m := d.metaFor(full)
	if button != "" { // (it is called what was pressed, and what it sets is a value like any other)
		if m = d.metaFor(button); m == nil {
			m = &paramMeta{Name: "Sound"}
		}
		if v, ok := d.s.Get(full); ok {
			h.settle(d)
			h.push(&histStep{label: m.Name, comp: comp, changes: []histChange{{key: full, before: v}}, at: now, where: h.standing(d, comp)})
		}
		return
	}
	before, has := "", false
	if key != "state" && !k.byState(key) && (plainControl(m) || k.in(k.Plain, key)) {
		before, has = d.s.Get(full)
	}
	if fresh && last.state != "" && last.snd == nil && now.Sub(last.at) < histTogether && key != "state" && !k.in(k.Plain, key) && (!has || !k.mute) {
		last.changes = append(last.changes, histChange{key: full}) // the same hand (a curve's point: its place and its height)
		last.at, last.made = now, now
		return
	}
	if !has { // who knows what it changes: the whole of it
		st, ok := d.s.Get(comp + ":state")
		if !ok || st == "" {
			return
		}
		label := "Sound"
		if m != nil && key != "state" {
			label = m.Name
		}
		opens := &histStep{label: label, comp: comp, state: st, changes: []histChange{{key: full}}, at: now, where: h.standing(d, comp)}
		if strings.HasPrefix(key, "sound_") && key != "sound_part_done" { // (the instrument opens another sound by itself: which preset was there goes back with it, openedsound.go)
			was := d.soundNow()
			opens.snd = &was
		}
		h.settle(d)
		h.push(opens)
		step := h.last()
		time.AfterFunc(histLook, func() { d.looked(step) })
		return
	}
	if before == value {
		return
	}
	h.settle(d)
	c := histChange{key: full, before: before}
	if fresh && last.state == "" && now.Sub(last.at) < histTogether {
		last.changes = append(last.changes, c)
		last.at, last.made = now, now
		return
	}
	name := key
	if m != nil {
		name = m.Name
	}
	s := &histStep{label: name, comp: comp, changes: []histChange{c}, at: now, others: h.controls(d, comp), where: h.standing(d, comp)}
	h.push(s)
	if s.others != nil {
		time.AfterFunc(histLook, func() { d.looked(s) })
	}
}

// controls: every plain control of the component as it stands; nil where that takes too long to do at each gesture. Under mu.
func (h *history) controls(d *device, comp string) map[string]string {
	if h.slow {
		return nil
	}
	t0, out := time.Now(), map[string]string{}
	for full, idx := range d.c.keyIdx {
		if !strings.HasPrefix(full, comp+":") || idx >= len(d.c.meta) || !plainControl(d.c.meta[idx]) {
			continue
		}
		if k, key := h.keys, full[len(comp)+1:]; k != nil && (k.in(k.Skip, key) || k.in(k.Where, key) || k.byState(key)) {
			continue
		}
		if v, ok := d.s.Get(full); ok {
			out[full] = v
		}
		if time.Since(t0) > histReadMost {
			h.slow = true
			return nil
		}
	}
	return out
}

// sideways: the controls that moved with the step's own become part of it. Under mu.
func (h *history) sideways(d *device, s *histStep) {
	was := s.others
	s.others = nil
	if was == nil {
		return
	}
	if !h.stands(d, s.where) { // (another thing is in hand: its controls are not these)
		return
	}
	for _, c := range s.changes {
		delete(was, c.key)
	}
	var more []histChange
	for k, v := range h.controls(d, s.comp) {
		if w, ok := was[k]; ok && w != v {
			more = append(more, histChange{key: k, before: w})
		}
	}
	s.changes = append(more, s.changes...) // (first in the list: put back last, when what moved them stands as it stood)
}

// standing: what chooses the thing the controls are about, as it stands. Under mu.
func (h *history) standing(d *device, comp string) (out []histChange) {
	k := h.keys
	if k == nil {
		return nil
	}
	for _, key := range k.Where {
		if v, ok := d.s.Get(comp + ":" + key); ok {
			out = append(out, histChange{key: comp + ":" + key, before: v})
		}
	}
	return out
}

// stands: it is that thing that is in hand. Under mu.
func (h *history) stands(d *device, where []histChange) bool {
	for _, c := range where {
		if v, ok := d.s.Get(c.key); ok && v != c.before {
			return false
		}
	}
	return true
}

// stand: that thing chosen again
func (d *device) stand(where []histChange) {
	for _, c := range where {
		if v, ok := d.s.Get(c.key); ok && v != c.before {
			d.SetOutside(c.key, c.before)
		}
	}
}

// settle: the step before a new one, if it was an action nobody looked at yet: one that changed nothing goes. Under mu.
func (h *history) settle(d *device) {
	if s := h.last(); s != nil && s.state != "" && !s.seen {
		if s.seen = true; h.idle(d, s) {
			h.undo = h.undo[:len(h.undo)-1]
		}
	}
}

// idle: the state is what it was before this step. Under mu.
func (h *history) idle(d *device, s *histStep) bool {
	if s.snd != nil {
		return false
	}
	if s.state == "" {
		for _, c := range s.changes {
			if v, ok := d.s.Get(c.key); c.isRt || !ok || v != c.before {
				return false
			}
		}
		return len(s.where) == 0 || h.stands(d, s.where) // (the same control of another thing says nothing of this one)
	}
	st, ok := d.s.Get(s.comp + ":state")
	return ok && st == s.state
}

// lasting: a switch that was set, while which playing changes the sound. Under mu.
func (h *history) lasting(s *histStep) bool {
	k := h.keys
	return k != nil && len(s.changes) > 0 && k.in(k.Lasts, strings.TrimPrefix(s.changes[0].key, s.comp+":"))
}

// changingRoute: the route from src to dst is about to be changed, made or taken away
func (d *device) changingRoute(comp, src, dst string) {
	h := &d.hist
	if d.s == nil || h.quiet.Load() > 0 || h.browsing.Load() {
		return
	}
	id := src + ">" + dst
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	k := h.said(d, comp)
	if last := h.last(); last != nil && now.Sub(last.at) < histGesture && !(h.turned && last.state == "") {
		for _, c := range last.changes {
			if c.isRt && c.key == id {
				last.at, last.made = now, now
				return
			}
		}
	}
	if last := h.last(); last != nil && last.others != nil {
		h.sideways(d, last)
	}
	h.settle(d)
	m := modMapOf(d.s, comp)
	name := dst
	if mm := d.metaFor(comp + ":" + dst); mm != nil {
		name = mm.Name
	} else if s := m.Names[dst]; s != "" {
		name = s
	}
	if k.Whole && !isPungSource(src) { // (a route on both layers at once: each has its own)
		if st, ok := d.s.Get(comp + ":state"); ok && st != "" {
			h.push(&histStep{label: m.sourceName(src) + " to " + name, comp: comp, at: now, state: st,
				changes: []histChange{{key: id, isRt: true}}, where: h.standing(d, comp)})
			return
		}
	}
	h.push(&histStep{label: m.sourceName(src) + " to " + name, comp: comp, at: now, where: h.standing(d, comp),
		changes: []histChange{{key: id, route: routeCopy(m.route(src, dst)), src: src, dst: dst, comp: comp, isRt: true}}})
}

func routeCopy(r *modRoute) *modRoute {
	if r == nil {
		return nil
	}
	c := *r
	return &c
}

// plainControl: a control that is what it says, and no more: going back to its value is going back
func plainControl(m *paramMeta) bool {
	if m == nil || m.ReadOnly {
		return false
	}
	switch m.Type {
	case "float", "int", "enum", "bool":
		return pmodIsLevel[m.Key] || !pmodNotLevel.MatchString(m.Key) && !pmodNotLevel.MatchString(m.Name)
	}
	return false
}

// metaFor: what is known of one of the device's controls (nil: nothing)
func (d *device) metaFor(full string) *paramMeta {
	if d.c == nil {
		return nil
	}
	if idx, ok := d.c.keyIdx[full]; ok && idx < len(d.c.meta) && d.c.meta[idx] != nil {
		if m := d.metaOf(full, d.c.meta[idx]); m != nil {
			return m
		}
	}
	comp, key, _ := strings.Cut(full, ":")
	if comp != d.c.component() || d.p == nil || d.p.h == nil {
		return nil
	}
	if cur, _ := d.controls(); cur != nil {
		return cur.Params[key]
	}
	if mod, ok := findModule(d.p.h.modulesDir, d.c.module); ok {
		if cm, _ := d.p.h.probeMeta(mod); cm != nil {
			return cm.Params[key]
		}
	}
	return nil
}

// said: what the instrument says of its keys, as it stands now; one that says nothing is asked once. Under mu.
func (h *history) said(d *device, comp string) *undoKeys {
	if h.keys == nil || !h.keys.mute {
		h.keys = &undoKeys{mute: true}
		if raw, ok := d.s.Get(comp + ":undo_keys"); ok && strings.HasPrefix(raw, "{") {
			h.keys.mute = json.Unmarshal([]byte(raw), h.keys) != nil // (an answer that cannot be read says nothing)
		}
	}
	return h.keys
}

func (h *history) last() *histStep {
	if n := len(h.undo); n > 0 {
		return h.undo[n-1]
	}
	return nil
}

// push: a new step; the way forward from before it is gone. Under mu.
func (h *history) push(s *histStep) {
	s.made, h.turned = time.Now(), false
	h.undo, h.redo = append(h.undo, s), nil
	if n := len(h.undo) - histMost; n > 0 {
		h.undo = append([]*histStep(nil), h.undo[n:]...)
	}
	for i, n := len(h.undo)-1, 0; i >= 0; i-- {
		if h.undo[i].state != "" {
			if n++; n > histStates { // (what lies behind a state no longer kept cannot be reached)
				h.undo = append([]*histStep(nil), h.undo[i+1:]...)
				break
			}
		}
	}
	h.gen.Add(1)
}

// looked: an action's step, a moment later: one that changed nothing is none
func (d *device) looked(s *histStep) {
	h := &d.hist
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.last() != s || h.quiet.Load() > 0 {
		s.others = nil // (another step since: whose doing a difference is cannot be told any more)
		return
	}
	if time.Since(s.at) < histLook/2 { // (still going on)
		time.AfterFunc(histLook, func() { d.looked(s) })
		return
	}
	if s.state == "" {
		h.sideways(d, s)
		return
	}
	if s.seen || h.lasting(s) { // (what is played from now on is its: looked at when the next step comes, or the way back)
		return
	}
	if s.seen = true; h.idle(d, s) {
		h.undo = h.undo[:len(h.undo)-1]
		h.gen.Add(1)
	}
}

// soundKept: another sound was chosen: from the state and the sound before it
func (d *device) soundKept(state string, was histSound) {
	if state == "" {
		return
	}
	h := &d.hist
	h.mu.Lock()
	defer h.mu.Unlock()
	h.push(&histStep{label: "Sound", comp: d.c.component(), state: state, snd: &was})
	h.keys = nil // (another sound may say other keys)
}

func (d *device) soundNow() histSound {
	d.snd.mu.Lock()
	defer d.snd.mu.Unlock()
	return histSound{d.snd.current, d.snd.hash, d.snd.lineage}
}

// step: one step back, or forward again. "": there is none; else what it was
func (d *device) step(forward bool) string {
	h := &d.hist
	h.taking.Lock()
	defer h.taking.Unlock()
	h.mu.Lock()
	from := &h.undo
	if forward {
		from = &h.redo
	}
	n := len(*from)
	if n == 0 {
		h.mu.Unlock()
		return ""
	}
	s := (*from)[n-1]
	*from = (*from)[:n-1]
	h.sideways(d, s) // (pressed before the gesture was looked at)
	with := h.said(d, s.comp).With
	for h.idle(d, s) { // (an action that changed nothing: the press is for the one before it)
		if n = len(*from); n == 0 {
			h.gen.Add(1)
			h.mu.Unlock()
			return ""
		}
		s = (*from)[n-1]
		*from = (*from)[:n-1]
		h.sideways(d, s)
	}
	h.mu.Unlock()
	h.quiet.Add(1)
	defer h.quiet.Add(-1)
	other := &histStep{label: s.label, comp: s.comp, made: time.Now(), where: s.where, seen: true}
	if s.state != "" {
		if st, ok := d.s.Get(s.comp + ":state"); ok {
			other.state = st
		}
		other.changes = s.changes
		if s.snd != nil {
			now := d.soundNow()
			other.snd = &now
		}
		key := "state"
		if with != "" && s.snd == nil {
			key = with
		}
		d.SetOutside(s.comp+":"+key, s.state)
		d.stand(s.where)
		if s.snd != nil {
			d.snd.mu.Lock()
			d.snd.current, d.snd.hash, d.snd.lineage = s.snd.current, s.snd.hash, s.snd.lineage
			d.snd.mu.Unlock()
		}
	} else {
		d.stand(s.where)
		for i := len(s.changes) - 1; i >= 0; i-- { // the last first: a selector stands where it stood
			c := s.changes[i]
			o := c
			if c.isRt {
				o.route = routeCopy(modMapOf(d.s, c.comp).route(c.src, c.dst))
				d.putRoute(c)
			} else {
				o.before, _ = d.s.Get(c.key)
				d.SetOutside(c.key, c.before)
			}
			other.changes = append(other.changes, o)
		}
	}
	h.mu.Lock()
	if forward {
		h.undo = append(h.undo, other)
	} else {
		h.redo = append(h.redo, other)
	}
	h.gen.Add(1)
	h.mu.Unlock()
	d.touch()
	d.modSaid()
	return s.label
}

// goes, comesBack: a device of the Rack's that is removed, and is made again by a step back (rackundo.go): the name of its sound
// and the steps made on it are kept beside its state
func (d *device) goes() *rackWas {
	d.hist.quiet.Add(1) // (for good: a look still due would read the chain of whoever has it next)
	w := &rackWas{snd: d.soundNow()}
	d.hist.mu.Lock()
	defer d.hist.mu.Unlock()
	w.undo, w.redo = d.hist.undo, d.hist.redo
	for _, s := range w.undo {
		s.others = nil // (what it moved along is known by now, or never)
	}
	return w
}

func (d *device) comesBack(w *rackWas) {
	d.snd.mu.Lock()
	d.snd.current, d.snd.hash, d.snd.lineage = w.snd.current, w.snd.hash, w.snd.lineage
	d.snd.mu.Unlock()
	d.hist.mu.Lock()
	d.hist.undo, d.hist.redo = w.undo, w.redo
	d.hist.gen.Add(1)
	d.hist.mu.Unlock()
}

// putRoute: a route as it was
func (d *device) putRoute(c histChange) {
	was := c.route
	if isPungSource(c.src) {
		amount, bip := 0.0, (*bool)(nil)
		if was != nil {
			amount, bip = was.Amount, was.Bipolar
		}
		pungRoute(d.s, c.comp, d.metaFor(c.comp+":"+c.dst), modMapOf(d.s, c.comp).route(c.src, c.dst), c.src, c.dst, amount, bip)
		return
	}
	r := modRoute{Src: c.src, Dst: c.dst}
	if was != nil {
		r = *was
		r.Keep = r.Amount == 0
		if r.On != nil { // (a map that says the whole of its routes: said whole)
			if r.By == "" {
				r.By = "none"
			}
			if r.Shape == nil {
				r.Shape = new(int)
			}
			if r.Floor == nil {
				r.Floor = new(float64)
			}
		}
	}
	b, _ := json.Marshal(r)
	d.SetOutside(c.comp+":mod_set", string(b))
}

// undoPress: the Push's Undo while Pung's view is up: the shown device's last step back, with Shift forward again. Caller
// holds u.mu.
func (u *surface) undoPress(forward bool) {
	d, _ := u.pungDevice()
	switch {
	case d == nil:
		u.say("NO PUNG DEVICE HERE: UNDO TAKES BACK WHAT WAS DONE IN PUNG")
		return
	case d.hist.browsing.Load():
		u.say("A SOUND IS BEING HEARD: LOAD KEEPS IT, CANCEL GOES BACK")
		return
	}
	go func() { // (a whole state may take a while to go in; the view goes on)
		took := d.step(forward)
		u.mu.Lock()
		defer u.mu.Unlock()
		switch {
		case took == "" && forward:
			u.say("NOTHING TO DO AGAIN")
		case took == "":
			u.say("NOTHING TO TAKE BACK IN PUNG")
		case forward:
			u.say("DONE AGAIN: " + strings.ToUpper(took))
		default:
			u.say("TAKEN BACK: " + strings.ToUpper(took))
		}
		u.refreshValues()
	}()
}

func (h *Host) undoRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/devices/{n}/undo", func(w http.ResponseWriter, r *http.Request) {
		if d, ok := h.deviceFromPath(w, r); ok {
			v := d.hist.view()
			writeJSON(w, 200, map[string]any{"ok": true, "undo": v.Undo, "redo": v.Redo})
		}
	})
	mux.HandleFunc("POST /api/devices/{n}/undo", func(w http.ResponseWriter, r *http.Request) {
		d, ok := h.deviceFromPath(w, r)
		if !ok {
			return
		}
		var in struct {
			Redo bool `json:"redo"`
		}
		json.NewDecoder(io.LimitReader(r.Body, 1<<12)).Decode(&in) //nolint:errcheck // (no body: undo)
		took := d.step(in.Redo)
		v := d.hist.view()
		writeJSON(w, 200, map[string]any{"ok": true, "took": took, "undo": v.Undo, "redo": v.Redo})
	})
}
