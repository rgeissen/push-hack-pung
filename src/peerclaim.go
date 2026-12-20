package main

// peerclaim.go: a deployment has a say in which account it belongs to.
//
// Until 2026-11-30, any browser on the home network that was signed in to
// any pung.live account could register any Pung that answered there: the
// page held the account's grant, the deployment took it, and that was
// that. It is how a stand-in of mine ended up four times over in the
// owner's own account, and it is also how a guest on your network could
// quietly take your Push into theirs.
//
// So: AN ACCOUNT IS LET IN ONCE, BY SOMEBODY AT THE MACHINE.
//
// What counts as "at the machine" is not the same on both, and pretending
// otherwise would be theatre:
//
//	a Mac    its Pung listens on 127.0.0.1 and nowhere else
//	or a PC  (place_*.go), so whoever has its page open is already at
//	         that computer. Since 2026-12-04 pung.live's own page, signed
//	         in, in a browser on that computer, is that proof too: its
//	         registration lets the account in with no question
//	         (letInBySignIn). A press on Pung's page remains for a call
//	         that is not pung.live's.
//	a Push   its page is on the home network, so a press there proves only
//	         that somebody is on the network - which is exactly what we are
//	         guarding against. The press must be ON THE PUSH, in Pung's own
//	         view, where only hands in the room can make it - to take a
//	         Push out of the account it belongs to into another. A Push
//	         that belongs to NO account joins with the first
//	         sign-in on pung.live on its network, no press (the owner's
//	         choice, 2026-12-04): the guest who signs in first on a network
//	         whose player never did is the risk that choice accepts.
//
// Once an account is let in it stays in: renewals, a changed roster and
// every later registration of that account go straight through, so this is
// one press in the life of a deployment, not a question every visit.
//
// What is remembered is the account's name without meaning, nothing else.

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// claimWait: a claim nobody answers is forgotten, so a page that asked once
// and went away does not leave a question standing for ever
const claimWait = 10 * time.Minute

// claim: an account asking to take this deployment in
type claim struct {
	Account string    `json:"account"`
	Nick    string    `json:"nick,omitempty"` // what the account calls itself, where it said
	At      time.Time `json:"at"`
}

// claimRefusedFor: how long an account that was refused at the machine is
// not asked for again. A page with Deployments open asks every few seconds;
// without this a No lasted eight seconds and the question took the Push's
// surface again and again (review, 2026-12-01).
const claimRefusedFor = 30 * time.Minute

type claimStore struct {
	refused map[string]time.Time // accounts somebody at the machine said no to, and when
	mu      sync.Mutex
	path    string
	allowed map[string]bool
	pending *claim
	lapsed  map[string]time.Time // accounts whose question went unanswered, and when (not raised again unasked)
}

// (There is deliberately no "tell the view" callback here. It would be
// called from the HTTP handler holding this lock, and the view's own lock
// is taken the other way round every frame: that is a deadlock waiting for
// the one moment both happen at once. The view asks waiting() as it draws,
// which is at worst half a second later and cannot hang.)

func newClaims(dataDir string) *claimStore {
	c := &claimStore{path: filepath.Join(dataDir, "peer", "claims.json"), allowed: map[string]bool{}}
	if raw, err := os.ReadFile(c.path); err == nil {
		var doc struct {
			Allowed []string `json:"allowed"`
		}
		if json.Unmarshal(raw, &doc) == nil {
			for _, a := range doc.Allowed {
				c.allowed[a] = true
			}
		}
	}
	return c
}

// saveLocked: only what was allowed is kept. A claim that was never
// answered is of the moment, and a restart is as good an answer as "no".
func (c *claimStore) saveLocked() {
	list := make([]string, 0, len(c.allowed))
	for a := range c.allowed {
		list = append(list, a)
	}
	sort.Strings(list)
	raw, err := json.MarshalIndent(map[string]any{"allowed": list}, "", " ")
	if err != nil {
		return
	}
	os.MkdirAll(filepath.Dir(c.path), 0o755) //nolint:errcheck
	writeWhole(c.path, raw, 0o600)           //nolint:errcheck
}

// allows: this account has been let in by somebody at the machine
func (c *claimStore) allows(account string) bool {
	if account == "" {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.allowed[account]
}

// none: no account has ever been let in. The first registration of a
// deployment that has never belonged to anybody is not a theft, and asking
// then would be a question with no meaning yet - see firstIsFree.
func (c *claimStore) none() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.allowed) == 0
}

// wants: an account asks for this deployment. It is remembered until
// somebody at the machine answers, or until it goes stale.
func (c *claimStore) wants(account, nick string) { c.ask(account, nick, true) }

// ask: an account asks for this deployment; whether a question stands for it now. again: the player pressed to ask
// (pung.live's "Ask again"). A question that went unanswered is not raised again by a page's own sweep for
// claimRefusedFor: the sweep asked every few seconds, so ten minutes after the first question nobody answered,
// Pung's view took the Push from Live once more, mid-performance possibly, and so on every ten minutes while a
// Deployments tab stayed open (the review of 2026-12-09, docs/WAITING.md)
func (c *claimStore) ask(account, nick string, again bool) bool {
	if account == "" {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if at, no := c.refused[account]; no && time.Since(at) < claimRefusedFor {
		return false // (said no to, lately: not asked again)
	}
	c.lapseLocked()
	if c.pending != nil && c.pending.Account == account {
		if nick != "" {
			c.pending.Nick = cleanNick(nick)
		}
		return true // (the same question stands; asking again does not reset it)
	}
	if at, ok := c.lapsed[account]; ok && time.Since(at) < claimRefusedFor && !again {
		return false
	}
	delete(c.lapsed, account)
	c.pending = &claim{Account: account, Nick: cleanNick(nick), At: time.Now()}
	return true
}

// lapseLocked: a question past claimWait goes, and its account is remembered as unanswered
func (c *claimStore) lapseLocked() {
	if c.pending == nil || time.Since(c.pending.At) <= claimWait {
		return
	}
	if c.lapsed == nil {
		c.lapsed = map[string]time.Time{}
	}
	c.lapsed[c.pending.Account] = time.Now()
	c.pending = nil
}

// lapsedLately: that account's question went unanswered within claimRefusedFor
func (c *claimStore) lapsedLately(account string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lapseLocked()
	at, ok := c.lapsed[account]
	return ok && time.Since(at) < claimRefusedFor
}

// refusedLately: that account was said no to at the machine within
// claimRefusedFor
func (c *claimStore) refusedLately(account string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	at, no := c.refused[account]
	return no && time.Since(at) < claimRefusedFor
}

// waiting: the claim somebody at the machine has to answer, or nil
func (c *claimStore) waiting() *claim {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lapseLocked()
	if c.pending == nil {
		return nil
	}
	p := *c.pending
	return &p
}

// allow: somebody at the machine said yes. It answers the account that is
// now let in.
func (c *claimStore) allow() (string, bool) { return c.allowAccount("") }

// allowAccount: the yes was for THAT account, the one the screen showed.
// Another account's claim that landed between the drawing and the press
// is not what was answered (review, 2026-12-01). "" answers whatever
// stands.
func (c *claimStore) allowAccount(shown string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pending == nil || time.Since(c.pending.At) > claimWait {
		c.pending = nil
		return "", false
	}
	if shown != "" && c.pending.Account != shown {
		return "", false
	}
	a := c.pending.Account
	c.allowed[a] = true
	c.pending = nil
	c.saveLocked()
	return a, true
}

// deny: somebody at the machine said no. That account is not asked for
// again for claimRefusedFor; after that it may ask again. What is refused
// is this asking, not that account for ever.
func (c *claimStore) deny() {
	c.mu.Lock()
	if c.pending != nil {
		if c.refused == nil {
			c.refused = map[string]time.Time{}
		}
		c.refused[c.pending.Account] = time.Now()
	}
	c.pending = nil
	c.mu.Unlock()
}

// forget: this deployment is out of that account, so it must be let in
// again before it can be taken back. Called where a player takes it out on
// its own page (peerapi.go).
func (c *claimStore) forget(account string) {
	if account == "" {
		return
	}
	c.mu.Lock()
	had := c.allowed[account]
	delete(c.allowed, account)
	if had {
		c.saveLocked()
	}
	c.mu.Unlock()
}

// ---- who may say yes ---------------------------------------------------------
//
// pressedHere: a press that proves somebody is at this machine.
//
// On a Mac, Pung answers 127.0.0.1 and nothing else, so a request to its
// own page came from that Mac: the press is proof. On a Push the page is on
// the home network, so no request to it proves anything of the kind, and
// the press has to be made on the Push itself (claimview.go).
func pressedHere() bool { return onComputer }

// claimStatus: what the deployment's own page needs to show
func (c *claimStore) status() map[string]any {
	w := c.waiting()
	out := map[string]any{"press_here": pressedHere()}
	c.mu.Lock()
	out["allowed"] = len(c.allowed)
	c.mu.Unlock()
	if w == nil {
		return out
	}
	// until: when the question goes unanswered (the page counts down to it: docs/WAITING.md)
	out["waiting"] = map[string]any{"account": w.Account, "nick": w.Nick, "at": w.At, "until": w.At.Add(claimWait)}
	return out
}

// firstIsFree: whether a deployment that has never belonged to any account
// lets the first one in without asking.
//
// It does NOT. The owner, 2026-11-30: "I want to be consistent - so we have
// to implement this." A first registration that nobody at the machine
// agreed to is exactly the one that put a stand-in of mine into his
// account, and a rule with an exception for the commonest case is not a
// rule. The cost is one press when a player first signs in, which is what
// every other thing they own asks of them.
const firstIsFree = false

// claimAsk: where the press has to be made, in the words the page and the
// caller both show
func claimAsk(h *Host) string {
	if pressedHere() {
		return "this deployment has not been let into that account yet: allow it on this " + here.Name + "'s own Pung page"
	}
	if onMove {
		return "this deployment has not been let into that account yet: allow it on the Move itself: Shift + step button 13 opens Schwung's Tools, then Pung"
	}
	return "this deployment has not been let into that account yet: allow it on the Push itself, in Pung's view"
}

// letInBySignIn: a registration that is its own press - pung.live's page,
// signed in, on the computer whose Pung this is, or on the home network of a
// deployment that belongs to no account yet (peerapi.go, the register call).
// A browser always says where a page that calls another host is from; a
// program that says it falsely is on this computer or this network anyway,
// and could call the page's own press as well.
func letInBySignIn(r *http.Request, inNoAccount bool) bool {
	if inProcess(r) {
		// the app on an iPad, after its own sign-in with pung.live (docs/PUNG-IOS.md, 5a): the call comes through
		// the in-process door, which only the app and Pung's own page in it reach - somebody at this machine
		return true
	}
	if !siteOrigins[r.Header.Get("Origin")] {
		return false
	}
	if pressedHere() { // (a computer: the sign-in on it, never one on another machine through its page there: pagehome.go)
		return fromThisMachine(r)
	}
	return inNoAccount
}

// allowNow: let that account in without a question (letInBySignIn); a
// question of the same account that stood is answered with it
func (c *claimStore) allowNow(account string) {
	if account == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.allowed[account] = true
	if c.pending != nil && c.pending.Account == account {
		c.pending = nil
	}
	c.saveLocked()
}
