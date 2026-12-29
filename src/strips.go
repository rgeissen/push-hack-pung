package main

// strips.go: which of an instrument's compartments a player has on the screen, and in what order
// (site/docs/PANEL-STRIP.md, "Which strips are shown").
//
// Where there is room for several strips (an iPad's Rack), an instrument shows one for each compartment its player
// chose, one under the other. It opens as its maker has it: its first compartment, or the ones the maker says (`shown`).
// The choice is the player's own for this instrument, on every device of it: a file of theirs,
// <data>/views/<module>.json, which goes to their other deployments as their presets do (peersync.go, ownFolders: the
// later edit wins) and nowhere else: not into a stack, a preset or the network. A file that names no compartment is the
// maker's view, chosen: written, not removed, so that it travels too.
//
// Each strip is a view of its own on the device (winview.go) that stays in its compartment. Its arrows, its map and its
// list of compartments put another one in its place, passing over those another strip shows.
//
//	GET  /api/devices/{n}/strips            what there is and what is shown (stripsDoc)
//	POST /api/devices/{n}/strips            {"view": ["panel", "osc"]}: these, in this order; []: the maker's view
//	GET  /api/devices/{n}/strips/pictures   each compartment as it looks now: {id: a window's frame (oprec.go, opFrame)}
//	GET  .../window/stream?strip=<id>       a strip's stream; beside its frames, "strips": the doc, whenever it changed
//	                                        (a page of strips has them all in one stream: stripstream.go)

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	stripViewsDir = "views"
	ownViews      = "views" // the sync's name for the folder (ownFolders)
	stripRest     = "-"     // the id of the pages that belong to no compartment
)

// stripID: a compartment as the choice names it
func stripID(id string) string {
	if id == "" {
		return stripRest
	}
	return id
}

// stripChoice: the file
type stripChoice struct {
	V      int      `json:"v"`
	Module string   `json:"module"`
	Comps  []string `json:"comps"`
}

// stripChoices: the choices read so far (a file is read again when it changed: another deployment's edit)
type stripChoices struct {
	mu   sync.Mutex
	read map[string]stripRead
}

type stripRead struct {
	at    time.Time // when the file was last looked at
	mod   time.Time
	size  int64
	comps []string
}

func (h *Host) stripChoicePath(module string) string {
	if h.dataDir == "" || module == "" || notModule(module) {
		return ""
	}
	return filepath.Join(h.dataDir, stripViewsDir, module+".json")
}

// stripChoice: what the player chose for module (nil: the maker's view)
func (h *Host) stripChoice(module string) []string {
	p := h.stripChoicePath(module)
	if p == "" {
		return nil
	}
	c := &h.strips
	c.mu.Lock()
	defer c.mu.Unlock()
	was, ok := c.read[module]
	if ok && time.Since(was.at) < time.Second {
		return was.comps
	}
	now := stripRead{at: time.Now()}
	if st, err := os.Stat(p); err == nil {
		now.mod, now.size = st.ModTime(), st.Size()
		if ok && was.mod.Equal(now.mod) && was.size == now.size {
			now.comps = was.comps
		} else if raw, err := os.ReadFile(p); err == nil {
			var f stripChoice
			if json.Unmarshal(raw, &f) == nil && f.V == 1 && f.Module == module {
				now.comps = f.Comps
			}
		}
	}
	if c.read == nil {
		c.read = map[string]stripRead{}
	}
	c.read[module] = now
	return now.comps
}

// setStripChoice: the player's choice for module, kept, and on its way to their other deployments
func (h *Host) setStripChoice(module string, comps []string) error {
	p := h.stripChoicePath(module)
	if p == "" {
		return errors.New("nowhere to keep it")
	}
	if comps == nil {
		comps = []string{}
	}
	raw, err := json.MarshalIndent(stripChoice{V: 1, Module: module, Comps: comps}, "", " ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	if err := writeFileAtomic(p, raw); err != nil {
		return err
	}
	h.strips.mu.Lock()
	delete(h.strips.read, module)
	h.strips.mu.Unlock()
	h.peersKick()
	h.stripsSaid(module)
	return nil
}

// stripsComp: one compartment of the doc
type stripsComp struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Group    string `json:"group,omitempty"`
	Pages    int    `json:"pages"`
	Segments int    `json:"segments,omitempty"`
	Controls int    `json:"controls"`
	// Names: what its pages and segments are called, for the search
	Names []string `json:"names,omitempty"`
}

// stripsDoc: an instrument's compartments and the ones shown
type stripsDoc struct {
	OK     bool         `json:"ok"`
	Module string       `json:"module"`
	Name   string       `json:"name"`
	Comps  []stripsComp `json:"comps"`
	Head   *stripsHead  `json:"head,omitempty"` // the head over the strips, where the instrument has one (stripshead.go)
	View   []string     `json:"view"`
	Maker  []string     `json:"maker"` // the maker's view
	Place  *stripsPlace `json:"place,omitempty"`
}

// stripsPlace: the colours of an instrument's place (push.theme({place: {name, dark, light}})): five neutral tones each, from the ground
// to the ink. The page turns Pung's own tones into them as it draws (web/panel.js, placed), unless the player has every
// instrument in Pung's colours.
type stripsPlace struct {
	Name  string   `json:"name"`
	Dark  []string `json:"dark"`
	Light []string `json:"light"`
	// (what Pung draws in its orange, its cyan and so on, in the place's own: pairs, Pung's first)
	Accents [][2]string `json:"accents,omitempty"`
}

var placeTone = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// placeFrom: what a theme says of its place, whole and well formed, or nothing
func placeFrom(o map[string]any) *stripsPlace {
	m, _ := o["place"].(map[string]any)
	p := &stripsPlace{}
	p.Name, _ = m["name"].(string)
	tones := func(k string) (out []string) {
		l, _ := m[k].([]any)
		for _, v := range l {
			if s, _ := v.(string); placeTone.MatchString(s) {
				out = append(out, strings.ToLower(s))
			}
		}
		return out
	}
	p.Dark, p.Light = tones("dark"), tones("light")
	if p.Name == "" || len(p.Name) > 24 || len(p.Dark) != 5 || len(p.Light) != 5 {
		return nil
	}
	if a, _ := m["accents"].(map[string]any); len(a) <= 8 {
		for from, v := range a {
			if to, _ := v.(string); placeTone.MatchString(from) && placeTone.MatchString(to) {
				p.Accents = append(p.Accents, [2]string{strings.ToLower(from), strings.ToLower(to)})
			}
		}
		slices.SortFunc(p.Accents, func(x, y [2]string) int { return strings.Compare(x[0], y[0]) })
	}
	return p
}

// placeLook: the instrument's, where its screen file has one
func (s *overrideSet) placeLook() *stripsPlace {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.themeSpec == nil || s.failed != "" || s.off {
		return nil
	}
	return placeFrom(s.themeSpec)
}

// stripView: of the player's choice what the instrument has, each once (an update may have taken one away; one that it
// brought is not shown until it is chosen); nothing left, or nothing chosen: the maker's view
func stripView(choice []string, comps []stripsComp, maker []string) []string {
	var out []string
	for _, id := range choice {
		if !slices.Contains(out, id) && slices.ContainsFunc(comps, func(c stripsComp) bool { return c.ID == id }) {
			out = append(out, id)
		}
	}
	if len(out) == 0 {
		return append([]string{}, maker...)
	}
	return out
}

// stripsDocOf: d's doc, read through u, a view on it. Caller holds u.mu.
func (h *Host) stripsDocOf(d *device, u *surface) *stripsDoc {
	p, cm, _ := u.currentBank()
	if cm == nil {
		return nil
	}
	doc := &stripsDoc{OK: true, Module: d.c.module, Name: p.Name, Comps: []stripsComp{}, Maker: []string{}}
	set := u.ov.get(u.h.modulesDir, p.Module)
	doc.Head = headOf(set, cm)
	doc.Place = set.placeLook()
	for _, c := range stripComps(cm, p.Name) {
		q := stripsComp{ID: stripID(c.id), Label: c.label}
		keys := map[string]bool{}
		for _, t := range u.stripTabs(p, cm, c) {
			if t.label != c.label && !slices.Contains(q.Names, t.label) {
				q.Names = append(q.Names, t.label)
			}
			if t.seg != "" {
				q.Segments++
			} else {
				q.Pages++
			}
			for _, k := range t.keys {
				if k != "" && cm.Params[k] != nil {
					keys[k] = true
				}
			}
		}
		q.Controls = len(keys)
		if oc := set.compartment(c.id); oc != nil {
			q.Group = oc.group
			if oc.shown {
				doc.Maker = append(doc.Maker, q.ID)
			}
		}
		doc.Comps = append(doc.Comps, q)
	}
	if slices.ContainsFunc(doc.Comps, func(c stripsComp) bool { return c.Group != "" }) {
		for i := range doc.Comps { // (one its maker put under no heading does not stand under another's)
			if doc.Comps[i].Group == "" {
				doc.Comps[i].Group = "Others"
			}
		}
	}
	if len(doc.Maker) == 0 && len(doc.Comps) > 0 {
		doc.Maker = append(doc.Maker, doc.Comps[0].ID)
	}
	doc.View = stripView(h.stripChoice(d.c.module), doc.Comps, doc.Maker)
	return doc
}

// stripsDoc: d's doc, read through a view it has (none: its window's)
func (h *Host) stripsDoc(d *device) *stripsDoc {
	var u *surface
	if l := d.win.Load(); l != nil && len(*l) > 0 {
		u = (*l)[0].u
	} else {
		u = h.winViewFor(d).u
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	return h.stripsDocOf(d, u)
}

// stripsSaid: every window of a device of module is told what is shown now
func (h *Host) stripsSaid(module string) {
	h.stripSay.Lock()
	defer h.stripSay.Unlock()
	h.winMu.Lock()
	var ws []*winView
	for k, w := range h.wins {
		if k.d.c.module == module {
			ws = append(ws, w)
		}
	}
	h.winMu.Unlock()
	docs, views := map[*device][]byte{}, map[*device][]string{}
	for _, w := range ws {
		if docs[w.d] == nil {
			doc := h.stripsDoc(w.d)
			if doc == nil {
				continue
			}
			docs[w.d], _ = json.Marshal(doc)
			views[w.d] = doc.View
		}
		w.sayStrips(docs[w.d])
		w.u.mu.Lock()
		w.u.strip.shown = views[w.d]
		w.u.mu.Unlock()
		w.u.wake()
	}
}

// stripsRead: a test's, between the doc read and said
var stripsRead func()

// stripsLook: w's pages have the doc as it is now. Read and said in one hold with stripsSaid (stripSay): a strip that
// joined as its player chose another set read the doc from before and said it after the new one, and the press was
// undone on the page (2026-12-22)
func (h *Host) stripsLook(w *winView) {
	if w.u.look != lookStrip {
		return // (the Push's look: one window, every page of it)
	}
	h.stripSay.Lock()
	defer h.stripSay.Unlock()
	w.u.mu.Lock()
	doc := h.stripsDocOf(w.d, w.u)
	if doc != nil {
		w.u.strip.shown = doc.View
	}
	w.u.mu.Unlock()
	if stripsRead != nil {
		stripsRead()
	}
	if doc != nil {
		raw, _ := json.Marshal(doc)
		w.sayStrips(raw)
	}
}

// sayStrips: the doc to every page at this view, if it is not the one they have
func (w *winView) sayStrips(doc []byte) {
	if doc == nil {
		return
	}
	w.mu.Lock()
	changed := string(doc) != string(w.strips)
	w.strips = doc
	if changed {
		for s := range w.subs {
			select {
			case s.ch <- winMsg{"strips", doc}:
			default: // (behind: the next change, or its page's own asking)
			}
		}
	}
	w.mu.Unlock()
	if changed {
		w.u.dirty.Store(true) // (its map: which others are shown)
	}
}

// ---- a strip that stays in its compartment -------------------------------------------------

// stripHome: the view goes to its own compartment, on the tab it had last there (the device keeps it). Caller holds u.mu.
func (u *surface) stripHome() {
	if u.only == "" {
		return
	}
	p, cm, _ := u.currentBank()
	if cm == nil {
		return
	}
	for i, c := range stripComps(cm, p.Name) {
		if stripID(c.id) != u.only {
			continue
		}
		if slices.Contains(c.banks, u.bank) {
			return
		}
		u.leaveSegments()
		u.bank = c.banks[0]
		u.strip.comp, u.strip.tabs = i, u.stripTabs(p, cm, c)
		at := 0
		if u.win != nil {
			if v, ok := u.win.stripTab.Load(u.only); ok {
				at = min(v.(int), len(u.strip.tabs)-1)
			}
		}
		u.stripGo(at)
		return
	}
}

// shownStrips: the compartments the instrument's strips show, for the maps. Caller holds u.mu.
func (u *surface) shownStrips() []string {
	if u.only == "" || u.win == nil || u.h == nil {
		return nil
	}
	return u.strip.shown
}

// stripSwap: another compartment in this strip's place: the one a step away (id ""), or this one; those another strip
// shows are passed over. Caller holds u.mu.
func (u *surface) stripSwap(step int, id string) {
	d, h, own := u.win, u.h, u.only
	if d == nil || h == nil {
		return
	}
	go func() { // (what is shown is said to every window of the instrument, this one too)
		doc := h.stripsDoc(d)
		if doc == nil {
			return
		}
		if to := stripNext(doc, own, step, id); to != "" {
			v := slices.Clone(doc.View)
			v[slices.Index(v, own)] = to
			h.setStripChoice(doc.Module, v) //nolint:errcheck // (said again as it stands: the strip stays)
		}
	}()
}

// stripNext: what comes in own's place ("": nothing: every other one is shown)
func stripNext(doc *stripsDoc, own string, step int, id string) string {
	if !slices.Contains(doc.View, own) {
		return ""
	}
	n := len(doc.Comps)
	at := slices.IndexFunc(doc.Comps, func(c stripsComp) bool { return c.ID == own })
	if id != "" {
		if slices.Contains(doc.View, id) || !slices.ContainsFunc(doc.Comps, func(c stripsComp) bool { return c.ID == id }) {
			return ""
		}
		return id
	}
	for k := 1; k < n; k++ {
		if c := doc.Comps[((at+step*k)%n+n)%n].ID; !slices.Contains(doc.View, c) {
			return c
		}
	}
	return ""
}

// ---- the calls -------------------------------------------------------------------------------

// stripPictures: every compartment of d as it looks now, drawn once
func (h *Host) stripPictures(d *device) map[string]json.RawMessage {
	u := h.winSurface(d, "")
	out := map[string]json.RawMessage{}
	u.mu.Lock()
	defer u.mu.Unlock()
	p, cm, _ := u.currentBank()
	if cm == nil {
		return out
	}
	u.look = lookStrip
	for i, c := range stripComps(cm, p.Name) {
		u.stripSync(p, cm)
		u.stripToComp(i)
		u.strip.shown = nil
		u.render(0)
		if u.lastOps != nil {
			out[stripID(c.id)] = opFrame(u.lastOps, newOpHave())
		}
	}
	return out
}

func (h *Host) stripRoutes(mux *http.ServeMux) {
	h.stripStreamRoutes(mux)
	mux.HandleFunc("GET /api/devices/{n}/strips", func(w http.ResponseWriter, r *http.Request) {
		d, ok := h.deviceFromPath(w, r)
		if !ok {
			return
		}
		doc := h.stripsDoc(d)
		if doc == nil {
			fail(w, 409, "this device has no controls yet")
			return
		}
		writeJSON(w, 200, doc)
	})
	mux.HandleFunc("POST /api/devices/{n}/strips", func(w http.ResponseWriter, r *http.Request) {
		d, ok := h.deviceFromPath(w, r)
		if !ok {
			return
		}
		var in struct {
			View *[]string `json:"view"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&in) != nil || in.View == nil {
			fail(w, 400, "body must be {\"view\": [ids]}")
			return
		}
		doc := h.stripsDoc(d)
		if doc == nil {
			fail(w, 409, "this device has no controls yet")
			return
		}
		want := *in.View
		if len(want) > 0 {
			want = stripView(want, doc.Comps, nil)
			if len(want) == 0 {
				fail(w, 400, "none of these is a compartment of %s", doc.Name)
				return
			}
		}
		if slices.Equal(want, doc.Maker) {
			want = nil // (the maker's view, however it was come to: it follows the maker from here on)
		}
		if err := h.setStripChoice(doc.Module, want); err != nil {
			fail(w, 500, "could not be kept: %v", err)
			return
		}
		writeJSON(w, 200, h.stripsDoc(d))
	})
	mux.HandleFunc("GET /api/devices/{n}/strips/pictures", func(w http.ResponseWriter, r *http.Request) {
		d, ok := h.deviceFromPath(w, r)
		if !ok {
			return
		}
		writeJSON(w, 200, h.stripPictures(d))
	})
}
