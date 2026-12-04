//go:build unix

package main

import (
	"os"
	"syscall"
)

// startAgain: this Pung, started anew as the same process (the service's pid
// file stays true; a watcher keeps its child)
func startAgain(exe string) error { return syscall.Exec(exe, os.Args, os.Environ()) }
