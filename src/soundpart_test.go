package main

import (
	"strings"
	"testing"
	"time"
)

// layered: the tests' instrument with a part: it says which part waits, takes a sound into it and gives it
type layered struct {
	*bankSynth
	arm   string // "", "take", "give"
	layer string // what the second layer holds
	done  int
	whole []string // every state put in whole
}

func (l *layered) get(k string) (string, bool) {
	switch k {
	case "sound_part":
		if l.arm == "" {
			return "", true
		}
		return "ly_state|Layer B|" + l.arm, true
	case "ly_state":
		return `{"layer":"` + l.layer + `"}`, true
	}
	return l.bankSynth.get(k)
}

func (l *layered) set(k, v string) {
	switch k {
	case "ly_state":
		l.layer = v
	case "sound_part_done":
		l.arm = ""
		l.done++
	case "state":
		l.whole = append(l.whole, v)
		l.bankSynth.set(k, v)
	default:
		l.bankSynth.set(k, v)
	}
}

func partRig(t *testing.T) (*soundLib, *device, *layered) {
	t.Helper()
	l := &layered{bankSynth: sextantLike()}
	lib, d := bankRig(t, l.bankSynth)
	lib.stub.get, lib.stub.set = l.get, l.set
	if err := lib.Open(d); err != nil {
		t.Fatal(err)
	}
	return lib, d, l
}

// A layer that waits is filled from a sound of the player's, and the device stays the sound it was.
func TestASoundOfTheLibraryFillsAPartThatWaits(t *testing.T) {
	lib, d, l := partRig(t)
	if _, err := lib.store.SaveAs("sextant", "Mine", `{"B":1,"P":2,"N":"Mine"}`, &pungMeta{}); err != nil {
		t.Fatal(err)
	}
	if err := lib.Keep(d, &soundRef{Source: "factory", Bank: "Motion", Index: 1}); err != nil {
		t.Fatal(err)
	}
	d.snd.mu.Lock()
	was := *d.snd.current
	d.snd.mu.Unlock()
	wholes := len(l.whole)
	l.arm = "take"
	if err := lib.Keep(d, &soundRef{Source: "user", Name: "Mine"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(l.layer, `"N":"Mine"`) {
		t.Fatalf("the layer did not get the sound: %q", l.layer)
	}
	if len(l.whole) != wholes {
		t.Fatalf("the whole sound was replaced: %v", l.whole[wholes:])
	}
	d.snd.mu.Lock()
	now := *d.snd.current
	d.snd.mu.Unlock()
	if now != was {
		t.Fatalf("the device became %+v, it was %+v", now, was)
	}
	if l.arm != "" || l.done != 1 {
		t.Fatalf("the part still waits (%q, told %d times)", l.arm, l.done)
	}
	// one of the instrument's own list, of the bank that is open: by its number
	l.arm = "take"
	if err := lib.Keep(d, &soundRef{Source: "factory", Bank: "Motion", Index: 2}); err != nil {
		t.Fatal(err)
	}
	if l.layer != "factory:2" {
		t.Fatalf("a sound of the list: the layer got %q", l.layer)
	}
	// of another bank: refused, and nothing changes
	l.arm, l.layer = "take", "as it was"
	if err := lib.Open(d); err != nil { // (the library is opened, a sound tried, and left)
		t.Fatal(err)
	}
	lib.Try(d, soundRef{Source: "factory", Bank: "Keys", Index: 0})
	time.Sleep(100 * time.Millisecond)
	lib.Cancel(d)
	if l.layer != "as it was" {
		t.Fatalf("a sound of another bank went in: %q", l.layer)
	}
	if l.arm != "" {
		t.Fatal("left without keeping: the part still waits")
	}
}

// Tried and left: the whole sound comes back as it was, and the part waits no longer.
func TestAPartTriedAndLeftIsPutBack(t *testing.T) {
	lib, d, l := partRig(t)
	if _, err := lib.store.SaveAs("sextant", "Mine", `{"B":1,"P":2,"N":"Mine"}`, &pungMeta{}); err != nil {
		t.Fatal(err)
	}
	before, _ := l.bankSynth.get("state")
	l.arm = "take"
	lib.Try(d, soundRef{Source: "user", Name: "Mine"})
	for i := 0; i < 400 && !strings.Contains(l.layer, "Mine"); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(l.layer, "Mine") {
		t.Fatal("the sound tried did not reach the layer")
	}
	lib.Cancel(d)
	if len(l.whole) == 0 || l.whole[len(l.whole)-1] != before {
		t.Fatalf("leaving did not put the whole sound back: %v", l.whole)
	}
	if l.arm != "" {
		t.Fatal("the part still waits")
	}
}

// A sound of the network is not taken into a part.
func TestANetworkSoundFillsNoPart(t *testing.T) {
	lib, d, l := partRig(t)
	l.arm, l.layer = "take", "as it was"
	if err := lib.load(d, soundRef{Source: "network", Name: "x"}, d.snd.gen); err != errPartNetwork {
		t.Fatalf("got %v", err)
	}
	if l.layer != "as it was" {
		t.Fatal("it went in")
	}
}

// A part that waits to be given is saved as a new sound, by every way of saving, and the device stays what it was.
func TestAPartThatWaitsIsSavedAsASoundOfItsOwn(t *testing.T) {
	for _, how := range []string{"save as", "save", "one press"} {
		lib, d, l := partRig(t)
		if _, err := lib.SaveAs(d, "Whole"); err != nil {
			t.Fatal(err)
		}
		whole, _, _ := lib.store.Read("sextant", "Whole")
		l.layer, l.arm = "only this", "give"
		var name string
		var err error
		switch how {
		case "save as":
			name, err = lib.SaveAs(d, "")
		case "save":
			err = lib.Save(d)
			name = "Whole Layer B"
		default:
			var q quickSaved
			q, err = lib.QuickSave(d, false)
			name = q.Name
		}
		if err != nil {
			t.Fatalf("%s: %v", how, err)
		}
		if name != "Whole Layer B" {
			t.Fatalf("%s: called %q", how, name)
		}
		st, meta, err := lib.store.Read("sextant", name)
		if err != nil || st != `{"layer":"only this"}` {
			t.Fatalf("%s: the new sound holds %q (%v)", how, st, err)
		}
		if meta == nil || meta.From == nil || meta.From.Name != "Whole" {
			t.Fatalf("%s: it does not say what it is a part of: %+v", how, meta)
		}
		if again, _, _ := lib.store.Read("sextant", "Whole"); again != whole {
			t.Fatalf("%s: the sound it is a part of was written over", how)
		}
		d.snd.mu.Lock()
		cur := d.snd.current
		d.snd.mu.Unlock()
		if cur == nil || cur.Name != "Whole" {
			t.Fatalf("%s: the device became %+v", how, cur)
		}
		if l.arm != "" {
			t.Fatalf("%s: the part still waits", how)
		}
	}
}

// An instrument that knows nothing of parts is loaded and saved as ever.
func TestAnInstrumentWithoutPartsIsAsEver(t *testing.T) {
	f := sextantLike()
	lib, d := bankRig(t, f)
	if err := lib.Open(d); err != nil {
		t.Fatal(err)
	}
	if lib.part(d) != nil {
		t.Fatal("a part where there is none")
	}
	if _, err := lib.SaveAs(d, "Plain"); err != nil {
		t.Fatal(err)
	}
	if err := lib.Keep(d, &soundRef{Source: "user", Name: "Plain"}); err != nil {
		t.Fatal(err)
	}
	d.snd.mu.Lock()
	cur := d.snd.current
	d.snd.mu.Unlock()
	if cur == nil || cur.Name != "Plain" {
		t.Fatalf("%+v", cur)
	}
}
