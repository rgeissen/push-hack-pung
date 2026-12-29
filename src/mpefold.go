package main

/*
#include "mpefold.h"
*/
import "C"

import "unsafe"

// midiFold: a host's channels made one for a module that listens on one
// (mpefold.h has the rule). The realtime loop uses the C as it is (rtloop.c);
// this is the same for the blocks Go serves (PUNG_GO_LOOP) and for the tests.
type midiFold struct{ f C.mpefold }

func newMidiFold() *midiFold {
	m := &midiFold{}
	C.mpefold_init(&m.f)
	return m
}

func (m *midiFold) say(msg []byte, to int) [][]byte {
	var in [3]byte
	copy(in[:], msg)
	var out [C.MPEFOLD_OUT][3]byte
	n := int(C.mpefold_msg(&m.f, (*C.uint8_t)(unsafe.Pointer(&in[0])), C.int(to), (*[3]C.uint8_t)(unsafe.Pointer(&out[0]))))
	res := make([][]byte, 0, n)
	for i := range n {
		l := 3
		if st := out[i][0] & 0xF0; st == 0xC0 || st == 0xD0 {
			l = 2
		}
		res = append(res, append([]byte(nil), out[i][:l]...))
	}
	return res
}
