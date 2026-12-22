package main

import (
	"log"
	"os"
)

// logTo: the log, and what is written to the standard output and error,
// appended to a file (-log: a Pung nobody started from a terminal). A
// watcher's child is handed the same file as its own output (supervisor.go),
// so what a module prints lands there too.
// stdioKept: the files Go began with. Dropped, the collector closes them (os.NewFile gives each a finalizer), and the
// process's own 1 and 2 with them: what an instrument prints in C then went into whatever took those numbers next, a
// connection to Live's Remote Script on the iPad (found 2026-12-22).
var stdioKept = [2]*os.File{os.Stdout, os.Stderr}

func logTo(path string) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		log.Printf("-log %s: %v", path, err)
		return
	}
	log.SetOutput(f)
	os.Stdout, os.Stderr = f, f
}
