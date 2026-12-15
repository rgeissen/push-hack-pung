package main

// A collection coming in (nettake.go): a holder's "later" is waited for, a
// collection taken partly is completed by the next press, a bank is credited
// to its presets' maker, and the page can count it in. Found on the owner's
// Move on 2026-12-08: Lucy Blake's Bank 3 came with 102 of its 125 presets,
// pressing again changed nothing, and the bank was credited to the seeder's
// fingerprint.

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"
)

// bankWorld: Alex offers a shared collection of n presets for "free", each
// made by maker (Alex's own where maker is ""); Bo has met Alex
func bankWorld(t *testing.T, n int, maker string) (a, b *dep, bankID string) {
	t.Helper()
	netWorld(t)
	a, b = newDep(t, "A", true), newDep(t, "B", true)
	joinNetwork(t, a, "Alex", bothKinds())
	joinNetwork(t, b, "Bo", bothKinds())
	col, err := a.h.colls.create("Bank Three", "orange")
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= n; i++ {
		name := fmt.Sprintf("Bank Preset %02d", i)
		meta := madeMeta(a) // (saved in Pung: what is offered to others, origin.go)
		if maker != "" {
			meta.Maker = maker
		}
		if _, err := a.h.sounds.store.SaveAs("free", name, fmt.Sprintf(`{"cutoff":0.%02d}`, i), meta); err != nil {
			t.Fatal(err)
		}
		if err := a.h.colls.put(col.ID, collItem{Kind: "preset", Module: "free", Name: name}, true); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.h.colls.share(col.ID, true); err != nil {
		t.Fatal(err)
	}
	a.h.netw.scanLibrary()
	acquaint(t, a, b)
	for _, o := range netObjects(t, b) {
		if o.Kind == kindCollection && o.Name == "Bank Three" {
			bankID = o.ID
		}
	}
	if bankID == "" {
		t.Fatal("Bo does not see the bank")
	}
	// (what A's player just made is read and said a moment after their hand is still - netloop.go, libraryChanged.
	// Tests of this world take files away behind A's back, as a disk would lose them: after that reading, not
	// under it, or A offers the collection anew without them and under another id.)
	time.Sleep(5 * netChangedIn)
	return a, b, bankID
}

// setFor: a package variable set for one test and put back after it
func setFor[T any](t *testing.T, v *T, to T) {
	was := *v
	*v = to
	t.Cleanup(func() { *v = was })
}

// A holder that answers a member only so many times a minute says when to
// come back, and the taker waits and goes on: every preset comes, none is
// counted as missed. (Before: the 121st and every one after it were missed.)
func TestAHolderSaysLaterAndTheTakerWaits(t *testing.T) {
	netWorld(t)
	setFor(t, &netRound, time.Hour) // (the members' own rounds would share the tiny allowance below)
	_, b, id := bankWorld(t, 12, "")
	setFor(t, &netAskBurst, 5)
	setFor(t, &netAskEvery, 1500*time.Millisecond)
	setFor(t, &netWaitMost, 5*time.Second)

	var saw sync.Map
	stop := make(chan struct{})
	go func() {
		for {
			select {
			case <-stop:
				return
			case <-time.After(20 * time.Millisecond):
			}
			for _, j := range b.h.netw.takeProgress(id) {
				saw.Store(j.State, true)
			}
		}
	}()
	name, missed, err := b.h.netw.takeCollectionJob(id)
	close(stop)
	if err != nil {
		t.Fatalf("taking the bank: %v", err)
	}
	if len(missed) != 0 {
		t.Fatalf("a holder's \"later\" lost %d presets: %v", len(missed), missed)
	}
	if _, ok := saw.Load("waiting"); !ok {
		t.Fatal("the holder was never asked too often: the test does not test the wait")
	}
	col, ok := b.h.netw.takenCollection(id)
	if !ok || len(col.Items) != 12 || col.Name != name {
		t.Fatalf("Bo's collection: %+v (want 12 presets, named %q)", col, name)
	}
	j := b.h.netw.takeProgress(id)
	if len(j) != 1 || j[0].State != "done" || j[0].Total != 12 || j[0].Done != 12 {
		t.Fatalf("the page is told %+v, want done, 12 of 12", j)
	}
}

// A collection taken partly is completed by the next press: the same
// collection (renamed by its player meanwhile), the presets that were
// missing and nothing twice. Until it is complete the network's page says
// how many are missing.
func TestAPartlyTakenCollectionIsCompletedByTheNextPress(t *testing.T) {
	a, b, id := bankWorld(t, 10, "")
	// three presets cannot be had the first time: their holder has them in
	// its offer and not on its disk for a moment (a holder that sends OTHER
	// bytes is a liar and is not asked again: fetchItemFrom)
	type gone struct {
		path string
		raw  []byte
	}
	var away []gone
	for _, it := range a.h.netw.library().items("preset") {
		for _, n := range []string{"Bank Preset 03", "Bank Preset 07", "Bank Preset 09"} {
			if it.Name == n {
				raw, _ := os.ReadFile(it.path)
				away = append(away, gone{it.path, raw})
				os.Remove(it.path) //nolint:errcheck
			}
		}
	}
	if len(away) != 3 {
		t.Fatalf("%d of the three presets found at Alex's", len(away))
	}
	_, missed, err := b.h.netw.takeCollectionJob(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(missed) != 3 {
		t.Fatalf("missed %v, want the three", missed)
	}
	col, ok := b.h.netw.takenCollection(id)
	if !ok || len(col.Items) != 7 {
		t.Fatalf("after the first press Bo's collection holds %d presets, want 7", len(col.Items))
	}
	o := findCollection(t, b, "Bank Three")
	if !o.Here || o.Missing != 3 {
		t.Fatalf("the page shows the bank here=%v missing=%d, want here and 3 missing", o.Here, o.Missing)
	}
	// its player renames it meanwhile
	if _, err := b.h.colls.edit(col.ID, func(c *collection) error { c.Name = "Bo's Bank"; return nil }); err != nil {
		t.Fatal(err)
	}

	// the holder can give them now; the next press brings them
	for _, g := range away {
		if err := os.WriteFile(g.path, g.raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	name, missed, err := b.h.netw.takeCollectionJob(id)
	if err != nil || len(missed) != 0 {
		t.Fatalf("the second press: %v, missed %v", err, missed)
	}
	if name != "Bo's Bank" {
		t.Fatalf("the second press answered %q, want the collection it completed", name)
	}
	if got := takenCollections(b); len(got) != 1 {
		t.Fatalf("Bo has %d collections from the network after two presses, want one", len(got))
	}
	col, _ = b.h.netw.takenCollection(id)
	if len(col.Items) != 10 {
		t.Fatalf("the completed collection holds %d presets, want 10", len(col.Items))
	}
	if got := presetNames(t, b, "free"); len(got) != 10 {
		t.Fatalf("Bo has %d presets of the bank, want 10 (none twice): %v", len(got), got)
	}
	o = findCollection(t, b, "Bank Three")
	if !o.Here || o.Missing != 0 {
		t.Fatalf("the page shows here=%v missing=%d after it was completed", o.Here, o.Missing)
	}
	// a third press: all here, nothing asked of anybody, nothing changes
	asked := 0
	testItemTamper = func(raw []byte) []byte { asked++; return raw }
	t.Cleanup(func() { testItemTamper = nil })
	_, missed, err = b.h.netw.takeCollectionJob(id)
	testItemTamper = nil
	if err != nil || len(missed) != 0 {
		t.Fatalf("the third press: %v, %v", err, missed)
	}
	if asked != 0 {
		t.Fatalf("a complete collection asked a holder for %d items", asked)
	}
	if got := presetNames(t, b, "free"); len(got) != 10 {
		t.Fatalf("the third press changed the presets: %v", got)
	}
}

// Two presses at once (two tabs, a double click) are one job and one collection.
func TestTwoPressesAtOnceAreOneTake(t *testing.T) {
	_, b, id := bankWorld(t, 6, "")
	var wg sync.WaitGroup
	names := make([]string, 2)
	for i := range names {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			names[i], _, _ = b.h.netw.takeCollectionJob(id)
		}(i)
	}
	wg.Wait()
	if names[0] == "" || names[0] != names[1] {
		t.Fatalf("two presses answered %q and %q", names[0], names[1])
	}
	if got := takenCollections(b); len(got) != 1 {
		t.Fatalf("two presses at once made %d collections", len(got))
	}
	if got := presetNames(t, b, "free"); len(got) != 6 {
		t.Fatalf("two presses at once made %d presets of 6", len(got))
	}
}

// A collection all of whose presets one maker made is that maker's: offered
// so, and taken so - and one taken before under its holder's fingerprint is
// credited right when the next press completes it.
func TestABankIsCreditedToItsPresetsMaker(t *testing.T) {
	a, b, id := bankWorld(t, 5, "Lucy Blake")
	a.h.netw.scanLibrary()
	for _, it := range a.h.netw.offer(kindCollection).Items {
		if it.By != "Lucy Blake" {
			t.Fatalf("Alex offers Lucy Blake's bank as %q's", it.By)
		}
	}
	if _, _, err := b.h.netw.takeCollectionJob(id); err != nil {
		t.Fatal(err)
	}
	col, _ := b.h.netw.takenCollection(id)
	if col.By != "Lucy Blake" {
		t.Fatalf("Bo's bank is credited to %q", col.By)
	}
	// taken before as a holder's fingerprint's, one preset gone since: the
	// press that brings it back credits the maker
	if _, err := b.h.colls.edit(col.ID, func(c *collection) error { c.By = "debbe433"; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := b.h.sounds.store.Delete("free", "Bank Preset 02"); err != nil {
		t.Fatal(err)
	}
	if _, missed, err := b.h.netw.takeCollectionJob(id); err != nil || len(missed) != 0 {
		t.Fatalf("completing it: %v, %v", err, missed)
	}
	col, _ = b.h.netw.takenCollection(id)
	if col.By != "Lucy Blake" {
		t.Fatalf("after completing it the bank is credited to %q", col.By)
	}
}

// Presets of more than one maker: the collection is its player's.
func TestAMixedCollectionIsItsPlayers(t *testing.T) {
	a, _, _ := bankWorld(t, 3, "Lucy Blake")
	if _, err := a.h.sounds.store.SaveAs("free", "Alex Own", `{"cutoff":0.99}`, madeMeta(a)); err != nil {
		t.Fatal(err)
	}
	for _, c := range a.h.colls.all() {
		if c.Name == "Bank Three" {
			if err := a.h.colls.put(c.ID, collItem{Kind: "preset", Module: "free", Name: "Alex Own"}, true); err != nil {
				t.Fatal(err)
			}
		}
	}
	a.h.netw.scanLibrary()
	for _, it := range a.h.netw.offer(kindCollection).Items {
		if it.By != "Alex" {
			t.Fatalf("a collection of two makers' presets is offered as %q's, want its player's", it.By)
		}
	}
}

// The minute's refusal says when it ends, and the hour's says so too: a
// taker reads it (netCall) and waits only for the minute.
func TestARefusalSaysWhenToComeBack(t *testing.T) {
	l := newNetLimiter()
	setFor(t, &netAskBurst, 2)
	for i := 0; i < 3; i++ {
		l.may("m")
	}
	if d := l.retryIn("m"); d <= 0 || d > netAskEvery {
		t.Fatalf("the minute's refusal says %v", d)
	}
	if s := retrySeconds(300 * time.Millisecond); s != 1 {
		t.Fatalf("a wait under a second is said as %d s", s)
	}
	if d := l.hourIn("m"); d <= time.Minute || d > time.Hour {
		t.Fatalf("the hour's refusal says %v", d)
	}
}

// A collection taken by a Pung before its document was kept (0.13.0) is
// still known to be partly here: its count on the network against what the
// player's collection holds. The next press fetches the document and
// completes it.
func TestACollectionTakenBeforeTheDocumentWasKeptIsCompleted(t *testing.T) {
	a, b, id := bankWorld(t, 6, "")
	var away []string
	var raws [][]byte
	for _, it := range a.h.netw.library().items("preset") {
		if it.Name == "Bank Preset 02" || it.Name == "Bank Preset 05" {
			raw, _ := os.ReadFile(it.path)
			away, raws = append(away, it.path), append(raws, raw)
			os.Remove(it.path) //nolint:errcheck
		}
	}
	if _, missed, err := b.h.netw.takeCollectionJob(id); err != nil || len(missed) != 2 {
		t.Fatalf("the first press: %v, missed %v", err, missed)
	}
	os.Remove(b.h.netw.collectionDocPath(id)) //nolint:errcheck // (as an older Pung left it: no document)
	o := findCollection(t, b, "Bank Three")
	if !o.Here || o.Missing != 2 {
		t.Fatalf("the page shows here=%v missing=%d, want 2 missing from its count", o.Here, o.Missing)
	}
	for i, p := range away {
		os.WriteFile(p, raws[i], 0o644) //nolint:errcheck
	}
	if _, missed, err := b.h.netw.takeCollectionJob(id); err != nil || len(missed) != 0 {
		t.Fatalf("the press that completes it: %v, missed %v", err, missed)
	}
	if col, _ := b.h.netw.takenCollection(id); len(col.Items) != 6 || len(takenCollections(b)) != 1 {
		t.Fatalf("completed: %d presets in %d collections, want 6 in 1", len(col.Items), len(takenCollections(b)))
	}
}

// One preset taken by two presses at once (a page that redrew its button, two tabs) is one take and one preset, never
// "Name 2"; and a take whose page went away runs to its end all the same (the review of 2026-12-09).
func TestTwoPressesOnOnePresetAreOneTakeThatOutlivesThePage(t *testing.T) {
	a, b, _ := bankWorld(t, 3, "")
	a.h.netw.scanLibrary()
	items := a.h.netw.offer("preset").Items
	if len(items) < 2 {
		t.Fatalf("Alex offers %d presets", len(items))
	}
	var wg sync.WaitGroup
	names := make([]string, 2)
	for i := range names {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			names[i], _ = b.h.netw.takeOneJob(context.Background(), "preset", items[0].ID)
		}(i)
	}
	wg.Wait()
	if names[0] == "" || names[0] != names[1] {
		t.Fatalf("two presses answered %q and %q", names[0], names[1])
	}
	if got := presetNames(t, b, "free"); len(got) != 1 {
		t.Fatalf("two presses took %d presets: %v", len(got), got)
	}
	// the page goes away at once: the take goes on
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := b.h.netw.takeOneJob(gone, "preset", items[1].ID); err == nil {
		t.Fatal("a page that went away was told it is done")
	}
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end) && len(presetNames(t, b, "free")) < 2; time.Sleep(20 * time.Millisecond) {
	}
	if got := presetNames(t, b, "free"); len(got) != 2 {
		t.Fatalf("a take whose page went away did not end: %v", got)
	}
}
