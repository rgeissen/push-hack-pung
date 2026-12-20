package main

import (
	"testing"
	"time"
)

// Two scans of the library at once (the network's loop, a page's browse): the one that began first and ended last
// must not put back what the library was before the files the other one saw.
func TestAnOlderLibraryScanNeverReplacesANewerOne(t *testing.T) {
	n := &network{}
	t0 := time.Now()
	newer := &netLibIndex{At: t0.Add(time.Second), Count: map[string]int{"preset": 3}}
	older := &netLibIndex{At: t0, Count: map[string]int{"preset": 1}}
	n.keepLib(newer)
	n.keepLib(older) // (it began first and ended last)
	if n.lib != newer {
		t.Fatalf("an older scan replaced a newer one: %d presets kept, want 3", n.lib.Count["preset"])
	}
	later := &netLibIndex{At: t0.Add(2 * time.Second), Count: map[string]int{"preset": 4}}
	n.keepLib(later)
	if n.lib != later {
		t.Fatal("a newer scan was not kept")
	}
}
