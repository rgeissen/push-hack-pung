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
	"crypto/rand"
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
}

func newNetDirectory(n *network) *netDirectory {
	return &netDirectory{n: n, http: &http.Client{Timeout: 20 * time.Second}}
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
	Version  string    `json:"version,omitempty"`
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
}

// sign: the proof that this is the deployment the fingerprint names. The
// certificate travels with it; the directory checks that its fingerprint is
// the one it claims and that the signature is the key's behind it.
func (d *netDirectory) sign(body []byte) (cert string, sig string, err error) {
	id := d.n.id
	if len(id.cert.Certificate) == 0 {
		return "", "", errors.New("no certificate")
	}
	key, ok := id.cert.PrivateKey.(*ecdsa.PrivateKey)
	if !ok {
		return "", "", errors.New("the identity's key is of another kind")
	}
	sum := sha256.Sum256(append([]byte(netProofContext), body...))
	raw, err := ecdsa.SignASN1(rand.Reader, key, sum[:])
	if err != nil {
		return "", "", err
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: id.cert.Certificate[0]})
	return string(pemBytes), base64.StdEncoding.EncodeToString(raw), nil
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
	n.mu.Lock()
	port, public := n.port, n.public
	n.mu.Unlock()
	held, _ := n.st.count()
	a := netAnnounce{V: 1, Member: n.id.Fingerprint, At: time.Now().UTC(), Nick: n.nick(),
		Port: port, Seeder: n.seeder(), Shares: n.shares(), Store: held,
		Platform: packPlatform, Version: buildVersion}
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
			if n.public == "" {
				n.public = a
			}
			n.mu.Unlock()
		}
	}
	took := n.learn(out.Members)
	n.mu.Lock()
	n.lastDir, n.dirErr = time.Now(), ""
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
