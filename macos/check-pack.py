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
sample). --roms <dir>: what an emulator's player gave it (<dir>/<id>/roms, its
firmware, and <dir>/<id>/sounds: the owner's own), linked in for the check
and taken out again. An emulator with other sounds than the Push's starts on
another sound, and the comparison then hears a difference that is the sound's.

  out: build/macos/pack/checked.json   {id: {ok, kind, why, said}}

The Pung it runs is a copy (a second Pung from the same program file ends
the first), started as an installed one is, by a launch agent of its own
(live.pung.check), on port 7742, its data in ~/Library/Application
Support/PungCheck (a socket's path must be short), removed afterwards.
"""
import json, os, re, shutil, signal, subprocess, sys, time, urllib.request

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
PACK = os.path.join(ROOT, "build/macos/pack")
DIST = os.path.join(ROOT, "build/macos/dist")
RUN = os.path.join(ROOT, "build/macos/check")
# macOS lets no launch agent at a tree on another drive unasked ("the check's Pung does not answer", without a log, 2026-12-29):
# from there the check's Pung and a copy of the modules stand on the internal disk while it runs
OUTSIDE = os.stat(ROOT).st_dev != os.stat(os.path.expanduser("~")).st_dev
if OUTSIDE:
    RUN = os.path.expanduser("~/Library/Application Support/PungCheckRun")
DATA = os.path.expanduser("~/Library/Application Support/PungCheck")
PLAYTEST = os.path.join(ROOT, "build/macos/playtest")
PORT = 7742
NETWORK = {"airplay", "radiogarden", "webstream", "streamrtsp"}


def get(path, timeout=5):
    with urllib.request.urlopen("http://127.0.0.1:%d%s" % (PORT, path), timeout=timeout) as r:
        return json.load(r)


LABEL = "live.pung.check"


def agent_env():
    """the check's Pung is started as an installed one is: by a launch agent, under a name of its own.
    Started from a terminal it is another program to macOS: a module that opened the player's Documents
    (Surge) passed here and hung under the agent, held by a question nobody saw (2026-11-29)."""
    return dict(os.environ, PUNG_AGENT_LABEL=LABEL, PUNG_AGENT_LOG=RUN + "/pung.log",
                PUNG_AGENT_ENV="MallocScribble=1 PUNG_PACK_URL=http://127.0.0.1:1/x PUNG_RELEASE_URL=http://127.0.0.1:1/x")


def start(log=None):
    r = subprocess.run([RUN + "/app/pung", "-agent", "install", "-config", RUN + "/app/hack.json", "-data", DATA, "-vst3-dir", RUN + "/vst3"],
                       env=agent_env(), capture_output=True, text=True)
    if r.returncode != 0:
        sys.exit("the check's Pung could not be started under its agent: " + (r.stderr or r.stdout).strip())


def stop():
    subprocess.run([RUN + "/app/pung", "-agent", "remove"], env=agent_env(), capture_output=True)


def agent_pid():
    """the pid of the Pung the agent runs now ("": none). macOS starts it again when it ends: another pid."""
    out = subprocess.run(["/bin/launchctl", "print", "gui/%d/%s" % (os.getuid(), LABEL)], capture_output=True, text=True).stdout
    m = re.search(r"^\s*pid = (\d+)", out, re.M)
    return m.group(1) if m else ""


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
    shutil.copytree(os.path.join(ROOT, "overrides"), RUN + "/app/overrides")
    # the module tree where an installed Pung has it, beside the program: a module that names its own folder
    # the Push's way (/data/UserData/schwung/modules/…, which is Pung's folder: userdata.go) must find it there
    hj = json.load(open(os.path.join(ROOT, "hack.json")))
    hj["port"] = PORT
    json.dump(hj, open(RUN + "/app/hack.json", "w"))
    # the chain host as it is built now (macos/build-modules.sh, with Pung's patches), never one left from before:
    # a stale one, from before its fix, ended this very check with the fault it looks for (2026-11-29)
    chain = os.path.join(PACK, "modules", "chain")
    if os.path.isdir(chain):
        shutil.rmtree(chain)
    shutil.copytree(os.path.join(DIST, "modules", "chain"), chain)
    # and what a Pung has built in beside the pack's modules (macos/build-modules.sh): above all the MIDI
    # sink, through which a MIDI device's notes leave. Without it every sequencer of the pack "gave no
    # notes" here while its own log showed it stepping (2026-11-29).
    for kind in os.listdir(os.path.join(DIST, "modules")):
        src = os.path.join(DIST, "modules", kind)
        if kind == "chain" or not os.path.isdir(src) or os.path.islink(src):
            continue
        for mod in os.listdir(src):
            dst = os.path.join(PACK, "modules", kind, mod)
            if os.path.isdir(os.path.join(src, mod)) and not os.path.islink(os.path.join(src, mod)) and not os.path.exists(dst):
                os.makedirs(os.path.dirname(dst), exist_ok=True)
                shutil.copytree(os.path.join(src, mod), dst)
    # an emulator is played with its firmware, which is its player's and never the pack's: linked into the
    # module's folder for this check, and taken out again (macos/package-pack.py packs only what the Push's
    # package names, so a link left behind would not travel either)
    linked = []
    if roms:
        for r in summary:
            have = os.path.join(roms, r["id"])
            for sub in (os.listdir(have) if os.path.isdir(have) else []):  # roms, and the sounds its player put beside them
                src = os.path.join(have, sub)
                dst = os.path.join(PACK, "modules", r.get("type", ""), r["id"], sub)
                if os.path.isdir(src) and os.path.isdir(os.path.dirname(dst)) and not os.path.lexists(dst):
                    os.symlink(src, dst)
                    linked.append(dst)
    # the module tree beside the program (above: a module that names its own folder finds it there)
    if OUTSIDE:
        shutil.copytree(os.path.join(PACK, "modules"), RUN + "/app/modules", symlinks=True)
    else:
        os.symlink(os.path.join(PACK, "modules"), RUN + "/app/modules")
    stop()  # (an agent a check left behind)
    start()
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
            pid = agent_pid()
            said, last = play(cls)
            if not re.search(r"peak 0\.[0-9]*[1-9]| [1-9]\d* notes out", last):
                # nothing yet: once more, for longer (an emulator starts its machine first: Vavra takes seconds)
                said, last = play(cls, 4000)
                res["long"] = True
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
            # (the agent's own process, by its pid: a module that forks, as Osirus does for its emulator, leaves a
            # second process of the same name, and one of those ending is not Pung ending)
            if agent_pid() != pid or not pid:
                res["ok"], res["why"] = False, "Pung ended while its devices came and went"
                print("  %-18s %s" % (mid, res["why"]), flush=True)
                json.dump(checked, open(out_path, "w"), indent=1)
                wait_up()  # (macOS has started it again)
                time.sleep(4)
                continue
            print("  %-18s %-4s %s" % (mid, "ok" if res["ok"] else "NOT", (res["why"] + "  " if res["why"] else "") + last[:110]), flush=True)
            json.dump(checked, open(out_path, "w"), indent=1)
    finally:
        stop()
        shutil.rmtree(DATA, ignore_errors=True)
        for l in linked:
            os.remove(l)
        if OUTSIDE:  # (its log stays where one looks for it)
            if os.path.exists(RUN + "/pung.log"):
                shutil.copy2(RUN + "/pung.log", os.path.join(ROOT, "build/macos/check.log"))
            shutil.rmtree(RUN, ignore_errors=True)
    ok = sum(1 for r in todo if checked[r["id"]]["ok"])
    print("\n%d of %d passed" % (ok, len(todo)))


if __name__ == "__main__":
    main()
