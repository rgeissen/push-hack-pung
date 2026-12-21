#!/usr/bin/env python3
"""Each instrument's parameter table, carried by the instrument catalog.

   scripts/catalog-params.py <catalog dir>      (build/catalog, or build/macos/catalog)

The table (src/paramtable.go) says what every deployment is to know of an instrument's controls: each one's key,
its number in the registry, its name, type, range, unit, options, declared default and what it is in the row. It is
made with the code a deployment builds its own model with, from the probe records the catalog's pictures are drawn
from (make params: build/params/<id>.json). This names each in its instrument's catalog entry by checksum, under the
catalog's signature,

    "params": "<sha256>"

and puts the file at <catalog dir>/params/<sha256>, which publish-catalog.sh sends beside the packages. A Pung reads
its release's copy or fetches it, checked by this checksum, and compares what its own module answers with it
(GET /api/params). It refuses tables older than the probe records they are made from (make params first).
"""
import hashlib
import json
import os
import shutil
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
TABLES = os.path.join(ROOT, "build", "params")
PROBES = os.path.join(ROOT, "scripts", "screens", "probes.json")


def main():
    if len(sys.argv) != 2:
        sys.exit(__doc__)
    cdir = sys.argv[1]
    cpath = os.path.join(cdir, "catalog.json")
    doc = json.load(open(cpath))
    if not os.path.isdir(TABLES) or not os.listdir(TABLES):
        sys.exit("no build/params: make params first")
    made = min(os.path.getmtime(os.path.join(TABLES, f)) for f in os.listdir(TABLES))
    if made < os.path.getmtime(PROBES):
        sys.exit("the parameter tables are older than scripts/screens/probes.json: make params, then run this again")
    out = os.path.join(cdir, "params")
    if os.path.isdir(out):
        shutil.rmtree(out)  # (exactly what this catalog names: nothing left from before)
    os.makedirs(out)
    named, without = 0, []
    for e in doc["modules"]:
        p = os.path.join(TABLES, e["id"] + ".json")
        if not os.path.exists(p):
            e.pop("params", None)
            without.append(e["id"])
            continue
        raw = open(p, "rb").read()
        t = json.loads(raw)
        if t.get("module") != e["id"] or t.get("pung_params") != 1:
            sys.exit("%s: build/params/%s.json is not its table" % (e["id"], e["id"]))
        s = hashlib.sha256(raw).hexdigest()
        open(os.path.join(out, s), "wb").write(raw)
        e["params"] = s
        named += 1
    json.dump(doc, open(cpath, "w"), indent=1)
    print("params: the tables of %d instruments named in %s%s" % (named, cpath,
          "" if not without else "; none for %d (no probe record): %s" % (len(without), ", ".join(sorted(without)))))


if __name__ == "__main__":
    main()
