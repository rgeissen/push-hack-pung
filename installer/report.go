package main

// report.go: what the installer did, as a file a player can send when asking
// for help (the footer's "Save a report"). Until 2026-12-02 a player who got
// stuck had nothing to show but a screenshot (Kago, on Discord). It holds the
// installer's own steps and what came back, the Push's answers (versions, the
// address it was found at) and nothing secret: no key, no key's text, no file
// path of this computer.
//
// Since 2026-12-06 it says how the Push stands too, read over SSH: Pung, Live
// and Push Hack, and Pung's latest log lines (a player after a fresh install,
// Tom, had devices in Live with "no parameters" and nothing to send that said
// why). That part is the report Pung's own page saves (reportkit.go is the
// same file in src/ and here), and the whole report goes through its
// redaction: no names, no accounts, addresses and ids shortened.

import (
	"encoding/json"
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

var notes struct {
	mu    sync.Mutex
	lines []string
}

// note: one line for the report (the newest 500 are kept)
func note(format string, a ...any) {
	notes.mu.Lock()
	defer notes.mu.Unlock()
	notes.lines = append(notes.lines, time.Now().Format("15:04:05.000 ")+fmt.Sprintf(format, a...))
	if len(notes.lines) > 500 {
		notes.lines = notes.lines[len(notes.lines)-500:]
	}
}

func report() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Pung Installer %s, %s/%s, %s\n\n", version, runtime.GOOS, runtime.GOARCH, time.Now().Format(time.RFC3339))
	st.mu.Lock()
	what := map[string]any{"target": st.Target, "phase": st.Phase, "addr": st.Addr, "error": st.Error, "error_why": st.ErrorWhy,
		"online": st.Online, "push_hack_ref": st.Manifest.PushHack.Ref, "searched": st.Searched, "found": st.Found,
		"local_net_denied": st.LocalNetDenied, "updated": st.Updated, "did": st.Did, "steps": st.Steps, "push": st.Push, "mac": st.Mac,
		"key": st.KeyName != ""}
	if st.Latest != nil {
		what["latest"] = st.Latest.Version
	}
	st.mu.Unlock()
	raw, _ := json.MarshalIndent(what, "", "  ")
	b.Write(raw)
	b.WriteString("\n\nWhat happened:\n")
	notes.mu.Lock()
	for _, l := range notes.lines {
		b.WriteString(l + "\n")
	}
	notes.mu.Unlock()
	push, private := pushReport()
	b.WriteString("\n\n======== On the Push ========\n\n" + push)
	return redactLog(b.String(), private)
}

// pushReport: the Push's side, read over SSH, when this installer has a Push
// it may talk to (and the names to leave out that the Push's data holds)
func pushReport() (string, map[string]string) {
	st.mu.Lock()
	sg, addr, target := st.signer, st.Addr, st.Target
	st.mu.Unlock()
	if sg == nil || target == "mac" || target == "move" {
		return "No Push was let in to this computer yet: nothing was read from one.\n", nil
	}
	c, err := dial(addr, "root", sg)
	if err != nil {
		return "The Push did not answer: " + err.Error() + "\n", nil
	}
	defer c.Close()
	r := sshReader{run: c.run}
	p := pushPlaces(userDataDir(c))
	return pushReportText(r, p), reportPrivate(r, p)
}

// pushPlaces: where Pung, Live and Push Hack keep things on a Push (src/place_other.go, bootreq.go)
func pushPlaces(ud string) reportPlaces {
	ph := ud + "/push-hack"
	return reportPlaces{Kind: "push", PungLog: ph + "/logs/pung.log", PungData: ph + "/data/pung", PungHack: ph + "/hacks/pung/hack.json",
		PungPort: 7720, Bundle: "/data/.vst3/Pung.vst3", ClassFile: "/data/.vst3/Pung.vst3/Contents/Resources/classes.json",
		LiveConf: "/data/.config/Ableton", PushManager: "127.0.0.1:7701", RemoteScript: "127.0.0.1:7704"}
}

func pushReportText(r reportReader, p reportPlaces) string {
	f := reportFacts{By: "the Pung Installer " + version}
	gatherReport(r, p, &f)
	return f.text()
}

// sshReader: the Push, read through commands over SSH (python3 is on every
// Push, as liveBack and restart-live.sh use it)
type sshReader struct {
	run     func(string) (string, error)
	liveExe string // Live's program ("": the Push's own; a test's stand-in)
}

func (r sshReader) read(p string) ([]byte, error) {
	out, err := r.run("cat " + shellQuote(p) + " 2>/dev/null")
	return []byte(out), err
}

func (r sshReader) tail(p string, n int) (string, error) {
	return r.run(fmt.Sprintf("test -f %[1]s && tail -n %d %[1]s 2>/dev/null", shellQuote(p), n))
}

func (r sshReader) match(p, re string, n int) (string, error) {
	return r.run(fmt.Sprintf("test -f %[1]s && { grep -a -i -E %[2]s %[1]s 2>/dev/null | tail -n %[3]d; }", shellQuote(p), shellQuote(re), n))
}

func (r sshReader) modTime(p string) (time.Time, bool) {
	out, err := r.run(`python3 -c 'import os,sys; print(os.path.getmtime(sys.argv[1]))' ` + shellQuote(p) + " 2>/dev/null")
	if err != nil {
		return time.Time{}, false
	}
	s, err := strconv.ParseFloat(strings.TrimSpace(out), 64)
	if err != nil {
		return time.Time{}, false
	}
	return time.Unix(0, int64(s*1e9)), true
}

func (r sshReader) subdirs(dir string) []string {
	out, err := r.run("cd " + shellQuote(dir) + " 2>/dev/null && ls -1p")
	if err != nil {
		return nil
	}
	var dirs []string
	for _, l := range strings.Split(out, "\n") {
		if strings.HasSuffix(l, "/") {
			dirs = append(dirs, strings.TrimSuffix(l, "/"))
		}
	}
	return dirs
}

func (r sshReader) get(url string) ([]byte, error) {
	out, err := r.run(`python3 -c 'import sys,urllib.request; sys.stdout.write(urllib.request.urlopen(sys.argv[1], timeout=8).read().decode("utf-8","replace"))' ` + shellQuote(url) + " 2>/dev/null")
	return []byte(out), err
}

// liveStart: as Pung's liveStarted reads it (src/classlock.go): Live's
// process, and its start in ticks after the boot
func (r sshReader) liveStart() (time.Time, bool) {
	exe := r.liveExe
	if exe == "" {
		exe = "/opt/push3/Live"
	}
	out, err := r.run(`python3 - ` + shellQuote(exe) + ` 2>/dev/null <<'PY'
import os, sys
exe = sys.argv[1].encode() + b"\0"
boot = 0
for l in open("/proc/stat"):
    if l.startswith("btime "): boot = int(l.split()[1])
for pid in os.listdir("/proc"):
    if not pid.isdigit(): continue
    try:
        if not open("/proc/%s/cmdline" % pid, "rb").read().startswith(exe): continue
        f = open("/proc/%s/stat" % pid).read().rsplit(")", 1)[1].split()
        print(boot + int(f[19]) / 100.0); break
    except OSError:
        pass
PY`)
	if err != nil {
		return time.Time{}, false
	}
	s, err := strconv.ParseFloat(strings.TrimSpace(out), 64)
	if err != nil {
		return time.Time{}, false
	}
	return time.Unix(0, int64(s*1e9)), true
}

func (r sshReader) answers(hostport string) bool {
	host, port, _ := strings.Cut(hostport, ":")
	_, err := r.run(fmt.Sprintf(`python3 -c 'import socket,sys; socket.create_connection((sys.argv[1], int(sys.argv[2])), timeout=1).close()' %s %s 2>/dev/null`, shellQuote(host), shellQuote(port)))
	return err == nil
}

func (r sshReader) hostname() string {
	out, _ := r.run("hostname 2>/dev/null || cat /etc/hostname 2>/dev/null")
	return strings.TrimSpace(out)
}
