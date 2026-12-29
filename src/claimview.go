package main

// claimview.go: the press that lets an account in, made ON THE PUSH.
//
// A Push's own page is on the home network, so a press there proves only
// that somebody is on the network - which is the thing being guarded
// against (peerclaim.go). The press that means something is one made in
// Pung's own view, by hands in the room.
//
// It takes the whole screen, because it is a question that must be answered
// and not a notice to be read past; it holds every button while it stands,
// so nothing can be edited by accident; and the two that answer it are lit
// on the Push itself, so the hand knows where to go without reading. It
// goes away by itself after ten minutes if nobody answers.
//
// On a Mac there is none of this: Pung answers 127.0.0.1 and nowhere else,
// so its own page is already proof enough and the question is asked there.

import (
	"fmt"
	"image"
	"image/color"
	"log"
	"math"
	"strings"
	"time"
)

// the two lower buttons that answer it. CC 26 and 27 are what Live's own
// recovery question is answered with on this Push (restart-live.sh), so No
// on the left and Yes on the right is the hand movement a player already
// knows here.
const (
	claimNo  = 26
	claimYes = 27
)

// claimRead: how long the answer's line stands before Live has the Push
// back, where the view came up for the question
var claimRead = 3 * time.Second

// claimArrived: an account asked for this deployment just now (the register
// call, peerapi.go). On a Push the question is drawn in Pung's own view, and
// Live usually has the surface: the player who pressed the button on
// pung.live seconds ago would see nothing until they opened Pung by hand
// (the owner, 2026-11-30: "a splash screen that is only visible if pung is
// running in the foreground"). So the view comes to the front for the
// question, as a device's hand-over opens an app (handover.go), and gives
// the Push back to Live when it is answered or forgotten - only if it was
// taken for that; a player already in Pung's view is left where they are.
// Nothing here takes the view's lock (peerclaim.go says why), and nothing
// here happens on a Mac, where the question is on the page.
func (h *Host) claimArrived() {
	if h == nil || h.ui == nil || pressedHere() {
		return
	}
	h.ui.summonForClaim()
}

// summonForClaim: bring Pung's view to the front for a claim, once per
// question. push-manager refuses while another APP owns the Push; Live
// owning it is the normal case, and the one this is for.
func (u *surface) summonForClaim() {
	if u.pm == nil || u.focused.Load() || !u.claimTook.CompareAndSwap(false, true) {
		return
	}
	go func() {
		if err := u.pm.SurfaceOpen(); err != nil {
			log.Printf("claim: Pung's view could not come to the front (%v): the question waits there", err)
			u.claimTook.Store(false)
		}
	}()
}

// claimOver: the question is answered, or nobody answered in time. If the
// view came up for it, Live has the Push back - after `after`, so the line
// that says what happened is read first. Safe to call however often.
func (u *surface) claimOver(after time.Duration) {
	if !u.claimTook.Load() {
		return
	}
	go func() {
		time.Sleep(after)
		if !u.claimTook.CompareAndSwap(true, false) {
			return
		}
		if !u.focused.Load() || u.claimWaiting() != nil {
			return // the Push went elsewhere by itself, or a new question stands
		}
		if err := u.pm.SurfaceLeave("live"); err != nil {
			log.Printf("claim: could not give the Push back to Live: %v", err)
		}
	}()
}

// claimWaiting: the claim this Push's player has to answer, or nil
func (u *surface) claimWaiting() *claim {
	if u.h == nil || u.h.peers == nil || u.h.peers.claims == nil || pressedHere() {
		return nil
	}
	return u.h.peers.claims.waiting()
}

// claimButton: the lower row, while a claim stands. It answers true for
// every button, so that nothing else can be pressed by accident until the
// question is answered. Caller holds u.mu.
func (u *surface) claimButton(n byte, press bool) bool {
	if !press {
		return true
	}
	switch n {
	case claimYes:
		if a, ok := u.h.peers.claims.allowAccount(u.claimShown); ok {
			u.say("THIS PUSH IS IN THAT ACCOUNT NOW (" + u.asIs(a[:min(8, len(a))]) + ")")
			u.h.peers.sync.kick()
		}
		u.claimOver(claimRead)
	case claimNo:
		u.h.peers.claims.deny()
		u.say("NOT ADDED. NOTHING OF THIS PUSH WENT ANYWHERE")
		u.claimOver(claimRead)
	}
	u.dirty.Store(true)
	return true
}

// paintClaimLEDs: the two buttons that answer, lit, and the rest of the
// lower row dark - so the hand goes to the right place without reading.
// Caller holds u.mu.
func (u *surface) paintClaimLEDs() {
	for n := byte(20); n < 28; n++ {
		switch n {
		case claimYes:
			u.led(false, n, 63)
		case claimNo:
			u.led(false, n, 20)
		default:
			u.led(false, n, 0)
		}
	}
}

// ---- the screen --------------------------------------------------------------
//
// 960 x 160, and a question on it. The logo is the mark alone, small, at
// the left where the eye starts; the question is one line in the Push's own
// voice; who is asking is the loudest thing after it, because that is what
// the answer turns on; and the two answers sit over the buttons that make
// them.

// cBrand: the logo's orange, which is the instrument colour of the palette
// (draw.go: colInst); the dot is the same cyan the logo's is (cMod).
var cBrand = colInst

// pungMark: the logo's own mark (its "P" and the dot), from the geometry
// the logo is drawn with everywhere else (src/web/index.html, site/brand):
// a stem, a bar at the top, a bar under the bowl, the bowl itself as a half
// turn to the right, and the dot in the hole it leaves. h is the height of
// the stem; the mark is about 0.86 h wide.
func pungMark(img *image.NRGBA, x, y int, h int, ink, dot, ground color.NRGBA) {
	// the logo's own coordinates: the stem runs 8..57, the bowl is centred
	// at (36, 21) with radius 13, the stroke is 8.5 wide, and the dot sits
	// at (47, 12.1) with radius 5.5 in a hole of 8.2
	const (
		x0, y0 = 15.75, 3.75 // the mark's own left and top (the stroke's edge)
		sy     = 49.0        // the stem's length, which h is measured against
	)
	s := float64(h) / sy
	px := func(v float64) float64 { return float64(x) + (v-x0)*s }
	py := func(v float64) float64 { return float64(y) + (v-y0)*s }
	w := 8.5 * s
	half := w / 2
	// the stem, and the two bars of the bowl
	rect(img, int(px(20)-half), int(py(8)-half), int(w+0.5), int(py(57)-py(8)+w+0.5), ink)
	rect(img, int(px(20)), int(py(8)-half), int(px(36)-px(20)+0.5), int(w+0.5), ink)
	rect(img, int(px(20)), int(py(34)-half), int(px(36)-px(20)+0.5), int(w+0.5), ink)
	// the bowl: a half turn to the right, from the top bar to the lower one
	// (arc's angles are radians, and y grows downwards, so -pi/2 is the top
	// and a sweep of +pi comes round the right side to the bottom)
	arc(img, px(36), py(21), 13*s, -math.Pi/2, math.Pi, w, ink)
	// the dot, in a hole of the screen's own colour
	disc(img, px(47), py(12.1), 8.2*s, ground)
	disc(img, px(47), py(12.1), 5.5*s, dot)
}

// drawClaim: the question, over everything
func (u *surface) drawClaim(img *image.NRGBA, c *claim) {
	if u.hw.on && recOf(img) != nil {
		u.hwClaim(img, c)
		return
	}
	u.claimShown = c.Account // (a Yes answers this one, not a claim that lands after the drawing)
	rect(img, 0, 0, scrW, scrH, cBlack)
	rect(img, 0, 0, scrW, 2, cBrand)

	// the mark, where the eye starts. Big enough that its bowl and its dot
	// are themselves: at half this it goes mushy, and a logo that has gone
	// mushy is worse than none.
	pungMark(img, 44, 34, 88, cBrand, cMod, cBlack)

	left := 190
	label(img, left, 48, "PUNG.LIVE WANTS TO ADD THIS PUSH TO AN ACCOUNT", cFg, -1)
	who := "AN ACCOUNT OF YOURS"
	if c.Nick != "" {
		who = strings.ToUpper(asciiOnly(c.Nick))
	} else if len(c.Account) >= 8 {
		who = strings.ToUpper(c.Account[:8])
	}
	styled(img, left, 80, fitLabel(who, scrW-left-80), cBrand, faceName, -1)
	// what the inner circle actually carries: an INSTRUMENT's firmware (an
	// emulator's ROM), its samples and the other files it keeps, and the
	// presets - never the Push's own firmware, which is Ableton's and which
	// Pung does not touch
	// (the same words as every Pung's page, 2026-12-20: "instrument files" are an instrument's firmware and samples)
	label(img, left, 104, "ITS PUNGS WOULD THEN KEEP YOUR PRESETS, STACKS, RACKS AND INSTRUMENT", cDim, -1)
	label(img, left, 120, "FILES IN STEP. NOTHING OF YOURS HAS GONE ANYWHERE YET.", cDim, -1)
	// how long the question stands (docs/WAITING.md, rule 7): unanswered, it goes, and is asked again only by a press
	label(img, left, scrH-12, claimStands(c.At), cDim, -1)

	// the two answers, over the buttons that make them
	for _, b := range []struct {
		at   int
		text string
		ink  color.NRGBA
		on   bool
	}{{6, "NO", cDim, false}, {7, "YES, ADD IT", cBlack, true}} {
		x := b.at * colW
		if b.on {
			rect(img, x+8, scrH-26, colW-16, 20, cBrand)
		} else {
			frameRect(img, x+8, scrH-26, colW-16, 20, cLine)
		}
		label(img, x+colW/2, scrH-12, b.text, b.ink, 0)
	}
}

// claimStands: the question's time left, in the screen's words
func claimStands(at time.Time) string {
	left := claimWait - time.Since(at)
	switch {
	case left > 90*time.Second:
		return fmt.Sprintf("THE QUESTION STANDS FOR %d MIN MORE", int((left+30*time.Second)/time.Minute))
	case left > 0:
		return "THE QUESTION STANDS FOR LESS THAN A MINUTE MORE"
	}
	return "THE QUESTION HAS GONE UNANSWERED"
}
