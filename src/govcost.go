package main

// govcost.go: what an emulator takes on THIS machine.
//
// A Push is one machine: what its emulators cost was measured once
// (limits.go) and the governor keeps room by those numbers. A computer is any
// computer: an M3 carries several of each, an Intel N95 is at its end with one
// OsTIrus (docs/PUNG-WINDOWS.md). So on a computer the governor looks at each
// emulator's own process while it runs and keeps the most one of its kind was
// seen to take, in percent of one core, and that is the room it asks for the
// next one (govRoom). "Seen to take" is the least of three readings in a row,
// two seconds each: one burst is not what it costs. An engine's start counts
// (it compiles its DSP's code and plays a chord nobody hears: on an M3 an
// OsTIrus starts at 1.4 cores and plays at 1.1), since an emulator that is
// never played rests before it was ever read otherwise, and would be known as
// costing nothing: the number errs toward room kept, and playing never lowers
// it.
//
// A machine's first emulator of a kind has no number yet. Until it has one
// (about ten seconds after its engine started), another emulator waits
// (findingOut): a Set that asks for three at once gets the second when the
// first has been read, not all three unmeasured.
//
// Kept in <data>/emulator-costs.json, so a machine learns once. The first
// emulators a machine ever starts are not refused for a number nobody has:
// they are how it is found out.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

const (
	govLearnEvery = 2 * time.Second
	// govLearnAfter: an engine's very first seconds are not read (its process loads, its firmware is read)
	govLearnAfter = 4 * time.Second
	// govLearnReadings: as many readings in a row must agree on a cost
	govLearnReadings = 3
	// govLearnIdle: with no emulator's process for this long, the watch ends
	govLearnIdle = 30 * time.Second
	govCostsFile = "emulator-costs.json"
)

// learned: the least of the last readings in a row raises what a kind is known
// to take (and nothing lowers it: a quiet minute is not a cheaper emulator).
func learned(known float64, readings []float64) float64 {
	if len(readings) == 0 {
		return known
	}
	seen := readings[0]
	for _, r := range readings[1:] {
		if r < seen {
			seen = r
		}
	}
	if seen > known {
		return seen
	}
	return known
}

// findingOut: the emulators that run here with no cost known yet (their
// engines' processes are there: one that waits, or has no firmware, runs none
// and holds nobody up). "": none.
func findingOut(costs map[string]float64, engines map[int]string) string {
	for _, m := range engines {
		if costs[m] <= 0 {
			if l := limitsOf(m); l != nil && l.Emulator {
				return m
			}
		}
	}
	return ""
}

func (g *governor) costsPath() string {
	if g == nil || g.h == nil || g.h.dataDir == "" {
		return ""
	}
	return filepath.Join(g.h.dataDir, govCostsFile)
}

// learnedCosts: what each emulator was seen to take here, by module (a copy).
func (g *governor) learnedCosts() map[string]float64 {
	if g == nil || !here.RoomLearned {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.costs == nil {
		g.costs = map[string]float64{}
		if p := g.costsPath(); p != "" {
			if raw, err := os.ReadFile(p); err == nil {
				var kept struct {
					Costs map[string]float64 `json:"costs"`
				}
				if json.Unmarshal(raw, &kept) == nil {
					for m, c := range kept.Costs {
						if c > 0 && c < 3200 {
							g.costs[m] = c
						}
					}
				}
			}
		}
	}
	out := make(map[string]float64, len(g.costs))
	for m, c := range g.costs {
		out[m] = c
	}
	return out
}

// learn: an emulator's device was made: its kind is watched while its process
// runs. One watch for all of them; it ends when no emulator runs.
func (g *governor) learn(module string) {
	if g == nil || !here.RoomLearned {
		return
	}
	if l := limitsOf(module); l == nil || !l.Emulator {
		return
	}
	g.learnedCosts() // (what was kept, before anything is added to it)
	g.mu.Lock()
	start := !g.learning
	g.learning = true
	g.mu.Unlock()
	if start {
		go g.watchCosts()
	}
}

func (g *governor) watchCosts() {
	type reading struct {
		born time.Time // when its process was first seen
		cpu  time.Duration
		pcts []float64 // its last readings, oldest first
	}
	last := map[int]reading{}
	at := time.Now()
	idle := time.Duration(0)
	dirty := false
	t := time.NewTicker(govLearnEvery)
	defer t.Stop()
	for range t.C {
		names := g.enginePIDs()
		now := time.Now()
		window := now.Sub(at)
		at = now
		next := map[int]reading{}
		for pid, m := range names {
			c, ok := procCPU(pid)
			if !ok {
				continue
			}
			r := reading{born: now, cpu: c}
			if was, had := last[pid]; had && c >= was.cpu && window > 0 {
				r.born = was.born
				// (an engine that has just started compiles its DSP's code and plays a chord nobody
				// hears: what it takes then is not what it costs to play)
				if now.Sub(r.born) >= govLearnAfter {
					r.pcts = append(append([]float64(nil), was.pcts...), pct(c-was.cpu, window))
					if len(r.pcts) > govLearnReadings {
						r.pcts = r.pcts[len(r.pcts)-govLearnReadings:]
					}
					if len(r.pcts) == govLearnReadings {
						g.mu.Lock()
						if n := learned(g.costs[m], r.pcts); n > g.costs[m]*1.05+1 {
							g.costs[m] = n
							dirty = true
						}
						g.mu.Unlock()
					}
				}
			}
			next[pid] = r
		}
		last = next
		if dirty && g.keepCosts() {
			dirty = false
		}
		if len(names) == 0 {
			if idle += govLearnEvery; idle >= govLearnIdle {
				g.mu.Lock()
				g.learning = false
				g.mu.Unlock()
				return
			}
		} else {
			idle = 0
		}
	}
}

// keepCosts: written beside Pung's other data, at most every ten seconds
// (false: not now; the watch comes back with it).
func (g *governor) keepCosts() bool {
	p := g.costsPath()
	if p == "" {
		return true
	}
	g.mu.Lock()
	if time.Since(g.costsAt) < 10*time.Second {
		g.mu.Unlock()
		return false
	}
	g.costsAt = time.Now()
	raw, _ := json.MarshalIndent(map[string]any{"costs": g.costs, "about": "what one of each emulator was seen to take on this machine, in percent of one core (govcost.go)"}, "", " ")
	g.mu.Unlock()
	tmp := p + ".new"
	if os.WriteFile(tmp, raw, 0o644) == nil {
		os.Rename(tmp, p) //nolint:errcheck
	}
	return true
}
