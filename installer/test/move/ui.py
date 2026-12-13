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
    pg.wait_for_selector("#pick-move", timeout=10000)
    ok(pg.query_selector(".logo") is not None, "the page has its logo")
    tag = pg.inner_text("#pick-move .tag")
    ok(tag.strip().lower() == "beta", "an Ableton Move is offered from the start, marked beta (%r)" % tag)
    ok("open in Live" in pg.inner_text("#pick-move"), "the Move's choice names the Sets in Live")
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
    ok("1.10.0" in txt, "the check reads Schwung 1.10.0")
    ok("Install Pung Sync" in txt, "the button installs Pung Sync")
    ok("background service of Schwung's" in txt and "Schwung Manager" in txt, "the check says Pung Sync will run as a background service, and where its switch is")
    ok("Nothing restarts" in txt and "boot target" not in txt, "nothing restarts, and no boot target is named on a Move that never had one")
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
    hrefs = [a.get_attribute("href") for a in pg.query_selector_all("#panel a")]
    ok("https://pung.live/move.html" in hrefs and "https://pung.live/move-faq.html" in hrefs, "done: the guide and the questions are linked")
    steps = pg.inner_text(".steps") if pg.query_selector(".steps") else ""
    ok("Downloading Pung" in steps and "background service" in steps and "runs on your Move" in steps and "Restarting" not in steps,
       "the steps: the download, the service switched on, Pung beside Schwung, and no restart")
    ok("as its background service" in txt and "Schwung Manager" in txt, "done: it runs as Schwung's background service, with its switch in Schwung Manager")
    pg.screenshot(path=out + "/4-done.png", full_page=True)
    b.close()
print("ALL OK" if not fails else "FAILED %d" % fails)
sys.exit(1 if fails else 0)
