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

// supervise runs Pung as a child and looks after it. It returns false when
// this process is to be Pung itself: it is the child, or watching is not
// possible or not wanted here (PUNG_NO_SUPERVISOR=1).
func supervise(exe string) bool {
	if !supervisorHere || os.Getenv(supervisedEnv) != "" || os.Getenv("PUNG_NO_SUPERVISOR") == "1" {
		return false
	}
	runtime.LockOSThread() // the child is tied to the thread that made it (supervisor_linux.go)
	sig := make(chan os.Signal, 4)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
	how, lives := "1", []time.Duration{}
	for {
		cmd := exec.Command(exe, os.Args[1:]...)
		cmd.Env = append(os.Environ(), supervisedEnv+"="+how)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		cmd.SysProcAttr = childAttr()
		born := time.Now()
		if err := cmd.Start(); err != nil {
			if how == "1" {
				log.Printf("supervisor: %v: Pung runs without one", err)
				return false
			}
			log.Fatalf("supervisor: starting Pung again: %v", err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		var err error
		told := false
	wait:
		for {
			select {
			case s := <-sig:
				told = true
				cmd.Process.Signal(s) //nolint:errcheck // gone already: Wait says so
			case err = <-done:
				break wait
			}
		}
		if told || err == nil {
			return true // stopped as asked (or it ended of its own accord, in order)
		}
		lives = append(lives, time.Since(born))
		if giveUp(lives) {
			log.Printf("supervisor: Pung ended again (%v) after %s, %d times in a row within %s of starting: not started again",
				err, time.Since(born).Round(time.Second), shortLivesMax, shortLife)
			os.Exit(1)
		}
		log.Printf("supervisor: Pung ended (%v) after %s: starting it again; the devices' states are kept", err, time.Since(born).Round(time.Second))
		how = "again"
		time.Sleep(restartPause)
	}
}
