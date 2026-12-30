package main

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// noHardLinks: as on Android, where an app may make none
func noHardLinks(t *testing.T) {
	t.Helper()
	was := hardLink
	hardLink = func(a, b string) error {
		if _, err := os.Lstat(b); err == nil { // (Linux says that the name is taken before it says that a link is not allowed)
			return &os.LinkError{Op: "link", Old: a, New: b, Err: syscall.EEXIST}
		}
		return &os.LinkError{Op: "link", Old: a, New: b, Err: syscall.EACCES}
	}
	t.Cleanup(func() { hardLink = was })
}

func TestAFileIsPutWhereNoneIs(t *testing.T) {
	for _, links := range []bool{true, false} {
		if !links {
			noHardLinks(t)
		}
		d := t.TempDir()
		src, dst := filepath.Join(d, "src"), filepath.Join(d, "dst")
		os.WriteFile(src, []byte("new"), 0o600)
		if err := putNew(src, dst); err != nil {
			t.Fatalf("links %v: %v", links, err)
		}
		if b, _ := os.ReadFile(dst); string(b) != "new" {
			t.Fatalf("links %v: %q in its place", links, b)
		}
		os.Remove(src) // (a hard link: one file under two names)
		os.WriteFile(src, []byte("another"), 0o600)
		if err := putNew(src, dst); !os.IsExist(err) {
			t.Fatalf("links %v: a name that is taken: %v", links, err)
		}
		if b, _ := os.ReadFile(dst); string(b) != "new" {
			t.Fatalf("links %v: the file there was replaced", links)
		}
		if err := putNew(filepath.Join(d, "none"), filepath.Join(d, "x")); err == nil {
			t.Fatalf("links %v: a file that is not there was put", links)
		}
		if _, err := os.Lstat(filepath.Join(d, "x")); err == nil {
			t.Fatalf("links %v: an empty file was left behind", links)
		}
	}
}

// A phone's folders fill as every other deployment's do: an instrument's files, those in subfolders, and the player's own
// (every one was refused its place on Android, 2026-12-30: putnew.go).
func TestWhereNoHardLinkIsAllowedFilesArriveTheSame(t *testing.T) {
	noHardLinks(t)
	TestAnInstrumentsLibraryTravelsSubfoldersAndAll(t)
}

// What could not be written here is said, never "in step" and nothing more.
func TestWhatCouldNotBeSavedIsSaid(t *testing.T) {
	s := &syncer{failed: map[string]time.Time{"a": time.Now(), "b": time.Now(), "c": time.Now().Add(-2 * takeAgainAfter)}}
	if n := s.notPlaced(); n != 2 {
		t.Fatalf("%d said, want the 2 that wait", n)
	}
}
