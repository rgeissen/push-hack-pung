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

// pung.live registers a player's deployments with each other and does
// nothing more (peers.go): its page may read who a deployment is, tell it
// which deployments belong together or that one no longer does, and read how
// the synchronizing stands. A module's own files are not pung.live's to list, read or put: what
// 0.6.8 allowed its page is taken back. Leaving the account, and asking for
// everything again, are done on Pung's own page.
func TestSiteRegistersAndNothingMore(t *testing.T) {
	for _, c := range []struct {
		method, path string
		ok           bool
	}{
		{"GET", "/api/peers", true},
		{"GET", "/api/peers/identity", true},
		{"POST", "/api/peers/register", true},
		{"POST", "/api/peers/dismiss", true},
		{"POST", "/api/wants/check", true},   // (ask pung.live now: it carries nothing)
		{"POST", "/api/network/take", false}, // (what is taken is never the page's to say)
		{"POST", "/api/peers/leave", false},
		{"POST", "/api/peers/again", false},
		{"GET", "/api/assets", false},
		{"GET", "/api/catalog/vavra/assets", false},
		{"GET", "/api/catalog/vavra/assets/roms/mq_2_23.mid", false},
		{"PUT", "/api/catalog/vavra/assets/sounds/My Bank.mid", false},
		{"DELETE", "/api/catalog/vavra/assets/roms/mq_2_23.mid", false},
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
	if code, _ := guarded(req("POST", "/api/peers/register", "https://pung.live"), false); code != 0 {
		t.Errorf("pung.live registers a player's deployments with each other: refused (%d)", code)
	}
	if code, _ := guarded(req("POST", "/api/peers/register", "https://evil.example"), false); code == 0 {
		t.Errorf("another site registers deployments: taken")
	}
	if code, _ := guarded(req("POST", "/api/peers/again", "https://pung.live"), false); code == 0 {
		t.Errorf("pung.live asks for everything again: taken")
	}
	if code, _ := guarded(req("PUT", "/api/catalog/vavra/assets/roms/mq_2_23.mid", "https://pung.live"), false); code == 0 {
		t.Errorf("pung.live puts a file: taken")
	}
	if code, _ := guarded(req("PUT", "/api/catalog/vavra/assets/roms/mq_2_23.mid", "http://push.local:7720"), false); code != 0 {
		t.Errorf("Pung's own page puts a file: refused")
	}
	// the switch that stops the synchronizing on a deployment is its player's alone
	if siteSettings["no_peer_sync"] {
		t.Errorf("pung.live may change the switch that stops the synchronizing")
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
