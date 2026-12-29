package main

// look.go: how a device's window draws Pung's frames.
//
// Two looks of one drawing. "push": the window shows what the Push's display shows, pixel for pixel in its
// proportions (the Push's own label face, Pung's rows as the Push has them). "strip": the same frame, laid out by
// the same code at the same places, drawn for a screen that is not 960 x 160 pixels: every text in a real
// typeface at the window's own density (IBM Plex Mono for a code or a value, Plus Jakarta Sans for a control's
// name), Pung's rows in the grammar of its pages (a section shown is a plate and an underline, never a filled
// block, never inverted text), and a control's name written out where there is room for it.
//
// Nothing about the Push changes: a frame the Push shows is never recorded, and everything here is decided for a
// recorded frame only (stripOf). Go keeps deciding every position with the metrics it has always had, and says
// with each text its role and its box; the window draws the face of that role inside the box (web/panel.js,
// replayer). Only a name drawn in the strip look is measured with the window's own face (look_metrics.go): that
// is what lets it be written out.
//
// The look is the deployment's: an iPad and the computers draw in the strip look, a Push in its own (the owner,
// 2026-12-21: "iOS, Macos, Linux and PC, Push last"). What a computer's Pung draws for a real Push's screen, a Max for
// Live device's face, is what a Push draws (winview.go, faceViewFor; pushlook.go). PUNG_LOOK=strip or PUNG_LOOK=push in Pung's
// environment decides it for a trial.

import (
	"image"
	"image/color"
	"os"
	"strconv"
	"strings"

	"github.com/federico-pepe/ableton-push-hack/core/gfx/text"
)

const (
	lookPush  = "push"
	lookStrip = "strip"
)

// windowLook: the look this deployment's windows are drawn in.
func windowLook() string {
	switch os.Getenv("PUNG_LOOK") {
	case lookStrip:
		return lookStrip
	case lookPush:
		return lookPush
	}
	if here.Strip {
		return lookStrip
	}
	return lookPush
}

// stripOf: img is a frame recorded for a window in the strip look.
func stripOf(img *image.NRGBA) bool {
	r := recOf(img)
	return r != nil && r.strip
}

// the strip look's colours for what Pung draws itself (the design system's stage)
var (
	cPlate  = color.NRGBA{34, 38, 43, 255}    // a section shown: its plate
	cTabDim = color.NRGBA{139, 146, 155, 255} // a section not shown
)

// nameSize: a name's size in grid pixels. Its capitals stand 8.9 px, the label face's 9.
const nameSize = 12

// nameWidth: s's width in grid pixels as the window draws a name (rounded up).
func nameWidth(s string) int {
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
	return (total*nameSize + 999) / 1000
}

// fitName cuts s so it draws within w grid pixels as a name; a cut ends in "." so it reads as one.
func fitName(s string, w int) string {
	s = strings.TrimSpace(asciiOnly(strings.ReplaceAll(s, plusMinus, "+-")))
	if w <= 0 {
		return ""
	}
	if nameWidth(s) <= w {
		return s
	}
	cut := func(n int) string { return strings.TrimRight(s[:n], " ") + "." }
	lo, hi := 0, len(s)-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if nameWidth(cut(mid)) <= w {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo == 0 {
		return ""
	}
	return cut(lo)
}

// nameFor: what a control is called in w grid pixels in the strip look: its whole name, without the words of the
// section it stands in that it begins with ("Filter Env Amount" on a page called Filter is "Env Amount": the page
// says the rest); where that does not fit, the short name its instrument gives (push.short, or the engine's own)
// if that does; else the name cut.
func nameFor(m *paramMeta, w int, sections ...string) string {
	full := strings.TrimSpace(m.Name)
	if full == "" {
		full = m.Key
	}
	full = withoutSection(full, sections...)
	if nameWidth(full) <= w {
		return full
	}
	for _, s := range []string{m.pageName(), m.Short} {
		if s = strings.TrimSpace(s); s != "" && s != full && nameWidth(s) <= w {
			return s
		}
	}
	return fitName(full, w)
}

// withoutSection: name without a section's name it begins with, as whole words ("Osc 1 Level" in "Osc 1": "Level";
// "Oscillator" in "Osc": kept). What is left must say something: at least two letters.
func withoutSection(name string, sections ...string) string {
	for _, sec := range sections {
		sec = strings.TrimSpace(sec)
		if sec == "" || len(name) <= len(sec)+2 {
			continue
		}
		if strings.EqualFold(name[:len(sec)], sec) && name[len(sec)] == ' ' {
			// ("FX 1 Type" in "FX" is not "1 Type": the number is the name's)
			if rest := strings.TrimSpace(name[len(sec):]); len(rest) >= 2 && (rest[0] < '0' || rest[0] > '9') {
				return strings.ToUpper(rest[:1]) + rest[1:]
			}
		}
	}
	return name
}

// sections: the words of the place a control stands in on the current page: the page's name and its compartment's
func (u *surface) sections() []string {
	_, _, b := u.currentBank()
	if b == nil {
		return nil
	}
	return []string{b.Name, b.CompLabel}
}

// drawName: a name (the strip look's), centred (align 0), from x (-1) or to x (1). The Push's pixels keep the label
// face in capitals; the window is told it is a name, and its box.
func drawName(img *image.NRGBA, x, baseline int, s string, col color.NRGBA, align int) {
	if s == "" {
		return
	}
	w := nameWidth(s)
	switch align {
	case 0:
		x -= w / 2
	case 1:
		x -= w
	}
	spyText(x, baseline, w, nil, s)
	r := recOf(img)
	if r != nil {
		r.name(x, baseline, s, col, w)
		r.mute++ // the pixels below are the Push's: not a step of the window's
	}
	up := fitLabel(strings.ToUpper(s), w+14)
	label(img, x+w/2, baseline, up, col, 0)
	if r != nil {
		r.mute--
	}
}

// monoWidth: a value's width in grid pixels as the window draws it in the strip look: IBM Plex Mono, 0.6 em a letter
func monoWidth(s string, size int) int {
	return (len(unPM(asciiOnly(s)))*size*6 + 9) / 10
}

// fitMono: a value in the largest size it fits w in, 16 then 13; cut at 13 where neither holds it, a number shortened
// instead (-24000 is -24K) or left out, never cut (fitValue's rules, in the window's own face).
func fitMono(s string, w int) (string, int) {
	s = unPM(asciiOnly(s))
	for _, size := range []int{16, 13} {
		if monoWidth(s, size) <= w {
			return s, size
		}
	}
	if _, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil || len(s) <= 12 {
		// a number, or what reads as one: shortened in the label face's 7 px a letter, near the 7.8 of 13 px
		if n := fitNumber(s, w*7/8, nil); n != "" && monoWidth(n, 13) <= w {
			return n, 13
		}
		if err == nil {
			return "", 13
		}
	}
	n := w * 10 / 78 // letters of 13 px that fit
	if n < 2 {
		return "", 13
	}
	return strings.TrimRight(s[:min(len(s), n-1)], " ") + ".", 13
}

// drawMono: a value in the strip look, at size 16 or 13, centred (align 0), from x (-1) or to x (1): the window is told
// the width it draws it in, so it never has to make it smaller; the Push's pixels draw it in the value face.
func drawMono(img *image.NRGBA, x, baseline int, s string, col color.NRGBA, size, align int) int {
	s = unPM(asciiOnly(s))
	if s == "" {
		return 0
	}
	w := monoWidth(s, size)
	switch align {
	case 0:
		x -= w / 2
	case 1:
		x -= w
	}
	face := faceValue
	if size != 16 {
		face = faceSmall
	}
	spyText(x, baseline, w, face, s)
	r := recOf(img)
	if r != nil {
		r.text(x, baseline, s, col, size, -1, w)
		r.mute++
	}
	text.DrawWith(img, x, baseline, s, col, face)
	if r != nil {
		r.mute--
	}
	return w
}

// monoBaseline: where a value of size sits so its capitals centre on cy (IBM Plex Mono's stand 0.698 em)
func monoBaseline(cy, size int) int { return cy + (size*698+999)/2000 }

// tabCell: one of the eight places under the lower buttons, in the strip look: the section shown a plate with an
// underline in the slot's colour, its name bright; the others' names quiet. (The Push's look: drawPageRow.)
func tabCell(img *image.NRGBA, j, y, h int, name string, cur bool, sc color.NRGBA) {
	x, w := j*colW+7, colW-14
	if cur {
		rect(img, x, y, w, h, cPlate)
		rect(img, x+6, y+h-2, w-12, 2, sc)
		label(img, x+w/2, y+h-5, name, cFg, 0)
		return
	}
	label(img, x+w/2, y+h-5, name, cTabDim, 0)
}
