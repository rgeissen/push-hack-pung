#!/usr/bin/env python3
"""scripts/instruments.py link | unlink | status

Instruments whose source is not in this repository are a checkout of their own at instruments/ (ignored here, as site/
is). That checkout holds its files under the paths they have in core (native/<id>, scripts/recipes/<id>.sh, ...) and
names them in instruments/links.json. `link` puts a link at each of those paths, so every build script, test and app
finds them where it looks, and tells this clone's git to leave the links alone (.git/info/exclude, never .gitignore:
the names stay out of this repository). `unlink` takes them away. Lists that core also reads from the checkout, where
it is present, need no link: native/catalog.json (scripts/nativelist.py) and scripts/screens/probes.json, kinds.json
(the screen tests). Nothing in core needs the checkout: without it, core builds, tests and releases as it is."""
import json, os, subprocess, sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
INST = os.path.join(ROOT, "instruments")


def links():
    try:
        with open(os.path.join(INST, "links.json")) as f:
            return json.load(f)["links"]
    except OSError:
        return []


def exclude_file():
    p = subprocess.run(["git", "rev-parse", "--git-path", "info/exclude"], cwd=ROOT, capture_output=True, text=True).stdout.strip()
    return p if os.path.isabs(p) else os.path.join(ROOT, p)


def main():
    what = sys.argv[1] if len(sys.argv) > 1 else "status"
    if what not in ("link", "unlink", "status"):
        sys.exit(__doc__)
    if not os.path.isdir(INST):
        print("no instruments/ here: core alone"); return
    bad = 0
    ex = exclude_file(); have = open(ex).read().split("\n") if os.path.exists(ex) else []
    for rel in links():
        at, to = os.path.join(ROOT, rel), os.path.join(INST, rel)
        if not os.path.exists(to):
            print("MISSING in instruments/: " + rel); bad += 1; continue
        is_link = os.path.islink(at)
        if what == "status":
            ok = is_link and os.path.realpath(at) == os.path.realpath(to)
            print(("linked   " if ok else "NOT      ") + rel); bad += not ok
        elif what == "link":
            if os.path.lexists(at) and not is_link:
                print("in the way (not a link, left alone): " + rel); bad += 1; continue
            if is_link: os.remove(at)
            os.makedirs(os.path.dirname(at), exist_ok=True)
            os.symlink(os.path.relpath(to, os.path.dirname(at)), at)
            if "/" + rel not in have: have.append("/" + rel)
            print("linked   " + rel)
        else:
            if is_link: os.remove(at); print("unlinked " + rel)
    if what == "link":
        os.makedirs(os.path.dirname(ex), exist_ok=True); open(ex, "w").write("\n".join(l for l in have if l) + "\n")
    sys.exit(1 if bad else 0)


if __name__ == "__main__":
    main()
