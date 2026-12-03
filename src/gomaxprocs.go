package main

import (
	"os"
	"runtime"
	"runtime/debug"
)

// realtimeProcs: Go's processors (Ps) for a Pung whose realtime threads must
// never wait for one.
//
// Every Pung device in Live is served by its own thread at SCHED_FIFO 70
// (livedevice.Server.run). It sleeps in a futex between blocks and, woken,
// needs a P to run Go again. With GOMAXPROCS at the core count (4 on a
// Push) the Ps were often all held by Pung's ordinary goroutines (the
// view, the web page, the GC), on threads at nice 19, and with an emulator
// keeping cores busy those threads could not run to give one back: the
// device thread waited past its half block and Live played silence. 48
// dropped blocks in 50 s with OsTIrus playing beside Braids, 2 with
// GOMAXPROCS=32 and nothing else changed (measured 2026-11-20).
//
// Idle Ps cost a few kilobytes each and never spin. A GOMAXPROCS given in
// the environment still wins.
const realtimeProcs = 32

func setProcs() {
	if onMove {
		// a Pung that plays nothing needs no processors held for devices: two are plenty for the sync, and
		// fewer threads stand beside Move's own (25 at rest before, measured 2026-12-03)
		if os.Getenv("GOMAXPROCS") == "" {
			runtime.GOMAXPROCS(moveProcs)
		}
		return
	}
	if os.Getenv("GOMAXPROCS") == "" && runtime.GOMAXPROCS(0) < realtimeProcs {
		runtime.GOMAXPROCS(realtimeProcs)
	}
}

// realtimeGCPercent, realtimeMemLimit: how often Go collects garbage.
//
// A collection stops every goroutine for a moment, the devices' realtime
// threads too, and the stop waits for Pung's ordinary threads (nice 19) to
// reach it. Pung keeps about 9 MB live and allocates about 20 MB a second
// (the view, the web page), so at Go's default (GOGC 100: collect when the
// heap has doubled) it collected every 0.45 s, a stop of up to 1.1 ms each,
// and Live played silence for the blocks that missed their half block: about
// 3 late blocks a minute with OsTIrus. At 800 it collects every few minutes
// (one in 120 s) and the late blocks were gone with it (measured 2026-11-21).
// The limit lets Go collect sooner rather than grow past it; the Push has
// about 6 GB free. GOGC or GOMEMLIMIT in the environment still win.
const (
	realtimeGCPercent = 800
	realtimeMemLimit  = 1 << 30
)

func setGC() {
	if onMove {
		// the Push's settings let memory grow ninefold to spare its drawing the collector's pauses; a Pung
		// that draws nothing allocates little, so Go's own default and a soft ceiling keep it small (52 MB
		// at rest before, measured 2026-12-03)
		if os.Getenv("GOGC") == "" {
			debug.SetGCPercent(100)
		}
		if os.Getenv("GOMEMLIMIT") == "" {
			debug.SetMemoryLimit(moveMemLimit)
		}
		gcPercent = debug.SetGCPercent(-1)
		debug.SetGCPercent(gcPercent)
		return
	}
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(realtimeGCPercent)
	}
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(realtimeMemLimit)
	}
	gcPercent = debug.SetGCPercent(-1)
	debug.SetGCPercent(gcPercent)
}

// a Pung that plays nothing (a Move): its processors and its soft memory ceiling
const (
	moveProcs    = 2
	moveMemLimit = 32 << 20
)
