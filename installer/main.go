// The Pung Installer: puts Pung on an Ableton Push 3 Standalone from a
// computer (macOS, Windows, Linux), with Push Hack under it where the Push has
// none yet. One program; its window is a page it serves to this computer
// alone (127.0.0.1, a random port and key) and opens in the browser.
//
//	pung-installer [-addr push.local] [-no-browser]
package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/ssh"
)

var version = "0.1.0" // set at build (-ldflags -X main.version=)

//go:embed ui
var uiFS embed.FS

// ---- the installer's state, as the page shows it ------------------------------------------

type step struct {
	Text  string `json:"text"`
	State string `json:"state"` // doing | done | failed
}

type state struct {
	mu sync.Mutex

	Version  string   `json:"version"`
	Manifest manifest `json:"manifest"`
	Online   bool     `json:"online"` // pung.live answered
	Latest   *release `json:"latest"`

	// Target: where Pung goes: "push", "mac" (this computer, where it is one: mac.go), or "move" (an
	// Ableton Move beside Schwung: move.go). "": not chosen yet.
	Target     string    `json:"target"`
	OnComputer bool      `json:"on_computer"` // the installer can put Pung on this computer (a Mac, a PC)
	Computer   string    `json:"computer"`    // what this computer is called on the page: "Mac", "PC" ("": neither)
	Mac        *macInfo  `json:"mac"`
	Move       *moveInfo `json:"move"`
	// MoveShown: the Move is offered, always since installer 0.7.0 (Pung Sync for Move, a beta: the owner,
	// 2026-12-09, "make the installer official and qualify it as beta ... no need to hide it anymore").
	// The page offers it where the release has a package for it (Latest.Move).
	MoveShown  bool   `json:"move_shown"`
	Removed    bool   `json:"removed"`              // Pung was just taken off this Mac, or Pung Sync off this Move
	Removing   bool   `json:"removing"`             // the steps under way take Pung Sync off a Move (removeMove)
	RemovedAll bool   `json:"removed_all"`          // ... with everything it kept (pushremove.go)
	LatestErr  string `json:"latest_err,omitempty"` // the newest release not read yet, and why (asked again: main)
	Rack       bool   `json:"rack"`                 // the player asked to play without a DAW

	Addr           string      `json:"addr"`
	Phase          string      `json:"phase"` // choose | find | finding | key | waiting | code | adding | inspecting | ready | installing | done | failed
	Error          string      `json:"error"`
	ErrorWhy       string      `json:"error_why"` // unreachable | host-changed | ...
	PubKey         string      `json:"pubkey"`
	KeyName        string      `json:"key_name"`
	Push           *pushInfo   `json:"push"`
	Steps          []step      `json:"steps"`
	DLDone         int64       `json:"dl_done"`
	DLTotal        int64       `json:"dl_total"`
	Did            []string    `json:"did"`              // what the last install did: push-hack, pung, reactivated
	Updated        bool        `json:"updated"`          // the Push has new SSH host keys and is the same Push (an Ableton update)
	Scanning       bool        `json:"scanning"`         // looking for Pushes on this computer's network (discover.go)
	Searched       bool        `json:"searched"`         // a search ran
	Found          []foundPush `json:"found"`            // what it found
	LocalNetDenied bool        `json:"local_net_denied"` // on a Mac: macOS keeps this program off the local network
	LiveReady      bool        `json:"live_ready"`       // after a reactivation: Live answered through the PushHack Remote Script
	LiveRestarting bool        `json:"live_restarting"`
	LiveSince      int64       `json:"live_since,omitempty"` // when the restart began (unix seconds): the page shows its time
	// LiveRestarted: Pung restarted Live and Live answers again (liveBack); until
	// 2026-12-06 nothing cleared LiveRestarting and the step spun for good (a
	// player on Discord, Tom, after a fresh install)
	LiveRestarted bool   `json:"live_restarted"`
	LivePhase     string `json:"live_phase,omitempty"` // where the restart is: Pung starting, Live restarting

	signer  ssh.Signer
	moveMgr *moveManager // Move Manager at the Move being let into (move.go)
	done    atomic.Int64
	total   atomic.Int64
}

var st = &state{Version: version, Phase: "find", Addr: "push.local"}

func (s *state) set(f func()) { s.mu.Lock(); f(); s.mu.Unlock() }

func (s *state) say(text string) {
	note("step: %s", text)
	s.set(func() {
		for i := range s.Steps {
			if s.Steps[i].State == "doing" {
				s.Steps[i].State = "done"
			}
		}
		s.Steps = append(s.Steps, step{Text: text, State: "doing"})
	})
}

func (s *state) fail(why, msg string) {
	note("failed (%s): %s", why, msg)
	s.set(func() {
		for i := range s.Steps {
			if s.Steps[i].State == "doing" {
				s.Steps[i].State = "failed"
			}
		}
		s.Error, s.ErrorWhy = msg, why
	})
}

// ---- the steps ----------------------------------------------------------------------------

func normAddr(a string) string {
	a = strings.TrimSpace(a)
	a = strings.TrimPrefix(strings.TrimPrefix(a, "http://"), "https://")
	if i := strings.IndexAny(a, "/"); i >= 0 {
		a = a[:i]
	}
	if h, _, err := net.SplitHostPort(a); err == nil {
		a = h
	}
	a = strings.Trim(a, "[]")
	if a == "" {
		a = "push.local"
	}
	return a
}

// find: the Push answers on SSH; then a key of this computer it lets in, or the key step
func find(addr string) {
	st.set(func() {
		st.Addr, st.Phase, st.Error, st.ErrorWhy, st.Push, st.Steps, st.Updated = addr, "finding", "", "", nil, nil, false
	})
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(addr, "22"), 6*time.Second)
	if err != nil {
		note("find %s: %v", addr, err)
		st.set(func() {
			st.Phase, st.ErrorWhy = "find", "unreachable"
			st.Error = fmt.Sprintf("No Push answers at %s. Is it on, in Standalone mode, on the same network as this computer?", addr)
			if localNetworkRefused(err) {
				st.ErrorWhy = "local-network"
				st.Error = "macOS has not let the Pung Installer onto your network yet. Open System Settings, Privacy & Security, Local Network, switch on Pung Installer, then try again."
			}
		})
		return
	}
	conn.Close()
	for _, k := range candidateKeys() {
		sg, err := loadSigner(k)
		if err != nil {
			continue
		}
		c, err := dial(addr, "root", sg)
		if errors.Is(err, errHostChanged) {
			// an Ableton update gives the Push new SSH keys: the same Push is recognised by the
			// word this installer kept on it (reactivate.go), and the page says why
			// (with every key of this computer: the host key is checked before any key is tried, so the
			// first one failing says nothing of the others; the stand-in Push's page test, 2026-12-02)
			for _, k2 := range candidateKeys() {
				sg2, err := loadSigner(k2)
				if err != nil {
					continue
				}
				if c, ok := sameAfterUpdate(addr, sg2); ok {
					name := k2[strings.LastIndexAny(k2, `/\`)+1:]
					st.set(func() { st.signer, st.KeyName, st.Updated = sg2, name, true })
					inspectNow(c)
					c.Close()
					return
				}
			}
			st.set(func() {
				st.Phase, st.ErrorWhy = "find", "host-changed"
				st.Error = "This Push answers with another identity than when this computer last talked to it. That is expected after an Ableton update, and after a Push was reset. If you just updated your Push, it is the same Push: forget the old identity and find it again."
			})
			return
		}
		if err != nil {
			continue
		}
		name := k[strings.LastIndexAny(k, `/\`)+1:]
		st.set(func() { st.signer, st.KeyName = sg, name })
		inspectNow(c)
		c.Close()
		return
	}
	pub, err := ensurePungKey()
	if err != nil {
		st.set(func() { st.Phase, st.Error = "find", "This computer's key could not be made: "+err.Error() })
		return
	}
	st.set(func() { st.Phase, st.PubKey = "key", pub })
}

func inspectNow(c *client) {
	st.set(func() { st.Phase = "inspecting" })
	in := inspect(c, st.Addr)
	st.set(func() { st.Push, st.Phase = &in, "ready" })
}

// waitKey: the Push lets Pung's key in once the user added it and confirmed on the Push
func waitKey() {
	st.set(func() { st.Phase, st.Error = "waiting", "" })
	sg, err := loadSigner(pungKey())
	if err != nil {
		st.set(func() { st.Phase, st.Error = "key", err.Error() })
		return
	}
	deadline := time.Now().Add(10 * time.Minute)
	for time.Now().Before(deadline) {
		if st.phase() != "waiting" {
			return // the user went back
		}
		if c, err := dial(st.addr(), "root", sg); err == nil {
			st.set(func() { st.signer, st.KeyName = sg, "pung_id_rsa" })
			inspectNow(c)
			c.Close()
			return
		}
		time.Sleep(2 * time.Second)
	}
	st.set(func() {
		st.Phase, st.Error = "key", "The Push did not let this computer in within 10 minutes. Add the key again and confirm on the Push."
	})
}

func (s *state) phase() string   { s.mu.Lock(); defer s.mu.Unlock(); return s.Phase }
func (s *state) scanning() bool  { s.mu.Lock(); defer s.mu.Unlock(); return s.Scanning }
func (s *state) target() string  { s.mu.Lock(); defer s.mu.Unlock(); return s.Target }
func (s *state) addr() string    { s.mu.Lock(); defer s.mu.Unlock(); return s.Addr }
func (s *state) moveShown() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.MoveShown }

// install: Push Hack where it is missing, then Pung
func install() {
	st.set(func() {
		st.Phase, st.Error, st.ErrorWhy, st.Steps, st.Did, st.DLDone, st.DLTotal = "installing", "", "", nil, nil, 0, 0
	})
	st.done.Store(0)
	st.total.Store(0)
	sg, addr, m := st.signer, st.addr(), st.Manifest
	root, err := dial(addr, "root", sg)
	if err != nil {
		st.fail("unreachable", "The Push stopped answering: "+err.Error())
		st.set(func() { st.Phase = "failed" })
		return
	}
	defer root.Close()
	in := inspect(root, addr)
	if !in.PushHackOK || !in.RemoteScript {
		st.say("Installing Push Hack " + m.PushHack.Version)
		ab, err := dial(addr, "ableton", sg)
		if err == nil {
			err = installPushHack(ab, root, m.PushHack.Ref, st.say)
			ab.Close()
		}
		if err != nil {
			st.fail("push-hack", "Push Hack could not be installed: "+err.Error())
			st.set(func() { st.Phase = "failed" })
			return
		}
		st.set(func() { st.Did = append(st.Did, "push-hack") })
	}
	st.say("Finding the newest Pung")
	rel, err := latestPung(m)
	if err != nil {
		st.fail("release", "The newest Pung could not be found: "+err.Error())
		st.set(func() { st.Phase = "failed" })
		return
	}
	st.set(func() { st.Latest = &rel })
	stop := make(chan bool)
	go func() { // the download's progress, for the page
		for {
			select {
			case <-stop:
				return
			case <-time.After(250 * time.Millisecond):
				st.set(func() { st.DLDone, st.DLTotal = st.done.Load(), st.total.Load() })
			}
		}
	}()
	err = installPung(root, rel, &st.done, &st.total, st.say)
	close(stop)
	st.set(func() { st.DLDone, st.DLTotal = st.done.Load(), st.total.Load() })
	if err != nil {
		st.fail("pung", "Pung could not be installed: "+err.Error())
		st.set(func() { st.Phase = "failed" })
		return
	}
	rememberPushID(root, addr) // (so that after an Ableton update this Push is known again: reactivate.go)
	in = inspect(root, addr)
	st.say("Pung " + rel.Version + " runs on your Push")
	st.set(func() {
		for i := range st.Steps {
			st.Steps[i].State = "done"
		}
		st.Push, st.Phase, st.Did = &in, "done", append(st.Did, "pung")
	})
}

// installOnMac: Pung onto this computer
func installOnMac() {
	st.set(func() {
		st.Phase, st.Error, st.ErrorWhy, st.Steps, st.Did, st.DLDone, st.DLTotal, st.Removed = "installing", "", "", nil, nil, 0, 0, false
	})
	st.done.Store(0)
	st.total.Store(0)
	fail := func(why, msg string) {
		st.fail(why, msg)
		in := inspectMac()
		st.set(func() { st.Phase, st.Mac = "failed", &in })
	}
	st.say("Finding the newest Pung")
	rel, err := latestPung(st.Manifest)
	if err != nil {
		fail("release", "The newest Pung could not be found: "+err.Error())
		return
	}
	st.set(func() { st.Latest = &rel })
	stop := make(chan bool)
	go func() {
		for {
			select {
			case <-stop:
				return
			case <-time.After(250 * time.Millisecond):
				st.set(func() { st.DLDone, st.DLTotal = st.done.Load(), st.total.Load() })
			}
		}
	}()
	// "play without a DAW": the rack is part of Pung, so nothing is installed
	// for it - Pung is only told to open its audio device at its first start
	// (src/rack.go reads this where it has no rack of its own yet)
	if st.Rack {
		macWantsRack(st.say)
	}
	err = installMac(rel, st.done.Store, st.total.Store, st.say)
	close(stop)
	st.set(func() { st.DLDone, st.DLTotal = st.done.Load(), st.total.Load() })
	if err != nil {
		fail("pung", "Pung could not be installed: "+err.Error())
		return
	}
	in := inspectMac()
	st.say("Pung " + in.Pung + " runs on this " + computerName)
	st.set(func() {
		for i := range st.Steps {
			st.Steps[i].State = "done"
		}
		st.Mac, st.Phase, st.Did = &in, "done", []string{"pung"}
	})
}

// ---- the page and its calls -----------------------------------------------------------------

var token string
var lastSeen atomic.Int64 // the page's last word; the installer ends three minutes after the page is gone

func api(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Pung-Key") != token {
		http.Error(w, "no", 403)
		return
	}
	lastSeen.Store(time.Now().Unix())
	var body struct {
		Addr       string `json:"addr"`
		Target     string `json:"target"`
		Everything bool   `json:"everything"`
		Rack       bool   `json:"rack"` // play without a DAW: the rack on at Pung's first start
		Code       string `json:"code"` // the six-digit code on a Move's screen (move.go)
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	busy := func() bool {
		p := st.phase()
		return p == "installing" || p == "finding" || p == "inspecting" || p == "adding"
	}
	switch r.URL.Path {
	case "/api/state":
	case "/api/find":
		if !busy() {
			if st.target() == "move" {
				go findMove(normAddrMove(body.Addr))
			} else {
				// a Push looked for by its address is the target, chosen or not (the Move offered everywhere since 0.7.0
				// leaves no target until one is chosen; a call that finds a Push says which)
				if st.target() == "" {
					st.set(func() { st.Target = "push" })
				}
				go find(normAddr(body.Addr))
			}
		}
	case "/api/code": // the code on the Move's screen, typed (move.go)
		if st.phase() == "code" && st.target() == "move" {
			go moveCode(body.Code)
		}
	case "/api/discover": // the Pushes on this network, found without a name typed (discover.go)
		if !busy() && !st.scanning() {
			go discover()
		}
	case "/api/report": // what the installer did, as a file to send when asking for help (report.go)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="pung-installer-report.txt"`)
		w.Write([]byte(report())) //nolint:errcheck
		return
	case "/api/forget":
		forgetHost(st.addr())
		if !busy() {
			if st.target() == "move" {
				go findMove(st.addr())
			} else {
				go find(st.addr())
			}
		}
	case "/api/wait-key":
		if st.phase() == "key" {
			go waitKey()
		}
	case "/api/target": // a Push, or this Mac; "": back to the choice
		if !busy() {
			switch {
			case body.Target == "mac" && onComputer:
				in := inspectMac()
				st.set(func() {
					st.Target, st.Mac, st.Phase, st.Error, st.ErrorWhy, st.Steps, st.Removed = "mac", &in, "ready", "", "", nil, false
				})
			case body.Target == "push":
				st.set(func() { st.Target, st.Phase, st.Error, st.ErrorWhy, st.Steps = "push", "find", "", "", nil })
			case body.Target == "move" && st.moveShown():
				st.set(func() {
					st.Target, st.Phase, st.Error, st.ErrorWhy, st.Steps, st.Addr = "move", "find", "", "", nil, "move.local"
					st.Searched, st.Found = false, nil // (what was found was for a Push)
				})
			case onComputer || st.moveShown():
				st.set(func() { st.Target, st.Phase, st.Error, st.ErrorWhy, st.Steps = "", "choose", "", "", nil })
			}
		}
	case "/api/back":
		if !busy() {
			st.set(func() { st.Phase, st.Error, st.ErrorWhy = "find", "", "" })
		}
	case "/api/install":
		if st.phase() == "ready" || st.phase() == "failed" || st.phase() == "done" {
			switch st.target() {
			case "mac":
				rack := body.Rack
				st.set(func() { st.Rack = rack })
				go installOnMac()
			case "move":
				go installMove()
			default:
				go install()
			}
		}
	case "/api/reactivate": // after an Ableton update: what is on /data, switched back on (reactivate.go)
		if p := st.phase(); (p == "ready" || p == "failed" || p == "done") && st.target() == "push" {
			go reactivate()
		}
	case "/api/remove-push": // Pung off the Push (pushremove.go)
		if p := st.phase(); (p == "ready" || p == "failed" || p == "done") && st.target() == "push" && !busy() && st.signer != nil {
			go removePush(body.Everything)
		}
	case "/api/remove-move": // Pung Sync off the Move (move.go)
		if p := st.phase(); (p == "ready" || p == "failed" || p == "done") && st.target() == "move" && !busy() {
			go removeMove()
		}
	case "/api/remove-mac":
		if !busy() && st.target() == "mac" {
			err := removeMac(body.Everything)
			in := inspectMac()
			st.set(func() {
				st.Mac, st.Phase, st.Steps, st.Removed = &in, "ready", nil, err == nil
				st.Error = ""
				if err != nil {
					st.Error = "Pung could not be removed: " + err.Error()
				}
			})
		}
	case "/api/recheck":
		if !busy() && st.target() == "mac" {
			in := inspectMac()
			st.set(func() {
				if st.Phase == "failed" {
					st.Steps, st.Did, st.Phase = nil, nil, "ready"
				}
				st.Mac, st.Error, st.ErrorWhy = &in, "", ""
			})
		} else if !busy() && st.signer != nil && st.target() == "move" {
			go func() {
				if c, err := dial(st.addr(), "ableton", st.signer); err == nil {
					st.set(func() {
						if st.Phase == "failed" {
							st.Steps, st.Did = nil, nil
						}
						st.Error, st.ErrorWhy = "", ""
					})
					inspectMoveNow(c)
					c.Close()
				}
			}()
		} else if !busy() && st.signer != nil {
			go func() {
				if c, err := dial(st.addr(), "root", st.signer); err == nil {
					// it answers again: what the last try said is no longer true (the page
					// showed "ready" under the old error, 2026-11-27)
					st.set(func() {
						if st.Phase == "failed" {
							st.Steps, st.Did = nil, nil
						}
						st.Error, st.ErrorWhy = "", ""
					})
					inspectNow(c)
					c.Close()
				}
			}()
		}
	case "/api/restart-live":
		// one at a time: a second press joins the restart that runs (two restarts of the Push's software overlapped
		// before: the review of 2026-12-09)
		st.mu.Lock()
		already := st.LiveRestarting
		st.mu.Unlock()
		if already {
			break
		}
		st.set(func() { st.LiveRestarting, st.LiveRestarted, st.LiveSince = true, false, time.Now().Unix() })
		go func() {
			c, err := dial(st.addr(), "root", st.signer)
			if err != nil {
				st.set(func() { st.LiveRestarting, st.Error = false, "The Push did not answer: "+err.Error() })
				return
			}
			defer c.Close()
			port, vst3 := 7720, ""
			st.mu.Lock()
			if st.Push != nil && st.Push.PungPort > 0 {
				port = st.Push.PungPort
			}
			if st.Push != nil {
				vst3 = st.Push.VST3
			}
			st.mu.Unlock()
			// (VST3 scanning off: turned on, which restarts Live: vst3.go)
			err = liveStep(c.run, userDataDir(c), port, vst3, func(p string) { st.set(func() { st.LivePhase = p }) })
			now := vst3State(c.run)
			st.set(func() {
				st.LiveRestarting, st.LivePhase = false, ""
				if st.Push != nil {
					st.Push.VST3 = now
				}
				if err != nil {
					st.Error = "Live could not be restarted: " + err.Error()
					if vst3 == "off" {
						st.Error = "VST3 scanning could not be turned on: " + err.Error()
					}
					return
				}
				st.LiveRestarted = true
			})
		}()
	case "/api/quit":
		// never in the middle of a task: Live's "recover your work?" is answered from here, and an install stopped
		// halfway is what the detached steps exist to avoid; the page says what it waits for (the review of 2026-12-09)
		if why := closeWaits(); why != "" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(409)
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": why}) //nolint:errcheck
			return
		}
		go func() { time.Sleep(300 * time.Millisecond); os.Exit(0) }()
	default:
		http.NotFound(w, r)
		return
	}
	st.mu.Lock()
	b, _ := json.Marshal(st)
	st.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(b)
}

func openBrowser(u string) {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("open", u)
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	default:
		c = linuxBrowser(u)
	}
	if c != nil {
		_ = c.Start()
	}
}

// linuxBrowser: the page in a web browser on a Linux desktop. xdg-open where the desktop names a browser for web
// addresses; where it names none (an Ubuntu put together from a cloud image, a window manager of one's own), xdg-open
// hands the address to whatever opens files, and the page came up as raw HTML in a text editor (2026-12-19). Then a
// browser that is installed, by its usual name; nil where there is none (the address is printed in any case).
func linuxBrowser(u string) *exec.Cmd {
	if b, err := exec.Command("xdg-settings", "get", "default-web-browser").Output(); err == nil && strings.TrimSpace(string(b)) != "" {
		return exec.Command("xdg-open", u)
	}
	if b, err := exec.Command("xdg-mime", "query", "default", "x-scheme-handler/http").Output(); err == nil && strings.TrimSpace(string(b)) != "" {
		return exec.Command("xdg-open", u)
	}
	for _, name := range []string{"x-www-browser", "sensible-browser", "firefox", "google-chrome", "chromium", "chromium-browser", "microsoft-edge", "brave-browser", "epiphany"} {
		if p, err := exec.LookPath(name); err == nil {
			return exec.Command(p, u)
		}
	}
	return nil
}

func main() {
	addr := flag.String("addr", "push.local", "the Push's address")
	noBrowser := flag.Bool("no-browser", false, "print the page's address instead of opening it")
	listen := flag.String("listen", "127.0.0.1:0", "where the page is served (this computer only)")
	target := flag.String("target", "", "push, mac (this computer) or move: skips the first question")
	flag.Parse()
	st.Addr = normAddr(*addr)
	// on a computer the first question is where Pung goes (and wherever a Move is offered); elsewhere it
	// goes onto a Push
	st.OnComputer, st.Computer = onComputer, computerName
	st.MoveShown = true // (where the release has no Move package, the page offers none: Latest.Move)
	st.Target = "push"
	if onComputer || st.MoveShown {
		st.Target, st.Phase = "", "choose"
		switch *target {
		case "mac":
			if onComputer {
				in := inspectMac()
				st.Target, st.Mac, st.Phase = "mac", &in, "ready"
			}
		case "push":
			st.Target, st.Phase = "push", "find"
		case "move":
			st.Target, st.Phase, st.Addr = "move", "find", normAddrMove(*addr)
		}
	}

	b := make([]byte, 16)
	_, _ = rand.Read(b)
	token = hex.EncodeToString(b)

	go func() {
		// asked again until pung.live (or its copy on GitHub) answers: offline, the page said "Asking pung.live…" for
		// good, with nothing to press (the review of 2026-12-09); it now says it keeps trying, and why
		for tries := 0; ; tries++ {
			m, ok := loadManifest()
			st.set(func() { st.Manifest, st.Online = m, ok })
			rel, err := latestPung(m)
			if err == nil {
				st.set(func() { st.Latest, st.LatestErr = &rel, "" })
				return
			}
			st.set(func() {
				st.LatestErr = "pung.live does not answer yet (is this computer online?): the installer keeps trying"
			})
			time.Sleep(min(time.Duration(tries+1)*5*time.Second, 30*time.Second))
		}
	}()
	st.Manifest = defaultManifest()

	ui, _ := fs.Sub(uiFS, "ui")
	mux := http.NewServeMux()
	mux.HandleFunc("/api/", api)
	mux.Handle("/", http.FileServer(http.FS(ui)))
	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		log.Fatal(err)
	}
	u := fmt.Sprintf("http://%s/#%s", ln.Addr(), token)
	fmt.Printf("Pung Installer %s\n  %s\n(close the page and this window when done)\n", version, u)
	if !*noBrowser {
		openBrowser(u)
	}
	lastSeen.Store(time.Now().Unix())
	// the page gone for three minutes, and nothing running: done. Not one minute: a browser wakes a tab that is
	// in the background as seldom as once a minute (Chrome, after five minutes hidden), and an installer that
	// ended under a page still open met the player with "The installer has stopped" when they came back
	go func() {
		for range time.Tick(5 * time.Second) {
			if time.Now().Unix()-lastSeen.Load() > 180 && closeWaits() == "" && !*noBrowser {
				os.Exit(0)
			}
		}
	}()
	log.Fatal(http.Serve(ln, mux))
}

// closeWaits: what the installer must finish before it may end ("": nothing): Live restarting (its question is answered
// from here) or a task under way
func closeWaits() string {
	st.mu.Lock()
	defer st.mu.Unlock()
	switch {
	case st.LiveRestarting:
		return "Live is restarting, and its question is answered from here: close the installer once Live is back"
	case st.Phase == "installing":
		return "A step is under way: close the installer when it is done"
	}
	return ""
}
