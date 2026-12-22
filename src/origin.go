package main

// origin.go: what a player made with the network, told from what they brought into it.
//
// The rule (the owner, 2026-12-13): **only what was created with the network is shared with other players**, and
// Pung decides it by itself - no question at the moment of sharing, no "this is mine" to press. He cannot put a
// lawyer or a company between himself and a claim yet, a library holds what its player made AND what they bought,
// and the sharing switch could not tell the two apart: a bought bank dropped into a folder went to every stranger
// the moment sharing was on. Asking the player at every share was the friction that would have ended the sharing.
//
// So a preset is offered to other players only when
//
//  1. it was SAVED IN PUNG by its player, on one of their own deployments (pungMeta.Made: where and when; another
//     player's file, exported and brought in, names a deployment that is not theirs), or, on a Move, saved in
//     Schwung while Pung Sync saw the same sound in a slot (originmove.go);
//  2. it was not saved from what was brought in (Brought: a preset that came as a file, one saved from such a
//     preset, one saved from a bank the instrument does not ship itself);
//  3. its sound does not lean on a file of its player's (a sample, a soundfont, a bank file: stateLeans);
//  4. its instrument is on the network at all (an emulator's is not: netlib.go, excluded).
//
// What is built on something taken from the network is the network's all along (OnNet), with its maker's credit.
// What a Pung saved before it knew this rule counts as made (originSince); on a Move, which has no record of its
// own, what it held before does. pung.live's seeder is the one door for work made elsewhere: what it holds was
// brought in for its maker with their word, and it offers all of it (network.go, seeder).
//
// AMONG A PLAYER'S OWN DEPLOYMENTS NOTHING OF THIS APPLIES: everything of theirs travels as before (peersync.go).
// This decides what is OFFERED TO OTHERS, in one place (netlib.go, readPresetBy), and what the library says of a
// sound ("Made here", "Stays with you").

import (
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// soundMade: a sound saved in Pung by its player
type soundMade struct {
	By string `json:"by"` // the deployment it was saved on (its certificate's fingerprint, or its own word where it has none)
	At string `json:"at"`
}

// why a sound stays with its player (pungMeta.Brought, and what staysHome answers)
const (
	homeFile  = "file"  // it came as a file from outside Pung
	homeFrom  = "from"  // it was saved from a sound that was brought in
	homeBank  = "bank"  // it was saved from a bank its instrument does not ship
	homeLeans = "leans" // its sound uses a file of its player's
	homeOther = "other" // it was saved on a Pung that is not this player's
	homeOlder = "older" // it was saved by a Pung of before this rule, after this one learned it
	homeMixed = "mixed" // saved on a Move, in an instrument that holds files of its player's there (originmove.go)
	homePoint = "point" // it names its sound by a file on one machine, and does not carry it (a Vivace preset saved in Schwung before the witness)
)

// homeWords: the same, as the library says it
var homeWords = map[string]string{
	homeFile:  "Pung did not see it being made: it came as a file, or was saved in Schwung while Pung Sync was not watching.",
	homeFrom:  "It was saved from a sound that was brought in.",
	homeBank:  "It was saved from a bank of your own files.",
	homeLeans: "Its sound uses a file of yours.",
	homeOther: "It was saved on a Pung that is not one of yours.",
	homeOlder: "It was saved on one of your Pungs that needs its update.",
	homeMixed: "Its instrument holds files of yours on your Move, and Pung cannot tell their sounds from its own there.",
	homePoint: "Its sound is a file on the machine it was saved on. Save it again and it travels.",
}

// stackHomeWords: the same for a stack, where it reads otherwise
var stackHomeWords = map[string]string{
	homeFile:  "It came as a file from outside Pung.",
	homeFrom:  "A sound in it was loaded from one that was brought in.",
	homeBank:  "A sound in it was loaded from a bank of your own files.",
	homeLeans: "A device in it uses a file of yours.",
	homeOther: "It was kept on a Pung that is not one of yours.",
	homeOlder: "It was kept on one of your Pungs that needs its update.",
}

// stackShare: the Stacks list's "Network" for a stack kept here, and why where it says no (as a preset's:
// soundtags.go, shareOf): "shared", "can" (the player shares no stacks), "home", "maker" (a copy as it came)
func (h *Host) stackShare(path string) (string, string) {
	raw, err := os.ReadFile(path)
	fi, err2 := os.Stat(path)
	if err != nil || err2 != nil {
		return "", ""
	}
	n := h.netw
	var mark struct {
		From string `json:"from_network"`
		Sum  string `json:"taken_sum"`
	}
	json.Unmarshal(raw, &mark) //nolint:errcheck
	if validSHA(mark.From) && (mark.Sum == "" || mark.Sum == stackContentSum(raw)) {
		return "maker", "Its maker offers it to the network. Change it and it is yours to share."
	}
	if _, mods, err := stackNames(raw); err == nil && n != nil {
		for _, m := range mods {
			if n.excluded(m) {
				return "home", "One of its instruments needs files of your own, and nothing for it is on the network."
			}
			if n.unpublished(m) {
				return "home", "One of its instruments is not in the published catalog, so nothing made with it goes to other players. It stays with you and your own Pungs."
			}
		}
	}
	if n == nil || !n.seeder() {
		f := factsOfStack(raw, h.playerSpecs)
		f.Net = validSHA(mark.From) || (n != nil && n.came(path))
		if why := h.staysHome(f, fi.ModTime()); why != "" {
			if why == homeMine {
				return "mine", forMineWords
			}
			words := stackHomeWords[why]
			if words == "" {
				words = homeWords[why]
			}
			return "home", words + " It stays with you and your own Pungs."
		}
	}
	if fi.Size() > netItemMax {
		return "home", "It is larger than the network carries. It stays with you and your own Pungs."
	}
	if n == nil || !n.on() || !n.shares().Stacks {
		return "can", "Made with the network: other players get it once you share stacks (Setup)."
	}
	return "shared", "Made with the network: other players can take it."
}

// originFacts: what a preset's own file says of where it came from (kept with the file's other facts: libFact)
type originFacts struct {
	Home    string // why it stays with its player, where the file alone says so
	MadeBy  string // the deployment it was saved on
	Created string // when a Pung saved it (a Pung of before the rule wrote this and no more)
	Net     bool   // it is built on something taken from the network
}

// factsOfPreset: a preset's origin as its file has it. specs: what its instrument takes of its player's files.
func factsOfPreset(module string, specs []assetSpec, meta *pungMeta, state []byte) originFacts {
	var f originFacts
	if meta != nil {
		f.Created = meta.Created
		if meta.Made != nil {
			f.MadeBy = meta.Made.By
		}
		f.Net = meta.OnNet || (meta.From != nil && meta.From.Source == "network")
		f.Home = meta.Brought
		if f.Home == "" && meta.For == forMine {
			f.Home = homeMine // (its player keeps it for their own Pungs: keepfor.go)
		}
	}
	if f.Home == "" && !f.Net && stateLeans(specs, state) {
		f.Home = homeLeans
	}
	if f.Home == "" && module == pieceModule {
		if pt := vivacePointerOf(state); pt.root == "carried" && !pt.whole {
			f.Home = homePoint // (no other Pung has that file: originmove.go)
		}
	}
	return f
}

// staysHome: why this preset is not offered to other players ("": it is). mod: its file's time.
func (h *Host) staysHome(f originFacts, mod time.Time) string {
	if f.Home != "" {
		return f.Home
	}
	if f.Net {
		return ""
	}
	if f.MadeBy != "" {
		if h.ownDeployment(f.MadeBy) {
			return ""
		}
		return homeOther
	}
	since := h.originSince()
	if f.Created != "" {
		// a Pung of before the rule saved it: made, where that was before this Pung learned the rule
		if t, err := time.Parse(time.RFC3339, f.Created); err == nil && t.Before(since) {
			return ""
		}
		return homeOlder
	}
	if onMove && mod.Before(since) {
		return "" // (a Move kept no record of its own: what it held before the rule goes on as it did)
	}
	return homeFile
}

// stateLeans: the sound names a file among those its instrument takes from its player (a sample, a soundfont, a
// bank file): a path under one of the instrument's folders for such files, or a bare file name of one of their
// kinds. A file under any other folder is the instrument's own or one carried in from the network (Vivace's
// factory/ and carried/).
func stateLeans(specs []assetSpec, state []byte) bool {
	type folder struct {
		path string
		exts []string
	}
	var folders []folder
	for _, a := range specs {
		if codeFolder(a) {
			continue
		}
		p := strings.Trim(filepath.ToSlash(a.Path), "/")
		var exts []string
		for _, e := range a.Extensions {
			if e = strings.ToLower(strings.TrimSpace(e)); e != "" {
				exts = append(exts, e)
			}
		}
		folders = append(folders, folder{p, exts})
	}
	if len(folders) == 0 || len(state) == 0 {
		return false
	}
	var v any
	if json.Unmarshal(state, &v) != nil {
		return false
	}
	if s, ok := v.(string); ok { // (a state kept as text that is itself a document)
		var inner any
		if json.Unmarshal([]byte(s), &inner) != nil {
			return false
		}
		v = inner
	}
	leans := func(s string) bool {
		s = strings.TrimSpace(filepath.ToSlash(s))
		if s == "" || len(s) > 600 {
			return false
		}
		low := strings.ToLower(s)
		for _, f := range folders {
			kind := len(f.exts) == 0
			for _, e := range f.exts {
				if strings.HasSuffix(low, e) {
					kind = true
				}
			}
			if f.path != "" && f.path != "." {
				if (strings.HasPrefix(s, f.path+"/") || strings.Contains(s, "/"+f.path+"/")) && kind {
					return true
				}
			}
			if len(f.exts) > 0 && kind && (!strings.Contains(s, "/") || f.path == "." || f.path == "") {
				return true // (a bare file name of that kind, or any such file of an instrument whose own folder takes them)
			}
		}
		return false
	}
	found := false
	var walk func(x any, depth int)
	walk = func(x any, depth int) {
		if found || depth > 8 {
			return
		}
		switch t := x.(type) {
		case string:
			for _, part := range strings.Split(t, "|") {
				if leans(part) {
					found = true
					return
				}
			}
		case []any:
			for _, e := range t {
				walk(e, depth+1)
			}
		case map[string]any:
			for k, e := range t {
				if depth == 0 && (k == "sound" || strings.HasPrefix(k, "ui")) {
					continue // (the sound carried whole, and a page's fields: neither names a file to lean on)
				}
				walk(e, depth+1)
			}
		}
	}
	walk(v, 0)
	return found
}

// ---- which deployment, and since when ----------------------------------------------------------------------

var originMu sync.Mutex
var originMarks = map[string]time.Time{}
var originIDs = map[string]string{}

// originSince: when this Pung learned the rule (kept in its data: <data>/origin-since). What a Pung saved before
// that has no word of where it was made, and counts as made.
func (h *Host) originSince() time.Time {
	originMu.Lock()
	defer originMu.Unlock()
	if t, ok := originMarks[h.dataDir]; ok {
		return t
	}
	p := filepath.Join(h.dataDir, "origin-since")
	t := time.Now().UTC()
	if h.dataDir == "" { // (a Pung that keeps nothing: the rule is as old as this run)
		t, _ = time.Parse(time.RFC3339, t.Format(time.RFC3339))
	} else if raw, err := os.ReadFile(p); err == nil {
		if at, err := time.Parse(time.RFC3339, strings.TrimSpace(string(raw))); err == nil {
			t = at
		}
	} else {
		os.MkdirAll(h.dataDir, 0o755)                           //nolint:errcheck
		writeFileAtomic(p, []byte(t.Format(time.RFC3339)+"\n")) //nolint:errcheck
		t, _ = time.Parse(time.RFC3339, t.Format(time.RFC3339))
	}
	originMarks[h.dataDir] = t
	return t
}

// originID: this deployment, as a sound saved here names it: its certificate's fingerprint, or - where it has
// none (no peers here) - a word of its own kept in its data
func (h *Host) originID() string {
	if h.peers != nil && h.peers.ps != nil && h.peers.ps.id != nil && h.peers.ps.id.Fingerprint != "" {
		return h.peers.ps.id.Fingerprint
	}
	originMu.Lock()
	defer originMu.Unlock()
	if id, ok := originIDs[h.dataDir]; ok {
		return id
	}
	p := filepath.Join(h.dataDir, "origin-id")
	id := ""
	if h.dataDir != "" {
		if raw, err := os.ReadFile(p); err == nil {
			id = strings.TrimSpace(string(raw))
		}
	}
	if len(id) < 16 {
		b := make([]byte, 16)
		rand.Read(b) //nolint:errcheck
		id = "local-" + hex.EncodeToString(b)
		if h.dataDir != "" { // (a Pung that keeps nothing keeps no word of itself either)
			os.MkdirAll(h.dataDir, 0o755)       //nolint:errcheck
			writeFileAtomic(p, []byte(id+"\n")) //nolint:errcheck
		}
	}
	originIDs[h.dataDir] = id
	return id
}

// ownDeployment: that deployment is this one or another of this player's (the roster's, those taken out included:
// a sound made on a Push that has since left the account is still its player's)
func (h *Host) ownDeployment(id string) bool {
	if id == "" {
		return false
	}
	if id == h.originID() {
		return true
	}
	originMu.Lock()
	local := originIDs[h.dataDir]
	originMu.Unlock()
	if id == local {
		return true
	}
	if raw, err := os.ReadFile(filepath.Join(h.dataDir, "origin-id")); h.dataDir != "" && err == nil && strings.TrimSpace(string(raw)) == id {
		return true // (the word it had before it had a certificate)
	}
	if h.peers != nil && h.peers.ps != nil {
		for _, p := range h.peers.ps.entries() {
			if p.ID == id {
				return true
			}
		}
	}
	return false
}

// madeOnHere: where a stack was made, as the stack says it: the kind of deployment, its Pung, and which deployment
// it is ("by": what the offer goes by, as a preset's Made.By).
//
// NEVER THE MACHINE'S NAME. Until 2026-12-15 it was in here ("name": the host's), and a stack is offered to other
// players as the bytes of its file: a computer is called after its owner more often than not ("MacBook Air von
// ..."), so a stack shared with the network told every player who took it its maker's first name, which nothing
// had asked the maker and no page showed (the list's "Made on" goes by the kind). Found on the stage, in a stack
// one stand-in player took from another. A stack saved before that day still carries it.
func (h *Host) madeOnHere(host string) map[string]string {
	return map[string]string{"kind": here.Kind, "pung": buildVersion, "by": h.originID()}
}

// factsOfStack: a stack's origin as its file has it, of either shape (one device's patch, a whole project's): the
// deployment that made it, when, and why it stays with its player where a device in it was loaded from what was
// brought in or leans on a file of theirs. specs: what an instrument takes of its player's files.
func factsOfStack(raw []byte, specs func(module string) []assetSpec) originFacts {
	type patch struct {
		Brought string `json:"brought"`
		Modules []struct {
			ID    string          `json:"id"`
			State json.RawMessage `json:"state"`
		} `json:"modules"`
	}
	var doc struct {
		MadeOn  map[string]string `json:"made_on"`
		Taken   string            `json:"taken"`
		Brought string            `json:"brought"`
		Modules []struct {
			ID    string          `json:"id"`
			State json.RawMessage `json:"state"`
			Patch *patch          `json:"patch"`
		} `json:"modules"`
	}
	var f originFacts
	if json.Unmarshal(raw, &doc) != nil {
		return f
	}
	f.MadeBy, f.Created, f.Home = doc.MadeOn["by"], doc.Taken, doc.Brought
	if f.Home == "" && stackFor(raw) == forMine {
		f.Home = homeMine // (its player keeps it for their own Pungs: keepfor.go)
	}
	leans := func(id string, state json.RawMessage) {
		if f.Home == "" && id != "" && len(state) > 0 && stateLeans(specs(id), state) {
			f.Home = homeLeans
		}
	}
	for _, m := range doc.Modules {
		leans(m.ID, m.State)
		if m.Patch == nil {
			continue
		}
		if f.Home == "" {
			f.Home = m.Patch.Brought
		}
		for _, pm := range m.Patch.Modules {
			leans(pm.ID, pm.State)
		}
	}
	return f
}

// madeHere: the mark a save in Pung puts on a sound
func (h *Host) madeHere() *soundMade {
	return &soundMade{By: h.originID(), At: time.Now().UTC().Format(time.RFC3339)}
}

// playerSpecs: what an instrument takes of its player's files, installed here or known from the catalog
func (h *Host) playerSpecs(module string) []assetSpec {
	if h == nil || h.mods == nil {
		return nil
	}
	if in, ok := h.mods.installed()[module]; ok {
		return assetSpecs(in.Dir)
	}
	for _, e := range h.mods.catalogEntries() {
		if e.ID == module && len(e.Assets) > 0 {
			return assetSpecsOf(e.Assets)
		}
	}
	return nil
}

// takesFiles: the instrument takes files of its player's at all (12 of the catalog's 136 on 2026-12-13, the
// emulators aside): only there can a bank be one of the player's own
func takesFiles(specs []assetSpec) bool {
	for _, a := range specs {
		if !codeFolder(a) {
			return true
		}
	}
	return false
}

// lineage: for a sound about to be saved from `from`, why it stays with its player ("": it does not), and
// whether it is built on something from the network. own: the bank named is one the instrument ships.
func (h *Host) lineage(module string, from *soundRef) (brought string, onNet bool) {
	if from == nil {
		return "", false
	}
	switch from.Source {
	case "network":
		return "", true
	case "user":
		if h.sounds == nil || h.sounds.store == nil {
			return "", false
		}
		state, meta, err := h.sounds.store.Read(module, from.Name)
		if err != nil {
			return "", false
		}
		if meta == nil && h.moduleOwnPreset(module, from.Name) {
			return "", false // (a preset its module wrote into the folder: the instrument's own, as a factory sound is)
		}
		f := factsOfPreset(module, h.playerSpecs(module), meta, []byte(state))
		if f.Net {
			return "", true
		}
		mod := time.Time{}
		if _, p, err := h.sounds.store.find(module, from.Name); err == nil {
			if fi, err := os.Stat(p); err == nil {
				mod = fi.ModTime()
			}
		}
		// (what stays home for where it was saved or how it is kept is not thereby brought in)
		// (nor is one its player keeps for their own Pungs: that is a choice, not an origin - keepfor.go)
		if why := h.staysHome(f, mod); why != "" && why != homeOlder && why != homeOther && why != homePoint && why != homeMine {
			return homeFrom, false
		}
	case "factory":
		if specs := h.playerSpecs(module); takesFiles(specs) && !ownBank(module, from.Bank) {
			return homeBank, false
		}
	}
	return "", false
}

// moduleOwnPreset: that preset in the player's folder is one its module wrote there itself (modpresets.go)
func (h *Host) moduleOwnPreset(module, name string) bool {
	_, p, err := h.sounds.store.find(module, name)
	if err != nil {
		return false
	}
	fi, err := os.Stat(p)
	if err != nil {
		return false
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return false
	}
	sum := sha256.Sum256(raw)
	return h.presetIsModules(p, hex.EncodeToString(sum[:]), fi.ModTime())
}

// savedOver: the notes of a preset of the player's that is saved over in Pung: saved here now, and what it was
// before stays said (a file that was brought in is not made by being saved over)
func (h *Host) savedOver(module string, cur *soundRef, meta *pungMeta) *pungMeta {
	if meta == nil {
		meta = &pungMeta{}
	}
	// (asked of every save: a sound that leaned on a file of its player's still descends from it when the state
	// saved now names that file no more - Vivace files a carried sound under another name on the next Pung)
	brought, onNet := h.lineage(module, cur)
	if meta.Brought == "" {
		meta.Brought = brought
	}
	meta.OnNet = meta.OnNet || onNet
	meta.Made = h.madeHere()
	return meta
}

// broughtIn: a preset file brought into the library (the page's import): what it says of itself is kept, and it
// is marked as brought in - unless it was saved on one of this player's own Pungs (their own backup, back again),
// or is a copy of something taken from the network (which stays its maker's, as before)
func (h *Host) broughtIn(meta *pungMeta) *pungMeta {
	if meta == nil {
		return &pungMeta{Brought: homeFile}
	}
	m := *meta
	if m.Made != nil && h.ownDeployment(m.Made.By) {
		return &m
	}
	if m.From != nil && m.From.Source == "network" {
		return &m
	}
	m.Made = nil
	if m.Brought == "" {
		m.Brought = homeFile
	}
	return &m
}

//go:embed own-banks.json
var ownBanksJSON []byte

// ownBanks: for each instrument that takes files of its player's, the banks it ships itself (scripts/own-banks.py)
var ownBanks = func() map[string][]string {
	m := map[string][]string{}
	json.Unmarshal(ownBanksJSON, &m) //nolint:errcheck
	return m
}()

// ownBank: that bank of that instrument is the instrument's own. An instrument the list does not know, where it
// takes files of its player's, has no bank known as its own.
func ownBank(module, bank string) bool {
	for _, b := range ownBanks[module] {
		if strings.EqualFold(strings.TrimSpace(b), strings.TrimSpace(bank)) {
			return true
		}
	}
	return false
}
