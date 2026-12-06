package main

// The step "Restart Live now" ends (a player on Discord, Tom, 2026-12-06: it
// stayed on "Live is restarting" for good). liveBack follows Pung's own word on
// the restart and then Live's Remote Script; here both are stand-ins on this
// machine, and the script runs as it runs on the Push.

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func localRun(script string) (string, error) {
	out, err := exec.Command("sh", "-c", script).CombinedOutput()
	return string(out), err
}

func TestTheLiveRestartStepEnds(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3 here")
	}
	var state atomic.Value
	state.Store("restarting-live")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"apply":{"state":%q,"error":"Live did not quit"}}`, state.Load().(string))
	}))
	defer srv.Close()
	port := srv.Listener.Addr().(*net.TCPAddr).Port

	// Live back: Pung says done, and the Remote Script answers
	ln, err := net.Listen("tcp", "127.0.0.1:7704")
	if err != nil {
		t.Skip("port 7704 is taken here")
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	go func() { time.Sleep(4 * time.Second); state.Store("done") }()
	if err := liveBack(localRun, port, 30*time.Second); err != nil {
		t.Fatalf("Live came back and the step did not end: %v", err)
	}
	ln.Close()

	// Pung's restart failed: said in Live's words
	state.Store("failed")
	if err := liveBack(localRun, port, 30*time.Second); err == nil || !strings.Contains(err.Error(), "Live did not quit") {
		t.Fatalf("a failed restart: %v", err)
	}
	// nothing comes back: the step ends all the same, saying so
	state.Store("restarting-live")
	if err := liveBack(localRun, port, 5*time.Second); err == nil || !strings.Contains(err.Error(), "did not answer again") {
		t.Fatalf("no answer: %v", err)
	}
}
