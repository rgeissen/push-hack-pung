package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// standInWants: pung.live's side of the wants (the site's account/wants.go), as far as a Pung sees it: it checks
// the proof as the service does, hands out what a test puts on the list, and keeps what each Pung said
type standInWants struct {
	mu    sync.Mutex
	list  []wantHanded          // what the account asked for and nobody has yet
	asks  map[string][]wantsAsk // by deployment
	in    bool                  // whether the asker is in the account
	fails int                   // questions whose proof did not hold
	down  bool                  // pung.live is not answering
	name  *string               // the account's name in the network, where this pung.live says one
}

func newStandInWants(t *testing.T) *standInWants {
	t.Helper()
	s := &standInWants{asks: map[string][]wantsAsk{}, in: true}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/wants/ask" {
			http.NotFound(w, r)
			return
		}
		s.mu.Lock()
		down := s.down
		s.mu.Unlock()
		if down {
			http.Error(w, "not just now", 503)
			return
		}
		var env struct {
			Ask  json.RawMessage `json:"ask"`
			Cert string          `json:"cert"`
			Sig  string          `json:"sig"`
		}
		json.NewDecoder(r.Body).Decode(&env) //nolint:errcheck
		id, err := verifyProof(wantsContext, env.Cert, env.Ask, env.Sig)
		var a wantsAsk
		s.mu.Lock()
		defer s.mu.Unlock()
		if err != nil || json.Unmarshal(env.Ask, &a) != nil || !strings.EqualFold(a.Member, id) {
			s.fails++
			http.Error(w, "who is asking could not be told", 403)
			return
		}
		s.asks[id] = append(s.asks[id], a)
		if !s.in {
			json.NewEncoder(w).Encode(map[string]any{"ok": true, "in": false}) //nolint:errcheck
			return
		}
		done := map[string]bool{}
		for _, h := range a.Have {
			done[h] = true
		}
		for _, c := range a.Cannot {
			done[c.ID] = true
		}
		left := s.list[:0:0]
		for _, x := range s.list {
			if !done[x.ID] {
				left = append(left, x)
			}
		}
		s.list = left
		out := map[string]any{"ok": true, "in": true, "wants": s.list, "wait": 15}
		if s.name != nil {
			out["name"] = *s.name
		}
		json.NewEncoder(w).Encode(out) //nolint:errcheck
	}))
	// (made before any deployment of the test, and put back after the last has ended: their loops read it)
	was := netDirAddress
	netDirAddress = srv.URL
	t.Cleanup(func() { netDirAddress = was; srv.Close() })
	return s
}

func (s *standInWants) want(w ...wantHanded) {
	s.mu.Lock()
	s.list = append(s.list, w...)
	s.mu.Unlock()
}

// said: everything one deployment said it has and cannot take, over all its questions
func (s *standInWants) said(d *dep) (have []string, cannot map[string]string, questions int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cannot = map[string]string{}
	for _, a := range s.asks[d.pl.ps.id.Fingerprint] {
		have = append(have, a.Have...)
		for _, c := range a.Cannot {
			cannot[c.ID] = c.Why
		}
	}
	return have, cannot, len(s.asks[d.pl.ps.id.Fingerprint])
}

func presetFiles(d *dep, has string) []string {
	var out []string
	filepath.Walk(d.h.dataDir, func(p string, fi os.FileInfo, err error) error { //nolint:errcheck
		if err == nil && !fi.IsDir() && strings.Contains(filepath.Base(p), has) && strings.HasSuffix(p, ".json") &&
			!strings.Contains(p, string(filepath.Separator)+"network"+string(filepath.Separator)) {
			out = append(out, p)
		}
		return nil
	})
	return out
}

// WHAT A PLAYER ASKED FOR ON PUNG.LIVE IS TAKEN ON THEIR PUNG BY ITSELF: a
// preset and a stack of another player's, by the ids pung.live's page shows.
// The Pung says what it has; asked again it takes nothing a second time.
func TestWhatWasAskedForOnPungLiveIsTakenHere(t *testing.T) {
	netWorld(t)
	live := newStandInWants(t)
	maker, mine := newDep(t, "A", true), newDep(t, "B", true)
	joinNetwork(t, maker, "Mara", netShares{Stacks: true, Presets: true})
	joinNetwork(t, mine, "Bo", netShares{Stacks: true, Presets: true})
	givePreset(t, maker, "free", "Glass Harbor")
	giveStack(t, maker, "Morning Set", []string{"free"})
	meet(t, maker, mine)
	meet(t, mine, maker)
	greetBoth(t, maker, mine)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	maker.h.netw.sayRound(ctx)
	mine.h.netw.sayRound(ctx)
	ids := map[string]netObject{}
	for _, o := range netObjects(t, mine) {
		ids[o.Name] = o
	}
	preset, stack := ids["Glass Harbor"], ids["Morning Set"]
	if preset.ID == "" || stack.ID == "" {
		t.Fatalf("the network does not show the maker's things: %v", objectNames(ids))
	}

	if wait := mine.pl.wantsRound(ctx); wait < wantsLeast {
		t.Fatalf("with nothing asked for, the next look is in %v", wait)
	}
	if len(presetFiles(mine, "Glass Harbor")) != 0 {
		t.Fatal("something was taken that nobody asked for")
	}

	live.want(wantHanded{Kind: "preset", ID: preset.ID}, wantHanded{Kind: "stack", ID: stack.ID})
	if wait := mine.pl.wantsRound(ctx); wait > 30*time.Second {
		t.Errorf("pung.live said to look again in 15 seconds, and the next look is in %v", wait)
	}
	if got := presetFiles(mine, "Glass Harbor"); len(got) != 1 {
		t.Fatalf("the preset asked for on pung.live is here %d times: %v", len(got), got)
	}
	if got := presetFiles(mine, "Morning Set"); len(got) != 1 {
		t.Fatalf("the stack asked for on pung.live is here %d times: %v", len(got), got)
	}
	have, cannot, _ := live.said(mine)
	if strings.Join(have, ",") != preset.ID+","+stack.ID || len(cannot) != 0 {
		t.Fatalf("the Pung said it has %v and cannot take %v", have, cannot)
	}

	// pung.live hands the same two again (its answer was lost, say): nothing is taken twice
	live.want(wantHanded{Kind: "preset", ID: preset.ID}, wantHanded{Kind: "stack", ID: stack.ID})
	mine.pl.wantsRound(ctx)
	if a, b := presetFiles(mine, "Glass Harbor"), presetFiles(mine, "Morning Set"); len(a) != 1 || len(b) != 1 {
		t.Fatalf("handed the same things again, the Pung has %v and %v", a, b)
	}
	if live.fails != 0 {
		t.Fatalf("%d of the Pung's questions did not prove who asked", live.fails)
	}
}

// A PUNG THAT CANNOT TAKE A THING SAYS WHY, in the words its own page would
// use, and takes nothing: one that shares no presets (it is both ways or
// neither), a thing nobody it can reach holds, and something that is no
// thing of the network's at all.
func TestAPungSaysWhyItCannotTakeWhatWasAskedFor(t *testing.T) {
	netWorld(t)
	live := newStandInWants(t)
	maker, closed := newDep(t, "A", true), newDep(t, "C", true)
	joinNetwork(t, maker, "Mara", netShares{Stacks: true, Presets: true})
	joinNetwork(t, closed, "Cy", netShares{}) // sharing no presets: out of the network
	sharesNothing(t, closed)
	givePreset(t, maker, "free", "Glass Harbor")
	meet(t, maker, closed)
	meet(t, closed, maker)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	maker.h.netw.sayRound(ctx)
	var id string
	for _, it := range maker.h.netw.library().items("preset") {
		if it.Name == "Glass Harbor" {
			id = it.ID
		}
	}
	if id == "" {
		t.Fatal("the maker does not offer the preset")
	}
	nobody := strings.Repeat("ab", 32)

	live.want(wantHanded{Kind: "preset", ID: id}, wantHanded{Kind: "preset", ID: "not-an-id"}, wantHanded{Kind: "module", ID: nobody})
	closed.pl.wantsRound(ctx)
	have, cannot, _ := live.said(closed)
	if len(have) != 0 || len(presetFiles(closed, "Glass Harbor")) != 0 {
		t.Fatalf("a Pung that shares no presets took one: %v", have)
	}
	// (sharing no presets, it is out of the network: the owner, 2026-12-20)
	if why := cannot[id]; !strings.Contains(why, "not in the network") {
		t.Errorf("why the preset could not be taken: %q", why)
	}
	if why := cannot["not-an-id"]; !strings.Contains(why, "not a thing of the network") {
		t.Errorf("why something that is no id could not be taken: %q", why)
	}
	if why := cannot[nobody]; !strings.Contains(why, "does not know what a module is") {
		t.Errorf("why a kind this Pung does not take could not be taken: %q", why)
	}

	// THE PLAYER SWITCHES SHARING ON, having read why on pung.live: the Pung says with its next question that
	// something has changed here (once), pung.live hands the preset again, and it is taken
	freshAsks := func() int {
		live.mu.Lock()
		defer live.mu.Unlock()
		n := 0
		for _, a := range live.asks[closed.pl.ps.id.Fingerprint] {
			if a.Fresh {
				n++
			}
		}
		return n
	}
	if freshAsks() != 0 {
		t.Fatal("a question said something had changed here before anything had")
	}
	raw, _ := json.Marshal(sharingRule(closed.h.settings.get(), map[string]any{"share_stacks": true, "share_presets": true}))
	if _, err := closed.h.settings.update(raw); err != nil {
		t.Fatal(err)
	}
	closed.h.netw.scanLibrary()
	closed.pl.wantsFresh() // (what the switch on the Pung's page does: netapi.go)
	select {               // (the watch's own kick: this test asks by hand)
	case <-closed.pl.wantNow:
	default:
	}
	greetBoth(t, maker, closed) // (the maker hears that this one shares now)
	live.want(wantHanded{Kind: "preset", ID: id})
	closed.pl.wantsRound(ctx)
	closed.pl.wantsRound(ctx)
	if freshAsks() != 1 {
		t.Fatalf("after the player's change %d questions said so (one does, and the next does not)", freshAsks())
	}
	if got := presetFiles(closed, "Glass Harbor"); len(got) != 1 {
		t.Fatalf("with sharing on, the preset asked for on pung.live is here %d times", len(got))
	}
}

// A PUNG ASKS ONLY FOR ITS OWN ACCOUNT, AND ONLY WHILE IT IS IN ONE. In no
// account it asks nothing at all; told it is not in the account, it takes
// nothing; and pung.live not answering changes nothing.
func TestAPungAsksForItsOwnAccountsWantsOnly(t *testing.T) {
	netWorld(t)
	live := newStandInWants(t)
	alone := newDep(t, "N", true) // (never signed in)
	in := newDep(t, "B", true)
	joinNetwork(t, in, "Bo", netShares{Stacks: true, Presets: true})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	live.want(wantHanded{Kind: "preset", ID: strings.Repeat("ab", 32)})
	if wait := alone.pl.wantsRound(ctx); wait != wantsMost {
		t.Errorf("a Pung in no account looks again in %v", wait)
	}
	if _, _, n := live.said(alone); n != 0 {
		t.Fatalf("a Pung in no account asked pung.live %d times", n)
	}

	live.mu.Lock()
	live.in = false
	live.mu.Unlock()
	in.pl.wantsRound(ctx)
	have, cannot, n := live.said(in)
	if n != 1 || len(have) != 0 || len(cannot) != 0 {
		t.Fatalf("told it is not in the account, the Pung asked %d times and said %v, %v", n, have, cannot)
	}
	_, account, _ := in.pl.ps.held()
	live.mu.Lock()
	asked := live.asks[in.pl.ps.id.Fingerprint][0].Account
	live.mu.Unlock()
	if asked != account || account == "" {
		t.Errorf("the Pung asked for account %q and is in %q", asked, account)
	}

	live.mu.Lock()
	live.down = true // (pung.live does not answer)
	live.mu.Unlock()
	if wait := in.pl.wantsRound(ctx); wait != wantsEvery {
		t.Errorf("with pung.live silent the next look is in %v", wait)
	}
}

// THE ACCOUNT'S NAME COMES WITH THE WANTS' ANSWER, which a Pung asks for every minute and a half: a name its
// player changed on another Pung or on their account page is this Pung's then, not ten minutes on. A name its
// player just set HERE is not undone by it, and "the account has no name" wipes nothing (an account from before
// names were the account's takes the one its Pung has, with that Pung's next announcement).
func TestTheAccountsNameComesWithTheWants(t *testing.T) {
	netWorld(t)
	live := newStandInWants(t)
	d := newDep(t, "B", true)
	joinNetwork(t, d, "Bo", netShares{Stacks: true, Presets: true})
	n := d.h.netw
	n.mu.Lock()
	n.self.NickSet = false // (pung.live has heard the name this Pung has)
	n.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	say := func(name string) {
		live.mu.Lock()
		live.name = &name
		live.mu.Unlock()
		d.pl.wantsRound(ctx)
	}
	d.pl.wantsRound(ctx) // (a pung.live that says no name at all)
	if n.nick() != "Bo" {
		t.Fatalf("with nothing said of a name, the Pung is called %q", n.nick())
	}
	say("")
	if n.nick() != "Bo" {
		t.Fatalf("told the account has no name yet, the Pung lost its own: %q", n.nick())
	}
	say("Bo Diddley")
	if n.nick() != "Bo Diddley" {
		t.Fatalf("the name changed elsewhere is not this Pung's: %q", n.nick())
	}
	n.setNick("Bo D") // (set here, and not heard by pung.live yet)
	say("Bo Diddley")
	if n.nick() != "Bo D" {
		t.Fatalf("a name set here was undone by the account's older one: %q", n.nick())
	}
}

// A COLLECTION OF WHICH NOT EVERYTHING CAME IS NOT YET HAD: the Pung says how many of its presets could not be had,
// pung.live keeps it wanted, and the next try completes it - then it is had, once.
func TestACollectionAskedForIsHadWhenAllOfItCame(t *testing.T) {
	netWorld(t)
	live := newStandInWants(t)
	maker, mine := newDep(t, "A", true), newDep(t, "B", true)
	joinNetwork(t, maker, "Mara", netShares{Stacks: true, Presets: true})
	joinNetwork(t, mine, "Bo", netShares{Stacks: true, Presets: true})
	givePreset(t, maker, "free", "Worn Reel")
	givePreset(t, maker, "free", "Spool")
	col, err := maker.h.colls.create("Night Tape", "violet")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Worn Reel", "Spool"} {
		if err := maker.h.colls.put(col.ID, collItem{Kind: "preset", Module: "free", Name: name}, true); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := maker.h.colls.share(col.ID, true); err != nil {
		t.Fatal(err)
	}
	id := idOf(t, maker, kindCollection, "Night Tape")
	meet(t, maker, mine)
	meet(t, mine, maker)
	greetBoth(t, maker, mine)
	time.Sleep(5 * netChangedIn) // (the maker's library is read and said: what follows happens behind its back)
	// one of its presets is not to be had just now (its file is away, as a disk would lose it)
	var away string
	var raw []byte
	for _, it := range maker.h.netw.library().items("preset") {
		if it.Name == "Spool" {
			away = it.path
			raw, _ = os.ReadFile(away)
			os.Remove(away) //nolint:errcheck
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	live.want(wantHanded{Kind: kindCollection, ID: id})
	mine.pl.wantsRound(ctx)
	have, cannot, _ := live.said(mine)
	if len(have) != 0 || !strings.Contains(cannot[id], "1 of its presets could not be had just now") {
		t.Fatalf("with one preset not to be had, the Pung said it has %v and cannot %v", have, cannot)
	}
	if got := presetFiles(mine, "Worn Reel"); len(got) != 1 {
		t.Fatalf("the preset that could be had is here %d times", len(got))
	}
	// it is to be had again: the next try completes the collection, and nothing is there twice
	os.WriteFile(away, raw, 0o644) //nolint:errcheck
	live.want(wantHanded{Kind: kindCollection, ID: id})
	mine.pl.wantsRound(ctx)
	have, _, _ = live.said(mine)
	if len(have) != 1 || have[0] != id {
		t.Fatalf("completed, the Pung said it has %v", have)
	}
	if a, b := presetFiles(mine, "Worn Reel"), presetFiles(mine, "Spool"); len(a) != 1 || len(b) != 1 {
		t.Fatalf("completed, its presets are here %d and %d times", len(a), len(b))
	}
}
