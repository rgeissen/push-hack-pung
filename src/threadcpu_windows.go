package main

import (
	"sync"
	"time"
	"unsafe"
)

// threadCPU on Windows: the calling thread's own time on a processor, as on
// Linux (RUSAGE_THREAD), so a screen's draw is judged by what it used and not
// by how long the system kept it waiting. Until 0.10.1 this was the wall's
// clock here: on a 4-core PC with Live busy, Braids' panel "took" 21 to 29 ms
// against its 14 ms and was switched off, though it drew in a few.
//
// Windows counts a thread's time (GetThreadTimes) only in timer ticks, 15.6 ms
// apart: a draw of 3 ms reads 0 or 15.6. QueryThreadCycleTime counts the
// thread's cycles exactly, on the processor's constant-rate counter; the rate
// is measured once against the performance counter, on a thread that spins
// (being set aside only lowers a reading, so the highest of three is kept).
var (
	pQueryThreadCycleTime = k32.NewProc("QueryThreadCycleTime")
	pGetCurrentThread     = k32.NewProc("GetCurrentThread")
	cyclesPerNs           float64
	cyclesOnce            sync.Once
)

func threadCycles() (uint64, bool) {
	var c uint64
	h, _, _ := pGetCurrentThread.Call()
	r, _, _ := pQueryThreadCycleTime.Call(h, uintptr(unsafe.Pointer(&c)))
	return c, r != 0
}

func cycleRate() float64 {
	cyclesOnce.Do(func() {
		best := 0.0
		for i := 0; i < 3; i++ {
			c0, ok := threadCycles()
			if !ok {
				return
			}
			t0 := time.Now()
			for time.Since(t0) < 5*time.Millisecond {
			}
			c1, _ := threadCycles()
			if r := float64(c1-c0) / float64(time.Since(t0).Nanoseconds()); r > best {
				best = r
			}
		}
		cyclesPerNs = best
	})
	return cyclesPerNs
}

var threadCPUStart = time.Now()

// threadCPU: the calling thread's processor time so far (only differences
// mean anything; the caller holds its OS thread between two readings).
func threadCPU() time.Duration {
	if r := cycleRate(); r > 0 {
		if c, ok := threadCycles(); ok {
			return time.Duration(float64(c) / r)
		}
	}
	return time.Since(threadCPUStart) // (no cycle counter: the wall's clock, as before)
}
