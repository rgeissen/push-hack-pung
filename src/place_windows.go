//go:build windows

package main

// place_windows.go: where Pung's things are on a Windows PC
// (docs/PUNG-WINDOWS.md), all in the player's own folders: nothing here needs
// an administrator.
//
//	%LOCALAPPDATA%\Pung\                          Pung's data (states, sounds, installed modules, the socket)
//	%LOCALAPPDATA%\Pung\UserData\                 what stands for the Push's /data/UserData (below)
//	%LOCALAPPDATA%\Programs\Common\VST3\Pung.vst3 the plugin a host loads (VST3's own place for one user)

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

func homeDir() string {
	h, err := os.UserHomeDir()
	if err != nil || h == "" {
		h = os.Getenv("USERPROFILE")
	}
	return h
}

// localAppData: %LOCALAPPDATA%, the player's own programs and data on this machine (not roaming)
func localAppData() string {
	if d, err := os.UserCacheDir(); err == nil && d != "" { // (Go: %LocalAppData% on Windows)
		return d
	}
	return filepath.Join(homeDir(), "AppData", "Local")
}

func defaultDataDir() string { return filepath.Join(localAppData(), "Pung") }
func defaultVST3Dir() string { return filepath.Join(localAppData(), "Programs", "Common", "VST3") }

// defaultPresets: none. On a Push Pung writes a rack a module into Live's
// library, which is how Push's own browser finds them; Live on a computer
// lists a plugin's devices itself.
func defaultPresets() string { return "" }

// listenAddr: this PC alone. A computer is carried into networks that are
// not its owner's, and Pung answers whoever reaches it.
func listenAddr(port int) string { return fmt.Sprintf("127.0.0.1:%d", port) }

const loopbackOnly = true

// packPlatform: the module pack this Pung takes (modpack.go): a module is a
// compiled library, and a Push's or a Mac's does not load here.
const packPlatform = "windows-x86_64"

const packAddress = "https://pung.live/catalog/windows-x86_64/catalog.json"

// pushFolders: the Push's folders, on Windows. Modules name /data/UserData in
// their code (userdata.go). On a Mac a library linked into Pung answers those
// paths for every call in the process, Go's included (macOS's Go calls libc).
// Windows has neither: Go calls Windows directly, and a path that begins with
// a slash means the root of the current drive, so /data/UserData would be
// C:\data\UserData, a folder any user may make there, shared by every user.
// So nothing of Pung's names those paths here: Pung's own places are set to
// the folders they stand for (below), and a module, built with Pung's layer
// for Windows (windows/compat), turns the Move paths it names into the same
// folders, told by the variables set here (inherited by what it starts).
// The names stay Move's in what a module saves, so a Set crosses.
func pushFolders(data string) {
	root := filepath.Join(data, "UserData")
	if err := os.MkdirAll(filepath.Join(root, ".shm"), 0o755); err != nil { // (.shm: what stands for /dev/shm)
		log.Printf("userdata: %v (modules will not find the folders they name)", err)
		return
	}

	abletonDir, userLibraryAt = liveLibrary()
	// /data/UserData/schwung is Pung's own folder (the program's: modules and
	// their files beside it), and /data/UserData/UserLibrary the player's User
	// Library: on a Push both are links Pung makes (ensureMovePungLink,
	// ensureMoveUserLibrary), which on Windows would need an administrator.
	// Pung uses the folders themselves, and tells modules where they are.
	exe, _ := os.Executable()
	moveSchwungDir = filepath.Dir(exe)
	moveUserLibrary = liveUserLibrary()
	userDataDir, shmDir = root, filepath.Join(root, ".shm") // (the same table for Pung's own side: movepaths_windows.go)
	os.Setenv("PUNG_USERDATA", root)                        // /data/UserData
	os.Setenv("PUNG_SCHWUNG", moveSchwungDir)               // /data/UserData/schwung
	os.Setenv("PUNG_USERLIBRARY", moveUserLibrary)          // /data/UserData/UserLibrary
	os.Setenv("PUNG_SHM", shmDir)                           // /dev/shm
}

// pushLinks: none on Windows (pushFolders says why).
const pushLinks = false

// liveLibrary: where Live keeps its libraries on this PC (Documents\Ableton:
// the packs, where Windows has the player's Documents, which may be moved,
// OneDrive's for one), and the player's User Library, which Live's settings
// (%APPDATA%\Ableton\Live <version>\Preferences) may name anywhere
// (livelibrary.go)
func liveLibrary() (home, user string) {
	docs := knownFolder(&folderDocuments)
	if docs == "" {
		docs = filepath.Join(homeDir(), "Documents")
	}
	roaming, err := os.UserConfigDir() // (Go: %AppData% on Windows)
	if err != nil {
		roaming = filepath.Join(homeDir(), "AppData", "Roaming")
	}
	return filepath.Join(docs, "Ableton"), userLibraryNamed(filepath.Join(roaming, "Ableton", "Live *", "Preferences", "Library.cfg"))
}

// FOLDERID_Documents {FDD39AD0-238F-46AF-ADB4-6C85480369C7}
var folderDocuments = syscall.GUID{Data1: 0xFDD39AD0, Data2: 0x238F, Data3: 0x46AF, Data4: [8]byte{0xAD, 0xB4, 0x6C, 0x85, 0x48, 0x03, 0x69, 0xC7}}

var (
	pSHGetKnownFolderPath = syscall.NewLazyDLL("shell32.dll").NewProc("SHGetKnownFolderPath")
	pCoTaskMemFree        = syscall.NewLazyDLL("ole32.dll").NewProc("CoTaskMemFree")
)

// knownFolder: where Windows has one of the player's folders now ("": not answered)
func knownFolder(id *syscall.GUID) string {
	var p *uint16
	if r, _, _ := pSHGetKnownFolderPath.Call(uintptr(unsafe.Pointer(id)), 0, 0, uintptr(unsafe.Pointer(&p))); r != 0 {
		return ""
	}
	defer pCoTaskMemFree.Call(uintptr(unsafe.Pointer(p)))
	n := 0
	for q := unsafe.Pointer(p); *(*uint16)(q) != 0; q = unsafe.Add(q, 2) {
		n++
	}
	return syscall.UTF16ToString(unsafe.Slice(p, n))
}

// soundsBase: the folder whose presets/ is the sound store: Pung's own (main.go; a Move's is Schwung's)
const presetsInData = false // (an iPad's only: place_ios.go)

func soundsBase(exeDir string) string { return exeDir }

// serviceLog: none here: the launch agent (a Mac) and the start at sign-in (a PC) name the log as PUNG_LOG
const serviceLog = ""

// moduleTreeFor: the instruments run from where they are installed (an iPad's are a mirror: place_ios.go)
func moduleTreeFor(modules, data string) string { return modules }
