//go:build linux

package main

// peerwatch_linux.go: the shared folders are watched, not only looked at.
//
// The sync looked at its folders once a minute unless Pung itself had put a
// file there (a save through its page kicks it). A file another program
// writes - Schwung's My Presets on a Move, a copy by hand on a Push - waited
// for that look: 52 s for a preset saved on a Move to reach the Push
// (measured 2026-12-03). Linux says at once when a file in a watched folder
// is written, moved or removed (inotify), so the sync looks the moment it
// settles. The minute's look stays as the safety net; this adds no reading
// at all while nothing changes.

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

const watchMask = syscall.IN_CLOSE_WRITE | syscall.IN_MOVED_TO | syscall.IN_MOVED_FROM |
	syscall.IN_CREATE | syscall.IN_DELETE | syscall.IN_DELETE_SELF

// watchSettle: what the watcher waits after the last change before the sync
// looks (a file younger than peerFresh is not offered yet, so sooner is no use)
var watchSettle = peerFresh + 500*time.Millisecond

// watchFolders: until ctx ends, the folders the sync shares (and the root of
// the player's presets, where a new module's folder appears) are watched;
// a change wakes the sync once things have settled
func (s *syncer) watchFolders(ctx context.Context) {
	watchDirs(ctx, s.watchDirs, s.kick)
}

// watchDirs: dirs() is asked for the folders to watch, again after each
// change and each minute; changed() is called once a change has settled
func watchDirs(ctx context.Context, dirs func() []string, changed func()) {
	fd, err := syscall.InotifyInit1(syscall.IN_NONBLOCK | syscall.IN_CLOEXEC)
	if err != nil {
		log.Printf("peers: folders are not watched (%v): they are looked at every minute", err)
		return
	}
	f := os.NewFile(uintptr(fd), "inotify") // (non-blocking: Go's poller waits on it, and Close ends a Read)
	watched := map[string]int{}
	refresh := func() {
		want := map[string]bool{}
		for _, d := range dirs() {
			want[filepath.Clean(d)] = true
		}
		for d := range want {
			if _, ok := watched[d]; ok {
				continue
			}
			if wd, err := syscall.InotifyAddWatch(fd, d, watchMask); err == nil {
				watched[d] = wd
			}
		}
		for d, wd := range watched {
			if !want[d] {
				syscall.InotifyRmWatch(fd, uint32(wd)) //nolint:errcheck
				delete(watched, d)
			}
		}
	}
	refresh()
	events := make(chan struct{}, 1)
	go func() {
		buf := make([]byte, 16<<10)
		for {
			n, err := f.Read(buf)
			if err != nil {
				return
			}
			if n > 0 {
				select {
				case events <- struct{}{}:
				default:
				}
			}
		}
	}()
	defer f.Close()
	t := time.NewTicker(peerRescan)
	defer t.Stop()
	var settle *time.Timer
	var settled <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-events:
			if settle == nil {
				settle = time.NewTimer(watchSettle)
			} else {
				settle.Reset(watchSettle)
			}
			settled = settle.C
		case <-settled:
			settled = nil
			refresh() // (a new folder: watched from now on)
			changed()
		case <-t.C:
			refresh()
		}
	}
}

// watchDirs: the shared folders, and the presets' root
func (s *syncer) watchDirs() []string {
	var out []string
	for _, fo := range s.sharedFolders() {
		out = append(out, fo.Dir)
	}
	if s.h != nil && s.h.sounds != nil && s.h.sounds.store != nil && s.h.sounds.store.root != "" {
		out = append(out, s.h.sounds.store.root)
	}
	return out
}
