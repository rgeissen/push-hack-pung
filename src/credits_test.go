package main

import (
	"encoding/json"
	"os"
	"path/filepath"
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
	if got := mm.madeBy(ModuleInfo{ID: "a", Author: "its own word"}); got != "A" {
		t.Errorf("an instrument of the catalog: %q", got)
	}
	if got := mm.madeBy(ModuleInfo{ID: "by-hand", Author: "its own word"}); got != "its own word" {
		t.Errorf("one the catalog does not know: %q", got)
	}
	if got := (*modMgr)(nil).madeBy(ModuleInfo{ID: "a", Author: "its own word"}); got != "its own word" {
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

// With no catalog at all (an iPad, an Android device) an instrument Pung knows still names its makers: the index built
// into Pung says who. One nobody knows says it itself, in its module.json, or keeps its author line.
func TestTheMakersAreNamedWithoutACatalog(t *testing.T) {
	var none *modMgr
	if got := none.madeBy(ModuleInfo{ID: "braids", Author: "Emilie Gillet (port: charlesvestal)"}); got != "Emilie Gillet · brought over by Charles Vestal" {
		t.Errorf("one the index knows: %q", got)
	}
	own := []credit{{Name: "Somebody", Roles: []string{roleCreated}}}
	if got := none.madeBy(ModuleInfo{ID: "by-hand", Author: "a line", Credits: own}); got != "Somebody" {
		t.Errorf("one that says it itself: %q", got)
	}
	for _, bad := range []string{`"thanks to all"`, `[{"name":"X"}]`, `{"name":"X"}`, ``} {
		if got := creditsSaid(json.RawMessage(bad)); got != nil {
			t.Errorf("%s is no credit: %+v", bad, got)
		}
	}
	// a catalog from before the credits
	mm := &modMgr{cat: &catalogDoc{Modules: []catalogEntry{{ID: "braids", Author: "Emilie Gillet (port: charlesvestal)"}}}}
	if got := mm.creditsOf(ModuleInfo{ID: "braids"}); len(got.Credits) < 2 {
		t.Errorf("a catalog from before: %+v", got)
	}
}

// The index has every instrument a published Set may name, and a licence and somebody's name for each.
func TestTheCreditsIndexIsWhole(t *testing.T) {
	book := creditsBook()
	if len(book) < 140 {
		t.Fatalf("%d instruments in it", len(book))
	}
	var reg struct {
		Modules map[string]json.RawMessage `json:"modules"`
	}
	if err := json.Unmarshal(registryRaw, &reg); err != nil {
		t.Fatal(err)
	}
	for id := range reg.Modules {
		s, ok := book[id]
		if !ok {
			t.Errorf("%s: not in src/credits-index.json (scripts/credits.py --index build/catalog)", id)
			continue
		}
		if s.madeBy() == "" || s.Name == "" || s.License == "" {
			t.Errorf("%s: made by %q, named %q, under %q", id, s.madeBy(), s.Name, s.License)
		}
	}
}

// Everybody whose work is in this Pung: what is installed and what its catalog offers, each once.
func TestTheAcknowledgmentsNameEverybody(t *testing.T) {
	dir := t.TempDir()
	mod := filepath.Join(dir, "sound_generators", "braids")
	if err := os.MkdirAll(mod, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mod, "module.json"), []byte(`{"id":"braids","name":"Braids","version":"1.2.3","author":"x","credits":"another shape"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	h := &Host{modulesDir: dir}
	h.mods = &modMgr{h: h, cat: &catalogDoc{Modules: []catalogEntry{{ID: "braids", Name: "Braids"}, {ID: "surge", Name: "Surge XT"}}}}
	got := h.credits()
	if len(got) != 2 || got[0].ID != "braids" || !got[0].Here || got[0].Version != "1.2.3" || got[1].ID != "surge" || got[1].Here || len(got[1].Credits) == 0 {
		t.Fatalf("%+v", got)
	}
}
