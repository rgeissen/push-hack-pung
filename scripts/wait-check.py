#!/usr/bin/env python3
"""scripts/wait-check.py <a Pung's address> [--no-apply | --ui-only | --computer]

Waiting on Pung's own page, with a real pointer (docs/WAITING.md; src/web/wait.js). Against a stand-in Pung (a Linux
build in a container, no Live): the board is the machine's, read at /api/tasks, and the browser is shown the waits a
real task makes by answering that call the way task.go and taskboard.go do. Then one real press against the stand-in
itself: Apply, whose save fails there, must leave nothing held.

  1. a band: "Updating 3 instruments", 1 of 3, Now Braids, on every section; Restart Live waits, says for what, and is
     given back when the task ends; the outcome with its OK, which stays read after a reload
  2. a hold: Restarting Pung and Live, its steps, "Your Set is saved", what not to touch; it cannot be closed (Escape, a
     press where a button was); Pung down meanwhile: the hold stays, "Starting Pung again" alive, no offline bar; late:
     "taking longer than usual, still working"; its outcome with one button
  3. the real Apply on the stand-in (no Live there): the hold from the machine's own board at once, through Pung's own
     restart to its outcome with one button; read once; Live free again
  4. files sent (a preset import): the file and n of N while it sends, keep the page open, a second drop joins the queue,
     the outcome in rows with why, the presets there
  6. (--computer, a scratch copy of a Mac's or a PC's Pung on a port of its own; never a player's own: its Apply
     restarts it) the Rack's add pressed twice: one chain, the second press told what it waits for; an Apply as a band,
     never a hold, nothing about Live, the outcome "at its next start"
  5. a preset's Load into a device (a Braids made through the devices.sock): "Loading" while it goes in, then "Loaded"

Exit 1 where the page did not do what the approach says. Run with the Python that has playwright.
"""
import json
import sys
import time
import urllib.request
from playwright.sync_api import sync_playwright

B = sys.argv[1].rstrip("/")
MAC = "--computer" in sys.argv       # a computer's Pung (a scratch copy, on a port of its own): parts 1, 2 and 6
UI_ONLY = "--ui-only" in sys.argv    # parts 1 and 2 alone: nothing on that Pung is changed (a player's own Pung)
NO_APPLY = UI_ONLY or "--no-apply" in sys.argv  # (part 3 restarts Pung and Live: a device made through the socket goes with it)
fails = []


def check(what, ok, got=""):
    print(("  ok   " if ok else "  FAIL ") + what + ("" if ok else "   -> " + str(got)[:240]))
    if not ok:
        fails.append(what)


board = {"tasks": [], "down": False}
pending = {"on": False}


def tasks(route):
    if board["down"]:
        return route.abort()
    route.fulfill(status=200, content_type="application/json", body=json.dumps({"ok": True, "tasks": board["tasks"]}))


def catalog(route):
    try:
        r = route.fetch()
    except Exception:  # (the browser closed while a read was on its way)
        return
    j = r.json()
    if pending["on"]:
        j["pending"] = ["Braids"]
    route.fulfill(response=r, body=json.dumps(j))


band = {"id": "instruments", "kind": "instruments", "name": "Updating 3 instruments", "class": "band", "holds": "instruments",
        "state": "running", "step": "Now Braids", "n": 1, "of": 3, "elapsed_s": 12, "at": 0}
hold = {"id": "live", "kind": "apply", "name": "Restarting Pung and Live", "class": "hold", "holds": "live", "state": "running",
        "steps": ["Saving your Set", "Starting Pung again", "Restarting Live with your Set"], "at": 1, "step": "Starting Pung again",
        "elapsed_s": 6, "usual_s": 45, "n": 0, "of": 0}


def read_any(pg):
    # an outcome of an earlier task may still stand (two minutes): read, with its OK, as a player does
    pg.wait_for_timeout(1200)
    if pg.evaluate("!!document.querySelector('#wt-hold [data-wt-read]')"):
        pg.click("#wt-hold [data-wt-read]")


def computer(p, b):
    """6. a computer's Pung: the Rack's long changes one at a time, and an Apply as a band (Pung alone starts again;
    Live is never touched on a computer)."""
    print("6. a computer: the Rack's add pressed twice, and an Apply as a band")
    rack = lambda: json.load(urllib.request.urlopen(B + "/api/rack", timeout=5))
    if not rack().get("possible"):
        check("this Pung has a Rack (a Mac's or a PC's)", False)
        return
    before = len(rack().get("chains") or [])
    ctx = b.new_context(viewport={"width": 1280, "height": 900})
    # (an add answers at once on a scratch Pung: it is held two and a half seconds, as a large instrument is)
    ctx.add_init_script("""(() => { const f = window.fetch.bind(window);
      window.fetch = (u, o) => /\\/api\\/rack\\/chains$/.test(String(u)) && o && o.method === 'POST'
        ? new Promise((r) => setTimeout(() => f(u, o).then(r), 2500)) : f(u, o); })();""")
    pg = ctx.new_page()
    pg.goto(B + "/#rack", wait_until="load")
    read_any(pg)
    if not pg.evaluate("document.body.dataset.view === 'rack'"):
        pg.click(".views button[data-view=rack]")
    pg.wait_for_selector("#rk-addbtn", state="visible", timeout=10000)
    pick = lambda: (pg.click("#rk-addbtn"), pg.wait_for_selector("#rk-pick.on li[data-mod]", timeout=5000))
    pick()
    mod = pg.evaluate("document.querySelector('#rk-pick li[data-mod]').dataset.mod")
    name = pg.evaluate("document.querySelector('#rk-pick li[data-mod]').firstChild.textContent")
    pg.click(f"#rk-pick li[data-mod='{mod}']")
    pg.wait_for_timeout(400)
    band = pg.evaluate("(document.getElementById('rk-busy')||{}).innerText") or ""
    check(f"a band says what runs: Adding {name}", f"Adding {name}" in band, band)
    check("and that the next change waits for it", "waits for this one" in band, band)
    pick()
    pg.click(f"#rk-pick li[data-mod='{mod}']")
    pg.wait_for_timeout(500)
    toast = pg.evaluate("(document.getElementById('toast')||{}).innerText") or ""
    check("a second add meanwhile is answered with what it waits for", f"Waits for Adding {name}" in toast, toast)
    pg.wait_for_timeout(3500)
    check("the band goes when it is done", not pg.evaluate("!!document.getElementById('rk-busy')"))
    chains = rack().get("chains") or []
    check(f"one chain added, not two ({before} -> {len(chains)})", len(chains) == before + 1, len(chains))
    if len(chains) > before:  # (the rack as it was)
        try:
            urllib.request.urlopen(urllib.request.Request(B + f"/api/rack/chains/{chains[-1]['id']}", method="DELETE"), timeout=10)
        except Exception:
            pass
    ctx.close()

    ctx = b.new_context(viewport={"width": 1280, "height": 900})
    ctx.route("**/api/catalog", catalog)
    pending["on"] = True
    pg = ctx.new_page()
    pg.goto(B + "/", wait_until="load")
    read_any(pg)
    pg.click(".views button[data-view=modules]")
    pg.wait_for_selector("#mod-apply", timeout=15000)
    pg.wait_for_timeout(1000)
    while pg.evaluate("!!document.querySelector('#wt-band [data-wt-read]')"):  # (an earlier run's outcome, read first)
        pg.click("#wt-band [data-wt-read]")
        pg.wait_for_timeout(300)
    check("a computer's button takes the instruments in", "take them in" in pg.inner_text("#mod-apply").lower(), pg.inner_text("#mod-apply"))
    pg.click("#mod-apply")
    seen, end = set(), time.time() + 60
    while time.time() < end:
        t = pg.evaluate("(document.getElementById('wt-band')||{}).innerText") or ""
        if t:
            seen.add(t.replace("\n", " | "))
        if any("Taking the new instruments in" in x for x in seen) and pg.evaluate("!!document.querySelector('#wt-band .wt-band.s-done, #wt-band .wt-band.s-failed')"):
            break
        pg.wait_for_timeout(300)
    check("a band, never a hold, on a computer", not pg.evaluate("!!document.getElementById('wt-hold')") and any("Taking the new instruments in" in x for x in seen), seen)
    check("nothing about restarting Live", not any("Restarting" in x and "Live" in x for x in seen), seen)
    out = pg.evaluate("(document.querySelector('#wt-band .wt-band.s-done, #wt-band .wt-band.s-failed')||{}).innerText") or ""
    check("its outcome: Live lists them at its next start", "next start" in out, out)
    pending["on"] = False
    ctx.close()


def until(pg, js, secs=6):
    end = time.time() + secs
    while time.time() < end:
        if pg.evaluate(js):
            return True
        pg.wait_for_timeout(200)
    return False


with sync_playwright() as p:
    b = p.webkit.launch()
    ctx = b.new_context(viewport={"width": 1280, "height": 900})
    ctx.route("**/api/tasks", tasks)
    ctx.route("**/api/catalog", catalog)
    pg = ctx.new_page()
    pg.goto(B + "/#modules", wait_until="load")
    pg.wait_for_timeout(1500)

    print("1. a band")
    pending["on"] = True
    board["tasks"] = [band]
    pg.click(".views button[data-view=modules]")
    check("the band says the task, its step and n of N",
          until(pg, "(document.getElementById('wt-band')||{}).innerText?.includes('Updating 3 instruments') && document.getElementById('wt-band').innerText.includes('Now Braids') && document.getElementById('wt-band').innerText.includes('1 of 3')", 13),
          pg.evaluate("(document.getElementById('wt-band')||{}).innerText"))
    check("three segments, one done, one now", pg.evaluate("document.querySelectorAll('#wt-band .wt-segs i').length === 3 && document.querySelectorAll('#wt-band .wt-segs i.d').length === 1 && document.querySelectorAll('#wt-band .wt-segs i.n').length === 1"))
    check("no line of facts strung with dots", "·" not in pg.evaluate("document.getElementById('wt-band').innerText"))
    for view in ["devices", "library", "setup"]:
        pg.click(f".views button[data-view={view}]")
        pg.wait_for_timeout(300)
        check(f"the band stands on {view} too", pg.evaluate("(()=>{const e=document.getElementById('wt-band');return !!e && e.getBoundingClientRect().height>0})()"))
    pg.click(".views button[data-view=modules]")
    check("Restart Live waits, and says for what",
          until(pg, "(()=>{const b=document.getElementById('mod-apply');const w=b&&b.nextElementSibling;return b&&b.disabled&&w&&w.classList.contains('wt-waits')&&w.innerText.includes('Waits')&&w.innerText.includes('for Updating 3 instruments')})()", 8),
          pg.evaluate("(()=>{const b=document.getElementById('mod-apply');return b?[b.disabled,(b.nextElementSibling||{}).innerText]:'no button'})()"))
    box = pg.evaluate("(()=>{const r=document.getElementById('mod-apply').getBoundingClientRect();return [r.x+r.width/2,r.y+r.height/2]})()")
    pg.mouse.click(box[0], box[1])
    pg.wait_for_timeout(400)
    check("a press on it does nothing while it waits", not pg.evaluate("!!document.getElementById('wt-hold')") and not pg.evaluate("document.getElementById('confirm').open"))
    board["tasks"] = [dict(band, state="done", n=3, step="", result="3 instruments updated", elapsed_s=0)]
    check("the outcome is said, with OK", until(pg, "(document.getElementById('wt-band')||{}).innerText?.includes('3 instruments updated')", 6))
    check("Restart Live is given back when the task ends", until(pg, "(()=>{const b=document.getElementById('mod-apply');return b&&!b.disabled&&!(b.nextElementSibling&&b.nextElementSibling.classList.contains('wt-waits'))})()", 6))
    pg.click("#wt-band [data-wt-read]")
    check("OK takes the outcome away", until(pg, "!document.getElementById('wt-band')", 3))
    pg.reload(wait_until="load")
    pg.wait_for_timeout(1500)
    check("a reload does not ask for the same OK again", not pg.evaluate("!!document.getElementById('wt-band')"))
    pending["on"] = False

    print("2. a hold")
    board["tasks"] = [hold]
    check("the hold stands over the page", until(pg, "!!document.getElementById('wt-hold')", 12))
    t = pg.evaluate("document.getElementById('wt-hold').innerText")
    check("its name and steps, the one now alive", "Restarting Pung and Live" in t and "Saving your Set" in t and pg.evaluate("document.querySelector('#wt-hold li.n')?.innerText.includes('Starting Pung again') && !!document.querySelector('#wt-hold li.d')"), t)
    check("what is safe and what not to touch", "Your Set is saved." in t and (("Keep this page open" in t) if MAC else ("Don't press anything on the Push" in t)), t)
    check("its time against the usual", "usually 0:45" in t and "0:06" in t, t)
    pg.keyboard.press("Escape")
    pg.wait_for_timeout(300)
    check("Escape does not close it", pg.evaluate("!!document.getElementById('wt-hold')"))
    hit = pg.evaluate("(()=>{const b=document.querySelector('.views button[data-view=setup]').getBoundingClientRect();const e=document.elementFromPoint(b.x+b.width/2,b.y+b.height/2);return !!e.closest('#wt-hold')})()")
    check("a press where a section's button was lands on the hold", hit)
    board["down"] = True
    pg.wait_for_timeout(2500)
    check("Pung down meanwhile: the hold stays, Starting Pung again alive", pg.evaluate("!!document.getElementById('wt-hold') && document.querySelector('#wt-hold li.n')?.innerText.includes('Starting Pung again')"))
    check("and no offline bar under it", pg.evaluate("getComputedStyle(document.getElementById('offline')).display === 'none'"))
    board["down"] = False
    board["tasks"] = []  # (a Pung just started again answers before it has taken its task up)
    pg.wait_for_timeout(2500)
    check("an empty board for a moment: the hold stays, and is read fast", pg.evaluate("!!document.getElementById('wt-hold') && !document.querySelector('#wt-hold .wt-result')"))
    board["tasks"] = [dict(hold, at=2, step="Restarting Live with your Set", elapsed_s=80, late=True)]
    check("late: taking longer than usual, still working", until(pg, "document.getElementById('wt-hold')?.innerText.includes('taking longer than usual, still working')", 8))
    board["tasks"] = [dict(hold, state="done", at=3, step="", result="Live is back with your Set: the new instruments are in its browser under Pung")]
    check("the outcome, with one button", until(pg, "document.getElementById('wt-hold')?.innerText.includes('Live is back with your Set') && document.querySelectorAll('#wt-hold button').length === 1", 6))
    pg.click("#wt-hold [data-wt-read]")
    check("OK closes it", until(pg, "!document.getElementById('wt-hold')", 3))
    ctx.unroute("**/api/tasks")
    ctx.unroute("**/api/catalog")

    if MAC:
        computer(p, b)
        print("\n" + ("all held" if not fails else f"{len(fails)} failed: " + "; ".join(fails)))
        sys.exit(1 if fails else 0)

    print("3. the real Apply on the stand-in" + (" (left out: --no-apply)" if NO_APPLY else ""))
    # no Live there: the save has nothing to save, Pung starts again, and Live is not restarted, which the hold must say
    pending["on"] = True
    ctx.route("**/api/catalog", catalog)
    pg.reload(wait_until="load")
    read_any(pg)
    pg.click(".views button[data-view=modules]")
    if NO_APPLY:
        pass
    elif until(pg, "!!document.getElementById('mod-apply') && !document.getElementById('mod-apply').disabled", 12):
        pg.click("#mod-apply")
        check("the hold stands at once, from the machine's own board", until(pg, "!!document.getElementById('wt-hold')", 4))
        tk = json.load(urllib.request.urlopen(B + "/api/tasks", timeout=5))
        live = [t for t in tk.get("tasks", []) if t.get("id") == "live"]
        check("the board holds Live for the Apply", bool(live) and live[0]["kind"] == "apply", tk)
        ended = until(pg, "!!document.querySelector('#wt-hold .wt-result')", 60)
        check("through Pung's restart to its outcome, said with one button",
              ended and pg.evaluate("document.querySelectorAll('#wt-hold button').length === 1"), pg.evaluate("document.getElementById('wt-hold')?.innerText"))
        print("     it said: " + (pg.evaluate("document.querySelector('#wt-hold .wt-result')?.innerText") or "").replace("\n", " "))
        if ended:
            pg.click("#wt-hold [data-wt-read]")
            pg.reload(wait_until="load")
            pg.wait_for_timeout(2500)
            check("read once: a reload does not show it again", not pg.evaluate("!!document.getElementById('wt-hold')"))
        tk = json.load(urllib.request.urlopen(B + "/api/tasks", timeout=5))
        check("Live is free again", not any(t.get("state") == "running" for t in tk.get("tasks", [])), tk)
    else:
        check("the Restart Live button is there to press", False)

    if UI_ONLY:
        b.close()
        print("\n" + ("all held" if not fails else f"{len(fails)} failed: " + "; ".join(fails)))
        sys.exit(1 if fails else 0)
    print("4. files sent: an import with its progress, a second drop that joins it, the outcome in rows")
    ctx.add_init_script("""(() => {
      // the stand-in answers at once: each send is held a second and a half, as a large file over a home network is
      const send = XMLHttpRequest.prototype.send;
      XMLHttpRequest.prototype.send = function (b) { const x = this; setTimeout(() => send.call(x, b), 1500); };
    })();""")
    import os, tempfile
    tmp = tempfile.mkdtemp()
    def preset(name, mod="braids"):
        f = os.path.join(tmp, name + ".json")
        open(f, "w").write(json.dumps({"name": name, "module": mod, "state": {}}))
        return f
    a1, a2, bad = preset("Wait Test A"), preset("Wait Test B"), os.path.join(tmp, "Not a preset.json")
    open(bad, "w").write("hello")
    # (one preset of Braids first, so that its section, and its Import, are shown)
    urllib.request.urlopen(urllib.request.Request(B + "/api/sounds/braids/import", data=json.dumps({"name": "Wait Seed", "module": "braids", "state": {}}).encode()), timeout=5)
    pg.reload(wait_until="load")
    read_any(pg)
    pg.click(".views button[data-view=library]")
    pg.wait_for_selector('input[data-import="braids"]', state="attached", timeout=15000)
    pg.set_input_files('input[data-import="braids"]', [a1, bad])
    check("sending says the file and 1 of 2", until(pg, "(document.querySelector('.wt-send')||{}).innerText?.includes('Sending Wait Test A.json') && document.querySelector('.wt-send').innerText.includes('1 of 2')", 3),
          pg.evaluate("(document.querySelector('.wt-send')||{}).innerText"))
    check("and asks to keep the page open", "Keep this page open" in (pg.evaluate("(document.querySelector('.wt-send')||{}).innerText") or ""))
    ev = pg.evaluate("(() => { const e = new Event('beforeunload', {cancelable: true}); dispatchEvent(e); return e.defaultPrevented; })()")
    check("closing the page meanwhile is asked about", ev is True)
    pg.set_input_files('input[data-import="braids"]', [a2])
    check("a second drop joins the same queue (of 3), never beside it", until(pg, "(document.querySelector('.wt-send')||{}).innerText?.includes('of 3')", 3)
          and pg.evaluate("document.querySelectorAll('.wt-send').length") == 1, pg.evaluate("(document.querySelector('.wt-send')||{}).innerText"))
    done = until(pg, "!!document.querySelector('.wt-send .wt-rows')", 15)
    txt = pg.evaluate("(document.querySelector('.wt-send')||{}).innerText") or ""
    check("the outcome: 2 presets added, a row per file, the bad one with why", done and "2 presets added" in txt and "Not a preset.json" in txt and "not a preset file" in txt.lower(), txt)
    check("no dots strung in it", "·" not in txt, txt)
    ev = pg.evaluate("(() => { const e = new Event('beforeunload', {cancelable: true}); dispatchEvent(e); return e.defaultPrevented; })()")
    check("and the page may be closed again", ev is False)
    got = json.load(urllib.request.urlopen(B + "/api/library", timeout=5))
    names = [r.get("name") for m in got["modules"] if m["id"] == "braids" for r in m.get("user", [])]
    check("both presets are on the stand-in", "Wait Test A" in names and "Wait Test B" in names, names)
    for n in ["Wait Test A", "Wait Test B", "Wait Seed"]:  # (the stand-in as it was)
        try:
            urllib.request.urlopen(urllib.request.Request(B + "/api/library/braids/delete", data=json.dumps({"name": n}).encode(), headers={"Content-Type": "application/json"}), timeout=5)
        except Exception:
            pass

    print("5. a preset's Load into a device: said while it goes in, then how it ended")
    if any(d.get("module") == "braids" for d in json.load(urllib.request.urlopen(B + "/api/devices", timeout=5)).get("devices", [])):
        urllib.request.urlopen(urllib.request.Request(B + "/api/sounds/braids/import", data=json.dumps({"name": "Wait Load", "module": "braids", "state": {}}).encode()), timeout=5)
        ctx.add_init_script("""(() => {
          const f = window.fetch.bind(window);
          window.fetch = (u, o) => /sounds\/keep/.test(String(u)) ? new Promise((r) => setTimeout(() => f(u, o).then(r), 2500)) : f(u, o);
        })();""")
        pg.reload(wait_until="load")
        read_any(pg)
        pg.click(".views button[data-view=library]")
        # one device: its button; several: a menu of them (library.js, loadControl)
        pg.wait_for_selector('[data-act="load"], select.lib-load', state="attached", timeout=15000)
        if pg.evaluate("!!document.querySelector('[data-act=\"load\"]')"):
            pg.click('[data-act="load"]')
        else:
            v = pg.evaluate("[...document.querySelector('select.lib-load').options].map(o => o.value).find(v => v.startsWith('dev:'))")
            pg.select_option("select.lib-load", v)
        check("Loading Wait Load is said while it goes in", until(pg, "(document.querySelector('.wt-send')||{}).innerText?.includes('Loading Wait Load')", 2),
              pg.evaluate("(document.querySelector('.wt-send')||{}).innerText"))
        check("then Loaded Wait Load", until(pg, "(document.querySelector('.wt-send')||{}).innerText?.includes('Loaded Wait Load')", 8),
              pg.evaluate("(document.querySelector('.wt-send')||{}).innerText"))
        urllib.request.urlopen(urllib.request.Request(B + "/api/library/braids/delete", data=json.dumps({"name": "Wait Load"}).encode(), headers={"Content-Type": "application/json"}), timeout=5)
    else:
        print("     (no Braids device on this Pung: a device without Live is made through its devices.sock; skipped)")
    b.close()

print("\n" + ("all held" if not fails else f"{len(fails)} failed: " + "; ".join(fails)))
sys.exit(1 if fails else 0)
