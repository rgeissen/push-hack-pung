package main

// claimanswer.go: the press at the machine where Pung has no view of its
// own. On a Move, Pung draws nothing: Schwung has the screen, and a small
// Schwung tool (`pung`, docs/PUNG-MOVE.md)
// shows the question and takes the Yes or No. What a tool's script can do is
// write a file (host_write_file), so the answer is one:
//
//	<data>/peer/answer    {"account":"<the account the screen showed>","yes":true,"t":<unix seconds>}
//
// Pung looks every second. An answer younger than answerFresh whose account is
// the claim that stands is the press, exactly as the Push's button is
// (claimview.go): a Yes lets that account in and kicks the sync, a No holds
// half an hour (peerclaim.go). An answer for another account, or an old one,
// is nothing. The file is removed once read, whatever it said. It is on the
// machine and writable by its user alone, which is what "at the machine"
// means here, as 127.0.0.1 means it on a Mac.
//
// A loopback GET with side effects was the other way (host_http_download is a
// GET), and a GET that lets an account in is not a thing to build.

import (
	"encoding/json"
	"log"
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

// watchAnswers: the answer file, looked at every second until stop
func (h *Host) watchAnswers(stop <-chan struct{}) {
	path := filepath.Join(h.dataDir, "peer", answerFile)
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		os.Remove(path) //nolint:errcheck // (read once, whatever it said)
		pl := h.peers
		if pl == nil || pl.claims == nil {
			continue
		}
		account, yes, took := answerClaim(pl.claims, raw, time.Now())
		switch {
		case !took:
			log.Printf("peers: an answer at the machine that answered no claim standing was left aside")
		case yes:
			log.Printf("peers: this deployment is in the account %s now (said yes at the machine)", short(account))
			if pl.sync != nil {
				pl.sync.kick()
			}
		default:
			log.Printf("peers: not added to the account %s (said no at the machine)", short(account))
		}
	}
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
	go h.watchAnswers(stop)
	if schwungHomeDir != "" {
		go h.watchKeepRequests(schwungHomeDir, stop) // (the tool's "keep this Set": schwungslots.go)
		go h.watchMoveSets(schwungHomeDir, stop)     // (every Move Set's companion, for Live: movecompanion.go)
	}
	time.AfterFunc(5*time.Second, backgroundThreads) // (the threads the sync made since the start give way too: lockboost_linux.go)
	log.Printf("%s: the sync alone (no engine here); the press at the machine is the file peer/%s", here.Name, answerFile)
	waitForStop()
	log.Printf("stopping")
	close(stop)
}
