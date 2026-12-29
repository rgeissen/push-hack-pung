package main

// strip_row.go: a strip's row of eight, its foot, the list over it and the value beside the finger (strip.go).

import (
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ---- the row -----------------------------------------------------------------------

const (
	rowNameY = 104.9 // a name's baseline
	rowCY    = 124.0 // the middle of the line under it
	rowInX   = 10.1  // a cell's way in
	rowKnobR = 14.35 // half a knob's room
)

// drawStripRow: the eight controls under the pictures, each drawn as what it is and taken hold of where it stands
func (u *surface) drawStripRow(r *opRec, p position, cm *compMeta, keys []string, set *overrideSet, comp *ovCompartment) {
	vals := u.ovValues(p, cm, keys)
	if comp != nil && comp.row != nil {
		vals = u.ovValues(p, cm, append(append([]string{}, keys...), comp.screenKeys()...))
		set.rowSays(comp, keys, vals)
	}
	for i := 0; i < 8 && i < len(keys); i++ {
		k := keys[i]
		if k == "" {
			continue
		}
		if cellKey(k) { // no parameter: a source to take in the hand, a way to a control (modhand.go)
			u.cellButton(r, i, k)
			continue
		}
		m := cm.Params[k]
		if m == nil {
			m = &paramMeta{Key: k, Name: k, Type: "string", ReadOnly: true}
		}
		u.stripCell(r, i, p, m, k, vals[k])
	}
}

// stripCell: one control: its name over its element and its value
func (u *surface) stripCell(r *opRec, i int, p position, m *paramMeta, key string, e ovValue) {
	s := &u.strip
	if e.Said == "-" { // a control its maker says does nothing now (a machine with six of the eight)
		return
	}
	x := stripPad + float64(i)*stripCellW
	hot := u.touched == i || u.ptrKey == key
	kind := rowKindOf(m)
	s.hit(x, stripRowY-1.5, stripCellW, stripFootY-stripRowY, "enc", i)
	hand := u.handOf()
	takes := hand != nil && func() bool { _, cm, _ := u.currentBank(); return cm != nil && u.handReaches(hand, cm, key) }()
	if hand != nil && !takes { // what the source in the hand cannot move steps back
		defer r.plate(x, stripRowY, stripCellW, stripRowH, stripCardR, alpha(csBot, 0.6), alpha(csBot, 0.6), csNone)
	}
	if u.seek == key && time.Since(u.seekAt) < 1600*time.Millisecond { // (the control "Go to" led to)
		r.plate(x, stripRowY, stripCellW, stripRowH, stripCardR, csNone, csNone, colInst)
		u.dirty.Store(true)
	}
	if hot && kind != rowFact {
		r.plate(x, stripRowY, stripCellW, stripRowH, stripCardR, csPlate, csPlate, alpha(colInst, 0.4))
	}
	name, ink := csInk2, csInk
	if hot {
		name, ink = csInk, csHot
	}
	room := stripCellW - rowInX - 4
	called := cutTo(e.Said, room, func(t string) float64 { return sansW(t, 9.7) })
	if called == "" {
		called = stripName(m, room, 9.7, u.stripSections()...)
	}
	r.sans(x+rowInX, rowNameY, called, name, 9.7, 600, -1)
	x0 := x + rowInX
	if takes {
		u.handCell(r, x, m, key, e, hand, hot)
		r.sans(x+rowInX, rowNameY, called, name, 9.7, 600, -1)
		return
	}
	if sc := u.scrubOf(); sc != nil && u.asg.m.route(sc.Src, key) != nil { // the source in the hand moves this one: it says how far
		u.handCell(r, x, m, key, e, sc, hot)
		r.sans(x+rowInX, rowNameY, called, name, 9.7, 600, -1)
		return
	}
	room = stripCellW - rowInX - 6
	text, unit := e.Display, e.Unit
	if !e.Known {
		text, unit = "--", ""
	}
	if m.Type == "file" {
		if t := strings.TrimSpace(text); t == "" || t == "NONE" {
			text = "No file"
		}
		s, sz := fitValueMono(text, room, 11.4)
		r.mono(x0, rowCY+sz*0.35, s, ink, sz, 500, -1)
		return
	}
	switch kind {
	case rowFact:
		v, sz := fitValueMono(strings.TrimSpace(text+" "+unit), room, 13.5)
		r.mono(x0, rowCY+sz*0.35, v, csDim, sz, 500, -1)
	case rowSwitch:
		at := optionOf(m, u.vals[u.valKey(p, key)], e.Known)
		on := at == 1
		bg, knob, kx := csOff, csDim, 2.5
		if on {
			bg, knob, kx, ink = colInst, csOnInst, 19.4, csInk
			if hot {
				bg = csHot
			}
		} else if !hot {
			ink = csDim
		}
		if at < 0 {
			kx = 11
		}
		r.plate(x0, rowCY-10.1, 37.1, 20.2, 10.1, bg, bg, csNone)
		r.plate(x0+kx, rowCY-7.6, 15.2, 15.2, 7.6, knob, knob, csNone)
		s.plus[i] = true
		if at >= 0 {
			v, sz := fitValueMono(optionName(m, at), room-37.1-8.4, 13.5)
			r.mono(x0+37.1+8.4, rowCY+sz*0.35, v, ink, sz, 500, -1)
		}
	case rowList:
		ring := csNone
		if u.pick != nil && u.pick.key == key {
			ring = colInst
		}
		r.plate(x0, rowCY-11.8, room, 23.6, 5.9, csPlate, csPlate, ring)
		if hot {
			r.plate(x0, rowCY-11.8, room, 23.6, 5.9, csOff, csOff, ring)
		}
		v, sz := fitValueMono(text, room-7.6-17, 11.6)
		r.mono(x0+7.6, rowCY+sz*0.35, v, ink, sz, 500, -1)
		cx := x0 + room - 10.5
		r.curve([]float64{cx - 3.4, rowCY - 1.7, cx, rowCY + 1.7, cx + 3.4, rowCY - 1.7}, 1.4, csDim, 0, 0)
	case rowStepper:
		n, at := optionCount(m), optionOf(m, u.vals[u.valKey(p, key)], e.Known)
		for _, d := range []int{-1, 1} {
			bx := x0
			if d > 0 {
				bx = x0 + room - 23.6
			}
			c := csInk
			if at < 0 || d < 0 && at <= 0 || d > 0 && at >= n-1 {
				c = csFaint
			}
			r.plate(bx, rowCY-11.8, 23.6, 23.6, 5.9, csPlate, csPlate, csNone)
			if hot {
				r.plate(bx, rowCY-11.8, 23.6, 23.6, 5.9, csOff, csOff, csNone)
			}
			mx := bx + 11.8
			r.curve([]float64{mx - 4.2, rowCY, mx + 4.2, rowCY}, 1.6, c, 0, 0)
			if d > 0 {
				r.curve([]float64{mx, rowCY - 4.2, mx, rowCY + 4.2}, 1.6, c, 0, 0)
			}
		}
		s.plus[i] = true
		t := strings.TrimSpace(text + " " + unit)
		v, sz := fitValueMono(t, room-2*23.6-6, 13.5)
		r.mono(x0+room/2, rowCY+sz*0.35, v, ink, sz, 500, 0)
	default:
		r.knob(x0+rowKnobR, rowCY, 1, m, e, hot)
		vx := x0 + 2*rowKnobR + 7.6
		u.stripValue(r, vx, rowCY, x+stripCellW-4-vx, text, unit, ink)
	}
}

// stripValue: a value with its unit, small, behind it, in the largest size both have room for
func (u *surface) stripValue(r *opRec, x, cy, w float64, text, unit string, ink color.NRGBA) {
	text = unPM(asciiOnly(strings.TrimSpace(text)))
	if unit == "" { // a module that answers its unit with the number ("2.50 s")
		text, unit = splitUnit(text)
	}
	size, us := 13.5, 8.44
	uw := func() float64 {
		if unit == "" {
			return 0
		}
		return 2.6 + monoW(unit, us, 0)
	}
	for _, sz := range []float64{13.5, 12, 10.6, 9.4} {
		size = sz
		if sz < 12 {
			us = 7.4
		}
		if monoW(text, size, 0)+uw() <= w {
			break
		}
	}
	if monoW(text, size, 0)+uw() > w {
		v, sz := fitValueMono(text, w-uw(), size)
		if v == "" {
			unit = ""
			v, sz = fitValueMono(text, w, size)
		}
		text, size = v, sz
	}
	vw := r.mono(x, cy+13.5*0.35, text, ink, size, 500, -1)
	if unit != "" && text != "" {
		r.mono(x+vw+2.6, cy+13.5*0.35, unit, csDim, us, 500, -1)
	}
}

// splitUnit: a number and what follows it ("2.50 s": "2.50", "s"); anything else whole
func splitUnit(s string) (string, string) {
	n, u, ok := strings.Cut(s, " ")
	if !ok || u == "" || len(u) > 7 || strings.ContainsAny(u, "0123456789+") {
		return s, ""
	}
	if _, err := strconv.ParseFloat(strings.TrimRight(n, "KkM"), 64); err != nil {
		return s, ""
	}
	return n, u
}

// fitValueMono: a value in the largest size that holds it in w (from size down to 9), a number shortened before it is
// cut, a word cut at the smallest
func fitValueMono(s string, w, size float64) (string, float64) {
	s = unPM(asciiOnly(strings.TrimSpace(s)))
	for _, k := range []float64{1, 0.88, 0.78, 0.7} {
		if sz := math.Max(8.8, size*k); monoW(s, sz, 0) <= w {
			return s, sz
		}
	}
	const sz = 8.8
	if _, err := strconv.ParseFloat(s, 64); err == nil {
		n := fitNumber(s, int(w*7/(sz*0.6)), nil)
		if n != "" && monoW(n, sz, 0) <= w {
			return n, sz
		}
		return "", sz
	}
	return cutTo(s, w, func(t string) float64 { return monoW(t, sz, 0) }), sz
}

// stripName: what a control is called in w at size: its whole name without the section's in front; else its short one;
// else the name's words shortened from the end; else cut (nameFor's rules, at the row's own size)
func stripName(m *paramMeta, w, size float64, sections ...string) string {
	width := func(s string) float64 { return sansW(s, size) }
	full := strings.TrimSpace(m.Name)
	if full == "" {
		full = m.Key
	}
	full = withoutSection(full, sections...)
	if width(full) <= w {
		return full
	}
	for _, s := range []string{m.pageName(), m.Short} {
		if s = strings.TrimSpace(s); s != "" && s != full && width(s) <= w {
			return s
		}
	}
	return cutTo(full, w, width)
}

// ---- the knob ----------------------------------------------------------------------

// knob: Pung's knob: its cap and tick, the arc where it is set in orange (from the middle where it swings about one),
// where the sound has it now in cyan, how far Pung's own modulation takes it in magenta. k: its size (1: the row's)
func (r *opRec) knob(cx, cy, k float64, m *paramMeta, e ovValue, hot bool) {
	const a0, sw = 0.75 * math.Pi, 1.5 * math.Pi
	at := func(f float64) float64 { return a0 + sw*math.Max(0, math.Min(1, f)) }
	R := 11.2 * k
	r.arc(cx, cy, R, a0, sw, 2.5*k, csTrack)
	r.plate(cx-7.8*k, cy-7.8*k, 15.6*k, 15.6*k, 7.8*k, hexc(0x24282d), hexc(0x15181b), csNone)
	if !e.Known {
		return
	}
	c := colInst
	if hot {
		c = csHot
	}
	f := math.Max(0, math.Min(1, e.Frac))
	from := 0.0
	if bipolar(m) {
		from = bipolarMid(m)
	}
	if lo, hi := math.Min(from, f), math.Max(from, f); hi-lo > 0.003 {
		r.arc(cx, cy, R, at(lo), sw*(hi-lo), 2.5*k, c)
	}
	if e.HasMod { // how far everything the instrument has takes it, and a tick for each voice that sounds
		lo, hi := at(e.ModLo), at(e.ModHi)
		r.arc(cx, cy, R+2.9*k, lo, hi-lo, 1.4*k, alpha(cMod, 0.85))
		for i, f := range []float64{e.ModLo, e.ModHi} { // (cut off at the end of its way: a stop)
			if i == 0 && f <= 0.001 || i == 1 && f >= 0.999 {
				a := at(f)
				r.curve([]float64{cx + math.Cos(a)*(R+1.3*k), cy + math.Sin(a)*(R+1.3*k), cx + math.Cos(a)*(R+4.8*k), cy + math.Sin(a)*(R+4.8*k)}, 1.3*k, cMod, 0, 0)
			}
		}
		for i := len(e.Voices) - 1; i >= 0; i-- {
			a, c := at(e.Voices[i]), alpha(csInk, 0.6)
			if i == 0 {
				c = csInk
			}
			r.curve([]float64{cx + math.Cos(a)*(R-1.9*k), cy + math.Sin(a)*(R-1.9*k), cx + math.Cos(a)*(R+3.4*k), cy + math.Sin(a)*(R+3.4*k)}, 1.2*k, c, 0, 0)
		}
	}
	if e.HasRange && e.RangeHi-e.RangeLo >= 0.004 {
		out := R + 2.9*k
		if e.HasMod { // (outside the instrument's own)
			out += 2.4 * k
		}
		r.arc(cx, cy, out, at(e.RangeLo), sw*(math.Min(1, e.RangeHi)-math.Max(0, e.RangeLo)), 1.25*k, cPMod)
	}
	moved := e.HasNow && math.Abs(e.Now-e.Frac) > 0.003 && len(e.Voices) == 0
	if moved {
		lo, hi := math.Min(f, e.Now), math.Max(f, e.Now)
		r.arc(cx, cy, R, at(lo), at(hi)-at(lo), 2.5*k, alpha(cMod, 0.45))
	}
	a := at(f)
	r.curve([]float64{cx + math.Cos(a)*2.6*k, cy + math.Sin(a)*2.6*k, cx + math.Cos(a)*6.5*k, cy + math.Sin(a)*6.5*k}, 1.6*k, csInk, 0, 0)
	if moved {
		a := at(e.Now)
		x, y := cx+math.Cos(a)*R, cy+math.Sin(a)*R
		r.disc(x, y, 3.5*k, csBot)
		r.disc(x, y, 2.6*k, cMod)
	}
}

// ---- the foot ----------------------------------------------------------------------

// stripMapMost: up to this many compartments the map is a dot each; more: small bars and a count
const stripMapMost = 12

// stripNameMost: the room every compartment's name has, whichever is shown
const stripNameMost = 84

func (r *opRec) chevron(cx, cy, d float64, c color.NRGBA) {
	r.curve([]float64{cx - 1.9*d, cy - 3.6, cx + 1.9*d, cy, cx - 1.9*d, cy + 3.6}, 1.4, c, 0, 0)
}

// drawStripFoot: the compartment's name with the way before and after it, the map of all of them, and the tabs
func (u *surface) drawStripFoot(r *opRec) {
	s := &u.strip
	const cy = 151.4
	n := len(s.comps)
	if n == 0 {
		return
	}
	shown := u.shownStrips()
	x := stripPad + 9.0
	name := asciiOnly(s.comps[s.comp].label)
	if n > 1 {
		r.chevron(x, cy, -1, csInk2)
		s.hit(0, stripFootY-1, x+11, scrH-stripFootY+1, "comp", -1)
		x += 13.5
	}
	name = cutTo(name, 170, func(t string) float64 { return sansW(t, 10.6) * 1.03 })
	w := r.sans(x, cy+3.7, name, csInk, 10.6, 700, -1)
	x0 := x
	// (the way on stands where it stood when the name changes: pressed again and again, it stays under the pointer. The
	// longest name says the place, up to stripNameMost: a longer one has its own)
	for _, c := range s.comps {
		w = math.Max(w, math.Min(stripNameMost, sansW(asciiOnly(c.label), 10.6)*1.03))
	}
	x += w + 6.5
	if n > 1 {
		if n <= stripMapMost {
			for i := range s.comps {
				px := x + 3 + float64(i)*10.2
				c := csFaint
				if i == s.comp {
					r.disc(px, cy, 2.6, colInst)
				} else if slices.Contains(shown, stripID(s.comps[i].id)) { // (shown in another strip)
					r.disc(px, cy, 2.5, csDim)
				} else {
					r.arc(px, cy, 2.1, 0, 2*math.Pi, 1, c)
				}
			}
			x += float64(n)*10.2 + 3
			s.hit(x0-3, stripFootY-1, x-x0, scrH-stripFootY+1, "name", 0)
			for i := range s.comps { // (each dot is its compartment)
				s.hit(x0+w+6.5-2+float64(i)*10.2, stripFootY-1, 10.2, scrH-stripFootY+1, "dot", i)
			}
		} else {
			for i := range s.comps {
				px, h, c := x+float64(i)*5.4, 5.2, hexc(0x3a4047)
				if i == s.comp {
					h, c = 10, colInst
				} else if slices.Contains(shown, stripID(s.comps[i].id)) {
					h, c = 7.6, csInk2
				}
				r.plate(px, cy-h/2, 3.4, h, 1.2, c, c, csNone)
			}
			x += float64(n)*5.4 + 5
			r.mono(x, cy+3.1, strconv.Itoa(s.comp+1)+"/"+strconv.Itoa(n), csDim, 8.4, 500, -1)
			x += monoW(strconv.Itoa(n)+"/"+strconv.Itoa(n), 8.4, 0) + 5
			s.hit(x0-3, stripFootY-1, x-x0, scrH-stripFootY+1, "name", 0)
		}
		x += 6
		r.chevron(x, cy, 1, csInk2)
		s.hit(x-9, stripFootY-1, 20, scrH-stripFootY+1, "comp", 1)
		x += 9
	}
	x += 8
	r.plate(x, cy-5, 0.9, 10, 0, csCardRng, csCardRng, csNone)
	x += 7
	u.stripTabRow(r, x, u.stripSound(r, cy)-2, cy)
}

// stripSound: at the foot's right the sound the device has, with the one before and after it: the way into the sounds.
// Where Panel | Sounds stands beside the window (an iPad, a page of strips) it is said there. Returns where it begins.
func (u *surface) stripSound(r *opRec, cy float64) float64 {
	right := scrW - stripPad
	u.tagR = [4]image.Rectangle{}
	if u.win == nil || u.only != "" || ssTouch() || !u.hasSounds() {
		return right
	}
	name := asciiOnly(u.soundTitle())
	name = strings.TrimSpace(strings.TrimPrefix(name, "*"))
	if name == "" {
		name = "Sounds"
	}
	name = fitSans(name, 150, 10.4)
	w := sansW(name, 10.4)
	x := right - 17 - w - 14 - 17
	r.plate(x, stripFootY+0.6, right-x, 16.2, 8.1, csPlate, csPlate, csNone)
	r.chevron(x+9.5, cy-1.7, -1, csInk2)
	r.disc(x+22, cy-1.7, 2.3, cMod)
	r.sans(x+28, cy+1.9, name, csInk, 10.4, 600, -1)
	r.chevron(right-9.5, cy-1.7, 1, csInk2)
	const y, h = 140, scrH - 140
	say := u.saveSays()
	sw := sansW("Save", 10.4) + 16 // (as wide whatever it says: UNDO stands where SAVE was)
	sx := x - 6 - sw
	r.plate(sx, stripFootY+0.6, sw, 16.2, 8.1, csPlate, csPlate, csNone)
	r.sans(sx+sw/2, cy+1.9, say, csInk, 10.4, 600, 0)
	u.tagR = [4]image.Rectangle{image.Rect(int(x)-2, y, int(x)+17, y+h), image.Rect(int(x)+17, y, int(right)-17, y+h), image.Rect(int(right)-17, y, scrW, y+h),
		image.Rect(int(sx)-2, y, int(x)-3, y+h)}
	return sx - 6
}

// partOf: a page's name without which of its element's pages it is ("OSC 1 1/2": "OSC 1")
func partOf(label string) string {
	k := strings.LastIndexByte(label, ' ')
	if k <= 0 {
		return label
	}
	a, b, ok := strings.Cut(label[k+1:], "/")
	n, err := strconv.Atoi(a)
	of, err2 := strconv.Atoi(b)
	if !ok || err != nil || err2 != nil || n < 1 || n > of {
		return label
	}
	return label[:k]
}

// pageOf: a page called label is another page of the element called head
func pageOf(label, head string) bool {
	if a, b := partOf(label), partOf(head); a != label && b != head {
		return strings.EqualFold(a, b)
	}
	rest, ok := strings.CutPrefix(strings.ToLower(label), strings.ToLower(head))
	if !ok || rest == "" || rest[0] != ' ' && rest[0] != ':' {
		return false
	}
	if _, err := strconv.Atoi(strings.TrimSpace(rest)); err == nil {
		return head[len(head)-1] >= '0' && head[len(head)-1] <= '9' // (LFO 1 2 is LFO 1's second page; Distortion 2 is another one)
	}
	return true
}

// tabGroups: the tabs as the row shows them. Where all of them fit, each is a name of its own. Where they do not, the pages of
// one element are one name: Filter 1 and Filter 1 +, Osc 1 and Osc 1 Table (the owner, 2026-12-27). A page belongs to the one
// whose name its own begins with (pageOf), or that the instrument calls by the same name.
func (s *stripUI) tabGroups(raw func(i int) string) [][]int {
	var out [][]int
	for i, t := range s.tabs {
		at := -1
		if t.seg == "" {
			for g, o := range out {
				head := s.tabs[o[0]]
				if head.seg != "" {
					continue
				}
				if !pageOf(t.label, head.label) && !(strings.EqualFold(raw(i), raw(o[0])) && raw(i) != "") {
					continue
				}
				if at < 0 || len(head.label) > len(s.tabs[out[at][0]].label) { // (the longest name that fits: Osc 1 before Osc)
					at = g
				}
			}
		}
		if at >= 0 {
			out[at] = append(out[at], i)
		} else {
			out = append(out, []int{i})
		}
	}
	return out
}

// stripTabRow: the compartment's segments and pages between x and x1. Where there are more than fit, the pages of one element
// stand under one name, and a press on it while it is shown goes to its next page, round to the first; where that is not
// enough either, the part that holds the one chosen, with the way to the rest
func (u *surface) stripTabRow(r *opRec, x, x1, cy float64) {
	s := &u.strip
	const size, pad = 8.86, 9.3
	capsOf := func(v string) float64 { return capsW(v, size) }
	name := func(i int) string { return cutTo(strings.ToUpper(asciiOnly(s.tabs[i].label)), 150, capsOf) }
	count := func(g []int, at int) string { return strconv.Itoa(at+1) + "/" + strconv.Itoa(len(g)) }
	groups := make([][]int, len(s.tabs))
	for i := range s.tabs {
		groups[i] = []int{i}
	}
	var names []string
	var ws []float64
	total, cur := 0.0, 0
	lay := func() {
		names, ws, total = make([]string, len(groups)), make([]float64, len(groups)), 0
		for k, g := range groups {
			names[k] = name(g[0])
			if len(g) > 1 {
				names[k] = cutTo(strings.ToUpper(asciiOnly(partOf(s.tabs[g[0]].label))), 150, capsOf)
			}
			ws[k] = capsW(names[k], size) + 2*pad
			if at := slices.Index(g, s.tab); at >= 0 {
				if cur = k; partOf(s.tabs[s.tab].label) == s.tabs[s.tab].label || len(g) == 1 { // (else the count says which)
					names[k] = name(s.tab)
				}
				ws[k] = capsW(names[k], size) + 2*pad
				if len(g) > 1 {
					ws[k] += 5 + monoW(count(g, at), 7.4, 0)
				}
			}
			total += ws[k] + 1.7
		}
	}
	lay()
	if total > x1-x {
		_, cm, _ := u.currentBank()
		groups = s.tabGroups(func(i int) string {
			if cm != nil && s.tabs[i].bank < len(cm.Banks) {
				return cm.Banks[s.tabs[i].bank].Name
			}
			return s.tabs[i].label
		})
		lay()
	}
	from, to := 0, len(groups)
	if total > x1-x {
		room := x1 - x - 2*20
		from = 0
		for i, sum := 0, 0.0; i < len(ws); i++ {
			if sum+ws[i] > room {
				if cur < i {
					to = i
					break
				}
				from, sum = i, 0
			}
			sum += ws[i] + 1.7
			to = i + 1
		}
		left, right := from > 0, to < len(groups)
		cl, cr := csFaint, csFaint
		if left {
			cl = csInk2
			s.hit(x-4, stripFootY-1, 20, scrH-stripFootY+1, "tab", groups[from-1][0])
		}
		if right {
			cr = csInk2
			s.hit(x1-18, stripFootY-1, 22, scrH-stripFootY+1, "tab", groups[to][0])
		}
		r.chevron(x+5, cy, -1, cl)
		r.chevron(x1-6, cy, 1, cr)
		x += 18
	}
	for k := from; k < to; k++ {
		g, press := groups[k], groups[k][0]
		ink := csDim
		if k == cur {
			ink = csInk
			r.plate(x, stripFootY, ws[k], scrH-stripFootY+6, 5, csTab, csTab, csNone)
			r.plate(x+6.7, scrH-2.7, ws[k]-13.4, 1.8, 0.9, colInst, colInst, csNone)
			at := slices.Index(g, s.tab)
			press = g[(at+1)%len(g)]
			if len(g) > 1 {
				r.mono(x+pad+capsW(names[k], size)+5, cy+3.1, count(g, at), csDim, 7.4, 500, -1)
			}
		}
		r.caps(x+pad, cy+3.1, names[k], ink, size, -1)
		s.hit(x, stripFootY-1, ws[k]+1.7, scrH-stripFootY+1, "tab", press)
		x += ws[k] + 1.7
	}
}

// ---- the value beside the finger -------------------------------------------------------

// stripReadout: while a point or a bar of a picture is held, its control's name and value stand over it on an orange
// plate, clear of the finger; a point of two controls says both, the one the way goes mostly along first
func (u *surface) stripReadout(r *opRec) {
	if u.ptrHeld == nil || u.view != "chain" {
		return
	}
	h := *u.ptrHeld
	at, ok := picGrip{}, false
	for _, g := range r.grips {
		if g.KX == h.KX && g.KY == h.KY && (!ok || g.Zone.Empty() && math.Hypot(g.X-u.ptrX, g.Y-u.ptrY) < math.Hypot(at.X-u.ptrX, at.Y-u.ptrY)) {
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
	var keys []string
	for _, k := range []string{u.ptrKey, h.KX, h.KY} {
		if k == "" || cm.Params[k] == nil || len(keys) > 0 && keys[0] == k || len(keys) > 1 && keys[1] == k {
			continue
		}
		keys = append(keys, k)
	}
	if len(keys) == 0 {
		return
	}
	vals := u.ovValues(p, cm, keys)
	hand := u.handOf()
	const size, pad = 9.0, 6.5
	names, texts, w := make([]string, len(keys)), make([]string, len(keys)), pad
	for i, k := range keys {
		names[i] = nameFor(cm.Params[k], 200, u.stripSections()...)
		texts[i] = unPM(asciiOnly(strings.TrimSpace(vals[k].Display + " " + vals[k].Unit)))
		if hand != nil && u.handReaches(hand, cm, k) {
			texts[i] = handText(u.asg.m.amount(hand.Src, k))
		}
		w += sansW(names[i], size) + 4.5 + monoW(texts[i], size, 0) + pad
		if i > 0 {
			w += 3
		}
	}
	x, y := at.X, at.Y
	if !at.Zone.Empty() { // a stretch: over where the finger is in it
		x, y = u.ptrX, float64(at.Zone.Min.Y)+14
		if float64(at.Zone.Dy()) < 30 {
			y = float64(at.Zone.Min.Y)
		}
	}
	const hh = 17.0
	bx := math.Max(4, math.Min(scrW-4-w, x-w/2))
	by := y - 13 - hh
	if by < 3 {
		by = y + 15
	}
	by = math.Min(stripFootY-hh, by)
	r.plate(bx-1.5, by-1.5, w+3, hh+3, 5.6, alpha(csGround, 0.75), alpha(csGround, 0.75), csNone)
	r.plate(bx, by, w, hh, 4.4, colInst, colInst, csNone)
	tx := bx + pad
	for i := range keys {
		if i > 0 { // the other control of the point: quieter
			r.plate(tx-pad/2, by+3.5, 0.9, hh-7, 0, alpha(csOnInst, 0.45), alpha(csOnInst, 0.45), csNone)
			tx += 3
		}
		tx += r.sans(tx, by+11.7, names[i], csOnInst, size, 600, -1) + 4.5
		tx += r.mono(tx, by+11.7, texts[i], csOnInst, size, 600, -1) + pad
	}
}

// ---- the list --------------------------------------------------------------------------

const (
	listTop  = 34.0 // the options' first row, where four rows of them are shown
	listGap  = 4.0
	listFoot = 137.0
	listX    = 14.0
	listRows = 4
	listMost = 40.0 // the tallest an option is
)

// listGrid: how a list's options stand: per in a row, rows of them shown, each w by h; need is the least width one has.
// Few options are large ones (a finger is wider than a name), many fill the room there is, and more than fit are scrolled.
func listGrid(n int, need float64) (per, rows int, w, h float64) {
	const room = scrW - 2*listX
	need = math.Min(need, room)
	most := max(1, int((room+listGap)/(need+listGap)))
	width := func(per int) float64 { return (room - float64(per-1)*listGap) / float64(per) }
	height := func(rows int) float64 {
		return math.Min(listMost, (listFoot-listTop-float64(rows-1)*listGap)/float64(rows))
	}
	best := 0.0
	per, rows = most, listRows
	for r := 1; r <= listRows; r++ {
		p := max(1, (n+r-1)/r)
		if p > most {
			continue
		}
		if at := math.Min(width(p)/3.4, height(r)); at > best {
			best, per, rows = at, p, r
		}
	}
	return per, rows, width(per), height(rows)
}

// drawStripList: a control's options (or the compartments) over the strip, above its foot: every one to be seen or a
// way of the wheel or a finger away, the one it has in orange. Caller holds u.mu.
func (u *surface) drawStripList(r *opRec) {
	pk := u.pick
	p, cm, _ := u.currentBank()
	if pk == nil || cm == nil || u.view != "chain" {
		u.pick = nil
		return
	}
	var names []string
	cur, mask, title := -1, "", ""
	if pk.comps {
		title, cur = "Compartments", u.strip.comp
		for _, c := range u.strip.comps {
			names = append(names, c.label)
		}
	} else {
		m := cm.Params[pk.key]
		if m == nil {
			u.pick = nil
			return
		}
		for i, n := 0, optionCount(m); i < n; i++ {
			names = append(names, optionName(m, i))
		}
		cur, mask, title = optionOf(m, u.vals[u.valKey(p, pk.key)], true), u.availMask(m), nameFor(m, 500, u.stripSections()...)
	}
	n := len(names)
	need := 86.0
	for _, s := range names {
		need = math.Max(need, sansW(s, 10.4)+26)
	}
	per, rows, w, h := listGrid(n, need)
	pk.rows, pk.shown = (n+per-1)/per, rows
	if pk.scroll < 0 {
		pk.scroll = 0
		if cur >= 0 {
			pk.scroll = cur/per - pk.shown/2
		}
	}
	pk.scroll = max(0, min(max(0, pk.rows-pk.shown), pk.scroll))
	// as tall as it needs, over the foot; the strip goes back behind it, and is seen above it
	size := 10.4
	if h >= 30 {
		size = 12
	}
	first := listFoot - float64(rows)*(h+listGap) + listGap
	top := math.Max(4, first-30)
	const x0 = listX
	r.plate(0, 0, scrW, stripFootY, 0, alpha(csGround, 0.62), alpha(csGround, 0.62), csNone)
	r.plate(4, top, scrW-8, listFoot+5-top, 8.5, csPlate, csCardOn, csCardRng)
	pk.box = image.Rect(4, int(top), scrW-4, int(listFoot+5))
	r.sans(x0+4, first-11.5, title, csInk, 11, 700, -1)
	if cur >= 0 {
		r.caps(scrW-42, first-12, strconv.Itoa(cur+1)+" of "+strconv.Itoa(n), csDim, 8.4, 1)
	}
	pk.close = image.Rect(scrW-44, int(first)-30, scrW-4, int(first)-1)
	r.curve([]float64{scrW - 26, first - 20, scrW - 18, first - 12}, 1.5, csInk2, 0, 0)
	r.curve([]float64{scrW - 18, first - 20, scrW - 26, first - 12}, 1.5, csInk2, 0, 0)
	pk.chips, pk.first = pk.chips[:0], pk.scroll*per
	for i := pk.first; i < n && i < (pk.scroll+pk.shown)*per; i++ {
		x, y := x0+float64(i%per)*(w+listGap), first+float64(i/per-pk.scroll)*(h+listGap)
		bg, ink := csCell, csInk
		switch {
		case i == cur:
			bg, ink = hexc(0x2b1b0c), csHot
		case !optionOK(mask, i):
			ink = csFaint
		}
		r.plate(x, y, w, h, 5, bg, bg, csNone)
		if i == cur {
			r.plate(x, y+4, 2.4, h-8, 1.2, colInst, colInst, csNone)
		}
		r.sans(x+10, y+h/2+size*0.355, cutTo(asciiOnly(names[i]), w-16, func(s string) float64 { return sansW(s, size) }), ink, size, 600, -1)
		pk.chips = append(pk.chips, image.Rect(int(x), int(y), int(x+w), int(y+h)))
	}
	if pk.rows > pk.shown { // where one is in it, at its edge
		h := listFoot - first
		bh := math.Max(12, h*float64(pk.shown)/float64(pk.rows))
		by := first + (h-bh)*float64(pk.scroll)/float64(max(1, pk.rows-pk.shown))
		r.plate(scrW-10.5, first, 2.4, h, 1.2, csOff, csOff, csNone)
		r.plate(scrW-10.5, by, 2.4, bh, 1.2, csDim, csDim, csNone)
	}
}
