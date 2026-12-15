package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// standInWho: pung.live as far as taking one thing from a stranger needs it: the index, which says who holds a
// thing by fingerprint and nothing more (the site: index/api.go, holders), and the directory's answer to "where
// are these members" (account/net.go, who), which checks the proof as the service does.
type standInWho struct {
	mu      sync.Mutex
	holders map[string][]string  // object id -> the members that hold it
	members map[string]netMember // what the directory holds of each member
	forgot  int                  // questions still to be answered "this directory does not hold you" (it started anew)
	said    int                  // announcements taken
	who     int                  // questions answered
	fails   int                  // questions whose proof did not hold
	knows   bool                 // whether this directory knows the question at all
}

func newStandInWho(t *testing.T) *standInWho {
	t.Helper()
	s := &standInWho{holders: map[string][]string{}, members: map[string]netMember{}, knows: true}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		defer s.mu.Unlock()
		switch {
		case r.URL.Path == "/v1/index/holders":
			var call struct {
				Body struct {
					ID string `json:"id"`
				} `json:"body"`
			}
			json.Unmarshal(raw, &call) //nolint:errcheck
			out := []map[string]any{}
			for _, m := range s.holders[call.Body.ID] {
				out = append(out, map[string]any{"id": m, "online": true})
			}
			json.NewEncoder(w).Encode(map[string]any{"ok": true, "members": out, "online": len(out)}) //nolint:errcheck
		case r.URL.Path == "/v1/net/who" && s.knows:
			var env struct {
				Who  json.RawMessage `json:"who"`
				Cert string          `json:"cert"`
				Sig  string          `json:"sig"`
			}
			json.Unmarshal(raw, &env) //nolint:errcheck
			id, err := verifyProof(netWhoContext, env.Cert, env.Who, env.Sig)
			var q netWho
			if err != nil || json.Unmarshal(env.Who, &q) != nil || !strings.EqualFold(q.Member, id) {
				s.fails++
				http.Error(w, "who is asking could not be told", 403)
				return
			}
			s.who++
			if s.forgot > 0 {
				s.forgot--
				json.NewEncoder(w).Encode(map[string]any{"ok": true, "joined": false}) //nolint:errcheck
				return
			}
			out := []netMember{}
			for _, want := range q.IDs {
				if m, ok := s.members[want]; ok {
					out = append(out, m)
				}
			}
			json.NewEncoder(w).Encode(map[string]any{"ok": true, "joined": true, "members": out}) //nolint:errcheck
		case r.URL.Path == "/v1/net/announce":
			s.said++
			json.NewEncoder(w).Encode(map[string]any{"ok": true, "joined": true, "wait": 60}) //nolint:errcheck
		case strings.HasPrefix(r.URL.Path, "/v1/index/"):
			// (the Pungs' own rounds announce and ask meanwhile: an index that answered 404 would be left alone
			// for two minutes, and the take would find no index to ask)
			json.NewEncoder(w).Encode(map[string]any{"ok": true}) //nolint:errcheck
		default:
			http.NotFound(w, r)
		}
	}))
	// (set before any deployment is made, and put back after the last has ended: their loops read it)
	// (the index too: a test before this one may have left it at a stand-in of its own, which is gone)
	was, wasIndex := netDirAddress, netIndexAddress
	netDirAddress, netIndexAddress = srv.URL, srv.URL
	t.Cleanup(func() { netDirAddress, netIndexAddress = was, wasIndex; srv.Close() })
	return s
}

// holds: the directory holds d (it announced), and the index knows it holds that object
func (s *standInWho) holds(d *dep, object string) {
	n := d.h.netw
	sg, _ := n.heldGrant()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.members[n.id.Fingerprint] = netMember{ID: n.id.Fingerprint, Nick: n.nick(), Grant: sg, Shares: n.shares(),
		Version: buildVersion, Addrs: []string{fmt.Sprintf("127.0.0.1:%d", n.port)}}
	if object != "" {
		s.holders[object] = append(s.holders[object], n.id.Fingerprint)
	}
}

// A THING WHOSE ONLY HOLDER THIS PUNG HAS NEVER MET IS TAKEN. The index says who holds it, by fingerprint; the
// directory says where that member is and hands the grant that makes it one; the Pung greets it and takes the
// thing. Until 2026-12-15 the index's answer was all there was, a fingerprint introduced nobody, and a preset of
// one maker's could be taken only by a Pung the directory had named that maker by chance.
func TestAThingWhoseHolderWasNeverMetIsTaken(t *testing.T) {
	netWorld(t)
	live := newStandInWho(t)
	maker, mine := newDep(t, "A", true), newDep(t, "B", true)
	joinNetwork(t, maker, "Mara", netShares{Stacks: true, Presets: true})
	joinNetwork(t, mine, "Bo", netShares{Stacks: true, Presets: true})
	givePreset(t, maker, "free", "Glass Harbor")
	var id string
	for _, it := range maker.h.netw.library().items("preset") {
		if it.Name == "Glass Harbor" {
			id = it.ID
		}
	}
	if id == "" {
		t.Fatal("the maker does not offer the preset")
	}
	if len(mine.h.netw.known()) != 0 {
		t.Fatal("the two have met: this test is of strangers")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	live.holds(maker, id)

	// a directory from before the question (it answers 404): nobody is introduced, and the Pung says so plainly
	live.mu.Lock()
	live.knows = false
	live.mu.Unlock()
	if _, err := mine.h.netw.takeObject(ctx, "preset", id); err == nil || len(presetFiles(mine, "Glass Harbor")) != 0 {
		t.Fatalf("with a directory that cannot say where the holder is, the take answered %v", err)
	}

	// a directory that started anew does not hold this Pung: it announces, asks again, and takes the preset
	live.mu.Lock()
	live.knows, live.forgot, live.who = true, 1, 0
	live.mu.Unlock()
	name, err := mine.h.netw.takeObject(ctx, "preset", id)
	if err != nil || name != "Glass Harbor" {
		t.Fatalf("a preset whose holder this Pung had never met: %q %v", name, err)
	}
	if got := presetFiles(mine, "Glass Harbor"); len(got) != 1 {
		t.Fatalf("it is here %d times: %v", len(got), got)
	}
	if m := mine.h.netw.memberByID(maker.h.netw.id.Fingerprint); m == nil || m.Nick != "Mara" {
		t.Fatalf("the holder is not a member here afterwards: %+v", m)
	}
	live.mu.Lock()
	asked, fails := live.who, live.fails
	live.mu.Unlock()
	if asked != 2 || fails != 0 {
		t.Fatalf("the directory was asked %d times (once refused for not holding the asker, once answered), %d without proof", asked, fails)
	}

	// a holder the directory names WITHOUT a grant of pung.live's is nobody: a directory that lied introduces no one
	other := newDep(t, "C", true)
	joinNetwork(t, other, "Cy", netShares{Stacks: true, Presets: true})
	givePreset(t, other, "free", "Tin Roof Rain")
	var id2 string
	for _, it := range other.h.netw.library().items("preset") {
		if it.Name == "Tin Roof Rain" {
			id2 = it.ID
		}
	}
	live.holds(other, id2)
	live.mu.Lock()
	m := live.members[other.h.netw.id.Fingerprint]
	m.Grant = signedGrant{Grant: m.Grant.Grant, Sig: "AAAA"}
	live.members[other.h.netw.id.Fingerprint] = m
	live.mu.Unlock()
	if _, err := mine.h.netw.takeObject(ctx, "preset", id2); err == nil {
		t.Fatal("a member whose grant does not hold was taken from")
	}
	if mine.h.netw.memberByID(other.h.netw.id.Fingerprint) != nil {
		t.Fatal("a member whose grant does not hold is in the roster")
	}
}
