package main

// sounds_tagview_test.go: tags in the Push's sound browser - the filter as
// Ableton's own, a sound's tags with the player in the loop, the search.

import (
	"image"
	"path/filepath"
	"strings"
	"testing"
)

func tagBrowser(t *testing.T) (*surface, *sbState, *soundLib) {
	t.Helper()
	initFaces()
	u, sb := testBrowser()
	lib := &soundLib{store: &soundStore{root: t.TempDir()}}
	for _, n := range []string{"Dust Pad", "Dark Sub Bass", "Glass Keys", "Acid Meltdown", "Dark Evolving Pad"} {
		if _, err := lib.store.SaveAs("minijv", n, `{}`, nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := lib.tagSound("minijv", soundRef{Source: "user", Name: "Dark Sub Bass"},
		tagEdit{Add: []string{"Sounds|Bass|Synth Bass", "Character|Dark"}}); err != nil {
		t.Fatal(err)
	}
	u.h = &Host{sounds: lib, dataDir: t.TempDir()}
	lib.h = u.h
	u.h.colls = newCollStore(u.h, filepath.Join(u.h.dataDir, "collections"))
	sb.m.net[1].Tags = []string{"Sounds|Lead"} // (a network sound's maker tagged it: netsounds.go)
	viewFrom(sb, lib)
	old := tagRefresh
	tagRefresh = func(u *surface) { viewFrom(u.sb, lib) }
	t.Cleanup(func() { tagRefresh = old })
	return u, sb, lib
}

// viewFrom: the browser's model as View() would give it, for the player's own presets
func viewFrom(sb *sbState, lib *soundLib) {
	ix := lib.store.Index("minijv")
	list, _ := lib.store.List("minijv")
	var users []userRow
	for _, s := range list {
		tg := lib.userTags("minijv", s.Name, ix)
		users = append(users, userRow{Name: s.Name, Tags: tagsAll(tg), Tagged: tg})
	}
	m := *sb.m
	m.v.User = users
	if lib.h != nil && lib.h.colls != nil {
		m.colls, m.member = lib.h.colls.all(), lib.h.colls.membership()
	}
	sb.m = &m
	sb.source, sb.cache = srcUser, nil
}

func shownNames(sb *sbState) string {
	var s []string
	for _, r := range sb.rows() {
		s = append(s, r.name)
	}
	return strings.Join(s, ",")
}

func drawChecked(t *testing.T, u *surface, what, shot string) {
	t.Helper()
	img := newFrame()
	boxes := spy(func() { u.drawSounds(img) })
	within(t, what, boxes, image.Rect(0, 0, scrW, scrH))
	apart(t, what, boxes)
	gallery(t, shot, img)
}

// As Ableton's filter on the Push (seen on the owner's Push, 2026-12-06): the
// groups, their tags with None first and the narrower ones, turned by encoders
// 2, 3 and 4; a turn picks at once; one tag a group; the groups narrow each
// other; the picks stand until Clear.
func TestTheFilterOnThePushIsAbletons(t *testing.T) {
	u, sb, _ := tagBrowser(t)
	if got := shownNames(sb); strings.Count(got, ",") != 4 {
		t.Fatalf("every preset first: %s", got)
	}
	u.sbButton(107, true) // FILTER
	if !sb.fview {
		t.Fatal("FILTER does not open the filter view")
	}
	drawChecked(t, u, "the filter, nothing chosen", "sounds-filter-none")
	turn := func(enc, d int) { u.sbTagTurn(enc, d) }
	// the filter looks at every source; Source is its first group, and a
	// source's button on the upper row is that pick
	if !strings.Contains(shownNames(sb), "Pop Piano 3") || !strings.Contains(shownNames(sb), "A Stranger's Sound") {
		t.Fatal("the filter does not look at the factory's and the network's sounds")
	}
	if strings.Contains(shownNames(sb), "Already Here") {
		t.Fatal("a network sound that is the player's own already is in the list twice")
	}
	turn(1, 1) // past Collection,
	turn(1, 1) // to Sounds
	turn(2, 1) // Sounds: None -> Bass
	if sb.picks["Sounds"] != "Sounds|Bass" || shownNames(sb) != "Dark Sub Bass" {
		t.Fatalf("a turn picks at once, across every source: %v -> %s", sb.picks, shownNames(sb))
	}
	turn(2, 1) // Bass -> Lead: the network's sound its maker tagged Lead
	if got := shownNames(sb); got != "Fat Brass" {
		t.Fatalf("a network sound's maker tags: %s", got)
	}
	turn(2, -1)
	u.sbButton(103, true) // USER: the Source pick
	if sb.picks["Source"] != "Source|User" {
		t.Fatalf("a source's button is the Source pick: %v", sb.picks)
	}
	drawChecked(t, u, "the filter, a source and a tag", "sounds-filter-source")
	u.sbButton(103, true) // pressed again: off
	if sb.picks["Source"] != "" {
		t.Fatal("a source's button pressed again leaves the pick on")
	}
	u.sbButton(103, true)
	turn(2, -1) // back to None
	turn(2, 1)  // Sounds: None -> Bass
	if sb.picks["Sounds"] != "Sounds|Bass" || shownNames(sb) != "Dark Sub Bass" {
		t.Fatalf("a turn picks at once: %v -> %s", sb.picks, shownNames(sb))
	}
	turn(3, 1) // the narrower: All -> Synth Bass
	if sb.picks["Sounds"] != "Sounds|Bass|Synth Bass" || shownNames(sb) != "Dark Sub Bass" {
		t.Fatalf("the narrower column: %v -> %s", sb.picks, shownNames(sb))
	}
	drawChecked(t, u, "the filter, a narrower tag", "sounds-filter-narrower")
	turn(2, 1) // Bass -> Lead: replaces, it does not add (and the network's Lead is no User)
	if sb.picks["Sounds"] != "Sounds|Lead" || shownNames(sb) != "" {
		t.Fatalf("a second tag of a group replaces the first: %v -> %s", sb.picks, shownNames(sb))
	}
	if sb.countWith("Sounds", "Sounds|Lead") != 0 || sb.countWith("Sounds", "Sounds|Pad") != 2 {
		t.Fatal("what a tag would leave is not counted (greyed at none)")
	}
	turn(2, 1) // Lead -> Pad
	if got := shownNames(sb); got != "Dark Evolving Pad,Dust Pad" {
		t.Fatalf("Pad: %s", got)
	}
	turn(1, 1) // past Drums
	turn(1, 1) // to Character
	for i := 0; i < 40 && sb.picks["Character"] != "Character|Dark"; i++ {
		turn(2, 1)
	}
	if got := shownNames(sb); got != "Dark Evolving Pad" {
		t.Fatalf("Pad and Dark narrow each other: %s", got)
	}
	drawChecked(t, u, "the filter, two groups", "sounds-filter-two")
	// leaving the view keeps the picks (FILTER · 2 on the upper row)
	u.sbButton(107, true)
	if sb.fview || len(sb.picks) != 3 || shownNames(sb) != "Dark Evolving Pad" {
		t.Fatal("the picks do not stand outside the filter view")
	}
	drawChecked(t, u, "the list, filtered", "sounds-filtered-list")
	u.sbButton(107, true)
	// "Tags from": you and makers only - the suggested Pad and Dark do not count
	turn(1, 1)
	turn(1, 1)
	turn(2, 1)
	if sb.picks["From"] != tagFromPeople || shownNames(sb) != "" {
		t.Fatalf("only what people said: %v -> %s", sb.picks, shownNames(sb))
	}
	u.sbButton(108, true) // CLEAR
	if got := shownNames(sb); len(sb.picks) != 0 || !strings.Contains(got, "Dust Pad") || !strings.Contains(got, "Pop Piano 3") {
		t.Fatalf("CLEAR: %v", sb.picks)
	}
	u.sbButton(107, true) // out of the filter, nothing standing: the source's own list again
	if got := shownNames(sb); strings.Count(got, ",") != 4 || strings.Contains(got, "Pop Piano") {
		t.Fatalf("with nothing standing the list is the source's own: %s", got)
	}
}

// A sound's tags from its menu: each says where it came from; CONFIRM, REMOVE,
// CONFIRM ALL and ADD TAG write where the sound is.
func TestASoundsTagsOnThePush(t *testing.T) {
	u, sb, lib := tagBrowser(t)
	for i, r := range sb.rows() {
		if r.name == "Dust Pad" {
			sb.cursor[sb.source] = i
		}
	}
	sb.level = lvSound
	u.sbOpenMenu()
	if sb.menu == nil {
		t.Fatal("no menu")
	}
	for i, it := range sb.menu.items {
		if it.act == actTags {
			sb.menu.cur = i
		}
	}
	sb.menu.cur = len(sb.menu.items) - 1
	drawChecked(t, u, "a preset's menu, its last item", "sounds-menu-last")
	for i, it := range sb.menu.items {
		if it.act == actTags {
			sb.menu.cur = i
		}
	}
	u.sbMenuChoose()
	if sb.tv == nil || len(sb.tv.rows) != 1 || sb.tv.rows[0].Kind != tagByName {
		t.Fatalf("the menu's Tags: %+v", sb.tv)
	}
	drawChecked(t, u, "a sound's tags", "sounds-tags-suggested")
	u.sbButton(20, true) // CONFIRM
	if _, meta, _ := lib.store.Read("minijv", "Dust Pad"); meta == nil || strings.Join(meta.Tags, ",") != "Sounds|Pad" {
		t.Fatalf("CONFIRM did not reach the file: %+v", meta)
	}
	if sb.tv.rows[0].Kind != tagByYou {
		t.Fatal("the screen does not show it as the player's")
	}
	// ADD TAG: the Character group, turned to Bright, pressed
	u.sbButton(23, true)
	if !sb.tv.add {
		t.Fatal("ADD TAG opens no picker")
	}
	drawChecked(t, u, "adding a tag", "sounds-tags-add")
	u.sbButton(104, true) // Character
	for i := 0; i < 40 && addable(sb.tv)[sb.tv.addCur] != "Character|Bright"; i++ {
		u.sbTagTurn(-1, 1)
	}
	u.sbButton(94, true) // the jog's press
	if _, meta, _ := lib.store.Read("minijv", "Dust Pad"); meta == nil || strings.Join(meta.Tags, ",") != "Character|Bright,Sounds|Pad" {
		t.Fatalf("ADD TAG did not reach the file: %+v", meta)
	}
	drawChecked(t, u, "a sound's tags, the player's", "sounds-tags-yours")
	// REMOVE the tag under the cursor; DONE
	sb.tv.cur = 0
	gone := sb.tv.rows[0].Tag
	u.sbButton(21, true)
	for _, r := range sb.tv.rows {
		if r.Tag == gone {
			t.Fatalf("REMOVE left %s", gone)
		}
	}
	u.sbButton(27, true)
	if sb.tv != nil {
		t.Fatal("DONE does not close the tags")
	}
	// a sound whose name says nothing has a screen that says so
	for i, r := range sb.rows() {
		if r.name == "Acid Meltdown" {
			sb.cursor[sb.source] = i
		}
	}
	row, _ := u.sbRow(sb)
	u.openTagScreen(row)
	drawChecked(t, u, "a sound with no tags", "sounds-tags-none")
}

// Search is Pung's own (Ableton has none on the Push): letters by the jog, a
// tag offered as soon as they fit one.
func TestTheSearchOnThePush(t *testing.T) {
	u, sb, _ := tagBrowser(t)
	u.sbButton(108, true) // SEARCH
	if sb.se == nil {
		t.Fatal("SEARCH opens nothing")
	}
	typeIn := func(s string) {
		for _, ch := range s {
			for i := 0; i < len(searchChars) && searchChars[sb.se.ch] != ch; i++ {
				u.sbTagTurn(-1, 1)
			}
			u.sbButton(94, true)
		}
	}
	typeIn("PA")
	if string(sb.se.r) != "PA" || sb.searchOffer(string(sb.se.r)) != "Sounds|Pad" {
		t.Fatalf("PA: %q offers %q", string(sb.se.r), sb.searchOffer(string(sb.se.r)))
	}
	drawChecked(t, u, "the search, a tag offered", "sounds-search")
	u.sbButton(25, true) // TAG: PAD
	if sb.se != nil || !sb.fview || sb.picks["Sounds"] != "Sounds|Pad" {
		t.Fatalf("the offered tag is not the filter: %+v", sb.picks)
	}
	u.sbButton(108, true) // CLEAR
	u.sbButton(107, true) // out of the filter
	u.sbButton(108, true) // SEARCH again
	typeIn("DUST")
	u.sbButton(27, true) // DONE: the letters stand on the list
	if sb.q != "dust" || shownNames(sb) != "Dust Pad" {
		t.Fatalf("the search on the list: %q -> %s", sb.q, shownNames(sb))
	}
	drawChecked(t, u, "the list, searched", "sounds-searched-list")
}

// Collections on the Push (sounds_collview.go): COLLECT where FAV was, the
// sound's collections as cards; COLLECTIONS where FAVOURITES was; Collection
// in the filter.
func TestCollectionsOnThePush(t *testing.T) {
	u, sb, lib := tagBrowser(t)
	for i, r := range sb.rows() {
		if r.name == "Dust Pad" {
			sb.cursor[sb.source] = i
		}
	}
	sb.level = lvSound
	u.sbButton(20, true) // COLLECT
	if sb.cv == nil || sb.cv.of.name != "Dust Pad" {
		t.Fatalf("COLLECT opens nothing: %+v", sb.cv)
	}
	drawChecked(t, u, "collect, Favourites only", "sounds-collect-first")
	u.sbButton(94, true) // the jog's press on Favourites: in
	if !lib.store.Index("minijv").isFavourite(soundRef{Source: "user", Name: "Dust Pad"}) {
		t.Fatal("into Favourites, and Favourites is not where every place reads it")
	}
	u.sbButton(20, true) // NEW: the name editor
	if u.view != "name" || sb.ed == nil || sb.ed.action != "newcoll" {
		t.Fatalf("NEW opens no name editor: %v %+v", u.view, sb.ed)
	}
	ed := sb.ed
	sb.ed, u.view = nil, "sounds"
	u.collNamed(ed, "Tuesday Gig") // (what the editor's Done does)
	cols := u.h.colls.all()
	if len(cols) != 2 || cols[1].Name != "Tuesday Gig" || len(cols[1].Items) != 1 {
		t.Fatalf("a new collection with the sound in it: %+v", cols)
	}
	sb.cv.cur = 1
	was := cols[1].Colour
	u.sbButton(22, true) // COLOUR
	if got, _ := u.h.colls.get(cols[1].ID); got.Colour == was {
		t.Fatal("COLOUR changed nothing")
	}
	drawChecked(t, u, "collect, in two", "sounds-collect-two")
	u.sbButton(27, true) // DONE
	if sb.cv != nil {
		t.Fatal("DONE does not close")
	}
	drawChecked(t, u, "the list, a row in collections", "sounds-collect-marks")

	// COLLECTIONS: the collections at the bank level, one's sounds in the list
	sb.source, sb.cache = srcFavs, nil
	if rows := sb.bankRows(); len(rows) != 2 || !strings.HasPrefix(rows[1].Name, "TUESDAY GIG") {
		t.Fatalf("the collections as banks: %+v", rows)
	}
	u.sbBank(1)
	if got := shownNames(sb); got != "Dust Pad" {
		t.Fatalf("what Tuesday Gig holds here: %s", got)
	}
	drawChecked(t, u, "COLLECTIONS", "sounds-collections")

	// the filter: Collection, a group of its own
	sb.source, sb.cache = srcUser, nil
	u.sbButton(107, true)
	u.sbTagTurn(1, 1) // to Collection
	u.sbTagTurn(2, 1) // Favourites
	u.sbTagTurn(2, 1) // Tuesday Gig
	if got := shownNames(sb); got != "Dust Pad" || sb.picks["Collection"] != "Collection|"+cols[1].ID {
		t.Fatalf("the filter's Collection: %v -> %s", sb.picks, got)
	}
	drawChecked(t, u, "the filter, a collection", "sounds-filter-collection")
}
