#!/usr/bin/env python3
"""android/check-symbols.py [module id ...]: would Android load what was built?

Android's linker resolves every name of a library as it is loaded and refuses the library when one is missing; the build
does not say so (the recipes' own -z defs is left out). So each library and program of the pack and Pung's own are read
here: every name it asks for has to be in a library it names, as Android 11 (API 30) has it, or be weak. No device needed.
A library must also be laid out for 16 KB pages.
"""
import concurrent.futures, glob, os, subprocess, sys

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
NDK = os.path.join(ROOT, "build/tools/android-sdk/ndk/30.0.16248370/toolchains/llvm/prebuilt/darwin-x86_64")
SYS = os.path.join(NDK, "sysroot/usr/lib/aarch64-linux-android/30")
OWN = os.path.join(ROOT, "build/android/device/lib")
PACK = os.path.join(ROOT, "build/android/device/pack/modules")


def read(path):
    """(names it gives, names it asks for and must have, libraries it names, smallest page alignment)"""
    out = subprocess.run([NDK + "/bin/llvm-readelf", "-dW", "--dyn-syms", "-l", path], capture_output=True, text=True).stdout
    gives, asks, libs, align = set(), set(), [], 1 << 30
    for l in out.splitlines():
        f = l.split()
        if "(NEEDED)" in l:
            libs.append(l.split("[")[1].split("]")[0])
        elif f and f[0] == "LOAD":
            align = min(align, int(f[-1], 16))
        elif len(f) >= 8 and f[0].endswith(":") and f[0][:-1].isdigit():
            name = f[7].split("@")[0]
            if f[6] != "UND":
                gives.add(name)
            elif f[4] != "WEAK":
                asks.add(name)
    return gives, asks, libs, align


def main():
    only = set(sys.argv[1:])
    files = [f for f in glob.glob(PACK + "/*/*/**", recursive=True) if os.path.isfile(f) and open(f, "rb").read(4) == b"\x7fELF"]
    files = [f for f in files if not only or f[len(PACK) + 1:].split("/")[1] in only] + glob.glob(OWN + "/*.so")
    known, bad = {}, 0
    with concurrent.futures.ThreadPoolExecutor(4) as ex:
        info = dict(zip(files, ex.map(read, files)))
    for f in files:
        gives, asks, libs, align = info[f]
        missing, have = set(asks), set()
        for l in libs:
            p = next((c for c in (os.path.join(SYS, l), os.path.join(OWN, l), os.path.join(os.path.dirname(f), l)) if os.path.exists(c)), None)
            if not p:
                p = next((c for c in files if os.path.basename(c) == l), None)
            if not p:
                print("%s names %s, which is nowhere" % (os.path.relpath(f, ROOT), l)); bad += 1
                continue
            if p not in known:
                known[p] = read(p)[0]
            have |= known[p]
        missing -= have
        if missing or align < 0x4000:
            bad += 1
            print("%s: %s%s" % (os.path.relpath(f, PACK), " ".join(sorted(missing)[:12]), " (pages of %d)" % align if align < 0x4000 else ""))
    print("%d files read, %d would be refused" % (len(files), bad))
    sys.exit(1 if bad else 0)


main()
