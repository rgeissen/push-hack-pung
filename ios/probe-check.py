#!/usr/bin/env python3
"""ios/probe-check.py <Pung.app> <probes.json> <version>: the app's instruments whose probe record does not match their
files, on one line (nothing when all match). The same key as core's screenKey on an iPad (src/screen.go, screenKeyPortable):
the version, then each file two levels deep but the libraries, by name and size. Build 5 shipped two stale records
(Magneto, Streamrtsp; 2026-12-20): ios/testflight.sh refuses that now."""
import os, json, sys
def fnv(s):
    h = 0xcbf29ce484222325
    for c in s.encode():
        h ^= c; h = (h * 0x100000001b3) & 0xffffffffffffffff
    return "%x" % h
def key(d, ver):
    parts = [ver + "/p2"]
    def walk(p, rel):
        for n in sorted(os.listdir(p)):
            fp = os.path.join(p, n); r = (rel + "/" + n) if rel else n
            if os.path.isdir(fp):
                if not rel: walk(fp, r)
            elif not r.endswith(".so"):
                parts.append("|%s:%d" % (r, os.path.getsize(fp)))
    walk(d, "")
    return fnv("".join(parts))
app, pj, ver = sys.argv[1:4]
pr = json.load(open(pj)); r = os.path.join(app, "modules"); bad = []
for t in sorted(os.listdir(r)):
    if t == "chain" or not os.path.isdir(os.path.join(r, t)): continue
    for m in sorted(os.listdir(os.path.join(r, t))):
        d = os.path.join(r, t, m)
        if not os.path.isdir(d): continue
        try:
            if json.load(open(os.path.join(d, "module.json"))).get("component_type") == "system": continue   # (the MIDI sink: never probed)
        except (OSError, ValueError): pass
        if m not in pr or pr[m].get("key") != key(d, ver): bad.append(m)
print(" ".join(bad))
