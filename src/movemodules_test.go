package main

import (
	"os"
	"path/filepath"
	"testing"
)

// An instrument's package is merged into the folder Schwung keeps for it: every file of the package is there
// afterwards, a library that was there is a new file (what plays goes on with the one it loaded), and whatever
// else the folder held - the player's own preset files, the sounds the instrument filed - is untouched. A package
// that would put a file where a folder is changes nothing.
func TestAPackageIsMergedIntoSchwungsFolder(t *testing.T) {
	staged, dest := t.TempDir(), filepath.Join(t.TempDir(), "sound_generators", "vivace")
	w := func(root, rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755) //nolint:errcheck
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(rel string) string {
		b, _ := os.ReadFile(filepath.Join(dest, filepath.FromSlash(rel)))
		return string(b)
	}
	w(staged, "module.json", `{"id":"vivace","version":"0.1.7"}`)
	w(staged, "dsp.so", "new library")
	w(staged, "factory/Init.vital", "new factory")
	w(staged, "wavetables/Basic Shapes.wt", "table")
	// a first install: the folder is not there
	replaced, err := mergeTree(staged, dest)
	if err != nil || replaced {
		t.Fatalf("a first install: replaced %v, %v", replaced, err)
	}
	if read("dsp.so") != "new library" || read("wavetables/Basic Shapes.wt") != "table" || read("module.json") == "" {
		t.Fatal("the package is not all there")
	}
	if left, _ := os.ReadDir(filepath.Join(staged, "factory")); len(left) != 0 {
		t.Fatal("a file stayed in the staging: it was copied, not moved")
	}

	// an update over a Vivace that plays, with what its player and the instrument put there
	w(dest, "dsp.so", "old library")
	w(dest, "module.json", `{"id":"vivace","version":"0.1.6"}`)
	w(dest, "presets/My Bank/Lead 1.vital", "mine")
	w(dest, "carried/Alan Yu Vol. 1/Rhodeland.vital", "carried")
	w(dest, "factory/Old Sound.vital", "a factory sound of before")
	fi, _ := os.Stat(filepath.Join(dest, "dsp.so"))
	w(staged, "module.json", `{"id":"vivace","version":"0.1.7"}`)
	w(staged, "dsp.so", "new library")
	w(staged, "factory/Init.vital", "newer factory")
	replaced, err = mergeTree(staged, dest)
	if err != nil || !replaced {
		t.Fatalf("an update: replaced %v, %v", replaced, err)
	}
	now, _ := os.Stat(filepath.Join(dest, "dsp.so"))
	if os.SameFile(fi, now) || read("dsp.so") != "new library" {
		t.Fatal("the library was written over in place: a slot that plays it would fault")
	}
	if read("presets/My Bank/Lead 1.vital") != "mine" || read("carried/Alan Yu Vol. 1/Rhodeland.vital") != "carried" {
		t.Fatal("what the player and the instrument put in the folder is gone")
	}
	if read("factory/Init.vital") != "newer factory" || read("factory/Old Sound.vital") != "a factory sound of before" {
		t.Fatal("the package's folder was not merged as Schwung merges one")
	}
	if read("module.json") != `{"id":"vivace","version":"0.1.7"}` {
		t.Fatal("the folder does not name the new version")
	}

	// a package that fits the folder's shape no more is refused whole
	w(staged, "presets", "a file where the folder is")
	w(staged, "dsp.so", "never to arrive")
	if _, err := mergeTree(staged, dest); err == nil {
		t.Fatal("a file was put where a folder is")
	}
	if read("dsp.so") != "new library" || read("presets/My Bank/Lead 1.vital") != "mine" {
		t.Fatal("a refused package changed the folder")
	}
}
