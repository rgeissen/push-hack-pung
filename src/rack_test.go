package main

// rack_test.go: the rack without an audio device and without modules
// (docs/PUNG-RACK.md). Two halves are tested here:
//
//   * the realtime half (rack_rt.c) through what it counts: a message is
//     given to the plan and each chain is asked what reached it. That is the
//     whole of the routing - source, channel, key zone, velocity zone, a note
//     off that always finds the chain holding the key, panic.
//   * the Go half: what a chain may hold, how it is saved and read back,
//     decibels, and the recorder's file.
//
// What needs sound (the mixer's gain, pan, mute, solo, the limiter) is
// measured on a real rack instead, against its meters and a recording:
// docs/PUNG-RACK.md, "What was measured".

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// a plan of n chains, each one told what to listen to
type testChain struct {
	src, ch, lo, hi, vlo, vhi, transpose int
}

func plan(t *testing.T, chains ...testChain) {
	t.Helper()
	// every key let go first: these tests share one engine, as one Pung's
	// chains do, and a key held by the test before is not this test's
	rtPanic()
	blockRT()
	defaultRT.editBegin()
	for i, c := range chains {
		defaultRT.editChain(i, nil, nil, nil, c.src, c.ch, c.lo, c.hi, c.vlo, c.vhi, c.transpose, 1, 0, false, false)
	}
	defaultRT.editMaster(nil, nil, 1, false)
	defaultRT.editCount(len(chains))
	defaultRT.commit()
	drainRT(len(chains))
}

// one block, so what was sent is taken in, then the counters are read clean
func blockRT() {
	l := make([]float32, 128)
	r := make([]float32, 128)
	rtRender(l, r, 128, 44100)
}

func drainRT(n int) {
	blockRT()
	for i := 0; i < n; i++ {
		defaultRT.notes(i)
		defaultRT.meter(i)
	}
	defaultRT.meter(-1)
}

// replan: the same, without letting the held keys go
func replan(chains ...testChain) {
	defaultRT.editBegin()
	for i, c := range chains {
		defaultRT.editChain(i, nil, nil, nil, c.src, c.ch, c.lo, c.hi, c.vlo, c.vhi, c.transpose, 1, 0, false, false)
	}
	defaultRT.editMaster(nil, nil, 1, false)
	defaultRT.editCount(len(chains))
	defaultRT.commit()
	blockRT()
}

// notesAfter: a message is sent, played into a block, and each chain says
// how many notes reached it.
func notesAfter(n int, msgs ...[]byte) []int {
	for _, m := range msgs {
		rtMidi(0, m)
	}
	blockRT()
	out := make([]int, n)
	for i := range out {
		out[i] = defaultRT.notes(i)
	}
	return out
}

func on(note, vel int) []byte { return []byte{0x90, byte(note), byte(vel)} }
func off(note int) []byte     { return []byte{0x80, byte(note), 0} }
func onCh(ch, note, vel int) []byte {
	return []byte{byte(0x90 | ch), byte(note), byte(vel)}
}

func TestRackRoutesByChannel(t *testing.T) {
	plan(t, testChain{src: -1, ch: -1, lo: 0, hi: 127, vlo: 1, vhi: 127},
		testChain{src: -1, ch: 2, lo: 0, hi: 127, vlo: 1, vhi: 127})
	// channel 3 (the third, counted from nothing): both hear it, the first
	// because it listens to every channel
	if got := notesAfter(2, onCh(2, 60, 100)); got[0] != 1 || got[1] != 1 {
		t.Fatalf("a note on channel 3: %v, wanted one each", got)
	}
	rtMidi(0, offCh(2, 60))
	blockRT()
	drainRT(2)
	// channel 1: only the chain that listens to every channel
	if got := notesAfter(2, onCh(0, 60, 100)); got[0] != 1 || got[1] != 0 {
		t.Fatalf("a note on channel 1: %v, wanted it only in the first chain", got)
	}
}

func offCh(ch, note int) []byte { return []byte{byte(0x80 | ch), byte(note), 0} }

func TestRackRoutesBySource(t *testing.T) {
	plan(t, testChain{src: 1, ch: -1, lo: 0, hi: 127, vlo: 1, vhi: 127},
		testChain{src: -1, ch: -1, lo: 0, hi: 127, vlo: 1, vhi: 127})
	rtMidi(2, on(60, 100)) // another source
	blockRT()
	if n := defaultRT.notes(0); n != 0 {
		t.Fatalf("a chain took %d notes from a source it does not listen to", n)
	}
	if n := defaultRT.notes(1); n != 1 {
		t.Fatalf("the chain that listens to any source took %d", n)
	}
	rtMidi(0, off(60))
	blockRT()
	drainRT(2)
	rtMidi(1, on(62, 100)) // its own
	blockRT()
	if n := defaultRT.notes(0); n != 1 {
		t.Fatalf("the chain took %d notes from its own source", n)
	}
	// and what the rack itself plays (its keyboard) reaches every chain
	rtMidi(-1, on(64, 100))
	blockRT()
	if n := defaultRT.notes(0); n != 1 {
		t.Fatalf("Pung's own keyboard reached a chain %d times, wanted once", n)
	}
}

func TestRackKeyAndVelocityZones(t *testing.T) {
	plan(t, testChain{src: -1, ch: -1, lo: 48, hi: 59, vlo: 1, vhi: 127}, // the lower keys
		testChain{src: -1, ch: -1, lo: 60, hi: 127, vlo: 1, vhi: 127},  // the upper ones
		testChain{src: -1, ch: -1, lo: 0, hi: 127, vlo: 100, vhi: 127}) // struck hard only
	got := notesAfter(3, on(50, 90))
	if got[0] != 1 || got[1] != 0 || got[2] != 0 {
		t.Fatalf("a soft low note: %v, wanted it in the lower zone alone", got)
	}
	rtMidi(0, off(50))
	blockRT()
	drainRT(3)
	got = notesAfter(3, on(72, 120))
	if got[0] != 0 || got[1] != 1 || got[2] != 1 {
		t.Fatalf("a hard high note: %v, wanted the upper zone and the hard one", got)
	}
}

func TestRackNoteOffAlwaysFindsItsChain(t *testing.T) {
	plan(t, testChain{src: -1, ch: -1, lo: 0, hi: 127, vlo: 1, vhi: 127})
	rtMidi(0, on(60, 100))
	blockRT()
	if len(defaultRT.held(0)) != 1 {
		t.Fatalf("the chain holds %v, wanted one key", defaultRT.held(0))
	}
	// the zone moves while the key is down (the player drags the split): the
	// note off must still reach the chain that holds it
	replan(testChain{src: -1, ch: -1, lo: 90, hi: 127, vlo: 1, vhi: 127})
	if len(defaultRT.held(0)) != 1 {
		t.Fatalf("the key was dropped when the zone moved: %v", defaultRT.held(0))
	}
	rtMidi(0, off(60))
	blockRT()
	if n := defaultRT.held(0); len(n) != 0 {
		t.Fatalf("the chain still holds %v after the note off", n)
	}
}

func TestRackPanicLetsEveryKeyGo(t *testing.T) {
	plan(t, testChain{src: -1, ch: -1, lo: 0, hi: 127, vlo: 1, vhi: 127},
		testChain{src: -1, ch: -1, lo: 0, hi: 127, vlo: 1, vhi: 127})
	for _, n := range []int{60, 64, 67} {
		rtMidi(0, on(n, 100))
	}
	blockRT()
	if defaultRT.voices() != 6 {
		t.Fatalf("two chains holding a triad: %d voices, wanted 6", defaultRT.voices())
	}
	rtPanic()
	blockRT()
	if defaultRT.voices() != 0 {
		t.Fatalf("after Panic: %d voices, wanted none", defaultRT.voices())
	}
}

func TestRackAimsAtOneChain(t *testing.T) {
	plan(t, testChain{src: -1, ch: -1, lo: 0, hi: 127, vlo: 1, vhi: 127},
		testChain{src: -1, ch: -1, lo: 0, hi: 127, vlo: 1, vhi: 127})
	rtMidiTo(-1, on(60, 100), 1) // the keyboard, aimed at the second chain
	blockRT()
	if a, b := len(defaultRT.held(0)), len(defaultRT.held(1)); a != 0 || b != 1 {
		t.Fatalf("aimed at the second chain, the first holds %d and the second %d", a, b)
	}
	rtPanic()
	blockRT()
}

// ---- the Go half ---------------------------------------------------------

func testRack(t *testing.T) *rack {
	t.Helper()
	dir := t.TempDir()
	return &rack{h: &Host{}, dir: dir, masterGain: 0, limiter: true, tempo: 120, nextID: 1}
}

func TestRackHoldsWhatLiveHolds(t *testing.T) {
	r := testRack(t)
	c, err := r.addChain("")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8; i++ {
		if _, err := r.addDevice(c.ID, "m", "midi_fx"); err != nil {
			t.Fatalf("MIDI effect %d: %v", i+1, err)
		}
	}
	if _, err := r.addDevice(c.ID, "m", "midi_fx"); err == nil {
		t.Fatal("a ninth MIDI effect was taken")
	}
	if _, err := r.addDevice(c.ID, "i", "instrument"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.addDevice(c.ID, "i2", "instrument"); err == nil {
		t.Fatal("a second instrument was taken")
	}
	for i := 0; i < 8; i++ {
		if _, err := r.addDevice(c.ID, "fx", "audio_fx"); err != nil {
			t.Fatalf("audio effect %d: %v", i+1, err)
		}
	}
	if _, err := r.addDevice(c.ID, "fx", "audio_fx"); err == nil {
		t.Fatal("a ninth audio effect was taken")
	}
	// and in the order the signal meets them, whatever order they were added in
	kinds := []string{}
	for _, d := range c.Devices {
		kinds = append(kinds, d.Kind)
	}
	for i := 1; i < len(kinds); i++ {
		if rackKindOf(kinds[i-1]) > rackKindOf(kinds[i]) {
			t.Fatalf("the chain is out of order: %v", kinds)
		}
	}
	// the master takes audio effects and nothing else
	if _, err := r.addDevice(0, "i", "instrument"); err == nil {
		t.Fatal("the master took an instrument")
	}
	if _, err := r.addDevice(0, "fx", "audio_fx"); err != nil {
		t.Fatalf("the master refused an audio effect: %v", err)
	}
}

func TestRackMovesADeviceAmongItsOwnKind(t *testing.T) {
	r := testRack(t)
	c, _ := r.addChain("")
	a, _ := r.addDevice(c.ID, "a", "audio_fx")
	b, _ := r.addDevice(c.ID, "b", "audio_fx")
	m, _ := r.addDevice(c.ID, "m", "midi_fx")
	if err := r.moveDevice(b.ID, 0); err == nil {
		t.Fatal("an audio effect was moved in front of a MIDI effect")
	}
	// (0 is the MIDI effect's place after sorting)
	at := -1
	for i, d := range c.Devices {
		if d.ID == a.ID {
			at = i
		}
	}
	if err := r.moveDevice(b.ID, at); err != nil {
		t.Fatalf("an audio effect could not take another's place: %v", err)
	}
	if c.Devices[0].ID != m.ID {
		t.Fatalf("the MIDI effect is no longer first: %v", c.Devices[0].Kind)
	}
	if c.Devices[at].ID != b.ID {
		t.Fatal("the move did not happen")
	}
}

func TestRackIsKeptAndReadBack(t *testing.T) {
	r := testRack(t)
	c, _ := r.addChain("")
	r.addDevice(c.ID, "braids", "instrument") //nolint:errcheck
	r.addDevice(c.ID, "verb", "audio_fx")     //nolint:errcheck
	r.setChain(c.ID, rackChainSet{Channel: p(3), KeyLo: p(48), KeyHi: p(72), Transpose: p(-12),
		GainDB: pf(-6), Pan: pf(-0.5), Name: ps("Low pad")}) //nolint:errcheck
	r.device, r.frames, r.on = 7, 256, true
	r.mu.Lock()
	r.writeLocked()
	r.mu.Unlock()

	back := &rack{h: &Host{}, dir: r.dir, nextID: 1}
	back.load()
	if len(back.chains) != 1 {
		t.Fatalf("%d chains came back", len(back.chains))
	}
	g := back.chains[0]
	if g.Name != "Low pad" || g.Channel != 3 || g.KeyLo != 48 || g.KeyHi != 72 || g.Transpose != -12 ||
		g.GainDB != -6 || g.Pan != -0.5 {
		t.Fatalf("a chain came back changed: %+v", g)
	}
	if len(g.Devices) != 2 || g.Devices[0].Module != "braids" || g.Devices[1].Module != "verb" {
		t.Fatalf("its devices came back as %+v", g.Devices)
	}
	if back.device != 7 || back.frames != 256 || !back.on {
		t.Fatalf("what it plays through came back as %d, %d, %v", back.device, back.frames, back.on)
	}
}

func p(i int) *int          { return &i }
func pf(f float64) *float64 { return &f }
func ps(s string) *string   { return &s }

func TestRackClampsWhatItIsGiven(t *testing.T) {
	r := testRack(t)
	c, _ := r.addChain("")
	r.setChain(c.ID, rackChainSet{Channel: p(99), KeyLo: p(900), KeyHi: p(-9), VelLo: p(0),
		Transpose: p(999), GainDB: pf(99), Pan: pf(-9)}) //nolint:errcheck
	if c.Channel != 15 || c.KeyHi != 127 || c.KeyLo != 0 || c.VelLo != 1 || c.Transpose != 48 ||
		c.GainDB != 12 || c.Pan != -1 {
		t.Fatalf("a chain took what it should have clamped: %+v", c)
	}
	// a zone given the wrong way round is turned around, not refused
	r.setChain(c.ID, rackChainSet{KeyLo: p(80), KeyHi: p(40)}) //nolint:errcheck
	if c.KeyLo != 40 || c.KeyHi != 80 {
		t.Fatalf("a key zone given high to low came out %d..%d", c.KeyLo, c.KeyHi)
	}
}

func TestRackDecibels(t *testing.T) {
	for _, c := range []struct {
		db   float64
		gain float64
	}{{0, 1}, {-6, 0.501}, {-12, 0.251}, {6, 1.995}, {-60, 0.001}, {-61, 0}} {
		got := dbToGain(c.db)
		if math.Abs(got-c.gain) > 0.002 {
			t.Fatalf("%g dB is %g, wanted %g", c.db, got, c.gain)
		}
	}
}

func TestRackRecorderWritesAWavEveryoneCanRead(t *testing.T) {
	h := wavHeader(44100, 8*100)
	if string(h[0:4]) != "RIFF" || string(h[8:12]) != "WAVE" || string(h[36:40]) != "data" {
		t.Fatal("that is not a WAV")
	}
	if binary.LittleEndian.Uint16(h[20:]) != 3 {
		t.Fatal("the samples are not said to be floats")
	}
	if binary.LittleEndian.Uint16(h[22:]) != 2 || binary.LittleEndian.Uint32(h[24:]) != 44100 ||
		binary.LittleEndian.Uint16(h[34:]) != 32 {
		t.Fatal("not 44100 Hz stereo, 32 bits")
	}
	if binary.LittleEndian.Uint32(h[4:]) != 36+800 || binary.LittleEndian.Uint32(h[40:]) != 800 {
		t.Fatal("the lengths in the header are wrong")
	}
}

func TestRackTakesAreListedNewestFirst(t *testing.T) {
	r := testRack(t)
	os.MkdirAll(r.recDir(), 0o755) //nolint:errcheck
	for i, n := range []string{"a.wav", "b.wav", "c.txt"} {
		path := filepath.Join(r.recDir(), n)
		os.WriteFile(path, make([]byte, 44+800), 0o644)                                                          //nolint:errcheck
		os.Chtimes(path, time.Now().Add(time.Duration(i)*time.Hour), time.Now().Add(time.Duration(i)*time.Hour)) //nolint:errcheck
	}
	list := r.takes()
	if len(list) != 2 {
		t.Fatalf("%d takes, wanted the two WAVs", len(list))
	}
	if list[0]["name"] != "b.wav" {
		t.Fatalf("the newest take is %v", list[0]["name"])
	}
}

func TestRackStartsPlayingWhereTheInstallerWasAsked(t *testing.T) {
	dir := t.TempDir()
	// nothing yet, and no mark: the rack is off
	r := &rack{h: &Host{}, dir: dir, nextID: 1}
	r.load()
	if r.on {
		t.Fatal("a rack nobody asked for is playing")
	}
	// the installer's mark ("Play without a DAW too"): it plays at the first start
	os.WriteFile(filepath.Join(dir, "rack-on"), []byte("x\n"), 0o644) //nolint:errcheck
	r = &rack{h: &Host{}, dir: dir, nextID: 1}
	r.load()
	if !r.on {
		t.Fatal("the installer's mark was not read")
	}
	// and from then on the player's own switch is the last word, mark or not
	r.on = false
	r.mu.Lock()
	r.writeLocked()
	r.mu.Unlock()
	r = &rack{h: &Host{}, dir: dir, nextID: 1}
	r.load()
	if r.on {
		t.Fatal("the mark came back over the player's own switch")
	}
}

// The keys struck into the rack are kept whatever the zones say, numbered, oldest first: a chain's zone is set by
// playing its lowest and its highest key (the iPad's Keys), even keys no chain takes now.
func TestRackKeepsTheKeysStruckWhateverTheZones(t *testing.T) {
	plan(t, testChain{src: -1, ch: -1, lo: 60, hi: 72, vlo: 1, vhi: 127})
	before := defaultRT.played()
	last := uint64(0)
	if len(before) > 0 {
		last = before[len(before)-1].N
	}
	rtMidi(0, on(36, 100)) // below the only zone: no chain takes it
	rtMidi(0, on(96, 90))
	rtMidi(0, []byte{0x90, 50, 0}) // a note on of no strength is a release: not struck
	blockRT()
	var got []int
	for _, p := range defaultRT.played() {
		if p.N > last {
			got = append(got, p.Key)
		}
	}
	if len(got) != 2 || got[0] != 36 || got[1] != 96 {
		t.Fatalf("struck after %d: %v (want 36 then 96)", last, got)
	}
	if n := defaultRT.notes(0); n != 0 {
		t.Fatalf("the chain took %d of them (want none: both outside its zone)", n)
	}
	rtMidi(0, off(36))
	rtMidi(0, off(96))
	blockRT()
}

// A knob turned on a device of the rack is in the rack's file once it has been quiet for a moment, with nothing else of the
// rack changed (0.19.0 lost it at the next start); not while it is still turned, and not while the device is still taking
// the state it had.
func TestATurnedKnobIsKeptWithTheRack(t *testing.T) {
	rd := &rackDevice{ID: 2, Module: "braids", Kind: "instrument", d: &device{}}
	r := &rack{dir: t.TempDir(), chains: []*rackChain{{ID: 1, Devices: []*rackDevice{rd}}}}
	r.saving = true // (a write is under way already: saveSoon then only says when)
	due := func(at time.Time) bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.saveAt = time.Time{}
		r.keepTick(at)
		return !r.saveAt.IsZero()
	}
	now := time.Now()
	if due(now) {
		t.Fatal("nothing was turned, and the rack is written")
	}
	rd.d.touch()
	if due(now.Add(keepQuiet / 2)) {
		t.Fatal("written while the knob is still turned")
	}
	rd.adopting.Store(rd.d)
	if due(now.Add(2 * keepQuiet)) {
		t.Fatal("written while the device is still taking its state")
	}
	rd.adopting.Store(nil)
	if !due(now.Add(2 * keepQuiet)) {
		t.Fatal("a turned knob is not kept")
	}
	if due(now.Add(3 * keepQuiet)) {
		t.Fatal("written again with nothing turned since")
	}
}

// What an app or a host hands over (an iPad's plugin in AUM; pung_host_midi) names no source, but its channel counts. Until
// 2026-12-29 it was taken for Pung's own keyboard, which is on no channel, so every chain heard every channel.
func TestAHostsNotesKeepTheirChannel(t *testing.T) {
	const host = -2 // RACK_SRC_HOST
	any := testChain{src: -1, ch: -1, lo: 0, hi: 127, vlo: 1, vhi: 127}
	third, fromAKeyboard := any, any
	third.ch, fromAKeyboard.src = 2, 4 // (a rack made on a Mac, for a keyboard there: a host's notes reach it as before)
	plan(t, any, third, fromAKeyboard)
	for ch := 0; ch < 16; ch++ {
		was := []int{defaultRT.notes(0), defaultRT.notes(1), defaultRT.notes(2)}
		rtMidi(host, onCh(ch, 60, 100))
		blockRT()
		want := 0
		if ch == 2 {
			want = 1
		}
		if a, b, c := defaultRT.notes(0)-was[0], defaultRT.notes(1)-was[1], defaultRT.notes(2)-was[2]; a != 1 || b != want || c != 1 {
			t.Errorf("channel %d: %d, %d, %d; wanted 1, %d, 1", ch+1, a, b, c, want)
		}
		rtMidi(host, offCh(ch, 60))
		blockRT()
		for i := range was {
			if held(i, 60) {
				t.Fatalf("channel %d: chain %d still holds the key", ch+1, i+1)
			}
		}
	}
	was := defaultRT.notes(1)
	rtMidi(-1, onCh(0, 62, 100)) // Pung's own keyboard is on no channel
	blockRT()
	if defaultRT.notes(1)-was != 1 {
		t.Error("Pung's own keyboard did not reach a chain on a channel")
	}
	rtMidi(-1, offCh(0, 62))
	blockRT()
}

func held(chain, note int) bool { return slices.Contains(defaultRT.held(chain), note) }

// A key is let go as it was struck: not left sounding because its chain was put on another channel, source or transpose while
// it was down, nor because the same key is down on two channels (MPE).
func TestAKeyEndsAsItWasStruck(t *testing.T) {
	any := testChain{src: -1, ch: -1, lo: 0, hi: 127, vlo: 1, vhi: 127}
	for name, to := range map[string]testChain{"channel": {ch: 5, src: -1}, "source": {ch: -1, src: 7}, "transpose": {ch: -1, src: -1, transpose: 12}, "zone": {ch: -1, src: -1, lo: 90}} {
		plan(t, any)
		rtMidi(0, onCh(1, 60, 100))
		blockRT()
		if to.hi, to.vlo, to.vhi = 127, 1, 127; !held(0, 60) {
			t.Fatal("the key is not down")
		}
		replan(to)
		rtMidi(0, offCh(1, 60))
		blockRT()
		if held(0, 60) {
			t.Errorf("%s changed while a key was down: it was never let go", name)
		}
	}
	plan(t, any)
	rtMidi(0, onCh(1, 60, 100))
	rtMidi(0, onCh(2, 60, 100))
	rtMidi(0, offCh(1, 60))
	blockRT()
	if !held(0, 60) {
		t.Error("the same key on another channel ended with the first")
	}
	rtMidi(0, offCh(2, 60))
	blockRT()
	if held(0, 60) {
		t.Error("the second channel's key was never let go")
	}
}

// A keyboard may put a whole chord into one packet; until 2026-12-29 an iPad dropped such a packet.
func TestAPacketOfSeveralNotesIsPlayed(t *testing.T) {
	plan(t, testChain{src: -1, ch: 2, lo: 0, hi: 127, vlo: 1, vhi: 127})
	for name, b := range map[string][]byte{
		"three messages":                   {0x92, 60, 100, 0x92, 64, 100, 0x92, 67, 100},
		"the status once":                  {0x92, 60, 100, 64, 100, 67, 100},
		"a clock and an exclusive between": {0x92, 60, 0xF8, 100, 0xF0, 1, 2, 3, 0xF7, 0x92, 64, 100, 0xC2, 5, 0x92, 67, 100},
	} {
		was := defaultRT.notes(0)
		rtMidiBytes(-2, b)
		blockRT()
		if got := defaultRT.notes(0) - was; got != 3 || !held(0, 60) || !held(0, 64) || !held(0, 67) {
			t.Errorf("%s: %d notes, %v down", name, got, defaultRT.held(0))
		}
		rtMidiBytes(-2, []byte{0x82, 60, 0, 0x82, 64, 0, 0x82, 67, 0})
		blockRT()
		if n := defaultRT.voices(); n != 0 {
			t.Errorf("%s: %d keys left down", name, n)
		}
	}
}

// The keys that are down belong to their chain, not to its place in the rack: a chain above it taken out, or the chain moved,
// and its key still ends; a chain put where another was does not begin with that one's keys.
func TestHeldKeysGoWithTheirChain(t *testing.T) {
	chains := func(ids ...int) { // (chain k listens to channel k)
		defaultRT.editBegin()
		for i, id := range ids {
			defaultRT.editChain(i, nil, nil, nil, -1, id-1, 0, 127, 1, 127, 0, 1, 0, false, false)
			defaultRT.editChainID(i, id)
		}
		defaultRT.editMaster(nil, nil, 1, false)
		defaultRT.editCount(len(ids))
		defaultRT.commit()
		blockRT()
	}
	plan(t)
	chains(1, 2, 3)
	for ch := 0; ch < 3; ch++ {
		rtMidi(0, onCh(ch, 60+ch, 100))
	}
	blockRT()
	chains(3, 2) // the first taken out, the other two changed places
	if !held(0, 62) || !held(1, 61) || held(0, 60) || defaultRT.voices() != 2 {
		t.Fatalf("the keys did not go with their chains: %v and %v", defaultRT.held(0), defaultRT.held(1))
	}
	chains(3, 2, 4)
	if len(defaultRT.held(2)) != 0 {
		t.Errorf("a new chain begins with %v down", defaultRT.held(2))
	}
	rtMidi(0, offCh(2, 62))
	rtMidi(0, offCh(1, 61))
	blockRT()
	if n := defaultRT.voices(); n != 0 {
		t.Errorf("%d keys never let go", n)
	}
}
