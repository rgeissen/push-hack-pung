# the Pung Installer's Move target pressed in WebKit against the stand-in Move (run.sh): run <url> <move ip> <shots>
import subprocess, sys, time
from playwright.sync_api import sync_playwright
url, ip, out = sys.argv[1], sys.argv[2], sys.argv[3]
fails = 0
def ok(c, w):
    global fails
    print(("ok   " if c else "FAIL ") + w); fails += 0 if c else 1
with sync_playwright() as p:
    b = p.webkit.launch(); pg = b.new_page(viewport={"width": 1100, "height": 950})
    pg.goto(url)
    pg.wait_for_selector("#panel h1", timeout=20000)
    time.sleep(1.5)  # (the release is read in the background)
    ok(pg.query_selector("#pick-move") is None and "Move" not in pg.inner_text("#panel"), "no Move before the gesture")
    for i in range(4):
        pg.click(".logo"); time.sleep(0.15)
    time.sleep(1.2)
    ok(pg.query_selector("#pick-move") is None, "four presses on the logo offer nothing")
    time.sleep(2.5)  # (the four fall out of the three seconds)
    for i in range(5):
        pg.click(".logo"); time.sleep(0.15)
    pg.wait_for_selector("#pick-move", timeout=10000)
    tag = pg.inner_text("#pick-move .tag")
    ok(tag.strip().lower() == "experimental", "five presses offer an Ableton Move, marked experimental (%r)" % tag)
    pg.screenshot(path=out + "/1-choose.png", full_page=True)
    pg.click("#pick-move")
    pg.wait_for_selector("text=Find your Move", timeout=20000)
    found = None
    for i in range(60):
        els = pg.query_selector_all(".pick-push")
        if els: found = [e.get_attribute("data-addr") for e in els]; break
        time.sleep(1)
    ok(found is not None and ip in found, "the search found the Move by its Move Manager page: %s" % found)
    if found and ip in found: pg.click(".pick-push[data-addr='%s']" % ip)
    else: pg.fill("#addr", ip); pg.click("#find button[type=submit]")
    pg.wait_for_selector("#code", timeout=60000)
    pg.screenshot(path=out + "/2-code.png", full_page=True)
    code = subprocess.run(["docker", "exec", "fmove", "cat", "/tmp/move-code"], capture_output=True, text=True).stdout.strip()
    ok(len(code) == 6, "the Move showed a code")
    pg.fill("#code", code); pg.press("#code", "Enter")
    pg.wait_for_selector("h1:text-is('Your Move')", timeout=90000)
    txt = pg.inner_text("#panel")
    ok("1.9.5" in txt, "the check reads Schwung 1.9.5")
    ok("Install Pung Sync" in txt, "the button installs Pung Sync")
    pg.screenshot(path=out + "/3-ready.png", full_page=True)
    pg.click("#install")
    try:
        pg.wait_for_selector("h1:has-text('is on your Move')", timeout=240000)
    except Exception:
        pg.screenshot(path=out + "/4-failed.png", full_page=True)
        print("the page instead:\n" + pg.inner_text("#panel"))
        raise
    txt = pg.inner_text("#panel")
    ok("Connect it on pung.live" in txt and "joins your account" in txt, "done: the hand-off to pung.live, joining by the sign-in")
    ok("firmware, samples and presets" in txt, "done: what travels is named")
    steps = pg.inner_text(".steps") if pg.query_selector(".steps") else ""
    ok("Downloading Pung" in steps and "Restarting the Move" in steps and "runs on your Move" in steps,
       "the steps: the download, the restart, Pung beside Schwung")
    pg.screenshot(path=out + "/4-done.png", full_page=True)
    b.close()
print("ALL OK" if not fails else "FAILED %d" % fails)
sys.exit(1 if fails else 0)
