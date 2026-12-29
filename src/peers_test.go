package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// ---- three deployments in one process ---------------------------------------------------

// peerWorld: the home network made of this machine alone, and no waiting.
// Set once for the whole test program and left so: what runs for a
// deployment reads these for as long as it winds down.
var (
	peerWorldOnce sync.Once
	peerWorldKey  ed25519.PrivateKey // pung.live's registration key, for the tests
	grantSerial   atomic.Int64
)

func peerWorld(t *testing.T) {
	t.Helper()
	peerWorldOnce.Do(func() {
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		peerWorldKey = priv
		grantSigners = func() []ed25519.PublicKey { return []ed25519.PublicKey{pub} }
		wasHome := homeHost
		homeHost = func(h string) bool { return h == "127.0.0.1" || wasHome(h) }
		where.Store("")
		netIDs = func() []string {
			if id, _ := where.Load().(string); id != "" {
				return []string{id}
			}
			return nil
		}
		peerGateEvery = 40 * time.Millisecond
		selfAddrs = func() []string { return []string{"127.0.0.1"} }
		// a test listens on this machine alone: a port on every network makes a
		// firewall ask the player about the test program (Windows did, 2026-12-04)
		netListen = func(network, addr string) (net.Listener, error) {
			if host, port, err := net.SplitHostPort(addr); err == nil && (host == "" || host == "0.0.0.0" || host == "::") {
				addr = net.JoinHostPort("127.0.0.1", port)
			}
			return net.Listen(network, addr)
		}
		peerHold, peerRescan, peerFresh, peerRetry, peerCalm = 2*time.Second, 150*time.Millisecond, 20*time.Millisecond, 60*time.Millisecond, 30*time.Millisecond
		// the standing watch never fires by itself in a test: each test asks
		// for a round, or runs the loop with waits of its own
		// (peerstanding_test.go)
		standingFirst, standingEvery, standingAgain, standingWait = time.Hour, time.Hour, 10*time.Millisecond, 4*time.Second
		wantsFirst = time.Hour // (no deployment of a test asks pung.live for wants by itself: wants_test.go runs the look)
	})
}

// dep: a deployment: a Pung with one emulator (firmware and sounds) and one
// module that needs nothing (its presets are its player's library)
type dep struct {
	t    *testing.T
	name string
	h    *Host
	pl   *peerLayer
	root string
}

// netFar: how far away the deployments of a test are: what comes in is read that much later (0: on this machine)
var netFar time.Duration

type farListener struct{ net.Listener }

func (l farListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	return farConn{c}, err
}

type farConn struct{ net.Conn }

func (c farConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	time.Sleep(netFar)
	return n, err
}

const emuJSON = `{"id":"emu","name":"Emu","assets":[
 {"path":"roms","label":"Firmware","extensions":[".bin"],"files":[{"filename":"os.bin","label":"Operating system","required":true}]},
 {"path":"sounds","label":"Sounds","optional":true,"extensions":[".syx"]}]}`

const freeJSON = `{"id":"free","name":"Free","assets":{"path":"presets","label":"Presets","optional":true,"extensions":[".fxp"]}}`

func newDep(t *testing.T, name string, listens bool) *dep {
	t.Helper()
	root, data := t.TempDir(), t.TempDir()
	for id, doc := range map[string]string{"emu": emuJSON, "free": freeJSON} {
		dir := filepath.Join(root, "sound_generators", id)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "module.json"), []byte(doc), 0o644)
		os.WriteFile(filepath.Join(dir, "dsp.so"), []byte("elf"), 0o644)
	}
	h := &Host{modulesDir: root, dataDir: data, settings: loadSettings(data)}
	h.mods = &modMgr{h: h, jobs: map[string]*modJob{}}
	// the sound library and the stacks, before anything runs: the first tier's
	// folder watcher reads them from its start, and netSounds making them
	// afterwards was a race of the tests' own (found by -race, 2026-12-06)
	netSounds(&dep{h: h})
	h.colls = newCollStore(h, filepath.Join(data, "collections"))
	ctx, cancel := context.WithCancel(context.Background())
	var ln net.Listener
	port := 0
	if listens {
		var err error
		if ln, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			t.Fatal(err)
		}
		port = ln.Addr().(*net.TCPAddr).Port
		if netFar > 0 {
			ln = farListener{ln}
		}
	}
	if err := h.startPeersOn(ctx, ln, port); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		h.peers.stop() // (everything of it finished before its folders are removed: peerapi.go)
	})
	return &dep{t: t, name: name, h: h, pl: h.peers, root: root}
}

func (d *dep) peer() peer {
	p := d.pl.ps.self()
	p.Name = d.name
	return p
}

func (d *dep) path(module, folder, name string) string {
	return filepath.Join(d.root, "sound_generators", module, folder, name)
}

// put: a file its player added here, a while ago
func (d *dep) put(module, folder, name, content string) {
	d.t.Helper()
	p := d.path(module, folder, name)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		d.t.Fatal(err)
	}
	old := time.Now().Add(-time.Minute)
	os.Chtimes(p, old, old)
	d.pl.sync.kick()
}

func (d *dep) read(module, folder, name string) string {
	raw, err := os.ReadFile(d.path(module, folder, name))
	if err != nil {
		return "\x00none"
	}
	return string(raw)
}

// signGrant: pung.live's word, for a signed-in player, that these
// deployments are theirs
func signGrant(t *testing.T, key ed25519.PrivateKey, account string, serial int64, deps ...*dep) signedGrant {
	t.Helper()
	g := grant{V: 1, Account: account, Serial: serial, Issued: time.Now().UTC()}
	for _, d := range deps {
		g.Deployments = append(g.Deployments, d.pl.ps.id.Fingerprint)
	}
	raw, _ := json.Marshal(g)
	sig := ed25519.Sign(key, append([]byte(grantContext), raw...))
	return signedGrant{Grant: base64.StdEncoding.EncodeToString(raw), Sig: base64.StdEncoding.EncodeToString(sig)}
}

func peersOf(deps []*dep) []peer {
	var list []peer
	for _, d := range deps {
		list = append(list, d.peer())
	}
	return list
}

// register: pung.live's Deployments page, with its player signed in: a grant
// for the account's deployments (all), handed with who they are to the ones
// the browser reaches (at; all of them when none is named). The browser
// knows the deployments in "known" (all when nil): not always every one.
func register(t *testing.T, all []*dep, at ...*dep) {
	t.Helper()
	registerKnown(t, all, all, at...)
}

func registerKnown(t *testing.T, all, known []*dep, at ...*dep) {
	t.Helper()
	sg := signGrant(t, peerWorldKey, "account-one", grantSerial.Add(1), all...)
	if len(at) == 0 {
		at = known
	}
	for _, d := range at {
		if err := d.pl.ps.register(peersOf(known), sg); err != nil {
			t.Fatalf("%s is registered: %v", d.name, err)
		}
	}
}

func eventually(t *testing.T, what string, f func() bool) {
	t.Helper()
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(25 * time.Millisecond) {
		if f() {
			return
		}
	}
	t.Fatalf("never: %s", what)
}

func never(t *testing.T, d time.Duration, what string, f func() bool) {
	t.Helper()
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(25 * time.Millisecond) {
		if f() {
			t.Fatalf("it happened: %s", what)
		}
	}
}

func state(d, of *dep) string {
	st, _ := d.pl.sync.status()["peers"].([]map[string]any)
	for _, p := range st {
		if p["id"] == of.pl.ps.id.Fingerprint {
			s, _ := p["state"].(string)
			return s
		}
	}
	return ""
}

// An instrument's files (here an emulator's firmware and sounds) reach every deployment of an account,
// whichever had them and whichever can call which: two that listen (as a
// Push does) and one that only calls (as a Mac's Pung does), which never
// talks to one of the two at all.
func TestPeersAnyDirectionAnyNumber(t *testing.T) {
	peerWorld(t)
	a, b, m := newDep(t, "Studio Push", true), newDep(t, "Stage Push", true), newDep(t, "Mac", false)
	m.put("emu", "roms", "os.bin", "the firmware")
	m.put("emu", "sounds", "factory.syx", "factory sounds")
	a.put("emu", "sounds", "live set.syx", "sounds made on the studio Push")
	b.put("free", "presets", "mine.fxp", "a preset of its player's own")
	register(t, []*dep{a, b, m})
	for _, d := range []*dep{a, b, m} {
		d := d
		eventually(t, d.name+" has the firmware and both sound sets", func() bool {
			return d.read("emu", "roms", "os.bin") == "the firmware" && d.read("emu", "sounds", "factory.syx") == "factory sounds" &&
				d.read("emu", "sounds", "live set.syx") == "sounds made on the studio Push"
		})
	}
	// a file added later on one Push reaches the other and the Mac
	b.put("emu", "sounds", "tour.syx", "sounds made on stage")
	eventually(t, "the Mac has what the stage Push got later", func() bool {
		return m.read("emu", "sounds", "tour.syx") == "sounds made on stage" && a.read("emu", "sounds", "tour.syx") == "sounds made on stage"
	})
	// and one added on the Mac reaches both, though nobody can call the Mac
	m.put("emu", "sounds", "home.syx", "sounds made at home")
	eventually(t, "both Pushes have what the Mac got later", func() bool {
		return a.read("emu", "sounds", "home.syx") == "sounds made at home" && b.read("emu", "sounds", "home.syx") == "sounds made at home"
	})
	// and an instrument's files of a module that needs no firmware travel too
	// (the owner, 2026-12-06: "All relevant instrument artefacts should be
	// shared amongst instruments"; until then they did not)
	eventually(t, "the preset bank of a module that needs nothing is everywhere", func() bool {
		return a.read("free", "presets", "mine.fxp") == "a preset of its player's own" && m.read("free", "presets", "mine.fxp") == "a preset of its player's own"
	})
	eventually(t, "everyone says it is in step", func() bool {
		return state(a, b) == "in step" && state(b, a) == "in step" && state(m, a) == "in step" && state(a, m) == "in step"
	})
	// what went where is kept, for the page
	if rec, _ := m.pl.sync.status()["recent"].([]transfer); len(rec) == 0 {
		t.Errorf("the Mac kept no note of what went")
	}
}

// Two Macs, which never talk to each other (neither can be called), and one
// Push between them: what one Mac has reaches the other through the Push.
func TestPeersThroughTheOneThatListens(t *testing.T) {
	peerWorld(t)
	p, m1, m2 := newDep(t, "Push", true), newDep(t, "Studio Mac", false), newDep(t, "Laptop", false)
	m1.put("emu", "roms", "os.bin", "the firmware")
	register(t, []*dep{p, m1, m2})
	eventually(t, "the laptop has the studio Mac's firmware", func() bool { return m2.read("emu", "roms", "os.bin") == "the firmware" })
	m2.put("emu", "sounds", "road.syx", "made on the road")
	eventually(t, "the studio Mac has the laptop's sounds", func() bool { return m1.read("emu", "sounds", "road.syx") == "made on the road" })
	if s := state(m1, m2); s != "apart" {
		t.Errorf("one Mac on the other: %q", s)
	}
}

// There is no order to register in, and a browser that reaches only some
// of a player's deployments is enough: a deployment registered while the
// others were off brings pung.live's grant itself and says who it is, the
// others pass grant and list on among them, and one that is taken out learns
// it and stops.
func TestPeerRosterIsPassedOn(t *testing.T) {
	peerWorld(t)
	a, b, m := newDep(t, "Studio Push", true), newDep(t, "Stage Push", true), newDep(t, "Mac", false)
	a.put("emu", "roms", "os.bin", "the firmware")
	register(t, []*dep{a, b})
	eventually(t, "the two Pushes are in step", func() bool { return b.read("emu", "roms", "os.bin") == "the firmware" })
	// the Mac joins the account in a browser that reaches the Mac alone (the
	// Pushes are named to it, and told nothing)
	register(t, []*dep{a, b, m}, m)
	eventually(t, "the Mac has the firmware", func() bool { return m.read("emu", "roms", "os.bin") == "the firmware" })
	eventually(t, "all three know all three", func() bool {
		return len(a.pl.ps.peers()) == 2 && len(b.pl.ps.peers()) == 2 && len(m.pl.ps.peers()) == 2
	})
	// the stage Push is taken out of the account on pung.live: the newer grant
	// reaches the Mac alone; the studio Push takes it from the Mac, and the
	// stage Push learns from the studio Push that it is out
	registerKnown(t, []*dep{a, m}, []*dep{a, m}, m)
	eventually(t, "the stage Push knows it is out, and the others talk to it no more", func() bool {
		return !b.pl.ps.active() && len(a.pl.ps.peers()) == 1 && len(m.pl.ps.peers()) == 1
	})
	a.put("emu", "sounds", "later.syx", "after it left")
	eventually(t, "the Mac has it", func() bool { return m.read("emu", "sounds", "later.syx") == "after it left" })
	never(t, 400*time.Millisecond, "a deployment that was taken out was given a file", func() bool {
		return b.read("emu", "sounds", "later.syx") != "\x00none"
	})
	// back in the account, it has what it missed
	register(t, []*dep{a, b, m}, b)
	eventually(t, "registered again, it has what it missed", func() bool { return b.read("emu", "sounds", "later.syx") == "after it left" })
	eventually(t, "and the Mac knows it again", func() bool { return len(m.pl.ps.peers()) == 2 })
	// taken out on a page, without the account changing (dismiss): said to the
	// Mac alone, and all of them hear it
	m.pl.ps.dismiss(b.pl.ps.id.Fingerprint)
	eventually(t, "dismissed, it is out everywhere", func() bool {
		return !b.pl.ps.active() && len(a.pl.ps.peers()) == 1 && len(m.pl.ps.peers()) == 1
	})
	// an older word that it is in does not bring it back
	stale := b.peer()
	stale.Ver = 1
	if a.pl.ps.merge([]peer{stale}) || a.pl.ps.member(b.pl.ps.id.Fingerprint) {
		t.Errorf("an older entry brought a deployment back")
	}
	// registered again it is, and then it takes itself out on its own page
	register(t, []*dep{a, b, m}, a, b)
	eventually(t, "back once more", func() bool { return len(m.pl.ps.peers()) == 2 && b.pl.ps.active() })
	b.pl.sync.farewell()
	eventually(t, "it left, and the others know", func() bool {
		return !b.pl.ps.active() && len(a.pl.ps.peers()) == 1 && len(m.pl.ps.peers()) == 1
	})
}

// Only a login gives it: a deployment takes peers with pung.live's grant and
// with nothing else. Not without one, not with one somebody else signed or
// one changed after it was signed, not for a deployment the grant does not
// name, never an older one, and from a peer never another account's.
func TestGrantIsPungLivesWord(t *testing.T) {
	peerWorld(t)
	a, b, c := newDep(t, "A", true), newDep(t, "B", true), newDep(t, "C", true)
	list := peersOf([]*dep{a, b})
	if err := a.pl.ps.register(list, signedGrant{}); !errors.Is(err, errGrantSig) {
		t.Errorf("registered without a grant: %v", err)
	}
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	if err := a.pl.ps.register(list, signGrant(t, other, "account-one", 1, a, b)); !errors.Is(err, errGrantSig) {
		t.Errorf("a grant signed by someone else: %v", err)
	}
	good := signGrant(t, peerWorldKey, "account-one", 5, a, b)
	forged := good
	raw, _ := base64.StdEncoding.DecodeString(good.Grant)
	forged.Grant = base64.StdEncoding.EncodeToString(bytes.Replace(raw, []byte(`"serial":5`), []byte(`"serial":6`), 1))
	if err := a.pl.ps.register(list, forged); !errors.Is(err, errGrantSig) {
		t.Errorf("a grant changed after it was signed: %v", err)
	}
	if err := a.pl.ps.register(peersOf([]*dep{a, b, c}), good); err == nil || a.pl.ps.active() {
		t.Errorf("a deployment the grant does not name was registered: %v", err)
	}
	if err := a.pl.ps.register(list, signGrant(t, peerWorldKey, "account-one", 5, b)); !errors.Is(err, errRosterNotMine) {
		t.Errorf("a grant that does not name this deployment: %v", err)
	}
	if a.pl.ps.active() {
		t.Fatalf("active after nothing but refusals")
	}
	if err := a.pl.ps.register(list, good); err != nil || !a.pl.ps.active() {
		t.Fatalf("pung.live's grant: %v", err)
	}
	// an entry heard from a peer makes nobody a peer whom the grant does not name
	a.pl.ps.merge([]peer{c.peer()})
	if a.pl.ps.member(c.pl.ps.id.Fingerprint) || len(a.pl.ps.peers()) != 1 {
		t.Errorf("a deployment outside the grant became a peer through the list")
	}
	if ch, _ := a.pl.ps.takeGrant(signGrant(t, peerWorldKey, "account-one", 4, a, b, c), false); ch {
		t.Errorf("an older grant replaced the newer")
	}
	if _, err := a.pl.ps.takeGrant(signGrant(t, peerWorldKey, "account-two", 9, a, c), false); !errors.Is(err, errGrantOther) {
		t.Errorf("another account's grant, from a peer: %v", err)
	}
	// the newer grant of its account, from anyone: now C is one
	if ch, err := a.pl.ps.takeGrant(signGrant(t, peerWorldKey, "account-one", 6, a, b, c), false); err != nil || !ch || !a.pl.ps.member(c.pl.ps.id.Fingerprint) {
		t.Errorf("the account's newer grant: %v", err)
	}
	// from pung.live's page a deployment moves to another account
	if err := a.pl.ps.register(peersOf([]*dep{a, c}), signGrant(t, peerWorldKey, "account-two", 1, a, c)); err != nil || a.pl.ps.member(b.pl.ps.id.Fingerprint) {
		t.Errorf("moved to another account: %v, B still a peer: %v", err, a.pl.ps.member(b.pl.ps.id.Fingerprint))
	}
	// kept over a restart
	again, err := loadPeerSet(a.h.dataDir, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, account, serial := again.held(); account != "account-two" || serial != 1 || !again.active() {
		t.Errorf("the grant after a restart: %q %d", account, serial)
	}
}

// How the list is kept: of two versions of an entry the higher wins on every
// deployment, whatever order they arrive in; a deployment is registered only
// together with others; the list and the identity outlive a restart; and a
// peer is looked for on the home network only.
func TestRosterRules(t *testing.T) {
	peerWorld(t)
	a, b := newDep(t, "A", true), newDep(t, "B", true)
	g := signGrant(t, peerWorldKey, "account-one", grantSerial.Add(1), a, b)
	if err := a.pl.ps.register([]peer{b.peer()}, g); !errors.Is(err, errRosterNotMine) {
		t.Errorf("registered without being named itself: %v", err)
	}
	if err := a.pl.ps.register([]peer{a.peer(), {ID: "not a fingerprint", Name: "X"}}, g); err == nil {
		t.Errorf("a deployment without a fingerprint was registered")
	}
	if a.pl.ps.active() {
		t.Fatalf("active with nobody registered")
	}
	register(t, []*dep{a, b})
	if !a.pl.ps.active() || !a.pl.ps.member(b.pl.ps.id.Fingerprint) || a.pl.ps.member(a.pl.ps.id.Fingerprint) {
		t.Fatalf("after registering: %+v", a.pl.ps.entries())
	}
	// the same again changes nothing; another name does
	g, _, _ = func() (signedGrant, string, int64) { sg, acc, n := a.pl.ps.held(); return *sg, acc, n }()
	d := a.pl.ps.digest()
	a.pl.ps.register(peersOf([]*dep{a, b}), g) //nolint:errcheck
	if a.pl.ps.digest() != d {
		t.Errorf("registering the same again changed the list")
	}
	renamed := b.peer()
	renamed.Name = "Stage"
	a.pl.ps.register([]peer{a.peer(), renamed}, g) //nolint:errcheck
	if p, _ := a.pl.ps.peer(b.pl.ps.id.Fingerprint); p.Name != "Stage" || p.Ver != 2 {
		t.Errorf("a new name: %+v", p)
	}
	// two orders, one end: x hears v2 then v3-gone, y hears v3-gone then v2
	id := strings.Repeat("c", 64)
	v2, v3 := peer{ID: id, Name: "C", Kind: "push", Ver: 2}, peer{ID: id, Name: "C", Kind: "push", Ver: 3, Gone: true}
	a.pl.ps.merge([]peer{v2})
	a.pl.ps.merge([]peer{v3})
	b.pl.ps.merge([]peer{v3})
	b.pl.ps.merge([]peer{v2})
	ea, _ := a.pl.ps.entry(id)
	eb, _ := b.pl.ps.entry(id)
	if !ea.Gone || !eb.Gone || ea.Ver != 3 || eb.Ver != 3 {
		t.Errorf("two orders, two ends: %+v, %+v", ea, eb)
	}
	// of two of one version, the one that is gone, everywhere
	x, y := peer{ID: strings.Repeat("d", 64), Kind: "push", Name: "D", Ver: 5}, peer{ID: strings.Repeat("d", 64), Kind: "push", Name: "D", Ver: 5, Gone: true}
	if !newer(y, x) || newer(x, y) {
		t.Errorf("of two of one version the one that is gone is not kept")
	}
	// kept over a restart, with the same identity
	again, err := loadPeerSet(a.h.dataDir, 0)
	if err != nil || again.id.Fingerprint != a.pl.ps.id.Fingerprint {
		t.Fatalf("the identity after a restart: %v", err)
	}
	if !again.active() || again.digest() != a.pl.ps.digest() {
		t.Errorf("the list after a restart: %+v", again.entries())
	}
	// an address outside the home network is not a place a peer is looked for
	for h, want := range map[string]bool{"192.168.0.134": true, "10.0.0.7": true, "push.local": true, "push": true, "169.254.3.4": true,
		"8.8.8.8": false, "pung.live": false, "localhost": false, "evil.example": false, "a b": false, "": false} {
		if got := homeHost(h); got != want {
			t.Errorf("homeHost(%q) = %v", h, got)
		}
	}
	away := b.peer()
	away.Addrs = []string{"8.8.8.8", "evil.example", "192.168.0.9"}
	if p, _ := cleanPeer(away); len(p.Addrs) != 1 || p.Addrs[0] != "192.168.0.9" {
		t.Errorf("addresses a peer may be looked for at: %v", p.Addrs)
	}
}

// Whoever is not one of the player's deployments is answered nothing,
// whatever certificate it brings and whatever list it shows; and a deployment
// that answers in another's place is not talked to.
func TestPeerPortAnswersThePlayersDeploymentsOnly(t *testing.T) {
	peerWorld(t)
	a, b, stranger := newDep(t, "A", true), newDep(t, "B", true), newDep(t, "Stranger", false)
	a.put("emu", "roms", "os.bin", "the firmware")
	register(t, []*dep{a, b})
	eventually(t, "the manifest is read", func() bool { return len(a.pl.sync.manifest()) == 1 })
	f := a.pl.sync.manifest()[0]
	ap := a.peer()
	ctx := context.Background()
	for _, c := range []struct{ method, path string }{
		{"GET", peerProtocol + "/file?" + f.query()},
		{"GET", peerProtocol + "/wait?v=0"},
		{"GET", peerProtocol + "/part?h=" + f.Sha},
		{"PUT", peerProtocol + "/file?" + f.query() + "&o=0"},
	} {
		_, err := stranger.pl.pn.call(ctx, ap, c.method, c.path, nil, nil)
		var pe *peerError
		if !errors.As(err, &pe) || pe.Code != http.StatusForbidden {
			t.Errorf("a stranger asks %s %s: %v", c.method, c.path, err)
		}
	}
	// a stranger with a list that names itself beside the others is still one,
	// and its list is not taken
	was := a.pl.ps.digest()
	sp := stranger.peer()
	sp.Ver = 99
	claim := exchangeMsg{Hello: stranger.pl.sync.hello(), Roster: []peer{a.peer(), b.peer(), sp}}
	var out exchangeMsg
	err := stranger.pl.pn.callJSON(ctx, ap, "POST", peerProtocol+"/exchange", claim, &out)
	var pe *peerError
	if !errors.As(err, &pe) || pe.Code != http.StatusForbidden || len(out.Files) != 0 || len(out.Roster) != 0 {
		t.Errorf("a stranger's exchange: %v, %d files, %d entries", err, len(out.Files), len(out.Roster))
	}
	if a.pl.ps.digest() != was || a.pl.ps.member(stranger.pl.ps.id.Fingerprint) {
		t.Errorf("a stranger's list was taken")
	}
	// and one that answers in a peer's place is not talked to: the caller asks for one certificate
	fake := ap
	fake.ID = strings.Repeat("ab", 32)
	if _, err := b.pl.pn.call(ctx, fake, "GET", peerProtocol+"/wait?v=0", nil, nil); err == nil {
		t.Errorf("a deployment with another certificate was talked to")
	}
}

// Nothing is ever replaced, a file its player took away stays away until
// they ask for everything again, and the switch stops it on one deployment.
func TestPeerKeepsWhatIsItsPlayers(t *testing.T) {
	peerWorld(t)
	a, b := newDep(t, "A", true), newDep(t, "B", true)
	a.put("emu", "roms", "os.bin", "the firmware")
	a.put("emu", "sounds", "bank.syx", "A's bank")
	b.put("emu", "sounds", "bank.syx", "B's bank, under the same name")
	b.put("emu", "sounds", "Factory.SYX", "the factory set")
	register(t, []*dep{a, b})
	eventually(t, "what can go has gone", func() bool {
		return b.read("emu", "roms", "os.bin") == "the firmware" && a.read("emu", "sounds", "Factory.SYX") == "the factory set" &&
			state(a, b) == "in step" && state(b, a) == "in step"
	})
	if a.read("emu", "sounds", "bank.syx") != "A's bank" || b.read("emu", "sounds", "bank.syx") != "B's bank, under the same name" {
		t.Fatalf("a file was replaced: %q, %q", a.read("emu", "sounds", "bank.syx"), b.read("emu", "sounds", "bank.syx"))
	}
	// its player takes the factory set away on A: it does not come back by itself
	os.Remove(a.path("emu", "sounds", "Factory.SYX"))
	a.pl.sync.kick()
	b.put("emu", "sounds", "new.syx", "something new")
	eventually(t, "the new one arrives", func() bool { return a.read("emu", "sounds", "new.syx") == "something new" })
	never(t, 500*time.Millisecond, "a file its player took away came back", func() bool {
		return a.read("emu", "sounds", "Factory.SYX") != "\x00none"
	})
	// and B keeps it: nothing is removed by a peer
	if b.read("emu", "sounds", "Factory.SYX") != "the factory set" {
		t.Fatalf("a peer's removal took the file away elsewhere")
	}
	// until they ask for everything again
	a.pl.sync.again()
	eventually(t, "it comes again when asked for", func() bool { return a.read("emu", "sounds", "Factory.SYX") == "the factory set" })

	// the switch on B: nothing in, nothing out, and the other side says so
	if _, err := b.h.settings.update([]byte(`{"no_peer_sync":true}`)); err != nil {
		t.Fatal(err)
	}
	b.h.peersKick()
	eventually(t, "A sees that B is switched off", func() bool { return state(a, b) == "off there" })
	a.put("emu", "sounds", "while off.syx", "added while B was off")
	b.put("emu", "sounds", "kept here.syx", "added on B while off")
	never(t, 600*time.Millisecond, "a file crossed a deployment that is switched off", func() bool {
		return b.read("emu", "sounds", "while off.syx") != "\x00none" || a.read("emu", "sounds", "kept here.syx") != "\x00none"
	})
	b.h.settings.update([]byte(`{"no_peer_sync":false}`)) //nolint:errcheck
	b.h.peersKick()
	eventually(t, "switched on again, both catch up", func() bool {
		return b.read("emu", "sounds", "while off.syx") == "added while B was off" && a.read("emu", "sounds", "kept here.syx") == "added on B while off"
	})
}

// A file that arrives is checked against its checksum before it is put in
// place, what arrived before a connection broke is kept and continued, and a
// part that is not the file's beginning is thrown away.
func TestPeerFileArrivesWholeOrNotAtAll(t *testing.T) {
	peerWorld(t)
	a, m := newDep(t, "Push", true), newDep(t, "Mac", false)
	body := strings.Repeat("0123456789abcdef", 4096) // 64 KB
	a.put("emu", "roms", "os.bin", body)
	m.put("emu", "sounds", "big.syx", body+"!")
	a.pl.sync.scan()
	m.pl.sync.scan()
	fa, fm := a.pl.sync.manifest()[0], m.pl.sync.manifest()[0]
	// a part of the firmware is on the Mac already (a connection that broke),
	// and a part of the Mac's bank is on the Push
	os.MkdirAll(filepath.Join(m.pl.ps.dir, "incoming"), 0o700)
	os.MkdirAll(filepath.Join(a.pl.ps.dir, "incoming"), 0o700)
	os.WriteFile(m.pl.sync.partPath(fa.Sha), []byte(body[:40000]), 0o600)
	os.WriteFile(a.pl.sync.partPath(fm.Sha), []byte(body[:1000]), 0o600)
	asked := make(chan string, 8)
	a.pl.sync.rangeSeen = func(h string) { asked <- h }
	register(t, []*dep{a, m})
	eventually(t, "both files arrive whole", func() bool {
		return m.read("emu", "roms", "os.bin") == body && a.read("emu", "sounds", "big.syx") == body+"!"
	})
	select {
	case h := <-asked:
		if h != "bytes=40000-" {
			t.Errorf("the rest was asked for as %q", h)
		}
	default:
		t.Errorf("the whole file was asked for again, though a part was here")
	}
	if exists(m.pl.sync.partPath(fa.Sha)) || exists(a.pl.sync.partPath(fm.Sha)) {
		t.Errorf("a part was left behind")
	}

	// a part that is not the beginning of the file: the checksum says so, it
	// is thrown away, and the file comes whole at the next try
	a.put("emu", "sounds", "second.syx", body+"second")
	a.pl.sync.scan()
	var f2 shareFile
	for _, f := range a.pl.sync.manifest() {
		if f.Name == "second.syx" {
			f2 = f
		}
	}
	os.WriteFile(m.pl.sync.partPath(f2.Sha), []byte(strings.Repeat("x", 500)), 0o600)
	eventually(t, "the damaged part is replaced by the whole file", func() bool { return m.read("emu", "sounds", "second.syx") == body+"second" })

	// a file that changed on the disk after it was offered is not put in
	// place under the old checksum
	stale := shareFile{Module: "emu", Path: "sounds", Name: "ghost.syx", Size: 5, Sha: strings.Repeat("0", 64)}
	if _, done, err := m.pl.sync.take(stale, 0, strings.NewReader("hello"), "test", ""); err == nil || done {
		t.Errorf("a file with another checksum was taken")
	}
	if m.read("emu", "sounds", "ghost.syx") != "\x00none" {
		t.Errorf("it was put in place")
	}
	// names that are not a file's name are never taken
	for _, n := range []string{"../../dsp.so", ".hidden.syx", "a/../b.syx", "a/.git/b.syx", "/b.syx", "a//b.syx", "a/b.so", "", "x\x00.syx", "notes.txt"} {
		if w := m.pl.sync.wants([]shareFile{{Module: "emu", Path: "sounds", Name: n, Size: 3, Sha: fmt.Sprintf("%064x", 7)}}); len(w) != 0 {
			t.Errorf("a file named %q is wanted", n)
		}
	}
	if w := m.pl.sync.wants([]shareFile{{Module: "emu", Path: "..", Name: "x.syx", Size: 3, Sha: fmt.Sprintf("%064x", 7)},
		{Module: "nothere", Path: "roms", Name: "x.bin", Size: 3, Sha: fmt.Sprintf("%064x", 9)}}); len(w) != 0 {
		t.Errorf("files for folders that are not shared are wanted: %+v", w)
	}
}

// shared: a module cannot sound without files of its player's (an emulator).
// It no longer decides what the first tier carries (every instrument's
// folders go: peerlib_test.go); the network's rule 1 is still its
// (netlib.go): such a module is offered to strangers in no shape.
func TestSharedIsFirmwareAndTheSoundsBesideIt(t *testing.T) {
	read := func(doc string) []assetSpec {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "module.json"), []byte(doc), 0o644)
		return assetSpecs(dir)
	}
	if !shared(read(emuJSON)) {
		t.Errorf("an emulator's folders are not shared")
	}
	if shared(read(freeJSON)) {
		t.Errorf("a preset folder of a module that needs nothing is shared")
	}
	// (a sampler: its folder is required, and names no file: a library, not a firmware)
	if shared(read(`{"id":"s","assets":{"path":"Samples","label":"Samples"}}`)) {
		t.Errorf("a sample library is shared")
	}
}

// The key Pung is built with is the one pung.live's account service signs
// with: a whole Ed25519 public half, and not the pack key.
func TestGrantKeyIsBuiltIn(t *testing.T) {
	if len(grantKeys) == 0 {
		t.Fatal("no registration key is built in: no Pung could register")
	}
	for _, k := range grantKeys {
		raw, err := hex.DecodeString(k)
		if err != nil || len(raw) != ed25519.PublicKeySize {
			t.Errorf("%q is not a registration key", k)
		}
	}
}

// ---- a computer: called only where it is at home ------------------------------------------

// where: the network the test's computers are on (netid.go: its range and its router)
var where atomic.Value

const (
	atHomeNet = "127.0.0.0/8|aa:bb:cc:00:00:01"
	cafeNet   = "127.0.0.0/8|de:ad:be:ef:00:02" // the same addresses, another router
)

// newComputer: a deployment that is carried about: its peer port is open
// only on a network it is at home on
func newComputer(t *testing.T, name string) *dep {
	t.Helper()
	peerWorld(t)
	root, data := t.TempDir(), t.TempDir()
	for id, doc := range map[string]string{"emu": emuJSON, "free": freeJSON} {
		dir := filepath.Join(root, "sound_generators", id)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "module.json"), []byte(doc), 0o644)
		os.WriteFile(filepath.Join(dir, "dsp.so"), []byte("elf"), 0o644)
	}
	h := &Host{modulesDir: root, dataDir: data, settings: loadSettings(data)}
	h.mods = &modMgr{h: h, jobs: map[string]*modJob{}}
	// a port of its own, found free (and closed again: the gate opens it)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	ctx, cancel := context.WithCancel(context.Background())
	if err := h.startPeersOn(ctx, nil, port); err != nil {
		t.Fatal(err)
	}
	gate := make(chan struct{})
	go func() { defer close(gate); h.peers.homeGate(ctx, port, nil) }()
	t.Cleanup(func() {
		cancel()
		<-gate
		h.peers.sync.run.Wait()
	})
	return &dep{t: t, name: name, h: h, pl: h.peers, root: root}
}

func answers(d *dep) bool {
	c, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", fmt.Sprint(d.pl.ps.port)), 300*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// Two computers and no Push: they synchronize directly, because each is
// called where it is at home. Home is the network its player registered it
// on, known by its router: on another network, the same addresses or not,
// the port is closed, and it opens again at home.
func TestComputersAreCalledAtHomeOnly(t *testing.T) {
	peerWorld(t)
	where.Store(atHomeNet)
	a, b := newComputer(t, "Studio Mac"), newComputer(t, "Laptop")
	a.put("emu", "roms", "os.bin", "the firmware")
	never(t, 200*time.Millisecond, "a computer that is registered with nobody opened its port", func() bool { return answers(a) || answers(b) })
	if a.pl.ps.atHome() {
		t.Fatalf("at home before anyone said so")
	}
	register(t, []*dep{a, b})
	eventually(t, "registered at home, both are called there", func() bool { return answers(a) && answers(b) })
	eventually(t, "the laptop has the studio Mac's firmware, with no Push between them", func() bool { return b.read("emu", "roms", "os.bin") == "the firmware" })
	b.put("emu", "sounds", "road.syx", "made on the laptop")
	eventually(t, "and the studio Mac the laptop's sounds", func() bool { return a.read("emu", "sounds", "road.syx") == "made on the laptop" })
	eventually(t, "each says the other is in step", func() bool { return state(a, b) == "in step" && state(b, a) == "in step" })

	// a computer registered before it could be called (its entry names no
	// port, as one from before this version): it says where it answers itself,
	// and the other hears it, with no page in between
	old := a.peer()
	old.Port, old.Addrs = 0, nil
	a.pl.ps.mu.Lock()
	e := a.pl.ps.list[old.ID]
	e.Port, e.Addrs, e.Ver = 0, nil, e.Ver+1
	a.pl.ps.list[old.ID] = e
	a.pl.ps.mu.Unlock()
	eventually(t, "it says itself where it answers, and the other knows", func() bool {
		p, ok := b.pl.ps.peer(a.pl.ps.id.Fingerprint)
		q, _ := a.pl.ps.entry(a.pl.ps.id.Fingerprint)
		return ok && p.listens() && q.Port == a.pl.ps.port
	})

	// carried away: off the network, the ports close
	where.Store("")
	eventually(t, "off the home network the ports are closed", func() bool { return !answers(a) && !answers(b) })
	// a café whose router hands out the very same addresses: not home
	where.Store(cafeNet)
	never(t, 400*time.Millisecond, "a network with the same addresses and another router opened the port", func() bool { return answers(a) || answers(b) })
	if a.pl.ps.atHome() || b.pl.ps.atHome() {
		t.Errorf("a network with the same addresses and another router is taken for home")
	}
	// home again
	where.Store(atHomeNet)
	eventually(t, "at home the ports are open again", func() bool { return answers(a) && answers(b) })
	a.put("emu", "sounds", "back.syx", "after the trip")
	eventually(t, "and they synchronize again", func() bool { return b.read("emu", "sounds", "back.syx") == "after the trip" })
	// home is kept over a restart
	again, err := loadPeerSet(a.h.dataDir, a.pl.ps.port)
	if err != nil || !again.atHome() {
		t.Errorf("home after a restart: %v", err)
	}
}

// A Yes pressed on the Push after the page gave up: the other deployments,
// which the page did register, call it with the grant that names it, and
// it joins - the account was let in at the machine, which is the whole of
// the rule. (Before, their grant was refused as another account's, and the
// Push stayed out until a browser opened Deployments connected to it -
// review, 2026-12-01.)
func TestAYesAfterThePageGaveUpStillJoins(t *testing.T) {
	peerWorld(t)
	a, b := newDep(t, "Push", true), newDep(t, "Mac", true)
	for _, d := range []*dep{a, b} {
		if d.pl.ps.allowed == nil {
			d.pl.ps.allowed = d.pl.claims.allows
		}
	}
	// the page registered the Mac with a grant naming both; the Push's
	// claim stood, and the page is gone. The press at the Push: yes.
	register(t, []*dep{a, b}, b)
	a.pl.claims.wants(b.pl.ps.grant.Account, "")
	if _, ok := a.pl.claims.allow(); !ok {
		t.Fatal("the yes was not taken")
	}
	eventually(t, "the Push joined by the Mac's calls alone", func() bool { return a.pl.ps.registered() && state(b, a) == "in step" })
}

// A computer's Pung opens no port on a network until it is registered and at
// home: a firewall asks the player about a program that listens on one even
// for a moment, and Windows did so at every first start (2026-12-04), when
// the peer layer took its number by listening on every network and closing
// again. A Push listens on its network from the start.
func TestAComputerListensOnNoNetworkUntilItIsAtHome(t *testing.T) {
	peerWorld(t)
	var mu sync.Mutex
	var where []string
	old := netListen
	netListen = func(network, addr string) (net.Listener, error) {
		mu.Lock()
		where = append(where, addr)
		mu.Unlock()
		return old(network, addr)
	}
	defer func() { netListen = old }()
	start := func(homeOnly bool) {
		data := t.TempDir()
		h := &Host{modulesDir: t.TempDir(), dataDir: data, settings: loadSettings(data)}
		h.mods = &modMgr{h: h, jobs: map[string]*modJob{}}
		ctx, cancel := context.WithCancel(context.Background())
		h.startPeers(ctx, 0, homeOnly, nil)
		time.Sleep(300 * time.Millisecond)
		cancel()
		if h.peers != nil {
			h.peers.sync.run.Wait()
		}
	}
	start(true)
	mu.Lock()
	seen := append([]string(nil), where...)
	where = nil
	mu.Unlock()
	if len(seen) == 0 {
		t.Fatal("the computer looked for no number at all")
	}
	for _, a := range seen {
		if !strings.HasPrefix(a, "127.0.0.1:") {
			t.Errorf("a computer registered with nobody listened on %q", a)
		}
	}
	start(false)
	mu.Lock()
	defer mu.Unlock()
	if len(where) == 0 || strings.HasPrefix(where[0], "127.0.0.1:") {
		t.Errorf("a Push listened on %v, not on its network", where)
	}
}

// A PC is a PC in the roster: cleanPeer kept "mac" and made every other kind a Push, so each of a player's
// deployments listed the owner's PC as a Push (seen on the Mac's /api/peers after 0.10.0, 2026-12-05).
func TestAPCIsAPCInTheRoster(t *testing.T) {
	id := strings.Repeat("ab", 32)
	for kind, want := range map[string]string{"pc": "pc", "mac": "mac", "push": "push", "move": "move", "linux": "linux", "": "push", "toaster": "push"} {
		p, err := cleanPeer(peer{ID: id, Kind: kind})
		if err != nil {
			t.Fatal(err)
		}
		if p.Kind != want {
			t.Errorf("kind %q became %q, want %q", kind, p.Kind, want)
		}
	}
	if p, _ := cleanPeer(peer{ID: id, Kind: "pc"}); p.Name != "PC" {
		t.Errorf("a PC without a name is called %q", p.Name)
	}
	if p, _ := cleanPeer(peer{ID: id, Kind: "linux"}); p.Name != "Linux" {
		t.Errorf("a Linux computer without a name is called %q", p.Name)
	}
}

// A deployment's own entry says what it runs on, whatever the page that registered it or an older Pung said
// (the owner's deployments, 2026-12-06: the Move and the PC went round every roster as Pushes, and pung.live
// drew them so). Every peer takes its word; another's entry is left alone.
func TestADeploymentPutsItsOwnKindRight(t *testing.T) {
	peerWorld(t)
	was := here
	t.Cleanup(func() { here = was })
	here = kindMove
	d := newDep(t, "Move", true)
	me := d.pl.ps.self()
	other := peer{ID: strings.Repeat("cd", 32), Name: "Win Mini", Kind: "push", Ver: 3}
	wrongMe := me
	wrongMe.Kind, wrongMe.Ver = "push", 5 // (as the registering page and an older Pung had it)
	if !d.pl.ps.merge([]peer{wrongMe, other}) {
		t.Fatal("the roster was not taken")
	}
	d.pl.ps.mu.Lock()
	mine, theirs := d.pl.ps.list[me.ID], d.pl.ps.list[other.ID]
	d.pl.ps.mu.Unlock()
	// (its kind is its own word at the version it had: no new version is spent on it, and a peer that holds
	// the wrong one takes this one by the rule of one version: TestAnOldPungsEchoOfAKindCostsNothing)
	if mine.Kind != "move" || mine.Ver != 5 {
		t.Errorf("its own entry: kind %q, version %d; want move, 5", mine.Kind, mine.Ver)
	}
	if theirs.Kind != "push" || theirs.Ver != 3 {
		t.Errorf("another's entry was changed: %+v", theirs)
	}
	// the same wrong entry again, at the version it had: nothing changes back
	if d.pl.ps.merge([]peer{wrongMe}) {
		t.Errorf("an older entry of its own was taken over the corrected one")
	}
	// and a peer that holds the wrong one takes the corrected one
	if p, _ := cleanPeer(mine); !newer(p, wrongMe) || p.Kind != "move" {
		t.Errorf("the corrected entry is not the newer: %+v", p)
	}
}

// The loop of 2026-12-06: an older Pung that does not know a kind files it as a Push at the same version, and
// "push" sorted above "move" and "pc"; with each deployment putting its own kind right, every echo cost a new
// version (11,337 on the owner's Move in a morning). Now an echo changes nothing and costs nothing: of two of
// one version the one that names a kind is kept, a deployment's own kind is never taken from an echo, and a
// page's registration never changes an entry's kind.
func TestAnOldPungsEchoOfAKindCostsNothing(t *testing.T) {
	peerWorld(t)
	was := here
	t.Cleanup(func() { here = was })
	here = kindMove
	d := newDep(t, "Move", true)
	me := d.pl.ps.self()
	me.Kind, me.Ver = "move", 7
	pc := peer{ID: strings.Repeat("cd", 32), Name: "Win Mini", Kind: "pc", Ver: 9}
	d.pl.ps.merge([]peer{me, pc})
	verOf := func(id string) (int64, string) {
		d.pl.ps.mu.Lock()
		defer d.pl.ps.mu.Unlock()
		p := d.pl.ps.list[id]
		return p.Ver, p.Kind
	}
	v0, _ := verOf(me.ID)
	for i := 0; i < 20; i++ { // the old Pung's echoes, as often as it likes
		echoMe, echoPC := me, pc
		echoMe.Kind, echoMe.Ver = "push", v0
		echoPC.Kind = "push"
		d.pl.ps.merge([]peer{echoMe, echoPC})
	}
	if v, k := verOf(me.ID); v != v0 || k != "move" {
		t.Errorf("its own entry after the echoes: version %d (was %d), kind %q", v, v0, k)
	}
	if v, k := verOf(pc.ID); v != 9 || k != "pc" {
		t.Errorf("the PC's entry after the echoes: version %d, kind %q", v, k)
	}
	// of two of one version, the one that names a kind is the newer, whichever way round
	a, b := peer{ID: pc.ID, Kind: "pc", Ver: 3}, peer{ID: pc.ID, Kind: "push", Ver: 3}
	if !newer(a, b) || newer(b, a) {
		t.Errorf("of two of one version, \"push\" is kept over a kind")
	}
}
