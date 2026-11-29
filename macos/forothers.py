#!/usr/bin/env python3
"""macos/forothers.py <file> ...

A program or library built on this Mac, made fit for other people's Macs, in
place: without the notes a build leaves about the machine it ran on (where its
object files were, the folder it was linked in: the name of this Mac's owner
is in both), then signed again (Apple silicon runs nothing unsigned; ad hoc,
as the linker signs). And checked: for Apple silicon, asking for no newer
macOS than Pung does and for no library that only this Mac has, and naming no
folder of this Mac any more. Says what is wrong with each file and ends with 1.

Used for everything a Mac package carries (macos/package.sh) and for every
compiled file of the Mac's module pack (macos/package-pack.py).
"""
import os, subprocess, sys

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
MIN_OS = (14, 4)
MACHO = (b"\xcf\xfa\xed\xfe", b"\xca\xfe\xba\xbe")


def is_macho(path):
    try:
        return open(path, "rb").read(4) in MACHO
    except OSError:
        return False


def run(*c):
    return subprocess.run(list(c), capture_output=True, text=True)


def check(path):
    """what keeps the file from loading on another Mac ("": nothing)"""
    if "arm64" not in run("lipo", "-archs", path).stdout:
        return "it is not built for Apple silicon"
    own = run("otool", "-D", path).stdout.splitlines()[1:]
    for l in run("otool", "-L", path).stdout.splitlines()[1:]:
        lib = l.strip().split(" (")[0]
        if lib in own:
            continue  # (its own name)
        if not lib.startswith(("/usr/lib/", "/System/Library/", "@loader_path/", "@rpath/", "@executable_path/")):
            return "it needs %s, which only this Mac has" % lib
    lines = run("otool", "-l", path).stdout.splitlines()
    for i, l in enumerate(lines):
        if "LC_BUILD_VERSION" in l:
            for m in lines[i:i + 8]:
                if m.strip().startswith("minos") and tuple(int(x) for x in m.split()[1].split(".")[:2]) > MIN_OS:
                    return "it asks for macOS %s (Pung runs from %d.%d)" % (m.split()[1], *MIN_OS)
    return ""


def for_others(path):
    """path, in place, as it goes to other Macs; returns what is wrong with it ("": nothing)"""
    bad = check(path)
    if bad:
        return bad
    data = open(path, "rb").read()
    go = b"\xff Go buildinf:" in data  # (a Go program keeps its own tables: built with -trimpath, never stripped here)
    lib = "dynamically linked shared library" in run("file", "-b", path).stdout
    steps = [] if go else [["strip", "-S", path]]
    if lib:
        steps.append(["install_name_tool", "-id", os.path.basename(path), path])
    steps.append(["codesign", "--force", "-s", "-", path])
    os.chmod(path, 0o755)
    for c in steps:
        r = run(*c)
        if r.returncode != 0:
            return "%s: %s" % (c[0], ((r.stderr or r.stdout).strip().splitlines() or ["failed"])[-1][:120])
    data = open(path, "rb").read()
    for mark in (ROOT.encode(), os.path.expanduser("~").encode()):
        if mark in data:
            at = data.index(mark)
            return "it still names a folder of the Mac it was built on (%s…): build it with -ffile-prefix-map or -trimpath" % data[at:at + 90].split(b"\0")[0].decode(errors="replace")
    if run("codesign", "-v", path).returncode != 0:
        return "its signature does not hold"
    return ""


if __name__ == "__main__":
    wrong = 0
    for p in sys.argv[1:]:
        if not is_macho(p):
            continue
        bad = for_others(p)
        if bad:
            wrong += 1
            print("%s: %s" % (p, bad), file=sys.stderr)
    sys.exit(1 if wrong else 0)
