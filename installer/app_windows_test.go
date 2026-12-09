//go:build windows

package main

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// The Pung app on a PC (windows/app/main.cpp) goes in and out with Pung: the
// installer puts "Pung" in the Start menu and the .pungstack association in
// place (pcPlaceApp), closes an app that is open before it replaces or removes
// its folder (closeApp: Windows moves no folder a running program is in), and
// removing Pung takes the app, its Start menu entry and its association away.
// Everything in a test's own places: a copy of the built app, a Start menu
// folder and a classes key of the test's, a stand-in Pung on a port of its own.
// Needs windows/build-app.sh to have run.
func TestTheAppGoesInAndOutWithPung(t *testing.T) {
	built, _ := filepath.Abs(filepath.Join("..", "build", "windows", "dist", "pung-app.exe"))
	if !isFile(built) {
		t.Skip("no pung-app.exe: windows/build-app.sh")
	}
	local, start := t.TempDir(), t.TempDir()
	t.Setenv("PUNG_INSTALL_LOCAL", local)
	t.Setenv("PUNG_INSTALL_VST3", t.TempDir())
	t.Setenv("PUNG_APP_START", start)
	cls := `Software\Pung\InstallerTestClasses`
	t.Setenv("PUNG_APP_CLASSES", cls)
	t.Setenv("PUNG_APP_KEY", `Software\Pung\InstallerTestApp`)
	t.Setenv("PUNG_APP_DATA", t.TempDir())
	t.Cleanup(func() {
		exec.Command("reg", "delete", `HKCU\`+cls, "/f").Run()                           //nolint:errcheck
		exec.Command("reg", "delete", `HKCU\Software\Pung\InstallerTestApp`, "/f").Run() //nolint:errcheck
	})
	// a stand-in that answers as a Pung would, so the app never starts the player's own
	pung := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"ok":true}`) //nolint:errcheck
	}))
	defer pung.Close()
	_, port, _ := net.SplitHostPort(pung.Listener.Addr().String())
	t.Setenv("PUNG_APP_PORT", port)

	os.MkdirAll(pcApp(), 0o755)
	in, _ := os.ReadFile(built)
	if err := os.WriteFile(pcAppExe(), in, 0o755); err != nil {
		t.Fatal(err)
	}
	said := ""
	pcPlaceApp(func(s string) { said = s })
	if !isFile(filepath.Join(start, "Pung.lnk")) || said == "" {
		t.Fatalf("no Start menu entry (said %q)", said)
	}
	if exec.Command("reg", "query", `HKCU\`+cls+`\.pungstack`).Run() != nil {
		t.Fatalf("no .pungstack association")
	}

	open := func() *exec.Cmd {
		c := exec.Command(pcAppExe())
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 100 && !hasWindow(c.Process.Pid); i++ {
			time.Sleep(100 * time.Millisecond)
		}
		if !hasWindow(c.Process.Pid) {
			c.Process.Kill() //nolint:errcheck
			t.Fatalf("the app showed no window")
		}
		return c
	}
	ended := func(c *exec.Cmd, why string) {
		done := make(chan struct{})
		go func() { c.Wait(); close(done) }() //nolint:errcheck
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			c.Process.Kill() //nolint:errcheck
			t.Fatalf("%s: the app is still open", why)
		}
	}

	// an install over an open app: it is closed (as its X closes it), and only it
	c := open()
	t0 := time.Now()
	closeApp()
	ended(c, "closeApp")
	if d := time.Since(t0); d > 7*time.Second {
		t.Errorf("closing took %v: it was ended by force, not closed", d)
	}

	// Pung removed with the app open: the app, its entry and its association go
	c = open()
	os.MkdirAll(filepath.Join(pcSupport(), "peer"), 0o755)                            //nolint:errcheck
	os.WriteFile(filepath.Join(pcSupport(), "peer", "key.pem"), []byte("key"), 0o600) //nolint:errcheck
	if err := removeMac(false); err != nil {
		t.Fatalf("remove: %v", err)
	}
	// its identity goes; a PC given away never rejoins the old account by itself (2026-12-09)
	if _, err := os.Stat(filepath.Join(pcSupport(), "peer")); !os.IsNotExist(err) {
		t.Errorf("its identity is still there")
	}
	ended(c, "remove")
	if isFile(pcAppExe()) {
		t.Errorf("the app is still there")
	}
	if isFile(filepath.Join(start, "Pung.lnk")) {
		t.Errorf("the Start menu entry is still there")
	}
	if exec.Command("reg", "query", `HKCU\`+cls+`\Pung.Stack`).Run() == nil {
		t.Errorf("the association is still there")
	}
}

// hasWindow: whether the process pid shows a window of the app's class
func hasWindow(pid int) bool {
	user32 := syscall.NewLazyDLL("user32.dll")
	find, threadPid := user32.NewProc("FindWindowExW"), user32.NewProc("GetWindowThreadProcessId")
	cls, _ := syscall.UTF16PtrFromString("PungApp")
	var h uintptr
	for {
		h, _, _ = find.Call(0, h, uintptr(unsafe.Pointer(cls)), 0)
		if h == 0 {
			return false
		}
		var p uint32
		threadPid.Call(h, uintptr(unsafe.Pointer(&p))) //nolint:errcheck
		if int(p) == pid {
			return true
		}
	}
}
