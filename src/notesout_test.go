package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// An instrument that says it sends notes gets an event output; every other one stays the device it is in the Sets it is
// saved in, down to what the plugin reads of it (the word an older module may carry, midi_out, means nothing here).
func TestOnlyAnInstrumentThatSaysSoSendsNotes(t *testing.T) {
	mod := func(caps string) string {
		d := t.TempDir()
		os.WriteFile(filepath.Join(d, "module.json"), []byte(`{"id":"x","capabilities":{"midi_out":true`+caps+`}}`), 0o644) //nolint:errcheck
		return d
	}
	if moduleSendsNotes(mod("")) || moduleSendsNotes(t.TempDir()) {
		t.Error("a module that does not say it is taken to send notes")
	}
	if !moduleSendsNotes(mod(`,"notes_out":true`)) {
		t.Error("a module that says it sends notes is not heard")
	}
	class := func(kind string, on bool) *livedevice.Class {
		c := &livedevice.Class{UID: strings.Repeat("A", 32), Name: "X", Kind: kind}
		setSendsNotes(c, on)
		return c
	}
	plain, _ := json.Marshal(class(livedevice.Instrument, false))
	if strings.Contains(string(plain), "midi_out") {
		t.Errorf("an instrument that sends nothing is written another way than before: %s", plain)
	}
	if sendsNotes(class(livedevice.Effect, true)) {
		t.Error("an effect was given notes to send")
	}
	c := class(livedevice.Instrument, true)
	if !notesOutField(c).IsValid() { // (a core without the field: a Push's)
		if sendsNotes(c) {
			t.Error("it is said to send notes where the plugin cannot")
		}
		return
	}
	raw, _ := json.Marshal(c)
	var back livedevice.Class
	json.Unmarshal(raw, &back) //nolint:errcheck
	if !sendsNotes(&back) {
		t.Errorf("read back, the class sends no notes: %s", raw)
	}
	if kept := keepLayout(&sclass{Class: c, keyIdx: map[string]int{}}, class(livedevice.Instrument, false)); !sendsNotes(kept.Class) {
		t.Error("a class that keeps a host's layout lost its notes")
	}
}

// Only a module that says so is told when its host renders a file.
func TestOnlyAModuleThatSaysSoIsToldOfARender(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "module.json"), []byte(`{"id":"x","capabilities":{"offline":true}}`), 0o644) //nolint:errcheck
	if moduleKnowsRenders(d) || moduleKnowsRenders(t.TempDir()) {
		t.Error("a module that does not say it is told")
	}
	os.WriteFile(filepath.Join(d, "module.json"), []byte(`{"id":"x","capabilities":{"knows_offline":true}}`), 0o644) //nolint:errcheck
	if !moduleKnowsRenders(d) {
		t.Error("a module that says so is not told")
	}
}
