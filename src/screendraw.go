package main

// Pictures for the instruments no catalog has pictures of: one installed by
// hand, one a catalog no longer offers (it stays installed), a module a
// developer is trying out. The release's pictures (make screens) and the
// catalog's (catalogui.go) are drawn from probe records kept in the
// repository; these are drawn here, on this machine, from the probe record
// Pung keeps of every module it has loaded (module-screen.json), the same way
// (cardshots_test.go): the first of the pages Pung's view shows for it, at
// the values a fresh instance has. On the owner's Push, 2026-12-02, seventeen
// instruments had no picture on the Instruments page.
//
// The drawing is a view of its own, as a device's window is (winview.go),
// over a host of its own that has no devices and no Live: nothing it does
// reaches a device or the Remote Script (TestDrawnPicturesTouchNothing). A
// picture is drawn once per version of the module and of Pung, in the
// background, and the page shows it the next time it reads the index.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const drawnPages = 4 // as the release draws them (cardShotDefaultPages)

var drawnWait = 45 * time.Second // after a start: the probes have run, the view is up

var drawnSince = time.Now() // (the process's start, near enough)

func drawnRoot(h *Host) string { return filepath.Join(h.dataDir, "drawn-screens") }

type drawnState struct {
	mu      sync.Mutex
	running bool
	failed  map[string]string // id@version -> why: not tried again until Pung starts again
}

// drawnPictures: the pictures drawn here for instruments that idx has
// nothing for; the ones still to draw are drawn in the background
func (mm *modMgr) drawnPictures(idx map[string]json.RawMessage) map[string]uiPictures {
	out := map[string]uiPictures{}
	missing := false
	for _, m := range scanModules(mm.h.modulesDir) {
		if _, ok := idx[m.ID]; ok || !safeID(m.ID) {
			continue
		}
		if p, ok := readDrawn(mm.h, m); ok {
			out[m.ID] = p
			continue
		}
		missing = true
	}
	if missing {
		mm.drawMissing()
	}
	return out
}

func drawnStamp(m ModuleInfo) string { return m.Version + " " + buildVersion }

func readDrawn(h *Host, m ModuleInfo) (uiPictures, bool) {
	dir := filepath.Join(drawnRoot(h), m.ID)
	raw, err := os.ReadFile(filepath.Join(dir, "pictures.json"))
	if err != nil {
		return uiPictures{}, false
	}
	var rec struct {
		Stamp    string     `json:"stamp"`
		Pictures uiPictures `json:"pictures"`
	}
	if json.Unmarshal(raw, &rec) != nil || rec.Stamp != drawnStamp(m) {
		return uiPictures{}, false
	}
	for _, f := range pictureFiles(rec.Pictures) {
		if !exists(filepath.Join(dir, f)) {
			return uiPictures{}, false
		}
	}
	return rec.Pictures, true
}

// drawMissing: in the background, once at a time
func (mm *modMgr) drawMissing() {
	if time.Since(drawnSince) < drawnWait {
		return // (main.go asks again once the start is through)
	}
	st := &mm.drawn
	st.mu.Lock()
	if st.running {
		st.mu.Unlock()
		return
	}
	st.running = true
	st.mu.Unlock()
	go func() {
		defer func() {
			st.mu.Lock()
			st.running = false
			st.mu.Unlock()
		}()
		mm.drawAll()
	}()
}

func (mm *modMgr) drawAll() {
	idx := map[string]json.RawMessage{}
	if d := shippedDir(); d != "" {
		if raw, err := os.ReadFile(filepath.Join(d, "screens", "index.json")); err == nil {
			json.Unmarshal(raw, &idx) //nolint:errcheck
		}
	}
	mm.ui.picMu.Lock()
	for id := range mm.ui.pics {
		idx[id] = nil
	}
	mm.ui.picMu.Unlock()
	mods := scanModules(mm.h.modulesDir)
	sort.Slice(mods, func(i, j int) bool { return mods[i].ID < mods[j].ID })
	drawn := 0
	for _, m := range mods {
		if _, ok := idx[m.ID]; ok || !safeID(m.ID) {
			continue
		}
		if _, ok := readDrawn(mm.h, m); ok {
			continue
		}
		key := m.ID + "@" + drawnStamp(m)
		mm.drawn.mu.Lock()
		_, gaveUp := mm.drawn.failed[key]
		mm.drawn.mu.Unlock()
		if gaveUp {
			continue
		}
		screenMu.Lock()
		v, ok := screenResults[m.ID]
		screenMu.Unlock()
		if !ok || v.Probe == nil || (v.Probe.Meta["chain_params"] == "" && v.Probe.Meta["ui_hierarchy"] == "") {
			continue // (not probed yet, or nothing to draw: asked again next time)
		}
		if err := mm.drawOne(m, v.Probe); err != nil {
			mm.drawn.mu.Lock()
			if mm.drawn.failed == nil {
				mm.drawn.failed = map[string]string{}
			}
			mm.drawn.failed[key] = err.Error()
			mm.drawn.mu.Unlock()
			log.Printf("pictures: %s: %v", m.ID, err)
			continue
		}
		drawn++
	}
	if drawn > 0 {
		log.Printf("pictures: drew %d instruments no catalog has pictures of", drawn)
	}
}

// drawOne: the module's first pages as Pung's view shows them, into
// drawn-screens/<id>/
func (mm *modMgr) drawOne(m ModuleInfo, rec *probeRecord) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("the drawing failed: %v", r)
		}
	}()
	pics, imgs, err := drawPages(mm.h, m, rec, drawnPages)
	if err != nil {
		return err
	}
	dir := filepath.Join(drawnRoot(mm.h), m.ID)
	os.RemoveAll(dir) //nolint:errcheck
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, raw := range imgs {
		if err := writeFileAtomic(filepath.Join(dir, name), raw); err != nil {
			return err
		}
	}
	raw, _ := json.Marshal(map[string]any{"stamp": drawnStamp(m), "pictures": pics})
	return writeFileAtomic(filepath.Join(dir, "pictures.json"), raw)
}

// drawPages: a view of its own over a host of its own (no devices, no Live,
// no surface of the Push's), showing this one module as Live's selection
func drawPages(real *Host, m ModuleInfo, rec *probeRecord, max int) (uiPictures, map[string][]byte, error) {
	if faceValue == nil {
		return uiPictures{}, nil, fmt.Errorf("the faces are not loaded")
	}
	name := classNameOf(m.ID)
	if name == "" {
		return uiPictures{}, nil, fmt.Errorf("no device class names it")
	}
	h := &Host{modulesDir: real.modulesDir, dataDir: real.dataDir, settings: real.settings}
	var dirs []string
	if real.ui != nil && real.ui.ov != nil {
		dirs = append(dirs, real.ui.ov.dirs...)
	}
	u := &surface{h: h, view: "chain", touched: -1, peekEnc: -1, focus: -1, meta: map[string]*compMeta{}, vals: map[string]string{},
		leds: map[uint16]uint8{}, ov: newOverrides(dirs...)}
	u.live = newLive(h)
	u.live.connected.Store(true)
	cm := buildMeta(m.ID, func(k string) (string, bool) { s, ok := rec.Meta[k]; return s, ok })
	if cm == nil {
		return uiPictures{}, nil, fmt.Errorf("its probe record has no metadata")
	}
	cm.Initial = rec.Initial
	set := u.ov.get(h.modulesDir, m.ID)
	cm = liveBanks(cm)
	if set != nil && set.failed == "" && len(set.compartments) > 0 {
		cm = withCompartments(cm, set.compartments, set.unused)
	}
	if len(cm.Banks) == 0 {
		return uiPictures{}, nil, fmt.Errorf("no pages")
	}
	u.meta["live|"+m.ID] = cm
	s := u.live.state()
	s.mu.Lock()
	s.dev = liveDevice{Track: json.RawMessage("0"), Device: 0, Name: name}
	s.path = []int{0}
	s.devs = []liveDevSummary{{I: 0, Name: name, Active: true}}
	s.trackDevs, s.selTop = s.devs, 0
	s.tracks = []liveTrack{{Ref: json.RawMessage("0"), Name: name}}
	s.resolved, s.paramsKey = s.selID(), s.selID()
	s.mu.Unlock()
	u.refreshLive()
	if !u.liveReady {
		return uiPictures{}, nil, fmt.Errorf("the view did not take it")
	}
	put := func() {
		for k, x := range rec.Initial {
			u.vals[u.valKey(u.positions[u.pos], k)] = x
		}
	}
	put()
	u.openDevice()
	pics := uiPictures{}
	imgs := map[string][]byte{}
	for b := 0; b < len(cm.Banks) && b < max; b++ {
		u.setBank(b)
		put()
		u.rowsUntil = time.Time{} // as it looks once the rows over a page have gone
		img := u.render(0)
		flat := image.NewNRGBA(img.Bounds()) // on black, as the display shows it
		draw.Draw(flat, flat.Bounds(), image.Black, image.Point{}, draw.Src)
		draw.Draw(flat, flat.Bounds(), img, img.Bounds().Min, draw.Over)
		var buf bytes.Buffer
		if err := png.Encode(&buf, flat); err != nil {
			return uiPictures{}, nil, err
		}
		fn := fmt.Sprintf("p-%02d.png", b)
		imgs[fn] = buf.Bytes()
		if b == 0 {
			pics.Default = fn
		}
		pics.Pages = append(pics.Pages, uiPicturePage{File: fn, Label: cm.Banks[b].Name})
	}
	return pics, imgs, nil
}

// classNameOf: the name a module's device has in Live (deviceNames, which
// the classes fill at a start)
func classNameOf(id string) string {
	best := ""
	for n, m := range deviceNames {
		if m == id && (best == "" || !strings.HasSuffix(n, "(old)") && (strings.HasSuffix(best, "(old)") || n < best)) {
			best = n
		}
	}
	return best
}
