package main

// Before an Ableton update (optional, recommended). Push Hack's display hook
// lives inside the Push's own software (LD_PRELOAD in /etc/init.d/push3), and
// Push Hack's documentation records an update that froze with it active, at
// 6 %, needing a hard power-off. So a player may get the Push ready first:
// Push Display's own service script takes the hook out and restarts the Push's
// software without it (its stop; the contract lives there, it is not done
// again here), and Live's question whether to recover the Set is answered
// Yes. Updating without this works as well (tried on the owner's Push,
// 2026-12-02: 13.0b25 -> 13.0b29, prepared); afterwards the Pung Installer
// switches Push Hack and Pung back on (installer/reactivate.go).
//
// Nothing here knows when an update comes: the only early sign is asking
// Ableton's update server, which Push Hack decided against and Pung does not
// do (the owner's decision is pending). The player presses it.

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
)

// (variables: the tests point them at stand-ins)
var (
	push3Init      = "/etc/init.d/push3"
	displayService = "/etc/init.d/push-hack-push-display"
	// answerLive: after the Push's software restarted, Live's recovery
	// question answered Yes and Live waited for; true when Live answers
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
	return map[string]any{"push": !onMac && err == nil, "ready": !hooked(), "busy": o.busy, "error": o.err, "live": o.live}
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
	o.busy, o.err = what, ""
	o.mu.Unlock()
	go func() {
		out, err := exec.Command(displayService, arg).CombinedOutput()
		live := false
		why := ""
		switch {
		case err != nil:
			why = "Push Display's service did not answer: " + strings.TrimSpace(string(out))
		case ready == hooked():
			why = "the Push's start-up script did not change"
		default:
			live = answerLive()
		}
		o.mu.Lock()
		o.busy, o.err, o.live = "", why, live
		o.mu.Unlock()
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
    logs = sorted(glob.glob("/data/.config/Ableton/Live */Log.txt"), key=os.path.getmtime)
    if not logs: return False
    with open(logs[-1], "rb") as f:
        f.seek(max(0, os.path.getsize(logs[-1]) - 65536))
        for line in f.read().decode("utf-8", "replace").splitlines():
            if "Live unexpectedly quit" in line and line[:19] >= start: return True
    return False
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
said = False
for _ in range(150):
    if up(): print("live ready"); break
    if not said and asked():
        time.sleep(1)  # the box is drawn just after it is logged
        said = yes(); print("answered yes" if said else "no input port")
    time.sleep(1)
PY`
