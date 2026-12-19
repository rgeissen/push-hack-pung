package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// When the classes change, the bundle's folder is newer as well as its binary: REAPER rescans by the folder (hostscan.go).
// Classes that are the same touch nothing.
func TestAHostSeesNewClassesByTheBundlesFolder(t *testing.T) {
	dir := t.TempDir()
	bundle := filepath.Join(dir, "Pung.vst3")
	so := filepath.Join(bundle, "Contents", "aarch64-linux", "Pung.so")
	os.MkdirAll(filepath.Dir(so), 0o755)   //nolint:errcheck
	os.WriteFile(so, []byte("elf"), 0o755) //nolint:errcheck
	old := time.Now().Add(-time.Hour)
	set := func() { os.Chtimes(bundle, old, old); os.Chtimes(so, old, old) } //nolint:errcheck
	set()
	file := filepath.Join(bundle, "Contents", "Resources", "classes.json")
	cls := []*livedevice.Class{{UID: "00112233445566778899aabbccddeeff", Name: "Braids", Kind: livedevice.Instrument}}
	if _, err := writeClasses(file, so, cls); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(bundle); !st.ModTime().After(old.Add(time.Minute)) {
		t.Fatal("the bundle's folder kept its time: REAPER would not scan the new classes")
	}
	set()
	if _, err := writeClasses(file, so, cls); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(bundle); st.ModTime().After(old.Add(time.Minute)) {
		t.Fatal("the same classes touched the bundle")
	}
}
