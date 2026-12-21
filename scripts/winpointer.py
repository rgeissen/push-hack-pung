#!/usr/bin/env python3
"""A device's window driven with Chrome's own mouse or touch, as a player's hand drives it (no outside library).

   python3 -I scripts/winpointer.py <pung address> <device n> <out dir> [mouse|touch]

   <pung address>  http://127.0.0.1:7720 (a Push's own: http://<push-ip>:7720)
   <device n>      the device's number in GET /api/devices (identify it by its module: numbers move at a restart)
   CHROME=<path>   Chrome's program where it is not macOS's (a PC: C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe)

It opens window.html?n=<n> in a headless Chrome through the DevTools protocol, reads the window's own map of what is
where (its hit stream: every picture's point and every maker's g.grip), checks the pointer's shape over a point (grab),
and drags every point and stretch the frame offers one way and, where nothing moved, the other, reading the device's
values before and after (GET /api/devices/<n>/component/synth/values). It prints, per place, the controls that moved,
and marks WRONG where nothing moved, a preset changed, more than two of the module's own controls moved (an
instrument's mirrored copies and its state blobs aside), or the window left the device's pages. A picture of the window
before and after each drag goes to <out dir>. Exit 1 when anything is WRONG. (Written 2026-12-21 for the panel's strip,
site/docs/PANEL-STRIP.md; how it found Dexed's sound tag over a point: CLAUDE.md, "Writing screens".)
"""
import base64, json, os, socket, struct, subprocess, sys, threading, time, urllib.request

CHROME = os.environ.get("CHROME", "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome")


class WS:
    def __init__(self, url):
        assert url.startswith("ws://")
        hostport, path = url[5:].split("/", 1)
        host, port = hostport.split(":")
        self.s = socket.create_connection((host, int(port)), timeout=30)
        key = base64.b64encode(os.urandom(16)).decode()
        req = (f"GET /{path} HTTP/1.1\r\nHost: {hostport}\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"
               f"Sec-WebSocket-Key: {key}\r\nSec-WebSocket-Version: 13\r\n\r\n")
        self.s.sendall(req.encode())
        buf = b""
        while b"\r\n\r\n" not in buf:
            buf += self.s.recv(4096)
        assert b" 101 " in buf.split(b"\r\n")[0], buf
        self.rest = buf.split(b"\r\n\r\n", 1)[1]
        self.n = 0
        self.events = []

    def _read(self, n):
        while len(self.rest) < n:
            c = self.s.recv(1 << 20)
            if not c:
                raise EOFError
            self.rest += c
        out, self.rest = self.rest[:n], self.rest[n:]
        return out

    def send(self, obj):
        data = json.dumps(obj).encode()
        hdr = bytearray([0x81])
        mask = os.urandom(4)
        n = len(data)
        if n < 126:
            hdr.append(0x80 | n)
        elif n < 65536:
            hdr.append(0x80 | 126); hdr += struct.pack(">H", n)
        else:
            hdr.append(0x80 | 127); hdr += struct.pack(">Q", n)
        self.s.sendall(bytes(hdr) + mask + bytes(b ^ mask[i % 4] for i, b in enumerate(data)))

    def recv(self):
        msg = b""
        while True:
            b0, b1 = self._read(2)
            n = b1 & 0x7F
            if n == 126:
                n = struct.unpack(">H", self._read(2))[0]
            elif n == 127:
                n = struct.unpack(">Q", self._read(8))[0]
            msg += self._read(n)
            if b0 & 0x80:
                return json.loads(msg)

    def call(self, method, **params):
        self.n += 1
        i = self.n
        self.send({"id": i, "method": method, "params": params})
        while True:
            m = self.recv()
            if m.get("id") == i:
                if "error" in m:
                    raise RuntimeError(f"{method}: {m['error']}")
                return m.get("result", {})
            self.events.append(m)


def launch(port, profile, w=1440, h=400):
    p = subprocess.Popen([CHROME, "--headless=new", f"--remote-debugging-port={port}", f"--user-data-dir={profile}",
                          f"--window-size={w},{h}", "--no-first-run", "--no-default-browser-check", "about:blank"],
                         stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    for _ in range(100):
        try:
            tabs = json.load(urllib.request.urlopen(f"http://127.0.0.1:{port}/json"))
            page = next(t for t in tabs if t["type"] == "page")
            return p, WS(page["webSocketDebuggerUrl"])
        except Exception:
            time.sleep(0.1)
    p.kill()
    raise RuntimeError("chrome did not start")


if len(sys.argv) < 4:
    sys.exit(__doc__)
BASE, N, OUT = sys.argv[1].rstrip("/"), int(sys.argv[2]), sys.argv[3]
KIND = sys.argv[4] if len(sys.argv) > 4 else "mouse"
os.makedirs(OUT, exist_ok=True)
hit = {}


def watch():
    r = urllib.request.urlopen(f"{BASE}/api/devices/{N}/window/stream", timeout=120)
    ev = None
    for raw in r:
        line = raw.decode("utf-8", "replace").rstrip("\n")
        if line.startswith("event:"):
            ev = line[6:].strip()
        elif line.startswith("data:") and ev == "hit":
            hit.update(json.loads(line[5:]))
            hit["_t"] = time.time()


def values():
    return json.load(urllib.request.urlopen(f"{BASE}/api/devices/{N}/component/synth/values"))


def changed(a, b):
    a, b = a.get("values", a), b.get("values", b)
    return {k: (a.get(k), b.get(k)) for k in set(a) | set(b) if a.get(k) != b.get(k)}


threading.Thread(target=watch, daemon=True).start()
proc, ws = launch(9341, os.path.join(OUT, "chrome"), 1440, 400)
fails = 0
try:
    ws.call("Page.enable")
    ws.call("Runtime.enable")
    ws.call("Emulation.setDeviceMetricsOverride", width=1440, height=400, deviceScaleFactor=1, mobile=KIND == "touch")
    if KIND == "touch":
        ws.call("Emulation.setTouchEmulationEnabled", enabled=True, maxTouchPoints=1)
    ws.call("Page.navigate", url=f"{BASE}/window.html?n={N}")
    time.sleep(3)
    r = ws.call("Runtime.evaluate", expression="JSON.stringify(document.querySelector('canvas').getBoundingClientRect())", returnByValue=True)
    rect = json.loads(r["result"]["value"])
    k = rect["width"] / 960.0

    def css(x, y):
        return rect["left"] + x * k, rect["top"] + y * k

    def shot(name):
        d = ws.call("Page.captureScreenshot", format="png")["data"]
        open(os.path.join(OUT, name), "wb").write(base64.b64decode(d))

    def drag(x, y, dx, dy, steps=8):
        x0, y0 = css(x, y)
        x1, y1 = css(x + dx, y + dy)
        if KIND == "touch":
            ws.call("Input.dispatchTouchEvent", type="touchStart", touchPoints=[{"x": x0, "y": y0}])
            for i in range(1, steps + 1):
                ws.call("Input.dispatchTouchEvent", type="touchMove", touchPoints=[{"x": x0 + (x1 - x0) * i / steps, "y": y0 + (y1 - y0) * i / steps}])
                time.sleep(0.02)
            ws.call("Input.dispatchTouchEvent", type="touchEnd", touchPoints=[])
        else:
            ws.call("Input.dispatchMouseEvent", type="mouseMoved", x=x0, y=y0)
            ws.call("Input.dispatchMouseEvent", type="mousePressed", x=x0, y=y0, button="left", buttons=1, clickCount=1)
            for i in range(1, steps + 1):
                ws.call("Input.dispatchMouseEvent", type="mouseMoved", x=x0 + (x1 - x0) * i / steps, y=y0 + (y1 - y0) * i / steps, button="left", buttons=1)
                time.sleep(0.02)
            ws.call("Input.dispatchMouseEvent", type="mouseReleased", x=x1, y=y1, button="left", buttons=0, clickCount=1)
        time.sleep(0.6)

    shot("0-before.png")
    grabs = [g for g in hit.get("grab", []) if len(g) == 2]
    zones = [g for g in hit.get("grab", []) if len(g) == 4]
    print(f"{len(grabs)} points, {len(zones)} stretches offered", flush=True)
    if KIND == "mouse" and grabs:
        x, y = css(grabs[0][0] + 2, grabs[0][1] + 1)
        ws.call("Input.dispatchMouseEvent", type="mouseMoved", x=x, y=y)
        time.sleep(0.2)
        c = ws.call("Runtime.evaluate", expression="document.querySelector('canvas').style.cursor", returnByValue=True)["result"]["value"]
        print("cursor over a point:", c, flush=True)
        if c != "grab":
            fails += 1
    for i, g in enumerate(grabs + zones):
        time.sleep(0.4)  # (the latest hit map: the points after the last drag)
        gs = [h for h in hit.get("grab", []) if len(h) == len(g)] or [g]
        g = gs[min(i if len(g) == 2 else i - len(grabs), len(gs) - 1)]
        x, y = (g[0], g[1]) if len(g) == 2 else (g[0] + g[2] / 2, g[1] + g[3] - 8)
        ch = {}
        for way in (1, -1):
            a = values()
            drag(x, y, 24 * way, -30 * way)
            ch = changed(a, values())
            if ch:
                break
        # (what a module derives from a control: Amino's layer copy, its state and revision, a DX's voice data)
        own = {k for k in ch if not any(t in k for t in ("preset", "mod_matrix_state", ":rev", ":data"))}
        bad = any("preset" in k for k in ch) or len(own) > 2 or hit.get("top_h") == 0
        print(f"{'point' if len(g) == 2 else 'stretch'} at {x:.0f},{y:.0f}: {sorted(own)}{'  <-- WRONG' if bad or not ch else ''}", flush=True)
        if not ch or bad:
            fails += 1
        shot(f"{i + 1}-after.png")
    print("page text:", ws.call("Runtime.evaluate", expression="document.body.innerText.slice(0,400)", returnByValue=True)["result"].get("value"), flush=True)
    for e in ws.events:
        if e.get("method") == "Runtime.exceptionThrown":
            print("EXC", json.dumps(e["params"]["exceptionDetails"])[:500], flush=True)
    st = json.load(urllib.request.urlopen(f"{BASE}/api/devices/{N}/window/state"))
    print("page says:", json.dumps(st.get("page"))[:300], flush=True)
finally:
    proc.kill()
print("FAILS", fails)
sys.exit(1 if fails else 0)
