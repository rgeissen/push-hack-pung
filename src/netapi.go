package main

// netapi.go: what this Pung's own page asks of the network
// (docs/OPEN-NETWORK.md; network.go has the whole of it).
//
// The switches are the player's, on their own deployment. pung.live may
// hand over a grant (it signs them) and may read how it stands, to show it;
// it cannot switch the network on, cannot change what is shared, and never
// sees an item.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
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

	// the finder (netfind.go): what this deployment has been shown of the
	// network, filtered here, with the members asked beside the answer so
	// that typing never waits for a stranger's deployment.
	mux.HandleFunc("GET /api/network/find", need(func(w http.ResponseWriter, r *http.Request, n *network) {
		// browse always (the owner, 2026-12-20, on my word that a Pung out of the network must still see what it is
		// missing): a signed-in Pung that is out reads pung.live's public index, the one pung.live's own pages show -
		// nothing of this Pung or its player in the question, nobody's holdings in the answer (site: index/public.go)
		if !n.live() && n.signedIn() {
			if out, err := showcase(r.Context(), r.URL.RawQuery); err == nil {
				out["ok"], out["browse_only"], out["member"] = true, true, false
				writeJSON(w, 200, out)
				return
			}
		}
		v := r.URL.Query()
		num := func(k string) int { i, _ := strconv.Atoi(v.Get(k)); return i }
		want := browseWant{
			Q: v.Get("q"), Module: cleanModuleID(v.Get("module")), Tag: v.Get("tag"),
			Maker: cleanNick(v.Get("maker")), Sort: v.Get("sort"),
			Plays: v.Get("plays") == "1", Days: num("days"), Offset: num("offset"), Limit: num("limit"),
			Certified: v.Get("certified") == "1",
		}
		if k := v.Get("kind"); k != "" && k != "all" {
			want.Kind = k
		}
		if s := v.Get("stars"); s != "" {
			want.Stars, _ = strconv.ParseFloat(s, 64)
		}
		res := n.browse(want)
		n.traceFind(want, res)
		out := map[string]any{"ok": true, "objects": res.Objects, "total": res.Total, "rest": res.Rest, "more": res.More,
			"kinds": res.Kinds, "modules": res.Modules, "makers": res.Makers, "tags": res.Tags,
			"index": res.Index, "shares": res.Shares, "member": n.member()}
		// and the members, asked for this query: the next read has their
		// answer. A query already put to them within the minute asks nobody.
		if v.Get("ask") != "0" && n.live() {
			q := netQuery{Kind: want.Kind, Module: want.Module, Tag: want.Tag, Q: want.Q}
			if want.Kind == "module" {
				q.Kind = "" // (instruments come from the pack; the query is for the rest)
			}
			if want.Days > 0 {
				q.Newer = time.Now().AddDate(0, 0, -want.Days)
			}
			if v.Get("wait") == "1" {
				ctx, cancel := context.WithTimeout(r.Context(), findWait+time.Second)
				where, found := n.findAnywhere(ctx, q, want)
				cancel()
				out["from"], out["found"] = where, found
				res = n.browse(want)
				out["objects"], out["total"], out["more"] = res.Objects, res.Total, res.More
				out["kinds"], out["modules"], out["makers"], out["tags"] = res.Kinds, res.Modules, res.Makers, res.Tags
				out["index"] = res.Index
			} else {
				go func() {
					ctx, cancel := context.WithTimeout(context.Background(), findWait+time.Second)
					defer cancel()
					n.findAnywhere(ctx, q, want)
				}()
			}
		}
		writeJSON(w, 200, out)
	}))

	// what this player says of an object, for everyone in the network
	mux.HandleFunc("POST /api/network/rate", own(func(w http.ResponseWriter, r *http.Request, n *network) {
		var in struct {
			Kind   string `json:"kind"`
			Object string `json:"object"`
			Stars  int    `json:"stars"`
			Name   string `json:"name"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in) != nil {
			fail(w, 400, "an object and one to five stars")
			return
		}
		if err := n.rate(in.Kind, in.Object, in.Stars, in.Name); err != nil {
			fail(w, 400, "%v", err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	}))

	// and what should not be in it at all
	mux.HandleFunc("POST /api/network/flag", own(func(w http.ResponseWriter, r *http.Request, n *network) {
		var in struct {
			Kind   string `json:"kind"`
			Object string `json:"object"`
			Why    string `json:"why"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in) != nil {
			fail(w, 400, "an object, and why")
			return
		}
		if err := n.flagIt(in.Kind, in.Object, in.Why); err != nil {
			fail(w, 400, "%v", err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	}))

	// take one into the library, now (nothing is fetched before this)
	mux.HandleFunc("POST /api/network/take", own(func(w http.ResponseWriter, r *http.Request, n *network) {
		var in struct {
			Kind string `json:"kind"`
			ID   string `json:"id"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in) != nil {
			fail(w, 400, "what to take")
			return
		}
		// (a holder that says "later" is waited for, up to netWaitMost)
		ctx, cancel := context.WithTimeout(r.Context(), netWaitMost+time.Minute)
		defer cancel()
		if in.Kind == kindCollection {
			// its presets come in one by one: what could not be had is named,
			// and the rest stands in the collection all the same (collnet.go).
			// A job of its own, which runs to its end if the page goes away and
			// whose count the page draws as a bar (nettake.go)
			name, missed, err := n.takeCollectionJob(strings.ToLower(in.ID))
			if err != nil {
				fail(w, 400, "%v", err)
				return
			}
			out := map[string]any{"ok": true, "name": name, "missed": missed}
			for _, j := range n.takeProgress(strings.ToLower(in.ID)) {
				out["total"], out["done"] = j.Total, j.Done
			}
			writeJSON(w, 200, out)
			return
		}
		name, err := n.takeOneJob(ctx, in.Kind, strings.ToLower(in.ID))
		if err != nil {
			fail(w, 400, "%v", err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "name": name})
	}))

	// how a collection coming in stands (the page's bar): every one that runs
	// or ended within the minute, or the one asked for
	mux.HandleFunc("GET /api/network/take/progress", own(func(w http.ResponseWriter, r *http.Request, n *network) {
		writeJSON(w, 200, map[string]any{"ok": true, "jobs": n.takeProgress(strings.ToLower(r.URL.Query().Get("id")))})
	}))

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

	// the switch. The network is on by itself for a deployment in an
	// account; this is how a player stays out of it, or comes back in.
	mux.HandleFunc("POST /api/network/on", own(func(w http.ResponseWriter, r *http.Request, n *network) {
		var in struct {
			On bool `json:"on"`
		}
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) //nolint:errcheck
		patch := sharingRule(h.settings.get(), map[string]any{"network_off": !in.On, "network_on": in.On})
		patch["net_choice_at"] = time.Now().UTC() // (the player's choice, made here: netchoice.go)
		if err := h.setNetSetting(patch); err != nil {
			fail(w, 500, "%v", err)
			return
		}
		n.letGoUnshared() // (out of the network by the player's word: nothing held, nothing waiting)
		if !in.On {
			n.leaveSaying()
		} else {
			// the player is at this machine, on their own network: that
			// network is one this deployment is at home on, as registering
			// on pung.live's page says the same (peers.go, learnHome). A
			// computer carried elsewhere still answers nobody there.
			if h.peers != nil {
				h.peers.ps.learnHome()
			}
			n.wake()
			h.peers.wantsFresh() // (what was asked for on pung.live while this Pung was out of the network)
		}
		h.choiceMade()
		writeJSON(w, 200, n.status())
	}))

	// the one notice that the network now needs presets shared, answered "not now" (ruleNotice; switching on answers it
	// too, by being on)
	mux.HandleFunc("POST /api/network/told", own(func(w http.ResponseWriter, r *http.Request, n *network) {
		if err := h.setNetSetting(map[string]any{"net_rule_told": true}); err != nil {
			fail(w, 500, "%v", err)
			return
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
		patch = sharingRule(h.settings.get(), patch)
		patch["net_choice_at"] = time.Now().UTC() // (the player's choice, made here: netchoice.go)
		if err := h.setNetSetting(patch); err != nil {
			fail(w, 500, "%v", err)
			return
		}
		if off, _ := patch["network_off"].(bool); off {
			// the last of what is shared switched off: out of the network altogether (sharingRule)
			n.letGoUnshared()
			n.leaveSaying()
			h.choiceMade()
			writeJSON(w, 200, n.status())
			return
		}
		n.scanLibrary()
		n.helloChanged()     // (the members hear what is shared now, at the next round)
		h.peers.wantsFresh() // (what was asked for on pung.live and could not be taken while this was off: asked for again now)
		h.choiceMade()
		writeJSON(w, 200, n.status())
	}))

	// what pung.live's word that a thing comes down did here: the copies set aside, and the player's own things
	// that are no longer offered (netdown.go)
	mux.HandleFunc("GET /api/network/recalled", need(func(w http.ResponseWriter, r *http.Request, n *network) {
		writeJSON(w, 200, n.recalledList())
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
		// (asked of pung.live at once: the name is the account's, and the field says whether it took)
		n.rename(r.Context(), in.Nick)
		writeJSON(w, 200, n.status())
	}))

	// this deployment seeds the registry's pack (what pung.live runs)
	mux.HandleFunc("POST /api/network/seed", own(func(w http.ResponseWriter, r *http.Request, n *network) {
		var in struct {
			Seed bool `json:"seed"`
		}
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) //nolint:errcheck
		if in.Seed && onMove {
			fail(w, 400, "a Move holds no catalog: Schwung installs its instruments")
			return
		}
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
		// (a path is made of these below: the mux admits one segment each,
		// and this says so in one place rather than leaning on it)
		if (kind != "stack" && kind != "preset") || !validSHA(id) {
			fail(w, 400, "a stack or a preset, by its checksum")
			return
		}
		name, err := n.adopt(kind, id)
		if err != nil {
			fail(w, 400, "%v", err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "name": name, "network": n.status()})
	}))

	mux.HandleFunc("DELETE /api/network/incoming/{kind}/{id}", own(func(w http.ResponseWriter, r *http.Request, n *network) {
		n.dropIncoming(r.PathValue("kind"), strings.ToLower(r.PathValue("id")))
		writeJSON(w, 200, n.status())
	}))
}

// setNetSetting: a few of Pung's settings at once, kept as settings are
// sharingRule: the network's switch and its two options are one setting seen from three sides, on every deployment
// and from every page that changes them (the owner, 2026-12-20: "if the presets option is getting disabled, also the
// main option is getting disabled - this is an imperative for all deployment options"; "Presets must be shared to
// participate in the global network - not just stacks"). The network is on exactly while presets are shared (netOff):
//   - the network on: presets and stacks on with it (the owner, 2026-12-01: "auto selected - user can uncheck them");
//   - the network off: presets and stacks off with it;
//   - presets off: the network off, and stacks with it (there are no stacks shared outside the network);
//   - presets on, or stacks on, while the network is off: the network on, with presets (stacks need them);
//   - stacks off: only stacks.
//
// A patch is given back with what follows from it added; a patch that says nothing of these is given back as it is.
func sharingRule(now settings, patch map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range patch {
		out[k] = v
	}
	in, out1 := func() { out["network_off"], out["network_on"], out["share_presets"] = false, true, true },
		func() {
			out["network_off"], out["network_on"], out["share_presets"], out["share_stacks"] = true, false, false, false
		}
	if on, ok := out["network_on"].(bool); ok {
		if on {
			in()
			out["share_stacks"] = true
		} else {
			out1()
		}
		return out
	}
	if off, ok := out["network_off"].(bool); ok && off {
		out1()
		return out
	}
	if p, ok := out["share_presets"].(bool); ok {
		if !p {
			out1()
			return out
		}
		in()
	}
	if st, ok := out["share_stacks"].(bool); ok && st && (netOff(now) || !now.SharePresets) {
		in()
	}
	return out
}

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
