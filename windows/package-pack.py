#!/usr/bin/env python3
"""windows/package-pack.py [--only-checked]

The module pack for a PC (Windows, x86-64), made from the Push's, as macos/package-pack.py makes the Mac's:
for every module of build/catalog (the pack a release carries) that is built for Windows
(windows/build-pack.py) and has passed the PC's checks (windows/check-pack.py, build/windows/pack/checked.json),
the Push's package is taken as it is, and each compiled file in it (ELF) is replaced by the PC's of the same
name (PE). So a module is the same module on both: its version, its filing, its presets, its licences, its
notes on how it was built; only the machine code differs. A note beside the Push's says how the PC's was made
(PUNG-BUILD-WINDOWS).

  out: build/windows/catalog/catalog.json   the pack ("platform": "windows-x86_64"; modpack.go takes no other on a PC)
       build/windows/catalog/modules/<id>-<version>[-r<revision>]-windows-x86_64[-<sum>].tar.gz
       build/windows/catalog/REPORT.md      what is in it, and what is not and why

A compiled file that names a folder of the machine it was built on (the builder's user name is in it) is
refused, as macos/forothers.py refuses one on a Mac: the compilers here are told to write paths relative to
the repository (compat/ccwrap.c, -ffile-prefix-map) and to strip what they need not keep (-s), and this holds
them to it.
"""
import datetime, gzip, hashlib, io, json, os, re, subprocess, sys, tarfile

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "scripts"))
from published import Published  # noqa: E402 (a package that is out keeps its bytes and its name)

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
SRC = os.path.join(ROOT, os.environ.get("CATALOG_DIR", "build/catalog"))
PACK = os.path.join(ROOT, "build/windows/pack")
OUT = os.path.join(ROOT, "build/windows/catalog")
SOURCES = os.environ.get("PUNG_LIVE_URL", "https://pung.live").rstrip("/") + "/sources"
PLATFORM = "windows-x86_64"


def kind(data):
    """elf | pe | other"""
    if data[:4] == b"\x7fELF":
        return "elf"
    if data[:2] == b"MZ":
        return "pe"
    return "other"


def this_machine():
    """what names this machine's folders in a file: the repository's path in every spelling a toolchain
    writes it, and the user's own folder"""
    home = os.path.expanduser("~")
    words = set()
    for p in (ROOT, home):
        a = p.replace("\\", "/")
        words |= {a, p, a.lower(), "/" + a[0].lower() + a[2:] if a[1:2] == ":" else a}
    pats = [re.escape(w.encode()) for w in words if len(w) > 3]
    # the user's name alone only as a folder of Users: alone it is part of any word in a string table (the C++
    # runtime's demangler names "ConstrainedTypeTemplateParamDecl", and refused every C++ module, 2026-12-05)
    pats.append(rb"(?i:users[\\/]+" + re.escape(os.path.basename(home).encode()) + rb")")
    return re.compile(b"|".join(pats))


def norm(ti):
    ti.mtime, ti.uid, ti.gid, ti.uname, ti.gname = 1767225600, 0, 0, "", ""
    return ti


def main():
    only_checked = "--only-checked" in sys.argv
    cat = json.load(open(os.path.join(SRC, "catalog.json")))
    summary = {r["id"]: r for r in json.load(open(os.path.join(PACK, "summary.json")))}
    checked = {}
    cp = os.path.join(PACK, "checked.json")
    if os.path.exists(cp):
        checked = json.load(open(cp))
    elif only_checked:
        sys.exit("no build/windows/pack/checked.json: run windows/check-pack.py first")
    commit = subprocess.run(["git", "-C", ROOT, "rev-parse", "HEAD"], capture_output=True, text=True).stdout.strip()
    here = this_machine()
    os.makedirs(os.path.join(OUT, "modules"), exist_ok=True)
    made, left = [], []
    published = Published(PLATFORM)
    for m in cat["modules"]:
        mid = m["id"]
        r = summary.get(mid) or {}
        if m.get("origin") == "pung" and not r:   # (the ones windows/build-pack.py builds, OWN, are in its summary)
            left.append((mid, m["name"], "Pung's own instrument: built for Windows by its own recipe, not yet"))
            continue
        if not r.get("built"):
            left.append((mid, m["name"], "not built for Windows yet: " + (r.get("why") or "no recipe ran")))
            continue
        c = checked.get(mid)
        if only_checked and not (c and c.get("ok")):
            left.append((mid, m["name"], (c or {}).get("why") or "not checked on a PC"))
            continue
        pc_dir = os.path.join(PACK, "modules", m["install_subdir"], mid)
        push = tarfile.open(os.path.join(SRC, m["asset"]))
        buf, why = io.BytesIO(), ""
        with gzip.GzipFile(fileobj=buf, mode="wb", compresslevel=9, mtime=0) as gz:
            with tarfile.open(fileobj=gz, mode="w", format=tarfile.PAX_FORMAT) as tar:
                top = None
                for ti in push:
                    top = top or ti.name.split("/")[0]
                    if not ti.isfile():
                        tar.addfile(norm(ti))
                        continue
                    data = push.extractfile(ti).read()
                    if kind(data) == "elf":
                        rel = ti.name.split("/", 1)[1]
                        pp = os.path.join(pc_dir, rel)
                        if not os.path.isfile(pp) or kind(open(pp, "rb").read(4)) != "pe":
                            why = "%s is not built for Windows" % rel
                            break
                        data = open(pp, "rb").read()
                        hit = here.search(data)
                        if hit:
                            why = "%s names a folder of the machine it was built on (%r)" % (rel, hit.group(0)[:40])
                            break
                        ti.size = len(data)
                    tar.addfile(norm(ti), io.BytesIO(data))
                if not why:
                    note = ("# This package on a PC\n\nThe module is the one PUNG-BUILD describes: the same source, at the same commit. For a\n"
                            "PC (Windows 10 or later, x86-64) its compiled files were built from that source by Pung's Windows\n"
                            "build (windows/build-pack.py in https://github.com/rgeissen/push-hack-pung, at %s):\n"
                            "the recipe beside this note, with llvm-mingw's clang in place of GNU's compilers and what Linux has and\n"
                            "Windows has not put in front of every file and linked into it (windows/compat). Nothing of the module's\n"
                            "source was changed.\n" % commit).encode()
                    ti = tarfile.TarInfo(top + "/PUNG-BUILD-WINDOWS")
                    ti.size, ti.mode = len(note), 0o644
                    tar.addfile(norm(ti), io.BytesIO(note))
        if why:
            left.append((mid, m["name"], why))
            continue
        data = buf.getvalue()
        asset, data = published.settle(m, data)
        open(os.path.join(OUT, asset), "wb").write(data)
        e = dict(m)
        e.pop("content", None)
        e["asset"], e["size"], e["sha256"] = asset, len(data), hashlib.sha256(data).hexdigest()
        s = dict(e.get("source") or {})
        if s.get("archive"):
            s["archive"] = SOURCES + "/" + os.path.basename(s["archive"])
        e["source"] = s
        made.append(e)
    doc = dict(cat)
    doc.pop("glibc_max", None)
    doc["platform"], doc["modules"], doc["base_url"] = PLATFORM, made, ""
    doc["name"] = "Pung modules for a PC"
    doc["built_from"] = commit
    doc["push_pack"] = cat.get("generated_at", "")
    doc["generated_at"] = datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%S+00:00")
    json.dump(doc, open(os.path.join(OUT, "catalog.json"), "w"), indent=1)
    keep = {os.path.basename(e["asset"]) for e in made}
    for f in os.listdir(os.path.join(OUT, "modules")):
        if f not in keep:
            os.remove(os.path.join(OUT, "modules", f))
    with open(os.path.join(OUT, "REPORT.md"), "w") as f:
        f.write("# Pung's modules for a PC\n\n%d of the pack's %d modules, built from %s.\n\n## Not in it\n\n| Module | Why |\n|---|---|\n"
                % (len(made), len(cat["modules"]), commit[:12]))
        for mid, name, why in left:
            f.write("| %s (%s) | %s |\n" % (name, mid, why.replace("|", "/")))
        f.write("\n## In it\n\n%s\n" % ", ".join(e["id"] for e in made))
    print("%d of %d modules -> build/windows/catalog (%d MB)" % (len(made), len(cat["modules"]),
          sum(e["size"] for e in made) // (1 << 20)))
    for mid, name, why in left:
        print("  not in it: %-16s %s" % (mid, why[:120]))


if __name__ == "__main__":
    main()
