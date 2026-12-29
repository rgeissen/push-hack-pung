package main

// livewords_test.go: Live's words for sounds, the whole list of them (scripts/live-words.py holds the list to a Live), and
// what is done with a word that is not on it.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestLivesKindsOfSoundAreAllThere(t *testing.T) {
	t.Parallel()
	have := groupValues("Sounds")
	for _, want := range []string{"Ambience & FX", "Bass", "Brass", "Guitar & Plucked", "Lead", "Mallets", "Pad", "Piano & Keys", "Strings", "Voice", "Woodwind"} {
		if !slices.Contains(have, "Sounds|"+want) {
			t.Errorf("no Sounds|%s in the filter", want)
		}
	}
	// a kind Live tags nothing with by itself is still a row its finer ones stand under, and never a tag
	if !slices.Contains(groupValues("Drums"), "Drums|Drum Kit") || soundVocabulary["Drums|Drum Kit"] {
		t.Error("Drum Kit is a row of the filter and no tag of Live's")
	}
	if kids := groupKids("Sounds|Strings"); !slices.Contains(kids, "Sounds|Strings|Violin") {
		t.Error("Violin does not stand under Strings:", kids)
	}
	for from, to := range abletonTagsTable.Spellings {
		if soundVocabulary[from] || !soundVocabulary[to] {
			t.Errorf("%s is read as %s: one of the two is on the wrong list", from, to)
		}
	}
	for _, m := range []map[string]string{soundWords, soundPhrases} {
		for w, tag := range m {
			if !soundVocabulary[tag] {
				t.Errorf("%q gives %q, which is not Live's", w, tag)
			}
		}
	}
	if got := cleanTags([]string{"Drums|Hihat|Closed", "Drums|Snare|Hit"}); strings.Join(got, ",") != "Drums|Hihat|Closed Hihat,Drums|Snare|Snare Hit" {
		t.Error("Live's second spellings:", got)
	}
}

func TestANameSaysTheFinerWord(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"Slow Strings": "Sounds|Strings", "Synth Strings 2": "Sounds|Strings|Synth Strings", "Violin Strings": "Sounds|Strings|Violin", "Old Organ": "Sounds|Piano & Keys|Organ", "The Piano": "Sounds|Piano & Keys|Piano",
		"Synth Brass 3": "Sounds|Brass|Synth Brass", "French Horn": "Sounds|Brass|French Horn", "Marimba": "Sounds|Mallets|Marimba", "Glass Bells": "Sounds|Mallets|Bell Chromatic", "Koto": "Sounds|Guitar & Plucked|Misc Plucked",
		"Bass Drum": "Drums|Kick", "Closed Hat": "Drums|Hihat|Closed Hihat", "Snare 2": "Drums|Snare", "Bass Lead": "Sounds|Lead", "Bass Strings": "Sounds|Strings", "Soft Triangle": "", "Upright Bass": "Sounds|Bass|Upright Bass",
	} {
		got := ""
		for _, tg := range deriveSoundTags(name, "braids", nil) {
			if saysKind(tg.Tag) {
				got += tg.Tag
			}
		}
		if got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
}

// A word of a later Pung's, or of another program, in a preset's file: not shown, not offered, and still in the file after
// the player tagged the preset here.
func TestAWordPungDoesNotKnowStaysInTheFile(t *testing.T) {
	st := &soundStore{root: t.TempDir()}
	lib := &soundLib{store: st}
	if _, err := st.SaveAs("vivace", "From Later", `{"a":1}`, &pungMeta{Created: "2026-01-01T00:00:00Z", Tags: []string{"Sounds|Theremin", "Character|Dark"}, MakerTags: []string{"Sounds|Glass Harp|Wet"}}); err != nil {
		t.Fatal(err)
	}
	if got := tagKinds(lib.userTags("vivace", "From Later", nil)); strings.Contains(got, "Theremin") || strings.Contains(got, "Glass") || !strings.Contains(got, "Character|Dark=you") {
		t.Fatal("shown:", got)
	}
	if _, err := lib.tagUser("vivace", "From Later", tagEdit{Add: []string{"Sounds|Strings|Violin"}}); err != nil {
		t.Fatal(err)
	}
	_, meta, _ := st.Read("vivace", "From Later")
	if !slices.Contains(meta.Tags, "Sounds|Theremin") || !slices.Contains(meta.Tags, "Sounds|Strings|Violin") || !slices.Contains(meta.MakerTags, "Sounds|Glass Harp|Wet") {
		t.Fatal("in the file:", meta.Tags, meta.MakerTags)
	}
	if _, err := lib.tagUser("vivace", "From Later", tagEdit{Add: []string{"Sounds|Theremin"}}); err == nil {
		t.Fatal("a word that is not Live's was taken from the player")
	}
}

// What an instrument worked out is a suggestion: beside its maker's word, never against it, and the player confirms it or
// takes it away.
func TestWhatIsWorkedOutIsASuggestion(t *testing.T) {
	st := &soundStore{root: t.TempDir()}
	lib := &soundLib{store: st}
	if got := tagKinds(soundTags("Zorro", "braids", nil, []string{"Sounds|Pad"}, nil, "Sounds|Strings", "Character|Soft")); got != "Character|Soft=sound,Sounds|Pad=maker" && got != "Sounds|Pad=maker,Character|Soft=sound" {
		t.Fatal("beside the maker's word:", got)
	}
	if got := tagKinds(soundTags("Dark Lead", "braids", nil, nil, nil, "Sounds|Strings")); !strings.Contains(got, "Sounds|Strings=sound") || strings.Contains(got, "Lead") || !strings.Contains(got, "Character|Dark=name") {
		t.Fatal("before the name:", got)
	}
	if _, err := st.SaveAs("vivace", "Kept", `{"a":1}`, &pungMeta{Suggested: []string{"Sounds|Brass|Synth Brass", "Character|Bright"}}); err != nil {
		t.Fatal(err)
	}
	for _, r := range lib.userTags("vivace", "Kept", nil) {
		if !r.suggested() {
			t.Fatal("shown as somebody's word:", r)
		}
	}
	rows, err := lib.tagUser("vivace", "Kept", tagEdit{Confirm: []string{"Sounds|Brass|Synth Brass"}, Remove: []string{"Character|Bright"}})
	if err != nil || tagKinds(rows) != "Sounds|Brass|Synth Brass=you" {
		t.Fatal(tagKinds(rows), err)
	}
	_, path, _ := st.find("vivace", "Kept")
	raw, _ := os.ReadFile(path)
	if !json.Valid(raw) || filepath.Ext(path) != ".json" {
		t.Fatal(path)
	}
}

// An instrument that answers both: what the makers of a bank's sounds wrote, and what it worked out beside that.
func TestABanksSuggestionsAreReadApart(t *testing.T) {
	d := &device{c: &sclass{module: "opener"}}
	lib := &soundLib{stub: &soundStub{get: func(k string) (string, bool) {
		v, ok := map[string]string{"bank_tags_1": `[["Sounds|Pad"],[]]`, "bank_suggests_1": `[["Character|Soft"],["Sounds|Strings"]]`, "bank_tags_2": `[["Sounds|Lead"]]`}[k]
		return v, ok
	}}}
	if !lib.askTold(d, []bankRow{{Name: "Both", Index: 1}, {Name: "Older", Index: 2}}, 0) {
		t.Fatal("nothing was read")
	}
	rows := func(bank string, i int) string {
		return tagKinds(soundTags("Zorro", "opener", nil, lib.toldTagsOf("opener", bank, i), nil, lib.workedTagsOf("opener", bank, i)...))
	}
	if got := rows("Both", 0); !strings.Contains(got, "Sounds|Pad=maker") || !strings.Contains(got, "Character|Soft=sound") {
		t.Fatal(got)
	}
	if got := rows("Both", 1); got != "Sounds|Strings=sound" {
		t.Fatal(got)
	}
	if got := rows("Older", 0); got != "Sounds|Lead=maker" { // (an instrument from before answers no suggestions)
		t.Fatal(got)
	}
}
