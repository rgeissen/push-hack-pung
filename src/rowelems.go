package main

// rowelems.go: the row's elements in the strip look (site/docs/PANEL-STRIP.md, rule 5 and step 3).
//
// A control in the row of eight is drawn as what it is, from what Pung already
// knows of it (its paramMeta): an amount is a knob (as before), a value of two
// states a switch, a value with names a list, a small whole number a stepper
// (minus and plus), a value that cannot change a fact. On a Push all of them
// are turned by their encoder, as before; in a device's window a tap does what
// the element says: a switch turns over, a stepper's minus or plus takes one
// step, a list opens, as a strip of its own options over the panel, and a
// press on one chooses it. A drag on any of them still turns it as an encoder
// would. Only the strip look draws them; the Push's frames are not the
// window's, and its look stays as it was.

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
)

const (
	rowKnob = iota
	rowSwitch
	rowList
	rowStepper
	rowFact
)

// rowStepperMost: the most values a whole number has and still is a stepper (beyond: a knob)
const rowStepperMost = 7

// rowListMost: the most named values a list offers (beyond: a knob, the names read as it turns)
const rowListMost = 128

// rowKindOf: the element a control is in the row
func rowKindOf(m *paramMeta) int {
	if m == nil || m.ReadOnly {
		return rowFact
	}
	switch m.Type {
	case "string":
		return rowFact
	case "enum":
		if repeatsAName(m.Options) {
			return rowKnob // (options no name tells apart: Surge's key-track root names all 128 "C4")
		}
		switch n := len(m.Options); {
		case n <= 1:
			return rowFact
		case n == 2:
			return rowSwitch
		case n <= rowListMost:
			return rowList
		}
		return rowKnob
	case "bool":
		return rowSwitch
	case "int":
		span := m.Max - m.Min
		switch {
		case span <= 0:
			return rowFact
		case span == 1:
			return rowSwitch
		case len(m.Labels) > 0 && span+1 <= rowListMost:
			return rowList
		case len(m.Labels) == 0 && (m.Stepper || span+1 <= rowStepperMost) && m.Step <= 1:
			return rowStepper
		}
		return rowKnob
	case "float":
		if m.Max <= m.Min {
			return rowFact
		}
	}
	return rowKnob
}

// repeatsAName: two options of the same name
func repeatsAName(opts []string) bool {
	seen := make(map[string]bool, len(opts))
	for _, o := range opts {
		if seen[o] {
			return true
		}
		seen[o] = true
	}
	return false
}

// optionCount: how many values a switch or list has (0: not one)
func optionCount(m *paramMeta) int {
	switch {
	case m == nil:
		return 0
	case m.Type == "enum":
		return len(m.Options)
	case m.Type == "bool":
		return 2
	case m.Type == "int" && m.Max >= m.Min:
		return int(m.Max-m.Min) + 1
	}
	return 0
}

// optionName: the name of option i (what the module calls it, or its number)
func optionName(m *paramMeta, i int) string {
	if m.Type == "enum" && i >= 0 && i < len(m.Options) {
		return m.Options[i]
	}
	if m.Type == "bool" {
		return []string{"Off", "On"}[max(0, min(1, i))]
	}
	v := strconv.Itoa(int(m.Min) + i)
	s, unit := m.display(v, true)
	return strings.TrimSpace(s + " " + unit)
}

// optionOf: which option value v is (-1: none read)
func optionOf(m *paramMeta, v string, ok bool) int {
	if !ok {
		return -1
	}
	if m.Type == "enum" {
		i, ok := m.enumIndex(v)
		if !ok {
			return -1
		}
		return i
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil {
		if m.Type == "bool" && (v == "true" || v == "on" || v == "On") {
			return 1
		}
		return -1
	}
	return int(math.Round(f - m.Min))
}

// availMask: which of an enum's options the module offers now ('1' each; "" all). Caller holds u.mu.
func (u *surface) availMask(m *paramMeta) string {
	if m == nil || m.Type != "enum" || m.Avail == "" {
		return ""
	}
	if d, prefix := u.pungDevice(); d != nil {
		if mask, ok := d.s.Get(prefix + ":" + m.Avail); ok {
			return mask
		}
	}
	return ""
}

// optionOK: option i can be chosen now
func optionOK(mask string, i int) bool { return mask == "" || i >= len(mask) || mask[i] != '0' }

// setOption: key to its option i, written in the form the module answers in. Caller holds u.mu.
func (u *surface) setOption(p position, key string, m *paramMeta, i int) {
	n := optionCount(m)
	if n < 1 || i < 0 || i >= n || !optionOK(u.availMask(m), i) {
		return
	}
	cur := u.vals[u.valKey(p, key)]
	var nv string
	switch m.Type {
	case "enum":
		nv = m.fromNormAs(float64(i)/float64(max(1, n-1)), cur)
	case "bool":
		nv = []string{"0", "1"}[i]
	default:
		nv = strconv.Itoa(int(m.Min) + i)
	}
	if nv != cur {
		u.writeParam(p, key, m, nv)
		u.dirty.Store(true)
	}
}

// ---- drawn in the row --------------------------------------------------------------

// drawRowElement: the element of a control that is not a knob, in column col (the strip look; its name is drawn
// already). false: a knob, drawn as before. Caller holds u.mu.
func (u *surface) drawRowElement(img *image.NRGBA, col int, p position, m *paramMeta, key string, sc color.NRGBA) bool {
	kind := rowKindOf(m)
	if kind == rowKnob || m == nil || m.Type == "file" {
		return false
	}
	if col >= 0 && col < 8 {
		u.rowDrawn[col] = true
	}
	P := palOf(u.pal)
	cx := col*colW + colW/2
	v, ok := u.vals[u.valKey(p, key)]
	val, unit := m.display(v, ok)
	acc := P.accentOr(sc)
	value := func(s string, c color.NRGBA) { // the value on the row's line, as every control's
		s = strings.TrimSpace(s)
		t, sz := fitMono(s, colW-14)
		drawMono(img, cx, 127, t, c, sz, 0)
	}
	switch kind {
	case rowFact: // a value that does not change: said, nothing to take hold of
		s := strings.TrimSpace(val + " " + unit)
		t, sz := fitMono(s, colW-14)
		drawMono(img, cx, monoBaseline(knobCY, sz), t, P.fg, sz, 0)
	case rowSwitch:
		i := optionOf(m, v, ok)
		on := i == 1
		x0, y, w, h := float64(cx-21), float64(knobCY-11), 42.0, 22.0
		track := P.line
		if on {
			track = acc
		}
		r := h / 2
		disc(img, x0+r, y+r, r, track)
		disc(img, x0+w-r, y+r, r, track)
		rect(img, int(x0+r), int(y), int(w-2*r)+1, int(h), track)
		kx := x0 + r
		knob := P.dim
		if on {
			kx, knob = x0+w-r, P.fg
		}
		if i < 0 {
			kx, knob = x0+w/2, P.dim // (not read yet: neither)
		}
		disc(img, kx, y+r, r-3, knob)
		if ok {
			value(optionName(m, max(0, i)), P.fg)
		}
	case rowList:
		box := P.line
		if u.touched == col {
			box = sc
		}
		frameRect(img, cx-48, knobCY-14, 96, 28, box)
		t, sz := fitMono(val, 72)
		drawMono(img, cx-8, monoBaseline(knobCY, sz), t, P.fg, sz, 0)
		// the way to the list: a chevron at the box's end
		aaLine(img, float64(cx+32), float64(knobCY-3), float64(cx+37), float64(knobCY+2), 1.6, P.dim)
		aaLine(img, float64(cx+37), float64(knobCY+2), float64(cx+42), float64(knobCY-3), 1.6, P.dim)
		if n := optionCount(m); n > 1 && ok {
			value(strconv.Itoa(max(1, optionOf(m, v, ok)+1))+"/"+strconv.Itoa(n), P.dim)
		}
	case rowStepper:
		for _, s := range []int{-1, 1} { // minus and plus, each a square to tap
			bx := cx + s*40 - 13
			frameRect(img, bx, knobCY-13, 26, 26, P.line)
			aaLine(img, float64(bx+8), float64(knobCY), float64(bx+18), float64(knobCY), 1.8, P.fg)
			if s > 0 {
				aaLine(img, float64(bx+13), float64(knobCY-5), float64(bx+13), float64(knobCY+5), 1.8, P.fg)
			}
		}
		// where it stands in its range, between them
		f := m.frac(v)
		aaLine(img, float64(cx-20), float64(knobCY), float64(cx+20), float64(knobCY), 1, P.line)
		if ok {
			disc(img, float64(cx-20)+40*math.Max(0, math.Min(1, f)), float64(knobCY), 3.2, acc)
			value(strings.TrimSpace(val+" "+unit), P.fg)
		}
	}
	return true
}

// ---- a tap on a control in a window -------------------------------------------------

// cellTap: a tap (a press that did not move) on column col's control at x, y, in a window in the strip look: a
// switch turns over, a stepper's minus or plus steps, a list opens. Only where the element is to be seen: on a page
// Pung draws, a column it drew as one (not one a picture covers); on a front panel, its row of controls (the panel
// draws it in its own look, and Pung adds its list: PANEL-STRIP.md, rule 8). Caller holds u.mu. true: it did something.
func (u *surface) cellTap(col, x, y int) bool {
	if u.look != lookStrip || u.view != "chain" || u.assignActive() || u.pick != nil {
		return false
	}
	p, cm, b := u.currentBank()
	keys := u.encKeys(b)
	if cm == nil || b == nil || col < 0 || col >= len(keys) || keys[col] == "" {
		return false
	}
	key := keys[col]
	if cellKey(key) {
		return u.cellGo(key)
	}
	m := cm.Params[key]
	if m == nil || m.ReadOnly {
		return false
	}
	if h := u.handOf(); h != nil && u.handReaches(h, cm, key) {
		return false // (a source in the hand: turned, not tapped)
	}
	v, ok := u.vals[u.valKey(p, key)]
	panel := u.strip.panel // a front panel draws its own row: no minus and plus to find there
	if !u.strip.on || col >= 8 || m.Type == "file" {
		return false
	}
	switch rowKindOf(m) {
	case rowSwitch:
		i := optionOf(m, v, ok)
		if i < 0 {
			return false
		}
		u.setOption(p, key, m, 1-min(1, i))
		return true
	case rowList:
		if !ok {
			return false // no value read yet (an emulator waiting for its firmware): nothing to choose against
		}
		u.openPick(key)
		return true
	case rowStepper:
		if panel || !ok {
			return false
		}
		at, d := float64(x)-stripPad-float64(col)*stripCellW, 0
		switch {
		case at < rowInX+27:
			d = -1
		case at > stripCellW-6-27:
			d = 1
		}
		if d == 0 {
			return false
		}
		if nv, changed := m.step(v, d, false); changed {
			u.writeParam(p, key, m, nv)
			u.dirty.Store(true)
		}
		return true
	}
	return false
}

// ---- the list ------------------------------------------------------------------------

// rowPick: a list open over the panel: the control's options, the one it has
// marked, a press on another chooses it; the wheel or the arrow keys scroll;
// Escape, a press outside the options or on the close mark closes it
type rowPick struct {
	key    string
	scroll int               // the first row shown
	chips  []image.Rectangle // where each option was drawn this frame (empty: not shown)
	first  int               // the option of chips[0]
	close  image.Rectangle
	rows   int // rows of options in all
	shown  int // rows shown at once
	wheel  float64
	comps  bool            // the instrument's compartments, not a control's options (strip_row.go)
	box    image.Rectangle // the strip look's list: a press in it that is on no option leaves it open
}

const (
	pickTop   = 46 // the options' first row
	pickRowH  = 26
	pickChipH = 22
	pickGap   = 6
)

// openPick: the list of key's options, the row of the one it has in view. Caller holds u.mu.
func (u *surface) openPick(key string) {
	u.pick = &rowPick{key: key, scroll: -1}
	u.dirty.Store(true)
}

// closePick: the list closed. Caller holds u.mu.
func (u *surface) closePick() {
	if u.pick != nil {
		u.pick = nil
		u.dirty.Store(true)
	}
}

// pickLayout: the width of an option, and how many stand in a row
func pickLayout(m *paramMeta, n int) (w, per int) {
	w = 72
	for i := 0; i < n; i++ {
		w = max(w, nameWidth(optionName(m, i))+24)
	}
	w = min(w, scrW-24)
	per = max(1, (scrW-24+pickGap)/(w+pickGap))
	w = (scrW - 24 - (per-1)*pickGap) / per // the row's whole width, shared
	return w, per
}

// drawPick: the list over the panel, between the top bar and the tabs. Caller holds u.mu.
func (u *surface) drawPick(img *image.NRGBA) {
	pk := u.pick
	p, cm, _ := u.currentBank()
	if pk == nil || cm == nil || cm.Params[pk.key] == nil || u.view != "chain" {
		u.pick = nil
		return
	}
	m := cm.Params[pk.key]
	n := optionCount(m)
	cur := optionOf(m, u.vals[u.valKey(p, pk.key)], true)
	mask := u.availMask(m)
	w, per := pickLayout(m, n)
	// to the tabs on a page Pung draws; to the screen's foot on a front panel, whose own row of controls reaches it
	foot := botY
	if _, _, b := u.currentBank(); u.takeoverComp(p, b) != nil {
		foot = scrH
	}
	pk.rows = (n + per - 1) / per
	pk.shown = max(1, (foot-pickTop)/pickRowH)
	if pk.scroll < 0 { // opened: the row of the option it has in view
		pk.scroll = 0
		if cur >= 0 {
			pk.scroll = max(0, min(pk.rows-pk.shown, cur/per-pk.shown/2))
		}
	}
	pk.scroll = max(0, min(max(0, pk.rows-pk.shown), pk.scroll))
	strip := stripOf(img)
	rect(img, 0, topH, scrW, foot-topH, cPlate)
	name := m.Name
	if strip {
		drawName(img, 12, 40, nameFor(m, 600, u.sections()...), cFg, -1)
	} else {
		label(img, 12, 40, strings.ToUpper(asciiOnly(name)), cFg, -1)
	}
	if pk.rows > pk.shown {
		label(img, scrW-52, 40, strconv.Itoa(pk.scroll+1)+"-"+strconv.Itoa(min(pk.rows, pk.scroll+pk.shown))+"/"+strconv.Itoa(pk.rows), cTabDim, 1)
	}
	// the close mark
	pk.close = image.Rect(scrW-36, topH+4, scrW-8, topH+28)
	cxm, cym := float64(pk.close.Min.X+pk.close.Dx()/2), float64(pk.close.Min.Y+pk.close.Dy()/2)
	aaLine(img, cxm-6, cym-6, cxm+6, cym+6, 1.8, cFg)
	aaLine(img, cxm+6, cym-6, cxm-6, cym+6, 1.8, cFg)
	pk.chips, pk.first = pk.chips[:0], pk.scroll*per
	for i := pk.first; i < n && i < (pk.scroll+pk.shown)*per; i++ {
		r, c := (i/per)-pk.scroll, i%per
		x, y := 12+c*(w+pickGap), pickTop+r*pickRowH
		ok := optionOK(mask, i)
		tc := cFg
		switch {
		case i == cur: // the one it has: a plate and an underline in Pung's orange
			rect(img, x, y, w, pickChipH, color.NRGBA{48, 53, 60, 255})
			rect(img, x, y+pickChipH-2, w, 2, colInst)
		case ok:
			frameRect(img, x, y, w, pickChipH, cLine)
			tc = cTabDim
		default: // not offered now: said, not chosen
			tc = color.NRGBA{80, 84, 90, 255}
		}
		s := optionName(m, i)
		if strip {
			drawName(img, x+w/2, y+15, fitName(s, w-12), tc, 0)
		} else {
			label(img, x+w/2, y+15, fitLabel(strings.ToUpper(asciiOnly(s)), w-8), tc, 0)
		}
		pk.chips = append(pk.chips, image.Rect(x, y, x+w, y+pickChipH))
	}
}

// pickInput: what the pointer or a key did while the list is open (true: it was the list's). Caller holds u.mu.
func (u *surface) pickInput(ev winEvent, x, y int) bool {
	pk := u.pick
	if pk == nil {
		return false
	}
	switch ev.E {
	case "down":
		pt := image.Pt(x, y)
		if pt.In(pk.box) && !pt.In(pk.close) { // (between two options: the nearer one)
			on, near := pt, 7.0
			for _, r := range pk.chips {
				to := image.Pt(max(r.Min.X, min(r.Max.X-1, x)), max(r.Min.Y, min(r.Max.Y-1, y)))
				if d := math.Hypot(float64(to.X-x), float64(to.Y-y)); d < near {
					on, near = to, d
				}
			}
			if pt = on; near == 7 {
				return true
			}
		}
		for j, r := range pk.chips {
			if !pk.comps && pt.In(r) {
				p, cm, _ := u.currentBank()
				if cm != nil {
					if m := cm.Params[pk.key]; m != nil && optionOK(u.availMask(m), pk.first+j) {
						u.setOption(p, pk.key, m, pk.first+j)
						u.closePick()
					}
				}
				return true
			}
		}
		if pk.comps {
			for j, r := range pk.chips {
				if pt.In(r) {
					u.closePick()
					u.stripToComp(pk.first + j)
					return true
				}
			}
		}
		u.closePick() // the close mark, or anywhere off the options
		if u.look == lookStrip && float64(y) >= stripFootY {
			return false // (the foot is in view beside the list: its press is its own)
		}
		return true
	case "wheel":
		pk.wheel += ev.DY / winWheelPx / 2
		n, rest := whole(pk.wheel)
		pk.wheel = rest
		if n != 0 {
			pk.scroll += n
			u.dirty.Store(true)
		}
		return true
	case "key":
		if !ev.On {
			return true
		}
		switch ev.K {
		case "Escape", "Enter", "ArrowLeft":
			u.closePick()
		case "ArrowDown":
			pk.scroll++
			u.dirty.Store(true)
		case "ArrowUp":
			pk.scroll--
			u.dirty.Store(true)
		}
		return true
	case "move", "up", "leave":
		return true
	}
	return false
}

// pickPress: where a press does something while the list is open (the pointer's shape). Caller holds u.mu.
func (u *surface) pickPress() [][4]int {
	out := [][4]int{}
	if u.pick == nil {
		return out
	}
	for _, r := range u.pick.chips {
		out = append(out, [4]int{r.Min.X, r.Min.Y, r.Dx(), r.Dy()})
	}
	c := u.pick.close
	return append(out, [4]int{c.Min.X, c.Min.Y, c.Dx(), c.Dy()})
}
