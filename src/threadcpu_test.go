//go:build linux || windows || darwin

package main

import (
	"runtime"
	"testing"
	"time"
)

// A screen's draw is judged by the processor time its own thread used
// (override.go): a thread the system keeps waiting has used none. With the
// wall's clock (a Mac's until 0.10.1, a PC's until then too) a draw set aside
// for 40 ms beside Live counted 40 ms and the panel was switched off as too slow.
func TestThreadCPUIsTheThreadsOwn(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	c0 := threadCPU()
	time.Sleep(60 * time.Millisecond)
	if slept := threadCPU() - c0; slept > 15*time.Millisecond {
		t.Fatalf("60 ms asleep counted %v of the thread's own time: the wall's clock, not the thread's", slept)
	}
	c0 = threadCPU()
	x, until := 0, time.Now().Add(40*time.Millisecond)
	for time.Now().Before(until) {
		x++
	}
	if spun := threadCPU() - c0; spun < 10*time.Millisecond {
		t.Fatalf("40 ms of spinning counted only %v (%d turns): the thread's clock does not run", spun, x)
	}
}
