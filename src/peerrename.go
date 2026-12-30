package main

// peerrename.go: a preset its player gave another name has it on their other deployments too.
//
// A rename is a new file and one that is gone, and nothing is removed by a peer: so the sound stood under both names
// everywhere but where it was renamed (the owner saved two edited sounds on an iPad and named them a moment later; the
// phone had four, 2026-12-30). The new file therefore says what it was: the checksums of its contents under the names
// before (shareFile.Was). A deployment that has the new one lets the old one go, only while all of this holds:
//
//   - the old one is byte for byte what was renamed: one that was edited here stays, beside the new one;
//   - the one who says so has not the old one itself (saved again under that name since);
//   - the new one is the later version, so that a name given back (A, B, A) does not go round for ever.
//
// A deletion is still no other deployment's: that rule stands.

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// maxWas: how many names before are remembered
const maxWas = 16

// wasBut: the checksums but one (a sound that got an earlier name back is what it was then, to the byte)
func wasBut(was []string, sha string) []string {
	var out []string
	for _, h := range was {
		if h != sha && !slices.Contains(out, h) {
			out = append(out, h)
		}
	}
	return out[max(0, len(out)-maxWas):]
}

// presetMoved: the player gave a preset another name: its file old, with that content, is path now
func (h *Host) presetMoved(old, sha, path string) {
	if h.peers != nil && h.peers.sync != nil {
		h.peers.sync.moved(old, sha, path)
	}
}

func (s *syncer) moved(old, sha, path string) {
	if !s.ps.active() {
		return
	}
	s.scanMu.Lock()
	was, ok := s.hashes[old]
	if !ok || was.Sha != sha { // (the folders were looked at between the two steps of the rename: the old file is forgotten already)
		if l, had := s.left[old]; had && l.Sha == sha {
			was = l
		}
	}
	he := s.hashes[path]
	he.Was = wasBut(append(append(slices.Clone(he.Was), was.Was...), sha), he.Sha)
	if he.Sha == "" { // (not looked at yet: the next look makes it one version later than it was)
		he.Ver = max(was.Ver, 1)
	} else {
		he.Ver = max(he.Ver, was.Ver+1)
	}
	s.hashes[path] = he
	s.unsaved = true
	s.scanMu.Unlock()
	s.kick()
}

// leaves: a file is gone: what was known of it is kept for a moment (moved). Under scanMu
func (s *syncer) leaves(p string) {
	if s.left == nil || len(s.left) > 512 {
		s.left = map[string]hashEntry{}
	}
	s.left[p] = s.hashes[p]
}

// wasBefore: what a file that came was before, kept with it: it is said on to the next deployment
func (s *syncer) wasBefore(p string, was []string) {
	if len(was) == 0 {
		return
	}
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	he, ok := s.hashes[p]
	if !ok {
		return
	}
	if n := wasBut(append(slices.Clone(he.Was), was[max(0, len(was)-maxWas):]...), he.Sha); !slices.Equal(n, he.Was) {
		he.Was = n
		s.hashes[p] = he
		s.unsaved = true
	}
}

// renameOf: f is a later name of a file that is here (it is wanted though it was here before under this very name)
func renameOf(f shareFile, local []shareFile) bool {
	return len(f.Was) > 0 && slices.ContainsFunc(local, func(g shareFile) bool {
		return g.folder() == f.folder() && f.Ver > g.Ver && slices.Contains(f.Was, g.Sha)
	})
}

// dropRenamed: the peer's files say that some of those here have another name now, and it is here: the old one goes
func (s *syncer) dropRenamed(remote []shareFile) {
	there := map[string]bool{}
	for _, f := range remote {
		there[f.key()] = true
	}
	local := s.manifest()
	here := map[string]shareFile{}
	for _, g := range local {
		here[g.key()] = g
	}
	gone := false
	for _, f := range remote {
		if len(f.Was) == 0 || f.Module != ownPresets {
			continue
		}
		n, ok := here[f.key()]
		if !ok {
			continue // (it comes first, and the old one goes with the next exchange)
		}
		s.mu.Lock()
		fo, ok := s.folderOf(f)
		s.mu.Unlock()
		if !ok || !fo.Own {
			continue
		}
		s.wasBefore(filepath.Join(fo.Dir, n.Name), f.Was) // (it had come from a Pung that does not say so)
		for _, g := range local {
			if g.folder() != f.folder() || !slices.Contains(f.Was, g.Sha) || f.Ver <= g.Ver || there[g.key()] || g.key() == f.key() {
				continue
			}
			p := filepath.Join(fo.Dir, g.Name)
			if sha, _, _, err := soundSha(p); err != nil || sha != g.Sha || !s.unchangedHere(p) {
				continue
			}
			from, to := soundNameIn(p), soundNameIn(filepath.Join(fo.Dir, n.Name))
			if err := os.Remove(p); err != nil {
				continue
			}
			gone = true
			log.Printf("peers: %s: %s is called %s now", f.Path, from, to)
			if s.h != nil && s.h.sounds != nil {
				s.h.sounds.renamedElsewhere(f.Path, from, to)
			}
		}
	}
	if gone {
		s.scan()
	}
}

// soundNameIn: the name a preset's file says, which its file's name may not hold whole ("A/B"); the file's where it says none
func soundNameIn(p string) string {
	var doc struct {
		Name string `json:"name"`
	}
	if raw, err := os.ReadFile(p); err == nil && json.Unmarshal(raw, &doc) == nil && doc.Name != "" {
		return doc.Name
	}
	return strings.TrimSuffix(filepath.Base(p), ".json")
}

// renamedElsewhere: what goes by a user sound's name here follows it: favourites, tags, the devices that play it, its collections
func (lib *soundLib) renamedElsewhere(module, from, to string) {
	if lib.store == nil {
		return
	}
	lib.store.Update(module, func(ix *soundIndex) { ix.renameUser(from, to) }) //nolint:errcheck
	if lib.store.onRenamed != nil {
		lib.store.onRenamed(module, from, to)
	}
	go lib.SyncRacks(module)
	lib.eachDevice(module, func(d *device) {
		if c := d.snd.current; c != nil && c.Source == "user" && c.Name == from {
			c.Name = to
		}
	})
}
