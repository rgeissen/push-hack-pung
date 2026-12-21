#!/usr/bin/env python3
# scripts/look-parity.py <gallery dir> [served root] [port]: the window's replay of every frame the gallery recorded
# in the Push's look (PUNG_GALLERY_LOOK=push) held against Go's own picture of it (<name>.png), with
# frame-parity.py's measure: a frame fails where over 0.5 % of its pixels are more than 32 apart, or over 0.15 % more
# than 96. The replay is drawn by headless Chrome (look-view.html?stack), forty frames a screenshot.
# Needs Python with PIL, Google Chrome, and the repository's root served (python3 -m http.server <port>).
import json, os, subprocess, sys, tempfile
from PIL import Image

gal = os.path.abspath(sys.argv[1])
root = os.path.abspath(sys.argv[2]) if len(sys.argv) > 2 else os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
port = sys.argv[3] if len(sys.argv) > 3 else "8766"
CHROME = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
rel = os.path.relpath(gal, root)
names = sorted(f[:-5] for f in os.listdir(gal) if f.endswith(".json") and os.path.exists(os.path.join(gal, f[:-5] + ".png")))
json.dump(names, open(os.path.join(gal, "list.json"), "w"))
N, bad, worst = 40, [], (0.0, "")
with tempfile.TemporaryDirectory() as tmp:
    for start in range(0, len(names), N):
        part = names[start:start + N]
        shot = os.path.join(tmp, "s.png")
        url = f"http://127.0.0.1:{port}/scripts/look-view.html?d={rel}&stack=list.json&from={start}&n={N}"
        subprocess.run([CHROME, "--headless=new", "--disable-gpu", "--hide-scrollbars", "--force-device-scale-factor=1",
                        f"--window-size=960,{160 * len(part)}", "--virtual-time-budget=60000", f"--screenshot={shot}", url],
                       capture_output=True, timeout=300)
        im = Image.open(shot).convert("RGB")
        for i, name in enumerate(part):
            got = im.crop((0, 160 * i, 960, 160 * (i + 1)))
            want = Image.open(os.path.join(gal, name + ".png")).convert("RGB")
            a, b = got.load(), want.load()
            d32 = d96 = 0
            for y in range(160):
                for x in range(960):
                    p, q = a[x, y], b[x, y]
                    d = max(abs(p[0] - q[0]), abs(p[1] - q[1]), abs(p[2] - q[2]))
                    if d > 32:
                        d32 += 1
                        if d > 96:
                            d96 += 1
            p32, p96 = d32 / 1536.0, d96 / 1536.0  # percent of 153600
            if p32 > worst[0]:
                worst = (p32, name)
            if p32 > 0.5 or p96 > 0.15:
                bad.append(f"{name}: {p32:.2f} % over 32, {p96:.2f} % over 96")
        print(f"{min(start + N, len(names))} of {len(names)}", file=sys.stderr)
print(json.dumps({"frames": len(names), "failed": len(bad), "bad": bad[:40], "worst": f"{worst[0]:.3f} % ({worst[1]})"}, indent=1))
sys.exit(1 if bad else 0)
