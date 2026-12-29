package main

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/push3"
)

// spin: n steps of an encoder, one every gap, and what the last one counted.
func spin(e *encHand, now *time.Time, dir, n int, gap time.Duration) (gain float64) {
	for ; n > 0; n-- {
		*now = now.Add(gap)
		gain = e.turned("k", dir, *now)
	}
	return gain
}

func TestASlowTurnIsWhatItWasAndAFastOneCoversMore(t *testing.T) {
	now := time.Unix(1000, 0)
	var e encHand
	if g := spin(&e, &now, 1, 60, 20*time.Millisecond); g != 1 {
		t.Errorf("50 steps a second count %.2f times, want once", g)
	}
	if g := spin(&e, &now, 1, 400, 2*time.Millisecond); g != gainMax {
		t.Errorf("500 steps a second count %.2f times, want %.0f", g, gainMax)
	}
	if g := e.turned("k", -1, now.Add(time.Millisecond)); g != 1 {
		t.Errorf("turned back it is still fast (%.2f)", g)
	}
	spin(&e, &now, 1, 400, 2*time.Millisecond)
	if g := e.turned("other", 1, now.Add(time.Millisecond)); g != 1 {
		t.Errorf("another control inherits the speed (%.2f)", g)
	}
}

// Stroke after stroke, as a hand turns: let go, take it again, turn on as quickly: every stroke starts slow.
func TestAnEncoderLetGoStartsSlowAgain(t *testing.T) {
	for _, how := range []string{"let go", "a pause"} {
		now := time.Unix(1000, 0)
		var e encHand
		for stroke := 0; stroke < 3; stroke++ {
			for i := 0; i < 70; i++ { // 0.14 s at full speed
				if g := spin(&e, &now, 1, 1, 2*time.Millisecond); g != 1 {
					t.Fatalf("%s, stroke %d: step %d counts %.2f times", how, stroke, i, g)
				}
			}
			mid := spin(&e, &now, 1, 110, 2*time.Millisecond)
			if full := spin(&e, &now, 1, 200, 2*time.Millisecond); mid <= 1 || mid >= full || full != gainMax {
				t.Errorf("%s, stroke %d: it does not build up (%.2f, then %.2f)", how, stroke, mid, full)
			}
			if how == "let go" {
				e.letGo()
			} else {
				now = now.Add(gainWindow)
			}
		}
	}
	// the same through the view, by the encoder's touch; where it stands is kept
	u := segView(t, segScreen)
	u.hands[0] = encHand{key: "k", began: time.Unix(1, 0), fast: time.Unix(1, 0), at: []encTick{{time.Unix(1, 0), 9}}, exact: 0.5, has: true}
	u.handle([]byte{0x80, 0, 0})
	if h := u.hands[0]; len(h.at) != 0 || !h.fast.IsZero() || !h.began.IsZero() || h.exact != 0.5 || !h.has {
		t.Errorf("after the finger left: %+v", h)
	}
}

func TestALongListMovesFasterWhileAFastTurnLasts(t *testing.T) {
	now := time.Unix(1000, 0)
	var e encHand
	g := spin(&e, &now, 1, 50, 2*time.Millisecond) // 0.1 s: a flick
	if n := e.entries(274, g, now); n != 1 {
		t.Errorf("a flick leaves out entries (%d)", n)
	}
	g = spin(&e, &now, 1, 300, 2*time.Millisecond)
	for n, want := range map[int]int{2: 1, 16: 1, 17: 3, 64: 4, 274: 8} {
		if got := e.entries(n, g, now); got != want {
			t.Errorf("a list of %d moves %d at a time, want %d", n, got, want)
		}
	}
	g = spin(&e, &now, 1, 60, 20*time.Millisecond)
	if n := e.entries(274, g, now); n != 1 {
		t.Errorf("a slow turn moves %d entries", n)
	}
}

func TestAFrequencyIsWalkedByRatio(t *testing.T) {
	cut := &paramMeta{Key: "cut", Type: "float", Min: 20, Max: 18000, Unit: "Hz"}
	var e encHand
	v, ratio := "20", 0.0
	for i := 0; i < 276; i++ {
		was, _ := strconv.ParseFloat(v, 64)
		v, _ = cut.turnBy(&e, v, 1, 1, false)
		is, _ := strconv.ParseFloat(v, 64)
		if r := is / was; i > 0 && is < 18000 && math.Abs(r-ratio) > 0.001 {
			t.Fatalf("step %d is a ratio of %.4f, the one before %.4f", i, r, ratio)
		} else {
			ratio = r
		}
	}
	if f, _ := strconv.ParseFloat(v, 64); math.Abs(f-18000) > 0.5 {
		t.Errorf("276 steps from the bottom end at %s, want the top", v)
	}
	if ratio > ratioStep+0.0001 {
		t.Errorf("a slow step is %.3f", ratio)
	}
	for _, m := range []*paramMeta{
		{Type: "float", Max: 1},                         // no unit
		{Type: "float", Min: -20, Max: 20, Unit: "ms"},  // both ways
		{Type: "float", Min: 400, Max: 480, Unit: "Hz"}, // a tuning
		{Type: "int", Max: 127, Unit: "ms"},             // every value is one step away
		{Type: "float", Max: 9, Unit: "s", Pos: &posSpec{Of: "f"}},
	} {
		if _, ok := m.byRatio(); ok {
			t.Errorf("%+v is walked by ratio", m)
		}
	}
}

// Bizar's Attack and Release where the owner had them: a slow step was 700 ms and 2.7 s, whatever he let go of.
func TestALongTimeMovesSlowlyUnderASlowHand(t *testing.T) {
	m := &paramMeta{Key: "attack", Type: "float", Min: 1, Max: 50000, Step: 1, Unit: "ms"}
	for _, v := range []string{"5", "240", "8011", "31077"} {
		was, _ := strconv.ParseFloat(v, 64)
		for _, d := range []int{1, -1} {
			var slow, fast encHand
			a, _ := m.turnBy(&slow, v, d, 1, false)
			b, _ := m.turnBy(&fast, v, d, gainMax, false)
			x, _ := strconv.ParseFloat(a, 64)
			y, _ := strconv.ParseFloat(b, 64)
			x, y = math.Abs(x-was), math.Abs(y-was)
			if x < 1 || x > math.Max(1, was*0.026) || y < 3*x {
				t.Errorf("from %s ms a slow step (%+d) is %.0f ms, a fast one %.0f ms", v, d, x, y)
			}
		}
	}
}

// A module that answers rounded ("0.01") must not hold the encoder where it is.
func TestAModuleThatAnswersRoundedLetsTheEncoderThrough(t *testing.T) {
	rate := &paramMeta{Type: "float", Min: 0.01, Max: 100, Unit: "Hz"}
	for _, fine := range []bool{false, true} {
		var e encHand
		v := "0.01"
		for i := 0; i < 4000; i++ {
			nv, _ := rate.turnBy(&e, v, 1, 1, fine)
			f, _ := strconv.ParseFloat(nv, 64)
			v = fmt.Sprintf("%.2f", f)
		}
		if v != "100.00" {
			t.Errorf("fine %v: 4000 steps from the bottom end at %s", fine, v)
		}
	}
	// what somebody else set is where the next turn starts
	var e encHand
	rate.turnBy(&e, "1.00", 1, 1, false)
	if v, _ := rate.turnBy(&e, "50.00", 1, 1, true); v < "50" || v > "51" {
		t.Errorf("turned on from %s, not from the 50.00 it was set to", v)
	}
}

// Every number of every module: an ordinary slow turn without a ratio is exactly the old step, every control
// goes from end to end and back, and nothing leaves its range.
func TestEveryControlTurnsFromEndToEnd(t *testing.T) {
	raw, err := screenList("probes.json")
	if err != nil {
		t.Skip("no probe records")
	}
	cache := map[string]screenVerdict{}
	if err := json.Unmarshal(raw, &cache); err != nil {
		t.Fatal(err)
	}
	all, ratios, mods := 0, 0, map[string]bool{}
	for id, rec := range cache {
		if rec.Probe == nil {
			continue
		}
		cm := buildMeta(id, func(k string) (string, bool) { s, ok := rec.Probe.Meta[k]; return s, ok })
		if cm == nil {
			continue
		}
		for _, k := range cm.Order {
			m := cm.Params[k]
			if m == nil || m.ReadOnly || m.Max <= m.Min || m.Type == "enum" || m.Type == "string" || m.Type == "file" {
				continue
			}
			all++
			lo, hi := strconv.FormatFloat(m.Min, 'f', -1, 64), strconv.FormatFloat(m.Max, 'f', -1, 64)
			if _, ok := m.byRatio(); ok {
				ratios++
				mods[id] = true
				var e encHand
				a, _ := m.turnBy(&e, lo, 1, 1, false)
				t.Logf("ratio %s %s [%s] %s..%s %s: first step to %s", id, k, m.Name, lo, hi, m.Unit, a)
			} else {
				mid := strconv.FormatFloat((m.Min+m.Max)/2, 'f', 4, 64)
				if m.whole() {
					mid = strconv.FormatFloat(math.Round((m.Min+m.Max)/2), 'f', -1, 64)
				}
				for _, d := range []int{1, -1, 3} {
					for _, fine := range []bool{false, true} {
						var e encHand
						a, _ := m.step(mid, d, fine)
						b, _ := m.turnBy(&e, mid, d, 1, fine)
						x, _ := strconv.ParseFloat(a, 64)
						y, _ := strconv.ParseFloat(b, 64)
						if math.Abs(x-y) > 1e-4 {
							t.Errorf("%s %s: %d from %s (fine %v) was %s, is %s", id, k, d, mid, fine, a, b)
						}
					}
				}
			}
			for _, way := range []struct {
				d        int
				from, to string
			}{{1, lo, hi}, {-1, hi, lo}} {
				var e encHand
				v := way.from
				for i := 0; i < 400; i++ {
					v, _ = m.turnBy(&e, v, way.d, 1.7, false)
					if f, _ := strconv.ParseFloat(v, 64); f < m.Min-1e-4 || f > m.Max+1e-4 {
						t.Fatalf("%s %s left its range: %s", id, k, v)
					}
				}
				f, _ := strconv.ParseFloat(v, 64)
				to, _ := strconv.ParseFloat(way.to, 64)
				if math.Abs(f-to) > 1e-3*math.Max(1, math.Abs(to)) {
					t.Errorf("%s %s (%s, %s..%s step %g %s): 400 steps from %s end at %s", id, k, m.Type, lo, hi, m.Step, m.Unit, way.from, v)
				}
			}
		}
	}
	t.Logf("%d controls, %d by ratio in %d modules", all, ratios, len(mods))
}

// The small end is turned through one step at a time: it must not all read 0.00.
func TestSmallTimesAreToldApart(t *testing.T) {
	m := &paramMeta{Type: "float", Min: 0.001, Max: 0.4, Unit: "s"}
	for v, want := range map[string]string{"0.001": "0.001", "0.0042": "0.004", "0.25": "0.25"} {
		if got, _ := m.display(v, true); got != want {
			t.Errorf("%s s reads %s, want %s", v, got, want)
		}
	}
	if got, _ := (&paramMeta{Type: "float", Max: 1}).display("0.004", true); got != "0.00" {
		t.Errorf("a plain number reads %s, it was 0.00", got)
	}
}

// Through the view: an encoder walks by ratio, a window's pointer as it did.
func TestAnEncoderFeelsItsOwnWayAndAPointerAsBefore(t *testing.T) {
	m := &paramMeta{Key: "cut", Name: "Cutoff", Type: "float", Min: 20, Max: 18000, Unit: "Hz"}
	long := &paramMeta{Key: "wave", Name: "Wave", Type: "enum"}
	for i := 0; i < 100; i++ {
		long.Options = append(long.Options, fmt.Sprint("W", i))
	}
	u := segView(t, segScreen)
	p, cm, _ := u.currentBank()
	m.Key, long.Key = "cut", "res" // the panel's first two encoders
	cm.Params["cut"], cm.Params["res"] = m, long
	u.vals[u.valKey(p, "cut")], u.vals[u.valKey(p, "res")] = "20", "W0"
	val := func(k string) string { return u.vals[u.valKey(p, k)] }
	u.cc(push3.CCEncoder1, 1)
	if f, _ := strconv.ParseFloat(val("cut"), 64); f < 20.5 || f > 22 {
		t.Errorf("an encoder's first step goes to %s", val("cut"))
	}
	u.vals[u.valKey(p, "cut")] = "20"
	u.byPointer.Store(true)
	u.cc(push3.CCEncoder1, 1)
	u.byPointer.Store(false)
	if f, _ := strconv.ParseFloat(val("cut"), 64); math.Abs(f-160.4688) > 0.01 {
		t.Errorf("a pointer's first step goes to %s, it was 160.4688", val("cut"))
	}
	u.cc(push3.CCEncoder1+1, 1)
	if val("res") != "W1" {
		t.Errorf("one step in a long list goes to %s", val("res"))
	}
	fast := func(enc byte, n int) { // a step about every millisecond
		for i := 0; i < n; i++ {
			u.cc(push3.CCEncoder1+enc, 1)
			time.Sleep(time.Millisecond)
		}
	}
	level := &paramMeta{Key: "level", Name: "Level", Type: "float", Min: 0, Max: 12800}
	turned := func(n int) (steps float64) { // what n quick steps come to, taken back to 0 on the way so that no end is met
		cm.Params["cut"] = level
		u.hands[0] = encHand{}
		for ; n > 0; n -= 20 {
			u.vals[u.valKey(p, "cut")] = "0"
			fast(0, 20)
			f, _ := strconv.ParseFloat(val("cut"), 64)
			steps += f / (level.Max / 128)
		}
		return steps
	}
	// off, as a Pung comes: every step counts once, however quick, and a list goes entry by entry
	if u.accelerates() {
		t.Fatal("the encoders accelerate without anybody having asked for it")
	}
	if got := turned(800); got != 800 {
		t.Errorf("off: 800 quick steps count as %.2f", got)
	}
	u.vals[u.valKey(p, "res")] = "W0"
	at := time.Now()
	fast(1, 1100)
	if i, _ := long.enumIndex(val("res")); i > int(time.Since(at)/listEvery)+1 {
		t.Errorf("off: a list of 100 leaves out entries: %d after %s", i, time.Since(at))
	}
	// on: more, and it acts with the next turn
	if _, err := u.h.settings.update([]byte(`{"encoder_acceleration":true}`)); err != nil {
		t.Fatal(err)
	}
	if got := turned(800); got < 1100 {
		t.Errorf("on: 800 quick steps count as %.2f", got)
	}
	u.vals[u.valKey(p, "res")] = "W0"
	at = time.Now()
	fast(1, 1100)
	if i, _ := long.enumIndex(val("res")); i <= int(time.Since(at)/listEvery)+1 {
		t.Errorf("on: a fast turn of 1.1 s in a list of 100 reaches %d", i)
	}
	// and off again
	if _, err := u.h.settings.update([]byte(`{"encoder_acceleration":false}`)); err != nil {
		t.Fatal(err)
	}
	if got := turned(800); got != 800 {
		t.Errorf("off again: 800 quick steps count as %.2f", got)
	}
}
