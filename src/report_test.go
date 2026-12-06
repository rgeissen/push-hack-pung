package main

// report_test.go: the report a player sends when asking for help (report.go,
// reportkit.go): it says what helps and nothing private.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// log lines in the shapes Pung writes them (peers.go, peernet.go, peersync.go,
// peerstanding.go, netloop.go, portmap.go, netid.go, pair.go), with what a
// real deployment would have in them
const privateLog = `2026/12/06 14:03:20.101010 peers: at home: on :7722 for this player's other deployments
2026/12/06 14:03:21.123456 peers: Tom's Push is at 192.168.178.23:7722 now
2026/12/06 14:03:21.200000 peers: Tom's Push: Post "https://192.168.178.23:7722/peer/v1/exchange": dial tcp 192.168.178.23:7722: connect: no route to host
2026/12/06 14:03:22.000001 peers: dexed: syx/Rom1A.syx from Tom's MacBook (4104 bytes)
2026/12/06 14:03:22.500000 peers: osirus: firmware/Virus_TI.bin from Studio Laptop (524288 bytes)
2026/12/06 14:03:23.000001 peers: this deployment is called "Tom's Studio Push" in its account now (it was "Ableton Push")
2026/12/06 14:03:24.000001 peers: pung.live confirms this deployment is in that account (3f9a1c2e)
2026/12/06 14:03:24.500000 peers: this deployment is in the account 3f9a1c2e now (said yes at the machine)
2026/12/06 14:03:25.000001 network: the pack tomtom99 offered: bad signature
2026/12/06 14:03:26.000001 network: a newer pack (2026-12-05T10:00:00Z) came from SynthWizard
2026/12/06 14:03:27.000001 network: the router gave this deployment 84.163.22.101:7722 (NAT-PMP)
2026/12/06 14:03:28.000001 network: seeding braids (9f86d081)
2026/12/06 14:03:29.000001 peers: not at home: the router 3c:a6:2f:11:22:33 at 192.168.178.1, not this player's
2026/12/06 14:03:30.000001 peers: an unknown caller e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 was answered 403
2026/12/06 14:03:31.000001 pair: said the code from 2a02:810d:4b3f:a100:1c2e:3f4a:5b6c:7d8e and [fe80::1c2e:3fff:fe4a:5b6c%eth0]:7722
2026/12/06 14:03:32.000001 account: a mail went to tom.example@gmail.com
2026/12/06 14:03:33.000001 devices: plugin: open /Users/tomsmith/Library/Audio/Plug-Ins/VST3/Pung.vst3: permission denied
2026/12/06 14:03:33.500000 devices: plugin: open C:\Users\TomSmith\AppData\Local\Programs\Common\VST3\Pung.vst3: denied
2026/12/06 14:03:34.000001 secure: Toms-MacBook-Pro.local answers on https
2026/12/06 14:03:35.000001 pair: GET https://pung.live/v1/pair?code=ABCDEF&token=eyJhbGciOiJFZERTQSJ9eyJhY2NvdW50Ijoi
2026/12/06 14:03:36.000001 peers: grant {"account":"3f9a1c2e5d6b7a8c9d0e1f2a3b4c5d6e","serial":4}
2026/12/06 14:03:37.000001 network: this deployment is a member, nick tomtom
2026/12/06 14:03:38.000001 devices: 157 browser entries written
2026/12/06 14:03:39.000001 modules: tenebrae 0.0.4.1 installed
2026/12/06 14:03:40.000001 Pung listens on [::]:7720 and 127.0.0.1:7720
2026-12-06T11:02:10.123456: info: VST3: Steinberg::Vst::IComponent of /data/.vst3/Pung.vst3 has no parameters`

func privateData(t *testing.T, data string) {
	t.Helper()
	peer := filepath.Join(data, "peer")
	os.MkdirAll(peer, 0o755)
	os.WriteFile(filepath.Join(peer, "roster.json"), []byte(`[{"id":"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855","name":"Tom's Push","kind":"push"},
 {"id":"aa","name":"Tom's MacBook","kind":"mac"},{"id":"bb","name":"Studio Laptop","kind":"mac"},{"id":"cc","name":"push","kind":"push"}]`), 0o644)
	os.WriteFile(filepath.Join(peer, "network.json"), []byte(`{"nick":"tomtom","account":"3f9a1c2e5d6b7a8c9d0e1f2a3b4c5d6e"}`), 0o644)
}

// what must never be in a report
var privateWords = []string{"Tom", "tomtom", "SynthWizard", "Studio Laptop", "192.168.178.23", "192.168.178.1,", "84.163.22.101", "3f9a1c2e",
	"3c:a6:2f", "e3b0c44298fc1c149afbf4c", "2a02:810d", "fe80::1c2e", "tom.example", "gmail", "tomsmith", "TomSmith",
	"Toms-MacBook", "eyJhbGciOiJ"}

func TestRedactionLeavesNothingPrivate(t *testing.T) {
	data := t.TempDir()
	privateData(t, data)
	out := redactLog(privateLog, reportPrivate(localReader{}, reportPlaces{PungData: data}))
	for _, p := range privateWords {
		if strings.Contains(out, p) {
			t.Errorf("%q is in the report:\n%s", p, out)
		}
	}
	// and what helps stays: the kind of an address, the port, an id's start, a version, Live's own words
	for _, keep := range []string{"192.168.178.x:7722", "a public address:7722", "a hardware address", "e3b0c4…",
		"a public IPv6 address", "a link-local address", "an e-mail address", "/Users/…/Library", `C:\Users\…\AppData`,
		"a .local name", "token=…", "a deployment is at", "from a deployment (4104 bytes)", "from a deployment (524288 bytes)",
		"came from a member", "the pack a member offered", `called "a name"`, "peers: at home: on :7722", "157 browser entries",
		"tenebrae 0.0.4.1", "[::]:7720", "127.0.0.1:7720", "Steinberg::Vst::IComponent", "/data/.vst3/Pung.vst3", `"account":"…"`,
		"14:03:21.123456", "2026-12-06T11:02:10.123456"} {
		if !strings.Contains(out, keep) {
			t.Errorf("%q is not in the report:\n%s", keep, out)
		}
	}
	if n := strings.Count(out, "\n"); n != strings.Count(privateLog, "\n") {
		t.Errorf("lines were lost: %d of %d", n, strings.Count(privateLog, "\n"))
	}
}

// fact: a line of the report as text() writes it
func fact(k, v string) string { return fmt.Sprintf("  %-26s %s\n", k+":", v) }

// a stand-in Push: Pung with two devices and two instruments, a class file
// with devices of no parameters, Live started before it was written
func TestTheReportSaysWhatHelps(t *testing.T) {
	root := t.TempDir()
	data, mods := filepath.Join(root, "data"), filepath.Join(root, "modules")
	privateData(t, data)
	h := &Host{dataDir: data, modulesDir: mods}
	h.mods = &modMgr{h: h, jobs: map[string]*modJob{}}
	for id, v := range map[string]string{"braids": "1.2.0", "dexed": "0.9.1"} {
		d := filepath.Join(mods, "sound_generators", id)
		os.MkdirAll(d, 0o755)
		os.WriteFile(filepath.Join(d, "module.json"), []byte(`{"id":"`+id+`","version":"`+v+`"}`), 0o644)
	}
	was := devStats
	devStats = func() []map[string]any {
		return []map[string]any{{"name": "Braids", "late": uint32(3)}, {"name": "Dexed", "late": uint32(0)}}
	}
	defer func() { devStats = was }()

	classes := filepath.Join(root, "vst3", "Pung.vst3", "Contents", "Resources", "classes.json")
	os.MkdirAll(filepath.Dir(classes), 0o755)
	doc, _ := json.Marshal(map[string]any{"version": 1, "classes": []map[string]any{
		{"name": "Braids", "params": []map[string]any{{"name": "Timbre", "type": "float"}}},
		{"name": "Ghost", "params": []map[string]any{}},
		{"name": "Padded", "params": []map[string]any{{"name": "", "type": "pad"}}},
	}})
	os.WriteFile(classes, doc, 0o644)
	written := time.Now().Add(-10 * time.Minute)
	os.Chtimes(classes, written, written)
	h.contract.file = classes

	live := filepath.Join(root, "Ableton", "Live 13.0b29")
	os.MkdirAll(live, 0o755)
	os.MkdirAll(filepath.Join(root, "Ableton", "Live 13.0b25"), 0o755)
	prefs := append([]byte("junk\x0fVst3Preferences\x04\x00\x00\x00"), 0, 'x')
	os.WriteFile(filepath.Join(live, "Preferences.cfg"), prefs, 0o644)
	os.WriteFile(filepath.Join(live, "Log.txt"), []byte("2026-12-06T11:00:00.000001: info: Something else\n"+
		"2026-12-06T11:00:01.000001: info: VST3: scanning /data/.vst3/Pung.vst3 for Tom's Push\n"), 0o644)
	logf := filepath.Join(root, "pung.log")
	os.WriteFile(logf, []byte(privateLog+"\n"), 0o644)

	p := h.reportPlacesHere()
	p.Kind, p.PungLog, p.LiveConf, p.LiveSub = "push", logf, filepath.Join(root, "Ableton"), ""
	p.PushManager, p.RemoteScript = "127.0.0.1:1", "127.0.0.1:1"
	if p.Bundle != filepath.Join(root, "vst3", "Pung.vst3") {
		t.Fatalf("the bundle is not found from the class file: %s", p.Bundle)
	}
	liveAt := written.Add(-time.Hour)
	out := h.report(localReader{live: func() (time.Time, bool) { return liveAt, true }}, p)
	for _, want := range []string{
		"Made by Pung " + buildVersion + ", about a Push 3",
		"2 of 3 devices have no parameters in the class file",
		"Live started before Pung last wrote its devices",
		"Live's preferences have VST3 plugins switched off",
		"Live's preferences do not name the PushHack control surface",
		"The PushHack Remote Script does not answer while Live runs",
		"devices in Live:", "2: Braids (3 late blocks), Dexed",
		fact("instruments installed", "2"), "braids 1.2.0", "dexed 0.9.1",
		"13.0b29   (folders: 13.0b25, 13.0b29)",
		"3 devices, 2 with no parameters", fact("  with no parameters", "Ghost, Padded"),
		"BEFORE the class file was written",
		"not read (push-manager does not answer)",
		"Pung in Live's log (Live 13.0b29/Log.txt, the last 1 lines",
		"scanning /data/.vst3/Pung.vst3 for a deployment",
		"Pung's log (the last 26 lines)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the report does not say %q:\n%s", want, out)
		}
	}
	for _, p := range privateWords {
		if strings.Contains(out, p) {
			t.Errorf("%q is in the report", p)
		}
	}
	if strings.Contains(out, "Something else") {
		t.Errorf("Live's lines that do not name Pung are in the report")
	}

	// Live started after the class file: it has Pung's devices as written
	out = h.report(localReader{live: func() (time.Time, bool) { return written.Add(time.Minute), true }}, p)
	if strings.Contains(out, "Live started before") || !strings.Contains(out, "after the class file was written") {
		t.Errorf("Live started after the classes and the report says otherwise:\n%s", out)
	}
	// no class file, no plugin
	os.RemoveAll(filepath.Join(root, "vst3"))
	out = h.report(localReader{live: func() (time.Time, bool) { return time.Time{}, false }}, p)
	for _, want := range []string{"Pung's plugin (Pung.vst3) is not where Live looks for it", "class file, which Live builds Pung's devices from, is missing", fact("running", "no")} {
		if !strings.Contains(out, want) {
			t.Errorf("the report does not say %q:\n%s", want, out)
		}
	}
}

// the page's call: a file to save, with a name that says what it is
func TestTheReportIsAFileToSave(t *testing.T) {
	h := &Host{dataDir: t.TempDir()}
	mux := http.NewServeMux()
	h.reportRoutes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/report", nil))
	if rec.Code != 200 || !strings.Contains(rec.Header().Get("Content-Disposition"), `attachment; filename="pung-report-`) ||
		!strings.HasPrefix(rec.Body.String(), "Pung report, ") {
		t.Fatalf("%d %q\n%s", rec.Code, rec.Header().Get("Content-Disposition"), rec.Body.String())
	}
}

// the installer says the same, left out the same way: one file in both places
func TestTheReportKitIsTheInstallers(t *testing.T) {
	ours, err := os.ReadFile("reportkit.go")
	if err != nil {
		t.Fatal(err)
	}
	theirs, err := os.ReadFile(filepath.Join("..", "installer", "reportkit.go"))
	if err != nil {
		t.Skip("no installer beside this tree")
	}
	if !bytes.Equal(ours, theirs) {
		t.Fatal("src/reportkit.go and installer/reportkit.go differ: edit one, copy it over the other")
	}
}

// An empty Set holds no Pung device, and that alone is no fault: it stands out
// only beside a reason (seen on the owner's Push, 2026-12-06)
func TestAnEmptySetIsNoAlarm(t *testing.T) {
	f := &reportFacts{LiveRunning: true, DevicesKnown: true, PungRunning: "yes", VST3Scan: "on", Classes: 213}
	for _, s := range f.standsOut() {
		if strings.Contains(s, "no Pung device") {
			t.Fatalf("an empty Set was called out: %q", s)
		}
	}
	f.VST3Scan = "off"
	found := false
	for _, s := range f.standsOut() {
		found = found || strings.Contains(s, "no Pung device")
	}
	if !found {
		t.Fatal("no device with VST3 scanning off is not called out")
	}
}

// TestAJustStartedPungFindsItsPlugin: Pung writes its classes once its modules are probed, minutes
// after a start; a report saved before that (right after an install: when a player asks for help)
// named the plugin and the class file Live was using as missing (the owner's Push, 2026-12-07)
func TestAJustStartedPungFindsItsPlugin(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	os.MkdirAll(data, 0o755)
	h := &Host{dataDir: data, vst3Dir: filepath.Join(root, "vst3")}
	classes := livedevice.ClassesPath(h.vst3Dir, "Pung")
	os.MkdirAll(filepath.Dir(classes), 0o755)
	doc, _ := json.Marshal(map[string]any{"version": 1, "classes": []map[string]any{
		{"name": "Braids", "params": []map[string]any{{"name": "Timbre", "type": "float"}}}}})
	os.WriteFile(classes, doc, 0o644)

	p := h.reportPlacesHere() // (h.contract.file: not yet)
	if p.ClassFile != classes || p.Bundle != filepath.Join(root, "vst3", "Pung.vst3") {
		t.Fatalf("before the classes are written the report looks at %q and %q", p.ClassFile, p.Bundle)
	}
	p.Kind, p.PushManager, p.RemoteScript = "push", "127.0.0.1:1", "127.0.0.1:1"
	out := h.report(localReader{live: func() (time.Time, bool) { return time.Now(), true }}, p)
	for _, wrong := range []string{"not where Live looks", "class file, which Live builds Pung's devices from, is missing"} {
		if strings.Contains(out, wrong) {
			t.Errorf("a present plugin is reported as %q:\n%s", wrong, out)
		}
	}
}
