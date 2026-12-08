package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// sixTracks: a Set of six tracks as Live keeps it (House Starter's shape): drums, bass, organ with a chorus,
// chords with a reverb, pluck with a delay, pad - plus what a slot cannot all hold and what Schwung has not got
func sixTracks() *setStack {
	syn := func(id, sound string) stackModule {
		return stackModule{Role: "synth", ID: id, Name: strings.ToUpper(id[:1]) + id[1:], State: json.RawMessage(fmt.Sprintf(`{"name":%q,"timbre":0.5}`, sound))}
	}
	fx := func(id string) stackModule {
		return stackModule{Role: "audio_fx", ID: id, Name: id, State: json.RawMessage(`{"mix":0.3}`)}
	}
	at := func(track string, ix int, path ...int) *stackPlace {
		return &stackPlace{Track: track, TrackIndex: ix, Path: path}
	}
	e := []stackEntry{
		{Device: livedevice.Instrument, Module: "braids", Live: at("Drums", 0, 0), Patch: aPatch("Braids", "Kit", syn("braids", "Kit"))},
		{Device: livedevice.Instrument, Module: "vivace", Live: at("Bass", 1, 0), Patch: aPatch("Vivace", "Deep Sub", syn("vivace", "Deep Sub"))},
		{Device: livedevice.Instrument, Module: "vivace", Live: at("Organ", 2, 0), Patch: aPatch("Vivace", "Organ", syn("vivace", "Organ"))},
		{Device: livedevice.Effect, Module: "freeverb", Live: at("Organ", 2, 1), Patch: aPatch("Freeverb", "", fx("freeverb"))},
		{Device: livedevice.Instrument, Module: "obxd", Live: at("Chords", 3, 0), Patch: aPatch("Obxd", "Keys", syn("obxd", "Keys"))},
		{Device: livedevice.Instrument, Module: "braids", Live: at("Pluck", 4, 0), Patch: aPatch("Braids", "Pluck", syn("braids", "Pluck"))},
		{Device: livedevice.Instrument, Module: "vivace", Live: at("Pad", 5, 0), Patch: aPatch("Vivace", "Pad", syn("vivace", "Pad"))},
	}
	// a track with more audio effects than a slot holds: Bass gets ten reverbs behind it
	for i := 0; i < 10; i++ {
		e = append(e, stackEntry{Device: livedevice.Effect, Module: "freeverb", Live: at("Bass", 1, i+1), Patch: aPatch("Freeverb", "", fx("freeverb"))})
	}
	return &setStack{Format: setStackFormat, Name: "Six Tracks", Host: map[string]string{"kind": "live"}, Entries: e}
}

// A Move takes a stack's first four lines into its four slots, in order; the fifth and sixth are named as left out,
// and so is an instrument Schwung has not got (that slot stays as it is), and the effects past the eight a slot holds.
func TestAStacksFirstFourLinesGoIntoAMovesFourSlots(t *testing.T) {
	home := schwungHomeForTest(t) // (braids, vivace, freeverb installed in Schwung; obxd not)
	h := &Host{dataDir: t.TempDir()}
	plans, left := h.schwungBringPlan(home, sixTracks())
	var got []string
	for _, p := range plans {
		var comps []string
		for _, c := range p.comps {
			comps = append(comps, c.Comp+"="+c.Module)
		}
		got = append(got, fmt.Sprintf("%d:%s[%s]", p.Slot, p.Line, strings.Join(comps, " ")))
	}
	bass := "synth=vivace fx1=freeverb fx2=freeverb fx3=freeverb fx4=freeverb fx5=freeverb fx6=freeverb fx7=freeverb fx8=freeverb"
	want := []string{"1:Drums[synth=braids]", "2:Bass[" + bass + "]", "3:Organ[synth=vivace fx1=freeverb]"}
	if strings.Join(got, " | ") != strings.Join(want, " | ") {
		t.Fatalf("the slots:\n got %s\nwant %s", strings.Join(got, " | "), strings.Join(want, " | "))
	}
	says := strings.Join(left, "\n")
	for _, w := range []string{"Chords: its instrument Obxd is not installed in Schwung: Slot 4 is left as it is",
		"Pluck: a Move has four slots", "Pad: a Move has four slots", "past the 8 audio effects a slot holds"} {
		if !strings.Contains(says, w) {
			t.Errorf("left out, not said: %q\nin:\n%s", w, says)
		}
	}
	if strings.Count(says, "past the 8 audio effects") != 2 {
		t.Errorf("the two reverbs past eight are not each named:\n%s", says)
	}
	// the sound goes with the module
	if plans[0].comps[0].Value == "" || !strings.Contains(plans[0].comps[0].Value, `"Kit"`) {
		t.Errorf("Drums' instrument goes without its sound: %q", plans[0].comps[0].Value)
	}
}

// Bringing it in: the Set as it was is kept first; each slot is given its modules and their sounds as Schwung's
// own page gives them (a module, then its state; what the slot holds beyond the plan goes, the last first); what
// came is read back from Schwung's saved slots.
func TestAStackIsBroughtIntoAMovesSlotsAfterTheSetIsKept(t *testing.T) {
	home := schwungHomeForTest(t) // (Slot 2 holds arp, braids, freeverb, tapedelay; Slot 4 vivace)
	h := &Host{dataDir: t.TempDir()}
	setFor(t, &schwungBringCheck, 3*time.Second)
	setFor(t, &schwungBringPoll, 50*time.Millisecond)
	set := filepath.Join(home, "set_state", "5bc80403-f7d5-416e-9907-31e3b0a5460a")
	// Slot 3 holds an instrument with three effects; the stack brings one: two must go, the last first
	os.WriteFile(filepath.Join(set, "slot_2.json"), []byte(`{"chain":{"synth":{"module":"braids","config":{"state":{}}},
		"audio_fx":[{"type":"freeverb","params":{}},{"type":"freeverb","params":{}},{"type":"freeverb","params":{}}]}}`), 0o644) //nolint:errcheck
	var mu sync.Mutex
	var sent []string
	slotNow := map[int]string{}
	// a stand-in for Schwung's manager: what it is sent, and its autosave of each slot's instrument
	setFor(t, &schwungSend, func(ctx context.Context, sets []schwungParam) error {
		mu.Lock()
		defer mu.Unlock()
		for _, s := range sets {
			v := s.Value
			if len(v) > 20 {
				v = v[:20]
			}
			sent = append(sent, fmt.Sprintf("%d %s=%s", s.Slot+1, s.Key, v))
			if s.Key == "synth:module" {
				slotNow[s.Slot] = s.Value
				b, _ := json.Marshal(map[string]any{"chain": map[string]any{"synth": map[string]any{"module": s.Value, "config": map[string]any{"state": map[string]any{}}}}})
				os.WriteFile(filepath.Join(set, fmt.Sprintf("slot_%d.json", s.Slot)), b, 0o644) //nolint:errcheck
			}
		}
		return nil
	})
	var b bringState
	say := func(f func(*bringState)) { mu.Lock(); f(&b); mu.Unlock() }
	if err := h.schwungBringInto(home, sixTracks(), say); err != nil {
		t.Fatal(err)
	}
	if b.Kept == "" || !strings.HasPrefix(b.Kept, "Set 2 ") {
		t.Fatalf("the Set was not kept first: %q", b.Kept)
	}
	if _, _, err := h.readKept(b.Kept); err != nil {
		t.Fatalf("the Set kept first cannot be read: %v", err)
	}
	all := strings.Join(sent, "\n")
	// Slot 2 held arp, braids, freeverb, tapedelay: its MIDI effect goes (the plan has none), then the plan's
	// instrument and its eight reverbs, each module before its sound; Slot 3's two effects beyond the plan's one go
	for _, w := range []string{"2 midi_fx1:module=none", "2 synth:module=vivace", "2 synth:state={\"name\":\"Deep Sub", "2 fx8:module=freeverb",
		"3 fx3:module=none", "3 fx2:module=none"} {
		if !strings.Contains(all, w) {
			t.Errorf("not sent: %q\nsent:\n%s", w, all)
		}
	}
	if !(strings.Index(all, "3 fx3:module=none") < strings.Index(all, "3 fx2:module=none") && strings.Index(all, "3 fx2:module=none") < strings.Index(all, "3 synth:module=vivace")) {
		t.Errorf("what Slot 3 held beyond the plan did not go first, the last first:\n%s", all)
	}
	if strings.Contains(all, "3 fx1:module=none") {
		t.Error("an effect the plan fills anyway was emptied first")
	}
	if strings.Index(all, "1 synth:module=braids") > strings.Index(all, "1 synth:state=") {
		t.Error("a sound was sent before its module")
	}
	if strings.Contains(all, "4 ") {
		t.Errorf("Slot 4 (its instrument not installed in Schwung) was touched:\n%s", all)
	}
	if b.Done != 3 || strings.Join(b.Tracks, ",") != "Slot 1,Slot 2,Slot 3" {
		t.Errorf("what came: %d %v", b.Done, b.Tracks)
	}
	if strings.Contains(strings.Join(b.Left, "\n"), "has not shown") {
		t.Errorf("Schwung's saved slots were read wrong: %v", b.Left)
	}
}
