# the Pung Installer run again against the stand-in Move that has a Pung Sync already (run.sh): the player chooses the
# Move, is let in by the key from before, and installs again. With "before" as the fourth argument the Move has the
# Pung Sync of before (its boot target): the check says the target goes. run <url> <move ip> <shots> [before]
import sys, time
from playwright.sync_api import sync_playwright
url, ip, out = sys.argv[1], sys.argv[2], sys.argv[3]
before = len(sys.argv) > 4 and sys.argv[4] == "before"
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
    pg.wait_for_selector("h1:text-is('Your Move')", timeout=90000)
    txt = pg.inner_text("#panel")
    if before:
        ok(pg.query_selector("#boot-before") is not None and "boot target of before goes" in txt, "a Pung Sync of before: the check says its boot target goes")
        ok("Nothing restarts" in txt, "and that nothing restarts")
    else:
        ok(pg.query_selector("#boot-before") is None, "no boot target is named on a Move whose Pung Sync is a service")
        ok("Schwung Manager runs it" in txt, "the check reads the service as on")
    pg.screenshot(path=out + ("/9-before-ready.png" if before else "/4b-again-ready.png"), full_page=True)
    pg.click("#install")
    try:
        pg.wait_for_selector("h1:has-text('is on your Move')", timeout=240000)
    except Exception:
        pg.screenshot(path=out + "/again-failed.png", full_page=True)
        print("the page instead:\n" + pg.inner_text("#panel"))
        raise
    ok(True, "installed again")
    pg.screenshot(path=out + ("/9-before-done.png" if before else "/4b-again-done.png"), full_page=True)
    b.close()
sys.exit(1 if fails else 0)
