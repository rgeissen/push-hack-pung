package main

import (
	"os"
	"path/filepath"
	"testing"
)

// The probe records an iPad's app carries (screenShipped): an instrument the app has a record of is never probed at a
// start, whether that record matches its files or not, at the first start and every one after. Build 5 on the owner's
// iPad (2026-12-20) probed two instruments at every start, in Pung's own process, holding "Pung is starting" for about
// two minutes: their records were older than their files, and a stale record also replaced the good one the cache had
// written after the probe. An instrument the app has no record of is probed once, and kept.
func TestTheAppsProbeRecordsSpareEveryStart(t *testing.T) {
	dir := t.TempDir()
	var mods []ModuleInfo
	for _, id := range []string{"current", "stale", "unknown"} {
		d := filepath.Join(dir, "modules", id)
		os.MkdirAll(d, 0o755)
		os.WriteFile(filepath.Join(d, "module.json"), []byte(`{"id":"`+id+`"}`), 0o644)
		mods = append(mods, ModuleInfo{ID: id, Dir: d, Loadable: true})
	}
	calls := map[string]int{}
	stubProbe, stubShipped := probeChild, screenShipped
	defer func() { probeChild, screenShipped = stubProbe, stubShipped }()
	probeChild = func(exe, modulesDir string, m ModuleInfo) screenVerdict {
		screenMu.Lock()
		calls[m.ID]++
		screenMu.Unlock()
		return screenVerdict{OK: true, Probe: &probeRecord{}}
	}
	screenShipped = func(string) map[string]screenVerdict {
		return map[string]screenVerdict{
			"current": {Key: screenKey(mods[0]), OK: true, Probe: &probeRecord{}},
			"stale":   {Key: "made-before-its-files-changed", OK: true, Probe: &probeRecord{}},
		}
	}
	h := &Host{dataDir: dir, modulesDir: filepath.Join(dir, "modules")}
	for start := 1; start <= 3; start++ {
		out := h.screenModules(mods)
		for _, m := range out {
			if !m.Loadable {
				t.Errorf("start %d: %s left out", start, m.ID)
			}
		}
		if calls["current"] != 0 || calls["stale"] != 0 || calls["unknown"] != 1 {
			t.Fatalf("start %d: probes run %v (want only the instrument the app has no record of, once)", start, calls)
		}
	}
}

// An instrument that writes into its own folder when it loads (Magneto a .meta file, Streamrtsp a log) is kept under
// its key from before the probe: the next start finds it known and asks nothing (it was probed at every start, and an
// iPad's shipped records, made in the simulator where the app's folder is writable, never matched; 2026-12-20).
func TestAnInstrumentThatWritesIntoItsFolderIsProbedOnce(t *testing.T) {
	dir := t.TempDir()
	d := filepath.Join(dir, "modules", "writer")
	os.MkdirAll(d, 0o755)
	os.WriteFile(filepath.Join(d, "module.json"), []byte(`{"id":"writer"}`), 0o644)
	mods := []ModuleInfo{{ID: "writer", Dir: d, Loadable: true}}
	calls := 0
	stub := probeChild
	defer func() { probeChild = stub }()
	probeChild = func(exe, modulesDir string, m ModuleInfo) screenVerdict {
		calls++
		os.WriteFile(filepath.Join(m.Dir, "writer-runtime.log"), []byte("loaded\n"), 0o644)
		return screenVerdict{OK: true, Probe: &probeRecord{}}
	}
	h := &Host{dataDir: dir, modulesDir: filepath.Join(dir, "modules")}
	h.screenModules(mods)
	os.Remove(filepath.Join(d, "writer-runtime.log")) // (an iPad never keeps it: its app's folder is read-only)
	h.screenModules(mods)
	if calls != 1 {
		t.Fatalf("probed %d times over two starts (want once)", calls)
	}
}
