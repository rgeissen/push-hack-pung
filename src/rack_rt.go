package main

// rack_rt.go: Go's side of the rack's realtime half (rack_rt.h). Everything
// here is called off the audio thread: Go says what the rack is, and reads
// what the blocks measured. The block itself never enters Go.

/*
#cgo CFLAGS: -O2 -std=gnu11 -I${SRCDIR}
#include <stdlib.h>
#include "rack_rt.h"
*/
import "C"

import "unsafe"

// (the header's numbers are stated in engine_common.go and held to it by TestGoConstantsMirrorC)

func rtEditBegin() { C.rack_rt_edit_begin() }

func rtEditChain(i int, slots, kinds, bypass []int32, src, ch, lo, hi, vlo, vhi, transpose int,
	gain, pan float64, mute, solo bool) {
	n := len(slots)
	var ps, pk, pb *C.int
	if n > 0 {
		ps = (*C.int)(unsafe.Pointer(&slots[0]))
		pk = (*C.int)(unsafe.Pointer(&kinds[0]))
		pb = (*C.int)(unsafe.Pointer(&bypass[0]))
	}
	C.rack_rt_edit_chain(C.int(i), C.int(n), ps, pk, pb, C.int(src), C.int(ch), C.int(lo), C.int(hi),
		C.int(vlo), C.int(vhi), C.int(transpose), C.float(gain), C.float(pan), cbool(mute), cbool(solo))
}

func rtEditMaster(slots, bypass []int32, gain float64, limiter bool) {
	n := len(slots)
	var ps, pb *C.int
	if n > 0 {
		ps = (*C.int)(unsafe.Pointer(&slots[0]))
		pb = (*C.int)(unsafe.Pointer(&bypass[0]))
	}
	C.rack_rt_edit_master(C.int(n), ps, pb, C.float(gain), cbool(limiter))
}

func rtEditCount(n int) { C.rack_rt_edit_count(C.int(n)) }
func rtCommit()         { C.rack_rt_commit() }
func rtPanic()          { C.rack_rt_panic() }

// rtResting: the rack rests (rack.go): clock and sensing are not kept in the ring meanwhile
func rtResting(on bool) { C.rack_rt_resting(cbool(on)) }

func rtMidi(src int, msg []byte) { rtMidiTo(src, msg, -1) }

// rtMidiTo: aimed at one chain by its place in the plan (-1: whoever wants it).
func rtMidiTo(src int, msg []byte, to int) {
	if len(msg) == 0 || len(msg) > 3 {
		return
	}
	C.rack_rt_midi_to(C.int(src), (*C.uint8_t)(unsafe.Pointer(&msg[0])), C.int(len(msg)), C.int(to))
}

// rtRender: one block, from Go. The audio device never comes this way (its
// thread calls rack_rt_render in C, rackaudio_darwin.c); this is for the
// tests, which play the rack with no audio device at all.
func rtRender(outL, outR []float32, frames, rate int) {
	if frames <= 0 || len(outL) < frames || len(outR) < frames {
		return
	}
	C.rack_rt_render((*C.float)(unsafe.Pointer(&outL[0])), (*C.float)(unsafe.Pointer(&outR[0])),
		C.int(frames), C.int(rate))
}

func rtRecord(on bool) { C.rack_rt_record(cbool(on)) }

// rtTakeAudio: what the rack played since the last call, interleaved stereo.
func rtTakeAudio(buf []float32) int {
	if len(buf) < 2 {
		return 0
	}
	return int(C.rack_rt_take_audio((*C.float)(unsafe.Pointer(&buf[0])), C.int(len(buf)/2)))
}

func rtRecLost() uint64 { return uint64(C.rack_rt_recorded()) }

// rtWatch: record what this device is given and what it makes, for its live
// pictures (rackwatch.go). false: the block is already recording as many
// devices as it will.
func rtWatch(slot int) bool { return C.rack_rt_watch(C.int(slot)) != 0 }

func rtUnwatch(slot int) { C.rack_rt_unwatch(C.int(slot)) }

// rtTakeMidiFor: the MIDI that device was given since the last call, as the
// Push's pump takes it: four bytes each, the length first.
func rtTakeMidiFor(slot int, buf []byte) int {
	if len(buf) < 4 {
		return 0
	}
	return int(C.rack_rt_take_midi_for(C.int(slot), (*C.uint8_t)(unsafe.Pointer(&buf[0])), C.int(len(buf)/4)))
}

// rtTakeAudioFor: the samples that device made, interleaved stereo.
func rtTakeAudioFor(slot int, buf []float32) int {
	if len(buf) < 2 {
		return 0
	}
	return int(C.rack_rt_take_audio_for(C.int(slot), (*C.float)(unsafe.Pointer(&buf[0])), C.int(len(buf)/2)))
}

func rtPeakFor(slot int) float32 { return float32(C.rack_rt_peak_for(C.int(slot))) }

func rtMeter(chain int) float64 { return float64(C.rack_rt_meter(C.int(chain))) }
func rtNotes(chain int) int     { return int(C.rack_rt_notes(C.int(chain))) }
func rtBlocks() uint64          { return uint64(C.rack_rt_blocks()) }
func rtLate() uint64            { return uint64(C.rack_rt_late()) }
func rtSkipped() uint64         { return uint64(C.rack_rt_skipped()) }
func rtLoad() float64           { return float64(C.rack_rt_load()) }
func rtWorstUs() int64          { return int64(C.rack_rt_worst_us()) }
func rtVoices() int             { return int(C.rack_rt_voices()) }

// rtHeld: the notes a chain holds (chain -1: every chain's).
func rtHeld(chain int) []int {
	var bits [16]C.uint8_t
	C.rack_rt_held(C.int(chain), &bits[0])
	var out []int
	for i, b := range bits {
		for k := 0; k < 8; k++ {
			if b&(1<<uint(k)) != 0 {
				out = append(out, i*8+k)
			}
		}
	}
	return out
}

func cbool(b bool) C.int {
	if b {
		return 1
	}
	return 0
}
