//go:build move

package main

// onMove: this Pung runs on an Ableton Move beside Schwung (place_move.go):
// it synchronizes and plays nothing, and main returns to the sync alone
// before anything of Live, the plugin or the Push's surface is made.
const onMove = true

// schwungHomeDir: Schwung's folder (schwungslots.go)
const schwungHomeDir = moveSchwungHome

// moveServicesLogs: where Schwung Manager keeps its services' logs (Pung Sync's among them: report.go)
const moveServicesLogs = moveSchwungHome + "/services"

func init() { here = kindMove }
