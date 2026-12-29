#!/usr/bin/env python3
"""scripts/strip-fonts.py: src/stripfont/, the faces the Push's own drawing of the new look is written in (src/striprast.go).

The same faces a window has (src/web/fonts, each under the OFL: NOTICE.txt there), made plain for Go, which reads neither WOFF2 nor a
variable font: IBM Plex Mono 500, and Plus Jakarta Sans at the weights Pung writes in, with the letters Pung writes. Run it after a
change to those files (pip install fonttools brotli)."""
import os

from fontTools import subset
from fontTools.ttLib import TTFont
from fontTools.varLib import instancer

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SRC, OUT = (os.path.join(ROOT, "src", d) for d in ("web/fonts", "stripfont"))
LETTERS = list(range(32, 127)) + [0xB0, 0xB1, 0xB7, 0xD7, 0x2013, 0x2026, 0x2039, 0x203A, 0x201C, 0x201D, 0x2019]
WANT = [("mono-500", "ibm-plex-mono-500-latin.woff2", None)] + [
    ("sans-%d" % w, "plus-jakarta-sans-400-700-latin.woff2", w) for w in (600, 700)]
os.makedirs(OUT, exist_ok=True)
for name, src, weight in WANT:
    f = TTFont(os.path.join(SRC, src))
    if weight:
        f = instancer.instantiateVariableFont(f, {"wght": weight})
    o = subset.Options()
    o.layout_features, o.hinting, o.notdef_outline, o.name_IDs = [], False, True, [0, 1, 2, 13, 14]
    s = subset.Subsetter(o)
    s.populate(unicodes=LETTERS)
    s.subset(f)
    f.flavor = None
    p = os.path.join(OUT, name + ".ttf")
    f.save(p)
    print("%s %d bytes, %d letters" % (name, os.path.getsize(p), len(f.getBestCmap())))
