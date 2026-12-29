package main

// pushviews.go: the views beside an instrument's pages in the Push's new look (pushlook.go): its presets, their filter, tags, search,
// collections, a name, the files, ASSIGN, and what Pung says where there is nothing to play.
//
// The same models and the same hands as in the Push's own look (sounds_view.go, sounds_tagview.go, sounds_collview.go, files_view.go,
// assign.go): only the drawing is this file's. It is the windows' browser (sounds_strip.go) in its parts, a list a card, what is
// chosen a plate with a colour at its edge, the preset heard with its level moving, laid out for this hardware: the words that are
// pressed over and under their buttons, a list that an encoder turns in that encoder's column, larger type, and rows for the jog wheel.

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	pvTop  = 22.5 // the cards
	pvBot  = 139.0
	pvRowY = 25.5 // a list's first row, and its rows
	pvRowH = 22.2
	pvRows = 5
	pvText = 12.4
)

// ---- parts ---------------------------------------------------------------------------------

// proper: names that keep their capital in a sentence made from the display's capitals
var proper = strings.NewReplacer("live's", "Live's", " live", " Live", "pung's", "Pung's", "pung ", "Pung ", " pung", " Pung", "ableton", "Ableton",
	"lfo a", "LFO A", "lfo b", "LFO B", "lfo", "LFO", "midi", "MIDI", " usb", " USB", "wav", "WAV", "push's", "Push's", "on the push", "on the Push", "this push", "this Push")

// plainly: what the Push's own look says in capitals, as a sentence; anything else as it is
func plainly(s string) string {
	s = strings.TrimSpace(asciiOnly(s))
	if strings.ToUpper(s) != s || strings.ToLower(s) == s {
		return s
	}
	s = proper.Replace(strings.ToLower(s))
	if s == "" {
		return s
	}
	parts := strings.Split(s, ": ")
	for i, p := range parts {
		if i == 0 && p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, ": ")
}

func (r *opRec) pvCard(x, w float64) {
	r.plate(x, pvTop, w, pvBot-pvTop, stripCardR, csCard, csCard, csEdge)
}

// pvPlate: the row chosen: the hands on it (here: brighter, in a ring) or elsewhere
func (r *opRec) pvPlate(x, y, w, h float64, here bool, edge color.NRGBA) {
	bg, ring := csCardOn, csNone
	if here {
		bg, ring = csCell, csFaint
	}
	r.plate(x, y, w, h, 5, bg, bg, ring)
	r.plate(x+0.6, y+h*0.2, 2.6, h*0.6, 1.3, edge, edge, csNone)
}

func pvY(i int) float64 { return pvRowY + float64(i)*pvRowH }

// pvItem: a row of a card's list: a name, what stands at its right
func (r *opRec) pvItem(x, w float64, i int, name, right string, on, here, gone bool, mark color.NRGBA) {
	y := pvY(i)
	if on {
		r.pvPlate(x+3, y, w-6, pvRowH-1, here, colInst)
	}
	ink := csInk2
	switch {
	case on:
		ink = csInk
	case gone:
		ink = csFaint
	}
	base, x0, xr := y+pvRowH/2+3.6, x+12, x+w-11
	if mark.A > 0 {
		r.plate(x0, base-7.6, 7.5, 7.5, 2.2, mark, mark, csNone)
		x0 += 13
	}
	if right != "" {
		xr -= r.mono(xr, base-0.4, right, csDim, 9.4, 500, 1) + 7
	}
	r.sans(x0, base, fitSans(name, xr-x0, pvText), ink, pvText, 600, -1)
}

// pvBar: where in a list of n one is, on the card's edge
func (r *opRec) pvBar(x float64, first, shown, n int) {
	if n <= shown {
		return
	}
	h := pvRows*pvRowH - 6
	bh := math.Max(12, h*float64(shown)/float64(n))
	r.plate(x, pvRowY+2, 2, h, 1, csTrack, csTrack, csNone)
	r.plate(x, pvRowY+2+(h-bh)*float64(first)/float64(max(1, n-shown)), 2, bh, 1, csDim, csDim, csNone)
}

// pvWindow: the first of the rows shown so that cur is among them, in the middle where it can be
func pvWindow(cur, n int) int { return max(0, min(cur-pvRows/2, n-pvRows)) }

type pvWord struct {
	s     string
	state int
	line  color.NRGBA
}

const (
	pvNone  = iota // nothing there
	pvOff          // does nothing now
	pvCan          // can be pressed
	pvIs           // the one shown
	pvPrime        // the thing to do
	pvWarn         // gives something up
)

// pvWords: the words over (up) or under the display's edge, each at its button
func (r *opRec) pvWords(up bool, ws []pvWord) {
	base := 154.0
	if up {
		base = 13
	} else {
		r.plate(0, hwFootY, scrW, scrH-hwFootY, 0, hwHeadBg, hwHeadBg, csNone)
	}
	for i, w := range ws {
		ink, line := hwQuiet, csInk
		switch w.state {
		case pvNone:
			continue
		case pvOff:
			ink = csFaint
		case pvIs, pvPrime:
			ink = csInk
		case pvWarn:
			ink = hexc(0xe08a80)
		}
		if w.line.A > 0 {
			line = w.line
		}
		if w.s != "" {
			r.hwName(i, base, w.s, w.state == pvIs, ink, line)
		}
	}
}

func (r *opRec) pvNote(cx, y float64, s string, w float64) {
	r.sans(cx, y, fitSans(s, w, 12.4), csDim, 12.4, 600, 0)
}

// pvLevel: the preset heard: three bars, moving with it
func (u *surface) pvLevel(r *opRec, right, base float64) {
	l := u.ssLevel()
	for k, f := range []float64{0.55, 1, 0.75} {
		h := 2.4 + 8.2*f*math.Max(0.22, l)
		r.plate(right-9.4+float64(k)*3.8, base-h+0.4, 2.3, h, 1, cMod, cMod, csNone)
	}
}

// ---- the presets ---------------------------------------------------------------------------

func (u *surface) hwSounds(img *image.NRGBA) {
	r, sb := recOf(img), u.sb
	if r == nil || sb == nil {
		return
	}
	switch {
	case sb.tv != nil:
		u.hwTags(r)
		return
	case sb.se != nil:
		u.hwSearch(r)
		return
	case sb.cv != nil:
		if cv := u.collectShown(); cv != nil {
			u.hwCollect(r, cv)
		}
		return
	}
	rows, cur := sb.rows(), sb.cursor[sb.source]
	// the sources, the filter and the search over their buttons
	chosen := sb.source
	if sb.combined() {
		chosen = indexOr(sourceTags, sb.picks["Source"])
	}
	head := make([]pvWord, 7)
	for i, s := range sourceNames {
		head[i] = pvWord{s: s, state: pvCan}
		if i == chosen {
			head[i].state = pvIs
			if sb.level != lvSource || sb.combined() { // (the hands are further in)
				head[i].line = csFaint2
			}
		}
	}
	head[5] = pvWord{s: "FILTER", state: pvCan}
	if n := len(sb.picks); n > 0 {
		head[5] = pvWord{s: "FILTER " + strconv.Itoa(n), state: pvIs, line: colInst}
	}
	if sb.fview {
		head[5].state, head[5].line = pvIs, csInk
	}
	head[6] = pvWord{s: "SEARCH", state: pvCan}
	if sb.fview {
		head[6] = pvWord{s: "CLEAR", state: pvOff}
		if sb.filtering() {
			head[6].state = pvCan
		}
	} else if q := strings.TrimSpace(sb.q); q != "" {
		head[6] = pvWord{s: `"` + q + `"`, state: pvIs, line: colInst}
	}
	r.pvWords(true, head)
	if n := len(rows); n > 0 { // where in the list
		x := scrW - 12.0
		x -= r.mono(x, 13.2, strconv.Itoa(n), csDim, 10, 500, 1)
		x -= r.mono(x, 13.2, "/", csFaint2, 10, 500, 1)
		r.mono(x, 13.2, strconv.Itoa(min(cur+1, n)), csInk, 10, 500, 1)
	}
	x0 := 4.0
	switch {
	case sb.fview && sb.m != nil:
		u.hwFilter(r)
		x0 = 4*colW + 2
	case sb.filtering(): // what the list is narrowed to
		u.hwPicks(r, 4, 2*colW-6)
		x0 = 2*colW + 2
	case sb.hasBanks():
		u.hwBanks(r)
		x0 = 2*colW + 2
	}
	w := scrW - 4 - x0
	r.pvCard(x0, w)
	mid := x0 + w/2
	switch {
	case sb.m == nil:
		r.pvNote(mid, 84, "Reading the presets", w-30)
	case len(rows) == 0 && sb.combined():
		r.pvNote(mid, 84, "No preset fits", w-30)
	case len(rows) == 0:
		first, then, _ := strings.Cut(plainly(emptyText(sb)), ": ")
		if then == "" {
			r.pvNote(mid, 84, first, w-30)
		} else {
			r.sans(mid, 78, fitSans(first, w-30, 13), csInk2, 13, 600, 0)
			r.pvNote(mid, 97, strings.ToUpper(then[:1])+then[1:], w-30)
		}
	default:
		u.hwPresets(r, rows, cur, x0, w)
	}
	if sb.menu != nil {
		u.hwMenu(r)
	}
	foot := make([]pvWord, 8)
	for i, a := range actionNames {
		foot[i] = pvWord{s: a, state: pvOff}
		if u.sbActionOn(i) {
			foot[i].state = pvCan
		}
	}
	if sb.compare {
		foot[actCompare] = pvWord{s: "BEFORE", state: pvIs}
	}
	foot[actCancel].state = pvWarn
	if u.sbActionOn(actLoad) {
		foot[actLoad].state = pvPrime
	}
	r.pvWords(false, foot)
}

// hwPresets: the list, in as many columns as it has room for: the wheel goes down one and on into the next
func (u *surface) hwPresets(r *opRec, rows []sbRow, cur int, x0, w float64) {
	sb := u.sb
	cols := 2
	if w > 800 {
		cols = 3
	}
	if len(rows) <= pvRows {
		cols = 1
	}
	applied, cr := u.ssHearing()
	var loading, failed *soundRef
	if sb.dev != nil {
		d := sb.dev
		d.snd.mu.Lock()
		if d.snd.loading != nil {
			l := *d.snd.loading
			loading = &l
		}
		if d.snd.lastErr != "" && d.snd.target != nil {
			f := *d.snd.target
			failed = &f
		}
		d.snd.mu.Unlock()
	}
	most := 0 // the widest number has its room: a filtered list is not in the order of its numbers
	for i := range rows {
		most = max(most, rows[i].num)
	}
	all := (len(rows) + pvRows - 1) / pvRows
	first := max(0, min(cur/pvRows-(cols-1)/2, all-cols))
	cw := (w - 6) / float64(cols)
	var under image.Rectangle
	if sb.menu != nil {
		under = hwMenuBox(sb.menu)
	}
	for c := 0; c < cols; c++ {
		for j := 0; j < pvRows; j++ {
			i := (first+c)*pvRows + j
			if i >= len(rows) {
				break
			}
			row, x, y, cw := rows[i], x0+3+float64(c)*cw, pvY(j), cw
			if frect(x, y, cw-3, pvRowH-1).Overlaps(under) { // (beside its menu)
				if cw = float64(under.Min.X) - x - 4; cw < 130 {
					continue
				}
			}
			have := cr != nil && cr.same(row.ref)
			heard := applied != nil && applied.same(row.ref) && !sb.compare
			ink, edge := csInk2, csInk
			switch {
			case have:
				ink, edge = csHot, colInst
			case heard:
				ink, edge = csInk, cMod
			}
			if i == cur {
				if !have {
					ink = csInk
				}
				r.pvPlate(x, y, cw-3, pvRowH-1, sb.level == lvSound || sb.combined(), edge)
			}
			base, right := y+pvRowH/2+3.8, x+cw-13
			state, sc := "", csDim
			switch {
			case loading != nil && loading.same(row.ref):
				state, sc = "Loading", cMod
			case failed != nil && failed.same(row.ref) && !heard:
				state, sc = "Could not load", hexc(0xe08a80)
			case heard:
				u.pvLevel(r, right, base)
				right -= 18
			case have && sb.compare:
				state = "Before"
			case have && sb.m.v.Edited:
				state = "Edited"
			}
			if state != "" {
				right -= r.sans(right, base-0.3, state, sc, 10.2, 600, 1) + 9
			}
			if row.fav {
				r.disc(right-3, base-4.2, 3, colInst)
				right -= 12
			}
			marks := 0
			for _, id := range row.colls {
				if id == collFavourites || marks == 3 {
					continue
				}
				if cl, ok := sb.collByID(id); ok {
					cc := collColour(cl.Colour)
					r.plate(right-7, base-7.6, 7, 7, 2.1, cc, cc, csNone)
					right -= 10.5
					marks++
				}
			}
			if marks > 0 {
				right -= 3
			}
			xn := x + 11
			if row.num > 0 {
				nw := monoW(strconv.Itoa(most), 9.4, 0)
				r.mono(xn+nw, base-0.4, strconv.Itoa(row.num), csFaint2, 9.4, 500, 1)
				xn += nw + 9
			}
			name := u.ssSoundName(row)
			if row.name == "" {
				ink = csFaint
			}
			nw := sansW(name, pvText)
			var notes []string // what it is, quietly, where there is room: its tags, else where it is from
			if words, _ := tagWords(row); len(words) > 0 {
				for k := range words {
					words[k] = natural(words[k])
				}
				notes = append(notes, strings.Join(words, ", "), words[0])
			}
			if t := strings.TrimSpace(row.tag); t != "" {
				notes = append(notes, natural(t))
			}
			for _, t := range notes {
				if tw := sansW(asciiOnly(t), 10); tw <= right-xn-nw-14 {
					r.sans(right, base-0.3, t, csFaint2, 10, 600, 1)
					right -= tw + 10
					break
				}
			}
			r.sans(xn, base, fitSans(name, right-xn, pvText), ink, pvText, 600, -1)
		}
	}
	if all > cols {
		tw := w - 20
		bw := math.Max(18, tw*float64(cols)/float64(all))
		r.plate(x0+10+(tw-bw)*float64(first)/float64(all-cols), pvBot-2.4, bw, 1.8, 0.9, csFaint, csFaint, csNone)
	}
}

func (u *surface) hwBanks(r *opRec) {
	sb := u.sb
	const x, w = 4.0, 2*colW - 6.0
	r.pvCard(x, w)
	banks, at, here := sb.bankRows(), sb.bankAt(), sb.level == lvBank
	if here {
		at = sb.bankCur
	}
	var colls []collection
	if sb.source == srcFavs {
		colls = sb.collList()
	}
	first := pvWindow(at, len(banks))
	for i := 0; i < pvRows && first+i < len(banks); i++ {
		b, on := banks[first+i], first+i == at
		n := ""
		if b.Count >= 0 {
			n = strconv.Itoa(b.Count)
		}
		if first+i < len(colls) {
			r.pvItem(x, w, i, colls[first+i].Name, n, on, here, false, collColour(colls[first+i].Colour))
			continue
		}
		r.pvItem(x, w, i, ssBankName(b.Name), n, on, here, false, csNone)
	}
	r.pvBar(x+w-4, first, pvRows, len(banks))
}

// hwPicks: what the list is narrowed to
func (u *surface) hwPicks(r *opRec, x, w float64) {
	sb := u.sb
	r.pvCard(x, w)
	r.caps(x+12, 40, "Filtered by", csDim, 8.8, -1)
	i := 0
	say := func(what, s string) {
		if i < 4 {
			base := pvY(i+1) + pvRowH/2 + 1.6
			nw := r.sans(x+12, base, fitSans(s, w-24, pvText), csInk, pvText, 600, -1)
			if tw := sansW(what, 10); what != "" && tw < w-24-nw-10 {
				r.sans(x+w-11, base-0.3, what, csFaint2, 10, 600, 1)
			}
			i++
		}
	}
	for _, g := range tagFilterGroups {
		if t := sb.picks[g]; t != "" {
			say(natural(filterGroupLabel(g)), sb.pickLabel(t))
		}
	}
	if q := strings.TrimSpace(sb.q); q != "" {
		say("Search", `"`+q+`"`)
	}
	if i == 0 {
		r.sans(x+12, 62, "Nothing yet", csFaint2, pvText, 600, -1)
	}
}

// hwFilter: encoder 2 a group, 3 its tags, 4 the narrower ones: each a list in that encoder's column
func (u *surface) hwFilter(r *opRec) {
	sb := u.sb
	u.hwPicks(r, 4, colW-6)
	g := tagFilterGroups[sb.fg]
	list := func(col int, n, at int, row func(i int) (name, right string, gone, dot bool)) {
		x, w := float64(col*colW)+2, colW-4.0
		r.pvCard(x, w)
		first := pvWindow(at, n)
		for i := 0; i < pvRows && first+i < n; i++ {
			name, right, gone, dot := row(first + i)
			r.pvItem(x, w, i, name, right, first+i == at, true, gone, csNone)
			if dot {
				r.disc(x+w-11, pvY(i)+pvRowH/2-0.5, 2.8, colInst)
			}
		}
		r.pvBar(x+w-4, first, pvRows, n)
	}
	list(1, len(tagFilterGroups), sb.fg, func(i int) (string, string, bool, bool) {
		return natural(filterGroupLabel(tagFilterGroups[i])), "", false, sb.picks[tagFilterGroups[i]] != ""
	})
	count := func(t string) (string, bool) {
		n := sb.countWith(g, t)
		return strconv.Itoa(n), n == 0
	}
	vals := append([]string{""}, sb.groupValuesFor(g)...)
	list(2, len(vals), max(0, indexOf(vals, broadOf(sb.picks[g]))), func(i int) (string, string, bool, bool) {
		if vals[i] == "" {
			return "Any", "", false, false
		}
		n, gone := count(vals[i])
		return sb.pickLabel(vals[i]), n, gone, false
	})
	if p := sb.picks[g]; p == "" || len(sb.groupKidsFor(broadOf(p))) == 0 {
		r.pvCard(3*colW+2, colW-4) // (nothing narrower: encoder 4 rests)
	} else {
		if kids := sb.groupKidsFor(broadOf(p)); len(kids) > 0 {
			col := append([]string{broadOf(p)}, kids...)
			list(3, len(col), max(0, indexOf(col, p)), func(i int) (string, string, bool, bool) {
				n, gone := count(col[i])
				if i == 0 {
					return "All", n, false, false
				}
				return tagLeaf(col[i]), n, gone, false
			})
		}
	}
}

func hwMenuBox(m *sbMenu) image.Rectangle {
	_, n := menuShown(m)
	return frect(scrW-368, pvTop+2, 360, float64(24+n*22))
}

func (u *surface) hwMenu(r *opRec) {
	m := u.sb.menu
	first, n := menuShown(m)
	q := hwMenuBox(m)
	x, y, w, h := float64(q.Min.X), float64(q.Min.Y), float64(q.Dx()), float64(q.Dy())
	r.plate(x-4, y-2, w+8, h+7, 10, alpha(csGround, 0.55), alpha(csGround, 0.55), csNone)
	r.plate(x, y, w, h, 8, csPlate, csCardOn, csCardRng)
	r.sans(x+14, y+15, fitSans(m.of.name, w-80, 11), csDim, 11, 600, -1)
	if len(m.items) > n {
		r.mono(x+w-13, y+15, fmt.Sprintf("%d/%d", m.cur+1, len(m.items)), csDim, 9.6, 500, 1)
	}
	for j, it := range m.items[first : first+n] {
		iy, ink := y+21+float64(j)*22, csInk2
		if first+j == m.cur {
			r.pvPlate(x+5, iy, w-10, 21, true, colInst)
			ink = csInk
		}
		if it.act == actConfirmDelete {
			ink = hexc(0xe08a80)
		}
		r.sans(x+17, iy+14.6, fitSans(plainly(it.label), w-34, pvText), ink, pvText, 600, -1)
	}
}

// ---- tags, search, collections, a name --------------------------------------------------------

// pvHead: a screen of its own: what it is, about what, and what to do
func (r *opRec) pvHead(title, of, hint, err string) {
	x := 12 + r.sans(12, 14.6, title, csInk, 12.4, 700, -1) + 10
	ink := csDim
	if err != "" {
		hint, ink = plainly(err), hexc(0xe08a80)
	}
	right := scrW - 12.0
	if hint != "" {
		right -= r.sans(right, 14.6, fitSans(hint, 520, 11.4), ink, 11.4, 600, 1) + 16
	}
	if of != "" {
		r.sans(x, 14.6, fitSans(of, right-x, 12.4), csDim, 12.4, 600, -1)
	}
}

// pvBox: card i of the four across a screen, two encoders wide each
func (r *opRec) pvBox(i int, filled, here bool, edge color.NRGBA) (x, w float64) {
	x, w = 4+float64(i)*2*colW, 2*colW-8
	bg, ring := csCard, csEdge
	if filled {
		bg, ring = csCardOn, csNone
	}
	if here {
		bg, ring = csCell, csDim
	}
	r.plate(x, 27, w, 100, stripCardR, bg, bg, ring)
	if edge.A > 0 {
		r.plate(x+1, 47, 2.8, 60, 1.4, edge, edge, csNone)
	}
	return x, w
}

// pvDots: which of n cards one is on
func (r *opRec) pvDots(cur, n int) {
	if n <= 4 {
		return
	}
	if n > 40 {
		r.mono(scrW/2, 137, fmt.Sprintf("%d/%d", cur+1, n), csDim, 9.4, 500, 0)
		return
	}
	x := scrW/2 - float64(n-1)*4.5
	for i := 0; i < n; i++ {
		c := csFaint
		if i == cur {
			c = csInk
		}
		r.disc(x+float64(i)*9, 133.5, 2, c)
	}
}

func (u *surface) hwTags(r *opRec) {
	tv := u.sb.tv
	if tv.add {
		head := make([]pvWord, 8)
		for i, g := range tagGroupsLive {
			head[i] = pvWord{s: g, state: pvCan}
			if i == tv.addGroup {
				head[i].state = pvIs
			}
		}
		r.pvWords(true, head)
		x := scrW - 12.0
		x -= r.sans(x, 14.4, fitSans(tv.of.name, 280, 12), csInk, 12, 700, 1) + 7
		r.sans(x, 14.4, "Add a tag to", csDim, 12, 600, 1)
		list := addable(tv)
		const cols = 4
		all := (len(list) + pvRows - 1) / pvRows
		first := max(0, min(tv.addCur/pvRows-1, all-cols))
		for c := 0; c < cols; c++ {
			cx, cw := 2+float64(c)*2*colW, 2*colW-4.0
			r.pvCard(cx, cw)
			for j := 0; j < pvRows; j++ {
				i := (first+c)*pvRows + j
				if i >= len(list) {
					break
				}
				t := list[i][strings.IndexByte(list[i], '|')+1:]
				leaf, broad := tagLeaf(list[i]), ""
				if k := strings.LastIndexByte(t, '|'); k > 0 {
					broad = strings.ReplaceAll(t[:k], "|", " / ")
				}
				if broad != "" && sansW(leaf, pvText)+sansW(broad, 9.4) > cw-40 {
					broad = ""
				}
				r.pvItem(cx, cw, j, leaf, "", i == tv.addCur, true, false, csNone)
				if broad != "" {
					r.sans(cx+cw-11, pvY(j)+pvRowH/2+3.3, broad, csFaint2, 9.4, 600, 1)
				}
			}
		}
		foot := make([]pvWord, 8)
		foot[7] = pvWord{s: "DONE", state: pvPrime}
		r.pvWords(false, foot)
		r.sans(12, 154.4, "Turn the wheel to a tag, press it to add it", csDim, 11, 600, -1)
		return
	}
	r.pvHead("Tags", tv.of.name, "Turn the wheel to choose a tag", tv.err)
	if len(tv.rows) == 0 {
		r.sans(scrW/2, 78, "No tags yet", csInk2, 13, 600, 0)
		r.pvNote(scrW/2, 97, "Its name says nothing Pung knows. Add tag puts one on it.", 700)
	}
	first := cardsFirst(tv.cur, len(tv.rows))
	for i := 0; i < 4 && first+i < len(tv.rows); i++ {
		t := tv.rows[first+i]
		edge, status, sc := colInst, "Yours", csInk2
		switch {
		case t.suggested():
			edge, status, sc = csNone, "Suggested", cMod
		case t.Kind == tagByMaker:
			edge, status = csDim, "Its maker's"
		}
		x, w := r.pvBox(i, !t.suggested(), first+i == tv.cur, edge)
		path := strings.Split(t.Tag, "|")
		r.caps(x+14, 47, cutTo(strings.Join(path[:max(1, len(path)-1)], " / "), w-28, func(s string) float64 { return capsW(s, 8.8) }), csDim, 8.8, -1)
		r.sans(x+14, 70, fitSans(tagLeaf(t.Tag), w-28, 16), csInk, 16, 700, -1)
		r.sans(x+14, 94, status, sc, 11.4, 600, -1)
		if t.Kind != tagByYou {
			r.sans(x+14, 112, fitSans(plainly(t.Why), w-28, 11), csDim, 11, 600, -1)
		}
	}
	r.pvDots(tv.cur, len(tv.rows))
	foot := make([]pvWord, 8)
	for i, a := range tagScreenActions {
		if a == "" {
			continue
		}
		foot[i] = pvWord{s: a, state: pvOff}
		if tv.actionOn(i) {
			foot[i].state = pvCan
		}
	}
	foot[7].state = pvPrime
	r.pvWords(false, foot)
}

// pvField: letters typed: a well, a glass, what stands in it, the caret
func (r *opRec) pvField(x, y, w float64, text, hint, right string) {
	r.plate(x, y, w, 27, 7, csGround, csGround, colInst)
	cy := y + 13.5
	r.arc(x+15, cy-0.8, 4.2, 0, 2*math.Pi, 1.5, csDim)
	r.curve([]float64{x + 18.2, cy + 2.4, x + 21.6, cy + 5.8}, 1.6, csDim, 0, 0)
	xr := x + w - 12
	if right != "" {
		xr -= r.sans(xr, cy+4, right, csDim, 11.4, 600, 1) + 12
	}
	tx := x + 31
	if text == "" {
		r.plate(tx-2, cy-8, 1.8, 16, 0.9, colInst, colInst, csNone)
		r.sans(tx+4, cy+4.4, fitSans(hint, xr-tx, 12.4), csDim, 12.4, 600, -1)
		return
	}
	for sansW(text, 15) > xr-tx-6 && len(text) > 1 { // (its end is what is typed)
		text = text[1:]
	}
	tx += r.sans(tx, cy+5.2, text, csInk, 15, 600, -1)
	if strings.HasSuffix(text, " ") {
		tx += 4
	}
	r.plate(tx+2, cy-8, 1.8, 16, 0.9, colInst, colInst, csNone)
}

func (u *surface) hwSearch(r *opRec) {
	sb := u.sb
	se := sb.se
	q := string(se.r)
	r.pvHead("Search", "every source", "Turn the wheel to a letter, press it to add it", "")
	sb.rows()
	var fits []sbRow
	if strings.TrimSpace(q) != "" {
		for _, row := range sb.all {
			if fitsFilter(row, sb.picks, q, "") {
				fits = append(fits, row)
			}
		}
	}
	n := ""
	if strings.TrimSpace(q) != "" {
		n = fmt.Sprintf("%d %s", len(fits), presetsWord(len(fits)))
	}
	r.pvField(4, 23, scrW-8, natural(strings.ToUpper(strings.TrimLeft(q, " "))), "A few letters of a name or a tag", n)
	const mid, step = scrW / 2.0, 46.0
	for k := -9; k <= 9; k++ {
		ch := searchChars[(se.ch+k+2*len(searchChars))%len(searchChars)]
		s := string(ch)
		if ch == ' ' {
			s = "_"
		}
		x := mid + float64(k)*step
		if k == 0 {
			r.plate(x-17, 55, 34, 32, 7, csCell, csCell, csDim)
			r.mono(x, 78.4, s, csInk, 22, 500, 0)
			r.plate(x-8, 83, 16, 2, 1, colInst, colInst, csNone)
			continue
		}
		c := csInk2
		c.A = uint8(255 * (1 - math.Abs(float64(k))/10.5))
		r.mono(x, 77, s, c, 16, 500, 0)
	}
	for i, row := range fits { // the first of them, as one types
		if i == 8 {
			break
		}
		x, y := 12+float64(i%4)*2*colW, 106+float64(i/4)*20
		nw := r.sans(x, y, fitSans(u.ssSoundName(row), 2*colW-24, pvText), csInk2, pvText, 600, -1)
		if t := natural(strings.TrimSpace(row.tag)); t != "" && sansW(t, 10) < 2*colW-34-nw {
			r.sans(x+nw+8, y, t, csFaint2, 10, 600, -1)
		}
	}
	if n != "" && len(fits) == 0 {
		r.pvNote(mid, 116, "Nothing has these letters", 500)
	}
	foot := make([]pvWord, 8)
	for i, a := range searchActions {
		if a != "" {
			foot[i] = pvWord{s: a, state: pvCan}
			if i < 3 && len(se.r) == 0 {
				foot[i].state = pvOff
			}
		}
	}
	if t := sb.searchOffer(q); t != "" {
		foot[5] = pvWord{s: "TAG " + tagLeaf(t), state: pvIs, line: colInst}
	}
	foot[7].state = pvPrime
	r.pvWords(false, foot)
}

func (u *surface) hwCollect(r *opRec, cv *collectScreen) {
	in, list := cv.in(), cv.list()
	n0 := 0
	for _, on := range in {
		if on {
			n0++
		}
	}
	r.pvHead("Collections", fmt.Sprintf("%s, in %d collection%s", cv.of.name, n0, map[bool]string{true: "", false: "s"}[n0 == 1]), "Press the wheel to put it in or take it out", cv.err)
	n := len(list) + 1
	first := cardsFirst(cv.cur, n)
	for i := 0; i < 4 && first+i < n; i++ {
		j := first + i
		if j == len(list) {
			x, w := r.pvBox(i, false, j == cv.cur, csNone)
			cx := x + w/2
			r.curve([]float64{cx - 8, 66, cx + 8, 66}, 2, csInk2, 0, 0)
			r.curve([]float64{cx, 58, cx, 74}, 2, csInk2, 0, 0)
			r.sans(cx, 98, "New collection", csInk2, 12.4, 600, 0)
			continue
		}
		c := list[j]
		cc := collColour(c.Colour)
		x, w := r.pvBox(i, in[c.ID], j == cv.cur, map[bool]color.NRGBA{true: cc}[in[c.ID]])
		r.plate(x+14, 41, 13, 13, 4, cc, cc, csNone)
		ink := csInk2
		if in[c.ID] {
			ink = csInk
			r.disc(x+w-20, 47.5, 7.5, cc) // it is in it: a tick
			r.curve([]float64{x + w - 23.4, 47.8, x + w - 21, 50.4, x + w - 16.4, 44.8}, 1.8, csGround, 0, 0)
		}
		r.sans(x+14, 78, fitSans(c.Name, w-28, 15), ink, 15, 700, -1)
		r.sans(x+14, 98, fitSans(plainly(cv.count(c)), w-28, 11.4), csDim, 11.4, 600, -1)
		if in[c.ID] {
			r.sans(x+14, 115, "In it", csInk2, 11.4, 600, -1)
		}
	}
	r.pvDots(cv.cur, n)
	foot := make([]pvWord, 8)
	for i, a := range collectActions {
		if a == "" {
			continue
		}
		foot[i] = pvWord{s: a, state: pvOff}
		if cv.actionOn(list, i) {
			foot[i].state = pvCan
		}
	}
	foot[7].state = pvPrime
	r.pvWords(false, foot)
}

func (u *surface) hwNameEd(r *opRec) {
	ed := u.edOf()
	title, of := "Save as", ""
	switch ed.action {
	case "rename":
		title, of = "Rename", ed.of
	case "newcoll":
		title = "New collection"
	case "renamecoll":
		title = "Rename the collection"
	case "newbank":
		title, of = "New bank for", ed.of
	case "renamebank":
		title, of = "Rename the bank", ed.of
	}
	r.pvHead(title, of, "Turn: letter.  Nudge: cursor.  Press: done", "")
	name := string(ed.r)
	r.plate(4, 23, scrW-8, 27, 7, csGround, csGround, csEdge)
	size := 15.0
	for size > 11 && sansW(name, size) > scrW-32 {
		size -= 0.5
	}
	shown := fitSans(name, scrW-32, size)
	if name == "" {
		r.sans(16, 41, "Its name", csFaint2, 13, 600, -1)
	}
	r.sans(16, 41.4, shown, csInk, size, 600, -1)
	if rs := []rune(name); shown == strings.TrimSpace(name) { // the letters the encoders hold
		a, b := min(ed.win, len(rs)), min(ed.win+8, len(rs))
		if w := sansW(string(rs[a:b]), size); w > 0 {
			r.plate(16+sansW(string(rs[:a]), size), 45.6, w, 2, 1, colInst, colInst, csNone)
		}
	}
	for i := 0; i < 8; i++ {
		at, x := ed.win+i, float64(i)*colW
		on := at == ed.cur
		bg, ring := csCard, csEdge
		if on {
			bg, ring = csCell, csDim
		}
		r.plate(x+14, 57, colW-28, 64, 8, bg, bg, ring)
		s, ink := "+", csFaint
		if at < len(ed.r) {
			s, ink = string(ed.r[at]), csInk
			if ed.r[at] == ' ' {
				s, ink = "_", csDim
			}
		}
		r.mono(x+colW/2, 100, s, ink, 32, 500, 0)
		if on {
			r.plate(x+colW/2-14, 113, 28, 2.4, 1.2, colInst, colInst, csNone)
		}
		c := csFaint2
		if on {
			c = csInk2
		}
		r.mono(x+colW/2, 134, strconv.Itoa(at+1), c, 9.4, 500, 0)
	}
	foot := make([]pvWord, 8)
	for i, a := range []string{"SPACE", "DELETE", "CAPS", "CLEAR", "SUGGEST", "", "CANCEL", "DONE"} {
		if a != "" {
			foot[i] = pvWord{s: a, state: pvCan}
		}
	}
	foot[6].state, foot[7].state = pvWarn, pvPrime
	r.pvWords(false, foot)
}

// ---- files --------------------------------------------------------------------------------------

const (
	pfListX = 2*colW + 2.0
	pfInfoX = 5*colW + 2.0
)

func (u *surface) hwFiles(img *image.NRGBA) {
	r, fb := recOf(img), u.fb
	if r == nil || fb == nil {
		return
	}
	switch {
	case fb.ed != nil:
		u.hwNameEd(r)
		return
	case fb.cv != nil:
		u.hwCollect(r, fb.cv)
		return
	}
	head := make([]pvWord, 0, 8)
	for i, p := range fb.places {
		w := pvWord{s: p.Label, state: pvCan}
		switch {
		case i == fb.place && fb.level == fbPlaces:
			w.state = pvIs
		case i == fb.place:
			w.state, w.line = pvIs, csFaint2
		case fb.totals[i] == 0:
			w.state = pvOff
		}
		if len(head) < 8 {
			head = append(head, w)
		}
	}
	r.pvWords(true, head)
	if n := len(fb.rows); n > 0 && len(fb.places) < 8 {
		x := scrW - 12.0
		x -= r.mono(x, 13.2, strconv.Itoa(n), csDim, 10, 500, 1)
		x -= r.mono(x, 13.2, "/", csFaint2, 10, 500, 1)
		r.mono(x, 13.2, strconv.Itoa(fb.cur+1), csInk, 10, 500, 1)
	}
	u.hwFolders(r)
	r.pvCard(pfListX, pfInfoX-pfListX-4)
	mid, w := (pfListX+pfInfoX-4)/2, pfInfoX-pfListX-4
	switch {
	case fb.busy && len(fb.rows) == 0:
		r.pvNote(mid, 84, "Reading", w-24)
	case len(fb.rows) == 0:
		for i, line := range fb.emptyText() {
			ink, size := csInk2, 12.6
			if i > 0 {
				ink, size = csDim, 11.4
			}
			r.sans(mid, 78+float64(i)*18, fitSans(plainly(line), w-20, size), ink, size, 600, 0)
		}
	default:
		u.hwFileList(r)
	}
	u.hwFileInfo(img, r)
	foot := make([]pvWord, 8)
	for i, a := range fbActionNames {
		if a == "" {
			continue
		}
		foot[i] = pvWord{s: a, state: pvOff}
		if u.fbActionOn(i) {
			foot[i].state = pvCan
		}
	}
	if u.fbActionOn(fbPreview) {
		fb.br.mu.Lock()
		on := fb.br.Preview
		fb.br.mu.Unlock()
		if on {
			foot[fbPreview] = pvWord{s: "PREVIEW", state: pvIs, line: cMod}
		}
	}
	if fb.compare {
		foot[fbCompare] = pvWord{s: "BEFORE", state: pvIs}
	}
	foot[fbCancel].state = pvWarn
	if u.fbActionOn(fbLoad) {
		foot[fbLoad].state = pvPrime
	}
	r.pvWords(false, foot)
}

func (u *surface) hwFolders(r *opRec) {
	fb := u.fb
	const x, w = 4.0, 2*colW - 6.0
	r.pvCard(x, w)
	p := fb.places[fb.place]
	here := fb.level == fbPlaces
	if p.ID == placeFavs && len(fb.colls) > 0 {
		at := max(0, min(len(fb.colls)-1, fb.coll))
		first := pvWindow(at, len(fb.colls))
		for i := 0; i < pvRows && first+i < len(fb.colls); i++ {
			c := fb.colls[first+i]
			r.pvItem(x, w, i, c.Name, strconv.Itoa(fileCollCount(fb.m.File, c)), first+i == at, false, false, collColour(c.Colour))
		}
		r.pvBar(x+w-4, first, pvRows, len(fb.colls))
		return
	}
	what := func(n int) string {
		s := "files"
		if fb.m.File.audio() {
			s = "samples"
		}
		if n == 1 {
			s = strings.TrimSuffix(s, "s")
		}
		return s
	}
	if fb.dir == "" || len(fb.sibs) == 0 { // a place's top: what it is, how much it holds
		r.sans(x+14, 50, fitSans(plainly(p.Name), w-28, 14), csInk, 14, 700, -1)
		if n := fb.totals[fb.place]; n >= 0 {
			nw := r.mono(x+14, 86, strconv.Itoa(n), csInk, 24, 500, -1)
			r.sans(x+14+nw+8, 86, what(n), csDim, 12.4, 600, -1)
		}
		if fb.dir != "" {
			r.sans(x+14, 122, fitSans(filepath.Base(fb.dir), w-28, pvText), csInk2, pvText, 600, -1)
		}
		return
	}
	at := 0
	for i, e := range fb.sibs {
		if e.Path == fb.dir {
			at = i
		}
	}
	first := pvWindow(at, len(fb.sibs))
	for i := 0; i < pvRows && first+i < len(fb.sibs); i++ {
		e := fb.sibs[first+i]
		r.pvItem(x, w, i, e.Name, strconv.Itoa(e.Count), first+i == at, here, false, csNone)
	}
	r.pvBar(x+w-4, first, pvRows, len(fb.sibs))
}

// pvFolder: a folder's mark
func (r *opRec) pvFolder(x, base float64, c color.NRGBA) {
	r.plate(x, base-9, 5.6, 4, 1.4, c, c, csNone)
	r.plate(x, base-7.6, 12, 8, 1.8, c, c, csNone)
}

func (u *surface) hwFileList(r *opRec) {
	fb := u.fb
	rows, cur := fb.rows, fb.cur
	first := pvWindow(cur, len(rows))
	x, w := pfListX+3, pfInfoX-pfListX-10
	kind, applied := fb.m.File.kind(), ""
	fb.br.mu.Lock()
	if fb.br.applied != fb.before {
		applied = fb.br.applied
	}
	fb.br.mu.Unlock()
	for i := 0; i < pvRows && first+i < len(rows); i++ {
		f, y, on := rows[first+i], pvY(i), first+i == cur
		playing := !fb.compare && on && (applied == f.Path || fb.dev.previewing()) || fb.compare && f.Path == fb.before
		have := f.Path == fb.before && !f.Dir
		ink, edge := csInk2, csInk
		switch {
		case have:
			ink, edge = csHot, colInst
		case playing:
			edge = cMod
		}
		if on {
			if !have {
				ink = csInk
			}
			r.pvPlate(x, y, w, pvRowH-1, fb.level == fbList, edge)
		}
		base, right := y+pvRowH/2+3.8, x+w-9
		if f.Dir {
			r.pvFolder(x+11, base, csDim)
			r.curve([]float64{right - 4, base - 7.4, right, base - 3.8, right - 4, base - 0.2}, 1.5, csDim, 0, 0)
			right -= 11
			right -= r.mono(right, base-0.4, strconv.Itoa(f.Count), csDim, 9.4, 500, 1) + 8
			r.sans(x+30, base, fitSans(f.Name, right-x-30, pvText), ink, pvText, 600, -1)
			continue
		}
		state, sc := "", csDim
		switch {
		case f.Missing:
			state, ink = "Gone", csFaint
		case playing:
			u.pvLevel(r, right, base)
			right -= 18
		case have:
			state = "Current"
		case f.Convert:
			state = "To WAV"
		}
		if state != "" {
			right -= r.sans(right, base-0.3, state, sc, 10.2, 600, 1) + 9
		}
		if fb.lib.store.isFav(kind, f.Path) {
			r.disc(right-3, base-4.2, 3, colInst)
			right -= 12
		}
		for _, cc := range fb.collColours(f.Path) {
			r.plate(right-7, base-7.6, 7, 7, 2.1, cc, cc, csNone)
			right -= 10.5
		}
		r.sans(x+11, base, fitSans(displayName(f.Name), right-x-11, pvText), ink, pvText, 600, -1)
	}
	r.pvBar(x+w-1, first, pvRows, len(rows))
}

func (u *surface) hwFileInfo(img *image.NRGBA, r *opRec) {
	fb := u.fb
	x, w := pfInfoX, scrW-4-pfInfoX
	r.pvCard(x, w)
	row, ok := fb.row()
	if !ok {
		return
	}
	var where []string
	where = append(where, plainly(fb.places[fb.place].Name))
	if !fb.places[fb.place].Virtual {
		where = append(where, fb.crumbs()...)
	} else if i, root := placeOf(fb.places, row.Path); i >= 0 {
		where = []string{plainly(fb.places[i].Name)}
		if rel, err := filepath.Rel(root, filepath.Dir(row.Path)); err == nil && rel != "." {
			where = append(where, strings.Split(rel, "/")...)
		}
	}
	path := strings.Join(where, " / ")
	for len(where) > 1 && sansW(asciiOnly(path), 10.6) > w-24 { // (its end says more)
		where = where[1:]
		path = ".. / " + strings.Join(where, " / ")
	}
	r.sans(x+12, 131, fitSans(path, w-24, 10.6), csDim, 10.6, 600, -1)
	if row.Dir {
		what := "files"
		if fb.m.File.audio() {
			what = "samples"
		}
		if row.Count == 1 {
			what = strings.TrimSuffix(what, "s")
		}
		r.sans(x+12, 50, fitSans(row.Name, w-24, 14), csInk, 14, 700, -1)
		nw := r.mono(x+12, 86, strconv.Itoa(row.Count), csInk, 24, 500, -1)
		r.sans(x+12+nw+8, 86, what, csDim, 12.4, 600, -1)
		return
	}
	box := image.Rect(int(x)+8, 28, int(x+w)-8, 96)
	r.plate(float64(box.Min.X), float64(box.Min.Y), float64(box.Dx()), float64(box.Dy()), 5, csGround, csGround, csNone)
	mid := float64(box.Min.Y+box.Max.Y) / 2
	switch {
	case row.Missing:
		r.pvNote(x+w/2, mid+4, "This file is no longer there", w-30)
	case fb.af == nil || fb.afPath != row.Path || fb.af.Peaks == nil:
		r.plate(float64(box.Min.X)+6, mid-0.5, float64(box.Dx())-12, 1, 0, csTrack, csTrack, csNone)
		if ext := filepath.Ext(row.Name); !isAudioExt(ext) {
			r.caps(x+w/2, mid-8, strings.TrimPrefix(ext, "."), csDim, 11, 0)
		}
	default:
		r.pvWave(box.Inset(5), fb.af.Peaks)
	}
	var facts []string
	if fb.af != nil && fb.afPath == row.Path && fb.af.Info != nil {
		facts = fb.af.Info.describe()
	}
	if row.Size > 0 {
		facts = append(facts, sizeText(row.Size))
	}
	fx := x + 12
	for i, f := range facts {
		size, ink := 10.6, csDim
		if i == 0 {
			size, ink = 13, csInk
		}
		if fx+monoW(f, size, 0) > x+w-12 {
			break
		}
		fx += r.mono(fx, 113, f, ink, size, 500, -1) + 14
	}
}

// pvWave: a file's outline, filled
func (r *opRec) pvWave(b image.Rectangle, p *wavePeaks) {
	n := len(p.Max)
	if n == 0 || b.Dx() < 8 {
		return
	}
	peak := float32(0)
	for i := range p.Max {
		peak = max(peak, p.Max[i], -p.Min[i])
	}
	mid := float64(b.Min.Y+b.Max.Y) / 2
	r.plate(float64(b.Min.X), mid-0.5, float64(b.Dx()), 1, 0, csTrack, csTrack, csNone)
	if peak < 1e-4 {
		return
	}
	gain := float64(b.Dy()) / 2 / math.Max(float64(peak), 0.05)
	const step = 3 // a bar of two pixels, a gap of one
	soft := lerpColor(csGround, cMod, 0.85)
	for x := 0; x+step <= b.Dx(); x += step {
		from := x * n / b.Dx()
		to := max(from+1, (x+step)*n/b.Dx())
		lo, hi := float32(0), float32(0)
		for i := from; i < to && i < n; i++ {
			lo, hi = min(lo, p.Min[i]), max(hi, p.Max[i])
		}
		y0, y1 := mid-float64(hi)*gain, mid-float64(lo)*gain
		if y1-y0 < 1.4 {
			y0, y1 = mid-0.7, mid+0.7
		}
		r.plate(float64(b.Min.X+x), y0, 2, y1-y0, 1, cMod, soft, csNone)
	}
}

// ---- ASSIGN -------------------------------------------------------------------------------------

func (u *surface) hwAssign(r *opRec, p position, cm *compMeta) {
	home, _, ok := u.assignHome()
	m := u.readModMap(false)
	if !ok || m == nil {
		return
	}
	a := &u.asg
	cols, title, count := u.assignColsPaged(cm, m)
	color1 := srcColor(a.src)
	r.plate(0, 0, scrW, hwHeadH, 0, hwHeadBg, hwHeadBg, csNone)
	r.curve([]float64{15, 6.6, 11.4, 10.2, 15, 13.8}, 1.6, csInk, 0, 0)
	r.sans(22, 14.2, fitSans(p.Name, colW-28, 12), csInk, 12, 700, -1)
	head := make([]pvWord, 7)
	for i, v := range []struct{ name, view string }{{home, ""}, {"MORE", asMore}, {"ROUTES", asRoutes}} {
		head[i+1] = pvWord{s: v.name, state: pvCan}
		if a.view == v.view {
			head[i+1].state = pvIs
		}
	}
	head[modButton] = pvWord{s: "MODULATION", state: pvIs} // (pressed again: back)
	r.pvWords(true, head)
	if u.hasSounds() || u.hw.as {
		r.sans((soundsButton+0.5)*colW, 14.2, "Sounds", csInk, 12, 700, 0)
	}
	// what goes where, over upper 5
	who := m.sourceName(a.src)
	what := "into " + plainly(title)
	switch {
	case a.view == asLFO:
		what = "the whole sound's"
	case a.view == asRoutes || a.view == asMore && len(cols) == 0:
		who, what = "", plainly(title)
	}
	x, right := 4*colW+4.0, 5*colW+14.0
	if count != "" {
		right -= r.mono(right, 14.2, count, csDim, 9.6, 500, 1) + 6
	}
	if who != "" {
		r.disc(x+3, 10, 3, color1)
		x += 11
		x += r.sans(x, 14.2, fitSans(who, right-x, 11.6), csInk, 11.6, 700, -1) + 5
	}
	if right-x > 24 {
		r.sans(x, 14.2, fitSans(what, right-x, 11.6), csDim, 11.6, 600, -1)
	}
	if a.view == asLFO {
		u.hwLFO(r)
	} else if len(cols) == 0 {
		r.pvNote(scrW/2, 84, plainly(title), 800)
	}
	short := map[string]int{}
	for _, c := range cols {
		if mm := cm.Params[c.key]; mm != nil {
			short[strings.ToUpper(stripName(mm, colW-10, 12, u.stripSections()...))]++
		}
	}
	for i := 0; i < 8 && i < len(cols); i++ {
		key, src := cols[i].key, cols[i].src
		mm, free := cm.Params[key], m.knobless(cm, key)
		if key == "" || mm == nil && !free {
			continue
		}
		cx := (float64(i) + 0.5) * colW
		nc, vc := u.hwInk(i)
		f, e := 0.5, ovValue{Known: true, Frac: 0.5}
		name := m.Names[key]
		if !free {
			f = math.Max(0, math.Min(1, mm.frac(u.vals[u.valKey(p, key)])))
			e = ovValue{Known: true, Frac: f}
			name = stripName(mm, colW-10, 12, u.stripSections()...)
			if a.view != "" || short[strings.ToUpper(name)] > 1 {
				name = mm.Name // elsewhere, or beside another of its name: whose it is too
			}
			if now, ok := u.modNow(key); ok {
				e.Now, e.HasNow = math.Max(0, math.Min(1, mm.frac(now))), true
			}
		}
		if !m.reaches(cm, src, key) { // nothing can reach it
			r.sans(cx, 36, fitSans(name, colW-10, 12), csFaint2, 12, 600, 0)
			r.knob(cx, 72, 1.9, mm, ovValue{}, false)
			r.sans(cx, 127, "Fixed", csFaint2, 11.4, 600, 0)
			continue
		}
		r.sans(cx, 36, fitSans(name, colW-10, 12), nc, 12, 600, 0)
		amt, bip := m.amount(src, key), false
		if rt := m.route(src, key); rt != nil && rt.Bipolar != nil {
			bip = *rt.Bipolar
		}
		c := srcColor(src)
		r.knob(cx, 72, 1.9, mm, e, false)
		const a0, sw, R = 0.75 * math.Pi, 1.5 * math.Pi, 28.0
		at := func(v float64) float64 { return a0 + sw*math.Max(0, math.Min(1, v)) }
		r.arc(cx, 72, R, a0, sw, 1.2, csTrack)
		if amt != 0 { // from the control as far as the source takes it; both ways for a route that swings
			lo, hi := math.Min(f, f+amt), math.Max(f, f+amt)
			if bip {
				lo, hi = f-math.Abs(amt), f+math.Abs(amt)
			}
			if d := at(hi) - at(lo); d > 0.01 {
				r.arc(cx, 72, R, at(lo), d, 3.6, c)
			}
			ends := []float64{f + amt}
			if bip {
				ends = append(ends, f-amt)
			}
			for _, v := range ends {
				q := at(v)
				r.disc(cx+math.Cos(q)*R, 72+math.Sin(q)*R, 4.2, csBot)
				r.disc(cx+math.Cos(q)*R, 72+math.Sin(q)*R, 3, c)
			}
		}
		txt, ink := "--", csFaint2
		if amt != 0 {
			txt, ink = fmt.Sprintf("%+.0f", amt*100), c
			if math.Abs(amt) < 0.1 {
				txt = fmt.Sprintf("%+.1f", amt*100)
			}
			if bip {
				txt = map[bool]string{true: "-+", false: "+-"}[amt < 0] + strings.TrimLeft(txt, "+-")
			}
		}
		if u.touched == i {
			ink = vc
		}
		unit := "%"
		if amt == 0 {
			unit = ""
		}
		r.hwValue(cx, 127, colW-14, txt, unit, 15, ink)
		note, nk := "", csFaint2
		if a.view == asRoutes && a.all {
			note, nk = m.sourceName(src), srcColor(src)
		} else {
			others := 0
			for _, rt := range m.Routes {
				if rt.Dst == key && rt.Src != src {
					if others++; others == 1 {
						note = m.sourceName(rt.Src)
					}
				}
			}
			if others > 1 {
				note += fmt.Sprintf(" +%d", others-1)
			}
		}
		if note != "" {
			r.sans(cx, 110, fitSans(note, colW-14, 10), nk, 10, 600, 0)
		}
	}
	// the sources over the lower buttons, one with a route on these encoders with a dot
	ids, more := u.assignSlots()
	here := map[string]bool{}
	for _, c := range cols {
		for _, rt := range m.Routes {
			if c.key != "" && rt.Dst == c.key {
				here[rt.Src] = true
			}
		}
	}
	foot := make([]pvWord, 8)
	for j, id := range ids {
		foot[j] = pvWord{s: m.sourceName(id), state: pvCan, line: srcColor(id)}
		if id == a.src {
			foot[j].state = pvIs
		}
	}
	if more {
		foot[7] = pvWord{s: "MORE", state: pvCan}
	}
	r.pvWords(false, foot)
	for j, id := range ids {
		if here[id] {
			w := math.Min(monoW(m.sourceName(id), 11, 0.44), colW-20)
			r.disc((float64(j)+0.5)*colW-w/2-7, 150.2, 2.4, srcColor(id))
		}
	}
}

func (u *surface) hwLFO(r *opRec) {
	i, pm := u.pmodLFOIndex(), u.pmodOf()
	if i < 0 || pm == nil {
		return
	}
	l := pm.conf.Load().LFO[i]
	rate := fmt.Sprintf("%.2f", l.Rate)
	if l.Rate >= 10 {
		rate = fmt.Sprintf("%.1f", l.Rate)
	}
	nd, ns := len(pmodDivs), len(pmodShapes)
	div, shape := max(0, min(nd-1, l.Div)), max(0, min(ns-1, l.Shape))
	for j, it := range []struct {
		name, val, unit string
		n, at           int
	}{{"Sync", pmodDivs[div].name, "", nd, div}, {"Rate", rate, "Hz", 0, 0}, {"Shape", pmodShapes[shape], "", ns, shape}} {
		cx := (float64(j) + 0.5) * colW
		nc, vc := u.hwInk(j)
		if j == 1 && l.Div != 0 && u.touched != 1 {
			vc = csFaint2 // the tempo sets it
		}
		r.sans(cx, 36, it.name, nc, 12, 600, 0)
		r.hwValue(cx, 82, colW-14, plainly(it.val), it.unit, 17, vc)
		if it.n > 0 {
			r.hwPlaces(cx-42, 96, 84, it.n, it.at, ovValue{Known: true, Frac: float64(it.at) / float64(max(1, it.n-1))}, cPMod)
		}
	}
	if pm.emulated() && pmodHz(l) > pmodEmuSmoothHz {
		r.sans(12, 127, fitSans("Steps: an emulator takes 50 changes a second", 3*colW-20, 10.6), csDim, 10.6, 600, -1)
	}
	const x0, w, cy, hh = 3*colW + 24.0, 5*colW - 48.0, 82.0, 38.0
	r.plate(3*colW+4, 24, 5*colW-8, 114, stripCardR, csCard, csCard, csEdge)
	r.plate(x0, cy-0.5, w, 1, 0, csTrack, csTrack, csNone)
	var pts []float64
	for k := 0; k <= 160; k++ {
		ph := float64(k) / 160
		v := pmodShape(l.Shape, ph, math.Sin(ph*37))
		if l.Shape == 4 {
			v = math.Sin(math.Floor(ph*6) * 2.1)
		}
		pts = append(pts, x0+ph*w, cy-v*hh)
	}
	r.area(pts, cy, alpha(cPMod, 0.22), alpha(cPMod, 0.10))
	r.curve(pts, 2, cPMod, 0, 0)
	ph, v := math.Float64frombits(pm.phase[i].Load()), math.Float64frombits(pm.src[i].Load())
	r.disc(x0+ph*w, cy-v*hh, 6, csCard)
	r.disc(x0+ph*w, cy-v*hh, 4.4, csInk)
}

// ---- where there is nothing to play ------------------------------------------------------------------

// hwSay: a sentence, and what it means or what to do
func (r *opRec) hwSay(title string, lines ...string) {
	y := 84 - 9*float64(len(lines))
	r.sans(scrW/2, y, fitSans(title, 880, 17), csInk, 17, 700, 0)
	for i, l := range lines {
		if l != "" {
			r.sans(scrW/2, y+22+float64(i)*18, fitSans(l, 880, 12.6), csDim, 12.6, 600, 0)
		}
	}
}

// hwWaits: a device that is not playing yet: held back by the governor, or its emulator starting. true: it is said
func (u *surface) hwWaits(r *opRec, p position) bool {
	d, _ := u.pungDevice()
	if p.Kind == "add" {
		return false
	}
	if d == nil && u.h != nil && u.h.prov != nil {
		if _, why, ok := heldHint(p.Name, u.h.prov.heldNow()); ok {
			r.hwSay(p.Name+" is waiting, and starts by itself", plainly(why), "Pung starts an emulator only while there is room to play it cleanly.")
			return true
		}
	}
	if d != nil {
		if what, since := u.starting(d); what != "" {
			r.hwSay(what, "It plays as soon as it has started. There is nothing to press.")
			s := int(since.Seconds())
			r.mono(scrW/2, 122, fmt.Sprintf("%d:%02d", s/60, s%60), csInk2, 14, 500, 0)
			t := math.Mod(float64(time.Now().UnixMilli())/1400, 1) // (it moves: something is happening)
			for i := 0; i < 3; i++ {
				c := csFaint
				if int(t*3) == i {
					c = colInst
				}
				r.disc(scrW/2-10+float64(i)*10, 136, 2.4, c)
			}
			return true
		}
	}
	return false
}

// hwNothing: a chain without an instrument of Pung's under the hands
func (u *surface) hwNothing(r *opRec, p position, cm *compMeta) {
	switch {
	case p.Kind == "other":
		r.hwSay(p.Name+" is not a Pung device", "Push's own device view shows it: press Device View.")
	case p.Kind == "add" || strings.TrimSpace(p.Name) == "" || p.Kind == "synth" && p.Module == "": // (no name: an empty track)
		lines := []string{"Press Add, or a button under a plus."}
		title := "Put an instrument here"
		if p.Kind == "synth" {
			title, lines = "No instrument yet", []string{"Press Swap to choose one."}
		} else if u.h != nil && u.h.peers != nil { // the way to this Push from elsewhere (pair.go)
			addr, code := u.h.peers.pairLines()
			for _, s := range []string{addr, code} {
				if s != "" {
					lines = append(lines, sentenceOf(s))
				}
			}
		}
		r.hwSay(title, lines...)
	default:
		r.hwSay(p.Name + " has no parameters")
	}
}

// sentenceOf: a line of the pairing words, its address and its code left as they are
func sentenceOf(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		if strings.ContainsAny(w, "0123456789./") || len(w) == 6 && i == len(words)-1 {
			if strings.Contains(w, ".") {
				words[i] = strings.ToLower(w)
			}
			continue
		}
		words[i] = strings.ToLower(w)
		if i == 0 {
			words[i] = natural(strings.ToUpper(words[i]))
		}
	}
	return strings.ReplaceAll(strings.ReplaceAll(strings.Join(words, " "), "pung's", "Pung's"), "this push", "this Push")
}

// saidNames: what the notices named, as it is written: a notice is in the display's capitals, and a preset's name in a sentence is
// not ("Saved as Dust Pad"). An error's words are kept whole the same way.
type saidNames struct {
	mu   sync.Mutex
	last []string
}

// asIs: a name in the display's capitals, its own writing kept for the new look
func (u *surface) asIs(name string) string {
	up := strings.ToUpper(name)
	if name = strings.TrimSpace(name); len(name) > 1 && name != up {
		u.said.mu.Lock()
		if u.said.last = append(u.said.last, name); len(u.said.last) > 8 {
			u.said.last = u.said.last[1:]
		}
		u.said.mu.Unlock()
	}
	return up
}

// asSaid: a notice as a sentence, its names as they are written
func (u *surface) asSaid(s string) string {
	out := plainly(s)
	u.said.mu.Lock()
	defer u.said.mu.Unlock()
	for _, n := range u.said.last {
		n = asciiOnly(n)
		if i := strings.Index(strings.ToUpper(s), strings.ToUpper(n)); i >= 0 {
			if j := strings.Index(strings.ToLower(out), strings.ToLower(n)); j >= 0 {
				out = out[:j] + n + out[j+len(n):]
			}
		}
	}
	if out != "" {
		out = strings.ToUpper(out[:1]) + out[1:]
	}
	return out
}

// hwToast: a notice over whatever is shown
func (u *surface) hwToast(r *opRec, s string) {
	a, b, _ := strings.Cut(s, "|")
	lines := []string{u.asSaid(a)}
	if b = strings.TrimSpace(b); b != "" {
		lines = append(lines, u.asSaid(b))
	} else if sansW(asciiOnly(lines[0]), 13) > 700 {
		if cut := strings.LastIndex(lines[0][:len(lines[0])*3/5], " "); cut > 0 {
			lines = []string{lines[0][:cut], lines[0][cut+1:]}
		}
	}
	w := 0.0
	for _, l := range lines {
		w = math.Max(w, sansW(asciiOnly(l), 13))
	}
	w = math.Min(w+44, 920)
	h := 18 + 18*float64(len(lines))
	x, y := (scrW-w)/2, (scrH-h)/2
	r.plate(x-4, y-2, w+8, h+8, 13, alpha(csGround, 0.55), alpha(csGround, 0.55), csNone)
	r.plate(x, y, w, h, 10, csPlate, csCardOn, csCardRng)
	for i, l := range lines {
		ink := csInk
		if i > 0 {
			ink = csInk2
		}
		r.sans(scrW/2, y+21+float64(i)*18, fitSans(l, w-30, 13), ink, 13, 600, 0)
	}
}

// hwClaim: an account asks for this Push (claimview.go)
func (u *surface) hwClaim(img *image.NRGBA, c *claim) {
	r := recOf(img)
	u.claimShown = c.Account // (a Yes answers this one, not a claim that lands after the drawing)
	pungMark(img, 48, 30, 82, cBrand, cMod, csGround)
	const left = 196.0
	r.sans(left, 40, "pung.live wants to add this Push to an account", csInk2, 13.4, 600, -1)
	who := "An account of yours"
	if c.Nick != "" {
		who = asciiOnly(c.Nick)
	} else if len(c.Account) >= 8 {
		who = c.Account[:8]
	}
	r.sans(left, 68, fitSans(who, scrW-left-30, 22), csInk, 22, 700, -1)
	r.sans(left, 92, "Its Pungs then keep your presets, stacks, racks and instrument files in step.", csDim, 12.4, 600, -1)
	r.sans(left, 109, "Nothing of yours has gone anywhere yet.", csDim, 12.4, 600, -1)
	foot := make([]pvWord, 8)
	foot[6], foot[7] = pvWord{s: "NO", state: pvCan}, pvWord{s: "YES, ADD IT", state: pvIs, line: colInst}
	r.pvWords(false, foot)
	r.sans(12, 154.4, plainly(claimStands(c.At)), csDim, 11, 600, -1)
}
