#!/usr/bin/env python3
"""linux/package-pack.py [--arch arm64|amd64]

The instrument catalog for a Linux computer, made from the Push's (as macos/package-pack.py makes a Mac's): for every
module of build/catalog (the catalog a release carries) the Push's package is taken as it is.
  - x86-64 ("linux-x86_64"): the Push's package unchanged: a Push is an x86-64 Linux machine with glibc 2.35, and its
    files load on any computer with that glibc or later (docs/PUNG-LINUX.md, point 5). Taken where Pung's own probe
    loaded it here (linux/build-pack.py --arch amd64 --from-catalog).
  - arm64 ("linux-aarch64"): each compiled file is replaced by the one of the same name that linux/build-pack.py built
    for this processor, and only modules Pung's own probe loaded there are taken. A note beside the Push's says how
    (PUNG-BUILD-LINUX).
So a module is the same module everywhere: its version, its presets, its licences, its notes; only the machine code
differs.

  out: build/linux/<arch>/catalog/catalog.json   ("platform": linux-aarch64 or linux-x86_64)
       build/linux/<arch>/catalog/modules/<id>-<version>[-r<revision>]-<platform>[-<sum>].tar.gz
       build/linux/<arch>/catalog/REPORT.md      what is in it, and what is not and why
"""
import datetime, gzip, hashlib, io, json, os, shutil, subprocess, sys, tarfile

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "scripts"))
from published import Published  # noqa: E402 (a package that is out keeps its bytes and its name)

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
SRC = os.path.join(ROOT, os.environ.get("CATALOG_DIR", "build/catalog"))
SOURCES = os.environ.get("PUNG_LIVE_URL", "https://pung.live").rstrip("/") + "/sources"
MACHINE = {"arm64": 183, "amd64": 62}  # (ELF e_machine: AArch64, x86-64)


def elf_machine(data):
    """the processor an ELF file is for, or None where it is not one"""
    if data[:4] != b"\x7fELF" or len(data) < 20:
        return None
    return int.from_bytes(data[18:20], "little")


def norm(ti):
    ti.mtime, ti.uid, ti.gid, ti.uname, ti.gname = 1767225600, 0, 0, "", ""
    return ti


def main():
    arch = sys.argv[sys.argv.index("--arch") + 1] if "--arch" in sys.argv else "arm64"
    platform = "linux-" + {"arm64": "aarch64", "amd64": "x86_64"}[arch]
    pack = os.path.join(ROOT, "build/linux", arch, "pack")
    out = os.path.join(ROOT, "build/linux", arch, "catalog")
    cat = json.load(open(os.path.join(SRC, "catalog.json")))
    summary = {}
    sp = os.path.join(pack, "summary.json")
    if not os.path.exists(sp):
        sys.exit("no %s: run linux/build-pack.py%s first" % (os.path.relpath(sp, ROOT), "" if arch == "arm64" else " --arch amd64 --from-catalog"))
    summary = {r["id"]: r for r in json.load(open(sp))}
    commit = subprocess.run(["git", "-C", ROOT, "rev-parse", "HEAD"], capture_output=True, text=True).stdout.strip()
    shutil.rmtree(os.path.join(out, "modules"), ignore_errors=True)
    os.makedirs(os.path.join(out, "modules"))
    made, left = [], []
    published = Published(platform)
    for m in cat["modules"]:
        mid = m["id"]
        # (both processors: only what was built here and loaded in Pung here)
        r = summary.get(mid) or {}
        if not r.get("built"):
            left.append((mid, m["name"], "not built for this processor: " + (r.get("why") or "not tried")))
            continue
        if not r.get("loads"):
            w = r.get("why") or "not loaded"
            left.append((mid, m["name"], w if w.startswith("not loaded here") else "does not load in Pung here: " + w))
            continue
        own = os.path.join(pack, "modules", m["install_subdir"], mid)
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
                    if arch == "arm64" and elf_machine(data) is not None:
                        rel = ti.name.split("/", 1)[1]
                        mp = os.path.join(own, rel)
                        if not os.path.isfile(mp) or elf_machine(open(mp, "rb").read(20)) != MACHINE[arch]:
                            why = "%s is not built for this processor" % rel
                            break
                        data = open(mp, "rb").read()
                        ti.size = len(data)
                    tar.addfile(norm(ti), io.BytesIO(data))
                if not why and arch == "arm64":
                    note = ("# This package on an Arm Linux computer\n\nThe module is the one PUNG-BUILD describes: the same source, at "
                            "the same commit. For a 64-bit Arm Linux computer (glibc 2.35 or later) its compiled files were built from "
                            "that source by Pung's Linux build (linux/build-pack.py in https://github.com/rgeissen/push-hack-pung, at "
                            "%s): the recipe beside this note, in an Ubuntu 22.04 builder for the processor, with x86's own compiler "
                            "flags left out. Nothing of the module's source was changed.\n" % commit).encode()
                    ti = tarfile.TarInfo(top + "/PUNG-BUILD-LINUX")
                    ti.size, ti.mode = len(note), 0o644
                    tar.addfile(norm(ti), io.BytesIO(note))
        if why:
            left.append((mid, m["name"], why))
            continue
        data = buf.getvalue()
        asset, data = published.settle(m, data)
        open(os.path.join(out, asset), "wb").write(data)
        e = dict(m)
        e.pop("content", None)
        e["asset"], e["size"], e["sha256"] = asset, len(data), hashlib.sha256(data).hexdigest()
        s = dict(e.get("source") or {})
        if s.get("archive"):
            s["archive"] = SOURCES + "/" + os.path.basename(s["archive"])
        e["source"] = s
        made.append(e)
    doc = dict(cat)
    doc["platform"], doc["modules"], doc["base_url"] = platform, made, ""
    doc["name"] = "Pung's instruments for a Linux computer (%s)" % {"arm64": "Arm", "amd64": "x86-64"}[arch]
    doc["built_from"] = commit
    doc["push_pack"] = cat.get("generated_at", "")
    doc["generated_at"] = datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%S+00:00")
    json.dump(doc, open(os.path.join(out, "catalog.json"), "w"), indent=1)
    with open(os.path.join(out, "REPORT.md"), "w") as f:
        f.write("# Pung's instruments for a Linux computer (%s)\n\n%d of the catalog's %d modules, built from %s.\n\n"
                "## Not in it\n\n| Module | Why |\n|---|---|\n" % (platform, len(made), len(cat["modules"]), commit[:12]))
        for mid, name, why in left:
            f.write("| %s (%s) | %s |\n" % (name, mid, why.replace("|", "/")))
        f.write("\n## In it\n\n%s\n" % ", ".join(e["id"] for e in made))
        # what linux/check-pack.py heard of each (a module silent here is set beside the Push's verdict, which the Mac's
        # check keeps: macos/parity-with-push.py)
        cp = os.path.join(pack, "checked.json")
        if os.path.exists(cp):
            checked = json.load(open(cp))
            mac = {}
            mp = os.path.join(ROOT, "build/macos/pack/checked.json")
            if os.path.exists(mp):
                mac = json.load(open(mp))
            f.write("\n## Played (linux/check-pack.py)\n\n| Module | Here | Said |\n|---|---|---|\n")
            def firmware(e):  # (a module one of whose folders names files it requires: an emulator's firmware)
                return any(isinstance(a, dict) and not a.get("optional") and (any(f.get("required") for f in a.get("files") or [])
                           or a.get("path") == "roms" or "firmware" in (a.get("label") or "").lower() or "rom" in (a.get("label") or "").lower())
                           for a in e.get("assets") or [])
            for e in made:
                c = checked.get(e["id"])
                if not c:
                    verdict = "not played"
                elif not c.get("ok") and firmware(e):
                    verdict = "not heard: its firmware is its player's, and none was given to this check"
                elif c.get("ok"):
                    verdict = "sounds" if "peak" in (c.get("said") or "") else "ok"
                elif "silent as on a Push" in ((mac.get(e["id"]) or {}).get("why") or ""):
                    verdict = "silent, as on a Push"
                else:
                    verdict = "NOT: " + (c.get("why") or "?")
                f.write("| %s | %s | %s |\n" % (e["id"], verdict, (c or {}).get("said", "").replace("|", "/")[:90]))
    print("%d of %d modules -> %s (%d MB)" % (len(made), len(cat["modules"]), os.path.relpath(out, ROOT),
                                             sum(e["size"] for e in made) // (1 << 20)))
    for mid, name, why in left:
        print("  not in it: %-16s %s" % (mid, why[:120]))


if __name__ == "__main__":
    main()
