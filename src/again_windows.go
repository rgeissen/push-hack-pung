//go:build windows

package main

import (
	"os"
	"os/exec"
	"syscall"
)

// startAgain: a process cannot replace itself on Windows (syscall.Exec
// answers "not supported", and until 2026-12-04 a hang's restart ended Pung
// there for good). Under a watcher this Pung ends with againExit and the
// watcher starts it at once (supervisor.go); without one it starts its
// successor itself and ends. The successor is born in this Pung's job, which
// therefore stops killing what is in it when it closes (releaseOwnJob: what
// the modules started has ended by now). The successor waits for the port
// (listenWaiting).
func startAgain(exe string) error {
	if supervisedBy() != 0 {
		os.Exit(againExit)
	}
	releaseOwnJob()
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Env = os.Environ()
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	if err := cmd.Start(); err != nil {
		return err
	}
	os.Exit(0)
	return nil
}
