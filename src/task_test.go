package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Live is held by one task at a time (task.go): another is answered with what holds it and how long that usually
// takes; the task's own end lets it go; a hold past its limit is let go by itself; an Apply's hold is written down and
// taken up by the Pung that starts after it, and only where that Apply goes on (the review of 2026-12-09).
func TestLiveIsHeldByOneTaskAtATime(t *testing.T) {
	liveHold = liveHolder{path: filepath.Join(t.TempDir(), liveTaskFile)}
	t.Cleanup(func() { liveHold = liveHolder{} })
	release, holder := holdLive("stack", "Bringing “House” into Live", 30*time.Second, time.Minute, false)
	if holder != nil || release == nil {
		t.Fatal("Live was not free")
	}
	if _, h2 := holdLive("apply", "Restarting Pung and Live", 45*time.Second, 10*time.Minute, true); h2 == nil || h2.Kind != "stack" {
		t.Fatal("an Apply went beside a stack being brought in")
	} else if w := h2.waitsFor(); !strings.HasPrefix(w, "Waits for Bringing “House” into Live, about ") {
		t.Fatalf("it says %q", w)
	}
	release()
	release() // (once: later calls do nothing)
	if liveHeld() != nil {
		t.Fatal("the stack's end did not let Live go")
	}
	// an Apply: written down, taken up by the next Pung where the Apply goes on there, dropped where it does not
	if _, h := holdLive("apply", "Restarting Pung and Live", 45*time.Second, 10*time.Minute, true); h != nil {
		t.Fatal(h.Name)
	}
	dir := filepath.Dir(liveHold.path)
	loadLiveHold(dir, true)
	if c := liveHeld(); c == nil || c.Kind != "apply" {
		t.Fatal("the Pung that starts did not take up the Apply's hold")
	}
	loadLiveHold(dir, false)
	if _, err := os.Stat(filepath.Join(dir, liveTaskFile)); err == nil {
		t.Fatal("a hold whose Apply does not go on stayed written")
	}
	// a hold past its limit (a crash in its middle) is let go by itself
	liveHold = liveHolder{path: filepath.Join(t.TempDir(), liveTaskFile)}
	holdLive("vst3", "Turning on VST3 scanning", time.Second, time.Millisecond, false) //nolint:errcheck
	time.Sleep(5 * time.Millisecond)
	if _, h := holdLive("move-set", "Bringing Set 2 into Live", 30*time.Second, time.Minute, false); h != nil {
		t.Fatalf("a hold past its limit kept Live: %s", h.Name)
	}
}

// The board (GET /api/tasks) says every task in the same words for every page (docs/WAITING.md): what holds Live with
// its steps, the step it is on and its outcome after; the instruments' jobs as one band with n of N and the one now;
// the network's takes each inline.
func TestTheBoardSaysEveryTask(t *testing.T) {
	liveHold = liveHolder{path: filepath.Join(t.TempDir(), liveTaskFile)}
	t.Cleanup(func() { liveHold = liveHolder{} })
	h := &Host{}
	if b := h.board(); b == nil || len(b) != 0 {
		t.Fatal("a board with nothing running says something")
	}
	if _, holder := holdLive("os-update", "Getting the Push ready for an update", 60*time.Second, 8*time.Minute, false); holder != nil {
		t.Fatal("Live was not free")
	}
	stepLive("os-update", 1)
	b := h.board()
	if len(b) != 1 || b[0].Class != "hold" || b[0].Holds != "live" || b[0].State != "running" || b[0].Step != "Restarting the Push's software" || len(b[0].Steps) != 3 {
		t.Fatalf("a hold: %+v", b)
	}
	endLive("os-update", "Live did not come back in time", true)
	if b = h.board(); len(b) != 1 || b[0].State != "failed" || b[0].Result != "Live did not come back in time" || b[0].Ended == "" {
		t.Fatalf("its outcome: %+v", b)
	}
	// the instruments: three in one Update all, one done, one running, one queued
	liveHold = liveHolder{}
	now := time.Now()
	mm := &modMgr{cat: &catalogDoc{Modules: []catalogEntry{{ID: "a", Name: "Vivace"}, {ID: "b", Name: "Braids"}, {ID: "c", Name: "Dexed"}}},
		jobs: map[string]*modJob{
			"a": {ID: "a", Action: "update", State: "done", Started: now.Add(-20 * time.Second), Ended: now.Add(-5 * time.Second)},
			"b": {ID: "b", Action: "update", State: "downloading", Started: now.Add(-20 * time.Second)},
			"c": {ID: "c", Action: "update", State: "queued", Started: now.Add(-20 * time.Second)},
		}}
	h.mods = mm
	b = h.board()
	if len(b) != 1 || b[0].Name != "Updating 3 instruments" || b[0].Class != "band" || b[0].N != 1 || b[0].Of != 3 || b[0].Step != "Now Braids" {
		t.Fatalf("the instruments: %+v", b)
	}
	mm.jobs["b"].State, mm.jobs["b"].Ended = "done", now
	mm.jobs["c"].State, mm.jobs["c"].Err, mm.jobs["c"].Ended = "failed", "the download stopped", now
	if b = h.board(); len(b) != 1 || b[0].State != "failed" || b[0].Result != "Dexed: the download stopped" || b[0].Ended == "" {
		t.Fatalf("their outcome: %+v", b)
	}
	for _, j := range mm.jobs {
		j.Ended = now.Add(-time.Minute)
	}
	if b = h.board(); len(b) != 0 {
		t.Fatalf("an outcome stays on the board for good: %+v", b)
	}
}
