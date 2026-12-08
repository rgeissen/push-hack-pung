package main

// clipstore.go: the clips this Pung keeps, and the ones its own page plays.
//
// A clip is a few seconds of ONE preset file, played through its instrument
// (clips.go), kept by that file's checksum in <data>/network/clips. Two
// readers: pung.live's index, which is sent the clips of what this player
// shares (netclips.go), and this deployment's own page, which draws each of
// the player's presets by its waveform and plays it where no device of its
// instrument is in the Set ("Yours", library.js). The page asks for the
// presets it shows (POST /api/clips/want); what is not made yet is made in the
// background, one at a time, only while the machine is not busy.
//
// Never a clip: of an instrument that needs files of its player's (an
// emulator: its engine is a process of its own, one at a time, and heavy), of
// one that is not installed, on a Move.

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

func (h *Host) clipsDir() string { return filepath.Join(h.dataDir, "network", "clips") }

func (h *Host) clipPath(id string) string { return filepath.Join(h.clipsDir(), id+".pcm.gz") }

// clipKept: a clip made here earlier, as it travels (gzip)
func (h *Host) clipKept(id string) ([]byte, bool) {
	raw, err := os.ReadFile(h.clipPath(id))
	return raw, err == nil && len(raw) > 0
}

// clipRefused: a clip that could not be made lately, and why
func (h *Host) clipRefused(id string) (string, bool) {
	p := filepath.Join(h.clipsDir(), id+".none")
	fi, err := os.Stat(p)
	if err != nil || time.Since(fi.ModTime()) > clipRetry {
		return "", false
	}
	why, _ := os.ReadFile(p)
	return string(why), true
}

func (h *Host) clipMark(id, why string) {
	os.MkdirAll(h.clipsDir(), 0o755)                                          //nolint:errcheck
	os.WriteFile(filepath.Join(h.clipsDir(), id+".none"), []byte(why), 0o644) //nolint:errcheck
}

// clipOf: the clip of one preset file (raw: its bytes, id: their checksum),
// made, kept and returned as it travels. errClipNotHere: this Pung makes none
// of it (its instrument is not installed, or needs its player's files).
// errClipBusy: not now.
func (h *Host) clipOf(id string, raw []byte) ([]byte, error) {
	if gz, ok := h.clipKept(id); ok {
		return gz, nil
	}
	if why, ok := h.clipRefused(id); ok {
		return nil, errors.New(why)
	}
	if onMove || h.mods == nil {
		return nil, errClipNotHere
	}
	var p struct {
		Module string          `json:"module"`
		State  json.RawMessage `json:"state"`
		Pung   struct {
			Tags []string `json:"tags"`
		} `json:"pung"`
	}
	if json.Unmarshal(raw, &p) != nil || p.Module == "" || len(p.State) == 0 {
		h.clipMark(id, "not a preset this Pung can read")
		return nil, errors.New("not a preset this Pung can read")
	}
	in, ok := h.mods.installed()[p.Module]
	if !ok || shared(assetSpecs(in.Dir)) {
		return nil, errClipNotHere
	}
	state := string(p.State)
	var s string
	if json.Unmarshal(p.State, &s) == nil {
		state = s
	}
	if h.gov != nil {
		if busy, _, ok := h.gov.govLoad(); ok && busy > clipBusyPct*float64(runtime.NumCPU()) {
			return nil, errClipBusy
		}
	}
	pcm, err := clipRenderer(h.modulesDir, renderJob{Module: p.Module, Prefix: "synth", State: state, Tags: p.Pung.Tags})
	if errors.Is(err, errClipDropouts) {
		return nil, errClipBusy // (the machine could not keep up: later, not a mark)
	}
	if err != nil {
		h.clipMark(id, err.Error())
		return nil, err
	}
	var gz bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&gz, gzip.BestCompression)
	zw.Write(pcm) //nolint:errcheck
	zw.Close()    //nolint:errcheck
	if err := os.MkdirAll(h.clipsDir(), 0o755); err != nil {
		return nil, err
	}
	tmp := h.clipPath(id) + ".part"
	if err := os.WriteFile(tmp, gz.Bytes(), 0o644); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, h.clipPath(id)); err != nil {
		return nil, err
	}
	return gz.Bytes(), nil
}

// ---- for this deployment's own page ------------------------------------------

// clipDesk: what the page's asking needs remembered: each file's checksum (by
// its path, size and time: a preset that carries its sound is megabytes),
// each kept clip's waveform, and the files waiting to be made
type clipDesk struct {
	once  sync.Once
	mu    sync.Mutex
	sums  map[string]string // path|size|time -> checksum
	looks map[string]clipLook
	wait  []string // paths, in the order asked
	in    map[string]bool
	wake  chan struct{}
}

type clipLook struct {
	Wave    string
	Seconds float64
}

var clipDeskWait = 20 * time.Second // a busy machine is asked again after this

func (h *Host) desk() *clipDesk {
	d := &h.clipsAt
	d.once.Do(func() {
		d.sums, d.looks, d.in, d.wake = map[string]string{}, map[string]clipLook{}, map[string]bool{}, make(chan struct{}, 1)
		go h.clipWorker()
	})
	return d
}

// clipSum: a preset file's checksum, which is its clip's name
func (h *Host) clipSum(path string) (string, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	k := fmt.Sprintf("%s|%d|%d", path, fi.Size(), fi.ModTime().UnixNano())
	d := h.desk()
	d.mu.Lock()
	id, ok := d.sums[k]
	d.mu.Unlock()
	if ok {
		return id, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	id = hex.EncodeToString(sum[:])
	d.mu.Lock()
	if len(d.sums) > 20000 {
		d.sums = map[string]string{}
	}
	d.sums[k] = id
	d.mu.Unlock()
	return id, nil
}

// clipLookOf: a kept clip's waveform and length
func (h *Host) clipLookOf(id string) (clipLook, bool) {
	d := h.desk()
	d.mu.Lock()
	l, ok := d.looks[id]
	d.mu.Unlock()
	if ok {
		return l, true
	}
	gz, ok := h.clipKept(id)
	if !ok {
		return clipLook{}, false
	}
	pcm, err := clipSamples(gz)
	if err != nil || len(pcm) < 4 {
		return clipLook{}, false
	}
	l = clipLook{Wave: clipWave(pcm), Seconds: float64(len(pcm)/4) / clipRate}
	d.mu.Lock()
	if len(d.looks) > 20000 {
		d.looks = map[string]clipLook{}
	}
	d.looks[id] = l
	d.mu.Unlock()
	return l, true
}

// clipWant: this file's clip is to be made, when the machine has time
func (h *Host) clipWant(path string) {
	d := h.desk()
	d.mu.Lock()
	if !d.in[path] && len(d.wait) < 2000 {
		d.in[path] = true
		d.wait = append(d.wait, path)
	}
	d.mu.Unlock()
	select {
	case d.wake <- struct{}{}:
	default:
	}
}

func (h *Host) clipWorker() {
	d := &h.clipsAt
	for {
		d.mu.Lock()
		var path string
		if len(d.wait) > 0 {
			path = d.wait[0]
		}
		d.mu.Unlock()
		if path == "" {
			<-d.wake
			continue
		}
		done := true
		if raw, err := os.ReadFile(path); err == nil {
			sum := sha256.Sum256(raw)
			if _, err := h.clipOf(hex.EncodeToString(sum[:]), raw); errors.Is(err, errClipBusy) {
				done = false
			}
		}
		if !done {
			time.Sleep(clipDeskWait) // (the same file again: what the page shows first is made first)
			continue
		}
		d.mu.Lock()
		if len(d.wait) > 0 && d.wait[0] == path {
			d.wait = d.wait[1:]
		}
		delete(d.in, path)
		d.mu.Unlock()
	}
}

// clipRoutes: for the deployment's own page alone (pung.live's page has the
// index's clips, and may not ask a deployment for its player's presets)
func (h *Host) clipRoutes(mux *http.ServeMux) {
	// the presets the page shows: which have a clip (its waveform, its length),
	// which are being made, which will have none
	mux.HandleFunc("POST /api/clips/want", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Items []struct {
				Module string `json:"module"`
				Name   string `json:"name"`
			} `json:"items"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in) != nil || len(in.Items) > 200 {
			fail(w, 400, "the presets to hear, two hundred at most")
			return
		}
		out := []map[string]any{}
		for _, it := range in.Items {
			row := map[string]any{"module": it.Module, "name": it.Name, "state": "none"}
			out = append(out, row)
			if h.sounds == nil {
				continue
			}
			var inst installed
			here := false
			if h.mods != nil {
				inst, here = h.mods.installed()[it.Module]
			}
			// where this Pung cannot record it (a Move plays nothing: Schwung does; an instrument not installed
			// here), a preset taken from the network as it came has its maker's recording: the very same sound
			if !recordsHere(here) {
				h.makersClip(row, it.Module, it.Name)
				if row["state"] == "none" {
					h.siblingsClip(row, it.Module, it.Name) // (their own: from another of their Pungs, peerclips.go)
				}
				continue
			}
			if shared(assetSpecs(inst.Dir)) {
				continue
			}
			_, path, err := h.sounds.store.find(it.Module, it.Name)
			if err != nil {
				continue
			}
			id, err := h.clipSum(path)
			if err != nil {
				continue
			}
			row["id"] = id
			if l, ok := h.clipLookOf(id); ok {
				row["state"], row["wave"], row["seconds"] = "kept", l.Wave, l.Seconds
			} else if why, no := h.clipRefused(id); no {
				row["why"] = why
			} else {
				row["state"] = "making"
				h.clipWant(path)
			}
		}
		writeJSON(w, 200, map[string]any{"ok": true, "clips": out})
	})
	mux.HandleFunc("GET /api/clips/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSuffix(r.PathValue("id"), ".wav")
		gz, ok := h.clipKept(id)
		if !validSHA(id) || !ok {
			fail(w, 404, "no clip of that")
			return
		}
		zr, err := gzip.NewReader(bytes.NewReader(gz))
		if err != nil {
			fail(w, 500, "that clip cannot be read")
			return
		}
		pcm, err := io.ReadAll(io.LimitReader(zr, 8<<20))
		if err != nil {
			fail(w, 500, "that clip cannot be read")
			return
		}
		hdr := make([]byte, 44)
		copy(hdr, "RIFF")
		binary.LittleEndian.PutUint32(hdr[4:], uint32(36+len(pcm)))
		copy(hdr[8:], "WAVEfmt ")
		binary.LittleEndian.PutUint32(hdr[16:], 16)
		binary.LittleEndian.PutUint16(hdr[20:], 1) // PCM
		binary.LittleEndian.PutUint16(hdr[22:], 2)
		binary.LittleEndian.PutUint32(hdr[24:], clipRate)
		binary.LittleEndian.PutUint32(hdr[28:], clipRate*4)
		binary.LittleEndian.PutUint16(hdr[32:], 4)
		binary.LittleEndian.PutUint16(hdr[34:], 16)
		copy(hdr[36:], "data")
		binary.LittleEndian.PutUint32(hdr[40:], uint32(len(pcm)))
		w.Header().Set("Content-Type", "audio/wav")
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable") // (a clip is the bytes of one file: it never changes)
		w.Header().Set("Content-Length", fmt.Sprint(44+len(pcm)))
		w.Write(hdr) //nolint:errcheck
		w.Write(pcm) //nolint:errcheck
	})
}

// makersClip: the recording its maker's Pung made of a preset this player took from the network and kept as it
// came (the list's "Made by": soundtags.go, madeOf), as the network's list plays it: from the index, by the
// object's id, drawn by the waveform the index keeps with it. A preset of the player's own, or one they changed,
// has none here: a recording of another sound would be a lie.
func (h *Host) makersClip(row map[string]any, module, name string) {
	if h.sounds == nil || h.netw == nil {
		return
	}
	md := h.sounds.madeOf(module, name)
	if md == nil || !validSHA(md.ID) {
		return
	}
	wave, ok := h.netw.objectClip("preset", md.ID)
	if !ok {
		row["why"] = "No recording of it here: its maker's Pung has not made one yet"
		return
	}
	if base := indexAddress(); base != "" {
		row["state"], row["id"], row["wave"], row["seconds"] = "kept", md.ID, wave, 6.0
		row["url"] = strings.TrimRight(base, "/") + "/v1/index/clip/" + md.ID + ".aac"
		row["from"] = "maker"
	}
}

// recordsHere: this Pung can record a preset of an instrument (installed: here). Never on a Move, whose Pung plays
// nothing. A variable for the tests, which have their instruments installed
var recordsHere = func(installedHere bool) bool { return !onMove && installedHere }

// siblingsClip: the recording of a preset of the player's that this Pung cannot make, from another of their Pungs
// (peerclips.go): kept here once one came, asked for while it has not
func (h *Host) siblingsClip(row map[string]any, module, name string) {
	_, path, err := h.sounds.store.find(module, name)
	if err != nil {
		return
	}
	id, err := h.clipSum(path)
	if err != nil {
		return
	}
	row["id"] = id
	if l, ok := h.clipLookOf(id); ok {
		row["state"], row["wave"], row["seconds"] = "kept", l.Wave, l.Seconds
		delete(row, "why")
		return
	}
	switch h.peerClipWant(module, name, id) {
	case "asking", "making":
		row["state"], row["why"] = "making", "Your other Pungs are recording it"
	default:
		delete(row, "id")
		row["why"] = "None of your other Pungs has it with its instrument installed to record it"
	}
}
