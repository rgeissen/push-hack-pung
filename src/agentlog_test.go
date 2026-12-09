package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Pung's log is turned over past 8 MB on every deployment (a Push's grew to 13 MB, never turned over: the review of
// 2026-12-09): the old part goes to pung.log.1, the log starts again, the file stays the same one (a service holds it
// open, appending).
func TestTheLogIsTurnedOverEverywhere(t *testing.T) {
	p := filepath.Join(t.TempDir(), "pung.log")
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	big := make([]byte, 9<<20)
	f.Write(big) //nolint:errcheck
	t.Setenv("PUNG_LOG", p)
	keepLogSmall()
	if fi, err := os.Stat(p + ".1"); err != nil || fi.Size() != 9<<20 {
		t.Fatalf("the old part: %v", err)
	}
	f.Write([]byte("after\n")) //nolint:errcheck
	if b, _ := os.ReadFile(p); string(b) != "after\n" {
		t.Fatalf("the log after: %d bytes", len(b))
	}
}
