package main

// peerstanding.go: a deployment establishes FOR ITSELF whether the account
// it believes it is in still holds it.
//
// Why this is here. A deployment is let into an account once, by somebody
// at the machine (peerclaim.go), and taken out again on pung.live's
// Deployments page. Until 2026-11-30 the taking out was a MESSAGE: the page
// posted /api/peers/dismiss to each deployment it could reach and swallowed
// the failure, with the comment "it hears it from the others" - which it
// does not. Nothing in the peer protocol says "you are out", and a peer
// that no longer holds you in its grant simply answers 403.
//
// So the one call could be lost, and with it everything that hangs off it:
// the deployment kept the account allowed, and the next sweep of the page
// that had just taken it out put it straight back with no question asked.
// It happened to the owner's own Push that day, which is what this answers.
//
// The rule, then: BEING TAKEN OUT IS A FACT A DEPLOYMENT CAN ESTABLISH, not
// a message it has to receive. It proves who it is with its certificate, as
// it already does for the network's directory, and asks pung.live whether
// the account holds it (site: account/standing.go). It needs no browser.
//
// What it will NOT do:
//
//   - act on silence. A Push in a rehearsal room with no internet, a
//     service that is down, an answer that cannot be read: nothing changes.
//     Only an answer from pung.live, signed for by the deployment's own
//     certificate, counts - and only a plain "no".
//   - act on one answer. A "no" is asked again a minute later and must
//     come twice. One wrong answer (a service restored from yesterday's
//     copy, a half-finished deploy) would otherwise unregister a player's
//     whole fleet, and this runs where nobody is watching.
//   - say anything about the account it is not already holding. The
//     question carries its fingerprint and the account it believes in; the
//     answer is in or out. Nothing of its player is in either.

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
)

// standingContext: what the signature covers. A proof of one kind can never
// be read as another's (site: standingContext, the same bytes).
const standingContext = "pung-account-standing-v1\n"

var (
	standingFirst = 90 * time.Second // after a start: not in the way of anything
	// standingAfterJoin: after a registration, the question asked this much later (the first round with the
	// others is under way by then, so what it says of itself has something in it)
	standingAfterJoin = 20 * time.Second
	standingEvery     = 30 * time.Minute // and then
	standingAgain     = 60 * time.Second // a "no" is asked once more before it is believed
	standingWait      = 20 * time.Second // one question's patience
	// standingLook: how often the deployment looks whether its home address changed; a change is told at once
	// (a router hands out new addresses after a restart: the owner's Mac went from .98 to .226 in an evening, and
	// pung.live sent his iPad to the old one, 2026-12-10)
	standingLook = time.Minute
)

// standingAsk: what the deployment sends. Its home addresses and its peer port ride along, so that pung.live
// keeps where it is now (what a page registered it with once goes stale when the router hands out another
// address, and a browser that may not reach it - an iPad - can never tell pung.live; site: account/standing.go)
type standingAsk struct {
	V       int       `json:"v"`
	Member  string    `json:"member"`
	At      time.Time `json:"at"`
	Account string    `json:"account,omitempty"`
	Addrs   []string  `json:"addrs,omitempty"`
	Port    int       `json:"port,omitempty"`
	// About: a few facts of this deployment, for its panel on its player's Deployments page where that page cannot
	// ask the deployment itself (an iPad: no address a browser may call; any deployment away from home). Facts only:
	// no file, no name of a file, nothing of a sound (site: account/standing.go keeps the last of them)
	About *deploymentAbout `json:"about,omitempty"`
	// Choice: the player's network choice as this Pung plays by it, and when it was made (netchoice.go); pung.live
	// keeps the newer one for the account and answers it
	Choice *netChoice `json:"choice,omitempty"`
	// SyncChoice: the player's word on keeping their Pungs in step, the same way (netchoice.go)
	SyncChoice *syncChoice `json:"sync_choice,omitempty"`
}

// deploymentAbout: what a deployment says of itself in the standing question
type deploymentAbout struct {
	Kind        string    `json:"kind"`
	Version     string    `json:"version"`
	Build       string    `json:"build,omitempty"` // the app's build, on an iPad (PUNG_APP_BUILD)
	Instruments int       `json:"instruments"`     // what it carries, installed or built in
	Files       int       `json:"files"`           // what it holds in step with its player's other Pungs
	InStep      []string  `json:"in_step"`         // which of those it is in step with now (their ids)
	Synced      time.Time `json:"synced,omitzero"` // its last exchange with one of them
}

// about: this deployment's facts now
func (pl *peerLayer) about() *deploymentAbout {
	a := &deploymentAbout{Kind: here.Kind, Version: buildVersion, Build: os.Getenv("PUNG_APP_BUILD"), InStep: []string{}}
	if pl.h != nil {
		a.Instruments = len(scanModules(pl.h.modulesDir))
	}
	if pl.sync != nil {
		pl.sync.mu.Lock()
		a.Files = len(pl.sync.files)
		for id, st := range pl.sync.state {
			if st == nil {
				continue
			}
			if st.State == "in step" {
				a.InStep = append(a.InStep, id)
			}
			if st.At.After(a.Synced) {
				a.Synced = st.At.UTC()
			}
		}
		pl.sync.mu.Unlock()
		sort.Strings(a.InStep)
	}
	return a
}

// standingSaid: what pung.live answers
type standingSaid struct {
	OK      bool   `json:"ok"`
	In      bool   `json:"in"`
	Account string `json:"account,omitempty"`
	Name    string `json:"name,omitempty"`
	Error   string `json:"error,omitempty"`
	// where the account's other deployments said they are now (site: account/standing.go, whereOthers)
	Where []peerWhere `json:"where,omitempty"`
	// Network: the player's network choice as the account holds it (netchoice.go)
	Network *netChoice `json:"network,omitempty"`
	// Sync: the player's word on keeping their Pungs in step, as the account holds it (absent: on)
	Sync *syncChoice `json:"sync,omitempty"`
}

// peerWhere: one of them
type peerWhere struct {
	ID    string   `json:"id"`
	Addrs []string `json:"addrs,omitempty"`
	Port  int      `json:"port,omitempty"`
}

// standingFollow: after this machine came onto another network, the question is asked again this much later,
// and this, before the half hour: a peer that arrived on the same network a minute later has told pung.live
// where it is by then (both machines wake on a new Wi-Fi within minutes of each other)
var standingFollow = []time.Duration{2 * time.Minute, 6 * time.Minute}

// watchStanding: the watch itself, for as long as ctx lives
func (pl *peerLayer) watchStanding(ctx context.Context) {
	pl.standingWatch(ctx, standingFirst, standingEvery)
}

// standingWatch: the watch, with its waits said out loud (so that a test
// can run the loop itself rather than a copy of it)
func (pl *peerLayer) standingWatch(ctx context.Context, first, every time.Duration) {
	if len(grantSigners()) == 0 {
		return // no signer: this Pung cannot be registered at all
	}
	t := time.NewTimer(first)
	defer t.Stop()
	look := time.NewTicker(standingLook)
	defer look.Stop()
	asked, on := false, ""
	follow := 0 // questions still to ask soon after a change of network
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-look.C:
			// it is on another network, or its router gave it another address, since it last asked: asked now,
			// not in half an hour - to say where it is, and to hear where the others are
			if now := strings.Join(selfAddrs(), ","); !asked || now == on {
				continue
			}
			if pl.ps.answersHere() {
				log.Printf("peers: this deployment's home address is now %s: pung.live is told", pl.whereNow())
			} else {
				log.Printf("peers: on another network (%s): pung.live is asked where this player's other deployments are", strings.Join(selfAddrs(), ","))
			}
			follow = len(standingFollow)
		}
		asked, on = true, strings.Join(selfAddrs(), ",")
		pl.standingRound(ctx)
		if follow > 0 {
			t.Reset(standingFollow[len(standingFollow)-follow])
			follow--
		} else {
			t.Reset(every)
		}
	}
}

// whereNow: where this deployment is reached at home, as it tells pung.live
func (pl *peerLayer) whereNow() string {
	me := pl.ps.self()
	return strings.Join(me.Addrs, ",") + ":" + fmt.Sprint(me.Port)
}

// standingRound: one look. It answers whether it did anything, for the test.
func (pl *peerLayer) standingRound(ctx context.Context) bool {
	_, account, _ := pl.ps.held()
	if account == "" {
		return false // in no account: nothing to lose and nothing to ask
	}
	in, err := pl.standing(ctx, account)
	if err != nil || in {
		// one line the first time it is established after a start, so that a
		// log says plainly that this works - a confirmation is otherwise
		// indistinguishable from never having asked
		if in && pl.stood.CompareAndSwap(false, true) {
			log.Printf("peers: pung.live confirms this deployment is in that account (%s)", account[:min(8, len(account))])
		}
		return false // silence says nothing (see the head of this file)
	}
	// a "no" is asked once more before it is believed
	select {
	case <-ctx.Done():
		return false
	case <-time.After(standingAgain):
	}
	if _, now, _ := pl.ps.held(); now != account {
		return false // it moved on by itself while we waited
	}
	if in, err := pl.standing(ctx, account); err != nil || in {
		return false
	}
	log.Printf("peers: pung.live says this deployment is no longer in that account (%s): leaving it, and it must be let in again",
		account[:min(8, len(account))])
	pl.claims.forget(account)
	pl.sync.farewell()
	return true
}

// standing: the question, and what pung.live answered. An error means
// nothing could be established - never that the deployment is out.
func (pl *peerLayer) standing(ctx context.Context, account string) (bool, error) {
	me := pl.ps.self()
	if !pl.ps.answersHere() {
		// a computer away from home: its port is closed there, so it says no address (pung.live keeps where it
		// was answered last); it still hears where the others are, and calls them
		me.Addrs, me.Port = nil, 0
	}
	ask := standingAsk{V: 1, Member: pl.ps.id.Fingerprint, At: time.Now().UTC(), Account: account, Addrs: me.Addrs, Port: me.Port,
		About: pl.about(), Choice: pl.h.myChoice(), SyncChoice: pl.h.mySyncChoice()}
	raw, err := json.Marshal(ask)
	if err != nil {
		return false, err
	}
	cert, sig, err := signProof(standingContext, pl.ps.id, raw)
	if err != nil {
		return false, err
	}
	body, err := json.Marshal(map[string]any{"standing": json.RawMessage(raw), "cert": cert, "sig": sig})
	if err != nil {
		return false, err
	}
	cctx, cancel := context.WithTimeout(ctx, standingWait)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, "POST", netDirAddress+"/v1/standing", bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return false, err
	}
	defer res.Body.Close()
	raw, err = io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if err != nil {
		return false, err
	}
	// a service that does not know this question (one older than this Pung)
	// says nothing about anything
	if res.StatusCode != 200 {
		if res.StatusCode == 400 {
			// the question is signed with this deployment's time: pung.live
			// refuses one more than ten minutes off, and the deployment would
			// never establish its standing (review, 2026-12-01)
			log.Printf("peers: pung.live refused the standing question (%d): this deployment's clock may be off (%s)", res.StatusCode, strings.TrimSpace(string(raw)))
		}
		return false, fmt.Errorf("pung.live answered %d", res.StatusCode)
	}
	var said standingSaid
	if json.Unmarshal(raw, &said) != nil || !said.OK {
		return false, errors.New("that answer could not be read")
	}
	if said.In && !strings.EqualFold(said.Account, account) {
		// in an account, but not this one: out of the one it holds
		return false, nil
	}
	if said.In && pl.ps.toldWhere(said.Where) {
		log.Printf("peers: pung.live says where this player's other deployments are now: they are called there")
		pl.sync.wakeUp()
	}
	if said.In && said.Network != nil {
		pl.h.applyChoice(said.Network, "pung.live")
	}
	if said.In && said.Sync != nil {
		pl.h.applySyncChoice(said.Sync, "pung.live")
	}
	if said.In && said.Name != "" {
		// the name its player gave it is the account's (the owner, 2026-12-04: "the names should be
		// stored in the pung account itself"): taken here, and passed on to its peers with the roster
		pl.ps.nameSelf(said.Name)
	}
	return said.In, nil
}

// signProof: the proof that these bytes are this deployment's, under a
// context of its own. The certificate travels with it; whoever checks it
// (verifyProof) reads the fingerprint out of the certificate itself.
func signProof(purpose string, id *peerIdentity, body []byte) (cert string, sig string, err error) {
	if id == nil || len(id.cert.Certificate) == 0 {
		return "", "", errors.New("no certificate")
	}
	key, ok := id.cert.PrivateKey.(*ecdsa.PrivateKey)
	if !ok {
		return "", "", errors.New("the identity's key is of another kind")
	}
	sum := sha256.Sum256(append([]byte(purpose), body...))
	raw, err := ecdsa.SignASN1(rand.Reader, key, sum[:])
	if err != nil {
		return "", "", err
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: id.cert.Certificate[0]})
	return string(pemBytes), base64.StdEncoding.EncodeToString(raw), nil
}
