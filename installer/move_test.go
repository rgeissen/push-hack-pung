package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// Move Manager's door, as Ableton's page on the Move has it: a challenge shows a code on the Move's
// screen, the code buys a token, and the token lets a raw public key in - while the Move's own
// program runs, and after a first attempt still pending has finished ("Adding an SSH key already",
// seen 2026-12-02).
func TestMoveManagerLetsAKeyInByTheCodeOnTheScreen(t *testing.T) {
	var running atomic.Bool
	running.Store(true)
	var pending atomic.Int32 // "already" answers left
	var added []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		tok := ""
		if c, err := r.Cookie("Ableton-Challenge-Response-Token"); err == nil {
			tok = c.Value
		}
		switch r.URL.Path {
		case "/":
			w.Write([]byte("<!doctype html><html><head><title>Move Manager</title></head><body></body></html>")) //nolint:errcheck
		case "/api/v1/challenge":
			w.WriteHeader(200)
		case "/api/v1/challenge-response":
			var in struct {
				Secret string `json:"secret"`
			}
			json.Unmarshal(body, &in) //nolint:errcheck
			if in.Secret != "293873" {
				http.Error(w, `{"error":"wrong"}`, 401)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "Ableton-Challenge-Response-Token", Value: "tok-1"})
			w.Write([]byte(`{"ok":true}`)) //nolint:errcheck
		case "/api/v1/is-move-running":
			if tok != "tok-1" {
				http.Error(w, `{"error":"Unset credentials"}`, 401)
				return
			}
			json.NewEncoder(w).Encode(map[string]bool{"isMoveRunning": running.Load()}) //nolint:errcheck
		case "/api/v1/ssh":
			if tok != "tok-1" {
				http.Error(w, `{"error":"Unset credentials"}`, 401)
				return
			}
			if r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
				http.Error(w, `{"error":"content type"}`, 400)
				return
			}
			if pending.Load() > 0 {
				pending.Add(-1)
				http.Error(w, `{"error":"Adding an SSH key already"}`, 400)
				return
			}
			if !running.Load() {
				http.Error(w, `{"error":"The name com.ableton.move was not provided by any .service files"}`, 400)
				return
			}
			added = append(added, string(body))
			w.Write([]byte(`{"added":true}`)) //nolint:errcheck
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	addr := strings.TrimPrefix(srv.URL, "http://")

	oldWeb := scanWeb
	defer func() { scanWeb = oldWeb }()
	host, port, _ := strings.Cut(addr, ":")
	scanWeb = port
	if !isMoveManager(host) {
		t.Fatal("Move Manager's page was not recognised")
	}

	mm := newMoveManager(addr)
	if err := mm.challenge(); err != nil {
		t.Fatal(err)
	}
	if _, err := mm.token("000000"); err == nil {
		t.Fatal("a wrong code bought a token")
	}
	tok, err := mm.token("293873")
	if err != nil || tok != "tok-1" {
		t.Fatalf("the code did not buy the token: %q %v", tok, err)
	}
	// the Move's program not running: said, nothing added
	running.Store(false)
	if err := mm.addKey(tok, "ssh-rsa AAAAB3 somebody@computer"); err != errMoveNotRunning {
		t.Fatalf("with the Move's program down: %v", err)
	}
	running.Store(true)
	// a first attempt still pending is waited out; the key goes in raw, without its comment
	pending.Store(1)
	if err := mm.addKey(tok, "ssh-rsa AAAAB3 somebody@computer"); err != nil {
		t.Fatal(err)
	}
	if len(added) != 1 || added[0] != "ssh-rsa AAAAB3" {
		t.Fatalf("added %q; want the raw key without its comment", added)
	}
}

// The identity word and the address: the Move is filed as a Push is
func TestNormAddrMoveDefaultsToTheMovesName(t *testing.T) {
	if got := normAddrMove(""); got != "move.local" {
		t.Errorf("empty: %q", got)
	}
	if got := normAddrMove("http://192.168.0.52:7720/"); got != "192.168.0.52" {
		t.Errorf("an address with a port and a path: %q", got)
	}
	if got := normAddrMove("push.local"); got != "push.local" {
		t.Errorf("a name typed stays: %q", got)
	}
}
