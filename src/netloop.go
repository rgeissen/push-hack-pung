package main

// netloop.go: what the network does by itself (docs/OPEN-NETWORK.md;
// network.go has the whole of it).
//
// Every round, while the player has it switched on:
//
//	the directory   where this deployment is, what it is looking for, who else is there
//	hello           to the members it has not greeted lately
//	the pack        a signed pack newer than this one, from any member: this is how a
//	                module update reaches a deployment that cannot reach pung.live
//	packages        what is wanted - an update of something installed here, or
//	                everything, where this deployment seeds - taken from a member that has it
//	the library     stacks and presets, where the player shares them (and only then)
//
// Nothing here blocks anything a player is doing. A round is a few seconds
// of waiting at most, and a package comes in on a goroutine of its own.

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"
)

// (variables: the tests do not wait minutes)
var (
	netRound      = 5 * time.Minute  // how often a round comes round by itself
	netAnnounceIn = 10 * time.Minute // how often the directory is told where this deployment is
	netGreetIn    = 30 * time.Minute // how often a member is greeted again
	netFirstRound = 20 * time.Second // the first round after a start
	netGetWait    = 90 * time.Second // what an install waits for the network before it goes to pung.live
	netChangedIn  = 5 * time.Second  // how long after the player's last save, rename or removal the network is told
)

func (n *network) run(ctx context.Context) {
	defer close(n.done)
	t := time.NewTimer(netFirstRound)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-n.kick:
		case <-n.changed:
			// the player saved, renamed or removed something of theirs: the
			// network hears of it now, not at the next round. Until 2026-12-15
			// it was the next round, up to five minutes on: a maker who saved a
			// preset and looked at their page on pung.live did not find it.
			if !n.settle(ctx) {
				return
			}
			n.scanLibrary()
		}
		if !t.Stop() {
			select {
			case <-t.C:
			default:
			}
		}
		n.letGoUnshared() // (whatever changed the switches: a page, a settings import)
		n.round(ctx)
		t.Reset(netRound)
	}
}

// libraryChanged: what this Pung may offer has changed by its player's hand.
// Never blocks.
func (n *network) libraryChanged() {
	if n == nil || n.changed == nil {
		return
	}
	select {
	case n.changed <- struct{}{}:
	default:
	}
}

// settle: wait until the player's hand has been still for netChangedIn (a
// bank saved preset by preset is one announcement, not twenty). False: ctx
// ended first.
func (n *network) settle(ctx context.Context) bool {
	d := time.NewTimer(netChangedIn)
	defer d.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-n.changed:
			d.Reset(netChangedIn)
		case <-d.C:
			return true
		}
	}
}

func (n *network) round(ctx context.Context) {
	if !n.on() {
		return
	}
	// the pack read again once it is older than catalogTTL, whether or not
	// anybody has the page open: a seeder holds every package of the pack it
	// knows, and until 2026-12-02 it knew the one of the last visit to its
	// page, so a new instrument reached no seeder by itself. Asking costs
	// the signature's few bytes while the pack has not changed (servedPack).
	if n.h.mods != nil {
		n.h.mods.catalog(false)
	}
	// a seeder follows every platform's pack, not only its own (netseed.go)
	if n.seeder() {
		n.seedFollow(ctx)
		n.seedPrune()
	}
	want := n.wantList()
	key := strings.Join(want, ",")
	n.mu.Lock()
	since, same := time.Since(n.lastDir), n.lastWant == key
	n.mu.Unlock()
	// the directory is told where this deployment is now and then, and
	// whenever what it is looking for has changed (so a member that has it
	// is named back at once)
	if since > netAnnounceIn || !same || n.needsGrant() || !n.member() || n.nameUnsaid() {
		c, cancel := context.WithTimeout(ctx, 25*time.Second)
		n.mu.Lock()
		n.lastWant = key
		n.mu.Unlock()
		if _, err := n.dir.announce(c, want); err != nil {
			n.mu.Lock()
			n.dirErr = err.Error()
			n.mu.Unlock()
			if n.needsGrant() {
				log.Printf("network: the directory: %v", err)
			}
		}
		cancel()
	}
	// pung.live's words that a thing is not to be offered, heard and acted on (netdown.go): before anything is
	// said or handed over in this round
	n.sayWithdrawals(ctx) // (what this player took back from everybody, or gave back: keepfor.go)
	n.hearDowns(ctx)
	if !n.live() {
		return
	}
	// what this deployment offers, to the index: only where the library's
	// root has moved, and now and then anyway, so an index that lost
	// everything fills again by itself (netregistry.go)
	if n.shares().any() || n.h.settings.get().ShareFactory {
		c, cancel := context.WithTimeout(ctx, indexAnnWait)
		if err := n.reg.announceLibrary(c, false); err != nil && err != errNoIndex {
			log.Printf("network: the index: %v", err)
		}
		cancel()
	}
	n.greetRound(ctx)
	n.packRound(ctx)
	n.fetchRound(ctx)
	n.sayRound(ctx)
}

// greetRound: hello to the members not greeted lately, so that each knows
// what the other holds and shares. A member that does not answer is left
// alone for a while (netBackoff).
func (n *network) greetRound(ctx context.Context) {
	for _, m := range n.askable() {
		if !n.needsGreeting(m) {
			continue
		}
		c, cancel := context.WithTimeout(ctx, netCallWait)
		if _, err := n.greet(c, m); err == nil {
			n.told(m.ID)
		}
		cancel()
	}
}

// ---- the pack --------------------------------------------------------------

// signedPack: the signed pack document this deployment holds, as bytes and
// signature (what pung.live served last, or what a member handed over).
// Pung's own pack, which came with the binary, carries no signature and is
// not passed on: what travels must be checkable by whoever gets it.
func (n *network) signedPack() ([]byte, []byte, error) {
	if n.h == nil || n.h.mods == nil {
		return nil, nil, errors.New("no modules here")
	}
	raw, err := os.ReadFile(n.h.mods.path("pack.json"))
	if err != nil {
		return nil, nil, err
	}
	sig, err := os.ReadFile(n.h.mods.path("pack.json.sig"))
	if err != nil {
		return nil, nil, err
	}
	if err := verifyPack(raw, sig); err != nil {
		return nil, nil, err
	}
	return raw, sig, nil
}

func (n *network) signedPackDoc() *catalogDoc {
	raw, _, err := n.signedPack()
	if err != nil {
		return nil
	}
	doc, err := parsePack(raw)
	if err != nil {
		return nil
	}
	return doc
}

// packRound: a signed pack newer than the one here, from a member. The
// signature is Pung's pack key's, so what is taken is the registry's work
// whoever carried it; a member that hands over anything else is ignored.
func (n *network) packRound(ctx context.Context) {
	mine := ""
	if doc := n.signedPackDoc(); doc != nil {
		mine = doc.GeneratedAt
	}
	for _, m := range n.askable() {
		// a pack is a platform's own: a Mac's is refused by parsePack here
		// every round, 200 KB and a log line each (review, 2026-12-01)
		// (a seeder serves every platform it names: netseed.go)
		if !m.serves(packPlatform) {
			continue
		}
		// a member whose pack is not known yet is asked all the same (the
		// document is small): it may not have said hello here
		if theirs := m.packOf(packPlatform); theirs != "" && mine != "" && !packNewer(theirs, mine) {
			continue
		}
		c, cancel := context.WithTimeout(ctx, netCallWait)
		var out struct {
			Pack string `json:"pack"`
			Sig  string `json:"sig"`
		}
		err := n.callJSON(c, m, "GET", netProtocol+"/pack?platform="+packPlatform, nil, &out)
		cancel()
		if err != nil {
			continue
		}
		raw, derr := base64.StdEncoding.DecodeString(out.Pack)
		if derr != nil || len(raw) == 0 {
			continue
		}
		if err := n.takePack(raw, []byte(out.Sig), who(m)); err != nil {
			log.Printf("network: the pack %s offered: %v", who(m), err)
			continue
		}
		return
	}
}

// takePack: a pack document from a member, checked and put in place as the
// one this deployment goes by. Signed with Pung's pack key, for this kind
// of machine, and newer than the one here, or it is not taken.
func (n *network) takePack(raw, sig []byte, from string) error {
	if err := verifyPack(raw, sig); err != nil {
		return err
	}
	doc, err := parsePack(raw)
	if err != nil {
		return err
	}
	mm := n.h.mods
	if mm == nil {
		return errors.New("no modules here")
	}
	if mine := n.signedPackDoc(); mine != nil && !packNewer(doc.GeneratedAt, mine.GeneratedAt) {
		return nil // (not newer: nothing to do)
	}
	if err := writeFileAtomic(mm.path("pack.json"), raw); err != nil {
		return fmt.Errorf("keeping the pack: %w", err)
	}
	if err := writeFileAtomic(mm.path("pack.json.sig"), sig); err != nil {
		return fmt.Errorf("keeping the pack's signature: %w", err)
	}
	log.Printf("network: a newer pack (%s) came from %s", doc.GeneratedAt, from)
	n.helloChanged() // (the members hear which pack this deployment holds now)
	n.note(netTransfer{Way: "in", Kind: "pack", What: doc.GeneratedAt, Who: from, Size: int64(len(raw))})
	mm.catalogPack(true) // (it reads the file that was just written, and pung.live if it answers)
	n.wake()
	return nil
}

// ---- packages ---------------------------------------------------------------

// wantList: the packages this deployment is looking for. A seeder wants
// every package of the pack; everyone else wants the ones it would install
// next - an update of a module it has - so that an update is there when its
// player presses it, and offline too.
func (n *network) wantList() []string {
	mm := n.h.mods
	if mm == nil {
		return nil
	}
	ents := mm.catalogEntries()
	seed := n.seeder()
	if len(ents) == 0 && !seed {
		return nil
	}
	if !seed && n.h.settings.get().NetNoAuto {
		return nil
	}
	inst := mm.installed()
	gives := n.givesBoth()
	var want []string
	for _, e := range ents {
		if e.SHA256 == "" || n.st.has(e.SHA256) {
			continue
		}
		if seed {
			want = append(want, strings.ToLower(e.SHA256))
			continue
		}
		if n.earned(e) && !gives {
			continue // (not this deployment's to take, until it shares both)
		}
		in, ok := inst[e.ID]
		if !ok || pungTooOld(e) {
			continue // (not installed here: it is fetched when its player asks for it)
		}
		if versionLess(in.Version, e.Version) {
			want = append(want, e.SHA256) // an update of something that is here
		}
	}
	// a seeder wants every package of every platform's pack it keeps
	if seed {
		seen := map[string]bool{}
		for _, w := range want {
			seen[w] = true
		}
		for _, s := range n.seedEntries() {
			sha := strings.ToLower(s.e.SHA256)
			if !seen[sha] && !n.st.has(sha) {
				seen[sha] = true
				want = append(want, sha)
			}
		}
	}
	return want
}

// fetchRound: what is wanted, from the members that have it. A few at a
// time, seeders last among equals (they serve everyone; a member nearer by
// serves one).
func (n *network) fetchRound(ctx context.Context) {
	want := n.wantList()
	if len(want) == 0 {
		return
	}
	sizes := map[string]int64{}
	if n.seeder() {
		for _, s := range n.seedEntries() {
			sizes[strings.ToLower(s.e.SHA256)] = s.e.Size
		}
	}
	for _, e := range n.h.mods.catalogEntries() {
		if e.SHA256 != "" {
			sizes[strings.ToLower(e.SHA256)] = e.Size
		}
	}
	sem := make(chan struct{}, netTakeAtOnce)
	var wg sync.WaitGroup
	for _, sha := range want {
		if ctx.Err() != nil {
			break
		}
		sha := strings.ToLower(sha)
		if n.st.has(sha) {
			continue
		}
		sem <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			if err := n.get(ctx, sha, sizes[sha]); err != nil && !errors.Is(err, context.Canceled) {
				// a seeder is where the pack enters the network: what no
				// member has, it fetches from the registry itself
				if n.seeder() {
					if err2 := n.seedFrom(ctx, sha); err2 != nil {
						n.noteWant(sha, err2)
					}
					return
				}
				n.noteWant(sha, err)
			}
		}()
	}
	wg.Wait()
}

func (n *network) noteWant(sha string, err error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.wantErr == nil {
		n.wantErr = map[string]string{}
	}
	if len(n.wantErr) > 200 {
		n.wantErr = map[string]string{}
	}
	n.wantErr[sha] = err.Error()
}

// get: one package from whichever member has it. The store checks the
// checksum as it arrives, so what lands is that package or nothing.
// errAppTakesNoPackage: an app's answer to any package (docs/PUNG-IOS.md, 5a; docs/PUNG-ANDROID.md: Google Play
// forbids native code from elsewhere as the App Store does)
var errAppTakesNoPackage = errors.New("no package is taken here: the instruments come with the app")

func (n *network) get(ctx context.Context, sha string, size int64) error {
	if inApp() {
		// nothing native reaches an iPad but with the app (App Review 2.5.2): its instruments are the app's own
		return errAppTakesNoPackage
	}
	if n.st.has(sha) {
		return nil
	}
	if !n.live() {
		return errors.New("this deployment is not in the network")
	}
	var last error = errors.New("no member has it")
	for _, m := range n.askable() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// a package is a platform's own: a Push's does not run on a Mac, and a
		// Mac member has none of a Push's. Everything else a member holds -
		// pages, ratings, presets, stacks - is asked of every kind (2026-12-01;
		// until then the directory named one kind only, which cut the network
		// in two for the things that do not care about the machine).
		if !m.serves(packPlatform) { // (a seeder serves every platform it names: netseed.go)
			continue
		}
		// a member that did not answer lately is left to the greeting round:
		// an install should not wait on dead addresses before pung.live is
		// tried (review, 2026-12-01: every NAT'd member is named at a port
		// nobody can reach)
		if m.Failed > 0 {
			continue
		}
		c, cancel := context.WithTimeout(ctx, netCallWait)
		var have struct {
			Have bool  `json:"have"`
			Size int64 `json:"size"`
		}
		err := n.callJSON(c, m, "GET", netProtocol+"/have?sha="+sha, nil, &have)
		cancel()
		if err != nil || !have.Have {
			if err != nil {
				last = err
			}
			continue
		}
		if err := n.fetchPackage(ctx, m, sha, size); err != nil {
			last = err
			continue
		}
		return nil
	}
	return last
}

// seedFrom: a package from the registry into the store, for a seeder. It is
// the ordinary download (modmgr.go, openURL), summed into the store as a
// member's would be, so a seeder can never seed something else.
func (n *network) seedFrom(ctx context.Context, sha string) error {
	mm := n.h.mods
	if mm == nil {
		return errors.New("no modules here")
	}
	var ent *catalogEntry
	for _, e := range mm.catalogEntries() {
		if strings.EqualFold(e.SHA256, sha) {
			c := e
			ent = &c
			break
		}
	}
	var srcs []string
	if ent != nil {
		srcs = mm.assetSources(*ent)
	} else {
		// a package of another platform's pack (netseed.go)
		ent, srcs = n.seedSources(sha)
	}
	if ent == nil {
		return errors.New("the pack does not name that package")
	}
	ctx, cancel := context.WithTimeout(ctx, netFetchWait)
	defer cancel()
	// Pung's own copy of the pack (catalog/ beside the binary, a file://
	// source) counts: a seeder on a fresh release holds what that release
	// carries without asking pung.live for it at all. Until 2026-12-02 a
	// file:// source was skipped here as "handled elsewhere", and nothing
	// else handled it: the DiskStation's seeder on 0.8.3 wanted TinySID's
	// package for good while the same bytes lay beside its binary. The store
	// itself is never among the sources (what it has is never wanted), and
	// take checks the checksum, so a wrong file is refused, not kept.
	var last error = errors.New("nowhere to fetch it from")
	for _, src := range srcs {
		body, err := openURL(ctx, src)
		if err != nil {
			last = err
			continue
		}
		_, err = n.st.take(sha, body, ent.Size)
		body.Close()
		if err != nil {
			last = err
			continue
		}
		log.Printf("network: seeding %s (%s)", ent.ID, sha[:8])
		return nil
	}
	return last
}

// Get: the network's answer to "install this now" (modmgr.install). It
// waits a bounded time and says whether the package is in the store.
//
// A deployment that knows no member yet asks the directory first: a player
// who has just switched the network on and presses Install should not wait
// for the next round to come by.
// Get: a package from the network, for the module manager. What comes this
// way is remembered, so that it can be put to sleep if its player leaves
// the network (netdormant.go).
func (n *network) Get(sha string, size int64) error {
	if !n.live() {
		return errors.New("the network is off here")
	}
	ctx, cancel := context.WithTimeout(context.Background(), netGetWait)
	defer cancel()
	if len(n.askable()) == 0 {
		c, cancel2 := context.WithTimeout(ctx, 20*time.Second)
		n.dir.announce(c, []string{sha}) //nolint:errcheck
		cancel2()
		n.greetRound(ctx)
	}
	err := n.get(ctx, sha, size)
	if err == nil {
		n.packageCame(sha) // (it is earned by sharing: netdormant.go)
	}
	return err
}

// ---- stacks and presets --------------------------------------------------

// sayRound: this deployment's page (what it offers), and the sayings it
// and the members have heard. The index is how the network can be browsed
// without anybody reporting what they do (netindex.go).
func (n *network) sayRound(ctx context.Context) {
	now := time.Now()
	n.index.sweep(now)
	// its own digest, said again when its library has moved or half a day
	// has passed (a digest that is not said again goes stale and is dropped)
	if ss, err := n.digestSay(); err == nil {
		cur := n.myDigestSaid()
		if cur == nil || cur.Digest == nil || cur.Digest.Root != n.myDigest().Root || now.Sub(cur.At) > 12*time.Hour {
			if err := n.index.take(*ss, now); err == nil {
				n.index.save()
			}
		}
	}
	oldest := now.Add(-sayLife)
	for _, m := range n.askable() {
		// A cursor per member (review, 2026-12-01: without one every round
		// carried "the newest 200 of 30 days" both ways - 300 KB a member a
		// round - and a saying beyond the newest 200 never came at all).
		// Forward: what is newer than the newest heard from it. Backward,
		// until a page comes back short: what is older than the oldest heard,
		// so the whole 30 days arrive page by page. Digests come first on
		// every page (since()).
		cur := n.sayCursorFor(m.ID)
		after, before := oldest, time.Time{}
		if !cur.newest.IsZero() {
			after = cur.newest
		}
		if cur.newest.IsZero() || !cur.done {
			// the first page, or a page further back
			if !cur.oldest.IsZero() {
				after, before = oldest, cur.oldest
			}
		}
		c, cancel := context.WithTimeout(ctx, netCallWait)
		var out struct {
			Says  []signedSay  `json:"says"`
			Certs []signedCert `json:"certs"`
		}
		q := netProtocol + "/says?after=" + after.UTC().Format(time.RFC3339Nano)
		if !before.IsZero() {
			q += "&before=" + before.UTC().Format(time.RFC3339Nano)
		}
		err := n.callJSON(c, m, "GET", q, nil, &out)
		if err == nil {
			took := 0
			var lo, hi time.Time
			for _, ss := range out.Says {
				// (the span is of the ratings and flags: a digest comes first
				// on every page whatever its time, and would make the span
				// reach back to it)
				if say, err := readSay(ss, now); err == nil && say.Kind != sayDigest {
					if lo.IsZero() || say.At.Before(lo) {
						lo = say.At
					}
					if say.At.After(hi) {
						hi = say.At
					}
				}
				if n.index.take(ss, now) == nil {
					took++
				}
			}
			n.sayCursorMove(m.ID, lo, hi, !before.IsZero() || cur.newest.IsZero(), len(out.Says) < saysPerCall)
			if took > 0 {
				n.index.save()
			}
			// pung.live's certifications come along with the sayings. They are
			// taken from any member, because what makes one is pung.live's
			// signature and not who carries it (netcert.go).
			got := 0
			for _, sc := range out.Certs {
				if n.certs.learn(sc) {
					got++
				}
			}
			if got > 0 {
				n.certs.save() // once for the batch (netcert.go)
			}
			cancel()
			// and what this one has heard, so that a member which cannot be
			// called is not a dead end - with a budget of its own, not what
			// the read above left of its
			// (what was told last time is not told again: the cursor's "told")
			c2, cancel2 := context.WithTimeout(ctx, netCallWait)
			tell := n.index.since(cur.told, time.Time{}, saysPerCall)
			if len(tell) > 0 || cur.told.IsZero() {
				if n.callJSON(c2, m, "POST", netProtocol+"/says", map[string]any{"says": tell,
					"certs": n.certs.all(saysPerCall)}, nil) == nil {
					n.sayCursorTold(m.ID, now)
				}
			}
			cancel2()
			continue
		}
		cancel()
	}
}

// myDigestSaid: the digest this deployment last said of itself
func (n *network) myDigestSaid() *netSay {
	n.index.mu.Lock()
	defer n.index.mu.Unlock()
	return n.index.read["digest/"+n.id.Fingerprint]
}

// takeObject: one item from whichever member offers it, checked, and into
// the player's library. This is what the browser's press does: nothing is
// fetched before a player asks for it.
func (n *network) takeObject(ctx context.Context, kind, id string) (string, error) {
	if kind == kindCollection {
		name, _, err := n.takeCollection(ctx, id)
		return name, err
	}
	if !n.live() {
		return "", n.outWhy()
	}
	mine := n.shares()
	if (kind == "stack" && !mine.Stacks) || (kind == "preset" && !mine.Presets) {
		return "", fmt.Errorf("share your %ss and you can take others' (it is both ways or neither)", kind)
	}
	if !validSHA(id) {
		return "", errors.New("that is not an item")
	}
	if d := n.down(kind, id); d != nil {
		return "", downSays(d)
	}
	// taken before, and still here: the same press again makes no copy
	if name, ok := n.takenHere(kind, id); ok {
		return name, nil
	}
	if _, err := n.fetchItem(ctx, kind, id); err != nil { // (verified: the bytes are the id's)
		return "", err
	}
	name, err := n.adopt(kind, id)
	if err != nil {
		return "", err
	}
	n.helloChanged()
	n.wake()
	// the player's other Pungs have it from this one now, not at their next
	// look at its folders (45 s on the stage, 2026-12-15: a thing got on
	// pung.live was on the Push and not yet on the Mac beside it)
	n.h.peersKick()
	return name, nil
}

// hasItem: this deployment already offers that very item (the same bytes)
func (n *network) hasItem(kind, id string) bool {
	for _, it := range n.library().items(kind) {
		if it.ID == id {
			return true
		}
	}
	return false
}

// ---- how it stands ----------------------------------------------------------

func (n *network) status() map[string]any {
	// everything that takes a lock of its own FIRST: this held n.mu and
	// asked on(), which takes n.mu, and a deployment whose player was not
	// signed in hung there (2026-11-30, found with a goroutine dump)
	sg, g := n.heldGrant()
	held, bytes := n.st.count()
	on, seeder, shares, signedIn := n.on(), n.seeder(), n.shares(), n.signedIn()
	notice := n.ruleNotice(on, signedIn, g != nil)
	n.mu.Lock()
	out := map[string]any{
		"ok": true, "on": on, "member": g != nil, "nick": n.self.Nick, "nick_error": n.nickErr,
		"id": n.id.Fingerprint, "short": n.id.Fingerprint[:8],
		"seeder": seeder, "shares": shares, "port": n.port,
		"public": n.public, "mapped": n.mapped, "listens": n.port > 0,
		"packages": held, "bytes": bytes, "stats": n.stats,
		"directory": netDirAddress, "index_url": indexAddress(), "recent": append([]netTransfer{}, n.recent...),
		"rule_notice": notice,
	}
	if !n.lastDir.IsZero() {
		out["announced"] = n.lastDir.UTC()
	}
	if n.dirErr != "" {
		out["directory_error"] = n.dirErr
	}
	n.mu.Unlock()
	if g != nil {
		out["account"] = g.Account
		out["expires"] = g.Expires
		_ = sg
		// what other players see on what this player shares: their name, or pung.live's pseudonym for them
		if nick, _ := out["nick"].(string); nick != "" {
			out["shown"] = nick
		} else {
			out["shown"] = netPseudonym(g.Account)
		}
	}
	members := []map[string]any{}
	for _, m := range n.known() {
		e := map[string]any{"id": m.ID, "short": m.ID[:8], "nick": m.Nick, "seeder": m.Seeder,
			"shares": m.Shares, "reachable": m.reachable()}
		if !m.Seen.IsZero() {
			e["seen"] = m.Seen.UTC()
		}
		if m.Failed > 0 {
			e["failed"] = m.Failed
		}
		members = append(members, e)
	}
	out["members"] = members
	out["incoming"] = n.incomingItems()
	// what pung.live's word that a thing comes down did here (netdown.go): how many copies are set aside, and how
	// many of the player's own things are no longer offered (GET /api/network/recalled says which, and why)
	n.libMu.Lock()
	notOffered := 0
	if n.lib != nil {
		notOffered = len(n.lib.Down)
	}
	n.libMu.Unlock()
	out["set_aside"], out["not_offered"] = len(n.recalledNotes()), notOffered
	out["index"] = n.indexStatus()
	out["signed_in"] = signedIn
	if doc := n.signedPackDoc(); doc != nil {
		out["pack"] = doc.GeneratedAt
	}
	if mine := n.shares(); mine.any() {
		ix := n.library()
		out["offering"] = map[string]any{"stack": ix.Count["stack"], "preset": ix.Count["preset"],
			kindCollection: ix.Count[kindCollection],
			"instruments":  len(ix.Mods), "trimmed": ix.Trim}
	}
	want := n.wantList()
	out["wanted"] = len(want)
	// the whole pack, as a seeder would hold it: what the seeding card says in numbers
	if n.h.mods != nil {
		var cnt int
		var sz int64
		for _, e := range n.h.mods.catalogEntries() {
			if e.SHA256 != "" {
				cnt++
				sz += e.Size
			}
		}
		out["pack_count"], out["pack_bytes"] = cnt, sz
	}
	// what the network gave and what sleeps because the player left it
	// (netdormant.go): the page says it in one line, and rejoining wakes it
	if c := n.sleepingCount(); c["modules"]+c["presets"]+c["stacks"] > 0 {
		out["asleep"] = c
	}
	return out
}

func (n *network) describeShares() string {
	s := n.shares()
	switch {
	case s.Stacks && s.Presets:
		return "stacks and presets"
	case s.Stacks:
		return "stacks"
	case s.Presets:
		return "presets"
	}
	return "modules only"
}

// ---- the gossip cursor, per member (review, 2026-12-01) ---------------------

type sayCursor struct {
	newest, oldest time.Time // the span of what has been heard from it
	done           bool      // the pages further back are exhausted
	told           time.Time // what this deployment told it, up to when
}

func (n *network) sayCursorFor(id string) sayCursor {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.sayCursors == nil {
		n.sayCursors = map[string]*sayCursor{}
	}
	if c := n.sayCursors[id]; c != nil {
		return *c
	}
	return sayCursor{}
}

// sayCursorMove: a page from that member, spanning lo..hi (zero: an empty
// page). back: it was a page further back (or the first); short: it came
// back short, so there is nothing further back.
func (n *network) sayCursorMove(id string, lo, hi time.Time, back, short bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.sayCursors == nil {
		n.sayCursors = map[string]*sayCursor{}
	}
	c := n.sayCursors[id]
	if c == nil {
		c = &sayCursor{}
		n.sayCursors[id] = c
	}
	if !hi.IsZero() && hi.After(c.newest) {
		c.newest = hi
	}
	if !lo.IsZero() && (c.oldest.IsZero() || lo.Before(c.oldest)) {
		c.oldest = lo
	}
	if back && short {
		c.done = true
	}
	if c.newest.IsZero() && short {
		// nothing at all from it yet: the next round asks forward from the
		// start of the window, and there is nothing further back
		c.done = true
	}
}

func (n *network) sayCursorTold(id string, at time.Time) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.sayCursors == nil {
		n.sayCursors = map[string]*sayCursor{}
	}
	c := n.sayCursors[id]
	if c == nil {
		c = &sayCursor{}
		n.sayCursors[id] = c
	}
	c.told = at
}
