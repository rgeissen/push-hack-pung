package main

// contractold.go: the devices from before the Set contract, on an
// installation that has them (contract.go keeps each beside its contract
// device, named "… (old)", for the Sets saved with it). In a host that lists
// plugins (Live on a computer) every such module then stands twice. A player
// whose Sets need none of them can have them removed, on Pung's own page
// (Setup), and bring them back.
//
// Removed means: out of the class file, so the host no longer knows them from
// its next start; a Set saved with one then opens without that device. Their
// layouts are kept aside (classes-old.json), so one brought back has every
// parameter where a Set left it.
//
// They are removed only from a session that has none of them. Live recovers
// a Set after a crash by replaying its history, and that replay crashes on a
// device whose class is gone (CLAUDE.md, Facts measured on a Push 3): so not
// while one is open, not while the Live that runs has had one (old-used.json
// names the Live an old device was last made in), and not while Live does
// not answer (it may be asking whether to recover). This Pung goes on
// serving them until it stops; nothing can make a new one.

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

const (
	oldAsideFile = "classes-old.json" // the removed classes, as they were
	oldUsedFile  = "old-used.json"    // the Live an old device was last made in
)

// contractState: how the contract stands on this installation (GET
// /api/status, "set_contract"; Pung's page, Setup)
type contractState struct {
	mu      sync.Mutex
	on      bool
	waiting bool            // its devices are written for the host's next start, and not offered yet
	old     map[string]bool // every class from before the contract that has a contract device here (by UID)
	file    string          // the class file the plugin reads, and the binary whose time tells the host to scan again
	so      string
	used    bool // an old device was made since this Pung started
	// how many the host is given, and how many were removed: counted when the
	// classes are written and when they change (the status is asked every second)
	nOld, nGone int
}

// contractSet: how this start stands (main.go), before the classes are written
func (h *Host) contractSet(waiting bool, old map[string]bool) {
	c := &h.contract
	c.mu.Lock()
	c.on, c.waiting, c.old = true, waiting, old
	c.mu.Unlock()
}

// contractReady: the class file is written; where it is, for the changes
// made while Pung runs
func (h *Host) contractReady(file, so string) {
	c := &h.contract
	c.mu.Lock()
	c.file, c.so = file, so
	c.mu.Unlock()
	h.countOld()
}

func (h *Host) countOld() {
	c := &h.contract
	c.mu.Lock()
	defer c.mu.Unlock()
	c.nOld, c.nGone = 0, 0
	if c.on && !c.waiting && h.dataDir != "" {
		c.nOld, c.nGone = len(h.oldKnown()), len(oldAside(h.dataDir))
	}
}

func readClasses(path string) []*livedevice.Class {
	var out []*livedevice.Class
	if raw, err := os.ReadFile(path); err == nil {
		json.Unmarshal(raw, &out) //nolint:errcheck // unreadable: none
	}
	return out
}

// oldAside: the classes that were removed, without any that is known again
// (a Pung run with the contract switched off brings them back as they were)
func oldAside(dataDir string) []*livedevice.Class {
	known := map[string]bool{}
	for _, c := range knownClasses(dataDir) {
		if c != nil {
			known[c.UID] = true
		}
	}
	var out []*livedevice.Class
	for _, c := range readClasses(filepath.Join(dataDir, oldAsideFile)) {
		if c != nil && !known[c.UID] {
			out = append(out, c)
		}
	}
	return out
}

func writeClassList(path string, cs []*livedevice.Class) {
	if len(cs) == 0 {
		os.Remove(path)
		return
	}
	raw, _ := json.Marshal(cs)
	writeFileAtomic(path, raw)
}

// oldKnown: the devices from before the contract that the host is given
func (h *Host) oldKnown() []*livedevice.Class {
	var out []*livedevice.Class
	for _, c := range knownClasses(h.dataDir) {
		if c != nil && h.contract.old[c.UID] {
			out = append(out, c)
		}
	}
	return out
}

// oldInUse: open devices of a class from before the contract
func (h *Host) oldInUse() int {
	if h.prov == nil {
		return 0
	}
	h.prov.mu.Lock()
	defer h.prov.mu.Unlock()
	n := 0
	for _, d := range h.prov.devs {
		if d != nil && d.c != nil && d.c.legacy {
			n++
		}
	}
	return n
}

// oldMade: an old device was made (devices.go, New). Which Live it was made
// in is filed, so a Pung started again in the same session still knows.
func (h *Host) oldMade() {
	c := &h.contract
	c.mu.Lock()
	c.used = true
	c.mu.Unlock()
	if at, runs := liveStarted(); runs && h.dataDir != "" {
		p := filepath.Join(h.dataDir, oldUsedFile)
		var was struct {
			LiveStarted time.Time `json:"live_started"`
		}
		if raw, err := os.ReadFile(p); err == nil && json.Unmarshal(raw, &was) == nil && was.LiveStarted.Equal(at) {
			return
		}
		raw, _ := json.Marshal(map[string]any{"live_started": at})
		writeFileAtomic(p, raw)
	}
}

// oldInSession: whether the session that is open may hold an old device in
// its history
func (h *Host) oldInSession() bool {
	c := &h.contract
	c.mu.Lock()
	used := c.used
	c.mu.Unlock()
	if used {
		return true
	}
	at, runs := liveStarted()
	if !runs {
		return false
	}
	var was struct {
		LiveStarted time.Time `json:"live_started"`
	}
	raw, err := os.ReadFile(filepath.Join(h.dataDir, oldUsedFile))
	return err == nil && json.Unmarshal(raw, &was) == nil && was.LiveStarted.Equal(at)
}

// liveAnswers: Live runs and its Remote Script answers (it does not while
// Live asks a question on the Push's screen). A var for the tests.
var liveAnswers = func() (runs, answers bool) {
	if _, runs = liveStarted(); !runs {
		return false, false
	}
	if onComputer {
		// A Mac has no Remote Script to ask, and no question of Live's that only a Push's buttons
		// answer. Asked all the same, a Mac's Pung refused to remove the old devices while Live ran,
		// in a Push's words (0.6.7, the owner's Mac, 2026-11-29).
		return true, true
	}
	_, err := liveCall("track", "list", nil)
	return true, err == nil
}

func (h *Host) contractStatus() map[string]any {
	c := &h.contract
	c.mu.Lock()
	on, waiting, old, gone := c.on, c.waiting, c.nOld, c.nGone
	c.mu.Unlock()
	return map[string]any{"on": on, "waiting": waiting, "old": old, "old_gone": gone, "old_in_use": h.oldInUse()}
}

var errOldRefused = errors.New("refused")

// liveStartsAgain: when a host reads Pung's classes anew, in the words of where Pung runs
func liveStartsAgain() string {
	if onComputer {
		return "Live has started again"
	}
	return "the Push has started again"
}

// removeOld takes the devices from before the contract out of the class file
// and files them aside. why: said to the player when it is refused.
func (h *Host) removeOld() (n int, why string, err error) {
	c := &h.contract
	c.mu.Lock()
	ready := c.on && !c.waiting
	c.mu.Unlock()
	if !ready {
		return 0, "Live still has only the devices from before: the new ones come when " + liveStartsAgain() + ".", errOldRefused
	}
	if n := h.oldInUse(); n > 0 {
		return 0, "The Set that is open uses old devices. Open a Set without them first.", errOldRefused
	}
	if h.oldInSession() {
		return 0, "A Set with old devices was open since Live started. Remove them after " + liveStartsAgain() + ", before opening such a Set.", errOldRefused
	}
	if runs, answers := liveAnswers(); runs && !answers {
		return 0, "Live does not answer. If it asks a question on the Push's screen, answer it first.", errOldRefused
	}
	defer h.countOld()
	c.mu.Lock()
	defer c.mu.Unlock()
	var keep, gone []*livedevice.Class
	for _, k := range knownClasses(h.dataDir) {
		if k != nil && c.old[k.UID] {
			gone = append(gone, k)
		} else if k != nil {
			keep = append(keep, k)
		}
	}
	if len(gone) == 0 {
		return 0, "", nil
	}
	if err := h.rewriteClassFile(func(k *livedevice.Class) bool { return !c.old[k.UID] }, nil); err != nil {
		return 0, "", err
	}
	writeClassList(filepath.Join(h.dataDir, oldAsideFile), append(readClasses(filepath.Join(h.dataDir, oldAsideFile)), gone...))
	writeClassList(filepath.Join(h.dataDir, "classes-known.json"), keep)
	return len(gone), "", nil
}

// restoreOld gives the host the removed devices again, as they were. The
// host knows them from its next start, and Pung serves them from its own.
func (h *Host) restoreOld() (int, error) {
	c := &h.contract
	defer h.countOld()
	c.mu.Lock()
	defer c.mu.Unlock()
	aside := oldAside(h.dataDir)
	if len(aside) == 0 {
		os.Remove(filepath.Join(h.dataDir, oldAsideFile))
		return 0, nil
	}
	if err := h.rewriteClassFile(nil, aside); err != nil {
		return 0, err
	}
	writeClassList(filepath.Join(h.dataDir, "classes-known.json"), append(knownClasses(h.dataDir), aside...))
	os.Remove(filepath.Join(h.dataDir, oldAsideFile))
	return len(aside), nil
}

// rewriteClassFile: the class file with only the classes keep allows, and
// with more after them
func (h *Host) rewriteClassFile(keep func(*livedevice.Class) bool, more []*livedevice.Class) error {
	c := &h.contract
	if c.file == "" {
		return errors.New("no class file")
	}
	raw, err := os.ReadFile(c.file)
	if err != nil {
		return err
	}
	var f livedevice.ClassFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return err
	}
	have := map[string]bool{}
	var out []*livedevice.Class
	for _, k := range append(f.Classes, more...) {
		if k != nil && !have[k.UID] && (keep == nil || keep(k)) {
			have[k.UID] = true
			out = append(out, k)
		}
	}
	_, err = livedevice.WriteClasses(c.file, c.so, out)
	return err
}

// POST /api/contract/old {"keep": false}: the devices from before the
// contract are removed; {"keep": true}: they are brought back.
func (h *Host) contractRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/contract/old", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Keep *bool `json:"keep"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&body) != nil || body.Keep == nil {
			fail(w, 400, `body: {"keep": true|false}`)
			return
		}
		var n int
		var err error
		if *body.Keep {
			n, err = h.restoreOld()
		} else {
			var why string
			if n, why, err = h.removeOld(); err == errOldRefused {
				fail(w, 409, "%s", why)
				return
			}
		}
		if err != nil {
			fail(w, 500, "%v", err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "count": n, "set_contract": h.contractStatus()})
	})
}
