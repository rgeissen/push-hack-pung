package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Pung's Remote Script goes into the User Library's Remote Scripts as "Pung", whole (Push Hack's, with its licence),
// and is written again only where a file differs.
func TestTheRemoteScriptIsPutIntoTheUserLibrary(t *testing.T) {
	lib := t.TempDir()
	n, err := installRemoteScript(lib)
	if err != nil || n < 15 {
		t.Fatalf("%d files written: %v", n, err)
	}
	dir := filepath.Join(lib, "Remote Scripts", "Pung")
	for _, f := range []string{"__init__.py", "PushHack.py", "server.py", "ns/track.py", "ns/browser.py", "LICENSE-push-hack.txt"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Fatalf("%s is not there", f)
		}
	}
	init, _ := os.ReadFile(filepath.Join(dir, "__init__.py"))
	if !strings.Contains(string(init), "create_instance") {
		t.Fatal("its __init__.py makes no instance: Live would list nothing")
	}
	if n, _ := installRemoteScript(lib); n != 0 {
		t.Fatalf("%d written again with nothing changed", n)
	}
	os.WriteFile(filepath.Join(dir, "server.py"), []byte("changed"), 0o644) //nolint:errcheck
	if n, _ := installRemoteScript(lib); n != 1 {
		t.Fatalf("%d written after one file changed, want 1", n)
	}
}
