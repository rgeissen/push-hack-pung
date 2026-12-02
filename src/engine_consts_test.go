//go:build cgo

package main

import "testing"

// The numbers engine_common.go states in Go are the C headers' (bridge.h,
// rack_rt.h): a build without cgo has no header to read them from, so the
// build with one holds them to it (engine_cconsts.go reads the headers).
func TestGoConstantsMirrorC(t *testing.T) {
	goSays := map[string]int{
		"SB_MAX_SLOTS": maxSlots, "SB_CALL_CREATE": callCreate, "SB_CALL_DESTROY": callDestroy,
		"SB_CALL_SET": callSet, "SB_CALL_GET": callGet, "SB_CALL_MIDI": callMidi, "SB_CALL_RENDER": callRender,
		"SB_CALL_WARM": callWarm, "RACK_MAX_CHAINS": rackMaxChains, "RACK_MAX_DEV": rackMaxDev,
		"RACK_MAX_FRAMES": rackMaxFrames, "RACKD_MIDI": rackdMIDI, "RACKD_INST": rackdInst, "RACKD_FX": rackdFX,
		"RACK_WATCH": rackWatch,
	}
	if len(goSays) != len(cHeaderConsts) {
		t.Fatalf("%d constants in Go, %d read from the headers", len(goSays), len(cHeaderConsts))
	}
	for name, c := range cHeaderConsts {
		if g, ok := goSays[name]; !ok || g != c {
			t.Errorf("%s: Go says %d, the header %d", name, g, c)
		}
	}
}
