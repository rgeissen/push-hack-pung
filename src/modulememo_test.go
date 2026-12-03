package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A module's description is remembered between looks (modules.go), and never
// past a change: a new version in module.json, a file added beside it, a
// module added or removed are all seen at the next look. The look is made
// after the two-second cache of the whole tree has passed, as the sync's is.
func TestAModuleIsReadAgainOnlyWhenItChanged(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "sound_generators", "tablor")
	os.MkdirAll(dir, 0o755) //nolint:errcheck
	write := func(p, s string) {
		t.Helper()
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(dir, "module.json"), `{"id":"tablor","name":"Tablor","version":"1.0.0"}`)
	look := func() map[string]ModuleInfo {
		scanMu.Lock()
		delete(scanCache, root) // (past the tree's two seconds)
		scanMu.Unlock()
		out := map[string]ModuleInfo{}
		for _, m := range scanModules(root) {
			out[m.ID] = m
		}
		return out
	}
	tick := func() { time.Sleep(15 * time.Millisecond) } // (a modification time that differs)
	if m := look()["tablor"]; m.Version != "1.0.0" || m.Loadable {
		t.Fatalf("first look: %+v", m)
	}
	if m := look()["tablor"]; m.Version != "1.0.0" {
		t.Fatalf("remembered: %+v", m)
	}
	tick()
	write(filepath.Join(dir, "module.json"), `{"id":"tablor","name":"Tablor","version":"1.1.0"}`)
	if m := look()["tablor"]; m.Version != "1.1.0" {
		t.Fatalf("a new version in module.json was not seen: %+v", m)
	}
	tick()
	write(filepath.Join(dir, "dsp.so"), "x")
	if m := look()["tablor"]; !m.Loadable {
		t.Fatalf("a dsp.so added beside it was not seen: %+v", m)
	}
	other := filepath.Join(root, "audio_fx", "freeverb")
	os.MkdirAll(other, 0o755) //nolint:errcheck
	write(filepath.Join(other, "module.json"), `{"id":"freeverb","name":"Freeverb"}`)
	if _, ok := look()["freeverb"]; !ok {
		t.Fatal("a module added was not seen")
	}
	os.RemoveAll(other) //nolint:errcheck
	if _, ok := look()["freeverb"]; ok {
		t.Fatal("a module removed is still listed")
	}
	// the asset block: remembered, and read again when module.json changes
	tick()
	write(filepath.Join(dir, "module.json"), `{"id":"tablor","assets":{"path":"roms","files":[{"filename":"a.bin","required":true}]}}`)
	if s := assetSpecs(dir); len(s) != 1 || s[0].Path != "roms" {
		t.Fatalf("assets: %+v", s)
	}
	tick()
	write(filepath.Join(dir, "module.json"), `{"id":"tablor"}`)
	if s := assetSpecs(dir); len(s) != 0 {
		t.Fatalf("assets taken out of module.json are still read: %+v", s)
	}
}
