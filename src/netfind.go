package main

// netfind.go: finding something in a network that is larger than any one
// deployment can hold (docs/OPEN-NETWORK.md; network.go has the whole).
//
// A member's digest says what it can answer (netindex.go). A query goes to
// the members that can answer it - the ones that have something of this
// kind, for this instrument - and to no others. Their answers are merged by
// checksum: the same sound offered by forty members is one thing offered
// forty times. What came back is remembered, so that looking again is
// instant and works with the network unplugged.
//
// Three properties this has and a gossiped catalogue has not:
//
//	it scales      nothing is held that nobody asked for. A million sounds
//	               in the network cost a deployment the few it looked at.
//	it is current  an answer is read from the member's own library at the
//	               moment it is asked, not from what it said a day ago.
//	it says less   the existence of a player's sound reaches the members
//	               that asked for that kind of thing, not everyone alive.
//
// What it costs: an answer is only as complete as the members reachable
// now, and the page says so instead of pretending to be the whole world.
// pung.live's seeder is simply the member that can always be reached.

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	findPerMember = 60   // items one member answers at once
	findMembers   = 8    // members asked for one query
	findBodyMax   = 4096 // a query's bytes
	findKeep      = 2000 // items one query may take in
)

var (
	findWait  = 4 * time.Second  // how long a query waits for the members it asked
	findFresh = 45 * time.Second // the same query is not asked around again within this
)

// netQuery: what one member asks another. It carries no word about the
// asker - not what it holds, not what it has installed, not who its player
// is. It is a question about the answerer's library and nothing else.
type netQuery struct {
	Kind   string    `json:"kind,omitempty"`   // stack | preset | collection | "" (any)
	Module string    `json:"module,omitempty"` // only what is for this instrument
	Tag    string    `json:"tag,omitempty"`    // only what is tagged so (Live's own tags: sndtags.go)
	Q      string    `json:"q,omitempty"`      // words in the name
	Newer  time.Time `json:"newer,omitempty"`  // only what was made after this
	// Factory: name the FACTORY presets you have heard too (netfactory.go).
	// A factory preset is a reference, not a file: nothing of a module's own
	// content travels, and it is asked for only where a player wants it.
	Factory bool `json:"factory,omitempty"`
	Limit   int  `json:"limit,omitempty"`
}

func (q netQuery) clean() netQuery {
	out := netQuery{Newer: q.Newer, Limit: q.Limit, Factory: q.Factory}
	switch q.Kind {
	case "stack", "preset", kindCollection, kindFactory:
		out.Kind = q.Kind
	}
	out.Module = cleanModuleID(q.Module)
	if soundVocabulary[q.Tag] {
		out.Tag = q.Tag
	}
	out.Q = strings.ToLower(strings.TrimSpace(q.Q))
	if len(out.Q) > 80 {
		out.Q = out.Q[:80]
	}
	if out.Limit <= 0 || out.Limit > findPerMember {
		out.Limit = findPerMember
	}
	return out
}

func (q netQuery) key() string {
	f := ""
	if q.Factory {
		f = "|f"
	}
	return q.Kind + "|" + q.Module + "|" + q.Tag + "|" + q.Q + "|" + q.Newer.UTC().Format(time.RFC3339) + f
}

// netFound: one item in an answer, with what the answering member holds of
// what players said about it. A rating travels the way the thing it is
// about travels; each one is signed and is checked on arrival.
type netFound struct {
	netLibraryItem
	Says []signedSay `json:"says,omitempty"`
}

type netAnswer struct {
	Items []netFound     `json:"items"`
	More  bool           `json:"more,omitempty"`
	Count map[string]int `json:"count,omitempty"` // what this member holds of each kind
}

// ---- answering ------------------------------------------------------------

// answerFind: a member's query, answered from this deployment's library.
//
// Every member may ask, whether or not it shares anything of its own: you
// see what you are missing, which is the whole of the bargain. TAKING an
// item still needs the asker to share its own kind (answerItem).
func (n *network) answerFind(w http.ResponseWriter, r *http.Request, c *netCaller) {
	var q netQuery
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, findBodyMax)).Decode(&q) != nil {
		netFail(w, 400, "that is no query")
		return
	}
	q = q.clean()
	if m := n.memberByID(c.id); m != nil && m.Version != "" && !sharesAt(m.Version) {
		netFail(w, 403, "presets and stacks are shared with Pung "+netMinShare+" and later")
		return
	}
	mine := n.shares()
	items, more := n.libFind(q)
	if q.Factory || q.Kind == kindFactory {
		fq := q
		fq.Limit = max(0, q.Limit-len(items))
		fac, fmore := n.factoryFind(fq)
		items, more = append(items, fac...), more || fmore
	}
	out := netAnswer{Items: make([]netFound, 0, len(items)),
		Count: map[string]int{}, More: more}
	if mine.any() {
		ix := n.library()
		out.Count["stack"], out.Count["preset"] = ix.Count["stack"], ix.Count["preset"]
		out.Count[kindCollection] = ix.Count[kindCollection]
	}
	for _, it := range items {
		f := netFound{netLibraryItem: it}
		f.Says = n.index.saysAbout(it.Kind+"/"+it.ID, saysPerItem)
		out.Items = append(out.Items, f)
	}
	writeJSON(w, 200, map[string]any{"ok": true, "answer": out})
}

// libFind: this deployment's own library, as a query sees it. The offer
// index is kept by folder, and a sound's folder is the instrument it is
// for, so a query that names an instrument reads one folder's listing.
func (n *network) libFind(q netQuery) ([]netLibraryItem, bool) {
	q = q.clean()
	if !n.shares().any() {
		return nil, false
	}
	ix := n.library()
	words := strings.Fields(q.Q)
	var out []netItem
	for _, d := range ix.Dirs {
		if q.Kind != "" && d.Kind != q.Kind {
			continue
		}
		if q.Module != "" && d.Kind == "preset" && d.Module != q.Module {
			continue
		}
		for _, it := range d.Items {
			if q.Module != "" && d.Kind != "preset" && !namesModule(it.netLibraryItem, q.Module) {
				continue
			}
			if !q.Newer.IsZero() && !it.Made.After(q.Newer) {
				continue
			}
			if q.Tag != "" && !hasTag(it.tags, q.Tag) {
				continue
			}
			if len(words) > 0 && !wordsMatch(it.netLibraryItem, words) {
				continue
			}
			out = append(out, it)
		}
	}
	// the newest first: a query without words is "what is there lately"
	sort.Slice(out, func(i, j int) bool { return out[i].Made.After(out[j].Made) })
	more := len(out) > q.Limit
	if more {
		out = out[:q.Limit]
	}
	items := make([]netLibraryItem, 0, len(out))
	for _, it := range out {
		items = append(items, it.netLibraryItem)
	}
	return items, more
}

// hasTag: tagged so, or more specifically so ("Sounds|Bass" finds a synth bass)
func hasTag(tags []string, want string) bool {
	for _, t := range tags {
		if t == want || strings.HasPrefix(t, want+"|") {
			return true
		}
	}
	return false
}

func namesModule(it netLibraryItem, module string) bool {
	for _, m := range it.allModules() {
		if m == module {
			return true
		}
	}
	return false
}

// wordsMatch: every word is somewhere in what the item says of itself
func wordsMatch(it netLibraryItem, words []string) bool {
	hay := strings.ToLower(it.Name + " " + it.Module + " " + it.By + " " + strings.Join(it.Modules, " "))
	for _, w := range words {
		if !strings.Contains(hay, w) {
			return false
		}
	}
	return true
}

// ---- asking -----------------------------------------------------------------

// findAnywhere: a query answered the best way there is just now - pung.live's
// index, which is complete and knows what is offline too, and the members
// themselves where it cannot be reached (site/docs/INDEX.md, "The dependency
// this creates"). Either way what comes back goes into the same place
// (netindex.go), so the page reads one thing.
func (n *network) findAnywhere(ctx context.Context, q netQuery, want browseWant) (where string, found int) {
	if !n.live() {
		return "", 0
	}
	// (pung.live's index holds no collections: they are asked of the members)
	if n.reg != nil && n.reg.up() && q.Kind != kindCollection {
		iq := netIndexQuery{Kind: q.Kind, Module: q.Module, Tag: q.Tag, Maker: want.Maker,
			Q: q.Q, Stars: want.Stars, Newer: q.Newer, Factory: q.Factory, Certified: want.Certified, Limit: indexMaxRows}
		if a, err := n.reg.ask(ctx, iq); err == nil {
			return "index", len(a.Objects)
		}
	}
	_, _, got := n.findNetwork(ctx, q)
	return "peers", got
}

// findNetwork: a query put to the members that can answer it. What comes
// back goes into the index of things seen; the browser reads from there, so
// a slow member never holds up a page.
func (n *network) findNetwork(ctx context.Context, q netQuery) (asked, answered, found int) {
	q = q.clean()
	if !n.live() {
		return 0, 0, 0
	}
	// asked lately? (typing a name is many queries; the members are asked
	// for the query that settles)
	k := q.key()
	n.findMu.Lock()
	if n.findAt == nil {
		n.findAt = map[string]time.Time{}
	}
	if at, ok := n.findAt[k]; ok && time.Since(at) < findFresh {
		n.findMu.Unlock()
		return 0, 0, 0
	}
	n.findAt[k] = time.Now()
	if len(n.findAt) > 200 {
		n.findAt = map[string]time.Time{k: time.Now()}
	}
	n.findMu.Unlock()

	who := n.whoCanAnswer(q)
	if len(who) == 0 {
		return 0, 0, 0
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	c, cancel := context.WithTimeout(ctx, findWait)
	defer cancel()
	now := time.Now()
	for _, m := range who {
		wg.Add(1)
		go func(m *netMember) {
			defer wg.Done()
			var out struct {
				Answer netAnswer `json:"answer"`
			}
			if err := n.callJSON(c, m, "POST", netProtocol+"/find", q, &out); err != nil {
				return
			}
			items := make([]netLibraryItem, 0, len(out.Answer.Items))
			for i, f := range out.Answer.Items {
				if i >= findPerMember {
					break
				}
				it, err := cleanFound(f.netLibraryItem)
				if err != nil {
					continue
				}
				if n.excluded(it.Module) {
					continue // (a module whose files are its player's is not on this network in any shape)
				}
				items = append(items, it)
				for j, ss := range f.Says {
					if j >= saysPerItem {
						break
					}
					n.index.take(ss, now) //nolint:errcheck
				}
			}
			if len(items) > 0 {
				n.index.remember(items, m.ID, m.Nick, m.Account, now)
			}
			mu.Lock()
			answered++
			found += len(items)
			mu.Unlock()
		}(m)
	}
	asked = len(who)
	wg.Wait()
	n.index.save()
	return asked, answered, found
}

// whoCanAnswer: the members worth asking, those asked longest ago first, so
// that asking again reaches further into the network each time.
func (n *network) whoCanAnswer(q netQuery) []*netMember {
	digests := n.index.digests()
	var out []*netMember
	for _, m := range n.askable() {
		if !sharesAt(m.Version) {
			continue // (a Pung before netMinShare offers its whole library: it is asked for nothing)
		}
		d := digests[m.ID]
		if d == nil {
			// a member that has not said a digest yet: a seeder is asked
			// anyway (it is the one that always has something) - but not for
			// a collection: a Pung from before them reads the kind as "any"
			// and answers its whole library
			if !m.Seeder || q.Kind == kindCollection {
				continue
			}
		} else if !d.canAnswer(q.Kind, q.Module) && !(q.Factory && d.Factory > 0) {
			continue
		}
		out = append(out, m)
	}
	n.findMu.Lock()
	if n.askedAt == nil {
		n.askedAt = map[string]time.Time{}
	}
	sort.Slice(out, func(i, j int) bool {
		return n.askedAt[out[i].ID].Before(n.askedAt[out[j].ID])
	})
	if len(out) > findMembers {
		out = out[:findMembers]
	}
	now := time.Now()
	for _, m := range out {
		n.askedAt[m.ID] = now
	}
	n.findMu.Unlock()
	return out
}

// cleanFound: an item as a stranger sent it, read as this Pung will show it
// and nothing more. Never a path, never a file name, never a number this
// Pung has not checked.
func cleanFound(it netLibraryItem) (netLibraryItem, error) {
	if it.Kind == kindFactory {
		return factoryClean(it) // a reference, not a file (netfactory.go)
	}
	if !validSHA(it.ID) || (it.Kind != "stack" && it.Kind != "preset" && it.Kind != kindCollection) {
		return it, errors.New("that is not an item")
	}
	if it.Size <= 0 || it.Size > netItemMax {
		return it, errors.New("that is not a size")
	}
	out := netLibraryItem{ID: strings.ToLower(it.ID), Kind: it.Kind, Size: it.Size,
		Name: cleanNick(it.Name), By: cleanNick(it.By), Module: cleanModuleID(it.Module), Made: it.Made,
		Tags: cleanTags(it.Tags)} // (Live's own tags or nothing: sndtags.go)
	if it.Kind == kindCollection && it.Count > 0 && it.Count <= maxCollItems {
		out.Count = it.Count
	}
	if out.Name == "" {
		out.Name = out.ID[:8]
	}
	if out.Made.After(time.Now().Add(24 * time.Hour)) {
		out.Made = time.Time{}
	}
	for _, m := range it.Modules {
		if m = cleanModuleID(m); m != "" && len(out.Modules) < 16 {
			out.Modules = append(out.Modules, m)
		}
	}
	if out.Kind == "preset" && out.Module == "" {
		return out, errors.New("a preset says what instrument it is for")
	}
	if out.Kind == kindCollection && (out.Count == 0 || len(out.Modules) == 0) {
		return out, errors.New("a collection says how many presets it holds, and for what")
	}
	return out, nil
}

// ---- what the browser shows -------------------------------------------------

// browseWant: what the player is looking at. Everything here is this
// deployment's own doing: the network is never told any of it.
type browseWant struct {
	Kind    string // stack | preset | collection | module | ""
	Module  string // only what is for this instrument
	Tag     string // only what is tagged so (sndtags.go)
	Maker   string // only what this maker made
	Factory bool   // show the FACTORY presets members have heard, too (netfactory.go)
	// Certified: only what pung.live has looked at and signed (netcert.go).
	// The finder has this ON by default, everywhere, and says in a line what
	// it is keeping out.
	Certified bool
	Q         string
	Plays     bool    // only what every instrument of it is installed here
	Stars     float64 // at least this many
	Days      int     // made within so many days
	Sort      string  // rank | new | name | offers
	Offset    int
	Limit     int
}

type browseFacet struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
	Here  bool   `json:"here,omitempty"` // the instrument is installed here
}

type browseResult struct {
	Objects []netObject `json:"objects"`
	Total   int         `json:"total"`
	// Rest: how many pass every other filter and are NOT certified - what
	// the default filter is keeping out when it is on, and how much of what
	// is shown nobody has looked at when it is off. The finder owes its
	// reader this number either way (network.js, certLine).
	Rest    int                    `json:"rest"`
	Kinds   map[string]int         `json:"kinds"`
	Modules []browseFacet          `json:"modules"`
	Makers  []browseFacet          `json:"makers"`
	Tags    []browseFacet          `json:"tags"`
	More    bool                   `json:"more"`
	Index   map[string]any         `json:"index"`
	Reach   map[string]any         `json:"reach,omitempty"`
	Shares  netShares              `json:"shares"`
	Extra   map[string]interface{} `json:"-"`
}

// browse: the finder's answer, worked out here from three things - the
// things this deployment has been shown (netindex.go), the modules of the
// signed pack (complete here: a module needs no asking), and its own
// library. Nothing is fetched by this call; the network is asked beside it.
func (n *network) browse(w browseWant) browseResult {
	ix := n.index
	all := ix.seen()
	have := map[string]bool{}
	for i := range all {
		have[all[i].Kind+"/"+all[i].ID] = true
	}
	// things that were rated but never answered to this deployment: they
	// are in the network, and the player may as well see them
	for k, o := range ix.ratedNames() {
		if !have[k] {
			all = append(all, o)
			have[k] = true
		}
	}
	// this deployment's own library: here, and offered
	me := n.nick()
	if me == "" && len(n.id.Fingerprint) >= 8 {
		me = n.id.Fingerprint[:8]
	}
	for _, kind := range []string{"stack", "preset", kindCollection} {
		for _, it := range n.library().items(kind) {
			k := kind + "/" + it.ID
			if have[k] {
				for i := range all {
					if all[i].Kind == kind && all[i].ID == it.ID {
						all[i].Here = true
					}
				}
				continue
			}
			by := me
			if it.held { // (held for its maker: theirs, not this player's)
				by = it.By
			}
			all = append(all, netObject{ID: it.ID, Kind: kind, Name: it.Name, Module: it.Module,
				Modules: it.Modules, Size: it.Size, By: by, Here: true, Made: it.Made, Count: it.Count})
			have[k] = true
		}
	}
	// and what was taken from the network earlier: the file it became is
	// here, though it is neither the object's bytes nor in the offer
	if taken := n.takenIDs(); len(taken) > 0 {
		for i := range all {
			if taken[all[i].Kind+"/"+all[i].ID] {
				all[i].Here = true
			}
		}
	}
	// a collection taken here is here while it stands among the player's,
	// renamed or not, and says how many of its presets are still out: the
	// next press brings them (nettake.go)
	for i := range all {
		if all[i].Kind != kindCollection {
			continue
		}
		if col, ok := n.takenCollection(all[i].ID); ok {
			all[i].Here = true
			if raw, _ := n.keptCollectionDoc(all[i].ID); raw != nil {
				all[i].Missing = n.collectionMissing(all[i].ID)
			} else if all[i].Count > len(col.Items) {
				// taken by a Pung that kept no copy of its document: what it
				// says it holds, against what came (Bank 3: 125 and 102)
				all[i].Missing = all[i].Count - len(col.Items)
			}
		}
	}
	// what came from the network and waits for a press is here in all but name
	for _, it := range n.incomingItems() {
		k := it.Kind + "/" + it.ID
		if !have[k] {
			all = append(all, netObject{ID: it.ID, Kind: it.Kind, Name: it.Name, Module: it.Module,
				Modules: it.Modules, Size: it.Size, By: it.By, Made: it.Made})
			have[k] = true
		}
	}
	// the instruments of the pack, which every member can install
	installed := map[string]bool{}
	names := map[string]string{}
	inPack := map[string]bool{}
	if n.h != nil && n.h.mods != nil {
		for id := range n.h.mods.installed() {
			installed[id] = true
		}
		for _, e := range n.h.mods.catalogEntries() {
			inPack[e.ID] = true // the pack is pung.live's own signed work: certified by construction
			names[e.ID] = e.Name
			if e.Name == "" {
				names[e.ID] = e.ID
			}
			if w.Kind != "" && w.Kind != "module" {
				continue
			}
			k := "module/" + e.ID
			if have[k] {
				continue
			}
			all = append(all, netObject{ID: e.ID, Kind: "module", Name: names[e.ID], Module: e.ID,
				Size: e.Size, By: e.madeBy(), Credits: e.credited().Credits, Here: installed[e.ID]})
			have[k] = true
		}
	}
	// what the players said
	account := n.account()
	words := strings.Fields(strings.ToLower(strings.TrimSpace(w.Q)))
	var since time.Time
	if w.Days > 0 {
		since = time.Now().AddDate(0, 0, -w.Days)
	}
	kinds := map[string]int{"module": 0, "preset": 0, "stack": 0, kindCollection: 0, kindFactory: 0}
	rest := 0
	modCount := map[string]int{}
	makeCount := map[string]int{}
	tagCount := map[string]int{}
	out := make([]netObject, 0, len(all))
	for i := range all {
		o := all[i]
		o.Stars, o.Ratings, o.Mine, o.Flags = ix.saysOf(o.Kind+"/"+o.ID, account)
		// certified: pung.live signed this one, or - for an instrument - it is
		// in the pack pung.live builds and signs, which is the same word kept
		// by other means (netcert.go)
		if c := n.certified(o.Kind, o.ID, inPack); c != nil {
			o.Certified = true
			o.CertifiedAt = c.At
		}
		if o.Name == "" {
			o.Name = o.ID
			if len(o.ID) > 8 && o.Kind != "module" {
				o.Name = o.ID[:8]
			}
		}
		// what it is, in Live's words: its maker's tags and what this Pung
		// works out from its name and its instrument (sndtags.go)
		o.Why = deriveSoundTags(o.Name, o.Module, o.Maker)
		o.Tags = tagList(o.Why)
		o.Rank = rank(o)
		// what is counted for the facets is what passes every filter but
		// that facet's own, so a count never promises an empty list
		pass := func(skip string) bool {
			if n.down(o.Kind, o.ID) != nil {
				return false // (pung.live took it down: in nobody's list, whoever still says they have it)
			}
			if skip != "kind" && w.Kind != "" && o.Kind != w.Kind {
				return false
			}
			if o.Kind == kindFactory && !w.Factory && w.Kind != kindFactory {
				return false // a module's own presets are shown when asked for
			}
			if skip != "module" && w.Module != "" && !objectFor(o, w.Module) {
				return false
			}
			if skip != "tag" && w.Tag != "" && !hasTag(o.Tags, w.Tag) {
				return false
			}
			if skip != "maker" && w.Maker != "" && o.By != w.Maker && !creditedTo(o.Credits, w.Maker) {
				return false
			}
			if w.Plays && !playsHere(o, installed) {
				return false
			}
			if skip != "cert" && w.Certified && !o.Certified {
				return false
			}
			if w.Stars > 0 && (o.Ratings == 0 || o.Stars < w.Stars) {
				return false
			}
			if !since.IsZero() && o.Made.Before(since) {
				return false
			}
			if len(words) > 0 && !objectWords(o, names, words) {
				return false
			}
			return true
		}
		if !o.Certified && pass("cert") {
			rest++ // it answers everything but the certified filter
		}
		if pass("") {
			kinds[o.Kind]++
			for _, m := range o.allModules() {
				modCount[m]++
			}
			for _, name := range o.makers() {
				makeCount[name]++
			}
			for _, t := range o.Tags {
				tagCount[t]++
			}
			out = append(out, o)
		} else {
			if pass("kind") {
				kinds[o.Kind]++ // (so the switch between presets and collections counts the other)
			}
			if pass("module") {
				for _, m := range o.allModules() {
					modCount[m]++
				}
			}
			if pass("tag") {
				for _, t := range o.Tags {
					tagCount[t]++
				}
			}
			if pass("maker") {
				for _, name := range o.makers() {
					makeCount[name]++
				}
			}
		}
	}
	switch w.Sort {
	case "new":
		sort.SliceStable(out, func(i, j int) bool { return out[i].Made.After(out[j].Made) })
	case "name":
		sort.SliceStable(out, func(i, j int) bool {
			return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
		})
	case "offers":
		sort.SliceStable(out, func(i, j int) bool { return out[i].Offers > out[j].Offers })
	default:
		// Top. Where nothing has been rated every rank is the same, and a
		// list in alphabetical order makes "top" mean "begins with a digit":
		// so the newest comes first under a tie, and the name decides last.
		sort.SliceStable(out, func(i, j int) bool {
			a, b := out[i], out[j]
			if a.Rank != b.Rank {
				return a.Rank > b.Rank
			}
			if (a.Ratings > 0) != (b.Ratings > 0) {
				return a.Ratings > 0
			}
			if !a.Made.Equal(b.Made) {
				return a.Made.After(b.Made)
			}
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		})
	}
	res := browseResult{Total: len(out), Rest: rest, Kinds: kinds, Shares: n.shares(), Index: n.indexStatus()}
	res.Modules = facets(modCount, func(id string) (string, bool) {
		nm := names[id]
		if nm == "" {
			nm = id
		}
		return nm, installed[id]
	}, 60)
	res.Makers = facets(makeCount, func(id string) (string, bool) { return id, false }, 24)
	res.Tags = facets(tagCount, func(id string) (string, bool) {
		if i := strings.LastIndexByte(id, '|'); i > 0 {
			return id[i+1:], false
		}
		return id, false
	}, 40)
	if w.Limit <= 0 || w.Limit > 500 {
		w.Limit = 200
	}
	if w.Offset < 0 {
		w.Offset = 0
	}
	if w.Offset < len(out) {
		end := min(len(out), w.Offset+w.Limit)
		res.Objects = out[w.Offset:end]
		res.More = end < len(out)
	} else {
		res.Objects = []netObject{}
	}
	return res
}

// objectFor: the object is for that instrument
func objectFor(o netObject, module string) bool {
	if o.Kind == "module" {
		return o.ID == module
	}
	for _, m := range o.allModules() {
		if m == module {
			return true
		}
	}
	return false
}

func (o netObject) allModules() []string {
	if len(o.Modules) > 0 {
		return o.Modules
	}
	if o.Module != "" {
		return []string{o.Module}
	}
	return nil
}

// playsHere: every instrument this object needs is installed on this
// deployment. The one filter that does the most for a player: a sound for
// an instrument you have not got is a sound you cannot hear.
func playsHere(o netObject, installed map[string]bool) bool {
	if o.Kind == "module" {
		return true
	}
	mods := o.allModules()
	if len(mods) == 0 {
		return false
	}
	for _, m := range mods {
		if !installed[m] {
			return false
		}
	}
	return true
}

func objectWords(o netObject, names map[string]string, words []string) bool {
	hay := strings.ToLower(o.Name + " " + o.By + " " + strings.Join(o.makers(), " ") + " " + o.Module + " " + strings.Join(o.Modules, " "))
	for _, m := range o.allModules() {
		if nm := names[m]; nm != "" {
			hay += " " + strings.ToLower(nm)
		}
	}
	for _, w := range words {
		if !strings.Contains(hay, w) {
			return false
		}
	}
	return true
}

// facets: the counts, the largest first, named
func facets(count map[string]int, name func(string) (string, bool), max int) []browseFacet {
	out := make([]browseFacet, 0, len(count))
	for id, n := range count {
		nm, here := name(id)
		out = append(out, browseFacet{ID: id, Name: nm, Count: n, Here: here})
	}
	sort.Slice(out, func(i, j int) bool {
		// what is installed here first (its sounds can be heard), then by how
		// much there is of it
		if out[i].Here != out[j].Here {
			return out[i].Here
		}
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	if len(out) > max {
		out = out[:max]
	}
	return out
}

// certified: pung.live's word about one object, or nil. An instrument of the
// signed pack counts as certified without a certification of its own: the
// pack IS pung.live's signed word about those, and saying it twice would
// only mean the two could disagree.
func (n *network) certified(kind, id string, inPack map[string]bool) *netCert {
	if c := n.certs.of(kind + "/" + id); c != nil {
		return c
	}
	if kind == "module" && inPack[id] {
		return &netCert{V: 1, Kind: kind, Object: id, Why: "in the pack"}
	}
	return nil
}

// traceFind: what a query found, and of the things this deployment has seen that its words name, why each was left out.
// Only while a file "find-trace" stands in Pung's data folder (a test puts it there, as "param-trace" for controls):
// a finder asks at every pause in typing, so it is never logged otherwise. Found the iPad's stacks that its finder
// would not show (2026-12-21).
func (n *network) traceFind(w browseWant, res browseResult) {
	if n.h == nil || !exists(filepath.Join(n.h.dataDir, "find-trace")) {
		return
	}
	log.Printf("find: kind=%q q=%q plays=%v cert=%v -> total %d rest %d", w.Kind, w.Q, w.Plays, w.Certified, res.Total, res.Rest)
	words := strings.Fields(strings.ToLower(strings.TrimSpace(w.Q)))
	installed := map[string]bool{}
	if n.h.mods != nil {
		for id := range n.h.mods.installed() {
			installed[id] = true
		}
	}
	for _, o := range n.index.seen() {
		if len(words) == 0 || !objectWords(o, nil, words) {
			continue
		}
		log.Printf("find:   seen %s/%s %q modules=%v kind-ok=%v plays=%v down=%v", o.Kind, o.ID[:min(8, len(o.ID))], o.Name,
			o.allModules(), w.Kind == "" || o.Kind == w.Kind, playsHere(o, installed), n.down(o.Kind, o.ID) != nil)
	}
}
