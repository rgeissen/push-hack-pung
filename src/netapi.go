package main

// netapi.go: what this Pung's own page asks of the network
// (docs/OPEN-NETWORK.md; network.go has the whole of it).
//
// The switches are the player's, on their own deployment. pung.live may
// hand over a grant (it signs them) and may read how it stands, to show it;
// it cannot switch the network on, cannot change what is shared, and never
// sees an item.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

func (h *Host) networkRoutes(mux *http.ServeMux) {
	need := func(f func(w http.ResponseWriter, r *http.Request, n *network)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if h.netw == nil {
				fail(w, 503, "this deployment has no identity for the network (see Pung's log)")
				return
			}
			f(w, r, h.netw)
		}
	}
	// what pung.live may not do here, whatever it sends
	own := func(f func(w http.ResponseWriter, r *http.Request, n *network)) http.HandlerFunc {
		return need(func(w http.ResponseWriter, r *http.Request, n *network) {
			if siteOrigins[r.Header.Get("Origin")] {
				fail(w, 403, "the network's switches are the player's, on this deployment's own page")
				return
			}
			f(w, r, n)
		})
	}

	mux.HandleFunc("GET /api/network", need(func(w http.ResponseWriter, r *http.Request, n *network) {
		st := n.status()
		if siteOrigins[r.Header.Get("Origin")] {
			// pung.live may see how the network stands here, to show it, and
			// never an item: not what came, not what went, not a name of a
			// stack or a preset (docs/OPEN-NETWORK.md, "What never travels")
			delete(st, "incoming")
			delete(st, "recent")
			delete(st, "offering")
		}
		writeJSON(w, 200, st)
	}))

	// the switch. On, this deployment joins: it asks the directory for the
	// grant that says its player is signed in and holds it.
	mux.HandleFunc("POST /api/network/on", own(func(w http.ResponseWriter, r *http.Request, n *network) {
		var in struct {
			On bool `json:"on"`
		}
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) //nolint:errcheck
		if err := h.setNetSetting(map[string]any{"network": in.On}); err != nil {
			fail(w, 500, "%v", err)
			return
		}
		if !in.On {
			n.leave()
		} else {
			// the player is at this machine, on their own network: that
			// network is one this deployment is at home on, as registering
			// on pung.live's page says the same (peers.go, learnHome). A
			// computer carried elsewhere still answers nobody there.
			if h.peers != nil {
				h.peers.ps.learnHome()
			}
			n.wake()
		}
		writeJSON(w, 200, n.status())
	}))

	// what is shared beside modules. Each one is both ways or neither.
	mux.HandleFunc("POST /api/network/shares", own(func(w http.ResponseWriter, r *http.Request, n *network) {
		var in struct {
			Stacks  *bool `json:"stacks"`
			Presets *bool `json:"presets"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil {
			fail(w, 400, "stacks and presets, each true or false")
			return
		}
		patch := map[string]any{}
		if in.Stacks != nil {
			patch["share_stacks"] = *in.Stacks
		}
		if in.Presets != nil {
			patch["share_presets"] = *in.Presets
		}
		if err := h.setNetSetting(patch); err != nil {
			fail(w, 500, "%v", err)
			return
		}
		n.scanLibrary()
		n.helloChanged() // (the members hear what is shared now, at the next round)
		writeJSON(w, 200, n.status())
	}))

	// what the player calls themselves in the network (their word, and it
	// may be nothing at all)
	mux.HandleFunc("POST /api/network/nick", own(func(w http.ResponseWriter, r *http.Request, n *network) {
		var in struct {
			Nick string `json:"nick"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil {
			fail(w, 400, "a nickname")
			return
		}
		n.setNick(in.Nick)
		writeJSON(w, 200, n.status())
	}))

	// this deployment seeds the registry's pack (what pung.live runs)
	mux.HandleFunc("POST /api/network/seed", own(func(w http.ResponseWriter, r *http.Request, n *network) {
		var in struct {
			Seed bool `json:"seed"`
		}
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) //nolint:errcheck
		if err := h.setNetSetting(map[string]any{"net_seed": in.Seed}); err != nil {
			fail(w, 500, "%v", err)
			return
		}
		n.helloChanged()
		writeJSON(w, 200, n.status())
	}))

	// a grant, handed over by pung.live's page in the player's browser (the
	// deployment asks the directory for one by itself too: netdir.go)
	mux.HandleFunc("POST /api/network/grant", need(func(w http.ResponseWriter, r *http.Request, n *network) {
		var in struct {
			Grant signedGrant `json:"grant"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in) != nil {
			fail(w, 400, "pung.live's network grant for this deployment")
			return
		}
		if _, err := n.takeGrant(in.Grant); err != nil {
			fail(w, 403, "%v", err)
			return
		}
		n.wake()
		writeJSON(w, 200, n.status())
	}))

	// look now, rather than at the next round
	mux.HandleFunc("POST /api/network/now", own(func(w http.ResponseWriter, r *http.Request, n *network) {
		n.wake()
		writeJSON(w, 200, map[string]any{"ok": true})
	}))

	// what came from the network: taken into the library, or dropped
	mux.HandleFunc("POST /api/network/incoming/{kind}/{id}/add", own(func(w http.ResponseWriter, r *http.Request, n *network) {
		kind, id := r.PathValue("kind"), strings.ToLower(r.PathValue("id"))
		name, err := n.adopt(kind, id)
		if err != nil {
			fail(w, 400, "%v", err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "name": name, "network": n.status()})
	}))

	// what was given and dropped here may come again
	mux.HandleFunc("POST /api/network/again", own(func(w http.ResponseWriter, r *http.Request, n *network) {
		n.forgetItems()
		n.wake()
		writeJSON(w, 200, n.status())
	}))

	mux.HandleFunc("DELETE /api/network/incoming/{kind}/{id}", own(func(w http.ResponseWriter, r *http.Request, n *network) {
		n.dropIncoming(r.PathValue("kind"), strings.ToLower(r.PathValue("id")))
		writeJSON(w, 200, n.status())
	}))
}

// setNetSetting: a few of Pung's settings at once, kept as settings are
func (h *Host) setNetSetting(patch map[string]any) error {
	raw, err := json.Marshal(patch)
	if err != nil {
		return err
	}
	if _, err := h.settings.update(raw); err != nil {
		return fmt.Errorf("%v", err)
	}
	return nil
}
