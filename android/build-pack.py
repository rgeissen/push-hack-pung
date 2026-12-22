#!/usr/bin/env python3
"""android/build-pack.py [-j N] [--plain] [id ...]

The instruments of Pung's catalog for Android (docs/PUNG-ANDROID.md, step 4), every one of them, built as
macos/build-pack.py builds them for a Mac: the same recipes with the same stand-ins for GNU's tools; the compiler is the
NDK's. That builder is loaded and given other folders and another compiler stand-in, so a fix to how a recipe is run is
made once. Android is a Linux: macos/compat stays out, and android/compat says the little its C library lacks.

Every library is linked with libpungpaths.so before the C library: that is how /data/UserData is answered there.

  --plain  leave out the recipes that need CMake, Rust, zig or a library of build/deps
  needs:   android/build-engine.sh (libpungpaths.so); the module sources, cloned from PUNG_RELEASE_TREE (../pung-release)
           into this tree's own build/modsrc, so a build here never writes into another tree
  out:     build/android/device/pack/modules/<type>/<id>/
  result:  build/android/device/pack/summary.json, a table on the terminal
"""
import concurrent.futures, importlib.util, json, os, re, shutil, stat, subprocess, sys

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
REL = os.path.abspath(os.environ.get("PUNG_RELEASE_TREE", os.path.join(ROOT, "../pung-release")))
os.environ.setdefault("SCHWUNG", os.path.join(REL, "build/macos/schwung-pung"))
spec = importlib.util.spec_from_file_location("macpack", os.path.join(ROOT, "macos/build-pack.py"))
mp = importlib.util.module_from_spec(spec)
spec.loader.exec_module(mp)

API = 30
LL = os.path.join(ROOT, "build/tools/android-sdk/ndk/30.0.16248370/toolchains/llvm/prebuilt/darwin-x86_64/bin")
DEV = os.path.join(ROOT, "build/android/device")
STUBS = os.path.join(ROOT, "build/android/stubs")  # (empty libpthread and librt: android/env.sh)

CC_SHIM = r'''#!/bin/bash
# stand-in for %(name)s: the NDK's clang, without x86's own flags and what only GNU's compiler knows
args=(); link=1; own=(-include "%(compat)s/pung-android-compat.h")
for a in "$@"; do
  case "$a" in
    conftest.c|conftest.cpp) own=(); args+=("$a") ;;  # (configure's questions are answered by Android's own headers alone)
    -march=*|-mtune=*|-mcpu=*|-mfpmath=*|-msse*|-mavx*|-mfma|-mf16c|-fno-gnu-unique|-static-libgcc|-static-libstdc++) ;;
    -lstdc++fs|-latomic) ;;
    -fconstexpr-loop-limit=*|-fconstexpr-ops-limit=*) args+=(-fconstexpr-steps=100000000) ;;  # (GNU's word for the same)
    -Wl,--no-undefined|-Wl,-z,defs) ;;
    -c|-S|-E|-M|-MM) link=0; args+=("$a") ;;
    *) args+=("$a") ;;
  esac
done
# (the C++ library inside each module, as the NDK advises for a library that stands alone; the paths library before libc)
end=(); [ $link = 1 ] && end=(-L"%(dev)s/lib" -Wl,--no-as-needed -lpungpaths -Wl,--as-needed -L"%(stubs)s" %(cxxlib)s)
exec "%(real)s" -ffile-prefix-map="%(root)s"=. -I"%(compat)s" "${own[@]}" %(lang)s "${args[@]}" "${end[@]}"
'''


TOOLCHAIN = """set(CMAKE_SYSTEM_NAME Linux)
set(CMAKE_SYSTEM_PROCESSOR aarch64)
set(CMAKE_C_COMPILER "%(bin)s/cc")
set(CMAKE_CXX_COMPILER "%(bin)s/c++")
set(CMAKE_ASM_COMPILER "%(bin)s/cc")
set(CMAKE_AR "%(bin)s/ar" CACHE FILEPATH "")
set(CMAKE_RANLIB "%(bin)s/ranlib" CACHE FILEPATH "")
set(CMAKE_STRIP "%(bin)s/strip" CACHE FILEPATH "")
set(CMAKE_FIND_ROOT_PATH "%(sys)s")
set(CMAKE_FIND_ROOT_PATH_MODE_PROGRAM NEVER)
set(CMAKE_FIND_ROOT_PATH_MODE_LIBRARY BOTH)
set(CMAKE_FIND_ROOT_PATH_MODE_INCLUDE BOTH)
set(CMAKE_FIND_ROOT_PATH_MODE_PACKAGE BOTH)
set(CMAKE_IGNORE_PREFIX_PATH "/usr;/usr/local;/opt/homebrew;/opt/local")
"""
CMAKE_SHIM = r'''#!/bin/bash
real="%(root)s/build/tools/cmake.app/Contents/bin/cmake"
case "$1" in --build|--install|-E|-P|--version) exec "$real" "$@" ;; esac
exec "$real" -DCMAKE_TOOLCHAIN_FILE="%(tc)s" "$@"
'''
CARGO_SHIM = r'''#!/bin/bash
# cargo for Android; what it built is put where a build for the machine itself would have put it
T="%(root)s/build/tools/rust"; A=aarch64-linux-android; B="%(bin)s"
export PATH="$T/bin:$PATH" CARGO_BUILD_TARGET=$A RUSTFLAGS= CC= CXX=
unset CC CXX RUSTFLAGS
export CARGO_TARGET_AARCH64_LINUX_ANDROID_RUSTFLAGS="--remap-path-prefix=%(root)s=."
export CARGO_TARGET_AARCH64_LINUX_ANDROID_LINKER=$B/cc CARGO_TARGET_AARCH64_APPLE_DARWIN_LINKER=/usr/bin/cc
export CC_aarch64_linux_android=$B/cc CXX_aarch64_linux_android=$B/c++ AR_aarch64_linux_android=$B/ar HOST_CC=/usr/bin/cc HOST_CXX=/usr/bin/c++
"$T/bin/cargo" "$@" || exit $?
D=${CARGO_TARGET_DIR:-target}
[ -d "$D/$A/release" ] && mkdir -p "$D/release" && find "$D/$A/release" -maxdepth 1 -type f \( -name '*.a' -o -name '*.so' \) -exec cp {} "$D/release/" \;
exit 0
'''


def shims():
    os.makedirs(mp.BIN, exist_ok=True)
    c, cxx = (os.path.join(LL, "aarch64-linux-android%d-clang%s" % (API, x)) for x in ("", "++"))
    base = {"dev": DEV, "stubs": STUBS, "root": ROOT, "compat": os.path.join(ROOT, "android/compat")}
    made = {n: CC_SHIM % dict(base, name=n, real=c, cxxlib="", lang="-Wno-error=implicit-function-declaration -Wno-error=int-conversion -Wno-error=incompatible-function-pointer-types")
            for n in ("gcc", "cc")}
    made.update({n: CC_SHIM % dict(base, name=n, real=cxx, cxxlib="-static-libstdc++", lang="-DFMT_CONSTEVAL=") for n in ("g++", "c++")})
    made.update(mp.TOOL_SHIMS)
    # CMake is told it builds for a Linux of this processor (what the recipes were written for) with the stand-ins above
    tc = os.path.join(mp.BIN, "android.cmake")
    open(tc, "w").write(TOOLCHAIN % {"bin": mp.BIN, "sys": os.path.join(LL, "../sysroot"), "api": API})
    made["cmake"] = CMAKE_SHIM % {"root": ROOT, "tc": tc}
    made["cargo"] = CARGO_SHIM % {"root": ROOT, "bin": mp.BIN}
    made["uname"] = '#!/bin/sh\ncase "$1" in -s|"") echo Linux ;; -m) echo aarch64 ;; *) exec /usr/bin/uname "$@" ;; esac\n'
    made["ld"] = '#!/bin/sh\nexec "%s/ld.lld" "$@"\n' % LL
    for n in ("strip", "ar", "ranlib", "objcopy", "nm"):
        made[n] = '#!/bin/sh\nexec "%s/llvm-%s" "$@"\n' % (LL, n)
    for n, body in made.items():
        p = os.path.join(mp.BIN, n)
        open(p, "w").write(body)
        os.chmod(p, os.stat(p).st_mode | stat.S_IXUSR | stat.S_IXGRP | stat.S_IXOTH)


def needs(mid):
    """what a recipe asks for beyond the compiler"""
    text = ""
    for d in ("scripts/recipes", "build/recipes"):
        p = os.path.join(ROOT, d, mid + ".sh")
        if os.path.exists(p):
            text += open(p).read()
            if "/recipes/" not in text:
                break
    return [k for k, pat in (("cmake", r"\bcmake "), ("rust", r"cargo"), ("deps", r"/deps/")) if re.search(pat, text)]


def sources(ids):
    """each module's source, cloned from the release tree (APFS: no space of its own until it is written to)"""
    os.makedirs(os.path.join(ROOT, "build/modsrc"), exist_ok=True)
    for d in ("recipes", "catalog/catalog.json"):
        to = os.path.join(ROOT, "build", d)
        os.makedirs(os.path.dirname(to), exist_ok=True)
        if not os.path.exists(to):
            subprocess.run(["cp", "-cR", os.path.join(REL, "build", d), to], check=True)
    want = set()
    for i in ids:
        for d in ("scripts/recipes", "build/recipes"):
            p = os.path.join(ROOT, d, i + ".sh")
            if os.path.exists(p):
                want.update(re.findall(r"/modsrc/([A-Za-z0-9_.-]+)", open(p).read()))
    for w in sorted(want):
        a, b = os.path.join(REL, "build/modsrc", w), os.path.join(ROOT, "build/modsrc", w)
        if os.path.isdir(a) and not os.path.exists(b):
            subprocess.run(["cp", "-cR", a, b], check=True)


def main():
    args, jobs, plain, ids = sys.argv[1:], 5, False, []
    while args:
        a = args.pop(0)
        if a == "-j":
            jobs = int(args.pop(0))
        elif a == "--plain":
            plain = True
        else:
            ids.append(a)
    mp.PACK = os.path.join(DEV, "pack")
    mp.OUT, mp.LOGS, mp.BIN, mp.TMP = (os.path.join(mp.PACK, d) for d in ("modules", "logs", "bin", "tmp"))
    # What a recipe leaves out or names that is not Android's. frodhes: macos/build-pack.py's note. fork: its source binds
    # two calls to glibc's version of them (a .symver line), derived without it for the build. tinypro5: a helper that runs
    # while it builds is built for this Mac.
    mp.MAC_EXTRA = {"fork": lambda t: "mkdir -p /tmp/b-fork-src; rsync -a --delete /modsrc/schwung-fork/ /tmp/b-fork-src/; "
                                      "sed -i '/\\.symver/d' /tmp/b-fork-src/src/dsp/fork.c\n" + t.replace("/modsrc/schwung-fork", "/tmp/b-fork-src"),
                    "tinypro5": lambda t: t.replace('gcc -std=c11 -O1 -o "$T/gen_module_json"', '/usr/bin/cc -std=c11 -O1 -o "$T/gen_module_json"'),
                    # (it writes its factory sounds with a program of its own while it builds, which is Android's here: the same
                    # files are in the Arm Linux pack, built from the same source)
                    "vivace": lambda t: re.sub(r'(?m)^"\$T/build/vivace-export" (factory|wavetables) .*$',
                                               lambda m: 'cp -R "%s/%s" "$D/"' % (os.path.join(REL, "build/linux/arm64/pack/modules/sound_generators/vivace"), m.group(1)), t),
                    "keydetect": lambda t: t.replace("./configure ", "./configure --host=aarch64-linux-android "),
                    # (these two ask for zig's clang because Ubuntu's gcc is too old for them: the NDK's is a clang)
                    "bizar": lambda t: t.replace('zig_gcc "$W"', ":"), "quark": lambda t: t.replace('zig_gcc "$W"', ":"),
                    "frodhes": lambda t: t.replace('-o "$D/engine.so" "$R/move/move_plugin.c" -lm',
                                                   '-o "$D/engine.so" "$R/move/move_plugin.c" "$R/move/coro/coro_aarch64.S" -lm')}
    sources([])
    mods = [m["id"] for m in json.load(open(os.path.join(ROOT, "build/catalog/catalog.json")))["modules"]]
    ids = ids or mods
    left = {i: needs(i) for i in ids} if plain else {}
    left = {i: n for i, n in left.items() if n}
    ids = [i for i in ids if i not in left]
    sources(ids)
    sys.path.insert(0, os.path.join(ROOT, "scripts"))
    import nativesync
    nativesync.sync(ROOT, ids)
    for d in (mp.OUT, mp.LOGS, mp.TMP):
        os.makedirs(d, exist_ok=True)
    shims()
    # the helpers a recipe sources from /hand (_cargo.sh and the like) name the container's folders too
    hand = os.path.join(mp.TMP, "hand")
    shutil.rmtree(hand, ignore_errors=True)
    shutil.copytree(os.path.join(ROOT, "scripts/recipes"), hand)
    plain_words = mp.for_this_mac
    mp.for_this_mac = lambda t: plain_words(re.sub(r"(^|(?<=[\s=\"'I:(]))/hand(?=/|\b)", hand, t, flags=re.M))
    for f in os.listdir(hand):
        if f.startswith("_") and f.endswith(".sh"):
            t = open(os.path.join(hand, f)).read()
            open(os.path.join(hand, f), "w").write(mp.for_this_mac(t))
    # (macos/build-pack.py asks for Mach-O; here a library is whole when it is one for this processor)
    real_run = subprocess.run
    def run(cmd, *a, **k):
        r = real_run(cmd, *a, **k)
        if cmd[:2] == ["file", "-b"] and b"ELF 64-bit" in r.stdout and b"aarch64" in r.stdout:
            r.stdout = b"Mach-O (ELF aarch64)"
        return r
    mp.subprocess = type("S", (), dict(vars(subprocess), run=staticmethod(run)))
    print("%d instruments for Android, %d at a time" % (len(ids), jobs), flush=True)
    res = []
    with concurrent.futures.ThreadPoolExecutor(jobs) as ex:
        for r in ex.map(mp.build, ids):
            res.append(r)
            shutil.rmtree(os.path.join(mp.TMP, "b-" + r["id"]), ignore_errors=True)  # (what a build that failed left)
            print("  %-18s %-9s %s" % (r["id"], "built" if r["built"] else "NOT built", r["why"]), flush=True)
    for i, n in left.items():
        print("  %-18s left out  needs %s" % (i, ", ".join(n)))
    sp = os.path.join(mp.PACK, "summary.json")
    old = {r["id"]: r for r in json.load(open(sp))} if os.path.exists(sp) else {}
    old.update({r["id"]: r for r in res})
    json.dump([old[i] for i in [*mods, *sorted(set(old) - set(mods))] if i in old], open(sp, "w"), indent=1)  # (one of Pung's own may be here before any catalog names it)
    print("\n%d of %d built, %d left out" % (sum(r["built"] for r in res), len(res), len(left)))


if __name__ == "__main__":
    main()
