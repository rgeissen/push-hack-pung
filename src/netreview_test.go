package main

// netreview_test.go: what the review before the network's release found and
// fixed (2026-11-30), each held so it cannot come back.
//
//   - a request's body reaches a member's SECOND address whole when its first
//     accepts the connection and then dies (netproto.go, netCall)
//   - one package has one writer at a time, and a .part file nobody will
//     finish does not outlive Pung (netstore.go)
//   - a private address of another player's network is not kept
//     (network.go, reachableFromHere)
//   - one account has one bounded voice in the index (netindex.go)

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestABodyReachesTheSecondAddressWhole(t *testing.T) {
	netWorld(t)
	a, b := newDep(t, "Alpha", true), newDep(t, "Beta", true)
	joinNetwork(t, a, "alpha", netShares{})
	joinNetwork(t, b, "beta", netShares{})

	// an address that IS b, as far as the pin can tell (b's own certificate),
	// that takes the whole request and then hangs up without a word
	gotBody := make(chan int, 4)
	dead := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		gotBody <- len(raw)
		if hj, ok := w.(http.Hijacker); ok {
			if c, _, err := hj.Hijack(); err == nil {
				c.Close()
			}
		}
	}))
	dead.TLS = &tls.Config{Certificates: []tls.Certificate{b.h.netw.id.cert}, MinVersion: tls.VersionTLS13}
	dead.StartTLS()
	defer dead.Close()

	sg, _ := b.h.netw.heldGrant()
	m := netMember{ID: b.h.netw.id.Fingerprint, Nick: "beta", Grant: sg,
		Addrs: []string{strings.TrimPrefix(dead.URL, "https://"), net.JoinHostPort("127.0.0.1", strconv.Itoa(b.h.netw.port))}}
	if a.h.netw.learn([]netMember{m}) != 1 {
		t.Fatal("alpha did not take beta as a member")
	}
	mm := a.h.netw.memberByID(b.h.netw.id.Fingerprint)
	if mm == nil || len(mm.Addrs) != 2 {
		t.Fatalf("beta as alpha knows it: %+v", mm)
	}

	// hello carries a body. Before the fix the dead address consumed it and
	// the real one was sent nothing under a Content-Length that promised it.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	hello, err := a.h.netw.greet(ctx, mm)
	if err != nil {
		t.Fatalf("the hello did not get through to the second address: %v", err)
	}
	if hello.Nick != "beta" {
		t.Fatalf("whoever answered was not beta: %+v", hello)
	}
	select {
	case n := <-gotBody:
		if n == 0 {
			t.Fatal("the first address was sent an empty body")
		}
	default:
		t.Fatal("the first address was never tried")
	}
	// and beta learned what alpha said of itself from that very body
	if got := b.h.netw.memberByID(a.h.netw.id.Fingerprint); got == nil || got.Nick != "alpha" {
		t.Fatalf("beta did not hear alpha's hello whole: %+v", got)
	}
}

func TestOnePackageOneWriterAndNoPartLeftBehind(t *testing.T) {
	dir := t.TempDir()
	h := &Host{dataDir: dir, settings: loadSettings(dir)}
	// a fetch that Pung died in the middle of
	os.MkdirAll(dir, 0o755) //nolint:errcheck
	part := filepath.Join(dir, strings.Repeat("ab", 32)+".pkg.part")
	if err := os.WriteFile(part, []byte("half"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := newPackStore(h, dir)
	if _, err := os.Stat(part); !os.IsNotExist(err) {
		t.Fatal("a .part file from before this Pung is still on the disk")
	}

	sha := strings.Repeat("cd", 32)
	if !s.begin(sha) {
		t.Fatal("the first writer was refused")
	}
	if _, err := s.take(sha, strings.NewReader("x"), 0); err != errOnItsWay {
		t.Fatalf("a second writer of the same package was let in: %v", err)
	}
	if err := s.keep(sha, "/nowhere"); err != errOnItsWay {
		t.Fatalf("keep() was let in beside a writer: %v", err)
	}
	s.end(sha)
	// free again: this one fails on the sum, as it should, and lets go
	if _, err := s.take(sha, strings.NewReader("not that package"), 0); err == nil || err == errOnItsWay {
		t.Fatalf("after end(): %v", err)
	}
	if s.begin(sha) {
		s.end(sha)
	} else {
		t.Fatal("a writer that failed left the package marked as on its way")
	}
}

func TestAPrivateAddressOfAnotherNetworkIsNotKept(t *testing.T) {
	netWorld(t)
	// an address no machine in a test is on (RFC 1918, the far end of 172.16/12)
	foreign := "172.31.254.9:7722"
	for _, r := range ownRanges() {
		if r.Contains(net.ParseIP("172.31.254.9")) {
			t.Skip("this machine happens to be on 172.31.254.0: the test cannot tell")
		}
	}
	if reachableFromHere(foreign) {
		t.Fatal("a private address of another network was taken as reachable")
	}
	if !reachableFromHere("198.51.100.7:7722") {
		t.Fatal("a public address was refused")
	}
	if !reachableFromHere("127.0.0.1:7722") {
		t.Fatal("loopback was refused where the tests allow it")
	}
	if !reachableFromHere("pung.example:7722") {
		t.Fatal("a name was refused: it cannot be judged here and must be kept")
	}

	a, b := newDep(t, "Alpha", true), newDep(t, "Beta", true)
	joinNetwork(t, a, "alpha", netShares{})
	joinNetwork(t, b, "beta", netShares{})
	sg, _ := b.h.netw.heldGrant()
	m := netMember{ID: b.h.netw.id.Fingerprint, Grant: sg,
		Addrs: []string{foreign, "198.51.100.7:7722"}}
	if a.h.netw.learn([]netMember{m}) != 1 {
		t.Fatal("beta was not learned")
	}
	got := a.h.netw.memberByID(b.h.netw.id.Fingerprint)
	if got == nil || len(got.Addrs) != 1 || got.Addrs[0] != "198.51.100.7:7722" {
		t.Fatalf("what alpha keeps of beta's addresses: %+v", got)
	}
}

func TestOneAccountHasOneBoundedVoice(t *testing.T) {
	netWorld(t)
	loud, quiet := newDep(t, "Loud", true), newDep(t, "Quiet", true)
	joinNetwork(t, loud, "loud", netShares{})
	joinNetwork(t, quiet, "quiet", netShares{})
	ix := quiet.h.netw.index
	now := time.Now()

	// the quiet one's own word first
	mine, err := quiet.h.netw.sign(netSay{Kind: sayRating, Rating: &netRating{Kind: "preset",
		Object: strings.Repeat("00", 32), Stars: 5}})
	if err != nil {
		t.Fatal(err)
	}
	if err := ix.take(*mine, now); err != nil {
		t.Fatal(err)
	}
	// then one account shouting about more objects than it may hold here
	for i := 0; i < perAccountSays+50; i++ {
		obj := strings.Repeat("00", 28) + strconv.Itoa(100000000+i)
		obj = obj[len(obj)-64:]
		ss, err := loud.h.netw.sign(netSay{Kind: sayRating, Rating: &netRating{Kind: "preset", Object: obj, Stars: 4}})
		if err != nil {
			t.Fatal(err)
		}
		if err := ix.take(*ss, now.Add(time.Duration(i)*time.Millisecond)); err != nil {
			t.Fatalf("saying %d: %v", i, err)
		}
	}
	_, ratings, _ := ix.count()
	if ratings > perAccountSays+1 {
		t.Fatalf("one account holds %d ratings here; %d is the most, plus the quiet one's", ratings, perAccountSays)
	}
	if ratings < perAccountSays {
		t.Fatalf("the loud account was cut below its own bound: %d", ratings)
	}
	// and the quiet one's word is still there: the loud one pushed out only its own
	ix.mu.Lock()
	_, kept := ix.read[readSayKeyFor(t, *mine)]
	ix.mu.Unlock()
	if !kept {
		t.Fatal("a loud account pushed another account's rating out of the index")
	}
}

func readSayKeyFor(t *testing.T, ss signedSay) string {
	t.Helper()
	s, err := readSay(ss, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return s.key()
}
