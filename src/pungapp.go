//go:build ios || apk

package main

// pungapp.go: Pung as a library inside an app's process: an Android app's (docs/PUNG-ANDROID.md; -buildmode=c-shared, called
// through JNI) and an iPad's (docs/PUNG-IOS.md), where the app and the Pung Rack's AUv3 extension
// link Pung (go build -buildmode=c-archive) and start it with PungRun, as a Mac's launch agent starts the program.
// The Rack is then played by the host through pung_host_render and pung_host_midi (rackaudio_host.c).

/*
#include <stdlib.h>
*/
import "C"

import (
	"encoding/json"
	"log"
	"os"
	"strings"
	"sync"
	"unsafe"
)

var runOnce sync.Once

// PungRun starts Pung once in this process with the arguments a command line would give it, separated by the unit
// separator (0x1f): "-config\x1f<hack.json>\x1f-data\x1f<dir>\x1f-modules\x1f<dir>". It returns at once; Pung runs on
// its own goroutines for as long as the process lives.
//
//export PungRun
func PungRun(args *C.char) {
	a := C.GoString(args)
	runOnce.Do(func() {
		beforeMain()
		os.Args = append([]string{"pung"}, strings.Split(a, "\x1f")...)
		go main()
	})
}

// beforeMain: what an app has to settle before Pung reads anything (place_apk.go)
var beforeMain = func() {}

// PungServeStart: a request from one of this process's web views (pung://, ios/shared/PungScheme.swift), answered by
// Pung's own handlers with no socket (inproc.go). target is the path with its query; body may be NULL. Returns the
// request's number, 0 while Pung is not up yet.
//
//export PungServeStart
func PungServeStart(method, target *C.char, body unsafe.Pointer, n C.int) C.int {
	var b []byte
	if body != nil && n > 0 {
		b = C.GoBytes(body, n)
	}
	return C.int(inProcStart(C.GoString(method), C.GoString(target), b))
}

// PungServeHead: waits for the answer's status; *ctype is its Content-Type (malloc'd, the caller frees it). 0 for a request that is not known.
//
//export PungServeHead
func PungServeHead(id C.int, ctype **C.char) C.int {
	code, h := inProcHead(int(id))
	if ctype != nil {
		*ctype = C.CString(h.Get("Content-Type"))
	}
	return C.int(code)
}

// PungServeRead: the next part of the answer into buf (at most size bytes), waiting for it; 0 once the answer is whole.
// A part larger than buf is handed over in pieces.
//
//export PungServeRead
func PungServeRead(id C.int, buf unsafe.Pointer, size C.int) C.int {
	serveLeft.Lock()
	rest := serveLeft.m[int(id)]
	serveLeft.Unlock()
	if len(rest) == 0 {
		c, ok := inProcRead(int(id))
		if !ok {
			return 0
		}
		rest = c
	}
	k := copy(unsafe.Slice((*byte)(buf), int(size)), rest)
	serveLeft.Lock()
	if k < len(rest) && inProcGet(int(id)) != nil { // (not for one the page ended meanwhile)
		serveLeft.m[int(id)] = rest[k:]
	} else {
		delete(serveLeft.m, int(id))
	}
	serveLeft.Unlock()
	return C.int(k)
}

// PungServeEnd: the web view is done with the request (read to its end, or the page stopped it)
//
//export PungServeEnd
func PungServeEnd(id C.int) {
	serveLeft.Lock()
	delete(serveLeft.m, int(id))
	serveLeft.Unlock()
	inProcEnd(int(id))
}

var serveLeft = struct {
	sync.Mutex
	m map[int][]byte
}{m: map[int][]byte{}}

// PungRackOpen: a rack of its own for a new Audio Unit instance (racks.go), one chain ready for an instrument. Its
// number, 0 while Pung is not up yet (the instance asks again).
//
//export PungRackOpen
func PungRackOpen() C.int {
	h := hostUp.Load()
	if h == nil {
		return 0
	}
	id, _ := h.newInstanceRack()
	return C.int(id)
}

// PungRackRT: the rack's realtime half, for the instance's render block (ios/rack-au/RackRender.m); NULL for none.
// Valid until PungRackClose, and the render block lets go of it before that (deallocateRenderResources, deinit).
//
//export PungRackRT
func PungRackRT(id C.int) unsafe.Pointer {
	h := hostUp.Load()
	if h == nil {
		return nil
	}
	r := h.instanceRack(int(id))
	if r == nil {
		return nil
	}
	return r.rt.ptr()
}

// PungRackClose: the instance went; its devices go, its realtime half a moment later (racks.go)
//
//export PungRackClose
func PungRackClose(id C.int) {
	if h := hostUp.Load(); h != nil {
		h.freeInstanceRack(int(id))
	}
}

// PungRackState: the rack as the stack it is, for the host's project (the Audio Unit's fullState): its length, the
// bytes in *out (malloc'd, the caller frees them); -1 for no such rack.
//
//export PungRackState
func PungRackState(id C.int, out *unsafe.Pointer) C.int {
	h := hostUp.Load()
	if h == nil {
		return -1
	}
	b, err := h.rackState(int(id))
	if err != nil {
		return -1
	}
	*out = C.CBytes(b)
	return C.int(len(b))
}

// PungRackSetState: the rack a host's project kept, given back to the instance (it waits while the instruments are
// made). 0 when taken, -1 when not.
//
//export PungRackSetState
func PungRackSetState(id C.int, b unsafe.Pointer, n C.int) C.int {
	h := hostUp.Load()
	if h == nil || b == nil || n <= 0 {
		return -1
	}
	if err := h.setRackState(int(id), C.GoBytes(b, n)); err != nil {
		log.Printf("rack %d: the host's state was not taken: %v", id, err)
		return -1
	}
	return 0
}

// PungRackParams: what the host can automate of the rack, with each value now (rackparams.go), as JSON: its length,
// the bytes in *out (malloc'd, the caller frees them); -1 for no such rack.
//
//export PungRackParams
func PungRackParams(id C.int, out *unsafe.Pointer) C.int {
	h := hostUp.Load()
	if h == nil {
		return -1
	}
	r := h.instanceRack(int(id))
	if r == nil {
		return -1
	}
	b, _ := json.Marshal(r.params())
	*out = C.CBytes(b)
	return C.int(len(b))
}

// PungRackSetParam: the host's value for an address (rackparams.go)
//
//export PungRackSetParam
func PungRackSetParam(id, addr C.int, v C.double) {
	if h := hostUp.Load(); h != nil {
		if r := h.instanceRack(int(id)); r != nil {
			r.setParam(int(addr), float64(v))
		}
	}
}
