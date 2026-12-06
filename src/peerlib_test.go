package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// install: a module put on a deployment of the test (as newDep puts its two)
func (d *dep) install(id, doc string) {
	d.t.Helper()
	dir := filepath.Join(d.root, "sound_generators", id)
	os.MkdirAll(dir, 0o755)
	if err := os.WriteFile(filepath.Join(dir, "module.json"), []byte(doc), 0o644); err != nil {
		d.t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "dsp.so"), []byte("elf"), 0o644)
	d.pl.sync.kick()
}

const (
	// a sampler of libraries: an .sfz at the top of a folder of samples
	sfzJSON = `{"id":"sfz","name":"SFZ","assets":{"path":"instruments","label":"Sample Libraries","extensions":[".sfz",".dspreset"]}}`
	// an amp: its files kept in the module's own folder, beside its program
	ampJSON = `{"id":"amp","name":"Amp","assets":{"path":".","label":"Assets","extensions":[".nam",".wav"],"allowFolders":true,"ensure_dirs":["models","cabs"]}}`
	// a host of plugins: programs, not a player's files
	plugJSON = `{"id":"plug","name":"Plug","assets":{"path":"plugins","label":"CLAP Plugins","extensions":[".clap"]}}`
	// a soundfont player: one large file at the top
	sf2JSON = `{"id":"sf2","name":"SF2","assets":{"path":"soundfonts","label":"Soundfonts","extensions":[".sf2"]}}`
)

// Every folder an instrument keeps for its player's files travels between the
// player's own deployments, subfolders and all (the owner, 2026-12-06: "All
// relevant instrument artefacts should be shared amongst instruments"): a
// sample library, the samples in it, a soundfont larger than an upload may
// be, an amp's models. Code never does, nothing outside the folder is reached
// through a link, nothing is replaced, and a file its player removed stays
// away. The checksums of a large library are learnt a little at a time.
func TestAnInstrumentsLibraryTravelsSubfoldersAndAll(t *testing.T) {
	peerWorld(t)
	wasMax, wasBudget := maxPeerFile, hashBudget
	t.Cleanup(func() { maxPeerFile, hashBudget = wasMax, wasBudget }) // (registered first: runs after the deployments stop)
	maxPeerFile = 64                                                  // a "soundfont" past it is larger than an upload
	hashBudget = 70                                                   // a few files a look: the library is learnt over several
	a, b, m := newDep(t, "Studio Push", true), newDep(t, "Stage Push", true), newDep(t, "Mac", false)
	for _, d := range []*dep{a, b, m} {
		d.install("sfz", sfzJSON)
		d.install("amp", ampJSON)
		d.install("plug", plugJSON)
		d.install("sf2", sf2JSON)
	}
	big := strings.Repeat("a soundfont of many samples. ", 8) // (232 bytes: past the test's 64)
	goes := map[[3]string]string{
		{"sfz", "instruments", "Grand/grand.sfz"}:         "<region> sample=samples/C4.wav",
		{"sfz", "instruments", "Grand/samples/C4.wav"}:    "RIFF the grand's C4",
		{"sfz", "instruments", "Grand/samples/D4.wav"}:    "RIFF a D4 two libraries share",
		{"sfz", "instruments", "Strings/samples/D4.wav"}:  "RIFF a D4 two libraries share",
		{"sfz", "instruments", "Grand/ui/background.png"}: "PNG the library's picture",
		{"sfz", "instruments", "loose.sfz"}:               "<region> sample=Loose/x.wav",
		{"amp", ".", "models/Clean.nam"}:                  "a clean amp",
		{"amp", ".", "cabs/V30.wav"}:                      "RIFF a cabinet",
		{"amp", ".", "top.nam"}:                           "an amp at the top",
		{"sf2", "soundfonts", "General.sf2"}:              big,
	}
	stays := map[[3]string]string{
		{"sfz", "instruments", "Grand/helper.so"}:  "elf: code",
		{"sfz", "instruments", "Grand/.DS_Store"}:  "a hidden file",
		{"sfz", "instruments", "Grand/.git/x.wav"}: "in a hidden folder",
		{"sfz", "instruments", "notes.txt"}:        "not a kind the folder takes at its top",
		{"amp", ".", "patches/linein.json"}:        "the module's own, not its player's",
		{"amp", ".", "help.json"}:                  "the module's own, at the top",
		{"plug", "plugins", "reverb.clap"}:         "a plugin: code",
	}
	for k, v := range goes {
		a.put(k[0], k[1], k[2], v)
	}
	for k, v := range stays {
		a.put(k[0], k[1], k[2], v)
	}
	// a link in the library leads out of it: what is behind it is not offered
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "secret.wav"), []byte("RIFF not the library's"), 0o644)
	os.Symlink(outside, a.path("sfz", "instruments", "Elsewhere"))
	// the Mac has a C4 of its own under the same path: it stays the Mac's
	m.put("sfz", "instruments", "Grand/samples/C4.wav", "RIFF the Mac's own C4")
	// and on the stage Push a link where a library would land leads out: nothing
	// is written through it
	trap := t.TempDir()
	os.MkdirAll(b.path("sfz", "instruments", ""), 0o755)
	os.Symlink(trap, b.path("sfz", "instruments", "Strings"))
	register(t, []*dep{a, b, m})

	var lastMissing string
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("last missing: %s", lastMissing)
		}
	})
	for _, d := range []*dep{b, m} {
		d := d
		eventually(t, d.name+" has every library file", func() bool {
			for k, v := range goes {
				if k[2] == "Grand/samples/C4.wav" {
					// (the Mac keeps its own; the stage Push takes whichever
					// came first, and keeps it)
					if got := d.read(k[0], k[1], k[2]); got != v && got != "RIFF the Mac's own C4" {
						lastMissing = d.name + ": C4 = " + got
						return false
					}
					continue
				}
				if d == b && strings.HasPrefix(k[2], "Strings/") {
					continue
				}
				if got := d.read(k[0], k[1], k[2]); got != v {
					lastMissing = d.name + ": " + k[2] + " = " + got
					return false
				}
			}
			return true
		})
	}
	never(t, 400*time.Millisecond, "code, hidden files, the module's own or what is behind a link travelled", func() bool {
		for _, d := range []*dep{b, m} {
			for k := range stays {
				if d.read(k[0], k[1], k[2]) != "\x00none" {
					return true
				}
			}
			if d.read("sfz", "instruments", "Elsewhere/secret.wav") != "\x00none" {
				return true
			}
		}
		ents, _ := os.ReadDir(trap)
		return len(ents) > 0
	})
	if got := m.read("sfz", "instruments", "Grand/samples/C4.wav"); got != "RIFF the Mac's own C4" {
		t.Errorf("the Mac's own C4 was replaced: %q", got)
	}
	if got := a.read("sfz", "instruments", "Grand/samples/C4.wav"); got != "RIFF the grand's C4" {
		t.Errorf("the studio Push's C4 was replaced: %q", got)
	}
	// a sample its player removed on the Mac stays away there, and stays on
	// the others
	os.Remove(m.path("sfz", "instruments", "Strings/samples/D4.wav"))
	m.pl.sync.kick()
	never(t, 500*time.Millisecond, "a removed sample came back", func() bool {
		return m.read("sfz", "instruments", "Strings/samples/D4.wav") != "\x00none"
	})
	if a.read("sfz", "instruments", "Strings/samples/D4.wav") == "\x00none" {
		t.Errorf("a removal on the Mac removed the sample on the studio Push")
	}
	// one added later in a new library on the Mac is on both Pushes
	m.put("sfz", "instruments", "Choir/choir.sfz", "<region> sample=a.wav")
	m.put("sfz", "instruments", "Choir/a.wav", "RIFF ah")
	eventually(t, "both Pushes have the Mac's new library", func() bool {
		return a.read("sfz", "instruments", "Choir/a.wav") == "RIFF ah" && b.read("sfz", "instruments", "Choir/choir.sfz") == "<region> sample=a.wav"
	})
}

// The names a library's file may travel under, and the folders it may land in
func TestALibraryPathStaysInItsFolder(t *testing.T) {
	for _, ok := range []string{"a.wav", "Grand/samples/C4.wav", "a b/c (1).wav", "1/2/3/4/5/6/7/8/x.wav"} {
		if !validShareRel(ok) {
			t.Errorf("%q is refused", ok)
		}
	}
	for _, bad := range []string{"", "/a.wav", "a//b.wav", "a/", "../a.wav", "a/../b.wav", "a/./b.wav", ".a/b.wav", "a/.b.wav",
		`a\b.wav`, "a/b\x00.wav", "1/2/3/4/5/6/7/8/9/x.wav", strings.Repeat("x", 1100)} {
		if validShareRel(bad) {
			t.Errorf("%q is taken", bad)
		}
	}
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "Real", "samples"), 0o755)
	os.Symlink(t.TempDir(), filepath.Join(dir, "Link"))
	os.WriteFile(filepath.Join(dir, "file.wav"), []byte("x"), 0o644)
	if p, ok := inFolder(dir, "Real/samples/C4.wav"); !ok || p != filepath.Join(dir, "Real", "samples", "C4.wav") {
		t.Errorf("a path in the folder: %q %v", p, ok)
	}
	if _, ok := inFolder(dir, "New/sub/x.wav"); !ok {
		t.Errorf("a path whose folders are not there yet is refused")
	}
	for _, bad := range []string{"Link/x.wav", "Link", "file.wav/x.wav", "../x.wav"} {
		if _, ok := inFolder(dir, bad); ok {
			t.Errorf("%q is taken as a path in the folder", bad)
		}
	}
	// a plugin folder is never shared, the module's own folder only where it says
	if !codeFolder(assetSpec{Extensions: []string{".clap"}}) || codeFolder(assetSpec{Extensions: []string{".sf2"}}) {
		t.Errorf("a plugin folder is told wrongly")
	}
	own := shareFolder{Path: ".", Deep: true, Ext: []string{".nam"}, Sub: []string{"models"}}
	for name, want := range map[string]bool{"x.nam": true, "models/x.nam": true, "models/x.json": true, "dsp.so": false, "module.json": false,
		"patches/x.json": false, "models/x.so": false} {
		if own.fits(name) != want {
			t.Errorf("the module's own folder: %q fits %v", name, !want)
		}
	}
	if (shareFolder{Path: ".", Deep: true, Sub: []string{"\x00"}}).fits("module.json") {
		t.Errorf("a module's own folder that names no kind gives its top away")
	}
}
