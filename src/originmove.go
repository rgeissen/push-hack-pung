package main

// originmove.go: on a Move, a preset saved in Schwung is SEEN being made.
//
// Only what was created with the network is offered to other players (origin.go), and on a Push or a computer a
// preset says so itself: Pung saved it. On a Move the player saves in Schwung, whose file knows nothing of Pung -
// and most presets a Move's player has are made exactly there (the owner, 2026-12-13: "I would assume that a lot of
// presets are created in the move - isn't there a smarter way?"). Asking the player is the friction this rule exists
// to avoid. So Pung Sync watches, and nothing of Schwung is changed:
//
//   - WHAT IS IN A SLOT is on disk: Schwung saves each slot of the active Set every few seconds
//     (set_state/<set>/slot_<n>.json: schwungslots.go), with the sound each component holds;
//   - A PRESET SAVED IN SCHWUNG is a new file in presets/<instrument>/, holding that same sound. A file that appears
//     while a slot holds its sound was saved from that slot: made here, by this player. (Seen on the owner's Move,
//     2026-12-13: "Rhodeland2" equalled slot 3's sound on disk 2.8 s before the save and 2.4 s after.) A file that
//     appears with a sound no slot holds was put there - copied in, sent over - and stays with its player;
//   - WHAT IT WAS BUILT ON is Schwung's own word too: a slot's file names the User Preset each component was loaded
//     from or last saved as (user_preset). A preset saved from one that was brought in stays home as well; one
//     saved from something taken from the network is the network's all along. A preset Pung Sync loaded into a slot
//     (its page's press) is noted here, since Schwung's record does not move then.
//
// The file then gets the same note a save in Pung writes (pungMeta.Made, Brought, OnNet), so the player's other
// Pungs know it as this one does.
//
// Vivace keeps a slot's state small: it names its sound by a file and holds the edits on top. A preset saved in
// Schwung is therefore a pointer: to one of Vivace's own sounds (factory/: every Vivace has it), to a file of its
// player's (presets/: stays home, stateLeans), or to a sound that was carried here inside a preset or a stack
// (carried/), which no other Pung has under that name. The witness puts that sound into the preset, as a save in
// Pung does (preset_state), so the preset plays on every Pung; and it knows a carried sound's line only where the
// preset the slot was loaded from holds that very sound. Saved with no edit, from a sound taken from the network,
// it is a copy of its maker's and marked as one (never a second object).
//
// What is NOT seen stays home: a preset saved while Pung Sync did not run, one of a send or master effect (their
// sounds are in no slot's file), and one of an instrument that holds files of its player's on this Move where Pung
// cannot tell their sounds from the instrument's own (Dexed with a cartridge added: its state is the patch itself).

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var (
	witnessEvery = 2 * time.Second
	witnessWait  = 15 * time.Second // Schwung writes a slot's file every five to ten seconds
)

// slotFrom: what a slot's component was loaded from, or last saved as
type slotFrom struct {
	Module  string    `json:"module"`
	Name    string    `json:"name"`                 // the preset of the player's library
	Brought string    `json:"brought,omitempty"`    // why what is saved from it stays with its player
	OnNet   bool      `json:"on_network,omitempty"` // it is, or is built on, something taken from the network
	Sound   string    `json:"sound,omitempty"`      // the sound it carries whole, by its sum (a Vivace preset's)
	Copy    *pungMeta `json:"copy,omitempty"`       // its marks, where it is a copy of a network preset as it came
}

type fileMark struct {
	mod  time.Time
	size int64
}

type moveWitness struct {
	h    *Host
	home string
	root string // the presets: <schwung>/presets
	file string // what is remembered: <data>/origin-slots.json

	mu      sync.Mutex
	set     string
	slotAt  [4]fileMark
	comps   [4][]schwungComp
	rec     map[string]string              // Schwung's record as last read, by set/slot/comp
	from    map[string]*slotFrom           // by set/slot/comp
	seen    map[string]map[string]fileMark // an instrument's preset files as last listed (nil: never)
	waiting map[string]time.Time           // a new file, and when it was first seen
}

func (h *Host) moveWitnessFor(home string) *moveWitness {
	h.witnessOnce.Do(func() {
		if h.sounds == nil || h.sounds.store == nil {
			return
		}
		w := &moveWitness{h: h, home: home, root: h.sounds.store.root, file: filepath.Join(h.dataDir, "origin-slots.json"),
			rec: map[string]string{}, from: map[string]*slotFrom{}, seen: map[string]map[string]fileMark{}, waiting: map[string]time.Time{}}
		if raw, err := os.ReadFile(w.file); err == nil {
			json.Unmarshal(raw, &w.from) //nolint:errcheck
			if w.from == nil {
				w.from = map[string]*slotFrom{}
			}
		}
		h.witness = w
	})
	return h.witness
}

// witnessSaves: the watch, while Pung Sync runs
func (h *Host) witnessSaves(home string, stop <-chan struct{}) {
	w := h.moveWitnessFor(home)
	if w == nil {
		return
	}
	h.originSince() // (the rule is known from the first moment, whatever is saved after)
	t := time.NewTicker(witnessEvery)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case now := <-t.C:
			w.tick(now)
		}
	}
}

func slotKey(set string, slot int, comp string) string {
	return fmt.Sprintf("%s/%d/%s", set, slot, comp)
}

// tick: one look. The slots as Schwung last saved them, the presets of the instruments in them, the files that are
// new, and then Schwung's word on what each component is on.
func (w *moveWitness) tick(now time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	set := schwungActiveSet(w.home)
	if set == "" {
		return
	}
	if set != w.set {
		w.set, w.slotAt, w.comps = set, [4]fileMark{}, [4][]schwungComp{}
	}
	for n := 0; n < 4; n++ {
		p := filepath.Join(w.home, "set_state", set, fmt.Sprintf("slot_%d.json", n))
		fi, err := os.Stat(p)
		if err != nil {
			w.slotAt[n], w.comps[n] = fileMark{}, nil
			continue
		}
		if m := (fileMark{fi.ModTime(), fi.Size()}); m != w.slotAt[n] {
			if b, err := os.ReadFile(p); err == nil {
				if _, _, comps := parseSchwungSlot(b); comps != nil || len(b) < 8 {
					w.slotAt[n], w.comps[n] = m, comps // (a file caught half written parses to nothing: read again)
				}
			}
		}
	}
	mods := map[string]bool{}
	for n := range w.comps {
		for _, c := range w.comps[n] {
			mods[c.Module] = true
		}
	}
	for m := range mods {
		w.list(m, now)
	}
	for p, first := range w.waiting {
		w.judge(p, first, now)
	}
	w.follow()
}

// schwungActiveSet: the id of the Set Schwung plays ("" where it names none)
func schwungActiveSet(home string) string {
	raw, err := os.ReadFile(filepath.Join(home, "active_set.txt"))
	if err != nil {
		return ""
	}
	id, _, _ := strings.Cut(strings.ReplaceAll(string(raw), "\r", ""), "\n")
	id = strings.TrimSpace(id)
	if id == "" || strings.ContainsAny(id, "/\\") || strings.Contains(id, "..") {
		return ""
	}
	return id
}

// list: an instrument's preset files; one that is new, or written anew, waits to be judged. The first look at a
// folder only notes what is there: what was saved while nobody watched was not seen.
func (w *moveWitness) list(module string, now time.Time) {
	dir := filepath.Join(w.root, module)
	files, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			w.seen[module] = map[string]fileMark{} // (no preset of it yet: the first one saved is seen)
		}
		return
	}
	was, known := w.seen[module]
	is := map[string]fileMark{}
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".json") || strings.HasPrefix(f.Name(), ".") {
			continue
		}
		fi, err := f.Info()
		if err != nil {
			continue
		}
		m := fileMark{fi.ModTime(), fi.Size()}
		is[f.Name()] = m
		if known && was[f.Name()] != m {
			p := filepath.Join(dir, f.Name())
			if _, waits := w.waiting[p]; !waits {
				w.waiting[p] = now
			}
		}
	}
	w.seen[module] = is
}

// judge: a new preset file, or one written anew. Where a slot holds its sound it was saved from that slot. A file
// with Pung's note and no slot is Pung's own write (a preset taken, one that came from another Pung, a tag) and is
// passed by; with a slot, Schwung saved over a preset and the sync put its note back (peersync.go, keepPungBlock) -
// or Pung wrote to a preset that is loaded: either way its line is looked at again.
func (w *moveWitness) judge(path string, first, now time.Time) {
	drop := func() { delete(w.waiting, path) }
	late := now.Sub(first) > witnessWait
	raw, err := os.ReadFile(path)
	if err != nil {
		if late || os.IsNotExist(err) {
			drop()
		}
		return
	}
	var doc map[string]json.RawMessage
	if json.Unmarshal(raw, &doc) != nil || len(doc["state"]) == 0 {
		if late {
			drop()
		}
		return
	}
	module := filepath.Base(filepath.Dir(path))
	var m, name string
	json.Unmarshal(doc["module"], &m)  //nolint:errcheck
	json.Unmarshal(doc["name"], &name) //nolint:errcheck
	if (m != "" && m != module) || strings.TrimSpace(name) == "" {
		drop()
		return
	}
	var prev *pungMeta
	if blk, noted := doc["pung"]; noted {
		prev = &pungMeta{}
		json.Unmarshal(blk, prev) //nolint:errcheck
	}
	key := soundKey(doc["state"])
	slot, comp, rec := -1, "", ""
	for n := range w.comps {
		for _, c := range w.comps[n] {
			if slot < 0 && c.Module == module && len(c.State) > 0 && soundKey(c.State) == key {
				slot, comp, rec = n, c.Comp, c.Preset
			}
		}
	}
	if slot < 0 {
		// no slot holds this sound: it was put here, not saved here. (A file with a note that names a sound only
		// this machine has may still be Schwung's save, its slot's file a few seconds behind.)
		if pt := vivacePointerOf(doc["state"]); late || (prev != nil && !(module == pieceModule && pt.root == "carried" && !pt.whole)) {
			drop()
		}
		return
	}
	drop()
	if err := w.stamp(path, doc, prev, module, name, slot, comp, rec); err != nil {
		log.Printf("origin: %s/%s was saved in slot %d, and its note could not be written: %v", module, name, slot+1, err)
	}
}

// stamp: the note of a preset seen being saved in a slot. prev: the note it has already (put back after Schwung
// saved over it): what that says stays said, and what the slot was loaded from is added to it.
func (w *moveWitness) stamp(path string, doc map[string]json.RawMessage, prev *pungMeta, module, name string, slot int, comp, rec string) error {
	fkey := slotKey(w.set, slot, comp)
	from := w.from[fkey]
	if from != nil && from.Module != module {
		from = nil
	}
	meta := &pungMeta{Created: time.Now().UTC().Format(time.RFC3339)}
	wasCopy := false
	if prev != nil {
		c := *prev
		meta = &c
		wasCopy = c.From != nil && c.From.Source == "network" && c.Made == nil
	}
	before, _ := json.Marshal(meta)
	state := doc["state"]
	brought, isCopy, wrote := "", false, false
	if module == pieceModule {
		pt := vivacePointerOf(state)
		switch pt.root {
		case "factory", "presets", "":
			// one of Vivace's own sounds with edits on top, a file of the player's (which the preset leans on:
			// stateLeans), or a state that names no file: nothing of what the slot was loaded from is in it
			from = nil
		case "carried":
			sum := ""
			if b, err := readSound(filepath.Join(schwungModuleDir(w.home, module), filepath.FromSlash(pt.file))); err == nil {
				sum = canonSum(b)
			}
			if from == nil || from.Sound == "" || from.Sound != sum {
				// the slot's preset does not hold this sound (one saved in Schwung before the witness names the
				// file and no more): the preset of the library the sound itself is named after may
				from = nil
				if nm := stateName(state); nm != "" && sum != "" {
					if f := w.fromOf(module, nm); f.Sound == sum {
						from = f
					}
				}
			}
			if from == nil {
				// a sound carried here, and no word of which preset brought it: it stays with its player
				brought = homeFrom
			} else if from.Copy != nil && pt.plain {
				isCopy = true
			}
		}
		if whole := carriedWhole(w.home, module, state); whole != nil {
			state, wrote = whole, true
			doc["state"] = whole
		}
	} else if holdsPlayersFiles(schwungModuleDir(w.home, module), module) {
		brought = homeMixed
	}
	if from != nil && brought == "" {
		brought = from.Brought
	}
	switch {
	case isCopy:
		// the maker's sound as it came, under this name: a copy of theirs, as the copy it was loaded from is
		c := *from.Copy
		meta.From, meta.MakerTags, meta.Maker, meta.TakenID, meta.TakenMaker = c.From, c.MakerTags, c.Maker, c.TakenID, c.TakenMaker
		meta.TakenState = stateHash(stateFromFile(state))
		meta.Made, meta.Brought, meta.OnNet = nil, "", false
	default:
		if meta.Made == nil || !w.h.ownDeployment(meta.Made.By) {
			meta.Made = w.h.madeHere()
		}
		if meta.Brought == "" {
			meta.Brought = brought
		}
		if from != nil {
			meta.OnNet = meta.OnNet || from.OnNet
			// (what it was saved from: never itself - a Save pressed after a Save As writes the file again, and a
			// save over a preset finds the slot on that preset)
			if from.Name != name && (meta.From == nil || wasCopy) {
				meta.From = &soundRef{Source: "user", Name: from.Name}
			}
		}
	}
	b, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	if wrote || string(b) != string(before) || prev == nil {
		doc["pung"] = b
		out, err := json.Marshal(doc)
		if err != nil {
			return err
		}
		if err := writeFileAtomic(path, out); err != nil {
			return err
		}
		if fi, err := os.Stat(path); err == nil && w.seen[module] != nil {
			w.seen[module][filepath.Base(path)] = fileMark{fi.ModTime(), fi.Size()}
		}
		what := "made here"
		switch {
		case isCopy:
			what = "a copy of its maker's sound"
		case meta.Brought != "":
			what = "stays with its player (" + meta.Brought + ")"
		case meta.OnNet || (meta.From != nil && meta.From.Source == "network"):
			what = "made here, on a sound of the network"
		}
		log.Printf("origin: %s/%s was saved in slot %d: %s", module, name, slot+1, what)
		w.h.peersKick() // (the note travels to the player's other Pungs with the file)
	}
	// the slot is on this preset now, whatever Schwung's file says of it until it is next written
	w.rec[fkey] = module + "\x00" + rec
	w.note(fkey, w.fromOf(module, name))
	return nil
}

// follow: Schwung's own word on what each component is on (user_preset), where it moved since the last look. A
// name that is a file still waiting to be judged is left for after its judgement.
func (w *moveWitness) follow() {
	for n := range w.comps {
		for _, c := range w.comps[n] {
			k := slotKey(w.set, n, c.Comp)
			if f := w.from[k]; f != nil && f.Module != c.Module {
				delete(w.from, k) // (another instrument stands there now)
				delete(w.rec, k)
			}
			r := c.Module + "\x00" + c.Preset
			if c.Preset == "" || w.rec[k] == r {
				continue
			}
			waits := false
			for p := range w.waiting {
				waits = waits || filepath.Base(filepath.Dir(p)) == c.Module
			}
			if waits {
				continue
			}
			if _, known := w.rec[k]; !known && w.from[k] != nil && w.from[k].Name == c.Preset {
				w.rec[k] = r // (as remembered from before a restart)
				continue
			}
			w.rec[k] = r
			w.note(k, w.fromOf(c.Module, c.Preset))
		}
	}
}

// loaded: Pung Sync put a preset of the player's library into a slot (schwungslots.go, the page's press)
func (w *moveWitness) loaded(slot int, comp, module, name string) {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	set := schwungActiveSet(w.home)
	if set == "" {
		return
	}
	w.note(slotKey(set, slot, comp), w.fromOf(module, name))
}

// broughtIn: why a stack that holds this slot's component stays with its player ("": it does not): what the
// component was loaded from was brought in
func (w *moveWitness) broughtIn(slot int, comp, module string) string {
	if w == nil {
		return ""
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if f := w.from[slotKey(schwungActiveSet(w.home), slot, comp)]; f != nil && f.Module == module {
		return f.Brought
	}
	return ""
}

func (w *moveWitness) note(key string, f *slotFrom) {
	if f == nil {
		delete(w.from, key)
	} else {
		w.from[key] = f
	}
	if len(w.from) > 400 { // (a Set a slot: old Sets' notes go first, and any is as good as lost when it goes)
		for k := range w.from {
			if !strings.HasPrefix(k, w.set+"/") {
				delete(w.from, k)
			}
		}
	}
	if b, err := json.Marshal(w.from); err == nil {
		writeFileAtomic(w.file, b) //nolint:errcheck
	}
}

// fromOf: a preset of the player's library, as what a sound saved from it will be judged by
func (w *moveWitness) fromOf(module, name string) *slotFrom {
	f := &slotFrom{Module: module, Name: name}
	f.Brought, f.OnNet = w.h.lineage(module, &soundRef{Source: "user", Name: name})
	_, path, err := w.h.sounds.store.find(module, name)
	if err != nil {
		return f
	}
	raw, err := readSound(path)
	if err != nil {
		return f
	}
	var doc struct {
		State json.RawMessage `json:"state"`
		Pung  *pungMeta       `json:"pung"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return f
	}
	if obj := stateObject(doc.State); obj != nil && len(obj["sound"]) > 0 {
		f.Sound = canonSum(obj["sound"])
	}
	if m := doc.Pung; m != nil && m.From != nil && m.From.Source == "network" {
		f.OnNet = true
		if m.TakenState == "" || m.TakenState == stateHash(stateFromFile(doc.State)) {
			c := *m
			f.Copy = &c
		}
	}
	return f
}

// ---- a sound, compared ---------------------------------------------------------------------------------------

// stateObject: a state as an object, where it is one (as it stands, or as text that is one)
func stateObject(state json.RawMessage) map[string]json.RawMessage {
	var obj map[string]json.RawMessage
	if json.Unmarshal(state, &obj) == nil {
		return obj
	}
	var s string
	if json.Unmarshal(state, &s) == nil && json.Unmarshal([]byte(s), &obj) == nil {
		return obj
	}
	return nil
}

// soundKey: a state's sound, for telling two states the same: what a page keeps for itself (ui*) and the sound a
// preset carries whole beside the file it names are not part of it; an object's order and a number's spelling are not
func soundKey(state json.RawMessage) string {
	obj := stateObject(state)
	if obj == nil {
		var s string
		if json.Unmarshal(state, &s) != nil {
			s = string(state)
		}
		sum := sha256.Sum256([]byte(strings.TrimSpace(s)))
		return "t:" + hex.EncodeToString(sum[:])
	}
	for k := range obj {
		if strings.HasPrefix(k, "ui") || k == "sound" {
			delete(obj, k)
		}
	}
	b, _ := json.Marshal(obj)
	return "o:" + canonSum(b)
}

// canonSum: a JSON value's sum, whatever its order and spacing ("" for what is no JSON)
func canonSum(raw []byte) string {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return ""
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// vivacePointer: what a Vivace state names its sound by
type vivacePointer struct {
	root  string // "factory", "presets", "carried" ("": it names no file of those)
	file  string
	plain bool // no edit on top
	whole bool // it carries the sound too
}

func vivacePointerOf(state json.RawMessage) vivacePointer {
	var pt vivacePointer
	obj := stateObject(state)
	if obj == nil {
		return pt
	}
	var file string
	if json.Unmarshal(obj["file"], &file) != nil || file == "" || filepath.IsAbs(file) || strings.Contains(file, "..") {
		return pt
	}
	file = filepath.ToSlash(file)
	for _, r := range []string{"factory", "presets", "carried"} {
		if strings.HasPrefix(file, r+"/") {
			pt.root, pt.file = r, file
		}
	}
	var edits map[string]json.RawMessage
	pt.plain = len(obj["edits"]) == 0 || (json.Unmarshal(obj["edits"], &edits) == nil && len(edits) == 0)
	pt.whole = len(obj["sound"]) > 0 && string(obj["sound"]) != "null"
	return pt
}

// carriedWhole: a Vivace state with the sound it names put in (schwungCarried), in the form it stood in: a state
// kept as text stays text. nil: nothing to put in (one of Vivace's own sounds, a sound already in, a file gone).
func carriedWhole(home, module string, state json.RawMessage) json.RawMessage {
	if vivacePointerOf(state).whole {
		return nil
	}
	whole := schwungCarried(home, module, state)
	if whole == nil {
		return nil
	}
	var s string
	if json.Unmarshal(state, &s) == nil {
		b, err := json.Marshal(string(whole))
		if err != nil {
			return nil
		}
		return b
	}
	return whole
}

// holdsPlayersFiles: the instrument holds, here, files of its player's that its package does not ship (a cartridge
// added to Dexed's banks). Its state is then the patch itself, from whichever bank: a sound saved from it cannot be
// told from one of the instrument's own. (An instrument whose state NAMES the file is judged by that: stateLeans.)
func holdsPlayersFiles(dir, module string) bool {
	if dir == "" {
		return false
	}
	for _, a := range assetSpecs(dir) {
		p := strings.Trim(filepath.ToSlash(a.Path), "/")
		if codeFolder(a) || p == "" || p == "." {
			continue
		}
		files, err := os.ReadDir(filepath.Join(dir, filepath.FromSlash(p)))
		if err != nil {
			continue
		}
		for _, f := range files {
			n := f.Name()
			if strings.HasPrefix(n, ".") {
				continue
			}
			if f.IsDir() {
				if inside, _ := os.ReadDir(filepath.Join(dir, filepath.FromSlash(p), n)); len(inside) > 0 && !ownBank(module, n) {
					return true // (a folder of the player's: a bank)
				}
				continue
			}
			fits := len(a.Extensions) == 0
			for _, e := range a.Extensions {
				fits = fits || strings.HasSuffix(strings.ToLower(n), strings.ToLower(e))
			}
			if fits && !ownBank(module, strings.TrimSuffix(n, filepath.Ext(n))) {
				return true
			}
		}
	}
	return false
}
