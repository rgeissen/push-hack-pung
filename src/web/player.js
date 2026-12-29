/* player.js: the dock - what is being heard, wherever the page is.
 *
 * One bar at the foot of the page, the same on a deployment's page and on
 * pung.live (site/docs/LIBRARY-UX.md; the owner, 2026-12-07: "We need a play
 * button to hear the sounds", then the library's new look). Every section
 * hands it a sound to hear and the row of sounds it stands in; it plays, shows
 * the sound's waveform, steps on to the next where "Keep playing" is on, and
 * offers what can be done with the sound here.
 *
 * A sound is heard one of two ways, and the dock says which:
 *   a recording   a few seconds its sharer's Pung made (clips.go), from the
 *                 index or from this deployment's own clips;
 *   a device      on a deployment with a device of its instrument in the Set:
 *                 the device tries the sound and plays the same phrase
 *                 (sounds/try, phrase), nothing saved until Keep it, and
 *                 Put back gives the device its own sound again.
 *
 * It decides nothing about a sound: the section that hands one over says what
 * it is and what may be done with it (item, below). */
(function () {
  "use strict";
  if (window.PungPlayer) return;
  const esc = (s) => String(s == null ? "" : s).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
  // (read where the page's colours are set: a page may set its own on its body, pung.live's makers' pages do)
  const css = (v) => getComputedStyle(document.body || document.documentElement).getPropertyValue(v).trim();
  const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
  const json = async (path, body) => {
    try {
      const r = await fetch(path, body === undefined ? undefined : { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
      return await r.json();
    } catch (e) { return { ok: false, error: "This Pung did not answer" }; }
  };
  const PLAY = '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M4 2l10 6-10 6z"/></svg>';
  const PAUSE = '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M3 2h4v12H3zM9 2h4v12H9z"/></svg>';

  // what a sound is, by colour: the family of its Sounds tag (Live's words: sndtags.go)
  function hueVar(tags) {
    for (const t of tags || []) {
      const l = String(t).toLowerCase();
      if (l.startsWith("drums|") || /sound fx|impact/.test(l)) return "--t-perc";
      if (/^sounds\|(strings|woodwind|voice)|atmosphere/.test(l)) return "--t-pad";
      if (l.includes("bass")) return "--t-bass";
      if (l.includes("lead")) return "--t-lead";
      if (/pad|strings|brass|winds|voices|texture|ambient/.test(l)) return "--t-pad";
      if (/piano|keys|mallet|pluck|guitar|organ/.test(l)) return "--t-keys";
      if (/percussive|drum|effects/.test(l)) return "--t-perc";
      if (l.includes("rhythmic")) return "--t-rhy";
    }
    return "--t-none";
  }
  // the one word for what it is: the leaf of its most specific Sounds tag
  function leaf(tags) {
    const t = (tags || []).filter((x) => /^(Sounds|Drums)\|/.test(String(x))).sort((a, b) => b.length - a.length)[0] || (tags || [])[0];
    return t ? String(t).slice(String(t).lastIndexOf("|") + 1) : "";
  }

  // wave: a sound's waveform into a canvas: bars, the part already heard in one colour, the rest in another
  function wave(cv, w, frac, color, rest) {
    if (!cv) return;
    const r = cv.getBoundingClientRect(), d = Math.min(2, window.devicePixelRatio || 1), W = Math.max(20, Math.round(r.width)), H = Math.round(r.height) || 40;
    if (cv.width !== W * d || cv.height !== H * d) { cv.width = W * d; cv.height = H * d; }
    const g = cv.getContext("2d");
    g.setTransform(d, 0, 0, d, 0, 0); g.clearRect(0, 0, W, H);
    const bars = Math.max(12, Math.floor(W / 4)), mid = H / 2;
    for (let i = 0; i < bars; i++) {
      const a = w ? parseInt(w[Math.floor((i / bars) * w.length)], 36) / 35 : 0.06, h = Math.max(1.5, a * (H - 4));
      g.fillStyle = i / bars < frac ? color : rest;
      g.beginPath();
      if (g.roundRect) g.roundRect(i * 4, mid - h / 2, 2.4, h, 1.2); else g.rect(i * 4, mid - h / 2, 2.4, h);
      g.fill();
    }
  }

  // ---- state ---------------------------------------------------------------------------------
  // item: { key, name, sub, wave, tags, seconds,
  //         clip: url of a recording,
  //         device: { n, name, track, ref } (a deployment: its device tries ref and plays the phrase),
  //         kept: it is the player's already, keep: async (item, tried) => ok (make it theirs; the dock then says so),
  //         keepLabel, keptLabel: other words for the two ("Load it", "✓ Loaded on …": a preset that is theirs already),
  //         link: { label, go: () => … } (pung.live: where it is taken) }
  const P = { item: null, queue: [], on: false, loading: false, cont: true, dur: 0, at: 0, t0: 0, ctx: null, node: null, raf: 0, timer: 0,
    tried: null, subs: [], frames: [], gen: 0 };
  try { P.cont = localStorage.getItem("pung.player.cont") !== "0"; } catch (e) { /* as it is */ }
  const bufs = new Map();
  const tell = () => P.subs.forEach((f) => { try { f(); } catch (e) { /* a section's own trouble */ } });
  const frac = () => (P.item && P.dur ? Math.max(0, Math.min(1, pos() / P.dur)) : 0);
  function pos() {
    if (!P.item) return 0;
    if (!P.on) return P.at;
    if (P.node && P.ctx) return Math.min(P.dur, P.ctx.currentTime - P.t0);
    return Math.min(P.dur, (performance.now() - P.t0) / 1000);
  }

  // ---- the dock ----------------------------------------------------------------------------------
  let el = null;
  function build() {
    if (el) return;
    el = document.createElement("div");
    el.className = "pd"; el.id = "pung-dock"; el.setAttribute("role", "region"); el.setAttribute("aria-label", "Now playing");
    el.innerHTML = `<div class="pd-in">
      <div class="pd-ctl">
        <button class="pd-btn" id="pd-prev" type="button" aria-label="Previous sound"><svg viewBox="0 0 16 16" aria-hidden="true"><path d="M3 2h2v12H3zM14 2v12L6 8z"/></svg></button>
        <button class="pd-btn main" id="pd-play" type="button" aria-label="Play or pause"></button>
        <button class="pd-btn" id="pd-next" type="button" aria-label="Next sound"><svg viewBox="0 0 16 16" aria-hidden="true"><path d="M11 2h2v12h-2zM2 2v12l8-6z"/></svg></button>
      </div>
      <div class="pd-name"><b id="pd-title"></b><span id="pd-sub"></span></div>
      <div class="pd-wave"><canvas id="pd-canvas" aria-label="Its waveform: press to jump"></canvas><span class="pd-time" id="pd-time"></span></div>
      <div class="pd-act" id="pd-act"></div>
      <button class="pd-btn pd-x" id="pd-close" type="button" aria-label="Close the player"><svg viewBox="0 0 16 16" aria-hidden="true"><path d="M3 3l10 10M13 3L3 13" stroke="currentColor" stroke-width="2" stroke-linecap="round" fill="none"/></svg></button>
    </div>`;
    document.body.appendChild(el);
    const $ = (id) => document.getElementById(id);
    $("pd-play").onclick = toggle;
    $("pd-prev").onclick = () => step(-1);
    $("pd-next").onclick = () => step(1);
    $("pd-close").onclick = () => stop(true);
    $("pd-canvas").onclick = (e) => {
      if (!P.item || !P.item.clip || P.tried) return;   // (a device plays a phrase from its start: there is no place to jump to)
      const r = e.currentTarget.getBoundingClientRect();
      start(P.item, ((e.clientX - r.left) / r.width) * (P.dur || 0));
    };
    el.addEventListener("click", async (e) => {
      const b = e.target.closest("[data-pd]");
      if (!b || !P.item) return;
      const it = P.item;
      if (b.dataset.pd === "keep" && it.keep) {
        b.disabled = true;
        const r = await it.keep(it, P.tried);
        if (r === false) { b.disabled = false; return; }
        it.kept = true; it.keep = null; P.tried = null;   // (kept: the device holds it now, nothing is put back)
        draw(); tell();
      } else if (b.dataset.pd === "back") { await putBack(); stop(false); }
      else if (b.dataset.pd === "link" && it.link && it.link.go) it.link.go(it);
    });
    el.addEventListener("change", (e) => {
      if (e.target.id !== "pd-cont") return;
      P.cont = e.target.checked;
      try { localStorage.setItem("pung.player.cont", P.cont ? "1" : "0"); } catch (err) { /* not kept */ }
    });
  }
  function draw() {
    build();
    const it = P.item, $ = (id) => document.getElementById(id);
    el.classList.toggle("up", !!it);
    document.documentElement.style.setProperty("--dock-h", it ? el.offsetHeight + "px" : "0px");
    if (!it) return;
    $("pd-title").textContent = it.name || "";
    $("pd-sub").textContent = it.sub || "";
    $("pd-play").innerHTML = P.on || P.loading ? PAUSE : PLAY;
    const i = P.queue.findIndex((q) => q.key === it.key);
    $("pd-prev").disabled = i <= 0; $("pd-next").disabled = i < 0 || i >= P.queue.length - 1;
    const dev = P.tried || (P.loading && it.device ? it.device : null);   // (said while the device takes the sound in, too)
    const via = dev ? `<span class="pd-via"><i class="pd-led"></i>On ${esc(dev.name)}${dev.track ? " · " + esc(dev.track) : ""}</span>`
      : it.clip ? `<span class="pd-via">A recording</span>` : "";
    const act = it.kept ? `<span class="pd-kept">${esc(it.keptLabel || "✓ In your presets")}</span>`
      : (it.keep ? `<button class="btn small primary" type="button" data-pd="keep">${esc(it.keepLabel || "Keep it")}</button>` : "") +
        (P.tried ? `<button class="btn small on-stage" type="button" data-pd="back">Put back</button>` : "") +
        (it.link ? `<button class="btn small on-stage" type="button" data-pd="link">${esc(it.link.label)}</button>` : "");
    $("pd-act").innerHTML = `${via}<label class="pd-cont"><input type="checkbox" id="pd-cont" ${P.cont ? "checked" : ""}>Keep playing</label>${act}`;
    paint();
  }
  function paint() {
    const it = P.item;
    if (!it || !el) return;
    wave(document.getElementById("pd-canvas"), it.wave || "", frac(), css("--amber") || "#ff8a1f", "#4a4f57");
    const t = document.getElementById("pd-time");
    if (t) t.textContent = P.dur ? `${pos().toFixed(1)} / ${P.dur.toFixed(1)} s` : "";
    P.frames.forEach((f) => { try { f(); } catch (e) { /* a section's own trouble */ } });
  }
  function run() {
    cancelAnimationFrame(P.raf);
    const tick = () => { paint(); if (P.on) P.raf = requestAnimationFrame(tick); };
    tick();
  }
  function say(t) { if (window.PungToast) window.PungToast(t, true); }

  // ---- playing ---------------------------------------------------------------------------------
  function halt() {
    if (P.node) { P.node.onended = null; try { P.node.stop(); } catch (e) { /* not started */ } P.node = null; }
    clearTimeout(P.timer); clearTimeout(P.watch); cancelAnimationFrame(P.raf);
    P.on = false; P.loading = false;
  }
  async function putBack() {
    const t = P.tried;
    P.tried = null;
    if (t) await json(`/api/devices/${t.n}/sounds/cancel`, {});
  }
  function ended(gen) {
    if (gen !== P.gen) return;
    P.on = false; P.node = null; P.at = 0;
    const i = P.queue.findIndex((q) => P.item && q.key === P.item.key), nx = P.queue[i + 1];
    if (P.cont && nx) { start(nx, 0); return; }
    draw(); tell();
  }
  async function start(it, from) {
    halt();
    const gen = ++P.gen;
    const was = P.tried;
    P.item = it; P.loading = true; P.at = 0; P.dur = it.seconds || 0;
    // a device of its instrument in the Set plays it; a device that was trying another sound gets its own back
    // unless this one is tried on the same device
    if (was && (!it.device || it.device.n !== was.n)) await putBack();
    draw(); tell();
    if (it.device) {
      const d = it.device;
      const t = await json(`/api/devices/${d.n}/sounds/try`, d.ref);
      if (gen !== P.gen) return;
      if (t.ok === false) { P.loading = false; say(t.error || "That sound could not be tried"); draw(); tell(); return; }
      P.tried = d;
      for (let i = 0; i < 120; i++) {   // the sound in (fetched from its holder where it is the network's, then loaded)
        const v = (await json(`/api/devices/${d.n}/sounds`)).sounds || {};   // (the device's sounds as its page has them: sounds_device.go, View)
        if (gen !== P.gen) return;
        if (v.error) { P.loading = false; say(v.error); draw(); tell(); return; }
        if (!v.loading && v.applied && v.applied.source === d.ref.source && (d.ref.source === "factory" ? v.applied.index === d.ref.index : v.applied.name === d.ref.name)) break;
        await sleep(150);
      }
      const ph = await json(`/api/devices/${d.n}/phrase`, { tags: it.tags || [] });
      if (gen !== P.gen) return;
      P.dur = ((ph && ph.seconds) || 4) + 1.2; P.loading = false; P.on = true; P.t0 = performance.now();
      P.timer = setTimeout(() => ended(gen), P.dur * 1000);
      draw(); tell(); run();
      return;
    }
    if (!it.clip) { P.loading = false; say(it.why || "There is no recording of it yet"); draw(); tell(); return; }
    try {
      kick();
      // not running: suspended (a browser's rule) or, on an iPad or iPhone, "interrupted" (a call, the screen
      // locked, another app's sound). Asked again here; kick() asked in the press itself
      if (P.ctx.state !== "running") { try { await P.ctx.resume(); } catch (e) { /* the watch below sees it */ } }
      let b = bufs.get(it.clip);
      if (!b) {
        const r = await fetch(it.clip);
        if (!r.ok) throw new Error("no clip");
        const ab = await r.arrayBuffer();
        b = await new Promise((ok, no) => P.ctx.decodeAudioData(ab, ok, no));
        if (bufs.size > 60) bufs.delete(bufs.keys().next().value);
        bufs.set(it.clip, b);
      }
      if (gen !== P.gen) return;
      const n = (P.node = P.ctx.createBufferSource());
      n.buffer = b; n.connect(P.ctx.destination); P.dur = b.duration;
      const at = Math.max(0, Math.min(from || 0, P.dur - 0.05));
      n.onended = () => { if (P.node === n) ended(gen); };
      n.start(0, at); P.t0 = P.ctx.currentTime - at;
      P.loading = false; P.on = true;
      draw(); tell(); run();
      // a context that does not move plays nothing and never ends: the button would stand on "pause" for good
      // (the owner's iPad, 2026-12-07: "the play button becomes stale after the first play"). Then this one is
      // let go, the button is "play" again, and the next press makes a new one in the press itself.
      const ctx = P.ctx, t0 = ctx.currentTime;
      clearTimeout(P.watch);
      P.watch = setTimeout(() => {
        if (gen !== P.gen || P.node !== n || ctx.currentTime > t0) return;
        halt(); P.gen++; P.at = 0;
        try { ctx.close(); } catch (e) { /* gone already */ }
        if (P.ctx === ctx) { P.ctx = null; bufs.clear(); }
        draw(); tell();
      }, 900);
      const i = P.queue.findIndex((q) => q.key === it.key), nx = P.queue[i + 1];   // the next one, ready before it is asked for
      if (nx && nx.clip && !nx.device && !bufs.has(nx.clip)) fetch(nx.clip).then((r) => (r.ok ? r.arrayBuffer() : null)).then((ab) => ab && P.ctx.decodeAudioData(ab, (bb) => bufs.set(nx.clip, bb), () => {})).catch(() => {});
    } catch (e) {
      if (gen !== P.gen) return;
      P.loading = false; P.on = false;
      say("That recording could not be played");
      draw(); tell();
    }
  }
  // kick: the page's sound made, or woken, IN the press: an iPad or iPhone lets it start or come back only there,
  // not a moment later when the recording has been fetched
  function kick() {
    try {
      if (!P.ctx) P.ctx = new (window.AudioContext || window.webkitAudioContext)();
      if (P.ctx.state !== "running") { const r = P.ctx.resume(); if (r && r.catch) r.catch(() => {}); }
    } catch (e) { /* no sound in this browser: start() says so */ }
  }
  function toggle() {
    if (!P.item) return;
    if (P.on || P.loading) { P.at = P.tried ? 0 : pos(); halt(); P.gen++; draw(); tell(); }
    else { if (P.item.clip && !P.item.device) kick(); start(P.item, P.at >= (P.dur || 0) - 0.1 ? 0 : P.at); }
  }
  function step(d) {
    const i = P.queue.findIndex((q) => P.item && q.key === P.item.key), nx = P.queue[i + d];
    if (nx) { if (nx.clip && !nx.device) kick(); start(nx, 0); }
  }
  async function stop(close) {
    halt(); P.gen++;
    await putBack();
    if (close) { P.item = null; P.queue = []; }
    draw(); tell();
  }

  // Space plays and pauses, wherever the hands are not typing or on a control of their own
  document.addEventListener("keydown", (e) => {
    if (e.key !== " " || !P.item || e.metaKey || e.ctrlKey || e.altKey) return;
    if (/^(INPUT|TEXTAREA|SELECT|BUTTON|A)$/.test(e.target.tagName) || e.target.isContentEditable) return;
    e.preventDefault(); toggle();
  });
  // a page left with a sound on trial: the device gets its own back
  window.addEventListener("pagehide", () => { if (P.tried && navigator.sendBeacon) navigator.sendBeacon(`/api/devices/${P.tried.n}/sounds/cancel`); });
  window.addEventListener("resize", () => { if (P.item) draw(); });

  window.PungPlayer = {
    // play: this sound, standing among these (the row it is in: previous, next, Keep playing)
    play(item, queue) { if (queue) P.queue = queue; else if (!P.queue.some((q) => q.key === item.key)) P.queue = [item]; if (item.clip && !item.device) kick(); start(item, 0); },
    toggle, step, stop,
    key: () => (P.item ? P.item.key : ""),
    active: () => P.on || P.loading,
    frac,
    on(f) { P.subs.push(f); },          // something changed: a section marks its rows
    frame(f) { P.frames.push(f); },     // while it plays: a section draws its row's progress
    wave, hueVar, leaf, css, PLAY, PAUSE,
  };
})();
