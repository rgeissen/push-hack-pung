package main

import (
	"encoding/json"
	"testing"
)

func TestAnInstrumentsMakersComeFromTheCatalogsCredits(t *testing.T) {
	for _, c := range []struct{ name, entry, want string }{
		{"created and brought over", `{"author":"Emilie Gillet (port: charlesvestal)","credits":[{"name":"Emilie Gillet","roles":["created"]},{"name":"Charles Vestal","roles":["brought"]},{"name":"rgeissen","roles":["interface"]}]}`,
			"Emilie Gillet · brought over by Charles Vestal"},
		{"one who did both is named once", `{"credits":[{"name":"X","roles":["created","brought"]}]}`, "X"},
		{"nobody named for the engine", `{"credits":[{"name":"rgeissen","roles":["brought","interface"]}],"credit_note":"on open code"}`, "rgeissen, on open code"},
		{"a catalog from before", `{"author":"X (port: Y)"}`, "X (port: Y)"},
		{"only a screen is credited", `{"author":"X","credits":[{"name":"Z","roles":["interface"]}]}`, "X"},
	} {
		var e catalogEntry
		if err := json.Unmarshal([]byte(c.entry), &e); err != nil {
			t.Fatal(err)
		}
		if got := e.madeBy(); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	mm := &modMgr{cat: &catalogDoc{Modules: []catalogEntry{{ID: "a", Author: "line", Credits: []credit{{Name: "A", Roles: []string{roleCreated}}}}}}}
	if got := mm.madeBy("a", "its own word"); got != "A" {
		t.Errorf("an instrument of the catalog: %q", got)
	}
	if got := mm.madeBy("by-hand", "its own word"); got != "its own word" {
		t.Errorf("one the catalog does not know: %q", got)
	}
	if got := (*modMgr)(nil).madeBy("a", "its own word"); got != "its own word" {
		t.Errorf("no catalog at all: %q", got)
	}
}

// Everybody credited is found by their name, whoever drew its screens too, and nobody else.
func TestAnInstrumentIsFoundByEachOfItsMakers(t *testing.T) {
	netWorld(t)
	d := newDep(t, "A", true)
	d.h.mods = &modMgr{h: d.h, cat: &catalogDoc{Modules: []catalogEntry{{ID: "braids", Name: "Braids", ComponentType: "sound_generator",
		Credits: []credit{{Name: "Emilie Gillet", Roles: []string{roleCreated}}, {Name: "rgeissen", Roles: []string{roleInterface}}}}}}}
	for who, want := range map[string]int{"Emilie Gillet": 1, "rgeissen": 1, "Somebody": 0} {
		if got := d.h.netw.browse(browseWant{Kind: "module", Maker: who}); len(got.Objects) != want {
			t.Errorf("made by %s: %d instruments, want %d", who, len(got.Objects), want)
		}
	}
	all := d.h.netw.browse(browseWant{Kind: "module"})
	if len(all.Makers) != 2 {
		t.Errorf("the makers to choose from: %+v", all.Makers)
	}
}
