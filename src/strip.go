package main

// strip.go: a device's window as a strip (site/docs/PANEL-STRIP.md): one compartment of an instrument in the
// Push's proportions, drawn for a finger and a pointer.
//
// A strip has three parts, the same on every instrument:
//
//	the pictures   a front panel as its maker drew it; or cards, one for a segment or a page, each its own
//	               picture, the one the row plays lit under an orange bar
//	the row        the eight controls of the segment or page chosen, each as what it is: a knob, a switch, a
//	               list, minus and plus (a front panel draws its own row, in its own look)
//	the foot       the compartment: its name (a press: all of them), the ones before and after it, a map of
//	               where it stands, and its segments and pages as tabs
//
// Everything here is drawn as steps for the window alone (oprec.go: plates with round corners, curves in one
// stroke, real type at any size); the Push's pixels know nothing of it. What a press meets is what was drawn: each
// part says its own place as it is drawn (stripHit), and nothing else decides where things are.

import (
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// the strip's measures, on the grid (960 x 160)
const (
	stripR     = 11.8 // the frame's corners
	stripPad   = 5.0
	stripGap   = 5.0
	stripCardH = 82.7
	stripCardR = 7.6
	stripPicY  = 25.6 // where a card's picture begins and ends
	stripPicB  = 85.4
	stripPicX  = 8.4 // its way in from the card's edges
	stripRowY  = 89.4
	stripRowH  = 50.6
	stripFootY = 142.5 // (a front panel's own row ends above it: docs/overrides.md)
	stripCellW = (scrW - 2*stripPad) / 8
)

func hexc(v uint32) color.NRGBA {
	return color.NRGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}
}

func alpha(c color.NRGBA, a float64) color.NRGBA {
	c.A = uint8(math.Round(255 * math.Max(0, math.Min(1, a))))
	return c
}

// the strip's colours (the design system's stage)
var (
	csGround  = hexc(0x0b0c0d)
	csTop     = hexc(0x16181b)
	csBot     = hexc(0x0f1113)
	csEdge    = hexc(0x262a30)
	csCard    = hexc(0x121416)
	csCardOn  = hexc(0x1c1f23)
	csCardRng = hexc(0x33393f)
	csInk     = hexc(0xeef0f2)
	csInk2    = hexc(0xc9ced4)
	csLabel   = hexc(0xc3c8ce)
	csDim     = hexc(0x9aa1ab)
	csFaint   = hexc(0x4b5158)
	csPlate   = hexc(0x1f2327)
	csCell    = hexc(0x292e33) // an option of a list, on csPlate
	csTab     = hexc(0x22262b)
	csTrack   = hexc(0x262a30)
	csOff     = hexc(0x2a2f34)
	csHot     = hexc(0xffa451) // orange as text on a dark ground, and what is touched
	csOnInst  = hexc(0x1a0f04) // on orange
	csNone    = color.NRGBA{}
)

// stripTab: one of a compartment's tabs: a front panel's segment, or a page
type stripTab struct {
	label string
	seg   string // the segment's id ("": a page)
	bank  int    // the page (for a segment: the compartment's first)
	keys  []string
	cards []*ovCard // the maker's own card for it (or cards), or none
}

// stripComp: a compartment, as its pages
type stripComp struct {
	id, label string
	banks     []int
}

// stripHit: a place the frame just drawn has: what a press there means
type stripHit struct {
	x, y, w, h float64
	kind       string // "enc" (a control's cell), "tab", "comp" (the one before or after), "name" (the list of them)
	i          int
}

// stripUI: what the strip shows and where (surface.strip). Written by the frame, read by the pointer.
type stripUI struct {
	on    bool // the frame just drawn is a strip with places of its own
	hits  []stripHit
	comps []stripComp
	comp  int
	tabs  []stripTab
	tab   int
	panel bool // a front panel: its row is its own
	some  bool // only the pages with a card of their own stand in the line of cards
	plus  [8]bool
	shown []string       // the compartments the instrument's strips show now (strips.go)
	mem   map[string]int // a compartment's tab last shown, for the way back to it
}

func (s *stripUI) hit(x, y, w, h float64, kind string, i int) {
	s.hits = append(s.hits, stripHit{x, y, w, h, kind, i})
}

// at: what is at a place: the last drawn lies on top
func (s *stripUI) at(x, y float64) (string, int) {
	for i := len(s.hits) - 1; i >= 0; i-- {
		h := s.hits[i]
		if x >= h.x && x < h.x+h.w && y >= h.y && y < h.y+h.h {
			return h.kind, h.i
		}
	}
	return "", -1
}

// ---- type ---------------------------------------------------------------------------

// sansW, monoW: a text's width in grid pixels, as the window draws it (look_metrics.go)
func sansW(s string, size float64) float64 { return nameEm(s) * size }

func monoW(s string, size, spacing float64) float64 {
	n := float64(len([]rune(s)))
	if n == 0 {
		return 0
	}
	return n*0.6*size + (n-1)*spacing
}

// nameEm: a name's width in em
func nameEm(s string) float64 {
	s = asciiOnly(strings.ReplaceAll(s, plusMinus, "+-"))
	total, prev := 0, byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 32 || c > 126 {
			c = '?'
		}
		total += int(nameAdv[c-32])
		if prev != 0 {
			total += int(nameKern[string([]byte{prev, c})])
		}
		prev = c
	}
	return float64(total) / 1000
}

// cutTo: s so that it is no wider than w (width measures it), a cut ending in "."
func cutTo(s string, w float64, width func(string) float64) string {
	s = strings.TrimSpace(s)
	if width(s) <= w {
		return s
	}
	for n := len(s) - 1; n > 0; n-- {
		if t := strings.TrimRight(s[:n], " .-/") + "."; width(t) <= w {
			return t
		}
	}
	return ""
}

func (r *opRec) spy(x, baseline, w, size float64, align int, s string) {
	if textSpy == nil || s == "" {
		return
	}
	switch align {
	case 0:
		x -= w / 2
	case 1:
		x -= w
	}
	textSpy(image.Rect(int(math.Floor(x)), int(math.Floor(baseline-size*0.74)), int(math.Ceil(x+w)), int(math.Ceil(baseline))), s)
}

// sans, mono, caps: a text in Plus Jakarta Sans, in IBM Plex Mono, and a code in spaced capitals. Each returns its width.
func (r *opRec) sans(x, baseline float64, s string, c color.NRGBA, size float64, weight, align int) float64 {
	s = asciiOnly(strings.ReplaceAll(s, plusMinus, "+-"))
	w := sansW(s, size)
	if weight > 600 {
		w *= 1.03 // (the metrics are the 600's: a bolder one is that much wider at most)
	}
	r.spy(x, baseline, w, size, align, s)
	r.say(x, baseline, s, c, size, weight, "s", 0, align, w)
	return w
}

func (r *opRec) mono(x, baseline float64, s string, c color.NRGBA, size float64, weight, align int) float64 {
	s = unPM(asciiOnly(s))
	w := monoW(strings.ReplaceAll(s, "+-", "+"), size, 0)
	r.spy(x, baseline, w, size, align, s)
	r.say(x, baseline, s, c, size, weight, "m", 0, align, w)
	return w
}

// plain: a text's letters the window's faces have: ASCII, and the dot between two facts
func plain(s string) string {
	parts := strings.Split(s, "\u00b7")
	for i := range parts {
		parts[i] = asciiOnly(parts[i])
	}
	return strings.Join(parts, "\u00b7")
}

const capsSp = 0.12 // a code's letters stand this much of an em apart

func capsW(s string, size float64) float64 { return monoW(s, size, capsSp*size) }

func (r *opRec) caps(x, baseline float64, s string, c color.NRGBA, size float64, align int) float64 {
	s = strings.ToUpper(unPM(plain(s)))
	w := capsW(s, size)
	r.spy(x, baseline, w, size, align, s)
	r.say(x, baseline, s, c, size, 500, "m", capsSp*size, align, w)
	return w
}

// ---- the compartments and their tabs ---------------------------------------------------

// stripComps: the instrument's compartments, in its own order (the pages of a module that has none: one, the
// instrument itself; the pages left over beside its maker's: "More")
func stripComps(cm *compMeta, name string) []stripComp {
	var out []stripComp
	at := map[string]int{}
	any := false
	for i := range cm.Banks {
		if cm.Banks[i].Compartment != "" {
			any = true
		}
	}
	for i := range cm.Banks {
		b := &cm.Banks[i]
		j, ok := at[b.Compartment]
		if !ok {
			lb := b.CompLabel
			if b.Compartment == "" {
				lb = name
				if any {
					lb = "More"
				}
			} else if lb == "" {
				lb = b.Compartment
			}
			j = len(out)
			at[b.Compartment] = j
			out = append(out, stripComp{id: b.Compartment, label: lb})
		}
		out[j].banks = append(out[j].banks, i)
	}
	return out
}

// stripTabs: the tabs of a compartment: its pages; on a front panel its pages and then its segments (its first page
// is what the maker put under the hands first: the instrument opens on it, and it is called Main where it has only
// the compartment's name)
func (u *surface) stripTabs(p position, cm *compMeta, c stripComp) []stripTab {
	var out []stripTab
	oc := u.ov.get(u.h.modulesDir, p.Module).compartment(c.id)
	for _, i := range c.banks {
		b := &cm.Banks[i]
		t := stripTab{label: b.Name, bank: i, keys: b.Keys}
		if oc != nil && oc.takeover && len(c.banks) == 1 {
			t.label = "Main"
		}
		if oc != nil && i == c.banks[0] { // (a page called as one of the panel's segments: what is under the hands first)
			for _, g := range oc.segments {
				if strings.EqualFold(g.label, t.label) {
					t.label = "Main"
				}
			}
		}
		if oc != nil && b.Page >= 0 && b.Page < len(oc.pages) {
			if oc.pages[b.Page].noTab || !u.whenHolds(p, cm, oc.pages[b.Page].when) {
				continue
			}
			t.cards = oc.pages[b.Page].cards
		}
		if oc != nil && oc.takeover && len(t.cards) == 0 && pageSeg(oc.segments, t, i == c.banks[0]) != "" {
			continue // (a segment plays the same controls: one tab says it)
		}
		// (no name twice in the row: a page that has more than the segment of its name, or a second page of one name)
		same, base := 1, t.label
		if oc != nil && slices.ContainsFunc(oc.segments, func(g *ovSegment) bool { return strings.EqualFold(g.label, base) }) {
			t.label = base + " +"
		}
		for slices.ContainsFunc(out, func(o stripTab) bool { return strings.EqualFold(o.label, t.label) }) {
			same++
			t.label = base + " " + strconv.Itoa(same)
		}
		out = append(out, t)
	}
	if oc != nil && oc.takeover {
		for _, s := range oc.segments {
			out = append(out, stripTab{label: s.label, seg: s.id, bank: c.banks[0], keys: s.keys, cards: s.cards})
		}
	}
	return out
}

// whenHolds: a page that is there only while a control says so (`when`, overrides.md) is there now. The value is the
// option's name or its number; while the value is not read yet, the control's own first state stands for it.
func (u *surface) whenHolds(p position, cm *compMeta, w *ovWhen) bool {
	if w == nil {
		return true
	}
	v, ok := u.vals[u.valKey(p, w.key)]
	if !ok {
		m := cm.Params[w.key]
		if m == nil {
			return false
		}
		at := m.Min
		if m.Default != nil {
			at = *m.Default
		}
		v = strconv.FormatFloat(at, 'f', -1, 64)
	}
	is := strings.EqualFold(strings.TrimSpace(v), w.val)
	if m := cm.Params[w.key]; m != nil && !is {
		if i := optionOf(m, v, true); i >= 0 && i < len(m.Options) {
			is = strings.EqualFold(m.Options[i], w.val) || strconv.Itoa(i) == w.val
		}
	}
	return is != w.not && u.whenHolds(p, cm, w.and)
}

// pageSeg: the segment that says all a page says, so that one tab does ("": none; first: the compartment's first page).
// Every control of the page is in one of the panel's sections, and the page is one of them in all but its name: it is
// called as it, or holds it whole, or three quarters of the page are in it (Bouba-Kiki's Envelope beside its Amp: the
// owner, 2026-12-22). A page that gathers controls of many sections stays: it is a way to play. The first page is what
// the maker put under the hands first, and gives way only to a section that is the same, control for control.
func pageSeg(segs []*ovSegment, t stripTab, first bool) string {
	page, all := map[string]bool{}, map[string]bool{}
	for _, k := range t.keys {
		if k != "" {
			page[k] = true
		}
	}
	for _, s := range segs {
		for _, k := range s.keys {
			all[k] = true
		}
	}
	for k := range page {
		if !all[k] {
			return ""
		}
	}
	best, most := "", 0
	for _, s := range segs {
		n, of := 0, 0
		seen := map[string]bool{}
		for _, k := range s.keys {
			if k == "" || seen[k] {
				continue
			}
			seen[k] = true
			of++
			if page[k] {
				n++
			}
		}
		switch {
		case n == 0:
			continue
		case first:
			if n == of && n == len(page) {
				return s.id
			}
			continue
		case strings.EqualFold(s.label, t.label):
			return s.id
		}
		if (n == of && n > 1 || n*4 >= len(page)*3) && n > most {
			best, most = s.id, n
		}
	}
	return best
}

// stripSync: what the strip shows now, from where the view is. Caller holds u.mu.
func (u *surface) stripSync(p position, cm *compMeta) {
	s := &u.strip
	s.comps = stripComps(cm, p.Name)
	s.comp, s.tab, s.panel = 0, 0, false
	for i, c := range s.comps {
		for _, b := range c.banks {
			if b == u.bank {
				s.comp = i
			}
		}
	}
	s.tabs = u.stripTabs(p, cm, s.comps[s.comp])
	// the page played is one that is there only while a control says so, and it no longer does (another effect in the
	// open place): the first of the pages that are there in its stead
	if oc := u.ov.get(u.h.modulesDir, p.Module).compartment(s.comps[s.comp].id); oc != nil && u.bank < len(cm.Banks) {
		if pg := cm.Banks[u.bank].Page; pg >= 0 && pg < len(oc.pages) && oc.pages[pg].when != nil && !u.whenHolds(p, cm, oc.pages[pg].when) {
			to := -1
			for _, t := range s.tabs {
				if q := cm.Banks[t.bank].Page; t.seg == "" && q >= 0 && q < len(oc.pages) && (oc.pages[q].when != nil || to < 0) {
					to = t.bank
					if oc.pages[q].when != nil {
						break
					}
				}
			}
			// (the same page of another one of a row of like things, "Op 2 Keys" for "Op 5 Keys": there, where there is one)
			if k := numbered(cm.Banks[u.bank].Name); k != cm.Banks[u.bank].Name {
				for _, t := range s.tabs {
					if q := cm.Banks[t.bank].Page; t.seg == "" && q >= 0 && q < len(oc.pages) && oc.pages[q].when != nil && oc.pages[q].when.key == oc.pages[pg].when.key && numbered(cm.Banks[t.bank].Name) == k {
						to = t.bank
						break
					}
				}
			}
			if to >= 0 {
				u.setBank(to)
			}
		}
	}
	_, seg := u.segSync()
	// a page that has no tab of its own is its segment's (pageSeg), and that is what the hands get
	if seg == nil && u.bank < len(cm.Banks) && !slices.ContainsFunc(s.tabs, func(t stripTab) bool { return t.seg == "" && t.bank == u.bank }) {
		if pn := u.segPanel(); pn != nil {
			b := &cm.Banks[u.bank]
			if id := pageSeg(pn.segments, stripTab{label: b.Name, keys: b.Keys}, u.bank == s.comps[s.comp].banks[0]); id != "" {
				u.segMode, u.segComp, u.segID = segSegment, pn.id, id
				seg = pn.segment(id)
			}
		}
	}
	for i, t := range s.tabs {
		if seg != nil && t.seg == seg.id || seg == nil && t.seg == "" && t.bank == u.bank {
			s.tab = i
		}
	}
	if s.mem == nil {
		s.mem = map[string]int{}
	}
	if s.tab < len(s.tabs) {
		s.mem[s.comps[s.comp].label] = s.tab
	}
}

// numbered: a page's name with its figures taken out
func numbered(name string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return '#'
		}
		return r
	}, name)
}

// stripGo: tab i of the compartment shown. Caller holds u.mu.
func (u *surface) stripGo(i int) {
	s := &u.strip
	if i < 0 || i >= len(s.tabs) {
		return
	}
	t := s.tabs[i]
	u.leaveSegments()
	if t.bank != u.bank {
		u.setBank(t.bank)
	}
	if t.seg != "" {
		if c := u.segPanel(); c != nil && c.segment(t.seg) != nil {
			u.segMode, u.segComp, u.segID = segSegment, c.id, t.seg
		}
	}
	s.tab = i
	if u.win != nil && u.only != "" && s.comp < len(s.comps) {
		u.win.stripTab.Store(stripID(s.comps[s.comp].id), i) // (where this compartment is found again)
	}
	u.peekUntil = time.Time{}
	u.refreshValues()
	u.dirty.Store(true)
}

// stripToComp: compartment i in this strip's place, on the tab it had last. Caller holds u.mu.
func (u *surface) stripToComp(i int) {
	s := &u.strip
	if i < 0 || i >= len(s.comps) || i == s.comp {
		return
	}
	p, cm, _ := u.currentBank()
	if cm == nil {
		return
	}
	u.closePick()
	if u.only != "" { // a strip's own place: the other compartment comes into it (strips.go)
		u.stripSwap(0, stripID(s.comps[i].id))
		return
	}
	c := s.comps[i]
	tabs := u.stripTabs(p, cm, c)
	at := s.mem[c.label]
	if _, been := s.mem[c.label]; !been && u.win != nil { // (where its strip was left)
		if v, ok := u.win.stripTab.Load(stripID(c.id)); ok {
			at = v.(int)
		}
	}
	at = min(at, len(tabs)-1)
	s.comp, s.tabs = i, tabs
	u.stripGo(at)
}

// stripStep: the compartment before or after this one, round at the ends. Caller holds u.mu.
func (u *surface) stripStep(d int) {
	if u.only != "" {
		u.stripSwap(d, "")
		return
	}
	if n := len(u.strip.comps); n > 1 {
		u.stripToComp(((u.strip.comp+d)%n + n) % n)
	}
}

// stripTab1: stripTabStep for a key or the wheel
func (u *surface) stripTab1(d int) {
	u.mu.Lock()
	u.stripTabStep(d)
	u.mu.Unlock()
}

// stripTabStep: the next or previous tab; it stops at the ends. Caller holds u.mu.
func (u *surface) stripTabStep(d int) {
	s := &u.strip
	if to := max(0, min(len(s.tabs)-1, s.tab+d)); to != s.tab {
		u.stripGo(to)
	}
}

// ---- the frame ---------------------------------------------------------------------

// drawStrip: the frame of a window in the strip look: false where there is nothing for a strip to show (a device
// without controls, one that is no instrument of Pung's). Caller holds u.mu.
func (u *surface) drawStrip(img *image.NRGBA, p position, cm *compMeta, b *bank, ls *liveSession) bool {
	r := recOf(img)
	if r == nil || cm == nil || b == nil || p.Kind == "other" || p.Kind == "add" {
		return false
	}
	was := u.bank
	u.stripSync(p, cm)
	if u.bank != was { // (the page played is no longer there: the one in its stead is drawn at once, not a frame later)
		if _, _, now := u.currentBank(); now != nil {
			b = now
		}
	}
	s := &u.strip
	s.on, s.hits, s.plus = true, s.hits[:0], [8]bool{}
	set := u.ov.get(u.h.modulesDir, p.Module)
	works := set != nil && set.failed == "" && !set.off
	var comp *ovCompartment
	if works {
		comp = set.compartment(b.Compartment)
	}
	touched := ""
	keys := u.encKeys(b)
	if u.touched >= 0 && u.touched < len(keys) {
		touched = keys[u.touched]
	}
	if u.ptrKey != "" {
		touched = u.ptrKey
	}
	cards := comp != nil && (comp.cards || s.tab < len(s.tabs) && s.tabs[s.tab].seg == "" && !comp.takeover && len(s.tabs[s.tab].cards) > 0)
	s.some = cards && !comp.cards // (a compartment of which some pages are cards: those stand in a line, the others alone)
	if comp != nil && comp.takeover && !cards {
		if u.drawTakeover(img, p, cm, b, colInst) { // (it replaces the frame: what Pung adds goes over it)
			s.panel = true
			u.stripPanel(r, comp)
			u.drawStripFoot(r)
			r.plate(0, 0, scrW, scrH, stripR, csNone, csNone, csEdge)
			return true
		}
		works = false
	}
	r.plate(0, 0, scrW, scrH, stripR, csTop, csBot, csNone)
	band := false
	if works && !cards && comp != nil && !comp.takeover {
		if screen, _ := comp.pageScreen(b.Page); screen != nil {
			band = u.stripBand(img, r, p, cm, b, comp, set, touched, ls)
		}
	} else if works && set != nil && len(set.place(b.Keys)) > 0 {
		band = u.stripWidgets(img, r, p, cm, b, set, touched, ls)
	}
	if !band {
		u.stripCards(img, r, p, cm, set, touched, ls)
	}
	u.drawStripRow(r, p, cm, keys, set, comp)
	u.drawStripFoot(r)
	r.plate(0, 0, scrW, scrH, stripR, csNone, csNone, csEdge)
	return true
}

// stripPanel: what Pung adds to a front panel: a press on a section chooses it, and the orange bar lies over the one
// chosen; the row under it is the panel's own, a cell for each control.
func (u *surface) stripPanel(r *opRec, comp *ovCompartment) {
	s := &u.strip
	r.plate(0, stripFootY, scrW, scrH-stripFootY, 0, csBot, csBot, csNone)
	keys := u.stripKeys()
	for i := 0; i < 8; i++ {
		if i < len(keys) && keys[i] != "" {
			s.hit(float64(i*colW), panelKnobsY, colW, stripFootY-panelKnobsY, "enc", i)
		}
	}
	for i, t := range s.tabs {
		if t.seg == "" {
			continue
		}
		q := u.segRect(comp.segment(t.seg))
		s.hit(float64(q[0]), float64(q[1]), float64(q[2]), math.Min(float64(q[3]), panelKnobsY-float64(q[1])), "tab", i)
		if i == s.tab {
			x, w := math.Max(3, float64(q[0])), math.Min(float64(q[2]), scrW-3-math.Max(3, float64(q[0])))
			y := math.Max(1.5, float64(q[1])-3)
			r.stripBar(x, y, w)
		}
	}
}

// stripKeys: the keys of the row
func (u *surface) stripKeys() []string {
	if s := &u.strip; s.tab < len(s.tabs) {
		return s.tabs[s.tab].keys
	}
	return nil
}

// stripBar: the orange bar over what the row plays, with its light
func (r *opRec) stripBar(x, y, w float64) {
	r.plate(x-3, y-2.6, w+6, 7.4, 3.7, alpha(colInst, 0.10), alpha(colInst, 0.10), csNone)
	r.plate(x-1.4, y-1.2, w+2.8, 4.6, 2.3, alpha(colInst, 0.22), alpha(colInst, 0.22), csNone)
	r.plate(x, y, w, 2.2, 1.1, colInst, colInst, csNone)
}

// stripBand: a page its maker drew a screen for: the picture whole, on a plate of the instrument's ground, over
// Pung's own row
func (u *surface) stripBand(img *image.NRGBA, r *opRec, p position, cm *compMeta, b *bank, comp *ovCompartment, set *overrideSet, touched string, ls *liveSession) bool {
	screen, skeys := comp.pageScreen(b.Page)
	th := set.theme(colInst)
	pl := placement{w: &ovWidget{keys: skeys, draw: screen}, col: 0, span: 8, info: u.takeoverInfo(p, cm, b, comp),
		live: ls, liveOut: u.liveOut, liveKey: "push/" + p.Module + "/" + b.Name + "/screen", fx: p.Kind == "fx", pal: th,
		at: &image.Point{X: 4, Y: 3}}
	r.own(groundKind(palOf(th).ground)) // (its ground, with the picture on it: striplight.go)
	r.plate(stripPad-1, 3, scrW-2*stripPad+2, ovHeight, stripCardR, palOf(th).ground, palOf(th).ground, csNone)
	r.unown()
	r.clip(stripPad-1, 3, scrW-2*stripPad+2, ovHeight, stripCardR)
	ok := set.render(img, pl, u.ovValues(p, cm, skeys), touched, colInst)
	r.unclip()
	if !ok {
		u.say("INSTRUMENT UI OFF: " + set.failed)
		return false
	}
	r.plate(stripPad-1, 3, scrW-2*stripPad+2, ovHeight, stripCardR, csNone, csNone, csEdge)
	return true
}

// stripWidgets: a page with widgets of its maker's: each over its own controls' columns, the rest as Pung's bars
func (u *surface) stripWidgets(img *image.NRGBA, r *opRec, p position, cm *compMeta, b *bank, set *overrideSet, touched string, ls *liveSession) bool {
	th := set.theme(colInst)
	r.own(groundKind(palOf(th).ground)) // (the whole page is on it, Pung's bars too: striplight.go)
	defer r.unown()
	r.plate(stripPad-1, 3, scrW-2*stripPad+2, ovHeight, stripCardR, palOf(th).ground, palOf(th).ground, csEdge)
	covered := [8]bool{}
	for _, pl := range set.place(b.Keys) {
		pl.info = map[string]any{"$live": u.liveInfo()}
		pl.live, pl.liveOut, pl.fx, pl.pal, pl.at = ls, u.liveOut, p.Kind == "fx", th, &image.Point{X: pl.col*colW + 4, Y: 3}
		pl.liveKey = "push/" + p.Module + "/" + b.Name + "/w" + strconv.Itoa(pl.col)
		if !set.render(img, pl, u.ovValues(p, cm, pl.w.keys), touched, colInst) {
			u.say("INSTRUMENT UI OFF: " + set.failed)
			return false
		}
		for c := pl.col; c < pl.col+pl.span && c < 8; c++ {
			covered[c] = true
		}
	}
	vals := u.ovValues(p, cm, b.Keys)
	for i, k := range b.Keys {
		if i < 8 && k != "" && !covered[i] && cm.Params[k] != nil {
			u.stripValueBar(img, r, stripPad+float64(i)*stripCellW, stripCellW, k, cm.Params[k], vals[k], touched == k, 1, p, cm, b.Keys)
		}
	}
	return true
}

// ---- cards ---------------------------------------------------------------------------

// stripCard: one card of the pictures' line
type stripCard struct {
	tab  int
	card *ovCard // its maker's drawing, or nil
	tabs []int   // the tabs it stands for (a maker's card may be several segments')
	cols float64
}

// stripMinCol: the narrowest a control's column in a card gets
const stripMinCol = 60.0

// cardCols: how many columns a tab's card wants
func cardCols(t stripTab, c *ovCard) float64 {
	if c != nil && c.w > 0 {
		return c.w
	}
	n := 0
	for _, k := range t.keys {
		if k != "" {
			n++
		}
	}
	return float64(max(2, n))
}

// stripCardLine: the cards shown: the tab chosen among as many of its neighbours as have room. Where an instrument has
// more pages than a line holds, the line is a fixed set of them, so the cards stand still while one walks through it.
func (s *stripUI) stripCardLine(panel bool) []stripCard {
	var all []stripCard
	for i, t := range s.tabs {
		if panel && t.seg == "" {
			continue // (a panel's pages are the row's: its pictures are its segments)
		}
		if s.some && len(t.cards) == 0 {
			continue
		}
		if len(t.cards) > 0 && t.cards[0].with == "*" { // the card before it stands for it too, whichever page's that is now (a page that is every effect's)
			for j := len(all) - 1; j >= 0; j-- {
				if all[j].card == nil || !all[j].card.quiet {
					all[j].tabs = append(all[j].tabs, i)
					break
				}
			}
			continue
		}
		if len(t.cards) > 0 && t.cards[0].with != "" { // another's card stands for it too
			for j := range all {
				if o := s.tabs[all[j].tab]; o.seg != "" && o.seg == t.cards[0].with || o.label == t.cards[0].with {
					all[j].tabs = append(all[j].tabs, i) // (every picture of that page)
				}
			}
			continue
		}
		if len(t.cards) == 0 {
			all = append(all, stripCard{tab: i, tabs: []int{i}, cols: cardCols(t, nil)})
		}
		for _, c := range t.cards {
			all = append(all, stripCard{tab: i, card: c, tabs: []int{i}, cols: cardCols(t, c)})
		}
	}
	// a page whose pictures stand by themselves (card.own: a map, an LFO and what it moves) has the line alone while it is
	// the one played; the others share theirs without it
	owns := false
	for _, c := range all {
		owns = owns || c.card != nil && c.card.own
	}
	if owns {
		var mine, rest []stripCard
		alone := false
		for _, c := range all {
			has := slices.Contains(c.tabs, s.tab)
			if has {
				mine = append(mine, c)
				alone = alone || c.card != nil && c.card.own
			}
			if has || c.card == nil || !c.card.own {
				rest = append(rest, c)
			}
		}
		if alone {
			return mine
		}
		all = rest
	}
	weighed := len(all) > 0
	for _, c := range all {
		weighed = weighed && c.card != nil && c.card.w > 0
	}
	if panel || weighed {
		return all // (laid out by their maker's weights)
	}
	room := (scrW - 2*stripPad) / stripMinCol
	var line []stripCard
	sum := 0.0
	for _, c := range all {
		if len(line) > 0 && sum+c.cols+0.4 > room {
			if line[0].tab <= s.tab && s.tab < c.tab {
				break
			}
			line, sum = nil, 0
		}
		line = append(line, c)
		sum += c.cols + 0.4
	}
	return line
}

// stripSections: the words of the place a control stands in: its tab's, its compartment's (left out of its name)
func (u *surface) stripSections() []string {
	s := &u.strip
	var out []string
	if s.tab < len(s.tabs) {
		out = append(out, s.tabs[s.tab].label)
	}
	if s.comp < len(s.comps) {
		out = append(out, s.comps[s.comp].label)
	}
	return out
}

// stripNeeds: the keys whose values the strip's pictures show beside the page's own. Caller holds u.mu.
func (u *surface) stripNeeds() []string {
	var out []string
	for _, c := range u.strip.stripCardLine(false) {
		if c.tab < len(u.strip.tabs) {
			out = append(out, u.strip.tabs[c.tab].keys...)
			if c.card != nil {
				out = append(out, c.card.keys...)
			}
		}
	}
	return out
}

// stripCards: the compartment's pictures, a card each
func (u *surface) stripCards(img *image.NRGBA, r *opRec, p position, cm *compMeta, set *overrideSet, touched string, ls *liveSession) {
	s := &u.strip
	onPanel := false // a front panel shown as cards: its pages have no picture of their own
	for _, t := range s.tabs {
		onPanel = onPanel || t.seg != ""
	}
	line := s.stripCardLine(onPanel)
	total := 0.0
	for _, c := range line {
		total += c.cols
	}
	avail := scrW - 2*stripPad - stripGap*float64(len(line)-1)
	x := stripPad
	anyOn := false
	for _, c := range line {
		for _, i := range c.tabs {
			anyOn = anyOn || i == s.tab
		}
	}
	lit := false
	for _, c := range line {
		w := avail * c.cols / math.Max(1, total)
		t := s.tabs[c.tab]
		on := false
		for _, i := range c.tabs {
			on = on || i == s.tab && !lit && !(c.card != nil && c.card.quiet) // (of several cards of one page, the first that is not a quiet one)
		}
		lit = lit || on
		bg, ring, ink := csCard, csNone, csLabel
		if on {
			bg, ring, ink = csCardOn, csCardRng, csInk
		}
		r.plate(x, stripPad, w, stripCardH, stripCardR, bg, bg, ring)
		s.hit(x, stripPad, w, stripCardH, "tab", c.tab)
		if on {
			r.stripBar(x+stripPicX, stripPad, w-2*stripPicX)
		}
		// its picture, and what the picture says of itself at the head's right
		top, bare := stripPicY, c.card != nil && c.card.bare
		if bare {
			top = stripPad + 4.5
		}
		pic := image.Rect(int(math.Round(x+stripPicX)), int(math.Round(top)), int(math.Round(x+w-stripPicX)), int(math.Round(stripPicB)))
		tag, tagKey := u.stripCardPicture(img, r, pic, p, cm, set, t, c.card, touched, on, ls)
		lab := t.label
		if c.card != nil && c.card.label != "" {
			lab = c.card.label
		}
		if bare {
			lab = ""
			if !c.card.tagged {
				tag = ""
			}
		}
		const size = 8.86
		room := w - 2*stripPicX
		lab = cutTo(strings.ToUpper(asciiOnly(lab)), room, func(s string) float64 { return capsW(s, size) })
		lw := r.caps(x+stripPicX, 20, lab, ink, size, -1)
		if tag = strings.ToUpper(plain(tag)); tag != "" && capsW(tag, size) <= room-lw-12 {
			tx := x + w - stripPicX
			if m := cm.Params[tagKey]; tagKey != "" && m != nil && len(m.Options) > 1 { // the word is a button: its list opens over the panel
				r.curve([]float64{tx - 7, 15.6, tx - 4, 18.4, tx - 1, 15.6}, 1.3, csDim, 0, 0)
				tw := capsW(tag, size) + 12
				grip(img, picGrip{X: tx - tw/2, Y: 17, Zone: image.Rect(int(tx-tw-6), 5, int(tx+4), 27), KY: tagKey, SY: 1e-9, Tap: true, Open: true})
				tx -= 12
			}
			r.caps(tx, 20, tag, csDim, size, 1)
		}
		if !on && anyOn { // the others step back a little
			r.plate(x, stripPad, w, stripCardH, stripCardR, alpha(csBot, 0.26), alpha(csBot, 0.26), csNone)
		}
		x += w + stripGap
	}
}

// stripCardPicture: what a card shows: its maker's drawing; else what Pung knows in its controls (an envelope, a
// filter, an LFO, a mix), and the rest as bars. What it returns stands at the card's right ("LP24").
func (u *surface) stripCardPicture(img *image.NRGBA, r *opRec, pic image.Rectangle, p position, cm *compMeta, set *overrideSet, t stripTab, card *ovCard, touched string, on bool, ls *liveSession) (string, string) {
	if card != nil && card.draw != nil && set != nil && set.failed == "" && !set.off {
		keys := append(append([]string{}, t.keys...), card.keys...)
		info := map[string]any{"$live": u.liveInfo(), "$on": on, "$segment": "", "$tab": "", "$pung": u.pungInfo(), "$hand": ""}
		if hand := u.handOf(); hand != nil {
			info["$hand"] = hand.Src
		}
		if u.held != nil {
			info["$held"] = u.held
		}
		if s := &u.strip; s.tab < len(s.tabs) {
			info["$segment"], info["$tab"] = s.tabs[s.tab].seg, s.tabs[s.tab].label
		}
		pl := placement{w: &ovWidget{keys: keys, draw: card.draw}, card: true, rect: pic, info: info,
			live: ls, liveOut: u.liveOut, liveKey: "push/" + p.Module + "/card/" + t.label + t.seg + card.label, fx: p.Kind == "fx", pal: cardPal(on), said: &picSaid{}}
		if set.render(img, pl, u.ovValues(p, cm, keys), touched, colInst) {
			for id, q := range pl.said.segs { // a card that stands for several segments says where each is
				for i, o := range u.strip.tabs {
					if o.seg == id {
						u.strip.hit(float64(pic.Min.X+q[0]), float64(pic.Min.Y+q[1]), float64(q[2]), float64(q[3]), "tab", i)
					}
				}
			}
			return pl.said.tag, pl.said.tagKey
		}
		u.say("INSTRUMENT UI OFF: " + set.failed)
	}
	// the controls in columns, those of a picture Pung knows together
	type part struct {
		g    *picGroup
		keys []string
		cols float64
	}
	var parts []part
	groups := pictureGroups(t.keys)
	taken := map[int]int{}
	for gi := range groups {
		for c := groups[gi].start; c < groups[gi].end; c++ {
			taken[c] = gi + 1
		}
	}
	bars, pics := 0.0, 0.0
	for i := 0; i < len(t.keys); i++ {
		if gi := taken[i]; gi > 0 {
			g := groups[gi-1]
			parts = append(parts, part{g: &g, cols: float64(g.end - g.start)})
			pics += float64(g.end - g.start)
			i = g.end - 1
			continue
		}
		if t.keys[i] == "" || cm.Params[t.keys[i]] == nil {
			continue
		}
		parts = append(parts, part{keys: t.keys[i : i+1], cols: 1})
		bars++
	}
	if len(parts) == 0 {
		return "", ""
	}
	width := float64(pic.Dx())
	unit := width / math.Max(1, bars+pics)
	if pics > 0 && unit < 46 { // no room for both: the pictures (the row has every control)
		kept := parts[:0]
		for _, q := range parts {
			if q.g != nil {
				kept = append(kept, q)
			}
		}
		parts, bars = kept, 0
		unit = width / pics
	}
	unit = math.Min(unit, 130)
	if bars == 0 {
		unit = width / pics // pictures alone fill their card
	}
	vals := u.ovValues(p, cm, t.keys)
	x, tag := float64(pic.Min.X), ""
	for _, q := range parts {
		w := q.cols * unit
		if q.g != nil {
			g := *q.g
			key := "push/" + p.Module + "/" + t.label + "/" + g.kind + "/" + strconv.Itoa(g.start)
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
			gap := 5.0
			box := image.Rect(int(math.Round(x)), pic.Min.Y, int(math.Round(x+w-gap)), pic.Max.Y)
			if x+w >= float64(pic.Max.X)-1 {
				box.Max.X = pic.Max.X
			}
			if x > float64(pic.Min.X)+1 {
				box.Min.X += int(gap)
			}
			if g.kind == "mix" {
				u.stripMix(img, r, box, g, cm, gv, touched)
			} else {
				drawPictureThemed(img, box, g, gv, touched, colInst, ls, u.liveOut, key, cardPal(on))
			}
			if tag == "" && g.kind == "filter" && g.keys["type"] != "" {
				tag = gv[g.keys["type"]].Display
			}
			if tag == "" && g.kind == "lfo" && g.keys["shape"] != "" {
				tag = gv[g.keys["shape"]].Display
			}
		} else {
			k := q.keys[0]
			u.stripValueBar(img, r, x-3, w, k, cm.Params[k], vals[k], touched == k, 0, p, cm, t.keys, t.label)
		}
		x += w
	}
	return tag, ""
}

// stripValueBar: one control in a card: its name, its value, and where it stands in its range as a bar that is
// dragged where it is seen; a choice of a few shows each of its places. (dy: down by that, for a plate without a head)
func (u *surface) stripValueBar(img *image.NRGBA, r *opRec, x, w float64, key string, m *paramMeta, e ovValue, hot bool, dy float64, p position, cm *compMeta, keys []string, sect ...string) {
	x0, bw := x+3, w-10
	name, ink, val := csInk2, csDim, csInst(hot)
	if hot {
		name, ink = csInk, csHot
	}
	const nsz, vsz = 7.8, 10.2
	fit := func(s string) float64 { return monoW(s, nsz, 0.08*nsz) }
	nm := strings.ToUpper(asciiOnly(nameFor(m, 400, append(sect, u.stripSections()...)...)))
	if fit(nm) > bw {
		if sh := strings.ToUpper(asciiOnly(m.pageName())); fit(sh) < fit(nm) {
			nm = sh
		}
	}
	nm = cutTo(nm, bw, fit)
	r.spy(x0, 38+dy, fit(nm), nsz, -1, nm)
	r.say(x0, 38+dy, nm, name, nsz, 500, "m", 0.08*nsz, -1, fit(nm))
	text := strings.TrimSpace(e.Display + " " + e.Unit)
	if !e.Known {
		text = "--"
	}
	if m.Type == "file" && (text == "" || text == "NONE") {
		text = "No file"
	}
	r.mono(x0, 52.5+dy, cutTo(unPM(asciiOnly(text)), bw, func(s string) float64 { return monoW(s, vsz, 0) }), ink, vsz, 500, -1)
	const bh = 5.6
	y := 63 + dy
	if m.Type == "file" {
		u.stripFile(img, r, image.Rect(int(x0), int(58+dy), int(x0+bw), int(82+dy)), key, m, p, cm, keys)
		return
	}
	n := optionCount(m)
	kind := rowKindOf(m)
	if kind == rowFact {
		return
	}
	if (kind == rowSwitch || kind == rowList || kind == rowStepper) && n > 1 && float64(n)*5 <= bw+2 {
		gap := math.Min(2.5, 0.25*bw/float64(n))
		sw := (bw - gap*float64(n-1)) / float64(n)
		at := optionOf(m, u.vals[u.valKey(p, key)], e.Known)
		for i := 0; i < n; i++ {
			c := csTrack
			if i == at && !(kind == rowSwitch && i == 0) {
				c = val
			} else if i == at {
				c = csFaint
			}
			r.plate(x0+float64(i)*(sw+gap), y, sw, bh, math.Min(bh/2, sw/2), c, c, csNone)
		}
	} else {
		r.plate(x0, y, bw, bh, bh/2, csTrack, csTrack, csNone)
		if e.Known {
			f := math.Max(0, math.Min(1, e.Frac))
			switch {
			case kind == rowList || kind == rowSwitch:
				tw := math.Max(6, bw/float64(max(1, n)))
				r.plate(x0+f*(bw-tw), y, tw, bh, bh/2, val, val, csNone)
			case bipolar(m):
				mid := bipolarMid(m)
				a, b := math.Min(f, mid), math.Max(f, mid)
				r.plate(x0+a*bw, y, math.Max(1.5, (b-a)*bw), bh, math.Min(bh/2, math.Max(0.7, (b-a)*bw/2)), val, val, csNone)
				r.plate(x0+mid*bw-0.6, y-2, 1.2, bh+4, 0.6, csFaint, csFaint, csNone)
			case f > 0.004:
				r.plate(x0, y, math.Max(bh, f*bw), bh, bh/2, val, val, csNone)
			}
		}
	}
	if e.HasRange && e.RangeHi-e.RangeLo >= 0.004 {
		r.plate(x0+e.RangeLo*bw, y+bh+2, math.Max(2, (e.RangeHi-e.RangeLo)*bw), 1.7, 0.85, cPMod, cPMod, csNone)
	}
	if e.HasMod {
		r.plate(x0+e.ModLo*bw, y-3.4, math.Max(2, (e.ModHi-e.ModLo)*bw), 1.4, 0.7, alpha(cMod, 0.85), alpha(cMod, 0.85), csNone)
		for _, f := range e.Voices {
			r.plate(x0+f*bw-0.6, y-4.4, 1.2, bh+6, 0.6, csInk, csInk, csNone)
		}
	}
	if e.HasNow && math.Abs(e.Now-e.Frac) > 0.003 && len(e.Voices) == 0 {
		nx := x0 + math.Max(0, math.Min(1, e.Now))*bw
		r.plate(nx-1.2, y-3, 2.4, bh+6, 1.2, cMod, cMod, csNone)
	}
	g := picGrip{X: x0 + math.Max(0, math.Min(1, e.Frac))*bw, Y: y + bh/2, Zone: image.Rect(int(x), 26, int(x+w), 87), KX: key, SX: 1 / math.Max(20, bw), Tap: true}
	if n := optionCount(m); n > 1 && m.Type != "float" { // a choice of a few: an option every 40 points at most
		g.SX = math.Max(g.SX, 1/(40*float64(n-1)))
	}
	grip(img, g)
}

func csInst(hot bool) color.NRGBA {
	if hot {
		return csHot
	}
	return colInst
}

// bipolar: a control that swings about a middle where it does nothing
func bipolar(m *paramMeta) bool {
	if m == nil || m.Max <= m.Min || m.Type == "enum" {
		return false
	}
	if mid := -m.Min / (m.Max - m.Min); m.Min < 0 && m.Max > 0 && mid > 0.25 && mid < 0.75 {
		return true // (-60 to 6 dB is a level, not a swing)
	}
	return m.Bipolar
}

func bipolarMid(m *paramMeta) float64 {
	if m.Min < 0 && m.Max > 0 {
		return -m.Min / (m.Max - m.Min)
	}
	return 0.5
}

// stripMix: the levels of several sources, a bar each under the other
func (u *surface) stripMix(img *image.NRGBA, r *opRec, box image.Rectangle, g picGroup, cm *compMeta, vals map[string]ovValue, touched string) {
	n := g.end - g.start
	x0, w := float64(box.Min.X), float64(box.Dx())
	rowH := math.Min(15, float64(box.Dy())/float64(n))
	const size = 7.8
	fit := func(s string) float64 { return monoW(s, size, 0.08*size) }
	names := make([]string, n)
	lw := 0.0
	for i := range names {
		k := g.keys[itoa(i)]
		if m := cm.Params[k]; m != nil {
			nm := strings.ToUpper(asciiOnly(nameFor(m, 400, u.stripSections()...)))
			for _, tail := range []string{" LEVEL", " LVL", " VOLUME", " VOL", " MIX"} {
				nm = strings.TrimSuffix(nm, tail)
			}
			names[i] = cutTo(nm, w*0.34, fit)
		}
		lw = math.Max(lw, fit(names[i]))
	}
	for i := 0; i < n; i++ {
		k := g.keys[itoa(i)]
		e := vals[k]
		cy := float64(box.Min.Y) + rowH*(float64(i)+0.5) + 1
		hot := k == touched
		ink, c := csDim, lerpColor(csCard, cMod, 0.72)
		if hot {
			ink, c = csInk, colInst
		}
		r.spy(x0, cy+2.8, fit(names[i]), size, -1, names[i])
		r.say(x0, cy+2.8, names[i], ink, size, 500, "m", 0.08*size, -1, fit(names[i]))
		bx, bw := x0+lw+9, w-lw-9
		r.plate(bx, cy-2.1, bw, 4.2, 2.1, csTrack, csTrack, csNone)
		f := math.Max(0, math.Min(1, e.Frac))
		if e.Known && f > 0.004 {
			r.plate(bx, cy-2.1, math.Max(4.2, f*bw), 4.2, 2.1, c, c, csNone)
		}
		if e.HasNow && math.Abs(e.Now-e.Frac) > 0.003 {
			r.plate(bx+math.Max(0, math.Min(1, e.Now))*bw-1.1, cy-4.4, 2.2, 8.8, 1.1, cMod, cMod, csNone)
		}
		grip(img, picGrip{X: bx + f*bw, Y: cy, Zone: image.Rect(int(bx-4), int(cy-rowH/2), int(bx+bw+4), int(cy+rowH/2)), KX: k, SX: 1 / math.Max(20, bw)})
	}
}

// stripFile: a file's sound as its outline (files_view.go), with the places the page's controls have in it
func (u *surface) stripFile(img *image.NRGBA, r *opRec, box image.Rectangle, key string, m *paramMeta, p position, cm *compMeta, keys []string) {
	path := strings.TrimSpace(u.vals[u.valKey(p, key)])
	r.plate(float64(box.Min.X), float64(box.Min.Y), float64(box.Dx()), float64(box.Dy()), 3, csTrack, csTrack, csNone)
	if path == "" {
		return
	}
	af := audioFiles.peek(path, func() { u.dirty.Store(true) })
	if af == nil || af.Peaks == nil {
		return
	}
	drawPeaks(img, box.Inset(2), af.Peaks, cMod, csInk)
}

// ---- the pointer ------------------------------------------------------------------------

// stripPlaces: what the window is told of the strip's places, for the pointer's shape (winview.go, hitMap). Caller
// holds u.mu.
func (u *surface) stripPlaces(press [][4]int, grips []picGrip) map[string]any {
	enc, grab := [][4]int{}, [][]int{}
	keys := u.stripKeys()
	for _, h := range u.strip.hits {
		q := [4]int{int(h.x), int(h.y), int(math.Ceil(h.w)), int(math.Ceil(h.h))}
		switch {
		case h.kind == "enc":
			if h.i < len(keys) && keys[h.i] != "" {
				enc = append(enc, q)
			}
		case h.kind == "tab" && h.i == u.strip.tab: // (where one is already)
		case h.kind == "dot" && h.i == u.strip.comp:
		default:
			press = append(press, q)
		}
	}
	for _, g := range grips {
		if len(g.Path) > 0 {
			grab = append(grab, pathRects(g.Path)...)
		} else if g.Zone.Empty() {
			grab = append(grab, []int{int(math.Round(g.X)), int(math.Round(g.Y))})
		} else {
			grab = append(grab, []int{g.Zone.Min.X, g.Zone.Min.Y, g.Zone.Dx(), g.Zone.Dy()})
		}
	}
	var none [8]bool
	return map[string]any{"top": none, "bot": none, "enc": none, "segs": [][4]int{}, "press": press, "turn": enc, "grab": grab, "knobs_y": scrH, "top_h": 0, "bot_y": scrH}
}

// stripPress: a press on a place of the strip that is no control: true, it was one
func (u *surface) stripPress(kind string, i int) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	switch kind {
	case "tab":
		if i != u.strip.tab {
			u.stripGo(i)
		}
	case "comp":
		u.stripStep(i)
	case "dot":
		u.stripToComp(i)
	case "name":
		u.pick = &rowPick{comps: true, scroll: -1}
		u.dirty.Store(true)
	default:
		return false
	}
	return true
}

// way: how far a held pointer turned a control since the last word of it: up or to the right is more, whichever way
// the hand goes mostly (settled in the first points, and again only after a clear turn)
func (w *winView) way(ev winEvent) float64 {
	if w.u.look != lookStrip {
		return -ev.DY
	}
	tx, ty := math.Abs(ev.X-w.tapX), math.Abs(ev.Y-w.tapY)
	switch {
	case w.axis == 0 && math.Max(tx, ty) < gripStill:
		return 0
	case w.axis == 0 && tx > ty:
		w.axis = 1
	case w.axis == 0:
		w.axis = 2
	}
	if w.axis == 1 {
		return ev.DX
	}
	return -ev.DY
}
