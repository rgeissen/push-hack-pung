package main

// sounds_strip.go: the window's sound browser in the strip look (site/docs/PANEL-STRIP.md, rule 7 and step 5).
//
// The same browser, at the same places (every press lands where it did: swHits, soundsWinAt), in the strip's
// language: names in real type and their own case (a sound's, a bank's, a tag's, not the label face's capitals),
// numbers in the value face, what is chosen (a source, a bank, a value of the filter, a button, a menu's item) a
// plate with Pung's orange under it, the sound being heard a plate with the cyan under it, the sound you have in
// orange, and the foot saying what is heard or which sound you have instead of the keys' hints. The Push's look is
// drawSoundsWin's own, untouched (TestTheBrowsersPushLookStays). A sound's tags and COLLECT keep the screens they
// share with the Push (sounds_view.go, sounds_collview.go).

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"unicode"
)

var (
	ssPlate  = color.NRGBA{48, 53, 60, 255} // what the cursor is on (a step lighter than a section's plate)
	ssOff    = color.NRGBA{80, 84, 90, 255} // what would leave nothing, a button that does nothing now
	ssButton = color.NRGBA{30, 33, 37, 255} // a button's own ground
)

// natural: one of the browser's own words in sentence case ("COLLECTIONS" is "Collections"); a name keeps its own
func natural(s string) string {
	if strings.ToUpper(s) != s || strings.ToLower(s) == s {
		return s // (not all capitals: a name, as it was written)
	}
	r := []rune(strings.ToLower(s))
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// ssName: a name in real type, cut to w, from x (-1), centred (0) or to x (1); its width
func ssName(img *image.NRGBA, x, b int, s string, col color.NRGBA, align, w int) int {
	s = strings.TrimSpace(asciiOnly(s))
	if s == "" || w < 8 {
		return 0
	}
	t := fitName(s, w)
	drawName(img, x, b, t, col, align)
	return nameWidth(t)
}

// ssNum: a number in the value face (13), from x (-1) or to x (1); its width
func ssNum(img *image.NRGBA, x, b int, s string, col color.NRGBA, align int) int {
	return drawMono(img, x, b, s, col, 13, align)
}

// ssRow: what is chosen in a list (a plate, Pung's orange under it), or what is being heard (the cyan under it)
func ssRow(img *image.NRGBA, x, y, w int, under color.NRGBA) {
	rect(img, x, y, w, swRowH, ssPlate)
	rect(img, x, y+swRowH-2, w, 2, under)
}

func (u *surface) drawSoundsStrip(img *image.NRGBA) {
	sb := u.sb
	rect(img, 0, 0, scrW, scrH, swGround)
	x0, _ := sb.swGrid()
	rect(img, swSrcW-1, 0, 1, swFootY, swRule)
	rect(img, swGridX-1, 0, 1, swFootY, swRule)
	if x0 != swGridX {
		rect(img, x0-1, 0, 1, swFootY, swRule)
	}
	rect(img, 0, swFootY, scrW, 1, swRule)
	if sb.fview {
		u.ssFilter(img)
	} else {
		u.ssSources(img)
		u.ssBanks(img)
	}
	u.ssHead(img)
	u.ssSounds(img)
	if sb.menu != nil {
		u.ssMenu(img)
	}
	u.ssFoot(img)
}

// ssBtn: a button: chosen (a plate, the orange under it), with something standing (the orange under it), doing
// nothing now (its word quiet), or ready (its own ground)
func ssBtn(img *image.NRGBA, b swBtn) {
	r := b.r
	base := r.Min.Y + r.Dy()/2 + 5
	col := cTabDim
	switch {
	case b.lit:
		rect(img, r.Min.X, r.Min.Y, r.Dx(), r.Dy(), ssPlate)
		rect(img, r.Min.X, r.Max.Y-2, r.Dx(), 2, colInst)
		col = cFg
	case !b.on:
		col = ssOff
	case b.mark:
		rect(img, r.Min.X, r.Min.Y, r.Dx(), r.Dy(), ssButton)
		rect(img, r.Min.X, r.Max.Y-2, r.Dx(), 2, colInst)
		col = cFg
	default:
		rect(img, r.Min.X, r.Min.Y, r.Dx(), r.Dy(), ssButton)
	}
	ssName(img, r.Min.X+r.Dx()/2, base, natural(b.label), col, 0, r.Dx()-8)
}

func (u *surface) ssSources(img *image.NRGBA) {
	sb := u.sb
	ssName(img, 10, swHeadY, "Source", swQuiet, -1, swSrcW-16)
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
				col = ssOff
			}
		}
		if i == chosen || i == picked {
			ssRow(img, 0, y, swSrcW-1, colInst)
			col = cFg
		}
		nw := 0
		if n >= 0 {
			nw = ssNum(img, swSrcW-10, y+12, fmt.Sprint(n), swQuiet, 1)
		}
		ssName(img, 10, y+12, natural(s), col, -1, swSrcW-26-nw)
	}
}

// ssBankName: a bank's name as it is written, without its checksum or its file's ending
func ssBankName(name string) string {
	b := strings.TrimSpace(bankChecksum.ReplaceAllString(name, ""))
	if i := strings.LastIndex(b, "."); i > 0 && len(b)-i <= 5 && !strings.Contains(b[i:], " ") {
		b = b[:i]
	}
	return b
}

func (u *surface) ssBanks(img *image.NRGBA) {
	sb := u.sb
	x := swSrcW + 10
	if sb.combined() {
		var on []string
		for _, g := range tagFilterGroups {
			if t := sb.picks[g]; t != "" {
				on = append(on, sb.pickLabel(t))
			}
		}
		if q := strings.TrimSpace(sb.q); q != "" && sb.se == nil {
			on = append(on, `"`+q+`"`)
		}
		if len(on) == 0 {
			return
		}
		ssName(img, x, swHeadY, "Filtered by", swQuiet, -1, swBankW-16)
		for r, s := range on {
			if r < swRows {
				ssName(img, x, swTop+r*swRowH+12, s, cFg, -1, swBankW-20)
			}
		}
		return
	}
	what := "Bank"
	if sb.source == srcFavs {
		what = "Collection"
	}
	ssName(img, x, swHeadY, what, swQuiet, -1, swBankW-16)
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
			ssRow(img, swSrcW, y, swBankW-1, colInst)
			col = cFg
		}
		if sb.source == srcFavs && first+i < len(colls) {
			c := colls[first+i]
			rect(img, x, y+5, 7, 7, collColour(c.Colour))
			nw := ssNum(img, swGridX-10, y+12, fmt.Sprint(sb.collHere(c)), swQuiet, 1)
			ssName(img, x+12, y+12, c.Name, col, -1, swGridX-10-nw-6-(x+12))
			continue
		}
		ssName(img, x, y+12, ssBankName(banks[first+i].Name), col, -1, swGridX-10-x)
	}
}

func (u *surface) ssFilter(img *image.NRGBA) {
	sb := u.sb
	ssName(img, 10, swHeadY, "Filter", swQuiet, -1, swSrcW-16)
	for i, g := range tagFilterGroups {
		y := swTop + i*swRowH
		col := swText
		if i == sb.fg {
			ssRow(img, 0, y, swSrcW-1, colInst)
			col = cFg
		}
		x := 10
		if sb.picks[g] != "" { // a group with a pick: Ableton's dot
			disc(img, 13, float64(y+8), 2.5, colInst)
			x = 20
		}
		ssName(img, x, y+12, natural(filterGroupLabel(g)), col, -1, swSrcW-6-x)
	}
	g := tagFilterGroups[sb.fg]
	pick := sb.picks[g]
	ssName(img, swSrcW+10, swHeadY, natural(filterGroupLabel(g)), swQuiet, -1, swBankW-16)
	vals := sb.swVals()
	sb.winFV = max(0, min(sb.winFV, len(vals)-swRows))
	value := func(x, w, y int, t, s string, lit bool) {
		col := swText
		n := sb.swCountWith(g, t)
		if lit {
			ssRow(img, x-10, y, w, colInst)
			col = cFg
		} else if n == 0 && t != "" {
			col = ssOff
		}
		nw := 0
		if t != "" {
			nw = ssNum(img, x+w-20, y+12, fmt.Sprint(n), swQuiet, 1)
		}
		ssName(img, x, y+12, s, col, -1, w-24-nw)
	}
	for r := 0; r < swRows && sb.winFV+r < len(vals); r++ {
		t := vals[sb.winFV+r]
		s := "None"
		if t != "" {
			s = sb.pickLabel(t)
		}
		value(swSrcW+10, swBankW-1, swTop+r*swRowH, t, s, t == broadOf(pick))
	}
	if len(vals) > swRows {
		h := swRows * swRowH
		bh := max(8, h*swRows/len(vals))
		rect(img, swGridX-3, swTop+(h-bh)*sb.winFV/max(1, len(vals)-swRows), 1, bh, swQuiet)
	}
	if kids := sb.swKids(); len(kids) > 0 {
		ssName(img, swGridX+10, swHeadY, "Narrower", swQuiet, -1, swColW-16)
		for r, t := range kids {
			if r >= swRows {
				break
			}
			s := "All"
			if r > 0 {
				s = tagLeaf(t)
			}
			value(swGridX+10, swColW-1, swTop+r*swRowH, t, s, t == pick)
		}
	}
}

func (u *surface) ssHead(img *image.NRGBA) {
	sb := u.sb
	btns := sb.swHeadBtns()
	right := btns[0].r.Min.X - 12
	x0, _ := sb.swGrid()
	x := x0 + 10
	rows := sb.rows()
	switch {
	case sb.se != nil: // the search: its letters, a caret, how many fit
		x += ssName(img, x, swHeadY, "Search", swQuiet, -1, 80) + 10
		q := string(sb.se.r)
		if q != "" {
			x += ssNum(img, x, swHeadY, q, cFg, -1) + 1
		}
		rect(img, x, swHeadY-10, 2, 12, colInst)
		x += 14
		says := fmt.Sprintf("%d sounds fit", len(rows))
		if len(rows) == 1 {
			says = "1 sound fits"
		}
		if strings.TrimSpace(q) == "" {
			says = "Type a few letters of a name or a tag"
		}
		if b, _, ok := sb.swOffer(); ok {
			right = b.r.Min.X - 12
			ssBtn(img, b)
		}
		ssName(img, x, swHeadY, says, swQuiet, -1, right-x)
	case sb.fview:
		x += ssNum(img, x, swHeadY, fmt.Sprint(len(rows)), swQuiet, -1) + 5
		x += ssName(img, x, swHeadY, presetsWord(len(rows)), swQuiet, -1, 80) + 16
		var picked []string
		for _, g := range tagFilterGroups {
			if t := sb.picks[g]; t != "" {
				picked = append(picked, sb.pickLabel(t))
			}
		}
		if q := strings.TrimSpace(sb.q); q != "" {
			picked = append(picked, `"`+q+`"`)
		}
		line, lc := "Nothing chosen", swQuiet
		if len(picked) > 0 {
			line, lc = strings.Join(picked, ", "), cFg
		}
		ssName(img, x, swHeadY, line, lc, -1, right-x)
	default:
		u.ssNow(img, x, right)
	}
	for _, b := range btns {
		ssBtn(img, b)
	}
}

// ssSoundName: a sound as the head and the foot say it: its bank or tag, its number, its name
func (u *surface) ssSoundName(row sbRow) string {
	sb := u.sb
	name := strings.TrimSpace(row.name)
	if name == "" {
		name = "-"
	}
	if row.num > 0 {
		name = fmt.Sprintf("%03d %s", row.num, name)
	}
	if row.tag != "" && (sb.source != srcFactory || sb.combined()) {
		name = row.tag + "  " + name
	} else if sb.source == srcFactory && sb.m != nil && sb.m.v.Factory != nil && sb.m.v.Factory.Bank != "" {
		name = ssBankName(sb.m.v.Factory.Bank) + "  " + name
	}
	return name
}

// ssHearing: the sound the device is heard with now, and the one it has (kept): either nil where not known
func (u *surface) ssHearing() (applied, have *soundRef) {
	sb := u.sb
	if sb.m != nil && sb.dev != nil {
		sb.dev.snd.mu.Lock()
		if sb.dev.snd.applied != nil {
			a := *sb.dev.snd.applied
			applied = &a
		}
		sb.dev.snd.mu.Unlock()
	}
	return applied, sb.current()
}

func (u *surface) ssNow(img *image.NRGBA, x, right int) {
	sb := u.sb
	rows := sb.rows()
	word := "Presets"
	if sb.m != nil {
		x += ssNum(img, x, swHeadY, fmt.Sprint(len(rows)), swQuiet, -1) + 5
		word = presetsWord(len(rows))
	}
	x += ssName(img, x, swHeadY, word, swQuiet, -1, 80) + 16
	applied, cr := u.ssHearing()
	row, ok := u.sbRow(sb)
	if !ok {
		return
	}
	state, col := "Coming", cMod
	switch {
	case cr != nil && cr.same(row.ref):
		state, col = "The preset you have", swQuiet
		if sb.m.v.Edited {
			state = "The preset you have, edited"
		}
	case applied != nil && applied.same(row.ref):
		state = "Hearing it, not kept yet"
	}
	room := right - x - nameWidth(state) - 14
	if room > 40 {
		x += ssName(img, x, swHeadY, u.ssSoundName(row), cFg, -1, room) + 14
	}
	ssName(img, x, swHeadY, state, col, -1, right-x)
}

func (u *surface) ssSounds(img *image.NRGBA) {
	sb := u.sb
	rows := sb.rows()
	cur := sb.cursor[sb.source]
	if !sb.winSeen {
		sb.winSeen = true
		sb.swShow()
	}
	sb.swClamp()
	x0, cols := sb.swGrid()
	mid := (x0 + scrW) / 2
	switch {
	case sb.m == nil:
		ssName(img, mid, 84, "Reading the presets", swQuiet, 0, scrW-x0-24)
		return
	case len(rows) == 0 && sb.combined():
		ssName(img, mid, 84, "No sound fits", swQuiet, 0, scrW-x0-24)
		return
	case len(rows) == 0:
		ssName(img, mid, 84, natural(emptyText(sb)), swQuiet, 0, scrW-x0-24)
		return
	}
	_, cr := u.ssHearing()
	sc := mixColor(slotColor(u.slot), 0.8)
	for c := 0; c < cols; c++ {
		for r := 0; r < swRows; r++ {
			i := (sb.winCol+c)*swRows + r
			if i >= len(rows) {
				break
			}
			row := rows[i]
			cx, cy := x0+c*swColW, swTop+r*swRowH
			num, name, tags, people := swQuiet, swText, sc, swQuiet
			have := cr != nil && cr.same(row.ref)
			if i == cur { // the cursor: the sound being heard (a press here hears it)
				ssRow(img, cx, cy, swColW-2, cMod)
				num, name = cTabDim, cFg
			}
			if have { // the one you have, where Escape leads back to: in orange
				name = colInst
			}
			if row.num > 0 {
				ssNum(img, cx+36, cy+12, fmt.Sprintf("%03d", row.num), num, 1)
			}
			right := cx + swColW - 10
			if row.fav {
				disc(img, float64(right-3), float64(cy+8), 3, colInst) // (Favourites: the star, as a dot)
				right -= 12
			}
			marks := 0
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
			n := strings.TrimSpace(row.name)
			if n == "" {
				n = "-"
			}
			if words, by := tagWords(row); len(words) > 0 {
				for j := range words {
					words[j] = natural(words[j])
				}
				room := right - (cx + 44) - min(nameWidth(n), 84) - 7
				t := strings.Join(words, ", ")
				if nameWidth(t) > room {
					t = words[0]
				}
				if nameWidth(t) <= room {
					col := tags
					if by {
						col = people
					}
					right -= ssName(img, right, cy+12, t, col, 1, room) + 7
				}
			}
			if row.name == "" && i != cur {
				name = swQuiet
			}
			ssName(img, cx+44, cy+12, n, name, -1, right-(cx+44))
		}
	}
	if all := (len(rows) + swRows - 1) / swRows; all > cols {
		tx, tw := x0+10, scrW-x0-20
		rect(img, tx, swFootY-3, tw, 1, swRule)
		bw := max(12, tw*cols/all)
		rect(img, tx+(tw-bw)*sb.winCol/max(1, all-cols), swFootY-3, bw, 1, swQuiet)
	}
}

// ssFoot: what is being heard and how to keep it or go back; else which sound you have; in a search or the filter,
// what its keys do. TAGS and COLLECT at the right, for the sound at the cursor.
func (u *surface) ssFoot(img *image.NRGBA) {
	sb := u.sb
	btns := u.swFootBtns()
	x, end, y := 10, btns[0].r.Min.X-10, swFootY+13
	say := func(s string, col color.NRGBA) {
		if x < end-20 {
			x += ssName(img, x, y, s, col, -1, end-x) + 6
		}
	}
	dot := func() { // (between two sayings: a dot drawn, the faces have no middle dot of their own)
		if x < end-20 {
			disc(img, float64(x+2), float64(y-4), 1.4, swQuiet)
			x += 12
		}
	}
	touch := here.Kind == kindIPad.Kind // (an iPad is played by touch; Panel, beside the window, keeps a sound heard)
	tap := map[bool]string{false: "Click", true: "Tap"}[touch]
	switch {
	case sb.se != nil:
		say("Type", cFg)
		say("letters of a name or a tag", cTabDim)
		dot()
		say("Enter", cFg)
		say("done", cTabDim)
		dot()
		say("Esc", cFg)
		say("no search", cTabDim)
	case sb.fview:
		say(tap, cFg)
		say("picks, again: none", cTabDim)
		dot()
		if touch {
			say("Filter", cFg)
			say("closes it", cTabDim)
		} else {
			say("Esc", cFg)
			say("closes the filter", cTabDim)
		}
	default:
		applied, cr := u.ssHearing()
		row, ok := u.sbRow(sb)
		heard := ok && applied != nil && applied.same(row.ref) && (cr == nil || !cr.same(row.ref))
		switch {
		case heard:
			disc(img, float64(x+3), float64(y-4), 3, cMod)
			x += 10
			say("Hearing "+u.ssSoundName(row), cFg)
			dot()
			if touch {
				say("Panel keeps it", cTabDim)
			} else {
				say("Enter or a double click keeps it", cTabDim)
				if cr != nil {
					dot()
					say("Esc goes back to the one you have", cTabDim)
				}
			}
		case cr != nil:
			disc(img, float64(x+3), float64(y-4), 3, colInst)
			x += 10
			say("You have "+cr.Name, cFg)
			dot()
			if touch {
				say("a tap hears another", cTabDim)
			} else {
				say("a click hears another, a right click more, typing searches", cTabDim)
			}
		case touch:
			say("A tap hears a sound", cTabDim)
			dot()
			say("Panel keeps the one you hear", cTabDim)
		default:
			say("A click hears a sound", cTabDim)
			dot()
			say("Enter or a double click keeps it", cTabDim)
			dot()
			say("typing searches", cTabDim)
		}
	}
	for _, b := range btns {
		ssBtn(img, b)
	}
}

// ssMenu: a sound's menu over the list: a card, its sound's name, its items, the one at the cursor a plate with
// the orange under it
func (u *surface) ssMenu(img *image.NRGBA) {
	m := u.sb.menu
	w := 360
	first, n := menuShown(m)
	shown := m.items[first : first+n]
	h := 18 + len(shown)*20
	x, y := scrW-w-24, sbListTop+2
	rect(img, x, y, w, h, color.NRGBA{20, 22, 25, 255})
	frameRect(img, x, y, w, h, cLine)
	ssName(img, x+12, y+14, m.of.name, cTabDim, -1, w-24)
	if first > 0 {
		rect(img, x+w/2-12, y+16, 24, 2, cTabDim)
	}
	if first+len(shown) < len(m.items) {
		rect(img, x+w/2-12, y+h-3, 24, 2, cTabDim)
	}
	for j, it := range shown {
		i := first + j
		iy := y + 18 + j*20
		col := cFg
		if i == m.cur {
			rect(img, x+6, iy, w-12, 18, ssPlate)
			rect(img, x+6, iy+16, w-12, 2, colInst)
		}
		if it.act == actConfirmDelete {
			col = cWarn
		}
		ssName(img, x+14, iy+13, natural(it.label), col, -1, w-28)
	}
}

// presetsWord: "presets", or "preset" for one
func presetsWord(n int) string {
	if n == 1 {
		return "preset"
	}
	return "presets"
}
