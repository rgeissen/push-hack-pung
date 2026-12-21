//go:build move

package main

import (
	"fmt"
	"os"
	"strings"
	"syscall"
)

// place_move.go: where Pung's things are on an Ableton Move, beside Schwung
// (docs/PUNG-MOVE.md). Built with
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
const presetsInData = false // (an iPad's only: place_ios.go)

func soundsBase(exeDir string) string { return moveSchwungHome }

// packPlatform: the instrument catalog this Pung takes (modpack.go). On a Move the instruments are Schwung's to
// install, and stay so: Pung Sync lists what Schwung has. A Move's own catalog holds only what Pung itself offers
// there, an instrument of Pung's own built for the Move (Vivace, from 2026-12-14; the owner: "we should offer it
// through the marketplace"): its row on the Move's Instruments page has Install, and Pung Sync puts it among
// Schwung's instruments as Schwung's own install does (movemodules.go).
const packPlatform = "move-aarch64"

// packAddress: the Move's catalog on pung.live, signed as every catalog (a Move carries none with it)
const packAddress = "https://pung.live/catalog/move-aarch64/catalog.json"

// loopbackOnly: the home network (above)
const loopbackOnly = false

// pushLinks: none on a Move: /data/UserData/schwung is Schwung's own, and the
// player's library is the Move's (main.go)
const pushLinks = false

// on a Move an instrument's library from the player's other Pungs keeps a fifth of the disk free, and never less than
// 10 GB: the disk is the Move's own Sets, samples and recordings too (a Mac's 30 GB library left it 1 GB: the review of
// 2026-12-09, S6)
func init() {
	deepRoom = func(dir string) int64 {
		var st syscall.Statfs_t
		if syscall.Statfs(dir, &st) != nil {
			return 10 << 30
		}
		return max(int64(st.Blocks)*int64(st.Bsize)/5, 10<<30)
	}
}

// the Move's hardware, which Schwung Manager's file browser does not reach (its root is /data/UserData): the identity's
// key is sealed with it (peers.go, identitySecret). The eMMC's and the processor's serial numbers outlive any
// firmware update; a Move that has neither keeps its key as it is.
func init() {
	identitySecret = func() []byte {
		var b []byte
		for _, f := range []string{"/sys/block/mmcblk0/device/cid", "/proc/cpuinfo"} {
			raw, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			if strings.HasSuffix(f, "cpuinfo") {
				for _, l := range strings.Split(string(raw), "\n") {
					if strings.HasPrefix(strings.TrimSpace(l), "Serial") {
						b = append(b, []byte(strings.TrimSpace(l))...)
					}
				}
				continue
			}
			b = append(b, []byte(strings.TrimSpace(string(raw)))...)
		}
		if len(b) < 16 {
			return nil
		}
		return b
	}
}

// every Move calls itself "move" (its host name), so two Moves were one name in the roster, the place switcher and on
// pung.live (the review of 2026-12-09, I11): a Move is "Move" and the last four digits of its network hardware's
// address, which stay with the Move ("Move F5DE")
func init() {
	plain := machineName
	machineName = func() string {
		n := plain()
		if !strings.EqualFold(n, "move") && n != "" && n != here.Name {
			return n // (a Move its player gave a name of its own)
		}
		for _, f := range []string{"/sys/class/net/wlan0/address", "/sys/class/net/eth0/address", "/sys/block/mmcblk0/device/serial"} {
			raw, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			hex := strings.ToUpper(strings.NewReplacer(":", "", "0x", "", "\n", "").Replace(strings.TrimSpace(string(raw))))
			if len(hex) >= 4 {
				return "Move " + hex[len(hex)-4:]
			}
		}
		return "Move"
	}
}

// serviceLog: the log Pung keeps small itself (agentlog.go). As a service of Schwung's (Schwung 1.10 on: service.sh)
// Pung writes to stdout and Schwung Manager keeps the log (/data/UserData/schwung/services/pung.log, cut at 1 MB):
// nothing for Pung to trim. A Pung started the way of before (the boot entry, a hand) appends to its own.
var serviceLog = func() string {
	if os.Getenv("SCHWUNG_MODULE_ID") != "" {
		return ""
	}
	return "/data/UserData/pung/pung.log"
}()

// moduleTreeFor: the instruments run from where they are installed (an iPad's are a mirror: place_ios.go)
func moduleTreeFor(modules, data string) string { return modules }
