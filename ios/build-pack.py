#!/usr/bin/env python3
"""ios/build-pack.py [sim|device] [-j N] [--all-licences] [id ...]

The instruments of Pung's catalog for an iPad (docs/PUNG-IOS.md), built as macos/build-pack.py builds them for a Mac:
the same recipes, the same stand-ins for GNU's tools, the same macos/compat; only the compiler aims at the iOS SDK
(the simulator's or the iPad's). That builder is loaded and given other folders and another compiler stand-in, so a
fix to how a recipe is run is made once, for both.

Only instruments whose licence lets them into the App Store are built (MIT, BSD, Apache, ISC, zlib...: the GPL's
need their maker's written yes first, a non-commercial one is left out); --all-licences builds every one (to see what
builds at all).

For the simulator each built module is then checked there: its library opened in an iPad simulator's process, and an
instrument that makes sound played through core's render check (build/ios/sim/render-check, ios/build-proof.sh).

  out:     build/ios/<sim|device>/pack/modules/<type>/<id>/
  result:  build/ios/<sim|device>/pack/summary.json, a table on the terminal
"""
import concurrent.futures, importlib.util, json, os, re, subprocess, sys

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
spec = importlib.util.spec_from_file_location("macpack", os.path.join(ROOT, "macos/build-pack.py"))
mp = importlib.util.module_from_spec(spec)
spec.loader.exec_module(mp)

PERMISSIVE = ("MIT", "BSD", "Apache", "ISC", "Zlib", "zlib", "Unlicense", "CC0", "0BSD", "BSL", "MPL")
MIN_IOS = "17.4"

# Apple's clang for iOS, without what only GNU's tools know, and without the Mac's own target flags (CMake adds
# -isysroot and -mmacosx-version-min for the Mac it runs on); this target's flags last
CC_SHIM = r'''#!/bin/bash
# stand-in for %(name)s: Apple's clang for iOS, without what only GNU's compiler and linker know
args=(); shared=0; skip=0
for a in "$@"; do
  if [ $skip = 1 ]; then skip=0; continue; fi
  case "$a" in
    -arch|-isysroot|-target) skip=1 ;;
    -mmacosx-version-min=*|-march=*|-mtune=*|-mfpmath=*|-msse*|-mavx*|-mfma|-fno-gnu-unique|-static-libgcc|-static-libstdc++) ;;
    -lrt|-latomic|-lstdc++fs) ;;
    -Wl,--*|-Wl,-z,*|-Wl,-soname*|-Wl,-Bsymbolic*|-Wl,-rpath*) ;;
    -shared) shared=1; args+=(-dynamiclib) ;;
    *) args+=("$a") ;;
  esac
done
[ $shared = 1 ] && args+=(-Wl,-undefined,dynamic_lookup)
exec %(real)s "${args[@]}" -target %(triple)s -isysroot %(sdk)s -ffile-prefix-map="%(root)s"=. -I"%(compat)s" -include "%(compat)s/pung-macos-compat.h" %(lang)s
'''


def setup(where):
    sdk_name, triple = {"sim": ("iphonesimulator", "arm64-apple-ios%s-simulator" % MIN_IOS),
                        "device": ("iphoneos", "arm64-apple-ios%s" % MIN_IOS)}[where]
    sdk = subprocess.run(["xcrun", "--sdk", sdk_name, "--show-sdk-path"], capture_output=True, text=True).stdout.strip()
    cc = subprocess.run(["xcrun", "--sdk", sdk_name, "-f", "clang"], capture_output=True, text=True).stdout.strip()
    cxx = subprocess.run(["xcrun", "--sdk", sdk_name, "-f", "clang++"], capture_output=True, text=True).stdout.strip()
    pack = os.path.join(ROOT, "build/ios", where, "pack")
    mp.PACK = pack
    mp.OUT, mp.LOGS, mp.BIN, mp.TMP = (os.path.join(pack, d) for d in ("modules", "logs", "bin", "tmp"))
    mp.MIN_OS = MIN_IOS  # (handed to recipes as MACOSX_DEPLOYMENT_TARGET: the stand-in drops what CMake makes of it)
    mp.CC_SHIM = CC_SHIM
    compat = os.path.join(ROOT, "macos/compat")
    real = {"gcc": cc, "cc": cc, "g++": cxx, "c++": cxx}
    lang = {"gcc": "-Wno-error=implicit-function-declaration", "cc": "-Wno-error=implicit-function-declaration",
            "g++": "-DFMT_CONSTEVAL=", "c++": "-DFMT_CONSTEVAL="}

    def shims():  # (macos/build-pack.py's, with the iOS compiler)
        import stat
        os.makedirs(mp.BIN, exist_ok=True)
        made = {n: CC_SHIM % {"name": n, "real": real[n], "triple": triple, "sdk": sdk, "compat": compat, "root": ROOT,
                              "lang": lang[n]} for n in real}
        made.update(mp.TOOL_SHIMS)
        for n, body in made.items():
            p = os.path.join(mp.BIN, n)
            open(p, "w").write(body)
            os.chmod(p, os.stat(p).st_mode | stat.S_IXUSR | stat.S_IXGRP | stat.S_IXOTH)
    mp.shims = shims
    # what a recipe builds to run here while it builds (a helper that writes module.json) is built for this Mac, not
    # for iOS: the iOS one cannot start here ("DYLD_ROOT_PATH not set for simulator program")
    mp.MAC_EXTRA = dict(mp.MAC_EXTRA, tinypro5=lambda t: t.replace('gcc -std=c11 -O1 -o "$T/gen_module_json"',
                                                                   'MACOSX_DEPLOYMENT_TARGET=14.4 /usr/bin/cc -std=c11 -O1 -o "$T/gen_module_json"'))
    return pack


def licence_ok(m):
    lic = m.get("license")
    spdx = lic.get("spdx", "") if isinstance(lic, dict) else str(lic or "")
    if isinstance(lic, dict) and lic.get("noncommercial"):
        return False
    return "GPL" not in spdx and any(spdx.startswith(p) for p in PERMISSIVE)


def sim_device():
    out = subprocess.run(["xcrun", "simctl", "list", "devices", "booted"], capture_output=True, text=True).stdout
    for line in out.splitlines():
        m = re.search(r"[0-9A-F]{8}(-[0-9A-F]{4}){3}-[0-9A-F]{12}", line)  # (a name may hold brackets too: "iPad Pro 13-inch (M5)")
        if "Booted" in line and m:
            return m[0]
    return ""


def near(path):
    """path, or a copy of it on the internal disk: the simulator starts no program from a tree on another drive ("Invalid or missing
    Program", 2026-12-29), and without this check no instrument goes into the app"""
    if os.stat(ROOT).st_dev == os.stat(os.path.expanduser("~")).st_dev:
        return path
    import shutil
    to = os.path.join("/tmp/pung-ios-check", os.path.basename(path))
    if os.path.isdir(path):
        shutil.rmtree(to, ignore_errors=True)
        shutil.copytree(path, to)
    else:
        os.makedirs(os.path.dirname(to), exist_ok=True)
        shutil.copy2(path, to)
    return to


def check_sim(r, dev):
    """the module's library opened in the simulator, and an instrument played through the render check"""
    d = os.path.join(mp.OUT, r["type"], r["id"])
    libs = [f for f in os.listdir(d) if f.endswith(".so")] if os.path.isdir(d) else []
    dl = near(os.path.join(ROOT, "build/ios/sim/dlcheck"))
    d = near(d) if libs else d
    for f in libs:
        p = subprocess.run(["xcrun", "simctl", "spawn", dev, dl, os.path.join(d, f)], capture_output=True, text=True, timeout=120)
        if p.returncode != 0:
            r["loads"], r["why"] = False, (f + ": " + (p.stdout + p.stderr).strip().splitlines()[-1][:160]) if (p.stdout + p.stderr).strip() else f
            return r
    r["loads"] = bool(libs)
    if r["type"] == "sound_generators" and r["id"] not in mp.NETWORK and os.path.exists(os.path.join(d, "dsp.so")):
        try:
            p = subprocess.run(["xcrun", "simctl", "spawn", dev, near(os.path.join(ROOT, "build/ios/sim/render-check")), d, "2"],
                               capture_output=True, text=True, timeout=240)
            said = [l for l in (p.stdout + p.stderr).splitlines() if l.startswith("chord:")]
            r["sounds"] = p.returncode == 0
            r["said"] = said[0] if said else (p.stdout + p.stderr).strip().splitlines()[-1][:160] if (p.stdout + p.stderr).strip() else ""
        except subprocess.TimeoutExpired:
            r["sounds"], r["said"] = False, "the render check ran out of time"
    return r


def main():
    args = sys.argv[1:]
    where = args.pop(0) if args and args[0] in ("sim", "device") else "sim"
    jobs, every, ids = 6, False, []
    while args:
        a = args.pop(0)
        if a == "-j":
            jobs = int(args.pop(0))
        elif a == "--all-licences":
            every = True
        else:
            ids.append(a)
    pack = setup(where)
    cat = json.load(open(os.path.join(ROOT, "build/catalog/catalog.json")))
    mods = {m["id"]: m for m in cat["modules"]}
    want = ids or [i for i, m in mods.items() if every or licence_ok(m)]
    sys.path.insert(0, os.path.join(ROOT, "scripts"))
    import nativesync
    nativesync.sync(ROOT, want)
    for d in (mp.OUT, mp.LOGS, mp.TMP):
        os.makedirs(d, exist_ok=True)
    mp.shims()
    print("%d instruments for iOS (%s), %d at a time; logs in %s" % (len(want), where, jobs, os.path.relpath(mp.LOGS, ROOT)), flush=True)
    res = []
    with concurrent.futures.ThreadPoolExecutor(jobs) as ex:
        for r in ex.map(mp.build, want):
            res.append(r)
            print("  %-18s %-9s %s" % (r["id"], "built" if r["built"] else "NOT built", r["why"]), flush=True)
    dev = sim_device() if where == "sim" else ""
    if dev:
        sdk = subprocess.run(["xcrun", "--sdk", "iphonesimulator", "--show-sdk-path"], capture_output=True, text=True).stdout.strip()
        src = os.path.join(mp.TMP, "dlcheck.c")
        open(src, "w").write('#include <dlfcn.h>\n#include <stdio.h>\nint main(int c, char **v) { void *h = dlopen(v[1], RTLD_NOW);'
                             ' printf("%s\\n", h ? "ok" : dlerror()); return !h; }\n')
        subprocess.run(["xcrun", "--sdk", "iphonesimulator", "clang", "-target", "arm64-apple-ios%s-simulator" % MIN_IOS, "-isysroot",
                        sdk, "-o", os.path.join(ROOT, "build/ios/sim/dlcheck"), src], check=True)
        subprocess.run(["codesign", "-s", "-", "-f", os.path.join(ROOT, "build/ios/sim/dlcheck")], capture_output=True)
        for r in res:
            if r["built"]:
                check_sim(r, dev)
                print("  %-18s %-14s %s" % (r["id"], {True: "loads", False: "does NOT load"}.get(r.get("loads"), "?"),
                                            ("sounds: " + r.get("said", "")) if r.get("sounds") else
                                            ("SILENT: " + r.get("said", "")) if "sounds" in r else r["why"]), flush=True)
    elif where == "sim":
        print("no check: no booted simulator (xcrun simctl boot \"Pung iPad\")")
    sp = os.path.join(pack, "summary.json")
    old = {r["id"]: r for r in json.load(open(sp))} if os.path.exists(sp) else {}
    old.update({r["id"]: r for r in res})
    json.dump([old[i] for i in [*mods, *sorted(set(old) - set(mods))] if i in old], open(sp, "w"), indent=1)  # (one of Pung's own may be here before any catalog names it)
    built = [r for r in res if r["built"]]
    print("\n%d of %d built%s" % (len(built), len(res), "; %d load, %d of the instruments played sound" %
                                   (sum(1 for r in built if r.get("loads")), sum(1 for r in built if r.get("sounds"))) if dev else ""))


if __name__ == "__main__":
    main()
