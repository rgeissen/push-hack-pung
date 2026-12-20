//go:build ios

package main

// pungios.go: Pung as a library inside an iPad's process (docs/PUNG-IOS.md): the app and the Pung Rack's AUv3 extension
// link Pung (go build -buildmode=c-archive) and start it with PungRun, as a Mac's launch agent starts the program.
// The Rack is then played by the host through pung_host_render and pung_host_midi (rackaudio_host.c).

/*
#include <stdlib.h>
*/
import "C"

import (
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
		os.Args = append([]string{"pung"}, strings.Split(a, "\x1f")...)
		go main()
	})
}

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
