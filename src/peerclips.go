package main

// peerclips.go: the recording of a player's own preset, from another of their Pungs (the owner, 2026-12-08: a
// Move's own presets showed no waveform and could not be heard; "let's tackle all the open items").
//
// A recording is a few seconds of ONE preset file played through its instrument, kept by that file's checksum
// (clipstore.go). A Pung that plays nothing - a Move, where Schwung plays the instruments - cannot make one. But the
// player's own presets are on all their Pungs, the same bytes (the first tier copies files as they are:
// peersync.go), so the same checksum names the same recording everywhere. So such a Pung asks its own: one that has
// the recording hands it over; one that can make it (the instrument installed, the very same file) starts to and
// says so; the asker keeps what it gets and plays it as one of its own.
//
// Between the player's own deployments only (the peer port, both sides named by pung.live's grant), asked only
// while the page shows the preset, at most twice a minute per preset, and nothing is recorded on the asker.

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"sync"
	"time"
)

var peerClipEvery = 30 * time.Second // how soon the same recording is asked for again

const peerClipMax = 8 << 20 // a recording as it travels: a few seconds, far less in fact

// peerClipState: what this Pung last heard about a recording it asked its other Pungs for
type peerClipState struct {
	at    time.Time
	state string // "asking" | "making" (a sibling is recording it) | "none" (none can)
}

type peerClips struct {
	mu sync.Mutex
	at map[string]*peerClipState
}

func (h *Host) peerClipAsks() *peerClips {
	h.peerClipOnce.Do(func() { h.peerClipsAt = &peerClips{at: map[string]*peerClipState{}} })
	return h.peerClipsAt
}

// peerClipWant: the recording of the player's preset id (its file's checksum) from their other Pungs, asked in the
// background; what is known of it now. "kept" never comes back from here: the caller finds the file then.
func (h *Host) peerClipWant(module, name, id string) string {
	if h.peers == nil || h.peers.ps == nil || h.peers.pn == nil || !validSHA(id) {
		return "none"
	}
	pc := h.peerClipAsks()
	pc.mu.Lock()
	st := pc.at[id]
	if st != nil && time.Since(st.at) < peerClipEvery {
		s := st.state
		pc.mu.Unlock()
		return s
	}
	if st == nil {
		st = &peerClipState{}
		pc.at[id] = st
	}
	st.at, st.state = time.Now(), "asking"
	pc.mu.Unlock()
	go func() {
		state := h.askPeersForClip(module, name, id)
		pc.mu.Lock()
		st.state = state
		pc.mu.Unlock()
	}()
	return "asking"
}

// askPeersForClip: each of the player's other Pungs in turn, until one hands the recording over ("kept") or says
// it is recording it ("making"); "none" where none can
func (h *Host) askPeersForClip(module, name, id string) string {
	q := url.Values{"id": {id}, "module": {module}, "name": {name}}
	making := false
	for _, p := range h.peers.ps.peers() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		res, err := h.peers.pn.call(ctx, p, "GET", peerProtocol+"/clip?"+q.Encode(), nil, nil)
		if err != nil {
			cancel()
			continue
		}
		gz, rerr := io.ReadAll(io.LimitReader(res.Body, peerClipMax+1))
		code := res.StatusCode
		res.Body.Close()
		cancel()
		if code == http.StatusAccepted {
			making = true
			continue
		}
		if rerr != nil || code != http.StatusOK || len(gz) > peerClipMax || !clipIsWhole(gz) {
			continue
		}
		if err := os.MkdirAll(h.clipsDir(), 0o755); err == nil && writeWhole(h.clipPath(id), gz, 0o644) == nil {
			return "kept"
		}
	}
	if making {
		return "making"
	}
	return "none"
}

// clipIsWhole: a recording as it travels reads to its end (gzip of 16-bit stereo samples)
func clipIsWhole(gz []byte) bool {
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return false
	}
	pcm, err := io.ReadAll(io.LimitReader(zr, 32<<20))
	return err == nil && len(pcm) >= 4 && len(pcm)%4 == 0
}

// answerPeerClip: another of this player's Pungs asks for the recording of a preset file (by its checksum): the
// recording where it is kept here; where it is not and this Pung can make it - the instrument installed, the very
// same file in its library - it starts to and says so (202); else nothing (404)
func (h *Host) answerPeerClip(w http.ResponseWriter, r *http.Request, _ string) {
	q := r.URL.Query()
	id := q.Get("id")
	if !validSHA(id) {
		peerFail(w, http.StatusBadRequest, "a recording is asked for by its preset's checksum", nil)
		return
	}
	if gz, ok := h.clipKept(id); ok {
		w.Header().Set("Content-Type", "application/gzip")
		w.Write(gz) //nolint:errcheck
		return
	}
	if err := h.clipMakeHere(q.Get("module"), q.Get("name"), id); err != nil {
		peerFail(w, http.StatusNotFound, err.Error(), nil)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]any{"making": true}) //nolint:errcheck
}

// clipMakeHere: start recording the player's preset module/name here, where it is the file id names and this Pung
// can record its instrument
func (h *Host) clipMakeHere(module, name, id string) error {
	if h.sounds == nil || h.mods == nil || notModule(module) || name == "" {
		return errors.New("no recording of it here")
	}
	inst, here := h.mods.installed()[module]
	if !recordsHere(here) || shared(assetSpecs(inst.Dir)) {
		return errors.New("this Pung records no preset of that instrument")
	}
	_, path, err := h.sounds.store.find(module, name)
	if err != nil {
		return errors.New("no such preset here")
	}
	if sum, err := h.clipSum(path); err != nil || sum != id {
		return errors.New("the preset here is another file than the one asked about")
	}
	if why, no := h.clipRefused(id); no {
		return errors.New(why)
	}
	h.clipWant(path)
	return nil
}
