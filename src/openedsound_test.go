package main

import (
	"strings"
	"testing"
)

// The instrument opens a sound from a file by itself (sound_opened). Save then makes a new preset of the file's name, and
// the preset that was there before, the player's own, is left as it is. What was saved from the file is the device's
// sound as any other, until another file is opened.
func TestSaveNeverWritesAnOpenedSoundOverAnother(t *testing.T) {
	f := sextantLike()
	f.load(3, 1)
	lib, d := bankRig(t, f)
	opened, n := "", 0
	get := lib.stub.get
	lib.stub.get = func(k string) (string, bool) {
		switch k {
		case "sound_opened":
			return opened, true
		case "state":
			if opened != "" {
				return `{"v":3,"opened":"` + opened + `","n":` + strings.Repeat("1", n+1) + `}`, true
			}
		}
		return get(k)
	}
	mine, err := lib.SaveAs(d, "My Own Bass")
	if err != nil {
		t.Fatal(err)
	}
	was, _, _ := lib.store.Read(d.c.module, mine)
	press := func(how, name string) {
		t.Helper()
		q, err := lib.QuickSave(d, false)
		if err != nil || q.How != how || q.Name != name {
			t.Fatalf("Save: %+v %v, want %s %q", q, err, how, name)
		}
		if now, _, _ := lib.store.Read(d.c.module, mine); now != was {
			t.Fatalf("the player's own preset was written over: %s", now)
		}
	}
	opened = "HS Bass Nine.h2p"
	if v := lib.View(d); v.Current != nil {
		t.Fatalf("another sound is in the instrument, and Pung says %+v", v.Current)
	}
	press("new", "HS Bass Nine")
	n++                            // a hand on it
	press("new", "HS Bass Nine 2") // (made of what was brought in: never written over, quicksave.go)
	press("same", "HS Bass Nine 2")
	opened = "FH Pad.h2p"
	if err := lib.Save(d); err == nil {
		t.Fatal("another file's sound was saved over the one before")
	}
	if d.snd.opened != "FH Pad" {
		t.Fatalf("shown as %q", d.snd.opened)
	}
	press("new", "FH Pad")
	if _, meta, _ := lib.store.Read(d.c.module, "FH Pad"); meta == nil || meta.Brought == "" {
		t.Fatalf("it came from a file, and its preset does not say so: %+v", meta)
	}
}

// Which controls Pung looks behind for a sound the instrument opened, and whether a state names a file, however packed
func TestWhatOpensASound(t *testing.T) {
	for k, want := range map[string]bool{"synth:sound_file": true, "synth:sound_next": true, "synth:state_smooth": true, "synth:state": true, "synth:cutoff": false, "sound_level": false, "fx1:mix": false} {
		if got := opensSounds(k); got != want {
			t.Errorf("%s: %v", k, got)
		}
	}
	for st, want := range map[string]bool{`{"v":3,"opened":"A \"B\".h2p"}`: true, `{"synth":{"state":"{\"opened\": \"A \\\"B\\\".h2p\"}"}}`: true, `{"opened":"A.h2p"}`: false, `{}`: false} {
		if got := namesFile(st, `A "B".h2p`); got != want {
			t.Errorf("%s: %v", st, got)
		}
	}
}
