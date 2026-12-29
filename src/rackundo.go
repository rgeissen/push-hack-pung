package main

// rackundo.go: undo and redo for the Rack itself: chains and devices added, removed, moved and copied, a chain's zone and strip, a
// rack opened or emptied. (What is done to a device's sound is the device's own: undo.go.)
//
// Before a change the rack's shape is written down: its chains with their settings, and which devices stand in them. A step
// back puts that shape in place again. A device that still stands is not touched: it plays on, with every knob turned since.
// One that is gone kept what it held as it went (rackDevice.keep), and is made again from that, with the name of its sound and
// its own steps. One that was not there yet goes, and is kept the same way for the step forward.

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"
)

const rackStepsMost = 60

// rackShape: the rack without its sounds. The devices are the rack's own: one that went holds its state still
type rackShape struct {
	name       string
	chains     []rackChain
	master     []*rackDevice
	bypass     map[*rackDevice]bool
	masterGain float64
	limiter    bool
	tempo      float64
}

type rackStep struct {
	label string
	key   string // the same setting drawn on is one step ("gain 3"); "": never
	shape *rackShape
	made  time.Time // when it was done, or taken back
}

type rackHist struct{ undo, redo []*rackStep }

// rackWas: what a device that went was beside its state
type rackWas struct {
	snd        histSound
	undo, redo []*histStep
}

func (r *rack) shapeLocked() *rackShape {
	s := &rackShape{name: r.name, master: slices.Clone(r.master), bypass: map[*rackDevice]bool{}, masterGain: r.masterGain, limiter: r.limiter, tempo: r.tempo}
	for _, c := range r.chains {
		v := *c
		v.Devices = slices.Clone(c.Devices)
		s.chains = append(s.chains, v)
		for _, rd := range c.Devices {
			s.bypass[rd] = rd.Bypass
		}
	}
	for _, rd := range r.master {
		s.bypass[rd] = rd.Bypass
	}
	return s
}

func (a *rackShape) same(b *rackShape) bool {
	if a.name != b.name || a.masterGain != b.masterGain || a.limiter != b.limiter || a.tempo != b.tempo || !slices.Equal(a.master, b.master) || len(a.chains) != len(b.chains) || len(a.bypass) != len(b.bypass) {
		return false
	}
	for rd, on := range a.bypass {
		if w, ok := b.bypass[rd]; !ok || w != on {
			return false
		}
	}
	for i := range a.chains {
		x, y := a.chains[i], b.chains[i]
		if !slices.Equal(x.Devices, y.Devices) {
			return false
		}
		x.Devices, y.Devices, x.rtIndex, y.rtIndex = nil, nil, 0, 0
		p, _ := json.Marshal(x)
		q, _ := json.Marshal(y)
		if string(p) != string(q) {
			return false
		}
	}
	return true
}

// did: the rack was changed; was: its shape before. Caller holds the lock.
func (r *rack) did(was *rackShape, label, key string) {
	if was.same(r.shapeLocked()) {
		return
	}
	now := time.Now()
	if n := len(r.hist.undo); n > 0 && key != "" {
		if last := r.hist.undo[n-1]; last.key == key && (now.Sub(last.made) < histGesture || strings.Contains(key, dragMark)) {
			last.made = now // (the same hand, still drawing)
			r.hist.redo = nil
			return
		}
	}
	r.hist.undo, r.hist.redo = append(r.hist.undo, &rackStep{label: label, key: key, shape: was, made: now}), nil
	if n := len(r.hist.undo) - rackStepsMost; n > 0 {
		r.hist.undo = slices.Clone(r.hist.undo[n:])
	}
}

// step: one step back, or forward again ("": there is none)
func (r *rack) step(forward bool) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	from, to := &r.hist.undo, &r.hist.redo
	if forward {
		from, to = to, from
	}
	n := len(*from)
	if n == 0 {
		return ""
	}
	s := (*from)[n-1]
	*from = (*from)[:n-1]
	*to = append(*to, &rackStep{label: s.label, shape: r.shapeLocked(), made: time.Now()})
	r.shapeTo(s.shape)
	return s.label
}

// shapeTo: the rack as a shape says it. Caller holds the lock.
func (r *rack) shapeTo(s *rackShape) {
	stays := s.bypass
	each := func(do func(*rackDevice)) {
		for _, c := range r.chains {
			for _, rd := range c.Devices {
				do(rd)
			}
		}
		for _, rd := range r.master {
			do(rd)
		}
	}
	each(func(rd *rackDevice) {
		if _, ok := stays[rd]; !ok {
			r.dropLocked(rd)
		}
	})
	r.chains = nil
	for _, v := range s.chains {
		c := v
		c.Devices = slices.Clone(v.Devices)
		r.chains = append(r.chains, &c)
	}
	r.name, r.master, r.masterGain, r.limiter = s.name, slices.Clone(s.master), s.masterGain, s.limiter
	if r.tempo != s.tempo {
		r.tempo = s.tempo
		setTempo(s.tempo)
	}
	each(func(rd *rackDevice) {
		rd.Bypass = s.bypass[rd]
		if r.on && rd.d == nil {
			if err := r.makeLocked(rd); err != nil {
				r.err = err.Error()
				log.Printf("rack: %s did not come back: %v", rd.Module, err)
			}
		}
	})
	r.publishLocked()
	r.saveSoon()
}

// histLocked: what the arrows say
func (r *rack) histLocked() (undo, redo string) {
	if n := len(r.hist.undo); n > 0 {
		undo = r.hist.undo[n-1].label
	}
	if n := len(r.hist.redo); n > 0 {
		redo = r.hist.redo[n-1].label
	}
	return undo, redo
}

// stepLast: the last thing done in this rack, whatever it was: to the rack, or to one of its devices' sounds (forward: the last
// thing taken back). What a key means that names neither.
func (r *rack) stepLast(forward bool) string {
	r.mu.Lock()
	var at time.Time
	list := r.hist.undo
	if forward {
		list = r.hist.redo
	}
	if n := len(list); n > 0 {
		at = list[n-1].made
	}
	var dev *device
	for _, c := range append([]*rackChain{{Devices: r.master}}, r.chains...) {
		for _, rd := range c.Devices {
			if rd.d == nil {
				continue
			}
			if t := rd.d.hist.lastMade(forward); t.After(at) {
				at, dev = t, rd.d
			}
		}
	}
	r.mu.Unlock()
	if dev != nil {
		return dev.step(forward)
	}
	return r.step(forward)
}

// lastMade: when the step at hand was done (forward: taken back)
func (h *history) lastMade(forward bool) time.Time {
	h.mu.Lock()
	defer h.mu.Unlock()
	list := h.undo
	if forward {
		list = h.redo
	}
	if n := len(list); n > 0 {
		return list[n-1].made
	}
	return time.Time{}
}

// setLabel: what a chain's new settings are called, and the key under which drawing on is one step
// dragMark: a step made by one move of the hand, named by its number: whatever comes with the same one belongs to it
const dragMark = " drag "

func (s rackChainSet) oneDrag(key string) string {
	if key == "" || s.Drag == 0 {
		return key
	}
	return fmt.Sprint(key, dragMark, s.Drag)
}

func (s rackChainSet) setLabel(name string) (label, key string) {
	switch {
	case s.To != nil:
		return "Move " + name, ""
	case s.Name != nil:
		return "Rename " + name, ""
	case s.GainDB != nil:
		return "Level of " + name, "gain"
	case s.Pan != nil:
		return "Pan of " + name, "pan"
	case s.KeyLo != nil || s.KeyHi != nil:
		return "Keys of " + name, "keys"
	case s.VelLo != nil || s.VelHi != nil:
		return "Velocities of " + name, "vels"
	case s.Transpose != nil:
		return "Transpose " + name, "transpose"
	case s.Mute != nil:
		return map[bool]string{true: "Mute ", false: "Unmute "}[*s.Mute] + name, ""
	case s.Solo != nil:
		return map[bool]string{true: "Solo ", false: "Solo off "}[*s.Solo] + name, ""
	case s.Limiter != nil:
		return "Limiter", ""
	}
	return "Input of " + name, "input"
}

func (h *Host) rackUndoRoutes(mux *http.ServeMux, base string, rk func(*http.Request) *rack) {
	mux.HandleFunc("POST "+base+"/undo", func(w http.ResponseWriter, req *http.Request) {
		r := rk(req)
		if r == nil {
			fail(w, 404, "no rack here")
			return
		}
		var in struct {
			Redo bool `json:"redo"`
			Last bool `json:"last"` // the last thing done anywhere in the rack, a device's sound too
		}
		json.NewDecoder(io.LimitReader(req.Body, 1<<12)).Decode(&in) //nolint:errcheck // (no body: undo)
		took := ""
		if in.Last {
			took = r.stepLast(in.Redo)
		} else {
			took = r.step(in.Redo)
		}
		writeJSON(w, 200, map[string]any{"ok": true, "took": took, "rack": r.view()})
	})
}
