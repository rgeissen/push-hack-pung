package main

/*
#include "racktone.h"
*/
import "C"

import "unsafe"

// toneShape is racktone.h by itself, as the rack's blocks run it (rack_rt.c): for the tests.
type toneShape struct{ t *C.racktone }

func newTone() toneShape { return toneShape{new(C.racktone)} }

func (t toneShape) set(slide, press float64) {
	*(*float32)(unsafe.Pointer(&t.t.slide)) = float32(slide)
	*(*float32)(unsafe.Pointer(&t.t.press)) = float32(press)
}

func (t toneShape) run(x []float32) {
	C.racktone_run(t.t, (*C.float)(unsafe.Pointer(&x[0])), C.int(len(x)/2))
}
