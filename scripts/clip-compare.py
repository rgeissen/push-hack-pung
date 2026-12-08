#!/usr/bin/env python3
"""scripts/clip-compare.py <folder of clips> <folder of reference clips> [<folder of the presets>]

Lays two machines' recordings of the same presets side by side: the clips a Pung makes for a listener
(<sha256 of the preset file>.pcm.gz: 16-bit, stereo, 44.1 kHz, levelled; <data>/network/clips, or what
windows/clip-check.py wrote). The same preset file has the same name on every machine, so a clip made by a PC's
build of an instrument is compared with the one the Push's build made (the seeder's are those).

For each pair: how long each sounds, how alike their loudness runs (the correlation of their levels in 50 ms
steps), how alike their colour is (the correlation of their spectra in third octaves, the whole clip), and the
difference of their overall level. A synth with free-running oscillators, noise or random modulation never
gives the same samples twice, on one machine either: what must agree is the shape and the colour.

A pair passes with a level run alike by 0.8 and a colour alike by 0.9, or when both are short percussive
sounds of the same length and colour. It says what failed, and ends 1 if any did. Needs numpy."""
import gzip, json, os, sys
import numpy as np

RATE = 44100


def read(p):
    a = np.frombuffer(gzip.open(p).read(), dtype="<i2").astype(np.float64) / 32768.0
    return a.reshape(-1, 2).mean(axis=1)


def levels(x, step=RATE // 20):
    n = len(x) // step
    return np.sqrt((x[:n * step].reshape(n, step) ** 2).mean(axis=1) + 1e-12)


def colour(x):
    """the clip's spectrum in third octaves from 40 Hz to 16 kHz, in dB"""
    n = 1 << 14
    if len(x) < n:
        x = np.pad(x, (0, n - len(x)))
    win = np.hanning(n)
    acc = np.zeros(n // 2 + 1)
    for i in range(0, len(x) - n + 1, n // 2):
        acc += np.abs(np.fft.rfft(x[i:i + n] * win)) ** 2
    f = np.fft.rfftfreq(n, 1 / RATE)
    edges = 40 * 2 ** (np.arange(0, 27) / 3)
    band = [acc[(f >= lo) & (f < hi)].sum() for lo, hi in zip(edges[:-1], edges[1:])]
    return 10 * np.log10(np.array(band) + 1e-12)


def corr(a, b):
    n = min(len(a), len(b))
    a, b = a[:n], b[:n]
    if a.std() < 1e-9 or b.std() < 1e-9:
        return 1.0 if abs(a.mean() - b.mean()) < 1e-6 else 0.0
    return float(np.corrcoef(a, b)[0, 1])


def sounding(x):
    lv = levels(x)
    on = np.nonzero(lv > lv.max() * 0.03)[0]
    return 0.0 if not len(on) else (on[-1] - on[0] + 1) * 0.05


def main():
    if len(sys.argv) < 3:
        sys.exit(__doc__)
    mine, ref = sys.argv[1], sys.argv[2]
    names = {}
    if len(sys.argv) > 3:
        import hashlib
        for f in os.listdir(sys.argv[3]):
            if f.endswith(".json") and not f.startswith("."):
                names[hashlib.sha256(open(os.path.join(sys.argv[3], f), "rb").read()).hexdigest()] = f[:-5]
    ids = sorted(f[:-7] for f in os.listdir(mine) if f.endswith(".pcm.gz"))
    bad = 0
    print("%-46s %9s %9s %7s %7s %7s" % ("preset", "sounds", "ref", "level", "colour", "dB"))
    for i in ids:
        rp = os.path.join(ref, i + ".pcm.gz")
        label = names.get(i, i[:12])[:46]
        if not os.path.exists(rp):
            print("%-46s no reference clip" % label)
            bad += 1
            continue
        a, b = read(os.path.join(mine, i + ".pcm.gz")), read(rp)
        la, lb = levels(a), levels(b)
        lc, cc = corr(la, lb), corr(colour(a), colour(b))
        db = 20 * np.log10((np.sqrt((a ** 2).mean()) + 1e-9) / (np.sqrt((b ** 2).mean()) + 1e-9))
        sa, sb = sounding(a), sounding(b)
        short = max(sa, sb) < 1.0 and abs(sa - sb) <= 0.15
        ok = cc >= 0.9 and (lc >= 0.8 or short) and abs(len(a) - len(b)) <= RATE // 2 and abs(db) <= 3
        bad += 0 if ok else 1
        print("%-46s %7.2f s %7.2f s %7.2f %7.2f %+6.1f  %s" % (label, len(a) / RATE, len(b) / RATE, lc, cc, db, "" if ok else "DIFFERS"))
    print("\n%d of %d alike" % (len(ids) - bad, len(ids)))
    sys.exit(1 if bad else 0)


if __name__ == "__main__":
    main()
