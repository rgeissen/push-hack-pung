package main

import (
	"math"
	"strconv"
	"testing"
)

// A way across that is even in octaves, and one that goes from stop to stop (g.grip's octave and stops: an FM operator's ratio)
func TestAGripInOctavesAndWithStops(t *testing.T) {
	m := &paramMeta{Key: "ratio", Type: "float", Min: 0.25, Max: 32}
	g := &picGrip{Octave: 60, Stops: []float64{0.25, 0.5, 0.75, 1, 2, 3, 4}}
	value := func(f float64) float64 { v, _ := strconv.ParseFloat(m.fromNorm(f), 64); return v }
	for _, c := range []struct{ from, dx, want float64 }{{1, 60, 2}, {1, 120, 4}, {1, -60, 0.5}, {8, 60, 16}, {8, -180, 1}, {16, 600, 32}, {1, -600, 0.25}} {
		if got := value(g.across(m, m.toNormValue(strconv.FormatFloat(c.from, 'f', -1, 64)), c.dx, 1/794.)); math.Abs(got-c.want) > 0.002*c.want {
			t.Errorf("from %v, %v pixels across: %v, want %v", c.from, c.dx, got, c.want)
		}
	}
	for _, c := range [][2]float64{{1.41, 1}, {1.6, 2}, {0.6, 0.5}, {0.3, 0.25}, {3.4, 3}} {
		if got := value(g.stop(m, m.toNormValue(strconv.FormatFloat(c[0], 'f', -1, 64)))); math.Abs(got-c[1]) > 0.002 {
			t.Errorf("%v stops at %v, want %v", c[0], got, c[1])
		}
	}
	plain := &picGrip{}
	if a, b := plain.across(m, 0.5, 79.4, 1/794.), plain.stop(m, 0.123); math.Abs(a-0.6) > 1e-9 || b != 0.123 {
		t.Errorf("without either nothing changes: %v %v", a, b)
	}
}
