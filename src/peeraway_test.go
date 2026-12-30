package main

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

type lockedLog struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}
func (l *lockedLog) String() string { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

// A deployment that goes away while it gives its files is away at once: not asked for each file that is left, and not shown with a
// number of files to go. What had come stays, and the rest comes when it is back.
func TestAPeerThatGoesAwayWhileItGives(t *testing.T) {
	peerWorld(t)
	was := netFar
	netFar = 3 * time.Millisecond // (so that it goes in the middle of it)
	push := newDep(t, "Push", true)
	netFar = was
	phone := newDep(t, "Phone", false)
	const n = 400
	for i := range n {
		push.put("emu", "sounds", fmt.Sprintf("s%03d.syx", i), strings.Repeat("a sound ", 40)+fmt.Sprint(i))
	}
	push.put("emu", "roms", "os.bin", "the system")
	push.pl.sync.scan()
	register(t, []*dep{push, phone})
	come := func() (c int) {
		for i := range n {
			if phone.read("emu", "sounds", fmt.Sprintf("s%03d.syx", i)) != "\x00none" {
				c++
			}
		}
		return c
	}
	eventually(t, "the phone takes the first of them", func() bool { return come() >= 5 })
	var said lockedLog
	log.SetOutput(&said)
	defer log.SetOutput(os.Stderr)
	push.pl.srv.Close()
	gone := time.Now()
	state := func() string {
		phone.pl.sync.mu.Lock()
		defer phone.pl.sync.mu.Unlock()
		if st := phone.pl.sync.state[push.peer().ID]; st != nil {
			return st.State
		}
		return ""
	}
	eventually(t, "the Push is said to be silent", func() bool { return state() == "silent" })
	if c := come(); c >= n {
		t.Skipf("all %d had come before it went", c)
	}
	t.Logf("silent %v after it went, %d of %d there", time.Since(gone).Round(time.Millisecond), come(), n)
	// (on one machine a closed port refuses at once; a Push that is off lets each question wait for seconds)
	if asked := strings.Count(said.String(), "taking emu/"); asked > 3 {
		t.Fatalf("a Push that is away was asked for %d more files", asked)
	}
	phone.pl.sync.mu.Lock()
	doing := phone.pl.sync.doing
	phone.pl.sync.mu.Unlock()
	if doing != nil {
		t.Fatalf("still at a file of a Push that is away: %+v", doing)
	}
}
