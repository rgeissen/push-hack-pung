package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// A Push in no account says a six-letter code to pung.live, signed, with its
// home addresses and its page's port; once in an account it says nothing and
// shows nothing; the code changes after its ten minutes.
func TestACodeIsSaidWhileInNoAccountAndNotAfter(t *testing.T) {
	wasComputer := onComputer // (a Push's code, on whatever system the test runs; a computer's below)
	onComputer = false
	t.Cleanup(func() { onComputer = wasComputer })
	peerWorld(t)
	var mu sync.Mutex
	var said []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/pair" {
			http.NotFound(w, r)
			return
		}
		var in struct {
			Pair json.RawMessage `json:"pair"`
			Cert string          `json:"cert"`
			Sig  string          `json:"sig"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			http.Error(w, "bad", 400)
			return
		}
		id, err := verifyProof(pairContext, in.Cert, in.Pair, in.Sig)
		if err != nil {
			http.Error(w, err.Error(), 403)
			return
		}
		var a map[string]any
		json.Unmarshal(in.Pair, &a) //nolint:errcheck
		a["_id"] = id
		mu.Lock()
		said = append(said, a)
		mu.Unlock()
		writeJSON(w, 200, map[string]any{"ok": true})
	}))
	defer srv.Close()
	was, wasPort := netDirAddress, pungPort
	netDirAddress, pungPort = srv.URL, 7720
	t.Cleanup(func() { netDirAddress, pungPort = was, wasPort })
	wasSelf := selfAddrs
	selfAddrs = func() []string { return []string{"192.168.0.134", "203.0.113.9"} }
	t.Cleanup(func() { selfAddrs = wasSelf })

	a := newDep(t, "Push", true)
	code := a.pl.pairCode()
	if len(code) != pairCodeLen || strings.Trim(code, pairAlphabet) != "" {
		t.Fatalf("the code is %q", code)
	}
	if !a.pl.pairRound(context.Background()) {
		t.Fatal("the code was not said")
	}
	mu.Lock()
	got := said[len(said)-1]
	mu.Unlock()
	if got["code"] != code || got["_id"] != a.pl.ps.id.Fingerprint || got["port"] != float64(7720) {
		t.Fatalf("said %v", got)
	}
	addrs, _ := got["addrs"].([]any)
	if len(addrs) != 1 || addrs[0] != "192.168.0.134" {
		t.Fatalf("the addresses said: %v (a public one went out, or the home one did not)", addrs)
	}
	if !a.pl.pairKnown() {
		t.Fatal("the screen would not say pung.live took the code")
	}
	line, cline := a.pl.pairLines()
	if !strings.Contains(cline, code) || !strings.Contains(line, "7720") {
		t.Fatalf("the screen's lines: %q / %q", line, cline)
	}
	// the same code again within its ten minutes; another after them
	if a.pl.pairCode() != code {
		t.Fatal("the code changed within its ten minutes")
	}
	a.pl.pair.mu.Lock()
	a.pl.pair.made = time.Now().Add(-pairRenew - time.Second)
	a.pl.pair.mu.Unlock()
	if a.pl.pairCode() == code {
		t.Fatal("the code did not change after its ten minutes")
	}
	// in an account: nothing shown, nothing said
	b := newDep(t, "Mac", true)
	register(t, []*dep{a, b})
	if a.pl.pairCode() != "" {
		t.Fatal("a deployment in an account shows a code")
	}
	if a.pl.pairRound(context.Background()) {
		t.Fatal("a deployment in an account said a code")
	}
	// a computer, in no account: none either (its page answers that computer alone)
	onComputer = true
	c := newDep(t, "PC", true)
	if code := c.pl.pairCode(); code != "" {
		t.Fatalf("a computer shows a code: %q", code)
	}
}
