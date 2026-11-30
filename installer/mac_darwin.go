//go:build darwin

package main

// mac_darwin.go: Pung onto this Mac. Everything goes into the player's own
// folders, so nobody is asked for a password:
//
//	~/Library/Application Support/Pung/app   Pung, as its package carries it
//	~/Library/Application Support/Pung       its data (sounds, states, installed modules): never touched here
//	~/Library/Audio/Plug-Ins/VST3/Pung.vst3  the plugin Live loads: Pung puts it there itself when it starts
//	~/Library/LaunchAgents/live.pung.plist   what keeps Pung running: Pung writes it (pung -agent install)
//
// The package is fetched by this program, not by a browser, so macOS does
// not hold its files back as a download; they are signed ad hoc.

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

const onMac = true

const macMinOS = "14.4" // (the wake word a device's thread waits on: macOS 14.4)

// macHome: the player's home (PUNG_INSTALL_HOME: a test's own, which Pung is then told too)
func macHome() string {
	if v := os.Getenv("PUNG_INSTALL_HOME"); v != "" {
		return v
	}
	h, _ := os.UserHomeDir()
	return h
}

func macSupport() string { return filepath.Join(macHome(), "Library", "Application Support", "Pung") }
func macApp() string     { return filepath.Join(macSupport(), "app") }
func macVST3() string    { return filepath.Join(macHome(), "Library", "Audio", "Plug-Ins", "VST3") }

// macPungArgs: how the agent starts Pung: nothing but its settings, unless a test has a home of its own
func macPungArgs() []string {
	a := []string{"-config", filepath.Join(macApp(), "hack.json")}
	if os.Getenv("PUNG_INSTALL_HOME") != "" {
		a = append(a, "-data", macSupport(), "-vst3-dir", macVST3())
	}
	return a
}

// macWantsRack: the mark Pung reads at a first start, where the player asked
// in the installer to play without a DAW (src/rack.go). A Pung that already
// has a rack of its own keeps it: its own switch is the player's last word.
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

func macAnswers(port int) (string, bool) {
	if port == 0 {
		return "", false
	}
	c := &http.Client{Timeout: 2 * time.Second}
	r, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/api/status", port))
	if err != nil {
		return "", false
	}
	defer r.Body.Close()
	var st struct {
		OK      bool   `json:"ok"`
		Version string `json:"version"`
	}
	if json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&st) != nil || !st.OK {
		return "", false
	}
	return st.Version, true
}

func inspectMac() macInfo {
	in := macInfo{OS: out("/usr/bin/sw_vers", "-productVersion")}
	silicon := runtime.GOARCH == "arm64" || out("/usr/sbin/sysctl", "-n", "hw.optional.arm64") == "1"
	switch {
	case !silicon:
		in.Why = "Pung runs on Macs with Apple silicon. This Mac has an Intel processor."
	case !versionAtLeast(in.OS, macMinOS):
		in.Why = fmt.Sprintf("Pung needs macOS %s or later. This Mac has macOS %s.", macMinOS, in.OS)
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
	apps, _ := filepath.Glob("/Applications/Ableton Live *.app")
	more, _ := filepath.Glob(filepath.Join(macHome(), "Applications", "Ableton Live *.app"))
	apps = append(apps, more...)
	sort.Strings(apps)
	if len(apps) > 0 {
		in.Live = strings.TrimSuffix(filepath.Base(apps[len(apps)-1]), ".app")
	}
	in.LiveOpen = exec.Command("/usr/bin/pgrep", "-f", "/Contents/MacOS/Live").Run() == nil
	return in
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

// freePort: prev where it is free, else 7720 (where pung.live looks first), else the next one that is
func freePort(prev int) int {
	try := []int{}
	if prev >= 1024 {
		try = append(try, prev)
	}
	for p := 7720; p < 7760; p++ {
		try = append(try, p)
	}
	for _, p := range try {
		if l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p)); err == nil {
			l.Close()
			return p
		}
	}
	return 7720
}

// unpack: the package (one top folder, pung/) into dir. Nothing in it may point outside.
func unpack(r io.Reader, dir string) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := filepath.Clean(h.Name)
		if name == "pung" {
			continue
		}
		if !strings.HasPrefix(name, "pung"+string(filepath.Separator)) || strings.Contains(name, "..") {
			return fmt.Errorf("the package holds %q: not Pung's", h.Name)
		}
		p := filepath.Join(dir, strings.TrimPrefix(name, "pung"+string(filepath.Separator)))
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(p, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
			mode := os.FileMode(0o644)
			if h.Mode&0o111 != 0 {
				mode = 0o755
			}
			f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			_, err = io.Copy(f, tr)
			if e := f.Close(); err == nil {
				err = e
			}
			if err != nil {
				return err
			}
		default:
			return fmt.Errorf("the package holds %q, which is neither a file nor a folder", h.Name)
		}
	}
}

// counting: what passed, told now and then
type counting struct {
	r    io.Reader
	n    int64
	tell func(int64)
}

func (c *counting) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.n += int64(n)
	c.tell(c.n)
	return n, err
}

// installMac: rel's Mac package onto this Mac. The Pung that is there stays
// until the new one is whole and checked; its data is never touched.
func installMac(rel release, done, total func(int64), say func(string)) error {
	m := rel.Macos
	if m == nil || m.DownloadURL == "" || m.SHA256 == "" {
		return errors.New("this release of Pung has no package for a Mac")
	}
	if m.MinOS != "" && !versionAtLeast(out("/usr/bin/sw_vers", "-productVersion"), m.MinOS) {
		return fmt.Errorf("Pung %s needs macOS %s or later", m.Version, m.MinOS)
	}
	sup, app := macSupport(), macApp()
	if err := os.MkdirAll(sup, 0o755); err != nil {
		return err
	}
	say("Downloading Pung " + m.Version)
	pkg := filepath.Join(sup, ".pung-download.tar.gz")
	fresh := filepath.Join(sup, ".app-new")
	old := filepath.Join(sup, ".app-old")
	defer os.Remove(pkg)
	c := &http.Client{Timeout: 30 * time.Minute}
	req, _ := http.NewRequest("GET", m.DownloadURL, nil)
	req.Header.Set("User-Agent", "pung-installer")
	resp, err := c.Do(req)
	if err != nil {
		return fmt.Errorf("download: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("download: HTTP %d from %s", resp.StatusCode, m.DownloadURL)
	}
	total(resp.ContentLength)
	f, err := os.Create(pkg)
	if err != nil {
		return err
	}
	sum := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, sum), &counting{r: resp.Body, tell: done})
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return fmt.Errorf("download: %w", err)
	}
	if got := hex.EncodeToString(sum.Sum(nil)); !strings.EqualFold(got, m.SHA256) {
		return errors.New("the download is not the package pung.live names (its checksum differs): nothing was changed")
	}
	say("Unpacking")
	os.RemoveAll(fresh)
	in, err := os.Open(pkg)
	if err != nil {
		return err
	}
	err = unpack(in, fresh)
	in.Close()
	if err == nil && !isFile(filepath.Join(fresh, "pung")) {
		err = errors.New("the package holds no Pung")
	}
	if err != nil {
		os.RemoveAll(fresh)
		return fmt.Errorf("unpack: %w", err)
	}
	// (files this program wrote are not marked as downloads; a mark from elsewhere would keep them from starting)
	exec.Command("/usr/bin/xattr", "-dr", "com.apple.quarantine", fresh).Run() //nolint:errcheck
	if v := out(filepath.Join(fresh, "pung"), "-version"); v != m.Version {
		os.RemoveAll(fresh)
		return fmt.Errorf("the new Pung does not start on this Mac (it answered %q)", v)
	}

	say("Putting Pung in place")
	prev := macPort()
	// the Pung that runs ends first: its devices in Live pause until the new one is up
	if isFile(filepath.Join(app, "pung")) {
		exec.Command(filepath.Join(app, "pung"), "-agent", "remove").Run() //nolint:errcheck
	} else {
		exec.Command(filepath.Join(fresh, "pung"), "-agent", "remove").Run() //nolint:errcheck
	}
	os.RemoveAll(old)
	had := false
	if _, err := os.Stat(app); err == nil {
		if err := os.Rename(app, old); err != nil {
			return err
		}
		had = true
	}
	back := func() { // the Pung of before, running again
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
	// the door: Pung.app in the player's own Applications folder, so an
	// instrument is opened the way an instrument is opened. It is a window
	// onto Pung's own page and makes no sound of its own (macos/app/main.m);
	// ~/Applications needs no password, which is what keeps this install
	// free of one.
	macPlaceApp(app, say)

	say("Starting Pung")
	if b, err := exec.Command(filepath.Join(app, "pung"), append([]string{"-agent", "install"}, macPungArgs()...)...).CombinedOutput(); err != nil {
		back()
		return fmt.Errorf("Pung could not be started: %s", strings.TrimSpace(string(b)))
	}
	for i := 0; i < 240; i++ { // (a first start reads every module once: half a minute on a new install)
		if v, ok := macAnswers(port); ok && v == m.Version {
			os.RemoveAll(old)
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	back()
	return fmt.Errorf("the new Pung did not answer within two minutes: the Pung of before is back (its log: %s)", filepath.Join(macHome(), "Library", "Logs", "Pung", "pung.log"))
}

// removeMac: Pung off this Mac: stopped, its agent, its program and the
// plugin gone. Sounds, samples and settings stay unless everything is asked for.
func removeMac(everything bool) error {
	app := macApp()
	if isFile(filepath.Join(app, "pung")) {
		if b, err := exec.Command(filepath.Join(app, "pung"), "-agent", "remove").CombinedOutput(); err != nil {
			return fmt.Errorf("Pung does not stop: %s", strings.TrimSpace(string(b)))
		}
	}
	for _, p := range []string{app, filepath.Join(macSupport(), ".app-old"), filepath.Join(macSupport(), ".app-new"),
		macAppInApplications(), filepath.Join(macVST3(), "Pung.vst3"), filepath.Join(macVST3(), "Pung.classes.json")} {
		if err := os.RemoveAll(p); err != nil {
			return err
		}
	}
	if everything {
		return os.RemoveAll(macSupport())
	}
	return nil
}

// ---- the door in the Dock ----------------------------------------------------

// macAppInApplications: where Pung.app goes. The player's own Applications
// folder, never /Applications: that one needs a password, and this install
// asks for none.
func macAppInApplications() string {
	return filepath.Join(macHome(), "Applications", "Pung.app")
}

// macPlaceApp: Pung.app out of the package and into ~/Applications. It is a
// window onto Pung's own page (macos/app/main.m) - the rack is in Pung, and
// this is how a player opens it without typing an address into a browser.
//
// It is never the reason an install fails: a Mac without it has a Pung that
// works in Live and a page in a browser, which is what every Mac had until
// 2026-11-30.
func macPlaceApp(app string, say func(string)) {
	from := filepath.Join(app, "Pung.app")
	if !isDir(from) {
		return // a package from before this (the installer is newer than the Pung it fetched)
	}
	to := macAppInApplications()
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return
	}
	os.RemoveAll(to + ".old")
	if isDir(to) {
		os.Rename(to, to+".old") //nolint:errcheck
	}
	if err := exec.Command("/bin/cp", "-R", from, to).Run(); err != nil {
		os.Rename(to+".old", to) //nolint:errcheck
		return
	}
	os.RemoveAll(to + ".old")
	// not a download, so macOS opens it rather than holding it back
	exec.Command("/usr/bin/xattr", "-dr", "com.apple.quarantine", to).Run() //nolint:errcheck
	say("Pung is in your Applications folder")
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}
