package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// The contract is on unless a Pung is told otherwise.
func TestContractIsOnByDefault(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PUNG_SET_CONTRACT", "")
	if !contractOn(dir) {
		t.Error("off without a word")
	}
	os.WriteFile(filepath.Join(dir, "no-set-contract"), nil, 0o644)
	if contractOn(dir) {
		t.Error("on beside a no-set-contract file")
	}
	t.Setenv("PUNG_SET_CONTRACT", "1")
	if !contractOn(dir) {
		t.Error("the environment's 1 does not win over the file")
	}
	t.Setenv("PUNG_SET_CONTRACT", "0")
	if contractOn(t.TempDir()) {
		t.Error("on with PUNG_SET_CONTRACT=0")
	}
}

// A Live that runs on with only the devices from before is not offered the
// contract's; one that knows them, one about to restart, or none at all is.
func TestContractWaitsForALiveThatDoesNotKnowIt(t *testing.T) {
	old := testSClass("0123456789abcdef0123456789abcdef", "synth:cutoff")
	old.module, old.Kind = "dexed", livedevice.Instrument
	built := []*sclass{old}
	before := []*livedevice.Class{{UID: old.UID}}
	both := append([]*livedevice.Class{{UID: livedevice.ClassUID(contractNamespace, old.Kind, old.module)}}, before...)
	for _, c := range []struct {
		name          string
		live          []*livedevice.Class
		runs, restart bool
		want          bool
	}{
		{"Live runs with the devices from before", before, true, false, true},
		{"Live knows the contract's", both, true, false, false},
		{"Live is about to restart", before, true, true, false},
		{"no Live runs", before, false, false, false},
		{"what Live has is not known", nil, true, false, false},
		{"Live has no Pung device at all (a new installation)", []*livedevice.Class{}, true, false, false},
	} {
		if got := contractWaits(built, c.live, c.runs, c.restart); got != c.want {
			t.Errorf("%s: waits %v, want %v", c.name, got, c.want)
		}
	}
	// while it waits, the contract's device has no browser entry and the one from before has
	ahead := testSClass("fedcba9876543210fedcba9876543210", "synth:cutoff")
	ahead.ahead = true
	if got := offered([]*sclass{old, ahead}); len(got) != 1 || got[0] != old {
		t.Errorf("offered while waiting: %d devices", len(got))
	}
}

func oldHost(t *testing.T) (*Host, string, []*livedevice.Class) {
	t.Helper()
	dir := t.TempDir()
	mk := func(uid, name string) *livedevice.Class {
		return &livedevice.Class{UID: uid, Name: name, Kind: livedevice.Instrument,
			Params: []livedevice.Param{{Key: "synth:cutoff", Name: "Cutoff"}}}
	}
	classes := []*livedevice.Class{
		mk("11111111111111111111111111111111", "Dexed"),
		mk("22222222222222222222222222222222", "Dexed (old)"),
		mk("33333333333333333333333333333333", "Braids"),
		mk("44444444444444444444444444444444", "Braids (old)"),
		mk("55555555555555555555555555555555", "Gone Synth"), // a removed module's: stays
	}
	file := filepath.Join(dir, "classes.json")
	if _, err := livedevice.WriteClasses(file, "", classes); err != nil {
		t.Fatal(err)
	}
	writeClassList(filepath.Join(dir, "classes-known.json"), classes)
	h := &Host{dataDir: dir}
	h.contractSet(false, map[string]bool{classes[1].UID: true, classes[3].UID: true})
	h.contractReady(file, "")
	return h, file, classes
}

func uids(t *testing.T, file string) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var f livedevice.ClassFile
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, c := range f.Classes {
		out[c.UID] = c.Name
	}
	return out
}

// The devices from before leave the class file and the known classes, are
// kept aside as they were, and come back the same.
func TestOldDevicesGoAndComeBack(t *testing.T) {
	h, file, classes := oldHost(t)
	stub := liveAnswers
	liveAnswers = func() (bool, bool) { return true, true }
	defer func() { liveAnswers = stub }()

	if st := h.contractStatus(); st["old"] != 2 || st["old_gone"] != 0 {
		t.Fatalf("before: %v", st)
	}
	n, why, err := h.removeOld()
	if err != nil || n != 2 {
		t.Fatalf("removed %d (%s, %v)", n, why, err)
	}
	got := uids(t, file)
	if len(got) != 3 || got[classes[1].UID] != "" || got[classes[3].UID] != "" || got[classes[4].UID] == "" {
		t.Errorf("the class file after: %v", got)
	}
	if k := knownClasses(h.dataDir); len(k) != 3 {
		t.Errorf("%d known classes after, want 3", len(k))
	}
	if st := h.contractStatus(); st["old"] != 0 || st["old_gone"] != 2 {
		t.Errorf("after: %v", st)
	}
	// a second time: nothing left to remove, nothing lost
	if n, _, err := h.removeOld(); err != nil || n != 0 || len(oldAside(h.dataDir)) != 2 {
		t.Errorf("a second removal: %d, %v, %d aside", n, err, len(oldAside(h.dataDir)))
	}

	n, err = h.restoreOld()
	if err != nil || n != 2 {
		t.Fatalf("brought back %d (%v)", n, err)
	}
	got = uids(t, file)
	if len(got) != 5 || got[classes[1].UID] != "Dexed (old)" || got[classes[3].UID] != "Braids (old)" {
		t.Errorf("the class file with them back: %v", got)
	}
	if k := knownClasses(h.dataDir); len(k) != 5 {
		t.Errorf("%d known classes with them back, want 5", len(k))
	}
	if st := h.contractStatus(); st["old"] != 2 || st["old_gone"] != 0 {
		t.Errorf("back: %v", st)
	}
	if exists(filepath.Join(h.dataDir, oldAsideFile)) {
		t.Error("the file of removed classes is still there")
	}
}

// They stay while a session may hold one: Live's recovery crashes on a
// device whose class is gone.
func TestOldDevicesStayWhileASessionMayHoldOne(t *testing.T) {
	stub := liveAnswers
	defer func() { liveAnswers = stub }()
	liveAnswers = func() (bool, bool) { return true, true }
	refused := func(name string, h *Host, file string) {
		t.Helper()
		if n, why, err := h.removeOld(); err != errOldRefused || n != 0 || why == "" {
			t.Errorf("%s: removed %d (%q, %v)", name, n, why, err)
		}
		if len(uids(t, file)) != 5 || len(knownClasses(h.dataDir)) != 5 {
			t.Errorf("%s: something was removed all the same", name)
		}
	}

	h, file, _ := oldHost(t)
	kept := testSClass("22222222222222222222222222222222", "synth:cutoff")
	kept.legacy = true
	h.prov = &provider{h: h, devs: map[int]*device{3: {c: kept}}}
	refused("an old device is open", h, file)

	h, file, _ = oldHost(t)
	h.oldMade() // one was made, and closed again: it may be in the session's history
	refused("an old device was made since Pung started", h, file)

	h, file, _ = oldHost(t)
	liveAnswers = func() (bool, bool) { return true, false }
	refused("Live does not answer", h, file)

	h, file, _ = oldHost(t)
	h.contractSet(true, h.contract.old)
	h.countOld()
	liveAnswers = func() (bool, bool) { return true, true }
	refused("the contract's devices are not Live's yet", h, file)
	if st := h.contractStatus(); st["old"] != 0 {
		t.Errorf("old devices offered for removal while the contract waits: %v", st)
	}
}
