package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// The player's files are banks of the instrument's list (a folder of another maker's presets each): their makers' tags are there before any
// is loaded, and a sound can be found by them.
func TestABankTellsItsTags(t *testing.T) {
	f := sextantLike()
	f.says, f.stays = true, true
	lib, d := bankRig(t, f)
	get, asked := lib.stub.get, 0
	lib.stub.get = func(k string) (string, bool) {
		if strings.HasPrefix(k, "bank_tags_") {
			if asked++; asked < 3 {
				return "wait", true
			}
			if k == "bank_tags_1" {
				return `[["Sounds|Bass|Synth Bass"],["Character|Dark","Not A Tag"]]`, true
			}
			return "[]", true
		}
		return get(k)
	}
	fv, pl, _ := lib.factory(d)
	was := len(f.asked)
	if itself, err := lib.surveyBanks(d, pl, fv.Banks); !itself || err != nil {
		t.Fatal(itself, err)
	}
	if !lib.askTold(d, fv.Banks, 5*time.Second) || lib.askTold(d, fv.Banks, time.Second) {
		t.Fatal("new once, and only once")
	}
	if len(f.asked) != was {
		t.Fatalf("asking set something: %v", f.asked[was:])
	}
	ix := lib.store.Index("sextant")
	if got := fmt.Sprint(tagsAll(lib.factoryTags("sextant", "Mallets", 1, "Kalimba Dust", ix))); !strings.Contains(got, "Character|Dark") || strings.Contains(got, "Not A Tag") {
		t.Fatalf("Kalimba Dust: %s", got)
	}
	v := lib.View(d)
	if got := v.told("Mallets", 0); len(got) != 1 || got[0] != "Sounds|Bass|Synth Bass" || v.told("Mallets", 5) != nil || v.told("Nowhere", 0) != nil {
		t.Fatalf("told: %v", got)
	}
}

// A file more in a folder moves every sound after it: favourites, recents and the player's tags go with their sound.
func TestWhatIsKeptGoesWithTheSound(t *testing.T) {
	ix := &soundIndex{Names: map[string]map[string]string{}, Tags: map[string][]string{}, NotTags: map[string][]string{}}
	k := shelfKey("", "1 BASS")
	ix.setNames(k, []string{"Alpha", "Boomer", "Cello", "Twice", "Twice", "Gone"})
	ref := func(bank string, i int, n string) soundRef {
		return soundRef{Source: "factory", Bank: bank, Index: i, Name: n}
	}
	ix.Favourites = []soundRef{ref("1 BASS", 1, "Boomer"), ref("1 BASS", 2, "Cello"), ref("2 LEAD", 1, "Other"), ref("1 BASS", 5, "Gone"), ref("1 BASS", 3, "Twice")}
	ix.Recent = []soundRef{ref("1 BASS", 0, "Alpha")}
	ix.Tags[factoryTagKey("1 BASS", 1)] = []string{"Character|Dark"}
	ix.Tags[factoryTagKey("1 BASS", 2)] = []string{"Character|Bright"}
	ix.NotTags[factoryTagKey("2 LEAD", 1)] = []string{"Character|Soft"}
	ix.setNames(k, []string{"Aaa", "Alpha", "Boomer", "Cello", "Twice", "Twice"})
	got := fmt.Sprint(ix.Favourites, ix.Recent, ix.Tags, ix.NotTags)
	want := fmt.Sprint([]soundRef{ref("1 BASS", 2, "Boomer"), ref("1 BASS", 3, "Cello"), ref("2 LEAD", 1, "Other"), ref("1 BASS", 5, "Gone"), ref("1 BASS", 3, "Twice")},
		[]soundRef{ref("1 BASS", 1, "Alpha")},
		map[string][]string{factoryTagKey("1 BASS", 2): {"Character|Dark"}, factoryTagKey("1 BASS", 3): {"Character|Bright"}},
		map[string][]string{factoryTagKey("2 LEAD", 1): {"Character|Soft"}})
	if got != want {
		t.Fatalf("\n got %s\nwant %s", got, want)
	}
}

// A sound chosen in the browser that is a file of the player's stays the one chosen; Save makes a preset of its name.
func TestAFileChosenInTheBrowserIsTheSound(t *testing.T) {
	f := sextantLike()
	f.stays = true
	lib, d := bankRig(t, f)
	get := lib.stub.get
	lib.stub.get = func(k string) (string, bool) {
		if k == "sound_opened" {
			return f.name + ".h2p", true
		}
		if k == "state" { // (which says what file it came from)
			st, ok := get(k)
			return strings.TrimSuffix(st, "}") + `,"opened":"` + f.name + `.h2p"}`, ok
		}
		return get(k)
	}
	r := soundRef{Source: "factory", Bank: "Mallets", Index: 2, Name: "Marimba Oak"}
	if err := lib.Keep(d, &r); err != nil {
		t.Fatal(err)
	}
	if v := lib.View(d); v.Current == nil || v.Current.Bank != "Mallets" || v.Current.Name != "Marimba Oak" {
		t.Fatalf("it is %+v", v.Current)
	}
	if q, err := lib.QuickSave(d, false); err != nil || q.How != "new" || q.Name != "Marimba Oak" {
		t.Fatalf("Save: %+v %v", q, err)
	}
	if q, err := lib.QuickSave(d, false); err != nil || q.How != "same" {
		t.Fatalf("Save again: %+v %v", q, err)
	}
	if err := lib.Keep(d, &r); err != nil {
		t.Fatal(err)
	}
	f.load(1, 3) // (and one the instrument opened by itself is another)
	if v := lib.View(d); v.Current != nil {
		t.Fatalf("still %+v", v.Current)
	}
}

// A damaged file loads nothing: the browser says why, and the sound before stays the device's.
func TestADamagedFileIsSaid(t *testing.T) {
	f := sextantLike()
	f.stays = true
	lib, d := bankRig(t, f)
	get, set, fault := lib.stub.get, lib.stub.set, ""
	lib.stub.get = func(k string) (string, bool) {
		if k == "load_error" {
			return fault, true
		}
		return get(k)
	}
	lib.stub.set = func(k, v string) {
		if k == "preset" {
			fault = "Not a preset"
			return
		}
		set(k, v)
	}
	if err := lib.load(d, soundRef{Source: "factory", Bank: "Mallets", Index: 2}, d.snd.gen); err == nil || err.Error() != "Not a preset" {
		t.Fatalf("said: %v", err)
	}
}

// An instrument names its own banks in its module.json: what is made of those is the player's to share, what is made of
// a folder of the player's stays with them.
func TestAnInstrumentNamesItsOwnBanks(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "module.json"), []byte(`{"own_banks":["Factory",""]}`), 0o644) //nolint:errcheck
	specs := []assetSpec{{Path: "diva", Extensions: []string{".h2p"}}}
	for bank, want := range map[string]bool{"Factory": true, "factory": true, "1 BASS": false, "": false} {
		if got := ownBank(dir, specs, "somesynth", bank); got != want {
			t.Errorf("%q: %v", bank, got)
		}
	}
	if ownBank("", specs, "somesynth", "Factory") {
		t.Error("nobody said so")
	}
	os.MkdirAll(filepath.Join(dir, "diva", "Factory"), 0o755) //nolint:errcheck
	if ownBank(dir, specs, "somesynth", "Factory") {
		t.Error("a folder of the player's has that name")
	}
}

// yoursRig: an instrument with a bank of its own ("Keys") and two folders of the player's
func yoursRig(t *testing.T) (*bankSynth, *soundLib, *device, *surface) {
	t.Helper()
	f := &bankSynth{stays: true, says: true, banks: []string{"Keys", "1 BASS", "Treasure"}, sounds: [][]string{
		{"Glass Piano", "Reed Room"}, {"Bass Nine", "Boomer", "Low"}, {"NTSC Pad"}}}
	f.load(0, 0)
	pl := presetList{List: "preset", Count: "preset_count", Name: "preset_name", Bulk: "preset_names", BankItems: "bank_list", BankSelect: "bank_select"}
	h := &Host{modulesDir: t.TempDir(), dataDir: t.TempDir()}
	h.mods = &modMgr{h: h}
	dir := filepath.Join(h.modulesDir, "sound_generators", "sextant")
	os.MkdirAll(dir, 0o755) //nolint:errcheck
	doc := `{"id":"sextant","name":"Sextant","version":"1.0.0","capabilities":{"component_type":"sound_generator"},"own_banks":["Keys"],"assets":[{"path":"diva","extensions":[".h2p"],"optional":true}]}`
	os.WriteFile(filepath.Join(dir, "module.json"), []byte(doc), 0o644) //nolint:errcheck
	os.WriteFile(filepath.Join(dir, "dsp.so"), nil, 0o755)              //nolint:errcheck
	lib := newSoundLib(h, filepath.Join(h.dataDir, "presets"))
	h.sounds = lib
	lib.stub = &soundStub{pl: pl, get: f.get, set: f.set}
	d := &device{c: &sclass{Class: &livedevice.Class{Name: "Sextant"}, module: "sextant"}}
	u := &surface{h: h}
	u.sb = &sbState{dev: d, source: srcFactory}
	return f, lib, d, u
}

func readAll(t *testing.T, lib *soundLib, d *device) {
	t.Helper()
	fv, _, _ := lib.factory(d)
	if _, err := lib.surveyBanks(d, lib.stub.pl, fv.Banks); err != nil {
		t.Fatal(err)
	}
}

func rowNames(rows []sbRow) string {
	var out []string
	for _, r := range rows {
		out = append(out, r.name)
	}
	return strings.Join(out, ",")
}

func bankNames(rows []bankRow) string {
	var out []string
	for _, r := range rows {
		out = append(out, fmt.Sprintf("%s %d", r.Name, r.Count))
	}
	return strings.Join(out, ",")
}

// The owner, 2026-12-28: "All imported presets should be inside folders of the user, not in factory." Factory is the
// instrument's own banks; the player's folders are under User, below what they saved, in the browser, the counts, the
// filter and the search.
func TestWhatWasBroughtInIsUnderUser(t *testing.T) {
	f, lib, d, u := yoursRig(t)
	readAll(t, lib, d)
	u.readSounds(true)
	sb := u.sb
	if sb.source != srcFactory || bankNames(sb.bankRows()) != "Keys 2" || rowNames(sb.rows()) != "Glass Piano,Reed Room" || sb.swCount(srcFactory) != 2 || sb.swCount(srcUser) != 4 {
		t.Fatalf("factory: source %d, banks %s, rows %s, counts %d %d", sb.source, bankNames(sb.bankRows()), rowNames(sb.rows()), sb.swCount(srcFactory), sb.swCount(srcUser))
	}
	u.sbBank(1) // (there is no other of the instrument's own)
	if sb.bankAt() != 0 || rowNames(sb.rows()) != "Glass Piano,Reed Room" {
		t.Fatalf("a step past the only bank: %d %s", sb.bankAt(), rowNames(sb.rows()))
	}
	sb.source, sb.cache, sb.all = srcUser, nil, nil
	if got := bankNames(sb.bankRows()); got != "SAVED 0,1 BASS 3,Treasure 1" || len(sb.rows()) != 0 {
		t.Fatalf("user: %s, rows %s", got, rowNames(sb.rows()))
	}
	was := len(f.asked)
	u.sbBank(1)
	rows := sb.rows()
	if rowNames(rows) != "Bass Nine,Boomer,Low" || rows[1].ref != (soundRef{Source: "factory", Bank: "1 BASS", Index: 1}) || len(f.asked) != was {
		t.Fatalf("a folder: %s %+v, asked %v", rowNames(rows), rows, f.asked[was:])
	}
	// a preset saved meanwhile puts rows above it: the folder stays the one that is open
	if _, err := lib.SaveAs(d, "Mine"); err != nil {
		t.Fatal(err)
	}
	lib.store.Update("sextant", func(ix *soundIndex) { ix.makeBank("Set A") }) //nolint:errcheck
	u.readSounds(false)
	if got := bankNames(sb.bankRows()); got != "SAVED 1,Set A 0,UNFILED 1,1 BASS 3,Treasure 1" || rowNames(sb.rows()) != "Bass Nine,Boomer,Low" {
		t.Fatalf("after a save: %s, rows %s", got, rowNames(sb.rows()))
	}
	// what is heard is of a folder: the browser opens on it, under User
	ref := rows[2].ref
	ref.Name = "Low"
	if err := lib.Keep(d, &ref); err != nil {
		t.Fatal(err)
	}
	u.sb = &sbState{dev: d, source: srcFactory}
	u.readSounds(true)
	sb = u.sb
	if r, ok := u.sbRow(sb); sb.source != srcUser || !ok || r.name != "Low" || sb.bankRows()[sb.bankAt()].Name != "1 BASS" {
		t.Fatalf("opened: source %d, row %+v", sb.source, r)
	}
	sb.source, sb.cache, sb.all = srcFactory, nil, nil
	if rowNames(sb.rows()) != "Glass Piano,Reed Room" || sb.bankAt() != 0 {
		t.Fatalf("Factory beside it: %s", rowNames(sb.rows()))
	}
	// the filter's Source, and a search through all
	sb.picks = map[string]string{"Source": "Source|Factory"}
	if got := rowNames(sb.rows()); got != "Glass Piano,Reed Room" {
		t.Fatalf("filter Factory: %s", got)
	}
	sb.picks = map[string]string{"Source": "Source|User"}
	if got := rowNames(sb.rows()); got != "Mine,Bass Nine,Boomer,Low,NTSC Pad" {
		t.Fatalf("filter User: %s", got)
	}
	sb.picks, sb.q = nil, "ntsc"
	if got := sb.rows(); len(got) != 1 || got[0].tag != "USER" {
		t.Fatalf("search: %+v", got)
	}
}

// The first time it is opened the folders have not been read yet: it opens on the folder of the sound all the same, and
// the cursor is on the sound as soon as the folder is there (it went to the first of the folder, 2026-12-28).
func TestTheCursorWaitsForItsFolder(t *testing.T) {
	f, lib, d, u := yoursRig(t)
	f.load(1, 2)
	u.readSounds(true)
	sb := u.sb
	if sb.source != srcUser || sb.bankRows()[sb.bankAt()].Name != "1 BASS" {
		t.Fatalf("opened on source %d, %s", sb.source, bankNames(sb.bankRows()))
	}
	readAll(t, lib, d)
	u.readSounds(false)
	if r, ok := u.sbRow(sb); !ok || r.name != "Low" {
		t.Fatalf("the cursor is on %+v (%v), rows %s", r, ok, rowNames(sb.rows()))
	}
}

// Where nobody can say which banks are the instrument's own, all stay under Factory, as they were.
func TestUnknownBanksStayInFactory(t *testing.T) {
	_, lib, d, _ := yoursRig(t)
	dir := filepath.Join(lib.h.modulesDir, "sound_generators", "sextant")
	banks := []bankRow{{Name: "A"}, {Name: "B"}}
	lib.markYours("nobody", lib.stub.pl, banks)
	if banks[0].Yours || banks[1].Yours {
		t.Fatal(banks)
	}
	os.Remove(filepath.Join(dir, "module.json")) //nolint:errcheck
	_ = d
}

// A sound whose name begins with a dot is saved, listed under that very name, and its index is left alone.
func TestANameThatBeginsWithADotIsNotHidden(t *testing.T) {
	st := &soundStore{root: t.TempDir()}
	for _, name := range []string{".cP      9", ".pung", "...", ". .", "A.B"} {
		got, err := st.SaveAs("free", name, `{"a":1}`, nil)
		if err != nil || got != name {
			t.Fatalf("%q saved as %q: %v", name, got, err)
		}
		if s, _, err := st.Read("free", name); err != nil || s != `{"a":1}` {
			t.Fatalf("%q read back: %q %v", name, s, err)
		}
	}
	if list, err := st.List("free"); err != nil || len(list) != 5 {
		t.Fatalf("listed: %+v %v", list, err)
	}
	if to, err := st.Rename("free", "A.B", ".C"); err != nil || to != ".C" {
		t.Fatal(to, err)
	}
	if list, _ := st.List("free"); len(list) != 5 {
		t.Fatalf("after a rename: %+v", list)
	}
}

// An instrument that makes a sound ready beside the one that plays (sound_loading): it is loaded when it is there, not
// before; a browse that has gone on does not wait for it.
func TestASoundThatIsMadeReadyIsWaitedFor(t *testing.T) {
	f := sextantLike()
	f.stays = true
	lib, d := bankRig(t, f)
	get, set, pending, asked := lib.stub.get, lib.stub.set, "", 0
	lib.stub.get = func(k string) (string, bool) {
		if k == "sound_loading" {
			if pending == "" {
				return "0", true
			}
			if asked++; asked == 4 {
				set("preset", pending)
				pending = ""
			}
			return "1", true
		}
		return get(k)
	}
	lib.stub.set = func(k, v string) {
		if k == "preset" {
			pending, asked = v, 0
			return
		}
		set(k, v)
	}
	r := soundRef{Source: "factory", Bank: "Mallets", Index: 2, Name: "Marimba Oak"}
	if err := lib.load(d, r, d.snd.gen); err != nil || f.name != "Marimba Oak" || d.snd.stand.name != "Marimba Oak" {
		t.Fatalf("%v: it has %q, Pung says %+v", err, f.name, d.snd.stand)
	}
	lib.stub.get = func(k string) (string, bool) {
		if k == "sound_loading" {
			d.snd.mu.Lock()
			d.snd.gen++ // (another browse meanwhile)
			d.snd.mu.Unlock()
			return "1", true
		}
		return get(k)
	}
	if err := lib.load(d, r, d.snd.gen); err != errNotLoaded {
		t.Fatalf("a browse that is over: %v", err)
	}
}

// A part of a sound takes a sound of the instrument's own list by its number: a file of the player's has a number of
// another list, and would come as another sound. It is refused, and nothing is put in.
func TestAPartTakesNoFileByItsNumber(t *testing.T) {
	f, lib, d, _ := yoursRig(t)
	readAll(t, lib, d)
	get := lib.stub.get
	lib.stub.get = func(k string) (string, bool) {
		if k == "sound_part" {
			return "ly_state|Layer B|take", true
		}
		return get(k)
	}
	was := len(f.asked)
	if err := lib.load(d, soundRef{Source: "factory", Bank: "1 BASS", Index: 1, Name: "Boomer"}, d.snd.gen); err != errPartFile {
		t.Fatalf("a file: %v", err)
	}
	if len(f.asked) != was {
		t.Fatalf("something was put in: %v", f.asked[was:])
	}
	if err := lib.load(d, soundRef{Source: "factory", Bank: "Keys", Index: 1, Name: "Reed Room"}, d.snd.gen); err != nil {
		t.Fatalf("one of its own: %v", err)
	}
	if got := f.asked[len(f.asked)-1]; got != "ly_state=factory:1" {
		t.Fatalf("put in as %q", got)
	}
}
