#!/usr/bin/env python3
"""credits.py read against author lines in every shape a catalog has them: python3 scripts/credits_test.py"""
import json, os, sys, tempfile
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import credits as C

bad = []
def check(what, got, want):
    if got != want:
        bad.append("%s:\n    got  %r\n    want %r" % (what, got, want))

root = tempfile.mkdtemp()
os.makedirs(root + "/overrides/ours"); open(root + "/overrides/ours/push_ui.js", "w").write("// a screen\n")
os.makedirs(root + "/overrides/theirs"); open(root + "/overrides/theirs/push_ui.js", "w").write("// a screen\n// Interface: Mara Lind\n")
os.makedirs(root + "/scripts"); json.dump({"a": {"github_repo": "rgeissen/Forked", "credit": "refined"}, "b": {"github_repo": "rgeissen/readings"}}, open(root + "/scripts/local-sources.json", "w"))
book = {"people": {"Charles Vestal": ["charlesvestal"]}, "not_people": ["AI"], "lines": {"odd; after the paper": [["odd", "created"], ["Q", "created", "the filter"]]},
        "instruments": {"pinned": {"line": "X", "credits": [["Y", "created"], ["X", "brought"]], "note": "on open code"}},
        "proposed": {"waits": {"line": "X", "credits": [["Z", "created"]], "evidence": "README"}}}
c = C.Credits(root, book)

def roles(line, mid="m", **more):
    e = {"id": mid, "author": line, **more}
    lost = c.apply([e])
    return lost and "unread" or [(k["name"], *k["roles"]) for k in e["credits"]]

for line, want in {
    "X": [("X", "created")],
    "charlesvestal": [("Charles Vestal", "created")],
    "X (port: charlesvestal)": [("X", "created"), ("Charles Vestal", "brought")],
    "X (engine) · port: Y": [("X", "created"), ("Y", "brought")],
    "X (DSP), Charles Vestal (port)": [("X", "created"), ("Charles Vestal", "brought")],
    "X (DSP: Y Z)": [("Y Z", "created"), ("X", "brought")],
    "Work/Core by one/two (port: Y)": [("one", "created"), ("two", "created"), ("Y", "brought")],
    "X (Fork by Y)": [("X", "created"), ("Y", "refined")],
    "AI & X": [("X", "created")],
    "odd; after the paper": [("odd", "created"), ("Q", "created")],
    "X; after the famous drum machine of 1980": "unread",   # never guessed
    "AI": "unread",
    "": "unread",
}.items():
    check(repr(line), roles(line), want)
check("a screen of Pung's", roles("X", "ours"), [("X", "created"), ("rgeissen", "interface")])
check("a screen with its designer's name", roles("X", "theirs"), [("X", "created"), ("Mara Lind", "interface")])
check("a fork that changes the sound", roles("X", source={"repo": "https://github.com/rgeissen/forked"}), [("X", "created"), ("rgeissen", "refined")])
check("a fork that only answers readings", roles("X", source={"repo": "https://github.com/rgeissen/readings"}), [("X", "created")])
check("read by hand", roles("X", "pinned"), [("Y", "created"), ("X", "brought")])
check("read by hand, and its line has changed since", roles("X and W", "pinned"), "unread")
check("a proposal is shown nowhere", roles("X", "waits"), [("X", "created")])
check("the instrument's own word comes first", roles("X", "pinned", credits_said=[{"name": "V", "roles": ["created", "interface"]}]), [("V", "created", "interface")])
check("a role that is none", roles("X", credits_said=[{"name": "V", "roles": ["owner"]}]), "unread")
# the book itself: every role known, every hand reading with a reason
real = json.load(open(C.BOOK))
for k in ("instruments", "proposed"):
    for mid, i in real[k].items():
        check("%s %s" % (k, mid), bool(i.get("line") and i.get("evidence")) and all(r[1] in C.ROLES for r in i["credits"]), True)
print("\n".join(bad) if bad else "credits: all read as they should be")
sys.exit(bool(bad))
