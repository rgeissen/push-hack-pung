#!/usr/bin/env python3
"""scripts/emulators-at-once.py <firmware folder> <module id> <how many> [seconds]

Several devices of ONE emulator at once, on a Mac or a PC, the way a Set with several of them asks for them:
each a device of Pung's plugin in a test host of its own (core's playtest), all through one Pung of its own.
One of each was all an emulator ran until 2026-12-08 (a Push's limit: native/<id>/dsp/emu_permit.h,
deployment.go); this is how "as many as the machine has room for" is seen on a machine.

What it says, for every device: whether it sounded, its engine's own process, how long its blocks took, whether
it fell behind (underruns), and what it said if it did not run (Waiting, or the governor's refusal). And at the
end: how many engines ran at once, what one was seen to take here (the governor's own learning,
<data>/emulator-costs.json) and how busy the machine was.

<firmware folder>/<id>/roms is the emulator's firmware, its player's own: copied in for the run and removed
with the run's folder. The Pung it runs is a copy with its own port (7746), data and plugin folder; on a Mac it
is started under a launch agent of its own, as the pack's check is (macos/check-pack.py says why)."""
import json, os, re, shutil, subprocess, sys, tempfile, time, urllib.request

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
WIN = sys.platform == "win32"
PLAT = "windows" if WIN else "macos"
if not WIN and sys.platform != "darwin":
    sys.exit("for a Mac or a PC")
PACK = os.path.join(ROOT, "build", PLAT, "pack")
DIST = os.path.join(ROOT, "build", PLAT, "dist")
PLAYTEST = os.path.join(ROOT, "build", PLAT, "playtest.exe" if WIN else "playtest")
PORT = 7746
BASE = "http://127.0.0.1:%d" % PORT
LABEL = "live.pung.atonce"


def call(path, body=None, timeout=10):
    req = urllib.request.Request(BASE + path, data=None if body is None else json.dumps(body).encode(), headers={"Content-Type": "application/json"})
    return json.load(urllib.request.urlopen(req, timeout=timeout))


def devices():
    d = call("/api/devices")
    return d.get("devices", d) if isinstance(d, dict) else d


def main():
    if len(sys.argv) < 4:
        sys.exit(__doc__)
    roms, mid, many = os.path.abspath(sys.argv[1]), sys.argv[2], int(sys.argv[3])
    secs = int(sys.argv[4]) if len(sys.argv) > 4 else 45
    src = os.path.join(PACK, "modules", "sound_generators", mid)
    if not os.path.isdir(src):
        sys.exit("%s is not built (%s/build-pack.py %s)" % (mid, PLAT, mid))
    if WIN:
        run = tempfile.mkdtemp(prefix="pung-atonce-")
        data = os.path.join(run, "data")
    else:
        run = os.path.join(ROOT, "build", "macos", "atonce")
        data = os.path.expanduser("~/Library/Application Support/PungAtOnce")
        for d in (run, data):
            shutil.rmtree(d, ignore_errors=True)
        os.makedirs(run)
    app = os.path.join(run, "app")
    os.makedirs(app)
    os.makedirs(data, exist_ok=True)
    exe = os.path.join(app, "pung.exe" if WIN else "pung")
    for f in ("pung.exe" if WIN else "pung", "livedevice.so", "libpungpaths.dylib"):
        if os.path.exists(os.path.join(DIST, f)):
            shutil.copy2(os.path.join(DIST, f), os.path.join(app, f))
    shutil.copytree(os.path.join(ROOT, "overrides"), os.path.join(app, "overrides"))
    hj = json.load(open(os.path.join(ROOT, "hack.json")))
    hj["port"] = PORT
    json.dump(hj, open(os.path.join(app, "hack.json"), "w"))
    mods = os.path.join(app, "modules")
    shutil.copytree(os.path.join(DIST, "modules"), mods, symlinks=False)
    dst = os.path.join(mods, "sound_generators", mid)
    shutil.rmtree(dst, ignore_errors=True)
    shutil.copytree(src, dst, symlinks=False, ignore=shutil.ignore_patterns("roms"))
    have = os.path.join(roms, mid)
    for sub in (os.listdir(have) if os.path.isdir(have) else []):
        if os.path.isdir(os.path.join(have, sub)) and not os.path.exists(os.path.join(dst, sub)):
            shutil.copytree(os.path.join(have, sub), os.path.join(dst, sub))
    vst3 = os.path.join(run, "vst3")
    quiet = {"PUNG_PACK_URL": "http://127.0.0.1:9/x", "PUNG_RELEASE_URL": "http://127.0.0.1:9/x", "PUNG_NO_PORTMAP": "1"}
    proc = None
    if WIN:
        env = dict(os.environ, PUNG_NO_SUPERVISOR="1", **quiet)
        proc = subprocess.Popen([exe, "-config", os.path.join(app, "hack.json"), "-modules", mods, "-data", data, "-vst3-dir", vst3, "-presets", "", "-log", os.path.join(run, "pung.log")],
                                env=env, stdout=open(os.path.join(run, "pung.out"), "w"), stderr=subprocess.STDOUT, cwd=app, creationflags=subprocess.CREATE_NO_WINDOW)
        log = os.path.join(run, "pung.out")
    else:
        aenv = dict(os.environ, PUNG_AGENT_LABEL=LABEL, PUNG_AGENT_LOG=run + "/pung.log", PUNG_AGENT_ENV=" ".join("%s=%s" % kv for kv in quiet.items()))
        subprocess.run([exe, "-agent", "remove"], env=aenv, capture_output=True)
        r = subprocess.run([exe, "-agent", "install", "-config", app + "/hack.json", "-data", data, "-vst3-dir", vst3], env=aenv, capture_output=True, text=True)
        if r.returncode != 0:
            sys.exit("the run's Pung could not be started under its agent: " + (r.stderr or r.stdout).strip())
        log = run + "/pung.log"
    hosts = []
    try:
        bundle = os.path.join(vst3, "Pung.vst3")
        places = [os.path.join(bundle, "Contents", "Resources", "classes.json"), os.path.join(vst3, "Pung.classes.json"), os.path.join(vst3, "classes.json")]
        cls = None
        for _ in range(900):
            for cj in places + [os.path.join(vst3, f) for f in (os.listdir(vst3) if os.path.isdir(vst3) else []) if f.endswith(".json")]:
                try:
                    for c in json.load(open(cj)).get("classes", []):
                        if c.get("ref") == mid:
                            cls = c.get("name")
                except Exception:
                    pass
            if cls:
                break
            time.sleep(0.5)
        if not cls:
            sys.exit("the run's Pung never wrote %s's class: %s" % (mid, log))
        print("%s as \"%s\"; this Pung lets %s of one emulator run" % (mid, cls, (call("/api/system").get("deployment") or {}).get("limits", {}).get("each_emulator", "as many as there is room for")), flush=True)
        blocks = str(int((secs + 6 * many + 20) * 345))
        said, seen = {}, {}
        t0 = time.time()
        for i in range(many):
            out = open(os.path.join(run, "host%d.out" % i), "w")
            hosts.append((subprocess.Popen([PLAYTEST, bundle, cls, blocks], stdout=out, stderr=subprocess.STDOUT, **({"creationflags": subprocess.CREATE_NO_WINDOW} if WIN else {})), out))
            end = time.time() + 6
            while time.time() < end:  # (as a Set brings them: one after the other, seconds apart)
                watch(seen, said, t0)
                time.sleep(1)
        end = time.time() + secs
        k = 0
        busy = []
        while time.time() < end:
            k += 1
            for d in devices():
                for note in (48, 55, 60, 64):
                    try:
                        call("/api/devices/%s/note" % d["n"], {"note": note + 12 * (d["n"] % 2), "velocity": 100 if k % 2 else 0})
                    except Exception:
                        pass
            watch(seen, said, t0)
            try:
                s = call("/api/system")
                cpu = s.get("cpu") or s.get("processor") or {}
                if isinstance(cpu, dict) and cpu.get("busy") is not None:
                    busy.append(float(cpu["busy"]))
            except Exception:
                pass
            time.sleep(1.5)
        tl = subprocess.run(["tasklist"] if WIN else ["ps", "-axo", "pid=,comm="], capture_output=True, text=True).stdout
        engines = [l.split()[0] for l in tl.splitlines() if (mid + "-engine") in l]
        print("\n%d device(s) asked for, %d engine process(es) running at the end" % (many, len(engines)))
        ok = 0
        for n in sorted(seen):
            s = seen[n]
            good = s["peak"] > 0.001 and s["engine"]
            ok += 1 if good else 0
            print("  device %s: %s, engine pid %s, a block %s us at most (median %s), underruns %s, late %s%s" % (
                n, "sounded (peak %.3f)" % s["peak"] if s["peak"] > 0.001 else "SILENT", s["engine"] or "none",
                s["block_max"], sorted(s["blocks"])[len(s["blocks"]) // 2] if s["blocks"] else "-", s["underruns"], s["late"],
                "; said: " + "; ".join(sorted(said.get(n, []))) if said.get(n) else ""))
        distinct = len({s["engine"] for s in seen.values() if s["engine"]})
        print("%d of %d sounded, each with an engine of its own: %s" % (ok, many, "yes" if distinct == ok else "NO (%d engines)" % distinct))
        for i, (h, out) in enumerate(hosts):
            if h.poll() is not None:
                out.flush()
                last = [l for l in open(out.name).read().splitlines() if not l.startswith("param:")][-1:]
                print("  host %d ended early: %s" % (i, last))
        try:
            print("learned here:", json.load(open(os.path.join(data, "emulator-costs.json"))).get("costs"))
        except Exception:
            print("learned here: nothing kept yet")
        for why, (at, times) in sorted(HELD.items(), key=lambda kv: kv[1][0]):
            print("Pung said a device waits (from %d s on, seen %d times): %s" % (at, times, why[:230]))
        if not HELD:
            print("Pung said of no device that it waits")
        refused = [l for l in open(log, errors="replace").read().splitlines() if "too busy for it" in l or "refused" in l.lower()]
        if refused:
            print("the governor refused %d time(s); the first: %s" % (len(refused), refused[0][-230:]))
    finally:
        for h, out in hosts:
            if h.poll() is None:
                h.kill()
            out.close()
        time.sleep(2)
        if WIN:
            subprocess.run(["taskkill", "/F", "/T", "/PID", str(proc.pid)], capture_output=True)
        else:
            subprocess.run([exe, "-agent", "remove"], env=aenv, capture_output=True)
        time.sleep(1.5)
        tl = subprocess.run(["tasklist"] if WIN else ["ps", "-axo", "pid=,comm="], capture_output=True, text=True).stdout
        left = [l.split()[0] for l in tl.splitlines() if (mid + "-engine") in l]
        print("engines left after the run: %s" % (left or "none"))
        shutil.rmtree(run, ignore_errors=True)
        if not WIN:
            shutil.rmtree(data, ignore_errors=True)


HELD = {}  # what Pung itself said was waiting, and why (the hint its page, the device's window and the Push show)


def watch(seen, said, t0):
    try:
        ds = devices()
    except Exception:
        return
    try:
        for w in call("/api/pung-devices").get("waiting") or []:
            HELD.setdefault(w.get("why", ""), [round(time.time() - t0), 0])[1] += 1
    except Exception:
        pass
    for d in ds:
        n = d["n"]
        s = seen.setdefault(n, {"peak": 0.0, "engine": "", "block_max": 0, "blocks": [], "underruns": 0, "late": 0})
        s["peak"] = max(s["peak"], d.get("out_peak") or 0)
        s["late"] = d.get("late", 0)
        try:
            info = call("/api/devices/%s/param?key=synth:debug_info" % n).get("value") or ""
            m = re.search(r"engine_pid=(\d+)", info)
            if m and m.group(1) != "0":
                s["engine"] = m.group(1)
            for key, field in (("underruns", "underruns"),):
                m = re.search(key + r"=(\d+)", info)
                if m:
                    s[field] = int(m.group(1))
            m = re.search(r"block_max_us=(\d+)", info)
            if m:
                s["block_max"] = max(s["block_max"], int(m.group(1)))
            m = re.search(r"block_us=(\d+)", info)
            if m and int(m.group(1)) > 0:
                s["blocks"].append(int(m.group(1)))
            st = call("/api/devices/%s/param?key=synth:status" % n).get("value") or ""
            if st and ("Waiting" in st or "busy" in st):
                said.setdefault(n, set()).add(st[:120])
        except Exception:
            pass


if __name__ == "__main__":
    main()
