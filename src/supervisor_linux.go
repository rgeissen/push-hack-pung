package main

import "syscall"

const supervisorHere = true

// childAttr: the child is killed when the watcher goes, however it goes
// (the service's stop sends the watcher a kill after five seconds)
func childAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL} }

func watcherInit() {}
