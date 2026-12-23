#!/usr/bin/env python3
"""android/embed.py <out> <modules dir> [<modules dir> ...]: the instruments as the Android app carries them
(docs/PUNG-ANDROID.md). An app may run code only from its own library folder, flat and named lib*.so, so:

  <out>/jni/arm64-v8a/libPM_<id>_<file>.so    each library of a module (src/iosdl.h and src/place_apk.go find it by that name)
  <out>/jni/arm64-v8a/<its own name>          a library another one of the module names (DT_NEEDED: Android's linker looks for it here)
  <out>/jni/arm64-v8a/libPX_<id>_<name>.so    each program of a module (an emulator's engine; android/paths starts it by that name)
  <out>/shipped/modules/...         everything else a module has, as it stands
  <out>/shipped/{overrides,screens} each instrument's screen file and pictures, for the instruments carried only
  <out>/shipped/probes.json         what each instrument answered when it was probed (PUNG_PROBES=<file>, android/standin.sh
                                    probes): inside an app they are probed one at a time, minutes on a first start without
  <out>/shipped/instruments.json    what is carried: id, kind, libraries, programs

  <out>/assets/shipped.zip          shipped/ as one file (Pung.kt lays it out once per version of the app)

With PUNG_BASE_LIB=<dir>, Pung's own libraries (android/build-engine.sh) go beside the instruments'.
A module in a later folder replaces the same one of an earlier. Two names that fall together are refused. Files are
hard-linked where they can be (the pack is 300 MB), so never write into <out>.
"""
import json, os, re, shutil, subprocess, sys, zipfile

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))


def elf(path):
    """None, "lib" or "exe": an exe is a program (ET_EXEC, or ET_DYN that names an interpreter)"""
    with open(path, "rb") as f:
        h = f.read(64)
        if h[:4] != b"\x7fELF" or h[4] != 2:
            return None
        kind = int.from_bytes(h[16:18], "little")
        phoff, phsize, phnum = int.from_bytes(h[32:40], "little"), int.from_bytes(h[54:56], "little"), int.from_bytes(h[56:58], "little")
        if kind == 2:
            return "exe"
        for i in range(phnum):
            f.seek(phoff + i * phsize)
            if int.from_bytes(f.read(4), "little") == 3:  # PT_INTERP
                return "exe"
    return "lib" if kind == 3 else None


def needed(path):
    """the libraries an ELF file names (DT_NEEDED)"""
    b = open(path, "rb").read()
    u = lambda at, n: int.from_bytes(b[at:at + n], "little")
    ph = [(u(at, 4), u(at + 8, 8), u(at + 16, 8), u(at + 32, 8)) for at in range(u(32, 8), u(32, 8) + u(56, 2) * u(54, 2), u(54, 2))]
    at_file = lambda v: next((off + v - va for t, off, va, size in ph if t == 1 and va <= v < va + size), None)
    names, strtab = [], None
    for t, off, va, size in ph:
        if t == 2:
            for at in range(off, off + size, 16):
                tag, val = u(at, 8), u(at + 8, 8)
                if tag == 0:
                    break
                if tag == 1:
                    names.append(val)
                if tag == 5:
                    strtab = at_file(val)
    return [b[strtab + n:b.index(b"\0", strtab + n)].decode() for n in names] if strtab is not None else []


HOME = os.path.expanduser("~").encode()

# not carried: each plays by starting a program Android does not have, so it would sit in the app and stay silent
# (seen on a Pixel 7a, 2026-12-22; the owner's yes the same day). One that brings its own program comes back in.
LEFT_OUT = {"airplay": "shairport-sync", "radiogarden": "ffmpeg", "webstream": "yt-dlp and ffmpeg"}


def unnamed(path):
    """a library's bytes without this computer's home folder (a build leaves its folders in messages: the name of the
    owner is in them), or None where there is none of it. The same length, so nothing moves."""
    b = open(path, "rb").read()
    return b.replace(HOME, (b"/home/" + b"-" * len(HOME))[:len(HOME)]) if HOME in b else None


def link(src, dst):
    os.makedirs(os.path.dirname(dst), exist_ok=True)
    if os.path.lexists(dst):
        os.remove(dst)
    try:
        os.link(os.path.realpath(src), dst)
    except OSError:
        shutil.copy2(src, dst)


def main():
    if len(sys.argv) < 3:
        sys.exit(__doc__)
    out, trees = os.path.abspath(sys.argv[1]), sys.argv[2:]
    lib, shipped = os.path.join(out, "jni", "arm64-v8a"), os.path.join(out, "shipped")
    for d in (lib, shipped):
        shutil.rmtree(d, ignore_errors=True)
        os.makedirs(d)
    mods = {}  # (kind, id) -> folder; the chain host is ("chain", "chain")
    for t in trees:
        for kind in sorted(os.listdir(t)):
            kd = os.path.join(t, kind)
            if kind == "chain":
                mods[("chain", "chain")] = kd
            elif os.path.isdir(kd):
                for mid in sorted(os.listdir(kd)):
                    if mid not in LEFT_OUT and os.path.isfile(os.path.join(kd, mid, "module.json")):
                        mods[(kind, mid)] = os.path.join(kd, mid)
    # what the catalog does not offer (a pack's leftover without a licence, as linein) is not carried, and is said
    known = {e["id"] for e in json.load(open(os.path.join(ROOT, "build", "catalog", "catalog.json")))["modules"]} | {"chain", "midi-sink", "arp", "chord", "freeverb"}
    for k in [k for k in mods if k[1] not in known]:
        print("not in the catalog, left out: " + k[1])
        del mods[k]
    names, carried = {}, []
    for (kind, mid), d in sorted(mods.items()):
        base = os.path.join(shipped, "modules", *( ["chain"] if kind == "chain" else [kind, mid]))
        entry = {"id": mid, "kind": kind, "libraries": [], "programs": []}
        asked = set()
        for cur, dirs, files in os.walk(d):
            for f in files:
                p = os.path.join(cur, f)
                if os.path.isfile(p) and os.path.getsize(p) > 64 and elf(p):
                    asked.update(needed(p))
        for cur, dirs, files in os.walk(d):
            dirs[:] = [x for x in dirs if not x.endswith(".dSYM")]
            for f in files:
                p = os.path.join(cur, f)
                what = elf(p) if os.path.isfile(p) and os.path.getsize(p) > 64 else None
                if not what:
                    link(p, os.path.join(base, os.path.relpath(p, d)))
                    continue
                stem = f[:-3] if f.endswith(".so") else f
                n = "lib%s_%s.so" % ("PM" if what == "lib" else "PX", re.sub(r"[^A-Za-z0-9_]", "_", mid + "_" + stem))
                if f in asked:
                    if not (f.startswith("lib") and f.endswith(".so")):
                        sys.exit("%s is named by another library and Android takes only lib*.so" % p)
                    n = f
                if n in names:
                    sys.exit("two files would be %s: %s and %s" % (n, names[n], p))
                names[n] = p
                link(p, os.path.join(lib, n))
                clean = unnamed(p)
                if clean:  # (a copy: the pack's own file is not written to)
                    os.remove(os.path.join(lib, n))
                    open(os.path.join(lib, n), "wb").write(clean)
                entry["libraries" if what == "lib" else "programs"].append(n)
        if kind != "chain":
            carried.append(entry)
    json.dump(carried, open(os.path.join(shipped, "instruments.json"), "w"), indent=1)
    ids = {e["id"] for e in carried}
    for i in sorted(ids):
        s = os.path.join(ROOT, "overrides", i)
        if os.path.isdir(s):
            shutil.copytree(s, os.path.join(shipped, "overrides", i))
    if os.environ.get("PUNG_PROBES"):
        rec = {i: v for i, v in json.load(open(os.environ["PUNG_PROBES"])).items() if i in ids}
        json.dump(rec, open(os.path.join(shipped, "probes.json"), "w"))
        missing = sorted(ids - set(rec) - {"midi-sink"})
        print("probe records: %d%s" % (len(rec), ", none for " + " ".join(missing) if missing else ""))
    sd = os.path.join(os.environ.get("PUNG_SCREENS", os.path.join(ROOT, "build", "screens")))
    if os.path.isfile(os.path.join(sd, "index.json")):
        idx = {i: v for i, v in json.load(open(os.path.join(sd, "index.json"))).items() if i in ids and os.path.isdir(os.path.join(sd, i))}
        for i in idx:
            shutil.copytree(os.path.join(sd, i), os.path.join(shipped, "screens", i))
        os.makedirs(os.path.join(shipped, "screens"), exist_ok=True)
        json.dump(idx, open(os.path.join(shipped, "screens", "index.json"), "w"), indent=1)
    subprocess.run([sys.executable, os.path.join(ROOT, "scripts", "app-licences.py"), shipped], check=True)
    if os.environ.get("PUNG_BASE_LIB"):
        for f in sorted(os.listdir(os.environ["PUNG_BASE_LIB"])):
            if f.endswith(".so"):
                if f in names:
                    sys.exit("an instrument and Pung both have a " + f)
                link(os.path.join(os.environ["PUNG_BASE_LIB"], f), os.path.join(lib, f))
    os.makedirs(os.path.join(out, "assets"), exist_ok=True)
    with zipfile.ZipFile(os.path.join(out, "assets", "shipped.zip"), "w", zipfile.ZIP_DEFLATED, compresslevel=6) as z:
        for cur, dirs, files in os.walk(shipped):
            dirs.sort()
            for f in sorted(files):
                p = os.path.join(cur, f)
                info = zipfile.ZipInfo(os.path.relpath(p, shipped), (2026, 1, 1, 0, 0, 0))
                info.compress_type = zipfile.ZIP_DEFLATED
                z.writestr(info, open(p, "rb").read())
    print("carried: %d modules, %d libraries, %d programs" % (len(carried), sum(len(e["libraries"]) for e in carried),
                                                             sum(len(e["programs"]) for e in carried)))


main()
