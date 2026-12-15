package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// WHAT A PLAYER SAVES IS SAID TO THE NETWORK ONCE THEIR HAND IS STILL, not at the next round: a save, a rename or a
// removal tells the network's loop (peersKick, libraryChanged), which waits until nothing more has come for
// netChangedIn and then reads the library and makes its round. Until 2026-12-15 a new preset waited for the next
// round, up to five minutes: a maker who saved one and looked at their page on pung.live did not find it.
func TestAChangeIsSaidOnceThePlayersHandIsStill(t *testing.T) {
	netWorld(t)
	n := &network{changed: make(chan struct{}, 1)}
	h := &Host{netw: n}

	// a save tells it, and telling it never blocks, however often
	for i := 0; i < 5; i++ {
		h.peersKick()
	}
	select {
	case <-n.changed:
	default:
		t.Fatal("a save did not tell the network")
	}
	(&Host{}).peersKick() // (a Pung with no network at all: nothing to tell)

	// a burst of saves is one announcement, made when it is over
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var last time.Time
	go func() {
		for i := 0; i < 6; i++ {
			time.Sleep(netChangedIn / 3)
			last = time.Now()
			n.libraryChanged()
		}
	}()
	start := time.Now()
	if !n.settle(ctx) {
		t.Fatal("it gave up while the Pung runs")
	}
	if since := time.Since(last); since < netChangedIn*9/10 || time.Since(start) < 2*netChangedIn {
		t.Fatalf("it spoke %v after the last of six saves, %v after the first (netChangedIn %v)", since, time.Since(start), netChangedIn)
	}

	// and a Pung that ends meanwhile says nothing
	cancel()
	if n.settle(ctx) {
		t.Fatal("it spoke after the Pung had ended")
	}
}

// A PLAYER'S NEW NAME IS ON PUNG.LIVE AT ONCE. The index names a thing's maker by the name in the grant its
// announcement comes with; the grant is the directory's, made at this Pung's last announcement there. A name set
// after that reached the index with the next grant and the next announcement of the library, which for a library
// that had not changed was up to six hours on: the player's things stood under no name and their maker's page was
// empty. Found on the stage, 2026-12-15.
func TestAPlayersNewNameReachesTheIndexAtOnce(t *testing.T) {
	netWorld(t)
	dir := newStandInDirectory(t)
	inner := dir.serve()
	var mu sync.Mutex
	var names []string // the name in the grant each announcement of the library came with
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/index/announce" {
			var env struct {
				Grant signedGrant `json:"grant"`
			}
			raw, _ := io.ReadAll(r.Body)
			json.Unmarshal(raw, &env) //nolint:errcheck
			name := "?"
			if g, err := readNetGrant(env.Grant, time.Now()); err == nil {
				name = g.Nick
			}
			mu.Lock()
			names = append(names, name)
			mu.Unlock()
		}
		if strings.HasPrefix(r.URL.Path, "/v1/index/") {
			w.Write([]byte(`{"ok":true}`)) //nolint:errcheck
			return
		}
		inner.Config.Handler.ServeHTTP(w, r)
	}))
	// (before any deployment is made, and put back after the last has ended: their loops read both)
	was, wasIndex := netDirAddress, netIndexAddress
	netDirAddress, netIndexAddress = srv.URL, srv.URL
	t.Cleanup(func() { netDirAddress, netIndexAddress = was, wasIndex; srv.Close() })

	d := newDep(t, "A", true)
	netSounds(d)
	signedInAlone(t, d)
	dir.mu.Lock()
	dir.known[d.h.netw.id.Fingerprint] = "account-A"
	dir.mu.Unlock()
	raw, _ := json.Marshal(map[string]any{"share_stacks": true, "share_presets": true})
	if _, err := d.h.settings.update(raw); err != nil {
		t.Fatal(err)
	}
	givePreset(t, d, "free", "Glass Harbor")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	said := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), names...)
	}
	n := d.h.netw
	n.round(ctx)
	first := said()
	if len(first) == 0 || first[len(first)-1] != "" {
		t.Fatalf("before the player has a name, the library was announced under %q", first)
	}
	// a round with nothing changed announces nothing again (which is why a new name used to wait)
	n.round(ctx)
	if got := said(); len(got) != len(first) {
		t.Fatalf("an unchanged library was announced again: %q", got)
	}

	n.setNick("Mara")
	n.round(ctx)
	got := said()
	if len(got) <= len(first) || got[len(got)-1] != "Mara" {
		t.Fatalf("after the player named themselves, the library was announced under %q", got)
	}
	// the same name set again is no change, and nothing is said again (the Pung's own loop makes its rounds
	// beside this test's: what it was woken to say is let through first)
	time.Sleep(4 * netRound)
	got = said()
	n.setNick("Mara")
	n.round(ctx)
	time.Sleep(4 * netRound)
	if again := said(); len(again) != len(got) {
		t.Fatalf("the same name set again announced the library again: %q", again)
	}

	// A NAME SET WHILE AN ANNOUNCEMENT WAS ON ITS WAY STAYS: that announcement's answer brings a grant with the
	// name before, and until 2026-12-15 it put the old name back
	n.setNick("Mara Lind")
	if _, err := n.takeGrant(signNetGrant(t, n.id.Fingerprint, "Mara", 30*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n.nick() != "Mara Lind" {
		t.Fatalf("a grant with the name before put it back: %q", n.nick())
	}
	// and a player who took their name away has none: a grant names nobody
	n.setNick("")
	n.takeGrant(signNetGrant(t, n.id.Fingerprint, "Mara", 30*24*time.Hour)) //nolint:errcheck
	if n.nick() != "" {
		t.Fatalf("a grant gave a name to a player who has none: %q", n.nick())
	}
}
