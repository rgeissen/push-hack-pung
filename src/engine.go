package main

// engine.go: the realtime side. One goroutine, locked to one OS thread at
// SCHED_FIFO, renders every slot's chain and hands the audio to the bus.
//
// Each slot has an owner lock that control calls hold for one call into the
// chain. Ordinary reads and writes take microseconds, so the render loop
// waits them out (spinning, it never sleeps on the lock). A call that may
// take long -- a module load is a dlopen inside set_param -- raises the
// slot's "loading" flag first: the loop then skips that slot (silence for
// it) instead of waiting, and every other slot keeps playing. Skipping on
// ANY held lock was the first design; with the screen reading values it
// turned every read into a dropped period.

/*
#cgo CFLAGS: -O2 -std=gnu11 -I${SRCDIR}
#cgo !windows LDFLAGS: -ldl -lm -lpthread
#cgo windows LDFLAGS: -lavrt -lm -l:libwinpthread.a
#include <stdlib.h>
#include "bridge.h"
*/
import "C"

import (
	"bytes"
	"errors"
	"log"
	"math"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

const (
	maxSlots    = C.SB_MAX_SLOTS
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
	case "ui_hierarchy", "chain_params", "value_lists", "state", "patch_list", "preset_list", "presets", "preset_names":
		return true
	}
	return false
}

func engineInit(chainDir string) error {
	cs := C.CString(chainDir)
	defer C.free(unsafe.Pointer(cs))
	if C.sb_init(cs) != 0 {
		return errors.New(C.GoString(C.sb_error()))
	}
	return nil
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

func cSlotCreate(i int) error {
	chainLoadMu.Lock()
	defer chainLoadMu.Unlock()
	if C.sb_slot_create(C.int(i)) != 0 {
		return errors.New(C.GoString(C.sb_error()))
	}
	return nil
}

func cSlotDestroy(i int) {
	chainLoadMu.Lock()
	defer chainLoadMu.Unlock()
	C.sb_slot_destroy(C.int(i))
}

// cCloseInChildren: fd is closed in any process a module forks (bridge.c).
func cCloseInChildren(fd int) { C.sb_close_in_children(C.int(fd)) }

// cLockDir: a process a module forks closes its copies of *.lock files under
// dir, so a module's lock is never held by another module's helper (bridge.c).
func cLockDir(dir string) {
	cs := C.CString(dir)
	defer C.free(unsafe.Pointer(cs))
	C.sb_lock_dir(cs)
}

func cWarm(i, blocks int) { C.sb_warm(C.int(i), C.int(blocks)) }

func cSetRealtime(prio int) int { return int(C.sb_set_realtime(C.int(prio))) }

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

func cSet(i int, key, val string) {
	if loadsModule(key) {
		chainLoadMu.Lock()
		defer chainLoadMu.Unlock()
		if loadsForkingModule(key, val) {
			// on this thread only, for this load only: its processes are
			// forked in here and keep what they inherit
			runtime.LockOSThread()
			if rc := C.sb_set_realtime(loadRTPriority); rc != 0 {
				log.Printf("engine: %s=%s: no realtime priority for its processes (rc=%d)", key, val, rc)
			}
			defer func() {
				C.sb_set_timeshare()
				runtime.UnlockOSThread()
			}()
		}
	}
	k, v := C.CString(key), C.CString(val)
	C.sb_set_param(C.int(i), k, v)
	C.free(unsafe.Pointer(k))
	C.free(unsafe.Pointer(v))
}

// cGet returns the value and whether the chain produced one. Large values
// (a module's chain_params, ui_hierarchy, an opaque state blob) get a
// bigger buffer when the first one fills up.
func cGet(i int, key string) (string, bool) {
	k := C.CString(key)
	defer C.free(unsafe.Pointer(k))
	first := getBufFirst
	if metaKey(key) {
		first = getBufMeta
	}
	for size := first; size <= getBufMax; size *= 16 {
		buf := C.malloc(C.size_t(size))
		n := int(C.sb_get_param(C.int(i), k, (*C.char)(buf), C.int(size)))
		if n < 0 {
			C.free(buf)
			return "", false
		}
		if n < size-1 {
			s := C.GoStringN((*C.char)(buf), C.int(n))
			C.free(buf)
			return s, true
		}
		C.free(buf)
	}
	return "", false
}

// cGetAround: cGet with each of keys set to before[i] for the read, and to
// after[i] once read, in one hold of the chain's lock (pungmod.go: a state
// read with the knobs as they stand, no block rendered between)
func cGetAround(i int, key string, keys, before, after []string) (string, bool) {
	n := len(keys)
	cs := make([]*C.char, 3*n+1) // keys, before, after (+1: never an empty slice)
	for j := 0; j < n; j++ {
		cs[j], cs[n+j], cs[2*n+j] = C.CString(keys[j]), C.CString(before[j]), C.CString(after[j])
	}
	defer func() {
		for _, c := range cs[:3*n] {
			C.free(unsafe.Pointer(c))
		}
	}()
	// the array of pointers lives in C memory (cgo: no Go pointers to Go pointers)
	arr := (**C.char)(C.malloc(C.size_t(len(cs)) * C.size_t(unsafe.Sizeof(uintptr(0)))))
	defer C.free(unsafe.Pointer(arr))
	ptrs := unsafe.Slice(arr, len(cs))
	copy(ptrs, cs)
	k := C.CString(key)
	defer C.free(unsafe.Pointer(k))
	for size := getBufMeta; size <= getBufMax; size *= 16 {
		buf := C.malloc(C.size_t(size))
		got := int(C.sb_get_param_around(C.int(i), C.int(n), &ptrs[0], &ptrs[n], &ptrs[2*n], k, (*C.char)(buf), C.int(size)))
		if got < 0 {
			C.free(buf)
			return "", false
		}
		if got < size-1 {
			s := C.GoStringN((*C.char)(buf), C.int(got))
			C.free(buf)
			return s, true
		}
		C.free(buf)
	}
	return "", false
}

func cMidi(i int, msg []byte, source int) {
	if len(msg) == 0 {
		return
	}
	C.sb_midi(C.int(i), (*C.uint8_t)(unsafe.Pointer(&msg[0])), C.int(len(msg)), C.int(source))
}

func cRender(i int, out, in []float32) float32 {
	var inp *C.float
	if in != nil {
		inp = (*C.float)(unsafe.Pointer(&in[0]))
	}
	return float32(C.sb_render(C.int(i), (*C.float)(unsafe.Pointer(&out[0])), inp, C.int(len(out)/2)))
}

// cSlotBusy: a long call holds slot i's chain (Slot.Set of a heavy key).
func cSlotBusy(i int, on bool) {
	v := 0
	if on {
		v = 1
	}
	C.sb_slot_busy(C.int(i), C.int(v))
}

func cChainMaxNs(i int) int64 { return int64(C.sb_chain_max_ns(C.int(i))) }

func cTakeMidiOut(i int, buf []byte) int {
	return int(C.sb_take_midi_out(C.int(i), (*C.uint8_t)(unsafe.Pointer(&buf[0])), C.int(len(buf))))
}

func setTempo(bpm float64)              { C.sb_set_tempo(C.float(bpm)) }
func setClock(status int, beat float64) { C.sb_set_clock(C.int(status), C.double(beat)) }

// runEngine is the render loop. It returns when stop closes.
func runEngine(h *Host, stop <-chan struct{}) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if rc := C.sb_set_realtime(rtPriority); rc != 0 {
		log.Printf("engine: SCHED_FIFO unavailable (rc=%d), running SCHED_OTHER", rc)
	}

	var out, in []float32
	midiBuf := make([]byte, 256)
	lastRate := 0
	for {
		select {
		case <-stop:
			return
		default:
		}
		period, rate := h.format()
		if rate != lastRate {
			if rate != moduleRate {
				log.Printf("engine: the bus runs at %d Hz, modules render at %d Hz: pitch and tempo will be off by %.1f%%",
					rate, moduleRate, 100*(float64(rate)/moduleRate-1))
			}
			lastRate = rate
		}
		if len(out) != period*2 {
			out = make([]float32, period*2)
			in = make([]float32, period*2)
		}

		slots := h.activeSlots()
		if len(slots) == 0 {
			// No slot at all (every Pung since version 2: its devices are Live's, each on a thread of
			// its own, rtloop.c): nothing here has time to keep. The loop woke 172 times a second for
			// nobody, about 1.5 % of a core at rest, on a Push as on a Mac's battery (measured 2026-11-29).
			// It looks four times a second whether a slot has come.
			h.stats.observe(0, period, rate)
			time.Sleep(250 * time.Millisecond)
			continue
		}
		wrote := false
		var work time.Duration // render time only: bus.Write's wait is pacing, not work
		for _, s := range slots {
			peak := float32(0)
			start := time.Now()
			if s.acquire() {
				s.drainMidi()
				input := s.readInput(in)
				peak = cRender(s.Index, out, input)
				s.live.feedAudio(out)
				// MIDI a module sent goes out on the slot's port
				for {
					n := cTakeMidiOut(s.Index, midiBuf)
					if n <= 0 {
						break
					}
					s.sendOut(midiBuf[:n])
				}
				s.own.Unlock()
			} else {
				clear(out)
				s.busySkips.Add(1)
			}
			s.setPeak(peak)
			work += time.Since(start)
			if s.bus != nil && s.bus.Connected() {
				s.bus.Write(out) // paces the loop: waits while the ring is full
				wrote = true
			}
		}
		h.stats.observe(work, period, rate)
		if !wrote {
			// no mixer takes audio: keep time ourselves so MIDI and the
			// transport still move, and come back when it appears
			time.Sleep(time.Duration(float64(period) / float64(rate) * float64(time.Second)))
		}
	}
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
