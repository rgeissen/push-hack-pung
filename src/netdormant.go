package main

// netdormant.go: what the network gave you sleeps when you leave it
// (the owner, 2026-11-30: "objects that are acquired through the network
// are deactivated if we opt out of the network ... this should keep the
// motivation high to stay in the network - they can be reactivated if we
// opt in the network again").
//
// The bargain of the outer circle is reciprocal, and so is this: while you
// are in it you play what other players gave you; step out and it goes to
// sleep. Three things hold it honest:
//
//	nothing is deleted   a dormant preset, stack or module is on the disk
//	                     exactly as it was. Rejoining wakes it in the same
//	                     second, with no fetch and no network.
//	nothing of yours     only what CAME from the network sleeps. A preset
//	                     you saved yourself, even one you made by editing a
//	                     stranger's and saving it as your own, is yours and
//	                     is never touched.
//	it says so           a dormant thing is listed, greyed, and says why,
//	                     everywhere it appears. A thing that vanished would
//	                     look like a fault; a thing that says "asleep -
//	                     rejoin the network" is the point being made.
//
// What is recorded, and where: a preset or a stack by its path when it is
// taken in (adopted.json, netlib.go - the same record that stops it being
// offered back); a module by its id when its package came over the network
// (fromnet.json here).
//
// A module is included on the owner's word (2026-11-30). The argument
// against was that every module in the network is also in pung.live's
// signed pack, so a peer is the carrier and not the source; the owner
// chose the stronger pressure. A device of a sleeping module therefore
// waits, silent and saying why, the way a device waits when a third
// emulator is refused (limits.go) - and plays again when its player
// rejoins.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// netGiven: the modules whose packages came over the network, kept so that
// they can be put to sleep when their player leaves it
type netGiven struct {
	mu   sync.Mutex
	path string
	shas map[string]bool // a package that came over the network, by checksum
	mods map[string]bool // a module installed from such a package, by id
	read bool
}

func (n *network) given() *netGiven {
	n.givenOnce.Do(func() {
		g := &netGiven{path: filepath.Join(n.h.dataDir, "network", "fromnet.json"),
			shas: map[string]bool{}, mods: map[string]bool{}}
		if raw, err := os.ReadFile(g.path); err == nil {
			var doc struct {
				Packages []string `json:"packages"`
				Modules  []string `json:"modules"`
			}
			if json.Unmarshal(raw, &doc) == nil {
				for _, s := range doc.Packages {
					g.shas[s] = true
				}
				for _, m := range doc.Modules {
					g.mods[m] = true
				}
			}
		}
		g.read = true
		n.gave = g
	})
	return n.gave
}

func (g *netGiven) save() {
	g.mu.Lock()
	pkgs := make([]string, 0, len(g.shas))
	for s := range g.shas {
		pkgs = append(pkgs, s)
	}
	mods := make([]string, 0, len(g.mods))
	for m := range g.mods {
		mods = append(mods, m)
	}
	path := g.path
	g.mu.Unlock()
	sort.Strings(pkgs)
	sort.Strings(mods)
	raw, err := json.MarshalIndent(map[string]any{"packages": pkgs, "modules": mods}, "", " ")
	if err == nil {
		os.MkdirAll(filepath.Dir(path), 0o755) //nolint:errcheck
		writeWhole(path, raw, 0o644)           //nolint:errcheck
	}
}

// packageCame: this package's bytes came over the network
func (n *network) packageCame(sha string) {
	if n == nil || sha == "" {
		return
	}
	g := n.given()
	g.mu.Lock()
	had := g.shas[sha]
	g.shas[sha] = true
	g.mu.Unlock()
	if !had {
		g.save()
	}
}

// moduleCame: this module was installed from a package the network brought
func (n *network) moduleCame(id, sha string) {
	if n == nil || id == "" {
		return
	}
	g := n.given()
	g.mu.Lock()
	from := sha != "" && g.shas[sha]
	had := g.mods[id]
	if from {
		g.mods[id] = true
	} else {
		delete(g.mods, id) // (installed from pung.live this time: it is not the network's)
	}
	g.mu.Unlock()
	if from != had {
		g.save()
	}
}

// moduleFromNetwork: this module came over the network
func (n *network) moduleFromNetwork(id string) bool {
	if n == nil {
		return false
	}
	g := n.given()
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.mods[id]
}

// forgetModule: a module removed is no longer anybody's
func (n *network) forgetModule(id string) {
	if n == nil {
		return
	}
	g := n.given()
	g.mu.Lock()
	had := g.mods[id]
	delete(g.mods, id)
	g.mu.Unlock()
	if had {
		g.save()
	}
}

// ---- asleep ----------------------------------------------------------------

// dormant: the player has left the network, so what it gave them sleeps
func (n *network) dormant() bool { return n != nil && !n.on() }

// sleeping: this module is one the network gave, and the player has left -
// or it is one of Pung's own and the player no longer shares both
func (h *Host) sleeping(module string) bool {
	s, _ := h.sleepingWhy(module)
	return s
}

// sleepingWhy: the same, with the one line that says why
func (h *Host) sleepingWhy(module string) (bool, string) {
	if h == nil || h.netw == nil || !h.netw.moduleFromNetwork(module) {
		return false, ""
	}
	if h.netw.dormant() {
		return true, whySleeping
	}
	if h.netw.earnedModule(module) && !h.netw.givesBoth() {
		return true, whySleepingEarned
	}
	return false, ""
}

// sleepingFile: this preset or stack came from the network and sleeps
func (h *Host) sleepingFile(path string) bool {
	return h != nil && h.netw != nil && h.netw.dormant() && path != "" && h.netw.came(path)
}

// whySleeping: what to say about a thing that sleeps, in one line
const (
	whySleeping       = "asleep: it came from the open instrument network, which this deployment has left"
	whySleepingEarned = "asleep: Pung's own instruments play for players who share their presets and stacks, and this deployment stopped"
)

// sleepingCount: how much is asleep, for the page to say it in one line
func (n *network) sleepingCount() map[string]int {
	out := map[string]int{"modules": 0, "presets": 0, "stacks": 0}
	if n == nil {
		return out
	}
	if !n.dormant() {
		// in the network, and not giving both: the earned alone sleep
		if !n.givesBoth() {
			g := n.given()
			g.mu.Lock()
			for id := range g.mods {
				if n.earnedModule(id) {
					out["modules"]++
				}
			}
			g.mu.Unlock()
		}
		return out
	}
	g := n.given()
	g.mu.Lock()
	out["modules"] = len(g.mods)
	g.mu.Unlock()
	for p := range n.adopted() {
		if filepath.Base(filepath.Dir(p)) == "racks" || filepath.Base(filepath.Dir(p)) == "stacks" {
			out["stacks"]++
			continue
		}
		out["presets"]++
	}
	return out
}

// anythingSleeping: whether there is anything to wake by rejoining
func (n *network) anythingSleeping() bool {
	c := n.sleepingCount()
	return c["modules"]+c["presets"]+c["stacks"] > 0
}
