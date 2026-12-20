package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestTheNetworkIsThePlayersChoice: one choice for all of a player's Pungs (netchoice.go; the owner, 2026-12-20). A
// press on one Pung's page is stamped; another of the player's Pungs takes it from that Pung's greeting, the newer
// word winning and an older one changing nothing; switched off there, it leaves.
func TestTheNetworkIsThePlayersChoice(t *testing.T) {
	netWorld(t)
	a, b := newDep(t, "A", true), newDep(t, "B", true)
	signedInAlone(t, a)
	signedInAlone(t, b)
	if a.h.netw.on() || b.h.netw.on() {
		t.Fatal("a signed-in Pung is in the network before its player switched it on")
	}
	// the press on A's page
	mux := http.NewServeMux()
	a.h.networkRoutes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/network/on", strings.NewReader(`{"on":true}`)))
	if rec.Code != 200 {
		t.Fatalf("switching on: %d %s", rec.Code, rec.Body.String())
	}
	mine := a.h.myChoice()
	if !mine.On || !mine.Stacks || mine.At.IsZero() {
		t.Fatalf("A's choice after the press: %+v", mine)
	}
	// B hears it in A's greeting
	if !b.h.applyChoice(a.h.myChoice(), "A") {
		t.Fatal("B did not take the player's newer choice")
	}
	if s := b.h.settings.get(); !s.SharePresets || !s.ShareStacks || s.NetworkOff || !s.NetChoiceAt.Equal(mine.At) {
		t.Fatalf("B after the player's choice: %+v", s)
	}
	// an older word changes nothing
	old := &netChoice{On: false, At: mine.At.Add(-time.Minute)}
	if b.h.applyChoice(old, "an older word") {
		t.Fatal("an older choice was taken")
	}
	if !b.h.settings.get().SharePresets {
		t.Fatal("an older choice switched B off")
	}
	// the player switches stacks off on B: A follows, still in
	later := &netChoice{On: true, Stacks: false, At: mine.At.Add(time.Minute)}
	b.h.applyChoice(later, "B's page")
	a.h.applyChoice(b.h.myChoice(), "B")
	if s := a.h.settings.get(); !s.SharePresets || s.ShareStacks {
		t.Fatalf("A after stacks went off on B: presets %v stacks %v", s.SharePresets, s.ShareStacks)
	}
	// and out, everywhere
	out := &netChoice{On: false, At: later.At.Add(time.Minute)}
	if !a.h.applyChoice(out, "pung.live") {
		t.Fatal("A did not take the player's word to leave")
	}
	if a.h.netw.on() || a.h.settings.get().SharePresets {
		t.Fatal("A is still in the network after its player left it")
	}
	// a Pung that never made a choice since this says what it shares, never as a newer word
	if b.h.applyChoice(&netChoice{On: false}, "a Pung from before") {
		t.Fatal("a choice with no time was taken as a newer word")
	}
}

// TestKeepingInStepIsThePlayersChoice: the inner circle's switch, the same way (netchoice.go)
func TestKeepingInStepIsThePlayersChoice(t *testing.T) {
	netWorld(t)
	a, b := newDep(t, "A", true), newDep(t, "B", true)
	// the press on A's page (Pung's own settings call, as the page sends it)
	mux := http.NewServeMux()
	a.h.settingsRoutes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/settings", strings.NewReader(`{"no_peer_sync":true}`)))
	if rec.Code != 200 {
		t.Fatalf("switching off: %d %s", rec.Code, rec.Body.String())
	}
	c := a.h.mySyncChoice()
	if c.On || c.At.IsZero() {
		t.Fatalf("A's word after the press: %+v", c)
	}
	// B hears it in A's greeting (a Pung that is off still greets: exchangeMsg.Off)
	raw, _ := json.Marshal(peerHello{SyncChoice: c})
	var hello peerHello
	json.Unmarshal(raw, &hello) //nolint:errcheck
	if !b.h.applySyncChoice(hello.SyncChoice, "A") || !b.h.settings.get().NoPeerSync {
		t.Fatal("B did not stop keeping in step with the player's word")
	}
	if b.h.applySyncChoice(&syncChoice{On: true, At: c.At.Add(-time.Second)}, "an older word") || !b.h.settings.get().NoPeerSync {
		t.Fatal("an older word turned it on again")
	}
	if !b.h.applySyncChoice(&syncChoice{On: true, At: c.At.Add(time.Second)}, "pung.live") || b.h.settings.get().NoPeerSync {
		t.Fatal("the player's newer word did not turn it on again")
	}
}

// TestAPungOutOfTheNetworkStillSeesIt: browse always (the owner, 2026-12-20): a signed-in Pung that is out reads
// pung.live's public index - its own parameters, nothing of who asks - and says it can only look
func TestAPungOutOfTheNetworkStillSeesIt(t *testing.T) {
	netWorld(t)
	var asked string
	idx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/index/public" {
			http.NotFound(w, r)
			return
		}
		asked = r.URL.RawQuery
		writeJSON(w, 200, map[string]any{"objects": []map[string]any{{"id": strings.Repeat("ab", 32), "kind": "preset", "name": "Glass Harbor", "by": "Mara"}}, "total": 1})
	}))
	defer idx.Close()
	was := netIndexAddress
	netIndexAddress = idx.URL
	defer func() { netIndexAddress = was }()

	a := newDep(t, "A", true)
	mux := http.NewServeMux()
	a.h.networkRoutes(mux)
	find := func() map[string]any {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/network/find?kind=preset&q=glass&plays=1&ask=1", nil))
		var out map[string]any
		json.Unmarshal(rec.Body.Bytes(), &out) //nolint:errcheck
		return out
	}
	// in no account: nothing is asked of pung.live at all
	if out := find(); out["browse_only"] == true || asked != "" {
		t.Fatalf("a Pung in no account asked pung.live's index: %v (%q)", out, asked)
	}
	signedInAlone(t, a) // signed in, out of the network
	out := find()
	if out["browse_only"] != true || out["total"] != float64(1) {
		t.Fatalf("a signed-in Pung out of the network sees: %v", out)
	}
	if strings.Contains(asked, "plays") || strings.Contains(asked, "ask") || !strings.Contains(asked, "q=glass") {
		t.Fatalf("what pung.live's index was asked: %q", asked)
	}
}
