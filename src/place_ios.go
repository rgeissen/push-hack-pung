//go:build ios

package main

// place_ios.go: where Pung's things are on an iPad (docs/PUNG-IOS.md). Pung runs inside the app and inside the Pung
// Rack's AUv3 extension, never on its own; both share the App Group's container, whose path the Swift side hands over
// as PUNG_DATA before Pung starts (an iOS process has no home folder of its own to look in).
//
//	<App Group>/Pung/            Pung's data: states, sounds, presets, stacks, samples
//	<app bundle>/Frameworks/     the instruments, built into the app (App Review 2.5.2: nothing native is downloaded)

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

func soundsBase(exeDir string) string { return exeDir }

// the instruments are the app's own: no catalog is fetched to install from (packAddress empty)
const packPlatform = "ios-arm64"
const packAddress = ""

// the Push's folders a module names are answered from the data folder; on an iPad, for now, nothing is linked there
func pushFolders(data string) {}

func liveLibrary() (home, user string) { return "", "" }

const pushLinks = false

const serviceLog = ""

// the framework that stands for a module's library in the app (ios/embed-instruments.sh names it, src/iosdl.h opens it):
// <app>/modules/<kind>/<id>/.../<file>.so -> <app>/Frameworks/PM_<id>_<file>.framework/PM_<id>_<file>
func init() {
	releaseURL = ""     // (the App Store updates Pung on an iPad, and says so itself)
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
		return filepath.Join(p[:i], "Frameworks", n+".framework", n)
	}
}
