#!/usr/bin/env python3
"""android/device-check.py [--again] [id ...]: every instrument of the app played on a connected Android device.

The debug build must be on it and in front (the door: DebugDoor.kt). For each instrument, on the Rack as a player has it:
a sound is played a chord; an audio effect is put behind Braids, a MIDI effect in front of it, and the chain is played. The
chain's own meter says whether it sounds, so the device may be silent. Then the chain is taken away, made once more and taken
away: that is where a module's leftovers end a process. An app that ended is started again and its last words are kept.
What Pung's load was while it played is noted too.

  out: build/android/device-check.json   {id: {ok, kind, why, meter, share, worst_us}}; what is ok there is not played again
"""
import json, os, subprocess, sys, time, urllib.error, urllib.request

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
ADB = os.path.join(ROOT, "build/tools/android-sdk/platform-tools/adb")
OUT = os.environ.get("PUNG_CHECK_OUT") or os.path.join(ROOT, "build/android/device-check.json")
PORT = os.environ.get("PUNG_CHECK_PORT", "7871")  # (another Pung on this computer may have it)
os.environ.setdefault("ADB_LIBUSB", "1")  # (a Mac's own way to USB does not see every device)
APP = "live.pung.android"


def adb(*a):
    return subprocess.run([ADB, *a], capture_output=True, text=True, errors="replace").stdout.strip()


def ask(method, path, body=None, timeout=20):
    r = urllib.request.Request("http://127.0.0.1:%s" % PORT + path, method=method, data=json.dumps(body).encode() if body is not None else None)
    try:
        with urllib.request.urlopen(r, timeout=timeout) as f:
            return json.load(f)
    except urllib.error.HTTPError as e:
        try:
            return json.load(e)
        except ValueError:
            return {"ok": False, "error": "answer %d" % e.code}


def pid():
    return adb("shell", "pidof", APP)


def up():
    if not pid():
        adb("shell", "am", "start", "-n", APP + "/.MainActivity")
    adb("forward", "tcp:" + PORT, "localabstract:pung-debug")
    for _ in range(60):
        try:
            if ask("GET", "/api/rack", timeout=3).get("playing"):
                return
        except (OSError, ValueError):
            pass
        time.sleep(0.5)
    sys.exit("the app does not answer: is its debug build in front, the device unlocked?")


def chain(cid):
    v = ask("GET", "/api/rack")
    return next((c for c in v["chains"] if c["id"] == cid), None), v


def made(parts):
    """a new chain of these modules; its id"""
    before = {c["id"] for c in ask("GET", "/api/rack")["chains"]}
    r = ask("POST", "/api/rack/chains", {"module": parts[0][0]}, 60)
    if not r.get("ok", True) or r.get("error"):
        raise ValueError(r.get("error") or "not made")
    cid = max(c["id"] for c in ask("GET", "/api/rack")["chains"] if c["id"] not in before)
    for m, kind in parts[1:]:
        r = ask("POST", "/api/rack/chains/%d/devices" % cid, {"module": m, "kind": kind}, 60)
        if not r.get("ok", True) or r.get("error"):
            raise ValueError(r.get("error") or "not made")
    return cid


def play(m):
    parts = {"instrument": [(m["module"], "instrument")], "audio_fx": [("braids", "instrument"), (m["module"], "audio_fx")],
             "midi_fx": [("braids", "instrument"), (m["module"], "midi_fx")]}[m["kind"]]
    cid = made(parts)
    got, share, worst = 0.0, 0.0, 0
    for notes in ((48, 55, 60), (36, 38, 42), (60, 64, 67)):
        for n in notes:
            ask("POST", "/api/rack/note", {"note": n, "velocity": 110, "chain": cid})
        t = time.time()
        while time.time() - t < 0.9:
            c, v = chain(cid)
            got, share, worst = max(got, c["meter"]), max(share, v["load"]["share"]), max(worst, v["load"]["worst_us"])
            time.sleep(0.05)
        for n in notes:
            ask("POST", "/api/rack/note", {"note": n, "velocity": 0, "chain": cid})
        if got > 0.001:
            break
    ask("DELETE", "/api/rack/chains/%d" % cid)
    ask("DELETE", "/api/rack/chains/%d" % made(parts))
    time.sleep(0.15)
    return {"meter": round(got, 4), "share": round(share, 3), "worst_us": worst}


def main():
    argv = sys.argv[1:]
    done = json.load(open(OUT)) if os.path.exists(OUT) and "--again" not in argv else {}
    only = [a for a in argv if not a.startswith("--")]
    up()
    ask("POST", "/api/rack/on", {"on": True})
    for c in ask("GET", "/api/rack")["chains"]:
        if not c["devices"]:
            ask("DELETE", "/api/rack/chains/%d" % c["id"])
    for m in ask("GET", "/api/rack/modules")["modules"]:
        i = m["module"]
        if (only and i not in only) or (not only and done.get(i, {}).get("ok")):
            continue
        was, r = pid(), {"kind": m["kind"]}
        try:
            r.update(play(m))
            r["ok"], r["why"] = r["meter"] > 0.001, "" if r["meter"] > 0.001 else "no sound"
        except Exception as e:  # noqa: BLE001 (whatever went wrong is the answer)
            r.update(ok=False, why="%s: %s" % (type(e).__name__, str(e)[:160]))
        time.sleep(0.1)
        if pid() != was:
            last = [l for l in adb("logcat", "-d", "-b", "crash", "-v", "brief", "-t", "60").splitlines() if any(w in l for w in ("signal", "Abort", "#0", "FATAL"))]
            r.update(ok=False, why="THE APP ENDED: " + " | ".join(l.split("): ", 1)[-1].strip()[:110] for l in last[:7]))
            up()
        done[i] = r
        json.dump(done, open(OUT, "w"), indent=1)
        print("%-18s %-10s %-5s meter %-7s share %-5s worst %-6s %s" % (i, m["kind"], "ok" if r["ok"] else "NOT", r.get("meter", ""), r.get("share", ""), r.get("worst_us", ""), r["why"]), flush=True)
    print("%d of %d sound" % (sum(r["ok"] for r in done.values()), len(done)))


main()
