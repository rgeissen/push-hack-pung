package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"crypto/ed25519"
)

// standInNames: pung.live's directory as far as a player's name goes (the site: account/maker.go, net.go): the
// name is the account's, a Pung's own word is taken where the account has none or where the Pung says its player
// just set it, some names are refused, and every answer says which name the account has.
type standInNames struct {
	mu      sync.Mutex
	account string            // the account's name
	refused map[string]string // a name -> why it cannot be had
	asked   []netAnnounce
	during  func() // run while an announcement is being answered
	silent  bool   // a directory from before names were the account's: it says nothing of one
}

func newStandInNames(t *testing.T) *standInNames {
	t.Helper()
	s := &standInNames{refused: map[string]string{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/net/announce" {
			if strings.HasPrefix(r.URL.Path, "/v1/index/") {
				w.Write([]byte(`{"ok":true}`)) //nolint:errcheck
				return
			}
			http.NotFound(w, r)
			return
		}
		var in struct {
			Announce json.RawMessage `json:"announce"`
			Cert     string          `json:"cert"`
			Sig      string          `json:"sig"`
		}
		json.NewDecoder(r.Body).Decode(&in) //nolint:errcheck
		id, err := verifyNetProof(in.Cert, in.Announce, in.Sig)
		var a netAnnounce
		if err != nil || json.Unmarshal(in.Announce, &a) != nil {
			http.Error(w, "who", 403)
			return
		}
		s.mu.Lock()
		during := s.during
		s.during = nil
		s.mu.Unlock()
		if during != nil {
			during()
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.asked = append(s.asked, a)
		why := ""
		if (a.Rename && a.Nick != s.account) || (!a.Rename && s.account == "" && a.Nick != "") {
			if w := s.refused[a.Nick]; w != "" {
				why = w
			} else {
				s.account = a.Nick
			}
		}
		g := netGrant{V: 1, Kind: netGrantKind, Account: "account-names", Member: id, Nick: s.account,
			Issued: time.Now().UTC(), Expires: time.Now().UTC().Add(30 * 24 * time.Hour)}
		raw, _ := json.Marshal(g)
		sg := signedGrant{Grant: base64.StdEncoding.EncodeToString(raw),
			Sig: base64.StdEncoding.EncodeToString(ed25519.Sign(peerWorldKey, append([]byte(netGrantContext), raw...)))}
		out := map[string]any{"ok": true, "joined": true, "grant": sg, "wait": 60}
		if !s.silent {
			out["name"] = s.account
			if why != "" {
				out["name_error"] = why
			}
		}
		json.NewEncoder(w).Encode(out) //nolint:errcheck
	}))
	// (before any deployment is made, and put back after the last has ended: their loops read both)
	was, wasIndex := netDirAddress, netIndexAddress
	netDirAddress, netIndexAddress = srv.URL, srv.URL
	t.Cleanup(func() { netDirAddress, netIndexAddress = was, wasIndex; srv.Close() })
	return s
}

func (s *standInNames) name() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.account
}

// A PLAYER'S NAME IS THEIR ACCOUNT'S, on every Pung of theirs. Set on a Pung, it is asked of pung.live at once
// and the player is told how it ended: taken, or why not, with the name they had before still theirs. A name
// changed elsewhere (another of their Pungs, their account page) is this Pung's at its next announcement. A name
// set while an announcement was on its way is not undone by that announcement's answer.
func TestAPlayersNameIsTheirAccountsOnEveryPung(t *testing.T) {
	netWorld(t)
	live := newStandInNames(t)
	live.refused["Lucy Blake"] = "That name is kept for the maker it belongs to."
	d := newDep(t, "A", true)
	netSounds(d)
	signedInAlone(t, d)
	switchedOn(t, d)
	n := d.h.netw
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	n.round(ctx)

	// set here: the account's, at once
	if name, why := n.rename(ctx, "Mara"); name != "Mara" || why != "" || live.name() != "Mara" {
		t.Fatalf("a free name set on the Pung: %q %q, and the account is called %q", name, why, live.name())
	}
	if n.nameUnsaid() {
		t.Fatal("a name that was taken still counts as unsaid")
	}
	// a name that cannot be had: told why, and the one before is still the player's, here and at pung.live
	name, why := n.rename(ctx, "Lucy Blake")
	if name != "Mara" || !strings.Contains(why, "kept for the maker") || live.name() != "Mara" {
		t.Fatalf("a name that is kept back: the Pung has %q (%q), the account %q", name, why, live.name())
	}
	if st := n.status(); st["nick"] != "Mara" || st["nick_error"] != why {
		t.Fatalf("the page is told %v / %v", st["nick"], st["nick_error"])
	}
	// the same name again clears what was said of the other
	if _, why := n.rename(ctx, "Mara"); why != "" {
		t.Fatalf("the name the player has, set again: %q", why)
	}

	// changed elsewhere: this Pung has it at its next announcement, with nothing done here
	live.mu.Lock()
	live.account = "Mara Lind"
	live.mu.Unlock()
	if _, err := n.dir.announce(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if n.nick() != "Mara Lind" || live.name() != "Mara Lind" {
		t.Fatalf("a name changed elsewhere: the Pung has %q, the account %q", n.nick(), live.name())
	}

	// set here while an announcement is on its way: that announcement's answer (the name before) does not undo
	// it, and the next says it
	live.mu.Lock()
	live.during = func() { n.setNick("Mara L") }
	live.mu.Unlock()
	if _, err := n.dir.announce(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if n.nick() != "Mara L" || !n.nameUnsaid() {
		t.Fatalf("a name set while an announcement was on its way: the Pung has %q (unsaid: %v)", n.nick(), n.nameUnsaid())
	}
	if _, err := n.dir.announce(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if live.name() != "Mara L" || n.nick() != "Mara L" || n.nameUnsaid() {
		t.Fatalf("and after the next: the account %q, the Pung %q", live.name(), n.nick())
	}

	// taken away: nothing, everywhere
	if name, why := n.rename(ctx, ""); name != "" || why != "" || live.name() != "" {
		t.Fatalf("a name taken away: %q %q, the account %q", name, why, live.name())
	}

	// a directory from before names were the account's says nothing of one: the Pung keeps what its player set
	live.mu.Lock()
	live.silent = true
	live.mu.Unlock()
	if name, why := n.rename(ctx, "Bo"); name != "Bo" || why != "" {
		t.Fatalf("with a directory that knows nothing of names: %q %q", name, why)
	}
	if n.nameUnsaid() {
		t.Fatal("a directory that took the name as said is told it again and again")
	}
}
