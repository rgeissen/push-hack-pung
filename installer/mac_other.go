//go:build !darwin && !windows && !linux

package main

// mac_other.go: a computer Pung does not run on: the installer puts Pung on a Push only.

const onComputer = false

const computerName = ""

func inspectMac() macInfo { return macInfo{Why: "This computer is not a Mac."} }

func installMac(rel release, done, total func(int64), say func(string)) error {
	return errNotMac
}

func removeMac(everything bool) error { return errNotMac }

func macWantsRack(say func(string)) {}
