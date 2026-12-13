package main

// claimanswer.go: the press at the machine where Pung has no view of its
// own. On a Move, Pung draws nothing: Schwung has the screen, and a small
// Schwung tool (`pung`, docs/PUNG-MOVE.md) shows the question and takes the
// Yes or No. The tool sends the answer to Pung on this Move itself:
//
//	POST http://127.0.0.1:7720/api/move/answer   (form: account, yes = 1 | 0)
//
// through Schwung's background request (host_http_request_background). Pung
// takes it from 127.0.0.1 alone, and never from a browser: what proves the
// press is that it comes from the machine, as 127.0.0.1 proves it on a Mac.
// An answer whose account is the claim that stands is the press, exactly as
// the Push's button is (claimview.go): a Yes lets that account in and kicks
// the sync, a No holds half an hour (peerclaim.go). An answer for another
// account is nothing.
//
// Until 2026-12-09 the answer was a file in Pung's folder the tool wrote. That
// folder is under /data/UserData, which Schwung Manager's file browser serves
// to the home network with no login, so anybody there could have written the
// Yes (the review of 2026-12-09, docs/MOVE-EDGE-CASES.md S1): a file is no
// longer an answer, and one left from before is removed at the start.

import (
	"encoding/json"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

const (
	answerFile  = "answer"
	answerFresh = 60 * time.Second
)

// claimAnswer: what the file says
type claimAnswer struct {
	Account string `json:"account"`
	Yes     bool   `json:"yes"`
	T       int64  `json:"t"`
}

// answerClaim: raw is the answer file's content, read at now. It answers the
// claim that stands when the answer is fresh and for that account: the
// account let in or refused, whether it was a yes, and whether anything was
// done at all.
func answerClaim(c *claimStore, raw []byte, now time.Time) (account string, yes, took bool) {
	var a claimAnswer
	if json.Unmarshal(raw, &a) != nil || a.Account == "" {
		return "", false, false
	}
	if at := time.Unix(a.T, 0); a.T == 0 || now.Sub(at) > answerFresh || at.Sub(now) > answerFresh {
		return "", false, false
	}
	w := c.waiting()
	if w == nil || w.Account != a.Account {
		return "", false, false
	}
	if !a.Yes {
		c.deny()
		return a.Account, false, true
	}
	if got, ok := c.allowAccount(a.Account); ok {
		return got, true, true
	}
	return "", false, false
}

// moveAnswerRoutes: the tool's answer, from this machine alone
func (h *Host) moveAnswerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/move/answer", func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		ip := net.ParseIP(host)
		if err != nil || ip == nil || !ip.IsLoopback() || r.Header.Get("Origin") != "" || r.Header.Get("Referer") != "" {
			fail(w, 403, "the answer is given at the machine")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
		if err := r.ParseMultipartForm(1 << 16); err != nil && r.ParseForm() != nil {
			fail(w, 400, "the form: account and yes")
			return
		}
		pl := h.peers
		if pl == nil || pl.claims == nil {
			fail(w, 409, "no question stands")
			return
		}
		yes := r.FormValue("yes") == "1" || r.FormValue("yes") == "true"
		raw, _ := json.Marshal(claimAnswer{Account: r.FormValue("account"), Yes: yes, T: time.Now().Unix()})
		account, yes, took := answerClaim(pl.claims, raw, time.Now())
		switch {
		case !took:
			log.Printf("peers: an answer at the machine that answered no claim standing was left aside")
			fail(w, 409, "no such question stands")
			return
		case yes:
			log.Printf("peers: this deployment is in the account %s now (said yes at the machine)", short(account))
			if pl.sync != nil {
				pl.sync.kick()
			}
		default:
			log.Printf("peers: not added to the account %s (said no at the machine)", short(account))
		}
		writeJSON(w, 200, map[string]any{"ok": true, "yes": yes})
	})
}

// waitForStop: until the service, or a hand, says so
func waitForStop() {
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
	<-sig
}

// short: the first letters of an account's name without meaning, for the log
func short(account string) string { return account[:min(8, len(account))] }

// syncAlone: a deployment that synchronizes and plays nothing (a Move) runs
// here from the moment its page and its peers are up until it is told to
// stop. The devices, the host, the surface: none is made.
func (h *Host) syncAlone(stop chan struct{}) {
	os.Remove(filepath.Join(h.dataDir, "peer", answerFile)) //nolint:errcheck // (a file is no answer any more: see the head)
	if schwungHomeDir != "" {
		go h.watchKeepRequests(schwungHomeDir, stop) // (the tool's "keep this Set": schwungslots.go)
		go h.watchMoveSets(schwungHomeDir, stop)     // (every Move Set's companion, for Live: movecompanion.go)
		go h.witnessSaves(schwungHomeDir, stop)      // (a preset saved in Schwung is seen being made: originmove.go)
	}
	time.AfterFunc(5*time.Second, backgroundThreads) // (the threads the sync made since the start give way too: lockboost_linux.go)
	log.Printf("%s: the sync alone (no engine here); the press at the machine comes from 127.0.0.1", here.Name)
	waitForStop()
	log.Printf("stopping")
	close(stop)
}
