package main

import (
	"strings"
	"testing"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// Save in one press (quicksave.go), rule by rule, on an instrument that answers as a real one does.
func TestSaveInOnePress(t *testing.T) {
	f := sextantLike()
	lib, d := bankRig(t, f)
	lib.h.sounds = lib
	save := func(how, name string) {
		t.Helper()
		q, err := lib.QuickSave(d, false)
		if err != nil || q.How != how || q.Name != name || !strings.Contains(q.Says, name) {
			t.Fatalf("Save: %+v %v, want %s %q", q, err, how, name)
		}
		next := ""
		for _, n := range q.Next {
			next += n.Do + " "
		}
		if want := map[string]string{"new": "rename undo ", "over": "both undo ", "same": "copy "}[how]; next != want {
			t.Fatalf("after %s: %q, want %q", how, next, want)
		}
	}
	kept := func(want ...string) {
		t.Helper()
		var got []string
		list, _ := lib.store.List("sextant")
		for _, s := range list {
			got = append(got, s.Name)
		}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("kept: %v, want %v", got, want)
		}
	}
	state := func(name string) string {
		t.Helper()
		st, _, err := lib.store.Read("sextant", name)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}

	// nobody chose the sound it stands on: it has the instrument's name for it, and a second press finds nothing new
	save("new", "Tidal Engine")
	save("same", "Tidal Engine")
	kept("Tidal Engine")

	// a factory sound: unchanged nothing is written, changed it is a new preset and the one of that name stays
	if err := lib.Open(d); err != nil {
		t.Fatal(err)
	}
	if err := lib.Keep(d, &soundRef{Source: "factory", Index: 1}); err != nil {
		t.Fatal(err)
	}
	save("same", "Broken Satellite")
	kept("Tidal Engine")
	f.at = 41
	save("new", "Broken Satellite")
	kept("Broken Satellite", "Tidal Engine")

	// the player's own, changed: over it, and Undo has it as it was while the sound heard stays
	first := state("Broken Satellite")
	f.at = 42
	save("over", "Broken Satellite")
	if state("Broken Satellite") == first {
		t.Fatal("saved over, and the file is what it was")
	}
	if q, err := lib.Unsave(d, false); err != nil || q.How != "undone" {
		t.Fatal(q, err)
	}
	if state("Broken Satellite") != first || f.at != 42 || !lib.Edited(d) {
		t.Fatal("Undo: the preset is not as it was, or what is heard changed, or the device does not say it is changed")
	}
	if _, err := lib.Unsave(d, false); err == nil {
		t.Fatal("undone twice")
	}
	// Keep both
	save("over", "Broken Satellite")
	if q, err := lib.Unsave(d, true); err != nil || q.Name != "Broken Satellite 2" {
		t.Fatal(q, err)
	}
	if state("Broken Satellite") != first || state("Broken Satellite 2") == first {
		t.Fatal("Keep both: one of the two is not itself")
	}
	kept("Broken Satellite", "Broken Satellite 2", "Tidal Engine")

	// a new one taken back is gone, and the device is the sound it was
	f.at = 43
	if _, err := lib.QuickSave(d, true); err != nil {
		t.Fatal(err)
	}
	kept("Broken Satellite", "Broken Satellite 2", "Broken Satellite 2 2", "Tidal Engine")
	if _, err := lib.Unsave(d, false); err != nil {
		t.Fatal(err)
	}
	kept("Broken Satellite", "Broken Satellite 2", "Tidal Engine")
	if c := d.snd.current; c == nil || c.Name != "Broken Satellite 2" {
		t.Fatalf("after Undo the device is %+v", c)
	}
}

// What another made, or a file that was brought in, is never written over by one press.
func TestSaveNeverWritesOverAnothersPreset(t *testing.T) {
	for _, m := range []*pungMeta{{TakenID: "x", TakenState: "y"}, {Brought: homeFile}, {Maker: "Alan Yu"}} {
		f := sextantLike()
		lib, d := bankRig(t, f)
		lib.h.sounds = lib
		if _, err := lib.store.SaveAs("sextant", "Theirs", `{"B":3,"P":2,"N":"Theirs"}`, m); err != nil {
			t.Fatal(err)
		}
		if err := lib.Open(d); err != nil {
			t.Fatal(err)
		}
		if err := lib.Keep(d, &soundRef{Source: "user", Name: "Theirs"}); err != nil {
			t.Fatal(err)
		}
		f.at = 9
		q, err := lib.QuickSave(d, false)
		if err != nil || q.How != "new" || q.Name != "Theirs 2" {
			t.Fatalf("%+v: %+v %v", m, q, err)
		}
		if st, _, _ := lib.store.Read("sextant", "Theirs"); !strings.Contains(st, `"P":2`) {
			t.Fatalf("written over: %s", st)
		}
		if _, meta, _ := lib.store.Read("sextant", "Theirs 2"); m.Brought != "" && (meta == nil || meta.Brought == "") {
			t.Fatal("a preset made of one that was brought in does not say so")
		}
	}
}

// A save another Pung (or the player, elsewhere) has written over since is not taken back.
func TestUndoLeavesALaterEditAlone(t *testing.T) {
	f := sextantLike()
	lib, d := bankRig(t, f)
	if _, err := lib.QuickSave(d, false); err != nil {
		t.Fatal(err)
	}
	if err := lib.store.Save("sextant", "Tidal Engine", `{"B":0,"P":5,"N":"later"}`, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Unsave(d, false); err == nil {
		t.Fatal("a later edit was thrown away")
	}
	if st, _, err := lib.store.Read("sextant", "Tidal Engine"); err != nil || !strings.Contains(st, "later") {
		t.Fatal(st, err)
	}
}

// Saved while a sound is tried in the list: it is that sound, the list is gone, and closing it brings nothing back.
func TestSaveWhileASoundIsTried(t *testing.T) {
	f := sextantLike()
	lib, d := bankRig(t, f)
	lib.h.sounds = lib
	u := &surface{touched: -1, peekEnc: -1, vals: map[string]string{}, view: "sounds", h: lib.h}
	lib.h.ui = u
	u.sb = &sbState{dev: d, source: srcFactory}
	if err := lib.Open(d); err != nil {
		t.Fatal(err)
	}
	lib.Try(d, soundRef{Source: "factory", Index: 2})
	q, err := lib.QuickSave(d, true)
	if err != nil || q.Name != "Pulse Garden" {
		t.Fatalf("%+v %v", q, err)
	}
	if u.sb != nil || u.view != "chain" {
		t.Fatal("the list still stands: closing it would load its sound over the one saved")
	}
	lib.Cancel(d)
	if f.at != 2 || d.snd.current.Name != "Pulse Garden" {
		t.Fatalf("the sound from before came back: %d, %+v", f.at, d.snd.current)
	}
}

// "Init" is no name for a sound a player made.
func TestASavedSoundHasAName(t *testing.T) {
	for _, n := range []string{"", "Init", "INIT VOICE", "-init-", "Default 1", "Preset 12", "Patch", "---", "007", "New Sound"} {
		if !noName(n) {
			t.Errorf("%q passes for a name", n)
		}
	}
	for _, n := range []string{"Initiation", "Default Mode Network", "Soundtrack", "Bass 1", "Voice of Reason", "Broken Satellite", "808", "New Order"} {
		if n != "808" && noName(n) {
			t.Errorf("%q does not", n)
		}
	}
	f := sextantLike()
	f.sounds[3][0] = "Init"
	f.load(3, 0)
	lib, d := bankRig(t, f)
	q, err := lib.QuickSave(d, false)
	if err != nil || q.How != "new" || noName(q.Name) || len(strings.Fields(q.Name)) != 2 {
		t.Fatalf("%+v %v", q, err)
	}
}

// The owner's rule of 2026-12-23, asked of what the network is really offered: a preset saved with a change travels
// whatever it was made of, except imported files and emulators. A copy with nothing changed does not.
func TestAChangedPresetTravelsWhateverItWasMadeOf(t *testing.T) {
	w := newHoldWorld(t) // (Bo has taken Alex's preset)
	d := w.b
	lib := d.h.sounds
	f := sextantLike()
	lib.stub = &soundStub{pl: presetList{List: "preset", Count: "preset_count", Name: "preset_name", Bulk: "preset_names", NameAt: "preset_name_%d",
		BankItems: "bank_list", BankSelect: "bank_select"}, get: f.get, set: f.set}
	on := func(module string, r soundRef) *device {
		t.Helper()
		dv := &device{c: &sclass{Class: &livedevice.Class{Name: module}, module: module}, s: &Slot{}}
		if err := lib.Open(dv); err != nil {
			t.Fatal(err)
		}
		if err := lib.Keep(dv, &r); err != nil {
			t.Fatal(err)
		}
		return dv
	}
	save := func(dv *device, again bool) string {
		t.Helper()
		q, err := lib.QuickSave(dv, again)
		if err != nil {
			t.Fatal(err)
		}
		return q.Name
	}
	travels := func(what, module, name string, want bool) {
		t.Helper()
		d.h.netw.scanLibrary()
		got := false
		for _, it := range d.h.netw.library().items("preset") {
			got = got || it.Module == module && it.Name == name
		}
		if got != want {
			t.Errorf("%s (%q): offered to other players %v, want %v", what, name, got, want)
		}
	}
	// (the instrument takes bank files of its player's: a sound of a bank it does not ship stays home, changed or not)
	dv0 := on("free", soundRef{Source: "factory", Bank: "Motion", Index: 3})
	f.at = 99
	travels("a sound of a bank file of the player's, changed", "free", save(dv0, false), false)
	ownBanks["free"] = map[string][]string{"Motion": nil}
	t.Cleanup(func() { delete(ownBanks, "free") })
	n := 100
	change := func() { n++; f.at = n }

	// a factory sound
	dv := on("free", soundRef{Source: "factory", Bank: "Motion", Index: 1})
	travels("a factory sound, copied", "free", save(dv, true), false)
	dv = on("free", soundRef{Source: "factory", Bank: "Motion", Index: 2})
	change()
	own := save(dv, false)
	travels("a factory sound, changed", "free", own, true)
	// the player's own
	same := save(dv, true)
	travels("the player's own, copied", "free", same, false)
	change()
	if save(dv, false) != same {
		t.Fatal("the copy was not saved over")
	}
	travels("the copy, changed", "free", same, true)
	// one taken from the network
	dv = on("free", soundRef{Source: "user", Name: w.presetCopy})
	travels("one taken from the network, copied", "free", save(dv, true), false)
	dv = on("free", soundRef{Source: "user", Name: w.presetCopy})
	change()
	travels("one taken from the network, changed", "free", save(dv, false), true)
	// an imported file, changed as much as one likes, and what is made of that in turn
	if _, err := lib.store.SaveAs("free", "Bought", `{"B":0,"P":3,"N":"Bought"}`, d.h.broughtIn(nil)); err != nil {
		t.Fatal(err)
	}
	dv = on("free", soundRef{Source: "user", Name: "Bought"})
	change()
	next := save(dv, false)
	travels("an imported file, changed", "free", next, false)
	change()
	travels("and changed again", "free", save(dv, false), false)
	// an emulator's
	dv = on("emu", soundRef{Source: "factory", Bank: "Motion", Index: 0})
	change()
	travels("an emulator's, changed", "emu", save(dv, false), false)
}

// The Push's Save, press by press (sounds_view.go, saveButton): once saves, again soon after asks for the name, Shift takes
// it back; where nothing changed nothing is written, and the next press saves again rather than asking for a name. And the
// Save in a device's panel (saveOrBack), which is Undo for as long.
func TestTheSaveButtonPressByPress(t *testing.T) {
	f := sextantLike()
	lib, d := bankRig(t, f)
	lib.h.sounds = lib
	view := func() *surface {
		return &surface{h: lib.h, win: d, view: "chain", touched: -1, peekEnc: -1, liveReady: true, liveWritable: true,
			meta: map[string]*compMeta{}, vals: map[string]string{}}
	}
	presets := func() string {
		var out []string
		list, _ := lib.store.List("sextant")
		for _, s := range list {
			out = append(out, s.Name)
		}
		return strings.Join(out, ",")
	}
	u := view()
	press := func(shift bool, want func() bool, what string) {
		t.Helper()
		u.mu.Lock()
		u.shift, u.toast = shift, ""
		u.saveButton()
		u.mu.Unlock()
		for i := 0; i < 400; i++ {
			u.mu.Lock()
			ok := want()
			u.mu.Unlock()
			if ok {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("%s: toast %q, view %q, kept %s", what, u.toast, u.view, presets())
	}
	said := func(s string) func() bool { return func() bool { return strings.Contains(u.toast, s) } }

	press(false, said("SAVED AS TIDAL ENGINE"), "Save")
	if presets() != "Tidal Engine" {
		t.Fatalf("kept: %s", presets())
	}
	// Shift + Save, soon: taken back
	press(true, said("IS NOT KEPT"), "Shift + Save")
	if presets() != "" {
		t.Fatalf("after Undo: %s", presets())
	}
	// Save, and Save again: its name
	press(false, said("SAVED AS TIDAL ENGINE"), "Save")
	press(false, func() bool {
		return u.view == "name" && u.sb != nil && u.sb.ed != nil && u.sb.ed.action == "rename" && u.sb.ed.of == "Tidal Engine"
	}, "Save again")

	// nothing changed: said, nothing written, and a press after it does not ask for a name
	u = view()
	press(false, said("HAS NOT CHANGED"), "Save, unchanged")
	press(false, said("HAS NOT CHANGED"), "and again")
	if presets() != "Tidal Engine" || u.view != "chain" {
		t.Fatalf("kept %s, view %s", presets(), u.view)
	}
	// later than that, Save saves: no name is asked, and nothing is taken back
	f.at = 41
	press(false, said("SAVED OVER TIDAL ENGINE"), "Save, changed")
	u.mu.Lock()
	u.saved.at = time.Now().Add(-saveSoon - time.Second)
	u.mu.Unlock()
	press(false, said("HAS NOT CHANGED"), "Save, much later")

	// the panel's button: Save, then Undo while the way back stands
	u = view()
	f.at = 42
	tag := func(want, says string) {
		t.Helper()
		u.mu.Lock()
		if got := u.saveSays(); got != want {
			t.Fatalf("the button says %s, not %s", got, want)
		}
		u.toast = ""
		u.saveOrBack()
		u.mu.Unlock()
		for i := 0; i < 400; i++ {
			u.mu.Lock()
			ok := strings.Contains(u.toast, says)
			u.mu.Unlock()
			if ok {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("%s: %q", want, u.toast)
	}
	tag("Save", "SAVED OVER TIDAL ENGINE")
	tag("Undo", "IS AS IT WAS")
	if u.mu.Lock(); u.saveSays() != "Save" {
		t.Fatal("still Undo after it was undone")
	}
	u.mu.Unlock()
}
