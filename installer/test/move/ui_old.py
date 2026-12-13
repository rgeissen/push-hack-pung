# the Pung Installer against the stand-in Move with a Schwung before 1.10 (no background services) and a Pung Sync
# from before on it (run.sh): it says Schwung needs an update first, leaves the running Pung Sync as it is, and offers
# nothing to install: run <url> <move ip> <shots>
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
    pg.wait_for_selector("h1:text-is('Schwung needs an update first')", timeout=90000)
    txt = pg.inner_text("#panel")
    ok("1.9.5" in txt and "1.10" in txt and "background service" in txt, "a Schwung before 1.10: it says which it found, which it needs, and why")
    ok("keeps running as it is" in txt, "the Pung Sync on the Move is left running until then, and the page says so")
    ok(pg.query_selector("#install") is None, "nothing to install on a Schwung without services")
    ok(pg.query_selector("#recheck") is not None, "Look again is offered, for after Schwung's update")
    pg.screenshot(path=out + "/8-schwung-old.png", full_page=True)
    b.close()
sys.exit(1 if fails else 0)
