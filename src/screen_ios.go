//go:build ios

package main

// screen_ios.go: on an iPad a process may not start another (the app's and the AUv3's sandbox), so Pung probes its
// instruments in its own process, one at a time. The instruments are built into the app and checked when it is built
// (docs/PUNG-IOS.md): what the separate process guards against elsewhere, a module that crashes Pung, is caught there.

import "sync"

var probeInProcess sync.Mutex

func init() {
	probeChild = func(exe, modulesDir string, m ModuleInfo) screenVerdict {
		probeInProcess.Lock()
		defer probeInProcess.Unlock()
		rec, _, err := probeInSlot(m, true)
		if err != nil {
			return screenVerdict{OK: false, Why: err.Error()}
		}
		return screenVerdict{OK: true, Probe: &rec}
	}
}
