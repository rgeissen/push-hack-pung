//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var pGetDiskFreeSpaceExW = syscall.NewLazyDLL("kernel32.dll").NewProc("GetDiskFreeSpaceExW")

// diskSpace: the size of the volume dir is on, and what this user may still
// write to it (a quota counts).
func diskSpace(dir string) (total, free int64, ok bool) {
	p, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		return 0, 0, false
	}
	var avail, tot, all uint64
	r, _, _ := pGetDiskFreeSpaceExW.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&avail)), uintptr(unsafe.Pointer(&tot)), uintptr(unsafe.Pointer(&all)))
	if r == 0 {
		return 0, 0, false
	}
	return int64(tot), int64(avail), true
}
