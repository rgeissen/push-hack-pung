"""nativesync.py: Pung's own instruments, their source brought up to date before a computer's pack build compiles them.

The Push's build (build-push-modules.sh) and the Move's (move/build-vivace.sh) sync native/<id>/ into
build/modsrc/<modsrc>/ before they build; the Mac's and the PC's pack builds (macos/build-pack.py,
windows/build-pack.py) compiled build/modsrc as they found it, so after an edit in native/ they built the source
before it, silently (found 2026-12-09: a Vivace for the Mac and one for the PC built without the commit they were
meant to test). mirror() does what scripts/sync-native.sh does for the module itself (rsync -a --delete, libs/
left alone, and the repository's LICENSE beside it as LICENSE.pung): every file of native/<id> in place, every other
file of the module's own taken away.
"""
import json
import os
import shutil
import sys


def native_modules(root):
    """id -> modsrc folder name, for Pung's own instruments (native/catalog.json)"""
    sys.path.insert(0, os.path.dirname(os.path.abspath(__file__))); import nativelist  # (and a private checkout's list)
    return {m["id"]: m["modsrc"] for m in nativelist.modules(root) if m.get("native") and m.get("modsrc")}


KEEP = {"LICENSE.pung"}  # (sync-native.sh's: the repository's licence, beside the module's own)
# (sync-native.sh's too: Pung's typefaces beside a module's own page, remote/web_ui.html)
FONTS = os.path.join("remote", "assets", "fonts")
FONT_FILES = ("archivo-400-900-latin.woff2", "ibm-plex-mono-400-latin.woff2", "ibm-plex-mono-600-latin.woff2", "OFL.txt", "NOTICE.txt")


def mirror(src, dst):
    """dst made the same as src (libs/ and LICENSE.pung at the top left alone); how many files changed"""
    changed = 0
    want = set()
    for d, dirs, files in os.walk(src):
        rel = os.path.relpath(d, src)
        if rel == ".":
            dirs[:] = [x for x in dirs if x != "libs"]
        for name in files:
            r = os.path.normpath(os.path.join(rel, name))
            want.add(r)
            s, t = os.path.join(src, r), os.path.join(dst, r)
            with open(s, "rb") as f:
                body = f.read()
            if os.path.exists(t):
                with open(t, "rb") as f:
                    if f.read() == body:
                        continue
            os.makedirs(os.path.dirname(t), exist_ok=True)
            shutil.copy2(s, t)
            changed += 1
    for d, dirs, files in os.walk(dst, topdown=True):
        rel = os.path.relpath(d, dst)
        if rel == ".":
            dirs[:] = [x for x in dirs if x != "libs"]
        for name in files:
            r = os.path.normpath(os.path.join(rel, name))
            if r not in want and r not in KEEP and not r.startswith(FONTS + os.sep):
                os.remove(os.path.join(dst, r))
                changed += 1
    return changed


def sync(root, ids):
    """the native modules among ids, their source in build/modsrc as native/ has it now"""
    native = native_modules(root)
    for mid in ids:
        if mid not in native:
            continue
        dst = os.path.join(root, "build", "modsrc", native[mid])
        if not os.path.isdir(dst):
            raise SystemExit("%s: no build/modsrc/%s yet (its engine and libraries come from scripts/sync-native.sh %s once)"
                             % (mid, native[mid], mid))
        n = mirror(os.path.join(root, "native", mid), dst)
        lic = os.path.join(root, "LICENSE")
        if os.path.exists(lic):
            shutil.copy2(lic, os.path.join(dst, "LICENSE.pung"))
        if os.path.isdir(os.path.join(root, "native", mid, "remote", "assets")):
            os.makedirs(os.path.join(dst, FONTS), exist_ok=True)
            for f in FONT_FILES:
                shutil.copy2(os.path.join(root, "src", "web", "fonts", f), os.path.join(dst, FONTS, f))
        if n:
            print("native: %s brought up to date from native/%s (%d files)" % (mid, mid, n), flush=True)
