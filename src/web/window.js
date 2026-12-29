// window.js: a device's panel, wherever Pung shows one with a pointer on it.
//
// There is one of these, not two. It began as the device's own window in a
// host (docs/PUNG-MACOS.md, "The device's window"): Pung's own view draws the
// device (src/winview.go) and sends each frame as the steps that drew it,
// panel.js draws them again, and what a drag or a press means is decided
// where the Push's controls are decided. The rack's dock (rack.js) shows the
// same panel in a band under the chains, so this file is a thing to MOUNT -
// on the window page's canvas, or on the dock's - and the window page is now
// the smallest of its two callers.
//
//   PungWindow.find({id, n})   which device a page means
//   PungWindow.faces()         the drawing's faces, fetched once
//   PungWindow.mount(opts)     the panel on a canvas; returns a handle
//
// In a host the plugin gives the window page a channel
// (window.webkit.messageHandlers.device): the window's size goes over it, and
// a value Pung wants set as the host's own gesture comes back through here.
// That is the window's alone (opts.page), as is the page's title and the
// scale it is remembered at: a dock is as wide as the band it sits in.
(() => {
  "use strict";
  const W = 960, H = 160;
  const api = (p) => fetch(p, { cache: "no-store" }).then((r) => r.json());
  const host = () => (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.device) || null;
  const tell = (m) => { try { const h = host(); if (h) h.postMessage(m); } catch (e) { /* the window is going */ } };

  const SCALES = "pung.window.scale"; // {module: scale}, in this browser
  const scaleOf = (mod) => { try { return +(JSON.parse(localStorage.getItem(SCALES) || "{}")[mod]) || 0; } catch (e) { return 0; } };
  const keepScale = (mod, s) => { try { const all = JSON.parse(localStorage.getItem(SCALES) || "{}"); all[mod] = Math.round(s * 100) / 100; localStorage.setItem(SCALES, JSON.stringify(all)); } catch (e) { /* no storage */ } };

  // light: whether the page is light: its own choice where it made one (data-theme, app.js: Appearance), else the system's.
  // Asked and listened to as a media query is, by everything that draws in the strip look (strips.js, compartments.js)
  const light = (() => {
    const sys = window.matchMedia ? matchMedia("(prefers-color-scheme: light)") : { matches: false, addEventListener() {} }, root = document.documentElement, hear = new Set();
    const now = () => { const t = root.getAttribute("data-theme"); return t === "light" || t === "dark" ? t === "light" : sys.matches; };
    let was = now();
    const look = () => { const n = now(); if (n !== was) { was = n; hear.forEach((f) => f()); } };
    sys.addEventListener("change", look);
    new MutationObserver(look).observe(root, { attributes: true, attributeFilter: ["data-theme"] });
    return { get matches() { return now(); }, addEventListener(_, f) { hear.add(f); }, removeEventListener(_, f) { hear.delete(f); } };
  })();

  // events: Pung's stream at an address of its own, as an EventSource gives it ({addEventListener, close, onerror,
  // readyState}), over a WebSocket: a browser has six connections for all its pages of one address, and a stream of
  // events holds one (src/evstream.go). An app's page (pung://) has no WebSocket to go to: there it is an EventSource,
  // and so it is where a WebSocket never opened. onerror: it is over (readyState 2), the page opens another.
  let noSockets = !/^https?:$/.test(location.protocol) || !window.WebSocket || !!window.PungInApp; // (Android's app: https, and its own EventSource, bridge.js)
  function events(path) {
    if (noSockets) return new EventSource(path);
    const on = {}, o = { readyState: 0, onerror: null, addEventListener(t, fn) { (on[t] = on[t] || []).push(fn); }, close() { o.readyState = 2; if (ws) ws.close(); } };
    const ws = new WebSocket(location.origin.replace(/^http/, "ws") + path);
    ws.onopen = () => { if (o.readyState === 0) o.readyState = 1; };
    ws.onmessage = (e) => { const i = e.data.indexOf("\n"), l = on[e.data.slice(0, i)]; if (l && o.readyState !== 2) { const m = { data: e.data.slice(i + 1) }; l.forEach((fn) => fn(m)); } };
    ws.onclose = () => {
      if (o.readyState === 2) return;
      if (o.readyState === 0) never++; else never = 0;
      if (never > 3) noSockets = true;
      o.readyState = 2;
      if (o.onerror) o.onerror();
    };
    return o;
  }
  let never = 0; // (how often in a row one never opened: Pung starting anew, or something between that knows none)

  let facesOnce = null;
  function faces() {
    if (!facesOnce) facesOnce = api("/api/window/faces");
    return facesOnce;
  }

  // find: the device a page means, by the id a host gave it or by its slot.
  // It waits, because a device in a host is made a moment after its window.
  async function find({ id, n, tries }) {
    for (let i = 0; i < (tries === undefined ? 60 : tries); i++) {
      try {
        const ds = (await api("/api/devices")).devices || [];
        const d = ds.find((x) => String(x.id) === String(id)) || (n !== undefined && n !== null ? ds.find((x) => String(x.n) === String(n)) : null);
        if (d) return d;
        // a device of the rack's (rackdev.go) is not in that list, which is
        // what Live has and only that: Pung is asked for it by its slot
        if (n !== undefined && n !== null) {
          const one = await api("/api/window/device?n=" + encodeURIComponent(n));
          if (one && one.ok) return one.device;
        }
      } catch (e) { /* Pung is starting */ }
      await new Promise((r) => setTimeout(r, 250));
    }
    return null;
  }

  // mount: draw this device on this canvas, and give Pung what the pointer
  // and the keys do. Returns a handle: fit() when the box around it changed,
  // tap() to press a key from outside, stop() when nobody is looking any more.
  function mount(opts) {
    const canvas = opts.canvas, dev = opts.device, R = window.PungPanel.replayer(opts.strip ? Object.assign({}, opts.faces, { look: "strip" }) : opts.faces);
    const ctx = canvas.getContext("2d");
    const say = opts.say || (() => {});
    const page = !!opts.page;                       // the window's own page, in a host
    const keysOn = opts.keysOn || (page ? window : canvas);
    const widthOf = opts.width || (() => (page ? window.innerWidth : canvas.parentElement.clientWidth));
    // strip: this canvas is the strip of one of the instrument's compartments (src/strips.go), beside others in a page of
    // strips (strips.js), which gives it its part of the page's one stream (source); app: in that page, the page's own keyboard and its app's
    const strip = opts.strip || "", ask = strip ? "?strip=" + encodeURIComponent(strip) : "", app = page || !!opts.app;
    const base = `/api/devices/${dev.n}/window`;
    const stats = { drawn: 0, frames: 0, ms: 0, sent: 0, errors: 0, scale: 0 };
    let lastError = ""; // (said to Pung with the rest: a page inside a host has no console anybody sees)
    const failed = (what, e) => { stats.errors++; lastError = (what + ": " + ((e && e.message) || e)).slice(0, 160); };
    if (page) window.pungWindow = stats;
    if (app && R.look === "strip") document.documentElement.classList.add("strip", (location.protocol === "pung:" || window.PungInApp) ? "inapp" : "window");
    let dead = false;

    // ---- the picture: the latest frame, at the box's size times the display's density
    let ops = null, dirty = false, scale = 1, since = 0 /* pictures drawn since the last animation frame */, drawnAt = 0;
    function fit() {
      const w = Math.max(1, widthOf()), dpr = window.devicePixelRatio || 1;
      canvas.style.height = Math.round(w * H / W) + "px";
      const cw = Math.round(w * dpr), ch = Math.round(w * dpr * H / W);
      if (canvas.width !== cw || canvas.height !== ch) { canvas.width = cw; canvas.height = ch; }
      scale = cw / W;
      stats.scale = scale;
      dirty = true;
      return w / W;
    }
    function draw() {
      if (!dirty || !ops) return;
      dirty = false;
      const t0 = performance.now();
      try {
        ctx.setTransform(1, 0, 0, 1, 0, 0);
        if (R.look === "strip") ctx.clearRect(0, 0, canvas.width, canvas.height); // (a card: the page's ground is behind its corners)
        else { ctx.fillStyle = "#000"; ctx.fillRect(0, 0, canvas.width, canvas.height); }
        R.draw(ctx, ops, scale, W, H);
        stats.drawn++;
        since++;
        drawnAt = performance.now();
        stats.ms = performance.now() - t0;
        drawMs.push(stats.ms);
      } catch (e) { failed("draw", e); say("This frame could not be drawn: " + ((e && e.message) || e)); }
    }
    // (a panel nobody sees gets no animation frames: it is still drawn, now and then, so it is
    // never black when it comes to the front)
    const loop = () => {
      if (dead) return;
      rafs++; since = 0; draw();
      if (document.hidden) setTimeout(loop, 250); else requestAnimationFrame(loop);
    };
    // What this page measures of itself, said to Pung every few seconds while something happens: how a
    // window fares inside a host is read from there (GET .../window/state, "page"), where nobody can look.
    let rafs = 0, asked = 0, lag = [], rep = { t: performance.now(), frames: 0, drawn: 0, sent: 0, errors: 0 }, drawMs = [];
    const reporter = setInterval(() => {
      const now = performance.now(), s = (now - rep.t) / 1000, mid = (a) => (a.length ? a.slice().sort((x, y) => x - y)[a.length >> 1] : 0), top = (a) => (a.length ? Math.max.apply(null, a) : 0);
      const said = { frames_s: +((stats.frames - rep.frames) / s).toFixed(1), drawn_s: +((stats.drawn - rep.drawn) / s).toFixed(1), raf_s: +(rafs / s).toFixed(1), inputs_s: +((stats.sent - rep.sent) / s).toFixed(1),
        input_to_frame_ms: Math.round(mid(lag)), input_to_frame_worst_ms: Math.round(top(lag)), inputs_measured: lag.length, draw_ms: +mid(drawMs).toFixed(1), draw_worst_ms: +top(drawMs).toFixed(1),
        hidden: document.hidden, scale: stats.scale, in_host: !!host(), where: page ? "window" : "dock", errors: stats.errors, last_error: lastError };
      const idle = stats.frames === rep.frames && stats.sent === rep.sent && stats.errors === rep.errors;
      rep = { t: now, frames: stats.frames, drawn: stats.drawn, sent: stats.sent, errors: stats.errors }; rafs = 0; lag = []; drawMs = [];
      if (!idle) fetch(`${base}/stats${ask}`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(said) }).catch(() => {});
    }, 3000);
    // the strip look's faces (panel.js, replayer): drawn as the system's until Pung's own have loaded, then
    // everything drawn so far again in them
    if (R.look === "strip" && document.fonts && document.fonts.load) {
      Promise.all(['500 12px "IBM Plex Mono"', '600 12px "Plus Jakarta Sans"', '700 15px "Plus Jakarta Sans"']
        .map((f) => document.fonts.load(f).catch(() => null)))
        .then(() => { if (dead) return; R.refresh(); dirty = true; draw(); });
    }
    // a strip in a page of strips follows the page's look (panel.js, "light"): the same frame, its colours turned
    const lightNow = opts.app ? light : null;
    // (and the faceplates: as their makers drew them, or light too, as the player has it: opts.plates)
    // and its place's colours, or Pung's own (opts.place: the instrument's ramp, or nothing)
    const lit = () => { const a = R.light(lightNow.matches, !!(opts.plates && opts.plates())), b = R.place ? R.place(opts.place ? opts.place() : null) : false; return a || b; };
    const onLight = () => { if (lightNow && lit()) { dirty = true; draw(); } };
    if (lightNow) { lit(); lightNow.addEventListener("change", onLight); }
    const onVis = () => { dirty = true; };
    document.addEventListener("visibilitychange", onVis);
    let sized = false;
    const onResize = () => { const s = fit(); if (page && sized) keepScale(dev.module, s); };
    window.addEventListener("resize", onResize);

    // ---- the stream: Pung's frames, and what the host is to set
    let es = null, waiting = 0;
    function stream() {
      if (dead) return;
      if (es) es.close();
      R.forget(); // (a new stream hands everything over again)
      es = opts.source ? opts.source() : events(`${base}/stream${ask}${app && host() ? (ask ? "&" : "?") + "host=1" : ""}`);
      es.addEventListener("frame", (e) => {
        let msg;
        try { msg = JSON.parse(e.data); } catch (err) { failed("frame", err); return; }
        R.take(msg);
        ops = msg.ops;
        dirty = true;
        stats.frames++;
        if (stats.frames === 1 && opts.first) opts.first();
        if (asked) { lag.push(performance.now() - asked); asked = 0; }
        // drawn now, not at the next animation frame: where those come slowly (a host's window that is
        // not in front, a computer saving energy) the picture would wait for them. But once between two
        // animation frames: a page that is slower than Pung's pictures drew each old one in turn and was
        // seconds behind the hand (2.7 s at 11 frames a second, 2026-12-24); now it skips to the newest
        if (!since || performance.now() - drawnAt > 100) draw();
        say("");
      });
      es.addEventListener("host", (e) => { if (app) try { tell(JSON.parse(e.data)); } catch (err) { /* not for us */ } });
      es.addEventListener("card", (e) => { if (opts.card) try { opts.card(JSON.parse(e.data)); } catch (err) { /* no card */ } });
      es.addEventListener("goto", (e) => { if (opts.goto) try { opts.goto(JSON.parse(e.data)); } catch (err) { /* it stays */ } });
      es.addEventListener("strips", (e) => { if (opts.strips) try { opts.strips(JSON.parse(e.data)); } catch (err) { /* asked for again */ } });
      es.addEventListener("hit", (e) => { try { hit = JSON.parse(e.data); if (!hit.type) typing(false); writing(!!hit.typing); if (opts.held) opts.held(); if (opts.listed) opts.listed(!!hit.sounds); } catch (err) { /* the shape stays */ } });
      es.onerror = () => {
        if (dead || es.readyState !== 2) return;
        say("Pung does not answer. Waiting for it.");
        waiting = setTimeout(stream, 1000);
      };
    }

    // ---- the pointer and the keys: said to Pung as they are, in order
    const queue = [];
    let sending = false, going = false;
    async function send() {
      if (sending) return;
      sending = true;
      while (queue.length) {
        const batch = queue.splice(0, queue.length);
        // (keepalive, which lets a request outlive its page, only while the page goes: the browser inside Max refused
        // every request that asked for it, and no press or drag in Live's device chain reached Pung - the owner, 2026-12-22)
        const post = () => fetch(`${base}/input${ask}`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(batch), keepalive: going });
        try { await post(); stats.sent += batch.length; } catch (e) { failed("input", e); }
      }
      sending = false;
    }
    const at = (e) => { const r = canvas.getBoundingClientRect(), k = W / Math.max(1, r.width); return { x: (e.clientX - r.left) * k, y: (e.clientY - r.top) * k }; };
    const mods = (e) => ({ shift: !!e.shiftKey, meta: !!e.metaKey, ctrl: !!e.ctrlKey });
    function put(ev) {
      if (dead) return;
      // a run of moves or of wheel turns is one, its ways added up
      const last = queue[queue.length - 1];
      if (last && last.e === ev.e && (ev.e === "move" || ev.e === "wheel") && last.shift === ev.shift && last.meta === ev.meta) {
        last.dy += ev.dy; if (ev.dx) last.dx = (last.dx || 0) + ev.dx; last.x = ev.x; last.y = ev.y;
      } else queue.push(ev);
      if (!asked) asked = performance.now(); // (how long until a frame shows it: measured, above)
      send();
    }
    // ---- a touch screen's keyboard: a press on what Pung says is typed into (the sounds' search: hit.type) opens it, and
    // what it writes goes to Pung as a keyboard's keys do. The field is there for the keyboard alone: nobody sees it.
    // In the iPad's app the app itself opens the keyboard (its web view gives a page none it did not ask for with a
    // field one sees: 2026-12-21) and hands over what is written (typed).
    let field = null, typingOn = false;
    const key1 = (k) => { put({ e: "key", k, on: true, x: -1, y: -1 }); put({ e: "key", k, on: false, x: -1, y: -1 }); };
    const native = () => (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.type) || null;
    function typing(on) {
      if (on === false && field && document.activeElement === field) canvas.focus({ preventScroll: true });
      if (app && native()) { if (on || typingOn) native().postMessage(!!on); typingOn = !!on; return; }
      if (!on) { if (field) field.blur(); return; }
      if (!field) {
        field = document.createElement("input");
        field.id = "type"; field.type = "text"; field.autocapitalize = "off"; field.autocomplete = "off"; field.spellcheck = false;
        field.setAttribute("autocorrect", "off"); field.setAttribute("enterkeyhint", "search"); field.setAttribute("aria-label", "Search the sounds");
        field.addEventListener("input", (e) => { // (a space stands in it always, so that a delete is said too)
          if (e.inputType && e.inputType.startsWith("delete")) key1("Backspace");
          else for (const ch of Array.from(e.data || "")) key1(ch);
          field.value = " ";
        });
        field.addEventListener("keydown", (e) => { e.stopPropagation(); if (e.key === "Enter") { key1("Enter"); field.blur(); e.preventDefault(); } });
        field.addEventListener("keyup", (e) => e.stopPropagation());
        document.body.appendChild(field);
      }
      field.value = " ";
      field.focus({ preventScroll: true });
    }
    // writing: Pung says whether something is written into (hit.typing). In Live's device chain the page stands in a
    // Max object that has the computer's keyboard once it was clicked, and Pung's plug-in there gives Live every letter
    // the page does not write with (core's editor_mac.mm). It knows by what the browser says of the page: that a field
    // is in focus. So there one is, for as long as something is written, and its keys are the panel's own.
    const inMax = !!window.max;
    let slip = null;
    function writing(on) {
      if (on === !!canvas.dataset.typing) return;
      if (on) canvas.dataset.typing = "1"; else delete canvas.dataset.typing;
      if (!inMax) return;
      if (!slip) {
        slip = document.createElement("input");
        slip.type = "text"; slip.autocomplete = "off"; slip.spellcheck = false; slip.tabIndex = -1; slip.setAttribute("aria-label", "Search the sounds");
        slip.style.cssText = "position:fixed;left:0;top:0;width:1px;height:1px;opacity:0;border:0;padding:0";
        slip.addEventListener("beforeinput", (e) => e.preventDefault()); // (its letters are Pung's; none stands in it)
        if (keysOn === canvas) { slip.addEventListener("keydown", key(true)); slip.addEventListener("keyup", key(false)); }
        document.body.appendChild(slip);
      }
      if (on) slip.focus({ preventScroll: true }); else canvas.focus({ preventScroll: true });
    }
    let held = false, lastX = 0, lastY = 0, hit = null;
    // how near a picture's point (an envelope's corner, the filter's point, a fader) a press takes hold of it, in
    // the window's own points: a finger is wider than a mouse. Said to Pung on the grid, where it finds the point
    const reach = (e) => { const r = canvas.getBoundingClientRect(); return (e.pointerType === "mouse" ? 9 : 22) * (W / Math.max(1, r.width)); };
    const nearGrip = (p, rad) => (hit && hit.grab || []).some((g) => g.length === 2
      ? (g[0] - p.x) * (g[0] - p.x) + (g[1] - p.y) * (g[1] - p.y) <= rad * rad
      : p.x >= g[0] && p.x < g[0] + g[2] && p.y >= g[1] && p.y < g[1] + g[3]);
    // the pointer's shape says what is under it (Pung says what is where; what a press does is Pung's too)
    function shape(p, rad) {
      if (held) return;
      let c = "default";
      if (hit && p.x >= 0 && p.x < W && p.y >= 0 && p.y < H) {
        const col = Math.min(7, Math.floor(p.x / 120));
        const inside = (r) => p.x >= r[0] && p.x < r[0] + r[2] && p.y >= r[1] && p.y < r[1] + r[3];
        if ((hit.press || []).some(inside)) c = "pointer"; // (the sound's tag, the sounds' list; a point under the tag has it step aside)
        else if (p.y >= hit.top_h && p.y < hit.bot_y && nearGrip(p, rad || 9)) c = "grab";
        else if (p.y < hit.top_h) c = hit.top[col] ? "pointer" : "default";
        else if (p.y >= hit.bot_y) c = hit.bot[col] ? "pointer" : "default";
        else if ((hit.segs || []).some((r) => p.x >= r[0] && p.x < r[0] + r[2] && p.y >= r[1] && p.y < r[1] + r[3])) c = "pointer";
        else if ((hit.turn || []).some(inside) || (p.y >= hit.knobs_y && hit.enc[col])) c = "ns-resize";
      }
      if (canvas.style.cursor !== c) canvas.style.cursor = c;
    }
    const on = []; // everything to take back at stop()
    const bind = (el, name, fn, o) => { el.addEventListener(name, fn, o); on.push([el, name, fn, o]); };
    bind(window, "pagehide", () => { going = true; });
    bind(window, "pageshow", () => { going = false; });

    // In a page of strips a drag may be the page's own way down it: what starts on a control or on a picture's point is
    // the instrument's, and so is all of it while a list lies over it; from anywhere else the page scrolls, and what is
    // pressed there is pressed when the finger leaves it where it came down.
    const mine = (p, rad) => !opts.strip || !hit || !hit.turn || nearGrip(p, rad)
      || hit.turn.some((r) => p.x >= r[0] && p.x < r[0] + r[2] && p.y >= r[1] && p.y < r[1] + r[3]);
    let tapped = null; // a finger down on what is the page's, its press not said yet
    if (opts.strip) {
      canvas.style.touchAction = "pan-y";
      bind(canvas, "touchstart", (e) => {
        const t = e.touches[0], r = canvas.getBoundingClientRect(), k = W / Math.max(1, r.width);
        if (e.touches.length === 1 && mine({ x: (t.clientX - r.left) * k, y: (t.clientY - r.top) * k }, 22 * k)) e.preventDefault();
      }, { passive: false });
    }
    // held: the places on this canvas a drag is the instrument's, in the page's points: [x, y, w, h] (what an app the page
    // is in needs, to know whose a drag is: ios/shared/Rack/PanelView.swift)
    function heldPlaces() {
      const r = canvas.getBoundingClientRect(), k = r.width / W;
      if (!r.width) return [];
      if (!opts.strip || !hit || !hit.turn) return [[r.left, r.top, r.width, r.height]];
      const q = (x, y, w, h) => [r.left + x * k, r.top + y * k, w * k, h * k];
      return hit.turn.map((t) => q(...t)).concat((hit.grab || []).map((g) => (g.length === 2 ? q(g[0] - 22 / k, g[1] - 22 / k, 44 / k, 44 / k) : q(...g))));
    }

    let still = 0, downX = 0, downY = 0, count = 0, countAt = 0, countX = 0, countY = 0;
    // (a pointer's own press carries no count where the browser keeps to the letter, detail 0: counted here)
    const presses = (e) => { const near = e.timeStamp - countAt < 420 && Math.hypot(e.clientX - countX, e.clientY - countY) < (e.pointerType === "touch" ? 24 : 6); count = near ? count + 1 : 1; countAt = e.timeStamp; countX = e.clientX; countY = e.clientY; return Math.max(count, e.detail || 1); };
    bind(canvas, "pointerdown", (e) => {
      // (while the iPad's keyboard is up it stays until the touch is over: gone at once, the panel would slide away under
      // the finger, and a tap on a sound found was read as a drag)
      if (!typingOn && document.activeElement !== field && !(slip && document.activeElement === slip)) canvas.focus();
      try { canvas.setPointerCapture(e.pointerId); } catch (err) { /* a pointer that cannot be held */ }
      const where = at(e), rad = reach(e), clicks = presses(e);
      shape(where, rad);
      if (e.pointerType === "touch" && !mine(where, rad)) {
        tapped = { x: e.clientX, y: e.clientY, say: Object.assign({ e: "down", b: 0, clicks, rad }, where, mods(e)) };
        return;
      }
      tapped = null;
      held = true; lastX = e.clientX; lastY = e.clientY;
      // a finger held still on a strip's control: what moves it, on a card (modhand.go; the other button for a pointer)
      clearTimeout(still);
      if (opts.strip && e.pointerType !== "mouse") { downX = e.clientX; downY = e.clientY; still = setTimeout(() => { if (held) put(Object.assign({ e: "hold" }, where, mods(e))); }, 480); }
      if (e.button === 0 && canvas.style.cursor === "grab") canvas.style.cursor = "grabbing";
      put(Object.assign({ e: "down", b: e.button, clicks, rad }, where, mods(e)));
      e.preventDefault();
    });
    bind(canvas, "pointermove", (e) => {
      if (tapped) { if (Math.hypot(e.clientX - tapped.x, e.clientY - tapped.y) > 10) tapped.x = 1e9; return; } // (it goes somewhere: no press)
      if (still && Math.hypot(e.clientX - downX, e.clientY - downY) > 6) { clearTimeout(still); still = 0; }
      const dx = held ? e.clientX - lastX : 0, dy = held ? e.clientY - lastY : 0;
      lastX = e.clientX; lastY = e.clientY;
      if (!held && e.buttons) return;
      const where = at(e);
      const rad = reach(e);
      shape(where, rad);
      put(Object.assign({ e: "move", dx, dy, rad }, where, mods(e)));
    });
    const up = (e) => {
      if (tapped) {
        const t = tapped;
        if (e.type === "pointerup" && Math.hypot(e.clientX - t.x, e.clientY - t.y) <= 10) { tapped = null; put(t.say); put(Object.assign({ e: "up" }, at(e), mods(e))); }
        else if (e.type !== "pointerup") tapped = null;
        return;
      }
      clearTimeout(still); still = 0;
      if (!held) return;
      held = false;
      if (e.pointerType === "touch" && e.type === "pointerup") {
        const p = at(e), t = hit && hit.type;
        toType = !!(t && p.x >= t[0] && p.x < t[0] + t[2] && p.y >= t[1] && p.y < t[1] + t[3]);
        if (!toType) typing(false);
      }
      put(Object.assign({ e: "up" }, at(e), mods(e))); shape(at(e), reach(e)); };
    bind(canvas, "pointerup", up);
    // (WebKit opens its keyboard for a focus made in a touch's own end, which comes after the pointer's)
    let toType = false;
    bind(canvas, "touchend", () => { if (toType) { toType = false; typing(true); } });
    bind(canvas, "pointercancel", up);
    bind(canvas, "lostpointercapture", up);
    // the pointer left the panel: said, so that what is shown only while it is there (the sound's tag) goes
    bind(canvas, "pointerleave", () => { if (!held) put({ e: "leave", x: -1, y: -1 }); });
    bind(canvas, "contextmenu", (e) => e.preventDefault()); // (the other button is the way deeper)
    // (in a page of strips a turn of the wheel is a control's where it began on one, the page's where it began elsewhere:
    // a knob that comes under the pointer while the page goes by is not turned)
    let wheelAt = 0, wheelOurs = true;
    bind(canvas, "wheel", (e) => {
      if (opts.strip) {
        if (e.timeStamp - wheelAt > 250) wheelOurs = mine(at(e), 6);
        wheelAt = e.timeStamp;
        if (!wheelOurs) return;
      }
      const dy = e.deltaMode === 1 ? e.deltaY * 16 : e.deltaMode === 2 ? e.deltaY * 160 : e.deltaY;
      put(Object.assign({ e: "wheel", dy }, at(e), mods(e)));
      e.preventDefault();
    }, { passive: false });
    const KEYS = { ArrowLeft: 1, ArrowRight: 1, ArrowUp: 1, ArrowDown: 1, Enter: 1, Escape: 1, Delete: 1, Backspace: 1, Shift: 1, Meta: 1, Control: 1 };
    // a letter is said as it was typed (what it means, a search or a name, is Pung's), and only while Pung says something
    // is written into (hit.typing: the search open, a name). Else it is left alone, all the way out: a music program plays
    // notes with the letters, and starts with the space bar, and so does Pung's own keyboard in the Rack (rack.js).
    const typed = (e) => e.key.length === 1 && !e.metaKey && !e.ctrlKey && !e.altKey;
    const key = (down) => (e) => {
      if (e.key === "Enter" && opts.enter) { if (down && !e.repeat) opts.enter(); e.preventDefault(); return; } // (a strip: its page opens the sounds)
      if (down && (e.metaKey || e.ctrlKey) && !e.altKey && e.key.toLowerCase() === "f" && hit && hit.sounds) { // the search, as in every program
        if (!hit.typing) put(Object.assign({ e: "key", k: "f", on: true, x: -1, y: -1 }, mods(e)));
        e.preventDefault();
        return;
      }
      if ((!KEYS[e.key] && !typed(e)) || (e.repeat && (e.key === "Delete" || e.key === "Backspace" || e.key === "Shift" || e.key === "Meta" || e.key === "Control"))) return;
      if (typed(e) && !(hit && hit.typing)) return;
      // (Shift, Command: the key itself went down or up; where the pointer is does not matter)
      const m = mods(e);
      if (e.key === "Shift") m.shift = down;
      if (e.key === "Meta") m.meta = down;
      if (e.key === "Control") m.ctrl = down;
      put(Object.assign({ e: "key", k: e.key, on: down, x: -1, y: -1 }, m));
      if (e.key.startsWith("Arrow") || e.key === "Backspace" || e.key === "Enter" || e.key === " ") e.preventDefault();
    };
    bind(keysOn, "keydown", key(true));
    bind(keysOn, "keyup", key(false));
    bind(window, "blur", () => { if (held) { held = false; put({ e: "leave", x: -1, y: -1 }); } });
    if (page) {
      // Command and + or -: the window a step larger or smaller (75 to 200 per cent), where a host's
      // window has no corner to drag
      bind(window, "keydown", (e) => {
        if (!(e.metaKey || e.ctrlKey) || (e.key !== "=" && e.key !== "+" && e.key !== "-" && e.key !== "0")) return;
        const now = Math.round((window.innerWidth / W) * 4) / 4;
        const s = e.key === "0" ? 1.5 : Math.max(0.75, Math.min(2, now + (e.key === "-" ? -0.25 : 0.25)));
        keepScale(dev.module, s);
        tell({ op: "size", w: W, h: H, s });
        e.preventDefault();
      });
    }

    // tap: a key pressed from outside (the dock's Sounds button, "?sounds=1")
    const tap = (k) => {
      put({ e: "key", k, on: true, x: -1, y: -1 });
      setTimeout(() => put({ e: "key", k, on: false, x: -1, y: -1 }), 40);
    };
    // sounds: the list (true) or the panel (false), whatever it shows now (winview.go, "sounds"): a switch outside the
    // window, never a key that turns it the other way
    const sounds = (on) => put({ e: "sounds", on: !!on, x: -1, y: -1 });
    if (opts.sounds) setTimeout(() => sounds(true), 300);

    if (page) tell({ op: "size", w: W, h: H, s: scaleOf(dev.module) || 1.5 });
    fit();
    sized = true;
    stream();
    loop();

    return {
      device: dev,
      stats,
      fit,
      held: heldPlaces,
      relight: onLight,
      tap,
      sounds,
      typed: (k) => { if (k === "\n") { key1("Enter"); typing(false); } else key1(k); },
      focus: () => canvas.focus(),
      stop() {
        if (dead) return;
        dead = true;
        clearInterval(reporter);
        clearTimeout(waiting);
        if (es) es.close();
        document.removeEventListener("visibilitychange", onVis);
        if (lightNow) lightNow.removeEventListener("change", onLight);
        window.removeEventListener("resize", onResize);
        on.forEach(([el, name, fn, o]) => el.removeEventListener(name, fn, o));
      },
    };
  }

  // wait: the device a page of its own means (Q: its address). One its host asked for that Pung's governor makes wait is
  // not a device yet: the page says so, and why, and goes on looking (it starts by itself when there is room:
  // devices.go, heldBack). null: Pung does not know it.
  async function wait(Q, say) {
    let saidHeld = false;
    for (let round = 0; ; round++) {
      const dev = await find({ id: Q.get("device") || "", n: Q.get("n"), tries: 8 });
      if (dev) { say(""); return dev; }
      let held = [], where = "";
      try { const dv = await api("/api/pung-devices"); held = dv.waiting || []; where = dv.deployment || ""; } catch (e) { /* Pung is starting */ }
      if (held.length) {
        saidHeld = true;
        const names = held.map((w) => w.name).join(", ");
        say(`${names} ${held.length > 1 ? "are" : "is"} waiting: Pung's governor starts an emulator only while ${where ? "this " + where : "the machine"} has the room to play it cleanly. ` +
            held[0].why.charAt(0).toUpperCase() + held[0].why.slice(1) + ".");
      } else if (round >= 7) { say("This device is not known to Pung."); return null; }   // (15 s, as before)
      else if (saidHeld) say("");
    }
  }

  window.PungWindow = { events, wait, tell, scaleOf, keepScale, find, faces, mount, light, W, H };

  // ---- the window's own page starts itself -------------------------------
  const canvas = document.getElementById("panel");
  if (!canvas) return;
  const Q = new URLSearchParams(location.search);
  const say = (t) => { const el = document.getElementById("say"); if (el) el.textContent = t || ""; };
  (async () => {
    const dev = await wait(Q, say);
    if (!dev) return;
    document.title = dev.name || "Pung";
    // (window.pungWindow: the page's window, for its host: the iPad's Panel | Sounds switch, ios/shared/Rack/PanelView.swift)
    window.pungWindow = mount({ canvas, device: dev, faces: await faces(), say, page: true, sounds: Q.get("sounds") === "1" });
  })().catch((e) => say("This window could not start: " + ((e && e.message) || e)));
})();
