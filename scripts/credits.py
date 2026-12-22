#!/usr/bin/env python3
"""credits.py: who made each instrument, and in which role. The one place that decides it.

   scripts/credits.py <catalog dir>            write every instrument's credits into its catalog.json
   scripts/credits.py --check <catalog dir>    the same reading, nothing written: what cannot be read is said (exit 1)
   scripts/credits.py --report <catalog dir>   the index as a page to read: by maker, and what waits for a yes
   scripts/credits.py --index <catalog dir>    write src/credits-index.json: the same credits, built into Pung, for one
                                               that reads no catalog (an iPad, an Android device, no network)
   scripts/credits.py --confirm <id> [...]     a proposed credit (scripts/credits.json, "proposed") is taken

A catalog names an instrument's makers in one line written by hand ("X (port: Y)", "X · port: Y", "X; after Z").
Every page used to read that line its own way. It is read here, once, into

    "credits": [{"name": "Emilie Gillet", "roles": ["created"]},
                {"name": "Charles Vestal", "roles": ["brought"]},
                {"name": "rgeissen", "roles": ["interface"]}]

in the instrument's catalog entry, under the catalog's signature, and everything that names a maker takes it from
there: Pung (src/credits.go), its page (src/web/modules.js) and pung.live (site/build.py, account/reserved.py).
"author" stays in the entry as its maker wrote it, for a Pung from before.

The roles, none above another; one person may have several:
   created    the engine or the design it stands on
   brought    ported it to the module format
   refined    changed how it sounds or plays
   interface  designed its screens (front panel, pages, web interface)

Where they come from, the first that answers:
   1. the instrument's own word: "credits" in its module.json, in the form above
   2. credits.json "instruments" (read by hand, with the evidence), then "lines" (an author line read by hand)
   3. the author line, by the shapes it comes in. A new maker needs no entry anywhere; a line that cannot be read
      stops the build and is never guessed.
and always added:
   interface  whoever drew overrides/<id>/push_ui.js or native/<id>/push_ui.js: the name in its "// Interface: X" line,
              Pung's own maker where it has none
   refined    a fork in local-sources.json marked "credit": "refined" (a fork that only answers readings for the
              screen's live pictures is not marked: that is interface work)

Building and packaging an instrument is no role. Credit is not a licence: who holds the rights is the licence's.
"""
import json
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
ROLES = ("created", "brought", "refined", "interface")
BOOK = os.path.join(ROOT, "scripts", "credits.json")
OURS = "rgeissen"  # who draws the screens Pung ships


class Unread(Exception):
    """an author line this file does not understand"""


def norm(s):
    return re.sub(r"[\W_]", "", (s or "").lower())


class Credits:
    def __init__(self, root=ROOT, book=None):
        self.root = root
        self.book = book if book is not None else json.load(open(os.path.join(root, "scripts", "credits.json")))
        self.spelling = {}
        for name, aliases in self.book.get("people", {}).items():
            for a in [name] + aliases:
                self.spelling[norm(a)] = name
        self.not_people = {norm(x) for x in self.book.get("not_people", [])}
        try:
            sources = json.load(open(os.path.join(root, "scripts", "local-sources.json")))
        except OSError:
            sources = {}
        self.refined = {s["github_repo"].lower() for s in sources.values() if s.get("credit") == "refined"}

    def person(self, s):
        """one spelling for each maker"""
        return self.spelling.get(norm(s), s.strip())

    def names(self, chunk):
        """the makers a piece of an author line names; Unread where a part of it is no name"""
        out = []
        chunk = re.sub(r"\([^)]*\)", "", chunk)  # ("(Vital DSP)", "(GPL-3.0)": what of it is theirs)
        # ("Dexed/MSFA by google/asb2m10": what stands before "by" is the work, not a maker)
        parts = [re.sub(r"^[\w /.+-]+? by ", "", p.strip()) for p in re.split(r"[,·;]", chunk)]
        for piece in (x.strip() for p in parts for x in re.split(r"[/&]", p)):
            k = norm(piece)
            if not k or k in self.not_people:
                continue
            if k not in self.spelling:
                words = piece.split()
                if len(words) > 4 or re.search(r"(?i)\b(after|from|on|the|with|based|port|fork|code)\b", piece) or not re.match(r"^\w[\w.' -]*$", piece):
                    raise Unread(piece)
            out.append(self.person(piece))
        return out

    def read_line(self, line):
        """[(name, role, of)] of an author line, by the shapes it comes in"""
        if not (line or "").strip():
            raise Unread("no author")
        out, rest = [], line

        def take(pattern, role):
            nonlocal rest
            m = re.search(pattern, rest, re.I)
            if m:
                out.extend((n, role, "") for n in self.names(m.group(1)))
                rest = rest[:m.start()] + " " + rest[m.end():]
            return bool(m)

        take(r"\((?:port|ported by|Pung module|Pung instrument):\s*([^)]+)\)", "brought")
        take(r"[·,;]\s*port:\s*(.+)$", "brought")
        take(r"[·,;]\s*([^·,;()]+?)\s*\(port\)", "brought")
        take(r"\(fork by ([^)]+)\)", "refined")
        dsp = take(r"\(DSP:\s*([^)]+)\)", "created")  # ("Andre Louis (DSP: Martin Eastwood)")
        out.extend((n, "brought" if dsp else "created", "") for n in self.names(rest))
        if not out:
            raise Unread(line)
        return out

    def interface(self, mid):
        """who drew its screen file, or nothing"""
        for p in (os.path.join(self.root, "overrides", mid, "push_ui.js"), os.path.join(self.root, "native", mid, "push_ui.js")):
            if os.path.exists(p):
                m = re.search(r"(?m)^//\s*Interface:\s*(.+?)\s*$", open(p, encoding="utf-8").read(4096))
                return self.names(m.group(1)) if m else [OURS]
        return []

    def said(self, rows):
        """credits as an instrument's own module.json says them"""
        out = []
        for r in rows:
            if not isinstance(r, dict) or not str(r.get("name", "")).strip() or not r.get("roles") or set(r["roles"]) - set(ROLES):
                raise Unread('module.json "credits" wants [{"name": "X", "roles": [%s]}]' % ", ".join('"%s"' % x for x in ROLES))
            out += [(self.person(r["name"]), role, str(r.get("of", ""))) for role in r["roles"]]
        return out

    def of(self, e):
        """(credits, note) of one catalog entry"""
        mid, line, note = e["id"], e.get("author") or "", ""
        hand = self.book.get("instruments", {}).get(mid)
        if e.get("credits_said"):
            rows = self.said(e["credits_said"])
        elif hand:
            if hand["line"] != line:
                raise Unread("its author line is %r now; credits.json was read from %r: read it again" % (line, hand["line"]))
            rows = [tuple(c) + ("",) * (3 - len(c)) for c in hand["credits"]]
            note = hand.get("note", "")
        elif line in self.book.get("lines", {}):
            rows = [tuple(c) + ("",) * (3 - len(c)) for c in self.book["lines"][line]]
        else:
            rows = self.read_line(line)
        repo = re.sub(r"^https?://github\.com/", "", (e.get("source") or {}).get("repo") or "").lower()
        if repo in self.refined:
            rows.append((OURS, "refined", ""))
        rows += [(n, "interface", "") for n in self.interface(mid)]
        got = {}
        for name, role, what in sorted(rows, key=lambda r: ROLES.index(r[1])):
            c = got.setdefault(self.person(name), {"name": self.person(name), "roles": []})
            if role not in c["roles"]:
                c["roles"].append(role)
            if what:
                c["of"] = what
        return list(got.values()), note

    def apply(self, entries):
        """writes the credits into the entries; returns what could not be read"""
        lost = []
        for e in entries:
            try:
                e["credits"], note = self.of(e)
            except Unread as why:
                lost.append("%s: %r: %s" % (e["id"], e.get("author") or "", why))
                continue
            e.pop("credit_note", None)
            if note:
                e["credit_note"] = note
        return lost

    def everybody(self):
        """every maker a catalog-independent reading knows (the names kept back: site/account/reserved.py)"""
        out = {OURS, *self.book.get("people", {})}
        for rows in list(self.book.get("lines", {}).values()) + [i["credits"] for k in ("instruments", "proposed") for i in self.book.get(k, {}).values()]:
            out.update(self.person(r[0]) for r in rows)
        return out


def report(c, entries):
    by = {}
    for e in entries:
        for k in e["credits"]:
            for role in k["roles"]:
                by.setdefault(k["name"], {}).setdefault(role, []).append(e.get("name") or e["id"])
    out = ["# Who made what", "", "%d instruments, %d makers." % (len(entries), len(by)), ""]
    for name in sorted(by, key=str.lower):
        out.append("**%s**: %s" % (name, "; ".join("%s %s" % (r, ", ".join(sorted(by[name][r], key=str.lower))) for r in ROLES if r in by[name])))
        out.append("")
    wait = c.book.get("proposed", {})
    if wait:
        out += ["## Waiting for a yes (scripts/credits.py --confirm <id>)", "", "| Instrument | Credit | Its own words |", "|---|---|---|"]
        for mid, p in sorted(wait.items()):
            out.append("| %s | %s | %s |" % (mid, "; ".join("%s %s%s" % (r[0], r[1], " (%s)" % r[2] if len(r) > 2 and r[2] else "") for r in p["credits"]), p["evidence"].replace("|", "\\|")))
    return "\n".join(out) + "\n"


INDEX = os.path.join(ROOT, "src", "credits-index.json")


def carried(c, entries):
    """what a Pung may have beside its catalog: the three it always has, and an instrument of its own that no catalog
    carries yet"""
    have, out = {e["id"] for e in entries}, []
    for mid, b in c.book.get("builtin", {}).items():
        if mid not in have:
            out.append({"id": mid, "name": b["name"], "component_type": b["component_type"], "license": {"spdx": b["license"]},
                        "credits": [{"name": n, "roles": [r]} for n, r in b["credits"]]})
    for mid in sorted(os.listdir(os.path.join(c.root, "native"))):
        p = os.path.join(c.root, "native", mid, "module.json")
        if mid in have or not os.path.exists(p):
            continue
        m = json.load(open(p))
        e = {"id": mid, "name": m.get("name"), "component_type": (m.get("capabilities") or {}).get("component_type", ""),
             "author": m.get("author"), "license": {"spdx": m.get("license", "")}}
        if m.get("credits"):
            e["credits_said"] = m["credits"]
        lost = c.apply([e])
        if lost:
            raise Unread(lost[0])
        out.append(e)
    return out


def index_of(entries, c=None):
    """what Pung carries of the credits (src/credits.go): one line an instrument, so a change reads as one"""
    rows, public = [], {e["id"] for e in entries}
    for e in sorted(entries + carried(c or Credits(), entries), key=lambda e: e["id"]):
        row = {"id": e["id"], "name": e.get("name") or e["id"], "component_type": e.get("component_type", ""), "author": e.get("author") or "",
               "license": (e.get("license") or {}).get("spdx", ""), "credits": e["credits"]}
        if e.get("credit_note"):
            row["credit_note"] = e["credit_note"]
        if e["id"] in public:
            row["page"] = True  # (it has a page on pung.live, with its licence and its source code)
        rows.append("  " + json.dumps(row, ensure_ascii=False))
    return '{\n "about": "Written by scripts/credits.py --index from the catalog: never by hand.",\n "instruments": [\n' + ",\n".join(rows) + "\n ]\n}\n"


def confirm(ids):
    book = json.load(open(BOOK))
    for mid in ids:
        if mid not in book.get("proposed", {}):
            sys.exit("nothing is proposed for %s" % mid)
        book.setdefault("instruments", {})[mid] = book["proposed"].pop(mid)
    with open(BOOK, "w") as f:
        json.dump(book, f, indent=1, ensure_ascii=False)
        f.write("\n")
    print("taken: " + " ".join(ids))


def main():
    args = sys.argv[1:]
    if args[:1] == ["--confirm"] and len(args) > 1:
        return confirm(args[1:])
    mode = args.pop(0) if args and args[0] in ("--check", "--report", "--index") else ""
    if len(args) != 1 or args[0].startswith("-"):
        sys.exit(__doc__)
    path = os.path.join(args[0], "catalog.json")
    doc, c = json.load(open(path)), Credits()
    lost = c.apply(doc["modules"])
    if lost:
        sys.exit("credits that cannot be read (scripts/credits.json: \"lines\" or \"instruments\"):\n  " + "\n  ".join(lost))
    if mode == "--report":
        return print(report(c, doc["modules"]), end="")
    want = index_of(doc["modules"], c)
    if mode == "--index":
        open(INDEX, "w", encoding="utf-8").write(want)
    elif mode == "--check" and (not os.path.exists(INDEX) or open(INDEX, encoding="utf-8").read() != want):
        sys.exit("src/credits-index.json, the credits Pung carries itself, is not this catalog's: scripts/credits.py --index %s, and commit it" % args[0])
    n = len({k["name"] for e in doc["modules"] for k in e["credits"]})
    if not mode:
        tmp = path + ".new"
        json.dump(doc, open(tmp, "w"), indent=1)
        os.replace(tmp, path)
    print("credits: %d instruments, %d makers%s" % (len(doc["modules"]), n, {"": ", written to " + path, "--index": ", written to src/credits-index.json"}.get(mode, "")))


if __name__ == "__main__":
    main()
