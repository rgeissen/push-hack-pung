//go:build move

package main

import "fmt"

// place_move.go: where Pung's things are on an Ableton Move, beside Schwung
// (site/docs/PUNG-MOVE.md while the pilot is private). Built with
// `-tags move`, cgo off: a Pung that synchronizes and plays nothing
// (engine_nocgo.go). Everything is on the Move's data partition, which an
// Ableton update and Schwung's installer both leave to the player:
//
//	/data/UserData/schwung/modules/tools/pung/   Pung itself, as a Schwung tool is laid out
//	/data/UserData/pung/                         Pung's data (its identity, the peers' files, the log)
//	/data/UserData/schwung/modules/              Schwung's modules, read as they are (-modules)
//	/data/UserData/schwung/presets/              Schwung's own presets: Pung's sound store, file for file

const moveSchwungHome = "/data/UserData/schwung"

func defaultDataDir() string { return "/data/UserData/pung" }

// defaultVST3Dir, defaultPresets: no host plays a Pung device on a Move
func defaultVST3Dir() string { return "" }
func defaultPresets() string { return "" }

// listenAddr: the home network, as a Push: pung.live's page registers the
// Move from a browser there, and the press that lets an account in is made
// on the Move itself (peerclaim.go)
func listenAddr(port int) string { return fmt.Sprintf(":%d", port) }

// pushFolders: the Move's folders are the Move's own
func pushFolders(data string) {}

// soundsBase: the folder whose presets/ is the sound store: Schwung's, not
// the folder Pung's program is in
func soundsBase(exeDir string) string { return moveSchwungHome }

// packPlatform: the module pack this Pung takes (modpack.go). None exists
// for a Move: the directory asks it for no package and it asks for none.
// Modules on a Move are Schwung's to install (the owner, 2026-12-02: module
// distribution excluded for now; the name leaves the room).
const packPlatform = "move-aarch64"

// packAddress: none served; the catalog stays empty here
const packAddress = ""

// loopbackOnly: the home network (above)
const loopbackOnly = false

// pushLinks: none on a Move: /data/UserData/schwung is Schwung's own, and the
// player's library is the Move's (main.go)
const pushLinks = false
