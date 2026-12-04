package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The watcher's loop with real processes: this test program started again
// as the "Pung" it looks after (TestWatchChild is that Pung). On every
// platform, Windows included, where a restart cannot be an exec and a stop
// cannot be a signal (supervisor.go, again_windows.go, stop_windows.go).

// TestWatchChild: not a test of its own; the child the tests below start.
func TestWatchChild(t *testing.T) {
	mode := os.Getenv("PUNG_WATCH_CHILD")
	if mode == "" {
		t.Skip("the child of the watcher's tests")
	}
	out := os.Getenv("PUNG_WATCH_OUT")
	say := func(s string) {
		f, _ := os.OpenFile(out, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		f.WriteString(s + "\n") //nolint:errcheck
		f.Close()
	}
	how := os.Getenv(supervisedEnv)
	switch mode {
	case "die-once": // dies in its first life, ends in order in the next
		say("life " + how)
		if how == "1" {
			os.Exit(3)
		}
		os.Exit(0)
	case "again": // asks to be started again, then ends in order
		say("life " + how)
		if n, _ := os.ReadFile(out); strings.Count(string(n), "life") == 1 {
			os.Exit(againExit)
		}
		os.Exit(0)
	case "dies":
		say("life " + how)
		os.Exit(3)
	case "hangs": // ends only when made to
		say("life " + how + " pid " + strconv.Itoa(os.Getpid()))
		time.Sleep(time.Hour)
	case "watcher": // a watcher, as main runs one, looking after one that hangs
		runtime.LockOSThread()
		watcherInit()
		exe, _ := os.Executable()
		watch(func(how string) *exec.Cmd {
			cmd := exec.Command(exe, "-test.run=^TestWatchChild$")
			cmd.Env = append(os.Environ(), "PUNG_WATCH_CHILD=hangs", supervisedEnv+"="+how)
			cmd.SysProcAttr = childAttr()
			return cmd
		}, nil, nil, func() {})
	case "self-again": // starts itself again without a watcher (a hang's restart, an Apply)
		gen := os.Getenv("PUNG_WATCH_GEN")
		say("generation " + gen + " pid " + strconv.Itoa(os.Getpid()))
		if gen == "1" {
			leadProcessGroup() // (Pung's own job, as Pung has: procs_windows.go)
			os.Setenv("PUNG_WATCH_GEN", "2")
			if err := startAgain(os.Args[0]); err != nil {
				say("startAgain: " + err.Error())
			}
			return
		}
		time.Sleep(2 * time.Second) // (outlives the one that started it)
		say("generation 2 still here")
	}
}

func watchCmd(t *testing.T, mode, out string) func(string) *exec.Cmd {
	return func(how string) *exec.Cmd {
		cmd := exec.Command(os.Args[0], "-test.run=^TestWatchChild$")
		cmd.Env = append(os.Environ(), "PUNG_WATCH_CHILD="+mode, "PUNG_WATCH_OUT="+out, supervisedEnv+"="+how)
		cmd.SysProcAttr = childAttr()
		return cmd
	}
}

func watchLines(path string) []string {
	b, _ := os.ReadFile(path)
	return strings.Fields(strings.ReplaceAll(strings.TrimSpace(string(b)), "\n", "|"))
}

func TestWatcherStartsADeadPungAgain(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	if got := watch(watchCmd(t, "die-once", out), nil, nil, func() {}); got != watchStopped {
		t.Fatalf("ended %v", got)
	}
	b, _ := os.ReadFile(out)
	if string(b) != "life 1\nlife again\n" {
		t.Fatalf("lives: %q", b)
	}
}

// A Pung that asks to be started again (Windows' restart) is started at once,
// as a first start: it did not die.
func TestWatcherStartsAPungThatAsksAgainAsItself(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	if got := watch(watchCmd(t, "again", out), nil, nil, func() {}); got != watchStopped {
		t.Fatalf("ended %v", got)
	}
	b, _ := os.ReadFile(out)
	if string(b) != "life 1\nlife 1\n" {
		t.Fatalf("lives: %q", b)
	}
}

func TestWatcherGivesUpOnAPungThatKeepsDying(t *testing.T) {
	if testing.Short() {
		t.Skip("five lives a second apart")
	}
	out := filepath.Join(t.TempDir(), "out")
	if got := watch(watchCmd(t, "dies", out), nil, nil, func() {}); got != watchGaveUp {
		t.Fatalf("ended %v", got)
	}
	if b, _ := os.ReadFile(out); strings.Count(string(b), "life") != shortLivesMax {
		t.Fatalf("lives: %q", b)
	}
}

// Told to stop, a watcher whose Pung does not end ends it after its time,
// and is not started again.
func TestWatcherToldToStopEndsAPungThatDoesNot(t *testing.T) {
	old := stopWait
	stopWait = 500 * time.Millisecond
	defer func() { stopWait = old }()
	out := filepath.Join(t.TempDir(), "out")
	stop := make(chan struct{})
	go func() {
		for len(watchLines(out)) == 0 {
			time.Sleep(20 * time.Millisecond)
		}
		close(stop)
	}()
	start := time.Now()
	if got := watch(watchCmd(t, "hangs", out), nil, stop, func() {}); got != watchStopped {
		t.Fatalf("ended %v", got)
	}
	if d := time.Since(start); d > 20*time.Second {
		t.Fatalf("took %s", d)
	}
	if b, _ := os.ReadFile(out); strings.Count(string(b), "life") != 1 {
		t.Fatalf("started again after a stop: %q", b)
	}
}

// A watcher that is ended, however, takes its Pung along (Linux: Pdeathsig;
// Windows: the job its child is born in).
func TestAWatcherEndedTakesItsPungAlong(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	w := exec.Command(os.Args[0], "-test.run=^TestWatchChild$")
	w.Env = append(os.Environ(), "PUNG_WATCH_CHILD=watcher", "PUNG_WATCH_OUT="+out)
	if err := w.Start(); err != nil {
		t.Fatal(err)
	}
	pid := 0
	for i := 0; i < 200 && pid == 0; i++ {
		for _, l := range strings.Split(func() string { b, _ := os.ReadFile(out); return string(b) }(), "\n") {
			if f := strings.Fields(l); len(f) == 4 && f[2] == "pid" {
				pid, _ = strconv.Atoi(f[3])
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	if pid == 0 {
		w.Process.Kill() //nolint:errcheck
		t.Fatal("the watcher's Pung never started")
	}
	w.Process.Kill() //nolint:errcheck
	w.Wait()         //nolint:errcheck
	for i := 0; i < 100; i++ {
		if !alive(pid) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	killPID(pid)
	t.Fatalf("the Pung (pid %d) outlived its watcher", pid)
}

// A Pung with no watcher that starts itself again leaves a successor that
// outlives it (on Windows, out of a job that would have ended it).
func TestAPungStartsItselfAgainWithoutAWatcher(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	cmd := exec.Command(os.Args[0], "-test.run=^TestWatchChild$")
	env := []string{}
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, supervisedEnv+"=") {
			env = append(env, e)
		}
	}
	cmd.Env = append(env, "PUNG_WATCH_CHILD=self-again", "PUNG_WATCH_OUT="+out, "PUNG_WATCH_GEN=1")
	if err := cmd.Run(); err != nil {
		t.Fatalf("the first generation: %v", err)
	}
	for i := 0; i < 200; i++ {
		if b, _ := os.ReadFile(out); strings.Contains(string(b), "generation 2 still here") {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	b, _ := os.ReadFile(out)
	t.Fatalf("no successor that lived on: %q", b)
}
