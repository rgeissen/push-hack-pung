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
	// another preset saved over it under the same name: that is not the object
	o := find("Fat Brass")
	p := b.h.netw.takenMap()["preset/"+o.ID].Path
	if p == "" {
		t.Fatal("the taken preset's file is not known")
	}
	if err := os.WriteFile(p, []byte(`{"name":"Fat Brass","module":"free","state":"mine, longer than it was"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if find("Fat Brass").Here {
		t.Error("a preset of the player's own under the taken one's name is called the taken one")
	}
	if _, ok := b.h.netw.takenHere("preset", o.ID); ok {
		t.Error("a file that changed is still called the taken object")
	}
	if name, err := b.h.netw.takeObject(ctx, "preset", o.ID); err != nil || name == "Fat Brass" {
		t.Fatalf("taking it again over the player's own: %q, %v (want a name of its own)", name, err)
	}
	// removed by its player: not here, and it may be taken again
	p = b.h.netw.takenMap()["preset/"+o.ID].Path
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
	// and what was taken is offered on only as itself: its maker's object,
	// under its own id and its maker's name, never the copy as a second one
	b.h.netw.scanLibrary()
	for _, it := range b.h.netw.library().items("preset") {
		if it.Name == "Fat Brass" && (it.ID != o.ID || it.By != "Alex") {
			t.Errorf("B offers what it took as %s by %q (want %s by Alex)", it.ID[:12], it.By, o.ID[:12])
		}
	}
}

// pung.live's index made nothing: an object it names without a maker has no
// maker here, an earlier Pung's "pung.live" is taken back, and a member's
// own answer names it. (Every preset of a player with no "known as" name was
// shown as made by pung.live on a 0.8.3: seen 2026-12-03 on the owner's Push
// and on the seeder, with demo presets.)
func TestTheIndexIsNoMaker(t *testing.T) {
	ix := &netIndex{objs: map[string]*netObject{}}
	now := time.Now()
	id := strings.Repeat("ab", 32)
	it := netLibraryItem{ID: id, Kind: "preset", Name: "Demo Pad", Module: "free"}
	ix.remember([]netLibraryItem{it}, netIndexName, "", netIndexName, now)
	o := ix.objs["preset/"+id]
	if o == nil {
		t.Fatal("the index's answer was not remembered")
	}
	if o.By != "" {
		t.Fatalf("an object the index named without a maker is shown as made by %q", o.By)
	}
	if o.Offers != 1 {
		t.Fatalf("it is held by %d, want the one the index stands for", o.Offers)
	}
	// what a Pung before this wrote down
	o.By = netIndexName
	ix.remember([]netLibraryItem{it}, netIndexName, "", netIndexName, now)
	if o.By != "" {
		t.Fatalf("an earlier Pung's %q stayed", o.By)
	}
	// a member answers: its name, or the start of its fingerprint
	member := strings.Repeat("4e", 32)
	ix.remember([]netLibraryItem{it}, member, "", "", now)
	if o.By != member[:8] {
		t.Fatalf("made by %q, want the member's short id", o.By)
	}
	// and a maker the index does name is the maker
	id2 := strings.Repeat("cd", 32)
	ix.remember([]netLibraryItem{{ID: id2, Kind: "preset", Name: "Named", Module: "free", By: "Alex"}}, netIndexName, "", netIndexName, now)
	if got := ix.objs["preset/"+id2].By; got != "Alex" {
		t.Fatalf("made by %q, want Alex", got)
	}
}
