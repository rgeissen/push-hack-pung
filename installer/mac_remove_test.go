//go:build darwin

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Removing Pung from a Mac takes its identity (its key, its grant, its roster), so a Mac given away or sold that gets
// Pung again never rejoins the old account by itself; sounds, samples and settings stay (the review of 2026-12-09).
func TestRemovingPungFromAMacTakesItsIdentity(t *testing.T) {
	t.Setenv("PUNG_INSTALL_HOME", t.TempDir())
	sup := macSupport()
	for p, s := range map[string]string{"peer/key.pem": "key", "peer/grant.json": "{}", "presets/braids/Pad.json": "{}", "settings.json": "{}"} {
		os.MkdirAll(filepath.Dir(filepath.Join(sup, p)), 0o755) //nolint:errcheck
		os.WriteFile(filepath.Join(sup, p), []byte(s), 0o644)   //nolint:errcheck
	}
	if err := removeMac(false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(sup, "peer")); !os.IsNotExist(err) {
		t.Fatal("its identity is still there")
	}
	for _, p := range []string{"presets/braids/Pad.json", "settings.json"} {
		if _, err := os.Stat(filepath.Join(sup, p)); err != nil {
			t.Fatalf("%s went too", p)
		}
	}
}
