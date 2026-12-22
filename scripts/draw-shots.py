#!/usr/bin/env python3
"""scripts/draw-shots.py [frames dir] [out dir]   (make screens; build/shots -> build/screens)

The pictures of every instrument, in the look its windows have: what TestCardShots kept of each (the steps that draw it) is
replayed by Pung's own web code (src/web/panel.js) in this machine's WebKit and written as <id>/<name>.png and, for a light
page, <id>/<name>-light.png, and there with the original faceplate, where the maker drew one, <id>/<name>-original.png;
index.json beside them. Until 2026-12-22 they were the Push's own drawing, 960 points wide.

On a Mac the page is opened by macos/webkit-check.swift (Apple's own WebKit, nothing to install); elsewhere by Playwright's
Chromium, where it is there. Pillow (a palette of 256 colours: a third of the size, and nobody has seen the difference) is
asked for: without it the pictures are written as they come."""
import concurrent.futures, http.server, io, json, mimetypes, os, shutil, subprocess, sys, tempfile, threading, urllib.parse

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SHOTS = os.path.abspath(sys.argv[1] if len(sys.argv) > 1 else os.path.join(ROOT, "build", "shots"))
OUT = os.path.abspath(sys.argv[2] if len(sys.argv) > 2 else os.path.join(ROOT, "build", "screens"))
WIDE, PAGE = 1920, 1440  # a front panel stands large on a page of its own; the others are shown at half its width
try:
    from PIL import Image
except ImportError:
    Image = None
    print("no Pillow (pip install pillow): the pictures are three times as large as they need to be", file=sys.stderr)

index = json.load(open(os.path.join(SHOTS, "index.json")))
jobs = [{"id": i, "name": f[:-4], "w": x.get("width") or (WIDE if f in (x.get("panel"), x.get("default")) else PAGE), "light": x.get("light", True)}
        for i, x in sorted(index.items()) for f in dict.fromkeys([x.get("panel")] + [p["file"] for p in x.get("pages") or []]) if f]
new = tempfile.mkdtemp(prefix="screens-", dir=os.path.dirname(OUT))
pool = concurrent.futures.ThreadPoolExecutor(max(2, os.cpu_count() or 2))
kept, faults = [], []


def keep(path, raw):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    if Image is not None:
        i = Image.open(io.BytesIO(raw)).convert("RGBA")
        b = io.BytesIO()
        i.quantize(255, method=Image.Quantize.FASTOCTREE, dither=Image.Dither.NONE).save(b, "PNG", optimize=True)
        raw = b.getvalue()
    open(path, "wb").write(raw)


class Page(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *a):
        pass

    def answer(self, code, body=b"", kind="text/plain"):
        self.send_response(code)
        self.send_header("Content-Type", kind)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        p = urllib.parse.unquote(self.path.split("?")[0])
        if p == "/jobs":
            return self.answer(200, json.dumps(jobs).encode(), "application/json")
        for at, d in (("/repo/", ROOT), ("/shots/", SHOTS)):
            f = os.path.realpath(os.path.join(d, p[len(at):]))
            if p.startswith(at) and f.startswith(os.path.realpath(d) + os.sep) and os.path.isfile(f):
                return self.answer(200, open(f, "rb").read(), mimetypes.guess_type(f)[0] or "application/octet-stream")
        self.answer(404)

    def do_PUT(self):
        raw = self.rfile.read(int(self.headers["Content-Length"]))
        _, _, i, name = self.path.split("/")
        if i not in index or not name.endswith(".png") or "/" in name or raw[:4] != b"\x89PNG":
            return self.answer(400)
        kept.append(pool.submit(keep, os.path.join(new, i, name), raw))
        self.answer(200)


def open_page(url):
    if sys.platform == "darwin":
        tool = os.path.join(ROOT, "build", "macos", "webkit-check")
        src = os.path.join(ROOT, "macos", "webkit-check.swift")
        if not os.path.exists(tool) or os.path.getmtime(tool) < os.path.getmtime(src):
            os.makedirs(os.path.dirname(tool), exist_ok=True)
            subprocess.run(["swiftc", src, "-o", tool], check=True)
        js = os.path.join(new, "draw.js")
        open(js, "w").write("return await window.draw();")
        r = subprocess.run([tool, url, "400", "300", js, new, "dark"], capture_output=True, text=True)
        os.remove(js)
        return r.returncode == 0, (r.stdout + r.stderr).strip()
    from playwright.sync_api import sync_playwright
    with sync_playwright() as p:
        b = p.chromium.launch()
        pg = b.new_page()
        pg.set_default_timeout(600000)
        pg.goto(url)
        said = pg.evaluate("window.draw()")
        b.close()
        return said == "ok", said


srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Page)
threading.Thread(target=srv.serve_forever, daemon=True).start()
try:
    ok, said = open_page("http://127.0.0.1:%d/repo/scripts/draw-shots.html" % srv.server_port)
    for f in kept:
        f.result()
    due = sum(1 + j["light"] for j in jobs)
    if not ok or len(kept) < due:
        sys.exit("the pictures are not all drawn (%d of %d): %s" % (len(kept), due, said))
    json.dump(index, open(os.path.join(new, "index.json"), "w"), indent=1)
    if os.path.islink(OUT):
        os.remove(OUT)
    elif os.path.isdir(OUT):
        shutil.rmtree(OUT)
    os.chmod(new, 0o755)
    os.rename(new, OUT)
finally:
    shutil.rmtree(new, ignore_errors=True)
size = sum(os.path.getsize(os.path.join(d, f)) for d, _, fs in os.walk(OUT) for f in fs)
print("%s: %d pictures of %d instruments, %.1f MB" % (os.path.relpath(OUT, ROOT), len(jobs), len(index), size / 1e6))
