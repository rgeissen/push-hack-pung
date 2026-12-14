# The Pung Installer puts Vivace on the stand-in Move (movevivace.go): the player chooses the Move, is let in by the
# key from before, installs Pung Sync again, and on the last page presses the Vivace card. With "again" as the fourth
# argument a Vivace is there already: the page then says the new one plays after the Move's next start.
# run <url> <move ip> <shots> [again]
import sys
from playwright.sync_api import sync_playwright
url, ip, out = sys.argv[1], sys.argv[2], sys.argv[3]
again = len(sys.argv) > 4 and sys.argv[4] == "again"
fails = 0
def ok(c, w):
    global fails
    print(("ok   " if c else "FAIL ") + w); fails += 0 if c else 1
with sync_playwright() as p:
    b = p.webkit.launch(); pg = b.new_page(viewport={"width": 1100, "height": 1100})
    pg.goto(url)
    pg.wait_for_selector("#pick-move", timeout=20000)
    pg.click("#pick-move")
    pg.wait_for_selector("text=Find your Move", timeout=20000)
    pg.fill("#addr", ip); pg.click("#find button[type=submit]")
    pg.wait_for_selector("h1:text-is('Your Move')", timeout=90000)
    pg.click("#install")
    pg.wait_for_selector("h1:has-text('is on your Move')", timeout=240000)
    card = pg.inner_text("#vivace-card")
    if again:
        ok("is on this Move" in card and "Put the newest Vivace on it" in card, "the card names the Vivace that is there")
    else:
        ok("not on this Move yet" in card and "Put Vivace on this Move" in card, "the card says Vivace is not there, and offers it")
    ok("Your own files in its folder stay" in card, "and that the player's own files stay")
    pg.screenshot(path=out + ("/12-vivace-again.png" if again else "/11-vivace-offer.png"), full_page=True)
    pg.click("#move-vivace")
    try:
        pg.wait_for_selector("#vivace-card:has-text('is on your Move')", timeout=240000)
    except Exception:
        pg.screenshot(path=out + "/vivace-failed.png", full_page=True)
        print("the card instead:\n" + pg.inner_text("#vivace-card"))
        raise
    card = pg.inner_text("#vivace-card")
    if again:
        ok("after the Move's next start" in card, "a Vivace that was there: the page says the new one plays after the Move's next start")
    else:
        ok("Pick it in a slot" in card, "a first Vivace: the page says where to find it")
    ok(pg.query_selector("#move-vivace") is None, "the press is gone once it is done")
    over = pg.evaluate("[...document.querySelectorAll('#vivace-card *')].filter(e => e.getBoundingClientRect().right > document.documentElement.clientWidth + 1).length")
    ok(over == 0, "nothing of the card stands beyond the page")
    pg.screenshot(path=out + ("/12-vivace-again-done.png" if again else "/11-vivace-done.png"), full_page=True)
    b.close()
sys.exit(1 if fails else 0)
