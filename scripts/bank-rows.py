#!/usr/bin/env python3
"""scripts/bank-rows.py <built module's folder> [...]

A list a player chooses from (a level's items_param: the banks of an instrument) is rows of a number and a label,
[{"index":0,"label":"Factory"}, ...]: any host of the module format names a row by its label and chooses it by its
number. Pung reads plain names too, so an instrument that answered ["Factory", ...] looked right here and showed
"Item 1" everywhere else; all of Pung's own did, until 2026-12-29. This asks a build of each, in a process of its own,
follows the list by the declared keys alone, and fails on any other answer. An emulator is asked where its firmware
is in its folder; without it, it may have no list yet.
"""
import ctypes as C, json, os, subprocess, sys, time


class Api(C.Structure):
    _fields_ = [("v", C.c_uint32), ("create", C.CFUNCTYPE(C.c_void_p, C.c_char_p, C.c_char_p)), ("destroy", C.CFUNCTYPE(None, C.c_void_p)),
                ("midi", C.c_void_p), ("set", C.CFUNCTYPE(None, C.c_void_p, C.c_char_p, C.c_char_p)),
                ("get", C.CFUNCTYPE(C.c_int, C.c_void_p, C.c_char_p, C.c_char_p, C.c_int))]


def ask(folder):
    name = os.path.basename(folder.rstrip("/"))
    lib = C.CDLL(os.path.join(os.path.abspath(folder), "dsp.so"))
    lib.move_plugin_init_v2.restype = C.c_void_p
    api = C.cast(lib.move_plugin_init_v2(None), C.POINTER(Api)).contents
    i = api.create(os.path.abspath(folder).encode(), None)

    def get(k):
        b = C.create_string_buffer(1 << 20)
        n = api.get(i, k.encode(), b, len(b))
        return b.value.decode("utf-8", "replace") if n >= 0 else None

    def put(k, v):
        api.set(i, k.encode(), str(v).encode())

    def till(f, secs):
        end = time.time() + secs
        while time.time() < end and not f():
            time.sleep(0.05)
        return f()

    raw = till(lambda: get("ui_hierarchy"), 5)
    levels = json.loads(raw)["levels"] if raw else {}
    found = 0
    for at, level in levels.items():
        key = level.get("items_param")
        if not key:
            continue
        found += 1
        choose = level.get("select_param")
        rows = json.loads(till(lambda: (get(key) or "[]") != "[]" and get(key), 20) or "[]")
        if not rows:
            print("%-10s %s: no rows (firmware missing?)" % (name, key))
            continue
        for n, r in enumerate(rows):
            assert isinstance(r, dict) and isinstance(r.get("index"), int) and str(r.get("label") or r.get("name") or ""), "%s %s: row %d is %r" % (name, key, n, r)
        assert choose, "%s: level %s has no select_param" % (name, at)
        was = get(choose)
        if was is None:  # (a row to jump by, which answers nothing of itself)
            print("%-10s %s: %d rows" % (name, key, len(rows)))
            continue
        put(choose, rows[-1]["index"])
        assert till(lambda: get(choose) == str(rows[-1]["index"]), 10), "%s: the last row, %r, was chosen and %s says %r" % (name, rows[-1], choose, get(choose))
        put(choose, was)
        print("%-10s %s: %d rows, chosen by their numbers" % (name, key, len(rows)))
    if not found:
        print("%-10s no list to choose from" % name)
    sys.stdout.flush()
    os._exit(0)  # (a module's own threads are not waited for)


if __name__ == "__main__":
    if len(sys.argv) == 3 and sys.argv[1] == "--one":
        ask(sys.argv[2])
    elif len(sys.argv) < 2:
        sys.exit(__doc__)
    bad = 0
    for f in sys.argv[1:]:
        try:
            r = subprocess.run([sys.executable, os.path.abspath(__file__), "--one", f], stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, timeout=90)
            print(r.stdout, end="")
            why = r.stderr.strip().splitlines()[-1:] if r.returncode else None
        except subprocess.TimeoutExpired:
            why = ["no answer in 90 s"]
        if why is not None:
            bad += 1
            print("%-10s FAIL %s" % (os.path.basename(f.rstrip("/")), " ".join(why) or "it crashed"))
    sys.exit(1 if bad else 0)
