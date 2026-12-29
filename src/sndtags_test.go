package main

// sndtags_test.go: the rules of sndtags.go, above all the one that matters
// most - a wrong tag is worse than none.

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
)

func tagsOf(name, module string, mine []string) []string {
	return tagList(deriveSoundTags(name, module, mine))
}

// Never a tag that is not Live's own, whoever says it.
func TestOnlyLivesOwnTagsAreEverTags(t *testing.T) {
	for _, bad := range []string{"Sounds|Wobble", "sounds|pad", "Pad", "", "Sounds|Pad|Deep",
		"Devices|Synthesizer", "<script>", strings.Repeat("x", 200)} {
		if got := tagsOf("A sound", "braids", []string{bad}); len(got) != 0 {
			t.Fatalf("%q became %v", bad, got)
		}
		if got := cleanTags([]string{bad}); len(got) != 0 {
			t.Fatalf("a stranger's %q was kept as %v", bad, got)
		}
	}
	// and what a stranger sends is read the same way
	got := cleanTags([]string{"Sounds|Pad", "Sounds|Wobble", "Devices|Drums", "Sounds|Pad"})
	if len(got) != 1 || got[0] != "Sounds|Pad" {
		t.Fatalf("a stranger's tags came out as %v", got)
	}
}

// A name that does not say what the sound is gets no tag for it. "Acid
// Meltdown" is a mood, "Preset 3" is a number, and a wrong tag is worse
// than none.
func TestANameThatSaysNothingGetsNothing(t *testing.T) {
	for _, name := range []string{"Acid Meltdown", "Preset 3", "Untitled", "Swimming Pool",
		"Mandelbrot", "2026-11-30", "Bo's Thing"} {
		got := tagsOf(name, "braids", nil) // (braids is tagged only as a device)
		for _, tag := range got {
			if strings.HasPrefix(tag, "Sounds|") {
				t.Fatalf("%q was called %s", name, tag)
			}
		}
	}
}

func TestANameThatSaysWhatItIs(t *testing.T) {
	cases := []struct {
		name, module, want string
	}{
		{"Fat Brass Pad", "braids", "Sounds|Pad"},
		{"Deep Bass", "braids", "Sounds|Bass"},
		{"Synth Bass 1", "braids", "Sounds|Bass|Synth Bass"},
		{"Rhodes Mk I", "braids", "Sounds|Piano & Keys|Electric Piano"},
		{"Choir Aahs", "braids", "Sounds|Voice|Choir"},
		{"Screaming Lead", "braids", "Sounds|Lead"},
		// the LAST sound word is what it is: a string bass is a bass
		{"String Bass", "braids", "Sounds|Bass"},
		{"Bass Keys", "braids", "Sounds|Piano & Keys"},
	}
	for _, c := range cases {
		got := tagsOf(c.name, c.module, nil)
		if !slices.Contains(got, c.want) {
			t.Fatalf("%q came out as %v, not %s", c.name, got, c.want)
		}
	}
	// what it is like, from its name
	got := tagsOf("Dark Evolving Pad", "braids", nil)
	for _, want := range []string{"Sounds|Pad", "Character|Dark", "Character|Evolving"} {
		if !slices.Contains(got, want) {
			t.Fatalf("\"Dark Evolving Pad\" came out as %v, without %s", got, want)
		}
	}
	// and every tag says why
	for _, tg := range deriveSoundTags("Dark Pad", "braids", nil) {
		if tg.Why == "" || tg.Rule == "" {
			t.Fatalf("%+v does not say where it came from", tg)
		}
	}
}

// The instrument speaks only where the name has not. A 303's sounds are
// synth bass; a 303 sound called "Pad" is a pad.
func TestTheInstrumentSpeaksWhereTheNameDoesNot(t *testing.T) {
	got := tagsOf("Acid 7", "303", nil)
	if !slices.Contains(got, "Sounds|Bass|Synth Bass") {
		t.Fatalf("a 303 sound came out as %v", got)
	}
	for _, tg := range deriveSoundTags("Acid 7", "303", nil) {
		if tg.Tag == "Sounds|Bass|Synth Bass" && tg.Rule != tagByInstrument {
			t.Fatalf("it says it came from %s", tg.Rule)
		}
	}
	// the name wins
	got = tagsOf("Soft Pad", "303", nil)
	if !slices.Contains(got, "Sounds|Pad") {
		t.Fatalf("a 303 sound called a pad came out as %v", got)
	}
	for _, tag := range got {
		if strings.HasPrefix(tag, "Sounds|Bass") {
			t.Fatalf("the instrument overruled the name: %v", got)
		}
	}
	// nothing of the instrument that is about the instrument
	for _, tag := range tagsOf("Acid 7", "303", nil) {
		if strings.HasPrefix(tag, "Devices|") {
			t.Fatalf("a device's tag was put on a sound: %v", tag)
		}
	}
}

// The maker's own word is never worked out again and never argued with.
func TestTheMakersOwnWordStands(t *testing.T) {
	// a sound its maker called a lead, named like a bass
	got := deriveSoundTags("Deep Bass", "303", []string{"Sounds|Lead"})
	var sounds []string
	for _, tg := range got {
		if strings.HasPrefix(tg.Tag, "Sounds|") {
			sounds = append(sounds, tg.Tag)
			if tg.Rule != tagByMaker {
				t.Fatalf("%s came from %s, over its maker's word", tg.Tag, tg.Rule)
			}
		}
	}
	if len(sounds) != 1 || sounds[0] != "Sounds|Lead" {
		t.Fatalf("its maker said Lead; it came out as %v", sounds)
	}
}

// The more specific tag of one family wins, and a sound carries a handful
// of tags at most.
func TestTheSpecificTagWinsAndTheListIsShort(t *testing.T) {
	got := tagsOf("Synth Bass", "braids", []string{"Sounds|Bass"})
	n := 0
	for _, tag := range got {
		if strings.HasPrefix(tag, "Sounds|Bass") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("both the general and the specific tag are on it: %v", got)
	}
	many := make([]string, 0, 30)
	for _, t := range abletonTagsTable.Vocabulary {
		if strings.HasPrefix(t, "Character|") {
			many = append(many, t)
		}
	}
	if got := tagsOf("A sound", "braids", many); len(got) > maxSoundTags {
		t.Fatalf("%d tags on one sound", len(got))
	}
}

// A sound is tagged where it enters the network - in the offer index, by
// its maker's deployment, which is where the instrument is - and the tags
// travel with it, are checked on arrival, and are worked out again by
// whoever received them.
func TestTagsTravelWithASound(t *testing.T) {
	netWorld(t)
	a, b := newDep(t, "A", true), newDep(t, "B", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true})
	joinNetwork(t, b, "Bo", netShares{Presets: true})
	givePreset(t, a, "303", "Dark Acid Bass")
	meet(t, a, b)
	meet(t, b, a)
	greetBoth(t, a, b)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a.h.netw.sayRound(ctx)
	b.h.netw.sayRound(ctx)

	// A knows what it is, and what travels is its maker's own word only -
	// what a deployment works out is worked out again by whoever receives it
	mine := a.h.netw.library().items("preset")
	if len(mine) != 1 {
		t.Fatalf("A offers %d", len(mine))
	}
	if !slices.Contains(mine[0].tags, "Sounds|Bass") || !slices.Contains(mine[0].tags, "Character|Dark") {
		t.Fatalf("A has it tagged %v", mine[0].tags)
	}
	if len(mine[0].Tags) != 0 {
		t.Fatalf("a worked-out tag travels as its maker's word: %v", mine[0].Tags)
	}

	// B asks, and can then find it by its tag without knowing its name
	b.h.netw.findNetwork(ctx, netQuery{Kind: "preset"})
	res := b.h.netw.browse(browseWant{Tag: "Sounds|Bass", Limit: 100})
	if res.Total != 1 || res.Objects[0].Name != "Dark Acid Bass" {
		t.Fatalf("looking for a bass found %d: %+v", res.Total, objNames(res.Objects))
	}
	if !slices.Contains(res.Objects[0].Tags, "Character|Dark") {
		t.Fatalf("B sees it tagged %v", res.Objects[0].Tags)
	}
	// a tag is a facet, with a count
	found := false
	for _, f := range res.Tags {
		if f.ID == "Sounds|Bass" && f.Count == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("the tags offered to narrow by: %+v", res.Tags)
	}
	// and nothing else answers that tag
	if got := b.h.netw.browse(browseWant{Tag: "Sounds|Pad", Limit: 100}).Total; got != 0 {
		t.Fatalf("%d things answered a tag nothing has", got)
	}
	// a query for a tag reaches the member, too
	items, _ := a.h.netw.libFind(netQuery{Kind: "preset", Tag: "Sounds|Bass"})
	if len(items) != 1 {
		t.Fatalf("A answered a query for a bass with %d", len(items))
	}
	if items, _ := a.h.netw.libFind(netQuery{Kind: "preset", Tag: "Sounds|Lead"}); len(items) != 0 {
		t.Fatalf("A answered a query for a lead with %d", len(items))
	}
}

// What a player tagged a sound themselves is read out of the sound's own
// file and is their word in the network (sounds_store.go keeps it there).
func TestAPlayersOwnTagsAreReadFromTheSound(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", netShares{Presets: true})
	netSounds(a)
	meta := &pungMeta{Created: time.Now().UTC().Format(time.RFC3339), Made: a.h.madeHere(),
		Tags: []string{"Sounds|Lead", "Character|Punchy", "Sounds|Nonsense"}}
	if _, err := a.h.sounds.store.SaveAs("braids", "Whatever", `{"a":1}`, meta); err != nil {
		t.Fatal(err)
	}
	a.h.netw.scanLibrary()
	items := a.h.netw.offer("preset").Items
	if len(items) != 1 {
		t.Fatalf("it offers %d", len(items))
	}
	if !slices.Contains(items[0].Tags, "Sounds|Lead") || !slices.Contains(items[0].Tags, "Character|Punchy") {
		t.Fatalf("its player's tags came out as %v", items[0].Tags)
	}
	if slices.Contains(items[0].Tags, "Sounds|Nonsense") {
		t.Fatalf("a tag that is not Live's own travelled: %v", items[0].Tags)
	}
	// and those, unlike a worked-out tag, do travel: they are their
	// player's own word and nobody else can work them out
}

// "E Piano" is an electric piano; "The Piano" is not
func TestAnEPianoIsElectric(t *testing.T) {
	has := func(name, tag string) bool {
		for _, d := range deriveSoundTags(name, "", nil) {
			if d.Tag == tag {
				return true
			}
		}
		return false
	}
	for _, n := range []string{"E Piano", "Soft E-Piano 2", "e.piano"} {
		if !has(n, "Sounds|Piano & Keys|Electric Piano") {
			t.Errorf("%q is no electric piano", n)
		}
	}
	if has("The Piano", "Sounds|Piano & Keys|Electric Piano") {
		t.Error("\"The Piano\" was taken for an electric piano")
	}
}
