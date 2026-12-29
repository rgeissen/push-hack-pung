package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// An instrument that opens another program's presets ("Xyz", a made-up one; every file here is made by the test): its
// asset folder names the program's folder on a computer. prog: where that is for this deployment ("": a machine that
// has no such program).
func opensJSON(prog string) string {
	at := ""
	if prog != "" {
		p, _ := json.Marshal([]string{prog})
		at = fmt.Sprintf(`"mac":%s,"linux":%s,"windows":%s,`, p, p, p)
	}
	return `{"id":"opens","name":"Opens","own_banks":["Factory"],"assets":[{"path":"presets","label":"Presets","optional":true,"extensions":[".xyz"],"also":[{"as":"Xyz",` + at + `"presets":"Presets","leans":true}]}]}`
}

// leansOnLines: the test's instrument: a preset's lines "uses <path>" are files beside it, from the program's folder on
func leansOnLines(t *testing.T) {
	t.Helper()
	was, land := fileLeans, landWait
	t.Cleanup(func() { fileLeans, landWait = was, land })
	landWait = 30 * time.Millisecond
	fileLeans = func(lib, file string) ([]string, bool) {
		raw, err := os.ReadFile(file)
		if err != nil {
			return nil, true
		}
		root := file[:strings.LastIndex(file, "/Presets/")]
		var out []string
		for _, l := range strings.Split(string(raw), "\n") {
			if n, ok := strings.CutPrefix(l, "uses "); ok {
				out = append(out, root+"/"+n)
			}
		}
		return out, true
	}
}

// program: the other program's folder on a computer, these files in it (written a while ago)
func program(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "Xyz Data")
	for n, c := range files {
		progFile(t, dir, n, c)
	}
	return dir
}

func progFile(t *testing.T, dir, name, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	os.MkdirAll(filepath.Dir(p), 0o755) //nolint:errcheck
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Minute)
	os.Chtimes(p, old, old) //nolint:errcheck
}

// treeOf: every file and folder of a tree with its content and time, to hold that nothing there was touched
func treeOf(t *testing.T, dir string) string {
	t.Helper()
	var out []string
	filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error { //nolint:errcheck
		if err != nil {
			return nil
		}
		fi, err := e.Info()
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		line := rel + " " + fi.Mode().String()
		if fi.Mode().IsRegular() {
			raw, _ := os.ReadFile(p)
			line += fmt.Sprintf(" %x %d", sha256.Sum256(raw), fi.ModTime().UnixNano())
		}
		out = append(out, line)
		return nil
	})
	sort.Strings(out)
	return strings.Join(out, "\n")
}

func (d *dep) has(name, content string) bool { return d.read("opens", "presets", name) == content }

// The presets of another program, read in place on the computer that has it, are the player's on every deployment of
// theirs: under one subfolder of the instrument's own folder, with what they lean on and nothing else. A second computer
// with the same program takes none of what it has, gives its own further ones, and in neither program's folder is
// anything ever changed. What its player removes stays away, also when the preset is edited later elsewhere.
func TestAnotherProgramsPresetsReachEveryDeployment(t *testing.T) {
	peerWorld(t)
	leansOnLines(t)
	factory := map[string]string{
		"Presets/Factory/Bass/One.xyz": "a bass",
		"Presets/Factory/Pad/Two.xyz":  "a pad\nuses Tables/Warm.wav\nuses Tables/not there.wav\nuses ../secret.wav\nuses Tables/run.sh",
		"Tables/Warm.wav":              "RIFF a table a preset names",
		"Tables/Unused.wav":            "RIFF a table no preset names",
		"Tables/run.sh":                "a program",
		"Presets/Factory/Read Me.pdf":  "%PDF the program's own",
		"Presets/.hidden/x.xyz":        "hidden",
	}
	p1, p2 := program(t, factory), program(t, factory)
	progFile(t, p1, "Presets/User/Mine/Lead.xyz", "a lead of the player's")
	progFile(t, p1, "Presets/User/Mine/Named Once.xyz", "one sound, two names")
	progFile(t, p2, "Presets/User/Mine/Named Twice.xyz", "one sound, two names")
	progFile(t, p2, "Presets/User/Laptop/Road.xyz", "made on the laptop\nuses Tables/User/Road.wav")
	progFile(t, p2, "Tables/User/Road.wav", "RIFF the laptop's table")
	// links that lead out of the folder: to a folder, to a file, and a table a preset names
	out := t.TempDir()
	progFile(t, out, "Secret.xyz", "not the program's")
	os.Symlink(out, filepath.Join(p1, "Presets", "Elsewhere"))                                        //nolint:errcheck
	os.Symlink(filepath.Join(out, "Secret.xyz"), filepath.Join(p1, "Presets", "Factory", "Link.xyz")) //nolint:errcheck
	progFile(t, filepath.Dir(p1), "secret.wav", "beside the folder")
	progFile(t, p1, "Presets/Factory/Linked Table.xyz", "leans on a link\nuses Tables/Out/Secret.xyz\nuses Tables/Out.wav")
	os.Symlink(out, filepath.Join(p1, "Tables", "Out"))                               //nolint:errcheck
	os.Symlink(filepath.Join(out, "Secret.xyz"), filepath.Join(p1, "Tables/Out.wav")) //nolint:errcheck

	studio, push, laptop := newDep(t, "Studio Mac", false), newDep(t, "Push", true), newDep(t, "Laptop", true)
	studio.install("opens", opensJSON(p1))
	push.install("opens", opensJSON(""))
	laptop.install("opens", opensJSON(p2))
	t1, t2 := treeOf(t, p1), treeOf(t, p2)
	register(t, []*dep{studio, push, laptop})

	eventually(t, "the Push has both computers' presets, and what they lean on", func() bool {
		return push.has("Xyz/Presets/Factory/Bass/One.xyz", "a bass") && push.has("Xyz/Presets/Factory/Pad/Two.xyz", factory["Presets/Factory/Pad/Two.xyz"]) &&
			push.has("Xyz/Tables/Warm.wav", "RIFF a table a preset names") && push.has("Xyz/Presets/User/Mine/Lead.xyz", "a lead of the player's") &&
			push.has("Xyz/Presets/User/Laptop/Road.xyz", "made on the laptop\nuses Tables/User/Road.wav") && push.has("Xyz/Tables/User/Road.wav", "RIFF the laptop's table")
	})
	eventually(t, "each computer has the other's own, in the instrument's folder", func() bool {
		return studio.has("Xyz/Presets/User/Laptop/Road.xyz", "made on the laptop\nuses Tables/User/Road.wav") && studio.has("Xyz/Tables/User/Road.wav", "RIFF the laptop's table") &&
			laptop.has("Xyz/Presets/User/Mine/Lead.xyz", "a lead of the player's")
	})
	never(t, 500*time.Millisecond, "something else travelled", func() bool {
		for _, d := range []*dep{studio, push, laptop} {
			for _, n := range []string{"Xyz/Tables/Unused.wav", "Xyz/Tables/run.sh", "Xyz/Presets/Factory/Read Me.pdf", "Xyz/Presets/.hidden/x.xyz",
				"Xyz/Presets/Elsewhere/Secret.xyz", "Xyz/Presets/Factory/Link.xyz", "Xyz/Tables/Out/Secret.xyz", "Xyz/Tables/Out.wav", "secret.wav", "Xyz/secret.wav"} {
				if d.read("opens", "presets", n) != "\x00none" {
					t.Logf("%s has %s", d.name, n)
					return true
				}
			}
		}
		// what a computer has in place it does not get a second time: the same file, or the same sound under another name
		for d, own := range map[*dep][]string{studio: {"Factory/Bass/One.xyz", "User/Mine/Lead.xyz", "User/Mine/Named Twice.xyz"}, laptop: {"Factory/Bass/One.xyz", "User/Mine/Named Once.xyz"}} {
			for _, n := range own {
				if d.read("opens", "presets", "Xyz/Presets/"+n) != "\x00none" {
					t.Logf("%s has a second %s", d.name, n)
					return true
				}
			}
		}
		return false
	})
	if treeOf(t, p1) != t1 || treeOf(t, p2) != t2 {
		t.Fatal("a program's own folder was changed")
	}

	// saved over by its own program: the copies follow; the other computer's own file of that name stays as it is
	progFile(t, p1, "Presets/Factory/Bass/One.xyz", "a bass, darker")
	progFile(t, p1, "Presets/User/Mine/Lead.xyz", "a lead, brighter")
	t1 = treeOf(t, p1)
	studio.pl.sync.kick()
	eventually(t, "the edits are on the Push, and the lead's on the laptop", func() bool {
		return push.has("Xyz/Presets/Factory/Bass/One.xyz", "a bass, darker") && push.has("Xyz/Presets/User/Mine/Lead.xyz", "a lead, brighter") && laptop.has("Xyz/Presets/User/Mine/Lead.xyz", "a lead, brighter")
	})
	if treeOf(t, p2) != t2 {
		t.Fatal("an edit on one computer changed the program's folder on the other")
	}

	// removed on the Push: it stays away there, an edit of it as well, and is nowhere else removed
	os.Remove(push.path("opens", "presets", "Xyz/Presets/User/Mine/Lead.xyz")) //nolint:errcheck
	push.pl.sync.scan()
	progFile(t, p1, "Presets/User/Mine/Lead.xyz", "a lead, a third time")
	studio.pl.sync.kick()
	eventually(t, "the laptop has the third", func() bool { return laptop.has("Xyz/Presets/User/Mine/Lead.xyz", "a lead, a third time") })
	never(t, 500*time.Millisecond, "a removed preset came back", func() bool {
		return push.read("opens", "presets", "Xyz/Presets/User/Mine/Lead.xyz") != "\x00none"
	})
	// removed in the program: the copies stay, and none comes back to the computer it was removed on
	os.Remove(filepath.Join(p1, "Presets/Factory/Pad/Two.xyz")) //nolint:errcheck
	t1 = treeOf(t, p1)
	studio.pl.sync.scan()
	never(t, 500*time.Millisecond, "a preset removed in the program came back", func() bool {
		return studio.read("opens", "presets", "Xyz/Presets/Factory/Pad/Two.xyz") != "\x00none" || !push.has("Xyz/Presets/Factory/Pad/Two.xyz", factory["Presets/Factory/Pad/Two.xyz"])
	})
	if treeOf(t, p1) != t1 || treeOf(t, p2) != t2 {
		t.Fatal("a program's own folder was changed")
	}

	// the program goes from the studio Mac, all of it: what it had comes from the others, into the instrument's folder
	if err := os.Rename(p1, p1+" gone"); err != nil {
		t.Fatal(err)
	}
	studio.pl.sync.kick()
	eventually(t, "without the program the studio Mac has the presets of its own", func() bool {
		return studio.has("Xyz/Presets/Factory/Bass/One.xyz", "a bass, darker") && studio.has("Xyz/Presets/User/Mine/Lead.xyz", "a lead, a third time")
	})
	// and when it is back, in place once more, nothing is there twice for the instrument's list or the sync
	if err := os.Rename(p1+" gone", p1); err != nil {
		t.Fatal(err)
	}
	studio.pl.sync.scan()
	n := 0
	for _, f := range studio.pl.sync.manifest() {
		if strings.HasSuffix(f.Name, "/One.xyz") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("the studio Mac names One.xyz %d times", n)
	}
}

// A deployment that was taken out of the account, one that is switched off and one that is in no account at all are given
// nothing of it.
func TestAnotherProgramsPresetsKeepToTheAccount(t *testing.T) {
	peerWorld(t)
	leansOnLines(t)
	p := program(t, map[string]string{"Presets/User/A.xyz": "a sound"})
	mac, push, other, off := newDep(t, "Mac", false), newDep(t, "Push", true), newDep(t, "Nobody's", true), newDep(t, "Switched Off", true)
	mac.install("opens", opensJSON(p))
	for _, d := range []*dep{push, other, off} {
		d.install("opens", opensJSON(""))
	}
	if _, err := off.h.settings.update([]byte(`{"no_peer_sync":true}`)); err != nil {
		t.Fatal(err)
	}
	register(t, []*dep{mac, push, off})
	eventually(t, "the Push has it", func() bool { return push.has("Xyz/Presets/User/A.xyz", "a sound") })
	registerKnown(t, []*dep{mac, off}, []*dep{mac, off})
	eventually(t, "the Push is out", func() bool { return len(mac.pl.ps.peers()) == 1 })
	progFile(t, p, "Presets/User/B.xyz", "a later sound")
	mac.pl.sync.kick()
	never(t, 700*time.Millisecond, "a deployment out of the account, in none, or switched off was given a preset", func() bool {
		return push.has("Xyz/Presets/User/B.xyz", "a later sound") || other.has("Xyz/Presets/User/A.xyz", "a sound") || off.has("Xyz/Presets/User/A.xyz", "a sound")
	})
}

// Little room: the presets come first, what they lean on stays away and is said; room made, it comes.
func TestASmallDiskTakesThePresetsFirst(t *testing.T) {
	peerWorld(t)
	leansOnLines(t)
	wasFree, wasRoom, wasLean := freeOn, deepRoom, leanRoom
	t.Cleanup(func() { freeOn, deepRoom, leanRoom = wasFree, wasRoom, wasLean })
	var mu sync.Mutex
	free := int64(2 << 30)
	phone := newDep(t, "Phone", true)
	freeOn = func(dir string) int64 {
		mu.Lock()
		defer mu.Unlock()
		if strings.HasPrefix(dir, phone.root) {
			return free
		}
		return -1
	}
	deepRoom, leanRoom = func(string) int64 { return libraryRoom }, 4<<30
	mac := newDep(t, "Mac", false)
	mac.install("opens", opensJSON(program(t, map[string]string{"Presets/A.xyz": "a longer preset that is larger than its table\nuses Tables/a.wav", "Tables/a.wav": "RIFF"})))
	phone.install("opens", opensJSON(""))
	register(t, []*dep{mac, phone})
	eventually(t, "the phone has the preset, and says what stays away", func() bool {
		q, _ := phone.pl.sync.status()["short"].(map[string]any)
		return strings.HasPrefix(phone.read("opens", "presets", "Xyz/Presets/A.xyz"), "a longer") && q != nil && q["files"] == 1 && q["lean"] == true
	})
	if phone.has("Xyz/Tables/a.wav", "RIFF") {
		t.Fatal("the table came all the same")
	}
	mu.Lock()
	free = 8 << 30
	mu.Unlock()
	eventually(t, "room made, the table is there and nothing is said any more", func() bool {
		return phone.has("Xyz/Tables/a.wav", "RIFF") && phone.pl.sync.status()["short"] == nil
	})
}

// Declared folders are found by the system and its words, and never where a word is missing
func TestAPlaceOnThisComputer(t *testing.T) {
	was := alsoOS
	t.Cleanup(func() { alsoOS = was })
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PUNG_TEST_DATA", filepath.Join(home, "data"))
	t.Setenv("PUNG_TEST_NONE", "")
	a := assetSpec{Path: "presets", Extensions: []string{".xyz"}, Also: []alsoSpec{{As: "Xyz", Mac: []string{"~/Music/Xyz", "/Library/Xyz"},
		Windows: []string{"%PUNG_TEST_DATA%/Xyz", "%PUNG_TEST_NONE%/Xyz", "%PUNG_TEST_DATA/Xyz", "relative/Xyz"}}, {As: "../up", Mac: []string{"/x"}}, {As: "Up", Mac: []string{"/x"}, Presets: "../.."}}}
	for sys, want := range map[string]string{"darwin": filepath.Join(home, "Music", "Xyz") + "|" + filepath.Clean("/Library/Xyz"), "windows": filepath.Join(home, "data", "Xyz"), "linux": "", "ios": "", "android": ""} {
		alsoOS = sys
		var got []string
		for _, p := range a.places("") {
			got = append(got, p.Dir)
		}
		if strings.Join(got, "|") != want {
			t.Errorf("%s: %v, want %s", sys, got, want)
		}
	}
	a.Extensions = nil
	if alsoOS = "darwin"; len(a.places("")) != 0 {
		t.Error("a folder that names no kind of file gives another program's away")
	}
}

// What the instrument answers is asked once a preset and kept; one that ended Pung is not asked again
func TestWhatAPresetLeansOnIsAskedOnce(t *testing.T) {
	was := fileLeans
	t.Cleanup(func() { fileLeans = was })
	dir := t.TempDir()
	progFile(t, dir, "a.xyz", "a")
	progFile(t, dir, "bad.xyz", "b")
	list := folderFiles(shareFolder{Dir: dir})
	n := 0
	fileLeans = func(lib, file string) ([]string, bool) { n++; return []string{file + ".wav"}, true }
	book := t.TempDir()
	b := &leanBook{dir: book}
	if got, _ := b.of("x", list); len(got) != 2 || n != 2 {
		t.Fatalf("%v after %d", got, n)
	}
	b = &leanBook{dir: book} // (another start)
	if got, _ := b.of("x", list); len(got) != 2 || n != 2 {
		t.Fatalf("asked again: %v after %d", got, n)
	}
	os.Remove(filepath.Join(book, "leans.json"))                                                    //nolint:errcheck
	os.WriteFile(filepath.Join(book, "leans-asking"), []byte(filepath.Join(dir, "bad.xyz")), 0o600) //nolint:errcheck
	b = &leanBook{dir: book}
	if got, _ := b.of("x", list); len(got[filepath.Join(dir, "bad.xyz")].Names) != 0 || len(got[filepath.Join(dir, "a.xyz")].Names) != 1 || n != 3 {
		t.Fatalf("the one that ended Pung: %v after %d", got, n)
	}
}

// A phone's Pung is stopped in the middle of many files, again and again: it goes on where it was, and none is left half
func TestManyPresetsGoOnWhereTheyStopped(t *testing.T) {
	peerWorld(t)
	leansOnLines(t)
	files := map[string]string{}
	for i := 0; i < 400; i++ {
		files[fmt.Sprintf("Presets/User/Pack %d/Sound %03d.xyz", i%20, i)] = fmt.Sprintf("sound %d", i)
	}
	phone, mac := newDep(t, "Phone", false), newDep(t, "Mac", true)
	phone.install("opens", opensJSON(""))
	mac.install("opens", opensJSON(program(t, files)))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	register(t, []*dep{phone, mac})
	count := func() int {
		n := 0
		filepath.WalkDir(phone.path("opens", "presets", "Xyz"), func(p string, e fs.DirEntry, err error) error { //nolint:errcheck
			if err == nil && !e.IsDir() {
				n++
			}
			return nil
		})
		return n
	}
	for stop := 0; stop < 5; stop++ {
		eventually(t, "some more came", func() bool { return count() > stop*60+10 })
		s := phone.pl.sync
		s.mu.Lock()
		for id, cancel := range s.loops { // (what a suspended app's calls come to: they end where they are)
			cancel()
			delete(s.loops, id)
		}
		s.mu.Unlock()
		time.Sleep(60 * time.Millisecond)
		s.reconcile(ctx)
	}
	eventually(t, "all of them are there", func() bool { return count() == 400 })
	for n, c := range files {
		if !phone.has("Xyz/"+n, c) {
			t.Fatalf("%s is not as it was", n)
		}
	}
}

// Another instrument's folder beside this one is such a place too, on every kind of deployment: read there where that
// instrument is installed, and nothing copied; a deployment without it gets the files into this one's own folder.
func TestAnInstrumentBesideIsAPlaceToo(t *testing.T) {
	peerWorld(t)
	leansOnLines(t)
	const reads = `{"id":"reads","name":"Reads","assets":[{"path":"voices","label":"Voices","optional":true,"extensions":[".xyz"],"also":[{"as":"Beside","beside":"beside/banks"}]}]}`
	const beside = `{"id":"beside","name":"Beside"}`
	push, move, mac := newDep(t, "Push", true), newDep(t, "Move", true), newDep(t, "Mac", false)
	for _, d := range []*dep{push, move, mac} {
		d.install("reads", reads)
	}
	for _, d := range []*dep{push, move} {
		d.install("beside", beside)
		d.put("beside", "banks", "One.xyz", "thirty-two voices")
	}
	push.put("beside", "banks", "Only On The Push.xyz", "more of them")
	register(t, []*dep{push, move, mac})
	eventually(t, "the Mac, which has no such instrument, has its banks", func() bool {
		return mac.read("reads", "voices", "Beside/One.xyz") == "thirty-two voices" && mac.read("reads", "voices", "Beside/Only On The Push.xyz") == "more of them"
	})
	never(t, 400*time.Millisecond, "a bank was copied where the instrument is installed", func() bool {
		return exists(push.path("reads", "voices", "Beside")) || exists(move.path("reads", "voices", "Beside"))
	})
}

// A real program's folder between two deployments, for whoever has one (nothing of it is in this repository):
//
//	PUNG_REAL_MODULE=<the instrument's folder, its library built for this system> PUNG_REAL_PLACES="Name=<folder>[:...]"
//	PUNG_REAL_OUT=<an empty folder: what the second deployment got> go test -run TestARealProgramsFolder -v .
//
// It says how many files went, how large they are and how long it took (PUNG_REAL_DELAY=<ms>: the way there and back on
// a home's Wi-Fi, which this machine has not).
func TestARealProgramsFolder(t *testing.T) {
	mod := os.Getenv("PUNG_REAL_MODULE")
	if mod == "" {
		t.Skip("PUNG_REAL_MODULE names no instrument")
	}
	peerWorld(t)
	raw, err := os.ReadFile(filepath.Join(mod, "module.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	id := doc["id"].(string)
	if ms, err := strconv.Atoi(os.Getenv("PUNG_REAL_DELAY")); err == nil {
		netFar = time.Duration(ms) * time.Millisecond
		t.Cleanup(func() { netFar = 0 })
	}
	mac, other := newDep(t, "Has It", true), newDep(t, "Has It Not", false)
	set := func(d *dep, places map[string]string) (path string) {
		for _, a := range doc["assets"].([]any) {
			a := a.(map[string]any)
			path = a["path"].(string)
			for _, q := range a["also"].([]any) {
				q := q.(map[string]any)
				q["linux"], q["mac"] = []string{}, []string{}
				if at := places[q["as"].(string)]; at != "" {
					q["linux"], q["mac"] = []string{at}, []string{at}
				}
			}
		}
		b, _ := json.Marshal(doc)
		d.install(id, string(b))
		lib, err := os.ReadFile(filepath.Join(mod, "dsp.so"))
		if err == nil {
			os.WriteFile(filepath.Join(d.root, "sound_generators", id, "dsp.so"), lib, 0o755) //nolint:errcheck
		}
		return path
	}
	places := map[string]string{}
	for _, p := range strings.Split(os.Getenv("PUNG_REAL_PLACES"), ":") {
		as, at, _ := strings.Cut(p, "=")
		places[as] = at
	}
	set(mac, places)
	path := set(other, nil)
	began := time.Now()
	for { // (hashed, a part at each look)
		mac.pl.sync.scan()
		mac.pl.sync.scanMu.Lock()
		mac.pl.sync.scanMu.Unlock() //nolint:staticcheck
		mac.pl.sync.mu.Lock()
		more := mac.pl.sync.again2
		mac.pl.sync.mu.Unlock()
		if !more {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	list := mac.pl.sync.manifest()
	var size int64
	for _, f := range list {
		size += f.Size
	}
	t.Logf("%d files, %.1f MB, listed in %s", len(list), float64(size)/1e6, time.Since(began).Round(time.Millisecond))
	register(t, []*dep{mac, other})
	began = time.Now()
	seen := map[string]bool{}
	for end := time.Now().Add(20 * time.Minute); len(seen) < len(list) && time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		for _, f := range list {
			if k := f.folder() + "/" + f.Name; !seen[k] && exists(other.path(f.Module, f.Path, f.Name)) {
				seen[k] = true
			}
		}
	}
	took := time.Since(began)
	if len(seen) != len(list) {
		t.Fatalf("%d of %d came", len(seen), len(list))
	}
	t.Logf("all of it there in %s", took.Round(time.Millisecond))
	if out := os.Getenv("PUNG_REAL_OUT"); out != "" {
		if err := os.CopyFS(out, os.DirFS(other.path(id, path, ""))); err != nil {
			t.Fatal(err)
		}
	}
}

// On an iPad and in the Android app the instruments lie in the app, which nothing may be written to: what comes goes into
// the player's library (moduletree.go), subfolders and all, the app's own folder is as it was, and the instrument beside
// is read where the app has it.
func TestAnAppTakesThemIntoThePlayersLibrary(t *testing.T) {
	peerWorld(t)
	leansOnLines(t)
	phone, mac := newDep(t, "Phone", false), newDep(t, "Mac", true)
	bundle := filepath.Join(t.TempDir(), "App", "modules")
	doc := `{"id":"opens","name":"Opens","assets":[{"path":"presets","label":"Presets","optional":true,"extensions":[".xyz"],"also":[{"as":"Xyz","presets":"Presets","leans":true},{"as":"Beside","beside":"beside/banks"}]}]}`
	progFile(t, bundle, "sound_generators/opens/module.json", doc)
	progFile(t, bundle, "sound_generators/beside/module.json", `{"id":"beside","name":"Beside"}`)
	progFile(t, bundle, "sound_generators/beside/banks/One.xyz", "shipped with the app")
	was := treeOf(t, bundle)
	mirrorModuleTree(bundle, phone.root)
	mac.install("opens", strings.Replace(opensJSON(program(t, map[string]string{"Presets/User/A/B/One.xyz": "one\nuses Tables/t.wav", "Tables/t.wav": "RIFF"})), `"also":[`, `"also":[{"as":"Beside","beside":"beside/banks"},`, 1))
	mac.install("beside", `{"id":"beside","name":"Beside"}`)
	mac.put("beside", "banks", "One.xyz", "shipped with the app")
	register(t, []*dep{phone, mac})
	eventually(t, "the phone has them in its library", func() bool {
		return phone.has("Xyz/Presets/User/A/B/One.xyz", "one\nuses Tables/t.wav") && phone.has("Xyz/Tables/t.wav", "RIFF")
	})
	never(t, 300*time.Millisecond, "the bank of the instrument beside was copied", func() bool {
		return exists(phone.path("opens", "presets", "Beside"))
	})
	if treeOf(t, bundle) != was {
		t.Fatal("something was written into the app")
	}
	mirrorModuleTree(bundle, phone.root) // (the app started again, or updated)
	if !phone.has("Xyz/Presets/User/A/B/One.xyz", "one\nuses Tables/t.wav") {
		t.Fatal("what came is gone with the app's next start")
	}
}
