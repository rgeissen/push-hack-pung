package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

func shaOf(s string) string {
	x := sha256.Sum256([]byte(s))
	return hex.EncodeToString(x[:])
}

// moduleWritesItsPresets: what Tablor and TinyHouse do on first use: their factory presets into the player's
// folder, and their note beside them, all at one moment
func moduleWritesItsPresets(t *testing.T, d *dep, module string, at time.Time, presets map[string]string) {
	t.Helper()
	dir := filepath.Join(d.h.dataDir, "presets", module)
	os.MkdirAll(dir, 0o755) //nolint:errcheck
	for name, body := range presets {
		p := filepath.Join(dir, name+".json")
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(p, at, at) //nolint:errcheck
	}
	note := filepath.Join(dir, moduleNote)
	os.WriteFile(note, []byte("1.3.3"), 0o644) //nolint:errcheck
	os.Chtimes(note, at, at)                   //nolint:errcheck
}

const (
	factoryPad  = `{"name":"Factory Pad","module":"free","version":1,"state":"pad"}`
	factoryBass = `{"name":"Factory Bass","module":"free","version":1,"state":"bass"}`
	playersPad  = `{"name":"My Pad","module":"free","version":1,"state":"mine"}`
)

// A module's own presets, written into the player's folder by the module itself, do not travel between the
// player's Pungs as theirs: the Pung that has the module says so, the other never fetches them, and a copy that
// came there before is known as the module's by its bytes. The player's own preset beside them travels as ever,
// and so does a module's preset the player has changed: it is theirs from then on.
func TestAPresetItsModuleWroteDoesNotTravelAsThePlayers(t *testing.T) {
	if onMove {
		t.Skip("a Move's presets are Schwung's folder")
	}
	peerWorld(t)
	push, mac := newDep(t, "Push", true), newDep(t, "Mac", true)
	wrote := time.Now().Add(-time.Hour)
	moduleWritesItsPresets(t, push, "free", wrote, map[string]string{"Factory Pad": factoryPad, "Factory Bass": factoryBass})
	ownFile(t, push, "presets/free/My Pad.json", playersPad, 10*time.Minute)
	ownFile(t, mac, "presets/free/Factory Bass.json", factoryBass, 20*time.Minute) // (a copy that came before)
	register(t, []*dep{push, mac})
	eventually(t, "in step", func() bool { return state(push, mac) == "in step" && state(mac, push) == "in step" })
	eventually(t, "the player's own preset reached the Mac", func() bool { return readOwn(mac, "presets/free/My Pad.json") == playersPad })
	push.pl.sync.kick()
	mac.pl.sync.kick()
	eventually(t, "the Mac knows the module's presets by their bytes", func() bool {
		return mac.h.modulePresets().has(shaOf(factoryPad)) && mac.h.modulePresets().has(shaOf(factoryBass))
	})
	time.Sleep(time.Second) // (rounds pass: a module's preset must still not come)
	if readOwn(mac, "presets/free/Factory Pad.json") != "\x00none" {
		t.Fatal("the module's own preset was fetched as the player's")
	}
	if !push.h.modulePresets().has(shaOf(factoryBass)) || push.h.modulePresets().has(shaOf(playersPad)) {
		t.Fatal("the Push misjudged which presets are its module's")
	}
	// changed by the player, it is theirs, and travels
	edited := `{"name":"Factory Pad","module":"free","version":1,"state":"pad, my way"}`
	ownFile(t, push, "presets/free/Factory Pad.json", edited, 0)
	eventually(t, "the player's change of a module's preset reached the Mac", func() bool {
		return readOwn(mac, "presets/free/Factory Pad.json") == edited
	})
}

// The network never offers a module's own preset as the player's: not where the module wrote it, not where a copy
// of its bytes is known as the module's; the player's own preset, and a module's preset they changed, it offers.
func TestTheNetworkOffersNoPresetItsModuleWrote(t *testing.T) {
	if onMove {
		t.Skip("a Move's presets are Schwung's folder")
	}
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", bothKinds())
	moduleWritesItsPresets(t, a, "free", time.Now().Add(-time.Hour), map[string]string{"Factory Pad": factoryPad})
	// (the player's own: saved in Pung, which is what the network is offered: origin.go)
	mine, _ := json.Marshal(map[string]any{"name": "My Pad", "module": "free", "version": 1, "state": "mine", "pung": madeMeta(a)})
	ownFile(t, a, "presets/free/My Pad.json", string(mine), 10*time.Minute)
	ownFile(t, a, "presets/free/Factory Bass.json", factoryBass, 10*time.Minute) // (a copy that came later: not written with the note)
	a.h.modulePresets().add(shaOf(factoryBass))                                  // (its bytes known as its module's)
	offered := func() []string {
		a.h.netw.scanLibrary()
		var out []string
		for _, it := range a.h.netw.library().items("preset") {
			out = append(out, it.Name)
		}
		sort.Strings(out)
		return out
	}
	if got := offered(); len(got) != 1 || got[0] != "My Pad" {
		t.Fatalf("the network is offered %v, want only the player's own My Pad", got)
	}
	os.Remove(filepath.Join(a.h.dataDir, "presets", "free", "Factory Pad.json")) //nolint:errcheck // (saved anew in Pung, as its save writes it: savedOver)
	changed, _ := json.Marshal(map[string]any{"name": "Factory Pad", "module": "free", "version": 1, "state": "changed", "pung": madeMeta(a)})
	ownFile(t, a, "presets/free/Factory Pad.json", string(changed), 0)
	if got := offered(); len(got) != 2 {
		t.Fatalf("a module's preset the player changed is not offered: %v", got)
	}
}
