//go:build windows

package main

// agent_windows.go: Pung kept running on a PC.
//
// On a Mac macOS starts Pung when the player logs in and again whenever it
// ends (agent_darwin.go). Windows does the first for a program of the
// player's own without an administrator (the Run key of the player's own
// registry), and nothing does the second, so Pung's own watcher does, as on a
// Push (supervisor.go, supervisor_windows.go). pung.exe is built as a program
// without a console (windows/build.sh), so nothing flashes on the screen at
// sign-in.
//
//	pung -agent install [-data … -vst3-dir …]   start Pung at sign-in, and start it now
//	pung -agent remove                          stop Pung, and no longer start it at sign-in
//	pung -agent status                          "running", "stopped" or "none"
//	pung -agent restart                         stop Pung and start it again (a new Pung put in place)
//
// The Pung Installer calls them. The Run entry starts this very program file
// with the flags given here, and its log in %LOCALAPPDATA%\Pung\Logs.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

var (
	advapi32         = syscall.NewLazyDLL("advapi32.dll")
	pRegCreateKeyExW = advapi32.NewProc("RegCreateKeyExW")
	pRegSetValueExW  = advapi32.NewProc("RegSetValueExW")
	pRegDeleteValueW = advapi32.NewProc("RegDeleteValueW")
)

const (
	createNewProcessGroup = 0x00000200
	createBreakawayFromJb = 0x01000000
)

// agentLabel: the Run entry's name (PUNG_AGENT_LABEL: a test's own)
func agentLabel() string {
	if v := os.Getenv("PUNG_AGENT_LABEL"); v != "" {
		return v
	}
	return "Pung"
}

// agentLog: where a Pung started at sign-in writes its log (PUNG_AGENT_LOG: a test's own)
func agentLog() string {
	if v := os.Getenv("PUNG_AGENT_LOG"); v != "" {
		return v
	}
	return filepath.Join(localAppData(), "Pung", "Logs", "pung.log")
}

func runKeyOpen(access uint32) (syscall.Handle, error) {
	var k syscall.Handle
	name, _ := syscall.UTF16PtrFromString(runKey)
	r, _, _ := pRegCreateKeyExW.Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(name)), 0, 0, 0,
		uintptr(access), 0, uintptr(unsafe.Pointer(&k)), 0)
	if r != 0 {
		return 0, fmt.Errorf("the registry's Run key: %w", syscall.Errno(r))
	}
	return k, nil
}

// runEntry: the command line the Run entry holds ("": none)
func runEntry() string {
	k, err := runKeyOpen(syscall.KEY_READ)
	if err != nil {
		return ""
	}
	defer syscall.RegCloseKey(k) //nolint:errcheck
	name, _ := syscall.UTF16PtrFromString(agentLabel())
	var typ, n uint32
	if syscall.RegQueryValueEx(k, name, nil, &typ, nil, &n) != nil || n == 0 {
		return ""
	}
	buf := make([]uint16, n/2+1)
	if syscall.RegQueryValueEx(k, name, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &n) != nil {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func setRunEntry(cmdline string) error {
	k, err := runKeyOpen(syscall.KEY_WRITE)
	if err != nil {
		return err
	}
	defer syscall.RegCloseKey(k) //nolint:errcheck
	name, _ := syscall.UTF16PtrFromString(agentLabel())
	val, _ := syscall.UTF16FromString(cmdline)
	if r, _, _ := pRegSetValueExW.Call(uintptr(k), uintptr(unsafe.Pointer(name)), 0, syscall.REG_SZ,
		uintptr(unsafe.Pointer(&val[0])), uintptr(len(val)*2)); r != 0 {
		return fmt.Errorf("writing the Run entry: %w", syscall.Errno(r))
	}
	return nil
}

func dropRunEntry() error {
	k, err := runKeyOpen(syscall.KEY_WRITE)
	if err != nil {
		return err
	}
	defer syscall.RegCloseKey(k) //nolint:errcheck
	name, _ := syscall.UTF16PtrFromString(agentLabel())
	if r, _, _ := pRegDeleteValueW.Call(uintptr(k), uintptr(unsafe.Pointer(name))); r != 0 && syscall.Errno(r) != syscall.ERROR_FILE_NOT_FOUND {
		return fmt.Errorf("removing the Run entry: %w", syscall.Errno(r))
	}
	return nil
}

// splitCommandLine: a command line split as a program's C runtime splits it
// (the rules syscall.EscapeArg writes for: backslashes count only before a
// quote, 2n of them and a quote are n and a toggle, 2n+1 are n and a quote)
func splitCommandLine(s string) []string {
	var out []string
	var cur strings.Builder
	in, any := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\\':
			n := 0
			for i < len(s) && s[i] == '\\' {
				n++
				i++
			}
			if i < len(s) && s[i] == '"' {
				cur.WriteString(strings.Repeat("\\", n/2))
				if n%2 == 1 {
					cur.WriteByte('"')
				} else {
					in = !in
				}
			} else {
				cur.WriteString(strings.Repeat("\\", n))
				i--
			}
			any = true
		case c == '"':
			in = !in
			any = true
		case (c == ' ' || c == '\t') && !in:
			if any {
				out = append(out, cur.String())
				cur.Reset()
				any = false
			}
		default:
			cur.WriteByte(c)
			any = true
		}
	}
	if any {
		out = append(out, cur.String())
	}
	return out
}

func joinCommandLine(args []string) string {
	q := make([]string, len(args))
	for i, a := range args {
		q[i] = syscall.EscapeArg(a)
	}
	return strings.Join(q, " ")
}

// entryPlaces: the program and the data folder a command line names
func entryPlaces(args []string) (exe, data string) {
	data = defaultDataDir()
	if len(args) > 0 {
		exe = args[0]
	}
	for i := 1; i+1 < len(args); i++ {
		if args[i] == "-data" || args[i] == "--data" {
			data = args[i+1]
		}
	}
	return exe, data
}

// pungsOf: the processes running this program file (a watcher and its Pung)
func pungsOf(exe string) []int {
	var out []int
	self := os.Getpid()
	for _, p := range winListProcs() {
		if p.pid != self && p.exe != "" && strings.EqualFold(filepath.Clean(p.exe), filepath.Clean(exe)) {
			out = append(out, p.pid)
		}
	}
	return out
}

// stopPung: the Pung of a data folder asked to stop, and this program's waited
// for; one that does not end in its time is ended (a watcher ended takes its
// Pung along)
func stopPung(exe, data string) {
	askStop(data) // (also heard by a Pung of that folder started by hand from another program file: the new one waits for its port)
	if len(pungsOf(exe)) == 0 {
		return
	}
	for i := 0; i < 150; i++ {
		if len(pungsOf(exe)) == 0 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	for _, pid := range pungsOf(exe) {
		killPID(pid)
	}
}

// startDetached: a Pung that outlives what started it (the installer), with no window
func startDetached(args []string) error {
	for _, flags := range []uint32{createNoWindow | createNewProcessGroup | createBreakawayFromJb, createNoWindow | createNewProcessGroup} {
		cmd := exec.Command(args[0])
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: joinCommandLine(args), HideWindow: true, CreationFlags: flags}
		cmd.Dir = filepath.Dir(args[0])
		err := cmd.Start()
		if err == nil {
			cmd.Process.Release() //nolint:errcheck
			return nil
		}
		if flags&createBreakawayFromJb == 0 {
			return err
		}
		// (started inside a job that lets nothing leave it: then without asking to)
	}
	return nil
}

func agentState() string {
	args := splitCommandLine(runEntry())
	if len(args) == 0 {
		return "none"
	}
	exe, _ := entryPlaces(args)
	if len(pungsOf(exe)) > 0 {
		return "running"
	}
	return "stopped"
}

func agentMain(what, exe string, args []string) error {
	switch what {
	case "status":
		fmt.Println(agentState())
		return nil
	case "remove":
		entry := splitCommandLine(runEntry())
		err := dropRunEntry()
		if len(entry) > 0 {
			stopPung(entryPlaces(entry))
		}
		return err
	case "restart":
		entry := splitCommandLine(runEntry())
		if len(entry) == 0 {
			return errors.New("-agent restart: Pung is not set to start at sign-in (-agent install)")
		}
		stopPung(entryPlaces(entry))
		return startDetached(entry)
	case "install":
		real, err := filepath.Abs(exe)
		if err != nil {
			return err
		}
		for i, a := range args { // (a path must not depend on where this was run)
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
		if old := splitCommandLine(runEntry()); len(old) > 0 { // an entry from before: its Pung ends first
			stopPung(entryPlaces(old))
		}
		entry := append(append([]string{real}, args...), "-log", logPath)
		_, data := entryPlaces(entry)
		stopPung(real, data) // (this program, started by hand on the same folder)
		if err := setRunEntry(joinCommandLine(entry)); err != nil {
			return err
		}
		return startDetached(entry)
	}
	return fmt.Errorf("-agent %s: install, remove, status or restart", what)
}

// startsCalm: Pung's watcher gives up after five short lives (supervisor.go);
// nothing else starts it again on a PC.
func startsCalm(data string) {}
