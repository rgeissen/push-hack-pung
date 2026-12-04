//go:build !windows

package main

// stopRequests: a stop asked of this Pung other than by a signal. Only
// Windows has one (stop_windows.go): elsewhere a signal is how.
func stopRequests(data string, reset bool) <-chan struct{} { return nil }

// askStop: ask the Pung of this data folder to stop (Windows only).
func askStop(data string) {}
