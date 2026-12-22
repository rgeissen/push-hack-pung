package main

// remotescript.go: on a computer, Pung's Remote Script (remotescript/Pung: Push Hack's, unchanged, as a Push runs it)
// put into Live's User Library, Remote Scripts/Pung, where Live lists it as the Control Surface "Pung". Chosen once in
// Live's settings, it lets Pung ask Live as it does on a Push (127.0.0.1:7704, live.go): a Move's Set opened in Live is
// completed with its Schwung slots (moveinlive.go), a kept stack brought into Live (setbring.go). Live does not load
// a script by itself for a port a program offers (docs/MOVE-SETS-IN-LIVE.md), so the choice is the player's, once.

import (
	"bytes"
	"embed"
	"io/fs"
	"log"
	"os"
	"path"
	"path/filepath"
)

//go:embed all:remotescript
var remoteScriptFS embed.FS

// installRemoteScript: the script written into <lib>/Remote Scripts/Pung where any of its files differs; how many
// files were written. Live reads a script when it starts: a script changed under a running Live is its next start's.
func installRemoteScript(lib string) (int, error) {
	if lib == "" {
		return 0, nil
	}
	dst := filepath.Join(lib, "Remote Scripts")
	wrote := 0
	err := fs.WalkDir(remoteScriptFS, "remotescript", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel("remotescript", filepath.FromSlash(p))
		target := filepath.Join(dst, rel)
		want, err := remoteScriptFS.ReadFile(path.Clean(p))
		if err != nil {
			return err
		}
		if have, err := os.ReadFile(target); err == nil && bytes.Equal(have, want) {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, want, 0o644); err != nil {
			return err
		}
		wrote++
		return nil
	})
	return wrote, err
}

// putRemoteScript: on a computer, at the start: the script in the User Library Live uses
func putRemoteScript() {
	if !onComputer || onDesktop || inApp() { // (no Live for a Linux computer, docs/PUNG-LINUX.md point 7, or an iPad)
		return
	}
	lib := liveUserLibrary()
	if _, err := os.Stat(lib); err != nil {
		return // (no Live here yet, or its User Library is elsewhere: nothing is made in its place)
	}
	n, err := installRemoteScript(lib)
	if err != nil {
		log.Printf("remote script: %v", err)
	} else if n > 0 {
		log.Printf("remote script: Pung's put into %s (choose Pung as a Control Surface in Live's settings, once)", filepath.Join(lib, "Remote Scripts", "Pung"))
	}
}
