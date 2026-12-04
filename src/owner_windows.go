//go:build windows

package main

import "os"

// ownerOf: Windows has no owner ids; what Pung writes is the player's, as Live is.
func ownerOf(os.FileInfo) (uid, gid int, ok bool) { return 0, 0, false }
