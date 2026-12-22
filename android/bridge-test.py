#!/usr/bin/python3
"""android/bridge-test.py [pictures folder]: Pung's page as the Android app shows it, in Chromium (the engine of Android's web view)
at a tablet's and a phone's size: assets/bridge.js itself, with the app's half of it (WebBridge.kt) stood in for as that
half behaves: requests are answered without their bodies being visible, a body only by the key it was left under, streams
over the port. Pung is the stand-in's behind the door (bash android/standin.sh door), its Rack holding an instrument."""
import base64, json, os, sys, threading, urllib.request, urllib.error
from playwright.sync_api import sync_playwright

DOOR = os.environ.get("DOOR", "http://127.0.0.1:7870")
ORIGIN = "https://pung.app.internal"
HERE = os.path.dirname(os.path.abspath(__file__))
OUT = sys.argv[1] if len(sys.argv) > 1 else os.path.join(HERE, "../build/android/shots")
bad = 0

# the app's half: PungApp (calls that return at once) and PungPort (messages), as Android puts them into a page
APP = """(() => {
  const door = %s, real = window.fetch.bind(window), live = new Map();
  window.__said = []; window.__bodies = 0;
  window.PungApp = { handlers: () => "%s", body: (k, b) => { window.__bodies++; window.__body(k, b); }, beacon: (p) => window.__beacon(p) };
  const tell = (t) => port.onmessage && port.onmessage({ data: t });
  const port = window.PungPort = { onmessage: null, postMessage: (s) => {
    const m = JSON.parse(s);
    if (m.to === "stop") { const c = live.get(m.id); live.delete(m.id); if (c) c.abort(); return; }
    if (m.to !== "stream") { window.__said.push(m); return; }
    const c = new AbortController(); live.set(m.id, c);
    real(door + m.path, { signal: c.signal }).then(async (r) => {
      tell(m.id + " h " + r.status);
      const rd = r.body.getReader(), dec = new TextDecoder();
      for (;;) { const { done, value } = await rd.read(); if (done) break; tell(m.id + " d " + dec.decode(value, { stream: true })); }
      tell(m.id + " e");
    }).catch(() => { if (live.has(m.id)) tell(m.id + " e"); });
  } };
})();"""


def check(name, ok, more=""):
    global bad
    print(("ok   " if ok else "FAIL ") + name + (f"   {more}" if more and not ok else ""), flush=True)
    bad += not ok


def ask(method, path, body=None):
    r = urllib.request.Request(DOOR + path, method=method, data=body)
    try:
        with urllib.request.urlopen(r, timeout=60) as a:
            return a.status, a.headers.get("Content-Type", ""), a.read()
    except urllib.error.HTTPError as e:
        return e.code, e.headers.get("Content-Type", ""), e.read()


def js(path):
    return json.loads(ask("GET", path)[2])


class Face:
    """a page of the app: its web view"""
    def __init__(self, browser, w, h, touch, handlers="pung,pungApp"):
        self.ctx = browser.new_context(viewport={"width": w, "height": h}, has_touch=touch, is_mobile=touch and w < 600, device_scale_factor=2)
        self.page = p = self.ctx.new_page()
        self.bodies, self.beacons, self.errors, self.outside, self.bodiless = {}, [], [], set(), []
        p.expose_function("__body", lambda k, b: self.bodies.__setitem__(k, self.bodies.get(k, b"") + base64.b64decode(b)))
        p.expose_function("__beacon", lambda x: self.beacons.append(x))
        p.on("pageerror", lambda e: self.errors.append(str(e)))
        p.add_init_script(APP % (json.dumps(DOOR), handlers))
        p.add_init_script(path=os.path.join(HERE, "app/src/main/assets/bridge.js"))
        p.route("**/*", self.answer)

    def answer(self, route):
        q = route.request
        if q.url.startswith(DOOR): return route.continue_()
        if not q.url.startswith(ORIGIN): self.outside.add(q.url); return route.abort()
        key, body = q.headers.get("x-pung-body"), None
        if q.method not in ("GET", "HEAD"):
            if q.post_data: self.bodiless.append(q.method + " " + q.url)   # (Android would have dropped it)
            if key: body = self.bodies.pop(key, None)
            if key and body is None: self.bodiless.append("no body left for " + q.url)
        code, kind, data = ask(q.method, q.url[len(ORIGIN):], body if body is not None else (b"" if q.method == "POST" else None))
        route.fulfill(status=code, headers={"Content-Type": kind, "Cache-Control": "no-store"}, body=data)

    def open(self, path, wait=1200):
        self.page.goto(ORIGIN + path); self.page.wait_for_timeout(wait)

    def shot(self, name): self.page.screenshot(path=os.path.join(OUT, f"page-{name}.png"))

    def wide(self):   # what sticks out of the screen sideways
        return self.page.evaluate("document.scrollingElement.scrollWidth - innerWidth")

    def done(self, what):
        check(what + ": no error in the page", not self.errors, "; ".join(self.errors[:3]))
        check(what + ": every body went by the app", not self.bodiless, "; ".join(self.bodiless[:3]))
        if self.outside: print("     asked outside:", ", ".join(sorted(self.outside))[:300])
        self.ctx.close()


def main():
    os.makedirs(OUT, exist_ok=True)
    devices = [d for c in js("/api/rack")["chains"] for d in c["devices"]]
    n = next(d["n"] for d in devices if d["module"] == "braids")
    with sync_playwright() as pw:
        b = pw.chromium.launch(args=["--disable-web-security"])   # (the door is another origin; the app's Pung is not)
        for name, w, h, touch in (("pad", 1010, 800, True), ("phone", 411, 760, True)):
            f = Face(b, w, h, touch)
            for sec in ("modules", "library", "stacks", "setup"):
                f.open("/#" + sec, 1500)
                f.shot(f"{name}-{sec}")
                words = f.page.evaluate("document.body.innerText")
                check(f"{name} {sec}: drawn", len(words) > 150, words[:80])
                check(f"{name} {sec}: no bar of its own", f.page.evaluate("(() => { const b = document.querySelector('header.bar'); return !b || b.getBoundingClientRect().height === 0; })()"))
                check(f"{name} {sec}: nothing beside the screen", f.wide() <= 1, f"{f.wide()} px")
                f.page.goto("about:blank")
            f.done(name)
            f = Face(b, w - 40, 420, touch, "pung,drawn")
            f.open(f"/strips.html?n={n}", 1800); f.shot(f"{name}-strips")
            check(f"{name} strips: the first frame came over the port", any(m["to"] == "drawn" for m in f.page.evaluate("__said")), str(f.page.evaluate("__said"))[:200])
            check(f"{name} strips: nothing beside the screen", f.wide() <= 1, f"{f.wide()} px")
            # a finger on a knob of the panel: Pung has the new value
            key = "/api/devices/%d/param?key=synth:timbre" % n
            ask("POST", key.split("?")[0], b'{"key":"synth:timbre","value":"0.3"}'); f.page.wait_for_timeout(300)
            old = js(key)
            boxes = f.page.evaluate("[...document.querySelectorAll('canvas')].map(c => { const r = c.getBoundingClientRect(); return [r.x, r.y, r.width, r.height]; }).filter(r => r[2] > 200)")
            check(f"{name} strips: a strip is drawn six to one", bool(boxes) and abs(boxes[0][2] / boxes[0][3] - 6) < 0.2, str(boxes))
            if boxes:
                x, y, bw, bh = boxes[0]
                f.page.mouse.move(x + bw * 0.27, y + bh * 0.3); f.page.mouse.down()
                f.page.mouse.move(x + bw * 0.27, y + bh * 0.3 - 40, steps=6); f.page.mouse.up(); f.page.wait_for_timeout(500)
                new = js(key)
                check(f"{name} strips: a drag on Timbre reaches Pung", new != old, f"{old} {new}")
            f.done(name + " strips")
        # a big body in parts, and what comes back is what went
        f = Face(b, 800, 600, False); f.open("/", 800)
        got = f.page.evaluate("""async () => { const b = new Uint8Array(1500000).map((_, i) => i * 7 %% 251);
            const r = await fetch('/api/none', { method: 'POST', body: b }); return [r.status, __bodies]; }""".replace("%%", "%"))
        check("a body of 1.5 MB is left in parts", got[1] >= 4, str(got))
        f.ctx.close(); b.close()
    print("all ok" if not bad else f"{bad} failed")
    sys.exit(bad > 0)


main()
