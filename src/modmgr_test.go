package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

func TestVersionLess(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"0.3.3", "0.3.4", true}, {"0.9", "0.10", true}, {"1.0.0", "1.0", false},
		{"1.0", "1.0.1", true}, {"2.0", "1.9.9", false}, {"0.5.3", "0.5.3", false},
	} {
		if got := versionLess(c.a, c.b); got != c.want {
			t.Errorf("%s < %s: %v", c.a, c.b, got)
		}
	}
}

func tarGz(t *testing.T, path string, files map[string]string) {
	f, _ := os.Create(path)
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
		tw.Write([]byte(body))
	}
	tw.Close()
	gz.Close()
	f.Close()
}

// A package unpacks only inside its own folder.
func TestUntarStaysInside(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.tar.gz")
	tarGz(t, good, map[string]string{"x/module.json": `{"id":"x"}`, "x/dsp.so": "elf"})
	if err := untar(good, filepath.Join(dir, "out"), "x"); err != nil || !exists(filepath.Join(dir, "out", "x", "dsp.so")) {
		t.Fatalf("a good package: %v", err)
	}
	for _, name := range []string{"../evil", "x/../../evil", "/etc/evil", "y/module.json"} {
		bad := filepath.Join(dir, "bad.tar.gz")
		tarGz(t, bad, map[string]string{name: "no"})
		if err := untar(bad, filepath.Join(dir, "out2"), "x"); err == nil {
			t.Errorf("%q was unpacked", name)
		}
	}
	if exists(filepath.Join(dir, "evil")) {
		t.Fatal("a file climbed out")
	}
}

func assetModule(t *testing.T, root string) string {
	dir := filepath.Join(root, "sound_generators", "jv")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "module.json"), []byte(`{"id":"jv","name":"JV","assets":{"path":"roms","label":"ROMs","extensions":[".bin"],
	 "files":[{"filename":"cpu.bin","label":"CPU ROM","size":5,"crc32":"3610A686","required":true},
	          {"filename":"wave.bin","label":"Wave ROM","required":true}]}}`), 0o644)
	os.WriteFile(filepath.Join(dir, "dsp.so"), []byte("elf"), 0o644)
	return dir
}

// A ROM is known by its checksum whatever it is called; one with the right
// name and the wrong contents is refused, saying what it is not.
func TestAddAsset(t *testing.T) {
	root, data := t.TempDir(), t.TempDir()
	h := &Host{modulesDir: root, dataDir: data, settings: loadSettings(data)}
	mm := &modMgr{h: h, jobs: map[string]*modJob{}}
	dir := assetModule(t, root)
	// "hello" has CRC32 3610A686
	stored, err := mm.addAsset("jv", "roms", "my-dump.bin", strings.NewReader("hello"))
	if err != nil || stored != "cpu.bin" || !exists(filepath.Join(dir, "roms", "cpu.bin")) {
		t.Fatalf("recognised by checksum: stored %q, %v", stored, err)
	}
	if _, err := mm.addAsset("jv", "roms", "cpu.bin", strings.NewReader("HELLO")); err == nil || !strings.Contains(err.Error(), "CPU ROM") {
		t.Fatalf("a wrong CPU ROM: %v", err)
	}
	if _, err := mm.addAsset("jv", "roms", "notes.txt", strings.NewReader("x")); err == nil {
		t.Fatal("a .txt in a .bin folder")
	}
	if _, err := mm.addAsset("jv", "roms", "../../escape.bin", strings.NewReader("x")); err != nil || exists(filepath.Join(root, "escape.bin")) {
		t.Fatalf("a name with a path: %v", err)
	}
	st := assetStates(dir)
	if len(st) != 1 || st[0].Missing != 1 || !st[0].Files[0].OK || st[0].Files[1].Present {
		t.Fatalf("states: %+v", st)
	}
}

// An update keeps the user's ROMs; a package's own factory banks stay too.
func TestMoveAssets(t *testing.T) {
	old, nw := t.TempDir(), t.TempDir()
	spec := `{"id":"m","assets":[{"path":"roms"},{"path":"banks"}]}`
	for _, d := range []string{old, nw} {
		os.WriteFile(filepath.Join(d, "module.json"), []byte(spec), 0o644)
	}
	os.MkdirAll(filepath.Join(old, "roms"), 0o755)
	os.WriteFile(filepath.Join(old, "roms", "a.bin"), []byte("rom"), 0o644)
	os.MkdirAll(filepath.Join(old, "banks"), 0o755)
	os.WriteFile(filepath.Join(old, "banks", "mine.syx"), []byte("u"), 0o644)
	os.MkdirAll(filepath.Join(nw, "banks"), 0o755)
	os.WriteFile(filepath.Join(nw, "banks", "factory.syx"), []byte("f"), 0o644)
	moveAssets(old, nw)
	for _, p := range []string{"roms/a.bin", "banks/mine.syx", "banks/factory.syx"} {
		if !exists(filepath.Join(nw, p)) {
			t.Errorf("%s is gone", p)
		}
	}
}

// An update keeps what the instrument filed in its own folder: a folder the new package does not bring (Vivace's
// carried sounds, which a device's state names) comes over with the declared ones; a folder the package brings is
// left as the package has it; a file at the top that the new package no longer has goes with the old copy; and
// what a removed module leaves waiting holds its player's files, not the instrument's own folders.
func TestAnUpdateKeepsWhatTheInstrumentFiled(t *testing.T) {
	old, nw := t.TempDir(), t.TempDir()
	w := func(root, rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755) //nolint:errcheck
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	spec := `{"id":"vivace","assets":[{"path":"presets","extensions":[".vital"],"optional":true}]}`
	w(old, "module.json", spec)
	w(old, "presets/My Bank/Lead.vital", "mine")
	w(old, "carried/Alan Yu Vol. 1/Rhodeland.vital", "carried")
	w(old, "carried/Shared/x.vital", "carried too")
	w(old, "factory/Init.vital", "the old factory sound")
	w(old, "old-tool", "a file the new package no longer has")
	w(nw, "module.json", spec)
	w(nw, "factory/Init.vital", "the new factory sound")
	w(nw, "dsp.so", "new")
	moveAssets(old, nw)
	read := func(root, rel string) string {
		b, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		return string(b)
	}
	if read(nw, "carried/Alan Yu Vol. 1/Rhodeland.vital") != "carried" || read(nw, "carried/Shared/x.vital") != "carried too" {
		t.Fatal("the sounds the instrument filed did not come over: a device on one plays another sound after the update")
	}
	if read(nw, "presets/My Bank/Lead.vital") != "mine" {
		t.Fatal("the player's own preset file did not come over")
	}
	if read(nw, "factory/Init.vital") != "the new factory sound" {
		t.Fatal("a folder the package brings was not left as the package has it")
	}
	if exists(filepath.Join(nw, "old-tool")) {
		t.Fatal("a file the new package no longer has came over")
	}
	// put back (a failed install): they go back with the copy that plays on
	moveAssets(nw, old)
	if read(old, "carried/Shared/x.vital") != "carried too" || read(old, "presets/My Bank/Lead.vital") != "mine" {
		t.Fatal("after a failed install the old copy lacks what it had")
	}
	// removed: what waits for a later install is the player's files alone
	kept := filepath.Join(t.TempDir(), "kept-assets", "vivace")
	moveAssets(old, kept)
	if read(kept, "presets/My Bank/Lead.vital") != "mine" {
		t.Fatal("a removed module's player files are not kept")
	}
	if exists(filepath.Join(kept, "factory")) || exists(filepath.Join(kept, "carried")) {
		t.Fatal("a removed module left its own folders waiting")
	}
}

// An update that was cut off while the new copy was tested: the next start has one copy of the instrument, the new one,
// with the player's files; one cut off before the new copy was in place has the earlier one back. Until 0.20.1 the copy
// set aside came up as the installed one, and the update after that lost the player's files.
func TestAnInterruptedUpdateIsFinishedAtTheNextStart(t *testing.T) {
	root, data := t.TempDir(), t.TempDir()
	mm := &modMgr{h: &Host{modulesDir: root, dataDir: data, settings: loadSettings(data)}, jobs: map[string]*modJob{}}
	mk := func(dir, id, version string, files ...string) {
		os.MkdirAll(dir, 0o755) //nolint:errcheck
		os.WriteFile(filepath.Join(dir, "module.json"), []byte(`{"id":"`+id+`","name":"`+id+`","version":"`+version+`","component_type":"sound_generator","api_version":2,"assets":[{"path":"roms"}]}`), 0o644)
		os.WriteFile(filepath.Join(dir, "dsp.so"), []byte("elf"), 0o644)
		for _, f := range files {
			os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0o755) //nolint:errcheck
			os.WriteFile(filepath.Join(dir, f), []byte("mine"), 0o644)
		}
	}
	in := func(id string) string { return mm.managedDir("sound_generators", id) }
	at := func(id string) string { return mm.linkPath("sound_generators", id) }
	// a: cut off while tested, the firmware with the new copy already, one bank still with the earlier one; and that
	// earlier one linked by a Pung before this
	mk(in("a"), "a", "2.0", "roms/fw.bin")
	mk(in("a")+asidePrevious, "a", "1.0", "roms/late.bin")
	os.MkdirAll(filepath.Join(root, "sound_generators"), 0o755) //nolint:errcheck
	if err := makeDirLink(in("a")+asidePrevious, at("a")+asidePrevious); err != nil {
		t.Skip(err)
	}
	// b: cut off between the two renames
	mk(in("b")+asidePrevious, "b", "1.0", "roms/fw.bin")
	// c: Pung's own copy set aside for a first install, the link there; d: the same, the link not made yet
	mk(in("c"), "c", "2.0")
	mk(at("c")+asideBundled, "c", "1.0")
	if err := makeDirLink(in("c"), at("c")); err != nil {
		t.Fatal(err)
	}
	mk(at("d")+asideBundled, "d", "1.0")

	mm.linkModules()
	scanMu.Lock()
	scanCache = nil
	scanMu.Unlock()
	got := mm.installed()
	for id, v := range map[string]string{"a": "2.0", "b": "1.0", "c": "2.0", "d": "1.0"} {
		if got[id].Version != v {
			t.Errorf("%s: %q is installed, not %s", id, got[id].Version, v)
		}
	}
	if len(got) != 4 {
		t.Errorf("installed: %d, not four", len(got))
	}
	for _, f := range []string{in("a") + "/roms/fw.bin", in("a") + "/roms/late.bin", in("b") + "/roms/fw.bin"} {
		if !exists(f) {
			t.Errorf("the player's %s is gone", f)
		}
	}
	for _, sub := range []string{filepath.Join(root, "sound_generators"), mm.path("modules", "sound_generators")} {
		ents, _ := os.ReadDir(sub)
		for _, e := range ents {
			if setAside(e.Name()) {
				t.Errorf("%s is still there", e.Name())
			}
		}
	}
}

// A removed module's class stays in the class file.
func TestWithRetired(t *testing.T) {
	data := t.TempDir()
	mk := func(uid, name string) *livedevice.Class {
		return &livedevice.Class{UID: uid, Name: name, Kind: "instrument", Params: []livedevice.Param{}, Banks: [][]int{}}
	}
	a, b := mk(strings.Repeat("A", 32), "A"), mk(strings.Repeat("B", 32), "B")
	if a.Check() != nil {
		t.Skipf("class check: %v", a.Check())
	}
	if got := withRetired(data, []*livedevice.Class{a, b}); len(got) != 2 {
		t.Fatalf("first: %d", len(got))
	}
	got := withRetired(data, []*livedevice.Class{a}) // B removed
	if len(got) != 2 || got[1].UID != b.UID {
		t.Fatalf("B is not retired: %+v", got)
	}
}

// A catalog that came with Pung is the default, and its packages are read
// from the Push's own disk: no download from anywhere.
func TestBundledCatalog(t *testing.T) {
	dir := t.TempDir()
	pkg := []byte("a package")
	sum := sha256.Sum256(pkg)
	os.MkdirAll(filepath.Join(dir, "modules"), 0o755)                   //nolint:errcheck
	os.WriteFile(filepath.Join(dir, "modules", "x.tar.gz"), pkg, 0o644) //nolint:errcheck
	doc := map[string]any{"catalog_version": 1, "platform": packPlatform, "base_url": "", "modules": []map[string]any{
		{"id": "x", "asset": "modules/x.tar.gz", "size": len(pkg), "sha256": hex.EncodeToString(sum[:])}}}
	raw, _ := json.Marshal(doc)
	os.WriteFile(filepath.Join(dir, "catalog.json"), raw, 0o644) //nolint:errcheck

	old := bundledCatalog
	bundledCatalog = func() string { return "file://" + filepath.Join(dir, "catalog.json") }
	defer func() { bundledCatalog = old }()

	h := &Host{dataDir: t.TempDir(), settings: loadSettings(t.TempDir())}
	mm := &modMgr{h: h}
	if u := mm.catalogURL(); !strings.HasPrefix(u, "file://") {
		t.Fatalf("the bundled catalog is not the default: %s", u)
	}
	mm.catalog(true)
	if mm.catOffline || mm.cat == nil {
		t.Fatalf("the bundled catalog did not load: %s", mm.catErr)
	}
	if mm.cat.BaseURL != "file://"+dir {
		t.Fatalf("its packages are looked for at %s", mm.cat.BaseURL)
	}
	e, _ := mm.entry("x")
	dst := filepath.Join(t.TempDir(), "x.tar.gz")
	if err := mm.download("x", mm.cat.BaseURL+"/"+e.Asset, dst, e.Size); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dst); string(got) != string(pkg) {
		t.Fatalf("read %q", got)
	}
	// a setting still wins (the published catalog, for instance)
	if _, err := h.settings.update([]byte(`{"catalog_url":"https://example.org/catalog.json"}`)); err != nil {
		t.Fatal(err)
	}
	if u := mm.catalogURL(); u != "https://example.org/catalog.json" {
		t.Fatalf("the setting lost to the bundle: %s", u)
	}
}

// Installed and removed again before an Apply: nothing for Live to see.
func TestPendingCancels(t *testing.T) {
	mm := &modMgr{h: &Host{dataDir: t.TempDir()}}
	mm.addPending("Filter updated")
	mm.addPending("GATE installed")
	mm.addPending("GATE removed")
	mm.addPending("OB-Xd removed")
	if got := strings.Join(mm.pending, ", "); got != "Filter updated, OB-Xd removed" {
		t.Fatalf("pending: %s", got)
	}
}

// The same version packed again by Pung (a higher revision) is an update; an
// older catalog, or the same package, is not.
func TestUpdateForCountsPungsRevision(t *testing.T) {
	entry := func(v string, rev int) catalogEntry { return catalogEntry{Version: v, Rev: rev} }
	cases := []struct {
		inst    string
		instRev int
		e       catalogEntry
		want    bool
	}{
		{"1.0.0", 1, entry("1.0.1", 0), true},  // a newer version
		{"1.0.0", 1, entry("1.0.0", 0), false}, // the same, a catalog with no revisions
		{"1.0.0", 1, entry("1.0.0", 1), false},
		{"1.0.0", 1, entry("1.0.0", 2), true}, // packed again
		{"1.0.0", 2, entry("1.0.0", 2), false},
		{"1.0.1", 1, entry("1.0.0", 5), false}, // never back to an older version
		{"1.0.0", 3, entry("1.0.1", 1), true},  // a new version starts over
	}
	for _, c := range cases {
		if got := updateFor(c.inst, c.instRev, c.e); got != c.want {
			t.Errorf("installed %s r%d, catalog %s r%d: update %v, want %v", c.inst, c.instRev, c.e.Version, c.e.Rev, got, c.want)
		}
	}
	dir := t.TempDir()
	if moduleRev(dir) != 1 {
		t.Fatal("a module that names no revision is revision 1")
	}
	os.MkdirAll(filepath.Join(dir, "PUNG-BUILD"), 0o755)
	os.WriteFile(filepath.Join(dir, "PUNG-BUILD", "REV"), []byte("3\n"), 0o644)
	if moduleRev(dir) != 3 {
		t.Fatalf("revision %d, want 3", moduleRev(dir))
	}
}

// The Modules page shows a module's limits (limits.go): one at a time, an
// emulator. Only the modules that have one carry it.
func TestModuleLimitsOnRows(t *testing.T) {
	if l := limitsOf("xenia"); l == nil || l.One != "waits" || !l.Emulator {
		t.Errorf("xenia: %+v, want one at a time (waits), an emulator", l)
	}
	if l := limitsOf("jp8000"); l == nil || l.One != "refuses" {
		t.Errorf("jp8000: %+v, want one at a time (refuses)", l)
	}
	if l := limitsOf("plaits"); l != nil {
		t.Errorf("plaits has limits %+v, want none", l)
	}
}

// Update all: every module with an update is queued, as its own Update
// would be; one that is up to date, not installed, or not an instrument or
// an effect is not; a second press queues nothing again (the first jobs are
// on their way), and the queue holds more modules than any catalog has.
func TestUpdateAll(t *testing.T) {
	mods := t.TempDir()
	put := func(id, version string) {
		d := filepath.Join(mods, "sound_generators", id)
		js := `{"id":"` + id + `","name":"` + id + `","version":"` + version + `","component_type":"sound_generator"}`
		os.MkdirAll(d, 0o755)                                            //nolint:errcheck
		os.WriteFile(filepath.Join(d, "module.json"), []byte(js), 0o644) //nolint:errcheck
	}
	put("old1", "1.0.0")
	put("old2", "0.2.0")
	put("same", "2.0.0")
	h := &Host{dataDir: t.TempDir(), modulesDir: mods, settings: loadSettings(t.TempDir())}
	mm := &modMgr{h: h, jobs: map[string]*modJob{}, queue: make(chan string, modQueueCap)}
	mm.cat = &catalogDoc{Modules: []catalogEntry{
		{ID: "old1", Name: "old1", Version: "1.0.1", ComponentType: "sound_generator"},
		{ID: "old2", Name: "old2", Version: "0.3.0", ComponentType: "sound_generator"},
		{ID: "same", Name: "same", Version: "2.0.0", ComponentType: "sound_generator"},
		{ID: "new", Name: "new", Version: "1.0.0", ComponentType: "sound_generator"},
		{ID: "tool", Name: "tool", Version: "9.0.0", ComponentType: "utility"},
	}}
	queued, failed := mm.updateAll()
	sort.Strings(queued)
	if strings.Join(queued, ",") != "old1,old2" || len(failed) != 0 {
		t.Fatalf("queued %v, failed %v; want old1, old2", queued, failed)
	}
	if len(mm.queue) != 2 || mm.jobs["old1"].Action != "update" || mm.jobs["old2"].State != "queued" {
		t.Fatalf("queue %d, jobs %+v %+v", len(mm.queue), mm.jobs["old1"], mm.jobs["old2"])
	}
	if again, _ := mm.updateAll(); len(again) != 0 || len(mm.queue) != 2 {
		t.Fatalf("a second press queued %v (queue %d)", again, len(mm.queue))
	}
	if modQueueCap < 1000 {
		t.Fatalf("the queue holds %d: a catalog has more modules", modQueueCap)
	}
}
