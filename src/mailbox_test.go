//go:build linux

package main

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// Every device renders on a thread of its own, and a host runs its tracks
// side by side. An effect's input for a block was written into the chain
// host's ONE mailbox and copied out of it again for the chain; between the
// two, another device wrote its own input there: an instrument's silence, or
// another effect's sound. On the owner's Push every track with an effect
// behind its instrument dropped out, and a delay on one track played what
// was on another (2026-12-07).
//
// Here an effect is given a steady tone while, on other threads, an
// instrument's slot and a second effect with a louder tone render as fast as
// they can: every block the effect puts out is its own tone, never a hole
// and never the other's. In a process of its own (the chain host is started
// once per process), against the chain host that is built.
func TestAnEffectHearsItsOwnInputWhateverElseRenders(t *testing.T) {
	dir := os.Getenv("PUNG_TEST_MODULES")
	if dir == "" {
		dir, _ = filepath.Abs(filepath.Join("..", "build", "modules"))
	}
	if child := os.Getenv("PUNG_MAILBOX_CHILD"); child != "" {
		mailboxChild(t, child)
		return
	}
	for _, f := range []string{"chain/dsp.so", "audio_fx/tapedelay"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Skipf("no chain host and built-in modules in %s (make modules)", dir)
		}
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestAnEffectHearsItsOwnInputWhateverElseRenders$", "-test.v")
	cmd.Env = append(os.Environ(), "PUNG_MAILBOX_CHILD="+dir)
	out, err := cmd.CombinedOutput()
	tail := out
	if len(tail) > 1500 {
		tail = tail[len(tail)-1500:]
	}
	if err != nil {
		t.Fatalf("%v\n%s", err, tail)
	}
	if strings.Contains(string(out), "--- SKIP") { // (the child's reason is the test's)
		t.Skipf("%s", tail)
	}
}

func mailboxChild(t *testing.T, dir string) {
	if err := engineInit(filepath.Join(dir, "chain")); err != nil {
		t.Fatalf("the chain host: %v", err)
	}
	const mine, synth, other = 0, 1, 2
	for _, s := range []int{mine, synth, other} {
		if err := cSlotCreate(s); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range []int{mine, other} {
		cSet(s, "fx1:module", "tapedelay")
		cSet(s, "fx1:mix", "0") // (the tone as it came in: what is looked at is the input's way, not the delay)
	}
	const frames = 128
	tone := func(amp float64, at *int) []float32 {
		b := make([]float32, frames*2)
		for i := 0; i < frames; i++ {
			v := float32(amp * math.Sin(2*math.Pi*1000*float64(*at)/44100))
			b[i*2], b[i*2+1] = v, v
			*at++
		}
		return b
	}
	peakOf := func(b []float32) float64 {
		m := 0.0
		for _, v := range b {
			if a := math.Abs(float64(v)); a > m {
				m = a
			}
		}
		return m
	}
	out, at := make([]float32, frames*2), 0
	// alone first: what this effect makes of its tone
	lo, hi := math.MaxFloat64, 0.0
	for i := 0; i < 600; i++ {
		cRender(mine, out, tone(0.4, &at))
		if p := peakOf(out); i >= 100 {
			lo, hi = math.Min(lo, p), math.Max(hi, p)
		}
	}
	if lo < 0.2 {
		t.Skipf("the effect does not pass its input through with mix 0 (a block's peak fell to %.3f): nothing to tell a hole by", lo)
	}
	// then with the others rendering beside it, as fast as they can
	var stop atomic.Bool
	var wg sync.WaitGroup
	beside := func(slot int, amp float64) {
		defer wg.Done()
		runtime.LockOSThread()
		o, n := make([]float32, frames*2), 0
		for !stop.Load() {
			if amp == 0 {
				cRender(slot, o, nil) // an instrument's slot: its input is silence
			} else {
				cRender(slot, o, tone(amp, &n))
			}
		}
	}
	wg.Add(2)
	go beside(synth, 0)
	go beside(other, 0.95)
	holes, foreign, worst := 0, 0, lo
	const blocks = 60000
	for i := 0; i < blocks; i++ {
		cRender(mine, out, tone(0.4, &at))
		p := peakOf(out)
		if p < lo*0.6 {
			holes++
			worst = math.Min(worst, p)
		}
		if p > hi*1.3 {
			foreign++
		}
	}
	stop.Store(true)
	wg.Wait()
	if holes > 0 || foreign > 0 {
		t.Fatalf("of %d blocks, %d were holes (a block's peak down to %.3f, alone never under %.3f) and %d held another device's sound (alone never over %.3f)",
			blocks, holes, worst, lo, foreign, hi)
	}
}
