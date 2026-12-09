package main

// reactivate.go: Push Hack and Pung switched back on after an Ableton update.
//
// An update writes the Push's other system partition and starts from it, so
// everything in /etc is new: the hacks' start-up scripts and their links, Push
// Display's line in /etc/init.d/push3, the Push's SSH host keys. Everything on
// /data survives: the hacks, Pung, its data, the plugin, the Remote Script,
// root's SSH key (/data/settings/ssh). Tried on the owner's Push, 2026-12-02,
// Live 13.0b25 -> 13.0b29 (CLAUDE.md, "Pung and an Ableton update").
//
// So nothing is downloaded: every hack whose folder is on /data and whose
// start-up script is missing gets one again, as it was installed (the
// catalog's service script; Push Display's own, kept in this installer), Push
// Hack first and Push Display last: its start puts the hook into the new
// push3 and restarts the Push's software, Live with it; the Set is saved just
// before (saveSetScript). Live then asks to
// recover the Set, and the answer is Yes, as Pung's restart-live.sh gives it.

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/crypto/ssh"
)

//go:embed pushdisplay.initd
var pushDisplayInitd string

// dormantHacks: the hacks whose folder is on the Push and whose start-up
// script is not (an Ableton update took it)
func dormantHacks(root *client, ph string) []string {
	out, err := root.run(`cd ` + shellQuote(ph+"/hacks") + ` 2>/dev/null && for d in */; do id="${d%/}"; [ -f "$id/hack.json" ] && [ ! -e "/etc/init.d/push-hack-$id" ] && echo "$id"; done; true`)
	if err != nil {
		return nil
	}
	var ids []string
	for _, l := range strings.Split(out, "\n") {
		if id := strings.TrimSpace(l); id != "" && !strings.ContainsAny(id, `/\ '"$`) {
			ids = append(ids, id)
		}
	}
	return reactivationOrder(ids)
}

// reactivationOrder: Push Hack's manager and catalog first, its display last
// (it restarts the Push's software), everything else between
func reactivationOrder(ids []string) []string {
	rank := func(id string) int {
		switch id {
		case "push-manager":
			return 0
		case "push-catalog":
			return 1
		case "push-display":
			return 3
		}
		return 2
	}
	out := append([]string(nil), ids...)
	sort.SliceStable(out, func(i, j int) bool {
		if rank(out[i]) != rank(out[j]) {
			return rank(out[i]) < rank(out[j])
		}
		return out[i] < out[j]
	})
	return out
}

var hackLabels = map[string]string{"push-manager": "Push Manager", "push-catalog": "Push Hack Catalog", "push-display": "Push Display",
	"pung": "Pung"}

func hackLabel(id string) string {
	if l, ok := hackLabels[id]; ok {
		return l
	}
	return id
}

// reactivate: every dormant hack's start-up script back, started
func reactivate() {
	st.set(func() {
		st.Phase, st.Error, st.ErrorWhy, st.Steps, st.Did, st.DLDone, st.DLTotal = "installing", "", "", nil, nil, 0, 0
	})
	sg, addr := st.signer, st.addr()
	root, err := dial(addr, "root", sg)
	if err != nil {
		st.fail("unreachable", "The Push stopped answering: "+err.Error())
		st.set(func() { st.Phase = "failed" })
		return
	}
	defer root.Close()
	ud := userDataDir(root)
	ph := ud + "/push-hack"
	ids := dormantHacks(root, ph)
	if len(ids) == 0 {
		st.fail("nothing", "Everything on this Push is switched on already.")
		st.set(func() { st.Phase = "failed" })
		return
	}
	for _, id := range ids {
		if id == "push-display" {
			// the Set first, always: Push Display's start restarts Live
			st.say("Saving your Set")
			out, _ := root.run(saveSetScript)
			note("reactivate: %s", strings.TrimSpace(out))
			st.say("Push Display, and Live restarts once with it")
		} else {
			st.say("Switching " + hackLabel(id) + " back on")
		}
		dir := ph + "/hacks/" + id
		svc := "push-hack-" + id
		var script string
		if id == "push-display" {
			script = pushDisplayInitd
			for k, v := range map[string]string{"{{HACK_ID}}": id, "{{SVC_NAME}}": svc, "{{HACK_DIR}}": dir, "{{LOG_DIR}}": ph + "/logs", "{{PORT}}": ""} {
				script = strings.ReplaceAll(script, k, v)
			}
		} else {
			bin, err := root.run(fmt.Sprintf(`python3 -c 'import json,sys; print(json.load(open(sys.argv[1])).get("binary") or "")' %s`, shellQuote(dir+"/hack.json")))
			bin = strings.TrimSpace(bin)
			if err != nil || bin == "" || strings.ContainsAny(bin, `/\ '"$`) {
				st.fail("hack", hackLabel(id)+": its hack.json names no program, so it stays off")
				continue
			}
			script = initScript(svc, id, dir, bin, ph+"/logs/"+id+".log")
		}
		if err := enableService(root, svc, []byte(script)); err != nil {
			st.fail("hack", hackLabel(id)+" could not be switched on: "+err.Error())
			st.set(func() { st.Phase = "failed" })
			return
		}
	}
	live := true
	if contains(ids, "push-display") {
		st.say("Live comes back with your Set")
		out, err := root.run(answerRecoveryScript)
		live = err == nil && strings.Contains(out, "live ready")
	}
	// Live's VST3 scanning off (a Push reset to its factory state on the way): Live would load no
	// Pung device, so it is turned on here too, and Live restarts once more (vst3.go)
	if vst3State(root.run) == "off" {
		st.say("Turning on VST3 scanning, so Live loads Pung's devices: Live restarts once more")
		if err := vst3On(root.run, func(string) {}); err != nil && err != errVst3Unchanged {
			st.fail("vst3", "VST3 scanning could not be turned on: "+err.Error())
			live = false
		} else {
			live = true
		}
	}
	rememberPushID(root, addr)
	in := inspect(root, addr)
	st.set(func() {
		for i := range st.Steps {
			if st.Steps[i].State == "doing" {
				st.Steps[i].State = "done"
			}
		}
		st.Push, st.Phase, st.Did, st.LiveReady = &in, "done", []string{"reactivated"}, live
	})
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// saveSetScript: the Set saved before Live restarts, as a hand would: Push's
// own Save (CC 82 to Push3's input), after the surface is Live's (Pung's view
// holds the buttons back while it has it). An untitled Set gets a name of
// Push's own in /data/Music/Ableton/Sets, a named one is written over, an
// unchanged one is not written at all (seen on the owner's Push, 2026-12-02).
// Prints "saved <file>", or why nothing was. The SAME script is in Pung
// (src/osupdate.go; TestTheSetIsSavedTheSameEverywhere).
const saveSetScript = `python3 - <<'PY'
# save-the-set (begin)
import os, struct, subprocess, time, urllib.request
try:
    urllib.request.urlopen(urllib.request.Request("http://127.0.0.1:7701/api/surface/leave", data=b'{"app":"pung","to":"live"}', headers={"Content-Type": "application/json"}, method="POST"), timeout=3).read()
    time.sleep(1)
except Exception:
    pass
try:
    out = subprocess.run(["aconnect", "-l"], capture_output=True, text=True).stdout
except OSError:
    out = ""
port, c = "", ""
for line in out.splitlines():
    if line.startswith("client ") and "RtMidi Input Client" in line: c = line.split()[1].rstrip(":")
    elif "Ableton Internal Input" in line and c: port = c + ":0"; break
if not port:
    print("save: Live has no input port (not running?)"); raise SystemExit
t0 = time.time() - 1
t = bytes([0x00,0xB0,82,127, 0x10,0xB0,82,0, 0x00,0xFF,0x2F,0x00])
p = "/tmp/pung-save.mid"
open(p, "wb").write(b"MThd" + struct.pack(">IHHH", 6, 0, 1, 96) + b"MTrk" + struct.pack(">I", len(t)) + t)
subprocess.run(["aplaymidi", "-p", port, p])
def written():
    for root, dirs, files in os.walk("/data/Music/Ableton/Sets"):
        for f in files:
            if f.endswith(".als") and os.path.getmtime(os.path.join(root, f)) > t0: return os.path.join(root, f)
for _ in range(16):
    time.sleep(0.5)
    w = written()
    if w:
        print("saved " + w); time.sleep(1); break
else:
    print("save: nothing written (no change since the Set was last saved)")
# save-the-set (end)
PY`

// answerRecoveryScript: after Push Display restarted the Push's software, Live
// asks whether to recover the Set; Yes (CC 27 to Push3's own input, as
// restart-live.sh answers it), then wait for Live through the PushHack Remote
// Script. Prints "live ready" once Live answers there. The same script is in
// Pung (src/osupdate.go): change both.
const answerRecoveryScript = `python3 - <<'PY'
import glob, os, socket, struct, subprocess, time
start = time.strftime("%Y-%m-%dT%H:%M:%S", time.gmtime(time.time() - 20))
def up():
    try:
        socket.create_connection(("127.0.0.1", 7704), timeout=1).close(); return True
    except OSError:
        return False
def asked():
    # Live's questions since the restart: "Live unexpectedly quit ..." and,
    # when the restart came while Live was still recovering, "While recovering
    # your work, Live crashed again ..." (seen 2026-12-02); Yes to each
    logs = sorted(glob.glob("/data/.config/Ableton/Live */Log.txt"), key=os.path.getmtime)
    if not logs: return 0
    n = 0
    with open(logs[-1], "rb") as f:
        f.seek(max(0, os.path.getsize(logs[-1]) - 65536))
        for line in f.read().decode("utf-8", "replace").splitlines():
            if "Message Box:" in line and "recover your work?" in line and line[:19] >= start: n += 1
    return n
def yes():
    out = subprocess.run(["aconnect", "-l"], capture_output=True, text=True).stdout
    port, c = "", ""
    for line in out.splitlines():
        if line.startswith("client ") and "RtMidi Input Client" in line: c = line.split()[1].rstrip(":")
        elif "Ableton Internal Input" in line and c: port = c + ":0"; break
    if not port: return False
    t = bytes([0x00,0xB0,27,127, 0x10,0xB0,27,0, 0x00,0xFF,0x2F,0x00])
    p = "/tmp/pung-yes.mid"
    open(p, "wb").write(b"MThd" + struct.pack(">IHHH", 6, 0, 1, 96) + b"MTrk" + struct.pack(">I", len(t)) + t)
    return subprocess.run(["aplaymidi", "-p", port, p]).returncode == 0
time.sleep(5)  # (the Push's software has just restarted)
said = 0
for _ in range(150):
    if up(): print("live ready"); break
    if said < min(asked(), 2):  # (a third question is a Set that crashes Live: a person decides)
        time.sleep(1)  # the box is drawn just after it is logged
        if yes(): said += 1; print("answered yes")
        else: print("no input port")
    time.sleep(1)
PY`

// ---- the same Push after an update -------------------------------------------------------------
//
// An update gives the Push new SSH host keys, so a Push this computer knew
// answered "with another identity", and the installer asked the player to
// forget it as if it might be another machine. A word of the installer's own,
// kept on the Push where only root reads it (/data survives an update),
// tells the two apart: the same word, the same Push.

const pushIDPath = "/data/push-hack/.pung-installer-id"

func pushIDsPath() string { return filepath.Join(filepath.Dir(knownHostsPath()), "known_push_ids") }

func knownPushID(addr string) string {
	b, _ := os.ReadFile(pushIDsPath())
	for _, line := range strings.Split(string(b), "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[0] == addr {
			return f[1]
		}
	}
	return ""
}

// rememberPushID: the Push's word (made once), kept here beside its address
func rememberPushID(root *client, addr string) {
	id, _ := root.run("cat " + pushIDPath + " 2>/dev/null")
	id = strings.TrimSpace(id)
	if len(id) != 64 {
		id = newWord()
		if id == "" {
			return
		}
		if _, err := root.run(fmt.Sprintf("umask 077; mkdir -p /data/push-hack && printf %%s %s > %s && chmod 600 %s", id, pushIDPath, pushIDPath)); err != nil {
			return
		}
	}
	keepWord(addr, id)
}

// newWord: a word without meaning, 64 hex characters ("": no randomness)
func newWord() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	return hex.EncodeToString(b)
}

// keepWord: the word for this address, beside the others this computer keeps
func keepWord(addr, id string) {
	p := pushIDsPath()
	b, _ := os.ReadFile(p)
	var keep []string
	for _, line := range strings.Split(string(b), "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[0] != addr {
			keep = append(keep, line)
		}
	}
	keep = append(keep, addr+" "+id)
	_ = os.MkdirAll(filepath.Dir(p), 0o700)
	_ = os.WriteFile(p, []byte(strings.Join(keep, "\n")+"\n"), 0o600)
}

// sameAfterUpdate: a Push that answers with new host keys, lets this
// computer in with its own key, and holds the word this computer kept for
// it, is the same Push (an Ableton update); its new host key is kept from now
// on. Without a word kept (installed before this installer), false.
func sameAfterUpdate(addr string, sg ssh.Signer) (*client, bool) {
	return sameAfterUpdateAs(addr, sg, "root", pushIDPath)
}

// sameAfterUpdateAs: as sameAfterUpdate, for a machine whose word is at idPath, reached as user (a Move: ableton)
func sameAfterUpdateAs(addr string, sg ssh.Signer, user, idPath string) (*client, bool) {
	want := knownPushID(addr)
	if want == "" {
		return nil, false
	}
	var seen ssh.PublicKey
	cfg := &ssh.ClientConfig{User: user, Auth: []ssh.AuthMethod{ssh.PublicKeys(sg)},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error { seen = key; return nil }, Timeout: dialTimeout}
	c, err := ssh.Dial("tcp", net.JoinHostPort(addr, "22"), cfg)
	if err != nil {
		return nil, false
	}
	cl := &client{c}
	got, err := cl.run("cat " + idPath + " 2>/dev/null")
	if err != nil || strings.TrimSpace(got) != want || seen == nil {
		cl.Close()
		return nil, false
	}
	forgetHost(addr)
	_ = hostKeyCallback(addr)("", nil, seen) // (kept as this Push's key from now on)
	return cl, true
}
