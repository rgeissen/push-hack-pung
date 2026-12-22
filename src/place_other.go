//go:build !darwin && !windows && !move && !desktop && !apk

package main

import (
	"fmt"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// place_other.go: where Pung's things are on a Push (place_darwin.go: on a Mac, place_move.go: on a Move).

func defaultDataDir() string     { return "/data/push-hack/data/pung" }
func defaultVST3Dir() string     { return livedevice.VST3Dir }
func defaultPresets() string     { return livedevice.UserPresets }
func listenAddr(port int) string { return fmt.Sprintf(":%d", port) }

// pushFolders: the Push's folders are the Push's own here
func pushFolders(data string) {}

// soundsBase: the folder whose presets/ is the sound store: Pung's own
const presetsInData = false // (an iPad's only: place_ios.go)

func soundsBase(exeDir string) string { return exeDir }

// packPlatform: the module pack this Pung takes (modpack.go)
const packPlatform = "push3-x86_64"

// packAddress: where pung.live serves that pack
const packAddress = "https://pung.live/catalog/catalog.json"

// loopbackOnly: Pung answers the home network on a Push (guard.go)
const loopbackOnly = false

// pushLinks: the links to the Move paths modules name are made here (userdata.go)
const pushLinks = true

// serviceLog: where the service writes a Push's log (/etc/init.d/push-hack-pung appends to it), trimmed by Pung
// (agentlog.go)
const serviceLog = "/data/push-hack/logs/pung.log"

// moduleTreeFor: the instruments run from where they are installed (an iPad's are a mirror: place_ios.go)
func moduleTreeFor(modules, data string) string { return modules }
