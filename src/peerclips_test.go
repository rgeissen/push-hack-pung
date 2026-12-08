package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// gzClip: a recording as it travels: gzip of 16-bit stereo samples
func gzClip(t *testing.T, frames int) []byte {
	t.Helper()
	pcm := make([]byte, frames*4)
	for i := range pcm {
		pcm[i] = byte(i * 7)
	}
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	zw.Write(pcm) //nolint:errcheck
	zw.Close()
	return b.Bytes()
}

// A Pung that cannot record a preset (a Move: Schwung plays the instruments) hears the player's own preset by the
// recording another of their Pungs made: asked over the peer port by the preset file's checksum - the same file
// on both, as the first tier copied it - kept, and played as one of its own. Where no other Pung has it nor can
// make it, it says so; and it asks no more often than twice a minute.
func TestAPlayersOwnPresetIsHeardByTheRecordingAnotherOfTheirPungsMade(t *testing.T) {
	if onMove {
		t.Skip("the player's own presets travel as files on a Push or a computer (peerown_test.go)")
	}
	peerWorld(t)
	setFor(t, &recordsHere, func(bool) bool { return false }) // (neither records: the Push has its recording already)
	setFor(t, &peerClipEvery, 300*time.Millisecond)
	push, move := newDep(t, "Push", true), newDep(t, "Move", true)
	register(t, []*dep{push, move})
	eventually(t, "in step", func() bool { return state(push, move) == "in step" && state(move, push) == "in step" })

	rel := "presets/braids/My Own Pad.json"
	ownFile(t, push, rel, `{"name":"My Own Pad","module":"braids","state":{"timbre":0.4}}`, time.Minute)
	eventually(t, "the preset reached the other Pung", func() bool { return strings.Contains(readOwn(move, rel), `"timbre":0.4`) })
	_, path, err := move.h.sounds.store.find("braids", "My Own Pad")
	if err != nil {
		t.Fatal(err)
	}
	id, err := move.h.clipSum(path)
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	move.h.clipRoutes(mux)
	want := func() map[string]any {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"items": []map[string]string{{"module": "braids", "name": "My Own Pad"}}})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/clips/want", bytes.NewReader(body)))
		var out struct {
			Clips []map[string]any `json:"clips"`
		}
		json.Unmarshal(rec.Body.Bytes(), &out) //nolint:errcheck
		if len(out.Clips) != 1 {
			t.Fatalf("clips/want answered %s", rec.Body.String())
		}
		return out.Clips[0]
	}

	// no Pung of the player's has a recording, and none can make one: said so
	c := want()
	eventually(t, "the asking is over", func() bool { c = want(); return c["state"] != "making" })
	if c["state"] != "none" || !strings.Contains(c["why"].(string), "other Pungs") {
		t.Fatalf("with no recording anywhere the page is told %v", c)
	}

	// the Push has recorded it (by the same file's checksum): the other Pung gets it, keeps it, plays it
	if err := os.MkdirAll(push.h.clipsDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(push.h.clipPath(id), gzClip(t, 44100*2), 0o644); err != nil {
		t.Fatal(err)
	}
	time.Sleep(400 * time.Millisecond) // (twice a minute in life; a moment here)
	eventually(t, "the recording came over", func() bool { c = want(); return c["state"] == "kept" })
	if c["id"] != id || c["wave"] == "" || c["url"] != nil {
		t.Fatalf("the recording from the other Pung: %v (want its own id, its waveform, played from here)", c)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/clips/"+id+".wav", nil))
	if rec.Code != 200 || !bytes.HasPrefix(rec.Body.Bytes(), []byte("RIFF")) || rec.Body.Len() < 44100*2*4 {
		t.Fatalf("the kept recording does not play from here: %d, %d bytes", rec.Code, rec.Body.Len())
	}
}

// What the peer port answers about a recording: the recording where it is kept, a refusal where it is not and
// this Pung cannot make it, and nothing for a checksum that is not one.
func TestThePeerPortAnswersARecordingByItsChecksum(t *testing.T) {
	peerWorld(t)
	d := newDep(t, "Push", true)
	gz := gzClip(t, 1000)
	id := strings.Repeat("ab", 32)
	os.MkdirAll(d.h.clipsDir(), 0o755)        //nolint:errcheck
	os.WriteFile(d.h.clipPath(id), gz, 0o644) //nolint:errcheck
	ask := func(q string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		d.h.answerPeerClip(rec, httptest.NewRequest("GET", "/peer/v1/clip?"+q, nil), "peer")
		return rec
	}
	if r := ask("id=" + id); r.Code != 200 || !bytes.Equal(r.Body.Bytes(), gz) {
		t.Fatalf("a kept recording: %d", r.Code)
	}
	if r := ask("id=" + strings.Repeat("cd", 32) + "&module=braids&name=Nothing"); r.Code != 404 {
		t.Fatalf("a recording neither kept nor makeable: %d", r.Code)
	}
	if r := ask("id=../../etc"); r.Code != 400 {
		t.Fatalf("a checksum that is not one: %d", r.Code)
	}
	if !clipIsWhole(gz) || clipIsWhole([]byte("not a recording")) || clipIsWhole(gz[:len(gz)/2]) {
		t.Fatal("a recording that does not read to its end was taken for one")
	}
}
