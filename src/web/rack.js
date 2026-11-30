// rack.js: the Rack — Pung playing without a DAW (docs/PUNG-RACK.md).
//
// The page is the rack's one interface: chains down the page, each one a MIDI
// channel and a key zone, holding the devices Live's words call a chain (MIDI
// effects, one instrument, audio effects). Everything here is the deployment's
// own: /api/rack says what it is, /api/rack/moving what moves.
//
// Two rules it keeps:
//   * nothing moves unless something sounds (UX-GUIDELINES.md): the meters and
//     the keys are read often while a note is held and twice a second at rest.
//   * a device of the rack's is a Pung device: its panel is the window Pung
//     already draws (window.html), its sounds are in that window (0.7.1). This
//     page never draws a second one.
(function () {
  const $ = (id) => document.getElementById(id);
  const api = async (path, opts) => {
    const r = await fetch(path, opts);
    const j = await r.json().catch(() => ({ ok: false, error: r.statusText }));
    if (!r.ok && j.ok !== false) j.ok = false;
    return j;
  };
  const post = (path, body) => api(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body || {}) });
  const del = (path) => api(path, { method: "DELETE" });
  const toast = (t, bad) => (window.PungToast ? PungToast(t, bad) : null);
  const ask = (t, yes, danger) => (window.PungConfirm ? PungConfirm(t, yes, danger) : Promise.resolve(true));

  const BLACK = [1, 3, 6, 8, 10];
  const NOTE = ["C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"];
  const noteName = (n) => NOTE[((n % 12) + 12) % 12] + (Math.floor(n / 12) - 2);
  const ZONES = { midi_fx: "MIDI effects · before", instrument: "Instrument", audio_fx: "Audio effects · after" };
  const ONE = { midi_fx: "MIDI effect", instrument: "instrument", audio_fx: "audio effect" };
  const CLS = { midi_fx: "midi", instrument: "inst", audio_fx: "afx" };
  const esc = (s) => String(s == null ? "" : s).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

  // a meter reads in decibels, as every mixer's does: −60 dB is the left edge
  const meterPos = (v) => (v <= 0.0005 ? 0 : Math.max(0, Math.min(1, (20 * Math.log10(v) + 60) / 66)));
  const dbText = (d) => (d > 0 ? "+" : "") + Number(d).toFixed(1) + " dB";
  const panText = (p) => (Math.abs(p) < 0.005 ? "centre" : (p < 0 ? "L" : "R") + Math.round(Math.abs(p) * 50));

  const S = {
    r: null,          // the whole rack, as /api/rack says it
    gen: -1,
    open: -1,         // the chain whose devices and settings are shown (0: the master)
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
    const v = await api("/api/rack");
    S.tried = true;
    if (!v.ok) return;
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
    const r = S.r;
    if (!r || !r.possible) return;
    $("rk-on").checked = !!r.on;
    $("rk-state").textContent = r.on ? "playing" : "off";
    $("rk-state").className = "kicker " + (r.on ? "ok" : "");
    const n = (r.chains || []).length;
    const badge = $("view-rack-count");
    if (badge) { badge.textContent = n || ""; badge.hidden = !n; }

    facts();
    chains();
    master();
    kbTargets();
    $("rk-err").hidden = !r.error;
    $("rk-err").textContent = r.error || "";
  }

  // ---- the four facts, each one a press to its settings
  function facts() {
    const r = S.r, a = r.audio || {}, srcs = r.midi || [];
    const on = srcs.filter((s) => s.on);
    const L = r.load || {};
    const n = (r.chains || []).length;
    const el = $("rk-facts");
    el.innerHTML = `
      <button class="rk-fact${S.settings === "rack" ? " on" : ""}" data-set="rack">
        <span class="kicker">Rack</span>
        <b><span class="nm">${r.name ? esc(r.name) : "not saved"}</span></b>
        <small>${n} chain${n === 1 ? "" : "s"} · ${r.name ? "press to save or open" : "press to save it"}</small>
      </button>
      <button class="rk-fact${S.settings === "output" ? " on" : ""}" data-set="output">
        <span class="kicker">Output</span>
        <b><i class="led ${r.on ? "on" : ""}" aria-hidden="true"></i><span class="nm">${esc(a.name || "not chosen")}</span></b>
        <small>${a.rate ? `${(a.rate / 1000).toFixed(1)} kHz · ${a.frames} frames · ${a.latency_ms ? a.latency_ms.toFixed(1) + " ms out" : "—"}` : "press to choose"}</small>
      </button>
      <button class="rk-fact${S.settings === "midi" ? " on" : ""}" data-set="midi">
        <span class="kicker">MIDI in</span>
        <b><span class="mini" id="rk-act" aria-hidden="true"><i></i><i></i><i></i><i></i><i></i></span><span class="nm">${on.length ? esc(on.map((s) => s.name).join(", ")) : srcs.length ? "none listening" : "no source"}</span></b>
        <small>${on.length} of ${srcs.length} source${srcs.length === 1 ? "" : "s"} · every channel</small>
      </button>
      <button class="rk-fact${S.settings === "tempo" ? " on" : ""}" data-set="tempo">
        <span class="kicker">Tempo</span>
        <b>${(r.tempo || 120).toFixed(1)} BPM</b>
        <small>the rack's own clock</small>
      </button>
      <button class="rk-fact${S.settings === "load" ? " on" : ""}" data-set="load">
        <span class="kicker">Load</span>
        <b id="rk-load">${Math.round((L.share || 0) * 100)} % of a block</b>
        <small id="rk-load2">${L.chains || 0} chain${L.chains === 1 ? "" : "s"} · ${L.voices || 0} voice${L.voices === 1 ? "" : "s"} · ${L.late ? L.late + " late" : "no late block"}</small>
      </button>`;
    el.querySelectorAll("[data-set]").forEach((b) => (b.onclick = () => {
      S.settings = S.settings === b.dataset.set ? "" : b.dataset.set;
      facts(); settings();
    }));
    settings();
  }

  // the strip under the facts: what that fact lets you change
  function settings() {
    const box = $("rk-settings"), r = S.r;
    if (!S.settings) { box.hidden = true; box.innerHTML = ""; return; }
    box.hidden = false;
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
        const v = await post("/api/rack/audio", { id, frames });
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
    const v = await post("/api/rack/saved", { name });
    if (v.ok === false) { toast(v.error || "It could not be saved.", true); return; }
    S.saved = v.saved || [];
    if (v.rack) { S.r = v.rack; render(); } else readAll();
    toast("Saved as " + v.name);
  }

  async function openRack(file) {
    const held = (S.r.chains || []).length;
    if (held && !(await ask(`Open “${file}”? The ${held} chain${held === 1 ? "" : "s"} in the rack now go.`, "Open"))) return;
    const v = await post(`/api/rack/saved/${encodeURIComponent(file)}/open`, {});
    if (v.ok === false) { toast(v.error || "It could not be opened.", true); return; }
    S.r = v.rack; S.open = -1; render();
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
    const v = await post("/api/rack/clear", {});
    if (v.ok === false) { toast(v.error || "It did not empty.", true); return; }
    S.r = v.rack; S.open = -1; render(); toast("An empty rack");
  }

  function ago(d) {
    const s = (Date.now() - d.getTime()) / 1000;
    if (isNaN(s)) return "";
    if (s < 90) return "just now";
    if (s < 3600) return `${Math.round(s / 60)} min ago`;
    if (s < 86400 * 2) return `${Math.round(s / 3600)} h ago`;
    return `${Math.round(s / 86400)} days ago`;
  }

  // ---- the chains
  function chains() {
    const r = S.r, list = $("rk-list");
    if (!(r.chains || []).length) {
      list.innerHTML = `<div class="rk-none"><p class="kicker">Nothing in the rack yet</p>
        <h3>Add a chain, choose an instrument, play</h3>
        <p>A chain is one instrument with its effects, on a MIDI channel of its own. Add as many as the machine carries.</p></div>`;
      return;
    }
    list.innerHTML = r.chains.map((c, i) => row(c, i)).join("");
    wireChains();
  }

  function glyph(c) {
    return c.devices.map((d) => `<i class="${CLS[d.kind][0]}" title="${esc(d.name)}"></i>`).join("");
  }

  function row(c, at) {
    const inst = c.devices.find((d) => d.kind === "instrument");
    // under its name: the sound it is playing, or else what it is made of
    const sound = inst && inst.sound ? inst.sound
      : c.devices.length ? c.devices.map((d) => d.name).join(" → ")
      : "nothing in it yet";
    const src = (S.r.midi || []).find((s) => s.n === c.source);
    return `<div class="rk-row${S.open === c.id ? " on" : ""}${c.mute ? " muted" : ""}" data-id="${c.id}">
      <div class="rk-main">
        <span class="rk-n">${at + 1}<span class="dot" data-dot="${c.id}"></span></span>
        <div class="rk-name"><b>${esc(c.name)}<span class="rk-glyph">${glyph(c)}</span></b><span>${esc(sound)}</span></div>
        <div class="rk-midi"><b>${c.channel < 0 ? "ANY CH" : "CH " + (c.channel + 1)}</b> ${esc(src ? src.name : "any source")}</div>
        ${keyStrip(c)}
        <div class="rk-meter" title="Its level"><i data-meter="${c.id}" style="width:0"></i><u data-peak="${c.id}" style="left:0"></u></div>
        <div class="rk-db">${dbText(c.gain_db)}</div>
        <div class="rk-btns">
          <button class="rk-sq" data-mute="${c.id}" aria-pressed="${!!c.mute}" title="Mute">M</button>
          <button class="rk-sq solo" data-solo="${c.id}" aria-pressed="${!!c.solo}" title="Solo">S</button>
        </div>
      </div>
      <div class="rk-open">${S.open === c.id ? body(c) : ""}</div>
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

  // ---- a chain, open: its devices, what plays it, its level
  function body(c) {
    const kinds = ["midi_fx", "instrument", "audio_fx"];
    const srcs = S.r.midi || [];
    return `<div class="rk-pane"><div class="rk-cols"><div>
      <h4>Devices in this chain</h4>
      <div class="rk-flow">${kinds.map((k) => zone(c, k)).join("")}</div>
      <h4>Plays from</h4>
      <div class="rk-fields">
        <div class="rk-f"><label for="f-src-${c.id}">Source</label><select id="f-src-${c.id}" data-f="source">
          <option value="-1"${c.source < 0 ? " selected" : ""}>Any source</option>
          ${srcs.map((s) => `<option value="${s.n}"${s.n === c.source ? " selected" : ""}>${esc(s.name)}</option>`).join("")}</select></div>
        <div class="rk-f"><label for="f-ch-${c.id}">Channel</label><select id="f-ch-${c.id}" data-f="channel">
          <option value="-1"${c.channel < 0 ? " selected" : ""}>Any</option>
          ${Array.from({ length: 16 }, (_, i) => `<option value="${i}"${i === c.channel ? " selected" : ""}>${i + 1}</option>`).join("")}</select></div>
        <div class="rk-f"><label for="f-tr-${c.id}">Transpose</label><select id="f-tr-${c.id}" data-f="transpose">
          ${Array.from({ length: 49 }, (_, i) => i - 24).map((t) => `<option value="${t}"${t === c.transpose ? " selected" : ""}>${t > 0 ? "+" : ""}${t} st</option>`).join("")}</select></div>
        <div class="rk-f"><label for="f-lo-${c.id}">Key zone</label><div class="rk-two">
          <select id="f-lo-${c.id}" data-f="key_lo">${notes(c.key_lo)}</select>
          <select data-f="key_hi">${notes(c.key_hi)}</select></div></div>
        <div class="rk-f"><label for="f-vlo-${c.id}">Velocity zone</label><div class="rk-two">
          <input id="f-vlo-${c.id}" type="number" min="1" max="127" value="${c.vel_lo}" data-f="vel_lo">
          <input type="number" min="1" max="127" value="${c.vel_hi}" data-f="vel_hi"></div></div>
        <div class="rk-f"><label for="f-nm-${c.id}">Name</label><input id="f-nm-${c.id}" type="text" value="${esc(c.name)}" data-f="name" spellcheck="false"></div>
      </div>
      </div><div>
      <h4>This chain</h4>
      <div class="rk-fields one">
        <div class="rk-f"><label for="f-g-${c.id}">Volume</label><div class="rk-fader">
          <input id="f-g-${c.id}" type="range" min="-60" max="12" step="0.5" value="${c.gain_db}" data-fader="gain_db"><b>${dbText(c.gain_db)}</b></div></div>
        <div class="rk-f"><label for="f-p-${c.id}">Pan</label><div class="rk-fader">
          <input id="f-p-${c.id}" type="range" min="-50" max="50" step="1" value="${Math.round(c.pan * 50)}" data-fader="pan"><b>${panText(c.pan)}</b></div></div>
      </div>
      <div class="rk-acts">
        ${c.devices.filter((d) => d.kind === "instrument" && d.n >= 0).map((d) =>
          `<button class="btn primary" data-panel="${d.n}">Open its panel</button>
           <button class="btn" data-sounds="${d.n}">Its sounds…</button>`).join("")}
        <button class="btn" data-kb="${c.id}" aria-pressed="${S.kbTo === c.id}">Pung's keyboard plays it</button>
        <span class="grow"></span>
        <button class="btn danger" data-drop="${c.id}">Remove the chain</button>
      </div>
      <p class="kicker soft">Its panel is the window Pung already draws: the Push's screen, played with the pointer. Its sounds are in that window.</p>
    </div></div></div>`;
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

  function zone(c, kind) {
    const mine = c.devices.filter((d) => d.kind === kind);
    const max = kind === "instrument" ? 1 : 8;
    const chips = mine.map((d) => chip(d, c)).join("");
    const add = mine.length >= max
      ? (kind === "instrument" ? "" : `<span class="pc full" title="A chain holds eight">eight, the most</span>`)
      : `<button class="pc add" data-add="${c.id}" data-kind="${kind}">+ ${ONE[kind]}</button>`;
    return `<div class="rk-zone ${CLS[kind]}"><span>${ZONES[kind]}</span>
      <div class="row">${chips}${add}</div></div>`;
  }

  function chip(d, c) {
    const i = c.devices.indexOf(d);
    return `<span class="pc ${CLS[d.kind]}" draggable="${d.kind !== "instrument"}" data-dev="${d.id}" data-kind="${d.kind}" data-at="${i}" data-bypassed="${d.bypass ? 1 : 0}" title="${esc(d.name)}${d.n < 0 ? " (not loaded)" : ""}">
      ${d.kind === "instrument" ? "" : '<span class="gr" aria-hidden="true">⠿</span>'}
      <button class="nm" data-panel="${d.n}">${esc(d.name)}</button>
      <button class="by" data-by="${d.id}" title="Switch it off, keep it in the chain">◉</button>
      <button class="x" data-pull="${d.id}" title="Take it out">✕</button></span>`;
  }

  // ---- the master
  function master() {
    const m = S.r.master || { devices: [] };
    const names = m.devices.length ? m.devices.map((d) => d.name).join(" → ") + (S.r.master.limiter ? " → limiter" : "")
      : S.r.master.limiter ? "a limiter, nothing else" : "nothing";
    const rec = (S.r.rec || {});
    $("rk-master").innerHTML = `
      <span class="rk-n">M</span>
      <div class="rk-name"><b>Master<span class="rk-glyph">${m.devices.map(() => '<i class="a"></i>').join("")}</span></b><span>${esc(names)}</span></div>
      <div class="rk-meter" title="The master's level"><i data-meter="m" style="width:0"></i><u data-peak="m" style="left:0"></u></div>
      <div class="rk-db">${dbText(S.r.master.gain_db)}</div>
      <div class="rk-btns">
        <button class="rk-sq rec${rec.on ? " on" : ""}" id="rk-rec" title="${rec.on ? "Stop recording" : "Record what the rack plays"}">●</button>
        <button class="rk-sq more${S.open === 0 ? " open" : ""}" id="rk-mopen" title="The master chain">···</button>
      </div>
      <div class="rk-open">${S.open === 0 ? masterBody() : ""}</div>`;
    $("rk-rec").onclick = async () => {
      const v = await post("/api/rack/record", { on: !(S.r.rec || {}).on });
      if (v.ok === false) { toast(v.error, true); return; }
      S.r.rec = v.rec; S.r.takes = v.takes; master(); readAll();
      if (!v.rec.on && v.rec.name) toast("Recorded " + v.rec.seconds.toFixed(1) + " s: " + v.rec.name);
    };
    $("rk-mopen").onclick = () => { S.open = S.open === 0 ? -1 : 0; render(); };
    if (S.open === 0) wireMaster();
    takes();
  }

  function masterBody() {
    const m = S.r.master;
    return `<div class="rk-pane">
      <h4>Over the whole mix</h4>
      <div class="rk-flow">${zone({ id: 0, devices: m.devices }, "audio_fx")}</div>
      <div class="rk-fields one">
        <div class="rk-f"><label for="f-mg">Volume</label><div class="rk-fader">
          <input id="f-mg" type="range" min="-60" max="12" step="0.5" value="${m.gain_db}" data-mfader="gain_db"><b>${dbText(m.gain_db)}</b></div></div>
      </div>
      <label class="switch"><input type="checkbox" role="switch" id="f-lim"${m.limiter ? " checked" : ""}>
        <span class="track" aria-hidden="true"></span><span class="lb">Limiter: nothing leaves the rack above 0 dB</span></label>
    </div>`;
  }

  function wireMaster() {
    const box = $("rk-master");
    const f = box.querySelector("[data-mfader]");
    if (f) {
      f.oninput = () => (f.nextElementSibling.textContent = dbText(+f.value));
      f.onchange = () => post("/api/rack/chains/0", { gain_db: +f.value }).then(() => { S.r.master.gain_db = +f.value; });
    }
    const lim = $("f-lim");
    if (lim) lim.onchange = () => post("/api/rack/chains/0", { limiter: lim.checked }).then(() => { S.r.master.limiter = lim.checked; master(); });
    wireChips(box, 0);
  }

  // what has been recorded
  function takes() {
    const box = $("rk-takes"), list = (S.r.takes || []);
    const rec = S.r.rec || {};
    if (!list.length && !rec.on) { box.hidden = true; box.innerHTML = ""; return; }
    box.hidden = false;
    box.innerHTML = `${rec.on ? `<p class="kicker rec-now"><i class="led bad"></i> Recording · ${rec.seconds.toFixed(1)} s · peak ${(20 * Math.log10(Math.max(1e-6, rec.peak))).toFixed(1)} dB</p>` : ""}
      ${list.length ? `<h4>Recorded</h4><ul class="rk-takes">${list.slice(0, 8).map((t) => `
        <li><a href="/api/rack/takes/${encodeURIComponent(t.name)}" download>${esc(t.name)}</a>
        <span>${t.seconds.toFixed(1)} s · ${(t.bytes / 1048576).toFixed(1)} MB</span>
        <button class="rk-sq" data-take="${esc(t.name)}" title="Delete it">✕</button></li>`).join("")}</ul>` : ""}`;
    box.querySelectorAll("[data-take]").forEach((b) => (b.onclick = async () => {
      if (!(await ask("Delete " + b.dataset.take + "?", "Delete", true))) return;
      const v = await del("/api/rack/takes/" + encodeURIComponent(b.dataset.take));
      S.r.takes = v.takes || []; takes();
    }));
  }

  // ======================= what the hands do ===============================
  function wireChains() {
    const list = $("rk-list");
    list.querySelectorAll(".rk-main").forEach((el) => (el.onclick = (e) => {
      if (e.target.closest("button, select, input, a")) return;
      const id = +el.closest(".rk-row").dataset.id;
      S.open = S.open === id ? -1 : id;
      render();
    }));
    list.querySelectorAll("[data-mute]").forEach((b) => (b.onclick = async (e) => {
      e.stopPropagation();
      const on = b.getAttribute("aria-pressed") !== "true";
      await post(`/api/rack/chains/${b.dataset.mute}`, { mute: on });
      b.setAttribute("aria-pressed", String(on));
      b.closest(".rk-row").classList.toggle("muted", on);
      const c = S.r.chains.find((x) => x.id === +b.dataset.mute); if (c) c.mute = on;
    }));
    list.querySelectorAll("[data-solo]").forEach((b) => (b.onclick = async (e) => {
      e.stopPropagation();
      const on = b.getAttribute("aria-pressed") !== "true";
      await post(`/api/rack/chains/${b.dataset.solo}`, { solo: on });
      b.setAttribute("aria-pressed", String(on));
      const c = S.r.chains.find((x) => x.id === +b.dataset.solo); if (c) c.solo = on;
    }));
    const open = list.querySelector(".rk-row.on");
    if (!open) return;
    const id = +open.dataset.id;
    // the fields: each one says what it changed, and nothing else is redrawn
    open.querySelectorAll("[data-f]").forEach((el) => (el.onchange = async () => {
      const key = el.dataset.f;
      const val = el.type === "text" ? el.value : +el.value;
      const v = await post(`/api/rack/chains/${id}`, { [key]: val });
      if (v.ok === false) { toast(v.error, true); return; }
      readAll();
    }));
    open.querySelectorAll("[data-fader]").forEach((el) => {
      const say = () => (el.nextElementSibling.textContent = el.dataset.fader === "pan" ? panText(el.value / 50) : dbText(+el.value));
      el.oninput = say;
      el.onchange = async () => {
        const val = el.dataset.fader === "pan" ? el.value / 50 : +el.value;
        await post(`/api/rack/chains/${id}`, { [el.dataset.fader]: val });
        const c = S.r.chains.find((x) => x.id === id);
        if (c) { c[el.dataset.fader] = val; open.querySelector(".rk-db").textContent = dbText(c.gain_db); }
      };
    });
    open.querySelectorAll("[data-drop]").forEach((b) => (b.onclick = async () => {
      const c = S.r.chains.find((x) => x.id === +b.dataset.drop);
      if (!(await ask(`Remove ${c ? c.name : "this chain"} and everything in it?`, "Remove", true))) return;
      const v = await del(`/api/rack/chains/${b.dataset.drop}`);
      S.open = -1; S.r = v; render();
    }));
    open.querySelectorAll("[data-kb]").forEach((b) => (b.onclick = () => {
      S.kbTo = S.kbTo === +b.dataset.kb ? 0 : +b.dataset.kb;
      if (!S.kbOn) toggleKb(true);
      render();
    }));
    wireChips(open, id);
  }

  // the chips: the panel, bypass, out, the picker, and dragging one along its zone
  function wireChips(scope, chainID) {
    scope.querySelectorAll("[data-panel]").forEach((b) => (b.onclick = (e) => {
      e.stopPropagation();
      if (+b.dataset.panel < 0) { toast("That module is not loaded: switch the rack on.", true); return; }
      openPanel(+b.dataset.panel, false);
    }));
    scope.querySelectorAll("[data-sounds]").forEach((b) => (b.onclick = (e) => {
      e.stopPropagation(); openPanel(+b.dataset.sounds, true);
    }));
    scope.querySelectorAll("[data-by]").forEach((b) => (b.onclick = async (e) => {
      e.stopPropagation();
      const pc = b.closest(".pc"), on = pc.dataset.bypassed !== "1";
      await post(`/api/rack/devices/${b.dataset.by}`, { bypass: on });
      pc.dataset.bypassed = on ? "1" : "0";
    }));
    scope.querySelectorAll("[data-pull]").forEach((b) => (b.onclick = async (e) => {
      e.stopPropagation();
      const v = await del(`/api/rack/devices/${b.dataset.pull}`);
      if (v.ok === false) { toast(v.error, true); return; }
      S.r = v; render();
    }));
    scope.querySelectorAll("[data-add]").forEach((b) => (b.onclick = (e) => {
      e.stopPropagation();
      picker(b, +b.dataset.add, b.dataset.kind);
    }));
    // dragging: within one zone of one chain, and only among its own kind
    scope.querySelectorAll('.pc[draggable="true"]').forEach((pc) => {
      pc.ondragstart = (e) => { drag = { id: +pc.dataset.dev, kind: pc.dataset.kind, chain: chainID }; pc.classList.add("drag"); e.dataTransfer.effectAllowed = "move"; };
      pc.ondragend = () => { scope.querySelectorAll(".pc").forEach((p) => p.classList.remove("drag", "over")); drag = null; };
      pc.ondragover = (e) => {
        if (!drag || drag.kind !== pc.dataset.kind || drag.chain !== chainID || drag.id === +pc.dataset.dev) return;
        e.preventDefault();
        scope.querySelectorAll(".pc.over").forEach((p) => p.classList.remove("over"));
        pc.classList.add("over");
      };
      pc.ondrop = async (e) => {
        if (!drag) return;
        e.preventDefault();
        const to = +pc.dataset.at;
        const v = await post(`/api/rack/devices/${drag.id}`, { to });
        if (v.ok === false) toast(v.error, true);
        drag = null; readAll();
      };
    });
  }
  let drag = null;

  function openPanel(n, sounds) {
    const w = window.open(`/window.html?n=${n}${sounds ? "&sounds=1" : ""}`, "pung-panel-" + n, "width=1120,height=420");
    if (w) w.focus(); else toast("The browser did not open the panel's window.", true);
  }

  // ---- the picker: only what may stand in this zone (chainID null: a new chain of its own)
  function picker(at, chainID, kind) {
    const box = $("rk-pick");
    const all = (S.mods || []).filter((m) => m.kind === kind);
    box.querySelector("h5").textContent = chainID === null ? "A chain of its own" : ZONES[kind].replace(" · before", "").replace(" · after", "");
    const inp = box.querySelector("input");
    inp.value = "";
    const fill = (q) => {
      const t = q.trim().toLowerCase();
      // by what it is called, or by what it is called in the catalog ("obx" finds OB-Xd)
      const list = all.filter((m) => !t || m.name.toLowerCase().includes(t) || m.module.toLowerCase().includes(t));
      box.querySelector("ul").innerHTML = list.length
        ? list.map((m) => `<li data-mod="${esc(m.module)}">${esc(m.name)}<small>${esc(tagOf(m))}</small></li>`).join("")
        : `<li class="soft">nothing of that name is installed</li>`;
      box.querySelectorAll("[data-mod]").forEach((li) => (li.onclick = async () => {
        box.classList.remove("on");
        const v = chainID === null
          ? await post("/api/rack/chains", { module: li.dataset.mod })
          : await post(`/api/rack/chains/${chainID}/devices`, { module: li.dataset.mod, kind });
        if (v.ok === false) { toast(v.error, true); return; }
        if (chainID === null) S.open = v.id;   // a new chain opens, ready to be played and set
        S.r = v.rack; render();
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
  function kbTargets() {
    const to = $("kb-to");
    if (!to) return;
    const c = (S.r.chains || []).find((x) => x.id === S.kbTo);
    to.textContent = c ? `Plays ${c.name} alone` : "Plays every chain";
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
    if (on) S.kbDown.add(n); else S.kbDown.delete(n);
    S.fast = Date.now() + 2500;
    post("/api/rack/note", { note: n, velocity: on ? S.kbVel : 0, chain: S.kbTo });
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
    $("rk-panic").onclick = async () => { S.kbDown.clear(); drawKeys(); await post("/api/rack/panic"); toast("Every note off."); };
    $("rk-on").onchange = async (e) => {
      const v = await post("/api/rack/on", { on: e.target.checked });
      if (v.ok === false) { toast(v.error || "The rack did not start.", true); e.target.checked = false; readAll(); return; }
      S.r = v; render();
      toast(v.on ? "The rack is playing." : "The rack is off.");
    };
    // the computer's keys, as every DAW maps them
    const L = { a: 0, w: 1, s: 2, e: 3, d: 4, f: 5, t: 6, g: 7, y: 8, h: 9, u: 10, j: 11, k: 12, o: 13, l: 14, p: 15, ";": 16, "'": 17 };
    addEventListener("keydown", (e) => {
      if (document.body.dataset.view !== "rack" || e.metaKey || e.ctrlKey || e.altKey) return;
      if (/^(INPUT|SELECT|TEXTAREA)$/.test(e.target.tagName)) return;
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
    $("rk-addbtn").onclick = (e) => picker(e.currentTarget, null, "instrument");
    document.addEventListener("click", (e) => {
      if (!e.target.closest("#rk-pick") && !e.target.closest(".pc.add") && !e.target.closest("#rk-addbtn")) $("rk-pick").classList.remove("on");
    });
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
      const bar = document.querySelector(`[data-meter="${c.id}"]`), pk = document.querySelector(`[data-peak="${c.id}"]`);
      const pos = meterPos(c.meter);
      if (bar) bar.style.width = (pos * 100).toFixed(1) + "%";
      S.peaks[c.id] = Math.max(pos, (S.peaks[c.id] || 0) - 0.02);
      if (pk) pk.style.left = (S.peaks[c.id] * 100).toFixed(1) + "%";
      if (c.meter > 0.001) loud = true;
      const dot = document.querySelector(`[data-dot="${c.id}"]`);
      if (dot) {
        if (c.notes) S.lit[c.id] = Date.now();
        dot.classList.toggle("lit", Date.now() - (S.lit[c.id] || 0) < 180);
      }
      const g = document.querySelector(`[data-held="${c.id}"]`);
      if (g) {
        const held = c.held || [];
        if (held.length) loud = true;
        g.innerHTML = held.map((n) => { const [x, w] = keyX(n); return `<rect class="hit" x="${x.toFixed(2)}" y="0" width="${w.toFixed(2)}" height="24"/>`; }).join("");
      }
    });
    const mb = document.querySelector('[data-meter="m"]'), mp = document.querySelector('[data-peak="m"]');
    const mpos = meterPos(m.master || 0);
    if (mb) mb.style.width = (mpos * 100).toFixed(1) + "%";
    S.peaks.m = Math.max(mpos, (S.peaks.m || 0) - 0.015);
    if (mp) mp.style.left = (S.peaks.m * 100).toFixed(1) + "%";
    // the keys a real MIDI keyboard plays, shown on Pung's own
    if (S.kbOn) {
      const all = new Set();
      (m.chains || []).forEach((c) => (c.held || []).forEach((n) => all.add(n)));
      document.querySelectorAll("#kb-keys [data-n]").forEach((el) => el.classList.toggle("in", all.has(+el.dataset.n) && !S.kbDown.has(+el.dataset.n)));
    }
    const L = m.load || {};
    const ld = $("rk-load"), ld2 = $("rk-load2");
    if (ld) ld.textContent = Math.round((L.share || 0) * 100) + " % of a block";
    if (ld2) ld2.textContent = `${L.chains || 0} chain${L.chains === 1 ? "" : "s"} · ${L.voices || 0} voice${L.voices === 1 ? "" : "s"} · ${L.late ? L.late + " late" : "no late block"}`;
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
    window.addEventListener("pung:view", (e) => { if (e.detail.view === "rack") { readAll(); S.fast = Date.now() + 600; } });
    setInterval(() => { if (document.body.dataset.view === "rack" && !document.hidden) readAll(); }, 5000);
    loop();
  }
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", boot); else boot();
})();
