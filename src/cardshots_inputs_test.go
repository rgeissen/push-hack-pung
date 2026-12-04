package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// The inputs of the card pictures (cardshots_test.go), read by tests on every
// system: the pictures themselves are drawn on Linux only.

const cardShotDir = "../scripts/screens"

// cardShotModules: the modules whose screen files draw a front panel.
func cardShotModules() []string {
	var ids []string
	for _, rel := range []string{"../overrides", "../native"} {
		ents, _ := os.ReadDir(rel)
		for _, e := range ents {
			raw, err := os.ReadFile(filepath.Join(rel, e.Name(), "push_ui.js"))
			if err == nil && (strings.Contains(string(raw), "front_panel: true") || strings.Contains(string(raw), "takeover: true")) {
				ids = append(ids, e.Name())
			}
		}
	}
	sort.Strings(ids)
	return ids
}

func cardShotProbes(t *testing.T) map[string]screenVerdict {
	raw, err := os.ReadFile(filepath.Join(cardShotDir, "probes.json"))
	if err != nil {
		t.Fatal(err)
	}
	probes := map[string]screenVerdict{}
	if err := json.Unmarshal(raw, &probes); err != nil {
		t.Fatal(err)
	}
	return probes
}

// cardShotEmulators: the modules that play the player's own firmware; their
// sounds (factory or not) are the player's too
var cardShotEmulators = map[string]bool{"xenia": true, "vavra": true, "ostirus": true, "osirus": true, "nodalred": true, "jp8000": true, "minijv": true}
