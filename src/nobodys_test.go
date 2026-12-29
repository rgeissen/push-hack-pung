package main

import (
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// Nobody's presets, banks or recordings lie in this repository: the tests make their own files and keep none. (The tree is
// looked at, not git's list, so one is met before it is committed; what is built or fetched is not of the repository.)
func TestNobodysPresetsAreInTheRepository(t *testing.T) {
	ends := map[string]bool{".h2p": true, ".serumpreset": true, ".vital": true, ".syx": true, ".fxp": true, ".aif": true, ".aiff": true, ".flac": true, ".wav": true}
	not := map[string]bool{".git": true, "build": true, "dist": true, "site": true, "instruments": true, "node_modules": true}
	files := 0
	err := filepath.WalkDir("..", func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr
		}
		if e.IsDir() {
			if not[e.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		files++
		if ends[strings.ToLower(filepath.Ext(p))] {
			t.Errorf("%s", p)
		}
		return nil
	})
	if err != nil || files < 100 {
		t.Fatalf("%d files looked at: %v", files, err)
	}
}
