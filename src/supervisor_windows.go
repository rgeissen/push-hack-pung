//go:build windows

package main

import "syscall"

// On Windows Pung looks after itself as on a Push (supervisor.go): nothing in
// Windows starts a program again when it ends (a logon task that would needs
// an administrator). The watcher joins a job that kills what is in it when
// its last handle closes, and its child is born in it: so a watcher that is
// ended, however, takes Pung along (Linux: Pdeathsig). Pung then opens a job
// of its own inside it for what its modules start (procs_windows.go).
const supervisorHere = true

func childAttr() *syscall.SysProcAttr { return groupAttr() }

func watcherInit() { joinOwnJob() }
