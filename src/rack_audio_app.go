//go:build ios || apk

package main

// rack_audio_app.go: inside an app (on Android the app's AAudio stream calls it, android/app/src/main/cpp): on an iPad the Rack's audio device is its host (rackaudio_host.c): one device that is always
// there, named after what it is, at the host's rate; the host's MIDI is one source, always on.

/*
#include <stdint.h>
void rack_host_set(int on);
int rack_host_on(void);
int rack_host_rate(void);
int rack_host_frames(void);
uint64_t rack_host_calls(void);
*/
import "C"

const rackHasAudio = true

const hostDevID = 1

type audioDev struct {
	ID      uint32 `json:"id"`
	Name    string `json:"name"`
	Outs    int    `json:"outs"`
	Rate    int    `json:"rate"`
	Frames  int    `json:"frames"`
	Default bool   `json:"default"`
}

type midiSrc struct {
	N     int    `json:"n"`
	Name  string `json:"name"`
	On    bool   `json:"on"`
	Notes uint64 `json:"notes"`
}

func audioDevices() []audioDev {
	return []audioDev{{ID: hostDevID, Name: "The host", Outs: 2, Rate: int(C.rack_host_rate()), Frames: int(C.rack_host_frames()), Default: true}}
}

func audioStart(id uint32, frames int) error { C.rack_host_set(1); return nil }
func audioStop()                             { C.rack_host_set(0) }
func audioAbandon()                          { C.rack_host_set(0) }
func audioRunning() bool                     { return C.rack_host_on() != 0 }
func audioLost() bool                        { return false }

func audioNow() (uint32, string, int, int, float64) {
	r, f := int(C.rack_host_rate()), int(C.rack_host_frames())
	return hostDevID, "The host", r, f, float64(f) * 1000 / float64(max(r, 1))
}

func audioCallbacks() uint64 { return uint64(C.rack_host_calls()) }

// the host's MIDI arrives by itself (pung_host_midi): nothing to open, one source, always listened to
func midiStart() error            { return nil }
func midiStop()                   {}
func midiSources() []midiSrc      { return []midiSrc{{N: 0, Name: "The host", On: true}} }
func midiListen(src int, on bool) {}
func midiInject(msg []byte)       { rtMidi(-1, msg) }
func midiSeen() uint64            { return 0 }
func midiPlayed() uint64          { return 0 }

// a rack in a host never rests: the host decides when audio runs, and its MIDI goes straight to the realtime part
// (pung_host_midi), past the Go side that would wake a resting rack
func init() { rackNeverRests = true }
