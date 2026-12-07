package main

// vst3.go: Live's VST3 scanning on the Push, looked at and turned on.
//
// On a factory-reset Push, Live's switch for VST3 plugins is off, and Live
// then never loads Pung.vst3: a Pung device from its rack says "has no
// parameters" and stays silent, and Pung's page says "No device" (a player on
// Discord, Tom, 2026-12-06, after a fresh install; reproduced the same day).
// Nothing in the installer looked at it. Push Hack's push-manager has the
// switch (GET and POST :7701/api/vst3): it stops the Push's software, writes
// the flag into Live's preferences and starts it again, and Live scans.
//
// So the Done screen's restart step turns it on where it is off (the restart
// it makes is the one Live needed anyway), and "Switch Pung back on" does the
// same. The Set is saved first (saveSetScript) and Live's question whether
// to recover it is answered Yes (answerRecoveryScript), as around every other
// restart of the Push's software the installer makes. Pung's own page offers
// the same (src/vst3scan.go).

import (
	"errors"
	"strings"
	"time"
)

// vst3StateScript: push-manager's word on it: on, off or unknown
const vst3StateScript = `python3 -c 'import json,urllib.request; print(json.load(urllib.request.urlopen("http://127.0.0.1:7701/api/vst3", timeout=3)).get("state",""))' 2>/dev/null`

func vst3State(run func(string) (string, error)) string {
	out, err := run(vst3StateScript)
	if s := strings.TrimSpace(out); err == nil && (s == "on" || s == "off") {
		return s
	}
	return "unknown"
}

// vst3OnScript: push-manager asked to turn it on, and waited for until its
// restart of the Push's software is through. Prints "on", "unchanged" (it was
// on already: nothing restarted) or "failed <why>".
const vst3OnScript = `python3 - <<'PY'
# vst3-on
import json, time, urllib.request
U = "http://127.0.0.1:7701/api/vst3"
try:
    req = urllib.request.Request(U, data=b'{"enabled": true}', headers={"Content-Type": "application/json"}, method="POST")
    r = json.load(urllib.request.urlopen(req, timeout=10))
except Exception as e:
    print("failed push-manager did not take it: %s" % e); raise SystemExit
if not r.get("restarting"):
    print("unchanged"); raise SystemExit
time.sleep(1)  # (it starts half a second after it answers)
for _ in range(180):
    try:
        s = json.load(urllib.request.urlopen(U, timeout=3))
        if not s.get("busy"):
            print("on" if s.get("state") == "on" else "failed push-manager left it %s %s" % (s.get("state"), s.get("error") or "")); break
    except Exception:
        pass  # (push-manager busy restarting things: look again)
    time.sleep(1)
else:
    print("failed push-manager did not finish within three minutes")
PY`

// errVst3Unchanged: it was on already, so nothing restarted
var errVst3Unchanged = errors.New("VST3 scanning was on already")

// vst3On: the Set saved, VST3 scanning turned on (the Push's software and
// Live restart), Live's question answered and Live waited for
func vst3On(run func(string) (string, error), phase func(string)) error {
	phase("Saving your Set")
	out, _ := run(saveSetScript)
	note("vst3: %s", strings.TrimSpace(out))
	phase("Turning on VST3 scanning: the Push's software restarts")
	out, err := run(vst3OnScript)
	out = strings.TrimSpace(out)
	note("vst3: %s", out)
	switch {
	case err != nil:
		return err
	case out == "unchanged":
		return errVst3Unchanged
	case out != "on":
		return errors.New(strings.TrimSpace(strings.TrimPrefix(out, "failed")))
	}
	phase("Live is restarting and opens your Set again")
	out, err = run(answerRecoveryScript)
	if err != nil || !strings.Contains(out, "live ready") {
		return errors.New("Live did not come back by itself: look at the Push's screen")
	}
	return nil
}

// liveStep: the Done screen's last step on a Push. VST3 scanning off: turned
// on, which restarts Live (Pung's devices with it); else Live restarted
// Pung's way (restart-live-after-start) and waited for.
func liveStep(run func(string) (string, error), ud string, port int, vst3 string, phase func(string)) error {
	if vst3 == "off" {
		if err := vst3On(run, phase); err != errVst3Unchanged {
			return err
		}
	}
	if err := restartLiveRun(run, ud); err != nil {
		return err
	}
	return liveBack(run, port, 6*time.Minute, phase) // (up to five minutes on a Push, the page says: the owner's took three, 2026-12-07)
}
