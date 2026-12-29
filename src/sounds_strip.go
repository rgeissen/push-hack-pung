package main

// sounds_strip.go: the window's sound browser as a strip (site/docs/PANEL-STRIP.md, rule 7 and step 5).
//
// The same browser (its model, its filter, its search, its keys: sounds_view.go, sounds_win.go) laid out for a finger
// and a pointer: the sources and their banks as lists on cards of their own, the sounds beside them under a search
// field, what is chosen a plate with Pung's orange at its edge: of the sounds the one selected, and it alone (the one
// from before is a row like the others: "Back to ..." names it), its level moving in cyan while it is heard; and a foot that says what is heard, or which sound you have, with the two things to do
// about it as buttons. A press on a sound hears it when the pointer lets go; a drag scrolls the list it is in. The
// Push's look is drawSoundsWin's own, untouched (TestTheBrowsersPushLookStays). A sound's tags and COLLECT keep the
// screens they share with the Push (sounds_view.go, sounds_collview.go).

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"unicode"
)

// the browser's measures in a strip
const (
	ssRows   = 5     // rows of every list
	ssTop    = 26.0  // the lists' first row
	ssRowH   = 21.8  // a source's, a bank's, a value's
	ssSrcX   = 5.0   // the sources' card
	ssSrcW   = 137.0 //
	ssBankX  = 147.0 // the banks'
	ssBankW  = 140.0
	ssGridX  = 292.0 // the sounds'
	ssGridW  = scrW - stripPad - ssGridX
	ssCols   = 3
	ssColW   = ssGridW / ssCols
	ssSndTop = 34.5 // the sounds' first row, under the search field
	ssSndH   = 20.2
	ssCardB  = 136.5 // the cards' foot
	ssFieldY = 9.5
	ssFieldH = 20.5
	ssFootT  = 139.6 // the foot's buttons
	ssFootH  = 17.6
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

// nRows: how many rows a list of the browser has in the look it is shown in
func (sb *sbState) nRows() int {
	if sb.strip {
		return ssRows
	}
	return swRows
}

func frect(x, y, w, h float64) image.Rectangle {
	return image.Rect(int(math.Round(x)), int(math.Round(y)), int(math.Round(x+w)), int(math.Round(y+h)))
}

// ssGroupH: a row of the filter's groups (one more than the lists' five rows, all in sight)
func ssGroupH() float64 { return math.Min(ssRowH, ssRows*ssRowH/float64(len(tagFilterGroups))) }

// fit: a name cut to w at size
func fitSans(s string, w, size float64) string {
	return cutTo(asciiOnly(s), w, func(t string) float64 { return sansW(t, size) })
}

// ---- where things are ------------------------------------------------------------------

// ssBtnAt: a button of the browser's, as wide as its word (and its key's name) needs
type ssBtnAt struct {
	swBtn
	keyCap string
	prime  bool // Pung's orange: the one thing to do now
}

func ssBtnW(label, keyCap string) float64 {
	w := 16 + sansW(label, 10.2)
	if keyCap != "" {
		w += 5 + monoW(keyCap, 7.6, 0.3)
	}
	return w
}

// ssTouch: played by touch, and Panel | Sounds stands beside the window: no keys to name, and nothing closes the list
func ssTouch() bool { return here.Kind == kindIPad.Kind || here.Kind == kindAndroid.Kind }

// ssHeadBtns: the filter's button at the head's right, and CLEAR while something of it stands
func (sb *sbState) ssHeadBtns() []ssBtnAt {
	var out []ssBtnAt
	label := "Filter"
	if len(sb.picks) > 0 {
		label = fmt.Sprintf("Filter %d", len(sb.picks))
	}
	x := scrW - stripPad - 5.0
	add := func(b ssBtnAt) {
		w := ssBtnW(b.label, "")
		x -= w
		b.r = frect(x, ssFieldY, w, ssFieldH)
		x -= 5
		out = append(out, b)
	}
	add(ssBtnAt{swBtn: swBtn{swHit: swHit{what: "filter"}, label: label, lit: sb.fview, mark: len(sb.picks) > 0, on: true}})
	if sb.fview && sb.filtering() {
		add(ssBtnAt{swBtn: swBtn{swHit: swHit{what: "clear"}, label: "Clear", on: true}})
	}
	return out
}

// ssField: the search field, and its cross while letters stand in it
func (sb *sbState) ssField() (field, cross image.Rectangle) {
	btns := sb.ssHeadBtns()
	x := ssGridX + 5
	field = frect(x, ssFieldY, float64(btns[len(btns)-1].r.Min.X)-6-x, ssFieldH)
	if sb.se != nil && len(sb.se.r) > 0 || strings.TrimSpace(sb.q) != "" {
		cross = image.Rect(field.Max.X-24, field.Min.Y, field.Max.X, field.Max.Y)
	}
	return field, cross
}

// ssOffer: the tag the letters fit, as a button in the field (sounds_win.go, swOffer)
func (sb *sbState) ssOffer() (ssBtnAt, bool) {
	b, _, ok := sb.swOffer()
	if !ok {
		return ssBtnAt{}, false
	}
	field, _ := sb.ssField()
	l := "Tag: " + natural(strings.TrimPrefix(b.label, "TAG: "))
	w := ssBtnW(l, "")
	b.label = l
	b.r = frect(float64(field.Max.X)-26-w, ssFieldY+2.5, w, ssFieldH-5)
	return ssBtnAt{swBtn: b}, true
}

// ssFootBtns: what one can do with the sound at the cursor: its tags, its collections; go back to the one from before,
// keep this one, while one is heard that is not kept
func (u *surface) ssFootBtns() []ssBtnAt {
	sb := u.sb
	row, ok := u.sbRow(sb)
	var out []ssBtnAt
	x := scrW - stripPad - 4.0
	add := func(b ssBtnAt) {
		w := ssBtnW(b.label, b.keyCap)
		x -= w
		b.r = frect(x, ssFootT, w, ssFootH)
		x -= 5
		out = append(out, b)
	}
	if u.ssHeard() {
		caps := [2]string{"ENTER", "ESC"}
		if ssTouch() {
			caps = [2]string{}
		}
		add(ssBtnAt{swBtn: swBtn{swHit: swHit{what: "keep"}, label: "Keep it", on: true}, keyCap: caps[0], prime: true})
		label := "Back"
		if _, cr := u.ssHearing(); cr != nil && strings.TrimSpace(cr.Name) != "" {
			label = "Back to " + fitSans(cr.Name, 90, 10.2)
		}
		add(ssBtnAt{swBtn: swBtn{swHit: swHit{what: "back"}, label: label, on: true}, keyCap: caps[1]})
	}
	add(ssBtnAt{swBtn: swBtn{swHit: swHit{what: "collect"}, label: "Collect", mark: ok && len(row.colls) > 0, on: u.sbActionOn(actFav)}})
	add(ssBtnAt{swBtn: swBtn{swHit: swHit{what: "tags"}, label: "Tags", on: ok && (row.ref.Source == "user" || row.ref.Source == "factory")}})
	return out
}

// ssHeard: a sound is heard that is not the one the device has, whichever bank or source is looked at meanwhile
func (u *surface) ssHeard() bool {
	applied, cr := u.ssHearing()
	return u.sb.m != nil && applied != nil && (cr == nil || !cr.same(*applied))
}

// ssListRow: row r of a list on a card at x, w wide
func ssListRow(x, w float64, r int, h float64) image.Rectangle {
	return frect(x+3, ssTop+float64(r)*h, w-6, h-0.8)
}

func ssSound(x0 float64, c, r int) image.Rectangle {
	return frect(x0+3+float64(c)*ssColW, ssSndTop+float64(r)*ssSndH, ssColW-6, ssSndH-0.7)
}

// ssGrid: where the sounds' columns begin and how many there are (in the filter the first is the narrower tags')
func (sb *sbState) ssGrid() (float64, int) {
	if sb.fview && len(sb.swKids()) > 0 {
		return ssGridX + ssColW, ssCols - 1
	}
	return ssGridX, ssCols
}

// ssHits: every place a press does something in the strip's browser. Caller holds u.mu.
func (u *surface) ssHits() []swHit {
	sb := u.sb
	var hs []swHit
	add := func(r image.Rectangle, what string, i int) { hs = append(hs, swHit{r, what, i}) }
	for _, b := range append(sb.ssHeadBtns(), u.ssFootBtns()...) {
		if b.on {
			hs = append(hs, b.swHit)
		}
	}
	if b, ok := sb.ssOffer(); ok {
		hs = append(hs, b.swHit)
	}
	field, cross := sb.ssField()
	if !cross.Empty() {
		add(cross, "clearq", 0)
	}
	add(field, "search", 0)
	if sb.fview {
		for i := range tagFilterGroups {
			add(ssListRow(ssSrcX, ssSrcW, i, ssGroupH()), "group", i)
		}
		vals := sb.swVals()
		for r := 0; r < ssRows && sb.winFV+r < len(vals); r++ {
			add(ssListRow(ssBankX, ssBankW, r, ssRowH), "value", sb.winFV+r)
		}
		for r := range sb.swKids() {
			if r < ssRows {
				add(ssSound(ssGridX, 0, r), "kid", r)
			}
		}
	} else {
		for i := range sourceNames {
			add(ssListRow(ssSrcX, ssSrcW, i, ssRowH), "src", i)
		}
		switch {
		case sb.combined():
			r := 0
			for gi, g := range tagFilterGroups {
				if sb.picks[g] != "" && r < ssRows {
					add(ssListRow(ssBankX, ssBankW, r, ssRowH), "pick", gi)
					r++
				}
			}
			if strings.TrimSpace(sb.q) != "" && sb.se == nil && r < ssRows {
				add(ssListRow(ssBankX, ssBankW, r, ssRowH), "query", 0)
			}
		case sb.hasBanks():
			first, n := sb.swBankFirst(), len(sb.bankRows())
			for r := 0; r < ssRows && first+r < n; r++ {
				add(ssListRow(ssBankX, ssBankW, r, ssRowH), "bank", first+r)
			}
		}
	}
	x0, cols := sb.ssGrid()
	n := len(sb.rows())
	for c := 0; c < cols; c++ {
		for r := 0; r < ssRows; r++ {
			if i := (sb.winCol+c)*ssRows + r; i < n {
				add(ssSound(x0, c, r), "sound", i)
			}
		}
	}
	return hs
}

// ---- drawing -----------------------------------------------------------------------------

func (u *surface) drawSoundsStrip(img *image.NRGBA) {
	r := recOf(img)
	if r == nil {
		return
	}
	sb := u.sb
	r.plate(0, 0, scrW, scrH, stripR, csTop, csBot, csNone)
	r.plate(ssSrcX, stripPad, ssSrcW, ssCardB-stripPad, stripCardR, csCard, csCard, csNone)
	r.plate(ssBankX, stripPad, ssBankW, ssCardB-stripPad, stripCardR, csCard, csCard, csNone)
	r.plate(ssGridX, stripPad, ssGridW, ssCardB-stripPad, stripCardR, csCard, csCard, csNone)
	if sb.fview {
		u.ssFilter(r)
	} else {
		u.ssSources(r)
		u.ssBanks(r)
	}
	u.ssHead(r)
	u.ssSounds(r)
	u.ssFoot(r)
	if sb.menu != nil {
		u.ssMenu(r)
	}
	r.plate(0, 0, scrW, scrH, stripR, csNone, csNone, csEdge)
}

func (r *opRec) ssTitle(x float64, s string, w float64) {
	r.caps(x+8.4, 18.5, cutTo(strings.ToUpper(asciiOnly(s)), w-17, func(t string) float64 { return capsW(t, 8.6) }), csDim, 8.6, -1)
}

// ssRowAt: a row of a list: chosen (a plate, Pung's orange at its edge) or not
func (r *opRec) ssRowAt(q image.Rectangle, on bool, edge color.NRGBA) {
	if !on {
		return
	}
	x, y, w, h := float64(q.Min.X), float64(q.Min.Y), float64(q.Dx()), float64(q.Dy())
	r.plate(x, y, w, h, 5, csCardOn, csPlate, csNone)
	r.plate(x, y+h*0.2, 2.4, h*0.6, 1.2, edge, edge, csNone)
}

// ssItem: a list's row: its name, a count at its right (n < 0: none)
func (r *opRec) ssItem(q image.Rectangle, name string, n int, on bool, ink color.NRGBA, x0 float64) {
	r.ssRowAt(q, on, colInst)
	base := float64(q.Min.Y+q.Max.Y)/2 + 4
	right := float64(q.Max.X) - 7
	if n >= 0 {
		c := csDim
		if n == 0 {
			c = csFaint
		}
		right -= r.mono(right, base-0.5, fmt.Sprint(n), c, 8.8, 500, 1) + 6
	}
	r.sans(x0, base, fitSans(name, right-x0, 11.2), ink, 11.2, 600, -1)
}

func ssInk(on, off bool) color.NRGBA {
	switch {
	case on:
		return csInk
	case off:
		return csFaint
	}
	return csInk2
}

func (u *surface) ssSources(r *opRec) {
	sb := u.sb
	r.ssTitle(ssSrcX, "Source", ssSrcW)
	chosen, picked := sb.source, -1
	if sb.combined() {
		chosen, picked = -1, indexOr(sourceTags, sb.picks["Source"])
	}
	for i, s := range sourceNames {
		n, off := sb.swCount(i), false
		if sb.combined() && sb.m != nil {
			n = sb.swCountWith("Source", sourceTags[i])
			off = n == 0 && i != picked
		}
		on := i == chosen || i == picked
		q := ssListRow(ssSrcX, ssSrcW, i, ssRowH)
		r.ssItem(q, natural(s), n, on, ssInk(on, off), float64(q.Min.X)+8.5)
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

// more: where in a list of n rows its first shown is, at the card's edge
func (r *opRec) more(x float64, first, shown, n int) {
	if n <= shown {
		return
	}
	h := ssRows*ssRowH - 4
	bh := math.Max(10, h*float64(shown)/float64(n))
	r.plate(x, ssTop+(h-bh)*float64(first)/float64(max(1, n-shown)), 1.8, bh, 0.9, csFaint, csFaint, csNone)
}

func (u *surface) ssBanks(r *opRec) {
	sb := u.sb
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
		r.ssTitle(ssBankX, "Filtered by", ssBankW)
		for i, s := range on {
			if i < ssRows {
				q := ssListRow(ssBankX, ssBankW, i, ssRowH)
				r.ssItem(q, s, -1, false, csInk, float64(q.Min.X)+8.5)
			}
		}
		return
	}
	what := "Bank"
	if sb.source == srcFavs {
		what = "Collection"
	}
	r.ssTitle(ssBankX, what, ssBankW)
	banks := sb.bankRows()
	if len(banks) == 0 {
		q := ssListRow(ssBankX, ssBankW, 0, ssRowH)
		r.ssItem(q, "All of them", -1, false, csFaint, float64(q.Min.X)+8.5)
		return
	}
	colls := sb.collList()
	at, first := sb.bankAt(), sb.swBankFirst()
	for i := 0; i < ssRows && first+i < len(banks); i++ {
		q := ssListRow(ssBankX, ssBankW, i, ssRowH)
		on := first+i == at
		if sb.source == srcFavs && first+i < len(colls) {
			c := colls[first+i]
			r.ssItem(q, c.Name, sb.collHere(c), on, ssInk(on, false), float64(q.Min.X)+20)
			cc := collColour(c.Colour)
			r.plate(float64(q.Min.X)+8.5, float64(q.Min.Y+q.Max.Y)/2-3.5, 7, 7, 2, cc, cc, csNone)
			continue
		}
		r.ssItem(q, ssBankName(banks[first+i].Name), banks[first+i].Count, on, ssInk(on, false), float64(q.Min.X)+8.5)
	}
	r.more(ssBankX+ssBankW-3.4, first, ssRows, len(banks))
}

func (u *surface) ssFilter(r *opRec) {
	sb := u.sb
	r.ssTitle(ssSrcX, "Filter", ssSrcW)
	for i, g := range tagFilterGroups {
		q := ssListRow(ssSrcX, ssSrcW, i, ssGroupH())
		on := i == sb.fg
		r.ssItem(q, natural(filterGroupLabel(g)), -1, on, ssInk(on, false), float64(q.Min.X)+8.5)
		if sb.picks[g] != "" { // something of it is picked
			r.disc(float64(q.Max.X)-9, float64(q.Min.Y+q.Max.Y)/2, 2.4, colInst)
		}
	}
	g := tagFilterGroups[sb.fg]
	pick := sb.picks[g]
	r.ssTitle(ssBankX, natural(filterGroupLabel(g)), ssBankW)
	vals := sb.swVals()
	sb.winFV = max(0, min(sb.winFV, len(vals)-ssRows))
	value := func(q image.Rectangle, t, s string, on bool) {
		n := -1
		if t != "" {
			n = sb.swCountWith(g, t)
		}
		r.ssItem(q, s, n, on, ssInk(on, n == 0), float64(q.Min.X)+8.5)
	}
	for i := 0; i < ssRows && sb.winFV+i < len(vals); i++ {
		t := vals[sb.winFV+i]
		s := "Any"
		if t != "" {
			s = sb.pickLabel(t)
		}
		value(ssListRow(ssBankX, ssBankW, i, ssRowH), t, s, t == broadOf(pick))
	}
	r.more(ssBankX+ssBankW-3.4, sb.winFV, ssRows, len(vals))
	for i, t := range sb.swKids() {
		if i >= ssRows {
			break
		}
		s := "All of them"
		if i > 0 {
			s = tagLeaf(t)
		}
		value(ssSound(ssGridX, 0, i), t, s, t == pick)
	}
	if len(sb.swKids()) > 0 {
		r.plate(ssGridX+ssColW-0.5, ssSndTop+2, 0.9, ssRows*ssSndH-6, 0, csTrack, csTrack, csNone)
	}
}

// ssBtn: a button: open (a lighter plate, orange under it), the one thing to do now (orange), ready, or doing nothing now
func (r *opRec) ssBtn(b ssBtnAt) {
	x, y, w, h := float64(b.r.Min.X), float64(b.r.Min.Y), float64(b.r.Dx()), float64(b.r.Dy())
	bg, ink, key := csTab, csInk, csDim
	switch {
	case b.prime:
		bg, ink, key = colInst, csOnInst, csOnInst
	case !b.on:
		bg, ink = csPlate, csFaint
	case b.lit:
		bg = csCardRng
	}
	r.plate(x, y, w, h, 5, bg, bg, csNone)
	if (b.lit || b.mark) && b.on {
		r.plate(x+6, y+h-2.4, w-12, 1.7, 0.85, colInst, colInst, csNone)
	}
	base := y + h/2 + 3.6
	tw := r.sans(x+8, base, b.label, ink, 10.2, 600, -1)
	if b.keyCap != "" {
		r.spy(x+8+tw+5, base, monoW(b.keyCap, 7.6, 0.3), 7.6, -1, b.keyCap)
		r.say(x+8+tw+5, base, b.keyCap, key, 7.6, 500, "m", 0.3, -1, monoW(b.keyCap, 7.6, 0.3))
	}
}

func (u *surface) ssHead(r *opRec) {
	sb := u.sb
	for _, b := range sb.ssHeadBtns() {
		r.ssBtn(b)
	}
	field, cross := sb.ssField()
	x, y, w, h := float64(field.Min.X), float64(field.Min.Y), float64(field.Dx()), float64(field.Dy())
	ring := csNone
	if sb.se != nil {
		ring = colInst
	}
	r.plate(x, y, w, h, 5.9, csGround, csGround, ring)
	cy := y + h/2
	r.arc(x+12, cy-0.7, 3.5, 0, 2*math.Pi, 1.25, csDim)
	r.curve([]float64{x + 14.6, cy + 1.9, x + 17.4, cy + 4.7}, 1.3, csDim, 0, 0)
	right := x + w - 8
	if !cross.Empty() {
		mx := float64(cross.Min.X+cross.Max.X) / 2
		r.curve([]float64{mx - 2.9, cy - 2.9, mx + 2.9, cy + 2.9}, 1.35, csInk2, 0, 0)
		r.curve([]float64{mx + 2.9, cy - 2.9, mx - 2.9, cy + 2.9}, 1.35, csInk2, 0, 0)
		right = float64(cross.Min.X) - 4
	}
	if b, ok := sb.ssOffer(); ok {
		r.ssBtn(b)
		right = float64(b.r.Min.X) - 8
	}
	n := len(sb.rows())
	count := fmt.Sprintf("%d sounds", n)
	if n == 1 {
		count = "1 sound"
	}
	tx, base := x+25, cy+3.6
	q := strings.ToLower(strings.TrimSpace(sb.q))
	if sb.se != nil {
		q = strings.ToLower(string(sb.se.r))
	}
	if sb.m != nil {
		if cw := capsW(count, 8.6); right-cw > tx+150 || q != "" && right-cw > tx+sansW(q, 11.2)+20 {
			r.caps(right, base-0.5, count, csDim, 8.6, 1)
			right -= cw + 12
		}
	}
	if q != "" {
		q = fitSans(q, right-tx-8, 11.2)
		tw := r.sans(tx, base, q, csInk, 11.2, 600, -1)
		if sb.se != nil {
			r.plate(tx+tw+1.5, cy-6, 1.5, 12, 0.7, colInst, colInst, csNone)
		}
		return
	}
	hint := "Search"
	if sb.se != nil {
		hint = "A few letters of a name or a tag"
		r.plate(tx-0.5, cy-6, 1.5, 12, 0.7, colInst, colInst, csNone)
		tx += 5
	}
	r.sans(tx, base, fitSans(hint, right-tx, 11), csDim, 11, 500, -1)
}

// ssSoundName: a sound as the foot says it: its number and its name
func (u *surface) ssSoundName(row sbRow) string {
	name := strings.TrimSpace(row.name)
	if name == "" {
		name = "-"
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

// ssLevel: how loud the device is now, 0..1 (what the bars beside the heard sound show)
func (u *surface) ssLevel() float64 {
	if d, _ := u.pungDevice(); d != nil && d.s != nil {
		return dbFrac(peakDB(d.s.peak()))
	}
	return 0
}

// ssRowLook: a sound's row: selected (the cursor on it, or the one heard), or the one the device has while no other is
// selected: orange; any other plain
func ssRowLook(selected, have, other bool) (plate bool, ink color.NRGBA) {
	switch {
	case selected:
		return true, csHot
	case have && !other:
		return false, csHot
	}
	return false, csInk2
}

func (u *surface) ssSounds(r *opRec) {
	sb := u.sb
	rows := sb.rows()
	cur := sb.cursor[sb.source]
	if !sb.winSeen && len(rows) > 0 { // (a folder may still be being read)
		sb.winSeen = true
		sb.swShow()
	}
	sb.swClamp()
	x0, cols := sb.ssGrid()
	mid := (x0 + scrW - stripPad) / 2
	say := func(s string) { r.sans(mid, 88, s, csDim, 11.2, 500, 0) }
	switch {
	case sb.m == nil:
		say("Reading the sounds")
		return
	case len(rows) == 0 && sb.combined():
		say("No sound fits")
		return
	case len(rows) == 0:
		say(natural(emptyText(sb)))
		return
	}
	applied, cr := u.ssHearing()
	hears := applied != nil && (cr == nil || !cr.same(*applied)) // another sound than the one the device has is heard
	other := hears || !sb.fresh && cur >= 0 && cur < len(rows) && (cr == nil || !cr.same(rows[cur].ref))
	var under image.Rectangle // (a sound's menu open over the list: what it covers is not drawn)
	if sb.menu != nil {
		under = ssMenuBox(sb.menu)
	}
	for c := 0; c < cols; c++ {
		for j := 0; j < ssRows; j++ {
			i := (sb.winCol+c)*ssRows + j
			if i >= len(rows) {
				break
			}
			row, q := rows[i], ssSound(x0, c, j)
			if q.Overlaps(under) {
				continue
			}
			have := cr != nil && cr.same(row.ref)
			on := i == cur && (!sb.fresh || !hears && have) // the cursor goes ahead of what is heard; a list just opened has none yet
			if sb.fresh && hears {
				on = applied.same(row.ref)
			}
			plate, ink := ssRowLook(on, have, other)
			base := float64(q.Min.Y+q.Max.Y)/2 + 3.9
			right := float64(q.Max.X) - 8
			r.ssRowAt(q, plate, colInst)
			if hears && applied.same(row.ref) { // it is heard: its level, moving
				l := u.ssLevel()
				for k, f := range []float64{0.55, 1, 0.75} {
					h := 2.2 + 7.8*f*math.Max(0.22, l)
					r.plate(right-9+float64(k)*3.6, base-h+0.4, 2.1, h, 1, cMod, cMod, csNone)
				}
				right -= 17
			}
			if row.fav {
				r.disc(right-2.6, base-3.8, 2.6, colInst)
				right -= 10
			}
			marks := 0
			for _, id := range row.colls {
				if id == collFavourites || marks == 2 {
					continue
				}
				if cl, ok := sb.collByID(id); ok {
					cc := collColour(cl.Colour)
					r.plate(right-6, base-7, 6, 6, 1.8, cc, cc, csNone)
					right -= 9
					marks++
				}
			}
			x := float64(q.Min.X) + 8.5
			n := u.ssSoundName(row)
			nw := sansW(n, 11.2)
			if words, _ := tagWords(row); len(words) > 0 { // what it is tagged, quietly, where there is room
				for k := range words {
					words[k] = natural(words[k])
				}
				room := right - x - nw - 12
				t := asciiOnly(strings.Join(words, ", "))
				if sansW(t, 9.4) > room {
					t = asciiOnly(words[0])
				}
				if w := sansW(t, 9.4); w <= room {
					r.sans(right, base-0.3, t, csFaint2, 9.4, 500, 1)
					right -= w + 8
				}
			}
			r.sans(x, base, fitSans(n, right-x, 11.2), ink, 11.2, 600, -1)
		}
	}
	if all := (len(rows) + ssRows - 1) / ssRows; all > cols { // where in the list one is
		tw := scrW - stripPad - x0 - 16
		bw := math.Max(16, tw*float64(cols)/float64(all))
		r.plate(x0+8+(tw-bw)*float64(sb.winCol)/float64(max(1, all-cols)), ssCardB-2.6, bw, 1.8, 0.9, csFaint, csFaint, csNone)
	}
}

var csFaint2 = hexc(0x6b727b)

// ssFoot: what is being heard, or which sound you have; and the buttons for it
func (u *surface) ssFoot(r *opRec) {
	sb := u.sb
	btns := u.ssFootBtns()
	for _, b := range btns {
		r.ssBtn(b)
	}
	x, end, base := stripPad+8.0, float64(btns[len(btns)-1].r.Min.X)-10, ssFootT+ssFootH/2+3.5
	caps := func(s string, c color.NRGBA) {
		x += r.caps(x, base-0.3, s, c, 8.4, -1) + 7
	}
	name := func(s string) {
		s = fitSans(s, math.Max(0, end-x), 11)
		x += r.sans(x, base, s, csInk, 11, 700, -1) + 7
	}
	quiet := func(s string) {
		if end-x > 40 {
			x += r.sans(x, base, fitSans(s, end-x, 10.2), csDim, 10.2, 500, -1) + 7
		}
	}
	tap := map[bool]string{false: "click", true: "tap"}[ssTouch()]
	switch {
	case sb.se != nil && !ssTouch():
		quiet("Enter: done.  Esc: no search")
	case sb.fview:
		quiet("A " + tap + " picks, again: any")
	default:
		_, cr := u.ssHearing()
		row, ok := u.sbRow(sb)
		switch {
		case u.ssHeard():
			if a := sb.tried(); a != nil { // (the cursor may be on its way to another)
				row, _ = sb.rowOf(*a)
			}
			caps("Hearing", cMod)
			name(u.ssSoundName(row))
			if words, _ := tagWords(row); len(words) > 0 {
				for k := range words {
					words[k] = natural(words[k])
				}
				quiet(strings.Join(words, ", "))
			}
		case cr != nil:
			caps("You have", colInst)
			name(cr.Name)
			if ok && sb.m != nil && sb.m.v.Edited {
				quiet("edited")
			}
			if ssTouch() {
				quiet("a tap hears another")
			} else {
				quiet("a click hears another, a right click has more")
			}
		default:
			quiet("A " + tap + " hears a sound")
		}
	}
}

// ssMenuBox: where a sound's menu lies (soundsWinAt)
func ssMenuBox(m *sbMenu) image.Rectangle {
	_, n := menuShown(m)
	return image.Rect(scrW-360-26, sbListTop-4, scrW-22, sbListTop+2+18+n*20+6)
}

// ssMenu: a sound's menu over the list: a card, its sound's name, its items
func (u *surface) ssMenu(r *opRec) {
	m := u.sb.menu
	first, n := menuShown(m)
	shown := m.items[first : first+n]
	w, h := 360.0, float64(18+n*20)
	x, y := scrW-w-24, float64(sbListTop+2)
	r.plate(x-2, y-6, w+4, h+12, 9, alpha(csGround, 0.6), alpha(csGround, 0.6), csNone)
	r.plate(x, y-4, w, h+8, 7.6, csPlate, csCardOn, csCardRng)
	r.caps(x+14, y+11, cutTo(strings.ToUpper(asciiOnly(m.of.name)), w-60, func(s string) float64 { return capsW(s, 8.6) }), csDim, 8.6, -1)
	if len(m.items) > n {
		r.caps(x+w-14, y+11, fmt.Sprintf("%d of %d", m.cur+1, len(m.items)), csDim, 8.6, 1)
	}
	for j, it := range shown {
		i := first + j
		iy := y + 18 + float64(j)*20
		if i == m.cur {
			r.plate(x+6, iy, w-12, 19, 5, csOff, csOff, csNone)
			r.plate(x+6, iy+4, 2.4, 11, 1.2, colInst, colInst, csNone)
		}
		c := csInk
		if it.act == actConfirmDelete {
			c = cWarn
		}
		r.sans(x+15, iy+13.4, fitSans(natural(it.label), w-32, 11), c, 11, 600, -1)
	}
}

// presetsWord: "presets", or "preset" for one
func presetsWord(n int) string {
	if n == 1 {
		return "preset"
	}
	return "presets"
}

// ---- the pointer ----------------------------------------------------------------------------

// ssDrag: a press held in the browser: a tap when it lets go where it went down, or a drag that scrolls its list
type ssDrag struct {
	ev     winEvent
	what   string
	x, y   float64
	col    int // the sounds' first column, or the list's first row, when it went down
	moved  bool
	banked int
}

// ssDown: a press on a list waits for what it becomes (true: it does). Caller holds u.mu.
func (sb *sbState) ssDown(ev winEvent, what string) bool {
	switch what {
	case "sound", "", "bank", "value":
	default:
		return false
	}
	if ev.B != 0 || ev.Ctrl || ev.Clicks >= 2 || sb.menu != nil {
		return false
	}
	if what == "" && ev.X < ssGridX {
		return false
	}
	sb.drag = &ssDrag{ev: ev, what: what, x: ev.X, y: ev.Y, col: sb.winCol}
	if what == "value" {
		sb.drag.col = sb.winFV
	}
	return true
}

// ssMove: the held list goes with the pointer: the sounds across, two columns' way for one; a list up and down
func (u *surface) ssMove(ev winEvent) {
	sb := u.sb
	d := sb.drag
	if d == nil {
		return
	}
	dx, dy := ev.X-d.x, ev.Y-d.y
	if !d.moved && math.Hypot(dx, dy) < 6 {
		return
	}
	d.moved = true
	switch d.what {
	case "sound", "":
		sb.winCol = d.col - int(math.Round(dx/(ssColW/2)))
		sb.swClamp()
	case "value":
		sb.winFV = max(0, min(d.col-int(math.Round(dy/ssRowH)), len(sb.swVals())-ssRows))
	case "bank": // (the banks' list keeps the chosen one in view: a drag walks it)
		if n := int(math.Round(-dy / ssRowH)); n != d.banked {
			u.sbBank(n - d.banked)
			d.banked, sb.winCol = n, 0
		}
	}
	u.dirty.Store(true)
}

// swAgain: the sound heard is kept (or the one from before is back), and the list stays: where Panel | Sounds stands
// beside the window, nothing in it closes it. Caller holds u.mu.
func (u *surface) swAgain(keep bool) {
	sb := u.sb
	if !ssTouch() {
		u.closeSounds(keep)
		return
	}
	lib, d := u.h.sounds, sb.dev
	var r *soundRef
	if row, ok := u.sbRow(sb); ok && keep {
		r = &row.ref
	}
	if sb.timer != nil {
		sb.timer.Stop()
	}
	go func() {
		if keep {
			soundsKept(lib, d, r)
		} else {
			lib.Cancel(d)
		}
		lib.Open(d) //nolint:errcheck // (as the list opened: what can be gone back to from here)
		u.readSounds(!keep)
		u.dirty.Store(true)
	}()
}
