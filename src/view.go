package main

// view.go: the Pung view, drawn for the Push panel: the device row or the
// way back on top, the 8 parameter cells, Live's tracks or the open
// device's pages at the bottom (surface.go has the controls).

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/image/font"
)

func rgb(r, g, b uint8) color.NRGBA { return color.NRGBA{r, g, b, 255} }

// drawChain: the upper row, the 8 parameter cells, the lower row.
func (u *surface) drawChain(img *image.NRGBA, peak float64) {
	u.stripHome() // (a strip's view stays in its compartment: strips.go)
	u.soundGlance()
	u.rowDrawn = [8]bool{} // (which columns show a switch, a list or a stepper this frame: rowelems.go)
	sc := slotColor(u.slot)
	p, cm, b := u.currentBank()
	if r := recOf(img); u.hw.on && r != nil && u.hwWaits(r, p) {
		if !u.open {
			u.hwDevices(r, peak, p)
			u.hwTracks(r)
		}
		return // (pushviews.go)
	}
	// A device its host asked for that the governor makes wait (devices.go, heldBack): Live has it on the
	// track and Pung has no device behind it yet. The screen says so and why, before anything else is drawn:
	// an instrument's own panel is drawn from what the instrument says of itself, device or not, and showed
	// OsTIrus's knobs at rest for a device that was not there (seen on the owner's Push, 2026-12-08).
	if d, _ := u.pungDevice(); d == nil && u.h != nil && u.h.prov != nil && p.Kind != "add" {
		if first, why, ok := heldHint(p.Name, u.h.prov.heldNow()); ok {
			rect(img, 0, 0, scrW, scrH, cBlack)
			rect(img, 0, 0, scrW, 2, sc)
			label(img, scrW/2, 62, fitLabel(first, 900), cFg, 0)
			label(img, scrW/2, 84, fitLabel("PUNG'S GOVERNOR STARTS AN EMULATOR ONLY WHILE THERE IS ROOM TO PLAY IT CLEANLY", 900), cDim, 0)
			label(img, scrW/2, 104, fitLabel(why, 900), cDim, 0)
			return
		}
	}
	// An emulator still starting (its status says Booting or Starting: the firmware being read and run) plays
	// nothing yet: the screen says so, with its time, rather than an instrument's panel at rest (docs/WAITING.md)
	if d, _ := u.pungDevice(); d != nil && p.Kind != "add" {
		if what, since := u.starting(d); what != "" {
			rect(img, 0, 0, scrW, scrH, cBlack)
			rect(img, 0, 0, scrW, 2, sc)
			label(img, scrW/2, 62, fitLabel(strings.ToUpper(what), 900), cFg, 0)
			label(img, scrW/2, 84, "IT PLAYS AS SOON AS IT HAS STARTED: NOTHING TO PRESS", cDim, 0)
			label(img, scrW/2, 104, fmt.Sprintf("%d:%02d", int(since.Seconds())/60, int(since.Seconds())%60), cDim, 0)
			return
		}
	}
	// the sound as it is now, for the live pictures (livehub.go)
	ls := u.liveSess()
	u.liveOut, u.liveDrew = liveOut{}, false
	if ls != nil {
		u.liveOut = ls.frame()
	}
	liveKeys := u.readLiveKeys(ls, u.liveOut, p, b)
	liveMod := u.readLiveMod(ls, u.liveOut, p)
	defer func() { u.fxUsed = u.liveDrew || liveKeys || liveMod }()
	if u.assignActive() && cm != nil {
		if u.readModMap(false) != nil {
			defer u.ownFrame(img, p, b, sc)()
			u.drawAssign(img, p, cm, sc) // ASSIGN in a segment (assign.go)
			return
		}
		u.assignLeave() // the module no longer answers its map: back to the segment, never a blank screen
	}
	if u.hw.on {
		if u.drawHW(img, p, cm, b, ls, peak) {
			return // the Push's own display in the new look (pushlook.go)
		}
		if r := recOf(img); r != nil {
			u.hwNothing(r, p, cm)
			u.hwDevices(r, peak, p)
			u.hwTracks(r)
			return
		}
	} else if stripOf(img) && u.drawStrip(img, p, cm, b, ls) {
		return // a device's window as a strip (strip.go)
	}
	defer u.ownFrame(img, p, b, sc)()
	if u.drawTakeover(img, p, cm, b, sc) {
		// the screen is the module's, but the way back and the pages are
		// Push's: over it for a moment (surface.go: rowsUntil)
		segp := u.segPanel() // the panel has segments (segments.go)
		segc, _ := u.segSync()
		// in a segment no top row at all: the device's name, SOUNDS and EXIT
		// say nothing there (the segment's name is filled below, upper 7 lit
		// white, nudge left leaves)
		if time.Now().Before(u.rowsUntil) && !(segc != nil && u.segMode == segSegment) {
			y, h := botY+3, scrH-botY-6
			rect(img, 0, 0, scrW, topH, cBlack)
			rect(img, 0, 0, scrW, 2, sc)
			drawBack(img, strings.ToUpper(p.Name), sc)
			if u.hasSounds() {
				drawSoundsButton(img, sc)
			}
			if segp != nil && segc == nil {
				drawSegmentsButton(img, "", sc)
			}
			// (a panel that names its lower buttons keeps them: override.go
			// drawsTabs; in segment mode the lower row is the segments')
			if c := u.takeoverComp(p, b); segc == nil && (c == nil || !c.drawsTabs) {
				rect(img, 0, botY, scrW, scrH-botY, cBlack)
				drawPageRow(img, y, h, cm, u.pageSlots(), u.bank, sc)
			}
		}
		// segment mode: the segments marked on the panel, their names over
		// the lower buttons, EXIT over upper 7 (segments.go)
		u.drawSegments(img, segc, sc)
		return
	}
	rect(img, 0, 0, scrW, 2, sc)

	// top bar: the track's devices, or the way back out of the open one
	// (as on Push)
	nb := 1
	hdRight := scrW - 8
	if u.open {
		drawBack(img, strings.ToUpper(p.Name), sc)
		if u.hasSounds() { // the device's own action, over upper button 8
			drawSoundsButton(img, sc)
			hdRight = soundsButton*colW - 8
		}
	} else {
		nb = u.drawDeviceRow(img, sc)
	}
	hd := header{page: u.bank, meter: true, peak: peak}
	if cm != nil {
		hd.pages = len(cm.Banks)
	}
	if u.liveActive() { // the Live track, in its colour, and the bank
		name, col := u.live.state().trackHeader()
		hd.track, hd.trackCol = strings.ToUpper(name), color.NRGBA{uint8(col >> 16), uint8(col >> 8), uint8(col), 255}
		if col == 0 {
			hd.trackCol = cFg
		}
		if cm != nil && u.bank < len(cm.Banks) {
			hd.bank = strings.ToUpper(cm.Banks[u.bank].Name)
			if cl := cm.Banks[u.bank].CompLabel; cl != "" && !strings.EqualFold(cl, cm.Banks[u.bank].Name) {
				hd.bank = strings.ToUpper(cl) + " / " + hd.bank // the compartment, then its page
			}
		}
		// the level is the Pung device's: another device has none here
		hd.meter = p.Kind != "other" && p.Kind != "add"
		if hd.meter {
			hd.sound = u.soundTitle()
		}
	}
	if set := u.ov.get(u.h.modulesDir, p.Module); set != nil && set.failed != "" && cm != nil && b != nil {
		hd.warn = "INSTRUMENT UI OFF"
	}
	hd.right = hdRight
	drawHeader(img, nb*colW+4, hd, sc)

	// cells
	switch {
	case p.Kind == "other":
		label(img, scrW/2, 76, fitLabel(strings.ToUpper(p.Name)+" IS NOT A PUNG DEVICE", 900), cDim, 0)
		label(img, scrW/2, 96, "PUSH'S OWN DEVICE VIEW SHOWS IT: PRESS DEVICE VIEW", cDim, 0)
	case p.Kind == "add" || (p.Kind == "synth" && p.Module == ""):
		msg := "PRESS ADD OR A + BUTTON TO PUT AN INSTRUMENT HERE"
		if p.Kind == "synth" {
			msg = "NO INSTRUMENT YET: PRESS SWAP TO CHOOSE ONE"
		}
		label(img, scrW/2, 84, msg, cDim, 0)
		// the way to this Push from elsewhere, where there is room for it:
		// its page's address, and the code pung.live's Deployments page
		// takes while it is in no account (pair.go; the owner, 2026-12-02)
		if p.Kind == "add" && u.h != nil && u.h.peers != nil {
			if addr, code := u.h.peers.pairLines(); addr != "" || code != "" {
				y := 108
				if addr != "" {
					label(img, scrW/2, y, fitLabel(addr, 900), cDim, 0)
					y += 18
				}
				if code != "" {
					label(img, scrW/2, y, fitLabel(code, 900), cFg, 0)
				}
			}
		}
	case cm == nil || b == nil:
		label(img, scrW/2, 84, fitLabel(strings.ToUpper(p.Name)+" HAS NO PARAMETERS", 900), cDim, 0)
	default:
		// a module's own widgets first; the columns they cover show only
		// their names and values, under the widget
		covered := make([]bool, 8)
		set := u.ov.get(u.h.modulesDir, p.Module)
		// the module's theme (push.theme, theme.go): the band between Push's
		// rows in the instrument's colours and knobs
		th := set.theme(sc)
		u.pal = th
		defer func() { u.pal = nil }()
		if th != nil {
			rect(img, 0, topH, scrW, botY-topH, th.ground)
		}
		touchedKey := ""
		if u.touched >= 0 && u.touched < len(b.Keys) {
			touchedKey = b.Keys[u.touched]
		}
		if u.ptrKey != "" {
			touchedKey = u.ptrKey // (a picture's point a window's pointer holds)
		}
		comp := set.compartment(b.Compartment)
		screen, skeys := comp.pageScreen(b.Page)
		if comp != nil && comp.takeover {
			// a full-panel screen is the open device's (drawTakeover); at
			// chain level its page shows as knobs, between Push's two rows
			screen = nil
		}
		if screen != nil && set.failed == "" && !set.off {
			// a custom screen: the compartment (or this page of it) draws the
			// whole band, with every one of its keys' values; the encoders'
			// names and values stay under it
			pl := placement{w: &ovWidget{keys: skeys, draw: screen}, col: 0, span: 8, info: u.takeoverInfo(p, cm, b, comp),
				live: ls, liveOut: u.liveOut, liveKey: fmt.Sprintf("push/%s/%s/screen", p.Module, b.Name), fx: p.Kind == "fx", pal: th}
			if set.render(img, pl, u.ovValues(p, cm, skeys), touchedKey, sc) {
				for c := range covered {
					covered[c] = true
				}
			} else {
				u.say("INSTRUMENT UI OFF: " + set.failed)
			}
		} else {
			for _, pl := range set.place(b.Keys) {
				pl.info = map[string]any{"$live": u.liveInfo()}
				pl.live, pl.liveOut, pl.fx, pl.pal = ls, u.liveOut, p.Kind == "fx", th
				pl.liveKey = fmt.Sprintf("push/%s/%s/w%d", p.Module, b.Name, pl.col)
				touched := ""
				if u.touched >= pl.col && u.touched < pl.col+pl.span {
					touched = b.Keys[u.touched]
				}
				if u.ptrKey != "" && slices.Contains(pl.w.keys, u.ptrKey) {
					touched = u.ptrKey
				}
				if set.render(img, pl, u.ovValues(p, cm, pl.w.keys), touched, sc) {
					for c := pl.col; c < pl.col+pl.span; c++ {
						covered[c] = true
					}
				} else {
					u.say("INSTRUMENT UI OFF: " + set.failed)
				}
			}
		}
		// Pung's own pictures, for structures it recognizes, over columns no
		// module widget took (visuals.go)
		starts := make([]bool, 9)
		for _, g := range pictureGroups(b.Keys) {
			if slices.Contains(covered[g.start:g.end], true) {
				continue
			}
			r := image.Rect(g.start*colW+4, ovTop, g.end*colW-4, ovTop+ovHeight)
			key := fmt.Sprintf("push/%s/%s/%s/%d", p.Module, b.Name, g.kind, g.start)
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
					x := u.ovValues(p, cm, []string{k})[k]
					return x, x.Known
				})
			}
			drawPictureThemed(img, r, g, gv, touchedKey, th.accentOr(sc), ls, u.liveOut, key, th)
			for c := g.start; c < g.end; c++ {
				covered[c] = true
			}
			starts[g.start], starts[g.end] = true, true
		}
		for i := 1; i < 8; i++ {
			if !(covered[i] && covered[i-1]) || starts[i] || u.ovBoundary(set, b.Keys, i) {
				rect(img, i*colW, 30, 1, 102, palOf(th).faint)
			}
		}
		for i, key := range b.Keys {
			if key == "" {
				continue
			}
			switch m := cm.Params[key]; {
			case covered[i]:
				u.drawUnderWidget(img, i, p, m, key, sc)
			case m != nil && m.Type == "file" && m.File != nil:
				u.drawFileCell(img, i, p, cm, m, key, sc, b.Keys) // a file: its outline and name (files_view.go)
			default:
				u.drawCell(img, i, p, m, key, sc)
			}
		}
		// the detail card, only when asked for (settings.go: on the Push the
		// touched cell shows it in place), and never over a picture: the
		// picture shows the touch itself, and a card would hide it
		if u.h.settings.get().TouchCard && u.peekEnc >= 0 && u.peekEnc < len(b.Keys) && !covered[u.peekEnc] && time.Now().Before(u.peekUntil) && b.Keys[u.peekEnc] != "" {
			u.drawPeek(img, u.peekEnc, p, cm.Params[b.Keys[u.peekEnc]], b.Keys[u.peekEnc], sc)
		}
	}

	// a device switched off: its parameters greyed, as Push shows it
	if u.liveActive() {
		if devs, sel := u.live.state().deviceRow(); selectedDeviceIndex(devs, sel) >= 0 && !devs[selectedDeviceIndex(devs, sel)].Active {
			if rc := recOf(img); rc != nil {
				rc.region("G", 0, topH, scrW, botY-topH, 45)
			}
			for py := topH; py < botY; py++ {
				for px := 0; px < scrW; px++ {
					c := img.NRGBAAt(px, py)
					g := uint8((int(c.R)*3 + int(c.G)*6 + int(c.B)) / 10 * 45 / 100)
					img.SetNRGBA(px, py, color.NRGBA{g, g, g, 255})
				}
			}
		}
	}
	// lower row: the open device's pages, or Live's tracks (as on Push)
	y, h := botY+3, scrH-botY-6
	if u.open && cm != nil {
		drawPageRow(img, y, h, cm, u.pageSlots(), u.bank, sc)
		return
	}
	u.drawTrackRow(img, y, h)
}

// drawBack: the open device's name over upper button 1, which leaves it.
func drawBack(img *image.NRGBA, name string, sc color.NRGBA) {
	for k := 0; k < 5; k++ { // <
		rect(img, 10+k, 12-k, 1, 2*k+1, sc)
	}
	// up to 13 letters whole ("CLEMENTINE-XT" was cut to "CLEMENTINE-."):
	// a little into the second column, whose top row stays empty here
	label(img, 22, 17, fitLabel(name, colW-6), sc, -1)
}

// drawSoundsButton: SOUNDS over the open device's last upper button.
func drawSoundsButton(img *image.NRGBA, sc color.NRGBA) {
	label(img, soundsButton*colW+colW/2, 17, "SOUNDS", sc, 0)
}

// arrowCell: a row's "more" arrow in column col (dir -1 left, 1 right).
func arrowCell(img *image.NRGBA, col, cy, dir int, c color.NRGBA) {
	cx := col*colW + colW/2
	rect(img, cx-6, cy, 12, 1, c)
	for k := 0; k < 5; k++ {
		rect(img, cx+dir*(6-k), cy-k, 1, 2*k+1, c)
	}
}

// drawPageRow: the open device's pages under the lower buttons, the shown
// one filled; an arrow where the row goes on (surface.go: rowSlots).
func drawPageRow(img *image.NRGBA, y, h int, cm *compMeta, slots [8]int, cur int, sc color.NRGBA) {
	strip := stripOf(img)
	for j, s := range slots {
		x, w := j*colW+7, colW-14
		switch {
		case s == slotLeft:
			arrowCell(img, j, y+h/2, -1, sc)
		case s == slotRight:
			arrowCell(img, j, y+h/2, 1, sc)
		case s < 0 || s >= len(cm.Banks):
		default:
			name := fitLabel(strings.ToUpper(cm.Banks[s].Name), w-12)
			if strip {
				tabCell(img, j, y, h, name, s == cur, sc)
				continue
			}
			if s == cur {
				rect(img, x, y, w, h, sc)
				label(img, x+8, y+14, name, cBlack, -1)
			} else {
				label(img, x+8, y+14, name, sc, -1)
			}
		}
	}
}

// pageTabs: the lower row's eight buttons as names (drawPageRow's, for a
// module drawing them itself), and which of them is the page shown.
func pageTabs(cm *compMeta, slots [8]int, cur int) ([]string, int) {
	tabs, tab := make([]string, 8), -1
	for j, s := range slots {
		switch {
		case s == slotLeft:
			tabs[j] = "<"
		case s == slotRight:
			tabs[j] = ">"
		case cm != nil && s >= 0 && s < len(cm.Banks):
			tabs[j] = cm.Banks[s].Name
			if s == cur {
				tab = j
			}
		}
	}
	return tabs, tab
}

// valueBaseline: where a value in face sits so its capitals centre on cy.
func valueBaseline(cy int, face font.Face) int {
	if face == nil {
		return cy + 5 // Tamzen: capitals 9 px
	}
	return cy + face.Metrics().CapHeight.Ceil()/2
}

// header: what the top bar's right side says.
type header struct {
	track       string
	trackCol    color.NRGBA
	bank        string // COMPARTMENT / PAGE
	sound       string // the device's sound (docs/PRESETS.md), "*" first when edited
	warn        string // a module's UI switched off
	page, pages int    // the bank, of how many (one or none: no indicator)
	meter       bool   // a level to show
	peak        float64
	right       int // where it ends (0: the screen's edge): an open device's SOUNDS takes the last column
}

// header layout, in pixels
const (
	hdBase   = 17 // the text baseline, as the device row's
	hdMeterW = 50
	hdGap    = 14
)

// drawHeader draws the top bar's right side in x0..the screen's edge (the
// device or bank row ends at x0), laid out from the right: the page
// indicator first, because Page < > is how a module's banks are reached and
// it must always show where they are; then the level meter; then the
// warning, the page's name and the track, each cut to the room left and
// left out below three letters. Nothing crosses x0.
func drawHeader(img *image.NRGBA, x0 int, hd header, sc color.NRGBA) {
	xr := scrW - 8
	if hd.right > 0 {
		xr = hd.right
	}
	room := func() int { return xr - x0 }
	if hd.pages > 1 {
		if w := pageIndicatorWidth(hd.page, hd.pages); w <= room() {
			drawPageIndicator(img, xr-w, hd.page, hd.pages)
			xr -= w + hdGap
		}
	}
	if hd.meter && hdMeterW <= room() {
		hmeter(img, xr-hdMeterW, 10, hdMeterW, 7, dbFrac(hd.peak), sc)
		xr -= hdMeterW + hdGap
	}
	for _, t := range []struct {
		s     string
		c     color.NRGBA
		whole bool // a warning is read whole or not at all
	}{{hd.warn, cWarn, true}, {hd.sound, cFg, false}, {hd.bank, cDim, false}, {hd.track, hd.trackCol, false}} {
		if t.s == "" || room() < 3*7 || (t.whole && textWidth(t.s, nil) > room()) {
			continue
		}
		s := fitLabel(t.s, room())
		label(img, xr, hdBase, s, t.c, 1)
		xr -= textWidth(s, nil) + hdGap
	}
}

func pageIndicatorWidth(page, pages int) int {
	return 6 + 6 + textWidth(fmt.Sprintf("%d/%d", page+1, pages), nil) + 6 + 6
}

// drawPageIndicator: < 3/12 >, at x. An arrow is bright where Page < or >
// goes somewhere (its button is lit then too, surface.go), faint where not.
func drawPageIndicator(img *image.NRGBA, x, page, pages int) {
	s := fmt.Sprintf("%d/%d", page+1, pages)
	cy := hdBase - 5
	on := func(b bool) color.NRGBA {
		if b {
			return cFg
		}
		return cFaint
	}
	for k := 0; k < 5; k++ { // left: the point at x
		rect(img, x+k, cy-k, 1, 2*k+1, on(page > 0))
	}
	label(img, x+12, hdBase, s, cDim, -1)
	xr := x + pageIndicatorWidth(page, pages) - 1
	for k := 0; k < 5; k++ {
		rect(img, xr-k, cy-k, 1, 2*k+1, on(page < pages-1))
	}
}

// drawDeviceRow: the selected track's devices over the upper buttons, as
// Push's device view shows them: the one holding the selected device
// filled (its button opens it), the one under the jog wheel framed, a
// device switched off dimmed, an arrow where there are more, and Push's "+"
// after the last. Returns how many columns it used.
func (u *surface) drawDeviceRow(img *image.NRGBA, sc color.NRGBA) int {
	devs, sel := u.live.state().deviceRow()
	n := 0
	for i, s := range u.deviceSlots() {
		x := i * colW
		switch {
		case s == slotLeft:
			arrowCell(img, i, 12, -1, sc)
		case s == slotRight:
			arrowCell(img, i, 12, 1, sc)
		case s < 0:
			continue
		case s == len(devs): // Push's "+": add a device after these
			rect(img, x+colW/2-5, 12, 11, 1, sc)
			rect(img, x+colW/2, 7, 1, 11, sc)
			if s == u.focus {
				frameRect(img, x+colW/2-12, 5, 25, 15, cFg)
			}
		default:
			d := devs[s]
			name := fitLabel(strings.ToUpper(d.Name), colW-20)
			switch {
			case d.I == sel && !d.Active:
				rect(img, x+8, 5, colW-16, 15, cLine)
				label(img, x+colW/2, 17, name, cBlack, 0)
			case d.I == sel:
				rect(img, x+8, 5, colW-16, 15, sc)
				label(img, x+colW/2, 17, name, cBlack, 0)
			case !d.Active:
				label(img, x+colW/2, 17, name, cLine, 0)
			default:
				label(img, x+colW/2, 17, name, cDim, 0)
			}
			if s == u.focus && d.I != sel {
				frameRect(img, x+8, 5, colW-16, 15, cFg)
			}
		}
		n = i + 1
	}
	return n
}

// drawTrackRow: Live's tracks under the lower buttons, as Push's device view
// shows them: the page of 8 holding the selected track, each in its colour,
// the selected one filled. A marker at an edge says there are more.
func (u *surface) drawTrackRow(img *image.NRGBA, y, h int) {
	page, first, sel := u.trackPage()
	tracks, _ := u.live.state().trackRow()
	drawTrackCells(img, y, h, page, first, sel, len(tracks))
}

// drawTrackCells: page (the tracks first.. of total), sel the selected one.
func drawTrackCells(img *image.NRGBA, y, h int, page []liveTrack, first, sel, total int) {
	if first > 0 {
		for k := 0; k < 5; k++ {
			rect(img, 1+k, y+h/2-k, 1, 2*k+1, cFg)
		}
	}
	if first+8 < total {
		for k := 0; k < 5; k++ {
			rect(img, scrW-2-k, y+h/2-k, 1, 2*k+1, cFg)
		}
	}
	for j, t := range page {
		x, w := j*colW+7, colW-14
		tc := color.NRGBA{uint8(t.Color >> 16), uint8(t.Color >> 8), uint8(t.Color), 255}
		if t.Color == 0 {
			tc = cDim
		}
		name := fitLabel(strings.ToUpper(t.Name), w-12)
		if first+j == sel {
			rect(img, x, y, w, h, tc)
			label(img, x+8, y+14, name, cBlack, -1)
			continue
		}
		rect(img, x, y+h-2, w, 2, tc)
		label(img, x+8, y+14, name, cFg, -1)
	}
}

func (u *surface) drawCell(img *image.NRGBA, col int, p position, m *paramMeta, key string, sc color.NRGBA) {
	P := palOf(u.pal) // the module's theme on its default pages (theme.go)
	cx := col*colW + colW/2
	v, ok := u.vals[u.valKey(p, key)]
	if m == nil {
		m = &paramMeta{Key: key, Name: key, Type: "string", ReadOnly: true}
	}
	// A touched cell shows what Move's detail card showed, in place (the
	// card is a setting, settings.go): the range at the gauge's ends, a
	// list's neighbouring options, and fine adjustment.
	touched := u.touched == col
	nameCol := P.dim
	if touched {
		nameCol = P.fg
		rect(img, cx-16, 43, 32, 2, sc)
	}
	if stripOf(img) {
		drawName(img, cx, 38, nameFor(m, colW-10, u.sections()...), nameCol, 0)
	} else {
		label(img, cx, 38, fitLabel(strings.ToUpper(m.pageName()), colW-10), nameCol, 0)
	}
	if stripOf(img) && u.drawRowElement(img, col, p, m, key, sc) {
		return // a switch, a list, a stepper or a fact (rowelems.go)
	}
	val, unit := m.display(v, ok)
	switch {
	case m.Type == "enum":
		box := P.line
		if touched {
			box = sc
		}
		frameRect(img, cx-44, 64, 88, 28, box)
		if stripOf(img) {
			ev, sz := fitMono(val, 80)
			drawMono(img, cx, monoBaseline(78, sz), ev, P.fg, sz, 0)
		} else {
			ev, ef := fitValue(val, 80)
			styled(img, cx, valueBaseline(78, ef), ev, P.fg, ef, 0)
		}
		if n := len(m.Options); touched && n > 1 && ok {
			// where a turn goes next, either way
			i, _ := m.enumIndex(v)
			if i > 0 {
				label(img, cx-55, 124, "<"+fitLabel(strings.ToUpper(m.Options[i-1]), 47), P.dim, -1)
			}
			if i < n-1 {
				label(img, cx+55, 124, fitLabel(strings.ToUpper(m.Options[i+1]), 47)+">", P.dim, 1)
			}
		}
		if n := len(m.Options); n > 1 && n <= 12 {
			i, _ := m.enumIndex(v)
			x0 := cx - (n-1)*9/2
			for k := 0; k < n; k++ {
				c := P.line
				if k == i {
					c = P.accentOr(sc)
				}
				disc(img, float64(x0+k*9), 102, 2.2, c)
			}
		} else if n > 12 {
			i, _ := m.enumIndex(v)
			label(img, cx, 106, fmt.Sprintf("%d/%d", i+1, n), P.dim, 0)
		}
	case m.Type == "string":
		if stripOf(img) {
			sv, sz := fitMono(val, colW-10)
			drawMono(img, cx, monoBaseline(78, sz), sv, P.fg, sz, 0)
			return
		}
		sv, sf := fitValue(val, colW-10)
		styled(img, cx, valueBaseline(78, sf), sv, P.fg, sf, 0)
		return
	default:
		arcCol := P.accentOr(sc)
		if touched {
			arcCol = sc
		}
		gaugeP(img, cx, knobCY, m.frac(v), m.Bipolar, arcCol, m.ReadOnly, touched, P)
		if now, ok := u.modNow(key); ok && !m.ReadOnly {
			modMark(img, cx, knobCY, m.frac(v), m.frac(now), P)
		}
		if !stripOf(img) || m.ReadOnly {
			// (the Push's look: how far Pung's modulation takes it is ASSIGN's to show there)
		} else if lo, hi, ok := u.pmodRange(key, m.frac(v)); ok {
			modRangeMark(img, cx, knobCY, lo, hi, P) // how far Pung's own modulation takes it (modrange.go)
		}
		if touched && !m.ReadOnly && m.Max > m.Min {
			// the range, at the ends of the arc
			lo, _ := m.display(strconv.FormatFloat(m.Min, 'f', -1, 64), true)
			hi, _ := m.display(strconv.FormatFloat(m.Max, 'f', -1, 64), true)
			// numbers never cut: -24000 is -24K, or not shown
			lo, hi = fitRange(lo, hi, 40)
			label(img, cx-52, 107, lo, P.dim, -1)
			label(img, cx+52, 107, hi, P.dim, 1)
			// fine adjustment, beside the dial: there while Shift would
			// give it, lit while Shift is held
			if m.fineApplies() {
				if u.shift {
					rect(img, cx+29, knobCY-6, 30, 13, sc)
					label(img, cx+44, knobCY+4, "FINE", cBlack, 0)
				} else {
					label(img, cx+44, knobCY+4, "FINE", P.line, 0)
				}
			}
		}
	}
	if m.Type != "enum" {
		// the value and its unit, inside the column: the value keeps its
		// room first, and the unit goes before the value is cut
		const room = colW - 14 // a margin each side: neighbours never meet
		// the strip look: the value in the window's face, its unit beside it in the same, smaller and quiet
		if stripOf(img) {
			uw := 0
			if unit != "" {
				uw = monoWidth(unit, 11) + 3
			}
			v, sz := fitMono(val, room-uw)
			if unit != "" && v != val {
				if v2, sz2 := fitMono(val, room); v2 == val {
					v, sz, unit, uw = v2, sz2, "", 0
				}
			}
			w := monoWidth(v, sz)
			x := cx - (w+uw)/2
			drawMono(img, x, 127, v, P.fg, sz, -1)
			if unit != "" {
				drawMono(img, x+w+3, 127, unit, P.dim, 11, -1)
			}
			return
		}
		uw := 0
		if unit != "" {
			uw = textWidth(unit, nil) + 3
		}
		v, f := fitValue(val, room-uw)
		if unit != "" && v != val {
			if v2, f2 := fitValue(val, room); v2 == val {
				v, f, unit, uw = v2, f2, "", 0
			}
		}
		w := textWidth(v, f)
		x := cx - (w+uw)/2
		styled(img, x, 127, v, P.fg, f, -1)
		if unit != "" {
			label(img, x+w+3, 127, unit, P.dim, -1)
		}
	}
}

// ovBoundary: column i starts a new widget (two widgets side by side).
func (u *surface) ovBoundary(set *overrideSet, keys []string, i int) bool {
	for _, pl := range set.place(keys) {
		if pl.col == i {
			return true
		}
	}
	return false
}

// drawUnderWidget: a covered column keeps its name and value, below the widget.
func (u *surface) drawUnderWidget(img *image.NRGBA, col int, p position, m *paramMeta, key string, sc color.NRGBA) {
	P := palOf(u.pal) // the module's theme on its default pages (theme.go)
	cx := col*colW + colW/2
	if m == nil {
		m = &paramMeta{Key: key, Name: key, Type: "string", ReadOnly: true}
	}
	v, ok := u.vals[u.valKey(p, key)]
	val, unit := m.display(v, ok)
	nameCol := P.dim
	if u.touched == col {
		nameCol = P.fg
	}
	if unit != "" {
		val += " " + unit
	}
	// the value is what the hand is after: the name gives way, never it,
	// and goes altogether where less than four letters of it would show;
	// 16 px between neighbours, so a row of them reads as columns
	const room = colW - 16
	val = fitLabel(strings.ToUpper(val), room)
	if stripOf(img) {
		// the name as a name, written out as far as it goes, then the value as a value (its own case: "Hz", not
		// "HZ"): centred together
		val, _ = m.display(v, ok)
		if unit != "" {
			val += " " + unit
		}
		val, _ = fitMono(val, room)
		const vsz = 13 // (a row under a picture: the label face's height, not a cell's value)
		vw := monoWidth(val, vsz)
		name := ""
		if left := room - vw - 6; left >= nameWidth("Abcd") {
			name = nameFor(m, left, u.sections()...)
		}
		nw := 0
		if name != "" {
			nw = nameWidth(name) + 6
		}
		x0 := cx - (nw+vw)/2
		if name != "" {
			drawName(img, x0, 122, name, nameCol, -1)
		}
		drawMono(img, x0+nw, 122, val, P.fg, vsz, -1)
	} else {
		name := m.rowName()
		if left := room - textWidth(val, nil) - 7; left >= 5*7 {
			val = fitLabel(strings.ToUpper(name), left) + " " + val
		}
		label(img, cx, 122, val, nameCol, 0)
	}
	if u.touched == col {
		rect(img, cx-16, 126, 32, 2, sc)
	}
	// modulation moving it: its place on a short track under the value
	// (livemod.go), the knob's a tick, the sound's a playhead
	if now, mok := u.modNow(key); mok && ok && m.Type != "enum" && !m.ReadOnly && m.Max > m.Min {
		x0, w := float64(cx-40), 80.0
		f, n := math.Max(0, math.Min(1, m.frac(v))), math.Max(0, math.Min(1, m.frac(now)))
		rect(img, int(x0), 131, int(w), 1, P.line)
		aaLine(img, x0+w*math.Min(f, n), 131.5, x0+w*math.Max(f, n), 131.5, 2, P.mix(cMod, 0.55))
		rect(img, int(x0+w*f)-1, 128, 2, 7, P.fg)
		disc(img, x0+w*n, 131.5, 3.4, P.ground)
		disc(img, x0+w*n, 131.5, 2.5, cMod)
	}
}

// drawPeek: the touched parameter in detail over its own column and the next two.
func (u *surface) drawPeek(img *image.NRGBA, enc int, p position, m *paramMeta, key string, sc color.NRGBA) {
	if m == nil {
		return
	}
	start := enc
	if start > 5 {
		start = 5
	}
	x, y, w, h := start*colW+4, 24, 3*colW-8, 112
	rect(img, x, y, w, h, rgb(11, 11, 10))
	frameRect(img, x, y, w, h, sc)
	v, ok := u.vals[u.valKey(p, key)]
	val, unit := m.display(v, ok)
	label(img, x+12, y+18, fitLabel(strings.ToUpper(m.Name), w/2-12), cFg, -1)
	label(img, x+w-12, y+18, fitLabel(strings.ToUpper(p.Name), w/2-24), cDim, 1)
	// the value, big, in the room the unit and the position leave it
	vroom := w - 24
	count := ""
	if m.Type == "enum" && len(m.Options) > 0 {
		i, _ := m.enumIndex(v)
		count = fmt.Sprintf("%d OF %d", i+1, len(m.Options))
		vroom -= textWidth(count, nil) + 16
	}
	if unit != "" {
		vroom -= textWidth(unit, nil) + 4
	}
	vv, vf := val, faceBig
	if textWidth(val, faceBig) > vroom {
		vv, vf = fitValue(val, vroom)
	}
	vw := styled(img, x+12, y+56, vv, cFg, vf, -1)
	if unit != "" {
		label(img, x+16+vw, y+56, unit, cDim, -1)
	}
	if m.Type == "enum" && len(m.Options) > 0 {
		i, _ := m.enumIndex(v)
		label(img, x+w-12, y+56, count, cDim, 1)
		// neighbours, so a spin shows where it is going
		if i > 0 {
			label(img, x+12, y+82, "< "+fitLabel(m.Options[i-1], w/2-30), cDim, -1)
		}
		if i+1 < len(m.Options) {
			label(img, x+w-12, y+82, fitLabel(m.Options[i+1], w/2-30)+" >", cDim, 1)
		}
	} else if m.Type == "float" || m.Type == "int" {
		rx, rw, ry := x+12, w-24, y+74
		rect(img, rx, ry, rw, 1, cLine)
		f := math.Max(0, math.Min(1, m.frac(v)))
		if m.Default != nil && m.Max > m.Min {
			d := (*m.Default - m.Min) / (m.Max - m.Min)
			rect(img, rx+int(d*float64(rw)), ry-5, 1, 5, cDim)
		}
		mx := rx + int(f*float64(rw))
		if m.Bipolar {
			mid := rx + rw/2
			if mx > mid {
				rect(img, mid, ry-1, mx-mid, 3, sc)
			} else {
				rect(img, mx, ry-1, mid-mx, 3, sc)
			}
		} else {
			rect(img, rx, ry-1, mx-rx, 3, sc)
		}
		disc(img, float64(mx), float64(ry), 4, cFg)
		lo, _ := m.display(strconv.FormatFloat(m.Min, 'f', -1, 64), true)
		hi, _ := m.display(strconv.FormatFloat(m.Max, 'f', -1, 64), true)
		lo, hi = fitRange(lo, hi, rw/2-8)
		label(img, rx, ry+18, lo, cDim, -1)
		label(img, rx+rw, ry+18, hi, cDim, 1)
	}
	switch {
	case m.ReadOnly:
		label(img, x+12, y+h-6, "READ ONLY", cDim, -1)
	case m.fineApplies():
		label(img, x+12, y+h-6, "SHIFT: FINE", cDim, -1)
	}
}

// ovValues: what a module's drawing gets for its keys (override.go, v).
func (u *surface) ovValues(p position, cm *compMeta, keys []string) map[string]ovValue {
	vals := ovValuesOf(cm, keys, func(k string) (string, bool) {
		raw, ok := u.vals[u.valKey(p, k)]
		return raw, ok
	})
	withMod(vals, cm, u.modNow)
	u.withRanges(vals, cm) // (how far Pung's own modulation takes each: modrange.go)
	u.withReach(vals, cm)  // (how far the instrument's does, and where its voices are: modhand.go)
	return vals
}

// withMod: each value modulation moves now gets where it is (v[key].now).
func withMod(vals map[string]ovValue, cm *compMeta, now func(string) (string, bool)) {
	for k, e := range vals {
		raw, ok := now(k)
		if !ok {
			continue
		}
		if m := cm.Params[k]; m != nil && m.Type != "enum" && m.Max > m.Min {
			e.Now, e.HasNow = m.frac(raw), true
			vals[k] = e
		}
	}
}

// ovValuesOf: what a widget or screen is given for keys, from any source
// of raw values (the surface's, or a device's for the web page).
func ovValuesOf(cm *compMeta, keys []string, get func(string) (string, bool)) map[string]ovValue {
	vals := map[string]ovValue{}
	for _, k := range keys {
		if k == "" {
			continue
		}
		m := cm.Params[k]
		raw, ok := get(k)
		e := ovValue{Value: raw, Name: k, Known: ok}
		if m != nil {
			e.Name = m.Name
			e.Display, e.Unit = m.display(raw, ok)
			e.Frac = m.frac(raw)
			e.Type, e.Min, e.Max, e.Options = m.Type, m.Min, m.Max, m.Options
		}
		vals[k] = e
	}
	return vals
}

// drawTakeover: a compartment whose screen takes the whole panel draws it,
// and Pung draws none of its own elements (UX-GUIDELINES.md, 5). The bank
// list, a failed or switched-off screen, or no screen: false, and the
// default view draws instead. Notices still draw on top (render).
// takeoverComp: the front panel compartment the bank belongs to, or nil.
func (u *surface) takeoverComp(p position, b *bank) *ovCompartment {
	if b == nil || p.Module == "" || u.ov == nil {
		return nil
	}
	if c := u.ov.get(u.h.modulesDir, p.Module).compartment(b.Compartment); c != nil && c.takeover {
		return c
	}
	return nil
}

func (u *surface) drawTakeover(img *image.NRGBA, p position, cm *compMeta, b *bank, sc color.NRGBA) bool {
	// in the Push's own look a module's full-panel screen belongs to the OPEN device: at chain level the rows are Push's
	// (devices, tracks) and the page shows as knobs. In the new look the panel stays and only the rows change (the owner,
	// 2026-12-28: "if i press the top left button i don't want to go to pung default mode - i just want to see the track buttons")
	if cm == nil || b == nil || !u.open && !u.hw.on || p.Module == "" {
		return false
	}
	set := u.ov.get(u.h.modulesDir, p.Module)
	comp := set.compartment(b.Compartment)
	if comp == nil || !comp.takeover || set.failed != "" || set.off {
		return false
	}
	touched := ""
	keys := u.encKeys(b) // the page's, or in segment mode the segment's (segments.go)
	if u.touched >= 0 && u.touched < len(keys) {
		touched = keys[u.touched]
	}
	if u.ptrKey != "" {
		touched = u.ptrKey // (a picture's point a window's pointer holds)
	}
	info := u.takeoverInfo(p, cm, b, comp)
	u.applySegInfo(info, comp)
	pl := placement{w: &ovWidget{keys: comp.screenKeys(), draw: comp.screen}, full: true, info: info,
		live: u.liveSess(), liveOut: u.liveOut, liveKey: fmt.Sprintf("push/%s/%s/takeover", p.Module, b.Name), fx: p.Kind == "fx", said: &picSaid{}}
	if !set.render(img, pl, u.ovValues(p, cm, comp.screenKeys()), touched, sc) {
		u.say("INSTRUMENT UI OFF: " + set.failed)
		return false
	}
	u.segAt = pl.said.segs // where it put its segments this frame (segments.go)
	return true
}

// takeoverInfo: what a takeover screen needs that Pung's own elements would
// otherwise show: the page and its siblings, which keys the encoders turn,
// the device and the track.
func (u *surface) takeoverInfo(p position, cm *compMeta, b *bank, comp *ovCompartment) map[string]any {
	var pages []string
	page := 0
	for i := range cm.Banks {
		if cm.Banks[i].Compartment != comp.id {
			continue
		}
		if &cm.Banks[i] == b {
			page = len(pages)
		}
		pages = append(pages, cm.Banks[i].Name)
	}
	if u.look == lookStrip && u.strip.on && len(pages) > 1 {
		// (the pages a section stands for are not said to be there: of those left only the first, it is the only one)
		n, only := 0, true
		for _, t := range u.strip.tabs {
			if t.seg == "" {
				n++
				only = only && cm.Banks[t.bank].Name == pages[0]
			}
		}
		if n <= 1 && only {
			pages, page = pages[:1], 0
		}
	}
	knobs := make([]string, 8)
	copy(knobs, b.Keys)
	track := ""
	if u.liveActive() {
		track, _ = u.live.state().trackHeader()
	}
	// $tabs: the lower buttons as Pung maps them, for a panel that names
	// them itself (draws_tabs): a page's name, "<" or ">" for the arrows
	// that move the row along the module's pages, "" for none; $tab: the
	// lit one (-1: the page shown is not in the row)
	tabs, tab := pageTabs(cm, u.pageSlots(), u.bank)
	// $wheel: the jog wheel is walking the compartment's wheel key now
	// $segmode, $segment, $segments: segment mode (segments.go): the
	// overview here; drawTakeover tells the mode the Push is in
	return map[string]any{"$page": page, "$pages": pages, "$knobs": knobs, "$name": p.Name, "$track": track, "$live": u.liveInfo(),
		"$wheel": u.open && u.inner && comp.wheel != "", "$tabs": tabs, "$tab": tab,
		"$segmode": "", "$segment": "", "$segments": segList(comp)}
}

// starting: what a device that is still starting says it does ("Booting the Virus TI"), and for how long; "" when it
// plays. Its status is read at most twice a second (a call into the module), and only a start that has lasted a second
// is shown: most boot in under two (NATIVE-MODULES.md).
func (u *surface) starting(d *device) (string, time.Duration) {
	if d == nil {
		return "", 0
	}
	if d != u.bootDev || time.Since(u.bootRead) > 500*time.Millisecond {
		st := statusOf(d)
		st = strings.TrimSpace(st)
		if !(strings.HasPrefix(st, "Booting") || strings.HasPrefix(st, "Starting")) {
			st = ""
		}
		if d != u.bootDev || (st != "" && u.bootWhat == "") {
			u.bootSince = time.Now()
		}
		u.bootDev, u.bootWhat, u.bootRead = d, st, time.Now()
	}
	if u.bootWhat == "" || time.Since(u.bootSince) < time.Second {
		return "", 0
	}
	return u.bootWhat, time.Since(u.bootSince)
}

// statusOf: what a device's module says of itself ("status"); a test's own stand-in in starting's test
var statusOf = moduleStatus

func moduleStatus(d *device) string {
	if d.s == nil {
		return ""
	}
	st, _ := d.s.Get("status")
	return st
}
