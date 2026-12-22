package main

// oprec.go: a frame as the steps that drew it.
//
// Pung draws its screens as pixels, 960 by 160, for the Push. A device's
// window in a host (docs/PUNG-MACOS.md, "The device's window") shows the
// same screens at any size, so it cannot be sent pixels: it is sent what
// was drawn, step by step, and draws it again as vectors (web/panel.js,
// replay). Everything Pung draws goes through a handful of routines
// (draw.go: rect, arc, disc, label, styled; override.go: aaLine, putFrame, a
// layer; three places that touch pixels one by one), and each of them says
// here what it did when the picture it draws into is being recorded. The
// pixels are drawn all the same: a recorded frame is the Push's frame, and
// scripts/panel-parity.py holds the replayed one to it.
//
// One step is a JSON array, its first entry the kind:
//
//	["r", x, y, w, h, c]              a rectangle (c without alpha fills, with alpha blends)
//	["a", cx, cy, r, a0, sw, width, c] a ring segment      ["d", cx, cy, r, c]  a disc
//	["l", x1, y1, x2, y2, width, c]   a line
//	["t", x, baseline, text, c]       the label face, from x on
//	["t", x, baseline, text, c, "n", w] a control's name in the strip look (look.go): w wide from x on
//	["s", x, baseline, text, c, face, align, w] a value face (16, 13, 28; -15: the bold one), from x on, w wide as
//	                                  Pung measured it; align as Pung placed it (-1 from x, 0 centred, 1 to x + w)
//	["L", x, y, w, h, c]              a rectangle that only brightens (a spectrum's column)
//	["G", x, y, w, h, pct]            what is there turned grey and dimmed (a device switched off)
//	["D", x, y, w, h]                 what is there dimmed to a third (a sample's part that does not play)
//	["g", x, y, w, h, whole, id]      a picture drawn on its own and laid in here (a module's screen); whole: it
//	                                  is the frame, and replaces it
//	["y", id]                         a kept layer of the picture being drawn: it replaces what the picture holds
//
// and, for a window in the strip look alone (strip.go: nothing of these reaches the Push's pixels):
//
//	["R", x, y, w, h, r, top, bot, ring] a plate with round corners, its fill from top to bot, a ring a pixel wide
//	                                  inside its edge (a colour without alpha: none)
//	["A", [x, y, ...], base, top, bot] the area between a curve and base, its fill from top (at the curve's
//	                                  highest) to bot (at base)
//	["P", [x, y, ...], width, c, glow, dash] a curve in one stroke, its joins round; glow 0..1: light around it;
//	                                  dash: the length of a dash (0: none)
//	["T", x, baseline, text, c, size, weight, face, spacing, align, w] a text at any size: face "s" (Plus Jakarta
//	                                  Sans) or "m" (IBM Plex Mono), spacing between letters, no wider than w
//	["c", x, y, w, h, r]  ["e"]       what follows stays inside a plate; until here
//	["K", r]                          the frame's corners taken away: the window's own ground is behind them
//
// c is a colour as one number, 0xRRGGBBAA. id names a list of steps that is
// handed over once (a group): a module's screen that did not change, or its
// layer, is not sent again.

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"strconv"
	"sync"
	"sync/atomic"

	"golang.org/x/image/font"
)

// opGroup: a finished list of steps, named by what it holds
type opGroup struct {
	id   string
	raw  []byte     // the steps, a JSON array
	kids []*opGroup // the groups its steps name
	// grips: the places in it a pointer takes hold of a value (picgrab.go), where they are in it
	grips []picGrip
}

type opRec struct {
	owns  []int // whose colours these are, on a light page (striplight.go)
	buf   []byte
	n     int
	kids  []*opGroup
	grips []picGrip
	// strip: a frame for a window in the strip look (look.go)
	strip bool
	// mute: the routines drawing now draw the Push's pixels only (a name's, look.go: drawName)
	mute int
}

var (
	recOn atomic.Int32 // pictures being recorded now: none, and no routine looks further
	recs  sync.Map     // *image.NRGBA -> *opRec
)

// recBegin: img is recorded from here on, until recEnd
func recBegin(img *image.NRGBA) *opRec {
	r := &opRec{buf: make([]byte, 0, 4096)}
	recs.Store(img, r)
	recOn.Add(1)
	return r
}

// recEnd: the recording of img, finished (nil: it was not recorded)
func recEnd(img *image.NRGBA) *opRec {
	v, ok := recs.LoadAndDelete(img)
	if !ok {
		return nil
	}
	recOn.Add(-1)
	return v.(*opRec)
}

// mutedRec: img is being recorded and what draws on it now is the Push's pixels only (look.go, drawName)
func mutedRec(img *image.NRGBA) bool {
	if recOn.Load() == 0 || img == nil {
		return false
	}
	v, ok := recs.Load(img)
	return ok && v.(*opRec).mute > 0
}

// recOf: img's recording, or nil. Nothing is recorded: one read of a counter.
func recOf(img *image.NRGBA) *opRec {
	if recOn.Load() == 0 || img == nil {
		return nil
	}
	if v, ok := recs.Load(img); ok {
		if r := v.(*opRec); r.mute == 0 {
			return r
		}
	}
	return nil
}

func (r *opRec) open(kind string) {
	if r.n > 0 {
		r.buf = append(r.buf, ',')
	}
	r.n++
	r.buf = append(r.buf, '[', '"')
	r.buf = append(r.buf, kind...)
	r.buf = append(r.buf, '"')
}

func (r *opRec) i(v int) {
	r.buf = append(r.buf, ',')
	r.buf = strconv.AppendInt(r.buf, int64(v), 10)
}

// f: a number to a thousandth of a pixel (or of a radian)
func (r *opRec) f(v float64) {
	r.buf = append(r.buf, ',')
	if v != v || v > 1e9 || v < -1e9 {
		v = 0
	}
	r.buf = strconv.AppendFloat(r.buf, float64(int64(v*1000+copysign05(v)))/1000, 'f', -1, 64)
}

func copysign05(v float64) float64 {
	if v < 0 {
		return -0.5
	}
	return 0.5
}

func (r *opRec) c(c color.NRGBA) {
	r.buf = append(r.buf, ',')
	r.buf = strconv.AppendUint(r.buf, uint64(c.R)<<24|uint64(c.G)<<16|uint64(c.B)<<8|uint64(c.A), 10)
}

func (r *opRec) s(s string) {
	b, _ := json.Marshal(s)
	r.buf = append(r.buf, ',')
	r.buf = append(r.buf, b...)
}

func (r *opRec) close() { r.buf = append(r.buf, ']') }

func (r *opRec) rect(x, y, w, h int, c color.NRGBA) {
	r.open("r")
	r.i(x)
	r.i(y)
	r.i(w)
	r.i(h)
	r.c(c)
	r.close()
}

func (r *opRec) arc(cx, cy, rad, a0, sw, width float64, c color.NRGBA) {
	r.open("a")
	r.f(cx)
	r.f(cy)
	r.f(rad)
	r.f(a0)
	r.f(sw)
	r.f(width)
	r.c(c)
	r.close()
}

func (r *opRec) disc(cx, cy, rad float64, c color.NRGBA) {
	r.open("d")
	r.f(cx)
	r.f(cy)
	r.f(rad)
	r.c(c)
	r.close()
}

func (r *opRec) line(x1, y1, x2, y2, width float64, c color.NRGBA) {
	r.open("l")
	r.f(x1)
	r.f(y1)
	r.f(x2)
	r.f(y2)
	r.f(width)
	r.c(c)
	r.close()
}

// text: s from x on, in the label face (face 0) or a value face: a value face's text with its alignment and the
// width Pung measured, so that a window drawing it in another face keeps it where Pung meant it
func (r *opRec) text(x, baseline int, s string, c color.NRGBA, face, align, w int) {
	if s == "" {
		return
	}
	if face == 0 {
		r.open("t")
	} else {
		r.open("s")
	}
	r.i(x)
	r.i(baseline)
	r.s(s)
	r.c(c)
	if face != 0 {
		r.i(face)
		r.i(align)
		r.i(w)
	}
	r.close()
}

// name: a control's name in the strip look, w wide from x on (look.go)
func (r *opRec) name(x, baseline int, s string, c color.NRGBA, w int) {
	if s == "" {
		return
	}
	r.open("t")
	r.i(x)
	r.i(baseline)
	r.s(s)
	r.c(c)
	r.s("n")
	r.i(w)
	r.close()
}

func (r *opRec) region(kind string, x, y, w, h int, more ...int) {
	r.open(kind)
	r.i(x)
	r.i(y)
	r.i(w)
	r.i(h)
	for _, m := range more {
		r.i(m)
	}
	r.close()
}

func (r *opRec) lighten(x, y, w, h int, c color.NRGBA) {
	if h <= 0 || w <= 0 {
		return
	}
	r.open("L")
	r.i(x)
	r.i(y)
	r.i(w)
	r.i(h)
	r.c(c)
	r.close()
}

// ---- the strip look's own steps (strip.go) ----

func (r *opRec) pts(p []float64) {
	r.buf = append(r.buf, ',', '[')
	for i, v := range p {
		if i > 0 {
			r.buf = append(r.buf, ',')
		}
		if v != v || v > 1e6 || v < -1e6 {
			v = 0
		}
		r.buf = strconv.AppendFloat(r.buf, float64(int64(v*100+copysign05(v)))/100, 'f', -1, 64) // (a hundredth is plenty for a curve)
	}
	r.buf = append(r.buf, ']')
}

func (r *opRec) plate(x, y, w, h, rad float64, top, bot, ring color.NRGBA) {
	r.open("R")
	r.f(x)
	r.f(y)
	r.f(w)
	r.f(h)
	r.f(rad)
	r.c(top)
	r.c(bot)
	r.c(ring)
	r.close()
}

func (r *opRec) area(p []float64, base float64, top, bot color.NRGBA) {
	if len(p) < 4 {
		return
	}
	r.open("A")
	r.pts(p)
	r.f(base)
	r.c(top)
	r.c(bot)
	r.close()
}

func (r *opRec) curve(p []float64, width float64, c color.NRGBA, glow, dash float64) {
	if len(p) < 4 {
		return
	}
	r.open("P")
	r.pts(p)
	r.f(width)
	r.c(c)
	r.f(glow)
	r.f(dash)
	r.close()
}

func (r *opRec) say(x, baseline float64, s string, c color.NRGBA, size float64, weight int, face string, spacing float64, align int, w float64) {
	if s == "" {
		return
	}
	r.open("T")
	r.f(x)
	r.f(baseline)
	r.s(s)
	r.c(c)
	r.f(size)
	r.i(weight)
	r.s(face)
	r.f(spacing)
	r.i(align)
	r.f(w)
	r.close()
}

func (r *opRec) clip(x, y, w, h, rad float64) {
	r.open("c")
	r.f(x)
	r.f(y)
	r.f(w)
	r.f(h)
	r.f(rad)
	r.close()
}

func (r *opRec) unclip() {
	r.open("e")
	r.close()
}

// corners: the frame's corners taken away
func (r *opRec) corners(rad float64) {
	r.open("K")
	r.f(rad)
	r.close()
}

// group: g's picture laid in at x, y (whole: it is the frame itself)
func (r *opRec) group(x, y, w, h int, whole bool, g *opGroup) {
	if g == nil {
		return
	}
	if whole { // it replaces the frame: what was drawn before it is gone
		r.buf, r.n, r.kids, r.grips = r.buf[:0], 0, nil, nil
		r.ownStep(ownNever) // (said of this picture, just before it: striplight.go)
	}
	r.open("g")
	r.i(x)
	r.i(y)
	r.i(w)
	r.i(h)
	if whole {
		r.i(1)
	} else {
		r.i(0)
	}
	r.s(g.id)
	r.close()
	r.kids = append(r.kids, g)
	r.grips = append(r.grips, gripsAt(g.grips, x, y)...)
}

// layer: g replaces what this picture holds so far
func (r *opRec) layer(g *opGroup) {
	if g == nil {
		return
	}
	r.buf, r.n, r.kids = r.buf[:0], 0, nil
	r.open("y")
	r.s(g.id)
	r.close()
	r.kids = append(r.kids, g)
	r.grips = append([]picGrip(nil), g.grips...)
}

// seal: the recording as a group, named by its content
func (r *opRec) seal() *opGroup {
	raw := make([]byte, 0, len(r.buf)+2)
	raw = append(raw, '[')
	raw = append(raw, r.buf...)
	raw = append(raw, ']')
	h := fnv.New64a()
	h.Write(raw) //nolint:errcheck
	return &opGroup{id: fmt.Sprintf("%x.%d", h.Sum64(), len(raw)), raw: raw, kids: append([]*opGroup(nil), r.kids...), grips: append([]picGrip(nil), r.grips...)}
}

// faceID: a value face as a step names it (0: the label face)
func faceID(f font.Face) int {
	switch f {
	case nil:
		return 0
	case faceSmall:
		return 13
	case faceBig:
		return 28
	case faceName:
		return -15
	}
	return 16
}

// opHave: the groups one watcher holds, as Pung keeps count of them: it
// hands a group over once, names it from then on, and says when to let one
// go (the ones not named for longest, beyond keep). The watcher holds
// exactly what it is told to: nothing is guessed on either side.
type opHave struct {
	at   map[string]uint64 // id -> the frame that last named it
	n    uint64
	keep int
}

func newOpHave() *opHave { return &opHave{at: map[string]uint64{}, keep: 64} }

// opFrame: a recorded frame for one watcher: the groups its steps name that
// the watcher has not been handed yet ("defs"), the ones it may forget
// ("drop"), and the steps ("ops").
func opFrame(top *opGroup, have *opHave) []byte {
	have.n++
	out := []byte(`{"defs":{`)
	n := 0
	var walk func(g *opGroup)
	walk = func(g *opGroup) {
		for _, k := range g.kids {
			_, known := have.at[k.id]
			have.at[k.id] = have.n
			walk(k) // (a known group's own groups are named with it: they stay)
			if known {
				continue
			}
			if n > 0 {
				out = append(out, ',')
			}
			n++
			out = append(out, '"')
			out = append(out, k.id...)
			out = append(out, '"', ':')
			out = append(out, k.raw...)
		}
	}
	walk(top)
	out = append(out, `},"drop":[`...)
	n = 0
	for len(have.at) > have.keep {
		old, oldAt := "", have.n
		for id, at := range have.at {
			if at < oldAt {
				old, oldAt = id, at
			}
		}
		if old == "" {
			break // everything left is named by this frame
		}
		delete(have.at, old)
		if n > 0 {
			out = append(out, ',')
		}
		n++
		out = append(out, '"')
		out = append(out, old...)
		out = append(out, '"')
	}
	out = append(out, `],"ops":`...)
	out = append(out, top.raw...)
	return append(out, '}')
}
