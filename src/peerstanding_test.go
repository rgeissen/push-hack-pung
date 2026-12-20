package main

// peerstanding_test.go: a deployment establishes for itself whether the
// account it believes in still holds it (peerstanding.go).
//
// The rule these hold: BEING TAKEN OUT IS A FACT, NOT A MESSAGE. And its
// other half, which matters more in a rehearsal room: SILENCE SAYS NOTHING.

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// pungLiveStanding: pung.live's standing call, as the account service
// answers it (site: account/standing.go). It checks the proof with core's
// own verifyProof, so this test holds both halves to the same bytes.
type pungLiveStanding struct {
	srv     *httptest.Server
	answers atomic.Value // func(member string) (code int, body any)
	asked   atomic.Int32
	member  atomic.Value // the fingerprint that last asked
	saw     atomic.Value // the question as it arrived
}

func newPungLiveStanding(t *testing.T) *pungLiveStanding {
	t.Helper()
	p := &pungLiveStanding{}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/standing", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Standing json.RawMessage `json:"standing"`
			Cert     string          `json:"cert"`
			Sig      string          `json:"sig"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			http.Error(w, "no", 400)
			return
		}
		id, err := verifyProof(standingContext, in.Cert, in.Standing, in.Sig)
		if err != nil {
			http.Error(w, err.Error(), 403)
			return
		}
		var a standingAsk
		if json.Unmarshal(in.Standing, &a) != nil || a.V != 1 || !strings.EqualFold(a.Member, id) {
			http.Error(w, "not its own", 403)
			return
		}
		p.asked.Add(1)
		p.member.Store(id)
		p.saw.Store(a)
		code, body := 200, any(map[string]any{"ok": true, "in": true, "account": a.Account})
		if f, ok := p.answers.Load().(func(string) (int, any)); ok {
			code, body = f(id)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(body) //nolint:errcheck
	})
	p.srv = httptest.NewServer(mux)
	was := netDirAddress
	netDirAddress = p.srv.URL
	t.Cleanup(func() { netDirAddress = was; p.srv.Close() })
	return p
}

func (p *pungLiveStanding) says(f func(string) (int, any)) { p.answers.Store(f) }

// ctxNow: a round asked for here and now
func ctxNow() context.Context { return context.Background() }

// letIn: a deployment in an account, let in by somebody at the machine - as
// every deployment that synchronizes is (peerclaim.go). It answers the
// account.
func letIn(t *testing.T, d *dep) string {
	t.Helper()
	signedInAlone(t, d)
	_, account, _ := d.pl.ps.held()
	if account == "" {
		t.Fatal("it is in no account")
	}
	d.pl.claims.wants(account, "")
	if a, ok := d.pl.claims.allow(); !ok || a != account {
		t.Fatalf("the press did not let it in: %q %v", a, ok)
	}
	return account
}

// A deployment the account still holds is left alone - and the question
// carries its fingerprint, the account it believes in, and nothing else.
func TestStandingLeavesAMemberAlone(t *testing.T) {
	netWorld(t)
	live := newPungLiveStanding(t)
	d := newDep(t, "A", true)
	account := letIn(t, d)

	if d.pl.standingRound(ctxNow()) {
		t.Fatal("a deployment the account holds was taken out of it")
	}
	if live.asked.Load() != 1 {
		t.Fatalf("pung.live was asked %d times", live.asked.Load())
	}
	if got, _ := live.member.Load().(string); got != d.pl.ps.id.Fingerprint {
		t.Fatalf("who asked: %q", got)
	}
	a, _ := live.saw.Load().(standingAsk)
	if a.Account != account {
		t.Fatalf("the question named account %q, it holds %q", a.Account, account)
	}
	// nothing of its player is in it: the whole question is these fields, and its addresses are home addresses
	// (where the account already keeps it: site privacy.html, "Your account")
	raw, _ := json.Marshal(a)
	var doc map[string]any
	json.Unmarshal(raw, &doc) //nolint:errcheck
	for k, v := range doc {
		switch k {
		case "v", "member", "at", "account", "addrs", "port":
		case "choice", "sync_choice":
			// the player's two choices, which the account keeps (netchoice.go; site privacy.html says it): whether
			// they are in the network and share stacks, whether their Pungs keep in step, and when - nothing more
			for f := range v.(map[string]any) {
				switch f {
				case "on", "stacks", "at", "by":
				default:
					t.Errorf("the question's %s carries %q", k, f)
				}
			}
		case "about":
			// the deployment's facts for its own panel (site privacy.html, "Your account", says them): these and no
			// more - nothing of a file, of a sound or of its player
			for f := range v.(map[string]any) {
				switch f {
				case "kind", "version", "build", "instruments", "files", "in_step", "synced":
				default:
					t.Errorf("the question's facts carry %q", f)
				}
			}
		default:
			t.Errorf("the question carries %q", k)
		}
	}
	for _, h := range a.Addrs {
		if !homeHost(h) {
			t.Errorf("the question carries an address that is not a home address: %q", h)
		}
	}
	if !d.pl.ps.registered() || !d.pl.claims.allows(account) {
		t.Fatal("it left the account all the same")
	}
}

// SILENCE SAYS NOTHING. A Push with no internet, a service that is down, an
// answer that cannot be read, a service too old to know the question: none
// of them takes a deployment out of its account.
func TestStandingNeverActsOnSilence(t *testing.T) {
	netWorld(t)
	live := newPungLiveStanding(t)
	d := newDep(t, "A", true)
	account := letIn(t, d)

	for _, c := range []struct {
		what string
		code int
		body any
	}{
		{"a service that does not know the question", 404, map[string]any{}},
		{"a service that is down", 503, map[string]any{}},
		{"an answer that is not ok", 200, map[string]any{"ok": false, "in": false}},
		{"an answer that cannot be read", 200, "nonsense"},
		{"an answer with nothing in it", 200, map[string]any{}},
	} {
		live.says(func(string) (int, any) { return c.code, c.body })
		if d.pl.standingRound(ctxNow()) {
			t.Fatalf("%s took it out of the account", c.what)
		}
		if !d.pl.ps.registered() || !d.pl.claims.allows(account) {
			t.Fatalf("%s left it out of the account", c.what)
		}
	}
	// and pung.live not answering at all
	live.srv.Close()
	if d.pl.standingRound(ctxNow()) {
		t.Fatal("pung.live being unreachable took it out of the account")
	}
	if !d.pl.ps.registered() || !d.pl.claims.allows(account) {
		t.Fatal("it left the account because pung.live was unreachable")
	}
}

// One "no" is not enough: it is asked again before it is believed, because
// this runs where nobody is watching.
func TestStandingAsksTwiceBeforeItBelievesANo(t *testing.T) {
	netWorld(t)
	live := newPungLiveStanding(t)
	d := newDep(t, "A", true)
	account := letIn(t, d)

	var n atomic.Int32
	live.says(func(string) (int, any) {
		if n.Add(1) == 1 {
			return 200, map[string]any{"ok": true, "in": false}
		}
		return 200, map[string]any{"ok": true, "in": true, "account": account}
	})
	if d.pl.standingRound(ctxNow()) {
		t.Fatal("one no was believed")
	}
	if n.Load() != 2 {
		t.Fatalf("it asked %d times", n.Load())
	}
	if !d.pl.ps.registered() || !d.pl.claims.allows(account) {
		t.Fatal("it left the account on one no")
	}
}

// TAKEN OUT IS A FACT. pung.live says twice that the account no longer
// holds it: it leaves, and - the whole point - it must be LET IN AGAIN by
// somebody at the machine before the page that took it out can put it back.
func TestTakenOutIsEstablishedByTheDeploymentItself(t *testing.T) {
	netWorld(t)
	live := newPungLiveStanding(t)
	d := newDep(t, "A", true)
	account := letIn(t, d)
	if !d.pl.claims.allows(account) || !d.pl.ps.registered() {
		t.Fatal("it is not in the account to begin with")
	}

	live.says(func(string) (int, any) { return 200, map[string]any{"ok": true, "in": false} })
	if !d.pl.standingRound(ctxNow()) {
		t.Fatal("it did not act on being taken out")
	}
	if d.pl.claims.allows(account) {
		t.Fatal("the account is still let in")
	}
	if d.pl.ps.registered() {
		t.Fatal("it is still synchronizing with that account's deployments")
	}
	// the page that took it out sweeps and registers it again, as pung.live's
	// page does every few seconds: the question is asked, and nothing is taken
	sg := signGrant(t, peerWorldKey, account, grantSerial.Add(1), d)
	g, err := readGrant(sg)
	if err != nil {
		t.Fatal(err)
	}
	if d.pl.claims.allows(g.Account) {
		t.Fatal("the grant alone let it back in")
	}
	d.pl.claims.wants(g.Account, "")
	if w := d.pl.claims.waiting(); w == nil || w.Account != account {
		t.Fatalf("nothing is waiting to be answered: %+v", w)
	}
	// somebody at the machine says yes, and it is in again
	if a, ok := d.pl.claims.allow(); !ok || a != account {
		t.Fatalf("the press did not let it in: %q %v", a, ok)
	}
	if !d.pl.claims.allows(account) {
		t.Fatal("it was not let in by the press")
	}
}

// An account that is not the one it holds is the same as being out of that
// one: a deployment moved to another account by its player does not go on
// synchronizing with the first one's.
func TestStandingInAnotherAccountIsOutOfThisOne(t *testing.T) {
	netWorld(t)
	live := newPungLiveStanding(t)
	d := newDep(t, "A", true)
	account := letIn(t, d)

	live.says(func(string) (int, any) {
		return 200, map[string]any{"ok": true, "in": true, "account": "somebody-elses-account"}
	})
	if !d.pl.standingRound(ctxNow()) {
		t.Fatal("it stayed in an account that no longer holds it")
	}
	if d.pl.claims.allows(account) || d.pl.ps.registered() {
		t.Fatal("it is still in the first account")
	}
}

// A deployment in no account asks nothing at all: it pays nothing for this.
func TestStandingAsksNothingWithoutAnAccount(t *testing.T) {
	netWorld(t)
	live := newPungLiveStanding(t)
	d := newDep(t, "A", true)
	if d.pl.standingRound(ctxNow()) {
		t.Fatal("a deployment in no account was taken out of one")
	}
	if live.asked.Load() != 0 {
		t.Fatalf("pung.live was asked %d times by a deployment in no account", live.asked.Load())
	}
}

// The watch asks by itself, which is the only way any of this happens on a
// Push with nobody at it: the page that took the deployment out never
// reached it, and a round later it has established that for itself.
func TestTheStandingWatchAsksByItself(t *testing.T) {
	netWorld(t)
	live := newPungLiveStanding(t)
	d := newDep(t, "A", true)
	account := letIn(t, d)
	live.says(func(string) (int, any) { return 200, map[string]any{"ok": true, "in": false} })

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); d.pl.standingWatch(ctx, 5*time.Millisecond, 10*time.Millisecond) }()
	for i := 0; i < 400; i++ {
		if !d.pl.claims.allows(account) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if d.pl.claims.allows(account) || d.pl.ps.registered() {
		t.Fatal("the watch never noticed that the account had let it go")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(4 * time.Second):
		t.Fatal("the watch did not stop when it was told to")
	}
}

// THE NAME IS THE ACCOUNT'S (the owner, 2026-12-04: "the names should be
// stored in the pung account itself"). The answer to the standing question
// carries what the player called this deployment on pung.live; it takes it,
// says it on its own page (/api/system "called"), and its peers take it from
// the roster with the next exchange - a rename made on another computer
// reaches a deployment no browser has open.
func TestADeploymentTakesItsNameFromTheAccount(t *testing.T) {
	netWorld(t)
	live := newPungLiveStanding(t)
	a, b := newDep(t, "A", true), newDep(t, "B", true)
	register(t, []*dep{a, b})
	eventually(t, "the two are in step", func() bool { return state(a, b) == "in step" && state(b, a) == "in step" })
	live.says(func(string) (int, any) {
		_, account, _ := a.pl.ps.held()
		return 200, map[string]any{"ok": true, "in": true, "account": account, "name": "Studio PC"}
	})
	a.pl.standingRound(ctxNow())
	if got := a.pl.ps.called(); got != "Studio PC" {
		t.Fatalf("it calls itself %q after the account named it", got)
	}
	if got := a.h.systemInfo()["called"]; got != "Studio PC" {
		t.Errorf("its page says %v", got)
	}
	eventually(t, "its peer knows it by the account's name", func() bool {
		p, ok := b.pl.ps.peer(a.pl.ps.id.Fingerprint)
		return ok && p.Name == "Studio PC"
	})
	// the same name again changes nothing (no new version for its peers to carry)
	if a.pl.ps.nameSelf("Studio PC") {
		t.Errorf("the same name made a new version")
	}
}

// The standing question carries where the deployment is reached at home, and a new home address is told at once:
// the router handed the owner's Mac another address in an evening, and pung.live sent his iPad to the old one
// (2026-12-10). The account keeps what it is told (site: account/standing.go, whereNow).
func TestANewHomeAddressIsToldAtOnce(t *testing.T) {
	netWorld(t)
	live := newPungLiveStanding(t)
	// (before the deployment starts: its own watch reads them from its start)
	var where atomic.Value
	where.Store([]string{"192.168.0.98"})
	was := selfAddrs
	selfAddrs = func() []string { return where.Load().([]string) }
	wasLook := standingLook
	standingLook = 20 * time.Millisecond
	t.Cleanup(func() { selfAddrs, standingLook = was, wasLook })
	d := newDep(t, "Mac", true)
	letIn(t, d)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); d.pl.standingWatch(ctx, 5*time.Millisecond, time.Hour) }()
	said := func() standingAsk { a, _ := live.saw.Load().(standingAsk); return a }
	eventually(t, "the first question, with its address", func() bool {
		a := said()
		return len(a.Addrs) == 1 && a.Addrs[0] == "192.168.0.98" && a.Port > 0
	})
	asked := live.asked.Load()
	where.Store([]string{"192.168.0.226"}) // the router's new address; the next look is in 20 ms, the next round in an hour
	eventually(t, "the new address told at once", func() bool {
		a := said()
		return len(a.Addrs) == 1 && a.Addrs[0] == "192.168.0.226"
	})
	never(t, 200*time.Millisecond, "asked again with nothing changed", func() bool { return live.asked.Load() > asked+1 })
	cancel()
	<-done
}

// Two of a player's deployments away from home together (the owner's Mac Air and Move on an apartment's Wi-Fi
// abroad, 2026-12-13): both there, each reachable, and nothing in step - the Air's port is closed away from home,
// as it should be, and it knew the Move only by its address at home. pung.live's answer to the standing question
// says where the account's others are now; the Air calls the Move there, and they are in step again. Away from
// home the Air says no address of its own (its port is closed there).
func TestAwayFromHomeTheyFindEachOtherThroughPungLive(t *testing.T) {
	peerWorld(t)
	live := newPungLiveStanding(t)
	where.Store("") // (registered on no network: nothing becomes a home before the trip)
	// (one test process is one kind: a Move's, so the Move says it is one; set before the deployments start and
	// put back after they have stopped - cleanups run last first)
	wasKind := here.Kind
	here.Kind = "move"
	t.Cleanup(func() { here.Kind = wasKind })
	air, move := newComputer(t, "Mac Air"), newDep(t, "Move", true)
	mv := move.pl.ps.id.Fingerprint
	sg := signGrant(t, peerWorldKey, "account-one", grantSerial.Add(1), air, move)
	// the Air knows the Move by its address at home, and as a Move; the Move knows the Air
	athome := move.peer()
	athome.Addrs = []string{"192.168.0.52"}
	if err := air.pl.ps.register([]peer{air.peer(), athome}, sg); err != nil {
		t.Fatal(err)
	}
	if err := move.pl.ps.register([]peer{air.peer(), move.peer()}, sg); err != nil {
		t.Fatal(err)
	}
	// abroad: the apartment's Wi-Fi; the Air's port is closed there, and the Move is not where it was at home
	where.Store(cafeNet)
	move.put("emu", "sounds", "abroad.syx", "made in the apartment")
	never(t, 600*time.Millisecond, "it arrived with nobody knowing where the Move is", func() bool {
		return air.read("emu", "sounds", "abroad.syx") == "made in the apartment"
	})
	if answers(air) {
		t.Fatal("the Air's port is open abroad")
	}
	if l, _ := air.pl.sync.status()["listens"].(bool); l {
		t.Error("the Air's page says it listens, with its port closed")
	}

	live.says(func(string) (int, any) {
		return 200, map[string]any{"ok": true, "in": true, "account": "account-one",
			"where": []any{map[string]any{"id": mv, "addrs": []string{"127.0.0.1"}, "port": move.pl.ps.port}}}
	})
	air.pl.standingRound(ctxNow())
	if a, _ := live.saw.Load().(standingAsk); len(a.Addrs) != 0 || a.Port != 0 {
		t.Errorf("away from home the Air told pung.live an address: %v:%d", a.Addrs, a.Port)
	}
	eventually(t, "told where the Move is, the Air has the Move's new sound", func() bool {
		return air.read("emu", "sounds", "abroad.syx") == "made in the apartment"
	})
	air.put("emu", "sounds", "back.syx", "made on the Air")
	eventually(t, "and the Move the Air's, through the Air's own calls", func() bool {
		return move.read("emu", "sounds", "back.syx") == "made on the Air"
	})
	// and the apartment did not become a home: a Move travels with its player
	never(t, 300*time.Millisecond, "the Move's answer opened the Air's port abroad", func() bool { return answers(air) || air.pl.ps.atHome() })
}

// A peer's addresses on a network this machine is on now are called first: an address it had at home waits out
// its seconds only when nothing here answers.
func TestAddressesHereAreCalledFirst(t *testing.T) {
	was := sweepNets
	_, here, _ := net.ParseCIDR("10.0.0.0/24")
	sweepNets = func() []*net.IPNet { return []*net.IPNet{here} }
	t.Cleanup(func() { sweepNets = was })
	got := strings.Join(hereFirst([]string{"192.168.0.52", "172.16.254.1", "10.0.0.57", "fe80::1", "10.0.0.9"}), ",")
	if got != "10.0.0.57,10.0.0.9,192.168.0.52,172.16.254.1,fe80::1" {
		t.Errorf("order: %s", got)
	}
}
