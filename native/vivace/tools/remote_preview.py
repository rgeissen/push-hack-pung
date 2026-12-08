#!/usr/bin/env python3
"""tools/remote_preview.py <out dir> <state.json live.json> [<state.json live.json> ...]: the page as a folder a
browser opens with no device (the stand-in bridge of remote/dev/), fed states and page files taken from a real
engine (render-check "?state" and the module's remote/live-*.json while it runs). For looking and for tests."""
import json, os, shutil, sys
here = os.path.dirname(os.path.abspath(__file__)); rem = os.path.join(here, "..", "remote")
out = sys.argv[1]; pairs = sys.argv[2:]
os.makedirs(os.path.join(out, "assets", "fonts"), exist_ok=True); os.makedirs(os.path.join(out, "remote"), exist_ok=True)
for f in os.listdir(os.path.join(rem, "assets")):
    if os.path.isfile(os.path.join(rem, "assets", f)): shutil.copy(os.path.join(rem, "assets", f), os.path.join(out, "assets", f))
fonts = os.path.join(here, "..", "..", "..", "src", "web", "fonts")
for f in ("archivo-400-900-latin.woff2", "ibm-plex-mono-400-latin.woff2", "ibm-plex-mono-600-latin.woff2"):
    shutil.copy(os.path.join(fonts, f), os.path.join(out, "assets", "fonts", f))
shutil.copy(os.path.join(rem, "dev", "mock-bridge.js"), os.path.join(out, "mock-bridge.js"))
mock = []
for i in range(0, len(pairs), 2):
    st = json.load(open(pairs[i])); name = "remote/live-%d.json" % (i // 2)
    live = json.load(open(pairs[i + 1])); live["rev"] = st.get("ui_rev", 1)
    json.dump(live, open(os.path.join(out, name), "w"))
    mock.append({"state": st, "live": name})
html = open(os.path.join(rem, "web_ui.html")).read()
html = html.replace('<script src="/static/schwung-remote-api.js"></script>', "<script>window.MOCK = %s;</script>\n<script src=\"mock-bridge.js\"></script>" % json.dumps(mock))
open(os.path.join(out, "index.html"), "w").write(html)
print(out, len(mock), "sounds")
