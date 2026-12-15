package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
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
	since := h.originSince()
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
		{"saved by a Pung before the rule", originFacts{Created: before}, ""},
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
