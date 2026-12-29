// rack.js: the Rack — Pung playing without a DAW (docs/PUNG-RACK.md).
//
// The page is the rack's one interface: chains, each one a MIDI
// channel and a key zone, holding the devices Live's words call a chain (MIDI
// effects, one instrument, audio effects). Everything here is the deployment's
// own: /api/rack says what it is, /api/rack/moving what moves.
//
// Two rules it keeps:
//   * nothing moves unless something sounds (UX-GUIDELINES.md): the meters and
//     the keys are read often while a note is held and twice a second at rest.
//   * a device of the rack's is a Pung device: its panel is the strips Pung
//     draws for every window (strips.js), its sounds with them. This page
//     never draws a second one.
(function () {
  const $ = (id) => document.getElementById(id);
  // a plugin instance's rack (an iPad's Pung Rack: racks.go) when the page is opened with ?rack=<n>; Pung's own rack else
  const RACK = (() => {
    const n = new URLSearchParams(location.search).get("rack");
    return n && /^\d+$/.test(n) ? `/api/racks/${n}` : "/api/rack";
  })();
  const at = (path) => (path === "/api/rack" || path.startsWith("/api/rack/") ? RACK + path.slice(9) : path);
  const api = async (path, opts) => {
    const r = await fetch(at(path), opts);
    const j = await r.json().catch(() => ({ ok: false, error: r.statusText }));
    if (!r.ok && j.ok !== false) j.ok = false;
    return j;
  };
  // changes: how many of the rack this page has begun or ended. What was asked before one is of the rack as it was, and is
  // not shown (readAll): the reading of every five seconds, on its way when M was pressed, took the press back (2026-12-22)
  let changes = 0, changing = 0;
  const change = async (f) => { changes++; changing++; try { return await f(); } finally { changes++; changing--; } };
  const post = (path, body) => { const f = () => api(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body || {}) }); return path === "/api/rack/note" ? f() : change(f); };
  // doing: one long change of the rack at a time, said while it runs (docs/WAITING.md). Adding a device, opening a
  // saved rack, choosing the audio device, switching the rack on hold its lock for seconds: a second press queued
  // behind the first (an instrument added twice) and the page looked frozen. A press meanwhile is answered with what it
  // waits for.
  let busy = null;
  async function doing(verb, f) {
    if (busy) return { ok: false, error: `Waits for ${busy.verb}, ${Math.round((Date.now() - busy.at) / 1000)} s so far` };
    busy = { verb, at: Date.now() };
    showBusy();
    const tick = setInterval(showBusy, 1000);
    try { return await f(); } finally { clearInterval(tick); busy = null; showBusy(); }
  }
  function showBusy() {
    let el = $("rk-busy");
    if (!busy) { if (el) el.remove(); return; }
    if (!el) {
      el = document.createElement("div");
      el.id = "rk-busy"; el.className = "wt-bands"; el.setAttribute("aria-live", "polite");
      $("rk-err").insertAdjacentElement("afterend", el);
    }
    const s = Math.round((Date.now() - busy.at) / 1000);
    el.innerHTML = `<div class="wt-band s-running"><div class="wt-head"><b><i class="wt-spin" aria-hidden="true"></i>${esc(busy.verb)}</b><span class="wt-fig">${s >= 2 ? `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}` : ""}</span></div>
      <div class="wt-meter s-running moving"><i style="width:30%"></i></div>
      <div class="wt-sub"><span>The next change to the rack waits for this one</span><span class="wt-fig"></span></div></div>`;
  }
  const del = (path) => change(() => api(path, { method: "DELETE" }));
  const toast = (t, bad) => (window.PungToast ? PungToast(t, bad) : null);
  const ask = (t, yes, danger) => (window.PungConfirm ? PungConfirm(t, yes, danger) : Promise.resolve(true));

  const BLACK = [1, 3, 6, 8, 10];
  const NOTE = ["C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"];
  const noteName = (n) => NOTE[((n % 12) + 12) % 12] + (Math.floor(n / 12) - 2);
  const ZONES = { midi_fx: "MIDI effects · before", instrument: "Instrument", audio_fx: "Audio effects · after" };
  const CLS = { midi_fx: "midi", instrument: "inst", audio_fx: "afx" };
  const esc = (s) => String(s == null ? "" : s).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

  // a meter reads in decibels, as every mixer's does: −60 dB is the left edge
  const meterPos = (v) => (v <= 0.0005 ? 0 : Math.max(0, Math.min(1, (20 * Math.log10(v) + 60) / 66)));
  const dbText = (d) => (d > 0 ? "+" : "") + Number(d).toFixed(1) + " dB";
  const panText = (p) => (Math.abs(p) < 0.005 ? "centre" : (p < 0 ? "L" : "R") + Math.round(Math.abs(p) * 50));

  const S = {
    r: null,          // the whole rack, as /api/rack says it
    gen: -1,
    // What the chain's view shows: chain, its id (0: the master, -1: nothing
    // yet); dev, the place of the device in it whose panel is shown (-1: none).
    sel: { chain: -1, dev: -1 },
    view: "chain",    // rack, keys or chain
    folded: false,    // the list of chains at the side
    zone: false,      // Channel & keys is open
    sounds: false,    // the device's sounds in its panel's place
    out: {},          // devices playing in a window of their own, by their slot
    mods: null,       // what may stand in a chain
    peaks: {},        // the peak that stands, per chain (and "m" for the master)
    lit: {},          // the MIDI lamp per chain: when it was last struck
    midiSeen: 0,
    busy: false,
    kbOn: false, kbLo: 48, kbVel: 100, kbHold: false, kbTo: 0, kbDown: new Set(),
    fast: 0,          // while this is in the future, the page reads often
    settings: "",     // which fact is open: rack, output, midi, tempo, load
    saved: null,      // the racks kept here, once the library has been opened
    tried: false,
  };

  // ======================= reading =========================================
  async function readAll() {
    const asked = changes, v = await api("/api/rack");
    S.tried = true;
    if (!v.ok) return;
    if (changes !== asked || changing) { clearTimeout(S.again); S.again = setTimeout(readAll, 250); return; } // (asked again once it has settled)
    S.r = v;
    S.gen = v.gen === undefined ? S.gen : v.gen;
    if (v.possible === false) { markPossible(false); return; }
    markPossible(true);
    if (!S.mods) S.mods = (await api("/api/rack/modules")).modules || [];
    render();
  }

  function markPossible(yes) {
    const b = document.querySelector('.views button[data-view="rack"]');
    if (b) b.hidden = !yes;
    const sec = $("rack-view");
    if (sec) sec.dataset.possible = yes ? "1" : "0";
  }

  // ======================= the whole view ==================================
  function render() {
    if (S.fading) return; // (a hand is on a fader: what is drawn anew would take it out of the hand; letting go draws it)
    const r = S.r;
    if (!r || !r.possible) return;
    $("rk-on").checked = !!r.on;
    for (const [id, w, s] of [["rk-undo", "Undo", r.undo], ["rk-redo", "Redo", r.redo]]) { const b = $(id); b.disabled = !s; b.title = w + (s ? " " + s : ""); b.setAttribute("aria-label", b.title); }
    $("rk-state").textContent = r.on ? (r.resting ? "resting · wakes on the next note" : "playing") : "off";
    $("rk-state").className = "kicker " + (r.on ? "ok" : "");
    const n = (r.chains || []).length;
    const badge = $("view-rack-count");
    if (badge) { badge.textContent = n || ""; badge.hidden = !n; }

    $("rack-view").dataset.rv = S.view;
    facts();
    views();
    takes();
    kbTargets();
    $("rk-err").hidden = !r.error;
    $("rk-err").textContent = r.error || "";
  }

  // ---- what it plays through, in a line: each a press to its settings
  function facts() {
    const r = S.r, a = r.audio || {}, srcs = r.midi || [], on = srcs.filter((s) => s.on), L = r.load || {};
    const one = (k, name, value, title) => `<button class="rk-fact${S.settings === k ? " on" : ""}" data-set="${k}" data-k="f${k}" aria-expanded="${S.settings === k}" title="${esc(title)}"><span class="kicker">${name}</span><b>${value}</b></button>`;
    const n = (r.chains || []).length;
    put($("rk-facts"),
      one("output", "Output", `<span class="nm">${esc(a.name || "not chosen")}</span>`, a.rate ? `${a.name}: ${(a.rate / 1000).toFixed(1)} kHz, ${a.frames} frames${a.latency_ms ? `, ${a.latency_ms.toFixed(1)} ms out` : ""}` : "Choose what the rack plays through") +
      one("midi", "MIDI in", `<span class="mini" id="rk-act" aria-hidden="true"><i></i><i></i><i></i><i></i><i></i></span><span class="nm">${on.length ? esc(on.map((s) => s.name).join(", ")) : srcs.length ? "none listening" : "no source"}</span>`, `${on.length} of ${srcs.length} source${srcs.length === 1 ? "" : "s"} listened to`) +
      one("tempo", "Tempo", `${(r.tempo || 120).toFixed(1)} BPM`, "The rack's own clock") +
      one("load", "Load", `<span id="rk-load">${Math.round((L.share || 0) * 100)} %</span>`, "What the rack takes of the time it has for a block"));
    const lib = $("rk-lib");
    lib.setAttribute("aria-expanded", String(S.settings === "rack"));
    lib.classList.toggle("on", S.settings === "rack");
    $("rk-h").textContent = r.name || "Rack";
    $("rk-h").title = r.name ? `The rack “${r.name}”, ${n} chain${n === 1 ? "" : "s"}` : "";
    settings();
  }
  function openSettings(k) { S.settings = S.settings === k ? "" : k; settingsAs = ""; facts(); }

  // the strip under the facts: what that fact lets you change
  let settingsAs = ""; // what it was drawn for: not drawn again under a hand while nothing of it changed
  function settings() {
    const box = $("rk-settings"), r = S.r;
    if (!S.settings) { box.hidden = true; box.innerHTML = ""; settingsAs = ""; return; }
    box.hidden = false;
    const as = JSON.stringify([S.settings, S.settings === "output" ? r.audio : S.settings === "midi" ? r.midi : S.settings === "tempo" ? r.tempo : S.settings === "load" ? r.load : [r.name, S.saved]]);
    if (as === settingsAs) return;
    settingsAs = as;
    const a = r.audio || {};
    if (S.settings === "rack") { library(); return; }
    if (S.settings === "output") {
      box.innerHTML = `<div class="rk-fields three">
        <div class="rk-f"><label for="rk-dev">Audio device</label><select id="rk-dev">${(a.devices || []).map((d) =>
          `<option value="${d.id}"${d.id === a.id ? " selected" : ""}>${esc(d.name)}${d.default ? " (the system's)" : ""}</option>`).join("")}</select></div>
        <div class="rk-f"><label for="rk-frames">Block</label><select id="rk-frames">${[64, 128, 256, 512, 1024].map((f) =>
          `<option value="${f}"${f === (a.frames || 512) ? " selected" : ""}>${f} frames${a.rate ? ` · ${(f / a.rate * 1000).toFixed(1)} ms` : ""}</option>`).join("")}</select></div>
        <div class="rk-f"><label>&nbsp;</label><p class="kicker soft">A smaller block answers sooner and asks more of the processor. The rack opens the device the moment you choose.</p></div>
      </div>`;
      const go = async () => {
        const id = +$("rk-dev").value, frames = +$("rk-frames").value;
        const name = ((a.devices || []).find((d) => d.id === id) || {}).name || "the audio device";
        const v = await doing(`Opening ${name}`, () => post("/api/rack/audio", { id, frames }));
        if (v.ok === false) { toast(v.error || "That device did not open.", true); return; }
        S.r = v; render(); toast("Playing through " + (v.audio || {}).name);
      };
      $("rk-dev").onchange = go; $("rk-frames").onchange = go;
      return;
    }
    if (S.settings === "midi") {
      const srcs = r.midi || [];
      box.innerHTML = srcs.length ? `<div class="rk-srcs">${srcs.map((s) => `
        <label class="switch"><input type="checkbox" role="switch" data-src="${s.n}"${s.on ? " checked" : ""}>
        <span class="track" aria-hidden="true"></span><span class="lb">${esc(s.name)}</span></label>`).join("")}
        </div><p class="kicker soft">Every MIDI device macOS sees is listed. A chain hears the source it names, or any of them.</p>`
        : `<p class="kicker soft">No MIDI device is connected. Pung's own keyboard plays the rack meanwhile: the Keyboard button above.</p>`;
      box.querySelectorAll("[data-src]").forEach((c) => (c.onchange = async () => {
        await post(`/api/rack/midi/${c.dataset.src}`, { on: c.checked });
        readAll();
      }));
      return;
    }
    if (S.settings === "tempo") {
      box.innerHTML = `<div class="rk-fields three"><div class="rk-f"><label for="rk-tempo">Tempo</label>
        <div class="rk-fader"><input type="range" id="rk-tempo" min="20" max="300" step="0.5" value="${r.tempo || 120}"><b id="rk-tempov">${(r.tempo || 120).toFixed(1)}</b></div></div>
        <div class="rk-f" style="grid-column:2/-1"><label>&nbsp;</label><p class="kicker soft">What a module that runs in time is told. The rack has no transport of its own yet: a sequencer module runs as soon as it has notes.</p></div></div>`;
      const i = $("rk-tempo");
      i.oninput = () => ($("rk-tempov").textContent = (+i.value).toFixed(1));
      i.onchange = async () => { await post("/api/rack/tempo", { bpm: +i.value }); S.r.tempo = +i.value; facts(); };
      return;
    }
    const L = r.load || {};
    box.innerHTML = `<div class="rk-nums">
      ${[["Of a block", Math.round((L.share || 0) * 100) + " %"], ["Worst block", (L.worst_us || 0) + " µs"],
        ["Blocks", (L.blocks || 0).toLocaleString()], ["Late", String(L.late || 0)], ["Passed over", String(L.skipped || 0)],
        ["Voices", String(L.voices || 0)]].map(([k, v]) => `<div><span class="kicker">${k}</span><b>${v}</b></div>`).join("")}
      </div><p class="kicker soft">A late block is one the audio device asked for while the last was still running: a click. “Passed over” counts devices skipped because a module was busy loading.</p>`;
  }

  // ---- the racks: this one by name, and the ones kept here
  //
  // A rack is saved as a stack, the same file a Live Set's stack is
  // (docs/PUNG-RACK.md, "What is saved"): it names its modules, carries each
  // one's state and sound, and says what a deployment needs to play it. It
  // never carries the audio device: that is this machine's.
  function library() {
    const box = $("rk-settings"), r = S.r;
    const list = S.saved || [];
    box.innerHTML = `<div class="rk-lib">
      <div class="rk-libsave">
        <div class="rk-f"><label for="rk-name">This rack's name</label>
          <input type="text" id="rk-name" spellcheck="false" placeholder="Night rack" value="${esc(r.name || "")}" maxlength="80"></div>
        <button class="btn primary" id="rk-save">Save</button>
        <button class="btn" id="rk-new" title="An empty rack. What it plays through stays as it is.">New rack</button>
      </div>
      ${S.saved === null ? `<p class="kicker soft">Reading what is kept…</p>`
        : list.length ? `<ul class="rk-saved">${list.map((m) => `
          <li${m.file === r.name ? ' class="now"' : ""}>
            <button class="rk-open" data-open="${esc(m.file)}" title="Open this rack">
              <b>${esc(m.name)}</b>
              <small>${m.chains} chain${m.chains === 1 ? "" : "s"} · ${m.devices} device${m.devices === 1 ? "" : "s"}${(m.instruments || []).length ? " · " + esc((m.instruments || []).slice(0, 3).join(", ")) : ""}</small>
            </button>
            <span class="kicker">${m.file === r.name ? "playing now" : m.saved ? ago(new Date(m.saved)) : ""}</span>
            <a class="rk-sq" href="/api/rack/saved/${encodeURIComponent(m.file)}" download="${esc(m.file)}.json" title="The stack as a file">↓</a>
            <button class="rk-sq" data-drop="${esc(m.file)}" title="Delete this rack">✕</button>
          </li>`).join("")}</ul>`
        : `<p class="kicker soft">No rack is kept here yet. Save this one and it is opened again exactly as it stands — every chain, every sound, the mixer.</p>`}
      <p class="kicker soft">A saved rack is a stack: the same file a Set's stack is. What it plays through stays this machine's own.</p>
    </div>`;
    $("rk-save").onclick = () => saveRack($("rk-name").value);
    $("rk-name").onkeydown = (e) => { if (e.key === "Enter") { e.preventDefault(); saveRack($("rk-name").value); } };
    $("rk-new").onclick = newRack;
    box.querySelectorAll("[data-open]").forEach((b) => (b.onclick = () => openRack(b.dataset.open)));
    box.querySelectorAll("[data-drop]").forEach((b) => (b.onclick = () => dropRack(b.dataset.drop)));
    if (S.saved === null) readSaved();
  }

  async function readSaved() {
    const v = await api("/api/rack/saved");
    S.saved = v.saved || [];
    if (S.settings === "rack") library();
  }

  async function saveRack(name) {
    name = (name || "").trim();
    if (!name) { toast("Give the rack a name first.", true); return; }
    const v = await doing(`Saving “${name}”`, () => post("/api/rack/saved", { name }));
    if (v.ok === false) { toast(v.error || "It could not be saved.", true); return; }
    S.saved = v.saved || [];
    if (v.rack) { S.r = v.rack; render(); } else readAll();
    toast("Saved as " + v.name);
  }

  async function openRack(file) {
    const held = (S.r.chains || []).length;
    if (held && !(await ask(`Open “${file}”? The ${held} chain${held === 1 ? "" : "s"} in the rack now go.`, "Open"))) return;
    const v = await doing(`Opening “${file}”`, () => post(`/api/rack/saved/${encodeURIComponent(file)}/open`, {}));
    if (v.ok === false) { toast(v.error || "It could not be opened.", true); return; }
    S.r = v.rack; S.sel = { chain: -1, dev: -1 }; render();
    const t = v.took || {};
    if ((t.missing || []).length) toast(`Opened ${file}. Not installed here: ${t.missing.join(", ")}`, true);
    else if ((t.left || []).length) toast(`Opened ${file}. Left out: ${t.left.join(", ")}`, true);
    else toast(`Opened ${file}: ${t.chains} chain${t.chains === 1 ? "" : "s"}`);
  }

  async function dropRack(file) {
    if (!(await ask(`Delete the rack “${file}”? What is playing now stays as it is.`, "Delete", true))) return;
    const v = await del(`/api/rack/saved/${encodeURIComponent(file)}`);
    if (v.ok === false) { toast(v.error || "It could not be deleted.", true); return; }
    S.saved = v.saved || []; library();
  }

  async function newRack() {
    const held = (S.r.chains || []).length;
    if (held && !(await ask(`An empty rack? The ${held} chain${held === 1 ? "" : "s"} in it now go. Save it first if you want it back.`, "Empty it", true))) return;
    const v = await doing("Emptying the rack", () => post("/api/rack/clear", {}));
    if (v.ok === false) { toast(v.error || "It did not empty.", true); return; }
    S.r = v.rack; S.sel = { chain: -1, dev: -1 }; render(); toast("An empty rack");
  }

  function ago(d) {
    const s = (Date.now() - d.getTime()) / 1000;
    if (isNaN(s)) return "";
    if (s < 90) return "just now";
    if (s < 3600) return `${Math.round(s / 60)} min ago`;
    if (s < 86400 * 2) return `${Math.round(s / 3600)} h ago`;
    return `${Math.round(s / 86400)} days ago`;
  }

  // ---- the rack: the chains, each a row; a press on one opens it
  function chains() {
    const r = S.r;
    put($("rk-list"), (r.chains || []).length ? r.chains.map((c, i) => row(c, i)).join("")
      : `<div class="rk-none"><p class="kicker">Nothing in the rack yet</p>
        <h3>Add a chain, choose a Sound, play</h3>
        <p>A chain is one instrument with its effects, on a MIDI channel of its own. Add as many as the machine carries.</p></div>`);
  }

  function row(c, at) {
    const src = (S.r.midi || []).find((s) => s.n === c.source);
    return `<div class="rk-row${S.sel.chain === c.id ? " on" : ""}${c.mute ? " muted" : ""}" data-id="${c.id}">
      <div class="rk-main" data-row="${c.id}">
        <span class="rk-n">${at + 1}<span class="dot" data-dot="${c.id}"></span></span>
        <div class="rk-name"><button data-open="${c.id}" data-k="o${c.id}" title="Open this chain">${esc(c.name)}</button>${way(c)}</div>
        <div class="rk-midi"><b>${c.channel < 0 ? "ANY CH" : "CH " + (c.channel + 1)}</b> ${esc(src ? src.name : "any source")}</div>
        ${keyStrip(c)}
        <div class="rk-meter" title="Its level"><i data-meter="${c.id}" style="width:0"></i><u data-peak="${c.id}" style="left:0"></u></div>
        <div class="rk-db">${dbText(c.gain_db)}</div>
        <div class="rk-btns">
          <button class="rk-sq plays" data-kb="${c.id}" data-k="k${c.id}" aria-pressed="${S.kbTo === c.id}" title="Pung's keyboard plays this chain alone">K</button>
          <button class="rk-sq" data-mute="${c.id}" data-k="m${c.id}" aria-pressed="${!!c.mute}" title="Mute">M</button>
          <button class="rk-sq solo" data-solo="${c.id}" data-k="s${c.id}" aria-pressed="${!!c.solo}" title="Solo">S</button>
        </div>
      </div>
    </div>`;
  }

  // the keys a chain answers, drawn as the keyboard they are: a split is seen, not read
  function keyStrip(c) {
    const W = 150, H = 24, whites = [];
    for (let n = 0; n < 128; n++) if (!BLACK.includes(n % 12)) whites.push(n);
    const ww = W / whites.length;
    const x = (n) => {
      let k = whites.findIndex((w) => w >= n);
      if (k < 0) k = whites.length - 1;
      return BLACK.includes(n % 12) ? k * ww - ww * 0.3 : k * ww;
    };
    let s = `<svg class="rk-keys" data-keys="${c.id}" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" role="img" aria-label="It answers ${noteName(c.key_lo)} to ${noteName(c.key_hi)}">`;
    whites.forEach((n, k) => {
      s += `<rect class="${n >= c.key_lo && n <= c.key_hi ? "in-wk" : "wk"}" x="${(k * ww).toFixed(2)}" y="0" width="${(ww - 0.35).toFixed(2)}" height="${H}"/>`;
    });
    for (let n = 0; n < 128; n++) if (BLACK.includes(n % 12))
      s += `<rect class="${n >= c.key_lo && n <= c.key_hi ? "in-bk" : "bk"}" x="${x(n).toFixed(2)}" y="0" width="${(ww * 0.62).toFixed(2)}" height="${(H * 0.62).toFixed(1)}"/>`;
    s += `<g data-held="${c.id}"></g>`;
    s += `<rect fill="none" class="edge" x="${x(c.key_lo).toFixed(2)}" y="0.5" width="${Math.max(1, x(c.key_hi) + ww - x(c.key_lo)).toFixed(2)}" height="${H - 1}"/></svg>`;
    return s;
  }
  // where a note sits in that strip, so a held key can be lit over it
  function keyX(n) {
    const whites = [];
    for (let i = 0; i < 128; i++) if (!BLACK.includes(i % 12)) whites.push(i);
    const ww = 150 / whites.length;
    let k = whites.findIndex((w) => w >= n);
    if (k < 0) k = whites.length - 1;
    return [BLACK.includes(n % 12) ? k * ww - ww * 0.3 : k * ww, ww];
  }

  // what Live's own browser calls the module's kind ("Instrument|Synth"): the part that says something
  function tagOf(m) {
    const t = (m.tags || "").split("|").map((x) => x.trim()).filter(Boolean);
    return (t.length > 1 ? t[t.length - 1] : t[0] || "").toLowerCase();
  }

  function notes(sel) {
    let s = "";
    for (let n = 0; n < 128; n++) s += `<option value="${n}"${n === sel ? " selected" : ""}>${noteName(n)}</option>`;
    return s;
  }

  // ---- the master, the last row; what it plays is recorded here
  function master() {
    const m = S.r.master || { devices: [] }, rec = S.r.rec || {}, box = $("rk-master");
    box.className = "rk-master" + (S.sel.chain === 0 ? " on" : "");
    put(box, `<div class="rk-mrow" data-row="0">
      <span class="rk-n">M</span>
      <div class="rk-name"><button data-open="0" data-k="o0" title="Open the master">Master</button>${way(chainOf(0))}</div>
      <div class="rk-meter" title="The master's level"><i data-meter="m" style="width:0"></i><u data-peak="m" style="left:0"></u></div>
      <div class="rk-db">${dbText(m.gain_db)}</div>
      <div class="rk-btns"><button class="rk-sq rec${rec.on ? " on" : ""}" data-rec data-k="rec" title="${rec.on ? "Stop recording" : "Record what the rack plays"}">●</button></div></div>`);
  }
  async function record() {
    const v = await post("/api/rack/record", { on: !(S.r.rec || {}).on });
    if (v.ok === false) { toast(v.error, true); return; }
    S.r.rec = v.rec; S.r.takes = v.takes; render(); readAll();
    if (!v.rec.on && v.rec.name) toast("Recorded " + v.rec.seconds.toFixed(1) + " s: " + v.rec.name + ". It is in the Rack view.");
  }

  // what has been recorded
  function takes() {
    const box = $("rk-takes"), list = (S.r.takes || []);
    const rec = S.r.rec || {};
    if (!list.length && !rec.on) { box.hidden = true; box.innerHTML = ""; return; }
    box.hidden = false;
    box.innerHTML = `${rec.on ? `<p class="kicker rec-now"><i class="led bad"></i> Recording · ${rec.seconds.toFixed(1)} s · peak ${(20 * Math.log10(Math.max(1e-6, rec.peak))).toFixed(1)} dB</p>` : ""}
      ${list.length ? `<h4>Recorded</h4><ul class="rk-takes">${list.slice(0, 8).map((t) => `
        <li><a href="${at("/api/rack/takes/" + encodeURIComponent(t.name))}" download>${esc(t.name)}</a>
        <span>${t.seconds.toFixed(1)} s · ${(t.bytes / 1048576).toFixed(1)} MB</span>
        <button class="rk-sq" data-take="${esc(t.name)}" title="Delete it">✕</button></li>`).join("")}</ul>` : ""}`;
    box.querySelectorAll("[data-take]").forEach((b) => (b.onclick = async () => {
      if (!(await ask("Delete " + b.dataset.take + "?", "Delete", true))) return;
      const v = await del("/api/rack/takes/" + encodeURIComponent(b.dataset.take));
      S.r.takes = v.takes || []; takes();
    }));
  }

  // ======================= the three views =================================
  // The rack (every chain in a row), the keys (every chain's zone), a chain (the chains at the side, one of them beside
  // them, its instrument's compartments one under the other): the same three, in the same words, as an iPad's Rack
  // (ios/shared/Rack/RackScreen.swift; the owner, 2026-12-22, from a mockup: site/docs/panel-strip/rack-computer.html).
  // Which one was open is kept in this browser.
  const VIEWS = ["rack", "keys", "chain"], keep = (k, v) => { try { localStorage.setItem(k, v); } catch (e) { /* this visit */ } }, kept = (k) => { try { return localStorage.getItem(k); } catch (e) { return null; } };
  S.view = VIEWS.includes(kept("pung.rack.view")) ? kept("pung.rack.view") : "chain";
  S.folded = kept("pung.rack.folded") === "1";
  function setView(v) { S.view = v; keep("pung.rack.view", v); render(); }

  // put: an element drawn again only when it says something else, so that nothing is taken from under a hand or a key: a
  // press needs the button it began on, a field what is being written into it. Where the keyboard was is where it stays.
  function put(el, html) {
    if (el.drawnAs === html) return false;
    const a = document.activeElement, k = a && el.contains(a) && a !== el ? a.dataset.k : null, top = el.scrollTop, left = el.scrollLeft;
    el.drawnAs = html;
    el.innerHTML = html;
    if (k) { const b = el.querySelector(`[data-k="${CSS.escape(k)}"]`); if (b) b.focus({ preventScroll: true }); }
    el.scrollTop = top; el.scrollLeft = left;
    return true;
  }

  // sel: a chain, on the device of it that plays (its Sound; else its first; -1: there is none)
  function pick(chain, dev) {
    const c = chainOf(chain);
    if (dev === undefined && c) { dev = c.devices.findIndex((d) => d.kind === "instrument"); if (dev < 0) dev = c.devices.length ? 0 : -1; }
    if (chain !== S.sel.chain) { S.sounds = false; if (chain === 0) S.zone = false; }
    if (dev !== S.sel.dev) S.sounds = false;
    S.sel = { chain, dev };
    render();
  }

  // the master is a chain like any other here: a path of effects and a level
  function chainOf(id) {
    if (id === 0) {
      const m = S.r.master || { devices: [] };
      return { id: 0, master: true, name: "Master", devices: m.devices || [], gain_db: m.gain_db };
    }
    return (S.r.chains || []).find((c) => c.id === id);
  }

  function views() {
    const r = S.r;
    let c = chainOf(S.sel.chain);
    if (!c) { // nothing chosen yet, or it is gone: the first chain, on its Sound
      c = (r.chains || [])[0];
      S.sel = { chain: c ? c.id : 0, dev: c ? c.devices.findIndex((d) => d.kind === "instrument") : -1 };
      c = c || chainOf(0);
    }
    if (S.sel.dev >= c.devices.length) S.sel.dev = c.devices.length - 1;
    document.querySelectorAll("#rk-views [data-rv]").forEach((b) => b.setAttribute("aria-pressed", String(b.dataset.rv === S.view)));
    $("rk-over").hidden = S.view !== "rack";
    $("rk-lanes").hidden = S.view !== "keys";
    $("rk-split").hidden = S.view !== "chain";
    if (S.view === "rack") { chains(); master(); }
    if (S.view === "keys") lanes();
    if (S.view === "chain") { side(); detail(c); } else unmount();
  }

  // what a chain is made of: each device by its kind's colour and its name, the way the sound goes
  const way = (c) => `<span class="rk-way">${c.devices.length ? c.devices.map((d) => `<span class="${CLS[d.kind]}${d.bypass ? " by" : ""}"><i></i>${esc(d.name)}</span>`).join("")
    : `<span>${c.master ? "the limiter alone" : "nothing in it yet"}</span>`}</span>`;
  const hears = (c) => {
    const src = (S.r.midi || []).find((s) => s.n === c.source);
    return [src ? src.name : c.channel < 0 ? "Any channel" : "", c.channel < 0 ? (src ? "any channel" : "") : "Channel " + (c.channel + 1)].filter(Boolean).join(", ");
  };
  const zoneText = (c) => `${hears(c)} · ${c.key_lo <= 0 && c.key_hi >= 127 ? "all keys" : noteName(c.key_lo) + " to " + noteName(c.key_hi)} · ${c.vel_lo <= 1 && c.vel_hi >= 127 ? "every velocity" : "velocity " + c.vel_lo + " to " + c.vel_hi}`;

  // ---- the chains at the side: each with what it is made of and its level; folded, its name and its level
  function side() {
    const r = S.r, rec = r.rec || {};
    const one = (c, i) => `<div class="rk-srow${S.sel.chain === c.id ? " on" : ""}${c.mute ? " muted" : ""}" data-chain="${c.id}">
      <button class="rk-sname" data-pick="${c.id}" data-k="c${c.id}" aria-current="${S.sel.chain === c.id}"><span class="rk-n">${c.master ? "" : i + 1}<span class="dot" data-dot="${c.id}"></span></span><span class="rk-t"><b>${esc(c.name)}</b>${way(c)}</span></button>
      <span class="rk-btns">${c.master
        ? `<button class="rk-sq rec${rec.on ? " on" : ""}" data-rec data-k="rec" title="${rec.on ? "Stop recording" : "Record what the rack plays"}" aria-label="${rec.on ? "Stop recording" : "Record what the rack plays"}">●</button>`
        : `<button class="rk-sq" data-mute="${c.id}" data-k="m${c.id}" aria-pressed="${!!c.mute}" title="Mute" aria-label="Mute ${esc(c.name)}">M</button><button class="rk-sq solo" data-solo="${c.id}" data-k="s${c.id}" aria-pressed="${!!c.solo}" title="Solo" aria-label="Solo ${esc(c.name)}">S</button>`}</span>
      <span class="rk-lv" aria-hidden="true"><i data-meter="${c.master ? "m" : c.id}"></i></span></div>`;
    $("rk-split").classList.toggle("fold", S.folded);
    put($("rk-side"), `<div class="rk-shead"><span class="kicker">Chains</span><button class="rk-sq" data-fold data-k="fold" aria-expanded="${!S.folded}" title="${S.folded ? "Open the list of chains" : "Fold the list of chains"}" aria-label="${S.folded ? "Open the list of chains" : "Fold the list of chains"}"><svg viewBox="0 0 16 16" aria-hidden="true"><path d="M8 3 3 8l5 5M13 3 8 8l5 5"/></svg></button></div>
      ${(r.chains || []).map(one).join("")}
      <button class="rk-sadd" id="rk-addbtn" data-addchain data-k="add" title="Add a chain"><b>+</b><span>Add a chain</span></button>
      <div class="rk-smaster">${one(chainOf(0), -1)}</div>`);
  }

  // ---- the chain chosen: its name, how it is played, its way from left to right, the panel of the device chosen, its level
  const KINDNAME = { midi_fx: "MIDI FX", instrument: "Sound", audio_fx: "Audio FX" };
  // who made it, in a line (credits.js): in the list under each name; for the device chosen under its name, where a press
  // opens everybody who worked on it
  const madeBy = (m) => (window.PungCredits && m ? PungCredits.text({ credits: m.credits, author: m.maker }) : "");

  function detail(c) {
    const d = S.sel.dev >= 0 ? c.devices[S.sel.dev] : null, none = !c.master && !(S.r.chains || []).length;
    put($("rk-dhead"), none ? "" : `<div><h2>${esc(c.name)}</h2><p>${c.master ? "Everything the rack plays goes through here" : esc(zoneText(c))}</p></div>
      ${c.master ? "" : `<button class="btn" data-zone data-k="zone" aria-expanded="${!!S.zone}">Channel &amp; keys</button>`}`);
    const z = $("rk-zone");
    z.hidden = !S.zone || !!c.master || none;
    if (!z.hidden) put(z, zone(c));
    put($("rk-path"), none ? `<div class="rk-none"><p class="kicker">Nothing in the rack yet</p><h3>Add a chain, choose a Sound, play</h3>
      <p>A chain is one instrument with its effects, on a MIDI channel of its own. Add as many as the machine carries.</p><button class="btn primary" data-addchain>Add a chain</button></div>` : path(c));
    level(c, none);
    panel(c, d);
  }

  function path(c) {
    const card = (d, i) => `<button class="rk-seg ${CLS[d.kind]}${S.sel.dev === i ? " on" : ""}${d.bypass ? " by" : ""}" data-seg="${i}" data-k="d${d.id}"${d.kind === "instrument" ? "" : ` draggable="true"`} data-dev="${d.id}" data-kind="${d.kind}" data-at="${i}" aria-pressed="${S.sel.dev === i}">
      <span class="k">${KINDNAME[d.kind]}${d.bypass ? " · off" : ""}</span><b>${esc(d.name)}</b>${d.n < 0 ? "<small>not loaded</small>" : ""}</button>`;
    const plus = (kind, cls, words) => `<button class="rk-plus ${cls}" data-plus="${kind}" data-k="p${kind}" aria-label="Add ${words}"><b>+</b>${KINDNAME[kind]}</button>`;
    const of = (k) => c.devices.map((d, i) => [d, i]).filter(([d]) => d.kind === k).map(([d, i]) => card(d, i));
    const ar = '<span class="rk-arrow" aria-hidden="true">→</span>';
    const inst = of("instrument"), all = c.master ? of("audio_fx") : [...of("midi_fx"), ...(inst.length ? inst : [plus("instrument", "inst", "a Sound")]), ...of("audio_fx")];
    return (c.master ? "" : plus("midi_fx", "midi", "a MIDI FX")) + all.join(ar) + (c.master && c.devices.length >= 8 ? "" : plus("audio_fx", "afx", "an Audio FX"));
  }

  // how a chain is played, in the panel's own grammar: a row of sections, each with its name and its value
  function zone(c) {
    const srcs = S.r.midi || [];
    return `<div class="rk-secs">
        <section class="rk-sec"><header><i class="dot" data-dot="${c.id}"></i>Plays from<b>${c.channel < 0 ? "ANY CH" : "CH " + (c.channel + 1)}</b></header>
          <div class="rk-two">
            <select data-f="source" data-k="fsource" aria-label="Which MIDI source this chain listens to">
              <option value="-1"${c.source < 0 ? " selected" : ""}>Any source</option>
              ${srcs.map((x) => `<option value="${x.n}"${x.n === c.source ? " selected" : ""}>${esc(x.name)}</option>`).join("")}</select>
            <select data-f="channel" data-k="fchannel" class="narrow" aria-label="Which MIDI channel">
              <option value="-1"${c.channel < 0 ? " selected" : ""}>Any</option>
              ${Array.from({ length: 16 }, (_, i) => `<option value="${i}"${i === c.channel ? " selected" : ""}>${i + 1}</option>`).join("")}</select>
          </div>
          <div class="rk-ticks"><span>${c.source < 0 && c.channel < 0 ? "every note the rack is sent"
            : c.source < 0 ? "every source, on that channel" : "that source only"}</span></div></section>
        <section class="rk-sec key"><header><i class="dot"></i>Key zone<b>${noteName(c.key_lo)} – ${noteName(c.key_hi)}</b></header>
          ${keyStrip(c)}
          <div class="rk-two">
            <select data-f="key_lo" data-k="fkey_lo" aria-label="The lowest key">${notes(c.key_lo)}</select>
            <select data-f="key_hi" data-k="fkey_hi" aria-label="The highest key">${notes(c.key_hi)}</select></div></section>
        <section class="rk-sec vel"><header><i class="dot"></i>Velocity<b>${c.vel_lo} – ${c.vel_hi}</b></header>
          ${velWedge(c.vel_lo, c.vel_hi)}
          <div class="rk-two">
            <input type="number" min="1" max="127" value="${c.vel_lo}" data-f="vel_lo" data-k="fvel_lo" aria-label="The softest it answers">
            <input type="number" min="1" max="127" value="${c.vel_hi}" data-f="vel_hi" data-k="fvel_hi" aria-label="The hardest it answers"></div></section>
        <section class="rk-sec"><header><i class="dot"></i>Transpose<b>${c.transpose > 0 ? "+" : ""}${c.transpose} ST</b></header>
          <select data-f="transpose" data-k="ftranspose" aria-label="Transpose">${Array.from({ length: 49 }, (_, i) => i - 24).map((t) =>
            `<option value="${t}"${t === c.transpose ? " selected" : ""}>${t > 0 ? "+" : ""}${t} semitones</option>`).join("")}</select></section>
      </div>
      <div class="rk-named"><label>Name <input type="text" value="${esc(c.name)}" data-f="name" data-k="fname" spellcheck="false" aria-label="The chain's name"></label>
        <button class="btn danger" data-ddrop="${c.id}">Remove the chain</button></div>`;
  }

  // the velocity window, drawn as the ramp it is: soft at the left, hard at the right
  function velWedge(lo, hi) {
    const x = (v) => ((v - 1) / 126) * 100;
    return `<svg class="rk-vel" viewBox="0 0 100 26" preserveAspectRatio="none" role="img"
      aria-label="It answers velocity ${lo} to ${hi}">
      <polygon points="0,25 100,25 100,2" class="all"/>
      <clipPath id="rk-vw"><rect x="${x(lo).toFixed(2)}" y="0" width="${(x(hi) - x(lo)).toFixed(2)}" height="26"/></clipPath>
      <polygon points="0,25 100,25 100,2" class="in" clip-path="url(#rk-vw)"/>
      <rect x="${x(lo).toFixed(2)}" y="0.5" width="${Math.max(1, x(hi) - x(lo)).toFixed(2)}" height="25" class="edge"/></svg>`;
  }

  function level(c, none) {
    const box = $("rk-level");
    box.hidden = none;
    if (none) return;
    const id = c.master ? "m" : c.id, l = c.master ? S.r.master : c;
    put(box, `<div class="rk-kn"><span class="kicker">Volume</span><div class="rk-fader"><input type="range" min="-60" max="12" step="0.5" value="${l.gain_db}" data-fader="gain_db" data-k="vol" aria-label="${c.master ? "The master's volume" : "Volume"}"><b>${dbText(l.gain_db)}</b></div></div>
      ${c.master ? `<label class="switch"><input type="checkbox" role="switch" id="f-lim" data-k="lim"${l.limiter ? " checked" : ""}><span class="track" aria-hidden="true"></span><span class="lb">Limiter: nothing leaves above 0 dB</span></label>`
        : `<div class="rk-kn pan"><span class="kicker">Pan</span><div class="rk-fader"><input type="range" min="-50" max="50" step="1" value="${Math.round(c.pan * 50)}" data-fader="pan" data-k="pan" aria-label="Pan"><b>${panText(c.pan)}</b></div></div>`}
      <div class="rk-lvl" title="${c.master ? "The master's level" : "Its level"}"><i data-meter="${id}"></i><u data-peak="${id}"></u></div>`);
  }

  // ---- the panel: the page of strips (strips.js), mounted once for a device and left alone while anything else changes.
  // There is no second drawing of an instrument in Pung: it is the one its windows and an iPad show.
  let strips = null, stripsOf = null, loading = null; // the mounted strips; the slot they are of; what they need, fetched once

  function needPanel() {
    if (window.PungStrips) return Promise.resolve();
    if (!loading) {
      const one = (src) => new Promise((ok, no) => {
        const el = document.createElement("script");
        el.src = src; el.onload = ok; el.onerror = () => no(new Error(src));
        document.head.appendChild(el);
      });
      const css = document.createElement("link");
      css.rel = "stylesheet"; css.href = "/strips.css";
      const seen = new Promise((ok) => { css.onload = css.onerror = ok; });
      document.head.prepend(css); // (before the page's own: the Rack dresses the strips in its colours, app.css)
      loading = Promise.all([one("/panel.js").then(() => one("/window.js")).then(() => one("/compartments.js")).then(() => one("/moves.js")).then(() => one("/strips.js")), seen]);
      loading.catch(() => { loading = null; });
    }
    return loading;
  }

  function unmount() {
    if (strips) strips.stop();
    strips = null; stripsOf = null;
    const box = $("rk-strips");
    if (box) { box.className = "rk-strips"; box.replaceChildren(); }
  }

  function panel(c, d) {
    const box = $("rk-panel"), live = d && d.n >= 0 && S.r.on, out = d && S.out[d.n];
    box.hidden = !d;
    if (!d) { unmount(); return; }
    put($("rk-phead"), `<div class="rk-who"><h3>${esc(d.name)}</h3>${window.PungCredits ? PungCredits.of(d.module) : ""}</div>
      ${out ? `<button class="btn" data-back="${d.n}">Bring it back</button>` : `
      <button class="btn" data-dby="${d.id}" data-k="by" aria-pressed="${!!d.bypass}" title="Switch it off, keep it in the chain">Bypass</button>
      <button class="btn" data-dpull="${d.id}" data-k="pull">Take it out</button>
      ${live ? `<button class="btn" data-dout="${d.n}" data-k="out" title="These panels in a window of their own">Own window</button>
      <button class="btn" data-dsave="${d.n}" data-k="save" title="Keep the sound as it is now, with your presets">Save sound</button>
      <span class="rk-views" role="group" aria-label="Panel or sounds"><button data-snd="0" data-k="snd0" aria-pressed="${!S.sounds}">Panel</button><button data-snd="1" data-k="snd1" aria-pressed="${!!S.sounds}">Sounds</button></span>` : ""}`}`);
    const say = (h) => { if (stripsOf !== h) { unmount(); stripsOf = h; $("rk-strips").innerHTML = `<p class="rk-dnote">${h}</p>`; } };
    if (out) { say(`<b>${esc(d.name)} is open in a window of its own.</b> Everything still reaches it: the keyboard, your MIDI, the rack's audio.`); return; }
    if (!live) { say(`<b>${esc(d.name)} is not loaded.</b> ${S.r.on ? "It could not be started here." : "Switch the rack on and its panel is here."}`); return; }
    if (stripsOf === d.n) { if (strips) strips.sounds(!!S.sounds); return; }
    unmount();
    const n = stripsOf = d.n;
    needPanel().then(async () => {
      const faces = await window.PungWindow.faces();
      if (stripsOf !== n) return; // (another device meanwhile)
      const root = $("rk-strips"), dev = { n: d.n, name: d.name, module: d.module };
      root.replaceChildren();
      strips = window.PungStrips.mount({ root, device: dev, faces, plates: window.PungStrips.platesKept(), places: window.PungStrips.placesKept(), sounds: !!S.sounds, undoKeys: false,
        sounded: (on) => { if (S.sounds !== on) { S.sounds = on; if (S.r) render(); } }, say: (t) => { if (t) toast(t, true); } });
    }).catch((e) => toast("The panel could not be drawn: " + ((e && e.message) || e), true));
  }
  window.addEventListener("pung:places", (e) => { if (strips) strips.places(e.detail.own); });
  window.addEventListener("pung:plates", (e) => { if (strips) strips.faceplates(e.detail.light); });

  // for the program around the page (macos/app/main.m, windows/app/main.cpp): the slot of the device chosen, for a window of its own
  window.PungRack = { chosenDevice: () => { const c = S.r && chainOf(S.sel.chain), d = c && S.sel.dev >= 0 ? c.devices[S.sel.dev] : null; return d && d.n >= 0 ? String(d.n) : ""; } };

  // ---- the keys: every chain's zone on a keyboard of its own, one under the other. An end is dragged to its key.
  function lanes() {
    const cs = S.r.chains || [];
    put($("rk-lanes"), cs.length ? cs.map((c) => `<div class="rk-lane${S.sel.chain === c.id ? " on" : ""}">
      <button class="rk-lname" data-open="${c.id}" data-k="l${c.id}" title="Open this chain"><b>${esc(c.name)}</b><small>${esc(hears(c))}</small></button>
      <div class="rk-lkeys" data-lane="${c.id}">${keyStrip(c)}${["lo", "hi"].map((e) => `<span class="rk-end ${e}" role="slider" tabindex="0" data-end="${e}" data-k="e${e}${c.id}" aria-label="${esc(c.name)}: the ${e === "lo" ? "lowest" : "highest"} key" aria-valuemin="0" aria-valuemax="127" aria-valuenow="${c["key_" + e]}" aria-valuetext="${noteName(c["key_" + e])}" style="left:${endAt(c, e)}%"></span>`).join("")}</div>
      <span class="rk-lsays" data-lsays="${c.id}">${noteName(c.key_lo)} – ${noteName(c.key_hi)}</span></div>`).join("")
      : `<p class="rk-dnote">No chain has keys yet: add one in the Chain view.</p>`);
  }
  const endAt = (c, e) => { const [x, w] = keyX(e === "lo" ? c.key_lo : c.key_hi); return (((e === "lo" ? x : x + w) / 150) * 100).toFixed(2); };
  const keyAt = (f) => { let best = 0, d = 1e9; for (let n = 0; n < 128; n++) { const [x, w] = keyX(n), q = Math.abs((x + w / 2) / 150 - f); if (q < d) { d = q; best = n; } } return best; };
  async function setZone(id, lo, hi) {
    const c = chainOf(id);
    if (!c || (c.key_lo === lo && c.key_hi === hi)) return;
    const v = await post(`/api/rack/chains/${id}`, { key_lo: lo, key_hi: hi });
    if (v.ok === false) toast(v.error, true);
    c.key_lo = lo; c.key_hi = hi;
    render(); readAll();
  }

  // ======================= what the hands do ===============================
  let drag = null, zdrag = null;
  function wireRack() {
    const root = $("rack-view");
    const say = async (v) => { const r = await v; if (r && r.ok === false) toast(r.error || "That did not work.", true); return r; };
    root.addEventListener("click", async (e) => {
      const b = e.target.closest("button, [data-row]"), D = b && b.dataset;
      if (!b || !root.contains(b)) return;
      if (D.rv) { setView(D.rv); return; }
      if ("addchain" in D) { picker(b, null, "instrument"); return; }
      if ("fold" in D) { S.folded = !S.folded; keep("pung.rack.folded", S.folded ? "1" : "0"); render(); return; }
      if (D.pick) { pick(+D.pick); return; }
      if (D.open) { S.view = "chain"; keep("pung.rack.view", "chain"); pick(+D.open); return; }
      if (D.mute || D.solo) {
        const id = +(D.mute || D.solo), what = D.mute ? "mute" : "solo", c = chainOf(id), on = b.getAttribute("aria-pressed") !== "true";
        if (c) c[what] = on;
        render(); await say(post(`/api/rack/chains/${id}`, { [what]: on }));
        return;
      }
      if (D.kb) { S.kbTo = S.kbTo === +D.kb ? 0 : +D.kb; if (!S.kbOn) toggleKb(true); render(); return; }
      if ("rec" in D) { record(); return; }
      if ("zone" in D) { S.zone = !S.zone; render(); return; }
      if (D.seg) { if (!drag) pick(S.sel.chain, +D.seg); return; }
      if (D.plus) { picker(b, S.sel.chain, D.plus); return; }
      if (D.dsave) { await PungSave(+D.dsave); if (S.sounds) { S.sounds = false; render(); } readAll(); return; } // (Pung closes the list itself, and keeps the sound tried)
      if (D.snd) { S.sounds = D.snd === "1"; render(); if (strips) strips.focus(); return; }
      if (D.dby) {
        const c = chainOf(S.sel.chain), d = c && c.devices.find((x) => x.id === +D.dby), yes = b.getAttribute("aria-pressed") !== "true";
        const v = await say(post(`/api/rack/devices/${D.dby}`, { bypass: yes }));
        if (v.ok !== false && d) d.bypass = yes;
        readAll(); return;
      }
      if (D.dpull) { const v = await say(del(`/api/rack/devices/${D.dpull}`)); if (v.ok !== false) { S.r = v; pick(S.sel.chain); } return; }
      if (D.dout) { const n = +D.dout; if (openPanel(n)) { S.out[n] = true; render(); } return; }
      if (D.back) { const w = window.open("", "pung-panel-" + D.back); if (w) w.close(); delete S.out[+D.back]; render(); return; }
      if (D.ddrop) {
        const ch = chainOf(+D.ddrop);
        if (!(await ask(`Remove ${ch ? ch.name : "this chain"} and everything in it?`, "Remove", true))) return;
        const v = await say(del(`/api/rack/chains/${D.ddrop}`));
        if (v.ok !== false) { S.zone = false; S.sel = { chain: -1, dev: -1 }; S.r = v; render(); }
        return;
      }
      if (D.row) { S.view = "chain"; keep("pung.rack.view", "chain"); pick(+D.row); }
    });
    // a chain's own controls
    root.addEventListener("change", async (e) => {
      const el = e.target;
      if (el.dataset.f) { await say(post(`/api/rack/chains/${S.sel.chain}`, { [el.dataset.f]: el.type === "text" ? el.value : +el.value })); readAll(); return; }
      if (el.dataset.fader) {
        const f = el.dataset.fader, val = f === "pan" ? el.value / 50 : +el.value, c = S.sel.chain === 0 ? S.r.master : chainOf(S.sel.chain);
        slid = null; S.fading = false; // (this is the last word)
        if (c) c[f] = val;
        try { await posting; } catch (err) { /* said below */ } // (what is still on its way must not come after the last word)
        await say(post(`/api/rack/chains/${S.sel.chain}`, { [f]: val, drag: S.drag || 0 })); S.drag = 0; render(); return;
      }
      if (el.id === "f-lim") { S.r.master.limiter = el.checked; await say(post("/api/rack/chains/0", { limiter: el.checked })); render(); }
    });
    // a fader under the hand: its words, and what is heard, move with it (the newest value only, thirty times a second at most; it was
    // heard only once it was let go until 2026-12-29)
    let slid = null, sending = false, posting = null;
    const slide = async () => { if (sending) return; sending = true; while (slid) { const [c, f, v] = slid; slid = null; try { posting = post(`/api/rack/chains/${c}`, { [f]: v, drag: S.drag || 0 }); await posting; } catch (err) { /* the change after it says so */ } await new Promise((r) => setTimeout(r, 33)); } sending = false; };
    root.addEventListener("pointerdown", (e) => { if (e.target.dataset.fader) { S.fading = true; S.drag = 1 + Math.floor(Math.random() * 1e9); } });
    for (const up of ["pointerup", "pointercancel"]) addEventListener(up, () => { if (S.fading) setTimeout(() => { if (S.fading) { S.fading = false; render(); } }, 60); });
    root.addEventListener("input", (e) => { const f = e.target.dataset.fader; if (!f) return; const v = f === "pan" ? e.target.value / 50 : +e.target.value; e.target.nextElementSibling.textContent = f === "pan" ? panText(v) : dbText(v); slid = [S.sel.chain, f, v]; slide(); });
    // an effect dragged among those of its kind
    const segs = () => root.querySelectorAll("#rk-path .rk-seg");
    root.addEventListener("dragstart", (e) => { const s = e.target.closest && e.target.closest(".rk-seg[draggable]"); if (!s) return; drag = { id: +s.dataset.dev, kind: s.dataset.kind }; s.classList.add("drag"); e.dataTransfer.effectAllowed = "move"; });
    root.addEventListener("dragend", () => { segs().forEach((x) => x.classList.remove("drag", "over")); setTimeout(() => { drag = null; }, 0); });
    root.addEventListener("dragover", (e) => {
      const s = e.target.closest(".rk-seg");
      if (!drag || !s || drag.kind !== s.dataset.kind || drag.id === +s.dataset.dev) return;
      e.preventDefault();
      segs().forEach((x) => x.classList.toggle("over", x === s));
    });
    root.addEventListener("drop", async (e) => {
      const s = e.target.closest(".rk-seg");
      if (!drag || !s || drag.kind !== s.dataset.kind) return;
      e.preventDefault();
      const id = drag.id;
      await say(post(`/api/rack/devices/${id}`, { to: +s.dataset.at }));
      await readAll();
      const c = chainOf(S.sel.chain), i = c ? c.devices.findIndex((x) => x.id === id) : -1;
      if (i >= 0) pick(S.sel.chain, i);
    });
    // an end of a chain's zone, dragged along its keys or walked with the arrows
    root.addEventListener("pointerdown", (e) => {
      const h = e.target.closest("[data-end]");
      if (!h) return;
      const box = h.closest("[data-lane]"), c = chainOf(+box.dataset.lane);
      if (!c) return;
      e.preventDefault(); h.focus({ preventScroll: true });
      zdrag = { h, box, c, end: h.dataset.end, lo: c.key_lo, hi: c.key_hi };
      try { h.setPointerCapture(e.pointerId); } catch (x) { /* a pointer that cannot be held */ }
    });
    root.addEventListener("pointermove", (e) => {
      if (!zdrag) return;
      const r = zdrag.box.getBoundingClientRect(), n = keyAt(Math.max(0, Math.min(1, (e.clientX - r.left) / r.width)));
      if (zdrag.end === "lo") zdrag.lo = Math.min(n, zdrag.hi); else zdrag.hi = Math.max(n, zdrag.lo);
      const now = { key_lo: zdrag.lo, key_hi: zdrag.hi };
      zdrag.h.style.left = endAt(now, zdrag.end) + "%";
      root.querySelector(`[data-lsays="${zdrag.c.id}"]`).textContent = `${noteName(zdrag.lo)} – ${noteName(zdrag.hi)}`;
    });
    const let1 = () => { if (!zdrag) return; const z = zdrag; zdrag = null; if (z.lo === z.c.key_lo && z.hi === z.c.key_hi) { $("rk-lanes").drawnAs = ""; lanes(); } else setZone(z.c.id, z.lo, z.hi); };
    root.addEventListener("pointerup", let1);
    root.addEventListener("pointercancel", let1);
    root.addEventListener("keydown", (e) => {
      const h = e.target.closest && e.target.closest("[data-end]"), d = { ArrowLeft: -1, ArrowDown: -1, ArrowRight: 1, ArrowUp: 1, PageDown: -12, PageUp: 12 }[e.key];
      if (!h || !d) return;
      e.preventDefault(); e.stopPropagation();
      const c = chainOf(+h.closest("[data-lane]").dataset.lane), lim = (n) => Math.max(0, Math.min(127, n));
      if (c) setZone(c.id, h.dataset.end === "lo" ? Math.min(c.key_hi, lim(c.key_lo + d)) : c.key_lo, h.dataset.end === "hi" ? Math.max(c.key_lo, lim(c.key_hi + d)) : c.key_hi);
    });
  }

  // A device's panels in a window of their own: the page of strips (strips.html), as wide as a rack is and as tall as
  // what it shows now; more than the screen holds scrolls in it.
  function openPanel(n) {
    const many = strips && stripsOf === n ? strips.shown() : 1, W = 1200;
    const H = Math.min(Math.round((window.screen && screen.availHeight || 900) * 0.85), Math.round(70 + many * ((W - 20) / 6 + 9)));
    const w = window.open(`/strips.html?n=${n}`, "pung-panel-" + n, `width=${W},height=${H}`);
    if (!w) { toast("The browser did not open the panel's window.", true); return false; }
    w.focus();
    const gone = setInterval(() => { // (closed by its own button: the panel is back in the rack)
      let shut = true;
      try { shut = w.closed; } catch (e) { shut = false; }
      if (!shut) return;
      clearInterval(gone);
      if (S.out[n]) { delete S.out[n]; if (S.r) render(); }
    }, 700);
    return true;
  }

  // ---- the picker: only what may stand in this zone (chainID null: a new chain of its own)
  function picker(at, chainID, kind) {
    const box = $("rk-pick");
    // "*": the chain's one +, which offers whatever may still stand in it -
    // its instrument while it has none, and effects of both kinds always
    const c = chainID === null ? null : chainOf(chainID);
    const may = (m) => (kind !== "*" ? m.kind === kind
      : m.kind !== "instrument" || !(c && c.devices.some((d) => d.kind === "instrument")));
    const all = (S.mods || []).filter(may);
    box.querySelector("h5").textContent = chainID === null ? "A chain of its own"
      : kind === "*" ? "Put it in " + (c ? c.name : "this chain")
      : ZONES[kind].replace(" · before", "").replace(" · after", "");
    const inp = box.querySelector("input");
    inp.value = "";
    const fill = (q) => {
      const t = q.trim().toLowerCase();
      // by what it is called, or by what it is called in the catalog ("obx" finds OB-Xd)
      const list = all.filter((m) => !t || m.name.toLowerCase().includes(t) || m.module.toLowerCase().includes(t) || madeBy(m).toLowerCase().includes(t));
      box.querySelector("ul").innerHTML = list.length
        ? list.map((m) => `<li data-mod="${esc(m.module)}" data-kind="${m.kind}">${esc(m.name)}<small>${esc(kind === "*" ? KINDNAME[m.kind] : tagOf(m))}</small><span class="by">${esc(madeBy(m))}</span></li>`).join("")
        : `<li class="soft">nothing of that name is installed</li>`;
      box.querySelectorAll("[data-mod]").forEach((li) => (li.onclick = async () => {
        box.classList.remove("on");
        const nm = li.firstChild ? li.firstChild.textContent : li.dataset.mod;
        const v = await doing(`Adding ${nm}`, () => chainID === null
          ? post("/api/rack/chains", { module: li.dataset.mod })
          : post(`/api/rack/chains/${chainID}/devices`, { module: li.dataset.mod, kind: li.dataset.kind }));
        if (v.ok === false) { toast(v.error, true); return; }
        if (chainID === null) { S.sel = { chain: v.id, dev: 0 }; S.view = "chain"; keep("pung.rack.view", "chain"); } // a new chain, on its instrument
        S.r = v.rack;
        if (chainID !== null) { // what was just put in is what is shown
          const ch = chainOf(chainID);
          if (ch) S.sel = { chain: chainID, dev: ch.devices.findIndex((d) => d.module === li.dataset.mod && d.kind === li.dataset.kind) };
        }
        render();
      }));
    };
    inp.oninput = () => fill(inp.value);
    fill("");
    const r = at.getBoundingClientRect();
    box.style.left = Math.max(8, Math.min(innerWidth - 272, r.left)) + "px";
    box.style.top = Math.min(innerHeight - 320, r.bottom + 6) + "px";
    box.classList.add("on");
    inp.focus();
  }

  // ======================= Pung's own keyboard =============================
  // It plays the chain shown in the Chain view, as an iPad's does, and in the others the rack by its zones; or, by a
  // row's K, that chain alone wherever one looks. A note goes off where it went on.
  const kbChain = () => S.kbTo || (S.view === "chain" && S.sel.chain > 0 ? S.sel.chain : 0);
  const kbWent = new Map();
  function kbTargets() {
    const to = $("kb-to");
    if (!to) return;
    const c = (S.r.chains || []).find((x) => x.id === kbChain());
    to.textContent = c ? `Plays ${c.name}` : "Plays the rack by its zones";
    const b = $("kb-toggle");
    if (b) b.setAttribute("aria-pressed", String(S.kbOn));
  }

  function drawKeys() {
    const keys = $("kb-keys");
    if (!keys) return;
    keys.innerHTML = "";
    const whites = [];
    for (let n = S.kbLo; n < S.kbLo + 37; n++) if (!BLACK.includes(n % 12)) whites.push(n);
    whites.forEach((n) => {
      const w = document.createElement("div");
      w.className = "w"; w.dataset.n = n;
      if (n % 12 === 0) w.innerHTML = `<span>${noteName(n)}</span>`;
      keys.appendChild(w);
    });
    const ww = 100 / whites.length;
    whites.forEach((n, k) => {
      if (!BLACK.includes((n + 1) % 12) || n + 1 >= S.kbLo + 37) return;
      const b = document.createElement("div");
      b.className = "b"; b.dataset.n = n + 1;
      b.style.left = `calc(${(k + 1) * ww}% - ${ww * 0.31}%)`;
      b.style.width = `${ww * 0.62}%`;
      keys.appendChild(b);
    });
    $("kb-range").textContent = `${noteName(S.kbLo)} – ${noteName(S.kbLo + 36)}`;
    S.kbDown.forEach((n) => { const el = keyEl(n); if (el) el.classList.add("down"); });
  }
  const keyEl = (n) => document.querySelector(`#kb-keys [data-n="${n}"]`);

  function play(n, on) {
    if (on && S.kbDown.has(n)) return;
    if (!on && !S.kbDown.has(n)) return;
    const el = keyEl(n);
    if (el) el.classList.toggle("down", on);
    const to = on ? kbChain() : kbWent.get(n) || 0;
    if (on) { S.kbDown.add(n); kbWent.set(n, to); } else { S.kbDown.delete(n); kbWent.delete(n); }
    S.fast = Date.now() + 2500;
    post("/api/rack/note", { note: n, velocity: on ? S.kbVel : 0, chain: to });
  }
  const allOff = () => { [...S.kbDown].forEach((n) => play(n, false)); };

  function toggleKb(on) {
    S.kbOn = on === undefined ? !S.kbOn : on;
    document.body.classList.toggle("kb-on", S.kbOn);
    $("kb-toggle").setAttribute("aria-pressed", String(S.kbOn));
    if (S.kbOn) drawKeys(); else allOff();
  }

  function wireKeyboard() {
    drawKeys();
    $("kb-toggle").onclick = () => toggleKb();
    $("kb-down").onclick = () => { allOff(); S.kbLo = Math.max(0, S.kbLo - 12); drawKeys(); };
    $("kb-up").onclick = () => { allOff(); S.kbLo = Math.min(84, S.kbLo + 12); drawKeys(); };
    $("kb-vel").oninput = (e) => { S.kbVel = +e.target.value; $("kb-velv").textContent = e.target.value; };
    $("kb-hold").onchange = (e) => { S.kbHold = e.target.checked; if (!S.kbHold) allOff(); };
    const keys = $("kb-keys");
    let held = false;
    keys.addEventListener("pointerdown", (e) => {
      const el = e.target.closest("[data-n]");
      if (!el) return;
      e.preventDefault();
      held = true;
      try { keys.setPointerCapture(e.pointerId); } catch (x) { /* a touch that cannot be captured */ }
      const n = +el.dataset.n;
      if (S.kbHold && S.kbDown.has(n)) play(n, false); else play(n, true);
    });
    keys.addEventListener("pointermove", (e) => {
      if (!held || S.kbHold) return;
      const el = document.elementFromPoint(e.clientX, e.clientY);
      const k = el && el.closest ? el.closest("[data-n]") : null;
      const n = k ? +k.dataset.n : -1;
      [...S.kbDown].forEach((x) => { if (x !== n) play(x, false); });
      if (n >= 0) play(n, true);
    });
    const letGo = () => { held = false; if (!S.kbHold) allOff(); };
    keys.addEventListener("pointerup", letGo);
    keys.addEventListener("pointercancel", letGo);
    keys.addEventListener("pointerleave", (e) => { if (held && !S.kbHold && e.pointerType === "mouse") { /* kept: the capture follows */ } });
    // one step back in the rack itself, or forward (the arrows); the last thing done, whatever it was (the key: rackundo.go)
    const step = async (redo, last) => {
      const v = await post("/api/rack/undo", { redo, last });
      if (!v || v.ok === false) { toast((v && v.error) || "That did not work.", true); return; }
      S.r = v.rack; S.gen = v.rack.gen === undefined ? S.gen : v.rack.gen; render();
      toast(v.took ? (redo ? "Done again: " : "Taken back: ") + v.took : redo ? "Nothing to do again." : "Nothing to take back.");
    };
    $("rk-undo").onclick = () => step(false, false);
    $("rk-redo").onclick = () => step(true, false);
    addEventListener("keydown", (e) => {
      if (document.body.dataset.view !== "rack" || !(e.metaKey || e.ctrlKey) || e.altKey) return;
      const k = e.key.toLowerCase(), t = e.target || {};
      if (k !== "z" && !(k === "y" && e.ctrlKey) || (/^(INPUT|TEXTAREA)$/.test(t.tagName || "") && !/^(range|checkbox)$/.test(t.type || ""))) return;
      e.preventDefault(); step(k === "y" || e.shiftKey, true);
    });
    $("rk-panic").onclick = async () => { S.kbDown.clear(); drawKeys(); await post("/api/rack/panic"); toast("Every note off."); };
    $("rk-on").onchange = async (e) => {
      const on = e.target.checked;
      const v = await doing(on ? "Starting the rack" : "Stopping the rack", () => post("/api/rack/on", { on }));
      if (v.ok === false) { toast(v.error || "The rack did not start.", true); e.target.checked = !on; readAll(); return; }
      S.r = v; render();
      toast(v.on ? "The rack is playing." : "The rack is off.");
    };
    // the computer's keys, as every DAW maps them
    const L = { a: 0, w: 1, s: 2, e: 3, d: 4, f: 5, t: 6, g: 7, y: 8, h: 9, u: 10, j: 11, k: 12, o: 13, l: 14, p: 15, ";": 16, "'": 17 };
    addEventListener("keydown", (e) => {
      if (document.body.dataset.view !== "rack" || e.metaKey || e.ctrlKey || e.altKey) return;
      if (/^(INPUT|SELECT|TEXTAREA)$/.test(e.target.tagName)) return;
      // the panel's own keys are the panel's: while a strip has the focus the arrows go through it, not through the rack
      // around it, Escape gives them back. A letter is the panel's only while something is written into (the sounds'
      // search, a name: window.js), so a sound chosen is played with the next key
      const inPanel = e.target.closest && e.target.closest(".pstrips");
      if (inPanel && (e.target.closest(".ppop") || e.target.dataset.typing)) return;
      if (inPanel && e.key === "Escape" && !e.target.closest(".psounds")) { const d = document.querySelector("#rk-path .rk-seg.on"); if (d) d.focus(); return; }
      if (!inPanel && walk(e)) return;
      if (e.key === "k" || e.key === "K") { toggleKb(); return; }
      if (!S.kbOn || e.repeat) return;
      if (e.key === "z" || e.key === "Z") { allOff(); S.kbLo = Math.max(0, S.kbLo - 12); drawKeys(); return; }
      if (e.key === "x" || e.key === "X") { allOff(); S.kbLo = Math.min(84, S.kbLo + 12); drawKeys(); return; }
      const o = L[e.key.toLowerCase()];
      if (o === undefined) return;
      play(S.kbLo + 12 + o, true);
      e.preventDefault();
    });
    addEventListener("keyup", (e) => {
      if (!S.kbOn) return;
      const o = L[e.key.toLowerCase()];
      if (o !== undefined) play(S.kbLo + 12 + o, false);
    });
    addEventListener("blur", allOff);
    wireRack();
    $("rk-facts").addEventListener("click", (e) => { const b = e.target.closest("[data-set]"); if (b) openSettings(b.dataset.set); });
    $("rk-lib").onclick = () => openSettings("rack");
    document.addEventListener("click", (e) => {
      if (!e.target.closest("#rk-pick") && !e.target.closest("[data-plus]") && !e.target.closest("[data-addchain]")) $("rk-pick").classList.remove("on");
    });
  }

  // walk: the rack, by the keys. Up and down along the chains (the master is
  // the last of them), left and right along the chain's path, Enter into the
  // panel itself, Escape back out of it (above), and out of what is open.
  function walk(e) {
    const r = S.r;
    if (!r || !r.possible || !(r.chains || []).length) return false;
    const ids = (r.chains || []).map((c) => c.id).concat([0]); // the master is the last row
    const at = ids.indexOf(S.sel.chain);
    switch (e.key) {
      case "ArrowUp":
      case "ArrowDown": {
        const k = at < 0 ? 0 : Math.max(0, Math.min(ids.length - 1, at + (e.key === "ArrowDown" ? 1 : -1)));
        pick(ids[k]);
        break;
      }
      case "ArrowLeft":
      case "ArrowRight": {
        const c = chainOf(S.sel.chain);
        if (!c) return false;
        if (S.view !== "chain" || !c.devices.length) return false;
        pick(c.id, Math.max(0, Math.min(c.devices.length - 1, S.sel.dev + (e.key === "ArrowRight" ? 1 : -1))));
        break;
      }
      case "Enter": {
        if (e.target.closest && e.target.closest("button, a, [role=slider]") && !e.target.closest(".rk-seg.on")) return false; // (a button is pressed)
        if (S.view !== "chain") { S.view = "chain"; keep("pung.rack.view", "chain"); render(); break; }
        if (!strips) return false;
        strips.focus();      // from here the keys are the instrument's own
        break;
      }
      case "Escape":
        if (S.settings) { openSettings(S.settings); break; }
        if (!S.zone) return false;
        S.zone = false; render();
        break;
      default:
        return false;
    }
    e.preventDefault();
    return true;
  }

  // ======================= what moves ======================================
  // The chains' meters, the keys they hold, the MIDI lamp and the load. Read
  // often while something sounds, twice a second when nothing does.
  async function tick() {
    if (document.body.dataset.view !== "rack" || document.hidden || !S.r || !S.r.possible) return;
    const m = await api("/api/rack/moving");
    if (!m.ok || !m.chains && !m.on) { paint0(); return; }
    if (m.gen !== undefined && m.gen !== S.gen) { S.gen = m.gen; readAll(); }
    let loud = false;
    (m.chains || []).forEach((c) => {
      const pos = meterPos(c.meter);
      S.peaks[c.id] = Math.max(pos, (S.peaks[c.id] || 0) - 0.02);
      // a chain is drawn in its row and, while it is the one shown, in the band
      document.querySelectorAll(`[data-meter="${c.id}"]`).forEach((bar) => (bar.style.width = (pos * 100).toFixed(1) + "%"));
      document.querySelectorAll(`[data-peak="${c.id}"]`).forEach((pk) => (pk.style.left = (S.peaks[c.id] * 100).toFixed(1) + "%"));
      if (c.meter > 0.001) loud = true;
      if (c.notes) S.lit[c.id] = Date.now();
      const lit = Date.now() - (S.lit[c.id] || 0) < 180;
      document.querySelectorAll(`[data-dot="${c.id}"]`).forEach((dot) => dot.classList.toggle("lit", lit));
      const held = c.held || [];
      if (held.length) loud = true;
      document.querySelectorAll(`[data-held="${c.id}"]`).forEach((g) => {
        g.innerHTML = held.map((n) => { const [x, w] = keyX(n); return `<rect class="hit" x="${x.toFixed(2)}" y="0" width="${w.toFixed(2)}" height="24"/>`; }).join("");
      });
    });
    const mpos = meterPos(m.master || 0);
    S.peaks.m = Math.max(mpos, (S.peaks.m || 0) - 0.015);
    document.querySelectorAll('[data-meter="m"]').forEach((el) => (el.style.width = (mpos * 100).toFixed(1) + "%"));
    document.querySelectorAll('[data-peak="m"]').forEach((el) => (el.style.left = (S.peaks.m * 100).toFixed(1) + "%"));
    // the keys a real MIDI keyboard plays, shown on Pung's own
    if (S.kbOn) {
      const all = new Set();
      (m.chains || []).forEach((c) => (c.held || []).forEach((n) => all.add(n)));
      document.querySelectorAll("#kb-keys [data-n]").forEach((el) => el.classList.toggle("in", all.has(+el.dataset.n) && !S.kbDown.has(+el.dataset.n)));
    }
    const L = m.load || {};
    const ld = $("rk-load");
    if (ld) { ld.textContent = Math.round((L.share || 0) * 100) + " %" + (L.late ? ` · ${L.late} late` : ""); ld.classList.toggle("late", !!L.late); }
    const act = $("rk-act");
    if (act) {
      const n = m.midi - S.midiSeen;
      S.midiSeen = m.midi;
      act.querySelectorAll("i").forEach((el, k) => el.classList.toggle("on", n > k * 2));
      if (n) loud = true;
    }
    if ((m.rec || {}).on !== (S.r.rec || {}).on || ((m.rec || {}).on && Math.abs((m.rec.seconds || 0) - ((S.r.rec || {}).seconds || 0)) > 0.4)) {
      S.r.rec = m.rec; takes();
    }
    if (loud) S.fast = Date.now() + 1200;
  }
  function paint0() {
    document.querySelectorAll("[data-meter],[data-peak]").forEach((el) => { el.style.width = "0"; el.style.left = "0"; });
  }

  function loop() {
    const quick = Date.now() < S.fast;
    tick().catch(() => {});
    setTimeout(loop, quick ? 80 : 500);
  }

  // ======================= start ===========================================
  function boot() {
    if (!$("rack-view")) return;
    wireKeyboard();
    readAll();
    window.addEventListener("pung:view", (e) => {
      if (e.detail.view === "rack") { readAll(); S.fast = Date.now() + 600; return; }
      unmount();      // another section: the panel draws nothing and asks for nothing
    });
    setInterval(() => { if (document.body.dataset.view === "rack" && !document.hidden) readAll(); }, 5000);
    loop();
  }
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", boot); else boot();
})();
