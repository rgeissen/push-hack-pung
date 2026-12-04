//go:build windows

package main

import "errors"

// agentMain: keeping Pung running on Windows is not built yet. Its design
// (docs/PUNG-WINDOWS.md): a start entry of the player's own (no
// administrator: a logon task needs one) and Pung's own watcher, as on a Push
// (supervisor.go), with the watcher's job taking its child along.
func agentMain(what, exe string, args []string) error {
	return errors.New("-agent: not on Windows yet; start Pung by hand")
}

func keepLogSmall() {}

func startsCalm(data string) {}
