package main

// network.go: the open instrument network (docs/OPEN-NETWORK.md) - the tier
// between the deployments of DIFFERENT players, where modules and their
// updates travel by default and stacks and presets travel by the player's
// word.
//
// The layer, in six files:
//
//	network.go   who may be in it: this deployment's membership, the members it knows, the switches
//	netstore.go  the packages it keeps, so that it can hand them on
//	netproto.go  what two members say to each other (over the peer port, /net/v1)
//	netdir.go    pung.live's directory: where the members are, and the grant that says who is one
//	netloop.go   what it does by itself: announce, take a newer pack, fetch, offer
//	netapi.go    what this Pung's own page asks of it
//
// What makes it safe among strangers: a module package is taken only when
// its SHA-256 is the one the SIGNED pack document names (modpack.go). A
// member can therefore hand over a module and can hand over nothing else.
// Everything that is not a signed package - a stack, a preset - is JSON that
// Pung reads and writes again, never a path and never a program.
//
// What is never on this network, by rule and not by setting: anything of a
// module that needs files of its player's (an emulator's firmware, the
// sounds beside it, a preset for it, a stack that names it). Those have
// their own tier, inside one player's own deployments (peers.go).

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	netProtocol = "/net/v1"
	// netGrantContext stands before a network grant's bytes in what is
	// signed. It is not the other grant's context: a grant of one kind can
	// never be read as the other, whatever a signature covers.
	netGrantContext = "pung-net-grant-v1\n"
	netGrantKind    = "net"

	maxNetMembers  = 256 // members kept in mind at once
	maxNetNick     = 40  // characters a player may call themselves
	netRenewBefore = 7 * 24 * time.Hour
)

// ---- the grant ------------------------------------------------------------

// netGrant: pung.live's word that this deployment is one signed-in player's
// and may be in the network. Unlike the other grant (peers.go), it speaks of
// ONE deployment, so that a stranger can check it with nothing else at hand.
type netGrant struct {
	V       int       `json:"v"`
	Kind    string    `json:"kind"`    // "net"
	Account string    `json:"account"` // the account's name without meaning
	Member  string    `json:"member"`  // the deployment's certificate fingerprint
	Nick    string    `json:"nick,omitempty"`
	Issued  time.Time `json:"issued"`
	Expires time.Time `json:"expires"`
}

var (
	errNetGrantSig  = errors.New("this is not signed by pung.live: a deployment joins the network signed in on pung.live")
	errNetGrantKind = errors.New("that is a grant of another kind")
	errNetGrantOld  = errors.New("that grant has run out")
)

// readNetGrant: a signed network grant, checked and read. now is the clock
// to judge its dates by (a test gives its own).
func readNetGrant(sg signedGrant, now time.Time) (*netGrant, error) {
	raw, err := base64.StdEncoding.DecodeString(sg.Grant)
	if err != nil || len(raw) == 0 || len(raw) > 8<<10 {
		return nil, errNetGrantSig
	}
	sig, err := base64.StdEncoding.DecodeString(sg.Sig)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return nil, errNetGrantSig
	}
	msg := append([]byte(netGrantContext), raw...)
	ok := false
	for _, k := range grantSigners() {
		if ed25519.Verify(k, msg, sig) {
			ok = true
			break
		}
	}
	if !ok {
		return nil, errNetGrantSig
	}
	var g netGrant
	if err := json.Unmarshal(raw, &g); err != nil {
		return nil, errNetGrantSig
	}
	if g.V != 1 {
		return nil, errors.New("that grant is of a kind a newer Pung reads: update Pung")
	}
	if g.Kind != netGrantKind {
		return nil, errNetGrantKind
	}
	if !validFingerprint(g.Member) || len(g.Account) < 8 || len(g.Account) > 64 {
		return nil, errors.New("the grant is not a whole one")
	}
	if g.Expires.IsZero() || !now.Before(g.Expires) {
		return nil, errNetGrantOld
	}
	if g.Issued.After(now.Add(24 * time.Hour)) {
		return nil, errors.New("the grant is dated ahead")
	}
	g.Nick = cleanNick(g.Nick)
	return &g, nil
}

func cleanNick(s string) string {
	s = strings.TrimSpace(s)
	out := make([]rune, 0, maxNetNick)
	for _, r := range s {
		if r < 0x20 || r == 0x7f { // (what is drawn in a page or a log is text, never control)
			continue
		}
		out = append(out, r)
		if len(out) >= maxNetNick {
			break
		}
	}
	return strings.TrimSpace(string(out))
}

// ---- a member -------------------------------------------------------------

// netShares: what a member offers beside modules. Modules are not in it:
// they travel from the moment the network is on, both ways.
type netShares struct {
	Stacks  bool `json:"stacks"`
	Presets bool `json:"presets"`
}

func (s netShares) any() bool { return s.Stacks || s.Presets }

// netMember: another player's deployment, as this one knows it.
type netMember struct {
	ID      string      `json:"id"`
	Nick    string      `json:"nick,omitempty"`
	Account string      `json:"account,omitempty"`
	Addrs   []string    `json:"addrs,omitempty"` // host:port, where it says it can be reached
	Seeder  bool        `json:"seeder,omitempty"`
	Shares  netShares   `json:"shares"`
	Grant   signedGrant `json:"grant"`
	// Platform: which pack its packages are of (packPlatform). A package is
	// asked only of a member of the same kind; everything else - pages,
	// ratings, presets, stacks - crosses between every kind. Empty: not said
	// (a directory or a member from before 0.8.2), and asked as before.
	Platform string `json:"platform,omitempty"`
	// Platforms: every platform a seeder serves packages of (netseed.go),
	// its own among them; Packs: the pack it holds of each, by generated_at
	Platforms []string          `json:"platforms,omitempty"`
	Packs     map[string]string `json:"packs,omitempty"`

	// Version: the Pung it runs, as its greeting said (netHello.Version) or the directory did. Presets and stacks
	// are taken from, and given to, a Pung of netMinShare or later only (sharesAt).
	Version string `json:"version,omitempty"`

	// what this deployment has learned of it
	Pack    string    `json:"pack,omitempty"` // the pack it holds, by generated_at
	Seen    time.Time `json:"seen,omitempty"`
	greeted uint64    // which of this deployment's hellos it has been told
	Failed  int       `json:"failed,omitempty"`
	Until   time.Time `json:"until,omitempty"` // not called again before this
}

// reachable: it says where it listens
func (m *netMember) reachable() bool { return len(m.Addrs) > 0 }

// netAddr: an address a member may be reached at. Unlike the first tier's
// roster (homeHost: the home network and nowhere else), the network's
// members are elsewhere in the world, so this allows a public address - and
// nothing that points back inside this machine or at a name of this network
// that is not a member's own business.
func netAddr(s string) (string, bool) {
	s = strings.TrimSpace(s)
	host, port, err := net.SplitHostPort(s)
	if err != nil {
		return "", false
	}
	p, err := strconv.Atoi(port)
	if err != nil || p < 1 || p > 65535 {
		return "", false
	}
	host = strings.Trim(host, "[]")
	if host == "" || len(host) > 100 {
		return "", false
	}
	if ip := net.ParseIP(host); ip != nil {
		// loopback, multicast and the rest are nobody's address out there;
		// a private one is allowed (two players in one room, a test)
		if ip.IsLoopback() && !netAllowLoopback {
			return "", false
		}
		if ip.IsUnspecified() || ip.IsMulticast() || ip.IsInterfaceLocalMulticast() {
			return "", false
		}
		return net.JoinHostPort(ip.String(), port), true
	}
	l := strings.ToLower(host)
	if strings.Trim(l, "abcdefghijklmnopqrstuvwxyz0123456789-._") != "" {
		return "", false
	}
	if l == "localhost" && !netAllowLoopback {
		return "", false
	}
	return net.JoinHostPort(l, port), true
}

// netAllowLoopback: a test, and a stand-in network on one machine, reach
// members at 127.0.0.1. Never in a release build's normal run.
var netAllowLoopback = os.Getenv("PUNG_NET_LOOPBACK") == "1"

// reachableFromHere: a private address is only anybody's on the network it
// belongs to. One from a network this machine is not on (another player's
// home, as the directory used to hand them round) is a dial into nowhere
// and a line in somebody's router log; it is not kept. A public address, a
// name, and loopback where a test allows it, are kept as they are.
func reachableFromHere(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		return false
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil || !ip.IsPrivate() {
		return true
	}
	for _, r := range ownRanges() {
		if r.Contains(ip) {
			return true
		}
	}
	return false
}

var (
	ownRangesMu sync.Mutex
	ownRangesAt time.Time
	ownRangesV  []*net.IPNet
)

// ownRanges: the private networks this machine is on now, asked of its
// interfaces and kept for half a minute (learn is called for every hello)
func ownRanges() []*net.IPNet {
	ownRangesMu.Lock()
	defer ownRangesMu.Unlock()
	if time.Since(ownRangesAt) < 30*time.Second {
		return ownRangesV
	}
	var out []*net.IPNet
	if ifs, err := net.Interfaces(); err == nil {
		for _, i := range ifs {
			addrs, err := i.Addrs()
			if err != nil {
				continue
			}
			for _, a := range addrs {
				if n, ok := a.(*net.IPNet); ok && n.IP.IsPrivate() {
					out = append(out, n)
				}
			}
		}
	}
	ownRangesAt, ownRangesV = time.Now(), out
	return out
}

// ---- this deployment's membership -----------------------------------------

// netSelf: what this deployment is in the network, as it is kept on the disk
// (<data>/peer/network.json; beside the identity it belongs to).
type netSelf struct {
	Grant   signedGrant `json:"grant"`
	Nick    string      `json:"nick,omitempty"`
	Joined  time.Time   `json:"joined,omitempty"`
	Account string      `json:"account,omitempty"`
	// NickSet: the player set Nick HERE and pung.live has not taken it as the account's yet. The name is the
	// account's (the site: account/maker.go): what a Pung has is what the directory last told it, except a name
	// its player just set on it, which the next announcement says is a change (netdir.go). Kept with the name:
	// a Pung that restarts between the two has not forgotten that its player meant it.
	NickSet bool `json:"nick_set,omitempty"`
}

type network struct {
	h     *Host
	id    *peerIdentity
	dir   *netDirectory
	certs *certStore // pung.live's certifications, as heard (netcert.go)
	downs *downStore // and its words that a thing is not to be offered (netdown.go)
	// what this player took back from everybody, as pung.live is to hear it (keepfor.go)
	withdrawals *withdrawals
	pn          *peerNet
	st          *packStore
	reg         *netRegistry // pung.live's index of the network (netregistry.go)
	index       *netIndex    // what the network holds, as this deployment has heard (netindex.go)
	path        string

	limOnce sync.Once
	lim     *netLimiter

	takeOnce sync.Once // collections coming in (nettake.go)
	takeJobs *takeJobs

	tastedMu sync.Mutex
	tasted   map[string]string // the sounds the player took from the network -> the object (scanLibrary)

	givenOnce sync.Once
	gave      *netGiven // what the network gave this deployment (netdormant.go)

	findMu  sync.Mutex
	findAt  map[string]time.Time // a query -> when the members were last asked it
	askedAt map[string]time.Time // a member -> when it was last asked anything

	libMu   sync.Mutex
	lib     *netLibIndex // what it offers, folder by folder (netlib.go)
	sumOnce sync.Once
	sum     *sumCache // what a file of the library is, by its size and time
	adMu    sync.Mutex
	taken   map[string]takenFile // kind/id -> the file a taken object became (netlib.go, takenMap)
	ad      map[string]bool      // what came from the network and is here now (netlib.go)
	exMu    sync.Mutex
	ex      map[string]bool // module -> it needs files of its player's, so it is not the network's
	exAt    time.Time

	// a seeder's packs of every platform (netseed.go)
	seedMu    sync.Mutex
	seedCache []seedPack
	seedRead  bool

	mu           sync.Mutex
	seedErr      map[string]string // platform -> why its pack could not be read lately
	saysPlatform string            // (a test's seeder of another platform: platform())
	self         netSelf
	grant        *netGrant // read from self.Grant, while it holds
	members      map[string]*netMember
	sayCursors   map[string]*sayCursor // the gossip cursor per member (netloop.go)
	port         int                   // where this deployment listens for members (0: it only calls)
	public       string                // host:port the directory or the router says this deployment is at
	mapped       string                // what the router mapped, where it did (portmap.go)
	lastDir      time.Time
	lastWant     string // what it last told the directory it is looking for
	helloGen     uint64 // grows whenever what this deployment says of itself changes
	dirErr       string
	recent       []netTransfer
	wantErr      map[string]string // a package it is looking for -> why it has not come
	stats        netStats
	kick         chan struct{}
	changed      chan struct{} // the player saved, renamed or removed something (netloop.go, libraryChanged)
	dirNick      string        // the name the directory was last told (netdir.go, announce), once dirSaid
	dirSaid      bool
	nickErr      string        // why the name its player set here is not the account's (the directory's words)
	done         chan struct{} // closed when its loop has ended (a test waits for it)
	mapDone      chan struct{} // the same for the port the router gave (portmap.go)
}

// netTransfer: a package, a stack or a preset that came or went
type netTransfer struct {
	At   time.Time `json:"at"`
	Way  string    `json:"way"`  // "in" | "out"
	Kind string    `json:"kind"` // "module" | "pack" | "stack" | "preset" | "collection"
	What string    `json:"what"`
	Who  string    `json:"who,omitempty"` // the member's nickname, or the start of its fingerprint
	Size int64     `json:"size,omitempty"`
}

type netStats struct {
	In       int64 `json:"in"`        // bytes taken
	Out      int64 `json:"out"`       // bytes given
	Modules  int   `json:"modules"`   // packages that came
	Served   int   `json:"served"`    // packages given
	Refused  int   `json:"refused"`   // callers turned away
	Announce int   `json:"announces"` // times it told the directory where it is
}

const netRecentKept = 30

func newNetwork(h *Host, id *peerIdentity, pn *peerNet, port int) *network {
	n := &network{h: h, id: id, pn: pn, port: port,
		path:    filepath.Join(h.dataDir, "peer", "network.json"),
		members: map[string]*netMember{},
		kick:    make(chan struct{}, 1),
		changed: make(chan struct{}, 1),
		done:    make(chan struct{}),
		mapDone: make(chan struct{}),
	}
	n.st = newPackStore(h, filepath.Join(h.dataDir, "packages"))
	n.dir = newNetDirectory(n)
	n.reg = newNetRegistry(n)
	n.load()
	n.index = newNetIndex(n)
	// what pung.live has looked at and signed, which travels between members
	// and is the finder's default filter (netcert.go)
	n.certs = newCertStore(filepath.Join(h.dataDir, "peer"))
	n.downs = newDownStore(filepath.Join(h.dataDir, "network"))
	n.withdrawals = newWithdrawals(filepath.Join(h.dataDir, "network"))
	return n
}

func (n *network) load() {
	raw, err := os.ReadFile(n.path)
	if err != nil {
		return
	}
	var s netSelf
	if json.Unmarshal(raw, &s) != nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.self = s
	if g, err := readNetGrant(s.Grant, time.Now()); err == nil && g.Member == n.id.Fingerprint {
		n.grant = g
		n.self.Account = g.Account
	}
}

func (n *network) saveLocked() {
	raw, err := json.MarshalIndent(n.self, "", " ")
	if err != nil {
		return
	}
	if err := writeWhole(n.path, raw, 0o600); err != nil {
		log.Printf("network: keeping the membership: %v", err)
	}
}

// on: this deployment is in the network: its player has signed in and added
// it on pung.live (the inner circle's registration says so) and switched the
// network on here (netOff: on while presets or stacks are shared).
//
// A deployment that is in no account is in no network, and tells pung.live
// nothing: not a fingerprint, not that it exists.
func (n *network) on() bool {
	if netOff(n.h.settings.get()) {
		return false
	}
	return n.signedIn()
}

// netOff: this deployment is out of the network. Presets are the price of being in it (the owner, 2026-12-20:
// "Presets must be shared to participate in the global network - not just stacks"; "if presets sharing is turned off
// the global network sharing is turned off"): the network is on exactly while presets are shared and the player has
// not switched it off, and stacks are shared within it or not. A deployment in an account starts out of it until its
// player switches it on, which turns presets and stacks on (sharingRule; "out until switched on", the same day).
// Until then the network was on by itself with the account (2026-11-30) and a Move was the exception. A seeder
// (pung.live's own Pung: it holds the catalog's instruments for every member) is in while it seeds.
func netOff(s settings) bool {
	if s.NetworkOff {
		return true
	}
	if s.NetSeed && !onMove {
		return false
	}
	return !s.SharePresets
}

// ruleNotice: this Pung was in the network before presets became its price (it holds a membership from then) and is
// out now only because nothing is ticked: it says so once, in Setup, until its player switches it on or says not now
// (the owner, 2026-12-20, on my word that the network must not shrink without a word). A Pung signed in since, or
// switched off by its player, is not told: nothing changed for it.
func (n *network) ruleNotice(on, signedIn, member bool) bool {
	s := n.h.settings.get()
	return !on && signedIn && member && !s.NetworkOff && !s.SharePresets && !s.NetRuleTold && !onMove
}

// signedIn: this deployment is one a signed-in player has added to their
// account - either the inner circle's registration says so (peers.go), or
// it already holds a membership of the network's own.
func (n *network) signedIn() bool {
	if n.h != nil && n.h.peers != nil && n.h.peers.ps.registered() {
		return true
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.grant != nil
}

// shares: what this deployment offers beside modules. Opting out of a kind
// is also opting out of receiving it (the client asks for nothing it does
// not give, and a member refuses a caller that gives nothing).
func (n *network) shares() netShares {
	s := n.h.settings.get()
	return netShares{Stacks: s.ShareStacks, Presets: s.SharePresets}
}

// seeder: never on a Move, which holds no catalog (Schwung installs its
// instruments there): a setting that says so from elsewhere is not believed
func (n *network) seeder() bool { return !onMove && n.h.settings.get().NetSeed }

// ---- Pung's own instruments: earned by sharing ----------
//
// A module of a source the signed pack names as earned (catalogDoc.Earned;
// Pung's own source is the one meant) comes through the network only - it
// is in no release tarball and pung.live does not serve its package openly -
// and a member is given it only while it shares BOTH its stacks and its
// presets. It is the opt-in made visible at the one place every player looks
// (the owner, 2026-11-30: "give access to the modules that come from the
// pung channel only to the ones that accept sharing"; both switches; asleep
// when the sharing stops, as what the network gave already sleeps when a
// player leaves it - netdormant.go). The list is EMPTY at this time, on the
// owner's word the same day: everything open, nothing sleeps, until the
// network holds enough that sharing is a real offer. Turning it on is one
// line in scripts/catalog-policy.json and a publish.

// earned: this module is one of those - by the signed pack's word, not by
// anything written here (modmgr.go, catalogDoc.Earned)
func (n *network) earned(e catalogEntry) bool {
	if n == nil || n.h == nil {
		return false
	}
	return n.h.mods.earned(e)
}

// givesBoth: this deployment shares its stacks and its presets
func (n *network) givesBoth() bool {
	s := n.shares()
	return s.Stacks && s.Presets
}

// mayHave: this deployment may take that module now. A seeder holds every
// package of the pack whatever it shares, because serving is its whole job;
// it is given one only to a member that gives (answerPackage).
func (n *network) mayHave(e catalogEntry) bool {
	if !n.earned(e) {
		return true
	}
	if n == nil {
		return false
	}
	return n.seeder() || (n.live() && n.givesBoth())
}

// earnedSHA: that package is an earned module's, by the signed pack this deployment holds
func (n *network) earnedSHA(sha string) bool {
	if n == nil || n.h == nil || n.h.mods == nil {
		return false
	}
	for _, e := range n.h.mods.catalogEntries() {
		if strings.EqualFold(e.SHA256, sha) {
			return n.earned(e)
		}
	}
	// a seeder's packs of other platforms say it of their own (netseed.go)
	if n.seeder() {
		for _, s := range n.seedEntries() {
			if strings.EqualFold(s.e.SHA256, sha) {
				return s.earned
			}
		}
	}
	return false
}

// earnedModule: that module, by id, is earned
func (n *network) earnedModule(id string) bool {
	if n == nil || n.h == nil || n.h.mods == nil {
		return false
	}
	e, ok := n.h.mods.entry(id)
	return ok && n.earned(e)
}

// whyNotGiven: the sentence a player reads where an earned module is withheld
const whyNotGiven = "Pung's own instruments come through the network, to players who share their presets and stacks: switch both on and it is yours"

// member: this deployment holds a grant that still holds
func (n *network) member() bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.grant != nil && time.Now().Before(n.grant.Expires)
}

// live: it is switched on and it is a member
func (n *network) live() bool { return n.on() && n.member() }

// account: the name without meaning that pung.live gives this player's
// account. One account, one vote (netindex.go).
func (n *network) account() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.grant != nil {
		return n.grant.Account
	}
	return n.self.Account
}

func (n *network) heldGrant() (signedGrant, *netGrant) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.grant == nil {
		return signedGrant{}, nil
	}
	g := *n.grant
	return n.self.Grant, &g
}

// takeGrant: a grant for this deployment, from pung.live through the
// directory or through this Pung's own page. The newer one is kept.
func (n *network) takeGrant(sg signedGrant) (*netGrant, error) {
	g, err := readNetGrant(sg, time.Now())
	if err != nil {
		return nil, err
	}
	if g.Member != n.id.Fingerprint {
		return nil, errors.New("that grant is another deployment's")
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.grant != nil && !g.Issued.After(n.grant.Issued) && n.grant.Expires.After(g.Expires) {
		return n.grant, nil // (an older one: what is held says more)
	}
	first := n.grant == nil
	n.grant, n.self.Grant, n.self.Account = g, sg, g.Account
	if n.self.Joined.IsZero() {
		n.self.Joined = time.Now().UTC()
	}
	// (THE NAME IS NEVER TAKEN FROM A GRANT. A grant's name is the one this Pung announced, echoed: the
	// directory makes it of nothing else. Until 2026-12-15 it was taken back from every grant, so a name the
	// player set, or cleared, while an announcement was on its way was undone by that announcement's answer.)
	n.saveLocked()
	if first {
		log.Printf("network: this deployment is a member (until %s)", g.Expires.Format(time.RFC3339))
	}
	return g, nil
}

// needsGrant: there is none, or it runs out soon
func (n *network) needsGrant() bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.grant == nil || time.Until(n.grant.Expires) < netRenewBefore
}

// leave: the player switched the network off here, or took this deployment
// out. What it has stays; what it is in the network goes.
func (n *network) leave() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.grant, n.self = nil, netSelf{Nick: n.self.Nick}
	n.members = map[string]*netMember{}
	n.saveLocked()
	log.Printf("network: this deployment left the network")
}

// farewell: a Pung leaving the network tells the members it knows that it shares nothing now (a hello as it stands
// once its settings say so: sharingRule), so they refuse it at once instead of going by its last hello until that
// ends. Found by the tests' rewrite for presets as the network's price (2026-12-20): a leaving Pung said nothing, and
// a member asked directly past the leaver's own refusal still handed it a collection. Best effort, a few seconds at
// most, every member at once; then the Pung leaves (leaveSaying).
func (n *network) farewell() {
	ms := n.askable()
	if len(ms) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	for _, m := range ms {
		wg.Add(1)
		go func(m *netMember) {
			defer wg.Done()
			n.greet(ctx, m) //nolint:errcheck // (a member that does not hear it goes by its last hello, as before)
		}(m)
	}
	wg.Wait()
}

// outWhy: why this Pung cannot take a thing of the network's, in what the player can do about it (presets are the
// network's price, 2026-12-20: most Pungs out of it are out because nothing is ticked)
func (n *network) outWhy() error {
	s := n.h.settings.get()
	switch {
	case !n.signedIn():
		return errors.New("this Pung is not in the network: sign in with pung.live, then switch it on (Setup)")
	case s.NetworkOff || !s.SharePresets:
		return errors.New("this Pung is not in the network: share your presets to take part (Setup)")
	default:
		return errors.New("this Pung is not in the network yet: it is waiting for pung.live")
	}
}

// leaveSaying: out of the network, the members told first (farewell)
func (n *network) leaveSaying() {
	n.farewell()
	n.leave()
}

func (n *network) nick() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.self.Nick
}

func (n *network) setNick(s string) {
	s = cleanNick(s)
	n.mu.Lock()
	changed := n.self.Nick != s
	n.self.Nick = s
	if changed {
		n.self.NickSet, n.nickErr = true, "" // (set here by its player: the directory is told it is a change)
	}
	n.saveLocked()
	n.mu.Unlock()
	n.helloChanged()
	if changed {
		// THE NAME IS SAID NOW, where it counts. pung.live's index names a thing's maker by the name in the
		// announcing Pung's grant, and the grant is the directory's, made when this Pung last announced there:
		// until 2026-12-15 a new name waited up to ten minutes for the next grant and then up to six hours for
		// the next announcement of an unchanged library, and meanwhile the player's things stood on pung.live
		// under no name and their maker's page was empty (found on the stage, where the name was set a moment
		// after the first announcement). The round goes by what was SAID, not by when: it tells the directory
		// while the name differs from the one the directory last heard (nameUnsaid), and the index while the
		// grant's name differs from the one its last announcement came with (netregistry.go). A name set while
		// an announcement is on its way is told with the next, whatever that one's answer brings.
		n.wake()
	}
}

// rename: the player sets their name on this Pung, and is told at once how it ended. The name is their
// account's, one for all their Pungs and nobody else's: pung.live says whether it is free (the site:
// account/maker.go). It answers the name this Pung has afterwards and, where that is not the one asked for, why,
// in pung.live's words. Out of the network, or with pung.live not answering, the name is kept here and said the
// moment it can be.
func (n *network) rename(ctx context.Context, name string) (string, string) {
	n.mu.Lock()
	n.nickErr = "" // (a new try: what was said of the last one is over)
	n.mu.Unlock()
	n.setNick(name)
	if n.on() {
		n.mu.Lock()
		var want []string
		if n.lastWant != "" {
			want = strings.Split(n.lastWant, ",")
		}
		n.mu.Unlock()
		c, cancel := context.WithTimeout(ctx, 8*time.Second)
		n.dir.announce(c, want) //nolint:errcheck // (not heard: the round says it again, nameUnsaid)
		cancel()
		n.helloChanged()
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.self.Nick, n.nickErr
}

// accountsName: pung.live says what the account is called now (wants.go: asked every minute and a half). This
// Pung takes the name, unless its player set another here that pung.live has not heard yet. The directory is
// then told at the next round, which brings the membership that carries the name (nameUnsaid).
//
// Only a name, never the lack of one: an account that has none yet takes the first its Pungs ANNOUNCE (the
// site: makerFor), and this question comes more often than an announcement - taken here, "no name" would wipe
// the name a player has had on this Pung all along, a moment before it became their account's. A name taken
// away elsewhere reaches this Pung with its next announcement.
func (n *network) accountsName(name string) {
	name = cleanNick(name)
	if name == "" {
		return
	}
	n.mu.Lock()
	if n.self.NickSet || n.self.Nick == name {
		n.mu.Unlock()
		return
	}
	n.self.Nick, n.nickErr = name, ""
	n.saveLocked()
	n.mu.Unlock()
	n.helloChanged()
}

// nameUnsaid: the directory was told another name than this deployment has now
func (n *network) nameUnsaid() bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.dirSaid && (n.dirNick != n.self.Nick || n.self.NickSet)
}

// ---- the members this deployment knows -------------------------------------

// learn: members the directory named, or one that called here. Each one's
// grant is checked: what the directory says is read, never believed.
func (n *network) learn(list []netMember) int {
	now := time.Now()
	took := 0
	n.mu.Lock()
	defer n.mu.Unlock()
	for i := range list {
		m := list[i]
		g, err := readNetGrant(m.Grant, now)
		if err != nil || g.Member != strings.ToLower(strings.TrimSpace(m.ID)) {
			continue
		}
		if g.Member == n.id.Fingerprint {
			continue // (itself)
		}
		var addrs []string
		for _, a := range m.Addrs {
			if c, ok := netAddr(a); ok && len(addrs) < 6 && reachableFromHere(c) {
				addrs = append(addrs, c)
			}
		}
		old := n.members[g.Member]
		if old == nil {
			// a full roster makes room: the member longest unheard that is
			// no seeder goes (review, 2026-12-01: a long-running Push's
			// roster filled with dead members and froze until restart)
			if len(n.members) >= maxNetMembers && !n.evictOneLocked() {
				continue
			}
			old = &netMember{ID: g.Member}
			n.members[g.Member] = old
		}
		old.Nick, old.Account, old.Grant = g.Nick, g.Account, m.Grant
		old.Seeder, old.Shares = m.Seeder, m.Shares
		if m.Platform != "" {
			old.Platform = m.Platform
		}
		if m.Platforms != nil { // (a directory that does not carry them leaves the hello's word)
			old.Platforms = m.Platforms
		}
		if m.Packs != nil {
			old.Packs = m.Packs
		}
		if len(addrs) > 0 {
			old.Addrs = addrs
		}
		if m.Pack != "" {
			old.Pack = m.Pack
		}
		if m.Version != "" {
			old.Version = m.Version
		}
		took++
	}
	return took
}

// netMinShare: the oldest Pung presets and stacks are shared with, both ways (the owner, 2026-12-13). From it on a
// Pung offers other players only what its player created with the network (origin.go); an older one offers its
// whole library, a bank its player bought among it. A release alone does not end that: a Pung is updated by its
// player, whenever they come to it. So a Pung of this version or later takes no preset, stack or collection from
// an older one, asks it for none, and gives it none - it is treated as a member that shares nothing, which the
// network already knows how to treat ("off is off both ways"). Instruments, which are signed by pung.live, go on
// between every version. pung.live's directory and index hold the same line (the site: account/net.go).
const netMinShare = "0.16.0"

// sharesAt: a Pung of that version is one presets and stacks are shared with. No version: not known yet (a member
// is greeted before it is asked), so no. A version that is no number (a development build) is of now.
func sharesAt(v string) bool {
	v = strings.TrimSpace(v)
	if v == "" {
		return false
	}
	if c := v[0]; c < '0' || c > '9' {
		return true
	}
	return !versionLess(v, netMinShare)
}

// known: the members, seeders first and then by when they were last heard
func (n *network) known() []*netMember {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := make([]*netMember, 0, len(n.members))
	for _, m := range n.members {
		c := *m
		out = append(out, &c)
	}
	sortMembers(out)
	return out
}

func sortMembers(out []*netMember) {
	// seeders first (they always answer), then those heard from most recently
	for i := 1; i < len(out); i++ {
		for j := i; j > 0; j-- {
			a, b := out[j-1], out[j]
			better := false
			switch {
			case a.Seeder != b.Seeder:
				better = b.Seeder
			case !a.Seen.Equal(b.Seen):
				better = b.Seen.After(a.Seen)
			default:
				better = b.ID < a.ID
			}
			if !better {
				break
			}
			out[j-1], out[j] = out[j], out[j-1]
		}
	}
}

func (n *network) memberByID(id string) *netMember {
	n.mu.Lock()
	defer n.mu.Unlock()
	if m := n.members[id]; m != nil {
		c := *m
		return &c
	}
	return nil
}

// heard: it answered
func (n *network) heard(id string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if m := n.members[id]; m != nil {
		m.Seen = time.Now()
		m.Failed, m.Until = 0, time.Time{}
	}
}

// told: it has heard what this deployment now says of itself
func (n *network) told(id string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if m := n.members[id]; m != nil {
		m.greeted = n.helloGen
	}
}

// helloChanged: what this deployment says of itself is not what it said
// (its nickname, what it shares, the pack it holds, whether it seeds). The
// members are told at the next round rather than at the next half hour.
func (n *network) helloChanged() {
	n.mu.Lock()
	n.helloGen++
	n.mu.Unlock()
	n.wake()
}

// needsGreeting: this member has not heard the latest, or not lately
func (n *network) needsGreeting(m *netMember) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return m.greeted != n.helloGen || time.Since(m.Seen) >= netGreetIn
}

// netBackoff: how long a member that did not answer is left alone
func netBackoff(failed int) time.Duration {
	d := time.Duration(1<<min(failed, 6)) * 30 * time.Second
	if d > 30*time.Minute {
		d = 30 * time.Minute
	}
	return d
}

// silent: it did not answer, so it is left alone for a while
func (n *network) silent(id string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if m := n.members[id]; m != nil {
		m.Failed++
		m.Until = time.Now().Add(netBackoff(m.Failed))
	}
}

// askable: members worth calling now
func (n *network) askable() []*netMember {
	now := time.Now()
	out := []*netMember{}
	for _, m := range n.known() {
		if !m.reachable() || now.Before(m.Until) {
			continue
		}
		out = append(out, m)
	}
	return out
}

func (n *network) note(t netTransfer) {
	t.At = time.Now().UTC()
	n.mu.Lock()
	defer n.mu.Unlock()
	n.recent = append(n.recent, t)
	if len(n.recent) > netRecentKept {
		n.recent = n.recent[len(n.recent)-netRecentKept:]
	}
	switch {
	case t.Way == "in":
		n.stats.In += t.Size
		if t.Kind == "module" {
			n.stats.Modules++
		}
	case t.Way == "out":
		n.stats.Out += t.Size
		if t.Kind == "module" {
			n.stats.Served++
		}
	}
}

// wait: until its loop has ended (Pung is going down; a test's cleanup)
func (n *network) wait() {
	select {
	case <-n.done:
	case <-time.After(10 * time.Second):
	}
	select {
	case <-n.mapDone:
	case <-time.After(10 * time.Second):
	}
	if n.index != nil {
		n.index.flush()
	}
}

func (n *network) wake() {
	select {
	case n.kick <- struct{}{}:
	default:
	}
}

// who: a member in a line of log or a page, by its nickname or the start of
// its fingerprint. Never an address, and never anything of its player's.
func who(m *netMember) string {
	if m == nil {
		return "?"
	}
	if m.Nick != "" {
		return m.Nick
	}
	return m.ID[:8]
}

func (n *network) describe() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	switch {
	case n.grant == nil:
		return "not a member"
	case n.port == 0:
		return "a member, calling only"
	case n.public != "":
		return fmt.Sprintf("a member at %s", n.public)
	}
	return "a member"
}

// forgetMembers: every member out of mind (a test: what is remembered of
// the network is shown with nobody within reach)
func (n *network) forgetMembers() {
	n.mu.Lock()
	n.members = map[string]*netMember{}
	n.mu.Unlock()
}

// evictOneLocked: the member longest unheard, and not a seeder, leaves the
// roster to make room; false when every member is a seeder (nothing goes).
// n.mu held.
func (n *network) evictOneLocked() bool {
	var worst *netMember
	for _, m := range n.members {
		if m.Seeder {
			continue
		}
		if worst == nil || m.Seen.Before(worst.Seen) || (m.Seen.Equal(worst.Seen) && m.Failed > worst.Failed) {
			worst = m
		}
	}
	if worst == nil {
		return false
	}
	delete(n.members, worst.ID)
	return true
}
