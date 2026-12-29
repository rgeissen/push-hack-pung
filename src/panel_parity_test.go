//go:build linux

package main

// panel_parity_test.go: the Push's half of the panel runtime's test
// (docs/PUNG-MACOS.md, "The same, as a test"). web/panel.js runs a module's
// screen file in a browser and draws it on a canvas; this writes, for every
// shipped screen, the picture Pung's own renderer draws and exactly what the
// browser needs to draw it again: the screen file, which of its screens, and
// the v the screen function was given. scripts/panel-parity.py draws each
// with panel.js in a browser engine and compares.
//
//	PUNG_PANEL_PARITY=<out dir>   where the cases go (off unless set)
//	PUNG_PANEL_ONLY=dexed,xenia   optional: only these modules (and "kit")
//
// Three sets of cases:
//
//	kit    a screen file of this test's own that makes every g.* call in the
//	       ways the shipped screens do not (g.knobs: no shipped screen calls
//	       it), once without a theme and once with one
//	fake   every shipped screen with made-up values, as
//	       TestShippedOverlaysDraw draws them: plain, a knob touched, every
//	       value modulated, segment mode, and with a note sounding
//	real   every page of every shipped module with its real parameters and a
//	       sound of its own, as TestCardShots reads them (scripts/screens)
//
// And sets.json: what every screen file registered (its compartments, pages,
// segments, widgets, theme) and how it reads values and names encoders
// (push.display, push.short), for the browser's load to be held to.
//
// A session is one loaded screen file: its cases are drawn in order, because
// g.layer keeps pictures from one draw to the next.

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/dop251/goja"
	"github.com/federico-pepe/ableton-push-hack/core/gfx/text"
	"github.com/federico-pepe/ableton-push-hack/core/push3"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// parityT: the time every screen is given (a screen that reads it moves).
const parityT = 100.25

type parityCase struct {
	Name        string            `json:"name"`
	Session     string            `json:"session"`
	Module      string            `json:"module"`
	Source      string            `json:"source"` // the screen file: under the repository, or under the out dir (the kit)
	Kind        string            `json:"kind"`   // panel (960 x 160), band (952 x 86), widget (120 a key x 86)
	Compartment string            `json:"compartment,omitempty"`
	Page        int               `json:"page"`   // the compartment's page shown (-1: none)
	Widget      int               `json:"widget"` // which push.widget (-1: none)
	W           int               `json:"w"`
	H           int               `json:"h"`
	Slot        string            `json:"slot"`    // the slot's colour
	T           float64           `json:"t"`       // the time handed to the screen
	Touched     string            `json:"touched"` // (also v.$touched)
	Keys        []string          `json:"keys"`    // the keys the screen was given
	V           json.RawMessage   `json:"v"`       // the v the screen function got, as JSON.stringify writes it
	Live        map[string]any    `json:"live,omitempty"`
	Segments    map[string][4]int `json:"segments,omitempty"` // where g.segment put segments this frame
	PNG         string            `json:"png"`
}

type parityRig struct {
	t     *testing.T
	out   string
	repo  string
	names []string
	sets  []paritySet
	n     int
}

var parityUnsafe = strings.NewReplacer("/", "-", " ", "-", ":", "-", "|", "-")

// shot draws one screen with Pung's renderer and writes its picture and its case.
func (r *parityRig) shot(set *overrideSet, c parityCase, pl placement, vals map[string]ovValue, touched string, sc color.NRGBA) {
	pl.said = &picSaid{}
	r.t.Helper()
	vm := set.vm
	inner := pl.w.draw
	var got string
	ran := false
	w := *pl.w
	w.draw = func(this goja.Value, args ...goja.Value) (goja.Value, error) {
		// the v as the screen gets it, before the screen can write into it
		str, _ := goja.AssertFunction(vm.Get("JSON").ToObject(vm).Get("stringify"))
		s, err := str(goja.Undefined(), args[1])
		if err != nil {
			return nil, err
		}
		got = s.String()
		clock := vm.NewObject()
		clock.Set("valueOf", func() float64 { return parityT })             //nolint:errcheck
		clock.Set("toString", func() string { return fmt.Sprint(parityT) }) //nolint:errcheck
		res, err := inner(this, args[0], args[1], clock)
		ran = err == nil
		return res, err
	}
	pl.w = &w
	pl.offline = true // as a web render: this machine's timing says nothing about a screen
	var img *image.NRGBA
	for try := 0; try < 4 && !ran; try++ {
		set.mu.Lock()
		set.kept = nil // every case runs the script
		set.mu.Unlock()
		img = image.NewNRGBA(image.Rect(0, 0, scrW, scrH))
		if !set.render(img, pl, vals, touched, sc) {
			if strings.Contains(set.failed, "draw took") { // slow under emulation: not the screen's doing
				set.failed, set.overruns = "", nil
				continue
			}
			r.t.Errorf("%s: %s", c.Name, set.failed)
			set.failed = ""
			return
		}
	}
	if !ran {
		r.t.Errorf("%s: the screen did not run through", c.Name)
		return
	}
	c.W, c.H = pl.span*colW-8, ovHeight
	frame := image.Rect(pl.col*colW+4, ovTop, pl.col*colW+4+c.W, ovTop+ovHeight)
	if pl.full {
		c.W, c.H = scrW, scrH
		frame = img.Bounds()
		c.Segments = pl.said.segs
	}
	r.n++
	c.Name = fmt.Sprintf("%04d-%s", r.n, parityUnsafe.Replace(c.Name))
	c.PNG = c.Name + ".png"
	c.Slot = fmt.Sprintf("#%02x%02x%02x", sc.R, sc.G, sc.B)
	c.T, c.Touched, c.Keys, c.V = parityT, touched, pl.w.keys, json.RawMessage(got)
	f, err := os.Create(filepath.Join(r.out, c.PNG))
	if err != nil {
		r.t.Fatal(err)
	}
	png.Encode(f, img.SubImage(frame)) //nolint:errcheck
	f.Close()
	raw, _ := json.Marshal(c)
	if err := os.WriteFile(filepath.Join(r.out, c.Name+".json"), raw, 0o644); err != nil {
		r.t.Fatal(err)
	}
	r.names = append(r.names, c.Name)
}

// source: a screen file's path as a case names it.
func (r *parityRig) source(path string) string {
	for _, base := range []string{r.repo, r.out} {
		if rel, err := filepath.Rel(base, path); err == nil && !strings.HasPrefix(rel, "..") {
			return rel
		}
	}
	return path
}

// parityLive: a sound for the pictures a draw registered with the session:
// two notes on every envelope (one held, one let go), every LFO running and
// just restarted, a spectrum. What the browser is given of it is the frame
// as Pung's page gets it (webFrame), each picture under its own name.
func parityLive(ls *liveSession, prefix string) (liveOut, map[string]any) {
	out := liveOut{Seq: 1, Active: true, Envs: map[string]*envLive{}, LFOs: map[string]*lfoLive{}}
	envs, lfos := map[string]any{}, map[string]any{}
	doc := map[string]any{"active": true, "envs": envs, "lfos": lfos}
	secs := []float64{0.4, 0.3, 0.5, 0.6, 0.4, 0.3, 0.5, 0.6, 0.4, 0.3, 0.5, 0.6}
	row := func(v envVoice) []float64 { return append([]float64{v.Age, v.Off, v.Vel}, v.T...) }
	for key, pic := range ls.pics {
		name := strings.TrimPrefix(key, prefix+"/")
		switch pic.g.kind {
		case "env":
			vs := []envVoice{{Age: 0.5, Off: -1, Vel: 0.8, T: secs}, {Age: 1.9, Off: 0.25, Vel: 0.4, T: secs}}
			out.Envs[key] = &envLive{Source: "test", Voices: vs, Retrig: 0.6}
			envs[name] = map[string]any{"v": [][]float64{row(vs[0]), row(vs[1])}, "rt": 0.6}
		case "lfo":
			tr := []float64{1.17, 1.22, 1.27, 1.32, 1.37}
			out.LFOs[key] = &lfoLive{Phase: 1.37, Trail: tr, Restart: 0.5}
			lfos[name] = map[string]any{"ph": 1.37, "tr": tr, "rs": 0.5}
		case "filter":
			if out.Spec == nil {
				for i := 0; i < liveSpecCols; i++ {
					x := float64(i) / liveSpecCols
					out.Spec = append(out.Spec, math.Round(-78+52*math.Exp(-(x-0.3)*(x-0.3)*40)+8*math.Sin(x*40)))
				}
				doc["spec"] = out.Spec
			}
		}
	}
	return out, doc
}

// screens draws every screen of a loaded screen file with the values vals
// makes up: each compartment's screen plain, with a knob touched, with
// every value modulated, in segment mode, and with a note sounding; each
// page's own screen; each widget. With pages, on every page of a compartment
// (the kit's screens draw another picture on each).
func (r *parityRig) screens(set *overrideSet, id, session string, vals func([]string) map[string]ovValue, pages bool) {
	sc := slotColor(0)
	th := set.theme(sc)
	src := r.source(set.source)
	knobsOf := func(c *ovCompartment, pg int) []string {
		knobs := make([]string, 8)
		if pg < len(c.pages) {
			copy(knobs, c.pages[pg].keys)
		} else {
			copy(knobs, c.keys)
		}
		return knobs
	}
	for _, c := range set.compartments {
		if c.screen == nil {
			continue
		}
		kind, pal := "band", th
		if c.takeover {
			kind, pal = "panel", nil // a front panel draws itself: no theme
		}
		labels := []string{"ONE", "TWO"}
		if pages && len(c.pages) > 0 {
			labels = nil
			for _, p := range c.pages {
				labels = append(labels, p.label)
			}
		}
		base := func(pg int) (parityCase, map[string]any, placement) {
			info := map[string]any{"$knobs": knobsOf(c, pg), "$pages": labels, "$page": pg, "$name": "X", "$track": "1-X",
				"$segmode": "", "$segment": "", "$segments": segList(c)}
			if c.drawsTabs { // the lower buttons, as Pung maps them
				tabs := make([]string, 8)
				copy(tabs, labels)
				if len(labels) < 8 {
					tabs[7] = ">"
				}
				info["$tabs"], info["$tab"] = tabs, pg
			}
			scr, keys := c.screen, c.screenKeys()
			if !c.takeover { // a band: the page's own screen where it has one, as the view chooses
				scr, keys = c.pageScreen(pg)
			}
			return parityCase{Session: session, Module: id, Source: src, Kind: kind, Compartment: c.id, Page: pg, Widget: -1},
				info, placement{w: &ovWidget{keys: keys, draw: scr}, col: 0, span: 8, full: c.takeover, info: info, pal: pal}
		}
		np := 1
		if pages && len(c.pages) > 0 {
			np = len(c.pages)
		}
		for pg := 0; pg < np; pg++ {
			for _, touched := range []string{"", knobsOf(c, pg)[0]} {
				pc, _, pl := base(pg)
				pc.Name = fmt.Sprintf("%s-%s-p%d-%t", session, c.id, pg, touched != "")
				r.shot(set, pc, pl, vals(pl.w.keys), touched, sc)
			}
		}
		{ // every value moved by modulation (livemod.go: v[key].now)
			pc, _, pl := base(0)
			pc.Name = fmt.Sprintf("%s-%s-mod", session, c.id)
			mv := vals(pl.w.keys)
			for k, e := range mv {
				e.Now, e.HasNow = math.Mod(e.Frac+0.37, 1), true
				mv[k] = e
			}
			r.shot(set, pc, pl, mv, "", sc)
		}
		// segment mode (segments.go): choosing one, then each
		tabs := make([]string, 8)
		for i, sg := range c.segments {
			tabs[i] = sg.label
		}
		for i := -1; i < len(c.segments) && len(c.segments) > 0; i++ {
			pc, info, pl := base(0)
			info["$segmode"], info["$tabs"], info["$tab"] = "select", tabs, i
			pc.Name = fmt.Sprintf("%s-%s-segments", session, c.id)
			if i >= 0 {
				knobs := make([]string, 8)
				copy(knobs, c.segments[i].keys)
				info["$segmode"], info["$segment"], info["$knobs"] = "segment", c.segments[i].id, knobs
				pc.Name = fmt.Sprintf("%s-%s-segment-%s", session, c.id, c.segments[i].id)
			}
			r.shot(set, pc, pl, vals(pl.w.keys), info["$knobs"].([]string)[0], sc)
		}
		{ // a note sounding: the first draw registers the pictures, the second draws them moving
			pc, _, pl := base(0)
			pc.Name = fmt.Sprintf("%s-%s-live", session, c.id)
			ls := &liveSession{slot: &Slot{}, pics: map[string]*livePic{}, subs: map[chan []byte]bool{}}
			pl.live, pl.liveKey = ls, "t"
			img := image.NewNRGBA(image.Rect(0, 0, scrW, scrH))
			set.kept = nil
			if set.render(img, pl, vals(pl.w.keys), "", sc) && len(ls.pics) > 0 {
				pl.liveOut, pc.Live = parityLive(ls, "t")
				r.shot(set, pc, pl, vals(pl.w.keys), "", sc)
			}
			set.failed, set.overruns = "", nil
		}
	}
	// a page's own screen, as the default view draws it (a band)
	for _, c := range set.compartments {
		for pi, pg := range c.pages {
			if pg.screen == nil {
				continue
			}
			scr, keys := c.pageScreen(pi)
			for _, touched := range []string{"", pg.keys[0]} {
				pc := parityCase{Session: session, Module: id, Source: src, Kind: "band", Compartment: c.id, Page: pi, Widget: -1}
				pc.Name = fmt.Sprintf("%s-%s-page%d-%t", session, c.id, pi, touched != "")
				pl := placement{w: &ovWidget{keys: keys, draw: scr}, col: 0, span: 8, info: map[string]any{"$knobs": pg.keys, "$page": pi}, pal: th}
				r.shot(set, pc, pl, vals(keys), touched, sc)
			}
		}
	}
	for wi, w := range set.widgets {
		for _, touched := range []string{"", w.keys[0], w.keys[len(w.keys)-1]} {
			pc := parityCase{Session: session, Module: id, Source: src, Kind: "widget", Page: -1, Widget: wi}
			pc.Name = fmt.Sprintf("%s-widget%d-%s", session, wi, touched)
			pl := placement{w: w, col: 0, span: len(w.keys), info: map[string]any{"$live": map[string]any{"known": false}}, pal: th}
			r.shot(set, pc, pl, vals(w.keys), touched, sc)
		}
	}
}

// paritySet: what a screen file registered, as Pung read it (sets.json): the
// browser's load must read the same. Display and Short: how the file writes
// some raw values and names its encoders (push.display, push.short), key by key.
type paritySet struct {
	Module       string                          `json:"module"`
	Source       string                          `json:"source"`
	Compartments []map[string]any                `json:"compartments"`
	Widgets      [][]string                      `json:"widgets"`
	Unused       []string                        `json:"unused"`
	Theme        map[string]any                  `json:"theme"`
	Display      map[string]map[string][2]string `json:"display,omitempty"` // key -> raw -> value, unit (none: Pung's own)
	Short        map[string]string               `json:"short,omitempty"`   // key -> name (none: the module's)
	Raws         []string                        `json:"raws"`
}

// parityRaws: the raw values every key's reading is asked for (values a
// parameter of 0..1 has, and one that is no number)
var parityRaws = []string{"0", "0.25", "0.5", "1", "x"}

func (r *parityRig) record(set *overrideSet, id string) {
	strs := func(l []string) []string { return append([]string{}, l...) }
	ps := paritySet{Module: id, Source: r.source(set.source), Widgets: [][]string{}, Unused: []string{}, Theme: set.themeSpec,
		Compartments: []map[string]any{}, Display: map[string]map[string][2]string{}, Short: map[string]string{}, Raws: parityRaws}
	keys := map[string]bool{}
	for _, c := range set.compartments {
		pages, segs, assign := []map[string]any{}, []map[string]any{}, []map[string]any{}
		for _, p := range c.pages {
			pages = append(pages, map[string]any{"label": p.label, "keys": strs(p.keys), "screen": p.screen != nil})
		}
		for _, sg := range c.segments {
			segs = append(segs, map[string]any{"id": sg.id, "label": sg.label, "rect": sg.rect, "keys": strs(sg.keys), "assign": strs(sg.assign)})
		}
		for _, a := range c.assignPages {
			assign = append(assign, map[string]any{"label": a.name, "keys": strs(a.keys)})
		}
		ps.Compartments = append(ps.Compartments, map[string]any{"id": c.id, "label": c.label, "keys": strs(c.keys), "frontPanel": c.takeover,
			"screen": c.screen != nil, "drawsTabs": c.drawsTabs, "drawsSegments": c.drawsSegments, "pages": pages, "segments": segs,
			"extraKeys": strs(c.extraKeys), "liveKeys": strs(c.liveKeys), "wheel": c.wheel, "wheelPress": c.wheelPress, "assignPages": assign,
			"screenKeys": strs(c.screenKeys())})
		for _, k := range c.screenKeys() {
			keys[k] = true
		}
	}
	for _, w := range set.widgets {
		ps.Widgets = append(ps.Widgets, strs(w.keys))
		for _, k := range w.keys {
			keys[k] = true
		}
	}
	for k := range set.unused {
		ps.Unused = append(ps.Unused, k)
	}
	sort.Strings(ps.Unused)
	for k := range keys {
		if k == "" {
			continue
		}
		for _, raw := range parityRaws {
			if v, u, ok := overlayDisplay(id, k, raw); ok {
				if ps.Display[k] == nil {
					ps.Display[k] = map[string][2]string{}
				}
				ps.Display[k][raw] = [2]string{v, u}
			}
		}
		if n, ok := overlayShort(id, k, "Name"); ok {
			ps.Short[k] = n
		}
	}
	r.sets = append(r.sets, ps)
}

// loadSet: a module's screen file, loaded as Pung loads it.
func (r *parityRig) loadSet(ovDir, id string) *overrideSet {
	root := r.t.TempDir()
	dir := filepath.Join(root, "sound_generators", id)
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "module.json"), []byte(`{"id":"`+id+`","component_type":"sound_generator"}`), 0o644)
	set := newOverrides(ovDir).get(root, id)
	if set == nil || set.failed != "" {
		r.t.Errorf("%s: %+v", id, set)
		return nil
	}
	return set
}

// real: every page of a shipped module as the open device shows it, with
// the module's real parameters and a sound of its own (TestCardShots'
// inputs): a front panel on each of its pages, with a knob touched, and in
// segment mode; a band screen; widgets.
func (r *parityRig) real(ovDir, id string, v screenVerdict) {
	vals := map[string]string{}
	for k, x := range v.Probe.Initial {
		vals[k] = x
	}
	if raw, err := os.ReadFile(filepath.Join(cardShotDir, "values", id+".json")); err == nil {
		json.Unmarshal(raw, &vals) //nolint:errcheck
	}
	if cardShotEmulators[id] {
		cm := buildMeta(id, func(k string) (string, bool) { s, ok := v.Probe.Meta[k]; return s, ok })
		for k, x := range neutralValues(cm) {
			if _, ok := vals[k]; !ok {
				vals[k] = x
			}
		}
	}
	g := openGallery(r.t, ovDir, id, v.Probe, vals)
	if g == nil || g.set == nil {
		return
	}
	u, set := g.u, g.set
	session, src := "real-"+id, r.source(set.source)
	sc := slotColor(u.slot)
	th := set.theme(sc)
	segDone := map[string]bool{}
	for b := range g.cm.Banks {
		u.setBank(b)
		g.put()
		p, cm, bk := u.currentBank()
		if cm == nil || bk == nil {
			continue
		}
		comp := set.compartment(bk.Compartment)
		screen, skeys := comp.pageScreen(bk.Page)
		switch {
		case comp != nil && comp.takeover:
			keys := comp.screenKeys()
			mk := func(name string) (parityCase, map[string]any, placement) {
				info := u.takeoverInfo(p, cm, bk, comp)
				return parityCase{Name: fmt.Sprintf("%s-%02d-%s", session, b, name), Session: session, Module: id, Source: src, Kind: "panel",
						Compartment: comp.id, Page: bk.Page, Widget: -1}, info,
					placement{w: &ovWidget{keys: keys, draw: comp.screen}, full: true, info: info}
			}
			pc, _, pl := mk("panel")
			r.shot(set, pc, pl, u.ovValues(p, cm, keys), "", sc)
			if len(bk.Keys) > 0 && bk.Keys[0] != "" {
				pc, _, pl = mk("touched")
				r.shot(set, pc, pl, u.ovValues(p, cm, keys), bk.Keys[0], sc)
			}
			if len(comp.segments) == 0 || segDone[comp.id] {
				continue
			}
			segDone[comp.id] = true
			tabs := make([]string, 8)
			for i, sg := range comp.segments {
				tabs[i] = sg.label
			}
			for i := -1; i < len(comp.segments); i++ { // as applySegInfo tells the panel
				pc, info, pl := mk("segments")
				info["$segmode"], info["$tabs"], info["$tab"] = segSelect, tabs, i
				touched := ""
				if i >= 0 {
					knobs := make([]string, 8)
					copy(knobs, comp.segments[i].keys)
					info["$segmode"], info["$segment"], info["$knobs"] = segSegment, comp.segments[i].id, knobs
					pc.Name = fmt.Sprintf("%s-%02d-segment-%s", session, b, comp.segments[i].id)
					touched = knobs[0]
				}
				r.shot(set, pc, pl, u.ovValues(p, cm, keys), touched, sc)
			}
		case screen != nil:
			pc := parityCase{Name: fmt.Sprintf("%s-%02d-band", session, b), Session: session, Module: id, Source: src, Kind: "band",
				Compartment: comp.id, Page: bk.Page, Widget: -1}
			pl := placement{w: &ovWidget{keys: skeys, draw: screen}, col: 0, span: 8, info: u.takeoverInfo(p, cm, bk, comp), pal: th}
			touched := ""
			if b%2 == 1 && len(bk.Keys) > 0 { // every other page with its first knob under a finger
				touched = bk.Keys[0]
			}
			r.shot(set, pc, pl, u.ovValues(p, cm, skeys), touched, sc)
		default:
			for _, pl := range set.place(bk.Keys) {
				wi := -1
				for i, w := range set.widgets {
					if w == pl.w {
						wi = i
					}
				}
				pc := parityCase{Name: fmt.Sprintf("%s-%02d-widget%d", session, b, wi), Session: session, Module: id, Source: src, Kind: "widget",
					Page: -1, Widget: wi}
				pl.info, pl.pal = map[string]any{"$live": u.liveInfo()}, th
				r.shot(set, pc, pl, u.ovValues(p, cm, pl.w.keys), "", sc)
			}
		}
	}
}

func TestPanelParity(t *testing.T) {
	out := os.Getenv("PUNG_PANEL_PARITY")
	if out == "" {
		t.Skip("PUNG_PANEL_PARITY not set")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	old, _ := filepath.Glob(filepath.Join(out, "[0-9][0-9][0-9][0-9]-*"))
	for _, f := range old { // a run's cases are numbered: none of an earlier run's stay
		os.Remove(f)
	}
	initFaces()
	repo, _ := filepath.Abs("..")
	r := &parityRig{t: t, out: out, repo: repo}
	only := map[string]bool{}
	for _, id := range strings.Split(os.Getenv("PUNG_PANEL_ONLY"), ",") {
		if id != "" {
			only[id] = true
		}
	}
	want := func(id string) bool { return len(only) == 0 || only[id] }

	raw, _ := json.MarshalIndent(parityTables(), "", " ")
	if err := os.WriteFile(filepath.Join(out, "tables.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}

	// the kit: without a theme (Pung's own colours on its band screens), and with one
	if want("kit") {
		for _, k := range []struct{ id, theme string }{{"paritykit", ""}, {"paritykit-themed", parityKitTheme}} {
			kitDir := filepath.Join(out, "kit")
			os.MkdirAll(filepath.Join(kitDir, k.id), 0o755)
			os.WriteFile(filepath.Join(kitDir, k.id, "push_ui.js"), []byte(k.theme+parityKit), 0o644)
			if set := r.loadSet(kitDir, k.id); set != nil {
				r.record(set, k.id)
				r.screens(set, k.id, "kit-"+k.id, parityKitValues, true)
			}
		}
	}

	type mod struct{ dir, id string }
	var mods []mod
	for _, rel := range []string{"../overrides", "../native"} {
		ovDir, _ := filepath.Abs(rel)
		ents, _ := os.ReadDir(ovDir)
		for _, e := range ents {
			if _, err := os.Stat(filepath.Join(ovDir, e.Name(), "push_ui.js")); err == nil && e.IsDir() && want(e.Name()) {
				mods = append(mods, mod{ovDir, e.Name()})
			}
		}
	}
	// made-up values, as TestShippedOverlaysDraw has them
	fake := func(keys []string) map[string]ovValue {
		m := map[string]ovValue{}
		for i, k := range keys {
			if k == "" { // (an empty column has no value: ovValuesOf)
				continue
			}
			f := 0.15 + 0.17*float64(i%5)
			m[k] = ovValue{Value: fmt.Sprint(f), Display: fmt.Sprintf("%.0f", f*100), Name: k, Frac: f, Known: true}
		}
		return m
	}
	for _, m := range mods {
		if set := r.loadSet(m.dir, m.id); set != nil {
			r.record(set, m.id)
			r.screens(set, m.id, "fake-"+m.id, fake, false)
		}
	}
	// the modules' real parameters and sounds
	probes := cardShotProbes(t)
	screenMu.Lock()
	screenResults = probes
	screenMu.Unlock()
	for _, m := range mods {
		if v, ok := probes[m.id]; ok && v.Probe != nil {
			r.real(m.dir, m.id, v)
		} else {
			t.Logf("%s: no probe record (scripts/screens/probes.json): made-up values only", m.id)
		}
	}

	raw, _ = json.Marshal(r.names)
	if err := os.WriteFile(filepath.Join(out, "index.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(r.sets)
	if err := os.WriteFile(filepath.Join(out, "sets.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d cases in %s", len(r.names), out)
}

// parityTables: what panel.js carries of Pung's renderer as tables: the
// label face's glyphs (Tamzen 7x13, drawn as text.Draw draws them), the
// value face's outlines and advances (Go Regular at 16 and 13), the Push
// palette's names, and texts measured and fitted, for the browser to check
// its own tables and its fitting against.
func parityTables() map[string]any {
	// the label face: each character as text.Draw puts it, in a cell 9 wide
	// (one pixel either side of its 7) and 16 high, the baseline at row 12
	glyphs := map[string][]int{}
	soft := 0
	for c := 32; c < 127; c++ {
		img := image.NewNRGBA(image.Rect(0, 0, 9, 16))
		text.Draw(img, 1, 12, string(rune(c)), color.NRGBA{255, 255, 255, 255})
		rows := make([]int, 16)
		for y := 0; y < 16; y++ {
			for x := 0; x < 9; x++ {
				a := img.NRGBAAt(x, y).A
				if a >= 128 {
					rows[y] |= 1 << x
				}
				if a != 0 && a != 255 {
					soft++
				}
			}
		}
		glyphs[fmt.Sprint(c)] = rows
	}
	// the value face: Go Regular's outlines in font units (y down), and each
	// size's advances as the face has them (26.6 fixed point)
	f, err := sfnt.Parse(goregular.TTF)
	if err != nil {
		panic(err)
	}
	var buf sfnt.Buffer
	em := f.UnitsPerEm()
	paths := map[string]string{}
	for c := 32; c < 127; c++ {
		idx, _ := f.GlyphIndex(&buf, rune(c))
		segs, err := f.LoadGlyph(&buf, idx, fixed.Int26_6(em), nil)
		if err != nil {
			panic(err)
		}
		var b strings.Builder
		for _, s := range segs {
			switch s.Op {
			case sfnt.SegmentOpMoveTo:
				fmt.Fprintf(&b, "M%d %d", s.Args[0].X, s.Args[0].Y)
			case sfnt.SegmentOpLineTo:
				fmt.Fprintf(&b, "L%d %d", s.Args[0].X, s.Args[0].Y)
			case sfnt.SegmentOpQuadTo:
				fmt.Fprintf(&b, "Q%d %d %d %d", s.Args[0].X, s.Args[0].Y, s.Args[1].X, s.Args[1].Y)
			case sfnt.SegmentOpCubeTo:
				fmt.Fprintf(&b, "C%d %d %d %d %d %d", s.Args[0].X, s.Args[0].Y, s.Args[1].X, s.Args[1].Y, s.Args[2].X, s.Args[2].Y)
			}
		}
		paths[fmt.Sprint(c)] = b.String()
	}
	faces := map[string]any{}
	for size, face := range map[int]font.Face{16: faceValue, 13: faceSmall} {
		adv := make([]int, 0, 95)
		kern := map[string]int{}
		for c := 32; c < 127; c++ {
			a, _ := face.GlyphAdvance(rune(c))
			adv = append(adv, int(a))
			for d := 32; d < 127; d++ {
				if k := face.Kern(rune(c), rune(d)); k != 0 {
					kern[string(rune(c))+string(rune(d))] = int(k)
				}
			}
		}
		faces[fmt.Sprint(size)] = map[string]any{"advance": adv, "kern": kern}
	}
	palette := map[string][3]int{}
	for name, idx := range push3.NamedColors {
		c := push3.ColorForIndex(idx).RGB
		palette[name] = [3]int{int(c.R), int(c.G), int(c.B)}
	}
	rgb := func(c color.NRGBA) [3]int { return [3]int{int(c.R), int(c.G), int(c.B)} }
	// texts measured and fitted by Pung's own code
	var fits []map[string]any
	for _, s := range []string{"", "A", "Cutoff", "RESONANCE", "Filter Env Amount", "-24000", "1500000", "12.5 kHz", "+7", "0.25",
		"Bank Sel + Prog Change", "il1|.,:;", "WAVETABLE POSITION", "a → b", "−12 dB", "±50 ct", "Grüße", "2.5", "999999", "-0.0001234",
		"On", "LP 24 dB", "1e6", "100%", "Sine", "3/16 T", strings.Repeat("W", 40)} {
		row := map[string]any{"s": s, "label": textWidth(s, nil), "value": textWidth(s, faceValue), "small": textWidth(s, faceSmall)}
		for _, w := range []int{0, 5, 12, 20, 28, 40, 56, 74, 104, 160} {
			fv, face := fitValue(s, w)
			size := 13
			if face == faceValue {
				size = 16
			}
			row[fmt.Sprint("fit", w)] = []any{fitLabel(s, w), fv, size}
		}
		fits = append(fits, row)
	}
	return map[string]any{
		"label":   map[string]any{"advance": 7, "glyphs": glyphs, "soft_pixels": soft},
		"value":   map[string]any{"em": int(em), "paths": paths, "faces": faces},
		"palette": palette,
		"colors": map[string][3]int{"fg": rgb(cFg), "dim": rgb(cDim), "faint": rgb(cFaint), "line": rgb(cLine), "mod": rgb(cMod),
			"warn": rgb(cWarn), "black": rgb(cBlack), "stageOff": rgb(cStageOff), "specFill": rgb(cSpecFill), "specLine": rgb(cSpecLine)},
		"fits": fits,
	}
}

// parityKitValues: the kit's parameters, as a module's would read.
func parityKitValues(keys []string) map[string]ovValue {
	num := func(name string, raw, lo, hi float64, unit string) ovValue {
		return ovValue{Value: fmt.Sprint(raw), Display: fmt.Sprint(raw), Unit: unit, Name: name, Frac: (raw - lo) / (hi - lo),
			Type: "float", Min: lo, Max: hi, Known: true}
	}
	enum := func(name, d string, frac float64) ovValue {
		return ovValue{Value: d, Display: d, Name: name, Frac: frac, Type: "enum", Known: true}
	}
	all := map[string]ovValue{
		"amp_attack": num("Amp Attack", 12, 0, 127, "ms"), "amp_decay": num("Amp Decay", 64, 0, 127, ""),
		"amp_sustain": num("Amp Sustain", 90, 0, 127, ""), "amp_release": num("Amp Release", 40, 0, 127, ""),
		"amp_hold": num("Amp Hold", 30, 0, 127, ""), "amp_delay": num("Amp Delay", 20, 0, 127, ""),
		"amp_sustain_time": num("Sustain Slope", 80, 0, 127, ""),
		"peg_rate1":        num("PEG R1", 70, 0, 99, ""), "peg_rate2": num("PEG R2", 40, 0, 99, ""),
		"peg_rate3": num("PEG R3", 55, 0, 99, ""), "peg_rate4": num("PEG R4", 60, 0, 99, ""),
		"peg_level1": num("PEG L1", 30, -50, 50, ""), "peg_level2": num("PEG L2", -20, -50, 50, ""),
		"peg_level3": num("PEG L3", 10, -50, 50, ""), "peg_level4": num("PEG L4", 0, -50, 50, ""),
		"env_time1": num("T1", 20, 0, 100, ""), "env_time2": num("T2", 50, 0, 100, ""), "env_time3": num("T3", 35, 0, 100, ""),
		"env_time4": num("T4", 70, 0, 100, ""), "env_level1": num("L1", 100, 0, 100, ""), "env_level2": num("L2", 60, 0, 100, ""),
		"env_level3": num("L3", 75, 0, 100, ""),
		"curve":      num("Curve", 3.5, -8, 8, ""),
		"cutoff":     num("Cutoff", 0.62, 0, 1, "Hz"), "resonance": num("Resonance", 0.4, 0, 1, ""),
		"filter_type": enum("Filter Type", "LP 24 dB", 0.2), "hp_type": enum("HP Type", "HP 12 dB", 0.4),
		"notch_type": enum("Notch", "Notch", 0.6), "off_type": enum("Off", "Off", 0), "odd_type": enum("Odd", "Comb +", 0.8),
		"num_type": enum("Num", "3", 0.3), "bp_type": enum("BP", "BandPass", 0.5), "lp6_type": enum("LP6", "LP 6 dB", 0.1),
		"lp18_type":  enum("LP18", "LP 18 dB", 0.15),
		"lfo1_shape": enum("LFO 1 Shape", "Sine", 0), "lfo1_rate": num("LFO 1 Rate", 0.3, 0, 1, "Hz"),
		"lfo2_shape": enum("LFO 2 Shape", "S&H", 0.5), "lfo2_rate": num("LFO 2 Rate", 0.8, 0, 1, ""),
		"lfo3_shape": enum("LFO 3 Shape", "Wobble 7", 0.9), "lfo3_rate": num("LFO 3 Rate", 0.1, 0, 1, ""),
		"tri_shape": enum("Tri", "Triangle", 0.1), "saw_shape": enum("Saw", "Saw Down", 0.2), "sq_shape": enum("Sq", "Square", 0.3),
		"smooth_shape": enum("Smooth", "Smooth Random", 0.4), "noise_shape": enum("Noise", "Noise", 0.5), "up_shape": enum("Up", "Saw Up", 0.6),
		"saw_level": num("Saw Level", 0.8, 0, 1, ""), "pulse_level": num("Pulse Level", 0.35, 0, 1, ""),
		"sub_level": num("Sub Level", 0.6, 0, 1, ""), "noise_level": num("Noise Level", 0, 0, 1, ""),
		"pan":   {Value: "-0.4", Display: "-40", Unit: "", Name: "Pan", Frac: 0.3, Type: "float", Min: -1, Max: 1, Known: true},
		"tune":  {Value: "7", Display: "+7", Unit: "st", Name: "Coarse Tune", Frac: 0.79, Type: "int", Min: -24, Max: 24, Known: true},
		"big":   {Value: "-24000", Display: "-24000", Unit: "Hz", Name: "A Very Long Parameter Name", Frac: 0, Type: "float", Min: -24000, Max: 24000, Known: true},
		"mode":  enum("Mode", "Bank Sel + Prog Change", 0.5),
		"zero":  num("Zero", 0, 0, 1, ""),
		"full":  num("Full", 1, 0, 1, "%"),
		"blank": {Value: "0.5", Display: "", Name: "Blank", Frac: 0.5, Known: true},
		"lost":  {Name: "Lost"}, // never read
	}
	out := map[string]ovValue{}
	for _, k := range keys {
		if k == "" { // (an empty column has no value: ovValuesOf)
			continue
		}
		if v, ok := all[k]; ok {
			out[k] = v
		} else {
			out[k] = ovValue{Name: k} // a key with no metadata, unread
		}
	}
	return out
}

const parityKitTheme = `push.theme({ ground: "#d8c9a0", ink: "#2a2018", accent: "#b03a10", fill: "#c9b47c", knob: "pointer" });
`

// parityKit: a screen file that makes every g.* call, in the forms the
// shipped screens leave out. Each compartment's page draws another part.
const parityKit = `
var ALL = ["amp_attack", "amp_decay", "amp_sustain", "amp_release", "amp_hold", "amp_delay", "amp_sustain_time",
  "peg_rate1", "peg_rate2", "peg_rate3", "peg_rate4", "peg_level1", "peg_level2", "peg_level3", "peg_level4",
  "env_time1", "env_time2", "env_time3", "env_time4", "env_level1", "env_level2", "env_level3", "curve",
  "cutoff", "resonance", "filter_type", "hp_type", "notch_type", "off_type", "odd_type", "num_type", "bp_type", "lp6_type", "lp18_type",
  "lfo1_shape", "lfo1_rate", "lfo2_shape", "lfo2_rate", "lfo3_shape", "lfo3_rate", "tri_shape", "saw_shape", "sq_shape",
  "smooth_shape", "noise_shape", "up_shape", "saw_level", "pulse_level", "sub_level", "noise_level",
  "pan", "tune", "big", "mode", "zero", "full", "blank", "lost", "nometa"];

function prims(g, v, t) {
  var p = v.$page || 0, i, pts;
  if (p === 0) { // rectangles, lines, colours
    g.fill(0, 0, g.w, g.h, "#101418");
    g.fill(10.7, 8.2, 30.9, 12.5, "orange");
    g.fill(80, 30, -30, -12, "sky");
    g.fill(-20, 150, 60, 40, "warn");
    g.fill(940, -5, 60, 20, "mod");
    g.fill(100, 8, 0, 20, "fg"); g.fill(100, 8, 20, 0, "fg");
    var cs = ["slot", "fg", "dim", "faint", "line", "mod", "warn", "black", "red", "ORANGE", "green", "white", "#123", "nosuch", "#ff00ff", "#GG0000", "lgray", "pure_blue"];
    for (i = 0; i < cs.length; i++) g.fill(120 + i * 22, 8, 20, 20, cs[i]);
    g.fill(624, 8, 20, 20, undefined); g.fill(648, 8, 20, 20, null); g.fill(672, 8, 20, 20, 7);
    var ws = [0, 0.3, 0.5, 1, 1.5, 2, 2.2, 3, 3.6, 5, 8];
    for (i = 0; i < ws.length; i++) {
      g.line(20 + i * 40, 50, 50 + i * 40, 50, ws[i], "fg");
      g.line(20 + i * 40, 60, 50 + i * 40, 90, ws[i], "slot");
      g.line(35.5 + i * 40, 100.5, 35.5 + i * 40, 130.5, ws[i], "mod");
      g.line(20.25 + i * 40, 140.75, 50.25 + i * 40, 150.25, ws[i], "warn");
    }
    g.line(500, 50, 500, 50, 6, "fg"); g.line(520, 50, 520, 50, 1, "fg"); g.line(540.5, 50.5, 540.5, 50.5, 2, "fg");
    g.line(560, 60, 940, 150, 1, "fg"); g.line(560, 150, 940, 60, 2, "slot"); g.line(-20, 40, 30, 44, 3, "warn"); g.line(930, 100, 990, 120, 4, "mod");
  } else if (p === 1) { // arcs, dots
    g.fill(0, 0, g.w, g.h, "black");
    var sweeps = [0, 0.01, 0.4, 1.57, 3.14159, 4.5, 6.2, 6.2832, 7, -1];
    for (i = 0; i < sweeps.length; i++) {
      g.arc(40 + i * 60, 40, 20, 0.75 * Math.PI, sweeps[i], 3, "fg");
      g.arc(40.6 + i * 60, 110.4, 12 + i, -0.5 + i * 0.7, sweeps[i], 1 + i * 0.7, "slot");
    }
    g.arc(640, 40, 20, 0, 6.3, 0.5, "mod"); g.arc(700, 40, 4, 0, 6.3, 12, "warn"); g.arc(760, 40, 0, 0, 6.3, 6, "fg");
    g.arc(820, 40, 20.5, 1, 2, 2.5, "orange"); g.arc(-5, 80, 30, 0, 7, 4, "sky"); g.arc(950, 150, 30, 0, 7, 4, "sky");
    var rs = [0, 0.2, 0.5, 0.8, 1, 1.5, 2, 2.2, 3, 4.5, 6, 9];
    for (i = 0; i < rs.length; i++) { g.dot(640 + i * 24, 90, rs[i], "fg"); g.dot(640.5 + i * 24, 120.5, rs[i], "slot"); g.dot(640.9 + i * 24, 145.9, rs[i], "mod"); }
    g.dot(958, 10, 6, "warn"); g.dot(-2, 150, 8, "warn");
  } else if (p === 2) { // curves and areas
    g.fill(0, 0, g.w, g.h, "#0c0c10");
    pts = []; var flat = [];
    for (i = 0; i <= 60; i++) { var x = 20 + i * 7.5, y = 50 + 35 * Math.sin(i / 6) * Math.cos(i / 17); pts.push([x, y]); flat.push(x + 470, y); }
    g.area(pts, 90, "#203050"); g.poly(pts, 2, "fg");
    g.area(flat, 20, "#402020"); g.poly(flat, 1, "slot");
    g.area([[20, 120], [100, 150], [180, 110], [180.5, 140], [260, 125]], 135, "#304020");
    g.poly([[20, 120], [100, 150], [180, 110], [180.5, 140], [260, 125]], 3.5, "mod");
    g.area([300, 150, 400, 110, 380, 130, 460, 120], 158, "#503010");
    g.poly([300, 150, 400, 110, 380, 130, 460, 120], 1.5, "warn");
    g.poly([[500, 140]], 4, "fg"); g.poly([], 2, "fg"); g.poly([520, 140], 4, "fg");
    g.area([[600, 100.7], [700, 149.2]], 120.5, "sky"); g.area([[720, 110], [721, 150], [800, 150]], 100, "orange");
  } else if (p === 3) { // the label face
    g.fill(0, 0, g.w, g.h, "#141414");
    g.text(10, 14, "left aligned -1", "fg", -1); g.text(480, 14, "Centred 0 (the default)", "fg"); g.text(950, 14, "right 1", "fg", 1);
    g.text(10, 28, " !\"#$%&'()*+,-./0123456789:;<=>?@", "dim", -1);
    g.text(10, 42, "ABCDEFGHIJKLMNOPQRSTUVWXYZ[\\]^_` + "`" + `", "fg", -1);
    g.text(10, 56, "abcdefghijklmnopqrstuvwxyz{|}~", "slot", -1);
    g.text(10, 70, "a → b, −12 dB, ±50 ct, Grüße, ±±", "mod", -1);
    g.text(480, 70, "±5", "fg", 0); g.text(950, 70, "x ±5", "warn", 1);
    g.text(10, 84, "A VERY LONG LABEL THAT IS CUT TO FIT", "fg", -1, 120); g.text(200, 84, "FITS", "fg", -1, 120);
    g.text(300, 84, "CUT  SPACES   BEFORE THE DOT", "fg", -1, 44); g.text(400, 84, "X", "fg", -1, 3); g.text(420, 84, "TOO NARROW", "fg", -1, 8);
    g.text(10.9, 98.9, "fractional place", "fg", -1); g.text(300, 98, 12.5, "fg", -1); g.text(400, 98, undefined, "dim", -1); g.text(500, 98, null, "dim", -1);
    g.text(600, 98, "align 2", "fg", 2); g.text(700, 98, "align 0.9", "fg", 0.9); g.text(800, 98, "align -3", "fg", -3);
    var ms = ["", "A", "Cutoff", "il1|.,:;", "±50", "Grüße"];
    for (i = 0; i < ms.length; i++) g.text(10 + i * 150, 112, ms[i] + "=" + g.measure(ms[i]) + "/" + g.measure(ms[i], "value"), "fg", -1);
    g.text(-10, 126, "off the left edge", "fg", -1); g.text(940, 126, "off the right edge", "fg", -1); g.text(480, 5, "off the top", "dim", 0); g.text(480, 165, "off the bottom gjpqy", "dim", 0);
    g.text(10, 140, "on the layer's clear ground:", "fg", -1);
  } else { // the value face
    g.fill(0, 0, g.w, 80, "#141414");
    g.value(10, 20, "left -1: 12.5 kHz", "fg", -1); g.value(480, 20, "Centred 0", "fg"); g.value(950, 20, "right 1", "slot", 1);
    g.value(10, 40, " !\"#$%&'()*+,-./0123456789:;<=>?@", "dim", -1);
    g.value(10, 60, "ABCDEFGHIJKLMNOPQRSTUVWXYZ[\\]^_` + "`" + `abcdefghijklmnopqrstuvwxyz{|}~", "fg", -1);
    g.value(10, 78, "a → b, −12 dB, ±50 ct, Grüße", "mod", -1); g.value(700, 78, "AVATAR To. f, LT", "fg", -1);
    g.value(10, 100, "-24000", "fg", -1, 30); g.value(80, 100, "1500000", "fg", -1, 30); g.value(150, 100, "Bank Sel + Prog Change", "fg", -1, 90);
    g.value(260, 100, "Bank Sel + Prog Change", "fg", -1, 150); g.value(430, 100, "On", "fg", -1, 80); g.value(480, 100, "123456789", "fg", -1, 20);
    g.value(520, 100, "0.25", "fg", -1, 20); g.value(560, 100, "Wavetable", "fg", -1, 30); g.value(620, 100, "999999", "fg", 0, 40); g.value(700, 100, "2500", "fg", 1, 22);
    g.value(10.9, 120.9, "fractional place", "fg", -1); g.value(300, 120, 12.5, "fg", -1); g.value(400, 120, "align 2", "fg", 2);
    g.value(480, 140, "on clear ground, over the edge >>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>>", "fg", -1);
    g.value(10, 156, "gjpqy on the bottom edge", "warn", -1);
  }
}

function knobs(g, v, t) {
  var p = v.$page || 0;
  if (p === 0) { g.fill(0, 0, g.w, g.h, "#101010"); g.knobs(); }
  else if (p === 1) { g.fill(0, 0, g.w, g.h, "#101010"); g.knobs({ accent: "#40c0ff", colors: { amp_decay: "red", cutoff: "#00ff80" } }); }
  else if (p === 2) { g.fill(0, 0, g.w, g.h, "#200808"); g.knobs({ top: 90, ground: "#301010", label: "#ffb0b0", track: "#602020", rules: false, accent: "white" }); }
  else if (p === 3) { g.knobs({ names: ["One", "", "A Much Longer Name Than Fits", "", "", "", "", "Last"], values: ["", "CUSTOM", "", "A Value Too Long To Fit Here", "", "", "", "-24000"] }); }
  else { g.fill(0, 0, g.w, g.h, "#101010"); g.knobs({ tabs: true, accent: "orange" }); }
}

function tabbed(g, v, t) {
  g.fill(0, 0, g.w, g.h, "#0a1018");
  g.knobs({ tabs: true, accent: "#ffd040", ground: "#101820" });
}

var TABLE = [0, 0.05, 0.15, 0.3, 0.5, 0.7, 0.85, 0.95, 1];
var PUMP = [1, 0.2, -0.6, -1, -0.8, -0.4, 0, 0.3, 0.55, 0.75, 0.9, 0.97];

function pics(g, v, t) {
  var p = v.$page || 0, W = g.w, H = g.h, q = W / 4, r;
  if (p === 0) {
    g.spectrum(q * 3, 0, q, H);
    r = g.envelope(0, 0, q, H, { keys: ["amp_attack", "amp_decay", "amp_sustain", "amp_release"], labels: true });
    g.filter(q, 0, q, H, { cutoff: "cutoff", resonance: "resonance", type: "filter_type" });
    g.lfo(2 * q, 0, q, H, { shape: "lfo1_shape", rate: "lfo1_rate" });
    g.mix(3 * q, 0, q, H, ["saw_level", "pulse_level", "sub_level", "noise_level"]);
    g.text(4, 10, String(r), "dim", -1);
  } else if (p === 1) {
    g.envelope(0, 0, q, H, { rate1: "peg_rate1", rate2: "peg_rate2", rate3: "peg_rate3", rate4: "peg_rate4",
      level1: "peg_level1", level2: "peg_level2", level3: "peg_level3", level4: "peg_level4", labels: true });
    g.filter(q, 0, q, H, { cutoff: "cutoff", resonance: "resonance", type: "hp_type", color: "#40c0ff" });
    g.lfo(2 * q, 0, q, H, { shape: PUMP, rate: "lfo1_rate", name: "Pump", color: "orange" });
    g.mix(3 * q, 0, q, H, ["saw_level", 0.5, "sub_level", 1, 0], { color: "#ff60a0" });
  } else if (p === 2) {
    g.envelope(0, 0, q, H, { attack: "amp_attack", decay: "amp_decay", sustain: "amp_sustain", release: "amp_release",
      curves: { attack: -4, decay: "curve", release: { root: 3 } }, levels: { sustain: 0.17 }, color: "#80ff60" });
    g.filter(q, 0, q, H, { cutoff: "cutoff", resonance: "resonance", type: "notch_type" });
    g.lfo(2 * q, 0, q, H, { shape: "lfo2_shape", rate: "lfo2_rate", sync: "lfo1_rate", trig: true });
    g.mix(3 * q, 0, q, H, ["zero", "zero", "zero"]);
  } else if (p === 3) {
    g.envelope(0, 0, q, H, { attack: "amp_attack", decay: "lost", sustain: "amp_sustain", release: "amp_release", labels: true });
    g.filter(q, 0, q, H, { cutoff: "cutoff", resonance: "resonance", type: "off_type" });
    g.lfo(2 * q, 0, q, H, { shape: "lfo3_shape", rate: "lfo3_rate" });
    g.mix(3 * q, 0, q, H, ["saw_level", "lost", "sub_level"]);
  } else if (p === 4) {
    g.envelope(0, 0, q, H, { attack: 0.2, decay: 0.5, sustain: 0.6, release: 0.3, labels: true, still: true });
    g.filter(q, 0, q, H, { cutoff: "cutoff", resonance: "resonance", type: "odd_type" });
    g.lfo(2 * q, 0, q / 2, H, { shape: "smooth_shape", rate: 0.5 });
    g.lfo(2.5 * q, 0, q / 2, H, { shape: "noise_shape", rate: 0.2 });
    g.filter(3 * q, 0, q, H, { cutoff: "cutoff", resonance: "resonance", type: "bp_type", at: 0.25 });
  } else if (p === 5) {
    g.envelope(0, 0, q, H, { delay: "amp_delay", attack: "amp_attack", hold: "amp_hold", decay: "amp_decay", sustain: "amp_sustain",
      slope: "amp_sustain_time", release: "amp_release", labels: true, curves: { attack: { root: 0.5 }, decay: { exp: 5 }, release: TABLE } });
    g.filter(q, 0, q / 2, H, { cutoff: 0.3, resonance: 0.8, type: "LP 6 dB" });
    g.filter(1.5 * q, 0, q / 2, H, { cutoff: "cutoff", type: "lp18_type" });
    g.lfo(2 * q, 0, q / 3, H, { shape: "tri_shape", rate: 0 });
    g.lfo(2 * q + q / 3, 0, q / 3, H, { shape: "sq_shape", rate: 1 });
    g.lfo(2 * q + 2 * q / 3, 0, q / 3, H, { shape: "Saw Down", rate: "lfo1_rate" });
    g.filter(3 * q, 0, q, H, { cutoff: "cutoff", resonance: "resonance", type: "num_type" });
  } else if (p === 6) {
    g.envelope(0, 0, q, H, { time1: "env_time1", time2: "env_time2", time3: "env_time3", time4: "env_time4",
      level1: "env_level1", level2: "env_level2", level3: "env_level3", labels: true });
    g.envelope(q, 0, q, H, { attack: "amp_attack", decay: "amp_decay", labels: true });
    g.envelope(2 * q, 0, q, H, { attack: "amp_attack", release: "amp_release", sustain: "amp_sustain", signed: true, touched: "amp_sustain" });
    r = g.envelope(3 * q, 0, q, H, { nothing: 1 });
    g.text(3 * q + 10, 20, "no envelope: " + r, "dim", -1);
    g.lfo(3 * q, 30, q / 2, 50, { shape: "up_shape", rate: "lfo2_rate" });
    g.filter(3.5 * q, 30, q / 2, 50);
  } else {
    g.envelope(10.5, 2.5, q - 20.5, H - 4.5, { keys: ["env_time1", "env_time2", "env_time3", "env_time4", "env_level1", "env_level2", "env_level3"], labels: true });
    g.filter(q + 3.3, 4.6, q - 9.9, H - 9.1, { cutoff: "cutoff", resonance: "resonance", type: "lp6_type" });
    g.lfo(2 * q + 0.5, 0.5, q, H, { shape: "saw_shape", rate: "lfo1_rate" });
    g.mix(3 * q + 0.7, 2.2, q - 5.5, H - 3.3, ["saw_level", "pulse_level", "sub_level", "noise_level", "full", "zero", "lost"]);
  }
}

function layers(g, v, t) {
  var p = v.$page || 0;
  g.fill(0, 0, 400, 160, "warn"); // gone: the layer replaces the frame so far
  g.layer("ground" + p, function () {
    g.fill(0, 0, 500, 100, "#182028");
    for (var i = 0; i < 40; i++) g.dot(20 + i * 11, 50 + 20 * Math.sin(i), 3, "sky");
    g.text(250, 20, "KEPT LAYER " + p, "fg", 0);
    g.value(250, 120, "on clear ground", "fg", 0);
    g.envelope(520, 10, 200, 80, { attack: "amp_attack", decay: "amp_decay", sustain: "amp_sustain", release: "amp_release" });
  });
  g.arc(800, 80, 40, 0, 6.3 * (v.cutoff ? v.cutoff.frac : 0.5), 6, "slot");
  if (p === 1) {
    g.layer("second", function () { g.fill(600, 100, 300, 50, "#402040"); g.text(750, 130, "A SECOND LAYER WIPES THE FIRST", "fg", 0); });
    g.dot(100, 80, 30, "mod");
  }
  if (p === 2) g.segment("b", 500 + Math.round(200 * (v.cutoff ? v.cutoff.frac : 0)), 110.4, 99.6, 40);
  g.text(10, 150, "T " + (t > 50 ? "late" : "early") + " " + Math.floor(t), "fg", -1);
}

push.compartment({ id: "prims", label: "Prims", front_panel: true,
  pages: [{ label: "Rects", keys: ["cutoff"] }, { label: "Arcs", keys: ["cutoff"] }, { label: "Curves", keys: ["cutoff"] },
          { label: "Label", keys: ["cutoff"] }, { label: "Value", keys: ["cutoff"] }],
  screen: prims });
push.compartment({ id: "knobs", label: "Knobs", front_panel: true,
  pages: [{ label: "Amp", keys: ["amp_attack", "amp_decay", "amp_sustain", "amp_release", "pan", "tune", "big", "mode"] },
          { label: "Filter", keys: ["cutoff", "resonance", "filter_type", "", "amp_decay", "zero", "full", "blank"] },
          { label: "Odd", keys: ["lost", "nometa", "", "pan", "tune", "big", "mode", "full"] },
          { label: "Named", keys: ["amp_attack", "", "amp_sustain", "amp_release", "", "nometa", "", ""] },
          { label: "Tabs", keys: ["amp_attack", "amp_decay", "amp_sustain", "amp_release", "pan", "tune", "big", "mode"] }],
  segments: [{ id: "a", label: "Amp", rect: [8, 26, 300, 70], keys: ["amp_attack", "amp_decay", "", "pan"] },
             { id: "b", label: "Filter", rect: [318, 26, 300, 70], keys: ["cutoff", "resonance", "filter_type"], assign: ["cutoff"] }],
  extra_keys: ["zero"],
  screen: knobs });
push.compartment({ id: "tabbed", label: "Tabbed", front_panel: true, draws_tabs: true,
  pages: [{ label: "First", keys: ["amp_attack", "amp_decay", "amp_sustain", "amp_release"] }, { label: "Second Page", keys: ["pan", "tune", "big", "mode"] },
          { label: "Third", keys: ["cutoff", "resonance"] }],
  screen: tabbed });
push.compartment({ id: "pics", label: "Pictures",
  pages: [{ label: "A", keys: ["amp_attack", "amp_decay", "amp_sustain", "amp_release", "cutoff", "resonance", "lfo1_shape", "lfo1_rate"] },
          { label: "B", keys: ["peg_rate1", "peg_level1", "cutoff", "resonance"] }, { label: "C", keys: ["amp_attack", "curve", "cutoff", "lfo2_rate"] },
          { label: "D", keys: ["amp_attack", "cutoff", "lfo3_shape"] }, { label: "E", keys: ["cutoff", "resonance"] },
          { label: "F", keys: ["amp_delay", "amp_hold", "cutoff"] }, { label: "G", keys: ["env_time1", "env_level1", "amp_sustain"] },
          { label: "H", keys: ["env_time2", "resonance", "lfo1_rate", "saw_level"] }],
  extra_keys: ALL,
  screen: pics });
push.compartment({ id: "layers", label: "Layers", front_panel: true,
  pages: [{ label: "One", keys: ["cutoff"] }, { label: "Two", keys: ["cutoff"] }, { label: "Moved", keys: ["cutoff"] }],
  segments: [{ id: "a", rect: [8, 26, 300, 70], keys: ["amp_attack"] }, { id: "b", rect: [500, 110, 100, 40], keys: ["cutoff"] }],
  extra_keys: ["amp_attack", "amp_decay", "amp_sustain", "amp_release"],
  screen: layers });
push.compartment({ id: "paged", label: "Paged",
  pages: [{ label: "Plain", keys: ["zero", "full"] },
          { label: "Own", keys: ["saw_level", "pulse_level", "sub_level", "noise_level"],
            screen: function (g, v, t) { g.mix(0, 0, g.w, g.h, ["saw_level", "pulse_level", "sub_level", "noise_level"]);
              g.text(g.w - 4, 12, "fg dim faint line on a page's own screen", "fg", 1); g.fill(g.w - 60, 20, 12, 12, "dim"); g.fill(g.w - 44, 20, 12, 12, "faint"); g.fill(g.w - 28, 20, 12, 12, "line"); g.fill(g.w - 12, 20, 12, 12, "slot"); } }] });
push.widget({ keys: ["amp_attack", "amp_decay", "amp_sustain", "amp_release"],
  draw: function (g, v, t) { g.envelope(0, 0, g.w, g.h, { keys: ["amp_attack", "amp_decay", "amp_sustain", "amp_release"], labels: true }); g.text(g.w - 2, 10, g.w + "x" + g.h + " " + v.$touched, "dim", 1); } });
push.widget({ keys: ["cutoff", "resonance"],
  draw: function (g, v, t) { g.filter(0, 0, g.w, g.h, { cutoff: "cutoff", resonance: "resonance" }); g.line(-10, -10, g.w + 10, g.h + 10, 2, "warn"); } });
push.display(function (key, raw) { if (key === "cutoff") return { value: Math.round(20 * Math.pow(1000, +raw)) + "", unit: "Hz" }; });
push.short(function (key) { return key === "big" ? "BIG" : undefined; });
push.unused(["nometa"]);
`
