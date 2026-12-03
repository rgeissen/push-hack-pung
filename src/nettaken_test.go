package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A preset and a stack a player took are here from then on: the browser
// says so, and the same press again makes no second copy. Before, the file
// a taken object became was neither the object's bytes nor in the offer
// index, so nothing called it here: the page offered it again and each
// press made "Name 2" (found 2026-12-03, two players on a stage). A player
// who removes the file may take it again.
func TestWhatWasTakenIsHere(t *testing.T) {
	netWorld(t)
	a, b := newDep(t, "A", true), newDep(t, "B", true)
	joinNetwork(t, a, "Alex", netShares{Stacks: true, Presets: true})
	joinNetwork(t, b, "Bo", netShares{Stacks: true, Presets: true})
	givePreset(t, a, "free", "Fat Brass")
	giveStack(t, a, "Evening", []string{"free"})
	meet(t, a, b)
	meet(t, b, a)
	greetBoth(t, a, b)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a.h.netw.sayRound(ctx)
	b.h.netw.sayRound(ctx)

	find := func(name string) netObject {
		for _, o := range netObjects(t, b) {
			if o.Name == name {
				return o
			}
		}
		return netObject{}
	}
	files := func(dir, has string) []string {
		var out []string
		filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error { //nolint:errcheck
			if err == nil && !fi.IsDir() && strings.Contains(filepath.Base(p), has) && strings.HasSuffix(p, ".json") &&
				!strings.Contains(p, string(filepath.Separator)+"network"+string(filepath.Separator)) {
				out = append(out, p)
			}
			return nil
		})
		return out
	}
	for _, name := range []string{"Fat Brass", "Evening"} {
		o := find(name)
		if o.ID == "" {
			t.Fatalf("B cannot see %s", name)
		}
		if o.Here {
			t.Fatalf("%s is called here on B before B took it", name)
		}
		if _, err := b.h.netw.takeObject(ctx, o.Kind, o.ID); err != nil {
			t.Fatalf("B takes %s: %v", name, err)
		}
		if !find(name).Here {
			t.Errorf("%s was taken, and B's browser does not call it here", name)
		}
		// the same press again
		again, err := b.h.netw.takeObject(ctx, o.Kind, o.ID)
		if err != nil {
			t.Fatalf("B presses %s a second time: %v", name, err)
		}
		if again != name {
			t.Errorf("the second press answered %q, want the one that is here", again)
		}
		got := append(files(b.h.dataDir, name), files(b.h.sounds.store.root, name)...)
		seen := map[string]bool{}
		n := 0
		for _, p := range got {
			if !seen[p] {
				seen[p] = true
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s is on B %d times after two presses: %v", name, n, got)
		}
	}
	// a restart keeps it (the note is a file)
	b.h.netw.adMu.Lock()
	b.h.netw.taken = nil
	b.h.netw.adMu.Unlock()
	if !find("Fat Brass").Here {
		t.Error("after a restart the taken preset is not called here")
	}
	// removed by its player: not here, and it may be taken again
	o := find("Fat Brass")
	p, ok := b.h.netw.takenHere("preset", o.ID)
	if !ok {
		t.Fatal("the taken preset's file is not known")
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if find("Fat Brass").Here {
		t.Error("its file is gone, and the browser still calls it here")
	}
	if _, err := b.h.netw.takeObject(ctx, "preset", o.ID); err != nil {
		t.Fatalf("taking it again after removing it: %v", err)
	}
	if !find("Fat Brass").Here {
		t.Error("taken again, and not called here")
	}
	// and what was taken is still not offered on
	b.h.netw.scanLibrary()
	for _, it := range b.h.netw.library().items("preset") {
		if it.Name == "Fat Brass" {
			t.Error("B offers on what it took")
		}
	}
}
