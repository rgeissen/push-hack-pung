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

// Removing Pung takes its Audio Units out of the player's Components folder, and nobody else's
func TestRemovingPungTakesItsAudioUnitsAndNoOthers(t *testing.T) {
	t.Setenv("PUNG_INSTALL_HOME", t.TempDir())
	comp := filepath.Join(macHome(), "Library", "Audio", "Plug-Ins", "Components")
	plist := func(name, id string) {
		d := filepath.Join(comp, name, "Contents")
		os.MkdirAll(d, 0o755)                                                                                                                      //nolint:errcheck
		os.WriteFile(filepath.Join(d, "Info.plist"), []byte("<dict>\n\t<key>CFBundleIdentifier</key>\n\t<string>"+id+"</string>\n</dict>"), 0o644) //nolint:errcheck
	}
	plist("Pung Braids.component", "live.pung.au.20DD8DC285806557267F6102BDCB4F6D")
	plist("Pung Lookalike.component", "com.else.pung")
	plist("Somebody Else.component", "com.else.synth")
	os.MkdirAll(filepath.Join(macSupport(), "audiounit", "PungAudioUnit.bundle"), 0o755) //nolint:errcheck
	if err := removeMac(false); err != nil {
		t.Fatal(err)
	}
	left, _ := os.ReadDir(comp)
	var names []string
	for _, e := range left {
		names = append(names, e.Name())
	}
	if len(names) != 2 || names[0] != "Pung Lookalike.component" || names[1] != "Somebody Else.component" {
		t.Fatalf("the Components folder holds %v", names)
	}
	if _, err := os.Stat(filepath.Join(macSupport(), "audiounit")); !os.IsNotExist(err) {
		t.Fatal("the wrapper is still there")
	}
}
