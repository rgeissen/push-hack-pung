#!/usr/bin/env python3
"""The Rack on a Linux computer, heard (docs/PUNG-LINUX.md, point 9): an instrument on the first chain, a chord through
Pung's own API, and two recordings measured: the rack's own take (the engine) and the sound server's output, recorded
from the sink's monitor (the sound left Pung through ALSA). Run on the Linux computer, with Pung running:

    python3 rack-sound.py [module] [seconds]
"""
import json, os, struct, subprocess, sys, time, urllib.request, wave

P = "http://127.0.0.1:7720"
MODULE = sys.argv[1] if len(sys.argv) > 1 else "braids"
SECS = float(sys.argv[2]) if len(sys.argv) > 2 else 2.0


def call(method, path, body=None):
    req = urllib.request.Request(P + path, method=method, data=None if body is None else json.dumps(body).encode(),
                                 headers={"Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=60) as r:
        raw = r.read()
        return json.loads(raw) if raw else {}


def measure(path):
    """peak and rms of a WAV of 16-bit or 32-bit float samples (the rack's takes are float: rackrec.go)"""
    raw = open(path, "rb").read()
    fmt = data = None
    i = 12
    while i + 8 <= len(raw):
        cid, size = raw[i:i + 4], struct.unpack("<I", raw[i + 4:i + 8])[0]
        if cid == b"fmt ":
            fmt = struct.unpack("<HHIIHH", raw[i + 8:i + 24])
        elif cid == b"data":
            data = raw[i + 8:i + 8 + size]
        i += 8 + size + (size & 1)
    if not fmt or data is None:
        return 0.0, 0.0, 0
    tag, ch, _, _, _, bits = fmt
    if tag == 3 and bits == 32:
        vals = struct.unpack("<%df" % (len(data) // 4), data[:len(data) // 4 * 4])
    elif bits == 16:
        vals = [v / 32768 for v in struct.unpack("<%dh" % (len(data) // 2), data[:len(data) // 2 * 2])]
    else:
        raise SystemExit("%s: a format this test does not read (%d, %d bits)" % (path, tag, bits))
    peak = max((abs(v) for v in vals), default=0.0)
    rms = (sum(v * v for v in vals) / max(len(vals), 1)) ** 0.5
    return peak, rms, len(vals) // max(ch, 1)


def sink():
    out = subprocess.run(["pactl", "get-default-sink"], capture_output=True, text=True).stdout.strip()
    return out


rk = call("POST", "/api/rack/on", {"on": True})
assert rk.get("on"), rk
mods = call("GET", "/api/rack/modules")
entry = next((m for m in mods.get("modules") or [] if m.get("module") == MODULE and m.get("kind") == "instrument"), None)
assert entry, "no %s among the rack's instruments: %s" % (MODULE, [m.get("module") for m in mods.get("modules") or []])
chain = rk["chains"][0]
for d in chain.get("devices") or []:
    call("DELETE", "/api/rack/devices/%d" % d["id"])
added = call("POST", "/api/rack/chains/%d/devices" % chain["id"], {"module": MODULE, "kind": "instrument"})
print("added", MODULE, "as device", added.get("id"))
time.sleep(1.5)

mon = "/tmp/rack-sink.wav"
rec = subprocess.Popen(["pw-record", "-P", "{ stream.capture.sink=true }", "--target", sink(), "--rate", "48000",
                        "--channels", "2", "--format", "s16", mon], stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
time.sleep(0.8)
call("POST", "/api/rack/record", {"on": True})
for n in (48, 55, 60, 64):
    call("POST", "/api/rack/note", {"note": n, "velocity": 110, "chain": 0})
time.sleep(SECS)
for n in (48, 55, 60, 64):
    call("POST", "/api/rack/note", {"note": n, "velocity": 0, "chain": 0})
time.sleep(1.0)
r = call("POST", "/api/rack/record", {"on": False})
rec.terminate()
rec.wait(5)
view = call("GET", "/api/rack")

name = (r.get("takes") or [{}])[0].get("name", "")
found = subprocess.run(["find", os.path.expanduser("~/.local/share/Pung"), "-name", name or "-", "-path", "*recordings*"],
                       capture_output=True, text=True).stdout.splitlines()
takepath = found[0] if found else "(no take)"
print("rack:", {k: view.get(k) for k in ("playing", "resting", "err")}, "audio:", {k: view.get("audio", {}).get(k) for k in ("name", "rate", "frames", "latency_ms")})
ok = True
for label, path in (("the rack's take", takepath), ("the sound server's output", mon)):
    if not os.path.exists(path):
        print("%s: no file at %s" % (label, path)); ok = False; continue
    peak, rms, n = measure(path)
    print("%-28s peak %.3f  rms %.4f  frames %d  (%s)" % (label, peak, rms, n, path))
    ok &= peak > 0.02
print("HEARD" if ok else "SILENT")
sys.exit(0 if ok else 1)
