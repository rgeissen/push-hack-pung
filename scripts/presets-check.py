#!/usr/bin/env python3
"""scripts/presets-check.py <a Pung's page, e.g. http://192.168.0.52:7720> [--real] [--js=src/web/library.js]: the player's own presets list
(Presets, Local), pressed with a real pointer (Playwright; WebKit). The owner, 2026-12-08: "should we mark original
unchanged presets taken from the global network", and why a Move's list shows no waveforms.

First with the list stood in for (page.route on /api/library and /api/clips/want; on a Move /api/schwung/slots too,
so no instrument is in a slot), on any Pung's page:

  Made by       a column of its own: the maker, with the network's mark, of a preset taken as it came; "the network"
                where no maker is known; "you" for the player's own; "factory" for an instrument's own; on a narrow
                screen only a maker who is not the player is said
  recordings    (a Move) a preset taken as it came is heard by its maker's recording from the index - its waveform
                drawn, its press playing it - while the player's own has nothing to hear here and says why

  instruments   every preset of yours counted, how many are shown and why fewer (a Move's "In your slots"), a row of
                the instruments with presets, a press listing one alone (in a slot or not), a second press undoing it

--js=<file> serves the page's library.js from this tree (a check before any Pung serving it is installed).
With --real (a Move): the list as the Move has it - every preset that came from the network named for its maker, and
the waveforms drawn from their makers' recordings.
Exits 1 on any failed check."""
import json
import re
import sys
from playwright.sync_api import sync_playwright

ok = True


def check(name, cond, more=""):
    global ok
    print(("ok   " if cond else "FAIL ") + name + (f" ({more})" if more and not cond else ""))
    ok = ok and bool(cond)


REC = "c04d27af179f4a64385f2901aed5910b4616eb3cb542b5259a4677d8e01cc361"  # a Lucy Blake preset the index has a recording of
WAVE = "ttnqnjgsonntnlniiqoinmc632rqqszoorqjsriqonpvrqqqm74432ge8cebhjdfc8fgadcced8dd9632222222222332321232222221221100000100000"
LIB = {"ok": True, "modules": [{"id": "vivace", "name": "Vivace", "type": "sound_generator", "installed": True, "named": 0, "devices": [],
       "favourites": [{"source": "factory", "bank": "Factory", "index": 2, "name": "Glass Pad"}],
       "user": [{"name": "Mine", "tags": [], "tagged": []},
                {"name": "Taken", "tags": [], "tagged": [], "made": {"by": "Lucy Blake", "net": True, "id": REC}},
                {"name": "Taken Unknown", "tags": [], "tagged": [], "made": {"net": True}}]}]}


def clips(route):
    items = json.loads(route.request.post_data or "{}").get("items", [])
    out = []
    for it in items:
        c = {"module": it["module"], "name": it["name"], "state": "none"}
        if it["name"] == "Taken":
            c.update(state="kept", id=REC, wave=WAVE, seconds=6, from_="maker", url=f"https://index.pung.live/v1/index/clip/{REC}.aac")
            c["from"] = c.pop("from_")
        elif it["name"] == "Mine":
            c["why"] = "no recording here"
        out.append(c)
    route.fulfill(status=200, content_type="application/json", body=json.dumps({"ok": True, "clips": out}))


def painted(pg, name):
    return pg.evaluate("""(n) => { const li = [...document.querySelectorAll('#lib-list li')].find(l => (l.querySelector('.nm')||{}).textContent === n);
        const cv = li && li.querySelector('canvas.lib-wf'); if (!cv || !cv.width) return false;
        const d = cv.getContext('2d').getImageData(0, 0, cv.width, cv.height).data; for (let i = 3; i < d.length; i += 4) if (d[i]) return true; return false; }""", name)


def row(pg, name, exact=True):
    return pg.locator("#lib-list li").filter(has=pg.locator(".nm", has_text=re.compile("^" + re.escape(name) + ("$" if exact else ""))))


def main():
    args = [a for a in sys.argv[1:] if not a.startswith("--")]
    base = args[0].rstrip("/") if args else sys.exit(__doc__)
    real = "--real" in sys.argv
    with sync_playwright() as p:
        b = p.webkit.launch()
        pg = b.new_page(viewport={"width": 1440, "height": 1000})
        errors, audio = [], []
        pg.on("pageerror", lambda e: errors.append(str(e)))
        pg.on("response", lambda r: "/v1/index/clip/" in r.url and audio.append(r.status))
        # --js=<library.js>: the page's script from this tree, before a Pung that serves it is installed anywhere
        js = next((a.split("=", 1)[1] for a in sys.argv[1:] if a.startswith("--js=")), "")
        if js:
            src = open(js, encoding="utf-8").read()
            pg.route(re.compile(r".*/library\.js(\?.*)?$"), lambda r: r.fulfill(status=200, content_type="application/javascript", body=src))
        if not real:
            pg.route(re.compile(re.escape(base) + r"/api/library$"), lambda r: r.fulfill(status=200, content_type="application/json", body=json.dumps(LIB)))
            pg.route(re.compile(re.escape(base) + r"/api/clips/want$"), clips)
            pg.route(re.compile(re.escape(base) + r"/api/schwung/slots(\?.*)?$"), lambda r: r.fulfill(status=200, content_type="application/json",
                     body=json.dumps({"ok": True, "set": "Check", "slots": [{"slot": n, "channel": n, "comps": []} for n in range(1, 5)]})))
        pg.goto(base + "/#library")
        pg.reload()
        pg.wait_for_selector("#lib-list", timeout=20000)
        pg.wait_for_timeout(1500)
        move = pg.evaluate("document.documentElement.dataset.kind") == "move"
        allb = pg.locator('#library-view [data-show="all"]')
        if allb.count() and allb.is_visible():
            allb.click()   # (every instrument, not only those in a slot or with presets)
        pg.wait_for_selector("#lib-list li.cols", timeout=20000)
        pg.wait_for_timeout(2500)
        if not real:
            heads = pg.locator(".lib-cols").first.inner_text().upper()
            check("Made by: the column is named", "MADE BY" in heads, heads)
            t = row(pg, "Taken").locator(".lib-made")
            check("Made by: a preset taken as it came names its maker, with the network's mark", "Lucy Blake" in t.inner_text() and t.locator(".net-mark").count() == 1)
            check("Made by: one whose maker is not known says the network", "the network" in row(pg, "Taken Unknown").locator(".lib-made").inner_text())
            check("Made by: the player's own says you", row(pg, "Mine").locator(".lib-made").inner_text().strip() == "you")
            check("Made by: an instrument's own says factory", row(pg, "Glass Pad", exact=False).locator(".lib-made").inner_text().strip() == "factory")
            x = pg.evaluate("""() => { const h = [...document.querySelector('.lib-cols').children].map(e => Math.round(e.getBoundingClientRect().left));
                                     const r = [...document.querySelector('#lib-list li.cols').children].map(e => Math.round(e.getBoundingClientRect().left));
                                     return [h[4], r[4]]; }""")
            check("Made by: it stands under its column's name", abs(x[0] - x[1]) <= 6, str(x))
            if move:
                check("recordings: a taken preset's waveform is drawn from its maker's recording", painted(pg, "Taken"))
                none = lambda n: pg.evaluate("""(n) => { const li = [...document.querySelectorAll('#lib-list li')].find(l => (l.querySelector('.nm')||{}).textContent === n);
                    const cv = li && li.querySelector('canvas.lib-wf'); return !!cv && cv.classList.contains('none'); }""", n)
                check("recordings: the player's own has none to draw (a flat line, marked none)", none("Mine") and not none("Taken"))
                tb = row(pg, "Taken").locator(".lib-pp")
                check("recordings: a taken preset's press plays its recording", tb.is_enabled() and tb.get_attribute("data-act") == "play")
                check("recordings: the player's own cannot be heard here, and says how", row(pg, "Mine").locator(".lib-pp").is_disabled())
                tb.click()
                pg.wait_for_timeout(2500)
                check("recordings: the press fetched its maker's recording", 200 in audio, str(audio))
                check("recordings: the dock says whose recording it is", "Lucy Blake's recording" in pg.locator("#pung-dock").inner_text())
            if move:
                # the instrument in a slot (the owner's Move, 2026-12-08: "if i press the play button ... nothing sounds
                # and i also don't see the play bar"): the press plays the recording in the player at the foot, and
                # Load into Slot n beside it puts it into Schwung
                loads = []
                def slot4(route):
                    route.fulfill(status=200, content_type="application/json", body=json.dumps({"ok": True, "set": "Check", "slots": [
                        {"slot": n, "channel": n, "comps": [{"comp": "synth", "module": "vivace", "name": "Vivace", "kind": "sound"}] if n == 4 else []} for n in range(1, 5)]}))
                def load(route):
                    loads.append(json.loads(route.request.post_data or "{}"))
                    route.fulfill(status=200, content_type="application/json", body=json.dumps({"ok": True}))
                pg.unroute(re.compile(re.escape(base) + r"/api/schwung/slots(\?.*)?$"))
                pg.route(re.compile(re.escape(base) + r"/api/schwung/slots(\?.*)?$"), slot4)
                pg.route(re.compile(re.escape(base) + r"/api/schwung/load$"), load)
                audio.clear()
                pg.reload()
                pg.wait_for_selector("#lib-list li.cols", timeout=20000)
                pg.wait_for_timeout(2500)
                tb = row(pg, "Taken").locator(".lib-pp")
                check("in a slot: the press is for hearing it", tb.get_attribute("data-act") == "play")
                tb.click()
                pg.wait_for_timeout(2500)
                dock = pg.locator("#pung-dock")
                check("in a slot: the press plays its recording, and the player shows at the foot", 200 in audio and dock.is_visible() and "Taken" in dock.inner_text(), str(audio))
                lb = row(pg, "Taken").locator('[data-act="slotplay"]')
                check("in a slot: Load into Slot 4 stands beside it", lb.count() == 1 and "Slot 4" in lb.inner_text())
                lb.click()
                pg.wait_for_timeout(800)
                check("in a slot: Load into Slot 4 puts it into Schwung's slot", loads and loads[-1].get("slot") == 4 and loads[-1].get("name") == "Taken", str(loads))
                # nothing in the row's last column runs into anything else, nor past the row (the owner's screenshot,
                # 2026-12-08: "look at the last column - overlapping information")
                clash = pg.evaluate("""() => { const li = [...document.querySelectorAll('#lib-list li.cols')].find(l => l.querySelector('[data-act=slotplay]'));
                    const acts = li.querySelector('.lib-acts'), box = acts.getBoundingClientRect(), kids = [...acts.children].map(e => e.getBoundingClientRect());
                    let bad = 0; kids.forEach((a, i) => { if (a.left < box.left - 1 || a.right > box.right + 1) bad++; kids.slice(i + 1).forEach(b => { if (a.right > b.left + 1 && b.right > a.left + 1) bad++; }); });
                    const star = li.querySelector('.star').getBoundingClientRect(); if (box.right > star.left + 1) bad++; return bad; }""")
                check("in a slot: the last column holds Load, Collect, Rename and Delete without one running into another", clash == 0, str(clash))
                mb = row(pg, "Mine").locator(".lib-pp")
                check("in a slot: one with no recording says why, and where to play it", mb.is_disabled() and "Slot 4" in (mb.get_attribute("title") or ""), mb.get_attribute("title") or "")
            if move:
                # two Vivaces, in Slots 1 and 4: the player chooses where (the owner: "can i then select where to load")
                def two(route):
                    route.fulfill(status=200, content_type="application/json", body=json.dumps({"ok": True, "set": "Check", "slots": [
                        {"slot": n, "channel": n, "comps": [{"comp": "synth", "module": "vivace", "name": "Vivace", "kind": "sound"}] if n in (1, 4) else []} for n in range(1, 5)]}))
                pg.unroute(re.compile(re.escape(base) + r"/api/schwung/slots(\?.*)?$"))
                pg.route(re.compile(re.escape(base) + r"/api/schwung/slots(\?.*)?$"), two)
                pg.reload()
                pg.wait_for_selector("#lib-list li.cols", timeout=20000)
                pg.wait_for_timeout(2500)
                sel = row(pg, "Taken").locator("select.lib-load")
                opts = [o.inner_text() for o in sel.locator("option").all()] if sel.count() else []
                check("two slots: one menu offers both", opts == ["Load into…", "Slot 1", "Slot 4"], str(opts))
                n0 = len(loads)
                sel.select_option("slot:1:synth")
                pg.wait_for_timeout(800)
                check("two slots: the one chosen is where it goes", len(loads) == n0 + 1 and loads[-1].get("slot") == 1 and loads[-1].get("name") == "Taken", str(loads[-1:]))
                check("two slots: the menu stands ready again", sel.input_value() == "")
            # the instruments (the owner, 2026-12-09: "Why does it say in 4 instruments and then i only see vivace presets
            # and I also cannot filter by instrument as on the global page"): two instruments, on a Move none in a slot
            two = {"ok": True, "modules": LIB["modules"] + [{"id": "tablor", "name": "Tablor", "type": "sound_generator", "installed": True,
                   "named": 0, "devices": [], "favourites": [], "user": [{"name": "Tab One", "tags": [], "tagged": []}, {"name": "Tab Two", "tags": [], "tagged": []}]}]}
            pg.unroute(re.compile(re.escape(base) + r"/api/library$"))
            pg.route(re.compile(re.escape(base) + r"/api/library$"), lambda r: r.fulfill(status=200, content_type="application/json", body=json.dumps(two)))
            pg.unroute(re.compile(re.escape(base) + r"/api/schwung/slots(\?.*)?$"))
            pg.route(re.compile(re.escape(base) + r"/api/schwung/slots(\?.*)?$"), lambda r: r.fulfill(status=200, content_type="application/json",
                     body=json.dumps({"ok": True, "set": "Check", "slots": [{"slot": n, "channel": n, "comps": []} for n in range(1, 5)]})))
            pg.reload()
            pg.wait_for_selector("#lib-filter [data-instr]", timeout=20000)
            pg.wait_for_timeout(2000)
            status = lambda: pg.locator("#lib-status").inner_text()
            listed = lambda: sorted(pg.evaluate("[...document.querySelectorAll('#lib-list li .nm')].map(e => e.textContent)"))
            check("instruments: the count says every preset of yours", "5 presets of yours, in 2 instruments" in status(), status())
            if move:
                check("instruments: on a Move the count says how many are shown, and why fewer", "0 shown" in status() and "slots" in status(), status())
            chips = pg.evaluate("[...document.querySelectorAll('#lib-filter [data-instr]')].map(e => e.textContent)")
            check("instruments: a row of them, each with how many presets", chips == ["Vivace3", "Tablor2"], str(chips))
            pg.locator('#lib-filter [data-instr="tablor"]').click()
            pg.wait_for_timeout(600)
            check("instruments: a press lists that one alone, in a slot or not", listed() == ["Tab One", "Tab Two"] and "2 shown (Tablor)" in status(), f"{listed()} | {status()}")
            pg.locator('#lib-filter [data-instr="tablor"]').click()
            pg.wait_for_timeout(600)
            check("instruments: pressed again, the view is as it was", pg.locator('#lib-filter [data-instr][aria-pressed="true"]').count() == 0 and "Tab One" not in listed() or not move and "Tab One" in listed(), f"{listed()}")
            if allb.count() and allb.is_visible():
                allb.click()
                pg.wait_for_timeout(800)
            pg.set_viewport_size({"width": 390, "height": 860})
            pg.wait_for_timeout(500)
            check("narrow: the maker is said, you is not", row(pg, "Taken").locator(".lib-made").is_visible() and not row(pg, "Mine").locator(".lib-made").is_visible())
        else:
            made = pg.locator("#lib-list .lib-made.net")
            n = made.count()
            check("real: presets from the network are named for their maker", n > 0 and all("the network" not in made.nth(i).inner_text() for i in range(min(n, 50))), str(n))
            drawn = pg.evaluate("""() => [...document.querySelectorAll('#lib-list canvas.lib-wf')].filter(cv => { if (!cv.width) return false;
                const d = cv.getContext('2d').getImageData(0, 0, cv.width, cv.height).data; for (let i = 3; i < d.length; i += 4) if (d[i]) return true; return false; }).length""")
            check("real: their waveforms are drawn from their makers' recordings", drawn >= min(n, 10), f"{drawn} drawn of {n}")
        real_errors = [e for e in errors if "due to access control checks" not in e]
        check("no error on the page", not real_errors, "; ".join(real_errors))
        b.close()
    sys.exit(0 if ok else 1)


if __name__ == "__main__":
    main()
