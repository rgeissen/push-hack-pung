//go:build cgo

package main

import (
	"math"
	"testing"
)

func TestTheToneBehindAnInstrument(t *testing.T) {
	const rate, n = 44100, 256
	// a low and a high tone together; how loud each is after a second of slide and pressure
	hear := func(slide, press float64) (low, high, step float64) {
		tn := newTone()
		var re, im [2]float64
		last := 0.0
		for b := range 200 {
			if b == 40 {
				tn.set(slide, press)
			}
			buf := make([]float32, 2*n)
			for i := range n {
				at := float64(b*n+i) / rate
				v := float32(0.1*math.Sin(2*math.Pi*110*at) + 0.1*math.Sin(2*math.Pi*6000*at))
				buf[2*i], buf[2*i+1] = v, v
			}
			in := append([]float32(nil), buf...)
			tn.run(buf)
			if b < 40 {
				for i := range buf {
					if buf[i] != in[i] {
						t.Fatal("at rest a sample was touched")
					}
				}
			}
			for i := range n {
				at := float64(b*n+i) / rate
				if b >= 100 {
					for j, f := range []float64{110, 6000} {
						re[j] += float64(buf[2*i]) * math.Cos(2*math.Pi*f*at)
						im[j] += float64(buf[2*i]) * math.Sin(2*math.Pi*f*at)
					}
				}
				// the change of loudness itself, without a jump where a block begins
				if i == 0 && b > 0 {
					step = math.Max(step, math.Abs(float64(buf[0]-in[0])-last))
				}
				last = float64(buf[2*i] - in[2*i])
			}
		}
		db := func(j int) float64 { return 20 * math.Log10(2*math.Hypot(re[j], im[j])/float64(100*n)/0.1) }
		return db(0), db(1), step
	}
	for _, c := range []struct{ slide, press, lowMin, lowMax, highMin, highMax float64 }{
		{1, 0, -3, 0, 9, 14},
		{-1, 0, -1, 1, -30, -12},
		{0, 1, 4, 6, 8, 11},
		{0.5, 0, -2, 0, 4, 7},
	} {
		low, high, step := hear(c.slide, c.press)
		t.Logf("slide %.1f press %.1f: low %+.1f dB, high %+.1f dB, largest step at a block's edge %.3f", c.slide, c.press, low, high, step)
		if low < c.lowMin || low > c.lowMax || high < c.highMin || high > c.highMax {
			t.Errorf("slide %.1f press %.1f: low %+.1f, high %+.1f", c.slide, c.press, low, high)
		}
	}
	// and back at rest it is out of the way again
	tn := newTone()
	tn.set(1, 1)
	buf := make([]float32, 2*n)
	for range 50 {
		tn.run(buf)
	}
	tn.set(0, 0)
	for range 100 {
		tn.run(buf)
	}
	for i := range buf {
		buf[i] = float32(i) / 1000
	}
	in := append([]float32(nil), buf...)
	tn.run(buf)
	for i := range buf {
		if buf[i] != in[i] {
			t.Fatal("back at rest it still touches the sound")
		}
	}
}

func TestWhatASoundUsesItself(t *testing.T) {
	for _, c := range []struct {
		name         string
		mm           string
		params       map[string]string
		slide, press bool
	}{
		{"nothing said", "", nil, false, false},
		{"a matrix with neither", `{"sources":[{"id":"lfo1","name":"LFO 1"}],"routes":[{"src":"lfo1","dst":"cutoff","amount":0.5}]}`, nil, false, false},
		{"the family's", `{"sources":[{"id":"slide","name":"Slide"},{"id":"press","name":"Pressure"}],"routes":[{"src":"slide","dst":"cut","amount":0.3},{"src":"press","dst":"amp","amount":0}]}`, nil, true, false},
		{"a route switched off", `{"sources":[{"id":"slide","name":"Slide"}],"routes":[{"src":"slide","dst":"cut","amount":0.3,"on":false},{"src":"press","dst":"amp","amount":0.2,"on":true}]}`, nil, false, true},
		{"by its name", `{"sources":[{"id":"aftertouch","name":"Aftertouch"}],"routes":[{"src":"aftertouch","dst":"x","amount":-0.2}]}`, nil, false, true},
		{"a control of its own", "", map[string]string{"at_cut": "0.4"}, false, true},
		{"that stands at nothing", "", map[string]string{"at_cut": "0.00", "press_bright": "0"}, false, false},
		{"a choice is no use", "", map[string]string{"at_preset": "3", "press_dest": "2", "compression": "0.9", "flat_cut": "1"}, false, false},
	} {
		if s, p := soundUses("", c.mm, c.params); s != c.slide || p != c.press {
			t.Errorf("%s: slide %v pressure %v", c.name, s, p)
		}
	}
}

func TestASoundSaysItself(t *testing.T) {
	const m = `{"sources":[{"id":"slide","name":"Slide"}],"routes":[{"src":"slide","dst":"cut","amount":0.3}]}`
	for said, want := range map[string][2]bool{"none": {false, false}, "slide": {true, false}, "press": {false, true}, "slide press": {true, true}, "": {true, false}} {
		if s, p := soundUses(said, m, nil); s != want[0] || p != want[1] {
			t.Errorf("%q: slide %v pressure %v", said, s, p)
		}
	}
}

func TestTheNewestFingersTone(t *testing.T) {
	n := func(v int) *int { return &v }
	k := keyHands{tone: map[int]*keyTone{1: {slide: true, press: true}}}
	at := func(s, p float64) {
		t.Helper()
		if x := k.tone[1]; math.Abs(x.s-s) > 0.01 || math.Abs(x.p-p) > 0.01 {
			t.Errorf("slide %.2f pressure %.2f, not %.2f and %.2f", x.s, x.p, s, p)
		}
	}
	k.play("ipad", 1, false, 0, keyEvent{Finger: "a", Note: 60, Vel: 90, On: true, Slide: n(64), Press: n(0)})
	at(0, 0)
	k.play("ipad", 1, false, 0, keyEvent{Finger: "a", Slide: n(127), Press: n(127)})
	at(1, 1)
	k.play("ipad", 1, false, 0, keyEvent{Finger: "a", Off: true})
	at(1, 1) // its note dies away as it was
	k.play("ipad", 1, false, 0, keyEvent{Finger: "b", Note: 62, Vel: 90, On: true, Slide: n(64), Press: n(0)})
	at(0, 0)
	k.play("ipad", 1, false, 0, keyEvent{Finger: "b", Slide: n(0), Press: n(0)})
	at(-1, 0)
}
