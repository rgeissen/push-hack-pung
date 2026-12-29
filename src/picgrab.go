package main

// picgrab.go: a picture's points, taken hold of with a pointer (a device's
// window, winview.go).
//
// Pung's pictures say where their values stand as they draw them: an
// envelope's corners, the filter's point, each fader's cap. In a window
// those places can be taken hold of and dragged, as the controls under them
// can be turned: an envelope's corner across is its stage's time and up its
// level, the filter's point across is the cutoff and up the resonance, a
// fader up is its level. A picture only says which of its keys stands where
// (a grip); what a drag writes is what an encoder would have written
// (surface.writeParam: through Live, or the host as one gesture), so nothing
// about an instrument is decided here. The Push has no pointer and its
// frames are never recorded, so nothing of this reaches it.
//
// A grip rides on the frame's recording (oprec.go) like the steps that drew
// it: a module's screen kept from an earlier frame keeps its grips, and a
// screen laid into the frame brings them along at its place.

import (
	"image"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/gfx/text"
	"github.com/federico-pepe/ableton-push-hack/core/push3"
)

// picGrip: one place in a picture that holds values
type picGrip struct {
	X, Y   float64         // the point, in the picture's own pixels
	Zone   image.Rectangle // and, where not empty, anywhere in it (a fader's travel)
	Path   [][2]float64    // where not empty: held anywhere along this curve
	KX, KY string          // the keys its way across and its way up move ("": that way moves nothing)
	SX, SY float64         // how far each moves for a pixel, in parts of its range (a rate's across is negative)
	Lock   bool            // one of the two at a time: the way the pointer goes first (an envelope's release, and its level)
	Octave float64         // where not 0: the way across is even in octaves, so many pixels each (a ratio, a frequency, on an axis drawn so)
	Stops  []float64       // where given: the way across goes from one of these to the next, in the control's own units; with Shift freely
	Line   bool            // the Zone lies along a line between two points: they are taken near their ends of it
	Tap    bool            // a tap turns a switch over (a maker's g.grip; a picture's point is only taken hold of)
	Open   bool            // a tap opens the control's list over the panel (a card's word at its head: g.tag(text, key))
	Of     string          // the control that says which of a list is in hand: taking hold sets it to Item first,
	Item   float64         // and what the way up moves then starts at At (in the control's own units)
	At     float64
	Hold   string   // no control: a thing in the hand while the pointer holds it (an LFO's playhead): the module's key told where, 0..1 round and round from At, and "" when it is let go
	Src    string   // and the modulation source it is: what it moves is marked meanwhile
	Turns  float64  // how many times round the picture shows
	Cell   string   // a tap is a press on this cell, which is no parameter ("arm:lfo2": modhand.go)
	Pick   *float64 // a tap sets the control to this value (one of a choice's pictures standing side by side)
	Paint  bool     // a stroke goes on into its neighbours of the same list (Of) and sets each to where the pointer stands in it: Lo at its foot, Hi at its head
	Lo, Hi float64
	TapAt  *float64 // where the switch a tap turns over stands for this Item (another one may be in hand)
	TapTo  *float64 // where given: the tap sets TapKey to this value (a switch of more than two states: hear this one alone)
	TapKey string   // a tap turns this switch over, whatever a drag moves (a place in a row: dragged it moves, tapped it is on or off)
}

// grip: img holds g, if img is being recorded and g moves a key of the module's
func grip(img *image.NRGBA, g picGrip) {
	r := recOf(img)
	if r == nil {
		return
	}
	if strings.HasPrefix(g.KX, "#") { // a number the screen gave, not a control
		g.KX = ""
	}
	if strings.HasPrefix(g.KY, "#") {
		g.KY = ""
	}
	if (g.KX == "" || g.SX == 0) && (g.KY == "" || g.SY == 0) && g.Cell == "" && g.Hold == "" {
		return
	}
	if g.KX == "" && g.Hold == "" {
		g.SX = 0
	}
	if g.KY == "" {
		g.SY = 0
	}
	r.grips = append(r.grips, g)
}

// gripsAt: gs as they stand in a picture that lays theirs in at x, y
func gripsAt(gs []picGrip, x, y int) []picGrip {
	if len(gs) == 0 {
		return nil
	}
	out := make([]picGrip, len(gs))
	for i, g := range gs {
		g.X, g.Y = g.X+float64(x), g.Y+float64(y)
		if !g.Zone.Empty() {
			g.Zone = g.Zone.Add(image.Pt(x, y))
		}
		if len(g.Path) > 0 {
			p := make([][2]float64, len(g.Path))
			for j, q := range g.Path {
				p[j] = [2]float64{q[0] + float64(x), q[1] + float64(y)}
			}
			g.Path = p
		}
		out[i] = g
	}
	return out
}

// gripAt: the grip a press at x, y takes hold of: the nearest point within
// rad, else the zone it is in (the last drawn: it lies on top), else the
// nearest handle of a zone beside it (a fader's cap, pressed just off it)
func gripAt(gs []picGrip, x, y, rad float64) (picGrip, bool) {
	pt := image.Pt(int(math.Floor(x)), int(math.Floor(y)))
	in := -1
	for i, g := range gs {
		if !g.Zone.Empty() && pt.In(g.Zone) {
			in = i
		}
	}
	best, bd := -1, rad*rad
	for i, g := range gs {
		if in >= 0 && i != in && !g.Zone.Empty() {
			continue // (another zone's handle, near this one's edge)
		}
		if len(g.Path) > 0 { // a curve: how far the press is from the nearest place on it, and no further than its own reach
			if d := pathDist(g.Path, x, y); d <= pathReach*pathReach && d <= bd {
				best, bd = i, d
			}
			continue
		}
		dx, dy := g.X-x, g.Y-y
		if in >= 0 && i != in && gs[in].Line && math.Abs(dx) > float64(gs[in].Zone.Dx())/3 {
			continue // (the middle of a line is the line's, however wide a finger is and near its ends)
		}
		if d := dx*dx + dy*dy; d <= bd {
			best, bd = i, d
		}
	}
	if best >= 0 {
		return gs[best], true
	}
	if in >= 0 {
		return gs[in], true
	}
	return picGrip{}, false
}

// pathReach: how far from a curve a press still holds it (a finger is wider, but curves lie close and what is beside them has its own)
const pathReach = 6

// pathDist: the square of the distance from x, y to the curve
func pathDist(p [][2]float64, x, y float64) float64 {
	best := math.Inf(1)
	for i := 1; i < len(p); i++ {
		ax, ay := p[i-1][0], p[i-1][1]
		vx, vy := p[i][0]-ax, p[i][1]-ay
		t := 0.0
		if l := vx*vx + vy*vy; l > 0 {
			t = math.Max(0, math.Min(1, ((x-ax)*vx+(y-ay)*vy)/l))
		}
		dx, dy := ax+t*vx-x, ay+t*vy-y
		best = math.Min(best, dx*dx+dy*dy)
	}
	return best
}

// pathRects: the places along a curve where a page is told something can be held (it does not scroll there)
func pathRects(p [][2]float64) [][]int {
	var out [][]int
	for i := 0; i+2 < len(p)+1; i += 2 {
		j := min(i+2, len(p)-1)
		x0, x1 := math.Min(p[i][0], p[j][0]), math.Max(p[i][0], p[j][0])
		y0, y1 := math.Min(p[i][1], p[j][1]), math.Max(p[i][1], p[j][1])
		out = append(out, []int{int(x0) - 3, int(y0) - 4, int(x1-x0) + 6, int(y1-y0) + 8})
	}
	return out
}

// ---- where each picture's values stand --------------------------------------------

// envGrips: an envelope's corners. Corner i ends stage i-1: across, that
// stage's time (a rate the other way: high is short); up, the level it ends
// at where a knob sets one (a decay's end is the sustain; the plateau's end
// the Virus's slope, or the sustain). The width a stage takes is 5% of the
// whole plus 25% at its knob's end, scaled by k (envLayout).
//
// The picture is as wide as its place, and the plateau takes what the stages
// leave: the release's end always stands at the right, and what moves with its
// time is where it begins, the plateau's end. So that is where the release is
// held (to the left it is longer), and the end holds only a level, where a
// knob sets one. The plateau itself, anywhere along it, is the level a held
// key waits at, up and down (the owner, 2026-12-22).
func envGrips(img *image.NRGBA, e envShape, pts []envPt, k, x0, x1, top, base float64) {
	if recOf(img) == nil || !e.Known || len(pts) != len(e.Segs)+1 {
		return
	}
	span, lv, pl := x1-x0, 1/math.Max(1, base-top), e.plateau()
	for i := 1; i < len(pts); i++ {
		s := e.Segs[i-1]
		g := picGrip{X: pts[i].X, Y: pts[i].Y}
		across := func(s envSeg, way float64) {
			if s.TimeKey == "" || span <= 0 || k <= 0 {
				return
			}
			if g.KX, g.SX = s.TimeKey, way/(span*0.25*k); e.Rates {
				g.SX = -g.SX
			}
		}
		if pl < 0 || i-1 < pl {
			across(s, 1)
		} else if i < len(e.Segs) { // (from the plateau's end on: the stage that begins here)
			across(e.Segs[i], -1)
			g.Lock = true
		}
		switch {
		case s.Plateau && len(s.Keys) > 1 && s.Keys[1] != "":
			g.KY, g.SY = s.Keys[1], lv/1.6 // (the slope tilts the plateau 1.6 times its way: envmodel.go)
		case s.Plateau && len(s.Keys) > 0 && s.Keys[0] != "":
			g.KY, g.SY = s.Keys[0], lv
		case !s.Plateau && len(s.Keys) > 1 && s.Keys[1] != "":
			g.KY, g.SY = s.Keys[1], lv
		}
		grip(img, g)
	}
	if pl < 0 || pl+1 >= len(pts) {
		return
	}
	held := "" // the level a held key waits at: the sustain, or where the stage before it ends
	if ks := e.Segs[pl].Keys; len(ks) > 0 {
		held = ks[0]
	} else if pl > 0 && len(e.Segs[pl-1].Keys) > 1 {
		held = e.Segs[pl-1].Keys[1]
	}
	if a, b := pts[pl], pts[pl+1]; held != "" {
		y0, y1 := math.Max(top-6, math.Min(a.Y, b.Y)-11), math.Min(base+6, math.Max(a.Y, b.Y)+11)
		grip(img, picGrip{X: (a.X + b.X) / 2, Y: (a.Y + b.Y) / 2, Line: true, KY: held, SY: lv,
			Zone: image.Rect(int(math.Ceil(a.X)), int(y0), int(b.X), int(math.Ceil(y1)))})
	}
}

// filterGrip: the filter's point, where its knob has the cutoff: across the
// cutoff (the axis is the knob's travel), up the resonance
func filterGrip(img *image.NRGBA, f filterShape, x0, x1, y, top, base float64) {
	if recOf(img) == nil || f.CutKey == "" && f.ResKey == "" {
		return
	}
	at := f.Cutoff
	if f.Moved {
		at = f.Set
	}
	g := picGrip{X: x0 + (x1-x0)*math.Max(0, math.Min(1, at)), Y: y}
	if f.CutKey != "" && x1 > x0 {
		g.KX, g.SX = f.CutKey, 1/(x1-x0)
	}
	if f.ResKey != "" && f.HasRes && base > top {
		g.KY, g.SY = f.ResKey, 1/(base-top)
	}
	grip(img, g)
}

// lfoGrip: the end of an LFO's first cycle: across its rate (the cycle drawn
// shorter is a faster rate: the picture shows 1 + 4 x rate cycles, so a pixel
// is worth the inverse of that cycle's length's slope where it stands), up its
// wave (a choice: walked, as every choice is)
func lfoGrip(img *image.NRGBA, l lfoShape, n, x0, x1, mid, amp, h float64) {
	if recOf(img) == nil || l.RateKey == "" && l.ShapeKey == "" || x1 <= x0 {
		return
	}
	w := x1 - x0
	g := picGrip{X: x0 + w/n, Y: mid - l.at(0.9999)*amp}
	if l.RateKey != "" {
		g.KX, g.SX = l.RateKey, -n*n/(4*w)
	}
	if l.ShapeKey != "" && len(l.Table) < 2 && h > 0 {
		g.KY, g.SY = l.ShapeKey, 1/h
	}
	grip(img, g)
}

// mixGrip: a fader, by its cap or anywhere on its travel
func mixGrip(img *image.NRGBA, key string, cx, y, top, base float64) {
	if recOf(img) == nil || key == "" || base <= top {
		return
	}
	grip(img, picGrip{X: cx, Y: y, Zone: image.Rect(int(cx)-15, int(top)-4, int(cx)+15, int(base)+4), KY: key, SY: 1 / (base - top)})
}

// ---- a window's pointer on them ----------------------------------------------------

// winGrab: a picture's point a held pointer drags. The way from where it
// was taken hold of moves each value from where it stood then (a value the
// point follows, not the pointer's speed); Shift is the Push's fine, four
// times slower, from where the pointer is when it changes.
type winGrab struct {
	g       picGrip
	x0, y0  float64 // where the pointer took hold (or Shift changed)
	ax, ay  float64 // the values then, in parts of their ranges
	fx, fy  float64 // the values now
	fine    bool
	hand    bool // what it sets is a depth from the source in the hand (modhand.go)
	moved   bool // past the first two points: a press that does not move writes nothing
	painted bool // a stroke over a row of things (paintTo), and where it was last
	px, py  float64
	key     string // the control shown as touched: the one the way goes mostly along
	col     int    // its encoder, where the encoders play it (touched as a hand on it would), or -1
	// a choice (a list, a count, a preset) is written at most every gripPickGap, as an encoder turns one: the
	// value the pointer asks for meanwhile waits, and is written when its time comes or the pointer lets go
	wrote map[string]time.Time
	pend  map[string]float64
	timer *time.Timer
}

const (
	gripStill  = 3.0  // points the pointer goes before a point moves: less is a tap (PANEL-STRIP.md, rule 4)
	gripRadMax = 40.0 // the farthest a press takes hold of a point, however wide a finger says it is
	gripFine   = 0.25 // Shift
	// a choice: at least this many points an option however short the maker's travel (a drag through a
	// hundred presets is a walk, not a jump), and an option written at most every gripPickGap (eleven a
	// second, as an encoder steps through one: every option a sound to load is loaded in turn)
	gripPickPx  = 4.0
	gripPickGap = 90 * time.Millisecond
)

// gripWritable: a key a drag can move. Caller holds u.mu.
func gripWritable(cm *compMeta, k string) bool {
	if k == "" || cm == nil {
		return false
	}
	m := cm.Params[k]
	if m == nil || m.ReadOnly || m.Type == "string" || m.Type == "file" {
		return false
	}
	if m.Type == "enum" {
		return len(m.Options) > 1
	}
	return m.Max > m.Min
}

// ptrOnGrip: the pointer is on a picture's point (a press there takes hold of
// it, and what is drawn over it, the sound's tag, steps aside). Only a point:
// a maker's stretch under the tag gives way to it, or a stretch as wide as
// the tag would hide it for good. Caller holds u.mu.
func (u *surface) ptrOnGrip() bool {
	if !u.winPtr || len(u.winGrips) == 0 || u.view != "chain" || u.assignActive() {
		return false
	}
	rad := u.ptrRad
	if rad <= 0 {
		rad = 8
	}
	rad = math.Min(rad, gripRadMax)
	for _, g := range u.winGrips {
		if g.Zone.Empty() && len(g.Path) == 0 && math.Hypot(g.X-u.ptrX, g.Y-u.ptrY) <= rad {
			return true
		}
	}
	return false
}

// usableGrips: the grips of a frame whose keys a drag can move on the
// component shown (a picture drawn with a key the module does not have, or
// one that is read only, offers nothing to take hold of)
func (u *surface) usableGrips(gs []picGrip) []picGrip {
	u.mu.Lock()
	defer u.mu.Unlock()
	_, cm, _ := u.currentBank()
	var out []picGrip
	defer func() { u.winGrips = out }()
	if u.pick != nil {
		return nil // (a list open over the panel: its options are what a press takes)
	}
	for _, g := range gs {
		if g.Cell != "" || g.Hold != "" { // (no control: a press, a playhead: modhand.go)
			out = append(out, g)
			continue
		}
		if !gripWritable(cm, g.KX) {
			g.KX, g.SX = "", 0
		}
		if !gripWritable(cm, g.KY) {
			g.KY, g.SY = "", 0
		}
		if g.Of != "" && !gripWritable(cm, g.Of) {
			continue // (without its list's control it would move another's)
		}
		if g.KX != "" || g.KY != "" {
			out = append(out, g)
		}
	}
	return out
}

// gripFrac: where k stands, in parts of its range. Caller holds u.mu.
func (u *surface) gripFrac(p position, cm *compMeta, k string) float64 {
	if k == "" {
		return 0
	}
	return math.Max(0, math.Min(1, cm.Params[k].toNormValue(u.vals[u.valKey(p, k)])))
}

// gripWrite: k to f of its range, as an encoder writes it. Caller holds u.mu.
func (u *surface) gripWrite(p position, cm *compMeta, k string, f float64) {
	m := cm.Params[k]
	cur := u.vals[u.valKey(p, k)]
	if n := len(m.Options); m.Type == "enum" && n > 1 && !optionOK(u.availMask(m), int(math.Round(f*float64(n-1)))) {
		return // an option the module does not offer now: passed over, as a turn passes over it
	}
	if nv := m.fromNormAs(f, cur); nv != cur {
		u.writeParam(p, k, m, nv)
		u.dirty.Store(true)
	}
}

// gripTap: a tap on a maker's grip turns over the one switch it holds (a
// control of two states); anything else is only selected by a tap. Caller holds u.mu.
func (u *surface) gripTap(g picGrip) {
	k := g.KY
	if k == "" || g.KX != "" && g.KX != g.KY {
		if g.KY != "" && g.TapKey == "" {
			return // two controls: a tap says neither
		}
		k = g.KX
	}
	if g.TapKey != "" {
		k, g.Pick, g.Open = g.TapKey, g.TapTo, g.Open && g.TapTo == nil
	}
	p, cm, _ := u.currentBank()
	if cm == nil || !gripWritable(cm, k) {
		return
	}
	m := cm.Params[k]
	if g.Open {
		if len(m.Options) > 1 {
			u.openPick(k)
		}
		return
	}
	if g.Pick != nil {
		lo, hi := m.Min, m.Max
		if n := len(m.Options); m.Type == "enum" && n > 1 { // (a list states its names, not a range)
			lo, hi = 0, float64(n-1)
		}
		if hi > lo {
			u.gripWrite(p, cm, k, math.Max(0, math.Min(1, (*g.Pick-lo)/(hi-lo))))
		}
		return
	}
	two := (m.Type == "enum" && len(m.Options) == 2) || m.Type == "bool" || (m.Type == "int" && m.Max-m.Min == 1)
	if !two {
		return
	}
	f := u.gripFrac(p, cm, k)
	if g.TapAt != nil && k == g.TapKey { // another one of the list may have been in hand: this one's stands where its picture says
		f = *g.TapAt
		said := strconv.FormatFloat(f, 'f', -1, 64)
		if i := int(f); i >= 0 && i < len(m.Options) {
			if _, err := strconv.ParseFloat(u.vals[u.valKey(p, k)], 64); err != nil { // a module that answers with names is asked with names
				said = m.Options[i]
			}
		}
		u.vals[u.valKey(p, k)] = said
	}
	to := 1.0
	if f >= 0.5 {
		to = 0
	}
	u.gripWrite(p, cm, k, to)
}

// grabAt: a press at ev takes hold of a picture's point, if there is one
// under it (true: the press is the point's). zone, seg: what winZone says is
// there; a point in another of a panel's sections makes that section the
// encoders' first, as a press on it would. A double click puts the point's
// values back to their defaults, as Delete and a touch does.
func (w *winView) grabAt(ev winEvent, zone string, seg int, segMode string) bool {
	u := w.u
	w.mu.Lock()
	gs := w.grips
	w.mu.Unlock()
	rad := ev.Rad
	if rad <= 0 {
		rad = 8 // (a page from before it said)
	}
	g, ok := gripAt(gs, ev.X, ev.Y, math.Min(rad, gripRadMax))
	if !ok {
		return false
	}
	u.mu.Lock()
	if u.view != "chain" || u.assignActive() {
		u.mu.Unlock()
		return false // (in ASSIGN a column is a depth, and a picture shows routes)
	}
	_, cm, _ := u.currentBank()
	if g.Cell != "" {
		u.cellGo(g.Cell)
		u.mu.Unlock()
		return true
	}
	if g.Hold != "" { // an LFO's playhead: in the hand from here until it is let go (modhand.go)
		gr := &winGrab{g: g, x0: ev.X, y0: ev.Y, fine: ev.Shift, col: -1, ax: g.At, fx: g.At}
		held := g
		u.ptrHeld, u.ptrX, u.ptrY = &held, ev.X, ev.Y
		w.grab = gr
		u.scrubTo(gr)
		u.mu.Unlock()
		return true
	}
	hand := u.handOf()
	if hand != nil { // a source in the hand: a picture's point sets how far it moves what the point holds
		x, y := u.handReaches(hand, cm, g.KX), u.handReaches(hand, cm, g.KY)
		if x || y {
			if !x {
				g.KX, g.SX = "", 0
			}
			if !y {
				g.KY, g.SY = "", 0
			}
			g.Of, g.Tap, g.Open, g.Pick = "", false, false, nil
			if ev.Clicks >= 2 {
				for _, k := range []string{g.KX, g.KY} {
					if k != "" {
						u.handSet(hand, cm, k, 0, false)
					}
				}
				u.mu.Unlock()
				return true
			}
		} else {
			hand = nil
		}
	}
	if !gripWritable(cm, g.KX) {
		g.KX, g.SX = "", 0
	}
	if !gripWritable(cm, g.KY) {
		g.KY, g.SY = "", 0
	}
	if g.KX == "" && g.KY == "" {
		u.mu.Unlock()
		return false
	}
	if g.Of != "" {
		p, cm, _ := u.currentBank()
		if m := cm.Params[g.Of]; m.Max > m.Min {
			u.gripWrite(p, cm, g.Of, math.Max(0, math.Min(1, (g.Item-m.Min)/(m.Max-m.Min))))
		}
		k := g.KY
		if k == "" { // (a thing of a list that is moved across: a place in a row)
			k = g.KX
		}
		if k != "" && k != g.Of {
			u.vals[u.valKey(p, k)] = strconv.FormatFloat(g.At, 'f', -1, 64) // (the module says the same with its next answer)
		}
		u.dirty.Store(true)
	}
	if ev.Clicks >= 2 {
		for i, k := range []string{g.KX, g.KY} {
			if k != "" && (i == 0 || !g.Lock || g.KX == "") {
				u.resetKey(k)
			}
		}
		u.dirty.Store(true)
		u.mu.Unlock()
		return true
	}
	u.mu.Unlock()
	if zone == "tab" { // a strip's card: its tab is the row's from here on (strip.go)
		u.mu.Lock()
		if seg != u.strip.tab {
			u.stripGo(seg)
		}
		u.mu.Unlock()
	}
	if zone == "seg" {
		if segMode == "" {
			w.press(push3.CCScreenTopN(segmentsButton)) // SEGMENTS, then the one the point is in
		}
		w.press(push3.CCScreenBotN(seg))
	}
	u.mu.Lock()
	p, cm, _ := u.currentBank()
	gr := &winGrab{g: g, x0: ev.X, y0: ev.Y, fine: ev.Shift, col: -1}
	gr.fx, gr.fy = u.gripFrac(p, cm, g.KX), u.gripFrac(p, cm, g.KY)
	if hand != nil {
		gr.hand, gr.fx, gr.fy = true, u.asg.m.amount(hand.Src, g.KX), u.asg.m.amount(hand.Src, g.KY)
	}
	gr.ax, gr.ay = gr.fx, gr.fy
	held := g
	u.ptrHeld, u.ptrX, u.ptrY = &held, ev.X, ev.Y
	u.mu.Unlock()
	w.grab = gr
	first := g.KX
	if first == "" {
		first = g.KY
	}
	w.grabShow(first)
	return true
}

// grabShow: key is the one shown as touched (its encoder touched, where the
// encoders play it: its value in place, as a hand on the encoder shows it)
func (w *winView) grabShow(key string) {
	u, gr := w.u, w.grab
	if gr == nil || key == gr.key {
		return
	}
	u.mu.Lock()
	_, _, b := u.currentBank()
	col := -1
	for i, k := range u.encKeys(b) {
		if k == key && i < 8 {
			col = i
		}
	}
	u.ptrKey = key
	u.dirty.Store(true)
	u.mu.Unlock()
	if col != gr.col {
		if gr.col >= 0 {
			w.touch(gr.col, false)
		}
		if col >= 0 {
			w.touch(col, true)
		}
	}
	gr.key, gr.col = key, col
}

// gripChoice: k is a choice (a list, a switch, a whole number): its options
// counted, or 0 for an amount. Caller holds u.mu.
func gripChoice(cm *compMeta, k string) int {
	m := cm.Params[k]
	switch {
	case m == nil:
		return 0
	case m.Type == "enum":
		return len(m.Options)
	case m.Type == "bool":
		return 2
	case m.Type == "int" && m.Max > m.Min:
		return int(m.Max-m.Min) + 1
	}
	return 0
}

// gripPer: a grip's parts of the range a point, for k: a choice never faster than an option every gripPickPx
func gripPer(cm *compMeta, k string, per float64) float64 {
	if n := gripChoice(cm, k); n > 1 {
		if most := 1 / (float64(n-1) * gripPickPx); math.Abs(per) > most {
			return math.Copysign(most, per)
		}
	}
	return per
}

// across: where dx pixels lead from a, in parts of m's range: even in the range, or in octaves (g.Octave)
func (g *picGrip) across(m *paramMeta, a, dx, per float64) float64 {
	if g.Octave != 0 && m != nil {
		if v, err := strconv.ParseFloat(m.fromNorm(a), 64); err == nil && v > 0 {
			return math.Max(0, math.Min(1, m.toNormValue(strconv.FormatFloat(v*math.Pow(2, dx/g.Octave), 'f', -1, 64))))
		}
	}
	return math.Max(0, math.Min(1, a+dx*per))
}

// stop: the one of the grip's stops f stands nearest to
func (g *picGrip) stop(m *paramMeta, f float64) float64 {
	best, far := f, math.Inf(1)
	for _, v := range g.Stops {
		n := m.toNormValue(strconv.FormatFloat(v, 'f', -1, 64))
		if d := math.Abs(n - f); d < far {
			best, far = n, d
		}
	}
	return best
}

// grabWrite: k to f of its range: an amount at once, a choice no faster than gripPickGap. Caller holds u.mu.
func (w *winView) grabWrite(p position, cm *compMeta, k string, f float64) {
	gr := w.grab
	if gripChoice(cm, k) == 0 {
		w.u.gripWrite(p, cm, k, f)
		return
	}
	if gr.wrote == nil {
		gr.wrote, gr.pend = map[string]time.Time{}, map[string]float64{}
	}
	if time.Since(gr.wrote[k]) < gripPickGap {
		gr.pend[k] = f
		w.grabArm(gr)
		return
	}
	delete(gr.pend, k)
	gr.wrote[k] = time.Now()
	w.u.gripWrite(p, cm, k, f)
}

// grabArm: while a choice waits, a timer writes it when its time comes. Caller holds u.mu.
func (w *winView) grabArm(gr *winGrab) {
	if gr.timer != nil || len(gr.pend) == 0 {
		return
	}
	gr.timer = time.AfterFunc(gripPickGap/3, func() {
		w.in.Lock() // (as the pointer's own events: one at a time)
		defer w.in.Unlock()
		w.u.mu.Lock()
		defer w.u.mu.Unlock()
		gr.timer = nil
		if w.grab == gr {
			gr.flush(w.u, false)
			w.grabArm(gr)
		}
	})
}

// flush: the choices waiting are written (all: the pointer let go). Caller holds u.mu.
func (gr *winGrab) flush(u *surface, all bool) {
	p, cm, _ := u.currentBank()
	if cm == nil {
		return
	}
	for k, f := range gr.pend {
		if all || time.Since(gr.wrote[k]) >= gripPickGap {
			delete(gr.pend, k)
			gr.wrote[k] = time.Now()
			u.gripWrite(p, cm, k, f)
		}
	}
}

// grabMove: the held point where the pointer has it now
func (w *winView) grabMove(ev winEvent) {
	u, gr := w.u, w.grab
	if ev.Shift != gr.fine {
		gr.x0, gr.y0, gr.ax, gr.ay, gr.fine = ev.X, ev.Y, gr.fx, gr.fy, ev.Shift
	}
	dx, dy := ev.X-gr.x0, gr.y0-ev.Y // (up is more)
	if gr.g.Hold != "" {
		s := gr.g.SX
		if gr.fine {
			s *= gripFine
		}
		gr.fx = math.Max(0, math.Min(math.Max(1, gr.g.Turns)-1e-4, gr.ax+dx*s))
		u.mu.Lock()
		u.scrubTo(gr)
		u.mu.Unlock()
		return
	}
	if !gr.moved {
		if math.Hypot(dx, dy) < gripStill {
			return
		}
		gr.moved = true // (from where it was taken hold of: the point stays under the pointer)
		if gr.g.Lock && gr.g.KX != "" && gr.g.KY != "" {
			if math.Abs(dx) >= math.Abs(dy) {
				gr.g.KY = ""
			} else {
				gr.g.KX = ""
			}
		}
	}
	if gr.g.Paint && gr.g.Of != "" && gr.g.KY != "" && !gr.hand {
		w.paintTo(gr, ev)
		return
	}
	s := 1.0
	if gr.fine {
		s = gripFine
	}
	u.mu.Lock()
	p, cm, _ := u.currentBank()
	// one control both ways (a handle that follows the finger across OR up: a place in a wavetable): the two ways add up, in one
	// write. Until 2026-12-28 each way wrote the control by itself from where it was taken hold of, the way up last: a drag across was
	// undone by the way up's write in the same step, and the picture stood where the knob said (the owner found it on the iPad).
	if gr.g.KX != "" && gr.g.KX == gr.g.KY {
		k := gr.g.KX
		d := dx*gripPer(cm, k, gr.g.SX)*s + dy*gripPer(cm, k, gr.g.SY)*s
		if h := u.handOf(); gr.hand {
			if h != nil && cm != nil {
				gr.fx = math.Max(-1, math.Min(1, gr.ax+d))
				gr.fy = gr.fx
				u.handSet(h, cm, k, gr.fx, true)
			}
		} else if gripWritable(cm, k) {
			gr.fx = math.Max(0, math.Min(1, gr.ax+d))
			gr.fy = gr.fx
			w.grabWrite(p, cm, k, gr.fx)
		}
	} else if h := u.handOf(); gr.hand {
		if h != nil && cm != nil {
			if gr.g.KX != "" {
				gr.fx = math.Max(-1, math.Min(1, gr.ax+dx*gripPer(cm, gr.g.KX, gr.g.SX)*s))
				u.handSet(h, cm, gr.g.KX, gr.fx, true)
			}
			if h = u.handOf(); gr.g.KY != "" {
				gr.fy = math.Max(-1, math.Min(1, gr.ay+dy*gripPer(cm, gr.g.KY, gr.g.SY)*s))
				u.handSet(h, cm, gr.g.KY, gr.fy, true)
			}
		}
	} else if gr.g.KX != "" && gripWritable(cm, gr.g.KX) {
		gr.fx = gr.g.across(cm.Params[gr.g.KX], gr.ax, dx*s, gripPer(cm, gr.g.KX, gr.g.SX))
		at := gr.fx
		if !gr.fine {
			at = gr.g.stop(cm.Params[gr.g.KX], at)
		}
		w.grabWrite(p, cm, gr.g.KX, at)
	}
	if !gr.hand && gr.g.KY != "" && gr.g.KY != gr.g.KX && gripWritable(cm, gr.g.KY) {
		gr.fy = math.Max(0, math.Min(1, gr.ay+dy*gripPer(cm, gr.g.KY, gr.g.SY)*s))
		w.grabWrite(p, cm, gr.g.KY, gr.fy)
	}
	u.mu.Unlock()
	// the control shown is the one the way goes mostly along
	key := gr.g.KX
	if key == "" || (gr.g.KY != "" && math.Abs(dy) > math.Abs(dx)) {
		key = gr.g.KY
	}
	w.grabShow(key)
}

// paintTo: one stroke over a row of a list's things (a sequencer's steps): each it comes over is set to where the pointer
// stands in it, those a quick stroke leapt over on the straight way between.
func (w *winView) paintTo(gr *winGrab, ev winEvent) {
	u := w.u
	w.mu.Lock()
	var row []picGrip
	for _, g := range w.grips {
		if g.Paint && g.Of == gr.g.Of && g.KY == gr.g.KY {
			row = append(row, g)
		}
	}
	w.mu.Unlock()
	if len(row) == 0 {
		return
	}
	sort.Slice(row, func(i, j int) bool { return row[i].Zone.Min.X < row[j].Zone.Min.X })
	in := func(x float64) int {
		for i, g := range row {
			if x < float64(g.Zone.Max.X) {
				return i
			}
		}
		return len(row) - 1
	}
	from, to := in(gr.px), in(ev.X)
	if !gr.painted {
		from = to
	}
	y0, y1 := gr.py, ev.Y
	step := 1
	if to < from {
		step = -1
	}
	u.mu.Lock()
	p, cm, _ := u.currentBank()
	if cm != nil && gripWritable(cm, gr.g.KY) {
		m, of := cm.Params[gr.g.KY], cm.Params[gr.g.Of]
		for i := from; ; i += step {
			g, y := row[i], y1
			if to != from {
				y = y0 + (y1-y0)*float64(i-from)/float64(to-from)
			}
			f := 1 - (y-float64(g.Zone.Min.Y))/math.Max(1, float64(g.Zone.Dy()))
			v := g.Lo + (g.Hi-g.Lo)*math.Max(0, math.Min(1, f))
			if of.Max > of.Min && m.Max > m.Min {
				u.gripWrite(p, cm, gr.g.Of, math.Max(0, math.Min(1, (g.Item-of.Min)/(of.Max-of.Min))))
				u.vals[u.valKey(p, gr.g.KY)] = strconv.FormatFloat(g.At, 'f', -1, 64)
				u.gripWrite(p, cm, gr.g.KY, math.Max(0, math.Min(1, (v-m.Min)/(m.Max-m.Min))))
			}
			if i == to {
				break
			}
		}
		u.dirty.Store(true)
	}
	u.mu.Unlock()
	gr.painted, gr.px, gr.py = true, ev.X, ev.Y
	w.grabShow(gr.g.KY)
}

// grabEnd: the pointer let go of the point
func (w *winView) grabEnd() {
	u, gr := w.u, w.grab
	w.grab = nil
	if gr.timer != nil {
		gr.timer.Stop()
	}
	if gr.g.Hold != "" {
		u.mu.Lock()
		u.scrubDone(gr)
		u.ptrKey, u.ptrHeld = "", nil
		u.dirty.Store(true)
		u.mu.Unlock()
		return
	}
	u.mu.Lock()
	gr.flush(u, true) // (the option the pointer let go on is the one written)
	u.handLetGo()
	u.mu.Unlock()
	if gr.col >= 0 {
		w.touch(gr.col, false)
	}
	u.mu.Lock()
	if gr.g.Tap && !gr.moved {
		u.gripTap(gr.g) // a tap on a maker's switch turns it over
	}
	u.ptrKey, u.ptrHeld = "", nil
	u.dirty.Store(true)
	w.hostEnd()
	u.mu.Unlock()
}

// ---- beside the finger ---------------------------------------------------------------

// grabReadout: while a picture's point is held, its control's name and value
// stand on a plate beside it (above it, where a finger does not cover it;
// below where there is no room), each of the point's controls on a line of
// its own, the one the way goes mostly along first. Only a window's frame has
// one: the Push has no pointer. Caller holds u.mu.
func (u *surface) drawGrabReadout(img *image.NRGBA) {
	r := recOf(img)
	if r == nil || u.ptrHeld == nil || u.view != "chain" {
		return
	}
	h := *u.ptrHeld
	// where the point stands in this frame (it moved with its value)
	at, ok := picGrip{}, false
	for _, g := range r.grips {
		if g.KX == h.KX && g.KY == h.KY && (!ok || math.Hypot(g.X-u.ptrX, g.Y-u.ptrY) < math.Hypot(at.X-u.ptrX, at.Y-u.ptrY)) {
			at, ok = g, true
		}
	}
	if !ok {
		return
	}
	p, cm, _ := u.currentBank()
	if cm == nil {
		return
	}
	keys := []string{}
	for _, k := range []string{u.ptrKey, h.KX, h.KY} {
		if k != "" && cm.Params[k] != nil && !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return
	}
	vals := u.ovValues(p, cm, keys)
	strip := stripOf(img)
	type line struct{ name, val string }
	var lines []line
	wName, wVal := 0, 0
	for _, k := range keys {
		v := vals[k]
		val := strings.TrimSpace(v.Display + " " + v.Unit)
		name := cm.Params[k].Name
		if strip {
			name = nameFor(cm.Params[k], 200, u.sections()...)
			wName = max(wName, nameWidth(name))
			wVal = max(wVal, monoWidth(val, 13))
		} else {
			name = strings.ToUpper(fitLabel(asciiOnly(name), 160))
			wName = max(wName, text.Width(name))
			wVal = max(wVal, text.Width(asciiOnly(val)))
		}
		lines = append(lines, line{name, val})
	}
	const lh, pad, gap = 16, 7, 10
	w := pad + wName + gap + wVal + pad
	hh := len(lines)*lh + 4
	x := int(at.X) - w/2
	x = max(2, min(scrW-2-w, x))
	y := int(at.Y) - 16 - hh // above the point, clear of a finger on it
	if y < 2 {
		y = int(at.Y) + 16
	}
	y = max(2, min(scrH-2-hh, y))
	rect(img, x, y, w, hh, cPlate)
	frameRect(img, x, y, w, hh, cLine)
	for i, l := range lines {
		b := y + 2 + i*lh + 12
		nc, vc := cTabDim, colInst
		if i > 0 {
			vc = cFg // (the control the way goes mostly along is the orange one)
		}
		if strip {
			drawName(img, x+pad, b, l.name, nc, -1)
			drawMono(img, x+w-pad, b, l.val, vc, 13, 1)
		} else {
			label(img, x+pad, b, l.name, nc, -1)
			label(img, x+w-pad, b, l.val, vc, 1)
		}
	}
}
