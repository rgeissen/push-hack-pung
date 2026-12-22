package main

// What an instrument looks like on the Push, as the instrument catalog says it
// (scripts/catalog-ui.py). Until 2026-12-02 an instrument's screen file
// (overrides/<id>/push_ui.js) and its pictures on the Instruments page
// (screens/<id>/) came only with a Pung release: an instrument a catalog
// update added played on Pung's default pages, without the interface made for
// it, and had no picture, until the next release (TinyPro5, Zikzik and the NI
// Trance Gate that day; only the owner's Push, where the files had been put by
// hand, showed them).
//
// (In the catalog they are "interface" since 0.20.0. "ui" is what a Pung
// before that reads, and stays as it was then: a screen file may call what a
// release added, and an older Pung draws no screen of it at all.)
//
// The signed catalog names each instrument's files by checksum. This keeps,
// in <data>/catalog-ui/<id>/, exactly the ones that differ from what this
// Pung's release shipped, each fetched from the catalog's address and taken
// only with the checksum the signature covers. The screen file is found
// there before the shipped one (surface.go, newOverrides) and after the
// player's own overlay; the pictures are served in place of the shipped ones
// (web.go, /screens/). A release that is newer than the catalog those files
// came with ships them itself, and the folder is cleared at its start.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// catalogUI: an instrument's interface files in a catalog entry
type catalogUI struct {
	// MinPung: the oldest Pung these files are drawn by. An older one keeps what its release shipped
	MinPung  string            `json:"min_pung,omitempty"`
	Files    map[string]string `json:"files,omitempty"`    // file name -> sha256
	Pictures *uiPictures       `json:"pictures,omitempty"` // as screens/index.json names them
}

// uiPictures: one instrument's entry in screens/index.json (make screens)
type uiPictures struct {
	Panel    string          `json:"panel,omitempty"`
	Segments string          `json:"segments,omitempty"`
	Pages    []uiPicturePage `json:"pages,omitempty"`
	Default  string          `json:"default,omitempty"`
	// Look: what they are drawn in ("strip": what a window, the Rack and the apps show); Light: each has another beside
	// it for a light page, <name>-light.png (scripts/draw-shots.py)
	Look  string `json:"look,omitempty"`
	Light bool   `json:"light,omitempty"`
}

type uiPicturePage struct {
	File  string `json:"file"`
	Label string `json:"label"`
}

// shippedDir: where this Pung's release keeps what it shipped beside the
// binary (overrides/, screens/). A variable for the tests.
var shippedDir = func() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(exe)
}

const uiFileMax = 4 << 20 // a screen file or a picture: far less in fact

func uiRoot(h *Host) string { return filepath.Join(h.dataDir, "catalog-ui") }

// uiName: a file name a catalog may name: a screen file or a picture, never
// a path
func uiName(name string) bool {
	if name == "" || strings.ContainsAny(name, `/\`) || strings.HasPrefix(name, ".") {
		return false
	}
	return name == "push_ui.js" || strings.HasSuffix(name, ".png")
}

func uiShippedPath(id, name string) string {
	d := shippedDir()
	if d == "" {
		return ""
	}
	if name == "push_ui.js" {
		return filepath.Join(d, "overrides", id, name)
	}
	return filepath.Join(d, "screens", id, name)
}

type uiState struct {
	mu     sync.Mutex // one sync at a time
	sumMu  sync.Mutex
	sums   map[string]uiSum // a file's checksum, by its path, while its size and time hold
	picMu  sync.Mutex
	pics   map[string]uiPictures // the instruments whose pictures are the catalog's, not the release's
	synced bool
}

type uiSum struct {
	size int64
	mod  time.Time
	sum  string
}

func (st *uiState) sumOf(path string) string {
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return ""
	}
	st.sumMu.Lock()
	if st.sums == nil {
		st.sums = map[string]uiSum{}
	}
	c, ok := st.sums[path]
	st.sumMu.Unlock()
	if ok && c.size == fi.Size() && c.mod.Equal(fi.ModTime()) {
		return c.sum
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	s := hex.EncodeToString(h.Sum(nil))
	st.sumMu.Lock()
	st.sums[path] = uiSum{size: fi.Size(), mod: fi.ModTime(), sum: s}
	st.sumMu.Unlock()
	return s
}

// uiClearForRelease: at a start, before any screen file is read: files kept
// for a catalog no newer than the one this release came with are the
// release's own by now (or older), and go.
func uiClearForRelease(h *Host) {
	root := uiRoot(h)
	raw, err := os.ReadFile(filepath.Join(root, "catalog.txt"))
	if err != nil {
		return
	}
	u := bundledCatalog()
	if u == "" {
		return
	}
	own, err := os.ReadFile(strings.TrimPrefix(u, "file://"))
	if err != nil {
		return
	}
	doc, err := parsePack(own)
	if err != nil {
		return
	}
	if !packNewer(strings.TrimSpace(string(raw)), doc.GeneratedAt) {
		os.RemoveAll(root) //nolint:errcheck
		log.Printf("catalog-ui: this release is as new as the catalog its kept interfaces came with: cleared")
	}
}

// syncUI: <data>/catalog-ui made to hold what the catalog in use names and
// the release did not ship. fetch false: nothing is downloaded (the page asks
// for the pictures before any catalog was read).
func (mm *modMgr) syncUI(fetch bool) {
	st := &mm.ui
	st.mu.Lock()
	defer st.mu.Unlock()
	mm.mu.Lock()
	doc, source := mm.cat, mm.catSource
	mm.mu.Unlock()
	root := uiRoot(mm.h)

	want := map[string]map[string]string{} // id -> name -> sha256, kept here
	pics := map[string]uiPictures{}
	if doc != nil && source == "pung.live" {
		for _, e := range doc.Modules {
			if e.UI == nil || !safeID(e.ID) || pungTooOld(catalogEntry{MinPung: e.UI.MinPung}) {
				continue
			}
			need := map[string]string{}
			pictureNeeded := false
			for name, sum := range e.UI.Files {
				sum = strings.ToLower(sum)
				if !uiName(name) || len(sum) != 64 {
					continue
				}
				if p := uiShippedPath(e.ID, name); p != "" && st.sumOf(p) == sum {
					continue // (the release has it as the catalog names it)
				}
				need[name] = sum
				if name != "push_ui.js" {
					pictureNeeded = true
				}
			}
			if len(need) > 0 {
				want[e.ID] = need
			}
			if pictureNeeded && e.UI.Pictures != nil {
				pics[e.ID] = *e.UI.Pictures
			}
		}
	}

	changed := map[string]bool{} // instruments whose screen file here came or went
	// what is here and no longer wanted goes
	if ents, err := os.ReadDir(root); err == nil {
		for _, d := range ents {
			if !d.IsDir() {
				continue
			}
			id := d.Name()
			files, _ := os.ReadDir(filepath.Join(root, id))
			for _, f := range files {
				if _, ok := want[id][f.Name()]; ok {
					continue
				}
				os.Remove(filepath.Join(root, id, f.Name())) //nolint:errcheck
				if f.Name() == "push_ui.js" {
					changed[id] = true
				}
			}
			if len(want[id]) == 0 {
				os.Remove(filepath.Join(root, id)) //nolint:errcheck
			}
		}
	}
	// what is wanted and missing (or not the file named) comes
	base := ""
	if doc != nil {
		base = strings.TrimSuffix(doc.BaseURL, "/")
	}
	failed := 0
	for id, need := range want {
		for name, sum := range need {
			p := filepath.Join(root, id, name)
			if st.sumOf(p) == sum {
				continue
			}
			if !fetch || base == "" {
				os.Remove(p) //nolint:errcheck
				continue
			}
			if err := uiFetch(base+"/ui/"+sum, sum, p); err != nil {
				failed++
				if failed <= 3 {
					log.Printf("catalog-ui: %s %s: %v", id, name, err)
				}
				continue
			}
			if name == "push_ui.js" {
				changed[id] = true
			}
		}
	}
	// a picture is shown from here only once it is here: an index naming a
	// file that is missing would draw an empty frame
	for id, pc := range pics {
		for _, f := range pictureFiles(pc) {
			if _, ok := want[id][f]; ok && st.sumOf(filepath.Join(root, id, f)) != want[id][f] {
				delete(pics, id)
				break
			}
		}
	}
	if doc != nil && len(want) > 0 {
		os.MkdirAll(root, 0o755)                                                          //nolint:errcheck
		writeFileAtomic(filepath.Join(root, "catalog.txt"), []byte(doc.GeneratedAt+"\n")) //nolint:errcheck
	}
	st.picMu.Lock()
	st.pics, st.synced = pics, true
	st.picMu.Unlock()
	for id := range changed {
		mm.h.forgetScreen(id)
	}
	if n := len(changed); n > 0 {
		log.Printf("catalog-ui: the screen files of %d instruments are the catalog's now", n)
	}
}

func pictureFiles(p uiPictures) []string {
	var out []string
	for _, f := range []string{p.Panel, p.Segments, p.Default} {
		if f != "" {
			out = append(out, f)
		}
	}
	for _, pg := range p.Pages {
		if pg.File != "" {
			out = append(out, pg.File)
		}
	}
	return out
}

// uiFetch: one file, taken only when its bytes are the checksum named
func uiFetch(url, sum, path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	raw, err := readURL(ctx, url, uiFileMax+1)
	if err != nil {
		return err
	}
	if len(raw) > uiFileMax {
		return fmt.Errorf("larger than %d bytes", uiFileMax)
	}
	got := sha256.Sum256(raw)
	if hex.EncodeToString(got[:]) != sum {
		return fmt.Errorf("not the file the catalog names")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return writeFileAtomic(path, raw)
}

// uiPicturesIndex: the shipped screens/index.json with the catalog's entries
// over it, and the drawn ones (screendraw.go) for instruments no catalog
// pictures
func (mm *modMgr) uiPicturesIndex() []byte {
	st := &mm.ui
	st.picMu.Lock()
	synced := st.synced
	st.picMu.Unlock()
	if !synced {
		mm.syncUI(false)
	}
	idx := map[string]json.RawMessage{}
	if d := shippedDir(); d != "" {
		if raw, err := os.ReadFile(filepath.Join(d, "screens", "index.json")); err == nil {
			json.Unmarshal(raw, &idx) //nolint:errcheck
		}
	}
	st.picMu.Lock()
	for id, p := range st.pics {
		if raw, err := json.Marshal(p); err == nil {
			idx[id] = raw
		}
	}
	st.picMu.Unlock()
	for id, p := range mm.drawnPictures(idx) {
		if raw, err := json.Marshal(p); err == nil {
			idx[id] = raw
		}
	}
	out, _ := json.Marshal(idx)
	return out
}

// uiPicturePath: where a picture of an instrument is read from: the
// catalog's copy here, a drawn one, or the release's
func (mm *modMgr) uiPicturePath(id, name string) string {
	if !safeID(id) || !uiName(name) || name == "push_ui.js" {
		return ""
	}
	if p := filepath.Join(uiRoot(mm.h), id, name); exists(p) {
		return p
	}
	if p := filepath.Join(drawnRoot(mm.h), id, name); exists(p) {
		return p
	}
	if p := uiShippedPath(id, name); p != "" && exists(p) {
		return p
	}
	return ""
}

// safeID: a module id as a folder name
func safeID(id string) bool {
	return id != "" && !strings.ContainsAny(id, `/\`) && id != "." && id != ".." && !strings.HasPrefix(id, ".")
}

// forgetScreen: a module's screen file is read again the next time it is
// shown, in Pung's view and in every device's window
func (h *Host) forgetScreen(id string) {
	if h.ui != nil && h.ui.ov != nil {
		h.ui.ov.forget(id)
	}
	h.winMu.Lock()
	for _, w := range h.wins {
		if w != nil && w.u != nil && w.u.ov != nil {
			w.u.ov.forget(id)
		}
	}
	h.winMu.Unlock()
}
