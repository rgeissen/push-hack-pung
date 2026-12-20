#!/usr/bin/env python3
"""ios/synccheck.py <App Group folder> <stage folder> [--wait-join]: the outside half of ios/run-synctest.sh.

While the UI test keeps the app open (it waits for <stage>/ipad-sync-done), this checks against the stage
(site/tests/stage) that Pung Sync on the iPad holds (core: docs/PUNG-IOS.md, 5a):
  1. Bo's account has the iPad, of its own kind, and what it said of itself (its standing question): its version,
     what it carries, and Bo's Mac Pungs as the ones it is in step with;
  2. a preset made on Bo's Mac Pung a1 arrives in the iPad's library (the App Group: what the app and the plugin share);
  3. a preset put in the iPad's library arrives on a1;
  4. a rack kept on a1 arrives in the iPad's library, where the plugin offers it as a preset.
It tells the UI test it may end (the marker file), and exits 0 when everything held.
"""
import json, os, sys, time, urllib.request

G, ST = sys.argv[1], sys.argv[2]
ACC, SITE = "http://127.0.0.1:7783", "http://127.0.0.1:7784"
DONE = os.path.join(ST, "ipad-sync-done")
results = []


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
    if os.path.exists(DONE):
        os.remove(DONE)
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
    stamp = time.strftime("%H%M%S")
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
finally:
    open(DONE, "w").write("done\n")

print("\n%d of %d held" % (sum(1 for r in results if r), len(results)))
sys.exit(0 if results and all(results) else 1)
