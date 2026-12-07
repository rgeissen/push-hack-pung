package main

import (
	"os"
	"strconv"
	"syscall"
	"time"
	"unsafe"
)

// lowerSelf: a clip's child runs only on what nothing else wants (clips.go).
// Every thread of it is put at SCHED_IDLE, and kept there: an instrument starts
// threads of its own and asks for realtime priority for them (Vivace's engine,
// FIFO), which a Pung running as root on a Push is given, and a clip must never
// take time from Live's devices. Linux keeps the policy per thread, so the
// threads are looked at again every 50 ms for as long as the child lives.
func lowerSelf() {
	idle := func() {
		ents, err := os.ReadDir("/proc/self/task")
		if err != nil {
			return
		}
		for _, e := range ents {
			tid, err := strconv.Atoi(e.Name())
			if err != nil {
				continue
			}
			if p, _, _ := syscall.RawSyscall(syscall.SYS_SCHED_GETSCHEDULER, uintptr(tid), 0, 0); p == schedIdle {
				continue
			}
			var param struct{ prio int32 }
			syscall.RawSyscall(syscall.SYS_SCHED_SETSCHEDULER, uintptr(tid), schedIdle, uintptr(unsafe.Pointer(&param))) //nolint:errcheck
		}
	}
	idle()
	go func() {
		for {
			time.Sleep(50 * time.Millisecond)
			idle()
		}
	}()
}

const schedIdle = 5 // SCHED_IDLE
