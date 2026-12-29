package main

// winview.go: a device's window as a Push of its own (docs/PUNG-MACOS.md,
// "The device's window").
//
// The window in a host shows what the Push's display shows for that device,
// and takes a pointer and a keyboard where the Push has encoders, buttons and
// a wheel. It is not a second interface written beside the first: it is
// Pung's own view (surface.go), one more of it, for one device. That view
// draws the device as it draws for a Push, every frame is recorded as the
// steps that drew it (oprec.go) and sent to the window, which draws them
// again as vectors at its own size (web/panel.js, replayer). What a pointer
// does arrives here as what it was (a press at a place, a drag, a key), and
// is turned here into what the Push's controls would have done: nothing about
// the instrument is decided in the window.
//
//   GET  /api/devices/{n}/window/stream[?host=1]   an event stream:
//          frame  {defs, drop, ops}   a frame (oprec.go, opFrame)
//          host   {op, i, v}          with host=1: a value for the host to set as its own gesture
//                                     (begin, set, end: the plugin's channel, app.js hostSay)
//          hit    {top, bot, enc, segs, press, grab, turn, type}  what is under the pointer where, whenever it changes: which
//                                     upper and lower buttons do something, which columns hold a
//                                     control, a panel's sections. For the pointer's shape only:
//                                     what a press does is decided here, not there.
//   POST /api/devices/{n}/window/input             what the pointer and the keys did:
//          {"e": "down"|"move"|"up"|"wheel"|"key"|"leave", "x", "y" (on the 960 x 160 grid),
//           "dx", "dy" (the pointer's or the wheel's way, in the window's own points), "b" (button),
//           "clicks", "k" (the key), "on" (it went down), "shift", "meta", "ctrl"}
//
// Where things are on the screen is the Push's own layout: eight columns,
// the upper buttons' row, the lower buttons' row, and between them the
// controls the encoders play. On a front panel the panel's sections
// (segments) are where the panel says they are, and its controls' row is
// under them.
//
// The grammar is the Push's (UX-GUIDELINES.md, "One grammar of gestures"):
//
//   drag a control up or down, or the wheel over it   its encoder turned
//   Shift held                                        the Push's Shift (fine; in ASSIGN both ways)
//   Command (or Control) held                         the Push's Select (in ASSIGN: the control itself)
//   a double click, or Delete held and a click        Delete and the encoder's touch (the default; a route removed)
//   a click on a name over or under the screen        that button
//   a click on a panel's section                      that segment
//   the other mouse button, or the right arrow key    the jog wheel nudged right: one level deeper
//                                                     (a segment, then ASSIGN for its controls)
//   Escape, or the left arrow key                     nudged left: one level back
//   the wheel elsewhere, the up and down keys         the jog wheel turned

import (
	"encoding/json"
	"image"
	"io"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/pmclient"
	"github.com/federico-pepe/ableton-push-hack/core/push3"
)

// winMsg: one event of a window's stream
type winMsg struct {
	event string
	data  []byte
}

type winSub struct {
	ch   chan winMsg
	have *opHave
	host bool // the window stands in a host that takes gestures
}

// winView: one device's view for its windows (a host may open the same
// device's window twice: they show the same view)
type winView struct {
	h   *Host
	d   *device
	key winKey
	u   *surface
	// strips: what the pages at this view were last told of the instrument's strips (strips.go)
	strips []byte
	done   chan struct{}

	mu   sync.Mutex
	subs map[*winSub]bool
	last *opGroup // the frame last drawn: what a window that joins is shown at once
	hit  []byte   // what is where, as last said
	// grips: where the frame last drawn holds values a pointer takes hold of (picgrab.go)
	grips []picGrip
	idle  time.Time
	// page: what a window's page last said of itself (frames and drawings a second, how long from an
	// input to the frame that shows it): how a window fares in a host is read from this, where nobody
	// can look (GET .../window/state)
	page json.RawMessage

	// the pointer, as this view follows it (under in)
	in       sync.Mutex
	dragEnc  int      // the encoder a held pointer turns (-1: none)
	dragAcc  float64  // its way not yet a whole detent
	dragPick bool     // what it turns is a choice (a list, a switch): one option a stretch of the way
	grab     *winGrab // a picture's point a held pointer drags (picgrab.go), or nil
	// a press on a control: where it went down, whether it went anywhere since, and whether it was a single click
	// (a tap on a switch, a stepper or a list: rowelems.go)
	tapX, tapY       float64
	tapMoved, tapOne bool
	axis             int // the way a drag of a control goes mostly: 0 not settled, 1 across, 2 up (strip.go, way)
	wheelAcc         float64
	jogAcc           float64
	// host: the parameters a gesture of the host's is open for (key -> its number there)
	hostOpen map[string]int
	hostIdle *time.Timer

	// face: a Max for Live device beside this one in Live, showing its frames on a Push (face.go)
	face winFace
}

// the pointer's way for one detent of an encoder: a control's whole range
// (a hundred detents) is a hand's width of drag; the wheel's and the jog's
const (
	winDragPx  = 2.5
	winWheelPx = 12.0
	winJogPx   = 50.0
	// a choice (a list, a switch, a count of a few) goes by the way too: one
	// option every so many points, however fast the hand is. (An encoder
	// gives one option a step and no more than eleven a second, so that a
	// spin skips no word; a pointer's way is its measure, not its speed.)
	winPickPx      = 14.0
	stripDragPx    = 1.8 // a strip's knob: its whole range is 180 points, up or across
	winPickWheelPx = 40.0
	// panelKnobsY: on a front panel the sections end here at the latest and
	// the controls' row begins (every shipped panel: its segments' rects)
	panelKnobsY = 104
)

// winKey: a device's view: its window (strip ""), or the strip of one of its compartments (strips.go)
type winKey struct {
	d     *device
	strip string
}

func (h *Host) winViewFor(d *device) *winView { return h.winViewOf(d, "") }

// faceKey: the name of the view a face has, where the windows are drawn in the strip look
const faceKey = "\x00face"

// faceViewFor: the view a Max for Live device's face shows (face.go). A face is a Push's screen, 960 by 160 pixels, and a
// strip is steps for a window, no pixels: where the windows have the strip look the face has a view of its own, which
// draws what a Push draws (pushlook.go). Elsewhere it is the window's view, as it was.
func (h *Host) faceViewFor(d *device) *winView {
	if windowLook() == lookPush {
		return h.winViewFor(d)
	}
	return h.winViewOf(d, faceKey)
}

// wakeWindows: a value of the device changed: its windows show it now, not a quarter second on
func (d *device) wakeWindows() {
	if l := d.win.Load(); l != nil {
		for _, w := range *l {
			w.u.wake()
		}
	}
}

// winList: d's views as they are now, for wakeWindows. Caller holds h.winMu.
func (h *Host) winList(d *device) {
	var l []*winView
	for k, w := range h.wins {
		if k.d == d {
			l = append(l, w)
		}
	}
	if l == nil {
		d.win.Store(nil)
		return
	}
	d.win.Store(&l)
}

func (h *Host) winViewOf(d *device, strip string) *winView {
	h.winMu.Lock()
	defer h.winMu.Unlock()
	if h.wins == nil {
		h.wins = map[winKey]*winView{}
	}
	key := winKey{d, strip}
	if w := h.wins[key]; w != nil {
		return w
	}
	w := &winView{h: h, d: d, key: key, done: make(chan struct{}), subs: map[*winSub]bool{}, dragEnc: -1, hostOpen: map[string]int{}, idle: time.Now()}
	u := h.winSurface(d, strip)
	u.sink, u.onWrite = w.publish, w.hostWrite
	u.pushShows = w.face.active
	w.u = u
	h.wins[key] = w
	h.winList(d)
	go u.frames(w.done)
	go w.watch()
	return w
}

// winSurface: a view of one device as its windows have one, drawing nothing until it is asked to
func (h *Host) winSurface(d *device, strip string) *surface {
	initFaces()
	base := h.ui
	u := &surface{h: h, pm: pmclient.New(pmBase), view: "chain", touched: -1, peekEnc: -1, focus: -1, focusWake: make(chan struct{}, 1),
		meta: map[string]*compMeta{}, vals: map[string]string{}, leds: map[uint16]uint8{}}
	if base != nil {
		u.ov = newOverrides(base.ov.dirs...)
	} else {
		u.ov = newOverrides()
	}
	u.look = windowLook()
	if strip == faceKey {
		u.look, strip, u.face = lookPush, "", true // (and the new look on it, as on a Push itself: pushlook.go, hwSync)
	}
	u.win, u.rec, u.only = d, true, strip
	if strip != "" {
		u.look = lookStrip // (a strip is one wherever it is asked for)
	}
	u.kick = make(chan struct{}, 1)
	// the one device, as the view knows a selection in Live: itself, on a track of its own
	u.live = newLive(h)
	u.live.connected.Store(true)
	s := u.live.state()
	s.mu.Lock()
	s.dev = liveDevice{Track: json.RawMessage("0"), Device: 0, Name: d.c.Name}
	s.path = []int{0}
	s.devs = []liveDevSummary{{I: 0, Name: d.c.Name, Active: true}}
	s.trackDevs, s.selTop = s.devs, 0
	s.tracks = []liveTrack{{Ref: json.RawMessage("0"), Name: d.c.Name}}
	s.resolved, s.paramsKey = s.selID(), s.selID()
	s.mu.Unlock()
	u.mu.Lock()
	u.refreshLive()
	u.open = true
	u.stripHome()
	u.mu.Unlock()
	return u
}

// watch: the view ends when its device is gone, or nobody has watched for a while
func (w *winView) watch() {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for range t.C {
		w.mu.Lock()
		n, idle := len(w.subs), w.idle
		w.mu.Unlock()
		if n > 0 { // (chosen elsewhere: another deployment of the player's, another window)
			w.h.stripsLook(w)
		}
		gone := w.h.prov == nil || w.h.prov.device(w.d.s.Index) != w.d
		faced := w.face.active()
		if !faced && n == 0 && w.u.focused.Load() && !idle.IsZero() && time.Since(idle) > faceHold {
			w.u.focused.Store(false) // (the face went and no window looks: nothing is drawn)
		}
		if gone || (n == 0 && !faced && time.Since(idle) > 20*time.Second) {
			w.h.winMu.Lock()
			if w.h.wins[w.key] == w {
				delete(w.h.wins, w.key)
			}
			w.h.winList(w.d)
			w.h.winMu.Unlock()
			w.mu.Lock()
			for s := range w.subs {
				close(s.ch)
			}
			w.subs = map[*winSub]bool{}
			w.mu.Unlock()
			close(w.done)
			return
		}
	}
}

func (w *winView) join(host bool) *winSub {
	s := &winSub{ch: make(chan winMsg, 8), have: newOpHave(), host: host}
	w.mu.Lock()
	w.subs[s] = true
	last := w.last
	w.mu.Unlock()
	if last != nil {
		s.ch <- winMsg{"frame", opFrame(last, s.have)}
	}
	w.mu.Lock()
	if w.hit != nil {
		s.ch <- winMsg{"hit", w.hit}
	}
	if w.strips != nil {
		s.ch <- winMsg{"strips", w.strips}
	}
	w.mu.Unlock()
	w.u.focused.Store(true)
	w.u.dirty.Store(true)
	select {
	case w.u.focusWake <- struct{}{}:
	default:
	}
	return s
}

func (w *winView) leave(s *winSub) {
	w.mu.Lock()
	delete(w.subs, s)
	last := len(w.subs) == 0
	if last {
		w.idle = time.Now()
		w.u.focused.Store(false) // nobody looks: nothing is drawn
	}
	w.mu.Unlock()
	if last && w.u.only != "" { // (a list left open in a strip that went is not there when the strip comes back)
		w.u.mu.Lock()
		open := w.u.pick != nil
		w.u.closePick()
		w.u.mu.Unlock()
		if open {
			w.mu.Lock()
			if len(w.subs) == 0 {
				w.last, w.hit = nil, nil
			}
			w.mu.Unlock()
		}
	}
}

// publish: a frame to every window. One that is behind is not sent this
// frame (and nothing is counted as handed to it): the next one is current.
func (w *winView) publish(img *image.NRGBA, ops *opGroup) error {
	faceErr := w.faceFrame(img) // (a face in the host shows it on a Push: face.go)
	if ops == nil {
		return faceErr
	}
	grips := w.u.usableGrips(ops.grips)
	hit := w.hitMap(grips)
	w.mu.Lock()
	defer w.mu.Unlock()
	w.last, w.grips = ops, grips
	said := string(hit) != string(w.hit)
	w.hit = hit
	for s := range w.subs {
		if len(s.ch) >= cap(s.ch)-3 {
			continue
		}
		s.ch <- winMsg{"frame", opFrame(ops, s.have)}
		if said {
			s.ch <- winMsg{"hit", hit}
		}
	}
	return faceErr // (the frame loop draws again at its next tick)
}

// hitMap: what the frame just drawn has where: the buttons that are lit (a
// dark one does nothing), the columns with a control, a panel's sections
func (w *winView) hitMap(grips []picGrip) []byte {
	u := w.u
	u.mu.Lock()
	defer u.mu.Unlock()
	var top, bot, enc [8]bool
	press := [][4]int{} // places a press does something, beside the buttons, the sections and the controls
	if u.pick != nil {  // a list of a control's options over the panel (rowelems.go): pressed where they are
		b, _ := json.Marshal(map[string]any{"top": top, "bot": bot, "enc": enc, "segs": [][4]int{}, "press": u.pickPress(), "grab": [][]int{}, "knobs_y": scrH, "top_h": 0, "bot_y": scrH})
		return b
	}
	if u.view == "sounds" && u.sb != nil { // the sounds' list has no buttons' rows: it is pressed where things are
		press = u.swPress()
		said := map[string]any{"sounds": true, "top": top, "bot": bot, "enc": enc, "segs": [][4]int{}, "press": press, "knobs_y": scrH, "top_h": 0, "bot_y": scrH}
		if sb := u.sb; sb.strip && sb.tv == nil && sb.cv == nil && sb.menu == nil { // the search field: where a touch screen's keyboard opens
			f, x := sb.ssField()
			f.Max.X -= x.Dx()
			said["type"] = [4]int{f.Min.X, f.Min.Y, f.Dx(), f.Dy()}
		}
		said["typing"] = u.sb.se != nil && u.sb.tv == nil && u.sb.cv == nil && u.sb.menu == nil
		b, _ := json.Marshal(said)
		return b
	}
	if u.tagShown() {
		for _, r := range u.tagR {
			press = append(press, [4]int{r.Min.X, r.Min.Y, r.Dx(), r.Dy()})
		}
	}
	if u.strip.on && !u.assignActive() { // a strip: its places are what it drew (strip.go)
		b, _ := json.Marshal(u.stripPlaces(press, grips))
		return b
	}
	for i := 0; i < 8; i++ {
		top[i] = u.leds[uint16(push3.CCScreenTopN(i))] != 0 && i != 0
		bot[i] = u.leds[uint16(push3.CCScreenBotN(i))] != 0
	}
	deeper := u.asg.on || u.segMode != "" || u.inner
	top[0] = deeper // (the way back leads out of a level, never out of the device)
	segs := [][4]int{}
	knobsY := topH
	if u.view == "chain" {
		_, cm, b := u.currentBank()
		keys := u.encKeys(b)
		if u.assignActive() && cm != nil && u.asg.m != nil {
			keys = nil
			cols, _ := u.assignCols(cm, u.asg.m)
			for _, c := range cols {
				keys = append(keys, c.key)
			}
		}
		for i, k := range keys {
			if i < 8 && k != "" {
				enc[i] = true
			}
		}
		if !u.assignActive() {
			if c := u.segPanel(); c != nil {
				cur := u.segCur(c)
				for i, s := range c.segments {
					if i != cur {
						segs = append(segs, u.segRect(s))
					}
				}
			}
			if p, _, bk := u.currentBank(); u.takeoverComp(p, bk) != nil && len(u.takeoverComp(p, bk).segments) > 0 {
				knobsY = panelKnobsY
			}
		}
	}
	// the places a drag takes hold of a value: a point (x, y) or a stretch (x, y, w, h)
	grab := [][]int{}
	if u.view == "chain" && !u.assignActive() {
		for _, g := range grips {
			if len(g.Path) > 0 {
				grab = append(grab, pathRects(g.Path)...)
			} else if g.Zone.Empty() {
				grab = append(grab, []int{int(math.Round(g.X)), int(math.Round(g.Y))})
			} else {
				grab = append(grab, []int{g.Zone.Min.X, g.Zone.Min.Y, g.Zone.Dx(), g.Zone.Dy()})
			}
		}
	}
	// (sounds: the list, or what is open from it, a name written or a file looked for: a page that shows it in the panel's
	// place knows by it when it was closed from inside: strips.js)
	b, _ := json.Marshal(map[string]any{"top": top, "bot": bot, "enc": enc, "segs": segs, "press": press, "grab": grab, "knobs_y": knobsY, "top_h": topH, "bot_y": botY, "sounds": u.sb != nil && u.view != "chain", "typing": u.view == "name"})
	return b
}

func (w *winView) hosted() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	for s := range w.subs {
		if s.host {
			return true
		}
	}
	return false
}

func (w *winView) toHost(op string, i int, v float64) {
	msg := map[string]any{"op": op, "i": i}
	if op == "set" {
		msg["v"] = v
	}
	b, _ := json.Marshal(msg)
	w.mu.Lock()
	for s := range w.subs {
		if s.host && len(s.ch) < cap(s.ch) {
			s.ch <- winMsg{"host", b}
			break // one window says it: the host hears it once
		}
	}
	w.mu.Unlock()
}

// hostWrite: a value the view sets (surface.writeParam). In a host's window
// it is the host's to set: said to the window, which says it to the plugin,
// which makes it the host's own gesture (one automation move, one undo). The
// host then sets it in Pung as it sets any value. Caller holds u.mu.
func (w *winView) hostWrite(key string, m *paramMeta, nv string) bool {
	if !w.hosted() {
		return false
	}
	idx, ok := w.d.hostParams(w.d.c.component())[w.d.c.component()+":"+key]
	if !ok {
		return false // not one of the host's parameters: Pung's own to set
	}
	var v float64
	if m.Type == "enum" {
		i, ok := m.enumIndex(nv)
		if !ok {
			return false
		}
		v = float64(i)
	} else {
		f, err := strconv.ParseFloat(nv, 64)
		if err != nil {
			return false
		}
		v = f
	}
	if _, open := w.hostOpen[key]; !open {
		w.d.changing(w.d.c.component()+":"+key, nv) // (a step here too, whatever the host makes of it)
		w.hostOpen[key] = idx
		w.toHost("begin", idx, 0)
	}
	w.toHost("set", idx, v)
	// a gesture with no hand on it (the wheel, a double click) ends by itself
	if w.dragEnc < 0 && w.grab == nil {
		if w.hostIdle != nil {
			w.hostIdle.Stop()
		}
		w.hostIdle = time.AfterFunc(400*time.Millisecond, func() {
			w.u.mu.Lock()
			w.hostEnd()
			w.u.mu.Unlock()
		})
	}
	return true
}

// hostEnd: every open gesture of the host's is over. Caller holds u.mu.
func (w *winView) hostEnd() {
	for key, idx := range w.hostOpen {
		w.toHost("end", idx, 0)
		delete(w.hostOpen, key)
	}
}

// ---- the pointer and the keys ----------------------------------------------

type winEvent struct {
	E      string  `json:"e"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	DX     float64 `json:"dx"`
	DY     float64 `json:"dy"`
	B      int     `json:"b"`
	Rad    float64 `json:"rad"` // how near a picture's point a press takes hold of it, on the grid (a finger's more than a mouse's)
	Clicks int     `json:"clicks"`
	K      string  `json:"k"`
	On     bool    `json:"on"`
	Shift  bool    `json:"shift"`
	Meta   bool    `json:"meta"`
	Ctrl   bool    `json:"ctrl"`
}

// winZone: what is at a place on the screen: "top" or "bot" (a button, by
// its column), "seg" (a panel's section, by its place in the panel's list),
// "enc" (a control's column), or "". Caller holds u.mu.
func (u *surface) winZone(x, y int) (string, int) {
	if x < 0 || x >= scrW || y < 0 || y >= scrH {
		return "", -1
	}
	col := x / colW
	switch {
	case y < topH:
		return "top", col
	case y >= botY:
		return "bot", col
	}
	if u.view != "chain" || u.assignActive() {
		return "enc", col
	}
	if c := u.segPanel(); c != nil {
		for i, s := range c.segments {
			r := u.segRect(s)
			if x >= r[0] && x < r[0]+r[2] && y >= r[1] && y < r[1]+r[3] {
				if cur := u.segCur(c); cur == i {
					break // the section the encoders already play: its controls are in the row below
				}
				return "seg", i
			}
		}
	}
	p, _, b := u.currentBank()
	if c := u.takeoverComp(p, b); c != nil && len(c.segments) > 0 && y < panelKnobsY {
		return "", -1 // a panel's own picture, where it has no section
	}
	// (a panel without sections says nowhere where its controls' row is: every column is its control)
	return "enc", col
}

func (w *winView) cc(n byte, v byte) { w.u.handle([]byte{0xB0, n, v}) }
func (w *winView) press(n byte)      { w.cc(n, 127); w.cc(n, 0) }
func (w *winView) touch(i int, on bool) {
	if on {
		w.u.handle([]byte{0x90, byte(i), 127})
	} else {
		w.u.handle([]byte{0x80, byte(i), 0})
	}
}

// pickAt: the control in column i is a choice. Caller holds u.mu.
func (u *surface) pickAt(i int) bool {
	if u.view != "chain" || u.assignActive() {
		return false // (in ASSIGN a column is a depth)
	}
	_, cm, b := u.currentBank()
	keys := u.encKeys(b)
	if cm == nil || i < 0 || i >= len(keys) {
		return false
	}
	m := cm.Params[keys[i]]
	return m != nil && (m.Type == "enum" || m.Type == "bool" || (m.Type == "int" && m.Max-m.Min <= 16 && m.Step <= 1))
}

// pick: n options of the choice in column enc, one at a time
func (w *winView) pick(enc, n int) {
	for ; n != 0; n -= sign(n) {
		w.u.mu.Lock()
		w.u.lastEnum[enc] = time.Time{} // (the encoder's pause between two options is not a pointer's)
		w.u.mu.Unlock()
		w.turn(push3.CCEncoderN(enc), sign(n))
	}
}

// turn: n detents of a relative controller (an encoder, the wheel)
func (w *winView) turn(cc byte, n int) {
	w.u.byPointer.Store(true) // (a hand on an encoder is quicker and finer by its own rules, encfeel.go)
	defer w.u.byPointer.Store(false)
	for n != 0 {
		step := max(-63, min(63, n))
		n -= step
		v := byte(step)
		if step < 0 {
			v = byte(128 + step)
		}
		w.cc(cc, v)
	}
}

// whole: the whole detents in acc, and what is left of it
func whole(acc float64) (int, float64) {
	n := int(math.Trunc(acc))
	return n, acc - float64(n)
}

// input: what the pointer or a key did
func (w *winView) input(ev winEvent) {
	w.in.Lock()
	defer w.in.Unlock()
	u := w.u
	x, y := int(math.Floor(ev.X)), int(math.Floor(ev.Y))
	// the keys held are the Push's buttons held
	u.mu.Lock()
	if ev.E != "leave" {
		if u.shift != ev.Shift {
			u.shift = ev.Shift
			u.dirty.Store(true) // (a touched control says FINE while Shift is held)
		}
		u.sel = ev.Meta || (ev.Ctrl && ev.E != "down")
	}
	if ev.E == "sounds" { // the list, or the panel, as a switch outside the window says (the iPad's Panel | Sounds, the
		// Rack dock's Sounds): only what is not so already, so a switch pressed again, or its page loaded again, never
		// turns it the other way (Enter does: it opens the list from the panel and keeps a sound in the list; build 5)
		in := u.view == "sounds" && u.sb != nil
		openIt := ev.On && !in && (u.view == "chain" || u.view == "") && u.hasSounds()
		if !ev.On && in {
			u.closeSounds(true) // (the sound heard is kept, as Enter keeps it; Escape in the list is the sound from before)
		}
		if openIt && (!u.open || u.view == "") {
			u.open = true
		}
		u.mu.Unlock()
		if openIt {
			w.press(push3.CCJogPress)
		}
		u.wake()
		return
	}
	// the pointer is in the window while it says where it is (the sound's tag is shown then: sounds_win.go)
	switch ev.E {
	case "down", "move", "wheel":
		in := x >= 0 && x < scrW && y >= 0 && y < scrH
		wasIn, wasOn := u.winPtr, u.ptrOnGrip()
		u.winPtr, u.ptrX, u.ptrY = in, ev.X, ev.Y
		if ev.Rad > 0 {
			u.ptrRad = ev.Rad
		}
		if in != wasIn || u.ptrOnGrip() != wasOn {
			u.dirty.Store(true) // (the tag comes or goes)
		}
	case "leave":
		if u.winPtr {
			u.winPtr = false
			u.dirty.Store(true)
		}
	}
	if u.view == "sounds" && u.sb != nil { // the sounds' list: a pointer's own way through it
		u.mu.Unlock()
		u.winSounds(w, ev, x, y)
		return
	}
	if u.pick != nil && u.pickInput(ev, x, y) { // a list of a control's options, open over the panel (rowelems.go)
		u.mu.Unlock()
		u.wake()
		return
	}
	// the name editor (a new collection's name, Save As, Rename): the keyboard types
	// (sounds_win.go); a press or a turn on its buttons and letters is the Push's
	ed := u.edOf()
	if u.view != "name" {
		ed = nil
	}
	if ed != nil && ev.E == "key" {
		u.winNameKey(ev)
		u.mu.Unlock()
		u.wake()
		return
	}
	var edWas string
	edCur := -1
	if ed != nil {
		edWas, edCur = string(ed.r), ed.cur
	}
	tag, onTag := u.soundTagAt(x, y)
	sounds := u.view == "chain" && u.open && u.hasSounds()
	zone, i := u.winZone(x, y)
	strip := u.look == lookStrip && u.strip.on && u.view == "chain" && !u.assignActive()
	if strip {
		zone, i = u.strip.at(ev.X, ev.Y)
	}
	pickHere := zone == "enc" && u.pickAt(i)
	deeper := u.asg.on || !strip && u.segMode != "" || u.inner
	panel := u.segPanel() != nil || func() bool { p, _, b := u.currentBank(); return u.takeoverComp(p, b) != nil }()
	segMode := u.segMode
	u.mu.Unlock()
	switch ev.E {
	case "down":
		if onTag && ev.B == 0 { // the tag: the sound before, the list, the next sound
			u.mu.Lock()
			if tag == 0 {
				u.openSounds()
			} else if tag == 2 {
				u.saveOrBack()
			} else {
				u.soundStep(tag)
			}
			u.mu.Unlock()
			break
		}
		if (ev.B == 2 || ev.Ctrl) && strip && w.cardAsked(zone, i, ev.X, ev.Y) {
			break // (a control on a strip: what moves it, on a card: modhand.go)
		}
		if ev.B == 2 || ev.Ctrl { // the other button: one level deeper
			w.press(push3.CCJogClickRight)
			break
		}
		if zone != "top" && zone != "bot" && w.grabAt(ev, zone, i, segMode) {
			break // a picture's point: dragged, or (a double click) put back
		}
		if strip && u.stripPress(zone, i) { // a tab, a compartment, the list of them
			break
		}
		if ev.Clicks >= 2 && zone == "" && panel && sounds && x >= 0 && y >= topH && y < panelKnobsY {
			// a double click on a front panel's picture: the sounds (a column of Pung's pages is its
			// control all the way up, and a double click there is that control's default)
			u.mu.Lock()
			u.openSounds()
			u.mu.Unlock()
			break
		}
		switch zone {
		case "top":
			if i == 0 { // the way back: out of a level, never out of the device (a window is its device)
				if deeper {
					w.press(push3.CCJogClickLeft)
				}
				break
			}
			w.press(push3.CCScreenTopN(i))
		case "bot":
			w.press(push3.CCScreenBotN(i))
		case "seg":
			if segMode == "" {
				w.press(push3.CCScreenTopN(segmentsButton)) // SEGMENTS, then the one meant
			}
			w.press(push3.CCScreenBotN(i))
		case "enc":
			if ev.Clicks >= 2 { // a double click: Delete and the touch (the default; in ASSIGN the route removed)
				w.cc(push3.CCDelete, 127)
				w.touch(i, true)
				w.cc(push3.CCDelete, 0)
				w.touch(i, false)
				break
			}
			w.dragEnc, w.dragAcc, w.dragPick = i, 0, pickHere
			w.tapX, w.tapY, w.tapMoved, w.tapOne = ev.X, ev.Y, false, ev.Clicks <= 1
			w.axis = 0
			w.touch(i, true)
		}
	case "hold": // a finger held still: a control's card, and the finger holds nothing any more
		if !strip || w.grab != nil && w.grab.moved || w.dragEnc >= 0 && w.tapMoved || w.grab == nil && w.dragEnc < 0 {
			break
		}
		if w.dragEnc >= 0 {
			zone, i = "enc", w.dragEnc
		}
		if w.cardAsked(zone, i, ev.X, ev.Y) {
			w.tapMoved = true // (letting go is no tap)
			if w.grab != nil {
				w.grab.g.Tap = false
				w.grabEnd()
			}
			if w.dragEnc >= 0 {
				w.touch(w.dragEnc, false)
				w.dragEnc = -1
			}
		}
	case "move":
		if w.dragEnc >= 0 && math.Hypot(ev.X-w.tapX, ev.Y-w.tapY) >= gripStill {
			w.tapMoved = true // (a press that went somewhere is a drag, not a tap)
		}
		if w.grab != nil {
			w.grabMove(ev)
		} else if w.dragEnc >= 0 && w.dragPick {
			w.dragAcc += w.way(ev) / winPickPx
			var n int
			if n, w.dragAcc = whole(w.dragAcc); n != 0 {
				w.pick(w.dragEnc, n)
			}
		} else if w.dragEnc >= 0 {
			px := winDragPx
			if strip {
				px = stripDragPx
			}
			w.dragAcc += w.way(ev) / px
			var n int
			if n, w.dragAcc = whole(w.dragAcc); n != 0 {
				w.turn(push3.CCEncoderN(w.dragEnc), n)
			}
		} else if panel && (zone == "top" || zone == "bot") {
			u.mu.Lock()
			u.showRows() // a pointer over where the buttons are: their names, as a hand on the Push's wheel shows them
			u.dirty.Store(true)
			u.mu.Unlock()
		}
	case "up", "leave":
		if w.grab != nil {
			w.grabEnd()
		}
		if w.dragEnc >= 0 && ev.E == "up" && !w.tapMoved && w.tapOne {
			u.mu.Lock()
			u.cellTap(w.dragEnc, int(w.tapX), int(w.tapY)) // a tap: a switch turned over, a step, a list opened (rowelems.go)
			u.mu.Unlock()
		}
		if w.dragEnc >= 0 {
			w.touch(w.dragEnc, false)
			w.dragEnc = -1
			u.mu.Lock()
			w.hostEnd()
			u.handLetGo()
			u.mu.Unlock()
		}
	case "wheel":
		if zone == "enc" && pickHere {
			w.wheelAcc -= ev.DY / winPickWheelPx
			var n int
			if n, w.wheelAcc = whole(w.wheelAcc); n != 0 {
				w.pick(i, n)
			}
		} else if zone == "enc" {
			w.wheelAcc -= ev.DY / winWheelPx
			var n int
			if n, w.wheelAcc = whole(w.wheelAcc); n != 0 {
				w.turn(push3.CCEncoderN(i), n)
			}
		} else {
			w.jogAcc += ev.DY / winJogPx
			var n int
			if n, w.jogAcc = whole(w.jogAcc); n != 0 && strip {
				u.stripTab1(n)
			} else if n != 0 {
				w.turn(push3.CCJogWheel, n)
			}
		}
	case "key":
		switch ev.K {
		case "Delete", "Backspace":
			if ev.On {
				w.cc(push3.CCDelete, 127)
			} else {
				w.cc(push3.CCDelete, 0)
			}
		case "Enter": // the jog wheel's press: an open device's sounds
			if ev.On {
				w.press(push3.CCJogPress)
			}
		case "ArrowRight":
			if ev.On {
				w.press(push3.CCJogClickRight)
			}
		case "ArrowLeft", "Escape":
			if ev.On && ev.K == "Escape" && u.win != nil && u.win.hand() != nil {
				u.win.arm("")
			} else if ev.On && deeper {
				w.press(push3.CCJogClickLeft)
			}
		case "ArrowDown":
			if ev.On && strip {
				u.stripTab1(1)
			} else if ev.On {
				w.turn(push3.CCJogWheel, 1)
			}
		case "ArrowUp":
			if ev.On && strip {
				u.stripTab1(-1)
			} else if ev.On {
				w.turn(push3.CCJogWheel, -1)
			}
		}
	}
	// a window is its device: whatever was pressed, the device stays open
	u.mu.Lock()
	if ed != nil && u.view == "name" && u.edOf() == ed && (string(ed.r) != edWas || ed.cur != edCur) {
		ed.edFollow() // (the keyboard's caret goes where the buttons and the encoders left the cursor)
	}
	if !u.open || u.view == "" {
		u.open = true
	}
	u.mu.Unlock()
	u.wake() // what the pointer did is drawn at once, not with the loop's next tick
}

func (h *Host) winRoutes(mux *http.ServeMux) {
	h.stripRoutes(mux) // which compartments are shown (strips.go)
	// which device a window is for: the one Live has, or one of the rack's
	// (rackdev.go). A rack's device is not in /api/devices, which is what
	// Live has and only that, so the window asks here first.
	mux.HandleFunc("GET /api/window/device", func(w http.ResponseWriter, r *http.Request) {
		if h.prov == nil {
			writeJSON(w, 404, map[string]any{"ok": false})
			return
		}
		n, err := strconv.Atoi(r.URL.Query().Get("n"))
		if err != nil {
			writeJSON(w, 404, map[string]any{"ok": false})
			return
		}
		d := h.prov.device(n)
		if d == nil {
			writeJSON(w, 404, map[string]any{"ok": false})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "device": map[string]any{
			"n": d.s.Index, "name": d.c.Class.Name, "module": d.c.module, "kind": d.c.Class.Kind,
			"rack": h.prov.rackDevice(d.s.Index) != nil}})
	})

	mux.HandleFunc("GET /api/devices/{n}/window/stream", func(w http.ResponseWriter, r *http.Request) {
		d, ok := h.deviceFromPath(w, r)
		if !ok {
			return
		}
		out := openEvents(w, r)
		if out == nil {
			return
		}
		defer out.close()
		wv := h.winViewOf(d, r.URL.Query().Get("strip"))
		h.stripsLook(wv)
		sub := wv.join(r.URL.Query().Get("host") == "1")
		defer wv.leave(sub)
		for {
			select {
			case <-out.done:
				return
			case m, ok := <-sub.ch:
				if !ok {
					return
				}
				out.say(m.event, m.data)
			}
		}
	})
	// where a device's window is, for whoever tests it: nothing a window needs
	mux.HandleFunc("GET /api/devices/{n}/window/state", func(w http.ResponseWriter, r *http.Request) {
		d, ok := h.deviceFromPath(w, r)
		if !ok {
			return
		}
		wv := h.winViewOf(d, r.URL.Query().Get("strip"))
		u := wv.u
		u.mu.Lock()
		cp, cm, b := u.currentBank()
		st := map[string]any{"ok": true, "open": u.open, "view": u.view, "bank": u.bank, "inner": u.inner, "shift": u.shift, "select": u.sel,
			"segments": map[string]any{"mode": u.segMode, "segment": u.segID},
			"assign":   map[string]any{"on": u.asg.on, "source": u.asg.src, "view": u.asg.view, "from_page": u.asg.on && u.asg.onPage},
			"knobs":    u.encKeys(b), "touched": u.touched, "notice": u.toast}
		st["draw_us"] = u.overlayDrawUS(cp.Module) // (what the maker's last picture took of its 8 ms)
		if cm != nil {
			var pages []string
			for _, bk := range cm.Banks {
				pages = append(pages, bk.Name)
			}
			st["pages"] = pages
			// the encoders' controls as the view shows them: a device's controls of the moment (follow.go)
			if b != nil {
				p, _ := u.selected()
				ctl := []map[string]string{}
				for _, k := range u.encKeys(b) {
					c := map[string]string{"key": k}
					if m := cm.Params[k]; m != nil {
						v, ok := u.vals[u.valKey(p, k)]
						c["name"] = m.pageName()
						c["value"], c["unit"] = m.display(v, ok)
					}
					ctl = append(ctl, c)
				}
				st["controls"] = ctl
			}
		}
		if u.tagShown() { // the sound's tag: its three parts (the sound before, the name, the next one)
			tag := [][4]int{}
			for _, r := range u.tagR {
				tag = append(tag, [4]int{r.Min.X, r.Min.Y, r.Dx(), r.Dy()})
			}
			st["tag"], st["tag_says"] = tag, u.soundTag()
		}
		if sb := u.sb; sb != nil && u.view == "sounds" { // the sounds' list (sounds_win.go)
			st["sounds"] = map[string]any{"source": sb.source, "cursor": sb.cursor[sb.source], "first_column": sb.winCol, "count": len(sb.rows()), "menu": sb.menu != nil,
				"filter": sb.fview, "picks": sb.picks, "search": sb.q, "searching": sb.se != nil, "tags": sb.tv != nil, "collect": sb.cv != nil}
		}
		if c := u.segPanel(); c != nil {
			rects := map[string][4]int{}
			for _, sg := range c.segments {
				rects[sg.id] = u.segRect(sg)
			}
			st["segment_rects"] = rects
		}
		u.mu.Unlock()
		wv.mu.Lock()
		st["watchers"] = len(wv.subs)
		if wv.page != nil { // what the window's own page measured last (window.js, report)
			st["page"] = wv.page
		}
		wv.mu.Unlock()
		writeJSON(w, 200, st)
	})
	mux.HandleFunc("POST /api/devices/{n}/window/stats", func(w http.ResponseWriter, r *http.Request) {
		d, ok := h.deviceFromPath(w, r)
		if !ok {
			return
		}
		b, err := io.ReadAll(io.LimitReader(r.Body, 4096))
		if err != nil || !json.Valid(b) {
			writeJSON(w, 400, map[string]any{"ok": false})
			return
		}
		wv := h.winViewOf(d, r.URL.Query().Get("strip"))
		wv.mu.Lock()
		wv.page = b
		wv.mu.Unlock()
		writeJSON(w, 200, map[string]any{"ok": true})
	})
	mux.HandleFunc("POST /api/devices/{n}/window/input", func(w http.ResponseWriter, r *http.Request) {
		d, ok := h.deviceFromPath(w, r)
		if !ok {
			return
		}
		var evs []winEvent
		raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<18))
		if json.Unmarshal(raw, &evs) != nil {
			var one winEvent
			if json.Unmarshal(raw, &one) != nil || one.E == "" {
				fail(w, 400, "body must be an event or a list of events")
				return
			}
			evs = []winEvent{one}
		}
		wv := h.winViewOf(d, r.URL.Query().Get("strip"))
		for _, ev := range evs {
			wv.input(ev)
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	})
}
