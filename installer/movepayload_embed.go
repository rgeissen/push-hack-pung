//go:build movepilot

package main

// The pilot's build of the installer carries Pung for a Move inside it
// (move/build.sh --installer puts it here: the arm64 pung, the Schwung tool's
// module.json, ui.js and boot-entry.sh, and version.txt). A public build has
// movepayload_none.go instead and offers no Move at all.

import (
	"embed"
	"io/fs"
)

//go:embed movepayload
var movePayloadDir embed.FS

var movePayload fs.FS = func() fs.FS {
	sub, err := fs.Sub(movePayloadDir, "movepayload")
	if err != nil {
		return nil
	}
	return sub
}()
