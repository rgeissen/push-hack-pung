package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// moveForTest: a Schwung folder with a Set, and a Pung Sync beside it whose presets are Schwung's (as on a Move)
type moveForTest struct {
	t    *testing.T
	home string
	h    *Host
	w    *moveWitness
	now  time.Time
}

func newMoveForTest(t *testing.T) *moveForTest {
	t.Helper()
	home := t.TempDir()
	h := &Host{dataDir: t.TempDir()}
	h.sounds = newSoundLib(h, filepath.Join(home, "presets"))
	m := &moveForTest{t: t, home: home, h: h, now: time.Now()}
	m.write("active_set.txt", "set-1\nSet 1\n")
	m.write("modules/sound_generators/braids/module.json", `{"id":"braids","name":"Braids"}`)
	m.write("modules/sound_generators/vivace/module.json", `{"id":"vivace","name":"Vivace","capabilities":{"preset_file":true},
		"assets":[{"path":"presets","extensions":[".vital"],"optional":true}]}`)
	m.write("modules/sound_generators/dexed/module.json", `{"id":"dexed","name":"Dexed","assets":[{"path":"banks","extensions":[".syx"],"optional":true}]}`)
	m.write("modules/sound_generators/dexed/banks/Dexed_01.syx", "its own")
	shipIt(t, "dexed", "Dexed_01", "its own")
	h.originSince()
	m.w = h.moveWitnessFor(home)
	return m
}

func (m *moveForTest) write(rel, s string) {
	m.t.Helper()
	p := filepath.Join(m.home, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		m.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		m.t.Fatal(err)
	}
}

// slot: Schwung saves a slot: this instrument with this state, on this User Preset (rec: "" for none)
func (m *moveForTest) slot(n int, module, state, rec string) {
	m.t.Helper()
	up := ""
	if rec != "" {
		b, _ := json.Marshal(map[string]string{"name": rec, "hash": "h"})
		up = `,"user_preset":` + string(b)
	}
	m.write(fmt.Sprintf("set_state/set-1/slot_%d.json", n), fmt.Sprintf(`{"chain":{"custom_name":"","receive_channel":%d,
		"synth":{"module":%q,"config":{"state":%s},"bypassed":0%s},"audio_fx":[]}}`, n+1, module, state, up))
}

// preset: a file in Schwung's User Presets, as Schwung writes one (no note of Pung's)
func (m *moveForTest) preset(module, name, state string) {
	m.t.Helper()
	m.write("presets/"+module+"/"+name+".json", fmt.Sprintf(`{"name":%q,"module":%q,"version":1,"state":%s}`, name, module, state))
}

// look: the witness looks, a little later each time
func (m *moveForTest) look() {
	m.now = m.now.Add(witnessEvery)
	m.w.tick(m.now)
}

func (m *moveForTest) meta(module, name string) (*pungMeta, map[string]json.RawMessage) {
	m.t.Helper()
	raw, err := os.ReadFile(filepath.Join(m.home, "presets", module, name+".json"))
	if err != nil {
		m.t.Fatal(err)
	}
	var doc struct {
		State json.RawMessage `json:"state"`
		Pung  *pungMeta       `json:"pung"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		m.t.Fatalf("%s is no preset any more: %v", name, err)
	}
	return doc.Pung, stateObject(doc.State)
}

// offered: the preset is one the network may be offered ("" for yes, else why it stays home)
func (m *moveForTest) offered(module, name string) string {
	m.t.Helper()
	p := filepath.Join(m.home, "presets", module, name+".json")
	raw, err := readSound(p)
	if err != nil {
		m.t.Fatal(err)
	}
	var doc struct {
		State json.RawMessage `json:"state"`
		Pung  *pungMeta       `json:"pung"`
	}
	json.Unmarshal(raw, &doc) //nolint:errcheck
	fi, _ := os.Stat(p)
	specs := assetSpecs(schwungModuleDir(m.home, module))
	return m.h.staysHome(factsOfPreset(module, specs, doc.Pung, doc.State), fi.ModTime())
}

// A preset saved in Schwung while a slot holds its sound is made here; one that appears with a sound no slot holds
// was put there and stays with its player; what was there before the watch began is not judged; and what is saved
// from a preset that was put there stays home too.
func TestAPresetSavedInSchwungIsSeenBeingMade(t *testing.T) {
	m := newMoveForTest(t)
	m.preset("braids", "Old One", `{"timbre":0.1}`)
	m.slot(0, "braids", `{"timbre":0.42,"color":0.5,"ui_page":2}`, "")
	m.look() // (the first look: what is there is noted, not judged)
	if meta, _ := m.meta("braids", "Old One"); meta != nil {
		t.Fatalf("a preset from before the watch was given a note: %+v", meta)
	}

	// saved in Schwung from slot 1: the slot's sound (a page's own keys aside, in another order)
	m.preset("braids", "Mine", `{"color":0.5,"timbre":0.42,"ui_page":1}`)
	m.look()
	meta, _ := m.meta("braids", "Mine")
	if meta == nil || meta.Made == nil || meta.Made.By != m.h.originID() || meta.Brought != "" || meta.OnNet || meta.From != nil {
		t.Fatalf("a preset saved from a slot: %+v", meta)
	}
	if why := m.offered("braids", "Mine"); why != "" {
		t.Fatalf("it stays home: %q", why)
	}

	// copied into the folder: no slot holds that sound, and none does in the seconds after
	m.preset("braids", "Bought Lead", `{"timbre":0.9,"color":0.9}`)
	for i := 0; i < int(witnessWait/witnessEvery)+3; i++ {
		m.look()
	}
	if meta, _ := m.meta("braids", "Bought Lead"); meta != nil {
		t.Fatalf("a file put into the folder was given a note: %+v", meta)
	}
	if why := m.offered("braids", "Bought Lead"); why != homeFile {
		t.Fatalf("a file put into the folder: %q, want that it came as a file", why)
	}
	if len(m.w.waiting) != 0 {
		t.Fatalf("still waiting for %v", m.w.waiting)
	}

	// loaded in Schwung's browser (its record names it), changed, saved under a new name: built on what was brought in
	m.slot(0, "braids", `{"timbre":0.9,"color":0.9}`, "Bought Lead")
	m.look()
	m.slot(0, "braids", `{"timbre":0.9,"color":0.3}`, "Bought Lead")
	m.preset("braids", "Bought Lead 2", `{"timbre":0.9,"color":0.3}`)
	m.look()
	meta, _ = m.meta("braids", "Bought Lead 2")
	if meta == nil || meta.Made == nil || meta.Brought != homeFrom || meta.From == nil || meta.From.Name != "Bought Lead" {
		t.Fatalf("saved from a preset that was brought in: %+v", meta)
	}
	if why := m.offered("braids", "Bought Lead 2"); why != homeFrom {
		t.Fatalf("it is offered (%q)", why)
	}
	// Schwung's record moves to the new name when its slot is next saved: what is saved from THAT is still built on it
	m.slot(0, "braids", `{"timbre":0.9,"color":0.3}`, "Bought Lead 2")
	m.look()
	m.slot(0, "braids", `{"timbre":0.2,"color":0.3}`, "Bought Lead 2")
	m.preset("braids", "Bought Lead 3", `{"timbre":0.2,"color":0.3}`)
	m.look()
	if meta, _ = m.meta("braids", "Bought Lead 3"); meta == nil || meta.Brought != homeFrom {
		t.Fatalf("saved from a preset saved from one that was brought in: %+v", meta)
	}

	// and from the player's own: theirs, and saved over itself it stays theirs (Schwung's file loses the note)
	m.slot(0, "braids", `{"timbre":0.42,"color":0.5}`, "Mine")
	m.look()
	m.slot(0, "braids", `{"timbre":0.5,"color":0.5}`, "Mine")
	m.preset("braids", "Mine", `{"timbre":0.5,"color":0.5}`)
	m.look()
	if meta, _ = m.meta("braids", "Mine"); meta == nil || meta.Made == nil || meta.Brought != "" || meta.From != nil {
		t.Fatalf("the player's own, saved over in Schwung: %+v", meta)
	}
	// Save pressed again after the save (the owner did, on his Move, to be sure): Schwung writes the file anew
	// without the note; it is seen as the first write was, and the preset is not said to be saved from itself
	m.preset("braids", "Mine", `{"timbre":0.5,"color":0.5}`)
	m.look()
	if meta, _ = m.meta("braids", "Mine"); meta == nil || meta.Made == nil || meta.Brought != "" || meta.From != nil {
		t.Fatalf("written a second time by Schwung: %+v", meta)
	}

	// a slot's file that comes a few seconds after the preset is in time
	m.preset("braids", "Late Slot", `{"timbre":0.77}`)
	m.look()
	m.look()
	if meta, _ = m.meta("braids", "Late Slot"); meta != nil {
		t.Fatal("noted before any slot held it")
	}
	m.slot(0, "braids", `{"timbre":0.77}`, "Late Slot")
	m.look()
	if meta, _ = m.meta("braids", "Late Slot"); meta == nil || meta.Made == nil {
		t.Fatalf("the slot's file came after the preset, in time: %+v", meta)
	}
}

// What the witness remembers of a slot survives a restart of Pung Sync, and a preset Pung Sync itself loaded into a
// slot is known though Schwung's record does not move.
func TestWhatASlotWasLoadedFromIsRemembered(t *testing.T) {
	m := newMoveForTest(t)
	m.slot(1, "braids", `{"timbre":0.1}`, "")
	m.look()
	m.preset("braids", "Dropped In", `{"timbre":0.6}`)
	for i := 0; i < int(witnessWait/witnessEvery)+3; i++ {
		m.look()
	}
	// Pung Sync's page loads it into slot 2 (Schwung's record stays empty)
	m.w.loaded(1, "synth", "braids", "Dropped In")
	// a restart of Pung Sync: the same data, a new watch
	h2 := &Host{dataDir: m.h.dataDir}
	h2.sounds = newSoundLib(h2, filepath.Join(m.home, "presets"))
	m.h, m.w = h2, h2.moveWitnessFor(m.home)
	m.look()
	m.slot(1, "braids", `{"timbre":0.61}`, "")
	m.preset("braids", "From Dropped", `{"timbre":0.61}`)
	m.look()
	meta, _ := m.meta("braids", "From Dropped")
	if meta == nil || meta.Made == nil || meta.Brought != homeFrom || meta.From == nil || meta.From.Name != "Dropped In" {
		t.Fatalf("saved from what Pung Sync loaded into the slot before its restart: %+v", meta)
	}
	// another instrument in that slot: what stood there is forgotten
	m.slot(1, "dexed", `{"patch":"a"}`, "")
	m.look()
	m.slot(1, "braids", `{"timbre":0.3}`, "")
	m.look()
	m.preset("braids", "Fresh", `{"timbre":0.3}`)
	m.look()
	if meta, _ = m.meta("braids", "Fresh"); meta == nil || meta.Made == nil || meta.Brought != "" || meta.From != nil {
		t.Fatalf("after another instrument stood in the slot: %+v", meta)
	}
}

// Vivace's state names its sound by a file. Saved in Schwung, the preset gets that sound put in where no other Pung
// has the file, and its line is known by the sound itself: one of Vivace's own, a file of the player's, the very
// sound of the preset the slot was loaded from, or nobody knows.
func TestAVivacePresetSavedInSchwung(t *testing.T) {
	m := newMoveForTest(t)
	const sound = `{"preset_name":"Rhodeland","settings":{"osc_1_on":1,"wavetables":[]}}`
	m.write("modules/sound_generators/vivace/carried/Alan Yu/Rhodeland.vital", sound)
	m.write("modules/sound_generators/vivace/carried/Shared/Other.vital", `{"preset_name":"Other","settings":{"osc_1_on":0}}`)
	m.write("modules/sound_generators/vivace/presets/Bought/Lead.vital", `{"preset_name":"Lead","settings":{"osc_2_on":1}}`)
	// taken from the network before: whole, as its maker's Pung saved it
	const id = "aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11"
	taken := `{"v":2,"file":"presets/Alan Yu/Rhodeland.vital","name":"Rhodeland","edits":{},"sound":` + sound + `}`
	note, _ := json.Marshal(&pungMeta{From: &soundRef{Source: "network", Name: id, Label: "Rhodeland"}, TakenID: id,
		TakenMaker: "Alan Yu", TakenState: stateHash(stateFromFile(json.RawMessage(taken)))})
	m.write("presets/vivace/Rhodeland.json", `{"name":"Rhodeland","module":"vivace","version":1,"state":`+taken+`,"pung":`+string(note)+`}`)
	m.slot(2, "vivace", `{"v":2,"file":"factory/Init.vital","name":"Init","edits":{}}`, "")
	m.look()

	// loaded in Schwung's browser: Vivace files the sound under carried/ and names it from then on
	const carried = `"v":2,"file":"carried/Alan Yu/Rhodeland.vital","name":"Rhodeland"`
	m.slot(2, "vivace", `{`+carried+`,"edits":{}}`, "Rhodeland")
	m.look()

	// saved as it is under another name: a copy of its maker's, never a second object
	m.preset("vivace", "Rhodeland2", `{`+carried+`,"edits":{},"ui_tab":"osc"}`)
	m.look()
	meta, st := m.meta("vivace", "Rhodeland2")
	if meta == nil || meta.Made != nil || meta.From == nil || meta.From.Source != "network" || meta.TakenID != id || meta.TakenMaker != "Alan Yu" {
		t.Fatalf("the maker's sound saved under another name: %+v", meta)
	}
	if canonSum(st["sound"]) != canonSum([]byte(sound)) {
		t.Fatalf("the preset does not carry its sound: %s", st["sound"])
	}
	raw, _ := os.ReadFile(filepath.Join(m.home, "presets", "vivace", "Rhodeland2.json"))
	var doc struct {
		State json.RawMessage `json:"state"`
	}
	json.Unmarshal(raw, &doc) //nolint:errcheck
	if meta.TakenState != stateHash(stateFromFile(doc.State)) {
		t.Fatal("the copy's sound is not the one its note names: it would be offered as its player's own")
	}

	// changed, and saved: the player's own, on a sound of the network, and it carries the sound
	m.slot(2, "vivace", `{`+carried+`,"edits":{"filter_1_cutoff":40}}`, "Rhodeland2")
	m.preset("vivace", "Rhodeland Dark", `{`+carried+`,"edits":{"filter_1_cutoff":40}}`)
	m.look()
	meta, st = m.meta("vivace", "Rhodeland Dark")
	if meta == nil || meta.Made == nil || !meta.OnNet || meta.Brought != "" || len(st["sound"]) == 0 {
		t.Fatalf("a network sound changed and saved: %+v, sound %d bytes", meta, len(st["sound"]))
	}
	if why := m.offered("vivace", "Rhodeland Dark"); why != "" {
		t.Fatalf("it stays home: %q", why)
	}

	// one of Vivace's own sounds with edits, whatever Schwung's record still names: made here, nothing put in
	m.slot(2, "vivace", `{"v":2,"file":"factory/Init.vital","name":"Init","edits":{"osc_1_level":0.5}}`, "Rhodeland Dark")
	m.preset("vivace", "My Init", `{"v":2,"file":"factory/Init.vital","name":"Init","edits":{"osc_1_level":0.5}}`)
	m.look()
	meta, st = m.meta("vivace", "My Init")
	if meta == nil || meta.Made == nil || meta.OnNet || meta.Brought != "" || meta.From != nil || len(st["sound"]) != 0 {
		t.Fatalf("one of Vivace's own sounds, changed and saved: %+v", meta)
	}
	if why := m.offered("vivace", "My Init"); why != "" {
		t.Fatalf("it stays home: %q", why)
	}

	// a file of the player's own bank: seen being saved, and it leans on that file all the same
	m.slot(2, "vivace", `{"v":2,"file":"presets/Bought/Lead.vital","name":"Lead","edits":{"a":1}}`, "My Init")
	m.preset("vivace", "Lead Mine", `{"v":2,"file":"presets/Bought/Lead.vital","name":"Lead","edits":{"a":1}}`)
	m.look()
	if meta, _ = m.meta("vivace", "Lead Mine"); meta == nil || meta.Made == nil {
		t.Fatalf("saved from a bank file of the player's: %+v", meta)
	}
	if why := m.offered("vivace", "Lead Mine"); why != homeLeans {
		t.Fatalf("a sound of the player's own bank file: %q, want that it leans on it", why)
	}

	// a carried sound that is not the one the slot's preset holds: nobody knows its line
	m.slot(2, "vivace", `{"v":2,"file":"carried/Shared/Other.vital","name":"Other","edits":{"a":2}}`, "My Init")
	m.preset("vivace", "Other Mine", `{"v":2,"file":"carried/Shared/Other.vital","name":"Other","edits":{"a":2}}`)
	m.look()
	if meta, _ = m.meta("vivace", "Other Mine"); meta == nil || meta.Brought != homeFrom || meta.OnNet {
		t.Fatalf("a carried sound of no known line: %+v", meta)
	}

	// the slot is on a preset saved in Schwung before the witness (a name for the carried file, no sound in it): the
	// sound is found by the preset of the library it is named after
	m.preset("vivace", "Old Pointer", `{`+carried+`,"edits":{"x":1}}`)
	old := filepath.Join(m.home, "presets", "vivace", "Old Pointer.json")
	m.look() // (it is no slot's sound: passed by after its wait, as any file put there)
	for i := 0; i < int(witnessWait/witnessEvery)+3; i++ {
		m.look()
	}
	if raw, _ := os.ReadFile(old); strings.Contains(string(raw), `"pung"`) {
		t.Fatal("a pointer no slot holds was given a note")
	}
	m.slot(2, "vivace", `{`+carried+`,"edits":{"x":1}}`, "Old Pointer")
	m.look()
	m.slot(2, "vivace", `{`+carried+`,"edits":{"x":1,"y":2}}`, "Old Pointer")
	m.preset("vivace", "Rhodeland3", `{`+carried+`,"edits":{"x":1,"y":2}}`)
	m.look()
	meta, st = m.meta("vivace", "Rhodeland3")
	if meta == nil || meta.Made == nil || !meta.OnNet || meta.Brought != "" || len(st["sound"]) == 0 {
		t.Fatalf("saved from a slot that is on a pointer of before the witness: %+v", meta)
	}

	// and a pointer from before the watch, with no sound in it: it names a file only this machine has
	f := factsOfPreset("vivace", nil, &pungMeta{Made: m.h.madeHere()}, []byte(`{`+carried+`,"edits":{}}`))
	if f.Home != homePoint {
		t.Fatalf("a preset that names a carried file and carries no sound: %q", f.Home)
	}
	if f = factsOfPreset("vivace", nil, &pungMeta{Made: m.h.madeHere()}, []byte(`{"v":2,"file":"factory/Init.vital","edits":{}}`)); f.Home != "" {
		t.Fatalf("a preset that names one of Vivace's own sounds: %q", f.Home)
	}
}

// An instrument whose state is the patch itself, with a file of its player's added on the Move: a preset saved
// there cannot be told from one of the instrument's own, and stays home; with only its own banks it is made here.
func TestAnInstrumentThatHoldsItsPlayersFilesOnAMove(t *testing.T) {
	m := newMoveForTest(t)
	m.slot(3, "dexed", `{"patch":"aa"}`, "")
	m.look()
	m.preset("dexed", "E Piano Mine", `{"patch":"aa"}`)
	m.look()
	if meta, _ := m.meta("dexed", "E Piano Mine"); meta == nil || meta.Made == nil || meta.Brought != "" {
		t.Fatalf("with the instrument's own banks alone: %+v", meta)
	}
	m.write("modules/sound_generators/dexed/banks/Bought Cartridge.syx", "the player's")
	m.slot(3, "dexed", `{"patch":"bb"}`, "E Piano Mine")
	m.preset("dexed", "Brass", `{"patch":"bb"}`)
	m.look()
	if meta, _ := m.meta("dexed", "Brass"); meta == nil || meta.Brought != homeMixed {
		t.Fatalf("with a cartridge of the player's among its banks: %+v", meta)
	}
	if why := m.offered("dexed", "Brass"); why != homeMixed {
		t.Fatalf("it is offered (%q)", why)
	}
}

// Schwung saves over a preset that has Pung's note, and the sync puts the note back before the witness looks
// (peersync.go, keepPungBlock): what the note says stays said, and what the slot was loaded from is added - a sound
// that was brought in does not become the player's own by being saved under the name of one that is.
func TestSchwungSavesOverAPresetThatHasANote(t *testing.T) {
	m := newMoveForTest(t)
	m.slot(0, "braids", `{"timbre":0.42}`, "")
	m.look()
	m.preset("braids", "Mine", `{"timbre":0.42}`)
	m.look()
	own, _ := m.meta("braids", "Mine")
	if own == nil || own.Made == nil {
		t.Fatalf("not seen being made: %+v", own)
	}
	note, _ := json.Marshal(own)
	m.preset("braids", "Bought", `{"timbre":0.9}`)
	for i := 0; i < int(witnessWait/witnessEvery)+3; i++ {
		m.look()
	}
	// loaded in Schwung, then Save As under the name of the player's own preset; the sync puts the old note back
	m.slot(0, "braids", `{"timbre":0.9}`, "Bought")
	m.look()
	m.write("presets/braids/Mine.json", `{"name":"Mine","module":"braids","version":1,"state":{"timbre":0.9},"pung":`+string(note)+`}`)
	m.look()
	if meta, _ := m.meta("braids", "Mine"); meta == nil || meta.Brought != homeFrom {
		t.Fatalf("a brought sound saved under the name of the player's own preset: %+v", meta)
	}
	if why := m.offered("braids", "Mine"); why != homeFrom {
		t.Fatalf("it is offered (%q)", why)
	}
	// Pung's own write to a preset no slot holds (a tag, a preset from another Pung) is passed by
	m.write("presets/braids/Tagged.json", `{"name":"Tagged","module":"braids","version":1,"state":{"timbre":0.01},"pung":{"tags":["Bass"]}}`)
	m.look()
	if meta, _ := m.meta("braids", "Tagged"); meta == nil || meta.Made != nil || len(m.w.waiting) != 0 {
		t.Fatalf("Pung's own write was judged: %+v, waiting %v", meta, m.w.waiting)
	}
}
