package main

// moveinlive.go: beside Live (a Push, a Mac, a PC), a Move's Set opened in Live completed with its Schwung slots
// (docs/MOVE-SETS-IN-LIVE.md, "Beside Live" and "In Live").
//
// Which Set Live opened is read from Live's own copy of it, kept for its crash recovery (<Live's preferences>/
// BaseFiles/<name>.abl: the file it opened, as it was). A Set that came from the Cloud is known by its Move id (the
// Cloud keeps its copy under Cloud Manager/<id>/<name>/<name>.abl, the same bytes), any other by its print. Live is
// asked nothing for this. Completing it is done through the Remote Script (Push Hack's on a Push, Pung's copy on a
// computer): a new MIDI track per slot, the slot's chain on it as Pung devices with their states (bringSetWith),
// its notes from the Move track that fed the slot, its strip from the slot. Once for each Set opened; never onto
// tracks that are there already.
//
//	GET  /api/movesets            the Set Live has open, as far as it is a Move's, and the companions kept here
//	POST /api/movesets/complete   {"id"}: complete the Set Live has open with that Move Set's slots, now

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// moveLiveState: what the page reads
type moveLiveState struct {
	State   string              `json:"state"`          // none | recognized | installing | restart | completing | completed | needs_live | choose | failed | off
	Set     string              `json:"set,omitempty"`  // the Set Live has open
	Move    string              `json:"move,omitempty"` // the Move Set it is
	ID      string              `json:"id,omitempty"`
	Slots   []string            `json:"slots,omitempty"` // the slot tracks it brings (or brought)
	Left    []string            `json:"left,omitempty"`  // what could not come, each with why
	Bring   *bringState         `json:"bring,omitempty"`
	Choices []map[string]string `json:"choices,omitempty"` // Sets as alike as the one taken: the player says which
	Got     []string            `json:"got,omitempty"`     // the instruments installed for it (restart: Live lists them after its next start)
	Mode    string              `json:"mode,omitempty"`    // the Move's way: "replace" (in place of its tracks' instruments), else tracks of their own
	Why     string              `json:"why,omitempty"`
	At      string              `json:"at,omitempty"`
}

type moveLive struct {
	mu       sync.Mutex
	st       moveLiveState
	seen     string // the opened Set's file as last looked at (its path, size and time)
	sum      string // its checksum
	print    *movePrint
	busy     bool
	cloud    map[string][2]string // a Cloud copy's path -> [its stamp, its checksum]
	openID   string               // the Move id of the Set open now, where the Cloud's copy names it
	openPath string               // Live's copy of the Set open now
	prefs    []string             // the preferences it was found in
	opening  string               // this opening of it (done is kept per opening: the same Set opened again is completed again)
	donePth  string
	done     map[string]string // <companion id>|<opened Set's checksum> -> when it was completed
}

var (
	moveLiveLook   = 2 * time.Second  // how often Live's copy of its open Set is looked at
	moveLiveLoaded = 40 * time.Second // how long a Set may take to be open in Live before it is completed
)

// ---- where Live keeps things, per machine ----------------------------------------------------------------------

// livePrefsDirs: every version's preferences folder of Live here (a Push, a Mac, a PC)
func livePrefsDirs() []string {
	var pats []string
	switch runtime.GOOS {
	case "darwin":
		home, _ := os.UserHomeDir()
		pats = []string{filepath.Join(home, "Library", "Preferences", "Ableton", "Live *")}
	case "windows":
		pats = []string{filepath.Join(os.Getenv("APPDATA"), "Ableton", "Live *", "Preferences")}
	default:
		pats = []string{filepath.Join(liveConfigDir, "Live *")}
	}
	var out []string
	for _, p := range pats {
		got, _ := filepath.Glob(p)
		out = append(out, got...)
	}
	return out
}

// liveCloudDirs: where Live keeps its copies of the Cloud's Sets
func liveCloudDirs() []string {
	switch runtime.GOOS {
	case "darwin":
		home, _ := os.UserHomeDir()
		return []string{filepath.Join(home, "Library", "Application Support", "Ableton", "Cloud Manager")}
	case "windows":
		return []string{filepath.Join(os.Getenv("APPDATA"), "Ableton", "Cloud Manager"),
			filepath.Join(os.Getenv("LOCALAPPDATA"), "Ableton", "Cloud Manager")}
	default:
		return []string{filepath.Join(liveConfigDir, "Cloud Manager"), "/data/UserData/Cloud Manager"}
	}
}

// liveOpenedSet: the Set Live opened last, as its crash recovery keeps it (the newest file in any version's BaseFiles:
// a Move's song, .abl, or a Live Set of Live's own, .als, which is no Move's); "" when there is none
func liveOpenedSet(prefs []string) string {
	best, at := "", time.Time{}
	for _, d := range prefs {
		ents, err := os.ReadDir(filepath.Join(d, "BaseFiles"))
		if err != nil {
			continue
		}
		for _, e := range ents {
			if ext := strings.ToLower(filepath.Ext(e.Name())); e.IsDir() || (ext != ".abl" && ext != ".als") {
				continue
			}
			if fi, err := e.Info(); err == nil && fi.ModTime().After(at) {
				best, at = filepath.Join(d, "BaseFiles", e.Name()), fi.ModTime()
			}
		}
	}
	return best
}

func songSum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// cloudIDOf: the Move id of the Cloud's copy with these bytes ("" where none is)
func (ml *moveLive) cloudIDOf(sum string, dirs []string) string {
	if ml.cloud == nil {
		ml.cloud = map[string][2]string{}
	}
	found := ""
	for _, root := range dirs {
		ids, _ := os.ReadDir(root)
		for _, idEnt := range ids {
			id := idEnt.Name()
			if !idEnt.IsDir() || !okMoveSetID(id) {
				continue
			}
			sets, _ := os.ReadDir(filepath.Join(root, id))
			for _, se := range sets {
				if !se.IsDir() {
					continue
				}
				p := filepath.Join(root, id, se.Name(), se.Name()+".abl")
				fi, err := os.Stat(p)
				if err != nil {
					continue
				}
				stamp := fmt.Sprintf("%d:%d", fi.Size(), fi.ModTime().UnixNano())
				c, ok := ml.cloud[p]
				if !ok || c[0] != stamp {
					b, err := os.ReadFile(p)
					if err != nil {
						continue
					}
					c = [2]string{stamp, songSum(b)}
					ml.cloud[p] = c
				}
				if c[1] == sum {
					found = id
				}
			}
		}
	}
	return found
}

// ---- the loop ----------------------------------------------------------------------------------------------------

func (h *Host) moveLiveDesk() *moveLive {
	h.moveLiveOnce.Do(func() {
		ml := &moveLive{st: moveLiveState{State: "none"}, done: map[string]string{}}
		if h.dataDir != "" {
			ml.donePth = filepath.Join(h.dataDir, "movesets-done.json")
			if b, err := os.ReadFile(ml.donePth); err == nil {
				json.Unmarshal(b, &ml.done) //nolint:errcheck
			}
		}
		h.moveLive = ml
	})
	return h.moveLive
}

// watchMoveSetsInLive: Live's open Set looked at every two seconds, and completed where it is a Move's
func (h *Host) watchMoveSetsInLive(stop <-chan struct{}) {
	tick := time.NewTicker(moveLiveLook)
	defer tick.Stop()
	for {
		h.lookAtLive(livePrefsDirs(), liveCloudDirs())
		select {
		case <-stop:
			return
		case <-tick.C:
		}
	}
}

// lookAtLive: once: which Set Live has open, which Move Set it is, and completing it where that is to be done
func (h *Host) lookAtLive(prefs, cloud []string) {
	ml := h.moveLiveDesk()
	path := liveOpenedSet(prefs)
	if path == "" {
		return // (no Set open yet that Live keeps a copy of: what was said stands)
	}
	fi, err := os.Stat(path)
	if err != nil {
		return
	}
	// looked at again when the Set changed, when the companions did (one that arrives from the Move after the Set was
	// opened makes it known then), and when Live started again: Live copies the file it opens with the file's own
	// time, so the same Set opened again after Live's restart (to list an instrument installed for it) is the same
	// copy, and only Live's start tells it apart (found on the owner's PC, 2026-12-09)
	comps := h.moveCompanions()
	// this opening of the Set: Live's copy (made anew at each opening, though with the original's time) in this Live
	open := fmt.Sprintf("%s:%d:%d:%d", path, fi.Size(), fi.ModTime().UnixNano(), fileChanged(fi).UnixNano())
	if at, ok := liveStartedNow(); ok {
		open += "|live:" + at.UTC().Format(time.RFC3339Nano)
	}
	key := open
	for _, c := range comps {
		key += "|" + c.ID + ":" + c.Made
	}
	ml.mu.Lock()
	if key == ml.seen || ml.busy {
		ml.mu.Unlock()
		return
	}
	ml.seen = key
	ml.mu.Unlock()
	raw, err := os.ReadFile(path)
	if err != nil || !isSongDoc(raw) {
		ml.mu.Lock()
		ml.sum, ml.print, ml.openID, ml.openPath = "", nil, "", path
		ml.mu.Unlock()
		h.setMoveLive(moveLiveState{State: "none"})
		return
	}
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	print, err := printSong(raw, name)
	if err != nil {
		h.setMoveLive(moveLiveState{State: "none"})
		return
	}
	sum := songSum(raw)
	ml.mu.Lock()
	id := ml.cloudIDOf(sum, cloud)
	ml.sum, ml.print, ml.openID, ml.openPath, ml.prefs, ml.opening = sum, print, id, path, prefs, open
	ml.mu.Unlock()
	m := matchMove(print, id, comps)
	if m.Comp == nil {
		if id != "" {
			log.Printf("movesets: Live opened %q from the Cloud (%s); no Schwung slots of it are known here", name, id)
		}
		h.setMoveLive(moveLiveState{State: "none", Set: name})
		return
	}
	st := moveLiveState{State: "recognized", Set: name, Move: m.Comp.Print.Name, ID: m.Comp.ID, Mode: m.Comp.Mode}
	for _, s := range m.Comp.Slots {
		st.Slots = append(st.Slots, s.Track)
	}
	if !m.Sure {
		st.State = "choose"
		for _, c := range append([]*moveCompanion{m.Comp}, m.Others...) {
			st.Choices = append(st.Choices, map[string]string{"id": c.ID, "name": c.Print.Name})
		}
		h.setMoveLive(st)
		log.Printf("movesets: Live opened %q, like %d of the Move's Sets: the player says which", name, len(st.Choices))
		return
	}
	log.Printf("movesets: Live opened %q: the Move's %q, with %d slot(s)", name, m.Comp.Print.Name, len(m.Comp.Slots))
	if h.settings != nil && h.settings.get().MoveSetsOff {
		st.State = "off"
		h.setMoveLive(st)
		return
	}
	ml.mu.Lock()
	_, already := ml.done[m.Comp.ID+"|"+ml.opening]
	ml.mu.Unlock()
	if already {
		st.State = "completed"
		h.setMoveLive(st)
		return
	}
	h.setMoveLive(st)
	go h.completeMoveSet(m.Comp, sum, false)
}

func (h *Host) setMoveLive(st moveLiveState) {
	ml := h.moveLiveDesk()
	st.At = time.Now().UTC().Format(time.RFC3339)
	ml.mu.Lock()
	ml.st = st
	ml.mu.Unlock()
}

// ---- completing it -------------------------------------------------------------------------------------------------

// liveStartedNow: when the Live running now started (a test has its own)
var liveStartedNow = liveStarted

// liveTrackRow: a track as the Remote Script lists it
type liveTrackRow struct {
	Ref  json.RawMessage `json:"ref"`
	Kind string          `json:"kind"`
	Name string          `json:"name"`
}

func liveTrackRows() ([]liveTrackRow, error) {
	data, err := bringLive("track", "list", nil)
	if err != nil {
		return nil, err
	}
	var tl struct {
		Tracks []liveTrackRow `json:"tracks"`
	}
	if err := json.Unmarshal(data, &tl); err != nil {
		return nil, err
	}
	return tl.Tracks, nil
}

// completeMoveSet: the Set Live has open completed with the companion's slots (asked: the player's press, which
// also completes a Set done before). One at a time.
func (h *Host) completeMoveSet(c *moveCompanion, sum string, asked bool) {
	ml := h.moveLiveDesk()
	ml.mu.Lock()
	if ml.busy {
		ml.mu.Unlock()
		return
	}
	if !ml.isOpen(c) {
		// (another Set opened since: nothing is done to it - on 2026-12-09 a completion asked for one Set put its
		// instrument onto the next one Live had open)
		ml.mu.Unlock()
		log.Printf("movesets: %q is not the Set Live has open: nothing done", c.Print.Name)
		return
	}
	ml.busy = true
	st := ml.st
	ml.mu.Unlock()
	defer func() {
		ml.mu.Lock()
		ml.busy = false
		ml.mu.Unlock()
	}()
	st.ID, st.Move, st.Mode = c.ID, c.Print.Name, c.Mode
	// Live answers through the Remote Script, and has the Set open: its tracks are there (a Set takes a moment to
	// open, and Live answers nothing while it does)
	var tracks []liveTrackRow
	var err error
	for end := time.Now().Add(moveLiveLoaded); ; time.Sleep(time.Second) {
		tracks, err = liveTrackRows()
		if err == nil && len(tracks) >= len(c.Print.Tracks) {
			break
		}
		if time.Now().After(end) {
			if err != nil {
				st.State, st.Why = "needs_live", liveAnswersHow()
			} else {
				st.State, st.Why = "failed", fmt.Sprintf("Live has %d tracks open; the Move's Set has %d", len(tracks), len(c.Print.Tracks))
			}
			h.setMoveLive(st)
			log.Printf("movesets: %q not completed: %s", c.Print.Name, st.Why)
			return
		}
	}
	// a module of its slots that is not here, and the catalog has: installed for it. Live lists a new module after
	// Pung and Live start again, so the slots come then (the Set opened again is known again)
	now, waiting, nowIDs := h.installForMoveSet(c, func(step string) {
		st.State, st.Why = "installing", step
		h.setMoveLive(st)
	})
	// an instrument that needs its player's files (an emulator's firmware) gets them from the player's other Pungs
	// (the free sync: a Move's Schwung folders too) once it is installed: waited for before Pung starts again
	var noFirmware []string
	if len(nowIDs) > 0 {
		for end := time.Now().Add(moveFirmwareWait); ; time.Sleep(2 * time.Second) {
			if noFirmware = h.firmwareMissing(nowIDs); len(noFirmware) == 0 || time.Now().After(end) {
				break
			}
			st.State, st.Why = "installing", "waiting for the firmware of "+strings.Join(noFirmware, ", ")+" from your other Pungs"
			h.setMoveLive(st)
			h.peersKick()
		}
	}
	if len(now)+len(waiting) > 0 {
		st.State, st.Got, st.Why = "restart", append(now, waiting...), restartWhy(c.Print.Name)
		if len(noFirmware) > 0 {
			st.Why += ". " + strings.Join(noFirmware, ", ") + " has no firmware here yet: none of your Pungs has it, or they are not reachable; add it on " + map[bool]string{true: "this computer", false: "this Push"}[onComputer] + "'s page"
		}
		h.setMoveLive(st)
		log.Printf("movesets: %q waits for Live's next start (installed now: %v; not listed by Live yet: %v)", c.Print.Name, now, waiting)
		if len(now) > 0 && onComputer && h.mods != nil {
			// a computer's Live is the player's (docs/PUNG-MACOS.md): Pung starts again by itself, so what was installed
			// is a device Live lists at its next start; Live is left alone. Only after an install: never in a loop
			time.AfterFunc(2*time.Second, func() { h.mods.apply() }) //nolint:errcheck
		}
		return
	}
	// once more, right before anything is changed: the Set open now is still this one, by Live's copy of it and by
	// its tracks (a Set opened meanwhile is left alone)
	if !h.stillOpen(c, sum) || !tracksAre(tracks, c) {
		st.State, st.Why = "none", ""
		h.setMoveLive(st)
		log.Printf("movesets: %q: another Set is open in Live now: nothing done", c.Print.Name)
		return
	}
	st.State, st.Left, st.Bring, st.Why = "completing", nil, &bringState{Name: c.Print.Name, State: "running", Into: "live"}, ""
	h.setMoveLive(st)
	left, err := h.bringMoveSlots(c, tracks, func(f func(*bringState)) {
		ml.mu.Lock()
		f(ml.st.Bring)
		ml.mu.Unlock()
	})
	ml.mu.Lock()
	b := *ml.st.Bring
	ml.mu.Unlock()
	st.Bring, st.Left = &b, left
	if err != nil {
		st.State, st.Why, st.Bring.State, st.Bring.Error = "failed", err.Error(), "failed", err.Error()
		h.setMoveLive(st)
		log.Printf("movesets: %q not completed: %v", c.Print.Name, err)
		return
	}
	st.State, st.Bring.State = "completed", "done"
	h.setMoveLive(st)
	ml.mu.Lock()
	ml.done[c.ID+"|"+ml.opening] = time.Now().UTC().Format(time.RFC3339)
	if ml.donePth != "" {
		if b, err := json.MarshalIndent(ml.done, "", " "); err == nil {
			os.WriteFile(ml.donePth, b, 0o644) //nolint:errcheck
		}
	}
	ml.mu.Unlock()
	log.Printf("movesets: %q completed in Live: %s%s", c.Print.Name, strings.Join(b.Tracks, ", "), leftNote(left))
}

// installForMoveSet: every module of the companion's slots that is not installed here and the catalog offers for this
// machine, installed (now); and every one that is here but Live does not list yet (waiting: installed since Live
// started, or not yet a device of Pung's). Live lists a new one only after it starts again.
func (h *Host) installForMoveSet(c *moveCompanion, say func(string)) (now, waiting, nowIDs []string) {
	if h.mods == nil || c.Stack == nil {
		return nil, nil, nil
	}
	have := h.mods.installed()
	seen := map[string]bool{}
	for _, e := range c.Stack.Entries {
		if e.Patch == nil {
			continue
		}
		for _, m := range e.Patch.Modules {
			if seen[m.ID] || !okModuleID(m.ID) {
				continue
			}
			seen[m.ID] = true
			if _, ok := have[m.ID]; ok || findModuleHere(h, m.ID) {
				if h.prov != nil && (h.stackClass(&stackDoc{Modules: []stackModule{m}}) == nil || !liveListsModule(h, m.ID)) {
					waiting = append(waiting, moduleName(h, m.ID))
				}
				continue
			}
			entry, ok := h.mods.entry(m.ID)
			if !ok {
				continue // (not offered for this machine: said when the slots come)
			}
			say("installing " + entry.Name)
			if err := h.mods.install(m.ID); err != nil {
				log.Printf("movesets: %s not installed for %q: %v", m.ID, c.Print.Name, err)
				continue
			}
			now = append(now, entry.Name)
			nowIDs = append(nowIDs, m.ID)
		}
	}
	return now, waiting, nowIDs
}

// moveFirmwareWait: how long a computer's Pung waits, after installing an instrument for a Move Set, for its firmware to
// come from the player's other Pungs before it starts again (an emulator written as a device without its firmware has
// no parameters in Live: NATIVE-MODULES.md, "Install a module's ROM before the Apply"); a test has its own
var moveFirmwareWait = 90 * time.Second

// firmwareMissing: of these installed modules, the names of those whose own files (firmware) are not all here yet
func (h *Host) firmwareMissing(ids []string) []string {
	var out []string
	for _, id := range ids {
		if h.mods != nil && h.mods.assetsMissing(id) > 0 {
			out = append(out, moduleName(h, id))
		}
	}
	return out
}

// liveListsModule: whether the Live running now lists a module's devices: one installed after Live started is not
// (Live reads the plugin's devices when it starts). A module that came with Pung, or a Live whose start is not known,
// counts as listed.
func liveListsModule(h *Host, id string) bool {
	started, ok := liveStarted()
	if !ok || h.mods == nil {
		return true
	}
	m, ok := h.mods.installed()[id]
	if !ok || !m.Managed {
		return true
	}
	fi, err := os.Lstat(h.mods.linkPath(m.Subdir, filepath.Base(m.Dir)))
	if err != nil {
		return true
	}
	return fi.ModTime().Before(started)
}

// restartWhy: what the player does when Live does not list a Set's instruments yet
func restartWhy(name string) string {
	if onComputer {
		return "Live lists new instruments when it starts: quit Live, start it again and open " + name + " again. Pung brings its slots then"
	}
	return "Live lists new instruments after it starts again: restart Live (your Set is saved first), and Pung brings its slots then"
}

// moduleName: a module's name as its module.json says it (its id where it says none)
func moduleName(h *Host, id string) string {
	if m, ok := findModule(h.modulesDir, id); ok && m.Name != "" {
		return m.Name
	}
	return id
}

// findModuleHere: a module is in this Pung's modules folder (built in, or installed)
func findModuleHere(h *Host, id string) bool {
	_, ok := findModule(h.modulesDir, id)
	return ok
}

// isOpen: the Set open in Live now (as last looked at) is this companion's Move Set (ml.mu held)
func (ml *moveLive) isOpen(c *moveCompanion) bool {
	if ml.print == nil {
		return false
	}
	if ml.openID != "" {
		return ml.openID == c.ID
	}
	m := matchMove(ml.print, "", []*moveCompanion{c})
	return m.Comp == c && feedsAlike(ml.print, c)
}

// stillOpen: Live's copy of its open Set is still the one the completion was asked for (the newest in the same
// preferences, with the same bytes)
func (h *Host) stillOpen(c *moveCompanion, sum string) bool {
	ml := h.moveLiveDesk()
	ml.mu.Lock()
	path, prefs := ml.openPath, ml.prefs
	ml.mu.Unlock()
	if path == "" || liveOpenedSet(prefs) != path {
		return false
	}
	b, err := os.ReadFile(path)
	return err == nil && songSum(b) == sum
}

// tracksAre: Live's tracks are the Move Set's, as far as its slots need: every track that feeds a slot is there, of its
// kind, at its place
func tracksAre(tracks []liveTrackRow, c *moveCompanion) bool {
	for _, s := range c.Slots {
		for _, f := range s.Feeds {
			if f >= len(tracks) || f >= len(c.Print.Tracks) || tracks[f].Kind != c.Print.Tracks[f].Kind {
				return false
			}
		}
	}
	return true
}

func leftNote(left []string) string {
	if len(left) == 0 {
		return ""
	}
	return " (not: " + strings.Join(left, "; ") + ")"
}

// liveAnswersHow: what lets Live answer here, in the player's words
func liveAnswersHow() string {
	if onComputer {
		return "Live does not answer Pung yet: in Live's Settings, Link, Tempo & MIDI, choose Pung as a Control Surface (once)"
	}
	return "Live does not answer through the PushHack Remote Script"
}

// bringMoveSlots: the slots that are not in Live yet brought in, each on a track of its own; what could not come,
// each with why. tracks: Live's tracks before (the Move's first, in the Move's order).
func (h *Host) bringMoveSlots(c *moveCompanion, tracks []liveTrackRow, say func(func(*bringState))) ([]string, error) {
	return bringMoveSlotsWith(moveBringHost(h), c, tracks, say)
}

// moveBringHost: this deployment as a bringHost (a test has its own)
var moveBringHost = func(h *Host) bringHost { return hostBring{h} }

// moveTrackPlan: one track a slot becomes in Live. A slot's MIDI effects each sit on a track of their own (a Pung MIDI
// effect in Live plays on its own track and hands its notes on), the instrument and its audio effects on the last,
// which carries the slot's strip; the first takes the Move track's notes, each other the notes of the one before.
type moveTrackPlan struct {
	Name     string
	Slot     moveSlot
	FromMove bool   // the first of its slot's: its notes from the Move track that fed the slot
	From     string // else the track before it in the slot's chain, and its device
	FromDev  string
	Last     bool // the instrument's: the slot's strip
	// Replace: the Move track it goes onto, in place of the Move's own instrument there (the Move's setting,
	// "replace"): the clips stay, and so do the track's name, input and mixer
	Replace     json.RawMessage
	ReplaceName string
}

func bringMoveSlotsWith(bh bringHost, c *moveCompanion, tracks []liveTrackRow, say func(func(*bringState))) ([]string, error) {
	if c.Stack == nil || c.Stack.Rack == nil {
		return nil, errors.New("the Move's Set came without its slots")
	}
	var left []string
	have := map[string]bool{}
	for _, t := range tracks {
		have[t.Name] = true
	}
	byChain := map[int][]stackEntry{}
	for _, e := range c.Stack.Entries {
		if e.Rack != nil && e.Patch != nil {
			byChain[e.Rack.Chain] = append(byChain[e.Rack.Chain], e)
		}
	}
	sub := *c.Stack
	sub.Entries = nil
	sub.Rack = &rackLayout{Chains: []rackChainDoc{}}
	plans := map[string]moveTrackPlan{}
	used := map[string]bool{}
	for k := range have {
		used[k] = true
	}
	for _, s := range c.Slots {
		if have[s.Track] {
			continue // (there already: brought before, or the player made it so)
		}
		ents := byChain[s.Chain]
		sort.SliceStable(ents, func(i, j int) bool { return ents[i].Rack.Index < ents[j].Rack.Index })
		var fx, inst []stackEntry
		instOK := true
		for _, e := range ents {
			lead, _ := e.Patch.lead()
			if _, err := bh.rackOf(e.Patch); err != nil {
				if e.Rack.Kind == "instrument" {
					instOK = false
					left = append(left, s.Track+": "+err.Error())
				} else {
					left = append(left, s.Track+" › "+lead.Name+": "+err.Error())
				}
				continue
			}
			if e.Rack.Kind == "midi_fx" {
				fx = append(fx, e)
			} else {
				inst = append(inst, e)
			}
		}
		if !instOK || len(inst) == 0 {
			continue // (a slot's effects with no instrument play nothing)
		}
		if c.Mode == moveModeReplace {
			// in place of the Move's own instrument on the track that played the slot, where that can be exact
			why, f := "", -1
			switch {
			case len(fx) > 0:
				why = "its MIDI effect plays on a track of its own in Live, so the slot has a track of its own"
			case len(s.Feeds) == 0:
				why = "no Move track played it, so it has a track of its own"
			case len(s.Feeds) > 1:
				why = "more than one Move track played it, so it has a track of its own"
			default:
				f = s.Feeds[0]
				if f >= len(tracks) || tracks[f].Kind != "midi" {
					why, f = "its Move track is not in Live, so it has a track of its own", -1
				}
			}
			if f >= 0 {
				rack, _ := bh.rackOf(inst[0].Patch)
				if trackHolds(tracks[f].Ref, rack) {
					continue // (done before: the Move track holds the slot's instrument)
				}
				ci := len(sub.Rack.Chains)
				sub.Rack.Chains = append(sub.Rack.Chains, rackChainDoc{Name: s.Track, Source: -1, Channel: -1, KeyHi: 127, VelLo: 1, VelHi: 127})
				for i, e := range inst {
					e2 := e
					rp := *e.Rack
					rp.Chain, rp.Index = ci, i
					e2.Rack = &rp
					sub.Entries = append(sub.Entries, e2)
				}
				plans[s.Track] = moveTrackPlan{Name: s.Track, Slot: s, Last: true, Replace: tracks[f].Ref, ReplaceName: tracks[f].Name}
				used[s.Track] = true
				continue
			}
			left = append(left, s.Track+": "+why)
		}
		prev, prevDev := "", ""
		add := func(name string, es []stackEntry, last bool) {
			ci := len(sub.Rack.Chains)
			sub.Rack.Chains = append(sub.Rack.Chains, rackChainDoc{Name: name, Source: -1, Channel: -1, KeyHi: 127, VelLo: 1, VelHi: 127})
			for i, e := range es {
				e2 := e
				rp := *e.Rack
				rp.Chain, rp.Index = ci, i
				e2.Rack = &rp
				sub.Entries = append(sub.Entries, e2)
			}
			pl := moveTrackPlan{Name: name, Slot: s, FromMove: prev == "", From: prev, FromDev: prevDev, Last: last}
			plans[name] = pl
			used[name] = true
			prev = name
			if r, err := bh.rackOf(es[0].Patch); err == nil {
				prevDev = r
			}
		}
		for _, e := range fx {
			lead, _ := e.Patch.lead()
			name := fmt.Sprintf("Slot %d · %s", s.Slot, lead.Name)
			for n := 2; used[name]; n++ {
				name = fmt.Sprintf("Slot %d · %s %d", s.Slot, lead.Name, n)
			}
			add(name, []stackEntry{e}, false)
		}
		add(s.Track, inst, true)
	}
	if len(plans) == 0 {
		if len(left) > 0 {
			return left, errors.New("nothing of the Move's slots can be played here" + leftNote(left))
		}
		return nil, nil
	}
	hooks := &bringHooks{
		existing: func(l stackLine) (json.RawMessage, []string) {
			pl, ok := plans[l.Name]
			if !ok || pl.Replace == nil {
				return nil, nil
			}
			if err := clearTrack(pl.Replace); err != nil {
				// the Move's instrument could not be taken off: the slot on a track of its own, as the other way
				pl.Replace, pl.FromMove = nil, true
				plans[l.Name] = pl
				return nil, []string{"the Move's instrument on " + pl.ReplaceName + " could not be taken off (" + err.Error() + "), so it has a track of its own"}
			}
			return pl.Replace, nil
		},
		onTrack: func(l stackLine, ref json.RawMessage) []string {
			pl, ok := plans[l.Name]
			if !ok || pl.Replace != nil {
				return nil // (in place of the Move's instrument: the track's input and mixer are the Move track's own)
			}
			return moveTrackSetUp(pl, ref, tracks)
		},
	}
	if err := bringSetWith(bh, &sub, say, hooks); err != nil {
		return left, err
	}
	return left, nil
}

// trackDevices: the devices on a track, by name, in their order
func trackDevices(ref json.RawMessage) ([]string, error) {
	data, err := bringLive("device", "list", map[string]any{"track": ref})
	if err != nil {
		return nil, err
	}
	var dl struct {
		Devices []struct {
			Name string `json:"name"`
		} `json:"devices"`
	}
	if err := json.Unmarshal(data, &dl); err != nil {
		return nil, err
	}
	var out []string
	for _, d := range dl.Devices {
		out = append(out, d.Name)
	}
	return out, nil
}

// trackHolds: a track holds a device of this name (a slot's instrument brought before)
func trackHolds(ref json.RawMessage, name string) bool {
	if name == "" {
		return false
	}
	ds, err := trackDevices(ref)
	if err != nil {
		return false
	}
	for _, d := range ds {
		if d == name {
			return true
		}
	}
	return false
}

// clearTrack: every device of a track taken off (the Move's own instrument, and whatever it carried), the last first;
// an error where one stays
func clearTrack(ref json.RawMessage) error {
	ds, err := trackDevices(ref)
	if err != nil {
		return err
	}
	for i := len(ds) - 1; i >= 0; i-- {
		if _, err := bringLive("device", "delete", map[string]any{"track": ref, "device": i}); err != nil {
			return err
		}
	}
	if left, err := trackDevices(ref); err != nil || len(left) > 0 {
		return fmt.Errorf("%d device(s) stayed", len(left))
	}
	return nil
}

// moveTrackSetUp: a slot's track takes its notes from the Move track that fed the slot, or from the track of the MIDI
// effect before it (monitoring In: it plays what it is given, as the slot did beside the Move's track); the
// instrument's track takes the slot's pan, mute and volume
func moveTrackSetUp(pl moveTrackPlan, ref json.RawMessage, tracks []liveTrackRow) []string {
	var why []string
	s := pl.Slot
	switch {
	case !pl.FromMove:
		if _, err := bringLive("track", "set_routing", map[string]any{"track": ref, "input_type": pl.From,
			"input_channel": []string{pl.FromDev, pl.FromDev + " (Pung)", "Post FX", "Pre FX"}}); err != nil {
			why = append(why, fmt.Sprintf("it could not take its notes from %s: %v", pl.From, err))
		}
	case len(s.Feeds) == 0:
		why = append(why, "no Move track played it: it plays what you play into it")
	default:
		f := s.Feeds[0]
		if f >= len(tracks) {
			why = append(why, "its Move track is not in Live")
			break
		}
		if _, err := bringLive("track", "set_routing", map[string]any{"track": ref, "input_type": tracks[f].Name,
			"input_channel": []string{"Post FX", "Pre FX", "Post Mixer"}}); err != nil {
			why = append(why, fmt.Sprintf("it could not take its notes from %s: %v", tracks[f].Name, err))
		}
		if len(s.Feeds) > 1 {
			var also []string
			for _, x := range s.Feeds[1:] {
				if x < len(tracks) {
					also = append(also, tracks[x].Name)
				}
			}
			why = append(why, "it also played "+strings.Join(also, ", ")+": a track in Live takes its notes from one")
		}
	}
	set := map[string]any{"track": ref, "monitoring": 0}
	if pl.Last && s.Pan != 0 {
		set["pan"] = math.Max(-1, math.Min(1, s.Pan))
	}
	if pl.Last && s.Muted {
		set["mute"] = true
	}
	if _, err := bringLive("track", "set", set); err != nil {
		why = append(why, "its monitoring and strip: "+err.Error())
	}
	if db := volumeDB(s.Volume); pl.Last && math.Abs(db) > 0.05 {
		if err := setTrackDB(ref, db); err != nil {
			why = append(why, "its volume: "+err.Error())
		}
	}
	return why
}

// setTrackDB: a track's volume set to a level in dB, by Live's own display of it (Live's fader is not a formula
// Pung knows: it is set and read back until Live says the level)
func setTrackDB(ref json.RawMessage, db float64) error {
	read := func() (float64, error) {
		data, err := bringLive("track", "get", map[string]any{"track": ref})
		if err != nil {
			return 0, err
		}
		// (the Remote Script puts a track's mixer values at the top of its answer: track.py, get)
		var t struct {
			Volume struct {
				Display string `json:"display"`
			} `json:"volume"`
		}
		if err := json.Unmarshal(data, &t); err != nil {
			return 0, err
		}
		v, ok := dbOfDisplay(t.Volume.Display)
		if !ok {
			return 0, fmt.Errorf("Live shows its volume as %q", t.Volume.Display)
		}
		return v, nil
	}
	lo, hi := 0.0, 1.0
	for i := 0; i < 14; i++ {
		mid := (lo + hi) / 2
		if _, err := bringLive("track", "set", map[string]any{"track": ref, "volume": mid}); err != nil {
			return err
		}
		got, err := read()
		if err != nil {
			return err
		}
		if math.Abs(got-db) < 0.05 {
			return nil
		}
		if got < db {
			lo = mid
		} else {
			hi = mid
		}
	}
	return nil
}

// ---- the page ------------------------------------------------------------------------------------------------------

func (h *Host) moveSetRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/movesets", func(w http.ResponseWriter, r *http.Request) {
		ml := h.moveLiveDesk()
		ml.mu.Lock()
		st := ml.st
		ml.mu.Unlock()
		var comps []map[string]any
		for _, c := range h.moveCompanions() {
			var slots []string
			for _, s := range c.Slots {
				slots = append(slots, s.Track)
			}
			comps = append(comps, map[string]any{"id": c.ID, "name": c.Print.Name, "slots": slots, "made": c.Made})
		}
		sort.Slice(comps, func(i, j int) bool { return comps[i]["name"].(string) < comps[j]["name"].(string) })
		writeJSON(w, 200, map[string]any{"ok": true, "live": st, "companions": comps,
			"auto": h.settings == nil || !h.settings.get().MoveSetsOff})
	})
	mux.HandleFunc("POST /api/movesets/complete", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID string `json:"id"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in) != nil || !okMoveSetID(in.ID) {
			fail(w, 400, `body must be {"id": a Move Set's id}`)
			return
		}
		var c *moveCompanion
		for _, x := range h.moveCompanions() {
			if x.ID == in.ID {
				c = x
			}
		}
		if c == nil {
			fail(w, 404, "no Move Set of that id is known here")
			return
		}
		ml := h.moveLiveDesk()
		ml.mu.Lock()
		sum, busy, open := ml.sum, ml.busy, ml.isOpen(c)
		ml.mu.Unlock()
		if busy {
			fail(w, 409, "a Move Set is being completed now")
			return
		}
		if !open {
			fail(w, 409, "%s is not the Set Live has open: open it in Live first", c.Print.Name)
			return
		}
		go h.completeMoveSet(c, sum, true)
		writeJSON(w, 200, map[string]any{"ok": true})
	})
}
