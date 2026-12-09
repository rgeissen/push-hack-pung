package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A Pung that ended while it made a device (a module that crashes as it loads or takes its state) is known at the next
// start, and counts against that module as a hang: twice, and the module is left out for a while, so the rest of the
// Set plays instead of Pung ending again and again (the review of 2026-12-09).
func TestAModuleThatCrashesWhileMadeIsLeftOut(t *testing.T) {
	data := t.TempDir()
	life := func() *Host { return &Host{dataDir: data, hangs: loadHangLog(data)} }
	h := life()
	h.makingStart("crashy")
	h.makingStart("fine")
	h.makingDone("fine")
	if _, err := os.Stat(filepath.Join(data, makingFile)); err != nil {
		t.Fatal("nothing marked while made")
	}
	// it ends here; the next Pung starts
	h = life()
	h.countCrashWhileMaking()
	if _, out := h.hangs.leftOut("crashy", time.Now()); out {
		t.Fatal("left out after one crash")
	}
	h.makingStart("crashy") // (made again, and it ends again)
	h = life()
	h.countCrashWhileMaking()
	if _, out := h.hangs.leftOut("crashy", time.Now()); !out {
		t.Fatal("not left out after crashing twice")
	}
	if _, out := h.hangs.leftOut("fine", time.Now()); out {
		t.Fatal("a module that was made whole counted")
	}
	if _, err := os.Stat(filepath.Join(data, makingFile)); !os.IsNotExist(err) {
		t.Fatal("the marks stayed after being counted")
	}
}

// A running Live is the same one when the Pung before named it without the boot's id (an update of Pung under a
// running Live keeps the states), and another one after a reboot that happens to repeat its pid and start (2026-12-09).
func TestTheSameLiveAcrossTheBootsId(t *testing.T) {
	if !sameLive("1234@5678", "1234@5678@boot-a") || !sameLive("1234@5678@boot-a", "1234@5678@boot-a") {
		t.Fatal("the same Live was not known")
	}
	if sameLive("1234@5678@boot-a", "1234@5678@boot-b") || sameLive("1234@5678", "1234@9999@boot-a") {
		t.Fatal("another Live was taken for this one")
	}
}
