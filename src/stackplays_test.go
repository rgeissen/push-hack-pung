package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// What a stack says of its devices' sounds: a project's stack device by device, a single device's its one; a
// factory sound and a network sound are not its player's; a stack from before the source was written is read by
// the name alone.
func TestAStackNamesTheSoundsItsDevicesWereKeptWith(t *testing.T) {
	one := `{"pung_stack":1,"name":"Lead","sound":"Glass Harbor","sound_from":"user",
		"modules":[{"role":"midi_fx","id":"arp"},{"role":"synth","id":"braids"},{"role":"audio_fx","id":"verb"}]}`
	if got := stackSounds([]byte(one)); len(got) != 1 || got[0] != (stackSound{"braids", "Glass Harbor"}) {
		t.Fatalf("a single device's stack: %+v", got)
	}
	set := `{"pung_stack":2,"name":"Night","host":{"kind":"live"},"modules":[
		{"device":"instrument","module":"braids","patch":{"pung_stack":1,"name":"a","sound":"Glass Harbor","sound_from":"user","modules":[{"role":"synth","id":"braids"}]}},
		{"device":"instrument","module":"dexed","patch":{"pung_stack":1,"name":"b","sound":"E.PIANO 1","sound_from":"factory","modules":[{"role":"synth","id":"dexed"}]}},
		{"device":"instrument","module":"braids","patch":{"pung_stack":1,"name":"c","sound":"0f3a","sound_from":"network","modules":[{"role":"synth","id":"braids"}]}},
		{"device":"effect","module":"verb","patch":{"pung_stack":1,"name":"d","modules":[{"role":"audio_fx","id":"verb"}]}},
		{"device":"instrument","module":"plaits","patch":{"pung_stack":1,"name":"e","sound":"Low Tide","modules":[{"role":"synth","id":"plaits"}]}}]}`
	got := stackSounds([]byte(set))
	want := []stackSound{{"braids", "Glass Harbor"}, {"plaits", "Low Tide"}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("a Set's stack: %+v, want %+v", got, want)
	}
	if got := stackSounds([]byte(`not a stack`)); len(got) != 0 {
		t.Fatalf("what is no stack names sounds: %+v", got)
	}
}

// A device's state says where its sound stood, and the stack made of it keeps that
func TestAStackKeepsWhereItsSoundStood(t *testing.T) {
	state := `{"pung_device":1,"chain":{"synth":{"module":"braids","config":{"state":{"a":1}}}},
		"sound":{"source":"user","index":0,"name":"Glass Harbor"}}`
	st, err := stackFromState(state)
	if err != nil {
		t.Fatal(err)
	}
	if st.Sound != "Glass Harbor" || st.SoundFrom != "user" {
		t.Fatalf("the stack says %q from %q", st.Sound, st.SoundFrom)
	}
	raw, _ := json.Marshal(st)
	if !strings.Contains(string(raw), `"sound_from":"user"`) {
		t.Fatalf("it is not in the stack's file: %s", raw)
	}
	// a device with no sound says nothing of either
	st, err = stackFromState(`{"pung_device":1,"chain":{"synth":{"module":"braids","config":{"state":{"a":1}}}}}`)
	if err != nil {
		t.Fatal(err)
	}
	if raw, _ := json.Marshal(st); strings.Contains(string(raw), "sound") {
		t.Fatalf("a device with no sound: %s", raw)
	}
}

// The announcement names, beside a stack, the sounds offered here that it was made with: by the ids they are
// offered under, in the stack's order, each once; a sound not offered (another instrument's of that name, one
// its player keeps for their own Pungs) is not named; a preset and a stack made with none say nothing.
func TestAStackIsAnnouncedWithTheSoundsItWasMadeWith(t *testing.T) {
	netWorld(t) // (its keys and waits: run alone, it had none and panicked; in the whole suite an earlier test set them)
	var mu sync.Mutex
	var recs []netIndexRecord
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/index/announce" {
			var env struct {
				Body struct {
					Records []netIndexRecord `json:"records"`
				} `json:"body"`
			}
			raw, _ := io.ReadAll(r.Body)
			json.Unmarshal(raw, &env) //nolint:errcheck
			mu.Lock()
			recs = env.Body.Records
			mu.Unlock()
		}
		if strings.HasPrefix(r.URL.Path, "/v1/index/") {
			w.Write([]byte(`{"ok":true}`)) //nolint:errcheck
			return
		}
		http.NotFound(w, r)
	}))
	// (before any deployment is made, and put back after the last has ended: their loops read both)
	was, wasIndex := netDirAddress, netIndexAddress
	netDirAddress, netIndexAddress = srv.URL, srv.URL
	t.Cleanup(func() { netDirAddress, netIndexAddress = was, wasIndex; srv.Close() })

	a := newDep(t, "A", true)
	joinNetwork(t, a, "Mara", netShares{Stacks: true, Presets: true})
	givePreset(t, a, "free", "Glass Harbor")
	givePreset(t, a, "free", "Low Tide")
	givePreset(t, a, "free", "Mine Alone")
	if err := a.h.sounds.keepSoundFor("free", "Mine Alone", forMine); err != nil {
		t.Fatal(err)
	}
	patch := func(module, sound, from string) map[string]any {
		p := map[string]any{"pung_stack": 1, "name": sound, "modules": []map[string]any{{"role": "synth", "id": module}}}
		if sound != "" {
			p["sound"] = sound
		}
		if from != "" {
			p["sound_from"] = from
		}
		return p
	}
	entry := func(module, sound, from string) map[string]any {
		return map[string]any{"device": "instrument", "module": module, "patch": patch(module, sound, from)}
	}
	put := func(name string, entries ...map[string]any) {
		doc := map[string]any{"pung_stack": 2, "name": name, "host": map[string]string{"kind": "live"},
			"made_on": a.h.madeOnHere("test"), "taken": time.Now().UTC().Format(time.RFC3339), "modules": entries}
		raw, _ := json.Marshal(doc)
		dir := filepath.Join(a.h.dataDir, "stacks")
		os.MkdirAll(dir, 0o755) //nolint:errcheck
		if err := os.WriteFile(filepath.Join(dir, name+".json"), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("Night Set",
		entry("free", "Low Tide", "user"),
		entry("free", "Glass Harbor", ""),        // (a stack kept before the source was written)
		entry("free", "Low Tide", "user"),        // (the same sound twice: named once)
		entry("free", "Glass Harbor", "factory"), // (a factory sound of the same name is not the maker's)
		entry("free", "Mine Alone", "user"),      // (kept for the maker's own Pungs: not offered, not named)
		entry("other", "Glass Harbor", "user"),   // (another instrument's sound of that name)
		entry("free", "", ""))
	put("Bare", entry("free", "", ""))
	a.h.netw.scanLibrary()
	ids := map[string]string{}
	for _, it := range a.h.netw.library().items("preset") {
		ids[it.Name] = it.ID
	}
	if ids["Glass Harbor"] == "" || ids["Low Tide"] == "" || ids["Mine Alone"] != "" {
		t.Fatalf("the presets offered: %v", ids)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := a.h.netw.reg.announceLibrary(ctx, true); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	seen := 0
	for _, r := range recs {
		switch {
		case r.Kind == "stack" && r.Name == "Night Set":
			seen++
			if r.Count != 2 || len(r.Parts) != 2 || r.Parts[0] != ids["Low Tide"] || r.Parts[1] != ids["Glass Harbor"] {
				t.Fatalf("Night Set was announced as made with %v (%d); the sounds are offered as %v", r.Parts, r.Count, ids)
			}
		case r.Kind == "stack":
			seen++
			if r.Count != 0 || len(r.Parts) != 0 {
				t.Fatalf("a stack made with no sound of its maker's names some: %+v", r)
			}
		case r.Kind == "preset":
			if r.Count != 0 || len(r.Parts) != 0 {
				t.Fatalf("a preset was announced as made with sounds: %+v", r)
			}
		}
	}
	if seen != 2 {
		t.Fatalf("both stacks were to be announced: %+v", recs)
	}
}
