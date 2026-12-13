//go:build unix

package main

import (
	"log"
	"os"
	"syscall"
)

// leadProcessGroup: Pung's children (and theirs) are one group with it.
func leadProcessGroup() {
	if syscall.Getpgrp() == os.Getpid() {
		return // (it leads its group already: the leader of a session, as a service of Schwung's on a Move is)
	}
	if err := syscall.Setpgid(0, 0); err != nil {
		log.Printf("procs: own process group: %v", err)
	}
}

// ownChildren: a probe's or a scout's children: its parent made it lead a
// group of its own (groupAttr), and ends the group with killTree.
func ownChildren() {}

// groupAttr: a child that leads a group of its own, so killTree ends what it started as well.
func groupAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }

// killTree ends a child started with groupAttr and whatever it started.
func killTree(p *os.Process) { syscall.Kill(-p.Pid, syscall.SIGKILL) } //nolint:errcheck

func killPID(pid int) { syscall.Kill(pid, syscall.SIGKILL) } //nolint:errcheck

func winListProcs() []procInfo { return nil }
