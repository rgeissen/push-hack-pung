//go:build windows

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// "Play without a DAW too" on a PC: the installer leaves the mark Pung reads
// at its first start (src/rack.go, rack-on), in the folder Pung keeps its data
// in; a Pung that has a rack of its own already is left to its own switch.
func TestThePCsRackQuestionLeavesItsMark(t *testing.T) {
	local := t.TempDir()
	t.Setenv("PUNG_INSTALL_LOCAL", local)
	said := ""
	macWantsRack(func(s string) { said = s })
	if _, err := os.Stat(filepath.Join(local, "Pung", "rack-on")); err != nil || said == "" {
		t.Fatalf("no mark (%v), nothing said (%q)", err, said)
	}

	own := t.TempDir()
	t.Setenv("PUNG_INSTALL_LOCAL", own)
	os.MkdirAll(filepath.Join(own, "Pung"), 0o755)
	os.WriteFile(filepath.Join(own, "Pung", "rack.json"), []byte(`{"version":1}`), 0o644)
	macWantsRack(func(string) {})
	if _, err := os.Stat(filepath.Join(own, "Pung", "rack-on")); err == nil {
		t.Fatalf("a Pung with a rack of its own got the mark")
	}
}
