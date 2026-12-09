package main

import (
	"testing"
	"time"
)

// An emulator that takes more than a second to start says so on the Push's screen, with its time (view.go, starting);
// one that plays at once (OsTIrus warm, seen on the owner's Push 2026-12-09) never shows it.
func TestAnEmulatorStartingIsSaid(t *testing.T) {
	st := "Booting the Virus TI"
	statusOf = func(*device) string { return st }
	t.Cleanup(func() { statusOf = moduleStatus })
	u, d := &surface{}, &device{}
	if what, _ := u.starting(d); what != "" {
		t.Fatal("said at once: a start under a second is not shown")
	}
	u.bootSince = time.Now().Add(-1500 * time.Millisecond)
	u.bootRead = time.Time{}
	if what, since := u.starting(d); what != "Booting the Virus TI" || since < time.Second {
		t.Fatalf("after a second and a half: %q %v", what, since)
	}
	st = "Ready"
	u.bootRead = time.Time{}
	if what, _ := u.starting(d); what != "" {
		t.Fatalf("still said once it plays: %q", what)
	}
}
