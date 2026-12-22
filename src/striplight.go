package main

// striplight.go: a strip on a light ground (site/docs/PANEL-STRIP.md, "In the light").
//
// Pung draws a strip once, in its dark colours. Where the page it stands in is light, the page turns the colours as it
// draws the steps (web/panel.js, "light"): Pung's own (the cards, the row of controls, the foot, the lists, the sounds)
// to the design system's light ones, and a maker's in a card or a band screen to the same hue at the lightness that has
// the same part on a light ground. So one frame serves both, at once, and no maker draws twice.
//
// What keeps its colours is said in the frame, between ["O", kind] and ["O", 0]:
//
//	ownAlways  a screen on a ground of its own, light or coloured (a silver 303, a red Nord): never turned
//	ownPlate   any other front panel: as its maker drew it, unless the player has it light too (the owner, 2026-12-22:
//	           "keep that optional ... with the mode itself": ios/shared/Rack/Appearance.swift)
//
// Whether a ground is its own is read from the picture, once. A maker who knows better says so: push.theme({light:
// "own"}): none of the instrument's screens is ever turned; ({light: "turn"}): all of them can be.

import (
	"image"
	"image/color"
	"math"
)

// ownColour: a ground of this colour is an instrument's own: not one of the dark ones a light page turns
func ownColour(c color.NRGBA) bool {
	l, ch := oklch(c)
	return l > 0.52 || l > 0.36 && ch > 0.07
}

// groundKind: what stands on a ground of this colour
func groundKind(c color.NRGBA) int {
	if ownColour(c) {
		return ownAlways
	}
	return ownNever
}

// oklch: a colour's lightness as the eye has it (0..1) and how much of a colour it is
func oklch(c color.NRGBA) (l, ch float64) {
	lin := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	r, g, b := lin(c.R), lin(c.G), lin(c.B)
	x := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	y := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	z := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	a := 1.9779984951*x - 2.428592205*y + 0.4505937099*z
	d := 0.0259040371*x + 0.7827717662*y - 0.808675766*z
	return 0.2104542553*x + 0.793617785*y - 0.0040720468*z, math.Hypot(a, d)
}

// ownPicture: a maker's picture stands on a ground of its own, light or coloured: much of it is, down to h, and so is
// what lies around its parts (its edges, and on a front panel the lines over and under its pictures). A dark plate with a
// wooden neck or bright windows on it has the first and not the second. Of the pack's 87 instruments' pictures the dark
// ones have 0.42 at most of the first and 0.29 of the second, never both; the others 0.46 and 0.32 at least. What is
// clear in it is under's.
func ownPicture(img *image.NRGBA, h int, under color.NRGBA) bool {
	b := img.Bounds()
	h = min(h, b.Dy())
	memo := map[uint32]bool{}
	is := func(x, y int) int {
		o := img.PixOffset(b.Min.X+x, b.Min.Y+y)
		c := color.NRGBA{img.Pix[o], img.Pix[o+1], img.Pix[o+2], 255}
		if img.Pix[o+3] < 128 {
			c = under
		}
		k := uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
		v, ok := memo[k]
		if !ok {
			v = ownColour(c)
			memo[k] = v
		}
		if v {
			return 1
		}
		return 0
	}
	own, all, edge, round := 0, 0, 0, 0
	for y := 0; y < h; y += 2 {
		for x := 0; x < b.Dx(); x += 4 {
			own, all = own+is(x, y), all+1
		}
		edge, round = edge+is(0, y)+is(b.Dx()-1, y), round+2
	}
	lines := []int{0, h - 1} // (a band screen: its edges)
	if h > 100 {             // a front panel: under its bar, over and under its row (docs/overrides.md)
		lines = []int{25, 26, 101, 102, 103, h - 2}
	}
	for x := 0; x < b.Dx(); x += 2 {
		for _, y := range lines {
			edge, round = edge+is(x, y), round+1
		}
	}
	return float64(own) > 0.38*float64(all) && float64(edge) > 0.2*float64(round)
}

// lightSaid: what its maker says of the instrument's screens on a light page ("": nothing). Caller holds s.mu.
func (s *overrideSet) lightSaid() string {
	v, _ := s.themeSpec["light"].(string)
	return v
}

// what of a frame keeps its colours on a light page
const (
	ownNever  = iota // turned
	ownAlways        // its ground is the instrument's own
	ownPlate         // a front panel on a dark ground: as the player has it
)

// ownKind: ownLook of a picture for a strip; elsewhere nothing is said of it
func (s *overrideSet) ownKind(strip bool, slot string, img *image.NRGBA, p placement) int {
	if !strip {
		return ownNever
	}
	return s.ownLook(slot, img, p)
}

// ownLook: what a picture is on a light page. A card is Pung's; a ground is read as the screen was drawn the first time
// (once for each, so that it does not change its mind with a value). Caller holds s.mu.
func (s *overrideSet) ownLook(slot string, img *image.NRGBA, p placement) int {
	said := s.lightSaid()
	switch {
	case p.card:
		return ownNever
	case said == "own":
		return ownAlways
	case said != "turn" && s.ownGround(slot, img, p):
		return ownAlways
	case p.full:
		return ownPlate
	}
	return ownNever
}

func (s *overrideSet) ownGround(slot string, img *image.NRGBA, p placement) bool {
	own, ok := s.ownAt[slot]
	if !ok {
		under, h := csGround, img.Bounds().Dy()
		if p.pal != nil {
			under = p.pal.ground
		}
		if p.full {
			h = int(math.Round(stripFootY))
		}
		own = ownPicture(img, h, under)
		if s.ownAt == nil {
			s.ownAt = map[string]bool{}
		}
		s.ownAt[slot] = own
	}
	return own
}

// ownFrame: a frame of a strip that Pung draws on the instrument (ASSIGN: over its front panel, or on its theme) goes as
// that goes. What it answers is called when the frame is drawn. Caller holds u.mu.
func (u *surface) ownFrame(img *image.NRGBA, p position, b *bank, sc color.NRGBA) func() {
	r := recOf(img)
	if r == nil || !r.strip || b == nil {
		return func() {}
	}
	set := u.ov.get(u.h.modulesDir, p.Module)
	kind := ownNever
	if th := set.theme(sc); th != nil && ownColour(th.ground) {
		kind = ownAlways
	} else if u.takeoverComp(p, b) != nil {
		kind = ownPlate
	}
	r.own(kind)
	return r.unown
}

// own: from here on the colours are of that kind, until unown. One may lie in another: the one that keeps more holds.
func (r *opRec) own(kind int) {
	was := r.ownNow()
	r.owns = append(r.owns, kind)
	r.ownStep(was)
}

func (r *opRec) unown() {
	was := r.ownNow()
	r.owns = r.owns[:len(r.owns)-1]
	r.ownStep(was)
}

func (r *opRec) ownNow() int {
	now := ownNever
	for _, k := range r.owns {
		if k == ownAlways || k == ownPlate && now == ownNever {
			now = k
		}
	}
	return now
}

// ownStep: said in the frame, where it is no longer what it was
func (r *opRec) ownStep(was int) {
	if now := r.ownNow(); now != was {
		r.open("O")
		r.i(now)
		r.close()
	}
}
