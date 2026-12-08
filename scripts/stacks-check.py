#!/usr/bin/env python3
"""scripts/stacks-check.py <a Pung's page, e.g. http://192.168.0.52:7720>: the Stacks section's Local view, pressed
with a real pointer (Playwright; WebKit, or PUNG_TEST_BROWSER=chrome).

Local is pung.live's Stacks page for one deployment (the owner, 2026-12-08: "align it with pung.live stacks"; the
faceplates "shown through a click on a stack - and in the list view ... the relevant stats"): one stack in the
spotlight with its tracks as faceplates, and under it the finder Global has, the list in columns.

Every call the view makes about stacks is stood in for here (page.route), so the page of any Pung will do - a Push,
a Mac, a PC, a Move - and nothing is kept or brought into any Live:

  the spotlight      your Set as it plays now: its tracks, a faceplate a device; Keep the whole Set keeps it under
                     the name typed, asks before it writes over one; one device alone is kept by its own press
  the list           a row a stack, in named columns (tracks, devices, kept on, kept, plays here); the search, an
                     instrument, where it was kept and "only what plays here" narrow it; Name orders it
  a press on a row   puts that stack in the spotlight with its tracks, what is missing marked; Your Set now goes back
  bringing it in     Bring into Live asks first, says how far it is in the spotlight and in the row, and what came
  keeping no longer  asks, then the stack is gone from the list
  a phone            nothing wider than the screen, the columns folded away
Exits 1 on any failed check."""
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


def dev(module, sound, kind="instrument"):
    return {"module": module, "sound": sound, "kind": kind}


NOW = {"ok": True, "name": "Set 7", "devices": 4, "host": {"kind": "live"}, "lines": [
    {"name": "Bass", "devices": [dict(dev("braids", "Deep Sub"), front=[])]},
    {"name": "Keys", "devices": [dict(dev("dexed", "E Piano"), front=["arp"]), dict(dev("freeverb", "", "effect"))]},
    {"name": "Pad", "devices": [dict(dev("braids", "Glass Pad"))]},
]}
PLAYING = [{"n": 3, "module": "braids", "name": "Braids", "sound": "Deep Sub"}]


KINDS = {"push": ("push", "push"), "Mac Mini": ("mac", "Rainers-Mac-mini"), "this one": ("push", "standin")}


def a_set(name, lines, devices, on, taken, modules, ready=True):
    kind, host = KINDS.get(on, ("push", on))
    return {"name": name, "host": "live", "taken": taken, "lines": lines, "devices": devices, "bytes": 2000,
            "made_on": {"kind": kind, "name": host}, "made_here": on == "this one", "ready": ready, "modules": modules}


def world():
    return {
        "sets": [
            a_set("House Starter", [{"name": "Drums", "devices": [dev("9w9", "Sound")]}, {"name": "Bass", "devices": [dev("vivace", "Deep Sub")]},
                                    {"name": "Organ", "devices": [dev("vivace", "Drawbar Organ"), dev("mverb", "", "effect")]}], 4, "push",
                  "2026-12-07T21:10:00Z", [{"module": "9w9", "name": "9W9", "state": "ready"}, {"module": "vivace", "name": "Vivace", "state": "ready"},
                                           {"module": "mverb", "name": "MVerb", "state": "ready"}]),
            a_set("Night Drive", [{"name": "Lead", "devices": [dev("obxd", "Night Lead")]}, {"name": "Pad", "devices": [dev("braids", "Swarm")]}], 2, "Mac Mini",
                  "2026-12-08T09:00:00Z", [{"module": "obxd", "name": "OB-Xd", "state": "install"}, {"module": "braids", "name": "Braids", "state": "ready"}], ready=False),
        ],
        "ones": [{"id": "s1", "name": "Swarm Pad", "taken": "2026-12-05T10:00:00Z", "modules": ["braids", "freeverb"], "ready": True,
                  "made_on": {"kind": "push", "name": "push"}}],
        "bringing": None, "calls": [], "polls": 0,
    }


def main():
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    base = sys.argv[1].rstrip("/")
    W = world()

    def api(route):
        req = route.request
        path = re.sub(r"^https?://[^/]+", "", req.url).split("?")[0]
        body = req.post_data or ""
        if req.method == "POST":
            W["calls"].append(path + " " + body)
        j = {"ok": True}
        if path == "/api/stacks" and req.method == "GET":
            j = {"ok": True, "playing": PLAYING, "kept": W["ones"]}
        elif path == "/api/stacks" and req.method == "POST":
            st = json.loads(body).get("stack") or {}
            W["ones"].append({"id": "s9", "name": st.get("name", "Kept"), "taken": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()), "modules": ["braids"], "ready": True})
            j = {"ok": True, "name": st.get("name")}
        elif path.startswith("/api/stacks/playing/"):
            j = {"ok": True, "stack": {"name": "Deep Sub", "modules": [{"id": "braids"}]}}
        elif path == "/api/stacks/remove":
            name = json.loads(body)["name"]
            W["ones"] = [x for x in W["ones"] if x["name"] != name]
        elif path == "/api/stack/lines":
            j = NOW
        elif path == "/api/stack/kept" and req.method == "GET":
            if W["bringing"] and W["bringing"]["state"] == "running":
                W["polls"] += 1
            j = {"ok": True, "kept": W["sets"], "bring": {"live": True, "rack": False}, "bringing": W["bringing"]}
        elif path == "/api/stack/kept/remove":
            name = json.loads(body)["name"]
            W["sets"] = [x for x in W["sets"] if x["name"] != name]
        elif path == "/api/stack/keep":
            want = json.loads(body)
            if any(x["name"] == want["name"] for x in W["sets"]) and not want.get("replace"):
                j = {"ok": False, "exists": True}
            else:
                W["sets"].insert(0, a_set(want["name"], NOW["lines"], 4, "this one", time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
                                          [{"module": "braids", "name": "Braids", "state": "ready"}, {"module": "dexed", "name": "Dexed", "state": "ready"},
                                           {"module": "arp", "name": "Arp", "state": "ready"}, {"module": "freeverb", "name": "Freeverb", "state": "ready"}]))
                j = {"ok": True, "name": want["name"], "devices": 4, "lines": 3}
        elif path == "/api/stack/bring" and req.method == "POST":
            W["bringing"] = {"name": json.loads(body)["name"], "state": "running", "done": 1, "total": 4, "step": "a track for Drums"}
            j = {"ok": True, "bringing": W["bringing"]}
        elif path == "/api/stack/bring":
            b = W["bringing"]
            if b and b["state"] == "running":
                b["done"] += 1
                if b["done"] >= b["total"]:
                    b.update(state="done", tracks=["A", "B", "C"], left=["Organ › MVerb: it did not become a Pung device"])
            j = {"ok": True, "bringing": b}
        route.fulfill(status=200, content_type="application/json", body=json.dumps(j))

    with sync_playwright() as p:
        browser = (p.chromium.launch(channel="chrome") if os.environ.get("PUNG_TEST_BROWSER") == "chrome" else p.webkit.launch())
        pg = browser.new_page(viewport={"width": 1440, "height": 1000})
        errors = []
        pg.on("pageerror", lambda e: errors.append(str(e)))
        pg.route(re.compile(re.escape(base) + r"/api/(stacks|stack)(/.*)?(\?.*)?$"), api)
        pg.goto(base + "/")
        pg.wait_for_timeout(1500)
        pg.click('header.bar [data-view="stacks"]')
        pg.click('[data-scope="local"][data-of="stk"]')
        pg.wait_for_selector("#stk-spot:not([hidden]) .lx-line", timeout=15000)
        spot = pg.locator("#stk-spot")

        # ---- the spotlight: your Set as it plays now ----
        txt = spot.inner_text()
        check("spotlight: your Set as it plays now", ("right now" in txt.lower()) and ("Your Set" in txt or "Set 7" in txt))
        check("spotlight: a line a track, a faceplate a device", spot.locator(".lx-line").count() == 3 and spot.locator(".lx-dev").count() == 5)
        # above the switch, as neither list's: Local and Global are what is under it (the owner, 2026-12-08)
        sy = spot.bounding_box()["y"]
        wy = pg.locator('[data-scope="local"][data-of="stk"]').bounding_box()["y"]
        check("spotlight: it stands above the Local/Global switch", sy < wy, f"{sy} {wy}")
        pg.click('[data-scope="global"][data-of="stk"]')
        pg.wait_for_timeout(500)
        check("spotlight: it stays under Global too", spot.is_visible() and "right now" in spot.inner_text().lower())
        pg.click('[data-scope="local"][data-of="stk"]')
        pg.wait_for_timeout(300)
        pg.fill("#stk-set-name", "House Starter")
        pg.click("#stk-keep-set")
        pg.wait_for_selector("#confirm[open]", timeout=4000)
        check("keep: a name that is taken is asked about, never written over", "already" in pg.locator("#confirm-text").inner_text())
        pg.click("#confirm-no")
        pg.wait_for_timeout(300)
        name = "Check Set %d" % int(time.time())
        pg.fill("#stk-set-name", name)
        pg.click("#stk-keep-set")
        pg.wait_for_selector(f'.stk-row[data-key="set:{name}"]', timeout=6000)
        check("keep: Keep the whole Set keeps it under the name typed, and it is in the list", any(c.startswith("/api/stack/keep ") and name in c for c in W["calls"]))
        pg.locator('#stk-spot [data-keep="3"]').click()
        pg.wait_for_timeout(700)
        check("keep: one device alone is kept by its own press", any(c.startswith("/api/stacks ") for c in W["calls"]))

        # ---- the list ----
        heads = pg.locator(".nb-cols.stk-cols").inner_text().upper()
        check("list: the columns are named", all(w in heads for w in ["NAME", "TRACKS", "DEVICES", "MADE ON", "MADE", "PLAYS HERE"]), heads)
        rows = pg.locator(".stk-row")
        check("list: a row a stack, whole Sets and single devices", rows.count() == 5, str(rows.count()))
        house = pg.locator('.stk-row[data-key="set:House Starter"]')
        ht = house.inner_text()
        check("list: a row's stats stand in their columns", "3" in house.locator(".stk-num").nth(0).inner_text() and "4" in house.locator(".stk-num").nth(1).inner_text()
              and house.locator(".stk-on").inner_text() == "Push" and house.locator(".stk-at").inner_text().strip() != "" and "ready" in ht)
        night = pg.locator('.stk-row[data-key="set:Night Drive"]')
        night_on = lambda: night.locator(".stk-on").inner_text()
        mine = pg.locator(f'.stk-row[data-key="set:{name}"]')
        check("list: a stack made on this Pung says here, one from another the kind of Pung it was made on",
              mine.locator(".stk-on").inner_text() == "here" and night_on() == "Mac")
        check("list: what does not play here says how much does", "1 of 2" in night.locator(".stk-plays").inner_text())
        # a row's columns line up with the names over them
        xs = pg.evaluate("""() => { const h = [...document.querySelectorAll('.nb-cols.stk-cols > span')].map(s => Math.round(s.getBoundingClientRect().left));
                                    const r = [...document.querySelector('.stk-row').children].map(s => Math.round(s.getBoundingClientRect().left));
                                    return [h, r]; }""")
        check("list: the stats sit under their column's name", abs(xs[0][3] - xs[1][2]) <= 16 or abs(xs[0][4] - xs[1][3]) <= 16, str(xs))
        pg.fill("#stk-q", "night")
        pg.wait_for_timeout(200)
        check("find: the search narrows it", rows.count() == 1 and "Night Drive" in rows.nth(0).inner_text())
        pg.fill("#stk-q", "")
        pg.locator('#stk-mods button[data-v="obxd"]').click()
        pg.wait_for_timeout(200)
        check("find: an instrument narrows it", rows.count() == 1 and "Night Drive" in rows.nth(0).inner_text())
        pg.locator('#stk-mods button[data-v="obxd"]').click()
        pg.locator('#stk-ons button[data-v="Mac"]').click()
        pg.wait_for_timeout(200)
        check("find: where it was made narrows it", rows.count() == 1 and "Night Drive" in rows.nth(0).inner_text())
        pg.locator('#stk-ons button[data-v="Mac"]').click()
        pg.check("#stk-plays")
        pg.wait_for_timeout(200)
        check("find: only what plays here leaves out what lacks an instrument", rows.count() == 4 and "Night Drive" not in pg.locator("#stk-rows").inner_text())
        pg.uncheck("#stk-plays")
        pg.click('[data-stk-sort="name"]')
        pg.wait_for_timeout(200)
        names = [rows.nth(i).locator(".nb-name b").inner_text() for i in range(rows.count())]
        check("find: Name orders it", names == sorted(names, key=str.lower), str(names))

        # ---- a press on a row: its faceplates in the spotlight ----
        night.click()
        pg.wait_for_timeout(400)
        st = spot.inner_text()
        check("press: the stack is in the spotlight with its stats", "Night Drive" in st and "made on mac" in st.lower() and "2 tracks, 2 devices" in st)
        check("press: its tracks as faceplates, what is missing marked", spot.locator(".lx-line").count() == 2 and spot.locator(".lx-dev.missing").count() == 1
              and "not installed here" in st)
        check("press: the row is marked as the one shown", night.get_attribute("aria-selected") == "true")
        spot.locator("[data-now]").click()
        pg.wait_for_timeout(300)
        check("press: Your Set now goes back to the Set as it plays", "right now" in spot.inner_text().lower())

        # ---- bringing it into Live ----
        house.click()
        pg.wait_for_timeout(300)
        spot.locator("[data-bring]").click()
        pg.wait_for_selector("#confirm[open]", timeout=4000)
        check("bring: it says first that it only adds tracks", "Nothing in the Set is replaced" in pg.locator("#confirm-text").inner_text())
        pg.click("#confirm-yes")
        pg.wait_for_selector("#stk-spot .lx-prog", timeout=4000)
        check("bring: the spotlight says how far it is", "Bringing it into Live" in spot.inner_text() and "of 4" in spot.inner_text())
        check("bring: and so does its row", "into Live" in house.inner_text())
        pg.wait_for_selector("#stk-spot .lx-came", timeout=10000)
        check("bring: when it is in, it says what came and what was left out", "3 new tracks" in spot.inner_text() and "did not become a Pung device" in spot.inner_text())
        W["bringing"] = None

        # ---- keeping it no longer ----
        night.click()
        pg.wait_for_timeout(300)
        spot.locator("[data-drop-set]").click()
        pg.wait_for_selector("#confirm[open]", timeout=4000)
        pg.click("#confirm-yes")
        pg.wait_for_timeout(1200)
        check("drop: asked, then gone from the list", pg.locator('.stk-row[data-key="set:Night Drive"]').count() == 0
              and any(c.startswith("/api/stack/kept/remove ") and "Night Drive" in c for c in W["calls"]))

        # ---- a phone ----
        pg.set_viewport_size({"width": 390, "height": 860})
        pg.wait_for_timeout(500)
        # (a track's chain scrolls sideways on its own, as on pung.live: a tile in it may be past the edge; nothing else)
        wide = pg.evaluate("""() => [...document.querySelectorAll('#stacks-view *')].filter(e => { const r = e.getBoundingClientRect();
                                      return r.width && r.right > innerWidth + 1 && !e.closest('.lx-chain'); }).map(e => e.className)""")
        check("phone: nothing is wider than the screen but a track's own sideways strip", not wide, str(wide))
        check("phone: the page itself does not scroll sideways", pg.evaluate("() => document.documentElement.scrollWidth <= innerWidth + 1"))
        check("phone: the columns fold away", not pg.locator(".nb-cols.stk-cols").is_visible())
        check("no error on the page", not errors, "; ".join(errors))
        browser.close()
    sys.exit(0 if ok else 1)


if __name__ == "__main__":
    main()
