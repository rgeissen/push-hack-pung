package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The values Schwung's own hashState gives (current_preset.mjs, run in node).
func TestStateHashIsSchwungs(t *testing.T) {
	for in, want := range map[string]string{
		"":                            "811c9dc5:0",
		"a":                           "e40c292c:1",
		`{"preset":12,"cutoff":0.42}`: "bf9c5ae6:27",
		"Pop Piano 3 é ♫ 😀":           "f0fbc54b:18",
	} {
		if got := stateHash(in); got != want {
			t.Errorf("stateHash(%q) = %s, Schwung says %s", in, got, want)
		}
	}
}

// A sound is written byte for byte as Move writes it, and Move's way of
// listing (a regular expression on the text) finds its name.
func TestSoundFileIsMoves(t *testing.T) {
	got := string(soundFile("Fat Brass", "obxd", `{"preset": 12, "cutoff": 0.42}`, nil))
	want := `{"name":"Fat Brass","module":"obxd","version":1,"state":{"preset":12,"cutoff":0.42}}`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	got = string(soundFile("Lead <2> & co", "hank", "cutoff=0.4;mix=0.5", nil))
	want = `{"name":"Lead <2> & co","module":"hank","version":1,"state":"cutoff=0.4;mix=0.5"}`
	if got != want {
		t.Fatalf("a state that is not JSON is a string, and nothing is HTML-escaped:\ngot  %s\nwant %s", got, want)
	}
	if got := string(soundFile("x", "m", "", nil)); got != `{"name":"x","module":"m","version":1,"state":""}` {
		t.Fatalf("an empty state is a sound too: %s", got)
	}
	withMeta := string(soundFile("x", "m", "{}", &pungMeta{Tags: []string{"pad"}}))
	if !strings.HasPrefix(withMeta, `{"name":"x","module":"m","version":1,"state":{}`) || !strings.HasSuffix(withMeta, `,"pung":{"tags":["pad"]}}`) {
		t.Fatalf("Pung's notes come after Schwung's four keys: %s", withMeta)
	}
}

func TestUserSoundsRoundTrip(t *testing.T) {
	st := &soundStore{root: t.TempDir()}
	n, err := st.SaveAs("obxd", "Fat Brass", `{"name":"inner","cutoff":1}`, nil)
	if err != nil || n != "Fat Brass" {
		t.Fatal(n, err)
	}
	// Save As never overwrites: the name and the file both get a number
	n2, _ := st.SaveAs("obxd", "fat brass", `{"cutoff":2}`, nil)
	if n2 != "fat brass 2" {
		t.Fatalf("a clashing name (case blind) gets a number, got %q", n2)
	}
	list, _ := st.List("obxd")
	if len(list) != 2 || list[0].Name != "Fat Brass" || list[1].Name != "fat brass 2" {
		t.Fatalf("list %+v", list)
	}
	// the state comes back as the module wrote it (JSON compacted)
	s, _, err := st.Read("obxd", "Fat Brass")
	if err != nil || s != `{"name":"inner","cutoff":1}` {
		t.Fatalf("read %q %v", s, err)
	}
	// Save overwrites by name
	if err := st.Save("obxd", "Fat Brass", `{"cutoff":3}`, nil); err != nil {
		t.Fatal(err)
	}
	if s, _, _ := st.Read("obxd", "Fat Brass"); s != `{"cutoff":3}` {
		t.Fatalf("after Save: %s", s)
	}
	// rename keeps the state, moves the file
	to, err := st.Rename("obxd", "Fat Brass", "Brass Wall")
	if err != nil || to != "Brass Wall" {
		t.Fatal(to, err)
	}
	if _, err := os.Stat(filepath.Join(st.root, "obxd", "Fat Brass.json")); !os.IsNotExist(err) {
		t.Fatal("the old file stays after a rename")
	}
	if s, _, _ := st.Read("obxd", "Brass Wall"); s != `{"cutoff":3}` {
		t.Fatalf("renamed: %s", s)
	}
	if err := st.Delete("obxd", "Brass Wall"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.Read("obxd", "Brass Wall"); err != errNoSound {
		t.Fatal("deleted:", err)
	}
}

// What a Move wrote, Pung reads: a sound found by its name, whatever its
// file is called, a string state given back as the string, another module's
// sound refused, Move's track presets and Pung's index left out.
func TestReadsWhatMoveWrote(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "hank")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "Lead 2.json"), []byte(`{"name":"Lead","module":"hank","version":1,"state":"cutoff=0.4;"}`), 0o644)
	os.WriteFile(filepath.Join(dir, "other.json"), []byte(`{"name":"Other","module":"obxd","version":1,"state":{}}`), 0o644)
	os.WriteFile(filepath.Join(dir, ".pung"), []byte(`{"version":1}`), 0o644)
	os.MkdirAll(filepath.Join(root, "track_presets"), 0o755)
	st := &soundStore{root: root}
	s, _, err := st.Read("hank", "Lead")
	if err != nil || s != "cutoff=0.4;" {
		t.Fatalf("%q %v", s, err)
	}
	if _, _, err := st.Read("hank", "Other"); err == nil {
		t.Fatal("another module's sound must be refused")
	}
	list, _ := st.List("hank")
	if len(list) != 2 {
		t.Fatalf("only the .json sounds are listed: %+v", list)
	}
	if _, err := st.List("track_presets"); err == nil {
		t.Fatal("track_presets is Move's, not a module's")
	}
}

func TestIndex(t *testing.T) {
	st := &soundStore{root: t.TempDir()}
	a := soundRef{Source: "factory", Bank: "Preset A", Index: 5, Name: "Pop Piano 3"}
	u := soundRef{Source: "user", Name: "Fat Brass"}
	st.Update("minijv", func(ix *soundIndex) {
		if !ix.toggleFavourite(a) || !ix.toggleFavourite(u) {
			t.Fatal("starring")
		}
		for i := 0; i < 40; i++ {
			ix.addRecent(soundRef{Source: "factory", Index: i})
		}
		ix.addRecent(soundRef{Source: "factory", Index: 3})
		ix.learnName("Preset A", 5, "Pop Piano 3 ")
		if ix.learnName("Preset A", 6, "Loading...") {
			t.Fatal("a status text is not a name")
		}
	})
	ix := st.Index("minijv")
	if !ix.isFavourite(soundRef{Source: "factory", Bank: "Preset A", Index: 5}) || len(ix.Favourites) != 2 {
		t.Fatalf("favourites %+v", ix.Favourites)
	}
	if len(ix.Recent) != maxRecent || ix.Recent[0].Index != 3 {
		t.Fatalf("recent: newest first, at most %d, no repeats: %+v", maxRecent, ix.Recent[:3])
	}
	if ix.nameOf("Preset A", 5) != "Pop Piano 3" || ix.nameOf("Preset A", 6) != "" {
		t.Fatal("names")
	}
	st.Update("minijv", func(ix *soundIndex) { ix.renameUser("Fat Brass", "Brass Wall") })
	if !st.Index("minijv").isFavourite(soundRef{Source: "user", Name: "Brass Wall"}) {
		t.Fatal("a renamed sound stays a favourite")
	}
	// Move does not list the index
	list, _ := st.List("minijv")
	if len(list) != 0 {
		t.Fatalf("%+v", list)
	}
}

// A module's sounds leave as a zip of Move's own files and come back
// (another Push, a Move): nothing is overwritten, another module's sound is
// left out, one .json is a sound too.
func TestExportImport(t *testing.T) {
	a := &soundLib{store: &soundStore{root: t.TempDir()}}
	a.store.SaveAs("obxd", "Fat Brass", `{"cutoff":1}`, &pungMeta{Tags: []string{"brass"}})
	a.store.SaveAs("obxd", "Pad", "x=1;", nil)
	zip, n, err := a.Export("obxd")
	if err != nil || n != 2 {
		t.Fatal(n, err)
	}
	b := &soundLib{store: &soundStore{root: t.TempDir()}}
	added, skipped, err := b.Import("obxd", zip)
	if err != nil || len(added) != 2 || len(skipped) != 0 {
		t.Fatalf("added %v skipped %v %v", added, skipped, err)
	}
	if s, meta, _ := b.store.Read("obxd", "Fat Brass"); s != `{"cutoff":1}` || meta == nil || meta.Tags[0] != "brass" {
		t.Fatalf("a sound and Pung's notes come back as they left: %q %+v", s, meta)
	}
	if s, _, _ := b.store.Read("obxd", "Pad"); s != "x=1;" {
		t.Fatalf("a state that is not JSON comes back as its text: %q", s)
	}
	added, _, _ = b.Import("obxd", zip)
	if len(added) != 2 || added[0] == "Fat Brass" && added[1] == "Pad" {
		t.Fatalf("an import never overwrites: %v", added)
	}
	_, skipped, _ = b.Import("dexed", zip)
	if len(skipped) != 2 {
		t.Fatalf("another module's sounds are left out: %v", skipped)
	}
	added, _, err = b.Import("obxd", []byte(`{"name":"From Move","module":"obxd","version":1,"state":{"cutoff":0.5}}`))
	if err != nil || len(added) != 1 || added[0] != "From Move" {
		t.Fatalf("one Move preset file: %v %v", added, err)
	}
	if _, _, err := b.Import("obxd", []byte("not a preset")); err == nil {
		t.Fatal("something that is neither is refused")
	}
}

// The whole library leaves as presets/<module>/ and comes back to the
// module each file names (or, naming none, its folder), never overwriting.
func TestExportImportAll(t *testing.T) {
	a := &soundLib{store: &soundStore{root: t.TempDir()}}
	a.store.SaveAs("obxd", "Fat Brass", `{"cutoff":1}`, nil)
	a.store.SaveAs("dexed", "E.Piano", `{"op":1}`, nil)
	a.store.Update("dexed", func(ix *soundIndex) { ix.toggleFavourite(soundRef{Source: "user", Name: "E.Piano"}) })
	zipped, n, err := a.ExportAll()
	if err != nil || n != 2 {
		t.Fatal(n, err)
	}
	b := &soundLib{store: &soundStore{root: t.TempDir()}}
	added, skipped, err := b.ImportAll(zipped)
	if err != nil || len(added["obxd"]) != 1 || len(added["dexed"]) != 1 || len(skipped) != 0 {
		t.Fatalf("%v %v %v", added, skipped, err)
	}
	if s, _, _ := b.store.Read("dexed", "E.Piano"); s != `{"op":1}` {
		t.Fatalf("dexed's sound in dexed: %q", s)
	}
	added, _, _ = b.ImportAll(zipped)
	if added["obxd"][0] != "Fat Brass 2" {
		t.Fatalf("never overwritten: %v", added)
	}
	lib := a.Library()
	if len(lib) != 2 || lib[0].ID != "dexed" || !lib[0].User[0].Fav || lib[1].User[0].Name != "Fat Brass" {
		t.Fatalf("library: %+v", lib)
	}
}

// ---- the player's own banks (sounds_store.go) ------------------------------

// A module's FACTORY banks are the module's own; a USER bank is the
// player's, made here, holding presets of theirs. A preset is in at most
// one, and nothing of the player's is ever deleted by a bank going.
func TestUserBanks(t *testing.T) {
	ix := &soundIndex{}
	for _, name := range []string{"Live", "Studio"} {
		if got, err := ix.makeBank(name); err != nil || got != name {
			t.Fatalf("making %q: %q %v", name, got, err)
		}
	}
	// a name that is taken gets a number, as Save As does
	if got, _ := ix.makeBank("live"); got != "live 2" {
		t.Fatalf("a second bank of the same name is %q", got)
	}
	if _, err := ix.makeBank("  "); err == nil {
		t.Fatal("a bank with no name was made")
	}
	if _, err := ix.makeBank("a/b\\c:d"); err != nil {
		t.Fatal(err)
	}
	if n := ix.Banks[len(ix.Banks)-1].Name; strings.ContainsAny(n, `/\:`) {
		t.Fatalf("a bank is named %q: a name is not a path", n)
	}

	// a preset is in at most one bank
	if err := ix.putInBank("Fat Brass", "Live"); err != nil {
		t.Fatal(err)
	}
	if got := ix.bankOf("Fat Brass"); got != "Live" {
		t.Fatalf("it is in %q", got)
	}
	if err := ix.putInBank("Fat Brass", "Studio"); err != nil {
		t.Fatal(err)
	}
	if got := ix.bankOf("Fat Brass"); got != "Studio" {
		t.Fatalf("after moving it is in %q", got)
	}
	for _, b := range ix.Banks {
		if b.Name == "Live" && len(b.Presets) != 0 {
			t.Fatalf("it is still in Live as well: %v", b.Presets)
		}
	}
	if err := ix.putInBank("Fat Brass", "Nowhere"); err == nil {
		t.Fatal("it went into a bank that is not there")
	}
	// out of every bank
	if err := ix.putInBank("Fat Brass", ""); err != nil || ix.bankOf("Fat Brass") != "" {
		t.Fatalf("out of its bank: %v, %q", err, ix.bankOf("Fat Brass"))
	}

	// renaming
	ix.putInBank("Fat Brass", "Studio") //nolint:errcheck
	if err := ix.renameBank("Studio", "Evening"); err != nil {
		t.Fatal(err)
	}
	if got := ix.bankOf("Fat Brass"); got != "Evening" {
		t.Fatalf("after the bank was renamed the preset is in %q", got)
	}
	if err := ix.renameBank("Evening", "Live"); err == nil {
		t.Fatal("two banks of one name")
	}
	if err := ix.renameBank("Nowhere", "x"); err == nil {
		t.Fatal("a bank that is not there was renamed")
	}

	// a bank goes; its presets stay, in no bank
	if err := ix.removeBank("Evening"); err != nil {
		t.Fatal(err)
	}
	if got := ix.bankOf("Fat Brass"); got != "" {
		t.Fatalf("after its bank went the preset is in %q", got)
	}
	if err := ix.removeBank("Evening"); err == nil {
		t.Fatal("a bank went twice")
	}
	// and there is a limit
	for i := 0; i < maxUserBanks+5; i++ {
		ix.makeBank(fmt.Sprintf("B%d", i)) //nolint:errcheck
	}
	if len(ix.Banks) > maxUserBanks {
		t.Fatalf("%d banks", len(ix.Banks))
	}
}

// A preset renamed or deleted keeps its bank in step: a bank never names a
// preset that is not there.
func TestABankFollowsItsPresets(t *testing.T) {
	ix := &soundIndex{Tags: map[string][]string{}}
	ix.makeBank("Live")         //nolint:errcheck
	ix.putInBank("Pad", "Live") //nolint:errcheck
	ix.renameUser("Pad", "Wide Pad")
	if got := ix.bankOf("Wide Pad"); got != "Live" {
		t.Fatalf("after renaming it is in %q", got)
	}
	if got := ix.bankOf("Pad"); got != "" {
		t.Fatal("its old name is still in the bank")
	}
	ix.forgetUser("Wide Pad")
	if got := ix.bankOf("Wide Pad"); got != "" {
		t.Fatalf("a deleted preset is still in %q", got)
	}
	for _, b := range ix.Banks {
		if len(b.Presets) != 0 {
			t.Fatalf("the bank still names %v", b.Presets)
		}
	}
}

// Listing a module's sounds reads a file only where it moved: Save As lists
// the folder for a free name, and reading every file for it made saving
// quadratic (1800 saves took 512 s on Windows, 2026-12-04). A file another
// program rewrote (a Move writes the same folder) is read again.
func TestListingReadsOnlyWhatMoved(t *testing.T) {
	st := &soundStore{root: t.TempDir()}
	for i := 0; i < 100; i++ {
		if _, err := st.SaveAs("obxd", fmt.Sprintf("Pad %03d", i), `{"c":1}`, nil); err != nil {
			t.Fatal(err)
		}
	}
	// a run of saves: the store knows what it wrote, however fresh
	burst := soundNameReads.Load()
	if _, err := st.SaveAs("obxd", "Pad 100", `{"c":1}`, nil); err != nil {
		t.Fatal(err)
	}
	if n := soundNameReads.Load() - burst; n > 1 {
		t.Fatalf("a Save As just after 100 others opened %d files", n)
	}
	os.Remove(filepath.Join(st.root, "obxd", "Pad 100.json"))
	dir := filepath.Join(st.root, "obxd")
	past := time.Now().Add(-time.Minute)
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		os.Chtimes(filepath.Join(dir, e.Name()), past, past)
	}
	st.List("obxd") // (read once, now that they have settled)

	before := soundNameReads.Load()
	list, err := st.List("obxd")
	if err != nil || len(list) != 100 || list[7].Name != "Pad 007" {
		t.Fatalf("the list: %d sounds, %v", len(list), err)
	}
	if n := soundNameReads.Load() - before; n != 0 {
		t.Fatalf("listing an unmoved folder opened %d files", n)
	}
	before = soundNameReads.Load()
	if got, err := st.SaveAs("obxd", "Pad 007", `{"c":2}`, nil); err != nil || got != "Pad 007 2" {
		t.Fatalf("Save As gave %q (%v)", got, err)
	}
	if n := soundNameReads.Load() - before; n > 1 {
		t.Fatalf("one Save As opened %d files", n)
	}

	// a Move renames a sound in its file: same file, new name, new time
	p := filepath.Join(dir, "Pad 003.json")
	os.WriteFile(p, []byte(`{"name":"Moved On","module":"obxd","version":1,"state":{"c":1}}`), 0o644)
	later := past.Add(30 * time.Second)
	os.Chtimes(p, later, later)
	// and another keeps its size, with only the time moved
	q := filepath.Join(dir, "Pad 004.json")
	raw, _ := os.ReadFile(q)
	os.WriteFile(q, bytes.Replace(raw, []byte("Pad 004"), []byte("Pad X04"), 1), 0o644)
	os.Chtimes(q, later, later)
	names := map[string]bool{}
	list, _ = st.List("obxd")
	for _, s := range list {
		names[s.Name] = true
	}
	if !names["Moved On"] || names["Pad 003"] || !names["Pad X04"] || names["Pad 004"] {
		t.Fatalf("a file rewritten elsewhere kept its old name in the list: %v", names)
	}
}
