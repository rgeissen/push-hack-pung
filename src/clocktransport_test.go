package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A module inside a chain is told Live's transport (Pung's patch to the chain
// host, chain-host-tells-a-module-its-hosts-transport.patch). Live sends a
// plugin no MIDI clock, and the chain host answered a module's clock question
// from MIDI clock alone, so every module in Pung was told "unavailable"
// whatever Live did, and TinySID, which plays only while the transport runs,
// never played (2026-12-02). The built-in arpeggiator in clock sync says what
// it was told through its "error" key. In a child process: the chain host is
// started once per process (engineInit).
func TestAModuleInAChainHearsItsHostsTransport(t *testing.T) {
	dir := os.Getenv("PUNG_TEST_MODULES")
	if dir == "" {
		dir, _ = filepath.Abs(filepath.Join("..", "build", "modules"))
	}
	if os.Getenv("PUNG_CLOCK_CHILD") != "" {
		clockChild(t, dir)
		return
	}
	for _, f := range []string{"chain/dsp.so", "midi_fx/arp/dsp.so"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Skipf("no chain host and arpeggiator in %s (make modules)", dir)
		}
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestAModuleInAChainHearsItsHostsTransport$", "-test.v")
	cmd.Env = append(os.Environ(), "PUNG_CLOCK_CHILD=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

func clockChild(t *testing.T, dir string) {
	if err := engineInit(filepath.Join(dir, "chain")); err != nil {
		t.Fatalf("the chain host: %v", err)
	}
	if err := cSlotCreate(0); err != nil {
		t.Fatal(err)
	}
	cSet(0, "midi_fx1:module", "arp")
	cSet(0, "midi_fx1:sync", "clock")
	if v, _ := cGet(0, "midi_fx1:sync"); v != "clock" {
		t.Fatalf("the arpeggiator is not in clock sync: %q", v)
	}
	told := func() string { v, _ := cGet(0, "midi_fx1:error"); return v }

	setClock(2, 4.0) // Live plays
	if w := told(); w != "" {
		t.Fatalf("Live plays, and the module in the chain is told %q (the chain host answers from MIDI clock alone: build it with Pung's patch, make modules)", w)
	}
	setClock(1, -1) // Live stops
	if w := told(); w != "Clock out enabled, transport stopped" {
		t.Fatalf("Live stopped, and the module is told %q", w)
	}
	setClock(0, -1) // a host that does not know: the chain host's own rules, as before
	if w := told(); w == "" {
		t.Fatal("a host that does not know its transport is taken for a running one")
	}
}
