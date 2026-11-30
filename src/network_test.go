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
	"strings"
	"sync"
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
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		netPackKey = priv
		packKey = pub
		netRound, netFirstRound = 200*time.Millisecond, 50*time.Millisecond
		netGreetIn, netAnnounceIn = 0, 10*time.Millisecond
		netGetWait, netCallWait = 10*time.Second, 5*time.Second
		netDirAddress = "http://127.0.0.1:1" // (no directory in these tests unless one is set up)
	})
}

var (
	netOnce    sync.Once
	netPackKey ed25519.PrivateKey
)

// joinNetwork: this deployment is switched into the network, with a grant
// pung.live signed for it (here: the test's key).
func joinNetwork(t *testing.T, d *dep, nick string, shares netShares) {
	t.Helper()
	netSounds(d)
	patch := map[string]any{"network": true, "share_stacks": shares.Stacks, "share_presets": shares.Presets}
	raw, _ := json.Marshal(patch)
	if _, err := d.h.settings.update(raw); err != nil {
		t.Fatal(err)
	}
	if _, err := d.h.netw.takeGrant(signNetGrant(t, d.h.netw.id.Fingerprint, nick, 30*24*time.Hour)); err != nil {
		t.Fatalf("%s joins: %v", d.name, err)
	}
	d.h.netw.setNick(nick)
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
	m := netMember{ID: nb.id.Fingerprint, Nick: nb.nick(), Grant: sg, Shares: nb.shares(),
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
	os.MkdirAll(filepath.Dir(mm.path("pack.json")), 0o755)
	writeFileAtomic(mm.path("pack.json"), raw)
	writeFileAtomic(mm.path("pack.json.sig"), []byte(sig))
	mm.mu.Lock()
	mm.cat, mm.catURL, mm.catFetched = &doc, "test", time.Now()
	mm.mu.Unlock()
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
	givePreset(t, a, "free", "Fat Brass")
	givePreset(t, b, "free", "Bo's own")
	meet(t, a, b)
	meet(t, b, a)
	greetBoth(t, a, b)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// B shares nothing, so B is told nothing
	var lib struct {
		Library netLibrary `json:"library"`
	}
	err := b.h.netw.callJSON(ctx, b.h.netw.memberByID(a.h.netw.id.Fingerprint), "GET", netProtocol+"/library?kind=preset", nil, &lib)
	if err == nil {
		t.Fatal("a deployment that shares nothing was given a library")
	}
	if ne, ok := err.(*netError); !ok || ne.Code != 403 {
		t.Fatalf("it was refused with %v", err)
	}
	// and A, which shares, is told nothing by B either
	err = a.h.netw.callJSON(ctx, a.h.netw.memberByID(b.h.netw.id.Fingerprint), "GET", netProtocol+"/library?kind=preset", nil, &lib)
	if err == nil {
		t.Fatal("a deployment that shares nothing handed its library over")
	}

	// B says yes: now both ways
	raw, _ := json.Marshal(map[string]any{"share_presets": true})
	b.h.settings.update(raw) //nolint:errcheck
	b.h.netw.scanLibrary()
	greetBoth(t, a, b)
	if err := b.h.netw.callJSON(ctx, b.h.netw.memberByID(a.h.netw.id.Fingerprint), "GET", netProtocol+"/library?kind=preset", nil, &lib); err != nil {
		t.Fatalf("with both sharing: %v", err)
	}
	if len(lib.Library.Items) != 1 || lib.Library.Items[0].Name != "Fat Brass" {
		t.Fatalf("what A offers: %+v", lib.Library.Items)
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
	raw, _ := json.Marshal(map[string]any{"name": "Gift", "module": "free", "state": map[string]any{"cutoff": 0.5}})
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
		if o.Name == "Gift" {
			t.Fatal("something from the network is in the library unasked")
		}
	}
	name, err := a.h.netw.adopt("preset", it.ID)
	if err != nil {
		t.Fatalf("taking it in: %v", err)
	}
	if name != "Gift" {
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
		found = found || s.Name == "Gift"
	}
	if !found {
		t.Fatalf("it is not in the library after it was taken in: %+v", list)
	}
	// and it is NOT offered on: a player shares what they made, not what
	// they were given (without this an item bounces between two members,
	// under a new checksum each time)
	a.h.netw.scanLibrary()
	for _, o := range a.h.netw.offer("preset").Items {
		if o.Name == "Gift" {
			t.Fatal("what came from the network is offered on")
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
	raw, _ := json.Marshal(map[string]any{"network": false})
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
	if _, err := d.h.sounds.store.SaveAs(module, name, `{"cutoff":0.5}`, nil); err != nil {
		t.Fatalf("a sound: %v", err)
	}
	d.h.netw.scanLibrary()
}

// netSounds: a sound library for this deployment (newDep makes none)
func netSounds(d *dep) {
	if d.h.sounds == nil {
		d.h.sounds = newSoundLib(d.h, filepath.Join(d.h.dataDir, "presets"))
	}
}

// giveStack: a stack this deployment keeps, naming these modules
func giveStack(t *testing.T, d *dep, name string, modules []string) {
	t.Helper()
	doc := map[string]any{"pung_stack": 1, "name": name, "modules": []map[string]any{}}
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
		d.members[id] = netMember{ID: id, Nick: a.Nick, Addrs: a.Addrs, Seeder: a.Seeder,
			Shares: a.Shares, Pack: a.Pack, Grant: sg}
		others := []netMember{}
		for other, m := range d.members {
			if other != id && len(m.Addrs) > 0 {
				others = append(others, m)
			}
		}
		d.mu.Unlock()
		writeJSON(w, 200, map[string]any{"ok": true, "joined": true, "grant": sg, "members": others, "wait": 60})
	}))
	d.t.Cleanup(srv.Close)
	return srv
}

// A seeder, a member with an old pack and a member with none: the pack and
// the packages find their way to both, in any order, with no https at all.
func TestTheNetworkCarriesModulesEndToEnd(t *testing.T) {
	netWorld(t)
	dir := newStandInDirectory(t)
	srv := dir.serve()
	was := netDirAddress
	netDirAddress = srv.URL
	defer func() { netDirAddress = was }()

	seed := newDep(t, "Seeder", true)
	a := newDep(t, "A", true)
	b := newDep(t, "B", false) // it cannot be called: it only calls
	for _, d := range []*dep{seed, a, b} {
		netSounds(d)
		dir.known[d.h.netw.id.Fingerprint] = "account-" + d.name
		raw, _ := json.Marshal(map[string]any{"network": true})
		if _, err := d.h.settings.update(raw); err != nil {
			t.Fatal(err)
		}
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

// A stack and a preset travel between two that share, and the third, which
// shares neither, neither offers nor receives.
func TestStacksAndPresetsTravelOnlyBetweenThoseWhoShare(t *testing.T) {
	netWorld(t)
	a, b, c := newDep(t, "A", true), newDep(t, "B", true), newDep(t, "C", true)
	joinNetwork(t, a, "Alex", netShares{Stacks: true, Presets: true})
	joinNetwork(t, b, "Bo", netShares{Stacks: true, Presets: true})
	joinNetwork(t, c, "Cas", netShares{}) // shares nothing: receives nothing
	givePreset(t, a, "free", "Fat Brass")
	giveStack(t, a, "Evening", []string{"free"})
	for _, pair := range [][2]*dep{{a, b}, {b, a}, {a, c}, {c, a}, {b, c}, {c, b}} {
		meet(t, pair[0], pair[1])
	}
	greetBoth(t, a, b)
	greetBoth(t, a, c)
	greetBoth(t, b, c)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b.h.netw.libraryRound(ctx)
	c.h.netw.libraryRound(ctx)

	names := map[string]bool{}
	for _, it := range b.h.netw.incomingItems() {
		names[it.Name] = true
	}
	if !names["Fat Brass"] || !names["Evening"] {
		t.Fatalf("B, which shares, did not receive: %v", names)
	}
	if len(c.h.netw.incomingItems()) != 0 {
		t.Fatalf("C, which shares nothing, received %v", c.h.netw.incomingItems())
	}
	// and what B received waits for its player, with its maker's nickname
	for _, it := range b.h.netw.incomingItems() {
		if it.By != "Alex" {
			t.Fatalf("it does not say who made it: %+v", it)
		}
	}
}

// An item that was here once does not come again: taken into the library,
// or dropped, it stays away (the first tier keeps the same promise about a
// file its player removed).
func TestAnItemDoesNotComeTwice(t *testing.T) {
	netWorld(t)
	a, b := newDep(t, "A", true), newDep(t, "B", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true})
	joinNetwork(t, b, "Bo", netShares{Presets: true})
	givePreset(t, a, "free", "Fat Brass")
	meet(t, a, b)
	meet(t, b, a)
	greetBoth(t, a, b)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	b.h.netw.libraryRound(ctx)
	items := b.h.netw.incomingItems()
	if len(items) != 1 {
		t.Fatalf("B received %v", items)
	}
	id := items[0].ID
	if _, err := b.h.netw.adopt("preset", id); err != nil {
		t.Fatal(err)
	}
	b.h.netw.libraryRound(ctx)
	if got := b.h.netw.incomingItems(); len(got) != 0 {
		t.Fatalf("what was taken in came again: %v", got)
	}
	// and one that is dropped stays away too
	givePreset(t, a, "free", "Second")
	a.h.netw.scanLibrary()
	b.h.netw.libraryRound(ctx)
	got := b.h.netw.incomingItems()
	if len(got) != 1 {
		t.Fatalf("the second one did not come: %v", got)
	}
	b.h.netw.dropIncoming("preset", got[0].ID)
	b.h.netw.libraryRound(ctx)
	if got := b.h.netw.incomingItems(); len(got) != 0 {
		t.Fatalf("what was dropped came again: %v", got)
	}
	// until its player asks for everything again: then what A offers comes
	// once more, the one that was dropped and the one that was taken in
	b.h.netw.forgetItems()
	b.h.netw.libraryRound(ctx)
	if got := b.h.netw.incomingItems(); len(got) != 2 {
		t.Fatalf("after asking for them again: %v", got)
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
