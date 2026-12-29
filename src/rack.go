package main

// rack.go: the Pung Rack (docs/PUNG-RACK.md).
//
// The rack is chains; a chain is Pung devices in the order Live puts them
// in (MIDI effects, one instrument, audio effects), each device a slot of
// its own (rackdev.go). A chain listens to a MIDI source and channel within
// a key and velocity zone, and has a mixer strip; the master is a chain of
// audio effects over the sum.
//
// This file owns what the rack IS and says it to the realtime half
// (rack_rt.h) as a plan, which the audio device's thread plays. Nothing
// here is on the audio path: every change is a new plan, committed whole.

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var errNoRackAudioHere = errors.New("the rack plays where Pung has an audio device of its own")

const (
	rackFile     = "rack.json"
	rackSaveWait = 1500 * time.Millisecond // a change is written this long after the last one
)

type rackDevice struct {
	ID     int    `json:"id"`
	Module string `json:"module"`
	Kind   string `json:"kind"` // midi_fx | instrument | audio_fx
	Name   string `json:"name"`
	Bypass bool   `json:"bypass"`

	d     *device         // nil while the rack is off
	State json.RawMessage `json:"state,omitempty"` // what it was, for the next start
	Sound string          `json:"sound,omitempty"`
	// Carried: the sound a stack brought for it (stacks.go, stackModule):
	// given once, behind the state, when the device is made
	Carried json.RawMessage `json:"carried,omitempty"`
	// was: which sound it was and the steps made on it, while it is gone (rackundo.go)
	was *rackWas
	// adopting: it is still taking the state it had (makeLocked): what it holds meanwhile is no one's
	adopting atomic.Pointer[device] // (the one that takes it: another made meanwhile is not done when the first is)
	// back, carrying: what it is to be once it has taken its state, for one that goes again before that
	back     *rackWas
	carrying json.RawMessage
}

type rackChain struct {
	ID        int           `json:"id"`
	Name      string        `json:"name"`
	Devices   []*rackDevice `json:"devices"`
	Source    int           `json:"source"`  // -1: any source
	Channel   int           `json:"channel"` // -1: any; else 0..15
	KeyLo     int           `json:"key_lo"`
	KeyHi     int           `json:"key_hi"`
	VelLo     int           `json:"vel_lo"`
	VelHi     int           `json:"vel_hi"`
	Transpose int           `json:"transpose"`
	GainDB    float64       `json:"gain_db"`
	Pan       float64       `json:"pan"` // -1 left, 1 right
	Mute      bool          `json:"mute"`
	Solo      bool          `json:"solo"`

	rtIndex int // where it stands in the plan the blocks play
}

type rackSave struct {
	Version    int           `json:"pung_rack"`
	Name       string        `json:"name,omitempty"`
	On         bool          `json:"on"`
	Device     uint32        `json:"device"` // the audio device, 0: the Mac's own
	Frames     int           `json:"frames"`
	Chains     []*rackChain  `json:"chains"`
	Master     []*rackDevice `json:"master"`
	MasterGain float64       `json:"master_gain_db"`
	Limiter    bool          `json:"limiter"`
	Tempo      float64       `json:"tempo"`
	NextID     int           `json:"next_id"`
}

type rack struct {
	h   *Host
	dir string
	rt  rackRT // its realtime half: the default one, or an Audio Unit instance's own (racks.go)
	// instance: an iPad's Pung Rack in a host: the host is its audio device and keeps its state in its project, so it
	// has no device of its own to open, no file to write and never rests (racks.go)
	instance bool

	mu         sync.Mutex
	on         bool
	name       string
	device     uint32
	frames     int
	chains     []*rackChain
	master     []*rackDevice
	masterGain float64
	limiter    bool
	tempo      float64
	nextID     int
	err        string // why it is not playing, when it should be
	trying     bool   // one goroutine is asking the audio device again (keepTrying)
	// the rest (restTick): after rackRestAfter with nothing played and nothing sounding, the audio device is given
	// back until the next note
	resting    bool
	quietSince time.Time
	lastPlayed uint64

	hist    rackHist // the steps made on the rack itself (rackundo.go)
	gen     uint64   // bumped whenever the rack's shape or settings change
	saveAt  time.Time
	saving  bool
	started time.Time

	hands keyHands // the fingers on its own keyboards (rackkeys.go)

	rec recorder // what it played, into a file (rackrec.go)

	gone atomic.Bool // an instance's rack, given back (racks.go): its goroutines end
}

func (r *rack) ended() bool { return r.gone.Load() }

// owns: this device is one of this rack's (a chain's or the master's)
func (r *rack) owns(d *device) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.chains {
		for _, rd := range c.Devices {
			if rd.d == d {
				return true
			}
		}
	}
	for _, rd := range r.master {
		if rd.d == d {
			return true
		}
	}
	return false
}

func newRack(h *Host) *rack {
	// 256 frames to begin with, not whatever the device last had: measured on
	// this Mac (docs/PUNG-RACK.md), the built-in speakers at 512 cost five
	// times as much processor per frame as at 256, and answer 6 ms later. A
	// device that will not have 256 keeps its own.
	r := &rack{h: h, dir: h.dataDir, rt: defaultRT, masterGain: 0, limiter: true, tempo: 120, nextID: 1, frames: 256}
	r.load()
	// its devices' live pictures: what the blocks gave them and what they
	// made, taken up while somebody looks (rackwatch.go)
	go r.watchDevices()
	go r.watchAudio()
	return r
}

// watchAudio: a device taken away while the rack plays (a USB interface
// unplugged, an output disabled in Windows' settings, its format changed
// there) ends the stream on its own thread; the rack says so and tries again
// every second, so it plays the moment the device is back, as at a start.
// Where a driver never says so (the Mac's), audioLost is always false.
func (r *rack) watchAudio() {
	for {
		time.Sleep(time.Second)
		r.mu.Lock()
		r.restTick(time.Now())
		r.keepTick(time.Now())
		if r.on && !r.trying && !audioRunning() && audioLost() && !audioOpening.Load() {
			audioStop() // (its thread ended by itself: joined, so the next start is clean)
			r.err = "the audio device went away: the rack plays again when it is back, or choose another device"
			log.Printf("rack: the audio device went away; waiting for it")
			r.keepTrying()
		}
		r.mu.Unlock()
	}
}

// ---- the rest -----------------------------------------------------------
//
// A rack that is on kept its audio device running for good, playing silence: macOS then holds the Mac awake, and
// with some devices its screen too (the owner's Mac Mini, 2026-12-09: "it doesn't automatically turn the screen off
// since we installed pung"; coreaudiod's "prevent display sleep" held for 732 hours, an audio device's). So after
// rackRestAfter with no note, no controller, no voice and no recording, the device is given back (audioStop; the
// devices, their sounds and MIDI stay), and the first note a player plays takes it again: the note waits in the
// ring meanwhile and is played the moment the device runs (a few ms later; tens with some interfaces). Clock and
// active sensing wake nothing and are not kept while it rests (rtResting). Pung's own emulators rest the same way
// in silence (NATIVE-MODULES.md, rule 9).

// rackRestAfter: how long a rack plays nothing before it rests (a var for the tests; PUNG_RACK_REST_S for a
// test of a whole Pung)
var rackRestAfter = func() time.Duration {
	if s, err := strconv.Atoi(os.Getenv("PUNG_RACK_REST_S")); err == nil && s > 0 {
		return time.Duration(s) * time.Second
	}
	return 3 * time.Minute
}()

// rackNeverRests: a rack whose host decides when audio runs (an iPad's AUv3: rack_audio_ios.go) never gives it back
var rackNeverRests = false

// restTick: once a second (watchAudio), the rack held
func (r *rack) restTick(now time.Time) {
	if r.instance {
		return
	}
	if rackNeverRests || !r.on || r.trying || r.resting || !audioRunning() || audioOpening.Load() {
		r.quietSince = now
		r.lastPlayed = midiPlayed()
		return
	}
	if p := midiPlayed(); p != r.lastPlayed || r.rt.voices() > 0 || r.recording() {
		r.lastPlayed, r.quietSince = p, now
		return
	}
	if now.Sub(r.quietSince) >= rackRestAfter {
		r.restLocked()
	}
}

func (r *rack) recording() bool {
	r.rec.mu.Lock()
	defer r.rec.mu.Unlock()
	return r.rec.on
}

// restLocked: the audio device given back until the next note (waitForANote)
func (r *rack) restLocked() {
	r.rt.resting(true)
	audioStop()
	r.resting = true
	log.Printf("rack: resting: nothing played for %s; the audio device is given back until the next note", rackRestAfter)
	go r.waitForANote()
}

// waitForANote: while it rests, what a player plays wakes it (looked at 250 times a second: a note waits in the
// ring, so this decides only how soon the device is asked for)
func (r *rack) waitForANote() {
	for {
		time.Sleep(4 * time.Millisecond)
		r.mu.Lock()
		if !r.resting || !r.on {
			r.mu.Unlock()
			return
		}
		if midiPlayed() != r.lastPlayed {
			r.wakeLocked("a note")
			r.mu.Unlock()
			return
		}
		r.mu.Unlock()
	}
}

// wake: the same, from outside (Pung's keyboard, the page)
func (r *rack) wake(why string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.wakeLocked(why)
}

// wakeLocked: a resting rack takes its audio device again
func (r *rack) wakeLocked(why string) {
	if !r.resting {
		return
	}
	r.resting = false
	r.rt.resting(false)
	r.quietSince, r.lastPlayed = time.Now(), midiPlayed()
	t := time.Now()
	if err := audioStartWatched(r.device, r.frames); err != nil {
		r.err = err.Error()
		log.Printf("rack: woken by %s, but the audio device did not start: %v", why, err)
		r.keepTrying()
		return
	}
	_, name, _, _, _ := audioNow()
	log.Printf("rack: awake (%s): playing through %s again in %d ms", why, name, time.Since(t).Milliseconds())
}

// ---- what it is ---------------------------------------------------------

func (r *rack) load() {
	b, err := os.ReadFile(filepath.Join(r.dir, rackFile))
	if err != nil {
		// no rack of its own yet: the installer may have been asked for one
		// ("Play without a DAW too"), which is this file and nothing else
		if _, e := os.Stat(filepath.Join(r.dir, "rack-on")); e == nil {
			r.on = true
			log.Printf("rack: the installer was asked to play without a DAW")
		}
		// A rack nobody has made yet is ONE chain, ready for an instrument -
		// not an empty page, and not a row of them (the owner, 2026-11-30:
		// "there is no reason to start with 10 chains - why not just start
		// with 1"). Emptying it afterwards is the player's own doing and
		// stays done: this is only ever the first rack.
		r.chains = []*rackChain{{ID: r.take(), Name: "Chain 1", Source: -1, Channel: -1,
			KeyLo: 0, KeyHi: 127, VelLo: 1, VelHi: 127}}
		return
	}
	var s rackSave
	if json.Unmarshal(b, &s) != nil || s.Version != 1 {
		return
	}
	r.name, r.device, r.frames = s.Name, s.Device, s.Frames
	r.chains, r.master = s.Chains, s.Master
	r.masterGain, r.limiter, r.tempo = s.MasterGain, s.Limiter, s.Tempo
	r.nextID, r.on = s.NextID, s.On
	if r.tempo < 20 {
		r.tempo = 120
	}
	if r.nextID < 1 {
		r.nextID = 1
	}
	for _, c := range r.chains {
		if c.KeyHi == 0 && c.KeyLo == 0 {
			c.KeyHi = 127
		}
		if c.VelHi == 0 {
			c.VelLo, c.VelHi = 1, 127
		}
	}
}

// saveSoon: the rack as it stands is written a moment after the last change
// (a fader moved is not a file written a hundred times).
func (r *rack) saveSoon() {
	if r.instance { // (its state is the host's to keep, in its project: racks.go, rackState)
		return
	}
	r.saveAt = time.Now().Add(rackSaveWait)
	if r.saving {
		return
	}
	r.saving = true
	go func() {
		for {
			r.mu.Lock()
			wait := time.Until(r.saveAt)
			if wait <= 0 {
				r.saving = false
				r.writeLocked()
				r.mu.Unlock()
				return
			}
			r.mu.Unlock()
			time.Sleep(wait)
		}
	}()
}

// writeLocked: caller holds the lock.
func (r *rack) writeLocked() {
	if r.instance { // (an instance's rack is its host's to keep, never Pung's file)
		return
	}
	for _, c := range r.chains {
		for _, rd := range c.Devices {
			rd.keep()
		}
	}
	for _, rd := range r.master {
		rd.keep()
	}
	s := rackSave{Version: 1, Name: r.name, On: r.on, Device: r.device, Frames: r.frames,
		Chains: r.chains, Master: r.master, MasterGain: r.masterGain, Limiter: r.limiter,
		Tempo: r.tempo, NextID: r.nextID}
	b, err := json.MarshalIndent(s, "", " ")
	if err != nil {
		return
	}
	tmp := filepath.Join(r.dir, rackFile+".new")
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, filepath.Join(r.dir, rackFile)) //nolint:errcheck
	}
}

// keepTick: a sound changed on a device of the rack (a knob, a switch, another sound; not the rack's own shape, which
// saves by itself) is in the file once it has been quiet for keepQuiet, as a Live device's is (keptstate.go). Until
// 0.20.0 it was not: a knob turned in the Rack was back where it had been at the next start, unless something else of the
// rack was changed after it (found 2026-12-22 by updating a Pung with a rack). Caller holds the lock.
func (r *rack) keepTick(now time.Time) {
	due := false
	look := func(rd *rackDevice) {
		if rd.d == nil || rd.adopting.Load() != nil {
			return
		}
		if rd.d.s != nil && rd.d.s.dirty.Swap(false) { // written through Slot.Set
			rd.d.changedAt.Store(now.UnixNano())
		}
		if at := rd.d.changedAt.Load(); at != 0 && now.Sub(time.Unix(0, at)) >= keepQuiet {
			due = rd.d.changedAt.CompareAndSwap(at, 0) || due
		}
	}
	for _, c := range r.chains {
		for _, rd := range c.Devices {
			look(rd)
		}
	}
	for _, rd := range r.master {
		look(rd)
	}
	if due {
		r.saveSoon()
	}
}

// keepNow: Pung is ending: the rack as it sounds, whatever was changed a moment ago
func (r *rack) keepNow() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range append([]*rackChain{{Devices: r.master}}, r.chains...) {
		for _, rd := range c.Devices {
			if rd.d != nil {
				r.writeLocked()
				return
			}
		}
	}
}

// keep: what a device holds now, for the file (and for the next start).
func (rd *rackDevice) keep() {
	if rd.d == nil || rd.adopting.Load() != nil { // (still taking the state it had: that one is the one to keep)
		return
	}
	if st, err := rd.d.State(); err == nil && st != "" {
		// never over the one it has with a state that does not name this
		// module: a device asked in its first moments answers with the chain
		// before its module is in, and the next start then refuses it
		// ("a state for \"\", not chord", 2026-11-30)
		if len(rd.State) == 0 || stateIsFor(st, rd.d.c.Class.Kind, rd.Module) {
			rd.State = json.RawMessage(st)
		}
	}
	rd.d.snd.mu.Lock()
	if c := rd.d.snd.current; c != nil {
		rd.Sound = c.Name
	}
	rd.d.snd.mu.Unlock()
}

// ---- the plan the blocks play -------------------------------------------

// stateIsFor: does this state name the module it is kept for?
func stateIsFor(state, kind, module string) bool {
	var st struct {
		Chain json.RawMessage `json:"chain"`
	}
	if json.Unmarshal([]byte(state), &st) != nil || len(st.Chain) == 0 {
		return false
	}
	return patchModule(st.Chain, kind) == module
}

func rackKindOf(k string) int32 {
	switch k {
	case "midi_fx":
		return rackdMIDI
	case "audio_fx":
		return rackdFX
	}
	return rackdInst
}

func dbToGain(db float64) float64 {
	if db <= -60 {
		return 0
	}
	if db > 12 {
		db = 12
	}
	return math.Pow(10, db/20)
}

// publish: the rack as the realtime half is to play it. Caller holds the lock.
func (r *rack) publishLocked() {
	r.gen++ // the page reads the whole rack again when this moves
	r.rt.editBegin()
	n := 0
	for _, c := range r.chains {
		if n >= rackMaxChains {
			break
		}
		var slots, kinds, byp []int32
		for _, rd := range c.Devices {
			if rd.d == nil {
				continue
			}
			slots = append(slots, int32(rd.d.s.Index))
			kinds = append(kinds, rackKindOf(rd.Kind))
			r.rt.setRest(rd.d.s.Index, rackRestFrames(rd.d.c.module))
			r.rt.tone(rd.d.s.Index, 0, 0) // (the slot may have been another device's)
			b := int32(0)
			if rd.Bypass {
				b = 1
			}
			byp = append(byp, b)
		}
		r.rt.editChain(n, slots, kinds, byp, c.Source, c.Channel, c.KeyLo, c.KeyHi, c.VelLo, c.VelHi,
			c.Transpose, dbToGain(c.GainDB), c.Pan, c.Mute, c.Solo)
		r.rt.editChainID(n, c.ID)
		c.rtIndex = n
		n++
	}
	var ms, mb []int32
	for _, rd := range r.master {
		if rd.d == nil {
			continue
		}
		ms = append(ms, int32(rd.d.s.Index))
		r.rt.setRest(rd.d.s.Index, rackRestFrames(rd.d.c.module))
		r.rt.tone(rd.d.s.Index, 0, 0) // (the slot may have been another device's)
		b := int32(0)
		if rd.Bypass {
			b = 1
		}
		mb = append(mb, b)
	}
	r.rt.editMaster(ms, mb, dbToGain(r.masterGain), r.limiter)
	r.rt.editCount(n)
	r.rt.commit()
}

// ---- on and off ---------------------------------------------------------

// start: the devices are made, the audio device opened, the MIDI listened to.
func (r *rack) start() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.startLocked()
}

func (r *rack) startLocked() error {
	if !rackHasAudio && !r.instance {
		return errNoRackAudioHere
	}
	r.err = ""
	r.resting = false
	r.rt.resting(false)
	for _, c := range r.chains {
		for _, rd := range c.Devices {
			if err := r.makeLocked(rd); err != nil {
				r.err = err.Error()
				log.Printf("rack: %s: %v", rd.Module, err)
			}
		}
	}
	for _, rd := range r.master {
		if err := r.makeLocked(rd); err != nil {
			r.err = err.Error()
		}
	}
	r.publishLocked()
	if r.instance { // (the host is its audio device and its MIDI: it plays as soon as the host renders it)
		r.on, r.started = true, time.Now()
		return nil
	}
	if err := midiStart(); err != nil {
		log.Printf("rack: MIDI: %v", err)
	}
	if err := audioStartWatched(r.device, r.frames); err != nil {
		// A device can be busy for a moment and free the next: the Pung that
		// was running a second ago is still letting go of it, the Mac is
		// waking, something else took it exclusively. The rack stays ON (the
		// player asked for it) and tries again by itself; the view says
		// Playing is false and shows this sentence meanwhile.
		r.err = err.Error()
		r.on, r.started = true, time.Now()
		r.keepTrying()
		return err
	}
	r.on, r.started = true, time.Now()
	id, name, rate, frames, lat := audioNow()
	log.Printf("rack: playing through %s (%d Hz, %d frames, %.1f ms), %d chains", name, rate, frames, lat, len(r.chains))
	r.device = id
	r.saveSoon()
	return nil
}

// keepTrying: while the rack is wanted and no device is open, ask again
// every second or so. It stops the moment it plays, or the moment the
// player switches the rack off. One of these runs at a time.
func (r *rack) keepTrying() {
	if r.trying {
		return
	}
	r.trying = true
	go func() {
		for i := 0; i < 600; i++ { // ten minutes, then it waits for a press
			time.Sleep(time.Second)
			r.mu.Lock()
			if !r.on || audioRunning() {
				r.trying = false
				r.mu.Unlock()
				return
			}
			err := audioStartWatched(r.device, r.frames)
			if err == nil {
				id, name, rate, frames, lat := audioNow()
				r.device, r.err = id, ""
				log.Printf("rack: playing through %s (%d Hz, %d frames, %.1f ms) after waiting %ds",
					name, rate, frames, lat, i+1)
				r.trying = false
				r.saveSoon()
				r.mu.Unlock()
				return
			}
			r.err = err.Error()
			r.mu.Unlock()
		}
		r.mu.Lock()
		r.trying = false
		r.mu.Unlock()
	}()
}

// stop: the audio device is given back; the devices stay as they are, so
// the rack comes back with every sound where it was.
func (r *rack) stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stopLocked()
}

func (r *rack) stopLocked() {
	if !r.on {
		return
	}
	if r.instance {
		r.on = false
		return
	}
	audioStop()
	midiStop()
	r.on = false
	r.resting = false
	r.rt.resting(false)
	r.writeLocked()
	log.Printf("rack: stopped")
}

// close: everything goes, the slots are given back (Pung is ending).
func (r *rack) close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stopLocked()
	for _, c := range r.chains {
		for _, rd := range c.Devices {
			r.dropLocked(rd)
		}
	}
	for _, rd := range r.master {
		r.dropLocked(rd)
	}
}

func (r *rack) makeLocked(rd *rackDevice) error {
	if rd.d != nil {
		return nil
	}
	d, err := r.h.prov.newRackDevice(rd.Module, rd.Kind)
	if err != nil {
		return err
	}
	rd.d = d
	back := rd.was
	rd.was = nil
	if back != nil && len(rd.State) == 0 {
		d.comesBack(back)
	}
	rd.Name = d.c.Class.Name
	if len(rd.State) > 0 {
		st, carried := string(rd.State), string(rd.Carried)
		rd.back, rd.carrying, rd.Carried = back, rd.Carried, nil
		rd.adopting.Store(d)
		go func() { // a state is a module load: never on the caller's way
			// adopt, not SetState: no host gave this state, so the values a
			// host would send a moment later are not held off and the states
			// kept for Live's devices are not looked in (devices.go, adopt)
			defer rd.adopting.CompareAndSwap(d, nil)
			if err := d.adopt(st, false); err != nil {
				log.Printf("rack: %s did not take its state: %v", rd.Module, err)
				return
			}
			if carried != "" {
				d.carry(carried)
			}
			if back != nil {
				d.comesBack(back)
			}
		}()
	}
	return nil
}

func (r *rack) dropLocked(rd *rackDevice) {
	if rd.d == nil {
		return
	}
	rd.keep()
	if rd.adopting.Swap(nil) != nil { // (it was not itself yet: what it was to be is what it is)
		rd.was, rd.Carried = rd.back, rd.carrying
	} else {
		rd.was = rd.d.goes()
	}
	rd.back, rd.carrying = nil, nil
	r.h.prov.dropRackDevice(rd.d)
	rd.d = nil
}

// ---- changing it --------------------------------------------------------

func (r *rack) addChain(module string) (*rackChain, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	was := r.shapeLocked()
	if len(r.chains) >= rackMaxChains {
		return nil, fmt.Errorf("a rack holds %d chains", rackMaxChains)
	}
	c := &rackChain{ID: r.take(), Source: -1, Channel: -1, KeyLo: 0, KeyHi: 127, VelLo: 1, VelHi: 127,
		GainDB: 0, Pan: 0}
	c.Name = fmt.Sprintf("Chain %d", len(r.chains)+1)
	if module != "" {
		rd := &rackDevice{ID: r.take(), Module: module, Kind: "instrument"}
		if r.on {
			if err := r.makeLocked(rd); err != nil {
				return nil, err
			}
		}
		rd.Name = r.nameOf(module, "instrument")
		c.Name = rd.Name
		c.Devices = append(c.Devices, rd)
	}
	r.chains = append(r.chains, c)
	r.publishLocked()
	r.saveSoon()
	r.did(was, "Add "+c.Name, "")
	return c, nil
}

// duplicateChain: a second of a chain, right after it: the same zone and strip, and each device as it sounds now (its
// state and sound kept first, then given to the copy), so the copy plays what the original plays
func (r *rack) duplicateChain(id int) (*rackChain, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	was := r.shapeLocked()
	if len(r.chains) >= rackMaxChains {
		return nil, fmt.Errorf("a rack holds %d chains", rackMaxChains)
	}
	at := -1
	for i, c := range r.chains {
		if c.ID == id {
			at = i
		}
	}
	if at < 0 {
		return nil, errors.New("no such chain")
	}
	o := r.chains[at]
	c := &rackChain{ID: r.take(), Name: copyName(o.Name, r.chains), Source: o.Source, Channel: o.Channel,
		KeyLo: o.KeyLo, KeyHi: o.KeyHi, VelLo: o.VelLo, VelHi: o.VelHi, Transpose: o.Transpose,
		GainDB: o.GainDB, Pan: o.Pan, Mute: o.Mute}
	for _, od := range o.Devices {
		od.keep()
		rd := &rackDevice{ID: r.take(), Module: od.Module, Kind: od.Kind, Name: od.Name, Bypass: od.Bypass,
			State: append(json.RawMessage(nil), od.State...), Sound: od.Sound,
			Carried: append(json.RawMessage(nil), od.Carried...)}
		if r.on {
			if err := r.makeLocked(rd); err != nil {
				for _, made := range c.Devices {
					r.dropLocked(made)
				}
				return nil, err
			}
		}
		c.Devices = append(c.Devices, rd)
	}
	r.chains = append(r.chains[:at+1], append([]*rackChain{c}, r.chains[at+1:]...)...)
	r.publishLocked()
	r.saveSoon()
	r.did(was, "Copy "+o.Name, "")
	return c, nil
}

// copyName: "Lead 2", or the next number free among the chains
func copyName(name string, chains []*rackChain) string {
	base := strings.TrimSpace(name)
	if i := strings.LastIndex(base, " "); i > 0 {
		if _, err := strconv.Atoi(base[i+1:]); err == nil {
			base = base[:i]
		}
	}
	taken := map[string]bool{}
	for _, c := range chains {
		taken[c.Name] = true
	}
	for n := 2; ; n++ {
		if s := fmt.Sprintf("%s %d", base, n); !taken[s] {
			return s
		}
	}
}

func (r *rack) take() int {
	id := r.nextID
	r.nextID++
	return id
}

func (r *rack) nameOf(module, kind string) string {
	if r.h.prov != nil {
		if sc := r.h.prov.classFor(module, kind); sc != nil {
			return sc.Class.Name
		}
	}
	return module
}

func (r *rack) chainByID(id int) *rackChain {
	for _, c := range r.chains {
		if c.ID == id {
			return c
		}
	}
	return nil
}

func (r *rack) removeChain(id int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	was := r.shapeLocked()
	for i, c := range r.chains {
		if c.ID != id {
			continue
		}
		for _, rd := range c.Devices {
			r.dropLocked(rd)
		}
		r.chains = append(r.chains[:i], r.chains[i+1:]...)
		r.publishLocked()
		r.saveSoon()
		r.did(was, "Remove "+c.Name, "")
		return nil
	}
	return errors.New("no such chain")
}

// addDevice: a module into a chain, in the place its kind belongs
// (MIDI effects before, the instrument, audio effects after). chain 0: the master.
func (r *rack) addDevice(chainID int, module, kind string) (*rackDevice, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	was := r.shapeLocked()
	rd := &rackDevice{ID: r.take(), Module: module, Kind: kind, Name: r.nameOf(module, kind)}
	if chainID == 0 {
		if kind != "audio_fx" {
			return nil, errors.New("the master takes audio effects")
		}
		if len(r.master) >= 8 {
			return nil, errors.New("the master holds eight")
		}
		if r.on {
			if err := r.makeLocked(rd); err != nil {
				return nil, err
			}
		}
		r.master = append(r.master, rd)
		r.publishLocked()
		r.saveSoon()
		r.did(was, "Add "+rd.Name, "")
		return rd, nil
	}
	c := r.chainByID(chainID)
	if c == nil {
		return nil, errors.New("no such chain")
	}
	nm, ninst, nfx := 0, 0, 0
	for _, x := range c.Devices {
		switch x.Kind {
		case "midi_fx":
			nm++
		case "instrument":
			ninst++
		default:
			nfx++
		}
	}
	switch kind {
	case "midi_fx":
		if nm >= 8 {
			return nil, errors.New("a chain holds eight MIDI effects")
		}
	case "instrument":
		if ninst >= 1 {
			return nil, errors.New("a chain holds one instrument")
		}
	case "audio_fx":
		if nfx >= 8 {
			return nil, errors.New("a chain holds eight audio effects")
		}
	default:
		return nil, errors.New("no such kind")
	}
	if r.on {
		if err := r.makeLocked(rd); err != nil {
			return nil, err
		}
	}
	c.Devices = append(c.Devices, rd)
	sortChain(c)
	if c.Name == "" || strings.HasPrefix(c.Name, "Chain ") {
		if kind == "instrument" {
			c.Name = rd.Name
		}
	}
	r.publishLocked()
	r.saveSoon()
	r.did(was, "Add "+rd.Name, "")
	return rd, nil
}

// sortChain: the order the signal travels, whatever order they were added in.
func sortChain(c *rackChain) {
	rank := map[string]int{"midi_fx": 0, "instrument": 1, "audio_fx": 2}
	sort.SliceStable(c.Devices, func(i, j int) bool {
		return rank[c.Devices[i].Kind] < rank[c.Devices[j].Kind]
	})
}

func (r *rack) deviceByID(id int) (*rackChain, *rackDevice, int) {
	for _, c := range r.chains {
		for i, rd := range c.Devices {
			if rd.ID == id {
				return c, rd, i
			}
		}
	}
	for i, rd := range r.master {
		if rd.ID == id {
			return nil, rd, i
		}
	}
	return nil, nil, -1
}

func (r *rack) removeDevice(id int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	was := r.shapeLocked()
	c, rd, i := r.deviceByID(id)
	if rd == nil {
		return errNoSuchDevice
	}
	r.dropLocked(rd)
	if c == nil {
		r.master = append(r.master[:i], r.master[i+1:]...)
	} else {
		c.Devices = append(c.Devices[:i], c.Devices[i+1:]...)
	}
	r.publishLocked()
	r.saveSoon()
	r.did(was, "Remove "+rd.Name, "")
	return nil
}

// moveDevice: one place along its own kind's part of the chain.
func (r *rack) moveDevice(id, to int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	was := r.shapeLocked()
	c, rd, i := r.deviceByID(id)
	if rd == nil {
		return errNoSuchDevice
	}
	list := r.master
	if c != nil {
		list = c.Devices
	}
	if to < 0 || to >= len(list) {
		return errors.New("not a place in this chain")
	}
	if c != nil && list[to].Kind != rd.Kind {
		return errors.New("a device moves among its own kind")
	}
	list = append(list[:i], list[i+1:]...)
	rest := append([]*rackDevice{}, list[to:]...)
	list = append(append(list[:to], rd), rest...)
	if c != nil {
		c.Devices = list
	} else {
		r.master = list
	}
	r.publishLocked()
	r.saveSoon()
	r.did(was, "Move "+rd.Name, "")
	return nil
}

func (r *rack) setDevice(id int, bypass *bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	was := r.shapeLocked()
	_, rd, _ := r.deviceByID(id)
	if rd == nil {
		return errNoSuchDevice
	}
	if bypass != nil {
		rd.Bypass = *bypass
	}
	r.publishLocked()
	r.saveSoon()
	r.did(was, map[bool]string{true: "Switch off ", false: "Switch on "}[rd.Bypass]+rd.Name, "")
	return nil
}

// setChain: what the page changed of a chain. Only what is given is changed.
type rackChainSet struct {
	Name      *string  `json:"name"`
	Source    *int     `json:"source"`
	Channel   *int     `json:"channel"`
	KeyLo     *int     `json:"key_lo"`
	KeyHi     *int     `json:"key_hi"`
	VelLo     *int     `json:"vel_lo"`
	VelHi     *int     `json:"vel_hi"`
	Transpose *int     `json:"transpose"`
	GainDB    *float64 `json:"gain_db"`
	Pan       *float64 `json:"pan"`
	Mute      *bool    `json:"mute"`
	Solo      *bool    `json:"solo"`
	Limiter   *bool    `json:"limiter"` // the master's
	Drag      int      `json:"drag"`    // the hand's one move this is part of, a number of its own (0: not said): one step of undo, however long it rests
	To        *int     `json:"to"`      // its new place among the chains (0: the first), as a list is reordered by hand
}

func clampi(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (r *rack) setChain(id int, s rackChainSet) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	was := r.shapeLocked()
	if id == 0 { // the master
		if s.GainDB != nil {
			r.masterGain = math.Max(-60, math.Min(12, *s.GainDB))
		}
		if s.Limiter != nil {
			r.limiter = *s.Limiter
		}
		r.publishLocked()
		r.saveSoon()
		label, key := s.setLabel("the master")
		r.did(was, label, s.oneDrag(key))
		return nil
	}
	c := r.chainByID(id)
	if c == nil {
		return errors.New("no such chain")
	}
	label, key := s.setLabel(c.Name)
	if key != "" {
		key = s.oneDrag(fmt.Sprint(key, " ", id))
	}
	if s.Name != nil {
		n := strings.TrimSpace(*s.Name)
		if len([]rune(n)) > 40 {
			n = string([]rune(n)[:40])
		}
		if n != "" {
			c.Name = n
		}
	}
	if s.Source != nil {
		c.Source = clampi(*s.Source, -1, 63)
	}
	if s.Channel != nil {
		c.Channel = clampi(*s.Channel, -1, 15)
	}
	if s.KeyLo != nil {
		c.KeyLo = clampi(*s.KeyLo, 0, 127)
	}
	if s.KeyHi != nil {
		c.KeyHi = clampi(*s.KeyHi, 0, 127)
	}
	if c.KeyHi < c.KeyLo {
		c.KeyLo, c.KeyHi = c.KeyHi, c.KeyLo
	}
	if s.VelLo != nil {
		c.VelLo = clampi(*s.VelLo, 1, 127)
	}
	if s.VelHi != nil {
		c.VelHi = clampi(*s.VelHi, 1, 127)
	}
	if c.VelHi < c.VelLo {
		c.VelLo, c.VelHi = c.VelHi, c.VelLo
	}
	if s.Transpose != nil {
		c.Transpose = clampi(*s.Transpose, -48, 48)
	}
	if s.GainDB != nil {
		c.GainDB = math.Max(-60, math.Min(12, *s.GainDB))
	}
	if s.Pan != nil {
		c.Pan = math.Max(-1, math.Min(1, *s.Pan))
	}
	if s.Mute != nil {
		c.Mute = *s.Mute
	}
	if s.Solo != nil {
		c.Solo = *s.Solo
	}
	if s.To != nil {
		to := clampi(*s.To, 0, len(r.chains)-1)
		for i, x := range r.chains {
			if x == c && i != to {
				r.chains = append(r.chains[:i], r.chains[i+1:]...)
				r.chains = append(r.chains[:to], append([]*rackChain{c}, r.chains[to:]...)...)
				break
			}
		}
	}
	r.publishLocked()
	r.saveSoon()
	r.did(was, label, key)
	return nil
}

// setAudio: another audio device, or another block size. It is opened at
// once, so the player hears what they chose.
func (r *rack) setAudio(id uint32, frames int) error {
	if r.instance {
		return errors.New("this rack plays through its host")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	was := r.on
	if was {
		audioStop()
		r.on = false
	}
	r.device, r.frames = id, frames
	r.resting = false
	r.rt.resting(false)
	r.saveSoon()
	if !was {
		return nil
	}
	if err := audioStartWatched(r.device, r.frames); err != nil {
		r.err = err.Error()
		return err
	}
	r.on, r.err = true, ""
	id, _, _, _, _ = audioNow()
	r.device = id
	return nil
}

func (r *rack) setTempo(bpm float64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if bpm < 20 || bpm > 400 {
		return
	}
	was := r.shapeLocked()
	r.tempo = bpm
	setTempo(bpm)
	r.saveSoon()
	r.did(was, "Tempo", "tempo")
}

// note: a key played on Pung's own keyboard or by the page.
// note: a key of Pung's own keyboard. chain 0: every chain that wants it (its
// zones still hold); a chain's id: that chain alone, whatever it listens to.
func (r *rack) note(note, vel, chain int) {
	if note < 0 || note > 127 {
		return
	}
	r.wake("Pung's keyboard")
	to := r.rtIndexOf(chain)
	if vel > 0 {
		r.message([]byte{0x90, byte(note), byte(clampi(vel, 1, 127))}, to)
		return
	}
	r.message([]byte{0x80, byte(note), 0}, to)
}

// message: a MIDI message of the rack's own (its keyboard's wheel, its pedal).
func (r *rack) message(msg []byte, to int) {
	r.wake("Pung's keyboard")
	if to >= 0 {
		r.rt.midiTo(-1, msg, to)
		return
	}
	midiInject(msg)
}

// rtIndexOf: a chain's place in the plan, or -1 for "all of them".
func (r *rack) rtIndexOf(id int) int {
	if id <= 0 {
		return -1
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.chains {
		if c.ID == id {
			return c.rtIndex
		}
	}
	return -1
}

// ---- what the page reads ------------------------------------------------

type rackView struct {
	Undo     string `json:"undo"` // what a step back would take back, and forward ("": none)
	Redo     string `json:"redo"`
	OK       bool   `json:"ok"`
	Possible bool   `json:"possible"` // this deployment can play a rack at all
	On       bool   `json:"on"`       // the player's word: the rack is wanted
	// Playing: the audio device is really open. On without Playing is a rack
	// waiting for a device somebody else has for the moment - it says so and
	// keeps trying, rather than looking on and making no sound (2026-11-30:
	// the owner saw exactly that, with "on" and an error side by side).
	Playing bool            `json:"playing"`
	Resting bool            `json:"resting"` // the audio device given back until the next note (restTick)
	Error   string          `json:"error,omitempty"`
	Name    string          `json:"name,omitempty"`
	Audio   rackAudioView   `json:"audio"`
	MIDI    []midiSrc       `json:"midi"`
	Tempo   float64         `json:"tempo"`
	Chains  []rackChainView `json:"chains"`
	Master  rackChainView   `json:"master"`
	Load    rackLoadView    `json:"load"`
	Rec     recView         `json:"rec"`
}

type rackAudioView struct {
	Devices   []audioDev `json:"devices"`
	ID        uint32     `json:"id"`
	Name      string     `json:"name"`
	Rate      int        `json:"rate"`
	Frames    int        `json:"frames"`
	LatencyMs float64    `json:"latency_ms"`
	Stuck     uint32     `json:"stuck,omitempty"` // a device whose driver did not answer
}

type rackDeviceView struct {
	ID     int    `json:"id"`
	N      int    `json:"n"` // the device number the rest of Pung's API knows it by (-1: not made)
	Module string `json:"module"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Bypass bool   `json:"bypass"`
	Sound  string `json:"sound,omitempty"`
}

type rackChainView struct {
	ID        int              `json:"id"`
	Name      string           `json:"name"`
	Devices   []rackDeviceView `json:"devices"`
	Source    int              `json:"source"`
	Channel   int              `json:"channel"`
	KeyLo     int              `json:"key_lo"`
	KeyHi     int              `json:"key_hi"`
	VelLo     int              `json:"vel_lo"`
	VelHi     int              `json:"vel_hi"`
	Transpose int              `json:"transpose"`
	GainDB    float64          `json:"gain_db"`
	Pan       float64          `json:"pan"`
	Mute      bool             `json:"mute"`
	Solo      bool             `json:"solo"`
	Meter     float64          `json:"meter"`
	Notes     int              `json:"notes"`
	Limiter   bool             `json:"limiter,omitempty"`
}

type rackLoadView struct {
	Share   float64 `json:"share"` // of a block's time
	WorstUs int64   `json:"worst_us"`
	Blocks  uint64  `json:"blocks"`
	Late    uint64  `json:"late"`
	Skipped uint64  `json:"skipped"`
	Over    uint64  `json:"over"` // blocks that took longer than they last (a gap), since the start
	Top     float64 `json:"top"`  // the largest share of its time one took
	Voices  int     `json:"voices"`
	Chains  int     `json:"chains"`
}

func (r *rack) view() rackView {
	r.mu.Lock()
	defer r.mu.Unlock()
	v := rackView{OK: true, Possible: rackHasAudio, On: r.on, Playing: audioRunning(), Resting: r.resting,
		Error: r.err, Name: r.name, Tempo: r.tempo}
	v.Undo, v.Redo = r.histLocked()
	id, name, rate, frames, lat := audioNow()
	v.Audio = rackAudioView{Devices: audioDevices(), ID: id, Name: name, Rate: rate, Frames: frames,
		LatencyMs: lat, Stuck: audioStuck.Load()}
	if !r.on {
		v.Audio.ID = r.device
	}
	v.MIDI = midiSources()
	v.Chains = make([]rackChainView, 0, len(r.chains)) // an empty rack answers [], never null
	for _, c := range r.chains {
		v.Chains = append(v.Chains, r.chainView(c))
	}
	v.Master = rackChainView{ID: 0, Name: "Master", GainDB: r.masterGain, Limiter: r.limiter,
		Meter: r.rt.meter(-1), Devices: devViews(r.master)}
	v.Load = rackLoadView{Share: r.rt.load(), WorstUs: r.rt.worstUs(), Blocks: r.rt.blocks(), Late: r.rt.late(),
		Skipped: r.rt.skipped(), Over: r.rt.over(), Top: r.rt.top(), Voices: r.rt.voices(), Chains: len(r.chains)}
	v.Rec = r.recView()
	return v
}

func devViews(list []*rackDevice) []rackDeviceView {
	out := make([]rackDeviceView, 0, len(list))
	for _, rd := range list {
		n := -1
		if rd.d != nil {
			n = rd.d.s.Index
		}
		sound := rd.Sound
		if rd.d != nil {
			rd.d.snd.mu.Lock()
			if c := rd.d.snd.current; c != nil {
				sound = c.Name
			}
			rd.d.snd.mu.Unlock()
		}
		out = append(out, rackDeviceView{ID: rd.ID, N: n, Module: rd.Module, Kind: rd.Kind,
			Name: rd.Name, Bypass: rd.Bypass, Sound: sound})
	}
	return out
}

func (r *rack) chainView(c *rackChain) rackChainView {
	return rackChainView{ID: c.ID, Name: c.Name, Devices: devViews(c.Devices), Source: c.Source,
		Channel: c.Channel, KeyLo: c.KeyLo, KeyHi: c.KeyHi, VelLo: c.VelLo, VelHi: c.VelHi,
		Transpose: c.Transpose, GainDB: c.GainDB, Pan: c.Pan, Mute: c.Mute, Solo: c.Solo,
		Meter: r.rt.meter(c.rtIndex), Notes: r.rt.notes(c.rtIndex)}
}

// ---- a driver that does not come back -----------------------------------
//
// Opening an audio device is someone else's code on this machine, and it may
// never come back: macOS asks for the microphone before it opens a device
// that also records, and a Pung started by its launch agent has nowhere to
// show that question, so the open waits inside coreaudiod (BlackHole 2ch,
// this Mac, 2026-11-29: stuck an hour, then 0.1 s once the question was
// answered). A driver of its own can hang the same way. So the open happens
// under a watch: after five seconds the rack says what to look for and goes
// on, the attempt is given up on (rackaudio_darwin.c: it drops its own unit
// if it ever returns), and nothing else of Pung waits on it.

var audioOpening atomic.Bool
var audioStuck atomic.Uint32 // the last device whose driver did not answer: the page says so

func audioStartWatched(id uint32, frames int) error {
	if !audioOpening.CompareAndSwap(false, true) {
		return fmt.Errorf("an audio device is still being opened")
	}
	done := make(chan error, 1)
	go func() {
		err := audioStart(id, frames)
		audioOpening.Store(false)
		done <- err
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		audioOpening.Store(false) // the next choice may be made at once
		audioAbandon()            // the next start is clean; that thread is left where it is
		log.Printf("rack: the audio driver for device %d did not answer in 5 s; left it", id)
		audioStuck.Store(id)
		if runtime.GOOS == "windows" {
			return fmt.Errorf("that audio device did not answer: its driver may be busy. Choose another device, or try again")
		}
		return fmt.Errorf("that audio device did not answer. A device that also records needs your word on the microphone first: look for that question, or choose another device")
	}
}

// ---- what moves ---------------------------------------------------------
//
// The page draws a meter, a lit key and the load from this; everything else
// it reads once and when it changes. So nothing moves unless something
// sounds (UX-GUIDELINES.md), and a page at rest asks for 300 bytes.

// playedKey: a key struck into the rack, whatever the zones, with its number (rising): the page or the iPad sets a chain's
// zone by asking for keys struck after the last number it saw
type playedKey struct {
	N   uint64 `json:"n"`
	Key int    `json:"key"`
}

type movingChain struct {
	ID    int     `json:"id"`
	Meter float64 `json:"meter"`
	Notes int     `json:"notes"`
	Held  []int   `json:"held,omitempty"`
}

type movingView struct {
	OK       bool          `json:"ok"`
	Possible bool          `json:"possible"`
	On       bool          `json:"on"`
	Gen      uint64        `json:"gen"` // the shape of the rack: a change means read it again
	Chains   []movingChain `json:"chains"`
	Master   float64       `json:"master"`
	Load     rackLoadView  `json:"load"`
	Rec      recView       `json:"rec"`
	MIDI     uint64        `json:"midi"`             // messages seen, so the page can light its lamp
	Played   []playedKey   `json:"played,omitempty"` // the last keys struck, whatever the zones (a zone set by playing)
	Err      string        `json:"error,omitempty"`
}

func (r *rack) moving() movingView {
	r.mu.Lock()
	defer r.mu.Unlock()
	v := movingView{OK: true, Possible: rackHasAudio, On: r.on, Gen: r.gen, Err: r.err,
		Master: r.rt.meter(-1), MIDI: midiSeen()}
	for _, c := range r.chains {
		v.Chains = append(v.Chains, movingChain{ID: c.ID, Meter: r.rt.meter(c.rtIndex),
			Notes: r.rt.notes(c.rtIndex), Held: r.rt.held(c.rtIndex)})
	}
	v.Load = rackLoadView{Share: r.rt.load(), WorstUs: r.rt.worstUs(), Blocks: r.rt.blocks(), Late: r.rt.late(),
		Skipped: r.rt.skipped(), Over: r.rt.over(), Top: r.rt.top(), Voices: r.rt.voices(), Chains: len(r.chains)}
	v.Rec = r.recView()
	v.Played = r.rt.played()
	return v
}
