package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

func TestWhatStripsAreShown(t *testing.T) {
	comps := []stripsComp{{ID: "panel"}, {ID: "osc"}, {ID: "tone"}, {ID: "fx"}, {ID: stripRest}}
	maker := []string{"panel"}
	for _, c := range []struct {
		choice string
		want   string
	}{
		{"", "panel"}, {"osc fx", "osc fx"}, {"fx osc", "fx osc"}, {"osc osc fx osc", "osc fx"},
		{"gone osc", "osc"}, {"gone", "panel"}, {"- panel", "- panel"},
	} {
		if got := strings.Join(stripView(strings.Fields(c.choice), comps, maker), " "); got != c.want {
			t.Errorf("chosen %q: shown %q, want %q", c.choice, got, c.want)
		}
	}
	doc := &stripsDoc{Comps: comps, View: []string{"panel", "tone"}}
	for _, c := range []struct {
		own  string
		step int
		id   string
		want string
	}{
		{"panel", 1, "", "osc"}, {"panel", -1, "", "-"}, {"tone", 1, "", "fx"}, {"tone", -1, "", "osc"}, // (past the ones shown, round the ends)
		{"panel", 0, "tone", ""}, {"panel", 0, "fx", "fx"}, {"panel", 0, "gone", ""}, {"osc", 1, "", ""},
	} {
		if got := stripNext(doc, c.own, c.step, c.id); got != c.want {
			t.Errorf("from %s, %d %q: %q, want %q", c.own, c.step, c.id, got, c.want)
		}
	}
	doc.View = []string{"panel", "osc", "tone", "fx", "-"}
	if got := stripNext(doc, "tone", 1, ""); got != "" {
		t.Errorf("every one is shown, and the arrow brought %q", got)
	}
}

// The choice is a file of the player's: kept, read again when another deployment's edit has replaced it, and the maker's
// view is a choice too (written, so that it travels). Nothing outside the folder can be named.
func TestTheChosenStripsAreKept(t *testing.T) {
	h := &Host{dataDir: t.TempDir()}
	if h.stripChoice("amino") != nil {
		t.Fatal("chosen before anything was")
	}
	if err := h.setStripChoice("amino", []string{"osc", "fx"}); err != nil {
		t.Fatal(err)
	}
	if got := h.stripChoice("amino"); !slices.Equal(got, []string{"osc", "fx"}) {
		t.Fatalf("kept: %v", got)
	}
	if got := (&Host{dataDir: h.dataDir}).stripChoice("amino"); !slices.Equal(got, []string{"osc", "fx"}) {
		t.Fatalf("after a restart: %v", got)
	}
	p := filepath.Join(h.dataDir, "views", "amino.json")
	os.WriteFile(p, []byte(`{"v":1,"module":"amino","comps":["tone"]}`), 0o644) //nolint:errcheck
	eventually(t, "another deployment's edit is read", func() bool { return slices.Equal(h.stripChoice("amino"), []string{"tone"}) })
	if err := h.setStripChoice("amino", nil); err != nil {
		t.Fatal(err)
	}
	if got := h.stripChoice("amino"); len(got) != 0 {
		t.Fatalf("the maker's view: %v", got)
	}
	if raw, err := os.ReadFile(p); err != nil || !strings.Contains(string(raw), `"comps": []`) {
		t.Fatalf("the maker's view is not written: %s %v", raw, err)
	}
	for _, bad := range []string{"", "../amino", "a/b", ".."} {
		if h.setStripChoice(bad, []string{"x"}) == nil {
			t.Errorf("%q was written", bad)
		}
	}
	os.WriteFile(p, []byte(`{"v":1,"module":"another","comps":["tone"]}`), 0o644) //nolint:errcheck
	h.strips.read = nil
	if got := h.stripChoice("amino"); len(got) != 0 {
		t.Errorf("another instrument's file was taken: %v", got)
	}
}

// Every compartment of every instrument as a strip of its own: the view is in it from the start and stays: its arrows,
// its dots, its pages and its segments never leave it; what the doc says of it is what it has; the makers' headings
// stand once each, over neighbours.
func TestAStripStaysInItsCompartment(t *testing.T) {
	many := 0
	stripEach(t, func(id string, w *winView, u *surface, cm *compMeta) {
		u.h.dataDir = t.TempDir()
		d := &device{c: &sclass{module: id}}
		rowFrame(t, w)
		u.mu.Lock()
		doc := u.h.stripsDocOf(d, u)
		u.mu.Unlock()
		if doc == nil || len(doc.Comps) == 0 || len(doc.View) == 0 {
			t.Fatalf("%s: nothing to show: %+v", id, doc)
		}
		seen, heads := map[string]bool{}, map[string]bool{}
		for i, c := range doc.Comps {
			if seen[c.ID] || c.Label == "" || c.Pages+c.Segments == 0 {
				t.Errorf("%s: %+v", id, c)
			}
			seen[c.ID] = true
			if c.Group != "" && (i == 0 || doc.Comps[i-1].Group != c.Group) {
				if heads[c.Group] {
					t.Errorf("%s: the heading %q stands twice", id, c.Group)
				}
				heads[c.Group] = true
			}
		}
		if len(doc.Comps) > 12 {
			many++
			if len(heads) < 2 {
				t.Errorf("%s has %d compartments and no headings for them (push.compartment's group)", id, len(doc.Comps))
			}
		}
		for i, c := range doc.Comps {
			u.mu.Lock()
			u.only = c.ID
			u.stripHome()
			u.mu.Unlock()
			rowFrame(t, w)
			at := func(what string) {
				if u.strip.comp != i {
					t.Fatalf("%s: %s: %s: in compartment %d, not %d", id, c.ID, what, u.strip.comp, i)
				}
			}
			at("opened")
			if n := len(u.strip.tabs); n != c.Pages+c.Segments {
				t.Errorf("%s: %s has %d tabs, the list says %d pages and %d segments", id, c.ID, n, c.Pages, c.Segments)
			}
			for k := range u.strip.tabs {
				u.mu.Lock()
				u.stripGo(k)
				u.mu.Unlock()
				rowFrame(t, w)
				at("its tab")
			}
			if len(doc.Comps) > 1 {
				u.mu.Lock()
				u.stripStep(1)
				u.stripStep(-1)
				u.stripToComp((i + 1) % len(doc.Comps))
				u.mu.Unlock()
				rowFrame(t, w)
				at("its arrows")
			}
		}
	})
	if many < 3 && gripOnly() == nil {
		t.Errorf("only %d instruments with more than a dozen compartments", many)
	}
}

// stripsRig: a deployment with one device, an instrument with a strip open in every compartment, and its calls
func stripsRig(t *testing.T, id string) (*Host, *device, *httptest.Server) {
	t.Helper()
	probes := cardShotProbes(t)
	initFaces()
	screenMu.Lock()
	screenResults = probes
	screenMu.Unlock()
	ov, _ := filepath.Abs("../overrides")
	var h *Host
	d := &device{c: &sclass{Class: &livedevice.Class{Name: id}, module: id}, s: &Slot{}}
	rig := func(only string) *surface {
		vals := map[string]string{}
		for k, x := range probes[id].Probe.Initial {
			vals[k] = x
		}
		g := openGallery(t, ov, id, probes[id].Probe, vals)
		if g == nil {
			t.Fatal("no rig")
		}
		if h == nil {
			h = g.u.h
			h.dataDir = t.TempDir()
			h.prov = &provider{h: h, devs: map[int]*device{0: d}}
			h.wins = map[winKey]*winView{}
		}
		g.u.h, g.u.win, g.u.rec, g.u.look, g.u.only = h, d, true, lookStrip, only
		w := &winView{h: h, d: d, key: winKey{d, only}, u: g.u, done: make(chan struct{}), subs: map[*winSub]bool{}, dragEnc: -1, hostOpen: map[string]int{}}
		g.u.sink = w.publish
		g.u.mu.Lock()
		g.u.stripHome()
		g.u.mu.Unlock()
		h.winMu.Lock()
		h.wins[w.key] = w
		h.winList(d)
		h.winMu.Unlock()
		return g.u
	}
	rig("")
	for _, c := range h.stripsDoc(d).Comps {
		rig(c.ID)
	}
	mux := http.NewServeMux()
	h.stripRoutes(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return h, d, srv
}

type sseEvent struct{ name, data string }

func stripPageStream(t *testing.T, srv *httptest.Server, name string) (<-chan sseEvent, func()) {
	t.Helper()
	ctx, stop := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/devices/0/strips/stream?page="+name, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("the stream: %v %v", res, err)
	}
	ch := make(chan sseEvent, 256)
	go func() {
		defer close(ch)
		defer res.Body.Close()
		sc := bufio.NewScanner(res.Body)
		sc.Buffer(nil, 4<<20)
		var e sseEvent
		for sc.Scan() {
			switch l := sc.Text(); {
			case strings.HasPrefix(l, "event: "):
				e.name = l[7:]
			case strings.HasPrefix(l, "data: "):
				e.data = l[6:]
			case l == "":
				ch <- e
			}
		}
	}()
	t.Cleanup(stop)
	return ch, stop
}

func hears(t *testing.T, ch <-chan sseEvent, name string, ok func(string) bool) {
	t.Helper()
	end := time.After(5 * time.Second)
	for {
		select {
		case e, open := <-ch:
			if !open {
				t.Fatalf("the stream ended before %s", name)
			}
			if e.name == name && (ok == nil || ok(e.data)) {
				return
			}
		case <-end:
			t.Fatalf("no %s came", name)
		}
	}
}

func postJSON(t *testing.T, url, body string) (int, string) {
	t.Helper()
	res, err := http.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var raw json.RawMessage
	json.NewDecoder(res.Body).Decode(&raw) //nolint:errcheck
	return res.StatusCode, string(raw)
}

// The calls a page of strips makes: all its strips over one stream (more than the six connections a browser opens), each
// named; what is chosen anywhere is said on it; an arrow of a strip brings the next compartment that is not shown.
func TestAPageOfStripsHasOneStream(t *testing.T) {
	h, d, srv := stripsRig(t, "amino")
	view := func(raw string) string {
		var doc stripsDoc
		if json.Unmarshal([]byte(raw), &doc) != nil {
			return raw
		}
		return strings.Join(doc.View, " ")
	}
	url := srv.URL + "/api/devices/0/strips"
	for _, c := range []struct {
		body, want string
		code       int
	}{
		{`{"view":["osc","tone"]}`, "osc tone", 200}, {`{"view":["osc","nothing","osc"]}`, "osc", 200},
		{`{"view":["nothing"]}`, "", 400}, {`{}`, "", 400}, {`{"view":[]}`, "panel", 200},
	} {
		code, raw := postJSON(t, url, c.body)
		if code != c.code || (code == 200 && view(raw) != c.want) {
			t.Errorf("%s: %d %s", c.body, code, view(raw))
		}
	}
	// the maker's own view, however it was come to, is the maker's: nothing is held against an update's new one
	postJSON(t, url, `{"view":["panel"]}`)
	if got := h.stripChoice("amino"); len(got) != 0 {
		t.Errorf("the maker's view was kept as a choice: %v", got)
	}

	if code, _ := postJSON(t, url+"/stream", `{"page":"p1","strips":["osc~1"]}`); code != 409 {
		t.Errorf("a page without a stream: %d", code)
	}
	ch, stop := stripPageStream(t, srv, "p1")
	hears(t, ch, "page", nil)
	var keys []string
	for i, c := range h.stripsDoc(d).Comps {
		keys = append(keys, c.ID+"~"+string(rune('a'+i)))
	}
	all, _ := json.Marshal(map[string]any{"page": "p1", "strips": keys})
	if code, raw := postJSON(t, url+"/stream", string(all)); code != 200 {
		t.Fatalf("%d %s", code, raw)
	}
	if len(keys) < 7 {
		t.Fatalf("only %d strips", len(keys))
	}
	draw := func(only string) {
		h.winMu.Lock()
		w := h.wins[winKey{d, only}]
		h.winMu.Unlock()
		rowFrame(t, w)
	}
	for i, c := range h.stripsDoc(d).Comps {
		draw(c.ID)
		hears(t, ch, keys[i]+"|frame", nil)
	}
	// chosen elsewhere: said here
	postJSON(t, url, `{"view":["osc","tone"]}`)
	hears(t, ch, keys[1]+"|strips", func(raw string) bool { return view(raw) == "osc tone" })
	// a strip's own arrow: past the one that is shown
	h.winMu.Lock()
	u := h.wins[winKey{d, "osc"}].u
	h.winMu.Unlock()
	u.mu.Lock()
	u.stripStep(1)
	u.mu.Unlock()
	hears(t, ch, keys[0]+"|strips", func(raw string) bool { return view(raw) == "play tone" })

	// closed and opened again under a new name: the whole frame again, and nothing under the old one
	postJSON(t, url+"/stream", `{"page":"p1","strips":["osc~z"]}`)
	eventually(t, "the strips left are looked at by nobody", func() bool {
		w := h.wins[winKey{d, "tone"}]
		w.mu.Lock()
		defer w.mu.Unlock()
		return len(w.subs) == 0
	})
	draw("osc")
	hears(t, ch, "osc~z|frame", nil)
	for _, bad := range []string{`{"page":"p1","strips":["a\nb"]}`, `{"page":"p1","strips":["a|b"]}`, `{"strips":[]}`} {
		if code, _ := postJSON(t, url+"/stream", bad); code != 400 {
			t.Errorf("%q: %d", bad, code)
		}
	}
	// the page goes: nothing of it is left
	stop()
	eventually(t, "a page that is gone is forgotten", func() bool {
		h.stripPages.mu.Lock()
		defer h.stripPages.mu.Unlock()
		w := h.wins[winKey{d, "osc"}]
		w.mu.Lock()
		defer w.mu.Unlock()
		return len(h.stripPages.by) == 0 && len(w.subs) == 0
	})
}

// Every compartment of an instrument shown at once, frame after frame, through its one set of screens: what each drew
// is still kept for its next frame, so with nothing changed no script runs; and a slow first frame of each is not taken
// for one screen that is slow three times.
func TestAllStripsOfAnInstrumentAtOnce(t *testing.T) {
	tried := 0
	stripEach(t, func(id string, w *winView, u *surface, cm *compMeta) {
		comps := stripComps(cm, "")
		if len(comps) < 8 {
			return
		}
		tried++
		set := u.ov.get(u.h.modulesDir, id)
		round := func() {
			for _, c := range comps {
				u.mu.Lock()
				u.only = stripID(c.id)
				u.stripHome()
				u.stripGo(0)
				u.mu.Unlock()
				rowFrame(t, w)
			}
		}
		round()
		kept := map[string]*keptFrame{}
		for k, f := range set.kept {
			kept[k] = f
		}
		round()
		for k, f := range kept {
			if n := set.kept[k]; n == nil || (n != f && n.sig == f.sig && !f.moving) {
				t.Errorf("%s: %s was drawn again with nothing changed (%d kept)", id, k, len(set.kept))
				return
			}
		}
		if set.failed != "" {
			t.Errorf("%s: %s", id, set.failed)
		}
	})
	if tried < 8 && gripOnly() == nil {
		t.Errorf("only %d instruments", tried)
	}
}

// On a light page (striplight.go): a front panel keeps its colours, on every page and segment of it, and so does a band
// screen on a coloured ground; Pung's cards never do; the foot is outside; and a maker's word goes over it.
func TestAFaceplateKeepsItsColours(t *testing.T) {
	panels, cards := 0, 0
	steps := regexp.MustCompile(`\["O",([012])\]`)
	inside := func(ops string) (in, kind string) { // what lies between ["O",kind] and ["O",0]
		at := steps.FindAllStringSubmatchIndex(ops, -1)
		if len(at) == 0 {
			return "", ""
		}
		if last := at[len(at)-1]; ops[last[2]:last[3]] != "0" {
			t.Fatalf("not closed: %s", ops[:min(300, len(ops))])
		}
		return ops[at[0][0]:at[len(at)-1][0]], ops[at[0][2]:at[0][3]]
	}
	own := map[string]bool{}
	stripEach(t, func(id string, w *winView, u *surface, cm *compMeta) {
		set := u.ov.get(u.h.modulesDir, id)
		rowFrame(t, w)
		for i, c := range stripComps(cm, "") {
			u.mu.Lock()
			u.stripToComp(i)
			u.mu.Unlock()
			oc := set.compartment(c.id)
			for k := range u.strip.tabs {
				u.mu.Lock()
				u.stripGo(k)
				u.mu.Unlock()
				rowFrame(t, w)
				ops := string(u.lastOps.raw)
				in, kind := inside(ops)
				if kind == "1" && oc != nil && oc.takeover {
					own[id] = true
				}
				switch {
				case oc != nil && oc.takeover && !oc.cards:
					panels++
					if !strings.Contains(in, `["g",0,0,960,160,1,`) {
						t.Errorf("%s, %s: its front panel is turned on a light page", id, u.strip.tabs[k].label)
					}
					if name := asciiOnly(c.label); len(name) > 3 && strings.Contains(in, strconv.Quote(name)+",12") {
						t.Errorf("%s: Pung's foot keeps the panel's colours", id)
					}
				case oc != nil && oc.cards:
					cards++
					if in != "" {
						t.Errorf("%s, %s: Pung's cards are not turned", id, u.strip.tabs[k].label)
					}
				}
			}
		}
	})
	if gripOnly() == nil && (panels < 200 || cards < 5) {
		t.Errorf("%d pages of front panels, %d of cards", panels, cards)
	}
	// the ones on a ground of their own, whatever the player has the faceplates be
	for _, id := range []string{"303", "6w6", "9w9", "clementine-xt", "fivefold", "gresil", "nodalred", "plaits", "xenia"} {
		if !own[id] && gripOnly() == nil {
			t.Errorf("%s: its front panel can be turned", id)
		}
	}
	for _, id := range []string{"braids", "obxd", "dexed", "tinyhouse", "hatchet", "plank", "8w8", "hush1", "moog"} {
		if own[id] {
			t.Errorf("%s: its front panel cannot be turned", id)
		}
	}
	s := &overrideSet{themeSpec: map[string]any{}}
	img := image.NewNRGBA(image.Rect(0, 0, 960, 160))
	for i := range img.Pix {
		img.Pix[i] = 230 // (a light plate)
	}
	for _, c := range []struct {
		said string
		p    placement
		want int
	}{
		{"", placement{full: true}, ownAlways}, {"turn", placement{full: true}, ownPlate}, {"turn", placement{}, ownNever},
		{"own", placement{}, ownAlways}, {"own", placement{full: true}, ownAlways}, {"own", placement{card: true}, ownNever},
	} {
		s.themeSpec["light"] = c.said
		if got := s.ownLook("x", img, c.p); got != c.want {
			t.Errorf("its maker says %q, full %v, card %v: %d, want %d", c.said, c.p.full, c.p.card, got, c.want)
		}
	}
}

// Every colour Pung draws a strip in has its light one in the replay (panel.js, ROLES): none is guessed.
func TestEveryStripColourHasALightOne(t *testing.T) {
	js, err := os.ReadFile("web/panel.js")
	if err != nil {
		t.Fatal(err)
	}
	_, roles, ok := strings.Cut(string(js), "const ROLES = {")
	roles, _, ok2 := strings.Cut(roles, "};")
	if !ok || !ok2 {
		t.Fatal("no ROLES in panel.js")
	}
	src, err := os.ReadFile("strip.go")
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`(?m)^\t(cs[A-Z]\w*) += hexc\(0x([0-9a-f]{6})\)`).FindAllStringSubmatch(string(src), -1)
	if len(found) < 18 {
		t.Fatalf("only %d of the strip's colours read", len(found))
	}
	for _, m := range found {
		if !strings.Contains(roles, "0x"+m[2]+":") {
			t.Errorf("%s (#%s) has no light colour in panel.js", m[1], m[2])
		}
	}
	for n, c := range map[string]color.NRGBA{"colInst": colInst, "cMod": cMod, "cPMod": cPMod} {
		if h := fmt.Sprintf("0x%02x%02x%02x:", c.R, c.G, c.B); !strings.Contains(roles, h) {
			t.Errorf("%s (%s) has no light colour in panel.js", n, h)
		}
	}
}

func TestTheOldestPicturesGoFirst(t *testing.T) {
	m := map[string]*keptFrame{}
	for i, k := range []string{"a", "b", "c", "d"} {
		m[k] = &keptFrame{img: image.NewNRGBA(image.Rect(0, 0, 10, 10)), used: uint64(4 - i)}
	}
	dropOld(m, 800)
	if len(m) != 2 || m["a"] == nil || m["b"] == nil {
		t.Errorf("left: %v", m)
	}
	dropOld(m, 1)
	if len(m) != 1 || m["a"] == nil {
		t.Errorf("the one in use went: %v", m)
	}
}

// A list's options are as large as there is room for: few of them stand in one or two rows a finger finds, many fill
// the four rows, and none is narrower than its name (2026-12-22: nine compartments stood in one thin row, 18 points high
// on an iPad, over an empty plate).
func TestAListsOptionsAreAsLargeAsTheyCanBe(t *testing.T) {
	for _, need := range []float64{86, 120, 300, 2000} {
		for n := 1; n <= 128; n++ {
			per, rows, w, h := listGrid(n, need)
			all := (n + per - 1) / per
			if w < math.Min(need, scrW-2*listX)-0.01 || float64(per)*(w+listGap)-listGap > scrW-2*listX+0.01 {
				t.Errorf("%d options of %.0f: %d in a row, %.1f wide", n, need, per, w)
			}
			if rows > listRows || (all < rows) || (all > rows && rows < listRows) {
				t.Errorf("%d options of %.0f: %d rows of %d shown", n, need, rows, all)
			}
			if listFoot-float64(rows)*(h+listGap)+listGap < listTop-0.01 {
				t.Errorf("%d options of %.0f: %d rows of %.1f are taller than the strip", n, need, rows, h)
			}
			if need == 86 && n <= 18 && h < 31 {
				t.Errorf("%d options: %.1f high, there is room for more", n, h)
			}
		}
	}
}

// A list left open in a strip that went is closed when the strip comes back, and is not in the first frame it is handed;
// a press in the list beside its options leaves it open.
func TestAListLeftOpenIsNotThereAgain(t *testing.T) {
	t.Setenv("PUNG_GRIP_ONLY", "amino")
	stripEach(t, func(id string, w *winView, u *surface, cm *compMeta) {
		s := w.join(false)
		u.only = "panel"
		rowFrame(t, w)
		open := func() bool { u.mu.Lock(); defer u.mu.Unlock(); return u.pick != nil }
		if !u.stripPress("name", 0) || !open() {
			t.Fatal("the list did not open")
		}
		rowFrame(t, w)
		tap(w, 300, float64(u.pick.box.Min.Y+8)) // (its title's line)
		if !open() {
			t.Error("a press beside the options closed the list")
		}
		w.leave(s)
		if open() {
			t.Error("nobody looks, and the list is open still")
		}
		s = w.join(false)
		select {
		case m := <-s.ch:
			if m.event == "frame" {
				t.Error("the frame with the list in it was handed to who came back")
			}
		default:
		}
	})
}

// Amino's layers: one taken away is off in every picture, though its own switch stays on in the module (its voice.c plays
// a layer within the count whose switch is on; the owner, 2026-12-22: "I can add layers but removing doesn't work").
func TestAminosLayersGoOffWithTheCount(t *testing.T) {
	t.Setenv("PUNG_GRIP_ONLY", "amino")
	stripEach(t, func(id string, w *winView, u *surface, cm *compMeta) {
		u.only = "layers"
		u.mu.Lock()
		u.stripHome()
		p, _, _ := u.currentBank()
		u.mu.Unlock()
		for count, off := range map[string]int{"1": 3, "3": 1, "4": 0} {
			u.mu.Lock()
			for i := 1; i <= 4; i++ {
				u.vals[u.valKey(p, fmt.Sprintf("l%d_on", i))] = "1"
			}
			u.vals[u.valKey(p, "layer_count")] = count
			u.mu.Unlock()
			rowFrame(t, w)
			if got := strings.Count(opsOf(u.lastOps), `"OFF"`); got != off {
				t.Errorf("%s of 4 layers: %d are said to be off, not %d", count, got, off)
			}
		}
	})
}

// No tab says what another says: no name stands twice in a compartment's row, no page repeats one of the panel's
// sections under another name (Bouba-Kiki's Envelope beside its Amp: the owner, 2026-12-22), and what gives way takes no
// control with it: every one its pages have is still in one of the tabs. Where the page that gave way is the one shown,
// the section is what the hands get, control for control.
func TestNoTabSaysWhatAnotherSays(t *testing.T) {
	gone := 0
	stripEach(t, func(id string, w *winView, u *surface, cm *compMeta) {
		p, _, _ := u.currentBank()
		for _, c := range stripComps(cm, p.Name) {
			tabs := u.stripTabs(p, cm, c)
			names, has, pages := map[string]bool{}, map[string]bool{}, map[int]bool{}
			for _, x := range tabs {
				if n := strings.ToLower(x.label); names[n] {
					t.Errorf("%s: %s: two tabs are called %q", id, c.label, x.label)
				} else {
					names[n] = true
				}
				for _, k := range x.keys {
					has[k] = true
				}
				if x.seg == "" {
					pages[x.bank] = true
				}
			}
			oc := u.ov.get(u.h.modulesDir, p.Module).compartment(c.id)
			for _, b := range c.banks {
				if pg := cm.Banks[b].Page; oc != nil && pg < len(oc.pages) && (oc.pages[pg].noTab || oc.pages[pg].when != nil && !pages[b]) {
					continue // (`strip: false`: taken elsewhere, by its own word; `when`: there while a control says so, strip_test.go)
				}
				for _, k := range cm.Banks[b].Keys {
					if k != "" && !has[k] {
						t.Errorf("%s: %s: no tab has %s, which page %q has", id, c.label, k, cm.Banks[b].Name)
					}
				}
				if pages[b] {
					continue
				}
				gone++
				u.mu.Lock()
				u.leaveSegments()
				u.setBank(b)
				u.mu.Unlock()
				rowFrame(t, w)
				u.mu.Lock()
				tab := u.strip.tabs[u.strip.tab]
				_, _, bk := u.currentBank()
				enc := u.encKeys(bk)
				u.mu.Unlock()
				if tab.seg == "" {
					t.Errorf("%s: page %q has no tab, and %q is lit", id, cm.Banks[b].Name, tab.label)
				}
				for i, k := range tab.keys {
					if i < 8 && k != "" && (i >= len(enc) || enc[i] != k) {
						t.Errorf("%s: page %q is %q in the row, whose control %d is %s, and the hand has %v", id, cm.Banks[b].Name, tab.label, i+1, k, enc)
						break
					}
				}
			}
		}
	})
	if gone < 20 && gripOnly() == nil {
		t.Errorf("only %d pages gave way", gone)
	}
}

// A strip that joins while its player chooses other strips never leaves its page with the choice of before: read
// before the choice and said after it, the old one undid the press on the page (2026-12-22).
func TestAStripThatJoinsNeverBringsBackTheChoiceOfBefore(t *testing.T) {
	h, d, _ := stripsRig(t, "amino")
	wv := h.winViewOf(d, "osc")
	want := []string{"osc", "fx"}
	chosen := make(chan error, 1)
	setFor(t, &stripsRead, func() { // (the player presses exactly between the read and the saying)
		stripsRead = nil
		go func() { chosen <- h.setStripChoice("amino", want) }()
		select {
		case err := <-chosen: // (it was said meanwhile, and what was read before is said over it)
			chosen <- err
		case <-time.After(300 * time.Millisecond):
		}
	})
	h.stripsLook(wv)
	if err := <-chosen; err != nil {
		t.Fatal(err)
	}
	var said stripsDoc
	wv.mu.Lock()
	json.Unmarshal(wv.strips, &said) //nolint:errcheck
	wv.mu.Unlock()
	if !slices.Equal(said.View, want) {
		t.Fatalf("the page was told %v last, chosen was %v", said.View, want)
	}
}

// A page in a host's window has what its strips set as the host's to set, one that is not has it from Pung.
func TestAHostsPageOfStripsHearsWhatToSet(t *testing.T) {
	h, d, _ := stripsRig(t, "amino")
	for _, host := range []bool{false, true} {
		p := &stripPage{h: h, d: d, host: host, out: &events{end: func() {}, put: func(string, []byte) error { return nil }}, subs: map[string]*stripSub{}, gone: make(chan struct{})}
		p.want([]string{"osc~1"})
		if got := h.winViewOf(d, "osc").hosted(); got != host {
			t.Errorf("host %v: the strip's view is hosted: %v", host, got)
		}
		p.end()
	}
}
