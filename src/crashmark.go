package main

// crashmark.go: a module that ends Pung while its device is being made is remembered as a hang is (watchdog.go).
//
// A hang is caught by the watchdog, which times the call. A crash is not: the process is gone. Pung was started again
// with the same kept states, Live made the same devices again, the same module crashed again, and after five lives the
// watcher gave up, every Pung device in the Set silent and nothing to say which one it was (the review of 2026-12-09).
// So, while a device is made and its state given back, its module is named in <data>/making.json; it is taken out
// when that is done. A Pung that finds the file at its start knows the one before ended while making those devices:
// each counts against its module as a hang does, and a module that does it twice within hangMemory is left out
// (devices.go, leftOut), so the rest of the Set plays. A Pung stopped in order while a device was made (rare: a
// device is made in a second) counts once, which leaves nothing out.

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const makingFile = "making.json"

type makingMarks struct {
	mu   sync.Mutex
	path string
	n    map[string]int
}

func (h *Host) makingDesk() *makingMarks {
	h.makingOnce.Do(func() { h.making = &makingMarks{path: filepath.Join(h.dataDir, makingFile), n: map[string]int{}} })
	return h.making
}

// makingStart, makingDone: a device of module is being made, and is done
func (h *Host) makingStart(module string) { h.makingDesk().change(module, 1) }
func (h *Host) makingDone(module string)  { h.makingDesk().change(module, -1) }

func (m *makingMarks) change(module string, by int) {
	if m == nil || m.path == "" || module == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.n[module] += by
	if m.n[module] <= 0 {
		delete(m.n, module)
	}
	if len(m.n) == 0 {
		os.Remove(m.path) //nolint:errcheck
		return
	}
	raw, _ := json.Marshal(m.n)
	writeFileAtomic(m.path, raw)
}

// countCrashWhileMaking: at the start of the Pung that does the work, what the one before was making when it ended
// counts against those modules
func (h *Host) countCrashWhileMaking() {
	p := filepath.Join(h.dataDir, makingFile)
	raw, err := os.ReadFile(p)
	if err != nil {
		return
	}
	os.Remove(p) //nolint:errcheck
	var n map[string]int
	if json.Unmarshal(raw, &n) != nil {
		return
	}
	for module := range n {
		log.Printf("watchdog: the Pung before ended while it made a device of %s: counted against it as a hang", module)
		h.hangs.add(module, time.Now())
	}
}
