#!/usr/bin/env python3
"""scripts/own-banks.py: which banks an instrument ships itself -> src/own-banks.json

Only what was created with the network is shared with other players (src/origin.go). A sound saved from one of an
instrument's banks is made with the network when the bank is the instrument's own, and brought in when the bank is
a file of its player's (a DX7 cartridge in Dexed's banks folder, a .vital bank in Vivace's presets). Only the
instruments that take files of their player's can have such a bank (12 of 136 on 2026-12-13, the emulators aside);
for every other instrument each bank is its own and no list is needed.

An instrument's own banks are: the files its PACKAGE ships in the folders it takes its player's files in (their
names without the ending: Dexed ships 33 cartridges in banks/), and the banks it names with no file of a player's
at all (PROBED below: asked of a fresh build through scripts/render-check.sh '?bank_list' '?bank_name'; a bank that
only holds the player's files, as REX Player's "REX Loops", is not one). Run after the pack changed for one of
these instruments (a new one that takes files, a new shipped bank):

    python3 scripts/own-banks.py        # from build/push-modules/modules, into src/own-banks.json
"""
import json, os, sys
HERE = os.path.dirname(os.path.abspath(__file__)); ROOT = os.path.dirname(HERE)
MODS = os.path.join(ROOT, "build", "push-modules", "modules")
CODE = {".so", ".dll", ".dylib", ".clap", ".vst3", ".exe"}
PROBED = {"vivace": ["Factory"], "obxd": ["Factory"]}
out = {}
for kind in sorted(os.listdir(MODS)):
    d = os.path.join(MODS, kind)
    if not os.path.isdir(d): continue
    for mid in sorted(os.listdir(d)):
        mj = os.path.join(d, mid, "module.json")
        if not os.path.isfile(mj): continue
        m = json.load(open(mj, encoding="utf-8"))
        a = m.get("assets")
        if not a: continue
        a = a if isinstance(a, list) else [a]
        if any((not x.get("optional")) and x.get("files") for x in a): continue      # an emulator: not on the network at all
        folders = [x for x in a if not ({e.lower() for e in x.get("extensions") or []} & CODE)]
        if not folders: continue
        own = set(PROBED.get(mid, []))
        for x in folders:
            p = x.get("path") or ""
            if p in ("", "."): continue
            exts = tuple(e.lower() for e in x.get("extensions") or [])
            f = os.path.join(d, mid, p)
            if os.path.isdir(f):
                for n in os.listdir(f):
                    if os.path.isfile(os.path.join(f, n)) and (not exts or n.lower().endswith(exts)):
                        own.add(os.path.splitext(n)[0])
        out[mid] = sorted(own)
json.dump(out, open(os.path.join(ROOT, "src", "own-banks.json"), "w", encoding="utf-8"), indent=1, sort_keys=True)
print({k: len(v) for k, v in out.items()})
