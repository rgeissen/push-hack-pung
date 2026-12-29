#!/usr/bin/env python3
"""live-words.py [<Live's app or a folder of its library> ...]: Pung's words for sounds are Live's own, letter for letter.

Every tag Pung gives, suggests, keeps or writes is one Live itself uses, with Live's spelling and place (Group|Kind|Finer kind).
This reads what the Lives on this computer tag their own library with (every .xmp in it) and holds the list to it
(src/ableton-tags.json, "vocabulary"), and names Live's words Pung lacks, with how often Live uses each. By hand, on a
computer with Live: skipped where there is none. Exit 1 where a word of Pung's is in no Live here."""
import collections, glob, html, json, os, re, sys

HERE = os.path.dirname(os.path.abspath(__file__))
WHOLE = ("Sounds", "Drums", "Character")  # groups the list has completely; of the others it has what it uses


def words(root):
    c = collections.Counter()
    for d, _, files in os.walk(root):
        for f in files:
            if f.endswith(".xmp"):
                s = open(os.path.join(d, f), encoding="utf8", errors="replace").read()
                c.update(html.unescape(t.strip()) for t in re.findall(r"<rdf:li[^>]*>([^<]*\|[^<]*)</rdf:li>", s))
    return c


def main():
    places = sys.argv[1:] or sorted(glob.glob("/Applications/Ableton Live*.app"))
    t = json.load(open(os.path.join(HERE, "..", "src", "ableton-tags.json"), encoding="utf8"))
    ours, spelt = set(t["vocabulary"]), t["spellings"]
    lives = {os.path.basename(p.rstrip("/")): words(p) for p in places}
    lives = {n: c for n, c in lives.items() if c}
    if not lives:
        print("no Live here: skipped")
        return 0
    bad = 0
    everywhere = sum(lives.values(), collections.Counter())
    for w in sorted(ours):
        if w not in everywhere:
            bad += 1
            print("NOT LIVE'S   %s" % w)
    for w, to in sorted(spelt.items()):
        if to not in ours or everywhere[to] <= everywhere[w]:
            bad += 1
            print("SPELLING     %s (%d) is read as %s (%d)" % (w, everywhere[w], to, everywhere[to]))
    for n, c in lives.items():
        lack = sorted(w for w in ours if w not in c)
        print("%s: %d words in its library, %d of Pung's %d among them%s" % (n, len(c), len(ours) - len(lack), len(ours), "; not there: " + ", ".join(lack) if lack else ""))
        for w, k in sorted(c.items()):
            if w not in ours and w not in spelt and w.split("|")[0] in WHOLE + ("Devices", "Type"):
                print("  Pung lacks %6d  %s" % (k, w))
    for a in sorted(lives):
        for b in sorted(lives):
            if a < b:
                for x, y in ((a, b), (b, a)):
                    only = sorted(w for w in lives[x] if w not in lives[y] and w.split("|")[0] in WHOLE + ("Devices", "Type"))
                    print("only in %s: %s" % (x, ", ".join(only) or "none"))
    print("every word is Live's" if not bad else "%d WRONG" % bad)
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
