package main

// manycontrols_test.go: a module may have more than 256 controls, against the chain host that is
// built (scripts/patches/chain-host-up-to-1536-controls.patch)

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAModuleMayHaveMoreThan256Controls(t *testing.T) {
	dir := os.Getenv("PUNG_TEST_MODULES")
	if dir == "" {
		dir, _ = filepath.Abs(filepath.Join("..", "build", "modules"))
	}
	if child := os.Getenv("PUNG_MANYCONTROLS_CHILD"); child != "" {
		manyControlsChild(t, child)
		return
	}
	for _, f := range []string{"chain/dsp.so", "sound_generators/midi-sink/dsp.so"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Skipf("no chain host and built-in modules in %s (make modules)", dir)
		}
	}
	// (in a process of its own: chainload_test.go says why)
	cmd := exec.Command(os.Args[0], "-test.run=^TestAModuleMayHaveMoreThan256Controls$", "-test.v")
	cmd.Env = append(os.Environ(), "PUNG_MANYCONTROLS_CHILD="+dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("a module of 1500 controls (%v)\n%s", err, out[max(0, len(out)-1200):])
	}
}

func manyControlsChild(t *testing.T, from string) {
	// the built chain host, and a module whose module.json declares 1500 controls
	dir := t.TempDir()
	copyTo := func(src, dst string) {
		b, err := os.ReadFile(filepath.Join(from, src))
		if err == nil {
			os.MkdirAll(filepath.Dir(filepath.Join(dir, dst)), 0o755)
			err = os.WriteFile(filepath.Join(dir, dst), b, 0o755)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	copyTo("chain/dsp.so", "chain/dsp.so")
	copyTo("chain/module.json", "chain/module.json")
	copyTo("sound_generators/midi-sink/dsp.so", "sound_generators/many/dsp.so")
	var ps []map[string]any
	for i := 0; i < 1500; i++ {
		ps = append(ps, map[string]any{"key": fmt.Sprintf("%x", i), "name": "a", "type": "int"})
	}
	m, _ := json.Marshal(map[string]any{"id": "many", "name": "Many", "version": "1.0.0", "dsp": "dsp.so", "api_version": 1,
		"capabilities": map[string]any{"chainable": true, "audio_out": true, "component_type": "sound_generator", "chain_params": ps}})
	if err := os.WriteFile(filepath.Join(dir, "sound_generators/many/module.json"), m, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := engineInit(filepath.Join(dir, "chain")); err != nil {
		t.Fatalf("the chain host: %v", err)
	}
	if err := cSlotCreate(0); err != nil {
		t.Fatal(err)
	}
	defer cSlotDestroy(0)
	cSet(0, "synth:module", "many")
	got, _ := chainGet(0, "synth:chain_params")
	if n := strings.Count(got, `"key"`); n != 1500 {
		t.Fatalf("the chain host knows %d of the module's 1500 controls. Build it with Pung's patches (make modules).", n)
	}
}
