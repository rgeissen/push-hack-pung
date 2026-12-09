package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// a Move Set's song, made up (no player's music in the repository): tracks of a kind, the channel their notes go out
// on (-1: none set), and their clips' notes ([clip slot][note]: number, start)
type testTrack struct {
	kind  string
	out   int
	clips map[int][][2]float64
}

func songOf(tempo float64, tracks ...testTrack) []byte {
	type note struct {
		N   int     `json:"noteNumber"`
		S   float64 `json:"startTime"`
		D   float64 `json:"duration"`
		V   float64 `json:"velocity"`
		Off float64 `json:"offVelocity"`
	}
	type clip struct {
		Notes []note `json:"notes"`
	}
	type slot struct {
		HasStop bool  `json:"hasStop"`
		Clip    *clip `json:"clip"`
	}
	type track struct {
		Kind     string   `json:"kind"`
		Name     string   `json:"name"`
		Slots    []slot   `json:"clipSlots"`
		Out      *int     `json:"midiOutputEndpoint"`
		Devices  []string `json:"devices"`
		Mixer    any      `json:"mixer"`
		Selected bool     `json:"isSelected"`
	}
	doc := map[string]any{"$schema": "http://tech.ableton.com/schema/song/1.8.6/song.json", "tempo": tempo,
		"returnTracks": []any{}, "scenes": []any{}, "metadata": map[string]any{}}
	var ts []track
	for _, t := range tracks {
		tr := track{Kind: t.kind, Slots: make([]slot, 8), Devices: []string{}, Mixer: map[string]any{"volume": 0}}
		if t.out >= 0 {
			o := t.out
			tr.Out = &o
		}
		for at, notes := range t.clips {
			c := &clip{Notes: []note{}}
			for _, n := range notes {
				c.Notes = append(c.Notes, note{N: int(n[0]), S: n[1], D: 0.25, V: 100})
			}
			tr.Slots[at].Clip = c
		}
		ts = append(ts, tr)
	}
	doc["tracks"] = ts
	b, _ := json.MarshalIndent(doc, "", "  ")
	return b
}

// the Move Set of schwungHomeForTest's slots ("Set 2"): track 1 plays drums on its own channel, track 2 sends its
// notes on channel 2 (Slot 2, Braids), track 3 is audio, track 4 sends on channel 4 (Slot 4, Vivace)
func set2Song() []byte {
	return songOf(120,
		testTrack{"midi", -1, map[int][][2]float64{0: {{36, 0}, {38, 1}}}},
		testTrack{"midi", 1, map[int][][2]float64{0: {{48, 0}, {50, 0.5}}, 2: {{55, 0}}}},
		testTrack{"audio", -1, nil},
		testTrack{"midi", 3, map[int][][2]float64{1: {{60, 0}, {64, 0}, {67, 0}}}})
}

const set2ID = "5bc80403-f7d5-416e-9907-31e3b0a5460a"

func writeSong(t *testing.T, home, id, name string, song []byte) {
	t.Helper()
	p := filepath.Join(moveSetsRoot(home), id, name, "Song.abl")
	os.MkdirAll(filepath.Dir(p), 0o755) //nolint:errcheck
	if err := os.WriteFile(p, song, 0o644); err != nil {
		t.Fatal(err)
	}
}

// A Move Set's print: each track's kind, the channel its notes go out on (its own when the Set names none), its clips
// and a checksum of their notes, whatever order the notes are written in, and changed by any note that changes.
func TestAMoveSetsPrintIsItsTracksAndTheirNotes(t *testing.T) {
	p, err := printSong(set2Song(), "Set 2")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Tracks) != 4 || p.Tempo != 120 || p.Name != "Set 2" {
		t.Fatalf("print %+v", p)
	}
	want := []struct {
		kind  string
		ch    int
		clips int
	}{{"midi", 1, 1}, {"midi", 2, 2}, {"audio", 3, 0}, {"midi", 4, 1}}
	for i, w := range want {
		g := p.Tracks[i]
		if g.Kind != w.kind || g.Channel != w.ch || g.Clips != w.clips || (w.clips > 0) != (g.Notes != "") {
			t.Fatalf("track %d is %+v, want %+v", i+1, g, w)
		}
	}
	turned := songOf(120,
		testTrack{"midi", -1, map[int][][2]float64{0: {{38, 1}, {36, 0}}}}, // (the same notes, another order)
		testTrack{"midi", 1, map[int][][2]float64{0: {{48, 0}, {50, 0.5}}, 2: {{55, 0}}}},
		testTrack{"audio", -1, nil},
		testTrack{"midi", 3, map[int][][2]float64{1: {{60, 0}, {64, 0}, {67, 0.25}}}}) // (one note moved)
	q, _ := printSong(turned, "Set 2")
	if q.Tracks[0].Notes != p.Tracks[0].Notes {
		t.Fatal("the same notes in another order are another print")
	}
	if q.Tracks[3].Notes == p.Tracks[3].Notes {
		t.Fatal("a note that moved left the print as it was")
	}
	if _, err := printSong([]byte(`{"$schema":"http://tech.ableton.com/schema/clip/1.0/clip.json"}`), "x"); err == nil {
		t.Fatal("a document that is not a song gave a print")
	}
	if isSongDoc([]byte{0x1f, 0x8b, 0}) || !isSongDoc(set2Song()) {
		t.Fatal("a Live Set of Live's own taken for a song, or a song not")
	}
}

// A slot plays the Move tracks on its channel, as Schwung routes them; a slot on every channel hears every MIDI track.
func TestASlotPlaysTheTracksOnItsChannel(t *testing.T) {
	p, _ := printSong(set2Song(), "Set 2")
	for ch, want := range map[int]string{1: "0", 2: "1", 3: "", 4: "3", 9: "", -1: "0,1,3"} {
		var got []string
		for _, i := range slotFeeds(p, ch) {
			got = append(got, string(rune('0'+i)))
		}
		if strings.Join(got, ",") != want {
			t.Errorf("channel %d is played by tracks %v, want %s", ch, got, want)
		}
	}
}

// On a Move, every Set whose slots hold something has its companion: the slots as a stack, each slot's track name in
// Live, channel, the Move tracks that feed it and its strip, and the Set's print; written once, and again only when
// something it says changed. A Set whose slots hold nothing has none.
func TestEveryMoveSetWithSlotsHasItsCompanion(t *testing.T) {
	home := schwungHomeForTest(t)
	writeSong(t, home, set2ID, "Set 2", set2Song())
	empty := "e3bffa69-e580-42df-ba8f-eeec0d40252e"
	os.MkdirAll(filepath.Join(home, "set_state", empty), 0o755) //nolint:errcheck
	writeSong(t, home, empty, "Set 1", songOf(120, testTrack{"midi", -1, nil}))
	h := &Host{dataDir: t.TempDir(), modulesDir: filepath.Join(home, "modules"), settings: loadSettings(t.TempDir())}
	seen := map[string]string{}
	if n := h.keepMoveCompanions(home, seen); n != 1 {
		t.Fatalf("%d companions written, want 1", n)
	}
	cs := h.moveCompanions()
	if len(cs) != 1 || cs[0].ID != set2ID || cs[0].Print.Name != "Set 2" {
		t.Fatalf("companions %+v", cs)
	}
	c := cs[0]
	if len(c.Slots) != 2 {
		t.Fatalf("slots %+v", c.Slots)
	}
	b, v := c.Slots[0], c.Slots[1]
	if b.Slot != 2 || b.Track != "Slot 2 · Braids" || b.Channel != 2 || len(b.Feeds) != 1 || b.Feeds[0] != 1 ||
		b.Volume != 0.5 || b.Pan != -0.25 || !b.Muted {
		t.Fatalf("slot 2 is %+v", b)
	}
	if v.Slot != 4 || v.Track != "Slot 4 · Vivace" || len(v.Feeds) != 1 || v.Feeds[0] != 3 || v.Volume != 0.8 || v.Pan != 0.5 {
		t.Fatalf("slot 4 is %+v", v)
	}
	if c.Stack == nil || c.Stack.Rack == nil || c.Stack.Rack.Chains[b.Chain].Name != b.Track || c.Stack.Rack.Chains[v.Chain].Name != v.Track {
		t.Fatal("the stack's chains are not named for their tracks")
	}
	if g := c.Stack.Rack.Chains[b.Chain]; g.GainDB != -6 || g.Pan != -0.25 || !g.Mute {
		t.Fatalf("the slot's strip is not its chain's: %+v", g)
	}
	carried := false
	for _, e := range c.Stack.Entries {
		for _, m := range e.Patch.Modules {
			carried = carried || len(m.Carried) > 0
		}
	}
	if !carried {
		t.Fatal("the sound Vivace's state only names is not carried with it")
	}
	// nothing changed: nothing is written, and its files are not read again
	fi, _ := os.Stat(filepath.Join(h.moveSetsDir(), set2ID+".json"))
	time.Sleep(20 * time.Millisecond)
	if n := h.keepMoveCompanions(home, seen); n != 0 {
		t.Fatalf("%d written with nothing changed", n)
	}
	if n := h.keepMoveCompanions(home, nil); n != 0 {
		t.Fatalf("%d written when read again with nothing changed", n)
	}
	if fj, _ := os.Stat(filepath.Join(h.moveSetsDir(), set2ID+".json")); !fj.ModTime().Equal(fi.ModTime()) {
		t.Fatal("the companion was written again with nothing changed")
	}
	// Schwung's autosave with only Vivace's page fields changed (on a Move they ride in its state and change at every
	// reading): the same sound, not written again
	slot3 := filepath.Join(home, "set_state", set2ID, "slot_3.json")
	for i := 0; i < 2; i++ {
		body := fmt.Sprintf(`{"chain":{"custom_name":"Untitled","receive_channel":4,
			"synth":{"module":"vivace","config":{"state":{"v":2,"file":"carried/Lucy Blake 003/Rain Call.vital","name":"Rain Call","edits":{},
			"ui_rev":%d,"ui_dbg":"0,%d,3,128,-1,512","ui":"0.5,1"}}},"audio_fx":[]}}`, i, 900+i)
		if err := os.WriteFile(slot3, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		n := h.keepMoveCompanions(home, nil) // (read again whatever the files' times say)
		if i == 0 && n != 1 {
			t.Fatalf("%d written when the slot's state first carried page fields, want 1 (the test's state must be read)", n)
		}
		if i > 0 && n != 0 {
			t.Fatalf("%d written when only Vivace's page fields changed", n)
		}
	}
	// a slot changed on the Move: written again
	os.WriteFile(filepath.Join(home, "set_state", set2ID, "shadow_chain_config.json"), []byte(`{"slots":[ //nolint:errcheck
		{"channel":1},{"channel":2,"volume":1,"pan":0,"muted":0},{"channel":3},{"channel":4,"volume":0.8,"pan":0.5}]}`), 0o644)
	if n := h.keepMoveCompanions(home, seen); n != 1 {
		t.Fatalf("%d written after a slot's strip changed, want 1", n)
	}
	if c := h.moveCompanions()[0]; c.Slots[0].Muted || c.Slots[0].Volume != 1 {
		t.Fatalf("the change is not in it: %+v", c.Slots[0])
	}
}

// A Set opened in Live is a Move Set: by its id where the Cloud's copy names it (and then by nothing else), else by
// its print. An edit away from the slots' tracks keeps it; a change on a track that feeds a slot does not (the slot
// would play other notes); two Sets as alike (a copy, Sets without notes) are the player's to tell apart.
func TestASetOpenedInLiveIsKnownForItsMoveSet(t *testing.T) {
	p, _ := printSong(set2Song(), "Set 2")
	comp := func(id, name string, song []byte, feeds ...int) *moveCompanion {
		q, _ := printSong(song, name)
		return &moveCompanion{ID: id, Print: *q, Slots: []moveSlot{{Slot: 4, Feeds: feeds}}}
	}
	other := "fcc70540-6cfa-4d3c-81c6-24562907ba8a"
	a := comp(set2ID, "Set 2", set2Song(), 3)
	b := comp(other, "Demo", songOf(100, testTrack{"midi", 0, map[int][][2]float64{0: {{40, 0}}}}), 0)
	if m := matchMove(p, set2ID, []*moveCompanion{b, a}); m.Comp != a || !m.Sure {
		t.Fatalf("by its id: %+v", m)
	}
	if m := matchMove(p, "aaaaaaaa-0000-0000-0000-000000000000", []*moveCompanion{a, b}); m.Comp != nil {
		t.Fatal("a Cloud Set whose slots are not known here was taken for another")
	}
	if m := matchMove(p, "", []*moveCompanion{b, a}); m.Comp != a || !m.Sure {
		t.Fatalf("by its print: %+v", m)
	}
	edited := songOf(120,
		testTrack{"midi", -1, map[int][][2]float64{0: {{36, 0}, {38, 1}, {42, 2}}}}, // (the drums edited in Live)
		testTrack{"midi", 1, map[int][][2]float64{0: {{48, 0}, {50, 0.5}}, 2: {{55, 0}}}},
		testTrack{"audio", -1, nil},
		testTrack{"midi", 3, map[int][][2]float64{1: {{60, 0}, {64, 0}, {67, 0}}}})
	pe, _ := printSong(edited, "Set 2")
	if m := matchMove(pe, "", []*moveCompanion{a, b}); m.Comp != a || !m.Sure {
		t.Fatalf("an edit away from the slot's track: %+v", m)
	}
	fed := songOf(120,
		testTrack{"midi", -1, map[int][][2]float64{0: {{36, 0}, {38, 1}}}},
		testTrack{"midi", 1, map[int][][2]float64{0: {{48, 0}, {50, 0.5}}, 2: {{55, 0}}}},
		testTrack{"audio", -1, nil},
		testTrack{"midi", 3, map[int][][2]float64{1: {{61, 0}}}})
	pf, _ := printSong(fed, "Set 2")
	if m := matchMove(pf, "", []*moveCompanion{a, b}); m.Sure {
		t.Fatalf("a slot's track with other notes was taken as sure: %+v", m)
	}
	copyOf := comp("e3bffa69-e580-42df-ba8f-eeec0d40252e", "Set 2 Copy 1", set2Song(), 3)
	unnamed := *p
	unnamed.Name = "Something else"
	if m := matchMove(&unnamed, "", []*moveCompanion{a, copyOf}); m.Sure || len(m.Others) != 1 {
		t.Fatalf("a Set and its copy, opened under another name: %+v", m)
	}
	// as alike as each other, the one of the same name is the Set (the Cloud keeps the Move's name)
	if m := matchMove(p, "", []*moveCompanion{copyOf, a}); !m.Sure || m.Comp != a {
		t.Fatalf("a Set and its copy, opened as \"Set 2\": %+v", m)
	}
	pc, _ := printSong(set2Song(), "Set 2 Copy 1")
	if m := matchMove(pc, "", []*moveCompanion{a, copyOf}); !m.Sure || m.Comp != copyOf {
		t.Fatalf("a Set and its copy, opened as \"Set 2 Copy 1\": %+v", m)
	}
}

// moveStage: a companion of Set 2 kept by a Pung beside Live, and Live with Set 2 open (its four tracks)
func moveStage(t *testing.T) (*Host, *moveCompanion, *fakeLive, *fakeBring) {
	return moveStageMode(t, false)
}

// moveStageMode: the same, the Move set to bring its slots in place of its tracks' instruments (replace) or not; the
// Move's tracks in Live hold the Move's own instruments
func moveStageMode(t *testing.T, replace bool) (*Host, *moveCompanion, *fakeLive, *fakeBring) {
	t.Helper()
	home := schwungHomeForTest(t)
	writeSong(t, home, set2ID, "Set 2", set2Song())
	h := &Host{dataDir: t.TempDir(), modulesDir: filepath.Join(home, "modules"), settings: loadSettings(t.TempDir())}
	if replace {
		h.settings.update([]byte(`{"move_sets_replace":true}`)) //nolint:errcheck
	}
	h.keepMoveCompanions(home, nil)
	c := h.moveCompanions()[0]
	live, bh, _ := bringStage(t)
	live.tracks = []string{"1-MIDI", "2-MIDI", "3-Audio", "4-MIDI"}
	live.on = map[int][]string{0: {"Drum Rack"}, 1: {"Bass Rack"}, 3: {"Saw Peak", "Reverb"}}
	return h, c, live, bh
}

// Completing a Move Set in Live: a track per slot at the end, named for it, its chain on it with its patches, its notes
// from the Move track that fed the slot (monitoring In), and the slot's strip; the Move's own tracks untouched, and a
// slot whose track is there already not brought twice.
func TestAMoveSetIsCompletedInLiveWithItsSlots(t *testing.T) {
	_, c, live, bh := moveStage(t)
	tracks, _ := liveTrackRows()
	now := &bringState{}
	left, err := bringMoveSlotsWith(bh, c, tracks, func(f func(*bringState)) { f(now) })
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(live.tracks, ",") != "1-MIDI,2-MIDI,3-Audio,4-MIDI,Slot 2 · arp,Slot 2 · Braids,Slot 4 · Vivace" {
		t.Fatalf("Live's tracks are %v", live.tracks)
	}
	for i, had := range map[int]string{0: "Drum Rack", 1: "Bass Rack", 2: "", 3: "Saw Peak,Reverb"} {
		if strings.Join(live.on[i], ",") != had || live.routing[i] != nil || live.set[i] != nil {
			t.Fatalf("the Move's track %d was touched: %v", i+1, live.on[i])
		}
	}
	if strings.Join(live.on[4], ",") != "Arp" || strings.Join(live.on[5], ",") != "Braids,Freeverb,Tapedelay" || strings.Join(live.on[6], ",") != "Vivace" {
		t.Fatalf("the slots' tracks hold %v / %v / %v", live.on[4], live.on[5], live.on[6])
	}
	// the MIDI effect ("arp": named by its id, the test.s Schwung has no module.json for it) takes the Move track.s notes, the instrument the effect.s; Slot 4 its own Move track.s
	if r := live.routing[4]; r == nil || r["input_type"] != "2-MIDI" {
		t.Fatalf("Slot 2's Arp takes its notes from %v, want 2-MIDI", r)
	}
	if r := live.routing[5]; r == nil || r["input_type"] != "Slot 2 · arp" {
		t.Fatalf("Slot 2's Braids takes its notes from %v, want its Arp's track", r)
	}
	if r := live.routing[6]; r == nil || r["input_type"] != "4-MIDI" {
		t.Fatalf("Slot 4 takes its notes from %v, want 4-MIDI", r)
	}
	if s := live.set[4]; s["monitoring"] != 0 || s["pan"] != nil || s["mute"] != nil {
		t.Fatalf("Slot 2's Arp's track was set %v (the strip is the instrument's)", s)
	}
	if s := live.set[5]; s["monitoring"] != 0 || s["pan"] != -0.25 || s["mute"] != true {
		t.Fatalf("Slot 2's track was set %v", s)
	}
	if db, _ := dbOfDisplay(liveDB(live.volume[5])); math.Abs(db-(-6.02)) > 0.06 {
		t.Fatalf("Slot 2's track stands at %.2f dB, want -6.0 (Schwung's 0.5)", db)
	}
	if db, _ := dbOfDisplay(liveDB(live.volume[6])); math.Abs(db-(-1.94)) > 0.06 {
		t.Fatalf("Slot 4's track stands at %.2f dB, want -1.9 (Schwung's 0.8)", db)
	}
	if len(left) != 0 || now.Done != now.Total || now.Total != 5 {
		t.Fatalf("it says %+v, left %v", now, left)
	}
	if len(bh.patches) != 5 {
		t.Fatalf("the devices were given %v", bh.patches)
	}
	// again: nothing is brought twice
	tracks, _ = liveTrackRows()
	if _, err := bringMoveSlotsWith(bh, c, tracks, func(f func(*bringState)) { f(now) }); err != nil || len(live.tracks) != 7 {
		t.Fatalf("brought again: %v, tracks %v", err, live.tracks)
	}
}

// A slot whose instrument this Pung cannot play is left out whole, and said; the others come.
func TestASlotThatCannotComeIsLeftOutWhole(t *testing.T) {
	_, c, live, bh := moveStage(t)
	bh.missing = "braids"
	tracks, _ := liveTrackRows()
	now := &bringState{}
	left, err := bringMoveSlotsWith(bh, c, tracks, func(f func(*bringState)) { f(now) })
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(live.tracks, ",") != "1-MIDI,2-MIDI,3-Audio,4-MIDI,Slot 4 · Vivace" {
		t.Fatalf("Live's tracks are %v", live.tracks)
	}
	if len(left) != 1 || !strings.Contains(left[0], "Slot 2 · Braids") || !strings.Contains(left[0], "braids") {
		t.Fatalf("left %v", left)
	}
}

// Beside Live: the Set Live opened is known by Live's own copy of it, its Move id by the Cloud's copy of the same bytes;
// it is completed by itself once, and never again for the same opened Set; a Set Live opens that is not a Move's
// changes nothing; with the switch off it is only said.
func TestASetLiveOpensFromTheCloudIsCompletedOnce(t *testing.T) {
	h, _, live, bh := moveStage(t)
	oldLook, oldLoaded := moveLiveLook, moveLiveLoaded
	moveLiveLoaded = 3 * time.Second
	t.Cleanup(func() { moveLiveLook, moveLiveLoaded = oldLook, oldLoaded })
	prefs := filepath.Join(t.TempDir(), "Live 13.0b29")
	cloud := filepath.Join(t.TempDir(), "Cloud Manager")
	os.MkdirAll(filepath.Join(prefs, "BaseFiles"), 0o755)                               //nolint:errcheck
	os.MkdirAll(filepath.Join(cloud, set2ID, "Set 2"), 0o755)                           //nolint:errcheck
	os.WriteFile(filepath.Join(cloud, set2ID, "Set 2", "Set 2.abl"), set2Song(), 0o644) //nolint:errcheck
	// (the Pung's own bring: the stand-in's)
	done := make(chan []string, 4)
	complete := func() moveLiveState {
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			ml := h.moveLiveDesk()
			ml.mu.Lock()
			st, busy := ml.st, ml.busy
			ml.mu.Unlock()
			if !busy && st.State != "recognized" && st.State != "completing" {
				return st
			}
		}
		t.Fatal("it did not finish")
		return moveLiveState{}
	}
	_ = done
	moveBringHost = func(*Host) bringHost { return bh }
	t.Cleanup(func() { moveBringHost = func(h *Host) bringHost { return hostBring{h} } })
	// a Set that is not a Move's: nothing
	os.WriteFile(filepath.Join(prefs, "BaseFiles", "Mine.abl"), songOf(90, testTrack{"midi", -1, nil}), 0o644) //nolint:errcheck
	h.lookAtLive([]string{prefs}, []string{cloud})
	if st := h.moveLiveDesk().st; st.State != "none" || live.creates != 0 {
		t.Fatalf("a Set that is not a Move's: %+v", st)
	}
	// a Move Set Live opened before its companion arrived: known when it arrives
	early := &Host{dataDir: t.TempDir(), modulesDir: h.modulesDir, settings: loadSettings(t.TempDir())}
	early.settings.update([]byte(`{"move_sets_off":true}`))                         //nolint:errcheck
	os.WriteFile(filepath.Join(prefs, "BaseFiles", "Set 2.abl"), set2Song(), 0o644) //nolint:errcheck
	early.lookAtLive([]string{prefs}, []string{cloud})
	if st := early.moveLiveDesk().st; st.State != "none" {
		t.Fatalf("with no companion yet: %+v", st)
	}
	os.MkdirAll(early.moveSetsDir(), 0o755) //nolint:errcheck
	cb, _ := os.ReadFile(filepath.Join(h.moveSetsDir(), set2ID+".json"))
	os.WriteFile(filepath.Join(early.moveSetsDir(), set2ID+".json"), cb, 0o644) //nolint:errcheck
	early.lookAtLive([]string{prefs}, []string{cloud})
	if st := early.moveLiveDesk().st; st.State != "off" || st.ID != set2ID {
		t.Fatalf("its companion came after the Set was opened, and it was not known: %+v", st)
	}
	os.Remove(filepath.Join(prefs, "BaseFiles", "Set 2.abl")) //nolint:errcheck
	// the Move's Set, opened from the Cloud
	time.Sleep(10 * time.Millisecond)
	os.WriteFile(filepath.Join(prefs, "BaseFiles", "Set 2.abl"), set2Song(), 0o644) //nolint:errcheck
	future := time.Now().Add(time.Second)
	os.Chtimes(filepath.Join(prefs, "BaseFiles", "Set 2.abl"), future, future) //nolint:errcheck
	h.lookAtLive([]string{prefs}, []string{cloud})
	st := complete()
	if st.State != "completed" || st.ID != set2ID || st.Move != "Set 2" || len(live.tracks) != 7 {
		t.Fatalf("after the Cloud's Set was opened: %+v, tracks %v", st, live.tracks)
	}
	// looked at again, and the Pung started again: not twice
	h.lookAtLive([]string{prefs}, []string{cloud})
	h2 := &Host{dataDir: h.dataDir, modulesDir: h.modulesDir, settings: h.settings}
	h2.lookAtLive([]string{prefs}, []string{cloud})
	time.Sleep(200 * time.Millisecond)
	if len(live.tracks) != 7 || h2.moveLiveDesk().st.State != "completed" {
		t.Fatalf("completed again: tracks %v, %+v", live.tracks, h2.moveLiveDesk().st)
	}
	// Live started again with the same Set (Live copies the file it opens with the file's own time, so its copy is the
	// same): looked at again, and completed where it was not (an instrument installed for it waited for that start)
	h4 := &Host{dataDir: t.TempDir(), modulesDir: h.modulesDir, settings: loadSettings(t.TempDir())}
	os.MkdirAll(h4.moveSetsDir(), 0o755) //nolint:errcheck
	cb4, _ := os.ReadFile(filepath.Join(h.moveSetsDir(), set2ID+".json"))
	os.WriteFile(filepath.Join(h4.moveSetsDir(), set2ID+".json"), cb4, 0o644) //nolint:errcheck
	started := time.Now().Add(-time.Hour)
	oldStarted := liveStartedNow
	liveStartedNow = func() (time.Time, bool) { return started, true }
	t.Cleanup(func() { liveStartedNow = oldStarted })
	h4.settings.update([]byte(`{"move_sets_off":true}`)) //nolint:errcheck
	h4.lookAtLive([]string{prefs}, []string{cloud})
	h4.setMoveLive(moveLiveState{State: "restart"}) // (as it stood: waiting for Live's next start)
	h4.lookAtLive([]string{prefs}, []string{cloud})
	if st := h4.moveLiveDesk().st; st.State != "restart" {
		t.Fatalf("looked at again with nothing changed: %+v", st)
	}
	started = time.Now()
	h4.lookAtLive([]string{prefs}, []string{cloud})
	if st := h4.moveLiveDesk().st; st.State != "off" || st.ID != set2ID {
		t.Fatalf("Live started again with the same Set, and it was not looked at again: %+v", st)
	}
	// with the switch off: only said
	h3 := &Host{dataDir: t.TempDir(), modulesDir: h.modulesDir, settings: loadSettings(t.TempDir())}
	os.MkdirAll(h3.moveSetsDir(), 0o755) //nolint:errcheck
	b, _ := os.ReadFile(filepath.Join(h.moveSetsDir(), set2ID+".json"))
	os.WriteFile(filepath.Join(h3.moveSetsDir(), set2ID+".json"), b, 0o644) //nolint:errcheck
	h3.settings.update([]byte(`{"move_sets_off":true}`))                    //nolint:errcheck
	h3.lookAtLive([]string{prefs}, []string{cloud})
	if st := h3.moveLiveDesk().st; st.State != "off" || len(live.tracks) != 7 {
		t.Fatalf("with the switch off: %+v, tracks %v", st, live.tracks)
	}
}

// The Move set to replace: a slot's Pung instrument and effects go in place of the Move's own devices on the track
// that played it (the clips stay there, and the track's name, input and mixer); a slot with a MIDI effect, which in
// Live plays on a track of its own, gets a track of its own as the other way, and that is said; nothing twice.
func TestTheMoveSetToReplacePutsASlotInPlaceOfItsTracksInstrument(t *testing.T) {
	_, c, live, bh := moveStageMode(t, true)
	if c.Mode != moveModeReplace {
		t.Fatalf("the companion says %q, the Move is set to replace", c.Mode)
	}
	tracks, _ := liveTrackRows()
	now := &bringState{}
	left, err := bringMoveSlotsWith(bh, c, tracks, func(f func(*bringState)) { f(now) })
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(live.on[3], ","); got != "Vivace" {
		t.Fatalf("the Move's track 4 holds %q, want Vivace in place of the Move's devices", got)
	}
	if live.tracks[3] != "4-MIDI" || live.routing[3] != nil || live.set[3] != nil {
		t.Fatalf("the Move's track 4 was renamed, rerouted or its mixer changed: %q %v %v", live.tracks[3], live.routing[3], live.set[3])
	}
	if strings.Join(live.tracks, ",") != "1-MIDI,2-MIDI,3-Audio,4-MIDI,Slot 2 · arp,Slot 2 · Braids" {
		t.Fatalf("Live's tracks are %v (Slot 4 in place, Slot 2 on tracks of its own)", live.tracks)
	}
	if strings.Join(live.on[1], ",") != "Bass Rack" || strings.Join(live.on[0], ",") != "Drum Rack" {
		t.Fatalf("a Move track that played no replaced slot was touched: %v %v", live.on[0], live.on[1])
	}
	if r := live.routing[4]; r == nil || r["input_type"] != "2-MIDI" {
		t.Fatalf("Slot 2's own track takes its notes from %v, want 2-MIDI", r)
	}
	if len(left) != 1 || !strings.Contains(left[0], "Slot 2") || !strings.Contains(left[0], "MIDI effect") {
		t.Fatalf("what was said: %v", left)
	}
	// again: nothing twice
	tracks, _ = liveTrackRows()
	if _, err := bringMoveSlotsWith(bh, c, tracks, func(f func(*bringState)) { f(now) }); err != nil || len(live.tracks) != 6 || strings.Join(live.on[3], ",") != "Vivace" {
		t.Fatalf("brought again: %v, tracks %v, track 4 %v", err, live.tracks, live.on[3])
	}
}

// In place, the Move's devices go only once the slot's instrument has arrived on the track (in Live, an instrument
// loaded onto a track replaces the one there); where one cannot be taken off, it plays beside the slot's and that is
// said; where the slot's instrument does not arrive, the Move's own stays as it was (before 2026-12-09 the track was
// emptied first, and a load that failed left it with nothing).
func TestASlotWhoseTrackCannotBeClearedGetsATrackOfItsOwn(t *testing.T) {
	_, c, live, bh := moveStageMode(t, true)
	live.noDelete = true
	tracks, _ := liveTrackRows()
	now := &bringState{}
	if _, err := bringMoveSlotsWith(bh, c, tracks, func(f func(*bringState)) { f(now) }); err != nil {
		t.Fatal(err)
	}
	if strings.Join(live.on[3], ",") != "Saw Peak,Reverb,Vivace" || len(live.tracks) != 6 {
		t.Fatalf("the Move's track 4 holds %v; tracks %v", live.on[3], live.tracks)
	}
	said := strings.Join(now.Left, " | ")
	if !strings.Contains(said, "could not be taken off") {
		t.Fatalf("it says %q", said)
	}
	// the slot's instrument does not arrive: the Move's own stays, untouched
	_, c2, live2, bh2 := moveStageMode(t, true)
	bh2.silent = "Vivace"
	tracks, _ = liveTrackRows()
	now2 := &bringState{}
	if _, err := bringMoveSlotsWith(bh2, c2, tracks, func(f func(*bringState)) { f(now2) }); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(strings.Join(live2.on[3], ","), "Saw Peak,Reverb") || !strings.Contains(strings.Join(now2.Left, " | "), "stays on") {
		t.Fatalf("a slot that did not arrive: track 4 holds %v; it says %q", live2.on[3], strings.Join(now2.Left, " | "))
	}
}

// The Move's setting changed: every companion says so at the next look, though no Set's files changed.
func TestTheMovesSettingReachesEveryCompanion(t *testing.T) {
	home := schwungHomeForTest(t)
	writeSong(t, home, set2ID, "Set 2", set2Song())
	h := &Host{dataDir: t.TempDir(), modulesDir: filepath.Join(home, "modules"), settings: loadSettings(t.TempDir())}
	seen := map[string]string{}
	h.keepMoveCompanions(home, seen)
	if c := h.moveCompanions()[0]; c.Mode != "" {
		t.Fatalf("mode %q before the setting", c.Mode)
	}
	h.settings.update([]byte(`{"move_sets_replace":true}`)) //nolint:errcheck
	if n := h.keepMoveCompanions(home, seen); n != 1 || h.moveCompanions()[0].Mode != moveModeReplace {
		t.Fatalf("%d written after the setting changed; mode %q", n, h.moveCompanions()[0].Mode)
	}
}

// Completing is done only to the Set Live has open: asked for another Move Set (a press on a page left open, a Set
// opened meanwhile), nothing is done to Live's tracks; and a Live Set of Live's own opened since (.als) is no Move's,
// so nothing is said of the one before (found on the owner's Mac, 2026-12-09: a completion asked for one Set put its
// instrument onto the next one Live had open).
func TestOnlyTheSetLiveHasOpenIsCompleted(t *testing.T) {
	h, c, live, bh := moveStage(t)
	moveBringHost = func(*Host) bringHost { return bh }
	t.Cleanup(func() { moveBringHost = func(h *Host) bringHost { return hostBring{h} } })
	oldLoaded := moveLiveLoaded
	moveLiveLoaded = 2 * time.Second
	t.Cleanup(func() { moveLiveLoaded = oldLoaded })
	prefs := filepath.Join(t.TempDir(), "Live 13.0b29")
	os.MkdirAll(filepath.Join(prefs, "BaseFiles"), 0o755) //nolint:errcheck
	h.settings.update([]byte(`{"move_sets_off":true}`))   //nolint:errcheck
	// Live opens a Set of its own: the Move's Set is not open, so nothing is done
	os.WriteFile(filepath.Join(prefs, "BaseFiles", "DefaultLiveSet.als"), []byte{0x1f, 0x8b, 8, 0}, 0o644) //nolint:errcheck
	h.lookAtLive([]string{prefs}, nil)
	h.completeMoveSet(c, "", true)
	if live.creates != 0 {
		t.Fatalf("Live's own Set was completed with the Move's slots: tracks %v", live.tracks)
	}
	if st := h.moveLiveDesk().st; st.State != "none" {
		t.Fatalf("with Live's own Set open: %+v", st)
	}
	// the Move's Set opened: recognized (the switch is off: only said)
	os.WriteFile(filepath.Join(prefs, "BaseFiles", "Set 2.abl"), set2Song(), 0o644) //nolint:errcheck
	future := time.Now().Add(time.Second)
	os.Chtimes(filepath.Join(prefs, "BaseFiles", "Set 2.abl"), future, future) //nolint:errcheck
	h.lookAtLive([]string{prefs}, nil)
	if st := h.moveLiveDesk().st; st.State != "off" {
		t.Fatalf("the Move's Set opened: %+v", st)
	}
	sum := h.moveLiveDesk().sum
	// Live's own Set opened again before the press: the press does nothing, and the Move's Set is not spoken of
	later := time.Now().Add(2 * time.Second)
	os.Chtimes(filepath.Join(prefs, "BaseFiles", "DefaultLiveSet.als"), later, later) //nolint:errcheck
	h.lookAtLive([]string{prefs}, nil)
	h.completeMoveSet(c, sum, true)
	if live.creates != 0 {
		t.Fatalf("a press for the Move's Set completed Live's own: tracks %v", live.tracks)
	}
	if st := h.moveLiveDesk().st; st.State != "none" {
		t.Fatalf("Live's own Set open again, it still says %+v", st)
	}
	// the Move's Set open once more: the press completes it
	latest := time.Now().Add(3 * time.Second)
	os.Chtimes(filepath.Join(prefs, "BaseFiles", "Set 2.abl"), latest, latest) //nolint:errcheck
	h.lookAtLive([]string{prefs}, nil)
	h.completeMoveSet(c, h.moveLiveDesk().sum, true)
	if live.creates == 0 || h.moveLiveDesk().st.State != "completed" {
		t.Fatalf("the Move's Set open, the press did nothing: %+v", h.moveLiveDesk().st)
	}
}

// The same Move Set opened again (Live writes a new copy with the original's time: a fresh Set without its slots) is
// completed again; looked at again within one opening, it is not.
func TestTheSameSetOpenedAgainIsCompletedAgain(t *testing.T) {
	h, _, live, bh := moveStage(t)
	moveBringHost = func(*Host) bringHost { return bh }
	t.Cleanup(func() { moveBringHost = func(h *Host) bringHost { return hostBring{h} } })
	prefs := filepath.Join(t.TempDir(), "Live 13.0b29")
	os.MkdirAll(filepath.Join(prefs, "BaseFiles"), 0o755) //nolint:errcheck
	base := filepath.Join(prefs, "BaseFiles", "Set 2.abl")
	when := time.Date(2026, 12, 8, 19, 40, 0, 0, time.UTC) // (the Cloud file's own time, which Live's copy keeps)
	open := func() {
		os.Remove(base)                       //nolint:errcheck
		os.WriteFile(base, set2Song(), 0o644) //nolint:errcheck
		os.Chtimes(base, when, when)          //nolint:errcheck
		live.tracks = live.tracks[:4]         // (a fresh Set: the Move's tracks alone)
		live.on = map[int][]string{3: {"Saw Peak"}}
	}
	wait := func() moveLiveState {
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			ml := h.moveLiveDesk()
			ml.mu.Lock()
			st, busy := ml.st, ml.busy
			ml.mu.Unlock()
			if !busy && st.State != "recognized" && st.State != "completing" {
				return st
			}
		}
		t.Fatal("it did not finish")
		return moveLiveState{}
	}
	open()
	h.lookAtLive([]string{prefs}, nil)
	if st := wait(); st.State != "completed" || len(live.tracks) != 7 {
		t.Fatalf("first opening: %+v, tracks %v", st, live.tracks)
	}
	h.lookAtLive([]string{prefs}, nil) // (looked at again: the same opening)
	time.Sleep(100 * time.Millisecond)
	if len(live.tracks) != 7 {
		t.Fatalf("completed twice in one opening: %v", live.tracks)
	}
	time.Sleep(20 * time.Millisecond)
	open() // opened again: a new copy, the same bytes and the same time
	h.lookAtLive([]string{prefs}, nil)
	if st := wait(); st.State != "completed" || len(live.tracks) != 7 || live.tracks[6] != "Slot 4 · Vivace" {
		t.Fatalf("opened again, it was not completed again: %+v, tracks %v", st, live.tracks)
	}
}

// fourSlotHome: a Move Set whose four Schwung slots are all in use, each a chain: Slot 1 a MIDI effect, an instrument
// and an effect; Slot 2 an instrument and an effect; Slot 3 two MIDI effects and an instrument; Slot 4 an instrument
// alone. Its song: four MIDI tracks, each sending its notes on its own channel, each with a clip.
const fourID = "0f4a1c2d-3b4e-4f50-8a6b-7c8d9e0f1a2b"

func fourSlotHome(t *testing.T) string {
	t.Helper()
	home := filepath.Join(t.TempDir(), "schwung")
	w := func(p, s string) {
		os.MkdirAll(filepath.Dir(filepath.Join(home, p)), 0o755) //nolint:errcheck
		if err := os.WriteFile(filepath.Join(home, p), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for id, name := range map[string]string{"braids": "Braids", "obxd": "OB-Xd", "plaits": "Plaits", "tablor": "Tablor"} {
		w("modules/sound_generators/"+id+"/module.json", `{"id":"`+id+`","name":"`+name+`"}`)
	}
	w("modules/midi_fx/arp/module.json", `{"id":"arp","name":"Arp"}`)
	w("modules/midi_fx/chord/module.json", `{"id":"chord","name":"Chord"}`)
	w("modules/audio_fx/freeverb/module.json", `{"id":"freeverb","name":"Freeverb"}`)
	st := "set_state/" + fourID + "/"
	w(st+"slot_0.json", `{"chain":{"receive_channel":1,"midi_fx":[{"type":"arp","params":{"state":{"rate":2}}}],
		"synth":{"module":"braids","config":{"state":{"timbre":0.4}}},"audio_fx":[{"type":"freeverb","params":{}}]}}`)
	w(st+"slot_1.json", `{"chain":{"receive_channel":2,"synth":{"module":"obxd","config":{"state":{"p":1}}},
		"audio_fx":[{"type":"freeverb","params":{}}]}}`)
	w(st+"slot_2.json", `{"chain":{"receive_channel":3,"midi_fx":[{"type":"chord","params":{"state":{"type":"major"}}},{"type":"arp","params":{}}],
		"synth":{"module":"plaits","config":{"state":{"m":3}}}}}`)
	w(st+"slot_3.json", `{"chain":{"receive_channel":4,"synth":{"module":"tablor","config":{"state":"TBLR2;flt_freq=75"}}}}`)
	w(st+"shadow_chain_config.json", `{"slots":[{"channel":1,"volume":1},{"channel":2,"volume":0.7,"pan":0.3},{"channel":3,"volume":1},{"channel":4,"volume":1,"muted":1}]}`)
	writeSong(t, home, fourID, "Four", fourSong())
	return home
}

func fourSong() []byte {
	return songOf(124,
		testTrack{"midi", 0, map[int][][2]float64{0: {{48, 0}, {52, 1}}}},
		testTrack{"midi", 1, map[int][][2]float64{0: {{36, 0}, {36, 2}}}},
		testTrack{"midi", 2, map[int][][2]float64{0: {{60, 0}}}},
		testTrack{"midi", 3, map[int][][2]float64{1: {{72, 0}, {74, 0.5}}}})
}

// four slots, both ways
func fourStage(t *testing.T, replace bool) (*moveCompanion, *fakeLive, *fakeBring) {
	t.Helper()
	home := fourSlotHome(t)
	h := &Host{dataDir: t.TempDir(), modulesDir: filepath.Join(home, "modules"), settings: loadSettings(t.TempDir())}
	if replace {
		h.settings.update([]byte(`{"move_sets_replace":true}`)) //nolint:errcheck
	}
	if n := h.keepMoveCompanions(home, nil); n != 1 {
		t.Fatalf("%d companions", n)
	}
	c := h.moveCompanions()[0]
	live, bh, _ := bringStage(t)
	live.tracks = []string{"1-MIDI", "2-MIDI", "3-MIDI", "4-MIDI"}
	live.on = map[int][]string{0: {"Kit"}, 1: {"Bass"}, 2: {"Keys"}, 3: {"Lead"}}
	return c, live, bh
}

// All four slots, each a chain, on tracks of their own: every MIDI effect on a track of its own, chained to the next
// and the first fed by the Move track; the instrument's track with its audio effects and the slot's strip; the Move's
// four tracks untouched; nothing twice.
func TestFourSlotsWithChainsComeOnTracksOfTheirOwn(t *testing.T) {
	c, live, bh := fourStage(t, false)
	if len(c.Slots) != 4 {
		t.Fatalf("%d slots in the companion", len(c.Slots))
	}
	tracks, _ := liveTrackRows()
	now := &bringState{}
	left, err := bringMoveSlotsWith(bh, c, tracks, func(f func(*bringState)) { f(now) })
	if err != nil || len(left) != 0 {
		t.Fatalf("%v, left %v", err, left)
	}
	want := []struct{ name, holds, from string }{
		{"Slot 1 · Arp", "Arp", "1-MIDI"},
		{"Slot 1 · Braids", "Braids,Freeverb", "Slot 1 · Arp"},
		{"Slot 2 · OB-Xd", "Obxd,Freeverb", "2-MIDI"},
		{"Slot 3 · Chord", "Chord", "3-MIDI"},
		{"Slot 3 · Arp", "Arp", "Slot 3 · Chord"},
		{"Slot 3 · Plaits", "Plaits", "Slot 3 · Arp"},
		{"Slot 4 · Tablor", "Tablor", "4-MIDI"},
	}
	if len(live.tracks) != 4+len(want) {
		t.Fatalf("Live's tracks are %v", live.tracks)
	}
	for i, w := range want {
		n := 4 + i
		if live.tracks[n] != w.name || strings.Join(live.on[n], ",") != w.holds || live.routing[n]["input_type"] != w.from || live.set[n]["monitoring"] != 0 {
			t.Errorf("track %d: %q holds %v, input %v, set %v; want %+v", n+1, live.tracks[n], live.on[n], live.routing[n]["input_type"], live.set[n], w)
		}
	}
	for i, had := range []string{"Kit", "Bass", "Keys", "Lead"} {
		if strings.Join(live.on[i], ",") != had || live.routing[i] != nil {
			t.Errorf("the Move's track %d was touched: %v", i+1, live.on[i])
		}
	}
	if live.set[6]["pan"] != 0.3 || live.set[10]["mute"] != true || live.set[4]["pan"] != nil {
		t.Errorf("the strips: slot 2 %v, slot 4 %v, slot 1's MIDI effect %v", live.set[6], live.set[10], live.set[4])
	}
	tracks, _ = liveTrackRows()
	if _, err := bringMoveSlotsWith(bh, c, tracks, func(f func(*bringState)) { f(now) }); err != nil || len(live.tracks) != 11 {
		t.Fatalf("brought again: %v, %d tracks", err, len(live.tracks))
	}
}

// All four slots, the Move set to replace: the slots without a MIDI effect (2 and 4) in place of their Move tracks'
// instruments; those with one (1 and 3) on tracks of their own, chained as the other way, and that is said; nothing twice.
func TestFourSlotsWithChainsTheMoveSetToReplace(t *testing.T) {
	c, live, bh := fourStage(t, true)
	tracks, _ := liveTrackRows()
	now := &bringState{}
	left, err := bringMoveSlotsWith(bh, c, tracks, func(f func(*bringState)) { f(now) })
	if err != nil {
		t.Fatal(err)
	}
	// Slot 2 in place; Slot 4 was muted on the Move: a muted track of its own, the Move's Lead plays on (2026-12-09)
	if strings.Join(live.on[1], ",") != "Obxd,Freeverb" || strings.Join(live.on[3], ",") != "Lead" {
		t.Fatalf("in place: track 2 %v, track 4 %v", live.on[1], live.on[3])
	}
	if strings.Join(live.on[0], ",") != "Kit" || strings.Join(live.on[2], ",") != "Keys" {
		t.Fatalf("tracks 1 and 3 (their slots have MIDI effects) were touched: %v %v", live.on[0], live.on[2])
	}
	if strings.Join(live.tracks[4:], ",") != "Slot 1 · Arp,Slot 1 · Braids,Slot 3 · Chord,Slot 3 · Arp,Slot 3 · Plaits,Slot 4 · Tablor" {
		t.Fatalf("tracks of their own: %v", live.tracks[4:])
	}
	if live.set[9]["mute"] != true || live.routing[9]["input_type"] != "4-MIDI" {
		t.Fatalf("Slot 4's own track: %v, %v", live.set[9], live.routing[9])
	}
	// (tracks 5..9: Slot 1 · Arp, Slot 1 · Braids, Slot 3 · Chord, Slot 3 · Arp, Slot 3 · Plaits)
	if live.routing[4]["input_type"] != "1-MIDI" || live.routing[5]["input_type"] != "Slot 1 · Arp" ||
		live.routing[6]["input_type"] != "3-MIDI" || live.routing[7]["input_type"] != "Slot 3 · Chord" || live.routing[8]["input_type"] != "Slot 3 · Arp" {
		t.Fatalf("their inputs: %v %v %v %v %v", live.routing[4], live.routing[5], live.routing[6], live.routing[7], live.routing[8])
	}
	for n := 4; n <= 8; n++ {
		if live.set[n]["monitoring"] != 0 {
			t.Fatalf("track %d is not monitoring In: %v", n+1, live.set[n])
		}
	}
	if all := strings.Join(left, " | "); len(left) != 3 || !strings.Contains(all, "Slot 1") || !strings.Contains(all, "Slot 3") || !strings.Contains(all, "muted") {
		t.Fatalf("what was said: %v", left)
	}
	tracks, _ = liveTrackRows()
	if _, err := bringMoveSlotsWith(bh, c, tracks, func(f func(*bringState)) { f(now) }); err != nil || len(live.tracks) != 10 ||
		strings.Join(live.on[1], ",") != "Obxd,Freeverb" || strings.Join(live.on[3], ",") != "Lead" {
		t.Fatalf("brought again: %v, tracks %v, %v %v", err, live.tracks, live.on[1], live.on[3])
	}
}

// After a restart asked for a Move Set (its instruments were installed for it), the Set the next Live opens first is
// that Move Set where its tracks are, exactly, whatever its file: on a Push the Set is saved before Live is restarted,
// so it comes back as a Live Set of Live's own (.als), no longer the Move's song. Live's own default is passed over;
// the same Live (not started again) is not a restart; a Set with other tracks ends the wait without a change; the wait
// survives Pung starting again (as it does with Live on a Push, and by itself on a computer after an install).
func TestASetThatWaitedForLivesRestartIsCompletedWhenItComesBackSaved(t *testing.T) {
	h, c, live, bh := moveStage(t)
	moveBringHost = func(*Host) bringHost { return bh }
	t.Cleanup(func() { moveBringHost = func(h *Host) bringHost { return hostBring{h} } })
	oldLoaded, oldStarted := moveLiveLoaded, liveStartedNow
	moveLiveLoaded = 3 * time.Second
	started := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	liveStartedNow = func() (time.Time, bool) { return started, true }
	t.Cleanup(func() { moveLiveLoaded, liveStartedNow = oldLoaded, oldStarted })
	prefs := filepath.Join(t.TempDir(), "Live 13.0b29")
	os.MkdirAll(filepath.Join(prefs, "BaseFiles"), 0o755) //nolint:errcheck
	als := func(name string) {
		dir := filepath.Join(prefs, "BaseFiles")
		ents, _ := os.ReadDir(dir)
		for _, e := range ents {
			os.Remove(filepath.Join(dir, e.Name())) //nolint:errcheck
		}
		os.WriteFile(filepath.Join(dir, name), []byte("\x1f\x8b not a song: a Live Set of Live's own"), 0o644) //nolint:errcheck
	}
	wait := func() moveLiveState {
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			ml := h.moveLiveDesk()
			ml.mu.Lock()
			st, busy := ml.st, ml.busy
			ml.mu.Unlock()
			if !busy && st.State != "recognized" && st.State != "completing" {
				return st
			}
		}
		t.Fatal("it did not finish")
		return moveLiveState{}
	}
	h.setPending(c)
	// Pung starts again (an Apply): the wait is kept
	h = &Host{dataDir: h.dataDir, modulesDir: h.modulesDir, settings: h.settings}
	if p := h.moveLiveDesk().pending; p == nil || p.ID != c.ID {
		t.Fatalf("the wait did not survive Pung's restart: %+v", p)
	}
	// the same Live, with a Set saved: not a restart, nothing done
	als("Set 2.als")
	h.lookAtLive([]string{prefs}, nil)
	time.Sleep(100 * time.Millisecond)
	if len(live.tracks) != 4 || h.moveLiveDesk().pending == nil {
		t.Fatalf("acted before Live started again: tracks %v", live.tracks)
	}
	// Live starts again: its own default first (passed over), then the saved Set, whose tracks are the Move's
	started = started.Add(time.Minute)
	als("DefaultLiveSet.als")
	h.lookAtLive([]string{prefs}, nil)
	time.Sleep(100 * time.Millisecond)
	if p := h.moveLiveDesk().pending; len(live.tracks) != 4 || p == nil || p.Tried {
		t.Fatalf("Live's own default Set was taken for the Move Set: tracks %v, %+v", live.tracks, p)
	}
	als("Set 2 saved.als")
	h.lookAtLive([]string{prefs}, nil)
	if st := wait(); st.State != "completed" || len(live.tracks) != 7 {
		t.Fatalf("the saved Set after Live's restart was not completed: %+v, tracks %v", st, live.tracks)
	}
	if _, err := os.Stat(filepath.Join(h.dataDir, "movesets-pending.json")); h.moveLiveDesk().pending != nil || err == nil {
		t.Fatal("the wait was not over after the completion")
	}
	// another wait; the next Live opens a Set with other tracks first: nothing done, and the wait is over
	live.tracks = []string{"1-MIDI", "2-Audio"}
	h.setPending(c)
	started = started.Add(time.Minute)
	als("Mine.als")
	h.lookAtLive([]string{prefs}, nil)
	if st := wait(); st.State != "none" || len(live.tracks) != 2 {
		t.Fatalf("a Set with other tracks was completed: %+v, tracks %v", st, live.tracks)
	}
	live.tracks = []string{"1-MIDI", "2-MIDI", "3-Audio", "4-MIDI"}
	als("Set 2 again.als")
	h.lookAtLive([]string{prefs}, nil)
	time.Sleep(200 * time.Millisecond)
	if len(live.tracks) != 4 {
		t.Fatalf("the wait was asked twice: tracks %v", live.tracks)
	}
}
