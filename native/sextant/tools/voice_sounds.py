#!/usr/bin/env python3
"""Voices Sextant's own sounds (dsp/sx_factory.h) by measurement: how much of a note's first half second lies above
1 kHz (TARGET, by moving the modulators' levels) and how loud a chord is (by the volume). Rewrites the file; build
again after it. voice_sounds.py <a built dsp for this machine> [--write] [--volumes: leave the modulators]"""
import json, re, sys, os
import numpy as np
sys.path.insert(0, os.path.dirname(__file__)); LIB = sys.argv[1]
from sounds import new, get, put, ren, note, api
F = os.path.join(os.path.dirname(__file__), '../dsp/sx_factory.h')
TARGET = {'Tine Morning': -15, 'Reed Room': -12, 'Glass Grand': -14, 'Clavichord': -7, 'Night Suitcase': -19, 'Kalimba Dust': -13, 'Marimba Oak': -19, 'Vibes at Nine': -19,
          'Music Box': -7, 'Solid Ground': -18, 'Wood and Wire': -18, 'Rubber Mile': -22, 'Growl Engine': -12, 'Acid Ratio': -13, 'Silver Strings': -10, 'Choir of Six': -13,
          'Warm Circuit': -18, 'Slow Horizon': -17, 'Ratio Pluck': -11, 'Nylon Thread': -14, 'Koto Stone': -11, 'Sequence Six': -12, 'Harp of Light': -14, 'Metal Breath': -9}
core = open(os.path.join(os.path.dirname(__file__), '../dsp/sx_core.h')).read()
ALG = [[int(x, 16) for x in m.split(',')] for m in re.findall(r'\{((?:0x[0-9a-f]{2}, ?){5}0x[0-9a-f]{2})\}', core)]
assert len(ALG) == 32
def kweight(m):  # BS.1770's two filters, as a curve over the spectrum
    X = np.fft.rfft(m); f = np.fft.rfftfreq(len(m), 1 / 44100); w = np.ones_like(f)
    w = 1 / np.sqrt(1 + (38 / np.maximum(f, 1)) ** 4) * (1 + 0.585 / (1 + (1500 / np.maximum(f, 1)) ** 4))
    return np.fft.irfft(X * w, len(m))
def measure(b, p, bank, bright=None):
    i = new(); put(i, 'bank_select', b); put(i, 'preset', p)
    if bright is not None: put(i, 'brightness', bright)
    for n in ([36] if bank == 'Bass' else [72] if bank == 'Leads' else [48, 55, 60, 64]): note(i, n)
    x = ren(i, 4 if bank in ('Pads', 'Motion') else 1.5); alg, vol = int(get(i, 'algorithm')), float(get(i, 'volume')); api.destroy(i)
    m = x.mean(1); h = m[-44100:] if bank in ('Pads', 'Motion') else m[:22050]; A = np.abs(np.fft.rfft(h * np.hanning(len(h)))) ** 2; f = np.fft.rfftfreq(len(h), 1 / 44100)
    hf = 10 * np.log10(A[f > 1000].sum() / A.sum())
    k = [kweight(x[:, c]) for c in (0, 1)]; e = np.convolve(k[0] ** 2 + k[1] ** 2, np.ones(17640) / 17640, 'valid'); return hf, 10 * np.log10(e.max()) - 0.69, np.abs(x).max(), alg, vol
def voice(job):
    b, p, bank, name = job
    hf, lufs, pk, alg, vol = measure(b, p, bank); d = 0
    if '--volumes' not in sys.argv and name in TARGET and abs(hf - TARGET[name]) > 1:
        lo, hi = -30., 30.
        for _ in range(7):
            mid = (lo + hi) / 2
            if measure(b, p, bank, mid)[0] < TARGET[name]: lo = mid
            else: hi = mid
        d = round((lo + hi) / 2 * 0.48)
    gain = 10 ** (((-19 if bank in ('Keys', 'Mallets', 'Plucks') else -18) - lufs) / 20)
    gain = min(gain, 0.8 / pk) # (a peak the output stage has bent already says too little: run it twice)
    return bank, name, hf, d, lufs, pk, alg, vol, min(200, max(20, round(vol * gain)))
if __name__ == '__main__':
    from concurrent.futures import ProcessPoolExecutor
    src = open(F).read(); i = new(); jobs = []
    for b, bank in enumerate(r['label'] for r in json.loads(get(i, 'bank_list'))):
        put(i, 'bank_select', b); jobs += [(b, p, bank, n) for p, n in enumerate(json.loads(get(i, 'preset_names')))]
    with ProcessPoolExecutor(5) as ex:
        for bank, name, hf, d, lufs, pk, alg, vol, v in ex.map(voice, jobs):
            print(f'{bank:8}{name:18} >1k {hf:6.1f} (modulators {d:+d})  loud {lufs:6.1f}  peak {pk:.2f}  volume {vol:.0f} -> {v}')
            line = re.search(r'^"' + re.escape(name) + r'\|.*",$', src, re.M).group(0); out = re.sub(r' volume=\d+', '', line)
            for o in range(1, 7):
                if (ALG[alg - 1][6 - o] & 7) != 4: out = re.sub(rf'( o{o}=)(\d+)', lambda m: m.group(1) + str(max(1, min(99, int(m.group(2)) + d))), out)
            src = src.replace(line, out[:-2] + f' volume={v}",')
    if '--write' in sys.argv: open(F, 'w').write(src)
