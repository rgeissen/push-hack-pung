package main

// peers.go: a player's own deployments, known to each other: the first tier
// of synchronization (the owner, 2026-11-29: "peer to peer (comes with pung
// core) - hosted through pung.live (comes with pung extended)"; "a world-class
// peer to peer sync layer in pung core - no shortcuts"; "only the
// registration is going through pung.live").
//
// The layer, in six files:
//
//	peers.go        who the peers are: this Pung's identity, and the list of its player's deployments
//	peernet.go      how two Pungs talk: one encrypted connection, each side known by its certificate
//	peersync.go     what they say: what each holds, what each lacks, a file out, a file in
//	peerapi.go      what this Pung's own page and pung.live may ask of it
//	peerclaim.go    which account this deployment belongs to: let in once, by somebody at the machine
//	peerstanding.go whether that account still holds it, asked of pung.live by the deployment itself
//
// Registration. Synchronizing is what a login on pung.live gives its player
// (the owner, 2026-11-29: "we should offer a login to sync between
// deployments - and only if you login you get the firmware and initial sound
// sync"); a Pung that plays alone needs none. Signed in, a player has their
// deployments side by side on pung.live's Deployments page, and pung.live
// signs a grant: the fingerprints of the deployments that are that player's.
// The page hands each deployment the grant and the others' names and
// addresses. A Pung takes as its peers only deployments a grant with
// pung.live's signature names: another page, or a machine on the same
// network, cannot make itself one.
//
// That is all pung.live does. No file and no list of files ever reaches it,
// and once the deployments know each other they need it no more. They keep
// the list of each other (the roster) themselves: each entry has a version;
// a change made anywhere (a name, an address, one taken out) is passed on by
// every deployment to those it talks to, and the higher version of an entry
// wins everywhere, so they all end with the same list whatever order they
// heard of it in. The grant travels with it: a deployment that was off when
// another was registered takes the newer grant from any of them, the new one
// included, since it is pung.live's signature that is believed and not who
// brings it.
//
// From then on a Pung talks to its peers directly on the home network
// (peernet.go). There is no first and no second among them: any direction,
// any order of installation, any number. A Push accepts its peers' calls
// always. A computer is carried about, so its Pung accepts them only where
// it is at home (netid.go: a network known by its router, learned when its
// player registers it and whenever one of their deployments answers it);
// elsewhere its port is closed, and it only calls.
//
// Being let in, and being taken out. A grant is not enough to take a
// deployment into an account: somebody at the machine says yes once, and on
// a Push that press is made on the Push (peerclaim.go, claimview.go).
// Taking it out again is the same thing backwards, and it must be as
// dependable: so it is NOT a message. The page posts dismiss to whatever it
// can reach, and whether that arrives or not the deployment asks pung.live
// itself whether the account still holds it (peerstanding.go), proving who
// it is with its certificate and no browser. Silence - a Push with no
// internet, a service that is down - changes nothing there; only a plain
// "no", twice, and then the account is forgotten and it must be let in
// again. Before 2026-11-30 the one lost call was enough for a deployment to
// stay in an account it had been taken out of, which is how the owner's own
// Push was put back without a question.
//
// What is synchronized on this tier: every folder an instrument keeps for its
// player's files (firmware, samples, banks, libraries), and the player's own
// presets, stacks and racks (peersync.go, sharedFolders). It needs no further yes than the
// registration, and each deployment has a switch of its own that stops it
// there (settings: no_peer_sync), which pung.live cannot change.

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// peerPortOffset: a Pung's peers reach it two ports above its page (7722
// beside 7720: 7721 is the secure link's, secure.go)
const peerPortOffset = 2

// ---- this Pung's identity ---------------------------------------------------------

// peerIdentity: a certificate of this Pung's own, made once and kept. Its
// fingerprint is who this Pung is to its peers: the roster names it, and they
// accept no other.
type peerIdentity struct {
	cert        tls.Certificate
	Fingerprint string // SHA-256 of the certificate, hex
}

func fingerprintOf(der []byte) string {
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

// identitySecret: a secret of this machine's hardware, where its files are served to others (a Move: Schwung Manager
// serves /data/UserData, Pung's folder too, to the home network with no login): the identity's key is kept sealed
// with it, so a copy of the file is no identity anywhere else (the review of 2026-12-09, S1). nil: kept as it is.
var identitySecret = func() []byte { return nil }

const sealedKeyName = "key.sealed"

// sealKey, openKey: the key's PEM sealed with the machine's secret (AES-256-GCM, the nonce first)
func sealKey(secret, plain []byte) ([]byte, error) {
	k := sha256.Sum256(append([]byte("pung identity key|"), secret...))
	block, err := aes.NewCipher(k[:])
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plain, nil), nil
}

func openKey(secret, sealed []byte) ([]byte, error) {
	k := sha256.Sum256(append([]byte("pung identity key|"), secret...))
	block, err := aes.NewCipher(k[:])
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(sealed) < gcm.NonceSize() {
		return nil, errors.New("too short")
	}
	return gcm.Open(nil, sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():], nil)
}

// loadPeerIdentity reads <data>/peer/cert.pem and key.pem, or makes them. Where the machine has a secret
// (identitySecret), the key is kept sealed with it (key.sealed), and a key from before is sealed at the start.
func loadPeerIdentity(dataDir string) (*peerIdentity, error) {
	dir := filepath.Join(dataDir, "peer")
	cp, kp := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	if secret := identitySecret(); len(secret) > 0 {
		sp := filepath.Join(dir, sealedKeyName)
		if sealed, err := os.ReadFile(sp); err == nil {
			certPEM, _ := os.ReadFile(cp)
			if keyPEM, err := openKey(secret, sealed); err == nil {
				if c, err := tls.X509KeyPair(certPEM, keyPEM); err == nil && len(c.Certificate) > 0 {
					os.Remove(kp) //nolint:errcheck // (never both)
					return &peerIdentity{cert: c, Fingerprint: fingerprintOf(c.Certificate[0])}, nil
				}
			}
			log.Printf("peers: the identity's sealed key does not open on this machine: a new identity")
		} else if c, err := tls.LoadX509KeyPair(cp, kp); err == nil && len(c.Certificate) > 0 {
			// a key from before sealing: sealed now, the plain copy gone, the same identity
			if keyPEM, err := os.ReadFile(kp); err == nil {
				if sealed, err := sealKey(secret, keyPEM); err == nil && writeWhole(sp, sealed, 0o600) == nil {
					os.Remove(kp) //nolint:errcheck
					log.Printf("peers: the identity's key is sealed with this machine now")
				}
			}
			return &peerIdentity{cert: c, Fingerprint: fingerprintOf(c.Certificate[0])}, nil
		}
	} else if c, err := tls.LoadX509KeyPair(cp, kp); err == nil && len(c.Certificate) > 0 {
		return &peerIdentity{cert: c, Fingerprint: fingerprintOf(c.Certificate[0])}, nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "Pung", Organization: []string{"Pung"}},
		NotBefore:    time.Now().Add(-24 * time.Hour),
		NotAfter:     time.Now().AddDate(30, 0, 0), // (it is known by its fingerprint, not trusted for its dates)
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	kder, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	// the key first, and each file whole or not at all: a certificate without
	// its key would be a new identity at the next start, unknown to every peer
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kder})
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	if secret := identitySecret(); len(secret) > 0 {
		sealed, err := sealKey(secret, keyPEM)
		if err != nil {
			return nil, err
		}
		if err := writeWhole(filepath.Join(dir, sealedKeyName), sealed, 0o600); err != nil {
			return nil, err
		}
		os.Remove(kp) //nolint:errcheck
	} else if err := writeWhole(kp, keyPEM, 0o600); err != nil {
		return nil, err
	}
	if err := writeWhole(cp, certPEM, 0o644); err != nil {
		return nil, err
	}
	c, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, err
	}
	return &peerIdentity{cert: c, Fingerprint: fingerprintOf(der)}, nil
}

// writeWhole: a file written beside its place and moved there, with the error
func writeWhole(p string, raw []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, err = f.Write(raw)
	if err == nil {
		// on the disk before it takes the name: a laptop that loses power right after left an empty grant or roster,
		// and a first key lost is a new identity (the review of 2026-12-09)
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp) //nolint:errcheck
		return err
	}
	return os.Rename(tmp, p)
}

// ---- the grant -----------------------------------------------------------------------

// grant: pung.live's word that these deployments are one signed-in player's.
type grant struct {
	V           int       `json:"v"`
	Account     string    `json:"account"` // the account, by a name without meaning
	Serial      int64     `json:"serial"`  // it grows with every change to the account's deployments
	Issued      time.Time `json:"issued"`
	Deployments []string  `json:"deployments"` // their certificates' fingerprints
}

func (g *grant) names(id string) bool {
	if g == nil {
		return false
	}
	for _, d := range g.Deployments {
		if d == id {
			return true
		}
	}
	return false
}

// signedGrant: a grant as it travels: its bytes (base64, so that what was
// signed is what is read) and pung.live's signature over them.
type signedGrant struct {
	Grant string `json:"grant"`
	Sig   string `json:"sig"`
}

// grantContext stands before the grant's bytes in what is signed: the key
// signs grants, and a signature of it is good for nothing else.
const grantContext = "pung-grant-v1\n"

// grantKeys: the public halves of pung.live's registration keys (Ed25519,
// hex). The private half signs grants where pung.live keeps its accounts; it
// is not the pack key and is in no repository. More than one, so that a key
// can be replaced over two releases.
var grantKeys = []string{
	// account.pung.live, made at its first start on 2026-11-29 (its log names it;
	// GET https://account.pung.live/v1/me answers it as "key")
	"067d2766d77db79bd5d81f1e75291ade087b7e3d301e7bd3bed1c359ed474cd0",
}

// grantSigners: the keys a grant's signature is checked against. A staging
// copy of the registration names its own in Pung's environment
// (PUNG_GRANT_KEY, as PUNG_PACK_URL names a staging pack).
var grantSigners = func() []ed25519.PublicKey {
	var out []ed25519.PublicKey
	for _, k := range append(append([]string{}, grantKeys...), strings.Split(os.Getenv("PUNG_GRANT_KEY"), ",")...) {
		if raw, err := hex.DecodeString(strings.TrimSpace(k)); err == nil && len(raw) == ed25519.PublicKeySize {
			out = append(out, ed25519.PublicKey(raw))
		}
	}
	return out
}

var errGrantSig = errors.New("this is not signed by pung.live: deployments are registered with each other on pung.live, signed in")

// readGrant: a signed grant, checked and read
func readGrant(sg signedGrant) (*grant, error) {
	raw, err := base64.StdEncoding.DecodeString(sg.Grant)
	if err != nil || len(raw) == 0 || len(raw) > 16<<10 {
		return nil, errGrantSig
	}
	sig, err := base64.StdEncoding.DecodeString(sg.Sig)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return nil, errGrantSig
	}
	signed := false
	msg := append([]byte(grantContext), raw...)
	for _, k := range grantSigners() {
		if ed25519.Verify(k, msg, sig) {
			signed = true
			break
		}
	}
	if !signed {
		return nil, errGrantSig
	}
	var g grant
	if err := json.Unmarshal(raw, &g); err != nil {
		return nil, fmt.Errorf("the grant cannot be read: %v", err)
	}
	if g.V != 1 {
		return nil, errors.New("this grant is of a kind a newer Pung reads: update Pung")
	}
	if len(g.Account) < 8 || len(g.Account) > 64 || g.Serial < 1 || len(g.Deployments) > maxRoster {
		return nil, errors.New("the grant is not a whole one")
	}
	for i, d := range g.Deployments {
		g.Deployments[i] = strings.ToLower(strings.TrimSpace(d))
		if !validFingerprint(g.Deployments[i]) {
			return nil, errors.New("the grant names a deployment without a fingerprint")
		}
	}
	return &g, nil
}

// ---- the roster ---------------------------------------------------------------------

// peer: one of the player's deployments, as the roster names it.
type peer struct {
	ID    string   `json:"id"`              // its certificate's fingerprint
	Name  string   `json:"name"`            // as its player knows it
	Kind  string   `json:"kind"`            // "push" | "mac" | "pc" | "move"
	Addrs []string `json:"addrs,omitempty"` // where it answered on the home network when it was registered
	Port  int      `json:"port,omitempty"`  // its peer port (0: it accepts no connections, as a Mac's)
	// Ver grows with every change to the entry; of two versions of an entry
	// the higher is the one every deployment keeps. Gone: it was taken out
	// (the entry stays, so that an older one that still names it loses).
	Ver  int64 `json:"ver"`
	Gone bool  `json:"gone,omitempty"`
}

// listens: this peer can be called (a Mac's Pung cannot)
func (p peer) listens() bool { return p.Port > 0 }

// says: what an entry says, for telling two of the same version apart
func (p peer) says() string {
	return p.Kind + "\x00" + p.Name + "\x00" + strings.Join(p.Addrs, ",") + "\x00" + fmt.Sprint(p.Port)
}

// newer: entry a is kept over entry b of the same deployment. The higher
// version; of two of one version the one that is gone; of two alike the one
// that says more by an order that is the same on every deployment.
//
// Of two of one version that differ in kind, the one that names a kind is kept over "push": a Pung that did
// not know a kind (0.10.1 a Move, 0.10.0 a PC) filed it as a Push at the same version, and "push" sorted
// above "move" and "pc". With each deployment putting its own kind right (ownKindLocked), that made a loop:
// a new version, the old Pung's echo of it as a Push, a new version... 11,000 rounds in a morning on the
// owner's deployments (2026-12-06).
func newer(a, b peer) bool {
	switch {
	case a.Ver != b.Ver:
		return a.Ver > b.Ver
	case a.Gone != b.Gone:
		return a.Gone
	case a.Kind != b.Kind && (a.Kind == "push" || b.Kind == "push"):
		return b.Kind == "push"
	}
	return a.says() > b.says()
}

const (
	maxRoster  = 32 // deployments that synchronize with each other
	maxEntries = 96 // entries kept, those of deployments taken out included
)

// homeHost: a machine on the home network: a .local name, a name without a
// dot, a private or link-local address. A peer is looked for nowhere else:
// the roster cannot point a Pung at the internet.
var homeHost = func(host string) bool {
	host = strings.Trim(host, "[]")
	if host == "" || len(host) > 80 {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsPrivate() || ip.IsLinkLocalUnicast()
	}
	l := strings.ToLower(host)
	if strings.Trim(l, "abcdefghijklmnopqrstuvwxyz0123456789-.") != "" || l == "localhost" {
		return false
	}
	return strings.HasSuffix(l, ".local") || !strings.Contains(l, ".")
}

func validFingerprint(id string) bool {
	return len(id) == 64 && strings.Trim(id, "0123456789abcdef") == ""
}

// knownKinds: the kinds a roster's entry may say, and a deployment's name where it has none. Any other is a
// Push's: a Pung before 0.10.1 made a PC a Push, and one before the Move was a kind made a Move one; each
// deployment puts its own entry right (ownKindLocked), and the others take that.
// (a Pung older than a kind takes its entries for a Push's, in what it shows; the entry stays the deployment's own word)
var knownKinds = map[string]string{"push": "Push", "mac": "Mac", "pc": "PC", "move": "Move", "linux": "Linux", "ipad": "iPad", "android": "Android"}

// cleanPeer: a roster's entry, as far as Pung goes by it
func cleanPeer(p peer) (peer, error) {
	p.ID = strings.ToLower(strings.TrimSpace(p.ID))
	if !validFingerprint(p.ID) {
		return p, errors.New("a deployment is named by the fingerprint of its certificate")
	}
	if _, ok := knownKinds[p.Kind]; !ok {
		p.Kind = "push"
	}
	p.Name = strings.TrimSpace(p.Name)
	if r := []rune(p.Name); len(r) > 60 {
		p.Name = string(r[:60])
	}
	if p.Name == "" {
		p.Name = knownKinds[p.Kind]
	}
	var addrs []string
	for _, a := range p.Addrs {
		if a = strings.TrimSpace(a); homeHost(a) && len(addrs) < 8 {
			addrs = append(addrs, a)
		}
	}
	p.Addrs = addrs
	if p.Port < 1024 || p.Port > 65535 {
		p.Port, p.Addrs = 0, nil // it accepts no connections
	}
	if p.Ver < 1 {
		p.Ver = 1
	}
	return p, nil
}

// ---- the peers, as this Pung keeps them -----------------------------------------------

// peerSeen: what this Pung learned of a peer by talking to it
type peerSeen struct {
	Addrs []string  `json:"addrs,omitempty"` // where it said it answers, and where it called from
	Good  string    `json:"good,omitempty"`  // where it last answered
	Net   string    `json:"net,omitempty"`   // the network this machine was on then: the home network
	At    time.Time `json:"at"`              // when it was last heard
	// Told: where pung.live says it is now (peerstanding.go): it said so itself with its standing question.
	// What finds a peer that is somewhere else than at home, where this machine is too (the owner's Mac Air and
	// Move on one Wi-Fi abroad, 2026-12-13: each knew the other only by its address at home)
	Told []string `json:"told,omitempty"`
}

type peerSet struct {
	dir      string
	id       *peerIdentity
	port     int  // this Pung's peer port; 0: it accepts no connections
	homeOnly bool // a computer: called only where it is at home (peerapi.go, homeGate)
	// allowed: whether that account was let in by somebody at the machine
	// (peerclaim.go). A Yes pressed after the page gave up registered
	// nothing: the grant and the roster had never been taken, and the
	// other deployments' calls were refused as another account's. With
	// this, their grant is taken for an account let in here (review,
	// 2026-12-01).
	allowed func(account string) bool

	mu     sync.Mutex
	home   map[string]time.Time // the networks this machine is at home on (netid.go), and when each was last found so
	signed *signedGrant         // pung.live's grant as it was signed (nil: none)
	grant  *grant               // the same, read
	list   map[string]peer      // the roster, by fingerprint; this Pung's own entry among them
	seen   map[string]*peerSeen
	notify []func() // called when the roster or the grant changed
}

// loadPeerSet: this Pung's identity and the roster it holds. port 0: this
// Pung accepts no connections (a Mac's).
func loadPeerSet(dataDir string, port int) (*peerSet, error) {
	id, err := loadPeerIdentity(dataDir)
	if err != nil {
		return nil, err
	}
	ps := &peerSet{dir: filepath.Join(dataDir, "peer"), id: id, port: port, list: map[string]peer{}, seen: map[string]*peerSeen{}, home: map[string]time.Time{}}
	if raw, err := os.ReadFile(filepath.Join(ps.dir, "home.json")); err == nil {
		json.Unmarshal(raw, &ps.home) //nolint:errcheck
	}
	if raw, err := os.ReadFile(filepath.Join(ps.dir, "seen.json")); err == nil {
		json.Unmarshal(raw, &ps.seen) //nolint:errcheck
	}
	if raw, err := os.ReadFile(filepath.Join(ps.dir, "grant.json")); err == nil {
		var sg signedGrant
		if json.Unmarshal(raw, &sg) == nil {
			// (checked again: a key Pung no longer accepts takes its grants along)
			if g, err := readGrant(sg); err != nil {
				log.Printf("peers: the grant kept here is not used: %v", err)
			} else {
				ps.signed, ps.grant = &sg, g
			}
		}
	}
	if raw, err := os.ReadFile(filepath.Join(ps.dir, "roster.json")); err == nil {
		var list []peer
		if json.Unmarshal(raw, &list) == nil {
			for _, p := range list {
				if p, err := cleanPeer(p); err == nil {
					ps.list[p.ID] = p
				}
			}
			ps.ownKindLocked() // (said to the peers with the next exchange; kept with the next change)
		}
	}
	return ps, nil
}

// machineName: this machine as its player would name it
var machineName = func() string {
	n, _ := hostName()
	n = strings.TrimSuffix(n, ".local")
	if n == "" || n == "localhost" {
		n = here.Name
	}
	return n
}

// self: this Pung as a peer
func (ps *peerSet) self() peer {
	p := peer{ID: ps.id.Fingerprint, Name: machineName(), Kind: here.Kind}
	if ps.port > 0 {
		p.Port, p.Addrs = ps.port, selfAddrs()
		// a stand-in behind a published port (a container, in a test) says where
		// it is reached from outside: PUNG_PEER_SAYS=host:port
		if h, n, err := net.SplitHostPort(os.Getenv("PUNG_PEER_SAYS")); err == nil && homeHost(h) {
			if port, err := strconv.Atoi(n); err == nil && port > 1023 {
				p.Port, p.Addrs = port, []string{h}
			}
		}
	}
	// (as its player named it where they registered it)
	ps.mu.Lock()
	if q, ok := ps.list[p.ID]; ok && q.Name != "" {
		p.Name = q.Name
	}
	ps.mu.Unlock()
	return p
}

// withKind: the entry with another kind
func withKind(p peer, kind string) peer { p.Kind = kind; return p }

// ownKindLocked: this deployment's own entry says what it runs on. The entry is made where it is registered,
// from what pung.live's page knew of it, and passed on by Pungs that did not know every kind: a Move went round
// as a Push, and so did a PC (seen on the owner's deployments, 2026-12-06, and pung.live drew both as Pushes).
// The deployment itself knows, and says so with a new version of its entry, as a rename is said (nameSelf):
// every peer takes it with the next exchange.
func (ps *peerSet) ownKindLocked() bool {
	cur, ok := ps.list[ps.id.Fingerprint]
	if !ok || cur.Gone || cur.Kind == here.Kind {
		return false
	}
	if _, known := knownKinds[here.Kind]; !known {
		return false
	}
	was := cur.Kind
	cur.Kind = here.Kind
	cur.Ver++
	ps.list[cur.ID] = cur
	log.Printf("peers: this deployment's entry said it is a %s; it is a %s (a new version of it, for every peer)", was, here.Kind)
	return true
}

// nameSelf: the name the account gives this deployment (peerstanding.go). It
// goes into this deployment's own entry, with a new version, so every peer
// takes it with the next exchange, as a rename made on pung.live's page does.
func (ps *peerSet) nameSelf(name string) bool {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	cur, ok := ps.list[ps.id.Fingerprint]
	if !ok || cur.Gone {
		return false
	}
	q := cur
	q.Name = name
	q, err := cleanPeer(q)
	if err != nil || q.Name == cur.Name {
		return false
	}
	q.Ver = cur.Ver + 1
	ps.list[q.ID] = q
	ps.savedLocked()
	log.Printf("peers: this deployment is called %q in its account now (it was %q)", q.Name, cur.Name)
	return true
}

// called: what its player named this deployment (the account's name, by the
// roster); "" while it is in no account
func (ps *peerSet) called() string {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if q, ok := ps.list[ps.id.Fingerprint]; ok && !q.Gone && ps.inLocked() {
		return q.Name
	}
	return ""
}

// selfAddrs: where this Pung answers on the home network: its addresses in the range that holds the router (a cable
// and a Wi-Fi of one home are both in it). A computer has others that no peer reaches: WSL's and Docker's
// networks, a virtual machine's, an interface that got no address and gave itself one (169.254.x.x); the Push called
// a PC at 172.27.128.1 and a Mac at 169.254.95.132 and waited out both (2026-12-26). Where the router is not
// known, every home address is named, and one an interface gave itself only where there is no other.
var selfAddrs = homeSelfAddrs

func homeSelfAddrs() []string {
	var all, own, routed []string
	var ranges []*net.IPNet
	for _, id := range netIDs() {
		if n := rangeOf(id); n != nil {
			ranges = append(ranges, n)
		}
	}
	for _, a := range addresses() {
		if !homeHost(a) {
			continue
		}
		ip := net.ParseIP(a)
		all = append(all, a)
		if ip.IsPrivate() {
			own = append(own, a)
		}
		for _, n := range ranges {
			if n.Contains(ip) {
				routed = append(routed, a)
				break
			}
		}
	}
	switch {
	case len(routed) > 0:
		return routed
	case len(own) > 0:
		return own
	}
	return all
}

// keepSelf: this deployment's own entry says where it answers now. Nobody
// knows that better than itself: the router gave it another address, or a
// computer's Pung is called at home from this version on. The others hear
// of it as of any change. A computer away from home says nothing (where it
// is then is no place its peers reach it).
func (ps *peerSet) keepSelf() bool {
	if ps.homeOnly && !ps.atHome() {
		return false
	}
	me := ps.self()
	if me.Port > 0 && len(me.Addrs) == 0 {
		return false // (no network at the moment)
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	cur, ok := ps.list[me.ID]
	if !ok || cur.Gone || !ps.grant.names(me.ID) {
		return false
	}
	if cur.Port == me.Port && strings.Join(cur.Addrs, ",") == strings.Join(me.Addrs, ",") {
		return false
	}
	cur.Port, cur.Addrs, cur.Ver = me.Port, me.Addrs, cur.Ver+1
	ps.list[me.ID] = cur
	ps.savedLocked()
	return true
}

// onRoster: f is called (on a goroutine of its own) whenever the roster changed
func (ps *peerSet) onRoster(f func()) {
	ps.mu.Lock()
	ps.notify = append(ps.notify, f)
	ps.mu.Unlock()
}

// savedLocked: the roster is written, and whoever listens is told
func (ps *peerSet) savedLocked() {
	raw, _ := json.MarshalIndent(ps.entriesLocked(), "", " ")
	if err := writeWhole(filepath.Join(ps.dir, "roster.json"), raw, 0o644); err != nil {
		log.Printf("peers: the list of deployments is not kept: %v", err)
	}
	for id := range ps.seen {
		if p, ok := ps.list[id]; !ok || p.Gone || !ps.grant.names(id) {
			delete(ps.seen, id)
		}
	}
	for _, f := range ps.notify {
		go f()
	}
}

func (ps *peerSet) entriesLocked() []peer {
	out := make([]peer, 0, len(ps.list))
	for _, p := range ps.list {
		out = append(out, p)
	}
	sort.Slice(out, func(i, k int) bool { return out[i].ID < out[k].ID })
	return out
}

// entries: the whole roster as it is passed on: every entry, those of
// deployments taken out included
func (ps *peerSet) entries() []peer {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	return ps.entriesLocked()
}

// digest: the roster in one word (it changes when the roster does)
func (ps *peerSet) digest() string {
	h := sha256.New()
	for _, p := range ps.entries() {
		fmt.Fprintf(h, "%s\x00%d\x00%v\x00%s\n", p.ID, p.Ver, p.Gone, p.says())
	}
	ps.mu.Lock()
	if ps.grant != nil {
		fmt.Fprintf(h, "grant\x00%s\x00%d\n", ps.grant.Account, ps.grant.Serial)
	}
	ps.mu.Unlock()
	return hex.EncodeToString(h.Sum(nil))
}

// isLocked: the roster names this deployment and the grant does (a deployment
// is one of the player's when both say so)
func (ps *peerSet) isLocked(id string) bool {
	p, ok := ps.list[id]
	return ok && !p.Gone && ps.grant.names(id)
}

func (ps *peerSet) inLocked() bool { return ps.isLocked(ps.id.Fingerprint) }

// held: the grant as it was signed (nil: none), its account and serial
func (ps *peerSet) held() (*signedGrant, string, int64) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if ps.grant == nil {
		return nil, "", 0
	}
	sg := *ps.signed
	return &sg, ps.grant.Account, ps.grant.Serial
}

var errGrantOther = errors.New("that grant is another account's: a deployment joins an account on pung.live, signed in")

// takeGrant: a signed grant is taken, where it is newer than the one held.
//
// registered: it comes from pung.live's page, with the player signed in, to
// this deployment's own call: the way a deployment joins an account, or moves
// to another. From anywhere else (a peer, or one that would be one) only a
// newer grant of the account this deployment is already in is taken: it is
// pung.live's signature that is believed, so it does not matter who brings it.
func (ps *peerSet) takeGrant(sg signedGrant, registered bool) (bool, error) {
	g, err := readGrant(sg)
	if err != nil {
		return false, err
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	return ps.takeGrantLocked(sg, g, registered)
}

func (ps *peerSet) takeGrantLocked(sg signedGrant, g *grant, registered bool) (bool, error) {
	same := ps.grant != nil && ps.grant.Account == g.Account
	letIn := ps.grant == nil && ps.allowed != nil && ps.allowed(g.Account) && g.names(ps.id.Fingerprint)
	switch {
	case same && g.Serial <= ps.grant.Serial:
		return false, nil // (the one here is as new, or newer)
	case !same && !registered && !letIn:
		return false, errGrantOther
	case !same && !g.names(ps.id.Fingerprint):
		return false, errRosterNotMine
	}
	raw, _ := json.Marshal(sg)
	if err := writeWhole(filepath.Join(ps.dir, "grant.json"), raw, 0o644); err != nil {
		return false, err
	}
	was := ps.inLocked()
	ps.signed, ps.grant = &sg, g
	if was && !ps.inLocked() {
		log.Printf("peers: this deployment is no longer in its player's account (grant %d): it synchronizes with none", g.Serial)
	}
	ps.savedLocked()
	return true, nil
}

// registered: its player signed in on pung.live and added this deployment
// to their account - whether or not they have another. That is what the
// outer circle goes by (network.go, signedIn); the inner circle needs a
// second deployment to do anything, which is what active says.
func (ps *peerSet) registered() bool {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	return ps.inLocked()
}

// active: this deployment is registered with at least one other
func (ps *peerSet) active() bool {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if !ps.inLocked() {
		return false
	}
	for id := range ps.list {
		if id != ps.id.Fingerprint && ps.isLocked(id) {
			return true
		}
	}
	return false
}

// member: one of this player's other deployments, by its fingerprint
func (ps *peerSet) member(id string) bool {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	return id != ps.id.Fingerprint && ps.isLocked(id) && ps.inLocked()
}

// introduce: a deployment the grant names, and of which this one has no
// entry yet, says who it is itself (it was registered while this one was
// off). Only its own entry, only where there is none: an entry that says it
// was taken out stands.
func (ps *peerSet) introduce(p peer) bool {
	p, err := cleanPeer(p)
	if err != nil || p.Gone {
		return false
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if _, ok := ps.list[p.ID]; ok || !ps.grant.names(p.ID) || !ps.inLocked() {
		return false
	}
	if !ps.mergeLocked([]peer{p}) {
		return false
	}
	ps.savedLocked()
	return true
}

// entry: the roster's entry for a deployment, gone or not
func (ps *peerSet) entry(id string) (peer, bool) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	p, ok := ps.list[id]
	return p, ok
}

// peers: the other deployments, each with every address it may answer at:
// where it last answered first, then what it said of itself, then what the
// roster says.
func (ps *peerSet) peers() []peer {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if !ps.inLocked() {
		return nil
	}
	var out []peer
	for _, p := range ps.list {
		if p.ID == ps.id.Fingerprint || !ps.isLocked(p.ID) {
			continue
		}
		if p.listens() {
			var addrs []string
			add := func(a string) {
				for _, b := range addrs {
					if b == a {
						return
					}
				}
				if a != "" && homeHost(a) {
					addrs = append(addrs, a)
				}
			}
			if s := ps.seen[p.ID]; s != nil {
				add(s.Good)
				for _, a := range s.Told {
					add(a)
				}
				for _, a := range s.Addrs {
					add(a)
				}
			}
			for _, a := range p.Addrs {
				add(a)
			}
			p.Addrs = hereFirst(addrs)
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, k int) bool { return out[i].Name+out[i].ID < out[k].Name+out[k].ID })
	return out
}

// hereFirst: of a peer's addresses, those on a network this machine is on now come first (in their order), so
// that a call does not wait out an address of another network before the one that answers here
func hereFirst(addrs []string) []string {
	nets := sweepNets()
	on := func(a string) bool {
		ip := net.ParseIP(strings.Trim(a, "[]"))
		for _, n := range nets {
			if ip != nil && n.Contains(ip) {
				return true
			}
		}
		return false
	}
	out := make([]string, 0, len(addrs))
	for _, a := range addrs {
		if on(a) {
			out = append(out, a)
		}
	}
	for _, a := range addrs {
		if !on(a) {
			out = append(out, a)
		}
	}
	return out
}

// toldWhere: where pung.live says this player's other deployments are now (peerstanding.go). Kept beside what
// each said itself; only home addresses, only of deployments the roster holds. Whether anything changed.
func (ps *peerSet) toldWhere(where []peerWhere) bool {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	changed := false
	for _, w := range where {
		id := strings.ToLower(w.ID)
		if !ps.isLocked(id) || id == ps.id.Fingerprint {
			continue
		}
		var addrs []string
		for _, a := range w.Addrs {
			if a = strings.TrimSpace(a); homeHost(a) && len(addrs) < 8 {
				addrs = append(addrs, a)
			}
		}
		s := ps.seen[id]
		if s == nil {
			s = &peerSeen{}
			ps.seen[id] = s
		}
		if strings.Join(s.Told, ",") != strings.Join(addrs, ",") {
			s.Told, changed = addrs, true
		}
	}
	if changed {
		raw, _ := json.MarshalIndent(ps.seen, "", " ")
		writeFileAtomic(filepath.Join(ps.dir, "seen.json"), raw)
	}
	return changed
}

// answersHere: this deployment's peer port is open where it is now (a computer's only at home: homeGate)
func (ps *peerSet) answersHere() bool {
	return ps.port > 0 && (!ps.homeOnly || ps.atHome())
}

func (ps *peerSet) peer(id string) (peer, bool) {
	for _, p := range ps.peers() {
		if p.ID == id {
			return p, true
		}
	}
	return peer{}, false
}

// heard: a peer was talked to: where it answered (good) and where it says it
// answers. An address that changed (the router gave another) is found again
// this way without anyone registering anything anew.
func (ps *peerSet) heard(id, good string, addrs []string) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if !ps.isLocked(id) || id == ps.id.Fingerprint {
		return
	}
	s := ps.seen[id]
	if s == nil {
		s = &peerSeen{}
		ps.seen[id] = s
	}
	was := s.Good + "|" + s.Net + "|" + strings.Join(s.Addrs, ",")
	if good != "" && homeHost(good) {
		// where one of its player's deployments answers, this machine is at home - but not where a Move does: a
		// Move travels with its player, and a computer carried along with it would open its port in every
		// apartment and café the two shared (the owner's Mac Air and Move abroad, 2026-12-13)
		if ps.list[id].Kind != "move" {
			ps.learnHomeLocked()
		}
		s.Good = good
		if ip := net.ParseIP(good); ip != nil {
			for _, n := range sweepNets() {
				if n.Contains(ip) {
					s.Net = (&net.IPNet{IP: n.IP.Mask(n.Mask), Mask: n.Mask}).String()
				}
			}
		}
	}
	if addrs != nil {
		s.Addrs = nil
		for _, a := range addrs {
			if homeHost(a) && len(s.Addrs) < 8 {
				s.Addrs = append(s.Addrs, a)
			}
		}
	}
	stale := time.Since(s.At) > time.Minute
	s.At = time.Now().UTC()
	if was != s.Good+"|"+s.Net+"|"+strings.Join(s.Addrs, ",") || stale {
		raw, _ := json.MarshalIndent(ps.seen, "", " ")
		writeFileAtomic(filepath.Join(ps.dir, "seen.json"), raw)
	}
}

// ---- at home ------------------------------------------------------------------------------

const homesKept = 6

// learnHomeLocked: the network this machine is on now is one it is at home
// on. Said at two moments only: when its player registers it (they sit at
// it, on pung.live's page), and when one of their deployments answers it.
func (ps *peerSet) learnHomeLocked() {
	changed := false
	for _, id := range netIDs() {
		if t, ok := ps.home[id]; !ok || time.Since(t) > time.Hour {
			changed = true
		}
		ps.home[id] = time.Now().UTC()
	}
	if !changed {
		return
	}
	for len(ps.home) > homesKept { // (the one longest not seen goes)
		oldest := ""
		for id, t := range ps.home {
			if oldest == "" || t.Before(ps.home[oldest]) {
				oldest = id
			}
		}
		delete(ps.home, oldest)
	}
	raw, _ := json.MarshalIndent(ps.home, "", " ")
	writeFileAtomic(filepath.Join(ps.dir, "home.json"), raw)
}

// learnHome: the network this machine is on now is one it is at home on.
// The player is at it: they switched the network on from this deployment's
// own page, which is reached from their own network or the machine itself
// (netapi.go), exactly as registering on pung.live's page means they sit at
// it (learnHomeLocked).
func (ps *peerSet) learnHome() {
	ps.mu.Lock()
	ps.learnHomeLocked()
	notify := append([]func(){}, ps.notify...)
	ps.mu.Unlock()
	// whoever watches the port (homeGate) looks again now, rather than at
	// its next tick: the player has just asked for this
	for _, f := range notify {
		go f()
	}
}

// atHome: this machine is on a network it is at home on, right now
func (ps *peerSet) atHome() bool {
	now := netIDs()
	ps.mu.Lock()
	defer ps.mu.Unlock()
	for _, id := range now {
		if _, ok := ps.home[id]; ok {
			return true
		}
	}
	return false
}

// homeRanges: the address ranges of the home networks this machine is on now
func (ps *peerSet) homeRanges() []*net.IPNet {
	now := netIDs()
	ps.mu.Lock()
	defer ps.mu.Unlock()
	var out []*net.IPNet
	for _, id := range now {
		if _, ok := ps.home[id]; ok {
			if n := rangeOf(id); n != nil {
				out = append(out, n)
			}
		}
	}
	return out
}

// homeNet: the network a peer was last reached on (CIDR; "": never reached)
func (ps *peerSet) homeNet(id string) string {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if s := ps.seen[id]; s != nil {
		return s.Net
	}
	return ""
}

// lastHeard: when a peer was last talked to (zero: never)
func (ps *peerSet) lastHeard(id string) time.Time {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if s := ps.seen[id]; s != nil {
		return s.At
	}
	return time.Time{}
}

// ---- how the roster changes --------------------------------------------------------------

var errRosterNotMine = errors.New("this deployment is not among those named: a deployment is registered together with the others of its player's account")

// mergeLocked: entries heard elsewhere are held against the ones here, and
// of each deployment the newer entry is kept. It says whether anything changed.
func (ps *peerSet) mergeLocked(in []peer) bool {
	changed := false
	for _, q := range in {
		q, err := cleanPeer(q)
		if err != nil {
			continue
		}
		if q.ID == ps.id.Fingerprint {
			if _, known := knownKinds[here.Kind]; known {
				q.Kind = here.Kind // (what this deployment runs on is its own word: never taken from an echo of it)
			}
		}
		cur, ok := ps.list[q.ID]
		if ok && !newer(q, cur) {
			continue
		}
		if !ok {
			alive := 0
			for _, p := range ps.list {
				if !p.Gone {
					alive++
				}
			}
			if len(ps.list) >= maxEntries || (!q.Gone && alive >= maxRoster) {
				continue
			}
		}
		ps.list[q.ID] = q
		changed = true
	}
	if ps.ownKindLocked() {
		changed = true
	}
	return changed
}

// merge: the roster as a deployment this one knows holds it. Whoever calls
// has made sure of who that is (peersync.go): changes are taken from this
// player's deployments and from nobody else.
func (ps *peerSet) merge(in []peer) bool {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	was := ps.inLocked()
	if !ps.mergeLocked(in) {
		return false
	}
	if was && !ps.inLocked() {
		log.Printf("peers: this deployment was taken out of its player's list: it synchronizes with none")
	}
	ps.savedLocked()
	return true
}

// register: these deployments are one signed-in player's (pung.live's
// Deployments page): pung.live's grant, and who they are. This deployment
// must be among them, and the grant must name every one. Whoever is new is
// added, whoever was taken out before is back, and a name or an address that
// changed is taken; nobody is dropped by it (a browser does not always reach
// or know every deployment: who is in the account is the grant's to say).
func (ps *peerSet) register(in []peer, sg signedGrant) error {
	g, err := readGrant(sg)
	if err != nil {
		return err
	}
	if !g.names(ps.id.Fingerprint) {
		return errRosterNotMine
	}
	var list []peer
	mine := false
	for _, q := range in {
		q, err := cleanPeer(q)
		if err != nil {
			return err
		}
		if !g.names(q.ID) {
			return fmt.Errorf("pung.live's grant does not name %s", q.Name)
		}
		mine = mine || q.ID == ps.id.Fingerprint
		list = append(list, q)
	}
	if !mine {
		return errRosterNotMine
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if ps.grant != nil && ps.grant.Account == g.Account && g.Serial < ps.grant.Serial && !ps.grant.names(ps.id.Fingerprint) {
		return errors.New("this grant is an older one, and the newer no longer names this deployment: open pung.live's Deployments again")
	}
	changed, err := ps.takeGrantLocked(sg, g, true)
	if err != nil {
		return err
	}
	ps.learnHomeLocked() // (its player registers it from where it stands: that is home)
	for _, q := range list {
		if _, known := knownKinds[here.Kind]; known && q.ID == ps.id.Fingerprint {
			q.Kind = here.Kind // (its own kind is its own word, whatever the page knew)
		}
		cur, ok := ps.list[q.ID]
		switch {
		case !ok:
			q.Ver, q.Gone = 1, false
		case cur.Gone || cur.says() != withKind(q, cur.Kind).says():
			// (a page names a deployment's kind from what its account knew, which may be older than the
			// deployment's own word: an entry here keeps its kind, and a deployment's own is its own)
			q.Ver, q.Gone, q.Kind = cur.Ver+1, false, cur.Kind
		default:
			continue
		}
		ps.list[q.ID] = q
		changed = true
	}
	if ps.ownKindLocked() {
		changed = true
	}
	if changed {
		alive := 0
		for id := range ps.list {
			if ps.isLocked(id) {
				alive++
			}
		}
		log.Printf("peers: registered: %d deployment(s) of this player's", alive)
		ps.savedLocked()
	}
	return nil
}

// dismiss: a deployment is taken out (its player's word, on a page). Every
// other deployment hears of it and stops talking to it; so does the one
// taken out, the next time it asks.
func (ps *peerSet) dismiss(id string) bool {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	p, ok := ps.list[id]
	if !ok || p.Gone {
		return false
	}
	p.Ver, p.Gone = p.Ver+1, true
	ps.list[id] = p
	ps.savedLocked()
	return true
}

// leave: this deployment takes itself out (its player's word, on its own page)
func (ps *peerSet) leave() bool {
	if !ps.dismiss(ps.id.Fingerprint) {
		return false
	}
	log.Printf("peers: this deployment left its player's list")
	return true
}
