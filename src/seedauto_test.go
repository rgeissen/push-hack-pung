package main

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// A seeder holds what pung.live publishes, by itself: no page opened, nobody
// pressing anything. Until 2026-12-02 a seeder read the pack only when its
// page was opened (or at a start), so the three instruments published that
// day reached the DiskStation's seeder when it was nudged by hand. And the
// look costs the signature's few bytes while nothing has changed.
func TestASeederHoldsWhatIsPublishedByItself(t *testing.T) {
	netWorld(t)

	// pung.live: the pack, its signature and the packages, changed under it
	// as a publish changes them
	var mu sync.Mutex
	files := map[string][]byte{}
	var packHits, sigHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/catalog/catalog.json":
			packHits.Add(1)
		case "/catalog/catalog.json.sig":
			sigHits.Add(1)
		}
		mu.Lock()
		b, ok := files[r.URL.Path]
		mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b) //nolint:errcheck
	}))
	defer srv.Close()
	publish := func(at string, pkgs map[string][]byte) {
		var ents []catalogEntry
		mu.Lock()
		defer mu.Unlock()
		for id, raw := range pkgs {
			sha, _ := aPackageOf(raw)
			ents = append(ents, catalogEntry{ID: id, Version: "1.0.0", SHA256: sha, Asset: "modules/" + id + ".tar.gz", Size: int64(len(raw))})
			files["/catalog/modules/"+id+".tar.gz"] = raw
		}
		doc, _ := json.Marshal(catalogDoc{CatalogVersion: 1, Platform: packPlatform, GeneratedAt: at, Modules: ents})
		files["/catalog/catalog.json"] = doc
		files["/catalog/catalog.json.sig"] = []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(netPackKey, doc)))
	}
	// set before the deployment is made and put back after it has stopped
	// (cleanups run last first): its loop reads it while it runs
	oldURL := packURL
	t.Cleanup(func() { packURL = oldURL })
	packURL = srv.URL + "/catalog/catalog.json"

	_, rawOld := aPackage("old-instrument")
	publish("2026-12-01T10:00:00Z", map[string][]byte{"old": rawOld})

	dir := newStandInDirectory(t)
	netDirAddress = dir.serve().URL // (set before the deployment, and left: TestTheNetworkCarriesModulesEndToEnd)
	seed := newDep(t, "Seeder", true)
	netSounds(seed)
	signedInAlone(t, seed)
	dir.known[seed.h.netw.id.Fingerprint] = "account-seeder"
	raw, _ := json.Marshal(map[string]any{"net_seed": true})
	if _, err := seed.h.settings.update(raw); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	shaOld, _ := aPackageOf(rawOld)
	t.Cleanup(func() {
		if t.Failed() {
			mm := seed.h.mods
			mm.mu.Lock()
			t.Logf("on=%v seeder=%v source=%q packErr=%q catErr=%q entries=%d", seed.h.netw.on(), seed.h.netw.seeder(), mm.catSource, mm.packErr, mm.catErr, len(mm.cat.Modules))
			mm.mu.Unlock()
			seed.h.netw.mu.Lock()
			t.Logf("want errors: %v", seed.h.netw.wantErr)
			seed.h.netw.mu.Unlock()
		}
	})
	eventually(t, "the seeder holds the pack it was started with", func() bool {
		seed.h.netw.round(ctx)
		return seed.h.netw.st.has(shaOld)
	})

	// nothing published since: a look asks for the signature and not the pack
	age := func() {
		seed.h.mods.mu.Lock()
		seed.h.mods.catFetched = time.Now().Add(-2 * catalogTTL)
		seed.h.mods.mu.Unlock()
	}
	before, sigBefore := packHits.Load(), sigHits.Load()
	age()
	seed.h.netw.round(ctx)
	if sigHits.Load() == sigBefore {
		t.Fatal("the seeder did not look at pung.live once its pack was old")
	}
	if packHits.Load() != before {
		t.Fatal("an unchanged pack was fetched again whole")
	}

	// a publish: a new instrument and an update, and nobody opens a page
	_, rawNew := aPackage("new-instrument")
	_, rawOld2 := aPackage("old-instrument-2")
	publish("2026-12-02T12:40:00Z", map[string][]byte{"old": rawOld2, "new": rawNew})
	shaNew, _ := aPackageOf(rawNew)
	shaOld2, _ := aPackageOf(rawOld2)
	age()
	eventually(t, "the seeder holds the new instrument and the update", func() bool {
		seed.h.netw.round(ctx)
		return seed.h.netw.st.has(shaNew) && seed.h.netw.st.has(shaOld2)
	})
	if doc := seed.h.netw.signedPackDoc(); doc == nil || doc.GeneratedAt != "2026-12-02T12:40:00Z" {
		t.Fatalf("the seeder does not pass on the new pack: %+v", doc)
	}
	seed.h.mods.mu.Lock()
	src, by := seed.h.mods.catSource, seed.h.mods.catURL
	seed.h.mods.mu.Unlock()
	if src != "pung.live" || !strings.HasPrefix(by, srv.URL) {
		t.Fatalf("the seeder goes by %q (%s)", by, src)
	}
}

// aPackageOf: the checksum of a package's bytes
func aPackageOf(raw []byte) (string, []byte) {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), raw
}
