package main

// netfind_test.go: the properties the finder exists for (netfind.go,
// netindex.go). The first shape of the browser gossiped every member's
// whole library; these tests are what hold the shape that replaced it.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// aLibrary: many sounds, across several instruments, as a player's library
// (the kind of size the network is meant for)
func aLibrary(t *testing.T, d *dep, modules, each int) {
	t.Helper()
	netSounds(d)
	for m := 0; m < modules; m++ {
		module := fmt.Sprintf("mod%02d", m)
		for i := 0; i < each; i++ {
			name := fmt.Sprintf("Sound %s %03d", module, i)
			if _, err := d.h.sounds.store.SaveAs(module, name, fmt.Sprintf(`{"cutoff":%d}`, m*1000+i), madeMeta(d)); err != nil {
				t.Fatal(err)
			}
		}
	}
	d.h.netw.scanLibrary()
}

// A member says what it can answer in a few hundred bytes, whatever its
// library's size, and NOTHING of the library itself is gossiped. That is
// the whole reason this layer was rebuilt: a page that carried the items
// grew with the network instead of with the player's interest.
func TestADigestDoesNotGrowWithTheLibrary(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true})

	small, err := a.h.netw.digestSay()
	if err != nil {
		t.Fatal(err)
	}
	aLibrary(t, a, 12, 150) // 1800 sounds
	big, err := a.h.netw.digestSay()
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := base64.StdEncoding.DecodeString(big.Say)
	if len(raw) > 4096 {
		t.Fatalf("a digest of 1800 sounds is %d bytes", len(raw))
	}
	grew := len(raw) - len(mustBytes(small.Say))
	if grew > 400 {
		t.Fatalf("1800 sounds grew the digest by %d bytes (it names instruments, not sounds)", grew)
	}
	var say netSay
	if err := json.Unmarshal(raw, &say); err != nil {
		t.Fatal(err)
	}
	if say.Digest == nil || say.Digest.Presets != 1800 {
		t.Fatalf("the digest says %+v", say.Digest)
	}
	if len(say.Digest.Modules) != 12 {
		t.Fatalf("it names %d instruments, not twelve", len(say.Digest.Modules))
	}
	// nothing of the library is in what it gossips
	for _, ss := range a.h.netw.index.since(time.Time{}, time.Time{}, 200) {
		if strings.Contains(string(mustBytes(ss.Say)), "Sound mod00") {
			t.Fatal("a sound's name is in what is gossiped")
		}
	}
}

func mustBytes(b64 string) []byte {
	raw, _ := base64.StdEncoding.DecodeString(b64)
	return raw
}

// A query for one instrument is answered from that instrument's folder
// alone, and the answer is bounded however large the library is.
func TestAQueryForOneInstrumentAnswersFromItsFolder(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true})
	aLibrary(t, a, 20, 100) // 2000 sounds

	items, more := a.h.netw.libFind(netQuery{Kind: "preset", Module: "mod07"})
	if len(items) != findPerMember || !more {
		t.Fatalf("%d items, more %v (a bounded answer was expected)", len(items), more)
	}
	for _, it := range items {
		if it.Module != "mod07" {
			t.Fatalf("a query for mod07 answered with %s", it.Module)
		}
	}
	// and words narrow it
	items, _ = a.h.netw.libFind(netQuery{Kind: "preset", Module: "mod07", Q: "007"})
	if len(items) != 1 || !strings.Contains(items[0].Name, "007") {
		t.Fatalf("a word found %d: %+v", len(items), items)
	}
	// a second scan of an unmoved library costs no file reading
	start := time.Now()
	a.h.netw.scanLibrary()
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("reading an unmoved library again took %v", took)
	}
	if ix := a.h.netw.library(); ix.Count["preset"] != 2000 {
		t.Fatalf("the second scan found %d sounds", ix.Count["preset"])
	}
}

// What one member holds reaches another only when it is asked for it - and
// then it is remembered, so looking again needs no network at all.
func TestWhatIsAskedForIsRememberedAndNothingElse(t *testing.T) {
	netWorld(t)
	a, b := newDep(t, "A", true), newDep(t, "B", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true})
	joinNetwork(t, b, "Bo", netShares{Presets: true})
	aLibrary(t, a, 4, 30) // 120 sounds
	meet(t, a, b)
	meet(t, b, a)
	greetBoth(t, a, b)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a.h.netw.sayRound(ctx)
	b.h.netw.sayRound(ctx)

	// B has heard the digest and NOT a single sound
	if got := b.h.netw.browse(browseWant{Kind: "preset", Limit: 500}).Total; got != 0 {
		t.Fatalf("B knows %d sounds without having asked for any", got)
	}
	if d := b.h.netw.index.digests()[a.h.netw.id.Fingerprint]; d == nil || d.Presets != 120 {
		t.Fatalf("B did not hear that A has 120 sounds: %+v", d)
	}

	// B asks about one instrument, and learns about that one only
	asked, answered, found := b.h.netw.findNetwork(ctx, netQuery{Kind: "preset", Module: "mod02"})
	if asked != 1 || answered != 1 || found != 30 {
		t.Fatalf("asked %d, answered %d, found %d", asked, answered, found)
	}
	res := b.h.netw.browse(browseWant{Kind: "preset", Limit: 500})
	if res.Total != 30 {
		t.Fatalf("B knows %d sounds after asking about one instrument of four", res.Total)
	}
	for _, o := range res.Objects {
		if o.Module != "mod02" {
			t.Fatalf("B learned about %s, which it did not ask about", o.Module)
		}
	}
	// and it is remembered: with every member out of reach, it is still there
	b.h.netw.forgetMembers()
	if got := b.h.netw.browse(browseWant{Kind: "preset", Limit: 500}).Total; got != 30 {
		t.Fatalf("with nobody within reach the finder shows %d", got)
	}
}

// "Only what plays here" is the filter that matters most to a player: a
// sound for an instrument they have not got is a sound they cannot hear.
func TestOnlyWhatPlaysHere(t *testing.T) {
	netWorld(t)
	a, b := newDep(t, "A", true), newDep(t, "B", true)
	joinNetwork(t, a, "Alex", netShares{Stacks: true, Presets: true})
	joinNetwork(t, b, "Bo", netShares{Stacks: true, Presets: true})
	givePreset(t, a, "free", "For an installed one")
	givePreset(t, a, "absent", "For one not here")
	giveStack(t, a, "Needs both", []string{"free", "absent"})
	sha, _ := aPackage("free-1")
	givePack(t, b, time.Now().UTC().Format(time.RFC3339),
		catalogEntry{ID: "free", Name: "Free", Version: "1.0.0", SHA256: sha, Asset: "free.tar.gz"})
	meet(t, a, b)
	meet(t, b, a)
	greetBoth(t, a, b)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a.h.netw.sayRound(ctx)
	b.h.netw.sayRound(ctx)
	b.h.netw.findNetwork(ctx, netQuery{})

	all := objNames(b.h.netw.browse(browseWant{Limit: 500}).Objects)
	if !all["For one not here"] || !all["Needs both"] {
		t.Fatalf("without the filter B does not see everything: %v", all)
	}
	plays := objNames(b.h.netw.browse(browseWant{Plays: true, Limit: 500}).Objects)
	if !plays["For an installed one"] {
		t.Fatalf("a sound for an installed instrument was filtered away: %v", plays)
	}
	if plays["For one not here"] {
		t.Fatal("a sound for an instrument that is not installed passed the filter")
	}
	if plays["Needs both"] {
		t.Fatal("a stack naming an instrument that is not installed passed the filter")
	}
	// the facet counts what would pass, so a count never promises an empty list
	res := b.h.netw.browse(browseWant{Plays: true, Limit: 500})
	for _, f := range res.Modules {
		if f.ID == "absent" {
			t.Fatal("an instrument that is not here is offered as a filter under \"plays here\"")
		}
	}
}

func objNames(list []netObject) map[string]bool {
	out := map[string]bool{}
	for _, o := range list {
		out[o.Name] = true
	}
	return out
}

// A rating travels with the thing it is about: a member that answers a
// query hands over what it has heard said about each item, so what players
// said goes the way the things go and no index has to hold the world.
func TestRatingsTravelWithTheItems(t *testing.T) {
	netWorld(t)
	a, b, c := newDep(t, "A", true), newDep(t, "B", true), newDep(t, "C", true)
	for _, d := range []*dep{a, b, c} {
		joinNetwork(t, d, d.name, netShares{Presets: true})
	}
	givePreset(t, a, "free", "Fat Brass")
	id := a.h.netw.offer("preset").Items[0].ID
	// C rates it, and A hears C's word (they are in touch)
	if err := c.h.netw.rate("preset", id, 5, "Fat Brass"); err != nil {
		t.Fatal(err)
	}
	for _, ss := range c.h.netw.index.since(time.Time{}, time.Time{}, 50) {
		a.h.netw.index.take(ss, time.Now()) //nolint:errcheck
	}
	// B has never met C, and asks A
	meet(t, a, b)
	meet(t, b, a)
	greetBoth(t, a, b)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a.h.netw.sayRound(ctx)
	b.h.netw.sayRound(ctx)
	b.h.netw.findNetwork(ctx, netQuery{Kind: "preset"})

	var got netObject
	for _, o := range b.h.netw.browse(browseWant{Limit: 500}).Objects {
		if o.ID == id {
			got = o
		}
	}
	if got.ID == "" {
		t.Fatal("B did not find the sound")
	}
	if got.Ratings != 1 || got.Stars != 5 {
		t.Fatalf("C's word did not travel with the sound: %d ratings, %.1f stars", got.Ratings, got.Stars)
	}
}

// The finder answers in pages, so a list of any length costs the page the
// rows it draws and no more.
func TestTheFinderAnswersInPages(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true})
	aLibrary(t, a, 5, 60) // 300 of its own, all "here"

	first := a.h.netw.browse(browseWant{Kind: "preset", Sort: "name", Limit: 100})
	if first.Total != 300 || len(first.Objects) != 100 || !first.More {
		t.Fatalf("page one: %d of %d, more %v", len(first.Objects), first.Total, first.More)
	}
	last := a.h.netw.browse(browseWant{Kind: "preset", Sort: "name", Offset: 250, Limit: 100})
	if len(last.Objects) != 50 || last.More {
		t.Fatalf("the last page: %d, more %v", len(last.Objects), last.More)
	}
	if first.Objects[0].ID == last.Objects[0].ID {
		t.Fatal("the pages are the same")
	}
	// past the end is empty, not an error and not the first page again
	none := a.h.netw.browse(browseWant{Kind: "preset", Offset: 9000, Limit: 100})
	if len(none.Objects) != 0 || none.Total != 300 {
		t.Fatalf("past the end: %d of %d", len(none.Objects), none.Total)
	}
}

// The index is bounded, and what it drops first is what nobody asked about.
func TestTheIndexIsBounded(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true})
	ix := a.h.netw.index
	now := time.Now()
	// more things seen than it keeps
	for i := 0; i < maxObjects+500; i++ {
		id := fmt.Sprintf("%064x", i)
		ix.remember([]netLibraryItem{{ID: id, Kind: "preset", Name: fmt.Sprintf("S%d", i),
			Module: "free", Size: 10, Made: now}}, "someone", "Someone", "", now.Add(time.Duration(i)*time.Millisecond))
	}
	ix.mu.Lock()
	n := len(ix.objs)
	ix.mu.Unlock()
	if n > maxObjects {
		t.Fatalf("%d things kept, past the bound of %d", n, maxObjects)
	}
	// the newest are the ones kept
	if _, ok := ix.objs[fmt.Sprintf("preset/%064x", maxObjects+499)]; !ok {
		t.Fatal("the thing seen last was dropped")
	}
}

// A library that is larger than one deployment offers says so, and offers
// what it can rather than nothing.
func TestALibraryLargerThanTheOfferSaysSo(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true})
	netSounds(a)
	// one folder with more sounds than a folder is read for
	dir := filepath.Join(a.h.netw.h.soundsRoot(), "free")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	made, _ := json.Marshal(madeMeta(a)) // (saved in Pung by their player: what the network is offered, origin.go)
	for i := 0; i < maxLibDirItems+50; i++ {
		raw := fmt.Sprintf(`{"name":"S%d","module":"free","state":"{\"a\":%d}","pung":%s}`, i, i, made)
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("S%d.json", i)), []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a.h.netw.scanLibrary()
	ix := a.h.netw.library()
	if ix.Count["preset"] != maxLibDirItems {
		t.Fatalf("%d of %d offered", ix.Count["preset"], maxLibDirItems+50)
	}
	if items, more := a.h.netw.libFind(netQuery{Kind: "preset"}); len(items) == 0 || !more {
		t.Fatalf("it answers %d items, more %v", len(items), more)
	}
}

// ---- the network in the instrument's own sound browser (netsounds.go) ----

// The sounds the network has for one instrument, where the player already
// is: the fifth source of the sound browser. Heard before anything is
// decided, kept with one press, and not offered back afterwards.
func TestTheNetworkIsASourceInTheSoundBrowser(t *testing.T) {
	netWorld(t)
	a, b := newDep(t, "A", true), newDep(t, "B", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true})
	joinNetwork(t, b, "Bo", netShares{Presets: true})
	givePreset(t, a, "free", "Fat Brass")
	givePreset(t, a, "other", "Not for this one")
	meet(t, a, b)
	meet(t, b, a)
	greetBoth(t, a, b)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a.h.netw.sayRound(ctx)
	b.h.netw.sayRound(ctx)

	// the browser asks for this instrument and shows what came back
	b.h.netw.findNetwork(ctx, netQuery{Kind: "preset", Module: "free"})
	list := b.h.netw.netSoundsFor("free")
	if len(list) != 1 || list[0].Name != "Fat Brass" {
		t.Fatalf("the network source shows %+v", list)
	}
	if list[0].Here {
		t.Fatal("a stranger's sound is marked as already here")
	}
	if why := b.h.netw.soundsWhy("free"); why != "" {
		t.Fatalf("it says it has nothing to show: %q", why)
	}
	// nothing of another instrument is in it
	if other := b.h.netw.netSoundsFor("other"); len(other) != 0 {
		t.Fatalf("the list for \"free\" holds another instrument's: %+v", other)
	}

	// the cursor resting on it plays it: the state is fetched and read
	state, name, err := b.h.netw.netSoundState(ctx, "free", list[0].ID)
	if err != nil {
		t.Fatalf("hearing it: %v", err)
	}
	if state != `{"cutoff":0.5}` || name != "Fat Brass" {
		t.Fatalf("it played %q (%q)", state, name)
	}
	// hearing it wrote nothing into the player's library
	if got, _ := b.h.sounds.store.List("free"); len(got) != 0 {
		t.Fatalf("hearing it saved it: %+v", got)
	}
	// and it is held where what comes from the network waits, so the cursor
	// coming back to it plays it without asking anybody
	if !b.h.netw.hasIncoming("preset", list[0].ID) {
		t.Fatal("what was heard was not kept for the next time")
	}

	// kept: it becomes one of the player's own sounds
	got, err := b.h.netw.netSoundKeep(list[0].ID)
	if err != nil {
		t.Fatalf("keeping it: %v", err)
	}
	if got != "Fat Brass" {
		t.Fatalf("it was kept as %q", got)
	}
	mine, _ := b.h.sounds.store.List("free")
	if len(mine) != 1 || mine[0].Name != "Fat Brass" {
		t.Fatalf("B's own sounds: %+v", mine)
	}
	// and it is not offered back to the network as B's (it is not B's to
	// pass on): only as itself, its maker's, under its own id
	b.h.netw.scanLibrary()
	for _, it := range b.h.netw.offer("preset").Items {
		if it.Name == "Fat Brass" && (it.ID != list[0].ID || it.By == b.h.netw.nick()) {
			t.Fatalf("a sound taken from the network is offered on again, as %s by %q", it.ID[:12], it.By)
		}
	}
}

// Why the network source is empty, said the way a player would say it.
func TestTheNetworkSourceSaysWhyItIsEmpty(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	netSounds(a)
	if why := a.h.netw.soundsWhy("free"); !strings.Contains(why, "not on") {
		t.Fatalf("in no account it says: %q", why)
	}
	// signed in, a Pung is out of the network until its player switches it on (the owner, 2026-12-20)
	signedInAlone(t, a)
	if why := a.h.netw.soundsWhy("free"); !strings.Contains(why, "not on") {
		t.Fatalf("signed in and not switched on it says: %q", why)
	}
	raw, _ := json.Marshal(sharingRule(a.h.settings.get(), map[string]any{"network_on": true, "network_off": false}))
	a.h.settings.update(raw) //nolint:errcheck
	if why := a.h.netw.soundsWhy("free"); !strings.Contains(why, "not a member") {
		t.Fatalf("switched on without a membership it says: %q", why)
	}
	// sharing no presets it is out of the network (presets are its price), and says so
	joinNetwork(t, a, "Alex", netShares{})
	sharesNothing(t, a)
	if why := a.h.netw.soundsWhy("free"); !strings.Contains(why, "not on") {
		t.Fatalf("sharing nothing it says: %q", why)
	}
	// sharing, with nobody to ask
	raw, _ = json.Marshal(sharingRule(a.h.settings.get(), map[string]any{"share_presets": true}))
	a.h.settings.update(raw) //nolint:errcheck
	if why := a.h.netw.soundsWhy("free"); !strings.Contains(why, "within reach") {
		t.Fatalf("with no member within reach it says: %q", why)
	}
	// and an instrument whose files are its player's own is never on it
	a.h.netw.exMu.Lock()
	a.h.netw.ex, a.h.netw.exAt = map[string]bool{"emu": true}, time.Now()
	a.h.netw.exMu.Unlock()
	if why := a.h.netw.soundsWhy("emu"); !strings.Contains(why, "files of yours") {
		t.Fatalf("an emulator's source says: %q", why)
	}
	if list := a.h.netw.netSoundsFor("emu"); len(list) != 0 {
		t.Fatalf("an emulator has a network source: %+v", list)
	}
}

// A preset this deployment knows of only because pung.live's index named it is fetched from a member that holds it.
// The index's answers are remembered as heard from "pung.live"; taken for the preset's holder, no member was asked
// and "nobody within reach offers it" was the answer for every preset found that way: a deployment's page could not
// play or take one (the owner's Push with a Vivace in Live, 2026-12-07; the Push's own NETWORK source asks the members
// and was not hit).
func TestWhatTheIndexNamedIsFetchedFromItsHolder(t *testing.T) {
	netWorld(t)
	a, b := newDep(t, "A", true), newDep(t, "B", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true})
	joinNetwork(t, b, "Bo", netShares{Presets: true})
	givePreset(t, a, "free", "Fat Brass")
	meet(t, a, b)
	meet(t, b, a)
	greetBoth(t, a, b)
	var it netLibraryItem
	for _, x := range a.h.netw.library().items("preset") {
		it = x.netLibraryItem
	}
	if it.ID == "" {
		t.Fatal("A offers nothing")
	}
	// B has heard of it from the index alone
	b.h.netw.index.remember([]netLibraryItem{it}, netIndexName, "", netIndexName, time.Now())
	if who := b.h.netw.whoHas("preset", it.ID); len(who) != 1 || who[0] != netIndexName {
		t.Fatalf("B knows it as held by %v", who)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	state, name, err := b.h.netw.netSoundState(ctx, "free", it.ID)
	if err != nil || name != "Fat Brass" || state == "" {
		t.Fatalf("hearing what the index named: %q %q %v", name, state, err)
	}
}
