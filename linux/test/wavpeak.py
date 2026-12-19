#!/usr/bin/env python3
"""wavpeak.py <file.wav>...: the peak and RMS of each WAV (16- or 24-bit PCM, 32-bit float) and how much of it sounds"""
import struct, sys

def samples(path):
    raw = open(path, "rb").read()
    fmt = data = None
    i = 12
    while i + 8 <= len(raw):
        cid, size = raw[i:i + 4], struct.unpack("<I", raw[i + 4:i + 8])[0]
        if cid == b"fmt ":
            fmt = struct.unpack("<HHIIHH", raw[i + 8:i + 24])
        elif cid == b"data":
            data = raw[i + 8:i + 8 + size]
        i += 8 + size + (size & 1)
    tag, ch, rate, _, _, bits = fmt
    if tag == 0xFFFE:  # (WAVE_FORMAT_EXTENSIBLE: the sub-format's first two bytes say which)
        tag = struct.unpack("<H", raw[raw.index(b"fmt ") + 8 + 24:raw.index(b"fmt ") + 8 + 26])[0]
    if tag == 3 and bits == 32:
        v = struct.unpack("<%df" % (len(data) // 4), data[:len(data) // 4 * 4])
    elif bits == 16:
        v = [x / 32768 for x in struct.unpack("<%dh" % (len(data) // 2), data[:len(data) // 2 * 2])]
    elif bits == 24:
        v = [int.from_bytes(data[k:k + 3], "little", signed=True) / 8388608 for k in range(0, len(data) - 2, 3)]
    else:
        raise SystemExit("%s: %d-bit format %d is not read here" % (path, bits, tag))
    return v, ch, rate

if __name__ == "__main__":
  for p in sys.argv[1:]:
    v, ch, rate = samples(p)
    peak = max((abs(x) for x in v), default=0.0)
    rms = (sum(x * x for x in v) / max(len(v), 1)) ** 0.5
    print("%s: peak %.3f rms %.4f, %.2f s at %d Hz, %d channels" % (p, peak, rms, len(v) / ch / rate, rate, ch))
