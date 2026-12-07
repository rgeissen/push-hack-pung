package main

// engine_common.go: what of the engine is Go alone, and so is in every build
// of Pung: the one with the chain host (engine.go, cgo) and the one without
// (engine_nocgo.go: a deployment that synchronizes and plays nothing, such as
// an Ableton Move beside Schwung). The numbers that mirror a C header are
// held to it by TestGoConstantsMirrorC.

import (
	"bytes"
	"math"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	maxSlots    = 64    // SB_MAX_SLOTS (bridge.h): chain instances, one per Pung device in Live
	moduleRate  = 44100 // Schwung modules render at MOVE_SAMPLE_RATE
	defaultPer  = 256
	rtPriority  = 60
	getBufFirst = 4 << 10 // a value; metadata grows into the next size
	getBufMax   = 4 << 20
	// getBufMeta: the first buffer for a module's metadata, the size Schwung's
	// own host passes (chain_host.c, ui_hierarchy: 262144). Modules are
	// written against it, and not all of them bound their writes: Osirus
	// 0.6.6 appends ui_hierarchy with off += snprintf(...), which writes past
	// a smaller buffer and corrupted the heap (Pung crashed probing it,
	// 2026-11-15). A larger buffer is the reference host's contract, not a fix
	// for that bug.
	getBufMeta = 256 << 10
)

// metaKey: a key whose value is a module's metadata (large, and written
// against the reference host's buffer).
func metaKey(key string) bool {
	k := key
	if i := strings.LastIndexByte(k, ':'); i >= 0 {
		k = k[i+1:]
	}
	switch k {
	case "ui_hierarchy", "chain_params", "value_lists", "state", "preset_state", "patch_list", "preset_list", "presets", "preset_names":
		return true
	}
	return false
}

// chainLoadMu: one module load at a time, across every chain. Schwung's
// chain host was written for Move, where one worker loads modules one after
// another; Pung creates devices concurrently (one goroutine per plugin in
// Live), and two loads at once in different chains crossed over: a chain
// came out holding another device's module (2026-11-15). Rendering and
// ordinary parameter changes never take this lock.
var chainLoadMu sync.Mutex

// loadsModule: a key whose set loads, unloads or rearranges modules.
func loadsModule(key string) bool {
	return strings.HasSuffix(key, ":module") || key == "load_file" ||
		strings.HasPrefix(key, "fx:") || strings.HasPrefix(key, "midi_fx:")
}

// loadRTPriority: the realtime priority a module that computes its sound
// in processes of its own is loaded at. Such a module (JE-8086) forks them
// from the thread that loads it, and they take that thread's scheduling: on
// Move that is realtime, and the module keeps them at FIFO 20. Loaded from
// an ordinary thread, as here, they ran as ordinary background processes,
// were held up by everything else on the Push, and the sound dropped out:
// 3 underruns in 5 s with nothing playing (measured on a Push, 2026-11-16).
// 20 is under everything that makes sound in time: Live's audio threads
// (70), Pung's render thread (60), the audio loopback (50).
const loadRTPriority = 20

// forkingModulesDir: where the modules are (set once, at start).
var forkingModulesDir string

// loadsForkingModule: this set loads a module that forks its own processes.
func loadsForkingModule(key, val string) bool {
	if forkingModulesDir == "" {
		return false
	}
	var ids []string
	for _, m := range scanModules(forkingModulesDir) {
		if m.Forks {
			ids = append(ids, m.ID)
		}
	}
	if len(ids) == 0 {
		return false
	}
	if strings.HasSuffix(key, ":module") {
		return slices.Contains(ids, val)
	}
	if key == "load_file" { // a patch: any module it names
		raw, _ := os.ReadFile(val)
		for _, id := range ids {
			if bytes.Contains(raw, []byte(`"`+id+`"`)) {
				return true
			}
		}
	}
	return false
}

// renderStats is what the CPU line on the status page shows. The engine
// writes it, the web API reads it: atomics only.
type renderStats struct {
	periods  atomic.Int64
	worstUS  atomic.Int64
	sumUS    atomic.Int64
	overruns atomic.Int64
	budgetUS atomic.Int64
}

func (r *renderStats) observe(d time.Duration, period, rate int) {
	us := d.Microseconds()
	budget := int64(float64(period) / float64(rate) * 1e6)
	r.budgetUS.Store(budget)
	r.periods.Add(1)
	r.sumUS.Add(us)
	if us > r.worstUS.Load() {
		r.worstUS.Store(us)
	}
	if us > budget {
		r.overruns.Add(1)
	}
}

func peakDB(p float32) float64 {
	if p <= 1e-6 { // -120 dB: a decaying meter runs into denormals (-881 dB) otherwise
		return -120
	}
	return 20 * math.Log10(float64(p))
}

// the calls bridge.c marks (SB_CALL_*, bridge.h), for the watchdog
const (
	callCreate = 1 + iota
	callDestroy
	callSet
	callGet
	callMidi
	callRender
	callWarm
)

// the rack's realtime half (rack_rt.h)
const (
	rackMaxChains = 64   // RACK_MAX_CHAINS
	rackMaxDev    = 17   // RACK_MAX_DEV: 8 MIDI effects, an instrument, 8 audio effects
	rackMaxFrames = 4096 // RACK_MAX_FRAMES
	rackdMIDI     = 0    // RACKD_MIDI
	rackdInst     = 1    // RACKD_INST
	rackdFX       = 2    // RACKD_FX
	rackWatch     = 8    // RACK_WATCH: devices looked at at once (a window each)
)

// pumpEvery: how often Go takes what a device's blocks left it (rtloop.go).
// Live's parameter changes reach the module this much later than its notes.
const pumpEvery = 2 * time.Millisecond

// pumpIdleEvery: how often it looks while nothing happens (pumpIdle): no
// parameter from Live, no note, no sound, the transport stopped, for
// pumpIdleAfter. A device in a Set that is not playing woke its pump 500
// times a second for nothing, about a hundredth of a core each (measured
// 2026-11-25). The first thing after such a pause is taken up to this much
// later, once; then the pump is at pumpEvery again.
const (
	pumpIdleEvery = 10 * time.Millisecond
	pumpIdleAfter = time.Second
)

// pumpWait: how long the pump waits now: quietFor is how long nothing has
// happened.
func pumpWait(quietFor time.Duration) time.Duration {
	if quietFor >= pumpIdleAfter {
		return pumpIdleEvery
	}
	return pumpEvery
}
