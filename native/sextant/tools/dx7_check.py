"""dx7_check.py <built dsp>: what a player's .syx bank must do, without any cartridge's sound (each voice is made here).

  - a transposed voice is the voice played at the key it sounds at, keyboard level and rate scaling included (the
    original adds the transpose before anything looks at the key; Sextant scaled by the key pressed until 2026-12-22)
  - 32 packed voices, the same without its frame, a wrong checksum, two banks in one file, a single voice: all read
  - a bank of a four-operator synth: left alone
"""
import json, os, shutil, sys, tempfile, time
from sounds import api, get, new, note, put, ren
import numpy as np


def packed(transpose):
    v = bytearray(128)
    for e in range(6):
        o = e * 17
        v[o:o + 8] = bytes([90, 50, 30, 60, 99, 85, 40, 0])
        v[o + 8:o + 11] = bytes([30, 40, 60])            # break point and a depth on either side of it
        v[o + 11], v[o + 12], v[o + 13] = 0, 5 | 7 << 3, 2 << 2   # rate scaling 5, no detune, some velocity
        v[o + 14], v[o + 15] = (95 if e % 2 else 80), (1 + e % 3) << 1
    v[102:110] = bytes([99] * 4 + [50] * 4)
    v[110], v[111], v[112], v[116], v[117] = 4, 8 | 3, 30, 1, 24 + transpose
    v[118:128] = b"CHECK     "
    return bytes(v)


def device(files):
    d = tempfile.mkdtemp()
    os.mkdir(d + "/banks")
    for n, b in files.items():
        open("%s/banks/%s.syx" % (d, n), "wb").write(b)
    i = new(d)
    time.sleep(0.2)
    shutil.rmtree(d)
    return i


def play(transpose, key):
    i = device({"c": packed(transpose) * 32})
    put(i, "bank", "c"), put(i, "preset", 0)
    note(i, key)
    a = ren(i, 1.0)
    note(i, key, 0)
    a = np.concatenate([a, ren(i, 0.5)])
    api.destroy(i)
    return a


bad = 0
for tr, key in ((-24, 72), (-12, 48), (12, 60), (24, 40)):
    a, b = play(tr, key), play(0, key + tr)
    ok = np.abs(a).max() > 0.002 and np.array_equal(a, b)
    bad += not ok
    print("transpose %+d, key %d: %s" % (tr, key, "as the key it sounds at" if ok else "NOT the same (off by %.4f)" % np.abs(a - b).max()))
body = packed(0) * 32
bank = b"\xf0\x43\x00\x09\x20\x00" + body + bytes([-sum(body) & 127]) + b"\xf7"
one = b"\xf0\x43\x00\x00\x01\x1b" + bytes(155) + b"\x00\xf7"
i = device({"bank": bank, "bare": body, "sum": bank[:-2] + bytes([bank[-2] ^ 1]) + b"\xf7", "two": bank * 2, "one": one,
            "four-op": b"\xf0\x43\x00\x04\x20\x00" + body + b"\x00\xf7"})
got = [n["label"] for n in json.loads(get(i, "bank_list"))][-6:]
api.destroy(i)
ok = got == ["bank", "bare", "one", "sum", "two 1", "two 2"]
bad += not ok
print("files read: %s%s" % (", ".join(map(str, got)), "" if ok else "  NOT as expected"))
sys.exit(1 if bad else 0)
