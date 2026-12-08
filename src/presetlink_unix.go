//go:build !windows

package main

import (
	"os"
	"runtime"
)

// presetsOutside: the sound store lives in the data folder (presetkeep.go): on a computer, whose installer replaces
// the program's folder. A Push's update leaves it, and a Move's store is Schwung's.
var presetsOutside = runtime.GOOS == "darwin"

// linkPresets: the program's presets/ as a link to the store
func linkPresets(link, target string) error { return os.Symlink(target, link) }

// removeLink: a link (not what it leads to)
func removeLink(p string) { os.Remove(p) } //nolint:errcheck
