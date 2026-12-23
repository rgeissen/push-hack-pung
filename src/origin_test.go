package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// A sound leans on a file of its player's where it names one among those its instrument takes: under the
// instrument's folder for them, or by a bare name of their kind. The instrument's own files and those carried in
// from the network are neither.
func TestASoundThatUsesAFileOfItsPlayers(t *testing.T) {
	vivace := []assetSpec{{Path: "presets", Extensions: []string{".vital"}, Optional: true}}
	sf2 := []assetSpec{{Path: "soundfonts", Extensions: []string{".sf2"}, Optional: true}}
	nam := []assetSpec{{Path: ".", Extensions: []string{".nam", ".wav"}, Optional: true}}
	sampler := []assetSpec{{Path: "Samples", Optional: true}}
	clap := []assetSpec{{Path: "plugins", Extensions: []string{".clap"}, Optional: true}}
	cases := []struct {
		what  string
		specs []assetSpec
		state string
		want  bool
	}{
		{"Vivace, a sound of the player's own bank file", vivace, `{"v":2,"file":"presets/Bought Bank/Lead 4.vital","edits":{}}`, true},
		{"Vivace, its own factory sound", vivace, `{"v":2,"file":"factory/Init.vital","edits":{"volume":0.5}}`, false},
		{"Vivace, a sound carried in from the network", vivace, `{"v":2,"file":"carried/Alan Yu Vol. 1/Rhodeland.vital"}`, false},
		{"Vivace, a table taken from a bank file of the player's", vivace, `{"v":2,"file":"factory/Init.vital","tables":[["From Presets","Saw|presets/Mine/x.vital|0"]]}`, true},
		{"Vivace, the sound it carries names its old place inside, which is no file to lean on", vivace, `{"v":2,"file":"carried/a/b.vital","sound":{"comments":"from presets/Bank/b.vital"}}`, false},
		{"a soundfont by its bare name", sf2, `{"soundfont":"Grand.sf2","program":3}`, true},
		{"a soundfont by its whole path", sf2, `{"file":"/data/UserData/schwung/modules/sound_generators/sf2/soundfonts/Grand.sf2"}`, true},
		{"an instrument whose own folder takes the files", nam, `{"model":"models/Fender.nam"}`, true},
		{"a sampler, a sample under its folder", sampler, `{"pad1":"Samples/Kicks/808.wav"}`, true},
		{"a sampler, parameters alone", sampler, `{"attack":0.2,"name":"Soft"}`, false},
		{"an instrument that takes no files", nil, `{"file":"presets/x.vital"}`, false},
		{"a folder of program files is not the player's sounds", clap, `{"plugin":"plugins/x.clap"}`, false},
		{"a state that is no document", vivace, `"F0 43 00 09 20 00"`, false},
		{"a state kept as text that is a document", sf2, `"{\"soundfont\":\"Grand.sf2\"}"`, true},
	}
	for _, c := range cases {
		if got := stateLeans(c.specs, []byte(c.state)); got != c.want {
			t.Errorf("%s: leans %v, want %v", c.what, got, c.want)
		}
	}
}

// What is offered to other players, by where a preset came from: saved in Pung on one of the player's own
// deployments, yes; anything brought in, no; what is built on the network, yes; and what a Pung of before the rule
// saved, as it was.
func TestOnlyWhatWasCreatedWithTheNetworkIsOffered(t *testing.T) {
	h := &Host{dataDir: t.TempDir()}
	h.sounds = newSoundLib(h, filepath.Join(h.dataDir, "presets"))
	since := h.originSince()
	if _, err := h.sounds.store.SaveAs("free", "Old", `{"a":1}`, &pungMeta{Created: since.Add(-48 * time.Hour).Format(time.RFC3339)}); err != nil {
		t.Fatal(err)
	}
	old := heldSound("free", stateHash(`{"a":1}`))
	if again := h.originSince(); !again.Equal(since) {
		t.Fatalf("the day the rule was learned moved: %v then %v", since, again)
	}
	if raw, err := os.ReadFile(filepath.Join(h.dataDir, "origin-since")); err != nil || len(raw) < 20 {
		t.Fatalf("the day the rule was learned is not kept: %v %q", err, raw)
	}
	me := h.originID()
	if !h.ownDeployment(me) || h.ownDeployment("somebody-else") || h.ownDeployment("") {
		t.Fatal("which deployment is this player's")
	}
	before := since.Add(-48 * time.Hour).Format(time.RFC3339)
	after := since.Add(time.Hour).Format(time.RFC3339)
	cases := []struct {
		what string
		f    originFacts
		want string
	}{
		{"saved here", originFacts{MadeBy: me, Created: after}, ""},
		{"saved on a Pung that is not this player's (another's file, brought in)", originFacts{MadeBy: "somebody-else", Created: after}, homeOther},
		{"a file with no word at all", originFacts{}, homeFile},
		{"saved by a Pung before the rule, and here since", originFacts{Created: before, Sum: old}, ""},
		{"saved by a Pung before the rule, and copied in later", originFacts{Created: before, Sum: heldSound("free", "another")}, homeFile},
		{"saved by an older Pung after this one learned the rule", originFacts{Created: after}, homeOlder},
		{"brought in, whatever else it says", originFacts{MadeBy: me, Home: homeFile}, homeFile},
		{"saved here from a bank of the player's files", originFacts{MadeBy: me, Home: homeBank}, homeBank},
		{"saved here, using a sample of the player's", originFacts{MadeBy: me, Home: homeLeans}, homeLeans},
		{"built on something taken from the network", originFacts{Net: true}, ""},
	}
	for _, c := range cases {
		if got := h.staysHome(c.f, since.Add(time.Minute)); got != c.want {
			t.Errorf("%s: %q, want %q", c.what, got, c.want)
		}
		if c.want != "" && homeWords[c.want] == "" {
			t.Errorf("%s: the library has no words for %q", c.what, c.want)
		}
	}
}

// A preset file brought into the library is marked so, a player's own backup is not, and a copy of something from
// the network stays what it was.
func TestAFileBroughtInIsMarked(t *testing.T) {
	h := &Host{dataDir: t.TempDir()}
	me := h.originID()
	if m := h.broughtIn(nil); m.Brought != homeFile {
		t.Errorf("a bare file: %+v", m)
	}
	theirs := &pungMeta{Created: "2026-01-01T00:00:00Z", Made: &soundMade{By: "another-players-pung"}, Tags: []string{"Sounds|Bass"}}
	if m := h.broughtIn(theirs); m.Brought != homeFile || m.Made != nil || len(m.Tags) != 1 {
		t.Errorf("another player's exported preset: %+v", m)
	}
	if theirs.Made == nil {
		t.Error("the file's own record was changed in place")
	}
	mine := &pungMeta{Made: &soundMade{By: me}}
	if m := h.broughtIn(mine); m.Brought != "" || m.Made == nil {
		t.Errorf("the player's own backup, back again: %+v", m)
	}
	taken := &pungMeta{From: &soundRef{Source: "network", Name: "x"}, TakenID: "abc", TakenState: "def"}
	if m := h.broughtIn(taken); m.Brought != "" || m.TakenID != "abc" {
		t.Errorf("a copy of something from the network: %+v", m)
	}
}

// One player's library with every kind of preset in it, and what a stranger is offered of it: what was saved in
// Pung, and nothing that was brought in - a file dropped into the folder, another player's exported preset, a
// sound saved from a brought-in one, a sound that leans on a file. Among the player's own deployments the folder
// is the folder: every one of them is there (ownFolders).
func TestALibraryOffersWhatItsPlayerMade(t *testing.T) {
	netWorld(t)
	a := newDep(t, "Ada", true)
	joinNetwork(t, a, "Ada", bothKinds())
	netSounds(a)
	st := a.h.sounds.store
	save := func(name, state string, meta *pungMeta) {
		t.Helper()
		if _, err := st.SaveAs("free", name, state, meta); err != nil {
			t.Fatal(err)
		}
	}
	save("Made Here", `{"cutoff":0.5}`, madeMeta(a))
	save("Dropped In", `{"cutoff":0.6}`, nil)                                                     // a file from outside: no word
	save("Imported", `{"cutoff":0.7}`, a.h.broughtIn(&pungMeta{Made: &soundMade{By: "another"}})) // another player's, through the page
	// saved in Pung from the imported one: where it came from goes with it
	from := &soundRef{Source: "user", Name: "Imported"}
	m := madeMeta(a)
	m.From = from
	m.Brought, m.OnNet = a.h.lineage("free", from)
	if m.Brought != homeFrom {
		t.Fatalf("a sound saved from a brought-in one: brought %q", m.Brought)
	}
	save("Tweaked Import", `{"cutoff":0.71}`, m)
	// saved in Pung from one of the player's own: nothing to inherit
	from2 := &soundRef{Source: "user", Name: "Made Here"}
	m2 := madeMeta(a)
	m2.From = from2
	if m2.Brought, m2.OnNet = a.h.lineage("free", from2); m2.Brought != "" {
		t.Fatalf("a sound saved from the player's own: brought %q", m2.Brought)
	}
	save("Second Of Mine", `{"cutoff":0.52}`, m2)
	// built on something taken from the network and changed since: the network's all along
	save("Network Tweak", `{"cutoff":0.9}`, &pungMeta{From: &soundRef{Source: "network", Name: "x"}, TakenState: "another-sound", TakenID: "0000"})
	a.h.netw.scanLibrary()

	got := map[string]bool{}
	for _, it := range a.h.netw.library().items("preset") {
		got[it.Name] = true
	}
	for _, want := range []string{"Made Here", "Second Of Mine", "Network Tweak"} {
		if !got[want] {
			t.Errorf("%q is not offered: it was created with the network", want)
		}
	}
	for _, not := range []string{"Dropped In", "Imported", "Tweaked Import"} {
		if got[not] {
			t.Errorf("%q is offered to other players: it was brought in", not)
		}
	}
	// the player's own deployments get all of them: the circle goes by the folder, not by this rule
	folders := a.pl.sync.sharedFolders()
	own, ok := folders[ownPresets+"/free"]
	if !ok {
		t.Fatalf("the player's presets are not among what their own deployments share: %v", folders)
	}
	ents, _ := os.ReadDir(own.Dir)
	if len(ents) != 6 {
		t.Errorf("the folder the player's own deployments share holds %d presets, want all 6", len(ents))
	}
	// a seeder offers what it holds: brought in for its maker, with their word
	if _, err := a.h.settings.update([]byte(`{"net_seed":true}`)); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Minute) // (the folder moved: it is read anew)
	os.Chtimes(own.Dir, later, later)    //nolint:errcheck
	a.h.netw.scanLibrary()
	seeded := map[string]bool{}
	for _, it := range a.h.netw.library().items("preset") {
		seeded[it.Name] = true
	}
	if !seeded["Dropped In"] {
		t.Errorf("pung.live's seeder does not offer what it holds: %v", seeded)
	}
}

// A stack says where it came from as a preset does: the deployment that kept it, when, and whether a device in it
// was loaded from what was brought in or leans on a file of its player's - of either shape, one device's patch or
// a whole project's.
func TestAStacksOrigin(t *testing.T) {
	specs := func(module string) []assetSpec {
		if module == "sf2" {
			return []assetSpec{{Path: "soundfonts", Extensions: []string{".sf2"}, Optional: true}}
		}
		return nil
	}
	for _, c := range []struct {
		what, raw, by, home string
	}{
		{"a device's patch, kept here", `{"pung_stack":1,"name":"a","made_on":{"kind":"mac","by":"me"},"taken":"2026-12-13T10:00:00Z","modules":[{"role":"synth","id":"braids","state":{"a":1}}]}`, "me", ""},
		{"a patch whose sound was loaded from what was brought in", `{"pung_stack":1,"name":"a","made_on":{"by":"me"},"brought":"from","modules":[{"role":"synth","id":"braids"}]}`, "me", homeFrom},
		{"a patch whose instrument plays a file of the player's", `{"pung_stack":1,"name":"a","made_on":{"by":"me"},"modules":[{"role":"synth","id":"sf2","state":{"soundfont":"Grand.sf2"}}]}`, "me", homeLeans},
		{"a project, one device of it brought in", `{"pung_stack":2,"made_on":{"by":"me"},"modules":[{"module":"braids","patch":{"modules":[{"id":"braids"}]}},{"module":"obxd","patch":{"brought":"bank","modules":[{"id":"obxd"}]}}]}`, "me", homeBank},
		{"a project, an effect of it leaning on a file", `{"pung_stack":2,"made_on":{"by":"me"},"modules":[{"module":"braids","patch":{"modules":[{"id":"braids","state":{"x":1}},{"id":"sf2","state":"{\"file\":\"soundfonts/x.sf2\"}"}]}}]}`, "me", homeLeans},
		{"a stack from a Pung of before the rule", `{"pung_stack":1,"name":"a","made_on":{"kind":"push"},"taken":"2026-11-01T10:00:00Z","modules":[]}`, "", ""},
	} {
		f := factsOfStack([]byte(c.raw), specs)
		if f.MadeBy != c.by || f.Home != c.home {
			t.Errorf("%s: made by %q, stays home %q; want %q, %q", c.what, f.MadeBy, f.Home, c.by, c.home)
		}
	}
}

// The network is offered a stack kept in Pung on one of its player's deployments, and none that came as a file, was
// kept on somebody else's Pung, or holds a sound that was brought in.
func TestAStackIsOfferedOnlyWhereItWasMadeWithTheNetwork(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", bothKinds())
	dir := filepath.Join(a.h.dataDir, "stacks")
	os.MkdirAll(dir, 0o755) //nolint:errcheck
	now := time.Now().UTC().Format(time.RFC3339)
	put := func(name string, doc map[string]any) {
		doc["pung_stack"], doc["name"] = 1, name
		doc["modules"] = []map[string]any{{"role": "synth", "id": "free"}}
		raw, _ := json.Marshal(doc)
		if err := os.WriteFile(filepath.Join(dir, name+".json"), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("Kept Here", map[string]any{"made_on": a.h.madeOnHere("a"), "taken": now})
	put("A File", map[string]any{})
	put("A Friend's", map[string]any{"made_on": map[string]string{"kind": "push", "by": "somebody-else"}, "taken": now})
	put("On A Bought Sound", map[string]any{"made_on": a.h.madeOnHere("a"), "taken": now, "brought": homeFrom})
	put("From Before", map[string]any{"made_on": map[string]string{"kind": "push"}, "taken": "2026-11-01T10:00:00Z"})
	time.Sleep(dirSettled + 100*time.Millisecond)
	a.h.netw.scanLibrary()
	var got []string
	for _, it := range a.h.netw.library().items("stack") {
		got = append(got, it.Name)
	}
	sort.Strings(got)
	if strings.Join(got, "|") != "From Before|Kept Here" {
		t.Fatalf("the network is offered %v, want the stack kept here and the one from before the rule", got)
	}
	// and the Stacks list says the same of each, with the reason in a stack's own words
	for name, want := range map[string][2]string{
		"Kept Here": {"shared", ""}, "From Before": {"shared", ""},
		"A File":            {"home", stackHomeWords[homeFile]},
		"A Friend's":        {"home", stackHomeWords[homeOther]},
		"On A Bought Sound": {"home", stackHomeWords[homeFrom]},
	} {
		share, why := a.h.stackShare(filepath.Join(dir, name+".json"))
		if share != want[0] || !strings.Contains(why, want[1]) {
			t.Errorf("%s: the list says %q (%s), want %q", name, share, why, want[0])
		}
	}
	if _, err := a.h.settings.update([]byte(`{"share_stacks":false}`)); err != nil {
		t.Fatal(err)
	}
	if share, _ := a.h.stackShare(filepath.Join(dir, "Kept Here.json")); share != "can" {
		t.Errorf("with no stacks shared, a stack kept here: %q", share)
	}
}

// The library's list says of each preset whether other players are offered it, and why not: what was made with the
// network is shared (or would be, while its player shares none), what was brought in stays with its player, and a
// copy taken as it came is its maker's.
func TestTheListSaysWhatIsShared(t *testing.T) {
	netWorld(t)
	a := newDep(t, "A", true)
	joinNetwork(t, a, "Alex", bothKinds())
	givePreset(t, a, "free", "Made Here")
	ownFile(t, a, "presets/free/Dropped In.json", `{"name":"Dropped In","module":"free","version":1,"state":{"a":1}}`, 0)
	brought, _ := json.Marshal(map[string]any{"name": "On A Bought One", "module": "free", "version": 1, "state": map[string]any{"a": 2},
		"pung": &pungMeta{Made: a.h.madeHere(), Brought: homeFrom}})
	ownFile(t, a, "presets/free/On A Bought One.json", string(brought), 0)
	moduleWritesItsPresets(t, a, "free", time.Now().Add(-time.Hour), map[string]string{"Factory Pad": factoryPad})
	said := func() map[string][2]string {
		out := map[string][2]string{}
		for _, m := range a.h.sounds.Library() {
			for _, u := range m.User {
				out[u.Name] = [2]string{u.Share, u.ShareWhy}
			}
		}
		return out
	}
	got := said()
	if got["Made Here"][0] != "shared" {
		t.Errorf("a preset saved here, with presets shared: %q", got["Made Here"])
	}
	if got["Dropped In"][0] != "home" || !strings.Contains(got["Dropped In"][1], homeWords[homeFile]) {
		t.Errorf("a file put into the folder: %q", got["Dropped In"])
	}
	if got["On A Bought One"][0] != "home" || !strings.Contains(got["On A Bought One"][1], homeWords[homeFrom]) {
		t.Errorf("a preset saved from one that was brought in: %q", got["On A Bought One"])
	}
	if got["Factory Pad"][0] != "" {
		t.Errorf("a preset its instrument wrote there itself: %q, want nothing said", got["Factory Pad"])
	}
	// the list agrees with what the network is offered
	a.h.netw.scanLibrary()
	var offered []string
	for _, it := range a.h.netw.library().items("preset") {
		offered = append(offered, it.Name)
	}
	if strings.Join(offered, "|") != "Made Here" {
		t.Errorf("the network is offered %v", offered)
	}
	// the player shares no presets: what was made is not shared, and says it could be
	if _, err := a.h.settings.update([]byte(`{"share_presets":false}`)); err != nil {
		t.Fatal(err)
	}
	if got = said(); got["Made Here"][0] != "can" || got["Dropped In"][0] != "home" {
		t.Errorf("with no presets shared: %q, %q", got["Made Here"], got["Dropped In"])
	}
}

// A STACK DOES NOT SAY ITS MACHINE'S NAME. A stack goes to other players as the bytes of its file, and a computer is
// named after its owner more often than not: until 2026-12-15 a shared stack carried its maker's host name to
// everybody who took it.
func TestAStackDoesNotSayItsMachinesName(t *testing.T) {
	netWorld(t)
	d := newDep(t, "A", true)
	const host = "Annas-MacBook-Air.local"
	m := d.h.madeOnHere(host)
	raw, _ := json.Marshal(m)
	if strings.Contains(string(raw), "Anna") || m["name"] != "" {
		t.Fatalf("a stack made here says %s", raw)
	}
	// and what the offer goes by is still there: which deployment made it, of what kind, with which Pung
	if m["by"] != d.h.originID() || m["kind"] == "" || m["pung"] == "" {
		t.Fatalf("a stack made here says %s", raw)
	}
	other := newDep(t, "B", true)
	if !d.h.stackMadeHere(m) || other.h.stackMadeHere(m) {
		t.Fatal("a stack made here is not told from one made elsewhere any more")
	}
	// a stack from before it named its deployment goes by kind and machine, as it did
	host0, _ := os.Hostname()
	if old := map[string]string{"kind": here.Kind, "name": host0}; host0 != "" && !d.h.stackMadeHere(old) {
		t.Fatal("a stack kept by an older Pung on this machine is no longer made here")
	}
}

// ---- the gaps of 2026-12-22 (the owner: "we must not allow imported presets to enter the global network") --------

// ownBankWorld: a player with Sextant and Dexed-like instruments that take files of their player's, and one that takes
// none, and a device of each. at: where the device's instrument says it stands.
func ownBankWorld(t *testing.T) (h *Host, dir string, dev func(module string) *device, at func(bank string, n int)) {
	t.Helper()
	h = &Host{dataDir: t.TempDir(), modulesDir: t.TempDir()}
	h.sounds = newSoundLib(h, filepath.Join(h.dataDir, "presets"))
	h.mods = &modMgr{h: h}
	for id, assets := range map[string]string{"sextant": `,"assets":[{"path":"banks","extensions":[".syx"],"optional":true}]`, "braids": ""} {
		d := filepath.Join(h.modulesDir, "sound_generators", id)
		os.MkdirAll(filepath.Join(d, "banks"), 0o755) //nolint:errcheck
		doc := `{"id":"` + id + `","name":"` + id + `","version":"1.0.0","capabilities":{"component_type":"sound_generator"}` + assets + `}`
		if err := os.WriteFile(filepath.Join(d, "module.json"), []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(d, "dsp.so"), nil, 0o755) //nolint:errcheck
	}
	dir = filepath.Join(h.modulesDir, "sound_generators", "sextant")
	if h.moduleDir("sextant") == "" || !takesFiles(h.playerSpecs("sextant")) {
		t.Fatalf("the test's instrument is not seen: %q %v", h.moduleDir("sextant"), h.playerSpecs("sextant"))
	}
	bank, place := "", ""
	was := soundPlace
	soundPlace = func(*soundLib, *device) (string, string) { return bank, place }
	t.Cleanup(func() { soundPlace = was })
	at = func(b string, n int) {
		if bank, place = b, ""; b != "" {
			place = b + "|" + string(rune('0'+n))
		}
	}
	dev = func(module string) *device {
		return &device{c: &sclass{Class: &livedevice.Class{Name: module}, module: module}, s: &Slot{}}
	}
	return
}

// loaded: Pung's list loaded that sound into the device (soundLib.becomes, without an instrument to read)
func loaded(h *Host, d *device, r soundRef) {
	l := &soundLineage{}
	l.Brought, l.Net = h.lineage(d.c.module, &r)
	_, l.At = soundPlace(h.sounds, d)
	d.snd.current, d.snd.lineage = &r, l
}

func wantLineage(t *testing.T, h *Host, d *device, what, want string, net bool) {
	t.Helper()
	if got, onNet := h.deviceLineage(d); got != want || onNet != net {
		t.Errorf("%s: stays home for %q, on the network %v; want %q, %v", what, got, onNet, want, net)
	}
}

// A sound Pung did not load itself is not taken for the player's own: an instrument's own controls reach the files
// of its player's too. One made from nothing still is, and so is everything on an instrument with no such file.
func TestASoundOfUnknownOriginStaysHome(t *testing.T) {
	h, dir, dev, at := ownBankWorld(t)
	d := dev("sextant")
	at("Keys", 0)
	wantLineage(t, h, d, "a new device, no file of the player's in the instrument", "", false)
	at("", 0)
	wantLineage(t, h, d, "the same, and it does not say where it stands", "", false)

	if err := os.WriteFile(filepath.Join(dir, "banks", "Bought.syx"), []byte("bought"), 0o644); err != nil {
		t.Fatal(err)
	}
	at("Keys", 0)
	wantLineage(t, h, d, "a new device beside a file of the player's: its own bank", "", false)
	at("Bought", 3)
	wantLineage(t, h, d, "the player's bank, picked with the instrument's own control", homeBank, false)
	at("", 0)
	wantLineage(t, h, d, "nobody can say", homeUnknown, false)
	wantLineage(t, h, dev("braids"), "an instrument that takes no files", "", false)

	// Pung loaded one of the instrument's own, and the instrument's own control went on to the player's bank
	at("Keys", 1)
	loaded(h, d, soundRef{Source: "factory", Bank: "Keys", Index: 1})
	wantLineage(t, h, d, "one of its own, where Pung left it", "", false)
	at("Bought", 1)
	wantLineage(t, h, d, "gone on to the player's bank", homeBank, false)
	d.snd.lineage = nil // (a Set from a Pung that noted no place)
	wantLineage(t, h, d, "the same, from an older Set", homeBank, false)

	// saved while a brought-in sound is being tried
	if _, err := h.sounds.store.SaveAs("sextant", "Import", `{"p":1}`, h.broughtIn(nil)); err != nil {
		t.Fatal(err)
	}
	at("Keys", 1)
	loaded(h, d, soundRef{Source: "factory", Bank: "Keys", Index: 1})
	d.snd.browsing, d.snd.applied = true, &soundRef{Source: "user", Name: "Import"}
	wantLineage(t, h, d, "saved while an import is tried", homeFrom, false)
}

// What a sound was is not forgotten with its preset: deleted while it is loaded, and through the state Live keeps.
func TestADeletedPresetsOriginIsKept(t *testing.T) {
	h, _, dev, at := ownBankWorld(t)
	at("Keys", 0)
	for _, c := range []struct {
		name string
		meta *pungMeta
		want string
		net  bool
	}{
		{"Import", h.broughtIn(nil), homeFrom, false},
		{"Taken", &pungMeta{From: &soundRef{Source: "network", Name: "x"}, TakenID: "0000"}, "", true},
		{"Mine", &pungMeta{Made: h.madeHere()}, "", false},
	} {
		if _, err := h.sounds.store.SaveAs("braids", c.name, `{"name":"`+c.name+`"}`, c.meta); err != nil {
			t.Fatal(err)
		}
		d := dev("braids")
		loaded(h, d, soundRef{Source: "user", Name: c.name})
		wantLineage(t, h, d, c.name+", loaded", c.want, c.net)
		if err := h.sounds.Delete(d, c.name); err != nil {
			t.Fatal(err)
		}
		if d.snd.current != nil {
			t.Fatal("the deleted preset is still the device's")
		}
		wantLineage(t, h, d, c.name+", deleted while loaded", c.want, c.net)

		// Live keeps the state, and gives it to a new device
		raw, _ := json.Marshal(d.stateDoc(json.RawMessage(`{"synth":{"module":"braids"}}`)))
		var doc struct {
			Origin *soundLineage `json:"sound_origin"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		again := dev("braids")
		again.snd.lineage = doc.Origin
		wantLineage(t, h, again, c.name+", in a Set opened again", c.want, c.net)
	}
	// named by a Set, and on this Pung no preset of that name
	d := dev("braids")
	d.snd.current = &soundRef{Source: "user", Name: "Elsewhere"}
	wantLineage(t, h, d, "a preset this Pung never had", homeUnknown, false)
	d.snd.lineage = &soundLineage{At: "x"}
	wantLineage(t, h, d, "the same, its origin noted in the Set", "", false)
}

// An old preset counts as its player's where it was here when Pung took stock, and not where it is copied in later;
// and another player's, dropped into the folder, is not this player's for being saved under another name.
func TestAnOldPresetCopiedInLaterStaysHome(t *testing.T) {
	h, _, _, _ := ownBankWorld(t)
	st := h.sounds.store
	old := func() *pungMeta { return &pungMeta{Created: h.originSince().Add(-time.Hour * 24).Format(time.RFC3339)} }
	save := func(name, state string, m *pungMeta) {
		t.Helper()
		if _, err := st.SaveAs("braids", name, state, m); err != nil {
			t.Fatal(err)
		}
	}
	why := func(name string) string {
		t.Helper()
		state, meta, err := st.Read("braids", name)
		if err != nil {
			t.Fatal(err)
		}
		return h.staysHome(factsOfPreset("braids", nil, meta, []byte(state)), time.Now())
	}
	save("Here Before", `{"a":1}`, old())
	stacks := filepath.Join(h.dataDir, "stacks")
	os.MkdirAll(stacks, 0o755) //nolint:errcheck
	stack := func(name, id string) []byte {
		return []byte(`{"pung_stack":1,"name":"` + name + `","made_on":{"kind":"push"},"taken":"2026-11-01T10:00:00Z","modules":[{"role":"synth","id":"` + id + `"}]}`)
	}
	os.WriteFile(filepath.Join(stacks, "a.json"), stack("a", "braids"), 0o644) //nolint:errcheck
	h.originHeld("")                                                           // Pung starts
	save("Dropped Later", `{"a":2}`, old())
	for name, want := range map[string]string{"Here Before": "", "Dropped Later": homeFile} {
		if got := why(name); got != want {
			t.Errorf("%s: stays home for %q, want %q", name, got, want)
		}
	}
	none := func(string) []assetSpec { return nil }
	if got := h.staysHome(factsOfStack(stack("b", "braids"), none), time.Now()); got != "" {
		t.Errorf("a stack that was here, renamed since: %q", got)
	}
	if got := h.staysHome(factsOfStack(stack("c", "plaits"), none), time.Now()); got != homeFile {
		t.Errorf("an old stack copied in later: %q", got)
	}
	// renamed and tagged, it is the same sound; and the next start does not take stock again
	if _, err := st.Rename("braids", "Here Before", "Another Name"); err != nil {
		t.Fatal(err)
	}
	originMu.Lock()
	delete(originHolds, h.dataDir)
	originMu.Unlock()
	if got := why("Another Name"); got != "" {
		t.Errorf("renamed, after a restart: %q", got)
	}
	if got := why("Dropped Later"); got != homeFile {
		t.Errorf("copied in, after a restart: %q", got)
	}
	save("A Friend's", `{"a":3}`, &pungMeta{Created: time.Now().UTC().Format(time.RFC3339), Made: &soundMade{By: "somebody-else"}})
	for _, name := range []string{"Dropped Later", "A Friend's"} {
		if got, _ := h.lineage("braids", &soundRef{Source: "user", Name: name}); got != homeFrom {
			t.Errorf("saved again from %q: brought %q, want %q", name, got, homeFrom)
		}
	}
}

// A shipped bank is known by what is in its file: a player's file that has its name is the player's.
func TestAPlayersFileNamedLikeAShippedBank(t *testing.T) {
	h, dir, _, _ := ownBankWorld(t)
	ask := func(bank string) string {
		b, _ := h.lineage("sextant", &soundRef{Source: "factory", Bank: bank})
		return b
	}
	for _, b := range []string{"Keys", "Mallets", "Bass", "Pads", "Leads", "Plucks", "Motion"} {
		if got := ask(b); got != "" {
			t.Errorf("Sextant's own bank %s: brought %q", b, got)
		}
	}
	if got := ask("Bought"); got != homeBank {
		t.Errorf("a bank of the player's: %q", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "banks", "bass.syx"), []byte("a player's"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ask("Bass"); got != homeBank {
		t.Errorf("a bank that may be the player's bass.syx: %q", got)
	}
	if got := ask("Keys"); got != "" {
		t.Errorf("the banks beside it: %q", got)
	}
	// a bank the package ships as a file: Dexed's
	specs := []assetSpec{{Path: "banks", Extensions: []string{".syx"}, Optional: true}}
	d := t.TempDir()
	os.MkdirAll(filepath.Join(d, "banks"), 0o755) //nolint:errcheck
	file := filepath.Join(d, "banks", "Dexed_01.syx")
	os.WriteFile(file, []byte("shipped"), 0o644) //nolint:errcheck
	shipIt(t, "dexed", "Dexed_01", "shipped")
	if !ownBank(d, specs, "dexed", "Dexed_01") {
		t.Error("the shipped file is not known as the instrument's own")
	}
	os.WriteFile(file, []byte("a player's, put in its place"), 0o644) //nolint:errcheck
	if ownBank(d, specs, "dexed", "Dexed_01") {
		t.Error("a player's file in the shipped one's place counts as the instrument's own")
	}
	for id, banks := range ownBanks {
		for b, sums := range banks {
			for _, s := range sums {
				if len(s) != 64 {
					t.Errorf("%s, %s: %q is no checksum", id, b, s)
				}
			}
		}
	}
}

// shipIt: for this test, that instrument ships that bank with this in it
func shipIt(t *testing.T, module, bank, what string) {
	was := ownBanks[module][bank]
	sum := sha256.Sum256([]byte(what))
	ownBanks[module][bank] = append(append([]string{}, was...), hex.EncodeToString(sum[:]))
	t.Cleanup(func() { ownBanks[module][bank] = was })
}

// A sound saved from a device that plays a stack is judged by where the stack came from.
func TestASoundSavedFromAStack(t *testing.T) {
	h, _, dev, _ := ownBankWorld(t)
	c := dev("braids").c
	c.Kind = livedevice.Instrument
	for _, x := range []struct {
		what, more, want string
		net              bool
	}{
		{"kept here", `"made_on":{"by":"` + h.originID() + `"}`, "", false},
		{"another player's, as a file", `"made_on":{"by":"somebody-else"}`, homeOther, false},
		{"with no word of who kept it", `"made_on":{"kind":"push"}`, homeUnknown, false},
		{"kept here, with a brought-in sound", `"brought":"from","made_on":{"by":"` + h.originID() + `"}`, homeFrom, false},
		{"taken from the network", `"from_network":"` + strings.Repeat("a", 64) + `"`, "", true},
	} {
		var st stackDoc
		if err := json.Unmarshal([]byte(`{"pung_stack":1,"name":"S",`+x.more+`,"modules":[{"role":"synth","id":"braids"}]}`), &st); err != nil {
			t.Fatal(err)
		}
		state, err := stackState(c, &st)
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Sound  *soundRef     `json:"sound"`
			Origin *soundLineage `json:"sound_origin"`
		}
		json.Unmarshal([]byte(state), &doc) //nolint:errcheck
		d := dev("braids")
		d.snd.current, d.snd.lineage = doc.Sound, doc.Origin
		wantLineage(t, h, d, "a stack "+x.what, x.want, x.net)
	}
}
