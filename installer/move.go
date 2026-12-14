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
// downloaded and checked by its checksum as a computer's package is. Pung Sync
// for Move is a beta (the owner, 2026-12-09; until then experimental and behind
// a hidden gesture): the page offers a Move wherever the release has a package
// for it. docs/PUNG-MOVE.md.

import (
	"archive/tar"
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
	Addr          string `json:"addr"`
	IP4           string `json:"ip4"`      // its address on the home network, read on the Move
	Firmware      string `json:"firmware"` // AbletonOS
	Schwung       string `json:"schwung"`  // Schwung's version ("": not installed)
	SchwungOK     bool   `json:"schwung_ok"`
	Pung          string `json:"pung"` // the Pung on it ("": none)
	PungRunning   bool   `json:"pung_running"`
	BootDefault   string `json:"boot_default"`   // what the Move boots into: stock | schwung | schwung-pung | ...
	Synced        bool   `json:"synced"`         // the boot default is the sync's target
	BootSelect    bool   `json:"boot_select"`    // Schwung's start-up picker is there (with it, an Ableton update that switched Schwung off is told apart)
	BootName      string `json:"boot_name"`      // the name of what the Move starts into now, where that is not ours
	SchwungActive bool   `json:"schwung_active"` // the Move starts through Schwung's selector (an Ableton update undoes that)
	// Schwung 1.10 on: a module may declare a background service, which Schwung Manager starts, limits and looks
	// after (Schwung docs/MODULES.md, "service"). Pung Sync is one from Pung 0.16.0; before, it started through a
	// boot target of its own, which the service takes away the first time it runs (move/tool/service.sh).
	Services   bool   `json:"services"`    // Schwung Manager answers for services (1.10 or later)
	Service    string `json:"service"`     // how Pung Sync's service stands there: running, stopped, not_enabled, failed, ... ("": none)
	Vivace     string `json:"vivace"`      // the Vivace among Schwung's instruments there ("": none; movevivace.go)
	BootTarget bool   `json:"boot_target"` // the boot target of before is still registered, or still the Move's start
}

// moveServices: Schwung Manager's services API, asked on the Move itself (open to the device: no sign-in)
const moveServices = "http://127.0.0.1:7700/api/services"

// moveService: how Pung Sync's service stands in Schwung Manager ("" where it knows none, or has no services at all)
func moveService(c *client) (state string, has bool) {
	out, err := c.run("wget -q -T 4 -O- " + moveServices + " 2>/dev/null")
	if err != nil {
		return "", false
	}
	var list []struct {
		ID    string `json:"id"`
		State string `json:"state"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(out)), &list) != nil {
		return "", false
	}
	for _, sv := range list {
		if sv.ID == "pung" {
			return sv.State, true
		}
	}
	return "", true
}

// moveServiceDo: enable, disable or restart, as Schwung's documentation gives it for an installer over SSH
func moveServiceDo(c *client, action string) error {
	_, err := c.run("wget -q -T 20 -O /dev/null --post-data='' " + moveServices + "/pung/" + action)
	return err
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
			// the same Move after an Ableton update (new host keys) holds the word this computer kept for it: known
			// again, nothing to forget by hand (the review of 2026-12-09, I10; as a Push, reactivate.go)
			if same, ok := sameAfterUpdateAs(addr, sg, "ableton", moveIDPath); ok {
				c, err = same, nil
			}
		}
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
	in.Service, in.Services = moveService(c)
	in.Vivace = moveVivaceVersion(c)
	in.BootTarget = in.BootDefault == moveTargetID || c.ok("test -e "+moveTargets+"/"+moveTargetID)
	// in step with the Move's start: Schwung Manager runs it, and starts it again with the Move
	in.Synced = in.Service == "running" || in.Service == "starting" || in.Service == "restarting"
	// Schwung's boot selector (docs/BOOT_TARGETS.md there: "check that the boot selector is present before you
	// register"): a Schwung from before it never runs a boot target, so Pung Sync would never start
	in.BootSelect = c.ok("test -f " + moveSchwung + "/bin/boot-select || grep -q 'Boot selector' /opt/move/Move")
	// and active: an Ableton update puts its own /opt/move/Move back (the selector's banner gone) while everything on
	// /data stays, so Schwung is off until its installer repairs it (the review of 2026-12-09, I4)
	in.SchwungActive = c.ok("grep -q 'Boot selector' /opt/move/Move")
	// what the Move starts into now, by its name in the picker (a player's own choice: Movy, a standalone tool)
	if in.BootDefault != "" && !in.Synced {
		if out, err := c.run(fmt.Sprintf(`sed -n 's/.*"name"[ \t]*:[ \t]*"\([^"]*\)".*/\1/p' %s/%s/boot.json 2>/dev/null | head -n 1`, moveTargets, shellQuote(in.BootDefault))); err == nil {
			in.BootName = strings.TrimSpace(out)
		}
	}
	return in
}

// put: a file onto the Move, as ableton (no scp needed: the bytes go through a shell)
func (c *client) put(data []byte, remote string, mode string) error {
	cmd := fmt.Sprintf("mkdir -p %s && cat > %s && chmod %s %s", shellQuote(remote[:strings.LastIndex(remote, "/")]), shellQuote(remote), mode, shellQuote(remote))
	return c.stream(cmd, bytes.NewReader(data))
}

// installMove: the payload onto the Move, and its service switched on in Schwung Manager (Schwung 1.10 on). Nothing
// of the Move's own software is restarted.
func installMove() {
	st.set(func() {
		st.Phase, st.Error, st.ErrorWhy, st.Steps, st.Did, st.DLDone, st.DLTotal = "installing", "", "", nil, nil, 0, 0
		st.Removed, st.Removing = false, false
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
	if !in.SchwungActive {
		fail("schwung-off", "Schwung is not active on this Move: an Ableton update turns it off until Schwung's installer repairs it. Run Schwung's installer, then this one again.")
		return
	}
	if !in.Services {
		fail("schwung-old", "Pung Sync runs as a background service of Schwung's, which Schwung has from 1.10 on; this Move has Schwung "+in.Schwung+". Update Schwung (its own update), then run this installer again.")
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
	// a fresh install where Pung Sync's folder outlived it (Schwung uninstalled and installed again takes the tool and
	// every instrument's files with it): what it remembers as removed by the player was removed by that, and comes
	// back from the player's other Pungs (the review of 2026-12-09, I8)
	fresh0 := !c.ok("test -x " + moveToolDir + "/pung")
	// every file beside its place first (.new), then all moved in: an interrupted copy never leaves a half script (the
	// boot entry of before stays in the package, starting Schwung alone, for a registry that still names it: the review, I7)
	files := []struct{ name, mode string }{{"pung", "755"}, {"module.json", "644"}, {"ui.js", "644"}, {"service.sh", "755"}, {"boot-entry.sh", "755"}}
	var moves []string
	for _, f := range files {
		data, err := os.ReadFile(filepath.Join(fresh, f.name))
		if err != nil {
			fail("download", "The package for the Move lacks "+f.name)
			return
		}
		remote := moveToolDir + "/" + f.name
		if err := c.put(data, remote+".new", f.mode); err != nil {
			fail("copy", "Pung could not be copied onto the Move: "+err.Error())
			return
		}
		moves = append(moves, fmt.Sprintf("mv %s %s", shellQuote(remote+".new"), shellQuote(remote)))
	}
	// the instruments' pictures (the package's screens/): without them every faceplate on the Move's page is a black
	// box (the review, I5)
	if fi, err := os.Stat(filepath.Join(fresh, "screens")); err == nil && fi.IsDir() {
		st.say("Putting the instruments' pictures on your Move")
		pr, pw := io.Pipe()
		go func() { pw.CloseWithError(tarDir(pw, filepath.Join(fresh, "screens"))) }()
		if err := c.stream(fmt.Sprintf("rm -rf %[1]s/screens.new && mkdir -p %[1]s/screens.new && tar -x -C %[1]s/screens.new", moveToolDir), pr); err != nil {
			fail("copy", "The instruments' pictures could not be copied onto the Move: "+err.Error())
			return
		}
		moves = append(moves, fmt.Sprintf("rm -rf %[1]s/screens && mv %[1]s/screens.new %[1]s/screens", moveToolDir))
	}
	moves = append(moves, fmt.Sprintf("mkdir -p %s %s/peer", moveDataDir, moveDataDir))
	if fresh0 {
		moves = append(moves, "rm -f "+moveDataDir+"/peer/known.json")
	}
	if _, err := c.run(strings.Join(moves, " && ")); err != nil {
		fail("copy", "Pung could not be put in place: "+err.Error())
		return
	}
	rememberMoveID(c, addr)
	// the service: switched on in Schwung Manager, which starts it now and with every start of the Move, as ableton,
	// off the audio core, and starts it again if it ends (Schwung docs/MODULES.md, "Enabling it from your own
	// installer"). One that runs already is started again, so that the program just put there is the one running.
	// Its first start takes the boot target of before away (service.sh). The Move's own software is not restarted.
	st.say("Switching Pung Sync on as a background service of Schwung's")
	action := "enable"
	if in.Synced {
		action = "restart"
	}
	if err := moveServiceDo(c, action); err != nil {
		// (a service its player had switched off is switched on by the install they just asked for)
		if action == "restart" && moveServiceDo(c, "enable") == nil {
			err = nil
		}
		if err != nil {
			fail("service", "Schwung Manager did not switch Pung Sync's service on: "+err.Error()+". Open Schwung Manager (your Move's address, port 7700), Modules, Pung Sync, and press Enable.")
			return
		}
	}
	st.say("Waiting for Pung Sync to come up")
	up := false
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(2 * time.Second)
		state, _ := moveService(c)
		// a Pung that started since (its uptime says so), run by Schwung Manager: one from before the install would
		// answer just as well
		fresh := c.ok(fmt.Sprintf(`wget -q -T 2 -O- http://127.0.0.1:%d/api/system | python3 -c 'import json,sys; d=json.load(sys.stdin); sys.exit(0 if d.get("kind")=="move" and d.get("pung",{}).get("uptime_s",999) < 120 else 1)'`, movePort))
		if state == "running" && fresh {
			up = true
			break
		}
		if state == "failed" {
			break
		}
	}
	if !up {
		fail("start", "Pung Sync was put on the Move but did not come up within a minute and a half. Schwung Manager (your Move's address, port 7700) shows why under Modules, Pung Sync: its service and the last lines of its log.")
		return
	}
	in = inspectMove(c, addr)
	if in.BootTarget {
		fail("boot", "Pung Sync runs, but the boot target of before (\"Schwung + Pung Sync\") is still on the Move. Restart the Move's service in Schwung Manager (Modules, Pung Sync, Restart), then look at the Move again.")
		return
	}
	st.say("Pung Sync " + in.Pung + " runs on your Move, beside Schwung " + in.Schwung)
	st.set(func() {
		for i := range st.Steps {
			st.Steps[i].State = "done"
		}
		st.Move, st.Phase, st.Did = &in, "done", []string{"pung"}
	})
}

// removeMove: Pung Sync taken off the Move, the way it went on, backwards: its service switched off in Schwung
// Manager (which stops it), the tool removed, and the service's record there forgotten. A Move that still has the
// boot target of before (a Pung Sync up to 0.15.0) gets its start handed back and the target removed. The Move's own
// software is not restarted: Pung Sync is a process beside it. Nothing of Schwung's is touched (its presets and its instruments' folders stay, the
// files the sync brought among them), and Pung Sync's own folder (its identity, its log) stays for a later
// install, as a Mac's Pung keeps its folder. The owner, 2026-12-09: the guide and its questions promise it.
func removeMove() {
	st.set(func() {
		st.Phase, st.Error, st.ErrorWhy, st.Steps, st.Did, st.DLDone, st.DLTotal, st.Removed = "installing", "", "", nil, nil, 0, 0, false
		st.Removing = true
	})
	fail := func(why, msg string) {
		st.fail(why, msg)
		st.set(func() { st.Phase = "failed" }) // (Removing stays: the page's Try again removes again)
	}
	sg, addr := st.signer, st.addr()
	c, err := dial(addr, "ableton", sg)
	if err != nil {
		fail("unreachable", "The Move stopped answering: "+err.Error())
		return
	}
	defer c.Close()
	st.say("Stopping Pung Sync")
	// its service switched off: Schwung Manager stops it (a TERM, then ten seconds) and no longer starts it. Where there
	// is no such service (a Schwung before 1.10 with the boot target of before), and for whatever is left: a TERM
	// first, it files what it holds; what is left after ten seconds is ended
	if _, has := moveService(c); has {
		moveServiceDo(c, "disable") //nolint:errcheck // (none to switch off answers an error: the stop below is the check)
	}
	c.run("pkill -TERM -x pung 2>/dev/null; for i in 1 2 3 4 5 6 7 8 9 10; do pidof pung >/dev/null || exit 0; sleep 1; done; pkill -KILL -x pung 2>/dev/null; true") //nolint:errcheck
	if c.ok("pidof pung") {
		fail("stop", "Pung Sync did not stop on the Move. Restart the Move and try again.")
		return
	}
	st.say("Handing the Move's start back")
	// only where the default is ours (a player who chose another target since keeps that choice): back to what it was
	// before Pung Sync where that is still there, else Schwung, else stock
	cmd := fmt.Sprintf(`d=%[1]s/default; b=$(head -n 1 %[3]s/boot-before 2>/dev/null); if [ "$(head -n 1 $d 2>/dev/null)" = %[2]s ]; then if [ -n "$b" ] && [ -f "%[1]s/$b/boot.json" ]; then printf %%s "$b" > $d; elif [ -f %[1]s/schwung/boot.json ]; then printf schwung > $d; else printf stock > $d; fi; fi`,
		moveTargets, shellQuote(moveTargetID), moveDataDir)
	if _, err := c.run(cmd); err != nil {
		fail("boot", "The Move's start could not be handed back to Schwung: "+err.Error())
		return
	}
	st.say("Removing Pung Sync and its folder")
	// its folder too: its identity and its place in the account (a Move that is removed, or sold, and gets Pung Sync
	// again is a new deployment that joins by its player's sign-in, never the old account by itself: the review, I6)
	if _, err := c.run(fmt.Sprintf("rm -rf %s %s %s", shellQuote(moveTargets+"/"+moveTargetID), shellQuote(moveToolDir), shellQuote(moveDataDir))); err != nil {
		fail("remove", "Pung Sync could not be removed: "+err.Error())
		return
	}
	// the module is gone from the disk: Schwung Manager forgets the service's record at this (its Disable does that
	// for a module that is gone)
	if _, has := moveService(c); has {
		moveServiceDo(c, "disable") //nolint:errcheck
	}
	if c.ok("pidof pung") {
		fail("stop", "Pung Sync was removed, but a Pung still runs on the Move. Restart the Move.")
		return
	}
	in := inspectMove(c, addr)
	st.set(func() {
		st.Move, st.Phase, st.Steps, st.Removed, st.Removing, st.Did = &in, "ready", nil, true, false, nil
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

// tarDir: a folder as a tar stream (its files and folders, relative names), for a Move's BusyBox tar to unpack
func tarDir(w io.Writer, dir string) error {
	tw := tar.NewWriter(w)
	err := filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil || rel == "." {
			return err
		}
		if !fi.IsDir() && !fi.Mode().IsRegular() {
			return nil
		}
		h, err := tar.FileInfoHeader(fi, "")
		if err != nil {
			return err
		}
		h.Name = filepath.ToSlash(rel)
		h.Uid, h.Gid, h.Uname, h.Gname = 0, 0, "", ""
		if fi.IsDir() {
			h.Name += "/"
			h.Mode = 0o755
		} else {
			h.Mode = 0o644
		}
		if err := tw.WriteHeader(h); err != nil {
			return err
		}
		if fi.IsDir() {
			return nil
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(tw, f)
		return err
	})
	if err != nil {
		return err
	}
	return tw.Close()
}
