package main

// rackstack_test.go: a rack saved and opened as a stack (rackstack.go).
//
// No modules and no audio device here: what is tested is the stack itself -
// its shape, that it is a project's stack and not Live's, that a rack comes
// back as the rack that was saved, and that a name can never be a path.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

const testDeviceState = `{"pung_device":1,"midi_fx":0,"out_ch":0,` +
	`"chain":{"synth":{"module":"braids","config":{"state":{"timbre":0.5}}},` +
	`"audio_fx":[{"type":"verb","params":{"state":{"size":0.8}}}]},` +
	`"sound":{"source":"user","name":"Fat pad"}}`

// a rack with two chains, a master effect and settings of its own
func testRackWithChains(t *testing.T) *rack {
	t.Helper()
	r := testRack(t)
	a, err := r.addChain("")
	if err != nil {
		t.Fatal(err)
	}
	r.addDevice(a.ID, "braids", "instrument") //nolint:errcheck
	r.addDevice(a.ID, "chord", "midi_fx")     //nolint:errcheck
	r.addDevice(a.ID, "verb", "audio_fx")     //nolint:errcheck
	r.setChain(a.ID, rackChainSet{Name: ps("Low pad"), Channel: p(2), KeyLo: p(36), KeyHi: p(59),
		Transpose: p(-12), GainDB: pf(-4.5), Pan: pf(-0.25), Mute: pb(true)}) //nolint:errcheck
	b, _ := r.addChain("")
	r.addDevice(b.ID, "obxd", "instrument") //nolint:errcheck
	r.setChain(b.ID, rackChainSet{Name: ps("Lead"), Channel: p(5), KeyLo: p(60), KeyHi: p(96),
		VelLo: p(40), VelHi: p(120), Solo: pb(true)}) //nolint:errcheck
	r.addDevice(0, "limiter", "audio_fx") //nolint:errcheck
	r.masterGain, r.limiter, r.tempo = -2, true, 96
	r.device, r.frames, r.on = 9, 256, false
	return r
}

func TestRackIsAProjectsStack(t *testing.T) {
	r := testRackWithChains(t)
	st := r.stackNow()
	if st.Format != setStackFormat {
		t.Fatalf("a stack of format %d, not a project's (%d)", st.Format, setStackFormat)
	}
	if st.Host["kind"] != "rack" {
		t.Fatalf("the host says %q", st.Host["kind"])
	}
	if st.Rack == nil || len(st.Rack.Chains) != 2 {
		t.Fatalf("the rack part holds %v", st.Rack)
	}
	// the chains are the rack's, in the rack's order
	if st.Rack.Chains[0].Name != "Low pad" || st.Rack.Chains[0].Channel != 2 ||
		st.Rack.Chains[0].KeyLo != 36 || st.Rack.Chains[0].KeyHi != 59 ||
		st.Rack.Chains[0].Transpose != -12 || st.Rack.Chains[0].GainDB != -4.5 ||
		st.Rack.Chains[0].Pan != -0.25 || !st.Rack.Chains[0].Mute {
		t.Fatalf("the first chain went in as %+v", st.Rack.Chains[0])
	}
	if !st.Rack.Chains[1].Solo || st.Rack.Chains[1].VelLo != 40 || st.Rack.Chains[1].VelHi != 120 {
		t.Fatalf("the second chain went in as %+v", st.Rack.Chains[1])
	}
	if st.Rack.MasterGain != -2 || !st.Rack.Limiter || st.Rack.Tempo != 96 {
		t.Fatalf("the master went in as %+v", st.Rack)
	}
	// every device is an entry that says where it stands
	if len(st.Entries) != 5 {
		t.Fatalf("%d devices in the stack", len(st.Entries))
	}
	want := []struct {
		module, kind string
		chain, index int
	}{
		{"chord", "midi_fx", 0, 0}, {"braids", "instrument", 0, 1}, {"verb", "audio_fx", 0, 2},
		{"obxd", "instrument", 1, 0}, {"limiter", "audio_fx", -1, 0},
	}
	for i, w := range want {
		e := st.Entries[i]
		if e.Rack == nil {
			t.Fatalf("entry %d has no place in the rack", i)
		}
		if e.Module != w.module || e.Rack.Kind != w.kind || e.Rack.Chain != w.chain || e.Rack.Index != w.index {
			t.Fatalf("entry %d is %s %s at %d/%d, wanted %s %s at %d/%d", i,
				e.Module, e.Rack.Kind, e.Rack.Chain, e.Rack.Index, w.module, w.kind, w.chain, w.index)
		}
		if e.Live != nil {
			t.Fatalf("entry %d names a place in Live", i)
		}
		if e.Patch == nil || len(e.Patch.Modules) == 0 || e.Patch.Modules[0].ID != w.module {
			t.Fatalf("entry %d carries no patch of its own: %+v", i, e.Patch)
		}
	}
	// and the kinds are the words every host's stack uses
	if st.Entries[0].Device != "midi" || st.Entries[1].Device != "instrument" || st.Entries[2].Device != "effect" {
		t.Fatalf("the kinds are %q %q %q", st.Entries[0].Device, st.Entries[1].Device, st.Entries[2].Device)
	}
}

// a stack is what is played, not what it is played on: the audio device and
// its block stay this deployment's own.
func TestRackStackCarriesNoMachine(t *testing.T) {
	r := testRackWithChains(t)
	b, err := json.Marshal(r.stackNow())
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{`"frames"`, `"audio"`, `"latency_ms"`, `"on":`} {
		if strings.Contains(string(b), word) {
			t.Fatalf("the stack carries %s: %s", word, string(b))
		}
	}
}

func TestRackSavesAndOpensAgain(t *testing.T) {
	r := testRackWithChains(t)
	name, err := r.saveAs("Night rack")
	if err != nil {
		t.Fatal(err)
	}
	if name != "Night rack" || r.name != "Night rack" {
		t.Fatalf("saved as %q, the rack is called %q", name, r.name)
	}
	if _, err := os.Stat(filepath.Join(r.dir, rackStackDir, "Night rack.json")); err != nil {
		t.Fatalf("nothing was written: %v", err)
	}

	// the rack is played on: a chain goes, the master is turned down
	if err := r.removeChain(r.chains[1].ID); err != nil {
		t.Fatal(err)
	}
	r.masterGain = -12
	if _, err := r.addChain(""); err != nil {
		t.Fatal(err)
	}

	// and the night's rack is opened again
	st, err := r.readSaved("Night rack")
	if err != nil {
		t.Fatal(err)
	}
	took, err := r.takeStack(st)
	if err != nil {
		t.Fatal(err)
	}
	if took.Chains != 2 || took.Devices != 4 {
		t.Fatalf("it came back as %d chains and %d devices", took.Chains, took.Devices)
	}
	if len(took.Left) != 0 {
		t.Fatalf("something did not fit: %v", took.Left)
	}
	if r.name != "Night rack" || r.masterGain != -2 || r.tempo != 96 {
		t.Fatalf("the rack came back as %q, master %v, tempo %v", r.name, r.masterGain, r.tempo)
	}
	if len(r.chains) != 2 || len(r.master) != 1 {
		t.Fatalf("%d chains and %d master devices came back", len(r.chains), len(r.master))
	}
	a := r.chains[0]
	if a.Name != "Low pad" || a.Channel != 2 || a.KeyLo != 36 || a.KeyHi != 59 || a.Transpose != -12 ||
		a.GainDB != -4.5 || a.Pan != -0.25 || !a.Mute {
		t.Fatalf("the first chain came back as %+v", a)
	}
	if !r.chains[1].Solo || r.chains[1].VelLo != 40 || r.chains[1].VelHi != 120 {
		t.Fatalf("the second chain came back as %+v", r.chains[1])
	}
	kinds := []string{}
	mods := []string{}
	for _, rd := range a.Devices {
		kinds = append(kinds, rd.Kind)
		mods = append(mods, rd.Module)
	}
	if strings.Join(kinds, ",") != "midi_fx,instrument,audio_fx" {
		t.Fatalf("the chain came back in the order %v", kinds)
	}
	if strings.Join(mods, ",") != "chord,braids,verb" {
		t.Fatalf("the chain came back holding %v", mods)
	}
	// the ids are new, and no two devices share one
	seen := map[int]bool{}
	for _, c := range r.chains {
		for _, rd := range c.Devices {
			if seen[rd.ID] {
				t.Fatalf("two devices with the id %d", rd.ID)
			}
			seen[rd.ID] = true
		}
	}
	// no module is installed in this test, so the rack says which it could not lay out
	if len(took.Missing) == 0 {
		t.Fatal("it did not say that the modules are not installed here")
	}
}

// a device's sound and its module's own state travel in the patch, as they
// do in a Set's stack.
func TestRackStackCarriesWhatADeviceHolds(t *testing.T) {
	r := testRack(t)
	c, _ := r.addChain("")
	rd, err := r.addDevice(c.ID, "braids", "instrument")
	if err != nil {
		t.Fatal(err)
	}
	rd.State = json.RawMessage(testDeviceState)
	rd.Sound = "Fat pad"
	st := r.stackNow()
	if len(st.Entries) != 1 || st.Entries[0].Patch == nil {
		t.Fatalf("the device is not in the stack: %+v", st.Entries)
	}
	p := st.Entries[0].Patch
	if p.Sound != "Fat pad" || p.Name != "Fat pad" {
		t.Fatalf("the sound came through as %q / %q", p.Sound, p.Name)
	}
	var found *stackModule
	for i := range p.Modules {
		if p.Modules[i].ID == "braids" {
			found = &p.Modules[i]
		}
	}
	if found == nil {
		t.Fatalf("the module is not in the patch: %+v", p.Modules)
	}
	if found.Role != "synth" || !strings.Contains(string(found.State), "timbre") {
		t.Fatalf("the module's own state did not travel: %+v", found)
	}
	// the audio effect the device holds is in the patch too
	if len(p.Modules) != 2 || p.Modules[1].ID != "verb" {
		t.Fatalf("the patch holds %+v", p.Modules)
	}
}

func TestRackRefusesAStackThatIsNotARack(t *testing.T) {
	r := testRackWithChains(t)
	if _, err := r.takeStack(nil); err == nil {
		t.Fatal("it took nothing at all")
	}
	if _, err := r.takeStack(&setStack{Format: 1, Rack: &rackLayout{}}); err == nil {
		t.Fatal("it took a patch as a project's stack")
	}
	// a Set's stack with no device in it: nothing to make chains of (one that has devices opens, each
	// track a chain: setkeep_test.go)
	if _, err := r.takeStack(&setStack{Format: setStackFormat, Host: map[string]string{"kind": "live"}}); err == nil {
		t.Fatal("it took an empty Set's stack as a rack")
	}
	// more chains than a rack holds
	many := &setStack{Format: setStackFormat, Rack: &rackLayout{}}
	for i := 0; i <= rackMaxChains; i++ {
		many.Rack.Chains = append(many.Rack.Chains, rackChainDoc{})
	}
	if _, err := r.takeStack(many); err == nil {
		t.Fatalf("it took %d chains", len(many.Rack.Chains))
	}
	// and the rack it had is still the rack it had
	if len(r.chains) != 2 {
		t.Fatalf("%d chains survived", len(r.chains))
	}
}

// a hand-edited file that puts more in a chain than a chain holds: what
// does not fit is left out and named, never silently dropped.
func TestRackLeavesOutWhatDoesNotFit(t *testing.T) {
	r := testRack(t)
	st := &setStack{Format: setStackFormat, Rack: &rackLayout{Chains: []rackChainDoc{{Name: "One", Channel: -1, Source: -1, KeyHi: 127, VelLo: 1, VelHi: 127}}}}
	for i := 0; i < 2; i++ {
		st.Entries = append(st.Entries, stackEntry{Device: "instrument", Module: "braids",
			Rack: &rackPlace{Chain: 0, Index: i, Kind: "instrument"}})
	}
	st.Entries = append(st.Entries, stackEntry{Device: "instrument", Module: "obxd",
		Rack: &rackPlace{Chain: 7, Index: 0, Kind: "instrument"}})
	took, err := r.takeStack(st)
	if err != nil {
		t.Fatal(err)
	}
	if took.Devices != 1 || len(took.Left) != 2 {
		t.Fatalf("%d devices went in, %v were left", took.Devices, took.Left)
	}
	if len(r.chains) != 1 || len(r.chains[0].Devices) != 1 {
		t.Fatalf("the rack holds %d chains", len(r.chains))
	}
}

func TestSavedRacksAreListed(t *testing.T) {
	r := testRackWithChains(t)
	if _, err := r.saveAs("Night rack"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.saveAs("Two pianos"); err != nil {
		t.Fatal(err)
	}
	list := r.savedList()
	if len(list) != 2 {
		t.Fatalf("%d racks are kept: %+v", len(list), list)
	}
	names := []string{}
	for _, m := range list {
		names = append(names, m["name"].(string))
		if m["chains"].(int) != 2 || m["devices"].(int) != 5 {
			t.Fatalf("%v is listed as %v chains and %v devices", m["name"], m["chains"], m["devices"])
		}
		if inst, ok := m["instruments"].([]string); !ok || len(inst) != 2 {
			t.Fatalf("%v lists its instruments as %v", m["name"], m["instruments"])
		}
	}
	if !strings.Contains(strings.Join(names, ","), "Night rack") || !strings.Contains(strings.Join(names, ","), "Two pianos") {
		t.Fatalf("the racks are listed as %v", names)
	}
	if err := r.removeSaved("Night rack"); err != nil {
		t.Fatal(err)
	}
	if len(r.savedList()) != 1 {
		t.Fatal("it is still kept")
	}
	if err := r.removeSaved("Night rack"); err == nil {
		t.Fatal("it was removed twice")
	}
}

// a name is a name, never a path: the player types it.
func TestARacksNameIsNeverAPath(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"Night rack", "Night rack"},
		{"  Two pianos  ", "Two pianos"},
		{"../../etc/passwd", "etc-passwd"},
		{"/data/../x", "data-..-x"},
		{"rack/with/slashes", "rack-with-slashes"},
		{"Ben's rack (2)", "Ben's rack (2)"},
		{"", ""},
		{"...", ""},
	} {
		got := rackFileName(c.in)
		if got != c.want {
			t.Fatalf("%q became %q, wanted %q", c.in, got, c.want)
		}
		if strings.ContainsAny(got, `/\`) {
			t.Fatalf("%q became a path: %q", c.in, got)
		}
	}
	r := testRack(t)
	if _, err := r.saveAs("   "); err == nil {
		t.Fatal("a rack was saved with no name")
	}
	if _, err := r.readSaved("../rack"); err == nil {
		t.Fatal("a rack was read from outside the folder")
	}
}

// an empty rack: the chains go, what it plays through stays.
func TestRackClearLeavesTheMachineAlone(t *testing.T) {
	r := testRackWithChains(t)
	r.device, r.frames = 11, 512
	r.clear()
	if len(r.chains) != 0 || len(r.master) != 0 || r.name != "" {
		t.Fatalf("the rack still holds %d chains, %d master devices, %q", len(r.chains), len(r.master), r.name)
	}
	if r.device != 11 || r.frames != 512 {
		t.Fatalf("it plays through %d at %d frames now", r.device, r.frames)
	}
	// and what was kept is still kept
	if _, err := r.saveAs("Empty"); err != nil {
		t.Fatal(err)
	}
	if len(r.savedList()) != 1 {
		t.Fatal("the empty rack was not kept")
	}
}

func pb(b bool) *bool { return &b }

// Pung's own MIDI sink is how a MIDI generator's notes leave its device, not
// a module the player chose: a stack must not name it as the instrument, or
// no class can play the stack (found 2026-11-30 through the rack).
func TestAMidiGeneratorsPatchIsItsOwnModule(t *testing.T) {
	const state = `{"pung_device":1,"midi_fx":0,"out_ch":0,"chain":{"custom_name":"Chord Track",` +
		`"input":"both","audio_fx":[],"midi_fx":[{"bypassed":0,"params":{"state":{"type":"major"}},"type":"chord"}],` +
		`"synth":{"bypassed":0,"config":{},"module":"midi-sink"}}}`
	p, err := stackFromState(state)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Modules) != 1 || p.Modules[0].ID != "chord" || p.Modules[0].Role != "midi_fx" {
		t.Fatalf("the patch holds %+v", p.Modules)
	}
	lead, kind := p.lead()
	if lead.ID != "chord" || kind != livedevice.MIDI {
		t.Fatalf("its lead is %q as a %q", lead.ID, kind)
	}
	// and a class of that module lays it out again, with its own state in it
	p.Name = "Chord Track"
	c := &sclass{Class: &livedevice.Class{Kind: livedevice.MIDI, Name: "Chord Track"}, module: "chord"}
	st, err := stackState(c, p)
	if err != nil {
		t.Fatalf("a Chord Track could not take its own patch: %v", err)
	}
	if !strings.Contains(st, `"type":"chord"`) || !strings.Contains(st, `"major"`) {
		t.Fatalf("the state it made is %s", st)
	}
	back, err := stackFromState(st)
	if err != nil || len(back.Modules) != 1 || back.Modules[0].ID != "chord" {
		t.Fatalf("it does not read back: %v %+v", err, back)
	}
}
