package main

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// writeClasses: the class file written (livedevice.WriteClasses, which touches the plugin's binary so that Live scans
// the bundle again at its next start), and when it changed, the bundle's own folder touched too. REAPER judges a VST3
// bundle by its folder's time, not the binary's: an instrument installed and applied was not in its list until a rescan
// by hand (seen on Linux, 2026-12-19: the binary touched at the Apply, REAPER's cache still the install's).
func writeClasses(path, so string, classes []*livedevice.Class) (bool, error) {
	changed, err := livedevice.WriteClasses(path, so, classes)
	if changed && so != "" {
		touchBundle(so)
	}
	return changed, err
}

// touchBundle: the .vst3 folder a binary is in (<name>.vst3/Contents/<arch>-linux/<name>.so, .../Contents/MacOS/<name>)
func touchBundle(so string) {
	b := filepath.Dir(filepath.Dir(filepath.Dir(so)))
	if strings.HasSuffix(b, ".vst3") {
		now := time.Now()
		os.Chtimes(b, now, now) //nolint:errcheck
	}
}
