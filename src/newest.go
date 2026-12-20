package main

// newest.go: is this the newest Pung? pung.live names the newest release
// (release.json, the file a release publishes). Pung reads it now and then
// and says so in /api/status ("newest"); its own page and pung.live's show
// a note with the way to the Pung Installer, which updates Pung. Pung does
// not update itself.
//
// Never asked while "only the modules that came with this Pung" is on
// (settings.go, own_pack_only: Pung asks pung.live nothing then), and never
// on the path of a request: the answer is what was last read.

import (
	"context"
	"encoding/json"
	"os"
	"sync"
	"time"
)

// releaseURL: where the newest release is named (a var for the tests);
// PUNG_RELEASE_URL: another address (a staging copy before a release)
var releaseURL = "https://pung.live/release.json"

func init() {
	if v := os.Getenv("PUNG_RELEASE_URL"); v != "" {
		releaseURL = v
	}
}

type newestRelease struct {
	mu      sync.Mutex
	version string    // the newest release's version, "" while unknown
	asked   time.Time // when it was last asked
	asking  bool
}

var newest newestRelease

// newestPung: the newest release's version if it is newer than this Pung,
// else "". Asks pung.live in the background, at most every six hours (ten
// minutes after it did not answer).
func (h *Host) newestPung() string {
	n := &newest
	n.mu.Lock()
	defer n.mu.Unlock()
	every := 6 * time.Hour
	if n.version == "" {
		every = 10 * time.Minute
	}
	own := h.settings != nil && h.settings.get().OwnPackOnly
	if releaseURL == "" { // (an iPad's: the App Store updates it; an extension that calls nobody)
		return ""
	}
	if !own && !n.asking && time.Since(n.asked) > every {
		n.asking, n.asked = true, time.Now()
		go func() {
			v := readNewest()
			n.mu.Lock()
			if v != "" {
				n.version = v
			}
			n.asking = false
			n.mu.Unlock()
		}()
	}
	if own || n.version == "" || buildVersion == "dev" || !versionLess(buildVersion, n.version) {
		return ""
	}
	return n.version
}

func readNewest() string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	raw, err := readURL(ctx, releaseURL, 1<<16)
	if err != nil {
		return ""
	}
	return newestIn(raw, here.Kind)
}

// newestIn: the newest Pung a release.json names for this kind of machine
// (deploymentKind.Kind: "push", "mac", "pc").
// A release may be the Push's alone: a Mac's Pung is then the newest there is
// for a Mac, whatever the Push's version says (the Pung Installer could not
// update it).
func newestIn(raw []byte, kind string) string {
	type pkg struct {
		Version string `json:"version"`
	}
	var r struct {
		Version string `json:"version"`
		Macos   *pkg   `json:"macos"`
		Windows *pkg   `json:"windows"`
		Linux   *pkg   `json:"linux"`
	}
	if json.Unmarshal(raw, &r) != nil {
		return ""
	}
	var own *pkg
	switch kind {
	case "push":
		return r.Version
	case "mac":
		own = r.Macos
	case "pc":
		own = r.Windows
	case "linux":
		own = r.Linux
	}
	if own == nil {
		return ""
	}
	return own.Version
}

// newestUnasked: this Pung does not look for a newer one (own_pack_only), and its page says so beside the version -
// a player who switched that on long ago otherwise never learns that a newer Pung is out (the owner's Mac Mini,
// 2026-12-08: "why is the mac mini not showing that an update is available?")
func (h *Host) newestUnasked() bool {
	return h.settings != nil && h.settings.get().OwnPackOnly
}
