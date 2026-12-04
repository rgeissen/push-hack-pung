//go:build windows

package main

import "github.com/federico-pepe/ableton-push-hack/core/livedevice"

// setDevicePage: the page a device's own window shows. The Windows plugin has
// no window yet (WebView2 is the way: docs/PUNG-WINDOWS.md); until it has,
// none is named, and a host shows its own generic controls.
func setDevicePage(cfg *livedevice.BundleConfig, port int) {}
