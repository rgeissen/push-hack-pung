#!/usr/bin/env python3
"""scripts/app-licences.py <an app's shipped folder> [catalog dir]: the licences go with what the app carries.

An app (the iPad's, Android's) carries its instruments as they were built, without their packages. A package holds each
instrument's licence texts (LICENSES/) and where its source code is (PUNG-BUILD/SOURCE.json); both are put into the
instrument's folder here, and Pung's own licence, those of what it is built on and their texts into <folder>/licences.
An instrument left without any licence text stops the build. ios/embed-instruments.sh and android/embed.py run it."""
import glob, json, os, shutil, sys, tarfile

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
WORDS = ("licen", "copying", "notice")


def main():
    app, cat = os.path.abspath(sys.argv[1]), os.path.abspath(sys.argv[2] if len(sys.argv) > 2 else os.path.join(ROOT, "build", "catalog"))
    packs = {e["id"]: os.path.join(cat, e["asset"]) for e in json.load(open(os.path.join(cat, "catalog.json")))["modules"]}
    bare, given = [], 0
    for mj in sorted(glob.glob(os.path.join(app, "modules", "*", "*", "module.json"))):
        d = os.path.dirname(mj)
        mid = os.path.basename(d)
        if json.load(open(mj)).get("component_type") == "system":
            continue
        if mid in packs:
            with tarfile.open(packs[mid]) as t:
                for m in t.getmembers():
                    parts = m.name.split("/")
                    if m.isfile() and len(parts) == 3 and (parts[1] == "LICENSES" or parts[1:] == ["PUNG-BUILD", "SOURCE.json"]) and ".." not in parts:
                        to = os.path.join(d, parts[1], parts[2])
                        os.makedirs(os.path.dirname(to), exist_ok=True)
                        if os.path.lexists(to):
                            os.remove(to)
                        open(to, "wb").write(t.extractfile(m).read())
                        given += 1
        if not any(any(w in n.lower() for w in WORDS) for n in os.listdir(d)):
            bare.append(mid)
    # (Schwung's own three, which every Pung has: their licence is Schwung's, in Pung's licences below)
    bare = [m for m in bare if m not in ("arp", "chord", "freeverb")]
    if bare:
        sys.exit("instruments without a licence text: " + ", ".join(bare))
    to = os.path.join(app, "licences")
    shutil.rmtree(to, ignore_errors=True)
    shutil.copytree(os.path.join(ROOT, "licenses"), to)
    for f in ("LICENSE", "THIRD_PARTY_LICENSES.md"):
        shutil.copy2(os.path.join(ROOT, f), to)
    print("licences: %d texts and source notes from the instruments' packages, and Pung's own" % given)


main()
