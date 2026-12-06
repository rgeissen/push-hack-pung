//go:build linux

package main

// frame_parity_test.go: the Push's half of the test of a device's window
// (docs/PUNG-MACOS.md). A window is sent each frame as the steps that drew it
// (oprec.go) and draws them again (web/panel.js, replayer). Here every
// module's every page is drawn by Pung's own view, recorded, and written
// twice: the pixels the Push would show, and the steps a window would be
// sent. scripts/frame-parity.py replays the steps in a browser engine and
// compares. A drawing routine that says nothing of what it drew shows up
// there as a hole.
//
//	PUNG_FRAME_PARITY=<out dir>    where the cases go (off unless set)
//	PUNG_FRAME_ONLY=dexed,braids   optional: only these modules
//
// For each module: every page; on a panel with segments, choosing one and
// each segment, and ASSIGN in the first; on a page without segments, ASSIGN
// opened on it, MORE, ROUTES and an LFO's settings; a control touched (the
// card over it) and a notice.

import (
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/push3"
)

func TestFrameParity(t *testing.T) {
	out := os.Getenv("PUNG_FRAME_PARITY")
	if out == "" {
		t.Skip("PUNG_FRAME_PARITY not set")
	}
	os.MkdirAll(out, 0o755)
	probes := cardShotProbes(t)
	only := map[string]bool{}
	for _, id := range strings.Split(os.Getenv("PUNG_FRAME_ONLY"), ",") {
		if id != "" {
			only[id] = true
		}
	}
	initFaces()
	if err := os.WriteFile(filepath.Join(out, "faces.json"), windowFaces(), 0o644); err != nil {
		t.Fatal(err)
	}
	screenMu.Lock()
	screenResults = probes
	screenMu.Unlock()
	var ids []string
	for id, v := range probes {
		if v.Probe != nil && (len(only) == 0 || only[id]) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	var names []string
	n := 0
	// shotFor: one frame of u's, its pixels and its steps, as one window sees
	// them, frame after frame (a group is handed over once)
	shotFor := func(u *surface, id string) func(string) {
		have := newOpHave()
		return func(what string) {
			u.rowsUntil = time.Time{}
			img := u.render(0)
			if u.lastOps == nil {
				t.Errorf("%s %s: the frame was not recorded", id, what)
				return
			}
			n++
			name := fmt.Sprintf("%05d-%s-%s", n, id, unsafeName.ReplaceAllString(what, "-"))
			flat := image.NewNRGBA(img.Bounds())
			draw.Draw(flat, flat.Bounds(), image.Black, image.Point{}, draw.Src)
			draw.Draw(flat, flat.Bounds(), img, img.Bounds().Min, draw.Over)
			f, err := os.Create(filepath.Join(out, name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			png.Encode(f, flat) //nolint:errcheck
			f.Close()
			if err := os.WriteFile(filepath.Join(out, name+".json"), opFrame(u.lastOps, have), 0o644); err != nil {
				t.Fatal(err)
			}
			names = append(names, name)
		}
	}
	for _, id := range ids {
		ovDir, _ := filepath.Abs("../overrides")
		if _, err := os.Stat(filepath.Join("..", "native", id, "push_ui.js")); err == nil {
			ovDir, _ = filepath.Abs("../native")
		}
		vals := map[string]string{}
		for k, x := range probes[id].Probe.Initial {
			vals[k] = x
		}
		if raw, err := os.ReadFile(filepath.Join(cardShotDir, "values", id+".json")); err == nil {
			json.Unmarshal(raw, &vals) //nolint:errcheck
		}
		g := openGallery(t, ovDir, id, probes[id].Probe, vals)
		if g == nil {
			continue
		}
		u, cm := g.u, g.cm
		u.rec = true
		shot := shotFor(u, id)
		pungMap := func() *modMap {
			m := &modMap{Dests: []string{}, dests: map[string]bool{}}
			if mm := parseModMap(probes[id].Probe.Meta["mod_map"]); mm != nil {
				m = mm
			}
			m.Sources = append(m.Sources, pmodSources...)
			return m
		}
		arm := func() {
			u.asg = assignState{m: pungMap(), readAt: time.Now().Add(time.Hour), pm: newPungMod(&Slot{}, false)}
		}
		routeOn := func(keys []string) {
			for _, k := range keys {
				if u.asg.m.reaches(cm, "p_lfo_a", k) {
					on := true
					u.asg.m.Routes = append(u.asg.m.Routes, modRoute{Src: "p_lfo_a", Dst: k, Amount: 0.3, Bipolar: &on})
					return
				}
			}
		}
		segDone, pageDone := map[string]bool{}, false
		for b := range cm.Banks {
			u.setBank(b)
			g.put()
			page := fmt.Sprintf("p%02d-%s", b, cm.Banks[b].Name)
			shot(page)
			if b == 0 { // a control touched: the card over it; and a notice
				u.touched, u.peekEnc, u.peekUntil = 0, 0, time.Now().Add(time.Hour)
				shot(page + "-touched")
				u.touched, u.peekEnc, u.peekUntil = -1, -1, time.Time{}
				u.say("NOTHING IS WRONG|THIS IS A TEST'S NOTICE")
				shot(page + "-notice")
				u.toast = ""
			}
			if c := u.segPanel(); c != nil && !segDone[c.id] {
				segDone[c.id] = true
				u.top(segmentsButton)
				shot(page + "-segments")
				for i, sg := range c.segments {
					u.bottom(i)
					shot(page + "-segment-" + sg.id)
					if i == 0 {
						arm()
						u.asg.on, u.asg.src = true, "p_lfo_a"
						keys := sg.keys
						if len(sg.assign) > 0 {
							keys = sg.assign
						}
						routeOn(keys)
						shot(page + "-assign-" + sg.id)
						u.asg = assignState{}
					}
				}
				u.top(segmentsButton)
			} else if c == nil && !pageDone && len(named(cm.Banks[b].Keys)) > 0 {
				pageDone = true
				arm()
				press(u, push3.CCJogClickRight)
				if u.inner {
					press(u, push3.CCJogClickRight)
				}
				if !u.assignActive() {
					t.Errorf("%s: ASSIGN did not open on page %q", id, cm.Banks[b].Name)
				} else {
					routeOn(cm.Banks[b].Keys)
					shot(page + "-assign")
					u.asg.view = asMore
					shot(page + "-assign-more")
					u.asg.view = asRoutes
					shot(page + "-assign-routes")
					u.asg.view = asLFO
					shot(page + "-assign-lfo")
				}
				u.asg, u.inner = assignState{}, false
			}
		}
	}
	// a device's window's sounds (sounds_win.go): the list with tags and
	// collections, the filter, the search, a sound's tags, COLLECT, a name typed
	if len(only) == 0 || only["window-sounds"] {
		w, u, sb, _ := winTagRig(t)
		u.rec, u.live = true, newLive(u.h)
		u.live.connected.Store(true)
		shot := shotFor(u, "window-sounds")
		cursorOn(sb, "Dust Pad")
		shot("list")
		pressAt(t, w, "filter", 0)
		pressAt(t, w, "group", indexOr(tagFilterGroups, "Sounds"))
		pressAt(t, w, "value", indexOr(sb.swVals(), "Sounds|Bass"))
		shot("filter-bass")
		pressAt(t, w, "value", indexOr(sb.swVals(), "Sounds|Pad"))
		pressAt(t, w, "group", indexOr(tagFilterGroups, "Character"))
		shot("filter-character")
		keys(w, "Escape")
		shot("filtered")
		pressAt(t, w, "filter", 0)
		pressAt(t, w, "clear", 0)
		pressAt(t, w, "filter", 0)
		keys(w, "p", "a")
		shot("search-offer")
		keys(w, "Escape")
		cursorOn(sb, "Dust Pad")
		pressAt(t, w, "tags", 0)
		shot("tags")
		pressAt(t, w, "tbtn", 23)
		shot("tags-add")
		keys(w, "Escape", "Escape")
		pressAt(t, w, "collect", 0)
		shot("collect")
		pressAt(t, w, "card", 1)
		shot("name-suggested")
		keys(w, "G", "i", "g")
		shot("name-typed")
		keys(w, "Enter")
		shot("collect-two")
		keys(w, "Escape")
		pressAt(t, w, "src", srcFavs)
		shot("collections")
	}
	raw, _ := json.Marshal(names)
	if err := os.WriteFile(filepath.Join(out, "cases.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d frames of %d modules", n, len(ids))
	if n < 100 && len(only) == 0 {
		t.Fatalf("only %d frames", n)
	}
}
