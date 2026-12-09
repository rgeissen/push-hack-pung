package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// emuPermitProbe: a program over the emulators' own header (emu_permit.h): it
// takes places as an instance does, and asks a second process for one.
const emuPermitProbe = `
#include "emu_permit.h"
#include <string>
int main(int argc, char **argv) {
    const char *base = argv[1], *tmp = argv[2];
    epermit::Places t;
    if (argc > 3) { // the other process: one place, or none
        printf("%d", epermit::take(t, base, tmp));
        return 0;
    }
    const int n = epermit::allowed();
    printf("allowed %d;", n);
    int got[32];
    for (int i = 0; i < n + 1; i++) got[i] = epermit::take(t, base, tmp);
    printf(" took");
    for (int i = 0; i < n + 1; i++) printf(" %d", got[i]);
    std::string other = std::string("\"") + argv[0] + "\" \"" + base + "\" \"" + tmp + "\" other";
#ifdef _WIN32
    other = "\"" + other + "\""; // (cmd.exe takes the outer quotes off a command that begins with one)
#endif
    printf("; another process: ");
    fflush(stdout);
    if (system(other.c_str()) != 0) return 2;
    epermit::give(t, got[n - 1]);
    printf("; after one is given back: ");
    fflush(stdout);
    if (system(other.c_str()) != 0) return 2;
    printf("; and here again: %d", epermit::take(t, base, tmp));
    char w[200];
    epermit::waiting(w, sizeof w, "Vavra");
    printf("; says: %s\n", w);
    return 0;
}
`

// How many of one emulator run at once is its Pung's to say (deployment.go,
// PUNG_EMULATORS_EACH), and the module keeps to it by itself, between the
// instances of one process and between processes (Pung and a probe): one
// where nothing is said (a Pung from before this) and on a Push, several on a
// computer. The four modules have the same header.
func TestAnEmulatorTakesAsManyPlacesAsItsPungSays(t *testing.T) {
	cxx, err := exec.LookPath("c++")
	if err != nil {
		if cxx, err = exec.LookPath("g++"); err != nil {
			t.Skip("no C++ compiler here")
		}
	}
	exe := ""
	if onWindows {
		// a PC's emulators are built with Pung's layer for Windows in front of them (windows/compat: fcntl's locks,
		// O_CLOEXEC, open's paths), by the compilers windows/build-pack.py makes; the header is held as they build it
		w, _ := filepath.Abs(filepath.Join("..", "build", "windows", "pack", "bin", "c++.exe"))
		if _, err := os.Stat(w); err != nil {
			t.Skip("the PC's compilers with Pung's layer for Windows are made by windows/build-pack.py")
		}
		cxx, exe = w, ".exe"
	}
	first, err := os.ReadFile(filepath.Join("..", "native", "nodalred", "dsp", "emu_permit.h"))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{"ostirus", "vavra", "xenia"} {
		if b, err := os.ReadFile(filepath.Join("..", "native", m, "dsp", "emu_permit.h")); err != nil || !bytes.Equal(b, first) {
			t.Errorf("%s: its emu_permit.h is not Nodal Red's (edit one, copy)", m)
		}
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "probe.cpp")
	if err := os.WriteFile(src, []byte(emuPermitProbe), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "probe"+exe)
	inc, _ := filepath.Abs(filepath.Join("..", "native", "nodalred", "dsp"))
	if out, err := exec.Command(cxx, "-std=c++17", "-I", inc, "-o", bin, src, "-lpthread").CombinedOutput(); err != nil {
		t.Fatalf("the header does not compile: %v\n%s", err, out)
	}
	run := func(each string) string {
		cmd := exec.Command(bin, filepath.Join(dir, "lock-"+each), filepath.Join(dir, "lock-tmp-"+each))
		cmd.Env = append(os.Environ(), emulatorsEachEnv+"="+each)
		if each == "" {
			cmd.Env = os.Environ()
			for i, e := range cmd.Env {
				if strings.HasPrefix(e, emulatorsEachEnv+"=") {
					cmd.Env[i] = "PUNG_NOT_SAID=1"
				}
			}
		}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%q: %v\n%s", each, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	for each, want := range map[string]string{
		"":   "allowed 1; took 0 -1; another process: -1; after one is given back: 0; and here again: 0; says: Waiting: another Vavra is running, and one is all this Pung runs at once",
		"1":  "allowed 1; took 0 -1; another process: -1; after one is given back: 0; and here again: 0; says: Waiting: another Vavra is running, and one is all this Pung runs at once",
		"3":  "allowed 3; took 0 1 2 -1; another process: -1; after one is given back: 2; and here again: 2; says: Waiting: 3 of Vavra are running, as many as this Pung runs at once",
		"99": "allowed 16;",
	} {
		got := run(each)
		if each == "99" {
			if !strings.HasPrefix(got, want) {
				t.Errorf("each %q: %s", each, got)
			}
			continue
		}
		if got != want {
			t.Errorf("each %q:\n got  %s\n want %s", each, got, want)
		}
	}
}
