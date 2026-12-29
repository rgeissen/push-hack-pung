package main

import (
	"log"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/alsaseq"
)

// pushear.go: Pung hears the Push's buttons for as long as it runs.
//
// The Push's own port goes away while the Push is in Control mode, a computer's controller, and comes back with the way back to
// standalone. The kernel drops who listened to it. Pung listened once, at its start: after Control mode its view took the
// display and no press came through, over Push's own question whether to switch off (the owner's Push, 2026-12-27). Now it looks
// every second whether it is still listening, and listens again; and while it cannot hear the Push it never keeps the display.

const (
	earEvery = time.Second
	earDeaf  = 3 * time.Second // this long without the Push, and the display is Push's again
)

// pushEar: what the watch needs of the world (a test has its own)
type pushEar struct {
	hears  func() bool  // the Push's port is there and this view listens to it
	listen func() error // listen to it (an error: it is not there)
	holds  func() bool  // Pung's view has the display
	leave  func()       // the display given back

	since time.Time // not heard since (zero: heard)
	left  bool      // given back for it already
}

func (e *pushEar) step(now time.Time) {
	if e.hears() {
		e.since, e.left = time.Time{}, false
		return
	}
	if e.listen() == nil {
		log.Printf("surface: hears the Push again (its port had gone: Control mode, a cable)")
		e.since, e.left = time.Time{}, false
		return
	}
	if e.since.IsZero() {
		e.since = now
	}
	if now.Sub(e.since) >= earDeaf && !e.left && e.holds() {
		log.Printf("surface: the Push is not heard: the display is Push's")
		e.left = true
		e.leave()
	}
}

func (u *surface) hearPush(done <-chan struct{}) {
	const port = "Ableton Push 3 Live Port"
	find := func() (alsaseq.Addr, bool) {
		p, ok := alsaseq.FindByName(port, alsaseq.CapRead)
		return p.Addr, ok
	}
	e := &pushEar{
		hears: func() bool {
			c := pushSeq.Load()
			at, ok := find()
			return ok && c != nil && alsaseq.Subscribed(at, c.Addr())
		},
		listen: func() error {
			c := pushSeq.Load()
			if c == nil { // (the Push was a computer's controller as Pung started)
				return u.attach()
			}
			at, ok := find()
			if !ok {
				return errNoPush
			}
			if err := c.Subscribe(at); err != nil {
				return err
			}
			u.mu.Lock()
			u.push = at
			u.mu.Unlock()
			return nil
		},
		holds: u.focused.Load,
		leave: func() { u.pm.SurfaceLeave("live") }, //nolint:errcheck // (tried again when the view comes up again)
	}
	t := time.NewTicker(earEvery)
	defer t.Stop()
	for {
		select {
		case <-done:
			return
		case now := <-t.C:
			e.step(now)
		}
	}
}
