package main

import (
	"encoding/json"
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// winBrowser: the test browser (4133 sounds, 14 banks, the player's own
// sounds, favourites, recents) as a device's window shows it
func winBrowser(t *testing.T) (*winView, *surface, *sbState) {
	t.Helper()
	initFaces()
	u, sb := testBrowser()
	u.h = &Host{} // (no library: what needs a module is tried on a device, not here)
	u.win, u.open, u.leds = sb.dev, true, map[uint16]uint8{}
	sb.source, sb.level = srcFactory, lvSound
	sb.cursor[srcFactory] = 5
	w := &winView{u: u, done: make(chan struct{}), subs: map[*winSub]bool{}, dragEnc: -1, hostOpen: map[string]int{}}
	return w, u, sb
}

func winShot(t *testing.T, name string, u *surface) *image.NRGBA {
	t.Helper()
	img := newFrame()
	u.mu.Lock()
	u.drawSounds(img)
	u.mu.Unlock()
	gallery(t, name, img)
	return img
}

// cell: the middle of the sounds' cell in column c, row r of those shown
func cell(c, r int) (float64, float64) {
	return float64(swGridX + c*swColW + swColW/2), float64(swTop + r*swRowH + swRowH/2)
}

// The sounds' list in a device's window: the sources, the banks and the
// sounds side by side, each pressed where it is.
func TestWindowSoundsList(t *testing.T) {
	w, u, sb := winBrowser(t)
	winShot(t, "win-sounds-factory", u)
	if sb.winCol != 0 {
		t.Fatalf("the sixth sound is in the first column: the columns start at %d", sb.winCol)
	}
	// what is where
	for _, c := range []struct {
		x, y float64
		what string
		i    int
	}{
		{20, swTop + 2, "src", srcFactory}, {20, swTop + swRowH + 2, "src", srcUser}, {20, swTop + 3*swRowH + 2, "src", srcRecent},
		{swSrcW + 20, swTop + 2, "bank", 0}, {swSrcW + 20, swTop + 3*swRowH + 2, "bank", 3},
		{swGridX + 20, swTop + 2, "sound", 0}, {swGridX + swColW + 20, swTop + 2*swRowH + 2, "sound", swRows + 2},
		{scrW - 20, swFootY + 6, "collect", 0}, {300, swFootY + 6, "", -1}, {20, 6, "", -1}, {swGridX + 20, 6, "", -1},
	} {
		if what, i := u.soundsWinAt(int(c.x), int(c.y)); what != c.what || i != c.i {
			t.Errorf("at %v, %v: %q %d, want %q %d", c.x, c.y, what, i, c.what, c.i)
		}
	}
	// a press on a sound: the cursor is there (it is heard where the cursor rests)
	x, y := cell(2, 3)
	w.input(winEvent{E: "down", X: x, Y: y, Clicks: 1})
	w.input(winEvent{E: "up", X: x, Y: y})
	if got := sb.cursor[srcFactory]; got != 2*swRows+3 || u.view != "sounds" {
		t.Fatalf("a press on the third column's fourth sound: the cursor is at %d, the view %q", got, u.view)
	}
	winShot(t, "win-sounds-hearing", u)
	// the keys: a sound down and up, a column right and left, and the columns follow the cursor
	for _, k := range []struct {
		key  string
		want int
	}{{"ArrowDown", 2*swRows + 4}, {"ArrowUp", 2*swRows + 3}, {"ArrowRight", 3*swRows + 3}, {"ArrowRight", 4*swRows + 3}, {"ArrowLeft", 3*swRows + 3}} {
		w.input(winEvent{E: "key", K: k.key, On: true, X: -1, Y: -1})
		if got := sb.cursor[srcFactory]; got != k.want {
			t.Fatalf("%s: the cursor is at %d, want %d", k.key, got, k.want)
		}
	}
	w.input(winEvent{E: "key", K: "ArrowRight", On: true, X: -1, Y: -1})
	w.input(winEvent{E: "key", K: "ArrowRight", On: true, X: -1, Y: -1})
	if got := sb.cursor[srcFactory] / swRows; got < sb.winCol || got >= sb.winCol+swCols || sb.winCol == 0 {
		t.Fatalf("the cursor's column %d is not among the columns shown (from %d)", got, sb.winCol)
	}
	// the wheel moves the columns and leaves the cursor
	at, col := sb.cursor[srcFactory], sb.winCol
	w.input(winEvent{E: "wheel", X: x, Y: y, DY: 3 * winJogPx})
	if sb.winCol != col+3 || sb.cursor[srcFactory] != at {
		t.Fatalf("the wheel, three columns on: the columns start at %d (were %d), the cursor at %d (was %d)", sb.winCol, col, sb.cursor[srcFactory], at)
	}
	w.input(winEvent{E: "wheel", X: x, Y: y, DY: -1e6})
	if sb.winCol != 0 {
		t.Fatalf("the wheel far back: the first column, got %d", sb.winCol)
	}
	w.input(winEvent{E: "wheel", X: x, Y: y, DY: 1e6})
	if cols := (4133 + swRows - 1) / swRows; sb.winCol != cols-swCols {
		t.Fatalf("the wheel far on: the last columns, got %d of %d", sb.winCol, cols)
	}
	winShot(t, "win-sounds-end", u)
	// a press on a source: its sounds, the cursor where it was there
	w.input(winEvent{E: "down", X: 20, Y: swTop + swRowH + 2, Clicks: 1})
	if sb.source != srcUser || sb.winCol != 0 {
		t.Fatalf("a press on USER: source %d, columns from %d", sb.source, sb.winCol)
	}
	winShot(t, "win-sounds-user", u)
	// the other button on a sound: its menu; a press beside it closes it; a press on an item chooses it
	x, y = cell(0, 1)
	w.input(winEvent{E: "down", X: x, Y: y, B: 2, Clicks: 1})
	if sb.menu == nil || sb.cursor[srcUser] != 1 {
		t.Fatalf("the other button on the second of your sounds: its menu; menu %v, cursor %d", sb.menu, sb.cursor[srcUser])
	}
	winShot(t, "win-sounds-menu", u)
	if what, i := u.soundsWinAt(scrW-200, sbListTop+2+18+20+5); what != "menu" || i != 1 {
		t.Fatalf("the menu's second item: %q %d", what, i)
	}
	w.input(winEvent{E: "key", K: "ArrowDown", On: true, X: -1, Y: -1})
	if sb.menu.cur != 1 {
		t.Fatalf("the down key in the menu: item %d", sb.menu.cur)
	}
	w.input(winEvent{E: "down", X: 20, Y: 100, Clicks: 1})
	if sb.menu != nil || sb.source != srcUser {
		t.Fatal("a press beside the menu closes it and does nothing else")
	}
	// Escape: the panel is back (and the sound from before it, which is the library's to bring)
	w.input(winEvent{E: "key", K: "Escape", On: true, X: -1, Y: -1})
	if u.view != "chain" || u.sb != nil {
		t.Fatalf("Escape leaves the list: view %q", u.view)
	}
}

// What the list says, and that nothing of it runs out of its place.
func TestWindowSoundsListText(t *testing.T) {
	_, u, sb := winBrowser(t)
	img := winShot(t, "win-sounds-text", u)
	// the cursor's cell is Pung's orange, whatever the instrument
	x, y := cell(0, 5)
	if c := img.NRGBAAt(int(x)+70, int(y)-6); c != swChosen {
		t.Fatalf("the cursor's cell is %v, want Pung's orange", c)
	}
	// the foot's rule is whole: no text or cell reaches into the foot
	for px := 0; px < scrW; px++ {
		if c := img.NRGBAAt(px, swFootY); c != swRule {
			t.Fatalf("the foot's rule is broken at %d: %v", px, c)
		}
	}
	// a list with few sounds leaves the rest empty, and a source without sounds says so
	sb.source = srcFavs
	u.mu.Lock()
	n := len(sb.rows())
	u.mu.Unlock()
	if n != 2 {
		t.Fatalf("two favourites, got %d", n)
	}
	winShot(t, "win-sounds-favourites", u)
	if what, _ := u.soundsWinAt(swGridX+20, swTop+2*swRowH+2); what != "" {
		t.Fatalf("below the last favourite there is nothing to press, got %q", what)
	}
	sb.m.v.Favourites = nil
	sb.cache = nil
	winShot(t, "win-sounds-none", u)
}

// The sound before and after the device's: in the list it is of, round at its ends.
func TestSoundStep(t *testing.T) {
	f := &factoryView{Count: 128, Index: 127, Bank: "B"}
	v := soundsView{Factory: f, User: []userRow{{Name: "One"}, {Name: "Two"}, {Name: "Three"}},
		Current: &soundRef{Source: "factory", Bank: "B", Index: 127}}
	for _, c := range []struct {
		n    int
		want soundRef
	}{{1, soundRef{Source: "factory", Bank: "B", Index: 0}}, {-1, soundRef{Source: "factory", Bank: "B", Index: 126}}, {-130, soundRef{Source: "factory", Bank: "B", Index: 125}}} {
		if got, ok := stepRef(v, c.n); !ok || got != c.want {
			t.Errorf("%d from the last of bank B: %+v, want %+v", c.n, got, c.want)
		}
	}
	v.Current = &soundRef{Source: "user", Name: "Three"}
	if got, _ := stepRef(v, 1); got != (soundRef{Source: "user", Name: "One"}) {
		t.Errorf("after the last of your own: the first, got %+v", got)
	}
	if got, _ := stepRef(v, -1); got != (soundRef{Source: "user", Name: "Two"}) {
		t.Errorf("before the last of your own: got %+v", got)
	}
	// a device whose sound is not known: the first, or the last going back
	f.Index, v.Current = -1, nil
	if got, _ := stepRef(v, 1); got.Index != 0 {
		t.Errorf("on from an unknown sound: the first, got %+v", got)
	}
	if got, _ := stepRef(v, -1); got.Index != 127 {
		t.Errorf("back from an unknown sound: the last, got %+v", got)
	}
	if _, ok := stepRef(soundsView{}, 1); ok {
		t.Error("a module without sounds has none to step to")
	}
}

// The tag over the panel's corner: there while the pointer is in the
// window, gone when it leaves; its three parts are where the pointer's shape
// is told they are.
func TestWindowSoundTag(t *testing.T) {
	w, u := winRig(t)
	u.h.sounds = &soundLib{store: &soundStore{root: t.TempDir()}}
	d := &device{c: &sclass{Class: &livedevice.Class{Name: "Seg"}, module: "seg"}}
	d.snd.current = &soundRef{Source: "factory", Bank: "A", Index: 4, Name: "Glass Ladder"}
	u.mu.Lock()
	u.win, u.open = d, true
	u.editedAt = time.Now() // (whether it is edited is the module's to say: not asked here)
	shown := u.tagShown()
	u.mu.Unlock()
	if shown {
		t.Fatal("the pointer is not in the window: no tag")
	}
	w.input(winEvent{E: "move", X: 400, Y: 60})
	u.mu.Lock()
	shown, said := u.tagShown(), u.soundTag()
	img := newFrame()
	u.drawSoundTag(img)
	r := u.tagR
	u.mu.Unlock()
	gallery(t, "win-sound-tag", img)
	if !shown || said != "005  GLASS LADDER" {
		t.Fatalf("the pointer in the window: the tag (%v) says %q", shown, said)
	}
	if r[2].Max.X != scrW-5 || r[0].Min.Y != swTagY || r[1].Dx() < 60 || r[0].Dx() != swTagA || r[2].Dx() != swTagA {
		t.Fatalf("the tag's parts: %v", r)
	}
	for i, want := range []int{-1, 0, 1} {
		c := r[i].Min.Add(image.Pt(r[i].Dx()/2, r[i].Dy()/2))
		u.mu.Lock()
		got, ok := u.soundTagAt(c.X, c.Y)
		u.mu.Unlock()
		if !ok || got != want {
			t.Errorf("part %d of the tag: %d (%v), want %d", i, got, ok, want)
		}
	}
	if hit := string(w.hitMap(nil)); !strings.Contains(hit, `"press":[[`) {
		t.Fatalf("the pointer's shape is not told where the tag is: %s", hit)
	}
	w.input(winEvent{E: "leave", X: -1, Y: -1})
	u.mu.Lock()
	shown = u.tagShown()
	u.mu.Unlock()
	if shown {
		t.Fatal("the pointer left the window: the tag goes")
	}
	if hit := string(w.hitMap(nil)); !strings.Contains(hit, `"press":[]`) {
		t.Fatalf("with the tag gone there is nothing of it to press: %s", hit)
	}
	// a device whose preset has no name yet: the tag is the way in all the same
	d.snd.current = nil
	u.mu.Lock()
	said = u.soundTag()
	u.mu.Unlock()
	if said != "PRESETS" {
		t.Fatalf("a preset without a name: the tag says %q", said)
	}
}

// ---- the filter, the tags, the search and the collections in a window -------

// winTagRig: the browser with tags and collections (tagBrowser) as a device's
// window shows it. Nothing here is heard: the cursor is put where a test wants
// it, as a press on a sound would put it (which TestWindowSoundsList holds).
func winTagRig(t *testing.T) (*winView, *surface, *sbState, *soundLib) {
	t.Helper()
	u, sb, lib := tagBrowser(t)
	u.win, u.open, u.leds = sb.dev, true, map[uint16]uint8{}
	sb.level = lvSound
	w := &winView{u: u, done: make(chan struct{}), subs: map[*winSub]bool{}, dragEnc: -1, hostOpen: map[string]int{}}
	return w, u, sb, lib
}

// winChecked: the window's frame as it is now (the list, or the name editor),
// every text in the window and none running into another
func winChecked(t *testing.T, u *surface, what, shot string) []textBox {
	t.Helper()
	img := newFrame()
	u.mu.Lock()
	boxes := spy(func() {
		if u.view == "name" {
			u.drawNameEditor(img)
		} else {
			u.drawSounds(img)
		}
	})
	u.mu.Unlock()
	within(t, what, boxes, image.Rect(0, 0, scrW, scrH))
	apart(t, what, boxes)
	gallery(t, shot, img)
	return boxes
}

// at: the middle of the place a press does what (the first such), from what
// the window says is where
func at(t *testing.T, u *surface, what string, i int) (float64, float64) {
	t.Helper()
	u.mu.Lock()
	defer u.mu.Unlock()
	for _, h := range u.swHits() {
		if h.what == what && h.i == i {
			c := h.r.Min.Add(image.Pt(h.r.Dx()/2, h.r.Dy()/2))
			return float64(c.X), float64(c.Y)
		}
	}
	t.Fatalf("nothing to press is %s %d", what, i)
	return 0, 0
}

func click(w *winView, x, y float64, clicks int) {
	w.input(winEvent{E: "down", X: x, Y: y, Clicks: clicks})
	w.input(winEvent{E: "up", X: x, Y: y})
}

func pressAt(t *testing.T, w *winView, what string, i int) {
	t.Helper()
	x, y := at(t, w.u, what, i)
	click(w, x, y, 1)
}

func keys(w *winView, ks ...string) {
	for _, k := range ks {
		w.input(winEvent{E: "key", K: k, On: true, X: -1, Y: -1})
		w.input(winEvent{E: "key", K: k, On: false, X: -1, Y: -1})
	}
}

func cursorOn(sb *sbState, name string) {
	for i, r := range sb.rows() {
		if r.name == name {
			sb.cursor[sb.source] = i
		}
	}
}

// The filter in a window is the Push's (Ableton's own): the groups, the
// group's values with None first, the narrower ones; a press picks, one tag a
// group, the groups narrowing each other, the picks standing until Clear,
// what would leave nothing greyed. Only where a press lands is the window's.
func TestWindowSoundsFilter(t *testing.T) {
	w, u, sb, _ := winTagRig(t)
	winChecked(t, u, "the list", "win-filter-list")
	pressAt(t, w, "filter", 0)
	if !sb.fview {
		t.Fatal("FILTER opens no filter")
	}
	winChecked(t, u, "the filter, nothing chosen", "win-filter-none")
	pressAt(t, w, "group", indexOr(tagFilterGroups, "Sounds"))
	vals := sb.swVals()
	pressAt(t, w, "value", indexOr(vals, "Sounds|Bass"))
	if sb.picks["Sounds"] != "Sounds|Bass" || shownNames(sb) != "Dark Sub Bass" {
		t.Fatalf("a press picks at once, across every source: %v -> %s", sb.picks, shownNames(sb))
	}
	kids := sb.swKids()
	if len(kids) < 2 || kids[0] != "Sounds|Bass" {
		t.Fatalf("the narrower ones of Bass, All first: %v", kids)
	}
	winChecked(t, u, "the filter, a tag and its narrower ones", "win-filter-bass")
	pressAt(t, w, "kid", indexOr(kids, "Sounds|Bass|Synth Bass"))
	if sb.picks["Sounds"] != "Sounds|Bass|Synth Bass" || shownNames(sb) != "Dark Sub Bass" {
		t.Fatalf("the narrower column: %v -> %s", sb.picks, shownNames(sb))
	}
	pressAt(t, w, "value", indexOr(vals, "Sounds|Lead")) // one tag a group: Lead replaces Bass
	if sb.picks["Sounds"] != "Sounds|Lead" {
		t.Fatalf("a second tag of a group replaces the first: %v", sb.picks)
	}
	pressAt(t, w, "value", indexOr(vals, "Sounds|Lead")) // pressed again: none
	if _, ok := sb.picks["Sounds"]; ok {
		t.Fatalf("a pick pressed again is none: %v", sb.picks)
	}
	pressAt(t, w, "value", indexOr(vals, "Sounds|Pad"))
	pressAt(t, w, "group", indexOr(tagFilterGroups, "Character"))
	// Character has more values than the column's rows: the wheel goes through them
	cvals := sb.swVals()
	x, y := at(t, u, "value", sb.winFV)
	for i := 0; i < 40 && sb.winFV+swRows <= indexOr(cvals, "Character|Dark"); i++ {
		w.input(winEvent{E: "wheel", X: x, Y: y, DY: winJogPx})
	}
	for i := 0; i < 40 && sb.winFV > indexOr(cvals, "Character|Dark"); i++ {
		w.input(winEvent{E: "wheel", X: x, Y: y, DY: -winJogPx})
	}
	pressAt(t, w, "value", indexOr(cvals, "Character|Dark"))
	if got := shownNames(sb); got != "Dark Evolving Pad" {
		t.Fatalf("Pad and Dark narrow each other: %s", got)
	}
	if sb.swCountWith("Character", "Character|Bright") != 0 || sb.swCountWith("Character", "Character|Dark") != 1 {
		t.Fatal("what a value would leave is not counted (greyed at none)")
	}
	winChecked(t, u, "the filter, two groups", "win-filter-two")
	// Escape closes the filter, and its picks stand on the list
	keys(w, "Escape")
	if sb.fview || u.view != "sounds" || shownNames(sb) != "Dark Evolving Pad" {
		t.Fatalf("Escape in the filter: the view %q, the filter open %v, the list %s", u.view, sb.fview, shownNames(sb))
	}
	boxes := winChecked(t, u, "the list, filtered", "win-filtered-list")
	said := ""
	for _, b := range boxes {
		said += b.s + "|"
	}
	if !strings.Contains(said, "FILTER 2") || !strings.Contains(said, "FILTERED BY") {
		t.Fatalf("the list says nothing of what it is filtered by: %s", said)
	}
	// while it stands a source is the filter's Source pick, as on the Push
	pressAt(t, w, "src", srcFactory)
	if sb.picks["Source"] != "Source|Factory" || shownNames(sb) != "" {
		t.Fatalf("a source while the filter stands: %v -> %s", sb.picks, shownNames(sb))
	}
	pressAt(t, w, "src", srcFactory)
	if sb.picks["Source"] != "" {
		t.Fatal("a source pressed again leaves the pick on")
	}
	// what it stands on, pressed: the filter at that group; CLEAR
	pressAt(t, w, "pick", indexOr(tagFilterGroups, "Sounds"))
	if !sb.fview || tagFilterGroups[sb.fg] != "Sounds" {
		t.Fatalf("a pick pressed: the filter at its group, got %v %d", sb.fview, sb.fg)
	}
	pressAt(t, w, "clear", 0)
	if len(sb.picks) != 0 || !strings.Contains(shownNames(sb), "Pop Piano 3") {
		t.Fatalf("CLEAR: %v", sb.picks)
	}
	pressAt(t, w, "filter", 0)
	if sb.fview || strings.Contains(shownNames(sb), "Pop Piano") {
		t.Fatal("with nothing standing the list is the source's own again")
	}
}

// A sound's tags in a window: in the list beside its name (Pung's suggestion
// in the device's colour, the player's word in grey); TAGS opens the Push's
// screen, its cards and buttons pressed where they are: CONFIRM, ADD TAG,
// REMOVE, CONFIRM ALL, DONE.
func TestWindowSoundTags(t *testing.T) {
	w, u, sb, lib := winTagRig(t)
	cursorOn(sb, "Glass Keys")
	// the list: Dust Pad says PAD, suggested, in the device's colour
	tagIn := func(want color.NRGBA) bool {
		img := newFrame()
		u.mu.Lock()
		boxes := spy(func() { u.drawSounds(img) })
		i := 0
		for j, r := range sb.rows() {
			if r.name == "Dust Pad" {
				i = j
			}
		}
		u.mu.Unlock()
		cell := swBox(swGridX+(i/swRows-sb.winCol)*swColW, swTop+(i%swRows)*swRowH, swColW, swRowH)
		for _, b := range boxes {
			if b.s != "PAD" || !b.r.Overlaps(cell) {
				continue
			}
			for y := b.r.Min.Y; y < b.r.Max.Y; y++ {
				for x := b.r.Min.X; x < b.r.Max.X; x++ {
					if img.NRGBAAt(x, y) == want {
						return true
					}
				}
			}
		}
		return false
	}
	if !tagIn(mixColor(slotColor(u.slot), 0.8)) {
		t.Fatal("Dust Pad's suggested tag is not in the list in the device's colour")
	}
	cursorOn(sb, "Dust Pad")
	winChecked(t, u, "the list with tags", "win-tags-list")
	pressAt(t, w, "tags", 0)
	if sb.tv == nil || sb.tv.of.name != "Dust Pad" {
		t.Fatalf("TAGS opens nothing: %+v", sb.tv)
	}
	winChecked(t, u, "a sound's tags", "win-tags-suggested")
	pressAt(t, w, "card", 0)
	pressAt(t, w, "tbtn", 20) // CONFIRM
	if _, meta, _ := lib.store.Read("minijv", "Dust Pad"); meta == nil || strings.Join(meta.Tags, ",") != "Sounds|Pad" {
		t.Fatalf("CONFIRM did not reach the file: %+v", meta)
	}
	pressAt(t, w, "tbtn", 23) // ADD TAG
	if !sb.tv.add {
		t.Fatal("ADD TAG opens no picker")
	}
	pressAt(t, w, "addgroup", 1) // CHARACTER
	list := addable(sb.tv)
	want := indexOr(list, "Character|Bright")
	for i := 0; i < 40 && sb.tv.addCur != want; i++ {
		w.input(winEvent{E: "wheel", X: 400, Y: 80, DY: winJogPx})
	}
	winChecked(t, u, "adding a tag", "win-tags-add")
	pressAt(t, w, "addrow", want)
	if _, meta, _ := lib.store.Read("minijv", "Dust Pad"); meta == nil || strings.Join(meta.Tags, ",") != "Character|Bright,Sounds|Pad" {
		t.Fatalf("ADD TAG did not reach the file: %+v", meta)
	}
	winChecked(t, u, "a sound's tags, the player's", "win-tags-yours")
	// the keys: Delete removes the tag at the cursor, Escape is DONE
	sb.tv.cur = 0
	gone := sb.tv.rows[0].Tag
	keys(w, "Delete")
	for _, r := range sb.tv.rows {
		if r.Tag == gone {
			t.Fatalf("Delete left %s", gone)
		}
	}
	keys(w, "Escape")
	if sb.tv != nil || u.view != "sounds" {
		t.Fatal("Escape does not close the tags")
	}
	// the player's word is grey in the list
	cursorOn(sb, "Glass Keys")
	if tagIn(mixColor(slotColor(u.slot), 0.8)) {
		t.Fatal("the player's own tag is drawn as a suggestion")
	}
	// the menu (the other button) has TAGS too
	sb.cache = nil
	cursorOn(sb, "Dark Sub Bass")
	u.mu.Lock()
	u.sbOpenMenu()
	items := sb.menu.items
	u.mu.Unlock()
	ti := -1
	for i, it := range items {
		if it.act == actTags {
			ti = i
		}
	}
	for sb.menu.cur != ti {
		keys(w, "ArrowDown")
	}
	keys(w, "Enter")
	if sb.tv == nil || sb.tv.of.name != "Dark Sub Bass" {
		t.Fatalf("the menu's TAGS: %+v", sb.tv)
	}
	pressAt(t, w, "tbtn", 27) // DONE
	if sb.tv != nil {
		t.Fatal("DONE does not close the tags")
	}
}

// Search in a window: the keyboard types, the list following the letters;
// Enter leaves them standing; a fitting tag is offered and a press makes it
// the filter's.
func TestWindowSoundsSearch(t *testing.T) {
	w, u, sb, _ := winTagRig(t)
	typing := func() bool {
		var m struct{ Typing bool }
		json.Unmarshal(w.hitMap(nil), &m) //nolint:errcheck
		return m.Typing
	}
	// a letter is not the list's until the search is open: the music program's keyboard, or the Rack's, plays with it
	keys(w, "d", "u", " ")
	if sb.se != nil || sb.q != "" || typing() {
		t.Fatalf("a letter opened the search by itself: %v %q", sb.se != nil, sb.q)
	}
	w.input(winEvent{E: "key", K: "f", Meta: true, On: true, X: -1, Y: -1})
	if sb.se == nil || !typing() {
		t.Fatal("Command and F does not open the search")
	}
	keys(w, "Escape")
	if sb.se != nil || typing() {
		t.Fatal("Escape does not leave the search")
	}
	pressAt(t, w, "search", 0)
	if !typing() {
		t.Fatal("the search is open and the page is not told that letters are written")
	}
	keys(w, "d", "u")
	if sb.se == nil || string(sb.se.r) != "DU" || shownNames(sb) != "Dust Pad" {
		t.Fatalf("letters typed in the list: the search (%v) %q -> %s", sb.se != nil, sb.q, shownNames(sb))
	}
	winChecked(t, u, "the search, typed", "win-search-typed")
	keys(w, "s", "x", "Backspace", "t", "Enter")
	if sb.se != nil || sb.q != "dust" || shownNames(sb) != "Dust Pad" {
		t.Fatalf("Enter: the letters stand on the list: %v %q -> %s", sb.se != nil, sb.q, shownNames(sb))
	}
	boxes := winChecked(t, u, "the list, searched", "win-searched-list")
	said := ""
	for _, b := range boxes {
		said += b.s + "|"
	}
	if !strings.Contains(said, `"DUST"`) {
		t.Fatalf("the list does not say what it is searched for: %s", said)
	}
	// SEARCH again: its letters; Escape empties it, and the list is the source's own again
	pressAt(t, w, "search", 0)
	if sb.se == nil || string(sb.se.r) != "DUST" {
		t.Fatal("SEARCH does not open with the letters standing")
	}
	keys(w, "Escape")
	if sb.se != nil || sb.q != "" || u.view != "sounds" || strings.Count(shownNames(sb), ",") != 4 {
		t.Fatalf("Escape in the search: %v %q %q -> %s", sb.se != nil, sb.q, u.view, shownNames(sb))
	}
	// a tag is offered as soon as the letters fit one
	pressAt(t, w, "search", 0)
	keys(w, "p", "a")
	b, tag, ok := sb.swOffer()
	if !ok || tag != "Sounds|Pad" || b.label != "TAG: PAD" {
		t.Fatalf("PA offers %q (%q)", tag, b.label)
	}
	winChecked(t, u, "the search, a tag offered", "win-search-offer")
	pressAt(t, w, "offer", 0)
	if sb.se != nil || !sb.fview || sb.picks["Sounds"] != "Sounds|Pad" || tagFilterGroups[sb.fg] != "Sounds" || sb.q != "" {
		t.Fatalf("the offered tag is not the filter's: %v %v %v %d %q", sb.se != nil, sb.fview, sb.picks, sb.fg, sb.q)
	}
	winChecked(t, u, "the filter from the search", "win-search-to-filter")
}

// COLLECT in a window: the same cards, Favourites first and + NEW COLLECTION;
// a new collection's name typed on the keyboard; COLOUR; the COLLECTIONS
// source with the collections where the banks are.
func TestWindowCollect(t *testing.T) {
	w, u, sb, lib := winTagRig(t)
	cursorOn(sb, "Dust Pad")
	pressAt(t, w, "collect", 0)
	if sb.cv == nil || sb.cv.of.name != "Dust Pad" {
		t.Fatalf("COLLECT opens nothing: %+v", sb.cv)
	}
	winChecked(t, u, "collect, Favourites only", "win-collect-first")
	pressAt(t, w, "card", 0) // the chosen card, pressed: in
	if !lib.store.Index("minijv").isFavourite(soundRef{Source: "user", Name: "Dust Pad"}) {
		t.Fatal("into Favourites, and Favourites is not where every place reads it")
	}
	pressAt(t, w, "card", 1) // + NEW COLLECTION: the name editor
	if u.view != "name" || sb.ed == nil || sb.ed.action != "newcoll" {
		t.Fatalf("+ NEW COLLECTION opens no name editor: %q %+v", u.view, sb.ed)
	}
	winChecked(t, u, "a new collection's name, suggested", "win-collect-name")
	// the keyboard types: the suggestion stands chosen, the first letter (after Shift) replaces it
	keys(w, "Shift", "T", "u", "e", "x", "Backspace", "s")
	if got := string(sb.ed.r); got != "Tues" {
		t.Fatalf("typed: %q", got)
	}
	keys(w, "ArrowLeft", "ArrowLeft", "ArrowLeft", "ArrowLeft", "Delete", "t", "ArrowRight", "ArrowRight", "ArrowRight", " ", "G", "i", "g")
	if got := string(sb.ed.r); got != "tues Gig" {
		t.Fatalf("the caret, Delete and the arrows: %q", got)
	}
	winChecked(t, u, "a new collection's name, typed", "win-collect-typed")
	// a press on the editor's own buttons still works, and the caret follows it
	x, y := float64(3*colW+colW/2), float64(botY+10) // CLEAR
	click(w, x, y, 1)
	keys(w, "G", "i", "g")
	if got := string(sb.ed.r); got != "Gig" {
		t.Fatalf("after CLEAR: %q", got)
	}
	keys(w, "Enter")
	cols := u.h.colls.all()
	if u.view != "sounds" || sb.cv == nil || len(cols) != 2 || cols[1].Name != "Gig" || len(cols[1].Items) != 1 {
		t.Fatalf("Enter: a new collection with the sound in it, back in its cards: %q %+v", u.view, cols)
	}
	winChecked(t, u, "collect, in two", "win-collect-two")
	// a card not chosen is chosen first; COLOUR acts on the chosen one; the chosen one pressed: out
	sb.cv.cur = 0
	pressAt(t, w, "card", 1)
	if sb.cv.cur != 1 || len(u.h.colls.all()[1].Items) != 1 {
		t.Fatal("a press on a card not chosen chooses it and changes nothing")
	}
	was := cols[1].Colour
	pressAt(t, w, "tbtn", 22) // COLOUR
	if got, _ := u.h.colls.get(cols[1].ID); got.Colour == was {
		t.Fatal("COLOUR changed nothing")
	}
	pressAt(t, w, "card", 1)
	if got, _ := u.h.colls.get(cols[1].ID); len(got.Items) != 0 {
		t.Fatal("the chosen card pressed does not take the sound out")
	}
	pressAt(t, w, "card", 1)
	keys(w, "Escape")
	if sb.cv != nil || u.view != "sounds" {
		t.Fatal("Escape does not close COLLECT")
	}
	// the list marks it; COLLECTIONS: the collections where the banks are, one's sounds in the list
	winChecked(t, u, "the list, a row in collections", "win-collect-marks")
	pressAt(t, w, "src", srcFavs)
	if sb.source != srcFavs {
		t.Fatalf("COLLECTIONS: source %d", sb.source)
	}
	winChecked(t, u, "COLLECTIONS", "win-collections")
	pressAt(t, w, "bank", 1)
	if got := shownNames(sb); got != "Dust Pad" || sb.ucoll != 1 {
		t.Fatalf("what Gig holds here: %s (collection %d)", got, sb.ucoll)
	}
	winChecked(t, u, "COLLECTIONS, Gig", "win-collections-gig")
}

// What the pointer's shape is told is where a press does something: the
// filter's values, a card, a button.
func TestWindowSoundsPressShape(t *testing.T) {
	w, u, sb, _ := winTagRig(t)
	cursorOn(sb, "Dust Pad")
	for _, c := range []struct {
		open func()
		what string
	}{
		{func() {}, "filter"},
		{func() { pressAt(t, w, "filter", 0) }, "value"},
		{func() { pressAt(t, w, "filter", 0); pressAt(t, w, "tags", 0) }, "card"},
		{func() { pressAt(t, w, "tbtn", 27); pressAt(t, w, "collect", 0) }, "tbtn"},
	} {
		c.open()
		x, y := at(t, u, c.what, map[bool]int{true: 27, false: 0}[c.what == "tbtn"])
		hit := string(w.hitMap(nil))
		var m struct{ Press [][4]int }
		if err := json.Unmarshal([]byte(hit), &m); err != nil {
			t.Fatal(err)
		}
		in := false
		for _, r := range m.Press {
			if int(x) >= r[0] && int(x) < r[0]+r[2] && int(y) >= r[1] && int(y) < r[1]+r[3] {
				in = true
			}
		}
		if !in {
			t.Errorf("%s at %v, %v: not a place to press in %s", c.what, x, y, hit)
		}
	}
}

// A switch outside the window (the iPad's Panel | Sounds, the Rack dock's Sounds) says what the window shows, whatever it
// shows now: Sounds again leaves the list standing, Panel closes it once and then does nothing. Build 5 on the owner's
// iPad pressed Enter for Sounds, which in the list keeps the sound and closes it: the switch worked the other way round
// from the second time on (2026-12-20).
func TestWindowSoundsSwitchNeverTurnsItBack(t *testing.T) {
	w, u, _ := winBrowser(t)
	kept := make(chan bool, 4)
	stub := soundsKept
	defer func() { soundsKept = stub }()
	soundsKept = func(*soundLib, *device, *soundRef) error { kept <- true; return nil } // (Panel keeps the sound heard: no device here to load it on)
	u.view = "sounds"
	for i := 0; i < 2; i++ {
		w.input(winEvent{E: "sounds", On: true, X: -1, Y: -1})
		if u.view != "sounds" || u.sb == nil {
			t.Fatalf("Sounds pressed while the list shows (%d): the view is %q", i+1, u.view)
		}
	}
	for i := 0; i < 2; i++ {
		w.input(winEvent{E: "sounds", On: false, X: -1, Y: -1})
		if u.view != "chain" || u.sb != nil {
			t.Fatalf("Panel pressed (%d): the view is %q, the list %v", i+1, u.view, u.sb != nil)
		}
	}
	select {
	case <-kept:
	case <-time.After(2 * time.Second):
		t.Fatal("the sound heard was not kept as the list closed")
	}
	select {
	case <-kept:
		t.Fatal("the sound heard was kept twice (want once, as the list closed)")
	case <-time.After(50 * time.Millisecond):
	}
}
