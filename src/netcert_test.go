package main

// netcert_test.go: CERTIFIED - pung.live's signed word about one thing in the
// network (netcert.go), the finder's default filter.
//
// The rules these hold:
//
//	ONLY PUNG.LIVE CERTIFIES          no member, no number of members, no
//	                                  local file, no signature of another
//	                                  kind
//	A CERTIFICATION TRAVELS           it is passed on by members, so the mark
//	                                  and the filter mean the same offline
//	THE FILTER SAYS WHAT IT HIDES     the count it keeps out is exact

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// certify: pung.live signing one object, as its registry does
func certify(t *testing.T, key ed25519.PrivateKey, kind, id string, at time.Time) signedCert {
	t.Helper()
	raw, err := json.Marshal(netCert{V: 1, Kind: kind, Object: id, At: at.UTC(), Why: "looked at"})
	if err != nil {
		t.Fatal(err)
	}
	return signedCert{Cert: base64.StdEncoding.EncodeToString(raw),
		Sig: base64.StdEncoding.EncodeToString(ed25519.Sign(key, append([]byte(certContext), raw...)))}
}

// A certification is pung.live's signature over an object's identity, read
// under a context of its own. Everything else is refused - and the list of
// "everything else" is the point of this test.
func TestOnlyPungLiveCertifies(t *testing.T) {
	netWorld(t)
	now := time.Now()
	good := certify(t, peerWorldKey, "preset", strings.Repeat("a", 64), now)
	if c, err := readCert(good, now); err != nil || c.Kind != "preset" || c.Object != strings.Repeat("a", 64) {
		t.Fatalf("pung.live's own certification: %v %+v", err, c)
	}

	// a stranger's key, however well formed
	_, other, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := readCert(certify(t, other, "preset", "x", now), now); err != errCertSig {
		t.Errorf("somebody else's key: %v", err)
	}

	// pung.live's key, but a signature made for another purpose. A grant and
	// a certification must never be readable as each other.
	raw, _ := json.Marshal(netCert{V: 1, Kind: "preset", Object: "y", At: now})
	for _, ctx := range []string{grantContext, netGrantContext, "", "pung-cert-v2\n"} {
		sc := signedCert{Cert: base64.StdEncoding.EncodeToString(raw),
			Sig: base64.StdEncoding.EncodeToString(ed25519.Sign(peerWorldKey, append([]byte(ctx), raw...)))}
		if _, err := readCert(sc, now); err != errCertSig {
			t.Errorf("a signature under %q was taken for a certification: %v", ctx, err)
		}
	}

	// the bytes changed after signing
	bent := good
	var c netCert
	b, _ := base64.StdEncoding.DecodeString(good.Cert)
	json.Unmarshal(b, &c) //nolint:errcheck
	c.Object = strings.Repeat("b", 64)
	b2, _ := json.Marshal(c)
	bent.Cert = base64.StdEncoding.EncodeToString(b2)
	if _, err := readCert(bent, now); err != errCertSig {
		t.Errorf("an object swapped under the signature: %v", err)
	}

	// and the shapes that are no certification at all
	for _, c := range []struct {
		what string
		cert netCert
	}{
		{"no version", netCert{Kind: "preset", Object: "a"}},
		{"a version from the future", netCert{V: 2, Kind: "preset", Object: "a"}},
		{"no kind", netCert{V: 1, Object: "a"}},
		{"a kind that is not a thing", netCert{V: 1, Kind: "firmware", Object: "a"}},
		{"no object", netCert{V: 1, Kind: "preset"}},
		{"an object far too long", netCert{V: 1, Kind: "preset", Object: strings.Repeat("a", 200)}},
		{"made two days from now", netCert{V: 1, Kind: "preset", Object: "a", At: now.Add(72 * time.Hour)}},
	} {
		raw, _ := json.Marshal(c.cert)
		sc := signedCert{Cert: base64.StdEncoding.EncodeToString(raw),
			Sig: base64.StdEncoding.EncodeToString(ed25519.Sign(peerWorldKey, append([]byte(certContext), raw...)))}
		if _, err := readCert(sc, now); err == nil {
			t.Errorf("%s was read as a certification", c.what)
		}
	}
	// nothing, rubbish, and something far too large
	for _, c := range []struct {
		what string
		sc   signedCert
	}{
		{"nothing at all", signedCert{}},
		{"not base64", signedCert{Cert: "!!!", Sig: "!!!"}},
		{"a signature of the wrong size", signedCert{Cert: good.Cert, Sig: base64.StdEncoding.EncodeToString([]byte("short"))}},
		{"bytes beyond any certification", signedCert{Cert: base64.StdEncoding.EncodeToString([]byte(strings.Repeat("x", 5<<10))), Sig: good.Sig}},
		{"a certification that is not JSON", signedCert{Cert: base64.StdEncoding.EncodeToString([]byte("nonsense")),
			Sig: base64.StdEncoding.EncodeToString(ed25519.Sign(peerWorldKey, append([]byte(certContext), []byte("nonsense")...)))}},
	} {
		if _, err := readCert(c.sc, now); err == nil {
			t.Errorf("%s was read as a certification", c.what)
		}
	}
	// what a page may draw: no control characters come through
	raw, _ = json.Marshal(netCert{V: 1, Kind: "preset", Object: "a", Why: "a\u0000b\nc" + strings.Repeat("z", 200)})
	sc := signedCert{Cert: base64.StdEncoding.EncodeToString(raw),
		Sig: base64.StdEncoding.EncodeToString(ed25519.Sign(peerWorldKey, append([]byte(certContext), raw...)))}
	got, err := readCert(sc, now)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(got.Why, "\x00\n") || len(got.Why) > 60 {
		t.Errorf("what it says of itself: %q", got.Why)
	}
}

// The store: the newest word wins, it is bounded, it survives a restart, and
// a file somebody edited by hand is not a certification.
func TestTheCertStoreKeepsThemSanely(t *testing.T) {
	netWorld(t)
	dir := t.TempDir()
	c := newCertStore(dir)
	if c.count() != 0 || c.has("preset/a") {
		t.Fatal("it begins with something")
	}
	now := time.Now()
	if !c.learn(certify(t, peerWorldKey, "preset", "a", now.Add(-time.Hour))) {
		t.Fatal("it did not learn one")
	}
	if !c.has("preset/a") || c.count() != 1 {
		t.Fatal("it did not keep it")
	}
	c.save()
	was := c.version()
	// the same one again changes nothing
	if c.learn(certify(t, peerWorldKey, "preset", "a", now.Add(-2*time.Hour))) {
		t.Error("an older word replaced a newer one")
	}
	if c.version() != was {
		t.Error("nothing changed, but something was counted as a change")
	}
	// a newer one does
	if !c.learn(certify(t, peerWorldKey, "preset", "a", now)) {
		t.Error("a newer word was not taken")
	}
	if got := c.of("preset/a"); got == nil || got.At.Before(now.Add(-time.Minute)) {
		t.Errorf("which word is kept: %+v", got)
	}
	// one that is no certification is not kept, and is not an error either
	if c.learn(signedCert{Cert: "nope", Sig: "nope"}) || c.count() != 1 {
		t.Error("rubbish was kept")
	}
	// a restart
	c.save()
	again := newCertStore(dir)
	if !again.has("preset/a") || again.count() != 1 {
		t.Fatal("it did not survive a restart")
	}
	// a file somebody wrote by hand: every certification is checked again at
	// a start, so this is read as nothing
	os.WriteFile(filepath.Join(dir, "certs.json"), //nolint:errcheck
		[]byte(`{"certs":[{"cert":"`+base64.StdEncoding.EncodeToString([]byte(`{"v":1,"kind":"preset","object":"mine"}`))+`","sig":"AAAA"}]}`), 0o600)
	if newCertStore(dir).has("preset/mine") {
		t.Fatal("a hand-written file certified something")
	}
}

func TestTheCertStoreIsBounded(t *testing.T) {
	netWorld(t)
	c := newCertStore(t.TempDir())
	now := time.Now()
	for i := 0; i < certsKept+50; i++ {
		c.learn(certify(t, peerWorldKey, "preset", fmt.Sprintf("p%06d", i), now)) //nolint:errcheck
	}
	// and it is written once, not twenty thousand times: a batch of them
	// took a minute and a half when learn() wrote the file itself
	start := time.Now()
	c.save()
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("writing %d of them took %v", c.count(), took)
	}
	if c.count() > certsKept {
		t.Fatalf("it keeps %d, the bound is %d", c.count(), certsKept)
	}
	if n := len(c.all(10)); n != 10 {
		t.Errorf("it handed on %d of the 10 asked for", n)
	}
	if n := len(c.all(0)); n != c.count() {
		t.Errorf("all of them: %d, it holds %d", n, c.count())
	}
}

// ---- the filter the player meets first --------------------------------------

// The finder's default: only what pung.live has certified, with an exact
// count of what that keeps out. Both halves matter - a default filter that
// hides things silently is a filter that lies.
func TestTheCertifiedFilterAndWhatItHides(t *testing.T) {
	netWorld(t)
	d := newDep(t, "A", true)
	joinNetwork(t, d, "Alex", netShares{Presets: true, Stacks: true})
	n := d.h.netw
	// three presets of this player's, and one instrument in the signed pack
	givePreset(t, d, "free", "Fat Brass")
	givePreset(t, d, "free", "Thin Brass")
	givePreset(t, d, "free", "Glass Pad")
	givePack(t, d, "2026-11-30T00:00:00Z", catalogEntry{ID: "free", Name: "Free", Size: 10})

	all := n.browse(browseWant{Kind: "preset", Limit: 100})
	if all.Total != 3 {
		t.Fatalf("three presets, it found %d", all.Total)
	}
	if all.Rest != 3 {
		t.Fatalf("none is certified, so three are what the filter would hide: %d", all.Rest)
	}
	for _, o := range all.Objects {
		if o.Certified {
			t.Fatalf("%q is certified and nobody certified it", o.Name)
		}
	}
	// with the filter on, nothing - and the count says how much is behind it
	none := n.browse(browseWant{Kind: "preset", Certified: true, Limit: 100})
	if none.Total != 0 || none.Rest != 3 {
		t.Fatalf("certified only: %d shown, %d behind it", none.Total, none.Rest)
	}

	// pung.live certifies one of them
	var fat string
	for _, o := range all.Objects {
		if o.Name == "Fat Brass" {
			fat = o.ID
		}
	}
	if fat == "" {
		t.Fatal("Fat Brass was not found")
	}
	if !n.certs.learn(certify(t, peerWorldKey, "preset", fat, time.Now())) {
		t.Fatal("the certification was not taken")
	}
	one := n.browse(browseWant{Kind: "preset", Certified: true, Limit: 100})
	if one.Total != 1 || one.Objects[0].Name != "Fat Brass" {
		t.Fatalf("certified only: %d shown %v", one.Total, certNames(one.Objects))
	}
	if one.Rest != 2 {
		t.Fatalf("two are left behind the filter, it says %d", one.Rest)
	}
	if one.Objects[0].CertifiedAt.IsZero() {
		t.Error("it does not say when it was certified")
	}
	// and with the filter off the mark is still on that one
	off := n.browse(browseWant{Kind: "preset", Limit: 100})
	marked := 0
	for _, o := range off.Objects {
		if o.Certified {
			marked++
		}
	}
	if off.Total != 3 || marked != 1 || off.Rest != 2 {
		t.Fatalf("filter off: %d shown, %d marked, %d uncertified", off.Total, marked, off.Rest)
	}

	// AN INSTRUMENT OF THE SIGNED PACK IS CERTIFIED BY CONSTRUCTION: the pack
	// is pung.live's own signed work, and saying it twice would only mean the
	// two could disagree.
	mods := n.browse(browseWant{Kind: "module", Certified: true, Limit: 100})
	found := false
	for _, o := range mods.Objects {
		if o.ID == "free" {
			found = true
			if !o.Certified {
				t.Error("an instrument of the pack is not certified")
			}
		}
	}
	if !found {
		t.Error("the pack's instrument is not in the certified list")
	}

	// the count is of what passes EVERY OTHER filter: a question that matches
	// nothing must not report a long tail that has nothing to do with it
	q := n.browse(browseWant{Kind: "preset", Certified: true, Q: "glass", Limit: 100})
	if q.Total != 0 || q.Rest != 1 {
		t.Fatalf("certified only, looking for \"glass\": %d shown, %d behind (want 0 and 1)", q.Total, q.Rest)
	}
	// and one that matches the certified one reports nothing behind it
	q2 := n.browse(browseWant{Kind: "preset", Certified: true, Q: "fat", Limit: 100})
	if q2.Total != 1 || q2.Rest != 0 {
		t.Fatalf("looking for \"fat\": %d shown, %d behind (want 1 and 0)", q2.Total, q2.Rest)
	}
}

// A certification travels: a member passes it on, and the mark and the
// filter then mean the same on a deployment that never reached pung.live.
// What a member CANNOT do is make one.
func TestACertificationTravelsAndCannotBeForged(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	b := newDep(t, "B", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true})
	joinNetwork(t, b, "Bo", netShares{Presets: true})
	meet(t, a, b)
	meet(t, b, a)
	givePreset(t, b, "free", "Fat Brass")

	// B hears from pung.live that its preset is certified
	var id string
	for _, o := range b.h.netw.browse(browseWant{Kind: "preset", Limit: 50}).Objects {
		if o.Name == "Fat Brass" {
			id = o.ID
		}
	}
	if id == "" {
		t.Fatal("B has no preset")
	}
	sc := certify(t, peerWorldKey, "preset", id, time.Now())
	if !b.h.netw.certs.learn(sc) {
		t.Fatal("B did not take the certification")
	}
	b.h.netw.certs.save()

	// A asks B for what it has heard, as the gossip does
	if n := len(b.h.netw.certs.all(50)); n != 1 {
		t.Fatalf("B hands on %d certifications", n)
	}
	for _, s := range b.h.netw.certs.all(50) {
		a.h.netw.certs.learn(s) //nolint:errcheck
	}
	if !a.h.netw.certs.has("preset/" + id) {
		t.Fatal("it did not travel to A")
	}

	// A FORGED one does not travel: B signs with its own key, which is a
	// perfectly good key for everything except this
	bogus, err := json.Marshal(netCert{V: 1, Kind: "preset", Object: "whatever-B-likes", At: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	_, mine, _ := ed25519.GenerateKey(nil)
	forged := signedCert{Cert: base64.StdEncoding.EncodeToString(bogus),
		Sig: base64.StdEncoding.EncodeToString(ed25519.Sign(mine, append([]byte(certContext), bogus...)))}
	if a.h.netw.certs.learn(forged) || a.h.netw.certs.has("preset/whatever-B-likes") {
		t.Fatal("a member certified something of its own")
	}
}

// certNames: what a list of objects is called, for a message that says what
// went wrong rather than how many
func certNames(list []netObject) []string {
	out := make([]string, 0, len(list))
	for _, o := range list {
		out = append(out, o.Name)
	}
	return out
}

// A certification made at pung.live's desk goes to the index alone. A
// deployment learns it from the index's answer, signature and all, and the
// finder's "certified by pung.live" shows it; a query with that filter asks
// the index for the certified ones. Found on the owner's Push, 2026-12-07: 468
// presets certified on pung.live, and the filter on his Push showed none.
func TestADeskCertificationReachesTheFinder(t *testing.T) {
	netWorld(t)
	id := strings.Repeat("ab", 32)
	var asked netIndexQuery
	var mu sync.Mutex
	idx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var call struct {
			Body json.RawMessage `json:"body"`
		}
		json.NewDecoder(r.Body).Decode(&call) //nolint:errcheck
		if r.URL.Path != "/v1/index/query" {
			w.Write([]byte(`{"ok":true}`)) //nolint:errcheck
			return
		}
		mu.Lock()
		json.Unmarshal(call.Body, &asked) //nolint:errcheck
		mu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "total": 1, //nolint:errcheck
			"objects": []map[string]any{{"id": id, "kind": "preset", "name": "Glass Bells", "module": "free", "size": 900, "certified": true}},
			"certs":   []signedCert{certify(t, peerWorldKey, "preset", id, time.Now())}})
	}))
	t.Cleanup(idx.Close)
	netIndexAddress = idx.URL // (set and left: a deployment's loops read it while they wind down, as network_test.go says)

	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true})
	want := browseWant{Kind: "preset", Certified: true, Limit: 50}
	if got := a.h.netw.browse(want); got.Total != 0 {
		t.Fatalf("certified before anything was asked: %d", got.Total)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if where, _ := a.h.netw.findAnywhere(ctx, netQuery{Kind: "preset"}, want); where != "index" {
		t.Fatalf("the query went to %q, not the index", where)
	}
	mu.Lock()
	if !asked.Certified {
		t.Fatalf("the index was not asked for the certified ones: %+v", asked)
	}
	mu.Unlock()
	got := a.h.netw.browse(want)
	if got.Total != 1 || !got.Objects[0].Certified {
		t.Fatalf("the finder's certified filter shows %d (%+v)", got.Total, got.Objects)
	}
}
