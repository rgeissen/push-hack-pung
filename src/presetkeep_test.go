package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// presetFile: a file and its time, as a player's preset is
func presetFile(t *testing.T, p, body string, at time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
}

func readBody(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("%s: %v", p, err)
	}
	return string(b)
}

// installerSwap: what the Pung Installer does on a Mac or a PC (installer/mac_darwin.go installMac): the running
// program's folder put aside as .app-old, a new one unpacked in its place (no presets/ in a package)
func installerSwap(t *testing.T, sup string) {
	t.Helper()
	app, old := filepath.Join(sup, "app"), filepath.Join(sup, ".app-old")
	if err := os.RemoveAll(old); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(app, old); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(app, "modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(app, "pung"), []byte("new program"), 0o755) //nolint:errcheck
}

// An update keeps the player's presets on a computer: the Pung after it takes them over from the program's folder
// the installer put aside, keeps them in the data folder, and the installer removing what it put aside takes
// nothing of them - at this update and at every one after it. Pung's records follow them; what an update had taken
// before (and the first tier counted as taken away by the player) comes again from the player's other Pungs.
func TestAnUpdateKeepsThePlayersPresetsOnAComputer(t *testing.T) {
	sup := t.TempDir() // (~/Library/Application Support/Pung: the data folder, the program's folder inside it)
	app, store := filepath.Join(sup, "app"), filepath.Join(sup, "presets")
	at := time.Date(2026, 12, 1, 10, 0, 0, 123456700, time.UTC) // (in 100 ns steps: what NTFS keeps)
	// the Pung of before kept them in the program's folder
	presetFile(t, filepath.Join(app, "presets", "vivace", "Creamy Pad.json"), `{"name":"Creamy Pad"}`, at)
	presetFile(t, filepath.Join(app, "presets", "vivace", ".pung"), `{"favourites":["Creamy Pad"]}`, at)
	presetFile(t, filepath.Join(app, "presets", "braids", "My Kit.json"), `{"name":"My Kit"}`, at)
	// what that Pung had recorded of them, by their path
	oldPad := filepath.Join(app, "presets", "vivace", "Creamy Pad.json")
	nanos := "1796769658332985947" // (a time in nanoseconds: more than a float holds)
	presetFile(t, filepath.Join(sup, "peer", "hashes.json"), `{`+mustJSON(oldPad)+`:{"s":21,"m":`+nanos+`,"h":"ab","v":3}}`, at)
	presetFile(t, filepath.Join(sup, "network", "sums.json"), `{"v3|`+jsonInner(oldPad)+`|21|`+nanos+`":{"id":"cd"}}`, at)
	presetFile(t, filepath.Join(sup, "network", "taken.json"), `{"preset/cd":{"path":`+mustJSON(oldPad)+`,"name":"Creamy Pad"}}`, at)
	presetFile(t, filepath.Join(sup, "network", "held", "preset", "cd.json"), `{"copy":`+mustJSON(oldPad)+`}`, at)
	// the first tier remembers three of them: two here, one an earlier update took (Lost Lead), and a stack
	known := map[string]shareFile{
		"presets/vivace/aa": {Module: ownPresets, Path: "vivace", Name: "Creamy Pad.json", Sha: "aa"},
		"presets/braids/bb": {Module: ownPresets, Path: "braids", Name: "My Kit.json", Sha: "bb"},
		"presets/vivace/cc": {Module: ownPresets, Path: "vivace", Name: "Lost Lead.json", Sha: "cc"},
		"stacks/stacks/dd":  {Module: "stacks", Path: "stacks", Name: "Gone By Hand.json", Sha: "dd"},
		"ostirus/roms/ee":   {Module: "ostirus", Path: "roms", Name: "fw.bin", Sha: "ee"},
	}
	kb, _ := json.Marshal(known)
	presetFile(t, filepath.Join(sup, "peer", "known.json"), string(kb), at)

	// an update: the installer puts the program aside, the new Pung starts
	installerSwap(t, sup)
	got := keepPresets(app, sup, linkPresets)
	if got != store {
		t.Fatalf("the store is %s, want %s", got, store)
	}
	if !presetsLinked(filepath.Join(app, "presets"), store) {
		t.Fatal("the program's presets/ does not lead to the store")
	}
	for _, f := range []string{"vivace/Creamy Pad.json", "vivace/.pung", "braids/My Kit.json"} {
		p := filepath.Join(store, f)
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatalf("%s did not come over: %v", f, err)
		}
		if !fi.ModTime().Equal(at) {
			t.Errorf("%s came with another time: %v", f, fi.ModTime())
		}
	}
	// a module writing where a Move has its presets (/data/UserData/schwung/presets, the program's folder here)
	presetFile(t, filepath.Join(app, "presets", "tablor", "Saved In The Module.json"), `{}`, at)
	if _, err := os.Stat(filepath.Join(store, "tablor", "Saved In The Module.json")); err != nil {
		t.Fatal("a module's own save did not land in the store")
	}
	// the records follow, numbers as they were
	newPad := filepath.Join(store, "vivace", "Creamy Pad.json")
	for _, f := range []string{"peer/hashes.json", "network/sums.json", "network/taken.json", "network/held/preset/cd.json"} {
		s := readBody(t, filepath.Join(sup, f))
		if strings.Contains(s, jsonInner(oldPad)) || !strings.Contains(s, jsonInner(newPad)) {
			t.Errorf("%s still names the old place: %s", f, s)
		}
	}
	if s := readBody(t, filepath.Join(sup, "peer", "hashes.json")); !strings.Contains(s, nanos) {
		t.Errorf("a time in nanoseconds was changed: %s", s)
	}
	// what an update took comes again; what the player took away and was not a preset stays away
	var after map[string]shareFile
	json.Unmarshal([]byte(readBody(t, filepath.Join(sup, "peer", "known.json"))), &after) //nolint:errcheck
	if _, ok := after["presets/vivace/cc"]; ok {
		t.Error("a preset an update took is still counted as taken away by the player")
	}
	for _, k := range []string{"presets/vivace/aa", "presets/braids/bb", "stacks/stacks/dd", "ostirus/roms/ee"} {
		if _, ok := after[k]; !ok {
			t.Errorf("%s was forgotten", k)
		}
	}

	// the installer removes what it put aside once the new Pung answers: the presets stay
	if err := os.RemoveAll(filepath.Join(sup, ".app-old")); err != nil {
		t.Fatal(err)
	}
	if readBody(t, newPad) != `{"name":"Creamy Pad"}` {
		t.Fatal("removing the old program's folder took the presets")
	}

	// the next update, and the one after: the link goes aside with the program, a new one is made, nothing is lost
	for i := 0; i < 2; i++ {
		installerSwap(t, sup)
		if got := keepPresets(app, sup, linkPresets); got != store {
			t.Fatalf("update %d: the store is %s", i+2, got)
		}
		if err := os.RemoveAll(filepath.Join(sup, ".app-old")); err != nil {
			t.Fatal(err)
		}
		for _, f := range []string{"vivace/Creamy Pad.json", "braids/My Kit.json", "tablor/Saved In The Module.json"} {
			if _, err := os.Stat(filepath.Join(store, f)); err != nil {
				t.Fatalf("update %d took %s", i+2, f)
			}
		}
		if !presetsLinked(filepath.Join(app, "presets"), store) {
			t.Fatalf("update %d: the program's presets/ does not lead to the store", i+2)
		}
	}
	// a probe reads the same store; a start with nothing to do changes nothing
	if presetsWhere(app, sup) != store {
		t.Fatal("a probe finds another store")
	}
	if got := keepPresets(app, sup, linkPresets); got != store {
		t.Fatal("a start with nothing to move answered another store")
	}
}

// What the player deleted stays deleted over an update, and the one after it: the store is where it was, so what is
// missing there was not taken by an update. (Until 0.22.2 each update forgot it, and it came back from the player's
// other Pungs: two Macs and a PC, 2026-12-31.)
func TestWhatThePlayerDeletedStaysDeletedOverAnUpdate(t *testing.T) {
	sup := t.TempDir()
	app, store := filepath.Join(sup, "app"), filepath.Join(sup, "presets")
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	os.MkdirAll(app, 0o755) //nolint:errcheck
	keepPresets(app, sup, linkPresets)
	presetFile(t, filepath.Join(store, "braids", "Stays.json"), `{"name":"Stays"}`, at)
	known := map[string]shareFile{
		"presets/braids/aa": {Module: ownPresets, Path: "braids", Name: "Stays.json", Sha: "aa"},
		"presets/braids/bb": {Module: ownPresets, Path: "braids", Name: "Deleted.json", Sha: "bb"},
	}
	kb, _ := json.Marshal(known)
	file := filepath.Join(sup, "peer", "known.json")
	presetFile(t, file, string(kb), at)
	for i := 1; i <= 2; i++ {
		installerSwap(t, sup)
		if got := keepPresets(app, sup, linkPresets); got != store {
			t.Fatalf("update %d: the store is %s", i, got)
		}
		var after map[string]shareFile
		json.Unmarshal([]byte(readBody(t, file)), &after) //nolint:errcheck
		if _, ok := after["presets/braids/bb"]; !ok {
			t.Fatalf("update %d forgot what the player had deleted: it comes back from their other Pungs", i)
		}
		// (once the new Pung answers, the installer removes the old program)
		if err := os.RemoveAll(filepath.Join(sup, ".app-old")); err != nil {
			t.Fatal(err)
		}
	}
}

// Where the program's folder cannot be made to lead to the store, nothing is lost either: the store stays where it
// was, with what it held, and what the installer put aside is carried into it. A preset already in the store is
// never replaced by one of the same name from the program's folder.
func TestPresetsStayWhereTheyWereWhenNoLinkCanBeMade(t *testing.T) {
	sup := t.TempDir()
	app := filepath.Join(sup, "app")
	at := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	presetFile(t, filepath.Join(app, "presets", "vivace", "Old.json"), `old`, at)
	installerSwap(t, sup)
	presetFile(t, filepath.Join(app, "presets", "vivace", "Here.json"), `here`, at) // (a module wrote one already)
	refused := func(link, target string) error { return errors.New("not on this disk") }
	got := keepPresets(app, sup, refused)
	if got != filepath.Join(app, "presets") {
		t.Fatalf("without a link the store is %s", got)
	}
	if readBody(t, filepath.Join(got, "vivace", "Here.json")) != "here" || readBody(t, filepath.Join(got, "vivace", "Old.json")) != "old" {
		t.Fatal("without a link the presets were not all kept in the program's folder")
	}
	if !realDir(got) {
		t.Fatal("the program's presets/ is not a folder of its own any more")
	}

	// a name in both: the store's stays, and the other comes beside it
	sup2 := t.TempDir()
	app2 := filepath.Join(sup2, "app")
	presetFile(t, filepath.Join(app2, "presets", "braids", "Same.json"), `from the program's folder`, at)
	presetFile(t, filepath.Join(sup2, "presets", "braids", "Same.json"), `the store's`, at)
	if got := keepPresets(app2, sup2, linkPresets); got != filepath.Join(sup2, "presets") {
		t.Fatalf("the store is %s", got)
	}
	if readBody(t, filepath.Join(sup2, "presets", "braids", "Same.json")) != "the store's" {
		t.Fatal("a preset in the store was replaced")
	}
	if readBody(t, filepath.Join(sup2, "presets", "braids", "Same (2).json")) != "from the program's folder" {
		t.Fatal("the program's folder's file of the same name was lost")
	}
}

func mustJSON(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
