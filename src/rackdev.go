package main

// rackdev.go: a device of the rack's is a Pung device, the same kind of
// thing Live loads (devices.go): one chain-host slot, one module, its own
// state, sounds and window. It is simply not given to a host.
//
// So everything already built for a device works on a rack's device: the
// window (winview.go), the sound browser, Pung's own modulation, the
// parameter API. The provider keeps them apart from the ones Live has, so
// the Devices page stays what it says it is.

import (
	"errors"
	"fmt"
	"math"
	"sync/atomic"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// classFor: the class of this module as this kind, as the contract names it
// (never one of the devices from before: those are for Sets that have them).
func (p *provider) classFor(module, kind string) *sclass {
	want := map[string]string{
		"instrument": livedevice.Instrument,
		"audio_fx":   livedevice.Effect,
		"midi_fx":    livedevice.MIDI,
	}[kind]
	var found *sclass
	for _, c := range p.classes {
		if c.module != module || c.Class.Kind != want {
			continue
		}
		if !c.legacy {
			return c
		}
		found = c
	}
	return found
}

// newRackDevice: a module in a slot of its own, as a device.
func (p *provider) newRackDevice(module, kind string) (*device, error) {
	sc := p.classFor(module, kind)
	if sc == nil {
		return nil, fmt.Errorf("%s is not installed as a %s", module, kind)
	}
	p.mu.Lock()
	slot := p.freeSlot()
	if slot >= 0 {
		p.used[slot] = true
	}
	p.mu.Unlock()
	if slot < 0 {
		return nil, fmt.Errorf("all %d chains are in use", maxSlots-1)
	}
	if err := cSlotCreate(slot); err != nil {
		p.release(slot)
		return nil, err
	}
	s := &Slot{Index: slot, Name: sc.Class.Name, midi: make(chan midiMsg, 1024), seq: p.h.seq}
	if l := limitsOf(module); l != nil && l.Emulator {
		s.emulator = true
	}
	switch sc.Class.Kind {
	case livedevice.Instrument:
		s.Set("synth:module", module)
	case livedevice.Effect:
		s.Set("fx1:module", module)
	case livedevice.MIDI:
		s.Set("midi_fx1:module", module)
		sinkMIDI(s) // its notes leave through the built-in sink, which the rack reads
	}
	d := &device{p: p, c: sc, s: s, in: make([]float32, livedevice.MaxFrames*2),
		out: make([]float32, livedevice.MaxFrames*2), midiBuf: make([]byte, 256),
		norms: make([]atomic.Uint64, len(sc.Class.Params)), reports: map[int]float64{}}
	for i, prm := range sc.Class.Params {
		d.norms[i].Store(math.Float64bits(prm.Default))
	}
	d.follow()
	p.mu.Lock()
	if p.rackDevs == nil {
		p.rackDevs = map[int]*device{}
	}
	p.rackDevs[slot] = d
	p.mu.Unlock()
	p.gen.Add(1)
	if lib := p.h.sounds; lib != nil {
		go lib.warm(d)
	}
	// a module that does its setting up in the first render does it here, off
	// the audio thread, as a device in Live does (devices.go)
	go cWarm(slot, 8)
	return d, nil
}

// dropRackDevice: its slot is given back; its window, if one is open, ends
// with it (winview.go sees the device is gone).
func (p *provider) dropRackDevice(d *device) {
	if d == nil {
		return
	}
	p.mu.Lock()
	delete(p.rackDevs, d.s.Index)
	p.mu.Unlock()
	p.gen.Add(1)
	d.Close()
}

// rackDevice: a device of the rack's by its slot, for the calls that take a
// device number (the window, sounds, parameters).
func (p *provider) rackDevice(n int) *device {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.rackDevs[n]
}

func (p *provider) rackList() []*device {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]*device, 0, len(p.rackDevs))
	for _, d := range p.rackDevs {
		out = append(out, d)
	}
	return out
}

var errNoSuchDevice = errors.New("no such device")
