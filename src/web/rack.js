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
  const post = (path, body) => api(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body || {}) });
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
  const del = (path) => api(path, { method: "DELETE" });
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
    // What the dock shows (the owner settled it, 2026-11-30): press a chain
    // and it is the chain; press one of its segments and it is that device;
    // press anywhere else in a chain and you are back to the chain. One rule,
    // and no second meaning for a second press - so the list never unfolds.
    // chain: the chain's id (0: the master, -1: nothing yet); dev: the place
    // of the device in that chain, or -1 for the chain itself.
    sel: { chain: -1, dev: -1 },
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
    $("rk-state").textContent = r.on ? (r.resting ? "resting · wakes on the next note" : "playing") : "off";
    $("rk-state").className = "kicker " + (r.on ? "ok" : "");
    const n = (r.chains || []).length;
    const badge = $("view-rack-count");
    if (badge) { badge.textContent = n || ""; badge.hidden = !n; }

    facts();
    chains();
    master();
    dock();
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
    return `<div class="rk-row${S.sel.chain === c.id ? " on" : ""}${c.mute ? " muted" : ""}" data-id="${c.id}">
      <div class="rk-main">
        <span class="rk-n">${at + 1}<span class="dot" data-dot="${c.id}"></span></span>
        <div class="rk-name"><b>${esc(c.name)}<span class="rk-glyph">${glyph(c)}</span></b><span>${esc(sound)}</span></div>
        <div class="rk-midi"><b>${c.channel < 0 ? "ANY CH" : "CH " + (c.channel + 1)}</b> ${esc(src ? src.name : "any source")}</div>
        ${keyStrip(c)}
        <div class="rk-meter" title="Its level"><i data-meter="${c.id}" style="width:0"></i><u data-peak="${c.id}" style="left:0"></u></div>
        <div class="rk-db">${dbText(c.gain_db)}</div>
        <div class="rk-btns">
          <button class="rk-sq kb" data-kb="${c.id}" aria-pressed="${S.kbTo === c.id}" title="Pung's keyboard plays this chain">K</button>
          <button class="rk-sq" data-mute="${c.id}" aria-pressed="${!!c.mute}" title="Mute">M</button>
          <button class="rk-sq solo" data-solo="${c.id}" aria-pressed="${!!c.solo}" title="Solo">S</button>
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

  // ---- a chain, open: its devices, what plays it, its level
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

  // ---- the master
  function master() {
    const m = S.r.master || { devices: [] };
    const names = m.devices.length ? m.devices.map((d) => d.name).join(" → ") + (S.r.master.limiter ? " → limiter" : "")
      : S.r.master.limiter ? "a limiter, nothing else" : "nothing";
    const rec = (S.r.rec || {});
    const box = $("rk-master");
    box.className = "rk-master" + (S.sel.chain === 0 ? " on" : "");
    box.innerHTML = `
      <span class="rk-n">M</span>
      <div class="rk-name"><b>Master<span class="rk-glyph">${m.devices.map(() => '<i class="a"></i>').join("")}</span></b><span>${esc(names)}</span></div>
      <div class="rk-meter" title="The master's level"><i data-meter="m" style="width:0"></i><u data-peak="m" style="left:0"></u></div>
      <div class="rk-db">${dbText(S.r.master.gain_db)}</div>
      <div class="rk-btns">
        <button class="rk-sq rec${rec.on ? " on" : ""}" id="rk-rec" title="${rec.on ? "Stop recording" : "Record what the rack plays"}">●</button>
      </div>`;
    $("rk-rec").onclick = async (e) => {
      e.stopPropagation();
      const v = await post("/api/rack/record", { on: !(S.r.rec || {}).on });
      if (v.ok === false) { toast(v.error, true); return; }
      S.r.rec = v.rec; S.r.takes = v.takes; master(); readAll();
      if (!v.rec.on && v.rec.name) toast("Recorded " + v.rec.seconds.toFixed(1) + " s: " + v.rec.name);
    };
    // the master is a chain like any other: pressing it puts it in the dock
    box.onclick = (e) => { if (!e.target.closest("button")) pick(0, -1); };
    takes();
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

  // ======================= the dock ========================================
  // One band at the foot of the rack, showing whatever you are on (the owner
  // settled it, 2026-11-30, and chose it over a panel folded into the chain:
  // a panel is 960 by 160, six to one, so a band is the shape the drawing
  // wants, and a band is the one thing that does not move as you step from
  // instrument to instrument).
  //
  // A device in it is the SAME panel as its own window: window.js is mounted
  // on the band's canvas, with Pung's frames, Pung's pointer and Pung's keys.
  // There is no second drawing of an instrument anywhere in Pung.

  let dockSig = "";   // what the band is drawn for: it is rebuilt for nothing else
  let panel = null;   // the mounted panel (window.js), while one is shown
  let loading = null; // the script the panel needs, fetched once

  function pick(chain, dev) { S.sel = { chain, dev }; render(); }

  // the master is a chain like any other here: a path of effects and a level
  function chainOf(id) {
    if (id === 0) {
      const m = S.r.master || { devices: [] };
      return { id: 0, master: true, name: "Master", devices: m.devices || [], gain_db: m.gain_db };
    }
    return (S.r.chains || []).find((c) => c.id === id);
  }

  // panel.js is 120 KB of drawing: it is fetched the first time a panel is
  // shown, not by everyone who opens Pung's page
  function needPanel() {
    if (window.PungWindow && window.PungPanel) return Promise.resolve();
    if (!loading) {
      const one = (src) => new Promise((ok, no) => {
        const el = document.createElement("script");
        el.src = src; el.onload = ok; el.onerror = () => no(new Error(src));
        document.head.appendChild(el);
      });
      loading = one("/panel.js").then(() => one("/window.js"));
    }
    return loading;
  }

  function unmount() {
    if (panel) { panel.stop(); panel = null; }
  }

  function dock() {
    const box = $("rk-dock"), r = S.r;
    if (!r || !r.possible) { box.hidden = true; dockSig = ""; unmount(); return; }
    let c = chainOf(S.sel.chain);
    if (!c) {
      // nothing chosen yet: the first chain, on its instrument where it has one
      c = (r.chains || [])[0];
      if (!c) { box.hidden = true; dockSig = ""; unmount(); return; }
      S.sel = { chain: c.id, dev: c.devices.findIndex((d) => d.kind === "instrument") };
    }
    if (S.sel.dev >= c.devices.length) S.sel.dev = -1;
    const d = S.sel.dev >= 0 ? c.devices[S.sel.dev] : null;
    const path = c.devices.map((x) => [x.id, x.name, x.kind, x.bypass ? 1 : 0, x.n]);
    const sig = JSON.stringify(d
      ? ["d", c.id, c.name, path, S.sel.dev, d.n, !!S.out[d.n], !!r.on]
      : ["c", c.id, c.name, path, c.master ? [r.master.gain_db, r.master.limiter] :
         [c.source, c.channel, c.transpose, c.key_lo, c.key_hi, c.vel_lo, c.vel_hi, c.gain_db, c.pan], !!r.on]);
    if (sig === dockSig) return;   // the band is not rebuilt while nothing it shows has changed
    dockSig = sig;
    box.hidden = false;
    box.innerHTML = `<div class="rk-dhead">${crumb(c)}<span class="grow"></span>
      <div class="rk-dacts">${acts(c, d)}</div></div>${d ? glass(c, d) : strip(c)}`;
    wireDock(c, d);
  }

  // the crumb: the chain, then its devices in the order the signal meets them
  function crumb(c) {
    const segs = c.devices.map((d, i) => {
      const drag = d.kind === "instrument" ? "" : ` draggable="true" data-dev="${d.id}" data-kind="${d.kind}" data-at="${i}"`;
      return `${i ? '<span class="rk-arrow" aria-hidden="true">→</span>' : ""}<button class="rk-seg ${CLS[d.kind]}${S.sel.dev === i ? " on" : ""}${d.bypass ? " by" : ""}"${drag} data-seg="${i}"
        aria-pressed="${S.sel.dev === i}" title="${esc(d.name)}${d.bypass ? " · switched off" : ""}${d.n < 0 ? " · not loaded" : ""}"><i class="k" aria-hidden="true"></i>${esc(d.name)}</button>`;
    }).join("");
    const full = c.master ? c.devices.length >= 8 : false;
    return `<div class="rk-crumb">
      <button class="rk-home${S.sel.dev < 0 ? " on" : ""}" data-seg="-1" aria-pressed="${S.sel.dev < 0}">${esc(c.name)}</button>
      <span class="rk-sep" aria-hidden="true">›</span>
      ${segs || '<span class="rk-empty">nothing in it yet</span>'}
      ${full ? "" : `<button class="rk-seg add" id="rk-plus" title="Put something in this chain">+</button>`}</div>`;
  }

  // what may be done to what the band shows
  function acts(c, d) {
    if (d) {
      if (S.out[d.n]) return `<button class="btn" data-back="${d.n}">Bring it back</button>`;
      const playable = d.n >= 0 && S.r.on;
      return `${d.kind === "instrument" && playable ? `<button class="btn" data-dsounds="${d.n}">Sounds</button>` : ""}
        <button class="btn" data-dby="${d.id}" aria-pressed="${!!d.bypass}" title="Switch it off, keep it in the chain">Bypass</button>
        <button class="btn" data-dpull="${d.id}">Take it out</button>
        ${playable ? `<button class="btn" data-dout="${d.n}">Open in its own window</button>` : ""}`;
    }
    if (c.master) return "";
    return `<button class="btn danger" data-ddrop="${c.id}">Remove the chain</button>`;
  }

  // a device: the panel Pung draws, as its own window draws it
  function glass(c, d) {
    if (S.out[d.n]) {
      return `<div class="rk-dnote"><p><b>${esc(d.name)} is playing in its own window.</b>
        Everything still reaches it — the keyboard, your MIDI, the rack's audio. Only the glass moved.</p></div>`;
    }
    if (d.n < 0 || !S.r.on) {
      return `<div class="rk-dnote"><p><b>${esc(d.name)} is not loaded.</b>
        Switch the rack on and its panel is here.</p></div>`;
    }
    return `<canvas class="rk-glass" id="rk-glass" tabindex="0" aria-label="${esc(d.name)}, as Pung draws it"></canvas>
      <div class="rk-dfoot"><span>${esc(KINDNAME[d.kind])}</span>
        <span class="grow"></span>
        <span><kbd>↑</kbd><kbd>↓</kbd> chain</span><span><kbd>←</kbd><kbd>→</kbd> device</span>
        <span><kbd>Enter</kbd> into it</span><span><kbd>Esc</kbd> the chain</span></div>`;
  }

  // the chain itself, in the panel's own grammar: a row of sections, each
  // with its dot, its name and its value, then a row of controls beneath.
  // A chain and an instrument then read as one surface, because they are one.
  function strip(c) {
    if (c.master) {
      const m = S.r.master;
      return `<div class="rk-strip">
        <div class="rk-secs master">
          <section class="rk-sec out"><header><i class="dot"></i>Output<b>${dbText(m.gain_db)}</b></header>
            <div class="rk-lvl"><i data-meter="m" style="width:0"></i><u data-peak="m" style="left:0"></u></div>
            <div class="rk-ticks"><span>−60</span><span>−12</span><span>0</span></div></section>
          <section class="rk-sec"><header><i class="dot"></i>The limiter<b>${m.limiter ? "ON" : "OFF"}</b></header>
            <label class="switch"><input type="checkbox" role="switch" id="f-lim"${m.limiter ? " checked" : ""}>
              <span class="track" aria-hidden="true"></span><span class="lb">Nothing leaves the rack above 0 dB</span></label></section>
        </div>
        <div class="rk-knobs">
          <div class="rk-kn wide"><span>Volume</span><div class="rk-fader">
            <input type="range" min="-60" max="12" step="0.5" value="${m.gain_db}" data-mfader="gain_db" aria-label="The master's volume"><b>${dbText(m.gain_db)}</b></div></div>
          <span class="grow"></span>
          <span class="rk-says">everything the rack plays goes through here</span>
        </div></div>`;
    }
    const srcs = S.r.midi || [];
    return `<div class="rk-strip">
      <div class="rk-secs">
        <section class="rk-sec"><header><i class="dot" data-dot="${c.id}"></i>Plays from<b>${c.channel < 0 ? "ANY CH" : "CH " + (c.channel + 1)}</b></header>
          <div class="rk-two">
            <select data-f="source" aria-label="Which MIDI source this chain listens to">
              <option value="-1"${c.source < 0 ? " selected" : ""}>Any source</option>
              ${srcs.map((x) => `<option value="${x.n}"${x.n === c.source ? " selected" : ""}>${esc(x.name)}</option>`).join("")}</select>
            <select data-f="channel" class="narrow" aria-label="Which MIDI channel">
              <option value="-1"${c.channel < 0 ? " selected" : ""}>Any</option>
              ${Array.from({ length: 16 }, (_, i) => `<option value="${i}"${i === c.channel ? " selected" : ""}>${i + 1}</option>`).join("")}</select>
          </div>
          <div class="rk-ticks"><span>${c.source < 0 && c.channel < 0 ? "every note the rack is sent"
            : c.source < 0 ? "every source, on that channel" : "that source only"}</span></div></section>
        <section class="rk-sec key"><header><i class="dot"></i>Key zone<b>${noteName(c.key_lo)} – ${noteName(c.key_hi)}</b></header>
          ${keyStrip(c)}
          <div class="rk-two">
            <select data-f="key_lo" aria-label="The lowest key">${notes(c.key_lo)}</select>
            <select data-f="key_hi" aria-label="The highest key">${notes(c.key_hi)}</select></div></section>
        <section class="rk-sec vel"><header><i class="dot"></i>Velocity<b>${c.vel_lo} – ${c.vel_hi}</b></header>
          ${velWedge(c.vel_lo, c.vel_hi)}
          <div class="rk-two">
            <input type="number" min="1" max="127" value="${c.vel_lo}" data-f="vel_lo" aria-label="The softest it answers">
            <input type="number" min="1" max="127" value="${c.vel_hi}" data-f="vel_hi" aria-label="The hardest it answers"></div></section>
        <section class="rk-sec out"><header><i class="dot"></i>Output<b>${dbText(c.gain_db)}</b></header>
          <div class="rk-lvl"><i data-meter="${c.id}" style="width:0"></i><u data-peak="${c.id}" style="left:0"></u></div>
          <div class="rk-ticks"><span>−60</span><span>−12</span><span>0</span></div></section>
      </div>
      <div class="rk-knobs">
        <div class="rk-kn"><span>Transpose</span>
          <select data-f="transpose" aria-label="Transpose">${Array.from({ length: 49 }, (_, i) => i - 24).map((t) =>
            `<option value="${t}"${t === c.transpose ? " selected" : ""}>${t > 0 ? "+" : ""}${t} st</option>`).join("")}</select></div>
        <div class="rk-kn wide"><span>Volume</span><div class="rk-fader">
          <input type="range" min="-60" max="12" step="0.5" value="${c.gain_db}" data-fader="gain_db" aria-label="Volume"><b>${dbText(c.gain_db)}</b></div></div>
        <div class="rk-kn wide"><span>Pan</span><div class="rk-fader">
          <input type="range" min="-50" max="50" step="1" value="${Math.round(c.pan * 50)}" data-fader="pan" aria-label="Pan"><b>${panText(c.pan)}</b></div></div>
        <div class="rk-kn name"><span>Name</span><input type="text" value="${esc(c.name)}" data-f="name" spellcheck="false" aria-label="The chain's name"></div>
      </div></div>`;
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

  function wireDock(c, d) {
    const box = $("rk-dock");
    // the one rule: a segment is that device, the chain's name is the chain
    box.querySelectorAll("[data-seg]").forEach((b) => (b.onclick = (e) => {
      if (e.target.closest("[data-dev]") && drag) return;
      pick(c.id, +b.dataset.seg);
    }));
    const plus = $("rk-plus");
    if (plus) plus.onclick = (e) => { e.stopPropagation(); picker(plus, c.id, c.master ? "audio_fx" : "*"); };
    // dragging an effect along its own kind, as it was in the pane
    box.querySelectorAll('.rk-seg[draggable="true"]').forEach((pc) => {
      pc.ondragstart = (e) => { drag = { id: +pc.dataset.dev, kind: pc.dataset.kind, chain: c.id }; pc.classList.add("drag"); e.dataTransfer.effectAllowed = "move"; };
      pc.ondragend = () => { box.querySelectorAll(".rk-seg").forEach((x) => x.classList.remove("drag", "over")); drag = null; };
      pc.ondragover = (e) => {
        if (!drag || drag.kind !== pc.dataset.kind || drag.chain !== c.id || drag.id === +pc.dataset.dev) return;
        e.preventDefault();
        box.querySelectorAll(".rk-seg.over").forEach((x) => x.classList.remove("over"));
        pc.classList.add("over");
      };
      pc.ondrop = async (e) => {
        if (!drag) return;
        e.preventDefault();
        const v = await post(`/api/rack/devices/${drag.id}`, { to: +pc.dataset.at });
        if (v.ok === false) toast(v.error, true);
        drag = null; readAll();
      };
    });
    // what may be done to the device shown
    const on = (sel, fn) => box.querySelectorAll(sel).forEach((b) => (b.onclick = () => fn(b)));
    on("[data-dsounds]", (b) => { if (panel) panel.sounds(true); else openPanel(+b.dataset.dsounds, true); });
    on("[data-dby]", async (b) => {
      const yes = b.getAttribute("aria-pressed") !== "true";
      const v = await post(`/api/rack/devices/${b.dataset.dby}`, { bypass: yes });
      if (v.ok === false) { toast(v.error, true); return; }
      readAll();
    });
    on("[data-dpull]", async (b) => {
      const v = await del(`/api/rack/devices/${b.dataset.dpull}`);
      if (v.ok === false) { toast(v.error, true); return; }
      S.sel.dev = -1; S.r = v; render();
    });
    on("[data-dout]", (b) => {
      const n = +b.dataset.dout;
      if (!openPanel(n, false)) return;
      S.out[n] = true; unmount(); dockSig = ""; dock();
    });
    on("[data-back]", (b) => {
      const n = +b.dataset.back;
      const w = window.open("", "pung-panel-" + n);   // the one it was given
      if (w) w.close();
      delete S.out[n]; dockSig = ""; dock();
    });
    on("[data-ddrop]", async (b) => {
      const ch = (S.r.chains || []).find((x) => x.id === +b.dataset.ddrop);
      if (!(await ask(`Remove ${ch ? ch.name : "this chain"} and everything in it?`, "Remove", true))) return;
      const v = await del(`/api/rack/chains/${b.dataset.ddrop}`);
      S.sel = { chain: -1, dev: -1 }; S.r = v; render();
    });
    // the chain's own controls
    box.querySelectorAll("[data-f]").forEach((el) => (el.onchange = async () => {
      const v = await post(`/api/rack/chains/${c.id}`, { [el.dataset.f]: el.type === "text" ? el.value : +el.value });
      if (v.ok === false) { toast(v.error, true); return; }
      readAll();
    }));
    box.querySelectorAll("[data-fader]").forEach((el) => {
      const say = () => (el.nextElementSibling.textContent = el.dataset.fader === "pan" ? panText(el.value / 50) : dbText(+el.value));
      el.oninput = say;
      el.onchange = async () => {
        const val = el.dataset.fader === "pan" ? el.value / 50 : +el.value;
        await post(`/api/rack/chains/${c.id}`, { [el.dataset.fader]: val });
        const ch = (S.r.chains || []).find((x) => x.id === c.id);
        if (ch) ch[el.dataset.fader] = val;
        dockSig = "";   // the header's value and the row's follow
        render();
      };
    });
    const mf = box.querySelector("[data-mfader]");
    if (mf) {
      mf.oninput = () => (mf.nextElementSibling.textContent = dbText(+mf.value));
      mf.onchange = async () => {
        await post("/api/rack/chains/0", { gain_db: +mf.value });
        S.r.master.gain_db = +mf.value; dockSig = ""; render();
      };
    }
    const lim = $("f-lim");
    if (lim) lim.onchange = async () => {
      await post("/api/rack/chains/0", { limiter: lim.checked });
      S.r.master.limiter = lim.checked; dockSig = ""; render();
    };
    // and the panel itself, where a device is shown
    const glassEl = $("rk-glass");
    unmount();                                 // the canvas it drew on is gone
    if (!glassEl) return;
    needPanel().then(async () => {
      const faces = await PungWindow.faces();
      if ($("rk-glass") !== glassEl) return;   // the band moved on while this was fetched
      panel = PungWindow.mount({ canvas: glassEl, faces,
        device: { n: d.n, name: d.name, module: d.module },
        say: (t) => { if (t) toast(t, true); } });
    }).catch((e) => toast("The panel could not be drawn: " + ((e && e.message) || e), true));
  }

  const KINDNAME = { midi_fx: "MIDI FX", instrument: "Sound", audio_fx: "Audio FX" };

  // ======================= what the hands do ===============================
  function wireChains() {
    const list = $("rk-list");
    list.querySelectorAll(".rk-main").forEach((el) => (el.onclick = (e) => {
      if (e.target.closest("button, select, input, a")) return;
      pick(+el.closest(".rk-row").dataset.id, -1); // a chain is the chain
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
    list.querySelectorAll("[data-kb]").forEach((b) => (b.onclick = (e) => {
      e.stopPropagation();
      S.kbTo = S.kbTo === +b.dataset.kb ? 0 : +b.dataset.kb;
      if (!S.kbOn) toggleKb(true);
      render();
    }));
  }

  let drag = null;

  // A panel's window is the Push's screen and nothing else: 960 by 160, so it
  // is asked for at six to one (window.js draws the canvas that shape and the
  // rest of a taller window is black - the owner saw half a window of it,
  // 2026-11-30). The sounds take the panel's place at the same size.
  const PANEL_W = 1200, PANEL_H = 200;

  function openPanel(n, sounds) {
    const w = window.open(`/window.html?n=${n}${sounds ? "&sounds=1" : ""}`, "pung-panel-" + n,
      `width=${PANEL_W},height=${PANEL_H}`);
    if (w) { w.focus(); return true; }
    toast("The browser did not open the panel's window.", true);
    return false;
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
      const list = all.filter((m) => !t || m.name.toLowerCase().includes(t) || m.module.toLowerCase().includes(t));
      box.querySelector("ul").innerHTML = list.length
        ? list.map((m) => `<li data-mod="${esc(m.module)}" data-kind="${m.kind}">${esc(m.name)}<small>${esc(kind === "*" ? KINDNAME[m.kind] : tagOf(m))}</small></li>`).join("")
        : `<li class="soft">nothing of that name is installed</li>`;
      box.querySelectorAll("[data-mod]").forEach((li) => (li.onclick = async () => {
        box.classList.remove("on");
        const nm = li.firstChild ? li.firstChild.textContent : li.dataset.mod;
        const v = await doing(`Adding ${nm}`, () => chainID === null
          ? post("/api/rack/chains", { module: li.dataset.mod })
          : post(`/api/rack/chains/${chainID}/devices`, { module: li.dataset.mod, kind: li.dataset.kind }));
        if (v.ok === false) { toast(v.error, true); return; }
        if (chainID === null) S.sel = { chain: v.id, dev: 0 }; // a new chain, on its instrument
        S.r = v.rack;
        if (chainID !== null) { // what was just put in is what the band shows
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
      // the panel's own keys are the panel's: while it has the focus, the
      // arrows walk the Push's view inside it, not the rack around it
      if (e.target.id !== "rk-glass" && walk(e)) return;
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
      if (!e.target.closest("#rk-pick") && !e.target.closest("#rk-plus") && !e.target.closest("#rk-addbtn")) $("rk-pick").classList.remove("on");
    });
  }

  // walk: the rack, by the keys. Up and down along the chains (the master is
  // the last of them), left and right along the chain's path, Enter into the
  // panel itself, Escape back out to the chain.
  function walk(e) {
    const r = S.r;
    if (!r || !r.possible || !(r.chains || []).length) return false;
    const ids = (r.chains || []).map((c) => c.id).concat([0]); // the master is the last row
    const at = ids.indexOf(S.sel.chain);
    switch (e.key) {
      case "ArrowUp":
      case "ArrowDown": {
        const k = at < 0 ? 0 : Math.max(0, Math.min(ids.length - 1, at + (e.key === "ArrowDown" ? 1 : -1)));
        pick(ids[k], -1);
        break;
      }
      case "ArrowLeft":
      case "ArrowRight": {
        const c = chainOf(S.sel.chain);
        if (!c) return false;
        const k = Math.max(-1, Math.min(c.devices.length - 1, S.sel.dev + (e.key === "ArrowRight" ? 1 : -1)));
        pick(c.id, k);
        break;
      }
      case "Enter": {
        const g = $("rk-glass");
        if (!g) return false;
        g.focus();           // from here the keys are the instrument's own
        break;
      }
      case "Escape":
        if (S.sel.dev < 0) return false;
        pick(S.sel.chain, -1);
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

  // the panel gives the keys back: Escape in it steps out to the chain
  addEventListener("keydown", (e) => {
    if (e.key !== "Escape" || e.target.id !== "rk-glass") return;
    const g = $("rk-glass");
    if (g) g.blur();
  });

  // ======================= start ===========================================
  function boot() {
    if (!$("rack-view")) return;
    wireKeyboard();
    readAll();
    window.addEventListener("pung:view", (e) => {
      if (e.detail.view === "rack") { dockSig = ""; readAll(); S.fast = Date.now() + 600; return; }
      unmount();      // another section: the band draws nothing and asks for nothing
      dockSig = "";
    });
    setInterval(() => { if (document.body.dataset.view === "rack" && !document.hidden) readAll(); }, 5000);
    loop();
  }
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", boot); else boot();
})();
