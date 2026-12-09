# drives the Pung Installer's own API, as its page does (run in the "computer" container)
import json, re, subprocess, sys, time, urllib.request
proc = subprocess.Popen(["/inst/installer", "-addr", "fpush", "-no-browser", "-listen", "127.0.0.1:7000"], stdout=subprocess.PIPE, text=True)
url = ""
while not url:
    line = proc.stdout.readline()
    m = re.search(r"#([0-9a-f]{32})", line)
    if m: url = m.group(1)
KEY = url
def api(p, body=None):
    r = urllib.request.Request("http://127.0.0.1:7000/api/" + p, json.dumps(body or {}).encode(), {"X-Pung-Key": KEY, "Content-Type": "application/json"})
    return json.loads(urllib.request.urlopen(r, timeout=30).read())
def wait(phases, secs=240):
    for _ in range(secs * 2):
        s = api("state")
        if s["phase"] in phases: return s
        time.sleep(0.5)
    sys.exit("timed out waiting for %s: %s" % (phases, s["phase"]))
def ok(cond, what):
    print(("ok   " if cond else "FAIL ") + what); globals().setdefault("fails", 0)
    if not cond: globals()["fails"] += 1
for step in sys.argv[1:]:
    if step == "find":
        api("find", {"addr": "fpush"}); s = wait({"ready", "find"})
        print("   phase", s["phase"], "| error:", s.get("error") or "-", "| updated:", s.get("updated"))
        globals()["S"] = s
    elif step == "expect-reactivate":
        p = S.get("push") or {}
        ok(S["phase"] == "ready" and p.get("reactivate"), "the Push is offered 'Switch Pung back on': dormant %s" % p.get("dormant"))
    elif step == "expect-updated":
        ok(S.get("updated") is True, "the same Push is recognised after its new SSH identity")
    elif step == "expect-host-changed":
        ok(S["phase"] == "find" and S.get("error_why") == "host-changed", "another Push with new keys is not taken for this one")
    elif step == "reactivate":
        api("reactivate"); s = wait({"done", "failed"})
        print("   steps:", [st["text"] + " " + st["state"] for st in s.get("steps") or []])
        ok(s["phase"] == "done" and "reactivated" in (s.get("did") or []), "switched back on (%s)" % (s.get("error") or "no error"))
        ok(s.get("live_ready") is True, "Live answered after the recovery question was answered")
        ok(not (s.get("push") or {}).get("dormant"), "nothing left switched off")
    elif step in ("remove-push", "remove-push-all"):
        api("remove-push", {"everything": step == "remove-push-all"}); s = wait({"ready", "failed"})
        print("   steps:", [st["text"] + " " + st["state"] for st in s.get("steps") or []])
        ok(s["phase"] == "ready" and s.get("removed") is True and s.get("removed_all") is (step == "remove-push-all"),
           "Pung removed from the Push%s (%s)" % (" with everything it kept" if step == "remove-push-all" else "", s.get("error") or "no error"))
        ok(not (s.get("push") or {}).get("pung"), "the check reads no Pung on the Push afterwards")
print("FAILED %d" % globals().get("fails", 0) if globals().get("fails") else "ALL OK")
proc.terminate()
