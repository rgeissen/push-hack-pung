package main

// peerapi.go: what this Pung's own page and pung.live may ask of the peer
// layer (peers.go has the whole of it).
//
// pung.live's part is the registration and nothing else: its Deployments
// page, with its player signed in, reads who a deployment is (identity) and
// hands it pung.live's grant and the other deployments (register), or says
// that one of them is taken out (dismiss).
// It may read how the synchronizing stands, to show it. It cannot switch it
// on or off, and it never sees a file's name.

import (
	"context"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// peerLayer: the three parts, as the Host holds them
type peerLayer struct {
	ctx    context.Context // the layer's life (startPeersOn): what it does in the background ends with it
	pair   pairState       // the code on the screen, while in no account (pair.go)
	h      *Host
	ps     *peerSet
	pn     *peerNet
	sync   *syncer
	srv    *http.Server // the peer port (nil: this Pung only calls)
	claims *claimStore  // which accounts somebody at this machine let in (peerclaim.go)
	stood  atomic.Bool  // pung.live has confirmed this deployment's standing since this start (peerstanding.go)
	// wantNow: a page said something is on its way to this account's Pungs: asked for now (wants.go)
	wantNow chan struct{}
	// wantAnew: the player changed what this Pung can take since it last asked: the next question says so (wants.go, wantsFresh)
	wantAnew atomic.Bool
	// bg: every goroutine of this layer that is not the syncer's own (the home gate, the standing and pairing checks,
	// the router's port): counted, so that a layer stopped (stop) has nothing of its left writing into its folder.
	// Uncounted, a deployment's background work outlived it in the tests and wrote into a folder being removed
	// (TestPeerPortAnswersThePlayersDeploymentsOnly failed now and then, 2026-12-09)
	bg   sync.WaitGroup
	reqs reqCount // the requests the peer port is answering now (stop waits for them, and only for them)
}

// reqCount: requests being answered, and whether the layer has stopped (then a request is refused at once). A
// WaitGroup would not do: a request accepted just before the port closed could add to it while stop already waits.
type reqCount struct {
	mu     sync.Mutex
	cond   *sync.Cond
	n      int
	closed bool
}

// counted: h, each request counted while it is answered (served: refused once the layer has stopped)
func (pl *peerLayer) counted(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := &pl.reqs
		c.mu.Lock()
		if c.closed {
			c.mu.Unlock()
			http.Error(w, "this deployment is stopping", http.StatusServiceUnavailable)
			return
		}
		c.n++
		c.mu.Unlock()
		defer func() {
			c.mu.Lock()
			c.n--
			if c.n == 0 && c.cond != nil {
				c.cond.Broadcast()
			}
			c.mu.Unlock()
		}()
		h.ServeHTTP(w, r)
	})
}

// waitRequests: no request taken from now on, and the ones being answered finished
func (pl *peerLayer) waitRequests() {
	c := &pl.reqs
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	if c.cond == nil {
		c.cond = sync.NewCond(&c.mu)
	}
	for c.n > 0 {
		c.cond.Wait()
	}
}

// background: f run for this layer, counted (bg)
func (pl *peerLayer) background(f func()) {
	pl.bg.Add(1)
	go func() {
		defer pl.bg.Done()
		f()
	}()
}

// stop: everything of this layer finished, once its context has ended: the port's requests answered to their end
// (a request still running wrote into the folder after the port was closed), the syncer, the network's loop and the
// background work
func (pl *peerLayer) stop() {
	if pl.srv != nil {
		pl.srv.Close() // (the port and its connections at once: a connection that has not asked anything yet kept
		// Shutdown waiting five seconds, as Go waits on such a connection; the requests themselves are waited for below)
	}
	pl.waitRequests()
	pl.sync.run.Wait()
	if pl.h != nil && pl.h.netw != nil {
		pl.h.netw.wait()
	}
	pl.bg.Wait()
}

// peersKick: the folders may have changed (see syncer.kick)
func (h *Host) peersKick() {
	if h != nil && h.peers != nil {
		h.peers.sync.kick()
	}
	// and what it offers other players has changed with it: they hear of it
	// in a few seconds as well (netloop.go, libraryChanged)
	if h != nil {
		h.netw.libraryChanged()
	}
}

// peersAdded: Pung put a file into a module's folder itself (see syncer.added)
func (h *Host) peersAdded(p string) {
	if h != nil && h.peers != nil {
		h.peers.sync.added(p)
	}
}

// netListen: net.Listen (a variable: a test sees where the peer layer listens)
var netListen = net.Listen

// peerListen: the port this Pung's peers reach it at: two above its page's,
// or, where that is taken, the one it found free before (kept, so that the
// peers find it there again). host: where it is tried ("": every network; a
// computer only looks for its number on 127.0.0.1, since a firewall asks the
// player about a program that listens on a network, even for a moment: on
// Windows at every first start, 2026-12-04; it opens the port where it is at
// home: homeGate)
func peerListen(dataDir string, pagePort int, host string) (net.Listener, int) {
	kept := filepath.Join(dataDir, "peer", "port")
	try := []int{pagePort + peerPortOffset}
	if raw, err := os.ReadFile(kept); err == nil {
		if n, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil && n > 1023 && n < 65536 {
			try = []int{n, pagePort + peerPortOffset}
		}
	}
	try = append(try, 0)
	for _, p := range try {
		ln, err := netListen("tcp", net.JoinHostPort(host, strconv.Itoa(p)))
		if err != nil {
			continue
		}
		got := ln.Addr().(*net.TCPAddr).Port
		if got != pagePort+peerPortOffset {
			writeFileAtomic(kept, []byte(strconv.Itoa(got)))
		} else {
			os.Remove(kept)
		}
		return ln, got
	}
	return nil, 0
}

// startPeers: the peer layer. A Push accepts its peers' calls always. A
// computer does only where it is at home (atHome: netid.go, peers.go): it is
// carried about, and elsewhere its port is not open at all. Without a grant
// neither does anything but hold its number.
func (h *Host) startPeers(ctx context.Context, pagePort int, homeOnly bool, inChildren func(net.Listener)) {
	host := ""
	if homeOnly {
		host = "127.0.0.1" // (only its number: closed below)
	}
	ln, port := peerListen(h.dataDir, pagePort, host)
	if inApp() && ln != nil {
		// an iPad only calls (docs/PUNG-IOS.md, 5a): it cannot know its home network as a computer does, an app is
		// not there to answer when iOS suspends it, and a port nobody may call spends nothing
		ln.Close()
		ln, port = nil, 0
	}
	if ln == nil {
		log.Printf("peers: no port for this deployment's peers: it calls them and is not called")
	}
	if homeOnly && ln != nil {
		ln.Close() // (the number is this Pung's; the port is opened where it is at home)
		ln = nil
	}
	if ln != nil && inChildren != nil {
		inChildren(ln)
	}
	if err := h.startPeersOn(ctx, ln, port); err != nil {
		log.Printf("peers: no identity for this deployment (%v): it synchronizes with none", err)
		if ln != nil {
			ln.Close()
		}
		return
	}
	if ln != nil {
		log.Printf("peers: on :%d for this player's other deployments", port)
	}
	if homeOnly && port > 0 {
		h.peers.background(func() { h.peers.homeGate(ctx, port, inChildren) })
	}
}

// peerGateEvery: how often a computer looks whether it is at home (a variable: the tests do not wait)
var peerGateEvery = 15 * time.Second

// homeGate: the peer port of a computer, open while it is registered with
// others and on a network it is at home on, and closed otherwise.
func (pl *peerLayer) homeGate(ctx context.Context, port int, inChildren func(net.Listener)) {
	pl.ps.mu.Lock()
	pl.ps.homeOnly = true
	pl.ps.mu.Unlock()
	var srv *http.Server
	look := func() {
		// at home, and either tier wants the port: this player's own
		// deployments, or the network (network.go)
		home := pl.ps.atHome()
		with := pl.ps.active() || (pl.h != nil && pl.h.netw != nil && pl.h.netw.live())
		want := ctx.Err() == nil && home && with
		switch {
		case want && srv == nil:
			ln, err := netListen("tcp", net.JoinHostPort("", strconv.Itoa(port)))
			if err != nil {
				return // (taken for the moment: looked at again)
			}
			if inChildren != nil {
				inChildren(ln)
			}
			srv = pl.pn.serve(ctx, &homeListener{Listener: ln, ps: pl.ps}, pl.counted(pl.h.peerHandler()))
			log.Printf("peers: at home: on :%d for this player's other deployments", port)
			pl.ps.keepSelf()
		case !want && srv != nil:
			srv.Close() // (its requests end with the layer's: serve)
			srv = nil
			switch {
			case ctx.Err() != nil:
				log.Printf("peers: the port is closed")
			case !home:
				log.Printf("peers: not at home: the port is closed")
			default:
				log.Printf("peers: registered with none (and not on the network): the port is closed")
			}
		}
	}
	kick := make(chan struct{}, 1)
	pl.ps.onRoster(func() {
		select {
		case kick <- struct{}{}:
		default:
		}
	})
	t := time.NewTicker(peerGateEvery)
	defer t.Stop()
	for {
		look()
		select {
		case <-ctx.Done():
			look()
			return
		case <-t.C:
		case <-kick:
		}
	}
}

// homeListener: only what arrives over a home network is taken (a computer
// on two networks at once answers on the one it is at home on)
type homeListener struct {
	net.Listener
	ps *peerSet
}

func (l *homeListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		if a, ok := c.LocalAddr().(*net.TCPAddr); ok {
			for _, n := range l.ps.homeRanges() {
				if n.Contains(a.IP) {
					return c, nil
				}
			}
		}
		c.Close()
	}
}

// startPeersOn: the layer, answering on ln (nil: it only calls)
func (h *Host) startPeersOn(ctx context.Context, ln net.Listener, port int) error {
	ps, err := loadPeerSet(h.dataDir, port)
	if err != nil {
		return err
	}
	pn := newPeerNet(ps)
	s := newSyncer(h, ps, pn)
	claims := newClaims(h.dataDir)
	// A deployment that is ALREADY in an account was put there by its
	// player, before there was anything to ask: that account is let in
	// (peerclaim.go). Without this, every Pung in the world would stand
	// there asking to be let into the account it has been happily
	// synchronizing with for weeks. Taken out and added again, it asks.
	if _, account, _ := ps.held(); account != "" && claims.none() {
		claims.wants(account, "")
		if a, ok := claims.allow(); ok {
			log.Printf("peers: the account this deployment already belongs to is let in (%s)", a[:min(8, len(a))])
		}
	}
	ps.allowed = claims.allows // (a grant of an account let in at the machine is taken: peers.go, takeGrantLocked)
	h.peers = &peerLayer{h: h, ps: ps, pn: pn, sync: s, claims: claims, wantNow: make(chan struct{}, 1), ctx: ctx}
	// the open instrument network answers on the same port, with an
	// authorization of its own: a stranger with pung.live's network grant
	// (network.go). One identity, one certificate, two tiers.
	h.netw = newNetwork(h, ps.id, pn, port)
	if ln != nil {
		h.peers.srv = pn.serve(ctx, ln, h.peers.counted(h.peerHandler()))
	}
	s.start(ctx)
	// being taken out of an account is a fact this deployment establishes
	// for itself, not a message it has to receive (peerstanding.go)
	h.peers.background(func() { h.peers.watchStanding(ctx) })
	h.peers.background(func() { h.peers.watchPair(ctx) })  // (the code on the screen, said to pung.live: pair.go)
	h.peers.background(func() { h.peers.watchWants(ctx) }) // (what its player asked for on pung.live: wants.go)
	go h.netw.run(ctx)
	h.peers.background(func() { h.netw.keepReachable(ctx) }) // a port from the router, where it gives one (portmap.go)
	return nil
}

// peerHandler: the peer port's routes - this player's own deployments
// (peersync.go) and the network's members (netproto.go).
func (h *Host) peerHandler() http.Handler {
	mux := http.NewServeMux()
	if h.netw != nil {
		h.netw.routes(mux)
	}
	peer := h.peers.sync.routes()
	mux.Handle("/", peer)
	return mux
}

// status: how it stands, for the pages
func (s *syncer) status() map[string]any {
	me := s.ps.self()
	in := s.ps.active()
	// (a computer away from home has its port closed: it does not listen there, whatever its entry says)
	listens := me.listens() && s.ps.answersHere()
	// registered: in an account WITH another of its Pungs (what "in step" can be about); in_account: in one at all. The
	// account's first Pung is in it alone, and is joined: the iPad's app took "registered" false for a failed join and
	// said "could not join (200)" to the owner, whose account had no other Pung (2026-12-20)
	out := map[string]any{"ok": true, "registered": in, "in_account": s.ps.registered(), "on": s.enabled(), "self": me, "listens": listens}
	if !in {
		return out
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	peers := []map[string]any{}
	for _, p := range s.ps.peers() {
		m := map[string]any{"id": p.ID, "name": p.Name, "kind": p.Kind, "listens": p.listens()}
		st := s.state[p.ID]
		switch {
		case !p.listens() && !listens:
			// neither can be called: a Push among the deployments carries between them
			m["state"] = "apart"
		case st == nil && p.listens():
			m["state"] = "reaching"
		case st == nil:
			m["state"] = "awaited" // it calls, and has not yet
		default:
			m["state"], m["left"] = st.State, st.Left
			if st.Detail != "" {
				m["detail"] = st.Detail
			}
			// a peer that calls and has not for longer than two waits is away
			if !p.listens() && time.Since(st.At) > 3*peerHold {
				m["state"] = "awaited"
			}
		}
		if at := s.ps.lastHeard(p.ID); !at.IsZero() {
			m["heard"] = at
		}
		peers = append(peers, m)
	}
	out["peers"] = peers
	out["files"] = len(s.files)
	if q := s.shortNow(); q != nil {
		out["short"] = q // (what stays away for want of room here)
	}
	if n := s.notPlaced(); n > 0 {
		out["unsaved"] = n // (what arrived and could not be written here)
	}
	if s.doing != nil {
		d := *s.doing
		out["doing"] = d
	}
	rec := []transfer{}
	for i := len(s.recent) - 1; i >= 0 && len(rec) < 12; i-- {
		rec = append(rec, s.recent[i])
	}
	out["recent"] = rec
	return out
}

func (h *Host) peerRoutes(mux *http.ServeMux) {
	need := func(f func(w http.ResponseWriter, r *http.Request, pl *peerLayer)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if h.peers == nil {
				fail(w, 503, "this deployment has no identity for its peers (see Pung's log)")
				return
			}
			f(w, r, h.peers)
		}
	}
	// how the synchronizing stands
	mux.HandleFunc("GET /api/peers", need(func(w http.ResponseWriter, r *http.Request, pl *peerLayer) {
		writeJSON(w, 200, pl.sync.status())
	}))
	// who this deployment is, for whoever registers it with the others
	mux.HandleFunc("GET /api/peers/identity", need(func(w http.ResponseWriter, r *http.Request, pl *peerLayer) {
		me := pl.ps.self()
		_, account, serial := pl.ps.held()
		// left: its player took it out on its own page; whoever registers does not put it back unasked
		e, has := pl.ps.entry(me.ID)
		writeJSON(w, 200, map[string]any{"ok": true, "id": me.ID, "name": me.Name, "kind": me.Kind, "addrs": me.Addrs, "port": me.Port, "version": buildVersion,
			"account": account, "serial": serial, "registers": len(grantSigners()) > 0, "left": has && e.Gone, "in": pl.ps.active(),
			"pair_code": pl.pairCode(), // (the code on the screen while in no account: pair.go; "" otherwise)
			"claim":     pl.claims.status()})
	}))
	// these deployments belong together (this one among them)
	mux.HandleFunc("POST /api/peers/register", need(func(w http.ResponseWriter, r *http.Request, pl *peerLayer) {
		var in struct {
			Deployments []peer      `json:"deployments"`
			Grant       signedGrant `json:"grant"`
			Name        string      `json:"name"`  // what the account calls itself, so the press knows who asks
			Again       bool        `json:"again"` // the player pressed to ask again after a question went unanswered
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&in) != nil || len(in.Deployments) < 1 {
			fail(w, 400, "pung.live's grant, and the deployments it names that are known: this one among them")
			return
		}
		// WHICH ACCOUNT IS THIS? A deployment is let into an account once,
		// by somebody at the machine (peerclaim.go). Until then the grant
		// is read and nothing else happens: no roster, no peers, no files.
		g, err := readGrant(in.Grant)
		if err != nil {
			fail(w, 403, "%v", err)
			return
		}
		// A COMPUTER'S OWN SIGN-IN IS THE PRESS. Its Pung answers that computer
		// alone (place_*.go), and of the pages a browser opens only pung.live's may
		// make this call (sitecors.go): pung.live's page, signed in, in a
		// browser on THIS computer, is somebody at this computer, which is all
		// the press on Pung's own page proved. Until 2026-12-04 the player was
		// asked to press there as well, and did not know to (the owner: "I was
		// expecting that amongst local devices we are auto-enabling the sharing
		// as soon you sign in"). A Push is not so: its page is on the home
		// network, where anybody's browser is, and its press stays on the Push
		// - for a Push that belongs to an account. One that belongs to none (new,
		// or taken out) joins with the first sign-in on its network as well (the
		// owner, 2026-12-04, of the Push: "this must be valid for all
		// devices", with the choice of how): moving it from an account into
		// another still takes the press on the Push.
		_, holder, _ := pl.ps.held()
		if letInBySignIn(r, holder == "" && pl.claims.none()) && !pl.claims.allows(g.Account) && !pl.claims.refusedLately(g.Account) {
			pl.claims.allowNow(g.Account)
			log.Printf("peers: let into an account by pung.live's page, signed in (this %s %s)", here.Name, map[bool]string{true: "is a computer: a sign-in on it is somebody at it", false: "belonged to no account"}[pressedHere()])
		}
		if !pl.claims.allows(g.Account) {
			st := pl.sync.status()
			if pl.claims.refusedLately(g.Account) {
				// said no to at the machine, lately: not asked again, and the
				// page is told so, so it stops asking too
				st["refused"] = true
				st["error"] = "Somebody at this deployment said no. It can be asked again in half an hour."
				writeJSON(w, 200, st)
				return
			}
			if !pl.claims.ask(g.Account, in.Name, in.Again) {
				// the question went unanswered at the machine: not raised again by the page's own sweep, and the
				// page is told so, with a press of its own to ask again
				st["lapsed"] = true
				st["error"] = "The question at the machine went unanswered. Ask again when somebody is there to answer it."
				writeJSON(w, 200, st)
				return
			}
			pl.h.claimArrived() // on a Push: the question comes to the screen by itself (claimview.go)
			st["pending"] = true
			st["claim"] = pl.claims.status()
			st["error"] = claimAsk(pl.h)
			writeJSON(w, 200, st)
			return
		}
		if err := pl.ps.register(in.Deployments, in.Grant); err != nil {
			fail(w, 403, "%v", err)
			return
		}
		// just let in: pung.live hears where it is and what it says of itself now, not at the next half hour (an
		// iPad's panel on Deployments is drawn from that alone: peerstanding.go, about)
		if ctx := pl.ctx; ctx != nil {
			pl.background(func() {
				select {
				case <-ctx.Done():
				case <-time.After(standingAfterJoin):
					pl.standingRound(ctx)
				}
			})
		}
		writeJSON(w, 200, pl.sync.status())
	}))
	// a page of pung.live says something is on its way to this account's Pungs: pung.live is asked now, not at
	// the next look (wants.go). The call carries nothing: what is taken is what the account's own list says.
	mux.HandleFunc("POST /api/wants/check", need(func(w http.ResponseWriter, r *http.Request, pl *peerLayer) {
		pl.wantsKick()
		writeJSON(w, 202, map[string]any{"ok": true})
	}))
	// one of them no longer does
	mux.HandleFunc("POST /api/peers/dismiss", need(func(w http.ResponseWriter, r *http.Request, pl *peerLayer) {
		var in struct {
			ID string `json:"id"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil || !validFingerprint(in.ID) {
			fail(w, 400, "the fingerprint of the deployment to take out")
			return
		}
		if in.ID == pl.ps.id.Fingerprint {
			// out of the account: it must be let in again before it can be
			// taken back, or the next sweep of the page that put it there
			// would quietly undo the taking out (peerclaim.go)
			_, account, _ := pl.ps.held()
			pl.claims.forget(account)
			pl.sync.farewell()
		} else {
			pl.ps.dismiss(in.ID)
		}
		writeJSON(w, 200, pl.sync.status())
	}))
	// this deployment takes itself out (its own page)
	mux.HandleFunc("POST /api/peers/leave", need(func(w http.ResponseWriter, r *http.Request, pl *peerLayer) {
		_, account, _ := pl.ps.held()
		pl.claims.forget(account) // (let in again before it can be taken back)
		pl.sync.farewell()
		writeJSON(w, 200, pl.sync.status())
	}))
	// somebody at this machine answers a claim. On a Mac this page is
	// answered on 127.0.0.1 and nowhere else, so the press is proof that
	// they are at it; on a Push the press is made on the Push itself and
	// this call is refused (peerclaim.go).
	mux.HandleFunc("POST /api/peers/claim", need(func(w http.ResponseWriter, r *http.Request, pl *peerLayer) {
		var in struct {
			Allow   bool   `json:"allow"`
			Account string `json:"account"` // the account the page showed: the one a yes is for
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil {
			fail(w, 400, "allow: true or false")
			return
		}
		if !pressedHere() || !fromThisMachine(r) { // (a computer's page on the home network: pagehome.go)
			fail(w, 403, "%s", claimAsk(pl.h))
			return
		}
		if !in.Allow {
			pl.claims.deny()
			writeJSON(w, 200, map[string]any{"ok": true, "claim": pl.claims.status()})
			return
		}
		if _, ok := pl.claims.allowAccount(in.Account); !ok {
			fail(w, 409, "nothing is waiting to be allowed")
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "claim": pl.claims.status()})
	}))
	// what its player took away here may come again (its own page only)
	// the app came to the front: the player's other Pungs are called now, not after the wait their silence had earned
	mux.HandleFunc("POST /api/peers/look", need(func(w http.ResponseWriter, r *http.Request, pl *peerLayer) {
		pl.sync.wakeUp()
		writeJSON(w, 200, pl.sync.status())
	}))
	mux.HandleFunc("POST /api/peers/again", need(func(w http.ResponseWriter, r *http.Request, pl *peerLayer) {
		pl.sync.again()
		writeJSON(w, 200, pl.sync.status())
	}))
}
