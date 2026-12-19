#!/usr/bin/env python3
"""pitch.py <file.wav> [expected Hz]: the fundamental of the steady middle of a render (autocorrelation, no numpy), and
how far it is from what was expected, in cents: a plugin that renders at one rate and is played at another is off by
a constant interval (44100 played at 48000: +147 cents)"""
import math, struct, sys
sys.path.insert(0, __import__("os").path.dirname(__file__))
from wavpeak import samples  # noqa: E402

v, ch, rate = samples(sys.argv[1])
mono = [sum(v[i:i + ch]) / ch for i in range(0, len(v) - ch + 1, ch)]
mid = mono[len(mono) // 4: len(mono) // 4 + 8192]
mean = sum(mid) / len(mid)
mid = [x - mean for x in mid]
best, lag = -1.0, 0
for L in range(int(rate / 2000), int(rate / 50)):
    c = sum(mid[i] * mid[i + L] for i in range(0, len(mid) - L, 2))
    if c > best:
        best, lag = c, L
f = rate / lag
print("fundamental %.1f Hz at %d Hz" % (f, rate), end="")
if len(sys.argv) > 2:
    print(", %+.0f cents from %s Hz" % (1200 * math.log2(f / float(sys.argv[2])), sys.argv[2]))
else:
    print()
