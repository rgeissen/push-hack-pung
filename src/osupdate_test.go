package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Before an Ableton update (optional): Push Display's own service takes the
// hook out of the Push's start-up script (and puts it back), Live's question
// is answered, and the page is told how it stands. Stand-ins for the service
// and the script; nothing of a Push is touched.
func TestBeforeAnAbletonUpdate(t *testing.T) {
	if onMac {
		t.Skip("a Push's")
	}
	dir := t.TempDir()
	oldInit, oldSvc, oldLive := push3Init, displayService, answerLive
	defer func() { push3Init, displayService, answerLive = oldInit, oldSvc, oldLive }()
	push3Init = filepath.Join(dir, "push3")
	displayService = filepath.Join(dir, "push-hack-push-display")
	os.WriteFile(push3Init, []byte("#!/bin/sh\n# push-hack: push-display\nexport LD_PRELOAD=/data/push-hack/hacks/push-display/push_hook.so\nstart-stop-daemon\n"), 0o755) //nolint:errcheck
	// Push Display's service, as its stop and start change the script
	os.WriteFile(displayService, []byte(`#!/bin/sh
case "$1" in
stop) sed -i '/push_hook/d;/push-hack: push-display/d' "`+push3Init+`" ;;
start) sed -i '/start-stop-daemon/i export LD_PRELOAD=/x/push_hook.so' "`+push3Init+`" ;;
esac
`), 0o755) //nolint:errcheck
	answered := 0
	answerLive = func() bool { answered++; return true }

	mux := http.NewServeMux()
	(&Host{}).osUpdateRoutes(mux)
	state := func() map[string]any {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/push/os-update", nil))
		var s map[string]any
		json.Unmarshal(rec.Body.Bytes(), &s) //nolint:errcheck
		return s
	}
	post := func(ready bool) int {
		b, _ := json.Marshal(map[string]bool{"ready": ready})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/push/os-update", bytes.NewReader(b)))
		return rec.Code
	}
	settle := func() map[string]any {
		for i := 0; i < 100; i++ {
			if s := state(); s["busy"] == "" {
				return s
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("still busy")
		return nil
	}
	if s := state(); s["push"] != true || s["ready"] != false {
		t.Fatalf("before: %v", s)
	}
	if c := post(true); c != 202 {
		t.Fatalf("getting ready answered %d", c)
	}
	if s := settle(); s["ready"] != true || s["error"] != "" || s["live"] != true {
		t.Fatalf("after getting ready: %v", s)
	}
	if b, _ := os.ReadFile(push3Init); strings.Contains(string(b), "push_hook") {
		t.Fatal("the hook is still in the Push's start-up script")
	}
	post(false)
	if s := settle(); s["ready"] != false || answered != 2 {
		t.Fatalf("after changing its mind: %v (Live's question answered %d times)", s, answered)
	}
	// a service that does nothing: said, not taken as done
	os.WriteFile(displayService, []byte("#!/bin/sh\nexit 0\n"), 0o755) //nolint:errcheck
	post(true)
	if s := settle(); s["ready"] != false || s["error"] == "" {
		t.Fatalf("a hook that stayed was reported as gone: %v", s)
	}
	// nothing of the kind here: refused
	os.Remove(displayService) //nolint:errcheck
	if c := post(true); c != 409 {
		t.Fatalf("without Push Display: %d", c)
	}
}
