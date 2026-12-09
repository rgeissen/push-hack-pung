package main

// peernet.go: how two Pungs talk (peers.go has the whole of it).
//
// One connection, TLS 1.3, both sides with their own certificate. Neither
// certificate is signed by anyone: each side knows the other by the
// certificate's fingerprint, which the roster names. The one who calls
// accepts the one fingerprint it called; the one who answers looks the
// caller's up in its roster at every request. Nobody else on the network
// reads or changes what passes, and nobody else is answered.
//
// A Push listens (its page's port + 2), always. A computer's Pung listens on
// its own such port only on a network it is at home on (peerapi.go,
// homeGate): its page still answers that computer alone, and the peer port
// answers only certificates the grant names.
//
// Where a peer is found: at the address it last answered, at those it named
// itself, at those the roster names; and when it answers at none of them for
// a while (the router gave it another), by asking the machines of the home
// network one by one for that port and that fingerprint (sweep).

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

type peerNet struct {
	ps *peerSet

	mu      sync.Mutex
	clients map[string]*http.Client
	swept   map[string]time.Time
}

func newPeerNet(ps *peerSet) *peerNet {
	return &peerNet{ps: ps, clients: map[string]*http.Client{}, swept: map[string]time.Time{}}
}

// ---- answering -------------------------------------------------------------------------

// peerOf: who asks, by the certificate the connection was made with
func peerOf(r *http.Request) string {
	if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
		return ""
	}
	return fingerprintOf(r.TLS.PeerCertificates[0].Raw)
}

// serverTLS: any certificate may connect, and each request is then answered
// by who its certificate is. (Refusing at the connection would shut out a
// deployment that was registered while this one was off: it is the one that
// brings the roster that names it; peersync.go, exchange.)
func (pn *peerNet) serverTLS() *tls.Config {
	return &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{pn.ps.id.cert},
		ClientAuth:   tls.RequireAnyClientCert,
		NextProtos:   []string{"http/1.1"},
	}
}

// serve: the peer port, answered by h. Its requests live within ctx (the layer's): a long wait (/wait) ends when the
// layer does, and a layer stopping does not sit out each caller's wait (it took the tests' every stop five seconds)
func (pn *peerNet) serve(ctx context.Context, ln net.Listener, h http.Handler) *http.Server {
	// ReadTimeout bounds the request, body included: the largest thing a
	// caller sends here is a list of sayings (netproto.go, netListMax), and
	// files move the other way, by GET. Without it a caller could hold a
	// connection open with a body that never finishes. No WriteTimeout: a
	// package of hundreds of megabytes goes out on a Push's uplink at the
	// speed it has.
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 60 * time.Second,
		IdleTimeout: 2 * time.Minute, ErrorLog: log.New(discard{}, "", 0), BaseContext: func(net.Listener) context.Context { return ctx }}
	go func() { _ = srv.Serve(tls.NewListener(ln, pn.serverTLS())) }()
	return srv
}

// ---- calling ---------------------------------------------------------------------------

// clientTLS: a connection to the one peer with this fingerprint
func (pn *peerNet) clientTLS(id string) *tls.Config {
	return &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{pn.ps.id.cert},
		NextProtos:   []string{"http/1.1"},
		// no authority signed the peer's certificate: it is the certificate
		// itself that is checked, against the fingerprint the roster names
		InsecureSkipVerify: true, //nolint:gosec
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 || fingerprintOf(cs.PeerCertificates[0].Raw) != id {
				return errors.New("this is not the deployment that was asked for")
			}
			return nil
		},
	}
}

func (pn *peerNet) client(id string) *http.Client {
	pn.mu.Lock()
	defer pn.mu.Unlock()
	if c := pn.clients[id]; c != nil {
		return c
	}
	c := &http.Client{Transport: &http.Transport{
		Proxy:                 nil, // (the home network: never through a proxy)
		DialContext:           (&net.Dialer{Timeout: 4 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSClientConfig:       pn.clientTLS(id),
		TLSHandshakeTimeout:   6 * time.Second,
		ResponseHeaderTimeout: 90 * time.Second, // (a long wait answers within a minute: peersync.go)
		IdleConnTimeout:       2 * time.Minute,
		MaxIdleConnsPerHost:   2,
		MaxConnsPerHost:       4,
	}}
	pn.clients[id] = c
	return c
}

// forget: connections to peers the roster no longer names
func (pn *peerNet) forget() {
	pn.mu.Lock()
	defer pn.mu.Unlock()
	for id, c := range pn.clients {
		if !pn.ps.member(id) {
			c.CloseIdleConnections()
			delete(pn.clients, id)
		}
	}
}

var errPeerSilent = errors.New("it does not answer on the home network")

// peerError: what a peer answered when it did not do what was asked
type peerError struct {
	Code  int
	Msg   string
	Gone  *peer        // the roster's entry that says the caller was taken out, where the peer answered with it
	Grant *signedGrant // pung.live's newer grant, where the peer answered with it
	Have  *int64       // how much of a file it holds, where the offset it was sent at was not that
}

func (e *peerError) Error() string { return e.Msg }

// call: one request to a peer, at the first of its addresses that answers.
// body may be asked for again (another address); nil for none.
func (pn *peerNet) call(ctx context.Context, p peer, method, path string, hdr http.Header, body func() (io.Reader, int64)) (*http.Response, error) {
	if !p.listens() {
		return nil, errors.New("it accepts no connections")
	}
	var last error = errPeerSilent
	for _, a := range p.Addrs {
		req, err := http.NewRequestWithContext(ctx, method, "https://"+net.JoinHostPort(a, strconv.Itoa(p.Port))+path, nil)
		if err != nil {
			continue
		}
		if body != nil {
			r, n := body()
			if rc, ok := r.(io.ReadCloser); ok {
				req.Body = rc
			} else {
				req.Body = io.NopCloser(r)
			}
			req.ContentLength = n
		}
		for k, v := range hdr {
			req.Header[k] = v
		}
		res, err := pn.client(p.ID).Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			last = err
			continue
		}
		pn.ps.heard(p.ID, a, nil)
		if res.StatusCode >= 400 {
			var e struct {
				Error string       `json:"error"`
				Gone  *peer        `json:"gone"`
				Grant *signedGrant `json:"grant"`
				Have  *int64       `json:"have"`
			}
			raw, _ := io.ReadAll(io.LimitReader(res.Body, 256<<10))
			res.Body.Close()
			if json.Unmarshal(raw, &e) != nil || e.Error == "" {
				e.Error = fmt.Sprintf("it answered %d", res.StatusCode)
			}
			return nil, &peerError{Code: res.StatusCode, Msg: e.Error, Gone: e.Gone, Grant: e.Grant, Have: e.Have}
		}
		return res, nil
	}
	return nil, last
}

// callJSON: a request with a JSON body and a JSON answer
func (pn *peerNet) callJSON(ctx context.Context, p peer, method, path string, in, out any) error {
	var body func() (io.Reader, int64)
	hdr := http.Header{}
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = func() (io.Reader, int64) { return bytes.NewReader(raw), int64(len(raw)) }
		hdr.Set("Content-Type", "application/json")
	}
	res, err := pn.call(ctx, p, method, path, hdr, body)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if out == nil {
		io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20)) //nolint:errcheck
		return nil
	}
	return json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(out)
}

// ---- finding a peer again ----------------------------------------------------------------

// sweepEvery: a peer that answers nowhere is looked for at most this often
const sweepEvery = 10 * time.Minute

// sweepNets: the home networks this machine is on, as far as they are small
// enough to ask every machine (up to 1022 of them)
var sweepNets = func() []*net.IPNet {
	var out []*net.IPNet
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		as, _ := i.Addrs()
		for _, a := range as {
			n, ok := a.(*net.IPNet)
			if !ok || n.IP.To4() == nil || !n.IP.IsPrivate() {
				continue
			}
			if ones, bits := n.Mask.Size(); bits == 32 && ones >= 22 {
				out = append(out, n)
			}
		}
	}
	return out
}

// sweep: the peer's address on the home network, found by its fingerprint.
// Tried when it has answered at none of its known addresses, and not more
// often than sweepEvery.
func (pn *peerNet) sweep(ctx context.Context, p peer) (string, bool) {
	pn.mu.Lock()
	if time.Since(pn.swept[p.ID]) < sweepEvery {
		pn.mu.Unlock()
		return "", false
	}
	pn.swept[p.ID] = time.Now()
	pn.mu.Unlock()
	// only on the network this peer lives on: the one it was last reached on,
	// or one that holds an address the roster names. A computer carried into
	// another network asks nobody there.
	home := pn.ps.homeNet(p.ID)
	var hosts []string
	for _, n := range sweepNets() {
		at := (&net.IPNet{IP: n.IP.Mask(n.Mask), Mask: n.Mask}).String() == home
		for _, a := range p.Addrs {
			if ip := net.ParseIP(a); ip != nil && n.Contains(ip) {
				at = true
			}
		}
		if !at {
			continue
		}
		base := n.IP.Mask(n.Mask).To4()
		ones, _ := n.Mask.Size()
		for i := 1; i < (1<<(32-ones))-1; i++ {
			ip := net.IPv4(base[0], base[1], base[2], base[3]).To4()
			for k, v := 3, i; k >= 0 && v > 0; k, v = k-1, v>>8 {
				ip[k] |= byte(v)
			}
			if !ip.Equal(n.IP) {
				hosts = append(hosts, ip.String())
			}
		}
	}
	if len(hosts) == 0 {
		return "", false
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	found := make(chan string, 1)
	work := make(chan string)
	var wg sync.WaitGroup
	for w := 0; w < 48; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for h := range work {
				d := tls.Dialer{NetDialer: &net.Dialer{Timeout: 400 * time.Millisecond}, Config: pn.clientTLS(p.ID)}
				c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(h, strconv.Itoa(p.Port)))
				if err != nil {
					continue
				}
				c.Close()
				select {
				case found <- h:
				default:
				}
				cancel()
			}
		}()
	}
feed:
	for _, h := range hosts {
		select {
		case work <- h:
		case <-ctx.Done():
			break feed
		}
	}
	close(work)
	wg.Wait()
	select {
	case h := <-found:
		log.Printf("peers: %s is at %s now", p.Name, h)
		pn.ps.heard(p.ID, h, nil)
		return h, true
	default:
		return "", false
	}
}
