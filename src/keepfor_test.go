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

// The choice goes into a stack's file and out of it again, and out of it the file is what it was, to the byte:
// the same thing on the network as before its player kept it back.
func TestTheChoiceLeavesAStacksFileAsItWas(t *testing.T) {
	for _, raw := range []string{
		"{\n  \"pung_stack\": 1,\n  \"name\": \"Morning Set\",\n  \"modules\": []\n}\n",
		`{"name":"x","for_what":"mine","note":"\"for\":\"mine\","}`,
		`{}`,
	} {
		in, err := setStackFor([]byte(raw), forMine)
		if err != nil || stackFor(in) != forMine || !json.Valid(in) {
			t.Fatalf("kept for its player: %s (%v)", in, err)
		}
		if again, _ := setStackFor(in, forMine); string(again) != string(in) {
			t.Fatalf("kept twice changed the file: %s", again)
		}
		out, err := setStackFor(in, "")
		if err != nil || string(out) != raw || stackFor(out) != "" {
			t.Fatalf("given to everybody again, the file is not what it was:\n%q\n%q (%v)", out, raw, err)
		}
	}
	// a file where the choice stands otherwise than this puts it: taken out all the same
	out, err := setStackFor([]byte(`{"name":"x", "for": "mine"}`), "")
	if err != nil || stackFor(out) != "" || !json.Valid(out) {
		t.Fatalf("a choice written by another hand: %s (%v)", out, err)
	}
	if _, err := setStackFor([]byte(`not json`), forMine); err == nil {
		t.Fatal("something that is no stack was marked")
	}
}

// standInWithdraw: pung.live as far as a maker's own word goes (the site: account/withdraw.go): it checks the
// proof and keeps what it was told
type standInWithdraw struct {
	mu    sync.Mutex
	words []map[string]any
	down  bool // not answering
	known bool // whether the index knows the thing
	fails int
}

func newStandInWithdraw(t *testing.T) *standInWithdraw {
	t.Helper()
	s := &standInWithdraw{known: true}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/net/withdraw" {
			if strings.HasPrefix(r.URL.Path, "/v1/index/") {
				w.Write([]byte(`{"ok":true}`)) //nolint:errcheck
				return
			}
			http.NotFound(w, r)
			return
		}
		var env struct {
			Word json.RawMessage `json:"word"`
			Cert string          `json:"cert"`
			Sig  string          `json:"sig"`
		}
		json.NewDecoder(r.Body).Decode(&env) //nolint:errcheck
		id, err := verifyProof(withdrawContext, env.Cert, env.Word, env.Sig)
		var word map[string]any
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.down {
			http.Error(w, "not just now", 503)
			return
		}
		if err != nil || json.Unmarshal(env.Word, &word) != nil || word["member"] != id {
			s.fails++
			http.Error(w, "who", 403)
			return
		}
		s.words = append(s.words, word)
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "known": s.known}) //nolint:errcheck
	}))
	// (before any deployment is made, and put back after the last has ended: their loops read both)
	was, wasIndex := netDirAddress, netIndexAddress
	netDirAddress, netIndexAddress = srv.URL, srv.URL
	t.Cleanup(func() { netDirAddress, netIndexAddress = was, wasIndex; srv.Close() })
	return s
}

func (s *standInWithdraw) said() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, w := range s.words {
		out = append(out, w["kind"].(string)+":"+w["object"].(string)[:8]+":"+map[bool]string{true: "down", false: "up"}[w["down"] == true])
	}
	return out
}

// ONE CHOICE FOR EACH THING A PLAYER MADE: everybody, or their own Pungs alone. Kept for their own, a sound or a
// stack is not offered and the library says it is their choice; given to everybody again it is the SAME thing on
// the network. A thing that stays home for another reason has no choice to make. And where the thing was out,
// pung.live is told - no longer offered, then offered again - once it can be reached, and once.
func TestAPlayerKeepsAThingForTheirOwnPungsAndGivesItBack(t *testing.T) {
	netWorld(t)
	live := newStandInWithdraw(t)
	d := newDep(t, "A", true)
	joinNetwork(t, d, "Mara", netShares{Stacks: true, Presets: true})
	givePreset(t, d, "free", "Glass Harbor")
	giveStack(t, d, "Morning Set", []string{"free"})
	n, lib := d.h.netw, d.h.sounds
	pre, st := idOf(t, d, "preset", "Glass Harbor"), idOf(t, d, "stack", "Morning Set")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if share, _ := lib.shareOf("free", "Glass Harbor", nil); share != "shared" {
		t.Fatalf("a sound made here starts as %q", share)
	}

	// (pung.live is not there just now: the Pung's own round would tell it at once otherwise, before this test looks)
	live.mu.Lock()
	live.down = true
	live.mu.Unlock()
	// kept for the player's own Pungs
	if err := lib.keepSoundFor("free", "Glass Harbor", forMine); err != nil {
		t.Fatal(err)
	}
	if err := d.h.keepStackFor("Morning Set", forMine); err != nil {
		t.Fatal(err)
	}
	if offers(d, "preset", pre) || offers(d, "stack", st) {
		t.Fatal("a thing its player keeps for their own Pungs is offered")
	}
	for _, it := range n.library().items("") {
		if it.Name == "Glass Harbor" || it.Name == "Morning Set" {
			t.Fatalf("it is offered under another id: %+v", it.netLibraryItem)
		}
	}
	if share, why := lib.shareOf("free", "Glass Harbor", nil); share != "mine" || why != forMineWords {
		t.Fatalf("the library says of the sound: %q %q", share, why)
	}
	stackFile := d.h.stacks.find("", "Morning Set")
	if share, why := d.h.stackShare(stackFile); share != "mine" || why != forMineWords {
		t.Fatalf("the library says of the stack: %q %q", share, why)
	}
	// what is saved from it is not thereby "brought in": it was the player's choice, not where the sound came from
	if brought, _ := d.h.lineage("free", &soundRef{Source: "user", Name: "Glass Harbor"}); brought != "" {
		t.Fatalf("a sound saved from one its player keeps counts as %q", brought)
	}

	// pung.live is not there: nothing is lost, and it is told when it is
	n.sayWithdrawals(ctx)
	if got := live.said(); len(got) != 0 {
		t.Fatalf("said to a pung.live that does not answer: %v", got)
	}
	live.mu.Lock()
	live.down = false
	live.mu.Unlock()
	n.sayWithdrawals(ctx)
	got := strings.Join(live.said(), " ")
	if !strings.Contains(got, "preset:"+pre[:8]+":down") || !strings.Contains(got, "stack:"+st[:8]+":down") || len(live.said()) != 2 {
		t.Fatalf("pung.live was told %v", live.said())
	}
	n.sayWithdrawals(ctx)
	if len(live.said()) != 2 {
		t.Fatalf("told again what it had heard: %v", live.said())
	}

	// given to everybody again: the same things, by the same ids, and pung.live is told they are offered again
	if err := lib.keepSoundFor("free", "Glass Harbor", ""); err != nil {
		t.Fatal(err)
	}
	if err := d.h.keepStackFor("Morning Set", ""); err != nil {
		t.Fatal(err)
	}
	if !offers(d, "preset", pre) || !offers(d, "stack", st) {
		t.Fatal("given to everybody again, it is not the thing it was on the network")
	}
	n.sayWithdrawals(ctx)
	got = strings.Join(live.said(), " ")
	if !strings.Contains(got, "preset:"+pre[:8]+":up") || !strings.Contains(got, "stack:"+st[:8]+":up") || len(live.said()) != 4 {
		t.Fatalf("pung.live was told %v", live.said())
	}
	n.sayWithdrawals(ctx)
	if len(live.said()) != 4 || live.fails != 0 {
		t.Fatalf("told again, or without proof: %v (%d)", live.said(), live.fails)
	}

	// a thing nobody was ever offered: pung.live says so, and is not asked about it again
	live.mu.Lock()
	live.known = false
	live.mu.Unlock()
	lib.keepSoundFor("free", "Glass Harbor", forMine) //nolint:errcheck
	n.sayWithdrawals(ctx)
	n.sayWithdrawals(ctx)
	lib.keepSoundFor("free", "Glass Harbor", "") //nolint:errcheck
	n.sayWithdrawals(ctx)
	if len(live.said()) != 5 {
		t.Fatalf("a thing that was never out: pung.live was told %v", live.said())
	}

	// a sound that stays home for another reason has no choice to make, and is told why
	raw, _ := json.Marshal(map[string]any{"name": "Bought", "module": "free", "version": 1, "state": map[string]any{"cutoff": 0.2},
		"pung": map[string]any{"brought": homeFile}})
	root := d.h.soundsRoot()
	os.MkdirAll(filepath.Join(root, "free"), 0o755)                      //nolint:errcheck
	os.WriteFile(filepath.Join(root, "free", "Bought.json"), raw, 0o644) //nolint:errcheck
	if err := lib.keepSoundFor("free", "Bought", forMine); err == nil || !strings.Contains(err.Error(), "stays with you") {
		t.Fatalf("a sound that came as a file: %v", err)
	}
	if err := lib.keepSoundFor("free", "Glass Harbor", "everyone else"); err == nil {
		t.Fatal("a choice that is none was taken")
	}
}
