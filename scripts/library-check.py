#!/usr/bin/env python3
"""scripts/library-check.py <a Pung's page, e.g. http://127.0.0.1:7734>: the library's sections on a deployment's own
page, pressed with a real pointer (Playwright; WebKit, or PUNG_TEST_BROWSER=chrome).

The page is the running Pung's own (a stand-in will do: the release tree with the new binary, one preset or more of an
instrument that is installed there, for which it makes the clips itself). What a stand-in has not got is stood in for in
the browser (page.route): a device in Live, a membership in the network and what it holds, the stacks.

  Presets, yours     every preset has a play button and a waveform of its own under the columns' names; a press plays
                     the recording this Pung made, the dock says so; a second press pauses.
  Presets, network   the columns are named; a row plays through the device in the Set (try, phrase), the dock offers
                     Keep it and Put back and each does what it says; with no device of its instrument the recording.
  Instruments        the page opens on one of Pung's own with its screen, the others to pick; a card names who made it
                     first and shows two screens; "n presets" is on the instrument the network has presets for and
                     plays them; a card opens its sheet.
  Stacks             each Pung device in the Set is shown with Keep its stack, which takes the device's stack and
                     keeps it; a kept stack shows its chain, and what it lacks where it lacks something. The whole Set
                     is drawn as its tracks and kept as one stack by one press (the stand-in's own devices, the real
                     Pung); a taken name is asked about; Bring into Live (Live stood in for) says first that it only
                     adds tracks, how far it is, and what came; a kept Set is dropped again.
Exits 1 on any failed check (site/docs/LIBRARY-UX.md says what the pages are meant to be)."""
import json
import os
import re
import sys
import time
from playwright.sync_api import sync_playwright

ok = True


def check(name, cond, more=""):
    global ok
    print(("ok   " if cond else "FAIL ") + name + (f" ({more})" if more and not cond else ""))
    ok = ok and bool(cond)


ID1, ID2 = "11" * 32, "22" * 32
WAVE = "0123456789abcdefghijklmnopqrstuvwxyz" * 3 + "000000000000"
ROWS = [{"id": ID1, "kind": "preset", "name": "Glass Bells", "module": "braids", "tags": ["Sounds|Piano & Keys"], "offers": 2, "ratings": 3, "stars": 4.3,
         "rank": 3, "certified": True, "by": "Lucy Blake", "clip": True, "wave": WAVE},
        {"id": ID2, "kind": "preset", "name": "Brass For Another", "module": "nothere", "tags": ["Sounds|Brass"], "offers": 1, "ratings": 0, "rank": 2,
         "certified": True, "by": "Lucy Blake", "clip": True, "wave": WAVE}]
STACKS = {"ok": True, "playing": [{"n": 7, "module": "braids", "name": "Braids", "kind": "instrument", "sound": "Demo Swarm Pad"}],
          "kept": [{"id": "", "name": "Night Drive", "modules": ["braids", "nothere"], "ready": False, "unmet": [{"module": "nothere", "name": "Not Here", "why": "install"}]}]}


def main():
    base = (sys.argv[1] if len(sys.argv) > 1 else "http://127.0.0.1:7734").rstrip("/")
    calls, last = [], {"id": ""}

    def api(route):
        req = route.request
        path = re.sub(r"^https?://[^/]+", "", req.url).split("?")[0]
        if req.method == "POST":
            calls.append(path + " " + (req.post_data or "")[:200])
        j = None
        if path == "/api/network":
            j = {"ok": True, "on": True, "member": True, "signed_in": True, "shares": {"presets": True, "stacks": True}, "index_url": "https://index.pung.live", "index": {"gen": 1}}
        elif path == "/api/network/find":
            j = {"ok": True, "objects": ROWS, "total": 2, "rest": 0, "kinds": {"preset": 2}, "modules": [{"id": "braids", "name": "Braids", "count": 12, "here": True}],
                 "tags": [], "makers": [{"id": "Lucy Blake", "name": "Lucy Blake", "count": 2}], "index": {"gen": 1}, "shares": {"presets": True}, "member": True}
        elif path == "/api/pung-devices":
            j = {"devices": [{"n": 7, "name": "Braids", "module": "braids", "track": "1-Braids", "kind": "instrument", "component": "synth"}]}
        elif path == "/api/devices/7/sounds/try":
            last["id"] = json.loads(req.post_data or "{}").get("name", "")
            j = {"ok": True}
        elif path == "/api/devices/7/sounds":
            # (as the real call answers: the view under "sounds". A stand-in that put it at the top hid for an afternoon
            # that the dock waited 18 s for a sound that was long in, 2026-12-07)
            j = {"ok": True, "sounds": {"module": "braids", "loading": False, "browsing": True, "has_state": True, "user": [], "banks": [], "favourites": [], "recent": [],
                                        "applied": {"source": "network", "name": last["id"]}}}
        elif path == "/api/devices/7/phrase":
            j = {"ok": True, "seconds": 2.0}
        elif path.startswith("/api/devices/7/"):
            j = {"ok": True}
        elif path == "/api/stacks" and req.method == "GET":
            j = STACKS
        elif path == "/api/stacks/playing/7":
            j = {"ok": True, "stack": {"pung_stack": 1, "name": "Demo Swarm Pad", "modules": [{"role": "synth", "id": "braids"}]}}
        elif path == "/api/stacks" and req.method == "POST":
            j = {"ok": True, "name": "Demo Swarm Pad", "kept": True}
        if j is None:
            return route.continue_()
        route.fulfill(status=200, content_type="application/json", body=json.dumps(j))

    def index(route):
        if re.search(r"/v1/index/clip/[0-9a-f]{64}\.aac$", route.request.url):   # (a WAV will do: the page decodes what it is given)
            import struct
            n = 4410
            wav = b"RIFF" + struct.pack("<I", 36 + n * 4) + b"WAVEfmt " + struct.pack("<IHHIIHH", 16, 1, 2, 44100, 176400, 4, 16) + b"data" + struct.pack("<I", n * 4) + bytes(n * 4)
            return route.fulfill(status=200, content_type="audio/wav", headers={"Access-Control-Allow-Origin": "*"}, body=wav)
        route.fulfill(status=404, body="")

    errs = []
    with sync_playwright() as p:
        b = p.chromium.launch(channel="chrome") if os.environ.get("PUNG_TEST_BROWSER") == "chrome" else p.webkit.launch()
        pg = b.new_context(viewport={"width": 1440, "height": 1000}).new_page()
        pg.on("pageerror", lambda e: errs.append(str(e)))

        # ---- Presets, yours: the Pung's own presets and its own clips, nothing stood in for ----------------------------
        pg.goto(base + "/#library")
        pg.wait_for_selector("#lib-list li[data-k]", timeout=20000)
        rows = pg.locator("#lib-list li.cols")
        n = rows.count()
        check("yours: every preset is a row in columns with a play button", n >= 1 and pg.locator("#lib-list li.cols .lib-pp").count() == n and pg.locator("#lib-list .lib-cols").count() >= 1)
        t0 = time.time()
        drawn = 0
        while time.time() - t0 < 150:
            drawn = pg.evaluate("() => document.querySelectorAll('#lib-list canvas.lib-wf:not(.none)').length")
            if drawn >= 1:
                break
            pg.wait_for_timeout(3000)
        check("yours: this Pung made the recording and the row shows its waveform", drawn >= 1, "none after 150 s")
        if drawn:
            row = pg.locator("#lib-list li.cols:has(canvas.lib-wf:not(.none))").first
            row.locator(".lib-pp").click()
            pg.wait_for_timeout(1300)
            dock = pg.locator("#pung-dock")
            # (a stand-in with a device of that instrument plays the preset on the device, as a Set would: both are right)
            said = dock.inner_text()
            check("yours: a press plays it (the recording, or on a device of its instrument), and the dock says which",
                  pg.evaluate("() => PungPlayer.active()") and ("A recording" in said or "On " in said), said[:80])
            row.locator(".lib-pp").click()
            pg.wait_for_timeout(300)
            check("yours: a second press pauses it", not pg.evaluate("() => PungPlayer.active()"))
            pg.locator("#pd-close").click()

        # ---- the rest with a device in Live, a membership and stacks stood in for ----------------------------------------
        pg.route("https://index.pung.live/**", index)
        pg.route(re.compile(re.escape(base) + r"/api/(network|pung-devices|devices/7|stacks)"), api)

        pg.goto(base + "/#stacks")
        pg.reload()
        pg.wait_for_selector(".lx-stack", timeout=15000)
        pg.wait_for_timeout(800)
        now = pg.locator(".lx-stack.now")
        check("stacks: the device in the Set is shown with its sound", now.count() == 1 and "Demo Swarm Pad" in now.inner_text() and now.locator(".lx-dev").count() >= 1)
        now.locator("[data-keep]").click()
        pg.wait_for_timeout(700)
        check("stacks: Keep its stack takes the device's stack and keeps it", any(c.startswith("/api/stacks ") and "Demo Swarm Pad" in c for c in calls))
        kept = pg.locator(".lx-stack:not(.now):not(.lx-set)")
        check("stacks: a kept stack shows its chain and what it lacks",
              kept.count() == 1 and kept.locator(".lx-dev").count() == 2 and kept.locator(".lx-dev.missing").count() == 1 and "1 of 2" in kept.inner_text() and "not installed here" in kept.inner_text())

        # the whole Set as one stack: the stand-in's own devices (made without Live: a line each, an effect behind its
        # instrument), kept and read by the real Pung; only Live's side of bringing it in is stood in for, below
        import urllib.request
        real = json.loads(urllib.request.urlopen(base + "/api/stack/lines", timeout=10).read())
        nlines, ndevs = len(real.get("lines") or []), real.get("devices", 0)
        if not nlines:
            check("stacks: the stand-in has Pung devices (make some: devices.sock, see CLAUDE.md)", False)
        else:
            name = "Check Set %d" % int(time.time())
            card = pg.locator(".lx-set.now")
            check("stacks: the Set is drawn as its tracks, a line each", card.locator(".lx-line").count() == nlines and card.locator(".lx-dev").count() >= ndevs
                  and ("%d Pung device" % ndevs) in card.inner_text())
            pg.fill("#stk-set-name", name)
            pg.click("#stk-keep-set")
            mine = pg.locator('.lx-set[data-set="%s"]' % name)
            mine.wait_for(timeout=8000)
            check("stacks: Keep the whole Set keeps it, and it is drawn as it was", mine.locator(".lx-line").count() == nlines and mine.locator(".lx-dev").count() >= ndevs)
            whole = json.loads(urllib.request.urlopen(base + "/api/stack/kept/" + urllib.request.quote(name), timeout=10).read())["stack"]
            check("stacks: what was kept is the project's stack, every device with its patch", whole.get("pung_stack") == 2 and len(whole.get("modules") or []) == ndevs
                  and all(m.get("patch", {}).get("modules") for m in whole["modules"]))
            pg.fill("#stk-set-name", name)
            pg.click("#stk-keep-set")
            pg.wait_for_selector("#confirm[open]", timeout=4000)
            check("stacks: a name that is taken is asked about, never written over", "already" in pg.locator("#confirm-text").inner_text())
            pg.click("#confirm-no")
            pg.wait_for_timeout(300)
            # bringing it into Live, with Live stood in for: the page asks, starts it, says how far it is and what came
            state = {"n": 0}

            def live(route):
                path = re.sub(r"^https?://[^/]+", "", route.request.url).split("?")[0]
                if path == "/api/stack/kept":
                    j = json.loads(urllib.request.urlopen(base + "/api/stack/kept", timeout=10).read())
                    j["bring"] = {"live": True, "rack": False}
                    for k in j["kept"]:
                        if k["name"] == name:
                            k["ready"] = True
                            for m in k.get("modules") or []:
                                m["state"] = "ready"
                    if state["n"]:
                        j["bringing"] = {"name": name, "state": "done", "done": ndevs, "total": ndevs, "tracks": ["A"] * nlines, "left": ["Pad › MVerb: it did not become a Pung device"]}
                elif route.request.method == "POST":
                    calls.append(path + " " + (route.request.post_data or ""))
                    j = {"ok": True, "bringing": {"name": name, "state": "running", "done": 0, "total": ndevs, "step": "a track for Bass"}}
                else:
                    state["n"] += 1
                    j = {"ok": True, "bringing": {"name": name, "state": "running" if state["n"] < 2 else "done", "done": min(state["n"], ndevs), "total": ndevs,
                                                  "step": "Bass › Deep Sub", "tracks": ["A"] * nlines, "left": ["Pad › MVerb: it did not become a Pung device"]}}
                route.fulfill(status=200, content_type="application/json", body=json.dumps(j))
            pg.route(re.compile(re.escape(base) + r"/api/stack/(kept|bring)$"), live)
            pg.reload()
            mine.wait_for(timeout=8000)
            mine.locator("[data-bring]").click()
            pg.wait_for_selector("#confirm[open]", timeout=4000)
            check("stacks: Bring into Live says first that it only adds tracks", "Nothing in the Set is replaced" in pg.locator("#confirm-text").inner_text())
            pg.click("#confirm-yes")
            pg.wait_for_selector(".lx-prog", timeout=4000)
            check("stacks: while it comes the card says how far it is", "Bringing it into Live" in mine.inner_text() and ("of %d" % ndevs) in mine.inner_text()
                  and any(c.startswith("/api/stack/bring ") and name in c for c in calls))
            pg.wait_for_selector(".lx-came", timeout=8000)
            check("stacks: when it is in, the card says what came and what was left out", ("%d new track" % nlines) in mine.inner_text() and "did not become a Pung device" in mine.inner_text())
            pg.unroute(re.compile(re.escape(base) + r"/api/stack/(kept|bring)$"))
            pg.reload()
            mine.wait_for(timeout=8000)
            mine.locator("[data-drop-set]").click()
            pg.wait_for_selector("#confirm[open]", timeout=4000)
            pg.click("#confirm-yes")
            pg.wait_for_timeout(900)
            check("stacks: a kept Set is dropped by its ✕ and is gone", pg.locator('.lx-set[data-set="%s"]' % name).count() == 0
                  and name not in urllib.request.urlopen(base + "/api/stack/kept", timeout=10).read().decode())

        pg.goto(base + "/#modules")
        pg.reload()
        pg.wait_for_selector("#mod-grid .mod", timeout=20000)
        pg.wait_for_timeout(1500)
        hero = pg.locator("#mod-hero")
        picks = hero.locator("[data-hero]")
        check("instruments: the page opens on one of Pung's own, its screen large, the others to pick", hero.is_visible() and hero.locator(".lx-screen img").count() == 1 and picks.count() >= 2)
        first = hero.locator("h2").inner_text()
        other = picks.nth(0) if picks.nth(0).get_attribute("aria-pressed") != "true" else picks.nth(1)
        other.click()
        pg.wait_for_timeout(400)
        check("instruments: picking another of Pung's own shows it", hero.locator("h2").inner_text() != first)
        card = pg.locator('#mod-grid .mod[data-id="braids"]')
        check("instruments: a card names who made it first", card.count() == 1 and card.locator(".by b").count() >= 1 and "by " in card.locator(".by").inner_text())
        check("instruments: a card with pages shows two screens", pg.locator("#mod-grid .mod .face img.f2").count() >= 1)
        hear = card.locator(".lx-hear")
        check("instruments: the instrument the network has presets for says how many", hear.count() == 1 and "12 presets" in hear.inner_text())
        hear.click()
        pg.wait_for_timeout(900)   # (well under the 18 s the dock waits when it cannot read the device's answer)
        check("instruments: the phrase follows as soon as the sound is in", any(c.startswith("/api/devices/7/phrase") for c in calls))
        check("instruments: pressing it plays them, through the device in the Set",
              any(c.startswith("/api/devices/7/sounds/try") and ID1 in c for c in calls) and "On Braids" in pg.locator("#pung-dock").inner_text())
        pg.locator('#pung-dock [data-pd="back"]').click()
        pg.wait_for_timeout(300)
        check("instruments: Put back gives the device its own sound", any(c.startswith("/api/devices/7/sounds/cancel") for c in calls))
        card.locator("h3").click()
        pg.wait_for_selector("#mod-sheet[open]", timeout=5000)
        check("instruments: a card opens the instrument's sheet, with Hear it", pg.locator("#mod-sheet .lx-sheet-hear").count() == 1)
        pg.keyboard.press("Escape")

        pg.goto(base + "/#library")
        pg.reload()
        pg.wait_for_selector('[data-scope="global"][data-of="lib"]', timeout=15000)
        pg.click('[data-scope="global"][data-of="lib"]')
        pg.wait_for_selector(".nb-row[data-id]", timeout=10000)
        pg.wait_for_timeout(500)
        heads = [h.strip().lower() for h in pg.locator(".nb-cols span").all_inner_texts() if h.strip()]
        check("network: the columns are named", heads == ["name", "what it is", "rating", "players"], str(heads))
        r1 = pg.locator('.nb-row[data-id="preset/%s"]' % ID1)
        check("network: the rating and how many players have it stand in their columns",
              "4.3" in r1.locator(".nb-rate").inner_text() and r1.locator(".nb-have").inner_text().strip() == "2" and "from Lucy Blake" in r1.inner_text())
        before = len([c for c in calls if "sounds/try" in c])
        r1.click()
        pg.wait_for_timeout(1500)
        dock = pg.locator("#pung-dock")
        check("network: a row plays through the device in the Set", len([c for c in calls if "sounds/try" in c]) == before + 1 and "On Braids" in dock.inner_text())
        dock.locator('[data-pd="keep"]').click()
        pg.wait_for_timeout(600)
        check("network: Keep it keeps it on the device", any(c.startswith("/api/devices/7/sounds/keep") for c in calls))
        before = len([c for c in calls if "sounds/try" in c])
        pg.locator('.nb-row[data-id="preset/%s"]' % ID2).click()
        pg.wait_for_timeout(1200)
        check("network: with no device of its instrument, the recording plays", len([c for c in calls if "sounds/try" in c]) == before and "A recording" in dock.inner_text())
        b.close()
    errs = [e for e in errs if "access control checks" not in e]   # (a read cut off by the test's own change of page)
    check("no script error on the way", not errs, "; ".join(errs[:3]))
    print("all good" if ok else "FAILED")
    sys.exit(0 if ok else 1)


if __name__ == "__main__":
    main()
