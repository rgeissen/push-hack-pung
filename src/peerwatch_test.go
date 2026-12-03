//go:build linux

package main

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// A file another program writes into a shared folder wakes the sync within
// seconds, not at the next minute's look: written, replaced, removed, and in
// a folder that appeared after the watching began.
func TestAFolderChangedByAnotherProgramWakesTheSync(t *testing.T) {
	old := watchSettle
	watchSettle = 200 * time.Millisecond
	defer func() { watchSettle = old }()
	root := t.TempDir()
	a := filepath.Join(root, "tablor")
	os.MkdirAll(a, 0o755) //nolint:errcheck
	var woke atomic.Int32
	dirs := func() []string {
		out := []string{root}
		ents, _ := os.ReadDir(root)
		for _, e := range ents {
			if e.IsDir() {
				out = append(out, filepath.Join(root, e.Name()))
			}
		}
		return out
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go watchDirs(ctx, dirs, func() { woke.Add(1) })
	time.Sleep(100 * time.Millisecond)
	expect := func(what string, n int32) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for woke.Load() < n && time.Now().Before(deadline) {
			time.Sleep(20 * time.Millisecond)
		}
		if woke.Load() < n {
			t.Fatalf("%s: the sync was not woken", what)
		}
	}
	os.WriteFile(filepath.Join(a, "Dust Pad.json"), []byte(`{"name":"Dust Pad"}`), 0o644) //nolint:errcheck
	expect("a preset written", 1)
	os.WriteFile(filepath.Join(a, "x.tmp"), []byte(`{}`), 0o644)            //nolint:errcheck
	os.Rename(filepath.Join(a, "x.tmp"), filepath.Join(a, "Dust Pad.json")) //nolint:errcheck
	expect("a preset replaced by a rename", 2)
	os.Remove(filepath.Join(a, "Dust Pad.json")) //nolint:errcheck
	expect("a preset removed", 3)
	b := filepath.Join(root, "braids")
	os.MkdirAll(b, 0o755) //nolint:errcheck
	expect("a module's folder made", 4)
	os.WriteFile(filepath.Join(b, "Pluck.json"), []byte(`{}`), 0o644) //nolint:errcheck
	expect("a preset in the new folder", 5)
}
