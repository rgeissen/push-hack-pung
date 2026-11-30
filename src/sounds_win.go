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
//   a press on a source, a bank           that source, that bank
//   a press on a sound                    it is heard (auditioned), as where the jog rests
//   a second press on it (a double click), or Enter     it is kept, and the panel is back
//   Escape                                the sound from before, and the panel is back
//   the other button on a sound           its menu (favourite, save, rename, delete)
//   the wheel                             the sounds' columns
//   the arrow keys                        a sound up or down, a column left or right
//
//   over the panel
//   the tag's name, Enter, a double click on a front panel's picture     the list
//   the tag's arrows                      the sound before, the next one: kept at once
//
// A panel without a picture of its own (Pung's pages) has no place for the
// double click: there every column is its control, and a double click is
// that control's default.

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"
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
	swFavX  = scrW - 118                // the foot's star
)

var (
	swGround = color.NRGBA{23, 22, 20, 255}
	swRule   = color.NRGBA{44, 42, 39, 255}
	swAt     = color.NRGBA{46, 43, 39, 255}
	swQuiet  = color.NRGBA{111, 106, 97, 255}
	swText   = color.NRGBA{163, 158, 148, 255}
	swChosen = color.NRGBA{255, 138, 31, 255} // Pung's orange, whatever the instrument
	swInk    = color.NRGBA{26, 18, 6, 255}
	swInkDim = color.NRGBA{90, 50, 4, 255}
)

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
		return v.Factory.Count
	case srcUser:
		return len(v.User)
	case srcFavs:
		return len(v.Favourites)
	case srcNetwork:
		return len(sb.m.net)
	}
	return len(v.Recent)
}

// swBankFirst: the first bank row shown, the current one in view
func (sb *sbState) swBankFirst() int {
	if !sb.hasBanks() {
		return 0
	}
	at := max(0, bankIndex(sb.m.v.Factory))
	return max(0, min(at-swRows/2, sb.m.banksN-swRows))
}

// swShow: the sounds' columns moved so that the cursor is among them
func (sb *sbState) swShow() {
	col := sb.cursor[sb.source] / swRows
	if col < sb.winCol {
		sb.winCol = col
	}
	if col >= sb.winCol+swCols {
		sb.winCol = col - swCols + 1
	}
	sb.swClamp()
}

func (sb *sbState) swClamp() {
	cols := (len(sb.rows()) + swRows - 1) / swRows
	sb.winCol = max(0, min(sb.winCol, cols-swCols))
}

// drawSoundsWin: the browser in a device's window. Caller holds u.mu.
func (u *surface) drawSoundsWin(img *image.NRGBA) {
	sb := u.sb
	rect(img, 0, 0, scrW, scrH, swGround)
	rect(img, swSrcW-1, 0, 1, swFootY, swRule)
	rect(img, swGridX-1, 0, 1, swFootY, swRule)
	rect(img, 0, swFootY, scrW, 1, swRule)

	// the sources
	label(img, 10, swHeadY, "SOURCE", swQuiet, -1)
	for i, s := range sourceNames {
		y := swTop + i*swRowH
		col := swText
		if i == sb.source {
			rect(img, 0, y, swSrcW-1, swRowH, swAt)
			col = cFg
		}
		label(img, 10, y+12, s, col, -1)
		if n := sb.swCount(i); n >= 0 {
			label(img, swSrcW-10, y+12, fmt.Sprint(n), swQuiet, 1)
		}
	}

	// the banks of the source shown
	label(img, swSrcW+10, swHeadY, "BANK", swQuiet, -1)
	if sb.hasBanks() {
		f := sb.m.v.Factory
		at, first := bankIndex(f), sb.swBankFirst()
		for i := 0; i < swRows && first+i < len(f.Banks); i++ {
			y := swTop + i*swRowH
			col := swText
			if first+i == at {
				rect(img, swSrcW, y, swBankW-1, swRowH, swAt)
				col = cFg
			}
			label(img, swSrcW+10, y+12, fitLabel(swBank(f.Banks[first+i].Name), swBankW-20), col, -1)
		}
	}

	// the sounds
	rows := sb.rows()
	cur := sb.cursor[sb.source]
	if !sb.winSeen { // (opened: the cursor's column is among those shown)
		sb.winSeen = true
		sb.swShow()
	}
	sb.swClamp()
	x := swGridX + 10
	head := "SOUNDS"
	if sb.m != nil {
		head = fmt.Sprintf("%d SOUNDS", len(rows))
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
	if row, ok := u.sbRow(sb); ok {
		now := swName(row)
		if row.num > 0 { // (its number says which, where its name is not known yet)
			now = fmt.Sprintf("%03d %s", row.num, now)
		}
		if row.tag != "" && sb.source != srcFactory {
			now = row.tag + "  " + now
		} else if sb.source == srcFactory && sb.m.v.Factory != nil && sb.m.v.Factory.Bank != "" {
			now = bankLabel(sb.m.v.Factory.Bank) + "  " + now
		}
		state := ""
		switch {
		case cr != nil && cr.same(row.ref):
			state = "THE SOUND YOU HAVE"
			if sb.m.v.Edited {
				state = "THE SOUND YOU HAVE, EDITED"
			}
		case applied != nil && applied.same(row.ref):
			state = "HEARING IT, NOT KEPT YET"
		default:
			state = "COMING"
		}
		room := scrW - 12 - x - textWidth(state, nil) - 14
		if room > 40 {
			now = fitLabel(now, room)
			label(img, x, swHeadY, now, cFg, -1)
			x += textWidth(now, nil) + 14
		}
		col := cMod
		if cr != nil && cr.same(row.ref) {
			col = swQuiet
		}
		label(img, x, swHeadY, state, col, -1)
	}
	switch {
	case sb.m == nil:
		label(img, (swGridX+scrW)/2, 84, "READING THE SOUNDS", swQuiet, 0)
	case len(rows) == 0:
		label(img, (swGridX+scrW)/2, 84, fitLabel(emptyText(sb), scrW-swGridX-24), swQuiet, 0)
	default:
		for c := 0; c < swCols; c++ {
			for r := 0; r < swRows; r++ {
				i := (sb.winCol+c)*swRows + r
				if i >= len(rows) {
					break
				}
				row := rows[i]
				cx, cy := swGridX+c*swColW, swTop+r*swRowH
				num, name, star := swQuiet, swText, swChosen
				switch {
				case i == cur:
					rect(img, cx, cy, swColW-2, swRowH, swChosen)
					num, name, star = swInkDim, swInk, swInkDim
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
				n := swName(row)
				if row.name == "" && i != cur {
					name = swQuiet // not heard yet: the number says which, and no name is guessed
				}
				label(img, cx+44, cy+12, fitLabel(n, right-(cx+44)), name, -1)
			}
		}
		// where in the list the columns shown are
		if cols := (len(rows) + swRows - 1) / swRows; cols > swCols {
			tx, tw := swGridX+10, scrW-swGridX-20
			rect(img, tx, swFootY-3, tw, 1, swRule)
			bw := max(12, tw*swCols/cols)
			rect(img, tx+(tw-bw)*sb.winCol/max(1, cols-swCols), swFootY-3, bw, 1, swQuiet)
		}
	}
	if sb.menu != nil {
		u.drawSoundMenu(img, swChosen)
	}

	// the foot: what a press and the keys do here
	fx := 10
	for _, h := range [][2]string{{"CLICK", "HEAR IT"}, {"DOUBLE CLICK OR ENTER", "KEEP IT"}, {"ESC", "BACK TO THE SOUND YOU HAD"}, {"RIGHT CLICK", "SAVE, RENAME, DELETE"}} {
		label(img, fx, swFootY+13, h[0], swText, -1)
		fx += textWidth(h[0], nil) + 7
		label(img, fx, swFootY+13, h[1], swQuiet, -1)
		fx += textWidth(h[1], nil) + 18
	}
	if row, ok := u.sbRow(sb); ok {
		t, col := "* FAVOURITE", swText
		if row.fav {
			t, col = "* A FAVOURITE", swChosen
		}
		label(img, scrW-10, swFootY+13, t, col, 1)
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

// soundsWinAt: what of the list is at a place: "menu" (an item of the open
// menu, -1 beside it), "src", "bank", "sound" (its place in the list), "fav",
// or "". Caller holds u.mu.
func (u *surface) soundsWinAt(x, y int) (string, int) {
	sb := u.sb
	if sb == nil || x < 0 || x >= scrW || y < 0 || y >= scrH {
		return "", -1
	}
	if m := sb.menu; m != nil { // (drawSoundMenu's card)
		w := 360
		mx, my := scrW-w-24, sbListTop+2
		if x >= mx && x < mx+w && y >= my+18 && y < my+18+len(m.items)*20 {
			return "menu", (y - my - 18) / 20
		}
		return "menu", -1
	}
	if y >= swFootY {
		if x >= swFavX {
			return "fav", 0
		}
		return "", -1
	}
	if y < swTop {
		return "", -1
	}
	r := (y - swTop) / swRowH
	switch {
	case x < swSrcW:
		if r < len(sourceNames) {
			return "src", r
		}
	case x < swGridX:
		if sb.hasBanks() && r < swRows {
			if i := sb.swBankFirst() + r; i < sb.m.banksN {
				return "bank", i
			}
		}
	default:
		c := (x - swGridX) / swColW
		if c < swCols && r < swRows {
			if i := (sb.winCol+c)*swRows + r; i < len(sb.rows()) {
				return "sound", i
			}
		}
	}
	return "", -1
}

// winSounds: what the pointer or a key did while the list is shown.
func (u *surface) winSounds(w *winView, ev winEvent, x, y int) {
	u.mu.Lock()
	defer u.mu.Unlock()
	sb := u.sb
	if sb == nil || u.view != "sounds" {
		return
	}
	defer u.wake()
	to := func(i int) { // the cursor on a sound: it is heard where the cursor rests
		if i == sb.cursor[sb.source] {
			return
		}
		sb.cursor[sb.source], sb.confirm = i, ""
		u.sbAudition()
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
			sb.source, sb.level, sb.confirm, sb.winCol = i, lvSound, "", 0
			sb.swShow()
		case "bank":
			if at := max(0, bankIndex(sb.m.v.Factory)); i != at {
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
				u.closeSounds(true)
				break
			}
			to(i)
		case "fav":
			u.sbAction(actFav, true)
		}
	case "wheel":
		w.jogAcc += ev.DY / winJogPx
		var n int
		if n, w.jogAcc = whole(w.jogAcc); n != 0 {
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
			if n := len(sb.rows()); n > 0 {
				to(max(0, min(n-1, i)))
				sb.swShow()
			}
		}
		switch ev.K {
		case "Enter":
			u.closeSounds(true)
		case "Escape":
			u.closeSounds(false)
		case "ArrowDown":
			move(1)
		case "ArrowUp":
			move(-1)
		case "ArrowRight":
			move(swRows)
		case "ArrowLeft":
			move(-swRows)
		}
	}
}

// ---- over the panel: the tag, and the sound before and after --------------

// the tag's place: under the upper buttons' row, at the screen's right
const (
	swTagY = topH + 3
	swTagH = 15
	swTagA = 16 // an arrow's cell
)

// soundTag: what the tag says of the device's sound ("SOUNDS" while it has
// no name yet). Caller holds u.mu.
func (u *surface) soundTag() string {
	t := u.soundTitle()
	if t == "" {
		return "SOUNDS"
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
	u.tagR = [3]image.Rectangle{
		image.Rect(x, swTagY, x+swTagA, swTagY+swTagH),
		image.Rect(x+swTagA, swTagY, x+swTagA+nw, swTagY+swTagH),
		image.Rect(x+swTagA+nw, swTagY, scrW-5, swTagY+swTagH),
	}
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
	return u.win != nil && u.winPtr && u.view == "chain" && u.open && u.hasSounds()
}

// soundTagAt: which part of the tag is at a place: -1 the sound before, 0
// the name, 1 the next one; ok false: none. Caller holds u.mu.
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
