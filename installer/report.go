package main

// report.go: what the installer did, as a file a player can send when asking
// for help (the footer's "Save a report"). Until 2026-12-02 a player who got
// stuck had nothing to show but a screenshot (Kago, on Discord). It holds the
// installer's own steps and what came back, the Push's answers (versions, the
// address it was found at) and nothing secret: no key, no key's text, no file
// path of this computer.

import (
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"
)

var notes struct {
	mu    sync.Mutex
	lines []string
}

// note: one line for the report (the newest 500 are kept)
func note(format string, a ...any) {
	notes.mu.Lock()
	defer notes.mu.Unlock()
	notes.lines = append(notes.lines, time.Now().Format("15:04:05.000 ")+fmt.Sprintf(format, a...))
	if len(notes.lines) > 500 {
		notes.lines = notes.lines[len(notes.lines)-500:]
	}
}

func report() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Pung Installer %s, %s/%s, %s\n\n", version, runtime.GOOS, runtime.GOARCH, time.Now().Format(time.RFC3339))
	st.mu.Lock()
	what := map[string]any{"target": st.Target, "phase": st.Phase, "addr": st.Addr, "error": st.Error, "error_why": st.ErrorWhy,
		"online": st.Online, "push_hack_ref": st.Manifest.PushHack.Ref, "searched": st.Searched, "found": st.Found,
		"local_net_denied": st.LocalNetDenied, "updated": st.Updated, "did": st.Did, "steps": st.Steps, "push": st.Push, "mac": st.Mac,
		"key": st.KeyName != ""}
	if st.Latest != nil {
		what["latest"] = st.Latest.Version
	}
	st.mu.Unlock()
	raw, _ := json.MarshalIndent(what, "", "  ")
	b.Write(raw)
	b.WriteString("\n\nWhat happened:\n")
	notes.mu.Lock()
	for _, l := range notes.lines {
		b.WriteString(l + "\n")
	}
	notes.mu.Unlock()
	return b.String()
}
