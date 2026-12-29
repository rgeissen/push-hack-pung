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
	"strconv"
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
	// trusted: a list whose names, as the module says them, were right for the sound it had (module|mode); surveyed: a
	// list's banks a hidden instance read, or reads (sounds_banks.go)
	trusted  map[string]bool
	surveyed map[string]surveyTry
	told     map[string][][]string // the tags the makers of a bank's sounds gave them (module|bank), as the instrument reads them
	worked   map[string][][]string // and what the instrument worked out of them itself: suggestions (soundmaker.go)
	// stub: an instrument of the tests', in place of a device's own (sounds_banks_test.go)
	stub *soundStub
	// onNames: a list's names arrived (read in the background)
	onNames func(d *device)
	// racks: user sounds as racks in Push's browser (sounds_racks.go); nil: none
	racks *soundRacks
	// tagsMu, tagsRead: a preset's tags as its file last said (soundtags.go)
	tagsMu   sync.Mutex
	tagsRead map[string]fileTags
}

func newSoundLib(h *Host, presetsDir string, quirkDirs ...string) *soundLib {
	soundModuleDir = h.moduleDir
	return &soundLib{h: h, store: &soundStore{root: presetsDir}, quirks: loadPresetQuirks(quirkDirs...)}
}

// devSounds: one device's sound, and the browser's audition.
type devSounds struct {
	mu         sync.Mutex
	current    *soundRef     // the sound it is, as last kept or saved
	hash       string        // the state's hash when it became that sound ("" unknown)
	openedSeen string        // (openedsound.go: the file and the preset last found to belong together)
	opened     string        // (openedsound.go: what the sound the instrument opened by itself is called, "" where it opened none)
	lineage    *soundLineage // what that sound descends from, as it was then (origin.go); outlives current
	saw        string        // the instrument's preset number and name as last looked at (glance)
	stood      bool          // the instrument was seen standing on current (a factory preset): where it goes by itself from there, current goes (follow)
	browsing   bool
	snapshot   string    // the state when the browser opened: what Cancel restores
	target     *soundRef // the latest audition asked for
	applied    *soundRef // the one loaded
	busy       bool
	gen        int // a new browse or a cancel: a load in flight for an older one stops
	lastErr    string
	loading    *soundRef          // the sound being loaded now (the Push's screen says so)
	stopLoad   context.CancelFunc // ends a network sound's fetch in flight (Cancel)
	partTook   bool               // what was tried went into a part of the sound, not into all of it (soundpart.go)
	stand      soundStand         // the factory sound it has, and of which bank (sounds_banks.go)
	undo       *soundUndo         // the last save, while it can be taken back (quicksave.go)
	saveMu     sync.Mutex         // one save at a time
	bankMu     sync.Mutex         // a bank and the sound of it are one thing: nobody chooses another in between
}

// errNotLoaded: a load for a browse that ended (Cancel, another browse) before it landed
var errNotLoaded = errors.New("the browse it was for has ended")

func (lib *soundLib) meta(d *device) *compMeta {
	if lib.stub != nil {
		return nil
	}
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
	if lib.stub != nil {
		return lib.stub.pl, true
	}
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

// soundStub: what a test gives in place of a module: its list, and its keys
type soundStub struct {
	pl  presetList
	get func(string) (string, bool)
	set func(key, val string)
}

// put writes one of the module's keys, as chosen on Pung's side
func (lib *soundLib) put(d *device, key, val string) {
	if lib.stub != nil {
		lib.stub.set(key, val)
		return
	}
	d.SetOutside(d.c.component()+":"+key, val)
}

func (lib *soundLib) getter(d *device) func(string) (string, bool) {
	if lib.stub != nil {
		return lib.stub.get
	}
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
	Total    int               `json:"total"`               // how many sounds in all its banks (-1: not known yet)

	// what is known of every bank, the bank the device's sound is of and its number there, and the part of a long list
	// that is shown (sounds_banks.go)
	shelves     map[string]bankShelf
	jump        bool
	home        string
	homeAt      int
	homeName    string
	from, shown int
}

func (lib *soundLib) factory(d *device) (*factoryView, presetList, bool) {
	d.snd.bankMu.Lock() // (a sound on its way in from another bank: first there, then looked at)
	defer d.snd.bankMu.Unlock()
	return lib.factoryNow(d)
}

// factoryNow: factory, for who holds bankMu
func (lib *soundLib) factoryNow(d *device) (*factoryView, presetList, bool) {
	cm := lib.meta(d)
	pl, ok := lib.activeList(d, cm)
	if !ok {
		return nil, pl, false
	}
	fv := readList(pl, lib.getter(d))
	fv.homeAt = -1
	// names: what the module can say, else what Pung has heard
	if len(pl.Options) > 0 {
		fv.AllNamed = true
		fv.Names = map[string]string{}
		for i, o := range pl.Options {
			fv.Names[fmt.Sprint(i)] = o
		}
		fv.Total = fv.Count
		return fv, pl, true
	}
	key := lib.listBank(pl, fv)
	ix := lib.store.Index(d.c.module)
	at := fv.Index // (the number is of the list the sound is in, which a bank chosen since is not)
	if pl.banked() {
		if in, sure := lib.stands(d, fv); !in {
			fv.Index = -1
		} else if !sure && len(ix.Names[namesKey(key)]) > 0 && fv.Index >= 0 && fv.Name != "" &&
			lib.said(d.c.module, key, fv.Count) && ix.nameOf(key, fv.Index) != fv.Name && lib.elsewhere(d, fv.Bank) {
			fv.Index = -1 // (the first look, at a device whose bank had been turned: the bank's own list says so)
		}
	}
	// (a list in banks is asked of the module once even where every name is known: what an older Pung filed in the wrong
	// bank goes)
	if fv.Count > 0 && (len(ix.Names[namesKey(key)]) < fv.Count || pl.banked() && !lib.said(d.c.module, key, fv.Count)) && lib.fillNames(d, pl, fv, key) {
		ix = lib.store.Index(d.c.module)
	}
	fv.Names = ix.Names[namesKey(key)]
	fv.AllNamed = fv.Count > 0 && len(fv.Names) >= fv.Count
	if at >= 0 && fv.Index < 0 && fv.Name != "" && fv.Names[fmt.Sprint(at)] == fv.Name {
		fv.Index = at // (a sound of that number and name is in this bank too: nobody can tell them apart)
	}
	if fv.Index >= 0 && fv.Name != "" && !lib.said(d.c.module, key, fv.Count) {
		lib.learn(d.c.module, key, fv.Index, fv.Name)
	}
	if pl.chooser() && fv.Count >= 0 && fv.BankAt >= 0 && fv.Bank != "" {
		if k := shelfKey(pl.Mode, fv.Bank); ix.setShelf(k, fv.Count, 0) {
			lib.store.Update(d.c.module, func(ix *soundIndex) { ix.setShelf(k, fv.Count, 0) }) //nolint:errcheck
		}
	}
	fv.shelve(pl, ix)
	lib.markYours(d.c.module, pl, fv.Banks)
	fv.Total = fv.total()
	d.snd.mu.Lock()
	trying := d.snd.applied != nil // (what is heard then is not what it has)
	st := d.snd.stand
	d.snd.mu.Unlock()
	if fv.Index >= 0 {
		fv.home, fv.homeAt = fv.Bank, fv.Index
	} else if at >= 0 {
		fv.home, fv.homeAt = st.bank, st.index
	}
	if !trying {
		fv.homeName = fv.Name
	}
	return fv, pl, true
}

// readList: what the module says of its list now. The answers are of one bank: where it went to another meanwhile, they
// are read again.
func readList(pl presetList, get func(string) (string, bool)) *factoryView {
	bankNow := func() string {
		v := ""
		if pl.chooser() {
			v, _ = get(pl.BankSelect)
		}
		return v
	}
	var fv *factoryView
	for try := 0; try < 3; try++ {
		before := bankNow()
		fv = &factoryView{Mode: pl.Mode, Count: -1, Index: -1, BankAt: -1}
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
		if bankNow() == before {
			break
		}
	}
	return fv
}

// stands: whether the sound the device has is of the bank it is in now (sounds_banks.go)
func (lib *soundLib) stands(d *device, fv *factoryView) (in, sure bool) {
	d.snd.mu.Lock()
	defer d.snd.mu.Unlock()
	return d.snd.stand.follow(fv.Bank, fv.Index, fv.Name)
}

// elsewhere: the bank's own list has another sound where the device's is said to be. What was only taken as given (the
// first look) is taken back: the sound is of a bank nobody can name. false: it is known to be of this one.
func (lib *soundLib) elsewhere(d *device, bank string) bool {
	d.snd.mu.Lock()
	defer d.snd.mu.Unlock()
	st := &d.snd.stand
	if st.set && st.bank == bank && !st.guess {
		return false
	}
	if st.bank == bank {
		st.bank, st.guess = "", false
	}
	return true
}

// said: the module itself named that list, whole, since Pung started: nothing heard is filed over it
func (lib *soundLib) said(module, key string, count int) bool {
	lib.namesMu.Lock()
	defer lib.namesMu.Unlock()
	return lib.named[fmt.Sprintf("%s|%s|%d", module, key, count)]
}

// fillNames asks the module for a list's names without playing a sound,
// once per list (and length): a bulk read now (true: they are in the
// index), else one read per sound in the background (onNames when done). A
// module's answer is used only where it names the current sound as the
// module itself does: a key it does not mean as a name is never trusted.
// Where the current sound is of another bank there is nothing to compare:
// then the module must have been right before, or say the same in two ways.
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
	list := d.c.module + "|" + pl.Mode
	lib.namesMu.Lock()
	trusted := lib.trusted[list]
	lib.namesMu.Unlock()
	trust := func() {
		lib.namesMu.Lock()
		if lib.trusted == nil {
			lib.trusted = map[string]bool{}
		}
		lib.trusted[list] = true
		lib.namesMu.Unlock()
	}
	// twice: the module names the first and the last sound the same way by their numbers
	twice := func(names []string) bool {
		a, ok1 := pl.nameAt(0, get)
		b, ok2 := pl.nameAt(len(names)-1, get)
		return ok1 && ok2 && a == strings.TrimSpace(names[0]) && b == strings.TrimSpace(names[len(names)-1])
	}
	if pl.Bulk != "" {
		if raw, ok := get(pl.Bulk); ok {
			var names []string
			if json.Unmarshal([]byte(raw), &names) == nil && len(names) == fv.Count && len(names) > 0 {
				right := fv.Index >= 0 && fv.Index < len(names) && fv.Name != "" && agrees(names[fv.Index])
				switch {
				case right:
					trust()
				case !pl.banked():
					right = fv.Index < 0 || fv.Index >= len(names) || agrees(names[fv.Index])
				case fv.Index < 0 || fv.Name == "": // the sound is of another bank
					right = trusted || pl.NameAt == "" || twice(names)
				case trusted || twice(names):
					right = lib.elsewhere(d, fv.Bank)
					if right {
						fv.Index = -1
					}
				}
				if right {
					lib.storeList(d.c.module, key, names)
					mark()
					return true
				}
			}
		}
	}
	known := fv.Index >= 0 && fv.Name != ""
	if pl.NameAt == "" || (!known && !(pl.banked() && trusted)) {
		lib.scoutSoon(d, pl, fv, key, tag)
		return false
	}
	if known {
		if n, ok := pl.nameAt(fv.Index, get); !ok || !agrees(n) {
			if !(ok && trusted && pl.banked() && lib.elsewhere(d, fv.Bank)) {
				lib.scoutSoon(d, pl, fv, key, tag)
				return false
			}
			fv.Index = -1
		} else {
			trust()
		}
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
	if pl.Name == "" || fv.Count <= 0 || fv.Count > scoutMaxCount || fv.Name == "" || (fv.Index < 0 && !pl.banked()) {
		return
	}
	if len(lib.store.Index(d.c.module).Names[namesKey(key)]) >= fv.Count {
		return // (every name is known: a walk has read them)
	}
	if lib.readsBanks(d.c.module, pl, fv.Banks) {
		return // (all its banks are read in one go: surveySoon)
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

// storeList: a whole list's names as the module says them, in place of what was kept
func (lib *soundLib) storeList(module, key string, names []string) {
	if lib.store.Index(module).setNames(key, names) {
		lib.store.Update(module, func(ix *soundIndex) { ix.setNames(key, names) }) //nolint:errcheck
	}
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
	v, ok := lib.getter(d)("state")
	if !ok {
		return "", errors.New("the instrument did not give its state")
	}
	return v, nil
}

// Open starts browsing: what the device is now is what Cancel restores.
func (lib *soundLib) Open(d *device) error {
	if fv, _, ok := lib.factory(d); ok {
		lib.follow(d, fv) // (it went to another by itself since)
	}
	st, err := lib.state(d)
	if err != nil {
		return err
	}
	d.snd.mu.Lock()
	defer d.snd.mu.Unlock()
	d.hist.browsing.Store(true) // what is heard from here on is no step; the sound kept is (undo.go)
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

// loadWait: how long a sound made ready beside the one that plays may take
const loadWait = 30 * time.Second

// load puts a sound into the device (blocking: the module may take its time). It lands only while its browse is the
// current one (gen): Cancel, or another browse, after it began and before it landed left it to land all the same, over
// the sound Cancel had just put back (a network sound takes up to 20 s: the review of 2026-12-09)
func (lib *soundLib) load(d *device, r soundRef, gen int) error {
	get := lib.getter(d)
	// set: the state put in, under the browse's lock, only while this browse is still the one
	set := func(key, val string) error {
		d.snd.mu.Lock()
		defer d.snd.mu.Unlock()
		if d.snd.gen != gen {
			return errNotLoaded
		}
		lib.put(d, key, val)
		if d.s != nil {
			d.s.follow.Load().selected(d.c.component()) // a sound may be other controls (follow.go), whatever its list is called
		}
		return nil
	}
	// landed: an instrument may make the sound ready beside the one that plays ("sound_loading": 1 while it does, so that
	// stepping through sounds leaves no gap): it is loaded when it is there. Not waited for under the browse's lock.
	landed := func() error {
		for end := time.Now().Add(loadWait); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			if v, ok := get("sound_loading"); !ok || strings.TrimSpace(v) != "1" {
				return nil
			}
			d.snd.mu.Lock()
			now := d.snd.gen
			d.snd.mu.Unlock()
			if now != gen {
				return errNotLoaded
			}
		}
		return nil
	}
	setState := func(st string) error {
		if err := set("state", st); err != nil {
			return err
		}
		return landed()
	}
	// a part of the sound waits to be filled: what is chosen goes there, and the rest stays (soundpart.go)
	into := ""
	if p := lib.part(d); p != nil && !p.give {
		into = p.key
		if r.Source == "network" {
			return errPartNetwork
		}
		d.snd.mu.Lock()
		d.snd.partTook = true
		d.snd.mu.Unlock()
	}
	switch r.Source {
	case "user":
		st, _, err := lib.store.Read(d.c.module, r.Name)
		if err != nil {
			return err
		}
		if _, path, e := lib.store.find(d.c.module, r.Name); e == nil && lib.h != nil && lib.h.sleepingFile(path) {
			return errors.New(whySleeping)
		}
		if into != "" {
			return set(into, st)
		}
		return setState(st)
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
		return setState(st)
	case "factory":
		cm := lib.meta(d)
		pl, ok := lib.activeList(d, cm)
		if !ok {
			return errors.New("this module has no factory presets")
		}
		if into != "" && lib.yourBank(d, r.Bank) {
			return errPartFile // (the part takes a number of the instrument's own list: it would be another sound)
		}
		if into != "" {
			if pl.BankItems != "" && r.Bank != "" {
				if fv, _, _ := lib.factoryNow(d); fv != nil && fv.Bank != r.Bank {
					return errors.New("a part takes a sound of the bank that is open: choose the bank first, or save the sound as yours")
				}
			}
			return set(into, "factory:"+pl.value(r.Index))
		}
		d.snd.bankMu.Lock()
		defer d.snd.bankMu.Unlock()
		was := ""
		if v, ok := get(pl.Name); ok {
			was = strings.TrimSpace(v)
		}
		if pl.BankItems != "" && !pl.Jump && r.Bank != "" {
			fv, _, _ := lib.factoryNow(d)
			if fv != nil && fv.Bank != r.Bank {
				for _, row := range fv.Banks {
					if row.Name == r.Bank {
						if err := set(pl.BankSelect, fmt.Sprint(row.Index)); err != nil {
							return err
						}
					}
				}
			}
		}
		fault, _ := get("load_error")
		if err := set(pl.List, pl.value(r.Index)); err != nil {
			return err
		}
		if err := landed(); err != nil {
			return err
		}
		if pl.Name != "" {
			if v, ok := get(pl.Name); ok && !isSentinelName(v) {
				v = strings.TrimSpace(v)
				if now, ok := get("load_error"); ok && v == was && now != "" && now != fault {
					return errors.New(now) // (a file that is damaged: the sound before it is still there)
				}
				if pl.banked() {
					d.snd.mu.Lock()
					d.snd.stand = soundStand{set: true, bank: r.Bank, index: r.Index, name: v}
					d.snd.mu.Unlock()
				}
				// (still the name of the sound before: it may not be in yet, and is not this one's)
				if fv := (&factoryView{Bank: r.Bank}); v != was || !pl.banked() {
					lib.learn(d.c.module, lib.listBank(pl, fv), r.Index, v)
				}
			}
		}
		return nil
	}
	return fmt.Errorf("no source %q", r.Source)
}

// Keep ends browsing on the sound auditioned (or loads r and keeps it).
func (lib *soundLib) Keep(d *device, r *soundRef) error {
	d.snd.saveMu.Lock() // (a Save meanwhile would name the sound after the one before it: quicksave.go)
	defer d.snd.saveMu.Unlock()
	return lib.keep(d, r)
}

// keep: Keep, for who holds saveMu
func (lib *soundLib) keep(d *device, r *soundRef) error {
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
	before, was := d.snd.snapshot, histSound{d.snd.current, d.snd.hash, d.snd.lineage}
	d.snd.browsing, d.snd.snapshot = false, ""
	d.snd.gen++
	took := d.snd.partTook
	d.snd.partTook = false
	d.snd.mu.Unlock()
	defer d.hist.browsing.Store(false)
	if kept == nil {
		return nil
	}
	if d.c != nil {
		defer d.soundKept(before, was)
	}
	if took {
		// a part of the sound was filled: the device is the sound it was, changed (soundpart.go)
		lib.partDone(d)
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
	d.snd.current, d.snd.hash, d.snd.lineage, d.snd.stood = &r, h, lin, false
	d.snd.saw = ""
	d.snd.mu.Unlock()
}

// glance: follow, for who looks again and again (the header, every two seconds): the instrument is asked for its number and its name, and
// for its list only when they are not what they were. true: the list was looked at
func (lib *soundLib) glance(d *device) bool {
	d.snd.mu.Lock()
	cur, saw := d.snd.current, d.snd.saw
	d.snd.mu.Unlock()
	if cur == nil || cur.Source != "factory" {
		return false
	}
	pl, ok := lib.activeList(d, lib.meta(d))
	if !ok {
		return false
	}
	get := lib.getter(d)
	at, _ := get(pl.List)
	name := ""
	if pl.Name != "" {
		name, _ = get(pl.Name)
	}
	now := at + "|" + name
	if now == saw {
		return false
	}
	fv, _, ok := lib.factory(d)
	if !ok {
		return false
	}
	lib.follow(d, fv)
	d.snd.mu.Lock()
	d.snd.saw = now
	d.snd.mu.Unlock()
	return true
}

// follow: the instrument went to another of its own presets by itself (its own preset control, a mapping, automation): that is what the device
// has now, and the lists marked the one before (the owner, 2026-12-26). Only from a factory preset the instrument has been seen
// standing on: one that takes a preset in late (an emulator) would lead back to the old one, and a preset of the player's own is not
// given up for a number. While the list is open nothing follows: it is looked at as it opens (Open), and with the header (surface's soundTitle).
func (lib *soundLib) follow(d *device, fv *factoryView) {
	if fv == nil || fv.homeAt < 0 || fv.homeName == "" {
		return
	}
	d.snd.mu.Lock()
	cur, stood := d.snd.current, d.snd.stood
	trying := d.snd.browsing || d.snd.loading != nil || d.snd.busy // (a bank looked into brings its first preset along on many)
	if trying {
		d.snd.stood = false
	}
	d.snd.mu.Unlock()
	if trying || cur == nil || cur.Source != "factory" {
		return
	}
	in := fv.Names[strconv.Itoa(fv.homeAt)]
	name := strings.TrimSpace(fv.homeName)
	// (another number; or the same one in another bank, whose list has that name there: a name the player edited is in no list)
	moved := fv.homeAt != cur.Index || !strings.EqualFold(name, strings.TrimSpace(cur.Name)) && strings.EqualFold(name, strings.TrimSpace(in)) && fv.Index >= 0
	switch {
	case !moved && !stood:
		d.snd.mu.Lock()
		if d.snd.current == cur {
			d.snd.stood = true
		}
		d.snd.mu.Unlock()
	case moved && stood:
		bank := fv.home
		if c := fv.category(fv.homeAt); c != "" {
			bank = c
		}
		lib.becomes(d, soundRef{Source: "factory", Bank: bank, Index: fv.homeAt, Name: fv.homeName})
		d.snd.mu.Lock()
		d.snd.stood = true
		d.snd.mu.Unlock()
	}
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
	d.snd.stood, d.snd.saw = false, "" // (it is on its way back)
	took := d.snd.partTook
	d.snd.partTook = false
	d.snd.gen++
	if d.snd.stopLoad != nil {
		d.snd.stopLoad() // (a network sound still on its way: it never lands)
		d.snd.stopLoad = nil
	}
	d.snd.mu.Unlock()
	if was && tried && snap != "" {
		lib.put(d, "state", snap)
	}
	if took || was {
		if p := lib.part(d); took || (p != nil && !p.give) {
			lib.partDone(d) // (the library was left without keeping: the part waits no longer)
		}
	}
	d.hist.browsing.Store(false)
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

// presetState: what a preset of this device keeps (savedState)
func (lib *soundLib) presetState(d *device) (string, error) {
	if lib.stub != nil {
		return savedState(func(k string) (string, bool) { return lib.stub.get(strings.TrimPrefix(k, d.c.component()+":")) }, d.c.component())
	}
	return savedState(d.s.Get, d.c.component())
}

// SaveAs keeps the device's sound as a new user sound.
func (lib *soundLib) SaveAs(d *device, name string) (string, error) {
	lib.noticeOpened(d)
	if p := lib.part(d); p != nil && p.give {
		return lib.savePart(d, p, name) // a part of the sound waits to be kept by itself (soundpart.go)
	}
	st, err := lib.presetState(d)
	if err != nil {
		return "", err
	}
	d.snd.mu.Lock()
	from, known := d.snd.current, d.snd.hash != ""
	tried := d.snd.browsing && d.snd.applied != nil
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
	// what the sound's maker calls it, and what its instrument worked out beside that: soundmaker.go
	meta.MakerTags, meta.Suggested = lib.toldTags(d), lib.suggestedTags(d)
	// (nothing changed: a copy, which other players are not offered while it is one - origin.go. A sound being tried is
	// as it was loaded)
	if tried || from != nil && known && !lib.Edited(d) {
		meta.Same = stateHash(st)
	}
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
	if n := lib.openedName(d); n != "" {
		return n
	}
	return d.c.Name + " " + time.Now().Format("2006-01-02")
}

// Save overwrites the user sound the device is (only a user sound).
func (lib *soundLib) Save(d *device) error {
	lib.noticeOpened(d)
	if p := lib.part(d); p != nil && p.give {
		_, err := lib.savePart(d, p, "") // (never over the sound it is a part of)
		return err
	}
	d.snd.mu.Lock()
	cur := d.snd.current
	d.snd.mu.Unlock()
	if cur == nil || cur.Source != "user" {
		return errors.New("only a preset of yours can be saved over; use Save As")
	}
	st, err := lib.presetState(d)
	if err != nil {
		return err
	}
	_, meta, _ := lib.store.Read(d.c.module, cur.Name)
	meta = lib.h.savedOver(d, meta) // (origin.go)
	if t, w := lib.toldTags(d), lib.suggestedTags(d); len(t)+len(w) > 0 && meta != nil {
		meta.MakerTags, meta.Suggested = t, w // (another sound may stand here now; what its player tagged and took away stays theirs)
	}
	if err := lib.store.Save(d.c.module, cur.Name, st, meta); err != nil {
		lib.h.peersKick() // (the player's own presets are their other deployments' at once: ownFolders)
		return err
	}
	go lib.SyncRacks(d.c.module)
	lib.becomes(d, *cur)
	return nil
}

// Edited: the device's state is no longer the sound it became.
// While another is tried, what counts is the state it is left in, which leaving brings back.
func (lib *soundLib) Edited(d *device) bool {
	d.snd.mu.Lock()
	h, cur := d.snd.hash, d.snd.current
	snap, tried := d.snd.snapshot, d.snd.browsing && (d.snd.applied != nil || d.snd.loading != nil)
	d.snd.mu.Unlock()
	if cur == nil || h == "" {
		return false
	}
	if tried && snap != "" {
		return stateHash(snap) != h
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
	if d.snd.undo != nil && d.snd.undo.name == name {
		d.snd.undo = nil // (named by its player: it is meant to stay)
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
	d.snd.bankMu.Lock()
	defer d.snd.bankMu.Unlock()
	get := lib.getter(d)
	same := func(a, b *factoryView) bool { return a.Index == b.Index && a.Name == b.Name }
	was, wasEdited := readList(pl, get), lib.Edited(d)
	lib.put(d, pl.BankSelect, fmt.Sprint(index))
	now := readList(pl, get)
	for i := 0; i < 10 && same(was, now); i++ {
		time.Sleep(20 * time.Millisecond)
		now = readList(pl, get)
	}
	switch {
	case !same(was, now) && now.Index >= 0:
		// the module loads the bank's first sound with it: that is heard now, and leaving the browser brings back the one
		// from before, as with any sound tried
		d.snd.mu.Lock()
		if d.snd.browsing {
			r := soundRef{Source: "factory", Bank: now.Bank, Index: now.Index, Name: now.Name}
			d.snd.target, d.snd.applied = &r, &r
		}
		d.snd.mu.Unlock()
	case same(was, now) && !wasEdited:
		// the sound stayed: a state that says which bank is open is not a sound that was edited
		if st, err := lib.state(d); err == nil {
			d.snd.mu.Lock()
			if d.snd.hash != "" {
				d.snd.hash = stateHash(st)
			}
			d.snd.mu.Unlock()
		}
	}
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
	// told: what the maker of a sound in a bank says it is (sounds_banks.go)
	// worked: what its instrument worked out: a suggestion
	told, worked func(bank string, index int) []string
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
	lib.noticeOpened(d)
	v := soundsView{Module: d.c.module, User: []userRow{}}
	fv, pl, ok := lib.factory(d)
	if ok {
		v.Factory = fv
		lib.follow(d, fv)
		lib.surveySoon(d, pl, fv, false)
	}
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
	v.told = func(bank string, index int) []string { return lib.toldTagsOf(d.c.module, bank, index) }
	v.worked = func(bank string, index int) []string { return lib.workedTagsOf(d.c.module, bank, index) }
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
	// ?bank=<index>: with it the list of a bank the device is not in ("shelf"; none where it is not known: then the bank
	// must be chosen on the instrument, .../sounds/bank below)
	mux.HandleFunc("GET /api/devices/{n}/sounds", func(w http.ResponseWriter, r *http.Request) {
		d, ok := dev(w, r)
		if !ok {
			return
		}
		v := lib.View(d)
		out := map[string]any{"ok": true, "sounds": v}
		if f := v.Factory; f != nil {
			i, err := strconv.Atoi(r.URL.Query().Get("bank"))
			here := f.category(f.Index) // (a long list's category, where none is asked for: the one its sound is in)
			for _, b := range f.Banks {
				if err == nil && b.Index == i || err != nil && here != "" && b.Name == here {
					if o := v.Factory.at(b.Name); o != nil {
						if o.shown > 0 {
							out["from"], out["shown"] = o.from, o.shown
						}
						out["shelf"] = o
					}
				}
			}
		}
		writeJSON(w, 200, out)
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
	// Save in one press, and the way back (quicksave.go): {"again":true} keeps a copy though nothing changed;
	// unsave {"both":true} keeps what was saved over and the sound beside it
	quick := func(w http.ResponseWriter, d *device, q quickSaved, err error) {
		if err != nil {
			fail(w, 400, "%v", err)
			return
		}
		if q.Next == nil {
			q.Next = []saveNext{}
		}
		writeJSON(w, 200, map[string]any{"ok": true, "name": q.Name, "how": q.How, "says": q.Says, "next": q.Next, "sounds": lib.View(d)})
	}
	mux.HandleFunc("POST /api/devices/{n}/sounds/quicksave", func(w http.ResponseWriter, r *http.Request) {
		if d, ok := dev(w, r); ok {
			var b struct {
				Again bool `json:"again"`
			}
			body(r, &b) //nolint:errcheck // (an empty body: a plain Save)
			q, err := lib.QuickSave(d, b.Again)
			quick(w, d, q, err)
		}
	})
	mux.HandleFunc("POST /api/devices/{n}/sounds/unsave", func(w http.ResponseWriter, r *http.Request) {
		if d, ok := dev(w, r); ok {
			var b struct {
				Both bool `json:"both"`
			}
			body(r, &b) //nolint:errcheck
			q, err := lib.Unsave(d, b.Both)
			quick(w, d, q, err)
		}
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
		got, err := lib.Rename(d, b.Name, b.To)
		quick(w, d, quickSaved{Name: got, How: "named", Says: "It is “" + got + "” now"}, err)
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
