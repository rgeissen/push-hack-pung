//go:build cgo

package main

// peerleans.go: an instrument is asked which files a preset names: its library's own function, pung_file_leans(file, out,
// n), one path a line, every place it would look at, there or not (peerplaces.go). No instance is made for it.

/*
#include <stdlib.h>
#include <string.h>
#ifdef _WIN32
#include "winport.h"
#else
#include <dlfcn.h>
#endif
typedef int (*pung_leans_fn)(const char *file, char *out, int n);
// an instrument's library, asked which files a preset names. It stays loaded.
static void *pung_leans_open(const char *so) {
	void *l = dlopen(so, RTLD_NOW | RTLD_LOCAL);
	return l ? dlsym(l, "pung_file_leans") : NULL;
}
static int pung_leans_ask(void *f, const char *file, char *out, int n) { return ((pung_leans_fn)f)(file, out, n); }
*/
import "C"

import (
	"os"
	"strings"
	"sync"
	"unsafe"
)

var (
	leanMu   sync.Mutex
	leanLibs = map[string]unsafe.Pointer{}
)

func askLeans(lib, file string) ([]string, bool) {
	leanMu.Lock()
	defer leanMu.Unlock()
	f, ok := leanLibs[lib]
	if !ok {
		if fi, err := os.Stat(lib); err == nil && fi.Mode().IsRegular() {
			c := C.CString(lib)
			f = C.pung_leans_open(c)
			C.free(unsafe.Pointer(c))
		}
		leanLibs[lib] = f
	}
	if f == nil {
		return nil, false
	}
	const most = 256 << 10
	buf := (*C.char)(C.malloc(most))
	defer C.free(unsafe.Pointer(buf))
	c := C.CString(file)
	defer C.free(unsafe.Pointer(c))
	n := int(C.pung_leans_ask(f, c, buf, most))
	if n <= 0 || n >= most {
		return nil, true
	}
	return strings.Split(strings.TrimRight(C.GoStringN(buf, C.int(n)), "\n"), "\n"), true
}
