package main

// supervisor.go: a Pung that ends without meaning to is started again.
//
// A module runs inside Pung, and a fault in one of its own threads ends Pung
// with nothing said (removing a Multisampler did, in every Pung up to 0.6.1:
// CLAUDE.md). The service that starts Pung does not look after it, so until
// now a Pung that died stayed dead: every Pung device in the Set silent
// until the Push was started again.
//
// So the process the service starts only watches: it starts Pung proper as
// its child and, when that ends by anything but being told to, starts it
// again. Live's devices ask for Pung every second and are given the states
// Pung filed while it ran (keptstate.go): a few seconds of silence. A stop
// from the service reaches the watcher, which hands it on and ends with the
// child; a watcher that is killed takes its child with it (the kernel sends
// the child a kill: supervisor_linux.go).
//
// A Pung that keeps dying is not started for ever: five lives in a row of
// under half a minute, and the watcher gives up, as dead as before.

import (
	"log"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"
	"time"
)

const (
	// supervisedEnv: set for the child. "1": a first start; "again": started
	// after it ended unexpectedly (the surface may still be held: main.go)
	supervisedEnv = "PUNG_SUPERVISED"
	shortLife     = 30 * time.Second
	shortLivesMax = 5
	restartPause  = time.Second
)

// supervised: this process is the child of a watcher (0: it is not)
func supervisedBy() int {
	if os.Getenv(supervisedEnv) == "" {
		return 0
	}
	return os.Getppid()
}

// giveUp: lives is how long each of the last lives was, the newest last
func giveUp(lives []time.Duration) bool {
	if len(lives) < shortLivesMax {
		return false
	}
	for _, l := range lives[len(lives)-shortLivesMax:] {
		if l >= shortLife {
			return false
		}
	}
	return true
}

// againExit: the code a supervised Pung ends with to be started again at
// once, as itself and not after a death (a hang's restart or an Apply, where
// a process cannot replace itself: Windows, again_windows.go)
const againExit = 75

// stopWait: how long a watcher told to stop gives its child to end in order (a var: tests)
var stopWait = 10 * time.Second

// supervise runs Pung as a child and looks after it. It returns false when
// this process is to be Pung itself: it is the child, or watching is not
// possible or not wanted here (PUNG_NO_SUPERVISOR=1). data names this Pung
// (its stop request on Windows: stop_windows.go).
func supervise(exe, data string) bool {
	if !supervisorHere || os.Getenv(supervisedEnv) != "" || os.Getenv("PUNG_NO_SUPERVISOR") == "1" {
		return false
	}
	runtime.LockOSThread() // the child is tied to the thread that made it (supervisor_linux.go)
	watcherInit()          // (Windows: the job that takes the child along: supervisor_windows.go)
	sig := make(chan os.Signal, 4)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
	newCmd := func(how string) *exec.Cmd {
		cmd := exec.Command(exe, os.Args[1:]...)
		cmd.Env = append(os.Environ(), supervisedEnv+"="+how)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		cmd.SysProcAttr = childAttr()
		return cmd
	}
	switch watch(newCmd, sig, stopRequests(data, true), func() { askStop(data) }) {
	case watchCannotStart:
		return false
	case watchGaveUp:
		os.Exit(1)
	}
	return true
}

type watchEnd int

const (
	watchStopped     watchEnd = iota // stopped as asked, or Pung ended in order
	watchCannotStart                 // the first start failed: Pung runs without a watcher
	watchGaveUp                      // short lives in a row
)

// watch: the watcher's loop. sig: a stop from the system, handed on to the
// child (where a process cannot be signalled, ask is how it is told: the
// stop request Pung itself listens to); stop: a stop request the child
// hears as well.
func watch(newCmd func(how string) *exec.Cmd, sig <-chan os.Signal, stop <-chan struct{}, ask func()) watchEnd {
	how, lives := "1", []time.Duration{}
	for {
		cmd := newCmd(how)
		born := time.Now()
		if err := cmd.Start(); err != nil {
			if how == "1" && len(lives) == 0 {
				log.Printf("supervisor: %v: Pung runs without one", err)
				return watchCannotStart
			}
			log.Printf("supervisor: starting Pung again: %v", err)
			return watchGaveUp
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		var err error
		told := false
		var deadline <-chan time.Time
	wait:
		for {
			select {
			case s := <-sig:
				told = true
				if cmd.Process.Signal(s) != nil {
					ask()
				}
				deadline = time.After(stopWait)
			case <-stop:
				told = true
				stop = nil // (the child hears the same request)
				deadline = time.After(stopWait)
			case <-deadline:
				log.Printf("supervisor: Pung did not end within %s of being told: ended", stopWait)
				cmd.Process.Kill() //nolint:errcheck
				deadline = nil
			case err = <-done:
				break wait
			}
		}
		if told || err == nil {
			return watchStopped // stopped as asked (or it ended of its own accord, in order)
		}
		if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == againExit {
			log.Printf("supervisor: Pung asked to be started again")
			how = "1"
			continue
		}
		lives = append(lives, time.Since(born))
		if giveUp(lives) {
			log.Printf("supervisor: Pung ended again (%v) after %s, %d times in a row within %s of starting: not started again",
				err, time.Since(born).Round(time.Second), shortLivesMax, shortLife)
			return watchGaveUp
		}
		log.Printf("supervisor: Pung ended (%v) after %s: starting it again; the devices' states are kept", err, time.Since(born).Round(time.Second))
		how = "again"
		time.Sleep(restartPause)
	}
}
