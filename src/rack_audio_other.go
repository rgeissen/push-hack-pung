//go:build !darwin && !windows && !desktop && !apk

package main

// rack_audio_other.go: the rack's engine is every platform's, its audio
// device and MIDI sources are not. On a Push the rack is not offered: Live
// is the host there, and Pung's devices are in its Set. The rack's own
// tests run against this (no device, no sound), and the engine itself is
// tested through the chains, not through a driver.

const rackHasAudio = false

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

func audioDevices() []audioDev                      { return nil }
func audioStart(id uint32, frames int) error        { return errNoRackAudioHere }
func audioStop()                                    {}
func audioAbandon()                                 {}
func audioRunning() bool                            { return false }
func audioLost() bool                               { return false }
func audioNow() (uint32, string, int, int, float64) { return 0, "", 0, 0, 0 }
func audioCallbacks() uint64                        { return 0 }
func midiStart() error                              { return errNoRackAudioHere }
func midiStop()                                     {}
func midiSources() []midiSrc                        { return nil }
func midiListen(src int, on bool)                   {}
func midiInject(msg []byte)                         { rtMidi(-1, msg) }
func midiSeen() uint64                              { return 0 }
func midiPlayed() uint64                            { return 0 }
