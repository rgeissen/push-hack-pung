package main

import (
	"strconv"
	"strings"
	"testing"
)

func keyText(ms []keyMsg) string {
	var b [][]byte
	for _, m := range ms {
		b = append(b, m.msg)
	}
	return foldText(b)
}

// A finger's note begins in tune, bends by itself and is let go the way it was struck.
func TestAFingerIsFollowed(t *testing.T) {
	type step struct {
		mpe  bool
		e    keyEvent
		want string
	}
	on := func(f string, n int) keyEvent { return keyEvent{Finger: f, Note: n, Vel: 90, On: true} }
	off := func(f string) keyEvent { return keyEvent{Finger: f, Off: true} }
	bend := func(f string, b float64) keyEvent { return keyEvent{Finger: f, Bend: b} }
	for name, steps := range map[string][]step{
		"an instrument that reads MPE": {
			{true, on("a", 60), "e10040 d100 913c5a"},
			{true, on("b", 64), "e20040 d200 92405a"},
			{true, bend("a", 12), "e10050"}, // a quarter of 48
			{true, bend("a", 12), ""},
			{true, bend("b", -1), "e2553e"},
			{false, off("a"), "813c40"}, // as it was struck, whatever the switch says now
			{true, on("a", 62), "e30040 d300 933e5a"},
			{true, on("a", 65), ""},
			{true, bend("x", 1), ""},
		},
		"an instrument on one channel": {
			{false, on("a", 60), "903c5a"},
			{false, bend("a", 1), "e00060"},
			{false, on("b", 64), "e00040 90405a"},
			{false, bend("a", 2), ""},
			{false, off("b"), "804040 e07f7f"},
			{false, off("a"), "803c40"},
		},
	} {
		var k keyHands
		for i, s := range steps {
			got := k.play("ipad", 3, s.mpe, 0, s.e)
			if keyText(got) != s.want || len(got) > 0 && got[0].chain != 3 {
				t.Errorf("%s: %d. %+v gave %q, not %q", name, i+1, s.e, keyText(got), s.want)
			}
		}
	}
}

// Sixteen fingers, and the hand taken away: nothing hangs, and another hand's keys stay.
func TestAHandLifted(t *testing.T) {
	var k keyHands
	for i := range 16 {
		k.play("ipad", 1, true, 0, keyEvent{Finger: string(rune('a' + i)), Note: 40 + i, Vel: 80, On: true})
	}
	k.play("page", 1, true, 0, keyEvent{Finger: "a", Note: 90, Vel: 80, On: true})
	var out []keyMsg
	n := k.letGo(&out, "ipad", true, -1)
	if n != 16 || len(k.down) != 1 {
		t.Errorf("%d let go, %d fingers left", n, len(k.down))
	}
}

// The family's instruments name their own range, and no finger is on the channel that speaks for an upper zone.
func TestTheInstrumentsOwnRange(t *testing.T) {
	var k keyHands
	for i := range 14 {
		m := k.play("ipad", 1, true, 24, keyEvent{Finger: string(rune('a' + i)), Note: 40 + i, Vel: 80, On: true})
		if ch := m[0].msg[0] & 15; ch < 1 || ch > 14 {
			t.Errorf("a finger on channel %d", ch+1)
		}
	}
	if m := k.play("ipad", 1, true, 48, keyEvent{Finger: "a", Bend: 12}); keyText(m) != "e10060" {
		t.Errorf("an octave of 24 is half a bend, not %s", keyText(m))
	}
	for v, want := range map[string]string{"0": "on", "Auto": "on", "1": "on", "MPE": "on", "2": "off", "Each Channel": "off", "3": "off", "One": "off"} {
		if got := keySwitch("synth:midi_channels", v); got != want {
			t.Errorf("midi_channels %s: %s", v, got)
		}
	}
	if keySwitch("synth:mpe", "0") != "off" || keySwitch("synth:mpe_enabled", "1") != "on" {
		t.Error("a plain switch is read wrong")
	}
}

// Slide and pressure are a finger's own too, and only a hand that plays them sends them.
func TestAFingersSlideAndPressure(t *testing.T) {
	n := func(v int) *int { return &v }
	for _, c := range []struct {
		mpe  bool
		want []string
	}{
		{true, []string{"e10040 d100 b14a40 913c5a", "b14a60", "d130", "", "e20040 d200 b24a40 92405a", "b14a70"}},
		{false, []string{"b04a40 903c5a", "b04a60", "d030", "", "d000 b04a40 90405a", ""}},
	} {
		var k keyHands
		for i, e := range []keyEvent{
			{Finger: "a", Note: 60, Vel: 90, On: true, Slide: n(64), Press: n(0)},
			{Finger: "a", Slide: n(96), Press: n(0)},
			{Finger: "a", Slide: n(96), Press: n(48)},
			{Finger: "a", Slide: n(96), Press: n(48)},
			{Finger: "b", Note: 64, Vel: 90, On: true, Slide: n(64), Press: n(0)},
			{Finger: "a", Slide: n(112), Press: n(48)}, // folded, the newest finger leads: nothing
		} {
			m := k.play("ipad", 1, c.mpe, 0, e)
			if keyText(m) != c.want[i] {
				t.Errorf("mpe %v: %d. gave %q, not %q", c.mpe, i+1, keyText(m), c.want[i])
			}
		}
	}
}

// How a hand keeps its notes: what sounds after each step ("+a60": finger a on key 60, "-a": it lifts).
func TestAHandKeepsItsNotes(t *testing.T) {
	yes, no := true, false
	for name, steps := range map[string][][2]string{
		"off":     {{"+a60", "60"}, {"+b64", "60 64"}, {"-a", "64"}, {"-b", ""}},
		"on":      {{"+a60", "60"}, {"-a", "60"}, {"+b64", "60 64"}, {"-b", "60 64"}, {"+c60", "64"}, {"-c", "64"}, {"off", ""}},
		"one":     {{"+a60", "60"}, {"-a", "60"}, {"+b64", "64"}, {"-b", "64"}, {"+c67", "67"}, {"+d72", "67 72"}, {"-c", "67 72"}, {"+e48", "48 72"}, {"off", "48 72"}, {"-d", "48"}, {"-e", ""}},
		"next":    {{"+a60", "60"}, {"+b64", "60 64"}, {"-a", "60 64"}, {"+c67", "60 64 67"}, {"-b", "60 64 67"}, {"-c", "60 64 67"}, {"+d62", "62"}, {"+e65", "62 65"}, {"-d", "62 65"}, {"off", "65"}, {"-e", ""}},
		"sustain": {{"+a60", "60"}, {"-a", "60"}, {"+b60", "60"}, {"-b", "60"}, {"+c64", "60 64"}, {"up", "64"}, {"-c", ""}},
	} {
		for _, mpe := range []bool{false, true} {
			var k keyHands
			sounds := map[int]int{}
			hear := func(ms []keyMsg) {
				for _, m := range ms {
					switch n := int(m.msg[1]); m.msg[0] & 0xF0 {
					case 0x90:
						sounds[n]++
					case 0x80:
						if sounds[n]--; sounds[n] <= 0 {
							delete(sounds, n)
						}
					}
				}
			}
			if name == "sustain" {
				hear(k.set("ipad", "", &yes))
			} else {
				hear(k.set("ipad", name, nil))
			}
			k.play("page", 1, mpe, 0, keyEvent{Finger: "a", Note: 20, Vel: 90, On: true}) // another keyboard: never touched
			for i, s := range steps {
				switch {
				case s[0] == "off":
					hear(k.set("ipad", "off", nil))
				case s[0] == "up":
					hear(k.set("ipad", "", &no))
				case s[0][0] == '+':
					n, _ := strconv.Atoi(s[0][2:])
					hear(k.play("ipad", 1, mpe, 0, keyEvent{Finger: s[0][1:2], Note: n, Vel: 90, On: true}))
				default:
					hear(k.play("ipad", 1, mpe, 0, keyEvent{Finger: s[0][1:2], Off: true}))
				}
				var have []string
				for n := range 128 {
					if sounds[n] > 0 {
						have = append(have, strconv.Itoa(n))
					}
				}
				if got := strings.Join(have, " "); got != s[1] {
					t.Errorf("%s (mpe %v): after %d. %s sounds %q, not %q", name, mpe, i+1, s[0], got, s[1])
				}
			}
			if len(k.down) != 1 || len(k.order) != 1 {
				t.Errorf("%s: %d fingers left, %d in order", name, len(k.down), len(k.order))
			}
		}
	}
}

// The wheels are every note's: channel 1, or added to the newest finger's bend.
func TestTheKeysWheels(t *testing.T) {
	var k keyHands
	half, full := 0.5, 1.0
	if got := keyText(k.wheel("ipad", 1, true, &half, &full)); got != "e00060 b0017f" {
		t.Errorf("mpe: %s", got)
	}
	k = keyHands{}
	k.play("ipad", 1, false, 0, keyEvent{Finger: "a", Note: 60, Vel: 90, On: true, Bend: 0.5})
	if got := keyText(k.wheel("ipad", 1, false, &half, nil)); got != "e00070" {
		t.Errorf("one channel: %s", got)
	}
}
