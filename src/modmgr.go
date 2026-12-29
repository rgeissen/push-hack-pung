package main

// modmgr.go: modules from Pung's catalog (scripts/build-catalog.py, published
// on the DiskStation): install, update, remove, and the files a module needs
// that no package carries (its "assets": ROMs, banks).
//
// Where a module lives. Installed modules are Pung's DATA, not part of the
// hack: <data>/modules/<subdir>/<id>, linked into the module tree the chain
// host resolves names in (<hack>/modules/<subdir>/<id>). Reinstalling Pung
// keeps them; a link a deploy replaced is put back at start (linkModules).
//
// What Live sees. A module becomes a device class when Pung starts and Live
// scans plugins when IT starts, so every change waits for "Apply": Pung
// starts again (new classes) and restarts Live (tools: restart-live.sh), which
// recovers the Set. A removed module's class stays known (classes.go,
// retired): Live's recovery replays the Set's history and crashed on a plugin
// class that had gone (2026-11-14).

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const catalogTTL = 10 * time.Minute

// bundledCatalog: the catalog that came with Pung (catalog/ beside the
// binary: catalog.json and its packages, release.sh puts them there), or ""
// for none. It is the default when present: the modules install from the
// Push's own disk, with no download from anywhere.
var bundledCatalog = func() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	p := filepath.Join(filepath.Dir(exe), "catalog", "catalog.json")
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	return "file://" + p
}

// openURL reads a catalog or a package from the web (http, https) or from
// this Push's disk (file://).
func openURL(ctx context.Context, url string) (io.ReadCloser, error) {
	if p, ok := strings.CutPrefix(url, "file://"); ok {
		f, err := os.Open(p)
		if err != nil {
			return nil, err
		}
		return f, nil
	}
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Pung/"+buildVersion)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, fmt.Errorf("answered %s", resp.Status)
	}
	return resp.Body, nil
}

// subdirs Pung can run: a Live device each (tools and overtake modules are Move's).
var installSubdirs = map[string]string{"sound_generator": "sound_generators", "audio_fx": "audio_fx", "midi_fx": "midi_fx"}

type catalogEntry struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Version       string `json:"version"`
	ComponentType string `json:"component_type"`
	Description   string `json:"description"`
	Author        string `json:"author"`
	// Credits: who made it, each in their roles (credits.go); CreditNote: what is said of it beside a name
	Credits    []credit `json:"credits,omitempty"`
	CreditNote string   `json:"credit_note,omitempty"`
	Requires   string   `json:"requires"`
	// Origin: "pung" (a Pung-native module) or "schwung"; from the catalog,
	// else from the installed module (view)
	Origin string `json:"origin,omitempty"`
	// SurfaceApp: a takeover module: the Push Hack app that is its whole
	// surface on Push while the device is open (handover.go)
	SurfaceApp string `json:"surface_app,omitempty"`
	// Manual: the address of its manual (modules.go)
	Manual          string   `json:"manual,omitempty"`
	RequiresModules []string `json:"requires_modules"`
	Asset           string   `json:"asset"`
	Size            int64    `json:"size"`
	SHA256          string   `json:"sha256"`
	License         struct {
		SPDX          string `json:"spdx"`
		Noncommercial bool   `json:"noncommercial"`
		From          string `json:"from"`
	} `json:"license"`
	Source struct {
		Repo        string `json:"repo"`
		Commit      string `json:"commit"`
		Archive     string `json:"archive"`
		ArchiveSize int64  `json:"archive_size"`
	} `json:"source"`
	Assets json.RawMessage `json:"assets,omitempty"`
	// UI: its screen file and its pictures on the Instruments page, by
	// checksum (scripts/catalog-ui.py, catalogui.go)
	UI *catalogUI `json:"interface,omitempty"`
	// Params: its parameter table, by checksum (scripts/catalog-params.py, paramtable.go)
	Params      string   `json:"params,omitempty"`
	Subcategory string   `json:"subcategory,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	Released    string   `json:"released,omitempty"`
	Updated     string   `json:"updated,omitempty"`
	// Rev: Pung's packaging revision of this version (scripts/
	// module-revisions.json; absent: 1). The module's own version says what
	// its author released; this says Pung packed that release again (Surge
	// 2: with the factory patches the first package left out). The same
	// version with a higher revision is an update.
	Rev int `json:"pung_rev,omitempty"`
	// MinPung: the oldest Pung that runs this version of the module; an
	// older Pung does not offer it (modpack.go)
	MinPung string `json:"min_pung,omitempty"`
}

// moduleRev: the packaging revision an installed module came with
// (<module>/PUNG-BUILD/REV, written by the catalog build); 1 if it says none.
func moduleRev(dir string) int {
	raw, err := os.ReadFile(filepath.Join(dir, "PUNG-BUILD", "REV"))
	if err != nil {
		return 1
	}
	if n, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil && n > 0 {
		return n
	}
	return 1
}

// updateFor: the catalog's entry is newer than what is installed: a higher
// version, or the same version packed again by Pung.
func updateFor(installedVersion string, installedRev int, e catalogEntry) bool {
	if versionLess(installedVersion, e.Version) {
		return true
	}
	return !versionLess(e.Version, installedVersion) && installedRev < max(1, e.Rev)
}

type catalogDoc struct {
	CatalogVersion int    `json:"catalog_version"`
	GeneratedAt    string `json:"generated_at"`
	BaseURL        string `json:"base_url"`
	// Platform: what the pack's modules are built for (modpack.go, platformFits)
	Platform string          `json:"platform,omitempty"`
	Modules  []catalogEntry  `json:"modules"`
	Taxonomy json.RawMessage `json:"taxonomy,omitempty"`
	// Registry: the Set contract's registry as this pack carries it (contract.go)
	Registry *registry `json:"registry,omitempty"`
	// Earned: the sources whose modules a player earns by sharing both their
	// stacks and their presets (network.go, "earned by sharing").
	// Empty: every module is open to everyone. It is the registry's word,
	// signed with the pack, so every Pung follows the same rule, offline too,
	// and it is turned on at a publish (scripts/catalog-policy.json "earned")
	// with no release of Pung. The owner, 2026-11-30: off at this time.
	Earned []string `json:"earned,omitempty"`
}

// earned: this module is one the signed pack names as earned by sharing
func (mm *modMgr) earned(e catalogEntry) bool {
	if mm == nil {
		return false
	}
	mm.mu.Lock()
	defer mm.mu.Unlock()
	if mm.cat == nil {
		return false
	}
	for _, o := range mm.cat.Earned {
		if o != "" && o == e.Origin {
			return true
		}
	}
	return false
}

type modJob struct {
	ID      string    `json:"id"`
	Action  string    `json:"action"` // install | update | remove
	State   string    `json:"state"`  // queued downloading verifying unpacking testing done failed
	Done    int64     `json:"done"`
	Total   int64     `json:"total"`
	Err     string    `json:"error,omitempty"`
	Started time.Time `json:"started"`
	Ended   time.Time `json:"ended,omitempty"` // done or failed: when (the board's outcome: taskboard.go)
}

type modMgr struct {
	h *Host
	// params: the instruments' parameter tables read so far (paramtable.go)
	params paramTables
	// out: the instruments that are published (published.go)
	out publishedSet

	mu sync.Mutex
	// packMu: one reading of the pack at a time (catalogPack). Two that overlap - the network's
	// round and a pack a member handed over - would otherwise end in whichever finished last,
	// the older reading included, and that one stood for catalogTTL (2026-12-02).
	packMu     sync.Mutex
	packFiles  sync.RWMutex // the kept pack and its signature are read and written as one (modpack.go)
	ui         uiState      // the interfaces the catalog brings (catalogui.go)
	drawn      drawnState   // the pictures drawn here (screendraw.go)
	cat        *catalogDoc
	catURL     string
	catFetched time.Time // when the copy in cat was fetched
	catOffline bool      // the last fetch failed: cat is the cached copy
	catErr     string
	catSource  string            // "pung" (the pack that came with Pung) | "pung.live"; "" a catalog named in the settings
	packErr    string            // why pung.live's pack was not read, if it was not
	local      map[string]string // packages on this Push's disk, by checksum (modpack.go)
	jobs       map[string]*modJob
	queue      chan string
	pending    []string // changes Live has not seen yet (persisted)
	restarting bool
}

func newModMgr(h *Host) *modMgr {
	// the queue never fills: a module is queued at most once until its job
	// ends (enqueue), and enqueue sends with the lock held, which the worker
	// needs to finish a job: a full queue would stop both ("Update all"
	// queues every module with an update at once)
	mm := &modMgr{h: h, jobs: map[string]*modJob{}, queue: make(chan string, modQueueCap)}
	if raw, err := os.ReadFile(mm.path("catalog-cache.json")); err == nil {
		var c struct {
			Fetched time.Time  `json:"fetched"`
			URL     string     `json:"url"`
			Doc     catalogDoc `json:"doc"`
		}
		if json.Unmarshal(raw, &c) == nil {
			mm.cat, mm.catFetched, mm.catURL, mm.catOffline = &c.Doc, c.Fetched, c.URL, true
		}
	}
	if raw, err := os.ReadFile(mm.path("pending-changes.json")); err == nil {
		json.Unmarshal(raw, &mm.pending) //nolint:errcheck
	}
	go mm.worker()
	return mm
}

// modQueueCap: more than any catalog holds modules (196 in 0.5.0)
const modQueueCap = 4096

func (mm *modMgr) path(p ...string) string {
	return filepath.Join(append([]string{mm.h.dataDir}, p...)...)
}

func (mm *modMgr) managedDir(subdir, id string) string { return mm.path("modules", subdir, id) }
func (mm *modMgr) linkPath(subdir, id string) string {
	return filepath.Join(mm.h.modulesDir, subdir, id)
}

func (mm *modMgr) catalogURL() string {
	if u := mm.h.settings.get().CatalogURL; u != "" {
		return u
	}
	// no catalog on the web by default: one comes with Pung's release, and
	// another is only ever read when a setting names it
	return bundledCatalog()
}

// ---- the catalog ------------------------------------------------------------------

// catalog: the catalog, fetched again when older than catalogTTL (force: now).
// Offline, the last copy, marked so.
func (mm *modMgr) catalog(force bool) {
	if mm.h.settings.get().CatalogURL == "" {
		mm.catalogPack(force) // Pung's own pack and pung.live's (modpack.go)
		return
	}
	url := mm.catalogURL()
	if url == "" {
		mm.mu.Lock()
		mm.catOffline, mm.catErr = true, "no module catalog: Pung's release carries one (catalog/ beside the binary), or name one in the settings"
		mm.mu.Unlock()
		return
	}
	mm.mu.Lock()
	fresh := mm.cat != nil && !mm.catOffline && mm.catURL == url && time.Since(mm.catFetched) < catalogTTL
	mm.mu.Unlock()
	if fresh && !force {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var doc catalogDoc
	body, err := openURL(ctx, url)
	if err != nil {
		err = fmt.Errorf("the catalog: %v", err)
	} else {
		defer body.Close()
		if err = json.NewDecoder(io.LimitReader(body, 8<<20)).Decode(&doc); err == nil && doc.CatalogVersion != 1 {
			err = fmt.Errorf("catalog version %d: this Pung reads version 1", doc.CatalogVersion)
		} else if err == nil && !platformFits(doc.Platform, packPlatform) {
			err = fmt.Errorf("it is the pack for %s: this Pung takes %s", doc.Platform, packPlatform)
		}
	}
	mm.mu.Lock()
	defer mm.mu.Unlock()
	if err != nil {
		mm.catOffline, mm.catErr = true, err.Error()
		return
	}
	if doc.BaseURL == "" {
		doc.BaseURL = strings.TrimSuffix(url, "/catalog.json")
	}
	mm.cat, mm.catURL, mm.catFetched, mm.catOffline, mm.catErr = &doc, url, time.Now(), false, ""
	mm.local, mm.catSource, mm.packErr = nil, "", ""
	raw, _ := json.Marshal(map[string]any{"fetched": mm.catFetched, "url": url, "doc": doc})
	writeFileAtomic(mm.path("catalog-cache.json"), raw)
}

// catalogEntries: the pack as it stands, copied (the network's store asks
// what is still worth keeping: netstore.go)
func (mm *modMgr) catalogEntries() []catalogEntry {
	mm.mu.Lock()
	defer mm.mu.Unlock()
	if mm.cat == nil {
		return nil
	}
	return append([]catalogEntry(nil), mm.cat.Modules...)
}

func (mm *modMgr) entry(id string) (catalogEntry, bool) {
	mm.mu.Lock()
	defer mm.mu.Unlock()
	if mm.cat != nil {
		for _, e := range mm.cat.Modules {
			if e.ID == id {
				return e, true
			}
		}
	}
	return catalogEntry{}, false
}

// ---- what is installed ---------------------------------------------------------

type installed struct {
	ModuleInfo
	Subdir  string
	Managed bool // from the catalog (a link into Pung's data); else built into Pung
}

func (mm *modMgr) installed() map[string]installed {
	out := map[string]installed{}
	for _, m := range scanModules(mm.h.modulesDir) {
		sub := installSubdirs[m.Type]
		managed := isDirLink(mm.linkPath(sub, filepath.Base(m.Dir)))
		out[m.ID] = installed{ModuleInfo: m, Subdir: sub, Managed: managed}
	}
	return out
}

// linkModules puts every installed module's link in place (at start, before
// the classes are built): a deploy may have replaced one with the module
// Pung ships. The newer version stays; the other goes to the trash, its
// assets moved to the one that stays.
func (mm *modMgr) linkModules() {
	mm.finishInterrupted()
	for _, sub := range installSubdirs {
		ents, _ := os.ReadDir(mm.path("modules", sub))
		for _, e := range ents {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			target, link := mm.managedDir(sub, e.Name()), mm.linkPath(sub, e.Name())
			fi, err := os.Lstat(link)
			switch {
			case err != nil:
			case isDirLink(link):
				if cur, _ := os.Readlink(link); sameDir(cur, target) {
					continue
				}
				os.Remove(link)
			case fi.IsDir():
				if versionLess(moduleVersion(target), moduleVersion(link)) {
					log.Printf("modules: %s: Pung's own %s is newer than the installed %s; it stays", e.Name(), moduleVersion(link), moduleVersion(target))
					continue
				}
				moveAssets(link, target)
				if err := mm.toTrash(link); err != nil {
					log.Printf("modules: %s: %v", e.Name(), err)
					continue
				}
			}
			os.MkdirAll(filepath.Dir(link), 0o755) //nolint:errcheck
			if err := makeDirLink(target, link); err != nil {
				log.Printf("modules: link %s: %v", e.Name(), err)
			}
		}
	}
}

// The names a module's earlier copy has while the new one is tested (install): beside it in Pung's data, and Pung's
// own copy in its module folder. No module is ever called so.
const (
	asidePrevious = ".previous"
	asideBundled  = ".bundled"
)

func setAside(name string) bool {
	return strings.HasSuffix(name, asidePrevious) || strings.HasSuffix(name, asideBundled)
}

// finishInterrupted: an update that Pung did not live to finish (a power cut, a restart while the new copy was being
// tested) leaves the earlier copy set aside. Until 0.20.1 the next start linked it as a module of its own: the update
// was offered again, the earlier copy was taken for the installed one, and that second update threw away the copy that
// held the player's files by then (an emulator's firmware, banks they added). Found 2026-12-23 by ending a Pung five
// seconds into "Update all". Where the new copy is in place it stays (the start probes it like every other module) and
// has whatever is still with the earlier one; where it is not, the earlier one comes back.
func (mm *modMgr) finishInterrupted() {
	for _, sub := range installSubdirs {
		for _, at := range []struct{ dir, aside string }{
			{mm.path("modules", sub), asidePrevious},
			{filepath.Join(mm.h.modulesDir, sub), asideBundled},
		} {
			ents, _ := os.ReadDir(at.dir)
			for _, e := range ents {
				id, ok := strings.CutSuffix(e.Name(), at.aside)
				if !ok || id == "" {
					continue
				}
				old, now := filepath.Join(at.dir, e.Name()), filepath.Join(at.dir, id)
				os.Remove(mm.linkPath(sub, id+asidePrevious)) // (the link an earlier Pung made of it; never a folder with files)
				var err error
				if exists(filepath.Join(now, "module.json")) {
					moveAssets(old, now)
					err = mm.toTrash(old)
				} else {
					os.RemoveAll(now) // (a link to a copy that is not there, an empty folder)
					err = os.Rename(old, now)
				}
				log.Printf("modules: %s: an update was interrupted; %s stays (%v)", id, moduleVersion(now), errWord(err))
			}
		}
	}
}

func errWord(err error) string {
	if err != nil {
		return err.Error()
	}
	return "in order"
}

func moduleVersion(dir string) string {
	raw, _ := os.ReadFile(filepath.Join(dir, "module.json"))
	var m struct {
		Version string `json:"version"`
	}
	json.Unmarshal(raw, &m) //nolint:errcheck
	return m.Version
}

// versionLess: a < b, by numeric parts (1.10 > 1.9); a part that is not a
// number compares as text.
func versionLess(a, b string) bool {
	pa, pb := strings.FieldsFunc(a, func(r rune) bool { return r == '.' || r == '-' }), strings.FieldsFunc(b, func(r rune) bool { return r == '.' || r == '-' })
	for i := 0; i < len(pa) || i < len(pb); i++ {
		if i >= len(pa) {
			return true
		}
		if i >= len(pb) {
			return false
		}
		x, ex := strconv.Atoi(pa[i])
		y, ey := strconv.Atoi(pb[i])
		if ex == nil && ey == nil {
			if x != y {
				return x < y
			}
			continue
		}
		if pa[i] != pb[i] {
			return pa[i] < pb[i]
		}
	}
	return false
}

// ---- assets: the files a module needs that no package carries ----------------------

type assetFile struct {
	Filename string `json:"filename"`
	Label    string `json:"label"`
	Size     int64  `json:"size"`
	// MinSize: a file whose size varies (OsTIrus: a firmware installer of
	// about 8 MB, version to version) is there when a file of the asset's
	// extensions of at least this size is, under any name
	MinSize  int64  `json:"min_size,omitempty"`
	CRC32    string `json:"crc32"`
	Required bool   `json:"required"`
}

type assetSpec struct {
	Path        string      `json:"path"`
	Label       string      `json:"label"`
	Extensions  []string    `json:"extensions"`
	Description string      `json:"description"`
	Hint        string      `json:"hint"`
	Optional    bool        `json:"optional"`
	Files       []assetFile `json:"files"`
	// EnsureDirs: the subfolders of a folder declared as "." (the module's
	// own) that hold its player's files (NAM's models and cabs)
	EnsureDirs []string `json:"ensure_dirs"`
	// Also: folders of another program on a computer whose files belong to
	// this one: read in place, and the player's other deployments get them
	// here (peerplaces.go)
	Also []alsoSpec `json:"also,omitempty"`
}

func assetSpecs(dir string) []assetSpec {
	p := filepath.Join(dir, "module.json")
	fi, err := os.Stat(p)
	if err != nil {
		return nil
	}
	// remembered until module.json changes (the sync asks for every module's, every minute: modules.go)
	key := assetKey{p, fi.ModTime().UnixNano(), fi.Size()}
	assetMemoMu.Lock()
	if specs, ok := assetMemo[key]; ok {
		assetMemoMu.Unlock()
		return specs
	}
	assetMemoMu.Unlock()
	raw, _ := os.ReadFile(p)
	var m struct {
		Assets json.RawMessage `json:"assets"`
	}
	var specs []assetSpec
	if json.Unmarshal(raw, &m) == nil && len(m.Assets) > 0 {
		specs = assetSpecsOf(m.Assets)
	}
	assetMemoMu.Lock()
	if len(assetMemo) > 4096 {
		assetMemo = map[assetKey][]assetSpec{}
	}
	assetMemo[key] = specs
	assetMemoMu.Unlock()
	return specs
}

type assetKey struct {
	path      string
	mod, size int64
}

var (
	assetMemoMu sync.Mutex
	assetMemo   = map[assetKey][]assetSpec{}
)

// assetSpecsOf: the specs as module.json (or the pack's entry) writes them:
// a list, or one
func assetSpecsOf(assets json.RawMessage) []assetSpec {
	if len(assets) == 0 {
		return nil
	}
	var list []assetSpec
	if json.Unmarshal(assets, &list) == nil {
		return list
	}
	var one assetSpec
	if json.Unmarshal(assets, &one) == nil && one.Path != "" {
		return []assetSpec{one}
	}
	return nil
}

// moveAssets: a module's asset folders from one copy to another (an update,
// a reinstall), where the other has none of its own.
func moveAssets(from, to string) {
	specs := assetSpecs(to)
	if len(specs) == 0 {
		specs = assetSpecs(from)
	}
	for _, a := range specs {
		src, dst := filepath.Join(from, a.Path), filepath.Join(to, a.Path)
		if !exists(src) {
			continue
		}
		if ents, _ := os.ReadDir(dst); len(ents) > 0 {
			// the package ships some (factory banks): the user's join them
			ents, _ := os.ReadDir(src)
			for _, e := range ents {
				if !exists(filepath.Join(dst, e.Name())) {
					os.Rename(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())) //nolint:errcheck
				}
			}
			continue
		}
		os.RemoveAll(dst)
		os.MkdirAll(filepath.Dir(dst), 0o755) //nolint:errcheck
		if err := os.Rename(src, dst); err != nil {
			log.Printf("modules: assets %s: %v", a.Path, err)
		}
	}
	keepOwnFolders(from, to)
}

// keepOwnFolders: the folders of one copy of a module that the other copy does not have, where that other is a
// module's copy itself (an update, a reinstall, a failed install put back). An instrument keeps things of its own
// in its folder that no declaration names: Vivace files the sounds its presets and stacks bring under carried/,
// and a device's state names them there. An update moved the declared folders alone and threw the old copy away,
// so every device on such a sound came back on another one after the update's restart (found 2026-12-14, in the
// code: it had been so since Vivace 0.1.3). A folder the new package brings itself is the package's: left as it
// comes. Files at the top are the package's too, and a file the new one no longer has goes with the old copy.
// Not into a place that is no module's copy (what a removed module leaves waiting: kept-assets).
func keepOwnFolders(from, to string) {
	if !exists(filepath.Join(to, "module.json")) {
		return
	}
	ents, err := os.ReadDir(from)
	if err != nil {
		return
	}
	for _, e := range ents {
		if !e.IsDir() || exists(filepath.Join(to, e.Name())) {
			continue
		}
		if err := os.Rename(filepath.Join(from, e.Name()), filepath.Join(to, e.Name())); err != nil {
			log.Printf("modules: %s's own folder %s: %v", filepath.Base(to), e.Name(), err)
		}
	}
}

type assetState struct {
	assetSpec
	Files   []assetFileState `json:"files"`
	Others  []string         `json:"others"` // files in the folder no declaration names
	Missing int              `json:"missing"`
	// Have: every file in the folder, with its size: what this deployment can
	// hand to another of its player's (assetFile below, GET .../assets/{path}/{name})
	Have []assetHave `json:"have"`
}

// assetHave: a file in an asset folder. Declared: the module names it (its
// firmware); the others are what its player put beside it (banks, sounds).
type assetHave struct {
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	Declared bool   `json:"declared"`
}

type assetFileState struct {
	assetFile
	Present bool   `json:"present"`
	OK      bool   `json:"ok"`
	Problem string `json:"problem,omitempty"`
}

func assetStates(dir string) []assetState {
	var out []assetState
	for _, a := range assetSpecs(dir) {
		st := assetState{assetSpec: a}
		named := map[string]bool{}
		for _, f := range a.Files {
			fs := assetFileState{assetFile: f}
			named[f.Filename] = true
			p := filepath.Join(dir, a.Path, f.Filename)
			if fi, err := os.Stat(p); err == nil {
				fs.Present, fs.OK = true, true
				if f.Size > 0 && fi.Size() != f.Size {
					fs.OK, fs.Problem = false, fmt.Sprintf("%d bytes, %d expected", fi.Size(), f.Size)
				} else if f.CRC32 != "" {
					if c, err := fileCRC(p); err == nil && !strings.EqualFold(c, f.CRC32) {
						fs.OK, fs.Problem = false, "its checksum is not the expected one: another version?"
					}
				}
			}
			st.Files = append(st.Files, fs)
		}
		ents, _ := os.ReadDir(filepath.Join(dir, a.Path))
		// A file declared by its size alone (no checksum: the module finds
		// it by what it is, under any name, as Nodal Red finds its
		// firmware) is there when a file of that size is: the page said
		// "missing" beside a firmware that was in the folder and running.
		for i := range st.Files {
			fs := &st.Files[i]
			if fs.Present || (fs.Size <= 0 && fs.MinSize <= 0) || fs.CRC32 != "" {
				continue
			}
			fits := func(name string, size int64) bool {
				if fs.Size > 0 {
					return size == fs.Size
				}
				if size < fs.MinSize {
					return false
				}
				if len(a.Extensions) == 0 {
					return true
				}
				for _, x := range a.Extensions {
					if strings.HasSuffix(name, x) {
						return true
					}
				}
				return false
			}
			for _, e := range ents {
				if fi, err := e.Info(); err == nil && !e.IsDir() && fits(e.Name(), fi.Size()) && !named[e.Name()] && !strings.HasPrefix(e.Name(), ".") {
					fs.Present, fs.OK, fs.Filename = true, true, e.Name()
					named[e.Name()] = true
					break
				}
			}
		}
		for _, fs := range st.Files {
			if fs.Required && !fs.OK {
				st.Missing++
			}
		}
		for _, e := range ents {
			if !named[e.Name()] && !strings.HasPrefix(e.Name(), ".") {
				st.Others = append(st.Others, e.Name())
			}
			if fi, err := e.Info(); err == nil && fi.Mode().IsRegular() && !strings.HasPrefix(e.Name(), ".") {
				st.Have = append(st.Have, assetHave{Name: e.Name(), Size: fi.Size(), Declared: named[e.Name()]})
			}
		}
		out = append(out, st)
	}
	return out
}

func fileCRC(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := crc32.NewIEEE()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%08X", h.Sum32()), nil
}

// addAsset stores an uploaded file in one of a module's asset folders. A
// declared file is recognised by its size and checksum whatever it is called
// (a dump named "First_A_28.mid" is the Virus A firmware) and stored under
// the name the module looks for; one with the right name and the wrong
// checksum is refused, with what it is not.
func (mm *modMgr) addAsset(id, path, name string, body io.Reader) (string, error) {
	return mm.addAssetAs(id, path, name, body, false)
}

// errAssetThere: a file of that name is in the folder, and it is not replaced
var errAssetThere = errors.New("a file of that name is there already")

// addAssetAs: addAsset; keep: a file that is there under the name this one
// would get stays (what arrives from another deployment by itself never
// replaces a file: peersync.go)
func (mm *modMgr) addAssetAs(id, path, name string, body io.Reader, keep bool) (string, error) {
	inst, ok := mm.installed()[id]
	if !ok {
		return "", fmt.Errorf("%s is not installed", id)
	}
	var spec *assetSpec
	for _, a := range assetSpecs(inst.Dir) {
		if a.Path == path {
			a := a
			spec = &a
		}
	}
	if spec == nil {
		return "", fmt.Errorf("%s has no asset folder %q", id, path)
	}
	name = filepath.Base(filepath.Clean("/" + name))
	if name == "/" || name == "." || strings.HasPrefix(name, ".") {
		return "", errors.New("no file name")
	}
	if len(spec.Extensions) > 0 {
		okExt := false
		for _, e := range spec.Extensions {
			if strings.EqualFold(filepath.Ext(name), e) {
				okExt = true
			}
		}
		if !okExt {
			return "", fmt.Errorf("%s takes %s files", spec.Label, strings.Join(spec.Extensions, ", "))
		}
	}
	dir := filepath.Join(inst.Dir, spec.Path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".upload-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	h := crc32.NewIEEE()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(body, 64<<20+1))
	tmp.Close()
	if err != nil {
		return "", err
	}
	if n > 64<<20 {
		return "", errors.New("larger than 64 MB")
	}
	crc := fmt.Sprintf("%08X", h.Sum32())
	target := name
	for _, f := range spec.Files {
		if f.CRC32 != "" && strings.EqualFold(f.CRC32, crc) && (f.Size == 0 || f.Size == n) {
			target = f.Filename // recognised: the name the module looks for
			break
		}
		if f.Filename == name && ((f.Size > 0 && f.Size != n) || (f.CRC32 != "" && !strings.EqualFold(f.CRC32, crc))) {
			return "", fmt.Errorf("this is not %s: %d bytes, checksum %s (expected %d bytes, %s)", f.Label, n, crc, f.Size, f.CRC32)
		}
	}
	if keep {
		// (a link is made only where no file is: nothing is replaced, even by a
		// file that arrived in the same moment)
		if err := os.Chmod(tmp.Name(), 0o644); err != nil {
			return "", err
		}
		if err := os.Link(tmp.Name(), filepath.Join(dir, target)); err != nil {
			if os.IsExist(err) {
				return "", errAssetThere
			}
			return "", err
		}
	} else if err := os.Rename(tmp.Name(), filepath.Join(dir, target)); err != nil {
		return "", err
	}
	log.Printf("modules: %s: %s/%s added (%d bytes)", id, path, target, n)
	return target, nil
}

// assetsMissing: how many files a module still needs before it can sound
func (mm *modMgr) assetsMissing(id string) int {
	inst, ok := mm.installed()[id]
	if !ok {
		return 0
	}
	missing := 0
	for _, a := range assetStates(inst.Dir) {
		missing += a.Missing
	}
	return missing
}

// assetPath: a file in one of an installed module's asset folders, for
// handing it out: only a folder the module declares, only a plain file
// directly in it, never one that begins with a dot.
func (mm *modMgr) assetPath(id, path, name string) (string, error) {
	inst, ok := mm.installed()[id]
	if !ok {
		return "", fmt.Errorf("%s is not installed", id)
	}
	for _, a := range assetSpecs(inst.Dir) {
		if a.Path != path {
			continue
		}
		clean := filepath.Base(filepath.Clean("/" + name))
		if clean != name || clean == "/" || clean == "." || strings.HasPrefix(clean, ".") {
			return "", errors.New("no such file")
		}
		p := filepath.Join(inst.Dir, a.Path, clean)
		if fi, err := os.Lstat(p); err != nil || !fi.Mode().IsRegular() {
			return "", errors.New("no such file")
		}
		return p, nil
	}
	return "", fmt.Errorf("%s has no asset folder %q", id, path)
}

// assetsOfAll: every installed module that has asset folders, with what is
// in them: one answer for whoever compares two deployments (pung.live).
func (mm *modMgr) assetsOfAll() []map[string]any {
	out := []map[string]any{}
	inst := mm.installed()
	ids := make([]string, 0, len(inst))
	for id := range inst {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		st := assetStates(inst[id].Dir)
		if len(st) == 0 {
			continue
		}
		name := id
		if e, ok := mm.entry(id); ok && e.Name != "" {
			name = e.Name
		}
		out = append(out, map[string]any{"id": id, "name": name, "assets": st})
	}
	return out
}

func (mm *modMgr) removeAsset(id, path, name string) error {
	inst, ok := mm.installed()[id]
	if !ok {
		return fmt.Errorf("%s is not installed", id)
	}
	for _, a := range assetSpecs(inst.Dir) {
		if a.Path == path {
			name = filepath.Base(filepath.Clean("/" + name))
			return os.Remove(filepath.Join(inst.Dir, a.Path, name))
		}
	}
	return fmt.Errorf("%s has no asset folder %q", id, path)
}

// reloadDevices: Pung's devices of a module load it again (its ROMs arrived).
func (mm *modMgr) reloadDevices(id string) int {
	if mm.h.prov == nil {
		return 0
	}
	n := 0
	for _, d := range mm.h.prov.list() {
		if d.c.module == id {
			go d.reload()
			n++
		}
	}
	return n
}

// ---- jobs ----------------------------------------------------------------------------

func (mm *modMgr) jobList() []*modJob {
	mm.mu.Lock()
	defer mm.mu.Unlock()
	var out []*modJob
	for _, j := range mm.jobs {
		c := *j
		out = append(out, &c)
	}
	sort.Slice(out, func(i, k int) bool { return out[i].Started.Before(out[k].Started) })
	return out
}

func (mm *modMgr) setJob(id string, f func(j *modJob)) {
	mm.mu.Lock()
	defer mm.mu.Unlock()
	if j := mm.jobs[id]; j != nil {
		f(j)
	}
}

// enqueue: an install or update, after the modules it needs.
func (mm *modMgr) enqueue(id string) error {
	e, ok := mm.entry(id)
	if !ok {
		// asked before anyone has read the catalog (a call in a Pung's first seconds, a script): read it
		// now. "Not in the catalog" was the answer for every module then (2026-11-29).
		mm.catalog(false)
		e, ok = mm.entry(id)
	}
	if !ok {
		return fmt.Errorf("%s is not in the catalog", id)
	}
	if _, ok := installSubdirs[e.ComponentType]; !ok {
		return fmt.Errorf("%s is a %s: Pung runs instruments and effects", e.Name, e.ComponentType)
	}
	inst := mm.installed()
	for _, dep := range e.RequiresModules {
		if _, have := inst[dep]; !have {
			if err := mm.enqueue(dep); err != nil {
				return fmt.Errorf("it needs %s: %v", dep, err)
			}
		}
	}
	mm.mu.Lock()
	defer mm.mu.Unlock()
	if mm.restarting {
		return errors.New("Pung is restarting")
	}
	if j := mm.jobs[id]; j != nil && j.State != "done" && j.State != "failed" {
		return nil // on its way already
	}
	action := "install"
	if _, have := inst[id]; have {
		action = "update"
	}
	mm.jobs[id] = &modJob{ID: id, Action: action, State: "queued", Total: e.Size, Started: time.Now()}
	mm.queue <- id
	return nil
}

// updateAll: every module the page shows an update for queued, as each
// one's own Update would queue it (the modules it needs first), the ones on
// their way already left as they are: the page's "Update all". What could
// not be queued comes back with why. Live sees the updates after Apply, as
// it does one's.
func (mm *modMgr) updateAll() (queued []string, failed map[string]string) {
	failed = map[string]string{}
	rows, _ := mm.view()["modules"].([]moduleRow)
	for _, r := range rows {
		if !r.Supported || r.Status != "update" {
			continue
		}
		if j := r.Job; j != nil && j.State != "done" && j.State != "failed" {
			continue
		}
		if err := mm.enqueue(r.ID); err != nil {
			failed[r.ID] = err.Error()
			continue
		}
		queued = append(queued, r.ID)
	}
	return queued, failed
}

// worker runs the jobs one at a time: each ends in a crash probe, and two
// modules loading at once is the race the chain host was not written for.
func (mm *modMgr) worker() {
	for id := range mm.queue {
		err := mm.install(id)
		mm.setJob(id, func(j *modJob) {
			if err != nil {
				j.State, j.Err = "failed", err.Error()
			} else {
				j.State = "done"
			}
			j.Ended = time.Now()
		})
		if err != nil {
			log.Printf("modules: %s: %v", id, err)
		}
		mm.h.peersKick() // (a module that is new here may have its firmware on another deployment: peers.go)
	}
}

// assetSource: where a module's package is read from: this Push's disk when
// the same package came with Pung (modpack.go), else the catalog's address
func (mm *modMgr) assetSource(e catalogEntry) string { return mm.assetSources(e)[0] }

// assetSources: the same, and then the catalog's own address where that is
// another place: a package that should be on the disk and is not there (or
// not whole) is fetched as if it had never come with Pung.
func (mm *modMgr) assetSources(e catalogEntry) []string {
	mm.mu.Lock()
	served := strings.TrimSuffix(mm.cat.BaseURL, "/") + "/" + e.Asset
	var out []string
	if p := mm.local[e.SHA256]; p != "" && e.SHA256 != "" {
		out = append(out, p)
		if strings.HasPrefix(served, "http://") || strings.HasPrefix(served, "https://") {
			out = append(out, served)
		}
	} else {
		out = append(out, served)
	}
	mm.mu.Unlock()
	// an earned module (network.go) is nowhere pung.live serves openly: what the
	// catalog's own address would answer is 404, and asking it is a line in
	// the log that says the wrong thing
	if mm.earned(e) {
		kept := out[:0]
		for _, u := range out {
			if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
				kept = append(kept, u)
			}
		}
		out = kept
	}
	// the package store (netstore.go): a package the network brought, or one
	// kept from an install before, is a file on this disk. It is named by
	// its checksum, so it is that package or it is not there.
	if n := mm.h.netw; n != nil && e.SHA256 != "" && n.st.has(e.SHA256) {
		out = append([]string{"file://" + n.st.path(e.SHA256)}, out...)
	}
	return out
}

func (mm *modMgr) install(id string) error {
	e, ok := mm.entry(id)
	if !ok {
		return errors.New("not in the catalog any more")
	}
	if pungTooOld(e) {
		return fmt.Errorf("it needs Pung %s or later: update Pung first", e.MinPung)
	}
	// Pung's own instruments are earned by sharing
	// (network.go): not fetched, not installed, until this deployment shares
	// both - unless its package is already here from an earlier Pung
	if mm.earned(e) && !mm.h.netw.mayHave(e) {
		if n := mm.h.netw; n == nil || !n.st.has(e.SHA256) {
			if _, onDisk := mm.local[e.SHA256]; !onDisk {
				return errors.New(whyNotGiven)
			}
		}
	}
	sub := installSubdirs[e.ComponentType]

	// download, checking size and checksum; from the disk first where the
	// package came with Pung, and from the catalog's address if it is not
	// there as it should be
	os.MkdirAll(mm.path(".downloads"), 0o755) //nolint:errcheck
	pkg := mm.path(".downloads", filepath.Base(e.Asset))
	defer os.Remove(pkg)
	// the network first, where this deployment is in it: a member may have
	// the package, and then nothing is asked of pung.live at all
	// (docs/OPEN-NETWORK.md). What comes is checked against the signed
	// pack's checksum below, as everything is.
	if n := mm.h.netw; n != nil && e.SHA256 != "" && !n.st.has(e.SHA256) && n.live() {
		mm.setJob(id, func(j *modJob) { j.State = "network" })
		if err := n.Get(e.SHA256, e.Size); err != nil {
			log.Printf("modules: %s: the network: %v", id, err)
		}
	}
	var got error
	for i, src := range mm.assetSources(e) {
		if i > 0 {
			log.Printf("modules: %s: its package is not on this device as it came with Pung (%v): fetching it from %s", id, got, src)
		}
		mm.setJob(id, func(j *modJob) { j.State, j.Done = "downloading", 0 })
		if got = mm.download(id, src, pkg, e.Size); got != nil {
			continue
		}
		mm.setJob(id, func(j *modJob) { j.State = "verifying" })
		if sum, err := fileSHA256(pkg); err != nil || sum != e.SHA256 {
			got = fmt.Errorf("the download is damaged (checksum %s, the catalog says %s)", sum, e.SHA256)
			continue
		}
		break
	}
	// what the network gave is remembered, so that it sleeps if its player
	// leaves the network and wakes when they rejoin (netdormant.go)
	if got == nil {
		mm.h.netw.moduleCame(id, e.SHA256)
	}
	// kept, so that this deployment can hand it on and install it again
	// with no network at all (netstore.go)
	if got == nil && e.SHA256 != "" {
		if n := mm.h.netw; n != nil {
			if err := n.st.keep(e.SHA256, pkg); err != nil {
				log.Printf("modules: %s: keeping its package: %v", id, err)
			}
		}
	}
	if got != nil {
		return got
	}

	// unpack beside, check it is what it says
	mm.setJob(id, func(j *modJob) { j.State = "unpacking" })
	stage := mm.path(".staging", fmt.Sprintf("%s-%d", id, time.Now().UnixNano()))
	defer os.RemoveAll(stage)
	if err := untar(pkg, stage, id); err != nil {
		return fmt.Errorf("unpacking: %v", err)
	}
	newDir := filepath.Join(stage, id)
	raw, err := os.ReadFile(filepath.Join(newDir, "module.json"))
	var mj struct {
		ID string `json:"id"`
	}
	if err != nil || json.Unmarshal(raw, &mj) != nil || mj.ID != id {
		return fmt.Errorf("the package holds no module %q", id)
	}

	// carry the user's files over, put it in place, link it
	if onMove {
		// beside Schwung: merged into Schwung's own folder for it, as Schwung's install does (movemodules.go)
		return mm.placeBesideSchwung(e, sub, newDir)
	}
	final, link := mm.managedDir(sub, id), mm.linkPath(sub, id)
	prev := ""
	if old, ok := mm.installed()[id]; ok {
		moveAssets(old.Dir, newDir)
		prev = old.Dir
	} else if kept := mm.path("kept-assets", id); exists(kept) {
		moveAssets(kept, newDir)
		os.RemoveAll(kept)
	}
	var backup string // the copy this one replaces, until the probe says yes
	if exists(final) {
		backup = final + asidePrevious
		os.RemoveAll(backup)
		if err := os.Rename(final, backup); err != nil {
			return err
		}
	}
	os.MkdirAll(filepath.Dir(final), 0o755) //nolint:errcheck
	if err := os.Rename(newDir, final); err != nil {
		return err
	}
	var bundled string // Pung's own copy, set aside for the link
	if _, err := os.Lstat(link); err == nil {
		if isDirLink(link) {
			os.Remove(link)
		} else {
			bundled = link + asideBundled
			os.RemoveAll(bundled)
			if err := os.Rename(link, bundled); err != nil {
				return err
			}
		}
	}
	os.MkdirAll(filepath.Dir(link), 0o755) //nolint:errcheck
	if err := makeDirLink(final, link); err != nil {
		return err
	}
	rollback := func() {
		// the player's files (an emulator's firmware, banks they added) go back to the copy that is restored, BEFORE
		// the new one is removed: they were moved into it above. Until 2026-12-09 the new copy was removed first and
		// the files went with it, on every update whose test failed (the review of 2026-12-09)
		switch {
		case backup != "":
			moveAssets(final, backup)
		case bundled != "":
			moveAssets(final, bundled)
		case prev == "":
			moveAssets(final, mm.path("kept-assets", id)) // (files that waited for it before: waiting again)
		}
		os.Remove(link)
		os.RemoveAll(final)
		if backup != "" {
			os.Rename(backup, final) //nolint:errcheck
			makeDirLink(final, link) //nolint:errcheck
		}
		if bundled != "" {
			os.Remove(link)
			os.Rename(bundled, link) //nolint:errcheck
		}
	}

	// the crash probe, as at start: a module that crashes it is not installed
	mm.setJob(id, func(j *modJob) { j.State = "testing" })
	exe, _ := os.Executable()
	m, ok := findModule(mm.h.modulesDir, id)
	if !ok {
		rollback()
		return errors.New("installed, but Pung does not find it")
	}
	v := runProbeChild(exe, mm.h.modulesDir, m)
	if !v.OK {
		rollback()
		return fmt.Errorf("it failed Pung's test: %s", v.Why)
	}
	screenMu.Lock()
	screenResults[id] = v
	screenMu.Unlock()
	mm.h.forgetProbe(id)
	if backup != "" {
		mm.toTrash(backup) //nolint:errcheck
	}
	if bundled != "" {
		mm.toTrash(bundled) //nolint:errcheck
	}
	_ = prev
	action := "installed"
	if prev != "" {
		action = "updated to " + e.Version
	}
	mm.addPending(fmt.Sprintf("%s %s", e.Name, action))
	log.Printf("modules: %s %s %s", id, action, e.Version)
	return nil
}

func (mm *modMgr) download(id, url, dst string, size int64) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	body, err := openURL(ctx, url)
	if err != nil {
		return fmt.Errorf("download: %v", err)
	}
	defer body.Close()
	f, err := os.Create(dst + ".part")
	if err != nil {
		return err
	}
	pr := &progressReader{r: io.LimitReader(body, size+1), f: func(n int64) { mm.setJob(id, func(j *modJob) { j.Done = n }) }}
	_, err = io.Copy(f, pr)
	f.Close()
	if err != nil {
		os.Remove(dst + ".part")
		return fmt.Errorf("download: %v", err)
	}
	return os.Rename(dst+".part", dst)
}

type progressReader struct {
	r    io.Reader
	n    int64
	last time.Time
	f    func(int64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.n += int64(n)
	if time.Since(p.last) > 100*time.Millisecond || err != nil {
		p.last = time.Now()
		p.f(p.n)
	}
	return n, err
}

func fileSHA256(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// untar unpacks a module package into dst: only regular files and folders,
// only inside "<id>/", nothing that climbs out.
func untar(pkg, dst, id string) error {
	f, err := os.Open(pkg)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		hd, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := filepath.Clean(hd.Name)
		if filepath.IsAbs(name) || strings.HasPrefix(name, "..") || (name != id && !strings.HasPrefix(name, id+string(filepath.Separator))) {
			return fmt.Errorf("%q is outside the module", hd.Name)
		}
		p := filepath.Join(dst, name)
		switch hd.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(p, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			os.MkdirAll(filepath.Dir(p), 0o755) //nolint:errcheck
			mode := os.FileMode(0o644)
			if hd.Mode&0o111 != 0 {
				mode = 0o755
			}
			out, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			_, err = io.Copy(out, io.LimitReader(tr, 512<<20))
			out.Close()
			if err != nil {
				return err
			}
		default:
			// links and devices: a module package has none
		}
	}
}

// remove: a module from the catalog, unless something needs it. Its assets
// are kept for a reinstall; its Live class stays known (retired).
func (mm *modMgr) remove(id string) error {
	inst, ok := mm.installed()[id]
	if !ok {
		return fmt.Errorf("%s is not installed", id)
	}
	if !inst.Managed {
		return fmt.Errorf("%s is built into Pung", inst.Name)
	}
	// never beside its own install or update: the worker would write into what is being removed (the review of
	// 2026-12-09, docs/WAITING.md)
	mm.mu.Lock()
	j := mm.jobs[id]
	busy := j != nil && j.State != "done" && j.State != "failed"
	mm.mu.Unlock()
	if busy {
		return fmt.Errorf("%s is still being %s: remove it when that is done", inst.Name, map[string]string{"install": "installed", "update": "updated"}[j.Action])
	}
	if mm.h.prov != nil {
		n := 0
		for _, d := range mm.h.prov.list() {
			if d.c.module == id {
				n++
			}
		}
		if n > 0 {
			return fmt.Errorf("%d device%s in your Live Set use%s %s: delete %s in Live first", n, plural(n), map[bool]string{true: "", false: "s"}[n != 1], inst.Name, map[bool]string{true: "them", false: "it"}[n != 1])
		}
	}
	mm.mu.Lock()
	var needers []string
	if mm.cat != nil {
		have := mm.installedLocked()
		for _, e := range mm.cat.Modules {
			for _, r := range e.RequiresModules {
				if r == id && have[e.ID] {
					needers = append(needers, e.Name)
				}
			}
		}
	}
	mm.mu.Unlock()
	if len(needers) > 0 {
		return fmt.Errorf("%s needs it", strings.Join(needers, ", "))
	}
	final := mm.managedDir(inst.Subdir, id)
	kept := mm.path("kept-assets", id)
	os.MkdirAll(kept, 0o755) //nolint:errcheck
	moveAssets(final, kept)
	if err := os.Remove(mm.linkPath(inst.Subdir, id)); err != nil {
		return err
	}
	if err := mm.toTrash(final); err != nil {
		return err
	}
	mm.h.forgetProbe(id)
	mm.addPending(inst.Name + " removed")
	log.Printf("modules: %s removed", id)
	return nil
}

func (mm *modMgr) installedLocked() map[string]bool {
	out := map[string]bool{}
	for _, m := range scanModules(mm.h.modulesDir) {
		out[m.ID] = true
	}
	return out
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func (mm *modMgr) toTrash(p string) error {
	t := mm.path(".trash", fmt.Sprintf("%s-%d", filepath.Base(p), time.Now().UnixNano()))
	os.MkdirAll(filepath.Dir(t), 0o755) //nolint:errcheck
	if err := os.Rename(p, t); err != nil {
		return err
	}
	go os.RemoveAll(t) //nolint:errcheck
	return nil
}

func (mm *modMgr) addPending(s string) {
	mm.mu.Lock()
	// installed, then removed before Live saw it: nothing changed, and an
	// Apply (a restart of Live) for it would be for nothing
	cancelled := false
	if name, ok := strings.CutSuffix(s, " removed"); ok {
		for i, p := range mm.pending {
			if strings.EqualFold(p, name+" installed") {
				mm.pending = append(mm.pending[:i:i], mm.pending[i+1:]...)
				cancelled = true
				break
			}
		}
	}
	if !cancelled {
		mm.pending = append(mm.pending, s)
	}
	raw, _ := json.Marshal(mm.pending)
	mm.mu.Unlock()
	writeFileAtomic(mm.path("pending-changes.json"), raw)
}

// writeFileAtomic: the file whole or not at all (written beside, then moved
// over). It says whether it did: a caller that goes on as if a write took
// when the disk was full tells its player something that is not so.
func writeFileAtomic(p string, raw []byte) error {
	os.MkdirAll(filepath.Dir(p), 0o755) //nolint:errcheck
	if err := os.WriteFile(p+".tmp", raw, 0o644); err != nil {
		return err
	}
	if err := os.Rename(p+".tmp", p); err != nil {
		os.Remove(p + ".tmp") //nolint:errcheck
		return err
	}
	return nil
}

// ---- the view the web page draws ------------------------------------------------------

type moduleRow struct {
	catalogEntry
	// SurfaceAppInstalled: that app is on this Push (else Pung's own view opens)
	SurfaceAppInstalled bool   `json:"surface_app_installed"`
	InCatalog           bool   `json:"in_catalog"`
	Supported           bool   `json:"supported"`
	MadeBy              string `json:"made_by,omitempty"`   // whose it is, in a line (credits.go)
	Installed           string `json:"installed,omitempty"` // its version
	Managed             bool   `json:"managed"`
	Status              string `json:"status"` // available | installed | update | builtin
	// Asleep: it came over the open instrument network and its player has
	// left it - or it is earned and they stopped sharing - so it is installed
	// and does not play (netdormant.go). AsleepWhy says which.
	Asleep    bool   `json:"asleep,omitempty"`
	AsleepWhy string `json:"asleep_why,omitempty"`
	// Earned: one of Pung's own instruments, which come through the network to
	// players who share both their stacks and their presets (network.go).
	// Status "earn": available, and not this deployment's to take yet.
	Earned bool `json:"earned,omitempty"`
	// Repacked: the update is the same version, packed again by Pung
	Repacked    bool         `json:"repacked,omitempty"`
	InUse       int          `json:"in_use"`
	AssetsReady bool         `json:"assets_ready"`
	AssetsNeed  int          `json:"assets_missing"`
	Job         *modJob      `json:"job,omitempty"`
	AssetState  []assetState `json:"asset_state,omitempty"`
	Limits      *moduleLimit `json:"limits,omitempty"` // limits.go
	// NeedsPung: the catalog's version asks for this Pung or a later one
	NeedsPung string `json:"needs_pung,omitempty"`
	// Restart: on a Move, its library was replaced while Schwung runs: a slot that plays it goes on with the one
	// it loaded, and plays the new one after the Move's next start (movemodules.go)
	Restart bool `json:"restart,omitempty"`
}

func (mm *modMgr) view() map[string]any {
	inst := mm.installed()
	inUse := map[string]int{}
	if mm.h.prov != nil {
		for _, d := range mm.h.prov.list() {
			inUse[d.c.module]++
		}
	}
	mm.mu.Lock()
	jobs := map[string]*modJob{}
	for id, j := range mm.jobs {
		c := *j
		jobs[id] = &c
	}
	var cat catalogDoc
	if mm.cat != nil {
		cat = *mm.cat
	}
	url := mm.catURL
	if url == "" {
		url = mm.catalogURL()
	}
	meta := map[string]any{"url": url, "generated_at": cat.GeneratedAt, "base_url": cat.BaseURL, "taxonomy": cat.Taxonomy,
		"offline": mm.catOffline, "error": mm.catErr, "have": mm.cat != nil,
		"source": mm.catSource, "pack_error": mm.packErr}
	if !mm.catFetched.IsZero() {
		meta["fetched_at"] = mm.catFetched
	}
	pending := append([]string(nil), mm.pending...)
	restarting := mm.restarting
	mm.mu.Unlock()

	var rows []moduleRow
	seen := map[string]bool{}
	for _, e := range cat.Modules {
		e = e.credited()
		_, sup := installSubdirs[e.ComponentType]
		r := moduleRow{catalogEntry: e, InCatalog: true, Supported: sup, Status: "available", InUse: inUse[e.ID], Job: jobs[e.ID], Limits: limitsHere(e.ID)}
		r.Earned = mm.earned(e)
		if i, ok := inst[e.ID]; ok {
			r.Installed, r.Managed, r.Status = i.Version, i.Managed, "installed"
			r.Asleep, r.AsleepWhy = mm.h.sleepingWhy(e.ID)
			// a module built into Pung comes with Pung, in the build Pung
			// ships: only a catalog install is compared by its revision
			rev := max(1, e.Rev)
			if i.Managed {
				rev = moduleRev(i.Dir)
			}
			if updateFor(i.Version, rev, e) && !pungTooOld(e) {
				r.Status = "update"
				r.Repacked = !versionLess(i.Version, e.Version)
			}
			r.AssetState = assetStates(i.Dir)
			if r.Origin == "" {
				r.Origin = i.Origin
			}
			if r.SurfaceApp == "" {
				r.SurfaceApp = i.SurfaceApp
			}
			if r.Manual == "" {
				r.Manual = i.Manual
			}
		}
		r.Manual = webManual(r.Manual)
		if pungTooOld(e) {
			r.NeedsPung = e.MinPung
			if r.Status == "available" {
				r.Status = "needs-pung"
			}
		}
		// an earned module this deployment may not take yet says so, in place of Install
		if r.Earned && (r.Status == "available" || r.Status == "update") && !mm.h.netw.mayHave(e) {
			_, onDisk := mm.local[e.SHA256]
			if n := mm.h.netw; (n == nil || !n.st.has(e.SHA256)) && !onDisk {
				r.Status = "earn"
			}
		}
		if r.Origin != "pung" {
			r.Origin = "schwung"
		}
		r.MadeBy = e.madeBy()
		rows = append(rows, r)
		seen[e.ID] = true
	}
	for id, i := range inst { // installed, and not (or no longer) in the catalog
		if seen[id] {
			continue
		}
		r := moduleRow{Supported: true, Installed: i.Version, Managed: i.Managed, Status: "builtin", InUse: inUse[id], AssetState: assetStates(i.Dir), Limits: limitsHere(id)}
		if i.Managed {
			r.Status = "installed"
		}
		r.ID, r.Name, r.Version, r.Description, r.Author = id, i.Name, i.Version, i.Description, i.Author
		who := mm.creditsOf(i.ModuleInfo)
		r.Credits, r.CreditNote, r.MadeBy = who.Credits, who.CreditNote, who.madeBy()
		r.ComponentType = i.Type
		r.Origin = i.Origin
		r.SurfaceApp, r.Manual = i.SurfaceApp, i.Manual
		rows = append(rows, r)
	}
	for i := range rows {
		r := &rows[i]
		r.Restart = mm.restartAfter(r.ID)
		r.SurfaceAppInstalled = r.SurfaceApp != "" && surfaceAppPort(r.SurfaceApp) != 0
		r.AssetsReady = true
		for _, a := range r.AssetState {
			r.AssetsNeed += a.Missing
		}
		r.AssetsReady = r.AssetsNeed == 0
	}
	sort.Slice(rows, func(a, b int) bool { return strings.ToLower(rows[a].Name) < strings.ToLower(rows[b].Name) })
	// (deployment: what this Pung runs on and what that carries, for the words on a module's card: deployment.go)
	return map[string]any{"ok": true, "catalog": meta, "modules": rows, "pending": pending, "restarting": restarting,
		"deployment": map[string]any{"kind": here.Kind, "name": here.Name, "limits": here.limits()}}
}
