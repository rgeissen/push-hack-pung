package main

// peerown_test.go: the player's own presets, stacks and racks are their
// other deployments' (peersync.go, ownFolders), with no switch: signed in is
// the one condition (the owner, 2026-12-01). What is held here:
//
//   - a preset saved on one deployment is on the other within the round
//   - an edit made later elsewhere replaces the one here, and the two then
//     say the same of it (no ping-pong); an older edit never replaces
//   - a preset the player deleted on one deployment stays away there
//   - a stack travels the same way
//   - a Pung from before 0.8.0 (no time on its files) never replaces
//     anything, and a folder a deployment does not have is not taken

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func ownFile(t *testing.T, d *dep, rel, content string, ago time.Duration) string {
	t.Helper()
	p := filepath.Join(d.h.dataDir, rel)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-ago)
	os.Chtimes(p, at, at)
	d.pl.sync.kick()
	return p
}

func readOwn(d *dep, rel string) string {
	raw, err := os.ReadFile(filepath.Join(d.h.dataDir, rel))
	if err != nil {
		return "\x00none"
	}
	return string(raw)
}

func TestAPlayersOwnPresetsAndStacksAreTheirOtherDeployments(t *testing.T) {
	peerWorld(t)
	a, b := newDep(t, "Push", true), newDep(t, "Mac", true)
	for _, d := range []*dep{a, b} {
		d.h.sounds = newSoundLib(d.h, filepath.Join(d.h.dataDir, "presets"))
	}
	register(t, []*dep{a, b})
	eventually(t, "in step", func() bool { return state(a, b) == "in step" && state(b, a) == "in step" })

	// a preset saved on the Push is on the Mac
	fat := "presets/braids/Fat Brass.json"
	ownFile(t, a, fat, `{"name":"Fat Brass","state":{"cutoff":0.5}}`, time.Minute)
	eventually(t, "the preset reached the Mac", func() bool { return strings.Contains(readOwn(b, fat), `"cutoff":0.5`) })
	if !fileExists(filepath.Join(b.h.dataDir, "presets/braids/.pung")) {
		t.Fatal("the folder on the Mac has no mark: the sound store would not list it")
	}
	// the Mac's list sees it
	if l, err := b.h.sounds.store.List("braids"); err != nil || len(l) != 1 || !strings.EqualFold(l[0].Name, "Fat Brass") {
		t.Fatalf("the Mac's sound store lists %v (%v)", l, err)
	}

	// edited later on the Mac: the Push takes the edit, and both say the same time of it
	ownFile(t, b, fat, `{"name":"Fat Brass","state":{"cutoff":0.9}}`, 30*time.Second)
	eventually(t, "the edit reached the Push", func() bool { return strings.Contains(readOwn(a, fat), `"cutoff":0.9`) })
	fa, _ := os.Stat(filepath.Join(a.h.dataDir, fat))
	fb, _ := os.Stat(filepath.Join(b.h.dataDir, fat))
	if fa.ModTime().Unix() != fb.ModTime().Unix() {
		t.Fatalf("after the edit the two say different times of it: %v / %v", fa.ModTime(), fb.ModTime())
	}
	// an OLDER edit on the Push never replaces the newer one on the Mac
	ownFile(t, a, fat, `{"name":"Fat Brass","state":{"cutoff":0.1}}`, 2*time.Minute)
	never(t, 400*time.Millisecond, "an older edit replaced a newer one", func() bool { return strings.Contains(readOwn(b, fat), `"cutoff":0.1`) })
	// ... and the Push takes the Mac's newer one back
	eventually(t, "the newer edit is on the Push again", func() bool { return strings.Contains(readOwn(a, fat), `"cutoff":0.9`) })

	// deleted on the Push: it stays away there, and stays on the Mac
	os.Remove(filepath.Join(a.h.dataDir, fat))
	a.pl.sync.kick()
	never(t, 500*time.Millisecond, "a preset the player deleted came back", func() bool { return readOwn(a, fat) != "\x00none" })
	if !strings.Contains(readOwn(b, fat), `"cutoff":0.9`) {
		t.Fatal("the deletion on the Push took the Mac's copy")
	}

	// a stack saved on the Mac is on the Push
	ownFile(t, b, "stacks/Jam.json", `{"pung_stack":2,"name":"Jam"}`, time.Minute)
	eventually(t, "the stack reached the Push", func() bool { return readOwn(a, "stacks/Jam.json") == `{"pung_stack":2,"name":"Jam"}` })
	// and a rack
	ownFile(t, a, "racks/Live.json", `{"pung_stack":2,"name":"Live","host":{"kind":"rack"}}`, time.Minute)
	eventually(t, "the rack reached the Mac", func() bool { return strings.Contains(readOwn(b, "racks/Live.json"), `"rack"`) })

	// a file whose time is in the future (another machine's clock) is
	// offered all the same: it is not "being written"
	ownFile(t, a, "stacks/Ahead.json", `{"pung_stack":2,"name":"Ahead"}`, -time.Hour)
	eventually(t, "a file dated in the future reached the Mac", func() bool { return readOwn(b, "stacks/Ahead.json") != "\x00none" })

	// a file from a Pung before 0.8.0 says no time: it never replaces; a
	// folder this deployment does not have is not taken
	sha := strings.Repeat("ab", 32)
	cur := b.pl.sync.manifest()
	var have shareFile
	for _, f := range cur {
		if f.Module == ownPresets && f.Name == "Fat Brass.json" {
			have = f
		}
	}
	if have.Sha == "" {
		t.Fatal("the Mac's manifest does not name the preset")
	}
	old := shareFile{Module: ownPresets, Path: "braids", Name: "Fat Brass.json", Size: 20, Sha: sha, Mod: 0}
	if w := b.pl.sync.wants([]shareFile{old}); len(w) != 0 {
		t.Fatalf("a file with no time replaced the player's own: %+v", w)
	}
	// a preset of a module this deployment does not have is taken all the
	// same (it is there before the module is); a folder of another kind
	// that it does not have is not
	early := shareFile{Module: ownPresets, Path: "no-such-module-here", Name: "x.json", Size: 20, Sha: sha, Mod: time.Now().Unix()}
	if w := b.pl.sync.wants([]shareFile{early}); len(w) != 1 {
		t.Fatalf("a preset of a module not installed here was refused: %+v", w)
	}
	strange := shareFile{Module: ownStacks, Path: "elsewhere", Name: "x.json", Size: 20, Sha: sha, Mod: time.Now().Unix()}
	if w := b.pl.sync.wants([]shareFile{strange}); len(w) != 0 {
		t.Fatalf("a folder this deployment does not have was taken: %+v", w)
	}
	// but the manifest carries the time, for the others
	if have.Mod == 0 {
		t.Fatal("the manifest says no time of the player's own file")
	}
}

// The same preset on three deployments of one player is one object on the
// network, held by one player; a second player's copy makes it two.
func TestOnePlayersDeploymentsHoldAThingOnce(t *testing.T) {
	netWorld(t)
	d := newDep(t, "Index", true)
	joinNetwork(t, d, "indexer", netShares{Presets: true})
	ix := d.h.netw.index
	object := func(kind, id string) *netObject {
		ix.mu.Lock()
		defer ix.mu.Unlock()
		if o := ix.objs[kind+"/"+id]; o != nil {
			c := *o
			return &c
		}
		return nil
	}
	now := time.Now()
	id := strings.Repeat("ab", 32)
	item := []netLibraryItem{{ID: id, Kind: "preset", Name: "Fat Brass", Module: "braids", Size: 40}}
	ix.remember(item, "push-fp", "Push", "acct-one", now)
	ix.remember(item, "mac-fp", "Mac", "acct-one", now)
	ix.remember(item, "mac2-fp", "Mac 2", "acct-one", now)
	o := object("preset", id)
	if o == nil || o.Offers != 1 || len(o.Members) != 3 {
		t.Fatalf("one player's three deployments: %+v", o)
	}
	ix.remember(item, "other-fp", "Someone", "acct-two", now)
	if o = object("preset", id); o.Offers != 2 {
		t.Fatalf("a second player: %+v", o)
	}
	// a member whose account is not known (an older Pung) counts as itself
	ix.remember(item, "old-fp", "Old", "", now)
	if o = object("preset", id); o.Offers != 3 {
		t.Fatalf("a member without an account: %+v", o)
	}
}
