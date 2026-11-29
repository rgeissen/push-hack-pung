#!/usr/bin/env python3
"""macos/window-check.py <class name> <a key of its first page> [<out dir>]

A device's window in the plugin's own web view, with a playing host
(docs/PUNG-MACOS.md, "The device's window"). Opens the installed plugin's
window for a device of that class in the test host (build/macos/viewtest with
VIEWTEST_PLAY: audio blocks run, a note is held and let go, and what the
window asks its host to set is handed to the device as a host does), drags
the second control by 50 points from inside the page (macos/window-check.js),
and prints: the window's size, the frames a second that arrive while the note
sounds, what the host heard (begin, the values, end), and the key's value in
Pung over the run, which can only have changed through the host.

It makes a real device in the Pung that runs on this Mac and drops it. Since
0.6.5 that is safe beside a device of Live's (before, it set off the fault of
2026-11-28). Look first whether Live is in the middle of something.
"""
import json, subprocess, sys, tempfile, time, urllib.request, os
HERE=os.path.dirname(os.path.abspath(__file__)); ROOT=os.path.dirname(HERE)
B="http://127.0.0.1:7733"; cls=sys.argv[1]; key=sys.argv[2]; out=sys.argv[3] if len(sys.argv) > 3 else tempfile.mkdtemp()
def get(p):
    return json.load(urllib.request.urlopen(B+p, timeout=5))
env=dict(os.environ, VIEWTEST_PLAY="1", VIEWTEST_QUIET="1")
bundle=os.path.expanduser("~/Library/Audio/Plug-Ins/VST3/Pung.vst3")
before={d["id"] for d in get("/api/devices")["devices"]}
p=subprocess.Popen([os.path.join(ROOT, "build", "macos", "viewtest"), bundle, cls, os.path.join(out, "window-%s.png" % cls.replace(" ", "-")), "3", os.path.join(HERE, "window-check.js")], stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, env=env)
n=None; vals=[]; state=None; t0=time.time()
while p.poll() is None and time.time()-t0 < 60:
    time.sleep(0.4)
    try:
        if n is None:
            new=[d for d in get("/api/devices")["devices"] if d["id"] not in before]
            if new: n=new[0]["n"]; comp={"instrument":"synth","effect":"fx1","midi":"midi_fx1"}.get(new[0]["kind"],"synth")
        else:
            vals.append((round(time.time()-t0,1), get(f"/api/devices/{n}/param?key={comp}:{key}")["value"]))
            if state is None or not state.get("watchers"):
                state=get(f"/api/devices/{n}/window/state")
    except Exception as e: pass
out=p.communicate()[0]
print(out.strip()[-1500:])
seen=[]
for t,v in vals:
    if not seen or seen[-1][1]!=v: seen.append((t,v))
print("the value of %s in Pung over the run: %s" % (key, seen[:12]))
print("the window as Pung saw it: watchers %s, knobs %s" % (state and state.get("watchers"), state and state.get("knobs")))
