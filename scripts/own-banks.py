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

    python3 scripts/own-banks.py [modules]   # from build/push-modules/modules (or that folder), into src/own-banks.json

A bank's name is not enough: a player's file may have the name of a shipped one (2026-12-22). So each shipped file is
listed with its checksum, and Pung reads the file (src/origin.go, ownBank); a bank inside the program has none.
"""
import hashlib, json, os, sys
HERE = os.path.dirname(os.path.abspath(__file__)); ROOT = os.path.dirname(HERE)
sys.path.insert(0, HERE); import left_out
MODS = sys.argv[1] if len(sys.argv) > 1 else os.path.join(ROOT, "build", "push-modules", "modules")
CODE = {".so", ".dll", ".dylib", ".clap", ".vst3", ".exe"}
PROBED = {"vivace": ["Factory"], "obxd": ["Factory"],
          "sextant": ["Keys", "Mallets", "Bass", "Pads", "Leads", "Plucks", "Motion"]}  # (sx_factory.h, kFactory)
LIST = os.path.join(ROOT, "src", "own-banks.json")
# what a bank's file has been stays known: an instrument is updated through the catalog, ahead of Pung or behind it
was = json.load(open(LIST, encoding="utf-8")) if os.path.isfile(LIST) else {}
out = {k: {b: list(s) for b, s in v.items()} for k, v in was.items()} if all(isinstance(v, dict) for v in was.values()) else {}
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
        gone = set((left_out.rules(mid) or {}).get("paths", []))
        if any((x.get("path") or "") in gone for x in a):
            out[mid] = {b: [] for b in PROBED.get(mid, [])}  # (Pung hands its banks out no more: they are nobody's to share)
            continue
        folders = [x for x in a if not ({e.lower() for e in x.get("extensions") or []} & CODE)]
        if not folders: continue
        own = out.setdefault(mid, {})
        for b in PROBED.get(mid, []): own.setdefault(b, [])
        for x in folders:
            p = x.get("path") or ""
            if p in ("", "."): continue
            exts = tuple(e.lower() for e in x.get("extensions") or [])
            f = os.path.join(d, mid, p)
            if os.path.isdir(f):
                for n in os.listdir(f):
                    if os.path.isfile(os.path.join(f, n)) and (not exts or n.lower().endswith(exts)):
                        sums = own.setdefault(os.path.splitext(n)[0], [])
                        s = hashlib.sha256(open(os.path.join(f, n), "rb").read()).hexdigest()
                        if s not in sums: sums.append(s)
json.dump(out, open(LIST, "w", encoding="utf-8"), indent=1, sort_keys=True)
print({k: len(v) for k, v in out.items()})
