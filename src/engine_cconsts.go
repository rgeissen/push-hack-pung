package main

// engine_cconsts.go: the C headers' numbers, read through cgo, so that
// TestGoConstantsMirrorC can hold engine_common.go's Go copies to them (a
// test file cannot import "C" itself). Not in a build without cgo, which has
// only the Go copies and is why they exist.

/*
#cgo CFLAGS: -I${SRCDIR}
#include "bridge.h"
#include "rack_rt.h"
*/
import "C"

var cHeaderConsts = map[string]int{
	"SB_MAX_SLOTS":    int(C.SB_MAX_SLOTS),
	"SB_CALL_CREATE":  int(C.SB_CALL_CREATE),
	"SB_CALL_DESTROY": int(C.SB_CALL_DESTROY),
	"SB_CALL_SET":     int(C.SB_CALL_SET),
	"SB_CALL_GET":     int(C.SB_CALL_GET),
	"SB_CALL_MIDI":    int(C.SB_CALL_MIDI),
	"SB_CALL_RENDER":  int(C.SB_CALL_RENDER),
	"SB_CALL_WARM":    int(C.SB_CALL_WARM),
	"RACK_MAX_CHAINS": int(C.RACK_MAX_CHAINS),
	"RACK_MAX_DEV":    int(C.RACK_MAX_DEV),
	"RACK_MAX_FRAMES": int(C.RACK_MAX_FRAMES),
	"RACKD_MIDI":      int(C.RACKD_MIDI),
	"RACKD_INST":      int(C.RACKD_INST),
	"RACKD_FX":        int(C.RACKD_FX),
	"RACK_WATCH":      int(C.RACK_WATCH),
}
