package main

// peerrejoin_test.go: the sequence the owner's own machines went through on
// 2026-11-30 (a Push taken out of its account on pung.live's page and
// brought back, the question answered on the Push), replayed with two
// computers at home, and the port of the one that stayed watched throughout.
// On the real machines the Mac's peer port closed for three minutes after
// the Push came back, and the Push showed it "silent" while the Mac,
// calling out, showed the Push "in step".

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestTakenOutAndBroughtBackEndsInStepOnBothSides(t *testing.T) {
	peerWorld(t)
	where.Store(atHomeNet)
	a, b := newComputer(t, "Mac"), newComputer(t, "Push")
	a.put("emu", "roms", "os.bin", "the firmware")
	register(t, []*dep{a, b})
	eventually(t, "both at home and in step", func() bool {
		return answers(a) && answers(b) && state(a, b) == "in step" && state(b, a) == "in step"
	})
	eventually(t, "the firmware crossed", func() bool { return b.read("emu", "roms", "os.bin") == "the firmware" })

	// the page takes the Push out: the Mac hears it, the Push is told and
	// says farewell, and the Mac is registered alone
	a.pl.ps.dismiss(b.pl.ps.id.Fingerprint)
	b.pl.claims.forget("account-one")
	b.pl.sync.farewell()
	register(t, []*dep{a}, a)
	eventually(t, "registered with nobody, the Mac's port is closed", func() bool { return !answers(a) })
	if b.pl.ps.registered() {
		t.Fatal("the Push still counts itself in")
	}

	// "Bring it back": the account lists both again; the Mac is told; the
	// Push reads the grant and waits for the press (peerclaim.go) - its
	// roster unchanged meanwhile
	register(t, []*dep{a, b}, a)
	b.pl.claims.wants("account-one", "")
	eventually(t, "the Mac's port is open again: it is registered with the Push", func() bool { return answers(a) })
	// from here the Mac's port must stay open: watch it
	var closed atomic.Int32
	stop := make(chan struct{})
	go func() {
		for {
			select {
			case <-stop:
				return
			case <-time.After(20 * time.Millisecond):
				if !answers(a) {
					closed.Add(1)
				}
			}
		}
	}()
	time.Sleep(300 * time.Millisecond) // the Push calls the Mac meanwhile, as it did (and was refused)

	// Yes on the Push, and the page registers it
	if _, ok := b.pl.claims.allow(); !ok {
		t.Fatal("the press did not let the account in")
	}
	register(t, []*dep{a, b}, b)
	eventually(t, "the Push counts itself in", func() bool { return b.pl.ps.registered() })
	eventually(t, "both answer and each says the other is in step", func() bool {
		return answers(a) && answers(b) && state(a, b) == "in step" && state(b, a) == "in step"
	})
	b.put("emu", "sounds", "after.syx", "made after coming back")
	eventually(t, "and files cross again", func() bool { return a.read("emu", "sounds", "after.syx") == "made after coming back" })
	close(stop)
	if n := closed.Load(); n > 0 {
		t.Fatalf("the Mac's port was found closed %d times after the Push was brought back", n)
	}
}
