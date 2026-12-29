//go:build apk

package main

// place_apk.go: where Pung's things are in the Android app (docs/PUNG-ANDROID.md). Pung is a library in the app's
// process; the Kotlin side (android/app, PungEngine.kt) hands the folders over in the environment before it starts:
//
//	<files>/Pung/                 Pung's data (PUNG_DATA): states, sounds, presets, stacks, samples
//	<files>/shipped/<build>/      what the app carries and is no library: modules/, overrides/, screens/, probes.json,
//	                              unpacked from the app once for each build of it
//	<native library folder>/      every library, flat: libpung.so, libPM_<id>_<file>.so (PUNG_FRAMEWORKS). The only
//	                              place an app may run code from, and the only one Google Play accepts

/*
#define _GNU_SOURCE
#include <dlfcn.h>
#include <stdlib.h>
// the paths library (android/paths): every instrument names it before the C library, so its calls go there first
static int pung_paths_root_app(const char *root) {
	void (*set)(const char *) = (void (*)(const char *))dlsym(RTLD_DEFAULT, "pung_paths_set_root");
	if (!set) {
		void *l = dlopen("libpungpaths.so", RTLD_NOW);
		if (l) set = (void (*)(const char *))dlsym(l, "pung_paths_set_root");
	}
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

// appEnv: a word of the app's environment. Asked of the C library: Go copies the environment when the library loads,
// which may be before the app has said it.
func appEnv(name string) string {
	n := C.CString(name)
	defer C.free(unsafe.Pointer(n))
	return C.GoString(C.getenv(n))
}

// takeAppEnv: what the app said after Go had copied the environment, in Go's copy too. Without TMPDIR there Go makes its
// temporary files in /data/local/tmp, which no app may write to (a preset's clip, the scout).
func takeAppEnv() {
	for _, k := range []string{"TMPDIR", "HOME", "LD_LIBRARY_PATH", "PUNG_FRAMEWORKS", "PUNG_DATA", "PUNG_NO_SUPERVISOR", "PUNG_DEVICE_NAME"} {
		if v := appEnv(k); v != "" {
			os.Setenv(k, v) //nolint:errcheck
		}
	}
	if n := os.Getenv("PUNG_DEVICE_NAME"); n != "" {
		hostName = func() (string, error) { return n, nil }
	}
}

func homeDir() string { return filepath.Dir(defaultDataDir()) }

func defaultDataDir() string {
	if d := appEnv("PUNG_DATA"); d != "" {
		return d
	}
	return "/data/data/live.pung.android/files/Pung"
}

// no plugin folder and no Live library: Android has no plugin standard its music apps share
func defaultVST3Dir() string { return "" }
func defaultPresets() string { return "" }

func listenAddr(port int) string { return fmt.Sprintf("127.0.0.1:%d", port) }

const loopbackOnly = true

// the sound store is in Pung's data folder: what the app ships is replaced with each build
func soundsBase(exeDir string) string { return exeDir }

const presetsInData = true

// the instruments are the app's own: no catalog is fetched to install from (packAddress empty)
const packPlatform = "android-arm64"
const packAddress = ""

const pushLinks = false
const serviceLog = ""

func liveLibrary() (home, user string) { return "", "" }

// pushFolders: /data/UserData, which instruments name in their code, answered from Pung's own folder (the paths library)
func pushFolders(data string) {
	root := filepath.Join(data, "UserData")
	for _, d := range []string{filepath.Join("UserLibrary", "Samples"), "schwung", ".shm"} {
		os.MkdirAll(filepath.Join(root, d), 0o755) //nolint:errcheck
	}
	c := C.CString(root)
	ok := C.pung_paths_root_app(c) == 1
	C.free(unsafe.Pointer(c))
	os.Setenv("PUNG_USERDATA", root) // (an emulator's engine is a process of its own and is told so)
	if !ok {
		log.Printf("userdata: no paths library here (the instruments that name /data/UserData find nothing)")
	}
}

// moduleTreeFor: the instruments run from a mirror beside the data (moduletree.go): what a player puts in an
// instrument's folder stays when the next build of the app brings a new shipped/
func moduleTreeFor(modules, data string) string {
	return mirrorModuleTree(modules, filepath.Join(data, "mirror", "modules"))
}

func init() {
	beforeMain = takeAppEnv
	releaseURL = "" // (the store updates the app)
	standingFirst = 15 * time.Second
	pageListens = false // (the app's web views reach Pung in the process: inproc.go; every app may knock on a port)
	iosLibrary = appLibrary
	deepRoom = func(string) int64 { return libraryRoom } // (as on an iPad: a tenth of a phone is more than most have free)
	leanRoom = 4 << 30                                   // (tables and recordings that presets lean on fill no phone: the presets come first, peerplaces.go)
}

// appLibrary: <...>/modules/<kind>/<id>/.../<file>.so -> <native library folder>/libPM_<id>_<file>.so, as
// android/embed.py names it and src/iosdl.h opens it; p itself where it is no module's
func appLibrary(p string) string {
	p = filepath.Clean(p)
	_, rest, ok := strings.Cut(p, "/modules/")
	if !ok {
		return p
	}
	rel := strings.Split(rest, "/")
	id := "chain"
	if rel[0] != "chain" {
		if len(rel) < 3 {
			return p
		}
		id = rel[1]
	}
	name := strings.Map(func(c rune) rune {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' {
			return c
		}
		return '_'
	}, id+"_"+strings.TrimSuffix(filepath.Base(p), ".so"))
	return filepath.Join(appEnv("PUNG_FRAMEWORKS"), "libPM_"+name+".so")
}
