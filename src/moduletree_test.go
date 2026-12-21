package main

import (
	"os"
	"path/filepath"
	"testing"
)

// an instrument's own folders on an iPad (moduletree.go): the app's bundle is read-only there, so the instruments run
// from a mirror whose kept folders are real, seeded once, and the player's (and the peer tier's) files survive an
// update that moves the bundle; the probe key stays the bundle's, so a sample added never makes it probed again
func TestAnIPadsInstrumentsKeepTheirFilesInAMirror(t *testing.T) {
	root := t.TempDir()
	bundle := func(name string) string {
		b := filepath.Join(root, name, "modules")
		md := filepath.Join(b, "sound_generators", "mrsample")
		os.MkdirAll(filepath.Join(md, "Samples"), 0o755)
		os.WriteFile(filepath.Join(md, "module.json"), []byte(`{"id":"mrsample","version":"1.0","assets":{"path":"Samples","label":"Samples"}}`), 0o644)
		os.WriteFile(filepath.Join(md, "ui.js"), []byte("ui"), 0o644)
		os.WriteFile(filepath.Join(md, "Samples", "Seed.wav"), []byte("seed"), 0o644)
		nd := filepath.Join(b, "audio_fx", "nam")
		os.MkdirAll(nd, 0o755)
		os.WriteFile(filepath.Join(nd, "module.json"), []byte(`{"id":"nam","assets":{"path":".","ensure_dirs":["models","cabs"]}}`), 0o644)
		os.MkdirAll(filepath.Join(b, "chain"), 0o755)
		os.WriteFile(filepath.Join(b, "chain", "module.json"), []byte(`{"id":"chain"}`), 0o644)
		return b
	}
	mirror := filepath.Join(root, "group", "Pung", "app-modules")

	b1 := bundle("app1")
	if got := mirrorModuleTree(b1, mirror); got != mirror {
		t.Fatalf("the tree to run from is %s, not the mirror", got)
	}
	md := filepath.Join(mirror, "sound_generators", "mrsample")
	if fi, err := os.Lstat(md); err != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("an instrument's folder in the mirror is a real folder: %v %v", fi, err)
	}
	if l, err := os.Readlink(filepath.Join(md, "ui.js")); err != nil || l != filepath.Join(b1, "sound_generators", "mrsample", "ui.js") {
		t.Fatalf("a shipped file is a link into the bundle: %q %v", l, err)
	}
	samples := filepath.Join(md, "Samples")
	if fi, err := os.Lstat(samples); err != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("the folder it keeps files in is real and writable: %v %v", fi, err)
	}
	if b, _ := os.ReadFile(filepath.Join(samples, "Seed.wav")); string(b) != "seed" {
		t.Fatalf("what the bundle ships there is seeded: %q", b)
	}
	for _, d := range []string{"models", "cabs"} { // (NAM: its own folder is its asset folder, ensure_dirs the player's)
		if fi, err := os.Lstat(filepath.Join(mirror, "audio_fx", "nam", d)); err != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
			t.Fatalf("NAM's %s is a real folder: %v %v", d, fi, err)
		}
	}

	// the player's sample, and a seed the player changed
	os.WriteFile(filepath.Join(samples, "Mine.wav"), []byte("mine"), 0o644)
	os.WriteFile(filepath.Join(samples, "Seed.wav"), []byte("changed"), 0o644)

	// an update: the app's bundle is at another path, and ships a new file
	b2 := bundle("app2")
	os.WriteFile(filepath.Join(b2, "sound_generators", "mrsample", "help.txt"), []byte("new"), 0o644)
	os.RemoveAll(filepath.Join(root, "app1")) // (the old install is gone)
	mirrorModuleTree(b2, mirror)
	if l, _ := os.Readlink(filepath.Join(md, "ui.js")); l != filepath.Join(b2, "sound_generators", "mrsample", "ui.js") {
		t.Fatalf("after an update the links lead into the new bundle: %q", l)
	}
	if _, err := os.Stat(filepath.Join(md, "help.txt")); err != nil {
		t.Fatalf("a file new in the update is there: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(samples, "Mine.wav")); string(b) != "mine" {
		t.Fatalf("the player's sample survives the update: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(samples, "Seed.wav")); string(b) != "changed" {
		t.Fatalf("a seeded file the player changed is never written over: %q", b)
	}

	// the probe key is the bundle's: what the player put in the instrument's folder changes nothing
	was := screenKeyPortable
	screenKeyPortable = true
	defer func() { screenKeyPortable = was }()
	inMirror := screenKey(ModuleInfo{Dir: md})
	inBundle := screenKey(ModuleInfo{Dir: filepath.Join(b2, "sound_generators", "mrsample")})
	if inMirror != inBundle {
		t.Fatalf("the probe key of the mirror's instrument is the bundle's: %s and %s", inMirror, inBundle)
	}
	os.WriteFile(filepath.Join(samples, "More.wav"), []byte("more"), 0o644)
	if screenKey(ModuleInfo{Dir: md}) != inBundle {
		t.Fatalf("a sample added makes the instrument probed again")
	}
}
