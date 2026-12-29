//go:build ios

package main

// place_ios.go: where Pung's things are on an iPad (docs/PUNG-IOS.md). Pung runs inside the app and inside the Pung
// Rack's AUv3 extension, never on its own; both share the App Group's container, whose path the Swift side hands over
// as PUNG_DATA before Pung starts (an iOS process has no home folder of its own to look in).
//
//	<App Group>/Pung/            Pung's data: states, sounds, presets, stacks, samples
//	<app bundle>/Frameworks/     the instruments, built into the app (App Review 2.5.2: nothing native is downloaded)

/*
#include <dlfcn.h>
#include <stdlib.h>
// the paths library (ios/paths: macos/paths/pungpaths.c built for iOS, a framework the app and the extension load at
// their start), found at run time: a build without it (the host test) simply answers nothing
static int pung_paths_root_ios(const char *root) {
	void (*set)(const char *) = (void (*)(const char *))dlsym(RTLD_DEFAULT, "pung_paths_set_root");
	if (!set) return 0;
	set(root);
	return 1;
}
*/
import "C"

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"
)

func homeDir() string {
	if d := os.Getenv("PUNG_DATA"); d != "" {
		return filepath.Dir(d)
	}
	h, _ := os.UserHomeDir()
	return h
}

func defaultDataDir() string {
	if d := os.Getenv("PUNG_DATA"); d != "" {
		return d
	}
	return filepath.Join(homeDir(), "Library", "Application Support", "Pung")
}

// no plugin folder and no Live library on an iPad: a host finds the Rack through the app's extension
func defaultVST3Dir() string { return "" }
func defaultPresets() string { return "" }

func listenAddr(port int) string { return fmt.Sprintf("127.0.0.1:%d", port) }

const loopbackOnly = true

// soundsBase: the folder whose presets/ is the sound store. On an iPad that is Pung's data folder (its presets/, the
// App Group's library the app and the plugin share: ios/shared/PungEngine.swift), never the app's bundle, which an
// iPad keeps read-only (the simulator does not: a preset taken from a peer was written into the bundle there and lost
// to the library, 2026-12-20, ios/run-synctest.sh). main takes it from -data (presetsInData): Go reads the process's
// environment once, when the library loads, before the app sets PUNG_DATA, so that is not seen here.
func soundsBase(exeDir string) string { return exeDir }

const presetsInData = true

// the instruments are the app's own: no catalog is fetched to install from (packAddress empty)
const packPlatform = "ios-arm64"
const packAddress = ""

// pushFolders: the Push's folders, on an iPad, as on a Mac (place_darwin.go): instruments name /data/UserData in their
// code (MrSample browses /data/UserData/UserLibrary/Samples, Tablor keeps its wavetables beside it); the paths library
// answers such a path from the App Group's UserData, which the app and every Pung Rack share. The names stay the Push's,
// so a Set or a preset that names a sample crosses.
func pushFolders(data string) {
	root := filepath.Join(sharedKeep(data), "UserData")
	for _, d := range []string{filepath.Join("UserLibrary", "Samples"), "schwung", ".shm"} {
		os.MkdirAll(filepath.Join(root, d), 0o755) //nolint:errcheck
	}
	c := C.CString(root)
	ok := C.pung_paths_root_ios(c) == 1
	C.free(unsafe.Pointer(c))
	os.Setenv("PUNG_USERDATA", root)
	if !ok {
		log.Printf("userdata: no paths library here (the instruments that name /data/UserData find nothing)")
		return
	}
	// (said once, so a test and a report can tell: the Push's path, asked as an instrument asks it)
	if _, err := os.Stat("/data/UserData/UserLibrary/Samples"); err == nil {
		log.Printf("userdata: /data/UserData is answered from %s", root)
	} else {
		log.Printf("userdata: /data/UserData is not answered (%v)", err)
	}
}

// sharedKeep: the App Group's folder the app and the Pung Rack's extension both keep their library in (the extension's
// data folder; ios/shared/PungEngine.swift links the app's to it)
func sharedKeep(data string) string { return filepath.Join(filepath.Dir(data), "Pung") }

// moduleTreeFor: the instruments run from a mirror in the App Group, their own folders writable there and shared by
// the app and every Pung Rack (moduletree.go); the bundle is read-only on an iPad
func moduleTreeFor(modules, data string) string {
	// (a folder named modules: an instrument's library is found by the "/modules/<kind>/<id>/" in its path, iosdl.h)
	return mirrorModuleTree(modules, filepath.Join(sharedKeep(data), "mirror", "modules"))
}

func liveLibrary() (home, user string) { return "", "" }

const pushLinks = false

const serviceLog = ""

// the framework that stands for a module's library in the app (ios/embed-instruments.sh names it, src/iosdl.h opens it):
// <app>/modules/<kind>/<id>/.../<file>.so -> <app>/Frameworks/PM_<id>_<file>.framework/PM_<id>_<file>
func init() {
	releaseURL = "" // (the App Store updates Pung on an iPad, and says so itself)
	// the first standing question soon after a start: an app runs while its player looks at it, and its facts are what
	// its panel on pung.live shows (an iPad has no address a browser may ask: peerstanding.go, about)
	standingFirst = 15 * time.Second
	pageListens = false // (the windows reach Pung in the process: inproc.go; another app could hold a port, or knock on it)
	iosLibrary = func(p string) string {
		p = filepath.Clean(p) // (modules/chain/../sound_generators/...: as src/iosdl.h reads it)
		i := strings.Index(p, "/modules/")
		if i < 0 {
			return p
		}
		rel := strings.Split(p[i+len("/modules/"):], "/")
		if len(rel) < 2 {
			return p
		}
		id := "chain"
		if rel[0] != "chain" {
			if len(rel) < 3 {
				return p
			}
			id = rel[1]
		}
		name := []byte("PM_" + id + "_" + strings.TrimSuffix(filepath.Base(p), ".so"))
		for k := 3; k < len(name); k++ {
			c := name[k]
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
				name[k] = '_'
			}
		}
		n := string(name)
		// (the app's Frameworks: the instruments run from a mirror in the App Group, moduletree.go, whose folder has
		// none; shippedDir is the app's bundle, set before the mirror is made)
		return filepath.Join(shippedDir(), "Frameworks", n+".framework", n)
	}
	// an instrument's library from the player's other Pungs keeps 1 GB free beside it, not a tenth of the disk as on a
	// computer: iPadOS manages an iPad's storage itself, and a tenth (25 GB of 256) left most iPads taking no sample at
	// all (the sync check met it, 2026-12-21)
	deepRoom = func(string) int64 { return libraryRoom }
	leanRoom = 4 << 30 // (tables and recordings that presets lean on fill no phone: the presets come first, peerplaces.go)
}
