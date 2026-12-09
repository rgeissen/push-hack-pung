//go:build windows

package main

import (
	"os"
	"syscall"
	"time"
)

// fileChanged: when a file was made (a copy Live writes with the original's time is made anew)
func fileChanged(fi os.FileInfo) time.Time {
	if d, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok {
		return time.Unix(0, d.CreationTime.Nanoseconds())
	}
	return fi.ModTime()
}
