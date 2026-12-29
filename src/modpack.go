package main

// modpack.go: where the modules come from. A Pung release carries a module
// pack (catalog/ beside the binary: every module, installed from the Push's
// own disk), and pung.live serves the current pack. Online, Pung takes the
// newer of the two; a module whose package came with Pung is still installed
// from the disk, and only what is new since this release is downloaded.
// Offline, or with pung.live down, Pung goes on with the pack it carries.
//
// A served pack is code for the Push from the internet, so it is taken only
// when signed with Pung's pack key (scripts/packsign; the private half is
// the owner's and is in no repository): a pack that is not, a changed one or
// an older one leaves Pung with what it has. A package is checked against
// the pack's checksum before it is unpacked, as before.
//
// A module may ask for a newer Pung (min_pung): an older Pung offers the
// version its own pack has, or none.

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// packURL: the pack pung.live serves for this kind of machine (place_*.go; a
// var for the tests)
var packURL = packAddress

// PUNG_PACK_URL: another address for the pack (a staging copy before a
// launch). It must be signed with the same key: the address is no secret.
func init() {
	if v := os.Getenv("PUNG_PACK_URL"); v != "" {
		packURL = v
	}
}

// packKey: the public half of Pung's pack key (a var for the tests)
var packKey = mustPackKey("LM3sFLTEKYdrVh9O0auJkXvcaMSYFkI+OEHfE7h2oJk=")

// packKeys: the keys a pack's signature is checked against: Pung's own, and
// a staging key named in the environment (PUNG_PACK_KEY, as PUNG_GRANT_KEY
// names a staging registration). It is how a pack and its way through the
// network are tried before anything is published. Setting it needs the
// power to set this process's environment, which is the power to replace
// the program; Pung's own key is always among them, so a staging key can
// take nothing away.
func packKeys() []ed25519.PublicKey {
	out := []ed25519.PublicKey{packKey}
	for _, k := range strings.Split(os.Getenv("PUNG_PACK_KEY"), ",") {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if raw, err := base64.StdEncoding.DecodeString(k); err == nil && len(raw) == ed25519.PublicKeySize {
			out = append(out, ed25519.PublicKey(raw))
			continue
		}
		if raw, err := hex.DecodeString(k); err == nil && len(raw) == ed25519.PublicKeySize {
			out = append(out, ed25519.PublicKey(raw))
		}
	}
	return out
}

func mustPackKey(b64 string) ed25519.PublicKey {
	b, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || len(b) != ed25519.PublicKeySize {
		panic("modpack: the pack key is not a key")
	}
	return ed25519.PublicKey(b)
}

// verifyPack: doc is signed with Pung's pack key (sig: base64, as packsign writes it)
func verifyPack(doc, sig []byte) error {
	s, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
	if err != nil || len(s) != ed25519.SignatureSize {
		return errors.New("its signature is not one")
	}
	for _, k := range packKeys() {
		if ed25519.Verify(k, doc, s) {
			return nil
		}
	}
	return errors.New("it is not signed with Pung's key")
}

func readURL(ctx context.Context, url string, limit int64) ([]byte, error) {
	body, err := openURL(ctx, url)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	return io.ReadAll(io.LimitReader(body, limit))
}

func parsePack(raw []byte) (*catalogDoc, error) {
	doc, err := parseAnyPack(raw)
	if err != nil {
		return nil, err
	}
	if !platformFits(doc.Platform, packPlatform) {
		return nil, fmt.Errorf("it is the pack for %s: this Pung takes %s", doc.Platform, packPlatform)
	}
	return doc, nil
}

// parseAnyPack: a pack of whatever platform (a seeder keeps every platform's: netseed.go)
func parseAnyPack(raw []byte) (*catalogDoc, error) {
	var doc catalogDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	if doc.CatalogVersion != 1 {
		return nil, fmt.Errorf("catalog version %d: this Pung reads version 1", doc.CatalogVersion)
	}
	return &doc, nil
}

// platformFits: a pack made for `has` holds modules this Pung (`want`) can
// load. A module is a compiled library: a Push's does not load on a Mac. The
// packs from before the Mac's say nothing or name the Push, and are the Push's.
func platformFits(has, want string) bool {
	if has == "" {
		has = "push3-x86_64"
	}
	return has == want
}

// packNewer: a was made after b (their generated_at; one that says nothing is the older)
func packNewer(a, b string) bool {
	ta, ea := time.Parse(time.RFC3339, a)
	tb, eb := time.Parse(time.RFC3339, b)
	if ea != nil {
		return false
	}
	return eb != nil || ta.After(tb)
}

// pungTooOld: the module asks for a newer Pung than this one
func pungTooOld(e catalogEntry) bool {
	return e.MinPung != "" && buildVersion != "dev" && versionLess(buildVersion, e.MinPung)
}

// servedPack: pung.live's pack, checked; raw and its signature are kept for
// a start without the internet.
//
// The signature is asked for first: it changes with the pack and only with it
// (Ed25519 signs the same bytes the same way), so one that is the signature of
// the pack kept here says pung.live serves that pack still, and the pack itself
// (300 KB and more) is not fetched again. That is what lets every deployment in
// the network look every ten minutes by itself (network.round), so a seeder
// holds a new instrument within minutes of its publish (2026-12-02: it held it
// only once somebody opened its page).
func (mm *modMgr) servedPack() (*catalogDoc, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	sig, err := readURL(ctx, packURL+".sig", 1<<10)
	var raw []byte
	kept := false
	if err == nil {
		if craw, csig := mm.keptPack(); craw != nil && bytes.Equal(bytes.TrimSpace(csig), bytes.TrimSpace(sig)) {
			raw, kept = craw, true
		} else {
			raw, err = readURL(ctx, packURL, 8<<20)
		}
	}
	if err == nil {
		err = verifyPack(raw, sig)
	}
	if err != nil {
		// the last one that was read and checked (checked again: the file is on a disk)
		if craw, _, kerr := mm.packHere(); kerr == nil {
			if doc, perr := parsePack(craw); perr == nil {
				doc.BaseURL = strings.TrimSuffix(packURL, "/catalog.json")
				return doc, fmt.Errorf("pung.live: %v (the pack as last read)", err)
			}
		}
		return nil, fmt.Errorf("pung.live: %v", err)
	}
	doc, err := parsePack(raw)
	if err != nil {
		return nil, fmt.Errorf("pung.live: %v", err)
	}
	if doc.BaseURL == "" {
		doc.BaseURL = strings.TrimSuffix(packURL, "/catalog.json")
	}
	if !kept { // (the same bytes are not written again every ten minutes)
		mm.keepPack(raw, sig, "") //nolint:errcheck
	}
	return doc, nil
}

// keptPack: the pack last read and its signature, when they still check
func (mm *modMgr) keptPack() ([]byte, []byte) {
	raw, sig, err := mm.packHere()
	if err != nil {
		return nil, nil
	}
	return raw, sig
}

// The pack is two files, and one is worth nothing without the other: whoever read between the writing of the
// two found a signature that did not fit, and two members handing over the same new pack at once took each
// other's half-written file away (2026-12-28, a test that failed now and then). So they go through these two.

// packHere: the kept pack and its signature, when they check
func (mm *modMgr) packHere() (raw, sig []byte, err error) {
	mm.packFiles.RLock()
	defer mm.packFiles.RUnlock()
	return mm.packHereLocked()
}

func (mm *modMgr) packHereLocked() (raw, sig []byte, err error) {
	if raw, err = os.ReadFile(mm.path("pack.json")); err != nil {
		return nil, nil, err
	}
	if sig, err = os.ReadFile(mm.path("pack.json.sig")); err != nil {
		return nil, nil, err
	}
	if err = verifyPack(raw, sig); err != nil {
		return nil, nil, err
	}
	return raw, sig, nil
}

// keepPack: a pack and its signature put in place. With at (when it was made), only over an older one: kept is
// false when the one here is as new.
func (mm *modMgr) keepPack(raw, sig []byte, at string) (kept bool, err error) {
	mm.packFiles.Lock()
	defer mm.packFiles.Unlock()
	if at != "" {
		if mine, _, err := mm.packHereLocked(); err == nil {
			if doc, err := parsePack(mine); err == nil && !packNewer(at, doc.GeneratedAt) {
				return false, nil
			}
		}
	}
	if err := writeFileAtomic(mm.path("pack.json"), raw); err != nil {
		return false, fmt.Errorf("keeping the pack: %w", err)
	}
	if err := writeFileAtomic(mm.path("pack.json.sig"), sig); err != nil {
		return false, fmt.Errorf("keeping the pack's signature: %w", err)
	}
	return true, nil
}

// catalogPack: the newer of Pung's own pack and pung.live's
func (mm *modMgr) catalogPack(force bool) {
	mm.packMu.Lock()
	defer mm.packMu.Unlock()
	mm.mu.Lock()
	fresh := mm.cat != nil && !mm.catOffline && mm.catSource != "" && time.Since(mm.catFetched) < catalogTTL
	mm.mu.Unlock()
	if fresh && !force {
		return
	}
	// Pung's own
	var own *catalogDoc
	ownErr := ""
	local := map[string]string{} // a package on this Push's disk, by its checksum
	ownByID := map[string]catalogEntry{}
	if u := bundledCatalog(); u != "" {
		p := strings.TrimPrefix(u, "file://")
		raw, err := os.ReadFile(p)
		if err == nil {
			own, err = parsePack(raw)
		}
		if err != nil {
			ownErr = fmt.Sprintf("the pack that came with Pung: %v", err)
		} else {
			if own.BaseURL == "" {
				own.BaseURL = "file://" + filepath.Dir(p)
			}
			for _, e := range own.Modules {
				ownByID[e.ID] = e
				if e.SHA256 != "" {
					local[e.SHA256] = strings.TrimSuffix(own.BaseURL, "/") + "/" + e.Asset
				}
			}
		}
	}
	// pung.live's
	var served *catalogDoc
	servedErr := ""
	if !mm.h.settings.get().OwnPackOnly && packURL != "" { // (none for a Move: it installs no instrument, place_move.go)
		var err error
		if served, err = mm.servedPack(); err != nil {
			servedErr = err.Error()
		}
	}
	doc, source, url := own, "pung", bundledCatalog()
	if served != nil && (own == nil || packNewer(served.GeneratedAt, own.GeneratedAt)) {
		doc, source, url = served, "pung.live", packURL
		// a module that asks for a newer Pung: the version this Pung came with, if it had one
		for i, e := range doc.Modules {
			if o, ok := ownByID[e.ID]; ok && pungTooOld(e) && !pungTooOld(o) {
				doc.Modules[i] = o
			}
		}
	}
	mm.mu.Lock()
	defer mm.mu.Unlock()
	if doc == nil && packURL == "" {
		// a deployment with no pack at all (a Move: Schwung installs its instruments): nothing is missing
		mm.catOffline, mm.catErr = false, ""
		return
	}
	if doc == nil {
		mm.catOffline = true
		mm.catErr = strings.TrimSpace(ownErr + " " + servedErr)
		if mm.catErr == "" {
			mm.catErr = "no module pack: Pung's release carries one (catalog/ beside the binary)"
		}
		return
	}
	mm.cat, mm.catURL, mm.catFetched, mm.catOffline, mm.catErr = doc, url, time.Now(), false, ""
	mm.local, mm.catSource, mm.packErr = local, source, servedErr
	raw, _ := json.Marshal(map[string]any{"fetched": mm.catFetched, "url": url, "doc": doc})
	writeFileAtomic(mm.path("catalog-cache.json"), raw)
	go func() {
		mm.syncUI(true)     // (the interfaces this catalog brings: catalogui.go)
		mm.syncParams(true) // (and its parameter tables: paramtable.go)
	}()
}
