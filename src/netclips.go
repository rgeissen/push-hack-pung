package main

// netclips.go: the clips of this deployment's own presets, made here and sent
// to pung.live's index, so that a player on pung.live's pages hears a preset
// before taking it (clips.go says how one is made).
//
// The index asks: its answer to an announcement names the presets of this
// member it has no clip of (want_clips). Each is made here, once, and kept
// (<data>/network/clips/<id>.pcm.gz), so the index losing everything costs a
// round of sending, not of making. A clip is the bytes of ONE preset file (its
// id is that file's checksum): an edited preset is a new id and a new clip.
//
// What is never done: a clip of an instrument whose files are its player's own
// (it is not on the network at all), of one that is not installed here, or
// while the machine is busy (a Push playing a Set: the clip waits for the next
// round). A Move makes none (its Pung plays no instruments). A clip that could
// not be made is marked (<id>.none, with the reason) and not tried again for a
// month. A clip somebody made elsewhere (pung.live's seeder takes the clips of
// the presets it seeds from the machine that rendered them) is sent the same way.

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"log"
	"strings"
	"time"
)

var (
	clipSendWait = 90 * time.Second    // one clip to the index
	clipRetry    = 30 * 24 * time.Hour // a clip that could not be made is tried again after this
	clipMaxBytes = 2 << 20             // a clip as it travels (gzip of 6 s of 16-bit stereo: ~0.9 MB)
	clipBusyPct  = 50.0                // in percent of the whole machine: busier and no clip is made
	// clipMoreAfter: a round that sent this many, all it was asked for, asks for more at once
	clipMoreAfter = 50
)

func (n *network) clipsDir() string { return n.h.clipsDir() }

func (n *network) clipPath(id string) string { return n.h.clipPath(id) }

// clipKept: a clip made here earlier, as it travels (gzip)
func (n *network) clipKept(id string) ([]byte, bool) { return n.h.clipKept(id) }

// makeClip: the clip of one of this deployment's own presets, kept and
// returned as it travels (clipstore.go makes and keeps it: the same clips are
// what the player's own page plays). errClipNotHere: nothing to make it from
// here (it is not this deployment's, its instrument is not installed): not
// marked.
func (n *network) makeClip(id string) ([]byte, error) {
	item, _, err := n.itemBytes("preset", id)
	if err != nil {
		return nil, errClipNotHere // (not offered, or not any more: no recording of it leaves, though one is kept for the player's own page)
	}
	if raw, ok := n.clipKept(id); ok {
		return raw, nil
	}
	if why, ok := n.h.clipRefused(id); ok {
		return nil, errors.New(why)
	}
	if onMove || n.h == nil || n.h.mods == nil {
		return nil, errClipNotHere
	}
	return n.h.clipOf(id, item)
}

// clipRenderer: how a clip is made (tests make theirs without an instrument)
var clipRenderer = renderClip

var (
	errClipNotHere = errors.New("not this deployment's to make")
	errClipBusy    = errors.New("the machine is busy")
)

// clipSamples: a kept clip back as samples (a test, a check)
func clipSamples(gz []byte) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(io.LimitReader(zr, 8<<20))
}

// sendClips: what the index asked for, made where it is not made yet and sent,
// one at a time. A busy machine ends the round: the next announcement asks again.
func (r *netRegistry) sendClips(want []string) {
	r.mu.Lock()
	if r.clipping {
		r.mu.Unlock()
		return
	}
	r.clipping = true
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		r.clipping = false
		r.mu.Unlock()
	}()
	sent, made := 0, 0
	for _, id := range want {
		if !validSHA(id) || !r.n.live() {
			continue
		}
		_, had := r.n.clipKept(id)
		gz, err := r.n.makeClip(id)
		if errors.Is(err, errClipBusy) {
			log.Printf("network: clips: the machine is busy, the rest waits (%d sent)", sent)
			return
		}
		if err != nil {
			if !errors.Is(err, errClipNotHere) {
				log.Printf("network: no clip of %s: %v", id[:8], err)
			}
			continue
		}
		if !had {
			made++
		}
		if len(gz) > clipMaxBytes {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), clipSendWait)
		var out struct {
			OK    bool   `json:"ok"`
			Error string `json:"error,omitempty"`
		}
		err = r.callVia(ctx, r.slow, "/v1/index/clip", map[string]any{"v": 1, "id": id,
			"rate": clipRate, "channels": 2, "pcm": base64.StdEncoding.EncodeToString(gz)}, &out)
		cancel()
		if err != nil {
			log.Printf("network: a clip to the index: %v (%d sent)", err, sent)
			return
		}
		if !out.OK {
			log.Printf("network: the index took no clip of %s: %s", id[:8], strings.TrimSpace(out.Error))
			continue
		}
		sent++
	}
	if sent > 0 || made > 0 {
		log.Printf("network: clips: %d made here, %d sent to the index", made, sent)
	}
	// everything asked for went: the index names a few hundred at a time, so
	// it is asked at once for the rest rather than at the next announcement,
	// hours away (pung.live's seeder holds 468)
	if sent == len(want) && sent >= clipMoreAfter {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), indexAnnWait)
			defer cancel()
			r.announceLibrary(ctx, true) //nolint:errcheck
		}()
	}
}
