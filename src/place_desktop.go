//go:build desktop

package main

// place_desktop.go: where Pung's things are on a Linux computer (docs/PUNG-LINUX.md, point 2), all in the player's
// own folders, as the XDG directories name them: nothing here needs root.
//
//	~/.local/share/Pung/            Pung's data (states, sounds, installed modules, the socket)
//	~/.local/share/Pung/app/        Pung itself, as its package carries it (the installer's)
//	~/.local/share/Pung/UserData/   what stands for the Push's /data/UserData (below)
//	~/.local/state/Pung/pung.log    the log, under the user service (agent_desktop.go)
//	~/.vst3/Pung.vst3               the plugin a Linux VST3 host loads
//	~/Music/Pung/                   the player's samples, where a Push has Live's User Library

/*
#cgo LDFLAGS: -ldl
#define _GNU_SOURCE
#include <dlfcn.h>
#include <stdlib.h>
// (the library preloaded into this process: none when Pung runs without it)
static int pung_paths_tell(const char *root) {
	void (*f)(const char *) = (void (*)(const char *))dlsym(RTLD_DEFAULT, "pung_paths_set_root");
	if (!f) return 0;
	f(root);
	return 1;
}
*/
import "C"

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

func homeDir() string {
	h, err := os.UserHomeDir()
	if err != nil || h == "" {
		h = os.Getenv("HOME")
	}
	return h
}

// xdgDir: an XDG base directory: its variable where it names an absolute path, else its default under home
func xdgDir(env string, def ...string) string {
	if v := os.Getenv(env); filepath.IsAbs(v) {
		return v
	}
	return filepath.Join(append([]string{homeDir()}, def...)...)
}

func defaultDataDir() string {
	return filepath.Join(xdgDir("XDG_DATA_HOME", ".local", "share"), "Pung")
}
func defaultVST3Dir() string { return filepath.Join(homeDir(), ".vst3") }

// defaultPresets: none (no Live here to give racks to)
func defaultPresets() string { return "" }

// listenAddr: this computer alone, as on a Mac and a PC: a computer is carried into networks that are not its
// owner's, and Pung answers whoever reaches it
func listenAddr(port int) string { return fmt.Sprintf("127.0.0.1:%d", port) }

const loopbackOnly = true

// soundsBase: the folder whose presets/ is the sound store: Pung's own
const presetsInData = false // (an iPad's only: place_ios.go)

func soundsBase(exeDir string) string { return exeDir }

// packPlatform: the instrument catalog this Pung takes (modpack.go): a module is a compiled library for this
// processor. On an x86-64 computer a Push's package loads as it is (glibc 2.35 and later), but the catalog keeps
// its own name, so that "a package is asked only of its own platform" keeps meaning what it says.
var packPlatform = "linux-" + map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]

var packAddress = "https://pung.live/catalog/" + packPlatform + "/catalog.json"

// pushFolders: the Push's folders, on a Linux computer. Modules name /data/UserData in their code (userdata.go);
// making that folder needs root. Pung's Go side uses the folders themselves (movepaths_desktop.go), and a module's
// C code is answered by a small library linked into Pung (linux/paths): a path that starts with /data/UserData is
// looked for under Pung's own folder instead, for every module the process loads. The names stay Move's in what a
// module saves, so a Set crosses.
func pushFolders(data string) {
	root := filepath.Join(data, "UserData")
	if err := os.MkdirAll(root, 0o755); err != nil {
		log.Printf("userdata: %v (modules will not find the folders they name)", err)
		return
	}
	music := xdgUserDir("MUSIC", "Music")
	abletonDir, userLibraryAt = filepath.Join(music, "Ableton"), filepath.Join(music, "Pung")
	os.MkdirAll(userLibraryAt, 0o755) //nolint:errcheck
	exe, _ := os.Executable()
	moveSchwungDir = filepath.Dir(exe)
	moveUserLibrary = userLibraryAt
	userDataDir, shmDir = root, "/dev/shm"         // (Linux's own: every user may write there)
	os.Setenv("PUNG_USERDATA", root)               // /data/UserData
	os.Setenv("PUNG_SCHWUNG", moveSchwungDir)      // /data/UserData/schwung
	os.Setenv("PUNG_USERLIBRARY", moveUserLibrary) // /data/UserData/UserLibrary
	os.Setenv("PUNG_SHM", shmDir)                  // /dev/shm
	pathsAnswer(root, moveSchwungDir, moveUserLibrary, shmDir)
}

// xdgUserDir: one of the player's folders as xdg-user-dirs names it (~/.config/user-dirs.dirs: XDG_MUSIC_DIR=
// "$HOME/Musik" on a German desktop), else its English default under home
func xdgUserDir(which, def string) string {
	raw, err := os.ReadFile(filepath.Join(xdgDir("XDG_CONFIG_HOME", ".config"), "user-dirs.dirs"))
	if err == nil {
		if v, ok := userDirsValue(string(raw), "XDG_"+which+"_DIR", homeDir()); ok {
			return v
		}
	}
	return filepath.Join(homeDir(), def)
}

// pushLinks: none here: making /data/UserData's links needs root (pushFolders says how they are answered)
const pushLinks = false

// serviceLog: none: the user service names the log as PUNG_LOG (agent_desktop.go)
const serviceLog = ""

// pathsLib: the library that answers Move's paths for a module's C code (linux/paths), beside Pung's program
const pathsLib = "libpungpaths.so"

// Pung starts itself again, once, with the library preloaded: every module it loads and every process it starts is
// answered from then on. (Not linked into Pung itself: a program that exports its C symbols to the modules it loads
// makes a module's own function of the same name Pung's.) Without the library beside it Pung runs on, and says so
// when it lays out the folders.
func init() {
	if os.Getenv("PUNG_PATHS") != "" {
		return // (started so already, or told not to: PUNG_PATHS=off)
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	lib := filepath.Join(filepath.Dir(exe), pathsLib)
	if _, err := os.Stat(lib); err != nil {
		return
	}
	env := append([]string{}, os.Environ()...)
	pre := lib
	for i, kv := range env {
		if v, ok := strings.CutPrefix(kv, "LD_PRELOAD="); ok {
			if v != "" {
				pre = lib + ":" + v
			}
			env = append(env[:i], env[i+1:]...)
			break
		}
	}
	env = append(env, "LD_PRELOAD="+pre, "PUNG_PATHS="+lib)
	err = syscall.Exec(exe, os.Args, env)
	log.Printf("userdata: %v (Pung runs without %s: modules will not find the folders they name)", err, pathsLib)
}

// pathsAnswer: the library is told where /data/UserData is, and in that folder Move's two links stand for the
// folders Pung keeps elsewhere, as a Push's do (userdata.go)
func pathsAnswer(root, schwung, library, shm string) {
	for name, to := range map[string]string{"schwung": schwung, "UserLibrary": library} {
		at := filepath.Join(root, name)
		if t, err := os.Readlink(at); err == nil {
			if t == to {
				continue
			}
			os.Remove(at) //nolint:errcheck
		} else if _, err := os.Lstat(at); err == nil {
			log.Printf("userdata: %s is a folder of its own, not a link to %s: left as it is", at, to)
			continue
		}
		if err := os.Symlink(to, at); err != nil {
			log.Printf("userdata: %v", err)
		}
	}
	c := C.CString(root)
	defer C.free(unsafe.Pointer(c))
	if C.pung_paths_tell(c) == 0 {
		log.Printf("userdata: %s is not loaded (modules will not find the folders they name)", pathsLib)
	}
}

// moduleTreeFor: the instruments run from where they are installed (an iPad's are a mirror: place_ios.go)
func moduleTreeFor(modules, data string) string { return modules }
