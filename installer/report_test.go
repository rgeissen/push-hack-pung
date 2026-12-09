package main

// report_test.go: the report says how the Push stands (report.go,
// reportkit.go). The Push is a folder on this machine read through the same
// commands the installer sends over SSH (localRun, liveback_test.go), and Pung
// on it a stand-in that answers its calls.

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestTheReportSaysHowThePushStands(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the script is the Push's: it runs in a Push's (Linux) shell, never on a PC") // (Git Bash and Windows' python3 are not a Push)
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3 here")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/status":
			fmt.Fprint(w, `{"ok":true,"version":"0.10.3"}`)
		case "/api/devices":
			fmt.Fprint(w, `{"devices":[{"id":1,"name":"Braids","late":0},{"id":2,"name":"Ghost","late":4}]}`)
		case "/api/catalog":
			fmt.Fprint(w, `{"ok":true,"modules":[{"id":"braids","installed":"1.2.0"},{"id":"surge","installed":""},{"id":"ghost","installed":"0.1.0"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	port := srv.Listener.Addr().(*net.TCPAddr).Port

	ud := t.TempDir()
	p := pushPlaces(ud)
	put := func(path, body string) {
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put(p.PungHack, fmt.Sprintf(`{"id":"pung","version":"0.10.3","port":%d}`, port))
	put(p.PungLog, "2026/12/06 14:03:21.123456 peers: Tom's Push is at 192.168.178.23:7722 now\n2026/12/06 14:03:22.000000 devices: 157 browser entries written\n")
	put(filepath.Join(p.PungData, "peer", "roster.json"), `[{"id":"aa","name":"Tom's Push","kind":"push"}]`)
	p.Bundle = filepath.Join(ud, "vst3", "Pung.vst3")
	p.ClassFile = filepath.Join(p.Bundle, "Contents", "Resources", "classes.json")
	cls, _ := json.Marshal(map[string]any{"classes": []map[string]any{{"name": "Braids", "params": []map[string]any{{"type": "float"}}}, {"name": "Ghost", "params": []any{}}}})
	put(p.ClassFile, string(cls))
	p.LiveConf = filepath.Join(ud, "config", "Ableton")
	put(filepath.Join(p.LiveConf, "Live 13.0b29", "Preferences.cfg"), "x\x0fVst3Preferences\x04\x00\x00\x00\x01PushHack")
	put(filepath.Join(p.LiveConf, "Live 13.0b29", "Log.txt"), "2026-12-06T11:00:01.000001: info: VST3: scanning /data/.vst3/Pung.vst3\nother\n")
	p.PushManager, p.RemoteScript = "127.0.0.1:1", "127.0.0.1:1"

	r := sshReader{run: localRun, liveExe: "/no/such/Live"}
	out := redactLog(pushReportText(r, p), reportPrivate(r, p))
	for _, want := range []string{
		"Made by the Pung Installer " + version + ", about a Push 3",
		"0.10.3", "2: Braids, Ghost (4 late blocks)", "braids 1.2.0", "ghost 0.1.0",
		"1 of 2 devices have no parameters in the class file",
		"13.0b29", "VST3 plugins:", "on (Live's preferences)", "control surface:  named in Live's preferences",
		"Remote Script answers:", "VST3: scanning /data/.vst3/Pung.vst3",
		"peers: a deployment is at 192.168.178.x:7722 now", "157 browser entries written",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the report does not say %q:\n%s", want, out)
		}
	}
	for _, p := range []string{"Tom", "192.168.178.23", "surge"} {
		if strings.Contains(out, p) {
			t.Errorf("%q is in the report:\n%s", p, out)
		}
	}

	// Pung down: what is on the Push is still said, and that Pung does not answer
	srv.Close()
	out = pushReportText(r, p)
	for _, want := range []string{"Pung is not running.", "not known (Pung does not answer)", "0.10.3"} {
		if !strings.Contains(out, want) {
			t.Errorf("with Pung down the report does not say %q:\n%s", want, out)
		}
	}
}

// with no Push let in, the report says so and nothing is read
func TestTheReportWithoutAPush(t *testing.T) {
	st.mu.Lock()
	sg := st.signer
	st.signer = nil
	st.mu.Unlock()
	defer st.set(func() { st.signer = sg })
	if out := report(); !strings.Contains(out, "On the Push") || !strings.Contains(out, "No Push was let in") {
		t.Fatalf("%s", out)
	}
}
