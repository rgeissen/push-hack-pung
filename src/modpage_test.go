package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// A module's page is handed the plain fields of its state and of its ui_state, as Schwung's manager hands it the
// state's: Vivace's page reads every control and every route's depth from fields that change at every reading, so on
// a Push, a Mac and a PC they are answered beside the state a host saves (a state that held them would make every
// sound look edited), and the page must find them all the same.
func TestAPageIsHandedItsUIStateBesideTheState(t *testing.T) {
	vals := map[string]any{}
	addPlainFields(vals, "synth", `{"v":2,"name":"Pad","gain":100,"edits":{"x":1},"tables":[1]}`)
	addPlainFields(vals, "synth", `{"page":1,"ui_rev":7,"ui":"0.5,1,2","ui_mod":"3:-0.50:1;17:0.70","ui_busy":0,"on":true}`)
	want := map[string]string{"synth:name": "Pad", "synth:gain": "100", "synth:ui_rev": "7", "synth:ui": "0.5,1,2",
		"synth:ui_mod": "3:-0.50:1;17:0.70", "synth:ui_busy": "0", "synth:on": "1"}
	for k, v := range want {
		if vals[k] != v {
			t.Errorf("%s = %v, want %q", k, vals[k], v)
		}
	}
	for _, k := range []string{"synth:edits", "synth:tables"} {
		if _, ok := vals[k]; ok {
			t.Errorf("%s is not a plain field, and was handed over", k)
		}
	}
	addPlainFields(vals, "synth", "") // (a module that answers no ui_state)
	addPlainFields(vals, "synth", "not json")
	if vals["synth:ui_rev"] != "7" {
		t.Error("an empty or broken answer changed what was there")
	}
}

// A module's page runs sandboxed, so its own fetch of the file its engine wrote for it comes from another origin:
// those files, and only those, answer it. The rest of a module's folder (an emulator's firmware is there) never does.
func TestOnlyAPagesOwnDataIsOpenToItsSandbox(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "sound_generators", "syn")
	os.MkdirAll(filepath.Join(dir, "remote"), 0o755)                                                                               //nolint:errcheck
	os.MkdirAll(filepath.Join(dir, "roms"), 0o755)                                                                                 //nolint:errcheck
	os.WriteFile(filepath.Join(dir, "module.json"), []byte(`{"id":"syn","name":"Syn","component_type":"sound_generator"}`), 0o644) //nolint:errcheck
	os.WriteFile(filepath.Join(dir, "remote", "live-1-0.json"), []byte(`{"rev":1}`), 0o644)                                        //nolint:errcheck
	os.WriteFile(filepath.Join(dir, "roms", "firmware.json"), []byte(`{}`), 0o644)                                                 //nolint:errcheck
	os.WriteFile(filepath.Join(dir, "web_ui.html"), []byte(`<!doctype html>`), 0o644)                                              //nolint:errcheck
	h := &Host{modulesDir: root, settings: loadSettings(t.TempDir())}
	mux := http.NewServeMux()
	h.webRoutes(mux)
	for path, open := range map[string]bool{
		"/modules/syn/remote/live-1-0.json": true,
		"/modules/syn/roms/firmware.json":   false,
		"/modules/syn/web_ui.html":          false,
		"/modules/syn/module.json":          false,
	} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 {
			t.Fatalf("%s: %d", path, w.Code)
		}
		if got := w.Header().Get("Access-Control-Allow-Origin") == "*"; got != open {
			t.Errorf("%s open to any origin: %v, want %v", path, got, open)
		}
	}
	for _, rel := range []string{"remote/../roms/x.json", "remote/sub/x.json", "remote/live.txt", "remoteX.json"} {
		if pageDataFile(filepath.Clean(rel)) {
			t.Errorf("%s counted as a page's data", rel)
		}
	}
}
