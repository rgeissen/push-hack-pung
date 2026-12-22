//go:build ios || apk

package main

// screen_app.go: inside an app (an iPad's; an Android one, where Pung's own program is a library and cannot be run): on an iPad a process may not start another (the app's and the AUv3's sandbox), so Pung probes its
// instruments in its own process, one at a time. The instruments are built into the app and checked when it is built
// (docs/PUNG-IOS.md): what the separate process guards against elsewhere, a module that crashes Pung, is caught there.

import (
	"encoding/json"
	"os"
	"path/filepath"
)

func init() {
	screenKeyPortable = true
	// the records made when the app was built (ios/probe-pack.sh), beside the instruments: <app>/probes.json
	screenShipped = func(modulesDir string) map[string]screenVerdict {
		out := map[string]screenVerdict{}
		// (from the app's bundle: the instruments run from a mirror in the App Group, moduletree.go)
		if raw, err := os.ReadFile(filepath.Join(shippedDir(), "probes.json")); err == nil {
			json.Unmarshal(raw, &out) //nolint:errcheck
		}
		return out
	}
	probeChild = func(exe, modulesDir string, m ModuleInfo) screenVerdict {
		hiddenSlot.Lock()
		defer hiddenSlot.Unlock()
		rec, _, err := probeInSlot(m, true)
		if err != nil {
			return screenVerdict{OK: false, Why: err.Error()}
		}
		return screenVerdict{OK: true, Probe: &rec}
	}
}
