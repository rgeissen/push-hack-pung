package main

// soundpieces_test.go: Vivace's tables and samples stored once (soundpieces.go). What is held:
//
//   - a sound stored once comes back exactly as it was, byte for byte, in Pung's preset form and in Vivace's own
//   - the same table in two sounds is one piece; a small one stays in its file
//   - the round stores the store's presets and the carried sounds once, keeps each file's time, makes them whole
//     again while a Vivace that cannot read them is installed, and lets go of the pieces nobody names
//   - a peer is told and sent the whole sound, its checksum the whole file's, and a later edit from a peer replaces
//     a preset stored once (a stored-once file must never read as "edited here")

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// a table or a sample as Vivace writes them: a name and data in base64
func fakePiece(name string, seed byte, n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = seed + byte(i*7)
	}
	return fmt.Sprintf(`{"name": "%s", "groups": [{"components": [{"keyframes": [{"wave_data": "%s"}]}]}]}`, name, base64.StdEncoding.EncodeToString(b))
}

// a sound: two of its three tables the same, a sample, small settings around them, written as a file is (spaces,
// a line break, a key order of its own)
func fakeSound(cutoff string, tableSeed byte) string {
	basic := fakePiece("Basic Shapes", 1, 9000)
	other := fakePiece("Other", tableSeed, 9000)
	small := `{"name": "tiny", "data": "AAAA"}`
	return `{"author": "A Player",
  "settings": {"cutoff": ` + cutoff + `, "lfos": [{"name": "Triangle"}],
    "wavetables": [` + basic + `, ` + other + `,` + basic + `, ` + small + `],
    "sample": {"name": "White Noise", "length": 44100, "samples": "` + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9, 8, 7}, 4000)) + `"}},
  "synth_version": "1.5.5"}`
}

func fakePreset(name, cutoff string) string {
	return `{"name":"` + name + `","module":"vivace","version":1,"state":{"v":2,"file":"presets/x.vital","sound":` + fakeSound(cutoff, 3) + `},"pung":{"tags":["Pad"]}}`
}

func TestASoundStoredOnceComesBackAsItWas(t *testing.T) {
	dir := t.TempDir()
	for ext, raw := range map[string]string{".json": fakePreset("Lead", "0.5"), ".vital": fakeSound("0.7", 5)} {
		out, n, err := collapseSound([]byte(raw), ext, dir)
		if err != nil || n != 4 { // (three large tables, one sample; the small table stays)
			t.Fatalf("%s: stored once %d pieces, %v", ext, n, err)
		}
		if len(out) > len(raw)/5 {
			t.Fatalf("%s: %d bytes of %d after", ext, len(out), len(raw))
		}
		if !strings.Contains(string(out), `"tiny"`) {
			t.Fatalf("%s: the small table left its file", ext)
		}
		back, err := expandPieces(out, dir)
		if err != nil || !bytes.Equal(back, []byte(raw)) {
			t.Fatalf("%s: not the same bytes again (%v)", ext, err)
		}
		if again, n, _ := collapseSound(out, ext, dir); again != nil || n != 0 {
			t.Fatalf("%s: a sound stored once was stored once again", ext)
		}
	}
	// "Basic Shapes" in both files and twice in each, and the one sample in both: one piece each; with the two
	// sounds' own "Other" tables, four
	ents, _ := os.ReadDir(dir)
	if len(ents) != 4 {
		t.Fatalf("%d pieces, want 4", len(ents))
	}
	if _, err := expandPieces([]byte(`{"a":{"pung_piece":"`+strings.Repeat("ab", 32)+`"}}`), dir); err == nil {
		t.Fatal("a missing piece read as a sound")
	}
}

// a Host with a store and a Vivace of the given version installed
func piecesHost(t *testing.T, vivace string) (*Host, string, string) {
	t.Helper()
	data, mods := t.TempDir(), t.TempDir()
	store := filepath.Join(data, "presets")
	h := &Host{modulesDir: mods, dataDir: data}
	h.sounds = newSoundLib(h, store)
	viv := filepath.Join(mods, "sound_generators", "vivace")
	os.MkdirAll(filepath.Join(viv, "carried", "Shared"), 0o755)
	if vivace != "" {
		os.WriteFile(filepath.Join(viv, "module.json"), []byte(`{"id":"vivace","version":"`+vivace+`"}`), 0o644)
	}
	os.MkdirAll(filepath.Join(store, "vivace"), 0o755)
	setPieceDir(filepath.Join(store, "vivace", pieceDirName))
	t.Cleanup(func() { setPieceDir("") })
	return h, filepath.Join(store, "vivace"), viv
}

func writeOld(t *testing.T, p, content string, at time.Time) {
	t.Helper()
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	os.Chtimes(p, at, at)
}

func TestTheRoundStoresSoundsOnceAndKeepsWhatReadsThem(t *testing.T) {
	h, store, viv := piecesHost(t, "0.1.6")
	at := time.Now().Add(-time.Hour).Truncate(time.Second)
	lead, pad := fakePreset("Lead", "0.5"), fakePreset("Pad", "0.6")
	writeOld(t, filepath.Join(store, "Lead.json"), lead, at)
	writeOld(t, filepath.Join(store, "Pad.json"), pad, at)
	carried := filepath.Join(viv, "carried", "Shared", "Bass.vital")
	writeOld(t, carried, fakeSound("0.9", 7), at)
	fresh := filepath.Join(store, "Fresh.json")
	os.WriteFile(fresh, []byte(fakePreset("Fresh", "0.1")), 0o644) // (being written: left for the next round)

	r := h.piecesRound()
	if r.Stored != 3 || r.Failed != 0 || r.After*4 > r.Before {
		t.Fatalf("round: %+v", r)
	}
	for p, want := range map[string]string{filepath.Join(store, "Lead.json"): lead, filepath.Join(store, "Pad.json"): pad} {
		got, err := readSound(p)
		if err != nil || string(got) != want {
			t.Fatalf("%s does not read whole (%v)", p, err)
		}
		if fi, _ := os.Stat(p); !fi.ModTime().Equal(at) {
			t.Fatalf("%s: its time changed", p)
		}
	}
	if raw, _ := os.ReadFile(fresh); bytes.Contains(raw, []byte(pieceMark)) {
		t.Fatal("a file being written was stored once")
	}
	// the store's own list and a sound read through it: whole, the hidden store in no list
	if list, _ := h.sounds.store.List("vivace"); len(list) != 3 {
		t.Fatalf("the store lists %d sounds", len(list))
	}
	if st, _, err := h.sounds.store.Read("vivace", "Lead"); err != nil || strings.Contains(st, pieceMark) || !strings.Contains(st, "Basic Shapes") {
		t.Fatalf("a sound read through the store is not whole: %v", err)
	}

	// a piece nobody names any more goes, after its hour: Pad removed, its own table ("Other" of seed 3) is
	// still Lead's, so nothing of it goes; one made long ago and named by none does
	orphan := filepath.Join(store, pieceDirName, strings.Repeat("cd", 32))
	writeOld(t, orphan, "{}", time.Now().Add(-2*time.Hour))
	os.Remove(filepath.Join(store, "Pad.json"))
	if r := h.piecesRound(); r.Gone != 1 {
		t.Fatalf("pieces gone: %+v", r)
	}
	if _, err := readSound(filepath.Join(store, "Lead.json")); err != nil {
		t.Fatalf("Lead lost a piece: %v", err)
	}

	// an older Vivace installed (one that cannot read a sound stored once): every file whole again
	os.WriteFile(filepath.Join(viv, "module.json"), []byte(`{"id":"vivace","version":"0.1.5"}`), 0o644)
	if r := h.piecesRound(); r.Whole != 2 || r.Stored != 0 {
		t.Fatalf("made whole: %+v", r)
	}
	if raw, _ := os.ReadFile(filepath.Join(store, "Lead.json")); string(raw) != lead {
		t.Fatal("Lead is not whole again")
	}
	if raw, _ := os.ReadFile(carried); bytes.Contains(raw, []byte(pieceMark)) {
		t.Fatal("the carried sound is not whole again")
	}
}

// Any module may say in its module.json where its sounds' big parts stand: its presets are stored once like Vivace's,
// one wave under two names is one piece, and with the module gone its presets still read whole
func TestAModuleDeclaresWhatIsStoredOnce(t *testing.T) {
	h, store, viv := piecesHost(t, "0.1.6")
	mod := filepath.Join(filepath.Dir(viv), "waves")
	os.MkdirAll(mod, 0o755)
	os.WriteFile(filepath.Join(mod, "module.json"), []byte(`{"id":"waves","version":"0.0.1","stores_once":["tables.*.wave"]}`), 0o644)
	other := filepath.Join(filepath.Dir(viv), "plain")
	os.MkdirAll(other, 0o755)
	os.WriteFile(filepath.Join(other, "module.json"), []byte(`{"id":"plain","version":"1.0.0"}`), 0o644)
	root := filepath.Dir(store)
	at := time.Now().Add(-time.Hour).Truncate(time.Second)
	wave := `{"vzt":"` + strings.Repeat("QUJD", 5000) + `"}`
	preset := func(name string) string {
		return `{"name":"` + name + `","module":"waves","state":{"v":1,"p":{"cutoff":50},"tables":[{"name":"` + name + `'s","wave":` + wave + `},{"name":"Small","wave":{"vzt":"QUJD"}}],"own":[0,0,1]}}`
	}
	for _, m := range []string{"waves", "plain"} {
		os.MkdirAll(filepath.Join(root, m), 0o755)
		for _, n := range []string{"One", "Two"} {
			writeOld(t, filepath.Join(root, m, n+".json"), preset(n), at)
		}
	}
	if r := h.piecesRound(); r.Stored != 2 || r.Failed != 0 {
		t.Fatalf("round: %+v", r)
	}
	if ents, _ := os.ReadDir(filepath.Join(root, "waves", pieceDirName)); len(ents) != 1 {
		t.Fatalf("one wave under two names is %d pieces", len(ents))
	}
	if raw, _ := os.ReadFile(filepath.Join(root, "plain", "One.json")); string(raw) != preset("One") {
		t.Fatal("a module that declares nothing had its preset changed")
	}
	os.RemoveAll(mod) // the module removed: its presets are still its player's
	h.piecesRound()
	for _, n := range []string{"One", "Two"} {
		p := filepath.Join(root, "waves", n+".json")
		if raw, _ := os.ReadFile(p); !bytes.Contains(raw, []byte(pieceMark)) {
			t.Fatalf("%s is not stored once", n)
		}
		if got, err := readSound(p); err != nil || string(got) != preset(n) {
			t.Fatalf("%s does not read whole (%v)", n, err)
		}
		if st, _, err := h.sounds.store.Read("waves", n); err != nil || strings.Contains(st, pieceMark) || !strings.Contains(st, "QUJDQUJD") {
			t.Fatalf("%s read through the store is not whole: %v", n, err)
		}
	}
}

// Two deployments: the Mac's preset is stored once; the Push is told and sent it whole, under the whole file's
// checksum, and the Push's later edit replaces the Mac's copy stored once
func TestAPeerGetsTheWholeSoundAndALaterEditStillLands(t *testing.T) {
	peerWorld(t)
	a, b := newDep(t, "Mac", true), newDep(t, "Push", true)
	register(t, []*dep{a, b})
	eventually(t, "in step", func() bool { return state(a, b) == "in step" && state(b, a) == "in step" })
	rel := "presets/vivace/Lead.json"
	lead := fakePreset("Lead", "0.5")
	p := ownFile(t, a, rel, lead, time.Minute)
	// stored once on the Mac, as its round does it
	setPieceDir(filepath.Join(filepath.Dir(p), pieceDirName))
	t.Cleanup(func() { setPieceDir("") })
	fi, _ := os.Stat(p)
	out, n, err := collapseSound([]byte(lead), ".json", filepath.Join(filepath.Dir(p), pieceDirName))
	if err != nil || n == 0 {
		t.Fatalf("stored once: %v", err)
	}
	if err := rewriteKeepingTime(p, fi, out); err != nil {
		t.Fatal(err)
	}
	a.pl.sync.kick()
	eventually(t, "the Push has the whole sound", func() bool { return readOwn(b, rel) == lead })
	// the Mac's manifest: the whole file's checksum and length
	whole, _, _, _ := soundSha(p)
	for _, f := range a.pl.sync.manifest() {
		if f.Name == "Lead.json" && (f.Sha != whole || f.Size != int64(len(lead))) {
			t.Fatalf("the Mac says %s/%d of it, the whole sound is %s/%d", f.Sha[:8], f.Size, whole[:8], len(lead))
		}
	}
	// the Push edits it: the Mac's copy, stored once, takes the edit (it must not read as edited here)
	edit := fakePreset("Lead", "0.9")
	ownFile(t, b, rel, edit, -time.Second)
	eventually(t, "the edit reached the Mac", func() bool {
		got, err := readSound(filepath.Join(a.h.dataDir, rel))
		return err == nil && string(got) == edit
	})
	never(t, 400*time.Millisecond, "a copy beside it", func() bool { return readOwn(a, "presets/vivace/Lead 2.json") != "\x00none" })
}

// TestStoreOnceAFile: a tool, not a check: PUNG_PIECES_FILE=<a preset or .vital> stores that file once beside itself
// (<its folder>/.pieces), as the round would; for hearing one through Vivace's engine (scripts/render-check.sh with
// state=@ a {"preset_file": ...}), whole and stored once
func TestStoreOnceAFile(t *testing.T) {
	p := os.Getenv("PUNG_PIECES_FILE")
	if p == "" {
		t.Skip("PUNG_PIECES_FILE names the file")
	}
	if fi, err := os.Stat(p); err == nil && fi.IsDir() { // (a folder: every sound in it, its .pieces beside them)
		ents, _ := os.ReadDir(p)
		var before, after int64
		n := 0
		for _, e := range ents {
			f := filepath.Join(p, e.Name())
			ext := strings.ToLower(filepath.Ext(f))
			if e.IsDir() || (ext != ".json" && ext != ".vital") {
				continue
			}
			raw, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			out, k, err := collapseSound(raw, ext, filepath.Join(p, pieceDirName))
			if err != nil {
				t.Fatalf("%s: %v", f, err)
			}
			before += int64(len(raw))
			if k > 0 {
				os.WriteFile(f, out, 0o644)
				after += int64(len(out))
				n++
			} else {
				after += int64(len(raw))
			}
		}
		var pieces int64
		pe, _ := os.ReadDir(filepath.Join(p, pieceDirName))
		for _, e := range pe {
			if fi, err := e.Info(); err == nil {
				pieces += fi.Size()
			}
		}
		t.Logf("%s: %d sounds stored once; %.1f MB -> %.1f MB of files and %.1f MB of %d pieces", p, n, float64(before)/1e6, float64(after)/1e6, float64(pieces)/1e6, len(pe))
		return
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	out, n, err := collapseSound(raw, strings.ToLower(filepath.Ext(p)), filepath.Join(filepath.Dir(p), pieceDirName))
	if err != nil || n == 0 {
		t.Fatalf("not stored once: %d, %v", n, err)
	}
	if err := os.WriteFile(p, out, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("%s: %d bytes -> %d, %d pieces", p, len(raw), len(out), n)
}
