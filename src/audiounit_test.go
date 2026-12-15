package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// a project saves an Audio Unit by its type and its code: two instruments of
// one type with one code would be one instrument to every host. The code is
// made from the class's identifier, so this is known for every module the
// registry names before any of them is released.
func TestEveryAudioUnitHasACodeOfItsOwn(t *testing.T) {
	r, err := builtinRegistry()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	n := 0
	for module, kinds := range r.Modules {
		for kind := range kinds {
			typ := auType(kind)
			if typ == "" {
				continue
			}
			code := auCode(livedevice.ClassUID(contractNamespace, kind, module))
			if len(code) != 4 || code[0] < 'A' || code[0] > 'Z' {
				t.Fatalf("%s (%s): the code %q is not four characters that begin with a capital", module, kind, code)
			}
			if other, taken := seen[typ+code]; taken {
				t.Errorf("%s and %s are both the Audio Unit %s %s: name the one that came later in auCodeOverride, with a code of its own", other, module, typ, code)
			}
			seen[typ+code] = module
			n++
		}
	}
	if n < 100 {
		t.Fatalf("only %d classes read from the registry", n)
	}
}

// the codes projects were saved with: a change to how a code is made would
// leave every such project without its instruments
func TestAnAudioUnitsCodeIsForGood(t *testing.T) {
	for _, c := range []struct{ kind, module, code string }{
		{livedevice.Instrument, "braids", "Alzy"},
		{livedevice.Effect, "freeverb", "Mqt4"},
		{livedevice.MIDI, "arp", "QIqF"},
		{livedevice.MIDI, "chord", "PMJ1"},
		{livedevice.Instrument, "vivace", "Q3u4"},
	} {
		if got := auCode(livedevice.ClassUID(contractNamespace, c.kind, c.module)); got != c.code {
			t.Errorf("%s: its code is %q, and projects were saved with %q", c.module, got, c.code)
		}
	}
	if auManufacturer != "Pung" {
		t.Errorf("the manufacturer is %q: projects were saved with Pung", auManufacturer)
	}
}

func auTestClass(kind, ref, name string) *livedevice.Class {
	return &livedevice.Class{UID: livedevice.ClassUID(contractNamespace, kind, ref), Name: name, Kind: kind, Ref: ref}
}

// only the Set contract's devices become Audio Units, each of its own type
func TestOnlyTheContractsDevicesBecomeAudioUnits(t *testing.T) {
	old := &livedevice.Class{UID: livedevice.ClassUID("pung", livedevice.Instrument, "braids"), Name: "Braids (old)", Kind: livedevice.Instrument, Ref: "braids"}
	units := auUnits([]*livedevice.Class{
		auTestClass(livedevice.Instrument, "braids", "Braids"), old, nil,
		auTestClass(livedevice.Effect, "freeverb", "Freeverb"),
		auTestClass(livedevice.MIDI, "arp", "Arpeggiator Track"),
	})
	got := map[string]string{}
	for _, u := range units {
		got[u.Name] = u.Type
	}
	want := map[string]string{"Braids": "aumu", "Freeverb": "aufx", "Arpeggiator Track": "aumi"}
	if len(got) != len(want) {
		t.Fatalf("the units are %v, want %v", got, want)
	}
	for name, typ := range want {
		if got[name] != typ {
			t.Errorf("%s is %q, want %q", name, got[name], typ)
		}
	}
}

// a component is written once and then left alone (a host validates an Audio
// Unit again when its component changes); a renamed instrument's component
// moves with its name; one whose class is gone is taken away; and nothing in
// the folder that is not Pung's is touched.
func TestAudioUnitsAreWrittenOnceAndKept(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(t.TempDir(), auEntryName)
	if err := os.WriteFile(src, []byte("the entry"), 0o755); err != nil {
		t.Fatal(err)
	}
	signed := 0
	was := auSign
	auSign = func(string) error { signed++; return nil }
	defer func() { auSign = was }()

	foreign := filepath.Join(dir, "Somebody Else.component", "Contents")
	os.MkdirAll(foreign, 0o755)
	os.WriteFile(filepath.Join(foreign, "Info.plist"), []byte("<key>CFBundleIdentifier</key>\n<string>com.else.synth</string>"), 0o644)

	braids, verb := auTestClass(livedevice.Instrument, "braids", "Braids"), auTestClass(livedevice.Effect, "freeverb", "Freeverb")
	vst3 := "/Users/x/Library/Application Support/Pung/audiounit/PungAudioUnit.bundle" // (the wrapper's place)
	wrote, removed, err := writeAudioUnits(dir, src, vst3, auUnits([]*livedevice.Class{braids, verb}))
	if err != nil || wrote != 2 || removed != 0 || signed != 2 {
		t.Fatalf("the first time: wrote %d, removed %d, signed %d, %v: want 2, 0, 2", wrote, removed, signed, err)
	}
	plist, err := os.ReadFile(filepath.Join(dir, "Pung Braids.component", "Contents", "Info.plist"))
	if err != nil {
		t.Fatal(err)
	}
	for _, need := range []string{"<string>aumu</string>", "<string>" + auCode(braids.UID) + "</string>", "<string>Pung</string>", "<string>Pung: Braids</string>",
		"<key>Pung Wrapper</key>\n\t<string>" + vst3 + "</string>", "<string>" + auBundlePrefix + braids.UID + "</string>", "<string>PungAudioUnitFactory</string>", "<key>sandboxSafe</key>\n\t\t\t<false/>"} {
		if !strings.Contains(string(plist), need) {
			t.Errorf("the component's Info.plist lacks %s", need)
		}
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "Pung Braids.component", "Contents", "MacOS", auExecutable)); string(raw) != "the entry" {
		t.Errorf("the component's binary is %q", raw)
	}

	// again, with nothing changed: nothing is written, nothing signed
	wrote, removed, err = writeAudioUnits(dir, src, vst3, auUnits([]*livedevice.Class{braids, verb}))
	if err != nil || wrote != 0 || removed != 0 || signed != 2 {
		t.Fatalf("the second time: wrote %d, removed %d, signed %d, %v: want nothing", wrote, removed, signed, err)
	}

	// Braids is renamed and Freeverb is gone
	braids.Name = "Braids & Co / 2"
	wrote, removed, err = writeAudioUnits(dir, src, vst3, auUnits([]*livedevice.Class{braids}))
	if err != nil || wrote != 1 || removed != 2 {
		t.Fatalf("after a rename and a removal: wrote %d, removed %d, %v: want 1 and 2", wrote, removed, err)
	}
	left, _ := os.ReadDir(dir)
	var names []string
	for _, e := range left {
		names = append(names, e.Name())
	}
	if strings.Join(names, "|") != "Pung Braids & Co 2.component|Somebody Else.component" {
		t.Errorf("the folder holds %v", names)
	}

	// a new entry: every component takes it
	os.WriteFile(src, []byte("a newer entry"), 0o755)
	if wrote, _, err = writeAudioUnits(dir, src, vst3, auUnits([]*livedevice.Class{braids})); err != nil || wrote != 1 {
		t.Fatalf("after a new entry: wrote %d, %v: want 1", wrote, err)
	}
}

// a whole start's worth: the wrapper in Pung's data names every unit's class
// by type and code and the plugin's place; a new instrument or a new wrapper
// changes the wrapper's bundle and leaves every component that stood as it was
func TestANewInstrumentLeavesTheOthersComponentsAlone(t *testing.T) {
	dir, base, data := t.TempDir(), t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(base, auSourceName), []byte("the wrapper"), 0o755)
	os.WriteFile(filepath.Join(base, auEntryName), []byte("the entry"), 0o755)
	var signed []string
	was := auSign
	auSign = func(root string) error { signed = append(signed, filepath.Base(root)); return nil }
	defer func() { auSign = was }()

	braids, verb := auTestClass(livedevice.Instrument, "braids", "Braids"), auTestClass(livedevice.Effect, "freeverb", "Freeverb")
	installAudioUnits(dir, base, data, "/v", []*livedevice.Class{braids})
	if strings.Join(signed, "|") != "PungAudioUnit.bundle|Pung Braids.component" {
		t.Fatalf("the first start signed %v", signed)
	}
	plist, _ := os.ReadFile(filepath.Join(data, "audiounit", "PungAudioUnit.bundle", "Contents", "Info.plist"))
	for _, need := range []string{"<key>aumu" + auCode(braids.UID) + "</key>\n\t\t<string>" + braids.UID + "</string>", "<key>VST3 Plug-in</key>\n\t<string>/v/Pung.vst3</string>"} {
		if !strings.Contains(string(plist), need) {
			t.Errorf("the wrapper's Info.plist lacks %s", need)
		}
	}
	component, _ := os.ReadFile(filepath.Join(dir, "Pung Braids.component", "Contents", "Info.plist"))
	if strings.Contains(string(component), "Pung Classes") || strings.Contains(string(component), "VST3 Plug-in") {
		t.Errorf("a component names what only the wrapper knows: it would change with every instrument")
	}

	signed = nil
	installAudioUnits(dir, base, data, "/v", []*livedevice.Class{braids, verb}) // Freeverb is installed
	if strings.Join(signed, "|") != "PungAudioUnit.bundle|Pung Freeverb.component" {
		t.Errorf("a new instrument signed %v: Braids' component is to stay as it was", signed)
	}
	signed = nil
	os.WriteFile(filepath.Join(base, auSourceName), []byte("a newer wrapper"), 0o755) // a new Pung
	installAudioUnits(dir, base, data, "/v", []*livedevice.Class{braids, verb})
	if strings.Join(signed, "|") != "PungAudioUnit.bundle" {
		t.Errorf("a new wrapper signed %v: no component is to change", signed)
	}

	// a Pung without the two files beside it writes nothing and takes nothing away
	signed = nil
	installAudioUnits(dir, t.TempDir(), data, "/v", nil)
	if left, _ := os.ReadDir(dir); len(signed) != 0 || len(left) != 2 {
		t.Errorf("a Pung built without the Audio Unit changed the folder: signed %v, %d components left", signed, len(left))
	}
}

// a Pung that was given a plugin folder of its own (a check, a stand-in, one
// run by hand) puts nothing into the player's Components folder
func TestAPungWithItsOwnPluginFolderWritesNoAudioUnits(t *testing.T) {
	if got := audioUnitDir("", filepath.Join(t.TempDir(), "vst3")); got != "" {
		t.Errorf("a Pung with a plugin folder of its own would write Audio Units to %q", got)
	}
	if got := audioUnitDir("/tmp/au", filepath.Join(t.TempDir(), "vst3")); got != "/tmp/au" {
		t.Errorf("a folder named with -au-dir is not taken: %q", got)
	}
	if def := defaultAUDir(); def != "" {
		if got := audioUnitDir("", defaultVST3Dir()); got != def {
			t.Errorf("a Pung in the player's own plugin folder writes to %q, want %q", got, def)
		}
	} else if got := audioUnitDir("", defaultVST3Dir()); got != "" {
		t.Errorf("where there are no Audio Units, one would be written to %q", got)
	}
}
