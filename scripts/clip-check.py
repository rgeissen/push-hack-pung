#!/usr/bin/env python3
"""scripts/clip-check.py <module id> <folder of presets> <folder for the clips>

Records each preset of the folder as Pung records one for a listener (clips.go: the instrument in a process of
its own, the preset's state, the phrase its tag chooses), with the module as this machine's pack builder built
it (windows/build-pack.py on a PC, macos/build-pack.py on a Mac), through a Pung of its own laid out as that
machine's check-pack.py's. What comes out is what a Pung keeps in
<data>/network/clips: <sha256 of the preset file>.pcm.gz (16-bit, stereo, 44.1 kHz), one for each preset, and a
line for each: made, or why not.

It is how an instrument's SOUNDS are compared between machines, beyond the one note of check-pack: the same
preset file has the same name here and on the Push, the Mac, the PC or the seeder that recorded it, so
scripts/clip-compare.py lays the two recordings side by side. Vivace on a PC was held this way (2026-12-08).

The Pung it runs is a copy, on port 7743, its data in a temporary folder, removed afterwards. On a Mac it is
started from its own folder with a socket there (a socket's path is short on a Mac), and never from the
program file of a Pung that runs (a starting Pung ends the others of its own program)."""
import json, os, shutil, subprocess, sys, tempfile, time, urllib.request

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
WIN = sys.platform == "win32"
PLAT = "windows" if WIN else "macos"
if not WIN and sys.platform != "darwin":
    sys.exit("for a PC or a Mac: on Linux the Push's own build records (a Pung there, or the seeder)")
PACK = os.path.join(ROOT, "build", PLAT, "pack")
DIST = os.path.join(ROOT, "build", PLAT, "dist")
EXE = "pung.exe" if WIN else "pung"
PORT = 7743
BASE = "http://127.0.0.1:%d" % PORT


def call(path, body=None, timeout=10):
    req = urllib.request.Request(BASE + path, data=None if body is None else json.dumps(body).encode(), headers={"Content-Type": "application/json"})
    return json.load(urllib.request.urlopen(req, timeout=timeout))


def main():
    if len(sys.argv) != 4:
        sys.exit(__doc__)
    mid, presets, out = sys.argv[1], os.path.abspath(sys.argv[2]), os.path.abspath(sys.argv[3])
    files = sorted(f for f in os.listdir(presets) if f.endswith(".json") and not f.startswith("."))
    if not files:
        sys.exit("no presets in " + presets)
    os.makedirs(out, exist_ok=True)
    run = tempfile.mkdtemp(prefix="pung-clips-", dir=None if WIN else "/tmp")  # (a Mac's own temporary folder is too long a path for a socket)
    app = os.path.join(run, "app")
    os.makedirs(os.path.join(run, "data"))
    os.makedirs(app)
    for f in (EXE, "livedevice.so", "libpungpaths.dylib"):
        if os.path.exists(os.path.join(DIST, f)):
            shutil.copy2(os.path.join(DIST, f), os.path.join(app, f))
    shutil.copytree(os.path.join(ROOT, "overrides"), os.path.join(app, "overrides"))
    hj = json.load(open(os.path.join(ROOT, "hack.json")))
    hj["port"] = PORT
    json.dump(hj, open(os.path.join(app, "hack.json"), "w"))
    mods = os.path.join(app, "modules")
    shutil.copytree(os.path.join(DIST, "modules"), mods)  # the chain host as it is built now, and what a Pung has built in
    src = [os.path.join(PACK, "modules", t, mid) for t in ("sound_generators", "audio_fx", "midi_fx") if os.path.isdir(os.path.join(PACK, "modules", t, mid))]
    if not src:
        sys.exit("%s is not built (%s/build-pack.py %s)" % (mid, PLAT, mid))
    dst = os.path.join(mods, os.path.basename(os.path.dirname(src[0])), mid)
    shutil.rmtree(dst, ignore_errors=True)
    shutil.copytree(src[0], dst)
    names = {}
    pd = os.path.join(app, "presets", mid)
    os.makedirs(pd)
    for f in files:
        shutil.copy2(os.path.join(presets, f), os.path.join(pd, f))
        # (a byte that is no UTF-8 is read as Pung's own reader reads it: the replacement character)
        names[json.loads(open(os.path.join(presets, f), "rb").read().decode("utf-8", "replace"))["name"]] = f
    env = dict(os.environ, PUNG_NO_SUPERVISOR="1", PUNG_NO_PORTMAP="1", PUNG_PACK_URL="http://127.0.0.1:9/x", PUNG_RELEASE_URL="http://127.0.0.1:9/x")
    cmd = [os.path.join(app, EXE), "-config", os.path.join(app, "hack.json"), "-modules", mods, "-data", os.path.join(run, "data"),
           "-vst3-dir", os.path.join(run, "vst3"), "-presets", ""]
    cmd += ["-log", os.path.join(run, "pung.log")] if WIN else ["-socket", os.path.join(run, "d.sock")]
    proc = subprocess.Popen(cmd, env=env, stdout=open(os.path.join(run, "pung.log" if not WIN else "pung.out"), "ab"), stderr=subprocess.STDOUT, cwd=app,
                            creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
    ok = True
    try:
        for _ in range(600):
            try:
                call("/api/status", timeout=2)
                break
            except Exception:
                time.sleep(0.5)
        else:
            sys.exit("the check's Pung did not come up: " + os.path.join(run, "pung.log"))
        items = [{"module": mid, "name": n} for n in names]
        rows, t0 = [], time.time()
        while time.time() - t0 < 60 * len(items) + 120:
            rows = call("/api/clips/want", {"items": items}, timeout=30)["clips"]
            if not any(r["state"] == "making" for r in rows):
                break
            time.sleep(2)
        clips = os.path.join(run, "data", "network", "clips")
        for r in rows:
            f = names[r["name"]]
            if r["state"] == "kept":
                shutil.copy2(os.path.join(clips, r["id"] + ".pcm.gz"), os.path.join(out, r["id"] + ".pcm.gz"))
                print("  made   %-48s %5.1f s  %s" % (f, r.get("seconds") or 0, r["id"][:12]), flush=True)
            else:
                ok = False
                print("  NOT    %-48s %s" % (f, r.get("why") or ("still being made" if r["state"] == "making" else "no clip: " + r["state"])), flush=True)
        made = sum(1 for r in rows if r["state"] == "kept")
        print("\n%d of %d recorded, into %s" % (made, len(rows), out))
        if not ok:
            keep = os.path.join(out, "pung.log")
            shutil.copy2(os.path.join(run, "pung.log"), keep)
            print("the check's Pung's log: " + keep)
    finally:
        if WIN:
            subprocess.run(["taskkill", "/F", "/T", "/PID", str(proc.pid)], capture_output=True)
        else:
            proc.terminate()
            try:
                proc.wait(10)
            except subprocess.TimeoutExpired:
                proc.kill()
        time.sleep(1)
        shutil.rmtree(run, ignore_errors=True)
    sys.exit(0 if ok else 1)


if __name__ == "__main__":
    main()
