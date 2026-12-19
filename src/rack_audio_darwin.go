//go:build darwin && !ios

package main

// rack_audio_darwin.go: the rack's audio device and MIDI sources on a Mac
// (rackaudio_darwin.h). Nothing here is on the audio path.

/*
#cgo CFLAGS: -O2 -std=gnu11 -I${SRCDIR}
#cgo LDFLAGS: -framework CoreAudio -framework AudioToolbox -framework AudioUnit -framework CoreMIDI -framework CoreFoundation
#include <stdlib.h>
#include "rackaudio_darwin.h"
*/
import "C"

import (
	"errors"
	"unsafe"
)

const rackHasAudio = true

type audioDev struct {
	ID      uint32 `json:"id"`
	Name    string `json:"name"`
	Outs    int    `json:"outs"`
	Rate    int    `json:"rate"`
	Frames  int    `json:"frames"`
	Default bool   `json:"default"`
}

func audioDevices() []audioDev {
	var buf [64]C.rack_audio_dev
	n := int(C.rack_audio_list(&buf[0], C.int(len(buf))))
	out := make([]audioDev, 0, n)
	for i := 0; i < n; i++ {
		d := buf[i]
		out = append(out, audioDev{ID: uint32(d.id), Name: C.GoString(&d.name[0]), Outs: int(d.outs),
			Rate: int(d.rate), Frames: int(d.frames), Default: d.is_default != 0})
	}
	return out
}

func audioStart(id uint32, frames int) error {
	var err [256]C.char
	if C.rack_audio_start(C.uint(id), C.int(frames), &err[0], C.int(len(err))) != 0 {
		s := C.GoString(&err[0])
		if s == "" {
			s = "the audio device did not start"
		}
		return errors.New(s)
	}
	return nil
}

func audioStop()         { C.rack_audio_stop() }
func audioAbandon()      { C.rack_audio_abandon() }
func audioRunning() bool { return C.rack_audio_running() != 0 }
func audioLost() bool    { return false } // (CoreAudio's output unit says nothing of a device that went; rack.go, watchAudio)

// audioNow: what the rack plays through at this moment
func audioNow() (id uint32, name string, rate int, frames int, latencyMs float64) {
	var cid C.uint
	var nm [128]C.char
	var r C.double
	var fr C.int
	var lat C.double
	C.rack_audio_info(&cid, &nm[0], C.int(len(nm)), &r, &fr, &lat)
	return uint32(cid), C.GoString(&nm[0]), int(r), int(fr), float64(lat)
}

func audioCallbacks() uint64 { return uint64(C.rack_audio_callbacks()) }

type midiSrc struct {
	N     int    `json:"n"`
	Name  string `json:"name"`
	On    bool   `json:"on"`
	Notes uint64 `json:"notes"`
}

func midiStart() error {
	var err [256]C.char
	if C.rack_midi_start(&err[0], C.int(len(err))) != 0 {
		return errors.New(C.GoString(&err[0]))
	}
	return nil
}

func midiStop() { C.rack_midi_stop() }

func midiSources() []midiSrc {
	// what is plugged in NOW, not what was plugged in when Pung started: a
	// keyboard is plugged in after login, and CoreMIDI's own notification
	// never reaches this process (rackaudio_darwin.c, rack_midi_rescan)
	C.rack_midi_rescan()
	var buf [C.RACK_SRC_MAX]C.rack_midi_src
	n := int(C.rack_midi_list(&buf[0], C.int(len(buf))))
	out := make([]midiSrc, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, midiSrc{N: i, Name: C.GoString(&buf[i].name[0]), On: buf[i].on != 0,
			Notes: uint64(buf[i].notes)})
	}
	return out
}

func midiListen(src int, on bool) { C.rack_midi_listen(C.int(src), cbool(on)) }

// midiInject: Pung's own keyboard and the page. Every chain hears it,
// whatever source it listens to.
func midiInject(msg []byte) {
	if len(msg) == 0 || len(msg) > 3 {
		return
	}
	C.rack_midi_inject((*C.uint8_t)(unsafe.Pointer(&msg[0])), C.int(len(msg)))
}

func midiSeen() uint64 { return uint64(C.rack_midi_seen()) }

// midiPlayed: of what came in, what a player plays (no clock, no active sensing): what wakes a resting rack
func midiPlayed() uint64 { return uint64(C.rack_midi_played()) }
