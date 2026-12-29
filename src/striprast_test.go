package main

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// rasFrames: the frames TestCardShots kept (make screens: build/shots), as groups again
func rasFrames(t testing.TB, dir string) (names []string, frames map[string]*opGroup) {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(dir, "*", "*.json"))
	frames = map[string]*opGroup{}
	for _, p := range files {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var m struct {
			Defs map[string]json.RawMessage
			Ops  json.RawMessage
		}
		if json.Unmarshal(raw, &m) != nil || m.Ops == nil {
			continue
		}
		top := &opGroup{raw: m.Ops}
		var all []*opGroup
		for id, d := range m.Defs {
			all = append(all, &opGroup{id: id, raw: d})
		}
		for _, g := range all {
			g.kids = all
		}
		top.kids = all
		n := strings.TrimSuffix(strings.TrimPrefix(p, dir+string(filepath.Separator)), ".json")
		names, frames[n] = append(names, n), top
	}
	sort.Strings(names)
	return names, frames
}

// TestStripRaster writes what the Push would show of every instrument's pictures: PUNG_RASTER=<dir of TestCardShots> PUNG_RASTER_OUT=<dir>
// (scripts/strip-raster.py holds them against WebKit's), and says how long a frame takes.
func TestStripRaster(t *testing.T) {
	in, out := os.Getenv("PUNG_RASTER"), os.Getenv("PUNG_RASTER_OUT")
	if in == "" {
		t.Skip("PUNG_RASTER not set")
	}
	names, frames := rasFrames(t, in)
	if g, err := strconv.ParseFloat(os.Getenv("PUNG_RASTER_INK"), 64); err == nil {
		rasInk = inkOf(g)
	}
	r := newStripRaster()
	type took struct {
		name        string
		cold, again time.Duration
	}
	var all []took
	for _, n := range names {
		a := time.Now()
		img := r.draw(frames[n], scrW, scrH)
		b := time.Now()
		best := time.Hour
		for i := 0; i < 5; i++ {
			c := time.Now()
			r.draw(frames[n], scrW, scrH)
			best = min(best, time.Since(c))
		}
		all = append(all, took{n, b.Sub(a), best})
		if out == "" {
			continue
		}
		p := filepath.Join(out, n+".png")
		os.MkdirAll(filepath.Dir(p), 0o755)
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, img) //nolint:errcheck
		f.Close()
	}
	sort.Slice(all, func(i, k int) bool { return all[i].again > all[k].again })
	var sum time.Duration
	for _, x := range all {
		sum += x.again
	}
	t.Logf("%d frames: %v on average, the slowest %v %v (first time %v), half are under %v", len(all), sum/time.Duration(len(all)), all[0].name, all[0].again, all[0].cold, all[len(all)/2].again)
	sort.Slice(all, func(i, k int) bool { return all[i].cold > all[k].cold })
	t.Logf("drawn the first time: at worst %v %v", all[0].name, all[0].cold)
}
