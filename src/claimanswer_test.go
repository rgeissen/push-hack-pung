package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The answer file is the press at a machine where Pung has no view (a Move):
// a fresh yes for the account the question names lets it in, a no refuses
// it for half an hour, and an answer for another account, a stale one or an
// unreadable one does nothing to the claim that stands.
func TestTheAnswerFileIsThePress(t *testing.T) {
	now := time.Now()
	raw := func(account string, yes bool, at time.Time) []byte {
		b, _ := json.Marshal(claimAnswer{Account: account, Yes: yes, T: at.Unix()})
		return b
	}
	c := newClaims(t.TempDir())
	c.wants("acct-a", "Rainer")
	// another account's yes, an old yes, a yes from the future, rubbish: the question stands
	for name, b := range map[string][]byte{
		"another account": raw("acct-b", true, now),
		"stale":           raw("acct-a", true, now.Add(-answerFresh-time.Second)),
		"from the future": raw("acct-a", true, now.Add(answerFresh+time.Second)),
		"no time":         []byte(`{"account":"acct-a","yes":true}`),
		"rubbish":         []byte(`{`),
	} {
		if _, _, took := answerClaim(c, b, now); took {
			t.Errorf("%s: taken as the press", name)
		}
		if c.waiting() == nil || c.allows("acct-a") {
			t.Fatalf("%s: the claim did not stand after it", name)
		}
	}
	// the yes
	if a, yes, took := answerClaim(c, raw("acct-a", true, now), now); !took || !yes || a != "acct-a" {
		t.Fatalf("a fresh yes for the account shown: %q %v %v", a, yes, took)
	}
	if !c.allows("acct-a") || c.waiting() != nil {
		t.Fatal("the account was not let in by the yes")
	}
	// the no, on a second deployment
	c2 := newClaims(t.TempDir())
	c2.wants("acct-a", "")
	if a, yes, took := answerClaim(c2, raw("acct-a", false, now), now); !took || yes || a != "acct-a" {
		t.Fatalf("a no: %q %v %v", a, yes, took)
	}
	if c2.allows("acct-a") || !c2.refusedLately("acct-a") || c2.waiting() != nil {
		t.Fatal("a no did not refuse the account for a while")
	}
	// an answer with no question standing
	if _, _, took := answerClaim(c2, raw("acct-a", true, now), now); took {
		t.Fatal("an answer with nothing waiting was taken")
	}
}

// The press at a Move is a call from the Move itself: the tool's answer from 127.0.0.1 is taken; the same call from
// anywhere else on the network, or from a browser (an Origin), is refused; and a file in Pung's folder (which Schwung
// Manager serves to the home network with no login) is no answer any more (the review of 2026-12-09, S1).
func TestTheAnswerAtAMoveComesFromTheMoveItself(t *testing.T) {
	c := newClaims(t.TempDir())
	c.wants("acct-a", "Rainer")
	h := &Host{dataDir: t.TempDir(), peers: &peerLayer{claims: c}}
	mux := http.NewServeMux()
	h.moveAnswerRoutes(mux)
	post := func(from, origin, body string) int {
		r := httptest.NewRequest("POST", "/api/move/answer", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.RemoteAddr = from
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w.Code
	}
	if code := post("192.168.0.77:51000", "", "account=acct-a&yes=1"); code != 403 || c.allows("acct-a") {
		t.Fatalf("from the network: %d", code)
	}
	if code := post("127.0.0.1:51000", "http://move.local:7700", "account=acct-a&yes=1"); code != 403 || c.allows("acct-a") {
		t.Fatalf("from a browser: %d", code)
	}
	if code := post("127.0.0.1:51000", "", "account=acct-b&yes=1"); code != 409 || c.allows("acct-b") {
		t.Fatalf("another account: %d", code)
	}
	if code := post("127.0.0.1:51000", "", "account=acct-a&yes=1"); code != 200 || !c.allows("acct-a") {
		t.Fatalf("the tool's yes: %d", code)
	}
}
