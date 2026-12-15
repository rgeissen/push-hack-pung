package main

// collnet.go: a collection on the open instrument network, the fourth kind of
// object beside instruments, stacks and presets (docs/OPEN-NETWORK.md).
//
// A collection the player shares (its "Share it on the network" switch,
// collections.go) is offered as one object: a short document that names its
// presets by their own ids on the network. It is offered only while the
// player shares presets, only if it is their own (one taken from the network
// is never offered on), and it lists only the presets this deployment itself
// offers - so never a factory sound (the player's firmware's), never a sample
// (those stay with their player), never a preset of an instrument whose files
// are its player's, never a preset that came from the network. A collection
// with none of those left is not offered at all.
//
// The document's id is the checksum of its bytes, as for any item, so a
// holder can hand over that collection and nothing else. Taking it takes each
// preset it names the way a single preset is taken (verified by its own id,
// put into the sound store, marked as taken), then makes a collection of the
// player's that names its maker and holds the presets under the names they
// landed as. Taken twice, nothing comes twice.
//
// A Pung from before collections never meets one: its digest names none, so
// it is never asked for them, and an answer that carries one is dropped by
// its cleanFound as a kind it does not know.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const kindCollection = "collection"

// collShare: a collection as it travels. Canonical: the same collection and
// the same presets make the same bytes, and so the same id.
type collShare struct {
	V       int               `json:"pung_collection_share"`
	Name    string            `json:"name"`
	Colour  string            `json:"colour,omitempty"`
	Presets []collSharePreset `json:"presets"`
}

type collSharePreset struct {
	Module string `json:"module"`
	Name   string `json:"name"`
	ID     string `json:"id"` // the preset's own id on the network: the checksum of its file
}

// offerable: a collection this player may put on the network
func (col collection) offerable() bool {
	return col.ID != collFavourites && col.Shared && !col.Deleted && col.By == ""
}

// scanCollections: the collections offered, each built from the presets this
// deployment offers (ix holds them already). Read whole at every scan: there
// are at most a few hundred, and a collection is a list of names.
func (n *network) scanCollections(ix *netLibIndex) *libDir {
	if n.h == nil || n.h.colls == nil || n.h.sounds == nil {
		return nil
	}
	offered := map[string]netItem{} // a preset's path -> what is offered of it
	for _, d := range ix.Dirs {
		if d.Kind == "preset" {
			for _, it := range d.Items {
				offered[it.path] = it
			}
		}
	}
	ld := &libDir{Kind: kindCollection, Dir: n.h.colls.dir, Read: time.Now()}
	if len(offered) == 0 {
		return ld
	}
	files := map[string]map[string]string{} // instrument -> a preset's name -> its file
	for _, col := range n.h.colls.all() {
		if !col.offerable() {
			continue
		}
		if it, ok := n.collectionItem(col, offered, files); ok {
			ld.Items = append(ld.Items, it)
		}
	}
	return ld
}

// collectionItem: one collection as the network is offered it, or nothing
// where none of its presets is offered here
func (n *network) collectionItem(col collection, offered map[string]netItem, files map[string]map[string]string) (netItem, bool) {
	store := n.h.sounds.store
	doc := collShare{V: 1, Name: col.Name, Colour: col.Colour}
	var mods, maker, tags, bys []string
	seenMod, seenID, seenTag, seenMaker := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, ci := range col.Items {
		if ci.Kind != "preset" || notModule(ci.Module) {
			continue // (a factory sound is its firmware's, a sample its player's)
		}
		names := files[ci.Module]
		if names == nil {
			names = map[string]string{}
			if dir, err := store.dir(ci.Module); err == nil {
				list, _ := store.List(ci.Module)
				for _, s := range list {
					names[s.Name] = filepath.Join(dir, s.File)
				}
			}
			files[ci.Module] = names
		}
		p, ok := offered[names[ci.Name]]
		if !ok || seenID[p.ID] {
			continue // not offered here: an emulator's, one that came from the network, one gone
		}
		seenID[p.ID] = true
		bys = append(bys, p.By)
		doc.Presets = append(doc.Presets, collSharePreset{Module: ci.Module, Name: ci.Name, ID: p.ID})
		if !seenMod[ci.Module] {
			seenMod[ci.Module] = true
			mods = append(mods, ci.Module)
		}
		for _, t := range p.Tags {
			if !seenMaker[t] {
				seenMaker[t] = true
				maker = append(maker, t)
			}
		}
		for _, t := range p.tags {
			if !seenTag[t] {
				seenTag[t] = true
				tags = append(tags, t)
			}
		}
		if len(doc.Presets) >= maxCollItems {
			break
		}
	}
	if len(doc.Presets) == 0 {
		return netItem{}, false
	}
	raw, err := json.Marshal(doc)
	if err != nil || len(raw) > netItemMax {
		return netItem{}, false
	}
	sum := sha256.Sum256(raw)
	path := n.h.colls.path(col.ID)
	made := time.Now().UTC()
	if fi, err := os.Stat(path); err == nil {
		made = fi.ModTime().UTC()
	}
	if len(mods) > 16 {
		mods = mods[:16] // (what a receiver keeps of an item's instruments: cleanFound)
	}
	// who made it: its presets' one maker where they have one (a bank brought
	// over for its maker: the seeder's banks are Lucy Blake's), else the player
	by := makerOfAll(bys)
	if by == "" {
		by = n.nick()
	}
	return netItem{netLibraryItem: netLibraryItem{ID: hex.EncodeToString(sum[:]), Kind: kindCollection,
		Name: cleanNick(col.Name), Module: mods[0], Modules: mods, Size: int64(len(raw)), Made: made,
		By: by, Tags: cleanTags(maker), Count: len(doc.Presets)}, path: path, tags: tags, raw: raw}, true
}

// collectionBytes: an offered collection's document, by its id, while the
// player still shares it (the offer index is a minute old at most; the switch
// may have gone off since)
func (n *network) collectionBytes(id string) ([]byte, netLibraryItem, error) {
	for _, it := range n.library().items(kindCollection) {
		if it.ID != id {
			continue
		}
		col, err := n.h.colls.read(strings.TrimSuffix(filepath.Base(it.path), ".json"))
		if err != nil || !col.offerable() {
			return nil, it.netLibraryItem, errors.New("it is no longer shared")
		}
		if sum := sha256.Sum256(it.raw); hex.EncodeToString(sum[:]) != id {
			return nil, it.netLibraryItem, errors.New("it has changed since it was offered")
		}
		return it.raw, it.netLibraryItem, nil
	}
	return nil, netLibraryItem{}, errors.New("no such item")
}

// readCollShare: a collection's document as a stranger sent it, and the
// instruments it names. Nothing in it is a path: a preset is named by its
// instrument, its name and its id, and each is checked again when it comes.
func readCollShare(raw []byte) (collShare, []string, error) {
	var doc collShare
	if json.Unmarshal(raw, &doc) != nil || doc.V != 1 {
		return doc, nil, errors.New("that is not a collection")
	}
	doc.Name = cleanCollName(doc.Name)
	if doc.Name == "" || len(doc.Presets) == 0 || len(doc.Presets) > maxCollItems {
		return doc, nil, errors.New("that is not a collection")
	}
	var mods []string
	seen := map[string]bool{}
	for i, p := range doc.Presets {
		p.ID = strings.ToLower(p.ID)
		if !validSHA(p.ID) || cleanModuleID(p.Module) != p.Module || notModule(p.Module) || strings.TrimSpace(p.Name) == "" {
			return doc, nil, errors.New("that is not a collection")
		}
		doc.Presets[i] = p
		if !seen[p.Module] {
			seen[p.Module] = true
			mods = append(mods, p.Module)
		}
	}
	return doc, mods, nil
}

// takeCollection: the player's press on a collection in the network. Its
// presets come in as single presets do; then it stands among the player's
// collections, named for its maker. What could not be had is named in
// missed, and the rest lands all the same. Pressed again, it completes the
// collection taken before - the same one, never a second - with what was
// missing (nettake.go: a holder's "later" cost Bank 3 23 presets of 125).
func (n *network) takeCollection(ctx context.Context, id string) (name string, missed []string, err error) {
	if !n.live() {
		return "", nil, errors.New("this deployment is not in the network")
	}
	if !n.shares().Presets {
		return "", nil, errors.New("share your presets and you can take others' collections (it is both ways or neither)")
	}
	if !validSHA(id) {
		return "", nil, errors.New("that is not an item")
	}
	if n.h.colls == nil || n.h.sounds == nil {
		return "", nil, errors.New("this deployment keeps no collections")
	}
	if d := n.down(kindCollection, id); d != nil {
		return "", nil, downSays(d)
	}
	job := jobOf(ctx)
	defer n.h.peersKick() // (whatever of it came is the player's other Pungs' at once: takeObject says why)
	prior, before := n.takenCollection(id)
	if before {
		n.update(job, func(j *takeJob) { j.Name = prior.Name })
		if n.collectionMissing(id) == 0 {
			if raw, _ := n.keptCollectionDoc(id); raw != nil {
				n.update(job, func(j *takeJob) { j.Total, j.Done = len(prior.Items), len(prior.Items) })
				return prior.Name, nil, nil // (all here: the same press again makes no copy)
			}
		}
	}
	// its document: kept from the first press, else from a member
	holders := n.whoHas(kindCollection, id)
	raw, by := n.keptCollectionDoc(id)
	if raw == nil {
		if !n.hasIncoming(kindCollection, id) {
			if _, err := n.fetchItem(ctx, kindCollection, id); err != nil { // (verified: the bytes are the id's)
				return "", nil, err
			}
		}
		defer n.dropCollectionIncoming(id)
		raw, err = os.ReadFile(filepath.Join(n.incomingDir(), kindCollection, id+".json"))
		if err != nil {
			return "", nil, errors.New("that is not here")
		}
		by = n.incomingBy(kindCollection, id)
	}
	doc, _, err := readCollShare(raw)
	if err != nil {
		return "", nil, err
	}
	n.keepCollectionDoc(id, raw, by)
	n.update(job, func(j *takeJob) {
		j.State, j.Total = "taking", len(doc.Presets)
		if j.Name == "" {
			j.Name = doc.Name
		}
	})

	var items []collItem
	var makers []string
	for _, p := range doc.Presets {
		if ctx.Err() != nil {
			missed = append(missed, p.Name)
			continue
		}
		landed, own, err := n.collectionPreset(ctx, p, holders)
		if err != nil {
			missed = append(missed, p.Name)
			n.update(job, func(j *takeJob) { j.Missed = append(j.Missed, p.Name) })
			continue
		}
		n.update(job, func(j *takeJob) { j.Done++ })
		it := collItem{Kind: "preset", Module: p.Module, Name: landed}
		if !own {
			it.From = p.ID
		}
		items = append(items, it)
		// who made each, as the network knows it: a collection whose presets
		// are all one maker's is that maker's (the seeder's banks are Lucy
		// Blake's, not the seeder's)
		maker := n.objectBy("preset", p.ID)
		if maker == "" {
			maker = n.heldBy("preset", p.ID)
		}
		makers = append(makers, maker)
	}
	if one := makerOfAll(makers); one != "" && len(makers) == len(doc.Presets) {
		by = one
	}
	if before {
		// the same collection, completed: what it lacks is added, what the
		// player did to it (a name, an order, a preset taken out) stays
		col, err := n.h.colls.edit(prior.ID, func(c *collection) error {
			have := map[string]bool{}
			for _, ci := range c.Items {
				have[ci.Module+"\x00"+ci.Name] = true
			}
			for _, it := range items {
				if !have[it.Module+"\x00"+it.Name] {
					c.Items = append(c.Items, it)
				}
			}
			if by != "" && by != "the network" && (looksLikeAFingerprint(c.By) || c.By == "the network") {
				c.By = by // (a holder's fingerprint stood for its maker before: nettake.go)
			}
			return nil
		})
		if err != nil {
			return "", missed, err
		}
		n.markTaken(kindCollection, id, n.h.colls.path(col.ID), col.Name)
		n.helloChanged()
		n.wake()
		return col.Name, missed, nil
	}
	if len(items) == 0 {
		return "", missed, errors.New("none of its presets could be had from the members within reach")
	}
	col, err := n.h.colls.adopt(doc.Name, doc.Colour, by, items)
	if err != nil {
		return "", missed, err
	}
	n.markTaken(kindCollection, id, n.h.colls.path(col.ID), col.Name)
	n.note(netTransfer{Way: "in", Kind: kindCollection, What: col.Name, Who: by, Size: int64(len(raw))})
	n.helloChanged()
	n.wake()
	return col.Name, missed, nil
}

// looksLikeAFingerprint: a name that is the start of a member's fingerprint
// (what stands for a member with no name of its own)
func looksLikeAFingerprint(s string) bool {
	if len(s) != 8 {
		return false
	}
	for _, r := range s {
		if !strings.ContainsRune("0123456789abcdef", r) {
			return false
		}
	}
	return true
}

// collectionPreset: one preset a collection names, here under the name it
// has here - taken before, the player's own already, or taken now
func (n *network) collectionPreset(ctx context.Context, p collSharePreset, holders []string) (name string, own bool, err error) {
	if n.excluded(p.Module) {
		return "", false, fmt.Errorf("%s needs files of its player's", p.Module)
	}
	if name, ok := n.ownPreset(p.Module, p.ID); ok {
		return name, true, nil // (the very same bytes, offered from this player's library)
	}
	if name, ok := n.presetHere(p); ok {
		return name, false, nil // (taken before: its copy is here, changed or not)
	}
	if !n.hasIncoming("preset", p.ID) {
		if _, err := n.fetchItemFrom(ctx, "preset", p.ID, holders); err != nil {
			return "", false, err
		}
	}
	name, err = n.adopt("preset", p.ID)
	return name, false, err
}

// ownPreset: the name a preset of this player's own goes by, where it is the
// very item asked for
func (n *network) ownPreset(module, id string) (string, bool) {
	for _, it := range n.library().items("preset") {
		if it.ID != id || it.Module != module {
			continue
		}
		list, _ := n.h.sounds.store.List(module)
		for _, s := range list {
			if s.File == filepath.Base(it.path) {
				return s.Name, true
			}
		}
	}
	return "", false
}

// incomingBy: who an item that came from the network was made by, as it was
// noted when it came (keepIncoming)
func (n *network) incomingBy(kind, id string) string {
	raw, err := os.ReadFile(filepath.Join(n.incomingDir(), kind, id+".about"))
	if err == nil {
		var it netLibraryItem
		if json.Unmarshal(raw, &it) == nil && it.By != "" && it.By != "?" {
			return it.By
		}
	}
	return "the network"
}

// dropCollectionIncoming: a collection's document is not kept once taken (or
// not): what it named is in the library now, or was never to be had
func (n *network) dropCollectionIncoming(id string) {
	os.Remove(filepath.Join(n.incomingDir(), kindCollection, id+".json"))  //nolint:errcheck
	os.Remove(filepath.Join(n.incomingDir(), kindCollection, id+".about")) //nolint:errcheck
}
