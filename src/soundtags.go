package main

// soundtags.go: a sound's tags in the player's own library, with the player
// in the loop (the owner, 2026-12-06: "the tagging should happen locally
// (auto-tagging with human in the loop)").
//
// Three kinds, best evidence first, each saying where it came from:
//
//	you         a tag the player confirmed or added: their word, never
//	            argued with
//	maker       a tag the sound's maker gave it, when it came from the
//	            network: a person's word too, kept apart from the player's
//	sound       a tag its instrument worked out of the sound and of what is
//	            written on its file (soundmaker.go, suggestedTags): a
//	            suggestion like the next, and shown as one
//	name,       a tag Pung works out here (sndtags.go: the sound's name,
//	instrument  then its instrument), offline, nothing sent anywhere. Shown
//	            as a suggestion until the player confirms it.
//
// What the player decides is written where the sound is: for a preset of
// theirs, into its own file (pungMeta: Tags, and NotTags for a suggestion
// they removed, which is then never suggested again), so it travels with the
// file to their other Pungs (peersync.go) and, when they share, to the network
// (netlib.go offers pungMeta.Tags as the maker's word). A factory sound has
// no file of the player's: its tags are kept in the instrument's index here.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	tagByYou = "you" // the player confirmed or added it
)

// soundTagRow: one tag of a sound, as a page or the Push shows it
type soundTagRow struct {
	Tag  string `json:"tag"`
	Kind string `json:"kind"`          // you | maker | sound | name | instrument
	Why  string `json:"why,omitempty"` // where it came from, in words
}

// suggested: a tag Pung worked out, waiting for the player's word
func (r soundTagRow) suggested() bool { return r.Kind != tagByYou && r.Kind != tagByMaker }

// soundTags: a sound's tags. yours and maker are people's words; not are the
// suggestions the player removed. Yours first, then the maker's, then what
// Pung suggests where no person has spoken for that question already. worked:
// what its instrument worked out, a suggestion too.
func soundTags(name, module string, yours, maker, not []string, worked ...string) []soundTagRow {
	yours, maker = cleanTags(yours), cleanTags(append(append([]string{}, maker...), makerSoundTags(module, name)...)) // (a factory sound's maker is its instrument's: soundmaker.go)
	have := map[string]bool{}
	var out []soundTagRow
	for _, t := range yours {
		have[t] = true
		out = append(out, soundTagRow{Tag: t, Kind: tagByYou, Why: "yours"})
	}
	gone := map[string]bool{}
	for _, t := range not {
		gone[liveTag(t)] = true
	}
	for _, t := range maker {
		if !have[t] && !gone[t] {
			have[t] = true
			out = append(out, soundTagRow{Tag: t, Kind: tagByMaker, Why: "its maker tagged it so"})
		}
	}
	// the people's word on what KIND of sound it is goes in as the best
	// evidence, so a name never argues with it (deriveSoundTags: a rule
	// speaks only where none better has). Only that: a sound is one kind of
	// thing, but Dark and Evolving at once, so a player's Evolving must not
	// silence the Dark its name suggests (found by the test, 2026-12-06).
	var kind []string
	for _, t := range append(append([]string{}, yours...), maker...) {
		if saysKind(t) {
			kind = append(kind, t)
		}
	}
	for _, d := range deriveSoundTags(name, module, kind, worked...) {
		if d.Rule == tagByMaker || have[d.Tag] || gone[d.Tag] {
			continue
		}
		have[d.Tag] = true
		out = append(out, soundTagRow{Tag: d.Tag, Kind: d.Rule, Why: d.Why})
	}
	return out
}

// tagsAll: the tags alone, every kind (what a filter matches by default)
func tagsAll(rows []soundTagRow) []string {
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.Tag)
	}
	return out
}

// tagEdit: what the player said about a sound's tags. Confirm takes a
// suggestion (or the maker's tag) as theirs; Remove takes any tag off, and
// a suggestion removed is never suggested again; Add is a tag of their own.
type tagEdit struct {
	Confirm []string `json:"confirm,omitempty"`
	Remove  []string `json:"remove,omitempty"`
	Add     []string `json:"add,omitempty"`
}

func (e tagEdit) empty() bool { return len(e.Confirm)+len(e.Remove)+len(e.Add) == 0 }

// apply: the edit on what is kept (yours, not), seen against the rows as
// they stand. A tag outside Live's vocabulary is refused, not dropped
// quietly: the player pressed for it.
func (e tagEdit) apply(rows []soundTagRow, yours, not []string) ([]string, []string, error) {
	for _, t := range append(append([]string{}, e.Confirm...), e.Add...) {
		if t = liveTag(t); !soundVocabulary[t] || !soundGroups[tagGroup(t)] {
			return nil, nil, fmt.Errorf("%q is not one of Live's sound tags", t)
		}
	}
	set := map[string]bool{}
	for _, t := range cleanTags(yours) {
		set[t] = true
	}
	gone := map[string]bool{}
	for _, t := range not {
		gone[t] = true
	}
	shown := map[string]bool{}
	for _, r := range rows {
		shown[r.Tag] = true
	}
	for _, t := range e.Confirm {
		if !shown[t] {
			return nil, nil, fmt.Errorf("%q is not among its tags", t)
		}
		set[t], gone[t] = true, false
	}
	for _, t := range e.Add {
		set[t], gone[t] = true, false
	}
	for _, t := range e.Remove {
		delete(set, t)
		gone[t] = true // (a suggestion, or the maker's: never shown again; theirs: simply gone)
	}
	var y, n []string
	for t := range set {
		y = append(y, t)
	}
	for t, g := range gone {
		if g {
			n = append(n, t)
		}
	}
	if len(y) > maxSoundTags {
		return nil, nil, fmt.Errorf("a sound takes at most %d tags", maxSoundTags)
	}
	// (a word this Pung does not know stays in the file: another Pung may know it)
	return append(cleanTags(y), foreignTags(yours)...), sortedTags(n), nil
}

func sortedTags(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range in {
		if t != "" && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	sort.Strings(out)
	if len(out) > 64 { // (what was refused is remembered, within reason)
		out = out[:64]
	}
	return out
}

// ---- the player's own presets: the tags live in the file ------------------

// fileTags: what a preset's file says of its tags, as last read
type fileTags struct {
	size              int64
	mod               time.Time
	yours, maker, not []string
	worked            []string // what its instrument worked out when it was saved: suggestions
	// taken from the network with its sound as it came: the object's id and its maker, where the file says them
	net          bool
	netID, netBy string
	sound        string // its sound (stateHash): a sound the player took is its maker's however it was saved
	path         string
	origin       originFacts // where it came from, for what is offered to other players (origin.go)
	modules      bool        // its module wrote it into the folder itself: the instrument's, not the player's (modpresets.go)
}

// metaTags: a preset's tags from its file, read again only when the file
// changed (a list of hundreds of presets is drawn many times a second)
func (lib *soundLib) metaTags(module, name string) (yours, maker, not []string) {
	c := lib.metaOf(module, name)
	return c.yours, c.maker, c.not
}

// metaOf: what a preset's own file says beyond its sound - its tags, and where it came from - read once while the
// file does not move (a list of a thousand reads none of them again)
func (lib *soundLib) metaOf(module, name string) fileTags {
	_, path, err := lib.store.find(module, name)
	if err != nil {
		return fileTags{}
	}
	fi, err := os.Stat(path)
	if err != nil {
		return fileTags{}
	}
	lib.tagsMu.Lock()
	c, ok := lib.tagsRead[path]
	lib.tagsMu.Unlock()
	if ok && c.size == fi.Size() && c.mod.Equal(fi.ModTime()) {
		return c
	}
	c = fileTags{size: fi.Size(), mod: fi.ModTime(), path: path}
	if state, meta, err := lib.store.Read(module, name); err == nil {
		c.sound = stateHash(state)
		c.origin = factsOfPreset(module, lib.h.playerSpecs(module), meta, []byte(state))
		c.modules = meta == nil && lib.h != nil && lib.h.moduleOwnPreset(module, name)
		if meta != nil {
			c.yours, c.maker, c.not, c.worked = meta.Tags, meta.MakerTags, meta.NotTags, meta.Suggested
			// taken from the network, and its sound as it came: its maker's still (netlib.go, readPresetBy)
			if meta.From != nil && meta.From.Source == "network" && (meta.TakenState == "" || meta.TakenState == c.sound) {
				c.net, c.netID, c.netBy = true, meta.TakenID, meta.TakenMaker
			}
		}
	}
	lib.tagsMu.Lock()
	if lib.tagsRead == nil || len(lib.tagsRead) > 20000 {
		lib.tagsRead = map[string]fileTags{}
	}
	lib.tagsRead[path] = c
	lib.tagsMu.Unlock()
	return c
}

// madeOf: the list's "Made by" for a preset of the player's: nothing for their own (or one they changed), its maker
// for one taken from the network as it came - from its own note, else from what this Pung holds or heard of the
// object, else (a copy taken before the note was kept) the one preset of that name and instrument the network knows
func (lib *soundLib) madeOf(module, name string) *userMade {
	c := lib.metaOf(module, name)
	if !c.net {
		// saved anew with a sound the player took (Save As, Schwung's own browser): still its maker's
		n := lib.netw()
		id, ok := n.soundTaken(c.sound)
		if !ok {
			return nil
		}
		c.netID = id
	}
	m := &userMade{Net: true, By: c.netBy, ID: c.netID}
	if n := lib.netw(); n != nil && m.By == "" {
		if m.ID != "" {
			if m.By = n.heldBy("preset", m.ID); m.By == "" {
				m.By = n.objectBy("preset", m.ID)
			}
		} else {
			m.By, m.ID = n.presetByName(module, name)
		}
	}
	return m
}

// shareOf: the list's "Network" for a preset of the player's, and why where it says no (origin.go):
//
//	"shared"  it is offered to other players
//	"can"     it would be: the player does not share presets from this Pung (or is not in the network)
//	"home"    it stays with its player and their own Pungs: it was not created with the network
//	"maker"   taken from the network as it came: its maker offers it
func (lib *soundLib) shareOf(module, name string, made *userMade) (string, string) {
	if lib.h == nil {
		return "", ""
	}
	if made != nil {
		return "maker", "Its maker offers it to the network. Change it and it is yours to share."
	}
	n := lib.netw()
	if n != nil && n.excluded(module) {
		return "home", "Its instrument needs files of your own, and nothing for it is on the network."
	}
	if n != nil && n.unpublished(module) {
		return "home", "Its instrument is not in the published catalog, so nothing made with it goes to other players. It stays with you and your own Pungs."
	}
	c := lib.metaOf(module, name)
	if c.path == "" || c.modules {
		return "", "" // (one its instrument wrote there itself is the instrument's: never offered, and nothing to say)
	}
	f := c.origin
	f.Net = f.Net || (n != nil && n.came(c.path))
	if n == nil || !n.seeder() || f.Home == homeOpened {
		if why := lib.h.staysHome(f, c.mod); why != "" {
			if why == homeMine {
				return "mine", forMineWords
			}
			return "home", homeWords[why] + " It stays with you and your own Pungs."
		}
	}
	if n == nil || !n.on() || !n.shares().Presets {
		return "can", "Made with the network: other players get it once you share presets (Setup)."
	}
	return "shared", "Made with the network: other players can take it."
}

func (lib *soundLib) netw() *network {
	if lib.h == nil {
		return nil
	}
	return lib.h.netw
}

// userTags: a preset's tags, from its file (and from the index, where an
// older Pung kept a player's tags: read, never written there again)
func (lib *soundLib) userTags(module, name string, ix *soundIndex) []soundTagRow {
	yours, maker, not := lib.metaTags(module, name)
	if ix != nil {
		yours = append(append([]string{}, yours...), ix.Tags["user:"+name]...)
	}
	return soundTags(name, module, yours, maker, not, lib.metaOf(module, name).worked...)
}

// tagUser: the player's word on one of their presets, into its file
func (lib *soundLib) tagUser(module, name string, e tagEdit) ([]soundTagRow, error) {
	ix := lib.store.Index(module)
	rows := lib.userTags(module, name, ix)
	var out []soundTagRow
	err := lib.store.EditMeta(module, name, func(m *pungMeta) error {
		yours := append(append([]string{}, m.Tags...), ix.Tags["user:"+name]...)
		y, n, err := e.apply(rows, yours, m.NotTags)
		if err != nil {
			return err
		}
		m.Tags, m.NotTags = y, n
		out = soundTags(name, module, m.Tags, m.MakerTags, m.NotTags, m.Suggested...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(ix.Tags["user:"+name]) > 0 { // (now in the file, where it travels)
		lib.store.Update(module, func(ix *soundIndex) { delete(ix.Tags, "user:"+name) }) //nolint:errcheck
	}
	if lib.h != nil {
		lib.h.peersKick() // (the player's other Pungs have it at once: ownFolders)
	}
	return out, nil
}

// ---- factory sounds: no file of the player's, so the index keeps them -----

func factoryTagKey(bank string, index int) string {
	return "factory:" + bank + ":" + strconv.Itoa(index)
}

func (lib *soundLib) factoryTags(module, bank string, index int, name string, ix *soundIndex) []soundTagRow {
	k := factoryTagKey(bank, index)
	return soundTags(name, module, ix.Tags[k], lib.toldTagsOf(module, bank, index), ix.NotTags[k], lib.workedTagsOf(module, bank, index)...)
}

func (lib *soundLib) tagFactory(module, bank string, index int, e tagEdit) ([]soundTagRow, error) {
	if index < 0 {
		return nil, errors.New("which factory sound?")
	}
	var out []soundTagRow
	var ferr error
	told, worked := lib.toldTagsOf(module, bank, index), lib.workedTagsOf(module, bank, index)
	err := lib.store.Update(module, func(ix *soundIndex) {
		name := ix.nameOf(bank, index)
		k := factoryTagKey(bank, index)
		rows := soundTags(name, module, ix.Tags[k], told, ix.NotTags[k], worked...)
		y, n, err := e.apply(rows, ix.Tags[k], ix.NotTags[k])
		if err != nil {
			ferr = err
			return
		}
		if ix.NotTags == nil {
			ix.NotTags = map[string][]string{}
		}
		setOrDrop(ix.Tags, k, y)
		setOrDrop(ix.NotTags, k, n)
		out = soundTags(name, module, y, told, n, worked...)
	})
	if ferr != nil {
		return nil, ferr
	}
	return out, err
}

func setOrDrop(m map[string][]string, k string, v []string) {
	if len(v) == 0 {
		delete(m, k)
		return
	}
	m[k] = v
}

// tagSound: the edit for whichever sound a page or the Push names
func (lib *soundLib) tagSound(module string, ref soundRef, e tagEdit) ([]soundTagRow, error) {
	if notModule(module) {
		return nil, errors.New("no such instrument")
	}
	switch ref.Source {
	case "user":
		if strings.TrimSpace(ref.Name) == "" {
			return nil, errors.New("which preset?")
		}
		return lib.tagUser(module, ref.Name, e)
	case "factory":
		return lib.tagFactory(module, ref.Bank, ref.Index, e)
	}
	return nil, errors.New("only your presets and factory sounds are tagged here")
}

// ---- the calls ---------------------------------------------------------------

// tagGroups: Live's sound tags, by group, as a picker offers them
func tagGroups() []map[string]any {
	var out []map[string]any
	for _, g := range tagGroupsLive {
		var tags []string
		for _, t := range abletonTagsTable.Vocabulary {
			if tagGroup(t) == g {
				tags = append(tags, t)
			}
		}
		sort.Strings(tags)
		out = append(out, map[string]any{"group": g, "tags": tags})
	}
	return out
}

func (lib *soundLib) tagRoutes(mux *http.ServeMux) {
	// GET: the tags Live knows, by group; or one sound's tags
	mux.HandleFunc("GET /api/library/tags", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "groups": tagGroups()})
	})
	mux.HandleFunc("GET /api/library/{module}/tags", func(w http.ResponseWriter, r *http.Request) {
		module, q := r.PathValue("module"), r.URL.Query()
		if notModule(module) {
			fail(w, 400, "no such instrument")
			return
		}
		ix := lib.store.Index(module)
		var rows []soundTagRow
		switch q.Get("source") {
		case "user":
			rows = lib.userTags(module, q.Get("name"), ix)
		case "factory":
			i, err := strconv.Atoi(q.Get("index"))
			if err != nil {
				fail(w, 400, "which factory sound?")
				return
			}
			name := q.Get("name")
			if name == "" {
				name = ix.nameOf(q.Get("bank"), i)
			}
			rows = lib.factoryTags(module, q.Get("bank"), i, name, ix)
		default:
			fail(w, 400, "source is user or factory")
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "tagged": rowsOrNone(rows)})
	})
	// POST {source, name | bank+index, confirm, remove, add}: the player's word
	mux.HandleFunc("POST /api/library/{module}/tags", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			soundRef
			tagEdit
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&b) != nil || b.tagEdit.empty() {
			fail(w, 400, `body must be {"source":"user","name":...,"confirm":[...],"remove":[...],"add":[...]}`)
			return
		}
		rows, err := lib.tagSound(r.PathValue("module"), b.soundRef, b.tagEdit)
		if err != nil {
			fail(w, 400, "%v", err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "tagged": rowsOrNone(rows)})
	})
}

func rowsOrNone(r []soundTagRow) []soundTagRow {
	if r == nil {
		return []soundTagRow{}
	}
	return r
}
