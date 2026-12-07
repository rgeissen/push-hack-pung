package main

// netlib.go: the stacks and presets a member offers, and the ones that come
// in (docs/OPEN-NETWORK.md; network.go has the whole of it).
//
// The rule that decides what may be offered: a module whose asset folder is
// required and names files - an emulator, with its firmware and the sounds
// beside it - travels only between one player's own deployments (the first
// tier, which since 2026-12-06 carries every instrument's files: samples and
// libraries too; none of those is ever offered here). Here, such a module is
// excluded whole: not its presets, and not a stack that names it.
// An emulator's patch is as often as not the manufacturer's factory sound,
// and it is not ours to pass to a stranger.
//
// What comes in is not written into the player's library. It waits in the
// network's own folder and is listed; one press puts it in. Nothing a
// stranger sends ever replaces or removes anything.

import (
	"crypto/sha256"
	"encoding/hex"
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

// soundsRoot: where this deployment keeps its user sounds (sounds_store.go)
func (h *Host) soundsRoot() string {
	if h == nil || h.sounds == nil || h.sounds.store == nil {
		return ""
	}
	return h.sounds.store.root
}

const (
	// What one deployment may offer. A player with more sounds than this
	// offers the newest of them: the limit is the memory one listing takes
	// on a Push, not a judgement about libraries.
	maxLibItems    = 20000 // items held in the offer index at once
	maxLibDirItems = 5000  // items taken from one folder
	maxIncoming    = 300   // items kept that came from the network
	incomingMB     = int64(64)
	libFresh       = 60 * time.Second
	maxSumCache    = 60000 // checksums remembered, so a folder is summed once
)

// netItem: one offered stack or preset, with where it is here. Tags (in
// netLibraryItem) are its maker's own and travel; tags is every tag it has
// here, its maker's and what this Pung worked out, which is what a query is
// matched against (sndtags.go).
type netItem struct {
	netLibraryItem
	path string
	tags []string
	raw  []byte // an object made here rather than read from a file (a collection: collnet.go)
}

// ---- the offer index -------------------------------------------------------
//
// What this deployment offers, kept by the folder it is in - which for a
// sound is the instrument it is for. That is the shape the network asks in
// ("sounds for Braids"), and it is what makes a large library cheap: a
// folder whose own time has not moved is not read again, and a file whose
// size and time have not moved is not summed again.
//
// What goes to the network is never this listing. It is a count, the
// instruments there are sounds for, and a root that changes when anything
// here did (netdigest.go); the items themselves are answered one query at a
// time (netfind.go).

type libDir struct {
	Kind   string    // stack | preset | collection
	Module string    // the instrument (a sound); "" for the stack and collection folders
	Dir    string    // where it is
	Mod    time.Time // the folder's own time when it was last read
	Read   time.Time // when it was read (this machine's clock)
	Items  []netItem
}

// dirSettled: how long a folder's time must have stood before a reading of it
// may stand for it while its time does not move. Linux stamps a folder from a
// clock that moves in ticks of a few milliseconds, so two files added within
// one tick leave the folder's time where the first left it: a reading taken
// between them stood for the folder for good and the second file was never
// offered (a stack saved right after another, every time on a fast PC; found
// 2026-12-04 by TestAnEmulatorIsNotOnTheNetworkAtAll in the builder on Windows).
// Git's index has the same rule for the same reason ("racy git").
const dirSettled = 2 * time.Second

type netLibIndex struct {
	At    time.Time
	Dirs  map[string]*libDir // kind:dir -> what is in it
	Count map[string]int     // kind -> how many
	Mods  map[string]int     // module -> how many sounds and stacks name it
	Root  string             // over every item: it changes when anything did
	Trim  bool               // there is more here than is offered
}

func (ix *netLibIndex) items(kind string) []netItem {
	var out []netItem
	for _, d := range ix.Dirs {
		if kind == "" || d.Kind == kind {
			out = append(out, d.Items...)
		}
	}
	return out
}

// sumCache: what a file is, remembered by its size and its time - its
// checksum, its name, and the instruments it names. Reading and summing a
// hundred thousand sounds takes seconds; doing it once takes none.
type libFact struct {
	ID   string   `json:"id"`
	Name string   `json:"name"`
	Mods []string `json:"mods,omitempty"` // a stack's modules
	Tags []string `json:"tags,omitempty"` // what its player tagged it (never what was worked out)
	By   string   `json:"by,omitempty"`   // who made it, where its file says so (pungMeta.Maker)
	Bad  bool     `json:"bad,omitempty"`  // it is not an item for the network (and need not be read again)
}

type sumCache struct {
	mu   sync.Mutex
	path string
	m    map[string]libFact
	dirt bool
}

func newSumCache(path string) *sumCache {
	c := &sumCache{path: path, m: map[string]libFact{}}
	if raw, err := os.ReadFile(path); err == nil {
		json.Unmarshal(raw, &c.m) //nolint:errcheck
	}
	return c
}

func sumKey(path string, size int64, mod time.Time) string {
	return fmt.Sprintf("%s|%d|%d", path, size, mod.UnixNano())
}

// of: what this file is. read is called only where it is not known yet.
func (c *sumCache) of(path string, size int64, mod time.Time, read func([]byte) (libFact, error)) (libFact, error) {
	k := sumKey(path, size, mod)
	c.mu.Lock()
	got, ok := c.m[k]
	c.mu.Unlock()
	if ok {
		if got.Bad {
			return libFact{}, errors.New("not an item for the network")
		}
		return got, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return libFact{}, err
	}
	f, rerr := read(raw)
	if rerr == nil {
		sum := sha256.Sum256(raw)
		f.ID = hex.EncodeToString(sum[:])
	} else {
		f = libFact{Bad: true}
	}
	// Kept only where the file's time had settled when it was read: a file
	// written again within the clock's tick keeps its size and time, and a
	// reading kept from between the two writes would name the old bytes for
	// good (dirSettled). A fresh file is read again next time instead.
	if time.Since(mod) > dirSettled {
		c.mu.Lock()
		if len(c.m) >= maxSumCache {
			c.m = map[string]libFact{} // (what was known longest is not worth more than the room)
		}
		c.m[k], c.dirt = f, true
		c.mu.Unlock()
	}
	if rerr != nil {
		return libFact{}, rerr
	}
	return f, nil
}

func (c *sumCache) save() {
	c.mu.Lock()
	if !c.dirt {
		c.mu.Unlock()
		return
	}
	c.dirt = false
	raw, err := json.Marshal(c.m)
	c.mu.Unlock()
	if err == nil {
		writeWhole(c.path, raw, 0o644) //nolint:errcheck
	}
}

func (n *network) sums() *sumCache {
	n.sumOnce.Do(func() {
		os.MkdirAll(filepath.Join(n.h.dataDir, "network"), 0o755) //nolint:errcheck
		n.sum = newSumCache(filepath.Join(n.h.dataDir, "network", "sums.json"))
	})
	return n.sum
}

// excluded: a module whose files are its player's own (an emulator). It is
// not on this network in any shape (see the file's head).
func (n *network) excluded(module string) bool {
	if module == "" {
		return false
	}
	n.exMu.Lock()
	if e, ok := n.ex[module]; ok && time.Since(n.exAt) < 5*time.Minute {
		n.exMu.Unlock()
		return e
	}
	n.exMu.Unlock()
	ex := map[string]bool{}
	if n.h != nil && n.h.mods != nil {
		// the pack says of every module whether it needs files of its
		// player's - installed here or not. The inner circle makes a presets
		// folder for a module not installed here (an emulator's, on a Mac
		// that has no emulator), and its presets were offered to strangers
		// because only the installed modules were looked at (review,
		// 2026-12-01)
		for _, e := range n.h.mods.catalogEntries() {
			if len(e.Assets) > 0 {
				ex[e.ID] = shared(assetSpecsOf(e.Assets))
			}
		}
		for id, in := range n.h.mods.installed() {
			ex[id] = shared(assetSpecs(in.Dir))
		}
	}
	n.exMu.Lock()
	n.ex, n.exAt = ex, time.Now()
	n.exMu.Unlock()
	return ex[module]
}

// stackDirs: where this deployment keeps stacks (a patch a device was given,
// and - where the rack is built - the racks saved by name)
func (n *network) stackDirs() []string {
	return []string{filepath.Join(n.h.dataDir, "stacks"), filepath.Join(n.h.dataDir, "racks")}
}

// scanLibrary: what this deployment offers, folder by folder. A folder
// whose own time has not moved since the last read is taken from the index
// as it stood, so a library of tens of thousands costs one directory
// listing a minute and nothing more.
func (n *network) scanLibrary() {
	sh := n.shares()
	n.libMu.Lock()
	was := n.lib
	n.libMu.Unlock()
	old := map[string]*libDir{}
	if was != nil {
		for k, d := range was.Dirs {
			old[k] = d
		}
	}
	ix := &netLibIndex{At: time.Now(), Dirs: map[string]*libDir{},
		Count: map[string]int{"stack": 0, "preset": 0, kindCollection: 0}, Mods: map[string]int{}}
	total := 0
	// a sound's folder is the instrument it is for
	if sh.Presets {
		if root := n.h.soundsRoot(); root != "" {
			dirs, _ := os.ReadDir(root)
			for _, d := range dirs {
				module := d.Name()
				if !d.IsDir() || notModule(module) || n.excluded(module) {
					continue
				}
				if total >= maxLibItems {
					ix.Trim = true
					break
				}
				if ld := n.scanDir("preset", module, filepath.Join(root, module), old); ld != nil {
					ix.Dirs["preset:"+ld.Dir] = ld
					total += len(ld.Items)
				}
			}
		}
	}
	if sh.Stacks {
		for _, dir := range n.stackDirs() {
			if total >= maxLibItems {
				ix.Trim = true
				break
			}
			if ld := n.scanDir("stack", "", dir, old); ld != nil {
				ix.Dirs["stack:"+ld.Dir] = ld
				total += len(ld.Items)
			}
		}
	}
	// the collections the player shares: made of the presets offered above,
	// so they are read after them (collnet.go)
	if sh.Presets && total < maxLibItems {
		if ld := n.scanCollections(ix); ld != nil {
			ix.Dirs[kindCollection+":"+ld.Dir] = ld
			total += len(ld.Items)
		}
	}
	// the counts, the instruments there is something for, and the root
	ids := make([]string, 0, total)
	for _, d := range ix.Dirs {
		for _, it := range d.Items {
			ix.Count[it.Kind]++
			ids = append(ids, it.Kind+"/"+it.ID)
			for _, m := range it.allModules() {
				ix.Mods[m]++
			}
		}
	}
	sort.Strings(ids)
	sum := sha256.Sum256([]byte(strings.Join(ids, "\n")))
	ix.Root = hex.EncodeToString(sum[:12])
	n.libMu.Lock()
	n.lib = ix
	n.libMu.Unlock()
	n.sums().save()
}

// scanDir: one folder of the library, read again only where it has moved
func (n *network) scanDir(kind, module, dir string, old map[string]*libDir) *libDir {
	fi, err := os.Stat(dir)
	if err != nil || !fi.IsDir() {
		return nil
	}
	key := kind + ":" + dir
	if was := old[key]; was != nil && was.Mod.Equal(fi.ModTime()) && was.Read.Sub(was.Mod) > dirSettled {
		return was // (a file inside it changing moves the folder's time too)
	}
	ld := &libDir{Kind: kind, Module: module, Dir: dir, Mod: fi.ModTime(), Read: time.Now()}
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	// what was read before, by path: a file that has not moved is not read
	before := map[string]netItem{}
	if was := old[key]; was != nil {
		for _, it := range was.Items {
			before[it.path] = it
		}
	}
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".json") || strings.HasPrefix(f.Name(), ".") {
			continue
		}
		p := filepath.Join(dir, f.Name())
		if n.came(p) {
			continue // it came from the network: it is not this player's to pass on
		}
		if len(ld.Items) >= maxLibDirItems {
			break
		}
		var it netItem
		if kind == "preset" {
			it, err = n.readPreset(p, module)
		} else {
			it, err = n.readStack(p)
		}
		if err != nil {
			continue
		}
		ld.Items = append(ld.Items, it)
	}
	return ld
}

func (n *network) readPreset(path, module string) (netItem, error) {
	fi, err := os.Stat(path)
	if err != nil || fi.Size() > netItemMax {
		return netItem{}, errors.New("not a preset")
	}
	f, err := n.sums().of(path, fi.Size(), fi.ModTime(), func(raw []byte) (libFact, error) {
		var s struct {
			Name   string          `json:"name"`
			Module string          `json:"module"`
			State  json.RawMessage `json:"state"`
			Pung   *pungMeta       `json:"pung"`
		}
		if json.Unmarshal(raw, &s) != nil || s.Name == "" || len(s.State) == 0 {
			return libFact{}, errors.New("not a preset")
		}
		if s.Module != "" && s.Module != module {
			return libFact{}, errors.New("a preset of another instrument")
		}
		var mine []string
		by := ""
		if s.Pung != nil {
			mine, by = s.Pung.Tags, cleanNick(s.Pung.Maker)
		}
		return libFact{Name: s.Name, Tags: cleanTags(mine), By: by}, nil
	})
	if err != nil {
		return netItem{}, err
	}
	// what the sound is, in Live's words (sndtags.go): its player's own
	// tags travel; the rest is worked out here and by whoever receives it.
	return netItem{
		netLibraryItem: netLibraryItem{ID: f.ID, Kind: "preset", Name: cleanNick(f.Name),
			Module: module, Size: fi.Size(), Made: fi.ModTime().UTC(), By: madeBy(f.By, n.nick()), Tags: f.Tags},
		path: path,
		tags: tagList(deriveSoundTags(f.Name, module, f.Tags)),
	}, nil
}

// readStack: a stack this deployment keeps, and the modules it names. A
// stack that names a module of the other tier's kind is not offered at all.
func (n *network) readStack(path string) (netItem, error) {
	fi, err := os.Stat(path)
	if err != nil || fi.Size() > netItemMax {
		return netItem{}, errors.New("not a stack")
	}
	f, err := n.sums().of(path, fi.Size(), fi.ModTime(), func(raw []byte) (libFact, error) {
		name, mods, err := stackNames(raw)
		if err != nil {
			return libFact{}, err
		}
		if name == "" {
			name = strings.TrimSuffix(filepath.Base(path), ".json")
		}
		return libFact{Name: name, Mods: mods}, nil
	})
	if err != nil {
		return netItem{}, err
	}
	// a module whose files are its player's keeps the whole stack off the
	// network (and is not cached: a module installed later changes this)
	for _, m := range f.Mods {
		if n.excluded(m) {
			return netItem{}, fmt.Errorf("%s needs files of its player's", m)
		}
	}
	lead := ""
	if len(f.Mods) > 0 {
		lead = f.Mods[0]
	}
	return netItem{netLibraryItem: netLibraryItem{ID: f.ID, Kind: "stack", Name: cleanNick(f.Name),
		Module: lead, Modules: f.Mods, Size: fi.Size(), Made: fi.ModTime().UTC(), By: n.nick()}, path: path}, nil
}

// allModules: every instrument an item names (a sound: the one it is for)
func (it netLibraryItem) allModules() []string {
	if len(it.Modules) > 0 {
		return it.Modules
	}
	if it.Module != "" {
		return []string{it.Module}
	}
	return nil
}

// stackNames: a stack's name and the modules it names, of either shape -
// one device's patch (pung_stack 1, stacks.go) or a whole project's
// (pung_stack 2, setstack.go, a Set's or a rack's).
func stackNames(raw []byte) (string, []string, error) {
	var doc struct {
		Format  int    `json:"pung_stack"`
		Name    string `json:"name"`
		Modules []struct {
			ID     string `json:"id"`
			Module string `json:"module"`
			Patch  *struct {
				Modules []struct {
					ID string `json:"id"`
				} `json:"modules"`
			} `json:"patch"`
		} `json:"modules"`
	}
	if json.Unmarshal(raw, &doc) != nil || doc.Format < 1 || doc.Format > 2 {
		return "", nil, errors.New("not a stack this Pung reads")
	}
	seen := map[string]bool{}
	var mods []string
	add := func(id string) {
		if id == "" || notModule(id) || seen[id] {
			return
		}
		seen[id] = true
		mods = append(mods, id)
	}
	for _, m := range doc.Modules {
		add(m.ID)
		add(m.Module)
		if m.Patch != nil {
			for _, p := range m.Patch.Modules {
				add(p.ID)
			}
		}
	}
	if len(mods) == 0 {
		return "", nil, errors.New("the stack names no instrument")
	}
	return doc.Name, mods, nil
}

// library: the offer index, read again where it has gone stale
func (n *network) library() *netLibIndex {
	n.libMu.Lock()
	ix := n.lib
	stale := ix == nil || time.Since(ix.At) > libFresh
	n.libMu.Unlock()
	if stale {
		n.scanLibrary()
		n.libMu.Lock()
		ix = n.lib
		n.libMu.Unlock()
	}
	if ix == nil {
		ix = &netLibIndex{Dirs: map[string]*libDir{}, Count: map[string]int{}, Mods: map[string]int{}}
	}
	return ix
}

// offer: what this deployment offers of a kind. The network is never handed
// this (a listing of a large library is nobody's business and nobody's
// bandwidth): it is what this deployment's own page and its digest read.
func (n *network) offer(kind string) netLibrary {
	ix := n.library()
	items := ix.items(kind)
	sort.Slice(items, func(i, j int) bool { return items[i].Made.After(items[j].Made) })
	out := netLibrary{Items: []netLibraryItem{}}
	for _, it := range items {
		out.Items = append(out.Items, it.netLibraryItem)
	}
	return out
}

// itemBytes: one offered item, by its checksum. The bytes are read again
// and summed: what is handed over is what the checksum says, or nothing.
func (n *network) itemBytes(kind, id string) ([]byte, netLibraryItem, error) {
	if kind == kindCollection {
		return n.collectionBytes(id)
	}
	items := n.library().items(kind)
	for _, it := range items {
		if it.ID != id {
			continue
		}
		raw, err := os.ReadFile(it.path)
		if err != nil {
			return nil, it.netLibraryItem, err
		}
		sum := sha256.Sum256(raw)
		if hex.EncodeToString(sum[:]) != id {
			return nil, it.netLibraryItem, errors.New("it has changed since it was offered")
		}
		return raw, it.netLibraryItem, nil
	}
	return nil, netLibraryItem{}, errors.New("no such item")
}

// ---- what comes in ---------------------------------------------------------

func (n *network) incomingDir() string { return filepath.Join(n.h.dataDir, "network", "incoming") }

// adoptedFile: what came from the network and was taken into the library
// here. Those are not offered on: a player shares what they made, not what
// they were given. Without this an item bounces - taken in, offered again,
// taken in by the one it came from under a new checksum, and so on
// (seen between two deployments on 2026-11-30, before this).
func (n *network) adoptedFile() string { return filepath.Join(n.h.dataDir, "network", "adopted.json") }

func (n *network) adopted() map[string]bool {
	n.adMu.Lock()
	defer n.adMu.Unlock()
	if n.ad != nil {
		return n.ad
	}
	n.ad = map[string]bool{}
	raw, err := os.ReadFile(n.adoptedFile())
	if err == nil {
		var list []string
		if json.Unmarshal(raw, &list) == nil {
			for _, p := range list {
				n.ad[p] = true
			}
		}
	}
	return n.ad
}

func (n *network) markAdopted(path string) {
	n.adopted()
	n.adMu.Lock()
	n.ad[path] = true
	list := make([]string, 0, len(n.ad))
	for p := range n.ad {
		list = append(list, p)
	}
	n.adMu.Unlock()
	sort.Strings(list)
	raw, _ := json.MarshalIndent(list, "", " ")
	writeWhole(n.adoptedFile(), raw, 0o644) //nolint:errcheck
}

func (n *network) came(path string) bool { return n.adopted()[path] }

// ---- what a taken object became here ----------------------------------------
//
// A taken preset goes into the library through the sound store, which
// writes it anew (its own note of where it came from): the file is no
// longer the object's bytes, and what came from the network is never in the
// offer index. So nothing said "this object is here" once it was taken: the
// browser offered it again, and a second press made "Name 2" (found
// 2026-12-03 with two players on a stage). taken.json says which object
// each adopted file was: its path, the name it was taken in as, and the
// file's size and time then. An object is here while that very file is
// (gone or changed - removed, edited, another preset saved under the
// name - it is not, and the entry goes); then it may be taken again.

type takenFile struct {
	Path string `json:"path"`
	Name string `json:"name"`
	Size int64  `json:"size"`
	Mod  int64  `json:"mod"` // the file's time, in nanoseconds
}

func (n *network) takenFile() string { return filepath.Join(n.h.dataDir, "network", "taken.json") }

func (n *network) takenMap() map[string]takenFile {
	n.adMu.Lock()
	defer n.adMu.Unlock()
	if n.taken != nil {
		return n.taken
	}
	n.taken = map[string]takenFile{}
	if raw, err := os.ReadFile(n.takenFile()); err == nil {
		_ = json.Unmarshal(raw, &n.taken)
		if n.taken == nil {
			n.taken = map[string]takenFile{}
		}
	}
	return n.taken
}

func (n *network) saveTakenLocked() {
	raw, _ := json.MarshalIndent(n.taken, "", " ")
	writeWhole(n.takenFile(), raw, 0o644) //nolint:errcheck
}

// markTaken: the object kind/id is the file at path from now on, taken in as name
func (n *network) markTaken(kind, id, path, name string) {
	if path == "" {
		return
	}
	fi, err := os.Stat(path)
	if err != nil {
		return
	}
	n.takenMap()
	n.adMu.Lock()
	n.taken[kind+"/"+id] = takenFile{Path: path, Name: name, Size: fi.Size(), Mod: fi.ModTime().UnixNano()}
	n.saveTakenLocked()
	n.adMu.Unlock()
}

// still: the file is still the one the object became
func (t takenFile) still() bool {
	fi, err := os.Stat(t.Path)
	return err == nil && fi.Size() == t.Size && fi.ModTime().UnixNano() == t.Mod
}

// takenHere: the name an object taken earlier came in as, while its file is
// still what it was then
func (n *network) takenHere(kind, id string) (string, bool) {
	n.takenMap()
	n.adMu.Lock()
	t, ok := n.taken[kind+"/"+id]
	n.adMu.Unlock()
	if !ok || !t.still() {
		return "", false
	}
	return t.Name, true
}

// takenIDs: every object taken here whose file is still what it was, as
// kind/id. An entry whose file is gone or changed is dropped.
func (n *network) takenIDs() map[string]bool {
	n.takenMap()
	n.adMu.Lock()
	all := make(map[string]takenFile, len(n.taken))
	for k, t := range n.taken {
		all[k] = t
	}
	n.adMu.Unlock()
	out := map[string]bool{}
	var stale []string
	for k, t := range all { // (no lock held while the disk is asked)
		if t.still() {
			out[k] = true
		} else {
			stale = append(stale, k)
		}
	}
	if len(stale) > 0 {
		n.adMu.Lock()
		for _, k := range stale {
			if t, ok := n.taken[k]; ok && t == all[k] {
				delete(n.taken, k)
			}
		}
		n.saveTakenLocked()
		n.adMu.Unlock()
	}
	return out
}

// keepIncoming: an item from a member, checked and kept where it waits for
// its player. It is never written into the library by itself.
func (n *network) keepIncoming(kind string, raw []byte, from *netMember) (netLibraryItem, error) {
	if len(raw) == 0 || len(raw) > netItemMax {
		return netLibraryItem{}, errors.New("that is not an item")
	}
	sum := sha256.Sum256(raw)
	id := hex.EncodeToString(sum[:])
	var item netLibraryItem
	switch kind {
	case "preset":
		var s struct {
			Name   string          `json:"name"`
			Module string          `json:"module"`
			State  json.RawMessage `json:"state"`
		}
		if json.Unmarshal(raw, &s) != nil || s.Name == "" || len(s.State) == 0 || notModule(s.Module) {
			return item, errors.New("that is not a preset")
		}
		if n.excluded(s.Module) {
			return item, fmt.Errorf("%s needs files of its player's: its presets are not the network's", s.Module)
		}
		item = netLibraryItem{ID: id, Kind: kind, Name: cleanNick(s.Name), Module: s.Module, Size: int64(len(raw))}
	case "stack":
		name, mods, err := stackNames(raw)
		if err != nil {
			return item, err
		}
		for _, m := range mods {
			if n.excluded(m) {
				return item, fmt.Errorf("%s needs files of its player's", m)
			}
		}
		item = netLibraryItem{ID: id, Kind: kind, Name: cleanNick(name), Modules: mods, Size: int64(len(raw))}
		if len(mods) > 0 {
			item.Module = mods[0]
		}
	case kindCollection:
		doc, mods, err := readCollShare(raw)
		if err != nil {
			return item, err
		}
		for _, m := range mods {
			if n.excluded(m) {
				return item, fmt.Errorf("%s needs files of its player's", m)
			}
		}
		item = netLibraryItem{ID: id, Kind: kind, Name: cleanNick(doc.Name), Module: mods[0], Modules: mods,
			Count: len(doc.Presets), Size: int64(len(raw))}
	default:
		return item, errors.New("a stack, a preset or a collection")
	}
	item.Made = time.Now().UTC()
	item.By = who(from)
	dir := filepath.Join(n.incomingDir(), kind)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return item, err
	}
	// the item, and what is known of it beside it (its maker's nickname is
	// their word, never a file name)
	if err := writeWhole(filepath.Join(dir, id+".json"), raw, 0o644); err != nil {
		return item, err
	}
	meta, _ := json.Marshal(item)
	writeWhole(filepath.Join(dir, id+".about"), meta, 0o644) //nolint:errcheck
	n.sweepIncoming()
	n.note(netTransfer{Way: "in", Kind: kind, What: item.Name, Who: who(from), Size: item.Size})
	return item, nil
}

// incoming: what has come from the network and not yet been taken in
func (n *network) incomingItems() []netLibraryItem {
	out := []netLibraryItem{}
	for _, kind := range []string{"stack", "preset"} {
		dir := filepath.Join(n.incomingDir(), kind)
		files, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, f := range files {
			if !strings.HasSuffix(f.Name(), ".about") {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(dir, f.Name()))
			if err != nil {
				continue
			}
			var it netLibraryItem
			if json.Unmarshal(raw, &it) != nil || it.ID == "" {
				continue
			}
			out = append(out, it)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Made.After(out[j].Made) })
	return out
}

func (n *network) hasIncoming(kind, id string) bool {
	_, err := os.Stat(filepath.Join(n.incomingDir(), kind, id+".json"))
	return err == nil
}

// sweepIncoming: what waits is bounded, by count and by bytes; the oldest go
func (n *network) sweepIncoming() {
	type row struct {
		path, about string
		when        time.Time
		size        int64
	}
	var rows []row
	var total int64
	for _, kind := range []string{"stack", "preset", kindCollection} {
		dir := filepath.Join(n.incomingDir(), kind)
		files, _ := os.ReadDir(dir)
		for _, f := range files {
			if !strings.HasSuffix(f.Name(), ".json") {
				continue
			}
			fi, err := f.Info()
			if err != nil {
				continue
			}
			total += fi.Size()
			id := strings.TrimSuffix(f.Name(), ".json")
			rows = append(rows, row{filepath.Join(dir, f.Name()), filepath.Join(dir, id+".about"), fi.ModTime(), fi.Size()})
		}
	}
	if len(rows) <= maxIncoming && total <= incomingMB<<20 {
		return
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].when.Before(rows[j].when) })
	for _, r := range rows {
		if len(rows) <= maxIncoming && total <= incomingMB<<20 {
			break
		}
		os.Remove(r.path)  //nolint:errcheck
		os.Remove(r.about) //nolint:errcheck
		total -= r.size
		rows = rows[1:]
	}
}

// adopt: an item that came from the network goes into the player's own
// library, by their press. A preset is saved as a sound of its module; a
// stack is kept as this deployment keeps stacks. Nothing is replaced: a name
// that is taken gets another, as Save As does.
func (n *network) adopt(kind, id string) (string, error) {
	path := filepath.Join(n.incomingDir(), kind, id+".json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", errors.New("that is not here")
	}
	switch kind {
	case "preset":
		var s struct {
			Name   string          `json:"name"`
			Module string          `json:"module"`
			State  json.RawMessage `json:"state"`
			Pung   *pungMeta       `json:"pung"`
		}
		if json.Unmarshal(raw, &s) != nil || notModule(s.Module) {
			return "", errors.New("that is not a preset")
		}
		// what its maker tagged it travels with it, as theirs (soundtags.go),
		// never as this player's word
		var maker []string
		if s.Pung != nil {
			maker = cleanTags(s.Pung.Tags)
		}
		if n.excluded(s.Module) {
			return "", fmt.Errorf("%s needs files of its player's", s.Module)
		}
		if n.h.sounds == nil {
			return "", errors.New("this deployment has no preset library")
		}
		name, err := n.h.sounds.store.SaveAs(s.Module, s.Name, string(s.State),
			&pungMeta{Created: time.Now().UTC().Format(time.RFC3339), From: &soundRef{Source: "network", Name: s.Name}, MakerTags: maker})
		if err != nil {
			return "", err
		}
		if _, p, err := n.h.sounds.store.find(s.Module, name); err == nil {
			n.markAdopted(p)
			n.markTaken(kind, id, p, name)
		}
		os.Remove(path)                                              //nolint:errcheck
		os.Remove(filepath.Join(n.incomingDir(), kind, id+".about")) //nolint:errcheck
		return name, nil
	case "stack":
		var st stackDoc
		if json.Unmarshal(raw, &st) != nil {
			return "", errors.New("that is not a stack")
		}
		if st.Format == stackFormat {
			if err := st.valid(); err != nil {
				return "", err
			}
			if n.h.stacks == nil {
				return "", errors.New("this deployment keeps no stacks")
			}
			if err := n.h.stacks.put(&st); err != nil {
				return "", err
			}
			at := n.h.stacks.find(st.ID, st.Name)
			n.markAdopted(at)
			n.markTaken(kind, id, at, st.Name)
		} else {
			// a whole project's stack: kept as a file of its own, where the
			// page and the rack look for them
			name, _, err := stackNames(raw)
			if err != nil {
				return "", err
			}
			dir := filepath.Join(n.h.dataDir, "racks")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return "", err
			}
			file := freeName(dir, cleanNick(name))
			if err := writeWhole(filepath.Join(dir, file+".json"), raw, 0o644); err != nil {
				return "", err
			}
			n.markAdopted(filepath.Join(dir, file+".json"))
			n.markTaken(kind, id, filepath.Join(dir, file+".json"), file)
			st.Name = file
		}
		os.Remove(path)                                              //nolint:errcheck
		os.Remove(filepath.Join(n.incomingDir(), kind, id+".about")) //nolint:errcheck
		return st.Name, nil
	}
	return "", errors.New("stack or preset")
}

// freeName: a name in dir that is not taken (" 2", " 3", as Save As does)
func freeName(dir, name string) string {
	if name == "" {
		name = "From the network"
	}
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) {
			return '-'
		}
		return r
	}, name)
	try := name
	for i := 2; i < 200; i++ {
		if _, err := os.Stat(filepath.Join(dir, try+".json")); err != nil {
			return try
		}
		try = fmt.Sprintf("%s %d", name, i)
	}
	return fmt.Sprintf("%s %d", name, time.Now().Unix())
}

func (n *network) dropIncoming(kind, id string) {
	if !validSHA(id) || (kind != "stack" && kind != "preset") {
		return
	}
	os.Remove(filepath.Join(n.incomingDir(), kind, id+".json"))  //nolint:errcheck
	os.Remove(filepath.Join(n.incomingDir(), kind, id+".about")) //nolint:errcheck
}

// madeBy: whose name a sound carries: its maker's where its file names one, else its sharer's
func madeBy(maker, nick string) string {
	if maker != "" {
		return maker
	}
	return nick
}
