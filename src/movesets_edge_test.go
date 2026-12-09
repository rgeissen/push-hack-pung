package main

// movesets_edge_test.go: the edge cases of a Move Set in Live found by the review of 2026-12-09
// (docs/MOVE-EDGE-CASES.md, L-numbers), each held here.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// waitMoveLive: the completion's state once it has finished
func waitMoveLive(t *testing.T, h *Host) moveLiveState {
	t.Helper()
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

// L2: in place, one Move track takes one slot: a second slot fed by the same track gets a track of its own, and
// never takes the first one's instrument off (it did, swapping them at every completion).
func TestOneMoveTrackTakesOneSlotInPlace(t *testing.T) {
	home := fourSlotHome(t)
	// Slot 4 listens on channel 2 as well, and is not muted: Slots 2 and 4 are both fed by Move track 2
	os.WriteFile(filepath.Join(home, "set_state", fourID, "slot_3.json"), []byte(`{"chain":{"receive_channel":2,"synth":{"module":"tablor","config":{"state":"TBLR2;flt_freq=75"}}}}`), 0o644)                           //nolint:errcheck
	os.WriteFile(filepath.Join(home, "set_state", fourID, "shadow_chain_config.json"), []byte(`{"slots":[{"channel":1,"volume":1},{"channel":2,"volume":1},{"channel":3,"volume":1},{"channel":2,"volume":1}]}`), 0o644) //nolint:errcheck
	h := &Host{dataDir: t.TempDir(), modulesDir: filepath.Join(home, "modules"), settings: loadSettings(t.TempDir())}
	h.settings.update([]byte(`{"move_sets_replace":true}`)) //nolint:errcheck
	h.keepMoveCompanions(home, nil)
	c := h.moveCompanions()[0]
	live, bh, _ := bringStage(t)
	live.tracks = []string{"1-MIDI", "2-MIDI", "3-MIDI", "4-MIDI"}
	live.on = map[int][]string{0: {"Kit"}, 1: {"Bass"}, 2: {"Keys"}, 3: {"Lead"}}
	tracks, _ := liveTrackRows()
	now := &bringState{}
	left, err := bringMoveSlotsWith(bh, c, tracks, func(f func(*bringState)) { f(now) })
	if err != nil {
		t.Fatal(err)
	}
	now.Left = append(now.Left, left...)
	if strings.Join(live.on[1], ",") != "Obxd,Freeverb" {
		t.Fatalf("Move track 2 holds %v", live.on[1])
	}
	n := len(live.tracks) - 1
	if live.tracks[n] != "Slot 4 · Tablor" || strings.Join(live.on[n], ",") != "Tablor" || live.routing[n]["input_type"] != "2-MIDI" {
		t.Fatalf("Slot 4: %q holds %v, routing %v", live.tracks[n], live.on[n], live.routing[n])
	}
	if !strings.Contains(strings.Join(now.Left, " | "), "takes the place of the Move's instrument on that track") {
		t.Fatalf("it says %q", strings.Join(now.Left, " | "))
	}
}

// L4: nothing is changed where Live's tracks are no longer the Move Set's as it opened (a track added, moved or
// removed meanwhile): in place it would have taken another track's instrument off.
func TestNothingChangesWhereLivesTracksAreNotTheMoveSets(t *testing.T) {
	h, c, live, bh := moveStageMode(t, true)
	moveBringHost = func(*Host) bringHost { return bh }
	t.Cleanup(func() { moveBringHost = func(h *Host) bringHost { return hostBring{h} } })
	prefs := filepath.Join(t.TempDir(), "Live 13.0b29")
	os.MkdirAll(filepath.Join(prefs, "BaseFiles"), 0o755)                           //nolint:errcheck
	os.WriteFile(filepath.Join(prefs, "BaseFiles", "Set 2.abl"), set2Song(), 0o644) //nolint:errcheck
	h.settings.update([]byte(`{"move_sets_off":true}`))                             //nolint:errcheck
	h.lookAtLive([]string{prefs}, nil)
	// the player put a track in front of the Move's
	live.tracks = append([]string{"My Track"}, live.tracks...)
	live.on = map[int][]string{0: {"My Synth"}, 1: {"Drum Rack"}, 2: {"Bass Rack"}, 4: {"Saw Peak", "Reverb"}}
	h.completeMoveSet(c, h.moveLiveDesk().sum, true)
	st := waitMoveLive(t, h)
	if st.State != "failed" || !strings.Contains(st.Why, "not the Move Set's") || len(live.tracks) != 5 || strings.Join(live.on[0], ",") != "My Synth" {
		t.Fatalf("%+v; tracks %v; on %v", st, live.tracks, live.on)
	}
}

// L9: a Set opened a while ago (a Pung that starts late, a companion that arrives late) is offered, not completed by
// itself under the player's hands.
func TestASetOpenedLongAgoIsOfferedNotCompleted(t *testing.T) {
	h, _, live, bh := moveStage(t)
	moveBringHost = func(*Host) bringHost { return bh }
	old := moveLiveAuto
	moveLiveAuto = 0
	t.Cleanup(func() { moveBringHost = func(h *Host) bringHost { return hostBring{h} }; moveLiveAuto = old })
	prefs := filepath.Join(t.TempDir(), "Live 13.0b29")
	os.MkdirAll(filepath.Join(prefs, "BaseFiles"), 0o755)                           //nolint:errcheck
	os.WriteFile(filepath.Join(prefs, "BaseFiles", "Set 2.abl"), set2Song(), 0o644) //nolint:errcheck
	time.Sleep(10 * time.Millisecond)
	h.lookAtLive([]string{prefs}, nil)
	time.Sleep(100 * time.Millisecond)
	if st := h.moveLiveDesk().st; st.State != "ask" || len(live.tracks) != 4 {
		t.Fatalf("%+v, tracks %v", st, live.tracks)
	}
}

// L10: a slot no Move track plays takes what is played into it: monitoring Auto, never In on All Ins (it played every
// note played anywhere, a controller keyboard included).
func TestASlotWithNoFeedIsNotMonitoringEverything(t *testing.T) {
	home := fourSlotHome(t)
	os.WriteFile(filepath.Join(home, "set_state", fourID, "shadow_chain_config.json"), []byte(`{"slots":[{"channel":1,"volume":1},{"channel":2,"volume":1},{"channel":3,"volume":1},{"channel":9,"volume":1}]}`), 0o644) //nolint:errcheck
	os.WriteFile(filepath.Join(home, "set_state", fourID, "slot_3.json"), []byte(`{"chain":{"receive_channel":9,"synth":{"module":"tablor","config":{"state":"x"}}}}`), 0o644)                                           //nolint:errcheck
	h := &Host{dataDir: t.TempDir(), modulesDir: filepath.Join(home, "modules"), settings: loadSettings(t.TempDir())}
	h.keepMoveCompanions(home, nil)
	c := h.moveCompanions()[0]
	live, bh, _ := bringStage(t)
	live.tracks = []string{"1-MIDI", "2-MIDI", "3-MIDI", "4-MIDI"}
	live.on = map[int][]string{}
	tracks, _ := liveTrackRows()
	if _, err := bringMoveSlotsWith(bh, c, tracks, func(f func(*bringState)) {}); err != nil {
		t.Fatal(err)
	}
	n := len(live.tracks) - 1
	if live.tracks[n] != "Slot 4 · Tablor" || live.set[n]["monitoring"] != 1 || live.routing[n] != nil {
		t.Fatalf("Slot 4: %q, set %v, routing %v", live.tracks[n], live.set[n], live.routing[n])
	}
}

// L13: slots emptied on the Move are not brought back: the companion says they are empty, and Live's Set is left alone.
func TestSlotsEmptiedOnTheMoveAreNotBroughtBack(t *testing.T) {
	home := schwungHomeForTest(t)
	writeSong(t, home, set2ID, "Set 2", set2Song())
	h := &Host{dataDir: t.TempDir(), modulesDir: filepath.Join(home, "modules"), settings: loadSettings(t.TempDir())}
	h.keepMoveCompanions(home, nil)
	if c := h.companionOf(set2ID); c == nil || len(c.Slots) == 0 {
		t.Fatalf("no companion first: %+v", c)
	}
	for _, n := range []string{"slot_1.json", "slot_3.json"} {
		os.WriteFile(filepath.Join(home, "set_state", set2ID, n), []byte("{}"), 0o644) //nolint:errcheck
	}
	if n := h.keepMoveCompanions(home, nil); n != 1 {
		t.Fatalf("%d companions written", n)
	}
	if c := h.companionOf(set2ID); c == nil || len(c.Slots) != 0 {
		t.Fatalf("emptied: %+v", c)
	}
	live, _, _ := bringStage(t)
	live.tracks = []string{"1-MIDI", "2-MIDI", "3-Audio", "4-MIDI"}
	prefs := filepath.Join(t.TempDir(), "Live 13.0b29")
	os.MkdirAll(filepath.Join(prefs, "BaseFiles"), 0o755)                           //nolint:errcheck
	os.WriteFile(filepath.Join(prefs, "BaseFiles", "Set 2.abl"), set2Song(), 0o644) //nolint:errcheck
	h.lookAtLive([]string{prefs}, nil)
	time.Sleep(100 * time.Millisecond)
	if st := h.moveLiveDesk().st; st.State != "none" || len(live.tracks) != 4 {
		t.Fatalf("%+v, tracks %v", st, live.tracks)
	}
}

// L7: without a Cloud id and without notes to go by, a Set of the same tracks is sure only under the Move Set's own
// name: any Set of empty MIDI tracks was "the Move's" before.
func TestASetWithoutNotesIsSureOnlyUnderItsName(t *testing.T) {
	song := songOf(120, testTrack{"midi", -1, nil}, testTrack{"midi", -1, nil}, testTrack{"midi", -1, nil}, testTrack{"midi", -1, nil})
	mine, _ := printSong(song, "Set 7")
	other, _ := printSong(song, "Untitled")
	c := &moveCompanion{ID: set2ID, Print: *mine, Slots: []moveSlot{{Slot: 1, Channel: 1, Feeds: []int{0}, Track: "Slot 1 · Braids"}}}
	if m := matchMove(other, "", []*moveCompanion{c}); m.Comp != c || m.Sure {
		t.Fatalf("another Set of empty tracks: %+v", m)
	}
	if m := matchMove(mine, "", []*moveCompanion{c}); m.Comp != c || !m.Sure {
		t.Fatalf("the Move Set itself: %+v", m)
	}
}

// L12: a Set and its copy on the Move are byte for byte the same in the Cloud: the copy whose slots are known here is it.
func TestOfIdenticalCloudCopiesTheOneWithSlotsIsIt(t *testing.T) {
	cloud := t.TempDir()
	const copyID = "0a0a0a0a-1b1b-4c2c-8d3d-4e4e4e4e4e4e"
	for _, id := range []string{set2ID, copyID} {
		os.MkdirAll(filepath.Join(cloud, id, "Set 2"), 0o755)                           //nolint:errcheck
		os.WriteFile(filepath.Join(cloud, id, "Set 2", "Set 2.abl"), set2Song(), 0o644) //nolint:errcheck
	}
	ml := &moveLive{}
	comps := []*moveCompanion{{ID: set2ID}}
	if id := ml.cloudIDOf(songSum(set2Song()), []string{cloud}, comps); id != set2ID {
		t.Fatalf("got %q", id)
	}
	if id := ml.cloudIDOf(songSum(set2Song()), []string{cloud}, nil); id != "" {
		t.Fatalf("with no slots known for either, the id decided: %q", id)
	}
}

// L5: the Set Live has open is the copy Live wrote last, whatever the file's own time (Live's copy keeps it): a stale
// copy in another Live version's folder hid a Move Set last changed days ago.
func TestTheOpenSetIsTheCopyLiveWroteLast(t *testing.T) {
	a, b := filepath.Join(t.TempDir(), "Live 13.0b25"), filepath.Join(t.TempDir(), "Live 13.0b29")
	for _, d := range []string{a, b} {
		os.MkdirAll(filepath.Join(d, "BaseFiles"), 0o755) //nolint:errcheck
	}
	stale := filepath.Join(a, "BaseFiles", "Old.als")
	os.WriteFile(stale, []byte("x"), 0o644) //nolint:errcheck
	time.Sleep(30 * time.Millisecond)
	move := filepath.Join(b, "BaseFiles", "Set 2.abl")
	os.WriteFile(move, set2Song(), 0o644) //nolint:errcheck
	days := time.Now().Add(-72 * time.Hour)
	os.Chtimes(move, days, days) //nolint:errcheck
	if got := liveOpenedSet([]string{a, b}); got != move {
		t.Fatalf("got %q", got)
	}
}

// L11: a slot's state that names a file in the Move's instrument folders names this machine's (the sync puts it there);
// a file that is not here (the Move's own library, or one not arrived yet) is said.
func TestASlotsFilesAreFoundHereOrSaid(t *testing.T) {
	mods := t.TempDir()
	os.MkdirAll(filepath.Join(mods, "sound_generators", "sfz", "instruments"), 0o755)                            //nolint:errcheck
	os.WriteFile(filepath.Join(mods, "sound_generators", "sfz", "instruments", "Piano.sfz"), []byte("x"), 0o644) //nolint:errcheck
	state := json.RawMessage(`{"file":"/data/UserData/schwung/modules/sound_generators/sfz/instruments/Piano.sfz","kick":"/data/UserData/UserLibrary/Samples/kick.wav","late":"/data/UserData/schwung/modules/sound_generators/sfz/instruments/Strings.sfz"}`)
	c := &moveCompanion{ID: set2ID, Slots: []moveSlot{{Slot: 2, Chain: 0, Track: "Slot 2 · SFZ"}},
		Stack: &setStack{Entries: []stackEntry{{Rack: &rackPlace{Chain: 0, Kind: "instrument"}, Patch: &stackDoc{Modules: []stackModule{{ID: "sfz", State: state}}}}}}}
	cc, notes := localizeMovePaths(c, mods)
	got := string(cc.Stack.Entries[0].Patch.Modules[0].State)
	if !strings.Contains(got, filepath.ToSlash(mods)+"/sound_generators/sfz/instruments/Piano.sfz") || strings.Contains(got, "/data/UserData/schwung/modules/") {
		t.Fatalf("state %s", got)
	}
	all := strings.Join(notes, " | ")
	if len(notes) != 2 || !strings.Contains(all, "kick.wav from the Move's own library") || !strings.Contains(all, "Strings.sfz, which has not reached") || !strings.HasPrefix(notes[0], "Slot 2 · SFZ") {
		t.Fatalf("notes %v", notes)
	}
	if string(c.Stack.Entries[0].Patch.Modules[0].State) != string(state) {
		t.Fatal("the companion itself was changed")
	}
	// a state that goes on to its next setting after a path, as Tablor's does: the file's name alone is said
	tab := json.RawMessage(`{"state":"/data/UserData/UserLibrary/Wavetables/Neu KatalYst/NK - AGE.wt2048;wt1_pos=60;wt1_uni=4;flt_freq=75;"}`)
	c.Stack.Entries[0].Patch.Modules[0] = stackModule{ID: "tablor", State: tab}
	_, notes = localizeMovePaths(c, mods)
	if len(notes) != 1 || !strings.Contains(notes[0], "it plays NK - AGE.wt2048 from the Move's own library") || strings.Contains(notes[0], "wt1_pos") {
		t.Fatalf("Tablor's note: %v", notes)
	}
}

// L15: a Set that waited because Live did not answer Pung (the Control Surface not chosen yet) is completed as soon
// as Live answers, with no press.
func TestASetThatWaitedForLiveIsCompletedWhenLiveAnswers(t *testing.T) {
	h, c, live, bh := moveStage(t)
	moveBringHost = func(*Host) bringHost { return bh }
	t.Cleanup(func() { moveBringHost = func(h *Host) bringHost { return hostBring{h} } })
	prefs := filepath.Join(t.TempDir(), "Live 13.0b29")
	os.MkdirAll(filepath.Join(prefs, "BaseFiles"), 0o755)                           //nolint:errcheck
	os.WriteFile(filepath.Join(prefs, "BaseFiles", "Set 2.abl"), set2Song(), 0o644) //nolint:errcheck
	h.settings.update([]byte(`{"move_sets_off":true}`))                             //nolint:errcheck
	h.lookAtLive([]string{prefs}, nil)
	h.settings.update([]byte(`{"move_sets_off":false}`)) //nolint:errcheck
	h.setMoveLive(moveLiveState{State: "needs_live", ID: c.ID, Move: c.Print.Name})
	h.retryWhenLiveAnswers()
	time.Sleep(50 * time.Millisecond)
	if st := waitMoveLive(t, h); st.State != "completed" || len(live.tracks) != 7 {
		t.Fatalf("%+v, tracks %v", st, live.tracks)
	}
}
