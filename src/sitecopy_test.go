package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A module's own files go from one of a player's deployments to another
// through pung.live's page in their browser: pung.live may list them, read
// one and put one, and nothing more of a module's folder; another site may
// do none of it; and the player's switch closes it for pung.live too.
func TestSiteCopiesAModulesOwnFiles(t *testing.T) {
	was := siteCopyAllowed
	defer func() { siteCopyAllowed = was }()
	allowed := true
	siteCopyAllowed = func() bool { return allowed }

	for _, c := range []struct {
		method, path string
		ok           bool
	}{
		{"GET", "/api/assets", true},
		{"GET", "/api/catalog/vavra/assets", true},
		{"GET", "/api/catalog/vavra/assets/roms/mq_2_23.mid", true},
		{"PUT", "/api/catalog/vavra/assets/sounds/My Bank.mid", true},
		{"DELETE", "/api/catalog/vavra/assets/roms/mq_2_23.mid", false}, // taking one away is done on Pung's own page
		{"PUT", "/api/catalog/vavra/assets", false},
		{"GET", "/api/catalog/vavra/assets/roms/a/b", false},
		{"POST", "/api/assets", false},
	} {
		if got := siteCall(c.method, c.path); got != c.ok {
			t.Errorf("pung.live %s %s: %v, want %v", c.method, c.path, got, c.ok)
		}
	}
	req := func(method, path, origin string) *http.Request {
		r := httptest.NewRequest(method, "http://push.local:7720"+path, nil)
		r.Host = "push.local:7720"
		r.Header.Set("Origin", origin)
		return r
	}
	put := "/api/catalog/vavra/assets/roms/mq_2_23.mid"
	if code, _ := guarded(req("PUT", put, "https://pung.live"), false); code != 0 {
		t.Errorf("pung.live puts a file: refused (%d)", code)
	}
	if code, _ := guarded(req("PUT", put, "https://evil.example"), false); code == 0 {
		t.Errorf("another site puts a file: taken")
	}
	allowed = false // the player switched it off
	if siteCall("GET", "/api/assets") || siteCall("GET", put) || siteCall("PUT", put) {
		t.Errorf("switched off, and pung.live may still ask")
	}
	if code, _ := guarded(req("PUT", put, "https://pung.live"), false); code == 0 {
		t.Errorf("switched off, and pung.live's file is taken")
	}
	// (Pung's own page still may: the switch is about pung.live)
	if code, _ := guarded(req("PUT", put, "http://push.local:7720"), false); code != 0 {
		t.Errorf("Pung's own page puts a file: refused")
	}
	// pung.live cannot switch it on again
	if siteSettings["no_site_copy"] {
		t.Errorf("pung.live may change the switch that keeps it out")
	}
}

// What is handed out is a plain file in a folder the module declares:
// never its program, never a file outside, never one that begins with a dot.
func TestAssetHandedOut(t *testing.T) {
	root, data := t.TempDir(), t.TempDir()
	h := &Host{modulesDir: root, dataDir: data, settings: loadSettings(data)}
	mm := &modMgr{h: h, jobs: map[string]*modJob{}}
	dir := assetModule(t, root)
	os.MkdirAll(filepath.Join(dir, "roms", "sub"), 0o755)
	os.WriteFile(filepath.Join(dir, "roms", "cpu.bin"), []byte("hello"), 0o644)
	os.WriteFile(filepath.Join(dir, "roms", "my bank.bin"), []byte("mine"), 0o644)
	os.WriteFile(filepath.Join(dir, "roms", ".hidden.bin"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dir, "roms", "sub", "deep.bin"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(root, "secret.bin"), []byte("x"), 0o644)

	if p, err := mm.assetPath("jv", "roms", "cpu.bin"); err != nil || p != filepath.Join(dir, "roms", "cpu.bin") {
		t.Fatalf("its firmware: %q, %v", p, err)
	}
	for _, bad := range [][2]string{{"roms", "../dsp.so"}, {"roms", "../../../secret.bin"}, {"roms", ".hidden.bin"}, {"roms", "sub"},
		{"roms", "sub/deep.bin"}, {"roms", "nothing.bin"}, {".", "dsp.so"}, {"", "module.json"}, {"..", "secret.bin"}} {
		if p, err := mm.assetPath("jv", bad[0], bad[1]); err == nil {
			t.Errorf("%s/%s was handed out as %s", bad[0], bad[1], p)
		}
	}
	if _, err := mm.assetPath("nobody", "roms", "cpu.bin"); err == nil {
		t.Errorf("a module that is not installed")
	}
	// the listing names every file with its size, and which of them the module declares
	st := assetStates(dir)
	have := map[string]assetHave{}
	for _, f := range st[0].Have {
		have[f.Name] = f
	}
	if len(have) != 2 || !have["cpu.bin"].Declared || have["cpu.bin"].Size != 5 || have["my bank.bin"].Declared || have["my bank.bin"].Size != 4 {
		t.Errorf("what the folder holds: %+v", st[0].Have)
	}
	// and over the wire, through the routes
	mux := http.NewServeMux()
	mm.routes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	get := func(path string) (int, string) {
		r, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(b)
	}
	if code, body := get("/api/catalog/jv/assets/roms/cpu.bin"); code != 200 || body != "hello" {
		t.Errorf("the firmware over the wire: %d %q", code, body)
	}
	if code, body := get("/api/catalog/jv/assets/roms/my%20bank.bin"); code != 200 || body != "mine" {
		t.Errorf("a bank with a space in its name: %d %q", code, body)
	}
	if code, _ := get("/api/catalog/jv/assets/roms/..%2Fdsp.so"); code == 200 {
		t.Errorf("the module's program was handed out")
	}
	if code, body := get("/api/assets"); code != 200 || !strings.Contains(body, `"id":"jv"`) || !strings.Contains(body, `"my bank.bin"`) {
		t.Errorf("every module's files: %d %s", code, body)
	}
}
