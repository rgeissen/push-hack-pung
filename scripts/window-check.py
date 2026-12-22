#!/usr/bin/env python3
"""scripts/window-check.py <a Pung's address> [<out dir>]

A device's window with a real pointer and real keys (docs/PUNG-MACOS.md, "The
device's window"). Opens the window's page of a Braids and of a Freeverb
device in a browser engine (Playwright's WebKit), does what a player does with
a mouse and a keyboard, and reads after each gesture what changed in that Pung:
a drag, Shift, a double click, the wheel, a panel's section, ASSIGN and a
depth, both ways, the control itself, a source, MORE, a route removed, Escape,
a page's name, the arrow keys, three window sizes, a module without a screen
file. Exit 1 where a gesture did not do what the Push's control does.

It needs a Pung that has both devices: on a Push or a Mac the Set's own (it
changes their values and leaves them changed), or a stand-in with devices
made without Live (CLAUDE.md, "A device without Live"). Run with the Python
that has playwright.
"""
import sys, json, time, tempfile, urllib.request
from playwright.sync_api import sync_playwright
B=sys.argv[1].rstrip("/"); out=sys.argv[2] if len(sys.argv) > 2 else tempfile.mkdtemp()
def get(path): return json.load(urllib.request.urlopen(B+path, timeout=10))
def post(path, body):
    r=urllib.request.Request(B+path, data=json.dumps(body).encode(), headers={"Content-Type":"application/json"}); return json.load(urllib.request.urlopen(r, timeout=10))
devs={d["name"]:d for d in get("/api/devices")["devices"]}
fails=[]
def check(what, ok, got=""):
    print(("  ok   " if ok else "  FAIL ")+what+("" if ok else "   -> "+str(got)[:200]))
    if not ok: fails.append(what)
K=1.5   # the window's points to a grid pixel at 1440 wide
with sync_playwright() as p:
    b=p.webkit.launch()
    pg=b.new_page(viewport={"width":1440,"height":240}, device_scale_factor=2)
    logs=[]; pg.on("console", lambda m: logs.append(m.type+": "+m.text) if m.type=="error" else None); pg.on("pageerror", lambda e: logs.append("pageerror: "+str(e)))
    d=devs["Braids"]; n=d["n"]
    st=lambda: get(f"/api/devices/{n}/window/state")
    val=lambda k: float(get(f"/api/devices/{n}/param?key=synth:{k}")["value"])
    routes=lambda: get(f"/api/devices/{n}/interface")["routes"]
    def drag(gx, gy, up_css, steps=10, mods=()):
        for m in mods: pg.keyboard.down(m)
        pg.mouse.move(gx*K, gy*K); pg.mouse.down()
        for i in range(1, steps+1): pg.mouse.move(gx*K, gy*K - up_css*i/steps); time.sleep(0.01)
        pg.mouse.up()
        for m in mods: pg.keyboard.up(m)
        time.sleep(0.45)
    post(f"/api/devices/{n}/param", {"key":"synth:timbre","value":"0.3"}); post(f"/api/devices/{n}/param", {"key":"synth:cutoff","value":"0.5"})
    pg.goto(f"{B}/?embed=1&device={d['id']}")
    pg.wait_for_function("window.pungWindow && window.pungWindow.stats.drawn > 0", timeout=20000); time.sleep(0.6)
    print("Braids, a front panel with segments")
    check("the window's page is the screen's", pg.evaluate("location.pathname")=="/window.html" and pg.evaluate("[document.getElementById('panel').width, document.getElementById('panel').height]")==[2880,480])
    pg.screenshot(path=out+"/i-braids-overview.png")
    # a drag on a control's column is its encoder
    v0=val("timbre"); drag(180, 120, 50); v1=val("timbre")
    check("a drag up on Timbre raises it by 20 detents of 128 (0.300 -> 0.456)", abs(v1-(0.3+20/128))<0.006, (v0,v1))
    drag(180, 120, -25); v2=val("timbre")
    check("a drag down lowers it by 10 detents", abs(v2-(v1-10/128))<0.006, (v1,v2))
    drag(180, 120, 50, mods=("Shift",)); v3=val("timbre")
    check("with Shift the same way is fine steps", 0 < v3-v2 < 0.05, (v2,v3))
    pg.mouse.dblclick(180*K, 120*K); time.sleep(0.5); v4=val("timbre"); s=st()
    check("a double click puts it back to its default, or says none is known", abs(v4-v3)>0.001 or "DEFAULT" in s["notice"], (v3,v4,s["notice"]))
    pg.mouse.move(180*K, 120*K); pg.mouse.wheel(0, -60); time.sleep(0.5); v5=val("timbre")
    check("the wheel over a control turns it", v5 > v4 + 0.02, (v4,v5))
    # a section of the panel
    r=st()["segment_rects"]["vcf"]; pg.mouse.click((r[0]+r[2]/2)*K, (r[1]+r[3]/2)*K); time.sleep(0.4); s=st()
    check("a click on the VCF section enters that segment", s["segments"]=={"mode":"segment","segment":"vcf"}, s["segments"])
    knobs=s["knobs"]; pg.screenshot(path=out+"/i-braids-segment.png")
    r=st()["segment_rects"]["vca"]; pg.mouse.click((r[0]+r[2]/2)*K, (r[1]+r[3]/2)*K); time.sleep(0.4); s=st()
    check("a click on another section goes to that one", s["segments"]["segment"]=="vca", s["segments"])
    r=st()["segment_rects"]["vcf"]; pg.mouse.click((r[0]+r[2]/2)*K, (r[1]+r[3]/2)*K); time.sleep(0.4)
    # one level deeper: modulation for the segment's controls
    pg.mouse.click(400*K, 60*K, button="right"); time.sleep(0.5); s=st()
    check("the other mouse button opens ASSIGN for the segment", s["assign"]["on"] and not s["assign"]["from_page"] and s["assign"]["source"]=="p_lfo_a", s["assign"])
    pg.screenshot(path=out+"/i-braids-assign.png")
    ci=knobs.index("cutoff"); cx=ci*120+60
    c0=val("cutoff"); drag(cx, 80, 50); rs=routes(); c1=val("cutoff")
    check("in ASSIGN a drag sets LFO A's depth on Cutoff (+20 %), one way, and leaves the control", any(r["src"]=="p_lfo_a" and r["dst"]=="cutoff" and abs(r["amount"]-0.20)<0.011 and not r["bipolar"] for r in rs) and abs(c1-c0)<0.001, (rs,c0,c1))
    drag(cx, 80, 12.5, mods=("Shift",)); rs=routes()
    check("with Shift the depth goes both ways", any(r["dst"]=="cutoff" and r["bipolar"] and abs(r["amount"]-0.25)<0.011 for r in rs), rs)
    drag(cx, 80, -25, mods=("Meta",)); rs=routes(); c2=val("cutoff")
    check("with Command the control itself moves, the route stays", abs(c2-(c1-10/128))<0.006 and any(r["dst"]=="cutoff" and abs(r["amount"]-0.25)<0.011 for r in rs), (c1,c2,rs))
    pg.mouse.click(300*K, 150*K); time.sleep(0.4); s=st()
    check("a click on a source under the screen chooses it (Wheel)", s["assign"]["source"]=="p_wheel", s["assign"])
    pg.mouse.click(60*K, 150*K); time.sleep(0.3)
    pg.mouse.click(300*K, 10*K); time.sleep(0.4); s=st()
    check("a click on MORE over the screen shows it", s["assign"]["view"]=="more", s["assign"])
    pg.mouse.click(180*K, 10*K); time.sleep(0.3)
    pg.mouse.dblclick(cx*K, 80*K); time.sleep(0.5); rs=routes()
    check("a double click removes the route", not any(r["dst"]=="cutoff" for r in rs), rs)
    pg.keyboard.press("Escape"); time.sleep(0.4); s=st()
    check("Escape leaves ASSIGN for the segment", not s["assign"]["on"] and s["segments"]["mode"]=="segment", s)
    pg.keyboard.press("Escape"); time.sleep(0.4); s=st()
    check("Escape again leaves the segment for the overview", s["segments"]["mode"]=="", s["segments"])
    pg.keyboard.press("Escape"); time.sleep(0.3); s=st()
    check("and once more does nothing: a window is its device", s["open"], s)
    # the pages, by their names under the screen
    pg.mouse.move(180*K, 150*K); time.sleep(0.3); pg.mouse.click(180*K, 150*K); time.sleep(0.4); s=st()
    check("a click on a page's name turns to it (Oscillator)", s["bank"]==1, s["bank"])
    pg.screenshot(path=out+"/i-braids-page.png")
    pg.keyboard.press("ArrowRight"); time.sleep(0.4); s=st()
    check("the right arrow key opens ASSIGN on a page without segments", s["assign"]["on"] and s["assign"]["from_page"], s["assign"])
    pg.mouse.click(780*K, 10*K); time.sleep(0.4); s=st()
    check("a click on EXIT goes back to the page", not s["assign"]["on"] and s["bank"]==1, s)
    pg.mouse.move(480*K, 10*K); pg.mouse.wheel(0, 60); time.sleep(0.5); s=st()
    check("the wheel away from a control is the jog wheel: the next page", s["bank"]==2, s["bank"])
    pg.keyboard.press("ArrowUp"); time.sleep(0.3); pg.keyboard.press("ArrowUp"); time.sleep(0.3); s=st()
    check("the up key turns the wheel back", s["bank"]==0, s["bank"])
    # the window resized
    for w,h in ((960,160),(1920,320),(1440,240)):
        pg.set_viewport_size({"width":w,"height":h}); time.sleep(0.4)
        cw=pg.evaluate("[document.getElementById('panel').width, document.getElementById('panel').height, document.getElementById('panel').clientHeight]")
        check(f"at {w} wide the picture is {w*2} x {h*2} device pixels", cw==[w*2,h*2,h], cw)
    pg.screenshot(path=out+"/i-braids-end.png")
    # a module with no screen file
    d=devs["Freeverb"]; n=d["n"]
    pg.goto(f"{B}/?embed=1&device={d['id']}")
    pg.wait_for_function("window.pungWindow && window.pungWindow.stats.drawn > 0", timeout=20000); time.sleep(0.6)
    print("Freeverb, Pung's default page")
    s=get(f"/api/devices/{n}/window/state"); k0=s["knobs"][0]
    v=lambda: float(get(f"/api/devices/{n}/param?key=fx1:{k0}")["value"])
    a=v(); drag(60, 80, 25); bb=v()
    check(f"a drag on the first control ({k0}) turns it", abs(bb-a)>0.005, (a,bb))
    pg.screenshot(path=out+"/i-freeverb.png")
    pg.mouse.click(300*K, 80*K, button="right"); time.sleep(0.5); s=get(f"/api/devices/{n}/window/state")
    check("the other mouse button opens ASSIGN on its page", s["assign"]["on"] and s["assign"]["from_page"], s["assign"])
    pg.screenshot(path=out+"/i-freeverb-assign.png")
    pg.keyboard.press("Escape"); time.sleep(0.3)
    check("no error in the page", not logs and pg.evaluate("pungWindow.errors")==0, logs[:3])
    print("frames, draws, a draw's ms:", pg.evaluate("[pungWindow.stats.frames, pungWindow.stats.drawn, Math.round(pungWindow.stats.ms*10)/10]"))
    b.close()
print("%d checks failed" % len(fails) if fails else "every check passed")
sys.exit(1 if fails else 0)
