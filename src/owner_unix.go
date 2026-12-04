//go:build unix

package main

import (
	"os"
	"syscall"
)

// ownerOf: a file's owner (Live runs as ableton on a Push, Pung as root: what
// Pung writes for Live is given Live's owner).
func ownerOf(st os.FileInfo) (uid, gid int, ok bool) {
	if s, ok := st.Sys().(*syscall.Stat_t); ok {
		return int(s.Uid), int(s.Gid), true
	}
	return 0, 0, false
}
