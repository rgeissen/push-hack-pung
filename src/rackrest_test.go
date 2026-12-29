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
