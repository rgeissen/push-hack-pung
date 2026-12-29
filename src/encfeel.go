package main

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// How a turned encoder feels (the owner, 2026-12-28). Three things, and only for a hand on an encoder: what a
// pointer drags in a window goes as before (byPointer).
//
//   - A frequency or a time is walked by ratio (byRatio): a step is as far to the ear at 40 Hz as at 4 kHz. Added
//     evenly, the first step of a cutoff from 20 Hz to 18 kHz went to 160 Hz, three octaves. A slow step is never
//     more than ratioStep: 128 steps for Bizar's Attack (1 ms to 50 s) were 9 % each, 700 ms a step at 8 s, and to
//     the hand that was an encoder that never slowed down (the owner, 2026-12-28).
//   - Acceleration, only where the player switched it on (settings.go, EncoderAcceleration; off by default, the owner, 2026-12-29). The
//     three below are all of it: without it every step counts once, however quick the turn.
//   - A list of more than listLong entries moves several at a time while a fast turn lasts; a slow one, a short
//     list and Shift go one entry at a time.
//   - A fast turn covers up to gainMax times as much. A slow one is what it was, and Shift is never faster.
//   - Every turn starts slow (the owner, the same evening, with his hand on it): letting go of the encoder, a
//     pause or turning back ends the turn, and the next one builds its speed up again (gainWait, gainBuilt).
//
// Only what a turn does to a value: no value, range, Set or automation is another for it.
//
// gainFrom and gainFull are a guess: how many steps a second a hand makes on a Push 3 has not been measured.
const (
	gainMax   = 4.0
	gainFrom  = 80.0  // steps a second: up to here a turn is a slow one
	gainFull  = 260.0 // from here on it is as fast as it gets
	ratioStep = 1.025 // the most a slow step by ratio changes a value

	gainWindow = 120 * time.Millisecond
	gainWait   = 150 * time.Millisecond // so long a new turn is a slow one, however quick
	gainBuilt  = 600 * time.Millisecond // so long after its start it may be as fast as it gets

	listLong    = 16
	listEvery   = 90 * time.Millisecond  // a list moves at most this often
	listSustain = 250 * time.Millisecond // a turn is fast this long before a list leaves out entries
)

// encHand: what one encoder's hand is doing.
type encHand struct {
	key   string
	dir   int
	at    []encTick // the turns of the last gainWindow
	began time.Time // when this turn began (zero: nothing is being turned)
	fast  time.Time // since when it has been fast (zero: it is not)
	left  float64   // what a whole number had no room for yet

	exact float64 // where the turn really is, where the module answers rounded
	has   bool
}

type encTick struct {
	at time.Time
	n  int
}

// letGo: the finger left the encoder, or came to it: the next turn is a new one. Where it stands is kept.
func (e *encHand) letGo() { e.at, e.fast, e.began = nil, time.Time{}, time.Time{} }

// turned: delta steps came at now for key: how much more they count (1 to gainMax).
func (e *encHand) turned(key string, delta int, now time.Time) float64 {
	if e.key != key || e.dir != sign(delta) {
		keep, exact, has := e.key == key, e.exact, e.has
		*e = encHand{key: key, dir: sign(delta)}
		if keep {
			e.exact, e.has = exact, has
		}
	}
	i := 0
	for i < len(e.at) && now.Sub(e.at[i].at) >= gainWindow {
		i++
	}
	if e.at = e.at[i:]; len(e.at) == 0 {
		e.letGo()
		e.began = now
	}
	e.at = append(e.at, encTick{now, max(delta, -delta)})
	n := 0
	for _, t := range e.at {
		n += t.n
	}
	rate := float64(n) / gainWindow.Seconds()
	f := math.Max(0, math.Min(1, (rate-gainFrom)/(gainFull-gainFrom)))
	f *= math.Max(0, math.Min(1, float64(now.Sub(e.began)-gainWait)/float64(gainBuilt-gainWait)))
	if f < 0.25 {
		e.fast = time.Time{}
	} else if e.fast.IsZero() {
		e.fast = now
	}
	return 1 + f*(gainMax-1)
}

// accelerates: the player wants a fast turn to cover more.
func (u *surface) accelerates() bool {
	return u.h != nil && u.h.settings != nil && u.h.settings.get().EncoderAcceleration
}

// entries: how many entries of a list of n one move takes at this gain.
func (e *encHand) entries(n int, gain float64, now time.Time) int {
	if n <= listLong || e.fast.IsZero() || now.Sub(e.fast) < listSustain {
		return 1
	}
	most := math.Max(3, math.Min(8, float64(n)/32+2))
	return int(math.Round(1 + (gain-1)/(gainMax-1)*(most-1)))
}

// from: the value to turn on from: what is read, or the exact one behind it where the module answers rounded.
// Without it a control that reads "0.01" never leaves it by steps smaller than 0.01.
func (e *encHand) from(v string) float64 {
	v = strings.TrimSpace(v)
	f, _ := strconv.ParseFloat(v, 64)
	last := 1.0
	if i := strings.IndexByte(v, '.'); i >= 0 {
		last = math.Pow(10, -float64(len(v)-i-1))
	}
	if e.has && math.Abs(e.exact-f) < last {
		return e.exact
	}
	e.left = 0
	return f
}

// whole: a number in whole steps.
func (m *paramMeta) whole() bool {
	return m.Type == "int" || (m.Step >= 1 && m.Step == math.Trunc(m.Step))
}

// byRatio: this control is walked by ratio: a frequency or a time from (nearly) nothing up, a hundredfold and
// more. foot is added under the ratio, so that a range from 0 has a first step.
func (m *paramMeta) byRatio() (foot float64, ok bool) {
	switch strings.ToLower(strings.TrimSpace(m.Unit)) {
	case "hz", "khz", "ms", "s", "sec":
	default:
		return 0, false
	}
	if m.ReadOnly || m.Type == "enum" || m.Type == "bool" || m.Type == "string" || m.Type == "file" ||
		m.Pos != nil || len(m.Labels) > 0 || m.Min < 0 || m.Max <= m.Min {
		return 0, false
	}
	if m.whole() && !m.fineApplies() {
		return 0, false // every value of it is a step away as it is
	}
	if m.Min > 0 {
		return 0, m.Max/m.Min >= 100
	}
	return m.Max / 300, true
}

// finestEnd: walked by ratio, so its small values are turned through one by one and have to be told apart.
func (m *paramMeta) finestEnd() bool {
	_, ok := m.byRatio()
	return ok
}

// ratioTo: f after d steps by ratio.
func (m *paramMeta) ratioTo(f, foot, d float64) float64 {
	per := math.Min(math.Log((m.Max+foot)/(m.Min+foot))/128, math.Log(ratioStep))
	return (f+foot)*math.Exp(per*d) - foot
}

// speeds: a fast turn covers more of this control: a range, not a count.
func (m *paramMeta) speeds() bool {
	if m.Type == "enum" || m.Type == "bool" || m.Stepper || m.Selector {
		return false
	}
	return !m.whole() || (m.Max-m.Min)/math.Max(1, m.Step) > 64
}

// turnBy: the value after delta steps of an encoder that count gain times. fine: Shift held.
func (m *paramMeta) turnBy(e *encHand, v string, delta int, gain float64, fine bool) (string, bool) {
	if m.ReadOnly || delta == 0 || m.Max <= m.Min {
		return v, false
	}
	if fine || !m.speeds() {
		gain = 1
	}
	foot, ratio := m.byRatio()
	d := float64(delta) * gain
	if m.whole() {
		st := math.Max(1, m.Step)
		f := math.Round(e.from(v))
		var by float64
		switch {
		case fine:
			by = d * st
		case ratio:
			by = m.ratioTo(f, foot, d) - f
			if math.Abs(by) < math.Abs(d)*st {
				by = d * st
			}
		default:
			by = d * st
			if rng := m.Max - m.Min; rng > 64 {
				by *= math.Max(1, math.Round(rng/128))
			}
		}
		by += e.left
		n := math.Trunc(by/st+math.Copysign(1e-9, by)) * st
		e.left = by - n
		nv := math.Max(m.Min, math.Min(m.Max, f+n))
		if nv != f+n {
			e.left = 0
		}
		e.exact, e.has = nv, true
		if nv == f {
			return v, false
		}
		if m.Type == "int" {
			return strconv.Itoa(int(math.Round(nv))), true
		}
		return strconv.FormatFloat(nv, 'f', 4, 64), true
	}
	if fine {
		d /= 10
	}
	f := e.from(v)
	nv := f + d*(m.Max-m.Min)/128
	if ratio {
		nv = m.ratioTo(f, foot, d)
	}
	nv = math.Max(m.Min, math.Min(m.Max, nv))
	e.exact, e.has = nv, true
	if nv == f {
		return v, false
	}
	places := 4
	for by := math.Abs(nv - f); places < 7 && by*math.Pow(10, float64(places)) < 10; places++ {
	}
	out := strconv.FormatFloat(nv, 'f', places, 64)
	return out, out != v
}
