package main

// chainload_test.go: a saved chain comes back whole, against the chain host
// Pung ships (scripts/patches/chain-host-*.patch).
//
// The fault this holds: an effect in a saved chain is named by its own
// "type", and the loader took the first "type" inside the element - which,
// for a module whose own state has a key of that name (the Chord Track's
// "type":"major"), was the state's. The module was never loaded and the
// chain came back without its effect, silently, in every host. Found through
// the Pung Rack on 2026-11-30, fixed in Pung's build of the chain host.
//
// It needs the chain host and the built-in modules: `make modules`.

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestASavedChainKeepsAnEffectWhoseStateNamesAType(t *testing.T) {
	dir := os.Getenv("PUNG_TEST_MODULES")
	if dir == "" {
		dir, _ = filepath.Abs(filepath.Join("..", "build", "modules"))
	}
	if child := os.Getenv("PUNG_CHAINLOAD_CHILD"); child != "" {
		chainLoadChild(t, child)
		return
	}
	for _, f := range []string{"chain/dsp.so", "midi_fx/arp/dsp.so", "audio_fx/freeverb/freeverb.so"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Skipf("no chain host and built-in modules in %s (make modules)", dir)
		}
	}
	// in a process of its own: the chain host is started once for a process,
	// and a test that starts it changes what every other test in the package
	// sees of the engine (TestOwnThreadServesBlocks counted its blocks
	// differently, 2026-11-30)
	cmd := exec.Command(os.Args[0], "-test.run=^TestASavedChainKeepsAnEffectWhoseStateNamesAType$", "-test.v")
	cmd.Env = append(os.Environ(), "PUNG_CHAINLOAD_CHILD="+dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		tail := out
		if len(tail) > 1200 {
			tail = tail[len(tail)-1200:]
		}
		t.Fatalf("a saved chain did not come back whole (%v)\n%s", err, tail)
	}
}

func chainLoadChild(t *testing.T, dir string) {
	if err := engineInit(filepath.Join(dir, "chain")); err != nil {
		t.Fatalf("the chain host: %v", err)
	}
	const slot = 0
	if err := cSlotCreate(slot); err != nil {
		t.Fatal(err)
	}
	defer cSlotDestroy(slot)

	// a chain as Pung saves one: each effect's own state first (a state's keys
	// are written in order, so "params" stands before "type"), and a state
	// that holds a key called "type" of its own
	chain := `{"custom_name":"Test","input":"both",` +
		`"midi_fx":[{"bypassed":0,"params":{"state":{"type":"major","voicing":"close"}},"type":"arp"}],` +
		`"audio_fx":[{"bypassed":0,"params":{"state":{"type":"hall","wet":0.3}},"type":"freeverb"}]}`
	f := filepath.Join(t.TempDir(), "chain.json")
	if err := os.WriteFile(f, []byte(chain), 0o644); err != nil {
		t.Fatal(err)
	}
	cSet(slot, "load_file", f)
	if e, ok := chainGet(slot, "load_error"); ok && e != "" {
		t.Fatalf("loading it: %s", e)
	}
	for _, c := range []struct{ key, want string }{
		{"midi_fx1_module", "arp"},
		{"fx1_module", "freeverb"},
	} {
		got, _ := chainGet(slot, c.key)
		if got != c.want {
			t.Fatalf("after loading the chain, %s is %q, not %q: the chain host read the module's "+
				"name out of its state. Build it with Pung's patches (make modules).", c.key, got, c.want)
		}
	}
}
