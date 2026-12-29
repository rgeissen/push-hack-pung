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
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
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
	path       string
	tags       []string
	held       bool   // the bytes of an object taken from the network, offered on as one more holder (heldItems)
	copyOf     string // a copy of an object taken from the network (changed or not): its id
	sound      string // a preset's sound (libFact.Sound)
	takenSound string // a copy's sound as it was taken (libFact.TakenSound)
	raw        []byte // an object made here rather than read from a file (a collection: collnet.go)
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
	Copies []string // the objects from the network that files here are copies of (heldItems)
	Taken  []string // the sounds files here were taken as ("<sound>|<object id>"): scanLibrary
	All    []netItem
	// All: every item the folder holds as read; Items is what is offered of them (scanLibrary: never a sound the
	// player took from the network, however it was saved), worked out again at every scan from All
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
	// Sharer: the player's name when this was read. An item says whose it is (By), and for the player's own
	// that is their name as it was then: read under another name, the index is read again (library), or a
	// player who renamed themselves would go on announcing their own things as made by the name before -
	// credited to somebody who is not the one announcing, which pung.live takes from nobody (found on the
	// stage, 2026-12-15: a renamed maker's things stood under the old name).
	Sharer string
	// Down: what would be offered here and is not, because pung.live took it down (netdown.go): the player's own
	// things among it are said to them
	Down []netItem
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
	Len  int64    `json:"len,omitempty"`  // its whole length (a preset stored once is shorter on disk: soundpieces.go)
	// Copy: the id of the object taken from the network this file is a copy
	// of (changed or not): while one is in the library, the original is held
	// for its maker (heldItems)
	Copy string `json:"copy,omitempty"`
	// Sound: a preset's sound (stateHash of its state), whatever its file says
	// besides; TakenSound: for a copy taken from the network, the sound it came
	// as. A preset of the player's whose Sound is one they took is the maker's
	// however it was saved (Save As, Schwung's own browser): scanLibrary
	Sound string `json:"sound,omitempty"`
	// where a preset came from, as its file says it (origin.go: factsOfPreset); what is offered goes by it
	Home       string `json:"home,omitempty"`
	MadeBy     string `json:"made_by,omitempty"`
	Created    string `json:"created,omitempty"`
	Net        bool   `json:"net,omitempty"`
	TakenSound string `json:"taken_sound,omitempty"`
	Sum        string `json:"sum,omitempty"` // what it holds, as originHeld knows it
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
	for k := range c.m { // what an earlier reading decided is decided again (sumsVersion)
		if !strings.HasPrefix(k, sumsVersion) {
			delete(c.m, k)
			c.dirt = true
		}
	}
	return c
}

// sumsVersion: what the cache's readings were made by. A change to what a
// reading decides (2: a copy taken from the network is not an item, on any
// of its player's Pungs) changes it, or a file read before keeps the old
// verdict for as long as it does not move.
const sumsVersion = "v5|" // (4: where a preset came from, origin.go; 5: what was here before the rule, by what it holds)

func sumKey(path string, size int64, mod time.Time) string {
	return fmt.Sprintf("%s%s|%d|%d", sumsVersion, path, size, mod.UnixNano())
}

// of: what this file is. read is called only where it is not known yet.
func (c *sumCache) of(path string, size int64, mod time.Time, read func([]byte) (libFact, error)) (libFact, error) {
	k := sumKey(path, size, mod)
	c.mu.Lock()
	got, ok := c.m[k]
	c.mu.Unlock()
	if ok {
		if got.Bad {
			return libFact{Copy: got.Copy, TakenSound: got.TakenSound}, errors.New("not an item for the network")
		}
		return got, nil
	}
	raw, err := readSound(path) // (whole: a preset's id is its whole bytes', stored once or not: soundpieces.go)
	if err != nil {
		return libFact{}, err
	}
	f, rerr := read(raw)
	if rerr == nil && f.Bad {
		rerr = errors.New("not an item for the network") // (a copy: Copy says of what)
	}
	if rerr == nil {
		sum := sha256.Sum256(raw)
		f.ID, f.Len = hex.EncodeToString(sum[:]), int64(len(raw))
	} else {
		f = libFact{Bad: true, Copy: f.Copy, TakenSound: f.TakenSound}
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
		return libFact{Copy: f.Copy, TakenSound: f.TakenSound}, rerr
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
	n.letGoUnshared()
	sh := n.shares()
	n.libMu.Lock()
	was := n.lib
	n.libMu.Unlock()
	old := map[string]*libDir{}
	sharer := n.nick()
	if was != nil && was.Sharer == sharer { // (read under another name: nothing of it is kept, Sharer says why)
		for k, d := range was.Dirs {
			old[k] = d
		}
	}
	ix := &netLibIndex{At: time.Now(), Dirs: map[string]*libDir{}, Sharer: sharer,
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
	// a preset whose sound is one the player took from the network is its
	// maker's however it was saved - Save As under a new name, Schwung's own
	// browser, a file copied by hand - and never offered as a second object
	// (the owner, 2026-12-08). The sounds taken are what every copy says it
	// came as, on any of the player's Pungs (the circle carries the copies)
	tasted := n.heldSounds() // (the originals held here: a copy saved anew and the first copy removed is still theirs)
	for _, d := range ix.Dirs {
		for _, t := range d.Taken {
			snd, id, _ := strings.Cut(t, "|")
			if snd != "" && (tasted[snd] == "" || id != "") {
				tasted[snd] = id
			}
		}
	}
	extra := map[string]bool{}
	for _, d := range ix.Dirs {
		if d.Kind != "preset" || d.All == nil {
			continue
		}
		keep := d.Items[:0:0]
		for _, it := range d.All {
			if n.notOutYet(it) {
				continue // (asked at every scan, not in the folder's reading: it is offered once its instrument is out)
			}
			if id, ok := tasted[it.sound]; ok && it.sound != "" && !it.held {
				if id != "" {
					extra[id] = true
				}
				continue // (the maker's sound: its maker offers it, and the original is held here: heldItems)
			}
			keep = append(keep, it)
		}
		d.Items = keep
	}
	n.tastedMu.Lock()
	n.tasted = tasted
	n.tastedMu.Unlock()
	// what is held for its makers, where the player shares that kind: never
	// a second offer of what is offered above (the same bytes are one object)
	have, copies := map[string]bool{}, map[string]bool{}
	for id := range extra {
		copies[id] = true
	}
	for _, d := range ix.Dirs {
		for _, it := range d.Items {
			have[it.Kind+"/"+it.ID] = true
		}
		for _, id := range d.Copies {
			copies[id] = true
		}
	}
	for _, kind := range []string{"preset", "stack"} {
		if (kind == "preset" && !sh.Presets) || (kind == "stack" && !sh.Stacks) || total >= maxLibItems {
			continue
		}
		if items := n.heldItems(kind, have, copies); len(items) > 0 {
			ld := &libDir{Kind: kind, Dir: filepath.Join(n.heldDir(), kind), Read: time.Now(), Items: items}
			ix.Dirs[kind+":"+ld.Dir] = ld
			total += len(items)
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
	// what pung.live took down is offered by nobody (netdown.go): out of the offer, whoever made it. The
	// player's own things among it are kept apart, to be said to them.
	for _, d := range ix.Dirs {
		// (worked out of what stands in d.Items now. For a folder of sounds that is this scan's own reckoning,
		// above; for a folder of stacks, whose reading is kept from scan to scan, it is the whole reading, All -
		// or a word that is lifted would not put the thing back before the folder moved.)
		from := d.Items
		if d.Kind == "stack" && d.All != nil {
			from = d.All
		}
		kept := from[:0:0]
		for _, it := range from {
			if n.notOutYet(it) {
				continue // (published.go: a stack or a thing held for its maker, as a preset above)
			}
			if n.down(it.Kind, it.ID) != nil {
				if !it.held {
					ix.Down = append(ix.Down, it)
				}
				continue
			}
			kept = append(kept, it)
		}
		d.Items = kept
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
	n.keepLib(ix)
	n.sums().save()
}

// keepLib: a scan's index, kept unless a scan that began later has kept its own already. Two scans can run at once (the
// network's loop and a page's browse), and the one that began first may end last: it stored what the library was
// before the newest files, and the browser's count of the player's own presets went from three to one between two
// reads (TestTheCertifiedFilterAndWhatItHides, under a full suite's load, 2026-12-20).
func (n *network) keepLib(ix *netLibIndex) {
	n.libMu.Lock()
	defer n.libMu.Unlock()
	if n.lib != nil && n.lib.At.After(ix.At) {
		return
	}
	n.lib = ix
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
		if len(ld.Items) >= maxLibDirItems {
			break
		}
		var it netItem
		if kind == "preset" {
			it, err = n.readPreset(p, module)
		} else {
			it, err = n.readStack(p)
		}
		if it.copyOf != "" {
			ld.Copies = append(ld.Copies, it.copyOf)
		}
		if it.takenSound != "" {
			ld.Taken = append(ld.Taken, it.takenSound+"|"+it.copyOf)
		}
		if err != nil {
			continue
		}
		// a preset its module wrote itself is the module's, not the player's (modpresets.go)
		if kind == "preset" {
			if fi, err := f.Info(); err == nil && n.h.presetIsModules(p, it.ID, fi.ModTime()) {
				continue
			}
		}
		// What came from the network and is as it came is not this player's to
		// pass on: its maker offers it, and the original's bytes are held here
		// for them (heldItems). A copy says so in its own file, on every Pung
		// of its player's (readPresetBy, readStack); this list of what was
		// taken here is for a copy from before that, unmarked.
		if it.copyOf == "" && n.came(p) && !n.changedSinceTaken(p) {
			continue
		}
		ld.Items = append(ld.Items, it)
	}
	ld.All = ld.Items
	return ld
}

// errStaysHome: a preset that is its player's alone (origin.go)
var errStaysHome = errors.New("it stays with its player: not created with the network")

func (n *network) readPreset(path, module string) (netItem, error) {
	return n.readPresetBy(path, module, n.nick())
}

// readPresetBy: the same, with whose name it carries where its file names no
// maker (its sharer's, or for an object held for the network its maker's as
// the network knew it: heldItems)
func (n *network) readPresetBy(path, module, sharer string) (netItem, error) {
	return n.readPresetAs(path, module, sharer, false)
}

// readPresetAs: the same; held: the original bytes of something taken from the network, kept here for its maker
// (heldItems). That is the network's own, whoever saved it and wherever: the rule of what a player may offer of
// their library (origin.go) is not asked of it.
func (n *network) readPresetAs(path, module, sharer string, held bool) (netItem, error) {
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
		// a preset taken from the network, wherever it is now: the player's
		// other Pungs receive the copy through their own circle, and offered
		// there it was the same sound again under a new checksum and their
		// player's name. Its maker offers it, and the Pung that took it holds
		// the original bytes for them (heldItems).
		// Changed since (its sound, not its name or tags), it is the player's
		// own preset and offered as theirs. A copy from before the hash was
		// kept has none and stays the maker's.
		copyOf, sound, taken := "", stateHash(stateFromFile(s.State)), ""
		if s.Pung != nil && s.Pung.From != nil && s.Pung.From.Source == "network" {
			copyOf, taken = s.Pung.TakenID, s.Pung.TakenState
			if s.Pung.TakenState == "" || s.Pung.TakenState == sound {
				if taken == "" {
					taken = sound
				}
				return libFact{Bad: true, Copy: copyOf, TakenSound: taken}, nil // (a copy of a preset from the network)
			}
		}
		var mine []string
		by := ""
		if s.Pung != nil {
			mine, by = s.Pung.Tags, cleanNick(s.Pung.Maker)
		}
		of := factsOfPreset(module, n.h.playerSpecs(module), s.Pung, s.State)
		return libFact{Name: s.Name, Tags: cleanTags(mine), By: by, Copy: copyOf, Sound: sound, TakenSound: taken,
			Home: of.Home, MadeBy: of.MadeBy, Created: of.Created, Net: of.Net, Sum: of.Sum}, nil
	})
	if err != nil {
		return netItem{copyOf: f.Copy, takenSound: f.TakenSound}, err
	}
	// only what was created with the network is offered to other players (origin.go): a preset that was brought in,
	// or leans on a file of its player's, stays with them and their own deployments. pung.live's seeder offers what
	// it holds: that was brought in for its maker, with their word; but never what was made of another program's preset.
	if !held && (!n.seeder() || f.Home == homeOpened) {
		if why := n.h.staysHome(originFacts{Home: f.Home, MadeBy: f.MadeBy, Created: f.Created, Net: f.Net || n.came(path), Sum: f.Sum}, fi.ModTime()); why != "" {
			return netItem{copyOf: f.Copy, takenSound: f.TakenSound}, errStaysHome
		}
	}
	// what the sound is, in Live's words (sndtags.go): its player's own
	// tags travel; the rest is worked out here and by whoever receives it.
	return netItem{
		netLibraryItem: netLibraryItem{ID: f.ID, Kind: "preset", Name: cleanNick(f.Name),
			Module: module, Size: wholeLen(f.Len, fi.Size()), Made: fi.ModTime().UTC(), By: madeBy(f.By, sharer), Tags: f.Tags},
		path:       path,
		tags:       tagList(deriveSoundTags(f.Name, module, f.Tags)),
		copyOf:     f.Copy,
		sound:      f.Sound,
		takenSound: f.TakenSound,
	}, nil
}

// readStack: a stack this deployment keeps, and the modules it names. A
// stack that names a module of the other tier's kind is not offered at all.
func (n *network) readStack(path string) (netItem, error) { return n.readStackAs(path, false) }

// readStackAs: the same; held: the original of a stack taken from the network, kept here for its maker (as a
// preset's: readPresetAs)
func (n *network) readStackAs(path string, held bool) (netItem, error) {
	fi, err := os.Stat(path)
	if err != nil || fi.Size() > netItemMax {
		return netItem{}, errors.New("not a stack")
	}
	f, err := n.sums().of(path, fi.Size(), fi.ModTime(), func(raw []byte) (libFact, error) {
		name, mods, err := stackNames(raw)
		if err != nil {
			return libFact{}, err
		}
		// a copy of a stack taken from the network, wherever it is now (as a
		// preset's: readPresetBy): the maker's while what it holds is as it
		// came (its name aside), the player's once they changed it
		var mark struct {
			From string `json:"from_network"`
			Sum  string `json:"taken_sum"`
		}
		if json.Unmarshal(raw, &mark) == nil && validSHA(mark.From) {
			if mark.Sum == "" || mark.Sum == stackContentSum(raw) {
				return libFact{Bad: true, Copy: mark.From}, nil
			}
			return libFact{Name: name, Mods: mods, Copy: mark.From, Net: true}, nil
		}
		if name == "" {
			name = strings.TrimSuffix(filepath.Base(path), ".json")
		}
		of := factsOfStack(raw, n.h.playerSpecs)
		return libFact{Name: name, Mods: mods, Home: of.Home, MadeBy: of.MadeBy, Created: of.Created, Sum: of.Sum}, nil
	})
	if err != nil {
		return netItem{copyOf: f.Copy}, err
	}
	// only what was created with the network is offered to other players (origin.go): a stack kept in Pung on one
	// of its player's deployments, no device of it loaded from what was brought in or leaning on a file of theirs
	if !held && (!n.seeder() || f.Home == homeOpened) {
		// (a copy taken before copies said so themselves is known by the list of what was taken here: changed
		// since, it is built on the network as any other)
		if why := n.h.staysHome(originFacts{Home: f.Home, MadeBy: f.MadeBy, Created: f.Created, Net: f.Net || n.came(path), Sum: f.Sum}, fi.ModTime()); why != "" {
			return netItem{copyOf: f.Copy}, errStaysHome
		}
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
		Module: lead, Modules: f.Mods, Size: fi.Size(), Made: fi.ModTime().UTC(), By: n.nick()}, path: path,
		copyOf: f.Copy}, nil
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
	if !stale && ix.Sharer != n.nick() {
		stale = true // (the player has another name now: Sharer)
	}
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
		raw, err := readSound(it.path) // (whole: soundpieces.go)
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

// changedSinceTaken: the file taken in at path is no longer what it was
// then (the player saved over it). Not known as taken: not changed.
func (n *network) changedSinceTaken(path string) bool {
	n.takenMap()
	n.adMu.Lock()
	var t takenFile
	found := false
	for _, e := range n.taken {
		if e.Path == path {
			t, found = e, true
			break
		}
	}
	n.adMu.Unlock()
	if !found {
		return false
	}
	_, err := os.Stat(path)
	return err == nil && !t.still()
}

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
// kind/id. An entry whose file is gone is dropped.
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
		} else if _, err := os.Stat(t.Path); err != nil {
			stale = append(stale, k) // (a file that changed keeps its entry: changedSinceTaken reads it)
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
	return n.keepIncomingBy(kind, raw, from, "")
}

// keepIncomingBy: the same, with who made it in the word of the member that
// handed it over (callItemBy): a member may be holding it for its maker
func (n *network) keepIncomingBy(kind string, raw []byte, from *netMember, madeBy string) (netLibraryItem, error) {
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
	// who made it: the holder's word, else the network's as this Pung heard
	// it, else the holder (who, for a Pung that says nothing, is its maker
	// as far as anyone can tell)
	item.By = who(from)
	if by := n.objectBy(kind, id); by != "" {
		item.By = by
	}
	if madeBy != "" {
		item.By = madeBy
	}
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
			maker = append(cleanTags(s.Pung.Tags), foreignTags(s.Pung.Tags)...) // (a word this Pung does not know is kept, not shown)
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
		// the sound as it was taken, so that a change to it later makes it the
		// player's own (readPresetBy): read back as the store wrote it
		if st, meta, err := n.h.sounds.store.Read(s.Module, name); err == nil && meta != nil {
			meta.TakenState, meta.TakenID = stateHash(st), id
			if by := n.incomingBy(kind, id); by != "the network" {
				meta.TakenMaker = by
			}
			n.h.sounds.store.Save(s.Module, name, st, meta) //nolint:errcheck
		}
		copyAt := ""
		if _, p, err := n.h.sounds.store.find(s.Module, name); err == nil {
			n.markAdopted(p)
			n.markTaken(kind, id, p, name)
			copyAt = p
		}
		n.hold(kind, id, copyAt)
		return name, nil
	case "stack":
		var st stackDoc
		if json.Unmarshal(raw, &st) != nil {
			return "", errors.New("that is not a stack")
		}
		copyAt := ""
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
			markNetCopy(at, id)
			n.markAdopted(at)
			n.markTaken(kind, id, at, st.Name)
			copyAt = at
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
			at := filepath.Join(dir, file+".json")
			if err := writeWhole(at, raw, 0o644); err != nil {
				return "", err
			}
			markNetCopy(at, id)
			n.markAdopted(at)
			n.markTaken(kind, id, at, file)
			copyAt = at
			st.Name = file
		}
		n.hold(kind, id, copyAt)
		return st.Name, nil
	}
	return "", errors.New("stack or preset")
}

// markNetCopy: a stack taken from the network says so in its own file, the
// original's id beside it, so that none of its player's Pungs offers the copy
// as theirs (readStack): the circle carries the file to all of them, and the
// list of what was taken stays on the Pung that took it. A rack saved over it
// is written anew without the mark, and is the player's.
func markNetCopy(path, id string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var doc map[string]json.RawMessage
	if json.Unmarshal(raw, &doc) != nil {
		return
	}
	doc["from_network"], _ = json.Marshal(id)
	doc["taken_sum"], _ = json.Marshal(stackContentSum(raw))
	if out, err := json.MarshalIndent(doc, "", "  "); err == nil {
		writeWhole(path, out, 0o644) //nolint:errcheck
	}
}

// stackContentSum: what a stack holds, without its name and its mark: the
// same after a rename or a save that changed nothing, another after any
// change to what it holds. Read with its numbers as written (UseNumber) and
// written back with its keys in order, so neither spacing nor key order
// counts.
func stackContentSum(raw []byte) string {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc map[string]any
	if dec.Decode(&doc) != nil {
		return ""
	}
	delete(doc, "name")
	delete(doc, "from_network")
	delete(doc, "taken_sum")
	out, err := json.Marshal(doc)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(out)
	return hex.EncodeToString(sum[:])
}

// ---- what is held for its maker ---------------------------------------------
//
// A player who takes something also holds it for the network, as one more
// holder of the SAME object: the bytes as they came, under the id they came
// as, credited to whoever made it. The copy in the player's library is never
// that (it is written anew, and changed it is theirs); without the original
// a taken object lived on its maker's Pungs alone, and a maker who went quiet
// took it out of the network with them (the owner, 2026-12-08: "isn't the
// Move also seeding?"; "we must of course avoid that duplicates are
// reseeded"). So: one object however many hold it (the index counts holders
// by account), the copy never offered as a second one, and what is held goes
// when the player removes the copy (the player decides what their Pung
// holds) or stops sharing that kind.

func (n *network) heldDir() string { return filepath.Join(n.h.dataDir, "network", "held") }

// heldNote: what is kept beside a held object's bytes
type heldNote struct {
	Item netLibraryItem `json:"item"`
	Copy string         `json:"copy"` // the file it became in the library here
}

// hold: the object kind/id, just taken in as the file at copyAt, is held for
// the network from now on. Its bytes move from where they waited.
func (n *network) hold(kind, id, copyAt string) {
	from := filepath.Join(n.incomingDir(), kind, id+".json")
	about := filepath.Join(n.incomingDir(), kind, id+".about")
	defer os.Remove(from)  //nolint:errcheck
	defer os.Remove(about) //nolint:errcheck
	if copyAt == "" || !validSHA(id) {
		return
	}
	var it netLibraryItem
	if raw, err := os.ReadFile(about); err == nil {
		json.Unmarshal(raw, &it) //nolint:errcheck
	}
	it.ID, it.Kind = id, kind
	// its maker, as the network knows the object: the member that handed it
	// over may itself be holding it for somebody
	if by := n.objectBy(kind, id); by != "" {
		it.By = by
	}
	dir := filepath.Join(n.heldDir(), kind)
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	if os.Rename(from, filepath.Join(dir, id+".json")) != nil {
		return
	}
	note, _ := json.Marshal(heldNote{Item: it, Copy: copyAt})
	writeWhole(filepath.Join(dir, id+".about"), note, 0o644) //nolint:errcheck
}

// letGoUnshared: a kind its player stopped sharing, or the network left by
// their word, is gone from this deployment's side of the network: what it held
// for makers is deleted, and what it received and had not taken in (the owner,
// 2026-12-08: "If I opt-out on any of the deployment I expect that the
// received seed list is emptied and the original presets ... are deleted from
// the device"). The player's own library is not touched: a copy they took is
// theirs, and stays marked as its maker's, so it never becomes a second object.
// Nothing comes back by itself when they share again: a take holds again.
//
// Only the player's word counts here (the switches, network_off): a moment in
// which this Pung does not yet know its account (a start, a slow pung.live)
// throws nothing away.
func (n *network) letGoUnshared() {
	if n == nil || n.h == nil || n.h.settings == nil {
		return
	}
	s := n.h.settings.get()
	for _, kind := range []string{"preset", "stack", kindCollection} {
		shared := s.SharePresets
		if kind == "stack" {
			shared = s.ShareStacks
		}
		if shared && !netOff(s) {
			continue
		}
		for _, base := range []string{n.heldDir(), n.incomingDir()} {
			dir := filepath.Join(base, kind)
			if _, err := os.Stat(dir); err != nil {
				continue
			}
			if err := os.RemoveAll(dir); err == nil {
				log.Printf("network: %s no longer shared here: %s let go", kind, filepath.Base(base))
			}
		}
	}
}

// objectBy: who made an object, as this deployment's index heard it
func (n *network) objectBy(kind, id string) string {
	if n.index == nil {
		return ""
	}
	n.index.mu.Lock()
	defer n.index.mu.Unlock()
	if o := n.index.objs[kind+"/"+id]; o != nil && o.By != netIndexName {
		return o.By
	}
	return ""
}

// heldItems: what this deployment holds of kind for its makers, as offered
// items. An object whose copy is gone from the library is let go.
func (n *network) heldItems(kind string, have, copies map[string]bool) []netItem {
	dir := filepath.Join(n.heldDir(), kind)
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []netItem
	for _, f := range files {
		id, ok := strings.CutSuffix(f.Name(), ".about")
		if !ok || !validSHA(id) {
			continue
		}
		p := filepath.Join(dir, id+".json")
		raw, err := os.ReadFile(filepath.Join(dir, f.Name()))
		var note heldNote
		if err != nil || json.Unmarshal(raw, &note) != nil {
			continue
		}
		// held while a copy of it is anywhere in the library, changed or
		// renamed; the player removing it lets the original go too
		if !copies[id] {
			if _, err := os.Stat(note.Copy); note.Copy == "" || err != nil {
				os.Remove(p)                            //nolint:errcheck
				os.Remove(filepath.Join(dir, f.Name())) //nolint:errcheck
			}
			continue
		}
		if have[kind+"/"+id] {
			continue // (the same bytes are offered already: one object, one offer)
		}
		var it netItem
		if kind == "preset" {
			if note.Item.Module == "" || notModule(note.Item.Module) || n.excluded(note.Item.Module) {
				continue
			}
			it, err = n.readPresetAs(p, note.Item.Module, note.Item.By, true)
		} else {
			it, err = n.readStackAs(p, true)
			if err == nil && note.Item.By != "" {
				it.By = note.Item.By
			}
		}
		if err != nil || it.ID != id {
			continue // (bytes that are not the object's are not offered as it)
		}
		if it.By == "" || it.By == n.nick() && note.Item.By != n.nick() {
			it.By = note.Item.By // (never this player's name for what they took)
		}
		it.held = true
		have[kind+"/"+id] = true
		out = append(out, it)
	}
	return out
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

// soundTaken: the object a sound was taken as from the network, where the player took one with that sound (the
// last library scan's word: scanLibrary); "" and false for a sound of the player's own
func (n *network) soundTaken(sound string) (string, bool) {
	if n == nil || sound == "" {
		return "", false
	}
	n.tastedMu.Lock()
	defer n.tastedMu.Unlock()
	id, ok := n.tasted[sound]
	return id, ok
}

// heldSounds: the sounds of the presets held here for their makers, by sound -> object (read through the sums
// cache: a held file never changes)
func (n *network) heldSounds() map[string]string {
	out := map[string]string{}
	dir := filepath.Join(n.heldDir(), "preset")
	files, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, f := range files {
		id, ok := strings.CutSuffix(f.Name(), ".about")
		if !ok || !validSHA(id) {
			continue
		}
		var note heldNote
		raw, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil || json.Unmarshal(raw, &note) != nil || note.Item.Module == "" || notModule(note.Item.Module) {
			continue
		}
		if it, err := n.readPresetAs(filepath.Join(dir, id+".json"), note.Item.Module, note.Item.By, true); err == nil && it.sound != "" {
			out[it.sound] = id
		}
	}
	return out
}
