/* movelive.js: the Live section on an Ableton Move - what is live in Schwung's Set, drawn as Pung draws the devices
 * live in a DAW, and each part one press from where Schwung edits it (the owner, 2026-12-08: "get as much as possible
 * information from schwung and display it", "handover to schwung for further editing", "don't overdo it - consistency
 * is key", and "by no means degrade the performance of any module loaded with this approach").
 *
 * So everything here is read from the files Schwung itself saves for the active Set (GET /api/schwung/slots:
 * schwungslots.go), never from its Remote UI socket or a module: asking either makes Schwung read the modules inside
 * the Move's audio callback. What no file says (which effects the Master FX chain holds, which tool is loaded) is
 * Schwung's to show, one press away. The page reads again every five seconds while this section is shown.
 *
 * A slot is a line: its strip (channel, level, pan, mute, solo) and its chain as the Push's Live section draws
 * devices (MIDI FX, the instrument, the audio effects, in the order they play). A press on a device shows it below,
 * the same panel as on a Push, with "Edit in Schwung" where a Push has its controls.
 */
(function () {
  if (document.documentElement.dataset.kind !== "move") return;
  const $ = (id) => document.getElementById(id);
  const esc = (s) => String(s == null ? "" : s).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
  const KIND = { sound: "Sound", audio_fx: "Audio FX", midi_fx: "MIDI FX" };
  // Schwung's Remote UI, on the tab of a slot, its Master FX or its tool (its own page reads #slot1..4, #master-fx, #tool)
  // (a query of its own per tab: the links share one Schwung window, and a link that changed only the # there
  // would leave it on the tab it showed, since Schwung's page reads its tab once, as it opens)
  const remote = (tab) => `http://${location.hostname}:7700/remote-ui?tab=${tab}#${tab}`;
  const S = { slots: null, set: "", master: "", sel: "", cat: null, timer: 0, err: "" };

  async function read() {
    if (!S.cat) {
      S.cat = {};
      fetch("/api/catalog").then((r) => r.json()).then((j) => { ((j && j.modules) || []).forEach((m) => (S.cat[m.id] = m)); draw(); }).catch(() => {});
    }
    try {
      const r = await fetch("/api/schwung/slots?live=1"); // (marked: the Presets and network lists read the slots too)
      const j = await r.json();
      if (j.ok === false) { S.err = j.error || "Schwung did not say what is in its slots."; S.slots = null; }
      else { S.err = ""; S.slots = j.slots || []; S.set = j.set || ""; S.master = j.master_preset || ""; }
    } catch (e) { S.err = "Pung Sync did not answer."; }
    draw();
  }

  function watch() {
    clearTimeout(S.timer);
    if (document.body.dataset.view !== "devices" || document.hidden) return;
    read();
    S.timer = setTimeout(watch, 5000);
  }

  const pct = (v) => (v == null ? "" : `${Math.round(v * 100)}%`);
  const pan = (v) => (v == null ? "" : Math.abs(v) < 0.005 ? "C" : `${Math.round(Math.abs(v) * 100)}${v < 0 ? "L" : "R"}`);
  function strip(s) {
    const facts = [s.channel > 0 ? `Ch ${s.channel}` : "All channels", pct(s.volume), pan(s.pan)].filter(Boolean);
    return facts.map(esc).join(" · ") + (s.muted ? ` · <b class="mv-flag">Muted</b>` : "") + (s.soloed ? ` · <b class="mv-flag solo">Solo</b>` : "");
  }

  function chip(s, c) {
    const key = `${s.slot}/${c.comp}`;
    return `<button type="button" class="dev mv-dev${c.bypass ? " off" : ""}" data-key="${esc(key)}" aria-current="${S.sel === key}">
      <span class="nm">${esc(c.name || c.module)}</span>
      <span class="sub"><span class="where">${esc(KIND[c.kind] || "")}${c.sound ? " · " + esc(c.sound) : ""}</span>${c.bypass ? `<span class="rest">Bypassed</span>` : ""}</span></button>`;
  }

  function line(label, sub, inner, tab, empty) {
    return `<div class="mv-line">
      <div class="mv-head"><p class="kicker">${esc(label)}</p>${sub ? `<p class="mv-sub">${sub}</p>` : ""}</div>
      <div class="rack mv-chain">${inner || `<span class="mv-empty">${esc(empty)}</span>`}</div>
      <a class="btn mv-edit" href="${remote(tab)}" target="schwung-remote" rel="noopener" title="Schwung's Remote UI, on this tab">Edit in Schwung ↗</a>
    </div>`;
  }

  function panel() {
    const box = $("mv-unit");
    if (!box) return;
    const [sn, comp] = S.sel.split("/");
    const s = (S.slots || []).find((x) => String(x.slot) === sn), c = s && (s.comps || []).find((x) => x.comp === comp);
    if (!c) { box.hidden = true; box.innerHTML = ""; return; }
    const m = S.cat[c.module] || {};
    const meta = [c.module, m.version ? "v" + m.version : ""].filter(Boolean).map(esc).join(" · ");
    box.hidden = false;
    box.innerHTML = `<header class="unit-head">
        <div class="unit-id"><p class="kicker">Slot ${s.slot} · ${esc(KIND[c.kind] || "")}${c.bypass ? " · bypassed" : ""}</p>
          <h2>${esc(c.name || c.module)}</h2><p class="unit-meta"><span>${meta}</span>${window.PungCredits ? PungCredits.of(c.module, "unit-by") : ""}</p></div>
        <div class="unit-sound"><p class="kicker">Preset</p>
          <p class="sound-name${c.sound ? "" : " none"}">${esc(c.sound || "No preset named")}</p>
          <p class="sound-bank">${c.preset ? "Your preset" : c.sound ? "Its own sound" : ""}</p>
          <div class="sound-acts"><a class="btn primary" href="${remote("slot" + s.slot)}" target="schwung-remote" rel="noopener">Edit in Schwung ↗</a></div></div>
      </header>`;
  }

  let sig = "";
  function draw() {
    const box = $("mv-live");
    if (!box) return;
    // (drawn again only when what Schwung saved has changed: every five seconds is a read, not a redraw)
    const now = JSON.stringify([S.err, S.set, S.master, S.slots, Object.keys(S.cat || {}).length]);
    if (now === sig && box.firstChild) return;
    sig = now;
    // the Set's name where the other sections say how they stand (the heading is Live's, as on every deployment:
    // the owner, 2026-12-08, "live is a synonym what's live in the daw (regardless which daw)")
    let st = $("mv-set");
    const head = document.querySelector("#devices-view .view-head");
    if (!st && head) { st = document.createElement("p"); st.className = "kicker mv-set"; st.id = "mv-set"; head.appendChild(st); }
    if (st) st.textContent = S.set ? `${S.set} · in Schwung` : "";
    if (S.err) { box.innerHTML = `<p class="note mv-err">${esc(S.err)}</p>`; return; }
    if (!S.slots) return;
    let html = S.slots.map((s) => line(`Slot ${s.slot}${s.name && s.name !== "Untitled" ? " · " + s.name : ""}`, strip(s),
      (s.comps || []).map((c) => chip(s, c)).join('<span class="mv-wire" aria-hidden="true"></span>'), "slot" + s.slot, "Empty")).join("");
    html += line("Master FX", S.master ? `Preset · ${esc(S.master)}` : "", "", "master-fx", "Its effects are shown in Schwung");
    html += line("Tool", "", "", "tool", "A tool's controls are in Schwung");
    const n = S.slots.reduce((a, s) => a + (s.comps || []).length, 0);
    window.PungLiveCount = n; // (the bar's Live light: app.js)
    const led = $("view-devices-led");
    if (led) { led.className = "led" + (n ? " on" : ""); led.title = n ? `${n} device${n > 1 ? "s" : ""} live in Schwung` : "Nothing live in Schwung's slots"; }
    box.innerHTML = `<div class="mv-lines">${html}</div>
      <p class="mv-foot">${n} device${n === 1 ? "" : "s"} live in Schwung, as it last saved the Set (every few seconds). Schwung plays them; edit them there.</p>
      <article class="unit mv-unit" id="mv-unit" hidden></article>`;
    if (S.sel && !(S.slots || []).some((s) => (s.comps || []).some((c) => `${s.slot}/${c.comp}` === S.sel))) S.sel = "";
    if (!S.sel) { const first = S.slots.find((s) => (s.comps || []).length); if (first) S.sel = `${first.slot}/${first.comps.find((c) => c.kind === "sound") ? "synth" : first.comps[0].comp}`; }
    box.querySelectorAll(".mv-dev").forEach((b) => {
      b.setAttribute("aria-current", String(b.dataset.key === S.sel));
      b.onclick = () => { S.sel = b.dataset.key; box.querySelectorAll(".mv-dev").forEach((x) => x.setAttribute("aria-current", String(x === b))); panel(); };
    });
    panel();
  }

  window.addEventListener("pung:view", watch);
  document.addEventListener("visibilitychange", watch);
  watch();
})();
