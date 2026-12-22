package main

// netindex.go: what this deployment knows of the network - who is in it and
// what they can answer, what the players have said about things, and the
// things it has actually been shown (docs/OPEN-NETWORK.md; network.go has
// the whole).
//
// The first shape of this gossiped a member's WHOLE library as one signed
// page. That cannot reach the size the network is meant for: a player with
// five thousand sounds could announce two hundred of them, every deployment
// held everything every member offered, and the index grew with the network
// rather than with the player's interest. Three things replace it:
//
//	a digest   a member says what it can answer: how many stacks and sounds,
//	           which instruments there are sounds for, and a root that moves
//	           when anything of its did. A few hundred bytes, whatever the
//	           library's size (netdigest.go).
//	a query    an object is found by ASKING the members whose digest says
//	           they can answer, not by having heard of it (netfind.go). So a
//	           deployment carries what its player looked for, not the world.
//	a saying   a player's word on an object - stars, or a flag. One account,
//	           one vote. It travels in the gossip and it travels attached to
//	           the items an answer carries, so a rating goes the same way the
//	           thing it is about goes.
//
// Everything here is bounded, and what is dropped first is what nobody has
// asked about. Two deployments differ by what they have been shown; neither
// is "the" answer, and nothing waits on pung.live.
//
// What is NOT here, on purpose: nothing counts installs, plays or anything
// a deployment does by itself. A ranking rests on what players chose to say
// and on how many members answered that they hold a thing. Making
// popularity out of behaviour would mean reporting behaviour.

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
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

const (
	netSayContext = "pung-net-say-v1\n"
	sayDigest     = "digest"
	sayRating     = "rating"
	sayFlag       = "flag"

	maxDigests = 512  // members whose digest is kept
	maxRatings = 5000 // what players said, kept here (the rest comes with the items)
	maxFlags   = 2000 //
	// perAccountSays: ratings, and flags, one account may hold here. One
	// account, one vote - and one account, one bounded voice: the cap above
	// is per kind and lets the oldest go, so a single member minting sayings
	// about a million objects would otherwise push every other player's out
	// of the index (found in review, 2026-11-30).
	perAccountSays    = 400
	maxDigestModules  = 256   // instruments one digest may name
	maxObjects        = 20000 // things this deployment has been shown, kept to show again
	sayLife           = 30 * 24 * time.Hour
	digestLife        = 7 * 24 * time.Hour // a digest says what is true now, or nothing
	saysPerCall       = 200
	saysTieMax        = 200             // sayings of one time a page carries beyond saysPerCall (since)
	netIndexSaveEvery = 2 * time.Second // the index is written at most this often (save)
	maxSayBytes       = 16 << 10
	saysPerItem       = 6 // ratings and flags an answer carries with one item
)

// netDigest: what a member can answer, in a few hundred bytes. It is what
// makes a query cheap: a deployment asks only the members whose digest says
// they have something of the kind, and for the instrument, that is wanted.
type netDigest struct {
	Stacks  int `json:"stacks"`
	Presets int `json:"presets"`
	// Collections: a Pung before collections reads none, and is never asked for one (whoCanAnswer)
	Collections int      `json:"collections,omitempty"`
	Factory     int      `json:"factory,omitempty"` // factory presets it can name (netfactory.go)
	Modules     []string `json:"modules,omitempty"` // the instruments there is something for
	More        int      `json:"more,omitempty"`    // instruments beyond the ones named
	Root        string   `json:"root,omitempty"`    // over its whole library: it moves when anything did
	Trim        bool     `json:"trim,omitempty"`    // it holds more than it offers
}

func (d *netDigest) has(kind string) bool {
	if d == nil {
		return false
	}
	switch kind {
	case "stack":
		return d.Stacks > 0
	case "preset":
		return d.Presets > 0
	case kindCollection:
		return d.Collections > 0
	}
	return d.Stacks > 0 || d.Presets > 0 || d.Collections > 0
}

// canAnswer: this digest may hold something for that instrument. A member
// whose instrument list was cut (More) is asked anyway: a maybe is cheap
// and a missed library is not.
func (d *netDigest) canAnswer(kind, module string) bool {
	if !d.has(kind) {
		return false
	}
	if module == "" {
		return true
	}
	for _, m := range d.Modules {
		if m == module {
			return true
		}
	}
	return d.More > 0
}

// netRating: what one player says an object is worth. Stars, and nothing
// written: a line of text from a stranger needs someone to answer for it,
// and a network of equals has nobody to. A flag is the other half of it.
type netRating struct {
	Object string `json:"object"`         // the object's id (an item's checksum, or a module's id)
	Kind   string `json:"kind"`           // stack | preset | module
	Stars  int    `json:"stars"`          // 1..5
	Name   string `json:"name,omitempty"` // what it was called where it was rated
}

// netFlag: what a player says should not be in the network
type netFlag struct {
	Object string `json:"object"`
	Kind   string `json:"kind"`
	Why    string `json:"why,omitempty"` // one of a few words, never free text
}

// netSay: one signed statement of a member's
type netSay struct {
	V       int        `json:"v"`
	Kind    string     `json:"kind"`
	By      string     `json:"by"`      // the member's fingerprint
	Account string     `json:"account"` // from its membership: one account, one vote
	Nick    string     `json:"nick,omitempty"`
	At      time.Time  `json:"at"`
	Digest  *netDigest `json:"digest,omitempty"`
	Rating  *netRating `json:"rating,omitempty"`
	Flag    *netFlag   `json:"flag,omitempty"`
}

// signedSay: a saying as it travels. The certificate and the membership go
// with it, so whoever receives it can check it without knowing the maker.
type signedSay struct {
	Say   string      `json:"say"` // the saying's bytes, base64 (what was signed)
	Sig   string      `json:"sig"`
	Cert  string      `json:"cert"`
	Grant signedGrant `json:"grant"`
}

// key: what this saying is about, for keeping one of a kind per member
func (s netSay) key() string {
	switch s.Kind {
	case sayDigest:
		return "digest/" + s.By
	case sayRating:
		return "rating/" + s.Account + "/" + s.Rating.Kind + "/" + s.Rating.Object
	case sayFlag:
		return "flag/" + s.Account + "/" + s.Flag.Kind + "/" + s.Flag.Object
	}
	return ""
}

// about: the object a saying speaks of ("" for a digest)
func (s netSay) about() string {
	switch s.Kind {
	case sayRating:
		return s.Rating.Kind + "/" + s.Rating.Object
	case sayFlag:
		return s.Flag.Kind + "/" + s.Flag.Object
	}
	return ""
}

func (s netSay) life() time.Duration {
	if s.Kind == sayDigest {
		return digestLife
	}
	return sayLife
}

// ---- saying it ------------------------------------------------------------

// sayTime: the time of a saying made here, always later than the last one
// made here. Pages of sayings are asked for by time (since), and a clock
// that gives one time to many sayings (Windows' wall clock moves in steps of
// up to 15.6 ms: 220 ratings in a loop shared a few) makes groups a page can
// be cut through.
var (
	sayTimeMu   sync.Mutex
	sayTimeLast time.Time
)

func sayTime() time.Time {
	sayTimeMu.Lock()
	defer sayTimeMu.Unlock()
	t := time.Now().UTC().Round(0)
	if !t.After(sayTimeLast) {
		t = sayTimeLast.Add(time.Microsecond)
	}
	sayTimeLast = t
	return t
}

func (n *network) sign(say netSay) (*signedSay, error) {
	sg, g := n.heldGrant()
	if g == nil {
		return nil, errors.New("this deployment is not a member")
	}
	say.V, say.By, say.Account, say.Nick, say.At = 1, n.id.Fingerprint, g.Account, n.nick(), sayTime()
	raw, err := json.Marshal(say)
	if err != nil {
		return nil, err
	}
	if len(raw) > maxSayBytes {
		return nil, errors.New("that is too much to say at once")
	}
	key, ok := n.id.cert.PrivateKey.(*ecdsa.PrivateKey)
	if !ok {
		return nil, errors.New("the identity's key is of another kind")
	}
	sum := sha256.Sum256(append([]byte(netSayContext), raw...))
	sig, err := ecdsa.SignASN1(rand.Reader, key, sum[:])
	if err != nil {
		return nil, err
	}
	return &signedSay{Say: base64.StdEncoding.EncodeToString(raw),
		Sig:   base64.StdEncoding.EncodeToString(sig),
		Cert:  certPEM(n.id.cert.Certificate[0]),
		Grant: sg}, nil
}

// readSay: a saying, checked through and through: pung.live's signature on
// the membership, the membership's fingerprint against the certificate, and
// the certificate's signature over the bytes.
func readSay(ss signedSay, now time.Time) (*netSay, error) {
	raw, err := base64.StdEncoding.DecodeString(ss.Say)
	if err != nil || len(raw) == 0 || len(raw) > maxSayBytes {
		return nil, errors.New("that saying cannot be read")
	}
	var say netSay
	if json.Unmarshal(raw, &say) != nil {
		return nil, errors.New("that saying cannot be read")
	}
	// the membership is judged at the time of the saying: was the member
	// in good standing when it spoke. Judged at now, a rating died with the
	// grant it was signed under (7 to 30 days) and the maker's own index
	// dropped it at the next start (review, 2026-12-01). The 30 days of
	// sayLife are the one clock on a saying, below.
	at := say.At
	if at.IsZero() || at.After(now) {
		at = now
	}
	g, err := readNetGrant(ss.Grant, at)
	if err != nil {
		return nil, err
	}
	who, err := verifySayProof(ss.Cert, raw, ss.Sig)
	if err != nil {
		return nil, err
	}
	if who != g.Member {
		return nil, errors.New("the saying is not the member's the membership names")
	}
	if say.V != 1 || say.By != who || say.Account != g.Account {
		return nil, errors.New("the saying does not say who said it")
	}
	if say.At.After(now.Add(24*time.Hour)) || now.Sub(say.At) > say.life() {
		return nil, errors.New("the saying is not of this time")
	}
	say.Nick = cleanNick(say.Nick)
	switch say.Kind {
	case sayDigest:
		if say.Digest == nil {
			return nil, errors.New("that is no digest")
		}
		d := say.Digest
		if d.Stacks < 0 || d.Presets < 0 || d.Collections < 0 || d.More < 0 {
			return nil, errors.New("that is no digest")
		}
		mods := make([]string, 0, len(d.Modules))
		for _, m := range d.Modules {
			if m = cleanModuleID(m); m != "" && len(mods) < maxDigestModules {
				mods = append(mods, m)
			}
		}
		d.Modules = mods
		if len(d.Root) > 32 {
			d.Root = d.Root[:32]
		}
	case sayRating:
		if say.Rating == nil || say.Rating.Stars < 1 || say.Rating.Stars > 5 || !validObject(say.Rating.Kind, say.Rating.Object) {
			return nil, errors.New("that is no rating")
		}
		say.Rating.Name = cleanNick(say.Rating.Name)
	case sayFlag:
		if say.Flag == nil || !validObject(say.Flag.Kind, say.Flag.Object) {
			return nil, errors.New("that is no flag")
		}
		say.Flag.Why = cleanWhy(say.Flag.Why)
	default:
		return nil, errors.New("a saying of a kind this Pung does not read")
	}
	return &say, nil
}

// validObject: what a rating or a flag may be about - an item by its
// checksum, or a module by its id
func validObject(kind, id string) bool {
	switch kind {
	case "stack", "preset", kindCollection:
		return validSHA(id)
	case "module":
		return cleanModuleID(id) == id && id != ""
	case kindFactory:
		_, _, _, ok := readFactoryID(id)
		return ok
	}
	return false
}

func cleanModuleID(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" || len(s) > 64 || strings.Trim(s, "abcdefghijklmnopqrstuvwxyz0123456789-_.") != "" {
		return ""
	}
	return s
}

// cleanWhy: a flag says which of a few things it is, never a sentence
func cleanWhy(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "broken":
		return "broken"
	case "wrong":
		return "wrong" // it is not what it says it is
	case "theirs":
		return "theirs" // somebody else's work, passed off
	}
	return ""
}

func certPEM(der []byte) string {
	return "-----BEGIN CERTIFICATE-----\n" + wrap64(base64.StdEncoding.EncodeToString(der)) + "-----END CERTIFICATE-----\n"
}

func wrap64(s string) string {
	var b strings.Builder
	for len(s) > 64 {
		b.WriteString(s[:64])
		b.WriteByte('\n')
		s = s[64:]
	}
	b.WriteString(s)
	b.WriteByte('\n')
	return b.String()
}

// verifySayProof: the certificate signed these bytes (the same shape as the
// directory's proof, with a context of its own)
func verifySayProof(certPEM string, body []byte, sig string) (string, error) {
	return verifyProof(netSayContext, certPEM, body, sig)
}

// ---- what is kept ----------------------------------------------------------

type netIndex struct {
	n     *network
	path  string
	opath string

	mu        sync.Mutex
	says      map[string]signedSay      // key -> as it travelled (so it can be passed on whole)
	read      map[string]*netSay        // key -> as it was read
	orders    map[string][]string       // kind -> keys, oldest first (each kind bounded on its own)
	byObj     map[string]map[string]any // object -> the keys of the sayings about it
	byAcct    map[string][]string       // kind/account -> its keys, oldest first (perAccountSays)
	dirty     bool
	savedAt   time.Time      // when the file was last written (save)
	saveTimer *time.Timer    // a write held back, to come (save)
	held      sync.WaitGroup // the held write's timer, from when it is set until its write is done (flush)
	seq       uint64         // grows with every change: the page reads again when it moves

	// what this deployment has been shown, kept so that it can be shown
	// again at once and offline. Bounded, oldest looked at first.
	objs     map[string]*netObject
	objOrder []string
	objDirty bool
}

func newNetIndex(n *network) *netIndex {
	ix := &netIndex{n: n,
		path: filepath.Join(n.h.dataDir, "network", "index.json"),
		// (seen-2: what was seen before netMinShare named offers of Pungs that are asked for nothing now)
		opath: filepath.Join(n.h.dataDir, "network", "seen-2.json"),
		says:  map[string]signedSay{}, read: map[string]*netSay{},
		orders: map[string][]string{}, byObj: map[string]map[string]any{},
		byAcct: map[string][]string{},
		objs:   map[string]*netObject{}}
	ix.load()
	return ix
}

func (ix *netIndex) load() {
	if raw, err := os.ReadFile(ix.path); err == nil {
		var list []signedSay
		if json.Unmarshal(raw, &list) == nil {
			now := time.Now()
			for _, ss := range list {
				ix.take(ss, now) //nolint:errcheck
			}
		}
	}
	if raw, err := os.ReadFile(ix.opath); err == nil {
		var list []netObject
		if json.Unmarshal(raw, &list) == nil {
			ix.mu.Lock()
			for i := range list {
				o := list[i]
				if o.ID == "" || o.Kind == "" {
					continue
				}
				k := o.Kind + "/" + o.ID
				if _, ok := ix.objs[k]; !ok {
					ix.objs[k] = &o
					ix.objOrder = append(ix.objOrder, k)
				}
			}
			ix.mu.Unlock()
		}
	}
	ix.mu.Lock()
	ix.dirty, ix.objDirty = false, false
	ix.mu.Unlock()
}

// save: the index to disk, at most once every two seconds. A member may
// post sayings 120 times a minute, and each post rewrote the whole file (up
// to 10 MB on a Push's flash) (review, 2026-12-01): a write that comes within
// two seconds of the last is held and done once, by a timer.
func (ix *netIndex) save() {
	ix.mu.Lock()
	if !ix.dirty && !ix.objDirty {
		ix.mu.Unlock()
		return
	}
	if since := time.Since(ix.savedAt); since < netIndexSaveEvery {
		if ix.saveTimer == nil {
			ix.held.Add(1)
			ix.saveTimer = time.AfterFunc(netIndexSaveEvery-since, func() {
				defer ix.held.Done()
				ix.mu.Lock()
				ix.saveTimer = nil
				ix.mu.Unlock()
				ix.save()
			})
		}
		ix.mu.Unlock()
		return
	}
	ix.savedAt = time.Now()
	var says []signedSay
	if ix.dirty {
		says = make([]signedSay, 0, len(ix.says))
		for _, keys := range ix.orders {
			for _, k := range keys {
				if ss, ok := ix.says[k]; ok {
					says = append(says, ss)
				}
			}
		}
	}
	var objs []netObject
	if ix.objDirty {
		objs = make([]netObject, 0, len(ix.objOrder))
		for _, k := range ix.objOrder {
			if o := ix.objs[k]; o != nil {
				objs = append(objs, *o)
			}
		}
	}
	ix.dirty, ix.objDirty = false, false
	ix.mu.Unlock()
	if says != nil {
		if raw, err := json.Marshal(says); err == nil {
			writeWhole(ix.path, raw, 0o644) //nolint:errcheck
		}
	}
	if objs != nil {
		if raw, err := json.Marshal(objs); err == nil {
			writeWhole(ix.opath, raw, 0o644) //nolint:errcheck
		}
	}
}

// flush: a write held back is done now, and one under way is waited for, when the network is waited for
// (network.wait, a test's cleanup): before, a held write landed up to two seconds later in a folder the test
// was removing ("directory not empty", TestAQueryForOneInstrumentAnswersFromItsFolder, 2026-12-05). A Pung
// going down does not call it: what it held back of the last two seconds is heard again from the network.
func (ix *netIndex) flush() {
	ix.mu.Lock()
	if ix.saveTimer != nil && ix.saveTimer.Stop() {
		ix.saveTimer = nil
		ix.held.Done()
	}
	ix.savedAt = time.Time{}
	ix.mu.Unlock()
	ix.held.Wait()
	ix.save()
}

// kept: how many of a kind of saying are kept at once
func kept(kind string) int {
	switch kind {
	case sayDigest:
		return maxDigests
	case sayRating:
		return maxRatings
	}
	return maxFlags
}

// take: one saying into the index, if it is new and holds up
func (ix *netIndex) take(ss signedSay, now time.Time) error {
	say, err := readSay(ss, now)
	if err != nil {
		return err
	}
	k := say.key()
	if k == "" {
		return errors.New("a saying about nothing")
	}
	ix.mu.Lock()
	defer ix.mu.Unlock()
	if old, ok := ix.read[k]; ok {
		if !say.At.After(old.At) {
			return nil // (the same or older: what is held says more)
		}
		// (the newer one takes its place, and keeps its place in the order)
	} else {
		ix.orders[say.Kind] = append(ix.orders[say.Kind], k)
	}
	_, replacing := ix.says[k]
	ix.says[k], ix.read[k] = ss, say
	if about := say.about(); about != "" {
		if ix.byObj[about] == nil {
			ix.byObj[about] = map[string]any{}
		}
		ix.byObj[about][k] = nil
	}
	ix.dirty = true
	ix.seq++
	// what is too much of this kind: the oldest heard of it goes
	for order := ix.orders[say.Kind]; len(order) > kept(say.Kind); order = ix.orders[say.Kind] {
		ix.dropLocked(order[0])
		ix.orders[say.Kind] = ix.orders[say.Kind][1:]
	}
	// and what is too much from one account: its own oldest goes, never
	// anybody else's (a digest is one per member already, by its key)
	if say.Kind != sayDigest && !replacing {
		ak := say.Kind + "/" + say.Account
		ix.byAcct[ak] = append(ix.byAcct[ak], k)
		for len(ix.byAcct[ak]) > perAccountSays {
			old := ix.byAcct[ak][0]
			ix.byAcct[ak] = ix.byAcct[ak][1:]
			if _, held := ix.read[old]; held {
				ix.dropLocked(old)
				ix.orders[say.Kind] = without(ix.orders[say.Kind], old)
			}
		}
	}
	return nil
}

// without: the order with one key taken out (an account's eviction, which
// is rare; the kind's own eviction takes from the front and needs nothing)
func without(order []string, k string) []string {
	for i, x := range order {
		if x == k {
			return append(order[:i:i], order[i+1:]...)
		}
	}
	return order
}

// dropLocked: one saying out of the index (its place in the order is the
// caller's to mend). Caller holds ix.mu.
func (ix *netIndex) dropLocked(k string) {
	if s := ix.read[k]; s != nil {
		if about := s.about(); about != "" {
			delete(ix.byObj[about], k)
			if len(ix.byObj[about]) == 0 {
				delete(ix.byObj, about)
			}
		}
	}
	delete(ix.says, k)
	delete(ix.read, k)
	ix.dirty = true
}

// sweep: sayings older than their life go, and so do the things nobody has
// looked at for a month
func (ix *netIndex) sweep(now time.Time) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	for kind, order := range ix.orders {
		keep := order[:0]
		for _, k := range order {
			if s := ix.read[k]; s != nil && now.Sub(s.At) <= s.life() {
				keep = append(keep, k)
				continue
			}
			ix.dropLocked(k)
		}
		ix.orders[kind] = append([]string{}, keep...)
	}
	keep := ix.objOrder[:0]
	for _, k := range ix.objOrder {
		if o := ix.objs[k]; o != nil && (o.Here || now.Sub(o.Seen) <= sayLife) {
			keep = append(keep, k)
			continue
		}
		delete(ix.objs, k)
		ix.objDirty = true
	}
	ix.objOrder = append([]string{}, keep...)
}

// since: the sayings this deployment can pass on, newest first
// since: the sayings said after `after` (and before `before`, where that is
// set), digests first and then newest first, at most max. The bound is what
// lets a member page backward through the 30 days (netloop.go, the cursor);
// digests first because a member without a digest is not asked for its
// library at all.
func (ix *netIndex) since(after, before time.Time, max int) []signedSay {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	type row struct {
		at     time.Time
		digest bool
		ss     signedSay
	}
	var rows []row
	for k, s := range ix.read {
		if s.At.After(after) && (before.IsZero() || s.At.Before(before)) {
			rows = append(rows, row{s.At, s.Kind == sayDigest, ix.says[k]})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].digest != rows[j].digest {
			return rows[i].digest
		}
		return rows[i].at.After(rows[j].at)
	})
	if max <= 0 || max > saysPerCall {
		max = saysPerCall
	}
	// A page is never cut through sayings of one time: the next page asks
	// for what is older than the oldest on this one (netloop.go), and those
	// past the cut would never come. The group goes on whole, up to a
	// bound (a member's own sayings each have a time of their own: sayTime;
	// a group this large is somebody's making).
	n := min(max, len(rows))
	for n < len(rows) && n < max+saysTieMax && !rows[n].digest && !rows[n-1].digest && rows[n].at.Equal(rows[n-1].at) {
		n++
	}
	out := make([]signedSay, 0, n)
	for _, r := range rows[:n] {
		out = append(out, r.ss)
	}
	return out
}

// saysAbout: the signed sayings this deployment holds about one object, so
// that they can travel with it when it is answered to somebody
func (ix *netIndex) saysAbout(object string, max int) []signedSay {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	var out []signedSay
	for k := range ix.byObj[object] {
		if ss, ok := ix.says[k]; ok {
			out = append(out, ss)
			if len(out) >= max {
				break
			}
		}
	}
	return out
}

func (ix *netIndex) count() (digests, ratings, flags int) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	return len(ix.orders[sayDigest]), len(ix.orders[sayRating]), len(ix.orders[sayFlag])
}

// generation: it moves whenever anything the finder draws has changed, so a
// page that is open redraws. A certification arriving counts: it changes
// what the default filter lets through (netcert.go).
func (ix *netIndex) generation() uint64 {
	ix.mu.Lock()
	seq := ix.seq
	ix.mu.Unlock()
	if ix.n != nil && ix.n.certs != nil {
		seq += ix.n.certs.version()
	}
	return seq
}

// digests: what every member says it can answer, by its fingerprint
func (ix *netIndex) digests() map[string]*netDigest {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	out := map[string]*netDigest{}
	for _, k := range ix.orders[sayDigest] {
		if s := ix.read[k]; s != nil && s.Digest != nil {
			out[s.By] = s.Digest
		}
	}
	return out
}

// ---- what has been seen ----------------------------------------------------

// netObject: one thing in the network, as this deployment has been shown it
type netObject struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"` // stack | preset | collection | module
	Name     string    `json:"name"`
	Module   string    `json:"module,omitempty"`
	Modules  []string  `json:"modules,omitempty"`
	Size     int64     `json:"size,omitempty"`
	By       string    `json:"by,omitempty"`         // who offered it, by their name in the network
	Credits  []credit  `json:"credits,omitempty"`    // an instrument: who made it, each in their roles (credits.go)
	Maker    []string  `json:"maker_tags,omitempty"` // what its maker tagged it (sndtags.go)
	Members  []string  `json:"members,omitempty"`    // the members that answered that they hold it
	Accounts []string  `json:"accounts,omitempty"`   // the accounts those members are in (a player's own deployments count once)
	Offers   int       `json:"offers"`               // how many PLAYERS hold it: one account, one offer
	Made     time.Time `json:"made,omitempty"`       // when its maker made it
	Seen     time.Time `json:"seen,omitempty"`       // when this deployment last heard of it
	Count    int       `json:"count,omitempty"`      // a collection: how many presets it holds

	// worked out when it is shown, never kept
	Tags    []string   `json:"tags,omitempty"` // every tag it has here, its maker's and this Pung's
	Why     []soundTag `json:"why,omitempty"`  // and where each came from (a thing's own page)
	Stars   float64    `json:"stars,omitempty"`
	Ratings int        `json:"ratings"`
	Mine    int        `json:"mine,omitempty"`
	Flags   int        `json:"flags,omitempty"`
	Here    bool       `json:"here,omitempty"`    // it is in this deployment's own library
	Missing int        `json:"missing,omitempty"` // a collection taken here partly: how many of its presets are not here (nettake.go)
	Rank    float64    `json:"rank"`

	// pung.live has looked at this one and signed it (netcert.go). A fact,
	// not a recommendation, and the finder's default filter.
	Certified   bool      `json:"certified,omitempty"`
	CertifiedAt time.Time `json:"certified_at,omitempty"`

	// the index has a clip of it, which a page plays (netclips.go; the index
	// says so in every answer that names it)
	Clip bool   `json:"clip,omitempty"`
	Wave string `json:"wave,omitempty"` // how the clip looks: its loudness over its length (clips.go, clipWave)
}

// markClips: what the index said it has a clip of, by kind/id, each with its
// waveform where the index has one
func (ix *netIndex) markClips(has map[string]string) {
	if len(has) == 0 {
		return
	}
	ix.mu.Lock()
	defer ix.mu.Unlock()
	for k, wave := range has {
		if o := ix.objs[k]; o != nil {
			o.Clip = true
			if wave != "" {
				o.Wave = wave
			}
		}
	}
}

// cleanWave: a waveform as a page may draw it: waveN characters 0-9a-z, or none
func cleanWave(w string) string {
	if len(w) != waveN {
		return ""
	}
	for i := 0; i < len(w); i++ {
		if c := w[i]; !(c >= '0' && c <= '9') && !(c >= 'a' && c <= 'z') {
			return ""
		}
	}
	return w
}

// remember: what a member answered, into the cache of things seen. Returns
// the objects as they now stand.
// remember: what a member offers, under its fingerprint and the account it
// is in. A player's own deployments keep their presets and stacks in step
// (peersync.go, ownFolders), so the same object stands on all of them; it
// is one object here, held by ONE player, however many of their machines
// answer (the owner, 2026-12-01: "same objects on different deployments
// are entering the outer circle only once").
func (ix *netIndex) remember(items []netLibraryItem, from, nick, account string, now time.Time) {
	if len(items) == 0 {
		return
	}
	ix.mu.Lock()
	defer ix.mu.Unlock()
	for _, it := range items {
		k := it.Kind + "/" + it.ID
		o := ix.objs[k]
		if o == nil {
			o = &netObject{ID: it.ID, Kind: it.Kind}
			ix.objs[k] = o
			ix.objOrder = append(ix.objOrder, k)
		}
		if it.Name != "" {
			o.Name = it.Name
		}
		if it.Module != "" {
			o.Module = it.Module
		}
		if len(it.Modules) > 0 {
			o.Modules = it.Modules
		}
		if it.Size > 0 {
			o.Size = it.Size
		}
		if it.Count > 0 {
			o.Count = it.Count
		}
		if len(it.Tags) > 0 {
			o.Maker = it.Tags
		}
		if it.Made.After(o.Made) {
			o.Made = it.Made
		}
		// who made it: the name the item carries, else the member that
		// offers it (its nick, or the start of its fingerprint). pung.live's
		// index is not a member and made nothing: an object it names without
		// a maker has none here ("maker unknown" on the page), where until
		// 2026-12-03 every preset of a player with no name of their own was
		// shown as made by pung.live.
		who := nick
		if who == "" && len(from) >= 8 && from != netIndexName {
			who = from[:8]
		}
		if it.By != "" {
			who = it.By
		}
		if o.By == netIndexName && who != netIndexName {
			o.By = "" // (what an earlier Pung wrote down for the index's answer)
		}
		if o.By == "" {
			o.By = who
		}
		known := false
		for _, m := range o.Members {
			if m == from {
				known = true
				break
			}
		}
		if !known && from != "" {
			if len(o.Members) < 16 {
				o.Members = append(o.Members, from)
			}
			acct := account
			if acct == "" {
				acct = from // (a member whose account is not known counts as itself)
			}
			seen := false
			for _, a := range o.Accounts {
				seen = seen || a == acct
			}
			if !seen && len(o.Accounts) < 16 {
				o.Accounts = append(o.Accounts, acct)
			}
			o.Offers = len(o.Accounts)
		}
		o.Seen = now
		ix.objDirty = true
		ix.seq++ // (the page reads again when this moves)
	}
	// the things looked at longest ago go first: one sort, the excess
	// dropped at once (review, 2026-12-01: a sort of 20,000 per item over
	// the cap, under the lock, stalled the page for seconds)
	if len(ix.objOrder) > maxObjects {
		sort.Slice(ix.objOrder, func(i, j int) bool {
			a, b := ix.objs[ix.objOrder[i]], ix.objs[ix.objOrder[j]]
			if a == nil || b == nil {
				return a == nil
			}
			return a.Seen.Before(b.Seen)
		})
		excess := len(ix.objOrder) - maxObjects
		for _, drop := range ix.objOrder[:excess] {
			delete(ix.objs, drop)
		}
		ix.objOrder = append([]string(nil), ix.objOrder[excess:]...)
	}
}

// seen: every object this deployment has been shown, with what the players
// said about it worked in. Modules are added by the caller: they come from
// the pack, which is complete here and needs no asking.
func (ix *netIndex) seen() []netObject {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	out := make([]netObject, 0, len(ix.objs))
	for _, o := range ix.objs {
		out = append(out, *o)
	}
	return out
}

// says: the ratings and flags held about an object - the average, how many,
// what this account said, and the flags
func (ix *netIndex) saysOf(object, myAccount string) (stars float64, n, mine, flags int) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	total := 0
	for k := range ix.byObj[object] {
		s := ix.read[k]
		if s == nil {
			continue
		}
		switch s.Kind {
		case sayRating:
			total += s.Rating.Stars
			n++
			if s.Account == myAccount && myAccount != "" {
				mine = s.Rating.Stars
			}
		case sayFlag:
			flags++
		}
	}
	if n > 0 {
		stars = float64(total) / float64(n)
	}
	return
}

// nameHeard: what an object was called where somebody rated it (for a thing
// that has been rated but never answered to this deployment)
func (ix *netIndex) ratedNames() map[string]netObject {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	out := map[string]netObject{}
	for _, k := range ix.orders[sayRating] {
		s := ix.read[k]
		if s == nil || s.Rating == nil {
			continue
		}
		key := s.Rating.Kind + "/" + s.Rating.Object
		if _, ok := out[key]; ok {
			continue
		}
		out[key] = netObject{ID: s.Rating.Object, Kind: s.Rating.Kind, Name: s.Rating.Name}
	}
	return out
}

// rank: how an object stands, from what players said and how many members
// answered that they hold it - and from nothing anybody did without saying.
//
// The stars are pulled towards the middle while there are few of them (a
// Bayesian average with a prior of three at 3.5), so one five-star rating
// does not beat forty fours. That several members hold a thing counts a
// little: it is the one honest sign of use, since a member chose to offer
// it. Flags count against it, hard.
func rank(o netObject) float64 {
	const prior, priorStars = 3.0, 3.5
	stars := (priorStars*prior + o.Stars*float64(o.Ratings)) / (prior + float64(o.Ratings))
	r := stars
	if o.Offers > 1 {
		r += 0.15 * float64(min(o.Offers, 8))
	}
	if o.Ratings > 0 {
		r += 0.05 * float64(min(o.Ratings, 20))
	}
	r -= 1.5 * float64(o.Flags)
	if o.Here {
		r -= 0.2 // (a browser is for what you have not got; it is a nudge, not a rule)
	}
	return r
}

// digestSay: what this deployment can answer, as a saying for the others
func (n *network) digestSay() (*signedSay, error) {
	return n.sign(netSay{Kind: sayDigest, Digest: n.myDigest()})
}

// myDigest: the counts, the instruments and the root of this deployment's
// own library. A deployment that shares nothing says so with zeroes: it is
// still a member, and it still browses.
func (n *network) myDigest() *netDigest {
	d := &netDigest{}
	if !n.shares().any() {
		d.Factory = len(n.factoryOffer()) // naming them is a switch of its own
		return d
	}
	ix := n.library()
	d.Stacks, d.Presets, d.Root, d.Trim = ix.Count["stack"], ix.Count["preset"], ix.Root, ix.Trim
	d.Collections = ix.Count[kindCollection]
	d.Factory = len(n.factoryOffer())
	mods := make([]string, 0, len(ix.Mods))
	for m := range ix.Mods {
		mods = append(mods, m)
	}
	// the instruments with the most to offer are named first, so that what
	// is cut off is the thinnest part of the library
	sort.Slice(mods, func(i, j int) bool {
		if ix.Mods[mods[i]] != ix.Mods[mods[j]] {
			return ix.Mods[mods[i]] > ix.Mods[mods[j]]
		}
		return mods[i] < mods[j]
	})
	if len(mods) > maxDigestModules {
		d.More = len(mods) - maxDigestModules
		mods = mods[:maxDigestModules]
	}
	sort.Strings(mods)
	d.Modules = mods
	return d
}

// rate: this player's word on an object, published to the network
func (n *network) rate(kind, object string, stars int, name string) error {
	if !validObject(kind, object) {
		return errors.New("that is not something to rate")
	}
	if stars < 1 || stars > 5 {
		return errors.New("one to five stars")
	}
	ss, err := n.sign(netSay{Kind: sayRating, Rating: &netRating{Object: object, Kind: kind, Stars: stars, Name: name}})
	if err != nil {
		return err
	}
	if err := n.index.take(*ss, time.Now()); err != nil {
		return err
	}
	n.index.save()
	n.wake()
	return nil
}

// flag: this player says an object should not be in the network
func (n *network) flagIt(kind, object, why string) error {
	if !validObject(kind, object) {
		return errors.New("that is not something to flag")
	}
	ss, err := n.sign(netSay{Kind: sayFlag, Flag: &netFlag{Object: object, Kind: kind, Why: cleanWhy(why)}})
	if err != nil {
		return err
	}
	if err := n.index.take(*ss, time.Now()); err != nil {
		return err
	}
	n.index.save()
	n.wake()
	return nil
}

// whoHas: the members that answered that they hold this item
func (n *network) whoHas(kind, id string) []string {
	ix := n.index
	ix.mu.Lock()
	defer ix.mu.Unlock()
	if o := ix.objs[kind+"/"+id]; o != nil {
		return append([]string(nil), o.Members...)
	}
	return nil
}

func (n *network) indexStatus() map[string]any {
	digests, ratings, flags := n.index.count()
	n.index.mu.Lock()
	seen := len(n.index.objs)
	n.index.mu.Unlock()
	return map[string]any{"members": digests, "ratings": ratings, "flags": flags,
		"seen": seen, "certified": n.certs.count(), "gen": n.index.generation()}
}

// presetByName: the maker of the preset of this instrument and name the network has shown this Pung, and its id -
// counting only objects with a maker who is not this player (their own copies on the network have none, or theirs:
// "Rain Call" is on it twice, once as a duplicate the player's older Pungs offered). "" where no such object, or
// where two makers answer to the name: a name is no proof, and two are no answer. For a copy taken before a copy
// kept its object's id (the library's "Made by": soundtags.go, madeOf)
func (n *network) presetByName(module, name string) (by, id string) {
	if n == nil || n.index == nil {
		return "", ""
	}
	me := n.nick()
	n.index.mu.Lock()
	defer n.index.mu.Unlock()
	for _, o := range n.index.objs {
		if o.Kind != "preset" || o.Module != module || !strings.EqualFold(o.Name, name) {
			continue
		}
		if o.By == "" || o.By == netIndexName || (me != "" && o.By == me) {
			continue
		}
		if by != "" && o.By != by {
			return "", ""
		}
		by, id = o.By, o.ID
	}
	return by, id
}

// objectClip: whether the network has a recording of an object (its index said so: markClips), and its waveform
func (n *network) objectClip(kind, id string) (string, bool) {
	if n == nil || n.index == nil {
		return "", false
	}
	n.index.mu.Lock()
	defer n.index.mu.Unlock()
	o := n.index.objs[kind+"/"+id]
	if o == nil || !o.Clip {
		return "", false
	}
	return o.Wave, true
}
