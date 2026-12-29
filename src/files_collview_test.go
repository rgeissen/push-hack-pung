package main

// files_collview_test.go: collections in the Push's file browser
// (files_collview.go): COLLECT on a file, a new collection with it, the
// Favourites card the file's star, COLLECTIONS listing what one holds.

import (
	"image"
	"path/filepath"
	"strings"
	"testing"
)

func TestCollectingSamplesOnThePush(t *testing.T) {
	u, fb := testFiles(t)
	fb.m.File.LivePreview, fb.br.Preview = false, false // no instrument and no audio in a test
	u.h = &Host{dataDir: t.TempDir()}
	u.h.colls = newCollStore(u.h, filepath.Join(u.h.dataDir, "collections"))
	c := u.h.colls
	user := userSamplesDir()
	kicks := filepath.Join(user, "Drums", "Kicks")
	screen := image.Rect(0, 0, scrW, scrH)
	drawn := func(name string) string {
		t.Helper()
		img := newFrame()
		boxes := spy(func() { u.drawFiles(img) })
		within(t, name, boxes, screen)
		apart(t, name, boxes)
		gallery(t, "files-"+name, img)
		said := ""
		for _, b := range boxes {
			said += b.s + "|"
		}
		if hwTests { // (the new look says it in sentences, and draws the plus)
			said = strings.ReplaceAll(strings.ToUpper(said), "|NEW COLLECTION", "|+ NEW COLLECTION")
		}
		return said
	}
	press := func(n byte) {
		t.Helper()
		u.mu.Lock()
		defer u.mu.Unlock()
		if u.fb.ed != nil || u.fb.cv != nil {
			if !u.fbOverInput(n, 127, true) {
				t.Fatalf("button %d not taken", n)
			}
			return
		}
		u.fbButton(n, true)
	}

	// a file of the User Library: COLLECT, Favourites first
	fb.show(t, 0, kicks, fb.before)
	if !u.fbActionOn(fbCollect) {
		t.Fatal("COLLECT is not offered on a file of the User Library")
	}
	if !strings.Contains(drawn("kicks-collect-offered"), "COLLECT") {
		t.Fatal("no COLLECT on the lower row")
	}
	press(20 + fbCollect)
	if fb.cv == nil || fb.cv.of.name != "Kick 2" || u.view != "files" {
		t.Fatalf("COLLECT opens nothing: %+v", fb.cv)
	}
	if said := drawn("collect-first"); !strings.Contains(said, "FAVOURITES") || !strings.Contains(said, "+ NEW COLLECTION") {
		t.Fatalf("the cards: %s", said)
	}
	press(94) // the jog's press on Favourites: the file's star
	if !fb.lib.store.isFav("audio", fb.before) {
		t.Fatal("the Favourites card is not the file's star")
	}

	// NEW: the name editor over the browser, Done makes the collection with the file in it
	press(20)
	if fb.ed == nil || fb.ed.action != "newcoll" || u.view != "files" {
		t.Fatalf("NEW opens no name editor: %v %+v", u.view, fb.ed)
	}
	drawn("collect-name")
	press(23) // CLEAR
	press(20) // a space: the name is empty all the same
	press(27)
	if fb.ed == nil {
		t.Fatal("an empty name was taken")
	}
	fb.ed.r = []rune("Tuesday Kicks") // (as the encoders spell it)
	press(27)                         // DONE
	if fb.ed != nil || fb.cv == nil {
		t.Fatalf("after Done: the editor %v, COLLECT %v", fb.ed, fb.cv)
	}
	cols := c.all()
	want := moveWords(fb.before)
	if len(cols) != 2 || cols[1].Name != "Tuesday Kicks" || len(cols[1].Items) != 1 ||
		cols[1].Items[0].Path != want || cols[1].Items[0].Kind != "sample" || cols[1].Items[0].Module != "mrsample" {
		t.Fatalf("a new collection with the sample in it: %+v", cols)
	}
	if !strings.HasPrefix(want, collSampleRoot()+"/") {
		t.Fatalf("kept as %q, not in Move's words", want)
	}
	if len(fb.colls) != 2 {
		t.Fatalf("the cards were not read again: %+v", fb.colls)
	}
	// on its card: COLOUR, out, in again
	u.collectTurn(1)
	was := cols[1].Colour
	press(22)
	if got, _ := c.get(cols[1].ID); got.Colour == was {
		t.Fatal("COLOUR changed nothing")
	}
	press(94)
	if len(c.in(cols[1].Items[0])) != 0 {
		t.Fatal("a press did not take it out")
	}
	press(94)
	if in := c.in(cols[1].Items[0]); len(in) != 1 || in[0] != cols[1].ID {
		t.Fatalf("a press did not put it in: %v", in)
	}
	if said := drawn("collect-in-two"); !strings.Contains(said, "IN 2 COLLECTIONS") || !strings.Contains(said, "TUESDAY KICKS") {
		t.Fatalf("the head and the card: %s", said)
	}
	// "+ NEW COLLECTION": the jog's press there names a new one too
	u.collectTurn(1)
	press(94)
	if fb.ed == nil || fb.ed.action != "newcoll" {
		t.Fatal("+ NEW COLLECTION opens no name editor")
	}
	press(26) // CANCEL: back to the cards
	if fb.ed != nil || fb.cv == nil || u.view != "files" {
		t.Fatal("CANCEL does not go back to the cards")
	}
	press(27) // DONE
	if fb.cv != nil {
		t.Fatal("DONE does not close")
	}

	// a folder, and a file of Live's own library: not collected
	fb.show(t, 0, filepath.Join(user, "Drums"), "")
	if u.fbActionOn(fbCollect) {
		t.Fatal("a folder offers COLLECT")
	}
	for i, p := range fb.places {
		if p.ID == placeCore {
			fb.show(t, i, filepath.Join(filepath.Dir(fb.places[i].Dirs[0]), "Samples", "One Shots"), "")
		}
	}
	if r, ok := fb.row(); !ok || r.Dir {
		t.Fatalf("no file of the Core Library: %+v", fb.rows)
	}
	if u.fbActionOn(fbCollect) {
		t.Fatal("a file of the Core Library offers COLLECT")
	}
	press(20 + fbCollect)
	if fb.cv != nil || !strings.Contains(u.toast, "USER LIBRARY") {
		t.Fatalf("a Core Library file collected, or nothing said: %q", u.toast)
	}

	// COLLECTIONS, where FAVOURITES was: Favourites first, encoder 1 to the next
	at := -1
	for i, p := range fb.places {
		if p.ID == placeFavs {
			at = i
			if p.Label != "COLLECTIONS" {
				t.Fatalf("the upper row says %q", p.Label)
			}
		}
	}
	u.mu.Lock()
	u.fbPlace(at, true)
	u.mu.Unlock()
	fbSettle(t, u, func(fb *fbState) bool { return fb.place == at && len(fb.colls) == 2 && len(fb.rows) == 1 })
	if r, _ := fb.row(); r.Path != fb.before {
		t.Fatalf("Favourites holds %+v", fb.rows)
	}
	drawn("collections-favourites")
	u.mu.Lock()
	u.fbSibling(1) // encoder 1
	u.mu.Unlock()
	fbSettle(t, u, func(fb *fbState) bool { return fb.coll == 1 && len(fb.rows) == 1 })
	if r, _ := fb.row(); r.Path != fb.before || r.Missing {
		t.Fatalf("Tuesday Kicks holds %+v", fb.rows)
	}
	if said := drawn("collections-tuesday"); !strings.Contains(said, "TUESDAY KICKS") || !strings.Contains(strings.ToUpper(said), "KICK 2") {
		t.Fatalf("COLLECTIONS: %s", said)
	}
	// emptied: the list says what would fill it
	c.put(cols[1].ID, cols[1].Items[0], false) //nolint:errcheck
	u.mu.Lock()
	go u.fbRead(fb, "")
	u.mu.Unlock()
	fbSettle(t, u, func(fb *fbState) bool { return len(fb.rows) == 0 })
	if said := drawn("collections-empty"); !strings.Contains(said, "COLLECT ON A FILE PUTS IT IN") {
		t.Fatalf("an empty collection: %s", said)
	}
}
