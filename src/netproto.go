package main

// netproto.go: what two members of the network say to each other
// (docs/OPEN-NETWORK.md; network.go has the whole of it).
//
// The connection is the peer port's (peernet.go): TLS 1.3, both sides with
// their own certificate, nobody's signed by an authority. On the first tier
// the caller is looked up in the roster; here it is a stranger, so it says
// who it is with pung.live's network grant in a header of every request,
// and the grant is only good on a connection made with the certificate it
// names. A grant is checked against the key built into Pung, so answering a
// stranger needs no call to pung.live and works while pung.live is down.
//
// Everything is bounded: what a body may hold, how often a member may ask,
// how many may be served at once, how much one may take in an hour.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	netGrantHeader = "Pung-Net-Grant"
	netHelloMax    = 64 << 10
	netListMax     = 4 << 20
	netItemMax     = 6 << 20 // a stack or a preset; a preset that carries its sound (Vivace's preset_state) up to 4 MB
	netServeAtOnce = 4       // packages given out at the same time
	netTakeAtOnce  = 2       // packages taken at the same time
)

// (variables: the tests do not wait)
var (
	netAskEvery  = time.Minute // a member's share of requests is counted over this
	netAskBurst  = 120         // requests a member may make in that time
	netByteHour  = int64(8) << 30
	netDialWait  = 6 * time.Second
	netCallWait  = 30 * time.Second
	netFetchWait = 20 * time.Minute // a package may take this long
)

// ---- what is said ---------------------------------------------------------

// netHello: who I am and what I hold. Said when two members meet, and again
// when what it says has changed.
type netHello struct {
	Version string    `json:"version"`
	Nick    string    `json:"nick,omitempty"`
	Seeder  bool      `json:"seeder,omitempty"`
	Shares  netShares `json:"shares"`
	Pack    string    `json:"pack,omitempty"`  // the signed pack it holds, by generated_at
	Addrs   []string  `json:"addrs,omitempty"` // where else it can be reached
	Store   int       `json:"store,omitempty"` // how many packages it can hand on
	Kind    string    `json:"kind,omitempty"`  // push | mac (what it runs on, nothing of its player)
	// Platform: which pack its packages are of (packPlatform): a package is
	// asked of a member of the same kind only
	Platform string `json:"platform,omitempty"`
	// Platforms, Packs: a seeder's, of every platform it serves (netseed.go)
	Platforms []string          `json:"platforms,omitempty"`
	Packs     map[string]string `json:"packs,omitempty"`
}

// netLibraryItem: one stack or preset a member offers. What it says of it is
// what a page may show and nothing else: no path, no account, no file name
// of its player's.
type netLibraryItem struct {
	ID      string   `json:"id"`   // SHA-256 of its bytes: what it is, not where it is
	Kind    string   `json:"kind"` // stack | preset | collection
	Name    string   `json:"name"`
	Module  string   `json:"module,omitempty"` // what it is for (a preset), or what it leads with (a stack)
	Modules []string `json:"modules,omitempty"`
	// Bank: the bank its maker put it in. Empty where they named none, and
	// the index then files it under their account, so that every preset has
	// the three levels the owner asked for: module / bank / preset
	// (site/docs/INDEX.md).
	Bank string    `json:"bank,omitempty"`
	Size int64     `json:"size"`
	Made time.Time `json:"made,omitempty"`
	By   string    `json:"by,omitempty"` // the maker's nickname, their own word
	// Tags: the tags its MAKER GAVE IT THEMSELVES, and only those
	// (sndtags.go). What a deployment works out from a name and an
	// instrument does not travel: the receiver has the name and the
	// instrument too, and works it out again - so a worked-out tag is never
	// dressed as a person's word on the way over. (A rule that reads the
	// sound's own shape would have to travel, because only the maker's
	// deployment can read it; there is none yet.)
	Tags []string `json:"tags,omitempty"`
	// Count: how many presets a collection holds (collnet.go); nothing else has one
	Count int `json:"count,omitempty"`
}

type netLibrary struct {
	Items []netLibraryItem `json:"items"`
	More  bool             `json:"more,omitempty"`
}

// ---- answering a member ----------------------------------------------------

// netCaller: a member on the other end of a connection, once its grant has
// been read
type netCaller struct {
	id    string
	grant *netGrant
}

type netLimiter struct {
	mu    sync.Mutex
	asks  map[string]*netAsks
	serve chan struct{}
}

type netAsks struct {
	n     int
	since time.Time
	bytes int64
	hour  time.Time
}

func newNetLimiter() *netLimiter {
	return &netLimiter{asks: map[string]*netAsks{}, serve: make(chan struct{}, netServeAtOnce)}
}

// may: this member may ask again now
func (l *netLimiter) may(id string) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.asks[id]
	if a == nil {
		if len(l.asks) > 4096 {
			l.asks = map[string]*netAsks{} // (a day's strangers: counted afresh)
		}
		a = &netAsks{since: now, hour: now}
		l.asks[id] = a
	}
	if now.Sub(a.since) > netAskEvery {
		a.n, a.since = 0, now
	}
	a.n++
	return a.n <= netAskBurst
}

// retryIn: how long until this member's minute of asking ends
func (l *netLimiter) retryIn(id string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.asks[id]
	if a == nil {
		return 0
	}
	return time.Until(a.since.Add(netAskEvery))
}

// hourIn: how long until this member's hour of bytes ends
func (l *netLimiter) hourIn(id string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.asks[id]
	if a == nil {
		return 0
	}
	return time.Until(a.hour.Add(time.Hour))
}

func retrySeconds(d time.Duration) int {
	s := int((d + time.Second - 1) / time.Second)
	if s < 1 {
		s = 1
	}
	return s
}

// took: bytes a member has had from here in this hour
func (l *netLimiter) took(id string, n int64) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.asks[id]
	if a == nil {
		return true
	}
	if now.Sub(a.hour) > time.Hour {
		a.bytes, a.hour = 0, now
	}
	a.bytes += n
	return a.bytes <= netByteHour
}

func (n *network) limiter() *netLimiter {
	n.limOnce.Do(func() { n.lim = newNetLimiter() })
	return n.lim
}

// grantOf: the grant a request carries, checked, and checked to be the
// certificate's own. Anything else is nobody.
func (n *network) grantOf(r *http.Request) (*netCaller, error) {
	id := peerOf(r)
	if id == "" {
		return nil, errors.New("no certificate")
	}
	raw := r.Header.Get(netGrantHeader)
	parts := strings.SplitN(strings.TrimSpace(raw), ".", 2)
	if len(parts) != 2 || len(raw) > 8<<10 {
		return nil, errors.New("a member says who it is with pung.live's network grant")
	}
	g, err := readNetGrant(signedGrant{Grant: parts[0], Sig: parts[1]}, time.Now())
	if err != nil {
		return nil, err
	}
	if g.Member != id {
		// the grant is bound to the connection: holding someone else's is
		// worth nothing without their key
		return nil, errors.New("that grant is not this connection's")
	}
	return &netCaller{id: id, grant: g}, nil
}

// routes: what a member may ask of this one. Mounted on the peer port
// beside the first tier's (peerapi.go).
func (n *network) routes(mux *http.ServeMux) {
	member := func(f func(w http.ResponseWriter, r *http.Request, c *netCaller)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !n.live() {
				netFail(w, http.StatusServiceUnavailable, "this deployment is not in the network")
				return
			}
			c, err := n.grantOf(r)
			if err != nil {
				n.mu.Lock()
				n.stats.Refused++
				n.mu.Unlock()
				netFail(w, http.StatusForbidden, "%v", err)
				return
			}
			if !n.limiter().may(c.id) {
				// when its minute ends, so a taker waits for it and goes on (nettake.go)
				w.Header().Set("Retry-After", strconv.Itoa(retrySeconds(n.limiter().retryIn(c.id))))
				netFail(w, http.StatusTooManyRequests, "too many requests: try again in a minute")
				return
			}
			f(w, r, c)
		}
	}
	mux.HandleFunc("POST "+netProtocol+"/hello", member(n.answerHello))
	mux.HandleFunc("GET "+netProtocol+"/pack", member(n.answerPack))
	mux.HandleFunc("GET "+netProtocol+"/have", member(n.answerHave))
	mux.HandleFunc("GET "+netProtocol+"/package", member(n.answerPackage))
	mux.HandleFunc("POST "+netProtocol+"/find", member(n.answerFind))
	mux.HandleFunc("GET "+netProtocol+"/says", member(n.answerSays))
	mux.HandleFunc("POST "+netProtocol+"/says", member(n.answerTellSays))
	mux.HandleFunc("GET "+netProtocol+"/item", member(n.answerItem))
}

func netFail(w http.ResponseWriter, code int, format string, a ...any) {
	writeJSON(w, code, map[string]any{"ok": false, "error": fmt.Sprintf(format, a...)})
}

// hello: who this deployment is, for a member it talks to
// hello: what this deployment says of itself to any member. The home's own
// addresses are not in it: helloFor adds them for a member at the same home.
func (n *network) hello() netHello { return n.helloFor(nil) }

// helloFor: the hello for one member. Its home addresses go only to a member
// whose own address is at this home (review, 2026-12-01: every stranger was
// handed the home's private addresses, which the directory alone was meant
// to hand out, and only to the same home).
func (n *network) helloFor(callee *netMember) netHello {
	h := n.helloBase()
	if callee != nil && atHome(callee) {
		for _, a := range localAddrsFor(n.port) {
			if len(h.Addrs) >= 6 {
				break
			}
			h.Addrs = append(h.Addrs, a)
		}
	}
	return h
}

// atHome: one of its addresses is a private one this deployment can reach:
// the same home
func atHome(m *netMember) bool {
	for _, a := range m.Addrs {
		host, _, err := net.SplitHostPort(a)
		if err != nil {
			continue
		}
		if ip := net.ParseIP(host); ip != nil && ip.IsPrivate() && reachableFromHere(a) {
			return true
		}
	}
	return false
}

func (n *network) helloBase() netHello {
	packAt := ""
	if doc := n.signedPackDoc(); doc != nil {
		packAt = doc.GeneratedAt
	}
	held, _ := n.st.count()
	n.mu.Lock()
	addrs := []string{}
	if n.public != "" {
		addrs = append(addrs, n.public)
	}
	port := n.port
	n.mu.Unlock()
	// (where it answers on the network it is on - two members in one room -
	// is added by helloFor, for a member at this home only)
	_ = port
	says := buildVersion
	if v := n.asOf.Load(); v != nil {
		says = *v
	}
	return netHello{Version: says, Nick: n.nick(), Seeder: n.seeder(), Shares: n.shares(),
		Pack: packAt, Addrs: addrs, Store: held, Kind: here.Kind, Platform: n.platform(),
		Platforms: n.seedPlatforms(), Packs: n.seedPacksSaid()}
}

func (n *network) answerHello(w http.ResponseWriter, r *http.Request, c *netCaller) {
	var in netHello
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, netHelloMax)).Decode(&in) != nil {
		netFail(w, 400, "that is no hello")
		return
	}
	// a member that called here is worth knowing: it may be the one that has
	// what this deployment wants next, and it is checked like any other
	m := netMember{ID: c.id, Nick: c.grant.Nick, Account: c.grant.Account, Seeder: in.Seeder, Version: in.Version,
		Shares: in.Shares, Pack: in.Pack, Platform: in.Platform, Grant: signedGrant{},
		Platforms: orEmpty(in.Platforms), Packs: orNoPacks(in.Packs)}
	raw := r.Header.Get(netGrantHeader)
	if parts := strings.SplitN(raw, ".", 2); len(parts) == 2 {
		m.Grant = signedGrant{Grant: parts[0], Sig: parts[1]}
	}
	for _, a := range in.Addrs {
		m.Addrs = append(m.Addrs, a)
	}
	n.learn([]netMember{m})
	n.heard(c.id)
	// its own grant goes with the answer: the caller's copy of it may be
	// old (a member learned from the directory 25 days ago and not named
	// again), and the caller's learn() dropped every greeting under a grant
	// that had run out (review, 2026-12-01)
	sg, _ := n.heldGrant()
	writeJSON(w, 200, map[string]any{"ok": true, "hello": n.helloFor(n.memberByID(c.id)), "grant": sg})
}

// answerPack: the signed pack document this deployment holds. The signature
// goes with it: what the other side believes is Pung's pack key, not this
// deployment.
//
// ?platform= asks a seeder for another platform's (netseed.go); a member
// that names none, or this deployment's own, is given the one it goes by, or
// a seeder's newer copy of it.
func (n *network) answerPack(w http.ResponseWriter, r *http.Request, c *netCaller) {
	plat := strings.TrimSpace(r.URL.Query().Get("platform"))
	if plat == "" {
		plat = packPlatform
	}
	var raw, sig []byte
	var at string
	if plat == packPlatform {
		if own, osig, err := n.signedPack(); err == nil {
			if doc, perr := parsePack(own); perr == nil {
				raw, sig, at = own, osig, doc.GeneratedAt
			}
		}
	}
	if n.seeder() && seedPlatformOK(plat) {
		if p := n.seedCurrent(plat); p != nil && (raw == nil || packNewer(p.doc.GeneratedAt, at)) {
			raw, sig = p.raw, p.sig
		}
	}
	if raw == nil {
		netFail(w, 404, "this deployment holds no signed pack for %s", plat)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true,
		"pack": base64.StdEncoding.EncodeToString(raw), "sig": strings.TrimSpace(string(sig))})
}

func (n *network) answerHave(w http.ResponseWriter, r *http.Request, c *netCaller) {
	sha := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("sha")))
	if !validSHA(sha) {
		netFail(w, 400, "a package is asked for by its checksum")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "have": n.st.has(sha), "size": n.st.size(sha)})
}

// answerPackage: the bytes of a package this deployment holds. Resumable:
// a member that lost the connection asks for the rest.
func (n *network) answerPackage(w http.ResponseWriter, r *http.Request, c *netCaller) {
	sha := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("sha")))
	if !validSHA(sha) {
		netFail(w, 400, "a package is asked for by its checksum")
		return
	}
	if n.earnedSHA(sha) {
		// Pung's own: given only to a member that shares both, as it last
		// said hello (network.go, earned by sharing). What it said is its own claim,
		// bound to its certificate by its grant - a member that lied about
		// what it shares would be answered as it lied, and then refused by
		// every member it asked for an item (answerItem, the same check).
		if theirs := n.sharesOf(c.id); !(theirs.Stacks && theirs.Presets) {
			netFail(w, 403, "%s", whyNotGiven)
			return
		}
	}
	f, size, err := n.st.open(sha)
	if err != nil {
		netFail(w, 404, "this deployment does not hold that package")
		return
	}
	defer f.Close()
	if !n.limiter().took(c.id, size) {
		w.Header().Set("Retry-After", strconv.Itoa(retrySeconds(n.limiter().hourIn(c.id))))
		netFail(w, 429, "that is enough for this hour")
		return
	}
	select { // only so many at once: a Push is a musical instrument first
	case n.limiter().serve <- struct{}{}:
		defer func() { <-n.limiter().serve }()
	case <-r.Context().Done():
		return
	case <-time.After(20 * time.Second):
		netFail(w, 503, "it is giving out as much as it can: try again")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Accept-Ranges", "bytes")
	http.ServeContent(w, r, sha+".tar.gz", time.Time{}, f)
	n.note(netTransfer{Way: "out", Kind: "module", What: sha[:8], Who: who(n.memberByID(c.id)), Size: size})
}

// answerItem: one item's bytes. Browsing is open to every member
// (answerFind); taking needs the asker to share its own of that kind. A
// member that offers neither is given neither, which is the whole of the
// bargain.
func (n *network) answerItem(w http.ResponseWriter, r *http.Request, c *netCaller) {
	kind, id := r.URL.Query().Get("kind"), strings.ToLower(strings.TrimSpace(r.URL.Query().Get("id")))
	// an older Pung is told why in words it shows its player (a Pung of before 0.16.0 that asks for a preset was
	// told "not shared with a deployment that shares none", which is not what stands in its way: Kago, 2026-12-14)
	if m := n.memberByID(c.id); m != nil && m.Version != "" && !sharesAt(m.Version) {
		netFail(w, 403, "presets and stacks are shared with Pung "+netMinShare+" and later: update this Pung with the Pung Installer")
		return
	}
	mine, theirs := n.shares(), n.sharesOf(c.id)
	// (a collection is its presets: it goes where presets go)
	if (kind == "stack" && !(mine.Stacks && theirs.Stacks)) ||
		((kind == "preset" || kind == kindCollection) && !(mine.Presets && theirs.Presets)) {
		netFail(w, 403, "that is not shared with a deployment that shares none")
		return
	}
	if !validSHA(id) {
		netFail(w, 400, "an item is asked for by its checksum")
		return
	}
	raw, item, err := n.itemBytes(kind, id)
	if err != nil {
		netFail(w, 404, "this deployment does not hold that")
		return
	}
	if !n.limiter().took(c.id, int64(len(raw))) {
		w.Header().Set("Retry-After", strconv.Itoa(retrySeconds(n.limiter().hourIn(c.id))))
		netFail(w, 429, "that is enough for this hour")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	// who made it, in the holder's word: a member holding an object for its
	// maker (netlib.go, heldItems) hands on the maker's name with the bytes,
	// or whoever takes it from them names the holder (found 2026-12-08 by
	// TestThreeHoldersOneObject). A Pung before this reads no such header.
	if by := cleanNick(item.By); by != "" {
		w.Header().Set(netByHeader, url.QueryEscape(by))
	}
	w.Write(raw) //nolint:errcheck
	n.note(netTransfer{Way: "out", Kind: kind, What: item.Name, Who: who(n.memberByID(c.id)), Size: int64(len(raw))})
}

// answerSays: what this deployment has heard, for a member catching up.
// Browsing the network is open to every member: you see what you are
// missing, which is the whole of the bargain. Taking an item still needs
// the one asking to share theirs (answerItem).
func (n *network) answerSays(w http.ResponseWriter, r *http.Request, c *netCaller) {
	after, before := time.Time{}, time.Time{}
	if v := r.URL.Query().Get("after"); v != "" {
		if t, err := time.Parse(time.RFC3339Nano, v); err == nil {
			after = t
		}
	}
	if v := r.URL.Query().Get("before"); v != "" {
		if t, err := time.Parse(time.RFC3339Nano, v); err == nil {
			before = t
		}
	}
	says := n.index.since(after, before, saysPerCall)
	// the certifications travel with the sayings, so a member that cannot
	// reach pung.live still learns what it has certified, and a deployment
	// shows the same mark and the same default filter offline (netcert.go)
	writeJSON(w, 200, map[string]any{"ok": true, "says": says, "certs": n.certs.all(saysPerCall),
		"now": time.Now().UTC()})
}

// answerTellSays: a member hands over what it has heard (so a deployment
// that cannot be called is not a dead end in the gossip)
func (n *network) answerTellSays(w http.ResponseWriter, r *http.Request, c *netCaller) {
	var in struct {
		Says  []signedSay  `json:"says"`
		Certs []signedCert `json:"certs"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, netListMax)).Decode(&in) != nil {
		netFail(w, 400, "that is no list of sayings")
		return
	}
	took, now := 0, time.Now()
	for i, ss := range in.Says {
		if i >= saysPerCall {
			break
		}
		if n.index.take(ss, now) == nil {
			took++
		}
	}
	if took > 0 {
		n.index.save()
	}
	// a certification is pung.live's signature or it is nothing: whoever
	// hands it over is not asked to be trusted (netcert.go, readCert)
	certs := 0
	for i, sc := range in.Certs {
		if i >= saysPerCall {
			break
		}
		if n.certs.learn(sc) {
			certs++
		}
	}
	if certs > 0 {
		n.certs.save() // once for the batch (netcert.go)
	}
	writeJSON(w, 200, map[string]any{"ok": true, "took": took, "certs": certs})
}

// sharesOf: what a member said it offers, when it last said hello
func (n *network) sharesOf(id string) netShares {
	if m := n.memberByID(id); m != nil && sharesAt(m.Version) { // (a Pung before netMinShare shares nothing here)
		return m.Shares
	}
	return netShares{}
}

// ---- calling a member ------------------------------------------------------

// netCall: one request to a member, at the first of its addresses that
// answers. The connection is pinned to its fingerprint (peernet.go,
// clientTLS), so an address that answers with another certificate is not it.
//
// The body is bytes, not a reader, on purpose: each address is tried with a
// fresh copy. A reader consumed by the first attempt had nothing left for
// the second, which was then sent an empty body under a Content-Length that
// promised more, and the far side waited for the rest (found in review,
// 2026-11-30). GetBody lets the client itself re-send on a redirect or a
// broken keep-alive for the same reason.
func (n *network) netCall(ctx context.Context, m *netMember, method, path string, body []byte) (*http.Response, error) {
	sg, _ := n.heldGrant()
	if sg.Grant == "" {
		return nil, errors.New("this deployment is not a member")
	}
	var last error = errors.New("it does not answer")
	for _, a := range m.Addrs {
		req, err := http.NewRequestWithContext(ctx, method, "https://"+a+path, nil)
		if err != nil {
			continue
		}
		if body != nil {
			req.Body = io.NopCloser(bytes.NewReader(body))
			req.ContentLength = int64(len(body))
			req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }
			req.Header.Set("Content-Type", "application/json")
		}
		req.Header.Set(netGrantHeader, sg.Grant+"."+sg.Sig)
		req.Header.Set("User-Agent", "Pung/"+buildVersion)
		res, err := n.pn.client(m.ID).Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			last = err
			continue
		}
		if res.StatusCode >= 400 {
			raw, _ := io.ReadAll(io.LimitReader(res.Body, 8<<10))
			res.Body.Close()
			var e struct {
				Error string `json:"error"`
			}
			if json.Unmarshal(raw, &e) != nil || e.Error == "" {
				e.Error = "it answered " + strconv.Itoa(res.StatusCode)
			}
			ne := &netError{Code: res.StatusCode, Msg: e.Error}
			if s, err := strconv.Atoi(strings.TrimSpace(res.Header.Get("Retry-After"))); err == nil && s >= 0 && s <= 86400 {
				ne.Retry = time.Duration(s) * time.Second
			}
			return nil, ne
		}
		n.heard(m.ID)
		return res, nil
	}
	n.silent(m.ID)
	return nil, last
}

type netError struct {
	Code  int
	Msg   string
	Retry time.Duration // a refusal for now: when the member said to ask again (Retry-After)
}

func (e *netError) Error() string { return e.Msg }

// callItem: one item's bytes from a member. The bytes are the item: what
// comes back is summed where it is kept (keepIncoming), never trusted for
// what the member said it was.
func (n *network) callItem(ctx context.Context, m *netMember, kind, id string) ([]byte, error) {
	raw, _, err := n.callItemBy(ctx, m, kind, id)
	return raw, err
}

// netByHeader: who made an item, as its holder says (answerItem)
const netByHeader = "X-Pung-Made-By"

// callItemBy: an item's bytes, and who made it in its holder's word ("" where
// the holder says nothing: a Pung before 2026-12-08)
func (n *network) callItemBy(ctx context.Context, m *netMember, kind, id string) ([]byte, string, error) {
	if !sharesAt(m.Version) {
		return nil, "", errors.New("it runs a Pung from before " + netMinShare + ": nothing is taken from it")
	}
	c, cancel := context.WithTimeout(ctx, netCallWait)
	defer cancel()
	res, err := n.netCall(c, m, "GET", netProtocol+"/item?kind="+kind+"&id="+id, nil)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	raw, rerr := io.ReadAll(io.LimitReader(res.Body, netItemMax+1))
	if rerr != nil || len(raw) == 0 {
		return nil, "", errors.New("it stopped halfway")
	}
	if testItemTamper != nil {
		raw = testItemTamper(raw)
	}
	by := ""
	if v, err := url.QueryUnescape(res.Header.Get(netByHeader)); err == nil {
		by = cleanNick(v)
	}
	return raw, by, nil
}

// testItemTamper: a test's hand on what a holder answered, as a hostile
// holder would alter it (fetchItem must then take nothing). nil outside tests.
var testItemTamper func([]byte) []byte

func (n *network) callJSON(ctx context.Context, m *netMember, method, path string, in, out any) error {
	var body []byte
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = raw
	}
	res, err := n.netCall(ctx, m, method, path, body)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if out == nil {
		io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20)) //nolint:errcheck
		return nil
	}
	return json.NewDecoder(io.LimitReader(res.Body, netListMax)).Decode(out)
}

// greet: hello to a member, and what it answers
func (n *network) greet(ctx context.Context, m0 *netMember) (*netHello, error) {
	// a copy, taken under the lock: the network's loop rewrites a member's fields as it learns (learn), and the
	// greeting read them unguarded (a data race the race detector found in TestAPackageIsAskedOnlyOfItsOwnPlatform,
	// 2026-12-09)
	n.mu.Lock()
	mc := *m0
	n.mu.Unlock()
	m := &mc
	var out struct {
		Hello netHello    `json:"hello"`
		Grant signedGrant `json:"grant"`
	}
	if err := n.callJSON(ctx, m, "POST", netProtocol+"/hello", n.helloFor(m), &out); err != nil {
		return nil, err
	}
	grant := m.Grant
	if out.Grant.Grant != "" {
		grant = out.Grant // (its current one; learn() checks it as any)
	}
	up := netMember{ID: m.ID, Grant: grant, Nick: m.Nick, Account: m.Account, Version: out.Hello.Version,
		Seeder: out.Hello.Seeder, Shares: out.Hello.Shares, Pack: out.Hello.Pack, Addrs: m.Addrs,
		Platform: out.Hello.Platform, Platforms: orEmpty(out.Hello.Platforms), Packs: orNoPacks(out.Hello.Packs)}
	n.learn([]netMember{up})
	return &out.Hello, nil
}

// fetchPackage: a package from a member, into the store, summed as it
// arrives. What is returned is in the store and IS that package.
func (n *network) fetchPackage(ctx context.Context, m *netMember, sha string, size int64) error {
	ctx, cancel := context.WithTimeout(ctx, netFetchWait)
	defer cancel()
	res, err := n.netCall(ctx, m, "GET", netProtocol+"/package?sha="+sha, nil)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	got, err := n.st.take(sha, res.Body, size)
	if err != nil {
		return err
	}
	n.note(netTransfer{Way: "in", Kind: "module", What: sha[:8], Who: who(m), Size: got})
	return nil
}
