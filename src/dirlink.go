package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// dirlink.go: the link an installed module stands behind in the modules folder (modmgr.go: the module itself
// is in Pung's data, the link where the chain host looks). A symbolic link on a Push and a Mac; on Windows a
// symbolic link needs a privilege an ordinary user lacks (or Developer Mode), and every install from the
// catalog failed there with "A required privilege is not held by the client" (found 2026-12-05 by installing
// from the PC's pack): a junction stands in, which needs none (dirlink_windows.go).

// isDirLink: path is such a link, of either kind. Not by Lstat's mode: since Go 1.23 a junction is not
// ModeSymlink on Windows, and taken for a folder, its contents (the installed module) would be moved.
func isDirLink(path string) bool {
	_, err := os.Readlink(path)
	return err == nil
}

// sameDir: a and b name the same folder as a link reads back (Windows: without case, its separator, and a
// junction's target as Readlink gives it)
func sameDir(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}
