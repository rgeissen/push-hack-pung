//go:build desktop

package main

import (
	"os"
	"path/filepath"
	"strconv"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// deployment_desktop.go: this Pung runs on a Linux computer (docs/PUNG-LINUX.md), built with `-tags desktop`.
// A Push is a Linux machine too, so the build says which, never the system at start: a Push that took itself
// for a computer, or the other way round, would answer the wrong network and write into the wrong folders.
const onDesktop = true

func init() { here = kindLinux }

// setDevicePage: the page a device's own window shows in its host, and the helper that shows it there (a Linux
// computer: the plugin starts linux/window's pung-window inside the host's window, core's editor_linux.cpp from
// linux/patches). Both settings are the computer's port's of the device layer, as on a Mac (deployment_darwin.go).
func setDevicePage(cfg *livedevice.BundleConfig, port int) {
	cfg.Page = "http://127.0.0.1:" + strconv.Itoa(port) + "/"
	if exe, err := os.Executable(); err == nil {
		if p := filepath.Join(filepath.Dir(exe), "pung-window"); exists(p) {
			cfg.Window = p
		}
	}
}
