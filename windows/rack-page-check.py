"""windows/rack-page-check.py: the Rack's page on this PC, pressed with a real pointer, heard back.

    python windows/rack-page-check.py <Pung's address> <loopback-level.exe>

Run by windows/rack-check.sh against its own development Pung (never the installed one), with a Python that has
Playwright (PUNG_TEST_PY). The page is opened in Chrome (PUNG_TEST_BROWSER, default chrome; chromium where
Playwright's own is installed): the Rack's tab, a chain added through the picker, the switch, Pung's keyboard
pressed with the mouse and with the computer's keys, and what Windows plays out of the device heard through
WASAPI loopback each time. Prints ok/FAIL lines; exits 1 on a failure.
"""
import json
import os
import subprocess
import sys
import threading
import time
import urllib.request

from playwright.sync_api import sync_playwright

BASE, LOOP = sys.argv[1].rstrip("/"), sys.argv[2]
fails = 0


def check(what, ok, more=""):
    global fails
    print(("ok   " if ok else "FAIL ") + what + (("  (" + more + ")") if more else ""))
    if not ok:
        fails += 1


def rack():
    return json.load(urllib.request.urlopen(BASE + "/api/rack", timeout=10))


def listen(ms):
    """starts hearing the device now; .join() gives the reading"""
    out = {}

    def run():
        out.update(json.loads(subprocess.run([LOOP, str(ms)], capture_output=True, text=True).stdout))

    t = threading.Thread(target=run)
    t.start()
    time.sleep(0.3)
    return lambda: (t.join(), out)[1]


with sync_playwright() as p:
    ch = os.environ.get("PUNG_TEST_BROWSER", "chrome")
    b = p.chromium.launch(channel=None if ch == "chromium" else ch)
    pg = b.new_page(viewport={"width": 1400, "height": 900})
    errors = []
    pg.on("pageerror", lambda e: errors.append(str(e)))
    pg.goto(BASE + "/")
    tab = pg.locator('.views button[data-view="rack"]')
    tab.wait_for(state="visible", timeout=20000)
    check("the Rack's tab is shown on this PC", tab.is_visible())
    tab.click()
    pg.wait_for_function("document.body.dataset.view === 'rack'", timeout=5000)

    # a chain through the picker, as a player adds one
    before = len(rack().get("chains") or [])
    pg.click("#rk-addbtn")
    pg.locator("#rk-pick.on").wait_for(timeout=5000)
    pg.fill("#rk-pick input", "braids")
    pg.click('#rk-pick li[data-mod="braids"]')
    pg.wait_for_function(f"document.querySelectorAll('#rk-side [data-pick]').length > {before} + 1", timeout=20000)
    chains = rack().get("chains") or []
    check("Braids, chosen in the picker, is a chain", len(chains) == before + 1
          and any(d.get("module") == "braids" for d in chains[-1].get("devices") or []))

    # the switch
    pg.click("label.switch:has(#rk-on)")
    pg.wait_for_function("() => document.getElementById('rk-on').checked", timeout=10000)
    for _ in range(20):
        if rack().get("playing"):
            break
        time.sleep(0.25)
    check("the switch starts it", rack().get("playing") is True)
    q = listen(700)()
    check("silence before a note", q.get("ok") and q.get("loud") == 0, json.dumps(q))

    # Pung's keyboard, pressed with the mouse: a key held for a second
    pg.click("#kb-toggle")
    pg.locator("#kb-keys [data-n]").first.wait_for(timeout=5000)
    key = pg.locator("#kb-keys [data-n='60']")
    if key.count() == 0:
        key = pg.locator("#kb-keys [data-n]").nth(12)
    box = key.bounding_box()
    done = listen(2200)
    pg.mouse.move(box["x"] + box["width"] / 2, box["y"] + box["height"] * 0.85)
    pg.mouse.down()
    time.sleep(1.0)
    pg.mouse.up()
    r = done()
    check("a key pressed with the mouse is heard at the device", r.get("ok") and r.get("peak", 0) > 0.02
          and r.get("loud", 0) >= 5, json.dumps(r))

    # the computer's keys (a, d, g: a chord), as every DAW maps them
    pg.locator("body").click(position={"x": 5, "y": 400})
    done = listen(2200)
    for k in "adg":
        pg.keyboard.down(k)
    time.sleep(1.0)
    for k in "adg":
        pg.keyboard.up(k)
    r = done()
    check("a chord on the computer's keys is heard", r.get("ok") and r.get("loud", 0) >= 5, json.dumps(r))
    time.sleep(1.5)  # (Braids' release)
    r = listen(700)()
    check("and nothing hangs on after the keys are let go", r.get("ok") and r.get("loud") == 0, json.dumps(r))

    # Panic answers, the switch stops it
    pg.click("#rk-panic")
    pg.click("label.switch:has(#rk-on)")
    pg.wait_for_function("() => !document.getElementById('rk-on').checked", timeout=10000)
    time.sleep(0.5)
    check("the switch stops it", rack().get("playing") is False)
    check("the page threw nothing", not errors, "; ".join(errors[:3]))
    b.close()

print()
print("all held" if not fails else f"{fails} failed")
sys.exit(1 if fails else 0)
