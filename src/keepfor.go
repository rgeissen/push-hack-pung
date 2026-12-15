package main

// keepfor.go: WHO MAY HAVE A THING ITS PLAYER MADE. One choice for each: everybody, as a thing made with the
// network is from the moment it is saved, or only the player's own Pungs (the owner, 2026-12-15: the maker's side
// of the makers' pages; a third, "for sale", comes with selling and is not here).
//
// THE CHOICE IS IN THE THING'S OWN FILE ("for": "mine"), not in a list beside it: a list goes by a name, and a
// thing that is renamed, or edited, or arrives on the player's other Pung before the list does, would be offered
// to everybody while its player thinks it is kept - the one way this must never fail. In the file it travels with
// the thing to every Pung of its player's (the inner circle carries the file), and each of them reads the same.
//
// Kept for the player's own Pungs, a thing is as one that stays home for any other reason (origin.go): not
// offered, not handed over, and the library says so. Its player can give it to everybody again; the file is then
// what it was before, byte for byte, so it is the same thing on the network, with its stars.
//
// A THING THAT WAS OUT ALREADY is held by the Pungs of whoever took it, for its maker (netlib.go, heldItems): the
// maker's Pungs no longer offering it would change nothing for anybody. So the maker's Pung tells pung.live, which
// signs the word every Pung hears (netdown.go, cause "maker": no longer offered by anybody; whoever took a copy
// keeps it). Given to everybody again, the word is lifted the same way. Said when pung.live can be reached, and
// kept until it was (withdrawals.json).

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	forMine  = "mine" // only the player's own Pungs
	homeMine = "mine" // (originFacts.Home: its player keeps it)
)

const forMineWords = "Only your own Pungs have it: your choice."

// forToken: how the choice stands in a stack's file: the first thing in it, so that taking it out again leaves
// the file as it was to the byte
const forToken = `"for":"mine",`

// stackFor: who a stack's file says may have it ("" everybody, "mine")
func stackFor(raw []byte) string {
	var doc struct {
		For string `json:"for"`
	}
	if json.Unmarshal(raw, &doc) == nil && doc.For == forMine {
		return forMine
	}
	return ""
}

// setStackFor: a stack's file with the choice put in, or taken out. The rest of the file is not touched.
func setStackFor(raw []byte, who string) ([]byte, error) {
	if !json.Valid(raw) {
		return nil, errors.New("that is not a stack")
	}
	have := stackFor(raw)
	if (who == forMine) == (have == forMine) {
		return raw, nil
	}
	open := bytes.IndexByte(raw, '{')
	if open < 0 {
		return nil, errors.New("that is not a stack")
	}
	if who == forMine {
		tok := forToken
		if rest := bytes.TrimSpace(raw[open+1:]); len(rest) > 0 && rest[0] == '}' {
			tok = strings.TrimSuffix(forToken, ",") // (a file of nothing else)
		}
		out := append(append(append([]byte(nil), raw[:open+1]...), tok...), raw[open+1:]...)
		return out, nil
	}
	if i := bytes.Index(raw, []byte(forToken)); i == open+1 {
		return append(append([]byte(nil), raw[:i]...), raw[i+len(forToken):]...), nil
	}
	// (not as this put it there - a file somebody wrote otherwise: read and written anew, without it)
	var doc map[string]json.RawMessage
	if json.Unmarshal(raw, &doc) != nil {
		return nil, errors.New("that is not a stack")
	}
	delete(doc, "for")
	return json.MarshalIndent(doc, "", "  ")
}

func bytesID(raw []byte) string {
	s := sha256.Sum256(raw)
	return hex.EncodeToString(s[:])
}

// keepSoundFor: one of the player's own sounds is for everybody, or for their own Pungs alone. Only a sound that
// could be offered at all: one that stays home for another reason has no choice to make (the library says why).
func (lib *soundLib) keepSoundFor(module, name, who string) error {
	if who != "" && who != forMine {
		return errors.New("for everybody, or for your own Pungs")
	}
	state, meta, err := lib.store.Read(module, name)
	if err != nil {
		return err
	}
	if meta == nil {
		meta = &pungMeta{}
	}
	if meta.For == who {
		return nil
	}
	if share, why := lib.shareOf(module, name, nil); share == "home" || share == "maker" || share == "" {
		if why == "" {
			why = "It is not one of your own sounds."
		}
		return errors.New(why)
	}
	_, path, err := lib.store.find(module, name)
	if err != nil {
		return err
	}
	before, _ := readSound(path) // (as it is offered now, where it is)
	meta.For = who
	if err := lib.store.Save(module, name, state, meta); err != nil {
		return err
	}
	after, _ := readSound(path)
	lib.h.keptFor("preset", who, before, after)
	return nil
}

// keepStackFor: the same for a stack kept here, in either folder a stack lives in
func (h *Host) keepStackFor(name, who string) error {
	if who != "" && who != forMine {
		return errors.New("for everybody, or for your own Pungs")
	}
	// (a device's stack is found as the keep finds it; a whole project's by its file's name)
	var paths []string
	if h.stacks != nil {
		if p := h.stacks.find("", name); p != "" {
			paths = append(paths, p)
		}
	}
	if file := rackFileName(name); file != "" {
		paths = append(paths, filepath.Join(h.dataDir, rackStackDir, file+".json"))
	}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if stackFor(raw) == who {
			return nil
		}
		if share, why := h.stackShare(path); share == "home" || share == "maker" || share == "" {
			if why == "" {
				why = "It is not one of your own stacks."
			}
			return errors.New(why)
		}
		out, err := setStackFor(raw, who)
		if err != nil {
			return err
		}
		fi, _ := os.Stat(path)
		mode := os.FileMode(0o644)
		if fi != nil {
			mode = fi.Mode().Perm()
		}
		if err := writeFileAtomicMode(path, out, mode); err != nil {
			return err
		}
		h.keptFor("stack", who, raw, out)
		return nil
	}
	return errors.New("no stack of that name is kept here")
}

// keptFor: a thing's choice changed here. The player's other Pungs have the file so at once, the network hears
// what is offered now, and pung.live is told where the thing was out already (or is out again).
func (h *Host) keptFor(kind, who string, before, after []byte) {
	h.peersKick()
	n := h.netw
	if n == nil || n.withdrawals == nil {
		return
	}
	if who == forMine && len(before) > 0 {
		n.withdrawals.want(kind, bytesID(before), true) // (the thing as it was offered)
	} else if who == "" && len(after) > 0 {
		n.withdrawals.want(kind, bytesID(after), false) // (the thing as it is offered again)
	}
	n.wake()
}

// ---- the word to pung.live --------------------------------------------------------------------------------------

const withdrawContext = "pung-net-withdraw-v1\n"

// withdrawals: what this Pung's player took back from everybody, and gave to everybody again, that pung.live has
// not been told yet; and what it was told is down, so that giving it back is said too
type withdrawals struct {
	mu     sync.Mutex
	saying sync.Mutex // one telling at a time: two rounds at once said the same word twice
	path   string
	// by kind/id: Down is what the player wants; Said is what pung.live was last told ("" never, "down", "up")
	m map[string]*withdrawal
}

type withdrawal struct {
	Kind string    `json:"kind"`
	ID   string    `json:"id"`
	Down bool      `json:"down"`
	Said string    `json:"said,omitempty"`
	At   time.Time `json:"at"`
}

func newWithdrawals(dir string) *withdrawals {
	w := &withdrawals{path: filepath.Join(dir, "withdrawals.json"), m: map[string]*withdrawal{}}
	if raw, err := os.ReadFile(w.path); err == nil {
		var list []*withdrawal
		if json.Unmarshal(raw, &list) == nil {
			for _, x := range list {
				if x != nil && validSHA(x.ID) {
					w.m[x.Kind+"/"+x.ID] = x
				}
			}
		}
	}
	return w
}

func (w *withdrawals) saveLocked() {
	list := make([]*withdrawal, 0, len(w.m))
	for _, x := range w.m {
		list = append(list, x)
	}
	raw, _ := json.MarshalIndent(list, "", " ")
	os.MkdirAll(filepath.Dir(w.path), 0o755) //nolint:errcheck
	writeWhole(w.path, raw, 0o644)           //nolint:errcheck
}

// want: the player's choice about one thing, as pung.live is to hear it
func (w *withdrawals) want(kind, id string, down bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	k := kind + "/" + id
	x := w.m[k]
	if x == nil {
		if !down {
			return // (given to everybody, and never taken back through here: nothing to lift)
		}
		x = &withdrawal{Kind: kind, ID: id}
		w.m[k] = x
	}
	x.Down, x.At = down, time.Now().UTC()
	w.saveLocked()
}

// unsaid: what pung.live has not been told yet
func (w *withdrawals) unsaid() []withdrawal {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []withdrawal
	for _, x := range w.m {
		if (x.Down && x.Said != "down") || (!x.Down && x.Said == "down") {
			out = append(out, *x)
		}
	}
	return out
}

// said: pung.live took the word (or says there is nothing to take: gone tells which)
func (w *withdrawals) said(x withdrawal, gone bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	k := x.Kind + "/" + x.ID
	cur := w.m[k]
	if cur == nil || cur.Down != x.Down {
		return // (changed again meanwhile: the next round says that)
	}
	if !x.Down || gone {
		delete(w.m, k) // (offered again, or never out: nothing more to remember)
	} else {
		cur.Said = "down"
	}
	w.saveLocked()
}

// sayWithdrawals: what is unsaid, said to pung.live (each round, until it was heard)
func (n *network) sayWithdrawals(ctx context.Context) {
	if n.withdrawals == nil || !n.live() {
		return
	}
	_, g := n.heldGrant()
	if g == nil {
		return
	}
	n.withdrawals.saying.Lock()
	defer n.withdrawals.saying.Unlock()
	for _, x := range n.withdrawals.unsaid() {
		body, _ := json.Marshal(map[string]any{"v": 1, "member": n.id.Fingerprint, "at": time.Now().UTC(), "account": g.Account,
			"kind": x.Kind, "object": x.ID, "down": x.Down})
		cert, sig, err := signProof(withdrawContext, n.id, body)
		if err != nil {
			return
		}
		wrapped, _ := json.Marshal(map[string]any{"word": json.RawMessage(body), "cert": cert, "sig": sig})
		c, cancel := context.WithTimeout(ctx, 20*time.Second)
		req, err := http.NewRequestWithContext(c, "POST", netDirAddress+"/v1/net/withdraw", bytes.NewReader(wrapped))
		if err != nil {
			cancel()
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "Pung/"+buildVersion)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			cancel()
			return // (pung.live is not there: said at the next round)
		}
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
		res.Body.Close()
		cancel()
		var out struct {
			OK    bool   `json:"ok"`
			Known bool   `json:"known"`
			Error string `json:"error"`
		}
		if res.StatusCode == 404 {
			return // (a pung.live from before this: it says nothing, and is asked again)
		}
		if json.Unmarshal(raw, &out) != nil {
			continue
		}
		if out.OK {
			n.withdrawals.said(x, !out.Known)
			if out.Known {
				// (pung.live signed a word because of this: it is heard in this very round, not at this Pung's
				// next turn to ask - or a thing given to everybody again stood unoffered here for three minutes)
				if n.downs != nil {
					n.downs.mu.Lock()
					n.downs.asked = time.Time{}
					n.downs.mu.Unlock()
				}
				log.Printf("network: pung.live was told a %s of this player's is %s", x.Kind,
					map[bool]string{true: "no longer offered to anybody", false: "offered again"}[x.Down])
			}
			continue
		}
		if res.StatusCode == 403 || res.StatusCode == 409 {
			// (not this account's to say, or pung.live's own word stands on it: not asked again)
			n.withdrawals.said(x, true)
			log.Printf("network: pung.live did not take this player's word about a %s: %s", x.Kind, out.Error)
		}
	}
}
