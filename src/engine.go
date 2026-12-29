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
//
// What of the engine is Go alone is in engine_common.go; a build without cgo
// (a deployment that plays nothing) has engine_nocgo.go in this file's place.

/*
#cgo CFLAGS: -O2 -std=gnu11 -I${SRCDIR}
#cgo !windows LDFLAGS: -ldl -lm -lpthread
#cgo windows LDFLAGS: -lavrt -lm -l:libwinpthread.a
#include <stdlib.h>
#include "bridge.h"
*/
import "C"

import (
	"errors"
	"log"
	"runtime"
	"time"
	"unsafe"
)

func engineInit(chainDir string) error {
	cs := C.CString(chainDir)
	defer C.free(unsafe.Pointer(cs))
	if C.sb_init(cs) != 0 {
		return errors.New(C.GoString(C.sb_error()))
	}
	return nil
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
func cGet(i int, key string) (string, bool) { return cGetBy(i, key, false) }

// cGetBeside: cGet without the chain's lock (Slot.Get, beside)
func cGetBeside(i int, key string) (string, bool) { return cGetBy(i, key, true) }

func cGetBy(i int, key string, beside bool) (string, bool) {
	k := C.CString(key)
	defer C.free(unsafe.Pointer(k))
	first := getBufFirst
	if metaKey(key) {
		first = getBufMeta
	}
	for size := first; size <= getBufMax; size *= 16 {
		buf := C.malloc(C.size_t(size))
		var n int
		if beside {
			n = int(C.sb_get_param_beside(C.int(i), k, (*C.char)(buf), C.int(size)))
		} else {
			n = int(C.sb_get_param(C.int(i), k, (*C.char)(buf), C.int(size)))
		}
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

// cCallSince: the call slot is in, how long it has run (watchdog.go)
func cCallSince(slot int) slotCall {
	var op C.int
	var key [48]C.char
	ns := C.sb_call_since(C.int(slot), &op, &key[0], C.int(len(key)))
	if ns <= 0 {
		return slotCall{}
	}
	return slotCall{op: int(op), key: C.GoString((*C.char)(unsafe.Pointer(&key[0]))), ran: time.Duration(ns)}
}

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

// cHoldMax: the longest hold of slot's lock since the last ask, and the call
// that held it ("get timbre", "render"): what a realtime thread that waited
// (acquire_max_us) waited for.
func cHoldMax(slot int) (time.Duration, string) {
	var op C.int
	var key [48]C.char
	ns := C.sb_hold_max_ns(C.int(slot), &op, &key[0], C.int(len(key)))
	if ns <= 0 {
		return 0, ""
	}
	what := callNames[int(op)]
	if k := C.GoString((*C.char)(unsafe.Pointer(&key[0]))); k != "" && (int(op) == callSet || int(op) == callGet) {
		what += " " + k
	}
	return time.Duration(ns), what
}
