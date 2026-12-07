package main

import "syscall"

// lowerSelf: a clip's child at the lowest priority there is (clips.go; a Mac
// keeps one nice value for the whole process)
func lowerSelf() { syscall.Setpriority(syscall.PRIO_PROCESS, 0, 19) } //nolint:errcheck
