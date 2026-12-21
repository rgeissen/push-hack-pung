package main

// modrange.go: now against set on the knob (site/docs/PANEL-STRIP.md, rule 6 and step 4).
//
// A value the sound moves shows where it is set and where it is now: the knob's
// own arc is where it is set, a cyan mark is where the module's modulation or
// Pung's has it this moment (modMark: live_mod, which Pung's own modulation
// joins, pungmod.go liveMod), and a magenta arc outside the knob is how far
// Pung's own modulation can take it from there: its routes' depths around the
// root, the way ASSIGN shows them. On a front panel's row (g.knobs) Pung adds
// the same two marks to the panel's own rings. Only the strip look draws the
// range and the panel's marks; the Push's frames stay as they were until the
// Push moves (step 10).

import (
	"image"
	"math"
)

// rangeOf: how far Pung's own modulation can take full key ("synth:cutoff") from a root at rootFrac, in parts of
// its range (ok false: no route on it). A route one way adds its depth to that side; both ways, to both.
func (pm *pungMod) rangeOf(fullKey string, rootFrac float64) (lo, hi float64, ok bool) {
	if pm == nil {
		return 0, 0, false
	}
	c := pm.conf.Load()
	if c == nil {
		return 0, 0, false
	}
	down, up := 0.0, 0.0
	for _, r := range c.Routes {
		if r.Key != fullKey || r.Amount == 0 {
			continue
		}
		ok = true
		a := r.Amount
		switch {
		case r.Bipolar:
			down, up = down+math.Abs(a), up+math.Abs(a)
		case a > 0:
			up += a
		default:
			down -= a
		}
	}
	if !ok {
		return 0, 0, false
	}
	clamp := func(f float64) float64 { return math.Max(0, math.Min(1, f)) }
	return clamp(rootFrac - down), clamp(rootFrac + up), true
}

// pmodRange: rangeOf for a key of the shown component. Caller holds u.mu.
func (u *surface) pmodRange(key string, rootFrac float64) (lo, hi float64, ok bool) {
	if u.win == nil && u.h == nil {
		return 0, 0, false // (a view with no host behind it: a test's, a picture's)
	}
	d, prefix := u.pungDevice()
	if d == nil || d.s == nil || prefix == "" {
		return 0, 0, false
	}
	return d.s.pm.Load().rangeOf(prefix+":"+key, rootFrac)
}

// withRanges: each numeric value Pung's own modulation reaches gets how far (v[key].range: lo, hi). Caller holds u.mu.
func (u *surface) withRanges(vals map[string]ovValue, cm *compMeta) {
	for k, e := range vals {
		m := cm.Params[k]
		if m == nil || m.Type == "enum" || m.Max <= m.Min || !e.Known {
			continue
		}
		if lo, hi, ok := u.pmodRange(k, e.Frac); ok {
			e.RangeLo, e.RangeHi, e.HasRange = lo, hi, true
			vals[k] = e
		}
	}
}

// modRangeMark: how far Pung's own modulation can take a knob, in magenta outside its ring (or beside a fader)
func modRangeMark(img *image.NRGBA, cx, cy int, lo, hi float64, P *palette) {
	lo, hi = math.Max(0, math.Min(1, lo)), math.Max(0, math.Min(1, hi))
	if hi-lo < 0.004 {
		return
	}
	c := P.mix(cPMod, 0.8)
	x, y := float64(cx), float64(cy)
	if P.knob == "fader" {
		top, bot := float64(cy-knobR+2), float64(cy+knobR-2)
		at := func(f float64) float64 { return bot - f*(bot-top) }
		rect(img, cx+25, int(at(hi)), 2, int(at(lo)-at(hi))+1, c)
		return
	}
	r := float64(knobR) + 10
	arc(img, x, y, r, gaugeA0+gaugeSW*lo, gaugeSW*(hi-lo), 2, c)
	for _, f := range []float64{lo, hi} { // its ends, as ticks across the arc
		a := gaugeA0 + gaugeSW*f
		aaLine(img, x+math.Cos(a)*(r-3), y+math.Sin(a)*(r-3), x+math.Cos(a)*(r+3), y+math.Sin(a)*(r+3), 1.6, c)
	}
}

// ringMarks: now and Pung's range on a front panel's ring (g.knobs: centre kx, ky, radius r, from 3/4 pi over
// 3/2 pi): the cyan arc from where it is set to where it is now and a mark there, the magenta range outside it
func ringMarks(img *image.NRGBA, kx, ky, r float64, e ovValue, P *palette) {
	const a0, sw = 0.75 * math.Pi, 1.5 * math.Pi
	clamp := func(f float64) float64 { return math.Max(0, math.Min(1, f)) }
	if e.HasRange && e.RangeHi-e.RangeLo >= 0.004 {
		lo, hi := clamp(e.RangeLo), clamp(e.RangeHi)
		arc(img, kx, ky, r+6, a0+sw*lo, sw*(hi-lo), 2, P.mix(cPMod, 0.8))
	}
	if e.HasNow {
		set, now := clamp(e.Frac), clamp(e.Now)
		if lo, hi := math.Min(set, now), math.Max(set, now); hi-lo > 0.004 {
			arc(img, kx, ky, r+3, a0+sw*lo, sw*(hi-lo), 2, P.mix(cMod, 0.55))
		}
		a := a0 + sw*now
		disc(img, kx+math.Cos(a)*r, ky+math.Sin(a)*r, 3.6, P.ground)
		disc(img, kx+math.Cos(a)*r, ky+math.Sin(a)*r, 2.6, cMod)
	}
}
