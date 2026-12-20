package main

// rackparams.go: what a host can automate of a plugin instance's rack (an iPad's Pung Rack: the AUv3's parameter tree;
// docs/PUNG-IOS.md, "The design", 1). An address stands for good, so what a host recorded lands on the same thing when
// its project is opened again, on this iPad or another:
//
//	0              the master's volume
//	c*100 + 0      the volume of the chain at place c (1..rackParamChains)
//	c*100 + 1      its pan
//	c*100 + 2      its mute
//	c*100 + 10..17 its instrument's first eight controls: the first bank Live shows of the same instrument (its class's
//	               order), so a sound is automated alike in Live on a Push and in a host on an iPad
//
// A chain or a control that is not there is offered all the same, named for its place, and takes nothing; the host's
// list is the same length whatever the rack holds. Instrument controls are 0..1 (the instrument's own range, as Live
// has it), with the value as the instrument says it beside them.

import (
	"fmt"
	"math"
)

const (
	rackParamChains   = 16
	rackParamControls = 8
)

type rackParam struct {
	Addr  int     `json:"a"`
	Name  string  `json:"n"`
	Kind  string  `json:"k"` // db | pan | bool | norm
	Min   float64 `json:"min"`
	Max   float64 `json:"max"`
	Value float64 `json:"v"`
	Text  string  `json:"t,omitempty"` // the value as the instrument says it (norm)
}

// rackControls: the indexes of a device's first eight controls, in the order Live lists them (selectors, a switchable
// MIDI effect's and placeholders left out)
func rackControls(d *device) []int {
	order := d.c.order
	if len(order) == 0 {
		for i := range d.c.Params {
			order = append(order, i)
		}
	}
	var out []int
	for _, idx := range order {
		if idx < 0 || idx >= len(d.c.Params) || idx >= len(d.c.meta) || d.c.meta[idx] == nil {
			continue
		}
		if (idx < len(d.c.role) && d.c.role[idx] != "") || (idx < len(d.c.gateIdx) && d.c.gateIdx[idx] != 0) {
			continue
		}
		if out = append(out, idx); len(out) == rackParamControls {
			break
		}
	}
	return out
}

// instrumentOf: a chain's instrument (nil: none, or not made)
func instrumentOf(c *rackChain) *device {
	if c == nil {
		return nil
	}
	for _, rd := range c.Devices {
		if rd.Kind == "instrument" && rd.d != nil {
			return rd.d
		}
	}
	return nil
}

// params: every address, its name and its value now
func (r *rack) params() []rackParam {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []rackParam{{Addr: 0, Name: "Master Volume", Kind: "db", Min: -60, Max: 12, Value: r.masterGain}}
	for c := 1; c <= rackParamChains; c++ {
		var ch *rackChain
		if c-1 < len(r.chains) {
			ch = r.chains[c-1]
		}
		label := fmt.Sprintf("Chain %d", c)
		vol, pan, mute := 0.0, 0.0, 0.0
		if ch != nil {
			if ch.Name != "" {
				label = ch.Name
			}
			vol, pan = ch.GainDB, ch.Pan
			if ch.Mute {
				mute = 1
			}
		}
		out = append(out,
			rackParam{Addr: c * 100, Name: label + " Volume", Kind: "db", Min: -60, Max: 12, Value: vol},
			rackParam{Addr: c*100 + 1, Name: label + " Pan", Kind: "pan", Min: -1, Max: 1, Value: pan},
			rackParam{Addr: c*100 + 2, Name: label + " Mute", Kind: "bool", Min: 0, Max: 1, Value: mute})
		d := instrumentOf(ch)
		var idxs []int
		if d != nil {
			idxs = rackControls(d)
		}
		for k := 0; k < rackParamControls; k++ {
			p := rackParam{Addr: c*100 + 10 + k, Name: fmt.Sprintf("%s Control %d", label, k+1), Kind: "norm", Max: 1}
			if k < len(idxs) {
				idx := idxs[k]
				key := d.c.Params[idx].Key
				p.Name = label + " " + d.c.Params[idx].Name
				if m := d.metaOf(key, d.c.meta[idx]); m != nil {
					v, ok := d.s.Get(key)
					if ok {
						p.Value = m.toNormValue(v)
					}
					t, u := m.display(v, ok)
					p.Text = t + u
				}
			}
			out = append(out, p)
		}
	}
	return out
}

// setParam: a host's value for an address (out of reach, or for what is not there: nothing)
func (r *rack) setParam(addr int, v float64) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return
	}
	if addr == 0 {
		r.setChain(0, rackChainSet{GainDB: &v}) //nolint:errcheck
		return
	}
	c, k := addr/100, addr%100
	if c < 1 || c > rackParamChains {
		return
	}
	r.mu.Lock()
	var ch *rackChain
	if c-1 < len(r.chains) {
		ch = r.chains[c-1]
	}
	d := instrumentOf(ch)
	r.mu.Unlock()
	if ch == nil {
		return
	}
	switch {
	case k == 0:
		r.setChain(ch.ID, rackChainSet{GainDB: &v}) //nolint:errcheck
	case k == 1:
		p := math.Max(-1, math.Min(1, v))
		r.setChain(ch.ID, rackChainSet{Pan: &p}) //nolint:errcheck
	case k == 2:
		m := v >= 0.5
		r.setChain(ch.ID, rackChainSet{Mute: &m}) //nolint:errcheck
	case k >= 10 && k < 10+rackParamControls && d != nil:
		if idxs := rackControls(d); k-10 < len(idxs) {
			d.setNorm(idxs[k-10], math.Max(0, math.Min(1, v)))
		}
	}
}

// setNorm: a control set from 0..1 outside the device's audio loop (the slot's lock is taken here: applyParam is the
// same inside the loop, where it is held already)
func (d *device) setNorm(idx int, norm float64) {
	cm := d.c.meta[idx]
	if cm == nil {
		return
	}
	key := d.c.Params[idx].Key
	m := d.metaOf(key, cm)
	if m == nil {
		return // the sound has no such control now
	}
	cur, _ := d.s.Get(key)
	v := m.fromNormAs(norm, cur)
	if pm := d.s.pm.Load(); pm != nil && pm.conf.Load().routed(key) {
		v = pm.setRoot(key, v) // Pung modulates it: the knob is set, the modulation goes on around it
	}
	d.s.Set(key, v)
	if m.Selector {
		d.wantResync.Store(true)
	}
	d.followWrote(key)
	if w := d.win.Load(); w != nil {
		w.u.wake()
	}
}
