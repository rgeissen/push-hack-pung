package main

// rackrec.go: the rack records what it plays (docs/PUNG-RACK.md).
//
// The block puts what went to the audio device into a ring (rack_rt.c); this
// empties it into a file while a recording runs. A take is a 32-bit float
// WAV at the device's own rate, in <data>/recordings, named for the moment
// it began. Nothing of this is on the audio path.

import (
	"encoding/binary"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

type recorder struct {
	mu      sync.Mutex
	on      bool
	path    string
	f       *os.File
	frames  uint64
	rate    int
	started time.Time
	stop    chan struct{}
	peak    float64
}

func wavHeader(rate int, dataBytes uint32) []byte {
	h := make([]byte, 44)
	copy(h, "RIFF")
	binary.LittleEndian.PutUint32(h[4:], 36+dataBytes)
	copy(h[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(h[16:], 16)
	binary.LittleEndian.PutUint16(h[20:], 3) // float
	binary.LittleEndian.PutUint16(h[22:], 2) // stereo
	binary.LittleEndian.PutUint32(h[24:], uint32(rate))
	binary.LittleEndian.PutUint32(h[28:], uint32(rate*8))
	binary.LittleEndian.PutUint16(h[32:], 8)
	binary.LittleEndian.PutUint16(h[34:], 32)
	copy(h[36:], "data")
	binary.LittleEndian.PutUint32(h[40:], dataBytes)
	return h
}

func (r *rack) recDir() string { return filepath.Join(r.dir, "recordings") }

// recordStart: a take begins. It ends by itself after an hour.
func (r *rack) recordStart() (string, error) {
	rec := &r.rec
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if rec.on {
		return rec.path, nil
	}
	if !audioRunning() {
		return "", fmt.Errorf("the rack is not playing")
	}
	_, _, rate, _, _ := audioNow()
	if rate <= 0 {
		rate = 44100
	}
	if err := os.MkdirAll(r.recDir(), 0o755); err != nil {
		return "", err
	}
	name := time.Now().Format("2006-01-02 15.04.05") + ".wav"
	path := filepath.Join(r.recDir(), name)
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	if _, err := f.Write(wavHeader(rate, 0)); err != nil {
		f.Close()
		return "", err
	}
	rec.on, rec.path, rec.f, rec.frames, rec.rate = true, path, f, 0, rate
	rec.started, rec.stop, rec.peak = time.Now(), make(chan struct{}), 0
	r.rt.record(true)
	go r.recDrain(rec.stop)
	log.Printf("rack: recording to %s", name)
	return path, nil
}

// recDrain: what the blocks played, into the file, four times a second.
func (r *rack) recDrain(stop chan struct{}) {
	buf := make([]float32, 8192*2)
	raw := make([]byte, len(buf)*4)
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-stop:
			r.recFlush(buf, raw)
			return
		case <-t.C:
			r.recFlush(buf, raw)
			r.rec.mu.Lock()
			long := r.rec.on && time.Since(r.rec.started) > time.Hour
			r.rec.mu.Unlock()
			if long {
				r.recordStop() //nolint:errcheck
				return
			}
		}
	}
}

func (r *rack) recFlush(buf []float32, raw []byte) {
	for {
		n := r.rt.takeAudio(buf)
		if n <= 0 {
			return
		}
		r.rec.mu.Lock()
		if !r.rec.on || r.rec.f == nil {
			r.rec.mu.Unlock()
			return
		}
		for i := 0; i < n*2; i++ {
			if a := math.Abs(float64(buf[i])); a > r.rec.peak {
				r.rec.peak = a
			}
			binary.LittleEndian.PutUint32(raw[i*4:], math.Float32bits(buf[i]))
		}
		if _, err := r.rec.f.Write(raw[:n*2*4]); err == nil {
			r.rec.frames += uint64(n)
		}
		r.rec.mu.Unlock()
		if n < len(buf)/2 {
			return
		}
	}
}

// recordStop: the take is closed and its header made right.
func (r *rack) recordStop() (string, uint64, error) {
	rec := &r.rec
	rec.mu.Lock()
	if !rec.on {
		rec.mu.Unlock()
		return "", 0, nil
	}
	stop := rec.stop
	rec.mu.Unlock()
	close(stop)
	r.rt.record(false)
	time.Sleep(30 * time.Millisecond) // what the last block put in the ring
	buf := make([]float32, 8192*2)
	r.recFlush(buf, make([]byte, len(buf)*4))

	rec.mu.Lock()
	defer rec.mu.Unlock()
	rec.on = false
	path, frames := rec.path, rec.frames
	if rec.f != nil {
		if _, err := rec.f.Seek(0, 0); err == nil {
			rec.f.Write(wavHeader(rec.rate, uint32(frames*8))) //nolint:errcheck
		}
		rec.f.Close()
		rec.f = nil
	}
	log.Printf("rack: recorded %.1f s to %s (peak %.2f)", float64(frames)/float64(rec.rate), filepath.Base(path), rec.peak)
	return path, frames, nil
}

type recView struct {
	On      bool    `json:"on"`
	Seconds float64 `json:"seconds"`
	Name    string  `json:"name,omitempty"`
	Peak    float64 `json:"peak"`
	Lost    uint64  `json:"lost,omitempty"`
}

func (r *rack) recView() recView {
	r.rec.mu.Lock()
	defer r.rec.mu.Unlock()
	v := recView{On: r.rec.on, Peak: r.rec.peak, Lost: r.rt.recLost()}
	if r.rec.rate > 0 {
		v.Seconds = float64(r.rec.frames) / float64(r.rec.rate)
	}
	if r.rec.path != "" {
		v.Name = filepath.Base(r.rec.path)
	}
	return v
}

// takes: what has been recorded, newest first.
func (r *rack) takes() []map[string]any {
	ents, err := os.ReadDir(r.recDir())
	if err != nil {
		return nil
	}
	var out []map[string]any
	for _, e := range ents {
		if e.IsDir() || filepath.Ext(e.Name()) != ".wav" {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, map[string]any{"name": e.Name(), "bytes": fi.Size(),
			"seconds": float64(fi.Size()-44) / 8 / 44100, "at": fi.ModTime().Format(time.RFC3339)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["at"].(string) > out[j]["at"].(string) })
	return out
}
