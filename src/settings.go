package main

// settings.go: Pung's own settings, a small JSON file in its data folder,
// changed from the web page (GET/POST /api/settings).

import (
	"encoding/json"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type settings struct {
	// TouchCard: the large detail card over three columns when an encoder is
	// touched or turned. Move needs it (its whole screen is one small LCD);
	// on the Push every encoder has a 120-pixel column of its own, and the
	// touched one shows the range, the neighbouring options and the fine
	// mode in place (view.go, drawCell). Off unless asked for.
	TouchCard bool `json:"touch_card"`
	// OldPushLook: the Push's own display as it was before the new look (pushlook.go), its rows, its wheel and its buttons. The new look is
	// what a Push shows unless its player says so here (the owner, 2026-12-26: "also make the new ux look the default"); it acts with
	// the next frame.
	OldPushLook bool `json:"old_push_look,omitempty"`
	// EncoderAcceleration: a Push's encoder turned fast covers more of a value, and leaves out entries of a long list (encfeel.go). Off
	// unless its player says so (the owner, 2026-12-29: "make the recent encoder acceleration optional and turn it off by default"); it
	// acts with the next turn.
	EncoderAcceleration bool `json:"encoder_acceleration,omitempty"`
	// RunInBackground: the Pung app on an iPad or an Android device plays on while another app is in front or the screen is
	// off (the owner, 2026-12-22: a switch in Setup, off unless asked for). Off, it falls silent as its player leaves it and
	// spends nothing. The app reads it as it is left (ios/app/PungApp.swift, android's PungApp.kt); a rack in a host is the
	// host's to play, whatever stands here.
	RunInBackground bool `json:"run_in_background,omitempty"`
	// NoLiveWrappers: on a computer, Pung does not write its instruments as Max for Live devices into
	// Live's User Library (livewrap.go). Written unless the player says no (a Live without Max for Live
	// lists them and cannot load them).
	NoLiveWrappers bool `json:"no_live_wrappers,omitempty"`
	// CatalogURL: where the Modules page reads the module catalog; empty:
	// the one that came with Pung (modmgr.go)
	CatalogURL string `json:"catalog_url,omitempty"`
	// OwnPackOnly: only the modules that came with this Pung; pung.live is
	// never asked for a newer pack (modpack.go)
	OwnPackOnly bool `json:"own_pack_only,omitempty"`
	// NoPeerSync: this deployment does not synchronize with its player's
	// other deployments (peers.go), though it is registered with them. Off
	// unless the player says so on Pung's own page; pung.live cannot change it.
	NoPeerSync bool `json:"no_peer_sync,omitempty"`
	// MoveSetsOff: a Move's Set opened in Live is not completed with its Schwung slots by itself
	// (moveinlive.go); Pung's page still offers it. On unless the player says no.
	MoveSetsOff bool `json:"move_sets_off,omitempty"`
	// MoveSetsReplace: on a Move, how its Sets come into Live (the owner, 2026-12-09: "instead of creating a new track
	// overriding the device of the associated live track - this must be an option/setting on the pung for move
	// deployment side"): a slot's Pung devices in place of the Move's own instrument on the track that played it,
	// else on a track of their own beside it. Written into every companion (movecompanion.go), so every Pung
	// beside Live does it the Move's way.
	MoveSetsReplace bool `json:"move_sets_replace,omitempty"`

	// The open instrument network (network.go, docs/OPEN-NETWORK.md): the
	// tier between the deployments of different players.
	//
	// NetworkOff: this deployment stays out of the network although its
	// player is signed in. The network is ON by itself for a deployment
	// that is in an account (the owner, 2026-11-30: "the outer circle is
	// auto on for modules for signed users"), and this is how a player
	// says no. A deployment that is in no account is in no network either,
	// and asks pung.live nothing.
	NetworkOff bool `json:"network_off,omitempty"`
	// NetworkOn: the player's yes on a Move, where the network is NOT on by itself (docs/PUNG-MOVE.md: "the outer
	// circle: off on the Move unless its player switches the network on"; until 2026-12-09 the code put a Move in it
	// with the account, and asked the router for a port: the review, S3). A yes to sharing presets or stacks is a
	// yes too (netOff).
	NetworkOn bool `json:"network_on,omitempty"`
	// ShareStacks, SharePresets: the player's word on the two that are not
	// modules. Each one is both ways or neither: what is not offered is not
	// asked for and is refused where another asks (netproto.go).
	ShareStacks  bool `json:"share_stacks,omitempty"`
	SharePresets bool `json:"share_presets,omitempty"`
	// NetRuleTold: the player has read (or answered) the one notice that the network now needs their presets shared
	// (2026-12-20: presets are the price of the network; a Pung that was in it by itself with nothing ticked is out
	// from the release that carries the rule, and says so once: network.go, ruleNotice)
	NetRuleTold bool `json:"net_rule_told,omitempty"`
	// NetChoiceAt: when the player's network choice this Pung plays by was made (netchoice.go: the choice is the
	// player's, kept in their account; the newer one wins on every Pung of theirs). Zero: never made since then
	NetChoiceAt time.Time `json:"net_choice_at,omitempty"`
	// SyncChoiceAt: when the player's word on keeping their Pungs in step (NoPeerSync) was made (netchoice.go)
	SyncChoiceAt time.Time `json:"sync_choice_at,omitempty"`
	// ShareFactory: this deployment also names the FACTORY presets it has
	// seen - as references, never as files (netfactory.go). Off by
	// default, and never for a module whose files are its player's own.
	ShareFactory bool `json:"share_factory,omitempty"`
	// NetSeed: this deployment seeds the registry's pack - it holds every
	// package and keeps them all. What pung.live runs as a member of the
	// network like any other.
	NetSeed bool `json:"net_seed,omitempty"`
	// NetSeedMB: a seeder's ceiling for the packages it holds (0: none). Over
	// it, the packs of the past go first, the oldest first; the current pack
	// of every platform is always held (netseed.go)
	NetSeedMB int `json:"net_seed_mb,omitempty"`
	// NetStoreMB: what the package store may use (0: the default, 1 GB)
	NetStoreMB int `json:"net_store_mb,omitempty"`
	// NetNoAuto: packages are not fetched before they are asked for. The
	// updates of what is installed here are pre-fetched otherwise, so that
	// an update is there when the player presses it, and offline too.
	NetNoAuto bool `json:"net_no_auto,omitempty"`
}

type settingsStore struct {
	mu   sync.Mutex
	path string
	s    settings
}

func loadSettings(dataDir string) *settingsStore {
	st := &settingsStore{path: filepath.Join(dataDir, "settings.json")}
	if raw, err := os.ReadFile(st.path); err == nil {
		if err := json.Unmarshal(raw, &st.s); err != nil {
			log.Printf("settings: %s: %v (defaults)", st.path, err)
		}
	}
	return st
}

func (st *settingsStore) get() settings {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.s
}

// update applies a partial document (only the fields it names) and saves.
func (st *settingsStore) update(patch []byte) (settings, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	next := st.s
	if err := json.Unmarshal(patch, &next); err != nil {
		return st.s, err
	}
	raw, _ := json.MarshalIndent(next, "", "  ")
	tmp := st.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return st.s, err
	}
	if err := os.Rename(tmp, st.path); err != nil {
		return st.s, err
	}
	st.s = next
	return next, nil
}

func (h *Host) settingsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/settings", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "settings": h.settings.get()})
	})
	mux.HandleFunc("POST /api/settings", func(w http.ResponseWriter, r *http.Request) {
		var raw json.RawMessage
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&raw) != nil {
			fail(w, 400, "body must be a JSON object of settings")
			return
		}
		// pung.live changes the switches only: where modules come from is
		// decided on the Push's own page (a catalog named there is not signed)
		if siteOrigins[r.Header.Get("Origin")] {
			var got map[string]json.RawMessage
			if json.Unmarshal(raw, &got) != nil {
				fail(w, 400, "body must be a JSON object of settings")
				return
			}
			for k := range got {
				if !siteSettings[k] {
					fail(w, 403, "%s is changed on Pung's own page", k)
					return
				}
			}
		}
		// where instruments come from (a catalog named here is NOT signed: what it names is loaded into Pung, which runs
		// as root on a Push) is changed on the machine itself, never from the network or a browser: anybody on the
		// network, or a web page through DNS rebinding, could otherwise have had code run on a Push (the review of
		// 2026-12-09). Pung's own page never sets it; a test does, on the machine
		var keys map[string]json.RawMessage
		if json.Unmarshal(raw, &keys) == nil {
			if _, ok := keys["catalog_url"]; ok && !fromTheMachineItself(r) {
				fail(w, 403, "where instruments come from is changed on the machine itself")
				return
			}
		}
		s, err := h.settings.update(raw)
		if err != nil {
			fail(w, 400, "%v", err)
			return
		}
		// keeping the player's Pungs in step is the player's word, not this Pung's (netchoice.go): when it was said
		// here, and pung.live and the player's other Pungs hear it now
		if _, ok := keys["no_peer_sync"]; ok {
			if s2, err := h.settings.update(json.RawMessage(`{"sync_choice_at":"` + time.Now().UTC().Format(time.RFC3339Nano) + `"}`)); err == nil {
				s = s2
			}
			defer h.choiceMade()
		}
		if h.ui != nil {
			h.ui.redraw()
		}
		h.peersKick() // (the switch for synchronizing is one of them)
		writeJSON(w, 200, map[string]any{"ok": true, "settings": s})
	})
}

// fromTheMachineItself: a call from a program on this machine (127.0.0.1, no browser's Origin or Referer)
func fromTheMachineItself(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(host)
	return err == nil && ip != nil && ip.IsLoopback() && r.Header.Get("Origin") == "" && r.Header.Get("Referer") == ""
}
