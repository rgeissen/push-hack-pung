package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A probe that fails while others run is tried again alone, and a module
// that passes then is not left out; one that fails twice is.
func TestAFailedProbeIsTriedAgainAlone(t *testing.T) {
	dir := t.TempDir()
	var mods []ModuleInfo
	for _, id := range []string{"sound", "flaky", "broken"} {
		d := filepath.Join(dir, "modules", id)
		os.MkdirAll(d, 0o755)
		os.WriteFile(filepath.Join(d, "module.json"), []byte("{}"), 0o644)
		mods = append(mods, ModuleInfo{ID: id, Dir: d, Loadable: true})
	}
	calls := map[string]int{}
	stub := probeChild
	defer func() { probeChild = stub }()
	probeChild = func(exe, modulesDir string, m ModuleInfo) screenVerdict {
		screenMu.Lock()
		calls[m.ID]++
		n := calls[m.ID]
		screenMu.Unlock()
		switch {
		case m.ID == "broken", m.ID == "flaky" && n == 1:
			return screenVerdict{Why: "its probe failed (signal: segmentation fault)"}
		}
		return screenVerdict{OK: true, Probe: &probeRecord{}}
	}
	h := &Host{dataDir: dir, modulesDir: filepath.Join(dir, "modules")}
	out := h.screenModules(mods)
	got := map[string]bool{}
	for _, m := range out {
		got[m.ID] = m.Loadable
	}
	if !got["sound"] || !got["flaky"] || got["broken"] {
		t.Errorf("loadable after the probes: %v (want sound and flaky, not broken)", got)
	}
	if calls["sound"] != 1 || calls["flaky"] != 2 || calls["broken"] != 2 {
		t.Errorf("probes run: %v (want sound once, the two that failed twice)", calls)
	}
	// the next start asks none of them again
	h.screenModules(mods)
	if calls["sound"] != 1 || calls["flaky"] != 2 || calls["broken"] != 2 {
		t.Errorf("probes run after a second start: %v", calls)
	}
}
