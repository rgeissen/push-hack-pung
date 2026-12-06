package main

// collections.go: the player's collections (the owner, 2026-12-06: "the user
// can group presets or samples into collections - this logical grouping must be
// visible everywhere (where applicable)"). As Ableton's: Favourites is the first
// of them, an item can be in several, each has a name and a colour.
//
// A collection holds anything of the player's: a preset of any instrument, a
// factory sound, a sample. One file each, <data>/collections/<id>.json, which
// travels between the player's own Pungs as their stacks do (peersync.go,
// ownFolders); the later edit wins there, by version. A collection deleted
// leaves its file as a mark ("deleted": true), so the deletion travels too:
// a peer never removes a file (peersync.go), and a removed file would come back.
//
// Favourites is the first collection and is kept where it always was: a
// preset's or a factory sound's in the instrument's index (sounds_store.go,
// ix.Favourites), so every place that stars a sound and every older Pung go on
// as before. It is shown and edited here as a collection like any other.
//
// The network (netlib.go) offers a collection the player shares as one object
// with its presets; its samples never leave the player's own Pungs.

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	collFavourites = "favourites" // the first collection's id: Favourites
	ownCollections = "collections"
	maxCollections = 200
	maxCollItems   = 2000
)

// collColours: the colours a collection may have, the Push's own names
var collColours = []string{"red", "orange", "yellow", "green", "cyan", "violet", "pink", "grey"}

// collItem: one thing in a collection
type collItem struct {
	Kind   string `json:"kind"`            // preset | factory | sample
	Module string `json:"module"`          // the instrument it is for
	Name   string `json:"name,omitempty"`  // a preset's name; a factory sound's as last heard; a sample's file name
	Bank   string `json:"bank,omitempty"`  // a factory sound's bank
	Index  int    `json:"index,omitempty"` // a factory sound's place in it
	Path   string `json:"path,omitempty"`  // a sample: its path in the instrument's folder
	Added  string `json:"added,omitempty"` // when it was put in
	From   string `json:"from,omitempty"`  // a preset taken with a collection from the network: its id there
}

// key: what makes two items the same thing
func (it collItem) key() string {
	switch it.Kind {
	case "factory":
		return fmt.Sprintf("factory|%s|%s|%d", it.Module, it.Bank, it.Index)
	case "sample":
		return "sample|" + it.Module + "|" + it.Path
	}
	return "preset|" + it.Module + "|" + it.Name
}

func (it collItem) valid() bool {
	if notModule(it.Module) {
		return false
	}
	switch it.Kind {
	case "preset":
		return strings.TrimSpace(it.Name) != ""
	case "factory":
		return it.Index >= 0
	case "sample":
		return validShareRel(it.Path)
	}
	return false
}

// collection: one of the player's collections
type collection struct {
	V       int        `json:"pung_collection"`
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Colour  string     `json:"colour"`
	Shared  bool       `json:"shared,omitempty"`  // offered on the network, its presets with it (netlib.go)
	By      string     `json:"by,omitempty"`      // taken from the network: its maker's nickname
	Deleted bool       `json:"deleted,omitempty"` // the player deleted it: the mark travels, the collection is gone
	Items   []collItem `json:"items"`
	Made    string     `json:"made,omitempty"`
}

// collStore: the collections of this deployment's player
type collStore struct {
	h   *Host
	dir string
	mu  sync.Mutex
}

func newCollStore(h *Host, dir string) *collStore { return &collStore{h: h, dir: dir} }

func validCollID(id string) bool {
	if id == "" || len(id) > 40 {
		return false
	}
	return strings.Trim(strings.ToLower(id), "abcdefghijklmnopqrstuvwxyz0123456789-") == ""
}

func (c *collStore) path(id string) string { return filepath.Join(c.dir, id+".json") }

func (c *collStore) read(id string) (*collection, error) {
	raw, err := os.ReadFile(c.path(id))
	if err != nil {
		return nil, err
	}
	var col collection
	if err := json.Unmarshal(raw, &col); err != nil || col.V != 1 || col.ID != id {
		return nil, errors.New("that is not a collection")
	}
	return &col, nil
}

func (c *collStore) write(col *collection) error {
	if err := os.MkdirAll(c.dir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(col, "", " ")
	if err != nil {
		return err
	}
	if err := writeFileAtomic(c.path(col.ID), raw); err != nil {
		return err
	}
	if c.h != nil {
		c.h.peersKick() // (the player's other Pungs have it at once: ownFolders)
	}
	return nil
}

// favourites: the first collection, read from the instruments' indexes
func (c *collStore) favourites() collection {
	fav := collection{V: 1, ID: collFavourites, Name: "Favourites", Colour: "white", Items: []collItem{}}
	if c.h == nil || c.h.sounds == nil {
		return fav
	}
	ents, _ := os.ReadDir(c.h.sounds.store.root)
	for _, e := range ents {
		if !e.IsDir() || notModule(e.Name()) {
			continue
		}
		ix := c.h.sounds.store.Index(e.Name())
		for _, r := range ix.Favourites {
			switch r.Source {
			case "user":
				fav.Items = append(fav.Items, collItem{Kind: "preset", Module: e.Name(), Name: r.Name})
			case "factory":
				fav.Items = append(fav.Items, collItem{Kind: "factory", Module: e.Name(), Name: r.Name, Bank: r.Bank, Index: r.Index})
			}
		}
	}
	return fav
}

// all: Favourites first, then the player's own by name
func (c *collStore) all() []collection {
	out := []collection{c.favourites()}
	ents, _ := os.ReadDir(c.dir)
	var mine []collection
	for _, e := range ents {
		id := strings.TrimSuffix(e.Name(), ".json")
		if e.IsDir() || id == e.Name() || !validCollID(id) || id == collFavourites {
			continue
		}
		col, err := c.read(id)
		if err != nil || col.Deleted {
			continue
		}
		if col.Items == nil {
			col.Items = []collItem{}
		}
		mine = append(mine, *col)
	}
	sort.SliceStable(mine, func(i, j int) bool { return strings.ToLower(mine[i].Name) < strings.ToLower(mine[j].Name) })
	return append(out, mine...)
}

func (c *collStore) get(id string) (collection, bool) {
	for _, col := range c.all() {
		if col.ID == id {
			return col, true
		}
	}
	return collection{}, false
}

func cleanCollName(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) > 40 {
		s = string([]rune(s)[:40])
	}
	return s
}

func cleanColour(s string, fallback string) string {
	for _, c := range collColours {
		if c == s {
			return s
		}
	}
	return fallback
}

// create: a new collection; the colour the next not taken where none is asked
func (c *collStore) create(name, colour string) (collection, error) {
	name = cleanCollName(name)
	if name == "" {
		return collection{}, errors.New("a collection needs a name")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	have := c.all()
	if len(have) > maxCollections {
		return collection{}, errors.New("that is as many collections as Pung keeps")
	}
	used := map[string]int{}
	for _, col := range have {
		if strings.EqualFold(col.Name, name) {
			return collection{}, fmt.Errorf("there is a collection called %s already", col.Name)
		}
		used[col.Colour]++
	}
	if colour == "" {
		colour = collColours[0]
		for n := 0; ; n++ { // the least used colour, in the palette's order
			found := false
			for _, k := range collColours {
				if used[k] == n {
					colour, found = k, true
					break
				}
			}
			if found {
				break
			}
		}
	}
	var b [6]byte
	rand.Read(b[:]) //nolint:errcheck
	col := collection{V: 1, ID: hex.EncodeToString(b[:]), Name: name, Colour: cleanColour(colour, "orange"),
		Items: []collItem{}, Made: time.Now().UTC().Format(time.RFC3339)}
	return col, c.write(&col)
}

// adopt: a collection taken from the network (collnet.go), named for its
// maker. Its name is the maker's; where the player has one of that name
// already, the maker's nickname goes beside it.
func (c *collStore) adopt(name, colour, by string, items []collItem) (collection, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	have := c.all()
	if len(have) > maxCollections {
		return collection{}, errors.New("that is as many collections as Pung keeps")
	}
	taken := func(s string) bool {
		for _, col := range have {
			if strings.EqualFold(col.Name, s) {
				return true
			}
		}
		return false
	}
	base := cleanCollName(name)
	if base == "" {
		base = "From the network"
	}
	try := base
	if taken(try) && by != "" {
		base = cleanCollName(fmt.Sprintf("%s (%s)", base, by))
		try = base
	}
	for i := 2; taken(try) && i < 1000; i++ {
		try = cleanCollName(fmt.Sprintf("%s %d", base, i))
	}
	var b [6]byte
	rand.Read(b[:]) //nolint:errcheck
	now := time.Now().UTC().Format(time.RFC3339)
	col := collection{V: 1, ID: hex.EncodeToString(b[:]), Name: try, Colour: cleanColour(colour, "orange"),
		By: cleanNick(by), Items: []collItem{}, Made: now}
	seen := map[string]bool{}
	for _, it := range items {
		if !it.valid() || seen[it.key()] || len(col.Items) >= maxCollItems {
			continue
		}
		seen[it.key()] = true
		it.Added = now
		col.Items = append(col.Items, it)
	}
	return col, c.write(&col)
}

// edit: one of the player's own collections changed (not Favourites)
func (c *collStore) edit(id string, f func(col *collection) error) (collection, error) {
	if !validCollID(id) || id == collFavourites {
		return collection{}, errors.New("that collection cannot be changed so")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	col, err := c.read(id)
	if err != nil || col.Deleted {
		return collection{}, errors.New("no such collection")
	}
	if err := f(col); err != nil {
		return collection{}, err
	}
	return *col, c.write(col)
}

func (c *collStore) rename(id, name string) (collection, error) {
	name = cleanCollName(name)
	if name == "" {
		return collection{}, errors.New("a collection needs a name")
	}
	for _, o := range c.all() {
		if o.ID != id && strings.EqualFold(o.Name, name) {
			return collection{}, fmt.Errorf("there is a collection called %s already", o.Name)
		}
	}
	return c.edit(id, func(col *collection) error { col.Name = name; return nil })
}

func (c *collStore) recolour(id, colour string) (collection, error) {
	return c.edit(id, func(col *collection) error { col.Colour = cleanColour(colour, col.Colour); return nil })
}

func (c *collStore) share(id string, on bool) (collection, error) {
	return c.edit(id, func(col *collection) error { col.Shared = on; return nil })
}

// remove: the collection goes; what was in it stays where it is
func (c *collStore) remove(id string) error {
	_, err := c.edit(id, func(col *collection) error {
		col.Deleted, col.Items, col.Shared = true, []collItem{}, false
		return nil
	})
	return err
}

// put: an item into a collection, or out of it
func (c *collStore) put(id string, it collItem, in bool) error {
	if !it.valid() {
		return errors.New("that is nothing a collection holds")
	}
	if id == collFavourites {
		return c.putFavourite(it, in)
	}
	_, err := c.edit(id, func(col *collection) error {
		k := it.key()
		for i, o := range col.Items {
			if o.key() == k {
				if !in {
					col.Items = append(col.Items[:i], col.Items[i+1:]...)
				}
				return nil
			}
		}
		if in {
			if len(col.Items) >= maxCollItems {
				return errors.New("that collection is full")
			}
			it.Added = time.Now().UTC().Format(time.RFC3339)
			col.Items = append(col.Items, it)
		}
		return nil
	})
	return err
}

// putFavourite: Favourites, where it is kept (an instrument's index)
func (c *collStore) putFavourite(it collItem, in bool) error {
	if c.h == nil || c.h.sounds == nil {
		return errors.New("this Pung keeps no presets")
	}
	var ref soundRef
	switch it.Kind {
	case "preset":
		ref = soundRef{Source: "user", Name: it.Name}
	case "factory":
		ref = soundRef{Source: "factory", Bank: it.Bank, Index: it.Index, Name: it.Name}
	default:
		return errors.New("a sample is starred on the Files page")
	}
	return c.h.sounds.store.Update(it.Module, func(ix *soundIndex) {
		if ix.isFavourite(ref) != in {
			ix.toggleFavourite(ref)
		}
	})
}

// in: which collections hold this item, Favourites among them
func (c *collStore) in(it collItem) []string {
	var out []string
	k := it.key()
	for _, col := range c.all() {
		for _, o := range col.Items {
			if o.key() == k {
				out = append(out, col.ID)
				break
			}
		}
	}
	return out
}

// membership: every item's collections at once (a list of hundreds is drawn often)
func (c *collStore) membership() map[string][]string {
	out := map[string][]string{}
	for _, col := range c.all() {
		for _, o := range col.Items {
			k := o.key()
			out[k] = append(out[k], col.ID)
		}
	}
	return out
}

// renamed, deleted: a preset of the player's changed its name or went; the
// collections follow (Favourites follows in the index already)
func (c *collStore) renamed(module, from, to string) {
	c.each(func(col *collection) bool {
		changed := false
		for i, o := range col.Items {
			if o.Kind == "preset" && o.Module == module && o.Name == from {
				col.Items[i].Name, changed = to, true
			}
		}
		return changed
	})
}

func (c *collStore) deleted(module, name string) {
	c.each(func(col *collection) bool {
		keep := col.Items[:0]
		for _, o := range col.Items {
			if !(o.Kind == "preset" && o.Module == module && o.Name == name) {
				keep = append(keep, o)
			}
		}
		changed := len(keep) != len(col.Items)
		col.Items = keep
		return changed
	})
}

func (c *collStore) each(f func(col *collection) bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ents, _ := os.ReadDir(c.dir)
	for _, e := range ents {
		id := strings.TrimSuffix(e.Name(), ".json")
		if !validCollID(id) || id == e.Name() {
			continue
		}
		col, err := c.read(id)
		if err != nil || col.Deleted {
			continue
		}
		if f(col) {
			c.write(col) //nolint:errcheck
		}
	}
}

// ---- the calls -------------------------------------------------------------

// collView: a collection as a page shows it
type collView struct {
	collection
	Count int `json:"count"`
}

func (h *Host) collRoutes(mux *http.ServeMux) {
	c := h.colls
	list := func(w http.ResponseWriter) {
		var out []collView
		for _, col := range c.all() {
			out = append(out, collView{collection: col, Count: len(col.Items)})
		}
		writeJSON(w, 200, map[string]any{"ok": true, "collections": out, "colours": collColours})
	}
	read := func(w http.ResponseWriter, r *http.Request, v any) bool {
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(v) != nil {
			fail(w, 400, "that is not what this call takes")
			return false
		}
		return true
	}
	answer := func(w http.ResponseWriter, err error) {
		if err != nil {
			fail(w, 400, "%v", err)
			return
		}
		list(w)
	}
	mux.HandleFunc("GET /api/collections", func(w http.ResponseWriter, r *http.Request) { list(w) })
	// POST {name, colour}: a new collection, and what to put in it at once
	mux.HandleFunc("POST /api/collections", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Name   string     `json:"name"`
			Colour string     `json:"colour"`
			Items  []collItem `json:"items"`
		}
		if !read(w, r, &b) {
			return
		}
		col, err := c.create(b.Name, b.Colour)
		for _, it := range b.Items {
			if err == nil {
				err = c.put(col.ID, it, true)
			}
		}
		answer(w, err)
	})
	// POST {name?, colour?, shared?, deleted?}: a collection changed
	mux.HandleFunc("POST /api/collections/{id}", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Name    *string `json:"name"`
			Colour  *string `json:"colour"`
			Shared  *bool   `json:"shared"`
			Deleted bool    `json:"deleted"`
		}
		if !read(w, r, &b) {
			return
		}
		id := r.PathValue("id")
		var err error
		switch {
		case b.Deleted:
			err = c.remove(id)
		default:
			if b.Name != nil {
				_, err = c.rename(id, *b.Name)
			}
			if err == nil && b.Colour != nil {
				_, err = c.recolour(id, *b.Colour)
			}
			if err == nil && b.Shared != nil {
				_, err = c.share(id, *b.Shared)
			}
		}
		answer(w, err)
	})
	// POST {add: [item], remove: [item]}: what is in it
	mux.HandleFunc("POST /api/collections/{id}/items", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Add    []collItem `json:"add"`
			Remove []collItem `json:"remove"`
		}
		if !read(w, r, &b) {
			return
		}
		id := r.PathValue("id")
		var err error
		for _, it := range b.Add {
			if err == nil {
				err = c.put(id, it, true)
			}
		}
		for _, it := range b.Remove {
			if err == nil {
				err = c.put(id, it, false)
			}
		}
		answer(w, err)
	})
}
