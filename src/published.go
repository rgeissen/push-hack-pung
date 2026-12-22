// published.go: which instruments are out. Nothing made with an instrument that is not in the published catalog
// yet - a preset, a stack or a collection that names it - is offered to other players (the owner, 2026-12-22: a
// test build carried an instrument of ours, and what its player saved with it would have gone out before it did).
//
// The registry of the Set contract says it (registry.json): it names every instrument of every platform and travels
// in each signed catalog, where a machine's own catalog holds only what runs there (a Move's: one) and an iPad has
// none. scripts/registry.py marks a new instrument "unpublished" as it is added, and the catalog build takes the
// mark off in the catalog that carries it. An instrument no registry names (put there by hand) is not published.
//
// What a player's own deployments share among themselves is not asked this: it never leaves the player.
package main

import (
	"encoding/json"
	"os"
	"strings"
	"sync"
	"time"
)

// alwaysOut: what comes with every Pung and has no entry in the registry
var alwaysOut = map[string]bool{"linein": true, "midi-sink": true}

// publishedSet: the instruments the registries read last name as out
type publishedSet struct {
	mu   sync.Mutex
	read bool
	mod  time.Time // of pung.live's catalog as kept here: read again once it moves
	size int64
	out  map[string]bool
}

// published: the instruments of a registry that are out, into out
func (r *registry) published(out map[string]bool) {
	if r == nil {
		return
	}
	held := map[string]bool{}
	for _, id := range r.Unpublished {
		held[id] = true
	}
	for id := range r.Modules {
		if !held[id] {
			out[id] = true
		}
	}
}

// published: whether an instrument is in the published catalog, on any platform
func (mm *modMgr) published(id string) bool {
	if alwaysOut[id] {
		return true
	}
	if mm == nil || mm.h == nil {
		return false
	}
	var mod time.Time
	var size int64
	if fi, err := os.Stat(mm.path("pack.json")); err == nil {
		mod, size = fi.ModTime(), fi.Size()
	}
	p := &mm.out
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.read || !p.mod.Equal(mod) || p.size != size {
		out := map[string]bool{}
		if r, err := builtinRegistry(); err == nil {
			r.published(out)
		}
		carried := func(raw []byte) {
			var doc struct {
				Registry *registry `json:"registry"`
			}
			if json.Unmarshal(raw, &doc) == nil {
				doc.Registry.published(out)
			}
		}
		if u := bundledCatalog(); u != "" {
			if raw, err := os.ReadFile(strings.TrimPrefix(u, "file://")); err == nil {
				carried(raw)
			}
		}
		if raw, _ := mm.keptPack(); raw != nil { // (only as pung.live signed it)
			carried(raw)
		}
		p.read, p.mod, p.size, p.out = true, mod, size, out
	}
	return p.out[id]
}

// unpublished: an instrument nothing may be offered for yet
func (n *network) unpublished(module string) bool {
	return module != "" && n != nil && n.h != nil && !n.h.mods.published(module)
}

// notOutYet: a thing that names an instrument that is not out
func (n *network) notOutYet(it netItem) bool {
	for _, m := range it.allModules() {
		if n.unpublished(m) {
			return true
		}
	}
	return false
}
