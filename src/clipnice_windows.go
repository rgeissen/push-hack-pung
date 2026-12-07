package main

import "syscall"

var (
	pGetCurrentProcess = syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentProcess")
	pSetPriorityClass  = syscall.NewLazyDLL("kernel32.dll").NewProc("SetPriorityClass")
)

// lowerSelf: a clip's child below every ordinary program (clips.go)
func lowerSelf() {
	const idlePriorityClass = 0x40
	h, _, _ := pGetCurrentProcess.Call()
	pSetPriorityClass.Call(h, idlePriorityClass) //nolint:errcheck
}
