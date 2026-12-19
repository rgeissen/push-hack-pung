package main

// netseed.go: a seeder of every platform (docs/SEEDER.md, Part 1; the owner,
// 2026-12-06: "the seeder on pung.live is a super seeder that always seeds all
// available objects on the network").
//
// Until this a seeder held the packages of its OWN platform's pack, as its own
// release and pung.live named them: the DiskStation's seeder, a Push's build,
// seeded nothing to a Mac, a PC or a Move, and it was as current as the last
// Pung somebody put into its container. Now a seeder follows every platform's
// signed pack on pung.live by itself (seedPacks), keeps each one it read for as
// long as SEEDER.md says, holds every package they name, and serves all of them:
// its hello and its directory entry name the platforms it serves (Platforms),
// and a member asks it for a package or a pack of its own platform whatever the
// seeder runs on (netMember.serves).
//
// What makes it safe is what made the one platform safe: a pack is kept only
// when Pung's pack key signed it (verifyPack, the key every player's Pung
// checks), and a package only when its bytes sum to what the signed pack names
// (packStore.take). A seeder can hand on the registry's work and nothing else,
// for any platform. Packs of the past are kept SEED_KEEP_OLD after a newer one
// arrived (a Pung too old for the newest version takes the one its own pack
// names: min_pung), and a ceiling (net_seed_mb) lets the oldest packs go first.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// seedPacks: where pung.live publishes each platform's pack (a var for the
// tests; PUNG_SEED_PACKS="platform=url,..." for a staging copy). A platform
// pung.live serves no pack for (a Move today) is not named.
var seedPacks = map[string]string{
	"push3-x86_64":   "https://pung.live/catalog/catalog.json",
	"macos-arm64":    "https://pung.live/catalog/macos-arm64/catalog.json",
	"windows-x86_64": "https://pung.live/catalog/windows-x86_64/catalog.json",
	"linux-x86_64":   "https://pung.live/catalog/linux-x86_64/catalog.json",
	"linux-aarch64":  "https://pung.live/catalog/linux-aarch64/catalog.json",
}

func init() {
	v := strings.TrimSpace(os.Getenv("PUNG_SEED_PACKS"))
	if v == "" {
		return
	}
	m := map[string]string{}
	for _, part := range strings.Split(v, ",") {
		p, u, ok := strings.Cut(strings.TrimSpace(part), "=")
		if ok && seedPlatformOK(p) && u != "" {
			m[p] = u
		}
	}
	if len(m) > 0 {
		seedPacks = m
	}
}

// seedKeepOld: how long a pack is kept after a newer one of its platform arrived
var seedKeepOld = 30 * 24 * time.Hour

// seedPlatformOK: a platform's name, safe as a folder's
func seedPlatformOK(p string) bool {
	return p != "" && len(p) <= 40 && strings.Trim(p, "abcdefghijklmnopqrstuvwxyz0123456789-_") == ""
}

// parsePackFor: parsePack for a named platform (a seeder reads every platform's)
func parsePackFor(raw []byte, platform string) (*catalogDoc, error) {
	doc, err := parseAnyPack(raw)
	if err != nil {
		return nil, err
	}
	if !platformFits(doc.Platform, platform) {
		return nil, fmt.Errorf("it is the pack for %s, not for %s", orPush(doc.Platform), platform)
	}
	return doc, nil
}

func orPush(p string) string {
	if p == "" {
		return "push3-x86_64"
	}
	return p
}

// seedPack: one pack a seeder keeps, read back from its disk and checked again
type seedPack struct {
	platform string
	file     string    // its path, without .json
	arrived  time.Time // when it came (the file's time)
	raw, sig []byte
	doc      *catalogDoc
	base     string // where its packages are served
	current  bool   // the newest of its platform
}

// seedEntry: a package a kept pack names, and where pung.live serves it
type seedEntry struct {
	e      catalogEntry
	base   string
	earned bool
}

func (n *network) seedDir() string { return filepath.Join(n.h.dataDir, "seed-packs") }

// seedStamp: a pack's file name, from when it was made
func seedStamp(generatedAt string) (string, error) {
	t, err := time.Parse(time.RFC3339, generatedAt)
	if err != nil {
		return "", errors.New("it does not say when it was made")
	}
	return t.UTC().Format("20060102T150405Z"), nil
}

// seedHeld: the packs this seeder keeps, every one checked again (a file on a
// disk is not believed because it is there), the newest of each platform
// marked. Read once and kept until the follower or the pruning changes it.
func (n *network) seedHeld() []seedPack {
	n.seedMu.Lock()
	defer n.seedMu.Unlock()
	if n.seedRead {
		return n.seedCache
	}
	var out []seedPack
	plats, _ := os.ReadDir(n.seedDir())
	for _, p := range plats {
		plat := p.Name()
		if !p.IsDir() || !seedPlatformOK(plat) {
			continue
		}
		files, _ := filepath.Glob(filepath.Join(n.seedDir(), plat, "*.json"))
		for _, f := range files {
			raw, e1 := os.ReadFile(f)
			sig, e2 := os.ReadFile(f + ".sig")
			fi, e3 := os.Stat(f)
			if e1 != nil || e2 != nil || e3 != nil || verifyPack(raw, sig) != nil {
				continue
			}
			doc, err := parsePackFor(raw, plat)
			if err != nil {
				continue
			}
			base := strings.TrimSuffix(doc.BaseURL, "/")
			if base == "" {
				base = strings.TrimSuffix(seedPacks[plat], "/catalog.json")
			}
			out = append(out, seedPack{platform: plat, file: strings.TrimSuffix(f, ".json"), arrived: fi.ModTime(),
				raw: raw, sig: sig, doc: doc, base: base})
		}
	}
	// newest first within a platform; the first of each is its current one
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].platform != out[j].platform {
			return out[i].platform < out[j].platform
		}
		return packNewer(out[i].doc.GeneratedAt, out[j].doc.GeneratedAt)
	})
	for i := range out {
		out[i].current = i == 0 || out[i-1].platform != out[i].platform
	}
	n.seedCache, n.seedRead = out, true
	return out
}

func (n *network) seedForget() {
	n.seedMu.Lock()
	n.seedRead, n.seedCache = false, nil
	n.seedMu.Unlock()
}

// seedCurrent: the newest pack this seeder keeps for a platform
func (n *network) seedCurrent(platform string) *seedPack {
	for _, p := range n.seedHeld() {
		if p.platform == platform && p.current {
			c := p
			return &c
		}
	}
	return nil
}

// seedPlatforms: the platforms this deployment serves packages of. A seeder:
// every platform it holds a pack of, and its own when it has one. Everyone
// else serves its own only, which the hello's Platform says already.
func (n *network) seedPlatforms() []string {
	if !n.seeder() {
		return nil
	}
	have := map[string]bool{}
	for _, p := range n.seedHeld() {
		have[p.platform] = true
	}
	if n.signedPackDoc() != nil {
		have[packPlatform] = true
	}
	out := make([]string, 0, len(have))
	for p := range have {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// seedPacksSaid: which pack it holds of each platform, by generated_at (the
// hello: a member asks for a pack only when it is newer than its own)
func (n *network) seedPacksSaid() map[string]string {
	if !n.seeder() {
		return nil
	}
	out := map[string]string{}
	for _, p := range n.seedHeld() {
		if p.current {
			out[p.platform] = p.doc.GeneratedAt
		}
	}
	if doc := n.signedPackDoc(); doc != nil && packNewer(doc.GeneratedAt, out[packPlatform]) {
		out[packPlatform] = doc.GeneratedAt
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// seedEntries: every package the kept packs name, once each
func (n *network) seedEntries() []seedEntry {
	seen := map[string]bool{}
	var out []seedEntry
	for _, p := range n.seedHeld() {
		earnedBy := map[string]bool{}
		for _, o := range p.doc.Earned {
			if o != "" {
				earnedBy[o] = true
			}
		}
		for _, e := range p.doc.Modules {
			sha := strings.ToLower(e.SHA256)
			if !validSHA(sha) || seen[sha] {
				continue
			}
			seen[sha] = true
			out = append(out, seedEntry{e: e, base: p.base, earned: earnedBy[e.Origin]})
		}
	}
	return out
}

// seedFollow: every platform's pack from pung.live, when it changed. The
// signature is read first (a few bytes); the document only when it differs
// from the one kept, so a seeder looks every round for what costs nothing.
func (n *network) seedFollow(ctx context.Context) {
	plats := make([]string, 0, len(seedPacks))
	for p := range seedPacks {
		plats = append(plats, p)
	}
	sort.Strings(plats)
	for _, plat := range plats {
		if ctx.Err() != nil {
			return
		}
		if err := n.seedFollowOne(ctx, plat, seedPacks[plat]); err != nil {
			n.mu.Lock()
			if n.seedErr == nil {
				n.seedErr = map[string]string{}
			}
			n.seedErr[plat] = err.Error()
			n.mu.Unlock()
			continue
		}
		n.mu.Lock()
		delete(n.seedErr, plat)
		n.mu.Unlock()
	}
}

func (n *network) seedFollowOne(ctx context.Context, plat, url string) error {
	c, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	sig, err := readURL(c, url+".sig", 1<<10)
	if err != nil {
		return err
	}
	cur := n.seedCurrent(plat)
	if cur != nil && bytes.Equal(bytes.TrimSpace(cur.sig), bytes.TrimSpace(sig)) {
		return nil // (the same pack as last time)
	}
	raw, err := readURL(c, url, 8<<20)
	if err != nil {
		return err
	}
	if err := verifyPack(raw, sig); err != nil {
		return fmt.Errorf("the pack for %s: %v", plat, err)
	}
	doc, err := parsePackFor(raw, plat)
	if err != nil {
		return err
	}
	if cur != nil && !packNewer(doc.GeneratedAt, cur.doc.GeneratedAt) {
		return nil // (not newer: an old copy served for a while is no reason to go back)
	}
	stamp, err := seedStamp(doc.GeneratedAt)
	if err != nil {
		return fmt.Errorf("the pack for %s: %v", plat, err)
	}
	dir := filepath.Join(n.seedDir(), plat)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f := filepath.Join(dir, stamp+".json")
	// the signature first, then the document: a pack is read only with both,
	// so one cut off between the two is not taken for a pack
	if err := writeFileAtomic(f+".sig", sig); err != nil {
		return err
	}
	if err := writeFileAtomic(f, raw); err != nil {
		return err
	}
	n.seedForget()
	log.Printf("network: seeding the %s pack of %s (%d instruments)", plat, doc.GeneratedAt, len(doc.Modules))
	n.helloChanged()
	return nil
}

// seedPrune: the packs of the past that have had their time, then, over the
// ceiling, the oldest of the packs that are not current, and last every
// package no kept pack names any more. A seeder that has not read every
// platform's pack yet (pung.live down at its first start) lets no package go:
// what it cannot see named is not therefore unnamed.
func (n *network) seedPrune() {
	held := n.seedHeld()
	now := time.Now()
	drop := map[string]bool{}
	// a pack is kept seedKeepOld after the pack that replaced it arrived
	for i, p := range held {
		if p.current {
			continue
		}
		newer := held[i-1] // (the same platform's: held is newest first within one)
		if now.Sub(newer.arrived) > seedKeepOld {
			drop[p.file] = true
		}
	}
	named := func() map[string]int64 {
		out := map[string]int64{}
		for _, p := range held {
			if drop[p.file] {
				continue
			}
			for _, e := range p.doc.Modules {
				out[strings.ToLower(e.SHA256)] = e.Size
			}
		}
		if n.h.mods != nil {
			for _, e := range n.h.mods.catalogEntries() {
				out[strings.ToLower(e.SHA256)] = e.Size
			}
		}
		return out
	}
	// the ceiling: the packs that are not current go, the oldest first,
	// while what the kept ones name is more than it allows
	if mb := n.h.settings.get().NetSeedMB; mb > 0 {
		limit := int64(mb) << 20
		var old []seedPack
		for _, p := range held {
			if !p.current && !drop[p.file] {
				old = append(old, p)
			}
		}
		sort.Slice(old, func(i, j int) bool { return old[i].arrived.Before(old[j].arrived) })
		for _, p := range old {
			var sum int64
			for _, size := range named() {
				sum += size
			}
			if sum <= limit {
				break
			}
			drop[p.file] = true
		}
	}
	for f := range drop {
		os.Remove(f + ".json")     //nolint:errcheck
		os.Remove(f + ".json.sig") //nolint:errcheck
		log.Printf("network: no longer seeding the pack %s", filepath.Base(f))
	}
	if len(drop) > 0 {
		n.seedForget()
	}
	have := map[string]bool{}
	for _, p := range held {
		if !drop[p.file] {
			have[p.platform] = true
		}
	}
	for plat := range seedPacks {
		if !have[plat] {
			return // (not every platform read yet: nothing is let go)
		}
	}
	keep := named()
	for _, sha := range n.st.held() {
		if _, ok := keep[sha]; !ok {
			n.st.remove(sha)
			log.Printf("network: %s… is in no pack any more: let go", sha[:8])
		}
	}
}

// seedSources: where a package a kept pack names is fetched from. An earned
// package (network.go) is served openly nowhere: it comes from a member or
// is put into the store by hand (scripts/seed-store.py).
func (n *network) seedSources(sha string) (*catalogEntry, []string) {
	for _, s := range n.seedEntries() {
		if !strings.EqualFold(s.e.SHA256, sha) {
			continue
		}
		e := s.e
		if s.earned || e.Asset == "" {
			return &e, nil
		}
		return &e, []string{s.base + "/" + strings.TrimPrefix(e.Asset, "/")}
	}
	return nil, nil
}

// serves: a member hands out packages (and a pack) of that platform. Its own
// platform, or one a seeder names; a member that says nothing is from before
// platforms were said, and is asked as before.
func (m *netMember) serves(platform string) bool {
	if m.Platform == "" || m.Platform == platform {
		return true
	}
	for _, p := range m.Platforms {
		if p == platform {
			return true
		}
	}
	return false
}

// packOf: the pack it holds for that platform, by generated_at ("" when not known)
func (m *netMember) packOf(platform string) string {
	if p, ok := m.Packs[platform]; ok {
		return p
	}
	if m.Platform == "" || m.Platform == platform {
		return m.Pack
	}
	return ""
}

// platform: what this deployment says it runs on. Its build's, except in a
// test that makes a seeder of another platform in one process.
func (n *network) platform() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.saysPlatform != "" {
		return n.saysPlatform
	}
	return packPlatform
}

// orEmpty, orNoPacks: what a hello said, an empty list kept as said (it serves
// none of the others now) and an absent one as not said
func orEmpty(p []string) []string {
	if p == nil {
		return nil
	}
	return append([]string{}, p...)
}

func orNoPacks(p map[string]string) map[string]string {
	if p == nil {
		return nil
	}
	out := make(map[string]string, len(p))
	for k, v := range p {
		out[k] = v
	}
	return out
}
