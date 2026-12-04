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
	oldInit, oldSvc, oldLive, oldSave := push3Init, displayService, answerLive, saveSet
	defer func() { push3Init, displayService, answerLive, saveSet = oldInit, oldSvc, oldLive, oldSave }()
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
	answered, saved := 0, 0
	answerLive = func() bool { answered++; return true }
	// the Set is saved before every change, while the hook is still as it was
	hookAtSave := []bool{}
	saveSet = func() string { saved++; hookAtSave = append(hookAtSave, hooked()); return "saved test.als" }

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
	if onComputer { // (the Push's own start-up scripts: a computer has none, and says it is no Push)
		if s := state(); s["push"] != false {
			t.Fatalf("a computer says it is a Push that can get ready for an update: %v", s)
		}
		return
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
	if saved != 2 || !hookAtSave[0] || hookAtSave[1] {
		t.Fatalf("the Set was not saved before each restart: %d saves, hook in at each: %v", saved, hookAtSave)
	}
	// Live that does not come back is said, not taken as done
	answerLive = func() bool { return false }
	post(true)
	if s := settle(); s["ready"] != true || s["error"] == "" {
		t.Fatalf("Live that stayed away was not reported: %v", s)
	}
	answerLive = func() bool { answered++; return true }
	post(false)
	settle()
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

// The Set is saved before every restart of Live that Pung or its installer
// makes, by one script: Pung's card (osupdate.go), an Apply before core's
// restart-live.sh (modroutes.go; the installer's restart of Live is an Apply
// at Pung's start) and the installer's reactivation (installer/reactivate.go). The owner, 2026-12-02: "always automatically save
// the work before you do the restart". The answer to Live's questions is the
// same in Pung and the installer.
func TestTheSetIsSavedTheSameEverywhere(t *testing.T) {
	block := func(file, begin, end string) string {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		i := strings.Index(s, begin)
		if i < 0 {
			t.Fatalf("%s has no %q", file, begin)
		}
		j := strings.Index(s[i:], end)
		if j < 0 {
			t.Fatalf("%s has no %q after %q", file, end, begin)
		}
		return s[i : i+j+len(end)]
	}
	const b, e = "# save-the-set (begin)", "# save-the-set (end)"
	mine := block("osupdate.go", b, e)
	if block("../installer/reactivate.go", b, e) != mine {
		t.Error("the installer saves the Set differently from osupdate.go")
	}
	if !strings.Contains(mine, "0xB0,82,127") {
		t.Error("the save is not Push's Save button (CC 82)")
	}
	const ab, ae = "const answerRecoveryScript = `", "PY`"
	if block("osupdate.go", ab, ae) != block("../installer/reactivate.go", ab, ae) {
		t.Error("Pung and the installer answer Live's questions differently")
	}
	// the installer saves before Push Display's start, which restarts Live
	r := block("../installer/reactivate.go", "func reactivate()", "rememberPushID(root, addr)")
	if i, j := strings.Index(r, "root.run(saveSetScript)"), strings.Index(r, "enableService(root, svc"); i < 0 || i > j {
		t.Error("the installer does not save the Set before Push Display restarts Live")
	}
	// an Apply saves before core's restart-live.sh ends Live
	if r := block("modroutes.go", "func (mm *modMgr) afterStart", `exec.Command("/bin/sh", script)`); !strings.Contains(r, "saveSet()") {
		t.Error("an Apply does not save the Set before restart-live.sh ends Live")
	}
}
