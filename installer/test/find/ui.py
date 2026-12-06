# the installer's find step, pressed in WebKit: run.sh <token> <push 1> <push 2> <other device>
import sys
from playwright.sync_api import sync_playwright
token, p1, p2, other = sys.argv[1:5]
fails = 0
def ok(c, w):
    global fails
    print(("ok   " if c else "FAIL ") + w); fails += 0 if c else 1
with sync_playwright() as p:
    b = p.webkit.launch(); pg = b.new_page(viewport={"width": 1100, "height": 950}, accept_downloads=True)
    pg.goto("http://127.0.0.1:7001/#" + token)
    pg.wait_for_selector(".pick-push", timeout=30000)
    addrs = [x.get_attribute("data-addr") for x in pg.query_selector_all(".pick-push")]
    ok(sorted(addrs) == sorted([p1, p2]), "both Pushes listed, found by themselves: %s" % addrs)
    ok(other not in addrs, "the other device that answers SSH is not listed")
    ok(pg.is_visible("text=Press the one to install on"), "two Pushes: the page asks which")
    ok(not pg.is_visible("text=router"), "no router to look into")
    pg.screenshot(path=sys.argv[0].rsplit("/", 1)[0] + "/found.png", full_page=True)
    with pg.expect_download() as d:
        pg.click("#report")
    text = open(d.value.path()).read()
    # (addresses are shortened in a report since installer 0.6.2: 172.20.0.2 -> 172.20.0.x)
    short = p1.rsplit(".", 1)[0] + ".x"
    ok("search: found" in text and short in text and p1 not in text, "the report says what the search found, its address shortened")
    ok("BEGIN" not in text and "ssh-" not in text, "the report holds no key")
    pg.click(".pick-push[data-addr='%s']" % p2)
    pg.wait_for_selector("text=Let this computer in", timeout=30000)
    ok(True, "pressing a Push goes on with that one (the key step: it has not let this computer in)")
    b.close()
print("ALL OK" if not fails else "FAILED %d" % fails)
sys.exit(1 if fails else 0)
