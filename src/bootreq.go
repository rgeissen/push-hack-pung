package main

// bootreq.go: Live's VST3 switch in its Preferences.cfg, read (vst3scan.go
// says it and asks push-manager to turn it on).
//
// It once also changed the flag itself at boot, before Live started, from a
// request file ("-boot-requests", run by scripts/deploy.sh's start-up script):
// nothing ever wrote that request, and push-manager's switch (POST
// :7701/api/vst3) does the change with the Push's software stopped, so it was
// taken out on 2026-12-06.
//
// The flag logic is push-manager's (hacks/push-manager/src/vst3scan): the
// last "\x0fVst3Preferences" marker, then 04 00 00 00, then the flag byte.

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
)

// liveConfigDir: where Live keeps a folder per version (a var for the tests)
var liveConfigDir = "/data/.config/Ableton"

var (
	vst3Marker = []byte("\x0fVst3Preferences")
	vst3Count  = []byte{4, 0, 0, 0}
	liveDirRe  = regexp.MustCompile(`^Live (\d+)\.(\d+)(?:\.(\d+))?(?:b(\d+))?$`)
)

// vst3Flag finds the scan flag; the same checks as push-manager's.
func vst3Flag(d []byte) (off int, on bool, err error) {
	i := bytes.LastIndex(d, vst3Marker)
	if i < 0 {
		return 0, false, errors.New("no Vst3Preferences in Preferences.cfg")
	}
	off = i + len(vst3Marker) + len(vst3Count)
	if off >= len(d) || !bytes.Equal(d[off-len(vst3Count):off], vst3Count) || d[off] > 1 {
		return 0, false, errors.New("unexpected Preferences.cfg layout")
	}
	return off, d[off] == 1, nil
}

// livePrefs: Preferences.cfg of the highest Live version (a release sorts
// above its betas), as push-manager picks it.
func livePrefs() (string, error) {
	ents, err := os.ReadDir(liveConfigDir)
	if err != nil {
		return "", err
	}
	best, bestV := "", [4]int{-1}
	for _, e := range ents {
		m := liveDirRe.FindStringSubmatch(e.Name())
		if m == nil || !e.IsDir() {
			continue
		}
		var v [4]int
		for i := 0; i < 4; i++ {
			v[i], _ = strconv.Atoi(m[i+1])
		}
		if m[4] == "" {
			v[3] = 1 << 30
		}
		p := filepath.Join(liveConfigDir, e.Name(), "Preferences.cfg")
		if _, err := os.Stat(p); err != nil {
			continue
		}
		less := false
		for i := range v {
			if v[i] != bestV[i] {
				less = bestV[i] < v[i]
				break
			}
		}
		if less {
			best, bestV = p, v
		}
	}
	if best == "" {
		return "", errors.New("no Live Preferences.cfg")
	}
	return best, nil
}
