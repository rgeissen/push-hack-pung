package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

func TestKeptStatesComeBackOnceForTheSameLive(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	held, cur := `{"chain":"saved"}`, `{"chain":"edited"}`
	write := func() {
		if err := writeKeptStates(dir, "920@4711", []keptEntry{{Key: stateKey(held), Module: "minijv", State: cur}}); err != nil {
			t.Fatal(err)
		}
	}

	write()
	k := loadKeptStates(dir, "920@4711", now)
	if _, err := os.Stat(filepath.Join(dir, keptStatesFile)); err != nil {
		t.Error("the file went at the start: a Pung that crashes before filing its own loses it")
	}
	if _, ok := k.take(held, "obxd", now); ok {
		t.Error("a state crossed modules")
	}
	if _, ok := k.take(`{"chain":"other"}`, "minijv", now); ok {
		t.Error("a device whose plugin holds another state got this one")
	}
	if st, ok := k.take(held, "minijv", now); !ok || st != cur {
		t.Errorf("the device's state from before the restart: %q %v", st, ok)
	}
	if _, ok := k.take(held, "minijv", now); ok {
		t.Error("one kept state, given twice")
	}

	write() // Live restarted in between: the Set's state is the truth
	if _, ok := loadKeptStates(dir, "1500@9000", now).take(held, "minijv", now); ok {
		t.Error("a kept state survived a restart of Live")
	}
	write() // Live not running
	if _, ok := loadKeptStates(dir, "", now).take(held, "minijv", now); ok {
		t.Error("a kept state given with no Live known")
	}
	write() // the Set loaded again later in the same Live
	k = loadKeptStates(dir, "920@4711", now)
	if _, ok := k.take(held, "minijv", now.Add(keptWindow+time.Second)); ok {
		t.Error("a kept state given long after the start")
	}

	// two devices of one module that Live holds the same state for: one each
	if err := writeKeptStates(dir, "1@1", []keptEntry{{Key: stateKey(held), Module: "minijv", State: "a"}, {Key: stateKey(held), Module: "minijv", State: "b"}}); err != nil {
		t.Fatal(err)
	}
	k = loadKeptStates(dir, "1@1", now)
	a, _ := k.take(held, "minijv", now)
	b, _ := k.take(held, "minijv", now)
	if a != "a" || b != "b" {
		t.Errorf("twins: %q %q", a, b)
	}

	// nothing to keep removes what was there
	write()
	writeKeptStates(dir, "920@4711", nil) //nolint:errcheck
	if _, err := os.Stat(filepath.Join(dir, keptStatesFile)); err == nil {
		t.Error("an empty keep left the old file")
	}
}

// A kept state no device took (its module was left out this time) is filed
// again at the next stop, for the same Live; a taken one is not.
func TestUntakenKeptStatesAreKeptAgain(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	taken, left := keptEntry{Key: stateKey("a"), Module: "minijv", State: "A"}, keptEntry{Key: stateKey("b"), Module: "ostirus", State: "B"}
	if err := writeKeptStates(dir, "920@4711", []keptEntry{taken, left}); err != nil {
		t.Fatal(err)
	}
	k := loadKeptStates(dir, "920@4711", now)
	if _, ok := k.take("a", "minijv", now); !ok {
		t.Fatal("minijv's kept state not given")
	}
	got := k.untaken("920@4711")
	if len(got) != 1 || !sameKept(got[0], left) {
		t.Fatalf("untaken %v, want only ostirus's", got)
	}
	if k.untaken("1500@9000") != nil {
		t.Error("untaken states carried into another Live")
	}
	if _, ok := k.take("b", "ostirus", now.Add(keptWindow+time.Second)); ok {
		t.Error("a kept state given long after the start")
	}
	if len(k.untaken("920@4711")) != 1 {
		t.Error("a state too late to be given is no longer filed again")
	}
}

// The states are filed while Pung runs (a Pung that hangs or crashes files
// nothing at its end): after the kept window, a changed device once it has
// been quiet, nothing after the stop's own write.
func TestKeptStatesFiledWhileRunning(t *testing.T) {
	dir, t0 := t.TempDir(), time.Now()
	live := "920@4711"
	defer func(f func() string) { runningLive = f }(runningLive)
	runningLive = func() string { return live }

	old := keptEntry{Key: stateKey("gone"), Module: "ostirus", State: "B"} // the Pung before's, never taken
	if err := writeKeptStates(dir, live, []keptEntry{old}); err != nil {
		t.Fatal(err)
	}
	p := &provider{h: &Host{dataDir: dir}, devs: map[int]*device{}, kept: loadKeptStates(dir, live, t0)}
	d := &device{p: p, c: &sclass{Class: &livedevice.Class{Name: "Mini-JV"}, module: "minijv"}, s: &Slot{Index: 3}}
	d.loading.Store(true) // its state is its last one (currentState), no module asked
	d.lastChain = json.RawMessage(`{"synth":{"module":"minijv"}}`)
	d.liveKey = stateKey("held")
	p.devs[3] = d
	d.s.dirty.Store(true) // made: its module set

	read := func() keptFile {
		t.Helper()
		var f keptFile
		raw, err := os.ReadFile(filepath.Join(dir, keptStatesFile))
		if err != nil {
			return f
		}
		if err := json.Unmarshal(raw, &f); err != nil {
			t.Fatal(err)
		}
		return f
	}
	mine := func(f keptFile) string {
		for _, e := range f.Entries {
			if e.Module == "minijv" && e.Key == stateKey("held") {
				return e.State
			}
		}
		return ""
	}
	k := &keepRun{start: t0, states: map[*device]string{}}
	at := func(s float64) time.Time { return t0.Add(time.Duration(s * float64(time.Second))) }

	p.keepTick(k, at(10))
	if f := read(); len(f.Entries) != 1 || !sameKept(f.Entries[0], old) {
		t.Fatalf("inside the kept window the file of the Pung before must stay: %+v", f)
	}
	p.keepTick(k, at(46))
	f := read()
	if !strings.Contains(mine(f), `"midi_fx":0`) {
		t.Fatalf("after the window, the device's state is filed under what its plugin holds: %+v", f)
	}
	if len(f.Entries) != 2 {
		t.Errorf("the untaken state of the Pung before is filed again: %d entries", len(f.Entries))
	}

	d.midiFX = 2 // the Pung view chose a MIDI effect
	d.s.dirty.Store(true)
	p.keepTick(k, at(47))
	if !strings.Contains(mine(read()), `"midi_fx":0`) {
		t.Error("a device still being changed was read")
	}
	p.keepTick(k, at(50))
	if !strings.Contains(mine(read()), `"midi_fx":2`) {
		t.Errorf("the change, once quiet, is not filed: %q", mine(read()))
	}

	d.liveMu.Lock()
	d.liveKey = stateKey("saved") // Live saved the Set: its plugin holds the newer state
	d.liveMu.Unlock()
	p.keepTick(k, at(52))
	if mine(read()) != "" {
		t.Error("the state is still filed under the key Live no longer holds")
	}
	d.liveKey = stateKey("held")
	p.keepTick(k, at(54))

	p.keepStates() // the stop
	d.midiFX = 1
	d.s.dirty.Store(true)
	p.keepTick(k, at(60))
	p.keepTick(k, at(64))
	if !strings.Contains(mine(read()), `"midi_fx":2`) {
		t.Errorf("written after the stop's own: %q", mine(read()))
	}
}

// A device gone from the Set is no longer filed.
func TestKeptStatesForgetARemovedDevice(t *testing.T) {
	dir, t0 := t.TempDir(), time.Now()
	defer func(f func() string) { runningLive = f }(runningLive)
	runningLive = func() string { return "1@1" }
	p := &provider{h: &Host{dataDir: dir}, devs: map[int]*device{}, kept: &keptStates{}}
	d := &device{p: p, c: &sclass{Class: &livedevice.Class{Name: "Xenia"}, module: "xenia"}, s: &Slot{Index: 1}}
	d.loading.Store(true)
	d.lastChain = json.RawMessage(`{}`)
	p.devs[1] = d
	k := &keepRun{start: t0, states: map[*device]string{}}
	p.keepTick(k, t0.Add(keptWindow+time.Second))
	if _, err := os.Stat(filepath.Join(dir, keptStatesFile)); err != nil {
		t.Fatal("the device is not filed")
	}
	delete(p.devs, 1)
	p.keepTick(k, t0.Add(keptWindow+3*time.Second))
	if _, err := os.Stat(filepath.Join(dir, keptStatesFile)); err == nil {
		t.Error("a removed device is still filed")
	}
}

// Before Pung restarts Live (an Apply), each device's state is kept for the
// devices of the Set Live recovers: given by what Live's plugin holds, once.
func TestKeptAcrossLiveRestart(t *testing.T) {
	dir := t.TempDir()
	defer func(f func() string) { runningLive = f }(runningLive)
	runningLive = func() string { return "1@1" }
	p := &provider{h: &Host{dataDir: dir}, devs: map[int]*device{}, kept: &keptStates{}}
	d := &device{p: p, c: &sclass{Class: &livedevice.Class{Name: "ZZ"}, module: "zz"}, s: &Slot{Index: 2}}
	d.loading.Store(true)
	d.lastChain = json.RawMessage(`{"synth":{"pb":"0.7"}}`)
	d.liveKey = stateKey("saved")
	p.devs[2] = d
	if n := p.armForLiveRestart(time.Minute); n != 1 {
		t.Fatalf("kept %d", n)
	}
	runningLive = func() string { return "2@2" } // Live started again
	st, ok := p.kept.take("saved", "zz", time.Now().Add(30*time.Second))
	if !ok || !strings.Contains(st, `"pb":"0.7"`) {
		t.Fatalf("the recovered device's state: %q %v", st, ok)
	}
	if _, ok := p.kept.take("saved", "zz", time.Now()); ok {
		t.Error("given twice")
	}
	// Live's recovery made the device, closed it and made it again: the
	// second gets what the first was given
	p.kept.giveBack(keptEntry{Key: stateKey("saved"), Module: "zz", State: st}, time.Now())
	if again, ok := p.kept.take("saved", "zz", time.Now()); !ok || again != st {
		t.Errorf("the device made again: %q %v", again, ok)
	}
	p.kept.giveBack(keptEntry{Key: stateKey("saved"), Module: "zz", State: st}, time.Now().Add(2*time.Minute))
	if _, ok := p.kept.take("saved", "zz", time.Now()); ok {
		t.Error("given back after the window")
	}
}

// A state the host gives is the device for its first second: what the host
// sets right behind it is not applied, whether or not a kept state stood in
// for it. (A Set from a Push opened on a Mac lost its Attack and its MIDI
// generator 100 ms after they had loaded, while the hold was only for a kept
// state: 2026-11-28.)
func TestHostValuesBehindAStateAreHeldOff(t *testing.T) {
	p := &provider{h: &Host{dataDir: t.TempDir()}, devs: map[int]*device{}, kept: &keptStates{}}
	d := &device{p: p, s: &Slot{Index: 2}, c: &sclass{module: "zz",
		Class: &livedevice.Class{Name: "ZZ", Kind: livedevice.Instrument, Params: []livedevice.Param{{Name: "Attack", Key: "synth:attack", Type: "float", Max: 1}}},
		meta:  []*paramMeta{{Key: "attack", Name: "Attack", Type: "float", Max: 1}}, role: []string{""}, gateIdx: []int{0}}}
	d.norms = make([]atomic.Uint64, 1)
	if d.hostHeld() {
		t.Fatal("held before any state")
	}
	// (a state that names another module is refused before anything loads:
	// the hold is what this looks at, and no kept state exists for it)
	if err := d.adopt(`{"chain":{"synth":{"module":"other"}}}`, true); err == nil {
		t.Fatal("a state for another module was taken")
	}
	if !d.hostHeld() {
		t.Fatal("after a state from the host its values are applied at once")
	}
	d.applyParam(0, 0.25) // (would reach the chain, which this test has none of, if it were applied)
	if got := math.Float64frombits(d.norms[0].Load()); got != 0.25 {
		t.Errorf("what the host believes was not noted: %v", got)
	}
	d.keptHold.Store(time.Now().Add(-time.Millisecond).UnixNano())
	if d.hostHeld() {
		t.Error("still held after its second")
	}
	// a state Pung gives itself (the kept one, for a device whose plugin holds none) holds nothing off
	d2 := &device{p: p, s: &Slot{Index: 3}, c: d.c}
	d2.adopt(`{"chain":{"synth":{"module":"other"}}}`, false) //nolint:errcheck
	if d2.hostHeld() {
		t.Error("a state that is not the host's holds the host's values off")
	}
}

// Several devices of one module can hold the same state in Live's plugin
// (each loaded from the module's own rack, in a Set not saved since). Each
// gets ITS kept state, whatever order their plugins come back in: the one
// whose values are the values its plugin sends it. Five Vivaces on the
// owner's Push had each other's sounds after a restart of Pung, 2026-12-07.
func TestDevicesOfOneModuleGetTheirOwnKeptState(t *testing.T) {
	now := time.Now()
	entry := func(v float32, state string) keptEntry {
		return keptEntry{Key: stateKey("the rack's"), Module: "zz", State: state, Vals: []float32{v, 0.5}}
	}
	k := &keptStates{entries: []keptEntry{entry(0.1, "bass"), entry(0.5, "organ"), entry(0.9, "pad"),
		{Key: stateKey("the rack's"), Module: "other", State: "x"}, {Key: stateKey("saved"), Module: "zz", State: "alone"}}, until: now.Add(time.Minute)}
	if !k.contested("the rack's", "zz", "", now) || k.contested("saved", "zz", "", now) || k.contested("the rack's", "other", "", now) {
		t.Fatal("which states are contested is not told right")
	}
	if st, ok := k.takeNearest("the rack's", "zz", "", now, []float32{0.88, 0.5}); !ok || st != "pad" {
		t.Fatalf("the device whose values are the pad's got %q", st)
	}
	if st, ok := k.takeNearest("the rack's", "zz", "", now, []float32{0.1, 0.5}); !ok || st != "bass" {
		t.Fatalf("the device whose values are the bass's got %q", st)
	}
	if k.contested("the rack's", "zz", "", now) {
		t.Fatal("one left, and still contested")
	}
	if st, ok := k.take("the rack's", "zz", now); !ok || st != "organ" {
		t.Fatalf("the last one got %q", st)
	}
	if st, ok := k.take("saved", "zz", now); !ok || st != "alone" {
		t.Fatalf("a state nobody contests: %q", st)
	}
	// states kept by a Pung from before (no values), or a plugin that says none: the first, as it was
	old := &keptStates{entries: []keptEntry{{Key: stateKey("r"), Module: "zz", State: "first"}, {Key: stateKey("r"), Module: "zz", State: "second"}}, until: now.Add(time.Minute)}
	if st, _ := old.takeNearest("r", "zz", "", now, []float32{0.3}); st != "first" {
		t.Fatalf("with no values kept: %q", st)
	}
}

// The same through the devices: each is given its state by the host, answers
// at once, and loads the kept state its plugin's values name, which come only
// after that answer and in another order than the states were kept in. A
// device whose plugin says nothing goes on with what is left.
func TestADeviceWaitsForItsValuesBeforeItTakesAContestedState(t *testing.T) {
	defer func(f func(*device, uint64, json.RawMessage), w time.Duration) { stateLoader, hostValuesWait = f, w }(stateLoader, hostValuesWait)
	hostValuesWait = 400 * time.Millisecond
	var mu sync.Mutex
	loaded := map[*device]string{}
	stateLoader = func(d *device, seq uint64, chain json.RawMessage) {
		mu.Lock()
		loaded[d] = string(chain)
		mu.Unlock()
	}
	held := `{"chain":{"synth":{"module":"zz"}}}`
	kept := func(v float32, name string) keptEntry {
		return keptEntry{Key: stateKey(held), Module: "zz", Vals: []float32{v},
			State: `{"chain":{"synth":{"module":"zz","config":{"state":"` + name + `"}}}}`}
	}
	p := &provider{h: &Host{dataDir: t.TempDir()}, devs: map[int]*device{},
		kept: &keptStates{entries: []keptEntry{kept(0.1, "bass"), kept(0.5, "organ"), kept(0.9, "pad"), kept(0.3, "keys")}, until: time.Now().Add(time.Minute)}}
	class := &sclass{module: "zz", Class: &livedevice.Class{Name: "ZZ", Kind: livedevice.Instrument,
		Params: []livedevice.Param{{Name: "Attack", Key: "synth:attack", Type: "float", Max: 1}}},
		meta: []*paramMeta{{Key: "attack", Name: "Attack", Type: "float", Max: 1}}, role: []string{""}, gateIdx: []int{0}}
	var devs []*device
	for i := 0; i < 4; i++ {
		d := &device{p: p, s: &Slot{Index: i}, c: class, norms: make([]atomic.Uint64, 1)}
		devs = append(devs, d)
		if err := d.adopt(held, true); err != nil {
			t.Fatal(err)
		}
	}
	mu.Lock()
	early := len(loaded)
	mu.Unlock()
	if early != 0 {
		t.Fatal("a contested state was loaded before the device's values were known")
	}
	for i, v := range []float64{0.9, 0.1, 0.5} { // the plugins come back in another order; the fourth says nothing
		devs[i].applyParam(0, v)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		mu.Lock()
		n := len(loaded)
		mu.Unlock()
		if n == 4 || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	for i, want := range []string{"pad", "bass", "organ", "keys"} {
		if !strings.Contains(loaded[devs[i]], `"`+want+`"`) {
			t.Errorf("device %d loaded %s, want the %s", i, loaded[devs[i]], want)
		}
	}
}

// sameKept: two kept entries that say the same (their values apart: a slice is not compared with ==)
func sameKept(a, b keptEntry) bool {
	return a.Key == b.Key && a.Module == b.Module && a.State == b.State
}
