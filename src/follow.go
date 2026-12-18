package main

// follow.go: a device's controls follow its module.
//
// A module says what its controls are in chain_params and ui_hierarchy.
// Nearly every module says it once: Pung reads it once per module (a probe,
// probeMeta) and once per device (Slot.Meta), and never again while the
// module stays. A few say it anew with the sound. Esspee's effect, chosen
// from its list of sounds or carried by a state, decides what each of its
// six controls is called, its range, whether it is a switch, and how many
// there are (one to six). A PLAYER's Style decides the list its Pattern Name
// chooses from. Pung's view, a screen file, the device's window and web page,
// the API and the host would otherwise go on showing and setting the controls
// of the sound before.
//
// So a device reads its controls again, the way Schwung's own pages read a
// module's again (its parameter pages, 1.10: page_controller.mjs,
// CONTRACT_SETTLE_MS and isLoadingSays; shadow_ui_param_pages.mjs, the
// is_loading ready edge):
//
//   - After a selection made in the device: a state or a whole chain loaded
//     (a sound, a Set's state, a stack), a module put in, a list of the
//     module's chosen from (a level's list_param, select_param or
//     mode_param), a control the module calls a selector. 500 ms after the
//     last of them it is read, and again 500 ms later, until two readings
//     taken after that agree (three at most). A reading with no controls at
//     all is a module still loading: never taken.
//   - A module that answers is_loading ("0" or "1"; asked once per module
//     instance, at the first write it is given) is watched after every
//     write, from any side, a host's automation too: is_loading is read ten
//     times a second for two seconds after the last write, longer while it
//     says 1 (20 s at most), and its fall from 1 to 0, the edge Schwung's
//     host re-reads a module on, reads it as above. While it says 1 a reading
//     waits; one that still says 1 when its watch ends is read all the same.
//
// What is read is compared with what is in use (the module's probe, or the
// reading before): only a different one is taken, and only then is anything
// told (the device: devices.go, controlsChanged). Nothing is read while a
// device is untouched, and nothing on a poll: a module whose controls never
// change costs two readings of them after a selection, one reading of
// is_loading in a device's life, and nothing else.

import (
	"log"
	"strings"
	"sync"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

const (
	followSettle  = 500 * time.Millisecond // Schwung's CONTRACT_SETTLE_MS
	followTries   = 3                      // CONTRACT_SETTLE_RETRIES
	followPoll    = 100 * time.Millisecond // is_loading, while a component is watched
	followWatch   = 2 * time.Second        // watched this long after the last write
	followLoadMax = 20 * time.Second       // and no longer than this while it says 1 (a module load's wait in Schwung)
)

// follower: a device's watch over the controls of the components it plays
type follower struct {
	s *Slot
	// base: a module's controls as its probe read them (nil: not known)
	base func(module string) *compMeta
	// changed: a component's controls are others now (called on a goroutine
	// of the follower's, never under a lock of its)
	changed func(comp string)
	// timing (a test shortens it)
	settle, poll, watch, loadMax time.Duration

	mu     sync.Mutex
	comps  map[string]*followComp
	closed bool
}

// followComp: one component's controls, and what is on its way for them
type followComp struct {
	comp   string
	module string    // the module the rest is of
	gen    uint64    // how often its controls were found changed (0: never)
	cm     *compMeta // its controls as last read (nil: as its probe has them)
	// a reading on its way: which one (seq), its timer, how many were taken,
	// the last one's fingerprint
	seq     uint64
	timer   *time.Timer
	tries   int
	last    uint64
	hasLast bool
	force   bool // read whatever is_loading says (its watch ended while it said 1)
	// the keys that choose its controls, as worked out from sel (selects)
	sel    *compMeta
	selKey map[string]bool
	// is_loading: 0 not asked yet, 1 it answers, -1 it does not
	serves int8
	asking bool
	// the watch: until when; while it says 1, until when at most; whether it runs; what it last said
	watchUntil, loadUntil time.Time
	polling, was          bool
}

// newFollower: a watch over comps of s, whose modules are given (the device's
// own component and module; an instrument's MIDI effect slot with none yet)
func newFollower(s *Slot, base func(string) *compMeta, changed func(string), comps map[string]string) *follower {
	f := &follower{s: s, base: base, changed: changed, comps: map[string]*followComp{},
		settle: followSettle, poll: followPoll, watch: followWatch, loadMax: followLoadMax}
	for comp, module := range comps {
		f.comps[comp] = &followComp{comp: comp, module: module}
	}
	return f
}

// current: a component's controls as they are now, and which reading that
// is. nil: as its module's probe has them (gen counts every change all the
// same, a module put in included).
func (f *follower) current(comp string) (*compMeta, uint64) {
	if f == nil {
		return nil, 0
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if fc := f.comps[comp]; fc != nil {
		return fc.cm, fc.gen
	}
	return nil, 0
}

// moduleOf: the module a component's controls are of, as last read
func (f *follower) moduleOf(comp string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if fc := f.comps[comp]; fc != nil {
		return fc.module
	}
	return ""
}

// compNames: the components it watches
func (f *follower) compNames() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, 0, len(f.comps))
	for c := range f.comps {
		out = append(out, c)
	}
	return out
}

// close: the device is gone; nothing more is read or told
func (f *follower) close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	for _, fc := range f.comps {
		if fc.timer != nil {
			fc.timer.Stop()
		}
		fc.seq++
	}
}

// wrote: a value was written into the slot, from any side. It reads
// nothing and never waits (a host's write arrives with the slot's lock held).
func (f *follower) wrote(key string) {
	comp, bare, chain := key, "", true
	if c, b, ok := strings.Cut(key, ":"); ok {
		comp, bare, chain = c, b, false
	}
	whole := chain && heavyKey(key) // a whole chain: every component
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return
	}
	for _, fc := range f.comps {
		if !whole && fc.comp != comp {
			continue
		}
		if whole || f.selects(fc, bare) {
			f.armLocked(fc, f.settle)
		}
		f.loadingLocked(fc)
	}
}

// selected: a selection was made in comp that its keys may not say (a sound
// from a list the module's own levels do not name: sounds_device.go)
func (f *follower) selected(comp string) {
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if fc := f.comps[comp]; fc != nil && !f.closed {
		f.armLocked(fc, f.settle)
	}
}

// selects: whether writing bare chooses what the component's controls are:
// a state, a module, a list of its levels', a mode, a selector. Worked out
// once per reading of the controls (a host's automation writes many a
// second). Caller holds f.mu.
func (f *follower) selects(fc *followComp, bare string) bool {
	switch bare {
	case "state", "preset_state", "module":
		return true
	}
	cm := fc.cm
	if cm == nil && f.base != nil && fc.module != "" {
		cm = f.base(fc.module)
	}
	if cm == nil {
		return false
	}
	if cm != fc.sel {
		fc.sel, fc.selKey = cm, map[string]bool{}
		if cm.ModeParam != "" {
			fc.selKey[cm.ModeParam] = true
		}
		for k, m := range cm.Params {
			if m.Selector {
				fc.selKey[k] = true
			}
		}
		for _, lv := range cm.Levels {
			for _, k := range []string{"list_param", "select_param", "mode_param"} {
				if v := str(lv[k]); v != "" {
					fc.selKey[v] = true
				}
			}
		}
	}
	return fc.selKey[bare]
}

// armLocked: a reading of fc's controls after d (again from the start: the
// last selection counts). Caller holds f.mu.
func (f *follower) armLocked(fc *followComp, d time.Duration) {
	fc.tries, fc.hasLast, fc.force = 0, false, false
	f.rearmLocked(fc, d)
}

func (f *follower) rearmLocked(fc *followComp, d time.Duration) {
	if fc.timer != nil {
		fc.timer.Stop()
	}
	fc.seq++
	seq := fc.seq
	fc.timer = time.AfterFunc(d, func() { f.read(fc, seq) })
}

// loadingLocked: after a write, is_loading: asked once, then watched where
// the module answers it. Caller holds f.mu.
func (f *follower) loadingLocked(fc *followComp) {
	switch {
	case fc.serves == 1:
		f.watchLocked(fc)
	case fc.serves == 0 && !fc.asking:
		fc.asking = true
		go f.ask(fc)
	}
}

// ask: does the module answer is_loading (once per module instance)
func (f *follower) ask(fc *followComp) {
	v, ok := f.s.Get(fc.comp + ":is_loading")
	v = strings.TrimSpace(v)
	f.mu.Lock()
	defer f.mu.Unlock()
	fc.asking = false
	if !ok || (v != "0" && v != "1") {
		fc.serves = -1
		return
	}
	fc.serves = 1
	if !f.closed {
		f.watchLocked(fc)
	}
}

// watchLocked: is_loading watched for a while from now. Caller holds f.mu.
func (f *follower) watchLocked(fc *followComp) {
	if until := time.Now().Add(f.watch); until.After(fc.watchUntil) {
		fc.watchUntil = until
	}
	if !fc.polling {
		fc.polling, fc.was = true, false
		go f.watchLoop(fc)
	}
}

// watchLoop: is_loading, ten times a second while fc is watched (the first
// look at once: a module that has just said 1 is seen saying it)
func (f *follower) watchLoop(fc *followComp) {
	t := time.NewTicker(f.poll)
	defer t.Stop()
	for {
		f.mu.Lock()
		now := time.Now()
		if f.closed || (!fc.was && now.After(fc.watchUntil)) || (fc.was && now.After(fc.loadUntil)) {
			if !f.closed && fc.was {
				// it still says 1 at the end of its watch: what it has is read all the same
				f.armLocked(fc, 0)
				fc.force = true
			}
			fc.polling, fc.was = false, false
			f.mu.Unlock()
			return
		}
		f.mu.Unlock()
		v, _ := f.s.Get(fc.comp + ":is_loading")
		loading := strings.TrimSpace(v) == "1"
		f.mu.Lock()
		switch {
		case loading && !fc.was:
			fc.loadUntil = time.Now().Add(f.loadMax) // it began: watched while it says 1, this long at most
		case !loading && fc.was && !f.closed:
			f.armLocked(fc, 0) // its ready edge: read it now (and once more to be sure)
		}
		fc.was = loading
		f.mu.Unlock()
		<-t.C
	}
}

// read: one reading of fc's controls (seq: the reading it is; a later
// selection made it another)
func (f *follower) read(fc *followComp, seq uint64) {
	f.mu.Lock()
	if f.closed || seq != fc.seq {
		f.mu.Unlock()
		return
	}
	fc.timer = nil
	fc.tries++
	capped := fc.tries >= followTries
	check := fc.serves == 1 && !fc.force
	f.mu.Unlock()
	if check {
		if v, _ := f.s.Get(fc.comp + ":is_loading"); strings.TrimSpace(v) == "1" {
			f.mu.Lock()
			if !f.closed && seq == fc.seq {
				f.watchLocked(fc) // its ready edge reads it (or the end of its watch)
				if !capped {
					f.rearmLocked(fc, f.settle)
				}
			}
			f.mu.Unlock()
			return
		}
	}
	module, _ := f.s.Get(moduleKeyOf(fc.comp))
	if module == "" {
		f.mu.Lock()
		empty := fc.module == ""
		f.mu.Unlock()
		if empty {
			return // nothing in it, before or now
		}
	}
	var cm *compMeta
	if module != "" {
		cm = buildMeta(module, func(k string) (string, bool) { return f.s.Get(fc.comp + ":" + k) })
	}
	f.mu.Lock()
	if f.closed || seq != fc.seq {
		f.mu.Unlock()
		return
	}
	empty := cm == nil || len(cm.Params) == 0
	settled := !empty && fc.hasLast && fc.last == cm.fp
	switch {
	case module != fc.module:
		settled = true // another module: what it says now is what it is
	case capped && empty:
		f.mu.Unlock()
		return // a module still loading says nothing yet: what was is kept
	case !settled && !capped:
		if !empty {
			fc.last, fc.hasLast = cm.fp, true
		}
		f.rearmLocked(fc, f.settle)
		f.mu.Unlock()
		return
	}
	moved := module != fc.module
	changed := f.takeLocked(fc, module, cm)
	gen, own := fc.gen, fc.cm != nil
	f.mu.Unlock()
	if changed && !moved { // (a module put in is not news)
		if own {
			log.Printf("%s: its %s controls follow its sound: %d now (reading %d)", f.s.Name, fc.comp, len(cm.Params), gen)
		} else {
			log.Printf("%s: its %s controls are its module's first ones again (reading %d)", f.s.Name, fc.comp, gen)
		}
	}
	if changed {
		f.s.metaForget(fc.comp)
		if f.changed != nil {
			f.changed(fc.comp)
		}
	}
}

// takeLocked: a settled reading becomes what is in use, where it differs.
// true: it did. Caller holds f.mu.
func (f *follower) takeLocked(fc *followComp, module string, cm *compMeta) bool {
	var base *compMeta
	if f.base != nil && module != "" {
		base = f.base(module)
	}
	if cm != nil && len(cm.Params) == 0 {
		cm = nil // (another module that says nothing yet: its probe's)
	}
	if cm != nil && base != nil && cm.fp == base.fp {
		cm = nil // as its probe has them
	}
	if cm != nil && base != nil {
		cm.Initial = base.Initial // a fresh instance's values stay the probe's
	}
	now := func(c *compMeta) (uint64, bool) {
		switch {
		case c != nil:
			return c.fp, true
		case base != nil:
			return base.fp, true
		}
		return 0, false
	}
	if module == fc.module {
		was, wasOK := now(fc.cm)
		if is, isOK := now(cm); wasOK == isOK && was == is {
			return false
		}
	}
	if module != fc.module {
		fc.serves, fc.asking = 0, false // another module: asked again
	}
	fc.module, fc.cm = module, cm
	fc.gen++
	return true
}

// moduleKeyOf: the key that names a component's module
func moduleKeyOf(comp string) string {
	if comp == "synth" {
		return "synth_module"
	}
	return comp + "_module"
}

// ---- a device's side ------------------------------------------------------

// follow: the device's controls are watched (above); the ones that follow the
// sound by the registry start as the module's probe has them
func (d *device) follow() {
	if d.c.base != nil {
		b := d.c.base
		d.cur.Store(&b)
	}
	comps := map[string]string{d.c.component(): d.c.module}
	if d.c.Kind == livedevice.Instrument {
		comps["midi_fx1"] = "" // its MIDI effect, when one is chosen
	}
	var base func(string) *compMeta
	if d.p != nil && d.p.h != nil {
		base = d.p.h.probeKnown
	}
	d.s.follow.Store(newFollower(d.s, base, d.controlsChanged, comps))
}

// followWrote: a value was written into the device (follow.go, wrote)
func (d *device) followWrote(key string) {
	if f := d.s.follow.Load(); f != nil {
		f.wrote(key)
	}
}

// metaOf: what the control key is now. class: the class's meta for it, which
// holds unless the sound made it another (cur). nil: the module has no such
// control now: it is not shown, and a value for it is taken nowhere.
func (d *device) metaOf(key string, class *paramMeta) *paramMeta {
	if cur := d.cur.Load(); cur != nil {
		if m, ok := (*cur)[key]; ok {
			return m
		}
	}
	return class
}

// controls: the device's own component's controls as they are now (nil: as
// its module's probe has them), and which reading that is
func (d *device) controls() (*compMeta, uint64) {
	return d.s.follow.Load().current(d.c.component())
}

// controlsChanged: comp's module says other controls than before (follow.go).
// What the host sets is turned into them from now on, the host hears every
// value against them, Pung's modulation follows, and every view draws them.
func (d *device) controlsChanged(comp string) {
	d.rebuildCur()
	f := d.s.follow.Load()
	cm, _ := f.current(comp)
	if cm == nil && d.p != nil && d.p.h != nil {
		cm = d.p.h.probeKnown(f.moduleOf(comp))
	}
	if pm := d.s.pm.Load(); pm != nil {
		pm.controlsChanged(comp, func(bare string) *paramMeta {
			if cm == nil {
				return nil
			}
			return cm.Params[bare]
		})
	}
	d.reportValues(true)
	if d.p != nil && d.p.h != nil && d.p.h.ui != nil {
		d.p.h.ui.redraw()
	}
	if w := d.win.Load(); w != nil {
		w.u.wake()
	}
}

// rebuildCur: cur from the class's base and every component whose module has
// said other controls (follow.go)
func (d *device) rebuildCur() {
	f := d.s.follow.Load()
	out := map[string]*paramMeta{}
	for k, m := range d.c.base {
		out[k] = m
	}
	some := d.c.base != nil
	for _, comp := range f.compNames() {
		cm, _ := f.current(comp)
		if cm == nil {
			continue
		}
		some = true
		pre := comp + ":"
		for _, p := range d.c.Params { // what it no longer has is nothing
			if strings.HasPrefix(p.Key, pre) {
				out[p.Key] = nil
			}
		}
		for _, ts := range d.c.slots {
			for _, t := range ts {
				if t != nil && strings.HasPrefix(t.key, pre) {
					out[t.key] = nil
				}
			}
		}
		for k, m := range cm.Params {
			if hostControl(m) {
				out[pre+k] = m
			}
		}
	}
	if !some {
		d.cur.Store(nil)
		return
	}
	d.cur.Store(&out)
}

// hostControl: a control a host's value can be turned into (toVstParams' rule)
func hostControl(m *paramMeta) bool {
	if m == nil || m.ReadOnly {
		return false
	}
	switch m.Type {
	case "float", "int":
		return m.Max > m.Min
	case "enum":
		return len(m.Options) > 0
	}
	return false
}
