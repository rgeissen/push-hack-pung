package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
)

// paramTablesOfProbes: every module's table, made as `make params` makes it (TestWriteParamTables)
func paramTablesOfProbes(t *testing.T) map[string]paramTable {
	t.Helper()
	reg, err := builtinRegistry()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]paramTable{}
	for id, v := range cardShotProbes(t) {
		if v.Probe == nil {
			continue
		}
		rec := v.Probe
		cm := buildMeta(id, func(k string) (string, bool) { x, ok := rec.Meta[k]; return x, ok })
		if cm == nil {
			continue
		}
		out[id] = paramTableOf(id, cm, reg, v.Key, rec.Meta)
	}
	return out
}

// PUNG_PARAMS=<dir>: every module's parameter table, one file each (<id>.json), from the probe records the
// catalog's pictures are drawn from (make params; scripts/catalog-params.py names them in the catalog)
func TestWriteParamTables(t *testing.T) {
	dir := os.Getenv("PUNG_PARAMS")
	if dir == "" {
		t.Skip("PUNG_PARAMS=<dir> to write them")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	n := 0
	for id, tb := range paramTablesOfProbes(t) {
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false) // ("SQR<" as Braids names it)
		enc.SetIndent("", " ")
		if err := enc.Encode(tb); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, id+".json"), b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		n++
	}
	t.Logf("%d parameter tables in %s", n, dir)
}

// Every module's table: made the same every time (its checksum is what the catalog signs), every row an element
// and its number the registry's, the module's own declared defaults and nothing a probe read (an emulator's
// initial values are its firmware's factory sound), and a table differs from itself in nothing.
func TestEveryParamTable(t *testing.T) {
	a, b := paramTablesOfProbes(t), paramTablesOfProbes(t)
	reg, _ := builtinRegistry()
	numbered, rows := 0, 0
	for id, ta := range a {
		ja, _ := json.Marshal(ta)
		jb, _ := json.Marshal(b[id])
		if string(ja) != string(jb) {
			t.Fatalf("%s: two makings of its table differ", id)
		}
		if d := ta.differences(ta); len(d) != 0 {
			t.Fatalf("%s: its table differs from itself: %v", id, d)
		}
		kinds := reg.Modules[id]
		for _, r := range ta.Params {
			rows++
			if !slices.Contains([]string{"knob", "switch", "list", "stepper", "fact"}, r.Element) {
				t.Errorf("%s %s: element %q", id, r.Key, r.Element)
			}
			if r.Number != nil {
				numbered++
				if kinds[ta.Kind][*r.Number] != r.Key {
					t.Errorf("%s %s: number %d is not its place in the registry", id, r.Key, *r.Number)
				}
			}
		}
		if cardShotEmulators[id] {
			if strings.Contains(string(ja), `"initial"`) {
				t.Errorf("%s: an emulator's table carries values a probe read", id)
			}
		}
	}
	t.Logf("%d tables, %d controls, %d of them numbered by the registry", len(a), rows, numbered)
	if len(a) < 100 || numbered < 1000 {
		t.Fatalf("only %d tables and %d numbered controls", len(a), numbered)
	}
}

// A deployment compares what its own module answers with the catalog's table: the release's copy is read where it
// carries one, another is fetched by its checksum and taken only as named; GET /api/params says the instrument is as
// its table says, and names every difference where it is not (a range, an option, a control gone or new).
func TestADeploymentIsComparedWithItsTables(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	oldKey, oldURL, oldCat, oldShip := packKey, packURL, bundledCatalog, shippedDir
	defer func() { packKey, packURL, bundledCatalog, shippedDir = oldKey, oldURL, oldCat, oldShip }()
	packKey = pub
	ship := t.TempDir()
	shippedDir = func() string { return ship }
	bundledCatalog = func() string { return "" }

	// two instruments with a probe: x as its table says, y with a range moved and a control gone since
	meta := func(params string) map[string]string {
		return map[string]string{"chain_params": params}
	}
	xp := `[{"key":"cut","name":"Cutoff","type":"float","min":0,"max":1},{"key":"wave","name":"Wave","type":"enum","options":["Saw","Square","Tri"]}]`
	yNow := `[{"key":"drive","name":"Drive","type":"float","min":0,"max":2}]`
	yThen := `[{"key":"drive","name":"Drive","type":"float","min":0,"max":1},{"key":"tone","name":"Tone","type":"float","min":0,"max":1}]`
	screenMu.Lock()
	old := screenResults
	screenResults = map[string]screenVerdict{"x": {OK: true, Probe: &probeRecord{Meta: meta(xp)}}, "y": {OK: true, Probe: &probeRecord{Meta: meta(yNow)}}}
	screenMu.Unlock()
	defer func() { screenMu.Lock(); screenResults = old; screenMu.Unlock() }()
	table := func(id, params string) []byte {
		cm := buildMeta(id, func(k string) (string, bool) { v, ok := meta(params)[k]; return v, ok })
		b, _ := json.MarshalIndent(paramTableOf(id, cm, nil, "probe", meta(params)), "", " ")
		return b
	}
	xt, yt := table("x", xp), table("y", yThen)
	// the release carries x's table; y's is fetched
	os.MkdirAll(filepath.Join(ship, "catalog", "params"), 0o755)                  //nolint:errcheck
	os.WriteFile(filepath.Join(ship, "catalog", "params", sumHex(xt)), xt, 0o644) //nolint:errcheck
	files := map[string][]byte{"/catalog/params/" + sumHex(yt): yt}
	ents := []map[string]any{
		{"id": "x", "version": "1.0", "component_type": "sound_generator", "asset": "modules/x.tar.gz", "sha256": strings.Repeat("a", 64), "params": sumHex(xt)},
		{"id": "y", "version": "1.0", "component_type": "audio_fx", "asset": "modules/y.tar.gz", "sha256": strings.Repeat("b", 64), "params": sumHex(yt)},
		// a table whose bytes are not the ones named: never taken
		{"id": "z", "version": "1.0", "component_type": "audio_fx", "asset": "modules/z.tar.gz", "sha256": strings.Repeat("c", 64), "params": strings.Repeat("d", 64)},
	}
	files["/catalog/params/"+strings.Repeat("d", 64)] = []byte(`{"pung_params":1,"module":"z","params":[]}`)
	// w is in the catalog and not installed here: its table is fetched when a page asks for it, not before
	wt := table("w", xp)
	files["/catalog/params/"+sumHex(wt)] = wt
	ents = append(ents, map[string]any{"id": "w", "version": "1.0", "component_type": "audio_fx", "asset": "modules/w.tar.gz", "sha256": strings.Repeat("e", 64), "params": sumHex(wt)})
	doc, _ := json.Marshal(map[string]any{"catalog_version": 1, "platform": packPlatform, "generated_at": "2026-12-21T12:00:00Z", "modules": ents})
	files["/catalog/catalog.json"] = doc
	files["/catalog/catalog.json.sig"] = []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, doc)))
	var askedMu sync.Mutex // (a page's request and Pung's own can come at once)
	count := map[string]int{}
	asked := func(path string) int {
		askedMu.Lock()
		defer askedMu.Unlock()
		return count[path]
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		askedMu.Lock()
		count[r.URL.Path]++
		askedMu.Unlock()
		if b, ok := files[r.URL.Path]; ok {
			w.Write(b) //nolint:errcheck
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	packURL = srv.URL + "/catalog/catalog.json"

	mods := t.TempDir()
	for _, id := range []string{"x", "y", "z"} {
		os.MkdirAll(filepath.Join(mods, "audio_fx", id), 0o755)                                                            //nolint:errcheck
		os.WriteFile(filepath.Join(mods, "audio_fx", id, "module.json"), []byte(`{"id":"`+id+`","name":"`+id+`"}`), 0o644) //nolint:errcheck
	}
	h := &Host{dataDir: t.TempDir(), modulesDir: mods, settings: loadSettings(t.TempDir())}
	mm := &modMgr{h: h}
	h.mods = mm
	mm.catalog(true)
	mm.syncParams(true)
	if asked("/catalog/params/"+sumHex(xt)) != 0 {
		t.Error("x's table, which the release carries as named, was fetched")
	}
	if mm.paramTableFor("z") != nil {
		t.Fatal("a table that is not the one named was taken")
	}
	if tb := mm.paramTableFor("y"); tb == nil || len(tb.Params) != 2 {
		t.Fatalf("y's table did not come: %+v", tb)
	}

	mux := http.NewServeMux()
	h.paramRoutes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/params", nil))
	var got struct {
		Same, Differ int
		Modules      []paramReport
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	by := map[string]paramReport{}
	for _, r := range got.Modules {
		by[r.Module] = r
	}
	if r := by["x"]; !r.Table || !r.Answered || !r.Same {
		t.Errorf("x, as its table says: %+v", r)
	}
	want := []string{"drive: max 1 / 2", "tone: in the table, not answered"}
	if r := by["y"]; !r.Table || r.Same || !reflect.DeepEqual(r.Differences, want) {
		t.Errorf("y's differences: %+v, want %v", r, want)
	}
	if r := by["z"]; r.Table || r.Same {
		t.Errorf("z, whose table never came: %+v", r)
	}
	if got.Same != 1 || got.Differ != 1 {
		t.Errorf("the counts: %d same, %d differ", got.Same, got.Differ)
	}
	if asked("/catalog/params/"+sumHex(wt)) != 0 {
		t.Error("the table of an instrument not installed here was fetched before anyone asked")
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/params/w", nil))
	if !strings.Contains(rec.Body.String(), `"from":"catalog"`) || asked("/catalog/params/"+sumHex(wt)) != 1 {
		t.Errorf("w's table, asked for by a page: %s (fetched %d times)", rec.Body.String(), asked("/catalog/params/"+sumHex(wt)))
	}
	// the table itself, for a page or an app: the catalog's
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/params/y", nil))
	if !strings.Contains(rec.Body.String(), `"from":"catalog"`) || !strings.Contains(rec.Body.String(), `"tone"`) ||
		!strings.Contains(rec.Body.String(), `"same":false`) || !strings.Contains(rec.Body.String(), `drive: max 1 / 2`) {
		t.Errorf("y's table served: %s", rec.Body.String())
	}
}

// Where a module answers no controls here (an emulator before its firmware), the model its catalog table declares
// stands in, and it is the very model the module's own answers make: for every module of the pack, the model built
// from its table (read back from the file the catalog carries) and the one built from its probe give the host the
// same parameters in the same order, so a device's class is what it will be once the firmware is there, from the start.
func TestATableStandsInForAModuleThatAnswersNothing(t *testing.T) {
	reg, _ := builtinRegistry()
	n := 0
	for id, v := range cardShotProbes(t) {
		if v.Probe == nil {
			continue
		}
		rec := v.Probe
		probe := buildMeta(id, func(k string) (string, bool) { x, ok := rec.Meta[k]; return x, ok })
		if noControls(probe) {
			continue
		}
		raw, _ := json.Marshal(paramTableOf(id, probe, reg, v.Key, rec.Meta))
		var tb paramTable
		if err := json.Unmarshal(raw, &tb); err != nil {
			t.Fatal(err)
		}
		model := paramModelOf(&tb)
		if model == nil {
			t.Fatalf("%s: its table builds no model", id)
		}
		if !reflect.DeepEqual(model.Order, probe.Order) {
			t.Fatalf("%s: the table's model orders its controls otherwise", id)
		}
		a, b := toVstParams(probe, "synth"), toVstParams(model, "synth")
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("%s: the host would be given other parameters from its table", id)
		}
		if !reflect.DeepEqual(banksFor(a, probe, "synth"), banksFor(b, model, "synth")) {
			t.Fatalf("%s: the host would be given other pages from its table", id)
		}
		n++
	}
	if n < 100 {
		t.Fatalf("only %d modules compared", n)
	}

	// a module that answered nothing, beside a catalog that names its table: the table's controls, said in the log
	h := &Host{dataDir: t.TempDir(), settings: loadSettings(t.TempDir())}
	mm := &modMgr{h: h}
	h.mods = mm
	xp := `[{"key":"cut","name":"Cutoff","type":"float","min":0,"max":1},{"key":"wave","name":"Wave","type":"enum","options":["Saw","Square"]}]`
	tb := paramTableOf("x", buildMeta("x", func(k string) (string, bool) {
		if k == "chain_params" {
			return xp, true
		}
		return "", false
	}), nil, "probe", map[string]string{"chain_params": xp})
	raw, _ := json.Marshal(tb)
	sum := sumHex(raw)
	os.MkdirAll(paramsRoot(h), 0o755)                           //nolint:errcheck
	os.WriteFile(filepath.Join(paramsRoot(h), sum), raw, 0o644) //nolint:errcheck
	mm.cat = &catalogDoc{Modules: []catalogEntry{{ID: "x", Params: sum}}}
	empty := buildMeta("x", func(k string) (string, bool) { return "[]", k == "chain_params" })
	got := h.standIn("x", empty)
	if noControls(got) || len(got.Order) != 2 || got.Params["wave"].Type != "enum" {
		t.Fatalf("no controls answered: the table did not stand in: %+v", got)
	}
	answered := buildMeta("x", func(k string) (string, bool) { return xp, k == "chain_params" })
	if h.standIn("x", answered) != answered {
		t.Fatal("a module that answered its controls was replaced by its table")
	}
}
