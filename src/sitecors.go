package main

// sitecors.go: pung.live's Modules page (site/modules.html) talks to the Pung
// on the visitor's own Push, over their home network, the way Pung's own
// Modules page does: it reads the catalog with what is installed, installs and
// updates modules, and restarts Live once new ones wait for it; its Your Push
// page reads and changes Pung's settings, its Stacks page takes the stack
// a Pung device is playing and sends one (stacks.go), and its Deployments page
// registers a player's deployments with each other (peers.go). The browser
// asks the visitor first (Local Network Access, Chrome 142 and Firefox 151 on;
// the page fetches with targetAddressSpace "local"), and lets the page read
// Pung's answers only where Pung says pung.live may: here.
//
// Only those calls, and only for pung.live. Everything else keeps answering
// as before: a page from another site could always send a request to Pung on
// the home network (no answer to read), which is not new; what is new is that
// pung.live may read these few answers.

import (
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// sitePort: where pung.live's Modules page looks for Pung first
const sitePort = 7720

// siteOrigins: where the Modules page is served from
var siteOrigins = func() map[string]bool {
	m := map[string]bool{"https://pung.live": true, "https://www.pung.live": true}
	// a staging copy of the site names its own origin in Pung's environment
	// (PUNG_SITE_ORIGIN, as PUNG_PACK_URL names a staging pack): how the
	// site's pages are tried against a deployment before they are published
	for _, o := range strings.Split(os.Getenv("PUNG_SITE_ORIGIN"), ",") {
		if o = strings.TrimRight(strings.TrimSpace(o), "/"); strings.HasPrefix(o, "http://") || strings.HasPrefix(o, "https://") {
			m[o] = true
		}
	}
	return m
}()

// siteSettings: the settings pung.live may change (settings.go): switches,
// never an address Pung reads modules from
var siteSettings = map[string]bool{"touch_card": true, "own_pack_only": true}

// Between a player's deployments (peers.go): pung.live registers them with
// each other and does nothing more. Its page reads who a deployment is,
// tells it which deployments belong together or that one no longer does, and
// may read how the synchronizing stands. Files and their names go between the deployments
// themselves and never to pung.live or its page: what 0.6.8 let pung.live's
// page do for a day (list a deployment's files, read one, put one) is taken
// back.
func sitePeerCall(method, path string) bool {
	switch method {
	case http.MethodGet:
		return path == "/api/peers" || path == "/api/peers/identity"
	case http.MethodPost:
		// (and "ask pung.live now for what this account asked for": wants.go)
		return path == "/api/peers/register" || path == "/api/peers/dismiss" || path == "/api/wants/check"
	}
	return false
}

// The open instrument network (network.go): pung.live signs the grant that
// makes a deployment a member, so its page may hand one over and may read
// how the network stands there, to show it. It may not switch the network
// on, may not change what is shared, and never sees an item: those are the
// player's, on their deployment's own page (netapi.go refuses them from
// pung.live whatever this list says).
func siteNetCall(method, path string) bool {
	switch method {
	case http.MethodGet:
		return path == "/api/network"
	case http.MethodPost:
		return path == "/api/network/grant"
	}
	return false
}

// siteCall: a call pung.live's Modules page may make
func siteCall(method, path string) bool {
	if sitePeerCall(method, path) || siteNetCall(method, path) {
		return true
	}
	switch method {
	case http.MethodGet:
		if path == "/api/catalog" || path == "/api/status" || path == "/api/settings" || path == "/api/system" || path == "/api/stacks" || path == "/api/stack" {
			return true
		}
		// /api/stacks/playing/{n}: the stack a Pung device is playing (stacks.go)
		n := strings.TrimPrefix(path, "/api/stacks/playing/")
		return n != path && n != "" && strings.Trim(n, "0123456789") == ""
	case http.MethodPost:
		// the settings: Pung's own switches (Your Push on pung.live)
		// and a stack sent to this device, or one it should keep no longer (Stacks on pung.live)
		if path == "/api/catalog/update-all" || path == "/api/catalog/apply" || path == "/api/settings" ||
			path == "/api/stacks" || path == "/api/stacks/remove" || path == "/api/stack/check" {
			return true
		}
		// /api/catalog/{id}/install
		p := strings.Split(strings.TrimPrefix(path, "/api/catalog/"), "/")
		return strings.HasPrefix(path, "/api/catalog/") && len(p) == 2 && p[0] != "" && p[1] == "install"
	}
	return false
}

// schwungOrigin: on a Move, a page of Schwung's manager on the same Move (its Remote UI, and an instrument's own
// page in it): the same name as this Pung's, Schwung's port. Such a page may ask the network for its instrument's
// sounds and load one into a slot (schwungslots.go), and nothing else.
func schwungOrigin(r *http.Request) bool {
	if !onMove {
		return false
	}
	o := r.Header.Get("Origin")
	if o == "" {
		return false
	}
	u, err := url.Parse(o)
	if err != nil || u.Scheme != "http" || u.Port() != "7700" {
		return false
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return strings.EqualFold(u.Hostname(), strings.Trim(host, "[]"))
}

// schwungCall: what such a page may ask
func schwungCall(method, path string) bool {
	switch {
	case method == http.MethodGet:
		return path == "/api/network" || path == "/api/network/find" || path == "/api/schwung/slots"
	case method == http.MethodPost:
		return path == "/api/network/take" || path == "/api/schwung/load"
	}
	return false
}

// withSiteCORS: the answers pung.live may read, and its preflights (and, on a Move, Schwung's pages: schwungOrigin)
func withSiteCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if !siteOrigins[origin] && schwungOrigin(r) {
			method := r.Method
			pre := method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != ""
			if pre {
				method = r.Header.Get("Access-Control-Request-Method")
			}
			if schwungCall(method, r.URL.Path) {
				h := w.Header()
				h.Set("Access-Control-Allow-Origin", origin)
				h.Add("Vary", "Origin")
				if pre {
					h.Set("Access-Control-Allow-Methods", "GET, POST")
					h.Set("Access-Control-Allow-Headers", "Content-Type")
					h.Set("Access-Control-Max-Age", "600")
					w.WriteHeader(http.StatusNoContent)
					return
				}
			} else if pre {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		if !siteOrigins[origin] {
			next.ServeHTTP(w, r)
			return
		}
		method := r.Method
		pre := method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != ""
		if pre {
			method = r.Header.Get("Access-Control-Request-Method")
		}
		if !siteCall(method, r.URL.Path) {
			if pre {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		h := w.Header()
		h.Set("Access-Control-Allow-Origin", origin)
		h.Add("Vary", "Origin")
		// Chrome's earlier Private Network Access asked for this; harmless where nothing asks
		h.Set("Access-Control-Allow-Private-Network", "true")
		if pre {
			h.Set("Access-Control-Allow-Methods", "GET, POST")
			h.Set("Access-Control-Allow-Headers", "Content-Type")
			h.Set("Access-Control-Max-Age", "600")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
