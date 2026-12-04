//go:build windows

package main

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// The Run entry is written with syscall.EscapeArg and read back with
// splitCommandLine: whatever the folders are called, the same arguments.
func TestTheRunEntrySaysWhatItWasGiven(t *testing.T) {
	for _, args := range [][]string{
		{`C:\Users\a b\AppData\Local\Pung\app\pung.exe`, "-data", `C:\Users\a b\Pung data\`, "-log", `C:\x\pung.log`},
		{`C:\p\pung.exe`, "-modules", `C:\with "quotes"\and\back\slashes\`, "-presets", ""},
		{`C:\p\pung.exe`},
	} {
		if got := splitCommandLine(joinCommandLine(args)); !reflect.DeepEqual(got, args) {
			t.Errorf("%q came back as %q", args, got)
		}
	}
	exe, data := entryPlaces([]string{`C:\p\pung.exe`, "-log", "x", "-data", `D:\mine`})
	if exe != `C:\p\pung.exe` || data != `D:\mine` {
		t.Errorf("places: %q %q", exe, data)
	}
	if _, data := entryPlaces([]string{`C:\p\pung.exe`}); data != defaultDataDir() {
		t.Errorf("no -data: %q", data)
	}
}

// A stop asked of one data folder's Pung reaches it, and not another's; a
// request left from before is not one for a Pung that starts afterwards.
func TestAStopReachesTheFoldersPungAlone(t *testing.T) {
	a, b := filepath.Join(t.TempDir(), "a"), filepath.Join(t.TempDir(), "b")
	ca, cb := stopRequests(a, true), stopRequests(b, true)
	askStop(a)
	select {
	case <-ca:
	case <-time.After(2 * time.Second):
		t.Fatal("the stop did not arrive")
	}
	select {
	case <-cb:
		t.Fatal("another folder's Pung was stopped")
	case <-time.After(200 * time.Millisecond):
	}
	if stopEventName(a) != stopEventName(filepath.Join(a, ".")) || stopEventName(a) == stopEventName(b) {
		t.Error("one folder, one name; two folders, two")
	}
	select {
	case <-stopRequests(a, true):
		t.Fatal("a new Pung took an old request for its own")
	case <-time.After(200 * time.Millisecond):
	}
}
