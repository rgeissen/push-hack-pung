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
//  4. its instrument is on the network at all (an emulator's is not: netlib.go, excluded);
//  5. something was changed since the sound it was saved from (Same): a copy is nobody's work.
//
// Confirmed by the owner on 2026-12-23, with Save in one press (quicksave.go): a preset saved with a change travels
// whatever it was made of, except imported files and emulators.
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
	"slices"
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
	homeFile    = "file"    // it came as a file from outside Pung
	homeFrom    = "from"    // it was saved from a sound that was brought in
	homeBank    = "bank"    // it was saved from a bank its instrument does not ship
	homeLeans   = "leans"   // its sound uses a file of its player's
	homeOpened  = "opened"  // its instrument made it of another program's preset (openedsound.go): not even a seeder offers it
	homeOther   = "other"   // it was saved on a Pung that is not this player's
	homeOlder   = "older"   // it was saved by a Pung of before this rule, after this one learned it
	homeMixed   = "mixed"   // saved on a Move, in an instrument that holds files of its player's there (originmove.go)
	homeUnknown = "unknown" // Pung does not know what it was loaded from, and files of its player's are at hand
	homeCopy    = "copy"    // it was saved with nothing changed: a copy of another sound, while it is as it was (pungMeta.Same)
	homePoint   = "point"   // it names its sound by a file on one machine, and does not carry it (a Vivace preset saved in Schwung before the witness)
)

// homeWords: the same, as the library says it
var homeWords = map[string]string{
	homeFile:    "Pung did not see it being made: it came as a file, or was saved in Schwung while Pung Sync was not watching.",
	homeFrom:    "It was saved from a sound that was brought in.",
	homeBank:    "It was saved from a bank of your own files.",
	homeLeans:   "Its sound uses a file of yours.",
	homeOpened:  "It was made of another program's preset that you opened.",
	homeOther:   "It was saved on a Pung that is not one of yours.",
	homeOlder:   "It was saved on one of your Pungs that needs its update.",
	homeMixed:   "Its instrument holds files of yours on your Move, and Pung cannot tell their sounds from its own there.",
	homeUnknown: "Pung does not know what it was loaded from.",
	homeCopy:    "It is a copy, with nothing changed. Change it and it travels.",
	homePoint:   "Its sound is a file on the machine it was saved on. Save it again and it travels.",
}

// stackHomeWords: the same for a stack, where it reads otherwise
var stackHomeWords = map[string]string{
	homeFile:    "It came as a file from outside Pung.",
	homeFrom:    "A sound in it was loaded from one that was brought in.",
	homeBank:    "A sound in it was loaded from a bank of your own files.",
	homeLeans:   "A device in it uses a file of yours.",
	homeOpened:  "A sound in it was made of another program's preset that you opened.",
	homeOther:   "It was kept on a Pung that is not one of yours.",
	homeOlder:   "It was kept on one of your Pungs that needs its update.",
	homeUnknown: "Pung does not know what a sound in it was loaded from.",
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
	if f := factsOfStack(raw, h.playerSpecs); n == nil || !n.seeder() || f.Home == homeOpened {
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
	Sum     string // what it holds, whatever its file is called (heldSound, heldStack): originHeld goes by it
}

// factsOfPreset: a preset's origin as its file has it. specs: what its instrument takes of its player's files.
func factsOfPreset(module string, specs []assetSpec, meta *pungMeta, state []byte) originFacts {
	f := originFacts{Sum: heldSound(module, stateHash(stateFromFile(state)))}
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
	if statesOpened(state) {
		f.Home = homeOpened // (whatever else is said of it)
	}
	if f.Home == "" && !f.Net && stateLeans(specs, state) {
		f.Home = homeLeans
	}
	if f.Home == "" && module == pieceModule {
		if pt := vivacePointerOf(state); pt.root == "carried" && !pt.whole {
			f.Home = homePoint // (no other Pung has that file: originmove.go)
		}
	}
	if f.Home == "" && meta != nil && meta.Same != "" && meta.Same == stateHash(stateFromFile(state)) {
		f.Home = homeCopy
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
		// a Pung of before the rule saved it: made, where it was here when this Pung took stock (originHeld). A
		// file of that age that came later was copied in, whoever saved it
		if t, err := time.Parse(time.RFC3339, f.Created); err == nil && t.Before(since) {
			if h.originHeld(f.Sum) {
				return ""
			}
			return homeFile
		}
		return homeOlder
	}
	if onMove && mod.Before(since) && h.originHeld(f.Sum) {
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

// statesOpened: the state says that its sound was made of a file the instrument opened ("opened", openedsound.go), however
// deep a host has packed it
func statesOpened(state []byte) bool {
	flat := strings.ReplaceAll(string(state), `\`, "")
	for {
		_, rest, ok := strings.Cut(flat, `"opened"`)
		if !ok {
			return false
		}
		if v, ok := strings.CutPrefix(strings.TrimLeft(rest, " \t\r\n"), ":"); ok {
			if v = strings.TrimLeft(v, " \t\r\n"); strings.HasPrefix(v, `"`) && !strings.HasPrefix(v, `""`) {
				return true
			}
		}
		flat = rest
	}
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
	f.Sum = heldStack(raw)
	if f.Home == "" && stackFor(raw) == forMine {
		f.Home = homeMine // (its player keeps it for their own Pungs: keepfor.go)
	}
	leans := func(id string, state json.RawMessage) {
		if statesOpened(state) {
			f.Home = homeOpened
		}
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
			return homeUnknown, false // (deleted, or never on this Pung: nothing says what it was)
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
		// (what stays home for how it is kept is not thereby brought in, nor is one its player keeps for their own
		// Pungs: that is a choice, not an origin - keepfor.go. One saved on a Pung that is not this player's is:
		// another player's file, dropped into the folder, went out as this player's once it was saved under
		// another name, 2026-12-22)
		if why := h.staysHome(f, mod); why != "" && why != homePoint && why != homeMine && why != homeCopy {
			return homeFrom, false
		}
	case "factory":
		if specs := h.playerSpecs(module); takesFiles(specs) && !ownBank(h.moduleDir(module), specs, module, from.Bank) {
			return homeBank, false
		}
	}
	return "", false
}

// soundLineage: what a device's sound descends from, noted as it became that sound and kept with the device's state:
// a preset may be deleted while it is loaded, or be on another Pung than the Set is opened on, and what it was must
// not be forgotten with it.
type soundLineage struct {
	Brought string `json:"brought,omitempty"`
	Net     bool   `json:"net,omitempty"`
	Stack   bool   `json:"stack,omitempty"` // it came inside a stack
	By      string `json:"by,omitempty"`    // the deployment that kept that stack
	At      string `json:"at,omitempty"`    // the instrument's own place then: its bank and the sound's number (soundPlace)
}

func (h *Host) judged(l *soundLineage) (string, bool) {
	switch {
	case l.Brought != "" || l.Net:
		return l.Brought, l.Net
	case l.Stack && l.By == "":
		return homeUnknown, false
	case l.Stack && !h.ownDeployment(l.By):
		return homeOther, false
	}
	return "", false
}

// soundPlace: where a device's instrument stands in its own banks now (a test has no instrument to ask)
var soundPlace = (*soundLib).place

// deviceLineage: lineage for what a device holds now. `from` is what Pung last loaded into it, and an instrument has
// controls of its own that load a sound past Pung's list (its bank and preset, a program change). So an instrument
// that holds files of its player's is asked where it stands: where Pung loaded nothing, or it stands elsewhere than
// where Pung left it, its sound is judged by the bank it stands in, and one it cannot name stays home. An
// instrument with no file of its player's in it can only have a sound of its own, or one made on it from nothing.
func (h *Host) deviceLineage(d *device) (brought string, onNet bool) {
	module := d.c.module
	d.snd.mu.Lock()
	from, lin := d.snd.current, d.snd.lineage
	if d.snd.browsing && d.snd.applied != nil {
		from, lin = d.snd.applied, nil // (saved while a sound is being tried: it is that one)
	}
	d.snd.mu.Unlock()
	if from != nil && from.Source != stackSoundKind {
		brought, onNet = h.lineage(module, from)
	}
	if lin != nil {
		b, net := h.judged(lin)
		if brought == "" || brought == homeUnknown {
			brought = b
		}
		onNet = onNet || (net && brought == "")
	} else if from != nil && from.Source == stackSoundKind {
		brought = homeUnknown // (a stack loaded by a Pung that did not note where it came from)
	}
	if brought != "" || h.sounds == nil {
		return brought, onNet
	}
	specs, dir := h.playerSpecs(module), h.moduleDir(module)
	if !takesFiles(specs) || !holdsPlayersFiles(dir, module) {
		return "", onNet
	}
	bank, at := soundPlace(h.sounds, d)
	if from != nil || lin != nil {
		if at == "" {
			return "", onNet
		}
		if lin != nil && lin.At != "" {
			if lin.At == at {
				return "", onNet
			}
		} else if from == nil || from.Source != "factory" || strings.EqualFold(from.Bank, bank) {
			return "", onNet // (from a state that did not note the place)
		}
	}
	if bank == "" {
		return homeUnknown, false
	}
	if !ownBank(dir, specs, module, bank) {
		return homeBank, false
	}
	return "", onNet
}

// moduleDir: where that instrument is installed here ("": it is not)
func (h *Host) moduleDir(module string) string {
	if h == nil {
		return ""
	}
	if h.mods != nil {
		if in, ok := h.mods.installed()[module]; ok {
			return in.Dir
		}
	}
	if h.modulesDir != "" {
		if m, ok := findModule(h.modulesDir, module); ok {
			return m.Dir
		}
	}
	return ""
}

// ---- what was here before the rule -------------------------------------------------------------------------

// heldSound, heldStack: a preset and a stack by what they hold, so that another name or tag is no other thing
func heldSound(module, hash string) string { return module + "|" + hash }
func heldStack(raw []byte) string          { return "stack|" + stackContentSum(raw) }

var originHolds = map[string]map[string]bool{}

// originHeld: that sound or stack was here, without a word of who made it, when this Pung took stock: once, the
// first time it is asked or started, into <data>/origin-held.json. What a Pung saved before it knew the rule counts
// as made, and until 2026-12-22 its age alone said so: an old preset of anybody's, copied into the folder at any
// later day, went out as this player's.
func (h *Host) originHeld(sum string) bool {
	since := h.originSince()
	originMu.Lock()
	defer originMu.Unlock()
	if held, ok := originHolds[h.dataDir]; ok {
		return held[sum]
	}
	if h.sounds == nil || h.sounds.store == nil {
		return false // (no library yet: nothing is decided)
	}
	p := filepath.Join(h.dataDir, "origin-held.json")
	held := map[string]bool{}
	var list []string
	raw, err := os.ReadFile(p)
	if h.dataDir != "" && err == nil && json.Unmarshal(raw, &list) == nil {
		for _, s := range list {
			held[s] = true
		}
		originHolds[h.dataDir] = held
		return held[sum]
	}
	if h.dataDir != "" && err != nil && !os.IsNotExist(err) {
		return false // (there and not readable now: it is not taken anew)
	}
	old := func(created string, mod time.Time) bool {
		if created == "" {
			return onMove && mod.Before(since)
		}
		t, err := time.Parse(time.RFC3339, created)
		return err == nil && t.Before(since)
	}
	add := func(s string) {
		if !held[s] {
			held[s] = true
			list = append(list, s)
		}
	}
	list = []string{}
	mods, _ := os.ReadDir(h.sounds.store.root)
	for _, m := range mods {
		if !m.IsDir() || strings.HasPrefix(m.Name(), ".") {
			continue
		}
		sounds, _ := h.sounds.store.List(m.Name())
		for _, s := range sounds {
			state, meta, err := h.sounds.store.Read(m.Name(), s.Name)
			if err != nil || (meta != nil && meta.Made != nil) {
				continue
			}
			created, mod := "", time.Time{}
			if meta != nil {
				created = meta.Created
			}
			if _, at, err := h.sounds.store.find(m.Name(), s.Name); err == nil {
				if fi, err := os.Stat(at); err == nil {
					mod = fi.ModTime()
				}
			}
			if old(created, mod) {
				add(heldSound(m.Name(), stateHash(state)))
			}
		}
	}
	if h.dataDir != "" {
		files, _ := filepath.Glob(filepath.Join(h.dataDir, "stacks", "*.json"))
		for _, f := range files {
			raw, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			var doc struct {
				MadeOn map[string]string `json:"made_on"`
				Taken  string            `json:"taken"`
			}
			if json.Unmarshal(raw, &doc) == nil && doc.MadeOn["by"] == "" && doc.Taken != "" && old(doc.Taken, time.Time{}) {
				add(heldStack(raw))
			}
		}
		if b, err := json.Marshal(list); err == nil {
			writeFileAtomic(p, b) //nolint:errcheck
		}
	}
	originHolds[h.dataDir] = held
	return held[sum]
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
func (h *Host) savedOver(d *device, meta *pungMeta) *pungMeta {
	if meta == nil {
		meta = &pungMeta{}
	}
	// (asked of every save: a sound that leaned on a file of its player's still descends from it when the state
	// saved now names that file no more - Vivace files a carried sound under another name on the next Pung)
	brought, onNet := h.deviceLineage(d)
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

// ownBanks: for each instrument that takes files of its player's, the banks it ships itself, and the checksums of
// the file each has been (none: the bank is in the program). scripts/own-banks.py
var ownBanks = func() map[string]map[string][]string {
	m := map[string]map[string][]string{}
	json.Unmarshal(ownBanksJSON, &m) //nolint:errcheck
	return m
}()

// ownBanksIn: the banks the instrument installed there names as its own ("own_banks" in its module.json: an instrument that
// is not in the list above)
func ownBanksIn(dir string) []string {
	if dir == "" {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(dir, "module.json"))
	var m struct {
		Own []string `json:"own_banks"`
	}
	if err != nil || json.Unmarshal(raw, &m) != nil {
		return nil
	}
	return m.Own
}

func saysOwnBank(dir, bank string) bool {
	bank = strings.TrimSpace(bank)
	return bank != "" && slices.ContainsFunc(ownBanksIn(dir), func(b string) bool { return strings.EqualFold(strings.TrimSpace(b), bank) })
}

// ownBank: that bank of that instrument is the instrument's own: it has the name of one, and no file of its player's
// here has that name too (a bank is called after its file: a player's Bass.syx is a bank "Bass" beside Sextant's own).
// An instrument the list does not know, where it takes files of its player's, has no bank known as its own.
// dir: where it is installed ("": not here).
func ownBank(dir string, specs []assetSpec, module, bank string) bool {
	known := false
	for b := range ownBanks[module] {
		known = known || strings.EqualFold(b, strings.TrimSpace(bank))
	}
	known = known || saysOwnBank(dir, bank)
	if !known || dir == "" {
		return known
	}
	for _, a := range specs {
		p := strings.Trim(filepath.ToSlash(a.Path), "/")
		if codeFolder(a) || p == "" || p == "." {
			continue
		}
		files, _ := os.ReadDir(filepath.Join(dir, filepath.FromSlash(p)))
		for _, f := range files {
			stem := f.Name()
			if !f.IsDir() {
				stem = strings.TrimSuffix(stem, filepath.Ext(stem))
			}
			if strings.EqualFold(strings.TrimSpace(stem), strings.TrimSpace(bank)) && !ownBankFile(module, filepath.Join(dir, filepath.FromSlash(p), f.Name())) {
				return false
			}
		}
	}
	return true
}

// ownBankFile: that file is a bank the instrument ships, by what is in it
func ownBankFile(module, path string) bool {
	stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	for b, sums := range ownBanks[module] {
		if !strings.EqualFold(b, stem) || len(sums) == 0 {
			continue
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return false
		}
		have := sha256.Sum256(raw)
		for _, s := range sums {
			if s == hex.EncodeToString(have[:]) {
				return true
			}
		}
	}
	return false
}
