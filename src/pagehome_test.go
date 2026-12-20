package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// ticketFor: what pung.live's account service signs for a browser signed in to account (site/account)
func ticketFor(t *testing.T, key ed25519.PrivateKey, context, account, deployment string, issued time.Time, life time.Duration) (string, string) {
	t.Helper()
	raw, _ := json.Marshal(pageTicket{V: 1, Account: account, Deployment: deployment, Issued: issued, Expires: issued.Add(life)})
	sig := ed25519.Sign(key, append([]byte(context), raw...))
	return base64.RawURLEncoding.EncodeToString(raw), base64.RawURLEncoding.EncodeToString(sig)
}

// A computer's page on the home network lets in a browser pung.live vouches
// for (signed in to the account this Pung is in), and nobody else: a guest
// on the network, a ticket for another account or another deployment, one
// that ran out, one used before, a grant's signature passed off as a
// ticket's. Reads pung.live's own pages make stay open, as on a Push.
func TestAComputersPageOnTheHomeNetworkIsItsPlayersAlone(t *testing.T) {
	peerWorld(t)
	now := time.Date(2026, 12, 4, 18, 0, 0, 0, time.UTC)
	account := "account-of-the-player"
	page := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "the page") })
	door := &homeAccess{sessions: loadPageSessions(t.TempDir()), next: page, now: func() time.Time { return now },
		self: func() (string, string, string) { return "fp-of-this-pc", account, "winmini" }}
	ask := func(method, url string, hdr map[string]string, cookie string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, url, nil)
		r.RemoteAddr = "192.168.1.40:51000"
		for k, v := range hdr {
			r.Header.Set(k, v)
		}
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: pageCookie, Value: cookie})
		}
		w := httptest.NewRecorder()
		door.ServeHTTP(w, r)
		return w
	}
	html := map[string]string{"Accept": "text/html"}
	site := map[string]string{"Origin": "https://pung.live"}

	// a guest
	if w := ask("GET", "/", html, ""); w.Code != 401 || !strings.Contains(w.Body.String(), "pung.live") {
		t.Errorf("a guest's browser: %d %q", w.Code, w.Body.String())
	}
	if w := ask("POST", "/api/catalog/braids/install", nil, ""); w.Code != 401 {
		t.Errorf("a guest's install: %d", w.Code)
	}
	if w := ask("GET", "/api/status", nil, ""); w.Code != 401 {
		t.Errorf("a guest's read with no page behind it: %d", w.Code)
	}
	// pung.live's own reads, as a Push answers them
	if w := ask("GET", "/api/status", site, ""); w.Code != 200 {
		t.Errorf("pung.live's read of how it stands: %d", w.Code)
	}
	if w := ask("POST", "/api/peers/register", site, ""); w.Code != 401 {
		t.Errorf("pung.live's register from another machine, with no ticket: %d", w.Code)
	}

	// tickets that must not open it
	for _, c := range []struct {
		what              string
		context, acc, dep string
		issued            time.Time
		life              time.Duration
	}{
		{"another account", pageTicketContext, "account-of-a-guest", "fp-of-this-pc", now, 2 * time.Minute},
		{"another deployment", pageTicketContext, account, "fp-of-another", now, 2 * time.Minute},
		{"run out", pageTicketContext, account, "fp-of-this-pc", now.Add(-5 * time.Minute), 2 * time.Minute},
		{"good for too long", pageTicketContext, account, "fp-of-this-pc", now, time.Hour},
		{"a grant's signature", grantContext, account, "fp-of-this-pc", now, 2 * time.Minute},
	} {
		pt, ps := ticketFor(t, peerWorldKey, c.context, c.acc, c.dep, c.issued, c.life)
		if w := ask("GET", "/?pt="+pt+"&ps="+ps, html, ""); w.Code != 401 || len(w.Result().Cookies()) != 0 {
			t.Errorf("a ticket for %s opened it: %d", c.what, w.Code)
		}
	}
	_, otherKey, _ := ed25519.GenerateKey(nil)
	pt, ps := ticketFor(t, otherKey, pageTicketContext, account, "fp-of-this-pc", now, 2*time.Minute)
	if w := ask("GET", "/?pt="+pt+"&ps="+ps, html, ""); w.Code != 401 {
		t.Errorf("a ticket somebody else signed opened it: %d", w.Code)
	}

	// pung.live's ticket for this account and this deployment: in, once
	pt, ps = ticketFor(t, peerWorldKey, pageTicketContext, account, "fp-of-this-pc", now, 2*time.Minute)
	w := ask("GET", "/?view=setup&pt="+pt+"&ps="+ps, html, "")
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/?view=setup" {
		t.Fatalf("pung.live's ticket: %d to %q", w.Code, w.Header().Get("Location"))
	}
	var cookie string
	for _, c := range w.Result().Cookies() {
		if c.Name == pageCookie && c.HttpOnly {
			cookie = c.Value
		}
	}
	if cookie == "" {
		t.Fatalf("no cookie for the browser let in")
	}
	if w := ask("GET", "/", html, cookie); w.Code != 200 || w.Body.String() != "the page" {
		t.Errorf("the browser let in: %d %q", w.Code, w.Body.String())
	}
	if w := ask("GET", "/?pt="+pt+"&ps="+ps, html, ""); w.Code != 401 {
		t.Errorf("the same ticket again (seen on the network, say): %d", w.Code)
	}
	if w := ask("GET", "/", html, cookie+"x"); w.Code != 401 {
		t.Errorf("a cookie made up: %d", w.Code)
	}
	// kept over a restart of Pung (the cookie's hash, not the cookie)
	again := loadPageSessions(door.sessions.path[:len(door.sessions.path)-len("/peer/page-sessions.json")])
	if !again.in(cookie, account, now) {
		t.Errorf("the browser let in is forgotten over a restart")
	}
	if b, _ := json.Marshal(again); strings.Contains(string(b), cookie) {
		t.Errorf("the cookie itself is kept on disk")
	}
	// the computer moved to another account: the browser is a guest there
	account = "account-of-someone-else"
	if w := ask("GET", "/", html, cookie); w.Code != 401 {
		t.Errorf("a browser of the old account in the new one's computer: %d", w.Code)
	}
	// in no account: not answered on the home network at all
	account = ""
	if w := ask("GET", "/", html, cookie); w.Code != 403 {
		t.Errorf("a computer in no account answered on the home network: %d", w.Code)
	}
}

// The door is open where the computer is in an account and at home, and
// shut when it is carried away or taken out.
func TestAComputersPageIsOnTheHomeNetworkOnlyAtHomeInAnAccount(t *testing.T) {
	peerWorld(t)
	was := homeAddrs
	defer func() { homeAddrs = was; where.Store("") }()
	homeAddrs = func(ranges []*net.IPNet) []string {
		if len(ranges) == 0 {
			return nil
		}
		return []string{"127.0.0.1"} // (the test's home is the loopback network)
	}
	wasEvery := pageGateEvery
	pageGateEvery = 40 * time.Millisecond
	defer func() { pageGateEvery = wasEvery }()

	where.Store(atHomeNet)
	a := newComputer(t, "Studio PC")
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	stop, gone := make(chan struct{}), make(chan struct{})
	defer func() { close(stop); <-gone }() // (the gate has ended before what it reads is put back above)
	go func() {
		defer close(gone)
		a.pl.pageGate(stop, port, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "page") }), nil)
	}()
	open := func() bool {
		c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 100*time.Millisecond)
		if err == nil {
			c.Close()
		}
		return err == nil
	}
	never(t, 200*time.Millisecond, "a computer in no account opened its page to the home network", open)
	b := newComputer(t, "Laptop")
	register(t, []*dep{a, b})
	eventually(t, "in an account and at home, its page is on the home network", open)
	where.Store("")
	eventually(t, "carried away, it is not", func() bool { return !open() })
	where.Store(atHomeNet)
	eventually(t, "home again, it is", open)
}
