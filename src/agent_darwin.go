//go:build darwin

package main

// agent_darwin.go: Pung kept running on a Mac.
//
// On a Push a service starts Pung and Pung's own watcher starts it again when
// it ends (supervisor.go). On a Mac macOS does both: a launch agent of the
// player's own (~/Library/LaunchAgents/live.pung.plist, no administrator)
// starts Pung when they log in and again whenever it ends. Until this there
// was nobody: a Pung that ended left every Pung device in Live silent and its
// window white until someone started it by hand (2026-11-28).
//
//	pung -agent install [-data … -vst3-dir …]   write the agent and start Pung under it
//	pung -agent remove                          stop Pung and take the agent away
//	pung -agent status                          "running", "stopped" or "none"
//
// The Pung Installer calls the first (installer/mac.go). The agent runs this
// very program file with the flags given here.

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// agentLabel: the agent's name to macOS (PUNG_AGENT_LABEL: a test's own)
func agentLabel() string {
	if v := os.Getenv("PUNG_AGENT_LABEL"); v != "" {
		return v
	}
	return "live.pung"
}

func agentPlist() string {
	return filepath.Join(homeDir(), "Library", "LaunchAgents", agentLabel()+".plist")
}

// agentLog: where a Pung under the agent writes its log (PUNG_LOG says it to Pung)
func agentLog() string {
	if v := os.Getenv("PUNG_AGENT_LOG"); v != "" {
		return v
	}
	return filepath.Join(homeDir(), "Library", "Logs", "Pung", "pung.log")
}

func agentDomain() string { return "gui/" + strconv.Itoa(os.Getuid()) }

func xmlText(s string) string {
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(s)) //nolint:errcheck
	return b.String()
}

// agentDoc: the agent. Interactive: Pung renders a host's audio and must
// not be slowed as a background job is. KeepAlive: started again whenever it
// ends, two seconds apart at the least.
func agentDoc(exe string, args []string, logPath string) string {
	var a strings.Builder
	for _, s := range append([]string{exe}, args...) {
		a.WriteString("    <string>" + xmlText(s) + "</string>\n")
	}
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>Label</key><string>` + xmlText(agentLabel()) + `</string>
  <key>ProgramArguments</key><array>
` + a.String() + `  </array>
  <key>WorkingDirectory</key><string>` + xmlText(filepath.Dir(exe)) + `</string>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>ThrottleInterval</key><integer>2</integer>
  <key>ProcessType</key><string>Interactive</string>
  <key>EnvironmentVariables</key><dict>
    <key>PUNG_LOG</key><string>` + xmlText(logPath) + `</string>
` + agentEnv() + `  </dict>
  <key>StandardOutPath</key><string>` + xmlText(logPath) + `</string>
  <key>StandardErrorPath</key><string>` + xmlText(logPath) + `</string>
</dict></plist>
`
}

// agentEnv: more of the agent's environment, for a test that runs Pung as an installed one runs
// (PUNG_AGENT_ENV="A=1 B=2": macos/check-pack.py asks for freed memory to be scribbled over). An installed
// Pung has none.
func agentEnv() string {
	var b strings.Builder
	for _, kv := range strings.Fields(os.Getenv("PUNG_AGENT_ENV")) {
		if k, v, ok := strings.Cut(kv, "="); ok && k != "" {
			b.WriteString("    <key>" + xmlText(k) + "</key><string>" + xmlText(v) + "</string>\n")
		}
	}
	return b.String()
}

func launchctl(args ...string) (string, error) {
	out, err := exec.Command("/bin/launchctl", args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// agentState: "running", "stopped" (the agent is there, Pung is not up) or "none"
func agentState() string {
	out, err := launchctl("print", agentDomain()+"/"+agentLabel())
	if err != nil {
		return "none"
	}
	if strings.Contains(out, "state = running") {
		return "running"
	}
	return "stopped"
}

func agentGone() error {
	if agentState() == "none" {
		return nil
	}
	launchctl("bootout", agentDomain()+"/"+agentLabel()) //nolint:errcheck
	for i := 0; i < 100; i++ {                           // (bootout answers before the process is gone)
		if agentState() == "none" {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("the agent does not stop")
}

func agentMain(what, exe string, args []string) error {
	switch what {
	case "status":
		fmt.Println(agentState())
		return nil
	case "remove":
		err := agentGone()
		if e := os.Remove(agentPlist()); e != nil && !os.IsNotExist(e) && err == nil {
			err = e
		}
		return err
	case "install":
		real, err := filepath.EvalSymlinks(exe)
		if err != nil {
			return err
		}
		for i, a := range args { // (the agent starts Pung from its own folder: a path must not depend on where this was run)
			if i > 0 && (args[i-1] == "-data" || args[i-1] == "-vst3-dir" || args[i-1] == "-config" || args[i-1] == "-modules" || args[i-1] == "-socket") && a != "" && !filepath.IsAbs(a) {
				if abs, err := filepath.Abs(a); err == nil {
					args[i] = abs
				}
			}
		}
		logPath := agentLog()
		if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(agentPlist()), 0o755); err != nil {
			return err
		}
		if err := agentGone(); err != nil { // an agent from before: its Pung ends first
			return err
		}
		if err := os.WriteFile(agentPlist(), []byte(agentDoc(real, args, logPath)), 0o644); err != nil {
			return err
		}
		if out, err := launchctl("bootstrap", agentDomain(), agentPlist()); err != nil {
			return fmt.Errorf("macOS did not take the agent: %s", out)
		}
		return nil
	}
	return fmt.Errorf("-agent %s: install, remove or status", what)
}

// keepLogSmall: nobody turns a launch agent's log over, so Pung does at its
// start: past 8 MB the log goes to pung.log.1 (the one before is dropped) and
// starts again. The file stays the same one: macOS holds it open for Pung.
func keepLogSmall() {
	p := os.Getenv("PUNG_LOG")
	if p == "" {
		return
	}
	st, err := os.Stat(p)
	if err != nil || st.Size() < 8<<20 {
		return
	}
	in, err := os.Open(p)
	if err != nil {
		return
	}
	defer in.Close()
	out, err := os.Create(p + ".1")
	if err != nil {
		return
	}
	_, err = io.Copy(out, in)
	out.Close()
	if err == nil {
		os.Truncate(p, 0) //nolint:errcheck
	}
}

// startsCalm: macOS starts Pung again whenever it ends, two seconds apart,
// for as long as it takes. A Pung that cannot stay up (its port taken, a
// module that ends it at every start) would start thirty times a minute for
// good. So a Pung under the agent keeps the times of its last starts: after
// five within a minute it waits a minute before it goes on, and says so. (On
// a Push the watcher gives up after five short lives: supervisor.go.)
func startsCalm(data string) {
	if os.Getenv("PUNG_LOG") == "" {
		return // not under the agent
	}
	os.MkdirAll(data, 0o755) //nolint:errcheck
	p := filepath.Join(data, "starts.json")
	var starts []int64
	if raw, err := os.ReadFile(p); err == nil {
		json.Unmarshal(raw, &starts) //nolint:errcheck
	}
	now := time.Now().Unix()
	starts = append(starts, now)
	if len(starts) > 6 {
		starts = starts[len(starts)-6:]
	}
	if raw, err := json.Marshal(starts); err == nil {
		os.WriteFile(p, raw, 0o644) //nolint:errcheck
	}
	if len(starts) == 6 && now-starts[0] < 60 {
		log.Printf("Pung has started six times within a minute: something ends it at once (the lines above say what). It waits a minute before it starts again.")
		time.Sleep(time.Minute)
	}
}
