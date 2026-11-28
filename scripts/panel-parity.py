#!/usr/bin/env python3
"""Holds src/web/panel.js to the pictures Pung's own renderer draws.

    panel-parity.py [<cases dir>] [options]

<cases dir> (default build/panel-parity) is what `go test -run TestPanelParity`
writes with PUNG_PANEL_PARITY set (src/panel_parity_test.go): for every screen
a PNG as Pung draws it for the Push, and a JSON with the screen file, which of
its screens, and the v it was given. This draws each one again with panel.js
in a browser engine (Playwright's WebKit: Safari's, the engine of the plugin's
window) at scale 1 and compares the two, pixel by pixel, both laid on black.

For a screen it reports the share of pixels whose colour differs by more
than --tol (of 255, the largest of the three channels: the two renderers
round an edge's pixels differently, and a hairline off by a level is not a
difference), and the share that differ by more than --hard (a pixel that is
on in one and off in the other). A screen is within tolerance when both
shares are under their limits (--max-soft, --max-hard, in percent).

It also checks, without a picture: that the tables panel.js carries (the
label face, the value face's outlines and advances, the palette, Pung's
colours) are the ones Pung has, that it measures and fits text as Pung does,
and that g.segment put a segment where Pung's renderer was told.

    --only TEXT        only cases whose name contains TEXT (several: a,b)
    --report DIR       where the report goes (default <cases dir>/report):
                       report.json, summary.txt, worst/*.png (Pung's picture,
                       the browser's, and where they differ), scale/*.png
    --worst N          how many of the worst to write pictures of (default 24)
    --scale            also draw a few screens at scale 2 and 1.5 and compare
                       them with the scale 1 picture: the same geometry, and
                       edges as sharp as a redrawn picture's, not an enlarged one's
    --scale-cases TEXT which cases (name contains; several: a,b)
    --tables           write panel.js's tables from <cases dir>/tables.json
                       (after Pung's faces or palette changed), and stop
    --python-check     only say whether the browser engine starts

Needs Playwright (with WebKit) and Pillow, e.g. the scratch virtualenv:
    <venv>/bin/python3 scripts/panel-parity.py build/panel-parity --scale
Exit status 1 when a screen is out of tolerance or a check fails.
"""
import argparse
import base64
import io
import json
import os
import re
import sys
import time

# Screens that cannot come out the same, and why (a name contains the key). They
# are reported, and not counted against the run.
EXPECTED = {
    "fake-hank-hank-mod": "Hank's modulator wave is a feedback loop the screen file runs itself (modWave); with the made-up "
                          "modulation its feedback is past 1.2, where one sine's last bit changes the whole wave, and Go's "
                          "sine and the browser's differ in last bits",
}

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.dirname(HERE)
PANEL_JS = os.path.join(REPO, "src", "web", "panel.js")

HARNESS = r"""
window.__panels = {};
window.__names = null;
window.__load = (session, source, name) => {
  const before = new Set(Object.getOwnPropertyNames(window));
  window.__panels[session] = PungPanel.load(source, { name });
  const leaked = Object.getOwnPropertyNames(window).filter((k) => !before.has(k));
  const p = window.__panels[session];
  return { leaked, compartments: p.compartments.length, widgets: p.widgets.length, theme: !!p.theme };
};
window.__drop = (session) => { delete window.__panels[session]; };
window.__draw = (c, scale) => {
  const p = window.__panels[c.session];
  const cv = document.createElement("canvas");
  cv.width = Math.round(c.w * scale); cv.height = Math.round(c.h * scale);
  const ctx = cv.getContext("2d");
  const opt = { v: c.v, scale, slot: c.slot, t: c.t, live: c.live || null };
  if (c.widget >= 0) opt.widget = c.widget; else { opt.compartment = c.compartment; opt.page = c.page; }
  const size = p.size(opt);
  const out = p.draw(ctx, opt);
  return { png: cv.toDataURL("image/png"), w: size.w, h: size.h, moving: out.moving, ms: out.ms,
    segments: out.hits.segments, knobs: out.hits.knobs.length, pictures: out.hits.pictures.map((x) => x.type), wants: out.wants.map((x) => x.key) };
};
window.__selftest = (fits) => {
  const T = PungPanel._test, bad = [];
  for (const f of fits) {
    const got = { label: T.textWidth(f.s, 0), value: T.textWidth(f.s, 16), small: T.textWidth(f.s, 13) };
    for (const k of ["label", "value", "small"]) if (got[k] !== f[k]) bad.push(`width ${k} of ${JSON.stringify(f.s)}: ${got[k]}, Pung ${f[k]}`);
    for (const k of Object.keys(f)) {
      if (!k.startsWith("fit")) continue;
      const w = +k.slice(3), fv = T.fitValue(f.s, w), mine = [T.fitLabel(f.s, w), fv[0], fv[1]];
      if (JSON.stringify(mine) !== JSON.stringify(f[k])) bad.push(`fit ${JSON.stringify(f.s)} in ${w}: ${JSON.stringify(mine)}, Pung ${JSON.stringify(f[k])}`);
    }
  }
  return bad;
};
// the same screen in a worker of its own, on an OffscreenCanvas (the plugin's window runs a panel so)
window.__worker = (source, c, scale, probe) => new Promise((resolve) => {
  const w = new Worker("/worker.js");
  const done = (x) => { w.terminate(); resolve(x); };
  w.onerror = (e) => done({ error: "worker: " + (e.message || e) });
  w.onmessage = (e) => {
    const m = e.data;
    if (m.png) {
      const b = new Uint8Array(m.png);
      let bin = "";
      for (let i = 0; i < b.length; i += 0x8000) bin += String.fromCharCode.apply(null, b.subarray(i, i + 0x8000));
      m.png = "data:image/png;base64," + btoa(bin);
    }
    done(m);
  };
  w.postMessage({ source, c, scale, probe });
});
// what a screen file can name, and what it can reach around the names
window.__probe = (source) => PungPanel.load(source).theme;
// what a screen file registered, and how it reads values and names encoders, beside Pung's reading (sets.json)
window.__registered = (set, source, raws) => {
  const p = PungPanel.load(source), bad = [];
  const mine = p.compartments;
  const pick = (c) => JSON.stringify({ id: c.id, label: c.label, keys: c.keys, frontPanel: c.frontPanel, screen: c.screen, drawsTabs: c.drawsTabs,
    drawsSegments: c.drawsSegments, pages: c.pages.map((g) => ({ label: g.label, keys: g.keys, screen: g.screen })),
    segments: c.segments.map((g) => ({ id: g.id, label: g.label, rect: g.rect, keys: g.keys, assign: g.assign || [] })),
    extraKeys: c.extraKeys || [], liveKeys: c.liveKeys || [], wheel: c.wheel, wheelPress: c.wheelPress,
    assignPages: (c.assignPages || []).map((g) => ({ label: g.label, keys: g.keys })) });
  if (mine.length !== set.compartments.length) bad.push(`${mine.length} compartments, Pung ${set.compartments.length}`);
  else mine.forEach((c, i) => { if (pick(c) !== pick(set.compartments[i])) bad.push(`compartment ${c.id}: ${pick(c).slice(0, 300)} | Pung ${pick(set.compartments[i]).slice(0, 300)}`); });
  if (JSON.stringify(p.widgets.map((w) => w.keys)) !== JSON.stringify(set.widgets)) bad.push("widgets");
  if (JSON.stringify(p.unused.slice().sort()) !== JSON.stringify(set.unused)) bad.push("unused keys");
  if (!!p.theme !== !!set.theme) bad.push("theme");
  let n = 0;
  const keys = new Set();
  set.compartments.forEach((c) => c.screenKeys.forEach((k) => keys.add(k)));
  set.widgets.forEach((w) => w.forEach((k) => keys.add(k)));
  keys.forEach((k) => {
    if (k === "") return;
    raws.forEach((raw) => {
      const d = p.display(k, raw), want = (set.display || {})[k] ? set.display[k][raw] : undefined;
      const got = d ? [d.value, d.unit] : undefined;
      n++;
      if (JSON.stringify(got) !== JSON.stringify(want)) bad.push(`display(${k}, ${raw}): ${JSON.stringify(got)}, Pung ${JSON.stringify(want)}`);
    });
    const s = p.short(k, "Name"), want = (set.short || {})[k];
    n++;
    if ((s === null ? undefined : s) !== want) bad.push(`short(${k}): ${s}, Pung ${want}`);
  });
  // the keys each screen is given
  set.compartments.forEach((c) => {
    if (!c.screen) return;
    const got = p.keys({ compartment: c.id, page: -1 });
    const want = c.screenKeys.filter((k) => k !== "");
    if (JSON.stringify(got) !== JSON.stringify(want)) bad.push(`the keys of ${c.id}'s screen`);
  });
  return { bad, n };
};
window.__tables = () => {
  const T = PungPanel._test, t = T.tables();
  return { tables: t, palette: T.palette(), colors: T.colors };
};
"""


WORKER = r"""
importScripts("/panel.js");
const post = self.postMessage.bind(self);
self.addEventListener("message", async (e) => {
  const { source, c, scale, probe } = e.data;
  try {
    const left = PungPanel.lockdown(["postMessage", "close", "addEventListener", "onmessage"]);
    const p = PungPanel.load(source);
    if (probe) { post({ seen: PungPanel.load(probe).theme, left }); return; }
    const cv = new OffscreenCanvas(Math.round(c.w * scale), Math.round(c.h * scale));
    const opt = { v: c.v, scale, slot: c.slot, t: c.t, live: c.live || null };
    if (c.widget >= 0) opt.widget = c.widget; else { opt.compartment = c.compartment; opt.page = c.page; }
    const out = p.draw(cv.getContext("2d"), opt);
    const buf = await (await cv.convertToBlob({ type: "image/png" })).arrayBuffer();
    post({ png: buf, moving: out.moving, left }, [buf]);
  } catch (err) {
    post({ error: String(err && err.stack || err) });
  }
});
"""

# a screen file that says what it can see (through push.theme: the one thing a loaded file hands back)
PROBE = r"""
var seen = {};
var names = ["window", "self", "document", "globalThis", "fetch", "XMLHttpRequest", "WebSocket", "localStorage", "importScripts",
  "postMessage", "setTimeout", "console", "PungPanel", "navigator", "Worker", "indexedDB"];
for (var i = 0; i < names.length; i++) seen[names[i]] = eval("typeof " + names[i]);
seen["this at the top"] = Object.getOwnPropertyNames(this).length + " names";
var inner = (function () { return this; })();
seen["a plain function's this"] = inner === undefined ? "undefined" : (typeof inner.fetch === "function" ? "the global object, with fetch" : typeof inner.postMessage === "function" ? "the global object, with postMessage" : "the global object, without fetch or postMessage");
var made;
try { made = (function () {}).constructor("return [typeof fetch, typeof postMessage, typeof XMLHttpRequest, typeof importScripts].join(' ')")(); } catch (e) { made = "refused: " + e; }
seen["made by the Function constructor"] = made;
push.theme(seen);
push.compartment({ id: "p", keys: ["a"], front_panel: true, screen: function (g) { g.fill(0, 0, 1, 1, "fg"); } });
"""


def pack_tables(t):
    """tables.json (Pung's) -> the object panel.js carries."""
    label = []
    for c in range(32, 127):
        rows = t["label"]["glyphs"][str(c)]
        label.append("".join("%03x" % r for r in rows))
    palette = " ".join("%s:%02x%02x%02x" % (n, c[0], c[1], c[2]) for n, c in sorted(t["palette"].items()))
    paths = [t["value"]["paths"][str(c)] for c in range(32, 127)]
    return {"em": t["value"]["em"], "adv16": t["value"]["faces"]["16"]["advance"], "adv13": t["value"]["faces"]["13"]["advance"],
            "label": label, "palette": palette, "paths": paths}


def write_tables(cases):
    t = json.load(open(os.path.join(cases, "tables.json")))
    if t["label"]["soft_pixels"]:
        sys.exit("the label face is no longer a bitmap (%d soft pixels): panel.js draws it as one" % t["label"]["soft_pixels"])
    for size in ("16", "13"):
        if t["value"]["faces"][size]["kern"]:
            sys.exit("the value face kerns at %s: panel.js does not" % size)
    p = pack_tables(t)
    lines = ["  const TABLES = {",
             "    em: %d," % p["em"],
             "    adv16: %s," % json.dumps(p["adv16"], separators=(",", ":")),
             "    adv13: %s," % json.dumps(p["adv13"], separators=(",", ":")),
             "    label: %s," % json.dumps(p["label"], separators=(",", ":")),
             "    palette: %s," % json.dumps(p["palette"]),
             "    paths: ["]
    for d in p["paths"]:
        lines.append("      %s," % json.dumps(d))
    lines += ["    ],", "  };"]
    src = open(PANEL_JS).read()
    m = re.search(r"(  // <tables>[^\n]*\n)(.*?)(  // </tables>)", src, re.S)
    if not m:
        sys.exit("panel.js has no <tables> block")
    out = src[:m.start(2)] + "\n".join(lines) + "\n" + src[m.start(3):]
    if out != src:
        open(PANEL_JS, "w").write(out)
        print("panel.js: tables written")
    else:
        print("panel.js: tables unchanged")


def flat(img):
    """a picture on black, as the display shows it."""
    from PIL import Image
    img = img.convert("RGBA")
    bg = Image.new("RGBA", img.size, (0, 0, 0, 255))
    bg.alpha_composite(img)
    return bg.convert("RGB")


def maxdiff(a, b):
    """per pixel, the largest of the three channels' differences (an L image)."""
    from PIL import ImageChops
    d = ImageChops.difference(a, b)
    r, g, bl = d.split()
    return ImageChops.lighter(ImageChops.lighter(r, g), bl)


def shares(d, tol, hard):
    h = d.histogram()
    n = float(sum(h)) or 1.0
    return {"soft": 100.0 * sum(h[tol + 1:]) / n, "hard": 100.0 * sum(h[hard + 1:]) / n,
            "mean": sum(i * c for i, c in enumerate(h)) / n, "max": max((i for i, c in enumerate(h) if c), default=0)}


def inked(a, b):
    """how much of the picture either renderer drew at all (percent of its pixels)."""
    from PIL import ImageChops
    m = ImageChops.lighter(a.convert("L"), b.convert("L"))
    h = m.histogram()
    return 100.0 * sum(h[9:]) / (float(sum(h)) or 1.0)


def sheet(path, rows, labels):
    """the pictures one under another, each with a line saying what it is."""
    from PIL import Image, ImageDraw
    w = max(r.width for r in rows)
    hgt = sum(r.height + 14 for r in rows)
    out = Image.new("RGB", (w, hgt), (40, 0, 40))
    y = 0
    dr = ImageDraw.Draw(out)
    for r, l in zip(rows, labels):
        dr.text((2, y + 1), l, fill=(255, 255, 255))
        out.paste(r, (0, y + 14))
        y += r.height + 14
    out.save(path)


def gradient_energy(img):
    """how sharp a picture's edges are: the mean squared step between neighbours."""
    from PIL import ImageChops
    g = img.convert("L")
    w, h = g.size
    dx = ImageChops.difference(g.crop((1, 0, w, h)), g.crop((0, 0, w - 1, h)))
    dy = ImageChops.difference(g.crop((0, 1, w, h)), g.crop((0, 0, w, h - 1)))
    e = 0.0
    for d in (dx, dy):
        hist = d.histogram()
        e += sum(i * i * c for i, c in enumerate(hist)) / float(sum(hist) or 1)
    return e


def main():
    ap = argparse.ArgumentParser(add_help=False)
    ap.add_argument("cases", nargs="?", default=os.path.join(REPO, "build", "panel-parity"))
    ap.add_argument("--only", default="")
    ap.add_argument("--report", default="")
    ap.add_argument("--tol", type=int, default=32)
    ap.add_argument("--hard", type=int, default=96)
    ap.add_argument("--max-soft", type=float, default=0.5)
    ap.add_argument("--max-hard", type=float, default=0.1)
    ap.add_argument("--worst", type=int, default=24)
    ap.add_argument("--scale", action="store_true")
    ap.add_argument("--scale-cases", default="")
    ap.add_argument("--tables", action="store_true")
    ap.add_argument("--python-check", action="store_true")
    ap.add_argument("-h", "--help", action="store_true")
    a = ap.parse_args()
    if a.help:
        print(__doc__)
        return 0
    cases = os.path.abspath(a.cases)
    if a.tables:
        write_tables(cases)
        return 0
    from PIL import Image
    from playwright.sync_api import sync_playwright

    report = os.path.abspath(a.report or os.path.join(cases, "report"))
    os.makedirs(os.path.join(report, "worst"), exist_ok=True)
    for f in os.listdir(os.path.join(report, "worst")):
        os.remove(os.path.join(report, "worst", f))
    names = json.load(open(os.path.join(cases, "index.json")))
    only = [s for s in a.only.split(",") if s]
    chosen = set(n for n in names if not only or any(s in n for s in only))
    if only:
        # a screen file keeps pictures from one draw to the next (g.layer): the cases before a
        # chosen one in its session are drawn too, and not compared
        last = {}
        for n in names:
            if n in chosen:
                last[json.load(open(os.path.join(cases, n + ".json"), encoding="utf-8"))["session"]] = n
        keep, pending = [], {}
        for n in names:
            sess = json.load(open(os.path.join(cases, n + ".json"), encoding="utf-8"))["session"]
            if sess in last and not pending.get(sess):
                keep.append(n)
                pending[sess] = n == last[sess]
        names = keep
    tables = json.load(open(os.path.join(cases, "tables.json")))
    problems = []  # checks that are not a picture's
    notes = []
    results = []
    sources = {}

    def source_of(c):
        if c["source"] not in sources:
            for base in (cases, REPO):
                p = os.path.join(base, c["source"])
                if os.path.exists(p):
                    sources[c["source"]] = open(p, encoding="utf-8").read()
                    break
            else:
                raise FileNotFoundError(c["source"])
        return sources[c["source"]]

    with sync_playwright() as pw:
        browser = pw.webkit.launch()
        if a.python_check:
            print("WebKit", browser.version)
            browser.close()
            return 0
        page = browser.new_page(viewport={"width": 1000, "height": 400}, device_scale_factor=1)
        # an origin of its own (a worker needs one), answered here: nothing goes to a network
        files = {"/index.html": ("text/html", "<!doctype html><meta charset=utf-8><title>panel parity</title><script src=/panel.js></script><script src=/harness.js></script>"),
                 "/panel.js": ("text/javascript", open(PANEL_JS, encoding="utf-8").read()),
                 "/harness.js": ("text/javascript", HARNESS), "/worker.js": ("text/javascript", WORKER)}

        def answer(route):
            path = "/" + route.request.url.split("/", 3)[3].split("?")[0]
            if path in files:
                route.fulfill(status=200, content_type=files[path][0] + "; charset=utf-8", body=files[path][1])
            else:
                route.fulfill(status=404, body="")
        page.route("http://panel.test/**", answer)
        page.goto("http://panel.test/index.html")
        engine = "WebKit " + browser.version

        # the tables panel.js carries are Pung's; it measures and fits as Pung does
        mine = page.evaluate("__tables()")
        if mine["tables"] != pack_tables(tables):
            problems.append("panel.js's tables are not Pung's (run with --tables)")
        for n, c in tables["colors"].items():
            if mine["colors"].get(n) != c:
                problems.append("colour %s: panel.js %s, Pung %s" % (n, mine["colors"].get(n), c))
        for n, c in tables["palette"].items():
            if mine["palette"].get(n) != c:
                problems.append("palette %s: panel.js %s, Pung %s" % (n, mine["palette"].get(n), c))
        problems += page.evaluate("fits => __selftest(fits)", tables["fits"])

        # every screen file loads, and registers what Pung read from it
        sets_file = os.path.join(cases, "sets.json")
        if os.path.exists(sets_file) and not only:
            sets = json.load(open(sets_file, encoding="utf-8"))
            asked = 0
            for st in sets:
                try:
                    got = page.evaluate("([st, src, raws]) => __registered(st, src, raws)", [st, source_of(st), st["raws"]])
                except Exception as e:
                    problems.append("%s does not load in the browser: %s" % (st["source"], str(e).split("\n")[0][:300]))
                    continue
                asked += got["n"]
                problems += ["%s: %s" % (st["module"], b) for b in got["bad"][:6]]
                if len(got["bad"]) > 6:
                    problems.append("%s: ... and %d more" % (st["module"], len(got["bad"]) - 6))
            notes.append("%d screen files loaded and held to what Pung registered from each (compartments, pages, segments, widgets, theme, unused keys); push.display and push.short asked %d times" % (len(sets), asked))

        loaded = set()
        leaks = {}
        t0 = time.time()
        for i, name in enumerate(names):
            c = json.load(open(os.path.join(cases, name + ".json"), encoding="utf-8"))
            res = {"name": name, "session": c["session"], "module": c["module"], "kind": c["kind"]}
            results.append(res)
            try:
                if c["session"] not in loaded:
                    for s in list(loaded):  # one screen file at a time, as each has its own interpreter in Pung
                        page.evaluate("s => __drop(s)", s)
                    loaded.clear()
                    info = page.evaluate("([s, src, n]) => __load(s, src, n)", [c["session"], source_of(c), c["source"]])
                    loaded.add(c["session"])
                    if info["leaked"]:
                        leaks[c["session"]] = info["leaked"]
                out = page.evaluate("([c, s]) => __draw(c, s)", [c, 1])
            except Exception as e:  # the screen threw in the browser: Pung drew it
                res["error"] = str(e).split("\n")[0][:300]
                continue
            if name not in chosen:  # drawn for what it leaves behind only
                results.pop()
                continue
            js = flat(Image.open(io.BytesIO(base64.b64decode(out["png"].split(",", 1)[1]))))
            go = flat(Image.open(os.path.join(cases, c["png"])))
            res["ms"] = out["ms"]
            res["hits"] = {"segments": len(out["segments"]), "knobs": out["knobs"], "pictures": out["pictures"], "wants": out["wants"]}
            if c.get("live"):  # the live pictures it asks for are the ones Pung's renderer registered
                mine = sorted(w for w in out["wants"] if not w.startswith("filter/"))
                pungs = sorted(list(c["live"].get("envs", {})) + list(c["live"].get("lfos", {})))
                if mine != pungs:
                    problems.append("%s: it asks for the live pictures %s, Pung registered %s" % (name, mine, pungs))
            if js.size != go.size:
                res["error"] = "size %s, Pung %s" % (js.size, go.size)
                continue
            d = maxdiff(go, js)
            res.update(shares(d, a.tol, a.hard))
            res["inked"] = inked(go, js)
            res["ok"] = res["soft"] <= a.max_soft and res["hard"] <= a.max_hard
            res["_img"] = (go, js, d)
            # g.segment: the segment where Pung's renderer was told
            for sid, rect in (c.get("segments") or {}).items():
                got = [s for s in out["segments"] if s["id"] == sid and s["moved"]]
                if not got or got[0]["rect"] != rect:
                    problems.append("%s: segment %s at %s, Pung %s" % (name, sid, got[0]["rect"] if got else None, rect))
            if "_img" in res and len([r for r in results if "_img" in r]) > 4 * a.worst + 8:
                # keep the pictures of the worst only
                keep = sorted((r for r in results if "_img" in r), key=lambda r: -(r["hard"] * 4 + r["soft"]))[:a.worst]
                for r in results:
                    if "_img" in r and r not in keep:
                        del r["_img"]
            if (i + 1) % 500 == 0:
                print("  %d of %d (%.0f s)" % (i + 1, len(names), time.time() - t0), file=sys.stderr, flush=True)

        # ---- in a worker: the same pixels; and what a screen file can reach -------------
        if not only or a.scale:
            all_names = json.load(open(os.path.join(cases, "index.json")))
            picks = []
            for wname in ("kit-paritykit-prims-p4-false", "kit-paritykit-pics-p0-false", "kit-paritykit-layers-p1-false", "real-braids-00-panel"):
                picks += [n for n in all_names if wname in n][:1]
            same = 0
            for name in picks:
                c = json.load(open(os.path.join(cases, name + ".json"), encoding="utf-8"))
                for s_ in list(loaded):
                    page.evaluate("s => __drop(s)", s_)
                loaded.clear()
                page.evaluate("([s, src, n]) => __load(s, src, n)", [c["session"], source_of(c), c["source"]])
                here = page.evaluate("([c, s]) => __draw(c, s)", [c, 2])
                page.evaluate("s => __drop(s)", c["session"])
                there = page.evaluate("([src, c, s]) => __worker(src, c, s, null)", [source_of(c), c, 2])
                if there.get("error"):
                    problems.append("%s in a worker: %s" % (name, there["error"].split("\n")[0]))
                    continue
                d = maxdiff(flat(Image.open(io.BytesIO(base64.b64decode(here["png"].split(",", 1)[1])))),
                            flat(Image.open(io.BytesIO(base64.b64decode(there["png"].split(",", 1)[1])))))
                if shares(d, 0, 0)["max"] == 0:
                    same += 1
                else:
                    problems.append("%s in a worker at scale 2: %.3f %% of pixels are not the page's" % (name, shares(d, 0, 0)["soft"]))
            notes.append("in a worker of its own, on an OffscreenCanvas, at scale 2: %d of %d screens the page's pixel for pixel" % (same, len(picks)))
            seen = page.evaluate("src => __probe(src)", PROBE)
            notes.append("what a screen file sees on a page: " + "; ".join("%s: %s" % kv for kv in sorted(seen.items())))
            there = page.evaluate("([src, p]) => __worker(src, null, 1, p)", [PROBE, PROBE])
            if there.get("error"):
                problems.append("the probe in a worker: " + there["error"].split("\n")[0])
            else:
                notes.append("... and in a worker after lockdown: " + "; ".join("%s: %s" % kv for kv in sorted(there["seen"].items())))
                if there["left"]:
                    notes.append("lockdown could not take away: " + ", ".join(there["left"]))
            for k in ("window", "self", "document", "globalThis", "fetch", "XMLHttpRequest", "WebSocket", "localStorage", "importScripts", "postMessage", "PungPanel", "navigator", "Worker", "indexedDB"):
                if seen.get(k) != "undefined":
                    problems.append("a screen file can name %s on a page (%s)" % (k, seen.get(k)))

        # ---- scale: the same picture, larger, and sharp ---------------------------------
        scale_rows = []
        if a.scale:
            os.makedirs(os.path.join(report, "scale"), exist_ok=True)
            want = [s for s in a.scale_cases.split(",") if s] or ["kit-paritykit-prims-p0-false", "kit-paritykit-prims-p4-false",
                                                                 "kit-paritykit-pics-p0-false", "real-braids-00-panel",
                                                                 "real-dexed-00-panel", "real-vivace-00-panel", "real-hera-00-panel"]
            all_names = json.load(open(os.path.join(cases, "index.json")))
            picked = []
            for wname in want:
                hit = [n for n in all_names if wname in n]
                if hit:
                    picked.append(hit[0])
            for name in picked:
                c = json.load(open(os.path.join(cases, name + ".json"), encoding="utf-8"))
                for s in list(loaded):
                    page.evaluate("s => __drop(s)", s)
                loaded.clear()
                page.evaluate("([s, src, n]) => __load(s, src, n)", [c["session"], source_of(c), c["source"]])
                loaded.add(c["session"])
                pics = {}
                for sc in (1, 2, 1.5, 3):
                    out = page.evaluate("([c, s]) => __draw(c, s)", [c, sc])
                    pics[sc] = flat(Image.open(io.BytesIO(base64.b64decode(out["png"].split(",", 1)[1]))))
                one = pics[1]
                row = {"name": name}
                for sc in (2, 1.5, 3):
                    big = pics[sc]
                    row["size%s" % sc] = list(big.size)
                    # the same geometry: brought back to the grid, it is the scale 1 picture
                    down = big.resize(one.size, Image.BOX)
                    row["back%s" % sc] = shares(maxdiff(one, down), a.tol, a.hard)
                    # sharp: its edges step as an enlarged picture's cannot
                    soft = one.resize(big.size, Image.BILINEAR)
                    near = one.resize(big.size, Image.NEAREST)
                    row["sharp%s" % sc] = {"drawn": gradient_energy(big), "enlarged_smooth": gradient_energy(soft), "enlarged_blocks": gradient_energy(near)}
                scale_rows.append(row)
                crop = (0, 0, min(480, one.width), min(160, one.height))
                parts = [pics[2].crop((0, 0, crop[2] * 2, crop[3] * 2)), one.resize((one.width * 2, one.height * 2), Image.BILINEAR).crop((0, 0, crop[2] * 2, crop[3] * 2)),
                         pics[3].crop((0, 0, min(960, pics[3].width), min(240, pics[3].height)))]
                sheet(os.path.join(report, "scale", name + ".png"), parts,
                      ["drawn at scale 2 (left half)", "the scale 1 picture enlarged twice, smoothed", "drawn at scale 3 (a corner)"])
        browser.close()

    # ---- the report -------------------------------------------------------------------
    drawn = [r for r in results if "soft" in r]
    errors = [r for r in results if "error" in r]
    known = [r for r in drawn if not r["ok"] and any(k in r["name"] for k in EXPECTED)]
    bad = [r for r in drawn if not r["ok"] and r not in known]
    worst = sorted(drawn, key=lambda r: -(r["hard"] * 4 + r["soft"]))
    for r in worst[:a.worst]:
        if "_img" not in r:
            continue
        go, js, d = r["_img"]
        amp = d.point(lambda x: min(255, x * 4)).convert("RGB")
        sheet(os.path.join(report, "worst", r["name"] + ".png"), [go, js, amp],
              ["Pung's renderer", "panel.js in %s" % engine, "difference, four times (%.2f %% over %d, %.2f %% over %d)" % (r["soft"], a.tol, r["hard"], a.hard)])
    for r in results:
        r.pop("_img", None)
    lines = []
    say = lines.append
    say("%d screens compared in %s (tolerance %d of 255; a pixel on in one and off in the other: over %d)" % (len(drawn), engine, a.tol, a.hard))
    say("within tolerance (at most %.2f %% of pixels over %d and %.2f %% over %d): %d of %d" % (
        a.max_soft, a.tol, a.max_hard, a.hard, len(drawn) - len(bad) - len(known), len(drawn)))
    for r in known:
        why = [v for k, v in EXPECTED.items() if k in r["name"]][0]
        say("out, as expected: %s (%.3f %% over %d, %.3f %% over %d): %s" % (r["name"], r["soft"], a.tol, r["hard"], a.hard, why))
    for kind in ("kit", "fake", "real"):
        rs = [r for r in drawn if r["session"].startswith(kind)]
        if rs:
            ident = len([r for r in rs if r["max"] == 0])
            say("  %-4s %4d screens, %4d within tolerance, %4d the same pixel for pixel; share over %d: mean %.3f %%, worst %.3f %%; over %d: mean %.4f %%, worst %.3f %%" % (
                kind, len(rs), len([r for r in rs if r["ok"]]), ident, a.tol, sum(r["soft"] for r in rs) / len(rs), max(r["soft"] for r in rs),
                a.hard, sum(r["hard"] for r in rs) / len(rs), max(r["hard"] for r in rs)))
    if drawn:
        ms = sorted(r["ms"] for r in drawn)
        say("a draw in the browser: median %.1f ms, 95 %% under %.1f ms, slowest %.1f ms" % (ms[len(ms) // 2], ms[int(len(ms) * 0.95)], ms[-1]))
    if errors:
        say("%d screens failed in the browser:" % len(errors))
        for r in errors[:40]:
            say("  %s: %s" % (r["name"], r["error"]))
    say("the worst:")
    for r in worst[:a.worst]:
        say("  %-58s %6.3f %% over %d, %6.3f %% over %d, largest %3d, drawn on %5.1f %% %s" % (r["name"], r["soft"], a.tol, r["hard"], a.hard, r["max"], r["inked"], "" if r["ok"] else " OUT"))
    if leaks:
        say("screen files that left names on the page's global object (no var: each needs a realm of its own):")
        for s, ks in sorted(leaks.items()):
            say("  %s: %s" % (s, ", ".join(ks[:12]) + (" ..." if len(ks) > 12 else "")))
    if problems:
        say("%d checks failed:" % len(problems))
        for p in problems[:60]:
            say("  " + p)
    else:
        say("tables, text widths and fitting, colours, segments: as Pung's")
    if drawn:
        pics = {}
        for r in drawn:
            for t in r["hits"]["pictures"]:
                pics[t] = pics.get(t, 0) + 1
        say("the hit map, over all screens: %d segments, %d knobs of g.knobs, pictures: %s" % (
            sum(r["hits"]["segments"] for r in drawn), sum(r["hits"]["knobs"] for r in drawn), ", ".join("%d %s" % (n, t) for t, n in sorted(pics.items())) or "none"))
    for n_ in notes:
        say(n_)
    for row in scale_rows:
        say("scale, %s:" % row["name"])
        for sc in (2, 1.5, 3):
            b, s = row["back%s" % sc], row["sharp%s" % sc]
            say("  x%-3s %4d x %-4d brought back to the grid: %.3f %% of pixels over %d from the scale 1 picture (%.3f %% over %d); edge energy drawn %.0f, enlarged smooth %.0f, enlarged in blocks %.0f" % (
                sc, row["size%s" % sc][0], row["size%s" % sc][1], b["soft"], a.tol, b["hard"], a.hard, s["drawn"], s["enlarged_smooth"], s["enlarged_blocks"]))
    text = "\n".join(lines)
    print(text)
    open(os.path.join(report, "summary.txt"), "w").write(text + "\n")
    json.dump({"engine": engine, "tol": a.tol, "hard": a.hard, "results": results, "problems": problems, "leaks": leaks, "scale": scale_rows},
              open(os.path.join(report, "report.json"), "w"), indent=1)
    return 1 if bad or errors or problems else 0


if __name__ == "__main__":
    sys.exit(main())
