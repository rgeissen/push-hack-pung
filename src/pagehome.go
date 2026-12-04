package main

// pagehome.go: a computer's page on its player's home network.
//
// A Mac's or a PC's Pung answers its page on 127.0.0.1 alone (place_*.go):
// the page has no password, and on a computer whoever has it open is at that
// computer, which is what the sign-in that lets it into an account relies on
// (peerclaim.go). The owner (2026-12-04): its player's other machines should
// reach it as they reach a Push, with no switch of its own, since the
// deployments already synchronize.
//
// So, where the computer is in an account and at home (the peer port's own
// test, peers.go), the page is answered on its home addresses too, but only
// to a browser pung.live vouches for: one signed in to THAT account. pung.live
// signs a ticket naming the account and this deployment (its key, the
// grant's, under a context of its own), the browser arrives with it once,
// and is given a cookie that stands for it from then on. A guest on the home
// network has no ticket and is shown where to get one.
//
// What needs no ticket: the few reads pung.live's own pages make of a
// deployment (sitecors.go: what it is, how it stands, how its peers stand),
// as a Push answers them to anybody on its network. Nothing that changes
// anything. And a sign-in from another machine never lets this computer into
// an account, nor answers its question: those stay a press at the computer
// (fromThisMachine).

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// pageTicketContext stands before a ticket's bytes in what is signed: a
// grant's signature can never be read as a ticket, nor a ticket as a grant
const pageTicketContext = "pung-page-v1\n"

// pageTicket: pung.live's word that the browser carrying it is signed in to
// the account, and asked for this deployment's page
type pageTicket struct {
	V          int       `json:"v"`
	Account    string    `json:"account"`
	Deployment string    `json:"deployment"` // the certificate's fingerprint
	Issued     time.Time `json:"issued"`
	Expires    time.Time `json:"expires"`
}

// pageSessionFor: how long a browser let in stays in without a ticket
var pageSessionFor = 30 * 24 * time.Hour

const pageCookie = "pung_page"

var errTicket = errors.New("this page is opened from pung.live, signed in to the account this Pung belongs to")

// readTicket: a ticket as it arrives (base64 of its bytes, base64 of the
// signature), checked against pung.live's keys and read
func readTicket(t, s string, now time.Time) (*pageTicket, error) {
	raw, err := base64.RawURLEncoding.DecodeString(t)
	if err != nil || len(raw) == 0 || len(raw) > 2048 {
		return nil, errTicket
	}
	sig, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return nil, errTicket
	}
	msg := append([]byte(pageTicketContext), raw...)
	ok := false
	for _, k := range grantSigners() {
		if ed25519.Verify(k, msg, sig) {
			ok = true
			break
		}
	}
	if !ok {
		return nil, errTicket
	}
	var pt pageTicket
	if json.Unmarshal(raw, &pt) != nil || pt.V != 1 || pt.Account == "" || pt.Deployment == "" {
		return nil, errTicket
	}
	if now.After(pt.Expires) || pt.Issued.After(now.Add(5*time.Minute)) || pt.Expires.Sub(pt.Issued) > 10*time.Minute {
		return nil, errors.New("this link has run out: open the page from pung.live again")
	}
	return &pt, nil
}

// pageSessions: the browsers let in, by the hash of their cookie (the
// cookie itself is kept nowhere), each with the account it was let in for
type pageSessions struct {
	mu   sync.Mutex
	path string
	Of   map[string]pageSession `json:"sessions"`
	used map[string]time.Time   // tickets taken (each is taken once), until they run out
}

type pageSession struct {
	Account string    `json:"account"`
	Until   time.Time `json:"until"`
}

func loadPageSessions(dataDir string) *pageSessions {
	s := &pageSessions{Of: map[string]pageSession{}, used: map[string]time.Time{}}
	if dataDir != "" {
		s.path = filepath.Join(dataDir, "peer", "page-sessions.json")
		if b, err := os.ReadFile(s.path); err == nil {
			_ = json.Unmarshal(b, s)
			if s.Of == nil {
				s.Of = map[string]pageSession{}
			}
		}
	}
	return s
}

func cookieHash(c string) string { h := sha256.Sum256([]byte(c)); return hex.EncodeToString(h[:]) }

func (s *pageSessions) saveLocked() {
	if s.path == "" {
		return
	}
	if b, err := json.Marshal(s); err == nil {
		_ = os.MkdirAll(filepath.Dir(s.path), 0o700)
		_ = writeFileAtomic(s.path, b)
	}
}

// take: a ticket, once; a new cookie for it
func (s *pageSessions) take(pt *pageTicket, sig string, now time.Time) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, until := range s.used {
		if now.After(until) {
			delete(s.used, k)
		}
	}
	if _, seen := s.used[sig]; seen {
		return "", false
	}
	s.used[sig] = pt.Expires
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", false
	}
	c := base64.RawURLEncoding.EncodeToString(b[:])
	for k, v := range s.Of {
		if now.After(v.Until) {
			delete(s.Of, k)
		}
	}
	s.Of[cookieHash(c)] = pageSession{Account: pt.Account, Until: now.Add(pageSessionFor)}
	s.saveLocked()
	return c, true
}

// in: the cookie stands for a browser let in for this account
func (s *pageSessions) in(cookie, account string, now time.Time) bool {
	if cookie == "" || account == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.Of[cookieHash(cookie)]
	return ok && v.Account == account && now.Before(v.Until)
}

// homeAccess: the door of the page on the home network (see the head)
type homeAccess struct {
	sessions *pageSessions
	self     func() (id, account, name string) // who this deployment is, and the account it is in ("" none)
	next     http.Handler                      // the page, as on 127.0.0.1 but with the home's names
	now      func() time.Time
}

// siteRead: what pung.live's pages read of a deployment, open as on a Push
func siteRead(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodOptions && r.Method != http.MethodHead {
		return false
	}
	switch r.URL.Path {
	case "/api/status", "/api/system", "/api/peers", "/api/peers/identity", "/api/network":
		return siteOrigins[r.Header.Get("Origin")]
	}
	return false
}

func (a *homeAccess) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	now := a.now()
	id, account, name := a.self()
	if account == "" {
		http.Error(w, "this Pung belongs to no account: its page answers its own computer only", http.StatusForbidden)
		return
	}
	q := r.URL.Query()
	if t, s := q.Get("pt"), q.Get("ps"); t != "" && s != "" {
		pt, err := readTicket(t, s, now)
		if err == nil && (pt.Account != account || pt.Deployment != id) {
			err = errTicket
		}
		var c string
		if err == nil {
			var ok bool
			if c, ok = a.sessions.take(pt, s, now); !ok {
				err = errors.New("this link was used already: open the page from pung.live again")
			}
		}
		if err != nil {
			a.refuse(w, r, name, err.Error())
			return
		}
		http.SetCookie(w, &http.Cookie{Name: pageCookie, Value: c, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: int(pageSessionFor / time.Second)})
		q.Del("pt")
		q.Del("ps")
		to := r.URL.Path
		if e := q.Encode(); e != "" {
			to += "?" + e
		}
		log.Printf("page: a browser at %s was let in by pung.live, signed in to this %s's account", remoteHost(r), here.Name)
		http.Redirect(w, r, to, http.StatusSeeOther)
		return
	}
	if c, err := r.Cookie(pageCookie); err == nil && a.sessions.in(c.Value, account, now) {
		a.next.ServeHTTP(w, r)
		return
	}
	if siteRead(r) {
		a.next.ServeHTTP(w, r)
		return
	}
	a.refuse(w, r, name, "")
}

// refuse: a guest, or a link that did not hold. A browser is shown the way in.
func (a *homeAccess) refuse(w http.ResponseWriter, r *http.Request, name, why string) {
	if !strings.Contains(r.Header.Get("Accept"), "text/html") {
		http.Error(w, errTicket.Error(), http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusUnauthorized)
	if why == "" {
		why = "Its page opens on another computer for its own player only."
	}
	fmt.Fprintf(w, `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Pung · %[1]s</title>
<style>body{font:16px/1.5 system-ui,sans-serif;background:#111;color:#eee;display:grid;place-items:center;min-height:100vh;margin:0}main{max-width:30em;padding:2em}a{color:#ff7a1a}</style></head>
<body><main><h1>%[1]s</h1><p>%[2]s</p><p>Open it from <a href="https://pung.live/deployments.html">pung.live</a>, signed in to the account it belongs to: a press on it there brings you here.</p></main></body></html>`,
		html.EscapeString(name), html.EscapeString(why))
}

func remoteHost(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

// fromThisMachine: the request was made on this computer (its page on
// 127.0.0.1), not from another machine on the home network
func fromThisMachine(r *http.Request) bool {
	ip := net.ParseIP(remoteHost(r))
	return ip != nil && ip.IsLoopback()
}

// ---- the doors themselves ----------------------------------------------------------------

// pageGateEvery: how often the home addresses are looked at (a variable: the tests do not wait)
var pageGateEvery = 15 * time.Second

// homeAddrs: this machine's own addresses within the home networks it is on now
var homeAddrs = func(ranges []*net.IPNet) []string {
	var out []string
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	for _, a := range addrs {
		n, ok := a.(*net.IPNet)
		if !ok || n.IP.IsLoopback() {
			continue
		}
		for _, r := range ranges {
			if r.Contains(n.IP) {
				out = append(out, n.IP.String())
				break
			}
		}
	}
	return out
}

// pageGate: the page on each home address, open while this computer is in
// an account and at home, closed otherwise. Each address is a listener of its
// own: 127.0.0.1 is taken by the page already, and a second listener on every
// address at once is refused by some systems while it is.
func (pl *peerLayer) pageGate(stop <-chan struct{}, port int, page http.Handler, inChildren func(net.Listener)) {
	door := &homeAccess{sessions: loadPageSessions(pl.h.dataDir), next: page, now: time.Now,
		self: func() (string, string, string) {
			pl.ps.mu.Lock()
			defer pl.ps.mu.Unlock()
			acc := ""
			if pl.ps.grant != nil && pl.ps.inLocked() {
				acc = pl.ps.grant.Account
			}
			return pl.ps.id.Fingerprint, acc, machineName()
		}}
	open := map[string]*http.Server{}
	look := func(closing bool) {
		want := map[string]bool{}
		if !closing {
			if _, acc, _ := door.self(); acc != "" && pl.ps.atHome() {
				for _, a := range homeAddrs(pl.ps.homeRanges()) {
					want[a] = true
				}
			}
		}
		for a, srv := range open {
			if !want[a] {
				srv.Close()
				delete(open, a)
				log.Printf("page: no longer on %s", a)
			}
		}
		for a := range want {
			if open[a] != nil {
				continue
			}
			ln, err := netListen("tcp", net.JoinHostPort(a, strconv.Itoa(port)))
			if err != nil {
				continue // (looked at again)
			}
			if inChildren != nil {
				inChildren(ln)
			}
			srv := &http.Server{Handler: door, ReadHeaderTimeout: 5 * time.Second}
			go func() { _ = srv.Serve(ln) }()
			open[a] = srv
			log.Printf("page: on %s:%d for this player's other machines (signed in on pung.live)", a, port)
		}
	}
	kick := make(chan struct{}, 1)
	pl.ps.onRoster(func() {
		select {
		case kick <- struct{}{}:
		default:
		}
	})
	t := time.NewTicker(pageGateEvery)
	defer t.Stop()
	for {
		look(false)
		select {
		case <-stop:
			look(true)
			return
		case <-t.C:
		case <-kick:
		}
	}
}
