//go:build desktop

package main

// agent_desktop.go: Pung kept running on a Linux computer (docs/PUNG-LINUX.md, point 4).
//
// A systemd user service of the player's own (~/.config/systemd/user/live.pung.service, no root) starts Pung when
// they sign in and again when it ends by anything but being told to. Pung's own watcher (supervisor.go) starts its
// child again first; the service is for the watcher.
//
//	pung -agent install [-data … -vst3-dir …]   write the service and start Pung under it
//	pung -agent remove                          stop Pung and take the service away
//	pung -agent status                          "running", "stopped" or "none"
//
// The service runs this very program file with the flags given here.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// agentLabel: the service's name (PUNG_AGENT_LABEL: a test's own)
func agentLabel() string {
	if v := os.Getenv("PUNG_AGENT_LABEL"); v != "" {
		return v
	}
	return "live.pung"
}

func agentUnit() string {
	return filepath.Join(xdgDir("XDG_CONFIG_HOME", ".config"), "systemd", "user", agentLabel()+".service")
}

// agentLog: where a Pung under the service writes its log (PUNG_LOG says it to Pung; Pung trims it: agentlog.go)
func agentLog() string {
	if v := os.Getenv("PUNG_AGENT_LOG"); v != "" {
		return v
	}
	return filepath.Join(xdgDir("XDG_STATE_HOME", ".local", "state"), "Pung", "pung.log")
}

// unitWord: a word of ExecStart or Environment as systemd reads it: quoted, with what is special inside quotes
// escaped. (WorkingDirectory takes no quotes: the rest of its line is the path.)
func unitWord(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `%`, `%%`, `$`, `$$`)
	return `"` + r.Replace(s) + `"`
}

// agentDoc: the service. Restart=on-failure: started again when it ends with an error or a signal, five seconds
// apart, and given up after five such ends in two minutes (the watcher has given up by then too: supervisor.go).
func agentDoc(exe string, args []string, logPath string) string {
	words := []string{unitWord(exe)}
	for _, a := range args {
		words = append(words, unitWord(a))
	}
	var env strings.Builder
	env.WriteString("Environment=" + unitWord("PUNG_LOG="+logPath) + "\n")
	for _, kv := range strings.Fields(os.Getenv("PUNG_AGENT_ENV")) { // (a test's: as agent_darwin.go)
		if k, _, ok := strings.Cut(kv, "="); ok && k != "" {
			env.WriteString("Environment=" + unitWord(kv) + "\n")
		}
	}
	return `[Unit]
Description=Pung
After=pipewire.service pulseaudio.service
StartLimitIntervalSec=120
StartLimitBurst=5

[Service]
Type=simple
ExecStart=` + strings.Join(words, " ") + `
WorkingDirectory=` + strings.ReplaceAll(filepath.Dir(exe), "%", "%%") + `
` + env.String() + `StandardOutput=append:` + logPath + `
StandardError=append:` + logPath + `
Restart=on-failure
RestartSec=5
KillMode=mixed
TimeoutStopSec=10

[Install]
WantedBy=default.target
`
}

func systemctl(args ...string) (string, error) {
	out, err := exec.Command("systemctl", append([]string{"--user"}, args...)...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// agentState: "running", "stopped" (the service is there, Pung is not up) or "none"
func agentState() string {
	if _, err := os.Stat(agentUnit()); err != nil {
		return "none"
	}
	if out, _ := systemctl("is-active", agentLabel()+".service"); out == "active" {
		return "running"
	}
	return "stopped"
}

func agentMain(what, exe string, args []string) error {
	if _, err := exec.LookPath("systemctl"); err != nil && what != "status" {
		return errors.New("this computer has no systemd: start Pung at sign-in another way (docs/PUNG-LINUX.md, point 4)")
	}
	switch what {
	case "status":
		fmt.Println(agentState())
		return nil
	case "remove":
		if agentState() == "none" {
			return nil
		}
		systemctl("disable", "--now", agentLabel()+".service") //nolint:errcheck
		err := os.Remove(agentUnit())
		systemctl("daemon-reload") //nolint:errcheck
		if os.IsNotExist(err) {
			err = nil
		}
		return err
	case "install":
		real, err := filepath.EvalSymlinks(exe)
		if err != nil {
			return err
		}
		for i, a := range args { // (the service starts Pung from its own folder: a path must not depend on where this was run)
			if i > 0 && (args[i-1] == "-data" || args[i-1] == "-vst3-dir" || args[i-1] == "-config" || args[i-1] == "-modules" || args[i-1] == "-socket") && a != "" && !filepath.IsAbs(a) {
				if abs, err := filepath.Abs(a); err == nil {
					args[i] = abs
				}
			}
		}
		logPath := agentLog()
		if strings.ContainsAny(logPath, " \t\n%$\"\\") {
			return fmt.Errorf("the log's path %q has a character systemd cannot take there: set PUNG_AGENT_LOG", logPath)
		}
		for _, d := range []string{filepath.Dir(logPath), filepath.Dir(agentUnit())} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				return err
			}
		}
		if agentState() != "none" { // a service from before: its Pung ends first
			systemctl("stop", agentLabel()+".service") //nolint:errcheck
		}
		if err := os.WriteFile(agentUnit(), []byte(agentDoc(real, args, logPath)), 0o644); err != nil {
			return err
		}
		if out, err := systemctl("daemon-reload"); err != nil {
			return fmt.Errorf("systemd did not read the service: %s", out)
		}
		if out, err := systemctl("enable", "--now", agentLabel()+".service"); err != nil {
			return fmt.Errorf("systemd did not start the service: %s", out)
		}
		// (enable answers before the service runs, and also for one whose file systemd could not take)
		for i := 0; i < 30; i++ {
			if agentState() == "running" {
				return nil
			}
			time.Sleep(100 * time.Millisecond)
		}
		out, _ := systemctl("status", "--no-pager", "-n", "5", agentLabel()+".service")
		return fmt.Errorf("the service does not run:\n%s", out)
	}
	return fmt.Errorf("-agent %s: install, remove or status", what)
}

// startsCalm: systemd gives up by itself after five ends in two minutes (agentDoc)
func startsCalm(data string) {}
