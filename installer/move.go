package main

// move.go: Pung onto an Ableton Move, beside Schwung - a Pung that
// synchronizes and plays nothing (core: place_move.go; the design is
// docs/PUNG-MOVE.md). Independent of Schwung's
// installer in process: nothing of it is run, read or changed. Not independent
// of Schwung being there: a Move without Schwung has no module tree and no
// preset folder, so there is nothing to keep in step, and the installer says so
// and stops.
//
// The way in is Ableton's own: Move Manager (the Move's page on port 80) adds
// an SSH key for a computer that proves it is at the Move by typing the
// six-digit code the Move shows (POST /api/v1/challenge, then
// /api/v1/challenge-response, then /api/v1/ssh with the raw public key). The
// same key then logs in as ableton. Everything installed lives on the data
// partition, which an Ableton update and Schwung's installer both leave to the
// player; nothing needs root.
//
// What goes onto the Move is the release's package for it (release.json "move":
// the arm64 Pung and the Schwung tool that is its screen; move/build.sh),
// downloaded and checked by its checksum as a computer's package is. An
// experimental part of Pung, unannounced (the owner, 2026-12-06): the page
// offers a Move only after a hidden gesture (five presses on the logo), and
// only where the release has a package for it. docs/PUNG-MOVE.md.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	moveSchwung  = "/data/UserData/schwung"
	moveToolDir  = moveSchwung + "/modules/tools/pung"
	moveDataDir  = "/data/UserData/pung"
	moveTargets  = "/data/UserData/boot-targets"
	moveTargetID = "schwung-pung"
	moveIDPath   = moveDataDir + "/.pung-installer-id"
	movePort     = 7720
)

// moveInfo: the Move, as the page shows it
type moveInfo struct {
	Addr        string `json:"addr"`
	IP4         string `json:"ip4"`      // its address on the home network, read on the Move
	Firmware    string `json:"firmware"` // AbletonOS
	Schwung     string `json:"schwung"`  // Schwung's version ("": not installed)
	SchwungOK   bool   `json:"schwung_ok"`
	Pung        string `json:"pung"` // the Pung on it ("": none)
	PungRunning bool   `json:"pung_running"`
	BootDefault string `json:"boot_default"` // what the Move boots into: stock | schwung | schwung-pung | ...
	Synced      bool   `json:"synced"`       // the boot default is the sync's target
}

var errMoveNotRunning = errors.New("the Move's own program is not running")

// ---- Move Manager ----------------------------------------------------------------------------

type moveManager struct {
	base string
	c    *http.Client
}

func newMoveManager(addr string) *moveManager {
	jar, _ := cookiejar.New(nil)
	return &moveManager{base: "http://" + addr, c: &http.Client{Timeout: 10 * time.Second, Jar: jar}}
}

// isMoveManager: the page at this address is Move Manager's (unauthenticated: the search)
func isMoveManager(addr string) bool {
	c := &http.Client{Timeout: scanPage}
	host := addr
	if scanWeb != "" {
		host = net.JoinHostPort(addr, scanWeb)
	}
	r, err := c.Get("http://" + host + "/")
	if err != nil {
		return false
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	return r.StatusCode == 200 && strings.Contains(string(b), "<title>Move Manager</title>")
}

// post: status, body and the cookies the answer set
func (m *moveManager) post(path, ctype string, body []byte, token string) (int, []byte, []*http.Cookie, error) {
	req, _ := http.NewRequest("POST", m.base+path, bytes.NewReader(body))
	req.Header.Set("Content-Type", ctype)
	if token != "" {
		req.AddCookie(&http.Cookie{Name: "Ableton-Challenge-Response-Token", Value: token})
	}
	r, err := m.c.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	return r.StatusCode, b, r.Cookies(), nil
}

// challenge: the Move shows a six-digit code on its screen
func (m *moveManager) challenge() error {
	code, b, _, err := m.post("/api/v1/challenge", "application/json", []byte("{}"), "")
	if err != nil {
		return err
	}
	if code != 200 && code != 201 && code != 204 {
		return fmt.Errorf("Move Manager answered %d (%s)", code, strings.TrimSpace(string(b)))
	}
	return nil
}

// token: the code typed, for the token that lets the key in
func (m *moveManager) token(code string) (string, error) {
	body, _ := json.Marshal(map[string]string{"secret": strings.TrimSpace(code)})
	status, b, cookies, err := m.post("/api/v1/challenge-response", "application/json", body, "")
	if err != nil {
		return "", err
	}
	if status != 200 {
		return "", fmt.Errorf("the Move did not take that code (%d)", status)
	}
	// the token: in the answer's body, or as the cookie it sets (both seen)
	var doc struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(b, &doc)
	for _, ck := range cookies {
		if doc.Token == "" && ck.Name == "Ableton-Challenge-Response-Token" {
			doc.Token = ck.Value
		}
	}
	if doc.Token == "" {
		return "", errors.New("the Move answered the code without a token")
	}
	return doc.Token, nil
}

// moveRunning: the Move's own program runs (only then can a key be added)
func (m *moveManager) moveRunning(token string) (bool, error) {
	reqq, _ := http.NewRequest("GET", m.base+"/api/v1/is-move-running", nil)
	reqq.AddCookie(&http.Cookie{Name: "Ableton-Challenge-Response-Token", Value: token})
	r, err := m.c.Do(reqq)
	if err != nil {
		return false, err
	}
	defer r.Body.Close()
	var doc struct {
		Running bool `json:"isMoveRunning"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&doc); err != nil {
		return false, err
	}
	return doc.Running, nil
}

// addKey: the public key, raw and without its comment, as Move Manager takes it. "Adding an SSH key
// already" is a first attempt still pending: waited out, not an error (seen 2026-12-02).
func (m *moveManager) addKey(token, pub string) error {
	if f := strings.Fields(pub); len(f) >= 2 {
		pub = f[0] + " " + f[1]
	}
	if on, err := m.moveRunning(token); err == nil && !on {
		return errMoveNotRunning
	}
	deadline := time.Now().Add(90 * time.Second)
	for {
		status, b, _, err := m.post("/api/v1/ssh", "application/x-www-form-urlencoded", []byte(pub), token)
		if err != nil {
			return err
		}
		msg := strings.TrimSpace(string(b))
		switch {
		case status == 200:
			return nil
		case strings.Contains(msg, "already") && time.Now().Before(deadline):
			time.Sleep(3 * time.Second)
			continue
		case strings.Contains(msg, "com.ableton.move"):
			return errMoveNotRunning
		}
		return fmt.Errorf("Move Manager did not take the key (%d): %s", status, msg)
	}
}

// ---- the steps -------------------------------------------------------------------------------

func normAddrMove(a string) string {
	n := normAddr(a)
	if n == "push.local" && strings.TrimSpace(a) == "" {
		return "move.local"
	}
	return n
}

// findMove: the Move answers on SSH; a key of this computer it lets in, or the code step
func findMove(addr string) {
	st.set(func() {
		st.Addr, st.Phase, st.Error, st.ErrorWhy, st.Move, st.Steps = addr, "finding", "", "", nil, nil
	})
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(addr, "22"), 6*time.Second)
	if err != nil {
		note("find move %s: %v", addr, err)
		st.set(func() {
			st.Phase, st.ErrorWhy = "find", "unreachable"
			st.Error = fmt.Sprintf("No Move answers at %s. Is it on, on the same network as this computer?", addr)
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
		c, err := dial(addr, "ableton", sg)
		if errors.Is(err, errHostChanged) {
			st.set(func() {
				st.Phase, st.ErrorWhy = "find", "host-changed"
				st.Error = "This Move answers with another identity than when this computer last talked to it. That is expected after an update of the Move's own software, and after a reset. If it is the same Move, forget the old identity and find it again."
			})
			return
		}
		if err != nil {
			continue
		}
		st.set(func() { st.signer, st.KeyName = sg, k[strings.LastIndexAny(k, `/\`)+1:] })
		inspectMoveNow(c)
		c.Close()
		return
	}
	// none let in: Move Manager's code
	pub, err := ensurePungKey()
	if err != nil {
		st.set(func() { st.Phase, st.Error = "find", "This computer's key could not be made: "+err.Error() })
		return
	}
	mm := newMoveManager(addr)
	if !isMoveManager(addr) {
		st.set(func() {
			st.Phase, st.ErrorWhy = "find", "not-a-move"
			st.Error = fmt.Sprintf("%s answers on SSH, but its page is not Move Manager's: it is not an Ableton Move.", addr)
		})
		return
	}
	if err := mm.challenge(); err != nil {
		note("challenge %s: %v", addr, err)
		st.set(func() {
			st.Phase, st.ErrorWhy = "find", "challenge"
			st.Error = "The Move did not show a code: " + err.Error() + ". Is its own program running (not a standalone tool)? Try again."
		})
		return
	}
	st.set(func() { st.Phase, st.PubKey, st.moveMgr = "code", pub, mm })
}

// moveCode: the code the player read off the Move's screen: the key goes in, and the Move lets this computer in
func moveCode(code string) {
	mm := st.moveMgr
	if mm == nil {
		return
	}
	st.set(func() { st.Phase, st.Error, st.ErrorWhy = "adding", "", "" })
	tok, err := mm.token(code)
	if err != nil {
		note("code: %v", err)
		st.set(func() {
			st.Phase, st.Error = "code", "The Move did not take that code. Read it again from its screen; a code lasts a few minutes, and Find it again shows a new one."
		})
		return
	}
	if err := mm.addKey(tok, st.PubKey); err != nil {
		note("add key: %v", err)
		st.set(func() {
			st.Phase, st.Error = "code", "The key could not be added: "+err.Error()
			if errors.Is(err, errMoveNotRunning) {
				st.ErrorWhy = "move-not-running"
				st.Error = "The Move's own program is not running (it is starting, or a standalone tool has it), and only it can add a key. Bring it back and press Find it again."
			}
		})
		return
	}
	sg, err := loadSigner(pungKey())
	if err != nil {
		st.set(func() { st.Phase, st.Error = "code", err.Error() })
		return
	}
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		if c, err := dial(st.addr(), "ableton", sg); err == nil {
			st.set(func() { st.signer, st.KeyName = sg, "pung_id_rsa" })
			inspectMoveNow(c)
			c.Close()
			return
		}
		time.Sleep(2 * time.Second)
	}
	st.set(func() {
		st.Phase, st.Error = "code", "The Move took the key but does not let this computer in yet. Find it again."
	})
}

func inspectMoveNow(c *client) {
	st.set(func() { st.Phase = "inspecting" })
	in := inspectMove(c, st.addr())
	st.set(func() { st.Move, st.Phase = &in, "ready" })
}

// inspectMove: what the Move has, read only
func inspectMove(c *client, addr string) moveInfo {
	in := moveInfo{Addr: addr}
	if out, err := c.run(`ip -4 -o addr show scope global 2>/dev/null | awk '{print $4}' | cut -d/ -f1 | grep -v '^169\.254\.' | grep -v '^172\.16\.254\.' | head -n 1`); err == nil {
		if ip := strings.TrimSpace(out); strings.Count(ip, ".") == 3 {
			in.IP4 = ip
		}
	}
	if out, err := c.run(`sed -n 's/^VERSION_ID=//p' /etc/os-release 2>/dev/null | tr -d '"'`); err == nil {
		in.Firmware = strings.TrimSpace(out)
	}
	if out, err := c.run("cat " + moveSchwung + "/host/version.txt 2>/dev/null"); err == nil {
		in.Schwung = strings.TrimSpace(out)
	}
	in.SchwungOK = c.ok("test -x " + moveSchwung + "/schwung-entry.sh && test -d " + moveSchwung + "/modules")
	if in.Schwung == "" && in.SchwungOK {
		in.Schwung = "?"
	}
	if out, err := c.run(moveToolDir + "/pung -version 2>/dev/null"); err == nil {
		in.Pung = strings.TrimSpace(out)
	}
	in.PungRunning = c.ok(fmt.Sprintf(`wget -q -T 2 -O- http://127.0.0.1:%d/api/system | grep -q '"kind":"move"'`, movePort))
	if out, err := c.run("head -n 1 " + moveTargets + "/default 2>/dev/null"); err == nil {
		in.BootDefault = strings.TrimSpace(out)
	}
	in.Synced = in.BootDefault == moveTargetID
	return in
}

// put: a file onto the Move, as ableton (no scp needed: the bytes go through a shell)
func (c *client) put(data []byte, remote string, mode string) error {
	cmd := fmt.Sprintf("mkdir -p %s && cat > %s && chmod %s %s", shellQuote(remote[:strings.LastIndex(remote, "/")]), shellQuote(remote), mode, shellQuote(remote))
	return c.stream(cmd, bytes.NewReader(data))
}

// installMove: the payload onto the Move, the boot target, the Move's software restarted
func installMove() {
	st.set(func() {
		st.Phase, st.Error, st.ErrorWhy, st.Steps, st.Did, st.DLDone, st.DLTotal = "installing", "", "", nil, nil, 0, 0
	})
	fail := func(why, msg string) {
		st.fail(why, msg)
		st.set(func() { st.Phase = "failed" })
	}
	st.done.Store(0)
	st.total.Store(0)
	st.say("Finding the newest Pung")
	rel, err := latestPung(st.Manifest)
	if err != nil {
		fail("release", "The newest Pung could not be found: "+err.Error())
		return
	}
	st.set(func() { st.Latest = &rel })
	m := rel.Move
	if m == nil || m.DownloadURL == "" || m.SHA256 == "" {
		fail("release", "This release of Pung has no package for a Move.")
		return
	}
	sg, addr := st.signer, st.addr()
	c, err := dial(addr, "ableton", sg)
	if err != nil {
		fail("unreachable", "The Move stopped answering: "+err.Error())
		return
	}
	defer c.Close()
	in := inspectMove(c, addr)
	if !in.SchwungOK {
		fail("schwung", "Schwung is not on this Move. Pung keeps Schwung's instruments and presets in step, so Schwung goes first: install it with its own installer, then run this one again.")
		return
	}
	// the release's package, downloaded here and checked by its checksum before anything reaches the Move
	tmp, err := os.MkdirTemp("", "pung-move-")
	if err != nil {
		fail("download", err.Error())
		return
	}
	defer os.RemoveAll(tmp)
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
	fresh, err := fetchUnpack(m, tmp, "pung", st.done.Store, st.total.Store, st.say)
	close(stop)
	st.set(func() { st.DLDone, st.DLTotal = st.done.Load(), st.total.Load() })
	if err != nil {
		fail("download", "Pung for the Move could not be downloaded: "+err.Error())
		return
	}
	st.say("Putting Pung Sync on your Move")
	files := []struct{ name, mode string }{{"pung", "755"}, {"module.json", "644"}, {"ui.js", "644"}, {"boot-entry.sh", "755"}}
	for _, f := range files {
		data, err := os.ReadFile(filepath.Join(fresh, f.name))
		if err != nil {
			fail("download", "The package for the Move lacks "+f.name)
			return
		}
		remote := moveToolDir + "/" + f.name
		if f.name == "pung" {
			remote += ".new" // (never over a running program)
		}
		if err := c.put(data, remote, f.mode); err != nil {
			fail("copy", "Pung could not be copied onto the Move: "+err.Error())
			return
		}
	}
	if _, err := c.run(fmt.Sprintf("mv %s/pung.new %s/pung && mkdir -p %s %s/peer", moveToolDir, moveToolDir, moveDataDir, moveDataDir)); err != nil {
		fail("copy", "Pung could not be put in place: "+err.Error())
		return
	}
	st.say("Registering the boot target \"Schwung + Pung sync\"")
	boot := fmt.Sprintf("{\n  \"name\": \"Schwung + Pung sync\",\n  \"exec\": \"%s/boot-entry.sh\"\n}\n", moveToolDir)
	if err := c.put([]byte(boot), moveTargets+"/"+moveTargetID+"/boot.json", "644"); err != nil {
		fail("boot", "The boot target could not be registered: "+err.Error())
		return
	}
	if _, err := c.run(fmt.Sprintf("printf %%s %s > %s/default", shellQuote(moveTargetID), moveTargets)); err != nil {
		fail("boot", "The boot default could not be set: "+err.Error())
		return
	}
	rememberMoveID(c, addr)
	before, _ := c.run("pidof MoveOriginal 2>/dev/null")
	before = strings.TrimSpace(before)
	st.say("Restarting the Move's software (a few seconds of silence)")
	// Schwung's own way after an install: it ends Move's processes and starts /opt/move/Move, whose
	// selector runs our boot entry (Pung's sync, then Schwung). Detached: the session may end first.
	if _, err := c.run("(nohup " + moveSchwung + "/restart-move.sh >/dev/null 2>&1 </dev/null &) ; echo issued"); err != nil {
		fail("restart", "The Move's software could not be restarted: "+err.Error())
		return
	}
	st.say("Waiting for Schwung and Pung to come up")
	var again *client
	deadline := time.Now().Add(120 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(3 * time.Second)
		a, err := dial(addr, "ableton", sg)
		if err != nil {
			continue
		}
		// the NEW Move's program (another pid than before the restart) with Schwung's manager answering,
		// and a Pung that started since (its uptime says so): a check that passed on the old processes
		// would pass before anything had happened (seen on the first run, 2026-12-02)
		now, _ := a.run("pidof MoveOriginal 2>/dev/null")
		now = strings.TrimSpace(now)
		schwung := now != "" && now != before && a.ok("wget -q -T 2 -O /dev/null http://127.0.0.1:7700/")
		pung := a.ok(fmt.Sprintf(`wget -q -T 2 -O- http://127.0.0.1:%d/api/system | python3 -c 'import json,sys; d=json.load(sys.stdin); sys.exit(0 if d.get("kind")=="move" and d.get("pung",{}).get("uptime_s",999) < 120 else 1)'`, movePort))
		if pung && schwung {
			again = a
			break
		}
		a.Close()
	}
	if again == nil {
		fail("start", "Pung was put on the Move but did not answer within two minutes. Restart the Move and look at Schwung's Tools for Pung.")
		return
	}
	defer again.Close()
	in = inspectMove(again, addr)
	st.say("Pung Sync " + in.Pung + " runs on your Move, beside Schwung " + in.Schwung)
	st.set(func() {
		for i := range st.Steps {
			st.Steps[i].State = "done"
		}
		st.Move, st.Phase, st.Did = &in, "done", []string{"pung"}
	})
}

// rememberMoveID: the word this installer keeps on the Move and beside its address here, so the same
// Move is known after its software gave it new host keys (as rememberPushID for a Push)
func rememberMoveID(c *client, addr string) {
	id, _ := c.run("cat " + moveIDPath + " 2>/dev/null")
	id = strings.TrimSpace(id)
	if len(id) != 64 {
		id = newWord()
		if id == "" {
			return
		}
		if _, err := c.run(fmt.Sprintf("umask 077; mkdir -p %s && printf %%s %s > %s && chmod 600 %s", moveDataDir, id, moveIDPath, moveIDPath)); err != nil {
			return
		}
	}
	keepWord(addr, id)
}
