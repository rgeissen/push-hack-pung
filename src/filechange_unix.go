//go:build darwin || linux

package main

import (
	"os"
	"syscall"
	"time"
)

// fileChanged: when a file was last written or made anew (its status change: a copy Live writes with the original's
// time still has a time of its own here)
func fileChanged(fi os.FileInfo) time.Time {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return statChanged(st)
	}
	return fi.ModTime()
}
