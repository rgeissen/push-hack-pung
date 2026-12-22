//go:build !windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A Pung that writes its log into a file (an app, a PC's) keeps the process's own output open: the instruments' C prints
// go there, and a number that is closed is given to the next connection. Asked of a program of its own around logto.go:
// a test's own output is held by the testing package.
func TestTheLogLeavesTheProcessesOutputOpen(t *testing.T) {
	d := t.TempDir()
	src, err := os.ReadFile("logto.go")
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(d, "go.mod"), []byte("module l\n\ngo 1.21\n"), 0o644) //nolint:errcheck
	os.WriteFile(filepath.Join(d, "logto.go"), src, 0o644)                           //nolint:errcheck
	os.WriteFile(filepath.Join(d, "main.go"), []byte(`package main

import ("os"; "runtime"; "syscall"; "time")

func main() {
	logTo("log")
	for i := 0; i < 5; i++ { runtime.GC(); time.Sleep(20 * time.Millisecond) }
	var st syscall.Stat_t
	for _, fd := range []int{1, 2} { if syscall.Fstat(fd, &st) != nil { os.Exit(7 + fd) } }
}
`), 0o644) //nolint:errcheck
	cmd := exec.Command("go", "run", ".")
	cmd.Dir = d
	cmd.Env = append(os.Environ(), "GOFLAGS=", "GOWORK=off", "GOTOOLCHAIN=local")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the process's own output was closed: %v\n%s", err, b)
	}
}
