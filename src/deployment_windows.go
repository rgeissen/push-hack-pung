//go:build windows

package main

import (
	"strconv"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// setDevicePage: the page a device's own window shows in its host. On a PC,
// as on a Mac, the plugin has a window (WebView2: editor_win.cpp in the
// device layer's Windows port): Pung's interface for that device, served on
// this machine (the plugin adds which device).
func setDevicePage(cfg *livedevice.BundleConfig, port int) {
	cfg.Page = "http://127.0.0.1:" + strconv.Itoa(port) + "/"
}
