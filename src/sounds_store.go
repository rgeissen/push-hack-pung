package main

// sounds_store.go: user sounds, as Schwung's user presets, file for file, and
// Pung's library index beside them (docs/PRESETS.md).
//
// Schwung's format (src/shadow/shadow_ui_presets.mjs), which a Move must
// still read after Pung wrote it, and Pung must read after a Move wrote it:
//
//	<root>/<module-id>/<stem>.json
//	{"name":"Fat Brass","module":"obxd","version":1,"state":{...}}
//
//   - "name" first: Move takes the list's names from the file's text with a
//     regular expression, not by parsing it.
//   - "state" is the module's <prefix>:state: inline when it is JSON, else a
//     JSON string.
//   - a sound is found by its name, never by its file name.
//   - Save As never overwrites: a clashing name gets " 2", " 3" (case
//     blind), and so does a clashing file.
//
// Pung adds a "pung" object after "state" (Move ignores it, and drops it if
// it saves the sound again) and the index file ".pung" in the same folder
// (no ".json": Move does not list it).

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf16"
)

const presetFormatVersion = 1

// userSound: one of a module's saved sounds.
type userSound struct {
	Name string `json:"name"`
	File string `json:"-"` // its file in the module's folder
}

// pungMeta: what Pung keeps in a sound's own file (Move ignores it).
type pungMeta struct {
	Created string `json:"created,omitempty"`
	// Tags: the player's own word on what the sound is (soundtags.go); what
	// travels to their other Pungs with the file, and to the network as the
	// maker's word when they share it
	Tags []string  `json:"tags,omitempty"`
	From *soundRef `json:"from,omitempty"` // the sound it was saved from
	// MakerTags: what its maker tagged it, for a sound taken from the network
	MakerTags []string `json:"maker_tags,omitempty"`
	// Suggested: what its instrument worked out of the sound when it was saved: a suggestion until its player says
	// yes, never offered to other players as anybody's word
	Suggested []string `json:"suggested_tags,omitempty"`
	// Maker: who made the sound, where its file says so (a bank brought over for its maker: pung.live's seeder
	// names Lucy Blake on the banks it seeds). It is its sharer's word, and travels as the sound's "by" (netlib.go, readPreset)
	Maker string `json:"maker,omitempty"`
	// NotTags: what Pung suggested and the player took off: never suggested again
	NotTags []string `json:"not_tags,omitempty"`
	// TakenState: for a sound taken from the network, its state's hash as it
	// came (stateHash). While the sound still hashes to it, it is the maker's
	// sound and never offered as this player's; changed, it is theirs (netlib.go)
	TakenState string `json:"taken_state,omitempty"`
	TakenID    string `json:"taken_id,omitempty"`    // and the object it was on the network (heldItems)
	TakenMaker string `json:"taken_maker,omitempty"` // and who made it, as the network named them (the list's "Made by")
	// Where it came from, for what is offered to other players (origin.go: only what was created with the network).
	// Made: it was saved in Pung by its player, on that deployment. Brought: why it stays with its player, where a
	// save or an import decided it (it came as a file; it was saved from one that did; from a bank of the player's
	// own). OnNet: it is built on something taken from the network.
	Made    *soundMade `json:"made,omitempty"`
	Brought string     `json:"brought,omitempty"`
	// For: who may have it, where its player chose: "mine", only their own Pungs ("" everybody: keepfor.go)
	For   string `json:"for,omitempty"`
	OnNet bool   `json:"on_network,omitempty"`
	// Same: it was saved from another sound with nothing changed: that sound's hash (stateHash). While it still hashes
	// to it, it is a copy and not offered to other players; changed, it is (origin.go)
	Same string `json:"same,omitempty"`
}

type soundStore struct {
	// onRenamed, onDeleted: a preset of the player's got another name or went
	// (the collections follow: collections.go)
	onRenamed func(module, from, to string)
	// onMoved: ... and its file with it: from this one, whose content was that, to this one. Called with no lock held
	onMoved   func(old, sha, path string)
	onDeleted func(module, name string)

	root string // .../presets
	mu   sync.Mutex

	// the name in each file, as last read: List reads a file again only
	// where its size or time moved. Save As lists the folder to find a free
	// name, and reading every file for it made the n-th save of a module
	// read n files: on Windows, where each open costs most of a millisecond
	// (the virus scanner looks at it), 1800 saves took 512 s and one save
	// in a library of 2000 took a second and a half (found 2026-12-04).
	namesMu sync.Mutex
	names   map[string]soundName
}

type soundName struct {
	size int64
	mod  time.Time
	name string
}

// soundNameReads counts the files List opened (the test of the above)
var soundNameReads atomic.Int64

// wrote: the store wrote this file under this name; its bytes are known, so
// the list need not open it again however fresh it is (a run of saves would
// otherwise read every file it had just written, each time).
func (st *soundStore) wrote(path, name string) {
	fi, err := os.Stat(path)
	if err != nil {
		return
	}
	st.namesMu.Lock()
	if st.names == nil || len(st.names) > 100000 {
		st.names = map[string]soundName{}
	}
	st.names[path] = soundName{size: fi.Size(), mod: fi.ModTime(), name: name}
	st.namesMu.Unlock()
}

// nameOf: the name a sound's file gives itself, from what List knows where
// the file has not moved. A file written just now is read again each time:
// rewritten within the clock's tick it may keep its size and time
// (dirSettled, as the network's library).
func (st *soundStore) nameOf(path string, e os.DirEntry) (string, bool) {
	var size int64
	var mod time.Time
	if fi, err := e.Info(); err == nil {
		size, mod = fi.Size(), fi.ModTime()
		st.namesMu.Lock()
		got, ok := st.names[path]
		st.namesMu.Unlock()
		if ok && got.size == size && got.mod.Equal(mod) {
			return got.name, got.name != ""
		}
	}
	soundNameReads.Add(1)
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	name := ""
	if m := nameInFile.FindSubmatch(raw); m != nil {
		name = string(m[1])
	}
	if !mod.IsZero() && time.Since(mod) > dirSettled {
		st.namesMu.Lock()
		if st.names == nil || len(st.names) > 100000 {
			st.names = map[string]soundName{}
		}
		st.names[path] = soundName{size: size, mod: mod, name: name}
		st.namesMu.Unlock()
	}
	return name, name != ""
}

var errNoSound = errors.New("no such preset")

// notModule: folders in the presets root that are not a module's.
func notModule(id string) bool {
	return id == "" || id == "track_presets" || strings.HasPrefix(id, ".") || strings.ContainsAny(id, `/\`)
}

func (st *soundStore) dir(module string) (string, error) {
	if notModule(module) {
		return "", fmt.Errorf("no presets for %q", module)
	}
	return filepath.Join(st.root, module), nil
}

var nameInFile = regexp.MustCompile(`"name"\s*:\s*"([^"]+)"`)

// List: the module's sounds, by name (case blind), as Move lists them.
func (st *soundStore) List(module string) ([]userSound, error) {
	dir, err := st.dir(module)
	if err != nil {
		return nil, err
	}
	ents, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []userSound
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".json") || strings.HasPrefix(n, ".") {
			continue
		}
		name := strings.TrimSuffix(n, ".json")
		if got, ok := st.nameOf(filepath.Join(dir, n), e); ok {
			name = got
		}
		out = append(out, userSound{Name: name, File: n})
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

func (st *soundStore) find(module, name string) (userSound, string, error) {
	list, err := st.List(module)
	if err != nil {
		return userSound{}, "", err
	}
	dir, _ := st.dir(module)
	for _, s := range list {
		if s.Name == name {
			return s, filepath.Join(dir, s.File), nil
		}
	}
	return userSound{}, "", errNoSound
}

// Read: a sound's state, as the module is given it (<prefix>:state), and
// Pung's notes on it.
func (st *soundStore) Read(module, name string) (string, *pungMeta, error) {
	_, path, err := st.find(module, name)
	if err != nil {
		return "", nil, err
	}
	raw, err := readSound(path) // (whole: a sound's tables may be stored once, soundpieces.go)
	if err != nil {
		return "", nil, err
	}
	var doc struct {
		Module string          `json:"module"`
		State  json.RawMessage `json:"state"`
		Pung   *pungMeta       `json:"pung"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return "", nil, fmt.Errorf("%s: %v", filepath.Base(path), err)
	}
	if doc.Module != "" && doc.Module != module {
		return "", nil, fmt.Errorf("%q is a preset for %s", name, doc.Module)
	}
	return stateFromFile(doc.State), doc.Pung, nil
}

// stateFromFile: a JSON string is its text; anything else is the JSON itself.
func stateFromFile(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}

// SaveAs writes a new sound and returns the name it got (never overwrites).
func (st *soundStore) SaveAs(module, name, state string, meta *pungMeta) (string, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	dir, err := st.dir(module)
	if err != nil {
		return "", err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Preset"
	}
	list, err := st.List(module)
	if err != nil {
		return "", err
	}
	name = uniqueName(name, list)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := uniquePath(dir, fileStem(name))
	if err := writeSound(path, name, module, state, meta); err != nil {
		return "", err
	}
	st.wrote(path, name)
	return name, nil
}

// Save overwrites the sound called name (it must exist).
func (st *soundStore) Save(module, name, state string, meta *pungMeta) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	_, path, err := st.find(module, name)
	if err != nil {
		return err
	}
	if err := writeSound(path, name, module, state, meta); err != nil {
		return err
	}
	st.wrote(path, name)
	return nil
}

func (st *soundStore) Delete(module, name string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	_, path, err := st.find(module, name)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	if st.onDeleted != nil {
		st.onDeleted(module, name)
	}
	return nil
}

// Rename gives a sound another name (and file); returns the name it got.
func (st *soundStore) Rename(module, name, to string) (string, error) {
	state, meta, err := st.Read(module, name)
	if err != nil {
		return "", err
	}
	moved := func() {}
	defer func() { moved() }()
	st.mu.Lock()
	defer st.mu.Unlock()
	_, old, err := st.find(module, name)
	if err != nil {
		return "", err
	}
	to = strings.TrimSpace(to)
	if to == "" || to == name {
		return name, nil
	}
	list, _ := st.List(module)
	var others []userSound
	for _, s := range list {
		if s.Name != name {
			others = append(others, s)
		}
	}
	to = uniqueName(to, others)
	dir, _ := st.dir(module)
	path := filepath.Join(dir, fileStem(to)+".json")
	if path != old {
		if _, err := os.Stat(path); err == nil {
			path = uniquePath(dir, fileStem(to)) // another sound's file has that stem
		}
	}
	if err := writeSound(path, to, module, state, meta); err != nil {
		return "", err
	}
	st.wrote(path, to)
	if path != old {
		sha, _, _, err := soundSha(old)
		if os.Remove(old); err == nil && st.onMoved != nil {
			moved = func() { st.onMoved(old, sha, path) }
		}
	}
	if st.onRenamed != nil && to != name {
		st.onRenamed(module, name, to)
	}
	return to, nil
}

// EditMeta: Pung's notes on one of the player's presets changed in place:
// the state, the name and the file stay as they are. f may refuse.
func (st *soundStore) EditMeta(module, name string, f func(m *pungMeta) error) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	_, path, err := st.find(module, name)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var doc struct {
		Module string          `json:"module"`
		State  json.RawMessage `json:"state"`
		Pung   *pungMeta       `json:"pung"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("%s: %v", filepath.Base(path), err)
	}
	if doc.Module != "" && doc.Module != module {
		return fmt.Errorf("%q is a preset for %s", name, doc.Module)
	}
	m := doc.Pung
	if m == nil {
		m = &pungMeta{}
	}
	if err := f(m); err != nil {
		return err
	}
	if err := writeSound(path, name, module, stateFromFile(doc.State), m); err != nil {
		return err
	}
	st.wrote(path, name)
	return nil
}

// fileStem: Schwung's safeFileStem.
func fileStem(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r == '/' || r == '\\' || r < 0x20 {
			continue
		}
		b.WriteRune(r)
	}
	// (never a dot first: such a file is hidden, and the sound was saved and gone. A DX7 voice called ".cP 9", 2026-12-28.
	// Its name, inside the file, keeps it)
	if s := strings.TrimSpace(strings.TrimLeft(b.String(), ". \t")); s != "" {
		return s
	}
	return "Preset"
}

// uniqueName: name, else "name 2", "name 3", ... (Schwung compares names
// case blind).
func uniqueName(name string, list []userSound) string {
	taken := map[string]bool{}
	for _, s := range list {
		taken[strings.ToLower(s.Name)] = true
	}
	if !taken[strings.ToLower(name)] {
		return name
	}
	for i := 2; ; i++ {
		n := name + " " + strconv.Itoa(i)
		if !taken[strings.ToLower(n)] {
			return n
		}
	}
}

func uniquePath(dir, stem string) string {
	p := filepath.Join(dir, stem+".json")
	for i := 2; ; i++ {
		if _, err := os.Stat(p); os.IsNotExist(err) {
			return p
		}
		p = filepath.Join(dir, stem+" "+strconv.Itoa(i)+".json")
	}
}

// encodeJSON: JSON as JavaScript writes it (no HTML escapes, no newline).
func encodeJSON(v any) []byte {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.Encode(v) //nolint:errcheck // strings and plain structs
	return bytes.TrimRight(b.Bytes(), "\n")
}

// soundFile renders a sound in Schwung's key order: name, module, version,
// state, then Pung's notes.
func soundFile(name, module, state string, meta *pungMeta) []byte {
	var b bytes.Buffer
	b.WriteString(`{"name":`)
	b.Write(encodeJSON(name))
	b.WriteString(`,"module":`)
	b.Write(encodeJSON(module))
	b.WriteString(`,"version":` + strconv.Itoa(presetFormatVersion) + `,"state":`)
	var c bytes.Buffer
	if t := strings.TrimSpace(state); t != "" && json.Valid([]byte(t)) && json.Compact(&c, []byte(t)) == nil {
		b.Write(c.Bytes()) // JSON: inline, as JSON.stringify(JSON.parse(state))
	} else {
		b.Write(encodeJSON(state))
	}
	if meta != nil {
		b.WriteString(`,"pung":`)
		b.Write(encodeJSON(meta))
	}
	b.WriteString("}")
	return b.Bytes()
}

func writeSound(path, name, module, state string, meta *pungMeta) error {
	tmp := filepath.Join(filepath.Dir(path), ".tmp-"+strconv.FormatInt(time.Now().UnixNano(), 36))
	if err := os.WriteFile(tmp, soundFile(name, module, state, meta), 0o644); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// stateHash: Schwung's hashState (current_preset.mjs), FNV-1a style over the
// state's UTF-16 code units, with the length: "811c9dc5:0" for "". A sound
// whose state no longer hashes to what it was loaded as is edited.
func stateHash(s string) string {
	u := utf16.Encode([]rune(s))
	h := uint32(0x811c9dc5)
	for _, c := range u {
		h ^= uint32(c)
		h += (h << 1) + (h << 4) + (h << 7) + (h << 8) + (h << 24)
	}
	return strconv.FormatUint(uint64(h), 16) + ":" + strconv.Itoa(len(u))
}

// ---- the library index ----------------------------------------------------

// soundRef names one sound: a factory one by its place (and the name it was
// last heard as), a user one by its name.
type soundRef struct {
	Source string `json:"source"` // factory | user | network
	Bank   string `json:"bank,omitempty"`
	Index  int    `json:"index"`
	Name   string `json:"name,omitempty"`
	// Label: what a sound is called where its Name is not a name - a sound
	// from the network, which is named by its checksum (netsounds.go)
	Label string `json:"label,omitempty"`
}

func (r soundRef) same(o soundRef) bool {
	if r.Source != o.Source {
		return false
	}
	if r.Source == "user" || r.Source == "network" {
		return r.Name == o.Name
	}
	return r.Bank == o.Bank && r.Index == o.Index
}

const maxRecent = 32

// userBank: a bank of the player's own presets, made in the preset browser.
//
// A module's FACTORY presets come in FACTORY BANKS, which are the module's
// own and are chosen through its own parameters (sounds_source.go). A
// player's presets are theirs, and so are the banks they put them in: a
// USER BANK is a name and the presets in it, kept here and nowhere else -
// the files stay where they are, flat in the module's folder, so an Ableton
// Move still reads them and nothing of the network's shape changes.
//
// A preset is in at most ONE bank, as a factory preset is in one factory
// bank. That is the model the hardware browser is built on (Source > Bank >
// Preset), and it is what makes "unfiled" mean something.
type userBank struct {
	Name    string   `json:"name"`
	Presets []string `json:"presets"`
}

// soundIndex: ".pung" in a module's folder.
type soundIndex struct {
	Version    int                          `json:"version"`
	Favourites []soundRef                   `json:"favourites"`
	Recent     []soundRef                   `json:"recent"`
	Banks      []userBank                   `json:"banks,omitempty"`    // the player's own banks
	Tags       map[string][]string          `json:"tags,omitempty"`     // "factory:<bank>:<index>" -> the player's tags ("user:<name>": an older Pung's, read once)
	NotTags    map[string][]string          `json:"not_tags,omitempty"` // "factory:<bank>:<index>" -> suggestions the player took off
	Names      map[string]map[string]string `json:"names,omitempty"`    // "factory/<bank>" -> index -> name
	// how many sounds a bank of the instrument's holds, and where a category of one long list begins: the same keys (sounds_banks.go)
	Counts map[string]int `json:"counts,omitempty"`
	Starts map[string]int `json:"starts,omitempty"`
}

// ---- the player's own banks ------------------------------------------------

const maxUserBanks = 64

// bankOf: the bank a preset of the player's is in ("" where it is in none)
func (ix *soundIndex) bankOf(preset string) string {
	for _, b := range ix.Banks {
		for _, p := range b.Presets {
			if p == preset {
				return b.Name
			}
		}
	}
	return ""
}

// makeBank: a bank of that name, made if it is not there. It answers the
// name it has (a name that is taken gets a number, as Save As does).
func (ix *soundIndex) makeBank(name string) (string, error) {
	name = cleanBankName(name)
	if name == "" {
		return "", errors.New("a bank needs a name")
	}
	if len(ix.Banks) >= maxUserBanks {
		return "", fmt.Errorf("%d banks is as many as one instrument keeps", maxUserBanks)
	}
	try := name
	for i := 2; ; i++ {
		taken := false
		for _, b := range ix.Banks {
			if strings.EqualFold(b.Name, try) {
				taken = true
			}
		}
		if !taken {
			break
		}
		try = fmt.Sprintf("%s %d", name, i)
	}
	ix.Banks = append(ix.Banks, userBank{Name: try, Presets: []string{}})
	return try, nil
}

func (ix *soundIndex) renameBank(from, to string) error {
	to = cleanBankName(to)
	if to == "" {
		return errors.New("a bank needs a name")
	}
	at := -1
	for i, b := range ix.Banks {
		if b.Name == from {
			at = i
		} else if strings.EqualFold(b.Name, to) {
			return fmt.Errorf("there is a bank called %q already", b.Name)
		}
	}
	if at < 0 {
		return fmt.Errorf("no bank called %q", from)
	}
	ix.Banks[at].Name = to
	return nil
}

// removeBank: the bank goes; the presets in it stay where they are and are
// in no bank afterwards. Nothing of the player's is ever deleted by this.
func (ix *soundIndex) removeBank(name string) error {
	for i, b := range ix.Banks {
		if b.Name == name {
			ix.Banks = append(ix.Banks[:i], ix.Banks[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("no bank called %q", name)
}

// putInBank: a preset into a bank, or out of every bank (bank "")
func (ix *soundIndex) putInBank(preset, bank string) error {
	for i := range ix.Banks { // out of the one it was in
		keep := ix.Banks[i].Presets[:0]
		for _, p := range ix.Banks[i].Presets {
			if p != preset {
				keep = append(keep, p)
			}
		}
		ix.Banks[i].Presets = append([]string{}, keep...)
	}
	if bank == "" {
		return nil
	}
	for i := range ix.Banks {
		if ix.Banks[i].Name == bank {
			ix.Banks[i].Presets = append(ix.Banks[i].Presets, preset)
			return nil
		}
	}
	return fmt.Errorf("no bank called %q", bank)
}

// cleanBankName: a name a bank may have - one line, no path, not endless
func cleanBankName(s string) string {
	s = strings.TrimSpace(s)
	out := make([]rune, 0, 40)
	for _, r := range s {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`/\:*?"<>|`, r) {
			continue
		}
		out = append(out, r)
		if len(out) >= 40 {
			break
		}
	}
	return strings.TrimSpace(string(out))
}

func (st *soundStore) indexPath(module string) (string, error) {
	dir, err := st.dir(module)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, ".pung"), nil
}

// Index: the module's index (empty if it has none yet).
func (st *soundStore) Index(module string) *soundIndex {
	ix := &soundIndex{Version: 1}
	if p, err := st.indexPath(module); err == nil {
		if raw, err := os.ReadFile(p); err == nil {
			json.Unmarshal(raw, ix) //nolint:errcheck // a damaged index starts again
		}
	}
	if ix.Tags == nil {
		ix.Tags = map[string][]string{}
	}
	if ix.Names == nil {
		ix.Names = map[string]map[string]string{}
	}
	return ix
}

// Update changes the module's index under the store's lock and saves it.
func (st *soundStore) Update(module string, f func(ix *soundIndex)) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	ix := st.Index(module)
	f(ix)
	p, err := st.indexPath(module)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, encodeJSON(ix), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func (ix *soundIndex) isFavourite(r soundRef) bool {
	for _, f := range ix.Favourites {
		if f.same(r) {
			return true
		}
	}
	return false
}

// toggleFavourite stars or unstars r; reports whether it is now a favourite.
func (ix *soundIndex) toggleFavourite(r soundRef) bool {
	for i, f := range ix.Favourites {
		if f.same(r) {
			ix.Favourites = append(ix.Favourites[:i], ix.Favourites[i+1:]...)
			return false
		}
	}
	ix.Favourites = append(ix.Favourites, r)
	return true
}

func (ix *soundIndex) addRecent(r soundRef) {
	out := []soundRef{r}
	for _, x := range ix.Recent {
		if !x.same(r) && len(out) < maxRecent {
			out = append(out, x)
		}
	}
	ix.Recent = out
}

func namesKey(bank string) string { return "factory/" + bank }

// learnName records a factory sound's name as it was heard.
func (ix *soundIndex) learnName(bank string, index int, name string) bool {
	name = strings.TrimSpace(name)
	if name == "" || isSentinelName(name) {
		return false
	}
	k := namesKey(bank)
	if ix.Names[k] == nil {
		ix.Names[k] = map[string]string{}
	}
	i := strconv.Itoa(index)
	if ix.Names[k][i] == name {
		return false
	}
	ix.Names[k][i] = name
	return true
}

func (ix *soundIndex) nameOf(bank string, index int) string {
	return ix.Names[namesKey(bank)][strconv.Itoa(index)]
}

// isSentinelName: what modules answer in place of a name (the survey,
// docs/PRESETS.md): never learned as one.
func isSentinelName(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "loading...", "loading", "---", "edited", "(no files)", "no presets", "-1":
		return true
	}
	return strings.HasSuffix(s, " (no ROM)")
}

// rename the index's references to a renamed user sound.
func (ix *soundIndex) renameUser(from, to string) {
	for i := range ix.Favourites {
		if ix.Favourites[i].Source == "user" && ix.Favourites[i].Name == from {
			ix.Favourites[i].Name = to
		}
	}
	for i := range ix.Recent {
		if ix.Recent[i].Source == "user" && ix.Recent[i].Name == from {
			ix.Recent[i].Name = to
		}
	}
	if t, ok := ix.Tags["user:"+from]; ok {
		delete(ix.Tags, "user:"+from)
		ix.Tags["user:"+to] = t
	}
	for i := range ix.Banks {
		for j, p := range ix.Banks[i].Presets {
			if p == from {
				ix.Banks[i].Presets[j] = to
			}
		}
	}
}

// forgetUser drops a deleted user sound from the index.
func (ix *soundIndex) forgetUser(name string) {
	keep := func(list []soundRef) []soundRef {
		var out []soundRef
		for _, r := range list {
			if !(r.Source == "user" && r.Name == name) {
				out = append(out, r)
			}
		}
		return out
	}
	ix.Favourites, ix.Recent = keep(ix.Favourites), keep(ix.Recent)
	delete(ix.Tags, "user:"+name)
	ix.putInBank(name, "") //nolint:errcheck
}
