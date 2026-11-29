package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGuard(t *testing.T) {
	req := func(method, host, path, origin, site string) *http.Request {
		r := httptest.NewRequest(method, "http://"+host+path, nil)
		r.Host = host
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if site != "" {
			r.Header.Set("Sec-Fetch-Site", site)
		}
		return r
	}
	for _, c := range []struct {
		name                            string
		method, host, path, origin, sfs string
		loopback, ok                    bool
	}{
		{"a script, no browser", "POST", "push.local:7720", "/api/settings", "", "", false, true},
		{"Pung's own page", "POST", "push.local:7720", "/api/settings", "http://push.local:7720", "same-origin", false, true},
		{"Pung's own page by address", "POST", "192.168.0.134:7720", "/api/devices/1/param", "http://192.168.0.134:7720", "", false, true},
		{"another page posts", "POST", "push.local:7720", "/api/settings", "https://evil.example", "cross-site", false, false},
		{"another page, a plain form", "POST", "push.local:7720", "/api/catalog/x/install", "http://evil.example", "", false, false},
		{"another page on the same host, other port", "POST", "push.local:7720", "/api/settings", "http://push.local:7701", "", false, false},
		{"an origin that is none", "POST", "push.local:7720", "/api/settings", "null", "", false, false},
		{"a browser that names no origin but says it crosses", "POST", "push.local:7720", "/api/settings", "", "cross-site", false, false},
		{"another page reads", "GET", "push.local:7720", "/api/status", "https://evil.example", "cross-site", false, true},
		{"pung.live, a call it may make", "POST", "push.local:7720", "/api/catalog/braids/install", "https://pung.live", "cross-site", false, true},
		{"pung.live, a call it may not", "POST", "push.local:7720", "/api/devices/1/param", "https://pung.live", "cross-site", false, false},
		{"a Mac, its own page", "POST", "127.0.0.1:7720", "/api/settings", "http://127.0.0.1:7720", "", true, true},
		{"a Mac, by name", "GET", "localhost:7720", "/", "", "", true, true},
		{"a Mac, the plugin's window", "POST", "127.0.0.1:7720", "/api/devices/3/window/input", "http://127.0.0.1:7720", "same-origin", true, true},
		{"a Mac, a name pointed at it", "GET", "evil.example:7720", "/api/status", "", "", true, false},
		{"a Mac, a name pointed at it, posting as its own page", "POST", "evil.example:7720", "/api/settings", "http://evil.example:7720", "same-origin", true, false},
		{"a Mac, pung.live", "POST", "127.0.0.1:7720", "/api/settings", "https://pung.live", "cross-site", true, true},
		{"a Mac, another page", "POST", "127.0.0.1:7720", "/api/settings", "https://evil.example", "cross-site", true, false},
		{"a Mac, IPv6", "GET", "[::1]:7720", "/api/status", "", "", true, true},
	} {
		code, _ := guarded(req(c.method, c.host, c.path, c.origin, c.sfs), c.loopback)
		if (code == 0) != c.ok {
			t.Errorf("%s: answered %v, want %v", c.name, code == 0, c.ok)
		}
	}
}
