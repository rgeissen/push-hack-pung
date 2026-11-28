//go:build !linux

package main

import "syscall"

// A Pung on a computer is started by a person or by the host's own means;
// nothing here ties a child to its watcher, so there is none.
const supervisorHere = false

func childAttr() *syscall.SysProcAttr { return nil }
