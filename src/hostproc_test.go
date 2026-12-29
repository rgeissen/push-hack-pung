package main

import (
	"os"
	"testing"
	"time"
)

// What Pung files of a device is for a device in the same program, whichever that is: Live or not, several at once. A program
// started again, or gone, gets nothing; what a Pung before this one filed is Live's, as it was.
func TestStatesAreKeptForEveryHost(t *testing.T) {
	defer func(f func(int) (string, bool)) { procStarted = f }(procStarted)
	runs := map[int]string{100: "5", 200: "6", 300: "7"} // pid -> when it started
	procStarted = func(pid int) (string, bool) { at, ok := runs[pid]; return at, ok }
	reaper, bitwig, live := hostIdentity(100), hostIdentity(200), hostIdentity(300)
	if reaper != "100@5" || !hostRuns(reaper) || hostRuns("100@4") || hostRuns("") || hostRuns("400@1") {
		t.Fatalf("a process by its name: %q", reaper)
	}
	dir, now := t.TempDir(), time.Now()
	held := "the project's"
	e := func(host, state string) keptEntry {
		return keptEntry{Key: stateKey(held), Module: "zz", Host: host, State: state}
	}
	file := func(live string, l ...keptEntry) {
		t.Helper()
		if err := writeKeptStates(dir, live, l); err != nil {
			t.Fatal(err)
		}
	}
	// no Live at all: two programs, a device of one module with one project's state in each
	file("", e(reaper, "in REAPER"), e(bitwig, "in Bitwig"), e("", "nobody's"))
	k := loadKeptStates(dir, "", now)
	if k.contested(held, "zz", reaper, now) {
		t.Error("two programs' devices are taken for one another's")
	}
	if st, ok := k.takeNearest(held, "zz", bitwig, now, nil); !ok || st != "in Bitwig" {
		t.Errorf("the device in Bitwig got %q %v", st, ok)
	}
	if st, ok := k.takeNearest(held, "zz", bitwig, now, nil); ok {
		t.Errorf("a second device in Bitwig got %q", st)
	}
	if left := k.untaken(""); len(left) != 1 || left[0].State != "in REAPER" {
		t.Errorf("filed again at the next stop: %v", left)
	}
	// REAPER started again: its project's state is the truth
	runs[100] = "50"
	k = loadKeptStates(dir, "", now)
	if st, ok := k.takeNearest(held, "zz", hostIdentity(100), now, nil); ok {
		t.Errorf("a REAPER started again got %q", st)
	}
	// Live beside another program, and Live started again
	file(live, e(live, "in Live"), e(bitwig, "in Bitwig"))
	runs[300] = "70"
	k = loadKeptStates(dir, hostIdentity(300), now)
	if st, ok := k.takeNearest(held, "zz", hostIdentity(300), now, nil); ok {
		t.Errorf("a Live started again got %q", st)
	}
	if st, _ := k.takeNearest(held, "zz", bitwig, now, nil); st != "in Bitwig" {
		t.Errorf("Bitwig's went with Live: %q", st)
	}
	// a Pung from before: no program in the entry, Live's by the file
	runs[300] = "7"
	file(live, e("", "from before"))
	k = loadKeptStates(dir, live, now)
	if st, _ := k.takeNearest(held, "zz", live, now, nil); st != "from before" {
		t.Errorf("what an older Pung filed for Live: %q", st)
	}
	if k = loadKeptStates(dir, "300@8", now); len(k.entries) != 0 {
		t.Error("what an older Pung filed went to another Live")
	}
	// nothing to file: no file left lying
	file("", e("", "nobody's"))
	if _, err := os.Stat(dir + "/" + keptStatesFile); err == nil {
		t.Error("a file of nobody's states")
	}
}

// This very process is named, and found running.
func TestAProcessIsKnownByItsStart(t *testing.T) {
	id := hostIdentity(os.Getpid())
	if id == "" || !hostRuns(id) || hostRuns(id+"1") {
		t.Errorf("this process: %q", id)
	}
	d := &device{}
	d.SetHost(os.Getpid())
	if d.hostID() != id {
		t.Errorf("a device in it: %q", d.hostID())
	}
	if d.SetHost(0); d.hostID() != "" {
		t.Errorf("no process: %q", d.hostID())
	}
}
