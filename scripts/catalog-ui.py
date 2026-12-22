#!/usr/bin/env python3
"""What an instrument looks like on the Push, carried by the instrument catalog.

   scripts/catalog-ui.py <catalog dir>      (build/catalog, or build/macos/catalog)

A screen file Pung ships for an instrument (overrides/<id>/push_ui.js) and its pictures on the
Instruments page (make screens: build/screens/<id>/, index.json) used to reach a player only with a
Pung release, so an instrument added by a catalog update played with Pung's default pages and had no
picture until the next release (2026-12-02: TinyPro5, Zikzik and the NI Trance Gate). This names
them in each instrument's catalog entry by checksum, under the catalog's signature:

    "interface": {"min_pung": "0.20.0", "files": {"push_ui.js": "<sha256>", "panel.png": "<sha256>", ...},
                  "pictures": {"panel": "panel.png", "pages": [...], "default": ..., "look": "strip"}}

and puts each file at <catalog dir>/ui/<sha256>, which publish-catalog.sh sends beside the packages.
A Pung (src/catalogui.go) fetches the files that differ from what its release shipped, checked by
these checksums: a catalog update brings an instrument's interface with it.

**A Pung before 0.20.0 never sees these.** A screen file may call what a Pung release added (g.grip, 0.20.0), and an older
Pung then draws no screen at all of that instrument. Those Pungs read "ui", which stays what it was on 2026-12-22
(scripts/catalog-ui-before-0.20.json; its files are on the server). MIN below is the oldest Pung today's screen files are
drawn by: raise it with the release that adds a call they use.

A Pung-native instrument's screen file is in its own package (its recipe puts it there), so only
its pictures are named. It refuses to run on pictures older than a screen file (make screens first).
"""
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SHOTS = os.path.join(ROOT, "build", "screens")
MIN = "0.20.0"
BEFORE = os.path.join(ROOT, "scripts", "catalog-ui-before-0.20.json")


def sha(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for b in iter(lambda: f.read(1 << 16), b""):
            h.update(b)
    return h.hexdigest()


def unknown_calls(path, version):
    """the g.* a screen file calls that the Pung of that version does not have (read from its release's tag)"""
    calls = set(re.findall(r"\bg\.([a-zA-Z]+)\s*\(", open(path, encoding="utf-8").read()))
    if version == open(os.path.join(ROOT, "VERSION")).read().strip():
        return []  # (this very Pung: its tests draw every shipped screen)
    if version not in KNOWN:
        git = lambda *a: subprocess.run(["git", "-C", ROOT, *a], capture_output=True, text=True)
        names = git("ls-tree", "--name-only", "v" + version, "src/")
        if names.returncode:
            sys.exit("no tag v%s here: the calls that Pung knows cannot be read (git fetch --tags)" % version)
        KNOWN[version] = "".join(git("show", "v%s:%s" % (version, n)).stdout for n in names.stdout.split() if n.endswith(".go") and not n.endswith("_test.go"))
    return sorted(c for c in calls if '"%s"' % c not in KNOWN[version])


KNOWN = {}


def main():
    if len(sys.argv) != 2:
        sys.exit(__doc__)
    cdir = sys.argv[1]
    cpath = os.path.join(cdir, "catalog.json")
    doc = json.load(open(cpath))
    index_path = os.path.join(SHOTS, "index.json")
    if not os.path.exists(index_path):
        sys.exit("no build/screens/index.json: make screens first")
    shots = json.load(open(index_path))
    shots_at = os.path.getmtime(index_path)
    out = os.path.join(cdir, "ui")
    if os.path.isdir(out):
        shutil.rmtree(out)  # (exactly what this catalog names: nothing left from before)
    os.makedirs(out)
    stale, n_screens, n_pics = [], 0, 0
    before = json.load(open(BEFORE))["ui"]
    for e in doc["modules"]:
        mid = e["id"]
        files, ui = {}, {"min_pung": MIN}
        e.pop("ui", None)
        if mid in before:
            e["ui"] = before[mid]
        own = os.path.join(ROOT, "native", mid, "push_ui.js")
        if os.path.exists(own) and doc.get("platform") != "move-aarch64" and unknown_calls(own, e.get("min_pung") or "0.19.0"):
            sys.exit("%s: its screen file calls %s, which Pung %s does not have: its min_pung (scripts/catalog-policy.json)"
                     % (mid, ", ".join("g." + c for c in unknown_calls(own, e.get("min_pung") or "0.19.0")), e.get("min_pung") or "0.19.0"))
        screen = os.path.join(ROOT, "overrides", mid, "push_ui.js")
        if os.path.exists(screen) and unknown_calls(screen, MIN):
            sys.exit("%s: its screen file calls %s, which Pung %s does not have: raise MIN here" % (mid, ", ".join("g." + c for c in unknown_calls(screen, MIN)), MIN))
        if os.path.exists(screen):
            files["push_ui.js"] = screen
            if os.path.getmtime(screen) > shots_at:
                stale.append(mid)
            n_screens += 1
        pics = shots.get(mid)
        if pics:
            if pics.get("look") != "strip":
                sys.exit("%s: its pictures are not in the look windows have (docs/overrides.md): make screens" % mid)
            names = [pics.get("panel"), pics.get("default")] + [p["file"] for p in pics.get("pages") or []]
            names += [n[:-4] + "-light.png" for n in names if n]
            # (with the original faceplate on a light page: only where the maker drew one)
            names += [o for n in names if n and not n.endswith("-light.png") for o in [n[:-4] + "-original.png"] if os.path.exists(os.path.join(SHOTS, mid, o))]
            for name in sorted({n for n in names if n}):
                p = os.path.join(SHOTS, mid, name)
                if not os.path.exists(p):
                    sys.exit("%s: build/screens/index.json names %s, which is not there: make screens" % (mid, name))
                files[name] = p
            ui["pictures"] = pics
            n_pics += 1
        if not files:
            e.pop("interface", None)
            continue
        ui["files"] = {}
        for name, p in sorted(files.items()):
            s = sha(p)
            ui["files"][name] = s
            shutil.copyfile(p, os.path.join(out, s))
        e["interface"] = ui
    if stale:
        sys.exit("pictures older than these screen files: %s (make screens, then run this again)" % ", ".join(stale))
    json.dump(doc, open(cpath, "w"), indent=1)
    print("ui: %d screen files and the pictures of %d instruments named in %s (%d files in ui/)"
          % (n_screens, n_pics, cpath, len(os.listdir(out))))


if __name__ == "__main__":
    main()
