package main

// rackwatch_test.go: the half of rackwatch.go that can be held without a
// module and without an audio device - which is the table of "who is being
// looked at" and the rule that decides it. What the blocks actually record
// needs a module making sound, and is measured on a real rack instead
// (docs/PUNG-RACK.md, "What was measured").

import "testing"

func TestOnlyAWatchedDeviceIsRecorded(t *testing.T) {
	for i := 0; i < rackWatch+2; i++ {
		defaultRT.unwatch(900 + i)
	}
	mid := make([]byte, 64*4)
	aud := make([]float32, 256*2)

	// nobody is looking: the block records nothing, and Go is told nothing
	if n := defaultRT.takeMidiFor(900, mid); n != 0 {
		t.Fatalf("a slot nobody looks at gave %d messages", n)
	}
	if n := defaultRT.takeAudioFor(900, aud); n != 0 {
		t.Fatalf("a slot nobody looks at gave %d frames", n)
	}
	if p := defaultRT.peakFor(900); p != 0 {
		t.Fatalf("a slot nobody looks at gave a peak of %v", p)
	}

	// a look begins
	if !defaultRT.watch(900) {
		t.Fatal("the first look found no room")
	}
	if !defaultRT.watch(900) {
		t.Fatal("the same slot looked at twice should be the one entry, not a second")
	}

	// as many as it will, and no more; the one over the edge is refused
	// rather than taking another's place
	for i := 1; i < rackWatch; i++ {
		if !defaultRT.watch(900 + i) {
			t.Fatalf("look %d of %d found no room", i+1, rackWatch)
		}
	}
	if defaultRT.watch(900 + rackWatch) {
		t.Fatalf("a %dth look should find no room", rackWatch+1)
	}
	// one goes, and the next gets its place
	defaultRT.unwatch(900)
	if !defaultRT.watch(900 + rackWatch) {
		t.Fatal("a look should find the room the last one gave back")
	}
	if n := defaultRT.takeMidiFor(900, mid); n != 0 {
		t.Fatalf("a slot no longer looked at gave %d messages", n)
	}
	for i := 1; i <= rackWatch; i++ {
		defaultRT.unwatch(900 + i)
	}
}

func TestLookingIsTheLiveSessionsAnswer(t *testing.T) {
	h := &Host{}
	s := &Slot{Index: 977}
	d := &device{p: &provider{h: h}, s: s}

	// no session at all: nobody looks, and asking makes none (a rack of a
	// hundred devices asks this of every one of them, every few milliseconds)
	if d.lookedAt() {
		t.Fatal("a device with no live session should not be looked at")
	}
	if h.liveSessionIfAny(s) != nil {
		t.Fatal("asking whether anybody looks made a session")
	}

	// a page subscribes: the session runs, and the device is looked at
	ls := h.liveSession(s)
	ch, done := ls.subscribe()
	if !d.lookedAt() {
		t.Fatal("a device whose live session a page watches should be looked at")
	}
	done()
	ls.mu.Lock()
	ls.running = false // (what run() does when the last watcher has gone)
	ls.mu.Unlock()
	if d.lookedAt() {
		t.Fatal("a device nobody watches any more should not be looked at")
	}
	go func() {
		for range ch {
		}
	}()
}

// TestAFirstRackIsOneChain: what a player who has never made a rack finds.
func TestAFirstRackIsOneChain(t *testing.T) {
	dir := t.TempDir()
	r := &rack{h: &Host{}, dir: dir, nextID: 1}
	r.load()
	if len(r.chains) != 1 {
		t.Fatalf("a first rack should be one chain, not %d", len(r.chains))
	}
	c := r.chains[0]
	if c.Name != "Chain 1" || c.Source != -1 || c.Channel != -1 || c.KeyHi != 127 || c.VelLo != 1 || c.VelHi != 127 {
		t.Fatalf("the first chain hears nothing it should: %+v", c)
	}
	if len(c.Devices) != 0 {
		t.Fatalf("the first chain should be empty, not hold %d devices", len(c.Devices))
	}
	// and a rack the player emptied stays empty
	r.mu.Lock()
	r.writeLocked()
	r.mu.Unlock()
	back := &rack{h: &Host{}, dir: dir, nextID: 1}
	back.chains = nil
	back.load()
	if len(back.chains) != 1 {
		t.Fatalf("a saved rack should come back as it was (%d chains)", len(back.chains))
	}
	r.chains = nil
	r.mu.Lock()
	r.writeLocked()
	r.mu.Unlock()
	empty := &rack{h: &Host{}, dir: dir, nextID: 1}
	empty.load()
	if len(empty.chains) != 0 {
		t.Fatalf("a rack the player emptied should stay empty, not come back with %d", len(empty.chains))
	}
}
