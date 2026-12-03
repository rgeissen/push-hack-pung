package main

import (
	"bytes"
	"testing"
)

// The jog wheel as Ableton's Push has it (the owner, 2026-12-03: "the controls on the push and in
// ableton work according to the ableton standards - especially the browsing of sounds using the jog
// dial"). Found by pressing a 0.9.0 candidate through its Push path:
//   - a Push in Control mode was shown the window's browser, drawn for a mouse ("CLICK", "ESC", "RIGHT
//     CLICK"), with no names over the buttons it plays and no mark of the column the jog is in;
//   - a nudge left at the top of the browser did nothing (Push's own: back out);
//   - the jog stopped at a device's last page (Live 13: on through the chain's devices).

// A device's window draws its browser for a pointer; while a Push shows the window's view, the
// Push's own browser is drawn: the one Pung draws on a Push by itself.
func TestAPushIsShownThePushsBrowser(t *testing.T) {
	_, u, _ := winBrowser(t)
	draw := func() []byte {
		img := newFrame()
		u.mu.Lock()
		u.drawSounds(img)
		u.mu.Unlock()
		return append([]byte(nil), img.Pix...)
	}
	window := draw()
	u.pushShows = func() bool { return true }
	pushed := draw()
	if bytes.Equal(window, pushed) {
		t.Fatal("a Push in Control mode is shown the browser drawn for a pointer")
	}
	win := u.win
	u.win = nil // what a Push by itself is shown
	alone := draw()
	u.win = win
	if !bytes.Equal(pushed, alone) {
		t.Error("the browser a Push in Control mode is shown is not the Push's own")
	}
	u.pushShows = func() bool { return false }
	if !bytes.Equal(draw(), window) {
		t.Error("the Push gone, the window does not have its pointer's browser back")
	}
}

// Nudging left climbs the levels and, at the top, leaves the browser with the sound from before it.
func TestANudgeLeftAtTheTopLeavesTheBrowser(t *testing.T) {
	initFaces()
	u, sb := testBrowser()
	u.h = &Host{}
	sb.source, sb.level = srcFactory, lvSound
	u.sbButton(93, true) // the jog nudged left: the banks
	if u.sb == nil || sb.level != lvBank {
		t.Fatalf("one nudge from the sounds: the banks, got level %d", sb.level)
	}
	u.sbButton(93, true) // the sources
	if u.sb == nil || sb.level != lvSource {
		t.Fatal("two nudges: the sources")
	}
	u.sbButton(93, true) // and out
	if u.sb != nil || u.view != "chain" {
		t.Fatalf("a nudge left at the top did not leave the browser (view %q)", u.view)
	}
}

// Past a device's last page the jog goes on to the next device in the chain, and before its first
// page to the one before, as Push's own jog moves through devices and their banks in Live 13.
func TestTheJogGoesOnThroughTheChain(t *testing.T) {
	u := pungView(t)
	u.mu.Lock()
	defer u.mu.Unlock()
	u.openDevice()
	if !u.open {
		t.Fatal("the test's device did not open")
	}
	_, cm, _ := u.currentBank()
	for i := 0; i < len(cm.Banks)-1; i++ {
		u.jog(1)
	}
	if !u.open || u.bank != len(cm.Banks)-1 {
		t.Fatalf("the jog did not step through the pages: open %v, page %d of %d", u.open, u.bank+1, len(cm.Banks))
	}
	u.jog(1) // past the last page
	if u.open || u.focus != 2 {
		t.Fatalf("past the last page: the next device, want it focused in the chain; open %v focus %d", u.open, u.focus)
	}
	u.jog(1) // on along the chain: "+"
	if u.focus != 3 {
		t.Fatalf("the next turn goes on along the chain: focus %d, want 3 (+)", u.focus)
	}
	// before the first page: the device before it
	u.focus = -1
	u.openDevice()
	u.bank = 0
	u.jog(-1)
	if u.open || u.focus != 0 {
		t.Fatalf("before the first page: the device before; open %v focus %d", u.open, u.focus)
	}
}

// A device's window has no chain: past the ends it says so, for the device in the host to move
// Live's selection (face.go, pungwrap.js), and stays as it is.
func TestAWindowSaysTheJogWentPastItsEnds(t *testing.T) {
	u := pungView(t)
	u.mu.Lock()
	defer u.mu.Unlock()
	u.openDevice()
	u.win = &device{}
	_, cm, _ := u.currentBank()
	u.bank = len(cm.Banks) - 1
	u.jog(1)
	if u.pastEnd != 1 || !u.open || u.bank != len(cm.Banks)-1 {
		t.Fatalf("past the last page in a window: pastEnd %d, open %v, page %d", u.pastEnd, u.open, u.bank+1)
	}
	u.pastEnd, u.bank = 0, 0
	u.jog(-1)
	if u.pastEnd != -1 {
		t.Fatalf("before the first page in a window: pastEnd %d", u.pastEnd)
	}
	u.pastEnd, u.win = 0, nil // (the test's window has no module behind it to read the next page from)
	u.jog(1)
	if u.pastEnd != 0 || u.bank != 1 {
		t.Fatal("a turn within the pages says nothing of the ends")
	}
}

// A device's window is the device: a nudge left on its top level stays there (there is no chain above
// it, and it showed one with a lone "+"); in Pung's view on a Push it goes back to the chain.
func TestANudgeLeftOnAWindowsDeviceStaysOnIt(t *testing.T) {
	u := pungView(t)
	u.mu.Lock()
	u.openDevice()
	u.win = &device{}
	u.mu.Unlock()
	u.handle([]byte{0xB0, 93, 127})
	u.mu.Lock()
	open := u.open
	u.win = nil
	u.mu.Unlock()
	if !open {
		t.Fatal("a nudge left closed a window's one device into a chain it does not have")
	}
	u.handle([]byte{0xB0, 93, 127})
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.open {
		t.Fatal("on a Push, a nudge left no longer goes back to the chain")
	}
}
