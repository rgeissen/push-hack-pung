//go:build cgo

package main

// pumprest_test.go: a device's pump at rest (rtloop.go, rtloop.c: rt_pump_sleep). While nothing happens it waits on a word
// and takes no time at all; news wakes it at once; without news it looks by itself when its time is up.

import (
	"testing"
	"time"
)

func TestAPumpAtRestIsWokenAtOnce(t *testing.T) {
	// no news: it waits its whole time, and says so
	w, woken := pumpRestSim(60, 0)
	if woken || w < 50*time.Millisecond || w > 400*time.Millisecond {
		t.Errorf("with no news it waited %v and says woken=%v; want about 60 ms and not woken", w, woken)
	}
	// news after 10 ms: it is up long before its time
	worst := time.Duration(0)
	for i := 0; i < 20; i++ {
		w, woken = pumpRestSim(2000, 10*time.Millisecond)
		if !woken {
			t.Fatalf("woken after 10 ms, it says it was not (waited %v)", w)
		}
		if w > worst {
			worst = w
		}
	}
	if worst > 200*time.Millisecond {
		t.Errorf("woken after 10 ms, it was up after %v at worst; want at once", worst)
	}
	t.Logf("woken after 10 ms: up after %v at worst of 20", worst)
	// news that came before it lay down is not lost: it does not wait at all
	w, woken = pumpRestSim(2000, time.Nanosecond)
	if w > 500*time.Millisecond {
		t.Errorf("woken as it lay down, it waited %v", w)
	}
	_ = woken
}
