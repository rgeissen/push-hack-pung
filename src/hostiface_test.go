//go:build linux

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A module keeps the host interface it was last handed, in a global of its
// own, and calls through it (logging, for one) from every instance of
// itself. The chain host gave each chain instance an interface of its own
// and freed it with the instance; in Pung every device is a chain instance.
// Two devices of one module, the newer removed, then the older: its module
// called through freed memory. On a Mac that ended Pung (2026-11-28); on a
// Push it stayed silent, the freed block still holding the old pointers.
//
// Here with freed memory poisoned (MALLOC_PERTURB_), in a process of its
// own, against the chain host that is built (build/modules, or
// PUNG_TEST_MODULES): the one Pung ships must pass. The fix is a patch to
// Pung's build of the chain host (scripts/patches/chain-host-*.patch).
func TestHostInterfaceOutlivesItsDevice(t *testing.T) {
	dir := os.Getenv("PUNG_TEST_MODULES")
	if dir == "" {
		dir, _ = filepath.Abs(filepath.Join("..", "build", "modules"))
	}
	if child := os.Getenv("PUNG_HOSTIFACE_CHILD"); child != "" {
		hostIfaceChild(t, child)
		return
	}
	for _, f := range []string{"chain/dsp.so", "audio_fx/freeverb/freeverb.so", "midi_fx/arp/dsp.so"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Skipf("no chain host and built-in modules in %s (make modules)", dir)
		}
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestHostInterfaceOutlivesItsDevice$", "-test.v")
	cmd.Env = append(os.Environ(), "PUNG_HOSTIFACE_CHILD="+dir, "MALLOC_PERTURB_=165")
	out, err := cmd.CombinedOutput()
	if err != nil {
		tail := out
		if len(tail) > 1500 {
			tail = tail[len(tail)-1500:]
		}
		t.Fatalf("removing the older of two devices of one module ended the process (%v): the chain host in %s frees the host interface a module still holds. Build it with Pung's patch (make modules).\n%s", err, dir, tail)
	}
}

func hostIfaceChild(t *testing.T, dir string) {
	if err := engineInit(filepath.Join(dir, "chain")); err != nil {
		t.Fatalf("the chain host: %v", err)
	}
	for _, m := range []struct{ prefix, id string }{{"fx1", "freeverb"}, {"midi_fx1", "arp"}} {
		const older, newer = 0, 1
		if err := cSlotCreate(older); err != nil {
			t.Fatal(err)
		}
		cSet(older, m.prefix+":module", m.id)
		for i := 0; i < 3; i++ { // newer devices of the same module come and go beside it
			if err := cSlotCreate(newer); err != nil {
				t.Fatal(err)
			}
			cSet(newer, m.prefix+":module", m.id)
			cSlotDestroy(newer)
		}
		cSlotDestroy(older) // (its module logs that it goes: through the interface it was last handed)
	}
}
