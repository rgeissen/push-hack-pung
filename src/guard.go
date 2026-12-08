package main

// guard.go: who may ask Pung to change something.
//
// Pung answers without a password: on a Push it is an instrument on a home
// network, on a Mac it answers that Mac alone. A browser is the way round
// both: any page a player has open, from anywhere, can have their browser
// send a request to an address on the home network or on the computer itself.
// It cannot read the answer (sitecors.go says who may), but a request that
// changes something has done so by then: a setting, a module installed.
//
// So a request that changes something is taken from a browser only when the
// page that sends it is Pung's own (the page's address is the one the request
// was sent to) or pung.live making one of the calls it may make. A browser
// always says which page sends such a request (Origin); what is not a browser
// (the Pung Installer, a script, the plugin) says nothing and is answered as
// before.
//
// On a Mac a second door is closed: a page that has its own name point at
// 127.0.0.1 looks like Pung's own page to the rule above, so Pung answers
// only to the names of the computer itself there.

import (
	"net"
	"net/http"
	"net/url"
	"strings"
)

// ownHost: the names a Mac's Pung answers to
func ownHost(host string) bool {
	h := host
	if hh, _, err := net.SplitHostPort(host); err == nil {
		h = hh
	}
	h = strings.Trim(h, "[]")
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// changes: the request asks for more than an answer
func changes(method string) bool {
	return method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions
}

// foreign: the request comes from a page that is not Pung's own
func foreign(r *http.Request) bool {
	if o := r.Header.Get("Origin"); o != "" {
		u, err := url.Parse(o)
		return err != nil || u.Host == "" || !strings.EqualFold(u.Host, r.Host)
	}
	// (no Origin: not a browser, or a browser's own page; one that says the
	// request crosses sites is believed)
	return r.Header.Get("Sec-Fetch-Site") == "cross-site"
}

func guarded(r *http.Request, loopback bool) (int, string) {
	if loopback && !ownHost(r.Host) {
		return http.StatusForbidden, "Pung answers this computer only"
	}
	if changes(r.Method) && foreign(r) {
		if siteOrigins[r.Header.Get("Origin")] && siteCall(r.Method, r.URL.Path) {
			return 0, ""
		}
		if schwungOrigin(r) && schwungCall(r.Method, r.URL.Path) {
			return 0, ""
		}
		return http.StatusForbidden, "this page may not change anything in Pung"
	}
	return 0, ""
}

// withGuard: see above
func withGuard(next http.Handler) http.Handler { return withGuardAt(loopbackOnly, next) }

// withGuardAt: the guard, for a door that answers the computer itself
// (loopback) or the home network (a computer's page there: pagehome.go,
// behind a door of its own that lets in its player's browsers alone)
func withGuardAt(loopback bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if code, why := guarded(r, loopback); code != 0 {
			http.Error(w, why, code)
			return
		}
		next.ServeHTTP(w, r)
	})
}
