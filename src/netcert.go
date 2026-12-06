package main

// netcert.go: CERTIFIED - pung.live has looked at a thing in the network and
// signed its checksum.
//
// The network shows everything its members offer, which is what makes it a
// network and not a shop. But a player opening it for the first time should
// not meet a million unexamined things, so the finder's default filter is
// "certified by pung.live" and one press shows the rest (the owner,
// 2026-11-30: "we show the whole network artefacts in those categories - but
// have a default filter turned on for certified").
//
// A certification is NOT a flag in a database somewhere. It is pung.live's
// signature over the object's identity, which means:
//
//   - it travels. A member passes it on with everything else it gossips
//     (netindex.go), so a deployment shows the same mark, and the same
//     default filter, with pung.live unreachable. That is the only way the
//     filter can mean the same thing on a Push in a rehearsal room as it
//     does on pung.live.
//   - it cannot be forged by a member, however many members say it.
//   - it is about the BYTES, because an object's id is the SHA-256 of them
//     (netindex.go): a certified thing cannot be edited into something else
//     while keeping its mark.
//
// Two trust roots are deliberately kept in two different structures: a
// member's saying carries that member's certificate and membership
// (signedSay), a certification carries nothing but pung.live's signature
// (signedCert). Reading one as the other is the kind of mistake that ends
// with a stranger certifying their own work, so there is no code path that
// could: the context below is not the grant's and not a saying's.
//
// Nothing here says anything is GOOD. "Certified" means somebody at
// pung.live looked; what is not certified says exactly that, in its own
// words, and is never dressed up (network.js).

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// certContext stands before a certification's bytes in what is signed. It is
// neither grantContext nor netGrantContext nor a saying's: one kind of
// signature can never be read as another.
const certContext = "pung-cert-v1\n"

// certsKept: how many certifications a deployment keeps. The certified set is
// curated, so it is small by nature; this is the bound that keeps a
// misbehaving member from filling a disk with them.
const certsKept = 20000

var (
	errCertSig  = errors.New("this is not signed by pung.live")
	errCertRead = errors.New("that certification cannot be read")
)

// netCert: pung.live's word that it has looked at one object.
type netCert struct {
	V      int       `json:"v"`
	Kind   string    `json:"kind"`   // module | stack | preset | factory
	Object string    `json:"object"` // its id: the SHA-256 of its bytes, or a module's id
	At     time.Time `json:"at"`
	Why    string    `json:"why,omitempty"` // a word from the registry, where it gave one
}

// signedCert: a certification as it travels.
type signedCert struct {
	Cert string `json:"cert"` // the certification's bytes, base64 (what was signed)
	Sig  string `json:"sig"`  // Ed25519, by pung.live's registration key
}

func (c netCert) key() string { return c.Kind + "/" + c.Object }

// readCert: a certification, checked and read. It is pung.live's signature or
// it is nothing: no member, no quorum of members and no local setting can
// take its place.
func readCert(sc signedCert, now time.Time) (*netCert, error) {
	raw, err := base64.StdEncoding.DecodeString(sc.Cert)
	if err != nil || len(raw) == 0 || len(raw) > 4<<10 {
		return nil, errCertRead
	}
	sig, err := base64.StdEncoding.DecodeString(sc.Sig)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return nil, errCertSig
	}
	msg := append([]byte(certContext), raw...)
	ok := false
	for _, k := range grantSigners() {
		if ed25519.Verify(k, msg, sig) {
			ok = true
			break
		}
	}
	if !ok {
		return nil, errCertSig
	}
	var c netCert
	if json.Unmarshal(raw, &c) != nil || c.V != 1 {
		return nil, errCertRead
	}
	c.Kind, c.Object = strings.TrimSpace(c.Kind), strings.TrimSpace(c.Object)
	if !certKind(c.Kind) || c.Object == "" || len(c.Object) > 128 {
		return nil, errCertRead
	}
	// a certification from the future is a clock that is wrong somewhere, and
	// the safe reading of "I cannot tell when this was made" is to keep it:
	// what it says is not time-dependent. One too far ahead is refused all
	// the same, so that a wrong clock cannot order the set for ever.
	if !c.At.IsZero() && c.At.After(now.Add(48*time.Hour)) {
		return nil, errCertRead
	}
	c.Why = cleanCertWhy(c.Why)
	return &c, nil
}

// cleanCertWhy: the registry's own word about a certification, as a page may
// draw it: text, never control characters, and short (cleanNick's rule).
func cleanCertWhy(s string) string {
	s = strings.TrimSpace(s)
	out := make([]rune, 0, 60)
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			continue
		}
		out = append(out, r)
		if len(out) >= 60 {
			break
		}
	}
	return strings.TrimSpace(string(out))
}

func certKind(k string) bool {
	switch k {
	case "module", "stack", "preset", kindCollection, kindFactory:
		return true
	}
	return false
}

// ---- what a deployment keeps -------------------------------------------------

// certStore: the certifications this deployment has heard of, kept whole so
// that they can be passed on exactly as they arrived.
type certStore struct {
	mu    sync.Mutex
	path  string
	raw   map[string]signedCert // key -> as it travelled
	read  map[string]*netCert   // key -> as it was read
	order []string              // keys, oldest first
	seq   uint64                // grows with every change
	dirty bool                  // something to write
}

func newCertStore(dir string) *certStore {
	c := &certStore{path: filepath.Join(dir, "certs.json"), raw: map[string]signedCert{}, read: map[string]*netCert{}}
	if blob, err := os.ReadFile(c.path); err == nil {
		var doc struct {
			Certs []signedCert `json:"certs"`
		}
		if json.Unmarshal(blob, &doc) == nil {
			now := time.Now()
			for _, sc := range doc.Certs {
				// checked again at every start: a file somebody edited by hand
				// is not a certification
				if cert, err := readCert(sc, now); err == nil {
					c.putLocked(sc, cert)
				}
			}
		}
	}
	c.dirty = false // what was just read is what is on the disk
	return c
}

func (c *certStore) putLocked(sc signedCert, cert *netCert) bool {
	k := cert.key()
	if old := c.read[k]; old != nil && !cert.At.After(old.At) {
		return false // the one already here is as new or newer
	}
	if c.read[k] == nil {
		c.order = append(c.order, k)
		for len(c.order) > certsKept {
			gone := c.order[0]
			c.order = c.order[1:]
			delete(c.raw, gone)
			delete(c.read, gone)
		}
	}
	c.raw[k] = sc
	c.read[k] = cert
	c.seq++
	c.dirty = true
	return true
}

// learn: a certification that arrived (from pung.live's index, or from any
// member passing it on). It answers whether anything changed here.
//
// It does NOT write the file: certifications arrive in batches of up to
// saysPerCall, and writing the whole set once per certification made a batch
// of twenty thousand take a minute and a half (measured, 2026-11-30). The
// caller writes once when its batch is done (save, which does nothing when
// there is nothing to write). A certification learned and not yet written is
// heard again at the next round, so the worst a crash costs is that.
func (c *certStore) learn(sc signedCert) bool {
	cert, err := readCert(sc, time.Now())
	if err != nil {
		return false
	}
	c.mu.Lock()
	changed := c.putLocked(sc, cert)
	c.mu.Unlock()
	return changed
}

// of: the certification of one object, or nil
func (c *certStore) of(key string) *netCert {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.read[key]
}

// has: whether this object is certified
func (c *certStore) has(key string) bool { return c.of(key) != nil }

// all: what this deployment can pass on, newest first, at most n
func (c *certStore) all(n int) []signedCert {
	c.mu.Lock()
	defer c.mu.Unlock()
	keys := make([]string, 0, len(c.order))
	keys = append(keys, c.order...)
	sort.SliceStable(keys, func(i, j int) bool {
		a, b := c.read[keys[i]], c.read[keys[j]]
		if a == nil || b == nil {
			return b == nil
		}
		return a.At.After(b.At)
	})
	if n > 0 && len(keys) > n {
		keys = keys[:n]
	}
	out := make([]signedCert, 0, len(keys))
	for _, k := range keys {
		out = append(out, c.raw[k])
	}
	return out
}

func (c *certStore) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.read)
}

func (c *certStore) version() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.seq
}

// save: what is held, written once. Nothing to write, nothing written.
func (c *certStore) save() {
	c.mu.Lock()
	if !c.dirty {
		c.mu.Unlock()
		return
	}
	c.dirty = false
	doc := struct {
		Certs []signedCert `json:"certs"`
	}{}
	for _, k := range c.order {
		doc.Certs = append(doc.Certs, c.raw[k])
	}
	path := c.path
	c.mu.Unlock()
	blob, err := json.Marshal(doc)
	if err != nil {
		return
	}
	os.MkdirAll(filepath.Dir(path), 0o755) //nolint:errcheck
	writeWhole(path, blob, 0o600)          //nolint:errcheck
}
