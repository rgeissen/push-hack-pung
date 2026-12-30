/* Pung on Push: the web page, the Devices view.
 *
 * A Pung device in Live is a unit in a rack here: its name and where it
 * comes from, its sound, and its compartments, one at a time, as the Push
 * shows them. Each compartment is its Push screen and its encoders' controls,
 * eight to a row.
 *
 * It is also the PARENT of a module's own web_ui.html: the iframe includes
 * /static/schwung-remote-api.js (schwung-manager's, unmodified) and talks
 * postMessage to this page. The protocol below answers it exactly as
 * schwung-manager's remote-ui.js does. */
(function () {
  "use strict";
  // MAC: this Pung runs on a computer, a Mac, a PC or a Linux computer (web.go says so in the page it serves): there is no Push to name or to turn
  const ON = document.documentElement.dataset.kind, MAC = ON === "mac" || ON === "pc" || ON === "linux" || ON === "ipad" || ON === "android";
  // the Pung app on an iPad shows this page as its sections (Live, Instruments, Presets, Stacks, Setup) beside its own
  // native Rack: the same page every Pung has, with no bar of its own there (the app's tabs are it), and joining an
  // account by the app's own sign-in (docs/PUNG-IOS.md, 5a). The app says so by the message handler it gives the page.
  const APP = !!(window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.pungApp);
  const toApp = (m) => { try { window.webkit.messageHandlers.pungApp.postMessage(m); } catch (e) { /* not in the app */ } };
  if (APP) document.documentElement.classList.add("in-app");
  // HERE: the computer's name in a sentence ("this Mac", "this PC", "this Linux computer"), and in the page's .here-name
  const HERE = ON === "pc" ? "PC" : ON === "linux" ? "Linux computer" : ON === "ipad" ? "iPad" : ON === "android" ? "device" : "Mac";
  document.querySelectorAll(".here-name").forEach((e) => (e.textContent = HERE));
  // WHAT: this deployment in a sentence ("this Push", "this Move", "this Mac")
  const WHAT = MAC ? HERE : ON === "move" ? "Move" : "Push";
  // a Move: Schwung's own pages, by their place in Schwung Manager on this Move (port 7700). They open in a
  // tab of their own: Schwung's pages refuse to be shown inside another page, and they are Schwung's
  if (ON === "move") document.querySelectorAll("[data-schwung]").forEach((a) => (a.href = "http://" + location.hostname + ":7700" + a.dataset.schwung));
  const $ = (id) => document.getElementById(id);
  const esc = (s) => String(s ?? "").replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
  // the three types of instrument (modules.js has the words)
  const KIND = { instrument: "Sound", effect: "Audio FX", audio_fx: "Audio FX", midi_fx: "MIDI FX", midi: "MIDI FX" };

  let state = { comp: "synth", info: null, values: {}, meta: {}, host: {}, base: "", devices: [], dev: -1, follow: true,
                comps: null, enabled: null, shown: "", pics: {}, status: null };
  let frame = null, frameComp = null, frameSubscribed = false;

  const api = (path, opts) => fetch(path, opts).then((r) => r.json());
  const post = (path, body) => api(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });

  // ---- a word to the user, where the hands are ---------------------------------
  let toastTimer = null;
  function toast(text, bad) {
    const t = $("toast");
    t.textContent = text;
    t.className = "toast" + (bad ? " bad" : "");
    t.hidden = false;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => (t.hidden = true), bad ? 7000 : 3500);
  }
  window.PungToast = toast;

  // a question that needs a yes: asked in the page, never by the browser's box
  window.PungConfirm = (text, yes, danger) => new Promise((done) => {
    const dlg = $("confirm"), ok = $("confirm-yes"), no = $("confirm-no");
    $("confirm-text").textContent = text;
    ok.textContent = yes || "OK";
    ok.className = "btn " + (danger ? "danger" : "primary");
    const end = (v) => { dlg.removeEventListener("close", onClose); ok.onclick = no.onclick = null; if (dlg.open) dlg.close(); done(v); };
    const onClose = () => end(false);
    dlg.addEventListener("close", onClose);
    ok.onclick = () => end(true);
    no.onclick = () => end(false);
    dlg.showModal();
    no.focus();
  });

  // A device's own window in its host (a plugin window on a Mac: "?embed=1&device=<the device's id>"): the
  // page shows that device alone, without the bar, the foot and the list of devices.
  const QUERY = new URLSearchParams(location.search);
  const EMBED = QUERY.get("embed") === "1";
  const EMBED_ID = EMBED && /^\d+$/.test(QUERY.get("device") || "") && QUERY.get("device") !== "0" ? QUERY.get("device") : "";
  // A device's window is the page of strips an iPad shows (strips.js); this page only with plain=1.
  // The plugin is then told the window is free in both directions again, in case it was a screen's before.
  // (n: a device named by its number, where the window's host and the page's Pung are not the same: a test)
  if (EMBED_ID && QUERY.get("plain") !== "1") { location.replace(`/strips.html?device=${EMBED_ID}${QUERY.get("n") ? "&n=" + encodeURIComponent(QUERY.get("n")) : ""}`); return; }
  if (EMBED) {
    document.documentElement.classList.add("embed");
    try { window.webkit.messageHandlers.device.postMessage({ op: "size", w: 0, h: 0 }); } catch (e) { /* not in a host's window */ }
  }

  // ---- status: Pung, Live, the devices ------------------------------------------
  // A device the governor makes wait (devices.go, heldBack). Said here, plainly: a device that is silent
  // in the Set with nothing saying why is a riddle (the owner, 2026-12-08: "just to be transparent").
  let govSaid = "";
  function govWaits(list, where) {
    const box = $("gov-waits");
    if (!box) return;
    const key = JSON.stringify(list.map((w) => [w.name, w.why]));
    if (key === govSaid) return;
    govSaid = key;
    box.hidden = !list.length;
    if (!list.length) { box.innerHTML = ""; return; }
    const names = list.map((w) => `<b>${esc(w.name)}</b>`);
    const who = names.length > 1 ? names.slice(0, -1).join(", ") + " and " + names[names.length - 1] : names[0];
    box.innerHTML = `<div>${who} ${list.length > 1 ? "are" : "is"} waiting, silent, and ${list.length > 1 ? "start" : "starts"} by ${list.length > 1 ? "themselves" : "itself"}.<br>
      <span class="sub">Pung's governor starts an emulator only while ${where ? "this " + esc(where) : "the machine"} has the room to play it cleanly, so that what already sounds keeps sounding without gaps.
      ${esc(list[0].why.charAt(0).toUpperCase() + list[0].why.slice(1))}.</span></div>`;
  }

  // ---- a Move's Set open in Live (moveinlive.go): what Pung did with its Schwung slots, or what it needs --------
  let mvsSaid = "", mvsHidden = "";
  function mvsList(xs) {
    if (!xs || !xs.length) return "";
    const b = xs.map((x) => `<b>${esc(x)}</b>`);
    return b.length > 1 ? b.slice(0, -1).join(", ") + " and " + b[b.length - 1] : b[0];
  }
  async function refreshMoveSet() {
    const box = $("move-set");
    if (!box || document.hidden || document.body.dataset.view !== "devices") return;
    let r;
    try { r = await api("/api/movesets"); } catch (e) { return; }
    const st = (r && r.live) || { state: "none" };
    const key = JSON.stringify([st.state, st.id, st.set, st.bring && [st.bring.done, st.bring.total, st.bring.step], st.left, st.why]);
    if (key === mvsSaid) return;
    mvsSaid = key;
    const shown = st.state !== "none" && st.state !== "not_here" && mvsHidden !== st.id + "|" + st.set + "|" + st.state;
    box.hidden = !shown;
    if (!shown) { box.innerHTML = ""; return; }
    const set = `<b>${esc(st.move || st.set)}</b>`;
    const left = (st.left && st.left.length) ? `<br><span class="sub">Not brought: ${st.left.map(esc).join("; ")}.</span>` : "";
    // how the slots came, on a computer (the owner, 2026-12-09: "transparency is key"): as faceplates, Pung's screen
    // in Live's chain (Max for Live), or as plugins, with why
    const mvsHow = (b) => {
      if (!MAC || !b || !(b.faces || b.plugins)) return "";
      if (!b.plugins) return `<br><span class="sub">As faceplates: each shows Pung's screen in Live's device chain (Max for Live).</span>`;
      const why = b.face_why === "nomax" ? "As plugins, because Max for Live does not run in this Live (Lite, Intro and Standard have none)"
        : b.face_why === "none" ? "As plugins" : "Some as faceplates, the others as plugins";
      return `<br><span class="sub">${why}: each plugin shows Pung's screen in its own window (the wrench in its title bar).${b.face_why === "none" ? " With Max for Live (Live Suite) they come as faceplates in the device chain." : ""}</span>`;
    };
    const btn = (label, id) => `<button type="button" class="btn" data-mvs="${esc(id)}" data-needs="live">${esc(label)}</button>`;
    let html = "", cls = "", act = "";
    switch (st.state) {
      case "recognized":
      case "completing": {
        const b = st.bring || {};
        cls = "busy";
        html = `${set} from your Move is open in Live. Pung is putting its Schwung slots on tracks of their own${b.total ? ` (${b.done} of ${b.total}${b.step ? ": " + esc(b.step) : ""})` : ""}.`;
        break;
      }
      case "completed":
        cls = "ok";
        left += mvsHow(st.bring);
        html = st.mode === "replace"
          ? `${set} from your Move: its Schwung slots are in Live, ${mvsList(st.slots)}.<br><span class="sub">Each is in place of the Move's own instrument on the track that played it, as your Move is set to (its Setup). A slot that could not be put there has a track of its own.</span>${left}`
          : `${set} from your Move: its Schwung slots are in Live, ${mvsList(st.slots)}.<br><span class="sub">Each is on a track of its own and takes its notes from the Move's track that played it (input set, monitoring In). To take one out again, delete its track in Live.</span>${left}`;
        act = (st.left && st.left.length ? btn("Try again", st.id) + " " : "") + `<button type="button" class="btn" data-mvs-hide="1">OK</button>`;
        break;
      case "installing":
        cls = "busy";
        html = `${set} from your Move is open in Live. Its slots need an instrument this ${WHAT} does not have yet: Pung is ${esc(st.why || "installing it")}.`;
        break;
      case "restart":
        html = `${set} from your Move: ${mvsList(st.got)} ${st.got && st.got.length > 1 ? "are" : "is"} here for its slots now.<br><span class="sub">${esc(st.why || "")}.</span>`;
        act = MAC ? "" : `<button type="button" class="btn" data-mvs-restart="1" data-needs="live">Restart Live</button>`; // (a computer's Live is the player's to start)
        break;
      case "waits":
        cls = "busy";
        html = `${set} from your Move is open in Live. Its Schwung slots come as soon as Live is free.<br><span class="sub">${esc(st.why || "")}.</span>`;
        break;
      case "ask":
        html = `${set} from your Move is open in Live. Bring its Schwung slots now?<br><span class="sub">It was opened a while ago, so Pung asks before it adds anything to a Set you may be working in.</span>`;
        act = btn("Bring its slots", st.id);
        break;
      case "firmware":
        cls = "bad";
        html = `${set} from your Move: its instruments are here, one without its firmware.<br><span class="sub">${esc(st.why || "")}.</span>`;
        break;
      case "needs_live":
        html = `${set} from your Move is open in Live, without what Schwung played on it.<br><span class="sub">${esc(st.why || "Live does not answer Pung yet.")}</span>`;
        act = btn("Bring its slots", st.id);
        break;
      case "choose":
        html = `This Set is like more than one of your Move Sets. Which is it?<br><span class="sub">Pung brings that one's Schwung slots onto tracks of their own.</span>`;
        act = (st.choices || []).map((c) => btn(c.name, c.id)).join(" ");
        break;
      case "off":
        html = `${set} from your Move is open in Live. Pung brings its Schwung slots when you press (Setup: <a href="#setup" data-goto="setup">A Move's Set in Live</a>).`;
        act = btn("Bring its slots", st.id);
        break;
      case "failed":
        cls = "bad";
        html = `${set}'s Schwung slots did not come into Live.<br><span class="sub">${esc(st.why || "")}</span>${left}`;
        act = btn("Try again", st.id);
        break;
      default:
        box.hidden = true; return;
    }
    box.className = "mod-banner move-set not-move" + (cls ? " " + cls : "");
    box.innerHTML = `<div>${html}</div><div class="acts">${act}</div>`;
    box.querySelectorAll("[data-mvs]").forEach((b) => (b.onclick = async () => {
      b.disabled = true;
      let res = { ok: false };
      try { res = await post("/api/movesets/complete", { id: b.dataset.mvs }); } catch (e) { /* said below */ }
      if (!res.ok) toast(res.error || "Pung could not start that.", true);
      mvsSaid = ""; refreshMoveSet();
    }));
    const rs = box.querySelector("[data-mvs-restart]");
    if (rs) rs.onclick = async () => {
      rs.disabled = true;
      let res = { ok: false };
      try { res = await post("/api/catalog/apply", {}); } catch (e) { /* said below */ }
      if (!res.ok && res.unsaved) {
        const go = window.PungConfirm ? await PungConfirm(res.error, "Restart anyway", true) : confirm(res.error);
        if (go) { try { res = await post("/api/catalog/apply", { force: true }); } catch (e) { /* said below */ } }
        else { rs.disabled = false; return; }
      }
      toast(res.ok ? "Pung and Live start again; your Set is saved first." : (res.error || "Live could not be restarted."), !res.ok);
    };
    const hide = box.querySelector("[data-mvs-hide]");
    if (hide) hide.onclick = () => { mvsHidden = st.id + "|" + st.set + "|" + st.state; box.hidden = true; };
  }

  async function refreshStatus() {
    let st;
    try { st = await api("/api/status"); } catch (e) {
      $("health").innerHTML = `<span class="row"><i class="led bad"></i>Pung is not answering</span>`;
      // twice in a row: one missed answer is a restart passing by, not an outage
      state.missed = (state.missed || 0) + 1;
      if (state.missed >= 2) { $("offline").hidden = false; document.body.classList.add("down"); }
      return;
    }
    state.missed = 0;
    $("offline").hidden = true; document.body.classList.remove("down");
    state.status = st;
    // a newer release (newest.go): said beside the version, with the way to the Pung Installer on pung.live
    const rv = $("rail-version");
    if (st.newest) rv.innerHTML = `v${esc(st.version)} · <a href="https://pung.live/install.html" target="_blank" rel="noopener" title="Pung ${esc(st.newest)} is out. The Pung Installer updates this ${WHAT}; your instruments, presets and settings stay.">${esc(st.newest)} is out ↗</a>`;
    else if (st.newest_unasked && st.version) rv.innerHTML = `v${esc(st.version)} · <a href="#setup" class="ver-quiet" title="“Only the instruments that came with this Pung” is on (Setup): Pung asks pung.live nothing, so it does not see a newer Pung either. Switch it off to be told.">not looking for updates</a>`;
    else rv.textContent = st.version ? "v" + st.version : "";
    let dv = { devices: [], selected: -1 };
    try { dv = await api("/api/pung-devices"); } catch (e) { /* an older Pung */ }
    state.devices = dv.devices || [];
    govWaits(dv.waiting || [], dv.deployment || "");
    const n = state.devices.length;
    const e = st.engine || {};
    const load = e.budget_us ? Math.round((e.avg_us / e.budget_us) * 100) : 0;
    $("health").innerHTML =
      `<span class="row"><i class="led on"></i>${ON === "move" ? "Pung Sync running" : "Pung running"}</span>` +
      (() => { if (ON === "android") return ""; // (no Live there: the app is the Rack)
        const k = ON === "move" ? (window.PungLiveCount || 0) : n; // (a Move: Schwung's slots, movelive.js)
        return `<span class="row"><i class="led ${k ? "on" : ""}"></i>${k ? k + " device" + (k > 1 ? "s" : "") + " in Live" : "No device in Live"}</span>`; })() +
      (load ? `<span class="row"><i class="led ${load > 80 ? "warn" : "on"}"></i>Engine ${load}%</span>` : "");
    // the section is called Live everywhere, and a green dot says something
    // is in it: Live is what is live in the host, whichever host it is (the
    // owner, 2026-12-08: "we should call it live everywhere", "live is a
    // synonym what's live in the daw (regardless which daw)"; on a Move it is
    // Schwung's Set, movelive.js). `host` stays for a word of another kind.
    const host = st.host || "Live";
    $("view-devices-lb").textContent = host;
    // the section is named after the host as well: "Instruments in your
    // Live stack" - a stack being what one project uses of Pung
    const eye = $("dev-eyebrow"), h = $("dev-h");
    if (eye) { eye.dataset.name = host; numberViews(); }
    if (h) h.textContent = `Instruments in your ${host} stack`;
    const led = $("view-devices-led");
    // (a Move: what is live is Schwung's Set, counted by movelive.js from Schwung's own files)
    const live = ON === "move" ? (window.PungLiveCount || 0) : n;
    led.className = "led" + (live ? " on" : "");
    led.title = ON === "move" ? (live ? `${live} device${live > 1 ? "s" : ""} live in Schwung` : "Nothing live in Schwung's slots")
      : n ? `${n} Pung device${n > 1 ? "s" : ""} in ${host}` : `No Pung device in ${host}`;
    $("view-devices-says").textContent = led.title; // (said, for a reader that does not see a dot)
    renderSystem(st);
    showVst3(st);
    let want = state.dev;
    if (EMBED_ID) {
      // a device's own window in its host: this one device, whichever Live has selected
      try {
        const mine = ((await api("/api/devices")).devices || []).find((x) => String(x.id) === EMBED_ID);
        if (mine && mine.n !== undefined) want = mine.n;
      } catch (e) { /* the list as it is */ }
    } else if (state.follow && dv.selected >= 0) want = dv.selected;
    if (!state.devices.some((d) => d.n === want)) want = n ? state.devices[0].n : -1;
    if (want !== state.dev) selectDevice(want);
    renderRack();
    $("no-devices").hidden = n > 0;
    $("unit").hidden = n === 0;
    if (!n) window.dispatchEvent(new CustomEvent("pung:device", { detail: { n: -1, mode: "devices" } }));
  }

  // Live's VST3 scanning off: Live loads no Pung device (vst3scan.go). The
  // switch is push-manager's; Pung saves the Set first and answers Live's
  // question after the restart.
  let vst3Busy = false;
  function showVst3(st) {
    const el = $("vst3-off");
    if (!el) return;
    const v = st.vst3 || {};
    el.hidden = st.vst3_scan !== "off" && !vst3Busy && !v.busy;
    const b = $("vst3-on"), say = $("vst3-say");
    if (v.busy || vst3Busy) {
      el.className = "mod-banner vst3-off on-push busy";
      b.disabled = true;
      b.textContent = "Live is restarting…";
    } else {
      el.className = "mod-banner vst3-off on-push";
      b.disabled = false;
      b.textContent = "Turn on VST3 scanning (Live restarts)";
      if (v.error) say.textContent = "It did not come on: " + v.error;
    }
  }
  async function vst3On() {
    if (!confirm("Turn on VST3 scanning? Your Set is saved first; then the Push's software and Live restart and Live reopens the Set. It takes about a minute.")) return;
    vst3Busy = true;
    showVst3(state.status || {});
    try { await post("/api/push/vst3", {}); } catch (e) { vst3Busy = false; alert("Pung could not ask for it: " + e.message); }
    // follow it until push-manager and Live are through
    const look = async () => {
      let v = {};
      try { v = await api("/api/push/vst3"); } catch (e) { /* Pung busy: look again */ }
      if (v.busy !== false) { setTimeout(look, 2000); return; }
      vst3Busy = false;
      showVst3(Object.assign({}, state.status || {}, { vst3_scan: v.state, vst3: v }));
    };
    setTimeout(look, 2000);
  }
  if ($("vst3-on")) $("vst3-on").onclick = vst3On;

  let sysAddrs = null; // the deployment's addresses on its networks (/api/system), read once
  function renderSystem(st) {
    const el = $("sys-facts");
    if (!el) return;
    if (sysAddrs === null) {
      sysAddrs = [];
      api("/api/system").then((s) => { sysAddrs = (s && s.addresses) || []; if (sysAddrs.length) renderSystem(st); }).catch(() => {});
    }
    const e = st.engine || {};
    const rows = ON === "move"
      // a Move: Pung Sync plays nothing, so no devices and no audio of its own to name
      ? [["Version", st.version || "?"], ["Plays the instruments", "Schwung"], ["Web page", location.host]]
      : [
          ["Version", st.version || "?"],
          [ON === "android" ? "Devices in the Rack" : "Devices in Live", String(state.devices.length)],
          ["Audio", e.rate ? `${e.rate} Hz, ${e.period} frames a block` : "?"],
          ["Web page", location.host],
        ];
    // the address a player types elsewhere (pung.live's Connect, another computer): read here, not off a router
    if (sysAddrs && sysAddrs.length) rows.push(["Address", sysAddrs.map((a) => `${a}:${location.port || 80}`).join(" · ")]);
    if (rackWork) rows.push(["The Rack's sound", rackWork]);
    el.innerHTML = rows.map(([k, v]) => `<dt>${esc(k)}</dt><dd>${esc(v)}</dd>`).join("");
  }
  // how the Rack's sound keeps up, while Setup is looked at: how much of each block's time it takes, and the blocks that were
  // heard as a gap (too slow, or an instrument not got in time) since Pung started
  let rackWork = "";
  setInterval(async () => {
    const el = $("sys-facts");
    if (!el || !el.offsetParent || document.hidden || ON === "move") return;
    try {
      const l = (await api("/api/rack")).load, pc = (x) => Math.round(x * 100) + " %", gaps = l ? l.over + l.skipped + l.late : 0;
      const s = l && l.blocks ? `${pc(l.share)} of its time now, ${pc(l.top)} at most. ${gaps ? `${gaps} gap${gaps === 1 ? "" : "s"}: ${l.over} too slow, ${l.skipped} waited in vain, ${l.late} overlapped` : "No gaps"} since Pung started` : "";
      if (s !== rackWork) { rackWork = s; renderSystem(state.status || {}); }
    } catch (e) { /* no Rack here */ }
  }, 1500);

  // ---- the rack: one unit per device ----------------------------------------------
  let rackSig = "";
  function renderRack() {
    const nav = $("slots");
    const sig = JSON.stringify(state.devices.map((d) => [d.n, d.name, d.track, d.origin, d.selected, d.n === state.dev]));
    if (sig !== rackSig) {
      rackSig = sig;
      nav.innerHTML = "";
      state.devices.forEach((d) => {
        const b = document.createElement("button");
        b.type = "button";
        b.className = "dev";
        b.dataset.n = d.n;
        b.dataset.name = d.name;
        b.setAttribute("aria-current", d.n === state.dev ? "true" : "false");
        const own = d.origin === "pung";   // (only Pung's own are marked: modules.js, native)
        b.innerHTML = `<span class="meter" aria-hidden="true">${"<i></i>".repeat(6)}</span>` +
          `<span class="nm">${esc(d.name)}</span>` +
          `<span class="sub">${own ? `<i class="dot pung" title="Pung native"></i>` : ""}<span class="where">${esc(d.track || KIND[d.kind] || "")}</span>` +
          (d.selected ? `<span class="sel" title="Selected in Live">● Live</span>` : "") +
          `<span class="rest" title="At rest: silent, and taking no processor until its next note or knob" hidden>Resting</span></span>`;
        b.setAttribute("aria-label", `${d.name}${own ? ", Pung native" : ""}${d.track ? ", on " + d.track : ""}${d.selected ? ", selected in Live" : ""}`);
        b.onclick = () => { setFollow(false); selectDevice(d.n); renderRack(); };
        nav.appendChild(b);
      });
    }
    // the meters: how loud each device is now
    state.devices.forEach((d) => {
      const b = nav.querySelector(`.dev[data-n="${d.n}"]`);
      if (!b) return;
      const lit = Math.max(0, Math.min(6, Math.round(((d.peak_db ?? -120) + 48) / 8)));
      b.querySelectorAll(".meter i").forEach((seg, i) => seg.classList.toggle("on", i < lit));
      const rest = b.querySelector(".rest");
      if (rest) rest.hidden = !d.resting;
    });
  }

  function setFollow(on) {
    state.follow = on;
    $("follow-live").checked = on;
  }

  function selectDevice(n) {
    const d = state.devices.find((x) => x.n === n);
    state.dev = n;
    state.base = `/api/devices/${n}`;
    state.comp = d ? d.component : "synth";
    closeDrawer();
    // the sound browser (sounds.js) follows the device shown
    window.dispatchEvent(new CustomEvent("pung:device", { detail: { n, mode: "devices", name: d ? d.name : "" } }));
    if (n >= 0) loadPanel();
  }

  // ---- the sound, live: one stream per open panel (GET <base>/live) ----------------
  // Frames arrive about 30 times a second while the sound moves and now and
  // then while it rests; the server drops a frame the page is too slow for.
  // Only the pictures of the compartment shown are asked for, only while the
  // page is visible; a module's own page gets each frame as {type:"live"}.
  let liveES = null, liveURL = "";
  function liveConnect() {
    const info = state.info || {};
    let url = "";
    if (!document.hidden && info.module && state.base && document.body.dataset.view === "devices") {
      const pics = {};
      Object.entries(state.pics || {}).forEach(([k, p]) => {
        if (!p.section || !state.enabled || state.enabled.has(p.section)) pics[k] = { kind: p.kind, keys: p.keys };
      });
      const keys = frame ? [...new Set((state.comps || []).flatMap((c) => c.live_keys || []))] : [];
      // always: a module's modulation moves its sliders (frame.mod, livemod.go)
      {
        url = `${state.base}/live?comp=${encodeURIComponent(state.comp)}&pics=${encodeURIComponent(JSON.stringify(pics))}&keys=${encodeURIComponent(keys.join(","))}`;
      }
    }
    if (url === liveURL && liveES) return;
    if (liveES) { liveES.close(); liveES = null; }
    liveURL = url;
    if (!url) return;
    liveES = new EventSource(url);
    liveES.onmessage = (e) => {
      let f;
      try { f = JSON.parse(e.data); } catch (err) { return; }
      if (window.PungVisuals) PungVisuals.live(f);
      showMod(f.mod || {});
      if (frame && frameSubscribed) toFrame({ type: "live", frame: f });
    };
  }
  // where the module's modulation has each slider now: a dot on its track
  // in the modulation colour (UX-GUIDELINES.md, Live pictures, Modulation)
  let modShown = new Set();
  // numberViews: the sections are numbered in the order they are SHOWN. The
  // Rack is there only where this deployment has an audio device of its own
  // (rack.js), and a number that skipped from 01 to 03 would be the page
  // telling the player something is missing.
  function numberViews() {
    let n = 0;
    document.querySelectorAll(".views button[data-view]").forEach((b) => {
      if (b.hidden || getComputedStyle(b).display === "none") return; // (a section this kind has not: a Move's Live)
      n++;
      const head = document.querySelector(`[data-view-of="${b.dataset.view}"] .kicker[data-num], #${b.dataset.view}-view .kicker[data-num]`);
      if (!head) return;
      const name = head.dataset.name || head.dataset.num || head.textContent.replace(/^\d+\s*\/\s*/, "").trim();
      head.dataset.num = name;
      head.textContent = String(n).padStart(2, "0") + " / " + name;
    });
  }
  window.PungNumberViews = numberViews;

  function showMod(mod) {
    const now = new Set();
    Object.entries(mod).forEach(([k, raw]) => {
      const el = document.querySelector(`.ctl[data-kind="range"][data-key="${CSS.escape(k)}"]`);
      const r = el && el.querySelector("input[type=range]");
      if (!r) return;
      const min = +r.min, max = +r.max, v = +raw;
      if (!(max > min) || isNaN(v)) return;
      const at = Math.max(0, Math.min(1, (v - min) / (max - min)));
      el.style.setProperty("--mod", String(at));
      el.classList.add("modulated");
      now.add(el);
    });
    modShown.forEach((el) => { if (!now.has(el)) el.classList.remove("modulated"); });
    modShown = now;
  }
  document.addEventListener("visibilitychange", liveConnect);
  window.addEventListener("pung:view", liveConnect);

  // ---- the unit ----------------------------------------------------------------------
  // loadPanel: only the newest call draws. Two in flight (a device change and
  // the status poll) each cleared the panel, waited, then appended: the page
  // showed the module twice.
  let panelGen = 0;
  async function loadPanel() {
    state.pics = {};
    liveConnect(); // the last panel's stream ends
    const gen = ++panelGen;
    let r;
    try { r = await api(`${state.base}/component/${state.comp}`); } catch (e) { return; }
    if (gen !== panelGen) return;
    const info = (state.info = r.info || {});
    state.values = info.values || {};
    state.host = info.host || {}; // the controls the host knows as parameters, by key (hostSet)
    state.meta = {};
    const d = state.devices.find((x) => x.n === state.dev) || {};
    const own = d.origin === "pung";
    const at = state.devices.findIndex((x) => x.n === state.dev);
    $("unit-kicker").textContent = `Device ${String(at + 1).padStart(2, "0")} · ${KIND[d.kind] || KIND[info.type] || "Device"}${d.track ? " · " + d.track : ""}`;
    $("panel-title").textContent = info.module ? `${info.name || info.module}` : "Empty";
    $("unit-meta").innerHTML = info.module
      ? (own ? `<span class="origin pung" title="Written for Pung alone">Pung native</span>` : "") +
        (d.surface_app ? `<span class="surface-kind${d.surface_app_installed ? "" : " missing"}" title="${d.surface_app_installed ? "On the Push, opening this device hands the screen, pads and buttons to the " + esc(d.surface_app) + " app" : "Its surface on the Push is the " + esc(d.surface_app) + " app, which is not installed: Pung's own view opens"}">Takeover</span>` : "") +
        `<span>${esc(info.module)}${d.version ? " · v" + esc(String(d.version).replace(/^v/, "")) : ""}</span>` +
        (window.PungCredits ? PungCredits.of(info.module, "unit-by") : d.author ? `<span>${esc(d.author)}</span>` : "") +
        (/^https:\/\//.test(d.manual || "") ? `<a href="${esc(d.manual)}" target="_blank" rel="noopener">Manual</a>` : "")
      : "";
    const body = $("panel-body");
    body.innerHTML = "";
    frame = null; frameComp = null; frameSubscribed = false;
    if (!info.module) {
      body.innerHTML = `<div class="bank"><div class="empty">This device holds no instrument.</div></div>`;
      return;
    }
    state.comps = null; state.shown = "";
    try {
      const c = await api(`${state.base}/compartments`);
      if (gen !== panelGen) return;
      state.comps = c.compartments || []; state.shown = c.shown || "";
    } catch (e) { state.comps = null; }
    if (gen !== panelGen) return;
    body.innerHTML = ""; // a call that started earlier may have drawn meanwhile
    if (state.comps && state.comps.length > 1) body.appendChild(compartmentTabs());
    else loadEnabled();
    if (info.web_ui) {
      // the module's own page, unmodified, in a sandbox
      frame = document.createElement("iframe");
      frame.className = "frame";
      frame.setAttribute("sandbox", "allow-scripts allow-forms");
      frame.title = `${info.name} panel`;
      frame.src = `/modules/${encodeURIComponent(info.module)}/web_ui.html?component=${encodeURIComponent(state.comp)}`;
      frameComp = state.comp;
      body.appendChild(frame);
      frame.addEventListener("load", applyEnabled); // the page is told which are on
    } else {
      body.appendChild(buildControls(info));
    }
    applyEnabled();
    markShown();
    liveConnect();
  }

  // banks from ui_hierarchy, else the chain_params order (a module with no compartments)
  function banksOf(info) {
    const cp = info.chain_params || [];
    const byKey = Object.fromEntries(cp.map((p) => [p.key, p]));
    const levels = info.hierarchy && info.hierarchy.levels;
    const banks = [];
    const keysOf = (l) => (l.knobs || l.params || []).map((x) => (typeof x === "string" ? x : x && x.key)).filter(Boolean);
    if (levels && levels.root) {
      const root = levels.root;
      if (root.knobs) banks.push({ name: "Main", keys: keysOf({ knobs: root.knobs }) });
      (root.params || []).forEach((x) => {
        if (x && x.level && levels[x.level]) banks.push({ name: x.label || x.level, keys: keysOf(levels[x.level]) });
      });
    }
    const seen = new Set(banks.flatMap((b) => b.keys));
    const rest = cp.map((p) => p.key).filter((k) => !seen.has(k));
    if (rest.length) banks.push({ name: banks.length ? "More" : "Parameters", keys: rest });
    return { banks, byKey };
  }

  // ---- compartments: one screen on the Push = one tab here ------------------------
  // A tab shows its compartment alone, as the Push shows one screen at a
  // time, and turns the Push to it (when the Push shows this device). "All"
  // lays every compartment out in one long page. The choice is remembered
  // per module, in this browser. A lit square marks the tab the Push shows.
  // The module's own page is told which are on ({type:"compartments"}).
  const compKey = () => `pung.comps.${(state.info && state.info.module) || ""}`;
  function loadEnabled() {
    const all = (state.comps || []).map((c) => c.id);
    let ids = null;
    try { ids = JSON.parse(localStorage.getItem(compKey()) || "null"); } catch (e) { /* none kept */ }
    ids = Array.isArray(ids) ? ids.filter((i) => all.includes(i)) : null;
    if (!ids || !ids.length) ids = all.length > 1 ? [all.includes(state.shown) ? state.shown : all[0]] : all;
    if (ids.length !== 1 && ids.length !== all.length) ids = [ids[0]]; // one, or all
    state.enabled = new Set(ids);
  }
  function saveEnabled() {
    try { localStorage.setItem(compKey(), JSON.stringify([...state.enabled])); } catch (e) { /* kept for this visit only */ }
  }
  function compartmentTabs() {
    loadEnabled();
    const nav = document.createElement("nav");
    nav.className = "compartments";
    nav.setAttribute("aria-label", "Compartments: the device's screens");
    state.comps.forEach((c, i) => {
      const b = document.createElement("button");
      b.type = "button";
      b.dataset.compartment = c.id;
      b.innerHTML = `<span class="ix">${String(i + 1).padStart(2, "0")}</span><span>${esc(c.label)}</span>` +
        (c.custom ? `<i class="scr" title="Has its own screen${MAC ? "" : " on the Push"}"></i>` : "") + `<i class="onpush" aria-hidden="true"></i>`;
      b.onclick = () => setEnabled([c.id], true);
      nav.appendChild(b);
    });
    const all = document.createElement("button");
    all.type = "button";
    all.className = "all";
    all.textContent = "All";
    all.title = "Every compartment on one page";
    all.onclick = () => setEnabled(state.comps.map((c) => c.id), true);
    nav.appendChild(all);
    return nav;
  }
  function setEnabled(ids, fromHere) {
    state.enabled = new Set(ids);
    saveEnabled();
    applyEnabled();
    if (state.enabled.size === 1) {
      const id = ids[0];
      if (fromHere) {
        // chosen here: the Push turns to it, when it shows this device
        post(`${state.base}/compartment`, { id }).then((r) => {
          if (r && r.ok && r.shown) { state.shown = id; markShown(); }
        }).catch(() => {});
      }
      showHere(id);
    }
  }
  function applyEnabled() {
    if (!state.comps || !state.enabled) return;
    const allOn = state.enabled.size === state.comps.length && state.comps.length > 1;
    document.querySelectorAll(".compartments button[data-compartment]").forEach((b) =>
      b.setAttribute("aria-pressed", !allOn && state.enabled.has(b.dataset.compartment) ? "true" : "false"));
    const allBtn = document.querySelector(".compartments .all");
    if (allBtn) allBtn.setAttribute("aria-pressed", allOn ? "true" : "false");
    // a section without a compartment ("More") only with every one on
    document.querySelectorAll(".bank").forEach((sec) => {
      const id = sec.dataset.compartment;
      sec.hidden = id ? !state.enabled.has(id) : !(allOn || state.comps.length <= 1);
    });
    if (frame) toFrame({ type: "compartments", enabled: [...state.enabled] });
    liveConnect();
    if (window.PungVisuals) PungVisuals.redrawAll();
    refreshScreens();
  }
  // showOnPush: the Push turns to a compartment (when it shows this device)
  async function showOnPush(id) {
    showHere(id);
    if (MAC) return; // (no Push here: a device's own window in Live is its screen)
    let r = null;
    try { r = await post(`${state.base}/compartment`, { id }); } catch (e) { /* said below */ }
    const c = (state.comps || []).find((x) => x.id === id);
    if (r && r.ok && r.shown) { state.shown = id; markShown(); toast(`The Push shows ${c ? c.label : "it"} now.`); }
    else if (r && r.ok) toast(`The Push is not showing this device in the Pung view. Open it there, and it turns to ${c ? c.label : "this screen"}.`);
    else toast("Pung did not answer.", true);
  }
  function showHere(id) {
    const comp = (state.comps || []).find((x) => x.id === id);
    if (frame && comp) toFrame({ type: "compartment", id: comp.id, label: comp.label, keys: comp.keys });
    const tab = document.querySelector(`.compartments button[data-compartment="${CSS.escape(id)}"]`);
    if (tab && tab.scrollIntoView) tab.scrollIntoView({ block: "nearest", inline: "nearest" });
  }
  function markShown() {
    document.querySelectorAll("[data-compartment]").forEach((el) => {
      const on = el.dataset.compartment === state.shown;
      el.classList.toggle("shown", on);
      if (el.tagName === "BUTTON" && el.parentElement.classList.contains("compartments")) el.title = on ? "On the Push now" : "";
    });
  }
  // the Push turned to another compartment: the page follows it (one tab at
  // a time), and tells the module's own page ({type:"compartment"})
  async function refreshCompartment() {
    if (!state.comps || document.hidden || document.body.dataset.view !== "devices") return;
    let c;
    try { c = await api(`${state.base}/compartments`); } catch (e) { return; }
    // the Push shows no compartment of this device (another device is on
    // it): the page keeps the one chosen here
    if ((c.shown || "") === state.shown) return;
    state.shown = c.shown || "";
    markShown();
    if (!c.shown) return; // the Push shows something else now: the page stays where it is
    if (state.enabled && state.enabled.size === 1 && !state.enabled.has(c.shown) && !document.querySelector("#panel-body :focus")) setEnabled([c.shown], false);
    else showHere(state.shown);
  }

  // ---- a compartment: its screen, and its controls by encoder page ------------------
  function buildControls(info) {
    const wrap = document.createElement("div");
    let { banks, byKey } = banksOf(info);
    if (state.comps && state.comps.length) {
      // the module's compartments, as the Push shows them
      banks = state.comps.map((c) => ({ name: c.label, keys: c.keys, id: c.id, custom: c.custom, takeover: c.takeover, pages: c.pages }));
      const seen = new Set(banks.flatMap((b) => b.keys));
      const rest = (info.chain_params || []).map((p) => p.key).filter((k) => !seen.has(k));
      if (rest.length) banks.push({ name: "More", keys: rest });
    }
    if (!banks.length) {
      wrap.innerHTML = `<div class="bank"><div class="empty">This instrument publishes no parameters.</div></div>`;
      return wrap;
    }
    state.pics = {};
    banks.forEach((b, bi) => {
      const sec = document.createElement("section");
      sec.className = "bank";
      if (b.id) sec.dataset.compartment = b.id;
      const head = document.createElement("div");
      head.className = "bank-head";
      head.innerHTML = `<span class="ix">${String(bi + 1).padStart(2, "0")}</span><h3>${esc(b.name)}</h3>` +
        (b.takeover ? `<span class="chip" title="${MAC ? "This screen is the device's front panel: its window in Live opens on it" : "On the Push this screen is the device's front panel: it fills the whole display"}">Front panel</span>` :
         b.custom ? `<span class="chip" title="This compartment has its own screen${MAC ? "" : " on the Push"}">Own screen</span>` : "") +
        `<span class="chip live">On the Push now</span>`;
      if (b.id && !MAC) {
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "btn small";
        btn.textContent = "Show on Push";
        btn.onclick = () => showOnPush(b.id);
        head.appendChild(btn);
      }
      sec.appendChild(head);
      // a compartment with its own screen on the Push: the same screen here,
      // drawn by the same code from this device's values (UX-GUIDELINES 1.2)
      if (b.id && b.custom) sec.appendChild(screenBox(b, -1));
      // the encoder pages, eight controls to a row, in the Push's order
      let pages = (b.pages && b.pages.length) ? b.pages.map((p) => ({ label: p.label, keys: p.keys || [], screen: !!p.screen })) : [];
      if (!pages.length) for (let i = 0; i < b.keys.length; i += 8) pages.push({ label: "", keys: b.keys.slice(i, i + 8) });
      const named = pages.length > 1;
      pages.forEach((pg, pi) => {
        const keys = pg.keys.filter((k) => byKey[k]);
        if (!keys.length) return;
        const pe = document.createElement("div");
        pe.className = "page";
        if (named) pe.innerHTML = `<p class="pg-label">${esc(pg.label || "Page " + (pi + 1))}</p>`;
        // a page with a screen of its own on the Push (Nodal Red's Morph): that screen
        if (b.id && pg.screen) pe.appendChild(screenBox(b, pi));
        const grid = document.createElement("div");
        grid.className = "grid";
        // an envelope among the keys is drawn over its own controls, as on
        // the Push (visuals.js); the rest are plain controls, in order. A
        // compartment with its own screen keeps that screen as its picture.
        const groups = window.PungVisuals && !b.custom && !pg.screen ? PungVisuals.pictureGroups(keys) : [];
        let cells = 0;
        for (let i = 0; i < keys.length; i++) {
          const g = groups.find((x) => x.start === i);
          if (!g) { grid.appendChild(control(byKey[keys[i]])); cells++; continue; }
          // its live state comes over the page's stream (liveConnect), under this key
          const key = `w/${bi}/${pi}/${g.kind}/${g.start}`;
          state.pics[key] = { kind: g.kind, keys: g.keys, section: b.id || "" };
          grid.appendChild(envelopeCard(g, keys.slice(g.start, g.end), byKey, key));
          cells += g.end - g.start;
          i = g.end - 1;
        }
        // the row is filled to eight, so the hairlines close
        for (let i = cells % 8; i && i < 8; i++) { const f = document.createElement("div"); f.className = "ctl filler"; f.setAttribute("aria-hidden", "true"); grid.appendChild(f); }
        pe.appendChild(grid);
        sec.appendChild(pe);
      });
      wrap.appendChild(sec);
    });
    setTimeout(markShown, 0);
    return wrap;
  }

  function screenURL(id, page) { return `${state.base}/compartments/${encodeURIComponent(id)}/screen.png?t=${Date.now()}${page >= 0 ? "&page=" + page : ""}`; }
  // a screen of the Push, in its bezel; a press turns the Push to it
  function screenBox(b, page) {
    const box = document.createElement("button");
    box.type = "button";
    box.className = "screenwrap";
    box.title = MAC ? "" : "Show on the Push";
    box.setAttribute("aria-label", MAC ? `${b.name}, as the device's window shows it.` : `${b.name}, as the Push shows it. Press to show it on the Push.`);
    const img = document.createElement("img");
    img.className = "screen" + (b.takeover && page < 0 ? " takeover" : "");
    img.alt = "";
    img.dataset.compartment = b.id;
    img.dataset.page = page;
    img.src = screenURL(b.id, page);
    box.appendChild(img);
    box.onclick = () => showOnPush(b.id);
    return box;
  }
  // the screens follow the values; one request at a time per screen, and
  // only the screens in view
  function refreshScreens() {
    document.querySelectorAll("img.screen").forEach((img) => {
      if (img.dataset.loading || img.closest("[hidden]")) return;
      img.dataset.loading = "1";
      const next = new Image();
      next.onload = () => { img.src = next.src; delete img.dataset.loading; };
      next.onerror = () => { delete img.dataset.loading; };
      next.src = screenURL(img.dataset.compartment, +(img.dataset.page ?? -1));
    });
  }

  // a picture and its controls, one card spanning their columns
  function envelopeCard(g, keys, byKey, liveKey) {
    const card = document.createElement("div");
    card.className = "envcard";
    card.style.setProperty("--n", keys.length);
    const full = (k) => `${state.comp}:${k}`;
    const fig = PungVisuals.figure(g, {
      meta: (k) => byKey[k],
      value: (k) => state.values[full(k)],
      set: (k, v) => { setParam(full(k), v); syncControl(full(k), v, true); },
      label: (k) => `${(byKey[k] && (byKey[k].name || k)) || k} ${byKey[k] ? fmt(byKey[k], state.values[full(k)]) : ""}`,
      text: (k) => (byKey[k] ? fmt(byKey[k], state.values[full(k)]) : String(state.values[full(k)] ?? "")),
    });
    fig.key = liveKey;
    card.appendChild(fig.el);
    const row = document.createElement("div");
    row.className = "envrow";
    row.style.setProperty("--n", keys.length);
    keys.forEach((k) => {
      if (!byKey[k]) return;
      const c = control(byKey[k]);
      // the stage under the hand is the stage drawn hot, as an encoder's touch on the Push
      ["pointerenter", "focusin"].forEach((t) => c.addEventListener(t, () => fig.touch(k)));
      ["pointerleave", "focusout"].forEach((t) => c.addEventListener(t, () => fig.touch("")));
      row.appendChild(c);
    });
    card.appendChild(row);
    return card;
  }

  // ---- one control -------------------------------------------------------------------
  function fmt(p, v) {
    if (v === undefined || v === null) return "--";
    if (p.type === "enum") {
      const i = parseInt(v, 10);
      return !isNaN(i) && p.options && p.options[i] !== undefined && String(i) === String(v).trim() ? p.options[i] : v;
    }
    let f = parseFloat(v);
    if (isNaN(f)) return v;
    // the text the module gives every value of a number (OsTIrus: "-12.0 dB", "Saw>Pulse 40 %")
    if (Array.isArray(p.value_labels)) {
      const t = p.value_labels[Math.round(f - (p.min ?? 0))];
      if (t !== undefined) return t;
    }
    if (p.unit === "%" && p.max <= 1.0001) f *= 100;
    const s = p.type === "int" ? String(Math.round(f)) : Math.abs(f) >= 100 || p.unit === "%" ? f.toFixed(0) : f.toFixed(2);
    return s + (p.unit ? " " + p.unit : "");
  }
  // a value and its unit, the unit small
  function fmtHTML(p, v) {
    const t = String(fmt(p, v));
    if (p.unit && t.endsWith(" " + p.unit)) return `${esc(t.slice(0, -p.unit.length - 1))}<small>${esc(p.unit)}</small>`;
    return esc(t);
  }
  // an option's index, whether the module says 2 or "Saw"
  function enumIndex(p, v) {
    if (v === undefined || v === null) return -1;
    const s = String(v).trim();
    if (/^\d+$/.test(s)) return parseInt(s, 10);
    return (p.options || []).indexOf(v);
  }
  const isOnOff = (p) => p.options && p.options.length === 2 && /^off$/i.test(p.options[0]) && /^on$/i.test(p.options[1]);
  // a few short options are buttons; more, or longer ones, a list (a cell is an eighth of the row)
  const isShort = (p) => p.options && ((p.options.length <= 3 && p.options.join("").length <= 12) || (p.options.length === 4 && p.options.join("").length <= 8));
  // the fill of a slider: from the left, or from the middle for a value around zero
  function paintRange(r) {
    const min = +r.min, max = +r.max, v = +r.value;
    const at = max > min ? ((v - min) / (max - min)) * 100 : 0;
    if (min < 0 && max > 0) {
      const mid = ((0 - min) / (max - min)) * 100;
      r.style.setProperty("--f0", Math.min(at, mid) + "%");
      r.style.setProperty("--fw", Math.abs(at - mid) + "%");
    } else {
      r.style.setProperty("--f0", "0%");
      r.style.setProperty("--fw", at + "%");
    }
  }

  function control(p) {
    const key = `${state.comp}:${p.key}`;
    const d = document.createElement("div");
    d.className = "ctl";
    const id = "c_" + key.replace(/[^a-z0-9]/gi, "_");
    const v = state.values[key];
    const name = esc(p.name || p.key);
    if ((p.type === "filepath" || p.type === "file") && window.PungFiles) {
      // a file: its outline and name; a click opens the file browser (files.js)
      return PungFiles.control(p, key, v, state.base, (nv) => { state.values[key] = nv; refreshScreens(); });
    }
    d.dataset.key = key;
    d.title = p.name || p.key;
    state.meta[key] = p;
    if (p.type === "enum" && p.options && p.options.length) {
      const asIndex = () => { const cur = state.values[key]; return cur === undefined || /^\s*\d+\s*$/.test(cur); };
      const send = (i) => setParam(key, asIndex() ? String(i) : p.options[i]);
      const idx = enumIndex(p, v);
      if (isOnOff(p)) {
        d.dataset.kind = "toggle";
        d.innerHTML = `<span class="lbl" id="${id}_l">${name}</span>`;
        const b = document.createElement("button");
        b.type = "button";
        b.className = "tgl";
        b.setAttribute("aria-labelledby", `${id}_l`);
        const show = (on) => { b.setAttribute("aria-pressed", String(on)); b.innerHTML = `<i></i><span>${on ? "On" : "Off"}</span>`; };
        show(idx === 1);
        b.onclick = () => { const on = b.getAttribute("aria-pressed") !== "true"; show(on); send(on ? 1 : 0); };
        d.appendChild(b);
        d.showValue = (nv) => show(enumIndex(p, nv) === 1);
      } else if (isShort(p)) {
        d.dataset.kind = "opts";
        d.innerHTML = `<span class="lbl" id="${id}_l">${name}</span>`;
        const g = document.createElement("div");
        g.className = "opts";
        g.setAttribute("role", "group");
        g.setAttribute("aria-labelledby", `${id}_l`);
        const show = (i) => g.querySelectorAll("button").forEach((b, bi) => b.setAttribute("aria-pressed", String(bi === i)));
        p.options.forEach((o, i) => {
          const b = document.createElement("button");
          b.type = "button";
          b.textContent = o;
          b.title = o;
          b.onclick = () => { show(i); send(i); };
          g.appendChild(b);
        });
        show(idx);
        d.appendChild(g);
        d.showValue = (nv) => show(enumIndex(p, nv));
        // the module says which options can be chosen now ("1010"): the others are there, and not to press
        if (p.available_param) {
          d.dataset.avail = p.available_param;
          d.setAvail = (mask) => g.querySelectorAll("button").forEach((b, bi) => { b.disabled = mask[bi] === "0"; });
        }
      } else {
        d.dataset.kind = "select";
        d.innerHTML = `<label for="${id}">${name}</label>`;
        const s = document.createElement("select");
        s.id = id;
        p.options.forEach((o, i) => s.add(new Option(o, String(i))));
        if (idx >= 0) s.value = String(idx);
        s.onchange = () => send(parseInt(s.value, 10));
        d.appendChild(s);
        d.showValue = (nv) => { const i = enumIndex(p, nv); if (i >= 0) s.value = String(i); };
      }
      return d;
    }
    d.dataset.kind = "range";
    d.innerHTML = `<label for="${id}">${name}</label><output id="${id}_o" for="${id}">${fmtHTML(p, v)}</output>`;
    const r = document.createElement("input");
    r.type = "range";
    r.id = id;
    r.min = p.min ?? 0; r.max = p.max ?? 1;
    r.step = p.step || (p.type === "int" ? 1 : ((p.max ?? 1) - (p.min ?? 0)) / 200);
    if (v !== undefined) r.value = v;
    paintRange(r);
    const out = d.querySelector("output");
    r.oninput = () => { out.innerHTML = fmtHTML(p, r.value); paintRange(r); setParam(key, r.value); };
    // a double click puts a value around zero back to zero, as on a mixer
    if (+r.min < 0 && +r.max > 0) r.ondblclick = () => { r.value = 0; r.oninput(); };
    hostHold(r, key);
    d.appendChild(r);
    d.showValue = (nv) => { r.value = nv; out.innerHTML = fmtHTML(p, nv); paintRange(r); };
    return d;
  }

  // syncControl: a control shows a value that changed elsewhere (the Push,
  // a dragged handle). A control being edited keeps its own, unless forced.
  // which options a control offers now: asked when a value changed, and for a control just built
  function refreshAvail(all) {
    document.querySelectorAll(".ctl[data-avail]").forEach((el) => {
      if (!all && el.dataset.availRead) return;
      el.dataset.availRead = "1";
      api(`${state.base}/param?key=${encodeURIComponent(state.comp + ":" + el.dataset.avail)}`)
        .then((r) => { if (r && typeof r.value === "string" && el.setAvail) el.setAvail(r.value); }).catch(() => {});
    });
  }
  function syncControl(k, v, force) {
    const el = document.querySelector(`.ctl[data-key="${CSS.escape(k)}"]`);
    if (!el || (!force && el.contains(document.activeElement) && el.dataset.kind === "range")) return;
    if (el.showValue) el.showValue(v);
  }

  // ---- a held control is the host's own gesture --------------------------------------
  // In a device's own window (a plugin's, on a computer) the plugin gives the page a channel. A control
  // that is one of the device's parameters there is not set through Pung: the page tells the plugin
  // "begin, a value, end" and the host does the rest (one automation move, one undo step, and the value
  // on to Pung as the host's own). A pointer held on a control keeps the gesture open; a click, a key or
  // the wheel closes it when nothing has followed for a moment.
  const hostChannel = () => (EMBED && window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.device) || null;
  const hostHeld = {}, hostDown = {};
  const hostSay = (op, i, v) => { try { hostChannel().postMessage(v === undefined ? { op, i } : { op, i, v }); } catch (e) { /* the window is going */ } };
  function hostEnd(key) {
    const h = hostHeld[key];
    if (!h) return;
    clearTimeout(h.timer);
    delete hostHeld[key];
    hostSay("end", h.i);
    setTimeout(refreshScreens, 120); // (the value is Pung's a moment later: the host passes it on)
  }
  // hostSet: true when the host was told (the value is the parameter's own number; a choice: which one)
  function hostSet(key, value) {
    const i = (state.host || {})[key], p = state.meta[key];
    if (!hostChannel() || i === undefined || !p) return false;
    const plain = p.type === "enum" ? enumIndex(p, value) : parseFloat(value);
    if (!isFinite(plain) || plain < 0 && p.type === "enum") return false;
    let h = hostHeld[key];
    if (!h) { h = hostHeld[key] = { i }; hostSay("begin", i); }
    hostSay("set", i, plain);
    clearTimeout(h.timer);
    if (!hostDown[key]) h.timer = setTimeout(() => hostEnd(key), 400);
    return true;
  }
  // a pointer on a control: the gesture lasts as long as it is down
  function hostHold(el, key) {
    el.addEventListener("pointerdown", () => { hostDown[key] = true; });
    const up = () => { if (hostDown[key]) { delete hostDown[key]; hostEnd(key); } };
    el.addEventListener("pointerup", up);
    el.addEventListener("pointercancel", up);
    el.addEventListener("lostpointercapture", up);
  }

  let pending = {}, sendTimer = null;
  function setParam(key, value) {
    state.values[key] = String(value);
    if (window.PungVisuals) PungVisuals.redrawAll();
    if (hostSet(key, value)) return;
    pending[key] = String(value);
    if (!sendTimer) sendTimer = setTimeout(flush, 40); // a dragged slider sends ~25 writes a second
  }
  function flush() {
    sendTimer = null;
    const batch = pending;
    pending = {};
    Promise.all(Object.entries(batch).map(([key, value]) => post(`${state.base}/param`, { key, value })))
      .then((rs) => {
        const bad = rs.find((r) => r && r.ok === false);
        if (bad) toast(bad.error || "The device did not take that value.", true);
        refreshScreens();
      })
      .catch(() => toast("Pung did not answer: the value was not set.", true));
  }

  // live values: changes from the Push encoders reach the page and the iframe
  async function refreshValues() {
    if (!state.info || !state.info.module || document.hidden || state.dev < 0 || document.body.dataset.view !== "devices") return;
    let r;
    try { r = await api(`${state.base}/component/${state.comp}/values`); } catch (e) { return; }
    // the module said other controls (its sound chose them: Esspee's effect, a PLAYER's style): the
    // panel is built again from them, as the Push's view is
    if ((r.contract || 0) !== (state.info.contract || 0)) { loadPanel(); return; }
    const changed = {};
    Object.entries(r.values || {}).forEach(([k, v]) => {
      if (state.values[k] !== v && !(k in pending)) { state.values[k] = v; changed[k] = v; }
    });
    refreshAvail(Object.keys(changed).length > 0);
    if (!Object.keys(changed).length) return;
    if (frame && frameSubscribed) toFrame({ type: "paramUpdate", params: changed });
    Object.entries(changed).forEach(([k, v]) => syncControl(k, v, false));
    if (window.PungVisuals) PungVisuals.redrawAll();
    refreshScreens();
  }

  // ---- the module page bridge (schwung-manager's protocol) ---------------------------
  function toFrame(msg) { if (frame && frame.contentWindow) frame.contentWindow.postMessage(msg, "*"); }
  // A page's write of one of the module's parameters is a value: the newest wins (a dragged slider, setParam). Any
  // other write is a command (a sound loaded, a route made or removed: Vivace's matrix), and Schwung's manager passes
  // every one, in the order they came (a lossless ring): so here too, one after the other, none merged with another.
  function declared(key) {
    const cp = (state.info && state.info.chain_params) || [], i = key.indexOf(":");
    const k = i >= 0 ? key.slice(i + 1) : key;
    return Array.isArray(cp) && cp.some((p) => p && p.key === k);
  }
  let inOrder = Promise.resolve();
  function sendInOrder(key, value) {
    inOrder = inOrder.then(() => post(`${state.base}/param`, { key, value })
      .then((r) => { if (r && r.ok === false) toast(r.error || "The device did not take that.", true); })
      .catch(() => toast("Pung did not answer: that was not sent.", true)));
  }

  window.addEventListener("message", (e) => {
    if (!frame || e.source !== frame.contentWindow) return;
    const m = e.data;
    if (!m || !m.type) return;
    const info = state.info || {};
    switch (m.type) {
      case "height": {
        const h = Number(m.height);
        if (isFinite(h) && h > 0) frame.style.height = Math.min(Math.max(Math.round(h), 200), 4000) + "px";
        break;
      }
      case "getParam":
        if (!m.id || !m.key) return;
        if (m.key in state.values) toFrame({ type: "paramResult", id: m.id, value: state.values[m.key] });
        else api(`${state.base}/param?key=${encodeURIComponent(m.key)}`).then((r) => {
          if (r.value !== null && r.value !== undefined) state.values[m.key] = r.value;
          toFrame({ type: "paramResult", id: m.id, value: r.value ?? "" });
        });
        break;
      case "setParam":
        if (!m.key) return;
        if (declared(m.key)) setParam(m.key, m.value);
        else sendInOrder(m.key, String(m.value));
        break;
      case "subscribe":
        frameSubscribed = true;
        liveConnect();
        toFrame({ type: "paramUpdate", params: Object.assign({}, state.values) });
        if (state.enabled) toFrame({ type: "compartments", enabled: [...state.enabled] });
        break;
      case "getHierarchy":
        toFrame({ type: "hierarchy", id: m.id || null, component: frameComp, data: info.hierarchy || null });
        break;
      case "getChainParams":
        toFrame({ type: "chainParams", id: m.id || null, component: frameComp, data: info.chain_params || null });
        break;
      case "showCompartment":
        if (m.id) showOnPush(String(m.id));
        break;
      case "resubscribe":
        api(`${state.base}/component/${state.comp}/values`).then((r) => {
          Object.assign(state.values, r.values || {});
          toFrame({ type: "paramUpdate", params: r.values || {} });
        });
        break;
    }
  });

  // ---- the sound browser: a drawer (sounds.js fills it) --------------------------------
  let drawerFrom = null;
  function openDrawer() {
    if ($("sounds").hidden) return;
    drawerFrom = document.activeElement;
    document.body.classList.add("drawer-open");
    $("drawer-back").hidden = false;
    setTimeout(() => $("snd-list").focus(), 60);
    window.dispatchEvent(new CustomEvent("pung:drawer", { detail: { open: true } }));
  }
  function closeDrawer() {
    if (!document.body.classList.contains("drawer-open")) return;
    document.body.classList.remove("drawer-open");
    $("drawer-back").hidden = true;
    if (drawerFrom && document.contains(drawerFrom)) drawerFrom.focus();
    window.dispatchEvent(new CustomEvent("pung:drawer", { detail: { open: false } }));
  }
  window.PungDrawer = { open: openDrawer, close: closeDrawer, isOpen: () => document.body.classList.contains("drawer-open") };
  // the device's sound, as sounds.js knows it: the header says it
  window.addEventListener("pung:sound", (e) => {
    const v = e.detail && e.detail.v;
    const box = $("unit-sound");
    if (!v || (!v.factory && !v.has_state)) { box.hidden = true; closeDrawer(); return; }
    box.hidden = false;
    $("snd-quick").hidden = !v.has_state;
    const f = v.factory, nm = $("unit-sound-name");
    // nothing loaded from a list yet (or its entry was deleted): the device still
    // plays the module's own preset at this place in the bank, and that has a name
    const cur = v.current && v.current.name ? v.current : f && f.name && f.index >= 0 ? { name: f.name, source: "factory" } : null;
    nm.classList.toggle("none", !cur);
    nm.innerHTML = cur ? `${v.edited ? '<span class="edited" title="Changed since it was loaded">●</span> ' : ""}${esc(cur.name)}` : "No preset chosen yet";
    nm.title = cur ? cur.name + (v.edited ? " (changed since it was loaded)" : "") : "";
    $("unit-sound-bank").textContent = cur && cur.source === "user" ? "Yours" : f && f.bank ? f.bank + (f.count > 0 && f.index >= 0 ? ` · ${f.index + 1} of ${f.count}` : "") : f && f.count > 0 ? `${f.count} presets` : "";
    const steps = !!(f && f.count > 1);
    $("snd-prev").disabled = !steps;
    $("snd-next").disabled = !steps;
  });

  // pung.live: this Push's address goes along (#add=…), so the site opens with
  // it connected and nobody types an address twice. The links show only while
  // this browser reaches pung.live: without the internet this page is whole
  // by itself and names nothing it cannot open.
  function siteLinks() {
    const port = location.port && location.port !== "7720" ? ":" + location.port : "";
    const links = (host) => {
      const add = "#add=" + encodeURIComponent(host + port);
      const set = (id, url) => { const el = $(id); if (el) el.href = url + add; };
      set("site-device", "https://pung.live/deployments.html");
      set("site-modules", "https://pung.live/modules/");
      set("site-stacks", "https://pung.live/stacks.html");
      set("setup-site-link", "https://pung.live/deployments.html");
      set("peers-register", "https://pung.live/deployments.html");
    };
    links(location.hostname);
    // opened by its .local name: pung.live is handed this deployment's address on the home network instead.
    // Chrome refuses a secure page's call to a .local name that also has a global IPv6 address, as push.local
    // has, and the same Push answers at its address (Chrome 159, 2026-12-03; system.go, addresses)
    if (/\.local$/i.test(location.hostname)) {
      api("/api/system").then((s) => {
        const ip = ((s && s.addresses) || []).find((a) => /^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.)/.test(String(a)));
        if (ip) links(ip);
      }).catch(() => {});
    }
    const show = (on) => ["rail-site", "setup-site"].forEach((id) => { const el = $(id); if (el) el.hidden = !on; });
    const ask = () => fetch("https://pung.live/install.json", { mode: "no-cors", cache: "no-store" }).then(() => show(true), () => show(false));
    ask();
    window.addEventListener("online", ask);
    window.addEventListener("offline", () => show(false));
  }

  // Pung's settings (settings.go)
  // every instrument as a Max for Live device, on a computer (livewrap.go)
  async function loadLiveWrappers() {
    const box = $("pref-live-wrappers"), msg = $("lw-msg");
    if (!box) return;
    const say = (st) => {
      box.checked = !!st.on;
      if (!st.max) msg.textContent = "Max for Live was not found on this " + HERE + " (it comes with Live Suite). The instruments are in Live's Plug-Ins.";
      else if (!st.on) msg.textContent = "Off: Pung writes no devices and renews none. What is in the folder stays, so a Set that uses one keeps playing.";
      else if (st.dir) msg.textContent = st.count + (st.count == 1 ? " device" : " devices") + " in " + st.dir + ".";
      else msg.textContent = "Live's User Library was not found: no devices were written.";
    };
    let st;
    try { st = await api("/api/live/wrappers"); } catch (e) { return; }
    if (!st.computer && !st.mac) return;
    say(st);
    box.onchange = async () => {
      let r = { ok: false };
      try { r = await post("/api/live/wrappers", { on: box.checked }); } catch (e) { /* said below */ }
      if (!r.ok) { box.checked = !box.checked; toast(r.error || "The setting could not be saved.", true); return; }
      say(r);
      toast(r.on ? "Pung's instruments are in Live's User Library." : "Pung writes no Max for Live devices.");
    };
  }

  async function loadPrefs() {
    loadLiveWrappers();
    // the Pung app on an iPad or an Android device: does it play on when its player leaves it (the app reads it as it is left)
    const bg = $("pref-background");
    if (bg && APP) {
      try { bg.checked = !!(await api("/api/settings")).settings.run_in_background; } catch (e) { /* off, as drawn */ }
      bg.onchange = async () => {
        let r = { ok: false };
        try { r = await post("/api/settings", { run_in_background: bg.checked }); } catch (e) { /* said below */ }
        if (!r.ok) { bg.checked = !bg.checked; toast(r.error || "The setting could not be saved.", true); return; }
        toApp({ do: "background", on: bg.checked });
        toast(bg.checked ? "Pung plays on in the background." : "Pung falls silent when you leave it.");
      };
    }
    const look = $("pref-push-look");
    if (look) {
      try { look.checked = !(await api("/api/settings")).settings.old_push_look; } catch (e) { /* on, as drawn */ }
      look.onchange = async () => {
        let r = { ok: false };
        try { r = await post("/api/settings", { old_push_look: !look.checked }); } catch (e) { /* said below */ }
        if (!r.ok) { look.checked = !look.checked; toast(r.error || "The setting could not be saved.", true); }
        else toast(look.checked ? "The Push draws the new look." : "The Push draws its earlier look.");
      };
    }
    const accel = $("pref-encoder-accel");
    if (accel) {
      try { accel.checked = !!(await api("/api/settings")).settings.encoder_acceleration; } catch (e) { /* off, as drawn */ }
      accel.onchange = async () => {
        let r = { ok: false };
        try { r = await post("/api/settings", { encoder_acceleration: accel.checked }); } catch (e) { /* said below */ }
        if (!r.ok) { accel.checked = !accel.checked; toast(r.error || "The setting could not be saved.", true); }
        else toast(accel.checked ? "A fast turn covers more now." : "Every step of an encoder counts the same now.");
      };
    }
    const box = $("pref-touch-card");
    if (!box) return;
    try { box.checked = !!(await api("/api/settings")).settings.touch_card; } catch (e) { return; }
    box.onchange = async () => {
      let r = { ok: false };
      try { r = await post("/api/settings", { touch_card: box.checked }); } catch (e) { /* said below */ }
      if (!r.ok) { box.checked = !box.checked; toast(r.error || "The setting could not be saved.", true); }
      else toast(box.checked ? "The detail card is on." : "The detail card is off.");
    };
    // a Move's Set in Live (moveinlive.go)
    const mvs = $("pref-move-sets");
    if (mvs) {
      try { mvs.checked = !(await api("/api/settings")).settings.move_sets_off; } catch (e) { /* stays as drawn */ }
      mvs.onchange = async () => {
        let r = { ok: false };
        try { r = await post("/api/settings", { move_sets_off: !mvs.checked }); } catch (e) { /* said below */ }
        if (!r.ok) { mvs.checked = !mvs.checked; toast(r.error || "The setting could not be saved.", true); return; }
        toast(mvs.checked ? "A Move's Set opened in Live gets its Schwung slots by itself." : "Pung asks before it brings a Move Set's slots.");
      };
    }
    // a Move: how its Sets come into Live (movecompanion.go: every companion says so)
    const mvr = $("pref-move-replace");
    if (mvr) {
      try { mvr.checked = !!(await api("/api/settings")).settings.move_sets_replace; } catch (e) { /* stays as drawn */ }
      mvr.onchange = async () => {
        let r = { ok: false };
        try { r = await post("/api/settings", { move_sets_replace: mvr.checked }); } catch (e) { /* said below */ }
        if (!r.ok) { mvr.checked = !mvr.checked; toast(r.error || "The setting could not be saved.", true); return; }
        toast(mvr.checked ? "In Live, a slot takes the place of the Move track's instrument." : "In Live, a slot gets a track of its own.");
      };
    }
    // where modules come from (modpack.go)
    const own = $("pref-own-pack");
    if (!own) return;
    try { own.checked = !!(await api("/api/settings")).settings.own_pack_only; } catch (e) { return; }
    own.onchange = async () => {
      let r = { ok: false };
      try { r = await post("/api/settings", { own_pack_only: own.checked }); } catch (e) { /* said below */ }
      if (!r.ok) { own.checked = !own.checked; toast(r.error || "The setting could not be saved.", true); return; }
      toast(own.checked ? "Only the modules that came with Pung." : "Pung asks pung.live for newer modules.");
      api("/api/catalog?refresh=1").catch(() => {});
    };
    loadPeers();
  }

  // this player's other deployments (peers.go): who they are, how it stands with each,
  // and the switch that stops the synchronizing here
  const PEER_SAYS = {
    "in step": () => "in step",
    "syncing": (p) => (p.left === 1 ? "1 file to go" : (p.left || "some") + " files to go"),
    "calls": () => "in touch",
    "reaching": () => "looking for it",
    "silent": () => "does not answer on this network",
    "awaited": () => "calls when it is on",
    "off there": () => "switched off there",
    "off here": () => "switched off here",
    "unknown there": () => "does not know this deployment yet",
    "refused": (p) => p.detail || "refused",
    "apart": () => "reached through a Push of yours",
  };
  const PEER_WHY = {
    "awaited": "A computer's Pung is called only where it is at home. Away, or switched off, it calls when it is back: what is new here is there the moment it is.",
    "unknown there": "It has not heard of this deployment yet. It does from any of your others, or when you open pung.live's Deployments, signed in, with it switched on.",
    "apart": "Neither of the two can be called right now (a computer away from home is not). A Push among your deployments carries their files between them.",
    "silent": "It is switched off, or on another network. Pung keeps looking.",
  };
  // An account asking to take this deployment in. It is let in once, by
  // somebody AT THE MACHINE (src/peerclaim.go). On a Mac, Pung answers
  // 127.0.0.1 and nowhere else, so whoever has this page open is at that
  // Mac and the press here is the proof. On a Push this page is on the home
  // network, where a press proves nothing of the kind, so the question is
  // answered on the Push itself and this only says so.
  async function claimAsked() {
    const box = $("peers-claim");
    if (!box) return;
    let id;
    try { id = await api("/api/peers/identity"); } catch (e) { box.hidden = true; return; }
    const c = (id && id.claim) || {};
    const w = c.waiting;
    box.hidden = !w;
    if (!w) return;
    const who = w.nick || (w.account || "").slice(0, 8) || "an account";
    box.innerHTML = `<p><b>pung.live wants to add this ${WHAT} to the account ${esc(who)}.</b>
        Its Pungs would then keep your presets, stacks, racks and instrument files in step.
        Nothing of yours has gone anywhere yet.</p>` +
      (c.press_here
        ? `<p class="peers-acts"><button type="button" class="btn primary" id="claim-yes">Yes, add it</button>
             <button type="button" class="btn" id="claim-no">No</button></p>`
        : `<p class="note">Answer it <b>on the Push itself</b>: Pung's view is showing the question, and the two
             lit buttons under the screen say yes or no. A press on this page would only show that somebody is on
             your network, which is what this guards against.</p>`);
    const say = async (allow) => {
      let r = { ok: false };
      // (the account this box shows: a yes is for it, not for a claim that landed since)
      try { r = await post("/api/peers/claim", { allow, account: w.account || "" }); } catch (e) { /* said below */ }
      if (!r.ok) { toast(r.error || "That did not work.", true); return; }
      toast(allow ? `This ${WHAT} is in that account now.` : "Not added.");
      loadPeers();
    };
    if ($("claim-yes")) $("claim-yes").onclick = () => say(true);
    if ($("claim-no")) $("claim-no").onclick = () => say(false);
  }

  let peersTimer = 0;
  function sizeOf(n) { return n >= 1048576 ? (n / 1048576).toFixed(1) + " MB" : Math.max(1, Math.round(n / 1024)) + " KB"; }
  async function loadPeers() {
    const card = $("peers-card");
    if (!card) return;
    let st;
    try { st = await api("/api/peers"); } catch (e) { card.hidden = true; return; }
    card.hidden = false;
    await claimAsked();
    if (APP) {
      // in the app: its own sign-in, here and now (no browser, no address to type: the sign-in is the press)
      const reg = $("peers-register");
      reg.textContent = "Sign in with pung.live";   // (the same words as everywhere, without ↗: nothing opens elsewhere)
      reg.removeAttribute("target");
      reg.href = "#setup";
      reg.onclick = (e) => { e.preventDefault(); toApp({ do: "join" }); };
    }
    // in an account, even alone in it: "registered" means in one WITH another Pung, so an account's first Pung (an iPad
    // signed in where no other Pung is yet) was offered the sign-in again after signing in (the owner, build 7)
    const inAcc = !!(st.in_account ?? st.registered);
    $("peers-none").hidden = inAcc;
    $("peers-some").hidden = !inAcc;
    clearTimeout(peersTimer);
    const sw = $("pref-peer-sync");
    sw.disabled = !inAcc;
    if (!inAcc) { sw.checked = false; return; }
    if (document.activeElement !== sw) sw.checked = !!st.on;
    sw.onchange = async () => {
      let r = { ok: false };
      try { r = await post("/api/settings", { no_peer_sync: !sw.checked }); } catch (e) { /* said below */ }
      if (!r.ok) { sw.checked = !sw.checked; toast(r.error || "The setting could not be saved.", true); return; }
      toast(sw.checked ? "Firmware, samples and presets are kept in step." : "This deployment keeps to itself.");
      loadPeers();
    };
    const peers = st.peers || [];
    $("peers-list").innerHTML = peers.length ? peers.map((p) => {
      const say = st.on ? (PEER_SAYS[p.state] || (() => p.state))(p) : "switched off here";
      const why = st.on ? (PEER_WHY[p.state] || "") : "";
      const ok = st.on && (p.state === "in step" || p.state === "calls");
      return `<li class="${ok ? "ok" : ""}"${why ? ` title="${esc(why)}"` : ""}><span class="dot" aria-hidden="true"></span><b>${esc(p.name)}</b><span class="what">${esc(say)}</span></li>`;
    }).join("") : `<li><span class="what">No other deployment is in your account yet: add one on pung.live.</span></li>`;
    if (APP) toApp({ do: "peers", registered: true, on: !!st.on, peers: peers.map((p) => ({ name: p.name, state: p.state })) });
    const d = st.doing, rec = (st.recent || [])[0];
    let line = "";
    if (d) line = (d.in ? "Taking " : "Giving ") + d.name + (d.in ? " from " : " to ") + d.peer + ": " + Math.floor(100 * d.done / Math.max(1, d.size)) + " % of " + sizeOf(d.size) + (d.files ? ", " + d.files + " more after it" : "");
    else if (rec) line = "Last: " + rec.name + (rec.in ? " from " : " to ") + rec.peer + ", " + new Date(rec.at).toLocaleString([], { dateStyle: "medium", timeStyle: "short" }) + ".";
    $("peers-doing").textContent = line;
    // what stays away for want of room here: the presets came first (peerplaces.go)
    const sh = st.short, says = $("peers-short");
    says.hidden = !sh;
    if (sh) says.textContent = (sh.files === 1 ? "1 file" : sh.files + " files") + " (" + sizeOf(sh.size) + ") did not come: there is too little free space here. " +
      (sh.lean ? "Your presets are all here; the missing files are tables and recordings some of them need, and those say so when they are opened. " : "") + "They come by themselves once there is room.";
    if (st.unsaved) {
      says.textContent = (says.hidden ? "" : says.textContent + " ") + (st.unsaved === 1 ? "1 file" : st.unsaved + " files") + " came and could not be saved here. Pung tries again every half hour.";
      says.hidden = false;
    }
    $("peers-again").onclick = async () => {
      try { await post("/api/peers/again", {}); toast("What you removed here may come again."); } catch (e) { toast("That did not work.", true); }
      loadPeers();
    };
    $("peers-leave").onclick = async () => {
      if (!window.confirm("Leave? This deployment stops synchronizing with your others. Its files stay. To join again, " + (APP ? "sign in here." : "open pung.live's Deployments, signed in."))) return;
      try { await post("/api/peers/leave", {}); } catch (e) { toast("That did not work.", true); }
      loadPeers();
    };
    // while the card can be seen: how it stands, as it changes
    peersTimer = setTimeout(() => { if (document.hidden || !card.offsetParent) peersTimer = setTimeout(loadPeers, 15000); else loadPeers(); }, d ? 700 : 4000);
  }

  // the devices from before the Set contract, where this installation has any (contractold.go):
  // the card is shown only then
  function showOld(c) {
    const card = $("old-card");
    if (!card) return;
    const old = (c && !c.waiting && c.old) || 0, gone = (c && !c.waiting && c.old_gone) || 0;
    card.hidden = !(old || gone);
    if (card.hidden) return;
    const btn = $("old-btn");
    if (old) {
      $("old-text").textContent = "Every Pung device now keeps one parameter order, the same on every Pung: a Set made here opens the same on another Push or on a computer. The " +
        old + " devices from before are kept beside the new ones, named \u201c\u2026 (old)\u201d, for the Sets saved with them. On the Push they are in no browser; in Live on a computer each stands in the plug-in list a second time.";
      $("old-note").textContent = "Only if none of your Sets uses them: a Set saved with one opens without that device once they are gone. They can be brought back here.";
      btn.textContent = "Remove the old devices";
    } else {
      $("old-text").textContent = "The " + gone + " devices from before were removed. Live's own list follows when Live next starts. A Set saved with one of them opens without that device.";
      $("old-note").textContent = "";
      btn.textContent = "Bring them back";
    }
    btn.onclick = async () => {
      if (old && !window.confirm("Remove the " + old + " old devices? A Set saved with one of them opens without that device.")) return;
      btn.disabled = true;
      let r = { ok: false };
      try { r = await post("/api/contract/old", { keep: !old }); } catch (e) { r = { ok: false, error: e && e.message }; }
      btn.disabled = false;
      if (!r.ok) { toast(r.error || "That did not work.", true); return; }
      toast(old ? "The old devices are removed." : "They are back once Live and Pung have started again: on a Push, at its next start.");
      showOld(r.set_contract);
    };
  }
  async function loadOld() {
    try { showOld((await api("/api/status")).set_contract); } catch (e) { /* no card */ }
  }

  // Before an Ableton update (osupdate.go): optional, the safer way. The card is a Push's only, and says
  // how the Push stands; while Live restarts it looks again every two seconds.
  let osuTimer = 0;
  async function loadOSUpdate() {
    const card = $("osu-card");
    if (!card) return;
    let s;
    try { s = await api("/api/push/os-update"); } catch (e) { card.hidden = true; return; }
    card.hidden = !s.push;
    if (card.hidden) return;
    const btn = $("osu-btn"), text = $("osu-text"), note = $("osu-note");
    clearTimeout(osuTimer);
    if (s.busy) {
      text.textContent = s.busy === "ready" ? "Getting the Push ready: your Set is saved, Push Hack's display hook goes out, and Live restarts once and opens it again." : "Switching the display hook back on: your Set is saved, and Live restarts once and opens it again.";
      btn.hidden = true;
      note.textContent = "Live is restarting\u2026";
      osuTimer = setTimeout(loadOSUpdate, 2000);
      return;
    }
    btn.hidden = false;
    if (s.ready) {
      text.innerHTML = "<b>The Push is ready for Ableton's update.</b> Start it in the Push's own settings. Pung keeps running; its view on the Push's screen is off until it is switched back on: after the update, open the Pung Installer on your computer and press <i>Switch Pung back on</i>.";
      btn.textContent = "Not updating after all: switch the display back on";
    } else {
      text.textContent = "An update of the Push's own software switches Pung off; afterwards the Pung Installer switches it back on in one press. Updating straight away works. Getting the Push ready first is the safer way: Push Hack's display hook goes out of the Push's software, so it cannot get in the update's way.";
      btn.textContent = "Get the Push ready for an update";
    }
    note.textContent = s.error ? "That did not work: " + s.error : "";
    btn.onclick = async () => {
      if (!window.confirm((s.ready ? "Switch Push Hack's display hook back on?" : "Get the Push ready for an Ableton update?") + " Your Set is saved first; Live restarts once and opens it again.")) return;
      btn.disabled = true;
      try { await post("/api/push/os-update", { ready: !s.ready }); } catch (e) { toast((e && e.message) || "That did not work.", true); }
      btn.disabled = false;
      loadOSUpdate();
    };
  }

  async function boot() {
    $("follow-live").onchange = (e) => { state.follow = e.target.checked; if (state.follow) refreshStatus(); };
    $("snd-open").onclick = openDrawer;
    $("snd-quick").onclick = () => window.PungSounds && PungSounds.save();
    $("snd-close").onclick = closeDrawer;
    $("drawer-back").onclick = closeDrawer;
    $("snd-prev").onclick = () => window.PungSounds && PungSounds.step(-1);
    $("snd-next").onclick = () => window.PungSounds && PungSounds.step(1);
    document.addEventListener("keydown", (e) => {
      if (e.key === "Escape" && PungDrawer.isOpen() && !e.defaultPrevented && $("snd-form").hidden) closeDrawer();
    });
    document.querySelectorAll("[data-goto]").forEach((a) => a.addEventListener("click", (e) => {
      e.preventDefault();
      const b = document.querySelector(`.views button[data-view="${a.dataset.goto}"]`);
      if (b) b.click();
    }));
    loadPrefs();
    loadOld();
    loadOSUpdate();
    siteLinks();
    await refreshStatus();
    setInterval(refreshStatus, 1000);
    setInterval(refreshValues, 350);
    setInterval(refreshMoveSet, 2000);
    setInterval(refreshCompartment, 500);
  }
  boot();
})();

// The logo in the bar is the way to the start of the page: its first section (Devices), at the top. As on
// pung.live, where the bar's logo leads home (the owner, 2026-11-27).
(function () {
  const a = document.querySelector(".brand .home");
  if (!a) return;
  a.addEventListener("click", (e) => {
    if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button) return;
    e.preventDefault();
    const first = document.querySelector('.views button[data-view="devices"]');
    if (first && document.body.dataset.view !== "devices") first.click();
    scrollTo({ top: 0, behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth" });
  });
})();

// Appearance: System, Light or Dark (the owner, 2026-12-20: "switch between themes or stay with the system"; the same
// three, in the same words, as the iPad's app: ios/shared/Rack/Appearance.swift). The page follows the system until a
// choice is made; Light or Dark is kept in this browser and set before the first paint (index.html); System forgets it.
(function () {
  const b = document.getElementById("theme-sw"), menu = document.getElementById("theme-menu"), r = document.documentElement;
  if (!b || !menu) return;
  const NAME = { system: "System", light: "Light", dark: "Dark" };
  const choice = () => r.getAttribute("data-theme") || "system";
  const say = () => {
    const c = choice();
    b.dataset.choice = c;
    b.setAttribute("aria-label", "Appearance: " + NAME[c]);
    b.title = "Appearance: " + NAME[c];
    menu.querySelectorAll("[data-t]").forEach((m) => m.setAttribute("aria-checked", String(m.dataset.t === c)));
    menu.querySelectorAll("[data-fp]").forEach((m) => m.setAttribute("aria-checked", String(m.dataset.fp === plates())));
    menu.querySelectorAll("[data-pl]").forEach((m) => m.setAttribute("aria-checked", String(m.dataset.pl === places())));
  };
  // the instruments' faceplates on a light page: light with it, which is how it begins, or as their makers drew them (the owner, 2026-12-22: chosen
  // beside the page's own look; the same two words as the iPad's app). Kept in this browser; the Rack and a window of an
  // instrument's own follow at once (strips.js, rack.js).
  const plates = () => { try { return localStorage.getItem("pung.faceplates") === "original" ? "original" : "light"; } catch (e) { return "light"; } };
  const setPlates = (p) => { try { if (p === "original") localStorage.setItem("pung.faceplates", "original"); else localStorage.removeItem("pung.faceplates"); } catch (e) { /* this visit only */ } say(); window.dispatchEvent(new CustomEvent("pung:plates", { detail: { light: p === "light" } })); };
  // an instrument whose maker gave it the colours of its place wears them, or stands in Pung's (the owner, 2026-12-27: "we should always have a switch for our traditional
  // pung colors")
  const places = () => { try { return localStorage.getItem("pung.colours") === "pung" ? "pung" : "own"; } catch (e) { return "own"; } };
  const setPlaces = (p) => { try { if (p === "pung") localStorage.setItem("pung.colours", "pung"); else localStorage.removeItem("pung.colours"); } catch (e) { /* this visit only */ } say(); window.dispatchEvent(new CustomEvent("pung:places", { detail: { own: p === "own" } })); };
  const set = (t) => {
    if (t === "system") { r.removeAttribute("data-theme"); try { localStorage.removeItem("pung.theme"); } catch (e) { /* this visit only */ } }
    else { r.setAttribute("data-theme", t); try { localStorage.setItem("pung.theme", t); } catch (e) { /* this visit only */ } }
    say();
  };
  const items = () => [...menu.querySelectorAll("[data-t], [data-fp], [data-pl]")].filter((m) => m.offsetParent !== null);
  const open = (focus) => {
    menu.hidden = false; b.setAttribute("aria-expanded", "true");
    if (focus) (items().find((m) => m.dataset.t === choice()) || items()[0]).focus();
  };
  const close = (back) => { if (menu.hidden) return; menu.hidden = true; b.setAttribute("aria-expanded", "false"); if (back) b.focus(); };
  b.addEventListener("click", (e) => { e.stopPropagation(); menu.hidden ? open(e.detail === 0) : close(false); });
  menu.addEventListener("click", (e) => {
    const m = e.target.closest("[data-t], [data-fp], [data-pl]");
    if (!m) return;
    if (m.dataset.fp) setPlates(m.dataset.fp); else if (m.dataset.pl) setPlaces(m.dataset.pl); else set(m.dataset.t);
    close(true);
  });
  menu.addEventListener("keydown", (e) => {
    const all = items(), i = all.indexOf(document.activeElement);
    if (e.key === "ArrowDown") { e.preventDefault(); all[(i + 1) % all.length].focus(); }
    else if (e.key === "ArrowUp") { e.preventDefault(); all[(i - 1 + all.length) % all.length].focus(); }
    else if (e.key === "Escape") { e.preventDefault(); close(true); }
    else if (e.key === "Tab") close(false);
  });
  document.addEventListener("click", (e) => { if (!e.target.closest("#theme-pick")) close(false); });
  say();
})();
