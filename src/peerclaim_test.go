package main

// peerclaim_test.go: a deployment has a say in which account it belongs to
// (peerclaim.go).
//
// The rule these hold: AN ACCOUNT IS LET IN ONCE, BY SOMEBODY AT THE
// MACHINE. Before that it may register nothing - no roster, no peers, no
// files - however good its grant is.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAnAccountIsLetInOnceAndThenStaysIn(t *testing.T) {
	dir := t.TempDir()
	c := newClaims(dir)
	if c.allows("acc-1") {
		t.Fatal("an account nobody let in is allowed")
	}
	if !c.none() {
		t.Fatal("it says an account has been let in already")
	}
	// it asks
	c.wants("acc-1", "Rainer")
	w := c.waiting()
	if w == nil || w.Account != "acc-1" || w.Nick != "Rainer" {
		t.Fatalf("what is waiting: %+v", w)
	}
	if c.allows("acc-1") {
		t.Fatal("asking is enough to be let in")
	}
	// somebody at the machine says yes
	got, ok := c.allow()
	if !ok || got != "acc-1" {
		t.Fatalf("allowing answered %q %v", got, ok)
	}
	if !c.allows("acc-1") {
		t.Fatal("it was not let in")
	}
	if c.waiting() != nil {
		t.Fatal("the question is still standing")
	}
	// and it stays in: a renewal, a changed roster, a restart
	again := newClaims(dir)
	if !again.allows("acc-1") {
		t.Fatal("it did not survive a restart")
	}
	if again.allows("acc-2") {
		t.Fatal("another account was let in by the first one")
	}
	// what is kept is the account's name without meaning, and nothing else
	raw, err := os.ReadFile(filepath.Join(dir, "peer", "claims.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil || len(doc) != 1 || doc["allowed"] == nil {
		t.Fatalf("what is kept: %s", raw)
	}
}

func TestNoIsNoAndNothingIsRemembered(t *testing.T) {
	dir := t.TempDir()
	c := newClaims(dir)
	c.wants("acc-1", "")
	c.deny()
	if c.waiting() != nil || c.allows("acc-1") {
		t.Fatal("no did not mean no")
	}
	// refusing this asking is not refusing that account for ever - but it
	// holds for a while (claimRefusedFor): a page with Deployments open asks
	// every few seconds, and a no that lasted eight seconds took the Push's
	// surface again and again (review, 2026-12-01)
	c.wants("acc-1", "")
	if c.waiting() != nil {
		t.Fatal("it asked again at once after a no")
	}
	c.mu.Lock()
	c.refused["acc-1"] = time.Now().Add(-claimRefusedFor - time.Second)
	c.mu.Unlock()
	c.wants("acc-1", "")
	if c.waiting() == nil {
		t.Fatal("it may not ask again after the while")
	}
	// a question nobody answers goes away
	c.mu.Lock()
	c.pending.At = time.Now().Add(-claimWait - time.Minute)
	c.mu.Unlock()
	if c.waiting() != nil {
		t.Fatal("a question nobody answered is still standing")
	}
	if _, ok := c.allow(); ok {
		t.Fatal("a question that had gone was answered yes")
	}
	// and a claim nobody answered is not kept over a restart
	if _, err := os.Stat(filepath.Join(dir, "peer", "claims.json")); err == nil {
		t.Fatal("a claim nobody answered was written down")
	}
}

// Taken out of an account, a deployment must be let in again before it can
// be taken back: otherwise "take out" would be undone by the next sweep of
// the page that put it there.
func TestTakenOutMeansAskingAgain(t *testing.T) {
	dir := t.TempDir()
	c := newClaims(dir)
	c.wants("acc-1", "")
	c.allow() //nolint:errcheck
	if !c.allows("acc-1") {
		t.Fatal("it was not let in")
	}
	c.forget("acc-1")
	if c.allows("acc-1") {
		t.Fatal("it is still let in after being taken out")
	}
	if !newClaims(dir).allows("acc-1") == false {
		t.Fatal("being taken out did not survive a restart")
	}
}

// The whole point, end to end: a grant that is good for everything still
// registers nothing until somebody at the machine has said yes.
func TestAGoodGrantRegistersNothingUntilItIsLetIn(t *testing.T) {
	netWorld(t)
	d := newDep(t, "A", true)
	sg := signGrant(t, peerWorldKey, "account-let-me-in", grantSerial.Add(1), d)

	// as it stands today: the deployment has let nobody in
	if !d.h.peers.claims.none() {
		t.Fatal("an account was let in before anybody asked")
	}
	// the page registers it, as pung.live's page does
	err := d.pl.ps.register([]peer{d.peer()}, sg)
	if err != nil {
		t.Fatalf("the peer store took it: %v", err)
	}
	// (the store itself is not the gate - the API is, so that one reading
	// says where the rule lives. What the gate does is checked next.)
	c := newClaims(t.TempDir())
	g, err := readGrant(sg)
	if err != nil {
		t.Fatal(err)
	}
	if c.allows(g.Account) {
		t.Fatal("a grant alone let an account in")
	}
	c.wants(g.Account, "")
	if c.allows(g.Account) {
		t.Fatal("asking let it in")
	}
	if _, ok := c.allow(); !ok || !c.allows(g.Account) {
		t.Fatal("a press at the machine did not let it in")
	}
}

// A deployment that is ALREADY in an account was put there by its player,
// before there was anything to ask. It must not stand there on the next
// update asking to be let into the account it has been synchronizing with
// for weeks - and it must ask again once it is taken out.
func TestTheAccountItAlreadyBelongsToIsLetIn(t *testing.T) {
	netWorld(t)
	d := newDep(t, "A", true)
	signedInAlone(t, d) // (as a player's own page did, before any of this)
	_, account, _ := d.pl.ps.held()
	if account == "" {
		t.Fatal("it is in no account to begin with")
	}
	// the update: a new claim store beside a deployment that already belongs
	again := newClaims(d.h.dataDir)
	if again.allows(account) {
		t.Fatal("the store knows the account before anybody looked")
	}
	// what the peer layer does at its start
	again.wants(account, "")
	if _, ok := again.allow(); !ok {
		t.Fatal("it could not be let in")
	}
	if !again.allows(account) {
		t.Fatal("the account it already belongs to was not let in")
	}
	// and taking it out means asking again
	again.forget(account)
	if again.allows(account) {
		t.Fatal("taken out, it is still let in")
	}
}

// On a computer, signing in on pung.live in a browser on that computer lets it
// into the account: its Pung answers that computer alone and only pung.live's
// page may register it, so the sign-in is somebody at the machine. Until
// 2026-12-04 the player had to press Allow on Pung's own page as well, and the
// owner did not know to. A Push that belongs to no account joins the
// same way (the owner's choice, the same day); one in an account still asks on
// the machine before it moves to another; a call from any other page still
// asks; a No at the machine still holds.
func TestAComputersOwnSignInLetsItIn(t *testing.T) {
	netWorld(t)
	was := onComputer
	defer func() { onComputer = was }()
	register := func(d *dep, account, origin string, remote bool) map[string]any {
		mux := http.NewServeMux()
		d.h.peerRoutes(mux)
		sg := signGrant(t, peerWorldKey, account, grantSerial.Add(1), d)
		body, _ := json.Marshal(map[string]any{"deployments": []peer{d.peer()}, "grant": sg, "name": "A Player"})
		req := httptest.NewRequest("POST", "/api/peers/register", bytes.NewReader(body))
		req.RemoteAddr = "127.0.0.1:50123" // (the page on the computer itself)
		if remote {
			req.RemoteAddr = "192.168.1.23:50123" // (its page on the home network, from another machine: pagehome.go)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		var out map[string]any
		json.Unmarshal(rec.Body.Bytes(), &out) //nolint:errcheck
		if rec.Code != 200 {
			t.Fatalf("register answered %d: %s", rec.Code, rec.Body.String())
		}
		return out
	}
	for i, c := range []struct {
		what     string
		computer bool
		origin   string
		refused  bool
		in       bool
		other    bool // it belongs to another account already
		remote   bool // the sign-in was on another machine, through the computer's page on the home network
	}{
		{"a computer, pung.live's page", true, "https://pung.live", false, true, false, false},
		{"a computer, another page", true, "https://evil.example", false, false, false, false},
		{"a computer, no page at all", true, "", false, false, false, false},
		{"a computer that said no lately", true, "https://pung.live", true, false, false, false},
		{"a Push in no account, pung.live's page", false, "https://pung.live", false, true, false, false},
		{"a Push in no account, another page", false, "https://evil.example", false, false, false, false},
		{"a Push in no account that said no lately", false, "https://pung.live", true, false, false, false},
		{"a Push in another account, pung.live's page", false, "https://pung.live", false, false, true, false},
		{"a computer in another account, pung.live's page", true, "https://pung.live", false, true, true, false},
		{"a computer, pung.live's page on another machine", true, "https://pung.live", false, false, false, true},
		{"a computer in another account, pung.live's page on another machine", true, "https://pung.live", false, false, true, true},
	} {
		onComputer = c.computer
		d := newDep(t, "A", true)
		account := fmt.Sprintf("account-case-%d", i)
		if c.other {
			signedInAlone(t, d) // (another account's, let in before)
			_, held, _ := d.pl.ps.held()
			d.pl.claims.allowNow(held)
		}
		if c.refused {
			d.pl.claims.wants(account, "")
			d.pl.claims.deny()
		}
		out := register(d, account, c.origin, c.remote)
		if got := d.pl.claims.allows(account); got != c.in {
			t.Errorf("%s: let in %v, want %v (answer %v)", c.what, got, c.in, out)
		}
		if c.in && (out["pending"] == true || !d.pl.ps.registered()) {
			t.Errorf("%s: let in but not registered: %v", c.what, out)
		}
		if !c.in && !c.other && d.pl.ps.registered() {
			t.Errorf("%s: registered without being let in", c.what)
		}
	}
}
