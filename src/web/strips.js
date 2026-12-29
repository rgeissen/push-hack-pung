// strips.js: an instrument as strips, one under the other: the compartments its player chose (src/strips.go).
//
// Over the strips a bar: a chip for each one shown, in order (its cross hides it, with Undo; a drag, or Alt and the
// arrows, moves it), Add (the list of all of them: compartments.js), the map of the whole instrument, and the way back
// to the maker's view. Each strip is a canvas of its own with its own stream (window.js): a press on its arrows or its
// map is Pung's to answer, and what is shown comes back from there, whoever changed it: this page, a strip, another
// window, another of the player's deployments. Nothing is decided here but what a hand did.
//
//   PungStrips.mount({root, device, faces, say, native, plates, switcher, sounded, hosted, sized}) -> {sounds, typed, undo, makers, faceplates, focus, shown, stop}
//
// undoKeys: false where the page around it answers Cmd Z itself (the Rack: the last thing done, there or here).
// switcher: Panel | Sounds stands in the bar (a page that has no such switch of its own: a window with nothing but the
// strips). sounded(on): the sounds were opened or closed, from here or from inside (Enter in a strip; the list's own ways out).
//
// hosted: the page is a plug-in's window in a host (Live, REAPER, Logic): what a strip sets is the host's own gesture, and
// the list of compartments has the whole window. sized(sounds): what the page shows may have another height now.
//
// native: what the page is in, where it is in an app (the iPad's: ios/shared/Rack/PanelView.swift): {height(h), add(rect),
// undo(text), held(places, chips)}: the app gives the page its height, shows the list in a popover of its own, says what can
// be undone, and scrolls with a drag that starts in none of the places (in the chips: with one that goes up or down).
(() => {
  "use strict";
  const MANY = 12;
  // the faceplates' look on a light page is chosen beside the page's own (app.js, Appearance), for every page of this Pung
  const PLATES = "pung.faceplates", platesKept = () => { try { return localStorage.getItem(PLATES) !== "original"; } catch (e) { return true; } };
  // an instrument whose maker gave it the colours of a place (push.theme({place})) stands in Pung's own, unless its player chose the place's: one choice for all of them
  // (Appearance; the owner, 2026-12-29: Pung's are the default). Never under "pung.places": that is the place switcher's list of deployments (places.js)
  const PLACES = "pung.colours", placesKept = () => { try { return localStorage.getItem(PLACES) === "own"; } catch (e) { return false; } };
  const worn = new Set();
  function wear(p) { // what stands around the pictures in the same tones: the page's own names for them, in the dark and in the light
    if (worn.has(p.name)) return;
    worn.add(p.name);
    const mix = (a, b, t) => "#" + [1, 3, 5].map((i) => Math.round(parseInt(a.slice(i, i + 2), 16) * (1 - t) + parseInt(b.slice(i, i + 2), 16) * t).toString(16).padStart(2, "0")).join("");
    const vars = (r, lit) => `{ --p-panel: ${r[0]}; --p-raise: ${r[1]}; --p-raise2: ${mix(r[1], r[2], lit ? 0.35 : 0.5)}; --p-line: ${r[2]}; --p-ring: ${mix(r[2], r[3], 0.6)}; --p-low: ${mix(r[2], r[3], 0.2)}; --p-fg: ${r[4]}; --p-muted: ${r[3]}; --p-soft: ${mix(r[3], r[4], 0.5)}; }`;
    const at = `[data-place="${CSS.escape(p.name)}"]`, on = (h) => `${h}.ppage${at}, ${h} .pstrips${at}, ${h} .pcomps${at}`, el = document.createElement("style");
    el.textContent = `${on("html")} ${vars(p.light, true)}\n@media (prefers-color-scheme: dark) { ${on("html")} ${vars(p.dark)} }\n${on('html[data-theme="light"]')} ${vars(p.light, true)}\n${on('html[data-theme="dark"]')} ${vars(p.dark)}`;
    document.head.append(el);
  }
  const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]);

  function mount(o) {
    const root = o.root, dev = o.device, native = o.native || null, url = `/api/devices/${dev.n}/strips`;
    root.classList.add("pstrips");
    root.innerHTML = '<div class="phead" hidden></div><div class="pbar" role="toolbar" aria-label="The compartments shown"></div><div class="plist"></div><div class="psounds" hidden></div><div class="psaid" role="status"></div>';
    const top = root.querySelector(".phead"), bar = root.querySelector(".pbar"), list = root.querySelector(".plist"), sbox = root.querySelector(".psounds");
    let doc = null, dead = false, inSounds = false, soundsH = null, barHtml = "", before = null, beforeT = 0, height = 0, laid = "", plates = !!o.plates, places = o.places === true;
    const place = () => (places && doc && doc.place) || null;
    function dress() { const p = place(), page = document.documentElement.classList.contains("ppage") && root.id === "strips"; if (p) wear(p); for (const el of page ? [root, document.documentElement] : [root]) { if (p) el.dataset.place = p.name; else delete el.dataset.place; } }
    const slots = new Map(); // id -> {el, handle}
    // (where the focus is, is shown to who moves it with keys: a strip a hand has touched has it too)
    root.addEventListener("pointerdown", () => root.classList.add("byhand"), true);
    const keyed = (e) => { if (e.key === "Tab" || e.key.startsWith("Arrow")) root.classList.remove("byhand"); };
    window.addEventListener("keydown", keyed, true);

    const label = (id) => (doc.comps.find((c) => c.id === id) || { label: id }).label;
    const same = (a, b) => a.length === b.length && a.every((x, i) => x === b[i]);

    // ---- what is shown: asked of Pung, said to it
    let puts = 0; // (said and not answered yet: what a strip's stream still says of before is not listened to)
    // Said one after the other, and only the answer to the last is shown: the answer to one before it put the page back to
    // what that one had said, and the next press then brought a strip hidden in between back (2026-12-24).
    let last = 0, line = Promise.resolve(), kept = null;
    const heard = (d) => { if (!puts) show(d); };
    async function put(view, undo) {
      if (undo) before = { text: undo, view: doc.view.slice() };
      const mine = ++last;
      if (!puts) kept = doc; // (what Pung has, should it say no)
      puts++;
      show(Object.assign({}, doc, { view: view.length ? view : doc.maker })); // (at once; Pung's word follows)
      try {
        const r = await (line = line.catch(() => {}).then(() => fetch(url, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ view }) })));
        const d = await r.json();
        if (!d.ok) throw new Error(d.error || "it was not kept");
        kept = d;
        if (mine === last) { show(d); if (undo) offer(); }
      } catch (e) { if (mine === last) { before = null; show(kept); } if (o.say) o.say("Not kept: " + ((e && e.message) || e)); } finally { puts--; }
    }
    const hide = (id) => { if (doc.view.length > 1) put(doc.view.filter((x) => x !== id), label(id) + " hidden"); };
    const add = (id) => { if (!doc.view.includes(id)) put(doc.view.concat([id])); };
    const maker = () => put([], "Back to the maker's view");
    const makers = (was) => { before = { text: "Back to the maker's view", view: was }; offer(); }; // (pressed in the list)
    function undo() { clearTimeout(beforeT); if (before) { const v = before.view; before = null; put(v); } drawToast(); }
    function offer() {
      clearTimeout(beforeT);
      if (native) { native.undo(before.text); return; }
      beforeT = setTimeout(() => { before = null; drawToast(); }, 6000);
      drawToast();
    }
    function drawToast() {
      let t = root.querySelector(".ptoast");
      if (!before || native) { if (t) t.remove(); return; }
      if (!t) { t = document.createElement("div"); t.className = "ptoast"; t.setAttribute("role", "status"); root.appendChild(t); }
      t.innerHTML = `<span>${esc(before.text)}</span><button>Undo</button>`;
      t.querySelector("button").onclick = undo;
    }

    // ---- the page's stream: every strip's frames over one connection (src/stripstream.go; a browser opens six to a
    // host and no more). A strip has its part of it as a stream of its own: {addEventListener, close, onerror, readyState}.
    const pageName = Math.random().toString(36).slice(2) + Date.now().toString(36), parts = new Map(); // key -> [[type, fn]]
    let es = null, serial = 0, asking = 0, again = 0;
    const hear = (key, type, fn) => es.addEventListener(key + "|" + type, (e) => { if (parts.has(key)) fn(e); });
    function open() {
      if (dead) return;
      es = window.PungWindow.events(`${url}/stream?page=${pageName}${o.hosted ? "&host=1" : ""}`);
      es.addEventListener("page", () => { ready = true; want(); if (card) watch(cardKey); });
      es.addEventListener("head", (e) => { const n = JSON.parse(e.data), v = headAt.v; headAt = n; if (Date.now() - headSent < 600) headAt.v = v; moveHead(); inHand(n.h); steps(); });
      es.addEventListener("moves", (e) => { if (card) card.now(JSON.parse(e.data)); }); // (its own turn just sent is newer than what the stream still says)
      parts.forEach((l, key) => l.forEach(([t, fn]) => hear(key, t, fn)));
      es.onerror = () => {
        ready = false; // (the browser comes back by itself; "page" says it is there again)
        if (dead || es.readyState !== 2) return;
        if (o.say) o.say("Pung does not answer. Waiting for it.");
        clearTimeout(again);
        again = setTimeout(open, 1000);
      };
    }
    let ready = false;
    function want() { // (all that is wanted, once for all that changed in this turn)
      if (asking || !ready || dead) return;
      asking = setTimeout(async () => {
        asking = 0;
        try {
          const r = await fetch(url + "/stream", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ page: pageName, strips: [...parts.keys()] }) });
          if (!r.ok && r.status !== 409) throw new Error(String(r.status)); // (409: its stream is on its way back)
        } catch (e) { if (!dead) setTimeout(want, 500); }
      }, 0);
    }
    function part(id) {
      const key = id + "~" + ++serial, l = [];
      parts.set(key, l);
      if (!es) open(); else want();
      return { readyState: 1, addEventListener(t, fn) { l.push([t, fn]); hear(key, t, fn); }, close() { this.readyState = 2; if (parts.delete(key)) want(); } };
    }

    // ---- the strips
    function strip(id, first) {
      const el = document.createElement("div"), cv = document.createElement("canvas");
      el.className = "pstrip"; el.dataset.id = id;
      cv.tabIndex = 0; cv.setAttribute("aria-label", `${doc.name}, ${label(id)}`); cv.setAttribute("role", "application"); cv.setAttribute("aria-roledescription", "strip");
      el.appendChild(cv);
      const slot = { el, handle: null };
      slots.set(id, slot);
      queueMicrotask(() => { // (in the page by then: a canvas has no width before)
        if (dead || slots.get(id) !== slot) return;
        slot.handle = window.PungWindow.mount({ canvas: cv, device: dev, faces: o.faces, strip: id, app: true, source: () => part(id), held: said, plates: () => plates, place, width: () => list.clientWidth, strips: heard, card: (q) => openCard(id, q), goto: goTo, first, enter: native ? null : () => { sounds(true); }, say: o.say });
      });
      return slot;
    }
    function drop(id) {
      const s = slots.get(id);
      if (!s) return;
      slots.delete(id);
      if (s.handle) s.handle.stop();
      s.el.remove();
    }
    function layStrips() {
      const now = [...list.querySelectorAll(".pstrip:not(.gone)")].map((e) => e.dataset.id), next = doc.view;
      const gone = now.filter((id) => !next.includes(id)), fresh = next.filter((id) => !slots.has(id));
      // one for one in the same place (a strip's arrow): the old one stays in view until the new one has drawn itself
      const swap = gone.length === 1 && fresh.length === 1 && now.indexOf(gone[0]) === next.indexOf(fresh[0]) ? gone[0] : null;
      for (const id of gone) if (id !== swap) drop(id);
      for (const id of fresh) {
        const s = strip(id, swap ? () => { s.el.classList.remove("wait"); drop(swap); measure(); } : null);
        if (swap) s.el.classList.add("wait"); else if (now.length) s.el.classList.add("new");
      }
      if (swap) { // over the old one, unseen
        const old = slots.get(swap).el, s = slots.get(fresh[0]);
        old.classList.add("gone");
        old.after(s.el);
      }
      let at = null;
      for (const id of next) { // in order; an element in its place is not touched (a stream goes on)
        const el = slots.get(id).el, want = at ? at.nextElementSibling : list.firstElementChild;
        const skip = want && want.classList.contains("gone") ? want.nextElementSibling : want;
        if (el !== want && el !== skip) list.insertBefore(el, want);
        at = el;
      }
    }

    // Save, and Panel | Sounds: in the head, or in the bar of an instrument without one
    // one step back, and forward again: whatever was done to the sound, on this page or another (undo.go)
    const ARROW = '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M5.6 3 2.6 6l3 3M2.9 6h6.4a3.9 3.9 0 0 1 0 7.8H6.2"/></svg>';
    const undoHtml = () => `<span class="pundo" role="group" aria-label="Undo and redo">${[["0", "Undo", headAt.u], ["1", "Redo", headAt.r]].map(([k, w, s]) => `<button data-f="u${k}" data-u="${k}" ${s ? "" : "disabled"} title="${w}${s ? " " + esc(s) : ""}" aria-label="${w}${s ? " " + esc(s) : ""}">${ARROW}</button>`).join("")}</span>`;
    async function stepBack(redo) {
      try {
        const r = await (await fetch(`/api/devices/${dev.n}/undo`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ redo: !!redo }) })).json();
        if (r.ok) { headAt.u = r.undo; headAt.r = r.redo; steps(); if (r.took && root.querySelector(".psaid")) root.querySelector(".psaid").textContent = (redo ? "Done again: " : "Taken back: ") + r.took; }
      } catch (e) { if (o.say) o.say("Pung does not answer"); }
    }
    let stepsSaid = "";
    function steps() { // (the buttons as they stand, without a new bar under a finger)
      const j = [headAt.u || "", headAt.r || ""].join("|"); if (j === stepsSaid) return; stepsSaid = j;
      if (doc && bar.hidden !== barHidden()) drawBar();
      root.querySelectorAll(".pundo button").forEach((b) => { const r = b.dataset.u === "1", s = r ? headAt.r : headAt.u, t = (r ? "Redo" : "Undo") + (s ? " " + s : ""); b.disabled = !s; b.title = t; b.setAttribute("aria-label", t); });
    }
    const barHidden = () => (doc.comps.length < 2 && !o.switcher && !(!doc.head && (headAt.u || headAt.r))) || (inSounds && !!doc.head);
    const undoKey = (e) => {
      if (o.hosted || o.undoKeys === false || e.defaultPrevented || !(e.metaKey || e.ctrlKey) || e.altKey || /^(INPUT|TEXTAREA|SELECT)$/.test((e.target || {}).tagName || "") && e.target.type !== "range") return; // (in a host its own keys are its own)
      const k = e.key.toLowerCase(); if (k !== "z" && !(k === "y" && e.ctrlKey)) return;
      e.preventDefault(); e.stopPropagation(); stepBack(k === "y" || e.shiftKey);
    };
    window.addEventListener("keydown", undoKey, true);
    const switchHtml = () => `<button class="pmaker psave" data-f="save" data-save title="Keep the sound as it is now, with your presets" aria-label="Save sound">Save<span class="w"> sound</span></button><span class="psw" role="group" aria-label="Panel or sounds"><button data-f="sw0" data-s="0" aria-pressed="${!inSounds}">Panel</button><button data-f="sw1" data-s="1" aria-pressed="${inSounds}">Sounds</button></span>`;
    // ---- the modulation (modhand.go, moves.js): the source in the hand, a control's card, the way to a control
    let card = null, cardKey = "", handBar = null, handSaid = "";
    const post1 = (path, m) => fetch(url + path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(m) }).catch(() => { /* its stream says how it stands */ });
    const watch = (key) => post1("/stream", { page: pageName, strips: [], moves: key });
    function inHand(j) {
      if (j === handSaid || !window.PungMoves) return;
      handSaid = j;
      if (!handBar) handBar = window.PungMoves.bar(root, { inline: !!native, done: () => post1("/arm", { src: "" }) });
      handBar.show(j ? JSON.parse(j) : null);
      measure();
    }
    function openCard(id, q) {
      closeCard();
      const s = slots.get(id);
      if (!s || !window.PungMoves) return;
      const r = s.el.getBoundingClientRect(), R = root.getBoundingClientRect();
      cardKey = q.key;
      card = window.PungMoves.card({ root, device: dev, key: q.key, native: !!native, top: Math.round(r.bottom - R.top + 6), say: o.say, close: closeCard, said: () => { root.style.minHeight = Math.ceil(card ? card.el.offsetTop + card.el.offsetHeight + 8 : 0) + "px"; measure(); } });
      watch(q.key);
    }
    function closeCard() { if (!card) return; const c = card; card = null; c.stop(); root.style.minHeight = ""; if (ready) watch(""); measure(); }
    let went = 0;
    function goTo(q) { // (every strip of the page hears it: once)
      if (Date.now() - went < 300) return;
      went = Date.now();
      const see = () => { const s = slots.get(q.comp); if (s && !native) s.el.scrollIntoView({ block: "nearest", behavior: "smooth" }); };
      if (doc.view.includes(q.comp)) see(); else { put(doc.view.concat([q.comp])); setTimeout(see, 350); }
    }
    // ---- the head (stripshead.go): Pung's mark, its dot moving with the sound; the sound; the instrument's one control
    let headAt = { l: 0, s: "", v: "" }, headKey = "", headHeld = null, ride = null;
    const MARK = "M20 57V8H36C55.5 8 55.5 34 36 34H20", KNOB = 2 * Math.PI * 9 * 0.75;
    const turned = () => { const h = doc.head, v = parseFloat(headHeld ? headHeld.v : headAt.v); return isNaN(v) ? 0 : Math.max(0, Math.min(1, (v - h.min) / (h.max - h.min))); };
    function drawHead() {
      const h = doc.head; top.hidden = !h; if (!h) return;
      const key = JSON.stringify([h, doc.name, inSounds]);
      if (key !== headKey) {
        headKey = key; ride = null;
        if (native) bar.remove(); // (in an app that names the instrument and its sound itself, the bar stands in this line: the mark, the strips, the control)
        top.innerHTML = `<svg class="pmark" viewBox="3.3 0 64 64" role="img" aria-label="Pung"><mask id="pmk${dev.n}" maskUnits="userSpaceOnUse" x="-8" y="-8" width="88" height="80"><rect x="-8" y="-8" width="88" height="80" fill="#fff"/><circle class="h" r="8.2" fill="#000"/></mask><path class="p" d="${MARK}" mask="url(#pmk${dev.n})"/><circle class="g" r="12"/><circle class="d" r="5.5"/></svg>` +
          (o.switcher ? `<b class="phname">${esc(doc.name)}</b>` : "") + (native ? "" : '<button class="psound" data-h="sounds" title="The sounds"><i></i><span></span><svg viewBox="0 0 8 12" aria-hidden="true"><path d="M2 1.5 6.5 6 2 10.5"/></svg></button>') +
          undoHtml() + `<span class="plife" tabindex="0" role="slider" aria-label="${esc(h.name)}" aria-valuemin="${h.min}" aria-valuemax="${h.max}"><span>${esc(h.name)}</span><svg viewBox="0 0 24 24" aria-hidden="true"><circle class="t" cx="12" cy="12" r="9" stroke-dasharray="${KNOB} 99" transform="rotate(135 12 12)"/><circle class="v" cx="12" cy="12" r="9" transform="rotate(135 12 12)"/><path class="n" d="M12 5.6V9.4"/></svg><b></b><small>${esc(h.unit || "")}</small></span>` + (o.switcher ? switchHtml() : "");
        if (native) { top.classList.add("inline"); top.querySelector(".pmark").after(bar); }
      }
      moveHead();
    }
    function moveHead() {
      if (!doc || !doc.head || top.hidden) return;
      const p = top.querySelector(".pmark .p"); if (!p) return;
      if (!ride) { const q = document.createElementNS("http://www.w3.org/2000/svg", "path"); q.setAttribute("d", "M24 8H36C55.5 8 55.5 34 36 34H24"); const n = q.getTotalLength(); ride = (l) => q.getPointAtLength(n * (0.345 + 0.2 * l)); }
      const at = ride(headAt.l); for (const c of top.querySelectorAll(".pmark circle")) { c.setAttribute("cx", at.x.toFixed(2)); c.setAttribute("cy", at.y.toFixed(2)); }
      top.querySelector(".pmark .g").style.opacity = (0.3 * headAt.l).toFixed(2); top.classList.toggle("sounds", headAt.l > 0.03);
      const nm = top.querySelector(".psound span"); if (nm && nm.textContent !== headAt.s) nm.textContent = headAt.s;
      const f = turned(), life = top.querySelector(".plife"), v = Math.round(doc.head.min + f * (doc.head.max - doc.head.min));
      life.querySelector(".v").setAttribute("stroke-dasharray", `${(KNOB * f).toFixed(2)} 99`); life.querySelector(".n").setAttribute("transform", `rotate(${(-135 + 270 * f).toFixed(1)} 12 12)`); life.querySelector("b").textContent = v; life.setAttribute("aria-valuenow", v);
    }
    let headSent = 0, headWait = 0;
    function headSet(v, now) { // at most thirty a second, the last one always
      const h = doc.head; v = Math.round(Math.max(h.min, Math.min(h.max, v)) * 10) / 10; if (headHeld) headHeld.v = v; else headAt.v = String(v); moveHead(); clearTimeout(headWait);
      const go = () => { headSent = Date.now(); fetch(`/api/devices/${dev.n}/param`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ key: "synth:" + h.key, value: String(v) }) }).catch(() => {}); };
      const left = 33 - (Date.now() - headSent); if (now || left <= 0) go(); else headWait = setTimeout(go, left);
    }
    top.addEventListener("pointerdown", (e) => { const l = e.target.closest(".plife"); if (!l || e.button) return; e.preventDefault(); l.focus({ preventScroll: true }); l.setPointerCapture(e.pointerId); headHeld = { y: e.clientY, x: e.clientX, f: turned(), v: parseFloat(headAt.v) }; l.classList.add("held"); });
    top.addEventListener("pointermove", (e) => { if (!headHeld) return; const h = doc.head; headSet(h.min + (headHeld.f + (headHeld.y - e.clientY + (e.clientX - headHeld.x) * 0.5) / (e.shiftKey ? 640 : 160)) * (h.max - h.min)); });
    const letGo = () => { if (!headHeld) return; const v = headHeld.v; headHeld = null; headAt.v = String(v); headSet(v, true); const l = top.querySelector(".plife"); if (l) l.classList.remove("held"); };
    top.addEventListener("pointerup", letGo); top.addEventListener("pointercancel", letGo);
    top.addEventListener("keydown", (e) => { if (!e.target.closest(".plife")) return; const d = { ArrowUp: 1, ArrowRight: 1, ArrowDown: -1, ArrowLeft: -1, PageUp: 10, PageDown: -10 }[e.key], h = doc.head; if (!d && e.key !== "Home" && e.key !== "End") return; e.preventDefault(); headSet(e.key === "Home" ? h.min : e.key === "End" ? h.max : parseFloat(headAt.v) + d * (h.max - h.min) / 100, true); });
    top.addEventListener("click", (e) => { const b = e.target.closest("button"); if (!b) return; if (b.dataset.u) stepBack(b.dataset.u === "1"); else if (b.dataset.h) sounds(!inSounds); else if ("save" in b.dataset) PungSave(dev.n).then(() => { if (inSounds) sounds(false); }); else if (b.dataset.s) sounds(b.dataset.s === "1"); });

    // ---- the bar
    function drawBar() {
      const c = doc.comps, w = bar.clientWidth || root.clientWidth, many = c.length > MANY, one = doc.view.length < 2;
      bar.hidden = barHidden();
      if (bar.hidden) return;
      const sw = (doc.head ? "" : undoHtml()) + (o.switcher && !doc.head ? switchHtml() : "");
      const kept = bar.querySelector(".pchips"), sx = kept ? kept.scrollLeft : 0, foc = document.activeElement && bar.contains(document.activeElement) ? document.activeElement.dataset.f : null;
      const starts = c.map((x, i) => i > 0 && x.group !== c[i - 1].group);
      const html = inSounds || c.length < 2 ? `<span class="pchips"><b class="pname">${esc(doc.name)}</b></span>${sw}` : `<div class="pchips" role="list">${doc.view.map((id, i) => `<span class="pchip${one ? " one" : ""}" role="listitem" data-id="${esc(id)}"><button class="n" data-f="n${esc(id)}" aria-label="${esc(label(id))}, ${i + 1} of ${doc.view.length} shown${one ? "" : ". Alt and the arrows move it"}">${esc(label(id))}</button>${one ? "" : `<button class="x" data-x="${esc(id)}" data-f="x${esc(id)}" aria-label="Hide ${esc(label(id))}"><svg viewBox="0 0 12 12" aria-hidden="true"><path d="M2.2 2.2 9.8 9.8M9.8 2.2 2.2 9.8"/></svg></button>`}</span>`).join("")}</div>` +
        `<button class="padd" data-f="add" aria-haspopup="dialog" aria-label="Add a compartment"><svg viewBox="0 0 12 12" aria-hidden="true"><path d="M6 1.5v9M1.5 6h9"/></svg>${w > 470 ? "Add" : ""}</button>` +
        (w > 520 ? `<span class="pmap${many ? " many" : ""}" role="group" aria-label="Every compartment">${c.map((x, i) => { const on = doc.view.includes(x.id); const t = esc(!on ? "Add " + x.label : one ? x.label + ", the one shown" : "Hide " + x.label); return `<button data-m="${esc(x.id)}" data-f="m${esc(x.id)}" class="${on ? "on" : ""}${starts[i] ? " g" : ""}" title="${t}" aria-label="${t}" aria-pressed="${on}"><i></i></button>`; }).join("")}</span>` : "") +
        (w > 760 ? `<span class="pcnt">${doc.view.length} of ${c.length}</span>` : "") +
        (w > 860 && !same(doc.view, doc.maker) ? '<button class="pmaker" data-f="maker">The maker\'s view</button>' : "") + sw;
      if (html !== barHtml || !kept) { barHtml = bar.innerHTML = html; } // (made anew under a finger, a press would be lost: a click needs the button it began on)
      const ch = bar.querySelector(".pchips");
      ch.scrollLeft = sx;
      ch.classList.toggle("more", ch.scrollWidth > ch.clientWidth + 2);
      if (foc) { const f = [...bar.querySelectorAll("[data-f]")].find((e) => e.dataset.f === foc); if (f) f.focus({ preventScroll: true }); }
    }
    // a compartment just added, by the list, the map or a strip's arrow: its chip in sight
    function reveal(id) {
      const ch = bar.querySelector(".pchips"), c = id && ch && [...ch.children].find((x) => x.dataset.id === id);
      if (!c) return;
      const a = c.offsetLeft - ch.offsetLeft, over = a + c.offsetWidth + 24 - ch.clientWidth;
      if (a < ch.scrollLeft || over > ch.scrollLeft) ch.scrollTo({ left: Math.max(0, a < ch.scrollLeft ? a - 24 : over), behavior: "smooth" });
    }
    bar.addEventListener("click", (e) => {
      const b = e.target.closest("button");
      if (!b || moved) return;
      if (b.dataset.u) stepBack(b.dataset.u === "1");
      else if ("save" in b.dataset) PungSave(dev.n).then(() => { if (inSounds) sounds(false); }); // (a sound tried in the list is the one saved: Pung closes the list)
      else if (b.dataset.s) sounds(b.dataset.s === "1");
      else if (b.dataset.x) hide(b.dataset.x);
      else if (b.dataset.m) { // a dot of the map shows its compartment, and hides one shown (the owner on his iPad, 2026-12-22)
        // (of an instrument with many they are strokes no finger finds: there the map opens the list)
        if (doc.comps.length > MANY && e.pointerType !== "mouse" && matchMedia("(pointer: coarse)").matches) openList(b.parentElement);
        else if (doc.view.includes(b.dataset.m)) hide(b.dataset.m);
        else add(b.dataset.m);
      }
      else if (b.classList.contains("pmaker")) maker();
      else if (b.classList.contains("padd")) openList(b);
      else if (b.classList.contains("n")) { const s = slots.get(b.closest(".pchip").dataset.id); if (s) s.el.scrollIntoView({ block: "nearest", behavior: "smooth" }); }
    });
    bar.addEventListener("keydown", (e) => {
      const chip = e.target.closest(".pchip"), id = chip && chip.dataset.id, i = id ? doc.view.indexOf(id) : -1;
      if (i < 0) return;
      const d = e.key === "ArrowLeft" ? -1 : e.key === "ArrowRight" ? 1 : 0;
      if (e.altKey && d) { e.preventDefault(); const to = i + d; if (to >= 0 && to < doc.view.length) { const v = doc.view.slice(); v.splice(i, 1); v.splice(to, 0, id); put(v); } }
      else if ((e.key === "Delete" || e.key === "Backspace") && doc.view.length > 1) { e.preventDefault(); hide(id); }
    });
    // a chip dragged along the bar: with a mouse at once; with a finger too, but where the chips are more than fit a
    // finger's way scrolls them, and a chip is lifted by holding it
    let drag = null, moved = false;
    bar.addEventListener("pointerdown", (e) => {
      const chip = e.target.closest(".pchip"), ch = bar.querySelector(".pchips");
      moved = false;
      if (!chip || e.target.closest(".x") || doc.view.length < 2 || e.button) return;
      const scrolls = e.pointerType === "touch" && ch.scrollWidth > ch.clientWidth + 2;
      drag = { id: chip.dataset.id, x: e.clientX, view: doc.view.slice(), lifted: !scrolls, sx: ch.scrollLeft, t: 0, pid: e.pointerId };
      if (scrolls) drag.t = setTimeout(() => { if (drag) { drag.lifted = true; mark(true); } }, 260);
    });
    const mark = (on) => { const c = drag && [...bar.querySelectorAll(".pchip")].find((x) => x.dataset.id === drag.id); if (c) c.classList.toggle("lift", on); };
    window.addEventListener("pointermove", onMove);
    window.addEventListener("pointerup", onUp);
    window.addEventListener("pointercancel", onUp);
    function onMove(e) {
      if (!drag || e.pointerId !== drag.pid) return;
      const dx = e.clientX - drag.x;
      if (!drag.lifted) { if (Math.abs(dx) > 6) { clearTimeout(drag.t); moved = true; bar.querySelector(".pchips").scrollLeft = drag.sx - dx; } return; }
      if (!moved && Math.abs(dx) < 6) return;
      moved = true;
      drag.at = e.clientX;
      if (!drag.edge) drag.edge = setInterval(edge, 16);
      order();
    }
    // held at an end of the row, where more chips are than fit: the row goes on under it
    function edge() {
      const ch = bar.querySelector(".pchips"), r = ch.getBoundingClientRect(), d = drag.at < r.left + 28 ? -7 : drag.at > r.right - 28 ? 7 : 0, was = ch.scrollLeft;
      if (!d) return;
      ch.scrollLeft += d;
      if (ch.scrollLeft !== was) order();
    }
    function order() {
      const e = { clientX: drag.at }, cs = [...bar.querySelectorAll(".pchip")];
      let at = 0;
      cs.forEach((c, k) => { const r = c.getBoundingClientRect(); if (e.clientX > r.left + r.width / 2) at = k; });
      const v = drag.view.filter((x) => x !== drag.id);
      v.splice(Math.min(at, v.length), 0, drag.id);
      if (!same(v, drag.view)) { drag.view = v; doc = Object.assign({}, doc, { view: v }); drawBar(); }
      mark(true);
    }
    function onUp(e) {
      if (!drag || e.pointerId !== drag.pid) return;
      clearTimeout(drag.t); clearInterval(drag.edge);
      const v = drag.view, l = drag.lifted && moved;
      mark(false);
      drag = null;
      if (l) put(v); // (the strips follow when the chip is let go)
      setTimeout(() => { moved = false; }, 0);
    }

    // ---- the list of all of them
    let pop = null;
    function openList(b) {
      if (native) { const r = b.getBoundingClientRect(); native.add({ x: r.left, y: r.top, w: r.width, h: r.height }); return; }
      if (pop) { closeList(); return; }
      pop = document.createElement("div");
      pop.className = "ppop";
      root.appendChild(pop);
      const r = b.getBoundingClientRect(), R = root.getBoundingClientRect();
      if (!o.hosted) { // (in a host's window the list has all of it: strips.css)
      pop.style.left = Math.max(0, Math.min(R.width - 408, r.left - R.left - 150)) + "px";
      pop.style.top = r.bottom - R.top + 8 + "px";
      let sc = root.parentElement; // (to the end of what it scrolls in, or of the window)
      while (sc && !/auto|scroll/.test(getComputedStyle(sc).overflowY)) sc = sc.parentElement;
      pop.style.maxHeight = Math.max(240, Math.min(620, (sc ? sc.getBoundingClientRect().bottom : window.innerHeight) - r.bottom - 22)) + "px";
      }
      window.PungCompartments.mount({ root: pop, device: dev, faces: o.faces, changed: show, maker: makers, plates, place: place(), close: o.hosted ? closeList : null });
      setTimeout(() => document.addEventListener("pointerdown", away, true), 0);
      document.addEventListener("keydown", esc1, true);
    }
    const away = (e) => { if (pop && !pop.contains(e.target) && !e.target.closest(".padd, .pmap")) closeList(); };
    const esc1 = (e) => { if (e.key === "Escape") closeList(); };
    function closeList() { if (pop) { pop.remove(); pop = null; } document.removeEventListener("pointerdown", away, true); document.removeEventListener("keydown", esc1, true); }

    // ---- the page
    let saying = 0, saidLast = "";
    function said() { // the places a drag is the instrument's: said to the app when they changed
      if (!native || saying || dead) return;
      saying = setTimeout(() => {
        saying = 0;
        if (dead) return;
        const hs = inSounds ? [soundsH] : [...slots.values()].map((s) => s.handle), places = hs.filter(Boolean).flatMap((h) => h.held()).map((q) => q.map(Math.round));
        const life = !top.hidden && top.querySelector(".plife"); if (life) { const q = life.getBoundingClientRect(); places.push([q.left, q.top - 4, q.width, q.height + 8].map(Math.round)); } // (a drag on it is its own, no scroll)
        if (card) places.push(...card.places().map((q) => q.map(Math.round)));
        const ch = !inSounds && bar.querySelector(".pchips"), r = ch && ch.getBoundingClientRect(), m = [places, r && r.width ? [r.left, r.top, r.width, r.height].map(Math.round) : []], j = JSON.stringify(m);
        if (j !== saidLast) { saidLast = j; native.held(m[0], m[1]); }
      }, 30);
    }
    function measure() {
      said();
      if (dead) return;
      if (o.sized && doc) o.sized(inSounds);
      const h = Math.ceil(root.getBoundingClientRect().height);
      if (h !== height) { height = h; if (native) native.height(h); }
    }
    function show(d) {
      if (dead || !d || !d.comps || (drag && moved)) return;
      const now = JSON.stringify([d.view, d.comps, d.maker, d.head]), was = doc;
      doc = d; dress();
      if (now !== laid) { // (what the page has laid out: a chip dragged changed the bar alone)
        laid = now;
        layStrips(); drawHead(); drawBar();
        if (was) reveal(d.view.filter((x) => !was.view.includes(x)).pop());
      }
      measure();
    }
    // sounds: the instrument's sounds in the strips' place (true), or the strips (false): the window's own view, which
    // has the sound list (sounds_win.go)
    function sounds(on) {
      if (on === inSounds) return;
      inSounds = on;
      closeCard();
      if (!o.switcher) bar.classList.toggle("off", on);
      list.hidden = on; sbox.hidden = !on;
      if (doc) { drawHead(); drawBar(); }
      if (on) {
        closeList();
        const cv = document.createElement("canvas");
        cv.tabIndex = 0; cv.setAttribute("aria-label", `${dev.name}, its sounds`); cv.setAttribute("role", "application"); cv.setAttribute("aria-roledescription", "list");
        sbox.replaceChildren(cv);
        let open = false; // (closed from inside, by Enter or Escape in it: the strips are back)
        const listed = (l) => { if (l) open = true; else if (open && inSounds && !native) { open = false; sounds(false); const s = slots.get(doc.view[0]); if (s && s.handle) s.handle.focus(); } };
        soundsH = window.PungWindow.mount({ canvas: cv, device: dev, faces: o.faces, app: true, plates: () => plates, place, width: () => sbox.clientWidth, sounds: true, held: said, listed, say: o.say });
        if (!native) cv.focus({ preventScroll: true });
      } else if (soundsH) {
        const h = soundsH;
        soundsH = null;
        h.sounds(false); // (the sound heard is kept, as Panel says: winview.go)
        setTimeout(() => { h.stop(); if (!inSounds) sbox.replaceChildren(); }, 400);
        requestAnimationFrame(() => slots.forEach((s) => s.handle && s.handle.fit()));
      }
      if (o.sounded) o.sounded(on);
      measure();
    }
    const ro = new ResizeObserver(() => { if (doc && !(drag && moved)) drawBar(); slots.forEach((s) => s.handle && s.handle.fit()); if (soundsH) soundsH.fit(); measure(); });
    ro.observe(root);
    (async () => {
      for (let i = 0; !dead; i++) { // (a device just made has its controls a moment later)
        try { const d = await (await fetch(url, { cache: "no-store" })).json(); if (d.ok) { show(d); break; } } catch (e) { /* Pung is starting */ }
        await new Promise((r) => setTimeout(r, i < 20 ? 200 : 1000));
      }
    })();
    if (o.sounds) sounds(true);

    // on a light page: the faceplates light too (true), or as their makers drew them (src/striplight.go)
    function faceplates(on) {
      if (plates === !!on) return;
      plates = !!on;
      slots.forEach((s) => s.handle && s.handle.relight());
      if (soundsH) soundsH.relight();
    }

    // the instruments in the colours of their places, or all of them in Pung's
    function placeColours(on) { if (places === !!on) return; places = !!on; dress(); slots.forEach((s) => s.handle && s.handle.relight()); if (soundsH) soundsH.relight(); }

    return {
      sounds, undo, makers, faceplates, places: placeColours,
      get stats() { const s = inSounds ? { handle: soundsH } : doc && slots.get(doc.view[0]); return (s && s.handle && s.handle.stats) || {}; },
      shown: () => (doc ? doc.view.length : 1),
      focus: () => { const s = inSounds ? { handle: soundsH } : doc && slots.get(doc.view[0]); if (s && s.handle) s.handle.focus(); },
      typed: (k) => { if (soundsH) soundsH.typed(k); },
      stop() {
        window.removeEventListener("keydown", keyed, true); window.removeEventListener("keydown", undoKey, true);
        closeCard(); dead = true; clearTimeout(again); if (es) es.close(); ro.disconnect(); closeList(); if (drag) { clearTimeout(drag.t); clearInterval(drag.edge); drag = null; }
        window.removeEventListener("pointermove", onMove); window.removeEventListener("pointerup", onUp); window.removeEventListener("pointercancel", onUp);
        [...slots.keys()].forEach(drop);
        if (soundsH) soundsH.stop();
      },
    };
  }
  window.PungStrips = { mount, platesKept, PLATES, placesKept, PLACES };

  // ---- the page itself (strips.html)
  const root = document.getElementById("strips");
  if (!root) return;
  const Q = new URLSearchParams(location.search), H = (window.webkit && window.webkit.messageHandlers) || {};
  const post = (m) => H.strips.postMessage(m);
  const native = H.strips ? { height: (h) => post({ op: "height", h }), add: (r) => post(Object.assign({ op: "add" }, r)), undo: (t) => post({ op: "undo", t }), held: (places, chips) => post({ op: "held", places, chips }) } : null;
  if (location.protocol === "pung:" || window.PungInApp) document.documentElement.classList.add("inapp");
  if (!native) { // a window of its own, a browser's or an app's: light or dark as Pung's page has it, there and here at once
    const theme = () => { let t = null; try { t = localStorage.getItem("pung.theme"); } catch (e) { /* the system's */ } if (t === "light" || t === "dark") document.documentElement.setAttribute("data-theme", t); else document.documentElement.removeAttribute("data-theme"); };
    theme();
    window.addEventListener("storage", (e) => { if (e.key === "pung.theme" || e.key === null) theme(); if ((e.key === PLATES || e.key === null) && window.pungWindow) window.pungWindow.faceplates(platesKept()); if ((e.key === PLACES || e.key === null) && window.pungWindow) window.pungWindow.places(placesKept()); });
  }
  // ---- in a host's window (the plug-in's: Live, REAPER, Logic...): the window is the page's height, and everything in it
  // goes with its width (--s: 1 at 960), so dragged larger it is the same page, larger. The plug-in keeps the proportions
  // it was told while a corner is dragged; a compartment more is a taller window, up to most of the screen, then it scrolls.
  const hosted = !native && !!H.device;
  function hostWindow(dev) {
    const W = window.PungWindow, el = document.documentElement, scale = () => Math.max(0.3, window.innerWidth / W.W);
    const grid = () => el.style.setProperty("--s", scale());
    let told = 0, last = window.innerWidth, first = true, t = 0, again = 0;
    el.classList.add("phost");
    grid();
    const say1 = () => {
      const s = scale(), all = (root.getBoundingClientRect().height + (document.getElementById("say") || { offsetHeight: 0 }).offsetHeight) / s + 12;
      const most = Math.max(200, ((window.screen && screen.availHeight) || 900) * 0.82 / s), h = Math.round(Math.min(all, most));
      // (said again, a few times, where the host gave the window another height than the one it was told: a size kept
      // from before, a corner dragged in a host that does not ask the plug-in)
      const right = Math.abs(window.innerHeight / s - told) < 3;
      if (Math.abs(h - told) < 2 && (right || again > 2)) { if (right) again = 0; return; }
      again = Math.abs(h - told) < 2 ? again + 1 : 0;
      told = h;
      W.tell({ op: "size", w: W.W, h, s: first ? W.scaleOf(dev.module) || 1.5 : s });
      first = false;
    };
    const soon = () => { clearTimeout(t); t = setTimeout(say1, 60); };
    window.addEventListener("resize", () => { grid(); if (window.innerWidth !== last) { last = window.innerWidth; if (!first) W.keepScale(dev.module, scale()); } soon(); });
    window.addEventListener("keydown", (e) => { // Command and + or -: a step larger or smaller, where a host's window has no corner
      if (!(e.metaKey || e.ctrlKey) || !["=", "+", "-", "0"].includes(e.key)) return;
      const now = Math.round(scale() * 4) / 4, s = e.key === "0" ? 1.5 : Math.max(0.75, Math.min(2, now + (e.key === "-" ? -0.25 : 0.25)));
      W.keepScale(dev.module, s);
      W.tell({ op: "size", w: W.W, h: told, s });
      e.preventDefault();
    });
    return (sounds) => { if (!sounds) soon(); }; // (the sounds stand in the window as it is: it does not jump to and fro)
  }
  const say = (t) => { const e = document.getElementById("say"); if (e) e.textContent = t || ""; };
  (async () => {
    const dev = await window.PungWindow.wait(Q, say);
    if (!dev) return;
    const sized = hosted ? hostWindow(dev) : null;
    document.title = dev.name || "Pung";
    window.pungWindow = mount({ root, device: dev, faces: await window.PungWindow.faces(), say, native, sounds: Q.get("sounds") === "1", plates: native ? Q.get("plates") === "1" : platesKept(), places: native ? Q.get("places") === "1" : placesKept(), switcher: !native, hosted, sized });
    if (hosted) window.pungWindow.focus();
  })().catch((e) => say("This instrument could not be shown: " + ((e && e.message) || e)));
})();
