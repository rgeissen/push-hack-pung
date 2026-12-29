#!/usr/bin/env python3
"""scripts/colours-check.py <address of a Pung> <device>: an instrument that names colours of its own (push.theme({place})) stands in Pung's until
its player chooses "Their own colours" (the owner, 2026-12-29), the choice holds, and it leaves the place switcher's list of deployments alone (both
were kept under "pung.places" once: choosing Pung's colours threw the list away). PUNG_BROWSER names a Chromium; else Playwright's own."""
import json, os, sys
from playwright.sync_api import sync_playwright
U, N = sys.argv[1].rstrip("/"), sys.argv[2]; bad = 0
def ok(c, s):
    global bad; print(("ok    " if c else "FAIL  ") + s); bad += not c
with sync_playwright() as p:
    b = p.chromium.launch(executable_path=os.environ.get("PUNG_BROWSER") or None); x = b.new_context(viewport={"width": 1200, "height": 700}); g = x.new_page()
    lst = json.dumps({"list": [{"id": "p1", "name": "Push", "kind": "push", "addr": "192.168.0.9:7720"}], "at": ""}); keep = lambda: g.evaluate("localStorage.getItem('pung.places')")
    place = lambda q: q.evaluate("(document.querySelector('[data-place]')||{dataset:{}}).dataset.place||''")
    g.goto(U + "/"); g.evaluate("l=>localStorage.setItem('pung.places',l)", lst)
    w = x.new_page(); w.goto(f"{U}/strips.html?n={N}"); w.wait_for_timeout(2500); ok(place(w) == "", "a browser that chose nothing shows it in Pung's colours"); w.screenshot(path="/tmp/colours-pung.png")
    g.reload(); g.wait_for_timeout(1200); had = keep(); ok('"Push"' in (had or ""), "the list of deployments is there")
    pick = lambda c: (g.evaluate("c=>document.querySelector('[data-pl=\"'+c+'\"]').click()", c), g.wait_for_timeout(300), w.wait_for_timeout(700))
    mark = lambda: g.evaluate("[...document.querySelectorAll('[data-pl][aria-checked=\"true\"]')].map(m=>m.dataset.pl).join()")
    ok(mark() == "pung", "Appearance marks Pung's colours"); pick("own"); own = place(w); ok(own != "" and mark() == "own", f"chosen, an open window wears its own at once ({own})"); w.screenshot(path="/tmp/colours-own.png")
    w.reload(); w.wait_for_timeout(2000); ok(place(w) == own, "and still after it is opened again"); pick("pung"); ok(place(w) == "" and mark() == "pung", "back to Pung's at once"); ok(keep() == had, "the list of deployments is as it was")
    b.close()
sys.exit(1 if bad else 0)
