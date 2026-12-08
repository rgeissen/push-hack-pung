#!/usr/bin/env python3
"""scripts/take-check.py <a Pung's page, e.g. http://192.168.0.52:7720>: a collection coming in, pressed with a real
pointer (Playwright; WebKit, or PUNG_TEST_BROWSER=chrome). The owner, 2026-12-08: "also show a progress bar for the
intake", after Lucy Blake's Bank 3 came with 102 of its 125 presets and pressing again changed nothing.

What the deployment answers is stood in for (page.route), so nothing is taken anywhere:

  the press        the row's button becomes a bar that fills as the presets come ("n of m"), and says so while a holder
                   asks for a pause
  the end          the bar goes; the toast says how many came and, where some could not be had, how to get them
  partly here      a collection taken partly says "Get the n missing" in its row and on its own page, and that press
                   is a take like the first
  a reload         a collection still coming in when the page opens shows its bar
Exits 1 on any failed check."""
import json
import os
import re
import sys
import threading
import time
from playwright.sync_api import sync_playwright

ok = True


def check(name, cond, more=""):
    global ok
    print(("ok   " if cond else "FAIL ") + name + (f" ({more})" if more and not cond else ""))
    ok = ok and bool(cond)


CID = "c0" * 32


def obj(here=False, missing=0):
    return {"id": CID, "kind": "collection", "name": "Check Bank", "module": "vivace", "modules": ["vivace"], "count": 12,
            "by": "Lucy Blake", "offers": 2, "ratings": 0, "here": here, "missing": missing, "certified": True}


def main():
    base = sys.argv[1].rstrip("/") if len(sys.argv) > 1 else sys.exit(__doc__)
    W = {"job": None, "here": False, "missing": 0, "takes": 0, "release": threading.Event()}

    def find(route):
        j = {"ok": True, "objects": [obj(W["here"], W["missing"])], "total": 1, "rest": 0, "more": False,
             "kinds": {"collection": 1}, "modules": [], "makers": [], "tags": [], "index": {}, "shares": {"presets": True, "stacks": True}, "member": True}
        route.fulfill(status=200, content_type="application/json", body=json.dumps(j))

    def progress(route):
        jobs = [W["job"]] if W["job"] else []
        route.fulfill(status=200, content_type="application/json", body=json.dumps({"ok": True, "jobs": jobs}))

    STEPS = [("taking", 3, None), ("taking", 6, None), ("waiting", 6, 3), ("taking", 9, None), ("taking", 10, None)]

    def take(route):
        # answered later, from the check's own loop (advance): a route handler runs on the check's thread
        W["takes"] += 1
        W["pending"], W["t0"] = route, time.time()
        W["job"] = {"id": CID, "name": "Check Bank", "total": 12, "done": 0, "state": "fetching", "started": "2026-12-08T20:00:00Z"}

    def advance():
        """the job as the deployment would have it by now, and the press answered at its end"""
        if not W.get("pending"):
            return
        i = int((time.time() - W["t0"]) / 0.9)
        if i < len(STEPS):
            state, done, wait = STEPS[i]
            W["job"].update(state=state, done=done, until=(time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(time.time() + wait)) if wait else "0001-01-01T00:00:00Z"))
            return
        missed = ["Preset 11", "Preset 12"] if W["takes"] == 1 else []
        W["here"], W["missing"] = True, len(missed)
        W["job"] = None
        route, W["pending"] = W["pending"], None
        route.fulfill(status=200, content_type="application/json",
                      body=json.dumps({"ok": True, "name": "Check Bank", "missed": missed, "total": 12, "done": 12 - len(missed)}))

    def wait(ms):
        t = time.time() + ms / 1000
        while time.time() < t:
            advance()
            pg.wait_for_timeout(100)

    with sync_playwright() as p:
        browser = (p.chromium.launch(channel="chrome") if os.environ.get("PUNG_TEST_BROWSER") == "chrome" else p.webkit.launch())
        pg = browser.new_page(viewport={"width": 1440, "height": 1000})
        errors = []
        pg.on("pageerror", lambda e: errors.append(str(e)))

        pg.route(re.compile(re.escape(base) + r"/api/network/find(\?.*)?$"), find)
        # a member that shares presets (a stand-in Pung is in no network; the Move is)
        pg.route(re.compile(re.escape(base) + r"/api/network$"), lambda route: route.fulfill(status=200, content_type="application/json", body=json.dumps(
            {"ok": True, "on": True, "member": True, "signed_in": True, "shares": {"presets": True, "stacks": True}, "members": [], "incoming": [],
             "index": {"members": 3, "seen": 10}, "recent": [], "offering": {}, "stats": {}})))
        pg.route(re.compile(re.escape(base) + r"/api/network/take/progress(\?.*)?$"), progress)
        pg.route(re.compile(re.escape(base) + r"/api/network/take$"), take)
        pg.goto(base + "/#library")
        pg.reload()
        pg.wait_for_timeout(1200)
        pg.click('[data-scope="global"][data-of="lib"]')
        btn = pg.locator(f'#nb-list [data-take="collection/{CID}"]')
        btn.wait_for(timeout=15000)
        check("the row offers to take the collection", "Take the collection" in btn.inner_text())

        # the press: a bar, filling, that says when a holder asks for a pause
        seen = {"bar": False, "count": False, "pause": False}
        btn.click()
        t0 = time.time()
        while time.time() - t0 < 8:
            el = pg.locator(f'[data-taking="{CID}"]')
            if el.count():
                seen["bar"] = seen["bar"] or el.locator(".progress").count() == 1
                tx = el.inner_text()
                seen["count"] = seen["count"] or bool(re.search(r"\b\d+ of 12\b", tx))
                seen["pause"] = seen["pause"] or "pause" in tx
            if not W.get("pending") and pg.locator("#toast:not([hidden])").count() and "Check Bank" in pg.locator("#toast").inner_text():
                break
            wait(150)
        check("the press: the button becomes a bar", seen["bar"])
        check("the bar counts the presets as they come", seen["count"])
        check("the bar says when a holder asks for a pause", seen["pause"])
        toast = pg.locator("#toast").inner_text()
        check("the end: the toast says how many came and how to get the rest", "10 of 12" in toast and "Get the 2 missing" in toast, toast)
        wait(1500)
        again = pg.locator(f'#nb-list [data-take="collection/{CID}"]')
        check("partly here: the row says Get the 2 missing", again.count() == 1 and "Get the 2 missing" in again.inner_text())
        pg.locator("#nb-list .nb-row [data-more]").first.click()
        pg.wait_for_timeout(500)
        sheet = pg.locator("#nb-sheet")
        check("partly here: its own page says so too", "Get the 2 missing" in sheet.inner_text())
        sheet.locator(f'[data-sheet-take="collection/{CID}"]').click()
        t0 = time.time()
        while time.time() - t0 < 10 and W["takes"] < 2:
            wait(100)
        wait(5500)
        check("partly here: that press takes it again, and it is complete", W["takes"] == 2 and "all 12 presets" in pg.locator("#toast").inner_text(),
              pg.locator("#toast").inner_text())

        # a reload while one comes in: its bar is there
        W["job"] = {"id": CID, "name": "Check Bank", "total": 12, "done": 5, "state": "taking", "started": "2026-12-08T20:00:00Z"}
        W["here"], W["missing"] = False, 0
        pg.reload()
        pg.wait_for_timeout(1200)
        pg.click('[data-scope="global"][data-of="lib"]')
        bar = pg.locator(f'[data-taking="{CID}"]')
        bar.wait_for(timeout=8000)
        check("a reload: a collection still coming in shows its bar", "5 of 12" in bar.inner_text())
        W["job"] = None
        # (WebKit reports each request a reload cuts off as "cannot load ... due to access control checks", caught or
        # not: the page's own status poll does it too. Those, and only those, are the check's reloads, not the page's)
        real = [e for e in errors if "due to access control checks" not in e]
        check("no error on the page", not real, "; ".join(real))
        browser.close()
    sys.exit(0 if ok else 1)


if __name__ == "__main__":
    main()
