package main

// pair.go: a Push that is in no account yet shows a six-letter code on Pung's
// screen and says it to pung.live, signed, with its home addresses and its
// page's port (the site's account/pair.go). A player types the code on
// pung.live's Deployments page, from a computer at the same home, and the
// page is handed the address: no name to resolve, no address to know, no
// router (the owner, 2026-12-02, after a player could not connect at
// push.local and nothing on the Push showed an address).
//
// The code finds the address and does nothing else: being let into an
// account stays the press at the machine (peerclaim.go). It changes every
// ten minutes and is said every three, while the deployment is in no
// account; a Push that is in one is reached through the roster and its
// peers, and says nothing. A Mac says nothing either: its page answers that
// Mac alone (place_darwin.go), and no address would help a browser elsewhere.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	pairContext  = "pung-account-pair-v1\n" // (the site's pair.go: the same bytes)
	pairCodeLen  = 6
	pairAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // no 0/O, 1/I: read off a screen
	pairEvery    = 3 * time.Minute                    // how often the code is said
	pairRenew    = 10 * time.Minute                   // how long one code stands
	pairWait     = 15 * time.Second
)

type pairState struct {
	mu   sync.Mutex
	code string
	made time.Time
	said time.Time // when pung.live last took it (zero: never)
}

var pairCodeOf = func() string {
	b := make([]byte, pairCodeLen)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(pairAlphabet))))
		if err != nil {
			return ""
		}
		b[i] = pairAlphabet[n.Int64()]
	}
	return string(b)
}

// pairCode: the code to show, made or renewed on the way. "" where no code
// is shown: a Mac, a deployment in an account, or no network at all.
func (pl *peerLayer) pairCode() string {
	if pl == nil || onComputer || pl.ps == nil || pl.ps.registered() {
		return ""
	}
	pl.pair.mu.Lock()
	defer pl.pair.mu.Unlock()
	if pl.pair.code == "" || time.Since(pl.pair.made) > pairRenew {
		pl.pair.code, pl.pair.made, pl.pair.said = pairCodeOf(), time.Now(), time.Time{}
	}
	return pl.pair.code
}

// pairKnown: pung.live has taken the current code (the screen says so)
func (pl *peerLayer) pairKnown() bool {
	pl.pair.mu.Lock()
	defer pl.pair.mu.Unlock()
	return pl.pair.code != "" && !pl.pair.said.IsZero()
}

// watchPair: the code said every pairEvery while this deployment is in no account
func (pl *peerLayer) watchPair(ctx context.Context) {
	t := time.NewTimer(20 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		pl.pairRound(ctx)
		t.Reset(pairEvery)
	}
}

// pairRound: one word to pung.live. It answers whether the word was taken.
func (pl *peerLayer) pairRound(ctx context.Context) bool {
	code := pl.pairCode()
	if code == "" {
		return false
	}
	var addrs []string
	for _, a := range selfAddrs() {
		if ip := net.ParseIP(a); ip != nil && ip.To4() != nil && ip.IsPrivate() {
			addrs = append(addrs, ip.String())
		}
	}
	if len(addrs) == 0 || pungPort <= 0 {
		return false
	}
	say := map[string]any{"v": 1, "member": pl.ps.id.Fingerprint, "at": time.Now().UTC(), "code": code, "addrs": addrs, "port": pungPort}
	raw, err := json.Marshal(say)
	if err != nil {
		return false
	}
	cert, sig, err := signProof(pairContext, pl.ps.id, raw)
	if err != nil {
		return false
	}
	body, _ := json.Marshal(map[string]any{"pair": json.RawMessage(raw), "cert": cert, "sig": sig})
	cctx, cancel := context.WithTimeout(ctx, pairWait)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, "POST", netDirAddress+"/v1/pair", bytes.NewReader(body))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 4096)) //nolint:errcheck
	if res.StatusCode != 200 {
		if res.StatusCode == 404 {
			return false // (a pung.live from before this: nothing to say)
		}
		log.Printf("pair: pung.live answered %d to the code", res.StatusCode)
		return false
	}
	pl.pair.mu.Lock()
	if pl.pair.code == code {
		pl.pair.said = time.Now()
	}
	pl.pair.mu.Unlock()
	return true
}

// pairLines: what the screen shows a player who has no Pung device yet:
// where this Push answers, and the code, while there is one
func (pl *peerLayer) pairLines() (addr, code string) {
	var as []string
	for _, a := range addresses() {
		if len(as) < 2 {
			as = append(as, fmt.Sprintf("%s:%d", a, pungPort))
		}
	}
	if len(as) > 0 {
		addr = "PUNG'S PAGE: " + strings.ToUpper(strings.Join(as, " · "))
	}
	if c := pl.pairCode(); c != "" {
		code = "ON PUNG.LIVE, ADD THIS PUSH WITH THE CODE " + c
		if !pl.pairKnown() {
			code += " (TELLING PUNG.LIVE…)"
		}
	}
	return addr, code
}
