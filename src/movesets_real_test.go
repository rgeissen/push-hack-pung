package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestWriteFourSlotCompanion: for a run in Live on a machine (not part of the suite): PUNG_MOVESET_OUT=<dir> writes the
// four-slot Move Set's song (<dir>/Four.abl) and its companion (<dir>/<id>.json, made by Pung's own code from
// Schwung's files), with the sounds of PUNG_MOVESET_BRAIDS and PUNG_MOVESET_TABLOR (preset files) where given, and the
// Move's way PUNG_MOVESET_MODE ("replace", else a track of its own).
func TestWriteFourSlotCompanion(t *testing.T) {
	out := os.Getenv("PUNG_MOVESET_OUT")
	if out == "" {
		t.Skip("PUNG_MOVESET_OUT names where to write (a run in Live)")
	}
	home := fourSlotHome(t)
	names := map[string]string{"braids": "Braids", "obxd": "OB-Xd", "plaits": "Plaits", "tablor": "Tablor"}
	for id, name := range names {
		os.WriteFile(filepath.Join(home, "modules/sound_generators", id, "module.json"), []byte(`{"id":"`+id+`","name":"`+name+`"}`), 0o644) //nolint:errcheck
	}
	state := func(env string) string {
		p := os.Getenv(env)
		if p == "" {
			return ""
		}
		var pr struct {
			State json.RawMessage `json:"state"`
		}
		b, err := os.ReadFile(p)
		if err != nil || json.Unmarshal(b, &pr) != nil {
			t.Fatalf("%s: %v", p, err)
		}
		return `,"config":{"state":` + string(pr.State) + `}`
	}
	st := filepath.Join(home, "set_state", fourID)
	os.WriteFile(filepath.Join(st, "slot_0.json"), []byte(`{"chain":{"receive_channel":1,"midi_fx":[{"type":"arp","params":{}}],
		"synth":{"module":"braids"`+state("PUNG_MOVESET_BRAIDS")+`},"audio_fx":[{"type":"freeverb","params":{}}]}}`), 0o644) //nolint:errcheck
	os.WriteFile(filepath.Join(st, "slot_1.json"), []byte(`{"chain":{"receive_channel":2,"synth":{"module":"obxd"},
		"audio_fx":[{"type":"freeverb","params":{}}]}}`), 0o644) //nolint:errcheck
	os.WriteFile(filepath.Join(st, "slot_2.json"), []byte(`{"chain":{"receive_channel":3,"midi_fx":[{"type":"chord","params":{}},{"type":"arp","params":{}}],
		"synth":{"module":"plaits"}}}`), 0o644) //nolint:errcheck
	os.WriteFile(filepath.Join(st, "slot_3.json"), []byte(`{"chain":{"receive_channel":4,"synth":{"module":"tablor"`+state("PUNG_MOVESET_TABLOR")+`}}}`), 0o644) //nolint:errcheck
	h := &Host{dataDir: t.TempDir(), modulesDir: filepath.Join(home, "modules"), settings: loadSettings(t.TempDir())}
	if os.Getenv("PUNG_MOVESET_MODE") == moveModeReplace {
		h.settings.update([]byte(`{"move_sets_replace":true}`)) //nolint:errcheck
	}
	if n := h.keepMoveCompanions(home, nil); n != 1 {
		t.Fatalf("%d companions", n)
	}
	b, _ := os.ReadFile(filepath.Join(h.moveSetsDir(), fourID+".json"))
	os.MkdirAll(out, 0o755)                                         //nolint:errcheck
	os.WriteFile(filepath.Join(out, fourID+".json"), b, 0o644)      //nolint:errcheck
	os.WriteFile(filepath.Join(out, "Four.abl"), fourSong(), 0o644) //nolint:errcheck
}
