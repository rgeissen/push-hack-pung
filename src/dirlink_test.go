package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A module installed from the catalog stands behind a link in the modules folder, and on Windows a user
// without the privilege for a symbolic link gets one all the same (a junction): before, every install from
// the catalog failed on a PC ("A required privilege is not held by the client", 2026-12-05). And the link is
// known for a link at the next start: a junction taken for a folder would have its contents, the installed
// module, moved to the trash.
func TestAnInstalledModuleIsLinkedWithNoPrivilege(t *testing.T) {
	root, data := t.TempDir(), t.TempDir()
	h := &Host{modulesDir: root, dataDir: data, settings: loadSettings(data)}
	mm := &modMgr{h: h, jobs: map[string]*modJob{}}
	sub := installSubdirs["sound_generator"]
	managed, link := mm.managedDir(sub, "free"), mm.linkPath(sub, "free")
	if err := os.MkdirAll(filepath.Join(managed, "presets"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(managed, "module.json"), []byte(freeJSON), 0o644)
	os.WriteFile(filepath.Join(managed, "dsp.so"), []byte("elf"), 0o644)
	os.WriteFile(filepath.Join(managed, "presets", "a.fxp"), []byte("mine"), 0o644)

	for start := 1; start <= 2; start++ {
		mm.linkModules()
		if !isDirLink(link) {
			t.Fatalf("start %d: no link at %s", start, link)
		}
		if raw, err := os.ReadFile(filepath.Join(link, "presets", "a.fxp")); err != nil || string(raw) != "mine" {
			t.Fatalf("start %d: the module is not reached through its link: %q %v", start, raw, err)
		}
		if !mm.installed()["free"].Managed {
			t.Fatalf("start %d: the module is not known as installed from the catalog", start)
		}
		if _, err := os.Stat(filepath.Join(managed, "module.json")); err != nil {
			t.Fatalf("start %d: the installed module itself is gone: %v", start, err)
		}
	}
	// taken away (an uninstall), the link goes and the module's folder stays for the uninstall to decide
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(managed, "presets", "a.fxp")); err != nil {
		t.Fatalf("removing the link removed what it pointed to: %v", err)
	}
}
