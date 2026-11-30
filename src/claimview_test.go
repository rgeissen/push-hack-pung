package main

// claimview_test.go: the question on the Push's screen, and the press that
// answers it (peerclaim.go, claimview.go).

import (
	"image"
	"testing"
	"time"
)

func TestTheClaimScreenKeepsItsText(t *testing.T) {
	initFaces()
	screen := image.Rect(0, 0, scrW, scrH)
	u := &surface{touched: -1, peekEnc: -1, vals: map[string]string{}, view: "chain"}
	for _, c := range []claim{
		{Account: "dc11984826bbb679c04320b27b14ad1c", At: time.Now()},
		{Account: "dc11984826bbb679c04320b27b14ad1c", Nick: "Rainer", At: time.Now()},
		{Account: "a", Nick: "An Account With A Name Far Too Long To Fit On This Screen At All", At: time.Now()},
	} {
		img := newFrame()
		boxes := spy(func() { u.drawClaim(img, &c) })
		what := "the claim screen, " + c.Nick
		within(t, what, boxes, screen)
		apart(t, what, boxes)
		if c.Nick == "Rainer" {
			gallery(t, "claim", img)
		}
	}
}

// The mark is the logo's own: a stem, two bars, the bowl, and the dot in
// its hole. It is drawn from the logo's geometry rather than copied, so it
// is the same shape at any size - and it must stay inside the box it is
// given, or it would run into the words beside it. The text spy says
// nothing about a shape, so this reads the pixels.
func TestThePungMarkIsTheLogosOwn(t *testing.T) {
	initFaces()
	for _, h := range []int{20, 44, 100} {
		img := newFrame()
		rect(img, 0, 0, scrW, scrH, cBlack)
		x, y := 40, 24
		pungMark(img, x, y, h, cBrand, cMod, cBlack)
		ink := image.Rectangle{Min: image.Pt(scrW, scrH)}
		dots := 0
		for py := 0; py < scrH; py++ {
			for px := 0; px < scrW; px++ {
				c := img.NRGBAAt(px, py)
				if c == cBlack {
					continue
				}
				ink = ink.Union(image.Rect(px, py, px+1, py+1))
				if c.B > c.R { // the dot is the only part that is more blue than red
					dots++
				}
			}
		}
		box := image.Rect(x-2, y-2, x+int(float64(h)*0.95)+4, y+h+int(float64(h)*0.2)+4)
		if !ink.In(box) {
			t.Fatalf("the mark at %d covers %v, past %v", h, ink, box)
		}
		if ink.Dx() < h/2 || ink.Dy() < h {
			t.Fatalf("the mark at %d is %dx%d: too small to be the logo", h, ink.Dx(), ink.Dy())
		}
		if dots == 0 {
			t.Fatalf("the mark at %d has no dot", h)
		}
		// the bowl is a HALF turn: nothing of it may be left of the stem
		for py := 0; py < scrH; py++ {
			for px := 0; px < x-2; px++ {
				if img.NRGBAAt(px, py) != cBlack {
					t.Fatalf("the mark at %d draws left of where it was put (%d,%d)", h, px, py)
				}
			}
		}
	}
}

// Every button is held while the question stands, so nothing of the
// player's Set can be changed by a press meant for the question.
func TestTheClaimHoldsEveryButton(t *testing.T) {
	c := newClaims(t.TempDir())
	c.wants("account-1", "Rainer")
	u := &surface{touched: -1, peekEnc: -1, vals: map[string]string{}, view: "chain",
		h: &Host{peers: &peerLayer{claims: c}}}
	if u.claimWaiting() == nil && !pressedHere() {
		t.Fatal("the claim is not shown")
	}
	for n := byte(20); n < 120; n++ {
		if !u.claimButton(n, true) {
			t.Fatalf("button %d was let through while a claim stands", n)
		}
	}
}
