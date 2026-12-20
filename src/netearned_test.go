package main

// netearned_test.go: the modules the signed pack names as earned (Pung's own
// source is the one meant) go to players who share both their stacks and
// their presets (network.go, "earned by sharing"; the owner, 2026-11-30).
// Held here:
//
//   - a seeder holds an earned module whatever it shares, and gives it to a member
//     that shares both its stacks and its presets - and to nobody else
//   - a deployment that does not give cannot install one, and is told what
//     to do in the words the page shows
//   - an earned module that came through the network sleeps when the sharing stops,
//     with its own reason, and wakes when both are back; a module from
//     another source that came the same way does not

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func seeds(t *testing.T, d *dep) {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"net_seed": true})
	if _, err := d.h.settings.update(raw); err != nil {
		t.Fatal(err)
	}
}

func shares(t *testing.T, d *dep, stacks, presets bool) {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"share_stacks": stacks, "share_presets": presets})
	if _, err := d.h.settings.update(raw); err != nil {
		t.Fatal(err)
	}
	d.h.netw.helloChanged()
}

// earnedOn: the signed pack names Pung's own source as earned
// (catalogDoc.Earned), written into the pack on disk and signed, as a release's
// is (scripts/catalog-policy.json): set in memory alone, a reading of the pack by
// the network's own round dropped it again, and the tests that rely on it failed
// now and then under a loaded machine (2026-12-09).
func earnedOn(t *testing.T, d *dep) {
	t.Helper()
	mm := d.h.mods
	mm.packMu.Lock()
	defer mm.packMu.Unlock()
	mm.mu.Lock()
	if mm.cat == nil {
		mm.mu.Unlock()
		t.Fatal("no pack to name an earned source in")
	}
	doc := *mm.cat
	doc.Earned = []string{"pung"}
	raw, err := json.Marshal(doc)
	if err != nil {
		mm.mu.Unlock()
		t.Fatal(err)
	}
	writeFileAtomic(mm.path("pack.json"), raw)
	writeFileAtomic(mm.path("pack.json.sig"), []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(netPackKey, raw))))
	mm.cat = &doc
	mm.mu.Unlock()
}

// The default: the pack names nothing as earned, and a module of Pung's own source is
// open to everyone, sleeps for nothing, and is fetched from pung.live like
// any other (the owner, 2026-11-30: off at this time).
func TestWithNothingEarnedEverythingIsOpen(t *testing.T) {
	netWorld(t)
	d := newDep(t, "Open", true)
	joinNetwork(t, d, "open", netShares{}) // a member
	sha, raw := aPackage("vivace")
	e := catalogEntry{ID: "vivace", Name: "Vivace", Version: "1.0.0", SHA256: sha, Asset: "vivace.tar.gz",
		Size: int64(len(raw)), Origin: "pung"}
	givePack(t, d, time.Now().UTC().Format(time.RFC3339), e)
	if d.h.netw.earned(e) || !d.h.netw.mayHave(e) {
		t.Fatal("with nothing named as earned in the pack, Pung's own module is withheld")
	}
	served := false
	for _, src := range d.h.mods.assetSources(e) {
		served = served || strings.HasPrefix(src, "http")
	}
	if !served {
		t.Fatal("with nothing named as earned, pung.live is not among the places to fetch it from")
	}
	for _, r := range d.h.mods.view()["modules"].([]moduleRow) {
		if r.ID == "vivace" && (r.Earned || r.Status == "earn") {
			t.Fatalf("with nothing named as earned, the row says earned=%v status=%q", r.Earned, r.Status)
		}
	}
	d.h.netw.packageCame(sha)
	d.h.netw.moduleCame("vivace", sha)
	if s, _ := d.h.sleepingWhy("vivace"); s {
		t.Fatal("with nothing named as earned, a module that came through the network sleeps for the sharing")
	}
}

func TestAnEarnedModuleGoesOnlyToThoseWhoShare(t *testing.T) {
	netWorld(t)
	seed, taker, miser := newDep(t, "Seed", true), newDep(t, "Taker", true), newDep(t, "Miser", true)
	joinNetwork(t, seed, "seed", netShares{})
	joinNetwork(t, taker, "taker", netShares{Stacks: true, Presets: true})
	joinNetwork(t, miser, "miser", netShares{Presets: true}) // one of the two is not both
	seeds(t, seed)

	sha, raw := aPackage("vivace")
	earned := catalogEntry{ID: "vivace", Name: "Vivace", Version: "1.0.0", SHA256: sha, Asset: "vivace.tar.gz",
		Size: int64(len(raw)), Origin: "pung"}
	psha, praw := aPackage("plaits")
	plain := catalogEntry{ID: "plaits", Name: "Plaits", Version: "1.0.0", SHA256: psha, Asset: "plaits.tar.gz",
		Size: int64(len(praw)), Origin: "schwung"}
	at := time.Now().UTC().Format(time.RFC3339)
	for _, d := range []*dep{seed, taker, miser} {
		givePack(t, d, at, earned, plain)
		earnedOn(t, d)
	}
	// the seeder holds both, as the release put them there
	for _, p := range [][2]any{{sha, raw}, {psha, praw}} {
		s, b := p[0].(string), p[1].([]byte)
		if _, err := seed.h.netw.st.take(s, strings.NewReader(string(b)), int64(len(b))); err != nil {
			t.Fatal(err)
		}
	}
	if !seed.h.netw.mayHave(earned) {
		t.Fatal("a seeder may not hold an earned module: then nobody could ever be given one")
	}
	if !taker.h.netw.mayHave(earned) || miser.h.netw.mayHave(earned) {
		t.Fatal("who may have an earned module is not who gives both")
	}
	if !miser.h.netw.mayHave(plain) {
		t.Fatal("a module from another source is gated like an earned module")
	}

	// everybody knows the seeder, and the seeder knows what each shares
	for _, d := range []*dep{taker, miser} {
		meet(t, d, seed)
		meet(t, seed, d)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	// the one that gives both is given
	if err := taker.h.netw.Get(sha, int64(len(raw))); err != nil {
		t.Fatalf("a member that shares both was refused an earned module: %v", err)
	}
	if !taker.h.netw.st.has(sha) {
		t.Fatal("the earned module did not arrive in the taker's store")
	}
	// the one that does not is refused, in the words the page shows -
	// and is still given a module from another source
	err := miser.h.netw.get(ctx, sha, int64(len(raw)))
	if err == nil {
		t.Fatal("a member that does not share both was given an earned module")
	}
	if !strings.Contains(err.Error(), "share") {
		t.Fatalf("the refusal does not say what to do: %v", err)
	}
	if miser.h.netw.st.has(sha) {
		t.Fatal("the earned module is in the miser's store")
	}
	if err := miser.h.netw.get(ctx, psha, int64(len(praw))); err != nil {
		t.Fatalf("a module from another source was refused to a member that shares one thing: %v", err)
	}

	// nor can it be installed: refused before anything is fetched
	if err := miser.h.mods.install("vivace"); err == nil || !strings.Contains(err.Error(), "share") {
		t.Fatalf("install of an earned module on a deployment that does not give: %v", err)
	}
	// and the page is told so, in place of Install
	for _, r := range miser.h.mods.view()["modules"].([]moduleRow) {
		if r.ID == "vivace" {
			if r.Status != "earn" || !r.Earned {
				t.Fatalf("the miser's row for the earned module: status %q earned %v", r.Status, r.Earned)
			}
		}
		if r.ID == "plaits" && r.Status != "available" {
			t.Fatalf("the miser's row for a module from another source: %q", r.Status)
		}
	}
	for _, r := range taker.h.mods.view()["modules"].([]moduleRow) {
		if r.ID == "vivace" && r.Status == "earn" {
			t.Fatal("the taker, which gives both, is told to earn")
		}
	}

	// pung.live's open download is not among an earned module's sources, and is among
	// another module's
	for _, src := range taker.h.mods.assetSources(earned) {
		if strings.HasPrefix(src, "http") {
			t.Fatalf("an earned module would be fetched from %s, which does not serve it", src)
		}
	}
	served := false
	for _, src := range taker.h.mods.assetSources(plain) {
		served = served || strings.HasPrefix(src, "http")
	}
	if !served {
		t.Fatal("a module from another source lost pung.live as a place to fetch it from")
	}
}

func TestAnEarnedModuleSleepsWhenTheSharingStops(t *testing.T) {
	netWorld(t)
	d := newDep(t, "Dana", true)
	joinNetwork(t, d, "dana", netShares{Stacks: true, Presets: true})
	sha, raw := aPackage("vivace")
	earned := catalogEntry{ID: "vivace", Name: "Vivace", Version: "1.0.0", SHA256: sha, Asset: "vivace.tar.gz",
		Size: int64(len(raw)), Origin: "pung"}
	psha, praw := aPackage("plaits")
	plain := catalogEntry{ID: "plaits", Name: "Plaits", Version: "1.0.0", SHA256: psha, Asset: "plaits.tar.gz",
		Size: int64(len(praw)), Origin: "schwung"}
	givePack(t, d, time.Now().UTC().Format(time.RFC3339), earned, plain)
	earnedOn(t, d)
	// both came through the network and were installed from it
	d.h.netw.packageCame(sha)
	d.h.netw.moduleCame("vivace", sha)
	d.h.netw.packageCame(psha)
	d.h.netw.moduleCame("plaits", psha)

	if s, _ := d.h.sleepingWhy("vivace"); s {
		t.Fatal("an earned module sleeps while its player gives both")
	}
	// stacks off (presets on: still in the network, whose price they are since 2026-12-20): the earned module
	// sleeps, and says why; the other does not
	shares(t, d, false, true)
	if s, why := d.h.sleepingWhy("vivace"); !s || why != whySleepingEarned {
		t.Fatalf("the earned module after the sharing stopped: asleep=%v why=%q", s, why)
	}
	if s, _ := d.h.sleepingWhy("plaits"); s {
		t.Fatal("a module from another source sleeps because the sharing stopped")
	}
	if c := d.h.netw.sleepingCount(); c["modules"] != 1 {
		t.Fatalf("the page would say %d modules sleep; one does", c["modules"])
	}
	// both back: it wakes, with no fetch and no network
	shares(t, d, true, true)
	if s, _ := d.h.sleepingWhy("vivace"); s {
		t.Fatal("the earned module did not wake when both were switched on again")
	}
	// and leaving the network sleeps both, as before, with the older reason
	raw2, _ := json.Marshal(map[string]any{"network_off": true})
	if _, err := d.h.settings.update(raw2); err != nil {
		t.Fatal(err)
	}
	if s, why := d.h.sleepingWhy("vivace"); !s || why != whySleeping {
		t.Fatalf("the earned module after leaving the network: asleep=%v why=%q", s, why)
	}
	if s, _ := d.h.sleepingWhy("plaits"); !s {
		t.Fatal("what the network gave did not sleep when the player left it")
	}
}
