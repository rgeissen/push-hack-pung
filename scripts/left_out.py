#!/usr/bin/env python3
"""scripts/left_out.py <module id> <the module's folder>

Takes out of a built module what Pung does not hand out, and puts right what the module then says of itself:
scripts/catalog-policy.json, "leave_out". Sounds whose maker gave nobody leave to pass them on (a synth's factory
cartridges, a compilation of unknown makers) are their player's to bring, as firmware is.

Every build comes through here: gen-recipes.py writes the call's work into the module's recipe (the Push's, a Mac's,
a PC's, a Linux computer's, an iPad's and Android's builds all run that recipe), build-catalog.sh calls it for the
instruments that come inside Pung, and build-catalog.py keeps the same files out of the source archive.
"""
import json
import os
import shutil
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
BANKS = (".syx",)  # no package holds a file of these: a guard for the next one (banks_in)


def rules(mid):
    p = json.load(open(os.path.join(HERE, "catalog-policy.json"), encoding="utf-8")).get("leave_out", {})
    return p.get(mid) if mid != "_doc" else None


def is_out(mid, rel):
    """a file of the module's folder (or, for `source`, of its repository) that is left out"""
    r = rules(mid) or {}
    rel = rel.replace("\\", "/").strip("/")
    return any(rel == p or rel.startswith(p + "/") for p in r.get("paths", []) + r.get("source", []))


def put_right(doc, change):
    """change's values into doc, folder by folder; null takes a key away"""
    for k, v in change.items():
        if v is None:
            doc.pop(k, None)
        elif isinstance(v, dict) and isinstance(doc.get(k), dict):
            put_right(doc[k], v)
        else:
            doc[k] = v
    return doc


def module_json(mid, doc):
    return put_right(doc, (rules(mid) or {}).get("module_json", {}))


def help_json(mid, doc):
    said = (rules(mid) or {}).get("help", {})

    def walk(x):
        if x.get("title") in said and "lines" in x:
            x["lines"] = said.pop(x["title"])
        x["children"] = [walk(c) for c in x["children"]] if "children" in x else []
        if not x["children"]:
            x.pop("children")
        return x
    doc = walk(doc)
    if said:
        sys.exit("%s: its help has no page %s any more (catalog-policy.json, leave_out)" % (mid, ", ".join(said)))
    return doc


def apply(mid, folder):
    r = rules(mid)
    if not r:
        return
    for p in r.get("paths", []):
        shutil.rmtree(os.path.join(folder, p), ignore_errors=True)
    for name, f in (("module.json", module_json), ("help.json", help_json)):
        path = os.path.join(folder, name)
        if os.path.isfile(path) and r.get("module_json" if name == "module.json" else "help"):
            doc = f(mid, json.load(open(path, encoding="utf-8")))
            json.dump(doc, open(path, "w", encoding="utf-8"), ensure_ascii=False, indent=2)


def banks_in(names):
    return [n for n in names if n.lower().endswith(BANKS)]


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    apply(sys.argv[1], sys.argv[2])
