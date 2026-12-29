#!/usr/bin/env python3
"""windows/check-pack.py [id ...]

macos/check-pack.py's twin: plays every module built for Windows (windows/build-pack.py) the way a host
will, as a device of Pung's plugin (build/windows/playtest.exe, core's test host), through a Pung of its own
that has all of them as its modules. A module goes into the PC's pack (windows/package-pack.py
--only-checked) only when it passed here.

For each module:
  - an instrument is played a note and must sound; an effect is given a tone and must pass sound; a MIDI
    device is given notes and must give notes
  - then the fault that ended Pung on 2026-11-28 is looked for: an older device of the module, two more
    made and dropped beside it, the older one removed. Pung must be the same process afterwards.

What the Mac's check has and this has not: freed memory scribbled over (MallocScribble there,
MALLOC_PERTURB_ on Linux). Windows' own way is the page heap, a machine-wide setting (gflags) for a program
by its name, which this check does not make on the player's PC.

An instrument that makes no sound here, or a MIDI device that gives no notes, is not failed for good by
this check alone: a sampler without a sample is silent on a Push too (macos/parity-with-push.py compares).
--roms <dir>: what an emulator's player gave it (<dir>/<id>/roms), copied in for the check and taken out
again.

  out: build/windows/pack/checked.json   {id: {ok, kind, why, said}}

The Pung it runs is a copy (a starting Pung ends every other process of its own program file), on port
7742, its data in a temporary folder, removed afterwards. Windows asks no questions of a program that
starts another, so it runs as this script's child (macOS needed a launch agent for that).
"""
import json, os, re, shutil, subprocess, sys, tempfile, time, urllib.request

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
PACK = os.path.join(ROOT, "build/windows/pack")
DIST = os.path.join(ROOT, "build/windows/dist")
PLAYTEST = os.path.join(ROOT, "build/windows/playtest.exe")
PORT = 7742
NETWORK = {"airplay", "radiogarden", "webstream", "streamrtsp"}


def get(path, timeout=5):
    with urllib.request.urlopen("http://127.0.0.1:%d%s" % (PORT, path), timeout=timeout) as r:
        return json.load(r)


class Pung:
    def __init__(self, run):
        self.run, self.proc = run, None

    def start(self):
        env = dict(os.environ, PUNG_NO_SUPERVISOR="1", PUNG_NO_PORTMAP="1",
                   PUNG_PACK_URL="http://127.0.0.1:9/x", PUNG_RELEASE_URL="http://127.0.0.1:9/x")
        log = open(os.path.join(self.run, "pung.out"), "ab")
        cmd = [os.path.join(self.run, "app", "pung.exe"), "-config", os.path.join(self.run, "app", "hack.json"),
               "-modules", os.path.join(self.run, "app", "modules"), "-data", os.path.join(self.run, "data"),
               "-vst3-dir", os.path.join(self.run, "vst3"), "-presets", "", "-log", os.path.join(self.run, "pung.log")]
        if os.environ.get("PUNG_CHECK_LLDB"):
            # a crash's backtrace into pung.out: Pung under llvm-mingw's lldb, which stops at an exception nobody handles
            # (a first chance one that a handler answers, as the thread-name exception, goes on)
            cmd = [os.path.join(ROOT, "build/tools/llvm-mingw/bin/lldb.exe"), "-b", "-o", "run", "-k", "thread backtrace all",
                   "-k", "image lookup -a $pc", "-k", "kill", "--"] + cmd
        self.proc = subprocess.Popen(cmd, env=env, stdout=log, stderr=subprocess.STDOUT, cwd=os.path.join(self.run, "app"),
                                     creationflags=subprocess.CREATE_NO_WINDOW)

    def alive(self):
        return self.proc is not None and self.proc.poll() is None

    def stop(self):
        if self.alive():
            subprocess.run(["taskkill", "/F", "/T", "/PID", str(self.proc.pid)], capture_output=True)
            try:
                self.proc.wait(10)
            except subprocess.TimeoutExpired:
                pass


def wait_up(n=600):
    for _ in range(n):
        try:
            get("/api/status", 2)
            return True
        except Exception:
            time.sleep(0.5)
    return False


def play(bundle, cls, blocks=600):
    try:
        r = subprocess.run([PLAYTEST, bundle, cls, str(blocks)], capture_output=True, text=True, timeout=180,
                           creationflags=subprocess.CREATE_NO_WINDOW)
    except subprocess.TimeoutExpired:
        return None, "the host test did not finish in 3 minutes"
    lines = [l for l in (r.stdout + r.stderr).splitlines() if not l.startswith("param:")]
    last = lines[-1] if lines else "it said nothing (exit %d)" % r.returncode
    return (last if r.returncode == 0 else None), last


DRUM_NOTES = list(range(36, 44)) + list(range(68, 72)) + list(range(76, 80))


def play_drums(bundle, cls, mid, blocks=2500):
    """the host test again, while Pung is given the notes of a drum rack (36-43) and of Move's pads (68-79) for
    the device it made (/api/devices/{n}/note): the host test plays 48-59 only, which a drum machine answers
    with nothing (6W6, 9W9). The Mac's check leaves such a one to parity with a Push (macos/parity-with-push.py);
    this asks the module itself, with no Push."""
    proc = subprocess.Popen([PLAYTEST, bundle, cls, str(blocks)], stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                            text=True, creationflags=subprocess.CREATE_NO_WINDOW)
    n = None
    t0 = time.time()
    while proc.poll() is None and time.time() - t0 < 120:
        try:
            devs = get("/api/devices", 2).get("devices", [])
        except Exception:
            devs = []
        if n is None:
            mine = [d["n"] for d in devs if d.get("module") == mid and "n" in d]  # (one just being made has no number yet)
            if mine:
                n = max(mine)
        if n is not None:
            for note in DRUM_NOTES:
                for vel in (100, 0):
                    try:
                        req = urllib.request.Request("http://127.0.0.1:%d/api/devices/%d/note" % (PORT, n),
                                                     data=json.dumps({"note": note, "velocity": vel}).encode(),
                                                     headers={"Content-Type": "application/json"}, method="POST")
                        urllib.request.urlopen(req, timeout=2).read()
                    except Exception:
                        pass
                time.sleep(0.05)
        else:
            time.sleep(0.1)
    try:
        out, _ = proc.communicate(timeout=180)
    except subprocess.TimeoutExpired:
        proc.kill()
        return None, "the host test did not finish"
    lines = [l for l in out.splitlines() if not l.startswith("param:")]
    return n, (lines[-1] if lines else "it said nothing")


def copy_tree_missing(src, dst):
    for kind in os.listdir(src):
        s = os.path.join(src, kind)
        if kind == "chain" or not os.path.isdir(s):
            continue
        for mod in os.listdir(s):
            d = os.path.join(dst, kind, mod)
            if os.path.isdir(os.path.join(s, mod)) and not os.path.exists(d):
                os.makedirs(os.path.dirname(d), exist_ok=True)
                shutil.copytree(os.path.join(s, mod), d)


def main():
    argv = sys.argv[1:]
    roms = ""
    if "--roms" in argv:
        i = argv.index("--roms")
        roms = os.path.abspath(argv[i + 1])
        del argv[i:i + 2]
    ids = [a for a in argv if not a.startswith("--")]
    summary = [r for r in json.load(open(os.path.join(PACK, "summary.json"))) if r.get("built")]
    cat = {m["id"]: m for m in json.load(open(os.path.join(ROOT, "build/catalog/catalog.json")))["modules"]}
    out_path = os.path.join(PACK, "checked.json")
    checked = json.load(open(out_path)) if os.path.exists(out_path) else {}

    run = tempfile.mkdtemp(prefix="pung-check-")
    app = os.path.join(run, "app")
    os.makedirs(app)
    os.makedirs(os.path.join(run, "data"))
    for f in ("pung.exe", "livedevice.so"):
        shutil.copy2(os.path.join(DIST, f), os.path.join(app, f))
    shutil.copytree(os.path.join(ROOT, "overrides"), os.path.join(app, "overrides"))
    hj = json.load(open(os.path.join(ROOT, "hack.json")))
    hj["port"] = PORT
    json.dump(hj, open(os.path.join(app, "hack.json"), "w"))
    # the modules where an installed Pung has them, beside the program: the pack's, the chain host as it is
    # built now (never one left from before: a stale one reproduced its own fault on the Mac, 2026-11-29), and
    # what a Pung has built in beside them (the MIDI sink above all, through which a MIDI device's notes leave)
    mods = os.path.join(app, "modules")
    shutil.copytree(os.path.join(PACK, "modules"), mods, ignore=shutil.ignore_patterns("chain"))
    shutil.copytree(os.path.join(DIST, "modules", "chain"), os.path.join(mods, "chain"))
    copy_tree_missing(os.path.join(DIST, "modules"), mods)
    if roms:  # an emulator's firmware, its player's: copied for the check only (the copy goes with the folder)
        for r in summary:
            have = os.path.join(roms, r["id"])
            for sub in (os.listdir(have) if os.path.isdir(have) else []):
                dst = os.path.join(mods, r.get("type", ""), r["id"], sub)
                if os.path.isdir(os.path.dirname(dst)) and not os.path.exists(dst):
                    shutil.copytree(os.path.join(have, sub), dst)
    bundle = os.path.join(run, "vst3", "Pung.vst3")
    CLASSES = os.path.join(bundle, "Contents", "Resources", "classes.json")  # (on Windows inside the bundle)
    p = Pung(run)
    p.start()
    todo = []
    try:
        if not wait_up():
            sys.exit("the check's Pung does not answer: " + os.path.join(run, "pung.log"))
        want = len([r for r in summary if r.get("loads")])
        refs = {}
        for _ in range(900):
            try:
                refs = {c["ref"]: c["name"] for c in json.load(open(CLASSES))["classes"]}
            except Exception:
                refs = {}
            if len(refs) >= min(want, 20):
                break
            time.sleep(1)
        # (a start probes every module before it writes the classes of all; wait until they stop growing)
        last, still = -1, 0
        for _ in range(600):
            try:
                n = len(json.load(open(CLASSES))["classes"])
            except Exception:
                n = 0
            still = still + 1 if n == last else 0
            last = n
            if still >= 20:
                break
            time.sleep(1)
        refs = {c["ref"]: c["name"] for c in json.load(open(CLASSES))["classes"]}
        print("%d classes in the check's Pung" % len(refs), flush=True)
        todo = [r for r in summary if (not ids or r["id"] in ids)]
        for r in todo:
            mid, m = r["id"], cat.get(r["id"]) or {}
            res = {"ok": False, "kind": m.get("component_type", ""), "why": "", "said": ""}
            checked[mid] = res
            if mid in NETWORK:
                res["why"] = "not played here: it reaches for the network (to be played by hand)"
                print("  %-18s %s" % (mid, res["why"]), flush=True)
                continue
            cls = refs.get(mid)
            if not cls:
                res["why"] = "Pung made no device of it (its probe failed: see the log)"
                print("  %-18s %s" % (mid, res["why"]), flush=True)
                continue
            said, last = play(bundle, cls)
            if not re.search(r"peak 0\.[0-9]*[1-9]| [1-9]\d* notes out", last):
                said, last = play(bundle, cls, 4000)  # (an emulator starts its machine first)
                res["long"] = True
            res["said"] = last
            if said is None and not re.search(r"peak |notes out", last):
                res["why"] = "the host test failed: " + last[:160]
            else:
                peak = re.search(r"peak ([0-9.]+)", last)
                notes = re.search(r"(\d+) notes in, (\d+) notes out", last)
                if notes:
                    res["ok"] = int(notes.group(2)) > 0
                    res["why"] = "" if res["ok"] else "it gave no notes"
                elif peak:
                    res["peak"] = float(peak.group(1))
                    res["ok"] = res["peak"] > 0.0005
                    if not res["ok"] and res["kind"] == "sound_generator":
                        n, again = play_drums(bundle, cls, mid)
                        pk = re.search(r"peak ([0-9.]+)", again)
                        if n is not None and pk and float(pk.group(1)) > 0.0005:
                            res["ok"], res["peak"], res["drums"] = True, float(pk.group(1)), True
                            last = again + "  (on drum notes)"
                    if not res["ok"]:
                        res["why"] = "no sound"
            # the older of two devices of one module, removed after two newer ones came and went
            old = subprocess.Popen([PLAYTEST, bundle, cls, "1500"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                                   creationflags=subprocess.CREATE_NO_WINDOW)
            time.sleep(1.0)
            for _ in range(2):
                play(bundle, cls, 150)
            try:
                old.wait(timeout=120)
            except subprocess.TimeoutExpired:
                old.kill()
            time.sleep(0.3)
            if not p.alive():
                rc = p.proc.returncode if p.proc is not None else None
                res["ok"], res["why"] = False, "Pung ended while its devices came and went (exit 0x%08x)" % ((rc or 0) & 0xffffffff)
                print("  %-18s %s" % (mid, res["why"]), flush=True)
                json.dump(checked, open(out_path, "w"), indent=1)
                p.start()
                wait_up()
                time.sleep(4)
                continue
            print("  %-18s %-4s %s" % (mid, "ok" if res["ok"] else "NOT", (res["why"] + "  " if res["why"] else "") + last[:110]), flush=True)
            json.dump(checked, open(out_path, "w"), indent=1)
    finally:
        p.stop()
        time.sleep(1)
        if os.environ.get("PUNG_CHECK_LLDB") or os.environ.get("PUNG_CHECK_KEEP"):
            print("the run is kept: " + run)  # (its pung.out holds the backtrace)
        else:
            shutil.rmtree(run, ignore_errors=True)
    ok = sum(1 for r in todo if checked[r["id"]]["ok"])
    print("\n%d of %d passed" % (ok, len(todo)))


if __name__ == "__main__":
    main()
