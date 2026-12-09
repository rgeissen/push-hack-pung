package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// A new Pung is put in place on a Push by a script on the Push (placeScript), detached from the installer's session:
// the service stopped only then, the files copied, the unpacked folder gone, "ok"; a copy that fails starts the Pung
// that was there again and says "failed" (the review of 2026-12-09: a dropped session left a stopped Pung of two
// versions).
func TestANewPungIsPutInPlaceOrTheOldOnePlaysOn(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a Push's shell")
	}
	for _, fail := range []bool{false, true} {
		base := t.TempDir()
		dir, tmp, marker, log := filepath.Join(base, "pung"), filepath.Join(base, ".pung-new"), filepath.Join(base, ".placed"), filepath.Join(base, "service.log")
		service := filepath.Join(base, "service")
		os.WriteFile(service, []byte("#!/bin/sh\necho $1 >> "+log+"\n"), 0o755) //nolint:errcheck
		os.MkdirAll(dir, 0o755)                                                 //nolint:errcheck
		os.WriteFile(filepath.Join(dir, "pung"), []byte("old"), 0o755)          //nolint:errcheck
		os.WriteFile(filepath.Join(dir, "mine.txt"), []byte("kept"), 0o644)     //nolint:errcheck
		os.MkdirAll(filepath.Join(tmp, "pung"), 0o755)                          //nolint:errcheck
		os.WriteFile(filepath.Join(tmp, "pung", "pung"), []byte("new"), 0o755)  //nolint:errcheck
		if fail {
			os.Chmod(filepath.Join(dir, "pung"), 0o555) //nolint:errcheck // (the copy cannot write)
			os.Chmod(dir, 0o555)                        //nolint:errcheck
			defer os.Chmod(dir, 0o755)                  //nolint:errcheck
		}
		if out, err := exec.Command("sh", "-c", placeScript(dir, tmp, "true", marker, service)).CombinedOutput(); err != nil {
			t.Fatalf("the script: %v %s", err, out)
		}
		got, _ := os.ReadFile(marker)
		calls, _ := os.ReadFile(log)
		pung, _ := os.ReadFile(filepath.Join(dir, "pung"))
		if !fail {
			if strings.TrimSpace(string(got)) != "ok" || string(pung) != "new" || strings.TrimSpace(string(calls)) != "stop" {
				t.Fatalf("put in place: marker %q, pung %q, service %q", got, pung, calls)
			}
			if _, err := os.Stat(tmp); !os.IsNotExist(err) {
				t.Fatal("the unpacked folder stayed")
			}
			if b, _ := os.ReadFile(filepath.Join(dir, "mine.txt")); string(b) != "kept" {
				t.Fatal("what else was in the folder went")
			}
		} else if strings.TrimSpace(string(got)) != "failed" || string(pung) != "old" || strings.Fields(string(calls))[1] != "start" {
			t.Fatalf("a copy that failed: marker %q, pung %q, service %q", got, pung, calls)
		}
	}
}

// A Push Hack hack is put in place the same way (hackPlaceScript, the review of 2026-12-09): stopped only once its new
// files are beside their places, moved in, its start-up links made, started, the start's status in the marker; a file
// that cannot be moved in leaves the hack as it was, started again, "failed".
func TestAHackIsPutInPlaceOrStartedAgainAsItWas(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a Push's shell")
	}
	own := strings.TrimSpace(func() string { b, _ := exec.Command("id", "-u").Output(); return string(b) }()) + ":" +
		strings.TrimSpace(func() string { b, _ := exec.Command("id", "-g").Output(); return string(b) }())
	for _, fail := range []bool{false, true} {
		base := t.TempDir()
		etc, dir, log := filepath.Join(base, "etc"), filepath.Join(base, "hack"), filepath.Join(base, "service.log")
		os.MkdirAll(filepath.Join(etc, "init.d"), 0o755) //nolint:errcheck
		os.MkdirAll(filepath.Join(etc, "rc3.d"), 0o755)  //nolint:errcheck
		os.MkdirAll(dir, 0o755)                          //nolint:errcheck
		svc := "push-hack-x"
		os.WriteFile(filepath.Join(etc, "init.d", svc), []byte("#!/bin/sh\necho old $1 >> "+log+"\n"), 0o755)        //nolint:errcheck
		os.WriteFile(filepath.Join(etc, "init.d", svc+".new"), []byte("#!/bin/sh\necho new $1 >> "+log+"\n"), 0o644) //nolint:errcheck
		os.WriteFile(filepath.Join(dir, "x"), []byte("old"), 0o755)                                                  //nolint:errcheck
		os.WriteFile(filepath.Join(dir, "x.new"), []byte("new"), 0o644)                                              //nolint:errcheck
		if !fail {
			os.WriteFile(filepath.Join(dir, "hack.json.new"), []byte("{}"), 0o644) //nolint:errcheck
		}
		marker := filepath.Join(base, ".placed")
		if out, err := exec.Command("sh", "-c", hackPlaceScript(svc, dir, "x", own, own, marker, etc)).CombinedOutput(); err != nil {
			t.Fatalf("the script: %v %s", err, out)
		}
		got, _ := os.ReadFile(marker)
		calls, _ := os.ReadFile(log)
		if !fail {
			if strings.TrimSpace(string(got)) != "0" || strings.TrimSpace(string(calls)) != "old stop\nnew start" {
				t.Fatalf("put in place: marker %q, service %q", got, calls)
			}
			if b, _ := os.ReadFile(filepath.Join(dir, "x")); string(b) != "new" {
				t.Fatal("the program was not replaced")
			}
			if l, err := os.Readlink(filepath.Join(etc, "rc3.d", "S99"+svc)); err != nil || l != "/etc/init.d/"+svc {
				t.Fatalf("its start-up link: %q %v", l, err)
			}
		} else if strings.TrimSpace(string(got)) != "failed" || strings.TrimSpace(string(calls)) != "old stop\nold start" {
			t.Fatalf("a file that could not be moved in: marker %q, service %q", got, calls)
		}
	}
}
