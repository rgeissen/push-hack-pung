#!/usr/bin/env python3
"""tools/remote_test.py <built module folder> <a folder of the host's presets for it> [--shots <dir>] [--keep]
The page against the real engine, with a real pointer and no Move: a stand-in for Schwung's manager on this
machine. The engine (the Move's build, in its container, behind remote/dev/console.c) is driven by the page in a
browser engine (WebKit): the stand-in hands the page the state's plain fields at once and a quarter of a second
after the last write of a gesture, as the manager does, serves the module's files, and takes the page's writes.
Checked: the page builds from a real state, every control is there, a knob dragged is the engine's value in the
engine's own words, a switch and a list are, a sound of the Library loads with what it carries and the page
follows, the pictures draw, and nothing sticks out on a phone."""
import functools, http.server, json, os, shutil, subprocess, sys, tempfile, threading, time, urllib.parse

mod = os.path.abspath(sys.argv[1]); presets = os.path.abspath(sys.argv[2])
shots = sys.argv[sys.argv.index("--shots") + 1] if "--shots" in sys.argv else None
here = os.path.dirname(os.path.abspath(__file__)); root = os.path.abspath(os.path.join(here, "..", "..", ".."))
work = tempfile.mkdtemp(prefix="vivace-page-")
tree = os.path.join(work, "schwung", "modules", "sound_generators")
os.makedirs(tree); shutil.copytree(mod, os.path.join(tree, "vivace"))
os.makedirs(os.path.join(work, "schwung", "presets")); shutil.copytree(presets, os.path.join(work, "schwung", "presets", "vivace"))
shutil.copy(os.path.join(here, "..", "remote", "dev", "console.c"), os.path.join(work, "console.c"))
schwung = os.environ.get("SCHWUNG", os.path.join(root, "build", "deps", "schwung-vst"))
eng = subprocess.Popen(["docker", "run", "--rm", "-i", "--platform", "linux/arm64", "-v", work + ":/w", "-v", schwung + ":/schwung:ro",
                        "push-hack-pung-move-modules", "bash", "-c",
                        "gcc -O1 -I/schwung/src -o /tmp/console /w/console.c -ldl -lpthread && cd /w/schwung/modules/sound_generators && exec /tmp/console vivace"],
                       stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
lock = threading.Lock()
def get(key):
    with lock:
        eng.stdin.write(("G %s\n" % key).encode()); eng.stdin.flush()
        line = eng.stdout.readline()
        if not line.strip():
            return "{}"  # (the engine has stopped: a late poll of the page's)
        n = int(line); v = eng.stdout.read(n); eng.stdout.read(1)
        return v.decode("utf-8", "replace")
def put(key, value):
    with lock:
        eng.stdin.write(("S %s\t%s\n" % (key, value)).encode()); eng.stdin.flush()
for _ in range(200):
    if get("state").startswith("{"): break
    time.sleep(0.1)
else: sys.exit("the engine did not come up")

seq = 0; pushes = []; timer = None; writes = []
def flat():
    out = {}
    for k, v in json.loads(get("state")).items():
        if isinstance(v, str): out["synth:" + k] = v
        elif isinstance(v, bool): out["synth:" + k] = "1" if v else "0"
        elif isinstance(v, (int, float)): out["synth:" + k] = ("%f" % v).rstrip("0").rstrip(".") if isinstance(v, float) else str(v)
    return out
def push():
    global seq
    seq += 1; pushes.append((seq, flat()))
    del pushes[:-20]
BRIDGE = r"""
(function () {
  var cbs = [], since = 0;
  function poll() {
    fetch("/bridge/poll?since=" + since).then(function (r) { return r.json(); }).then(function (d) {
      d.forEach(function (p) { since = p[0]; cbs.forEach(function (f) { f(p[1]); }); });
    }).catch(function () {}).then(function () { setTimeout(poll, 80); });
  }
  window.schwungRemote = { component: "synth",
    onParamChange: function (f) { cbs.push(f); if (cbs.length === 1) poll(); },
    setParam: function (k, v) { fetch("/bridge/set", { method: "POST", body: JSON.stringify([k, String(v)]) }); },
    getParam: function () { return Promise.resolve(undefined); }, getHierarchy: function () { return Promise.resolve(null); },
    getChainParams: function () { return Promise.resolve(null); } };
})();
"""
class H(http.server.SimpleHTTPRequestHandler):
    def log_message(self, *a): pass
    def answer(self, body, kind="application/json"):
        b = body if isinstance(body, bytes) else body.encode()
        self.send_response(200); self.send_header("Content-Type", kind); self.send_header("Content-Length", str(len(b))); self.send_header("Cache-Control", "no-store"); self.end_headers(); self.wfile.write(b)
    def do_GET(self):
        u = urllib.parse.urlparse(self.path); q = urllib.parse.parse_qs(u.query)
        if u.path == "/static/schwung-remote-api.js": return self.answer(BRIDGE, "text/javascript")
        if u.path == "/bridge/poll":
            if not pushes: push()
            return self.answer(json.dumps([p for p in pushes if p[0] > int(q.get("since", ["0"])[0])]))
        if u.path == "/bridge/get": return self.answer(get(q["key"][0]), "text/plain")
        if u.path == "/": self.path = "/web_ui.html"
        return super().do_GET()
    def do_POST(self):
        global timer
        k, v = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        writes.append((k, v)); put(k.split(":", 1)[1], v)
        if timer: timer.cancel()
        timer = threading.Timer(0.25, push); timer.start()   # the manager: the state again, a quarter second after the last write
        self.answer("{}")
srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), functools.partial(H, directory=os.path.join(tree, "vivace")))
threading.Thread(target=srv.serve_forever, daemon=True).start()
url = "http://127.0.0.1:%d/" % srv.server_address[1]
if "--keep" in sys.argv:
    print(url); input("the page is up; Enter ends it ")

from playwright.sync_api import sync_playwright
bad = []
# Pung on the same Move, as the page asks it (http://<the page's host>:7720): a stand-in of the network's calls,
# answering the page's origin as Pung on a Move does (src/sitecors.go, schwungOrigin). Its sounds are Vivace's
# presets of the folder given; taking one says its name, and the engine loads it from the Library by that name.
NET_OBJS = [{"id": "%064x" % (i + 1), "kind": "preset", "module": "vivace", "name": n, "by": "Lucy Blake", "certified": True,
             "clip": False, "here": False} for i, n in enumerate(sorted(f[:-5] for f in os.listdir(presets) if f.endswith(".json")))]
NET_TAKEN = []
def pung_route(route):
    u = urllib.parse.urlparse(route.request.url); hdr = {"Access-Control-Allow-Origin": route.request.headers.get("origin", "*"), "Content-Type": "application/json"}
    if route.request.method == "OPTIONS":
        return route.fulfill(status=204, headers=dict(hdr, **{"Access-Control-Allow-Methods": "GET, POST", "Access-Control-Allow-Headers": "Content-Type"}))
    if u.path == "/api/network":
        return route.fulfill(status=200, headers=hdr, body=json.dumps({"ok": True, "member": True, "index_url": "", "shares": {"presets": True}}))
    if u.path == "/api/network/find":
        q = urllib.parse.parse_qs(u.query)
        if q.get("module") != ["vivace"]:
            NET_TAKEN.append("asked for another instrument")
        return route.fulfill(status=200, headers=hdr, body=json.dumps({"ok": True, "objects": NET_OBJS, "total": len(NET_OBJS)}))
    if u.path == "/api/network/take":
        b = json.loads(route.request.post_data or "{}")
        o = next((x for x in NET_OBJS if x["id"] == b.get("id")), None)
        NET_TAKEN.append(o["name"] if o else "?")
        return route.fulfill(status=200, headers=hdr, body=json.dumps({"ok": True, "name": o["name"] if o else ""}))
    return route.fulfill(status=404, headers=hdr, body="{}")
def check(ok, what):
    print(("ok    " if ok else "FAIL  ") + what)
    if not ok: bad.append(what)
with sync_playwright() as p:
    b = p.webkit.launch(); errs = []
    pg = b.new_page(viewport={"width": 1280, "height": 860}, device_scale_factor=2)
    pg.route("**://127.0.0.1:7720/**", pung_route)
    pg.on("pageerror", lambda e: errs.append(str(e))); pg.on("console", lambda m: errs.append(m.text) if m.type == "error" else None)
    pg.goto(url); pg.wait_for_selector(".tab", timeout=15000); pg.wait_for_timeout(600)
    check(pg.evaluate("document.querySelectorAll('.c').length") == 428 and pg.evaluate("document.querySelectorAll('.card').length") == 59, "the page builds from the engine's state: 59 cards, 428 controls")
    name0 = pg.inner_text("#sound-name").strip(); check(name0 == json.loads(get("state"))["name"], "the head names the engine's sound (%s)" % name0)
    # a knob, dragged with the pointer
    pg.click('.tab[data-tab="filter"]'); pg.wait_for_timeout(250)
    k = pg.locator('svg.knob[aria-label="Filter 1 Cutoff"]').first; box = k.bounding_box()
    before = get("filter_1_cutoff")
    pg.mouse.move(box["x"] + box["width"] / 2, box["y"] + box["height"] / 2); pg.mouse.down(); pg.mouse.move(box["x"] + box["width"] / 2, box["y"] - 40, steps=8); pg.mouse.up()
    pg.wait_for_timeout(700)
    after = get("filter_1_cutoff"); shown = k.get_attribute("aria-valuetext")
    lists = json.loads(get("value_lists")) if get("value_lists").startswith(("{", "[")) else None
    check(after != before and float(after) > float(before), "a knob dragged upward raises the engine's value (%s -> %s)" % (before, after))
    pg.wait_for_timeout(500)
    check(k.get_attribute("aria-valuetext") == shown and "Hz" in shown, "the page keeps the value after the engine's state came back (%s)" % shown)
    # a switch and a list
    sw = pg.locator('button.sw[aria-label="Filter 1 On"]').first; was = get("filter_1_on"); sw.click(); pg.wait_for_timeout(500)
    check(get("filter_1_on") != was, "a switch pressed switches the engine (%s -> %s)" % (was, get("filter_1_on")))
    sel = pg.locator('select[aria-label="Filter 1 Type"]').first; sel.select_option("11"); pg.wait_for_timeout(500)
    check(get("filter_1_type") == "11", "a list's choice is the engine's (filter type %s)" % get("filter_1_type"))
    # a sound of the Library, with what it carries
    pg.click('.tab[data-tab="sounds"]'); pg.wait_for_timeout(300)
    pg.locator(".bank", has_text="Library").click(); pg.wait_for_timeout(200)
    rows = pg.locator(".row .go"); n = rows.count(); want = rows.nth(n - 1).inner_text().strip()
    rows.nth(n - 1).click()
    ok = False
    for _ in range(60):
        pg.wait_for_timeout(200)
        s = json.loads(get("state"))
        if s["name"] and pg.inner_text("#sound-name").strip() == want and not pg.locator("#status .busy").count() and s.get("ui_busy") == 0 and s["file"].startswith("carried/"): ok = True; break
    check(ok, "a sound of the Library pressed is loaded by the engine with what it carries, and the head follows (%s, %s)" % (want, json.loads(get("state"))["file"]))
    check(pg.locator(".row.cur .go").inner_text().strip() == want, "the list marks it")
    pg.fill(".find input", want[:5]); pg.wait_for_timeout(200)
    check(pg.locator(".row .go").count() >= 1 and pg.evaluate("document.activeElement && document.activeElement.tagName") == "INPUT", "the search finds it and keeps the cursor")
    # the network, where Pung runs on this Move: Vivace's sounds alone, taken and loaded with one press
    pg.fill(".find input", ""); pg.wait_for_timeout(200)
    net = pg.locator(".bank.net")
    check(net.count() == 1, "a Network bank, as Pung answers on this Move")
    if net.count():
        net.click(); pg.wait_for_timeout(800)
        rows = pg.locator(".nrow")
        check(rows.count() == len(NET_OBJS) and "asked for another instrument" not in NET_TAKEN, "the network's rows are Vivace's sounds alone (%d)" % rows.count())
        first = NET_OBJS[0]["name"]
        pg.locator(".nrow", has_text=first).locator(".take").click()
        ok = False
        for _ in range(60):
            pg.wait_for_timeout(200)
            if json.loads(get("state"))["name"] == first and pg.inner_text("#sound-name").strip() == first: ok = True; break
        check(ok and NET_TAKEN[-1:] == [first], "Take & load: Pung is asked to take it, and the engine loads it from the Library by its name (%s)" % first)
    pg.click('.tab[data-tab="osc"]'); pg.wait_for_timeout(400)
    inked = pg.evaluate("""Array.from(document.querySelectorAll('[data-pane=osc] canvas')).filter(c => { var d = c.getContext('2d').getImageData(0, 0, c.width, c.height).data, n = 0; for (var i = 3; i < d.length; i += 4) if (d[i]) n++; return n > 200; }).length""")
    check(inked >= 3, "the oscillators' tables are drawn from the engine's file (%d pictures)" % inked)
    pg.click('.tab[data-tab="matrix"]'); pg.wait_for_timeout(300)
    routes = pg.locator(".rt:not(.h)").count(); check(routes == len(json.loads(get("mod_routes")) or []), "the routes are the engine's (%d)" % routes)
    if shots:
        os.makedirs(shots, exist_ok=True)
        for t in ("sounds", "play", "osc", "filter", "env", "lfo", "fx", "matrix", "voice"):
            pg.click('.tab[data-tab="%s"]' % t); pg.wait_for_timeout(300); pg.screenshot(path=os.path.join(shots, "wide-%s.png" % t))
    ph = b.new_page(viewport={"width": 390, "height": 844}, device_scale_factor=2); ph.goto(url); ph.wait_for_selector(".tab", timeout=15000)
    for t in ("sounds", "osc", "matrix"):
        ph.click('.tab[data-tab="%s"]' % t); ph.wait_for_timeout(300)
        over = ph.evaluate("Array.from(document.querySelectorAll('body *')).filter(e => e.getBoundingClientRect().right > innerWidth + 1 && !e.closest('.tabs') && !e.closest('.banks')).length")
        check(over == 0, "on a phone nothing sticks out (%s)" % t)
        if shots: ph.screenshot(path=os.path.join(shots, "phone-%s.png" % t))
    check(not errs, "no script error" + (": " + errs[0] if errs else ""))
    check(not any(k.endswith("resubscribe") for k, _ in writes), "the page never asks the host to build it anew")
    b.close()
try:
    eng.stdin.write(b"Q\n"); eng.stdin.flush(); eng.wait(timeout=10)
except Exception: eng.kill()
shutil.rmtree(work, ignore_errors=True)
print("PASS: the page against the engine" if not bad else "FAILED: %d" % len(bad)); sys.exit(1 if bad else 0)
