package main

// face.go: a device's Pung screen for a face in its host: a Max for Live
// device beside a Pung device in Live, which puts the device's Pung screen on
// a Push 3 in Control mode and in Live's device chain (the owner, 2026-12-03:
// "I want the full experience - and a consistent experience").
//
// A Max device reaches the Push's screen through live.push (a 960 x 160 ARGB
// matrix: github.com/Cardamien/push3-max-lab) and hides Push's own encoder row
// through Live's view_state API; it reads Pung over HTTP as text only, and
// loads a picture file into a matrix in about 2 ms. So the face asks here, and
// Pung writes the device's frames as picture files while it does:
//
//	POST /api/devices/{n}/face            {"on": true|false} -> {"file", "seq"}
//	     the device's own Push view runs (the one its window shows: winview.go)
//	     and every frame it draws is written to "file" while a face has asked
//	     within faceHold. Asked again every second or two by a face that shows.
//	<file>.seq beside the picture: the frame's number, written after it; a face reads it many times a
//	     second and loads the picture when it changes (the way the prototype's face uses)
//	GET  /api/devices/{n}/face/next?seq=N -> {"file", "seq"}
//	     when a frame newer than N has been written (waits up to faceWait)
//	POST /api/devices/{n}/face/midi       {"msg": [status, data1, data2]} or a list of them
//	     the Push's own MIDI (an encoder's relative CC, its touch note, a button)
//	     into the device's view, exactly as the Push in Standalone sends it to
//	     Pung's view (surface.handle): one grammar on both.
//
// The file is written whole and renamed into place, so a face never reads
// half a frame.

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

const (
	faceHold = 5 * time.Second // a face that has not asked for this long is gone
	faceWait = 2 * time.Second // how long a face's wait for the next frame is held
)

// winFace: the face of one device's view
type winFace struct {
	mu    sync.Mutex
	asked time.Time
	seq   uint64
	file  string
	wake  chan struct{} // closed when a frame is written
}

func (f *winFace) active() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.asked.IsZero() && time.Since(f.asked) < faceHold
}

// faceFrame: the frame just drawn, written for the face while it is there
func (w *winView) faceFrame(img *image.NRGBA) {
	f := &w.face
	if img == nil || !f.active() {
		return
	}
	var b bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if enc.Encode(&b, img) != nil {
		return
	}
	f.mu.Lock()
	path := f.file
	f.mu.Unlock()
	if path == "" || os.MkdirAll(filepath.Dir(path), 0o755) != nil {
		return
	}
	tmp := path + ".tmp"
	if os.WriteFile(tmp, b.Bytes(), 0o644) != nil || os.Rename(tmp, path) != nil {
		return
	}
	f.mu.Lock()
	f.seq++
	seq := f.seq
	close(f.wake)
	f.wake = make(chan struct{})
	f.mu.Unlock()
	// the frame's number beside it: a face looks at these few bytes many times a second and loads the
	// picture when they change. (Waiting on .../face/next stalled in Max while the encoders' requests
	// went out: two seconds with no frame while turning, measured 2026-12-03.)
	os.WriteFile(path+".seq.tmp", []byte(strconv.FormatUint(seq, 10)), 0o644) //nolint:errcheck
	os.Rename(path+".seq.tmp", path+".seq")                                    //nolint:errcheck
}

// faceAsk: a face shows (on) or is gone (off)
func (w *winView) faceAsk(on bool, file string) (string, uint64) {
	f := &w.face
	f.mu.Lock()
	if f.wake == nil {
		f.wake = make(chan struct{})
	}
	if on {
		f.asked = time.Now()
		f.file = file
	} else {
		f.asked = time.Time{}
	}
	path, seq := f.file, f.seq
	f.mu.Unlock()
	w.mu.Lock()
	looked := len(w.subs) > 0
	w.mu.Unlock()
	if on {
		w.u.focused.Store(true) // (something looks: the view draws)
		w.u.dirty.Store(true)
		select {
		case w.u.focusWake <- struct{}{}:
		default:
		}
	} else if !looked {
		w.u.focused.Store(false)
	}
	return path, seq
}

// faceNext: the next frame after seq, or what there is when faceWait has passed
func (w *winView) faceNext(seq uint64) (string, uint64) {
	f := &w.face
	f.mu.Lock()
	if f.wake == nil {
		f.wake = make(chan struct{})
	}
	if f.seq != seq {
		defer f.mu.Unlock()
		return f.file, f.seq
	}
	wake := f.wake
	f.mu.Unlock()
	select {
	case <-wake:
	case <-time.After(faceWait):
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.file, f.seq
}

func (h *Host) faceRoutes(mux *http.ServeMux) {
	fileFor := func(d *device) string {
		return filepath.Join(h.dataDir, "face", strconv.Itoa(d.s.Index)+".png")
	}
	mux.HandleFunc("POST /api/devices/{n}/face", func(w http.ResponseWriter, r *http.Request) {
		d, ok := h.deviceFromPath(w, r)
		if !ok {
			return
		}
		in := struct {
			On *bool `json:"on"`
		}{}
		json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in) //nolint:errcheck // (no body: on)
		on := in.On == nil || *in.On
		path, seq := h.winViewFor(d).faceAsk(on, fileFor(d))
		writeJSON(w, 200, map[string]any{"ok": true, "file": path, "seq": seq, "on": on})
	})
	mux.HandleFunc("GET /api/devices/{n}/face/next", func(w http.ResponseWriter, r *http.Request) {
		d, ok := h.deviceFromPath(w, r)
		if !ok {
			return
		}
		seq, _ := strconv.ParseUint(r.URL.Query().Get("seq"), 10, 64)
		path, now := h.winViewFor(d).faceNext(seq)
		writeJSON(w, 200, map[string]any{"ok": true, "file": path, "seq": now})
	})
	mux.HandleFunc("POST /api/devices/{n}/face/midi", func(w http.ResponseWriter, r *http.Request) {
		d, ok := h.deviceFromPath(w, r)
		if !ok {
			return
		}
		raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<16))
		var many struct {
			Msgs [][]int `json:"msgs"`
			Msg  []int   `json:"msg"`
		}
		if json.Unmarshal(raw, &many) != nil || (len(many.Msg) == 0 && len(many.Msgs) == 0) {
			fail(w, 400, `body must be {"msg":[status,data1,data2]} or {"msgs":[[...],...]}`)
			return
		}
		if len(many.Msg) > 0 {
			many.Msgs = append(many.Msgs, many.Msg)
		}
		wv := h.winViewFor(d)
		for _, m := range many.Msgs {
			if len(m) < 2 || len(m) > 3 {
				continue
			}
			b := make([]byte, len(m))
			for i, v := range m {
				b[i] = byte(v)
			}
			wv.u.handle(b)
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	})
}
