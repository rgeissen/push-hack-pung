package main

// clips.go: a few seconds of a preset, played through its instrument, so that
// a player hears it before taking it (the owner, 2026-12-07: "We need a play
// button to hear the sounds"; he chose: on a deployment's own page through the
// device in the Set, on pung.live a clip that the sharer's Pung makes).
//
// A clip is made by the Pung that offers the preset, in a child process of its
// own (as a sound list is walked: scout.go), so that an instrument that crashes
// or hangs takes nothing with it: a hidden chain instance, the instrument, the
// preset's state, a short phrase chosen by its tag, rendered as fast as the
// machine goes, at the lowest priority there is. What comes out is plain
// samples (16-bit, stereo, 44.1 kHz), levelled, and nothing else: the index
// makes the audio a browser plays from them (netclips.go, the index's clip.go),
// so no file a stranger made is ever parsed there.
//
// The phrase is the same everywhere a preset is played for a listener: here,
// and on a deployment's page through a device in Live (POST
// /api/devices/{n}/phrase). One phrase per kind of sound, by the tag its maker
// gave it; a sound with no tag gets a chord and a note.

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	clipRate    = 44100
	clipBlock   = 128
	clipSeconds = 6.0
	clipFade    = 0.35 // the last seconds fade out
	clipPreroll = 1.0  // rendered and thrown away while the sound settles in
	clipTimeout = 90 * time.Second
	clipSilent  = 1e-4 // a peak below this is no sound at all
)

// phraseNote: one note of a phrase, in seconds from its start
type phraseNote struct {
	Note int     `json:"note"`
	At   float64 `json:"at"`
	Len  float64 `json:"len"`
	Vel  int     `json:"vel"`
}

// clipPhrase: what is played for a sound with these tags (Live's words, as a
// preset carries them: sndtags.go). The first tag that says what kind of sound
// it is decides.
func clipPhrase(tags []string) []phraseNote {
	kind := ""
	for _, t := range tags {
		l := strings.ToLower(t)
		switch {
		case strings.HasPrefix(l, "drums|"), strings.Contains(l, "sound fx"), strings.Contains(l, "impact"):
			kind = "hits"
		case strings.HasPrefix(l, "sounds|strings"), strings.Contains(l, "woodwind"), strings.Contains(l, "|voice"), strings.Contains(l, "atmosphere"):
			kind = "pad"
		case strings.Contains(l, "bass"):
			kind = "bass"
		case strings.Contains(l, "lead"):
			kind = "lead"
		case strings.Contains(l, "pad"), strings.Contains(l, "strings"), strings.Contains(l, "brass"),
			strings.Contains(l, "winds"), strings.Contains(l, "voices"), strings.Contains(l, "texture"):
			kind = "pad"
		case strings.Contains(l, "piano"), strings.Contains(l, "keys"), strings.Contains(l, "mallet"),
			strings.Contains(l, "pluck"), strings.Contains(l, "guitar"):
			kind = "keys"
		case strings.Contains(l, "percussive"), strings.Contains(l, "drum"), strings.Contains(l, "effects"):
			kind = "hits"
		case strings.Contains(l, "rhythmic"):
			kind = "hold"
		}
		if kind != "" {
			break
		}
	}
	chord := func(at, length float64, notes ...int) []phraseNote {
		out := make([]phraseNote, 0, len(notes))
		for _, n := range notes {
			out = append(out, phraseNote{Note: n, At: at, Len: length, Vel: 100})
		}
		return out
	}
	line := func(at, step, length float64, notes ...int) []phraseNote {
		out := make([]phraseNote, 0, len(notes))
		for i, n := range notes {
			out = append(out, phraseNote{Note: n, At: at + float64(i)*step, Len: length, Vel: 100})
		}
		return out
	}
	switch kind {
	case "bass": // a riff low down, the last note held
		p := line(0, 0.4, 0.3, 36, 36, 43, 36, 39, 41)
		return append(p, phraseNote{Note: 36, At: 2.6, Len: 1.6, Vel: 100})
	case "lead": // a line, the last note held
		p := line(0, 0.35, 0.3, 60, 63, 67, 70, 67, 65)
		return append(p, phraseNote{Note: 67, At: 2.2, Len: 1.8, Vel: 100})
	case "pad": // a chord, held, and its release
		return chord(0, 3.8, 48, 55, 60, 63, 67)
	case "keys": // a chord, a second one, a few notes
		p := append(chord(0, 1.1, 48, 55, 60, 63), chord(1.3, 1.1, 46, 53, 58, 62)...)
		return append(p, line(2.7, 0.3, 0.25, 60, 63, 67, 72)...)
	case "hits": // a few hits, two pitches
		return line(0, 0.5, 0.15, 48, 48, 55, 48, 60, 48, 55, 60)
	case "hold": // a sound that moves by itself: a chord held long enough to hear it move
		return chord(0, 4.2, 48, 55, 60)
	}
	return append(chord(0, 2.2, 48, 55, 60, 63), phraseNote{Note: 60, At: 2.6, Len: 1.6, Vel: 100})
}

// renderJob: what the child plays
type renderJob struct {
	Module string   `json:"module"`
	Prefix string   `json:"prefix"` // the instrument's place in the chain: "synth"
	State  string   `json:"state"`
	Tags   []string `json:"tags,omitempty"`
}

// renderResult: what the child says beside the samples
type renderResult struct {
	Why  string  `json:"why,omitempty"`
	Peak float64 `json:"peak"`
	Gain float64 `json:"gain"`
}

// renderClip: a preset played through its instrument in a child process, as
// 16-bit stereo samples at 44.1 kHz. A sound that makes nothing is an error
// (errClipSilent): there is no clip of it, and it is not tried again soon.
func renderClip(modulesDir string, job renderJob) ([]byte, error) {
	exe, err := scoutExe()
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "pung-clip-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	in, out := dir+"/job.json", dir+"/clip.pcm"
	raw, _ := json.Marshal(job)
	if err := os.WriteFile(in, raw, 0o600); err != nil {
		return nil, err
	}
	cmd := exec.Command(exe, "-render-job", in, "-render-out", out, "-modules", modulesDir, "-data", dir)
	cmd.SysProcAttr = groupAttr()
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var werr error
	select {
	case werr = <-done:
	case <-time.After(clipTimeout):
		killTree(cmd.Process)
		<-done
		return nil, fmt.Errorf("it did not finish in %v", clipTimeout)
	}
	killTree(cmd.Process) // whatever its instrument left running
	var res renderResult
	if raw, err := os.ReadFile(out + ".json"); err == nil && json.Unmarshal(raw, &res) == nil && res.Why != "" {
		switch res.Why {
		case errClipSilent.Error():
			return nil, errClipSilent
		case errClipDropouts.Error():
			return nil, errClipDropouts
		}
		return nil, errors.New(res.Why)
	}
	if werr != nil {
		return nil, fmt.Errorf("%v: %s", werr, lastLine(buf.Bytes()))
	}
	pcm, err := os.ReadFile(out)
	if err != nil || len(pcm) == 0 || len(pcm)%4 != 0 {
		return nil, fmt.Errorf("it wrote no clip: %s", lastLine(buf.Bytes()))
	}
	return pcm, nil
}

var (
	errClipSilent   = errors.New("the sound makes nothing when it is played")
	errClipDropouts = errors.New("the instrument could not keep up: the clip has gaps")
)

// underrunsOf: how often an instrument says its own engine fell behind the
// host (debug_info: "underruns=3 ..." as Pung's native instruments answer it,
// or a JSON object with "underruns"). An instrument that renders on a thread of
// its own into a ring (Vivace) leaves a gap in the sound each time; one that
// renders in the host's call cannot fall behind and says nothing. The sound
// itself is no witness: a gated bass has gaps by design (two of Lucy Blake's
// 468 presets were refused for good by a rule that looked for gaps,
// 2026-12-07).
func underrunsOf(debug string) (int, bool) {
	m := underrunsRe.FindStringSubmatch(debug)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil
}

var underrunsRe = regexp.MustCompile(`"?underruns"?\s*[=:]\s*(\d+)`)

// renderMain is the child: load the instrument in a hidden chain instance,
// give it the preset, play the phrase, write the samples. A crash is the
// crash; everything else is said in <out>.json.
func renderMain(jobPath, out string) {
	lowerSelf()
	say := func(res renderResult) {
		raw, _ := json.Marshal(res)
		os.WriteFile(out+".json", raw, 0o600) //nolint:errcheck
	}
	var job renderJob
	raw, err := os.ReadFile(jobPath)
	if err != nil || json.Unmarshal(raw, &job) != nil || job.Module == "" || job.State == "" {
		say(renderResult{Why: "bad job"})
		return
	}
	if job.Prefix == "" {
		job.Prefix = "synth"
	}
	const slot = maxSlots - 1
	if err := cSlotCreate(slot); err != nil {
		say(renderResult{Why: err.Error()})
		return
	}
	key := func(k string) string { return job.Prefix + ":" + k }
	cSet(slot, key("module"), job.Module)
	waitModuleReady(func(k string) (string, bool) { return cGet(slot, key(k)) })
	cSet(slot, key("state"), job.State)
	clipSettle(slot, func(k string) (string, bool) { return cGet(slot, key(k)) })
	left, right, fellBehind := clipRender(slot, job)
	cSet(slot, key("module"), "") // unload: its own processes end with it
	pcm, res := clipLevel(left, right)
	if res.Why == "" && fellBehind > 0 {
		pcm, res.Why = nil, errClipDropouts.Error()
	}
	if res.Why == "" {
		if err := os.WriteFile(out, pcm, 0o600); err != nil {
			res.Why = err.Error()
		}
	}
	say(res)
	fmt.Printf("clip: peak %.4f, gain %.2f %s\n", res.Peak, res.Gain, res.Why)
	os.Exit(0)
}

// clipSettle: a sound that loads in its own time (Vivace reads its wavetables
// and samples on a thread of its own, is_loading meanwhile) is waited for,
// with blocks rendered all the while, as a host would: a module may need them
// to finish. Up to 15 s; a module that does not say is not waited on.
func clipSettle(slot int, get func(string) (string, bool)) {
	out := make([]float32, clipBlock*2)
	in := make([]float32, clipBlock*2)
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if v, ok := get("is_loading"); !ok || strings.TrimSpace(v) != "1" {
			return
		}
		for i := 0; i < 32; i++ {
			cRender(slot, out, in)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// clipRender: the preroll, thrown away, then the phrase, block by block,
// each note sent before the block it falls in. In real time, as a host asks:
// an instrument that renders on a thread of its own into a ring (Vivace, the
// emulators) has nothing ready for a host that asks faster, and the clip would
// have holes where the notes are.
func clipRender(slot int, job renderJob) (left, right []float32, fellBehind int) {
	prefix := job.Prefix
	if prefix == "" {
		prefix = "synth"
	}
	underruns := func() (int, bool) {
		v, ok := cGet(slot, prefix+":debug_info")
		if !ok {
			return 0, false
		}
		return underrunsOf(v)
	}
	out := make([]float32, clipBlock*2)
	in := make([]float32, clipBlock*2)
	start, done := time.Now(), 0
	pace := func() {
		done += clipBlock
		if ahead := time.Duration(done)*time.Second/clipRate - time.Since(start); ahead > 0 {
			time.Sleep(ahead)
		}
	}
	for i := 0; i < int(clipPreroll*clipRate)/clipBlock; i++ {
		cRender(slot, out, in)
		pace()
	}
	before, said := underruns() // (after the preroll: what the sound's loading cost is not the clip's)
	type ev struct {
		frame int
		msg   []byte
	}
	var evs []ev
	for _, n := range clipPhrase(job.Tags) {
		on := int(n.At * clipRate)
		off := int((n.At + n.Len) * clipRate)
		evs = append(evs, ev{on, []byte{0x90, byte(n.Note & 0x7f), byte(max(1, min(127, n.Vel)))}},
			ev{off, []byte{0x80, byte(n.Note & 0x7f), 0}})
	}
	total := int(clipSeconds * clipRate)
	left = make([]float32, 0, total)
	right = make([]float32, 0, total)
	for frame := 0; frame < total; frame += clipBlock {
		for _, e := range evs {
			if e.frame >= frame && e.frame < frame+clipBlock {
				cMidi(slot, e.msg, 0)
			}
		}
		for i := range in {
			in[i] = 0
		}
		cRender(slot, out, in)
		pace()
		for i := 0; i < clipBlock; i++ {
			left = append(left, out[2*i])
			right = append(right, out[2*i+1])
		}
	}
	// whatever is still held lets go (a module with no note off of its own)
	if after, ok := underruns(); said && ok && after > before {
		fellBehind = after - before
	}
	for n := 0; n < 128; n++ {
		cMidi(slot, []byte{0x80, byte(n), 0}, 0)
	}
	return left, right, fellBehind
}

// clipLevel: the samples as the clip keeps them. Levelled so that every clip
// plays about as loud (the peak to -1 dB, never raised more than 24 dB: a
// quiet sound stays quieter), silence at the end left out, the end faded,
// 16-bit little-endian.
func clipLevel(left, right []float32) ([]byte, renderResult) {
	peak := 0.0
	for i := range left {
		peak = math.Max(peak, math.Max(math.Abs(float64(left[i])), math.Abs(float64(right[i]))))
	}
	if peak < clipSilent || math.IsNaN(peak) || math.IsInf(peak, 0) {
		return nil, renderResult{Why: errClipSilent.Error(), Peak: peak}
	}
	// what is silent at the end is left out: a clip ends a moment after its
	// last sound (60 dB under its peak), and lasts 1.5 s at least
	end := len(left)
	for end > 0 && math.Abs(float64(left[end-1])) < peak/1000 && math.Abs(float64(right[end-1])) < peak/1000 {
		end--
	}
	end = max(min(len(left), int(1.5*clipRate)), min(len(left), end+clipRate/4))
	left, right = left[:end], right[:end]
	gain := math.Min(math.Pow(10, -1.0/20)/peak, math.Pow(10, 24.0/20))
	fade := int(clipFade * clipRate)
	pcm := make([]byte, len(left)*4)
	s16 := func(v float64) uint16 {
		return uint16(int16(math.Round(math.Max(-1, math.Min(1, v)) * 32767)))
	}
	for i := range left {
		g := gain
		if k := len(left) - i; k < fade {
			g *= float64(k) / float64(fade)
		}
		binary.LittleEndian.PutUint16(pcm[4*i:], s16(float64(left[i])*g))
		binary.LittleEndian.PutUint16(pcm[4*i+2:], s16(float64(right[i])*g))
	}
	return pcm, renderResult{Peak: peak, Gain: gain}
}

// playPhrase: the phrase into a device as if Live played it, in time
func playPhrase(s *Slot, ph []phraseNote) {
	type ev struct {
		at       time.Duration
		note, by int
	}
	evs := make([]ev, 0, len(ph)*2)
	for _, n := range ph {
		evs = append(evs, ev{time.Duration(n.At * float64(time.Second)), n.Note, max(1, min(127, n.Vel))},
			ev{time.Duration((n.At + n.Len) * float64(time.Second)), n.Note, 0})
	}
	sort.SliceStable(evs, func(i, j int) bool { return evs[i].at < evs[j].at })
	start := time.Now()
	for _, e := range evs {
		if wait := e.at - time.Since(start); wait > 0 {
			time.Sleep(wait)
		}
		s.Note(e.note, e.by)
	}
}

// clipWave: a clip as a page draws it before anybody presses it: waveN
// loudnesses over its length, each the loudest moment of its stretch against
// the clip's loudest, as one character 0-9a-z (16-bit stereo samples in). The
// index works out the same string for the clips it is sent (the site's
// index/clip.go, clipWave): keep the two alike.
const waveN = 120

func clipWave(pcm []byte) string {
	frames := len(pcm) / 4
	if frames == 0 {
		return ""
	}
	peaks := make([]int, waveN)
	top := 1
	for i := 0; i < waveN; i++ {
		from, to := i*frames/waveN, (i+1)*frames/waveN
		if to <= from {
			to = from + 1
		}
		m := 0
		for f := from; f < to && f < frames; f++ {
			l := int(int16(binary.LittleEndian.Uint16(pcm[4*f:])))
			r := int(int16(binary.LittleEndian.Uint16(pcm[4*f+2:])))
			if l < 0 {
				l = -l
			}
			if r < 0 {
				r = -r
			}
			if v := (l + r) / 2; v > m {
				m = v
			}
		}
		if peaks[i] = m; m > top {
			top = m
		}
	}
	const digits = "0123456789abcdefghijklmnopqrstuvwxyz"
	out := make([]byte, waveN)
	for i, m := range peaks {
		out[i] = digits[int(math.Pow(float64(m)/float64(top), 0.8)*35+0.5)]
	}
	return string(out)
}
