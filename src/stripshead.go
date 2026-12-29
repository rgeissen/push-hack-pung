package main

// stripshead.go: the head over an instrument's strips: Pung's mark, its dot moving with the sound, the sound's name, and the
// one control the instrument puts there (push.head in its screen file: a synth's one master control). The page draws it (web/strips.js);
// what moves in it comes over the page's own stream (stripstream.go) as "head", and only when it changed.

import (
	"encoding/json"
	"math"
	"strings"
	"time"
)

// stripsHead: what the page needs to know once
type stripsHead struct {
	Key  string  `json:"key"`
	Name string  `json:"name"`
	Min  float64 `json:"min"`
	Max  float64 `json:"max"`
	Unit string  `json:"unit,omitempty"`
}

// headOf: the head an instrument's screen file asks for; nil without one, or where its control is not a number
func headOf(set *overrideSet, cm *compMeta) *stripsHead {
	if set == nil || set.headKey == "" || cm == nil {
		return nil
	}
	m := cm.Params[set.headKey]
	if m == nil || m.ReadOnly || m.Max <= m.Min {
		return nil
	}
	return &stripsHead{Key: m.Key, Name: m.Name, Min: m.Min, Max: m.Max, Unit: m.Unit}
}

// headNow: what moves in it: the level (0..1, in steps no eye tells apart), the sound's name, the control's value
type headNow struct {
	L float64 `json:"l"`
	S string  `json:"s"`
	V string  `json:"v"`
	U string  `json:"u,omitempty"` // the step Undo would take, and Redo (undo.go)
	R string  `json:"r,omitempty"`
	H string  `json:"h,omitempty"` // the source in the hand (modhand.go), as JSON
}

const (
	headTick = 40 * time.Millisecond
	headSlow = 8 // ticks between two looks at the name and the value: a read is served beside the sound
)

// headLevel: the sound's level for the mark's dot, from the session that watches it for the strips' own pictures
func (h *Host) headLevel(s *Slot) float64 {
	ls := h.liveSessionIfAny(s)
	if !ls.watched() {
		return 0
	}
	ls.mu.Lock()
	defer ls.mu.Unlock()
	if !ls.out.Active {
		return 0
	}
	l, _ := ls.out.Info["level"].(float64)
	return math.Round(math.Max(0, math.Min(1, l))*32) / 32
}

// headRuns: the page's head, until the page or the device is gone
func (p *stripPage) headRuns(hd *stripsHead) {
	t := time.NewTicker(headTick)
	defer t.Stop()
	var was, now headNow
	card := ""
	for i := 0; ; i++ {
		if hd != nil && i%headSlow == 0 {
			if s, ok := p.d.s.Get("synth:preset_name"); ok {
				now.S = strings.TrimSpace(s)
			}
			if v, ok := p.d.s.Get("synth:" + hd.Key); ok {
				now.V = v
			}
		}
		now.L, now.H = p.h.headLevel(p.d.s), p.d.hand().said()
		hv := p.d.hist.view()
		now.U, now.R = hv.Undo, hv.Redo
		if k := p.moves.Load(); k != nil && *k != "" { // a control's card is open on the page
			if n := p.h.movesNow(p.d, *k); n != nil {
				if b, _ := json.Marshal(n); string(b) != card {
					card = string(b)
					p.out.say("moves", b)
				}
			}
		} else {
			card = ""
		}
		if i == 0 || now != was {
			was = now
			b, _ := json.Marshal(now)
			p.out.say("head", b)
		}
		select {
		case <-p.out.done:
			return
		case <-p.gone:
			return
		case <-t.C:
		}
	}
}
