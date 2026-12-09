package main

// setkeep_test.go: a whole project kept as one stack, drawn by its lines,
// opened in a rack and brought into Live (setkeep.go, setbring.go).
//
// No module and no Live here: Live is a stand-in that keeps tracks, a
// selection and what was loaded onto which track, which is the one thing
// that must never go wrong.

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

func aPatch(name, sound string, mods ...stackModule) *stackDoc {
	return &stackDoc{Format: stackFormat, Name: name, Sound: sound, Modules: mods}
}

// a Set as Live lays it out: a bass, a pad with a MIDI effect in front and a
// reverb behind it on the same track, and a device Live showed no place for
func aLiveSet() *setStack {
	synth := func(id string) stackModule {
		return stackModule{Role: "synth", ID: id, Name: strings.ToUpper(id[:1]) + id[1:]}
	}
	return &setStack{Format: setStackFormat, Host: map[string]string{"kind": "live"}, Entries: []stackEntry{
		{Device: livedevice.Effect, Module: "mverb", Live: &stackPlace{Track: "Pad", TrackIndex: 3, Path: []int{1}},
			Patch: aPatch("MVerb", "", stackModule{Role: "audio_fx", ID: "mverb", Name: "MVerb"})},
		{Device: livedevice.Instrument, Module: "vivace", Live: &stackPlace{Track: "Pad", TrackIndex: 3, Path: []int{0}},
			Patch: aPatch("Glass Pad", "Glass Pad", stackModule{Role: "midi_fx", ID: "superarp"}, synth("vivace"))},
		{Device: livedevice.Instrument, Module: "vivace", Live: &stackPlace{Track: "Bass", TrackIndex: 1, Path: []int{0, 0, 0}},
			Patch: aPatch("Deep Sub", "Deep Sub", synth("vivace"))},
		{Device: livedevice.Instrument, Module: "braids", Patch: aPatch("Braids", "", synth("braids"))},
	}}
}

// A project is drawn by its lines: Live's tracks in Live's order, each
// track's devices in the order they play, and what Live gave no place last.
func TestAProjectsLinesAreItsTracks(t *testing.T) {
	lines := aLiveSet().lines()
	if len(lines) != 3 || lines[0].Name != "Bass" || lines[1].Name != "Pad" || lines[2].Name != "Braids" {
		t.Fatalf("the lines are %+v", lines)
	}
	pad := lines[1].Devices
	if len(pad) != 2 || pad[0].Module != "vivace" || pad[1].Module != "mverb" {
		t.Fatalf("the pad's track holds %+v", pad)
	}
	if len(pad[0].Front) != 1 || pad[0].Front[0] != "superarp" || pad[0].Sound != "Glass Pad" {
		t.Fatalf("the pad says %+v", pad[0])
	}
	// a rack's stack: its chains, by their names, the master's effects last
	r := testRackWithChains(t)
	rl := r.stackNow().lines()
	if len(rl) != 3 || rl[0].Name != "Low pad" || rl[1].Name != "Lead" || rl[2].Name != "Master" {
		t.Fatalf("a rack's lines are %+v", rl)
	}
	if len(rl[0].Devices) != 3 {
		t.Fatalf("the first chain holds %+v", rl[0].Devices)
	}
}

// A Set is kept under a name, never over another without being told to, read
// again whole, listed with its lines, and removed; a name is never a path.
func TestASetIsKeptListedAndRemoved(t *testing.T) {
	h := &Host{dataDir: t.TempDir()}
	if _, err := h.keepSet(&setStack{Format: setStackFormat}, "Empty", false); err == nil {
		t.Fatal("a project with no Pung device was kept")
	}
	name, err := h.keepSet(aLiveSet(), "House / Night", false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(name, `/\`) {
		t.Fatalf("kept as %q", name)
	}
	if _, err := os.Stat(filepath.Join(h.dataDir, rackStackDir, name+".json")); err != nil {
		t.Fatalf("nothing was written where projects' stacks are kept: %v", err)
	}
	if _, err := h.keepSet(aLiveSet(), "House / Night", false); !errors.Is(err, errKeptAlready) {
		t.Fatalf("kept over another of its name: %v", err)
	}
	later := aLiveSet()
	later.Entries = later.Entries[:2]
	if _, err := h.keepSet(later, "House / Night", true); err != nil {
		t.Fatalf("told to put it in its place: %v", err)
	}
	st, _, err := h.readKept(name)
	if err != nil || len(st.Entries) != 2 || st.Name != name {
		t.Fatalf("read again: %+v, %v", st, err)
	}
	kept := h.keptSets()
	if len(kept) != 1 || kept[0]["name"] != name || kept[0]["devices"] != 2 || len(kept[0]["lines"].([]stackLine)) != 1 {
		t.Fatalf("the list says %+v", kept)
	}
	if kept[0]["ready"] != false {
		t.Fatal("a deployment with no instrument at all says it can play the Set")
	}
	for _, bad := range []string{"../../etc/passwd", "", "..", "a/../../b"} {
		if _, p, err := h.readKept(bad); err == nil && !strings.HasPrefix(p, filepath.Join(h.dataDir, rackStackDir)+string(filepath.Separator)) {
			t.Fatalf("%q was read from %s", bad, p)
		}
	}
}

// A Set's stack opens in a rack: each track a chain that listens to
// everything, its devices in their order; what Live gave no place a chain of
// its own. The stack itself is left as it was.
func TestARackOpensASetsStack(t *testing.T) {
	set := aLiveSet()
	r := testRack(t)
	took, err := r.takeStack(set)
	if err != nil {
		t.Fatal(err)
	}
	if took.Chains != 3 || took.Devices != 4 || len(took.Left) != 0 {
		t.Fatalf("it came as %+v", took)
	}
	if r.chains[0].Name != "Bass" || r.chains[1].Name != "Pad" || r.chains[2].Name != "Braids" {
		t.Fatalf("the chains are %q, %q, %q", r.chains[0].Name, r.chains[1].Name, r.chains[2].Name)
	}
	pad := r.chains[1]
	if len(pad.Devices) != 2 || pad.Devices[0].Module != "vivace" || pad.Devices[0].Kind != "instrument" ||
		pad.Devices[1].Module != "mverb" || pad.Devices[1].Kind != "audio_fx" {
		t.Fatalf("the pad's chain holds %+v %+v", pad.Devices[0], pad.Devices[1])
	}
	if pad.Channel != -1 || pad.KeyLo != 0 || pad.KeyHi != 127 {
		t.Fatalf("the chain listens to channel %d, keys %d to %d", pad.Channel, pad.KeyLo, pad.KeyHi)
	}
	if set.Rack != nil || set.Entries[0].Rack != nil {
		t.Fatal("opening it changed the stack")
	}
	if _, err := r.takeStack(&setStack{Format: setStackFormat, Host: map[string]string{"kind": "live"}}); err == nil {
		t.Fatal("a Set with no device was opened")
	}
}

// ---- a stand-in for Live and for the deployment --------------------------------

type fakeLive struct {
	mu       sync.Mutex
	tracks   []string         // each track's name
	on       map[int][]string // what was loaded onto each track, in order
	selected int
	steal    int // after this many selections, the player selects track 0 (-1: never)
	selects  int
	noSelect bool // Live refuses to select
	creates  int
	loaded   func(track int, rack string) // a device arrives in Pung
	routing  map[int]map[string]any       // what each track was told of its routing (track set_routing)
	set      map[int]map[string]any       // what each track was set to besides its name (track set)
	volume   map[int]float64              // each track's volume (0..1), as Live's fader stands
	noDelete bool                         // Live refuses to take a device off
}

// liveDB: a stand-in for Live's fader: its value (0..1) as the level Live shows (0.85 is 0 dB; any rising curve does)
func liveDB(v float64) string {
	if v <= 0 {
		return "-inf dB"
	}
	return fmt.Sprintf("%.1f dB", 40*math.Log10(v/0.85))
}

func (f *fakeLive) call(ns, cmd string, a map[string]any) (json.RawMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ref := func() int {
		var n int
		json.Unmarshal(a["track"].(json.RawMessage), &n) //nolint:errcheck
		return n
	}
	switch ns + " " + cmd {
	case "track list":
		type tr struct {
			Ref  int    `json:"ref"`
			Name string `json:"name"`
			Kind string `json:"kind"`
		}
		out := struct {
			Tracks   []tr `json:"tracks"`
			Selected int  `json:"selected"`
		}{Selected: f.selected}
		for i, n := range f.tracks {
			kind := "midi" // (as Live's Remote Script says: an audio track is "audio")
			if strings.Contains(n, "Audio") {
				kind = "audio"
			}
			out.Tracks = append(out.Tracks, tr{i, n, kind})
		}
		b, _ := json.Marshal(out)
		return b, nil
	case "track create":
		f.creates++
		f.tracks = append(f.tracks, fmt.Sprintf("%d-MIDI", len(f.tracks)+1))
		return json.RawMessage(`{}`), nil
	case "track set":
		n := ref()
		if name, ok := a["name"].(string); ok {
			f.tracks[n] = name
		}
		for k, v := range a {
			if k == "track" || k == "name" {
				continue
			}
			if f.set == nil {
				f.set = map[int]map[string]any{}
			}
			if f.set[n] == nil {
				f.set[n] = map[string]any{}
			}
			f.set[n][k] = v
			if k == "volume" {
				if f.volume == nil {
					f.volume = map[int]float64{}
				}
				f.volume[n] = v.(float64)
			}
		}
		return json.RawMessage(`{}`), nil
	case "track set_routing":
		n := ref()
		if f.routing == nil {
			f.routing = map[int]map[string]any{}
		}
		found := false
		for _, t := range f.tracks {
			found = found || t == a["input_type"]
		}
		if !found {
			return nil, &scriptError{Code: "bad_routing"}
		}
		f.routing[n] = map[string]any{"input_type": a["input_type"], "input_channel": a["input_channel"]}
		return json.RawMessage(`{}`), nil
	case "device list":
		type dv struct {
			I     int    `json:"i"`
			Name  string `json:"name"`
			Class string `json:"class"`
		}
		out := struct {
			Devices []dv `json:"devices"`
		}{Devices: []dv{}}
		for i, n := range f.on[ref()] {
			if face := strings.TrimSuffix(n, " [Max]"); face != n { // (a faceplate device: a Max for Live device)
				out.Devices = append(out.Devices, dv{i, face, "MxDeviceInstrument"})
			} else {
				out.Devices = append(out.Devices, dv{i, n, "PluginDevice"})
			}
		}
		b, _ := json.Marshal(out)
		return b, nil
	case "device delete":
		if f.noDelete {
			return nil, &scriptError{Code: "bad_device"}
		}
		n, i := ref(), int(a["device"].(int))
		if i < 0 || i >= len(f.on[n]) {
			return nil, &scriptError{Code: "bad_device"}
		}
		f.on[n] = append(f.on[n][:i:i], f.on[n][i+1:]...)
		return json.RawMessage(`{}`), nil
	case "track get":
		v, ok := f.volume[ref()]
		if !ok {
			v = 0.85
		}
		// (as the Remote Script answers: the mixer's values at the top of a track's answer, track.py get)
		b, _ := json.Marshal(map[string]any{"name": f.tracks[ref()], "volume": map[string]any{"v": v, "display": liveDB(v)}})
		return b, nil
	case "track select":
		if f.noSelect {
			return nil, &scriptError{Code: "bad_track"}
		}
		f.selected = ref()
		f.selects++
		if f.steal >= 0 && f.selects > f.steal {
			f.selected = 0
			f.steal = -1
		}
		return json.RawMessage(`{}`), nil
	case "browser load":
		rack := strings.TrimSuffix(a["name"].(string), ".adg")
		if face := strings.TrimSuffix(rack, ".amxd"); face != rack {
			rack = face + " [Max]" // (its faceplate device, as Pung writes one beside Live: livewrap.go)
		}
		if rack == "Gone" {
			return nil, &scriptError{Code: "not_found"}
		}
		f.on[f.selected] = append(f.on[f.selected], rack)
		if f.loaded != nil {
			go f.loaded(f.selected, rack)
		}
		return json.RawMessage(`{}`), nil
	}
	return nil, errors.New("the stand-in knows no " + ns + " " + cmd)
}

type fakeBring struct {
	faces      map[string]bool // instruments whose faceplate device was written here
	faceWorks  bool            // Max for Live runs in this Live: a faceplate device becomes a Pung device
	faceIsDead bool
	mu         sync.Mutex
	devs       map[int]string
	patches    map[int]string // slot -> the patch it was given
	missing    string         // a module that is not installed here
	silent     string         // a rack that never becomes a Pung device
}

func (b *fakeBring) rackOf(p *stackDoc) (string, error) {
	lead, _ := p.lead()
	if lead.ID == b.missing {
		return "", fmt.Errorf("%s is not installed here", lead.ID)
	}
	return strings.ToUpper(lead.ID[:1]) + lead.ID[1:], nil
}
func (b *fakeBring) devices() map[int]string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := map[int]string{}
	for k, v := range b.devs {
		out[k] = v
	}
	return out
}
func (b *fakeBring) load(slot int, p *stackDoc) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.patches[slot] = p.Name
	return nil
}
func (b *fakeBring) face(rack string) (string, bool) { return rack + ".amxd", b.faces[rack] }
func (b *fakeBring) faceDead() bool                  { return b.faceIsDead }
func (b *fakeBring) setFaceDead()                    { b.faceIsDead = true }
func (b *fakeBring) arrive(track int, rack string) {
	if face := strings.TrimSuffix(rack, " [Max]"); face != rack {
		if !b.faceWorks {
			return // (a Live without Max for Live: the device stands there, and nothing plays)
		}
		rack = face
	}
	if rack == b.silent {
		return
	}
	time.Sleep(20 * time.Millisecond)
	b.mu.Lock()
	b.devs[len(b.devs)+10] = rack
	b.mu.Unlock()
}

func bringStage(t *testing.T) (*fakeLive, *fakeBring, func(*setStack) (*bringState, error)) {
	t.Helper()
	bh := &fakeBring{devs: map[int]string{3: "Vivace"}, patches: map[int]string{}} // (a Vivace plays in the Set already)
	live := &fakeLive{tracks: []string{"1-MIDI", "Drums"}, on: map[int][]string{1: {"the owner's Dexed"}}, selected: 1, steal: -1, loaded: bh.arrive}
	oldLive, oldArrive, oldPoll, oldFace, oldFirst := bringLive, bringArrive, bringPoll, bringFaceArrive, bringFaceFirst
	bringLive, bringArrive, bringPoll = live.call, 2*time.Second, 5*time.Millisecond // (long enough for a loaded test machine: only the device that never comes waits it out)
	bringFaceArrive, bringFaceFirst = 300*time.Millisecond, 300*time.Millisecond
	t.Cleanup(func() {
		bringLive, bringArrive, bringPoll, bringFaceArrive, bringFaceFirst = oldLive, oldArrive, oldPoll, oldFace, oldFirst
	})
	return live, bh, func(st *setStack) (*bringState, error) {
		now := &bringState{}
		err := bringSet(bh, st, func(f func(*bringState)) { f(now) })
		return now, err
	}
}

// Bringing a Set into Live adds a track for each of its lines, at the end,
// with the line's name, loads each device onto ITS track, the instrument
// first, and gives each device its own patch. What the Set held stays as it
// was, and a device of the same kind that played already is not taken for a
// new one.
func TestBringingASetAddsTracksAndGivesEachDeviceItsPatch(t *testing.T) {
	live, bh, bring := bringStage(t)
	got, err := bring(aLiveSet())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(live.tracks, ",") != "1-MIDI,Drums,Bass,Pad,Braids" {
		t.Fatalf("Live's tracks are %v", live.tracks)
	}
	if strings.Join(live.on[1], ",") != "the owner's Dexed" || len(live.on[0]) != 0 {
		t.Fatalf("a track the Set had was touched: %v", live.on)
	}
	if strings.Join(live.on[2], ",") != "Vivace" || strings.Join(live.on[3], ",") != "Vivace,Mverb" || strings.Join(live.on[4], ",") != "Braids" {
		t.Fatalf("the new tracks hold %v", live.on)
	}
	if got.Total != 4 || got.Done != 4 || len(got.Left) != 0 || len(got.Tracks) != 3 {
		t.Fatalf("it says %+v", got)
	}
	if _, old := bh.patches[3]; old {
		t.Fatal("the Vivace that played already was given a patch")
	}
	names := map[string]bool{}
	for _, n := range bh.patches {
		names[n] = true
	}
	if len(bh.patches) != 4 || !names["Deep Sub"] || !names["Glass Pad"] || !names["MVerb"] || !names["Braids"] {
		t.Fatalf("the devices were given %v", bh.patches)
	}
}

// Nothing is loaded onto a track Live did not confirm as selected: with the
// player selecting another track meanwhile, or Live refusing the selection,
// that device is left out and named, and the other track holds what it held.
func TestNothingIsLoadedOntoATrackLiveDidNotSelect(t *testing.T) {
	live, _, bring := bringStage(t)
	live.steal = 1 // the first selection holds, at the second the player selects track 0
	got, err := bring(aLiveSet())
	if err != nil {
		t.Fatal(err)
	}
	if len(live.on[0]) != 0 || strings.Join(live.on[1], ",") != "the owner's Dexed" {
		t.Fatalf("something was loaded onto a track of the player's: %v", live.on)
	}
	if len(got.Left) != 1 || !strings.Contains(got.Left[0], "another track was selected") || got.Done != 4 {
		t.Fatalf("it says %+v", got)
	}

	live, _, bring = bringStage(t)
	live.noSelect = true
	got, err = bring(aLiveSet())
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, on := range live.on {
		total += len(on)
	}
	if total != 1 || len(got.Left) != 4 {
		t.Fatalf("with Live refusing every selection %d things are loaded, %d left out", total, len(got.Left))
	}
}

// A Set that names what is not here is not begun: no track is made. A device
// that never arrives, or a rack Live's browser lacks, is left out and named,
// and the rest comes.
func TestASetThatCannotComeWholeSaysSoFirst(t *testing.T) {
	live, bh, bring := bringStage(t)
	bh.missing = "braids"
	if _, err := bring(aLiveSet()); err == nil || !strings.Contains(err.Error(), "braids") {
		t.Fatalf("it began all the same: %v", err)
	}
	if live.creates != 0 {
		t.Fatalf("%d tracks were made for a Set that cannot come", live.creates)
	}

	live, bh, bring = bringStage(t)
	bh.silent = "Braids"
	got, err := bring(aLiveSet())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Left) != 1 || !strings.Contains(got.Left[0], "did not become a Pung device") || len(bh.patches) != 3 {
		t.Fatalf("it says %+v, patches %v", got, bh.patches)
	}
}

// Live holds one instrument on a track: a line with two comes as two tracks,
// and an effect that stood in front of the instrument is loaded behind it.
func TestALineWithTwoInstrumentsIsTwoTracks(t *testing.T) {
	lines := bringSplit([]stackLine{{Name: "Keys", Devices: []stackLineDev{
		{Entry: 0, Kind: livedevice.Effect, Module: "mverb"},
		{Entry: 1, Kind: livedevice.Instrument, Module: "vivace"},
		{Entry: 2, Kind: livedevice.MIDI, Module: "genera"},
		{Entry: 3, Kind: livedevice.Effect, Module: "tapedelay"}}}})
	if len(lines) != 2 || lines[0].Name != "Keys" || lines[1].Name != "Keys 2" {
		t.Fatalf("the tracks are %+v", lines)
	}
	if lines[0].Devices[0].Module != "vivace" || lines[0].Devices[1].Module != "mverb" ||
		lines[1].Devices[0].Module != "genera" || lines[1].Devices[1].Module != "tapedelay" {
		t.Fatalf("their devices are %+v", lines)
	}
}

// The sound a stack carries is not the state its device is given (a device's
// state must stay small): the state is, and the sound goes in behind it.
func TestACarriedSoundIsNotTheDevicesState(t *testing.T) {
	sc := stackClassFor(t)
	big := `{"file":"presets/Mine/Warm.vital","sound":{"wavetables":"` + strings.Repeat("x", 40000) + `"}}`
	st := aPatch("Warm", "Warm", stackModule{Role: "synth", ID: "minijv",
		State: json.RawMessage(`{"file":"presets/Mine/Warm.vital"}`), Carried: json.RawMessage(big)})
	if st.carried() != big {
		t.Fatal("the stack does not say what it carries")
	}
	state, err := stackState(sc, st)
	if err != nil {
		t.Fatal(err)
	}
	if len(state) > 2000 || strings.Contains(state, "wavetables") {
		t.Fatalf("the device's state holds the sound: %d bytes", len(state))
	}
	raw, _ := json.Marshal(st)
	var back stackDoc
	if json.Unmarshal(raw, &back) != nil || back.carried() != big {
		t.Fatal("the sound does not travel with the stack")
	}
	if !sameJSON([]byte(`{"a":1, "b":[2]}`), []byte(`{"b":[2],"a":1}`)) || sameJSON([]byte(`{"a":1}`), []byte(`{"a":2}`)) {
		t.Fatal("sameJSON")
	}
}

// A part of a project is called by the sound it was kept with, and by none
// where it had none: never by its own device's name. A stack of one device
// is called by the stack's name.
func TestAPartOfAProjectIsCalledByItsOwnSoundOrByNone(t *testing.T) {
	sc := stackClassFor(t)
	sound := func(state string) *soundRef {
		var doc struct {
			Sound *soundRef `json:"sound"`
		}
		if err := json.Unmarshal([]byte(state), &doc); err != nil {
			t.Fatal(err)
		}
		return doc.Sound
	}
	plain := aPatch("Mini-JV", "", stackModule{Role: "synth", ID: "minijv"})
	st, err := partState(sc, plain)
	if err != nil {
		t.Fatal(err)
	}
	if s := sound(st); s != nil {
		t.Fatalf("a device that had no named sound came back called %q", s.Name)
	}
	if plain.Name != "Mini-JV" {
		t.Fatal("asking changed the patch")
	}
	named := aPatch("Glass arp", "Glass arp", stackModule{Role: "synth", ID: "minijv"})
	if st, _ = partState(sc, named); sound(st) == nil || sound(st).Name != "Glass arp" {
		t.Fatalf("a device kept with its sound came back as %+v", sound(st))
	}
	if st, _ = stackState(sc, plain); sound(st) == nil || sound(st).Name != "Mini-JV" {
		t.Fatalf("a stack of one device is called %+v, not by the stack's name", sound(st))
	}
}

// A whole Set a player shared comes through the network like any stack: it
// waits for a press, and once taken it is under Kept here with its tracks,
// ready to be brought into Live; and what was taken is not offered on.
func TestASetTakenFromTheNetworkIsKeptHereWithItsTracks(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{Stacks: true})
	set := &setStack{Format: setStackFormat, Name: "House Starter", Host: map[string]string{"kind": "live"}, Entries: []stackEntry{
		{Device: livedevice.Instrument, Module: "free", Live: &stackPlace{Track: "Bass", TrackIndex: 4, Path: []int{0}},
			Patch: aPatch("Deep Sub", "Deep Sub", stackModule{Role: "synth", ID: "free"})},
		{Device: livedevice.Instrument, Module: "free", Live: &stackPlace{Track: "Pad", TrackIndex: 5, Path: []int{0}},
			Patch: aPatch("Glass Pad", "Glass Pad", stackModule{Role: "synth", ID: "free"})}}}
	raw, _ := json.Marshal(set)
	it, err := a.h.netw.keepIncoming("stack", raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.h.keptSets()) != 0 {
		t.Fatal("a Set from the network is kept before its player said so")
	}
	if _, err := a.h.netw.adopt("stack", it.ID); err != nil {
		t.Fatalf("taking it: %v", err)
	}
	kept := a.h.keptSets()
	if len(kept) != 1 || kept[0]["name"] != "House Starter" || kept[0]["devices"] != 2 {
		t.Fatalf("after taking it the kept Sets are %+v", kept)
	}
	lines := kept[0]["lines"].([]stackLine)
	if len(lines) != 2 || lines[0].Name != "Bass" || lines[1].Name != "Pad" {
		t.Fatalf("its tracks are %+v", lines)
	}
	if st, _, err := a.h.readKept("House Starter"); err != nil || len(st.Entries) != 2 {
		t.Fatalf("it cannot be read for bringing in: %v", err)
	}
	// offered on only as itself: the same id, never the kept copy as Alex's
	a.h.netw.scanLibrary()
	for _, o := range a.h.netw.offer("stack").Items {
		if o.Name == "House Starter" && (o.ID != it.ID || o.By == "Alex") {
			t.Fatalf("a Set taken from the network is offered on as %s by %q", o.ID[:12], o.By)
		}
	}
}

// Where a faceplate device was written for an instrument and Max for Live runs, the instrument comes as its faceplate
// device (the owner, 2026-12-09: "of course this approach"): its screen in Live's chain. Where Max for Live does not
// run (Live Lite, Intro, Standard: the device stands there and plays nothing), the faceplate device is taken off again,
// the plugin loaded in its place and given its patch, and every device after it is a plugin at once. An instrument
// with no faceplate device is a plugin in any case.
func TestAFaceplateWhereMaxForLiveRunsAndThePluginWhereItDoesNot(t *testing.T) {
	live, bh, bring := bringStage(t)
	bh.faces, bh.faceWorks = map[string]bool{"Vivace": true, "Braids": true}, true
	got, err := bring(aLiveSet())
	if err != nil || len(got.Left) != 0 {
		t.Fatalf("%v %+v", err, got)
	}
	if strings.Join(live.on[2], ",") != "Vivace [Max]" || strings.Join(live.on[3], ",") != "Vivace [Max],Mverb" || strings.Join(live.on[4], ",") != "Braids [Max]" {
		t.Fatalf("with Max for Live the tracks hold %v", live.on)
	}
	if len(bh.patches) != 4 || got.Faces != 3 || got.Plugins != 1 { // (MVerb has no faceplate device here: a plugin)
		t.Fatalf("the devices were given %v, and it says %+v", bh.patches, got)
	}

	live, bh, bring = bringStage(t)
	bh.faces = map[string]bool{"Vivace": true, "Braids": true} // (and Max for Live does not run)
	got, err = bring(aLiveSet())
	if err != nil || len(got.Left) != 0 || got.Done != 4 {
		t.Fatalf("%v %+v", err, got)
	}
	if strings.Join(live.on[2], ",") != "Vivace" || strings.Join(live.on[3], ",") != "Vivace,Mverb" || strings.Join(live.on[4], ",") != "Braids" {
		t.Fatalf("without Max for Live the tracks hold %v: a faceplate device that plays nothing was left, or no plugin came", live.on)
	}
	names := map[string]bool{}
	for _, n := range bh.patches {
		names[n] = true
	}
	if len(bh.patches) != 4 || !names["Deep Sub"] || !names["Glass Pad"] || !names["Braids"] {
		t.Fatalf("the plugins were given %v", bh.patches)
	}
	if got.Faces != 0 || got.Plugins != 4 {
		t.Fatalf("it says %d faceplates and %d plugins", got.Faces, got.Plugins)
	}
	if !bh.faceIsDead {
		t.Fatal("a faceplate that did not come alive was not remembered: every device would wait for one again")
	}
}
