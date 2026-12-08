#!/usr/bin/env python3
"""scripts/movelive-check.py <a Move's Pung page, e.g. http://192.168.0.52:7720>: the Live section on a Move, pressed
with a real pointer (Playwright; WebKit). What Schwung's files say is stood in for (page.route on /api/schwung/slots),
so a busier Set than the Move's own is drawn; the handover is to the Move's real Schwung (its Remote UI, port 7700).

  the lines      a line a slot, its strip (channel, level, pan, Muted, Solo), its chain in the order it plays, a
                 bypassed device said so; an empty slot says so; Master FX with its preset, and Tool
  the panel      a press on a device shows it as a Push shows one: slot and kind, name, maker, its preset
  handing over   every line and the panel open Schwung's Remote UI on their own tab - the second press in the same
                 Schwung window too
  the bar        Live's light is on, the foot counts the devices in Live, the Set's name stands by the heading
  the cost       the page opens no socket to Schwung and reads only every five seconds: nothing reaches the
                 Move's audio (the owner: "by no means degrade the performance of any module")
  a phone        nothing wider than the screen
Exits 1 on any failed check."""
import json
import re
import sys
import time
from playwright.sync_api import sync_playwright

ok = True


def check(name, cond, more=""):
    global ok
    print(("ok   " if cond else "FAIL ") + name + (f" ({more})" if more and not cond else ""))
    ok = ok and bool(cond)


def comp(c, m, name, kind, sound="", preset="", bypass=False):
    d = {"comp": c, "module": m, "name": name, "kind": kind}
    if sound:
        d["sound"] = sound
    if preset:
        d["preset"] = preset
    if bypass:
        d["bypass"] = True
    return d


SLOTS = {"ok": True, "set": "Check Set", "master_preset": "Glue Bus", "slots": [
    {"slot": 1, "name": "Bass", "channel": 1, "volume": 0.8, "pan": -0.3, "comps": [
        comp("midi_fx1", "arp", "Arpeggiator", "midi_fx"), comp("synth", "braids", "Braids", "sound", "Acid Saw", "Acid Saw"),
        comp("fx1", "freeverb", "Freeverb", "audio_fx", bypass=True)]},
    {"slot": 2, "name": "", "channel": 2, "volume": 1, "pan": 0, "muted": True, "comps": [comp("synth", "vivace", "Vivace", "sound", "Rain Call")]},
    {"slot": 3, "name": "", "channel": 3, "volume": 1, "pan": 0, "soloed": True, "comps": []},
    {"slot": 4, "name": "Untitled", "channel": -1, "volume": 1, "pan": 0.5, "comps": [comp("synth", "obxd", "OB-Xd", "sound")]},
]}


def main():
    base = sys.argv[1].rstrip("/") if len(sys.argv) > 1 else sys.exit(__doc__)
    host = re.sub(r"^https?://", "", base).split(":")[0]
    reads, sockets = [], []
    with sync_playwright() as p:
        browser = p.webkit.launch()
        ctx = browser.new_context(viewport={"width": 1440, "height": 1000})
        pg = ctx.new_page()
        errors = []
        pg.on("pageerror", lambda e: errors.append(str(e)))
        pg.on("websocket", lambda ws: sockets.append(ws.url))

        def slots(route):
            if "live=1" in route.request.url:
                reads.append(time.time())  # (the Live section's own reads; the Presets and network lists read too)
            route.fulfill(status=200, content_type="application/json", body=json.dumps(SLOTS))
        pg.route(re.compile(re.escape(base) + r"/api/schwung/slots(\?.*)?$"), slots)
        pg.goto(base + "/")
        pg.wait_for_selector("#mv-live .mv-line", timeout=15000)
        pg.wait_for_timeout(600)

        lines = pg.locator("#mv-live .mv-line")
        check("lines: a line a slot, then Master FX and Tool", lines.count() == 6, str(lines.count()))
        one = lines.nth(0)
        chips = [one.locator(".mv-dev").nth(i).locator(".nm").inner_text() for i in range(one.locator(".mv-dev").count())]
        check("lines: the chain in the order it plays", chips == ["Arpeggiator", "Braids", "Freeverb"], str(chips))
        check("lines: the strip: channel, level, pan", "Ch 1" in one.inner_text() and "80%" in one.inner_text() and "30L" in one.inner_text())
        check("lines: the slot's own name", "bass" in one.locator(".mv-head").inner_text().lower())
        check("lines: a bypassed device says so", "bypassed" in one.locator(".mv-dev").nth(2).inner_text().lower())
        check("lines: a preset or a sound is named on its device", "acid saw" in one.locator(".mv-dev").nth(1).inner_text().lower() and "rain call" in lines.nth(1).inner_text().lower())
        check("lines: muted and soloed are said", "Muted" in lines.nth(1).inner_text() and "Solo" in lines.nth(2).inner_text())
        check("lines: an empty slot says so", "Empty" in lines.nth(2).inner_text())
        check("lines: a slot that listens to every channel says so", "All channels" in lines.nth(3).inner_text())
        check("lines: Master FX names its preset", "Glue Bus" in lines.nth(4).inner_text())

        hrefs = [lines.nth(i).locator(".mv-edit").get_attribute("href") for i in range(6)]
        want = ["slot1", "slot2", "slot3", "slot4", "master-fx", "tool"]
        check("handing over: every line opens its own Remote UI tab", all(h and h.endswith("#" + w) and f"//{host}:7700/remote-ui" in h for h, w in zip(hrefs, want)), str(hrefs))

        # the panel
        check("panel: the first instrument is shown at first", "Braids" in pg.locator("#mv-unit h2").inner_text())
        lines.nth(1).locator(".mv-dev").first.click()
        pg.wait_for_timeout(200)
        unit = pg.locator("#mv-unit")
        check("panel: a press shows that device, as a Push shows one", "Vivace" in unit.locator("h2").inner_text() and "slot 2" in unit.locator(".kicker").first.inner_text().lower()
              and "Rain Call" in unit.inner_text())
        check("panel: its Edit in Schwung opens its slot's tab", unit.locator("a.btn").get_attribute("href").endswith("#slot2"))

        # handing over, for real: two presses into one Schwung window
        with ctx.expect_page() as pop:
            lines.nth(3).locator(".mv-edit").click()
        sw = pop.value
        sw.wait_for_load_state()
        sw.wait_for_timeout(1500)
        first = sw.evaluate("() => (document.querySelector('.remote-ui-tab.active')||{}).textContent")
        # (the same named window, or a new one where the browser keeps a noopener window to itself: either way the tab)
        try:
            with ctx.expect_page(timeout=3000) as pop2:
                lines.nth(4).locator(".mv-edit").click()
            sw2 = pop2.value
        except Exception:
            sw2 = sw
        sw2.wait_for_load_state()
        sw2.wait_for_timeout(2000)
        second = sw2.evaluate("() => (document.querySelector('.remote-ui-tab.active')||{}).textContent")
        check("handing over: Schwung opens on the slot's tab", first == "Slot 4", str(first))
        check("handing over: the next press in the same window opens its tab too", second == "Master FX", str(second))
        sw.close()

        # the bar
        check("bar: Live's light is on", "on" in pg.locator("#view-devices-led").get_attribute("class"))
        check("bar: the Set's name stands by the heading", "check set" in pg.locator("#mv-set").inner_text().lower())
        pg.wait_for_timeout(5500)
        check("bar: the foot counts the devices in Live", "5 DEVICES IN LIVE" in pg.locator("#health").inner_text().upper(), pg.locator("#health").inner_text())

        # the cost: no socket to Schwung, one read every five seconds
        n0 = len(reads)
        pg.wait_for_timeout(11000)
        got = len(reads) - n0
        check("cost: the page opens no socket to Schwung", not [u for u in sockets if ":7700" in u], str(sockets))
        check("cost: it reads Schwung's files every five seconds, no more", 1 <= got <= 3, f"{got} reads in 11 s")
        pg.click('header.bar [data-view="modules"]')
        pg.wait_for_timeout(500)
        n1 = len(reads)
        pg.wait_for_timeout(6000)
        check("cost: and not at all while another section is shown", len(reads) == n1, f"{len(reads) - n1} reads")
        pg.click('header.bar [data-view="devices"]')
        pg.wait_for_timeout(800)

        pg.set_viewport_size({"width": 390, "height": 860})
        pg.wait_for_timeout(500)
        check("phone: nothing wider than the screen", pg.evaluate("() => document.documentElement.scrollWidth <= innerWidth + 1"))
        real = [e for e in errors if "due to access control checks" not in e]
        check("no error on the page", not real, "; ".join(real))
        browser.close()
    sys.exit(0 if ok else 1)


if __name__ == "__main__":
    main()
