package main

// vst3scan_test.go: Live's VST3 scanning said, and turned on through
// push-manager with the Set saved first (vst3scan.go).

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func standInPrefs(t *testing.T, body []byte) {
	t.Helper()
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "Live 13.0b29"), 0o755)
	if body != nil {
		os.WriteFile(filepath.Join(dir, "Live 13.0b29", "Preferences.cfg"), body, 0o644)
	}
	was, wasComputer := liveConfigDir, onComputer
	liveConfigDir, onComputer = dir, false
	t.Cleanup(func() { liveConfigDir, onComputer = was, wasComputer })
}

func flagged(b byte) []byte {
	return append([]byte("junk\x0fVst3Preferences\x04\x00\x00\x00"), b, 'x')
}

func TestVst3ScanOffIsSaid(t *testing.T) {
	mux := http.NewServeMux()
	(&Host{}).vst3Routes(mux)
	said := func() string {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/push/vst3", nil))
		var st struct{ State string }
		json.Unmarshal(rec.Body.Bytes(), &st)
		if st.State != vst3Scan() {
			t.Fatalf("the page's call says %q, the status %q", st.State, vst3Scan())
		}
		return st.State
	}
	for _, c := range []struct {
		prefs []byte
		want  string
	}{{flagged(0), "off"}, {flagged(1), "on"}, {[]byte("a Preferences.cfg of another layout"), "unknown"}, {nil, "unknown"}} {
		standInPrefs(t, c.prefs)
		if got := said(); got != c.want {
			t.Errorf("%q: said %q, want %q", c.prefs, got, c.want)
		}
	}
	// a computer has no such switch: nothing is said
	onComputer = true
	if got := vst3Scan(); got != "" {
		t.Errorf("a computer says %q", got)
	}
}

// the Set is saved before push-manager is asked, its restart is waited for,
// and Live's question is answered after it
func TestVst3IsTurnedOnAfterTheSetIsSaved(t *testing.T) {
	standInPrefs(t, flagged(0))
	var mu sync.Mutex
	var order []string
	did := func(s string) { mu.Lock(); order = append(order, s); mu.Unlock() }
	busy := 2 // push-manager is busy for two looks
	pm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/vst3" {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if r.Method == "POST" {
			var b struct{ Enabled *bool }
			json.NewDecoder(r.Body).Decode(&b)
			if b.Enabled == nil || !*b.Enabled {
				t.Errorf("push-manager was asked for %v", b.Enabled)
			}
			order = append(order, "post")
			w.Write([]byte(`{"restarting":true}`))
			return
		}
		if busy > 0 {
			busy--
			w.Write([]byte(`{"state":"off","busy":true}`))
			return
		}
		w.Write([]byte(`{"state":"on","busy":false}`))
	}))
	defer pm.Close()
	wasURL, wasSave, wasLive := pushManagerURL, saveSet, answerLive
	pushManagerURL = pm.URL
	saveSet = func() string { did("save"); return "saved /data/Music/Ableton/Sets/x.als" }
	answerLive = func() bool { did("live"); return true }
	defer func() { pushManagerURL, saveSet, answerLive = wasURL, wasSave, wasLive }()

	mux := http.NewServeMux()
	(&Host{}).vst3Routes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/push/vst3", nil))
	if rec.Code != 202 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	end := time.Now().Add(20 * time.Second)
	for time.Now().Before(end) {
		if st := v3.status(); st["busy"] == false {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	st := v3.status()
	mu.Lock()
	defer mu.Unlock()
	if len(order) != 3 || order[0] != "save" || order[1] != "post" || order[2] != "live" {
		t.Fatalf("the steps came as %v", order)
	}
	if st["error"] != "" || st["live"] != true {
		t.Fatalf("%v", st)
	}
	if busy != 0 {
		t.Fatalf("Live's question was answered before push-manager was through")
	}
}
