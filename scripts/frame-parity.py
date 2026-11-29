#!/usr/bin/env python3
"""scripts/frame-parity.py <cases dir> [--only=id,...] [--scale] [--worst N]

The window's half of the test of a device's window. src/frame_parity_test.go
(PUNG_FRAME_PARITY=<cases dir>) has drawn every module's pages with Pung's own
view and written, for each frame, the pixels the Push would show and the steps
a window is sent (src/oprec.go). This replays the steps with web/panel.js in a
browser engine (Playwright's WebKit) at the Push's own size and compares.

A pixel differs when its largest channel difference is over 32 of 255; one
that is on in one picture and off in the other is over 96. A frame holds at no
more than 0.5 % of pixels over 32 and 0.15 % over 96. Edges are smoothed by a
canvas where Pung gives a pixel its distance from the edge, and a module's
screen on a light page shows it most: Pung mixes a soft edge there with black
(a dark rim, one pixel further out than a canvas reaches: about 0.1 % of a
frame's pixels on the busiest such pages). Exit 1 where a frame does not hold. With --scale a few frames are also drawn at 2 and 3 times
the size and brought back to the grid: the geometry must be the same.

Run with the Python that has playwright and Pillow.
"""
import io, json, os, sys, base64
from PIL import Image, ImageChops
from playwright.sync_api import sync_playwright

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
PAGE = """<!doctype html><meta charset=utf-8><canvas id=c width=960 height=160></canvas><script>%s</script><script>
let R = null;
window.setup = (faces) => { R = PungPanel.replayer(faces); return true; };
window.frame = (msg, scale) => {
  const c = document.getElementById('c'); c.width = Math.round(960 * scale); c.height = Math.round(160 * scale);
  const ctx = c.getContext('2d'); ctx.fillStyle = '#000'; ctx.fillRect(0, 0, c.width, c.height);
  const t0 = performance.now();
  // (the frame is laid on black, as the Push's display shows it: Pung's own picture leaves its ground clear)
  const o = new OffscreenCanvas(c.width, c.height); R.frame(o.getContext('2d'), msg, scale);
  ctx.drawImage(o, 0, 0);
  return [c.toDataURL('image/png'), performance.now() - t0, R.known()];
};
</script>"""


def over(a, b):
    d = ImageChops.difference(a, b)
    r, g, bl = d.split()
    m = ImageChops.lighter(ImageChops.lighter(r, g), bl)
    h = m.histogram()
    n = a.size[0] * a.size[1]
    return 100.0 * sum(h[33:]) / n, 100.0 * sum(h[97:]) / n, max(i for i, v in enumerate(h) if v)


def main():
    args = [a for a in sys.argv[1:] if not a.startswith("--")]
    opts = dict((a[2:].split("=", 1) + ["1"])[:2] for a in sys.argv[1:] if a.startswith("--"))
    cases = args[0]
    only = set(filter(None, opts.get("only", "").split(",")))
    names = json.load(open(os.path.join(cases, "cases.json")))
    faces = json.load(open(os.path.join(cases, "faces.json")))
    src = open(os.path.join(ROOT, "src", "web", "panel.js")).read()
    out = os.path.join(cases, "report")
    os.makedirs(os.path.join(out, "worst"), exist_ok=True)
    rows, ms = [], []
    with sync_playwright() as p:
        b = p.webkit.launch()
        pg = b.new_page()
        errs = []
        pg.on("pageerror", lambda e: errs.append(str(e)))
        pg.set_content(PAGE % src)
        pg.evaluate("f => setup(f)", faces)
        module = None
        for name in names:
            mod = name.split("-")[1]
            msg = json.load(open(os.path.join(cases, name + ".json")))
            # (every frame is replayed, in order: a window gets them all, and a group is handed over once)
            url, took, known = pg.evaluate("([m, s]) => frame(m, s)", [msg, 1])
            if only and mod not in only:
                continue
            got = Image.open(io.BytesIO(base64.b64decode(url.split(",", 1)[1]))).convert("RGB")
            want = Image.open(os.path.join(cases, name + ".png")).convert("RGB")
            s32, s96, big = over(got, want)
            rows.append((s32, s96, big, name, known))
            ms.append(took)
            if s32 > 0.5 or s96 > 0.15:
                sheet = Image.new("RGB", (960, 160 * 3 + 8), (60, 0, 60))
                sheet.paste(want, (0, 0)); sheet.paste(got, (0, 164)); sheet.paste(ImageChops.difference(got, want).point(lambda v: min(255, v * 4)), (0, 328))
                sheet.save(os.path.join(out, "worst", name + ".png"))
            if opts.get("scale") and len([r for r in rows]) % 400 == 1:
                for sc in (2, 3):
                    u2, _, _ = pg.evaluate("([m, s]) => frame(m, s)", [msg, sc])
                    big_img = Image.open(io.BytesIO(base64.b64decode(u2.split(",", 1)[1]))).convert("RGB")
                    back = big_img.resize((960, 160), Image.BOX)
                    a32, a96, _ = over(back, got)
                    print("scale x%d %-46s back on the grid: %.3f %% over 32, %.3f %% over 96" % (sc, name[:46], a32, a96))
                    big_img.save(os.path.join(out, "scale-%d-%s.png" % (sc, name)))
        b.close()
    bad = [r for r in rows if r[0] > 0.5 or r[1] > 0.15]
    rows.sort(reverse=True)
    lines = ["%d frames replayed in WebKit; %d hold (at most 0.5 %% of pixels over 32 of 255 and 0.15 %% over 96), %d do not" % (len(rows), len(rows) - len(bad), len(bad)),
             "share over 32: mean %.4f %%, worst %.3f %%; over 96: mean %.4f %%, worst %.3f %%" % (
                 sum(r[0] for r in rows) / max(1, len(rows)), rows[0][0] if rows else 0, sum(r[1] for r in rows) / max(1, len(rows)), max([r[1] for r in rows] or [0])),
             "a replay: median %.1f ms, slowest %.1f ms; groups held at the end: %d" % (sorted(ms)[len(ms) // 2] if ms else 0, max(ms or [0]), rows[0][4] if rows else 0),
             "page errors: %s" % (errs[:3] if errs else "none"), "the worst:"]
    lines += ["  %-58s %.3f %% over 32, %.3f %% over 96, largest %d%s" % (r[3][:58], r[0], r[1], r[2], "  OUT" if (r[0] > 0.5 or r[1] > 0.15) else "") for r in rows[:int(opts.get("worst", 14))]]
    open(os.path.join(out, "summary.txt"), "w").write("\n".join(lines) + "\n")
    print("\n".join(lines))
    sys.exit(1 if bad or errs else 0)


if __name__ == "__main__":
    main()
