//go:build darwin

package main

// place_darwin.go: where Pung's things are on a Mac (docs/PUNG-MACOS.md,
// "Where things live on a Mac"), all in the player's own folders: nothing
// here needs an administrator.
//
//	~/Library/Application Support/Pung/           Pung's data (states, sounds, installed modules, the socket)
//	~/Library/Application Support/Pung/app/       Pung itself, as its package carries it (the installer's)
//	~/Library/Application Support/Pung/UserData/  what stands for the Push's /data/UserData (below)
//	~/Library/Audio/Plug-Ins/VST3/Pung.vst3       the plugin Live loads

/*
#cgo LDFLAGS: -lpungpaths
#include <stdlib.h>
void pung_paths_set_root(const char *root);
void pung_paths_set_home(const char *home, const char *keep);
*/
import "C"

import (
	"encoding/xml"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"unsafe"
)

func homeDir() string {
	h, err := os.UserHomeDir()
	if err != nil || h == "" {
		h = os.Getenv("HOME")
	}
	return h
}

func defaultDataDir() string {
	return filepath.Join(homeDir(), "Library", "Application Support", "Pung")
}
func defaultVST3Dir() string { return filepath.Join(homeDir(), "Library", "Audio", "Plug-Ins", "VST3") }

// defaultPresets: none. On a Push Pung writes a rack a module into Live's
// library, which is how Push's own browser finds them; Live on a computer
// lists a plugin's devices itself.
func defaultPresets() string { return "" }

// listenAddr: this Mac alone. A computer is carried into networks that are
// not its owner's, and Pung answers whoever reaches it.
func listenAddr(port int) string { return fmt.Sprintf("127.0.0.1:%d", port) }

const loopbackOnly = true

// packPlatform: the module pack this Pung takes (modpack.go): a module is a
// compiled library, and a Push's does not load here.
const packPlatform = "macos-arm64"

const packAddress = "https://pung.live/catalog/macos-arm64/catalog.json"

// pushFolders: the Push's folders, on a Mac. Modules name /data/UserData in
// their code (userdata.go); a Mac has no such folder and its owner cannot
// make one without an administrator. Pung is linked with a small library
// (macos/paths/pungpaths.c) that looks for such a path under Pung's own
// folder instead, for everything in this process and in the processes it
// starts. The names stay Move's: a module is told, and saves, the path as a
// Push has it, so a Set crosses.
func pushFolders(data string) {
	root := filepath.Join(data, "UserData")
	if err := os.MkdirAll(filepath.Join(root, ".shm"), 0o755); err != nil { // (.shm: what stands for /dev/shm)
		log.Printf("userdata: %v (modules will not find the folders they name)", err)
		return
	}
	c := C.CString(root)
	C.pung_paths_set_root(c)
	C.free(unsafe.Pointer(c))
	os.Setenv("PUNG_USERDATA", root) // (a process a module starts is told the same)
	abletonDir, userLibraryAt = liveLibrary()
	// The player's Documents, Desktop and Downloads are not a module's to open: macOS holds a background
	// program there until the player answers a dialog (pungpaths.c). They are folders of Pung's own for
	// everything in this process; Live's User Library, where it lies in one of them, stays the player's.
	home := homeDir()
	for _, d := range []string{"Documents", "Desktop", "Downloads"} {
		os.MkdirAll(filepath.Join(root, ".home", d), 0o755) //nolint:errcheck
	}
	keep := ""
	if lib := liveUserLibrary(); pathWithin(lib, home) {
		keep = lib
	}
	ch, ck := C.CString(home), C.CString(keep)
	C.pung_paths_set_home(ch, ck)
	C.free(unsafe.Pointer(ch))
	C.free(unsafe.Pointer(ck))
	os.Setenv("PUNG_HOME_GUARD", home+"\n"+keep)
}

// liveLibrary: where Live keeps its libraries on this Mac (~/Music/Ableton:
// the packs), and the player's User Library, which Live's settings may name
// anywhere (Library.cfg of the Live last used; "": none found, the usual place)
func liveLibrary() (home, user string) {
	home = filepath.Join(homeDir(), "Music", "Ableton")
	cfgs, _ := filepath.Glob(filepath.Join(homeDir(), "Library", "Preferences", "Ableton", "Live *", "Library.cfg"))
	sort.Slice(cfgs, func(i, j int) bool {
		a, _ := os.Stat(cfgs[i])
		b, _ := os.Stat(cfgs[j])
		return a != nil && b != nil && a.ModTime().After(b.ModTime())
	})
	for _, p := range cfgs {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if dir := userLibraryIn(raw); dir != "" && isDir(dir) {
			return home, dir
		}
	}
	return home, ""
}

// userLibraryIn: the User Library a Library.cfg names ("": it names none)
func userLibraryIn(raw []byte) string {
	var doc struct {
		Projects []struct {
			Name struct {
				Value string `xml:"Value,attr"`
			} `xml:"ProjectName"`
			Path struct {
				Value string `xml:"Value,attr"`
			} `xml:"ProjectPath"`
		} `xml:"ContentLibrary>UserLibrary>LibraryProject"`
	}
	if xml.Unmarshal(raw, &doc) != nil {
		return ""
	}
	for _, p := range doc.Projects {
		if p.Path.Value != "" && p.Name.Value != "" {
			return filepath.Join(p.Path.Value, p.Name.Value)
		}
	}
	return ""
}
