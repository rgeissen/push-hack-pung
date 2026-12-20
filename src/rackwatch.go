package main

// rackwatch.go: what a rack device's sound is DOING, so its pictures move.
//
// Pung's live pictures - the envelopes, the filter's spectrum, an LFO's
// playhead, the note dots, the meter - are drawn from two facts: the notes
// a module was given and the samples it made (livestate.go, livefx.go). In
// Live those are taken up by the device's own pump (rtloop.go) 500 times a
// second. A rack device has no such pump: its blocks are the rack's
// (rack_rt.c), and until this file nothing took them up, so every one of
// those pictures stood still in a rack device's window while the sound
// played (found 2026-11-30: the owner's Vivace, "no animation at all").
//
// The block records only a device somebody is LOOKING at (rack_rt.h,
// rack_rt_watch): a rack may hold a hundred devices and a copy for each
// would be paid for by the ones nobody sees. "Looking" is the live session
// (livehub.go), which is the one reader of a slot's live state and runs
// exactly while a window or a page watches it - so a window that is closed
// costs this nothing, as a closed page already costs the session nothing.

import (
	"log"
	"time"
)

const (
	// rackWatchEvery: as the Push's pump (pumpEvery): a note reaches its
	// picture this much after the block that played it.
	rackWatchEvery = 2 * time.Millisecond
	// rackWatchIdle: nobody is looking at any rack device. The only work
	// then is asking, which is why it may be seldom.
	rackWatchIdle = 100 * time.Millisecond
)

// watchDevices: one goroutine for the rack's life.
func (r *rack) watchDevices() {
	var (
		mid  = make([]byte, 1024*4)
		aud  = make([]float32, 16384*2)
		on   = map[int]bool{} // the slots the block is recording
		said bool             // "no room" has been logged once
	)
	for {
		if r.ended() { // (an Audio Unit instance's rack, given back: racks.go)
			for n := range on {
				r.rt.unwatch(n)
			}
			if r.instance { // its realtime half, once nothing of Go's can be on its way to it any more
				time.AfterFunc(instRackFreeDelay, r.rt.free)
			}
			return
		}
		if r.h == nil || r.h.prov == nil {
			time.Sleep(rackWatchIdle)
			continue
		}
		for _, d := range r.h.prov.rackList() {
			n := d.s.Index
			// only this rack's own devices: only its blocks play them, so only its half records them (several racks:
			// an iPad's Pung Rack instances)
			if !d.lookedAt() || !r.owns(d) {
				if on[n] {
					r.rt.unwatch(n)
					delete(on, n)
				}
				continue
			}
			if !on[n] {
				if !r.rt.watch(n) {
					if !said {
						said = true
						log.Printf("rack: %d devices are being looked at at once; the rest draw no live pictures", rackWatch)
					}
					continue
				}
				on[n] = true
			}
			d.takeRackLive(r.rt, mid, aud)
		}
		if len(on) == 0 {
			time.Sleep(rackWatchIdle)
			continue
		}
		time.Sleep(rackWatchEvery)
	}
}

// lookedAt: somebody is watching this device's sound. The live session
// answers it: it runs while a window draws it or a page is subscribed, and
// stops when the last of them goes (livehub.go).
func (d *device) lookedAt() bool {
	if d.p == nil || d.p.h == nil {
		return false
	}
	return d.p.h.liveSessionIfAny(d.s).watched()
}

// takeRackLive: what the blocks left for this device since the last look,
// made its live state. Off the audio thread, as the Push's pump is.
func (d *device) takeRackLive(rt rackRT, mid []byte, aud []float32) {
	n := d.s.Index
	if k := rt.takeMidiFor(n, mid); k > 0 {
		for i := 0; i < k; i++ {
			ln := int(mid[i*4])
			if ln < 1 || ln > 3 {
				continue
			}
			msg := mid[i*4+1 : i*4+1+ln]
			d.s.live.trackMidi(msg)
			if pm := d.s.pm.Load(); pm != nil {
				pm.midi(msg) // the wheel and pressure, Pung's own sources (pungmod.go)
			}
		}
	}
	for {
		k := rt.takeAudioFor(n, aud)
		if k <= 0 {
			break
		}
		d.s.live.feedAudio(aud[:k*2])
	}
	// unconditionally: setPeak lets a meter fall when nothing came
	d.s.setPeak(rt.peakFor(n))
}
