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

import (
	"sort"
	"unsafe"
)

// (the header's numbers are stated in engine_common.go and held to it by TestGoConstantsMirrorC)

// rackRT: one rack's realtime half (rack_rt.h). The Mac's, the PC's and Linux's Rack use the default one; an iPad's Pung
// Rack makes one for every Audio Unit instance (racks.go), whose blocks the instance's render calls play.
type rackRT struct{ p *C.rack_rt }

var defaultRT = rackRT{C.rack_rt_default()}

func newRackRT() rackRT { return rackRT{C.rack_rt_new()} }

// c: the C rack; an empty rackRT (a rack made without one: the tests' own) is the default rack, which it always was
func (t rackRT) c() *C.rack_rt {
	if t.p == nil {
		return C.rack_rt_default()
	}
	return t.p
}

// free: only once no block can run on it any more
func (t rackRT) free() {
	if t.p != nil && t.p != defaultRT.p {
		C.rack_rt_free(t.p)
	}
}

// ptr: the C rack, for a render block that calls rack_rt_render_in itself (an iPad's Audio Unit)
func (t rackRT) ptr() unsafe.Pointer { return unsafe.Pointer(t.c()) }

func (t rackRT) editBegin() { C.rack_rt_edit_begin_in(t.c()) }

func (t rackRT) editChain(i int, slots, kinds, bypass []int32, src, ch, lo, hi, vlo, vhi, transpose int,
	gain, pan float64, mute, solo bool) {
	n := len(slots)
	var ps, pk, pb *C.int
	if n > 0 {
		ps = (*C.int)(unsafe.Pointer(&slots[0]))
		pk = (*C.int)(unsafe.Pointer(&kinds[0]))
		pb = (*C.int)(unsafe.Pointer(&bypass[0]))
	}
	C.rack_rt_edit_chain_in(t.c(), C.int(i), C.int(n), ps, pk, pb, C.int(src), C.int(ch), C.int(lo), C.int(hi),
		C.int(vlo), C.int(vhi), C.int(transpose), C.float(gain), C.float(pan), cbool(mute), cbool(solo))
}

// setRest: the silence after which a slot's instrument is not asked for sound, in frames (0: never)
func (t rackRT) setRest(slot, frames int) { C.rack_rt_set_rest_in(t.c(), C.int(slot), C.int(frames)) }

// tone: a finger's slide (-1 to 1) and pressure (0 to 1) shaped behind a slot's instrument (racktone.h)
func (t rackRT) tone(slot int, slide, press float64) {
	C.rack_rt_tone_in(t.c(), C.int(slot), C.float(slide), C.float(press))
}

// rested: the blocks an instrument was not asked for, in all
func (t rackRT) rested() uint32 { return uint32(C.rack_rt_rested_in(t.c())) }

func (t rackRT) editMaster(slots, bypass []int32, gain float64, limiter bool) {
	n := len(slots)
	var ps, pb *C.int
	if n > 0 {
		ps = (*C.int)(unsafe.Pointer(&slots[0]))
		pb = (*C.int)(unsafe.Pointer(&bypass[0]))
	}
	C.rack_rt_edit_master_in(t.c(), C.int(n), ps, pb, C.float(gain), cbool(limiter))
}

func (t rackRT) editCount(n int)       { C.rack_rt_edit_count_in(t.c(), C.int(n)) }
func (t rackRT) editChainID(i, id int) { C.rack_rt_edit_chain_id_in(t.c(), C.int(i), C.int(id)) }
func (t rackRT) commit()               { C.rack_rt_commit_in(t.c()) }
func (t rackRT) panic()                { C.rack_rt_panic_in(t.c()) }

// resting: the rack rests (rack.go): clock and sensing are not kept in the ring meanwhile
func (t rackRT) resting(on bool) { C.rack_rt_resting_in(t.c(), cbool(on)) }

// midiTo: aimed at one chain by its place in the plan (-1: whoever wants it).
func (t rackRT) midiTo(src int, msg []byte, to int) {
	if len(msg) == 0 || len(msg) > 3 {
		return
	}
	C.rack_rt_midi_to_in(t.c(), C.int(src), (*C.uint8_t)(unsafe.Pointer(&msg[0])), C.int(len(msg)), C.int(to))
}

// render: one block, from Go. An audio device or a host never comes this way (their threads call rack_rt_render in
// C); this is for the tests, which play a rack with no audio device at all.
func (t rackRT) render(outL, outR []float32, frames, rate int) {
	if frames <= 0 || len(outL) < frames || len(outR) < frames {
		return
	}
	C.rack_rt_render_in(t.c(), (*C.float)(unsafe.Pointer(&outL[0])), (*C.float)(unsafe.Pointer(&outR[0])),
		C.int(frames), C.int(rate))
}

func (t rackRT) record(on bool) { C.rack_rt_record_in(t.c(), cbool(on)) }

// takeAudio: what the rack played since the last call, interleaved stereo.
func (t rackRT) takeAudio(buf []float32) int {
	if len(buf) < 2 {
		return 0
	}
	return int(C.rack_rt_take_audio_in(t.c(), (*C.float)(unsafe.Pointer(&buf[0])), C.int(len(buf)/2)))
}

func (t rackRT) recLost() uint64 { return uint64(C.rack_rt_recorded_in(t.c())) }

// watch: record what this device is given and what it makes, for its live pictures (rackwatch.go). false: the
// block is already recording as many devices as it will.
func (t rackRT) watch(slot int) bool { return C.rack_rt_watch_in(t.c(), C.int(slot)) != 0 }
func (t rackRT) unwatch(slot int)    { C.rack_rt_unwatch_in(t.c(), C.int(slot)) }

// takeMidiFor: the MIDI that device was given since the last call, as the Push's pump takes it: four bytes each,
// the length first.
func (t rackRT) takeMidiFor(slot int, buf []byte) int {
	if len(buf) < 4 {
		return 0
	}
	return int(C.rack_rt_take_midi_for_in(t.c(), C.int(slot), (*C.uint8_t)(unsafe.Pointer(&buf[0])), C.int(len(buf)/4)))
}

// takeAudioFor: the samples that device made, interleaved stereo.
func (t rackRT) takeAudioFor(slot int, buf []float32) int {
	if len(buf) < 2 {
		return 0
	}
	return int(C.rack_rt_take_audio_for_in(t.c(), C.int(slot), (*C.float)(unsafe.Pointer(&buf[0])), C.int(len(buf)/2)))
}

func (t rackRT) peakFor(slot int) float32 { return float32(C.rack_rt_peak_for_in(t.c(), C.int(slot))) }

func (t rackRT) meter(chain int) float64 { return float64(C.rack_rt_meter_in(t.c(), C.int(chain))) }
func (t rackRT) notes(chain int) int     { return int(C.rack_rt_notes_in(t.c(), C.int(chain))) }
func (t rackRT) blocks() uint64          { return uint64(C.rack_rt_blocks_in(t.c())) }
func (t rackRT) late() uint64            { return uint64(C.rack_rt_late_in(t.c())) }
func (t rackRT) skipped() uint64         { return uint64(C.rack_rt_skipped_in(t.c())) }
func (t rackRT) over() uint64            { return uint64(C.rack_rt_over_in(t.c())) }
func (t rackRT) top() float64            { return float64(C.rack_rt_top_in(t.c())) }
func (t rackRT) load() float64           { return float64(C.rack_rt_load_in(t.c())) }
func (t rackRT) worstUs() int64          { return int64(C.rack_rt_worst_us_in(t.c())) }
func (t rackRT) voices() int             { return int(C.rack_rt_voices_in(t.c())) }

// held: the notes a chain holds (chain -1: every chain's).
func (t rackRT) held(chain int) []int {
	var bits [16]C.uint8_t
	C.rack_rt_held_in(t.c(), C.int(chain), &bits[0])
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

// played: the keys struck into the rack lately, whatever the zones, each with its number (rising, never reused while the
// rack lives), oldest first: a chain's zone is set by playing its lowest and highest key
func (t rackRT) played() []playedKey {
	var raw [16]C.uint64_t
	C.rack_rt_played_in(t.c(), &raw[0])
	var out []playedKey
	for _, v := range raw {
		if v != 0 {
			out = append(out, playedKey{N: uint64(v) >> 8, Key: int(v & 0x7F)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].N < out[j].N })
	return out
}

// the default rack's, by the names they always had (the Mac's and Linux's MIDI paths, the tests)
func rtMidiBytes(src int, b []byte) {
	C.rack_rt_midi_bytes(C.int(src), (*C.uint8_t)(unsafe.Pointer(&b[0])), C.int(len(b)))
}
func rtPanic()                                        { defaultRT.panic() }
func rtMidi(src int, msg []byte)                      { defaultRT.midiTo(src, msg, -1) }
func rtMidiTo(src int, msg []byte, to int)            { defaultRT.midiTo(src, msg, to) }
func rtRender(outL, outR []float32, frames, rate int) { defaultRT.render(outL, outR, frames, rate) }

func cbool(b bool) C.int {
	if b {
		return 1
	}
	return 0
}
