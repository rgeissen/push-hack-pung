package main

// override.go: a module's own picture on the Push screen.
//
// A module (or an overlay for it) ships push_ui.js. It registers WIDGETS:
//
//   push.widget({
//     keys: ["attack", "decay", "sustain", "release"],
//     draw: function (g, v, t) { ... }
//   });
//
// When a bank shows those keys side by side, the widget gets the area above
// their columns (w = 120 px per key, h = 86 px); the native layer still draws
// each key's name and value under it and still owns every encoder, so a
// widget can make a page look different but cannot make it behave
// differently. Input stays native by design (Schwung's input ownership bugs
// came from modules taking input).
//
//   g  drawing, in the widget's own frame (0,0 = its top left; nothing it
//      draws can leave the frame): g.w, g.h, g.fill(x,y,w,h,c),
//      g.line(x1,y1,x2,y2,width,c), g.arc(cx,cy,r,from,sweep,width,c),
//      g.poly(points,width,c) and g.area(points,baseY,c) (a curve, the area
//      under it: one call for many points),
//      (radians, 0 = 3 o'clock, clockwise), g.dot(x,y,r,c),
//      g.text(x,y,s,c[,align -1|0|1]), g.value(x,y,s,c[,align]) (the value face)
//      Colors: "#rrggbb", a Push palette name, or "slot" "fg" "dim" "faint"
//      "line" "mod" "warn".
//   v  one entry per key: {value, frac, display, unit, name, known}, plus
//      v.$touched: the key under a finger, or "".
//   t  seconds, for motion.
//
// Where it comes from, first found wins: the module's own push_ui.js, then
// <data>/overrides/<id>/push_ui.js (the user's), then
// <hack>/overrides/<id>/push_ui.js (shipped with Pung).
//
// A script that throws, or draws over 8 ms three frames in a row (or 40 ms once), is switched off
// for the session and the native page comes back with a mark saying so.

import (
	"crypto/sha256"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/draw"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dop251/goja"
	"github.com/federico-pepe/ableton-push-hack/core/push3"
)

const (
	ovTop    = 26
	ovHeight = 86
	ovBudget = 8 * time.Millisecond // a frame's draw, held over time (ovOverruns)
	// a takeover draws what Pung's own elements would have drawn as well
	ovTakeoverBudget = 14 * time.Millisecond
	ovHardBudget     = 40 * time.Millisecond  // a draw that used this much processor time is stopped, once is enough
	ovStuck          = 400 * time.Millisecond // the wall's clock: when a draw is looked at for being stuck
	ovOverruns       = 3
)

type ovWidget struct {
	keys []string
	draw goja.Callable
}

// ovCompartment is one of a module's compartments (DESIGN-v2, "Design
// principles"): one screen on the Push, one section of the web page. Its
// keys are on the encoders, 8 to a page; screen, when set, draws the whole
// screen (a custom screen) over the encoders' names and values.
type ovCompartment struct {
	id, label string
	keys      []string // all of them, in order (what a screen gets)
	pages     []ovPage // the encoder pages; from keys, 8 at a time, when none are given
	screen    goja.Callable
	// takeover: a FRONT PANEL (front_panel in push_ui.js): the screen draws all of the panel (960 x 160), Pung none of
	// its own elements; only its notices and errors (UX-GUIDELINES.md, 5)
	takeover bool
	// extraKeys: values the screen shows that no encoder edits (a patch
	// name, a mode); read with the compartment's keys
	extraKeys []string
	whenKeys  []string // the controls its pages' `when` ask (read with them)
	// liveKeys: values the module drives itself (a voice's level, an LFO's
	// phase), read every frame while the screen is shown (livefx.go)
	liveKeys []string
	// wheel: what the compartment's page is about, as a key that can be walked
	// (Stacks: the chord the knobs edit). The jog wheel walks it one level
	// inside the open device (a nudge right goes in, left comes back, as
	// Push's own levels)
	wheel string
	// wheelPress: the key a press of the jog wheel sets to "on" while it
	// walks the wheel key (Stacks: hear the chord)
	wheelPress string
	// drawsTabs: a front panel with pages that names the lower buttons
	// itself (Vavra's matrix rows). On a page turn Pung still shows its
	// header for a moment (the way back, Sounds), but not its page row over
	// the panel's own
	drawsTabs bool
	// segments: a front panel's sections (segment mode, segments.go): where
	// each sits on the panel and the keys its encoders play, at most 8
	segments []*ovSegment
	// drawsSegments: the panel highlights the active segment itself, in its
	// own idiom (v.$segment); Pung then draws no highlight of its own
	drawsSegments bool
	// assignPages: ASSIGN's first pages beyond the segments (assign.go):
	// the instrument's key destinations the panel has no section for (a
	// second filter, the LFOs' rates, the effects' mix), before the
	// module's own pages
	assignPages []assignPage
	// group: what its maker puts it under where the compartments are chosen ("Effects"); shown: its maker has it on the
	// screen when the instrument opens where several are (strips.go; none says so: the first one)
	group string
	shown bool
	// cards: in a strip this front panel is shown as cards, one for each segment, in Pung's colours (strip.go): a
	// dashboard of pictures. Without it, the panel is shown as it was drawn: an instrument's own faceplate
	cards bool
	// row: what a strip's row says of the controls it plays, where the instrument reads them by what it is set to (a
	// machine whose eight controls change meaning with it): row(v, keys) returns a name, a value and a unit for each, or
	// nothing for Pung's own
	row goja.Callable
}

// ovCard: a card of a strip, as its maker draws it (a segment's or a page's card: {draw, keys, label, weight, with}).
// Without one, Pung draws the card from the controls.
type ovCard struct {
	draw   goja.Callable
	keys   []string // more values the drawing shows
	label  string
	w      float64 // its share of the strip's width (else a column a control)
	with   string  // drawn by another segment's card (its id): one picture for several segments
	bare   bool    // no heading: the picture has the card's whole height
	tagged bool    // ... and yet its word at the right (bare)
	quiet  bool    // never the lit one: it stands beside what its page plays (a row of places beside the open one)
	own    bool    // its page's cards stand by themselves, not in a line with the other pages'
}

// ovSegment: one section of a front panel (push.compartment's segments):
// upper button 7 then a lower button puts its keys on the encoders.
type ovSegment struct {
	id, label string
	rect      [4]int   // x, y, w, h on the panel (960 x 160)
	keys      []string // the encoders' keys, up to 8 ("" for an empty one)
	// assign: what ASSIGN puts on the encoders in this segment (assign.go),
	// when it is not the keys: the section's modulation destinations in
	// place of its switches (an oscillator's pulse width and pitch where
	// its knob row has the wave and the octave). Empty: the keys.
	assign []string
	cards  []*ovCard // its card in a strip (or its cards, side by side)
}

// segment: the compartment's segment with this id, or nil.
func (c *ovCompartment) segment(id string) *ovSegment {
	if c == nil {
		return nil
	}
	for _, s := range c.segments {
		if s.id == id {
			return s
		}
	}
	return nil
}

// pageScreen: the band screen for a compartment's page: the page's own,
// else the compartment's; with the keys it is given.
func (c *ovCompartment) pageScreen(page int) (goja.Callable, []string) {
	if c == nil {
		return nil, nil
	}
	if page >= 0 && page < len(c.pages) && c.pages[page].screen != nil {
		return c.pages[page].screen, append(append(append([]string{}, c.pages[page].keys...), c.extraKeys...), c.liveKeys...)
	}
	return c.screen, c.screenKeys()
}

// screenKeys: every key a compartment's screen is given (a segment's keys
// too: in segment mode the panel's encoder row shows them).
func (c *ovCompartment) screenKeys() []string {
	out := append(append(append([]string{}, c.keys...), c.extraKeys...), c.liveKeys...)
	if len(c.segments) == 0 {
		return out
	}
	have := map[string]bool{}
	for _, k := range out {
		have[k] = true
	}
	for _, s := range c.segments {
		for _, k := range s.keys {
			if k != "" && !have[k] {
				have[k] = true
				out = append(out, k)
			}
		}
	}
	return out
}

// ovPage: one encoder page of a compartment (a card of its web section).
type ovPage struct {
	label  string
	keys   []string
	screen goja.Callable // this page's own band screen (else the compartment's, else the default view)
	cards  []*ovCard     // its card in a strip (or its cards, side by side)
	noTab  bool          // `strip: false`: no tab of a strip (its controls are taken elsewhere there: in the head, in a card)
	when   *ovWhen       // `when: "key=Value"`: a tab of a strip only while that control says so (the pages of the effect in the open place)
}

// ovWhen: a page is there while a control has (or has not) a value, said as the option's name or as its number
type ovWhen struct {
	key, val string
	not      bool
	and      *ovWhen // and this one too ("key=Value,key!=Value")
}

type overrideSet struct {
	module       string
	source       string // the file it came from
	vm           *goja.Runtime
	widgets      []*ovWidget
	compartments []*ovCompartment // in the order declared
	unused       map[string]bool  // push.unused: keys the module declares that do nothing
	failed       string           // why it is off; "" while it works
	overruns     map[string]int   // a picture's frames in a row over ovBudget
	// slowAt, slowN: it was switched off for being slow, when, and how often.
	// Slow is not broken: the clock is the wall's, and on a Push busy with an
	// emulator one draw was stopped at 40 ms that takes 3 (Nodal Red's Slots
	// screen, 2026-11-18). The screens were gone until Pung started again. A
	// slow script is tried again, after 3 s, then 6, 12, up to a minute.
	slowAt time.Time
	slowN  int
	late   bool // it did not finish saying what it has: loaded again after its wait (loadAgain)
	// kept: each screen's last picture and what it was drawn from (render)
	kept map[string]*keptFrame
	// layers: what a screen drew once and keeps (g.layer), by size, colour and key
	layers     map[string]*keptLayer
	ownAt      map[string]bool // the screens whose colours are the instrument's own on a light page (striplight.go)
	picTick    uint64          // counts the uses of kept and layers: the one longest unused goes first (dropOld)
	lastDrawUS int64           // the last Push draw, in microseconds (/api/surface/state)
	off        bool            // the user chose the native UI
	envTimes   goja.Callable   // push.envelopeTimes: the module's engine's stage times (nil: from the knobs)
	display    goja.Callable   // push.display: how the module's values read (nil: Pung's own)
	dispMu     sync.Mutex
	dispMemo   map[string][2]string // key|raw[|the control's shape] -> value, unit ("\x00" in [0]: Pung's own)
	short      goja.Callable        // push.short: the encoders' names under a screen (nil: the module's)
	shortMemo  map[string]string    // key|the module's name -> name ("\x00": the module's own)
	mu         sync.Mutex           // the VM is one goroutine's at a time: the Push's draw, a web page's
	// themeSpec: push.theme's object; themes: it resolved, by slot colour
	themeSpec map[string]any
	headKey   string // the one control of the instrument that stands in the head over its strips (push.head)
	themes    map[color.NRGBA]*palette
	rowSig    uint64 // the row's controls as its maker last said them (rowSays)
	rowSaid   map[string][3]string
}

// slowWait: how long a script switched off for being slow stays off.
func (s *overrideSet) slowWait() time.Duration {
	n := s.slowN
	if n < 1 {
		n = 1
	}
	if n > 5 {
		n = 5
	}
	return 3 * time.Second << (n - 1)
}

// retrySlow puts a script that was only slow back to work once its wait is over.
func (s *overrideSet) retrySlow() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failed != "" && !s.slowAt.IsZero() && strings.Contains(s.failed, "draw took") && time.Since(s.slowAt) > s.slowWait() {
		s.failed, s.overruns = "", nil
		log.Printf("override %s: trying the screen again", s.source)
	}
}

// loadAgain: a file that ran out of time while it loaded (a machine that was busy with something else) is loaded once more
// when its wait is over; one that does so again and again is left alone.
func (s *overrideSet) loadAgain() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.late && s.slowN < 5 && time.Since(s.slowAt) > s.slowWait()
}

type overrides struct {
	mu   sync.Mutex // the Push's view and the web page both ask
	dirs []string   // overlay roots, after the module's own dir
	sets map[string]*overrideSet
}

func newOverrides(dirs ...string) *overrides {
	return &overrides{dirs: dirs, sets: map[string]*overrideSet{}}
}

// forget: a module's screen file is read again the next time it is asked
// for (a catalog brought another one: catalogui.go)
func (o *overrides) forget(id string) {
	if o == nil {
		return
	}
	o.mu.Lock()
	delete(o.sets, id)
	o.mu.Unlock()
}

func (o *overrides) find(m ModuleInfo) string {
	cands := []string{filepath.Join(m.Dir, "push_ui.js")}
	for _, d := range o.dirs {
		cands = append(cands, filepath.Join(d, m.ID, "push_ui.js"))
	}
	for _, c := range cands {
		if exists(c) {
			return c
		}
	}
	return ""
}

// get loads (once) the overrides for a module. nil: the module has none.
func (o *overrides) get(modulesDir, id string) *overrideSet {
	if o == nil {
		return nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	tries := 0
	if s, ok := o.sets[id]; ok {
		if s == nil || !s.loadAgain() {
			if s != nil {
				s.retrySlow()
			}
			return s
		}
		tries = s.slowN
		log.Printf("override %s: loading the screen again", s.source)
	}
	o.sets[id] = nil
	m, ok := findModule(modulesDir, id)
	if !ok {
		return nil
	}
	path := o.find(m)
	if path == "" {
		return nil
	}
	set := &overrideSet{module: id, source: path}
	o.sets[id] = set
	src, err := os.ReadFile(path)
	if err != nil {
		set.failed = err.Error()
		return set
	}
	vm := goja.New()
	set.vm = vm
	push := vm.NewObject()
	push.Set("widget", func(call goja.FunctionCall) goja.Value {
		spec := call.Argument(0).ToObject(vm)
		var keys []string
		vm.ExportTo(spec.Get("keys"), &keys)
		fn, ok := goja.AssertFunction(spec.Get("draw"))
		if !ok || len(keys) == 0 || len(keys) > 8 {
			panic(vm.NewTypeError("push.widget needs keys (1..8) and a draw function"))
		}
		set.widgets = append(set.widgets, &ovWidget{keys: keys, draw: fn})
		return goja.Undefined()
	})
	push.Set("compartment", func(call goja.FunctionCall) goja.Value {
		spec := call.Argument(0).ToObject(vm)
		c := &ovCompartment{id: jsStr(spec.Get("id")), label: jsStr(spec.Get("label"))}
		if c.label == "" {
			c.label = c.id // a compartment without a label: its id (it crashed Pung)
		}
		if kv := spec.Get("keys"); kv != nil && !goja.IsUndefined(kv) && !goja.IsNull(kv) {
			vm.ExportTo(kv, &c.keys) //nolint:errcheck
		}
		// pages: [{label, keys}] — the encoder pages, e.g. the cards of the
		// module's web section; their keys are the compartment's keys
		if pv := spec.Get("pages"); pv != nil && !goja.IsUndefined(pv) && !goja.IsNull(pv) {
			// read field by field: ExportTo maps Go field names, not JS ones
			arr := pv.ToObject(vm)
			c.keys = nil
			for i := 0; i < int(arr.Get("length").ToInteger()); i++ {
				o := arr.Get(fmt.Sprint(i)).ToObject(vm)
				pg := ovPage{}
				if l := o.Get("label"); l != nil && !goja.IsUndefined(l) {
					pg.label = l.String()
				}
				if kv := o.Get("keys"); kv != nil && !goja.IsUndefined(kv) {
					vm.ExportTo(kv, &pg.keys) //nolint:errcheck
				}
				if sv := o.Get("screen"); sv != nil && !goja.IsUndefined(sv) {
					fn, ok := goja.AssertFunction(sv)
					if !ok {
						panic(vm.NewTypeError("push.compartment: a page's screen must be a function"))
					}
					pg.screen = fn
				}
				if q := o.Get("strip"); q != nil && !goja.IsUndefined(q) {
					pg.noTab = !q.ToBoolean()
				}
				if q := o.Get("when"); q != nil && !goja.IsUndefined(q) && !goja.IsNull(q) {
					at := &pg.when
					for _, one := range strings.Split(q.String(), ",") { // (several: all of them)
						k, val, ok := strings.Cut(one, "=")
						k = strings.TrimSpace(k)
						w := &ovWhen{key: strings.TrimSuffix(k, "!"), val: strings.TrimSpace(val), not: strings.HasSuffix(k, "!")}
						if !ok || w.key == "" {
							panic(vm.NewTypeError("push.compartment: a page's when is \"key=Value\" or \"key!=Value\", or several of them with commas"))
						}
						*at, at = w, &w.and
						if !slices.Contains(c.whenKeys, w.key) {
							c.whenKeys = append(c.whenKeys, w.key)
						}
					}
				}
				pg.cards = cardSpecs(vm, o)
				c.pages = append(c.pages, pg)
				c.keys = append(c.keys, pg.keys...)
			}
		}
		if v := spec.Get("screen"); v != nil && !goja.IsUndefined(v) {
			fn, ok := goja.AssertFunction(v)
			if !ok {
				panic(vm.NewTypeError("push.compartment: screen must be a function"))
			}
			c.screen = fn
		}
		if kv := spec.Get("extra_keys"); kv != nil && !goja.IsUndefined(kv) && !goja.IsNull(kv) {
			vm.ExportTo(kv, &c.extraKeys) //nolint:errcheck
		}
		for _, k := range c.whenKeys {
			if !slices.Contains(c.extraKeys, k) {
				c.extraKeys = append(c.extraKeys, k)
			}
		}
		if kv := spec.Get("live_keys"); kv != nil && !goja.IsUndefined(kv) && !goja.IsNull(kv) {
			vm.ExportTo(kv, &c.liveKeys) //nolint:errcheck
		}
		if v := spec.Get("wheel"); v != nil && !goja.IsUndefined(v) && !goja.IsNull(v) {
			c.wheel = v.String()
		}
		if v := spec.Get("wheel_press"); v != nil && !goja.IsUndefined(v) && !goja.IsNull(v) {
			c.wheelPress = v.String()
		}
		// front_panel: the screen is the whole display. (Its first name was
		// "takeover", still read: that word now means a module whose whole
		// surface is another app's, handover.go.)
		for _, name := range []string{"front_panel", "takeover"} {
			if v := spec.Get(name); v != nil && !goja.IsUndefined(v) && v.ToBoolean() {
				c.takeover = true
			}
		}
		if v := spec.Get("draws_tabs"); v != nil && !goja.IsUndefined(v) && v.ToBoolean() {
			c.drawsTabs = true
		}
		if v := spec.Get("group"); v != nil && !goja.IsUndefined(v) && !goja.IsNull(v) {
			c.group = strings.TrimSpace(v.String())
		}
		if v := spec.Get("shown"); v != nil && !goja.IsUndefined(v) && v.ToBoolean() {
			c.shown = true
		}
		if v := spec.Get("row"); v != nil && !goja.IsUndefined(v) {
			fn, ok := goja.AssertFunction(v)
			if !ok {
				panic(vm.NewTypeError("push.compartment: row must be a function"))
			}
			c.row = fn
		}
		if v := spec.Get("cards"); v != nil && !goja.IsUndefined(v) && v.ToBoolean() {
			c.cards = true
		}
		if c.takeover && c.screen == nil {
			panic(vm.NewTypeError("push.compartment: front_panel needs a screen"))
		}
		// segments: [{id, label, rect: [x, y, w, h], keys: [...up to 8]}] —
		// the front panel's sections, each one press away (segments.go)
		if sv := spec.Get("segments"); sv != nil && !goja.IsUndefined(sv) && !goja.IsNull(sv) {
			if !c.takeover {
				panic(vm.NewTypeError("push.compartment: segments need a front_panel"))
			}
			arr := sv.ToObject(vm)
			n := int(arr.Get("length").ToInteger())
			if n > 8 {
				panic(vm.NewTypeError("push.compartment: at most 8 segments (one a lower button)"))
			}
			for i := 0; i < n; i++ {
				o := arr.Get(fmt.Sprint(i)).ToObject(vm)
				sg := &ovSegment{}
				if v := o.Get("id"); v != nil && !goja.IsUndefined(v) && !goja.IsNull(v) {
					sg.id = v.String()
				}
				sg.label = sg.id
				if v := o.Get("label"); v != nil && !goja.IsUndefined(v) && !goja.IsNull(v) && v.String() != "" {
					sg.label = v.String()
				}
				if kv := o.Get("keys"); kv != nil && !goja.IsUndefined(kv) && !goja.IsNull(kv) {
					vm.ExportTo(kv, &sg.keys) //nolint:errcheck
				}
				if kv := o.Get("assign"); kv != nil && !goja.IsUndefined(kv) && !goja.IsNull(kv) {
					vm.ExportTo(kv, &sg.assign) //nolint:errcheck
					if len(sg.assign) > 8 {
						panic(vm.NewTypeError("push.compartment: segment " + sg.id + " assigns at most 8 keys"))
					}
				}
				var r []float64
				if rv := o.Get("rect"); rv != nil && !goja.IsUndefined(rv) && !goja.IsNull(rv) {
					vm.ExportTo(rv, &r) //nolint:errcheck
				}
				switch {
				case sg.id == "" || c.segment(sg.id) != nil:
					panic(vm.NewTypeError("push.compartment: each segment needs an id of its own"))
				case len(sg.keys) == 0 || len(sg.keys) > 8:
					panic(vm.NewTypeError("push.compartment: segment " + sg.id + " needs keys (1..8)"))
				case len(r) != 4:
					panic(vm.NewTypeError("push.compartment: segment " + sg.id + " needs a rect [x, y, w, h]"))
				}
				for j := range sg.rect {
					sg.rect[j] = int(math.Round(r[j]))
				}
				sg.cards = cardSpecs(vm, o)
				c.segments = append(c.segments, sg)
			}
		}
		if v := spec.Get("draws_segments"); v != nil && !goja.IsUndefined(v) && v.ToBoolean() {
			c.drawsSegments = true
		}
		// assign_pages: [{label, keys: [...up to 8]}]: ASSIGN's MORE starts with them
		if av := spec.Get("assign_pages"); av != nil && !goja.IsUndefined(av) && !goja.IsNull(av) {
			arr := av.ToObject(vm)
			for i := 0; i < int(arr.Get("length").ToInteger()); i++ {
				o := arr.Get(fmt.Sprint(i)).ToObject(vm)
				pg := assignPage{}
				if v := o.Get("label"); v != nil && !goja.IsUndefined(v) && !goja.IsNull(v) {
					pg.name = v.String()
				}
				if kv := o.Get("keys"); kv != nil && !goja.IsUndefined(kv) && !goja.IsNull(kv) {
					vm.ExportTo(kv, &pg.keys) //nolint:errcheck
				}
				if pg.name == "" || len(pg.keys) == 0 || len(pg.keys) > 8 {
					panic(vm.NewTypeError("push.compartment: each of assign_pages needs a label and keys (1..8)"))
				}
				c.assignPages = append(c.assignPages, pg)
			}
		}
		if c.id == "" || c.id == "undefined" || len(c.keys) == 0 {
			panic(vm.NewTypeError("push.compartment needs an id and keys"))
		}
		if c.label == "" || c.label == "undefined" {
			c.label = c.id
		}
		set.compartments = append(set.compartments, c)
		return goja.Undefined()
	})
	// push.envelopeTimes(fn): what the module's engine makes of its stage
	// knobs, in seconds. fn(env) gets {stages: [{role, label, key, raw,
	// level_key, level, plateau}], rates, value(key)} for one envelope Pung has
	// recognized and returns each segment's seconds (null: Pung's own
	// estimate). It runs when the envelope is drawn or watched, never on
	// the live clock's tick.
	push.Set("envelopeTimes", func(call goja.FunctionCall) goja.Value {
		fn, ok := goja.AssertFunction(call.Argument(0))
		if !ok {
			panic(vm.NewTypeError("push.envelopeTimes needs a function"))
		}
		set.envTimes = fn
		return goja.Undefined()
	})
	// push.display(fn): how the module's values read, wherever Pung writes
	// one (its own pages, the row under a screen, the values a screen gets):
	// fn(key, raw) returns a text, {value, unit}, or nothing for Pung's own.
	// For a module that answers bare numbers (Surge's attack as a log2 of
	// seconds, a cutoff 0..1) the screen file knows what they mean.
	push.Set("display", func(call goja.FunctionCall) goja.Value {
		fn, ok := goja.AssertFunction(call.Argument(0))
		if !ok {
			panic(vm.NewTypeError("push.display needs a function"))
		}
		set.display = fn
		return goja.Undefined()
	})
	// push.unused([keys]): keys the module declares that do nothing (Omega's
	// grv_type, read by nothing since rumble and sequence run together; its
	// GEN engine's keys, an engine its model list never offers): no page of
	// leftovers in Pung's view. Live and the web page still list them.
	push.Set("unused", func(call goja.FunctionCall) goja.Value {
		list, ok := call.Argument(0).Export().([]any)
		if !ok {
			panic(vm.NewTypeError("push.unused needs a list of keys"))
		}
		if set.unused == nil {
			set.unused = map[string]bool{}
		}
		for _, x := range list {
			if k, _ := x.(string); k != "" {
				set.unused[k] = true
			}
		}
		return goja.Undefined()
	})
	// push.short(fn): what an encoder is called in the row under a screen
	// and on Pung's default pages: fn(key, name) returns a name, or nothing
	// for the module's. Where the page already says what the knobs belong
	// to (SIMIAN's KICK / BD TONE), "PITCH" where the module says "Kick
	// Pitch" and the row would cut it to "KICK PI.".
	push.Set("short", func(call goja.FunctionCall) goja.Value {
		fn, ok := goja.AssertFunction(call.Argument(0))
		if !ok {
			panic(vm.NewTypeError("push.short needs a function"))
		}
		set.short = fn
		return goja.Undefined()
	})
	// push.theme({ground, panel, ink, dim, faint, rule, accent, knob}): the
	// instrument's look for Pung's default pages (theme.go)
	push.Set("theme", func(call goja.FunctionCall) goja.Value {
		o, ok := call.Argument(0).Export().(map[string]any)
		if !ok {
			panic(vm.NewTypeError("push.theme needs an object"))
		}
		set.themeSpec = o
		return goja.Undefined()
	})
	// push.head({control}): the instrument has a head over its strips (stripshead.go), with this control in it
	push.Set("head", func(call goja.FunctionCall) goja.Value {
		o, _ := call.Argument(0).Export().(map[string]any)
		k, _ := o["control"].(string)
		if k == "" {
			panic(vm.NewTypeError("push.head needs {control: key}"))
		}
		set.headKey = k
		return goja.Undefined()
	})
	vm.Set("push", push)
	prog, err := screenProgram(path, src)
	if err == nil { // (the limit is for what the file does, not for how long it is: a large one took most of it to read alone, on a busy machine)
		timer := time.AfterFunc(ovLoadLimit, func() { vm.Interrupt(ovLoadLate) })
		_, err = vm.RunProgram(prog)
		timer.Stop()
	}
	if err != nil {
		set.failed = "load: " + firstLine(err.Error())
		if strings.Contains(err.Error(), ovLoadLate) {
			set.late, set.slowAt, set.slowN = true, time.Now(), tries+1
		}
		log.Printf("override %s: %s (the native page stays)", path, set.failed)
		return set
	}
	log.Printf("override %s: %d widget(s), %d compartment(s)", path, len(set.widgets), len(set.compartments))
	displaySetsMu.Lock()
	displaySets[id] = set // push.display, for this module's values everywhere
	displaySetsMu.Unlock()
	return set
}

// ovLoadLimit: how long a screen file may take to say what it has. It is there to stop one that never ends, and it is the
// clock's time, not the file's own: on a machine that is busy a sound file took 400 ms for what is 10 ms of work.
var ovLoadLimit = 2 * time.Second

const ovLoadLate = "push_ui.js took too long to load"

// screenProgram: a screen file, translated. Every view of an instrument (the Push's, a window's, each strip of a page) runs the
// file in a world of its own, but reading it is the same work each time, and most of the time a view took to open; so a file
// is translated once and kept as long as it is the same file. A few are kept: what is open at once.
func screenProgram(path string, src []byte) (*goja.Program, error) {
	sum := sha256.Sum256(src)
	programs.mu.Lock()
	defer programs.mu.Unlock() // (held while one is translated: the views that open together wait for one, not each do it)
	for i, p := range programs.kept {
		if p.path == path && p.sum == sum {
			programs.kept = append(append(programs.kept[:i:i], programs.kept[i+1:]...), p)
			return p.prog, nil
		}
	}
	prog, err := goja.Compile(path, string(src), false)
	if err != nil {
		return nil, err
	}
	kept := slices.DeleteFunc(programs.kept, func(p screenProg) bool { return p.path == path })
	if len(kept) >= 12 {
		kept = kept[1:]
	}
	programs.kept = append(kept, screenProg{path, sum, prog})
	return prog, nil
}

type screenProg struct {
	path string
	sum  [sha256.Size]byte
	prog *goja.Program
}

var programs struct {
	mu   sync.Mutex
	kept []screenProg
}

// cardSpecs: a segment's or a page's card, or a list of them: {draw(g, v, t), keys, label, weight, with}
func cardSpecs(vm *goja.Runtime, o *goja.Object) []*ovCard {
	v := o.Get("card")
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return nil
	}
	if _, list := v.Export().([]any); !list {
		return []*ovCard{cardSpec(vm, v)}
	}
	var out []*ovCard
	arr := v.ToObject(vm)
	for i := 0; i < int(arr.Get("length").ToInteger()); i++ {
		out = append(out, cardSpec(vm, arr.Get(fmt.Sprint(i))))
	}
	return out
}

func cardSpec(vm *goja.Runtime, v goja.Value) *ovCard {
	c, spec := &ovCard{}, v.ToObject(vm)
	if d := spec.Get("draw"); d != nil && !goja.IsUndefined(d) {
		fn, ok := goja.AssertFunction(d)
		if !ok {
			panic(vm.NewTypeError("push.compartment: a card's draw must be a function"))
		}
		c.draw = fn
	}
	if kv := spec.Get("keys"); kv != nil && !goja.IsUndefined(kv) {
		vm.ExportTo(kv, &c.keys) //nolint:errcheck
	}
	if l := spec.Get("label"); l != nil && !goja.IsUndefined(l) {
		c.label = l.String()
	}
	if w := spec.Get("weight"); w != nil && !goja.IsUndefined(w) {
		c.w = w.ToFloat()
	}
	if b := spec.Get("bare"); b != nil && b.ToBoolean() {
		c.bare = true
		if t := spec.Get("tag"); t != nil && t.ToBoolean() {
			c.tagged = true // (no heading, but what the picture says of itself stands at the right, over it)
		}
	}
	if b := spec.Get("own"); b != nil && b.ToBoolean() {
		c.own = true
	}
	if b := spec.Get("quiet"); b != nil && b.ToBoolean() {
		c.quiet = true
	}
	if w := spec.Get("with"); w != nil && !goja.IsUndefined(w) {
		c.with = w.String()
	}
	return c
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// placement: where a widget sits in a bank, as columns [col, col+span).
type placement struct {
	w         *ovWidget
	col, span int
	full      bool           // a takeover: the whole panel, from 0,0
	offline   bool           // for the web page: its time does not count against the Push's budget
	info      map[string]any // more for v: $page, $pages, $knobs... (takeover)
	live      *liveSession   // the sound's live session: g.envelope draws it moving (nil: still)
	liveOut   liveOut        // ... its latest frame
	liveKey   string         // names this placement's pictures across frames
	fx        bool           // the module is an audio effect: its envelopes follow audio, not notes
	pal       *palette       // the module's theme, on a page Pung draws (theme.go); nil on a front panel
	// in a strip (strip.go): at: where a band screen or a widget lies in it; card: a maker's drawing in a card, in rect
	at   *image.Point
	card bool
	rect image.Rectangle
	said *picSaid // what the picture says of itself, beside itself (nil: nobody asks)
}

// picSaid: what a picture said while it was drawn. It is the answer to the one who had it drawn: an instrument's strips
// (strips.go) are drawn through one set of screens, each by a view of its own.
type picSaid struct {
	segs   map[string][4]int // where it put its segments (g.segment), over their declared rects; nil: where they were declared
	tag    string            // what a card says at its head's right (g.tag)
	tagKey string            // the control whose list a press on it opens (g.tag(text, key))
}

// place finds the widgets whose keys a bank shows side by side, in order.
func (s *overrideSet) place(keys []string) []placement {
	if s == nil || s.failed != "" || s.off {
		return nil
	}
	var out []placement
	used := make([]bool, len(keys))
	for _, w := range s.widgets {
		for c := 0; c+len(w.keys) <= len(keys); c++ {
			match := true
			for i, k := range w.keys {
				if keys[c+i] != k || used[c+i] {
					match = false
					break
				}
			}
			if match {
				for i := range w.keys {
					used[c+i] = true
				}
				out = append(out, placement{w: w, col: c, span: len(w.keys)})
				break
			}
		}
	}
	return out
}

type ovValue struct {
	Value, Display, Unit, Name string
	Frac                       float64
	Type                       string   // the parameter's (float, int, enum, ...)
	Min, Max                   float64  // its range, as the module states it
	Options                    []string // an enum's choices, in order
	Known                      bool     // a value has been read (else Frac is 0 and means nothing)
	// Now: where modulation puts it this frame (0..1 of the range), when
	// HasNow: the module's live_mod (livemod.go)
	Now    float64
	HasNow bool
	// RangeLo, RangeHi: how far Pung's own modulation can take it (0..1 of its range), when HasRange (modrange.go)
	RangeLo, RangeHi float64
	HasRange         bool
	// ModLo, ModHi: how far everything the instrument has moves it; Voices: where each sounding voice has it now (modhand.go)
	ModLo, ModHi float64
	HasMod       bool
	Voices       []float64
	Said         string // what its maker calls it in a strip's row (push.compartment's row)
}

// render draws one widget into its own image (so it cannot draw outside its
// frame) and copies that into the screen. false: it failed and is now off.
func (s *overrideSet) render(dst *image.NRGBA, p placement, vals map[string]ovValue, touched string, sc color.NRGBA) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, h := p.span*colW-8, ovHeight
	if p.full {
		w, h = scrW, scrH
	}
	if p.card {
		w, h = p.rect.Dx(), p.rect.Dy()
	}
	// A screen is a function of its values: while they are the same, so is
	// the picture, and the script does not run. A frame in which nothing
	// changed costs a copy, less than Pung's own page costs to draw; only a
	// picture that moves by itself (it read the time, or shows a sounding
	// envelope) is drawn every frame. UX-GUIDELINES.md, "A custom screen
	// costs no more than Pung's own".
	rec := recOf(dst) // the frame is recorded (a device's window: oprec.go): a kept picture needs its steps
	strip := rec != nil && rec.strip
	slot := fmt.Sprintf("%v|%d|%d|%t|%t|%t%s", p.w.keys, p.col, p.span, p.full, strip, p.card, p.liveKey[:map[bool]int{true: len(p.liveKey)}[p.card]]) // (the strip look draws more: modrange.go)
	sig := frameSig(w, h, sc, p, vals, touched)
	if k := s.kept[slot]; k != nil && k.sig == sig && !k.moving && !(k.sound && p.liveOut.Active && p.liveOut.Spec != nil) && s.failed == "" && (rec == nil || k.ops != nil) {
		putFrameRec(dst, k.img, p, w, h, k.ops, s.ownKind(strip, slot, k.img, p))
		s.picTick++
		k.used = s.picTick
		if p.said != nil {
			*p.said = picSaid{k.segs, k.tag, k.tagKey}
		}
		return true
	}
	// on a page Pung draws in the module's theme, Pung's named colours are
	// the theme's ("fg" on a light ground is its ink, not white)
	oc := func(c string, slot color.NRGBA) color.NRGBA {
		if p.pal != nil {
			switch c {
			case "fg":
				return p.pal.fg
			case "dim":
				return p.pal.dim
			case "faint":
				return p.pal.faint
			case "line":
				return p.pal.line
			case "slot", "":
				return slot
			}
		}
		return ovColor(c, slot)
	}
	moving, sound := false, false
	var segs map[string][4]int // g.segment: where this frame put its segments
	tag := ""                  // g.tag: what a card says at its head's right
	tagKey := ""               // and the control whose list a press on it opens
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	if rec != nil {
		recBegin(img).strip = strip // (the frame's look, for what Pung adds to a screen: modrange.go)
		defer recEnd(img)           // (whatever way this leaves: nothing is left registered)
	}
	vm := s.vm
	g := vm.NewObject()
	g.Set("w", w)
	g.Set("h", h)
	// (a colour left out arrives as nil: read as it stood, that ended Pung, not
	// the screen. Found 2026-11-28 by the panel runtime's test)
	col := func(v goja.Value) color.NRGBA {
		if v == nil { // (g.fill, g.line, g.arc, g.dot with the colour left out; elsewhere it reads "undefined" and draws as before)
			panic(vm.NewTypeError("a drawing call was given no colour"))
		}
		return oc(v.String(), sc)
	}
	// g.layer(key, fn): the part of a screen that does not change. fn draws
	// it once; from then on the kept picture is copied in, which costs
	// nothing next to drawing it (a panel's ground, its frames and legends:
	// Nodal Red's took 26 to 43 ms a frame on a Push busy with its emulator).
	// It replaces what the frame holds so far, so it comes first. A new key
	// (a page, a mode) draws again; a handful are kept.
	g.Set("layer", func(call goja.FunctionCall) goja.Value {
		fn, ok := goja.AssertFunction(call.Argument(1))
		if !ok {
			panic(vm.NewTypeError("g.layer(key, fn): fn must be a function"))
		}
		key := fmt.Sprintf("%dx%d|%v|%s", w, h, sc, call.Argument(0).String())
		layer := s.layers[key]
		if layer == nil || (rec != nil && layer.ops == nil) {
			keep := img
			img = image.NewNRGBA(keep.Bounds())
			if rec != nil {
				recBegin(img).strip = strip
			}
			_, err := fn(goja.Undefined())
			var lops *opGroup
			if lr := recEnd(img); lr != nil {
				lops = lr.seal()
			}
			drawn := img
			img = keep
			if err != nil {
				panic(err)
			}
			if s.layers == nil {
				s.layers = map[string]*keptLayer{}
			}
			layer = &keptLayer{img: drawn, ops: lops}
			s.layers[key] = layer
		}
		s.picTick++
		layer.used = s.picTick
		dropOld(s.layers, ovKeepLayers)
		copy(img.Pix, layer.img.Pix)
		if rc := recOf(img); rc != nil {
			rc.layer(layer.ops)
		}
		return goja.Undefined()
	})
	g.Set("fill", func(x, y, ww, hh float64, c goja.Value) { rect(img, int(x), int(y), int(ww), int(hh), col(c)) })
	g.Set("line", func(x1, y1, x2, y2, width float64, c goja.Value) { aaLine(img, x1, y1, x2, y2, width, col(c)) })
	g.Set("arc", func(cx, cy, r, from, sweep, width float64, c goja.Value) {
		arc(img, cx, cy, r, from, sweep, width, col(c))
	})
	g.Set("dot", func(x, y, r float64, c goja.Value) { disc(img, x, y, r, col(c)) })
	// a curve in one call: pts is [[x,y], ...] or [x0,y0,x1,y1,...]; hundreds
	// of g.line calls from JS cost more than the 8 ms a draw has
	// g.curve(points): the curve kept on Pung's side. A picture of many curves that stand still (a map's threads) hands each
	// over once and then says only its number: g.poly, g.area, g.bead and g.grip take what this gives in the points' place
	g.Set("curve", func(call goja.FunctionCall) goja.Value {
		return vm.ToValue(&keptCurve{pts: ovPoints(vm, call.Argument(0))})
	})
	// g.bead(curve, 0..1, r, colour): a dot that far along it
	g.Set("bead", func(c goja.Value, u, r float64, cc goja.Value) {
		if k, ok := c.Export().(*keptCurve); ok {
			x, y := k.at(u)
			disc(img, x, y, r, col(cc))
		}
	})
	g.Set("poly", func(call goja.FunctionCall) goja.Value {
		pts := ovPoints(vm, call.Argument(0))
		w, c := call.Argument(1).ToFloat(), col(call.Argument(2))
		if rc := recOf(img); rc != nil && strip { // a window's strip: one stroke; {glow: 0..1, dash: pixels} for a card
			glow, dash := 0.0, 0.0
			if o, ok := call.Argument(3).Export().(map[string]any); ok {
				glow, dash = numOf(o["glow"]), numOf(o["dash"])
			}
			rc.curve(flat(pts), w, c, glow, dash)
			return goja.Undefined()
		}
		for i := 1; i < len(pts); i++ {
			aaLine(img, pts[i-1][0], pts[i-1][1], pts[i][0], pts[i][1], w, c)
		}
		return goja.Undefined()
	})
	// the area between a curve and a base line, filled (pts as for poly)
	g.Set("area", func(call goja.FunctionCall) goja.Value {
		pts := ovPoints(vm, call.Argument(0))
		base, c := call.Argument(1).ToFloat(), col(call.Argument(2))
		if rc := recOf(img); rc != nil && strip {
			if p.card { // a card's fill fades toward its base
				rc.area(flat(pts), base, alpha(c, float64(c.A)/255*0.36), alpha(c, float64(c.A)/255*0.03))
			} else {
				rc.area(flat(pts), base, c, c)
			}
			return goja.Undefined()
		}
		for i := 1; i < len(pts); i++ {
			x0, y0, x1, y1 := pts[i-1][0], pts[i-1][1], pts[i][0], pts[i][1]
			for x := int(x0); x < int(x1); x++ {
				y := y0 + (y1-y0)*(float64(x)-x0)/math.Max(1, x1-x0)
				top, bot := int(math.Min(y, base)), int(math.Max(y, base))
				rect(img, x, top, 1, bot-top, c)
			}
		}
		return goja.Undefined()
	})
	// {color}: the picture in the module's own colour (an instrument's
	// panel: Vavra's amber, Xenia's orange) instead of the slot's. Its live
	// marks stay in the modulation colour, as everywhere.
	accent := func(o map[string]any) color.NRGBA {
		if c, ok := o["color"].(string); ok && c != "" {
			return oc(c, sc)
		}
		return p.pal.accentOr(sc)
	}
	// keyOf: the key a role names, when it names one this screen was given
	keyOf := func(o map[string]any, role string) string {
		if k, ok := o[role].(string); ok {
			if _, ok := vals[k]; ok {
				return k
			}
		}
		return ""
	}
	// Pung's envelope (envmodel.go, visuals.go): the one picture every
	// envelope gets, on the default view, a module's screen and the web
	// page. g.envelope(x, y, w, h, {keys: [...], labels}) finds the envelope
	// among the keys by Pung's own rules; or name the stages: {attack,
	// decay, hold, sustain, slope, release, delay} or {time1.., rate1..,
	// level1..}, each a KEY (its value and touch read for you) or a number
	// 0..1. It runs live (every note a dot on its clock) wherever the sound
	// is watched. Returns whether it drew one.
	g.Set("envelope", func(call goja.FunctionCall) goja.Value {
		x, y := call.Argument(0).ToFloat(), call.Argument(1).ToFloat()
		ww, hh := call.Argument(2).ToFloat(), call.Argument(3).ToFloat()
		o, _ := call.Argument(4).Export().(map[string]any)
		keys, vv, labels := envSpecKeys(o, vals)
		if len(keys) == 0 {
			return vm.ToValue(false)
		}
		if t, ok := o["touched"].(string); ok && t != "" {
			touched = t
		}
		signed, _ := o["signed"].(bool) // levels about the middle, each note from there
		e := envShapeWith(keys, vv, touched, signed)
		e.Labels = labels
		// {levels: {sustain: 0.17, ...}}: where a stage's level is drawn, when
		// the module's level is not its knob's (TinyK hears its EG squared):
		// the stage stays its key (its time, its touch, the live dots)
		if lv, ok := o["levels"].(map[string]any); ok {
			for role, x := range lv {
				if i := e.seg(role); i >= 0 {
					switch f := x.(type) {
					case float64:
						e.Segs[i].Level = math.Max(0, math.Min(1, f))
					case int64:
						e.Segs[i].Level = math.Max(0, math.Min(1, float64(f)))
					}
				}
			}
		}
		// {curves: {attack: c, decay: c, release: c}}: each stage's bend, a
		// number or a key whose value is one: the level runs
		// (e^(c*t)-1)/(e^c-1) of its way at time t (envCurve)
		if cv, ok := o["curves"].(map[string]any); ok {
			for role, x := range cv {
				i := e.seg(role)
				if i < 0 {
					continue
				}
				switch c := x.(type) {
				case float64:
					e.Segs[i].Curve = c
				case int64:
					e.Segs[i].Curve = float64(c)
				case []any: // a table: how far along its levels at evenly spaced times (0..1)
					for _, x := range c {
						switch f := x.(type) {
						case float64:
							e.Segs[i].Table = append(e.Segs[i].Table, f)
						case int64:
							e.Segs[i].Table = append(e.Segs[i].Table, float64(f))
						}
					}
				case map[string]any: // {root: n}: the level's n-th root straight in time; {exp: c}
					if r, ok := c["root"].(float64); ok {
						e.Segs[i].Root = r
					} else if r, ok := c["root"].(int64); ok {
						e.Segs[i].Root = float64(r)
					}
					if x, ok := c["exp"].(float64); ok {
						e.Segs[i].Curve = x
					} else if x, ok := c["exp"].(int64); ok {
						e.Segs[i].Curve = float64(x)
					}
				case string:
					if ov, ok := vals[c]; ok && ov.Known {
						if f, err := strconv.ParseFloat(strings.TrimSpace(ov.Value), 64); err == nil {
							e.Segs[i].Curve = f
						}
					}
				}
			}
		}
		// every time a key: the envelope can be watched. A level may be a number: an envelope that always falls to nothing, or stays up
		// until the key is let go, runs like any other (Mono Voice's stood still for it)
		real := true
		for _, k := range keys {
			if strings.HasPrefix(k, "#") && k != "#sustain" {
				real = false
			}
		}
		// {still: true}: the module knows its envelope does not run as a
		// held note would (a one-shot, a loop): its shape, and no dots
		if st, _ := o["still"].(bool); st {
			real, e.Still = false, true
		}
		if p.live != nil && e.Known && real {
			ks := envKeysSorted(keys)
			key := p.liveKey + "/env/" + ks[0]
			p.live.want(key, picGroup{kind: "env", keys: keys, fx: p.fx, secs: s.envSecsLocked(keys, vv, nil)}, vv)
			e.Live = p.liveOut.Envs[key]
			if e.Live != nil && (len(e.Live.Voices) > 0 || e.Live.Retrig > 0) {
				moving = true // notes on the envelope: the next frame differs
			}
		}
		e.Pal = p.pal
		drawEnvelope(img, image.Rect(int(x), int(y), int(x+ww), int(y+hh)), e, accent(o))
		return vm.ToValue(true)
	})
	// Pung's filter, LFO and mix (visuals_shapes.go), as the default view
	// and the web page draw them. A part is a KEY (value and touch read for
	// you) or a number 0..1; a filter's type and an LFO's shape may also be
	// a name ("LP 24 dB", "Saw Up").
	part := func(o map[string]any, role string, touch *string) (ovValue, bool) {
		switch v := o[role].(type) {
		case string:
			if ov, ok := vals[v]; ok {
				if v == touched {
					*touch = role
				}
				return ov, true
			}
			if role == "type" || role == "shape" {
				return ovValue{Display: v, Known: true}, true // a name
			}
			return ovValue{}, true // a key this screen was not given: unknown
		case int64:
			return ovValue{Frac: float64(v), Known: true}, true
		case float64:
			return ovValue{Frac: v, Known: true}, true
		}
		return ovValue{}, false
	}
	rectOf := func(call goja.FunctionCall) image.Rectangle {
		x, y := call.Argument(0).ToFloat(), call.Argument(1).ToFloat()
		return image.Rect(int(x), int(y), int(x+call.Argument(2).ToFloat()), int(y+call.Argument(3).ToFloat()))
	}
	g.Set("filter", func(call goja.FunctionCall) goja.Value {
		f := filterShape{Known: true, Kind: "lp", Poles: 2}
		if o, ok := call.Argument(4).Export().(map[string]any); ok {
			if v, ok := part(o, "cutoff", &f.Touched); ok {
				f.Cutoff, f.Known = v.Frac, f.Known && v.Known
			}
			// {at}: where the response really stands (0..1 across the picture)
			// when the engine maps its knob unevenly (a 303's cutoff), with
			// cutoff still the key: the spectrum stays live behind it
			switch at := o["at"].(type) {
			case float64:
				f.Cutoff = math.Max(0, math.Min(1, at))
			case int64:
				f.Cutoff = math.Max(0, math.Min(1, float64(at)))
			}
			// {set}: with at, where its knob has it, when the sound has it elsewhere (at): both are drawn, and the
			// point stands at the knob's
			if s, ok := o["set"]; ok && o["at"] != nil {
				if x := math.Max(0, math.Min(1, numOf(s))); math.Abs(x-f.Cutoff) > 0.002 {
					f.Set, f.Moved = x, true
				}
			}
			if v, ok := part(o, "resonance", &f.Touched); ok {
				f.Res, f.HasRes, f.Known = v.Frac, true, f.Known && v.Known
			}
			if v, ok := part(o, "type", &f.Touched); ok {
				f.TypeName = v.Display
				if f.TypeName == "" {
					f.TypeName = v.Value
				}
				f.Kind, f.Poles = filterKind(f.TypeName)
				f.Known = f.Known && v.Known
			}
		}
		if o, ok := call.Argument(4).Export().(map[string]any); ok && o["at"] == nil {
			var t string
			cut, _ := part(o, "cutoff", &t)
			res, _ := part(o, "resonance", &t)
			f.withModulation(cut, res) // where the module's modulation has it now (livemod.go)
			if f.Moved {
				moving = true
			}
		}
		c := p.pal.accentOr(sc)
		if o, ok := call.Argument(4).Export().(map[string]any); ok {
			c = accent(o)
			// live: the sound's spectrum behind the response, as on Pung's
			// own pages (it is the device's output: one for every filter)
			if k := keyOf(o, "cutoff"); k != "" && p.live != nil {
				p.live.want(p.liveKey+"/filter/"+k, picGroup{kind: "filter", keys: map[string]string{"cutoff": k}}, vals)
				sound = true
				f.Spectrum = p.liveOut.Spec
				if f.Spectrum != nil && p.liveOut.Active {
					moving = true
				}
			}
		}
		if o, ok := call.Argument(4).Export().(map[string]any); ok {
			f.CutKey, f.ResKey = keyOf(o, "cutoff"), keyOf(o, "resonance") // (a window's pointer takes hold of its point)
		}
		f.Pal = p.pal
		drawFilter(img, rectOf(call), f, c)
		return goja.Undefined()
	})
	// g.spectrum(x, y, w, h): what the sound has now, over the same axis as g.filter's (20 Hz to 20 kHz, evenly by
	// octaves), for a picture of a maker's own that stands on it (a filter effect's response, an equalizer): drawn
	// first, behind it. Returns whether there was a sound to draw.
	g.Set("spectrum", func(call goja.FunctionCall) goja.Value {
		if p.live == nil {
			return vm.ToValue(false)
		}
		sound = true
		p.live.want(p.liveKey+"/filter/spectrum", picGroup{kind: "filter", keys: map[string]string{}}, vals)
		cols := p.liveOut.Spec
		if len(cols) < 2 {
			return vm.ToValue(false)
		}
		if p.liveOut.Active {
			moving = true
		}
		r := rectOf(call)
		x0, x1, top, base := float64(r.Min.X), float64(r.Max.X), float64(r.Min.Y), float64(r.Max.Y)
		P := palOf(p.pal)
		if rc := recOf(img); rc != nil && strip { // a strip's: one area and its edge, not a column a pixel
			rc.area(spectrumLine(cols, x0, x1, top, base), base, alpha(P.specLine, 0.5), alpha(P.specLine, 0.12))
			return vm.ToValue(true)
		}
		drawSpectrum(img, P, cols, x0, x1-1, top, base)
		return vm.ToValue(true)
	})
	// g.grip(x, y, w, h, {up, across, travel}): a place of a maker's own drawing
	// that holds a control (a fader, a switch, a slider drawn by hand): in a
	// window it is dragged where it stands, as Pung's pictures' points are
	// (picgrab.go). up, across: the keys a way up and a way across move; travel:
	// the pixels a whole range takes (the area's height up, its width across).
	// A tap on a switch (two states) turns it over. Draws nothing.
	g.Set("grip", func(call goja.FunctionCall) goja.Value {
		kept, _ := call.Argument(0).Export().(*keptCurve)
		var r image.Rectangle
		var o map[string]any
		if kept != nil { // held anywhere along a curve
			o, _ = call.Argument(1).Export().(map[string]any)
		} else {
			r = rectOf(call)
			o, _ = call.Argument(4).Export().(map[string]any)
		}
		if o == nil || (kept == nil && r.Empty()) || (kept != nil && len(kept.pts) < 2) {
			return goja.Undefined()
		}
		travel := 0.0
		switch t := o["travel"].(type) {
		case float64:
			travel = t
		case int64:
			travel = float64(t)
		}
		per := func(span int) float64 { // (a travel below 0: the value grows the other way, down or to the left)
			if travel != 0 {
				return math.Copysign(1/math.Max(20, math.Abs(travel)), travel)
			}
			return 1 / math.Max(20, float64(span))
		}
		gp := picGrip{X: float64(r.Min.X+r.Max.X) / 2, Y: float64(r.Min.Y+r.Max.Y) / 2, Zone: r, Tap: true}
		gp.Lock, _ = o["lock"].(bool) // two controls, one at a time: the way the pointer goes first
		if kept != nil {
			gp.Path = kept.pts
			gp.X, gp.Y = kept.at(0.5)
		}
		if s, ok := o["arm"].(string); ok && s != "" { // a tap puts this source into the hand (modhand.go)
			gp.Cell = armKey + s
			grip(img, gp)
			return goja.Undefined()
		}
		if s, ok := o["hold"].(string); ok && s != "" { // an LFO's playhead, held (modhand.go)
			f := func(name string, or float64) float64 {
				switch t := o[name].(type) {
				case float64:
					return t
				case int64:
					return float64(t)
				}
				return or
			}
			gp.Hold, gp.At, gp.Turns, gp.SX, gp.Tap = s, f("at", 0), f("turns", 1), per(r.Dx()), false
			gp.Src, _ = o["source"].(string)
			grip(img, gp)
			return goja.Undefined()
		}
		if k := keyOf(o, "up"); k != "" {
			gp.KY, gp.SY = k, per(r.Dy())
			if rise := numOf(o["rise"]); rise != 0 { // the way up has a length of its own beside the way across
				gp.SY = math.Copysign(1/math.Max(20, math.Abs(rise)), rise)
			}
		}
		if k := keyOf(o, "across"); k != "" {
			gp.KX, gp.SX = k, per(r.Dx())
			if gp.Octave = numOf(o["octave"]); gp.Octave != 0 { // even in octaves, so many pixels each
				gp.Octave = math.Copysign(math.Max(4, math.Abs(gp.Octave)), gp.Octave)
			}
			if l, ok := o["stops"].([]any); ok { // from one of these values to the next (Shift: freely)
				for _, q := range l {
					gp.Stops = append(gp.Stops, numOf(q))
				}
			}
		}
		switch t := o["pick"].(type) {
		case float64:
			gp.Pick = &t
		case int64:
			f := float64(t)
			gp.Pick = &f
		}
		// one of a list (a route, a step): taking hold of it first puts the list's control on it, and what the way then
		// moves starts from where that one stands
		if k := keyOf(o, "of"); k != "" {
			num := func(name string) float64 {
				switch t := o[name].(type) {
				case float64:
					return t
				case int64:
					return float64(t)
				}
				return 0
			}
			gp.Of, gp.Item, gp.At = k, num("item"), num("at")
		}
		if k := keyOf(o, "tap"); k != "" { // a switch a tap turns over, whatever a drag of this place moves
			gp.TapKey = k
			if v, ok := o["tapAt"]; ok && v != nil {
				f := numOf(v)
				gp.TapAt = &f
			}
			if v, ok := o["tapTo"]; ok && v != nil { // or set to a value of its own
				f := numOf(v)
				gp.TapTo = &f
			}
			gp.Open, _ = o["open"].(bool) // or its list opens, however long (as a card's word does: g.tag(text, key))
		}
		if yes, _ := o["paint"].(bool); yes { // a stroke goes on into its neighbours
			gp.Paint, gp.Lo, gp.Hi = true, numOf(o["lo"]), numOf(o["hi"])
		}
		grip(img, gp)
		return goja.Undefined()
	})
	g.Set("lfo", func(call goja.FunctionCall) goja.Value {
		l := lfoShape{Known: true}
		if o, ok := call.Argument(4).Export().(map[string]any); ok {
			// {shape: [..]}: one cycle as the engine makes it, -1..1
			if tbl, ok := o["shape"].([]any); ok {
				for _, x := range tbl {
					switch f := x.(type) {
					case float64:
						l.Table = append(l.Table, math.Max(-1, math.Min(1, f)))
					case int64:
						l.Table = append(l.Table, math.Max(-1, math.Min(1, float64(f))))
					}
				}
				if t, ok := o["name"].(string); ok {
					l.WaveName = t
				}
				delete(o, "shape")
			}
			if v, ok := part(o, "shape", &l.Touched); ok {
				l.WaveName = v.Display
				if l.WaveName == "" {
					l.WaveName = v.Value
				}
				l.Wave, l.Known = lfoWave(l.WaveName), l.Known && v.Known
			}
			if v, ok := part(o, "rate", &l.Touched); ok {
				l.Rate, l.Known = v.Frac, l.Known && v.Known
			}
		}
		c := p.pal.accentOr(sc)
		if o, ok := call.Argument(4).Export().(map[string]any); ok {
			c = accent(o)
			// live: a playhead where its phase can be known (synced to Live's
			// beat, or restarted by notes at a rate in Hz), a flash where a
			// note restarts it ({sync, div, trig}: the keys that say how it
			// runs, livefx.go); still where it runs free
			if p.live != nil && (keyOf(o, "shape") != "" || keyOf(o, "rate") != "") {
				keys := map[string]string{}
				for _, role := range []string{"shape", "rate", "sync", "div", "trig"} {
					if k := keyOf(o, role); k != "" {
						keys[role] = k
					}
				}
				lv := vals
				// trig as true or false: the screen says whether notes restart
				// it, where no key says it in words (the Virus's key trigger is
				// Off or the phase it restarts at)
				if b, ok := o["trig"].(bool); ok {
					lv = make(map[string]ovValue, len(vals)+1)
					for k, x := range vals {
						lv[k] = x
					}
					keys["trig"] = "#trig"
					lv["#trig"] = ovValue{Display: map[bool]string{true: "On", false: "Off"}[b], Known: true}
				}
				key := p.liveKey + "/lfo/" + keys["shape"] + "|" + keys["rate"]
				p.live.want(key, picGroup{kind: "lfo", keys: keys}, lv)
				l.Live = p.liveOut.LFOs[key]
				if l.Live != nil && (l.Live.Phase >= 0 || l.Live.Restart > 0) {
					moving = true
				}
			}
		}
		if o, ok := call.Argument(4).Export().(map[string]any); ok {
			l.RateKey, l.ShapeKey = keyOf(o, "rate"), keyOf(o, "shape") // (a window takes hold of its first cycle's end)
		}
		l.Pal = p.pal
		drawLFO(img, rectOf(call), l, c)
		return goja.Undefined()
	})
	g.Set("mix", func(call goja.FunctionCall) goja.Value {
		m := mixShape{Known: true, Touched: -1}
		if list, ok := call.Argument(4).Export().([]any); ok {
			for i, it := range list {
				t := ""
				v, _ := part(map[string]any{"x": it}, "x", &t)
				if t != "" {
					m.Touched = i
				}
				m.Levels, m.Known = append(m.Levels, v.Frac), m.Known && v.Known
				k, _ := it.(string)
				if _, ok := vals[k]; !ok {
					k = "" // a number: a level, no control
				}
				m.Keys = append(m.Keys, k)
			}
		}
		c := p.pal.accentOr(sc) // g.mix(x, y, w, h, [levels], {color}): in the instrument's colour
		if o, ok := call.Argument(5).Export().(map[string]any); ok {
			c = accent(o)
		}
		m.Pal = p.pal
		drawMix(img, rectOf(call), m, c)
		return goja.Undefined()
	})
	// g.knobs({accent, colors, top, names, values, tabs, ground}): a front
	// panel's encoder row, the same on every instrument (UX-GUIDELINES.md,
	// "Front panels"): under each encoder its name, a ring with its value and
	// the value with its unit, the touched one in the slot's colour. A value
	// either side of a middle (a pan, a detune: its display is signed) grows
	// from the top. accent: the rings' colour, the instrument's; colors:
	// {key: colour} for single knobs (a Dexed operator's role); top: where the
	// row begins (104, the bottom 56 pixels of the panel); names, values:
	// eight strings where the panel says what a knob is ("" leaves Pung's);
	// tabs: the lower buttons too, under a tighter row (a panel that names
	// them, draws_tabs: v.$tabs, v.$tab); ground: a colour behind the row;
	// a panel with a ground of its own (Nodal Red's red) may give label (the
	// names' colour), track (the rings' unlit part) and rules: false (it
	// draws the row's lines itself).
	// g.segment(id, x, y, w, h): this frame the segment sits here, not at its
	// declared rect (a panel that moves its sections with a value: Maze
	// Voice's ORDER swaps the folder and the filter). Pung's bar and the
	// outlines while choosing follow it.
	g.Set("segment", func(id string, x, y, ww, hh float64) {
		if segs == nil {
			segs = map[string][4]int{}
		}
		segs[id] = [4]int{int(math.Round(x)), int(math.Round(y)), int(math.Round(ww)), int(math.Round(hh))}
	})
	g.Set("knobs", func(call goja.FunctionCall) goja.Value {
		o, _ := call.Argument(0).Export().(map[string]any)
		top := 104
		ac := p.pal.accentOr(sc)
		per := map[string]any{}
		if o != nil {
			switch t := o["top"].(type) {
			case int64:
				top = int(t)
			case float64:
				top = int(t)
			}
			if c, ok := o["accent"].(string); ok && c != "" {
				ac = oc(c, sc)
			}
			if m, ok := o["colors"].(map[string]any); ok {
				per = m
			}
		}
		strs := func(k string) []string {
			var out []string
			if l, ok := o[k].([]any); ok {
				for _, x := range l {
					s, _ := x.(string)
					out = append(out, s)
				}
			}
			return out
		}
		names, values := strs("names"), strs("values")
		tabs, _ := o["tabs"].(bool)
		// segment mode (segments.go): Pung names the lower buttons (the
		// segments) over y 138..160, so the row takes its tighter form
		segRow := false
		if m, _ := p.info["$segmode"].(string); m != "" {
			tabs, segRow = true, true
		}
		knobs, _ := p.info["$knobs"].([]string)
		cLine, cFaint, cDim, cFg := oc("line", sc), oc("faint", sc), oc("dim", sc), oc("fg", sc)
		cTrack := cLine
		if c, ok := o["track"].(string); ok && c != "" {
			cTrack = oc(c, sc)
		}
		if c, ok := o["label"].(string); ok && c != "" {
			cDim = oc(c, sc)
		}
		rules := true
		if r, ok := o["rules"].(bool); ok {
			rules = r
		}
		if g, ok := o["ground"].(string); ok && g != "" {
			rect(img, 0, top, w, h-top, oc(g, sc))
		}
		// the row's lines: the name, the ring's centre, the value's baseline
		yName, yRing, yVal, rr, bottom := top+20, top+40, top+47, 11.0, h-4
		if tabs {
			yName, yRing, yVal, rr, bottom = top+15, top+32, top+38, 10.0, h-22
		}
		if rules {
			rect(img, 0, top, w, 1, cLine)
			for i := 1; i < 8; i++ {
				rect(img, i*colW, top+8, 1, bottom-top-8, cFaint)
			}
		}
		for i := 0; i < 8 && i < len(knobs); i++ {
			k := knobs[i]
			e, ok := vals[k]
			name := ""
			if ok {
				name = e.Name
			}
			if i < len(names) && names[i] != "" {
				name = names[i]
			}
			if (k == "" || !ok) && name == "" {
				continue
			}
			hot := k != "" && k == touched
			cx := i*colW + colW/2
			nameC, valC := cDim, cFg
			if hot {
				nameC, valC = cFg, sc
			}
			label(img, cx, yName, fitLabel(strings.ToUpper(name), colW-8), nameC, 0)
			if !ok {
				continue
			}
			kx, ky, r := float64(cx-34), float64(yRing), rr
			arc(img, kx, ky, r, 0.75*math.Pi, 1.5*math.Pi, 3, cTrack)
			defer func(e ovValue, kx, ky, r float64) { // (over the ring's arc, once it is drawn)
				if stripOf(img) && e.Known {
					ringMarks(img, kx, ky, r, e, palOf(p.pal)) // now and Pung's range on the panel's own ring (modrange.go)
				}
			}(e, kx, ky, r)
			if e.Known {
				c := ac
				if pc, ok := per[k].(string); ok && pc != "" {
					c = oc(pc, sc)
				}
				if hot {
					c = sc
				}
				d := strings.TrimSpace(e.Display)
				if d != "" && (d[0] == '+' || d[0] == '-') && d != "-" && d != "--" { // signed: from the top
					sw := (e.Frac - 0.5) * 1.5 * math.Pi
					if sw >= 0 {
						arc(img, kx, ky, r, 1.5*math.Pi, sw, 3, c)
					} else {
						arc(img, kx, ky, r, 1.5*math.Pi+sw, -sw, 3, c)
					}
				} else if e.Frac > 0 {
					arc(img, kx, ky, r, 0.75*math.Pi, 1.5*math.Pi*e.Frac, 3, c)
				}
			}
			val, unit := "--", ""
			if e.Known {
				val, unit = e.Display, e.Unit
				if val == "" {
					val = e.Value
				}
			}
			if i < len(values) && values[i] != "" {
				val, unit = values[i], ""
			}
			uw := 0
			if unit != "" {
				uw = textWidth(unit, nil) + 3
			}
			s, f := fitValue(val, 74-uw)
			vw := textWidth(s, f)
			x := cx + 12 - (vw+uw)/2
			styled(img, x, yVal, s, valC, f, -1)
			if unit != "" {
				label(img, x+vw+3, yVal, unit, cDim, -1)
			}
		}
		if tabs && !segRow { // the lower buttons, as Pung maps them: a page's name, "<" or ">"
			ts, _ := p.info["$tabs"].([]string)
			cur := -1
			if c, ok := p.info["$tab"].(int); ok {
				cur = c
			}
			y := h - 4
			for i := 0; i < 8 && i < len(ts); i++ {
				t, cx := ts[i], i*colW+colW/2
				switch {
				case t == "<" || t == ">":
					d := 1.0
					if t == "<" {
						d = -1
					}
					x := float64(cx)
					aaLine(img, x-6*d, float64(y-11), x+6*d, float64(y-6), 2, ac)
					aaLine(img, x+6*d, float64(y-6), x-6*d, float64(y-1), 2, ac)
				case t != "":
					if i == cur {
						rect(img, i*colW+6, y-13, colW-12, 15, ac)
						label(img, cx, y-1, fitLabel(strings.ToUpper(t), colW-16), oc("black", sc), 0)
					} else {
						label(img, cx, y-1, fitLabel(strings.ToUpper(t), colW-16), cDim, 0)
					}
				}
			}
		}
		return goja.Undefined()
	})
	// g.text / g.value (x, y, s, colour, align[, maxWidth]): with a width,
	// the text is fitted to it as Pung fits its own (draw.go): a label cut,
	// a value in a smaller face before it is cut, a number never cut
	// a card's own words (strip.go): g.tag(s) stands at its head's right; g.bar a level with round ends; g.ring a
	// point to take hold of; g.note a sounding note. A size the card's text has where none is given.
	g.Set("tag", func(s string, key goja.Value) {
		if tag, tagKey = s, ""; key != nil && !goja.IsUndefined(key) && !goja.IsNull(key) {
			tagKey = key.String()
		}
	})
	g.Set("bar", func(x, y, ww, hh, f float64, c goja.Value) {
		cc := col(c)
		if rc := recOf(img); rc != nil && strip {
			f = math.Max(0, math.Min(1, f))
			tr := csTrack
			if p.pal != nil {
				tr = p.pal.faint
			}
			rc.plate(x, y, ww, hh, hh/2, tr, tr, csNone)
			if f > 0.004 {
				rc.plate(x, y, math.Max(hh, f*ww), hh, hh/2, cc, cc, csNone)
			}
			return
		}
		rect(img, int(x), int(y), int(ww), int(hh), cFaint)
		rect(img, int(x), int(y), int(ww*math.Max(0, math.Min(1, f))), int(hh), cc)
	})
	g.Set("ring", func(x, y float64, hot bool) {
		if rc := recOf(img); rc != nil && strip {
			rc.ring(x, y, hot, palOf(p.pal).ground)
			return
		}
		disc(img, x, y, 3, cFg)
	})
	g.Set("note", func(x, y float64) {
		if rc := recOf(img); rc != nil && strip {
			rc.note(x, y, 1)
			return
		}
		disc(img, x, y, 4, cMod)
	})
	g.Set("text", func(call goja.FunctionCall) goja.Value {
		s := call.Argument(2).String()
		if rc := recOf(img); rc != nil && p.card {
			const size = 8.2
			if mw := call.Argument(5).ToFloat(); mw > 0 {
				s = cutTo(strings.ToUpper(asciiOnly(s)), mw, func(t string) float64 { return capsW(t, size) })
			}
			rc.caps(call.Argument(0).ToFloat(), call.Argument(1).ToFloat(), s, col(call.Argument(3)), size, int(call.Argument(4).ToInteger()))
			return goja.Undefined()
		}
		if mw := int(call.Argument(5).ToInteger()); mw > 0 {
			s = fitLabel(s, mw)
		}
		label(img, int(call.Argument(0).ToFloat()), int(call.Argument(1).ToFloat()), s,
			col(call.Argument(3)), int(call.Argument(4).ToInteger()))
		return goja.Undefined()
	})
	g.Set("value", func(call goja.FunctionCall) goja.Value {
		s, f := call.Argument(2).String(), faceValue
		if rc := recOf(img); rc != nil && p.card {
			size := 11.0
			if mw := call.Argument(5).ToFloat(); mw > 0 {
				s, size = fitValueMono(s, mw, size)
			}
			rc.mono(call.Argument(0).ToFloat(), call.Argument(1).ToFloat(), s, col(call.Argument(3)), size, 500, int(call.Argument(4).ToInteger()))
			return goja.Undefined()
		}
		if mw := int(call.Argument(5).ToInteger()); mw > 0 {
			s, f = fitValue(s, mw)
		}
		styled(img, int(call.Argument(0).ToFloat()), int(call.Argument(1).ToFloat()), s,
			col(call.Argument(3)), f, int(call.Argument(4).ToInteger()))
		return goja.Undefined()
	})
	// g.measure(s[, "value"]): its width in pixels, to lay out by
	g.Set("measure", func(s string, kind goja.Value) int {
		if p.card {
			if kind != nil && kind.String() == "value" {
				return int(math.Ceil(monoW(unPM(asciiOnly(s)), 11, 0)))
			}
			return int(math.Ceil(capsW(s, 8.2)))
		}
		if kind != nil && kind.String() == "value" {
			return textWidth(s, faceValue)
		}
		return textWidth(s, nil)
	})
	v := vm.NewObject()
	for _, k := range p.w.keys {
		e := vals[k]
		o := vm.NewObject()
		o.Set("value", e.Value)
		o.Set("frac", e.Frac)
		o.Set("display", e.Display)
		o.Set("unit", e.Unit)
		o.Set("name", e.Name)
		o.Set("known", e.Known)
		o.Set("type", e.Type) // "float", "int", "enum", ...: a screen need not guess from the text
		o.Set("min", e.Min)
		o.Set("max", e.Max)
		if e.Options != nil {
			o.Set("options", e.Options)
		}
		if e.HasNow {
			o.Set("now", e.Now) // where modulation puts it now, 0..1 (livemod.go)
		}
		if e.HasMod { // from where to where everything that moves it can take it, and where each voice has it, 0..1 (modhand.go)
			o.Set("reach", []float64{e.ModLo, e.ModHi})
			o.Set("voices", e.Voices)
		}
		v.Set(k, o)
	}
	v.Set("$touched", touched)
	for k, x := range p.info {
		v.Set(k, x)
	}
	t := float64(time.Now().UnixNano()%1e12) / 1e9

	// The budget is 8 ms a frame, kept over time: one slow frame (curves
	// computed the first time, a cache filled) is allowed, three in a row
	// switch the picture off. A draw is stopped outright at ovHardBudget.
	//
	// What is measured is the script's own processor time, on its thread,
	// not the wall's clock: Pung draws at the lowest priority beside
	// emulators at realtime priority, and a 3 ms draw that the system set
	// aside for 40 ms was taken for a slow script and switched off (Nodal
	// Red's screens, 2026-11-18). The wall's clock only stops a script that
	// never returns, and by then it has to have used its time too.
	runtime.LockOSThread()
	cpu0 := threadCPU()
	start := time.Now()
	timer := time.AfterFunc(ovStuck, func() { vm.Interrupt("draw took longer than 40 ms") })
	// the time is handed over as an object that says when it is read: a
	// screen that never looks at it does not move by itself
	clock := vm.NewObject()
	clock.Set("valueOf", func() float64 { moving = true; return t })             //nolint:errcheck
	clock.Set("toString", func() string { moving = true; return fmt.Sprint(t) }) //nolint:errcheck
	_, err := p.w.draw(goja.Undefined(), g, v, clock)
	timer.Stop()
	vm.ClearInterrupt()
	used := threadCPU() - cpu0
	runtime.UnlockOSThread()
	if err != nil && strings.Contains(err.Error(), "draw took longer") && used < ovHardBudget {
		// stopped by the wall's clock without having used its time: the
		// system kept it waiting. Not the script's doing: this frame keeps
		// the last picture, and nothing is counted against it
		if k := s.kept[slot]; k != nil {
			putFrameRec(dst, k.img, p, w, h, k.ops, s.ownKind(strip, slot, k.img, p))
		}
		return true
	}
	if !p.offline {
		s.lastDrawUS = used.Microseconds()
	}
	budget := drawBudget(p.full)
	_ = start
	if took := used; p.offline && err == nil {
		// a web render runs beside the Push's, on a busy device: it is
		// stopped at ovHardBudget like any draw, but never switches the
		// Push's picture off for being slow
	} else if err == nil && took > budget {
		if s.overruns == nil {
			s.overruns = map[string]int{}
		}
		s.overruns[slot]++ // (each picture's own: the first frames of an instrument's strips are no slow screen's three)
		if n := s.overruns[slot]; n >= ovOverruns {
			delete(s.overruns, slot)
			err = fmt.Errorf("draw took %v, %d frames in a row over %v", took.Round(time.Millisecond), n, budget)
		}
	} else if err == nil {
		delete(s.overruns, slot)
	}
	if err != nil {
		s.failed = firstLine(err.Error())
		if strings.Contains(s.failed, "draw took") { // too slow, by either limit
			s.slowAt, s.slowN = time.Now(), s.slowN+1
			log.Printf("override %s: %s; the native page is back, the screen is tried again in %v", s.source, s.failed, s.slowWait())
		} else {
			log.Printf("override %s: %s; the native page is back for this session", s.source, s.failed)
		}
		return false
	}
	if s.slowN > 0 && time.Since(s.slowAt) > 2*time.Minute {
		s.slowN = 0 // it has drawn in time for two minutes: the next slow frame starts from 3 s again
	}
	if s.kept == nil {
		s.kept = map[string]*keptFrame{}
	}
	if moving && !p.offline {
		ovMovedAt.Store(time.Now().UnixNano()) // the Push's next frame is another picture (surface.frames)
	}
	var ops *opGroup
	if ir := recOf(img); ir != nil {
		ops = ir.seal()
	}
	s.picTick++
	s.kept[slot] = &keptFrame{sig: sig, img: img, moving: moving, sound: sound, segs: segs, tag: tag, tagKey: tagKey, ops: ops, used: s.picTick}
	dropOld(s.kept, ovKeepFrames)
	if p.said != nil {
		*p.said = picSaid{segs, tag, tagKey}
	}
	putFrameRec(dst, img, p, w, h, ops, s.ownKind(strip, slot, img, p))
	return true
}

// drawBudget: what a frame of a screen file may take here, over time (full: a front panel, which draws it all).
func drawBudget(full bool) time.Duration {
	if here.SlowDraw > 0 {
		return here.SlowDraw
	}
	if full {
		return ovTakeoverBudget
	}
	return ovBudget
}

// rowSays: what a compartment's screen file says of the row's controls (push.compartment's row): what it says of a
// control goes over the control's own name and value. It runs when a value changed, not every frame.
func (s *overrideSet) rowSays(c *ovCompartment, keys []string, vals map[string]ovValue) {
	if s == nil || c == nil || c.row == nil || s.failed != "" || s.off {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	hh := fnv.New64a()
	fmt.Fprint(hh, c.id, keys)
	for _, k := range c.screenKeys() {
		fmt.Fprint(hh, vals[k].Value, ";")
	}
	for _, k := range keys {
		fmt.Fprint(hh, vals[k].Value, vals[k].Known, ";")
	}
	sig := hh.Sum64()
	if s.rowSig != sig || s.rowSaid == nil {
		s.rowSig, s.rowSaid = sig, map[string][3]string{}
		v := s.vm.NewObject()
		for k, e := range vals {
			o := s.vm.NewObject()
			o.Set("value", e.Value) //nolint:errcheck
			o.Set("frac", e.Frac)   //nolint:errcheck
			o.Set("name", e.Name)   //nolint:errcheck
			o.Set("known", e.Known) //nolint:errcheck
			o.Set("min", e.Min)     //nolint:errcheck
			o.Set("max", e.Max)     //nolint:errcheck
			v.Set(k, o)             //nolint:errcheck
		}
		timer := time.AfterFunc(ovStuck, func() { s.vm.Interrupt("row took too long") })
		out, err := c.row(goja.Undefined(), v, s.vm.ToValue(keys))
		timer.Stop()
		s.vm.ClearInterrupt()
		if err != nil {
			log.Printf("override %s: row: %s", s.source, firstLine(err.Error()))
			return // (the module's own names and values stand)
		}
		list, _ := out.Export().([]any)
		for i, x := range list {
			o, _ := x.(map[string]any)
			if o == nil || i >= len(keys) {
				continue
			}
			str := func(k string) string {
				if o[k] == nil {
					return ""
				}
				return fmt.Sprint(o[k])
			}
			s.rowSaid[keys[i]] = [3]string{str("name"), str("value"), str("unit")}
		}
	}
	for k, q := range s.rowSaid {
		e, ok := vals[k]
		if !ok {
			continue
		}
		e.Said = q[0]
		if q[1] != "" && e.Known {
			e.Display, e.Unit = q[1], q[2]
		}
		vals[k] = e
	}
}

// theme: the module's theme for Pung's default pages, nil where it has none
// (or its screens are off).
func (s *overrideSet) theme(sc color.NRGBA) *palette {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.themeSpec == nil || s.failed != "" || s.off {
		return nil
	}
	if p := s.themes[sc]; p != nil {
		return p
	}
	if s.themes == nil || len(s.themes) > 16 {
		s.themes = map[color.NRGBA]*palette{}
	}
	p := themeFrom(s.themeSpec, sc)
	s.themes[sc] = p
	return p
}

// ovKeepFrames, ovKeepLayers: how many bytes of pictures a set of screens keeps. An instrument can have a strip open for
// each of its compartments, with a dozen cards in one (strips.go), and what is on the screen has to be kept, or each
// frame throws away what the next one needs.
const (
	ovKeepFrames = 16 << 20
	ovKeepLayers = 16 << 20
)

type keptPic interface {
	pic() (img *image.NRGBA, used uint64)
}

// dropOld: of the pictures kept, the ones longest unused go until the rest fit
func dropOld[K keptPic](m map[string]K, most int) {
	sum := 0
	for _, k := range m {
		img, _ := k.pic()
		sum += len(img.Pix)
	}
	for sum > most && len(m) > 1 {
		var last string
		at := uint64(math.MaxUint64)
		for key, k := range m {
			if _, used := k.pic(); used < at {
				last, at = key, used
			}
		}
		img, _ := m[last].pic()
		sum -= len(img.Pix)
		delete(m, last)
	}
}

// keptLayer: what g.layer drew once, and its steps, where it was drawn while recorded (oprec.go)
type keptLayer struct {
	img  *image.NRGBA
	ops  *opGroup
	used uint64
}

func (k *keptLayer) pic() (*image.NRGBA, uint64) { return k.img, k.used }

func (k *keptFrame) pic() (*image.NRGBA, uint64) { return k.img, k.used }

// keptFrame: a screen's last picture, what it was drawn from, and whether it
// moves by itself.
type keptFrame struct {
	sig    uint64
	img    *image.NRGBA
	moving bool
	sound  bool              // it shows the sound itself (a spectrum): drawn while silent it is no longer right once something sounds
	segs   map[string][4]int // g.segment's places in that picture
	tag    string            // what a card says of itself (g.tag)
	tagKey string            // and the control whose list a press on it opens
	ops    *opGroup          // its steps, where it was drawn while recorded (oprec.go)
	used   uint64
}

// ovMovedAt: when a screen on the Push last drew a picture that moves by
// itself (it read the time). The frame loop draws the next tick then, whatever
// the sound does: Stacks' playhead ran at 13 frames a second, because only a
// sounding device counted as moving and a MIDI device makes no sound.
var ovMovedAt atomic.Int64

// frameSig: everything a screen's picture depends on.
func frameSig(w, h int, sc color.NRGBA, p placement, vals map[string]ovValue, touched string) uint64 {
	hh := fnv.New64a()
	fmt.Fprintf(hh, "%v %v %v %v %v %v %p|", w, h, sc, p.full, p.offline, touched, p.pal) // the theme draws another picture
	for _, k := range p.w.keys {
		e := vals[k]
		fmt.Fprint(hh, k, "=", e.Value, "\x00", e.Display, "\x00", e.Frac, e.Known, e.Name, ";")
		if e.HasNow { // where the module's modulation has it now (live_mod): a new picture as it moves
			fmt.Fprint(hh, "~", e.Now, ";")
		}
		if e.HasRange { // how far Pung's own modulation takes it (modrange.go): a route made or changed
			fmt.Fprint(hh, "^", e.RangeLo, ",", e.RangeHi, ";")
		}
		if e.HasMod {
			fmt.Fprint(hh, "&", e.ModLo, ",", e.ModHi, e.Voices, ";")
		}
	}
	fmt.Fprint(hh, p.info, p.liveOut.Keys) // fmt prints a map in key order
	// a sounding envelope moves: every tick of the live session is a new picture
	for _, e := range p.liveOut.Envs {
		if e != nil && (len(e.Voices) > 0 || e.Retrig > 0) {
			fmt.Fprint(hh, "live", p.liveOut.Seq)
			break
		}
	}
	return hh.Sum64()
}

// origin: where a placement's picture lies in the frame
func (p placement) origin() (int, int) {
	switch {
	case p.full:
		return 0, 0
	case p.card:
		return p.rect.Min.X, p.rect.Min.Y
	case p.at != nil:
		return p.at.X, p.at.Y
	}
	return p.col*colW + 4, ovTop
}

// putFrame copies a screen's picture into the frame, at its place.
// putFrameRec: putFrame, and where dst is recorded, the picture's own steps
// laid in as a group (ops nil: nothing is known of how it was drawn).
func putFrameRec(dst, img *image.NRGBA, p placement, w, h int, ops *opGroup, own int) {
	putFrame(dst, img, p, w, h)
	if rc := recOf(dst); rc != nil && ops != nil {
		x, y := p.origin()
		rc.own(own)
		rc.group(x, y, w, h, p.full && dst.Bounds() == img.Bounds(), ops)
		rc.unown()
	}
}

func putFrame(dst, img *image.NRGBA, p placement, w, h int) {
	x, y := p.origin()
	if p.full && dst.Bounds() == img.Bounds() && len(dst.Pix) == len(img.Pix) {
		copy(dst.Pix, img.Pix) // a takeover is the whole screen: no blending, pixel by pixel
		return
	}
	draw.Draw(dst, image.Rect(x, y, x+w, y+h), img, image.Point{}, draw.Over)
}

func ovColor(s string, slot color.NRGBA) color.NRGBA {
	switch s {
	case "slot", "":
		return slot
	case "fg":
		return cFg
	case "dim":
		return cDim
	case "faint":
		return cFaint
	case "line":
		return cLine
	case "mod":
		return cMod
	case "warn":
		return cWarn
	case "black":
		return cBlack
	}
	if strings.HasPrefix(s, "#") && len(s) == 7 {
		if n, err := strconv.ParseUint(s[1:], 16, 32); err == nil {
			return color.NRGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 255}
		}
	}
	if strings.HasPrefix(s, "#") && len(s) == 9 { // with an alpha: over what is there
		if n, err := strconv.ParseUint(s[1:], 16, 32); err == nil {
			return color.NRGBA{uint8(n >> 24), uint8(n >> 16), uint8(n >> 8), uint8(n)}
		}
	}
	if i, ok := push3.ColorByName(s); ok {
		return push3.ColorForIndex(i).RGB
	}
	return cFg
}

// aaLine: an anti-aliased line of a given width.
func aaLine(img *image.NRGBA, x1, y1, x2, y2, width float64, c color.NRGBA) {
	if rc := recOf(img); rc != nil {
		rc.line(x1, y1, x2, y2, width, c)
	}
	minX, maxX := math.Min(x1, x2)-width-1, math.Max(x1, x2)+width+1
	minY, maxY := math.Min(y1, y2)-width-1, math.Max(y1, y2)+width+1
	dx, dy := x2-x1, y2-y1
	l2 := dx*dx + dy*dy
	for y := int(minY); y <= int(maxY); y++ {
		for x := int(minX); x <= int(maxX); x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			t := 0.0
			if l2 > 0 {
				t = math.Max(0, math.Min(1, ((px-x1)*dx+(py-y1)*dy)/l2))
			}
			d := math.Hypot(px-(x1+t*dx), py-(y1+t*dy))
			blend(img, x, y, c, width/2+0.5-d)
		}
	}
}

// compartment: the declared compartment with this id, or nil.
func (s *overrideSet) compartment(id string) *ovCompartment {
	if s == nil || id == "" {
		return nil
	}
	for _, c := range s.compartments {
		if c.id == id {
			return c
		}
	}
	return nil
}

// ovPoints reads a module's points: [[x,y], ...] or a flat [x0,y0,x1,y1,...].
// numOf: a number a screen gave, 0 for anything else
func numOf(v any) float64 {
	switch f := v.(type) {
	case float64:
		return f
	case int64:
		return float64(f)
	}
	return 0
}

// keptCurve: a curve a script handed over once (g.curve)
type keptCurve struct{ pts [][2]float64 }

// at: the point u (0..1) along it, by its points
func (k *keptCurve) at(u float64) (x, y float64) {
	n := len(k.pts)
	if n == 0 {
		return 0, 0
	}
	f := math.Max(0, math.Min(1, u)) * float64(n-1)
	i := min(int(f), max(0, n-2))
	a, b := k.pts[i], k.pts[min(i+1, n-1)]
	f -= float64(i)
	return a[0] + (b[0]-a[0])*f, a[1] + (b[1]-a[1])*f
}

func ovPoints(vm *goja.Runtime, v goja.Value) [][2]float64 {
	// one pass over what the script handed over: a line of a hundred points a dozen times a frame is most of what a
	// picture costs (until 2026-12-26 a list was exported twice, and once more by reflection)
	switch t := v.Export().(type) {
	case *keptCurve:
		return t.pts
	case []any:
		if len(t) == 0 {
			return nil
		}
		if _, pairs := t[0].([]any); pairs {
			out := make([][2]float64, 0, len(t))
			for _, q := range t {
				if p, ok := q.([]any); ok && len(p) >= 2 {
					out = append(out, [2]float64{ovNumber(p[0]), ovNumber(p[1])})
				}
			}
			return out
		}
		out := make([][2]float64, 0, len(t)/2)
		for i := 0; i+1 < len(t); i += 2 {
			out = append(out, [2]float64{ovNumber(t[i]), ovNumber(t[i+1])})
		}
		return out
	}
	var pairs [][]float64 // (a typed array, or anything else that reads as a list of pairs)
	if vm.ExportTo(v, &pairs) != nil {
		return nil
	}
	out := make([][2]float64, 0, len(pairs))
	for _, p := range pairs {
		if len(p) >= 2 {
			out = append(out, [2]float64{p[0], p[1]})
		}
	}
	return out
}

// ovNumber: a script's number as it comes out of an export (whole ones as int64); what is none is no place on a screen
func ovNumber(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int64:
		return float64(n)
	}
	return math.NaN()
}

// envSpecKeys: the envelope a g.envelope spec names: {keys: [...]} found
// by Pung's rules, or its stages named one by one (a number for a stage is
// a value of its own, under a key "#role").
func envSpecKeys(o map[string]any, vals map[string]ovValue) (map[string]string, map[string]ovValue, bool) {
	labels, _ := o["labels"].(bool)
	if list, ok := o["keys"].([]any); ok {
		var ks []string
		for _, k := range list {
			if s, ok := k.(string); ok {
				ks = append(ks, s)
			}
		}
		if gs := envelopeGroups(ks); len(gs) > 0 {
			return gs[0].keys, vals, labels
		}
		return nil, vals, labels
	}
	keys := map[string]string{}
	vv := vals
	copied := false
	for role, x := range o {
		if role == "labels" || role == "touched" || role == "keys" {
			continue
		}
		if _, ok := envWordRole[role]; !ok && role != "slope" && !envNumberedRole(role) {
			continue
		}
		switch v := x.(type) {
		case string:
			keys[role] = v
		case int64, float64:
			if !copied {
				vv = make(map[string]ovValue, len(vals)+4)
				for k, x := range vals {
					vv[k] = x
				}
				copied = true
			}
			f := 0.0
			if n, ok := v.(int64); ok {
				f = float64(n)
			} else {
				f = v.(float64)
			}
			keys[role] = "#" + role
			vv["#"+role] = ovValue{Frac: f, Known: true}
		}
	}
	if _, a := keys["attack"]; !a && len(keys) > 0 {
		if n, _ := envStageCount(keys); n == 0 {
			return nil, vals, labels
		}
	}
	return keys, vv, labels
}

// envSecs: each segment's seconds as the module's engine makes them
// (push.envelopeTimes), for an envelope of these keys; nil: the module
// says nothing.
// read, when given, answers for a knob that is not among vals (env.value:
// Dexed's attack depends on its operator's output level).
func (s *overrideSet) envSecs(keys map[string]string, vals map[string]ovValue, read func(string) (ovValue, bool)) []float64 {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.envSecsLocked(keys, vals, read)
}

func (s *overrideSet) envSecsLocked(keys map[string]string, vals map[string]ovValue, read func(string) (ovValue, bool)) []float64 {
	if s == nil || s.envTimes == nil || s.failed != "" || s.off {
		return nil
	}
	e := envShapeOf(keys, vals, "")
	if !e.Known {
		return nil
	}
	vm := s.vm
	raw := func(k string) goja.Value {
		v, ok := vals[k]
		if (!ok || !v.Known) && read != nil && k != "" {
			v, ok = read(k)
		}
		if ok && v.Known {
			if f, err := strconv.ParseFloat(strings.TrimSpace(v.Value), 64); err == nil {
				return vm.ToValue(f)
			}
		}
		return goja.Null()
	}
	stages := vm.NewArray()
	for i, sg := range e.Segs {
		o := vm.NewObject()
		o.Set("role", sg.Role)
		o.Set("label", sg.Label)
		o.Set("plateau", sg.Plateau)
		o.Set("key", sg.TimeKey)
		o.Set("raw", raw(sg.TimeKey))
		lk := ""
		if len(sg.Keys) > 1 {
			lk = sg.Keys[1]
		}
		o.Set("level_key", lk)
		o.Set("level", raw(lk))
		stages.Set(strconv.Itoa(i), o)
	}
	env := vm.NewObject()
	env.Set("stages", stages)
	env.Set("rates", e.Rates)
	env.Set("value", func(k string) goja.Value { return raw(k) }) // any knob's raw value (null: unread)
	timer := time.AfterFunc(ovHardBudget, func() { vm.Interrupt("envelopeTimes took longer than 40 ms") })
	res, err := s.envTimes(goja.Undefined(), env)
	timer.Stop()
	vm.ClearInterrupt()
	if err != nil {
		log.Printf("override %s: envelopeTimes: %s (Pung's own times)", s.source, firstLine(err.Error()))
		s.envTimes = nil
		return nil
	}
	var out []float64
	if arr, ok := res.Export().([]any); ok {
		out = make([]float64, len(e.Segs))
		for i := range out {
			out[i] = -1
			if i < len(arr) {
				switch n := arr[i].(type) {
				case int64:
					out[i] = float64(n)
				case float64:
					out[i] = n
				}
			}
		}
	}
	return out
}

// displaySets: each module's loaded screen file, for overlayDisplay
var (
	displaySetsMu sync.Mutex
	displaySets   = map[string]*overrideSet{}
)

// overlayDisplay: how a module's screen file writes one of its values
// (push.display), remembered per key and raw value. false: Pung's own. The
// script runs only when its set is free (TryLock): never waits on a frame
// being drawn, and never deadlocks a draw that asks.
func overlayDisplay(module, key, raw string) (string, string, bool) {
	return overlayDisplayOf(module, key, raw, nil)
}

// overlayDisplayOf: overlayDisplay, with the control as the device has it
// now (m; nil: not known). The function is handed it as its third argument
// ({name, type, min, max, unit, options}), and what it answered is
// remembered for that control: a module whose controls follow its sound
// (Esspee's six are other controls with each effect: follow.go) reads one
// raw value one way under one effect and another under the next.
func overlayDisplayOf(module, key, raw string, m *paramMeta) (string, string, bool) {
	displaySetsMu.Lock()
	s := displaySets[module]
	displaySetsMu.Unlock()
	if s == nil || s.display == nil {
		return "", "", false
	}
	mk := key + "|" + raw
	if m != nil {
		mk += "|" + m.shape()
	}
	s.dispMu.Lock()
	if r, ok := s.dispMemo[mk]; ok {
		s.dispMu.Unlock()
		return r[0], r[1], r[0] != "\x00"
	}
	s.dispMu.Unlock()
	if !s.mu.TryLock() {
		return "", "", false
	}
	val, unit, ok := "", "", false
	if s.failed == "" && !s.off {
		func() {
			defer func() { recover() }() //nolint:errcheck // a script error: Pung's own text
			ctl := goja.Undefined()
			if m != nil {
				ctl = s.vm.ToValue(m.jsControl())
			}
			out, err := s.display(goja.Undefined(), s.vm.ToValue(key), s.vm.ToValue(raw), ctl)
			if err != nil || out == nil || goja.IsUndefined(out) || goja.IsNull(out) {
				return
			}
			if o, isObj := out.Export().(map[string]any); isObj {
				val, _ = o["value"].(string)
				unit, _ = o["unit"].(string)
				ok = val != ""
				return
			}
			val, ok = out.String(), out.String() != ""
		}()
	}
	s.mu.Unlock()
	s.dispMu.Lock()
	if s.dispMemo == nil || len(s.dispMemo) > 4096 {
		s.dispMemo = map[string][2]string{}
	}
	if ok {
		s.dispMemo[mk] = [2]string{val, unit}
	} else {
		s.dispMemo[mk] = [2]string{"\x00", ""}
	}
	s.dispMu.Unlock()
	return val, unit, ok
}

// overlayShort: an encoder's name as the module's screen file has it
// (push.short), remembered per key and the module's name for it (a control
// that follows its sound is named anew with it: follow.go); false: the
// module's own. Like overlayDisplay, it never waits on a frame being drawn.
func overlayShort(module, key, name string) (string, bool) {
	displaySetsMu.Lock()
	s := displaySets[module]
	displaySetsMu.Unlock()
	if s == nil || s.short == nil {
		return "", false
	}
	mk := key + "|" + name
	s.dispMu.Lock()
	if r, ok := s.shortMemo[mk]; ok {
		s.dispMu.Unlock()
		return r, r != "\x00"
	}
	s.dispMu.Unlock()
	if !s.mu.TryLock() {
		return "", false
	}
	out := ""
	if s.failed == "" && !s.off {
		func() {
			defer func() { recover() }() //nolint:errcheck // a script error: the module's name
			r, err := s.short(goja.Undefined(), s.vm.ToValue(key), s.vm.ToValue(name))
			if err == nil && r != nil && !goja.IsUndefined(r) && !goja.IsNull(r) {
				out = r.String()
			}
		}()
	}
	s.mu.Unlock()
	s.dispMu.Lock()
	if s.shortMemo == nil || len(s.shortMemo) > 4096 {
		s.shortMemo = map[string]string{}
	}
	if out != "" {
		s.shortMemo[mk] = out
	} else {
		s.shortMemo[mk] = "\x00"
	}
	s.dispMu.Unlock()
	return out, out != ""
}

// jsStr: a script value as text, "" where it is missing
func jsStr(v goja.Value) string {
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return ""
	}
	return v.String()
}
