//go:build !windows

package main

import (
	"os"
	"runtime"
)

// presetsOutside: the sound store lives in the data folder (presetkeep.go): on a computer, whose installer replaces
// the program's folder, and on a Push, where Push Hack's remove deletes the program's folder (hacks/pung) whole: a
// "remove and install again" lost every preset the player had saved there, and the first tier then never sent them
// back (the review of 2026-12-09). A Move's store is Schwung's.
var presetsOutside = runtime.GOOS == "darwin" || (runtime.GOOS == "linux" && !onMove)

// linkPresets: the program's presets/ as a link to the store
func linkPresets(link, target string) error { return os.Symlink(target, link) }

// removeLink: a link (not what it leads to)
func removeLink(p string) { os.Remove(p) } //nolint:errcheck
