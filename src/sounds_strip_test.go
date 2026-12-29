package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// browserStates: the window's sound browser in the states a player sees most, each drawn by draw (one look or
// the other): the list, a sound heard, the player's own, a sound's menu, the filter on a tag, a search typed
func browserStates(t *testing.T, draw func(name string, u *surface)) {
	t.Helper()
	w, u, _ := winBrowser(t)
	draw("list", u)
	x, y := cell(2, 3)
	w.input(winEvent{E: "down", X: x, Y: y, Clicks: 1})
	w.input(winEvent{E: "up", X: x, Y: y})
	draw("hearing", u)
	w.input(winEvent{E: "down", X: 20, Y: swTop + swRowH + 2, Clicks: 1})
	draw("user", u)
	x, y = cell(0, 1)
	w.input(winEvent{E: "down", X: x, Y: y, B: 2, Clicks: 1})
	draw("menu", u)

	w2, u2, sb2, _ := winTagRig(t)
	pressAt(t, w2, "filter", 0)
	pressAt(t, w2, "group", indexOr(tagFilterGroups, "Sounds"))
	pressAt(t, w2, "value", indexOr(sb2.swVals(), "Sounds|Bass"))
	draw("filter", u2)
	w3, u3, _, _ := winTagRig(t)
	pressAt(t, w3, "search", 0)
	keys(w3, "d", "u")
	draw("search", u3)
}

// pixelSum: a picture's pixels, as a checksum
func pixelSum(img *image.NRGBA) string {
	s := sha256.Sum256(img.Pix)
	return hex.EncodeToString(s[:])
}

// The Push's look of the window's sound browser is the Push's own and stays as it was: each state's pixels are the
// ones kept in testdata (made from the browser as it stood before the strip look drew it, 2026-12-21). PUNG_KEEP=1
// writes them anew, only where a change to the Push's look is meant.
func TestTheBrowsersPushLookStays(t *testing.T) {
	got := map[string]string{}
	browserStates(t, func(name string, u *surface) {
		img := newFrame()
		u.mu.Lock()
		u.drawSounds(img)
		u.mu.Unlock()
		got[name] = pixelSum(img)
	})
	p := filepath.Join("testdata", "browser-push-look.json")
	if os.Getenv("PUNG_KEEP") != "" {
		b, _ := json.MarshalIndent(got, "", " ")
		os.WriteFile(p, b, 0o644) //nolint:errcheck
		return
	}
	var want map[string]string
	raw, err := os.ReadFile(p)
	if err != nil || json.Unmarshal(raw, &want) != nil {
		t.Fatalf("no kept pictures: %v", err)
	}
	names := []string{}
	for n := range want {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if got[n] != want[n] {
			t.Errorf("the browser's %s in the Push's look is not as it was", n)
		}
	}
}

// The strip look's browser: in every state each text stays in its element and none runs into another, as the
// Push's look's does (winChecked), and the places a press does something are the Push's look's.
func TestTheBrowsersStripLookFits(t *testing.T) {
	browserStates(t, func(name string, u *surface) {
		img := newFrame()
		recBegin(img).strip = true
		u.mu.Lock()
		u.drawSounds(img) // (the first drawing says which look it is in)
		hits := len(u.swHits())
		boxes := spy(func() { u.drawSounds(img) })
		u.mu.Unlock()
		recEnd(img)
		if len(boxes) < 8 {
			t.Fatalf("%s: only %d texts drawn", name, len(boxes))
		}
		within(t, name, boxes, image.Rect(0, 0, scrW, scrH))
		apart(t, name, boxes)
		u.mu.Lock()
		if again := len(u.swHits()); again != hits {
			t.Errorf("%s: the strip look's drawing changed where a press does something (%d places, then %d)", name, hits, again)
		}
		u.mu.Unlock()
	})
}

// The foot says what the hands do where the browser is: on an iPad a tap (no keys, no clicks: Panel keeps a sound
// heard), on a computer a click, a right click and typing.
func TestTheBrowsersFootSpeaksOfTheHandsThere(t *testing.T) {
	said := func(kind deploymentKind) string {
		was := here
		here = kind
		defer func() { here = was }()
		_, u, _ := winBrowser(t)
		img := newFrame()
		recBegin(img).strip = true
		u.mu.Lock()
		boxes := spy(func() { u.drawSounds(img) })
		u.mu.Unlock()
		recEnd(img)
		var all []string
		for _, b := range boxes {
			all = append(all, b.s)
		}
		return strings.Join(all, " | ")
	}
	ipad, mac := said(kindIPad), said(kindMac)
	if !strings.Contains(ipad, "a tap hears another") || strings.Contains(ipad, "click") || strings.Contains(ipad, "Enter") {
		t.Errorf("an iPad's foot: %s", ipad)
	}
	if !strings.Contains(mac, "a click hears another") || strings.Contains(mac, "a tap") {
		t.Errorf("a Mac's foot: %s", mac)
	}
}

// Of the sounds in the list one is orange: the one selected. The one from before is a row like the others while another
// is heard (the owner on his iPad, 2026-12-24: "if I select a new sound the old one still stays orange").
func TestOneSoundIsOrange(t *testing.T) {
	for _, c := range []struct {
		what                  string
		selected, have, other bool
		plate                 bool
		orange                bool
	}{
		{"the one selected", true, false, true, true, true},
		{"the one from before, another selected", false, true, true, false, false},
		{"the one the device has, nothing else selected", false, true, false, false, true},
		{"any other", false, false, true, false, false},
	} {
		if plate, ink := ssRowLook(c.selected, c.have, c.other); plate != c.plate || (ink == csHot) != c.orange {
			t.Errorf("%s: plate %v, ink %v", c.what, plate, ink)
		}
	}
}
