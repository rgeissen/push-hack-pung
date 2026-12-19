#!/usr/bin/env python3
"""linux/check-pack.py [--arch arm64] [--roms <dir>] [id ...]

Plays every module built for a Linux computer (linux/build-pack.py) the way a host will: as a device of Pung's plugin
(core's playtest, built by linux/build.sh <arch> plugin), through a Pung of its own that has all of them as its modules,
in the Linux module builder for the processor (macos/check-pack.py is the Mac's). For each module:
  - an instrument is played a note and must sound; an effect is given a tone and must pass sound; a MIDI device is
    given notes and must give notes
  - then the fault that ended Pung on 2026-11-28 is looked for: an older device of the module, two more made and
    dropped beside it, the older one removed, with freed memory scribbled over (MALLOC_PERTURB_). Pung must be the
    same process afterwards.
An instrument silent here is not failed for good: an emulator has no firmware in this check (it is its player's, never
the pack's), a sampler no sample. What it says is kept beside the verdict. --roms <dir>: an emulator's firmware, the
player's own (<dir>/<id>/roms, as an installed Pung keeps it), mounted read-only into the module's folder for the check
and never copied (it goes into no package).

  out: build/linux/<arch>/pack/checked.json   {id: {ok, kind, why, said}}
"""
import json, os, re, shutil, subprocess, sys, time, urllib.request

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
PORT = 7742
NETWORK = {"airplay", "radiogarden", "webstream", "streamrtsp"}


# ---- inside the container ------------------------------------------------------------------------------------------

def get(path, timeout=5):
    with urllib.request.urlopen("http://127.0.0.1:%d%s" % (PORT, path), timeout=timeout) as r:
        return json.load(r)


class Pung:
    def __init__(self):
        self.p = None

    def start(self):
        env = dict(os.environ, PUNG_NO_SUPERVISOR="1", MALLOC_PERTURB_="165", PUNG_PACK_URL="", PUNG_RELEASE_URL="")
        if os.environ.get("CHECK_MALLOC"):  # (glibc's checking allocator: stops at the first damaged free, not later)
            dbg = [p for p in ("/usr/lib/aarch64-linux-gnu/libc_malloc_debug.so.0", "/usr/lib/x86_64-linux-gnu/libc_malloc_debug.so.0") if os.path.exists(p)]
            env.update(MALLOC_CHECK_="3", LD_PRELOAD=":".join(dbg))
        self.log = open("/run/check-pung.log", "a")
        self.p = subprocess.Popen(["/app/pung", "-data", "/tmp/pd", "-vst3-dir", "/tmp/v", "-socket", "/tmp/pd/devices.sock"],
                                  cwd="/app", env=env, stdout=self.log, stderr=subprocess.STDOUT)
        for _ in range(600):
            try:
                get("/api/status", 2)
                return True
            except Exception:
                time.sleep(0.5)
        return False

    def alive(self):
        return self.p is not None and self.p.poll() is None

    def stop(self):
        if self.alive():
            self.p.terminate()
            try:
                self.p.wait(10)
            except subprocess.TimeoutExpired:
                self.p.kill()


BUNDLE = "/tmp/v/Pung.vst3"


def play(cls, blocks=600):
    try:
        r = subprocess.run(["/tools/playtest", BUNDLE, cls, str(blocks)], capture_output=True, text=True, timeout=180)
    except subprocess.TimeoutExpired:
        return None, "the host test did not finish in 3 minutes"
    lines = [l for l in (r.stdout + r.stderr).splitlines() if not l.startswith("param:")]
    last = lines[-1] if lines else "it said nothing (exit %d)" % r.returncode
    return (last if r.returncode == 0 else None), last


def inside(argv):
    rep = 1
    if "--repeat" in argv:  # (each module that many times in a row, in one Pung: a fault that comes and goes)
        i = argv.index("--repeat")
        rep = int(argv[i + 1])
        del argv[i:i + 2]
    ids = argv
    summary = [r for r in json.load(open("/pack/summary.json")) if r.get("built") and r.get("loads")]
    cat = {m["id"]: m for m in json.load(open("/catalog.json"))["modules"]}
    out_path = "/pack/checked.json"
    checked = json.load(open(out_path)) if os.path.exists(out_path) else {}
    pung = Pung()
    if not pung.start():
        sys.exit("the check's Pung does not answer: build/linux/<arch>/pack/tmp/check-pung.log")
    try:
        want = len(summary)
        refs = {}
        for _ in range(1200):  # (a start probes every module, then writes the class file)
            try:
                refs = {c["ref"]: c["name"] for c in json.load(open(BUNDLE + "/Contents/Resources/classes.json"))["classes"]}
            except Exception:
                refs = {}
            if len(refs) >= want * 0.9:
                break
            time.sleep(1)
        time.sleep(5)
        try:
            refs = {c["ref"]: c["name"] for c in json.load(open(BUNDLE + "/Contents/Resources/classes.json"))["classes"]}
        except Exception:
            pass
        print("%d classes in the check's Pung" % len(refs), flush=True)
        todo = [r for r in summary if not ids or r["id"] in ids for _ in range(rep)]
        for r in todo:
            mid, m = r["id"], cat.get(r["id"]) or {}
            res = {"ok": False, "kind": m.get("component_type", ""), "why": "", "said": ""}
            checked[mid] = res
            cls = refs.get(mid)
            if not cls:
                res["why"] = "Pung made no device of it (its probe failed: see the log)"
                print("  %-18s %s" % (mid, res["why"]), flush=True)
                continue
            said, last = play(cls)
            if not re.search(r"peak 0\.[0-9]*[1-9]| [1-9]\d* notes out", last):
                said, last = play(cls, 4000)  # (once more, for longer: an emulator starts its machine first)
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
                    if not res["ok"]:
                        res["why"] = "no sound"
            # the older of two devices of one module, removed after two newer ones came and went
            old = subprocess.Popen(["/tools/playtest", BUNDLE, cls, "1500"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
            time.sleep(1.0)
            for _ in range(2):
                play(cls, 150)
            try:
                old.wait(timeout=120)
            except subprocess.TimeoutExpired:
                old.kill()
            time.sleep(0.3)
            if not pung.alive():
                res["ok"], res["why"] = False, "Pung ended while its devices came and went"
                print("  %-18s %s" % (mid, res["why"]), flush=True)
                json.dump(checked, open(out_path, "w"), indent=1)
                pung.start()
                time.sleep(4)
                continue
            print("  %-18s %-4s %s" % (mid, "ok" if res["ok"] else "NOT", (res["why"] + "  " if res["why"] else "") + last[:110]), flush=True)
            json.dump(checked, open(out_path, "w"), indent=1)
    finally:
        pung.stop()
    ok = sum(1 for r in {r["id"]: r for r in todo}.values() if checked[r["id"]]["ok"])
    print("\n%d of %d passed" % (ok, len({r["id"] for r in todo})))
    # what is left in /dev/shm once every device is gone and Pung has stopped: a device's memory left behind fills a
    # computer's over a long session (Docker's 64 MB filled in this check once)
    left = [(f, os.path.getsize(os.path.join("/dev/shm", f))) for f in sorted(os.listdir("/dev/shm"))]
    print("/dev/shm after: %d files, %.1f MB%s" % (len(left), sum(b for _, b in left) / 1e6,
                                                   "".join("\n  %s %d" % fb for fb in left[:12])))


# ---- on the Mac: the container ------------------------------------------------------------------------------------

def main():
    argv = sys.argv[1:]
    if argv[:1] == ["--inside"]:
        return inside(argv[1:])
    arch, roms = "arm64", ""
    if "--arch" in argv:
        i = argv.index("--arch")
        arch = argv[i + 1]
        del argv[i:i + 2]
    if "--roms" in argv:
        i = argv.index("--roms")
        roms = os.path.abspath(argv[i + 1])
        del argv[i:i + 2]
    base = os.path.join(ROOT, "build/linux", arch)
    pack, dist = os.path.join(base, "pack"), os.path.join(base, "dist")
    for f in ("pung", "libpungpaths.so", "livedevice.so"):
        if not os.path.exists(os.path.join(dist, f)):
            sys.exit("no %s in %s: linux/build.sh %s; linux/build.sh %s plugin" % (f, dist, arch, arch))
    if not os.path.exists(os.path.join(base, "playtest")):
        sys.exit("no playtest: linux/build.sh %s plugin" % arch)
    # the chain host and what a Pung has built in beside the pack's modules (the MIDI sink above all: a MIDI device's
    # notes leave through it), as they are built now
    mods = os.path.join(pack, "modules")
    shutil.rmtree(os.path.join(mods, "chain"), ignore_errors=True)
    shutil.copytree(os.path.join(base, "modules/chain"), os.path.join(mods, "chain"))
    for kind in os.listdir(os.path.join(base, "modules")):
        src = os.path.join(base, "modules", kind)
        if kind == "chain" or not os.path.isdir(src):
            continue
        for mod in os.listdir(src):
            dst = os.path.join(mods, kind, mod)
            if os.path.isdir(os.path.join(src, mod)) and not os.path.exists(dst):
                shutil.copytree(os.path.join(src, mod), dst)
    hj = json.load(open(os.path.join(ROOT, "hack.json")))
    hj["port"] = PORT
    app = os.path.join(pack, "tmp", "app")
    shutil.rmtree(app, ignore_errors=True)
    os.makedirs(app)
    for f in ("pung", "libpungpaths.so", "livedevice.so"):
        shutil.copy2(os.path.join(dist, f), app)
    json.dump(hj, open(os.path.join(app, "hack.json"), "w"))
    shutil.copytree(os.path.join(ROOT, "overrides"), os.path.join(app, "overrides"))
    os.symlink("/modules", os.path.join(app, "modules"))
    image = "pung-linux-modules:" + arch
    if subprocess.run(["docker", "image", "inspect", image], capture_output=True).returncode != 0:
        image = "pung-linux-builder:" + arch  # (enough to play: the modules image only adds what builds)
    firmware = []
    if roms:
        for mid in sorted(os.listdir(roms)):
            have = os.path.join(roms, mid, "roms")
            for kind in os.listdir(mods):
                if os.path.isdir(have) and os.path.isdir(os.path.join(mods, kind, mid)):
                    firmware += ["-v", "%s:/modules/%s/%s/roms:ro" % (have, kind, mid)]
                    print("firmware of %s: the player's own, read-only, for this check" % mid)
    # (/dev/shm as a computer has it, half its memory, not Docker's 64 MB: an emulator's engine shares its sound with
    # Pung there, and OsTIrus's ended with SIGBUS in Docker's)
    cmd = ["docker", "run", "--rm", "--platform", "linux/" + arch, "--shm-size", "2g"] + firmware + ["-v", app + ":/app", "-v", mods + ":/modules",
           "-v", pack + ":/pack", "-v", os.path.join(pack, "tmp") + ":/run", "-v", base + ":/tools:ro",
           "-v", os.path.join(ROOT, "build/catalog/catalog.json") + ":/catalog.json:ro",
           "-v", os.path.abspath(__file__) + ":/check.py:ro", "-e", "CHECK_MALLOC=" + os.environ.get("CHECK_MALLOC", ""),
           image,
           "python3", "-u", "/check.py", "--inside"] + argv
    sys.exit(subprocess.run(cmd).returncode)


if __name__ == "__main__":
    main()
