#!/usr/bin/env python3
"""scripts/strip-raster.py <Go's pictures> <WebKit's> [sheet.png]: Pung's own drawing of the new look (src/striprast.go) held to a browser's.

Both draw the frames TestCardShots kept, at 960 x 160 (PUNG_RASTER ... go test -run TestStripRaster; scripts/draw-shots.py with "width": 960).
Letters are smoothed differently by every engine, so what counts is how far a picture is off on average, and whether a place of it (12 x 12
pixels, averaged) is another colour: something missing, moved or filled wrongly."""
import os
import sys

import numpy as np
from PIL import Image

MEAN, PLACE = 5, 26  # of 255

a, b = sys.argv[1], sys.argv[2]
rows = []
for d, _, fs in os.walk(a):
    for f in fs:
        n = os.path.relpath(os.path.join(d, f), a)
        q = os.path.join(b, n)
        if not n.endswith(".png") or not os.path.exists(q):
            continue
        x, y = (np.asarray(Image.open(p).convert("RGB"), dtype=np.float32) for p in (os.path.join(a, n), q))
        e = np.abs(x - y)
        h, w = x.shape[0] // 12 * 12, x.shape[1] // 12 * 12
        g = lambda i: i[:h, :w].reshape(h // 12, 12, w // 12, 12, 3).mean((1, 3))
        p = np.abs(g(x) - g(y)).max(2)
        k = np.unravel_index(p.argmax(), p.shape)
        rows.append((float(p.max()), float(e.mean()), n[:-4], (int(k[1]) * 12, int(k[0]) * 12)))
rows.sort(reverse=True)
bad = [r for r in rows if r[0] > PLACE or r[1] > MEAN]
print("%d pictures: off by %.2f of 255 on average, the worst place %.0f; %d not held" % (len(rows), sum(r[1] for r in rows) / len(rows), rows[0][0], len(bad)))
for r in bad[:25]:
    print("  %-26s place %5.1f at %s, on average %.2f" % (r[2], r[0], r[3], r[1]))
if len(sys.argv) > 3:
    s = Image.new("RGB", (960, 6 * 326))
    for i, r in enumerate(rows[:6]):
        s.paste(Image.open(os.path.join(a, r[2] + ".png")).convert("RGB"), (0, i * 326))
        s.paste(Image.open(os.path.join(b, r[2] + ".png")).convert("RGB"), (0, i * 326 + 162))
    s.save(sys.argv[3])
sys.exit(1 if bad else 0)
