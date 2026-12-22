package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// TestHeroFrames records the front page's loops (site/hero.js): each of
// Pung's own instruments' front panel while a chord plays, as its window shows
// it, frame by frame.
//
//	PUNG_HERO_FRAMES=<dir> [PUNG_HERO_ONLY=a,b] go test -run 'TestHeroFrames$' .
//
// writes the steps of each frame, <dir>/<id>/f-NNN.json (20 a second), for scripts/draw-shots.py
// to draw and the site's hero-loops.sh to make into the loops. The panels are drawn as the card pictures are
// (cardshots_test.go): an emulator at a neutral setting Pung makes up, never
// a sound of the player's firmware. What moves is real: the notes on the
// envelopes, the spectrum of the sound fed in, and a cutoff that an LFO of
// the test's own moves (as a module's live_mod would).
// heroMoves: beside the first filter's cutoff, the controls the loop's own
// LFO moves on each panel (a module's live_mod would name them)
var heroMoves = map[string][]string{
	"nodalred": {"resonance", "mix", "lfo1_amount", "fm", "pw"},
	"xenia":    {"w1_start_w", "w2_start_w", "f1_resonance"},
	"vavra":    {"o1_detune", "o2_detune", "f1_resonance"},
	"ostirus":  {"filter1_resonance", "osc_balance", "cutoff2", "soft1"},
	"vivace":   {"osc_1_wave_frame", "osc_2_wave_frame", "filter_1_resonance"},
}

// heroSweeps: a control the loop's LFO takes across most of its range, where the small swing of heroMoves
// would hardly show: Vivace is the first panel a visitor sees, and both its wavetables are to be seen
// travelling through their frames (the owner, 2026-11-27). Each is given as the middle and half the width of
// its sweep (of the control's range), the seconds one turn takes (a whole part of the loop's four, so the
// loop closes) and where in the turn it starts.
type heroSweep struct{ mid, half, period, phase float64 }

var heroSweeps = map[string]map[string]heroSweep{
	"vivace": {
		"osc_1_wave_frame": {0.50, 0.44, 4, -math.Pi / 2}, // from its first frame to its last and back, once a loop
		"osc_2_wave_frame": {0.50, 0.40, 2, math.Pi / 2},  // twice a loop, the other way round
	},
}

func (w heroSweep) at(tsec float64) float64 {
	return w.mid + w.half*math.Sin(2*math.Pi*tsec/w.period+w.phase)
}

// heroReports: what a module's engine would say of itself while it plays, for a panel that reads that and not a
// knob. Vivace's tables are drawn at "wave_pos" (where in its table each oscillator plays, 0..1; 2: off).
var heroReports = map[string]func(tsec float64) map[string]string{
	"vivace": func(tsec float64) map[string]string {
		w := heroSweeps["vivace"]
		return map[string]string{"wave_pos": fmt.Sprintf(`{"pos":[%.4f,%.4f,2]}`, w["osc_1_wave_frame"].at(tsec), w["osc_2_wave_frame"].at(tsec))}
	},
}

func TestHeroFrames(t *testing.T) {
	out := os.Getenv("PUNG_HERO_FRAMES")
	if out == "" {
		t.Skip("PUNG_HERO_FRAMES not set")
	}
	t.Setenv("PUNG_GALLERY_LOOK", lookStrip)
	const fps, seconds = 20, 4.0
	probes := cardShotProbes(t)
	screenMu.Lock()
	screenResults = probes
	screenMu.Unlock()
	initFaces()
	ids := []string{"nodalred", "ostirus", "vavra", "xenia", "vivace", "sextant", "tinypro5"}
	if only := os.Getenv("PUNG_HERO_ONLY"); only != "" {
		ids = strings.Split(only, ",")
	}
	os.MkdirAll(out, 0o755) //nolint:errcheck
	if err := os.WriteFile(filepath.Join(out, "faces.json"), windowFaces(), 0o644); err != nil {
		t.Fatal(err)
	}
	index := map[string]any{}
	for _, id := range ids {
		v := probes[id]
		if v.Probe == nil {
			t.Errorf("%s: no probe record (scripts/screens/probes.json)", id)
			continue
		}
		raw := cardShotValues(id, v.Probe)
		if k := cardShotKinds()[id]; k.Name != "" {
			galleryKinds[id], galleryNames[id] = k.Kind, k.Name
		}
		ovDir := t.TempDir()
		for _, d := range []string{"../native", "../overrides"} {
			if _, err := os.Stat(filepath.Join(d, id, "push_ui.js")); err == nil {
				ovDir, _ = filepath.Abs(d)
			}
		}
		g := openGallery(t, ovDir, id, v.Probe, raw)
		if g == nil {
			continue
		}
		u, cm := g.u, g.cm
		var keys []string
		if b := &cm.Banks[u.bank]; b.Compartment != "" && g.set.compartment(b.Compartment) != nil {
			_, keys = g.set.compartment(b.Compartment).pageScreen(b.Page)
		} else {
			keys = b.Keys
		}
		if dump := os.Getenv("PUNG_HERO_KEYS"); dump != "" { // what the panel reads, to make up a sound for it
			type kv struct {
				Key, Value, Type string
				Min, Max         float64
				Options          []string `json:",omitempty"`
			}
			var list []kv
			for _, k := range keys {
				e := kv{Key: k, Value: raw[k]}
				if m := cm.Params[k]; m != nil {
					e.Type, e.Min, e.Max, e.Options = m.Type, m.Min, m.Max, m.Options
				}
				list = append(list, e)
			}
			b, _ := json.MarshalIndent(list, "", " ")
			os.WriteFile(filepath.Join(dump, id+".json"), b, 0o644) //nolint:errcheck
		}
		// the cutoffs an LFO of the test's own moves
		var cutoffs []string
		for _, k := range keys {
			if m := cm.Params[k]; m != nil && m.Type != "enum" && m.Max > m.Min && strings.Contains(k, "cutoff") && !strings.Contains(k, "2") {
				cutoffs = append(cutoffs, k)
			}
		}
		// and what else an LFO of the test's own moves, so the panel shows what a sound's modulation looks like on it
		for _, k := range heroMoves[id] {
			if m := cm.Params[k]; m != nil && m.Type != "enum" && m.Max > m.Min {
				cutoffs = append(cutoffs, k)
			}
		}
		sort.Strings(cutoffs)
		at0 := ovValuesOf(cm, cutoffs, func(k string) (string, bool) { x, ok := raw[k]; return x, ok })
		s := &Slot{}
		ls := &liveSession{slot: s, pics: map[string]*livePic{}, subs: map[chan []byte]bool{}, running: true} // (ticked here, by the film's own clock)
		u.sess = ls
		fdir := filepath.Join(out, id)
		os.RemoveAll(fdir)       //nolint:errcheck
		os.MkdirAll(fdir, 0o755) //nolint:errcheck
		render := func(tsec float64) []byte {
			if say := heroReports[id]; say != nil {
				for k, v := range say(tsec) {
					raw[k] = v
				}
			}
			mod := map[string]string{}
			for i, k := range cutoffs {
				m := cm.Params[k]
				if sw, ok := heroSweeps[id][k]; ok {
					mod["synth:"+k] = fmt.Sprint(m.Min + sw.at(tsec)*(m.Max-m.Min))
					continue
				}
				// two turns a loop, each key a little behind the last
				lfo := math.Sin(2*math.Pi*tsec/2.0 - 0.9*float64(i))
				f := math.Max(0.05, math.Min(0.95, at0[k].Frac+0.2*lfo))
				mod["synth:"+k] = fmt.Sprint(m.Min + f*(m.Max-m.Min))
			}
			ls.mu.Lock()
			ls.out.Mod = mod
			ls.mu.Unlock()
			g.put()
			u.rowsUntil = time.Time{}
			u.render(0)
			if u.lastOps == nil || !u.strip.on {
				t.Fatalf("%s: not drawn as a strip", id)
			}
			return opFrame(u.lastOps, newOpHave())
		}
		render(0) // registers its pictures with the sound's session
		// a chord a moment in, held, let go: the loop ends as it began, at rest
		type ev struct {
			at   float64
			note byte
			on   bool
		}
		evs := []ev{{0.25, 57, true}, {0.36, 60, true}, {0.47, 64, true}, {2.05, 57, false}, {2.05, 60, false}, {2.05, 64, false}}
		ei, ph, held := 0, 0.0, 0
		level := 0.0
		start := time.Now()
		n := int(fps * seconds)
		var pages []cardShotPage
		for f := 0; f < n; f++ {
			due := start.Add(time.Duration(float64(f) / fps * float64(time.Second)))
			time.Sleep(time.Until(due))
			tsec := float64(f) / fps
			for ei < len(evs) && evs[ei].at <= tsec {
				e := evs[ei]
				if e.on {
					s.live.trackMidi([]byte{0x90, e.note, 104})
					held++
				} else {
					s.live.trackMidi([]byte{0x80, e.note, 0})
					held--
				}
				ei++
			}
			// the sound, as loud as the notes: up fast, away slowly
			target := 0.0
			if held > 0 {
				target = 0.5
			}
			if target > level {
				level += (target - level) * 0.6
			} else {
				level += (target - level) * 0.12
			}
			if level > 0.002 {
				blk := block(float32(level), 220, moduleRate/fps, &ph)
				ph2 := ph * 2.01
				for i, x := range block(float32(level*0.5), 441, moduleRate/fps, &ph2) {
					blk[i] += x
				}
				s.live.feedAudio(blk)
			} else {
				s.live.feedAudio(make([]float32, 2*moduleRate/fps))
			}
			ls.tick()
			if err := os.WriteFile(filepath.Join(fdir, fmt.Sprintf("f-%03d.json", f)), render(tsec), 0o644); err != nil {
				t.Fatal(err)
			}
			pages = append(pages, cardShotPage{File: fmt.Sprintf("f-%03d.png", f)})
		}
		index[id] = map[string]any{"look": lookStrip, "light": false, "width": 1920, "pages": pages}
		t.Logf("%s: %d frames, cutoffs %v", id, n, cutoffs)
	}
	raw, _ := json.MarshalIndent(index, "", " ")
	os.WriteFile(filepath.Join(out, "index.json"), raw, 0o644) //nolint:errcheck
}
