//go:build !movepilot

package main

import "io/fs"

// movePayload: Pung for an Ableton Move, carried by the pilot's build of the
// installer only (movepayload_embed.go). None here: the installer offers a
// Push and a Mac.
var movePayload fs.FS
