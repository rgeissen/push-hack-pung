package main

// netdir.go: pung.live's directory - where the members are, and the grant
// that says this deployment is one (docs/OPEN-NETWORK.md).
//
// It is the only part of this tier that is the site's, and it is as small
// as a rendezvous can be: a deployment says where it can be reached and
// what it is looking for, and is told some members that may have it. It is
// never asked to carry a file, and what it says about a member is checked
// against pung.live's signature on that member's grant before a word of it
// is believed - so a directory that lied could introduce nobody.
//
// Proof of who is asking: the deployment sends its certificate and a
// signature over what it sends, made with the key behind that certificate.
// The directory knows the fingerprint from the account the player
// registered it with (peers.go, the first tier's registration), so it can
// answer a deployment with no browser at hand and no cookie: a Push renews
// its own membership while its player sleeps.

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

// netDirAddress: pung.live's account service, which holds the directory.
// A staging copy names its own in Pung's environment, as the pack does.
var netDirAddress = "https://account.pung.live"

func init() {
	if v := strings.TrimSpace(os.Getenv("PUNG_ACCOUNT_URL")); v != "" {
		netDirAddress = strings.TrimSuffix(v, "/")
	}
}

const netProofContext = "pung-net-announce-v1\n"

type netDirectory struct {
	n    *network
	http *http.Client
	// one: one announcement at a time. Two on their way at once (the round's, and the one a player's press
	// waits for) were answered in either order: the answer that came last decided the name this Pung has and
	// the membership it holds, and it could be the OLDER one's - a player who renamed themselves stood on
	// pung.live under the name before for ten minutes, and was told a name had not taken that had (found on
	// the stage, 2026-12-15). In turn, the second says what the first's answer left to say.
	one chan struct{}
}

func newNetDirectory(n *network) *netDirectory {
	return &netDirectory{n: n, http: &http.Client{Timeout: 20 * time.Second}, one: make(chan struct{}, 1)}
}

// netAnnounce: what a deployment tells the directory. Nothing of its player
// is in it: a fingerprint, a nickname they chose, where it listens, what it
// holds and what it is looking for.
type netAnnounce struct {
	V        int       `json:"v"`
	Member   string    `json:"member"` // its certificate's fingerprint
	At       time.Time `json:"at"`     // when this was made (the directory refuses an old one)
	Nick     string    `json:"nick,omitempty"`
	Port     int       `json:"port,omitempty"`
	Addrs    []string  `json:"addrs,omitempty"` // where it can be reached, as it believes
	Seeder   bool      `json:"seeder,omitempty"`
	Shares   netShares `json:"shares"`
	Pack     string    `json:"pack,omitempty"`     // the signed pack it holds, by generated_at
	Store    int       `json:"store,omitempty"`    // packages it can hand on
	Want     []string  `json:"want,omitempty"`     // checksums it is looking for (at most 32)
	Platform string    `json:"platform,omitempty"` // which pack its modules are of (a Push's do not run on a Mac)
	// Platforms: a seeder's, every platform it serves packages of (netseed.go)
	Platforms []string `json:"platforms,omitempty"`
	Version   string   `json:"version,omitempty"`
	// Rename: Nick was just set on this deployment by its player: it is their account's name from now. Without
	// it Nick is only what this deployment has, and the account's name is what the directory tells it back.
	Rename bool `json:"rename,omitempty"`
}

// netAnnounced: what the directory answers
type netAnnounced struct {
	OK      bool         `json:"ok"`
	Error   string       `json:"error,omitempty"`
	Grant   *signedGrant `json:"grant,omitempty"`   // a fresh membership, while the account holds this deployment
	Seen    string       `json:"seen,omitempty"`    // the address the directory saw this deployment at
	Members []netMember  `json:"members,omitempty"` // some members, each with its own grant
	Wait    int          `json:"wait,omitempty"`    // seconds before announcing again
	Joined  bool         `json:"joined"`            // the account says this deployment is in the network
	// Name: the account's name in the network, which is this deployment's (nil: a directory from before names
	// were the account's, which says nothing of it); NameError: why the name this deployment said is not it
	Name      *string `json:"name,omitempty"`
	NameError string  `json:"name_error,omitempty"`
}

// sign: the proof that this is the deployment the fingerprint names. The
// certificate travels with it; the directory checks that its fingerprint is
// the one it claims and that the signature is the key's behind it.
func (d *netDirectory) sign(body []byte) (cert string, sig string, err error) {
	return signProof(netProofContext, d.n.id, body)
}

// verifyNetProof: the other side of sign, for whoever checks it (the
// directory does this; it is here so that one reading says what the other
// must do, and so that a test can check both halves).
func verifyNetProof(certPEM string, body []byte, sig string) (fingerprint string, err error) {
	return verifyProof(netProofContext, certPEM, body, sig)
}

// verifyProof: a certificate's signature over some bytes, under a context
// of its own (the directory's announcement, or a saying: netindex.go). The
// fingerprint it answers is who signed.
func verifyProof(context, certPEM string, body []byte, sig string) (string, error) {
	block, _ := pem.Decode([]byte(certPEM))
	if block == nil || block.Type != "CERTIFICATE" {
		return "", errors.New("that is no certificate")
	}
	c, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return "", errors.New("that certificate cannot be read")
	}
	key, ok := c.PublicKey.(*ecdsa.PublicKey)
	if !ok {
		return "", errors.New("the certificate's key is of another kind")
	}
	raw, err := base64.StdEncoding.DecodeString(sig)
	if err != nil {
		return "", errors.New("that is no signature")
	}
	sum := sha256.Sum256(append([]byte(context), body...))
	if !ecdsa.VerifyASN1(key, sum[:], raw) {
		return "", errors.New("the signature is not the certificate's")
	}
	return fingerprintOf(block.Bytes), nil
}

// announce: where this deployment is and what it wants, to the directory.
// It answers with a fresh grant (while the account holds this deployment
// and its player has the network switched on for it) and with members.
func (d *netDirectory) announce(ctx context.Context, want []string) (*netAnnounced, error) {
	n := d.n
	select {
	case d.one <- struct{}{}:
		defer func() { <-d.one }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	n.mu.Lock()
	port, public := n.port, n.public
	nick, rename := n.self.Nick, n.self.NickSet
	n.mu.Unlock()
	held, _ := n.st.count()
	a := netAnnounce{V: 1, Member: n.id.Fingerprint, At: time.Now().UTC(), Nick: nick, Rename: rename,
		Port: port, Seeder: n.seeder(), Shares: n.shares(), Store: held,
		Platform: n.platform(), Platforms: n.seedPlatforms(), Version: buildVersion}
	if public != "" {
		a.Addrs = append(a.Addrs, public)
	}
	for _, h := range localAddrsFor(port) {
		if len(a.Addrs) >= 6 {
			break
		}
		a.Addrs = append(a.Addrs, h)
	}
	if doc := n.signedPackDoc(); doc != nil {
		a.Pack = doc.GeneratedAt
	}
	if len(want) > 32 {
		want = want[:32]
	}
	a.Want = want

	body, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	cert, sig, err := d.sign(body)
	if err != nil {
		return nil, err
	}
	wrapped, err := json.Marshal(map[string]any{"announce": json.RawMessage(body), "cert": cert, "sig": sig})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", netDirAddress+"/v1/net/announce", bytes.NewReader(wrapped))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Pung/"+buildVersion)
	res, err := d.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var out netAnnounced
	if json.Unmarshal(raw, &out) != nil {
		return nil, fmt.Errorf("the directory answered %d", res.StatusCode)
	}
	if !out.OK {
		if out.Error == "" {
			out.Error = fmt.Sprintf("the directory answered %d", res.StatusCode)
		}
		return &out, errors.New(out.Error)
	}
	// the grant is checked here, against the key built into Pung: the
	// directory's word is not what makes a membership
	if out.Grant != nil {
		if _, err := n.takeGrant(*out.Grant); err != nil {
			log.Printf("network: the directory's grant: %v", err)
		}
	}
	if out.Seen != "" {
		if a, ok := netAddr(out.Seen); ok {
			n.mu.Lock()
			// what the directory saw this time: the home's address changes
			// (a nightly new one on many lines) and the old one stood until
			// a restart (review, 2026-12-01). A router's mapping, where one
			// holds, is the word instead (portmap.go)
			if n.public == "" || n.mapped == "" || strings.HasPrefix(n.mapped, "no:") {
				n.public = a
			}
			n.mu.Unlock()
		}
	}
	took := n.learn(out.Members)
	n.mu.Lock()
	n.lastDir, n.dirErr = time.Now(), ""
	n.dirNick, n.dirSaid = a.Nick, true // (the name it was told: the one sent, not the one held now)
	// THE NAME IS THE ACCOUNT'S, and the directory says which it is. It is taken here, unless the player has
	// set another on this Pung since this announcement left: then that one is theirs to say, with the next.
	renamed := false
	if out.Name != nil && out.Joined && n.self.Nick == a.Nick {
		if got := cleanNick(*out.Name); got != n.self.Nick || n.self.NickSet {
			renamed = got != n.self.Nick
			n.self.Nick, n.self.NickSet = got, false
			n.saveLocked()
		}
		// (why a name did not take stands until the player sets one again: the announcement after the one
		// that was refused says the account's name and is answered without a word, which is no news)
		if out.NameError != "" {
			n.nickErr = out.NameError
		}
		n.dirNick = n.self.Nick
	} else if out.Name == nil && out.Joined && n.self.NickSet && n.self.Nick == a.Nick {
		// (a directory from before names were the account's: it took the name as said, and that is all there
		// is to say to it. The day it knows better, an account with no name takes the one its Pung has.)
		n.self.NickSet = false
		n.saveLocked()
	}
	if !out.Joined {
		// the directory answered, and says this deployment is in no account
		// yet: its page says so in those words (netapi.go, the page)
		n.dirErr = out.Error
		if n.dirErr == "" {
			n.dirErr = "this deployment is not in an account yet: sign in on pung.live and add it"
		}
	}
	n.stats.Announce++
	n.mu.Unlock()
	if renamed {
		n.helloChanged() // (the members hear the name this Pung has now)
	}
	if took > 0 {
		log.Printf("network: the directory named %d member(s)", took)
	}
	return &out, nil
}

// localAddrsFor: this machine's own addresses with the peer port, for a
// member on the same network (two players in one room) and for a test.
// A private address is of no use to the world and is sent all the same: the
// directory hands it only to members the player's own network can reach,
// and a member that cannot reach it loses a connection attempt, not a file.
func localAddrsFor(port int) []string {
	if port <= 0 {
		return nil
	}
	var out []string
	for _, ip := range selfAddrs() { // (peers.go: where this Pung answers)
		if a, ok := netAddr(fmt.Sprintf("%s:%d", ip, port)); ok {
			out = append(out, a)
		}
	}
	return out
}

// ---- where a member is, asked by name ----------------------------------------
//
// The directory names some members to each that announces, and the index
// says who holds a thing by fingerprint alone. A holder this deployment was
// never named is nobody to it: no address, and no grant that says it is a
// member at all. So it asks the directory where those particular members
// are (the site: account/net.go, POST /v1/net/who), and is answered what an
// announcement would have said of them - each with its grant, which is
// checked here as every member's is (learn). Without this a preset whose
// only holder was its maker could not be taken by a Pung that had not met
// that maker by chance (found 2026-12-15, with Get on a maker's page).

const netWhoContext = "pung-net-who-v1\n"

// netWho: the question (the site: netWho, the same bytes)
type netWho struct {
	V      int       `json:"v"`
	Member string    `json:"member"`
	At     time.Time `json:"at"`
	IDs    []string  `json:"ids"`
}

// who: those of ids the directory holds and this deployment may dial, taken
// into the roster where their grant holds. It answers how many were taken.
// A directory that does not hold this deployment itself (it started anew:
// its members are in memory) is announced to, and asked once more; one from
// before this question answers 404, which says nothing.
func (d *netDirectory) who(ctx context.Context, ids []string) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	if len(ids) > 16 {
		ids = ids[:16]
	}
	for try := 0; ; try++ {
		members, joined, err := d.askWho(ctx, ids)
		if err != nil {
			return 0, err
		}
		if joined {
			return d.n.learn(members), nil
		}
		if try > 0 {
			return 0, errors.New("the directory does not hold this deployment")
		}
		d.n.mu.Lock()
		var want []string
		if d.n.lastWant != "" {
			want = strings.Split(d.n.lastWant, ",")
		}
		d.n.mu.Unlock()
		if _, err := d.announce(ctx, want); err != nil {
			return 0, err
		}
	}
}

func (d *netDirectory) askWho(ctx context.Context, ids []string) ([]netMember, bool, error) {
	body, err := json.Marshal(netWho{V: 1, Member: d.n.id.Fingerprint, At: time.Now().UTC(), IDs: ids})
	if err != nil {
		return nil, false, err
	}
	cert, sig, err := signProof(netWhoContext, d.n.id, body)
	if err != nil {
		return nil, false, err
	}
	wrapped, err := json.Marshal(map[string]any{"who": json.RawMessage(body), "cert": cert, "sig": sig})
	if err != nil {
		return nil, false, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", netDirAddress+"/v1/net/who", bytes.NewReader(wrapped))
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Pung/"+buildVersion)
	res, err := d.http.Do(req)
	if err != nil {
		return nil, false, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, false, err
	}
	var out struct {
		OK      bool        `json:"ok"`
		Joined  bool        `json:"joined"`
		Members []netMember `json:"members"`
	}
	if res.StatusCode != 200 || json.Unmarshal(raw, &out) != nil || !out.OK {
		return nil, false, fmt.Errorf("the directory answered %d", res.StatusCode)
	}
	return out.Members, out.Joined, nil
}
