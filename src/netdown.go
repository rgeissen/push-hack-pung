package main

// netdown.go: TAKEN DOWN - pung.live's signed word that a thing is not to be offered, as a Pung hears it and what
// it does about it.
//
// pung.live could take a thing out of its own pages' sight (the site: index/down.go) and no Pung heard of it: a
// copy kept for the thing's maker went on being offered and handed over, and a copy a player had taken stayed
// where it was whatever the reason. Now every Pung asks for those words by itself and acts on them.
//
// A word is one of two kinds, and says which in what is signed (the owner, 2026-12-15):
//
//   - WITHDRAWN ("" or "withdrawn"): the thing is no longer offered, by anybody. Whoever took a copy while it
//     was offered keeps it: they took it under the terms it was offered on, and a maker who could pull things out
//     of people's libraries at will would end the trust in anything that is free.
//   - RIGHTS ("rights"): it was never the sharer's to share. Nobody who took a copy ever had a right to it, so
//     the copies are taken back too - with care, because a platform that makes files vanish is not trusted either:
//     SET ASIDE, not deleted (out of the library and out of every list, kept for recallKept; a word that is lifted
//     brings them back by themselves); SAID to the player, with the reason; ONLY THE UNTOUCHED COPY (a sound the
//     player changed since is theirs, and stays); and on NOBODY'S WORD BUT PUNG.LIVE'S (the signature is checked
//     here, against the key built into Pung: no member, no index and no page can make one).
//
// The words are asked of pung.live's index (GET /v1/index/downs?since=), which hands them on as they were
// signed. It is only the carrier: a word is believed by its signature. A Pung that is not asked anything of the
// network (out of an account, or its player switched the network off) does not ask, and hears when it is back.
//
// What this cannot do, said plainly: a Pung that is off, or older than this, never hears; and what a player made
// OUT of a thing that came down (changed, saved again) is theirs and is not judged here.

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// downContext stands before a takedown's bytes in what is signed (the site: downContext, the same bytes): not a
// grant's, not a certification's, not a saying's.
const downContext = "pung-down-v1\n"

const (
	downRights = "rights"
	downsKept  = 20000               // words a Pung keeps (they are few by nature; this bounds the file)
	recallKept = 30 * 24 * time.Hour // how long a copy that was set aside is kept
)

// downsEvery: not asked for oftener than this (a variable: the tests do not wait)
var downsEvery = 3 * time.Minute

// netDown: pung.live's word about whether one object is offered (the site: netDown)
type netDown struct {
	V      int       `json:"v"`
	Kind   string    `json:"kind"`
	Object string    `json:"object"`
	At     time.Time `json:"at"`
	Down   bool      `json:"down"` // false: the word before is lifted
	Why    string    `json:"why"`
	Cause  string    `json:"cause,omitempty"`
}

func (d netDown) key() string { return d.Kind + "/" + d.Object }

// readDown: a word, checked and read. pung.live's signature, or nothing.
func readDown(sc signedCert, now time.Time) (*netDown, error) {
	raw, err := base64.StdEncoding.DecodeString(sc.Cert)
	if err != nil || len(raw) == 0 || len(raw) > 4<<10 {
		return nil, errCertRead
	}
	sig, err := base64.StdEncoding.DecodeString(sc.Sig)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return nil, errCertSig
	}
	msg := append([]byte(downContext), raw...)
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
	var d netDown
	if json.Unmarshal(raw, &d) != nil || d.V != 1 {
		return nil, errCertRead
	}
	d.Kind, d.Object = strings.TrimSpace(d.Kind), strings.ToLower(strings.TrimSpace(d.Object))
	// (a preset, a stack, a collection: what a Pung holds by its checksum. A word about anything else - an
	// instrument, a factory preset - is the pages' matter, and is not kept here.)
	if (d.Kind != "preset" && d.Kind != "stack" && d.Kind != kindCollection) || !validSHA(d.Object) {
		return nil, errCertRead
	}
	if d.At.IsZero() || d.At.After(now.Add(48*time.Hour)) {
		return nil, errCertRead
	}
	d.Why = cleanCertWhy(d.Why)
	return &d, nil
}

// downStore: the words this Pung has heard, the newest about each object, kept as they were signed
type downStore struct {
	mu    sync.Mutex
	path  string
	raw   map[string]signedCert
	read  map[string]*netDown
	last  time.Time // the newest word's time: asked on from here
	asked time.Time // when pung.live was last asked
	dirty bool
}

func newDownStore(dir string) *downStore {
	s := &downStore{path: filepath.Join(dir, "downs.json"), raw: map[string]signedCert{}, read: map[string]*netDown{}}
	if blob, err := os.ReadFile(s.path); err == nil {
		var doc struct {
			Downs []signedCert `json:"downs"`
		}
		if json.Unmarshal(blob, &doc) == nil {
			now := time.Now()
			for _, sc := range doc.Downs {
				// (checked again at every start: a file somebody edited is no word of pung.live's)
				if d, err := readDown(sc, now); err == nil {
					s.putLocked(sc, d)
				}
			}
		}
	}
	s.dirty = false
	return s
}

func (s *downStore) putLocked(sc signedCert, d *netDown) bool {
	k := d.key()
	if old := s.read[k]; old != nil && !d.At.After(old.At) {
		return false // (the word already here is as new or newer)
	}
	if s.read[k] == nil && len(s.read) >= downsKept {
		return false
	}
	s.raw[k], s.read[k] = sc, d
	if d.At.After(s.last) {
		s.last = d.At
	}
	s.dirty = true
	return true
}

// learn: a word that arrived. It answers the word as read where it changed what stands here.
func (s *downStore) learn(sc signedCert) *netDown {
	d, err := readDown(sc, time.Now())
	if err != nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.putLocked(sc, d) {
		return nil
	}
	return d
}

// standing: the newest word about one object, or nil
func (s *downStore) standing(kind, id string) *netDown {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.read[kind+"/"+id]
}

func (s *downStore) save() {
	s.mu.Lock()
	if !s.dirty {
		s.mu.Unlock()
		return
	}
	list := make([]signedCert, 0, len(s.raw))
	keys := make([]string, 0, len(s.raw))
	for k := range s.raw {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		list = append(list, s.raw[k])
	}
	s.dirty = false
	s.mu.Unlock()
	raw, _ := json.Marshal(map[string]any{"downs": list})
	os.MkdirAll(filepath.Dir(s.path), 0o755) //nolint:errcheck
	writeWhole(s.path, raw, 0o644)           //nolint:errcheck
}

// down: the takedown that stands about an object, or nil (none, or lifted)
func (n *network) down(kind, id string) *netDown {
	if n == nil || n.downs == nil {
		return nil
	}
	if d := n.downs.standing(kind, strings.ToLower(id)); d != nil && d.Down {
		return d
	}
	return nil
}

// downSays: why a thing that is taken down cannot be had, in words a page shows
func downSays(d *netDown) error {
	if d.Why != "" {
		return fmt.Errorf("pung.live took it down: %s", d.Why)
	}
	return errors.New("pung.live took it down")
}

// hearDowns: pung.live's words made since the last this Pung heard, taken in and acted on. Asked of the index,
// believed by their signature. An index from before this answers 404, which says nothing.
func (n *network) hearDowns(ctx context.Context) {
	s := n.downs
	if s == nil {
		return
	}
	s.mu.Lock()
	if time.Since(s.asked) < downsEvery {
		s.mu.Unlock()
		return
	}
	s.asked = time.Now()
	since := s.last
	s.mu.Unlock()
	client := &http.Client{Timeout: 20 * time.Second}
	var heard []*netDown
	for page := 0; page < 40; page++ {
		// (asked from a moment before the last word: words pressed together carry one time, and a page that
		// ended among them would lose the rest. What is here already is not taken twice.)
		q := ""
		if !since.IsZero() {
			q = "?since=" + url.QueryEscape(since.Add(-time.Second).UTC().Format(time.RFC3339Nano))
		}
		req, err := http.NewRequestWithContext(ctx, "GET", indexAddress()+"/v1/index/downs"+q, nil)
		if err != nil {
			return
		}
		req.Header.Set("User-Agent", "Pung/"+buildVersion)
		res, err := client.Do(req)
		if err != nil {
			break
		}
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
		res.Body.Close()
		var out struct {
			OK    bool         `json:"ok"`
			Downs []signedCert `json:"downs"`
			Last  time.Time    `json:"last"`
			More  bool         `json:"more"`
		}
		if res.StatusCode != 200 || json.Unmarshal(raw, &out) != nil || !out.OK {
			break
		}
		news := 0
		for _, sc := range out.Downs {
			if d := s.learn(sc); d != nil {
				heard = append(heard, d)
				news++
			}
		}
		if !out.More || out.Last.IsZero() || (news == 0 && !out.Last.After(since)) {
			break
		}
		since = out.Last
	}
	s.save()
	if len(heard) > 0 {
		for _, d := range heard {
			n.actOnDown(d)
		}
		n.scanLibrary() // (what is down is not offered: the offer is read again, and the index hears it)
		n.h.peersKick()
	}
	n.purgeRecalled()
}

// actOnDown: what one word means here. Down: the copy kept for the thing's maker is let go, whatever the cause;
// for rights, the copies in the library are set aside. Lifted: what was set aside comes back.
func (n *network) actOnDown(d *netDown) {
	if !d.Down {
		if back := n.restoreRecalled(d.Kind, d.Object); back > 0 {
			log.Printf("network: pung.live lifted its word about a %s: %d set aside came back", d.Kind, back)
		}
		return
	}
	dir := filepath.Join(n.heldDir(), d.Kind)
	held := os.Remove(filepath.Join(dir, d.Object+".json")) == nil
	os.Remove(filepath.Join(dir, d.Object+".about")) //nolint:errcheck
	aside := 0
	if d.Cause == downRights {
		aside = n.recall(d)
	}
	if held || aside > 0 {
		log.Printf("network: pung.live took a %s down (%s): no longer kept for its maker here%s", d.Kind, d.Why,
			map[bool]string{true: fmt.Sprintf(", and %d untouched cop%s set aside", aside, map[bool]string{true: "y", false: "ies"}[aside == 1]), false: ""}[aside > 0])
	}
}

// ---- set aside --------------------------------------------------------------------------------------------------

// recalledNote: what is kept beside a copy that was set aside
type recalledNote struct {
	Kind   string    `json:"kind"`
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	Module string    `json:"module,omitempty"`
	From   string    `json:"from,omitempty"` // where it was in the library ("": nothing to put back, a collection)
	File   string    `json:"file,omitempty"` // its file here, beside this note
	Why    string    `json:"why"`
	At     time.Time `json:"at"`  // when pung.live said so
	Set    time.Time `json:"set"` // when it was set aside here
}

func (n *network) recalledDir() string { return filepath.Join(n.h.dataDir, "network", "recalled") }

// recalledNotes: everything set aside here, newest first
func (n *network) recalledNotes() map[string]recalledNote {
	out := map[string]recalledNote{}
	ents, err := os.ReadDir(n.recalledDir())
	if err != nil {
		return out
	}
	for _, de := range ents {
		if !de.IsDir() {
			continue
		}
		var note recalledNote
		if raw, err := os.ReadFile(filepath.Join(n.recalledDir(), de.Name(), "note.json")); err == nil && json.Unmarshal(raw, &note) == nil {
			out[de.Name()] = note
		}
	}
	return out
}

// setAside: one file of the library out of it, kept with a note of where it was and why
func (n *network) setAside(d *netDown, path, name, module string) bool {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var dir string
	for i := 0; ; i++ {
		dir = filepath.Join(n.recalledDir(), fmt.Sprintf("%s-%s-%d", d.Kind, d.Object[:16], i))
		if _, err := os.Stat(dir); err != nil {
			break
		}
		if i > 500 {
			return false
		}
	}
	if os.MkdirAll(dir, 0o755) != nil {
		return false
	}
	file := filepath.Base(path)
	note, _ := json.MarshalIndent(recalledNote{Kind: d.Kind, ID: d.Object, Name: name, Module: module, From: path, File: file,
		Why: d.Why, At: d.At, Set: time.Now().UTC()}, "", " ")
	if writeWhole(filepath.Join(dir, file), raw, 0o644) != nil || writeWhole(filepath.Join(dir, "note.json"), note, 0o644) != nil {
		os.RemoveAll(dir) //nolint:errcheck
		return false
	}
	// out of the library: by the sound store where it is a sound (its lists and collections follow), else the file
	gone := false
	if d.Kind == "preset" && n.h.sounds != nil && n.h.sounds.store != nil && module != "" {
		if _, at, err := n.h.sounds.store.find(module, name); err == nil && at == path {
			gone = n.h.sounds.store.Delete(module, name) == nil
		}
	}
	if !gone && os.Remove(path) != nil {
		os.RemoveAll(dir) //nolint:errcheck
		return false
	}
	return true
}

// recall: the untouched copies of one object in this player's library, set aside. It answers how many.
func (n *network) recall(d *netDown) int {
	done := 0
	switch d.Kind {
	case "preset":
		root := n.h.soundsRoot()
		if root == "" {
			return 0
		}
		filepath.WalkDir(root, func(p string, de os.DirEntry, err error) error { //nolint:errcheck
			if err != nil || de.IsDir() || !strings.HasSuffix(p, ".json") || strings.HasPrefix(de.Name(), ".") {
				return nil
			}
			if fi, err := de.Info(); err != nil || fi.Size() > netItemMax {
				return nil
			}
			raw, err := readSound(p)
			if err != nil {
				return nil
			}
			var s struct {
				Name   string          `json:"name"`
				Module string          `json:"module"`
				State  json.RawMessage `json:"state"`
				Pung   *pungMeta       `json:"pung"`
			}
			if json.Unmarshal(raw, &s) != nil || s.Pung == nil || s.Pung.From == nil || s.Pung.From.Source != "network" || s.Pung.TakenID != d.Object {
				return nil
			}
			// (changed since it was taken: the player's own sound now, and theirs to keep)
			if s.Pung.TakenState != "" && s.Pung.TakenState != stateHash(stateFromFile(s.State)) {
				return nil
			}
			module := s.Module
			if module == "" {
				module = filepath.Base(filepath.Dir(p))
			}
			if n.setAside(d, p, s.Name, module) {
				done++
			}
			return nil
		})
	case "stack":
		for _, dir := range []string{filepath.Join(n.h.dataDir, "stacks"), filepath.Join(n.h.dataDir, rackStackDir)} {
			ents, _ := os.ReadDir(dir)
			for _, de := range ents {
				if de.IsDir() || !strings.HasSuffix(de.Name(), ".json") {
					continue
				}
				p := filepath.Join(dir, de.Name())
				raw, err := os.ReadFile(p)
				if err != nil {
					continue
				}
				var doc struct {
					Name     string `json:"name"`
					FromNet  string `json:"from_network"`
					TakenSum string `json:"taken_sum"`
				}
				mine := json.Unmarshal(raw, &doc) == nil && doc.FromNet == d.Object &&
					(doc.TakenSum == "" || doc.TakenSum == stackContentSum(raw))
				// (a whole project's stack is kept as it came, with no mark in it: known by the file it became)
				if !mine {
					n.takenMap()
					n.adMu.Lock()
					t, ok := n.taken["stack/"+d.Object]
					n.adMu.Unlock()
					mine = ok && t.Path == p && t.still()
					if mine && doc.Name == "" {
						doc.Name = t.Name
					}
				}
				if !mine {
					continue
				}
				if doc.Name == "" {
					doc.Name = strings.TrimSuffix(de.Name(), ".json")
				}
				if n.setAside(d, p, doc.Name, "") {
					done++
				}
			}
		}
	case kindCollection:
		// the grouping the player took: gone from their collections (its presets are things of their own, each
		// with a word of its own where it has one). Nothing of it is a file to put back: noted, so it is said.
		if col, ok := n.takenCollection(d.Object); ok && n.h.colls != nil {
			if n.h.colls.remove(col.ID) == nil {
				dir := filepath.Join(n.recalledDir(), fmt.Sprintf("%s-%s-0", d.Kind, d.Object[:16]))
				os.MkdirAll(dir, 0o755) //nolint:errcheck
				note, _ := json.MarshalIndent(recalledNote{Kind: d.Kind, ID: d.Object, Name: col.Name, Why: d.Why, At: d.At, Set: time.Now().UTC()}, "", " ")
				writeWhole(filepath.Join(dir, "note.json"), note, 0o644) //nolint:errcheck
				done++
			}
		}
		os.Remove(n.collectionDocPath(d.Object)) //nolint:errcheck
	}
	return done
}

// restoreRecalled: pung.live lifted its word: what was set aside of that object is in the library again, where
// it was (under another name where that one is taken meanwhile). It answers how many came back.
func (n *network) restoreRecalled(kind, id string) int {
	back := 0
	for name, note := range n.recalledNotes() {
		if note.Kind != kind || note.ID != id {
			continue
		}
		dir := filepath.Join(n.recalledDir(), name)
		if note.From != "" && note.File != "" {
			raw, err := os.ReadFile(filepath.Join(dir, note.File))
			if err != nil {
				continue
			}
			at := note.From
			if _, err := os.Stat(at); err == nil { // (something else has that name now)
				at = filepath.Join(filepath.Dir(at), freeName(filepath.Dir(at), strings.TrimSuffix(filepath.Base(at), ".json"))+".json")
			}
			if os.MkdirAll(filepath.Dir(at), 0o755) != nil || writeWhole(at, raw, 0o644) != nil {
				continue
			}
			back++
		}
		os.RemoveAll(dir) //nolint:errcheck
	}
	return back
}

// purgeRecalled: what was set aside longer ago than recallKept is gone for good
func (n *network) purgeRecalled() {
	for name, note := range n.recalledNotes() {
		if !note.Set.IsZero() && time.Since(note.Set) > recallKept {
			os.RemoveAll(filepath.Join(n.recalledDir(), name)) //nolint:errcheck
		}
	}
}

// recalledList: what pung.live's word did here, for the player to read: the copies that were set aside (and until
// when they are kept), and the things of their own that are no longer offered
func (n *network) recalledList() map[string]any {
	aside := []map[string]any{}
	for _, note := range n.recalledNotes() {
		aside = append(aside, map[string]any{"kind": note.Kind, "name": note.Name, "module": note.Module, "why": note.Why,
			"at": note.At, "set": note.Set, "until": note.Set.Add(recallKept)})
	}
	sort.Slice(aside, func(i, j int) bool { return aside[i]["set"].(time.Time).After(aside[j]["set"].(time.Time)) })
	own := []map[string]any{}
	n.libMu.Lock()
	ix := n.lib
	n.libMu.Unlock()
	if ix != nil {
		for _, it := range ix.Down {
			e := map[string]any{"kind": it.Kind, "name": it.Name, "module": it.Module}
			if d := n.down(it.Kind, it.ID); d != nil {
				e["why"], e["at"] = d.Why, d.At
			}
			own = append(own, e)
		}
	}
	return map[string]any{"ok": true, "set_aside": aside, "not_offered": own, "kept_days": int(recallKept / (24 * time.Hour))}
}
