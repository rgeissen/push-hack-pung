package main

import (
	"image"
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
		{scrW - 20, swFootY + 6, "fav", 0}, {300, swFootY + 6, "", -1}, {20, 6, "", -1}, {swGridX + 20, 6, "", -1},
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
	if hit := string(w.hitMap()); !strings.Contains(hit, `"press":[[`) {
		t.Fatalf("the pointer's shape is not told where the tag is: %s", hit)
	}
	w.input(winEvent{E: "leave", X: -1, Y: -1})
	u.mu.Lock()
	shown = u.tagShown()
	u.mu.Unlock()
	if shown {
		t.Fatal("the pointer left the window: the tag goes")
	}
	if hit := string(w.hitMap()); !strings.Contains(hit, `"press":[]`) {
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
