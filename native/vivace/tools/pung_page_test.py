#!/usr/bin/env python3
"""tools/pung_page_test.py <a folder of Vivace presets (Pung's preset files)>   (on a Mac, after macos/build.sh and
macos/build-pack.py vivace)

Vivace's page in Pung's own page, as tools/remote_test.py holds it in Schwung's Remote UI: one page wherever Vivace
runs. A Pung of its own (a copy of build/macos/dist, its launch agent live.pung.page, port 7743, data in
~/Library/Application Support/PungPage, all removed afterwards; the player's Pung is never touched) with the Mac's
Vivace as its only instrument; a device of it made by core's test host (build/macos/playtest), so the engine renders
as in Live; Pung's page opened in a browser engine (WebKit) with a real pointer. Checked: the device shows Vivace's
own page through Pung's bridge (the state's fields and the page's own, ui_state, as Schwung hands them), its
controls are the engine's, and the modulation matrix makes, changes, moves and removes routes in the engine, every
slot of 64, in the order the page wrote them (Pung's bridge merges a parameter's writes, never a command's)."""
import json, os, re, shutil, subprocess, sys, time, urllib.request

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", "..", ".."))
DIST = os.path.join(ROOT, "build/macos/dist")
PACK = os.path.join(ROOT, "build/macos/pack")
RUN = os.path.join(ROOT, "build/macos/pagecheck")
DATA = os.path.expanduser("~/Library/Application Support/PungPage")
PLAYTEST = os.path.join(ROOT, "build/macos/playtest")
PORT, LABEL = 7743, "live.pung.page"
presets = os.path.abspath(sys.argv[1])
shots = sys.argv[sys.argv.index("--shots") + 1] if "--shots" in sys.argv else None


def api(path, body=None, timeout=10):
    req = urllib.request.Request("http://127.0.0.1:%d%s" % (PORT, path), data=json.dumps(body).encode() if body is not None else None,
                                 headers={"Content-Type": "application/json"} if body is not None else {})
    with urllib.request.urlopen(req, timeout=timeout) as r:
        return json.load(r)


def env():
    return dict(os.environ, PUNG_AGENT_LABEL=LABEL, PUNG_AGENT_LOG=RUN + "/pung.log",
                PUNG_AGENT_ENV="PUNG_PACK_URL=http://127.0.0.1:1/x PUNG_RELEASE_URL=http://127.0.0.1:1/x")


def stop():
    subprocess.run([RUN + "/app/pung", "-agent", "remove"], env=env(), capture_output=True)


for d in (RUN, DATA):
    if os.path.isdir(d):
        shutil.rmtree(d)
os.makedirs(RUN + "/app/modules/sound_generators")
os.makedirs(DATA)
for f in ("pung", "libpungpaths.dylib", "livedevice.so"):
    shutil.copy2(os.path.join(DIST, f), RUN + "/app/" + f)
os.symlink(os.path.join(ROOT, "overrides"), RUN + "/app/overrides")
shutil.copytree(os.path.join(PACK, "modules", "sound_generators", "vivace"), RUN + "/app/modules/sound_generators/vivace")
for kind in os.listdir(os.path.join(DIST, "modules")):   # the chain host and what a Pung has built in
    src = os.path.join(DIST, "modules", kind)
    if os.path.isdir(src):
        shutil.copytree(src, RUN + "/app/modules/" + kind, dirs_exist_ok=True)
if not os.path.exists(RUN + "/app/modules/sound_generators/vivace/web_ui.html"):
    sys.exit("the Mac's Vivace has no page (web_ui.html): macos/build-pack.py vivace after scripts/sync-native.sh")
def nroutes(f):
    st = json.load(open(os.path.join(presets, f)))["state"]
    return len([m for m in st.get("sound", {}).get("settings", {}).get("modulations", []) if m.get("source")])
files = sorted((f for f in os.listdir(presets) if f.endswith(".json")), key=nroutes)
pick = next(f for f in reversed(files) if 16 < nroutes(f) < 60)
os.makedirs(os.path.join(DATA, "presets", "vivace"))
shutil.copy2(os.path.join(presets, pick), os.path.join(DATA, "presets", "vivace", pick))
hj = json.load(open(os.path.join(ROOT, "hack.json")))
hj["port"] = PORT
json.dump(hj, open(RUN + "/app/hack.json", "w"))
r = subprocess.run([RUN + "/app/pung", "-agent", "install", "-config", RUN + "/app/hack.json", "-data", DATA, "-vst3-dir", RUN + "/vst3"],
                   env=env(), capture_output=True, text=True)
if r.returncode != 0:
    sys.exit("the test's Pung did not start: " + (r.stderr or r.stdout))
host = None
bad = []


def check(ok, what):
    print(("ok    " if ok else "FAIL  ") + what, flush=True)
    if not ok:
        bad.append(what)


try:
    for _ in range(240):
        try:
            api("/api/status", None, 2)
            break
        except Exception:
            time.sleep(0.5)
    else:
        sys.exit("the test's Pung did not answer")
    for _ in range(240):   # its classes, once it has probed Vivace
        cls = [c for c in json.load(open(DATA + "/classes.json")).get("classes", []) if "vivace" in json.dumps(c).lower()] if os.path.exists(DATA + "/classes.json") else []
        if cls and os.path.isdir(RUN + "/vst3/Pung.vst3"):
            break
        time.sleep(0.5)
    name = cls[0]["name"] if cls else "Vivace"
    host = subprocess.Popen([PLAYTEST, RUN + "/vst3/Pung.vst3", name, "200000"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    n = None
    for _ in range(240):
        try:
            devs = api("/api/devices")
            devs = devs.get("devices", devs) if isinstance(devs, dict) else devs
            v = [d for d in devs if d.get("module") == "vivace"]
            if v and api("/api/devices/%d/param?key=synth:ui_state" % v[0]["n"]).get("value", "").startswith("{"):
                n = v[0]["n"]
                break
        except Exception:
            pass
        time.sleep(0.5)
    check(n is not None, "a Vivace device in the test's Pung, with its page's fields (ui_state)")
    if n is None:
        raise SystemExit
    P = "/api/devices/%d/param?key=synth:" % n

    def eget(k):
        return api(P + k).get("value") or ""

    def eroutes():
        return json.loads(eget("mod_routes") or "[]") or []

    def uimod():
        out = {}
        for e in (json.loads(eget("ui_state")).get("ui_mod") or "").split(";"):
            f = e.split(":")
            if len(f) >= 2:
                out[int(f[0])] = (float(f[1]), len(f) > 2 and f[2] == "1")
        return out

    st = eget("state")
    check("ui_dbg" not in st and "ui_mod" not in st and '"ui"' not in st, "the state a host saves holds none of the page's fields")
    # a sound with many routes, one of the player's presets, loaded as Pung's sound browser loads it
    ref = {"source": "user", "name": pick[:-5]}
    api("/api/devices/%d/sounds/try" % n, ref)
    api("/api/devices/%d/sounds/keep" % n, ref)
    for _ in range(80):
        time.sleep(0.25)
        if len(eroutes()) == nroutes(pick):
            break
    check(len(eroutes()) == nroutes(pick), "a sound with %d routes in the engine (%s)" % (nroutes(pick), pick[:-5]))

    from playwright.sync_api import sync_playwright
    with sync_playwright() as p:
        b = p.webkit.launch(); errs = []
        pg = b.new_page(viewport={"width": 1400, "height": 1000}, device_scale_factor=2)
        pg.on("pageerror", lambda e: errs.append(str(e)))
        pg.goto("http://127.0.0.1:%d/" % PORT)
        pg.wait_for_selector("button.dev", timeout=20000)
        pg.locator("button.dev").first.click()
        pg.wait_for_selector("iframe.frame", timeout=20000)
        fr = pg.frame_locator("iframe.frame")
        fr.locator(".tab").first.wait_for(timeout=20000)
        check(fr.locator(".c").count() == 428 and fr.locator(".card").count() == 59, "Pung's page shows Vivace's own page: 59 cards, 428 controls")

        def until(f, k=40):
            for _ in range(k):
                pg.wait_for_timeout(150)
                try:
                    if f():
                        return True
                except Exception:
                    pass
            return False
        ROW = ".rt:not(.h):not(.new):not(.asked)"

        def rowof(slot):
            r = fr.locator(ROW).filter(has=fr.locator(".i", has_text=re.compile("^%d$" % slot))).first
            r.scroll_into_view_if_needed(); return r
        fr.locator('.tab[data-tab="matrix"]').click()
        check(until(lambda: fr.locator(ROW).count() == len(eroutes())), "the routes are the engine's (%d)" % fr.locator(ROW).count())
        er = eroutes(); high = [x for x in er if x["i"] > 16]
        bx = rowof(high[0]["i"]).locator(".bar").bounding_box()
        pg.mouse.click(bx["x"] + bx["width"] * 0.85, bx["y"] + bx["height"] / 2)
        check(until(lambda: abs(uimod()[high[0]["i"]][0] - 0.7) < 0.03), "a route in slot %d takes its depth from the page" % high[0]["i"])
        taken = set((x["src"], x["dst"]) for x in er)
        src, dst, dst2 = next((s_, d_, d2) for s_, d_, d2 in (("lfo_3", "filter_1_cutoff", "filter_2_cutoff"), ("lfo_4", "filter_1_resonance", "filter_2_resonance"))
                              if (s_, d_) not in taken and (s_, d2) not in taken)
        n0 = len(er)
        fr.locator(".rt.new select[aria-label='Modulation source']").select_option(src)
        fr.locator(".rt.new select[aria-label='Modulation target']").select_option(dst)
        fr.locator(".rt.new .add").click()
        check(until(lambda: any(x["src"] == src and x["dst"] == dst for x in eroutes())), "Add makes the route in the engine (%s -> %s)" % (src, dst))
        check(until(lambda: fr.locator(ROW).count() == n0 + 1 and fr.locator(".rt.asked").count() == 0), "the page shows it as the engine's")
        slot = next(x for x in eroutes() if x["src"] == src and x["dst"] == dst)["i"]
        row = rowof(slot); row.locator(".pol").click()
        check(until(lambda: uimod()[slot][1]), "its polarity pressed: both ways, in the engine")
        row.locator("select[aria-label='Modulation target']").select_option(dst2)

        def moved():
            m = next((x for x in eroutes() if x["src"] == src and x["dst"] == dst2), None)
            return m if m and m["i"] in uimod() and uimod()[m["i"]][1] and not any(x["src"] == src and x["dst"] == dst for x in eroutes()) else None
        check(until(lambda: moved() is not None), "To changed: the route leads to %s, polarity kept, and no longer to %s (the two writes in order)" % (dst2, dst))
        until(lambda: fr.locator(".rt.asked").count() == 0)
        slot = moved()["i"]
        # two routes removed at once: two commands within one of the bridge's batches, neither lost
        other = next(x for x in eroutes() if x["i"] != slot)
        rowof(slot).locator(".del").click(); rowof(other["i"]).locator(".del").click()
        check(until(lambda: len(eroutes()) == n0 - 1 and not any(x["i"] in (slot, other["i"]) for x in eroutes())), "two removals in quick succession both reach the engine")
        check(until(lambda: fr.locator(ROW).count() == n0 - 1), "and both are off the page")
        if shots:
            os.makedirs(shots, exist_ok=True); pg.screenshot(path=os.path.join(shots, "pung-matrix.png"))
        check(not errs, "no script error" + (": " + errs[0] if errs else ""))
        b.close()
finally:
    if host:
        host.kill()
    stop()
    shutil.rmtree(RUN, ignore_errors=True)
    shutil.rmtree(DATA, ignore_errors=True)
print("PASS: Vivace's page in Pung's page" if not bad else "FAILED: %d" % len(bad))
sys.exit(1 if bad else 0)
