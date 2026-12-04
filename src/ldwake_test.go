package main

import (
	"bufio"
	"bytes"
	"os"
	"strings"
	"testing"
)

// src/ldwake_win.h is core's Windows wake header byte for byte (as
// livedevice_ipc.h is core's: TestIPCHeaderIsCores): the plugin in Live and
// rtloop.c must name and wait on the same events. Core's copy comes with its
// Windows port (windows/patches/core-windows.patch, a new file there), so it
// is read out of the patch, on every system and before any build.
func TestWakeHeaderIsCores(t *testing.T) {
	f, err := os.Open("../windows/patches/core-windows.patch")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var core bytes.Buffer
	in, found := false, false
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		l := sc.Text()
		switch {
		case strings.HasPrefix(l, "+++ b/core/livedevice/vst3/source/ldwake_win.h"):
			in, found = true, true
		case in && strings.HasPrefix(l, "diff "):
			in = false
		case in && strings.HasPrefix(l, "+"):
			core.WriteString(l[1:] + "\n")
		case in && strings.HasPrefix(l, `\ No newline`):
			core.Truncate(core.Len() - 1)
		}
	}
	if !found {
		t.Fatal("core's Windows port no longer brings ldwake_win.h")
	}
	mine, err := os.ReadFile("ldwake_win.h")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(core.Bytes(), mine) {
		t.Fatal("src/ldwake_win.h differs from core's: copy it again from build/windows/core (and check rtloop.c against the change)")
	}
}
