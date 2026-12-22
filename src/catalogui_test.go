package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func sumHex(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

// The catalog brings an instrument's interface with it (2026-12-02: three
// instruments came in a catalog update and played on Pung's default pages,
// with no picture, until the next release would ship their files): a file
// the release shipped as named is not fetched; one that differs, or that the
// release does not have, is fetched and taken only with the checksum the
// signed catalog names; it is found before the shipped screen file and after
// the player's own; the pictures are served over the release's; and a release
// as new as that catalog clears them at its start.
func TestTheCatalogBringsAnInstrumentsInterface(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	oldKey, oldURL, oldCat, oldShip, oldVer := packKey, packURL, bundledCatalog, shippedDir, buildVersion
	defer func() {
		packKey, packURL, bundledCatalog, shippedDir, buildVersion = oldKey, oldURL, oldCat, oldShip, oldVer
	}()
	packKey, buildVersion = pub, "0.20.0"

	// what the release shipped: x's screen file and its picture
	ship := t.TempDir()
	shipScreen := []byte("// x as the release shipped it\npush.theme({ground: '#000'});\n")
	shipPic := []byte("\x89PNG x as shipped")
	os.MkdirAll(filepath.Join(ship, "overrides", "x"), 0o755)                                                                                              //nolint:errcheck
	os.MkdirAll(filepath.Join(ship, "screens", "x"), 0o755)                                                                                                //nolint:errcheck
	os.WriteFile(filepath.Join(ship, "overrides", "x", "push_ui.js"), shipScreen, 0o644)                                                                   //nolint:errcheck
	os.WriteFile(filepath.Join(ship, "screens", "x", "p-00.png"), shipPic, 0o644)                                                                          //nolint:errcheck
	os.WriteFile(filepath.Join(ship, "screens", "index.json"), []byte(`{"x":{"default":"p-00.png","pages":[{"file":"p-00.png","label":"Main"}]}}`), 0o644) //nolint:errcheck
	shippedDir = func() string { return ship }
	bundledCatalog = func() string { return "" }

	// the catalog: x's screen file changed since the release (its picture did
	// not), and y, which the release did not have, with a screen and a panel
	newScreen := []byte("// x, changed after the release\npush.theme({ground: '#111'});\n")
	yScreen := []byte("// y\npush.theme({ground: '#222'});\n")
	yPanel := []byte("\x89PNG y's panel")
	files := map[string][]byte{}
	for _, b := range [][]byte{newScreen, yScreen, yPanel, shipPic} {
		files["/catalog/ui/"+sumHex(b)] = b
	}
	ents := []map[string]any{
		{"id": "x", "version": "1.0", "component_type": "sound_generator", "asset": "modules/x.tar.gz", "sha256": strings.Repeat("a", 64),
			"interface": map[string]any{"files": map[string]string{"push_ui.js": sumHex(newScreen), "p-00.png": sumHex(shipPic)},
				"pictures": map[string]any{"default": "p-00.png", "pages": []map[string]string{{"file": "p-00.png", "label": "Main"}}}}},
		{"id": "y", "version": "1.0", "component_type": "audio_fx", "asset": "modules/y.tar.gz", "sha256": strings.Repeat("b", 64),
			"interface": map[string]any{"files": map[string]string{"push_ui.js": sumHex(yScreen), "panel.png": sumHex(yPanel)},
				"pictures": map[string]any{"panel": "panel.png"}}},
		// a file the catalog names that the server hands over changed: refused
		{"id": "z", "version": "1.0", "component_type": "audio_fx", "asset": "modules/z.tar.gz", "sha256": strings.Repeat("c", 64),
			"interface": map[string]any{"files": map[string]string{"panel.png": strings.Repeat("d", 64)}, "pictures": map[string]any{"panel": "panel.png"}}},
		// a name that is a path: never written anywhere
		{"id": "w", "version": "1.0", "component_type": "audio_fx", "asset": "modules/w.tar.gz", "sha256": strings.Repeat("e", 64),
			"interface": map[string]any{"files": map[string]string{"../../evil.png": sumHex(yPanel)}}},
		// drawn by a newer Pung alone (it calls what that release added), and what a Pung before 0.20.0 reads: neither is ours
		{"id": "v", "version": "1.0", "component_type": "audio_fx", "asset": "modules/v.tar.gz", "sha256": strings.Repeat("f", 64),
			"ui":        map[string]any{"files": map[string]string{"push_ui.js": sumHex(yScreen)}},
			"interface": map[string]any{"min_pung": "9.0.0", "files": map[string]string{"push_ui.js": sumHex(newScreen)}}},
	}
	files["/catalog/ui/"+strings.Repeat("d", 64)] = []byte("not the file named")
	const at = "2026-12-02T12:00:00Z"
	doc, _ := json.Marshal(map[string]any{"catalog_version": 1, "platform": packPlatform, "generated_at": at, "modules": ents})
	files["/catalog/catalog.json"] = doc
	files["/catalog/catalog.json.sig"] = []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, doc)))
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/catalog/ui/") && !strings.HasSuffix(r.URL.Path, strings.Repeat("d", 64)) {
			asked.Add(1) // (z's, which never matches, is asked at every sync)
		}
		b, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b) //nolint:errcheck
	}))
	defer srv.Close()
	packURL = srv.URL + "/catalog/catalog.json"

	data := t.TempDir()
	h := &Host{dataDir: data, settings: loadSettings(t.TempDir())}
	mm := &modMgr{h: h}
	h.mods = mm
	mm.catalog(true)
	mm.syncUI(true) // (catalogPack started one too: they take turns)
	root := uiRoot(h)

	read := func(id, name string) string { b, _ := os.ReadFile(filepath.Join(root, id, name)); return string(b) }
	if read("x", "push_ui.js") != string(newScreen) {
		t.Fatal("x's changed screen file was not taken")
	}
	if exists(filepath.Join(root, "x", "p-00.png")) {
		t.Error("x's picture, which the release has as named, was fetched")
	}
	if read("y", "push_ui.js") != string(yScreen) || read("y", "panel.png") != string(yPanel) {
		t.Fatal("y's interface did not come")
	}
	if exists(filepath.Join(root, "z", "panel.png")) {
		t.Fatal("a file that is not the one named was taken")
	}
	if exists(filepath.Join(root, "v")) {
		t.Fatal("a screen file for a newer Pung, or one for those before 0.20.0, was taken")
	}
	if _, err := os.Stat(filepath.Join(data, "evil.png")); err == nil || exists(filepath.Join(root, "w")) {
		t.Fatal("a name that is a path was written")
	}

	// the pictures: y's from the catalog, x's the release's, z none (its file never came)
	var idx map[string]uiPictures
	if err := json.Unmarshal(mm.uiPicturesIndex(), &idx); err != nil {
		t.Fatal(err)
	}
	if idx["y"].Panel != "panel.png" || idx["x"].Default != "p-00.png" {
		t.Errorf("the index: %+v", idx)
	}
	if _, ok := idx["z"]; ok {
		t.Error("z is pictured with a file that never came")
	}
	if p := mm.uiPicturePath("y", "panel.png"); p != filepath.Join(root, "y", "panel.png") {
		t.Errorf("y's panel is read from %q", p)
	}
	if p := mm.uiPicturePath("x", "p-00.png"); p != filepath.Join(ship, "screens", "x", "p-00.png") {
		t.Errorf("x's picture is read from %q", p)
	}
	if mm.uiPicturePath("x", "push_ui.js") != "" || mm.uiPicturePath("..", "p-00.png") != "" {
		t.Error("a screen file or a path outside is served as a picture")
	}

	// the screen file: the player's own first, then the catalog's, then the release's
	mods := t.TempDir()
	for _, id := range []string{"x", "y"} {
		os.MkdirAll(filepath.Join(mods, "audio_fx", id), 0o755)                                                            //nolint:errcheck
		os.WriteFile(filepath.Join(mods, "audio_fx", id, "module.json"), []byte(`{"id":"`+id+`","name":"`+id+`"}`), 0o644) //nolint:errcheck
	}
	own := filepath.Join(data, "overrides")
	ov := newOverrides(own, root, filepath.Join(ship, "overrides"))
	if s := ov.get(mods, "x"); s == nil || s.source != filepath.Join(root, "x", "push_ui.js") {
		t.Fatalf("x's screen file is %+v", s)
	}
	os.MkdirAll(filepath.Join(own, "x"), 0o755)                                           //nolint:errcheck
	os.WriteFile(filepath.Join(own, "x", "push_ui.js"), []byte("// the player's"), 0o644) //nolint:errcheck
	ov.forget("x")
	if s := ov.get(mods, "x"); s == nil || s.source != filepath.Join(own, "x", "push_ui.js") {
		t.Fatalf("the player's own screen file did not come first: %+v", s)
	}

	// nothing changed: nothing is fetched again
	before := asked.Load()
	mm.syncUI(true)
	if asked.Load() != before {
		t.Errorf("a sync with nothing new asked for %d files", asked.Load()-before)
	}

	// a release as new as that catalog ships its files itself: cleared at its start
	ownPack := filepath.Join(t.TempDir(), "catalog.json")
	os.WriteFile(ownPack, packDoc("2026-12-03T00:00:00+00:00"), 0o644) //nolint:errcheck
	bundledCatalog = func() string { return "file://" + ownPack }
	uiClearForRelease(h)
	if exists(root) {
		t.Fatal("a newer release's start left the catalog's interfaces in place")
	}
}
