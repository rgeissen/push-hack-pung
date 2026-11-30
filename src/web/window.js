// window.js: a device's window in a host (docs/PUNG-MACOS.md, "The device's
// window"). It shows what the Push's display shows for this device, at the
// window's own size, and it tells Pung what the pointer and the keys do.
// Nothing else: Pung's own view draws the device (src/winview.go) and sends
// each frame as the steps that drew it, panel.js draws them again, and what
// a drag or a press means is decided where the Push's controls are decided.
//
// In a host the plugin gives this page a channel
// (window.webkit.messageHandlers.device): the window's size goes over it, and
// a value Pung wants set as the host's own gesture comes back through here.
(() => {
  "use strict";
  const Q = new URLSearchParams(location.search);
  const ID = Q.get("device") || "";
  const W = 960, H = 160;
  const say = (t) => { document.getElementById("say").textContent = t || ""; };
  const api = (p) => fetch(p, { cache: "no-store" }).then((r) => r.json());
  const host = () => (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.device) || null;
  const tell = (m) => { try { const h = host(); if (h) h.postMessage(m); } catch (e) { /* the window is going */ } };
  const canvas = document.getElementById("panel");
  const ctx = canvas.getContext("2d");

  const SCALES = "pung.window.scale"; // {module: scale}, in this browser
  const scaleOf = (mod) => { try { return +(JSON.parse(localStorage.getItem(SCALES) || "{}")[mod]) || 0; } catch (e) { return 0; } };
  const keepScale = (mod, s) => { try { const all = JSON.parse(localStorage.getItem(SCALES) || "{}"); all[mod] = Math.round(s * 100) / 100; localStorage.setItem(SCALES, JSON.stringify(all)); } catch (e) { /* no storage */ } };

  async function device() {
    for (let i = 0; i < 60; i++) { // the device is made a moment after its window
      try {
        const ds = (await api("/api/devices")).devices || [];
        const d = ds.find((x) => String(x.id) === ID) || (Q.get("n") !== null ? ds.find((x) => String(x.n) === Q.get("n")) : null);
        if (d) return d;
        // a device of the rack's (rackdev.go) is not in that list, which is
        // what Live has and only that: Pung is asked for it by its slot
        if (Q.get("n") !== null) {
          const one = await api("/api/window/device?n=" + encodeURIComponent(Q.get("n")));
          if (one && one.ok) return one.device;
        }
      } catch (e) { /* Pung is starting */ }
      await new Promise((r) => setTimeout(r, 250));
    }
    return null;
  }

  async function start() {
    const dev = await device();
    if (!dev) { say("This device is not known to Pung."); return; }
    const base = `/api/devices/${dev.n}/window`;
    const faces = await api("/api/window/faces");
    const R = window.PungPanel.replayer(faces);
    document.title = dev.name || "Pung";
    const stats = window.pungWindow = { drawn: 0, frames: 0, ms: 0, sent: 0, errors: 0, scale: 0 };

    // ---- the picture: the latest frame, at the window's size times the display's density
    let ops = null, dirty = false, scale = 1;
    function fit() {
      const w = Math.max(1, window.innerWidth), dpr = window.devicePixelRatio || 1;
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
        ctx.fillStyle = "#000";
        ctx.fillRect(0, 0, canvas.width, canvas.height);
        R.draw(ctx, ops, scale, W, H);
        stats.drawn++;
        stats.ms = performance.now() - t0;
        drawMs.push(stats.ms);
      } catch (e) { stats.errors++; say("This frame could not be drawn: " + ((e && e.message) || e)); }
    }
    // (a window nobody sees gets no animation frames: it is still drawn, now and then, so it is
    // never black when it comes to the front)
    const loop = () => { rafs++; draw(); if (document.hidden) setTimeout(loop, 250); else requestAnimationFrame(loop); };
    // What this page measures of itself, said to Pung every few seconds while something happens: how a
    // window fares inside a host is read from there (GET .../window/state, "page"), where nobody can look.
    let rafs = 0, asked = 0, lag = [], rep = { t: performance.now(), frames: 0, drawn: 0, sent: 0 }, drawMs = [];
    setInterval(() => {
      const now = performance.now(), s = (now - rep.t) / 1000, mid = (a) => (a.length ? a.slice().sort((x, y) => x - y)[a.length >> 1] : 0), top = (a) => (a.length ? Math.max.apply(null, a) : 0);
      const said = { frames_s: +((stats.frames - rep.frames) / s).toFixed(1), drawn_s: +((stats.drawn - rep.drawn) / s).toFixed(1), raf_s: +(rafs / s).toFixed(1), inputs_s: +((stats.sent - rep.sent) / s).toFixed(1),
        input_to_frame_ms: Math.round(mid(lag)), input_to_frame_worst_ms: Math.round(top(lag)), inputs_measured: lag.length, draw_ms: +mid(drawMs).toFixed(1), draw_worst_ms: +top(drawMs).toFixed(1),
        hidden: document.hidden, scale: stats.scale, in_host: !!host(), errors: stats.errors };
      const idle = stats.frames === rep.frames && stats.sent === rep.sent;
      rep = { t: now, frames: stats.frames, drawn: stats.drawn, sent: stats.sent }; rafs = 0; lag = []; drawMs = [];
      if (!idle) fetch(`${base}/stats`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(said) }).catch(() => {});
    }, 3000);
    document.addEventListener("visibilitychange", () => { dirty = true; });
    let sized = false;
    window.addEventListener("resize", () => { const s = fit(); if (sized) keepScale(dev.module, s); });

    // ---- the stream: Pung's frames, and what the host is to set
    let es = null;
    function stream() {
      if (es) es.close();
      R.forget(); // (a new stream hands everything over again)
      es = new EventSource(`${base}/stream${host() ? "?host=1" : ""}`);
      es.addEventListener("frame", (e) => {
        let msg;
        try { msg = JSON.parse(e.data); } catch (err) { stats.errors++; return; }
        R.take(msg);
        ops = msg.ops;
        dirty = true;
        stats.frames++;
        if (asked) { lag.push(performance.now() - asked); asked = 0; }
        // drawn now, not at the next animation frame: where those come slowly (a host's window that is
        // not in front, a computer saving energy) the picture would wait for them
        draw();
        say("");
      });
      es.addEventListener("host", (e) => { try { tell(JSON.parse(e.data)); } catch (err) { /* not for us */ } });
      es.addEventListener("hit", (e) => { try { hit = JSON.parse(e.data); } catch (err) { /* the shape stays */ } });
      es.onerror = () => { if (es.readyState === 2) { say("Pung does not answer. Waiting for it."); setTimeout(stream, 1000); } };
    }

    // ---- the pointer and the keys: said to Pung as they are, in order
    const queue = [];
    let sending = false;
    async function send() {
      if (sending) return;
      sending = true;
      while (queue.length) {
        const batch = queue.splice(0, queue.length);
        try { await fetch(`${base}/input`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(batch), keepalive: true }); stats.sent += batch.length; } catch (e) { stats.errors++; }
      }
      sending = false;
    }
    const at = (e) => { const r = canvas.getBoundingClientRect(), k = W / Math.max(1, r.width); return { x: (e.clientX - r.left) * k, y: (e.clientY - r.top) * k }; };
    const mods = (e) => ({ shift: !!e.shiftKey, meta: !!e.metaKey, ctrl: !!e.ctrlKey });
    function put(ev) {
      // a run of moves or of wheel turns is one, its ways added up
      const last = queue[queue.length - 1];
      if (last && last.e === ev.e && (ev.e === "move" || ev.e === "wheel") && last.shift === ev.shift && last.meta === ev.meta) {
        last.dy += ev.dy; last.x = ev.x; last.y = ev.y;
      } else queue.push(ev);
      if (!asked) asked = performance.now(); // (how long until a frame shows it: measured, below)
      send();
    }
    let held = false, lastY = 0, hit = null;
    // the pointer's shape says what is under it (Pung says what is where; what a press does is Pung's too)
    function shape(p) {
      if (held) return;
      let c = "default";
      if (hit && p.x >= 0 && p.x < W && p.y >= 0 && p.y < H) {
        const col = Math.min(7, Math.floor(p.x / 120));
        const inside = (r) => p.x >= r[0] && p.x < r[0] + r[2] && p.y >= r[1] && p.y < r[1] + r[3];
        if ((hit.press || []).some(inside)) c = "pointer"; // (the sound's tag, the sounds' list)
        else if (p.y < hit.top_h) c = hit.top[col] ? "pointer" : "default";
        else if (p.y >= hit.bot_y) c = hit.bot[col] ? "pointer" : "default";
        else if ((hit.segs || []).some((r) => p.x >= r[0] && p.x < r[0] + r[2] && p.y >= r[1] && p.y < r[1] + r[3])) c = "pointer";
        else if (p.y >= hit.knobs_y && hit.enc[col]) c = "ns-resize";
      }
      if (canvas.style.cursor !== c) canvas.style.cursor = c;
    }
    canvas.addEventListener("pointerdown", (e) => {
      canvas.focus();
      try { canvas.setPointerCapture(e.pointerId); } catch (err) { /* a pointer that cannot be held */ }
      const where = at(e);
      shape(where);
      held = true; lastY = e.clientY;
      put(Object.assign({ e: "down", b: e.button, clicks: e.detail || 1 }, where, mods(e)));
      e.preventDefault();
    });
    canvas.addEventListener("pointermove", (e) => {
      const dy = held ? e.clientY - lastY : 0;
      lastY = e.clientY;
      if (!held && e.buttons) return;
      const where = at(e);
      shape(where);
      put(Object.assign({ e: "move", dy }, where, mods(e)));
    });
    const up = (e) => { if (!held) return; held = false; put(Object.assign({ e: "up" }, at(e), mods(e))); shape(at(e)); };
    canvas.addEventListener("pointerup", up);
    canvas.addEventListener("pointercancel", up);
    canvas.addEventListener("lostpointercapture", up);
    // the pointer left the window: said, so that what is shown only while it is there (the sound's tag) goes
    canvas.addEventListener("pointerleave", () => { if (!held) put({ e: "leave", x: -1, y: -1 }); });
    canvas.addEventListener("contextmenu", (e) => e.preventDefault()); // (the other button is the way deeper)
    canvas.addEventListener("wheel", (e) => {
      const dy = e.deltaMode === 1 ? e.deltaY * 16 : e.deltaMode === 2 ? e.deltaY * 160 : e.deltaY;
      put(Object.assign({ e: "wheel", dy }, at(e), mods(e)));
      e.preventDefault();
    }, { passive: false });
    const KEYS = { ArrowLeft: 1, ArrowRight: 1, ArrowUp: 1, ArrowDown: 1, Enter: 1, Escape: 1, Delete: 1, Backspace: 1, Shift: 1, Meta: 1, Control: 1 };
    const key = (on) => (e) => {
      if (!KEYS[e.key] || (e.repeat && (e.key === "Delete" || e.key === "Backspace" || e.key === "Shift" || e.key === "Meta" || e.key === "Control"))) return;
      // (Shift, Command: the key itself went down or up; where the pointer is does not matter)
      const m = mods(e);
      if (e.key === "Shift") m.shift = on;
      if (e.key === "Meta") m.meta = on;
      if (e.key === "Control") m.ctrl = on;
      put(Object.assign({ e: "key", k: e.key, on, x: -1, y: -1 }, m));
      if (e.key.startsWith("Arrow") || e.key === "Backspace" || e.key === "Enter") e.preventDefault();
    };
    // Command and + or -: the window a step larger or smaller (75 to 200 per cent), where a host's
    // window has no corner to drag
    window.addEventListener("keydown", (e) => {
      if (!(e.metaKey || e.ctrlKey) || (e.key !== "=" && e.key !== "+" && e.key !== "-" && e.key !== "0")) return;
      const now = Math.round((window.innerWidth / W) * 4) / 4;
      const s = e.key === "0" ? 1.5 : Math.max(0.75, Math.min(2, now + (e.key === "-" ? -0.25 : 0.25)));
      keepScale(dev.module, s);
      tell({ op: "size", w: W, h: H, s });
      e.preventDefault();
    });
    window.addEventListener("keydown", key(true));
    window.addEventListener("keyup", key(false));
    window.addEventListener("blur", () => { if (held) { held = false; put({ e: "leave", x: -1, y: -1 }); } });

    // "?sounds=1": the window opens with its sounds (the rack's page asks for that; the list is
    // Pung's own, the one Enter opens inside the window)
    if (Q.get("sounds") === "1") setTimeout(() => {
      put({ e: "key", k: "Enter", on: true, x: -1, y: -1 });
      setTimeout(() => put({ e: "key", k: "Enter", on: false, x: -1, y: -1 }), 40);
    }, 300);

    // the window is the device's screen: its proportions, at the scale the player left it
    tell({ op: "size", w: W, h: H, s: scaleOf(dev.module) || 1.5 });
    fit();
    sized = true;
    stream();
    loop();
  }

  start().catch((e) => say("This window could not start: " + ((e && e.message) || e)));
})();
