package main

// notesout.go: an instrument that sends notes. What a synth's own sequencer, arpeggiator or chord makes can go on to the
// host, for another track to play or to be recorded (Live's "MIDI From", the device's own output): an instrument's Notes Out.
//
// A module says so in its module.json, "notes_out": true. Its device then has an event output beside its audio, and what it
// sends (the host interface's midi_send_external) goes to the host on the channels it sent it on. Every other instrument
// stays the device it is in the Sets it is saved in: an output added to it would make it another one.
//
// The plugin has to know of it: the device layer's Class carries it where this Pung is built with the layer's patched
// copy (a computer's); with a core that has no such field (a Push's plugin is that core's own build) nothing is sent.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// moduleSendsNotes: the module says its instrument sends notes.
func moduleSendsNotes(dir string) bool {
	raw, err := os.ReadFile(filepath.Join(dir, "module.json"))
	if err != nil {
		return false
	}
	var j struct {
		Notes        bool `json:"notes_out"`
		Capabilities struct {
			Notes bool `json:"notes_out"`
		} `json:"capabilities"`
	}
	json.Unmarshal(raw, &j) //nolint:errcheck
	return j.Notes || j.Capabilities.Notes
}

// moduleKnowsRenders: the module says it is told when its host renders a file ("knows_offline": true): then "offline" is set
// to 1, and to 0 when it plays again. (An instrument may work finer then.)
func moduleKnowsRenders(dir string) bool {
	raw, err := os.ReadFile(filepath.Join(dir, "module.json"))
	if err != nil {
		return false
	}
	var j struct {
		Capabilities struct {
			Offline bool `json:"knows_offline"`
		} `json:"capabilities"`
	}
	json.Unmarshal(raw, &j) //nolint:errcheck
	return j.Capabilities.Offline
}

func notesOutField(c *livedevice.Class) reflect.Value {
	if c == nil {
		return reflect.Value{}
	}
	return reflect.ValueOf(c).Elem().FieldByName("MIDIOut")
}

// setSendsNotes gives an instrument's class its event output, where the device layer has one to give.
func setSendsNotes(c *livedevice.Class, on bool) {
	if f := notesOutField(c); f.IsValid() && c.Kind == livedevice.Instrument {
		f.SetBool(on)
	}
}

// sendsNotes: this device has that output.
func sendsNotes(c *livedevice.Class) bool {
	f := notesOutField(c)
	return f.IsValid() && f.Bool()
}
