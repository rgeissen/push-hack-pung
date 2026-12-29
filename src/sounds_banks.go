package main

// sounds_banks.go: a factory list in banks, whole.
//
// An instrument tells of one bank at a time: the one it stands in. Until 2026-12-23 the browser went by that alone, and
// three things followed that a player saw (the owner, on an iPad with Sextant: "the sound browser is still inconsistent",
// "I would expect to always see the number of sounds in a folder"):
//
//   - a bank chosen to look into it was a bank chosen on the instrument. Most then load the bank's first sound, so looking
//     changed what was heard, and leaving the browser did not bring it back;
//   - one that keeps its sound (Sextant 0.1.0) answers the new bank and the old sound's number and name in one breath: the
//     name was filed in the new bank ("Keys, 1: Tidal Engine"), and since it contradicted the instrument's own list, that
//     list was not believed either: wrong names, and dashes;
//   - how many sounds a bank holds was known of one bank only, and "Factory 6" was that bank's.
//
// So Pung knows every bank: each one's count and names, read once and kept in the instrument's index. Choosing a bank
// asks nobody and changes nothing; the instrument is told a bank when a sound of it is loaded, and not before. How they
// are read: the instrument itself where it answers bank_sounds_<row> (Pung's own; nothing is changed by asking), else a
// hidden instance that walks the banks (scout.go). Until a bank is known, the instrument is asked as before.
//
// And a name is filed only where the sound is (soundStand): the bank it was in when it became the instrument's sound.

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
)

// soundStand: the factory sound a device has, and the bank it is of. A bank chosen since changes the list the device
// answers, not where its sound is from.
type soundStand struct {
	set   bool
	guess bool // the first look: the bank it stood in then, which may have been turned before
	bank  string
	index int
	name  string
}

// follow: what the device answers now, a bank, a number and a name read in one go. in: the sound is of that bank; sure:
// that is known, not taken as given.
func (s *soundStand) follow(bank string, index int, name string) (in, sure bool) {
	if index < 0 || name == "" {
		return true, false
	}
	switch {
	case !s.set:
		*s = soundStand{set: true, guess: true, bank: bank, index: index, name: name}
	case s.index != index || s.name != name: // another sound: it came with the bank the device is in
		*s = soundStand{set: true, bank: bank, index: index, name: name}
	}
	return s.bank == bank, !s.guess
}

// banked: the list changes with a bank: a chooser's, or a plain parameter's
func (pl presetList) banked() bool { return pl.chooser() || len(pl.BankKeys) > 0 }

// chooser: the bank is a row of a list, and each row has a list of its own
func (pl presetList) chooser() bool { return pl.BankItems != "" && !pl.Jump }

// bankShelf: one bank (or one category of a long list) as far as Pung knows it
type bankShelf struct {
	Name  string            `json:"name"`
	Count int               `json:"count"`           // -1: not known
	Start int               `json:"start,omitempty"` // a category: the list's number it begins at
	Names []string          `json:"names,omitempty"` // in order; none: not known
	names map[string]string // as the index keeps them
}

// shelfKey: where a bank's names, count and beginning are kept (listBank's key for the bank it is)
func shelfKey(mode, bank string) string { return mode + "|" + bank }

// setNames: a whole list's names, in place of what was there. A sound the instrument has no name for is kept as that ("":
// asked, and nameless). false: nothing was new.
func (ix *soundIndex) setNames(key string, names []string) bool {
	m := map[string]string{}
	for i, n := range names {
		if n = strings.TrimSpace(n); isSentinelName(n) {
			n = ""
		}
		m[fmt.Sprint(i)] = n
	}
	old, same := ix.Names[namesKey(key)], true
	if len(old) != len(m) {
		same = false
	}
	for k, n := range m {
		o, ok := old[k]
		same = same && ok && o == n
	}
	if !same {
		ix.goWith(key, old, m)
		ix.Names[namesKey(key)] = m
	}
	return !same
}

// goWith: a bank's list is another one now (a file came or went in a folder of the player's): what the player keeps of
// its sounds goes with the sound, by its name. One that is not in the new list, or whose name is there twice, stays
// where it was: nothing of the player's is thrown away for a list that changed.
func (ix *soundIndex) goWith(key string, old, now map[string]string) {
	at := func(m map[string]string) map[string]int {
		o := map[string]int{}
		for k, n := range m {
			i, err := strconv.Atoi(k)
			if err != nil || n == "" {
				continue
			}
			if _, twice := o[n]; twice {
				i = -1
			}
			o[n] = i
		}
		return o
	}
	from, to, move := at(old), at(now), map[int]int{}
	for n, i := range from {
		if j, ok := to[n]; ok && i >= 0 && j >= 0 && i != j {
			move[i] = j
		}
	}
	if len(move) == 0 {
		return
	}
	_, bank, _ := strings.Cut(key, "|")
	for _, list := range [][]soundRef{ix.Favourites, ix.Recent} {
		for k := range list {
			r := &list[k]
			if j, ok := move[r.Index]; ok && r.Source == "factory" && r.Bank == bank && (r.Name == "" || r.Name == now[strconv.Itoa(j)]) {
				r.Index = j
			}
		}
	}
	for _, m := range []map[string][]string{ix.Tags, ix.NotTags} {
		put := map[string][]string{}
		for i, j := range move {
			k := factoryTagKey(bank, i)
			if v, ok := m[k]; ok {
				put[factoryTagKey(bank, j)] = v
				delete(m, k)
			}
		}
		for k, v := range put {
			m[k] = v
		}
	}
}

// setShelf: a bank's count and where it begins. false: nothing was new.
func (ix *soundIndex) setShelf(key string, count, start int) bool {
	k := namesKey(key)
	if n, ok := ix.Counts[k]; ok && n == count && ix.Starts[k] == start {
		return false
	}
	if ix.Counts == nil {
		ix.Counts = map[string]int{}
	}
	ix.Counts[k] = count
	if start > 0 {
		if ix.Starts == nil {
			ix.Starts = map[string]int{}
		}
		ix.Starts[k] = start
	} else {
		delete(ix.Starts, k)
	}
	return true
}

// shelve: what is known of each bank of the list, into fv
func (fv *factoryView) shelve(pl presetList, ix *soundIndex) {
	if pl.BankItems == "" || len(fv.Banks) == 0 {
		return
	}
	fv.jump = pl.Jump
	fv.shelves = map[string]bankShelf{}
	seen := map[string]int{}
	for _, b := range fv.Banks {
		seen[b.Name]++
	}
	for i := range fv.Banks {
		b := &fv.Banks[i]
		k := namesKey(shelfKey(pl.Mode, b.Name))
		n, ok := ix.Counts[k]
		if !ok || seen[b.Name] > 1 { // (two banks of one name: the instrument alone tells them apart)
			continue
		}
		b.Count = n
		s := bankShelf{Name: b.Name, Count: n, Start: ix.Starts[k]}
		if names := ix.Names[k]; !pl.Jump && (len(names) >= n || n == 0) {
			s.names = names
			b.Known = true
		}
		if pl.Jump {
			b.Known = true // (its names are the long list's)
		}
		fv.shelves[b.Name] = s
	}
}

// total: how many sounds the instrument has in all (-1: not every bank is known yet)
func (fv *factoryView) total() int {
	if fv.jump || len(fv.Banks) == 0 {
		return fv.Count
	}
	sum := 0
	for _, b := range fv.Banks {
		if b.Count < 0 {
			return -1
		}
		sum += b.Count
	}
	return sum
}

// at: the list as it is in that bank, asked of nobody (nil: the bank is not known well enough, and the instrument must
// be asked)
func (fv *factoryView) at(bank string) *factoryView {
	if fv == nil {
		return nil
	}
	s, ok := fv.shelves[bank]
	if !ok {
		return nil
	}
	for _, b := range fv.Banks {
		if b.Name != bank {
			continue
		}
		if !b.Known {
			return nil
		}
		o := *fv
		o.Bank, o.BankAt = b.Name, b.Index
		if fv.jump {
			o.from, o.shown = s.Start, s.Count
			return &o
		}
		o.Count, o.Names, o.AllNamed = s.Count, s.names, true
		o.Index = -1
		if fv.home == bank {
			o.Index = fv.homeAt
		}
		return &o
	}
	return nil
}

// category: which row of a long list's categories the sound number i is in ("": not known)
func (fv *factoryView) category(i int) string {
	if !fv.jump || i < 0 {
		return ""
	}
	for _, b := range fv.Banks {
		if s, ok := fv.shelves[b.Name]; ok && i >= s.Start && i < s.Start+s.Count {
			return b.Name
		}
	}
	return ""
}

// span: the sounds shown of the list: all of them, or a category's
func (fv *factoryView) span() (from, to int) {
	if fv.shown > 0 {
		return fv.from, min(fv.Count, fv.from+fv.shown)
	}
	return 0, max(0, fv.Count)
}

// row: where the sound number i stands among those shown (-1: it does not)
func (fv *factoryView) row(i int) int {
	if from, to := fv.span(); i >= from && i < to {
		return i - from
	}
	return -1
}

// ---- reading the banks ---------------------------------------------------------------------

// surveyMark: a list's banks as they were when they were last read
func surveyMark(module string, pl presetList, banks []bankRow) string {
	var b strings.Builder
	b.WriteString(module + "|" + pl.Mode)
	for _, r := range banks {
		fmt.Fprintf(&b, "|%d:%s", r.Index, r.Name)
	}
	return b.String()
}

// surveySoon: every bank's count and names, read in the background, where some are not known (or, fresh: read again, as
// the browser opens: a player's own bank may hold other sounds under the same name). A hidden instance does it once per
// list of banks while Pung runs; an instrument that answers for its banks itself is asked each time.
func (lib *soundLib) surveySoon(d *device, pl presetList, fv *factoryView, fresh bool) {
	if pl.BankItems == "" || len(fv.Banks) == 0 || fv.Count <= 0 { // (no count: it still loads)
		return
	}
	whole := true
	for _, b := range fv.Banks {
		whole = whole && b.Known
	}
	if whole && !fresh {
		return
	}
	mark := surveyMark(d.c.module, pl, fv.Banks)
	lib.namesMu.Lock()
	if lib.surveyed == nil {
		lib.surveyed = map[string]surveyTry{}
	}
	t := lib.surveyed[mark]
	if t.busy || (t.done && !(t.itself && fresh)) || (t.tries > 0 && time.Since(t.at) < scoutRetry && !t.itself) || t.tries >= scoutTries {
		lib.namesMu.Unlock()
		return
	}
	t.busy = true
	lib.surveyed[mark] = t
	lib.namesMu.Unlock()
	banks := append([]bankRow(nil), fv.Banks...)
	go func() {
		itself, err := lib.surveyBanks(d, pl, banks)
		lib.namesMu.Lock()
		t := lib.surveyed[mark]
		t.busy, t.at, t.itself, t.done = false, time.Now(), itself, err == nil
		if err != nil {
			t.tries++
		}
		lib.surveyed[mark] = t
		lib.namesMu.Unlock()
		if err != nil {
			log.Printf("sounds: %s: its banks were not read: %v", d.c.module, err)
			return
		}
		if lib.onNames != nil {
			lib.onNames(d)
		}
		if itself && lib.askTold(d, banks, toldWait) && lib.onNames != nil {
			lib.onNames(d)
		}
	}()
}

// readsBanks: a hidden instance is about to read every bank of the list, this one's names among them
func (lib *soundLib) readsBanks(module string, pl presetList, banks []bankRow) bool {
	if l := limitsOf(module); !pl.chooser() || len(banks) == 0 || l != nil && l.Emulator {
		return false
	}
	lib.namesMu.Lock()
	defer lib.namesMu.Unlock()
	t := lib.surveyed[surveyMark(module, pl, banks)]
	return !t.done && t.tries == 0
}

type surveyTry struct {
	busy, done, itself bool
	tries              int
	at                 time.Time
}

// errNotSurveyed: nobody can say (an emulator's hidden instance has no engine, or would start a second one)
var errNotSurveyed = errors.New("an emulator is not started a second time to be read")

// surveyBanks reads them. itself: the instrument answered, with nothing changed by asking.
func (lib *soundLib) surveyBanks(d *device, pl presetList, banks []bankRow) (itself bool, err error) {
	if shelves, ok := askBanks(lib.getter(d), pl, banks); ok {
		lib.keepShelves(d.c.module, pl, shelves)
		return true, nil
	}
	if l := limitsOf(d.c.module); l != nil && l.Emulator {
		return false, errNotSurveyed
	}
	job := scoutJob{Module: d.c.module, Prefix: d.c.component(), List: pl, Count: -1, Banks: banks}
	if cm := lib.meta(d); cm != nil && cm.ModeParam != "" {
		if v, ok := lib.getter(d)(cm.ModeParam); ok {
			job.Set = append(job.Set, [2]string{cm.ModeParam, strings.TrimSpace(v)})
		}
	}
	scoutSem <- struct{}{}
	defer func() { <-scoutSem }()
	start := time.Now()
	res, err := runScoutChild(lib.h.modulesDir, job)
	if err != nil {
		return false, err
	}
	if len(res.Shelves) == 0 {
		return false, errors.New("the hidden instance told of none")
	}
	lib.keepShelves(d.c.module, pl, res.Shelves)
	named := 0
	for _, s := range res.Shelves {
		if len(s.Names) > 0 {
			named++
		}
	}
	log.Printf("sounds: %s: %d of its %d banks read from a hidden instance in %.1f s (%d with their names)", d.c.module, len(res.Shelves), len(banks), time.Since(start).Seconds(), named)
	return false, nil
}

// askBanks: bank_sounds_<row>, an instrument's own answer for a bank it does not stand in: the names, in order
func askBanks(get func(string) (string, bool), pl presetList, banks []bankRow) ([]bankShelf, bool) {
	if !pl.chooser() {
		return nil, false
	}
	var out []bankShelf
	for _, b := range banks {
		raw, ok := get(fmt.Sprintf("bank_sounds_%d", b.Index))
		var names []string
		if !ok || !strings.HasPrefix(strings.TrimSpace(raw), "[") || json.Unmarshal([]byte(raw), &names) != nil {
			return nil, false
		}
		out = append(out, bankShelf{Name: b.Name, Count: len(names), Names: names})
	}
	return out, true
}

// toldWait: how long an instrument may take to read what the files say
const toldWait = 30 * time.Second

// askTold: bank_tags_<row>, where an instrument has it: what the makers of that bank's sounds say they are, a list of tags
// for each sound, in order; "wait" while it still reads. Nothing is loaded for it. true: something is new.
func (lib *soundLib) askTold(d *device, banks []bankRow, wait time.Duration) bool {
	get, end, any := lib.getter(d), time.Now().Add(wait), false
	for _, b := range banks {
		raw, ok := get(fmt.Sprintf("bank_tags_%d", b.Index))
		for ok && strings.TrimSpace(raw) == "wait" && time.Now().Before(end) {
			time.Sleep(150 * time.Millisecond)
			raw, ok = get(fmt.Sprintf("bank_tags_%d", b.Index))
		}
		var tags, worked [][]string
		if !ok || json.Unmarshal([]byte(raw), &tags) != nil {
			return any
		}
		// and what the instrument worked out where they say nothing: answered apart, for it is a suggestion
		if raw, ok := get(fmt.Sprintf("bank_suggests_%d", b.Index)); !ok || json.Unmarshal([]byte(raw), &worked) != nil {
			worked = nil
		}
		k := d.c.module + "|" + b.Name
		lib.namesMu.Lock()
		if lib.told == nil {
			lib.told = map[string][][]string{}
		}
		if !reflect.DeepEqual(lib.told[k], tags) {
			lib.told[k], any = tags, true
		}
		if lib.worked == nil {
			lib.worked = map[string][][]string{}
		}
		if !reflect.DeepEqual(lib.worked[k], worked) {
			lib.worked[k], any = worked, true
		}
		lib.namesMu.Unlock()
	}
	return any
}

// toldTagsOf: what the maker of a sound in a bank says it is
func (lib *soundLib) toldTagsOf(module, bank string, index int) []string {
	lib.namesMu.Lock()
	defer lib.namesMu.Unlock()
	if l := lib.told[module+"|"+bank]; index >= 0 && index < len(l) {
		return l[index]
	}
	return nil
}

// workedTagsOf: what the instrument worked out of a sound in a bank: suggestions
func (lib *soundLib) workedTagsOf(module, bank string, index int) []string {
	lib.namesMu.Lock()
	defer lib.namesMu.Unlock()
	if l := lib.worked[module+"|"+bank]; index >= 0 && index < len(l) {
		return l[index]
	}
	return nil
}

func (lib *soundLib) keepShelves(module string, pl presetList, shelves []bankShelf) {
	put := func(ix *soundIndex) bool {
		any := false
		for _, s := range shelves {
			if s.Count < 0 {
				continue
			}
			k := shelfKey(pl.Mode, s.Name)
			any = ix.setShelf(k, s.Count, s.Start) || any
			if !pl.Jump && len(s.Names) == s.Count {
				any = ix.setNames(k, s.Names) || any
			}
		}
		return any
	}
	if put(lib.store.Index(module)) { // (written only where something is new)
		lib.store.Update(module, func(ix *soundIndex) { put(ix) }) //nolint:errcheck
	}
}

// surveyBudget: how long a hidden instance goes through banks; what it has by then is what is kept. In an app the hidden
// instance is in Pung's own process, beside what sounds.
func surveyBudget() time.Duration {
	if inApp() {
		return 15 * time.Second
	}
	return 45 * time.Second
}

// walkedNames: up to so many sounds in all are loaded one after another to hear their names, where the instrument names
// only the one it has
const walkedNames = 4096

// surveyWalk: the banks, one after another, in a hidden instance
func surveyWalk(c scoutChain, job scoutJob) ([]bankShelf, error) {
	pl := job.List
	for _, kv := range job.Set {
		c.set(kv[0], kv[1])
	}
	end := time.Now().Add(surveyBudget())
	at := func() int {
		if v, ok := c.get(pl.List); ok {
			if i, ok := pl.currentIndex(v); ok {
				return i
			}
		}
		return -1
	}
	if pl.Jump {
		return surveyJumps(c, job, at, end)
	}
	var out []bankShelf
	total, last := 0, -1
	for _, b := range job.Banks {
		if time.Now().After(end) {
			break
		}
		c.set(pl.BankSelect, fmt.Sprint(b.Index))
		n := settledCount(c, pl, b.Index, end)
		if n < 0 {
			continue
		}
		s := bankShelf{Name: b.Name, Count: n}
		if raw, ok := c.get(pl.Bulk); ok && pl.Bulk != "" {
			var names []string
			if json.Unmarshal([]byte(raw), &names) == nil && len(names) == n {
				s.Names = names
			}
		}
		if s.Names == nil && n > 0 && n <= scoutMaxCount {
			if _, ok := pl.nameAt(0, c.get); ok {
				for i := 0; i < n; i++ {
					name, _ := pl.nameAt(i, c.get)
					s.Names = append(s.Names, name)
				}
			}
		}
		if s.Names == nil && n > 0 && total+n <= walkedNames {
			j := scoutJob{List: pl, Count: n}
			if names, err := walkNames(c, j); err == nil {
				s.Names = names
			}
		} else if len(s.Names) > 0 && last < 0 {
			// believed only where the instrument, given a sound of it, calls it the same
			last = 0
			c.set(pl.List, pl.value(0))
			if !heardAs(c, pl, s.Names[0]) {
				return nil, fmt.Errorf("its list calls the first sound %q, the instrument does not", s.Names[0])
			}
		}
		total += n
		out = append(out, s)
	}
	return out, nil
}

// heardAs: the instrument calls the sound it has by that name, now or in a moment
func heardAs(c scoutChain, pl presetList, name string) bool {
	if pl.Name == "" {
		return true
	}
	for i := 0; i < 20; i++ {
		if v, ok := c.get(pl.Name); ok && strings.TrimSpace(v) == strings.TrimSpace(name) {
			return true
		}
		c.pause(50 * time.Millisecond)
	}
	return false
}

// settledCount: how many sounds the bank just chosen has, once the instrument is in it (-1: it did not say)
func settledCount(c scoutChain, pl presetList, bank int, end time.Time) int {
	prev := -2
	for i := 0; i < 100 && time.Now().Before(end); i++ {
		there := true
		if v, ok := c.get(pl.BankSelect); ok {
			if x, ok := (presetList{}).currentIndex(v); ok {
				there = x == bank
			}
		}
		if v, ok := c.get("is_loading"); ok && strings.TrimSpace(v) == "1" {
			there = false
		}
		n, ok := pl.count(c.get)
		if there && ok && n == prev {
			return n // (twice the same, a moment apart)
		}
		prev = -2
		if there && ok {
			prev = n
		}
		c.pause(10 * time.Millisecond)
	}
	return -1
}

// surveyJumps: a long list's categories: where each begins, and so how many it holds
func surveyJumps(c scoutChain, job scoutJob, at func() int, end time.Time) ([]bankShelf, error) {
	pl := job.List
	all, ok := pl.count(c.get)
	if !ok || all <= 0 {
		return nil, errors.New("the list has no length")
	}
	var out []bankShelf
	for _, b := range job.Banks {
		if time.Now().After(end) {
			return nil, errors.New("its categories take too long") // (a part of them would count wrong)
		}
		was := at() // (a jump nobody answered leaves it where it was: two would begin at one sound, below)
		c.set(pl.BankSelect, fmt.Sprint(b.Index))
		now := at()
		for i := 0; i < 20 && now == was; i++ {
			c.pause(10 * time.Millisecond)
			now = at()
		}
		if now < 0 {
			return nil, fmt.Errorf("where %q begins was not said", b.Name)
		}
		out = append(out, bankShelf{Name: b.Name, Start: now})
	}
	starts := make([]int, 0, len(out))
	for _, s := range out {
		starts = append(starts, s.Start)
	}
	sort.Ints(starts)
	for i := range starts {
		if i > 0 && starts[i] == starts[i-1] {
			return nil, errors.New("two of its categories begin at one sound")
		}
	}
	for i := range out {
		k := sort.SearchInts(starts, out[i].Start)
		to := all
		if k+1 < len(starts) {
			to = starts[k+1]
		}
		out[i].Count = to - out[i].Start
	}
	return out, nil
}
