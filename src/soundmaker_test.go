package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// No sound without a tag (the owner, 2026-12-28): a factory sound carries its maker's word from the instrument's own
// module.json, and a sound nothing speaks for carries its instrument's tags. Before, both stood in the list with none.
func TestNoSoundIsWithoutATag(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "module.json"), []byte(`{"id":"lagoon","sound_tags":{"Night Ferry":["Sounds|Pad","Character|Evolving","Not|A Tag"]},"ableton_tags":["Devices|Synthesizer|Wavetable","Nor|This"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	was := soundModuleDir
	soundModuleDir = func(m string) string {
		if m == "lagoon" {
			return dir
		}
		return ""
	}
	defer func() { soundModuleDir = was }()
	got := tagKinds(soundTags("Night Ferry", "lagoon", nil, nil, nil))
	if !strings.Contains(got, "Sounds|Pad=maker") || !strings.Contains(got, "Character|Evolving=maker") || strings.Contains(got, "Not|A Tag") {
		t.Errorf("a factory sound's maker's word: %s", got)
	}
	if got := tagKinds(soundTags("Night Ferry", "lagoon", nil, nil, []string{"Sounds|Pad"})); strings.Contains(got, "Sounds|Pad") {
		t.Errorf("a tag the player took away from a factory sound came back: %s", got)
	}
	if got := tagKinds(soundTags("Xyzzy 7", "lagoon", nil, nil, nil)); got != "Devices|Synthesizer|Wavetable=instrument" {
		t.Errorf("a sound nothing speaks for carries its instrument's tags, from its own module.json: %q", got)
	}
	if got := tagKinds(soundTags("Deep Bass", "lagoon", nil, nil, nil)); !strings.Contains(got, "Sounds|Bass") || strings.Contains(got, "Devices|") {
		t.Errorf("a name that speaks is not given the instrument's tags beside: %s", got)
	}
	// every instrument Pung knows: a sound whose name says nothing has a tag
	for m := range abletonTagsTable.Modules {
		if len(soundTags("Xyzzy 7", m, nil, nil, nil)) == 0 {
			t.Errorf("%s: a sound nothing speaks for has no tag", m)
		}
	}
	if _, ok := abletonTagsTable.Modules["lagoon"]; ok {
		t.Fatal("the test's instrument is in the list")
	}
}

// A sound opened from another instrument's file brings its maker's words along ("sound_tags" of the instrument): the
// preset saved from it carries them as its maker's, a word Live has none for is left out, saved over it follows the
// sound that is there now, and what its player tagged or took away stays theirs. An instrument that says nothing
// changes nothing.
func TestAnOpenedSoundKeepsItsMakersTags(t *testing.T) {
	f := sextantLike()
	f.load(3, 0)
	lib, d := bankRig(t, f)
	told := `["Sounds|Bass|Synth Bass","Character|Bright","Character|Phat","Devices|Synthesizer"]`
	get := lib.stub.get
	lib.stub.get = func(k string) (string, bool) {
		if k == "sound_tags" {
			return told, told != "-"
		}
		return get(k)
	}
	name, err := lib.SaveAs(d, "Untitled Thing")
	if err != nil {
		t.Fatal(err)
	}
	made := func() string {
		yours, maker, _ := lib.metaTags(d.c.module, name)
		return strings.Join(yours, ",") + " / " + strings.Join(maker, ",")
	}
	if got := made(); got != " / Character|Bright,Sounds|Bass|Synth Bass" {
		t.Fatalf("the maker's words with the preset: %s", got)
	}
	if got := tagKinds(lib.userTags(d.c.module, name, nil)); !strings.Contains(got, "Sounds|Bass|Synth Bass=maker") {
		t.Fatalf("shown as its maker's: %s", got)
	}
	if _, err := lib.tagUser(d.c.module, name, tagEdit{Add: []string{"Character|Dark"}, Remove: []string{"Character|Bright"}}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ told, want string }{{`["Sounds|Pad"]`, "Character|Dark / Sounds|Pad"}, {"[]", "Character|Dark / Sounds|Pad"}, {"-", "Character|Dark / Sounds|Pad"}, {"not a list", "Character|Dark / Sounds|Pad"}} {
		told = c.told
		if err := lib.Save(d); err != nil {
			t.Fatal(err)
		}
		if got := made(); got != c.want {
			t.Errorf("saved over with %q said: %s, want %s", c.told, got, c.want)
		}
	}
	told = "-"
	if name, err = lib.SaveAs(d, "Plain"); err != nil {
		t.Fatal(err)
	}
	if got := made(); got != " / " {
		t.Errorf("an instrument that says nothing: %s", got)
	}
}
