//go:build cgo

package main

import (
	"strings"
	"testing"
	"time"
)

// An emulator starts only while half a core stays free with every emulator playing;
// one at rest is counted as if it played.
func TestGovernorKeepsRoom(t *testing.T) {
	was := here // (costs measured on a Push, whatever system the test runs on)
	defer func() { here = was }()
	here = kindPush
	cases := []struct {
		name    string
		module  string
		busy    float64
		engines map[string]float64
		running []string
		refused bool
	}{
		{"an idle Push takes OsTIrus", "ostirus", 60, nil, nil, false},
		// the heaviest pair played cleanly on a Push: it must start, each beside the other
		{"OsTIrus beside Nodal Red playing", "ostirus", 240, map[string]float64{"nodalred": 180}, []string{"nodalred"}, false},
		{"Nodal Red beside OsTIrus playing", "nodalred", 160, map[string]float64{"ostirus": 100}, []string{"ostirus"}, false},
		{"a busy Set leaves no room for Nodal Red", "nodalred", 200, nil, []string{"obxd"}, true},
		// Nodal Red at rest takes nothing now: 180 of the room is still its
		{"a rested emulator keeps its room", "ostirus", 150, map[string]float64{"nodalred": 0}, []string{"nodalred"}, true},
		{"the same Push with it playing is as full", "ostirus", 330, map[string]float64{"nodalred": 180}, []string{"nodalred"}, true},
		{"an ordinary module is never refused", "obxd", 390, nil, nil, false},
		{"a second of a kind waits by its own lock, not for room", "ostirus", 390, map[string]float64{"ostirus": 100}, []string{"ostirus"}, false},
	}
	for _, c := range cases {
		why := govRoom(c.module, c.busy, c.engines, c.running, 4)
		if (why != "") != c.refused {
			t.Errorf("%s: refused %v (%q), want %v", c.name, why != "", why, c.refused)
		}
		if why != "" && !strings.Contains(why, "starts when there is room") {
			t.Errorf("%s: the reason does not say it will start: %q", c.name, why)
		}
	}
}

// On a computer the room is kept by what an emulator was seen to take on that
// very machine (govcost.go), each device of a kind counting: a machine that
// carries several runs several, one that is full with one refuses the second,
// and one nobody has seen play there yet is not refused for a number that is
// another machine's.
func TestAComputerKeepsRoomByWhatItSawItself(t *testing.T) {
	was := here
	defer func() { here = was }()
	here = kindMac
	// an eight-core Mac on which OsTIrus was seen to take 45 % of a core
	seen := map[string]float64{"ostirus": 45, "nodalred": 80}
	var running []string
	engines := map[string]float64{}
	started := 0
	for i := 0; i < 40; i++ {
		busy := 60.0 // (the DAW and its other plugins)
		for _, c := range engines {
			busy += c
		}
		if why := govRoomWith("ostirus", busy, engines, running, 8, seen); why != "" {
			if !strings.Contains(why, "the Mac is too busy") || !strings.Contains(why, "starts when there is room") {
				t.Errorf("the refusal does not say whose it is, or that it will start: %q", why)
			}
			break
		}
		running = append(running, "ostirus")
		engines["ostirus"] += 45
		started++
	}
	// 800 - 100 free - 60 busy = 640 of room: fourteen at 45 each
	if started != 14 {
		t.Errorf("an eight-core Mac started %d OsTIrus, want 14 (as many as there is room for)", started)
	}
	// at rest they take nothing now and keep their room all the same
	if why := govRoomWith("ostirus", 60, map[string]float64{"ostirus": 0}, running, 8, seen); why == "" {
		t.Error("fourteen OsTIrus at rest left room for a fifteenth")
	}
	// a four-core PC on which one OsTIrus takes a core and a half
	here = kindPC
	pc := map[string]float64{"ostirus": 150}
	if why := govRoomWith("ostirus", 30, nil, nil, 4, pc); why != "" {
		t.Errorf("a PC refused its first OsTIrus: %q", why)
	}
	if why := govRoomWith("ostirus", 180, map[string]float64{"ostirus": 150}, []string{"ostirus"}, 4, pc); why == "" || !strings.Contains(why, "the PC is too busy") {
		t.Errorf("a four-core PC full with one OsTIrus took a second: %q", why)
	}
	// nobody has seen Xenia play on this PC: not refused beside an idle machine, refused on a full one
	if why := govRoomWith("xenia", 40, nil, nil, 4, pc); why != "" {
		t.Errorf("an emulator never seen here was refused for a number nobody has: %q", why)
	}
	if why := govRoomWith("xenia", 330, nil, nil, 4, pc); why == "" || strings.Contains(why, "it takes about") {
		t.Errorf("a full PC took one more emulator, or named a cost nobody measured: %q", why)
	}
	if why := govRoomWith("xenia", 409, nil, nil, 4, pc); !strings.Contains(why, "(0.0 of the 4 cores are left") || !strings.Contains(why, "one core stays free") {
		t.Errorf("a machine busier than it has cores is said to have less than nothing left, or the core kept free is not named: %q", why)
	}
	// what is left is what the next one could have: never more than it needs while it is refused
	if why := govRoomWith("ostirus", 230, map[string]float64{"ostirus": 150}, []string{"ostirus"}, 4, pc); !strings.Contains(why, "it takes about 1.5 of a core") || !strings.Contains(why, "0.7 of the 4 cores are left") {
		t.Errorf("a refusal's numbers do not add up for a reader: %q", why)
	}
	// a Push's numbers are a Push's: nothing learned changes them
	here = kindPush
	if a, b := govRoom("ostirus", 150, map[string]float64{"nodalred": 0}, []string{"nodalred"}, 4), govRoomWith("ostirus", 150, map[string]float64{"nodalred": 0}, []string{"nodalred"}, 4, map[string]float64{"nodalred": 1}); a == "" || a != b {
		t.Errorf("a Push's room moved with what a computer learns: %q, %q", a, b)
	}
}

// What a kind is known to take rises with readings in a row and never with
// one burst (an emulator compiles its DSP's code as it starts).
func TestACostIsLearnedFromReadingsInARow(t *testing.T) {
	if got := learned(0, []float64{190, 60, 70}); got != 60 {
		t.Errorf("a burst of 190 before readings of 60 and 70 was learned as %v", got)
	}
	if got := learned(60, []float64{95, 110, 99}); got != 95 {
		t.Errorf("95, 110 and 99 in a row were learned as %v", got)
	}
	if got := learned(95, []float64{20, 30, 25}); got != 95 {
		t.Errorf("a quiet minute lowered the cost to %v", got)
	}
	if got := learned(40, nil); got != 40 {
		t.Errorf("no reading changed the cost to %v", got)
	}
}

// A machine's first emulator of a kind has no cost yet: while its engine runs
// unread, the next emulator waits for the number; an emulator that runs no
// engine (no firmware, or waiting itself) holds nobody up.
func TestTheNextEmulatorWaitsForTheFirstToBeRead(t *testing.T) {
	if m := findingOut(map[string]float64{}, map[int]string{71: "ostirus"}); m != "ostirus" {
		t.Errorf("an OsTIrus nobody has read here: %q", m)
	}
	if m := findingOut(map[string]float64{"ostirus": 108}, map[int]string{71: "ostirus", 72: "ostirus"}); m != "" {
		t.Errorf("two OsTIrus of a known cost hold up the next: %q", m)
	}
	if m := findingOut(map[string]float64{"ostirus": 108}, map[int]string{}); m != "" {
		t.Errorf("no engine runs, and something is being found out: %q", m)
	}
	if m := findingOut(map[string]float64{}, map[int]string{9: "helm"}); m != "" {
		t.Errorf("a process that is no emulator's holds up an emulator: %q", m)
	}
}

// An emulator's process is known by its program's name, on every system.
func TestAnEnginesProgramIsKnownByItsName(t *testing.T) {
	for exe, want := range map[string]string{
		"/data/push-hack/hacks/pung/modules/sound_generators/vavra/vavra-engine":                "vavra",
		`C:\Users\x\AppData\Local\Pung\app\modules\sound_generators\nodalred\nodalred-engine`:   "nodalred",
		`C:\Users\x\AppData\Local\Pung\app\modules\sound_generators\ostirus\ostirus-engine.exe`: "ostirus",
		"/Users/x/Library/Application Support/Pung/app/pung":                                    "",
		`C:\Program Files\Something\-engine.exe`:                                                "",
	} {
		if got, ok := engineOf(exe); got != want && !(want == "" && !ok) {
			t.Errorf("%s: module %q, want %q", exe, got, want)
		}
	}
}

// Every emulator of Pung's own rests, and has a cost for the room it needs.
func TestGovernorLimits(t *testing.T) {
	for _, id := range []string{"nodalred", "ostirus", "vavra", "xenia"} {
		l := limitsOf(id)
		if l == nil || !l.Emulator || !l.Rests {
			t.Errorf("%s: not an emulator that rests: %+v", id, l)
		}
		if l != nil && (l.cost() < 20 || l.cost() > 250) {
			t.Errorf("%s: cost %v of one core", id, l.cost())
		}
	}
	if canRest("obxd") || canRest("jp8000") {
		t.Error("a module that was not built to rest is told to")
	}
}

// Pung's LFOs leave a device alone only when it may rest, no key is held
// and it has been silent for a while; a key or a sound ends that at once.
func TestPungModLeavesTheUnheardAlone(t *testing.T) {
	t0 := time.Unix(1000, 0)
	un, since := pmodUnheard(true, false, false, time.Time{}, t0)
	if un || !since.Equal(t0) {
		t.Fatalf("silent a moment: unheard %v since %v", un, since)
	}
	if un, _ = pmodUnheard(true, false, false, since, t0.Add(pmodUnheardAfter-time.Millisecond)); un {
		t.Fatal("unheard before its time")
	}
	if un, since = pmodUnheard(true, false, false, since, t0.Add(pmodUnheardAfter)); !un {
		t.Fatal("silent long enough, still written")
	}
	if un, since = pmodUnheard(true, true, false, since, t0.Add(time.Hour)); un || !since.IsZero() {
		t.Fatal("a key is held: it is heard")
	}
	if un, since = pmodUnheard(true, false, true, t0, t0.Add(time.Hour)); un || !since.IsZero() {
		t.Fatal("it sounds: it is heard")
	}
	if un, _ = pmodUnheard(false, false, false, t0, t0.Add(time.Hour)); un {
		t.Fatal("a module that never rests is always written")
	}
}

// Schwung's emulators are rested from outside (rtloop.c), Pung's own by
// their engines: never both, and nothing that is no emulator.
func TestWhoRests(t *testing.T) {
	for id, l := range moduleLimits {
		if l.Rests && l.HostRests {
			t.Errorf("%s rests both ways", id)
		}
		if (l.Rests || l.HostRests) && !l.Emulator {
			t.Errorf("%s rests and is no emulator", id)
		}
		if rests(id) != (l.Rests || l.HostRests) {
			t.Errorf("%s: rests() disagrees with its limits", id)
		}
	}
	for _, id := range []string{"jp8000", "osirus"} {
		if !hostRests(id) || canRest(id) {
			t.Errorf("%s is rested by Pung's device thread", id)
		}
	}
	if rests("obxd") || rests("plaits") {
		t.Error("an ordinary instrument is always rendered")
	}
}

// The rule a Schwung emulator rests by (rtloop.c): rendered until it has been
// silent for the rest time with nothing sent to it, then looked at twice a
// second; a message or a block that sounds ends the rest in that block.
func TestHostRestRule(t *testing.T) {
	const after = 128 * 10 // ten blocks of silence
	n := 2000
	peaks, busy := make([]float32, n), make([]bool, n)
	for i := 0; i < 20; i++ {
		peaks[i] = 0.3 // it sounds first
	}
	busy[700] = true // a note: its block is rendered, and the ones after it
	for i := 700; i < 730; i++ {
		peaks[i] = 0.2
	}
	peaks[1380] = 2.0 / 32768 // under the level: still silence
	rendered, rests := hostRestSim(after, peaks, busy)
	for i := 0; i < 30; i++ {
		if !rendered[i] {
			t.Fatalf("block %d not rendered before the rest time was over", i)
		}
	}
	if rendered[31] || rendered[100] {
		t.Fatal("a rested module is rendered")
	}
	probes := 0
	for i := 31; i < 700; i++ {
		if rendered[i] {
			probes++
		}
	}
	if probes < 3 || probes > 4 { // 669 blocks of 128 frames, a look every 22050
		t.Fatalf("%d looks at a rested module in %d blocks", probes, 669)
	}
	for i := 700; i < 740; i++ {
		if !rendered[i] {
			t.Fatalf("block %d after a note is not rendered", i)
		}
	}
	if rendered[745] {
		t.Fatal("no rest after the note's sound was over")
	}
	if rests != 2 {
		t.Fatalf("%d rests, 2 expected", rests)
	}
	// a rested module that begins to sound by itself is heard from its next look on
	peaks2, busy2 := make([]float32, 600), make([]bool, 600)
	for i := 100; i < 600; i++ {
		peaks2[i] = 0.1
	}
	r2, _ := hostRestSim(after, peaks2, busy2)
	first := -1
	for i := 100; i < 600 && first < 0; i++ {
		if r2[i] {
			first = i
		}
	}
	if first < 0 || first > 100+173 {
		t.Fatalf("a module sounding by itself is heard from block %d", first)
	}
	for i := first; i < 600; i++ {
		if !r2[i] {
			t.Fatalf("block %d of a sounding module not rendered", i)
		}
	}
	// never, with no rest time
	r3, n3 := hostRestSim(0, make([]float32, 500), make([]bool, 500))
	_ = n3
	for i, ok := range r3 {
		if !ok {
			t.Fatalf("block %d not rendered with rest off", i)
		}
	}
}
