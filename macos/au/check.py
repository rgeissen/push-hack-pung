#!/usr/bin/env python3
"""macos/au/check.py [name ...]

Every Audio Unit of Pung's that this Mac lists (or the ones named), through
the two things that stand in for Logic and GarageBand here: Apple's own
validator (auval, which those hosts run on a unit before they offer it) and
Pung's host test (build/macos/auplay: sound or notes, and a control that
comes back with the unit's state). Each unit is a device in the Pung whose
plugin its component names, so that Pung must be running.

Ends with 1 when a unit fails either.
"""
import os, re, subprocess, sys, time

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
AUPLAY = os.path.join(ROOT, "build/macos/auplay")


# silent in a host test by its own design, and held by its state alone here: it plays its tune only while
# the host's transport runs (CLAUDE.md, the pack update of 2026-12-02), and auplay runs none
NEEDS_TRANSPORT = {"TinySID"}

# an emulator whose state is read back only once its firmware has started (the state was always kept: read at 1.5 s
# JE-8086 still answered its defaults, at 6 s the state's value; found 2026-12-15)
SETTLE_MS = {"JE-8086": 9000}


def units():
    out = subprocess.run(["auval", "-a"], capture_output=True, text=True).stdout
    return [(m.group(1), m.group(2), m.group(3)) for m in re.finditer(r"^(au\w\w) (\S{4}) Pung\s+-\s+Pung: (.+)$", out, re.M)]


def main():
    only = [a.lower() for a in sys.argv[1:]]
    found = [u for u in units() if not only or u[2].lower() in only]
    if not found:
        sys.exit("this Mac lists no Audio Unit of Pung's" + (" by that name" if only else ""))
    bad = 0
    for typ, code, name in sorted(found, key=lambda u: u[2]):
        t = time.time()
        v = subprocess.run(["auval", "-v", typ, code, "Pung"], capture_output=True, text=True)
        valid = v.returncode == 0 and "AU VALIDATION SUCCEEDED" in v.stdout
        env = dict(os.environ, AUPLAY_SETTLE_MS=str(SETTLE_MS.get(name, 1500)))
        p = subprocess.run([AUPLAY, typ, code, "Pung", "300"], capture_output=True, text=True, env=env)
        said = [l.split(": ", 1)[1] for l in p.stdout.splitlines() if ": " in l]
        ok = valid and (p.returncode == 0 or (p.returncode == 3 and name in NEEDS_TRANSPORT and any("kept" in x and "NOT" not in x for x in said)))
        bad += not ok
        print("%-4s %s %s  %-22s %s; %s  (%.0f s)" % ("ok" if ok else "FAIL", typ, code, name, "validated" if valid else "NOT validated",
                                                     "; ".join(said[1:]) or (p.stderr.strip() or "nothing said"), time.time() - t))
        if not valid:
            print("     " + "\n     ".join(l for l in v.stdout.splitlines() if re.search(r"FAIL|ERROR|FATAL", l))[:600])
    print("%d of %d Audio Units hold" % (len(found) - bad, len(found)))
    sys.exit(1 if bad else 0)


if __name__ == "__main__":
    main()
