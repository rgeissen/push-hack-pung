package main

// peerloop.go: the calling side of peersync.go: one conversation with each
// peer that can be called, kept up for as long as both are there.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// start: the layer runs until ctx ends. Without a roster nothing runs at all:
// a deployment that is not registered pays nothing for this.
func (s *syncer) start(ctx context.Context) {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return
	}
	s.started = true
	s.mu.Unlock()
	s.ps.onRoster(func() {
		if ctx.Err() != nil {
			return
		}
		s.run.Add(1)
		defer s.run.Done()
		s.pn.forget()
		s.scan() // (the roster is part of what a waiting peer is woken for)
		s.mu.Lock()
		s.bumpLocked()
		s.mu.Unlock()
		s.reconcile(ctx)
	})
	s.run.Add(1)
	go func() {
		defer s.run.Done()
		t := time.NewTicker(peerRescan)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			if !s.ps.active() {
				continue
			}
			s.ps.keepSelf() // (where this deployment answers, said by itself)
			s.scan()
			// another network (a cable, a Wi-Fi, a router's new address):
			// whoever was not reached is tried again now
			a := strings.Join(selfAddrs(), ",")
			s.mu.Lock()
			if a != s.addrs {
				s.addrs = a
				s.bumpLocked()
			}
			s.mu.Unlock()
		}
	}()
	// a change another program makes in a shared folder wakes it at once (peerwatch_linux.go)
	s.run.Add(1)
	go func() {
		defer s.run.Done()
		s.watchFolders(ctx)
	}()
	if s.ps.active() {
		s.run.Add(1)
		go func() {
			defer s.run.Done()
			s.scan()
			s.reconcile(ctx)
		}()
	}
}

// reconcile: a conversation with every peer that can be called, and with no other
func (s *syncer) reconcile(ctx context.Context) {
	can := map[string]bool{}
	all := map[string]bool{}
	for _, p := range s.ps.peers() {
		all[p.ID] = true
		if p.listens() {
			can[p.ID] = true
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, cancel := range s.loops {
		if !can[id] {
			cancel()
			delete(s.loops, id)
		}
	}
	for id := range s.state {
		if !all[id] {
			delete(s.state, id)
		}
	}
	for id := range can {
		if s.loops[id] == nil {
			cctx, cancel := context.WithCancel(ctx)
			s.loops[id] = cancel
			s.run.Add(1)
			go func() {
				defer s.run.Done()
				s.loop(cctx, id)
			}()
		}
	}
}

func backoff(fails int) time.Duration {
	switch {
	case fails <= 0:
		return 0
	case fails >= 20:
		return 10 * time.Minute // (an hour and more of silence: a deployment that is switched off, or away)
	case fails >= 7:
		return 5 * time.Minute
	}
	return peerRetry << (fails - 1)
}

// (variables: the tests do not wait)
var (
	peerRetry = 5 * time.Second // the first wait after a try that failed; twice as long each time
	peerCalm  = 2 * time.Second // the least time between two rounds with one peer
)

// pause: until d has passed, something changed here, or ctx ended
func (s *syncer) pause(ctx context.Context, d time.Duration, wake <-chan struct{}) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-wake:
		// (a change here is worth a try, but not a storm of them)
		select {
		case <-time.After(min(d, peerCalm)):
		case <-ctx.Done():
		}
	case <-ctx.Done():
	}
}

// loop: the conversation with one peer
func (s *syncer) loop(ctx context.Context, id string) {
	fails := 0
	for ctx.Err() == nil {
		p, ok := s.ps.peer(id)
		if !ok || !p.listens() {
			return
		}
		_, wake := s.version()
		if !s.enabled() {
			s.setState(id, func(st *peerState) { st.State, st.Detail, st.Left = "off here", "", 0 })
			// the peer is told once, so that its page says why nothing comes
			me := exchangeMsg{Hello: s.hello(), Off: true, Roster: s.ps.entries()}
			me.Grant, _, _ = s.ps.held()
			xctx, cancel := context.WithTimeout(ctx, 20*time.Second)
			s.pn.callJSON(xctx, p, "POST", peerProtocol+"/exchange", me, nil) //nolint:errcheck
			cancel()
			s.pause(ctx, time.Hour, wake)
			continue
		}
		began := time.Now()
		v, left, err := s.round(ctx, p)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			fails++
			var pe *peerError
			answered := errors.As(err, &pe)
			s.setState(id, func(st *peerState) {
				st.Detail = err.Error()
				switch {
				case answered && pe.Code == http.StatusForbidden:
					st.State = "unknown there"
				case answered:
					st.State = "refused"
				default:
					st.State, st.Detail = "silent", ""
				}
			})
			if fails == 1 || fails == 3 {
				log.Printf("peers: %s: %v", p.Name, err)
			}
			// it answers at none of the places it was known at: is it elsewhere on this network?
			if !answered && fails >= 3 {
				if _, found := s.pn.sweep(ctx, p); found {
					continue
				}
			}
			s.pause(ctx, backoff(fails), wake)
			continue
		}
		fails = 0
		if left > 0 {
			// something did not go through: once more, soon
			s.pause(ctx, peerRetry, nil)
			continue
		}
		s.await(ctx, p, v, wake)
		if time.Since(began) < peerCalm {
			s.pause(ctx, peerCalm, nil) // (never a loop that spins)
		}
	}
}

// await: until something changes there (the peer answers its wait) or here
func (s *syncer) await(ctx context.Context, p peer, v int64, wake <-chan struct{}) {
	wctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		var out struct {
			V int64 `json:"v"`
		}
		for wctx.Err() == nil {
			if err := s.pn.callJSON(wctx, p, "GET", fmt.Sprintf("%s/wait?v=%d&left=0", peerProtocol, v), nil, &out); err != nil || out.V != v {
				return
			}
		}
	}()
	select {
	case <-done:
	case <-wake:
	case <-ctx.Done():
	}
	cancel()
	<-done
}

// round: one exchange with a peer, and what follows from it: what this Pung
// takes, and what the peer takes. left: files that should have gone and did not.
func (s *syncer) round(ctx context.Context, p peer) (v int64, left int, err error) {
	if !s.ps.member(p.ID) {
		return 0, 0, errors.New("it is no longer one of this player's deployments")
	}
	me := exchangeMsg{Hello: s.hello(), Files: s.manifest(), Roster: s.ps.entries()}
	me.Grant, _, _ = s.ps.held()
	var them exchangeMsg
	xctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	err = s.pn.callJSON(xctx, p, "POST", peerProtocol+"/exchange", me, &them)
	cancel()
	if err != nil {
		var pe *peerError
		if errors.As(err, &pe) && pe.Gone != nil && pe.Gone.ID == s.ps.id.Fingerprint && pe.Gone.Gone {
			// (this deployment was taken out: one of its player's deployments says so)
			s.ps.merge([]peer{*pe.Gone})
		}
		if errors.As(err, &pe) && pe.Grant != nil {
			// (or pung.live's newer grant does, which no longer names it)
			s.ps.takeGrant(*pe.Grant, false) //nolint:errcheck
		}
		return 0, 0, err
	}
	if them.Grant != nil {
		s.ps.takeGrant(*them.Grant, false) //nolint:errcheck
	}
	// the list of deployments as the peer holds it: what is newer there is taken
	s.ps.merge(them.Roster)
	if !s.ps.member(p.ID) {
		return 0, 0, errors.New("it is no longer one of this player's deployments")
	}
	s.ps.heard(p.ID, "", them.Hello.Addrs)
	s.h.heardChoices(them.Hello) // (the player's choices, the newer ones: netchoice.go)
	if them.Off {
		s.setState(p.ID, func(st *peerState) {
			st.State, st.Detail, st.Left, st.At = "off there", "", 0, time.Now().UTC()
		})
		return them.V, 0, nil
	}
	s.dropRenamed(them.Files)
	want := s.fits(p.ID, s.wants(them.Files))
	var give []shareFile
	for _, f := range them.Wants {
		if _, ok := s.held(f); ok {
			give = append(give, f)
		}
	}
	s.inOrder(give, false) // (want is in order: fits)
	total := len(want) + len(give)
	s.setState(p.ID, func(st *peerState) {
		st.At, st.Left, st.Detail = time.Now().UTC(), total, ""
		if total > 0 {
			st.State = "syncing"
		} else {
			st.State = "in step"
		}
	})
	if total == 0 {
		return them.V, 0, nil
	}
	var last error
	gone := 0
	step := func(err error, f shareFile, what string) {
		if err != nil {
			left++
			last = err
			if !errors.Is(err, errPeerBusy) { // (two deployments sending the same file at once: one of them waits)
				s.mu.Lock()
				fo, _ := s.folderOf(f)
				s.mu.Unlock()
				log.Printf("peers: %s: %s %s/%s: %v", p.Name, what, f.Module, fo.inLog(f.Name), fo.whyInLog(f.Name, err))
			}
		} else {
			gone++
		}
		s.setState(p.ID, func(st *peerState) { st.Left = total - gone })
	}
	for i, f := range want {
		if ctx.Err() != nil {
			return them.V, left + total - gone, ctx.Err()
		}
		err := s.fetch(ctx, p, f, total-i-1)
		step(err, f, "taking")
		if away(err) {
			return them.V, total - gone, err
		}
	}
	for i, f := range give {
		if ctx.Err() != nil {
			return them.V, left + total - gone, ctx.Err()
		}
		err := s.send(ctx, p, f, len(give)-i-1)
		step(err, f, "giving")
		if away(err) {
			return them.V, total - gone, err
		}
	}
	s.setState(p.ID, func(st *peerState) {
		st.Left = left
		if left == 0 {
			st.State, st.Detail = "in step", ""
		} else if last != nil {
			st.Detail = last.Error()
		}
	})
	return them.V, left, nil
}

// away: the peer cannot be reached any more (switched off, or a phone that Android took off the network as it was locked).
// The round ends there: each of the files left was asked for all the same, seconds of waiting each, so that for hours the
// peer stood at "5259 files to go" and nothing else was tried (the owner's Push, switched off meanwhile, 2026-12-30).
func away(err error) bool {
	var op *net.OpError
	return errors.As(err, &op) && op.Op == "dial"
}

// ---- a file, one way and the other -------------------------------------------------------

// withStall: a context that ends when nothing has moved for peerStall
func withStall(ctx context.Context) (context.Context, func(), func()) {
	c, cancel := context.WithCancel(ctx)
	t := time.AfterFunc(peerStall, cancel)
	return c, func() { t.Reset(peerStall) }, func() { t.Stop(); cancel() }
}

// movingReader: a reader that says it moves, and how far it is
type movingReader struct {
	r     io.Reader
	c     io.Closer
	touch func()
	s     *syncer
}

func (m *movingReader) Read(p []byte) (int, error) {
	n, err := m.r.Read(p)
	if n > 0 {
		m.touch()
		m.s.mu.Lock()
		if m.s.doing != nil {
			m.s.doing.Done += int64(n)
		}
		m.s.mu.Unlock()
	}
	return n, err
}

func (m *movingReader) Close() error {
	if m.c != nil {
		return m.c.Close()
	}
	return nil
}

func (s *syncer) begin(a *activity) {
	s.mu.Lock()
	s.doing = a
	s.mu.Unlock()
}

func (s *syncer) end() {
	s.mu.Lock()
	s.doing = nil
	s.mu.Unlock()
}

// fetch: a file this Pung wants, taken from the peer that holds it; from
// where the part kept here ends, when there is one
func (s *syncer) fetch(ctx context.Context, p peer, f shareFile, more int) error {
	off := partSize(s.partPath(f.Sha))
	if off >= f.Size {
		off = 0
	}
	ctx, touch, stop := withStall(ctx)
	defer stop()
	hdr := http.Header{}
	if off > 0 {
		hdr.Set("Range", fmt.Sprintf("bytes=%d-", off))
	}
	res, err := s.pn.call(ctx, p, "GET", peerProtocol+"/file?"+f.query(), hdr, nil)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if off > 0 && res.StatusCode != http.StatusPartialContent {
		off = 0 // (the whole of it came: from the start)
	}
	s.begin(&activity{In: true, Peer: p.Name, PeerID: p.ID, Module: f.Module, Name: f.Name, Size: f.Size, Done: off, Files: more})
	defer s.end()
	_, done, err := s.take(f, off, &movingReader{r: res.Body, touch: touch, s: s}, p.Name, p.ID)
	if err == nil && !done {
		err = errors.New("the connection ended before the file was whole: the rest is asked for")
	}
	return err
}

// send: a file the peer wants, given to it; from where the part it keeps ends
func (s *syncer) send(ctx context.Context, p peer, f shareFile, more int) error {
	path, ok := s.held(f)
	if !ok {
		return errors.New("it is no longer here as it was")
	}
	var part struct {
		Have int64 `json:"have"`
	}
	pctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	err := s.pn.callJSON(pctx, p, "GET", peerProtocol+"/part?h="+f.Sha, nil, &part)
	cancel()
	if err != nil {
		return err
	}
	off := part.Have
	if off < 0 || off >= f.Size {
		off = 0
	}
	ctx, touch, stop := withStall(ctx)
	defer stop()
	s.begin(&activity{Peer: p.Name, PeerID: p.ID, Module: f.Module, Name: f.Name, Size: f.Size, Done: off, Files: more})
	defer s.end()
	body := func() (io.Reader, int64) {
		fd, err := os.Open(path)
		if err != nil {
			return strings.NewReader(""), f.Size - off
		}
		if _, err := fd.Seek(off, io.SeekStart); err != nil {
			fd.Close()
			return strings.NewReader(""), f.Size - off
		}
		s.mu.Lock()
		if s.doing != nil {
			s.doing.Done = off
		}
		s.mu.Unlock()
		return &movingReader{r: io.LimitReader(fd, f.Size-off), c: fd, touch: touch, s: s}, f.Size - off
	}
	res, err := s.pn.call(ctx, p, "PUT", fmt.Sprintf("%s/file?%s&o=%d", peerProtocol, f.query(), off), http.Header{"Content-Type": {"application/octet-stream"}}, body)
	if err != nil {
		var pe *peerError
		if errors.As(err, &pe) && pe.Code == http.StatusConflict && pe.Have == nil {
			return nil // (it has the file meanwhile, or takes it from another: nothing to give)
		}
		return err
	}
	io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16)) //nolint:errcheck
	res.Body.Close()
	s.note(transfer{At: time.Now().UTC(), Peer: p.Name, PeerID: p.ID, Module: f.Module, Name: f.Name, Size: f.Size})
	return nil
}

// farewell: this deployment takes itself out, and tells every peer it can
// call before it stops talking to them (the others hear it from those)
func (s *syncer) farewell() {
	peers := s.ps.peers()
	if !s.ps.leave() {
		return
	}
	me := exchangeMsg{Hello: s.hello(), Off: true, Roster: s.ps.entries()}
	me.Grant, _, _ = s.ps.held()
	var wg sync.WaitGroup
	for _, p := range peers {
		if !p.listens() {
			continue
		}
		wg.Add(1)
		go func(p peer) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
			defer cancel()
			s.pn.callJSON(ctx, p, "POST", peerProtocol+"/exchange", me, nil) //nolint:errcheck
		}(p)
	}
	wg.Wait()
}
