# How the installer's page ends, pressed in WebKit against a stand-in for the installer (no install, no
# network): the page served from installer/ui, its /api/ answered from here.
#   PUNG_TEST_PY=<a python with playwright> installer/test/finish/run.sh
# After a finished install the page must end on what was installed, never "has stopped, start it again"
# (the owner, 2026-12-07: that read as a failure after a good install on his Mac). An installer that is
# gone in the middle of its work still asks to be started again.
import http.server, json, os, sys, threading
from playwright.sync_api import sync_playwright

UI = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "ui")
KEY = "k" * 32
MAC_DONE = {"target": "mac", "computer": "Mac", "on_computer": True, "phase": "done", "rack": False,
            "mac": {"supported": True, "pung": "0.11.0", "port": 7720, "running": True},
            "steps": [{"state": "done", "text": "Pung 0.11.0 is in place"}]}
PUSH_DONE = {"target": "push", "phase": "done", "live_restarted": True,
             "push": {"addr": "192.168.0.50", "ip4": "192.168.0.50", "pung": "0.11.0", "pung_port": 7720, "vst3": "on"},
             "steps": [{"state": "done", "text": "Pung 0.11.0 is on your Push"}]}
MAC_READY = dict(MAC_DONE, phase="ready", steps=[], mac={"supported": True, "pung": "", "port": 7720})

class Stand:
    state, alive, quits = None, True, 0

class H(http.server.SimpleHTTPRequestHandler):
    def __init__(self, *a, **k): super().__init__(*a, directory=UI, **k)
    def log_message(self, *a): pass
    def do_POST(self):
        if not Stand.alive or self.headers.get("X-Pung-Key") != KEY:
            self.send_response(502 if not Stand.alive else 403); self.end_headers(); return
        if self.path == "/api/quit":
            Stand.quits += 1; Stand.alive = False
        b = json.dumps(Stand.state).encode()
        self.send_response(200); self.send_header("Content-Type", "application/json"); self.end_headers(); self.wfile.write(b)

srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), H)
threading.Thread(target=srv.serve_forever, daemon=True).start()
url = "http://127.0.0.1:%d/#%s" % (srv.server_address[1], KEY)

fails = 0
def ok(c, w):
    global fails
    print(("ok   " if c else "FAIL ") + w); fails += 0 if c else 1

with sync_playwright() as p:
    b = p.webkit.launch()
    def page(state):
        Stand.state, Stand.alive = state, True
        pg = b.new_page(viewport={"width": 1100, "height": 900})
        pg.goto(url)
        return pg

    # 1. a Mac, installed; the player presses Close the installer
    pg = page(MAC_DONE)
    pg.wait_for_selector("#quit", timeout=10000)
    pg.click("#quit")
    pg.wait_for_selector("text=The installer has closed", timeout=5000)
    t = pg.inner_text("#panel")
    ok(Stand.quits == 1, "Close asks the installer to end")
    ok("Pung 0.11.0 is on this Mac" in t, "after Close the page says what is installed: %r" % t.splitlines()[:2])
    ok("Start Pung Installer again" not in t and "has stopped" not in t, "after Close nothing reads as a failure")
    ok(pg.get_attribute("a.btn", "href") == "http://127.0.0.1:7720/", "it links to Pung's page on this Mac")
    pg.wait_for_timeout(2500)
    ok("The installer has closed" in pg.inner_text("#panel"), "and it stays so (the page stops asking)")
    if os.environ.get("PUNG_TEST_SHOT"):  # a picture of the page, where asked for
        pg.screenshot(path=os.environ["PUNG_TEST_SHOT"], full_page=True)
    pg.close()

    # 2. a Push, installed; the installer ends without a press (it ends by itself once its page is quiet)
    pg = page(PUSH_DONE)
    pg.wait_for_selector("#quit", timeout=10000)
    Stand.alive = False
    pg.wait_for_selector("text=The installer has closed", timeout=5000)
    t = pg.inner_text("#panel")
    ok("Pung 0.11.0 is on your Push" in t and "has stopped" not in t, "a finished install whose installer ended says so: %r" % t.splitlines()[:2])
    ok(pg.get_attribute("a.btn", "href") == "http://192.168.0.50:7720/", "it links to Pung's page on the Push")
    pg.close()

    # 3. the installer gone before anything was installed: start it again
    pg = page(MAC_READY)
    pg.wait_for_selector("#install", timeout=10000)
    Stand.alive = False
    pg.wait_for_selector("text=The installer has stopped", timeout=5000)
    ok("Start Pung Installer again" in pg.inner_text("#panel"), "an installer gone mid-way still asks to be started again")
    pg.close()
    b.close()
srv.shutdown()
print("ALL OK" if not fails else "FAILED %d" % fails)
sys.exit(1 if fails else 0)
