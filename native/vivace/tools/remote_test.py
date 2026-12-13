#!/usr/bin/env python3
"""tools/remote_test.py <built module folder> <a folder of the host's presets for it> [--shots <dir>] [--keep]
The page against the real engine, with a real pointer and no Move: a stand-in for Schwung's manager on this
machine. The engine (the Move's build, in its container, behind remote/dev/console.c) is driven by the page in a
browser engine (WebKit): the stand-in hands the page the state's plain fields at once and a quarter of a second
after the last write of a gesture, as the manager does, serves the module's files, and takes the page's writes.
Checked: the page builds from a real state, every control is there, a knob dragged is the engine's value in the
engine's own words, a switch and a list are, a sound of the Library loads with what it carries and the page
follows, the pictures draw, the modulation matrix makes, changes, moves and removes routes in the engine (every
slot of 64, a reused slot at its defaults), and nothing sticks out on a phone."""
import functools, http.server, json, os, re, shutil, subprocess, sys, tempfile, threading, time, urllib.parse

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
    # and a control whose parameter a Move's host is not told of (LFO 6: past the 256 it keeps): the page sends it
    # through ui_set, and it is the engine's all the same
    pg.click('.tab[data-tab="lfo"]'); pg.wait_for_timeout(600)
    sel6 = pg.locator('select[aria-label="LFO 6 Sync"]').first; was6 = get("lfo_6_sync")
    other6 = "0" if was6.split(".")[0] != "0" else "2"
    sel6.select_option(other6); pg.wait_for_timeout(600)
    check(get("lfo_6_sync").split(".")[0] == other6, "a later parameter (LFO 6 Sync) set on the page is the engine's (%s -> %s)" % (was6, get("lfo_6_sync")))
    check(any(k.endswith(":ui_set") and "lfo_6_sync=" in v for k, v in writes), "and it went through ui_set, not by a key the host does not know")
    pg.click('.tab[data-tab="filter"]'); pg.wait_for_timeout(400)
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
    # the modulation matrix: every route the engine has, a new one made, its depth, its polarity, moved, removed
    def eroutes(): return json.loads(get("mod_routes")) or []
    def uimod():
        out = {}
        for e in (json.loads(get("state")).get("ui_mod") or "").split(";"):
            f = e.split(":")
            if len(f) >= 2: out[int(f[0])] = (float(f[1]), len(f) > 2 and f[2] == "1")
        return out
    def until(f, n=40):
        for _ in range(n):
            pg.wait_for_timeout(150)
            if f(): return True
        return False
    ROW = ".rt:not(.h):not(.new):not(.asked)"
    def rowof(slot):
        r = pg.locator(ROW).filter(has=pg.locator(".i", has_text=re.compile("^%d$" % slot))).first
        r.scroll_into_view_if_needed(); return r
    # a sound of the Library with the most routes (most fill more than the 16 slots the host's controls reach)
    def nroutes(f):
        try: d = json.load(open(os.path.join(presets, f)))
        except Exception: return 0
        def find(o):
            if isinstance(o, dict):
                if isinstance(o.get("modulations"), list): return o["modulations"]
                for v in o.values():
                    r = find(v)
                    if r: return r
            elif isinstance(o, str) and o.startswith("{"):
                try: return find(json.loads(o))
                except Exception: return None
            return None
        return sum(1 for m in (find(d) or []) if isinstance(m, dict) and m.get("source"))
    files = sorted((f for f in os.listdir(presets) if f.endswith(".json")), key=nroutes)
    def load_named(name):
        pg.click('.tab[data-tab="sounds"]'); pg.wait_for_timeout(300)
        pg.locator(".bank", has_text="Library").click(); pg.wait_for_timeout(200)
        pg.locator(".row .go", has_text=name).first.click()
        check(until(lambda: json.loads(get("state"))["name"] == name and json.loads(get("state")).get("ui_busy") == 0 and pg.inner_text("#sound-name").strip() == name, 80),
              "a Library sound loaded (%s, %d routes)" % (name, nroutes(name + ".json")))
        pg.click('.tab[data-tab="matrix"]'); pg.wait_for_timeout(300)
        until(lambda: pg.locator(ROW).count() == len(eroutes()))
    full = [f for f in files if nroutes(f) >= 64]
    if full:   # every slot in use: nothing more can be made, and the page says why
        load_named(full[0][:-5])
        check(pg.locator(".rt.new .add").is_disabled() and "All 64 slots" in pg.inner_text(".rt.new .why"), "a sound with all 64 slots routed offers no new route, and says why")
    load_named(next(f for f in reversed(files) if 16 < nroutes(f) < 60)[:-5])
    er = eroutes(); routes = pg.locator(ROW).count()
    check(routes == len(er), "the routes are the engine's (%d)" % routes)
    um = uimod()
    check(set(um) == set(r["i"] for r in er), "every route's depth and polarity come with the state, all 64 slots (%d)" % len(um))
    high = [r for r in er if r["i"] > 16]
    if high:   # a route beyond the 16 the host's controls reach: its depth dragged on the page is the engine's
        r = high[0]; bx = rowof(r["i"]).locator(".bar").bounding_box()
        pg.mouse.click(bx["x"] + bx["width"] * 0.85, bx["y"] + bx["height"] / 2)
        check(until(lambda: abs(uimod().get(r["i"], (9,))[0] - 0.7) < 0.03), "a route in slot %d (beyond 16) takes its depth from the page (%s)" % (r["i"], uimod().get(r["i"])))
    else:
        check(False, "the sound under test has a route beyond slot 16")
    taken = set((x["src"], x["dst"]) for x in er)
    src, dst, dst2 = "lfo_3", "filter_1_cutoff", "filter_2_cutoff"
    for s_, d_ in (("lfo_3", "filter_1_cutoff"), ("lfo_4", "filter_1_resonance"), ("random_2", "osc_2_level")):
        if (s_, d_) not in taken and (s_, dst2) not in taken: src, dst = s_, d_; break
    n0 = len(er)
    pg.select_option(".rt.new select[aria-label='Modulation source']", src)
    pg.select_option(".rt.new select[aria-label='Modulation target']", dst)
    pg.click(".rt.new .add")
    check(until(lambda: any(x["src"] == src and x["dst"] == dst for x in eroutes())), "Add makes the route in the engine (%s -> %s)" % (src, dst))
    check(until(lambda: pg.locator(ROW).count() == n0 + 1 and pg.locator(".rt.asked").count() == 0), "the page shows it as the engine's, nothing waiting (%d rows)" % pg.locator(ROW).count())
    made = next(x for x in eroutes() if x["src"] == src and x["dst"] == dst); slot = made["i"]
    check(abs(uimod().get(slot, (0,))[0] - 0.5) < 0.01 and not uimod()[slot][1], "a new route starts at +50%, one way")
    pg.select_option(".rt.new select[aria-label='Modulation source']", src)
    pg.select_option(".rt.new select[aria-label='Modulation target']", dst)
    check(pg.locator(".rt.new .add").is_disabled() and "Already routed" in pg.inner_text(".rt.new .why"), "the same route twice is not offered")
    row = rowof(slot)
    row.scroll_into_view_if_needed(); bx = row.locator(".bar").bounding_box()
    pg.mouse.move(bx["x"] + bx["width"] * 0.6, bx["y"] + bx["height"] / 2); pg.mouse.down()
    pg.mouse.move(bx["x"] + bx["width"] * 0.25, bx["y"] + bx["height"] / 2, steps=6); pg.mouse.up()
    check(until(lambda: abs(uimod()[slot][0] + 0.5) < 0.03), "its depth dragged to -50%% is the engine's (%s)" % (uimod()[slot],))
    said = "%+d%%" % round(uimod()[slot][0] * 100)
    check(row.locator(".amt").inner_text().strip() == said, "the page says what the engine has (%s)" % said)
    row.locator(".pol").click()
    check(until(lambda: uimod()[slot][1]), "the polarity pressed: both ways, in the engine")
    pg.wait_for_timeout(1000)
    check(row.locator(".pol").get_attribute("aria-pressed") == "true" and row.locator(".pol").inner_text().strip() == "BI" and row.locator(".amt").inner_text().strip() == "±%d%%" % abs(round(uimod()[slot][0] * 100)),
          "the page keeps both after the engine's state came back (BI, %s)" % row.locator(".amt").inner_text().strip())
    row.locator("select[aria-label='Modulation target']").select_option(dst2)
    def moved_now():
        m = next((x for x in eroutes() if x["src"] == src and x["dst"] == dst2), None)
        return m if m and m["i"] in uimod() and not any(x["src"] == src and x["dst"] == dst for x in eroutes()) else None
    ok = until(lambda: moved_now() is not None)
    moved = moved_now()
    check(ok and moved and abs(uimod()[moved["i"]][0] + 0.5) < 0.03 and uimod()[moved["i"]][1], "To changed: the route leads to %s with its depth and polarity, and no longer to %s" % (dst2, dst))
    until(lambda: pg.locator(".rt.asked").count() == 0 and pg.locator(ROW).count() == n0 + 1)
    slot = moved["i"]
    rowof(slot).locator(".del").click()
    check(until(lambda: not any(x["src"] == src for x in eroutes() if x["dst"] in (dst, dst2)) and len(eroutes()) == n0), "remove takes it out of the engine")
    check(until(lambda: pg.locator(ROW).count() == n0), "and off the page")
    # the slot it left, made anew: nothing of the old route's (its polarity was both ways)
    pg.select_option(".rt.new select[aria-label='Modulation source']", src)
    pg.select_option(".rt.new select[aria-label='Modulation target']", dst)
    pg.click(".rt.new .add")
    check(until(lambda: any(x["src"] == src and x["dst"] == dst for x in eroutes())), "a route made again")
    again = next(x for x in eroutes() if x["src"] == src and x["dst"] == dst)
    check(again["i"] == slot and not uimod()[again["i"]][1] and abs(uimod()[again["i"]][0] - 0.5) < 0.01,
          "in the slot the removed one left (%d), at its defaults: +50%%, one way" % again["i"])
    st_ = json.loads(get("state"))
    check(any(m[0] == again["i"] and m[1] == src and m[2] == dst for m in st_.get("mods", [])), "the sound's state keeps the routes as they now are (a Set saved has them)")
    rowof(again["i"]).locator(".del").click()
    check(until(lambda: len(eroutes()) == n0), "and removed again, the sound routes as it did")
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
    # every key the page wrote is one its host is told of. A Move's host (Schwung's chain host) keeps 256 of a module's
    # parameters, and a write of any other key is a dropout of the whole Move: it reads the module's list again inside
    # the audio callback (docs/NATIVE-MODULES.md, "What a Move's host is told of"; found on the owner's Move,
    # 2026-12-13, where a sound change from this page wrote load and seven ui_poke). The engine's own chain_params is
    # what the host is told.
    told = {p["key"] for p in json.loads(get("chain_params"))}
    wrote = {k.split(":", 1)[1] for k, _ in writes}
    check(len(told) <= 256, "the engine tells a Move's host of %d parameters (256 is what it keeps)" % len(told))
    check(not (wrote - told), "the page wrote no key its host is not told of: %s" % sorted(wrote - told)[:6])
    carried = {x.split("=")[0] for k, v in writes if k.endswith(":ui_set") for x in v.split(";") if "=" in x}
    check(carried and not (carried & told), "what the page sent through ui_set are parameters the host is not told of (%d of them)" % len(carried))
    check(any(k in told for k in wrote if k not in ("ui_set", "ui_poke", "load", "load_library", "mod_set", "mod_amount", "mod_bipolar", "mod_clear")),
          "and a parameter the host knows was written by its own key")
    b.close()
try:
    eng.stdin.write(b"Q\n"); eng.stdin.flush(); eng.wait(timeout=10)
except Exception: eng.kill()
shutil.rmtree(work, ignore_errors=True)
print("PASS: the page against the engine" if not bad else "FAILED: %d" % len(bad)); sys.exit(1 if bad else 0)
