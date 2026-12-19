//go:build desktop

package main

// deployment_desktop.go: this Pung runs on a Linux computer (docs/PUNG-LINUX.md), built with `-tags desktop`.
// A Push is a Linux machine too, so the build says which, never the system at start: a Push that took itself
// for a computer, or the other way round, would answer the wrong network and write into the wrong folders.
const onDesktop = true

func init() { here = kindLinux }
