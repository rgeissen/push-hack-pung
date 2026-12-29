package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// bankSynth: an instrument in banks. stays: a bank chosen leaves its sound (Sextant 0.1.0); else the bank's first sound
// comes with it (every other one). says: it answers bank_sounds_<row>. mute: it names only the sound it has.
type bankSynth struct {
	banks             []string
	sounds            [][]string
	bank, at          int
	name              string
	stays, says, mute bool
	asked             []string // what was set
}

func (f *bankSynth) load(bank, at int) { f.bank, f.at, f.name = bank, at, f.sounds[bank][at] }

func (f *bankSynth) set(k, v string) {
	f.asked = append(f.asked, k+"="+v)
	n, _ := strconv.Atoi(v)
	switch k {
	case "preset":
		f.load(f.bank, n)
	case "bank_select":
		if f.stays {
			f.bank = n
		} else if n != f.bank {
			f.load(n, 0)
		}
	case "state":
		var s struct {
			B, P int
			N    string
		}
		json.Unmarshal([]byte(v), &s) //nolint:errcheck
		f.bank, f.at, f.name = s.B, s.P, s.N
	}
}

func (f *bankSynth) get(k string) (string, bool) {
	list := func(names []string) (string, bool) { raw, _ := json.Marshal(names); return string(raw), true }
	switch {
	case k == "preset":
		return fmt.Sprint(f.at), true
	case k == "preset_name":
		return f.name, true
	case k == "preset_count":
		return fmt.Sprint(len(f.sounds[f.bank])), true
	case k == "bank_list":
		return list(f.banks)
	case k == "bank_select":
		return fmt.Sprint(f.bank), true
	case k == "bank_name":
		return f.banks[f.bank], true
	case k == "state":
		return fmt.Sprintf(`{"B":%d,"P":%d,"N":%q}`, f.bank, f.at, f.name), true
	case f.mute:
	case k == "preset_names":
		return list(f.sounds[f.bank])
	case strings.HasPrefix(k, "preset_name_"):
		if i, err := strconv.Atoi(k[12:]); err == nil && i < len(f.sounds[f.bank]) {
			return f.sounds[f.bank][i], true
		}
	case strings.HasPrefix(k, "bank_sounds_") && f.says:
		if i, err := strconv.Atoi(k[12:]); err == nil && i < len(f.sounds) {
			return list(f.sounds[i])
		}
	}
	return "", false
}

func sextantLike() *bankSynth {
	f := &bankSynth{banks: []string{"Keys", "Mallets", "Plucks", "Motion", "Empty"}, sounds: [][]string{
		{"Glass Piano", "Reed Room", "Glass Grand", "Clav Wire", "Drawn Organ", "Night Suitcase"},
		{"Foundry Bell", "Kalimba Dust", "Marimba Oak", "Vibes at Nine", "Music Box", "Gamelan Court"},
		{"Nylon Thread", "Reed Harp", "Koto Stone", "Copper Pluck", "Harp of Light"},
		{"Tidal Engine", "Broken Satellite", "Pulse Garden", "Metal Breath"}, {}}}
	f.load(3, 0)
	return f
}

func bankRig(t *testing.T, f *bankSynth) (*soundLib, *device) {
	t.Helper()
	pl := presetList{List: "preset", Count: "preset_count", Name: "preset_name", Bulk: "preset_names", NameAt: "preset_name_%d",
		BankItems: "bank_list", BankSelect: "bank_select"}
	lib := newSoundLib(&Host{modulesDir: t.TempDir()}, t.TempDir())
	lib.stub = &soundStub{pl: pl, get: f.get, set: f.set}
	return lib, &device{c: &sclass{Class: &livedevice.Class{Name: "Sextant"}, module: "sextant"}}
}

func namesOf(f *factoryView) string {
	var out []string
	from, to := f.span()
	for i := from; i < to; i++ {
		n := f.Names[fmt.Sprint(i)]
		if n == "" {
			n = "-"
		}
		out = append(out, n)
	}
	return strings.Join(out, ",")
}

// The owner's pictures of 2026-12-22: Sextant, whose sound stays when another bank is chosen. Whatever is chosen and in
// whatever order, each bank shows its own sounds, all of them, and "Tidal Engine" is in Motion alone.
func TestABankShowsItsOwnSounds(t *testing.T) {
	for _, stays := range []bool{true, false} {
		for _, first := range []int{3, 0} { // (0: Live's Set gave the state back with another bank open than the sound's)
			if !stays && first == 0 {
				continue // (its bank and its sound are always one)
			}
			f := sextantLike()
			f.stays = stays
			f.bank = first
			lib, d := bankRig(t, f)
			for _, at := range []int{0, 2, 1, 3, 0, 2, 1} {
				if err := lib.SetBank(d, at); err != nil {
					t.Fatal(err)
				}
				fv, _, _ := lib.factory(d)
				if want := strings.Join(f.sounds[at], ","); namesOf(fv) != want {
					t.Fatalf("stays %v, first %d: bank %s shows %s, want %s", stays, first, f.banks[at], namesOf(fv), want)
				}
				if on := fv.Index >= 0; on != (!stays || at == 3) {
					t.Fatalf("stays %v, first %d: bank %s marks sound %d of it (%q is what is heard)", stays, first, f.banks[at], fv.Index, f.name)
				}
				if fv.Banks[at].Count != len(f.sounds[at]) {
					t.Fatalf("bank %s holds %d, want %d", f.banks[at], fv.Banks[at].Count, len(f.sounds[at]))
				}
			}
		}
	}
}

// What an older Pung filed in the wrong bank goes as soon as the instrument is asked.
func TestWrongNamesOfBeforeGo(t *testing.T) {
	f := sextantLike()
	f.stays, f.bank = true, 2
	lib, d := bankRig(t, f)
	lib.store.Update("sextant", func(ix *soundIndex) { //nolint:errcheck
		for i, n := range []string{"Tidal Engine", "Reed Room", "", "Metal Breath", "", "Night Suitcase"} {
			ix.learnName("|Plucks", i, n)
			ix.learnName("|Keys", i, n)
		}
	})
	fv, _, _ := lib.factory(d)
	if want := strings.Join(f.sounds[2], ","); namesOf(fv) != want {
		t.Fatalf("Plucks shows %s, want %s", namesOf(fv), want)
	}
	if n := len(lib.store.Index("sextant").Names["factory/|Plucks"]); n != 5 {
		t.Fatalf("%d names kept of a bank of 5", n)
	}
}

// Looking into a bank: nobody is asked, nothing heard changes, every bank says how many it holds, and the source how many
// there are in all.
func TestLookingIntoABankChangesNothing(t *testing.T) {
	f := sextantLike()
	f.says = true
	lib, d := bankRig(t, f)
	u := &surface{touched: -1, peekEnc: -1, vals: map[string]string{}, view: "sounds", h: lib.h}
	lib.h.sounds = lib
	u.sb = &sbState{dev: d, source: srcFactory}
	read := func() { u.readSounds(false) }
	u.readSounds(true)
	for i := 0; i < 200; i++ { // (the banks are read in the background)
		if fv, _, _ := lib.factory(d); fv.Total > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	read()
	sb := u.sb
	if got := sb.swCount(srcFactory); got != 21 {
		t.Fatalf("Factory says %d, want the 21 of all banks", got)
	}
	for i, b := range sb.bankRows() {
		if b.Count != len(f.sounds[i]) {
			t.Fatalf("%s says %d, want %d", b.Name, b.Count, len(f.sounds[i]))
		}
	}
	if sb.bankAt() != 3 || sb.cursor[srcFactory] != 0 {
		t.Fatalf("opened on bank %d, sound %d: want the one it has", sb.bankAt(), sb.cursor[srcFactory])
	}
	f.asked = nil
	for _, at := range []int{0, 1, 2, 4, 3} {
		u.mu.Lock()
		u.sbBank(at - sb.bankAt())
		u.mu.Unlock()
		read()
		var got []string
		for _, r := range sb.rows() {
			got = append(got, r.name)
			if r.ref.Bank != f.banks[at] {
				t.Fatalf("%s in %s is asked for from %s", r.name, f.banks[at], r.ref.Bank)
			}
		}
		if strings.Join(got, ",") != strings.Join(f.sounds[at], ",") || sb.bankAt() != at {
			t.Fatalf("%s shows %v (row %d)", f.banks[at], got, sb.bankAt())
		}
	}
	if len(f.asked) > 0 || f.name != "Tidal Engine" {
		t.Fatalf("looking set %v, and %q is heard", f.asked, f.name)
	}
	// a sound of another bank is loaded with its bank, and leaving brings the one from before back
	if err := lib.Open(d); err != nil {
		t.Fatal(err)
	}
	lib.Try(d, soundRef{Source: "factory", Bank: "Mallets", Index: 3})
	for i := 0; i < 200 && f.name != "Vibes at Nine"; i++ {
		time.Sleep(5 * time.Millisecond)
	}
	if f.name != "Vibes at Nine" {
		t.Fatalf("%q is heard, want Vibes at Nine", f.name)
	}
	for i := 0; i < 200; i++ {
		d.snd.mu.Lock()
		busy := d.snd.busy
		d.snd.mu.Unlock()
		if !busy {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	lib.Cancel(d)
	if f.name != "Tidal Engine" || f.bank != 3 {
		t.Fatalf("after leaving %q of %s is heard", f.name, f.banks[f.bank])
	}
	// a search goes through every bank, not the open one alone
	u.mu.Lock()
	u.sbBank(0 - sb.bankAt())
	sb.q = "koto"
	rows := sb.rows()
	u.mu.Unlock()
	if len(rows) != 1 || rows[0].name != "Koto Stone" || rows[0].ref.Bank != "Plucks" {
		t.Fatalf("a search for koto from Keys finds %+v", rows)
	}
}

// Opening another bank is not editing the sound, and where the instrument loads the bank's first sound with it, leaving
// brings back the one from before.
func TestABankIsNoEdit(t *testing.T) {
	f := sextantLike()
	f.stays = true
	lib, d := bankRig(t, f)
	lib.becomes(d, soundRef{Source: "factory", Bank: "Motion", Name: "Tidal Engine"})
	lib.SetBank(d, 1) //nolint:errcheck
	if lib.Edited(d) {
		t.Fatal("a bank looked into made the sound an edited one")
	}
	f = sextantLike()
	lib, d = bankRig(t, f)
	lib.Open(d)       //nolint:errcheck
	lib.SetBank(d, 1) //nolint:errcheck
	if f.name != "Foundry Bell" {
		t.Fatalf("%q", f.name)
	}
	lib.Cancel(d)
	if f.name != "Tidal Engine" {
		t.Fatalf("after leaving %q is heard", f.name)
	}
}

// A hidden instance reads every bank: with the instrument's own lists, by its number, and one that names only the sound
// it has is walked.
func TestSurveyReadsEveryBank(t *testing.T) {
	for _, mute := range []bool{false, true} {
		f := sextantLike()
		f.mute = mute
		_, d := bankRig(t, f)
		_ = d
		pl := presetList{List: "preset", Count: "preset_count", Name: "preset_name", Bulk: "preset_names", NameAt: "preset_name_%d",
			BankItems: "bank_list", BankSelect: "bank_select"}
		raw, _ := f.get("bank_list")
		f.sounds[4] = []string{"One"} // (an empty bank has no first sound to load)
		got, err := surveyWalk(scoutChain{set: f.set, get: f.get, pause: func(time.Duration) {}}, scoutJob{List: pl, Banks: parseBankRows(raw)})
		if err != nil {
			t.Fatal(err)
		}
		for i, s := range got {
			if s.Name != f.banks[i] || s.Count != len(f.sounds[i]) || strings.Join(s.Names, ",") != strings.Join(f.sounds[i], ",") {
				t.Fatalf("mute %v: bank %d read as %+v", mute, i, s)
			}
		}
		if len(got) != 5 {
			t.Fatalf("%d banks", len(got))
		}
	}
}

// One long list with categories: each says how many it holds, opens on its own sounds, and its sounds keep their numbers.
func TestACategoryIsAFolder(t *testing.T) {
	names := []string{"B1", "B2", "K1", "K2", "K3", "P1"}
	at := 3
	get := func(k string) (string, bool) {
		switch k {
		case "preset":
			return fmt.Sprint(at), true
		case "preset_count":
			return "6", true
		case "preset_name":
			return names[at], true
		case "preset_names":
			raw, _ := json.Marshal(names)
			return string(raw), true
		case "category_list":
			return `[{"index":0,"label":"Pads"},{"index":1,"label":"Basses"},{"index":2,"label":"Keys"}]`, true
		}
		return "", false
	}
	set := func(k, v string) {
		n, _ := strconv.Atoi(v)
		if k == "jump_to_category" {
			at = []int{5, 0, 2}[n]
		} else if k == "preset" {
			at = n
		}
	}
	lib, d := bankRig(t, sextantLike())
	pl := presetList{List: "preset", Count: "preset_count", Name: "preset_name", Bulk: "preset_names", BankItems: "category_list", BankSelect: "jump_to_category", Jump: true}
	lib.stub = &soundStub{pl: pl, get: get, set: set}
	raw, _ := get("category_list")
	was := at
	got, err := surveyWalk(scoutChain{set: set, get: get, pause: func(time.Duration) {}}, scoutJob{List: pl, Banks: parseBankRows(raw)})
	at = was
	if err != nil {
		t.Fatal(err)
	}
	lib.keepShelves("sextant", pl, got)
	lib.h.sounds = lib
	u := &surface{touched: -1, peekEnc: -1, vals: map[string]string{}, view: "sounds", h: lib.h}
	u.sb = &sbState{dev: d, source: srcFactory}
	u.readSounds(true)
	sb := u.sb
	if r, _ := u.sbRow(sb); len(sb.rows()) != 3 || r.name != "K2" || r.ref.Index != 3 || r.ref.Bank != "Keys" || sb.bankAt() != 2 {
		t.Fatalf("opened on %+v of %d, row %d", r, len(sb.rows()), sb.bankAt())
	}
	u.mu.Lock()
	u.sbBank(-1)
	u.mu.Unlock()
	at = 1 // (a sound of the category is heard: the list stays the category's)
	u.readSounds(false)
	if n := len(sb.rows()); n != 2 {
		t.Fatalf("Basses shows %d sounds once one of them is heard", n)
	}
	at = 3
	u.readSounds(false)
	if r, _ := u.sbRow(sb); len(sb.rows()) != 2 || r.name != "B1" || at != 3 || sb.swCount(srcFactory) != 6 || sb.bankRows()[1].Count != 2 {
		t.Fatalf("Basses: %+v of %d, the instrument at %d", r, len(sb.rows()), at)
	}
}

// An instrument that goes to another of its presets by itself (its own preset control, automation) takes the mark along: until 2026-12-26
// the list went on marking the one chosen last. Nothing else moves it: not a preset taken in late, not a bank looked into, not a name
// edited, and never away from a preset of the player's own.
func TestTheMarkGoesWithTheInstrument(t *testing.T) {
	is := func(d *device, what, bank, name string) {
		t.Helper()
		if c := d.snd.current; c == nil || c.Name != name || c.Bank != bank {
			t.Fatalf("%s: the mark is on %+v, want %s in %s", what, c, name, bank)
		}
	}
	look := func(lib *soundLib, d *device) { lib.glance(d) } // as the header does every two seconds
	f := sextantLike()
	lib, d := bankRig(t, f)
	// chosen in the list; the instrument is slow and still on the old one
	lib.becomes(d, soundRef{Source: "factory", Bank: "Motion", Index: 2, Name: "Pulse Garden"})
	look(lib, d)
	is(d, "taken in late", "Motion", "Pulse Garden")
	f.load(3, 2)
	look(lib, d)
	is(d, "there now", "Motion", "Pulse Garden")
	if lib.glance(d) {
		t.Error("nothing changed, and the whole list is read again")
	}
	// its own control
	f.load(3, 1)
	look(lib, d)
	is(d, "by its own control", "Motion", "Broken Satellite")
	if lib.Edited(d) {
		t.Error("gone to another preset, and it is called edited")
	}
	// another bank, the same number
	f.load(1, 1)
	look(lib, d)
	is(d, "another bank by itself", "Mallets", "Kalimba Dust")
	// opened after a change nobody looked at
	f.load(0, 3)
	if err := lib.Open(d); err != nil {
		t.Fatal(err)
	}
	is(d, "as the list opens", "Keys", "Clav Wire")
	// a bank looked into brings its first preset; Cancel, and the mark was never away
	lib.SetBank(d, 2) //nolint:errcheck
	lib.View(d)
	is(d, "a bank looked into", "Keys", "Clav Wire")
	lib.Cancel(d)
	look(lib, d)
	look(lib, d)
	is(d, "after Cancel", "Keys", "Clav Wire")
	// its name edited: an edit, not another preset
	f.name = "My Wire"
	look(lib, d)
	is(d, "a name edited", "Keys", "Clav Wire")
	// the player's own preset stays
	lib.becomes(d, soundRef{Source: "user", Name: "Fat Brass"})
	look(lib, d)
	f.load(3, 0)
	look(lib, d)
	is(d, "the player's own", "", "Fat Brass")
}

// The look every two seconds comes with every view of an instrument, a front panel's too, which has no header to ask with.
func TestEveryViewLooksWhereTheInstrumentIs(t *testing.T) {
	f := sextantLike()
	lib, d := bankRig(t, f)
	lib.becomes(d, soundRef{Source: "factory", Bank: "Motion", Index: 0, Name: "Tidal Engine"})
	for _, look := range []string{lookStrip, lookPush} {
		u := segView(t, segScreen) // a front panel
		u.h.sounds, u.win, u.look = lib, d, look
		at := func(i int, name string) {
			t.Helper()
			f.load(3, i)
			u.glancedAt = time.Time{}
			for n := 0; n < 100; n++ {
				u.mu.Lock()
				u.drawChain(newFrame(), -60)
				u.mu.Unlock()
				d.snd.mu.Lock()
				c, stood := d.snd.current, d.snd.stood
				d.snd.mu.Unlock()
				if stood && c.Name == name {
					return
				}
				time.Sleep(10 * time.Millisecond)
				u.mu.Lock()
				u.glancedAt = time.Time{}
				u.mu.Unlock()
			}
			t.Fatalf("on a panel, look %q: the mark is on %q, the instrument on %q", look, d.snd.current.Name, name)
		}
		at(0, "Tidal Engine")
		at(2, "Pulse Garden")
		at(0, "Tidal Engine")
	}
}
