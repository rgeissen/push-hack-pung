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
