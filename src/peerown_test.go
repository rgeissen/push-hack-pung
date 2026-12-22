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
	if onMove {
		t.Skip("a stack kept from Live or a rack: on a Move the project is Schwung's Set (schwungslots_test.go)")
	}
	peerWorld(t)
	a, b := newDep(t, "Push", true), newDep(t, "Mac", true)
	// (newDep makes the preset library before anything runs: making it again here raced the folder watcher)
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

	// edited later on the Mac: the Push takes the edit, and neither offers
	// it back (the same version on both)
	ownFile(t, b, fat, `{"name":"Fat Brass","state":{"cutoff":0.9}}`, 30*time.Second)
	eventually(t, "the edit reached the Push", func() bool { return strings.Contains(readOwn(a, fat), `"cutoff":0.9`) })
	// edited AGAIN on the Push, with a clock that says earlier (two minutes
	// ago): it is the later edit all the same - the Push had the Mac's edit
	// when it was made - and the Mac takes it. Until 2026-12-01 the wall
	// clock decided, and a Push minutes behind a Mac lost every edit made
	// on it (review: "an older copy replaced a fresh edit for the whole
	// skew"); now the version counts, and the clock only breaks a tie.
	ownFile(t, a, fat, `{"name":"Fat Brass","state":{"cutoff":0.1}}`, 2*time.Minute)
	eventually(t, "the later edit reached the Mac though its clock said earlier", func() bool { return strings.Contains(readOwn(b, fat), `"cutoff":0.1`) })
	never(t, 400*time.Millisecond, "the Mac's older copy came back to the Push", func() bool { return strings.Contains(readOwn(a, fat), `"cutoff":0.9`) })

	// deleted on the Push: it stays away there, and stays on the Mac
	os.Remove(filepath.Join(a.h.dataDir, fat))
	a.pl.sync.kick()
	never(t, 500*time.Millisecond, "a preset the player deleted came back", func() bool { return readOwn(a, fat) != "\x00none" })
	if !strings.Contains(readOwn(b, fat), `"cutoff":0.1`) { // (the latest edit, which the Mac took)
		t.Fatal("the deletion on the Push took the Mac's copy")
	}

	// a stack saved on the Mac is on the Push
	ownFile(t, b, "stacks/Jam.json", `{"pung_stack":2,"name":"Jam"}`, time.Minute)
	eventually(t, "the stack reached the Push", func() bool { return readOwn(a, "stacks/Jam.json") == `{"pung_stack":2,"name":"Jam"}` })
	// and a rack
	ownFile(t, a, "racks/Live.json", `{"pung_stack":2,"name":"Live","host":{"kind":"rack"}}`, time.Minute)
	eventually(t, "the rack reached the Mac", func() bool { return strings.Contains(readOwn(b, "racks/Live.json"), `"rack"`) })

	// which compartments an instrument shows (strips.go): chosen on one, shown on the other
	if err := a.h.setStripChoice("amino", []string{"osc", "fx"}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the chosen strips reached the Mac", func() bool { return strings.Join(b.h.stripChoice("amino"), " ") == "osc fx" })
	if err := b.h.setStripChoice("amino", nil); err != nil {
		t.Fatal(err)
	}
	eventually(t, "and the way back to the maker's view the Push", func() bool { return len(a.h.stripChoice("amino")) == 0 })
	// (and no other player's: what is offered is presets, stacks and collections, never this)
	a.h.netw.scanLibrary()
	for _, kind := range []string{"preset", "stack", "collection"} {
		for _, i := range a.h.netw.library().items(kind) {
			if strings.Contains(i.Name, "amino") {
				t.Fatalf("offered to other players: %+v", i)
			}
		}
	}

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

// A Push whose clock runs five minutes ahead sends a preset; the Mac edits
// it a moment later by its own clock. The Mac's edit is the later one and
// wins on both sides: nothing of the player's is lost to the skew.
func TestAnEditOnTheSlowerClockIsNotLostToTheFasterOne(t *testing.T) {
	peerWorld(t)
	a, b := newDep(t, "Push", true), newDep(t, "Mac", true)
	// (newDep makes the preset library before anything runs: making it again here raced the folder watcher)
	register(t, []*dep{a, b})
	eventually(t, "in step", func() bool { return state(a, b) == "in step" && state(b, a) == "in step" })
	fat := "presets/braids/Fat Brass.json"
	// the Push's clock is ahead: its file says five minutes from now
	ownFile(t, a, fat, `{"name":"Fat Brass","state":{"cutoff":0.5}}`, -5*time.Minute)
	eventually(t, "the preset reached the Mac", func() bool { return strings.Contains(readOwn(b, fat), `"cutoff":0.5`) })
	// the Mac edits it now, by its own clock (earlier than the Push's time)
	ownFile(t, b, fat, `{"name":"Fat Brass","state":{"cutoff":0.8}}`, 0)
	eventually(t, "the Mac's edit reached the Push", func() bool { return strings.Contains(readOwn(a, fat), `"cutoff":0.8`) })
	never(t, 400*time.Millisecond, "the Push's older copy replaced the Mac's edit", func() bool { return strings.Contains(readOwn(b, fat), `"cutoff":0.5`) })
}

// A file edited here between being wanted and landing is not written over
// by the older copy that was on its way.
func TestAnEditMadeWhileAFileLandsIsKept(t *testing.T) {
	peerWorld(t)
	b := newDep(t, "Mac", true)
	fat := "presets/braids/Fat Brass.json"
	p := ownFile(t, b, fat, `{"name":"Fat Brass","state":{"cutoff":0.5}}`, time.Minute)
	b.pl.sync.manifest() // (the manifest knows the file as it is)
	fo, ok := b.pl.sync.folderOf(shareFile{Module: ownPresets, Path: "braids"})
	if !ok {
		t.Fatal("no own presets folder")
	}
	// a part has arrived, as an older edit from the Push; meanwhile the player edits here
	part := filepath.Join(fo.Dir, ".Fat Brass.json.part")
	if err := os.WriteFile(part, []byte(`{"name":"Fat Brass","state":{"cutoff":0.1}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(`{"name":"Fat Brass","state":{"cutoff":0.9}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	// (wanted as the later edit of the file here, as wants decides it: only such a file is written over one)
	older := shareFile{Module: ownPresets, Path: "braids", Name: "Fat Brass.json", Size: 44, Sha: "x", Mod: time.Now().Unix(), Ver: 3}
	b.pl.sync.mu.Lock()
	b.pl.sync.replacing = map[string]bool{older.key(): true}
	b.pl.sync.mu.Unlock()
	if _, _, err := b.pl.sync.takeOwn(fo, older, part, "Push", "p"); err == nil {
		t.Fatal("an older copy was written over the edit made here meanwhile")
	}
	if !strings.Contains(readOwn(b, fat), `"cutoff":0.9`) {
		t.Fatal("the edit made here is gone")
	}
}

// Two sounds saved under one name on two deployments (Schwung names a preset after its instrument, so two Moves save
// "OB-Xd" alike) are two files: each lands beside the other as "Name 2", and neither is lost; a later edit of one of
// them follows its own lineage to its copy, never over the other (the review of 2026-12-09, S2).
func TestTwoSoundsOfOneNameAreBothKept(t *testing.T) {
	peerWorld(t)
	a, b := newDep(t, "Move", true), newDep(t, "Push", true)
	// each saves its own "OB-Xd" before they ever meet
	name, beside := "presets/braids/OB-Xd.json", "presets/braids/OB-Xd 2.json"
	ownFile(t, a, name, `{"name":"OB-Xd","state":{"made":"on the Move"}}`, time.Minute)
	ownFile(t, b, name, `{"name":"OB-Xd","state":{"made":"on the Push"}}`, 0)
	register(t, []*dep{a, b})
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("the Move: %q | %q; the Push: %q | %q", readOwn(a, name), readOwn(a, beside), readOwn(b, name), readOwn(b, beside))
		}
	})
	eventually(t, "both kept on both", func() bool {
		return strings.Contains(readOwn(a, name), "on the Move") && strings.Contains(readOwn(a, beside), "on the Push") &&
			strings.Contains(readOwn(b, name), "on the Push") && strings.Contains(readOwn(b, beside), "on the Move")
	})
	never(t, 500*time.Millisecond, "a third copy, or one replaced", func() bool {
		return readOwn(a, "presets/braids/OB-Xd 3.json") != "\x00none" || !strings.Contains(readOwn(a, name), "on the Move")
	})
	// the Push edits its own: on the Move it replaces the copy of its lineage ("OB-Xd 2"), never the Move's "OB-Xd"
	ownFile(t, b, name, `{"name":"OB-Xd","state":{"made":"on the Push, edited"}}`, -time.Second)
	eventually(t, "the edit reached its copy on the Move", func() bool { return strings.Contains(readOwn(a, beside), "on the Push, edited") })
	never(t, 400*time.Millisecond, "the edit replaced the Move's own", func() bool { return !strings.Contains(readOwn(a, name), "on the Move") })
}

// A preset saved by a program that does not know Pung's block (Schwung's My Presets writes name, module, version and
// state) gets the block it had back, before it travels: its tags and its maker are not lost on every deployment; an
// empty block (every tag taken off in Pung) stays empty (the review of 2026-12-09, S4).
func TestASchwungSaveKeepsPungsOwnPart(t *testing.T) {
	peerWorld(t)
	a := newDep(t, "Move", true)
	fat := "presets/braids/Fat Brass.json"
	ownFile(t, a, fat, `{"name":"Fat Brass","module":"braids","version":1,"state":{"cutoff":0.5},"pung":{"tags":["Pad"],"maker":"Lucy Blake"}}`, time.Minute)
	a.pl.sync.scan()
	// Schwung's Save: its own four fields
	ownFile(t, a, fat, `{"name":"Fat Brass","module":"braids","version":1,"state":{"cutoff":0.7}}`, time.Minute)
	a.pl.sync.scan()
	got := readOwn(a, fat)
	if !strings.Contains(got, `"cutoff":0.7`) || !strings.Contains(got, `"maker":"Lucy Blake"`) || !strings.Contains(got, `"Pad"`) {
		t.Fatalf("after Schwung's save: %s", got)
	}
	// every tag taken off in Pung: the empty block stays as it is
	ownFile(t, a, fat, `{"name":"Fat Brass","module":"braids","version":1,"state":{"cutoff":0.7},"pung":{}}`, time.Minute)
	a.pl.sync.scan()
	ownFile(t, a, fat, `{"name":"Fat Brass","module":"braids","version":1,"state":{"cutoff":0.8}}`, time.Minute)
	a.pl.sync.scan()
	if got := readOwn(a, fat); strings.Contains(got, "Lucy Blake") {
		t.Fatalf("an old block came back over Pung's own empty one: %s", got)
	}
}

// A file taken from a peer keeps its maker's version and lineage across a restart of the Pung that took it. The record
// lived in memory only (a taken file is never hashed again, and the record was written only when something was), so
// the PC's Pung, restarted 24 s after taking a Move Set's companion, met it as a new file: version 1 of a lineage of
// its own, and every later edit from the Move landed beside it on every machine ("Set 2.json", "Set 2 2.json"; seen
// 2026-12-09 while the owner played presets on the Move).
func TestATakenFileKeepsItsLineageOverARestart(t *testing.T) {
	peerWorld(t)
	b := newDep(t, "PC", true)
	os.MkdirAll(filepath.Join(b.h.dataDir, moveSetsDir), 0o755)
	b.pl.sync.scan()
	fo, ok := b.pl.sync.folderOf(shareFile{Module: ownMoveSets, Path: "files"})
	if !ok {
		t.Fatal("no Move Sets folder")
	}
	content := `{"pung_moveset":1,"id":"4f0c6c78-060f-4c71-bf22-8281ed700d06","state":"preset seven"}`
	part := filepath.Join(fo.Dir, ".Set.json.part")
	if err := os.WriteFile(part, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	sha, _, _ := fileSha(part)
	f := shareFile{Module: ownMoveSets, Path: "files", Name: "4f0c6c78-060f-4c71-bf22-8281ed700d06.json", Size: int64(len(content)),
		Sha: sha, Mod: time.Now().Unix(), Ver: 34, Born: strings.Repeat("f7", 32)}
	if _, ok, err := b.pl.sync.takeOwn(fo, f, part, "Move", "m"); !ok || err != nil {
		t.Fatalf("not taken: %v", err)
	}
	// the next start reads the records from the disk, and looks at the folders (a while later: the file is not new)
	old := time.Now().Add(-time.Minute)
	os.Chtimes(filepath.Join(fo.Dir, f.Name), old, old)
	again := newSyncer(b.h, b.pl.ps, b.pl.pn)
	again.scan()
	for _, got := range again.manifest() {
		if got.Name == f.Name {
			if got.Ver != f.Ver || got.Born != f.Born {
				t.Fatalf("after a restart the taken file is version %d of lineage %.8s…; it was version %d of %.8s…", got.Ver, got.Born, f.Ver, f.Born)
			}
		}
	}
	// a Pung whose record of it is lost anyway (taken by 0.13.2, which wrote no such record; a crash): the file was
	// here before this Pung knew it, so its lineage is not known, and the Move's next edit replaces it, as it did
	// before lineages, instead of landing beside it
	lost := newSyncer(b.h, b.pl.ps, b.pl.pn)
	lost.hashes = map[string]hashEntry{} // (as read from a disk that has no record of it)
	lost.scan()
	found := false
	for _, got := range lost.manifest() {
		if got.Name == f.Name {
			found = true
			if got.Born != "" {
				t.Fatalf("a file met with no record was given a lineage of its own (%.8s…)", got.Born)
			}
		}
	}
	if !found {
		t.Fatal("the file is not in the manifest after its record was lost")
	}
	edit := f
	edit.Sha, edit.Size, edit.Ver = strings.Repeat("ab", 32), 99, f.Ver+1
	if w := lost.wants([]shareFile{edit}); len(w) != 1 {
		t.Fatalf("the Move's next edit is not wanted: %v", w)
	}
	lost.mu.Lock()
	_, beside := lost.asCopy[edit.key()]
	replace := lost.replacing[edit.key()]
	lost.mu.Unlock()
	if beside || !replace {
		t.Fatalf("the Move's next edit would land beside the file (beside %v, replacing %v)", beside, replace)
	}
}
