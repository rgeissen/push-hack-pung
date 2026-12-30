package main

// pushlook.go: the new look on the Push's own display (what a Push shows unless its player wants the earlier one: settings.go, OldPushLook).
//
// The look comes from the windows, the positions from the hardware (the owner, 2026-12-26: "of course the buttons and encoders need to
// line up - but I really like the new look & feel"). The display is eight columns wide, and each belongs to one encoder and to the
// buttons over and under it: what is turned or pressed stands in its column, and nothing here waits for a finger on the glass. So a
// list or a switch is its value over its places, not a thing to press.
//
//	the foot     the compartments, each over its lower button, or the panel's segments while SEGMENTS is on: the one shown white
//	             over a short line in Pung's orange, the rest quiet (never a filled block)
//	the picture  a front panel or a band its maker drew, as a window has it; Pung's own pictures over the encoders that shape them
//	the head     on the pages Pung draws: the way back over upper button 1, the page, sound, track and level, Sounds over upper 8;
//	             over a front panel for a moment, with Segments over upper 7
//
// The bar, the wheel and Page < >: "the bar" below. Everything else is moved through as in the Push's own look. The
// buttons' lights are white: bright what is shown, dim what can be pressed. Orange is the sound's: a control's arc, the level.
//
// A frame is recorded as a window's is (oprec.go) and drawn by striprast.go. What Pung shows elsewhere (the sound browser, files,
// ASSIGN) keeps its places, which were the Push's to begin with, in the new faces.

import (
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	hwFootY  = 142.0
	hwHeadH  = 20.0
	hwPicTop = 24 // Pung's own pictures, between the head and their controls' names
	hwPicBot = 101
	ledDim   = 124 // a button that can be pressed: white, low (ledChosen: the one shown)
)

var (
	hwGrey   = hexc(0x101010) // one even grey: the display has no shade between this and the next, and a slope would be a step
	hwHeadBg = hexc(0x080808)
	hwQuiet  = hexc(0x969da5)
	hwPal    = newCardPal(csBot, true)
)

// hwUI: what the view keeps for it (surface.hw). Under surface.mu.
type hwUI struct {
	opens bool // a device just loaded or selected: it opens with the first picture that has the display to itself (drawHW)
	on    bool
	ras   *stripRaster
	off   int            // the first compartment over the lower buttons, where there are more than eight
	in    string         // the compartment whose pages the bar shows: one level in (hwInPages)
	pg    int            // the first of its pages over the lower buttons
	pgs   string         // the page that row was last moved for
	as    bool           // a test's pictures: as if a device were behind the view
	at    string         // the one the row was last moved for: it follows the one shown until its player turns it
	mem   map[string]int // the page each compartment was left on, by device and compartment (hwPageOf)
	cut   int            // how a Max for Live device's picture fits over Live's track names (face.go, faceRows)
}

// ---- the bar ------------------------------------------------------------------------------

// The bar at the display's foot names one kind of thing: the instrument's compartments, or while SEGMENTS is on the panel's segments
// (segments.go, as in the Push's own look); an instrument of one compartment has its pages there. The jog wheel goes along what stands
// in it, the buttons under it open what they name, and Page < > turns the pages inside the compartment shown (approved by the owner,
// 2026-12-26, after a bar that mixed pages and segments: "compartments should be shown in the bar at the bottom and you should be able
// to switch them with turning the jog wheel").

// hwBar: the compartments, and the one shown; nil where the bar is not theirs. Caller holds u.mu.
func (u *surface) hwBar() ([]stripComp, int) {
	if !u.hw.on || !u.open || !u.liveActive() || u.assignActive() || u.segActive() {
		return nil, 0
	}
	p, cm, _ := u.currentBank()
	if cm == nil {
		return nil, 0
	}
	comps := stripComps(cm, p.Name)
	if len(comps) < 2 {
		return nil, 0
	}
	for i, c := range comps {
		if slices.Contains(c.banks, u.bank) {
			return comps, i
		}
	}
	return nil, 0
}

// One level in (the owner, 2026-12-26: "if we have pages like filters 1/2 i would like to use the jog dial press to enter into the pages and
// then use the jog dial to scroll between the pages, nudge left to go to the higher menu; the original jog dial press for sounds/presets is
// no longer valid then"): the wheel turns along the bar, pressed it goes in, nudged left it comes out. Presets are Sounds' button.

// hwInPages: the bar shows the pages of the compartment shown
func (u *surface) hwInPages(comps []stripComp, at int) bool {
	return comps != nil && u.hw.in != "" && u.hw.in == u.liveKey+"|"+comps[at].id && len(comps[at].banks) > 1
}

// hwEnter: the wheel pressed in an open device
func (u *surface) hwEnter() {
	comps, at := u.hwBar()
	switch {
	case u.shift && u.hasSounds(): // the presets without a button: in Control mode the buttons can be Live's (docs/PUNG-LIVE-WRAPPER.md)
		u.openSounds()
		return
	case comps == nil: // (a segment, modulation, an instrument whose pages are the bar already: there is nothing further in)
	case u.hwInPages(comps, at):
	case len(comps[at].banks) > 1:
		u.hw.in = u.liveKey + "|" + comps[at].id
		u.showRows()
	} // (one page: nothing further in, and nothing to say: the bar's name has no "1/2")
	u.dirty.Store(true)
}

// hwOut: the wheel nudged left: from a compartment's pages back to the compartments. false: it was not in them
func (u *surface) hwOut() bool {
	comps, at := u.hwBar()
	if !u.hwInPages(comps, at) {
		return false
	}
	u.hw.in = ""
	u.showRows()
	return true
}

// hwKeepPage: the page shown is the one its compartment opens on again (called before the page changes; the owner, 2026-12-28:
// back on Filter, the page it was left on, by the wheel and by its button). For as long as Pung runs.
func (u *surface) hwKeepPage() {
	p, cm, _ := u.currentBank()
	if !u.hw.on || cm == nil {
		return
	}
	for _, c := range stripComps(cm, p.Name) {
		if slices.Contains(c.banks, u.bank) {
			if u.hw.mem == nil {
				u.hw.mem = map[string]int{}
			}
			u.hw.mem[u.liveKey+"|"+c.id] = slices.Index(c.banks, u.bank)
			return
		}
	}
}

// hwPageOf: the page a compartment opens on: the one it was left on, else its first
func (u *surface) hwPageOf(c stripComp) int {
	if i := u.hw.mem[u.liveKey+"|"+c.id]; i < len(c.banks) {
		return c.banks[i]
	}
	return c.banks[0]
}

// hwPageSlots: which of the compartment's pages each lower button opens
func (u *surface) hwPageSlots(c stripComp) [8]int {
	if k := u.liveKey + "|" + strconv.Itoa(u.bank); k != u.hw.pgs {
		u.hw.pgs, u.hw.pg = k, rowShow(u.hw.pg, len(c.banks), slices.Index(c.banks, u.bank))
	}
	return rowSlots(u.hw.pg, len(c.banks))
}

// hwSlots: which compartment each lower button opens, with arrows where there are more (surface.go, rowSlots)
func (u *surface) hwSlots(comps []stripComp, at int) [8]int {
	if k := u.liveKey + "|" + strconv.Itoa(at); k != u.hw.at {
		u.hw.at, u.hw.off = k, rowShow(u.hw.off, len(comps), at)
	}
	return rowSlots(u.hw.off, len(comps))
}

// hwPress: lower button i. false: the bar is not the compartments'
func (u *surface) hwPress(i int) bool {
	comps, at := u.hwBar()
	if comps == nil {
		return false
	}
	if u.hwInPages(comps, at) {
		switch s := u.hwPageSlots(comps[at])[i]; {
		case s == slotLeft:
			u.hw.pg--
		case s == slotRight:
			u.hw.pg++
		case s >= 0:
			u.setBank(comps[at].banks[s])
		}
		u.dirty.Store(true)
		return true
	}
	switch s := u.hwSlots(comps, at)[i]; {
	case s == slotLeft:
		u.hw.off--
	case s == slotRight:
		u.hw.off++
	case s >= 0 && s < len(comps) && s != at:
		u.setBank(u.hwPageOf(comps[s]))
	}
	u.dirty.Store(true)
	return true
}

// hwJog: the wheel: the next thing in the bar, and it stops at both ends (the owner, 2026-12-26: "we should stop after the last compartment
// and also stop after the first compartment"; for an hour it went round). It never leaves the instrument: a nudge left does, or upper 1.
func (u *surface) hwJog(d int) bool {
	comps, at := u.hwBar()
	if u.face && u.hw.on && u.open {
		u.showRows() // (its bar is seen only while the wheel is turned: face.go)
	}
	switch {
	case !u.hw.on || !u.open || u.assignActive() || u.segActive():
		return false
	case comps == nil: // one compartment: its pages are the bar
		if _, cm, _ := u.currentBank(); cm == nil || u.bank+d < 0 || u.bank+d >= len(cm.Banks) {
			return true
		}
		u.setBank(u.bank + d)
	case u.hwInPages(comps, at):
		b := comps[at].banks
		if i := slices.Index(b, u.bank) + d; i >= 0 && i < len(b) {
			u.setBank(b[i])
		}
	case at+d >= 0 && at+d < len(comps):
		u.setBank(u.hwPageOf(comps[at+d]))
	}
	return true
}

// hwPage1: Page < or >: the page before or after in the compartment shown
func (u *surface) hwPage1(d int) bool {
	comps, at := u.hwBar()
	if comps == nil {
		return false
	}
	b := comps[at].banks
	if i := slices.Index(b, u.bank) + d; i >= 0 && i < len(b) {
		u.setBank(b[i])
	}
	return true
}

// plainPush: the tests of the Push's earlier look (it stays, and stays as it is) draw it without asking for it one by one
var plainPush bool

// hwSync: whether this Push draws the new look, read with every frame: the switch acts at once
func (u *surface) hwSync() {
	if (u.win != nil || u.sink != nil) && !u.face { // (a window is not a Push's display; a Max for Live device's face is: face.go)
		return
	}
	on := !plainPush && u.h != nil && u.h.settings != nil && !u.h.settings.get().OldPushLook
	if on != u.hw.on {
		u.hw = hwUI{on: on, mem: u.hw.mem, opens: u.hw.opens}
		u.rec, u.look, u.lastOps = on || u.face, "", nil
		if u.face {
			u.look = lookPush
		}
		if on {
			u.look = lookStrip
			u.hw.ras = newStripRaster()
		}
	}
}

// render: the view as it goes to the display or the window. Caller holds u.mu.
func (u *surface) render(peak float64) *image.NRGBA {
	u.hwSync()
	img := u.renderSteps(peak)
	u.hw.cut = u.faceCut()
	if !u.hw.on || u.lastOps == nil {
		return img
	}
	p := u.hw.ras.draw(u.lastOps, scrW, scrH)
	hwDisplay(p.Pix)
	return &image.NRGBA{Pix: p.Pix, Stride: p.Stride, Rect: p.Rect}
}

// hwDisplay: a frame as the display can show it. It has five bits of red and blue and six of green, so a dark grey rounded in each by
// itself turns blue, green and brown in bands (seen on the owner's Push, 2026-12-26): a near-grey is rounded as one, and stays grey.
func hwDisplay(pix []uint8) {
	for i := 0; i+3 < len(pix); i += 4 {
		r, g, b := pix[i], pix[i+1], pix[i+2]
		if hi, lo := max(r, g, b), min(r, g, b); hi < 96 && hi-lo <= 14 {
			l := (uint16(r) + uint16(g) + uint16(b)) * 31 / 3
			v := uint8((l + 127) / 255)
			v = v<<3 | v>>2
			pix[i], pix[i+1], pix[i+2] = v, v, v
		}
		pix[i+3] = 255 // (nothing is behind the display: what a frame leaves clear is black)
	}
}

// hwLights: the display buttons' lights (surface.go, paintLEDs), white: bright what is shown, dim what can be pressed
func (u *surface) hwLights(top, bot *[8]uint8) {
	quiet := func(row *[8]uint8) {
		for i, v := range row {
			if v != 0 && v != ledChosen {
				row[i] = ledDim
			}
		}
	}
	quiet(top)
	if !u.open {
		return // (the tracks are Live's, and keep their colours)
	}
	quiet(bot)
	switch {
	case u.assignActive():
		top[modButton], top[segmentsButton] = ledChosen, 0
	case u.hwCanMod():
		top[modButton] = ledDim
	}
	if comps, at := u.hwBar(); comps != nil {
		slots, on, n := u.hwSlots(comps, at), at, len(comps)
		if u.hwInPages(comps, at) {
			b := comps[at].banks
			slots, on, n = u.hwPageSlots(comps[at]), slices.Index(b, u.bank), len(b)
		}
		for i, s := range slots {
			switch {
			case s == on:
				bot[i] = ledChosen
			case s >= 0 && s < n || s == slotLeft || s == slotRight:
				bot[i] = ledDim
			default:
				bot[i] = 0
			}
		}
	}
}

// ---- segments and modulation -------------------------------------------------------------------

// In the Push's own look a nudge right goes one level deeper, whatever that is: a segment, or straight into ASSIGN where a compartment
// has none, and nothing said which ("if i nudge right on a topic that doesn't have segments I am ending up on the pung native view": the
// owner, 2026-12-26). Here the nudge is the segments', a compartment that has some says so in the bar (hwLine), and modulation has a
// button of its own, the same on every instrument and in every segment.

// modButton: the upper button that opens Pung's modulation and leaves it (6; Segments is 7, Sounds 8)
const modButton = 5

// hwNudge: the jog wheel nudged right in an open device: one level in. In a segment it is in already, and the wheel turned
// goes on to the next (it went there too until 2026-12-28: a gesture has one meaning)
func (u *surface) hwNudge() {
	switch {
	case u.assignActive():
	case u.segMode == segSegment && u.segActive():
	case u.segNext(): // into the first segment
	case u.inner:
	case u.wheelComp() != nil: // what this page's wheel walks (a module that names it)
		u.inner = true
		u.showRows()
	default:
		u.say("NO SEGMENTS HERE")
	}
}

// hwModulation: Modulation pressed: for the eight controls on the encoders, a page's or a segment's; pressed again, back to them
func (u *surface) hwModulation() {
	if u.assignActive() {
		u.assignLeave()
		return
	}
	if u.segMode == segSelect {
		u.leaveSegments()
	}
	if !u.assignEnter() {
		u.say("NOTHING TO MODULATE ON THIS PAGE")
	}
}

// hwCanMod: the encoders hold something of a Pung device's
func (u *surface) hwCanMod() bool {
	_, _, b := u.currentBank()
	d, _ := u.pungDevice()
	return (d != nil || u.hw.as) && b != nil && len(named(u.encKeys(b))) > 0
}

// hwHasSegs: a compartment's front panel has segments to go into
func (u *surface) hwHasSegs(module, id string) bool {
	set := u.ov.get(u.h.modulesDir, module)
	if set == nil || set.failed != "" || set.off {
		return false
	}
	c := set.compartment(id)
	return c != nil && c.takeover && len(c.segments) > 0
}

// hwLine: the short line under a name in the bar: whole, or in three pieces where the compartment has segments
func (r *opRec) hwLine(i int, base float64, c color.NRGBA, pieces bool) {
	x, y := (float64(i)+0.5)*colW-17, base+3.4
	if !pieces {
		r.plate(x, y, 34, 2, 1, c, c, csNone)
		return
	}
	for k := 0; k < 3; k++ {
		r.plate(x+float64(k)*13, y, 8, 2, 1, c, c, csNone)
	}
}

// ---- the frame ----------------------------------------------------------------------------

// drawHW: the open device's page, or the chain's. false: nothing of an instrument's to draw (the Push's own words then)
func (u *surface) drawHW(img *image.NRGBA, p position, cm *compMeta, b *bank, ls *liveSession, peak float64) bool {
	r := recOf(img)
	if r == nil || cm == nil || b == nil || len(b.Keys) == 0 || p.Kind == "other" || p.Kind == "add" || p.Module == "" {
		return false
	}
	// where the view is, for the words a control's name leaves out (stripSections)
	s := &u.strip
	s.comps, s.comp = stripComps(cm, p.Name), 0
	for i, c := range s.comps {
		if slices.Contains(c.banks, u.bank) {
			s.comp = i
		}
	}
	s.tabs, s.tab = []stripTab{{label: b.Name, bank: u.bank, keys: b.Keys}}, 0
	s.plus = [8]bool{}
	s.hits = s.hits[:0]
	set := u.ov.get(u.h.modulesDir, p.Module)
	works := set != nil && set.failed == "" && !set.off
	var comp *ovCompartment
	if works {
		comp = set.compartment(b.Compartment)
	}
	segc, seg := u.segSync()
	keys := b.Keys
	if seg != nil {
		keys = seg.keys
		s.tabs[0].label = seg.label
	}
	touched := ""
	if u.touched >= 0 && u.touched < len(keys) {
		touched = keys[u.touched]
	}
	accent := colInst // (Pung's own, on every instrument: the bar is Pung's, and an instrument's colours are its maker's drawings')
	u.hwGround(img)
	made := false // its maker's screen has the display to itself
	cards := works && u.hwCards(img, r, p, cm, comp, set, seg, touched, ls)
	made = cards
	if !cards && comp != nil && comp.takeover { // (on the track's level too: only the rows change, drawTakeover)
		made = u.drawTakeover(img, p, cm, b, colInst)
		works = works && set.failed == ""
	}
	if !made && works && comp != nil && !comp.takeover {
		if screen, _ := comp.pageScreen(b.Page); screen != nil {
			made = u.stripBand(img, r, p, cm, b, comp, set, touched, ls)
		}
	}
	if !made && works && (comp == nil || !comp.takeover) && len(set.place(b.Keys)) > 0 {
		made = u.stripWidgets(img, r, p, cm, b, set, touched, ls)
	}
	if !made {
		u.hwPage(img, r, p, cm, set, keys, touched, ls)
	} else if cards || comp == nil || !comp.takeover {
		vals := u.ovValues(p, cm, keys)
		if comp != nil && comp.row != nil {
			vals = u.ovValues(p, cm, append(append([]string{}, keys...), comp.screenKeys()...))
			set.rowSays(comp, keys, vals)
		}
		for i := 0; i < 8 && i < len(keys); i++ {
			if keys[i] != "" {
				u.hwSmall(r, i, p, hwMeta(cm, keys[i]), keys[i], vals[keys[i]])
			}
		}
	}
	if !u.liveDevOn() { // switched off in Live
		r.plate(0, 0, scrW, scrH, 0, alpha(csBot, 0.62), alpha(csBot, 0.62), csNone)
	}
	if u.hw.opens { // (a picture with the display to itself is the open device's: at the track's level the rows stand over its top for good)
		if u.hw.opens = false; made && !u.open {
			u.openDevice()
			u.dirty.Store(true) // (the buttons' lights and the encoders' names are the open device's from here)
		}
	}
	if u.open {
		if !made {
			u.hwHead(r, p, cm, peak, false)
		} else if segc == nil && time.Now().Before(u.rowsUntil) { // (never over the segments' own marks)
			u.hwHead(r, p, cm, peak, true) // (over a panel for a moment, as the rows always were: view.go)
		}
		u.hwSegments(r, segc, accent, cards)
		u.hwFoot(r, cm, segc, accent)
		return true
	}
	u.hwDevices(r, peak, p)
	u.hwTracks(r)
	return true
}

// hwCards: a compartment whose maker has it in cards (docs/overrides.md, "In a strip"): Pung's own drawing of it, as in the windows
// (strip.go): a card for each segment or page in Pung's colours, the one the encoders play lit. false: it is not one of those
func (u *surface) hwCards(img *image.NRGBA, r *opRec, p position, cm *compMeta, comp *ovCompartment, set *overrideSet, seg *ovSegment, touched string, ls *liveSession) bool {
	s := &u.strip
	if comp == nil || s.comp >= len(s.comps) {
		return false
	}
	tabs := u.stripTabs(p, cm, s.comps[s.comp])
	at, id := -1, ""
	if seg != nil {
		id = seg.id
	}
	for i, t := range tabs {
		if t.seg == id && (id != "" || t.bank == u.bank) {
			at = i
		}
	}
	if at < 0 && seg == nil { // a page a segment says all of (pageSeg): that one is lit
		b := &cm.Banks[u.bank]
		id = pageSeg(comp.segments, stripTab{label: b.Name, keys: b.Keys}, u.bank == s.comps[s.comp].banks[0])
		for i, t := range tabs {
			if id != "" && t.seg == id {
				at = i
			}
		}
	}
	if at < 0 || !comp.cards && (comp.takeover || tabs[at].seg != "" || len(tabs[at].cards) == 0) {
		return false
	}
	s.tabs, s.tab, s.some = tabs, at, !comp.cards
	u.stripCards(img, r, p, cm, set, touched, ls)
	u.segAt = map[string][4]int{} // where each segment is now, for SEGMENTS' rings
	for _, h := range s.hits {
		if h.kind == "tab" && h.i < len(tabs) && tabs[h.i].seg != "" {
			u.segAt[tabs[h.i].seg] = [4]int{int(h.x), int(h.y), int(h.w), int(h.h)}
		}
	}
	onPanel := slices.ContainsFunc(tabs, func(t stripTab) bool { return t.seg != "" })
	for _, c := range s.stripCardLine(onPanel) { // (a card that stands for several segments is each one's place)
		for _, i := range c.tabs {
			if _, ok := u.segAt[tabs[i].seg]; !ok && tabs[i].seg != "" {
				u.segAt[tabs[i].seg] = u.segAt[tabs[c.tab].seg]
			}
		}
	}
	return true
}

func hwMeta(cm *compMeta, k string) *paramMeta {
	if m := cm.Params[k]; m != nil {
		return m
	}
	return &paramMeta{Key: k, Name: k, Type: "string", ReadOnly: true}
}

// liveDevOn: the device shown is switched on in Live
func (u *surface) liveDevOn() bool {
	devs, sel := u.live.state().deviceRow()
	i := selectedDeviceIndex(devs, sel)
	return i < 0 || devs[i].Active
}

// hwName: a name over or under column i's button, in capitals; the one shown over its short line
func (r *opRec) hwName(i int, base float64, name string, on bool, ink, line color.NRGBA) {
	r.hwNameIn(i, base, name, on, ink, line, 0)
}

// hwNameIn: hwName with something of width beside behind it, the two centred together; the name's width
func (r *opRec) hwNameIn(i int, base float64, name string, on bool, ink, line color.NRGBA, beside float64) float64 {
	size := 11.0
	w := func(s string) float64 { return monoW(s, size, 0.04*size) }
	name = strings.ToUpper(asciiOnly(name))
	for size > 9.2 && w(name) > colW-8-beside { // (a long one smaller, before it is cut)
		size -= 0.6
	}
	name = cutTo(name, colW-8-beside, w)
	cx := (float64(i)+0.5)*colW - beside/2
	r.spy(cx, base, w(name), size, 0, name)
	r.say(cx, base, name, ink, size, 500, "m", 0.04*size, 0, w(name))
	if on {
		r.hwLine(i, base, line, false)
	}
	return w(name)
}

// hwFoot: the names over the lower buttons: the compartments (or an instrument's only one's pages), or while SEGMENTS is on the panel's
// segments: never two kinds together
func (u *surface) hwFoot(r *opRec, cm *compMeta, segc *ovCompartment, accent color.NRGBA) {
	r.plate(0, hwFootY, scrW, scrH-hwFootY, 0, hwHeadBg, hwHeadBg, csNone)
	name := func(i int, s string, on, segs bool) {
		ink := hwQuiet
		if on {
			ink = csInk
		}
		r.hwName(i, 154, s, on && !segs, ink, accent)
		switch {
		case segs && on:
			r.hwLine(i, 154, accent, true)
		case segs:
			r.hwLine(i, 154, csFaint2, true)
		}
	}
	p, _, _ := u.currentBank()
	if segc != nil {
		for i, g := range segc.segments {
			if i < 8 {
				name(i, g.label, i == u.segCur(segc), false)
			}
		}
		return
	}
	comps, at := u.hwBar()
	slots, n := [8]int{}, len(cm.Banks)
	if u.hwInPages(comps, at) {
		b := comps[at].banks
		for i, t := range u.hwPageSlots(comps[at]) {
			switch {
			case t == slotLeft:
				r.chevronSide((float64(i)+0.5)*colW, 150, -1)
			case t == slotRight:
				r.chevronSide((float64(i)+0.5)*colW, 150, 1)
			case t >= 0:
				on := b[t] == u.bank
				name(i, cm.Banks[b[t]].Name, on, on && u.hwHasSegs(p.Module, comps[at].id))
			}
		}
		return
	}
	if comps != nil {
		slots, n = u.hwSlots(comps, at), len(comps)
	} else {
		slots = u.pageSlots()
	}
	for i, t := range slots {
		switch {
		case t == slotLeft:
			r.chevronSide((float64(i)+0.5)*colW, 150, -1)
		case t == slotRight:
			r.chevronSide((float64(i)+0.5)*colW, 150, 1)
		case t < 0 || t >= n:
		case comps == nil:
			on := t == u.bank // (one compartment: its pages are all the panel's, and the one shown says it)
			name(i, cm.Banks[t].Name, on, on && u.hwHasSegs(p.Module, cm.Banks[t].Compartment))
		case t == at && len(comps[t].banks) > 1: // which of its pages: Page < > turns them
			count := strconv.Itoa(slices.Index(comps[t].banks, u.bank)+1) + "/" + strconv.Itoa(len(comps[t].banks))
			cw := monoW(count, 9.4, 0)
			w := r.hwNameIn(i, 154, comps[t].label, false, csInk, accent, cw+6)
			r.hwLine(i, 154, accent, u.hwHasSegs(p.Module, comps[t].id))
			r.mono((float64(i)+0.5)*colW+w/2+6-(cw+6)/2, 153.8, count, csDim, 9.4, 500, -1)
		default:
			name(i, comps[t].label, t == at, u.hwHasSegs(p.Module, comps[t].id))
		}
	}
}

// hwSegments: while one is being chosen every segment in a ring, with its button's number; the one played under a line in the
// Pung's orange
func (u *surface) hwSegments(r *opRec, c *ovCompartment, accent color.NRGBA, cards bool) {
	if c == nil {
		return
	}
	cur := u.segCur(c)
	for i, g := range c.segments {
		q := u.segRect(g)
		x, y := math.Max(1, float64(q[0])), math.Max(1, float64(q[1]))
		w, h := math.Min(float64(q[2]), scrW-1-x), float64(q[3])
		if w <= 4 || h <= 4 {
			continue
		}
		switch {
		case u.segMode == segSelect:
			r.plate(x, y, w, h, 5, csNone, csNone, alpha(csGround, 0.8))
			r.plate(x+0.8, y+0.8, w-1.6, h-1.6, 4.4, csNone, csNone, csInk2)
			label := cutTo(strconv.Itoa(i+1)+" "+strings.ToUpper(asciiOnly(g.label)), w-10, func(s string) float64 { return monoW(s, 10, 0) })
			if label != "" {
				r.plate(x+1.6, y+1.6, math.Min(w-3.2, monoW(label, 10, 0)+9), 14, 3.6, csPlate, csPlate, csNone)
				r.mono(x+6, y+12.2, label, csInk, 10, 500, -1)
			}
		case i == cur && !cards: // (a card is lit itself)
			ly := y - 3
			if ly < 1 {
				ly = y
			}
			r.plate(x, ly-0.6, w, 3.4, 1.7, alpha(csGround, 0.7), alpha(csGround, 0.7), csNone)
			r.plate(x, ly, w, 2.2, 1.1, accent, accent, csNone)
		}
	}
}

// hwNameSans: a word of the head over its button, lined while what it opens is on
func (r *opRec) hwNameSans(i int, base float64, s string, on bool, ink color.NRGBA) {
	cx := (float64(i) + 0.5) * colW
	r.sans(cx, base, s, ink, 12, 700, 0)
	if on {
		r.plate(cx-17, 17, 34, 2, 1, csInk, csInk, csNone)
	}
}

// hwHead: the way back, where one is, SEGMENTS and SOUNDS; over a panel (over) for a moment
func (u *surface) hwHead(r *opRec, p position, cm *compMeta, peak float64, over bool) {
	const base, size = 14.2, 12.0
	r.plate(0, 0, scrW, hwHeadH, 0, hwHeadBg, hwHeadBg, csNone)
	if over {
		r.plate(0, hwHeadH, scrW, 1, 0, csEdge, csEdge, csNone)
	}
	r.curve([]float64{15, 6.6, 11.4, 10.2, 15, 13.8}, 1.6, csInk, 0, 0)
	fit := func(s string, w float64) string {
		return cutTo(asciiOnly(s), w, func(t string) float64 { return sansW(t, size) })
	}
	x := 22 + r.sans(22, base, fit(p.Name, 200), csInk, size, 700, -1) + 22
	x = math.Max(x, 2*colW+12)
	right := float64(scrW - 12)
	if u.hasSounds() || u.hw.as {
		r.sans((soundsButton+0.5)*colW, base, "Sounds", csInk, size, 700, 0)
		right = soundsButton*colW - 12
	}
	if u.segPanel() != nil { // (a front panel with segments: they open here, and the light says whether they are on)
		on := u.segMode != ""
		ink := csInk
		r.hwNameSans(segmentsButton, base, "Segments", on, ink)
	}
	if u.hwCanMod() {
		r.hwNameSans(modButton, base, "Modulation", false, csInk)
	}
	right = math.Min(right, modButton*colW-12)
	if set := u.ov.get(u.h.modulesDir, p.Module); set != nil && set.failed != "" {
		right -= r.sans(right, base, "Its screens are off", cWarn, size, 600, 1) + 16
	}
	right -= 70 // the level: ten steps
	lit := int(math.Round(dbFrac(peak) * 10))
	for i := 0; i < 10; i++ {
		c := csTrack
		if i < lit {
			c = colInst
		}
		r.plate(right+float64(i)*7, 6, 5, 8, 1, c, c, csNone)
	}
	right -= 16
	if u.bank < len(cm.Banks) { // where: the compartment, and which page of it
		b := &cm.Banks[u.bank]
		where, pages := b.CompLabel, 0
		if s := &u.strip; s.comp < len(s.comps) {
			pages = len(s.comps[s.comp].banks)
			if len(s.comps) > 1 {
				where = s.comps[s.comp].label
			} else {
				where = ""
			}
		}
		if where != "" {
			x += r.sans(x, base, fit(where, 180), csInk, size, 700, -1) + 8
		}
		if (pages > 1 || where == "") && !strings.EqualFold(b.Name, where) {
			x += r.sans(x, base, fit(b.Name, 150), csInk2, size, 600, -1) + 8
		}
		if pages > 1 {
			at := slices.Index(u.strip.comps[u.strip.comp].banks, u.bank) + 1
			x += r.mono(x, base, strconv.Itoa(at)+"/"+strconv.Itoa(pages), csDim, 10, 500, -1) + 10
		}
		x += 8
	}
	track, _ := u.live.state().trackHeader()
	for _, t := range []struct {
		s string
		c color.NRGBA
	}{{track, csDim}, {u.soundTitle(), csInk2}} { // from the right
		if room := right - x; t.s != "" && room > 40 {
			t.s = fit(t.s, math.Min(room, 210))
			right -= r.sans(right, base, t.s, t.c, size, 600, 1) + 18
		}
	}
}

// hwDevices: the track's devices over the upper buttons
func (u *surface) hwDevices(r *opRec, peak float64, p position) {
	r.plate(0, 0, scrW, hwHeadH+1, 0, hwHeadBg, hwHeadBg, csNone)
	devs, sel := u.live.state().deviceRow()
	for i, s := range u.deviceSlots() {
		cx := (float64(i) + 0.5) * colW
		switch {
		case s == slotLeft:
			r.chevronSide(cx, 10, -1)
		case s == slotRight:
			r.chevronSide(cx, 10, 1)
		case s < 0:
			continue
		case s == len(devs):
			r.curve([]float64{cx - 5, 10, cx + 5, 10}, 1.6, hwQuiet, 0, 0)
			r.curve([]float64{cx, 5, cx, 15}, 1.6, hwQuiet, 0, 0)
		default:
			ink := hwQuiet
			if devs[s].I == sel {
				ink = csInk
			}
			if !devs[s].Active {
				ink = csFaint
			}
			r.hwName(i, 13, devs[s].Name, devs[s].I == sel, ink, csInk)
		}
		if s == u.focus && (s == len(devs) || devs[s].I != sel) { // under the jog wheel
			r.plate(float64(i*colW)+4, 1.5, colW-8, 17.5, 5, csNone, csNone, csDim)
		}
	}
}

func (r *opRec) chevronSide(cx, cy float64, d float64) {
	r.curve([]float64{cx - 2*d, cy - 4, cx + 2*d, cy, cx - 2*d, cy + 4}, 1.6, hwQuiet, 0, 0)
}

// hwTracks: Live's tracks over the lower buttons, each over a line in its own colour
func (u *surface) hwTracks(r *opRec) {
	r.plate(0, hwFootY, scrW, scrH-hwFootY, 0, hwHeadBg, hwHeadBg, csNone)
	page, first, sel := u.trackPage()
	tracks, _ := u.live.state().trackRow()
	for i, t := range page {
		c := hexc(uint32(t.Color) & 0xffffff)
		if t.Color == 0 {
			c = csDim
		}
		ink := hwQuiet
		if first+i == sel {
			ink = csInk
		}
		r.hwName(i, 154, t.Name, false, ink, c)
		w := 34.0
		if first+i == sel {
			w = colW - 16
		}
		r.plate((float64(i)+0.5)*colW-w/2, 157.4, w, 2, 1, c, c, csNone)
	}
	if first > 0 {
		r.chevronSide(5, 150, -1)
	}
	if first+8 < len(tracks) {
		r.chevronSide(scrW-5, 150, 1)
	}
}

// ---- the controls ---------------------------------------------------------------------------

// hwPage: a page Pung draws: each control large in its column; what Pung knows together (an envelope, a filter, an LFO) as its
// picture over the encoders that shape it
func (u *surface) hwPage(img *image.NRGBA, r *opRec, p position, cm *compMeta, set *overrideSet, keys []string, touched string, ls *liveSession) {
	vals := u.ovValues(p, cm, keys)
	var under [8]bool
	for _, g := range pictureGroups(keys) {
		key := "push/" + p.Module + "/hw/" + strconv.Itoa(u.bank) + "/" + g.kind + "/" + strconv.Itoa(g.start)
		if g.kind == "lfo" {
			g = withLFOExtras(g, cm)
		}
		g.fx = p.Kind == "fx"
		if ls != nil {
			u.liveDrew = true
		}
		gv := u.ovValues(p, cm, g.keyList())
		if g.kind == "env" && ls != nil {
			g.secs = set.envSecs(g.keys, gv, func(k string) (ovValue, bool) {
				v := u.ovValues(p, cm, []string{k})[k]
				return v, v.Known
			})
		}
		box := image.Rect(g.start*colW+12, hwPicTop, g.end*colW-12, hwPicBot)
		if g.kind == "mix" {
			u.stripMix(img, r, box, g, cm, gv, touched)
		} else {
			drawPictureThemed(img, box, g, gv, touched, colInst, ls, u.liveOut, key, hwPal)
		}
		for c := g.start; c < g.end && c < 8; c++ {
			under[c] = true
		}
	}
	for i := 0; i < 8 && i < len(keys); i++ {
		k := keys[i]
		if k == "" {
			continue
		}
		m := hwMeta(cm, k)
		if under[i] {
			u.hwUnder(r, i, m, vals[k])
		} else {
			u.hwCell(img, r, i, p, cm, m, k, vals[k], keys)
		}
	}
}

// hwText: a control's name and value as they are written
func (u *surface) hwText(m *paramMeta, e ovValue, room, size float64) (name string, nsz float64, text, unit string) {
	whole := strings.TrimSpace(asciiOnly(e.Said))
	if whole == "" {
		whole = stripName(m, math.MaxInt32, size, u.stripSections()...)
	}
	for nsz = size; nsz > 9.6 && sansW(whole, nsz) > room; { // (a long name whole and a little smaller, before a short one or a cut)
		nsz -= 0.4
	}
	if name = whole; sansW(whole, nsz) > room {
		if nsz = size; e.Said != "" {
			name = fitSans(whole, room, size)
		} else {
			name = stripName(m, room, size, u.stripSections()...)
		}
	}
	text, unit = e.Display, e.Unit
	if !e.Known {
		text, unit = "--", ""
	}
	if m.Type == "file" && strings.TrimSpace(text) == "" {
		text = "No file"
	}
	return name, nsz, text, unit
}

func (u *surface) hwInk(i int) (name, value color.NRGBA) {
	if u.touched == i {
		return csInk, csHot
	}
	return csLabel, csInk
}

// hwValue: a value and its unit, centred on cx, in the largest size they have room for
func (r *opRec) hwValue(cx, base, room float64, text, unit string, size float64, ink color.NRGBA) {
	text = unPM(asciiOnly(strings.TrimSpace(text)))
	if unit == "" {
		text, unit = splitUnit(text)
	}
	us, uw := math.Max(9, size*0.66), 0.0
	if unit != "" {
		uw = 3 + monoW(unit, us, 0)
	}
	v, sz := fitValueMono(text, room-uw, size)
	if v != text && uw > 0 { // the value before its unit
		unit, uw = "", 0
		v, sz = fitValueMono(text, room, size)
	}
	w := monoW(v, sz, 0)
	x := cx - (w+uw)/2
	r.mono(x, base, v, ink, sz, 500, -1)
	if unit != "" && v != "" {
		r.mono(x+w+3, base, unit, csDim, us, 500, -1)
	}
}

// hwUnder: a control under a picture that shows it: its name and its value
func (u *surface) hwUnder(r *opRec, i int, m *paramMeta, e ovValue) {
	cx := (float64(i) + 0.5) * colW
	nc, vc := u.hwInk(i)
	name, nsz, text, unit := u.hwText(m, e, colW-12, 12)
	r.sans(cx, 116, name, nc, nsz, 600, 0)
	r.hwValue(cx, 134, colW-14, text, unit, 15, vc)
	r.hwMoving(cx-34, 138.4, 68, e)
}

// hwMoving: under a value that has no knob to show it: how far Pung's modulation takes it (magenta) and where it is now (cyan)
func (r *opRec) hwMoving(x, y, w float64, e ovValue) {
	in := func(f float64) float64 { return x + w*math.Max(0, math.Min(1, f)) }
	wide, moved := e.HasRange && e.RangeHi-e.RangeLo >= 0.004, e.HasNow && math.Abs(e.Now-e.Frac) > 0.003
	if !e.Known || !wide && !moved {
		return
	}
	r.plate(x, y, w, 1.6, 0.8, csTrack, csTrack, csNone)
	if wide {
		a, b := in(e.RangeLo), in(e.RangeHi)
		r.plate(a, y, math.Max(2, b-a), 1.6, 0.8, cPMod, cPMod, csNone)
	}
	r.plate(in(e.Frac)-0.8, y-1.4, 1.6, 4.2, 0.8, colInst, colInst, csNone)
	if e.HasNow {
		r.disc(in(e.Now), y+0.8, 2.3, cMod)
	}
}

// hwCell: a control on its own
func (u *surface) hwCell(img *image.NRGBA, r *opRec, i int, p position, cm *compMeta, m *paramMeta, key string, e ovValue, keys []string) {
	if e.Said == "-" {
		return
	}
	if cellKey(key) {
		u.hwTurnCell(r, i, key)
		return
	}
	cx := (float64(i) + 0.5) * colW
	hot := u.touched == i
	nc, vc := u.hwInk(i)
	name, nsz, text, unit := u.hwText(m, e, colW-10, 12)
	r.sans(cx, 36, name, nc, nsz, 600, 0)
	kind := rowKindOf(m)
	switch {
	case m.Type == "file":
		if m.File != nil {
			u.stripFile(img, r, image.Rect(i*colW+14, 48, (i+1)*colW-14, 100), key, m, p, cm, keys)
		}
		none := strings.TrimSpace(u.vals[u.valKey(p, key)]) == ""
		if none { // (whatever the module calls it: "None", nothing)
			text = "No file"
		}
		r.sans(cx, 126, fitSans(text, colW-12, 12), vc, 12, 600, 0)
		if hot || none {
			r.sans(cx, 112, "Turn to browse", csDim, 10, 600, 0)
		}
	case kind == rowFact:
		r.hwValue(cx, 82, colW-14, text, unit, 17, csDim)
	case kind == rowSwitch || kind == rowList || kind == rowStepper:
		n, at := optionCount(m), optionOf(m, u.vals[u.valKey(p, key)], e.Known)
		if at >= 0 && m.Type == "enum" {
			text, unit = optionName(m, at), ""
		}
		r.hwValue(cx, 82, colW-14, text, unit, 17, vc)
		r.hwPlaces(cx-42, 96, 84, n, at, e, vc)
		if hot && n > 2 && at >= 0 && m.Type == "enum" { // where a turn goes either way
			side := func(s string) string {
				return cutTo(asciiOnly(s), colW/2-14, func(t string) float64 { return sansW(t, 9.5) })
			}
			if at > 0 {
				r.sans(cx-colW/2+8, 124, side(optionName(m, at-1)), csDim, 9.5, 600, -1)
			}
			if at < n-1 {
				r.sans(cx+colW/2-8, 124, side(optionName(m, at+1)), csDim, 9.5, 600, 1)
			}
		}
	default:
		r.knob(cx, 74, 2.3, m, e, hot)
		if hot && m.Max > m.Min { // its range, at the ends of the arc
			lo, _ := m.display(strconv.FormatFloat(m.Min, 'f', -1, 64), true)
			hi, _ := m.display(strconv.FormatFloat(m.Max, 'f', -1, 64), true)
			lo, hi = fitRange(lo, hi, 28)
			r.mono(cx-24, 104, lo, csDim, 9.5, 500, 1)
			r.mono(cx+24, 104, hi, csDim, 9.5, 500, -1)
			if m.fineApplies() && u.shift {
				r.sans(cx, 105, "Fine", csHot, 10, 700, 0)
			}
		}
		r.hwValue(cx, 128, colW-14, text, unit, 17, vc)
	}
}

// hwSmall: a control under a screen its maker drew: its name, then what it is beside its value
func (u *surface) hwSmall(r *opRec, i int, p position, m *paramMeta, key string, e ovValue) {
	if e.Said == "-" {
		return
	}
	if cellKey(key) {
		u.hwTurnCell(r, i, key)
		return
	}
	x := float64(i)*colW + 14
	const room = colW - 20.0
	_, vc := u.hwInk(i)
	nc := csLabel
	hot := u.touched == i
	if hot {
		nc = csInk
		r.plate(float64(i)*colW+3, 91, colW-6, 49.5, stripCardR, csPlate, csPlate, csNone)
	}
	name, nsz, text, unit := u.hwText(m, e, room, 11.5)
	r.sans(x, 104, name, nc, nsz, 600, -1)
	left := func(base float64, ink color.NRGBA) {
		v, sz := fitValueMono(strings.TrimSpace(text+" "+unit), room, 14)
		r.mono(x, base, v, ink, sz, 500, -1)
	}
	switch kind := rowKindOf(m); {
	case m.Type == "file":
		left(125, vc)
	case kind == rowFact:
		left(125, csDim)
	case kind == rowSwitch || kind == rowList || kind == rowStepper:
		at := optionOf(m, u.vals[u.valKey(p, key)], e.Known)
		if at >= 0 && m.Type == "enum" {
			text, unit = optionName(m, at), ""
		}
		left(121.5, vc)
		r.hwPlaces(x, 131, colW-28, optionCount(m), at, e, vc)
	default:
		r.knob(x+14.4, 124, 1.08, m, e, hot)
		u.stripValue(r, x+37, 124, colW-14-37-6, text, unit, vc)
	}
}

// hwTurnCell: under an encoder that holds no parameter, what a turn of it does (cellTurn). In a window these are buttons (cellButton)
func (u *surface) hwTurnCell(r *opRec, i int, key string) {
	name, text := u.cellWords(key)
	if name == "" {
		return
	}
	x := float64(i)*colW + 14
	const room = colW - 20.0
	nc := csLabel
	if u.touched == i {
		nc = csInk
		r.plate(float64(i)*colW+3, 91, colW-6, 49.5, stripCardR, csPlate, csPlate, csNone)
	}
	r.sans(x, 104, fitSans(asciiOnly(name), room, 11.5), nc, 11.5, 600, -1)
	r.sans(x, 125, fitSans(asciiOnly(text), room, 12.5), colInst, 12.5, 700, -1)
}

// hwPlaces: the places a choice has, as far as they can be told apart, and which it is on; else how far along it is
func (r *opRec) hwPlaces(x, y, w float64, n, at int, e ovValue, on color.NRGBA) {
	const h = 3.6
	if on == csInk {
		on = colInst
	}
	if n > 1 && float64(n)*6 <= w {
		gap := math.Min(3, 0.3*w/float64(n))
		sw := (w - gap*float64(n-1)) / float64(n)
		for i := 0; i < n; i++ {
			c := csTrack
			if i == at {
				c = on
			}
			r.plate(x+float64(i)*(sw+gap), y, sw, h, math.Min(h, sw)/2, c, c, csNone)
		}
		return
	}
	r.plate(x, y, w, h, h/2, csTrack, csTrack, csNone)
	if e.Known {
		tw := math.Max(8, w/float64(max(1, n)))
		r.plate(x+math.Max(0, math.Min(1, e.Frac))*(w-tw), y, tw, h, h/2, on, on, csNone)
	}
}

// ---- for the views beside it (pushviews.go) ------------------------------------------------------

// hwGround: the ground every view stands on
func (u *surface) hwGround(img *image.NRGBA) {
	if r := recOf(img); u.hw.on && r != nil {
		r.plate(0, 0, scrW, scrH, 0, hwGrey, hwGrey, csNone)
	}
}

// hwLight: a button's light in these views: white where it is the one chosen, low where it can be pressed
func (u *surface) hwLight(v uint8) uint8 {
	if u.hw.on && v != 0 && v != ledChosen {
		return ledDim
	}
	return v
}
