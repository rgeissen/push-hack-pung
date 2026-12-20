package main

// The rules Pung Sync on an iPad rests on (docs/PUNG-IOS.md, 5a), each as a test.

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"
)

// The app's own sign-in reaches its Pung through the in-process door: that is this machine, as a page on 127.0.0.1 is,
// so the sign-in lets the iPad into its account as a computer's own does (letInBySignIn, fromThisMachine).
func TestAnInProcessRequestIsThisMachine(t *testing.T) {
	old := inProcHandler.Load()
	defer func() {
		if old != nil {
			inProcHandler.Store(old)
		}
	}()
	mux := http.NewServeMux() // (the type main stores: an atomic.Value holds one)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if fromThisMachine(r) {
			w.Write([]byte("here")) //nolint:errcheck
		} else {
			w.Write([]byte("elsewhere")) //nolint:errcheck
		}
	})
	inProcHandler.Store(http.Handler(mux))
	id := inProcStart("POST", "/api/peers/register", nil)
	inProcHead(id)
	got, _ := inProcRead(id)
	inProcEnd(id)
	if string(got) != "here" {
		t.Fatalf("an in-process request is %q", got)
	}
}

// Nothing native reaches an iPad but with the app (App Review 2.5.2): the open network takes no package there, whoever
// offers it, and says why.
func TestAnIPadTakesNoPackage(t *testing.T) {
	was := onIOS
	onIOS = true
	defer func() { onIOS = was }()
	n := &network{}
	if err := n.get(context.Background(), "00", 1); !errors.Is(err, errIPadTakesNoPackage) {
		t.Fatalf("an iPad asked for a package: %v", err)
	}
}

// What a deployment says of itself with the standing question (for its panel on pung.live, where the page cannot ask
// it): its kind and version, what it carries and holds, whom it is in step with, when it last exchanged anything.
// Facts only: nothing of a file.
func TestADeploymentSaysItsFactsWithTheStandingQuestion(t *testing.T) {
	at := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	pl := &peerLayer{sync: &syncer{
		files: make([]shareFile, 3),
		state: map[string]*peerState{
			"bb": {State: "in step", At: at},
			"aa": {State: "in step", At: at.Add(-time.Hour)},
			"cc": {State: "silent", At: at.Add(-2 * time.Hour)},
		},
	}}
	a := pl.about()
	if a.Kind != here.Kind || a.Version != buildVersion || a.Files != 3 || !a.Synced.Equal(at) {
		t.Fatalf("facts: %+v", a)
	}
	if len(a.InStep) != 2 || a.InStep[0] != "aa" || a.InStep[1] != "bb" {
		t.Fatalf("in step with %v, want [aa bb]", a.InStep)
	}
	ask := standingAsk{V: 1, Member: "x", About: a}
	if ask.About == nil {
		t.Fatal("the question carries no facts")
	}
}

// The app's own sign-in is the press: its registration comes through the in-process door, which only the app and
// Pung's own page in it reach. The same call from anywhere else, with no page of pung.live's behind it, is not.
func TestTheAppsOwnSignInLetsTheIPadIn(t *testing.T) {
	old := inProcHandler.Load()
	defer func() {
		if old != nil {
			inProcHandler.Store(old)
		}
	}()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if letInBySignIn(r, false) {
			w.Write([]byte("let in")) //nolint:errcheck
		} else {
			w.Write([]byte("asked")) //nolint:errcheck
		}
	})
	inProcHandler.Store(http.Handler(mux))
	id := inProcStart("POST", "/api/peers/register", nil)
	inProcHead(id)
	got, _ := inProcRead(id)
	inProcEnd(id)
	if string(got) != "let in" {
		t.Fatalf("the app's own registration was %q", got)
	}
	r, _ := http.NewRequest("POST", "http://127.0.0.1:7720/api/peers/register", nil)
	r.RemoteAddr = "127.0.0.1:5555"
	if letInBySignIn(r, false) {
		t.Fatal("a call with no page of pung.live's behind it, from outside the process, was let in")
	}
}

// An account's first Pung is in it, alone: the register call says so (in_account), and "registered" (in step with
// another of the account's Pungs) is false. The owner's iPad joined an account with no other Pung in it and its app,
// reading "registered" alone, said "This iPad could not join (200)" (2026-12-20).
func TestAnAccountsFirstPungIsInItAlone(t *testing.T) {
	peerWorld(t)
	d := newDep(t, "iPad", false)
	register(t, []*dep{d})
	st := d.pl.sync.status()
	if st["in_account"] != true {
		t.Fatalf("the account's only Pung: in_account %v (want true)", st["in_account"])
	}
	if st["registered"] != false {
		t.Fatalf("the account's only Pung: registered %v (want false: nobody to be in step with yet)", st["registered"])
	}
	other := newDep(t, "Mac", false)
	register(t, []*dep{d, other})
	if st := d.pl.sync.status(); st["in_account"] != true || st["registered"] != true {
		t.Fatalf("with a second Pung: in_account %v, registered %v (want both)", st["in_account"], st["registered"])
	}
}
