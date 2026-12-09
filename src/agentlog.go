package main

import (
	"io"
	"os"
	"time"
)

// keepLogSmall: nobody turns the log of a Pung that runs by itself over (a
// Mac's launch agent, a PC's start at sign-in), so Pung does at its start:
// past 8 MB the log goes to pung.log.1 (the one before is dropped) and starts
// again. The file stays the same one: macOS holds it open for Pung.
func keepLogSmall() {
	p := os.Getenv("PUNG_LOG")
	if p == "" {
		p = serviceLog // (a Push's service, a Move's boot entry: they write it, and name it nowhere Pung reads)
	}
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

// keepLogSmallWhileRunning: the log looked at every hour as well: a Push runs for weeks between starts, and its log
// had grown to 13 MB (the owner's Push, 2026-12-09); a Mac's and a PC's were trimmed at the start only
func keepLogSmallWhileRunning() {
	go func() {
		for range time.Tick(time.Hour) {
			keepLogSmall()
		}
	}()
}
