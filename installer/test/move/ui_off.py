# the Pung Installer against the stand-in Move after "an Ableton update" (its /opt/move/Move without Schwung's
# selector): it says Schwung is off, names Schwung's installer, and offers nothing to install: run <url> <ip> <shots>
import sys, time
from playwright.sync_api import sync_playwright
url, ip, out = sys.argv[1], sys.argv[2], sys.argv[3]
fails = 0
def ok(c, w):
    global fails
    print(("ok   " if c else "FAIL ") + w); fails += 0 if c else 1
with sync_playwright() as p:
    b = p.webkit.launch(); pg = b.new_page(viewport={"width": 1100, "height": 950})
    pg.goto(url)
    pg.wait_for_selector("#pick-move", timeout=20000)
    pg.click("#pick-move")
    pg.wait_for_selector("text=Find your Move", timeout=20000)
    pg.fill("#addr", ip); pg.click("#find button[type=submit]")
    pg.wait_for_selector("h1:text-is('Schwung is off on this Move')", timeout=90000)
    txt = pg.inner_text("#panel")
    ok("Ableton update" in txt and "Schwung's installer" in txt, "after an Ableton update: Schwung is off, its installer named")
    ok(pg.query_selector("#install") is None, "nothing to install while Schwung is off")
    pg.screenshot(path=out + "/7-schwung-off.png", full_page=True)
    b.close()
sys.exit(1 if fails else 0)
