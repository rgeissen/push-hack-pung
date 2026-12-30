package main

import (
	"image/png"
	"os"
	"strings"
	"testing"
	"time"
)

// The cells of a page that are no parameter ("arm:lfo2", "do:x|Add point", "goto:hand") on a Push in the new look: a turn does what
// a press does in a window, once a gesture, and their bare keys are never shown. "arm:lfo1", "do:cv_add|Add point" and
// "goto:hand" stood there as names, and a turn said READ ONLY (the owner's Push, 2026-12-30). PUNG_PUSH_LOOK=<dir>/cells.png
func TestACellOnAPushIsTurned(t *testing.T) {
	was := plainPush
	plainPush = false
	defer func() { plainPush = was }()
	initFaces()
	u := pungView(t)
	cm := u.meta["live|syn"]
	cm.Params["p7_2"].Name = "Resonance"
	cm.Banks[0].Keys = []string{"p0_0", "arm:lfo2", "do:p0_1|Add point", "goto:hand", "goto:p5_1", "p0_5", "p0_6", "p0_7"}
	u.hwSync()
	u.focused.Store(true)
	u.openDevice()
	u.asg.m = parseModMap(`{"sources":[{"id":"lfo1","name":"LFO 1"},{"id":"lfo2","name":"LFO 2"}],"dests":["p7_2","p0_0"],
		"routes":[{"src":"lfo1","dst":"p7_2","amount":0.3}],"hand":{"src":"lfo1","dst":"p7_2","amount":0.3}}`)
	u.asg.readAt = time.Now().Add(time.Hour)

	for k, want := range map[string]string{"arm:lfo2": "Route it", "do:p0_1|Add point": "Add point", "goto:hand": "Go to|Resonance", "goto:p5_1": "Go to"} {
		if name, text := u.cellWords(k); !strings.HasPrefix(name+"|"+text, want) || strings.Contains(name+text, ":lfo") || text == "" {
			t.Errorf("%s: %q %q, want %q", k, name, text, want)
		}
	}
	u.rowsUntil = time.Time{}
	img := u.render(-12)
	if d := os.Getenv("PUNG_PUSH_LOOK"); d != "" {
		f, _ := os.Create(d + "/cells.png")
		png.Encode(f, img) //nolint:errcheck
		f.Close()
	}

	// "Go to": the page the route's control is on; the same gesture going on does nothing more
	u.turn(3, 1)
	if u.bank != 7 {
		t.Fatalf("Go to: page %d, want 7", u.bank)
	}
	if u.toast != "" {
		t.Fatalf("a turn said %q", u.toast)
	}
	u.setBank(0)
	u.turn(3, 1)
	if u.bank != 0 {
		t.Fatal("one gesture went there twice")
	}
	u.celled[3] = time.Now().Add(-time.Second)
	u.turn(3, -1)
	if u.bank != 7 {
		t.Fatal("a new turn does not lead there")
	}
	// a control that is there is turned as ever
	u.setBank(0)
	u.turn(1, 1)
	if u.asg.src != "lfo2" {
		t.Fatalf("the source chosen is %q, want lfo2", u.asg.src)
	}
	// ASSIGN over such a page: the cells are no destinations
	if got := strings.Join(noCells(cm.Banks[0].Keys), " "); got != "p0_0     p0_5 p0_6 p0_7" {
		t.Fatalf("ASSIGN's columns %q", got)
	}
	// no route in hand: nothing stands there
	u.asg.m.Hand = nil
	u.asg.readAt = time.Now().Add(time.Hour)
	if name, _ := u.cellWords("goto:hand"); name != "" {
		t.Fatalf("no route in hand, and %q stands there", name)
	}
}
