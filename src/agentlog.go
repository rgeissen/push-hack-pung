//go:build darwin || windows

package main

import (
	"io"
	"os"
)

// keepLogSmall: nobody turns the log of a Pung that runs by itself over (a
// Mac's launch agent, a PC's start at sign-in), so Pung does at its start:
// past 8 MB the log goes to pung.log.1 (the one before is dropped) and starts
// again. The file stays the same one: macOS holds it open for Pung.
func keepLogSmall() {
	p := os.Getenv("PUNG_LOG")
	if p == "" {
		return
	}
	st, err := os.Stat(p)
	if err != nil || st.Size() < 8<<20 {
		return
	}
	in, err := os.Open(p)
	if err != nil {
		return
	}
	defer in.Close()
	out, err := os.Create(p + ".1")
	if err != nil {
		return
	}
	_, err = io.Copy(out, in)
	out.Close()
	if err == nil {
		os.Truncate(p, 0) //nolint:errcheck
	}
}
