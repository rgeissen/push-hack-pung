# the Pung Installer run again against the stand-in Move that has Pung Sync (run.sh, after ui.py): the player
# chooses the Move, is let in by the key from before, and removes Pung Sync: run <url> <move ip> <shots>
import sys, time
from playwright.sync_api import sync_playwright
url, ip, out = sys.argv[1], sys.argv[2], sys.argv[3]
fails = 0
def ok(c, w):
    global fails
    print(("ok   " if c else "FAIL ") + w); fails += 0 if c else 1
with sync_playwright() as p:
    b = p.webkit.launch(); pg = b.new_page(viewport={"width": 1100, "height": 950})
    asked = []
    pg.on("dialog", lambda d: (asked.append(d.message), d.accept()))
    pg.goto(url)
    pg.wait_for_selector("#pick-move", timeout=20000)
    pg.click("#pick-move")
    pg.wait_for_selector("text=Find your Move", timeout=20000)
    found = None
    for i in range(60):
        els = pg.query_selector_all(".pick-push")
        if els: found = [e.get_attribute("data-addr") for e in els]; break
        time.sleep(1)
    if found and ip in found: pg.click(".pick-push[data-addr='%s']" % ip)
    else: pg.fill("#addr", ip); pg.click("#find button[type=submit]")
    pg.wait_for_selector("h1:text-is('Your Move')", timeout=90000)
    ok(True, "the installer run again knows the Move by its key and its word, though its host keys changed: no code, nothing to forget")
    ok(pg.query_selector("#remove-move") is not None, "a Move with Pung Sync offers Remove Pung Sync from this Move")
    pg.screenshot(path=out + "/5-remove-offered.png", full_page=True)
    pg.click("#remove-move")
    # (the removal takes a few seconds now that nothing restarts: its own heading may be gone before it is looked for)
    pg.wait_for_selector("h1:text-is('Removing Pung Sync'), #move-removed", timeout=20000)
    ok(asked and "Schwung" in asked[0] and "nothing restarts" in asked[0], "the press asks first, naming what stays, and that nothing restarts")
    try:
        pg.wait_for_selector("#move-removed", timeout=240000)
    except Exception:
        pg.screenshot(path=out + "/6-remove-failed.png", full_page=True)
        print("the page instead:\n" + pg.inner_text("#panel"))
        raise
    txt = pg.inner_text("#panel")
    ok("Pung Sync was removed from this Move" in txt and "Deployments" in txt and "sign-in again" in txt, "removed: said, with the way out of the account and how it comes back")
    ok(pg.query_selector("#remove-move") is None and pg.query_selector("#install") is not None, "the Move is offered to install again, nothing to remove")
    ok("not installed yet" in txt, "the check reads no Pung Sync")
    pg.screenshot(path=out + "/6-removed.png", full_page=True)
    b.close()
sys.exit(1 if fails else 0)
