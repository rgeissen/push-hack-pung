#!/usr/bin/env python3
"""ios/synccheck.py <App Group folder> <stage folder> [--wait-join]: the outside half of ios/run-synctest.sh.

While the UI test keeps the app open (it waits for <stage>/ipad-sync-done), this checks against the stage
(site/tests/stage) that Pung Sync on the iPad holds (core: docs/PUNG-IOS.md, 5a):
  1. Bo's account has the iPad, of its own kind, and what it said of itself (its standing question): its version,
     what it carries, and Bo's Mac Pungs as the ones it is in step with;
  2. a preset made on Bo's Mac Pung a1 arrives in the iPad's library (the App Group: what the app and the plugin share);
  3. a preset put in the iPad's library arrives on a1;
  4. a rack kept on a1 arrives in the iPad's library, where the plugin offers it as a preset;
  5. a rack saved on the iPad with the Rack's Save (the UI test) arrives on a1, whole, and opens in a1's Rack with Braids;
  6. an edit made on the iPad replaces the Mac's copy, and an edit made on the Mac after it replaces the iPad's;
  7. a preset deleted on the iPad stays away there, and the Mac keeps its copy (a peer never removes);
  8. a preset and a stack another player (Mara, m1) shares are taken in on the iPad through its own Presets and Stacks
     pages (the UI test), and are then in the iPad's library and on Bo's Mac Pung;
  9. an instrument's own files (samples): said, not checked - an iPad keeps an instrument's folders inside the app,
     which a real iPad does not let be written (docs/PUNG-IOS.md, "Samples on an iPad").
It tells the UI test it may end (the marker file), and exits 0 when everything held.
"""
import json, os, socket, subprocess, sys, time, urllib.request

G, ST = sys.argv[1], sys.argv[2]
ACC, SITE = "http://127.0.0.1:7783", "http://127.0.0.1:7784"
DONE = os.path.join(ST, "ipad-sync-done")
results = []
STAGE = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "site", "tests", "stage")
M1, A1, A2 = 7767, 7761, 7764


def pung(port, path, body=None):
    """a call to one of the stage's Mac Pungs (their page's own calls)"""
    req = urllib.request.Request("http://127.0.0.1:%d%s" % (port, path), data=None if body is None else json.dumps(body).encode(),
                                 headers={"Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(req, timeout=60) as r:
            return json.loads(r.read() or b"{}")
    except urllib.error.HTTPError as e:
        return {"ok": False, "code": e.code, "error": e.read().decode(errors="replace")[:200]}
    except Exception as e:
        return {"ok": False, "error": str(e)}


def say(ok, what):
    results.append(ok)
    print(("HELD  " if ok else "FAILED ") + what, flush=True)


def me():
    jar = json.load(open(os.path.join(ST, "bo@stage.example.cookies.json")))
    cookie = "; ".join("%s=%s" % (c["name"], c["value"]) for c in jar)
    req = urllib.request.Request(ACC + "/v1/me", headers={"Origin": SITE, "Cookie": cookie})
    with urllib.request.urlopen(req, timeout=10) as r:
        return json.loads(r.read())


def wait(what, f, secs):
    end = time.time() + secs
    while time.time() < end:
        try:
            v = f()
            if v:
                return v
        except Exception:
            pass
        time.sleep(2)
    return None


def forget_old_ipads():
    """a test run is an iPad of its own (a fresh folder, a new identity): the earlier runs' leave Bo's account, or they
    stand among his Pungs as ones never reached ("1 of 11 in step") and every run is slower to settle"""
    jar = json.load(open(os.path.join(ST, "bo@stage.example.cookies.json")))
    h = {"Origin": SITE, "Cookie": "; ".join("%s=%s" % (c["name"], c["value"]) for c in jar)}
    for d in me()["deployments"]:
        if d.get("kind") == "ipad" and d.get("added", "") < started:
            urllib.request.urlopen(urllib.request.Request(ACC + "/v1/deployments/" + d["id"], method="DELETE", headers=h), timeout=10)


started = time.strftime("%Y-%m-%dT%H:%M:%S", time.gmtime(time.time() - 60))
try:
    try:
        forget_old_ipads()
    except Exception as e:
        print("(the earlier runs' iPads stay in the account: %s)" % e)
    for f in (DONE, os.path.join(ST, "ipad-stamp"), os.path.join(ST, "ipad-rack-saved"), os.path.join(ST, "ipad-take-ready"), os.path.join(ST, "ipad-taken")):
        if os.path.exists(f):
            os.remove(f)
    stamp = time.strftime("%H%M%S")
    open(os.path.join(ST, "ipad-stamp"), "w").write(stamp + "\n")
    # 1. the iPad in the account, and what it said of itself
    # the newest iPad in the account (an earlier run's stays there: a fresh test folder is a new identity each time)
    newest = lambda: sorted([d for d in me()["deployments"] if d.get("kind") == "ipad" and d.get("added", "") >= started], key=lambda d: d.get("added", ""))
    ipad = wait("the iPad", lambda: (newest() or [None])[-1], 420)
    say(ipad is not None, "Bo's account has the iPad, of its own kind")
    if ipad:
        macs = {d["id"] for d in me()["deployments"] if d.get("kind") == "mac"}
        about = wait("its facts", lambda: (lambda d: d.get("about") if d and (d.get("about") or {}).get("in_step") else None)(
            next((d for d in me()["deployments"] if d["id"] == ipad["id"]), None)), 150)
        say(bool(about) and about.get("instruments", 0) > 0 and about.get("version"),
            "it told the account its version and what it carries: %s" % (about and {k: about.get(k) for k in ("version", "build", "instruments", "files")}))
        say(bool(about) and set(about.get("in_step") or []) <= macs and len(about.get("in_step") or []) >= 1,
            "it is in step with Bo's Mac Pungs, by its own word: %d of %d" % (len((about or {}).get("in_step") or []), len(macs)))
    lib = os.path.join(G, "Pung", "presets", "braids")
    a1 = os.path.join(ST, "a1", "data", "presets", "braids")
    os.makedirs(a1, exist_ok=True)
    os.makedirs(lib, exist_ok=True)
    # 2. a preset made on the Mac arrives on the iPad
    name = "From Bo's Mac %s.json" % stamp
    body = json.dumps({"module": "braids", "name": name[:-5], "made": "synccheck", "params": {"timbre": "0.61"}})
    open(os.path.join(a1, name), "w").write(body)
    got = wait("on the iPad", lambda: os.path.exists(os.path.join(lib, name)) and open(os.path.join(lib, name)).read() == body, 150)
    say(bool(got), "a preset made on Bo's Mac Pung is in the iPad's library, whole")
    # 3. a preset put in the iPad's library arrives on the Mac
    name2 = "From the iPad %s.json" % stamp
    body2 = json.dumps({"module": "braids", "name": name2[:-5], "made": "synccheck", "params": {"color": "0.27"}})
    open(os.path.join(lib, name2), "w").write(body2)
    got = wait("on the Mac", lambda: os.path.exists(os.path.join(a1, name2)) and open(os.path.join(a1, name2)).read() == body2, 150)
    say(bool(got), "a preset put in the iPad's library is on Bo's Mac Pung, whole")
    # 4. a rack kept on the Mac is in the iPad's library (the plugin offers it among its presets)
    rk = "Stage rack %s.json" % stamp
    rack = json.dumps({"pung_stack": 2, "name": rk[:-5], "host": {"kind": "rack"}, "made_on": {}, "taken": "2026-12-20T00:00:00Z",
                       "rack": {"chains": [{"name": "Chain 1", "source": -1, "channel": -1, "key_lo": 0, "key_hi": 127, "vel_lo": 1, "vel_hi": 127}],
                                "limiter": True, "tempo": 120}, "modules": []})
    os.makedirs(os.path.join(ST, "a1", "data", "racks"), exist_ok=True)
    open(os.path.join(ST, "a1", "data", "racks", rk), "w").write(rack)
    got = wait("the rack", lambda: os.path.exists(os.path.join(G, "Pung", "racks", rk)), 150)
    say(bool(got), "a rack kept on Bo's Mac Pung is in the iPad's library")

    # 5. a rack saved on the iPad (the Rack's Save, in the UI test) is on the Mac, whole, and opens there with Braids
    saved = wait("the iPad's rack", lambda: open(os.path.join(ST, "ipad-rack-saved")).read().strip(), 300)
    say(bool(saved), "the iPad saved its rack with the Rack's Save: %r" % saved)
    if saved:
        mine = os.path.join(G, "Pung", "racks", saved + ".json")
        on_ipad = wait("in the library", lambda: json.load(open(mine)), 30)
        say(bool(on_ipad) and on_ipad.get("pung_stack") == 2 and (on_ipad.get("host") or {}).get("kind") == "rack",
            "it is a stack of the rack's kind in the iPad's library")
        there = os.path.join(ST, "a1", "data", "racks", saved + ".json")
        got = wait("on the Mac", lambda: os.path.exists(there) and open(there, "rb").read() == open(mine, "rb").read(), 150)
        say(bool(got), "the rack saved on the iPad is on Bo's Mac Pung, whole")
        if got:
            o = pung(A1, "/api/rack/saved/%s/open" % urllib.request.quote(saved), {})
            r = pung(A1, "/api/rack")
            names = [((c.get("instrument") or {}).get("module") or next((d.get("module") for d in c.get("devices") or [] if d.get("kind") == "instrument"), "")) for c in (r.get("chains") or [])]
            say(o.get("ok") is not False and "braids" in names, "it opens in the Mac's Rack with Braids: %s %s" % (o.get("error") or "", names))

    # 6. a later edit wins, both ways (the version, not the clock: peersync.go)
    p2i, p2m = os.path.join(lib, name2), os.path.join(a1, name2)
    edit1 = json.dumps({"module": "braids", "name": name2[:-5], "made": "synccheck", "params": {"color": "0.31"}, "edit": "on the iPad"})
    open(p2i, "w").write(edit1)
    got = wait("the iPad's edit on the Mac", lambda: open(p2m).read() == edit1, 150)
    say(bool(got), "an edit made on the iPad replaced the Mac's copy")
    time.sleep(3)
    edit2 = json.dumps({"module": "braids", "name": name2[:-5], "made": "synccheck", "params": {"color": "0.44"}, "edit": "on the Mac"})
    open(p2m, "w").write(edit2)
    got = wait("the Mac's edit on the iPad", lambda: open(p2i).read() == edit2, 150)
    say(bool(got), "an edit made on the Mac after it replaced the iPad's copy")

    # 7. a deletion on the iPad stays away there; the Mac keeps its copy
    gone = os.path.join(lib, name)
    os.remove(gone)
    time.sleep(75)   # (two rounds and more)
    say(not os.path.exists(gone) and os.path.exists(os.path.join(a1, name)),
        "a preset deleted on the iPad stayed away there, and Bo's Mac kept its copy")

    # 8. what another player shares, taken in on the iPad through its own pages (the iPad's finder traces its queries
    # into its log while this file stands: core's traceFind)
    try:
        open(os.path.join(G, "PungAppUITest", "find-trace"), "w").write("the iPad sync check\n")
    except OSError:
        pass
    shared_p, shared_s = "Mara Glass %s" % stamp, "Mara Morning %s" % stamp
    made = subprocess.run([sys.executable, os.path.join(STAGE, "make.py"), "m1", str(M1), shared_p], capture_output=True, text=True, timeout=120)
    made2 = subprocess.run([sys.executable, os.path.join(STAGE, "make2.py"), "m1", str(M1), shared_s], capture_output=True, text=True, timeout=120)
    print("   (Mara made %r and %r: %s / %s)" % (shared_p, shared_s, made.stdout.strip().splitlines()[-1:], made2.stdout.strip().splitlines()[-1:]))
    # (the index learns them at Mara's Pung's next round: asked now, as the other stage checks do)
    for port in (M1, A1, A2):
        pung(port, "/api/network/now", {})
    time.sleep(10)
    open(os.path.join(ST, "ipad-take-ready"), "w").write(shared_p + "\n" + shared_s + "\n")
    taken = wait("the takes", lambda: open(os.path.join(ST, "ipad-taken")).read().split(), 600)
    say(bool(taken) and taken[0] == "yes", "the iPad's Presets took in Mara's preset from the network")
    say(bool(taken) and len(taken) > 1 and taken[1] == "yes", "the iPad's Stacks took in Mara's stack from the network")
    preset_here = wait("Mara's preset in the iPad's library", lambda: next((f for f in os.listdir(lib) if f.startswith(shared_p)), None), 60)
    say(bool(preset_here), "Mara's preset is in the iPad's library: %s" % preset_here)
    stacks_i = os.path.join(G, "Pung", "stacks")
    stack_here = wait("Mara's stack in the iPad's library", lambda: next((f for f in os.listdir(stacks_i) if f.startswith(shared_s)), None), 60)
    say(bool(stack_here), "Mara's stack is in the iPad's library: %s" % stack_here)
    if preset_here:
        got = wait("on the Mac", lambda: os.path.exists(os.path.join(a1, preset_here)), 150)
        say(bool(got), "Mara's preset went on from the iPad to Bo's Mac Pung")
    if stack_here:
        got = wait("on the Mac", lambda: os.path.exists(os.path.join(ST, "a1", "data", "stacks", stack_here)), 150)
        say(bool(got), "Mara's stack went on from the iPad to Bo's Mac Pung")

    # 9. samples: an instrument's own folder (MrSample's Samples) in step both ways; the iPad's instruments run from a
    # mirror in the App Group whose kept folders are real (core's moduletree.go), and the Push's /data/UserData is
    # answered there (ios/paths: the iPad's log says so at its start)
    mine = os.path.join(G, "Pung", "mirror", "modules", "sound_generators", "mrsample", "Samples")
    a1s = os.path.join(ST, "a1", "app", "modules", "sound_generators", "mrsample", "Samples")
    say(os.path.isdir(mine) and not os.path.islink(mine), "MrSample's Samples is a real folder on the iPad (the mirror)")
    if not os.path.isdir(os.path.dirname(a1s)):
        print("NOT CHECKED samples between the iPad and Bo's Mac: MrSample is not on a1 (copy the Mac pack's into a1's modules)")
    else:
        os.makedirs(a1s, exist_ok=True)
        wav = lambda tag: b"RIFF" + bytes(36) + ("pung sample %s %s" % (tag, stamp)).encode()
        from_mac, from_ipad = "From the Mac %s.wav" % stamp, "From the iPad %s.wav" % stamp
        open(os.path.join(a1s, from_mac), "wb").write(wav("mac"))
        got = wait("the Mac's sample on the iPad", lambda: os.path.exists(os.path.join(mine, from_mac)), 180)
        say(bool(got), "a sample put in MrSample's Samples on Bo's Mac is in the iPad's")
        if os.path.isdir(mine):
            open(os.path.join(mine, from_ipad), "wb").write(wav("ipad"))
            got = wait("the iPad's sample on the Mac", lambda: os.path.exists(os.path.join(a1s, from_ipad)), 180)
            say(bool(got), "a sample put in MrSample's Samples on the iPad is on Bo's Mac")
    logp = os.path.join(G, "PungAppUITest", "pung.log")
    said = open(logp, errors="replace").read() if os.path.exists(logp) else ""
    say("/data/UserData is answered from" in said, "the Push's /data/UserData is answered on the iPad (the paths library)")
finally:
    open(DONE, "w").write("done\n")

print("\n%d of %d held" % (sum(1 for r in results if r), len(results)))
sys.exit(0 if results and all(results) else 1)
