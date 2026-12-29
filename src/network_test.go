package main

// network_test.go: the open instrument network (docs/OPEN-NETWORK.md),
// with whole deployments in one process - a seeder, a member that has a
// module and a member that wants it - as peers_test.go does for the first
// tier.
//
// What is held here: a stranger can hand over a module and nothing else; a
// module that needs files of its player's is on this network in no shape at
// all; and opting out of stacks and presets is opting out of receiving them.

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// ---- the world ------------------------------------------------------------

// netWorld: the first tier's world (peers_test.go) and, beside it, a pack
// key of the tests' own, so a signed pack can be made here.
func netWorld(t *testing.T) {
	t.Helper()
	peerWorld(t)
	netOnce.Do(func() {
		netAllowLoopback = true
		os.Setenv("PUNG_NO_PORTMAP", "1") // (no router to ask in a test: it would wait for one)
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		netPackKey = priv
		packKey = pub
		netRound, netFirstRound = 200*time.Millisecond, 50*time.Millisecond
		netGreetIn, netAnnounceIn = 0, 10*time.Millisecond
		netChangedIn = 60 * time.Millisecond
		downsEvery = 0 // (pung.live's words about objects are asked for whenever a test asks)
		netGetWait, netCallWait = 10*time.Second, 5*time.Second
		netDirAddress = "http://127.0.0.1:1" // (no directory in these tests unless one is set up)
		// and the index at the directory's address, a stand-in's or nobody's: until 2026-12-02 every
		// test of the network announced its library to the real index.pung.live
		netIndexAddress = ""
	})
}

var (
	netOnce    sync.Once
	netPackKey ed25519.PrivateKey
)

// signedInAlone: its player signed in on pung.live and added this one
// deployment to their account (the inner circle). That is what turns the
// outer circle on by itself (network.go, signedIn).
func signedInAlone(t *testing.T, d *dep) {
	t.Helper()
	sg := signGrant(t, peerWorldKey, "account-"+strings.ToLower(d.name)+"-x", grantSerial.Add(1), d)
	if err := d.pl.ps.register([]peer{d.peer()}, sg); err != nil {
		t.Fatalf("%s is signed in: %v", d.name, err)
	}
}

// switchedOn: its player switches the network on on its own page (sharingRule: presets and stacks with it). A
// signed-in Pung is out of the network until then (the owner, 2026-12-20).
func switchedOn(t *testing.T, d *dep) {
	t.Helper()
	raw, _ := json.Marshal(sharingRule(d.h.settings.get(), map[string]any{"network_on": true, "network_off": false}))
	if _, err := d.h.settings.update(raw); err != nil {
		t.Fatal(err)
	}
}

// joinNetwork: its player is signed in and shares presets (the price of the
// network: netOff), with a membership pung.live signed for it (here: the
// test's key).
func joinNetwork(t *testing.T, d *dep, nick string, shares netShares) {
	t.Helper()
	netSounds(d)
	signedInAlone(t, d)
	// (presets are the price of being in the network at all: netOff, the owner 2026-12-20; a member shares them)
	patch := map[string]any{"share_stacks": shares.Stacks, "share_presets": true}
	raw, _ := json.Marshal(patch)
	if _, err := d.h.settings.update(raw); err != nil {
		t.Fatal(err)
	}
	if _, err := d.h.netw.takeGrant(signNetGrant(t, d.h.netw.id.Fingerprint, nick, 30*24*time.Hour)); err != nil {
		t.Fatalf("%s joins: %v", d.name, err)
	}
	d.h.netw.setNick(nick)
}

// sharesNothing: a deployment whose player shares no presets. Presets are the price of the network (netOff, the
// owner 2026-12-20), so it is out of it: it may not take, and it gives nothing. Until then such a deployment was a
// member that could look and not take.
func sharesNothing(t *testing.T, d *dep) {
	t.Helper()
	raw, _ := json.Marshal(sharingRule(d.h.settings.get(), map[string]any{"share_presets": false, "share_stacks": false}))
	if _, err := d.h.settings.update(raw); err != nil {
		t.Fatal(err)
	}
	if d.h.netw.on() {
		t.Fatalf("%s shares no presets and is still in the network", d.name)
	}
}

// signNetGrant: pung.live's word that this deployment may be in the network
func signNetGrant(t *testing.T, member, nick string, life time.Duration) signedGrant {
	t.Helper()
	g := netGrant{V: 1, Kind: netGrantKind, Account: "account-" + member[:6], Member: member, Nick: nick,
		Issued: time.Now().UTC().Add(-time.Minute), Expires: time.Now().UTC().Add(life)}
	raw, _ := json.Marshal(g)
	sig := ed25519.Sign(peerWorldKey, append([]byte(netGrantContext), raw...))
	return signedGrant{Grant: base64.StdEncoding.EncodeToString(raw), Sig: base64.StdEncoding.EncodeToString(sig)}
}

// meet: a knows b (as the directory would tell it), by b's own grant
func meet(t *testing.T, a, b *dep) {
	t.Helper()
	nb := b.h.netw
	sg, _ := nb.heldGrant()
	m := netMember{ID: nb.id.Fingerprint, Nick: nb.nick(), Grant: sg, Shares: nb.shares(), Version: buildVersion,
		Seeder: nb.seeder(), Addrs: []string{fmt.Sprintf("127.0.0.1:%d", nb.port)}}
	if n := a.h.netw.learn([]netMember{m}); n != 1 {
		t.Fatalf("%s did not take %s as a member", a.name, b.name)
	}
}

// aPackage: bytes that stand for a module's package, and their checksum
func aPackage(what string) (string, []byte) {
	raw := []byte(strings.Repeat(what+"-package-", 64))
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), raw
}

// givePack: a signed pack document naming these modules, as pung.live
// serves one, put where this deployment keeps the one it goes by.
func givePack(t *testing.T, d *dep, at string, ents ...catalogEntry) {
	t.Helper()
	doc := catalogDoc{CatalogVersion: 1, Platform: packPlatform, GeneratedAt: at, BaseURL: "https://example.invalid/catalog", Modules: ents}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(netPackKey, raw))
	mm := d.h.mods
	mm.packMu.Lock() // (not under a reading the round has begun: it would end after this)
	defer mm.packMu.Unlock()
	os.MkdirAll(filepath.Dir(mm.path("pack.json")), 0o755)
	mm.keepPack(raw, []byte(sig), "") //nolint:errcheck
	// as a pack read from pung.live a moment ago: fresh for catalogTTL, so the
	// network's round (which reads the pack again once it is old) leaves what a
	// test changes in it alone
	mm.mu.Lock()
	mm.cat, mm.catURL, mm.catFetched, mm.catSource = &doc, "test", time.Now(), "pung.live"
	mm.mu.Unlock()
}

// signPack: a catalog as pung.live signed it, put where one is kept
func signPack(t *testing.T, d *dep, raw []byte) {
	t.Helper()
	mm := d.h.mods
	mm.packMu.Lock()
	defer mm.packMu.Unlock()
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(netPackKey, raw))
	mm.keepPack(raw, []byte(sig), "") //nolint:errcheck
}

// ---- the grant --------------------------------------------------------------

func TestANetworkGrantIsOnlyPungLivesWord(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	n := a.h.netw
	me := n.id.Fingerprint

	if _, err := n.takeGrant(signNetGrant(t, me, "Alex", time.Hour)); err != nil {
		t.Fatalf("a grant of this deployment's: %v", err)
	}
	if !n.member() {
		t.Fatal("it is not a member with a grant that holds")
	}

	// another key than pung.live's
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	_ = other
	g := netGrant{V: 1, Kind: netGrantKind, Account: "account-x", Member: me, Issued: time.Now(), Expires: time.Now().Add(time.Hour)}
	raw, _ := json.Marshal(g)
	_, forged, _ := ed25519.GenerateKey(rand.Reader)
	bad := signedGrant{Grant: base64.StdEncoding.EncodeToString(raw),
		Sig: base64.StdEncoding.EncodeToString(ed25519.Sign(forged, append([]byte(netGrantContext), raw...)))}
	if _, err := readNetGrant(bad, time.Now()); err == nil {
		t.Fatal("a grant signed by somebody else was taken")
	}

	// the first tier's grant, signed by pung.live, is not a membership
	first := signGrant(t, peerWorldKey, "account-one", 1, a)
	if _, err := readNetGrant(first, time.Now()); err == nil {
		t.Fatal("the other tier's grant was read as a membership")
	}
	// and a network grant is not the first tier's
	if _, err := readGrant(signNetGrant(t, me, "", time.Hour)); err == nil {
		t.Fatal("a membership was read as the other tier's grant")
	}

	// one that has run out
	if _, err := readNetGrant(signNetGrant(t, me, "", -time.Minute), time.Now()); err == nil {
		t.Fatal("a grant that has run out was taken")
	}
	// one for another deployment
	if _, err := n.takeGrant(signNetGrant(t, strings.Repeat("ab", 32), "", time.Hour)); err == nil {
		t.Fatal("another deployment's grant was taken")
	}
}

// A member must prove the grant is its own: the certificate the connection
// was made with is what the grant has to name.
func TestAGrantIsBoundToTheConnection(t *testing.T) {
	netWorld(t)
	a, b := newDep(t, "A", true), newDep(t, "B", true)
	joinNetwork(t, a, "Alex", netShares{})
	joinNetwork(t, b, "Bo", netShares{})
	meet(t, b, a)

	// B calls A with A's own grant in the header: it is not B's connection
	m := b.h.netw.memberByID(a.h.netw.id.Fingerprint)
	sgA, _ := a.h.netw.heldGrant()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req := netProtocol + "/have?sha=" + strings.Repeat("0", 64)
	// (a call made by hand, so the header can be another's)
	res, err := func() (int, error) {
		r, err := netRawCall(ctx, b.h.netw, m, "GET", req, sgA)
		if err != nil {
			return 0, err
		}
		defer r.Body.Close()
		return r.StatusCode, nil
	}()
	if err != nil {
		t.Fatalf("the call: %v", err)
	}
	if res != 403 {
		t.Fatalf("a grant of another deployment's was taken (%d)", res)
	}
	// with its own, the same call is answered
	sgB, _ := b.h.netw.heldGrant()
	r2, err := netRawCall(ctx, b.h.netw, m, "GET", req, sgB)
	if err != nil {
		t.Fatal(err)
	}
	defer r2.Body.Close()
	if r2.StatusCode != 200 {
		t.Fatalf("its own grant was refused (%d)", r2.StatusCode)
	}
}

func TestAStrangerWithoutAGrantIsRefused(t *testing.T) {
	netWorld(t)
	a, b := newDep(t, "A", true), newDep(t, "B", true)
	joinNetwork(t, a, "Alex", netShares{})
	joinNetwork(t, b, "Bo", netShares{})
	meet(t, b, a)
	m := b.h.netw.memberByID(a.h.netw.id.Fingerprint)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, err := netRawCall(ctx, b.h.netw, m, "GET", netProtocol+"/pack", signedGrant{})
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatalf("a caller with no grant was answered %d", res.StatusCode)
	}
}

// ---- a module ----------------------------------------------------------------

func TestAModuleTravelsBetweenStrangers(t *testing.T) {
	netWorld(t)
	a, b := newDep(t, "A", true), newDep(t, "B", false)
	joinNetwork(t, a, "Alex", netShares{})
	joinNetwork(t, b, "Bo", netShares{})
	meet(t, b, a)

	sha, raw := aPackage("braids")
	keepInStore(t, a, sha, raw)

	if b.h.netw.st.has(sha) {
		t.Fatal("B has it before anything happened")
	}
	if err := b.h.netw.Get(sha, int64(len(raw))); err != nil {
		t.Fatalf("the package did not come: %v", err)
	}
	if !b.h.netw.st.has(sha) {
		t.Fatal("it is not in B's store")
	}
	got, err := os.ReadFile(b.h.netw.st.path(sha))
	if err != nil || string(got) != string(raw) {
		t.Fatal("what came is not what was sent")
	}
	// and an install would read it from the disk, before pung.live
	e := catalogEntry{ID: "braids", SHA256: sha, Asset: "braids.tar.gz", Size: int64(len(raw))}
	givePack(t, b, time.Now().UTC().Format(time.RFC3339), e)
	srcs := b.h.mods.assetSources(e)
	if len(srcs) == 0 || !strings.HasPrefix(srcs[0], "file://") || !strings.Contains(srcs[0], sha) {
		t.Fatalf("the install would not read it from the store: %v", srcs)
	}
}

// A package is asked only of a member of the same kind of machine: a Push's
// package does not run on a Mac, and a Mac member holds none of a Push's.
// The hello says the platform, so a member met directly is known by it too.
// Everything else crosses between every kind (the directory names them all
// since 2026-12-01; the owner: a network split by platform "would be a major
// downturn").
func TestAPackageIsAskedOnlyOfItsOwnPlatform(t *testing.T) {
	netWorld(t)
	a, b := newDep(t, "A", true), newDep(t, "B", false)
	joinNetwork(t, a, "Alex", netShares{})
	joinNetwork(t, b, "Bo", netShares{})
	meet(t, b, a)
	sha, raw := aPackage("braids")
	keepInStore(t, a, sha, raw)

	nb := b.h.netw
	nb.mu.Lock()
	ma := nb.members[a.h.netw.id.Fingerprint]
	nb.mu.Unlock()
	if ma == nil {
		t.Fatal("B does not know A")
	}
	// (meet() only names A to B, as the directory would; the platform comes
	// with A's hello, which the greeting takes up)
	if h, err := nb.greet(context.Background(), ma); err != nil || h.Platform != packPlatform {
		t.Fatalf("A's hello does not say its platform: %+v (%v)", h, err)
	}
	nb.mu.Lock()
	said := ma.Platform
	nb.mu.Unlock()
	if said != packPlatform {
		t.Fatalf("B does not know A's platform from the hello: %q", said)
	}
	// A of another kind: never asked for a package, but still a member to
	// talk to (pages, ratings, presets and stacks cross between every kind).
	// A says so in its own hello (saysPlatform), so B's network loop, greeting
	// A again meanwhile, hears the same: set by hand on B's record, a greeting
	// put the true one back now and then (on a PC, one run in four).
	na := a.h.netw
	na.mu.Lock()
	na.saysPlatform = "another-machine"
	na.mu.Unlock()
	if h, err := nb.greet(context.Background(), ma); err != nil || h.Platform != "another-machine" {
		t.Fatalf("A's hello does not say the other platform: %+v (%v)", h, err)
	}
	nb.mu.Lock()
	said = ma.Platform
	nb.mu.Unlock()
	if said != "another-machine" {
		t.Fatalf("B does not take A's other platform from the hello: %q", said)
	}
	if err := nb.Get(sha, int64(len(raw))); err == nil || nb.st.has(sha) {
		t.Fatalf("a package was taken from a member of another platform (err %v)", err)
	}
	stillThere := false
	for _, m := range nb.askable() {
		if m.ID == a.h.netw.id.Fingerprint {
			stillThere = true
		}
	}
	if !stillThere {
		t.Fatal("a member of another platform is no longer asked anything: the network would split again")
	}
	// of its own kind again: it comes. A says so itself and B hears it in a greeting, as above: set by hand on B's
	// record, B's own network loop greeting A meanwhile put "another-machine" back (failed once under the whole
	// suite's load on a Mac, 2026-12-21)
	na.mu.Lock()
	na.saysPlatform = ""
	na.mu.Unlock()
	if h, err := nb.greet(context.Background(), ma); err != nil || h.Platform != packPlatform {
		t.Fatalf("A's hello does not say its own platform again: %+v (%v)", h, err)
	}
	if err := nb.Get(sha, int64(len(raw))); err != nil || !nb.st.has(sha) {
		t.Fatalf("the package did not come from a member of the same platform: %v", err)
	}
}

// What a member hands over is checked against the checksum that was asked
// for. Nothing else is ever written, whatever it sends.
func TestOnlyThePackageThatWasAskedForIsKept(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	st := a.h.netw.st
	sha, raw := aPackage("braids")

	// the right bytes under the right name
	if _, err := st.take(sha, strings.NewReader(string(raw)), int64(len(raw))); err != nil {
		t.Fatalf("the package itself: %v", err)
	}
	st.remove(sha)

	// something else under that name
	if _, err := st.take(sha, strings.NewReader("not the package"), 0); err == nil {
		t.Fatal("bytes that are not that package were kept")
	}
	if st.has(sha) {
		t.Fatal("something is in the store under that checksum")
	}
	if _, err := os.Stat(st.path(sha) + ".part"); err == nil {
		t.Fatal("what was refused was left behind")
	}
	// a size that does not match what comes
	if _, err := st.take(sha, strings.NewReader(string(raw)), int64(len(raw))+10); err == nil {
		t.Fatal("a package that stopped short was kept")
	}
	if st.has(sha) {
		t.Fatal("the short package is in the store")
	}
}

// The signed pack travels: this is how a module update reaches a deployment
// that cannot reach pung.live at all.
func TestASignedPackTravelsAndAnUnsignedOneDoesNot(t *testing.T) {
	netWorld(t)
	a, b := newDep(t, "A", true), newDep(t, "B", true)
	joinNetwork(t, a, "Alex", netShares{})
	joinNetwork(t, b, "Bo", netShares{})
	meet(t, b, a)
	meet(t, a, b)

	old := time.Now().Add(-48 * time.Hour).UTC().Format(time.RFC3339)
	newer := time.Now().UTC().Format(time.RFC3339)
	sha, _ := aPackage("braids")
	givePack(t, b, old, catalogEntry{ID: "braids", Version: "1.0.0", SHA256: sha, Asset: "braids.tar.gz"})
	givePack(t, a, newer, catalogEntry{ID: "braids", Version: "1.1.0", SHA256: sha, Asset: "braids.tar.gz"})

	greetBoth(t, a, b) // (each learns which pack the other holds)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	b.h.netw.packRound(ctx)
	doc := b.h.netw.signedPackDoc()
	if doc == nil || doc.GeneratedAt != newer {
		t.Fatalf("the newer pack did not come: %+v", doc)
	}
	if len(doc.Modules) != 1 || doc.Modules[0].Version != "1.1.0" {
		t.Fatalf("the pack that came says %+v", doc.Modules)
	}

	// a pack that is not signed with Pung's key is not taken, however new
	fake := catalogDoc{CatalogVersion: 1, Platform: packPlatform, GeneratedAt: time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
		Modules: []catalogEntry{{ID: "trojan", Version: "9.9.9"}}}
	fraw, _ := json.Marshal(fake)
	_, forged, _ := ed25519.GenerateKey(rand.Reader)
	fsig := base64.StdEncoding.EncodeToString(ed25519.Sign(forged, fraw))
	if err := b.h.netw.takePack(fraw, []byte(fsig), "nobody"); err == nil {
		t.Fatal("a pack signed by somebody else was taken")
	}
	if d := b.h.netw.signedPackDoc(); d == nil || d.GeneratedAt != newer {
		t.Fatal("the forged pack replaced the real one")
	}
}

// Two members hand over the same new pack at once, while others read the one here: every hand-over goes through,
// it is taken once, and whoever reads finds a pack with the signature that fits it.
func TestTwoMembersHandOverTheSamePackAtOnce(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{})
	sha, _ := aPackage("braids")
	at := time.Now().Add(-48 * time.Hour).UTC()
	givePack(t, a, at.Format(time.RFC3339), catalogEntry{ID: "braids", Version: "1.0.0", SHA256: sha, Asset: "braids.tar.gz"})
	mm := a.h.mods
	stop, readers := make(chan struct{}), sync.WaitGroup{}
	var torn atomic.Int64
	for r := 0; r < 3; r++ {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for {
				select {
				case <-stop:
					return
				default:
					if _, _, err := mm.packHere(); err != nil {
						torn.Add(1)
					}
				}
			}
		}()
	}
	for k := 1; k <= 40; k++ {
		doc := catalogDoc{CatalogVersion: 1, Platform: packPlatform, GeneratedAt: at.Add(time.Duration(k) * time.Minute).Format(time.RFC3339),
			BaseURL: "https://example.invalid/catalog", Modules: []catalogEntry{{ID: "braids", Version: fmt.Sprintf("1.%d.0", k), SHA256: sha, Asset: "braids.tar.gz"}}}
		raw, _ := json.Marshal(doc)
		sig := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(netPackKey, raw)))
		var took atomic.Int64
		var both sync.WaitGroup
		for m := 0; m < 4; m++ {
			both.Add(1)
			go func() {
				defer both.Done()
				kept, err := mm.keepPack(raw, sig, doc.GeneratedAt)
				if err != nil {
					t.Errorf("pack %d was not kept: %v", k, err)
				}
				if kept {
					took.Add(1)
				}
			}()
		}
		both.Wait()
		if took.Load() != 1 {
			t.Errorf("pack %d was taken %d times", k, took.Load())
		}
	}
	close(stop)
	readers.Wait()
	if torn.Load() > 0 {
		t.Errorf("%d readings found a pack whose signature did not fit", torn.Load())
	}
}

// ---- what is wanted ------------------------------------------------------------

func TestWhatADeploymentWants(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{})
	shaFree, _ := aPackage("free")
	shaEmu, _ := aPackage("emu")
	shaNew, _ := aPackage("new")
	// free and emu are installed here (version 0.0.1 in their module.json: none,
	// so anything newer counts); "new" is not installed at all
	givePack(t, a, time.Now().UTC().Format(time.RFC3339),
		catalogEntry{ID: "free", Version: "2.0.0", SHA256: shaFree, Asset: "free.tar.gz"},
		catalogEntry{ID: "emu", Version: "2.0.0", SHA256: shaEmu, Asset: "emu.tar.gz"},
		catalogEntry{ID: "new", Version: "1.0.0", SHA256: shaNew, Asset: "new.tar.gz"})

	want := map[string]bool{}
	for _, s := range a.h.netw.wantList() {
		want[s] = true
	}
	if !want[shaFree] || !want[shaEmu] {
		t.Fatalf("an update of what is installed here is not wanted: %v", want)
	}
	if want[shaNew] {
		t.Fatal("a module nobody installed is fetched before it is asked for")
	}

	// a seeder wants every package of the pack
	raw, _ := json.Marshal(map[string]any{"net_seed": true})
	a.h.settings.update(raw) //nolint:errcheck
	want = map[string]bool{}
	for _, s := range a.h.netw.wantList() {
		want[s] = true
	}
	if !want[shaNew] || len(want) != 3 {
		t.Fatalf("a seeder does not want the whole pack: %v", want)
	}
}

// ---- stacks and presets ---------------------------------------------------------

func TestSharingIsBothWaysOrNeither(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true) // shares both
	b := newDep(t, "B", true) // shares neither
	joinNetwork(t, a, "Alex", netShares{Stacks: true, Presets: true})
	joinNetwork(t, b, "Bo", netShares{})
	sharesNothing(t, b)
	givePreset(t, a, "free", "Fat Brass")
	givePreset(t, b, "free", "Bo's own")
	meet(t, a, b)
	meet(t, b, a)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	ask := func(from, to *dep, q netQuery) (netAnswer, error) {
		var out struct {
			Answer netAnswer `json:"answer"`
		}
		err := from.h.netw.callJSON(ctx, from.h.netw.memberByID(to.h.netw.id.Fingerprint),
			"POST", netProtocol+"/find", q, &out)
		return out.Answer, err
	}
	item := func(from, to *dep, id string) error {
		_, err := from.h.netw.callItem(ctx, from.h.netw.memberByID(to.h.netw.id.Fingerprint), "preset", id)
		return err
	}
	id := a.h.netw.offer("preset").Items[0].ID

	// B shares no presets, so B is not in the network at all (presets are its price: the owner, 2026-12-20). Until
	// then B was a member that could look and not take; now it neither takes nor gives, and does not answer.
	if _, err := b.h.netw.takeObject(ctx, "preset", id); err == nil {
		t.Fatal("a deployment that shares nothing took an item")
	}
	if _, err := a.h.netw.greet(ctx, a.h.netw.memberByID(b.h.netw.id.Fingerprint)); err == nil {
		t.Fatal("a deployment that shares nothing answered a greeting")
	}
	if err := item(a, b, strings.Repeat("d", 64)); err == nil {
		t.Fatal("a deployment that shares nothing handed an item over")
	}
	if ans, err := ask(a, b, netQuery{Kind: "preset"}); err == nil && len(ans.Items) != 0 {
		t.Fatalf("a deployment that shares nothing answered %d items", len(ans.Items))
	}

	// B says yes to presets: it is in, and it is both ways
	raw, _ := json.Marshal(sharingRule(b.h.settings.get(), map[string]any{"share_presets": true}))
	b.h.settings.update(raw) //nolint:errcheck
	if !b.h.netw.on() {
		t.Fatal("sharing presets did not bring B into the network")
	}
	b.h.netw.scanLibrary()
	b.h.netw.helloChanged()
	greetBoth(t, a, b)
	if err := item(b, a, id); err != nil {
		t.Fatalf("with both sharing: %v", err)
	}
	if ans, err := ask(a, b, netQuery{Kind: "preset"}); err != nil || len(ans.Items) != 1 || ans.Items[0].Name != "Bo's own" {
		t.Fatalf("what B offers now: %+v (%v)", ans.Items, err)
	}
}

// Nothing of a module that needs files of its player's is on this network:
// not its presets, not a stack that names it.
func TestAnEmulatorIsNotOnTheNetworkAtAll(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{Stacks: true, Presets: true})
	a.put("emu", "roms", "os.bin", "firmware") // (it needs a firmware: the other tier's)
	givePreset(t, a, "emu", "Factory 001")
	givePreset(t, a, "free", "Fat Brass")
	giveStack(t, a, "with-emu", []string{"emu"})
	giveStack(t, a, "free-only", []string{"free"})
	a.h.netw.scanLibrary()

	names := map[string]bool{}
	for _, it := range a.h.netw.offer("preset").Items {
		names[it.Name] = true
	}
	if names["Factory 001"] {
		t.Fatal("an emulator's preset is offered to the network")
	}
	if !names["Fat Brass"] {
		t.Fatal("a preset that may travel is not offered")
	}
	stacks := map[string]bool{}
	for _, it := range a.h.netw.offer("stack").Items {
		stacks[it.Name] = true
	}
	if stacks["with-emu"] {
		t.Fatal("a stack naming an emulator is offered to the network")
	}
	if !stacks["free-only"] {
		t.Fatalf("a stack that may travel is not offered: %v", stacks)
	}
	// and one that arrives all the same is refused
	raw, _ := json.Marshal(map[string]any{"name": "Factory 002", "module": "emu", "state": map[string]any{"a": 1}})
	if _, err := a.h.netw.keepIncoming("preset", raw, nil); err == nil {
		t.Fatal("an emulator's preset was taken in")
	}
}

func TestWhatComesInWaitsForItsPlayer(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true})
	raw, _ := json.Marshal(map[string]any{"name": "Keeper", "module": "free", "state": map[string]any{"cutoff": 0.5}})
	it, err := a.h.netw.keepIncoming("preset", raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.h.netw.incomingItems()) != 1 {
		t.Fatal("it is not waiting")
	}
	// it is not in the library until its player says so
	a.h.netw.scanLibrary()
	for _, o := range a.h.netw.offer("preset").Items {
		if o.Name == "Keeper" {
			t.Fatal("something from the network is in the library unasked")
		}
	}
	name, err := a.h.netw.adopt("preset", it.ID)
	if err != nil {
		t.Fatalf("taking it in: %v", err)
	}
	if name != "Keeper" {
		t.Fatalf("it was taken in as %q", name)
	}
	if len(a.h.netw.incomingItems()) != 0 {
		t.Fatal("it is still waiting after it was taken in")
	}
	// it is in the player's own library now
	list, err := a.h.sounds.store.List("free")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range list {
		found = found || s.Name == "Keeper"
	}
	if !found {
		t.Fatalf("it is not in the library after it was taken in: %+v", list)
	}
	// and the copy is NOT offered on: a player shares what they made, not
	// what they were given (without this an item bounces between two
	// members, under a new checksum each time). What is offered is the
	// object itself, as it came, under its own id: one more holder of it
	// (nethold_test.go has the whole of that).
	a.h.netw.scanLibrary()
	for _, o := range a.h.netw.offer("preset").Items {
		if o.Name == "Keeper" && o.ID != it.ID {
			t.Fatalf("the copy of what came from the network is offered on, as %s", o.ID[:12])
		}
		if o.Name == "Keeper" && o.By == "Alex" {
			t.Fatal("what was taken is offered under its taker's name")
		}
	}
	// a second one of the same name takes another, and the first stands
	it2, err := a.h.netw.keepIncoming("preset", raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	name2, err := a.h.netw.adopt("preset", it2.ID)
	if err != nil {
		t.Fatal(err)
	}
	if name2 == name {
		t.Fatal("it was written over the one that was here")
	}
}

// ---- the store ------------------------------------------------------------------

func TestTheStoreKeepsItsBudget(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	raw, _ := json.Marshal(map[string]any{"net_store_mb": 64}) // the smallest it takes
	a.h.settings.update(raw)                                   //nolint:errcheck
	st := a.h.netw.st
	big := strings.Repeat("x", 1<<20)
	var shas []string
	for i := 0; i < 70; i++ {
		s := sha256.Sum256([]byte(fmt.Sprint(i) + big))
		sha := hex.EncodeToString(s[:])
		if _, err := st.take(sha, strings.NewReader(fmt.Sprint(i)+big), 0); err != nil {
			t.Fatalf("%d: %v", i, err)
		}
		shas = append(shas, sha)
	}
	held, used := st.count()
	if used > 68<<20 {
		t.Fatalf("the store holds %d bytes, over its budget", used)
	}
	if held >= 70 {
		t.Fatalf("nothing was let go (%d held)", held)
	}
	if !st.has(shas[len(shas)-1]) {
		t.Fatal("the newest went first")
	}
}

// ---- the directory's proof ---------------------------------------------------------

func TestTheDirectoryIsToldByTheDeploymentItself(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	n := a.h.netw
	body := []byte(`{"v":1,"member":"` + n.id.Fingerprint + `"}`)
	cert, sig, err := n.dir.sign(body)
	if err != nil {
		t.Fatal(err)
	}
	got, err := verifyNetProof(cert, body, sig)
	if err != nil {
		t.Fatalf("its own proof: %v", err)
	}
	if got != n.id.Fingerprint {
		t.Fatalf("the proof says %s, not %s", got, n.id.Fingerprint)
	}
	if _, err := verifyNetProof(cert, append(body, ' '), sig); err == nil {
		t.Fatal("a changed announcement passed")
	}
	// another deployment's certificate with this one's signature
	b := newDep(t, "B", false)
	certB, _, err := b.h.netw.dir.sign(body)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifyNetProof(certB, body, sig); err == nil {
		t.Fatal("a signature made with another key passed")
	}
}

// ---- the switch -------------------------------------------------------------------

func TestNothingIsAnsweredWhileTheNetworkIsOff(t *testing.T) {
	netWorld(t)
	a, b := newDep(t, "A", true), newDep(t, "B", true)
	joinNetwork(t, a, "Alex", netShares{})
	joinNetwork(t, b, "Bo", netShares{})
	meet(t, b, a)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	m := b.h.netw.memberByID(a.h.netw.id.Fingerprint)
	if _, err := b.h.netw.greet(ctx, m); err != nil {
		t.Fatalf("while it is on: %v", err)
	}
	// A switches the network off
	raw, _ := json.Marshal(map[string]any{"network_off": true})
	a.h.settings.update(raw) //nolint:errcheck
	if _, err := b.h.netw.greet(ctx, m); err == nil {
		t.Fatal("a deployment with the network off answered a member")
	}
	// and its own first tier is untouched: the port still answers its player's own
	if a.h.peers == nil || a.h.peers.srv == nil {
		t.Fatal("the peer port went with the network's switch")
	}
}

func TestLeavingTakesTheMembershipAndNotTheFiles(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{})
	sha, raw := aPackage("braids")
	keepInStore(t, a, sha, raw)
	a.h.netw.leave()
	if a.h.netw.member() {
		t.Fatal("it is still a member")
	}
	if !a.h.netw.st.has(sha) {
		t.Fatal("what it had was taken away with the membership")
	}
	if len(a.h.netw.known()) != 0 {
		t.Fatal("it still knows the members")
	}
}

// ---- helpers ---------------------------------------------------------------------

// netRawCall: a request to a member with a grant of the test's choosing
// (none, or another deployment's), to see what is refused.
func netRawCall(ctx context.Context, n *network, m *netMember, method, path string, sg signedGrant) (*http.Response, error) {
	if m == nil || len(m.Addrs) == 0 {
		return nil, fmt.Errorf("no address")
	}
	req, err := http.NewRequestWithContext(ctx, method, "https://"+m.Addrs[0]+path, nil)
	if err != nil {
		return nil, err
	}
	if sg.Grant != "" {
		req.Header.Set(netGrantHeader, sg.Grant+"."+sg.Sig)
	}
	return n.pn.client(m.ID).Do(req)
}

// keepInStore: a package this deployment holds, as if it had installed it
func keepInStore(t *testing.T, d *dep, sha string, raw []byte) {
	t.Helper()
	if _, err := d.h.netw.st.take(sha, strings.NewReader(string(raw)), int64(len(raw))); err != nil {
		t.Fatalf("into the store: %v", err)
	}
}

// givePreset: a sound its player saved here (sounds_store.go's shape)
func givePreset(t *testing.T, d *dep, module, name string) {
	t.Helper()
	netSounds(d)
	// (saved in Pung by its player, as a save is: only what was created with the network is offered, origin.go)
	if _, err := d.h.sounds.store.SaveAs(module, name, `{"cutoff":0.5}`, madeMeta(d)); err != nil {
		t.Fatalf("a sound: %v", err)
	}
	d.h.netw.scanLibrary()
}

// madeMeta: what a save in Pung on this deployment writes about a sound (sounds_device.go, SaveAs)
func madeMeta(d *dep) *pungMeta {
	return &pungMeta{Created: time.Now().UTC().Format(time.RFC3339), Made: d.h.madeHere()}
}

// savedMeta: what a device's Save As writes about a sound saved from `from` (sounds_device.go, SaveAs): made here,
// and whether what it was saved from was brought in or came from the network
func savedMeta(d *dep, module string, from *soundRef) *pungMeta {
	m := madeMeta(d)
	if from != nil {
		f := *from
		m.From = &f
		m.Brought, m.OnNet = d.h.lineage(module, from)
	}
	return m
}

// netSounds: a sound library and a place for stacks (newDep makes neither)
func netSounds(d *dep) {
	if d.h.sounds == nil {
		d.h.sounds = newSoundLib(d.h, filepath.Join(d.h.dataDir, "presets"))
	}
	if d.h.stacks == nil {
		d.h.stacks = newStackKeep(d.h)
	}
}

// giveStack: a stack this deployment keeps, naming these modules
func giveStack(t *testing.T, d *dep, name string, modules []string) {
	t.Helper()
	// (kept in Pung on this deployment: what the network is offered, origin.go)
	doc := map[string]any{"pung_stack": 1, "name": name, "modules": []map[string]any{},
		"made_on": d.h.madeOnHere("test"), "taken": time.Now().UTC().Format(time.RFC3339)}
	list := []map[string]any{}
	for i, m := range modules {
		role := "synth"
		if i > 0 {
			role = "audio_fx"
		}
		list = append(list, map[string]any{"role": role, "id": m})
	}
	doc["modules"] = list
	raw, _ := json.Marshal(doc)
	dir := filepath.Join(d.h.dataDir, "stacks")
	os.MkdirAll(dir, 0o755) //nolint:errcheck
	if err := os.WriteFile(filepath.Join(dir, name+".json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	d.h.netw.scanLibrary()
}

// greetBoth: each says hello to the other, so each knows what the other shares
func greetBoth(t *testing.T, a, b *dep) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := a.h.netw.greet(ctx, a.h.netw.memberByID(b.h.netw.id.Fingerprint)); err != nil {
		t.Fatalf("A greets B: %v", err)
	}
	if _, err := b.h.netw.greet(ctx, b.h.netw.memberByID(a.h.netw.id.Fingerprint)); err != nil {
		t.Fatalf("B greets A: %v", err)
	}
}

// ---- the whole thing, with a directory ------------------------------------------

// standInDirectory: pung.live's directory as the account service answers it
// (site/account/net.go), so that core's side can be driven end to end here.
// It checks the proof, signs a membership for a fingerprint it knows, and
// names the other members.
type standInDirectory struct {
	t       *testing.T
	mu      sync.Mutex
	seen    string            // what it says it saw the caller at (host:port), where a test sets it
	known   map[string]string // fingerprint -> the account it belongs to
	members map[string]netMember
	asked   int
}

func newStandInDirectory(t *testing.T) *standInDirectory {
	return &standInDirectory{t: t, known: map[string]string{}, members: map[string]netMember{}}
}

func (d *standInDirectory) serve() *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/net/announce" {
			http.NotFound(w, r)
			return
		}
		var in struct {
			Announce json.RawMessage `json:"announce"`
			Cert     string          `json:"cert"`
			Sig      string          `json:"sig"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			http.Error(w, "bad", 400)
			return
		}
		id, err := verifyNetProof(in.Cert, in.Announce, in.Sig)
		if err != nil {
			writeJSON(w, 403, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		var a netAnnounce
		if json.Unmarshal(in.Announce, &a) != nil || !strings.EqualFold(a.Member, id) {
			writeJSON(w, 403, map[string]any{"ok": false, "error": "not its own announcement"})
			return
		}
		d.mu.Lock()
		d.asked++
		account, ok := d.known[id]
		if !ok {
			d.mu.Unlock()
			writeJSON(w, 200, map[string]any{"ok": true, "joined": false, "error": "not in an account"})
			return
		}
		g := netGrant{V: 1, Kind: netGrantKind, Account: account, Member: id, Nick: a.Nick,
			Issued: time.Now().UTC(), Expires: time.Now().UTC().Add(30 * 24 * time.Hour)}
		raw, _ := json.Marshal(g)
		sg := signedGrant{Grant: base64.StdEncoding.EncodeToString(raw),
			Sig: base64.StdEncoding.EncodeToString(ed25519.Sign(peerWorldKey, append([]byte(netGrantContext), raw...)))}
		// (the platform as pung.live's directory hands it on; a seeder's list of
		// platforms is not: a member learns it from the seeder's own hello)
		d.members[id] = netMember{ID: id, Nick: a.Nick, Addrs: a.Addrs, Seeder: a.Seeder,
			Shares: a.Shares, Pack: a.Pack, Grant: sg, Platform: a.Platform}
		others := []netMember{}
		for other, m := range d.members {
			if other != id && len(m.Addrs) > 0 {
				others = append(others, m)
			}
		}
		seen := d.seen
		d.mu.Unlock()
		writeJSON(w, 200, map[string]any{"ok": true, "joined": true, "grant": sg, "members": others, "wait": 60, "seen": seen})
	}))
	d.t.Cleanup(srv.Close)
	return srv
}

// A seeder, a member with an old pack and a member with none: the pack and
// the packages find their way to both, in any order, with no https at all.
func TestTheNetworkCarriesModulesEndToEnd(t *testing.T) {
	if inApp() {
		t.Skip("an app takes no package: its instruments come with it (errAppTakesNoPackage)")
	}
	netWorld(t)
	dir := newStandInDirectory(t)
	srv := dir.serve()
	// set before any deployment is made, and left: the loops of this test's
	// own deployments read it while they run, and putting it back under
	// them is a race of the test's own making (2026-11-30)
	netDirAddress = srv.URL

	seed := newDep(t, "Seeder", true)
	a := newDep(t, "A", true)
	b := newDep(t, "B", false) // it cannot be called: it only calls
	for _, d := range []*dep{seed, a, b} {
		netSounds(d)
		signedInAlone(t, d) // its player signed in
		switchedOn(t, d)    // and switched the network on (presets are its price: the owner, 2026-12-20)
		dir.known[d.h.netw.id.Fingerprint] = "account-" + d.name
	}
	raw, _ := json.Marshal(map[string]any{"net_seed": true})
	seed.h.settings.update(raw) //nolint:errcheck

	// the registry's pack, as the seeder has it: two modules, one of them an
	// update of what A has installed
	shaFree, rawFree := aPackage("free-2")
	shaEmu, rawEmu := aPackage("emu-2")
	shaNew, rawNew := aPackage("brand-new")
	at := time.Now().UTC().Format(time.RFC3339)
	ents := []catalogEntry{
		{ID: "free", Version: "2.0.0", SHA256: shaFree, Asset: "free.tar.gz", Size: int64(len(rawFree))},
		{ID: "emu", Version: "2.0.0", SHA256: shaEmu, Asset: "emu.tar.gz", Size: int64(len(rawEmu))},
		{ID: "new", Version: "1.0.0", SHA256: shaNew, Asset: "new.tar.gz", Size: int64(len(rawNew))},
	}
	givePack(t, seed, at, ents...)
	keepInStore(t, seed, shaFree, rawFree)
	keepInStore(t, seed, shaEmu, rawEmu)
	keepInStore(t, seed, shaNew, rawNew)
	// A has an older pack; B has none at all
	givePack(t, a, time.Now().Add(-72*time.Hour).UTC().Format(time.RFC3339),
		catalogEntry{ID: "free", Version: "1.0.0", SHA256: strings.Repeat("aa", 32), Asset: "free.tar.gz"})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// every deployment does what it does by itself, in any order
	for i := 0; i < 6; i++ {
		for _, d := range []*dep{b, a, seed} {
			d.h.netw.round(ctx)
		}
		time.Sleep(20 * time.Millisecond) // (a round is minutes apart in the world)
	}

	// each is a member, and each knows the others the directory could name
	for _, d := range []*dep{seed, a, b} {
		if !d.h.netw.member() {
			t.Fatalf("%s is not a member", d.name)
		}
	}
	// the newer pack reached both, from the network and not from pung.live
	for _, d := range []*dep{a, b} {
		doc := d.h.netw.signedPackDoc()
		if doc == nil || doc.GeneratedAt != at {
			t.Fatalf("%s did not get the newer pack: %+v", d.name, doc)
		}
	}
	// and the package of the module A has installed came with it
	eventually(t, "A has the update of what it has installed", func() bool {
		a.h.netw.round(ctx)
		return a.h.netw.st.has(shaFree)
	})
	got, err := os.ReadFile(a.h.netw.st.path(shaFree))
	if err != nil || string(got) != string(rawFree) {
		t.Fatal("what A got is not the package the seeder had")
	}
	// B, which cannot be called, fetched for itself all the same
	eventually(t, "B has it too", func() bool {
		b.h.netw.round(ctx)
		return b.h.netw.st.has(shaFree)
	})
	// an emulator's own package travels like any other (its code is the
	// registry's work); what never travels is the firmware and the sounds
	// beside it, which are the other tier's
	eventually(t, "the emulator's package came too", func() bool {
		a.h.netw.round(ctx)
		return a.h.netw.st.has(shaEmu)
	})
	if _, err := os.Stat(a.path("emu", "roms", "os.bin")); err == nil {
		t.Fatal("a firmware came over the network")
	}
	// and a module nobody here has installed is not fetched before it is
	// asked for (a seeder is the one that holds everything)
	never(t, 300*time.Millisecond, "a module nobody installed was fetched", func() bool {
		return a.h.netw.st.has(shaNew)
	})
	if !seed.h.netw.st.has(shaNew) {
		t.Fatal("the seeder does not hold the whole pack")
	}
	// the seeder served, and says so
	if seed.h.netw.stats.Served == 0 {
		t.Fatal("the seeder served nothing")
	}
}

// A stack and a preset cross between two that share, by a press; the
// third, which shares neither, is not in the network (presets are its price:
// the owner, 2026-12-20) and may take none. Until then it was a member that
// saw them in the browser and could not take them.
func TestStacksAndPresetsCrossOnlyBetweenThoseWhoShare(t *testing.T) {
	netWorld(t)
	a, b, c := newDep(t, "A", true), newDep(t, "B", true), newDep(t, "C", true)
	joinNetwork(t, a, "Alex", netShares{Stacks: true, Presets: true})
	joinNetwork(t, b, "Bo", netShares{Stacks: true, Presets: true})
	joinNetwork(t, c, "Cas", netShares{}) // shares nothing
	sharesNothing(t, c)
	givePreset(t, a, "free", "Fat Brass")
	giveStack(t, a, "Evening", []string{"free"})
	for _, pair := range [][2]*dep{{a, b}, {b, a}, {a, c}, {c, a}, {b, c}, {c, b}} {
		meet(t, pair[0], pair[1])
	}
	greetBoth(t, a, b)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a.h.netw.sayRound(ctx)
	b.h.netw.sayRound(ctx)

	find := func(d *dep, name string) netObject {
		for _, o := range netObjects(t, d) {
			if o.Name == name {
				return o
			}
		}
		return netObject{}
	}
	for _, name := range []string{"Fat Brass", "Evening"} {
		if find(b, name).ID == "" {
			t.Fatalf("B cannot see %s in the network", name)
		}
	}
	// B shares, so B may take them
	for _, name := range []string{"Fat Brass", "Evening"} {
		o := find(b, name)
		got, err := b.h.netw.takeObject(ctx, o.Kind, o.ID)
		if err != nil {
			t.Fatalf("B takes %s: %v", name, err)
		}
		if got != name {
			t.Fatalf("it came in as %q", got)
		}
	}
	// C shares nothing, so C is out and may take none of it (asked by the id B found)
	for _, name := range []string{"Fat Brass", "Evening"} {
		o := find(b, name)
		if _, err := c.h.netw.takeObject(ctx, o.Kind, o.ID); err == nil {
			t.Fatalf("a deployment that shares nothing took %s", name)
		}
	}
	if len(c.h.netw.incomingItems()) != 0 {
		t.Fatalf("something arrived at C all the same: %v", c.h.netw.incomingItems())
	}
}

// pung.live may see how the network stands on a deployment, and never an
// item: the names of stacks and presets are the player's business.
func TestPungLiveSeesNoItem(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true})
	raw, _ := json.Marshal(map[string]any{"name": "A private sound", "module": "free", "state": map[string]any{"a": 1}})
	if _, err := a.h.netw.keepIncoming("preset", raw, nil); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	a.h.networkRoutes(mux)
	for _, c := range []struct {
		origin string
		sees   bool
	}{{"", true}, {"https://pung.live", false}} {
		req := httptest.NewRequest("GET", "/api/network", nil)
		if c.origin != "" {
			req.Header.Set("Origin", c.origin)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		var got map[string]any
		if json.Unmarshal(rec.Body.Bytes(), &got) != nil {
			t.Fatalf("%s: %s", c.origin, rec.Body.String())
		}
		_, has := got["incoming"]
		if has != c.sees {
			t.Fatalf("origin %q: incoming shown %v, wanted %v", c.origin, has, c.sees)
		}
		if strings.Contains(rec.Body.String(), "A private sound") != c.sees {
			t.Fatalf("origin %q: the item's name is in the answer", c.origin)
		}
		// how it stands is answered to both
		if got["ok"] != true || got["member"] != true {
			t.Fatalf("origin %q: %s", c.origin, rec.Body.String())
		}
	}
}

// The hierarchy: the inner circle comes with signing in; the outer circle is
// a switch of the player's, and presets are its price. Until 2026-12-20 the
// outer circle followed the inner one by itself (the owner, 2026-11-30); then
// the owner: "if presets sharing is turned off the global network sharing is
// turned off", and a signed-in Pung starts out of it ("out until switched
// on"). A deployment in no account is in no network and tells pung.live
// nothing at all.
func TestTheOuterCircleIsTheSwitchAndPresetsArePart(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	n := a.h.netw
	if n.on() {
		t.Fatal("a deployment in no account is in the network")
	}
	if n.signedIn() {
		t.Fatal("it thinks its player is signed in")
	}
	signedInAlone(t, a) // the inner circle: its player added it on pung.live
	if !n.signedIn() {
		t.Fatal("the inner circle's registration did not say its player is signed in")
	}
	if n.on() {
		t.Fatal("a signed-in deployment is in the network before its player switched it on")
	}
	set := func(patch map[string]any) {
		t.Helper()
		raw, _ := json.Marshal(sharingRule(a.h.settings.get(), patch))
		if _, err := a.h.settings.update(raw); err != nil {
			t.Fatal(err)
		}
	}
	// switched on: in, with presets and stacks
	set(map[string]any{"network_on": true, "network_off": false})
	if !n.on() {
		t.Fatal("switched on, it is not in the network")
	}
	if sh := n.shares(); !sh.Stacks || !sh.Presets {
		t.Fatalf("switched on without presets and stacks: %+v", sh)
	}
	// stacks off: still in
	set(map[string]any{"share_stacks": false})
	if !n.on() {
		t.Fatal("leaving stacks out took it out of the network")
	}
	// presets off: out, and nothing shared
	set(map[string]any{"share_presets": false})
	if n.on() {
		t.Fatal("presets off, and it is still in the network")
	}
	if sh := n.shares(); sh.Stacks || sh.Presets {
		t.Fatalf("out of the network and still sharing: %+v", sh)
	}
	// stacks on while out: in again, with presets
	set(map[string]any{"share_stacks": true})
	if !n.on() || !n.shares().Presets {
		t.Fatalf("stacks on did not bring it in with presets: on %v, %+v", n.on(), n.shares())
	}
	// and a player can still stay out
	set(map[string]any{"network_off": true})
	if n.on() {
		t.Fatal("a deployment told to stay out is in the network")
	}
}

// ---- the index: what the network holds, and what players say of it --------

func TestASayingIsOnlyAMembersWord(t *testing.T) {
	netWorld(t)
	a, b := newDep(t, "A", true), newDep(t, "B", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true})
	joinNetwork(t, b, "Bo", netShares{Presets: true})
	givePreset(t, a, "free", "Fat Brass")

	ss, err := a.h.netw.digestSay()
	if err != nil {
		t.Fatal(err)
	}
	if err := b.h.netw.index.take(*ss, time.Now()); err != nil {
		t.Fatalf("a member's own digest was refused: %v", err)
	}

	// the bytes changed after signing
	bad := *ss
	raw, _ := base64.StdEncoding.DecodeString(bad.Say)
	var say netSay
	json.Unmarshal(raw, &say) //nolint:errcheck
	say.Digest.Presets = 9999
	raw2, _ := json.Marshal(say)
	bad.Say = base64.StdEncoding.EncodeToString(raw2)
	if err := b.h.netw.index.take(bad, time.Now()); err == nil {
		t.Fatal("a saying that was changed after it was signed was taken")
	}

	// signed by a key that is not the membership's
	other := newDep(t, "C", false)
	joinNetwork(t, other, "Cas", netShares{})
	mine, _ := other.h.netw.digestSay()
	_ = mine
	mixed := *ss
	mixed.Cert = certPEM(other.h.netw.id.cert.Certificate[0])
	if err := b.h.netw.index.take(mixed, time.Now()); err == nil {
		t.Fatal("a saying with somebody else's certificate was taken")
	}

	// no membership at all
	noGrant := *ss
	noGrant.Grant = signedGrant{}
	if err := b.h.netw.index.take(noGrant, time.Now()); err == nil {
		t.Fatal("a saying without pung.live's membership was taken")
	}
}

// A member's digest says what it can answer; a query to it brings the
// things themselves. Nothing of a library is gossiped (netfind.go).
func TestAQueryBringsWhatMembersHold(t *testing.T) {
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
	a.h.netw.sayRound(ctx) // A says its digest
	b.h.netw.sayRound(ctx) // B hears it

	if d := b.h.netw.index.digests()[a.h.netw.id.Fingerprint]; d == nil || d.Presets != 1 || d.Stacks != 1 {
		t.Fatalf("B did not hear A's digest: %+v", d)
	}
	byName := map[string]netObject{}
	for _, o := range netObjects(t, b) {
		byName[o.Name] = o
	}
	for _, want := range []string{"Fat Brass", "Evening"} {
		o, ok := byName[want]
		if !ok {
			t.Fatalf("%s is not in B's view of the network: %v", want, objectNames(byName))
		}
		if o.Offers != 1 || o.By != "Alex" {
			t.Fatalf("%s is offered by %d (%s)", want, o.Offers, o.By)
		}
		if o.Here {
			t.Fatalf("%s is marked as B's own", want)
		}
	}
	// and the modules of the pack are in the browser too
	sha, _ := aPackage("free-2")
	givePack(t, b, time.Now().UTC().Format(time.RFC3339),
		catalogEntry{ID: "free", Name: "Free", Version: "2.0.0", SHA256: sha, Asset: "free.tar.gz"})
	found := false
	for _, o := range netObjects(t, b) {
		if o.Kind == "module" && o.ID == "free" {
			found = true
			if !o.Here {
				t.Fatal("a module installed here is not marked as here")
			}
		}
	}
	if !found {
		t.Fatal("the pack's modules are not in the browser")
	}
}

// netObjects: what a deployment's finder shows - the members that can
// answer asked, then read, which is what the page does (netfind.go).
func netObjects(t *testing.T, d *dep) []netObject {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	d.h.netw.findNetwork(ctx, netQuery{})
	return d.h.netw.browse(browseWant{Limit: 2000}).Objects
}

func objectNames(m map[string]netObject) []string {
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func TestOneAccountOneVote(t *testing.T) {
	netWorld(t)
	a, b, c := newDep(t, "A", true), newDep(t, "B", true), newDep(t, "C", true)
	for _, d := range []*dep{a, b, c} {
		joinNetwork(t, d, d.name, netShares{Presets: true})
	}
	givePreset(t, a, "free", "Fat Brass")
	id := a.h.netw.offer("preset").Items[0].ID

	// B and C rate it; B changes its mind
	if err := b.h.netw.rate("preset", id, 2, "Fat Brass"); err != nil {
		t.Fatal(err)
	}
	if err := c.h.netw.rate("preset", id, 5, "Fat Brass"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(10 * time.Millisecond)
	if err := b.h.netw.rate("preset", id, 4, "Fat Brass"); err != nil {
		t.Fatal(err)
	}

	// A hears both
	for _, from := range []*dep{b, c} {
		for _, ss := range from.h.netw.index.since(time.Time{}, time.Time{}, 50) {
			a.h.netw.index.take(ss, time.Now()) //nolint:errcheck
		}
	}
	var o netObject
	for _, x := range netObjects(t, a) {
		if x.ID == id {
			o = x
		}
	}
	if o.Ratings != 2 {
		t.Fatalf("%d ratings, not two (one account votes once)", o.Ratings)
	}
	if o.Stars < 4.4 || o.Stars > 4.6 {
		t.Fatalf("the stars came to %.2f, not 4.5 (B's second word, and C's)", o.Stars)
	}
}

func TestTheRankingFollowsWhatPlayersSaid(t *testing.T) {
	// one five-star rating does not beat many good ones, and a flag sinks it
	one := netObject{Stars: 5, Ratings: 1}
	many := netObject{Stars: 4.5, Ratings: 20}
	if rank(one) >= rank(many) {
		t.Fatalf("one rating (%.2f) beats twenty (%.2f)", rank(one), rank(many))
	}
	held := netObject{Stars: 4.5, Ratings: 20, Offers: 6}
	if rank(held) <= rank(many) {
		t.Fatal("what more members offer does not count")
	}
	flagged := netObject{Stars: 5, Ratings: 20, Flags: 2}
	if rank(flagged) >= rank(many) {
		t.Fatal("a flagged object did not sink")
	}
	// nothing rated at all sits at the middle, not at the bottom
	none := netObject{}
	if rank(none) < 3.0 || rank(none) > 4.0 {
		t.Fatalf("an object nobody rated ranks %.2f", rank(none))
	}
}

// Browsing is open to every member; taking a kind of item is only for one that
// shares that kind. That is the opt-in made visible: you see exactly what you
// are missing. Presets are the price of being a member at all (the owner,
// 2026-12-20), so the kind a member may leave out is stacks: a member that
// shares presets and not stacks sees the stacks and takes none until it says
// yes to them.
func TestBrowseAlwaysTakeOnlyIfYouShare(t *testing.T) {
	netWorld(t)
	a, b := newDep(t, "A", true), newDep(t, "B", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true, Stacks: true})
	joinNetwork(t, b, "Bo", netShares{Presets: true}) // shares no stacks
	giveStack(t, a, "Evening", []string{"free"})
	meet(t, a, b)
	meet(t, b, a)
	greetBoth(t, a, b)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a.h.netw.sayRound(ctx)
	b.h.netw.sayRound(ctx)

	var it netObject
	for _, o := range netObjects(t, b) {
		if o.Name == "Evening" {
			it = o
		}
	}
	if it.ID == "" {
		t.Fatal("a member that shares no stacks cannot see the stacks the network holds")
	}
	if _, err := b.h.netw.takeObject(ctx, "stack", it.ID); err == nil {
		t.Fatal("it took one all the same")
	} else if !strings.Contains(err.Error(), "both ways") {
		t.Fatalf("it was refused with: %v", err)
	}

	// B says yes to stacks, and now it may
	raw, _ := json.Marshal(sharingRule(b.h.settings.get(), map[string]any{"share_stacks": true}))
	b.h.settings.update(raw) //nolint:errcheck
	b.h.netw.scanLibrary()
	b.h.netw.helloChanged()
	greetBoth(t, a, b)
	name, err := b.h.netw.takeObject(ctx, "stack", it.ID)
	if err != nil {
		t.Fatalf("with both sharing: %v", err)
	}
	if name != "Evening" {
		t.Fatalf("it came in as %q", name)
	}
}

// status() held the network's lock and then asked a question that takes it:
// a deployment whose player was not signed in hung on reading its own page
// (2026-11-30). Every answer the page asks for is read here with the
// network in each of its three states.
func TestTheStatusNeverHangs(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	done := make(chan map[string]any, 3)
	ask := func() {
		go func() { done <- a.h.netw.status() }()
		select {
		case st := <-done:
			if st["ok"] != true {
				t.Errorf("the status says %v", st["ok"])
			}
		case <-time.After(10 * time.Second):
			t.Error("reading the status did not come back")
		}
	}
	ask()               // in no account at all
	signedInAlone(t, a) // signed in, no membership yet
	ask()
	joinNetwork(t, a, "Alex", netShares{Presets: true}) // a member
	ask()
	netObjects(t, a) // (and the finder, which reads the same lock)
}
