package main

// sounds_device.go: a Pung device's sounds (docs/PRESETS.md): which one it
// is, auditioning others with a way back, keeping one, saving, and the HTTP
// API the web page and the Push use.
//
// Every load goes through SetOutside, so Live hears of it (its parameters,
// Push's device view) and the rest of the device is read back once the
// loads stop. A load can take seconds (a ROM swap): loads run one at a time
// off the caller, and the latest request wins.

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// soundLib: the library of every module (one per Pung).
type soundLib struct {
	h      *Host
	store  *soundStore
	quirks map[string]presetQuirk

	namesMu sync.Mutex
	named   map[string]bool // a list whose names were asked of the module (module|list|count)
	// scouted: a list a hidden instance walks or walked (scout.go): when it
	// was last tried, and how often
	scouted map[string]scoutTry
	// onNames: a list's names arrived (read in the background)
	onNames func(d *device)
	// racks: user sounds as racks in Push's browser (sounds_racks.go); nil: none
	racks *soundRacks
	// tagsMu, tagsRead: a preset's tags as its file last said (soundtags.go)
	tagsMu   sync.Mutex
	tagsRead map[string]fileTags
}

func newSoundLib(h *Host, presetsDir string, quirkDirs ...string) *soundLib {
	return &soundLib{h: h, store: &soundStore{root: presetsDir}, quirks: loadPresetQuirks(quirkDirs...)}
}

// devSounds: one device's sound, and the browser's audition.
type devSounds struct {
	mu       sync.Mutex
	current  *soundRef     // the sound it is, as last kept or saved
	hash     string        // the state's hash when it became that sound ("" unknown)
	lineage  *soundLineage // what that sound descends from, as it was then (origin.go); outlives current
	browsing bool
	snapshot string    // the state when the browser opened: what Cancel restores
	target   *soundRef // the latest audition asked for
	applied  *soundRef // the one loaded
	busy     bool
	gen      int // a new browse or a cancel: a load in flight for an older one stops
	lastErr  string
	loading  *soundRef          // the sound being loaded now (the Push's screen says so)
	stopLoad context.CancelFunc // ends a network sound's fetch in flight (Cancel)
}

// errNotLoaded: a load for a browse that ended (Cancel, another browse) before it landed
var errNotLoaded = errors.New("the browse it was for has ended")

func (lib *soundLib) meta(d *device) *compMeta {
	m, ok := findModule(lib.h.modulesDir, d.c.module)
	if !ok {
		return nil
	}
	cm, _ := lib.h.probeMeta(m)
	return cm
}

// activeList: the factory list the device shows now (its mode's, for a
// module with modes), or none.
func (lib *soundLib) activeList(d *device, cm *compMeta) (presetList, bool) {
	lists := factoryLists(cm, lib.quirks[d.c.module])
	if len(lists) == 0 {
		return presetList{}, false
	}
	if cm == nil || cm.ModeParam == "" || len(lists) == 1 {
		return lists[0], true
	}
	mode := ""
	if v, ok := d.s.Get(d.c.component() + ":" + cm.ModeParam); ok {
		v = strings.TrimSpace(v)
		mode = v
		for i, m := range cm.Modes { // a mode answered as its index
			if fmt.Sprint(i) == v {
				mode = m
			}
		}
	}
	for _, l := range lists {
		if strings.EqualFold(l.Mode, mode) {
			return l, true
		}
	}
	return lists[0], true
}

func (lib *soundLib) getter(d *device) func(string) (string, bool) {
	prefix := d.c.component()
	return func(k string) (string, bool) { return d.s.Get(prefix + ":" + k) }
}

// factoryView: where a device's factory list is, and what is known of it.
type factoryView struct {
	Mode     string            `json:"mode,omitempty"`
	Count    int               `json:"count"` // -1: not known yet
	Index    int               `json:"index"` // -1: not known
	Name     string            `json:"name,omitempty"`
	Bank     string            `json:"bank,omitempty"`
	Banks    []bankRow         `json:"banks,omitempty"`
	BankAt   int               `json:"bank_index"` // the chooser's row, -1 none
	Names    map[string]string `json:"names,omitempty"`
	AllNamed bool              `json:"all_named,omitempty"` // every name is known up front
}

func (lib *soundLib) factory(d *device) (*factoryView, presetList, bool) {
	cm := lib.meta(d)
	pl, ok := lib.activeList(d, cm)
	if !ok {
		return nil, pl, false
	}
	get := lib.getter(d)
	fv := &factoryView{Mode: pl.Mode, Count: -1, Index: -1, BankAt: -1}
	if n, ok := pl.count(get); ok {
		fv.Count = n
	}
	if v, ok := get(pl.List); ok {
		if i, ok := pl.currentIndex(v); ok {
			fv.Index = i
		}
	}
	if pl.Name != "" {
		if v, ok := get(pl.Name); ok && !isSentinelName(v) {
			fv.Name = strings.TrimSpace(v)
		}
	}
	if pl.BankItems != "" {
		if raw, ok := get(pl.BankItems); ok {
			fv.Banks = parseBankRows(raw)
		}
		if v, ok := get(pl.BankSelect); ok && !pl.Jump {
			if i, ok := (presetList{}).currentIndex(v); ok {
				fv.BankAt = i
				for _, r := range fv.Banks {
					if r.Index == i {
						fv.Bank = r.Name
					}
				}
			}
		}
	}
	bn := pl.BankName
	if bn == "" {
		bn = "bank_name" // Schwung's "unified" bank keys (sf2, dexed, obxd, minijv, ...)
	}
	if v, ok := get(bn); ok && fv.Bank == "" && !isSentinelName(v) {
		fv.Bank = strings.TrimSpace(v)
	}
	// names: what the module can say, else what Pung has heard
	if len(pl.Options) > 0 {
		fv.AllNamed = true
		fv.Names = map[string]string{}
		for i, o := range pl.Options {
			fv.Names[fmt.Sprint(i)] = o
		}
	} else {
		key := lib.listBank(pl, fv)
		ix := lib.store.Index(d.c.module)
		if fv.Count > 0 && len(ix.Names[namesKey(key)]) < fv.Count && lib.fillNames(d, pl, fv, key) {
			ix = lib.store.Index(d.c.module)
		}
		fv.Names = ix.Names[namesKey(key)]
		fv.AllNamed = fv.Count > 0 && len(fv.Names) >= fv.Count
		if fv.Index >= 0 && fv.Name != "" {
			lib.learn(d.c.module, key, fv.Index, fv.Name)
		}
	}
	return fv, pl, true
}

// fillNames asks the module for a list's names without playing a sound,
// once per list (and length): a bulk read now (true: they are in the
// index), else one read per sound in the background (onNames when done). A
// module's answer is used only where it names the current sound as the
// module itself does: a key it does not mean as a name is never trusted.
func (lib *soundLib) fillNames(d *device, pl presetList, fv *factoryView, key string) bool {
	tag := fmt.Sprintf("%s|%s|%d", d.c.module, key, fv.Count)
	lib.namesMu.Lock()
	if lib.named == nil {
		lib.named = map[string]bool{}
	}
	done := lib.named[tag]
	lib.namesMu.Unlock()
	if done {
		return false
	}
	// marked once the names are in, or on their way: a module still loading
	// answers nothing, and is asked again next time
	mark := func() {
		lib.namesMu.Lock()
		lib.named[tag] = true
		lib.namesMu.Unlock()
	}
	get := lib.getter(d)
	agrees := func(name string) bool {
		return fv.Index < 0 || fv.Name == "" || strings.TrimSpace(name) == fv.Name
	}
	if pl.Bulk != "" {
		if raw, ok := get(pl.Bulk); ok {
			var names []string
			if json.Unmarshal([]byte(raw), &names) == nil && len(names) == fv.Count &&
				(fv.Index < 0 || fv.Index >= len(names) || agrees(names[fv.Index])) {
				lib.storeNames(d.c.module, key, 0, names)
				mark()
				return true
			}
		}
	}
	if pl.NameAt == "" || fv.Index < 0 || fv.Name == "" {
		lib.scoutSoon(d, pl, fv, key, tag)
		return false
	}
	if n, ok := pl.nameAt(fv.Index, get); !ok || !agrees(n) {
		lib.scoutSoon(d, pl, fv, key, tag)
		return false
	}
	mark()
	go func() {
		const chunk = 256
		for first := 0; first < fv.Count; first += chunk {
			var names []string
			for i := first; i < min(first+chunk, fv.Count); i++ {
				n, _ := pl.nameAt(i, get)
				names = append(names, n)
			}
			lib.storeNames(d.c.module, key, first, names)
		}
		if lib.onNames != nil {
			lib.onNames(d)
		}
	}()
	return false
}

type scoutTry struct {
	at    time.Time
	tries int
	busy  bool
}

// scoutSoon: the module names only the sound it has loaded, so a hidden
// instance walks the list (scout.go), in the background, once. Only a list
// whose current sound is known is walked: that is what the walk is checked
// against.
func (lib *soundLib) scoutSoon(d *device, pl presetList, fv *factoryView, key, tag string) {
	if pl.Name == "" || fv.Count <= 0 || fv.Count > scoutMaxCount || fv.Index < 0 || fv.Name == "" {
		return
	}
	lib.namesMu.Lock()
	if lib.scouted == nil {
		lib.scouted = map[string]scoutTry{}
	}
	t := lib.scouted[tag]
	if t.busy || t.tries >= scoutTries || (t.tries > 0 && time.Since(t.at) < scoutRetry) {
		lib.namesMu.Unlock()
		return
	}
	t.busy, t.tries, t.at = true, t.tries+1, time.Now()
	lib.scouted[tag] = t
	lib.namesMu.Unlock()
	view := *fv
	go func() {
		ok := lib.scout(d, pl, &view, key)
		lib.namesMu.Lock()
		t := lib.scouted[tag]
		t.busy, t.at = false, time.Now()
		if ok {
			t.tries = scoutTries // done: the index has them now
		}
		lib.scouted[tag] = t
		lib.namesMu.Unlock()
		if ok && lib.onNames != nil {
			lib.onNames(d)
		}
	}()
}

func (lib *soundLib) storeNames(module, key string, first int, names []string) {
	lib.store.Update(module, func(ix *soundIndex) { //nolint:errcheck
		for i, n := range names {
			ix.learnName(key, first+i, n)
		}
	})
}

// listBank: the bank a list's names are kept under. A bank chooser's bank
// changes the list; a bank that is only a name for part of one list (Mini-JV:
// one list of 4,133 across Preset A, B, ...) does not, and is not part of it.
func (lib *soundLib) listBank(pl presetList, fv *factoryView) string {
	key := pl.Mode
	if (pl.BankItems != "" && !pl.Jump) || len(pl.BankKeys) > 0 {
		key += "|" + fv.Bank
	}
	return key
}

func (lib *soundLib) learn(module, bank string, index int, name string) {
	ix := lib.store.Index(module)
	if ix.nameOf(bank, index) == strings.TrimSpace(name) || isSentinelName(name) {
		return
	}
	lib.store.Update(module, func(ix *soundIndex) { ix.learnName(bank, index, name) }) //nolint:errcheck
}

// state reads the device's state, refusing a read that did not answer.
func (lib *soundLib) state(d *device) (string, error) {
	v, ok := d.s.Get(d.c.component() + ":state")
	if !ok {
		return "", errors.New("the instrument did not give its state")
	}
	return v, nil
}

// Open starts browsing: what the device is now is what Cancel restores.
func (lib *soundLib) Open(d *device) error {
	st, err := lib.state(d)
	if err != nil {
		return err
	}
	d.snd.mu.Lock()
	defer d.snd.mu.Unlock()
	d.snd.browsing, d.snd.snapshot, d.snd.target, d.snd.applied = true, st, nil, nil
	d.snd.gen++
	return nil
}

// Try auditions a sound: it is loaded once the loads before it are done,
// and only the latest asked for is.
func (lib *soundLib) Try(d *device, r soundRef) {
	d.snd.mu.Lock()
	defer d.snd.mu.Unlock()
	rr := r
	d.snd.target = &rr
	if !d.snd.busy {
		d.snd.busy = true
		go lib.loadLoop(d, d.snd.gen)
	}
}

func (lib *soundLib) loadLoop(d *device, gen int) {
	for {
		d.snd.mu.Lock()
		t := d.snd.target
		if d.snd.gen != gen || t == nil || (d.snd.applied != nil && t.same(*d.snd.applied) && t.Bank == d.snd.applied.Bank) {
			d.snd.busy = false
			d.snd.mu.Unlock()
			return
		}
		d.snd.loading = t
		d.snd.mu.Unlock()
		err := lib.load(d, *t, gen)
		d.snd.mu.Lock()
		d.snd.loading = nil
		if d.snd.gen == gen {
			d.snd.applied = t
			d.snd.lastErr = ""
			if err != nil {
				d.snd.lastErr = err.Error()
			}
		}
		d.snd.mu.Unlock()
	}
}

// load puts a sound into the device (blocking: the module may take its time). It lands only while its browse is the
// current one (gen): Cancel, or another browse, after it began and before it landed left it to land all the same, over
// the sound Cancel had just put back (a network sound takes up to 20 s: the review of 2026-12-09)
func (lib *soundLib) load(d *device, r soundRef, gen int) error {
	prefix := d.c.component()
	// set: the state put in, under the browse's lock, only while this browse is still the one
	set := func(key, val string) error {
		d.snd.mu.Lock()
		defer d.snd.mu.Unlock()
		if d.snd.gen != gen {
			return errNotLoaded
		}
		d.SetOutside(key, val)
		d.s.follow.Load().selected(prefix) // a sound may be other controls (follow.go), whatever its list is called
		return nil
	}
	switch r.Source {
	case "user":
		st, _, err := lib.store.Read(d.c.module, r.Name)
		if err != nil {
			return err
		}
		if _, path, e := lib.store.find(d.c.module, r.Name); e == nil && lib.h.sleepingFile(path) {
			return errors.New(whySleeping)
		}
		return set(prefix+":state", st)
	case "network":
		// a sound of the open instrument network, played before anything is
		// decided about it (netsounds.go). Nothing is written to the
		// player's library by hearing it.
		if lib.h == nil || lib.h.netw == nil {
			return errors.New("this Pung has no network")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		d.snd.mu.Lock()
		d.snd.stopLoad = cancel // (Cancel ends the fetch)
		d.snd.mu.Unlock()
		st, _, err := lib.h.netw.netSoundState(ctx, d.c.module, r.Name)
		if err != nil {
			return err
		}
		return set(prefix+":state", st)
	case "factory":
		cm := lib.meta(d)
		pl, ok := lib.activeList(d, cm)
		if !ok {
			return errors.New("this module has no factory presets")
		}
		if pl.BankItems != "" && !pl.Jump && r.Bank != "" {
			fv, _, _ := lib.factory(d)
			if fv != nil && fv.Bank != r.Bank {
				for _, row := range fv.Banks {
					if row.Name == r.Bank {
						d.SetOutside(prefix+":"+pl.BankSelect, fmt.Sprint(row.Index))
					}
				}
			}
		}
		if err := set(prefix+":"+pl.List, pl.value(r.Index)); err != nil {
			return err
		}
		if pl.Name != "" {
			if v, ok := d.s.Get(prefix + ":" + pl.Name); ok && !isSentinelName(v) {
				fv := &factoryView{Bank: r.Bank}
				lib.learn(d.c.module, lib.listBank(pl, fv), r.Index, v)
			}
		}
		return nil
	}
	return fmt.Errorf("no source %q", r.Source)
}

// Keep ends browsing on the sound auditioned (or loads r and keeps it).
func (lib *soundLib) Keep(d *device, r *soundRef) error {
	if r != nil {
		lib.Try(d, *r)
	}
	// the last audition must be in before its state is the sound's: as long as a network sound's fetch may take (20 s),
	// or the sound kept is the one before it (the review of 2026-12-09: it was 5 s)
	for i := 0; i < 1000; i++ {
		d.snd.mu.Lock()
		busy := d.snd.busy
		d.snd.mu.Unlock()
		if !busy {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	d.snd.mu.Lock()
	kept := d.snd.applied
	if kept == nil {
		kept = d.snd.target
	}
	d.snd.browsing, d.snd.snapshot = false, ""
	d.snd.gen++
	d.snd.mu.Unlock()
	if kept == nil {
		return nil
	}
	k := *kept
	if k.Source == "network" {
		// kept: a stranger's sound becomes one of the player's own, under
		// its own name, and is not offered back (netsounds.go)
		if lib.h != nil && lib.h.netw != nil {
			if name, err := lib.h.netw.netSoundKeep(k.Name); err == nil {
				k = soundRef{Source: "user", Name: name}
			} else {
				k.Name = k.Label
			}
		}
	}
	if k.Source == "factory" {
		if fv, _, ok := lib.factory(d); ok && fv.Name != "" {
			k.Name = fv.Name
		}
	}
	lib.becomes(d, k)
	lib.store.Update(d.c.module, func(ix *soundIndex) { ix.addRecent(k) }) //nolint:errcheck
	return nil
}

// becomes: the device is this sound now (its hash, for "edited").
func (lib *soundLib) becomes(d *device, r soundRef) {
	h := ""
	if st, err := lib.state(d); err == nil {
		h = stateHash(st)
	}
	lin := &soundLineage{}
	if lib.h != nil {
		lin.Brought, lin.Net = lib.h.lineage(d.c.module, &r)
		if takesFiles(lib.h.playerSpecs(d.c.module)) {
			_, lin.At = soundPlace(lib, d)
		}
	}
	d.snd.mu.Lock()
	d.snd.current, d.snd.hash, d.snd.lineage = &r, h, lin
	d.snd.mu.Unlock()
}

// place: the bank the device's instrument stands in, and that with the sound's number ("": it does not say)
func (lib *soundLib) place(d *device) (bank, at string) {
	pl, ok := lib.activeList(d, lib.meta(d))
	if !ok {
		return "", ""
	}
	get, index := lib.getter(d), -1
	if v, ok := get(pl.List); ok {
		if i, ok := pl.currentIndex(v); ok {
			index = i
		}
	}
	if pl.BankItems != "" && !pl.Jump {
		rows, _ := get(pl.BankItems)
		v, _ := get(pl.BankSelect)
		if i, ok := (presetList{}).currentIndex(v); ok {
			for _, r := range parseBankRows(rows) {
				if r.Index == i {
					bank = r.Name
				}
			}
		}
	}
	if bank == "" {
		key := pl.BankName
		if key == "" {
			key = "bank_name" // (as in factory)
		}
		if v, ok := get(key); ok && !isSentinelName(v) {
			bank = strings.TrimSpace(v)
		}
	}
	if bank == "" && index < 0 {
		return "", ""
	}
	return bank, fmt.Sprintf("%s|%d", bank, index)
}

// Cancel ends browsing and puts back the sound from before it.
func (lib *soundLib) Cancel(d *device) {
	d.snd.mu.Lock()
	snap, was := d.snd.snapshot, d.snd.browsing
	// nothing auditioned: nothing to put back (a reload of the same state
	// is a whole sound load: Mini-JV, JE-8086)
	tried := d.snd.target != nil || d.snd.applied != nil
	d.snd.browsing, d.snd.snapshot, d.snd.target, d.snd.applied = false, "", nil, nil
	d.snd.gen++
	if d.snd.stopLoad != nil {
		d.snd.stopLoad() // (a network sound still on its way: it never lands)
		d.snd.stopLoad = nil
	}
	d.snd.mu.Unlock()
	if was && tried && snap != "" {
		d.SetOutside(d.c.component()+":state", snap)
	}
}

// savedState: what a preset of the player's keeps. An instrument whose state only names its sound (Vivace: a
// .vital file and the edits on top, so that the state Live keeps stays small) may give a state that carries the
// sound itself (preset_state): that is what a preset keeps, so that it plays the same on a Pung that does not
// have the file, the player's other Pungs and the network's. Any other answer is the plain state (an instrument
// that does not know the key). The owner, 2026-12-07: a Vivace preset on the network named a file only its
// maker had, and played another sound everywhere else.
func savedState(get func(string) (string, bool), comp string) (string, error) {
	if v, ok := get(comp + ":preset_state"); ok {
		if t := strings.TrimSpace(v); strings.HasPrefix(t, "{") && json.Valid([]byte(t)) {
			return t, nil
		}
	}
	v, ok := get(comp + ":state")
	if !ok {
		return "", errors.New("the instrument did not give its state")
	}
	return v, nil
}

// SaveAs keeps the device's sound as a new user sound.
func (lib *soundLib) SaveAs(d *device, name string) (string, error) {
	st, err := savedState(d.s.Get, d.c.component())
	if err != nil {
		return "", err
	}
	d.snd.mu.Lock()
	from := d.snd.current
	d.snd.mu.Unlock()
	if strings.TrimSpace(name) == "" {
		name = lib.suggestName(d, from)
	}
	meta := &pungMeta{Created: time.Now().UTC().Format(time.RFC3339)}
	if from != nil {
		f := *from
		meta.From = &f
	}
	// saved here, by its player: and whether what it was saved from was brought in or came from the network (origin.go)
	meta.Made = lib.h.madeHere()
	meta.Brought, meta.OnNet = lib.h.deviceLineage(d)
	// a sound saved from one its player keeps for their own Pungs is kept the same way: what is made of a thing
	// that was held back is not given to everybody by being saved under another name (keepfor.go)
	if from != nil && from.Source == "user" {
		if _, was, err := lib.store.Read(d.c.module, from.Name); err == nil && was != nil && was.For == forMine {
			meta.For = forMine
		}
	}
	got, err := lib.store.SaveAs(d.c.module, name, st, meta)
	lib.h.peersKick() // (the player's own presets are their other deployments' at once: ownFolders)
	if err != nil {
		return "", err
	}
	go lib.SyncRacks(d.c.module)
	r := soundRef{Source: "user", Name: got}
	lib.becomes(d, r)
	lib.store.Update(d.c.module, func(ix *soundIndex) { ix.addRecent(r) }) //nolint:errcheck
	return got, nil
}

// suggestName: what Save As proposes: the sound it came from, else the
// module and the date. (The store adds " 2" where that is taken.)
func (lib *soundLib) suggestName(d *device, from *soundRef) string {
	if from != nil && from.Name != "" {
		return from.Name
	}
	return d.c.Name + " " + time.Now().Format("2006-01-02")
}

// Save overwrites the user sound the device is (only a user sound).
func (lib *soundLib) Save(d *device) error {
	d.snd.mu.Lock()
	cur := d.snd.current
	d.snd.mu.Unlock()
	if cur == nil || cur.Source != "user" {
		return errors.New("only a preset of yours can be saved over; use Save As")
	}
	st, err := savedState(d.s.Get, d.c.component())
	if err != nil {
		return err
	}
	_, meta, _ := lib.store.Read(d.c.module, cur.Name)
	meta = lib.h.savedOver(d, meta) // (origin.go)
	if err := lib.store.Save(d.c.module, cur.Name, st, meta); err != nil {
		lib.h.peersKick() // (the player's own presets are their other deployments' at once: ownFolders)
		return err
	}
	go lib.SyncRacks(d.c.module)
	lib.becomes(d, *cur)
	return nil
}

// Edited: the device's state is no longer the sound it became.
func (lib *soundLib) Edited(d *device) bool {
	d.snd.mu.Lock()
	h, cur := d.snd.hash, d.snd.current
	d.snd.mu.Unlock()
	if cur == nil || h == "" {
		return false
	}
	st, err := lib.state(d)
	return err == nil && stateHash(st) != h
}

// Rename gives a user sound another name; the index and the device follow.
func (lib *soundLib) Rename(d *device, name, to string) (string, error) {
	got, err := lib.store.Rename(d.c.module, name, to)
	lib.h.peersKick() // (the player's own presets are their other deployments' at once: ownFolders)
	if err != nil {
		return "", err
	}
	lib.store.Update(d.c.module, func(ix *soundIndex) { ix.renameUser(name, got) }) //nolint:errcheck
	go lib.SyncRacks(d.c.module)
	d.snd.mu.Lock()
	if c := d.snd.current; c != nil && c.Source == "user" && c.Name == name {
		c.Name = got
	}
	d.snd.mu.Unlock()
	return got, nil
}

// Delete removes a user sound; as on Move, it is no longer the device's.
func (lib *soundLib) Delete(d *device, name string) error {
	if err := lib.store.Delete(d.c.module, name); err != nil {
		lib.h.peersKick() // (the player's own presets are their other deployments' at once: ownFolders)
		return err
	}
	lib.store.Update(d.c.module, func(ix *soundIndex) { ix.forgetUser(name) }) //nolint:errcheck
	go lib.SyncRacks(d.c.module)
	d.snd.mu.Lock()
	if c := d.snd.current; c != nil && c.Source == "user" && c.Name == name {
		d.snd.current, d.snd.hash = nil, ""
	}
	d.snd.mu.Unlock()
	return nil
}

// Settled: a sound chosen outside the browser (the jog wheel's quick step)
// is the device's sound now, once its loads stopped.
func (lib *soundLib) Settled(d *device, r soundRef) {
	lib.becomes(d, r)
	lib.store.Update(d.c.module, func(ix *soundIndex) { ix.addRecent(r) }) //nolint:errcheck
}

// Compare loads the sound from before the browser (a) or the auditioned one
// again (b).
func (lib *soundLib) Compare(d *device, before bool) {
	d.snd.mu.Lock()
	snap, target := d.snd.snapshot, d.snd.target
	if !before {
		d.snd.applied = nil // the audition is loaded again, though it was the last one
	}
	d.snd.mu.Unlock()
	if before {
		if snap != "" {
			d.SetOutside(d.c.component()+":state", snap)
		}
		return
	}
	if target != nil {
		lib.Try(d, *target)
	}
}

// SetBank picks a factory list's bank (a row of its bank chooser).
func (lib *soundLib) SetBank(d *device, index int) error {
	pl, ok := lib.activeList(d, lib.meta(d))
	if !ok || pl.BankSelect == "" {
		return errors.New("this module's presets have no banks")
	}
	d.SetOutside(d.c.component()+":"+pl.BankSelect, fmt.Sprint(index))
	return nil
}

// Export: a module's user sounds as a zip of Schwung's preset files, the
// folder Move keeps (and so importable on a Move as it is).
func (lib *soundLib) Export(module string) ([]byte, int, error) {
	list, err := lib.store.List(module)
	if err != nil {
		return nil, 0, err
	}
	dir, _ := lib.store.dir(module)
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, s := range list {
		raw, err := readSound(filepath.Join(dir, s.File)) // (whole: soundpieces.go)
		if err != nil {
			continue
		}
		w, err := z.Create(module + "/" + s.File)
		if err != nil {
			return nil, 0, err
		}
		w.Write(raw) //nolint:errcheck // a bytes.Buffer
	}
	if err := z.Close(); err != nil {
		return nil, 0, err
	}
	return b.Bytes(), len(list), nil
}

// Import adds sounds from Schwung preset files: one .json, or a zip of them
// (an export, or a Move's presets folder). A sound for another module is
// left out, and a name already taken gets a number: nothing is overwritten.
func (lib *soundLib) Import(module string, data []byte) (added []string, skipped []string, err error) {
	one := func(name string, raw []byte) {
		var doc struct {
			Name   string          `json:"name"`
			Module string          `json:"module"`
			State  json.RawMessage `json:"state"`
			Pung   *pungMeta       `json:"pung"`
		}
		if json.Unmarshal(raw, &doc) != nil || doc.State == nil {
			skipped = append(skipped, name+": not a preset file")
			return
		}
		if doc.Module != "" && doc.Module != module {
			skipped = append(skipped, name+": a sound for "+doc.Module)
			return
		}
		n := doc.Name
		if n == "" {
			n = strings.TrimSuffix(filepath.Base(name), ".json")
		}
		got, err := lib.store.SaveAs(module, n, stateFromFile(doc.State), lib.h.broughtIn(doc.Pung))
		if err != nil {
			skipped = append(skipped, name+": "+err.Error())
			return
		}
		added = append(added, got)
	}
	defer func() {
		if len(added) > 0 {
			lib.h.peersKick() // (imported sounds are the player's own: their other deployments' at once, as a save is; it waited a minute, 2026-12-03)
		}
	}()
	if zr, zerr := zip.NewReader(bytes.NewReader(data), int64(len(data))); zerr == nil {
		for _, f := range zr.File {
			base := filepath.Base(f.Name)
			if f.FileInfo().IsDir() || !strings.HasSuffix(base, ".json") || strings.HasPrefix(base, ".") || f.UncompressedSize64 > 16<<20 {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				continue
			}
			raw, _ := io.ReadAll(io.LimitReader(rc, 16<<20))
			rc.Close()
			one(f.Name, raw)
		}
		if len(added) > 0 {
			go lib.SyncRacks(module)
		}
		return added, skipped, nil
	}
	if !json.Valid(data) {
		return nil, nil, errors.New("not a preset file or a zip of them")
	}
	one("preset.json", data)
	if len(added) > 0 {
		go lib.SyncRacks(module)
	}
	return added, skipped, nil
}

// ---- the web API ------------------------------------------------------------

type soundsView struct {
	Module     string        `json:"module"`
	Current    *soundRef     `json:"current"`
	Edited     bool          `json:"edited"`
	Browsing   bool          `json:"browsing"`
	Applied    *soundRef     `json:"applied,omitempty"` // the sound auditioned, while browsing
	Loading    bool          `json:"loading"`
	Error      string        `json:"error,omitempty"`
	HasState   bool          `json:"has_state"` // user sounds are possible
	Factory    *factoryView  `json:"factory,omitempty"`
	User       []userRow     `json:"user"`
	Banks      []userBankRow `json:"banks"` // the player's own banks (sounds_store.go)
	Unfiled    int           `json:"unfiled"`
	Asleep     int           `json:"asleep,omitempty"` // of them, how many the network gave (netdormant.go)
	Favourites []soundRef    `json:"favourites"`
	Recent     []soundRef    `json:"recent"`
	// FactoryTags, FactoryNot: the player's word on factory sounds, by
	// factoryTagKey (soundtags.go): what the Push's browser filters on
	FactoryTags map[string][]string `json:"-"`
	FactoryNot  map[string][]string `json:"-"`
}

type userRow struct {
	Name string `json:"name"`
	Fav  bool   `json:"fav,omitempty"`
	Bank string `json:"bank,omitempty"` // the player's own bank it is in
	// Tags: every tag it has, the player's, its maker's and Pung's suggestions
	// (what a filter matches); Tagged: each with where it came from (soundtags.go)
	Tags   []string      `json:"tags,omitempty"`
	Tagged []soundTagRow `json:"tagged,omitempty"`
	// Asleep: it came from the open instrument network, which this
	// deployment has left. It is here, it is not deleted, and it plays
	// again the moment its player rejoins (netdormant.go).
	Asleep bool `json:"asleep,omitempty"`
	// Made: who made it, where that is not this player: a preset taken from the network whose sound is as it
	// came, its maker's (the list's "Made by"; the owner, 2026-12-08). Changed, or the player's own: nothing here.
	Made *userMade `json:"made,omitempty"`
	// Share: whether other players are offered it, and why not where they are not (the list's "Network":
	// soundtags.go, shareOf; only what was created with the network is: origin.go)
	Share    string `json:"share,omitempty"`
	ShareWhy string `json:"share_why,omitempty"`
}

type userMade struct {
	By  string `json:"by,omitempty"` // its maker, where known
	Net bool   `json:"net"`          // taken from the network
	ID  string `json:"id,omitempty"` // the object it is on the network (its recording: clipstore.go)
}

// userBankRow: one of the player's own banks, as a browser shows it
type userBankRow struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func (lib *soundLib) View(d *device) soundsView {
	v := soundsView{Module: d.c.module, User: []userRow{}}
	v.Factory, _, _ = lib.factory(d)
	_, err := lib.state(d)
	v.HasState = err == nil
	ix := lib.store.Index(d.c.module)
	v.Banks = []userBankRow{}
	if list, err := lib.store.List(d.c.module); err == nil {
		for _, s := range list {
			bank := ix.bankOf(s.Name)
			if bank == "" {
				v.Unfiled++
			}
			asleep := false
			if _, path, err := lib.store.find(d.c.module, s.Name); err == nil {
				asleep = lib.h.sleepingFile(path)
			}
			if asleep {
				v.Asleep++
			}
			tagged := lib.userTags(d.c.module, s.Name, ix)
			row := userRow{Name: s.Name, Fav: ix.isFavourite(soundRef{Source: "user", Name: s.Name}),
				Bank: bank, Tags: tagsAll(tagged), Tagged: tagged, Asleep: asleep}
			// (what stays with its player says so in the device's own list too: sounds_view.go; origin.go)
			if share, why := lib.shareOf(d.c.module, s.Name, nil); share == "home" {
				row.Share, row.ShareWhy = share, why
			}
			v.User = append(v.User, row)
		}
		have := map[string]int{}
		for _, u := range v.User {
			have[u.Bank]++
		}
		for _, b := range ix.Banks {
			v.Banks = append(v.Banks, userBankRow{Name: b.Name, Count: have[b.Name]})
		}
	}
	v.Favourites, v.Recent = ix.Favourites, ix.Recent
	v.FactoryTags, v.FactoryNot = ix.Tags, ix.NotTags
	if v.Favourites == nil {
		v.Favourites = []soundRef{}
	}
	if v.Recent == nil {
		v.Recent = []soundRef{}
	}
	v.Edited = lib.Edited(d)
	d.snd.mu.Lock()
	v.Current, v.Browsing, v.Loading, v.Error = d.snd.current, d.snd.browsing, d.snd.busy, d.snd.lastErr
	if d.snd.browsing {
		v.Applied = d.snd.applied
	}
	d.snd.mu.Unlock()
	return v
}

func (lib *soundLib) routes(mux *http.ServeMux) {
	h := lib.h
	body := func(r *http.Request, v any) error {
		return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(v)
	}
	dev := func(w http.ResponseWriter, r *http.Request) (*device, bool) { return h.deviceFromPath(w, r) }
	done := func(w http.ResponseWriter, d *device, err error) {
		if err != nil {
			fail(w, 400, "%v", err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "sounds": lib.View(d)})
	}
	mux.HandleFunc("GET /api/devices/{n}/sounds", func(w http.ResponseWriter, r *http.Request) {
		if d, ok := dev(w, r); ok {
			done(w, d, nil)
		}
	})
	mux.HandleFunc("POST /api/devices/{n}/sounds/browse", func(w http.ResponseWriter, r *http.Request) {
		if d, ok := dev(w, r); ok {
			done(w, d, lib.Open(d))
		}
	})
	mux.HandleFunc("POST /api/devices/{n}/sounds/try", func(w http.ResponseWriter, r *http.Request) {
		d, ok := dev(w, r)
		if !ok {
			return
		}
		var ref soundRef
		// a sound of the network is heard the same way, by its id, before anything
		// is decided about it (a deployment's page, network.js: Play)
		if body(r, &ref) != nil || (ref.Source != "factory" && ref.Source != "user" && ref.Source != "network") ||
			(ref.Source == "network" && !validSHA(ref.Name)) {
			fail(w, 400, `body must be a sound: {"source":"factory","index":5}, {"source":"user","name":"..."} or {"source":"network","name":"<id>"}`)
			return
		}
		d.snd.mu.Lock()
		browsing := d.snd.browsing
		d.snd.mu.Unlock()
		if !browsing {
			if err := lib.Open(d); err != nil {
				done(w, d, err)
				return
			}
		}
		lib.Try(d, ref)
		writeJSON(w, 200, map[string]any{"ok": true})
	})
	mux.HandleFunc("POST /api/devices/{n}/sounds/keep", func(w http.ResponseWriter, r *http.Request) {
		d, ok := dev(w, r)
		if !ok {
			return
		}
		var ref *soundRef
		var b soundRef
		if body(r, &b) == nil && b.Source != "" {
			ref = &b
		}
		done(w, d, lib.Keep(d, ref))
	})
	mux.HandleFunc("POST /api/devices/{n}/sounds/cancel", func(w http.ResponseWriter, r *http.Request) {
		if d, ok := dev(w, r); ok {
			lib.Cancel(d)
			done(w, d, nil)
		}
	})
	mux.HandleFunc("POST /api/devices/{n}/sounds/save", func(w http.ResponseWriter, r *http.Request) {
		d, ok := dev(w, r)
		if !ok {
			return
		}
		var b struct {
			Name string `json:"name"`
			As   bool   `json:"as"`
		}
		body(r, &b) //nolint:errcheck // an empty body: Save, or Save As with the suggested name
		if b.As || b.Name != "" {
			_, err := lib.SaveAs(d, b.Name)
			done(w, d, err)
			return
		}
		done(w, d, lib.Save(d))
	})
	mux.HandleFunc("POST /api/devices/{n}/sounds/fav", func(w http.ResponseWriter, r *http.Request) {
		d, ok := dev(w, r)
		if !ok {
			return
		}
		var ref soundRef
		if body(r, &ref) != nil || ref.Source == "" {
			fail(w, 400, "body must be a sound")
			return
		}
		done(w, d, lib.store.Update(d.c.module, func(ix *soundIndex) { ix.toggleFavourite(ref) }))
	})
	mux.HandleFunc("POST /api/devices/{n}/sounds/rename", func(w http.ResponseWriter, r *http.Request) {
		d, ok := dev(w, r)
		if !ok {
			return
		}
		var b struct{ Name, To string }
		if body(r, &b) != nil || b.Name == "" || strings.TrimSpace(b.To) == "" {
			fail(w, 400, `body must be {"name":...,"to":...}`)
			return
		}
		_, err := lib.Rename(d, b.Name, b.To)
		done(w, d, err)
	})
	mux.HandleFunc("POST /api/devices/{n}/sounds/bank", func(w http.ResponseWriter, r *http.Request) {
		d, ok := dev(w, r)
		if !ok {
			return
		}
		var b struct {
			Index int `json:"index"`
		}
		if body(r, &b) != nil {
			fail(w, 400, `body must be {"index":...}`)
			return
		}
		done(w, d, lib.SetBank(d, b.Index))
	})
	// the player's own banks (sounds_store.go): made, renamed, removed, and
	// a preset put into one. A factory bank is the module's and is chosen
	// through the module itself (.../sounds/bank above); these are the
	// player's and are kept beside their presets.
	mux.HandleFunc("POST /api/devices/{n}/sounds/banks", func(w http.ResponseWriter, r *http.Request) {
		d, ok := dev(w, r)
		if !ok {
			return
		}
		var b struct{ Name string }
		if body(r, &b) != nil {
			fail(w, 400, `body must be {"name":...}`)
			return
		}
		var made string
		err := lib.store.Update(d.c.module, func(ix *soundIndex) {
			var e error
			if made, e = ix.makeBank(b.Name); e != nil {
				made = ""
			}
		})
		if err == nil && made == "" {
			fail(w, 400, "that bank cannot be made")
			return
		}
		done(w, d, err)
	})
	mux.HandleFunc("POST /api/devices/{n}/sounds/banks/rename", func(w http.ResponseWriter, r *http.Request) {
		d, ok := dev(w, r)
		if !ok {
			return
		}
		var b struct{ Name, To string }
		if body(r, &b) != nil || b.Name == "" {
			fail(w, 400, `body must be {"name":...,"to":...}`)
			return
		}
		var bad error
		err := lib.store.Update(d.c.module, func(ix *soundIndex) { bad = ix.renameBank(b.Name, b.To) })
		if bad != nil {
			fail(w, 400, "%v", bad)
			return
		}
		done(w, d, err)
	})
	mux.HandleFunc("POST /api/devices/{n}/sounds/banks/remove", func(w http.ResponseWriter, r *http.Request) {
		d, ok := dev(w, r)
		if !ok {
			return
		}
		var b struct{ Name string }
		if body(r, &b) != nil || b.Name == "" {
			fail(w, 400, `body must be {"name":...}`)
			return
		}
		var bad error
		err := lib.store.Update(d.c.module, func(ix *soundIndex) { bad = ix.removeBank(b.Name) })
		if bad != nil {
			fail(w, 400, "%v", bad)
			return
		}
		done(w, d, err)
	})
	mux.HandleFunc("POST /api/devices/{n}/sounds/banks/put", func(w http.ResponseWriter, r *http.Request) {
		d, ok := dev(w, r)
		if !ok {
			return
		}
		var b struct{ Preset, Bank string }
		if body(r, &b) != nil || b.Preset == "" {
			fail(w, 400, `body must be {"preset":...,"bank":...}`)
			return
		}
		var bad error
		err := lib.store.Update(d.c.module, func(ix *soundIndex) { bad = ix.putInBank(b.Preset, b.Bank) })
		if bad != nil {
			fail(w, 400, "%v", bad)
			return
		}
		done(w, d, err)
	})
	mux.HandleFunc("POST /api/devices/{n}/sounds/compare", func(w http.ResponseWriter, r *http.Request) {
		d, ok := dev(w, r)
		if !ok {
			return
		}
		var b struct {
			Before bool `json:"before"`
		}
		body(r, &b) //nolint:errcheck
		lib.Compare(d, b.Before)
		writeJSON(w, 200, map[string]any{"ok": true})
	})
	// a module's user sounds as a zip, and sounds added from one (or a .json)
	mux.HandleFunc("GET /api/sounds/{module}/export", func(w http.ResponseWriter, r *http.Request) {
		m := r.PathValue("module")
		data, n, err := lib.Export(m)
		if err != nil {
			fail(w, 400, "%v", err)
			return
		}
		if n == 0 {
			fail(w, 404, "no sounds of yours for %s yet", m)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-sounds.zip"`, m))
		w.Write(data) //nolint:errcheck
	})
	mux.HandleFunc("POST /api/sounds/{module}/import", func(w http.ResponseWriter, r *http.Request) {
		m := r.PathValue("module")
		data, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
		if err != nil {
			fail(w, 400, "%v", err)
			return
		}
		added, skipped, err := lib.Import(m, data)
		if err != nil {
			fail(w, 400, "%v", err)
			return
		}
		if added == nil {
			added = []string{}
		}
		writeJSON(w, 200, map[string]any{"ok": true, "added": added, "skipped": skipped})
	})
	mux.HandleFunc("POST /api/devices/{n}/sounds/delete", func(w http.ResponseWriter, r *http.Request) {
		d, ok := dev(w, r)
		if !ok {
			return
		}
		var b struct{ Name string }
		if body(r, &b) != nil || b.Name == "" {
			fail(w, 400, `body must be {"name":...}`)
			return
		}
		err := lib.Delete(d, b.Name)
		done(w, d, err)
	})
}

// presetsDir: Schwung's presets folder, which is Pung's own on the Push
// (userdata.go links /data/UserData/schwung to it).
func presetsDir(pungDir string) string { return filepath.Join(pungDir, "presets") }
