package main

// soundtags_test.go: a sound's tags in the player's own library, with the
// player in the loop (soundtags.go).

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func tagKinds(rows []soundTagRow) string {
	var s []string
	for _, r := range rows {
		s = append(s, r.Tag+"="+r.Kind)
	}
	return strings.Join(s, ",")
}

// Pung suggests from the name; the player confirms, removes and adds; what
// they say is in the preset's own file, and a suggestion they removed is
// never suggested again - not after a save over the preset, not after a rename.
func TestTagsAreSuggestedAndThePlayerDecides(t *testing.T) {
	lib := &soundLib{store: &soundStore{root: t.TempDir()}}
	if _, err := lib.store.SaveAs("vivace", "Dark Stab Pad", `{"cutoff":1}`, &pungMeta{Created: "2026-12-06T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.store.SaveAs("vivace", "Acid Meltdown", `{"cutoff":2}`, nil); err != nil {
		t.Fatal(err)
	}
	ix := lib.store.Index("vivace")
	rows := lib.userTags("vivace", "Dark Stab Pad", ix)
	if got := tagKinds(rows); got != "Character|Dark=name,Character|Stab=name,Sounds|Pad=name" {
		t.Fatalf("suggested from the name: %s", got)
	}
	if rows[0].Why == "" {
		t.Fatal("a suggestion says nothing of where it came from")
	}
	// (until 2026-12-28 a name that says nothing got nothing; the owner: "No presets without tags allowed": it is a sound of its instrument, and nothing is guessed beyond that)
	if got := tagKinds(lib.userTags("vivace", "Acid Meltdown", ix)); got != "Devices|Synthesizer|Wavetable=instrument" {
		t.Fatalf("a name that says nothing carries its instrument's tags and no guess: %q", got)
	}

	// the player confirms Pad, removes Stab, adds Evolving
	rows, err := lib.tagSound("vivace", soundRef{Source: "user", Name: "Dark Stab Pad"},
		tagEdit{Confirm: []string{"Sounds|Pad"}, Remove: []string{"Character|Stab"}, Add: []string{"Character|Evolving"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := tagKinds(rows); got != "Character|Evolving=you,Sounds|Pad=you,Character|Dark=name" {
		t.Fatalf("after the player's word: %s", got)
	}
	_, meta, _ := lib.store.Read("vivace", "Dark Stab Pad")
	if meta == nil || strings.Join(meta.Tags, ",") != "Character|Evolving,Sounds|Pad" || strings.Join(meta.NotTags, ",") != "Character|Stab" || meta.Created == "" {
		t.Fatalf("what the file says: %+v", meta)
	}
	if s, _, _ := lib.store.Read("vivace", "Dark Stab Pad"); s != `{"cutoff":1}` {
		t.Fatalf("the sound itself changed: %q", s)
	}

	// a save over the preset (the Push's SAVE) keeps it all
	_, meta, _ = lib.store.Read("vivace", "Dark Stab Pad")
	if err := lib.store.Save("vivace", "Dark Stab Pad", `{"cutoff":3}`, meta); err != nil {
		t.Fatal(err)
	}
	// and a rename: "Stab" is in the name no more, Pad and Evolving stay the player's
	to, err := lib.store.Rename("vivace", "Dark Stab Pad", "Stab Pad")
	if err != nil {
		t.Fatal(err)
	}
	if got := tagKinds(lib.userTags("vivace", to, ix)); got != "Character|Evolving=you,Sounds|Pad=you" {
		t.Fatalf("after a save and a rename, a removed suggestion came back or the player's went: %s", got)
	}

	// a tag outside Live's vocabulary, or one it does not have, is refused
	if _, err := lib.tagSound("vivace", soundRef{Source: "user", Name: to}, tagEdit{Add: []string{"Sounds|Kazoo"}}); err == nil {
		t.Fatal("a tag Live does not know was taken")
	}
	if _, err := lib.tagSound("vivace", soundRef{Source: "user", Name: to}, tagEdit{Confirm: []string{"Character|Bright"}}); err == nil {
		t.Fatal("a tag the sound did not have was confirmed")
	}
	// the player takes their own tag off: gone, and not suggested back
	rows, _ = lib.tagSound("vivace", soundRef{Source: "user", Name: to}, tagEdit{Remove: []string{"Sounds|Pad"}})
	if got := tagKinds(rows); got != "Character|Evolving=you" {
		t.Fatalf("a tag the player took off came back as a suggestion: %s", got)
	}
}

// A preset from the network says what its maker tagged it, apart from the
// player's word; a maker's tag beats a suggestion for the same question.
func TestAMakersTagsStayTheMakers(t *testing.T) {
	rows := soundTags("Night Lead", "vivace", nil, []string{"Sounds|Pad", "Not|A tag"}, nil)
	if got := tagKinds(rows); got != "Sounds|Pad=maker" {
		t.Fatalf("the maker's word against the name's: %s", got)
	}
	// confirmed, it is the player's
	y, n, err := tagEdit{Confirm: []string{"Sounds|Pad"}}.apply(rows, nil, nil)
	if err != nil || strings.Join(y, ",") != "Sounds|Pad" || len(n) != 0 {
		t.Fatalf("confirming the maker's tag: %v %v %v", y, n, err)
	}
	if got := tagKinds(soundTags("Night Lead", "vivace", y, []string{"Sounds|Pad"}, n)); got != "Sounds|Pad=you" {
		t.Fatalf("the maker's tag, confirmed: %s", got)
	}
}

// A factory sound is no file of the player's: its tags are in the index.
func TestFactoryTagsAreKeptInTheIndex(t *testing.T) {
	lib := &soundLib{store: &soundStore{root: t.TempDir()}}
	os.MkdirAll(filepath.Join(lib.store.root, "dexed"), 0o755)
	lib.store.Update("dexed", func(ix *soundIndex) { ix.learnName("A", 4, "E.PIANO 1") }) //nolint:errcheck
	ix := lib.store.Index("dexed")
	if got := tagKinds(lib.factoryTags("dexed", "A", 4, "E.PIANO 1", ix)); !strings.Contains(got, "Sounds|Piano & Keys") {
		t.Fatalf("a factory sound's name is read too: %s", got)
	}
	rows, err := lib.tagSound("dexed", soundRef{Source: "factory", Bank: "A", Index: 4}, tagEdit{Add: []string{"Character|Bright"}})
	if err != nil || !strings.Contains(tagKinds(rows), "Character|Bright=you") {
		t.Fatalf("a factory sound tagged: %v %v", rows, err)
	}
	if got := lib.store.Index("dexed").Tags[factoryTagKey("A", 4)]; strings.Join(got, ",") != "Character|Bright" {
		t.Fatalf("the index keeps %v", got)
	}
}

// The calls a page uses: Live's tags by group, a sound's tags, the player's word.
func TestTheTagCalls(t *testing.T) {
	lib := &soundLib{store: &soundStore{root: t.TempDir()}}
	lib.store.SaveAs("vivace", "Glass Keys", `{}`, nil) //nolint:errcheck
	mux := http.NewServeMux()
	lib.tagRoutes(mux)
	call := func(method, url, body string) map[string]any {
		t.Helper()
		var rd *strings.Reader
		if body != "" {
			rd = strings.NewReader(body)
		} else {
			rd = strings.NewReader("")
		}
		req := httptest.NewRequest(method, url, rd)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		var out map[string]any
		json.Unmarshal(w.Body.Bytes(), &out) //nolint:errcheck
		out["status"] = float64(w.Code)
		return out
	}
	if g := call("GET", "/api/library/tags", ""); g["status"] != float64(200) || len(g["groups"].([]any)) != len(tagGroupsLive) {
		t.Fatalf("the vocabulary: %v", g)
	}
	got := call("GET", "/api/library/vivace/tags?source=user&name=Glass+Keys", "")
	if b, _ := json.Marshal(got["tagged"]); !strings.Contains(string(b), `"kind":"name"`) {
		t.Fatalf("a sound's tags: %s", b)
	}
	got = call("POST", "/api/library/vivace/tags", `{"source":"user","name":"Glass Keys","confirm":["Sounds|Piano & Keys"]}`)
	if b, _ := json.Marshal(got["tagged"]); got["status"] != float64(200) || !strings.Contains(string(b), `"kind":"you"`) {
		t.Fatalf("confirmed: %v %s", got["status"], b)
	}
	if got = call("POST", "/api/library/vivace/tags", `{"source":"user","name":"Glass Keys"}`); got["status"] != float64(400) {
		t.Fatalf("an edit that says nothing: %v", got)
	}
}

// A tag the player confirms on one Pung is theirs on their other Pungs: it is
// in the preset's file, and the file travels (peersync.go, own folders).
func TestATagConfirmedOnOnePungIsOnTheOther(t *testing.T) {
	peerWorld(t)
	a, b := newDep(t, "Push", true), newDep(t, "Mac", true)
	register(t, []*dep{a, b})
	eventually(t, "in step", func() bool { return state(a, b) == "in step" && state(b, a) == "in step" })
	if _, err := a.h.sounds.store.SaveAs("braids", "Dust Pad", `{"timbre":0.5}`, nil); err != nil {
		t.Fatal(err)
	}
	a.h.peersKick()
	eventually(t, "the preset reached the Mac", func() bool {
		l, _ := b.h.sounds.store.List("braids")
		return len(l) == 1
	})
	time.Sleep(50 * time.Millisecond)
	if _, err := a.h.sounds.tagSound("braids", soundRef{Source: "user", Name: "Dust Pad"}, tagEdit{Confirm: []string{"Sounds|Pad"}, Add: []string{"Character|Dark"}}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the player's tags reached the Mac", func() bool {
		return tagKinds(b.h.sounds.userTags("braids", "Dust Pad", b.h.sounds.store.Index("braids"))) == "Character|Dark=you,Sounds|Pad=you"
	})
}
