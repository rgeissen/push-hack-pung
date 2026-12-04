//go:build !darwin && !windows

package main

import (
	"fmt"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// place_other.go: where Pung's things are on a Push (place_darwin.go: on a Mac).

func defaultDataDir() string     { return "/data/push-hack/data/pung" }
func defaultVST3Dir() string     { return livedevice.VST3Dir }
func defaultPresets() string     { return livedevice.UserPresets }
func listenAddr(port int) string { return fmt.Sprintf(":%d", port) }

// pushFolders: the Push's folders are the Push's own here
func pushFolders(data string) {}

// packPlatform: the module pack this Pung takes (modpack.go)
const packPlatform = "push3-x86_64"

// packAddress: where pung.live serves that pack
const packAddress = "https://pung.live/catalog/catalog.json"

// loopbackOnly: Pung answers the home network on a Push (guard.go)
const loopbackOnly = false

// pushLinks: the links to the Move paths modules name are made here (userdata.go)
const pushLinks = true
