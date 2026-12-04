//go:build windows

package main

// stop_windows.go: how a Pung on Windows is asked to stop. A signal cannot
// be sent to another process here (Go's Signal answers "not supported"), and
// a Pung started at sign-in has no console to send Ctrl+C to. So each Pung
// listens for a named event of its data folder's; setting it (askStop: the
// agent's remove, a watcher told to stop) ends the watcher and Pung as a
// SIGTERM does on a Push: the states filed, the modules unloaded, the port
// given up.

import (
	"crypto/sha256"
	"encoding/hex"
	"log"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	pCreateEventW = k32.NewProc("CreateEventW")
	pSetEvent     = k32.NewProc("SetEvent")
	pResetEvent   = k32.NewProc("ResetEvent")
)

// stopEventName: one per data folder (two Pungs of one player with folders of
// their own are two), in the session's own namespace
func stopEventName(data string) string {
	abs, err := filepath.Abs(data)
	if err != nil {
		abs = data
	}
	sum := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(abs))))
	return `Local\pung-stop-` + hex.EncodeToString(sum[:8])
}

func stopEvent(data string) syscall.Handle {
	name, err := syscall.UTF16PtrFromString(stopEventName(data))
	if err != nil {
		return 0
	}
	h, _, e := pCreateEventW.Call(0, 1, 0, uintptr(unsafe.Pointer(name))) // (manual reset: everybody waiting sees it)
	if h == 0 {
		log.Printf("stop: the event to be stopped by: %v", e)
	}
	return syscall.Handle(h)
}

// stopRequests: closed when this Pung is asked to stop. reset: this process
// starts the Pung of that folder (a watcher, or a Pung with none), so a
// request left from before is not one for it.
func stopRequests(data string, reset bool) <-chan struct{} {
	h := stopEvent(data)
	if h == 0 {
		return nil
	}
	if reset {
		pResetEvent.Call(uintptr(h)) //nolint:errcheck
	}
	c := make(chan struct{})
	go func() {
		if ev, _ := syscall.WaitForSingleObject(h, syscall.INFINITE); ev == syscall.WAIT_OBJECT_0 {
			close(c)
		}
	}()
	return c
}

func askStop(data string) {
	h := stopEvent(data)
	if h == 0 {
		return
	}
	pSetEvent.Call(uintptr(h)) //nolint:errcheck
	syscall.CloseHandle(h)     //nolint:errcheck // (the event lives while a Pung holds it)
}
