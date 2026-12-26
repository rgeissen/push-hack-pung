#!/usr/bin/env python3
"""A catalog that says something new says so in its date.

   scripts/catalog-date.py <catalog dir> <address of the one that is out>

A Pung takes pung.live's catalog only where it was made after the one its release came with (generated_at; src/modpack.go,
packNewer). What publish-catalog.sh puts into a catalog after it was made (an instrument's interface, its parameter table, its credits)
changes no date by itself: published on 2026-12-26 so, four new tables reached nobody. So: the same date as the one that is out, and
other content, gets the date of now. Unchanged, or with a later date of its own, it stays as it is; an older one is refused, for it would
take back what is out and no Pung would read it."""
import datetime
import json
import os
import sys
import urllib.error
import urllib.request


def dated(mine, out, now):
    """the date the catalog is to carry, or None: as it is"""
    a, b = mine.get("generated_at", ""), out.get("generated_at", "")
    if {k: v for k, v in mine.items() if k != "generated_at"} == {k: v for k, v in out.items() if k != "generated_at"}:
        return None
    t = datetime.datetime.fromisoformat
    if a and b and t(a) < t(b):
        raise SystemExit("this catalog (%s) is older than the one that is out (%s) and says something else: make it again" % (a, b))
    return now if a == b else None


def main():
    p = os.path.join(sys.argv[1], "catalog.json")
    mine = json.load(open(p))
    # (a name of its own: Cloudflare refuses Python's; past its cache)
    now = datetime.datetime.now(datetime.timezone.utc).replace(microsecond=0)
    ask = urllib.request.Request("%s?date=%d" % (sys.argv[2], now.timestamp()), headers={"User-Agent": "pung-publish"})
    try:
        out = json.load(urllib.request.urlopen(ask, timeout=60))
    except urllib.error.HTTPError as e:
        if e.code != 404:
            raise
        print("date: none is out yet, %s stays" % mine.get("generated_at"))
        return
    new = dated(mine, out, now.isoformat())
    if new:
        mine["generated_at"] = new
        json.dump(mine, open(p, "w"), indent=1)
    print("date: %s%s" % (mine.get("generated_at"), " (it says something new)" if new else ""))


if __name__ == "__main__":
    main()
