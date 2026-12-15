package main

// wants.go: what this Pung's player asked for on pung.live, taken here.
//
// A page of pung.live cannot reach a Pung, and "taking one is a press on your
// own Pung" meant finding a thing a second time there. Get on the page ends
// that (the owner, 2026-12-15: nothing may stand between seeing a thing and
// having it): the page keeps the press with the account (the site's
// account/wants.go), and each Pung of that account asks for the list by
// itself, as it asks the standing question: its certificate says who is
// asking, no browser and no cookie.
//
// What it is handed it takes through the network exactly as a press on its
// own page would (takeOneJob, takeCollectionJob): the same rules, the same
// checks, the bytes held to their checksum. Then it says what it has, and
// what it could not take and why, in the words its own page would use; the
// player reads those on pung.live.
//
// pung.live hands a thing to ONE Pung of an account at a time. The others
// have it from that one, as they have every sound of their player's (the
// inner circle, peersync.go), so a thing wanted once is never taken twice.
//
// It asks often (wantsEvery) because the press is waited for: a player who
// pressed Get looks at their Push. A page that reaches this Pung says so at
// once (POST /api/wants/check, which pung.live may call: it carries nothing,
// and what is taken is what the account's own list says).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

// wantsContext: what the signature covers (the site: wantsContext, the same
// bytes). A proof of one kind can never be read as another's.
const wantsContext = "pung-account-wants-v1\n"

var (
	wantsFirst = 45 * time.Second // after a start: the network has greeted by then
	wantsEvery = 90 * time.Second // where pung.live names no wait of its own
	wantsLeast = 10 * time.Second // and never sooner than this, whatever it names
	wantsMost  = 10 * time.Minute // nor later
	wantsWait  = 20 * time.Second // one question
	wantsTake  = 4 * time.Minute  // one thing (a collection goes on by itself after this, and is said next time)
)

// wantHanded: one thing pung.live handed this Pung to take
type wantHanded struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// wantCannot: a thing this Pung could not take, and why
type wantCannot struct {
	ID  string `json:"id"`
	Why string `json:"why"`
}

// wantsAsk: the question (the site: wantsAsk)
type wantsAsk struct {
	V       int          `json:"v"`
	Member  string       `json:"member"`
	At      time.Time    `json:"at"`
	Account string       `json:"account"`
	Have    []string     `json:"have,omitempty"`
	Cannot  []wantCannot `json:"cannot,omitempty"`
	// Fresh: the player changed something here that may have stood in the way (wantsFresh): what this Pung said
	// it could not take is handed to it again now
	Fresh bool `json:"fresh,omitempty"`
}

// wantsSaid: the answer
type wantsSaid struct {
	OK    bool         `json:"ok"`
	In    bool         `json:"in"`
	Wants []wantHanded `json:"wants"`
	Wait  int          `json:"wait"` // seconds until the next question
	Error string       `json:"error"`
	// Name: the account's name in the network (nil: a pung.live from before names were the account's)
	Name *string `json:"name"`
}

// wantsKick: ask now (a page said something is on its way). Never blocks.
func (pl *peerLayer) wantsKick() {
	if pl == nil || pl.wantNow == nil {
		return
	}
	select {
	case pl.wantNow <- struct{}{}:
	default:
	}
}

// wantsFresh: the player changed something on this Pung that decides what it can take (sharing switched on, the
// network joined): it asks now, and says so, so that pung.live hands it again what it had to refuse. Without
// this a player who read "share yours and you can take others'" on pung.live and switched sharing on waited ten
// minutes for the thing, with nothing on any page saying why.
func (pl *peerLayer) wantsFresh() {
	if pl == nil {
		return
	}
	pl.wantAnew.Store(true)
	pl.wantsKick()
}

// watchWants: the watch, for as long as ctx lives
func (pl *peerLayer) watchWants(ctx context.Context) {
	if len(grantSigners()) == 0 {
		return // no signer: this Pung cannot be in an account at all
	}
	t := time.NewTimer(wantsFirst)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-pl.wantNow:
			if !t.Stop() {
				select {
				case <-t.C:
				default:
				}
			}
		}
		t.Reset(pl.wantsRound(ctx))
	}
}

// wantsRound: one look: ask, take what was handed, say what came of it. It
// answers how long to wait before the next.
func (pl *peerLayer) wantsRound(ctx context.Context) time.Duration {
	_, account, _ := pl.ps.held()
	if account == "" {
		return wantsMost // in no account: nobody's wants are this Pung's
	}
	fresh := pl.wantAnew.Swap(false)
	said, err := pl.askWants(ctx, account, nil, nil, fresh)
	if err != nil || !said.In {
		if fresh && err != nil {
			pl.wantAnew.Store(true) // (it was not heard: said again with the next question)
		}
		return wantsEvery // (silence says nothing: an older pung.live does not know this question)
	}
	// the account's name in the network, changed on another of the player's Pungs or on their account page: this
	// Pung has it now, not at its next announcement to the directory (up to ten minutes on)
	if said.Name != nil && pl.h != nil && pl.h.netw != nil {
		pl.h.netw.accountsName(*said.Name)
	}
	var have []string
	var cannot []wantCannot
	for _, w := range said.Wants {
		if ctx.Err() != nil {
			return wantsEvery
		}
		name, err := pl.takeWanted(ctx, w)
		if err != nil {
			log.Printf("wants: %s %s, asked for on pung.live, could not be taken: %v", w.Kind, short(w.ID), err)
			cannot = append(cannot, wantCannot{ID: w.ID, Why: sentence(err.Error())})
			continue
		}
		log.Printf("wants: %s %q, asked for on pung.live, is here", w.Kind, name)
		have = append(have, w.ID)
	}
	if len(have) > 0 || len(cannot) > 0 {
		if again, err := pl.askWants(ctx, account, have, cannot, false); err == nil && again.In {
			said = again
		}
		if len(have) > 0 && pl.h != nil {
			pl.h.peersKick() // the player's other Pungs have it from this one, now (their folders are read at once)
		}
	}
	wait := time.Duration(said.Wait) * time.Second
	if said.Wait <= 0 {
		wait = wantsEvery
	}
	return min(max(wait, wantsLeast), wantsMost)
}

// takeWanted: one thing, as a press on this Pung's own page takes it. A
// thing that is here already is here: nothing is fetched and no second copy
// made.
func (pl *peerLayer) takeWanted(ctx context.Context, w wantHanded) (string, error) {
	if pl.h == nil || pl.h.netw == nil {
		return "", errors.New("this Pung is not in the network")
	}
	n := pl.h.netw
	if !validSHA(w.ID) {
		return "", errors.New("that is not a thing of the network's")
	}
	if name, ok := n.wantedHere(w.Kind, w.ID); ok {
		return name, nil
	}
	tctx, cancel := context.WithTimeout(ctx, wantsTake)
	defer cancel()
	switch w.Kind {
	case "preset", "stack":
		return n.takeOneJob(tctx, w.Kind, w.ID)
	case kindCollection:
		type res struct {
			name string
			err  error
		}
		done := make(chan res, 1)
		go func() {
			name, missed, err := n.takeCollectionJob(w.ID) // (its own time: a large collection goes on after this look)
			if err == nil && len(missed) > 0 {
				// not all of it yet (a preset nobody within reach had just now): said so, and pung.live hands it
				// again later - the next press completes it, as on this Pung's own page (collnet.go)
				err = fmt.Errorf("%d of its presets could not be had just now: it is completed at the next try", len(missed))
			}
			done <- res{name, err}
		}()
		select {
		case r := <-done:
			return r.name, r.err
		case <-tctx.Done():
			return "", errors.New("it is still coming in: a collection of many presets takes a while")
		}
	}
	return "", fmt.Errorf("this Pung does not know what a %s is", w.Kind)
}

// wantedHere: a thing of the network's that is here already, under whatever
// name: taken here before, or a copy that came from another of this player's
// Pungs (which took it)
func (n *network) wantedHere(kind, id string) (string, bool) {
	if kind == kindCollection {
		// (here when ALL of it is: a collection of which a preset could not be had is taken again, which
		// completes it - collnet.go. Until 2026-12-15 one that had come in part was said to be had.)
		if col, ok := n.takenCollection(id); ok && n.collectionMissing(id) == 0 {
			if raw, _ := n.keptCollectionDoc(id); raw != nil {
				return col.Name, true
			}
		}
		return "", false
	}
	if name, ok := n.takenHere(kind, id); ok {
		return name, true
	}
	if ix := n.library(); ix != nil {
		for _, d := range ix.Dirs {
			if d.Kind != kind {
				continue
			}
			for _, c := range d.Copies {
				if c == id {
					return "a copy of it", true
				}
			}
		}
	}
	return "", false
}

// askWants: the question, and what pung.live answered
func (pl *peerLayer) askWants(ctx context.Context, account string, have []string, cannot []wantCannot, fresh bool) (*wantsSaid, error) {
	ask := wantsAsk{V: 1, Member: pl.ps.id.Fingerprint, At: time.Now().UTC(), Account: account, Have: have, Cannot: cannot, Fresh: fresh}
	raw, err := json.Marshal(ask)
	if err != nil {
		return nil, err
	}
	cert, sig, err := signProof(wantsContext, pl.ps.id, raw)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(map[string]any{"ask": json.RawMessage(raw), "cert": cert, "sig": sig})
	if err != nil {
		return nil, err
	}
	cctx, cancel := context.WithTimeout(ctx, wantsWait)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, "POST", netDirAddress+"/v1/wants/ask", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, err = io.ReadAll(io.LimitReader(res.Body, 256<<10))
	if err != nil {
		return nil, err
	}
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("pung.live answered %d", res.StatusCode)
	}
	var said wantsSaid
	if json.Unmarshal(raw, &said) != nil || !said.OK {
		return nil, errors.New("that answer could not be read")
	}
	return &said, nil
}

// sentence: an error's words as a player reads them on a page: a capital
// first, a full stop last
func sentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = strings.ToUpper(s[:1]) + s[1:]
	if !strings.HasSuffix(s, ".") && !strings.HasSuffix(s, ")") {
		s += "."
	}
	return s
}
