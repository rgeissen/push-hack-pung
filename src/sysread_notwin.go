//go:build !windows

package main

import "time"

// sysread_notwin.go: Windows' readings (sysread_windows.go) exist only on
// Windows. The callers ask onWindows first; these stand in so that they
// compile elsewhere.

func winProcCPU(pid int) (time.Duration, bool)                       { return 0, false }
func winSystemCPU() (busy, background, total time.Duration, ok bool) { return 0, 0, 0, false }
func winThreadCPUs() map[int]govThread                               { return nil }
func winMeminfo() (total, avail int64)                               { return 0, 0 }
func winStarted(pid int) (time.Time, bool)                           { return time.Time{}, false }
func winBattery() map[string]any                                     { return nil }
func winOSRelease() (name, version string)                           { return "", "" }
func winLive() (pid int, started time.Time, ok bool)                 { return 0, time.Time{}, false }
func isLiveProgram(name string) bool                                 { return false }
