#!/usr/bin/env python3
"""move/package-pack.py: the instrument catalog of a Move -> build/move/catalog

On a Move the instruments are Schwung's to install, and Pung Sync lists what Schwung has. A Move's own catalog
holds only what Pung itself offers there: an instrument of Pung's own, built for the Move's processor
(move/build-vivace.sh; today Vivace alone). Its row on the Move's Instruments page has Install, and Pung Sync puts
it among Schwung's instruments (src/movemodules.go).

The catalog is made from a pack that names the instrument in the same version (build/catalog, or the release's,
dist/pung/catalog): the entry is that pack's, with the Move's package, its size and its checksum in place of the
Push's, and the source where the release put it (pung.live/sources). The package is the one
move/package-vivace.sh made (the same bytes Schwung's own install takes from the repository's release).

    move/build-vivace.sh && move/check-vivace.sh && move/check-vivace-keys.sh && move/package-vivace.sh
    move/package-pack.py                         -> build/move/catalog/{catalog.json, modules/}
    scripts/publish-catalog.sh --move            signs it and puts it at pung.live/catalog/move-aarch64/
"""
import datetime, hashlib, json, os, shutil, subprocess, sys
HERE = os.path.dirname(os.path.abspath(__file__)); ROOT = os.path.dirname(HERE)
PLATFORM = "move-aarch64"
SOURCES = "https://pung.live/sources"
OUT = os.path.join(ROOT, "build", "move", "catalog")
# what Pung offers on a Move, and where its Move package is
OFFERED = {"vivace": os.path.join(ROOT, "build", "move", "vivace-release")}

def pack_entry(mid, version):
    for p in ("build/catalog/catalog.json", "dist/pung/catalog/catalog.json"):
        try:
            c = json.load(open(os.path.join(ROOT, p)))
        except OSError:
            continue
        for m in c["modules"]:
            if m["id"] == mid and m["version"] == version:
                return c, m
    sys.exit("no pack here names %s %s (the release's, dist/pung/catalog, or build/catalog)" % (mid, version))

def main():
    shutil.rmtree(OUT, ignore_errors=True)
    os.makedirs(os.path.join(OUT, "modules"))
    mods, base = [], None
    for mid, rel in sorted(OFFERED.items()):
        r = json.load(open(os.path.join(rel, "release.json")))
        data = open(os.path.join(rel, "%s-module.tar.gz" % mid), "rb").read()
        if hashlib.sha256(data).hexdigest() != r["sha256"]:
            sys.exit("%s: the package is not the one its release.json names: move/package-vivace.sh" % mid)
        base, m = pack_entry(mid, r["version"])
        e = {k: v for k, v in m.items() if k not in ("content", "ui", "pung_rev")}
        asset = "modules/%s-%s-%s.tar.gz" % (mid, r["version"], PLATFORM)
        open(os.path.join(OUT, asset), "wb").write(data)
        e["asset"], e["size"], e["sha256"] = asset, len(data), r["sha256"]
        s = dict(e.get("source") or {})
        if s.get("archive"):
            s["archive"] = SOURCES + "/" + os.path.basename(s["archive"])
        e["source"] = s
        mods.append(e)
        print("  %-10s %s  %.1f MB  of %s" % (mid, r["version"], len(data) / 1048576, r.get("source_commit", "")[:12]))
    commit = subprocess.run(["git", "-C", ROOT, "rev-parse", "HEAD"], capture_output=True, text=True).stdout.strip()
    doc = {"catalog_version": 1, "name": "Pung's own instruments for a Move", "platform": PLATFORM,
           "generated_at": datetime.datetime.now(datetime.timezone.utc).replace(microsecond=0).isoformat(),
           "base_url": "", "earned": [], "modules": mods, "taxonomy": base.get("taxonomy", {}), "built_from": commit}
    json.dump(doc, open(os.path.join(OUT, "catalog.json"), "w"), indent=1)
    print("catalog: %d instrument(s) for a Move -> %s" % (len(mods), OUT))

if __name__ == "__main__":
    main()
