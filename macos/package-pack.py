#!/usr/bin/env python3
"""macos/package-pack.py [--only-checked]

The module pack for a Mac (Apple silicon), made from the Push's: for every
module of build/catalog (the pack a release carries) that is built for the
Mac (macos/build-pack.py) and has passed the Mac's checks (macos/check-pack.py,
build/macos/pack/checked.json), the Push's package is taken as it is, and
each compiled file in it is replaced by the Mac's of the same name. So a
module is the same module on both: its version, its filing, its presets, its
licences, its notes on how it was built; only the machine code differs. A note
beside the Push's says how the Mac's was made (PUNG-BUILD-MACOS).

  out: build/macos/catalog/catalog.json   the pack ("platform": "macos-arm64"; modpack.go takes no other on a Mac)
       build/macos/catalog/modules/<id>-<version>[-r<revision>]-macos-arm64[-<sum>].tar.gz
       build/macos/catalog/REPORT.md      what is in it, and what is not and why

A module's source is the Push's (the same commit, the same archive): the
catalog names it at pung.live/sources/, where a release puts it. What a Mac
build adds is in this repository (macos/build-pack.py, macos/compat).
"""
import datetime, gzip, hashlib, io, json, os, shutil, subprocess, sys, tarfile, tempfile

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "scripts"))
from published import Published  # noqa: E402 (a package that is out keeps its bytes and its name)

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import forothers  # noqa: E402

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
SRC = os.path.join(ROOT, os.environ.get("CATALOG_DIR", "build/catalog"))
PACK = os.path.join(ROOT, "build/macos/pack")
OUT = os.path.join(ROOT, "build/macos/catalog")
SOURCES = os.environ.get("PUNG_LIVE_URL", "https://pung.live").rstrip("/") + "/sources"
PLATFORM = "macos-arm64"
MIN_OS = forothers.MIN_OS


def kind(data):
    """elf | macho | other"""
    if data[:4] == b"\x7fELF":
        return "elf"
    if data[:4] in forothers.MACHO:
        return "macho"
    return "other"


def for_others(path, tmp):
    """the Mac's file as it goes into a package (macos/forothers.py), from a copy: (bytes, why not)"""
    work = os.path.join(tmp, os.path.basename(path))
    shutil.copy2(path, work)
    bad = forothers.for_others(work)
    data = None if bad else open(work, "rb").read()
    os.remove(work)
    return data, bad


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
        sys.exit("no build/macos/pack/checked.json: run macos/check-pack.py first")
    commit = subprocess.run(["git", "-C", ROOT, "rev-parse", "HEAD"], capture_output=True, text=True).stdout.strip()
    os.makedirs(os.path.join(OUT, "modules"), exist_ok=True)
    made, left = [], []
    published = Published(PLATFORM)
    tmp = tempfile.mkdtemp(prefix="pung-pack-")
    for m in cat["modules"]:
        mid = m["id"]
        r = summary.get(mid) or {}
        if not r.get("built"):
            left.append((mid, m["name"], "not built for the Mac yet: " + (r.get("why") or "no recipe ran")))
            continue
        c = checked.get(mid)
        if only_checked and not (c and c.get("ok")):
            left.append((mid, m["name"], (c or {}).get("why") or "not checked on a Mac"))
            continue
        mac_dir = os.path.join(PACK, "modules", m["install_subdir"], mid)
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
                        mp = os.path.join(mac_dir, rel)
                        if not os.path.isfile(mp) or kind(open(mp, "rb").read(4)) != "macho":
                            why = "%s is not built for the Mac" % rel
                            break
                        data, bad = for_others(mp, tmp)
                        if bad:
                            why = "%s: %s" % (rel, bad)
                            break
                        ti.size = len(data)
                    tar.addfile(norm(ti), io.BytesIO(data))
                if not why:
                    note = ("# This package on a Mac\n\nThe module is the one PUNG-BUILD describes: the same source, at the same commit. For an\n"
                            "Apple-silicon Mac (macOS %d.%d or later) its compiled files were built from that source by Pung's\n"
                            "Mac build (macos/build-pack.py in https://github.com/rgeissen/push-hack-pung, at %s):\n"
                            "the recipe beside this note, with Apple's clang in place of GNU's compilers and what Linux has and a\n"
                            "Mac has not put in front of every file (macos/compat). Nothing of the module's source was changed.\n"
                            % (MIN_OS[0], MIN_OS[1], commit)).encode()
                    ti = tarfile.TarInfo(top + "/PUNG-BUILD-MACOS")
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
    doc["platform"], doc["min_os"], doc["modules"], doc["base_url"] = PLATFORM, "%d.%d" % MIN_OS, made, ""
    doc["name"] = "Pung modules for a Mac"
    doc["built_from"] = commit
    # its own time: a Mac's Pung takes the newer of the pack it came with and the one pung.live serves (modpack.go)
    doc["push_pack"] = cat.get("generated_at", "")
    doc["generated_at"] = datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%S+00:00")
    json.dump(doc, open(os.path.join(OUT, "catalog.json"), "w"), indent=1)
    keep = {os.path.basename(e["asset"]) for e in made}
    for f in os.listdir(os.path.join(OUT, "modules")):
        if f not in keep:
            os.remove(os.path.join(OUT, "modules", f))
    with open(os.path.join(OUT, "REPORT.md"), "w") as f:
        f.write("# Pung's modules for a Mac\n\n%d of the pack's %d modules, built from %s.\n\n## Not in it\n\n| Module | Why |\n|---|---|\n"
                % (len(made), len(cat["modules"]), commit[:12]))
        for mid, name, why in left:
            f.write("| %s (%s) | %s |\n" % (name, mid, why.replace("|", "/")))
        f.write("\n## In it\n\n%s\n" % ", ".join(e["id"] for e in made))
    print("%d of %d modules -> build/macos/catalog (%d MB)" % (len(made), len(cat["modules"]),
          sum(e["size"] for e in made) // (1 << 20)))
    for mid, name, why in left:
        print("  not in it: %-16s %s" % (mid, why[:120]))


if __name__ == "__main__":
    main()
