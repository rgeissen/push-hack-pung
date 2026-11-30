package main

// netindex.go: what the network holds, as every member can see it, and what
// the players think of it (docs/OPEN-NETWORK.md; network.go has the whole).
//
// The outer circle has to be browsable, or sharing is a rumour. Two things
// make that possible without anyone reporting what they do:
//
//	a page      a member says what it offers: a signed list of its items
//	a rating    a player says what an object is worth to them: one account, one vote
//
// Both are SAYINGS: a small signed envelope that travels member to member
// (an epidemic, not a server). Each carries the certificate it was signed
// with and pung.live's membership for it, so a deployment that has never
// spoken to the maker can still check that it is a member's word and which
// account it belongs to. A deployment keeps what it has heard, bounded, and
// works out its own rankings from it. Two deployments may differ by what
// they have heard; neither is "the" answer, and nothing waits on pung.live.
//
// What is NOT here, on purpose: nothing counts installs, plays or anything
// a deployment does by itself. A ranking rests on what players chose to say
// (a rating) and on what members chose to offer (how many hold a thing).
// Making popularity out of behaviour would mean reporting behaviour.

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	netSayContext = "pung-net-say-v1\n"
	sayPage       = "page"
	sayRating     = "rating"
	sayFlag       = "flag"

	maxSays      = 4000 // sayings kept here
	maxPageItems = 200  // items one member's page may name
	sayLife      = 30 * 24 * time.Hour
	saysPerCall  = 200
	maxSayBytes  = 256 << 10
)

// netRating: what one player says an object is worth. Stars, and nothing
// written: a line of text from a stranger needs someone to answer for it,
// and a network of equals has nobody to. A flag is the other half of it.
type netRating struct {
	Object string `json:"object"`         // the object's id (an item's checksum, or "module:<id>")
	Kind   string `json:"kind"`           // stack | preset | module
	Stars  int    `json:"stars"`          // 1..5
	Name   string `json:"name,omitempty"` // what it was called where it was rated (for a browser that has not seen it)
}

// netFlag: what a player says should not be in the network
type netFlag struct {
	Object string `json:"object"`
	Kind   string `json:"kind"`
	Why    string `json:"why,omitempty"` // one of a few words, never free text
}

// netSay: one signed statement of a member's
type netSay struct {
	V       int              `json:"v"`
	Kind    string           `json:"kind"`
	By      string           `json:"by"`      // the member's fingerprint
	Account string           `json:"account"` // from its membership: one account, one vote
	Nick    string           `json:"nick,omitempty"`
	At      time.Time        `json:"at"`
	Page    []netLibraryItem `json:"page,omitempty"`
	Rating  *netRating       `json:"rating,omitempty"`
	Flag    *netFlag         `json:"flag,omitempty"`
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
	case sayPage:
		return "page/" + s.By
	case sayRating:
		return "rating/" + s.Account + "/" + s.Rating.Kind + "/" + s.Rating.Object
	case sayFlag:
		return "flag/" + s.Account + "/" + s.Flag.Kind + "/" + s.Flag.Object
	}
	return ""
}

// ---- saying it ------------------------------------------------------------

func (n *network) sign(say netSay) (*signedSay, error) {
	sg, g := n.heldGrant()
	if g == nil {
		return nil, errors.New("this deployment is not a member")
	}
	say.V, say.By, say.Account, say.Nick, say.At = 1, n.id.Fingerprint, g.Account, n.nick(), time.Now().UTC()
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
	g, err := readNetGrant(ss.Grant, now)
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
	var say netSay
	if json.Unmarshal(raw, &say) != nil {
		return nil, errors.New("that saying cannot be read")
	}
	if say.V != 1 || say.By != who || say.Account != g.Account {
		return nil, errors.New("the saying does not say who said it")
	}
	if say.At.After(now.Add(24*time.Hour)) || now.Sub(say.At) > sayLife {
		return nil, errors.New("the saying is not of this time")
	}
	say.Nick = cleanNick(say.Nick)
	switch say.Kind {
	case sayPage:
		if len(say.Page) > maxPageItems {
			say.Page = say.Page[:maxPageItems]
		}
		clean := say.Page[:0]
		for _, it := range say.Page {
			if !validSHA(it.ID) || (it.Kind != "stack" && it.Kind != "preset") || it.Size <= 0 || it.Size > netItemMax {
				continue
			}
			it.Name, it.By = cleanNick(it.Name), cleanNick(it.By)
			it.Module = cleanModuleID(it.Module)
			var mods []string
			for _, m := range it.Modules {
				if m = cleanModuleID(m); m != "" && len(mods) < 16 {
					mods = append(mods, m)
				}
			}
			it.Modules = mods
			clean = append(clean, it)
		}
		say.Page = clean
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
	case "stack", "preset":
		return validSHA(id)
	case "module":
		return cleanModuleID(id) == id && id != ""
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
	n    *network
	path string

	mu    sync.Mutex
	says  map[string]signedSay // key -> as it travelled (so it can be passed on whole)
	read  map[string]*netSay   // key -> as it was read
	order []string             // keys, oldest first
	dirty bool
	seq   uint64 // grows with every change: the page reads again when it moves
}

func newNetIndex(n *network) *netIndex {
	ix := &netIndex{n: n, path: filepath.Join(n.h.dataDir, "network", "index.json"),
		says: map[string]signedSay{}, read: map[string]*netSay{}}
	ix.load()
	return ix
}

func (ix *netIndex) load() {
	raw, err := os.ReadFile(ix.path)
	if err != nil {
		return
	}
	var list []signedSay
	if json.Unmarshal(raw, &list) != nil {
		return
	}
	now := time.Now()
	for _, ss := range list {
		ix.take(ss, now) //nolint:errcheck
	}
	ix.mu.Lock()
	ix.dirty = false
	ix.mu.Unlock()
}

func (ix *netIndex) save() {
	ix.mu.Lock()
	if !ix.dirty {
		ix.mu.Unlock()
		return
	}
	list := make([]signedSay, 0, len(ix.says))
	for _, k := range ix.order {
		if ss, ok := ix.says[k]; ok {
			list = append(list, ss)
		}
	}
	ix.dirty = false
	ix.mu.Unlock()
	raw, err := json.Marshal(list)
	if err != nil {
		return
	}
	writeWhole(ix.path, raw, 0o644) //nolint:errcheck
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
		ix.order = append(ix.order, k)
	}
	ix.says[k], ix.read[k] = ss, say
	ix.dirty = true
	ix.seq++
	// what is too old, and what is too much (the oldest first)
	for len(ix.order) > maxSays {
		drop := ix.order[0]
		ix.order = ix.order[1:]
		delete(ix.says, drop)
		delete(ix.read, drop)
	}
	return nil
}

// sweep: sayings older than their life go
func (ix *netIndex) sweep(now time.Time) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	keep := ix.order[:0]
	for _, k := range ix.order {
		if s := ix.read[k]; s != nil && now.Sub(s.At) <= sayLife {
			keep = append(keep, k)
			continue
		}
		delete(ix.says, k)
		delete(ix.read, k)
		ix.dirty = true
	}
	ix.order = append([]string{}, keep...)
}

// since: the sayings this deployment can pass on, newest first
func (ix *netIndex) since(after time.Time, max int) []signedSay {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	type row struct {
		at time.Time
		ss signedSay
	}
	var rows []row
	for k, s := range ix.read {
		if s.At.After(after) {
			rows = append(rows, row{s.At, ix.says[k]})
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].at.After(rows[j].at) })
	if max <= 0 || max > saysPerCall {
		max = saysPerCall
	}
	out := make([]signedSay, 0, max)
	for _, r := range rows {
		if len(out) >= max {
			break
		}
		out = append(out, r.ss)
	}
	return out
}

func (ix *netIndex) count() (pages, ratings, flags int) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	for _, s := range ix.read {
		switch s.Kind {
		case sayPage:
			pages++
		case sayRating:
			ratings++
		case sayFlag:
			flags++
		}
	}
	return
}

func (ix *netIndex) generation() uint64 {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	return ix.seq
}

// ---- what the browser shows -------------------------------------------------

// netObject: one thing in the network, as this deployment has heard of it
type netObject struct {
	ID      string    `json:"id"`
	Kind    string    `json:"kind"` // stack | preset | module
	Name    string    `json:"name"`
	Module  string    `json:"module,omitempty"`
	Modules []string  `json:"modules,omitempty"`
	Size    int64     `json:"size,omitempty"`
	By      string    `json:"by,omitempty"`     // who offers it, by their name in the network
	Makers  []string  `json:"makers,omitempty"` // every member that offers it
	Offers  int       `json:"offers"`           // how many members offer it
	Stars   float64   `json:"stars,omitempty"`  // what the players say (0: nobody has)
	Ratings int       `json:"ratings"`          //
	Mine    int       `json:"mine,omitempty"`   // what this player said (0: nothing)
	Flags   int       `json:"flags,omitempty"`  // how many said it should not be here
	Here    bool      `json:"here,omitempty"`   // it is in this deployment's own library
	Rank    float64   `json:"rank"`             // how it is ordered (see rank)
	Newest  time.Time `json:"newest,omitempty"` // when it was last offered or rated
}

// objects: everything this deployment has heard of, merged. Modules come
// from the pack (they are the registry's and need no page), stacks and
// presets from the members' pages.
func (n *network) objects() []netObject {
	ix := n.index
	ix.mu.Lock()
	says := make([]*netSay, 0, len(ix.read))
	for _, s := range ix.read {
		says = append(says, s)
	}
	ix.mu.Unlock()

	by := map[string]*netObject{}
	key := func(kind, id string) string { return kind + "/" + id }
	get := func(kind, id string) *netObject {
		k := key(kind, id)
		if o := by[k]; o != nil {
			return o
		}
		o := &netObject{ID: id, Kind: kind}
		by[k] = o
		return o
	}
	// what members offer
	for _, s := range says {
		if s.Kind != sayPage {
			continue
		}
		who := s.Nick
		if who == "" {
			who = s.By[:8]
		}
		for _, it := range s.Page {
			o := get(it.Kind, it.ID)
			if o.Name == "" {
				o.Name, o.Module, o.Modules, o.Size = it.Name, it.Module, it.Modules, it.Size
			}
			o.Offers++
			if len(o.Makers) < 8 {
				o.Makers = append(o.Makers, who)
			}
			if o.By == "" {
				o.By = who
			}
			if it.Made.After(o.Newest) {
				o.Newest = it.Made
			}
		}
	}
	// what this deployment itself offers (its own page is in the index too,
	// but its library may have moved on since it last said so)
	me := n.nick()
	if me == "" {
		me = n.id.Fingerprint[:8]
	}
	for _, kind := range []string{"stack", "preset"} {
		for _, it := range n.offer(kind).Items {
			o := get(kind, it.ID)
			if o.Name == "" {
				o.Name, o.Module, o.Modules, o.Size = it.Name, it.Module, it.Modules, it.Size
			}
			o.Here = true
			if o.By == "" {
				o.By = me
			}
		}
	}
	// the modules of the pack, which every member can install
	if n.h.mods != nil {
		inst := n.h.mods.installed()
		for _, e := range n.h.mods.catalogEntries() {
			o := get("module", e.ID)
			o.Name, o.Module = e.Name, e.ID
			o.Size = e.Size
			o.By = e.Author
			if _, ok := inst[e.ID]; ok {
				o.Here = true
			}
			if o.Name == "" {
				o.Name = e.ID
			}
		}
	}
	// what the players say of them
	mine := map[string]int{}
	for _, s := range says {
		switch s.Kind {
		case sayRating:
			o := get(s.Rating.Kind, s.Rating.Object)
			if o.Name == "" {
				o.Name = s.Rating.Name
			}
			o.Stars += float64(s.Rating.Stars)
			o.Ratings++
			if s.At.After(o.Newest) {
				o.Newest = s.At
			}
			if s.By == n.id.Fingerprint {
				mine[key(s.Rating.Kind, s.Rating.Object)] = s.Rating.Stars
			}
		case sayFlag:
			get(s.Flag.Kind, s.Flag.Object).Flags++
		}
	}
	out := make([]netObject, 0, len(by))
	for k, o := range by {
		if o.Ratings > 0 {
			o.Stars = o.Stars / float64(o.Ratings)
		}
		o.Mine = mine[k]
		o.Rank = rank(*o)
		out = append(out, *o)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Rank != out[j].Rank {
			return out[i].Rank > out[j].Rank
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// rank: how an object stands, from what players said and what members
// offer - and from nothing anybody did without saying so.
//
// The stars are pulled towards the middle while there are few of them (a
// Bayesian average with a prior of three at 3.5), so one five-star rating
// does not beat forty fours. What several members offer counts a little:
// it is the one honest sign of use, since a member chose to offer it.
// Flags count against it, hard.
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

// page: what this deployment offers, as a saying for the others
func (n *network) pageSay() (*signedSay, error) {
	if !n.shares().any() {
		return nil, errors.New("this deployment shares nothing")
	}
	var items []netLibraryItem
	for _, kind := range []string{"stack", "preset"} {
		for _, it := range n.offer(kind).Items {
			if len(items) >= maxPageItems {
				break
			}
			items = append(items, it)
		}
	}
	return n.sign(netSay{Kind: sayPage, Page: items})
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

// whoHas: the members that offer this item, newest word first
func (n *network) whoHas(kind, id string) []string {
	ix := n.index
	ix.mu.Lock()
	defer ix.mu.Unlock()
	var out []string
	for _, s := range ix.read {
		if s.Kind != sayPage {
			continue
		}
		for _, it := range s.Page {
			if it.Kind == kind && it.ID == id {
				out = append(out, s.By)
				break
			}
		}
	}
	return out
}

func (n *network) indexStatus() map[string]any {
	pages, ratings, flags := n.index.count()
	return map[string]any{"pages": pages, "ratings": ratings, "flags": flags, "gen": n.index.generation()}
}

var _ = fmt.Sprintf
