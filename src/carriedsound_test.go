package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// A preset keeps the sound its instrument carries (savedState): Vivace's state only names its .vital file, so a
// preset saved from it plays another sound on a Pung without that file (the owner, 2026-12-07). Vivace answers
// preset_state with the sound inside; any other answer, or none, is the plain state.
func TestAPresetKeepsTheSoundItsInstrumentCarries(t *testing.T) {
	small := `{"v":2,"file":"presets/Bank/Pad.vital","edits":{}}`
	carried := `{"v":2,"file":"presets/Bank/Pad.vital","edits":{},"sound":{"preset_name":"Pad","settings":{}}}`
	cases := []struct {
		name   string
		answer map[string]string // what the instrument answers, by key; a key absent is no answer
		want   string
	}{
		{"an instrument that carries its sound", map[string]string{"synth:preset_state": carried, "synth:state": small}, carried},
		{"one that does not know the key", map[string]string{"synth:state": small}, small},
		{"one that answers the key with something else", map[string]string{"synth:preset_state": "1733567890123", "synth:state": small}, small},
		{"one that answers it empty", map[string]string{"synth:preset_state": "", "synth:state": small}, small},
		{"one that answers broken JSON", map[string]string{"synth:preset_state": `{"v":2,"sound":{`, "synth:state": small}, small},
	}
	for _, c := range cases {
		got, err := savedState(func(k string) (string, bool) { v, ok := c.answer[k]; return v, ok }, "synth")
		if err != nil || got != c.want {
			t.Errorf("%s: kept %q (%v), want %q", c.name, got, err, c.want)
		}
	}
	if _, err := savedState(func(string) (string, bool) { return "", false }, "synth"); err == nil {
		t.Error("an instrument that gives no state at all was saved")
	}
}

// A preset that carries its sound is a few MB (Lucy Blake's largest is 4 MB): the network takes it in, where it
// took 2 MB at most before (netItemMax).
func TestTheNetworkTakesAPresetThatCarriesItsSound(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true})
	wave := strings.Repeat("QUJDRA", 600_000) // ~3.6 MB of a wavetable's base64, as a .vital carries it
	raw, _ := json.Marshal(map[string]any{"name": "Alien Clouds 1", "module": "free",
		"state": map[string]any{"v": 2, "file": "presets/Lucy Blake 001/Alien Clouds 1.vital",
			"sound": map[string]any{"preset_name": "Alien Clouds 1", "settings": map[string]any{"wavetables": []any{wave}}}}})
	if len(raw) < 3<<20 {
		t.Fatalf("the test's preset is only %d bytes", len(raw))
	}
	if _, err := a.h.netw.keepIncoming("preset", raw, nil); err != nil {
		t.Fatalf("a preset that carries its sound (%d bytes) was refused: %v", len(raw), err)
	}
	huge, _ := json.Marshal(map[string]any{"name": "Too much", "module": "free", "state": map[string]any{"pad": strings.Repeat("x", netItemMax)}})
	if _, err := a.h.netw.keepIncoming("preset", huge, nil); err == nil {
		t.Fatal("an item past netItemMax was taken in")
	}
}
