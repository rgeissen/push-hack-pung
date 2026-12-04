package main

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

func wrapTestClass() *livedevice.Class {
	return &livedevice.Class{UID: "X", Name: "Test Synth", Kind: livedevice.Instrument, Params: []livedevice.Param{
		{Name: "Algorithm", Key: "synth:engine", Type: "enum", Options: []string{"CSAW", "MORPH", "SINE"}, Default: 0.5},
		{Name: "Timbre", Key: "synth:timbre", Type: "float", Min: 0, Max: 1, Default: 0.25},
		{Name: "Voices", Key: "synth:voices", Type: "int", Min: 1, Max: 8, Default: 1},
		{Name: "", Type: livedevice.PadType},
		{Name: "Timbre", Key: "fx:timbre", Type: "float", Min: 0, Max: 1}, // (a name used twice)
		{Name: "", Type: livedevice.PadType},
	}}
}

// wrapParse: the patcher inside a device file, and its type code
func wrapParse(t *testing.T, data []byte) (map[string]any, string) {
	t.Helper()
	if len(data) < 32 || string(data[:4]) != "ampf" || string(data[12:16]) != "meta" || string(data[24:28]) != "ptch" {
		t.Fatalf("not a Max for Live device file: % x", data[:min(32, len(data))])
	}
	n := int(binary.LittleEndian.Uint32(data[28:32]))
	if 32+n != len(data) {
		t.Fatalf("the patcher's length says %d, the file holds %d", n, len(data)-32)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(strings.TrimRight(string(data[32:]), "\x00\n")), &doc); err != nil {
		t.Fatal(err)
	}
	return doc["patcher"].(map[string]any), string(data[8:12])
}

// A class's device for Live: one Live parameter for every named parameter, in the class's order and at
// its place in the plug-in; a list by its options' names; a name used twice told apart; the place that
// plays nothing given to the script as the mark; and every cord between boxes that exist.
func TestALiveWrapperDeclaresTheClass(t *testing.T) {
	c := wrapTestClass()
	data, n := wrapperDevice(c, 7720)
	if n != 4 {
		t.Fatalf("%d Live parameters, want 4 (the named ones)", n)
	}
	p, typ := wrapParse(t, data)
	if typ != "iiii" {
		t.Errorf("an instrument's device is typed %q", typ)
	}
	ids, vals, jsText := map[string]map[string]any{}, map[string]map[string]any{}, ""
	for _, b := range p["boxes"].([]any) {
		box := b.(map[string]any)["box"].(map[string]any)
		id := box["id"].(string)
		ids[id] = box
		if s, ok := box["saved_attribute_attributes"].(map[string]any); ok {
			vals[id] = s["valueof"].(map[string]any)
		}
		if id == "js" {
			jsText = box["text"].(string)
		}
	}
	if jsText != `js pungwrap.js "Test Synth" 6 instrument 7720 0` { // (the test class's id is no id: 0)
		t.Errorf("the script's arguments: %q", jsText)
	}
	// the Push's turns go to Pung as datagrams, through a box the script finds by name (face.go, serveFaceUDP)
	if u := ids["udp"]; u == nil || u["varname"] != "pungudp" || u["text"] != "udpsend 127.0.0.1 7720" {
		t.Errorf("the datagram box: %v", u)
	}
	for _, l := range p["lines"].([]any) {
		pl := l.(map[string]any)["patchline"].(map[string]any)
		for _, end := range []string{"source", "destination"} {
			if id := pl[end].([]any)[0].(string); ids[id] == nil {
				t.Errorf("a cord's %s is %q, which is no box", end, id)
			}
		}
	}
	long := map[string]bool{}
	for _, id := range []string{"p1", "p2", "p3", "p5"} {
		v := vals[id]
		if v == nil {
			t.Fatalf("no Live parameter at %s", id)
		}
		name := v["parameter_longname"].(string)
		if v["parameter_shortname"] != name {
			t.Errorf("%s: Live lists a parameter by its short name, which is %q", name, v["parameter_shortname"])
		}
		if long[name] {
			t.Errorf("the name %q is declared twice", name)
		}
		long[name] = true
	}
	if !long["Timbre"] || !long["Timbre 2"] {
		t.Errorf("a name used twice is not told apart: %v", long)
	}
	if e, _ := vals["p1"]["parameter_enum"].([]any); len(e) != 3 || e[1] != "MORPH" || vals["p1"]["parameter_initial"].([]any)[0] != 1.0 {
		t.Errorf("the list is not by its options, starting at its default: %v", vals["p1"])
	}
	if vals["p3"]["parameter_mmin"] != 1.0 || vals["p3"]["parameter_mmax"] != 8.0 {
		t.Errorf("a count's range: %v", vals["p3"])
	}
	if ids["p4"] != nil || ids["p6"] != nil {
		t.Error("a place that plays nothing became a Live parameter")
	}
	if ids["s"+"p1"]["text"] != "/ 2." {
		t.Errorf("a list of three goes to the plug-in as 0, 0.5, 1: %v", ids["sp1"]["text"])
	}
	// the kinds
	c.Kind = livedevice.Effect
	if d, _ := wrapperDevice(c, 7720); string(d[8:12]) != "aaaa" {
		t.Error("an audio effect's device is not typed as one")
	}
	c.Kind = livedevice.MIDI
	d, _ := wrapperDevice(c, 7720)
	if pm, ty := wrapParse(t, d); ty != "mmmm" || !strings.Contains(string(d), `"midiout"`) || pm == nil {
		t.Error("a MIDI device's device is not typed as one, or sends no MIDI on")
	}
}

// wrapAt: the writer as Pung's start runs it, with its note in tmp
func wrapAt(t *testing.T, dir, note string, cs []*livedevice.Class) (written int, kept []string, gone int) {
	t.Helper()
	n, kept, files, err := writeWrappers(dir, wroteBefore(dir, note), cs, 7720)
	if err != nil {
		t.Fatal(err)
	}
	return n, kept, sweepWrappers(dir, note, files)
}

// The devices are written with their script beside them, only where they changed.
func TestLiveWrappersAreWrittenOnlyWhereTheyChanged(t *testing.T) {
	tmp := t.TempDir()
	dir, note := filepath.Join(tmp, "Pung"), filepath.Join(tmp, "live-wrappers.json")
	cs := []*livedevice.Class{wrapTestClass()}
	if n, _, _ := wrapAt(t, dir, note, cs); n != 2 {
		t.Fatalf("first: %d files; want the device and the script", n)
	}
	for _, f := range []string{"Test Synth.amxd", wrapScriptN} {
		if fi, err := os.Stat(filepath.Join(dir, f)); err != nil || fi.Size() == 0 {
			t.Fatalf("%s: %v", f, err)
		}
	}
	if n, _, _ := wrapAt(t, dir, note, cs); n != 0 {
		t.Fatalf("nothing changed, and %d files were written again", n)
	}
	cs[0].Params[1].Name = "Tone"
	if n, _, _ := wrapAt(t, dir, note, cs); n != 1 {
		t.Fatalf("a renamed parameter rewrote %d files, want the one device", n)
	}
}

// A device the player changed (opened in Max, edited, saved in place) is not
// written over by the next Pung, nor is one that was there before Pung wrote
// any; one that is still what Pung wrote is renewed. (Until the review of
// 2026-12-03 an update replaced the player's edit without a word.)
func TestADeviceThePlayerChangedIsLeftAsItIs(t *testing.T) {
	tmp := t.TempDir()
	dir, note := filepath.Join(tmp, "Pung"), filepath.Join(tmp, "live-wrappers.json")
	a, b := wrapTestClass(), wrapTestClass()
	b.Name = "Second Synth"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// a file of that name that was the player's before Pung wrote anything
	if err := os.WriteFile(filepath.Join(dir, "Second Synth.amxd"), []byte("the player's own"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, kept, _ := wrapAt(t, dir, note, []*livedevice.Class{a, b}); len(kept) != 1 || kept[0] != "Second Synth.amxd" {
		t.Fatalf("left as they were: %v, want the player's Second Synth", kept)
	}
	// the player edits Pung's Test Synth
	edited := []byte("edited in Max")
	if err := os.WriteFile(filepath.Join(dir, "Test Synth.amxd"), edited, 0o644); err != nil {
		t.Fatal(err)
	}
	// an update changes both devices
	a.Params[1].Name, b.Params[1].Name = "Tone", "Tone"
	n, kept, gone := wrapAt(t, dir, note, []*livedevice.Class{a, b})
	if n != 0 || gone != 0 || len(kept) != 2 {
		t.Fatalf("written %d, removed %d, left %v: want nothing written, both left", n, gone, kept)
	}
	for f, want := range map[string]string{"Test Synth.amxd": "edited in Max", "Second Synth.amxd": "the player's own"} {
		if got, _ := os.ReadFile(filepath.Join(dir, f)); string(got) != want {
			t.Errorf("%s was written over", f)
		}
	}
	// and the instrument goes: the player's edit stays
	if _, _, gone := wrapAt(t, dir, note, nil); gone != 0 {
		t.Fatalf("%d of the player's devices removed with their instruments", gone)
	}
}

// An instrument that is no longer offered takes its device along, and only
// that: what the player put into the folder, or a device they changed, stays.
func TestADeviceGoesWithItsInstrumentAndNothingElseDoes(t *testing.T) {
	tmp := t.TempDir()
	dir, wrote := filepath.Join(tmp, "Pung"), filepath.Join(tmp, "live-wrappers.json")
	a, b, c := wrapTestClass(), wrapTestClass(), wrapTestClass()
	b.Name, c.Name = "Second Synth", "Third Synth"
	if _, _, gone := wrapAt(t, dir, wrote, []*livedevice.Class{a, b, c}); gone != 0 {
		t.Fatalf("the first writing removed %d files", gone)
	}
	// the player's own: a preset saved beside the devices, and a device changed by hand
	own := filepath.Join(dir, "My Sound.adv")
	if err := os.WriteFile(own, []byte("the player's"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Third Synth.amxd"), []byte("edited in Max"), 0o644); err != nil {
		t.Fatal(err)
	}
	// the second and the third instrument are removed from this Pung
	if _, _, gone := wrapAt(t, dir, wrote, []*livedevice.Class{a}); gone != 1 {
		t.Fatalf("%d devices removed, want the one Pung wrote and nobody changed", gone)
	}
	for f, want := range map[string]bool{"Test Synth.amxd": true, "Second Synth.amxd": false, "Third Synth.amxd": true, "My Sound.adv": true, wrapScriptN: true} {
		_, err := os.Stat(filepath.Join(dir, f))
		if (err == nil) != want {
			t.Errorf("%s: there %v, want %v", f, err == nil, want)
		}
	}
	// a note that names another folder (the User Library was moved) removes nothing there
	other := filepath.Join(tmp, "Elsewhere")
	if _, _, gone := wrapAt(t, other, wrote, []*livedevice.Class{b}); gone != 0 {
		t.Fatalf("a new folder lost %d files to the old folder's note", gone)
	}
	if _, err := os.Stat(filepath.Join(dir, "Test Synth.amxd")); err != nil {
		t.Error("the old folder's device went with the move")
	}
}

// The number Max's plug-in host knows a class by, as it printed them for a Pung's classes: on a Mac, and
// on a PC, where the host hashes the id in COM's byte order (Max's own list of the bundle named the
// Arpeggiator c09ff82a, and Braids was plugged by its number and read back, 2026-12-04).
func TestTheHostsNumberForAClass(t *testing.T) {
	for _, c := range []struct {
		uid      string
		mac, win int32
		name     string
	}{
		{"20DD8DC285806557267F6102BDCB4F6D", -1651657595, 1620152999, "Braids"},
		{"E16495CC06635E4B2935D99ADA9E7DBA", 584551090, -1063258070, "Arpeggiator Track"},
		{"70ADAF78E037F4ECDB8EBA1E16B891A9", -633721786, 0, "Freeverb"},
		{"F76CF1B3A84005FC9CC2EA5D5B6BE518", -2054649278, 0, "Xenia"},
	} {
		if got := wrapSubIDFor(c.uid, false); got != c.mac {
			t.Errorf("%s on a Mac: %d, the host says %d", c.name, got, c.mac)
		}
		if c.win != 0 {
			if got := wrapSubIDFor(c.uid, true); got != c.win {
				t.Errorf("%s on a PC: %d, the host says %d", c.name, got, c.win)
			}
		}
		if want := map[bool]int32{false: c.mac, true: c.win}[onWindows]; want != 0 && wrapSubID(c.uid) != want {
			t.Errorf("%s: this machine's number is not its host's", c.name)
		}
	}
}

// On a PC, Max for Live is found where Live's installer puts the Max it
// carries (C:\ProgramData\Ableton\Live 13 Suite\Resources\Max\Max.exe), and
// nowhere else; before 2026-12-04 only a Mac's Live was looked for, and a PC
// never offered the devices.
func TestMaxForLiveIsFoundWhereAPCsLiveKeepsIt(t *testing.T) {
	if !onWindows {
		t.Skip("a PC's places")
	}
	data := t.TempDir()
	t.Setenv("ProgramData", data)
	if maxForLive() {
		t.Fatal("found with no Live at all")
	}
	os.MkdirAll(filepath.Join(data, "Ableton", "Live 13 Suite", "Resources"), 0o755)
	if maxForLive() {
		t.Fatal("found in a Live that carries no Max")
	}
	max := filepath.Join(data, "Ableton", "Live 13 Suite", "Resources", "Max")
	os.MkdirAll(max, 0o755)
	os.WriteFile(filepath.Join(max, "Max.exe"), nil, 0o755)
	if !maxForLive() {
		t.Fatalf("not found in %s", max)
	}
}
