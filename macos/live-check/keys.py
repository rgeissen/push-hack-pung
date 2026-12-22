"""keys.py (run by run.sh): the letters of the computer's keyboard in Live, with Pung's panel in the device chain."""
import json, os, sys, time, urllib.request
D, PUNG, LIB = os.environ["LIVE_CHECK_DIR"], os.environ["PUNG_AT"], os.environ["LIVE_LIB"]
bad = 0
import subprocess


def ask(kind, text):
    o = f"{D}/{kind}.out"
    if os.path.exists(o): os.remove(o)
    open(f"{D}/{kind}.new", "w").write(text); os.rename(f"{D}/{kind}.new", f"{D}/{kind}.cmd")
    for _ in range(200):
        if os.path.exists(o): return open(o).read()
        time.sleep(0.05)
    sys.exit(f"FAIL the test Live does not answer ({kind}: {text[:60]})")


def hand(*c): return ask("h", "\n".join(c))
def live(src): return ask("py", src)
def get(p): return json.load(urllib.request.urlopen(PUNG + p, timeout=10))
def devices(): return {d["n"]: d for d in get("/api/devices")["devices"]}
def ok(what, c, more=""):
    global bad
    print(("ok   " if c else "FAIL ") + what + (f"   {more}" if not c else ""), flush=True); bad += not c


def until(f, s=20):
    t = time.time()
    while time.time() - t < s:
        v = f()
        if v: return v
        time.sleep(0.2)


W = int(next(l for l in hand("wins").splitlines() if "'Untitled'" in l).split()[0]) if "'Untitled'" in hand("wins") else sys.exit("FAIL no Set is open:\n" + hand("wins"))
was = set(devices()); live("song.view.selected_track = song.tracks[0]"); hand(f"open {LIB}/OB-Xd.amxd")
n = until(lambda: next(iter(set(devices()) - was), None), 40)
ok("OB-Xd stands in Live, and is this Pung's", n is not None and devices()[n]["module"] == "obxd")
if not n: sys.exit(1)


def web():  # where the panel is, in the window: Chromium's view in the device chain
    for l in hand(f"tree {W}").splitlines():
        if "RenderWidgetHostViewCocoa" in l:
            at, size = l.split()[1:3]; return [int(v) for v in at.split(",") + size.split("x")]


R = until(web, 20); ok("its panel is in the chain, six to one", R and abs(R[2] / R[3] - 6) < 0.1, str(R))
until(lambda: get(f"/api/devices/{n}/window/state").get("watchers"), 20); time.sleep(2)
def click(x, y):  # (on the panel's own grid, 960 x 160 from its upper left corner)
    k = R[2] / 960; px, py = R[0] + x * k, R[1] + R[3] - y * k
    hand(f"activate {W}"); time.sleep(0.2); hand(f"move {W} {px} {py}", f"down {W} {px} {py}"); time.sleep(0.12); hand(f"up {W} {px} {py}"); time.sleep(0.8)


CODE = {"a": 0, "s": 1, "d": 2, "f": 3, "g": 5, "p": 35, "i": 34, "esc": 53, "ret": 36, "space": 49, "": 125}
def key(k, down=True, up=True):
    if down: hand(f"keydown {W} {k} {CODE[k]}"); time.sleep(0.2)
    if up: hand(f"keyup {W} {k} {CODE[k]}"); time.sleep(0.25)
def heard(): return devices()[n]["notes_in"]
def last(): return (devices()[n]["midi_recent"] or [""])[0]
def plays(what, k="a"):
    b = heard(); key(k); ok(what, heard() == b + 1 and last().startswith("80"), f"{b} -> {heard()}, {last()}")
def quiet(what, *ks):
    b = heard(); [key(k) for k in ks]; ok(what, heard() == b, f"{b} -> {heard()}")
def snd(): return get(f"/api/devices/{n}/window/state").get("sounds") or {}


live("t = song.tracks[0]; t.arm = True; t.solo = False"); time.sleep(1)
hand(f"activate {W}"); time.sleep(0.5)
click(480, 90); plays("a letter plays after a click in the panel"); plays("and the next one", "s"); ok("which is a note and not Live's shortcut too (Solo)", "False" in live("print(song.tracks[0].solo)"))
click(949, 152); plays("the next sound, on the panel: played at once", "d")
click(918, 152); ok("the list opens", until(lambda: snd().get("count"), 5), str(snd()))
click(400, 62); ok("a sound is chosen", snd().get("cursor", -1) >= 0 and not snd().get("searching"), str(snd())); plays("and played with the next letter")
c = snd().get("cursor"); key(""); time.sleep(0.4); ok("the arrows still go through the list", snd().get("cursor") == c + 1, f"{c} {snd()}"); plays("and that one is played", "f")
key("g", up=False); click(420, 19); key("g", down=False); ok("a note held as the search opens is let go", last().startswith("80 43"), last()); ok("the field is written into", snd().get("searching"), str(snd()))
quiet("the letters written play nothing", "p", "i"); ok("and are the search's", snd().get("search") == "pi", str(snd())); key("ret"); plays("after Enter they play again")
click(420, 19); key("esc"); ok("Escape leaves it", not snd().get("searching") and not snd().get("search"), str(snd())); plays("and they play")
key("space"); ok("the space bar starts Live", "True" in live("print(song.is_playing); song.stop_playing()"))
ok("no block came late", devices()[n]["late"] == 0, str(devices()[n]["late"]))
if os.environ.get("LIVE_CHECK_SHOT"): subprocess.run(["screencapture", "-x", "-o", f"-l{W}", os.environ["LIVE_CHECK_SHOT"]])
print("all ok" if not bad else f"{bad} failed"); sys.exit(bad > 0)
