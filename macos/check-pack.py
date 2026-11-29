#!/usr/bin/env python3
"""macos/check-pack.py [id ...]

Plays every module built for the Mac (macos/build-pack.py) the way Live will:
as a device of Pung's plugin in a host (build/macos/playtest, core's test
host), through a Pung of its own that has all of them as its modules. A
module goes into the Mac's pack (macos/package-pack.py --only-checked) only
when it passed here.

For each module:
  - an instrument is played a note and must sound; an effect is given a tone
    and must pass sound; a MIDI device is given notes and must give notes
  - then the fault that ended Pung on 2026-11-28 is looked for: an older
    device of the module, two more made and dropped beside it, the older one
    removed, all with freed memory scribbled over (MallocScribble: what
    MALLOC_PERTURB_ is on Linux). Pung must be the same process afterwards.

An instrument that makes no sound here, or a MIDI device that gives no notes,
is not failed for good by this check: macos/parity-with-push.py plays the
same test on a Push and passes what is silent there too (a sampler without a
sample). --roms <dir>: the firmware an emulator needs (<dir>/<id>/roms, the
owner's own), linked in for the check and taken out again.

  out: build/macos/pack/checked.json   {id: {ok, kind, why, said}}

The Pung it runs is a copy (a second Pung from the same program file ends
the first), on port 7742, its data in ~/Library/Application Support/PungCheck
(a socket's path must be short), removed afterwards.
"""
import json, os, re, shutil, signal, subprocess, sys, time, urllib.request

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
PACK = os.path.join(ROOT, "build/macos/pack")
DIST = os.path.join(ROOT, "build/macos/dist")
RUN = os.path.join(ROOT, "build/macos/check")
DATA = os.path.expanduser("~/Library/Application Support/PungCheck")
PLAYTEST = os.path.join(ROOT, "build/macos/playtest")
PORT = 7742
NETWORK = {"airplay", "radiogarden", "webstream", "streamrtsp"}


def get(path, timeout=5):
    with urllib.request.urlopen("http://127.0.0.1:%d%s" % (PORT, path), timeout=timeout) as r:
        return json.load(r)


def pung_pid():
    out = subprocess.run(["pgrep", "-f", RUN + "/app/pung -config"], capture_output=True, text=True).stdout.split()
    return out[0] if out else ""


def start(log):
    env = dict(os.environ, MallocScribble="1", PUNG_PACK_URL="http://127.0.0.1:1/x", PUNG_RELEASE_URL="http://127.0.0.1:1/x")
    env.pop("MallocNanoZone", None)
    p = subprocess.Popen([RUN + "/app/pung", "-config", RUN + "/app/hack.json", "-modules", os.path.join(PACK, "modules"),
                          "-data", DATA, "-vst3-dir", RUN + "/vst3"], stdout=log, stderr=subprocess.STDOUT, env=env, cwd=RUN + "/app")
    return p


def wait_up(n=600):
    for _ in range(n):
        try:
            get("/api/status", 2)
            return True
        except Exception:
            time.sleep(0.5)
    return False


def play(cls, blocks=600):
    try:
        r = subprocess.run([PLAYTEST, RUN + "/vst3/Pung.vst3", cls, str(blocks)], capture_output=True, text=True, timeout=180)
    except subprocess.TimeoutExpired:
        return None, "the host test did not finish in 3 minutes"
    lines = [l for l in (r.stdout + r.stderr).splitlines() if not l.startswith("param:")]
    last = lines[-1] if lines else "it said nothing (exit %d)" % r.returncode
    return (last if r.returncode == 0 else None), last


def main():
    argv = sys.argv[1:]
    push_silent, roms = set(), ""
    if "--roms" in argv:  # --roms <dir>: <dir>/<id>/roms is the firmware of an emulator, the owner's own
        i = argv.index("--roms")
        roms = os.path.abspath(argv[i + 1])
        del argv[i:i + 2]
    ids = [a for a in argv if not a.startswith("--")]
    summary = [r for r in json.load(open(os.path.join(PACK, "summary.json"))) if r.get("built")]
    cat = {m["id"]: m for m in json.load(open(os.path.join(ROOT, "build/catalog/catalog.json")))["modules"]}
    out_path = os.path.join(PACK, "checked.json")
    checked = json.load(open(out_path)) if os.path.exists(out_path) else {}

    for d in (RUN, DATA):
        if os.path.isdir(d):
            shutil.rmtree(d)
    os.makedirs(RUN + "/app")
    os.makedirs(DATA)
    for f in ("pung", "libpungpaths.dylib", "livedevice.so"):
        shutil.copy2(os.path.join(DIST, f), RUN + "/app/" + f)
    os.symlink(os.path.join(ROOT, "overrides"), RUN + "/app/overrides")
    hj = json.load(open(os.path.join(ROOT, "hack.json")))
    hj["port"] = PORT
    json.dump(hj, open(RUN + "/app/hack.json", "w"))
    # the chain host as it is built now (macos/build-modules.sh, with Pung's patches), never one left from before:
    # a stale one, from before its fix, ended this very check with the fault it looks for (2026-11-29)
    chain = os.path.join(PACK, "modules", "chain")
    if os.path.isdir(chain):
        shutil.rmtree(chain)
    shutil.copytree(os.path.join(DIST, "modules", "chain"), chain)
    # an emulator is played with its firmware, which is its player's and never the pack's: linked into the
    # module's folder for this check, and taken out again (macos/package-pack.py packs only what the Push's
    # package names, so a link left behind would not travel either)
    linked = []
    if roms:
        for r in summary:
            src = os.path.join(roms, r["id"], "roms")
            dst = os.path.join(PACK, "modules", r.get("type", ""), r["id"], "roms")
            if os.path.isdir(src) and os.path.isdir(os.path.dirname(dst)) and not os.path.lexists(dst):
                os.symlink(src, dst)
                linked.append(dst)
    log = open(RUN + "/pung.log", "w")
    proc = start(log)
    try:
        if not wait_up():
            sys.exit("the check's Pung does not answer: " + RUN + "/pung.log")
        # every module probed and its class written (a start probes them all, then writes the class file)
        want = len([r for r in summary if r.get("loads")])
        refs = {}
        for _ in range(900):
            try:
                refs = {c["ref"]: c["name"] for c in json.load(open(RUN + "/vst3/Pung.classes.json"))["classes"]}
            except Exception:
                refs = {}
            if len(refs) >= min(want, 20):
                break
            time.sleep(1)
        print("%d classes in the check's Pung" % len(refs), flush=True)
        # a class's name is the module's (an instrument, an effect) or "<name> Track" (a MIDI device)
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
            pid = pung_pid()
            said, last = play(cls)
            res["said"] = last
            if said is None and not re.search(r"peak |notes out", last):
                res["why"] = "the host test failed: " + last[:160]
            else:
                said = last
                peak = re.search(r"peak ([0-9.]+)", said)
                notes = re.search(r"(\d+) notes in, (\d+) notes out", said)
                if notes:
                    res["ok"] = int(notes.group(2)) > 0
                    res["why"] = "" if res["ok"] else "it gave no notes"
                elif peak:
                    res["peak"] = float(peak.group(1))
                    res["ok"] = res["peak"] > 0.0005
                    if not res["ok"]:
                        res["why"] = "no sound"
            # the older of two devices of one module, removed after two newer ones came and went
            old = subprocess.Popen([PLAYTEST, RUN + "/vst3/Pung.vst3", cls, "1500"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
            time.sleep(1.0)
            for _ in range(2):
                play(cls, 150)
            try:
                old.wait(timeout=120)
            except subprocess.TimeoutExpired:
                old.kill()
            time.sleep(0.3)
            now = pung_pid()
            if now != pid or proc.poll() is not None:
                res["ok"], res["why"] = False, "Pung ended while its devices came and went"
                print("  %-18s %s" % (mid, res["why"]), flush=True)
                json.dump(checked, open(out_path, "w"), indent=1)
                proc = start(log)
                wait_up()
                time.sleep(2)
                continue
            print("  %-18s %-4s %s" % (mid, "ok" if res["ok"] else "NOT", (res["why"] + "  " if res["why"] else "") + last[:110]), flush=True)
            json.dump(checked, open(out_path, "w"), indent=1)
    finally:
        proc.send_signal(signal.SIGTERM)
        try:
            proc.wait(timeout=20)
        except subprocess.TimeoutExpired:
            proc.kill()
        shutil.rmtree(DATA, ignore_errors=True)
        for l in linked:
            os.remove(l)
    ok = sum(1 for r in todo if checked[r["id"]]["ok"])
    print("\n%d of %d passed" % (ok, len(todo)))


if __name__ == "__main__":
    main()
