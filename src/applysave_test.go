package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Live is restarted only after the Set was saved, or where there was nothing to save; where the save could not be sent,
// nothing restarts and the player is asked (the review of 2026-12-09, P11).
func TestLiveIsNotRestartedWhereTheSetCouldNotBeSaved(t *testing.T) {
	if onComputer {
		t.Skip("a Push's Apply")
	}
	h := &Host{dataDir: t.TempDir(), settings: loadSettings(t.TempDir())}
	mm := &modMgr{h: h, jobs: map[string]*modJob{}}
	mux := http.NewServeMux()
	mm.routes(mux)
	old := saveSet
	t.Cleanup(func() { saveSet = old })
	saveSet = func() string { return "save: python3: not found" }
	r := httptest.NewRequest("POST", "/api/catalog/apply", strings.NewReader(`{}`))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 409 || !strings.Contains(w.Body.String(), `"unsaved":true`) {
		t.Fatalf("a Set that could not be saved: %d %s", w.Code, w.Body.String())
	}
	if _, err := os.Stat(filepath.Join(h.dataDir, restartLiveFlag)); err == nil {
		t.Fatal("Live's restart was asked for all the same")
	}
	for said, ok := range map[string]bool{"saved /data/Music/Ableton/Sets/a.als": true, "save: nothing written (no change since the Set was last saved)": true,
		"save: Live has no input port (not running?)": true, "save: exit status 127": false} {
		if saveOK(said) != ok {
			t.Errorf("%q: %v", said, !ok)
		}
	}
}
