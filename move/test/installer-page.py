# the installer's Move target, pressed in WebKit against a real Move: run <url-with-token> <move ip>
# (the installer started with PUNG_INSTALL_JSON naming a release that has a package for a Move)
import sys, time
from playwright.sync_api import sync_playwright
url, ip = sys.argv[1], sys.argv[2]
out = sys.argv[3] if len(sys.argv) > 3 else "/tmp"
install = "--no-install" not in sys.argv
fails = 0
def ok(c, w):
    global fails
    print(("ok   " if c else "FAIL ") + w); fails += 0 if c else 1
with sync_playwright() as p:
    b = p.webkit.launch(); pg = b.new_page(viewport={"width": 1100, "height": 950})
    pg.goto(url)
    pg.wait_for_selector("#panel h1", timeout=20000)
    time.sleep(1.5)
    for i in range(5):  # the hidden gesture: five presses on the logo
        pg.click(".logo"); time.sleep(0.15)
    pg.wait_for_selector("#pick-move", timeout=20000)
    ok(True, "the hidden gesture offers an Ableton Move")
    pg.screenshot(path=out + "/move-1-choose.png", full_page=True)
    pg.click("#pick-move")
    pg.wait_for_selector("text=Find your Move", timeout=20000)
    # the search runs by itself; the Move should be listed by Move Manager's page
    found = None
    for i in range(60):
        els = pg.query_selector_all(".pick-push")
        if els: found = [e.get_attribute("data-addr") for e in els]; break
        time.sleep(1)
    ok(found is not None and ip in found, "the search found the Move by itself: %s" % found)
    pg.screenshot(path=out + "/move-2-find.png", full_page=True)
    if found and ip in found: pg.click(".pick-push[data-addr='%s']" % ip)
    else: pg.fill("#addr", ip); pg.click("#find button[type=submit]")
    pg.wait_for_selector("h1:text-is('Your Move')", timeout=60000)
    ok(pg.is_visible("text=Schwung"), "the check names Schwung on the Move")
    txt = pg.inner_text("#panel")
    ok("1.9.5" in txt, "Schwung's version is read (1.9.5): %s" % ("yes" if "1.9.5" in txt else txt[:200]))
    ok("Pung Sync" in txt and ("again" in txt or "Update" in txt or "Install Pung" in txt), "the button says what will be done with Pung Sync")
    pg.screenshot(path=out + "/move-3-ready.png", full_page=True)
    if not install:
        b.close(); print("ALL OK (stopped before installing)" if not fails else "FAILED %d" % fails); sys.exit(1 if fails else 0)
    pg.click("#install")
    pg.wait_for_selector("h1:has-text('is on your Move')", timeout=240000)
    txt = pg.inner_text("#panel")
    ok("Connect it on pung.live" in txt, "done: the hand-off to pung.live is offered")
    ok(ip + ":7720" in pg.content() or ip in txt, "done: the Move's address is named")
    ok("joins your account" in txt, "done: it joins the account by the sign-in")
    steps = pg.inner_text(".steps") if pg.query_selector(".steps") else ""
    ok("Restarting the Move" in steps and "runs on your Move" in steps, "the steps: restart, then Pung runs beside Schwung")
    pg.screenshot(path=out + "/move-4-done.png", full_page=True)
    b.close()
print("ALL OK" if not fails else "FAILED %d" % fails)
sys.exit(1 if fails else 0)
