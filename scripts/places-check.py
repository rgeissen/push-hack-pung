#!/usr/bin/env python3
"""scripts/places-check.py: the place switcher (src/web/places.js) in WebKit, with a real pointer.

A deployment's page, handed the list pung.live hands over, lists each deployment once: an entry this
browser connected before it knew the deployment's certificate and the account's entry of the same
deployment are one, and the page's own Pung is never listed again under its other address (the owner's
Push, 2026-12-07: Push, Mac Air and Move twice each). Needs Playwright with WebKit; no Pung, no network."""
import base64, functools, http.server, json, os, shutil, sys, tempfile, threading
from playwright.sync_api import sync_playwright

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
PUSH, AIR, MOVE, MINI = "4d" * 32, "aa" * 32, "bb" * 32, "cc" * 32


def main():
    d = tempfile.mkdtemp(prefix="places-")
    try:
        shutil.copy(os.path.join(ROOT, "src", "web", "places.js"), d)
        open(os.path.join(d, "index.html"), "w").write('<!doctype html><html data-kind="push"><head><meta charset="utf-8"></head>'
                                                      '<body><div data-places="deployment"></div><script src="places.js"></script></body></html>')
        os.makedirs(os.path.join(d, "api", "peers"))
        open(os.path.join(d, "api", "peers", "identity"), "w").write(json.dumps({"ok": True, "id": PUSH}))

        class Quiet(http.server.SimpleHTTPRequestHandler):
            def log_message(self, *a):
                pass
        srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), functools.partial(Quiet, directory=d))
        threading.Thread(target=srv.serve_forever, daemon=True).start()
        lst = [
            {"id": "p1", "name": "Push", "kind": "push", "addr": "push.d.pung.live:7721"},
            {"id": "m1", "name": "Mac Air", "kind": "mac", "addr": "127.0.0.1"},
            {"id": "v1", "name": "Move", "kind": "move", "addr": "192.168.0.52"},
            {"id": "acct-" + AIR, "fp": AIR, "name": "Mac Air", "kind": "mac", "addr": "127.0.0.1"},
            {"id": "acct-" + MOVE, "fp": MOVE, "name": "Move", "kind": "move", "addr": "192.168.0.52"},
            {"id": "acct-" + PUSH, "fp": PUSH, "name": "Push", "kind": "push", "addr": "192.168.0.134:7720"},
            {"id": "acct-" + MINI, "fp": MINI, "name": "Mac Mini", "kind": "mac", "addr": "192.168.0.158:7720"},
        ]
        enc = base64.urlsafe_b64encode(json.dumps({"list": lst, "at": "p1"}).encode()).decode().rstrip("=")
        with sync_playwright() as p:
            b = p.webkit.launch()
            pg = b.new_page()
            pg.goto(f"http://127.0.0.1:{srv.server_address[1]}/index.html?places={enc}")
            pg.wait_for_timeout(500)
            pg.click(".pls-btn")
            pg.wait_for_timeout(300)
            names = pg.eval_on_selector_all(".pls-item[data-go] b", "els => els.map(e => e.textContent)")
            here = pg.eval_on_selector_all('.pls-item[aria-current="true"] b', "els => els.map(e => e.textContent)")
            b.close()
        srv.shutdown()
        want = ["Push", "Mac Air", "Move", "Mac Mini"]
        if sorted(names) != sorted(want) or here != ["Push"]:
            print("FAIL: the switcher lists %s (here: %s), want each of %s once" % (names, here, want))
            sys.exit(1)
        print("ok: each deployment once, this one marked here")
        roster_case()
    finally:
        shutil.rmtree(d, ignore_errors=True)


# A Move's page handed what a browser guessed long ago: itself as "Your Push", a PC as a Push (the owner's Move,
# 2026-12-08). Its own Pung's roster says each one's kind and name, and that is what the switcher shows.
PC = "dd" * 32


def roster_case():
    d = tempfile.mkdtemp(prefix="places-")
    try:
        shutil.copy(os.path.join(ROOT, "src", "web", "places.js"), d)
        open(os.path.join(d, "index.html"), "w").write('<!doctype html><html data-kind="move"><head><meta charset="utf-8"></head>'
                                                      '<body><div data-places="deployment"></div><script src="places.js"></script></body></html>')
        os.makedirs(os.path.join(d, "api", "peers"))
        open(os.path.join(d, "api", "peers", "identity"), "w").write(json.dumps({"ok": True, "id": MOVE}))
        open(os.path.join(d, "api", "peers", "index.html"), "w").write(json.dumps({"ok": True,
            "self": {"id": MOVE, "name": "Move", "kind": "move"},
            "peers": [{"id": AIR, "name": "Mac Air", "kind": "mac"}, {"id": PC, "name": "Win Mini", "kind": "pc"},
                      {"id": PUSH, "name": "Push", "kind": "push"}]}))

        class Quiet(http.server.SimpleHTTPRequestHandler):
            def log_message(self, *a):
                pass

            def do_GET(self):
                if self.path.split("?")[0] == "/api/peers":
                    self.path = "/api/peers/index.html"
                return super().do_GET()
        srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), functools.partial(Quiet, directory=d))
        threading.Thread(target=srv.serve_forever, daemon=True).start()
        port = srv.server_address[1]
        lst = [
            {"id": "acct-" + MOVE, "fp": MOVE, "name": "Your Push", "kind": "push", "addr": "127.0.0.1:%d" % port},
            {"id": "acct-" + AIR, "fp": AIR, "name": "Mac Air", "kind": "mac", "addr": "127.0.0.1"},
            {"id": "acct-" + PC, "fp": PC, "name": "Win Mini", "kind": "push", "addr": "192.168.0.130:7720"},
            {"id": "acct-" + PUSH, "fp": PUSH, "name": "Push", "kind": "push", "addr": "push.d.pung.live:7721"},
        ]
        enc = base64.urlsafe_b64encode(json.dumps({"list": lst, "at": "acct-" + MOVE}).encode()).decode().rstrip("=")
        with sync_playwright() as p:
            b = p.webkit.launch()
            pg = b.new_page()
            pg.goto(f"http://127.0.0.1:{port}/index.html?places={enc}")
            pg.wait_for_timeout(600)
            pg.click(".pls-btn")
            pg.wait_for_timeout(300)
            rows = pg.eval_on_selector_all(".pls-item[data-go]", "els => els.map(e => [e.querySelector('b').textContent, e.querySelector('small').textContent.split(' · ')[0], e.getAttribute('aria-current')])")
            b.close()
        srv.shutdown()
        got = {r[0]: (r[1], r[2]) for r in rows}
        want = {"Move": ("Ableton Move", "true"), "Win Mini": ("PC", "false"), "Mac Air": ("Mac", "false"), "Push": ("Ableton Push 3", "false")}
        if got != want:
            print("FAIL: the switcher shows %s, want %s" % (got, want))
            sys.exit(1)
        print("ok: each deployment by its own Pung's word: the Move is the Move, the PC a PC")
    finally:
        shutil.rmtree(d, ignore_errors=True)


if __name__ == "__main__":
    main()
