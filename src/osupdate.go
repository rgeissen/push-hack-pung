package main

// Before an Ableton update (optional, recommended). Push Hack's display hook
// lives inside the Push's own software (LD_PRELOAD in /etc/init.d/push3), and
// Push Hack's documentation records an update that froze with it active, at
// 6 %, needing a hard power-off. So a player may get the Push ready first:
// Push Display's own service script takes the hook out and restarts the Push's
// software without it (its stop; the contract lives there, it is not done
// again here). The Set is saved first, always (saveSetScript), and Live's
// question whether to recover the Set is answered
// Yes. Updating without this works as well (tried on the owner's Push,
// 2026-12-02: 13.0b25 -> 13.0b29, prepared); afterwards the Pung Installer
// switches Push Hack and Pung back on (installer/reactivate.go).
//
// Nothing here knows when an update comes: the only early sign is asking
// Ableton's update server, which Push Hack decided against and Pung does not
// do (the owner's decision, 2026-12-02). The player presses it.

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// (variables: the tests point them at stand-ins)
var (
	push3Init      = "/etc/init.d/push3"
	displayService = "/etc/init.d/push-hack-push-display"
	// answerLive: after the Push's software restarted, Live's recovery
	// question answered Yes and Live waited for; true when Live answers
	// saveSet: the Set saved before the restart (saveSetScript); what it said
	saveSet = func() string {
		out, err := exec.Command("sh", "-c", saveSetScript).CombinedOutput()
		if err != nil {
			return "save: " + err.Error()
		}
		return strings.TrimSpace(string(out))
	}
	answerLive = func() bool {
		out, err := exec.Command("sh", "-c", answerRecoveryScript).Output()
		return err == nil && strings.Contains(string(out), "live ready")
	}
)

type osUpdate struct {
	mu   sync.Mutex
	busy string // "ready" | "back": what is under way
	err  string
	live bool // Live answered after the last change
}

var osu osUpdate

// hooked: the display hook is in the Push's start-up script
func hooked() bool {
	b, err := os.ReadFile(push3Init)
	return err == nil && strings.Contains(string(b), "push_hook")
}

func (o *osUpdate) status() map[string]any {
	o.mu.Lock()
	defer o.mu.Unlock()
	_, err := os.Stat(displayService)
	return map[string]any{"push": !onComputer && err == nil, "ready": !hooked(), "busy": o.busy, "error": o.err, "live": o.live}
}

// change: the hook out (ready) or back in, then Live's question answered
func (o *osUpdate) change(ready bool) {
	what, arg := "back", "start"
	if ready {
		what, arg = "ready", "stop"
	}
	o.mu.Lock()
	if o.busy != "" {
		o.mu.Unlock()
		return
	}
	release, holder := holdLive("os-update", map[bool]string{true: "Getting the Push ready for an update", false: "Switching the display back on"}[ready], 60*time.Second, 8*time.Minute, false)
	if holder != nil {
		o.err = holder.waitsFor()
		o.mu.Unlock()
		return
	}
	o.busy, o.err = what, ""
	o.mu.Unlock()
	go func() {
		defer release()
		// the Set first, always: Live restarts with the hook's change; nothing restarts where it could not be saved
		said := saveSet()
		log.Printf("os update: %s", said)
		if !saveOK(said) {
			o.mu.Lock()
			o.busy, o.err = "", "Your Set could not be saved first ("+strings.TrimPrefix(said, "save: ")+"): nothing was changed. Save it on the Push and press again."
			o.mu.Unlock()
			endLive("os-update", o.err, true)
			return
		}
		stepLive("os-update", 1)
		out, err := exec.Command(displayService, arg).CombinedOutput()
		live := false
		why := ""
		switch {
		case err != nil:
			why = "Push Display's service did not answer: " + strings.TrimSpace(string(out))
		case ready == hooked():
			why = "the Push's start-up script did not change"
		default:
			stepLive("os-update", 2)
			if live = answerLive(); !live {
				why = "Live did not come back by itself: look at the Push's screen"
			}
		}
		o.mu.Lock()
		o.busy, o.err, o.live = "", why, live
		o.mu.Unlock()
		done := map[bool]string{true: "The Push is ready for an Ableton update, and Live is back with your Set", false: "The display is back, and Live with your Set"}[ready]
		endLive("os-update", map[bool]string{true: done, false: why}[why == ""], why != "")
		log.Printf("os update: %s (%s)%s", map[bool]string{true: "the Push is ready for an Ableton update: the display hook is out", false: "the display hook is back"}[ready], arg, map[bool]string{true: "", false: "; " + why}[why == ""])
	}()
}

// GET /api/push/os-update: how it stands; POST {"ready": true|false}: the
// hook out, or back in
func (h *Host) osUpdateRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/push/os-update", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, osu.status())
	})
	mux.HandleFunc("POST /api/push/os-update", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Ready *bool `json:"ready"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body) != nil || body.Ready == nil {
			fail(w, 400, `body: {"ready": true|false}`)
			return
		}
		if s := osu.status(); s["push"] != true {
			fail(w, 409, "this is not a Push with Push Hack's display hook")
			return
		}
		osu.change(*body.Ready)
		writeJSON(w, 202, osu.status())
	})
}

// saveSetScript: the Set saved before Live restarts, as a hand would: Push's
// own Save (CC 82 to Push3's input), after the surface is Live's (Pung's view
// holds the buttons back while it has it). An untitled Set gets a name of
// Push's own in /data/Music/Ableton/Sets, a named one is written over, an
// unchanged one is not written at all (seen on the owner's Push, 2026-12-02).
// Prints "saved <file>", or why nothing was. Run before every restart of
// Live Pung makes (this card; an Apply, before core's restart-live.sh, which
// saves nothing); the SAME script is in the Pung Installer
// (installer/reactivate.go; TestTheSetIsSavedTheSameEverywhere).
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

// answerRecoveryScript: Live asks whether to recover the Set after the Push's
// software restarted; Yes (CC 27 to Push3's own input, as restart-live.sh
// answers it), then Live is waited for through the PushHack Remote Script.
// Prints "live ready". The same script is in the Pung Installer
// (installer/reactivate.go): change both.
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

// saveOK: what saveSet said lets Live restart: the Set written, or nothing to write (no change since it was saved, a
// Set kept outside Live's Sets folder, which Push's Save writes where it stands), or no Live running (nothing to lose).
// Anything else (the save could not be sent at all) holds the restart (the review of 2026-12-09, P11)
func saveOK(said string) bool {
	return strings.HasPrefix(said, "saved ") || strings.Contains(said, "nothing written") || strings.Contains(said, "no input port")
}
