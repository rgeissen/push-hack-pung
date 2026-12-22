package main

// strip_pics.go: Pung's pictures as a strip's card shows them (strip.go): the same envelopes, filters and LFOs as
// everywhere (visuals.go, visuals_shapes.go: their shapes, their live state and their points), drawn as curves in
// one stroke with a fading fill and a soft light, the points one can take hold of as rings. Cyan is the sound: the
// curve as it is now, the dots of its notes; a dashed orange line is where a value the sound moves is set.

import (
	"image"
	"image/color"
	"math"
	"strings"
)

// cardPal: the palette of a picture in a card: Pung's own colours, on the card's ground
func cardPal(on bool) *palette {
	if on {
		return cardOn
	}
	return cardOff
}

var (
	cardOn  = newCardPal(csCardOn, true)
	cardOff = newCardPal(csCard, false)
)

func newCardPal(ground color.NRGBA, on bool) *palette {
	return &palette{ground: ground, panel: csTrack, fg: csInk, dim: csDim, faint: csTrack, line: csCardRng, accent: cMod, hasAccent: true,
		stageOff: csTrack, specFill: lerpColor(ground, cMod, 0.16), specLine: lerpColor(ground, cMod, 0.42), knob: "ring", themed: true, card: true, on: on}
}

// picLook: how a picture is drawn: the curve's colour, its light, its fill (over the ground), the colour of what a
// finger is on. A card's is Pung's own; on a front panel or in an instrument's own page the picture keeps its
// maker's colours, drawn as finely.
type picLook struct {
	line, fill, hot color.NRGBA
	glow, top       float64
}

func lookOf(P *palette, known bool, sc color.NRGBA) picLook {
	l := picLook{line: csInk2, fill: cMod, hot: colInst, glow: 0.55, top: 0.3}
	if P.on {
		l.line, l.glow, l.top = csInk, 1, 0.36
	}
	if !P.card {
		l = picLook{line: P.fg, fill: sc, hot: colInst, top: 0.42}
		if P.hasFill {
			l.fill, l.top = P.fill, 0.9
		}
	}
	if !known {
		l.line, l.glow, l.top = P.dim, 0, l.top*0.2
		if P.card {
			l.line = csFaint
		} else {
			l.fill = P.fg
		}
	}
	return l
}

// ring: a point to take hold of
func (r *opRec) ring(x, y float64, hot bool, ground color.NRGBA) { r.ringOf(x, y, 1, hot, ground) }

func (r *opRec) ringOf(x, y, k float64, hot bool, ground color.NRGBA) {
	c, rad := csInk, 3.4*k
	if hot {
		c, rad = colInst, 4.2*k
	}
	r.disc(x, y, rad+0.7, c)
	r.disc(x, y, rad-0.65, ground)
}

// note: a playing note's dot
func (r *opRec) note(x, y, size float64) {
	r.disc(x, y, 5.9*size, alpha(cMod, 0.3))
	r.disc(x, y, 2.5*size, csInk)
}

func flat(pts [][2]float64) []float64 {
	out := make([]float64, 0, 2*len(pts))
	for _, p := range pts {
		out = append(out, p[0], p[1])
	}
	return out
}

// cardEnvelope: drawEnvelope in a card
func cardEnvelope(img *image.NRGBA, r *opRec, b image.Rectangle, e envShape, sc color.NRGBA) {
	P := palOf(e.Pal)
	if len(e.Segs) == 0 {
		return
	}
	e.Labels = e.Labels && !P.card // (a card's room is the curve's)
	x0, x1 := float64(b.Min.X)+4.5, float64(b.Max.X)-4.5
	top, base := float64(b.Min.Y)+5, float64(b.Max.Y)-4.6
	if e.Labels {
		base = float64(b.Max.Y - 20)
	}
	pts, k := envLayout(e, x0, x1, top, base)
	envGrips(img, e, pts, k, x0, x1, top, base)
	floor := base
	if e.Signed {
		floor = (top + base) / 2
	}
	L := lookOf(P, e.Known, sc)
	seg := func(i int, upto float64) [][2]float64 { // segment i-1 .. as far as upto
		a, z := pts[i-1], pts[i]
		n := 1
		if !(math.Abs(e.frac(i-1, 0.5)-0.5) < 1e-4 && math.Abs(e.frac(i-1, 0.25)-0.25) < 1e-4) {
			n = max(2, int(math.Ceil(math.Abs(z.X-a.X)*upto/3)))
		}
		out := make([][2]float64, 0, n+1)
		for j := 0; j <= n; j++ {
			t := upto * float64(j) / float64(n)
			out = append(out, [2]float64{a.X + (z.X-a.X)*t, a.Y + (z.Y-a.Y)*e.frac(i-1, t)})
		}
		return out
	}
	var all [][2]float64
	for i := 1; i < len(pts); i++ {
		s := seg(i, 1)
		if len(all) > 0 {
			s = s[1:]
		}
		all = append(all, s...)
	}
	r.area(flat(all), floor, alpha(L.fill, L.top), alpha(L.fill, L.top*0.1))
	if e.Signed {
		r.curve([]float64{x0, floor, x1, floor}, 0.9, csCardRng, 0, 0)
	}
	r.curve(flat(all), 1.6, L.line, L.glow, 0)
	if e.Hot >= 0 && e.Hot+1 < len(pts) { // the stage a finger is on
		r.curve(flat(seg(e.Hot+1, 1)), 2.4, colInst, 0, 0)
	}
	lv := e.Live
	if !e.Known || e.Still {
		lv = nil
	}
	lit := map[int]bool{}
	if lv != nil {
		dt := 0.0
		if lv.At > 0 {
			dt = math.Max(0, math.Min(0.25, (liveNow()-lv.At).Seconds()))
		}
		for n := len(lv.Voices) - 1; n >= 0; n-- {
			v := lv.Voices[n]
			q := envAt(v, dt, e)
			if q.Done || q.Seg < 0 || q.Seg+1 >= len(pts) {
				continue
			}
			lit[q.Seg] = true
			a, z := pts[q.Seg], pts[q.Seg+1]
			t := math.Max(0, math.Min(1, q.Prog))
			if n == 0 { // the newest note's way so far, lit
				var run [][2]float64
				for i := 1; i <= q.Seg; i++ {
					run = append(run, seg(i, 1)...)
				}
				run = append(run, seg(q.Seg+1, t)...)
				r.curve(flat(run), 1.9, cMod, 0.8, 0)
			}
			size := 0.75 + 0.25*v.Vel
			if n == 0 {
				size = 1
			}
			r.note(a.X+(z.X-a.X)*t, a.Y+(z.Y-a.Y)*e.frac(q.Seg, t), size)
		}
	}
	if e.Labels {
		envStageBar(img, e, pts, base, lit, sc, P)
	}
	if e.Known {
		small := math.Max(0.55, math.Min(1, float64(b.Dy())/58)) // (a small picture's points are small)
		// a ring where something is to be held (picgrab.go, envGrips): the release where it begins, its end only where
		// a knob sets its level
		own := func(k string) bool { return k != "" && !strings.HasPrefix(k, "#") }
		pl, corner := e.plateau(), e.Corner
		if pl >= 0 && corner-1 > pl && e.HotAt {
			corner--
		}
		for i := 1; i < len(pts); i++ {
			if s := e.Segs[i-1]; i < len(pts)-1 || pl < 0 && own(s.TimeKey) || len(s.Keys) > 1 && own(s.Keys[1]) {
				r.ringOf(pts[i].X, pts[i].Y, small, corner == i, P.ground)
			}
		}
	}
}

// cardFilter: drawFilter in a card
func cardFilter(img *image.NRGBA, r *opRec, b image.Rectangle, f filterShape, sc color.NRGBA) {
	P := palOf(f.Pal)
	known := f.Known
	if !known {
		f = filterShape{Cutoff: 0.6, Res: 0.35, HasRes: true, Kind: "lp", Poles: 2, Pal: f.Pal}
	}
	x0, x1 := float64(b.Min.X), float64(b.Max.X)
	top, base := float64(b.Min.Y)+3, float64(b.Max.Y)-1
	yOf := func(db float64) float64 {
		db = math.Max(fltDBBot, math.Min(fltDBTop, db))
		return top + (fltDBTop-db)/(fltDBTop-fltDBBot)*(base-top)
	}
	L := lookOf(P, known, sc)
	set := f
	if f.Moved {
		set.Cutoff = math.Max(0, math.Min(1, f.Set))
	}
	drawn := f.Kind != "?" && f.Kind != "off"
	px, py := x0+(x1-x0)*math.Max(0, math.Min(1, set.Cutoff)), (top+base)/2
	if drawn {
		py = yOf(filterDB(set, set.Cutoff))
	}
	if known {
		filterGrip(img, f, x0, x1, py, top, base)
		drawSpectrum(img, P, f.Spectrum, x0, x1, top, base)
	}
	if !drawn {
		zero := yOf(0)
		r.curve([]float64{x0, zero, x1, zero}, 1.6, csFaint, 0, 0)
	} else {
		shape := func(f filterShape) []float64 {
			var out []float64
			for x := x0; x <= x1; x += 2 {
				out = append(out, x, yOf(filterDB(f, (x-x0)/(x1-x0))))
			}
			return out
		}
		live := shape(f)
		r.area(live, base, alpha(L.fill, L.top), alpha(L.fill, L.top*0.1))
		if f.Moved {
			r.curve(shape(set), 1.1, alpha(colInst, 0.9), 0, 2.6)
		}
		hot := f.Touched == "resonance" || f.Touched == "type"
		r.curve(live, 1.7, L.line, L.glow, 0)
		if hot {
			r.curve(shape(set), 1.7, colInst, 0, 0)
		}
	}
	if known && (f.CutKey != "" || f.ResKey != "") {
		r.ring(px, py, f.Touched == "cutoff" || f.Touched == "resonance", P.ground)
	}
}

// cardLFO: drawLFO in a card
func cardLFO(img *image.NRGBA, r *opRec, b image.Rectangle, l lfoShape, sc color.NRGBA) {
	P := palOf(l.Pal)
	known := l.Known
	if !known {
		l = lfoShape{Wave: "sine", Rate: 0.25, Pal: l.Pal}
	}
	x0, x1 := float64(b.Min.X)+1, float64(b.Max.X)-1
	top, base := float64(b.Min.Y)+8, float64(b.Max.Y)-8
	mid, amp := (top+base)/2, (base-top)/2
	r.curve([]float64{x0, mid, x1, mid}, 0.9, csCardRng, 0, 0)
	if l.Wave == "" && len(l.Table) < 2 { // a wave Pung cannot read is its name
		r.caps((x0+x1)/2, mid-4, cutTo(strings.ToUpper(asciiOnly(l.WaveName)), x1-x0-8, func(s string) float64 { return capsW(s, 9) }), csDim, 9, 0)
		return
	}
	n := lfoCycles(l.Rate)
	if known {
		lfoGrip(img, l, n, x0, x1, mid, amp, base-top)
	}
	var pts []float64
	for x := x0; x <= x1; x++ {
		pts = append(pts, x, mid-l.at(n*math.Min((x-x0)/(x1-x0), 0.9999))*amp)
	}
	L := lookOf(P, known, sc)
	if l.Touched != "" {
		L.line = L.hot
	}
	r.area(pts, mid, alpha(L.fill, L.top*0.6), alpha(L.fill, L.top*0.06))
	r.curve(pts, 1.6, L.line, L.glow, 0)
	if known && l.RateKey+l.ShapeKey != "" {
		r.ring(x0+(x1-x0)/n, mid-l.at(0.9999)*amp, l.Touched != "", P.ground)
	}
	if lv := l.Live; lv != nil && known && lv.Phase >= 0 {
		at := math.Mod(lv.Phase, n) / n
		if at < 0 {
			at++
		}
		r.note(x0+(x1-x0)*at, mid-l.at(n*math.Min(at, 0.9999))*amp, 1)
	}
}
