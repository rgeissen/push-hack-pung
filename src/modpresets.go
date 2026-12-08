package main

// modpresets.go: presets a module wrote itself into the player's preset folder are the module's, not the player's
// (found 2026-12-09: the network listed Tablor's factory presets twice under the owner's account, one copy from
// each of two Tablor versions, with no maker; "solve all of the open items - production grade").
//
// Some modules put their factory presets where the player's own are, on first use: Tablor and TinyHouse write
// presets/<module>/*.json and a note ".installed" with their version beside them. Pung read those as the player's
// presets: the first tier copied them to the player's other Pungs, and the network offered them as the player's own,
// one object per version of the module. They are the module's, every Pung that has the module has them from it, and
// a module's factory presets are references in the network, never files (netfactory.go). So:
//   - a preset written with its module's note (within two minutes of it) and unchanged since is the module's
//     (moduleWrote); a preset the player saved or edited later is theirs, as before;
//   - the first tier says so of such a file (shareFile.Theirs), never fetches one, and every Pung that hears it
//     remembers its bytes (module-presets.json): a copy that came before, without the note, is known by them;
//   - the network never offers one (scanDir).
// Nothing is removed: the files stay where they are, and the player plays them as before.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	moduleNote        = ".installed" // what a module that writes its own presets leaves beside them
	moduleWriteWindow = 2 * time.Minute
)

// moduleWrote: the preset file at p, last written at mod, is one its module wrote with its note
func moduleWrote(p string, mod time.Time) bool {
	fi, err := os.Stat(filepath.Join(filepath.Dir(p), moduleNote))
	if err != nil || !fi.Mode().IsRegular() {
		return false
	}
	d := mod.Sub(fi.ModTime())
	if d < 0 {
		d = -d
	}
	return d <= moduleWriteWindow
}

// modulePresets: the bytes (SHA-256) of presets known as their module's here or on the player's other Pungs
type modulePresets struct {
	mu   sync.Mutex
	file string
	shas map[string]bool
}

func (h *Host) modulePresets() *modulePresets {
	h.modPresetsOnce.Do(func() {
		mp := &modulePresets{shas: map[string]bool{}}
		if h.dataDir != "" {
			mp.file = filepath.Join(h.dataDir, "network", "module-presets.json")
			if raw, err := os.ReadFile(mp.file); err == nil {
				var list []string
				if json.Unmarshal(raw, &list) == nil {
					for _, s := range list {
						mp.shas[s] = true
					}
				}
			}
		}
		h.modPresets = mp
	})
	return h.modPresets
}

func (mp *modulePresets) has(sha string) bool {
	if mp == nil || sha == "" {
		return false
	}
	mp.mu.Lock()
	defer mp.mu.Unlock()
	return mp.shas[sha]
}

// add: these bytes are a module's preset; written down at once (a handful, rarely)
func (mp *modulePresets) add(sha string) {
	if mp == nil || !validSha(sha) {
		return
	}
	mp.mu.Lock()
	defer mp.mu.Unlock()
	if mp.shas[sha] {
		return
	}
	mp.shas[sha] = true
	if mp.file == "" {
		return
	}
	list := make([]string, 0, len(mp.shas))
	for s := range mp.shas {
		list = append(list, s)
	}
	b, _ := json.Marshal(list)
	os.MkdirAll(filepath.Dir(mp.file), 0o755) //nolint:errcheck
	writeWhole(mp.file, b, 0o644)             //nolint:errcheck
}

// presetIsModules: the preset file at p (its bytes sha) is its module's, here or as the player's other Pungs know it
func (h *Host) presetIsModules(p, sha string, mod time.Time) bool {
	if h == nil {
		return false
	}
	if moduleWrote(p, mod) {
		h.modulePresets().add(sha)
		return true
	}
	return h.modulePresets().has(sha)
}
