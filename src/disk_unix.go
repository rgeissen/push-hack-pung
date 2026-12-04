//go:build unix

package main

import "syscall"

// diskSpace: the size of the file system dir is on, and what an ordinary
// process may still write to it.
func diskSpace(dir string) (total, free int64, ok bool) {
	var fs syscall.Statfs_t
	if syscall.Statfs(dir, &fs) != nil {
		return 0, 0, false
	}
	return int64(fs.Blocks) * int64(fs.Bsize), int64(fs.Bavail) * int64(fs.Bsize), true
}
