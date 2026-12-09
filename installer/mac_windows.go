//go:build windows

package main

// mac_windows.go: Pung onto this PC ("This PC"; the page's word for this
// computer, the code's "mac" target: mac.go). Pung's own things go into the
// player's own folders; the plugin goes where every host looks, which takes
// Windows' administrator approval once (the owner's choice, 2026-12-04: Live
// 12 did not look in the per-user VST3 folder):
//
//	%LOCALAPPDATA%\Pung\app                          Pung, as its package carries it
//	%LOCALAPPDATA%\Pung                              its data (sounds, states, installed modules): never touched here
//	%LOCALAPPDATA%\Pung\Logs\pung.log                its log
//	C:\Program Files\Common Files\VST3\Pung.vst3     the plugin a host loads: made once with the approval and
//	                                                 given to the player, since Pung writes its instrument list
//	                                                 into it while it runs (and puts the plugin there itself)
//	HKCU\...\CurrentVersion\Run, "Pung"              what starts Pung at sign-in: Pung writes it (pung -agent install)
//
// PUNG_INSTALL_LOCAL and PUNG_INSTALL_VST3: a test's own places for the two
// (no approval asked, Pung told them too).

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const onComputer = true

const computerName = "PC"

func pcLocal() string {
	if v := os.Getenv("PUNG_INSTALL_LOCAL"); v != "" {
		return v
	}
	if d, err := os.UserCacheDir(); err == nil && d != "" {
		return d
	}
	return filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Local")
}

func pcSupport() string { return filepath.Join(pcLocal(), "Pung") }
func pcApp() string     { return filepath.Join(pcSupport(), "app") }
func pcExe() string     { return filepath.Join(pcApp(), "pung.exe") }
func pcLog() string     { return filepath.Join(pcSupport(), "Logs", "pung.log") }

// pcVST3: where hosts look for a VST3 plugin on Windows (Steinberg's own place for all users)
func pcVST3() string {
	if v := os.Getenv("PUNG_INSTALL_VST3"); v != "" {
		return v
	}
	common := os.Getenv("CommonProgramFiles")
	if common == "" {
		common = `C:\Program Files\Common Files`
	}
	return filepath.Join(common, "VST3")
}

func pcBundle() string { return filepath.Join(pcVST3(), "Pung.vst3") }

// pcUserVST3: the per-user VST3 folder, where a Pung started by hand puts its plugin
func pcUserVST3() string { return filepath.Join(pcLocal(), "Programs", "Common", "VST3") }

// pcPungArgs: how Pung is started at sign-in
func pcPungArgs() []string {
	a := []string{"-config", filepath.Join(pcApp(), "hack.json"), "-vst3-dir", pcVST3()}
	if os.Getenv("PUNG_INSTALL_LOCAL") != "" {
		a = append(a, "-data", pcSupport())
	}
	return a
}

// macWantsRack: the mark Pung reads at a first start, where the player asked
// in the installer to play without a DAW (src/rack.go), as on a Mac
// (mac_darwin.go). A Pung that already has a rack of its own keeps it: its
// own switch is the player's last word.
func macWantsRack(say func(string)) {
	if isFile(filepath.Join(pcSupport(), "rack.json")) {
		return
	}
	if err := os.MkdirAll(pcSupport(), 0o755); err == nil {
		if os.WriteFile(filepath.Join(pcSupport(), "rack-on"), []byte("the installer was asked for this\n"), 0o644) == nil {
			say("Pung will play without a DAW")
		}
	}
}

func run(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // (no console window)
	b, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(b)), err
}

// windowsVersion: "Windows 11 (26200)"; build: Windows' build number
func windowsVersion() (string, uint32) {
	type osvi struct {
		Size, Major, Minor, Build, Platform uint32
		CSD                                 [128]uint16
		SPMajor, SPMinor, Suite             uint16
		Product, Reserved                   byte
	}
	v := osvi{}
	v.Size = uint32(unsafe.Sizeof(v))
	// RtlGetVersion: the real version (GetVersionEx answers what a manifest allows)
	syscall.NewLazyDLL("ntdll.dll").NewProc("RtlGetVersion").Call(uintptr(unsafe.Pointer(&v))) //nolint:errcheck
	name := fmt.Sprintf("Windows %d", v.Major)
	if v.Major == 10 && v.Build >= 22000 {
		name = "Windows 11"
	}
	return fmt.Sprintf("%s (%d)", name, v.Build), v.Build
}

// webView2: the version of the WebView2 runtime Windows carries ("": none). A
// device's window needs it (the device layer's editor_win.cpp); sound does not.
func webView2() string {
	for _, root := range []syscall.Handle{syscall.HKEY_LOCAL_MACHINE, syscall.HKEY_CURRENT_USER} {
		for _, path := range []string{
			`SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`,
			`SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`,
		} {
			if v := regString(root, path, "pv"); v != "" && v != "0.0.0.0" {
				return v
			}
		}
	}
	return ""
}

func regString(root syscall.Handle, path, name string) string {
	var k syscall.Handle
	p, _ := syscall.UTF16PtrFromString(path)
	if syscall.RegOpenKeyEx(root, p, 0, syscall.KEY_READ, &k) != nil {
		return ""
	}
	defer syscall.RegCloseKey(k) //nolint:errcheck
	n16, _ := syscall.UTF16PtrFromString(name)
	var typ, n uint32
	if syscall.RegQueryValueEx(k, n16, nil, &typ, nil, &n) != nil || n == 0 {
		return ""
	}
	buf := make([]uint16, n/2+1)
	if syscall.RegQueryValueEx(k, n16, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &n) != nil {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

// processes: the names of the processes running now, in lower case
func processes() []string {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer syscall.CloseHandle(snap) //nolint:errcheck
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	var out []string
	for err = syscall.Process32First(snap, &e); err == nil; err = syscall.Process32Next(snap, &e) {
		out = append(out, strings.ToLower(syscall.UTF16ToString(e.ExeFile[:])))
	}
	return out
}

func inspectMac() macInfo {
	ver, build := windowsVersion()
	in := macInfo{OS: ver}
	arch := strings.ToUpper(os.Getenv("PROCESSOR_ARCHITEW6432") + os.Getenv("PROCESSOR_ARCHITECTURE"))
	switch {
	case strings.Contains(arch, "ARM64"):
		in.Why = "Pung runs on PCs with an Intel or AMD processor. This PC has an ARM processor."
	case build < 17763:
		in.Why = "Pung needs Windows 10 (version 1809) or later. This PC has " + ver + "."
	default:
		in.Supported = true
	}
	in.WebView = webView2()
	if isFile(pcExe()) {
		in.Pung, _ = run(pcExe(), "-version")
		if in.Pung == "" {
			in.Pung = "?"
		}
	}
	in.Port = portOf(pcApp())
	if v, ok := macAnswers(in.Port); ok {
		in.Running = true
		if in.Pung == "" || in.Pung == "?" {
			in.Pung = v
		}
	}
	var lives []string
	for _, base := range []string{os.Getenv("ProgramData"), os.Getenv("ProgramFiles")} {
		if base == "" {
			continue
		}
		m, _ := filepath.Glob(filepath.Join(base, "Ableton", "Live *", "Program", "Ableton Live *.exe"))
		lives = append(lives, m...)
	}
	sort.Strings(lives)
	if len(lives) > 0 {
		in.Live = strings.TrimSuffix(filepath.Base(lives[len(lives)-1]), ".exe")
	}
	for _, p := range processes() {
		if strings.HasPrefix(p, "ableton live ") && strings.HasSuffix(p, ".exe") {
			in.LiveOpen = true
		}
	}
	return in
}

// writable: a file can be made in dir by this player
func writable(dir string) bool {
	p := filepath.Join(dir, fmt.Sprintf(".pung-write-%d", os.Getpid()))
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
	if err != nil {
		return false
	}
	f.Close()
	os.Remove(p)
	return true
}

// pcApprove: what needs the administrator's approval, asked for once and only
// where it is not so already: Pung.vst3 under Program Files, made and given to
// this player (modify, for what is in it too), so Pung writes into it from
// then on as the player; and Pung's rule in the firewall (firewall_windows.go),
// so the player's other deployments reach this PC at home. The player is told
// what each brings before Windows asks (the page says it too).
func pcApprove(say func(string)) error {
	b, exe := pcBundle(), pcExe()
	os.MkdirAll(b, 0o755) //nolint:errcheck // (where the player may: then nobody is asked for it)
	folder := !(isDir(b) && writable(b))
	firewall := pcFirewall() && fwNeeded(exe)
	if !folder && !firewall {
		return nil
	}
	var parts, why []string
	if folder {
		u, err := user.Current()
		if err != nil || !strings.HasPrefix(u.Uid, "S-") {
			return fmt.Errorf("who is installing is not known to Windows: %v", err)
		}
		parts = append(parts, fmt.Sprintf(`mkdir "%s" 2>nul & icacls "%s" /grant *%s:(OI)(CI)M /T /Q`, b, b, u.Uid))
		why = append(why, "the plugin where Live and every VST3 host find it")
	}
	if firewall {
		parts = append(parts, fwScript(exe))
		why = append(why, "your other Pungs (a Push, a Mac) reaching this PC at home, to keep firmware, sounds and presets in step")
	}
	say("Asking Windows for its approval, once: " + strings.Join(why, ", and "))
	code, err := elevated("cmd.exe", "/d /c "+strings.Join(parts, " & "))
	if err != nil {
		return err
	}
	if folder && !writable(b) {
		return fmt.Errorf("the plugin's folder (%s) could not be made for you (Windows answered %d)", b, code)
	}
	if firewall && fwNeeded(exe) {
		// not a reason to install nothing: Pung plays, and calls its player's other Pungs; only they cannot call this
		// PC (another firewall, an organisation's settings). Said in the log and the report, the install goes on (the
		// review of 2026-12-09: a managed or school PC got no Pung at all)
		note("Pung's rule could not be written into Windows' firewall (Windows answered %d): Pung is installed; your other Pungs cannot call this PC, it calls them", code)
	}
	return nil
}

// pcFirewall: the installer states Pung's firewall rule (not for a staged
// install in a test, unless it asks: PUNG_INSTALL_FIREWALL=1)
func pcFirewall() bool {
	return os.Getenv("PUNG_INSTALL_LOCAL") == "" || os.Getenv("PUNG_INSTALL_FIREWALL") == "1"
}

var errDeclined = errors.New("Windows' approval was not given, so nothing was changed: press Install again and answer Yes (it puts the plugin where Live finds it, and lets your other Pungs reach this PC at home)")

// elevated: a program run with the administrator's approval (Windows asks the
// player), waited for; its exit code
func elevated(file, params string) (uint32, error) {
	type shellExecuteInfo struct {
		Size         uint32
		Mask         uint32
		Hwnd         uintptr
		Verb         *uint16
		File         *uint16
		Parameters   *uint16
		Directory    *uint16
		Show         int32
		InstApp      uintptr
		IDList       uintptr
		Class        *uint16
		KeyClass     uintptr
		HotKey       uint32
		IconOrMonitr uintptr
		Process      syscall.Handle
	}
	const seeMaskNoCloseProcess = 0x40
	const seeMaskNoAsync = 0x100
	verb, _ := syscall.UTF16PtrFromString("runas")
	f, _ := syscall.UTF16PtrFromString(file)
	p, _ := syscall.UTF16PtrFromString(params)
	in := shellExecuteInfo{Mask: seeMaskNoCloseProcess | seeMaskNoAsync, Verb: verb, File: f, Parameters: p, Show: 0}
	in.Size = uint32(unsafe.Sizeof(in))
	r, _, e := syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteExW").Call(uintptr(unsafe.Pointer(&in)))
	if r == 0 {
		if e == syscall.Errno(1223) { // ERROR_CANCELLED: the player said no
			return 0, errDeclined
		}
		return 0, fmt.Errorf("asking for Windows' approval: %v", e)
	}
	if in.Process == 0 {
		return 0, errors.New("asking for Windows' approval: no process")
	}
	defer syscall.CloseHandle(in.Process)                                                      //nolint:errcheck
	if ev, _ := syscall.WaitForSingleObject(in.Process, 120000); ev != syscall.WAIT_OBJECT_0 { // (two minutes)
		return 0, errors.New("Windows' approval was not answered within two minutes")
	}
	var code uint32
	syscall.GetExitCodeProcess(in.Process, &code) //nolint:errcheck
	return code, nil
}

// installMac: rel's PC package onto this PC. The Pung that is there stays
// until the new one is whole and checked; its data is never touched.
func installMac(rel release, done, total func(int64), say func(string)) error {
	m := rel.Windows
	if m == nil || m.DownloadURL == "" || m.SHA256 == "" {
		return errors.New("this release of Pung has no package for a PC")
	}
	if in := inspectMac(); !in.Supported {
		return errors.New(in.Why)
	}
	sup, app := pcSupport(), pcApp()
	if err := os.MkdirAll(sup, 0o755); err != nil {
		return err
	}
	fresh, err := fetchUnpack(m, sup, "pung.exe", done, total, say)
	if err != nil {
		return err
	}
	if v, _ := run(filepath.Join(fresh, "pung.exe"), "-version"); v != m.Version {
		os.RemoveAll(fresh)
		return fmt.Errorf("the new Pung does not start on this PC (it answered %q)", v)
	}
	// the approval before anything that runs is stopped: a No leaves the PC as it was
	if err := pcApprove(say); err != nil {
		os.RemoveAll(fresh)
		return err
	}

	say("Putting Pung in place")
	old := filepath.Join(sup, ".app-old")
	prev := portOf(app)
	// the Pung that runs ends first: its devices in Live pause until the new one is up
	if isFile(pcExe()) {
		run(pcExe(), "-agent", "remove") //nolint:errcheck
	} else {
		run(filepath.Join(fresh, "pung.exe"), "-agent", "remove") //nolint:errcheck
	}
	closeApp() // (an open app holds its file in the folder that is replaced)
	os.RemoveAll(old)
	had := false
	if _, err := os.Stat(app); err == nil {
		if err := renameSoon(app, old); err != nil {
			os.RemoveAll(fresh)
			// the Pung of before was stopped above: started again where it stands, or it stayed stopped and was not
			// started at sign-in any more until the installer ran again (the review of 2026-12-09)
			run(pcExe(), append([]string{"-agent", "install"}, pcPungArgs()...)...) //nolint:errcheck
			return fmt.Errorf("the Pung of before is in use by another program (an antivirus scan, a window on its folder): it plays on as it was; try again in a minute: %w", err)
		}
		had = true
	}
	back := func() { // the Pung of before, running again
		os.RemoveAll(app)
		if had && os.Rename(old, app) == nil {
			run(pcExe(), append([]string{"-agent", "install"}, pcPungArgs()...)...) //nolint:errcheck
		}
	}
	if err := os.Rename(fresh, app); err != nil {
		back()
		return err
	}
	port := freePort(prev)
	setPort(app, port)
	// a plugin a Pung started by hand left in the player's own VST3 folder would
	// stand in a host's list beside this one (both are Pung's)
	if os.Getenv("PUNG_INSTALL_VST3") == "" {
		os.RemoveAll(filepath.Join(pcUserVST3(), "Pung.vst3"))
	}

	say("Starting Pung")
	if out, err := run(pcExe(), append([]string{"-agent", "install"}, pcPungArgs()...)...); err != nil {
		back()
		return fmt.Errorf("Pung could not be started: %s", out)
	}
	for i := 0; i < 240; i++ { // (a first start reads every module once)
		if v, ok := macAnswers(port); ok && v == m.Version {
			os.RemoveAll(old)
			pcPlaceApp(say)
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	back()
	return fmt.Errorf("the new Pung did not answer within two minutes: the Pung of before is back (its log: %s)", pcLog())
}

// pcAppExe: the Pung app, the door to the rack (windows/app/main.cpp), as the package carries it
func pcAppExe() string { return filepath.Join(pcApp(), "pung-app.exe") }

// pcPlaceApp: "Pung" in the Start menu and a .pungstack opened by the app, as
// Pung.app in the Applications folder is on a Mac (macPlaceApp). The app does
// it itself (-register), in the player's own places: no approval. A package
// without the app (before 0.9.1) has nothing to place, and a failure here
// leaves Pung installed: the rack is on its page all the same.
func pcPlaceApp(say func(string)) {
	if !isFile(pcAppExe()) {
		return
	}
	if _, err := run(pcAppExe(), "-register"); err == nil {
		say("Pung is in your Start menu")
	}
}

// closeApp: every open window of THIS install's app closed as its X closes it
// (its placement kept; a development build elsewhere is left alone), waited
// for, and ended by force only if it did not go within eight seconds.
func closeApp() {
	user32, k32 := syscall.NewLazyDLL("user32.dll"), syscall.NewLazyDLL("kernel32.dll")
	enum, className, threadPid := user32.NewProc("EnumWindows"), user32.NewProc("GetClassNameW"), user32.NewProc("GetWindowThreadProcessId")
	post, imageName := user32.NewProc("PostMessageW"), k32.NewProc("QueryFullProcessImageNameW")
	const wmClose, queryLimited, synchronize, terminate = 0x0010, 0x1000, 0x00100000, 0x0001
	want := strings.ToLower(pcAppExe())
	var procs []syscall.Handle
	cb := syscall.NewCallback(func(h, _ uintptr) uintptr {
		var cls [64]uint16
		className.Call(h, uintptr(unsafe.Pointer(&cls[0])), 64) //nolint:errcheck
		if syscall.UTF16ToString(cls[:]) != "PungApp" {
			return 1
		}
		var pid uint32
		threadPid.Call(h, uintptr(unsafe.Pointer(&pid))) //nolint:errcheck
		p, err := syscall.OpenProcess(queryLimited|synchronize|terminate, false, pid)
		if err != nil {
			return 1
		}
		var buf [1024]uint16
		n := uint32(len(buf))
		if r, _, _ := imageName.Call(uintptr(p), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); r != 0 &&
			strings.ToLower(syscall.UTF16ToString(buf[:n])) == want {
			post.Call(h, wmClose, 0, 0) //nolint:errcheck
			procs = append(procs, p)
			return 1
		}
		syscall.CloseHandle(p) //nolint:errcheck
		return 1
	})
	enum.Call(cb, 0) //nolint:errcheck
	for _, p := range procs {
		if ev, _ := syscall.WaitForSingleObject(p, 8000); ev != syscall.WAIT_OBJECT_0 {
			syscall.TerminateProcess(p, 1)       //nolint:errcheck
			syscall.WaitForSingleObject(p, 2000) //nolint:errcheck
		}
		syscall.CloseHandle(p) //nolint:errcheck
	}
}

// renameSoon: a folder renamed, waited for while Windows still holds a file in it (a program just ended)
func renameSoon(from, to string) error {
	var err error
	for i := 0; i < 50; i++ {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return err
}

// removeMac: Pung off this PC: stopped, no longer started at sign-in, its
// program and the plugin gone. Sounds, samples and settings stay unless
// everything is asked for.
func removeMac(everything bool) error {
	// Pung's rule in the firewall goes with it (asked for only where a rule
	// names the program; a No leaves the rule, which opens nothing without Pung)
	if _, naming, _ := fwState(fwRules(), pcExe()); naming > 0 && pcFirewall() {
		elevated("cmd.exe", "/d /c "+fwRemoveScript(pcExe())) //nolint:errcheck
	}
	if isFile(pcExe()) {
		if out, err := run(pcExe(), "-agent", "remove"); err != nil {
			return fmt.Errorf("Pung does not stop: %s", out)
		}
	}
	// the Start menu's "Pung" and the .pungstack association go with the app
	// (an app that is open is closed first: its file is removed below)
	if isFile(pcAppExe()) {
		closeApp()
		run(pcAppExe(), "-unregister") //nolint:errcheck
	}
	for _, p := range []string{pcApp(), filepath.Join(pcSupport(), ".app-old"), filepath.Join(pcSupport(), ".app-new"), pcBundle()} {
		if err := removeSoon(p); err != nil {
			return err
		}
	}
	if everything {
		return removeSoon(pcSupport())
	}
	// its identity goes in any case (its key, its grant, its roster): a PC given away or sold that gets Pung again is a
	// new deployment that joins by its player's sign-in, never the old account by itself (the review of 2026-12-09, as
	// on a Move); sounds, samples and settings stay
	return removeSoon(filepath.Join(pcSupport(), "peer"))
}

func removeSoon(p string) error {
	var err error
	for i := 0; i < 50; i++ {
		if err = os.RemoveAll(p); err == nil {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return err
}
