package main

import (
	"testing"
	"time"
)

// The Push goes into Control mode and comes back: Pung hears it again by itself, and in between it gives the display back once,
// never over and over, and never when it does not have it.
func TestPungHearsThePushAgain(t *testing.T) {
	there, on, holds, listens, leaves := true, true, false, 0, 0
	e := &pushEar{
		hears: func() bool { return there && on },
		listen: func() error {
			if !there {
				return errNoPush
			}
			listens++
			on = true
			return nil
		},
		holds: func() bool { return holds },
		leave: func() { leaves++; holds = false },
	}
	now := time.Now()
	run := func(s int) {
		for i := 0; i < s; i++ {
			now = now.Add(earEvery)
			e.step(now)
		}
	}
	run(5)
	if listens+leaves != 0 {
		t.Fatalf("all is well, and it listened %d times and left %d", listens, leaves)
	}
	there, on = false, false // Control mode, Live's view on the display
	run(85)
	if leaves != 0 {
		t.Errorf("gave back a display it did not have")
	}
	there = true // standalone again: the port is new, nobody listens
	run(1)
	if listens != 1 || !on {
		t.Fatalf("a second after the port is back: listened %d times", listens)
	}
	there, on, holds = false, false, true // Control mode over Pung's view
	run(2)
	if leaves != 0 {
		t.Errorf("gave the display back within a moment")
	}
	run(30)
	if leaves != 1 {
		t.Errorf("gave the display back %d times", leaves)
	}
	there = true
	run(3)
	if listens != 2 {
		t.Errorf("listened %d times in all, want 2", listens)
	}
}
