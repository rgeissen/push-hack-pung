package main

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The Rack does not ask a silent effect (rack_rt.c, fx_at_rest), in a chain and on the master: played through a real
// chain (an instrument into a reverb, a reverb over the mix) in a process of its own, against the modules that are
// built. The second chord must be the one a rack that never rests gives; and while nothing sounds, it must have rested.
func TestTheRackRestsASilentEffect(t *testing.T) {
	dir := os.Getenv("PUNG_TEST_MODULES")
	if dir == "" {
		dir, _ = filepath.Abs(filepath.Join("..", "build", "modules"))
	}
	if child := os.Getenv("PUNG_RACKREST_CHILD"); child != "" {
		rackRestChild(t, child)
		return
	}
	for _, f := range []string{"chain/dsp.so", "audio_fx/freeverb/freeverb.so", "sound_generators/braids/dsp.so"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Skipf("no chain host, Freeverb and Braids in %s", dir)
		}
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestTheRackRestsASilentEffect$", "-test.v")
	cmd.Env = append(os.Environ(), "PUNG_RACKREST_CHILD="+dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out[max(0, len(out)-1500):])
	}
}

func rackRestChild(t *testing.T, dir string) {
	if err := engineInit(filepath.Join(dir, "chain")); err != nil {
		t.Fatalf("the chain host: %v", err)
	}
	// plays a chord, falls silent for three seconds, plays it again; the second chord, and how often something rested
	play := func(rest int) ([]float32, uint32) {
		const syn, fx, over = 0, 1, 2
		for i, m := range []string{"synth:module=braids", "fx1:module=freeverb", "fx1:module=freeverb"} {
			if err := cSlotCreate(i); err != nil {
				t.Fatal(err)
			}
			k, v, _ := strings.Cut(m, "=")
			cSet(i, k, v)
		}
		rt := newRackRT()
		defer rt.free()
		rt.editBegin()
		rt.editChain(0, []int32{syn, fx}, []int32{rackKindOf("sound_generator"), rackKindOf("audio_fx")}, []int32{0, 0}, -1, -1, 0, 127, 1, 127, 0, 1, 0, false, false)
		rt.editMaster([]int32{over}, []int32{0}, 1, false)
		rt.editCount(1)
		rt.commit()
		for _, s := range []int{fx, over} {
			rt.setRest(s, rest)
		}
		l, r := make([]float32, 128), make([]float32, 128)
		var out []float32
		run := func(blocks int, keep bool) {
			for i := 0; i < blocks; i++ {
				rt.render(l, r, 128, 44100)
				if keep {
					out = append(out, l...)
				}
			}
		}
		run(200, false) // it settles
		chord := func(on bool) {
			for _, n := range []byte{48, 55, 60} {
				if on {
					rt.midiTo(-1, []byte{0x90, n, 100}, -1)
				} else {
					rt.midiTo(-1, []byte{0x80, n, 0}, -1)
				}
			}
		}
		chord(true)
		run(170, false)
		chord(false)
		run(6*344, false) // six seconds: the tails end, then it rests
		chord(true)
		run(170, true)
		chord(false)
		run(10, false)
		rested := rt.rested()
		for i := 0; i < 3; i++ {
			cSlotDestroy(i)
		}
		return out, rested
	}
	level := func(x []float32) float64 {
		e := 0.0
		for _, v := range x {
			e += float64(v) * float64(v)
		}
		return 10 * math.Log10(e/float64(len(x))+1e-20)
	}
	awake, none := play(0)
	if none != 0 {
		t.Errorf("told never to rest, it rested for %d blocks", none)
	}
	again, _ := play(0)
	rested, n := play(44100 / 2)
	if n < 500 {
		t.Errorf("through seconds of silence the two effects rested for %d blocks together only", n)
	}
	if level(awake) < -50 {
		t.Fatalf("the chord is not heard (%.0f dB): nothing was tried", level(awake))
	}
	diff := func(a, b []float32) float64 {
		d := make([]float32, len(a))
		for i := range a {
			d[i] = a[i] - b[i]
		}
		return level(d) - level(a)
	}
	own, got := diff(awake, again), diff(awake, rested)
	t.Logf("the second chord: %.1f dB; two racks that never rest differ by %.0f dB of it, a rested one by %.0f dB; %d blocks rested", level(awake), own, got, n)
	if got > math.Max(-60, own+6) {
		t.Errorf("rested, the second chord differs by %.0f dB from the one of a rack that never rests (which differs from itself by %.0f dB)", got, own)
	}
}

// A level goes where it is put without a step: a fader under a finger is heard moving, not crackling (the owner, 2026-12-29: the
// sliders of the Rack are heard while they move). The same chord with and without the change, sample against sample.
func TestALevelMovesWithoutAStep(t *testing.T) {
	dir := os.Getenv("PUNG_TEST_MODULES")
	if dir == "" {
		dir, _ = filepath.Abs(filepath.Join("..", "build", "modules"))
	}
	if child := os.Getenv("PUNG_RACKLEVEL_CHILD"); child != "" {
		rackLevelChild(t, child)
		return
	}
	for _, f := range []string{"chain/dsp.so", "sound_generators/braids/dsp.so"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Skipf("no chain host and Braids in %s", dir)
		}
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestALevelMovesWithoutAStep$", "-test.v")
	cmd.Env = append(os.Environ(), "PUNG_RACKLEVEL_CHILD="+dir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out[max(0, len(out)-1500):])
	}
	t.Logf("%s", out)
}

func rackLevelChild(t *testing.T, dir string) {
	if err := engineInit(filepath.Join(dir, "chain")); err != nil {
		t.Fatalf("the chain host: %v", err)
	}
	const at, blocks = 100, 160
	play := func(change func(gain, pan, master *float64, mute *bool)) []float32 {
		if err := cSlotCreate(0); err != nil {
			t.Fatal(err)
		}
		cSet(0, "synth:module", "braids")
		rt := newRackRT()
		defer rt.free()
		gain, pan, master, mute := 1.0, 0.0, 1.0, false
		publish := func() {
			rt.editBegin()
			rt.editChain(0, []int32{0}, []int32{rackKindOf("sound_generator")}, []int32{0}, -1, -1, 0, 127, 1, 127, 0, gain, pan, mute, false)
			rt.editMaster(nil, nil, master, false)
			rt.editCount(1)
			rt.commit()
		}
		publish()
		l, r := make([]float32, 128), make([]float32, 128)
		var out []float32
		for i := 0; i < 200; i++ {
			rt.render(l, r, 128, 44100)
		}
		rt.midiTo(-1, []byte{0x90, 48, 100}, -1)
		for i := 0; i < at+blocks; i++ {
			if i == at && change != nil {
				change(&gain, &pan, &master, &mute)
				publish()
			}
			rt.render(l, r, 128, 44100)
			if i >= at {
				out = append(out, l...)
			}
		}
		return out
	}
	plain := play(nil)
	for name, c := range map[string]struct {
		do func(gain, pan, master *float64, mute *bool)
		to float64
	}{
		"a chain to -20 dB":    {func(g, _, _ *float64, _ *bool) { *g = 0.1 }, 0.1},
		"the master to -20 dB": {func(_, _, m *float64, _ *bool) { *m = 0.1 }, 0.1},
		"a chain muted":        {func(_, _, _ *float64, m *bool) { *m = true }, 0},
		"a chain to the right": {func(_, p, _ *float64, _ *bool) { *p = 1 }, 0},
	} {
		got := play(c.do)
		last, step, n, was := 1.0, 0.0, 0, 0
		for i, a := range plain {
			if math.Abs(float64(a)) < 0.02 {
				continue
			}
			q := float64(got[i]) / float64(a)
			if n++; n > 1 {
				step = math.Max(step, math.Abs(q-last)/float64(i-was)) // (per sample: where the wave crosses nothing a few are passed over)
			}
			last, was = q, i
		}
		loud, first := 0.0, float64(got[0])/float64(plain[0])
		for _, a := range plain {
			loud = math.Max(loud, math.Abs(float64(a)))
		}
		end := 0.0
		for i := len(got) - 1280; i < len(got); i++ {
			end = math.Max(end, math.Abs(float64(got[i])-c.to*float64(plain[i])))
		}
		t.Logf("%s: %d samples, first %.3f of what it was, largest step %.4f, in the end %.6f off", name, n, first, step, end)
		if loud < 0.05 || n < 1000 {
			t.Fatalf("nothing sounded: %.4f", loud)
		}
		if step > 0.006 || first < 0.9 || end > 1e-4 || math.Abs(last-c.to) > 0.002 {
			t.Errorf("%s: a step of %.3f, or not where it was put (%.4f, wanted %.3f, %.6f off)", name, step, last, c.to, end)
		}
	}
}
