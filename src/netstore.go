package main

// netstore.go: the packages this deployment keeps, so that it can hand them
// on (docs/OPEN-NETWORK.md).
//
// A module's package is its .tar.gz exactly as the registry built and signed
// it. Pung deletes it after installing today; here it is kept, by its
// SHA-256, within a budget. Two things follow: a member can serve what it
// has installed, and a module can be installed again with no network at all.
//
// A file in the store is named by its checksum, and nothing is put there
// without its bytes having been read and summed. So what the store answers
// for a checksum IS that package, whoever brought it.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	netStoreBudgetMB = 1024      // what a deployment keeps for its peers unless its player says otherwise
	maxPackageBytes  = 512 << 20 // a package larger than this is not a package
)

type packStore struct {
	h   *Host
	dir string

	mu     sync.Mutex
	used   int64
	when   map[string]time.Time // sha -> when it was last useful (served, or taken)
	taking map[string]bool      // sha -> a writer has its .part file now
}

func newPackStore(h *Host, dir string) *packStore {
	s := &packStore{h: h, dir: dir, when: map[string]time.Time{}, taking: map[string]bool{}}
	s.scan()
	return s
}

var errOnItsWay = errors.New("that package is already on its way")

// begin: this caller may write sha's .part file; nobody else may until end.
// Two fetches of one package at once (a round's, and an Install press's)
// wrote the same .part file over each other, and the sum then failed for
// both (found in review, 2026-11-30).
func (s *packStore) begin(sha string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.taking[sha] {
		return false
	}
	s.taking[sha] = true
	return true
}

func (s *packStore) end(sha string) {
	s.mu.Lock()
	delete(s.taking, sha)
	s.mu.Unlock()
}

// budget: how many bytes the store may use. A seeder holds the whole pack
// and is not swept; everyone else keeps what fits.
func (s *packStore) budget() int64 {
	set := s.h.settings.get()
	if set.NetSeed {
		return 1 << 62
	}
	mb := set.NetStoreMB
	if mb <= 0 {
		mb = netStoreBudgetMB
	}
	if mb < 64 {
		mb = 64
	}
	return int64(mb) << 20
}

func validSHA(sha string) bool {
	return len(sha) == 64 && strings.Trim(strings.ToLower(sha), "0123456789abcdef") == ""
}

func (s *packStore) path(sha string) string {
	return filepath.Join(s.dir, strings.ToLower(sha)+".pkg")
}

// scan: what is on the disk already, and what it costs
func (s *packStore) scan() {
	ents, err := os.ReadDir(s.dir)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.used = 0
	for _, e := range ents {
		name := e.Name()
		if !e.IsDir() && strings.HasSuffix(name, ".part") {
			// a fetch that was cut off by Pung ending: nobody will finish it,
			// and it would otherwise sit on the disk for good
			os.Remove(filepath.Join(s.dir, name)) //nolint:errcheck
			continue
		}
		if e.IsDir() || !strings.HasSuffix(name, ".pkg") {
			continue
		}
		sha := strings.TrimSuffix(name, ".pkg")
		if !validSHA(sha) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		s.used += info.Size()
		s.when[sha] = info.ModTime()
	}
}

// has: this deployment can hand that package on
func (s *packStore) has(sha string) bool {
	if !validSHA(sha) {
		return false
	}
	_, err := os.Stat(s.path(sha))
	return err == nil
}

func (s *packStore) size(sha string) int64 {
	fi, err := os.Stat(s.path(sha))
	if err != nil {
		return 0
	}
	return fi.Size()
}

// open: the package, for a member that asked for it
func (s *packStore) open(sha string) (*os.File, int64, error) {
	if !validSHA(sha) {
		return nil, 0, errors.New("that is not a checksum")
	}
	f, err := os.Open(s.path(sha))
	if err != nil {
		return nil, 0, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, 0, err
	}
	s.mu.Lock()
	s.when[strings.ToLower(sha)] = time.Now()
	s.mu.Unlock()
	return f, fi.Size(), nil
}

// keep: a package Pung has downloaded and verified goes into the store. The
// checksum is summed again here: the store's own answer must never rest on
// what a caller said.
func (s *packStore) keep(sha, from string) error {
	if !validSHA(sha) {
		return errors.New("that is not a checksum")
	}
	sha = strings.ToLower(sha)
	if s.has(sha) {
		return nil
	}
	if !s.begin(sha) {
		return errOnItsWay
	}
	defer s.end(sha)
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer src.Close()
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	tmp := s.path(sha) + ".part"
	dst, err := os.Create(tmp)
	if err != nil {
		return err
	}
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, sum), io.LimitReader(src, maxPackageBytes+1))
	cerr := dst.Close()
	if err == nil {
		err = cerr
	}
	if err == nil && n > maxPackageBytes {
		err = errors.New("that package is too large")
	}
	if err == nil && hex.EncodeToString(sum.Sum(nil)) != sha {
		err = fmt.Errorf("it is not the package %s", sha[:8])
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, s.path(sha)); err != nil {
		os.Remove(tmp)
		return err
	}
	s.mu.Lock()
	s.used += n
	s.when[sha] = time.Now()
	s.mu.Unlock()
	s.sweep()
	return nil
}

// take: a package read from a member, written straight into the store and
// summed as it arrives. It is in the store only if the sum is the one asked
// for, so a member cannot fill a disk with something else.
func (s *packStore) take(sha string, r io.Reader, size int64) (int64, error) {
	if !validSHA(sha) {
		return 0, errors.New("that is not a checksum")
	}
	sha = strings.ToLower(sha)
	if size > maxPackageBytes {
		return 0, errors.New("that package is too large")
	}
	if !s.begin(sha) {
		return 0, errOnItsWay
	}
	defer s.end(sha)
	if s.has(sha) {
		return 0, nil // (the other writer finished while this one waited to begin)
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return 0, err
	}
	tmp := s.path(sha) + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return 0, err
	}
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, sum), io.LimitReader(r, maxPackageBytes+1))
	cerr := f.Close()
	if err == nil {
		err = cerr
	}
	switch {
	case err != nil:
	case n > maxPackageBytes:
		err = errors.New("that package is too large")
	case size > 0 && n != size:
		err = fmt.Errorf("it stopped after %d of %d bytes", n, size)
	case hex.EncodeToString(sum.Sum(nil)) != sha:
		err = errors.New("what came is not the package that was asked for")
	}
	if err != nil {
		os.Remove(tmp)
		return n, err
	}
	if err := os.Rename(tmp, s.path(sha)); err != nil {
		os.Remove(tmp)
		return n, err
	}
	s.mu.Lock()
	s.used += n
	s.when[sha] = time.Now()
	s.mu.Unlock()
	s.sweep()
	return n, nil
}

func (s *packStore) remove(sha string) {
	if !validSHA(sha) {
		return
	}
	sha = strings.ToLower(sha)
	if fi, err := os.Stat(s.path(sha)); err == nil {
		os.Remove(s.path(sha)) //nolint:errcheck
		s.mu.Lock()
		s.used -= fi.Size()
		delete(s.when, sha)
		s.mu.Unlock()
	}
}

// sweep: what is over the budget goes, the least useful first. A package the
// pack no longer names goes before one it does, whatever its age: a store
// full of what nobody can install any more helps nobody.
func (s *packStore) sweep() {
	budget := s.budget()
	s.mu.Lock()
	over := s.used - budget
	s.mu.Unlock()
	if over <= 0 {
		return
	}
	wanted := map[string]bool{}
	if s.h != nil && s.h.mods != nil {
		for _, e := range s.h.mods.catalogEntries() {
			if e.SHA256 != "" {
				wanted[strings.ToLower(e.SHA256)] = true
			}
		}
	}
	type row struct {
		sha  string
		when time.Time
		size int64
		keep bool
	}
	var rows []row
	s.mu.Lock()
	for sha, t := range s.when {
		rows = append(rows, row{sha, t, s.size(sha), wanted[sha]})
	}
	s.mu.Unlock()
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].keep != rows[j].keep {
			return !rows[i].keep
		}
		return rows[i].when.Before(rows[j].when)
	})
	for _, r := range rows {
		if over <= 0 {
			break
		}
		s.remove(r.sha)
		over -= r.size
		log.Printf("network: the store is full: %s… let go", r.sha[:8])
	}
}

// held: what the store holds, newest first (the page, and what a member is told)
func (s *packStore) held() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.when))
	for sha := range s.when {
		out = append(out, sha)
	}
	sort.Slice(out, func(i, j int) bool { return s.when[out[i]].After(s.when[out[j]]) })
	return out
}

func (s *packStore) count() (int, int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.when), s.used
}
