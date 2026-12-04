//go:build windows

package main

// rack_audio_windows.go: the rack's engine is every platform's; its audio
// device and MIDI sources are not built on Windows yet (WASAPI and Windows
// MIDI: docs/PUNG-WINDOWS.md). Until they are, the rack is not offered here,
// as on a Push.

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
func audioNow() (uint32, string, int, int, float64) { return 0, "", 0, 0, 0 }
func audioCallbacks() uint64                        { return 0 }
func midiStart() error                              { return errNoRackAudioHere }
func midiStop()                                     {}
func midiSources() []midiSrc                        { return nil }
func midiListen(src int, on bool)                   {}
func midiInject(msg []byte)                         { rtMidi(-1, msg) }
func midiSeen() uint64                              { return 0 }
