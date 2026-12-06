package main

// netregistry.go: pung.live's index of the network, as a deployment speaks
// to it (the design is the site's: site/docs/INDEX.md).
//
// The browser of 30 November was federated: no catalogue, each deployment
// asked the members whose digest said they could answer (netfind.go). It
// scales, and it works with pung.live down. But it cannot show a thing
// whose only holder is offline, and a player cannot want what they cannot
// see. So the owner asked for a registry that is an index, and this is the
// half that lives here.
//
//	the index is central      pung.live holds a row for every object and
//	                          every holder, and answers a query completely
//	the bytes stay peer       nothing of a preset, a stack or a module ever
//	                          passes pung.live: it says what exists and who
//	                          has it, and the deployments do the rest
//	the peers are the fallback
//	                          index unreachable, members still answer each
//	                          other (netfind.go), so the network does not
//	                          stop when a home connection does
//
// What it costs, and what the owner agreed to knowingly (2026-11-30):
// **pung.live learns what each member offers.** Only what a player chose to
// share, and the page says so. The account service still learns nothing of
// the kind: it is a different service with a different store, so that
// promise is structural (site/docs/INDEX.md, "Kept apart").
//
// Three calls and no more, so that what is behind them can change forever
// without touching a deployment: announce, query, holders.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// netIndexAddress: where the index answers: index.pung.live, or a staging copy
// (PUNG_INDEX_URL). Until 0.8.1 the default was the account service's host,
// which has no index routes and answered 403, so no 0.8.0 deployment's
// library ever reached the index (found 2026-12-01, the owner: "I shared a
// couple of presets but I don't see them on pung.live"); the account service
// forwards the index's calls since that night, so a 0.8.0 Pung works too.
var netIndexAddress = "https://index.pung.live"

// netIndexName: how what the index answered is told apart from what a member
// answered, among an object's holders. Never a maker's name (netindex.go, remember).
const netIndexName = "pung.live"

func init() {
	if v := os.Getenv("PUNG_INDEX_URL"); v != "" {
		netIndexAddress = strings.TrimSuffix(v, "/")
	}
}

func indexAddress() string {
	if netIndexAddress != "" {
		return netIndexAddress
	}
	return netDirAddress
}

// (a staging test that names only PUNG_ACCOUNT_URL and no index wants the
// index at the account's host, as before: netWorld in the tests sets both)

var (
	indexWait    = 8 * time.Second // one call to the index
	indexAnnEver = 6 * time.Hour   // the whole library announced again, even unchanged
	indexQuiet   = 2 * time.Minute // the index is left alone this long after it failed
	indexMaxRows = 500             // objects one answer carries
	indexMaxAnn  = 2000            // records one announcement carries
	indexBodyMax = int64(8 << 20)  //
	errNoIndex   = errors.New("the index did not answer")
)

// netIndexRecord: one thing this deployment offers, at the lowest
// granularity the owner asked for - the object itself, by its checksum.
type netIndexRecord struct {
	ID      string    `json:"id"`
	Kind    string    `json:"kind"` // preset | stack | factory
	Same    string    `json:"same,omitempty"`
	Name    string    `json:"name"`
	Module  string    `json:"module,omitempty"`
	Modules []string  `json:"modules,omitempty"`
	Bank    string    `json:"bank,omitempty"` // the maker's bank; their account where they named none
	Tags    []string  `json:"tags,omitempty"`
	Size    int64     `json:"size,omitempty"`
	Made    time.Time `json:"made,omitempty"`
}

type netIndexAnnounce struct {
	V       int              `json:"v"`
	Member  string           `json:"member"`
	Root    string           `json:"root"`            // the library's root: unchanged means nothing to do
	Whole   bool             `json:"whole"`           // this is everything it offers, not a delta
	Shares  netShares        `json:"shares"`          //
	Records []netIndexRecord `json:"records"`         //
	Gone    []string         `json:"gone,omitempty"`  // ids it no longer offers
	At      time.Time        `json:"at"`              //
	Port    int              `json:"port,omitempty"`  // where it can be called, if it listens
	Addrs   []string         `json:"addrs,omitempty"` //
}

// netIndexQuery: what the Global half asks. It carries nothing about the
// asker but what they are looking for.
type netIndexQuery struct {
	Kind    string    `json:"kind,omitempty"`
	Module  string    `json:"module,omitempty"`
	Tag     string    `json:"tag,omitempty"`
	Maker   string    `json:"maker,omitempty"`
	Q       string    `json:"q,omitempty"`
	Stars   float64   `json:"stars,omitempty"`
	Newer   time.Time `json:"newer,omitempty"`
	Factory bool      `json:"factory,omitempty"`
	Offset  int       `json:"offset,omitempty"`
	Limit   int       `json:"limit,omitempty"`
}

type netIndexObject struct {
	netIndexRecord
	Holders int      `json:"holders"`
	Online  int      `json:"online"`
	Stars   float64  `json:"stars,omitempty"`
	Ratings int      `json:"ratings,omitempty"`
	Flags   int      `json:"flags,omitempty"`
	By      string   `json:"by,omitempty"`
	Also    []string `json:"also,omitempty"` // the same sound under other names
}

type netIndexAnswer struct {
	OK      bool             `json:"ok"`
	Error   string           `json:"error,omitempty"`
	Objects []netIndexObject `json:"objects"`
	Total   int              `json:"total"`
	Kinds   map[string]int   `json:"kinds,omitempty"`
	Modules []browseFacet    `json:"modules,omitempty"`
	Tags    []browseFacet    `json:"tags,omitempty"`
	Makers  []browseFacet    `json:"makers,omitempty"`
}

type netIndexHolders struct {
	OK      bool         `json:"ok"`
	Error   string       `json:"error,omitempty"`
	Members []netMember  `json:"members,omitempty"` // each with the grant pung.live signed for it
	Online  int          `json:"online"`
	Grant   *signedGrant `json:"grant,omitempty"`
}

// netRegistry: this deployment's side of the index
type netRegistry struct {
	n    *network
	http *http.Client

	mu     sync.Mutex
	quiet  time.Time // it failed: left alone until then
	root   string    // the library root last announced
	said   time.Time
	lastNo string
}

func newNetRegistry(n *network) *netRegistry {
	return &netRegistry{n: n, http: &http.Client{Timeout: indexWait}}
}

// up: the index is worth asking just now
func (r *netRegistry) up() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return time.Now().After(r.quiet)
}

func (r *netRegistry) failed(err error) {
	r.mu.Lock()
	r.quiet, r.lastNo = time.Now().Add(indexQuiet), err.Error()
	r.mu.Unlock()
}

func (r *netRegistry) worked() {
	r.mu.Lock()
	r.quiet, r.lastNo = time.Time{}, ""
	r.mu.Unlock()
}

// why: what the index last said, for the page
func (r *netRegistry) why() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.lastNo
}

// call: one of the three, signed so that a Push can speak for itself with
// no browser (the same proof the directory takes: netdir.go)
func (r *netRegistry) call(ctx context.Context, path string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	cert, sig, err := r.n.dir.sign(body)
	if err != nil {
		return err
	}
	// the membership travels with every call: the index checks pung.live's
	// signature on it, that the certificate is the member it names, and
	// that the signature over the body is that certificate's (auth.go in
	// the index). Without it a deployment could speak for another.
	sg, g := r.n.heldGrant()
	if g == nil {
		return errors.New("this deployment is not a member")
	}
	wrapped, err := json.Marshal(map[string]any{"body": json.RawMessage(body),
		"cert": cert, "sig": sig, "grant": sg})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", indexAddress()+path, bytes.NewReader(wrapped))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Pung/"+buildVersion)
	res, err := r.http.Do(req)
	if err != nil {
		r.failed(err)
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, indexBodyMax))
	if err != nil {
		r.failed(err)
		return err
	}
	if res.StatusCode != 200 {
		e := fmt.Errorf("the index answered %d", res.StatusCode)
		r.failed(e)
		return e
	}
	if json.Unmarshal(raw, out) != nil {
		e := errors.New("the index answered something this Pung cannot read")
		r.failed(e)
		return e
	}
	r.worked()
	return nil
}

// ---- announce ---------------------------------------------------------------

// announceLibrary: what this deployment offers, at item level. Sent when
// the library's root has moved, and now and then anyway so that an index
// which lost everything fills again by itself (it is a cache, not a system
// of record: site/docs/INDEX.md).
func (r *netRegistry) announceLibrary(ctx context.Context, force bool) error {
	n := r.n
	if !n.live() || !r.up() {
		return errNoIndex
	}
	ix := n.library()
	r.mu.Lock()
	same := ix.Root == r.root && time.Since(r.said) < indexAnnEver
	r.mu.Unlock()
	if same && !force {
		return nil
	}
	acct := n.account()
	ann := netIndexAnnounce{V: 1, Member: n.id.Fingerprint, Root: ix.Root, Whole: true,
		Shares: n.shares(), At: time.Now().UTC()}
	// collections too (collnet.go): the index keeps them from the site's 0b1fa87 on, so
	// pung.live can certify one or take it down; an index before that leaves the kind
	// out, record by record. Finding them stays the members' (netfind.go): the index
	// keeps no count of a collection's presets.
	for _, kind := range []string{"preset", "stack", kindCollection} {
		for _, it := range ix.items(kind) {
			if len(ann.Records) >= indexMaxAnn {
				break
			}
			ann.Records = append(ann.Records, recordOf(it.netLibraryItem, acct, n.nick()))
		}
	}
	// the factory presets it can name, where its player said yes
	for _, it := range n.factoryOffer() {
		if len(ann.Records) >= indexMaxAnn {
			break
		}
		ann.Records = append(ann.Records, recordOf(it, acct, n.nick()))
	}
	n.mu.Lock()
	ann.Port, ann.Addrs = n.port, localAddrsFor(n.port)
	n.mu.Unlock()
	var out struct {
		OK    bool   `json:"ok"`
		Error string `json:"error,omitempty"`
	}
	if err := r.call(ctx, "/v1/index/announce", ann, &out); err != nil {
		return err
	}
	if !out.OK {
		return errors.New(out.Error)
	}
	r.mu.Lock()
	r.root, r.said = ix.Root, time.Now()
	r.mu.Unlock()
	return nil
}

// recordOf: an offered item as the index keeps it. A bank it was given no
// name for is its maker's account, so that every preset has the three
// levels the owner asked for: module / bank / preset.
func recordOf(it netLibraryItem, account, nick string) netIndexRecord {
	bank := it.Bank
	if bank == "" {
		bank = account
	}
	return netIndexRecord{ID: it.ID, Kind: it.Kind, Name: it.Name, Module: it.Module,
		Modules: it.Modules, Bank: bank, Tags: it.Tags, Size: it.Size, Made: it.Made}
}

// ---- query ------------------------------------------------------------------

// ask: the index, for the Global half. What comes back goes into the same
// place a member's answer goes (netindex.go), so the page reads one thing.
func (r *netRegistry) ask(ctx context.Context, q netIndexQuery) (*netIndexAnswer, error) {
	if !r.n.live() || !r.up() {
		return nil, errNoIndex
	}
	if q.Limit <= 0 || q.Limit > indexMaxRows {
		q.Limit = indexMaxRows
	}
	var out netIndexAnswer
	if err := r.call(ctx, "/v1/index/query", q, &out); err != nil {
		return nil, err
	}
	if !out.OK {
		return nil, errors.New(out.Error)
	}
	now := time.Now()
	items := make([]netLibraryItem, 0, len(out.Objects))
	for _, o := range out.Objects {
		it, err := cleanFound(netLibraryItem{ID: o.ID, Kind: o.Kind, Name: o.Name, Module: o.Module,
			Modules: o.Modules, Size: o.Size, Made: o.Made, By: o.By, Tags: o.Tags})
		if err != nil {
			continue
		}
		if r.n.excluded(it.Module) {
			continue // (a module whose files are its player's is on this network in no shape)
		}
		items = append(items, it)
	}
	if len(items) > 0 {
		r.n.index.remember(items, netIndexName, "", netIndexName, now)
		r.n.index.save()
	}
	return &out, nil
}

// holders: the members that hold an object, online first, each with the
// grant that says it is a member. This is how a thing whose holders this
// deployment has never met is fetched at all.
func (r *netRegistry) holders(ctx context.Context, kind, id string) ([]*netMember, error) {
	if !r.n.live() || !r.up() {
		return nil, errNoIndex
	}
	var out netIndexHolders
	if err := r.call(ctx, "/v1/index/holders", map[string]any{"kind": kind, "id": id}, &out); err != nil {
		return nil, err
	}
	if !out.OK {
		return nil, errors.New(out.Error)
	}
	// a member the index names is taken as a member only because the GRANT
	// it carries holds, never because the index said so
	return r.n.learnable(out.Members), nil
}

// learnable: the members of a list whose grant holds, taken into the
// roster. The index is a rendezvous; it is never an authority.
func (n *network) learnable(list []netMember) []*netMember {
	n.learn(list)
	var out []*netMember
	for _, m := range list {
		if got := n.memberByID(m.ID); got != nil {
			out = append(out, got)
		}
	}
	return out
}
