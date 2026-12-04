//go:build !linux && !windows

package main

import "syscall"

// A Pung on a Mac is kept running by macOS's launch agent (agent_darwin.go);
// nothing here ties a child to its watcher, so there is none.
const supervisorHere = false

func childAttr() *syscall.SysProcAttr { return nil }

func watcherInit() {}
