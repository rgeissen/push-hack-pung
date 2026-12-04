//go:build !darwin && !windows

package main

import "errors"

// agentMain: a Mac's way of keeping Pung running (agent_darwin.go). On a Push
// the service and Pung's own watcher do it (supervisor.go).
func agentMain(what, exe string, args []string) error {
	return errors.New("-agent is for a Mac or a PC: on a Push Pung is a service (/etc/init.d/push-hack-pung)")
}

func startsCalm(data string) {}

func keepLogSmall() {}
