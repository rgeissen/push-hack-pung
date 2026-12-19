//go:build linux

package main

// mac_linux.go: Pung onto this Linux computer (Pung's docs/PUNG-LINUX.md, point 13). Everything goes into the player's
// own folders, so nobody is asked for a password, as on a Mac:
//
//	~/.local/share/Pung/app                Pung, as its package carries it (this processor's: x86-64 or Arm)
//	~/.local/share/Pung                    its data (sounds, states, installed instruments): never touched here
//	~/.vst3/Pung.vst3                      the plugin a VST3 host loads: Pung puts it there itself when it starts
//	~/.config/systemd/user/live.pung.service  what keeps Pung running: Pung writes it (pung -agent install)
//
// The functions keep the Mac's names (installMac, inspectMac): main.go and the page know one kind of computer.

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const onComputer = true

const computerName = "Linux computer"

const linuxMinGlibc = "2.35" // (what every package is built against: Ubuntu 22.04's)

func macHome() string {
	if v := os.Getenv("PUNG_INSTALL_HOME"); v != "" {
		return v
	}
	h, _ := os.UserHomeDir()
	return h
}

// xdg: an XDG base directory as Pung itself reads it (place_desktop.go): its variable where absolute, else its default
func xdg(env string, def ...string) string {
	if v := os.Getenv(env); filepath.IsAbs(v) && os.Getenv("PUNG_INSTALL_HOME") == "" {
		return v
	}
	return filepath.Join(append([]string{macHome()}, def...)...)
}

func macSupport() string { return filepath.Join(xdg("XDG_DATA_HOME", ".local", "share"), "Pung") }
func macApp() string     { return filepath.Join(macSupport(), "app") }
func macVST3() string    { return filepath.Join(macHome(), ".vst3") }

func macPungArgs() []string {
	a := []string{"-config", filepath.Join(macApp(), "hack.json")}
	if os.Getenv("PUNG_INSTALL_HOME") != "" {
		a = append(a, "-data", macSupport(), "-vst3-dir", macVST3())
	}
	return a
}

// macWantsRack: the mark Pung reads at a first start, where the player asked to play without a DAW (src/rack.go)
func macWantsRack(say func(string)) {
	if isFile(filepath.Join(macSupport(), "rack.json")) {
		return
	}
	if err := os.MkdirAll(macSupport(), 0o755); err == nil {
		if os.WriteFile(filepath.Join(macSupport(), "rack-on"), []byte("the installer was asked for this\n"), 0o644) == nil {
			say("Pung will play without a DAW")
		}
	}
}

func out(name string, args ...string) string {
	b, _ := exec.Command(name, args...).Output()
	return strings.TrimSpace(string(b))
}

func macPort() int {
	var hj struct {
		Port int `json:"port"`
	}
	if b, err := os.ReadFile(filepath.Join(macApp(), "hack.json")); err == nil {
		json.Unmarshal(b, &hj) //nolint:errcheck
	}
	return hj.Port
}

// linuxArch: the release's name for this processor
func linuxArch() string {
	return map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
}

// osName: the distribution as it names itself (/etc/os-release)
func osName() string {
	f, err := os.Open("/etc/os-release")
	if err != nil {
		return "Linux"
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "PRETTY_NAME="); ok {
			return strings.Trim(v, `"`)
		}
	}
	return "Linux"
}

// glibc: the C library's version ("" where it is not glibc: musl's Alpine, for one)
func glibc() string {
	v := out("getconf", "GNU_LIBC_VERSION") // "glibc 2.39"
	if s, ok := strings.CutPrefix(v, "glibc "); ok {
		return s
	}
	return ""
}

// vst3Host: a VST3 host found on this computer, as the page names it ("": none: the page says "a VST3 host, such as
// REAPER", and the Rack plays without one). Only a host seen playing Pung on Linux is named (the owner, 2026-12-19:
// Bitwig is not named for Linux until somebody has seen it there): today REAPER.
func vst3Host() string {
	if _, err := exec.LookPath("reaper"); err == nil {
		return "REAPER"
	}
	for _, g := range []string{"opt/REAPER/reaper", "opt/reaper*/REAPER/reaper", ".local/share/REAPER/reaper"} {
		if m, _ := filepath.Glob(filepath.Join(macHome(), g)); len(m) > 0 {
			return "REAPER"
		}
	}
	if m, _ := filepath.Glob("/opt/REAPER/reaper"); len(m) > 0 {
		return "REAPER"
	}
	return ""
}

func inspectMac() macInfo {
	in := macInfo{OS: osName(), Arch: linuxArch()}
	g := glibc()
	switch {
	case os.Geteuid() == 0 && os.Getenv("PUNG_INSTALL_HOME") == "":
		in.Why = "The installer runs as root here. Run it as yourself, without sudo: Pung goes into your own home folder and needs no password."
	case linuxArch() == "":
		in.Why = fmt.Sprintf("Pung runs on 64-bit Intel, AMD and Arm processors. This computer has %s.", runtime.GOARCH)
	case g == "":
		in.Why = "Pung needs the GNU C library (glibc), as Ubuntu, Debian, Fedora, Arch and Mint have. This system has another."
	case !versionAtLeast(g, linuxMinGlibc):
		in.Why = fmt.Sprintf("Pung needs glibc %s or later (Ubuntu 22.04, Debian 12, Fedora 36 or later). This system has %s.", linuxMinGlibc, g)
	default:
		in.Supported = true
	}
	if exe := filepath.Join(macApp(), "pung"); isFile(exe) {
		in.Pung = out(exe, "-version")
		if in.Pung == "" {
			in.Pung = "?"
		}
	}
	in.Port = macPort()
	if v, ok := macAnswers(in.Port); ok {
		in.Running = true
		if in.Pung == "" || in.Pung == "?" {
			in.Pung = v
		}
	}
	in.Live = vst3Host()
	return in
}

// installMac: rel's Linux package for this processor onto this computer. The Pung that is there stays until the new one
// is whole and checked; its data is never touched.
func installMac(rel release, done, total func(int64), say func(string)) error {
	var m *macRelease
	if rel.Linux != nil {
		m = map[string]*macRelease{"x86_64": rel.Linux.X86_64, "aarch64": rel.Linux.Aarch64}[linuxArch()]
	}
	if m == nil || m.DownloadURL == "" || m.SHA256 == "" {
		return errors.New("this release of Pung has no package for this Linux computer's processor")
	}
	if m.Version == "" {
		m.Version = rel.Linux.Version
	}
	if os.Geteuid() == 0 && os.Getenv("PUNG_INSTALL_HOME") == "" {
		return errors.New("the installer runs as root: run it as yourself, without sudo")
	}
	if g := glibc(); g == "" || !versionAtLeast(g, linuxMinGlibc) {
		return fmt.Errorf("Pung needs glibc %s or later", linuxMinGlibc)
	}
	sup, app := macSupport(), macApp()
	if err := os.MkdirAll(sup, 0o755); err != nil {
		return err
	}
	fresh, err := fetchUnpack(m, sup, "pung", done, total, say)
	if err != nil {
		return err
	}
	old := filepath.Join(sup, ".app-old")
	if v := out(filepath.Join(fresh, "pung"), "-version"); v != m.Version {
		os.RemoveAll(fresh)
		return fmt.Errorf("the new Pung does not start on this computer (it answered %q)", v)
	}

	say("Putting Pung in place")
	prev := macPort()
	if isFile(filepath.Join(app, "pung")) {
		exec.Command(filepath.Join(app, "pung"), "-agent", "remove").Run() //nolint:errcheck
	} else {
		exec.Command(filepath.Join(fresh, "pung"), "-agent", "remove").Run() //nolint:errcheck
	}
	os.RemoveAll(old)
	had := false
	if _, err := os.Stat(app); err == nil {
		if err := os.Rename(app, old); err != nil {
			os.RemoveAll(fresh)
			exec.Command(filepath.Join(app, "pung"), append([]string{"-agent", "install"}, macPungArgs()...)...).Run() //nolint:errcheck
			return fmt.Errorf("the Pung of before could not be put aside (%v): it plays on as it was; try again", err)
		}
		had = true
	}
	back := func() {
		os.RemoveAll(app)
		if had && os.Rename(old, app) == nil {
			exec.Command(filepath.Join(app, "pung"), append([]string{"-agent", "install"}, macPungArgs()...)...).Run() //nolint:errcheck
		}
	}
	if err := os.Rename(fresh, app); err != nil {
		back()
		return err
	}
	port := freePort(prev)
	hjp := filepath.Join(app, "hack.json")
	var hj map[string]any
	if b, err := os.ReadFile(hjp); err == nil && json.Unmarshal(b, &hj) == nil {
		hj["port"] = port
		if b, err := json.MarshalIndent(hj, "", "  "); err == nil {
			os.WriteFile(hjp, b, 0o644) //nolint:errcheck
		}
	}

	say("Starting Pung")
	if b, err := exec.Command(filepath.Join(app, "pung"), append([]string{"-agent", "install"}, macPungArgs()...)...).CombinedOutput(); err != nil {
		back()
		return fmt.Errorf("Pung could not be started: %s", strings.TrimSpace(string(b)))
	}
	for i := 0; i < 240; i++ { // (a first start reads every instrument once)
		if v, ok := macAnswers(port); ok && v == m.Version {
			os.RemoveAll(old)
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	back()
	return fmt.Errorf("the new Pung did not answer within two minutes: the Pung of before is back (its log: %s)",
		filepath.Join(xdg("XDG_STATE_HOME", ".local", "state"), "Pung", "pung.log"))
}

// removeMac: Pung off this computer: stopped, its service, its program and the plugin gone. Sounds, samples and
// settings stay unless everything is asked for; its identity goes in any case (as on a Mac).
func removeMac(everything bool) error {
	app := macApp()
	if isFile(filepath.Join(app, "pung")) {
		if b, err := exec.Command(filepath.Join(app, "pung"), "-agent", "remove").CombinedOutput(); err != nil {
			return fmt.Errorf("Pung does not stop: %s", strings.TrimSpace(string(b)))
		}
	}
	for _, p := range []string{app, filepath.Join(macSupport(), ".app-old"), filepath.Join(macSupport(), ".app-new"),
		filepath.Join(macVST3(), "Pung.vst3")} {
		if err := os.RemoveAll(p); err != nil {
			return err
		}
	}
	if everything {
		return os.RemoveAll(macSupport())
	}
	return os.RemoveAll(filepath.Join(macSupport(), "peer"))
}
