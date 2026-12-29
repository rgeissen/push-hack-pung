package main

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// A clip is levelled to -1 dB, ends a moment after its last sound, and fades:
// every preset plays about as loud on a page, and no clip carries seconds of
// nothing (the owner, 2026-12-07: "We need a play button to hear the sounds").
func TestAClipIsLevelledAndEndsSoonAfterItsSound(t *testing.T) {
	n := int(clipSeconds * clipRate)
	left, right := make([]float32, n), make([]float32, n)
	for i := 0; i < 2*clipRate; i++ { // two seconds of a quiet tone, then nothing
		v := float32(0.1 * math.Sin(2*math.Pi*220*float64(i)/clipRate))
		left[i], right[i] = v, v
	}
	pcm, res := clipLevel(left, right)
	if res.Why != "" {
		t.Fatalf("no clip: %s", res.Why)
	}
	frames := len(pcm) / 4
	if want := 2*clipRate + clipRate/4; frames != want {
		t.Fatalf("the clip is %d frames, want %d (its sound and a quarter of a second)", frames, want)
	}
	peak := 0
	for i := 0; i < frames; i++ {
		v := int(int16(binary.LittleEndian.Uint16(pcm[4*i:])))
		peak = max(peak, v, -v)
	}
	if db := 20 * math.Log10(float64(peak)/32767); db < -1.2 || db > -0.8 {
		t.Fatalf("its peak is %.2f dB, want -1", db)
	}
	if last := int16(binary.LittleEndian.Uint16(pcm[len(pcm)-4:])); last != 0 {
		t.Fatalf("its last sample is %d: the end is not faded", last)
	}
	// a quiet sound is not raised past 24 dB
	for i := range left {
		left[i], right[i] = left[i]/1000, right[i]/1000
	}
	if _, res := clipLevel(left, right); res.Gain > math.Pow(10, 24.0/20)+1e-9 {
		t.Fatalf("a quiet sound was raised %.1f dB", 20*math.Log10(res.Gain))
	}
}

func TestASilentSoundMakesNoClip(t *testing.T) {
	n := clipRate
	if _, res := clipLevel(make([]float32, n), make([]float32, n)); res.Why != errClipSilent.Error() {
		t.Fatalf("silence made a clip: %+v", res)
	}
}

// Every kind of sound gets a phrase that is over, release and all, before the
// clip ends; a sound with no tag gets one too.
func TestEveryKindOfSoundIsPlayedInsideItsClip(t *testing.T) {
	for _, tags := range [][]string{nil, {"Sounds|Bass"}, {"Sounds|Lead"}, {"Sounds|Pad"}, {"Sounds|Piano & Keys"},
		{"Character|Percussive"}, {"Character|Rhythmic"}, {"Character|Dark", "Sounds|Bass"}} {
		ph := clipPhrase(tags)
		if len(ph) == 0 {
			t.Fatalf("%v: no phrase", tags)
		}
		for _, n := range ph {
			if n.At < 0 || n.Len <= 0 || n.At+n.Len > clipSeconds-1.5 || n.Note < 0 || n.Note > 127 {
				t.Fatalf("%v: %+v is not inside the clip with room for its release", tags, n)
			}
		}
	}
	if b, l := clipPhrase([]string{"Sounds|Bass"}), clipPhrase([]string{"Sounds|Lead"}); b[0].Note >= l[0].Note {
		t.Fatalf("a bass is played no lower than a lead (%d, %d)", b[0].Note, l[0].Note)
	}
}

// The index asks for the clips of a member's presets it has none of; the
// member makes each once, keeps it, and sends it as plain samples under the
// preset's own id. A preset of an instrument that is not installed here is
// not made, and nothing is made twice.
func TestTheIndexGetsTheClipsItAsksFor(t *testing.T) {
	netWorld(t)
	var mu sync.Mutex
	got := map[string][]byte{}
	want := []string{}
	idx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var call struct {
			Body json.RawMessage `json:"body"`
		}
		json.Unmarshal(raw, &call) //nolint:errcheck
		switch r.URL.Path {
		case "/v1/index/announce":
			mu.Lock()
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"ok": true, "want_clips": want}) //nolint:errcheck
			mu.Unlock()
		case "/v1/index/clip":
			var c struct {
				ID       string `json:"id"`
				Rate     int    `json:"rate"`
				Channels int    `json:"channels"`
				PCM      string `json:"pcm"`
			}
			json.Unmarshal(call.Body, &c) //nolint:errcheck
			gz, _ := base64.StdEncoding.DecodeString(c.PCM)
			pcm, err := clipSamples(gz)
			if err != nil || c.Rate != clipRate || c.Channels != 2 {
				http.Error(w, "bad clip", 400)
				return
			}
			mu.Lock()
			got[c.ID] = pcm
			mu.Unlock()
			w.Write([]byte(`{"ok":true}`)) //nolint:errcheck
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(idx.Close)
	netIndexAddress = idx.URL // (set and left: a deployment's loops read it while they wind down, as network_test.go says)

	made := 0
	wasR := clipRenderer
	clipRenderer = func(modules string, job renderJob) ([]byte, error) {
		mu.Lock()
		made++
		mu.Unlock()
		if job.Module != "free" || job.Prefix != "synth" || job.State == "" {
			t.Errorf("a clip of %+v", job)
		}
		return []byte{1, 0, 2, 0, 3, 0, 4, 0}, nil
	}
	t.Cleanup(func() { clipRenderer = wasR })

	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true})
	givePreset(t, a, "free", "Warm Pad")
	givePreset(t, a, "gone", "Of Nothing Here") // its instrument is not installed here
	byName := map[string]string{}
	for _, it := range a.h.netw.library().items("preset") {
		byName[it.Name] = it.ID
	}
	if byName["Warm Pad"] == "" || byName["Of Nothing Here"] == "" {
		t.Fatalf("the presets are not offered: %v", byName)
	}
	mu.Lock()
	want = []string{byName["Warm Pad"], byName["Of Nothing Here"]}
	mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := a.h.netw.reg.announceLibrary(ctx, true); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the index has the clip it asked for", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(got[byName["Warm Pad"]]) == 8
	})
	if _, err := os.Stat(a.h.netw.clipPath(byName["Warm Pad"])); err != nil {
		t.Fatalf("the clip is not kept here: %v", err)
	}
	// asked again (an index that lost it): sent again, not made again
	mu.Lock()
	delete(got, byName["Warm Pad"])
	mu.Unlock()
	if err := a.h.netw.reg.announceLibrary(ctx, true); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the index has it again", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(got[byName["Warm Pad"]]) == 8
	})
	mu.Lock()
	defer mu.Unlock()
	if made != 1 {
		t.Fatalf("%d clips were made, want 1 (one installed instrument, made once)", made)
	}
	if _, ok := got[byName["Of Nothing Here"]]; ok {
		t.Fatalf("a clip was sent of a preset whose instrument is not here")
	}
}

// A real instrument in a real chain, played as a clip is: in real time, the
// phrase in it with no hole where a note is held. (Braids, built by make
// modules; an instrument that renders into a ring of its own, Vivace, was
// silent in its first half second before the render kept time.)
func TestAClipPlaysItsPhraseWithoutHoles(t *testing.T) {
	dir := os.Getenv("PUNG_TEST_MODULES")
	if dir == "" {
		dir, _ = filepath.Abs(filepath.Join("..", "build", "modules"))
	}
	if os.Getenv("PUNG_CLIP_CHILD") != "" {
		clipChild(t, dir)
		return
	}
	for _, f := range []string{"chain/dsp.so", "sound_generators/braids/dsp.so"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Skipf("no chain host and Braids in %s (make modules)", dir)
		}
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestAClipPlaysItsPhraseWithoutHoles$", "-test.v")
	cmd.Env = append(os.Environ(), "PUNG_CLIP_CHILD=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

func clipChild(t *testing.T, dir string) {
	if err := engineInit(filepath.Join(dir, "chain")); err != nil {
		t.Fatalf("the chain host: %v", err)
	}
	const slot = 0
	if err := cSlotCreate(slot); err != nil {
		t.Fatal(err)
	}
	cSet(slot, "synth:module", "braids")
	waitModuleReady(func(k string) (string, bool) { return cGet(slot, "synth:"+k) })
	start := time.Now()
	left, right, _ := clipRender(slot, renderJob{Module: "braids", Tags: []string{"Sounds|Pad"}})
	if took := time.Since(start); took < time.Duration((clipSeconds+clipPreroll)*0.95*float64(time.Second)) {
		t.Fatalf("the clip took %v: it was not rendered in real time", took)
	}
	pcm, res := clipLevel(left, right)
	if res.Why != "" {
		t.Fatalf("no clip: %s", res.Why)
	}
	// the pad's chord is held from 0 to 3.8 s: no block in it is silent
	for f := clipBlock; f < int(3.8*clipRate) && 4*(f+clipBlock) <= len(pcm); f += clipBlock {
		silent := true
		for i := f; i < f+clipBlock && silent; i++ {
			silent = binary.LittleEndian.Uint16(pcm[4*i:]) == 0 && binary.LittleEndian.Uint16(pcm[4*i+2:]) == 0
		}
		if silent {
			t.Fatalf("a hole at %.3f s, while the chord is held", float64(f)/clipRate)
		}
	}
}

// The index names a few hundred presets at a time: a round that sent all it was
// asked for asks again at once, so pung.live's seeder does not take half a day
// (an announcement is hours apart) to send the clips of 468 presets.
func TestARoundThatSentAllItWasAskedForAsksForMore(t *testing.T) {
	netWorld(t)
	var mu sync.Mutex
	announces, clips := 0, 0
	idx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body) //nolint:errcheck
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/v1/index/announce":
			announces++
			w.Write([]byte(`{"ok":true}`)) //nolint:errcheck
		case "/v1/index/clip":
			clips++
			w.Write([]byte(`{"ok":true}`)) //nolint:errcheck
		}
	}))
	t.Cleanup(idx.Close)
	netIndexAddress = idx.URL // (set and left: a deployment's loops read it while they wind down, as network_test.go says)

	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true})
	// clips made elsewhere and put here, as the seeder's are
	os.MkdirAll(a.h.netw.clipsDir(), 0o755) //nolint:errcheck
	for i := 0; i < clipMoreAfter; i++ {
		givePreset(t, a, "gone", fmt.Sprintf("Sound %d", i+1)) // (its instrument is not here: none could be made here)
	}
	var want []string
	for _, it := range a.h.netw.library().items("preset") {
		os.WriteFile(a.h.netw.clipPath(it.ID), []byte("a clip"), 0o644) //nolint:errcheck
		want = append(want, it.ID)
	}
	if len(want) != clipMoreAfter {
		t.Fatalf("%d sounds offered, %d given", len(want), clipMoreAfter)
	}
	mu.Lock()
	announces, clips = 0, 0
	mu.Unlock()
	a.h.netw.reg.sendClips(want)
	eventually(t, "it asks the index for more", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return clips == clipMoreAfter && announces >= 1
	})
}

// Whether a clip has gaps is the instrument's own word (its count of underruns),
// never a guess from the sound: a gated bass has gaps by design, and two of Lucy
// Blake's presets were refused for good by a rule that looked for them.
func TestGapsAreTheInstrumentsWordNotAGuess(t *testing.T) {
	for text, want := range map[string]int{
		"underruns=3 block_us=120 block_max_us=900 fill=512": 3,
		"underruns=0 block_us=120":                           0,
		`{"underruns": 12, "block_max_us": 4}`:               12,
	} {
		if n, ok := underrunsOf(text); !ok || n != want {
			t.Fatalf("%q: %d, %v", text, n, ok)
		}
	}
	if _, ok := underrunsOf("voices=4 load_ms=12"); ok {
		t.Fatal("an instrument that says nothing was read as saying something")
	}
	// a sound with gaps of its own is a clip like any other
	n := 3 * clipRate
	left := make([]float32, n)
	for i := range left {
		if (i/(4*clipBlock))%2 == 0 {
			left[i] = float32(0.3 * math.Sin(2*math.Pi*110*float64(i)/clipRate))
		}
	}
	if _, res := clipLevel(left, left); res.Why != "" {
		t.Fatalf("a gated sound: %s", res.Why)
	}
}

// A waveform is the clip's loudness over its length against its own loudest moment: 120 characters, the loudest
// "z", silence "0". The index works out the same for the clips it is sent (the site's clip_test.go has this case).
func TestAWaveformIsTheClipsLoudnessOverItsLength(t *testing.T) {
	const frames = 12000
	pcm := make([]byte, frames*4)
	for f := 0; f < frames/2; f++ { // loud in the first half, nothing after
		binary.LittleEndian.PutUint16(pcm[4*f:], 20000)
		binary.LittleEndian.PutUint16(pcm[4*f+2:], 20000)
	}
	w := clipWave(pcm)
	if len(w) != waveN || w[0] != 'z' || w[waveN/2-1] != 'z' || w[waveN/2] != '0' || w[waveN-1] != '0' {
		t.Fatalf("the waveform is %q", w)
	}
	if clipWave(nil) != "" || cleanWave(w) != w || cleanWave("zz") != "" || cleanWave(strings.Repeat("Z", waveN)) != "" {
		t.Fatal("what is no waveform was taken for one")
	}
}

// A deployment's own page asks for the presets it shows: a preset of an
// instrument that is here is made in the background and then has a waveform
// and a recording to play; an emulator's preset never has one (its sounds are
// its player's firmware, and its engine is too heavy to run on the side).
func TestThePageHearsThePlayersOwnPresets(t *testing.T) {
	netWorld(t)
	wasR, wasW := clipRenderer, clipDeskWait
	clipDeskWait = 20 * time.Millisecond
	made := make(chan string, 4)
	clipRenderer = func(modules string, job renderJob) ([]byte, error) {
		made <- job.Module
		pcm := make([]byte, clipRate*4) // one second, loud at its start
		for f := 0; f < clipRate/2; f++ {
			binary.LittleEndian.PutUint16(pcm[4*f:], 12000)
			binary.LittleEndian.PutUint16(pcm[4*f+2:], 12000)
		}
		return pcm, nil
	}
	t.Cleanup(func() { clipRenderer, clipDeskWait = wasR, wasW })

	a := newDep(t, "A", true)
	netSounds(a)
	for _, m := range []string{"free", "emu"} {
		if _, err := a.h.sounds.store.SaveAs(m, "Warm Pad", `{"cutoff":0.5}`, madeMeta(a)); err != nil {
			t.Fatal(err)
		}
	}
	mux := http.NewServeMux()
	a.h.clipRoutes(mux)
	ask := func() map[string]map[string]any {
		body := `{"items":[{"module":"free","name":"Warm Pad"},{"module":"emu","name":"Warm Pad"},{"module":"free","name":"Not There"}]}`
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/clips/want", strings.NewReader(body)))
		var out struct {
			Clips []map[string]any `json:"clips"`
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || len(out.Clips) != 3 {
			t.Fatalf("asking: %d %s", w.Code, w.Body.String())
		}
		by := map[string]map[string]any{}
		for _, c := range out.Clips {
			by[c["module"].(string)+"/"+c["name"].(string)] = c
		}
		return by
	}
	first := ask()
	if first["free/Warm Pad"]["state"] != "making" || first["emu/Warm Pad"]["state"] != "none" || first["free/Not There"]["state"] != "none" {
		t.Fatalf("the first answer: %v", first)
	}
	var got map[string]any
	eventually(t, "the preset has its clip", func() bool {
		got = ask()["free/Warm Pad"]
		return got["state"] == "kept"
	})
	wave, _ := got["wave"].(string)
	if len(wave) != waveN || wave[0] != 'z' || wave[waveN-1] != '0' || got["seconds"].(float64) != 1 {
		t.Fatalf("its look: %v", got)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/clips/"+got["id"].(string)+".wav", nil))
	if w.Code != 200 || w.Header().Get("Content-Type") != "audio/wav" || w.Body.Len() != 44+clipRate*4 || string(w.Body.Bytes()[:4]) != "RIFF" {
		t.Fatalf("its recording: %d %s %d bytes", w.Code, w.Header().Get("Content-Type"), w.Body.Len())
	}
	if len(made) != 1 || <-made != "free" {
		t.Fatalf("clips were made of more than the one preset that can have one")
	}
}

// A preset whose file names its maker is offered under the maker's name, and the index is told so (credit): a bank
// brought over for its maker is credited to them, not to whoever shares it (pung.live's seeder and Lucy Blake's banks).
func TestAPresetIsCreditedToTheMakerItsFileNames(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true})
	if _, err := a.h.sounds.store.SaveAs("free", "Bells of Joy", `{"cutoff":0.5}`, &pungMeta{Maker: "Lucy Blake", Made: a.h.madeHere()}); err != nil {
		t.Fatal(err)
	}
	givePreset(t, a, "free", "My Own")
	by := map[string]netIndexRecord{}
	for _, it := range a.h.netw.library().items("preset") {
		if it.Name == "Bells of Joy" && it.By != "Lucy Blake" || it.Name == "My Own" && it.By != "Alex" {
			t.Fatalf("%s is offered as by %q", it.Name, it.By)
		}
		by[it.Name] = recordOf(it.netLibraryItem, "acct", "Alex")
	}
	if by["Bells of Joy"].Credit != "Lucy Blake" || by["My Own"].Credit != "" {
		t.Fatalf("the index is told: %q, %q", by["Bells of Joy"].Credit, by["My Own"].Credit)
	}
}
