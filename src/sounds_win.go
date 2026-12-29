package main

// sounds_win.go: a device's sounds in its window (docs/PUNG-MACOS.md, "The
// device's window").
//
// The sound browser is one (sounds_view.go): what it holds, how a sound is
// heard before it is kept and how the one from before comes back are the
// same wherever it is shown. On a Push the hands go through it with the jog
// wheel, a level at a time. A pointer has no levels: in a window the sources,
// the banks and the sounds stand side by side and each is pressed where it
// is. That is this file: the browser drawn for a pointer, what a press, the
// wheel and the keys do in it, and the two ways into it that a window has
// beside the Push's own (the jog's press, which is Enter).
//
// The owner settled it in a mockup (2026-11-29): the window stays exactly
// the panel; the list takes the panel's place and its size; it looks the
// same for every instrument; the way in is Enter, a tag over the panel's
// corner while the pointer is in the window, and a double click on a front
// panel's picture.
//
//   in the list
//   a press on a source, a bank           that source, that bank (COLLECTIONS: a collection)
//   a press on a sound                    it is heard (auditioned), as where the jog rests
//   a second press on it (a double click), or Enter     it is kept, and the panel is back
//   Escape                                the sound from before, and the panel is back
//   the other button on a sound           its menu (collections, tags, save, rename, delete)
//   the wheel                             the sounds' columns
//   the arrow keys                        a sound up or down, a column left or right
//   FILTER, SEARCH (the head's right)     as the Push's upper buttons 6 and 7
//   TAGS, COLLECT (the foot's right)      the sound's tags, its collections
//   a letter typed                        the search, the list following as it is typed
//
//   the filter, the tags and the collections are the Push's (sounds_tagview.go,
//   sounds_collview.go): the same state, the same words, the same edits; what
//   differs is only where a press lands. In the filter the sources' column is
//   the groups, the banks' the group's values, the first column of sounds the
//   narrower ones. A sound's tags and COLLECT are the Push's screens, their
//   cards and buttons pressed where they are drawn.
//
//   over the panel
//   the tag's name, Enter, a double click on a front panel's picture     the list
//   the tag's arrows                      the sound before, the next one: kept at once
//   the tag's SAVE                        the sound saved in one press (quicksave.go); it says UNDO for a while
//
// A panel without a picture of its own (Pung's pages) has no place for the
// double click: there every column is its control, and a double click is
// that control's default.

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
)

// the list's layout on the 960 x 160 screen
const (
	swSrcW  = 118                       // the sources' column
	swBankW = 118                       // the banks'
	swGridX = swSrcW + swBankW          // where the sounds begin
	swHeadY = 13                        // the head line's baseline
	swTop   = 21                        // the first row
	swRowH  = 17                        //
	swRows  = 7                         // rows of sounds
	swColW  = 181                       // a column of sounds
	swCols  = (scrW - swGridX) / swColW // four
	swFootY = 142                       // the foot's rule
	// the buttons at the head's right end (FILTER, SEARCH: the Push's upper
	// buttons 6 and 7) and at the foot's (TAGS, COLLECT: the sound's)
	swBtnW = 74
	swBtnH = 15
	swBtnY = 3
)

var (
	swGround = color.NRGBA{23, 22, 20, 255}
	swRule   = color.NRGBA{44, 42, 39, 255}
	swAt     = color.NRGBA{46, 43, 39, 255}
	swOff    = color.NRGBA{78, 75, 70, 255} // what would leave nothing, a button that does nothing now
	swQuiet  = color.NRGBA{111, 106, 97, 255}
	swText   = color.NRGBA{163, 158, 148, 255}
	swChosen = color.NRGBA{255, 138, 31, 255} // Pung's orange, whatever the instrument
	swInk    = color.NRGBA{26, 18, 6, 255}
	swInkDim = color.NRGBA{90, 50, 4, 255}
)

// pointerShown: the view is drawn for a device's window, not for a Push
// (a window's frames shown on a Push are the Push's: face.go)
func (u *surface) pointerShown() bool { return u.win != nil && !u.pushShown() }

// swCount: how many sounds a source holds, as far as it is known (-1: not)
func (sb *sbState) swCount(src int) int {
	if sb.m == nil {
		return -1
	}
	v := sb.m.v
	switch src {
	case srcFactory:
		if v.Factory == nil {
			return 0
		}
		return totalOf(v.Factory, false) // (all its banks', not the open one's; -1 until each is known)
	case srcUser:
		if n := totalOf(v.Factory, true); n > 0 {
			return len(v.User) + n
		}
		return len(v.User)
	case srcFavs:
		if l := sb.collList(); len(l) > 0 {
			return len(l) // (the collections: what each holds is in the bank column)
		}
		return len(v.Favourites)
	case srcNetwork:
		return len(sb.m.net)
	}
	return len(v.Recent)
}

// swCountWith: countWith, once per filter and model
func (sb *sbState) swCountWith(g, tag string) int {
	k := fmt.Sprintf("%p|%d|%d|%v|%s", sb.m, sb.source, sb.ubank, sb.combined(), sb.filterKey())
	if sb.winCntK != k || sb.winCnt == nil {
		sb.winCnt, sb.winCntK = map[string]int{}, k
	}
	ck := g + "\x00" + tag
	n, ok := sb.winCnt[ck]
	if !ok {
		n = sb.countWith(g, tag)
		sb.winCnt[ck] = n
	}
	return n
}

// swBankFirst: the first bank row shown, the current one in view
func (sb *sbState) swBankFirst() int {
	if !sb.hasBanks() {
		return 0
	}
	at := max(0, sb.bankAt())
	return max(0, min(at-sb.nRows()/2, len(sb.bankRows())-sb.nRows()))
}

// swGrid: where the sounds' columns begin and how many there are. In the
// filter the first is the narrower tags' (as the Push's encoder 4 is beside
// the list), and the list follows in the others.
func (sb *sbState) swGrid() (x0, cols int) {
	if sb.strip {
		x, n := sb.ssGrid()
		return int(x), n
	}
	if sb.fview {
		return swGridX + swColW, swCols - 1
	}
	return swGridX, swCols
}

// swShow: the sounds' columns moved so that the cursor is among them
func (sb *sbState) swShow() {
	_, cols := sb.swGrid()
	col := sb.cursor[sb.source] / sb.nRows()
	if col < sb.winCol {
		sb.winCol = col
	}
	if col >= sb.winCol+cols {
		sb.winCol = col - cols + 1
	}
	sb.swClamp()
}

func (sb *sbState) swClamp() {
	_, cols := sb.swGrid()
	all := (len(sb.rows()) + sb.nRows() - 1) / sb.nRows()
	sb.winCol = max(0, min(sb.winCol, all-cols))
}

// swVals: the filter's group's values, None first; swKids: the narrower
// ones of the value picked, All first (none: the value has none)
func (sb *sbState) swVals() []string {
	return append([]string{""}, sb.groupValuesFor(tagFilterGroups[sb.fg])...)
}

func (sb *sbState) swKids() []string {
	p := sb.picks[tagFilterGroups[sb.fg]]
	if p == "" {
		return nil
	}
	kids := sb.groupKidsFor(broadOf(p))
	// (its column has no wheel: where a kind has more finer ones than rows, those with the most sounds; the Push has all)
	if most := sb.nRows() - 1; len(kids) > most {
		by := slices.Clone(kids)
		slices.SortStableFunc(by, func(a, b string) int { return sb.countWith(tagGroup(b), b) - sb.countWith(tagGroup(a), a) })
		by = by[:most]
		kids = slices.DeleteFunc(kids, func(t string) bool { return !slices.Contains(by, t) && t != p })
	}
	if len(kids) == 0 {
		return nil
	}
	return append([]string{broadOf(p)}, kids...)
}

// swValsShow: the values' column moved so that the pick is in it
func (sb *sbState) swValsShow() {
	vals := sb.swVals()
	at := indexOf(vals, broadOf(sb.picks[tagFilterGroups[sb.fg]]))
	sb.winFV = max(0, min(at-sb.nRows()/2, len(vals)-sb.nRows()))
}

// ---- what a press does where ----------------------------------------------

// swHit: a place a press does something, and what (soundsWinAt)
type swHit struct {
	r    image.Rectangle
	what string
	i    int
}

// swBtn: a button of the window's own, drawn where it is pressed
type swBtn struct {
	swHit
	label string
	lit   bool // open (the filter, the search)
	mark  bool // something of it stands (picks, letters; the sound is in a collection)
	on    bool // it does something now
}

func swBox(x, y, w, h int) image.Rectangle { return image.Rect(x, y, x+w, y+h) }

// swHeadBtns: FILTER, and SEARCH (CLEAR in the filter), as over the Push's
// upper buttons 6 and 7
func (sb *sbState) swHeadBtns() []swBtn {
	x2 := scrW - 8 - swBtnW
	x1 := x2 - 6 - swBtnW
	f := swBtn{swHit: swHit{swBox(x1, swBtnY, swBtnW, swBtnH), "filter", 0}, label: "FILTER", lit: sb.fview, mark: len(sb.picks) > 0, on: true}
	if len(sb.picks) > 0 && !sb.fview {
		f.label = fmt.Sprintf("FILTER %d", len(sb.picks))
	}
	s := swBtn{swHit: swHit{swBox(x2, swBtnY, swBtnW, swBtnH), "search", 0}, label: "SEARCH", lit: sb.se != nil, on: true}
	switch {
	case sb.fview:
		s.what, s.label, s.on = "clear", "CLEAR", sb.filtering()
	case sb.se == nil && strings.TrimSpace(sb.q) != "":
		s.label, s.mark = fitLabel(`"`+strings.ToUpper(strings.TrimSpace(sb.q))+`"`, swBtnW-10), true
	}
	return []swBtn{f, s}
}

// swFootBtns: TAGS and COLLECT for the sound at the cursor (its menu has them too)
func (u *surface) swFootBtns() []swBtn {
	sb := u.sb
	row, ok := u.sbRow(sb)
	x2 := scrW - 8 - swBtnW
	x1 := x2 - 6 - swBtnW
	y, h := swFootY+3, scrH-swFootY-5
	return []swBtn{
		{swHit: swHit{swBox(x1, y, swBtnW, h), "tags", 0}, label: "TAGS",
			on: ok && (row.ref.Source == "user" || row.ref.Source == "factory")},
		{swHit: swHit{swBox(x2, y, swBtnW, h), "collect", 0}, label: "COLLECT",
			mark: ok && len(row.colls) > 0, on: u.sbActionOn(actFav)},
	}
}

// swOffer: the tag the search's letters fit, as a button to press (it is the
// filter's then), at the head's right before FILTER
func (sb *sbState) swOffer() (swBtn, string, bool) {
	if sb.se == nil {
		return swBtn{}, "", false
	}
	t := sb.searchOffer(string(sb.se.r))
	if t == "" {
		return swBtn{}, "", false
	}
	l := fitLabel("TAG: "+strings.ToUpper(tagLeaf(t)), 150)
	w := textWidth(l, nil) + 14
	x := sb.swHeadBtns()[0].r.Min.X - 10 - w
	return swBtn{swHit: swHit{swBox(x, swBtnY, w, swBtnH), "offer", 0}, label: l, mark: true, on: true}, t, true
}

// swHits: every place a press does something now (the menu's items aside:
// soundsWinAt). The drawing puts things where these say. Caller holds u.mu.
func (u *surface) swHits() []swHit {
	sb := u.sb
	var hs []swHit
	add := func(r image.Rectangle, what string, i int) { hs = append(hs, swHit{r, what, i}) }
	btn := func(i int) image.Rectangle { return swBox(i*colW+7, botY+3, colW-14, scrH-botY-6) }
	switch {
	case sb.tv != nil: // a sound's tags: the Push's screen, its cards and its buttons pressed where they are
		tv := sb.tv
		if tv.add {
			for i := range tagGroupsLive {
				add(swBox(i*colW, 0, colW, topH), "addgroup", i)
			}
			list := addable(tv)
			first := addFirst(tv, len(list))
			for i := 0; i < 5 && first+i < len(list); i++ {
				add(swBox(8, sbListTop+i*sbRowH, scrW-22, sbRowH-2), "addrow", first+i)
			}
			add(btn(7), "tbtn", 27)
			return hs
		}
		first := cardsFirst(tv.cur, len(tv.rows))
		for i := 0; i < 4 && first+i < len(tv.rows); i++ {
			add(swBox(8+i*(tagCardW+10), 34, tagCardW, 96), "card", first+i)
		}
		for i, a := range tagScreenActions {
			if a != "" && tv.actionOn(i) {
				add(btn(i), "tbtn", 20+i) // (the lower row: 20 on, DONE 27)
			}
		}
		return hs
	case sb.cv != nil: // COLLECT: the same
		cv := sb.cv
		list := cv.list()
		n := len(list) + 1
		first := cardsFirst(cv.cur, n)
		for i := 0; i < 4 && first+i < n; i++ {
			add(swBox(8+i*(tagCardW+10), 40, tagCardW, 74), "card", first+i)
		}
		for i, a := range collectActions {
			if a != "" && cv.actionOn(list, i) {
				add(btn(i), "tbtn", 20+i) // (the lower row: 20 on, DONE 27)
			}
		}
		return hs
	}
	if sb.strip { // the strip's own places (sounds_strip.go)
		return u.ssHits()
	}
	for _, b := range sb.swHeadBtns() {
		if b.on {
			hs = append(hs, b.swHit)
		}
	}
	if b, _, ok := sb.swOffer(); ok {
		hs = append(hs, b.swHit)
	}
	for _, b := range u.swFootBtns() {
		if b.on {
			hs = append(hs, b.swHit)
		}
	}
	row := func(r int) int { return swTop + r*swRowH }
	if sb.fview { // the filter: its groups, the group's values, the narrower ones
		for i := range tagFilterGroups {
			add(swBox(0, row(i), swSrcW-1, swRowH), "group", i)
		}
		vals := sb.swVals()
		for r := 0; r < swRows && sb.winFV+r < len(vals); r++ {
			add(swBox(swSrcW, row(r), swBankW-1, swRowH), "value", sb.winFV+r)
		}
		for r := range sb.swKids() {
			if r < swRows {
				add(swBox(swGridX, row(r), swColW-1, swRowH), "kid", r)
			}
		}
	} else {
		for i := range sourceNames {
			add(swBox(0, row(i), swSrcW-1, swRowH), "src", i)
		}
		switch {
		case sb.combined(): // what the filter and the search stand on: a press opens it there
			r := 0
			for gi, g := range tagFilterGroups {
				if sb.picks[g] != "" && r < swRows {
					add(swBox(swSrcW, row(r), swBankW-1, swRowH), "pick", gi)
					r++
				}
			}
			if strings.TrimSpace(sb.q) != "" && sb.se == nil && r < swRows {
				add(swBox(swSrcW, row(r), swBankW-1, swRowH), "query", 0)
			}
		case sb.hasBanks():
			first, n := sb.swBankFirst(), len(sb.bankRows())
			for r := 0; r < swRows && first+r < n; r++ {
				add(swBox(swSrcW, row(r), swBankW-1, swRowH), "bank", first+r)
			}
		}
	}
	x0, cols := sb.swGrid()
	n := len(sb.rows())
	for c := 0; c < cols; c++ {
		for r := 0; r < swRows; r++ {
			if i := (sb.winCol+c)*swRows + r; i < n {
				add(swBox(x0+c*swColW, row(r), swColW-2, swRowH), "sound", i)
			}
		}
	}
	return hs
}

// swPress: where a press does something, for the pointer's shape (hitMap).
// Caller holds u.mu.
func (u *surface) swPress() [][4]int {
	out := [][4]int{}
	if m := u.sb.menu; m != nil {
		_, n := menuShown(m)
		mx, my := scrW-360-24, sbListTop+2
		return append(out, [4]int{mx, my + 18, 360, n * 20})
	}
	for _, h := range u.swHits() {
		out = append(out, [4]int{h.r.Min.X, h.r.Min.Y, h.r.Dx(), h.r.Dy()})
	}
	return out
}

// soundsWinAt: what of the list is at a place, and which: "menu" (an item of
// the open menu, -1 beside it), or one of swHits' (a source, a bank, a sound,
// a button, a value of the filter, a card ...), or "". Caller holds u.mu.
func (u *surface) soundsWinAt(x, y int) (string, int) {
	sb := u.sb
	if sb == nil || x < 0 || x >= scrW || y < 0 || y >= scrH {
		return "", -1
	}
	if m := sb.menu; m != nil { // (drawSoundMenu's card)
		w := 360
		mx, my := scrW-w-24, sbListTop+2
		first, n := menuShown(m)
		if x >= mx && x < mx+w && y >= my+18 && y < my+18+n*20 {
			return "menu", first + (y-my-18)/20
		}
		return "menu", -1
	}
	p := image.Pt(x, y)
	for _, h := range u.swHits() {
		if p.In(h.r) {
			return h.what, h.i
		}
	}
	return "", -1
}

// ---- drawing ----------------------------------------------------------------

// drawSoundsWin: the browser in a device's window. Caller holds u.mu.
func (u *surface) drawSoundsWin(img *image.NRGBA) {
	sb := u.sb
	rect(img, 0, 0, scrW, scrH, swGround)
	switch { // a sound's tags, COLLECT: the Push's own screens, pressed where they are
	case sb.tv != nil:
		u.drawTagScreen(img)
		return
	case sb.cv != nil:
		u.drawCollect(img)
		return
	}
	if sb.strip = stripOf(img); sb.strip { // the strip look's browser, at the same places (sounds_strip.go)
		u.drawSoundsStrip(img)
		return
	}
	x0, _ := sb.swGrid()
	rect(img, swSrcW-1, 0, 1, swFootY, swRule)
	rect(img, swGridX-1, 0, 1, swFootY, swRule)
	if x0 != swGridX {
		rect(img, x0-1, 0, 1, swFootY, swRule)
	}
	rect(img, 0, swFootY, scrW, 1, swRule)
	if sb.fview {
		u.swDrawFilter(img)
	} else {
		u.swDrawSources(img)
		u.swDrawBanks(img)
	}
	u.swDrawHead(img)
	u.swDrawSounds(img)
	if sb.menu != nil {
		u.drawSoundMenu(img, swChosen)
	}
	u.swDrawFoot(img)
}

func swDrawBtn(img *image.NRGBA, b swBtn) {
	r := b.r
	base := r.Min.Y + r.Dy()/2 + 5
	switch {
	case b.lit:
		rect(img, r.Min.X, r.Min.Y, r.Dx(), r.Dy(), swChosen)
		label(img, r.Min.X+r.Dx()/2, base, b.label, swInk, 0)
	case !b.on:
		frameRect(img, r.Min.X, r.Min.Y, r.Dx(), r.Dy(), swRule)
		label(img, r.Min.X+r.Dx()/2, base, b.label, swOff, 0)
	case b.mark:
		frameRect(img, r.Min.X, r.Min.Y, r.Dx(), r.Dy(), swChosen)
		label(img, r.Min.X+r.Dx()/2, base, b.label, cFg, 0)
	default:
		frameRect(img, r.Min.X, r.Min.Y, r.Dx(), r.Dy(), swQuiet)
		label(img, r.Min.X+r.Dx()/2, base, b.label, swText, 0)
	}
}

// swDrawSources: the sources; while a filter or a search stands the list is
// every source's at once, and the one lit is the filter's Source pick, as the
// Push's upper row is then
func (u *surface) swDrawSources(img *image.NRGBA) {
	sb := u.sb
	label(img, 10, swHeadY, "SOURCE", swQuiet, -1)
	chosen, picked := sb.source, -1
	if sb.combined() {
		chosen, picked = -1, indexOr(sourceTags, sb.picks["Source"])
	}
	for i, s := range sourceNames {
		y := swTop + i*swRowH
		col := swText
		n := sb.swCount(i)
		if sb.combined() && sb.m != nil {
			if n = sb.swCountWith("Source", sourceTags[i]); n == 0 && i != picked {
				col = swOff // (it would leave nothing)
			}
		}
		if i == chosen || i == picked {
			rect(img, 0, y, swSrcW-1, swRowH, swAt)
			col = cFg
		}
		if i == picked { // the filter's pick: Pung's orange at its edge
			rect(img, 0, y, 2, swRowH, swChosen)
		}
		label(img, 10, y+12, s, col, -1)
		if n >= 0 {
			label(img, swSrcW-10, y+12, fmt.Sprint(n), swQuiet, 1)
		}
	}
}

// swDrawBanks: the banks of the source shown (COLLECTIONS: the collections),
// or, while a filter or a search stands, what it stands on
func (u *surface) swDrawBanks(img *image.NRGBA) {
	sb := u.sb
	x := swSrcW + 10
	if sb.combined() {
		var on []string
		for _, g := range tagFilterGroups {
			if t := sb.picks[g]; t != "" {
				on = append(on, strings.ToUpper(sb.pickLabel(t)))
			}
		}
		if q := strings.TrimSpace(sb.q); q != "" && sb.se == nil {
			on = append(on, `"`+strings.ToUpper(q)+`"`)
		}
		if len(on) == 0 {
			return
		}
		label(img, x, swHeadY, "FILTERED BY", swQuiet, -1)
		for r, s := range on {
			if r < swRows {
				label(img, x, swTop+r*swRowH+12, fitLabel(s, swBankW-20), cFg, -1)
			}
		}
		return
	}
	what := "BANK"
	if sb.source == srcFavs {
		what = "COLLECTION"
	}
	label(img, x, swHeadY, what, swQuiet, -1)
	banks := sb.bankRows()
	if len(banks) == 0 {
		return
	}
	colls := sb.collList()
	at, first := sb.bankAt(), sb.swBankFirst()
	for i := 0; i < swRows && first+i < len(banks); i++ {
		y := swTop + i*swRowH
		col := swText
		if first+i == at {
			rect(img, swSrcW, y, swBankW-1, swRowH, swAt)
			col = cFg
		}
		if sb.source == srcFavs && first+i < len(colls) { // a collection: its colour, its name, what it holds here
			c := colls[first+i]
			rect(img, x, y+5, 7, 7, collColour(c.Colour))
			ns := fmt.Sprint(sb.collHere(c))
			label(img, swGridX-10, y+12, ns, swQuiet, 1)
			label(img, x+12, y+12, fitLabel(strings.ToUpper(c.Name), swGridX-10-textWidth(ns, nil)-6-(x+12)), col, -1)
			continue
		}
		room := swGridX - 10 - x
		if n := banks[first+i].Count; n >= 0 { // how many it holds
			label(img, swGridX-10, y+12, fmt.Sprint(n), swQuiet, 1)
			room -= textWidth(fmt.Sprint(n), nil) + 6
		}
		label(img, x, y+12, fitLabel(swBank(banks[first+i].Name), room), col, -1)
	}
}

// swDrawFilter: the filter as the Push's (encoders 2, 3 and 4): the groups,
// the group's values with None first, the narrower ones; a press picks, one
// a group; what would leave nothing is greyed
func (u *surface) swDrawFilter(img *image.NRGBA) {
	sb := u.sb
	label(img, 10, swHeadY, "FILTER", swQuiet, -1)
	for i, g := range tagFilterGroups {
		y := swTop + i*swRowH
		col := swText
		if i == sb.fg {
			rect(img, 0, y, swSrcW-1, swRowH, swAt)
			col = cFg
		}
		s := filterGroupLabel(g)
		if sb.picks[g] != "" {
			s = "* " + s // (a group with a pick: Ableton's dot; the screen's face has none)
		}
		label(img, 10, y+12, fitLabel(s, swSrcW-16), col, -1)
	}
	g := tagFilterGroups[sb.fg]
	pick := sb.picks[g]
	label(img, swSrcW+10, swHeadY, fitLabel(filterGroupLabel(g), swBankW-16), swQuiet, -1)
	vals := sb.swVals()
	sb.winFV = max(0, min(sb.winFV, len(vals)-swRows))
	value := func(x, w, y int, t, s string, lit bool) {
		col := swText
		n := sb.swCountWith(g, t)
		if lit {
			rect(img, x-10, y, w, swRowH, swAt)
			rect(img, x-10, y, 2, swRowH, swChosen)
			col = cFg
		} else if n == 0 && t != "" {
			col = swOff
		}
		ns := ""
		if t != "" {
			ns = fmt.Sprint(n)
			label(img, x+w-20, y+12, ns, swQuiet, 1)
		}
		label(img, x, y+12, fitLabel(s, w-24-textWidth(ns, nil)), col, -1)
	}
	for r := 0; r < swRows && sb.winFV+r < len(vals); r++ {
		t := vals[sb.winFV+r]
		s := "NONE"
		if t != "" {
			s = strings.ToUpper(sb.pickLabel(t))
		}
		value(swSrcW+10, swBankW-1, swTop+r*swRowH, t, s, t == broadOf(pick))
	}
	if len(vals) > swRows { // where in the values the column is
		h := swRows * swRowH
		bh := max(8, h*swRows/len(vals))
		rect(img, swGridX-3, swTop+(h-bh)*sb.winFV/max(1, len(vals)-swRows), 1, bh, swQuiet)
	}
	if kids := sb.swKids(); len(kids) > 0 {
		label(img, swGridX+10, swHeadY, "NARROWER", swQuiet, -1)
		for r, t := range kids {
			if r >= swRows {
				break
			}
			s := "ALL"
			if r > 0 {
				s = strings.ToUpper(tagLeaf(t))
			}
			value(swGridX+10, swColW-1, swTop+r*swRowH, t, s, t == pick)
		}
	}
}

// swDrawHead: the list's head: how many, the cursor's sound and whether it
// is heard; in the filter its picks in one line; in the search its letters;
// FILTER and SEARCH at the right
func (u *surface) swDrawHead(img *image.NRGBA) {
	sb := u.sb
	btns := sb.swHeadBtns()
	right := btns[0].r.Min.X - 12
	x0, _ := sb.swGrid()
	x := x0 + 10
	rows := sb.rows()
	switch {
	case sb.se != nil: // the search: the letters, a caret, how many fit, the tag they fit
		label(img, x, swHeadY, "SEARCH", swQuiet, -1)
		x += textWidth("SEARCH", nil) + 10
		q := string(sb.se.r)
		label(img, x, swHeadY, q, cFg, -1)
		x += textWidth(q, nil) + 1
		rect(img, x, swHeadY-9, 6, 11, swChosen)
		x += 16
		says := fmt.Sprintf("%d SOUNDS FIT", len(rows))
		if len(rows) == 1 {
			says = "1 SOUND FITS"
		}
		if strings.TrimSpace(q) == "" {
			says = "TYPE A FEW LETTERS OF A NAME OR A TAG"
		}
		if b, _, ok := sb.swOffer(); ok {
			right = b.r.Min.X - 12
			swDrawBtn(img, b)
		}
		label(img, x, swHeadY, fitLabel(says, right-x), swQuiet, -1)
	case sb.fview: // the picks, in one line (Ableton's: "Preset, Pad, Analog")
		head := fmt.Sprintf("%d PRESETS", len(rows))
		label(img, x, swHeadY, head, swQuiet, -1)
		x += textWidth(head, nil) + 16
		var picked []string
		for _, g := range tagFilterGroups {
			if t := sb.picks[g]; t != "" {
				picked = append(picked, sb.pickLabel(t))
			}
		}
		if q := strings.TrimSpace(sb.q); q != "" {
			picked = append(picked, `"`+strings.ToUpper(q)+`"`)
		}
		line, lc := "NOTHING CHOSEN", swQuiet
		if len(picked) > 0 {
			line, lc = strings.ToUpper(strings.Join(picked, ", ")), cFg
		}
		label(img, x, swHeadY, fitLabel(line, right-x), lc, -1)
	default:
		u.swDrawNow(img, x, right)
	}
	for _, b := range btns {
		swDrawBtn(img, b)
	}
}

// swDrawNow: how many, and the cursor's sound: the one you have, heard, or
// coming
func (u *surface) swDrawNow(img *image.NRGBA, x, right int) {
	sb := u.sb
	rows := sb.rows()
	head := "PRESETS"
	if sb.m != nil {
		head = fmt.Sprintf("%d PRESETS", len(rows))
	}
	label(img, x, swHeadY, head, swQuiet, -1)
	x += textWidth(head, nil) + 16
	var applied *soundRef
	if sb.m != nil && sb.dev != nil {
		sb.dev.snd.mu.Lock()
		if sb.dev.snd.applied != nil {
			a := *sb.dev.snd.applied
			applied = &a
		}
		sb.dev.snd.mu.Unlock()
	}
	cr := sb.current()
	row, ok := u.sbRow(sb)
	if !ok {
		return
	}
	now := swName(row)
	if row.num > 0 { // (its number says which, where its name is not known yet)
		now = fmt.Sprintf("%03d %s", row.num, now)
	}
	if row.tag != "" && (sb.source != srcFactory || sb.combined()) {
		now = row.tag + "  " + now
	} else if row.yours {
		now = bankLabel(row.ref.Bank) + "  " + now
	} else if sb.source == srcFactory && sb.m.v.Factory != nil && sb.m.v.Factory.Bank != "" {
		now = bankLabel(sb.m.v.Factory.Bank) + "  " + now
	}
	state := ""
	switch {
	case cr != nil && cr.same(row.ref):
		state = "THE PRESET YOU HAVE"
		if sb.m.v.Edited {
			state = "THE PRESET YOU HAVE, EDITED"
		}
	case applied != nil && applied.same(row.ref):
		state = "HEARING IT, NOT KEPT YET"
	default:
		state = "COMING"
	}
	room := right - x - textWidth(state, nil) - 14
	if room > 40 {
		now = fitLabel(now, room)
		label(img, x, swHeadY, now, cFg, -1)
		x += textWidth(now, nil) + 14
	}
	col := cMod
	if cr != nil && cr.same(row.ref) {
		col = swQuiet
	}
	label(img, x, swHeadY, fitLabel(state, right-x), col, -1)
}

// swDrawSounds: the sounds in columns, each with its number, its name, its
// tags (Pung's suggestions in the device's colour, a person's word in grey,
// as on the Push), its collections' colours and its star
func (u *surface) swDrawSounds(img *image.NRGBA) {
	sb := u.sb
	rows := sb.rows()
	cur := sb.cursor[sb.source]
	if !sb.winSeen && len(rows) > 0 { // (opened: the cursor's column is among those shown)
		sb.winSeen = true
		sb.swShow()
	}
	sb.swClamp()
	x0, cols := sb.swGrid()
	mid := (x0 + scrW) / 2
	switch {
	case sb.m == nil:
		label(img, mid, 84, "READING THE PRESETS", swQuiet, 0)
		return
	case len(rows) == 0 && sb.combined():
		label(img, mid, 84, "NO SOUND FITS", swQuiet, 0)
		return
	case len(rows) == 0:
		label(img, mid, 84, fitLabel(emptyText(sb), scrW-x0-24), swQuiet, 0)
		return
	}
	cr := sb.current()
	sc := mixColor(slotColor(u.slot), 0.8)
	for c := 0; c < cols; c++ {
		for r := 0; r < swRows; r++ {
			i := (sb.winCol+c)*swRows + r
			if i >= len(rows) {
				break
			}
			row := rows[i]
			cx, cy := x0+c*swColW, swTop+r*swRowH
			num, name, star, tags, people := swQuiet, swText, swChosen, sc, swQuiet
			switch {
			case i == cur && !sb.fresh:
				rect(img, cx, cy, swColW-2, swRowH, swChosen)
				num, name, star, tags, people = swInkDim, swInk, swInkDim, swInkDim, swInkDim
			case cr != nil && cr.same(row.ref): // the one from before, where Escape leads back to
				frameRect(img, cx, cy, swColW-2, swRowH, swQuiet)
				name = cFg
			}
			if row.num > 0 {
				label(img, cx+36, cy+12, fmt.Sprintf("%03d", row.num), num, 1)
			}
			right := cx + swColW - 10
			if row.fav {
				label(img, right, cy+12, "*", star, 1)
				right -= 12
			}
			marks := 0 // its collections (Favourites is the star): a colour each, two at most
			for _, id := range row.colls {
				if id == collFavourites || marks == 2 {
					continue
				}
				if cl, ok := sb.collByID(id); ok {
					rect(img, right-6, cy+5, 6, 6, collColour(cl.Colour))
					right -= 9
					marks++
				}
			}
			if marks > 0 {
				right -= 3
			}
			n := swName(row)
			// its tags, in what the name leaves of the cell (the name keeps at
			// least a dozen letters): both words, or the first, never a cut word
			if words, by := tagWords(row); len(words) > 0 {
				room := right - (cx + 44) - min(textWidth(n, nil), 84) - 7
				t := strings.Join(words, ", ")
				if textWidth(t, nil) > room {
					t = words[0]
				}
				if textWidth(t, nil) <= room {
					col := tags
					if by {
						col = people
					}
					label(img, right, cy+12, t, col, 1)
					right -= textWidth(t, nil) + 7
				}
			}
			if row.name == "" && (i != cur || sb.fresh) {
				name = swQuiet // not heard yet: the number says which, and no name is guessed
			}
			label(img, cx+44, cy+12, fitLabel(n, right-(cx+44)), name, -1)
		}
	}
	// where in the list the columns shown are
	if all := (len(rows) + swRows - 1) / swRows; all > cols {
		tx, tw := x0+10, scrW-x0-20
		rect(img, tx, swFootY-3, tw, 1, swRule)
		bw := max(12, tw*cols/all)
		rect(img, tx+(tw-bw)*sb.winCol/max(1, all-cols), swFootY-3, bw, 1, swQuiet)
	}
}

// swDrawFoot: what a press and the keys do here, and the sound's TAGS and COLLECT
func (u *surface) swDrawFoot(img *image.NRGBA) {
	sb := u.sb
	hints := [][2]string{{"CLICK", "HEAR IT"}, {"DOUBLE CLICK OR ENTER", "KEEP IT"}, {"ESC", "THE PRESET YOU HAD"}, {"RIGHT CLICK", "MORE"}, {"TYPE", "SEARCH"}}
	switch {
	case sb.se != nil:
		hints = [][2]string{{"TYPE", "LETTERS OF A NAME OR A TAG"}, {"ENTER", "DONE"}, {"ESC", "NO SEARCH"}, {"DOUBLE CLICK", "KEEP A PRESET"}}
	case sb.fview:
		hints = [][2]string{{"CLICK", "PICK, AGAIN: NONE"}, {"DOUBLE CLICK", "KEEP A PRESET"}, {"ESC", "CLOSE THE FILTER"}, {"TYPE", "SEARCH"}}
	}
	btns := u.swFootBtns()
	fx, end := 10, btns[0].r.Min.X-10
	for _, h := range hints {
		if fx+textWidth(h[0]+" "+h[1], nil) > end {
			break
		}
		label(img, fx, swFootY+13, h[0], swText, -1)
		fx += textWidth(h[0], nil) + 7
		label(img, fx, swFootY+13, h[1], swQuiet, -1)
		fx += textWidth(h[1], nil) + 18
	}
	for _, b := range btns {
		swDrawBtn(img, b)
	}
}

// swBank: a bank's name in its narrow column: without a file's ending, which
// says nothing and costs the place of what tells one bank from the next
// (Dexed: "SynprezFM_01.syx" beside "SynprezFM_02.syx")
func swBank(name string) string {
	b := bankLabel(name)
	if i := strings.LastIndex(b, "."); i > 0 && len(b)-i <= 5 && !strings.Contains(b[i:], " ") {
		b = b[:i]
	}
	return b
}

// swName: a sound's name as the list writes it
func swName(r sbRow) string {
	if r.name == "" {
		return "-"
	}
	return strings.ToUpper(asciiOnly(r.name))
}

// ---- the pointer and the keys ------------------------------------------------

// winSounds: what the pointer or a key did while the list is shown.
func (u *surface) winSounds(w *winView, ev winEvent, x, y int) {
	u.mu.Lock()
	defer u.mu.Unlock()
	sb := u.sb
	if sb == nil || u.view != "sounds" {
		return
	}
	defer u.wake()
	switch {
	case sb.tv != nil:
		u.winTags(w, ev, x, y)
		return
	case sb.cv != nil:
		u.winCollect(w, ev, x, y)
		return
	}
	to := func(i int) { // the cursor on a sound: it is heard where the cursor rests
		if i == sb.cursor[sb.source] && !sb.fresh {
			return
		}
		sb.cursor[sb.source], sb.confirm = i, ""
		u.sbAudition()
	}
	if sb.strip { // a press on a list is a tap, or the way of a finger that scrolls it (sounds_strip.go)
		switch ev.E {
		case "down":
			sb.drag = nil
			if what, _ := u.soundsWinAt(x, y); sb.ssDown(ev, what) {
				return
			}
		case "move":
			u.ssMove(ev)
			return
		case "leave":
			sb.drag = nil
			return
		case "up":
			d := sb.drag
			sb.drag = nil
			if d == nil || d.moved {
				return
			}
			ev = d.ev // (it did not move: the press it was)
			x, y = int(math.Floor(ev.X)), int(math.Floor(ev.Y))
		}
	}
	switch ev.E {
	case "down":
		what, i := u.soundsWinAt(x, y)
		switch what {
		case "menu":
			if i < 0 {
				sb.menu = nil
				break
			}
			sb.menu.cur = i
			u.sbMenuChoose()
		case "src":
			if sb.combined() { // every source at once: a source is the filter's Source pick, as on the Push
				u.toggleSource(i)
				sb.winCol = 0
				break
			}
			sb.source, sb.level, sb.confirm, sb.winCol, sb.fresh = i, lvSound, "", 0, i != sb.source || sb.fresh
			sb.swShow()
			u.sbSourceOpened()
		case "bank":
			if at := max(0, sb.bankAt()); i != at {
				u.sbBank(i - at)
				sb.winCol = 0
			}
		case "sound":
			if ev.B == 2 || ev.Ctrl { // the other button: the sound's menu
				to(i)
				u.sbOpenMenu()
				break
			}
			if ev.Clicks >= 2 && i == sb.cursor[sb.source] { // the second press on it: kept
				u.swAgain(true)
				break
			}
			if sb.strip {
				u.swSearchDone(false) // (a sound pressed: the search is done, its letters stand)
				if _, cr := u.ssHearing(); !sb.fresh && i == sb.cursor[sb.source] && !u.ssHeard() {
					if row, ok := u.sbRow(sb); ok && (cr == nil || !cr.same(row.ref)) {
						u.sbAudition() // the one the list opened on, or a search left: a press hears it too
					}
				}
			}
			to(i)
		case "keep":
			u.swAgain(true)
		case "back":
			u.swAgain(false)
		case "clearq": // the search's letters gone
			if sb.se != nil {
				u.swSearchDone(true)
			} else {
				sb.q = ""
				sb.cursor[sb.source], sb.winCol = 0, 0
			}
		case "collect":
			u.sbAction(actFav, true)
		case "tags":
			if row, ok := u.sbRow(sb); ok {
				u.openTagScreen(row)
			}
		case "filter":
			u.swSearchDone(false)
			u.sbTagButton(107, true) // FILTER: open or closed
			if sb.fview {
				sb.swValsShow()
			}
			sb.winCol = 0
		case "clear":
			u.sbTagButton(108, true) // CLEAR, in the filter
			sb.winCol = 0
		case "search":
			if sb.se != nil {
				if !sb.strip { // (in a strip it is a field: pressed again one is still in it)
					u.swSearchDone(false)
				}
				break
			}
			u.sbTagButton(108, true) // SEARCH: the letters standing are its start
		case "offer": // the tag the letters fit: into the filter
			if _, t, ok := sb.swOffer(); ok {
				u.searchButton(25)
				sb.fg = max(0, indexOr(tagFilterGroups, tagGroup(t)))
				sb.swValsShow()
				sb.winCol = 0
			}
		case "group":
			sb.fg = i
			sb.swValsShow()
		case "value":
			g := tagFilterGroups[sb.fg]
			if vals := sb.swVals(); i < len(vals) {
				t := vals[i]
				if sb.picks[g] == t { // pressed again: none
					t = ""
				}
				u.setPick(g, t)
				sb.winCol = 0
			}
		case "kid":
			if kids := sb.swKids(); i < len(kids) {
				u.setPick(tagFilterGroups[sb.fg], kids[i])
				sb.winCol = 0
			}
		case "pick": // what the filter stands on: the filter, at that group
			sb.fview, sb.fg = true, i
			sb.swValsShow()
			sb.winCol = 0
		case "query":
			u.sbTagButton(108, true)
		}
	case "wheel":
		w.jogAcc += ev.DY / winJogPx
		var n int
		if n, w.jogAcc = whole(w.jogAcc); n == 0 {
			break
		}
		switch what, _ := u.soundsWinAt(x, y); {
		case sb.menu != nil:
			sb.menu.cur = max(0, min(len(sb.menu.items)-1, sb.menu.cur+n))
		case what == "value" || (sb.fview && !sb.strip && x >= swSrcW && x < swGridX):
			sb.winFV = max(0, min(sb.winFV+n, len(sb.swVals())-sb.nRows()))
		case what == "bank" && sb.strip:
			u.sbBank(n)
			sb.winCol = 0
		case what == "group":
			sb.fg = max(0, min(len(tagFilterGroups)-1, sb.fg+n))
			sb.swValsShow()
		default:
			sb.winCol += n
			sb.swClamp()
		}
	case "key":
		if !ev.On {
			break
		}
		if sb.menu != nil {
			switch ev.K {
			case "Enter":
				u.sbMenuChoose()
			case "Escape", "ArrowLeft":
				sb.menu = nil
			case "ArrowDown":
				u.sbTurn(1)
			case "ArrowUp":
				u.sbTurn(-1)
			}
			break
		}
		move := func(d int) {
			i := sb.cursor[sb.source] + d
			if sb.fresh { // (none is marked yet: the first step marks the first)
				i = sb.cursor[sb.source]
			}
			if n := len(sb.rows()); n > 0 {
				to(max(0, min(n-1, i)))
				sb.swShow()
			}
		}
		if ch, ok := typed(ev); ok {
			// A letter is the search's only while the search is open (its field pressed, or Command/Control and F): else
			// it is not the list's at all, but the music program's own, or Pung's keyboard in the Rack, both of which play
			// notes with the letters (the owner, 2026-12-22: a sound chosen was to be played, and the search opened instead)
			if sb.se != nil {
				u.swType(ch)
			}
			break
		}
		if r := []rune(ev.K); len(r) == 1 && (r[0] == 'f' || r[0] == 'F') && (ev.Meta || ev.Ctrl) {
			if sb.se == nil && !sb.fview {
				u.sbTagButton(108, true) // SEARCH, as in every program
			}
			break
		}
		switch ev.K {
		case "Backspace", "Delete":
			if sb.se != nil {
				u.swUntype()
			}
		case "Enter":
			if sb.se != nil { // the letters stand on the list; a second Enter keeps the sound
				u.swSearchDone(false)
				break
			}
			u.closeSounds(true)
		case "Escape":
			switch {
			case sb.se != nil: // the search gone, as a computer's field empties
				u.swSearchDone(true)
			case sb.fview: // one level back: the filter closes, its picks stand
				sb.fview = false
				sb.winCol = 0
			default:
				u.closeSounds(false)
			}
		case "ArrowDown":
			move(1)
		case "ArrowUp":
			move(-1)
		case "ArrowRight":
			move(sb.nRows())
		case "ArrowLeft":
			move(-sb.nRows())
		}
	}
}

// typed: the key is a letter typed (a window sends what a key wrote, as it is)
func typed(ev winEvent) (rune, bool) {
	if ev.Meta || ev.Ctrl {
		return 0, false
	}
	r := []rune(ev.K)
	if len(r) != 1 || r[0] < ' ' || r[0] == 0x7f {
		return 0, false
	}
	return r[0], true
}

// swType: a letter into the search (opened by it, with the letters standing
// on the list): the list follows at once, as the letters stand. Caller holds u.mu.
func (u *surface) swType(ch rune) {
	sb := u.sb
	ch = unicode.ToUpper(ch)
	if indexRune(searchChars, ch) < 0 || (ch == ' ' && (sb.se == nil || len(sb.se.r) == 0)) {
		return
	}
	if sb.se == nil {
		sb.se = &searchScreen{r: []rune(strings.ToUpper(strings.TrimSpace(sb.q)))}
	}
	if len(sb.se.r) < 24 {
		sb.se.r = append(sb.se.r, ch)
	}
	u.swSearchLetters()
}

func (u *surface) swUntype() {
	sb := u.sb
	if n := len(sb.se.r); n > 0 {
		sb.se.r = sb.se.r[:n-1]
	}
	u.swSearchLetters()
}

// swSearchLetters: the search's letters as the list's search now (the Push
// sets them on DONE; a keyboard shows what they leave as they are typed)
func (u *surface) swSearchLetters() {
	sb := u.sb
	sb.q = strings.ToLower(strings.TrimSpace(string(sb.se.r)))
	sb.cursor[sb.source], sb.winCol = 0, 0
}

// swSearchDone: the search closed, its letters standing on the list (gone:
// none). Caller holds u.mu.
func (u *surface) swSearchDone(gone bool) {
	sb := u.sb
	if sb.se == nil {
		return
	}
	if gone {
		sb.se.r = nil
	}
	u.swSearchLetters()
	sb.se = nil
}

// winTags: a sound's tags, pressed where they are: a card is the cursor (a
// second click on a suggestion confirms it), the lower row's buttons are
// theirs, Enter confirms, Delete removes, Escape is DONE. Caller holds u.mu.
func (u *surface) winTags(w *winView, ev winEvent, x, y int) {
	sb := u.sb
	tv := sb.tv
	switch ev.E {
	case "down":
		what, i := u.soundsWinAt(x, y)
		switch what {
		case "card":
			if ev.Clicks >= 2 && i == tv.cur && i < len(tv.rows) && tv.rows[i].Kind != tagByYou {
				u.tagScreenButton(20)
				break
			}
			tv.cur = i
		case "tbtn":
			u.tagScreenButton(byte(i))
		case "addgroup":
			u.tagScreenButton(byte(102 + i))
		case "addrow":
			tv.addCur = i
			u.tagScreenButton(94)
		}
	case "wheel":
		w.jogAcc += ev.DY / winJogPx
		var n int
		if n, w.jogAcc = whole(w.jogAcc); n != 0 {
			for ; n != 0; n -= sign(n) {
				u.sbTagTurn(-1, sign(n))
			}
		}
	case "key":
		if !ev.On {
			break
		}
		switch ev.K {
		case "ArrowDown", "ArrowRight":
			u.sbTagTurn(-1, 1)
		case "ArrowUp", "ArrowLeft":
			u.sbTagTurn(-1, -1)
		case "Enter":
			if tv.add {
				u.tagScreenButton(94)
			} else {
				u.tagScreenButton(20) // CONFIRM
			}
		case "Backspace", "Delete":
			if !tv.add {
				u.tagScreenButton(21) // REMOVE
			}
		case "Escape":
			u.tagScreenButton(27) // DONE (out of ADD TAG first)
		}
	}
}

// winCollect: COLLECT, pressed where it is: a click chooses a collection, a
// click on the chosen one puts the sound in or takes it out, + NEW COLLECTION
// names a new one with it in; the lower row's buttons are theirs. Caller
// holds u.mu.
func (u *surface) winCollect(w *winView, ev winEvent, x, y int) {
	cv := u.sb.cv
	switch ev.E {
	case "down":
		what, i := u.soundsWinAt(x, y)
		switch what {
		case "card":
			if i == cv.cur || i == len(cv.list()) {
				cv.cur = i
				u.collectButton(94) // in or out; on + NEW COLLECTION, a new one
				break
			}
			cv.cur = i
		case "tbtn":
			u.collectButton(byte(i))
		}
	case "wheel":
		w.jogAcc += ev.DY / winJogPx
		var n int
		if n, w.jogAcc = whole(w.jogAcc); n != 0 {
			u.collectTurn(n)
		}
	case "key":
		if !ev.On {
			break
		}
		switch ev.K {
		case "ArrowDown", "ArrowRight":
			u.collectTurn(1)
		case "ArrowUp", "ArrowLeft":
			u.collectTurn(-1)
		case "Enter":
			u.collectButton(94)
		case "Escape":
			u.collectButton(27) // DONE
		}
	}
}

// ---- the name editor in a window: the keyboard types -------------------------

// winNameKey: a key in the name editor (a new collection's name, Save As,
// Rename): letters typed at the caret, Backspace and Delete, the arrows,
// Enter is DONE, Escape CANCEL. Caller holds u.mu.
func (u *surface) winNameKey(ev winEvent) {
	ed := u.edOf()
	if ed == nil || !ev.On {
		return
	}
	ch, isCh := typed(ev)
	switch ev.K {
	case "Backspace", "Delete", "ArrowLeft", "ArrowRight", "Enter", "Escape":
	default:
		if !isCh {
			return // (Shift on its way to a capital, and the like: nothing yet)
		}
	}
	fresh := !ed.typed
	ed.typed = true
	if fresh { // the name chosen whole: a letter replaces it, the arrows go to its ends
		ed.kb = len(ed.r)
		switch ev.K {
		case "Backspace", "Delete":
			ed.r, ed.kb = nil, 0
			u.edSync()
			return
		case "ArrowLeft":
			ed.kb = 0
			u.edSync()
			return
		}
		if isCh {
			ed.r, ed.kb = nil, 0
		}
	}
	ed.kb = max(0, min(ed.kb, len(ed.r)))
	if isCh {
		if indexRune(nameChars, ch) >= 0 && len(ed.r) < 64 {
			ed.r = append(ed.r[:ed.kb], append([]rune{ch}, ed.r[ed.kb:]...)...)
			ed.kb++
		}
		u.edSync()
		return
	}
	switch ev.K {
	case "Backspace":
		if ed.kb > 0 {
			ed.r = append(ed.r[:ed.kb-1], ed.r[ed.kb:]...)
			ed.kb--
		}
	case "Delete":
		if ed.kb < len(ed.r) {
			ed.r = append(ed.r[:ed.kb], ed.r[ed.kb+1:]...)
		}
	case "ArrowLeft":
		ed.kb = max(0, ed.kb-1)
	case "ArrowRight":
		ed.kb = min(len(ed.r), ed.kb+1)
	case "Enter":
		u.edButton(27, true) // DONE
		return
	case "Escape":
		u.edButton(26, true) // CANCEL
		return
	}
	u.edSync()
}

// edSync: the Push's cursor (the letter last turned, the eight under the
// encoders) follows the keyboard's caret, so that the buttons and the
// encoders act where the keyboard is
func (u *surface) edSync() {
	ed := u.edOf()
	ed.cur = max(0, min(ed.kb-1, len(ed.r)-1))
	if ed.cur < ed.win {
		ed.win = ed.cur
	} else if ed.cur > ed.win+7 {
		ed.win = ed.cur - 7
	}
}

// edFollow: after a press or a turn in the editor (its buttons, its
// encoders), the keyboard's caret goes where the Push's cursor is
func (ed *nameEd) edFollow() {
	ed.typed = true
	ed.kb = min(len(ed.r), ed.cur+1)
}

// ---- over the panel: the tag, and the sound before and after --------------

// the tag's place: under the upper buttons' row, at the screen's right
const (
	swTagY = topH + 3
	swTagH = 15
	swTagA = 16 // an arrow's cell
	swTagS = 38 // SAVE's
)

// soundTag: what the tag says of the device's preset ("PRESETS" while it has
// no name yet). Caller holds u.mu.
func (u *surface) soundTag() string {
	t := u.soundTitle()
	if t == "" {
		return "PRESETS"
	}
	if d, _ := u.pungDevice(); d != nil {
		d.snd.mu.Lock()
		c := d.snd.current
		d.snd.mu.Unlock()
		if c != nil && c.Source == "factory" {
			t = fmt.Sprintf("%03d  %s", c.Index+1, t)
		}
	}
	return fitLabel(asciiOnly(t), 220)
}

// drawSoundTag: the tag over the panel's corner while the pointer is in the
// window: the sound before, the sound's name (the way into the list), the
// next one. Caller holds u.mu.
func (u *surface) drawSoundTag(img *image.NRGBA) {
	t := u.soundTag()
	nw := textWidth(t, nil) + 14
	x := scrW - 5 - swTagA - nw - swTagA
	u.tagR = [4]image.Rectangle{
		image.Rect(x, swTagY, x+swTagA, swTagY+swTagH),
		image.Rect(x+swTagA, swTagY, x+swTagA+nw, swTagY+swTagH),
		image.Rect(x+swTagA+nw, swTagY, scrW-5, swTagY+swTagH),
		image.Rect(x-4-swTagS, swTagY, x-4, swTagY+swTagH),
	}
	sv := u.tagR[3]
	rect(img, sv.Min.X, sv.Min.Y, sv.Dx(), sv.Dy(), color.NRGBA{18, 17, 16, 255})
	frameRect(img, sv.Min.X, sv.Min.Y, sv.Dx(), sv.Dy(), color.NRGBA{58, 55, 51, 255})
	label(img, sv.Min.X+sv.Dx()/2, swTagY+11, strings.ToUpper(u.saveSays()), cFg, 0)
	rect(img, x, swTagY, scrW-5-x, swTagH, color.NRGBA{18, 17, 16, 255})
	frameRect(img, x, swTagY, scrW-5-x, swTagH, color.NRGBA{58, 55, 51, 255})
	rect(img, x+swTagA, swTagY+1, 1, swTagH-2, color.NRGBA{58, 55, 51, 255})
	rect(img, x+swTagA+nw, swTagY+1, 1, swTagH-2, color.NRGBA{58, 55, 51, 255})
	label(img, x+swTagA/2, swTagY+11, "<", swText, 0)
	label(img, x+swTagA+nw/2, swTagY+11, t, cFg, 0)
	label(img, x+swTagA+nw+swTagA/2, swTagY+11, ">", swText, 0)
}

// tagShown: the tag is on the frame: a window's device with sounds, its
// panel or pages shown, the pointer in the window. Caller holds u.mu.
func (u *surface) tagShown() bool {
	if u.strip.on { // a strip says it at its foot (strip_row.go, stripSound)
		return u.view == "chain" && u.pick == nil && !u.tagR[0].Empty()
	}
	return u.win != nil && u.winPtr && u.view == "chain" && u.open && u.hasSounds() && !u.ptrOnGrip() && u.pick == nil
}

// soundTagAt: which part of the tag is at a place: -1 the sound before, 0
// the name, 1 the next one, 2 Save; ok false: none. Caller holds u.mu.
func (u *surface) soundTagAt(x, y int) (int, bool) {
	if !u.tagShown() {
		return 0, false
	}
	for i, r := range u.tagR {
		if image.Pt(x, y).In(r) {
			return i - 1, true
		}
	}
	return 0, false
}

// stepRef: the sound n places on from the device's, in the list it is of
// (a bank of the module's, or the player's own), round at its ends.
func stepRef(v soundsView, n int) (soundRef, bool) {
	wrap := func(i, count int) int { return ((i+n)%count + count) % count }
	if c := v.Current; c != nil && c.Source == "user" {
		for i, s := range v.User {
			if s.Name == c.Name {
				return soundRef{Source: "user", Name: v.User[wrap(i, len(v.User))].Name}, true
			}
		}
	}
	if f := v.Factory; f != nil && f.Count > 0 {
		i := f.Index
		if i < 0 { // not known which: the first, or the last going back
			i = map[bool]int{true: -1, false: 0}[n > 0]
		}
		return soundRef{Source: "factory", Bank: f.Bank, Index: wrap(i, f.Count)}, true
	}
	if len(v.User) > 0 {
		return soundRef{Source: "user", Name: v.User[wrap(-1, len(v.User))].Name}, true
	}
	return soundRef{}, false
}

// soundStep: the sound before or after the device's, loaded and kept at
// once (the tag's arrows). Off the input thread: a load is the module's
// time. Presses that come while one loads add up, and the last place counts.
// Caller holds u.mu.
func (u *surface) soundStep(delta int) {
	if u.h == nil || u.h.sounds == nil || !u.hasSounds() {
		return
	}
	d, _ := u.pungDevice()
	if d == nil {
		return
	}
	u.stepPend += delta
	if u.stepBusy {
		return
	}
	u.stepBusy = true
	lib := u.h.sounds
	go func() {
		for {
			u.mu.Lock()
			n := u.stepPend
			u.stepPend = 0
			if n == 0 {
				u.stepBusy = false
				u.editedAt = time.Time{} // (whether it is edited is asked anew)
				u.dirty.Store(true)
				u.mu.Unlock()
				return
			}
			u.mu.Unlock()
			if ref, ok := stepRef(lib.View(d), n); ok {
				lib.Open(d)       //nolint:errcheck // (a module that gives no state: the step is made all the same)
				lib.Keep(d, &ref) //nolint:errcheck
			}
			u.dirty.Store(true)
		}
	}()
}
