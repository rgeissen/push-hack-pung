package main

import (
	"fmt"
	"math/rand"
	"os"
	"strings"
	"testing"
)

func foldText(ms [][]byte) string {
	var s []string
	for _, m := range ms {
		s = append(s, fmt.Sprintf("%x", m))
	}
	return strings.Join(s, " ")
}

// An instrument that listens on one channel follows the newest finger: what
// the others do does not pull at it, and a new note never takes over a bend.
func TestTheNewestFingerLeads(t *testing.T) {
	for _, c := range []struct {
		name string
		say  [][2]string // a message in, what comes out
	}{
		{"one channel is as it was", [][2]string{
			{"90 3c 64", "903c64"}, {"e0 00 50", "e00050"}, {"d0 40", "d040"}, {"b0 4a 30", "b04a30"},
			{"b0 01 20", "b00120"}, {"80 3c 00", "803c00"}, {"e0 00 40", "e00040"}}},
		{"a wheel on another channel with nothing held", [][2]string{{"e3 00 50", "e00050"}, {"93 3c 64", "903c64"}, {"e3 00 40", "e00040"}}},
		{"the second finger begins in tune, the first no longer pulls", [][2]string{
			{"91 3c 64", "903c64"}, {"e1 00 50", "e00050"},
			{"92 40 64", "e00040 904064"}, {"e1 00 60", ""}, {"e2 00 44", "e00044"},
			{"82 40 00", "804000 e00060"}}},
		{"channel 1 speaks for all", [][2]string{
			{"91 3c 64", "903c64"}, {"e1 00 50", "e00050"}, {"e0 00 48", "e00058"}, {"d0 20", "d020"}, {"d1 10", ""}, {"d1 30", "d030"}}},
		{"one key under two fingers", [][2]string{
			{"91 3c 64", "903c64"}, {"92 3c 50", "903c50"}, {"81 3c 00", ""}, {"82 3c 00", "803c00"}}},
		{"all notes off", [][2]string{{"95 3c 64", "903c64"}, {"b5 7b 00", "b07b00"}, {"85 3c 00", "803c00"}}},
		{"a full bend and channel 1's stay within a bend", [][2]string{{"91 3c 64", "903c64"}, {"e1 7f 7f", "e07f7f"}, {"e0 7f 7f", ""}}},
	} {
		f := newMidiFold()
		for i, s := range c.say {
			var in []byte
			for _, h := range strings.Fields(s[0]) {
				var b int
				fmt.Sscanf(h, "%x", &b)
				in = append(in, byte(b))
			}
			if got := foldText(f.say(in, 0)); got != s[1] {
				t.Errorf("%s: %d. %s gave %q, not %q", c.name, i+1, s[0], got, s[1])
			}
		}
	}
}

// Whatever is played, a key that is up on every channel is up in the instrument.
func TestNoKeyHangsBehindTheFold(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for run := range 400 {
		f := newMidiFold()
		var held [16][128]bool
		down := map[byte]bool{}
		say := func(m ...byte) {
			out := f.say(m, 5)
			if len(out) > 4 {
				t.Fatal("more messages than there is room for")
			}
			for _, o := range out {
				if o[0]&0x0F != 5 {
					t.Fatalf("%x is not on the instrument's channel", o)
				}
				if o[0]&0xF0 == 0x90 && o[2] > 0 {
					down[o[1]] = true
				} else if o[0]&0xF0 == 0x80 || o[0]&0xF0 == 0x90 {
					delete(down, o[1])
				}
			}
		}
		for range 300 {
			ch, k := byte(r.Intn(16)), byte(40+r.Intn(40))
			switch r.Intn(4) {
			case 0:
				say(0x90|ch, k, 100)
				held[ch][k] = true
			case 1:
				say(0x80|ch, k, 0)
				held[ch][k] = false
			case 2:
				say(0xE0|ch, byte(r.Intn(128)), byte(r.Intn(128)))
			default:
				say(0xD0|ch, byte(r.Intn(128)))
			}
		}
		for ch := range held {
			for k, on := range held[ch] {
				if on {
					say(0x90|byte(ch), byte(k), 0)
				}
			}
		}
		if len(down) > 0 {
			t.Fatalf("run %d: keys %v hang", run, down)
		}
	}
}

// An instrument that makes its channels one itself does it by the same rule.
func TestTheFoldIsTheSameEverywhere(t *testing.T) {
	want, err := os.ReadFile("mpefold.h")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile("../native/vivace/dsp/mpefold.h"); err != nil || string(got) != string(want) {
		t.Error("native/vivace/dsp/mpefold.h is not src/mpefold.h: copy it", err)
	}
}
