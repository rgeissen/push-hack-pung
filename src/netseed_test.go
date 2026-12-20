package main

// netseed_test.go: a seeder of every platform (netseed.go, docs/SEEDER.md
// Part 1). One process runs one build's platform, so the seeder here says it
// runs on another (saysPlatform) and serves this build's to a member, which
// is what a Push's seeder does for a Mac and a Mac's for a PC.

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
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

// standInLive: pung.live's catalog folder, as a seeder reads it
type standInLive struct {
	mu    sync.Mutex
	files map[string][]byte
	srv   *httptest.Server
}

func newStandInLive(t *testing.T) *standInLive {
	l := &standInLive{files: map[string][]byte{}}
	l.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		b, ok := l.files[r.URL.Path]
		l.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b) //nolint:errcheck
	}))
	t.Cleanup(l.srv.Close)
	return l
}

func (l *standInLive) url(path string) string { return l.srv.URL + path }

func (l *standInLive) put(path string, b []byte) {
	l.mu.Lock()
	l.files[path] = b
	l.mu.Unlock()
}

// pack: a signed pack at path (and its .sig beside it)
func (l *standInLive) pack(t *testing.T, path, platform, at string, key ed25519.PrivateKey, ents ...catalogEntry) {
	t.Helper()
	raw, err := json.Marshal(catalogDoc{CatalogVersion: 1, Platform: platform, GeneratedAt: at, Modules: ents})
	if err != nil {
		t.Fatal(err)
	}
	l.put(path, raw)
	l.put(path+".sig", []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(key, raw))))
}

// bigPackage: a package of some size, and its checksum
func bigPackage(what string, size int) (string, []byte) {
	raw := []byte(strings.Repeat(what+"-", size/(len(what)+1)+1))[:size]
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), raw
}

// the platforms that are not this build's
func otherPlatforms() []string {
	var out []string
	for _, p := range []string{"push3-x86_64", "macos-arm64", "windows-x86_64", "linux-x86_64", "linux-aarch64"} {
		if p != packPlatform {
			out = append(out, p)
		}
	}
	return out
}

func asSeeder(t *testing.T, d *dep) {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"net_seed": true})
	if _, err := d.h.settings.update(raw); err != nil {
		t.Fatal(err)
	}
}

// A seeder that runs on one platform reads every platform's signed pack from
// pung.live, holds every package they name, and a member of another platform
// takes its pack and a package from it with pung.live out of reach. A pack
// signed by another key and a package whose bytes are not the ones signed are
// held by nobody.
func TestASeederServesEveryPlatform(t *testing.T) {
	netWorld(t)
	others := otherPlatforms()
	seedsAs, refused := others[0], others[1]
	live := newStandInLive(t)
	oldPacks, oldURL := seedPacks, packURL
	t.Cleanup(func() { seedPacks, packURL = oldPacks, oldURL })
	packURL = "http://127.0.0.1:1/catalog/catalog.json" // (pung.live: out of reach for a member's own pack)
	seedPacks = map[string]string{
		packPlatform: live.url("/catalog/catalog.json"),
		seedsAs:      live.url("/catalog/" + seedsAs + "/catalog.json"),
		refused:      live.url("/catalog/" + refused + "/catalog.json"),
	}

	// this build's pack: one instrument
	shaOwn, rawOwn := aPackage("this-builds-instrument")
	atOwn := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	live.put("/catalog/modules/own.tar.gz", rawOwn)
	live.pack(t, "/catalog/catalog.json", packPlatform, atOwn, netPackKey,
		catalogEntry{ID: "own", Version: "1.0.0", SHA256: shaOwn, Asset: "modules/own.tar.gz", Size: int64(len(rawOwn))})
	// the seeder's own platform: one instrument, and one whose bytes on the
	// server are not the ones the pack signed
	shaOther, rawOther := aPackage("another-platforms-instrument")
	shaBad, rawBad := aPackage("what-was-signed")
	live.put("/catalog/"+seedsAs+"/modules/other.tar.gz", rawOther)
	live.put("/catalog/"+seedsAs+"/modules/bad.tar.gz", append([]byte("changed "), rawBad...))
	live.pack(t, "/catalog/"+seedsAs+"/catalog.json", seedsAs, atOwn, netPackKey,
		catalogEntry{ID: "other", Version: "1.0.0", SHA256: shaOther, Asset: "modules/other.tar.gz", Size: int64(len(rawOther))},
		catalogEntry{ID: "bad", Version: "1.0.0", SHA256: shaBad, Asset: "modules/bad.tar.gz", Size: int64(len(rawBad))})
	// a third platform's pack, signed by a key that is not Pung's
	_, foreign, _ := ed25519.GenerateKey(rand.Reader)
	shaForeign, rawForeign := aPackage("not-the-registrys")
	live.put("/catalog/"+refused+"/modules/x.tar.gz", rawForeign)
	live.pack(t, "/catalog/"+refused+"/catalog.json", refused, atOwn, foreign,
		catalogEntry{ID: "x", Version: "1.0.0", SHA256: shaForeign, Asset: "modules/x.tar.gz", Size: int64(len(rawForeign))})

	dir := newStandInDirectory(t)
	netDirAddress = dir.serve().URL
	seed, m := newDep(t, "Seeder", true), newDep(t, "M", true)
	for _, d := range []*dep{seed, m} {
		netSounds(d)
		signedInAlone(t, d)
		dir.known[d.h.netw.id.Fingerprint] = "account-" + d.name
	}
	switchedOn(t, m) // (the seeder is in while it seeds; a member, once its player switches it on)
	seed.h.netw.mu.Lock()
	seed.h.netw.saysPlatform = seedsAs
	seed.h.netw.mu.Unlock()
	asSeeder(t, seed)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	sn := seed.h.netw
	eventually(t, "the seeder holds this build's package and its own platform's", func() bool {
		sn.round(ctx)
		return sn.st.has(shaOwn) && sn.st.has(shaOther)
	})
	if sn.st.has(shaBad) {
		t.Fatal("the seeder kept a package whose bytes are not the ones signed")
	}
	sn.mu.Lock()
	why := sn.wantErr[shaBad]
	sn.mu.Unlock()
	if why == "" {
		t.Fatal("the seeder says nothing of the package it refused")
	}
	if sn.seedCurrent(refused) != nil || sn.st.has(shaForeign) {
		t.Fatal("the seeder kept a pack that Pung's key did not sign, or what it names")
	}
	sn.mu.Lock()
	why = sn.seedErr[refused]
	sn.mu.Unlock()
	if !strings.Contains(why, "not signed") {
		t.Fatalf("why the third platform's pack was not kept: %q", why)
	}
	h := sn.helloBase()
	want := []string{packPlatform, seedsAs}
	sort.Strings(want)
	if h.Platform != seedsAs || strings.Join(h.Platforms, ",") != strings.Join(want, ",") || h.Packs[packPlatform] != atOwn {
		t.Fatalf("the seeder's hello: platform %q, serves %v, packs %v", h.Platform, h.Platforms, h.Packs)
	}

	// the member: its own pack from pung.live is out of reach; it comes from the seeder
	mn := m.h.netw
	eventually(t, "the member has its platform's pack from the seeder", func() bool {
		mn.round(ctx)
		sn.round(ctx)
		doc := mn.signedPackDoc()
		return doc != nil && doc.GeneratedAt == atOwn
	})
	sm := mn.memberByID(sn.id.Fingerprint)
	if sm == nil || sm.Platform != seedsAs || !sm.serves(packPlatform) || sm.serves(refused) {
		t.Fatalf("the member's view of the seeder: %+v", sm)
	}
	if err := mn.Get(shaOwn, int64(len(rawOwn))); err != nil || !mn.st.has(shaOwn) {
		t.Fatalf("the member installs from the seeder: %v", err)
	}
	got, _ := os.ReadFile(mn.st.path(shaOwn))
	if string(got) != string(rawOwn) {
		t.Fatal("what the member got is not the signed package")
	}
	if mn.st.has(shaOther) {
		t.Fatal("the member took a package of another platform")
	}
	// a platform the seeder holds no pack of is answered as such
	var out map[string]any
	if err := mn.callJSON(ctx, sm, "GET", netProtocol+"/pack?platform="+refused, nil, &out); err == nil {
		t.Fatalf("the seeder handed out a pack for %s: %v", refused, out)
	}
}

// The packs of the past stay 30 days after a newer one came, and under a
// ceiling the oldest go first; a package no kept pack names goes with them.
// The newest pack of every platform is always held.
func TestASeederKeepsOldPacksForAWhileAndUnderItsCeiling(t *testing.T) {
	netWorld(t)
	live := newStandInLive(t)
	oldPacks, oldURL := seedPacks, packURL
	t.Cleanup(func() { seedPacks, packURL = oldPacks, oldURL })
	packURL = "http://127.0.0.1:1/catalog/catalog.json"
	seedPacks = map[string]string{packPlatform: live.url("/catalog/catalog.json")}

	seed := newDep(t, "Seeder", true)
	asSeeder(t, seed)
	n := seed.h.netw
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pkg := map[string]string{}
	ent := func(id string) catalogEntry {
		sha, raw := bigPackage(id, 400<<10)
		pkg[id] = sha
		live.put("/catalog/modules/"+id+".tar.gz", raw)
		return catalogEntry{ID: id, Version: "1.0.0", SHA256: sha, Asset: "modules/" + id + ".tar.gz", Size: int64(len(raw))}
	}
	step := func(at string, ents ...catalogEntry) {
		t.Helper()
		live.pack(t, "/catalog/catalog.json", packPlatform, at, netPackKey, ents...)
		n.seedFollow(ctx)
		n.fetchRound(ctx)
		n.seedPrune()
	}
	has := func(ids ...string) string {
		var s []string
		for _, id := range ids {
			if n.st.has(pkg[id]) {
				s = append(s, id)
			}
		}
		return strings.Join(s, ",")
	}
	packs := func() int { return len(n.seedHeld()) }

	t0 := time.Now().UTC().Add(-3 * time.Hour)
	step(t0.Format(time.RFC3339), ent("a"), ent("b"))
	if has("a", "b") != "a,b" {
		t.Fatalf("the first pack's packages: %q", has("a", "b"))
	}
	step(t0.Add(time.Hour).Format(time.RFC3339), ent("b"), ent("c"))
	if has("a", "b", "c") != "a,b,c" || packs() != 2 {
		t.Fatalf("after a newer pack: %q held, %d packs", has("a", "b", "c"), packs())
	}

	// the newer one came 31 days ago: the old pack and what only it named go
	stamp, _ := seedStamp(t0.Add(time.Hour).Format(time.RFC3339))
	then := time.Now().Add(-31 * 24 * time.Hour)
	if err := os.Chtimes(filepath.Join(n.seedDir(), packPlatform, stamp+".json"), then, then); err != nil {
		t.Fatal(err)
	}
	n.seedForget()
	n.seedPrune()
	if has("a", "b", "c") != "b,c" || packs() != 1 {
		t.Fatalf("31 days after: %q held, %d packs", has("a", "b", "c"), packs())
	}

	// a third pack: the second stays (it was replaced just now) until the ceiling says otherwise
	step(t0.Add(2*time.Hour).Format(time.RFC3339), ent("d"))
	if has("b", "c", "d") != "b,c,d" || packs() != 2 {
		t.Fatalf("after the third pack: %q held, %d packs", has("b", "c", "d"), packs())
	}
	raw, _ := json.Marshal(map[string]any{"net_seed_mb": 1})
	if _, err := seed.h.settings.update(raw); err != nil {
		t.Fatal(err)
	}
	n.seedPrune()
	if has("b", "c", "d") != "d" || packs() != 1 {
		t.Fatalf("under a ceiling of 1 MB: %q held, %d packs", has("b", "c", "d"), packs())
	}
	// and the current pack is held whatever the ceiling
	step(t0.Add(3*time.Hour).Format(time.RFC3339), ent("e"), ent("f"), ent("g"))
	n.seedPrune()
	if has("e", "f", "g") != "e,f,g" {
		t.Fatalf("the current pack over the ceiling: %q held", has("e", "f", "g"))
	}
}

// What a member is asked for, by the platforms it says it serves
func TestAPackageIsAskedOfWhoServesThePlatform(t *testing.T) {
	o := otherPlatforms()
	cases := []struct {
		m      netMember
		serves bool
		pack   string
	}{
		{netMember{Pack: "p"}, true, "p"},                         // said nothing: from before platforms
		{netMember{Platform: packPlatform, Pack: "p"}, true, "p"}, // its own
		{netMember{Platform: o[0], Pack: "p"}, false, ""},         // another platform's member
		{netMember{Platform: o[0], Pack: "p", Platforms: []string{o[0], packPlatform},
			Packs: map[string]string{packPlatform: "q"}}, true, "q"}, // a seeder that serves this one
		{netMember{Platform: o[0], Platforms: []string{o[0], o[1]}}, false, ""}, // a seeder that does not
	}
	for i, c := range cases {
		if got := c.m.serves(packPlatform); got != c.serves {
			t.Errorf("case %d: serves %v, want %v", i, got, c.serves)
		}
		if got := c.m.packOf(packPlatform); got != c.pack {
			t.Errorf("case %d: pack %q, want %q", i, got, c.pack)
		}
	}
}

// Every platform a release carries a pack for is one a seeder reads (the Linux packs came in 0.19.0, and without them
// here a Linux player's instruments had nobody on the network to seed them): the names are publish-catalog.sh's and
// the URL the place where it puts each.
func TestASeederReadsEveryReleasedPlatformsPack(t *testing.T) {
	for _, p := range []string{"push3-x86_64", "macos-arm64", "windows-x86_64", "linux-x86_64", "linux-aarch64"} {
		u, ok := seedPacks[p]
		if !ok {
			t.Errorf("a seeder does not read %s's pack", p)
			continue
		}
		if p != "push3-x86_64" && u != "https://pung.live/catalog/"+p+"/catalog.json" {
			t.Errorf("%s's pack is read from %s, not where publish-catalog.sh puts it", p, u)
		}
	}
}
