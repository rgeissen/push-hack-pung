//go:build !windows

package main

import "os"

// makeDirLink: link names target (dirlink.go)
func makeDirLink(target, link string) error {
	return os.Symlink(target, link)
}
