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
//	POST /api/devices/{n}/face            {"on": true|false, "rows": 140} -> {"file", "seq"}
//	     rows: the rows of the Push's screen the picture may use. In Control mode the Push draws Live's
//	     tracks over the last twenty rows of a device's picture unless the device is in its edit mode
//	     (seen on a Push 3, 2026-12-03): the whole frame is then drawn into the rows above them, so
//	     that nothing of it stands under the tracks' names.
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
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	faceHold = 5 * time.Second // a face that has not asked for this long is gone
	faceWait = 2 * time.Second // how long a face's wait for the next frame is held
)

// winFace: the face of one device's view
type winFace struct {
	mu    sync.Mutex
	rows  int // the rows of the Push's screen the frame may use (0: all of them)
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
	f.mu.Lock()
	path, rows := f.file, f.rows
	f.mu.Unlock()
	if rows > 0 && rows < img.Bounds().Dy() {
		img = squeezeRows(img, rows)
	}
	var b bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if enc.Encode(&b, img) != nil {
		return
	}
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
	os.Rename(path+".seq.tmp", path+".seq")                                   //nolint:errcheck
}

// faceAsk: a face shows (on) or is gone (off)
func (w *winView) faceAsk(on bool, file string, rows int) (string, uint64) {
	f := &w.face
	f.mu.Lock()
	if f.wake == nil {
		f.wake = make(chan struct{})
	}
	changed := false
	if on {
		f.asked = time.Now()
		f.file = file
		changed = f.rows != rows
		f.rows = rows
	} else {
		f.asked = time.Time{}
	}
	path, seq := f.file, f.seq
	f.mu.Unlock()
	w.mu.Lock()
	looked := len(w.subs) > 0
	w.mu.Unlock()
	if on && changed {
		w.u.dirty.Store(true) // (the same picture again, in its new shape)
	}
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
	// (the file is named to the device with forward slashes: Max reads C:/Users/..., and its File
	// object and importmovie take a Windows path with backslashes for no file at all)
	fileFor := func(d *device) string {
		return filepath.Join(h.dataDir, "face", strconv.Itoa(d.s.Index)+".png")
	}
	mux.HandleFunc("POST /api/devices/{n}/face", func(w http.ResponseWriter, r *http.Request) {
		d, ok := h.deviceFromPath(w, r)
		if !ok {
			return
		}
		in := struct {
			On   *bool `json:"on"`
			Rows int   `json:"rows"`
		}{}
		json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in) //nolint:errcheck // (no body: on)
		on := in.On == nil || *in.On
		if in.Rows < 0 || in.Rows >= scrH {
			in.Rows = 0
		}
		path, seq := h.winViewFor(d).faceAsk(on, fileFor(d), in.Rows)
		writeJSON(w, 200, map[string]any{"ok": true, "file": filepath.ToSlash(path), "seq": seq, "on": on})
	})
	mux.HandleFunc("GET /api/devices/{n}/face/next", func(w http.ResponseWriter, r *http.Request) {
		d, ok := h.deviceFromPath(w, r)
		if !ok {
			return
		}
		seq, _ := strconv.ParseUint(r.URL.Query().Get("seq"), 10, 64)
		path, now := h.winViewFor(d).faceNext(seq)
		writeJSON(w, 200, map[string]any{"ok": true, "file": filepath.ToSlash(path), "seq": now})
	})
	// a face's own account of what it does, into Pung's log where the file face-debug lies in Pung's data
	// folder (a Max for Live device has no log of its own that anybody can read)
	mux.HandleFunc("POST /api/face/log", func(w http.ResponseWriter, r *http.Request) {
		if !exists(filepath.Join(h.dataDir, "face-debug")) {
			writeJSON(w, 200, map[string]any{"ok": true, "on": false})
			return
		}
		var in struct{ Who, Line string }
		json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&in) //nolint:errcheck
		// quoted: a line is one line of Pung's log, whatever it holds
		log.Printf("face: [%s] %s", strconv.Quote(cutRunes(in.Who, 60)), strconv.Quote(cutRunes(in.Line, 600)))
		writeJSON(w, 200, map[string]any{"ok": true, "on": true})
	})
	// which device took which mark: what a Max for Live device asks to find its own (pungwrap.js). Read
	// only: /api/devices hands its drop counters over and starts them again at every look, and a Set of
	// these devices asking every few seconds made them mean nothing (the review of 2026-12-03)
	mux.HandleFunc("GET /api/face/marks", func(w http.ResponseWriter, r *http.Request) {
		out := []map[string]any{}
		if h.prov != nil {
			for _, d := range h.prov.list() {
				m := map[string]any{"n": d.s.Index, "name": d.c.Name, "module": d.c.module}
				if mk := d.mark.Load(); mk > 0 {
					m["mark"] = mk - 1
				}
				out = append(out, m)
			}
		}
		writeJSON(w, 200, map[string]any{"ok": true, "devices": out})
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
		wv.u.mu.Lock()
		wv.u.pastEnd = 0
		wv.u.mu.Unlock()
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
		wv.u.mu.Lock()
		past := wv.u.pastEnd
		wv.u.pastEnd = 0
		wv.u.mu.Unlock()
		// past: the jog turned on past the device's first or last page; the device in the host moves Live's
		// selection to the neighbouring device, as Push's own jog moves through a chain (pungwrap.js)
		writeJSON(w, 200, map[string]any{"ok": true, "past": past})
	})
}

// squeezeRows: the frame drawn into its first rows, the rest left black: every row of it still there,
// each a little lower than it was (rows weighted by how much of them falls into a row of the result)
func squeezeRows(src *image.NRGBA, rows int) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 3; i < len(dst.Pix); i += 4 {
		dst.Pix[i] = 255
	}
	scale := float64(h) / float64(rows)
	for y := 0; y < rows; y++ {
		from, to := float64(y)*scale, float64(y+1)*scale
		y0, y1 := int(from), int(to)
		if y1 >= h {
			y1 = h - 1
		}
		for x := 0; x < w; x++ {
			var r, g, bl, sum float64
			for sy := y0; sy <= y1; sy++ {
				wt := math.Min(to, float64(sy+1)) - math.Max(from, float64(sy))
				if wt <= 0 {
					continue
				}
				o := src.PixOffset(b.Min.X+x, b.Min.Y+sy)
				r += float64(src.Pix[o]) * wt
				g += float64(src.Pix[o+1]) * wt
				bl += float64(src.Pix[o+2]) * wt
				sum += wt
			}
			if sum > 0 {
				o := dst.PixOffset(x, y)
				dst.Pix[o], dst.Pix[o+1], dst.Pix[o+2] = uint8(r/sum+0.5), uint8(g/sum+0.5), uint8(bl/sum+0.5)
			}
		}
	}
	return dst
}

// cutRunes: s, at most n runes long (never half a character)
func cutRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
