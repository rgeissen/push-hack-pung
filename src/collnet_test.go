package main

// collnet_test.go: a collection on the open instrument network (collnet.go),
// between two players, as network_test.go does for stacks and presets.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// collWorld: two players who meet, A with two presets and a collection of
// them shared (a sample and a factory sound in it too); B as sharing as
// given. What the network shows each is read as the page reads it.
func collWorld(t *testing.T, bShares netShares) (a, b *dep, col collection) {
	t.Helper()
	netWorld(t)
	a, b = newDep(t, "A", true), newDep(t, "B", true)
	joinNetwork(t, a, "Alex", netShares{Stacks: true, Presets: true})
	joinNetwork(t, b, "Bo", bShares)
	givePreset(t, a, "free", "Fat Brass")
	givePreset(t, a, "free", "Thin Lead")
	col, err := a.h.colls.create("Tuesday Gig", "violet")
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range []collItem{
		{Kind: "preset", Module: "free", Name: "Fat Brass"},
		{Kind: "preset", Module: "free", Name: "Thin Lead"},
		{Kind: "sample", Module: "free", Path: "/data/UserData/UserLibrary/Samples/kicks/one.wav"},
		{Kind: "factory", Module: "free", Bank: "A", Index: 3, Name: "Brass"},
	} {
		if err := a.h.colls.put(col.ID, it, true); err != nil {
			t.Fatal(err)
		}
	}
	if col, err = a.h.colls.share(col.ID, true); err != nil {
		t.Fatal(err)
	}
	a.h.netw.scanLibrary()
	meet(t, a, b)
	meet(t, b, a)
	greetBoth(t, a, b)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a.h.netw.sayRound(ctx)
	b.h.netw.sayRound(ctx)
	return a, b, col
}

func findCollection(t *testing.T, d *dep, name string) netObject {
	t.Helper()
	for _, o := range netObjects(t, d) {
		if o.Kind == kindCollection && o.Name == name {
			return o
		}
	}
	return netObject{}
}

func presetNames(t *testing.T, d *dep, module string) []string {
	t.Helper()
	list, _ := d.h.sounds.store.List(module)
	var out []string
	for _, s := range list {
		out = append(out, s.Name)
	}
	sort.Strings(out)
	return out
}

func takenCollections(d *dep) []collection {
	var out []collection
	for _, c := range d.h.colls.all() {
		if c.By != "" {
			out = append(out, c)
		}
	}
	return out
}

// A shared collection crosses with its presets, and nothing else of it: B
// sees one object with two presets, takes it, and has both presets and a
// collection of them named for its maker. A second press brings nothing.
func TestACollectionCrossesWithItsPresets(t *testing.T) {
	a, b, _ := collWorld(t, netShares{Stacks: true, Presets: true})

	// what A offers: the one collection, its two presets and nothing else
	offered := a.h.netw.offer(kindCollection).Items
	if len(offered) != 1 || offered[0].Name != "Tuesday Gig" || offered[0].Count != 2 {
		t.Fatalf("A offers %+v", offered)
	}
	raw, _, err := a.h.netw.itemBytes(kindCollection, offered[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	doc, mods, err := readCollShare(raw)
	if err != nil || len(doc.Presets) != 2 || len(mods) != 1 || mods[0] != "free" || doc.Colour != "violet" {
		t.Fatalf("the document says %s (%v)", raw, err)
	}
	ids := map[string]bool{}
	for _, it := range a.h.netw.offer("preset").Items {
		ids[it.ID] = true
	}
	for _, p := range doc.Presets {
		if !ids[p.ID] {
			t.Fatalf("%s is named by an id A does not offer it under", p.Name)
		}
	}
	if strings.Contains(string(raw), "kicks") || strings.Contains(string(raw), "factory") {
		t.Fatalf("a sample or a factory sound went with it: %s", raw)
	}
	if d := b.h.netw.index.digests()[a.h.netw.id.Fingerprint]; d == nil || d.Collections != 1 {
		t.Fatalf("A's digest says no collection: %+v", d)
	}

	// B sees it as the page shows it
	o := findCollection(t, b, "Tuesday Gig")
	if o.ID == "" {
		t.Fatal("B cannot see the collection in the network")
	}
	if o.Count != 2 || o.By != "Alex" || len(o.Modules) != 1 || o.Modules[0] != "free" || o.Here {
		t.Fatalf("B sees %+v", o)
	}

	// B has a collection of that name already: the taken one says whose it is
	if _, err := b.h.colls.create("Tuesday Gig", "red"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	name, missed, err := b.h.netw.takeCollection(ctx, o.ID)
	if err != nil || len(missed) != 0 {
		t.Fatalf("B takes it: %v (missed %v)", err, missed)
	}
	if name != "Tuesday Gig (Alex)" {
		t.Fatalf("it came in as %q", name)
	}
	if got := strings.Join(presetNames(t, b, "free"), ","); got != "Fat Brass,Thin Lead" {
		t.Fatalf("B's presets: %s", got)
	}
	taken := takenCollections(b)
	if len(taken) != 1 {
		t.Fatalf("B has %d collections from the network", len(taken))
	}
	tc := taken[0]
	if tc.By != "Alex" || tc.Colour != "violet" || tc.Shared || len(tc.Items) != 2 {
		t.Fatalf("B's collection: %+v", tc)
	}
	for _, it := range tc.Items {
		if it.Kind != "preset" || it.Module != "free" || it.From == "" {
			t.Fatalf("an item of it: %+v", it)
		}
	}

	// again: nothing twice, and the browser says it is here
	name2, err := b.h.netw.takeObject(ctx, kindCollection, o.ID)
	if err != nil || name2 != name {
		t.Fatalf("taken again: %q, %v", name2, err)
	}
	if got := len(presetNames(t, b, "free")); got != 2 {
		t.Fatalf("taken again, B has %d presets", got)
	}
	if got := len(takenCollections(b)); got != 1 {
		t.Fatalf("taken again, B has %d collections from the network", got)
	}
	if !findCollection(t, b, "Tuesday Gig").Here {
		t.Fatal("a collection taken is not marked as here")
	}

	// and B offers none of it on as its own: not the collection, even with
	// the switch on the taken collection turned on by hand, and its presets
	// only as themselves - Alex's, under the ids Alex offers them by, one
	// more holder of each (nethold_test.go), never B's copies
	if _, err := b.h.colls.edit(tc.ID, func(c *collection) error { c.Shared = true; return nil }); err != nil {
		t.Fatal(err)
	}
	b.h.netw.scanLibrary()
	if got := b.h.netw.offer(kindCollection).Items; len(got) != 0 {
		t.Fatalf("B offers what it was given: %+v", got)
	}
	alexs := map[string]bool{}
	a.h.netw.scanLibrary()
	for _, it := range a.h.netw.offer("preset").Items {
		alexs[it.ID] = true
	}
	for _, it := range b.h.netw.offer("preset").Items {
		if !alexs[it.ID] || it.By != "Alex" {
			t.Fatalf("B offers a preset it was given as a new object, or as its own: %+v", it)
		}
	}
}

// What is not offered: a collection not shared, one taken from the network,
// one deleted, one whose presets are none of the player's own, and every
// collection while the player shares no presets.
func TestOnlyAPlayersOwnSharedCollectionIsOffered(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true})
	givePreset(t, a, "free", "Fat Brass")
	fat := collItem{Kind: "preset", Module: "free", Name: "Fat Brass"}
	mk := func(name string, items ...collItem) collection {
		col, err := a.h.colls.create(name, "")
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range items {
			a.h.colls.put(col.ID, it, true) //nolint:errcheck
		}
		return col
	}
	mk("Not shared", fat)
	gone := mk("Deleted", fat)
	a.h.colls.share(gone.ID, true) //nolint:errcheck
	a.h.colls.remove(gone.ID)      //nolint:errcheck
	samples := mk("Only samples", collItem{Kind: "sample", Module: "free", Path: "/data/UserData/UserLibrary/Samples/a.wav"},
		collItem{Kind: "factory", Module: "free", Bank: "A", Index: 1})
	a.h.colls.share(samples.ID, true) //nolint:errcheck
	taken, err := a.h.colls.adopt("From Bo", "green", "Bo", []collItem{fat})
	if err != nil {
		t.Fatal(err)
	}
	a.h.colls.share(taken.ID, true) //nolint:errcheck
	a.h.netw.scanLibrary()
	if got := a.h.netw.offer(kindCollection).Items; len(got) != 0 {
		t.Fatalf("offered: %+v", got)
	}

	// one that is shared, and the presets switch off
	mine := mk("Mine", fat)
	a.h.colls.share(mine.ID, true) //nolint:errcheck
	a.h.netw.scanLibrary()
	got := a.h.netw.offer(kindCollection).Items
	if len(got) != 1 || got[0].Name != "Mine" {
		t.Fatalf("offered: %+v", got)
	}
	raw, _ := json.Marshal(map[string]any{"share_presets": false})
	a.h.settings.update(raw) //nolint:errcheck
	a.h.netw.scanLibrary()
	if got := a.h.netw.offer(kindCollection).Items; len(got) != 0 {
		t.Fatalf("offered while presets are not shared: %+v", got)
	}
	// and its document is not handed over once its switch goes off, even
	// from an offer index a minute old
	a.h.settings.update([]byte(`{"share_presets":true}`)) //nolint:errcheck
	a.h.netw.scanLibrary()
	id := a.h.netw.offer(kindCollection).Items[0].ID
	a.h.colls.share(mine.ID, false) //nolint:errcheck
	if _, _, err := a.h.netw.itemBytes(kindCollection, id); err == nil {
		t.Fatal("a collection no longer shared was handed over")
	}
}

// Taking a collection is the bargain presets are: B, once it shares none, is
// out of the network (presets are its price: the owner, 2026-12-20) and may
// not take it - neither by its own press nor by asking A. Until then B was a
// member sharing stacks alone that saw it and could not take it.
func TestACollectionIsTakenOnlyByOneWhoSharesPresets(t *testing.T) {
	a, b, _ := collWorld(t, netShares{Stacks: true, Presets: true})
	o := findCollection(t, b, "Tuesday Gig")
	if o.ID == "" {
		t.Fatal("browsing is open to every member, and B cannot see the collection")
	}
	raw, _ := json.Marshal(sharingRule(b.h.settings.get(), map[string]any{"share_presets": false}))
	b.h.settings.update(raw) //nolint:errcheck
	b.h.netw.helloChanged()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, _, err := b.h.netw.takeCollection(ctx, o.ID); err == nil || !strings.Contains(err.Error(), "not in the network") {
		t.Fatalf("B, sharing no presets, was answered %v", err)
	}
	// asked of A directly, past B's own refusal: B said goodbye on its way out (farewell, what the switches' routes
	// do before leaving), so A goes by that and refuses it at once, not at the end of B's last hello
	b.h.netw.farewell()
	if _, err := b.h.netw.callItem(ctx, b.h.netw.memberByID(a.h.netw.id.Fingerprint), kindCollection, o.ID); err == nil {
		t.Fatal("A handed a collection to a member that had said goodbye")
	}
	if b.h.netw.hasIncoming(kindCollection, o.ID) || len(takenCollections(b)) != 0 || len(presetNames(t, b, "free")) != 0 {
		t.Fatal("something of it arrived at B all the same")
	}
}

// A holder hands over another collection under the id asked for: nothing is
// taken, not the document and not a preset it names.
func TestACollectionThatIsNotTheOneAskedForIsNotTaken(t *testing.T) {
	_, b, _ := collWorld(t, netShares{Presets: true})
	o := findCollection(t, b, "Tuesday Gig")
	if o.ID == "" {
		t.Fatal("B cannot see the collection")
	}
	sum := sha256.Sum256([]byte("another preset"))
	other, _ := json.Marshal(collShare{V: 1, Name: "Something else",
		Presets: []collSharePreset{{Module: "free", Name: "X", ID: hex.EncodeToString(sum[:])}}})
	testItemTamper = func([]byte) []byte { return other }
	defer func() { testItemTamper = nil }()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, _, err := b.h.netw.takeCollection(ctx, o.ID); err == nil {
		t.Fatal("another collection than the one asked for was taken")
	}
	osum := sha256.Sum256(other)
	if b.h.netw.hasIncoming(kindCollection, hex.EncodeToString(osum[:])) || len(takenCollections(b)) != 0 ||
		len(presetNames(t, b, "free")) != 0 {
		t.Fatal("something of the other bytes landed")
	}
}

// A Pung from before collections says a digest with none in it, and is never
// asked for one; a document that is not a collection is refused.
func TestACollectionIsNeverAskedOfAPungThatKnowsNone(t *testing.T) {
	var d netDigest
	if err := json.Unmarshal([]byte(`{"stacks":3,"presets":40,"modules":["free"]}`), &d); err != nil {
		t.Fatal(err)
	}
	if d.canAnswer(kindCollection, "") || d.canAnswer(kindCollection, "free") {
		t.Fatal("an older digest is taken to hold collections")
	}
	if !d.canAnswer("", "free") || !d.canAnswer("preset", "free") {
		t.Fatal("an older digest no longer answers what it did")
	}
	d.Collections = 1
	if !d.canAnswer(kindCollection, "free") {
		t.Fatal("a digest with a collection cannot be asked for one")
	}
	for _, bad := range []string{
		`{"pung_collection_share":1,"name":"x","presets":[]}`,
		`{"pung_collection_share":2,"name":"x","presets":[{"module":"free","name":"a","id":"` + strings.Repeat("a", 64) + `"}]}`,
		`{"pung_collection_share":1,"name":"x","presets":[{"module":"../etc","name":"a","id":"` + strings.Repeat("a", 64) + `"}]}`,
		`{"pung_collection_share":1,"name":"x","presets":[{"module":"free","name":"a","id":"nope"}]}`,
	} {
		if _, _, err := readCollShare([]byte(bad)); err == nil {
			t.Fatalf("taken as a collection: %s", bad)
		}
	}
}

// A preset the holder can no longer give is named, and the rest of the
// collection lands all the same.
func TestACollectionLandsWithThePresetsThatCouldBeHad(t *testing.T) {
	a, b, _ := collWorld(t, netShares{Presets: true})
	o := findCollection(t, b, "Tuesday Gig")
	if o.ID == "" {
		t.Fatal("B cannot see the collection")
	}
	// A's player removes one of its presets; A's offer index is a minute old
	_, path, err := a.h.sounds.store.find("free", "Thin Lead")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	name, missed, err := b.h.netw.takeCollection(ctx, o.ID)
	if err != nil {
		t.Fatalf("B takes it: %v", err)
	}
	if name != "Tuesday Gig" || len(missed) != 1 || missed[0] != "Thin Lead" {
		t.Fatalf("it came in as %q, missing %v", name, missed)
	}
	taken := takenCollections(b)
	if len(taken) != 1 || len(taken[0].Items) != 1 || taken[0].Items[0].Name != "Fat Brass" {
		t.Fatalf("B's collections from the network: %+v", taken)
	}
	if got := strings.Join(presetNames(t, b, "free"), ","); got != "Fat Brass" {
		t.Fatalf("B's presets: %s", got)
	}
}

// A COLLECTION'S RECORD SAYS WHAT IT HOLDS: the ids of its presets, in its order, and how many. Until 2026-12-15
// pung.live's index was told a collection's name and nothing of what is in it, so a page could neither say how
// many presets it has nor show or play them.
func TestACollectionIsAnnouncedWithWhatItHolds(t *testing.T) {
	netWorld(t)
	var mu sync.Mutex
	var recs []netIndexRecord
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/index/announce" {
			var env struct {
				Body struct {
					Records []netIndexRecord `json:"records"`
				} `json:"body"`
			}
			raw, _ := io.ReadAll(r.Body)
			json.Unmarshal(raw, &env) //nolint:errcheck
			mu.Lock()
			recs = env.Body.Records
			mu.Unlock()
		}
		if strings.HasPrefix(r.URL.Path, "/v1/index/") {
			w.Write([]byte(`{"ok":true}`)) //nolint:errcheck
			return
		}
		http.NotFound(w, r)
	}))
	// (before any deployment is made, and put back after the last has ended: their loops read both)
	was, wasIndex := netDirAddress, netIndexAddress
	netDirAddress, netIndexAddress = srv.URL, srv.URL
	t.Cleanup(func() { netDirAddress, netIndexAddress = was, wasIndex; srv.Close() })

	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{Stacks: true, Presets: true})
	givePreset(t, a, "free", "Fat Brass")
	givePreset(t, a, "free", "Thin Lead")
	col, err := a.h.colls.create("Tuesday Gig", "violet")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Thin Lead", "Fat Brass"} { // (its own order)
		if err := a.h.colls.put(col.ID, collItem{Kind: "preset", Module: "free", Name: name}, true); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.h.colls.share(col.ID, true); err != nil {
		t.Fatal(err)
	}
	a.h.netw.scanLibrary()
	ids := map[string]string{}
	for _, it := range a.h.netw.library().items("preset") {
		ids[it.Name] = it.ID
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := a.h.netw.reg.announceLibrary(ctx, true); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	var got *netIndexRecord
	for i := range recs {
		switch recs[i].Kind {
		case kindCollection:
			got = &recs[i]
		default:
			if recs[i].Count != 0 || len(recs[i].Parts) != 0 {
				t.Fatalf("a %s was announced as holding presets: %+v", recs[i].Kind, recs[i])
			}
		}
	}
	if got == nil {
		t.Fatalf("the collection was not announced: %+v", recs)
	}
	if got.Count != 2 || len(got.Parts) != 2 {
		t.Fatalf("the collection was announced with %d presets, %d of them named", got.Count, len(got.Parts))
	}
	// (each named by the id it is offered under itself, whatever order the collection keeps them in)
	named := map[string]bool{got.Parts[0]: true, got.Parts[1]: true}
	if !named[ids["Thin Lead"]] || !named[ids["Fat Brass"]] {
		t.Fatalf("its presets were named %v, and are offered as %v", got.Parts, ids)
	}
}

// A PRESET THE PLAYER'S OTHER PUNG TOOK IS NOT TAKEN AGAIN WITH ITS COLLECTION (the stage, 2026-12-16): pung.live
// handed a preset to one of the player's Pungs, its copy reached the other through the inner circle, and when that
// other Pung took the collection holding it, it fetched the preset again and filed it as "Fat Brass 2" - which the
// inner circle then carried back. The copy is the preset: the collection names it, nothing is fetched.
func TestAPresetThePlayersOtherPungTookIsNotTakenAgainWithItsCollection(t *testing.T) {
	a, b, _ := collWorld(t, netShares{Stacks: true, Presets: true})
	other := newDep(t, "C", true)
	joinNetwork(t, other, "Bo", netShares{Stacks: true, Presets: true})
	meet(t, a, other)
	meet(t, other, a)
	greetBoth(t, a, other)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a.h.netw.sayRound(ctx)
	other.h.netw.sayRound(ctx)
	var id string
	for _, it := range a.h.netw.offer("preset").Items {
		if it.Name == "Fat Brass" {
			id = it.ID
		}
	}
	if id == "" {
		t.Fatal("A does not offer Fat Brass")
	}
	if _, err := other.h.netw.takeOneJob(ctx, "preset", id); err != nil {
		t.Fatal(err)
	}
	took := presetFiles(other, "Fat Brass")
	if len(took) != 1 {
		t.Fatalf("the other Pung holds %v", took)
	}
	// the inner circle: the file as it is, into the same folder on B (peersync.go takeOwn)
	rel, _ := filepath.Rel(other.h.dataDir, took[0])
	raw, _ := os.ReadFile(took[0])
	if err := os.MkdirAll(filepath.Dir(filepath.Join(b.h.dataDir, rel)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(b.h.dataDir, rel), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	b.h.netw.scanLibrary()

	o := findCollection(t, b, "Tuesday Gig")
	if _, missed, err := b.h.netw.takeCollection(ctx, o.ID); err != nil || len(missed) != 0 {
		t.Fatalf("B takes the collection: %v (missed %v)", err, missed)
	}
	if got := strings.Join(presetNames(t, b, "free"), ","); got != "Fat Brass,Thin Lead" {
		t.Fatalf("B's presets after taking the collection: %s (a preset it had was taken again)", got)
	}
	col, ok := b.h.netw.takenCollection(o.ID)
	if !ok || len(col.Items) != 2 || col.Items[0].Name != "Fat Brass" {
		t.Fatalf("the collection on B: %+v", col)
	}
	if n := b.h.netw.collectionMissing(o.ID); n != 0 {
		t.Fatalf("B's collection lacks %d presets it holds", n)
	}
}
