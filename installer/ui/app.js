// The Pung Installer's page: what the installer (main.go) is doing, and the
// next thing to press. It asks for the state twice a second.
(function () {
  "use strict";
  const KEY = location.hash.slice(1);
  const $ = (id) => document.getElementById(id);
  const esc = (s) => String(s ?? "").replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
  let S = null, sig = "", lastPhase = "", searchedFor = "";

  async function call(path, body) {
    const r = await fetch("/api/" + path, { method: "POST", headers: { "X-Pung-Key": KEY, "Content-Type": "application/json" }, body: JSON.stringify(body || {}) });
    if (!r.ok) throw new Error("the installer answered " + r.status);
    return r.json();
  }
  let closed = false; // the installer was closed from its page (Close the installer), or ended after its work was done
  async function tick() {
    if (closed) return;
    try { S = await call("state"); render(); showRide(); } catch (e) { gone(); }
    if (!closed) setTimeout(tick, S && (/ing$/.test(S.phase) || S.scanning) ? 400 : 1000);
  }
  // the installer is no longer there. After a finished install that is the end of it, not a fault: the page
  // says what is installed and that the tab can go (the owner, 2026-12-07: "The installer has stopped, start
  // it again to go on" after a good install read as if something had failed). Only an installer gone in the
  // middle of its work asks to be started again.
  function gone() {
    if (S && S.phase === "done") return finished();
    $("panel").innerHTML = `<p class="kicker">Installer</p><h1>The installer has stopped</h1><p class="lead">Start Pung Installer again to go on.</p>`;
  }
  function finished() {
    closed = true;
    const m = S.target === "mac" ? S.mac || {} : S.target === "move" ? S.move || {} : S.push || {};
    const what = S.target === "move" ? "Pung Sync" : "Pung";
    const where = S.target === "mac" ? "this " + (S.computer || "Mac") : S.target === "move" ? "your Move" : "your Push";
    const port = (S.target === "mac" ? m.port : m.pung_port) || 7720;
    const host = S.target === "mac" ? "127.0.0.1" : S.target === "move" ? m.ip4 || m.addr : m.addr;
    const link = host ? `<div class="row"><a class="btn" href="http://${esc(host)}:${port}/" target="_blank" rel="noopener">Pung on ${where} ↗</a></div>` : "";
    $("panel").innerHTML = `<p class="kicker">Done</p><h1>${what}${m.pung ? " " + esc(m.pung) : ""} is on ${where}</h1>
      <p class="lead">The installer has closed. ${what} runs by itself; nothing more to do here, and this tab can be closed.</p>${link}`;
    const r = $("report"); if (r) r.hidden = true; // a report is the installer's to write, and it is gone
    try { window.close(); } catch (e) {} // only a tab a script opened closes this way; the others stay, saying the above
  }
  const act = (path, body) => call(path, body).then((s) => { S = s; render(); showRide(); }).catch(gone);

  // which step of the rail the phase belongs to
  const STEP = { find: "find", finding: "find", key: "key", waiting: "key", code: "key", adding: "key", inspecting: "ready", ready: "ready", installing: "install", done: "install", failed: "install" };
  // the steps, by where Pung goes: onto a Push (found over the network, which lets this computer in first), or
  // onto this Mac (nothing to find)
  const RAILS = {
    push: [["find", "Find your Push"], ["key", "Let this computer in"], ["ready", "Check"], ["install", "Install"]],
    mac: [["ready", "This Mac"], ["install", "Install"]],
    move: [["find", "Find your Move"], ["key", "Let this computer in"], ["ready", "Check"], ["install", "Install"]],
  };
  let ORDER = [], railFor = null;
  const mac = () => S.target === "mac";
  // this computer, as the page calls it: a Mac or a PC (the code's "mac" target is either)
  const here = () => S.computer || "Mac";
  const pc = () => here() === "PC";
  // "Play without a DAW too": ticked on every computer until the player unticks it (the owner, 2026-12-19: "it should
  // be ticked on all deployment options"); the player's own choice outlives the page drawing itself again
  let rackPick = null;
  document.addEventListener("change", (e) => { if (e.target && e.target.id === "opt-rack") rackPick = e.target.checked; });
  // a Linux computer (mac_linux.go): no Live there, a VST3 host such as REAPER or the Rack (Pung's docs/PUNG-LINUX.md)
  const lx = () => here() === "Linux computer";
  // a Move: an Ableton Move beside Schwung (move.go). Pung Sync for Ableton Move (a beta until 2026-12-19): offered wherever the
  // release has a package for it
  const move = () => S.target === "move";
  const moveV = () => (S.latest && S.latest.move && S.latest.move.version) || "";
  const moveOn = () => !!(S.move_shown && moveV());
  // n: a step's number in the rail shown ("Step 3" on the way to a Push is "Step 1" on a Mac)
  const n = (step) => ORDER.indexOf(step) + 1;

  function rail() {
    const box = $("rail"), steps = RAILS[S.target] && RAILS[S.target].map(([k, t]) => [k, t === "This Mac" ? "This " + here() : t]);
    box.hidden = !steps;
    box.parentElement.classList.toggle("wide", !steps);
    if (railFor !== S.target) {
      railFor = S.target;
      ORDER = (steps || []).map((x) => x[0]);
      box.innerHTML = (steps || []).map(([id, name]) => `<li data-step="${id}"><b></b><span>${name}</span></li>`).join("");
    }
    if (!steps) return;
    const cur = STEP[S.phase] || ORDER[0];
    const at = ORDER.indexOf(cur);
    document.querySelectorAll("#rail li").forEach((li) => {
      const i = ORDER.indexOf(li.dataset.step);
      const done = i < at || (S.phase === "done" && i === at);
      li.className = done ? "done" : i === at ? "now" : "";
      li.querySelector("b").textContent = done ? "✓" : String(i + 1);
      if (i === at) li.setAttribute("aria-current", "step"); else li.removeAttribute("aria-current");
    });
  }

  function render() {
    if (!S) return;
    $("ver").textContent = "v" + S.version;
    rail();
    const html = view();
    if (html === sig) return;
    const focused = document.activeElement && document.activeElement.id;
    const val = $("addr") ? $("addr").value : null;
    sig = html;
    $("panel").innerHTML = html;
    wire();
    if (val !== null && $("addr") && S.phase === "find") $("addr").value = val;
    if (focused && $(focused)) $(focused).focus();
    else if (S.phase !== lastPhase) { const f = $("panel").querySelector("input, .btn.primary"); if (f) f.focus(); }
    lastPhase = S.phase;
  }

  // The logo's ride (ride.js): while Pung is installed the dot rides from the G to the P again and again,
  // and when Pung is on the Push or the Mac it rides once more and stays in its place. It stands outside the panel,
  // which is written anew with every change. Where motion is turned down, the logo stands still.
  let ride = null, ridePhase = "", rideTimer = 0;
  const still = window.matchMedia("(prefers-reduced-motion: reduce)");
  function showRide() {
    const box = $("ride"), phase = S ? S.phase : "";
    if (!box || !window.PungRide) return;
    const on = phase === "installing" || phase === "done";
    box.hidden = !on;
    if (!on) { clearTimeout(rideTimer); ridePhase = ""; return; }
    if (!ride) { box.innerHTML = window.PungRideLogo; ride = window.PungRide(box.querySelector("svg")); }
    if (phase === ridePhase) return;
    ridePhase = phase;
    clearTimeout(rideTimer);
    if (still.matches) { ride.at(ride.duration); return; }
    const again = () => { ride.play(); if (ridePhase === "installing") rideTimer = setTimeout(again, (ride.duration + 0.8) * 1000); };
    again();
  }

  const spin = `<span class="spin" aria-hidden="true"></span>`;
  const mb = (n) => (n / 1048576).toFixed(n > 104857600 ? 0 : 1) + " MB";

  function view() {
    const a = esc(S.addr);
    const err = S.error ? `<div class="alert" role="alert"><p>${esc(S.error)}</p>${S.error_why === "host-changed" ? `<div class="row"><button class="btn" id="forget">Forget the old one and find it again</button></div>` : ""}</div>` : "";
    const other = S.on_computer ? `<button class="btn ghost" id="where" type="button">Not a Push: this ${here()}</button>` : "";
    switch (S.phase) {
      case "choose":
        return `<p class="kicker">Pung Installer</p><h1>Where should Pung go?</h1>
          <p class="lead">Pung runs on an Ableton Push 3${S.on_computer ? (lx() ? ", and on a Linux computer, in a VST3 host such as REAPER or without a DAW" : `, and on a ${pc() ? "PC" : "Mac"} beside Ableton Live`) : ""}${moveOn() ? ", and keeps an Ableton Move with Schwung in step" : ""}. The installer does one at a time; run it again for another.</p>
          <div class="choice">
            <button class="pick" id="pick-push" type="button"><b>An Ableton Push 3</b><span>In Standalone mode, on your home network. Pung's instruments and effects become devices in Live on the Push, played from its screen and encoders.</span></button>
            ${S.on_computer ? `<button class="pick" id="pick-mac" type="button"><b>This ${here()}</b><span>${lx() ? "Pung's instruments and effects as plugins in a VST3 host such as REAPER on this computer, and played without a DAW in the Pung Rack." : "Pung's instruments and effects as devices in Ableton Live on this computer. A Set made on a Push opens here with its Pung devices as they were."}</span></button>` : ""}
            ${moveOn() ? `<button class="pick" id="pick-move" type="button"><b>An Ableton Move</b><span>With Schwung on it. Pung Sync for Ableton Move runs beside Schwung and keeps your instruments' firmware, samples and presets in step with your other Pungs, and your Move Sets open in Live with their Schwung slots. It plays nothing itself: Schwung does.</span></button>` : ""}
          </div>`;
      case "find":
      case "finding": {
        const busy = S.phase === "finding";
        // the Pushes on this network, found by the installer itself (discover.go): no name, no address,
        // no router to look into (a player on Discord could not reach push.local, 2026-12-02)
        const kind = move() ? "move" : "push", what = move() ? "Move" : "Push", label = move() ? "Ableton Move" : "Ableton Push 3";
        const found = (S.found || []).filter((f) => (f.kind || "push") === kind);
        let search;
        if (S.scanning) search = `<div class="wait">${spin}<span>Looking for ${what}s on your network…</span></div>`;
        else if (found.length) search = `<div class="have found">${found.map((f, i) => `<button class="pick-push" type="button" data-addr="${esc(f.addr)}" ${busy ? "disabled" : ""}><span class="dot ok">●</span><span><b>${label}</b> <span class="sub">${found.length > 1 ? "one of " + found.length + " on your network" : "on your network"}</span></span><span class="v">${esc(f.addr)}</span></button>`).join("")}</div>
          <p class="sub">${found.length > 1 ? "Press the one to install on." : "Press it to go on."} <button class="link" id="rescan" type="button">Look again</button></p>`;
        else if (S.searched) search = `<div class="alert" role="status"><p>${S.local_net_denied
            ? "<b>macOS has not let the Pung Installer onto your network yet.</b> Open System Settings, Privacy &amp; Security, <b>Local Network</b>, switch on <b>Pung Installer</b>, then look again."
            : `<b>No ${what} found on this network.</b> Is it switched on${move() ? "" : ", in Standalone mode"}, and on the same network (Wi-Fi or cable) as this computer?`}</p>
            <div class="row"><button class="btn" id="rescan" type="button">Look again</button></div></div>`;
        else search = "";
        if (move()) return `<p class="kicker">Step 1</p><h1>Find your Move</h1>
          <p class="lead">Turn your Move on, with Schwung running, on the same network as this computer. The installer looks for it.</p>
          ${search}
          <form id="find" class="field"><label for="addr">Or type its name or address</label>
            <div class="row"><input id="addr" type="text" value="${a}" autocomplete="off" spellcheck="false" ${busy ? "disabled" : ""}>
            <button class="btn primary" type="submit" ${busy ? "disabled" : ""}>${busy ? spin + " Looking…" : "Find it"}</button></div></form>
          ${err}
          <div class="row"><button class="btn ghost" id="where" type="button">Not a Move</button></div>`;
        return `<p class="kicker">Step 1</p><h1>Find your Push</h1>
          <p class="lead">Turn your Push 3 on in Standalone mode, on the same network as this computer. The installer looks for it.</p>
          ${search}
          <form id="find" class="field"><label for="addr">Or type its name or address</label>
            <div class="row"><input id="addr" type="text" value="${a}" autocomplete="off" spellcheck="false" ${busy ? "disabled" : ""}>
            <button class="btn primary" type="submit" ${busy ? "disabled" : ""}>${busy ? spin + " Looking…" : "Find it"}</button></div></form>
          ${err}
          ${other ? `<div class="row">${other}</div>` : ""}`;
      }
      case "code":
      case "adding": {
        const adding = S.phase === "adding";
        return `<p class="kicker">Step 2</p><h1>Let this computer in</h1>
          <p class="lead">Your Move shows a six-digit code on its screen now. Typing it here proves you are at the Move; the Move then lets this computer in. This happens once.</p>
          <form id="code-form" class="field"><label for="code">The code on the Move's screen</label>
            <div class="row"><input id="code" type="text" inputmode="numeric" pattern="[0-9]*" maxlength="6" autocomplete="one-time-code" spellcheck="false" ${adding ? "disabled" : ""}>
            <button class="btn primary" type="submit" ${adding ? "disabled" : ""}>${adding ? spin + " Letting it in…" : "Let it in"}</button></div></form>
          ${err}
          ${adding ? `<div class="wait">${spin}<span>Waiting for your Move to let this computer in.</span></div>` : `<p class="sub">No code on the screen, or it has gone? <button class="link" id="again" type="button">Find it again</button> shows a new one.</p>`}
          <div class="row"><button class="btn ghost" id="back" type="button">Back</button></div>`;
      }
      case "key":
      case "waiting":
        return `<p class="kicker">Step 2</p><h1>Let this computer in</h1>
          <p class="lead">Your Push lets a computer in once you allow it, on the Push. This happens once.</p>
          <ol class="how">
            <li><div><p>Copy this computer's key.</p>
              <div class="key"><code id="pub">${esc(S.pubkey)}</code><button class="btn" id="copy" type="button">Copy</button></div></div></li>
            <li><div><p>Open your Push's key page, paste the key there and save it.</p>
              <div class="row"><a class="btn" href="http://${a}/ssh" target="_blank" rel="noopener">Open ${a}/ssh ↗</a></div></div></li>
            <li><div><p>On the Push, press <kbd>Shift</kbd> + <kbd>Select</kbd> + <kbd>Preferences</kbd> (the gear) to allow it.</p></div></li>
          </ol>
          ${err}
          <div class="wait">${spin}<span>Waiting for your Push to let this computer in. This page goes on by itself.</span></div>
          <div class="row"><button class="btn ghost" id="back" type="button">Back</button></div>`;
      case "inspecting":
        return `<p class="kicker">Step 3</p><h1>Looking at your ${move() ? "Move" : "Push"}</h1><div class="wait">${spin}<span>Reading what is installed on ${a}…</span></div>`;
      case "ready":
        return move() ? readyMove(err) : mac() ? readyMac(err) : ready();
      case "installing":
        return installing();
      case "done":
        return move() ? doneMove() : mac() ? doneMac() : done();
      case "failed":
        if (move() && S.removing) return `<p class="kicker">Pung Sync</p><h1>The removal did not finish</h1>${steps()}${err}
          <p class="sub">Try again: each step looks at what is on the Move first, so nothing is done twice.</p>
          <div class="row"><button class="btn primary" id="remove-move-again" type="button">Try again</button><button class="btn ghost" id="recheck" type="button">Look at the Move again</button></div>`;
        return `<p class="kicker">Step ${n("install")}</p><h1>Something went wrong</h1>${steps()}${err}
          <p class="sub">Nothing was left half done: Pung stays as it was until a new one is in place. Try again, or ask on the Pung page.</p>
          <div class="row"><button class="btn primary" id="install" type="button">Try again</button><button class="btn ghost" id="recheck" type="button">${mac() ? `Look at this ${here()} again` : move() ? "Look at the Move again" : "Look at the Push again"}</button></div>`;
    }
    return "";
  }

  function plan() {
    const p = S.push || {}, m = S.manifest || {}, l = S.latest;
    const needPH = !p.push_hack_ok || !p.remote_script;
    const pungAct = !p.pung ? "install" : l && l.version !== p.pung ? "update" : "reinstall";
    return { p, m, l, needPH, pungAct };
  }

  // said where the player decides, not only on pung.live's legal page (the owner, 2026-12-02)
  const RISK = `<p class="sub">You install Pung and Push Hack on your Push at your own risk. <a href="https://pung.live/legal.html#using" target="_blank" rel="noopener">What that means ↗</a></p>`;

  // after an Ableton update: Push Hack and Pung are on the Push, switched off (reactivate.go)
  function readyReactivate() {
    const p = S.push || {};
    const names = { "push-manager": "Push Manager", "push-catalog": "Push Hack Catalog", "push-display": "Push Display", pung: "Pung" };
    const rows = (p.dormant || []).map((id) => `<div><span class="dot add">↺</span><span><b>${esc(names[id] || id)}</b> <span class="sub">on your Push, switched off</span></span><span class="v">back on</span></div>`);
    return `<p class="kicker">Step 3</p><h1>Ableton's update switched Pung off</h1>
      <p class="lead">Found at <b>${esc(p.addr)}</b>${p.firmware ? ` <span class="sub">(system ${esc(p.firmware)})</span>` : ""}. An update of the Push's own software leaves everything of Pung's on the Push &mdash; your instruments, sounds, ROMs and settings &mdash; and switches it off. One press switches it back on; nothing is downloaded.</p>
      ${S.updated ? `<div class="alert note"><p>The Push has a new identity on the network since its update. It is the same Push: the installer recognised it.</p></div>` : ""}
      <div class="have">${rows.join("")}</div>
      <div class="alert note"><p><b>Save your Set first.</b> Live restarts once while Push Hack comes back, and reopens your Set.</p></div>
      ${RISK}
      <div class="row"><button class="btn primary" id="reactivate" type="button">Switch Pung back on</button>
        <button class="btn ghost" id="back" type="button">Another Push</button></div>`;
  }

  function ready() {
    if ((S.push || {}).reactivate) return readyReactivate();
    const { p, m, l, needPH, pungAct } = plan();
    const rows = [];
    rows.push(p.push_hack_ok
      ? `<div><span class="dot ok">✓</span><span><b>Push Hack</b> <span class="sub">the framework Pung runs on</span></span><span class="v">${esc(p.push_hack || "installed")}</span></div>`
      : `<div><span class="dot add">+</span><span><b>Push Hack</b> <span class="sub">the framework Pung runs on: installed first</span></span><span class="v">${esc(m.push_hack && m.push_hack.version)}</span></div>`);
    if (p.push_hack_ok && !p.remote_script) rows.push(`<div><span class="dot add">+</span><span><b>PushHack Remote Script</b> <span class="sub">how Pung reaches Live</span></span><span class="v">added</span></div>`);
    rows.push(!p.pung
      ? `<div><span class="dot add">+</span><span><b>Pung</b> <span class="sub">not installed yet</span></span><span class="v">${l ? esc(l.version) : "…"}</span></div>`
      : pungAct === "update"
        ? `<div><span class="dot up">↑</span><span><b>Pung</b> <span class="sub">${esc(p.pung)} installed, a newer one is out</span></span><span class="v">${esc(p.pung)} → ${esc(l.version)}</span></div>`
        : `<div><span class="dot ok">✓</span><span><b>Pung</b> <span class="sub">the newest, ${p.pung_running ? "running" : "installed"}</span></span><span class="v">${esc(p.pung)}</span></div>`);
    const label = !l ? "Install Pung" : pungAct === "install" ? `Install Pung ${esc(l.version)}` : pungAct === "update" ? `Update Pung to ${esc(l.version)}` : `Install Pung ${esc(l.version)} again`;
    const notes = [];
    if (needPH && !p.push_hack_ok) notes.push(`<p><b>Save your Set first.</b> Installing Push Hack restarts the Push's own software once, Live with it.</p>`);
    if (p.pung) notes.push(`<p>Pung restarts while it is replaced: its devices in your Set pause for a few seconds. Your sounds, ROMs and settings stay.</p>`);
    return `<p class="kicker">Step 3</p><h1>Your Push</h1>
      <p class="lead">Found at <b>${esc(p.addr)}</b>${p.firmware ? ` <span class="sub">(system ${esc(p.firmware)})</span>` : ""}. This is what the installer will do:</p>
      <div class="have">${rows.join("")}</div>
      ${notes.length ? `<div class="alert note">${notes.join("")}</div>` : ""}
      ${l ? "" : `<p class="sub">${spin} ${S.latest_err ? esc(S.latest_err) : "Asking pung.live for the newest Pung…"}</p>`}
      ${share("push")}
      ${RISK}
      ${S.removed ? `<div class="alert ok" id="push-removed"><p><b>Pung was removed from this Push${S.removed_all ? ", with everything it kept" : ""}.</b> ${S.removed_all ? "Its sounds, ROMs and settings went too, and this computer's key." : "Your sounds, ROMs and settings stay on the Push, for a later install."} Its place in your Pung account went with it; take it out of your account on <a href="https://pung.live/deployments.html" target="_blank" rel="noopener">Deployments ↗</a> too. Pung's devices in your Sets are silent until Pung is installed again; Push Hack stays.</p></div>` : ""}
      <div class="row"><button class="btn primary" id="install" type="button" ${l ? "" : "disabled"}>${label}</button>
        ${p.pung ? `<button class="btn ghost" id="remove-push" type="button">Remove Pung from this Push</button>` : ""}
        <button class="btn ghost" id="back" type="button">Another Push</button></div>`;
  }

  // share: what this machine may ask, why it is worth a Yes, and what stays the player's: the same
  // promise on every installer (the owner, 2026-12-04: "why and value, and privacy confirmation")
  function share(kind) {
    const ask = kind === "pc"
      ? `<p><b>Why Windows asks.</b> Two things need its approval, once: the plugin goes where Live and every other VST3 host look for one, and Pung gets its own rule in Windows' firewall, so your other Pungs (your Push, a Mac) reach this PC at home and your instruments' firmware, sounds and presets stay in step by themselves &mdash; nothing to copy by hand. Pung opens that door only on a network you registered as home, and only to your own Pungs.</p>`
      : kind === "linux"
        ? `<p><b>Your other Pungs.</b> Once you sign in on pung.live on this computer, it joins your account, and your other Pungs (your Push, a Mac, a PC) and this one keep your instruments' firmware, sounds and presets in step by themselves &mdash; nothing to copy by hand. Pung opens its door only on a network you registered as home, and only to your own Pungs. A firewall of your own (ufw, firewalld) may need to let Pung's port through, as for any program that is called at home.</p>`
      : kind === "mac"
        ? `<p><b>Why macOS may ask.</b> Once you sign in, macOS may ask whether Pung may find devices on your local network. Allow it: that is how your other Pungs (your Push, a PC) and this Mac keep your instruments' firmware, sounds and presets in step by themselves &mdash; nothing to copy by hand. Pung opens its door only on a network you registered as home, and only to your own Pungs.</p>`
        : `<p><b>Your other Pungs.</b> When you sign in on pung.live and add this Push, it joins your account. Only a Push that belongs to another account already asks first, on its own screen, so that nobody else on your network can take yours; press Yes there. From then on your other Pungs (a Mac, a PC) and the Push keep your instruments' firmware, sounds and presets in step by themselves &mdash; nothing to copy by hand.</p>`;
    return `<div class="alert note share">${ask}
      <p><b>Your privacy.</b> Nothing of yours leaves your home network unless you choose to share it. Until you sign in on pung.live, your Pungs exchange nothing at all; after it, your firmware and sounds go only to your own Pungs, never to anybody else, and your presets and stacks reach other players only if you switch sharing on in Setup.</p></div>`;
  }

  // ---- an Ableton Move ------------------------------------------------------------------------------
  function readyMove(err) {
    const m = S.move || {}, v = moveV();
    const back = `<button class="btn ghost" id="back" type="button">Another Move</button>`;
    if (!m.schwung_ok) {
      return `<p class="kicker">Step 3</p><h1>Schwung is not on this Move</h1>
        <p class="lead">Found at <b>${esc(m.addr)}</b>${m.firmware ? ` <span class="sub">(system ${esc(m.firmware)})</span>` : ""}.</p>
        <div class="alert" role="alert"><p>Pung keeps Schwung's instruments and presets in step, so Schwung goes first. Install it with its own installer, then run this one again.</p>
        <div class="row"><a class="btn" href="https://github.com/charlesvestal/schwung" target="_blank" rel="noopener">Schwung ↗</a></div></div>
        <div class="row">${back}</div>`;
    }
    if (m.boot_select && !m.schwung_active) {
      return `<p class="kicker">Step 3</p><h1>Schwung is off on this Move</h1>
        <p class="lead">Found at <b>${esc(m.addr)}</b> with Schwung ${esc(m.schwung)}.</p>
        <div class="alert" role="alert"><p>An Ableton update turns Schwung off until Schwung's installer repairs it; Pung Sync starts with Schwung. Run Schwung's installer, then this one again. Your files on the Move are all still there.</p>
        <div class="row"><a class="btn" href="https://github.com/charlesvestal/schwung-installer/releases/latest" target="_blank" rel="noopener">Schwung's installer ↗</a></div></div>
        <div class="row">${back}</div>`;
    }
    if (!m.services) {
      // (a Pung Sync from before, started through its boot target, keeps running as it is until Schwung is updated)
      return `<p class="kicker">Step 3</p><h1>Schwung needs an update first</h1>
        <p class="lead">Found at <b>${esc(m.addr)}</b> with Schwung ${esc(m.schwung)}.</p>
        <div class="alert" role="alert" id="schwung-old"><p>Pung Sync runs as a background service of Schwung's, which Schwung has from <b>1.10</b> on. Update Schwung on your Move (its own update), then press <b>Look again</b>.${m.pung ? ` The Pung Sync ${esc(m.pung)} on this Move keeps running as it is until then.` : ""}</p>
        <div class="row"><a class="btn" href="https://github.com/charlesvestal/schwung-installer/releases/latest" target="_blank" rel="noopener">Schwung's installer ↗</a><button class="btn ghost" id="recheck" type="button">Look again</button></div></div>
        <div class="row">${m.pung ? `<button class="btn ghost" id="remove-move" type="button">Remove Pung Sync from this Move</button>` : ""}${back}</div>`;
    }
    const act = !m.pung ? "install" : m.pung !== v ? "update" : "reinstall";
    const rows = [];
    rows.push(`<div><span class="dot ok">✓</span><span><b>Schwung</b> <span class="sub">plays the instruments on this Move</span></span><span class="v">${esc(m.schwung)}</span></div>`);
    rows.push(!m.pung
      ? `<div><span class="dot add">+</span><span><b>Pung Sync</b> <span class="sub">the sync, beside Schwung: not installed yet</span></span><span class="v">${esc(v)}</span></div>`
      : act === "update"
        ? `<div><span class="dot up">↑</span><span><b>Pung Sync</b> <span class="sub">${esc(m.pung)} installed, a newer one is out</span></span><span class="v">${esc(m.pung)} → ${esc(v)}</span></div>`
        : `<div><span class="dot ok">✓</span><span><b>Pung Sync</b> <span class="sub">${m.pung_running ? "running" : "installed, not running"}</span></span><span class="v">${esc(m.pung)}</span></div>`);
    rows.push(m.synced
      ? `<div><span class="dot ok">✓</span><span><b>Starts with the Move</b> <span class="sub">a background service of Schwung's: Schwung Manager runs it</span></span><span class="v">on</span></div>`
      : `<div><span class="dot add">+</span><span><b>Starts with the Move</b> <span class="sub">as a background service of Schwung's: Schwung Manager starts it with the Move and looks after it. Its switch is in Schwung Manager, under Modules, Pung Sync</span></span><span class="v">${m.service && m.service !== "not_enabled" ? esc(m.service.replace("_", " ")) : "added"}</span></div>`);
    // a Pung Sync up to 0.15.0 started through a boot target of its own: the service takes it away
    if (m.boot_target) rows.push(`<div id="boot-before"><span class="dot up">↑</span><span><b>The boot target of before goes</b> <span class="sub">"Schwung + Pung Sync" is no longer needed: your Move starts into Schwung, as it does now, and Schwung starts Pung Sync</span></span><span class="v">removed</span></div>`);
    const label = act === "install" ? `Install Pung Sync ${esc(v)}` : act === "update" ? `Update Pung Sync to ${esc(v)}` : `Install Pung Sync ${esc(v)} again`;
    const gone = S.removed ? `<div class="alert ok" id="move-removed"><p><b>Pung Sync was removed from this Move.</b> Schwung, your presets and every file in Schwung's folders stay. Pung Sync's own folder went with it, its place in your account too: a later install joins by your sign-in again. Take it out of your account on <a href="https://pung.live/deployments.html" target="_blank" rel="noopener">Deployments ↗</a>, where it is still listed.</p></div>` : "";
    return `<p class="kicker">Step 3</p><h1>Your Move</h1>
      <p class="lead">Found at <b>${esc(m.addr)}</b>${m.firmware ? ` <span class="sub">(system ${esc(m.firmware)})</span>` : ""}. Nothing of Schwung's is changed, and nothing needs root. This is what the installer will do:</p>
      <div class="have">${rows.join("")}</div>
      ${gone}${err}
      <div class="alert note"><p>Nothing restarts: your Move keeps playing while Pung Sync goes on.</p></div>
      <p class="sub">You install Pung on your Move at your own risk. <a href="https://pung.live/legal.html#using" target="_blank" rel="noopener">What that means ↗</a></p>
      <div class="row"><button class="btn primary" id="install" type="button">${label}</button>${m.pung ? `<button class="btn ghost" id="remove-move" type="button">Remove Pung Sync from this Move</button>` : ""}${back}</div>`;
  }

  function doneMove() {
    const m = S.move || {};
    const at = m.ip4 || m.addr, here = at + ":7720";
    const items = [];
    items.push(`<div class="item"><span class="n">1</span><div><p><b>Connect it on pung.live.</b> Your Move answers at <b>${esc(at)}</b>, port 7720. This button hands the address to the Deployments page, nothing to type. Signed in, add it there: it joins your account.</p>
      <div class="row"><a class="btn primary" href="https://pung.live/deployments.html#add=${encodeURIComponent(here)}" target="_blank" rel="noopener">Connect it on pung.live ↗</a></div></div></div>`);
    items.push(`<div class="item"><span class="n">2</span><div><p><b>That is all.</b> From then on your instruments' firmware, samples and presets stay in step between this Move and your other Pungs, by themselves.</p>
      <p class="sub">Only a Move that belongs to another account already asks first: open Schwung's Tools (hold <b>Shift</b> and press step button 13), pick <b>Pung</b>, and press the green pads for Yes.</p></div></div>`);
    items.push(`<div class="item"><span class="n">3</span><div><p><b>Your Move Sets in Live,</b> and everything else Pung Sync for Ableton Move does: <a href="https://pung.live/move.html" target="_blank" rel="noopener">the guide ↗</a> and <a href="https://pung.live/move-faq.html" target="_blank" rel="noopener">questions and answers ↗</a>. Both are on your Move's own Pung Sync page too.</p></div></div>`);
    return `<p class="kicker">Done</p><h1>Pung Sync ${esc(m.pung)} is on your Move</h1>${steps()}
      <div class="alert ok"><p>Pung Sync runs beside Schwung ${esc(m.schwung)}, as its background service, and starts with the Move. Its switch and its log are in Schwung Manager, under Modules, Pung Sync. Schwung plays the instruments and keeps its own store; Pung Sync keeps their files and your presets in step. You can close the installer, or keep it for the steps below.</p></div>
      <div class="next">${items.join("")}</div>
      <div class="row"><button class="btn ghost" id="quit" type="button">Close the installer</button></div>`;
  }

  // ---- this Mac --------------------------------------------------------------------------------
  function readyMac(err) {
    const m = S.mac || {}, l = S.latest, lm = l && (pc() ? l.windows : lx() ? (l.linux && l.linux[m.arch] && Object.assign({ version: l.linux.version }, l.linux[m.arch])) : l.macos);
    const back = `<button class="btn ghost" id="where" type="button">A Push instead</button>`;
    if (!m.supported) {
      return `<p class="kicker">Step 1</p><h1>Pung does not run on this ${here()}</h1>
        <div class="alert" role="alert"><p>${esc(m.why)}</p></div>
        <p class="sub">Pung on a Push 3 needs nothing of this computer but the installer.</p><div class="row">${back}</div>`;
    }
    const act = !m.pung ? "install" : lm && lm.version !== m.pung ? "update" : "reinstall";
    const rows = [];
    rows.push(lx()
      ? `<div><span class="dot ok">✓</span><span><b>Linux</b> <span class="sub">64-bit Intel, AMD or Arm, glibc ${esc("2.35")} or later</span></span><span class="v">${esc(m.os)}</span></div>`
      : pc()
      ? `<div><span class="dot ok">✓</span><span><b>Windows</b> <span class="sub">64-bit Intel or AMD, Windows 10 (1809) or later</span></span><span class="v">${esc(m.os)}</span></div>`
      : `<div><span class="dot ok">✓</span><span><b>macOS</b> <span class="sub">Apple silicon, ${esc("14.4")} or later</span></span><span class="v">${esc(m.os)}</span></div>`);
    if (lx()) rows.push(m.live
      ? `<div><span class="dot ok">✓</span><span><b>A VST3 host</b> <span class="sub">where Pung's instruments appear as plugins</span></span><span class="v">${esc(m.live)}</span></div>`
      : `<div><span class="dot">–</span><span><b>A VST3 host</b> <span class="sub">none found, such as REAPER: until there is one, the Rack plays Pung's instruments without a DAW</span></span><span class="v"></span></div>`);
    else rows.push(m.live
      ? `<div><span class="dot ok">✓</span><span><b>Ableton Live</b> <span class="sub">${m.live_open ? "open now" : "where Pung's devices appear"}</span></span><span class="v">${esc(m.live.replace(/^Ableton /, ""))}</span></div>`
      : `<div><span class="dot">–</span><span><b>Ableton Live</b> <span class="sub">${pc() ? "not found" : "not found in Applications"}: Pung's devices need it</span></span><span class="v"></span></div>`);
    if (pc()) rows.push(m.webview
      ? `<div><span class="dot ok">✓</span><span><b>WebView2</b> <span class="sub">Windows' own, where a device's window opens</span></span><span class="v">${esc(m.webview)}</span></div>`
      : `<div><span class="dot">–</span><span><b>WebView2</b> <span class="sub">not found: devices play, their windows stay empty until Microsoft Edge's WebView2 is installed</span></span><span class="v"></span></div>`);
    rows.push(!m.pung
      ? `<div><span class="dot add">+</span><span><b>Pung</b> <span class="sub">not installed yet</span></span><span class="v">${lm ? esc(lm.version) : "…"}</span></div>`
      : act === "update"
        ? `<div><span class="dot up">↑</span><span><b>Pung</b> <span class="sub">${esc(m.pung)} installed, a newer one is out</span></span><span class="v">${esc(m.pung)} → ${esc(lm.version)}</span></div>`
        : `<div><span class="dot ok">✓</span><span><b>Pung</b> <span class="sub">${lm ? "the newest, " : ""}${m.running ? "running" : "installed, not running"}</span></span><span class="v">${esc(m.pung)}</span></div>`);
    const label = !lm ? "Install Pung" : act === "install" ? `Install Pung ${esc(lm.version)}` : act === "update" ? `Update Pung to ${esc(lm.version)}` : `Install Pung ${esc(lm.version)} again`;
    const notes = [];
    if (m.pung && m.live_open) notes.push(`<p>Live is open. Pung restarts while it is replaced: its devices in your Set pause for a few seconds and come back by themselves, as they were.</p>`);
    else if (m.pung) notes.push(`<p>Your sounds, samples, installed instruments and settings stay.</p>`);
    const gone = S.removed ? `<div class="alert ok"><p>Pung was removed from this ${here()}. Your sounds and settings are still in its folder, for the next time; its place in your Pung account went with it (a new install joins by your sign-in). Take it out of your account on <a href="https://pung.live/deployments.html" target="_blank" rel="noopener">Deployments ↗</a>, where it is still listed.</p></div>` : "";
    const none = l && !lm ? `<div class="alert" role="alert"><p>Pung ${esc(l.version)} has no package for a ${here()}. Try again when a newer Pung is out.</p></div>` : "";
    return `<p class="kicker">Step 1</p><h1>This ${here()}</h1>
      <p class="lead">${pc()
        ? "Pung goes into your own folders. Windows asks for your approval once, when you press Install (below: why)."
        : lx() ? "Pung goes into your own home folder; nothing asks for a password."
        : "Pung goes into your own Library folder; nothing asks for a password."} This is what the installer will do:</p>
      <div class="have">${rows.join("")}</div>
      ${gone}${none}${err}
      ${notes.length ? `<div class="alert note">${notes.join("")}</div>` : ""}
      ${m.pung ? "" : `<label class="opt"><input type="checkbox" id="opt-rack"${rackPick === false ? "" : " checked"}>
        <span><b>Play without a DAW too.</b> The Rack is already in the Pung being installed &mdash; nothing more to fetch.
        ${lx() ? `This decides whether it <b>starts playing through this computer's sound when Pung starts</b>, beside your other
        programs (PipeWire or PulseAudio share it), so that you can play any MIDI keyboard without a DAW. Say no and the Rack is
        simply off, with its switch on Pung's own page.` : `This decides whether it <b>takes this ${here()}'s audio device when it starts</b>, so that you can play any MIDI keyboard
        without a DAW. While it holds the device, Live may not have it; say no and the Rack is simply off, with its switch on
        Pung's own page.`}</span></label>`}
      ${share(pc() ? "pc" : lx() ? "linux" : "mac")}
      ${l ? "" : `<p class="sub">${spin} Asking pung.live for the newest Pung…</p>`}
      <div class="row"><button class="btn primary" id="install" type="button" ${lm ? "" : "disabled"}>${label}</button>
        ${m.pung ? `<button class="btn ghost" id="remove-mac" type="button">Remove Pung from this ${here()}</button>` : ""}${back}</div>`;
  }

  function doneMac() {
    const m = S.mac || {};
    const port = m.port || 7720;
    const items = [];
    if (lx()) items.push(`<div class="item"><span class="n">1</span><div><p><b>${m.live ? "Open " + esc(m.live) + "." : "Open a VST3 host, such as REAPER."}</b> Pung's instruments are in its list of plugins, each as &ldquo;&hellip; (Pung)&rdquo;: VST3 hosts look in your <code>~/.vst3</code> folder.</p>
      <p class="sub">Not there? Ask the host to scan its plugins again (in REAPER: Preferences, Plug-ins, VST, Re-scan).</p></div></div>`);
    else items.push(`<div class="item"><span class="n">1</span><div><p><b>${m.live_open ? "Restart Live once." : "Start Ableton Live."}</b> Pung's devices are in Live's browser under Plug-Ins, in the folder Pung: one for every module.${m.live_open ? " Save your Set first." : ""}</p>
      <p class="sub">Not there? In Live's Settings, under Plug-Ins, turn on "Use VST3 Plug-In System Folders" and press Rescan.</p></div></div>`);
    items.push(`<div class="item"><span class="n">2</span><div><p><b>Add instruments.</b> Pung's page on this ${here()} installs them in one press; pung.live shows every one.</p>
      <div class="row"><a class="btn" href="http://127.0.0.1:${port}/#modules" target="_blank" rel="noopener">Pung on this ${here()} ↗</a><a class="btn" href="https://pung.live/instruments/" target="_blank" rel="noopener">Instruments on pung.live ↗</a></div></div></div>`);
    // Pung.app goes into ~/Applications whether or not the Rack was asked
    // for (mac_darwin.go), so it is said either way: an application that
    // appears unannounced is one the player did not install on purpose.
    if (lx()) items.push(`<div class="item"><span class="n">3</span><div><p><b>Play without a DAW.</b> ${S.rack ? "The Rack is on: plug in a MIDI keyboard, add a chain, and play. It also has a keyboard of its own." : "The Rack is off: switch it on in Pung's own page when you want to play without a DAW."}</p>
      <div class="row"><a class="btn" href="http://127.0.0.1:${port}/#rack" target="_blank" rel="noopener">The Rack ↗</a></div></div></div>`);
    else if (!pc()) items.push(S.rack
      ? `<div class="item"><span class="n">3</span><div><p><b>Play without a DAW.</b> The Rack is on: plug in a MIDI keyboard, add a chain, and play. It also has a keyboard of its own.</p>
      <p><b>Pung is in your Applications folder.</b> Open it there and the Rack is the window; Pung itself goes on playing in the background when you close it.</p>
      <div class="row"><a class="btn" href="http://127.0.0.1:${port}/#rack" target="_blank" rel="noopener">The Rack in a browser ↗</a></div></div></div>`
      : `<div class="item"><span class="n">3</span><div><p><b>Pung is in your Applications folder.</b> Open it there to see everything on this Mac &mdash; its instruments, its sounds, its settings &mdash; without a browser. It is a window onto Pung, which plays on whether it is open or not.</p>
      <p class="sub">It is also the way to play without a DAW, if you change your mind: <b>Rack on</b> in that window, or on Pung's own page.</p>
      <div class="row"><a class="btn" href="http://127.0.0.1:${port}/" target="_blank" rel="noopener">Pung on this ${here()} ↗</a></div></div></div>`);
    return `<p class="kicker">Done</p><h1>Pung ${esc(m.pung)} is on this ${here()}</h1>${steps()}
      <div class="alert ok"><p>Pung runs in the background and ${pc() ? "starts when you sign in to Windows" : lx() ? "starts when you sign in" : "starts with your Mac"}. You can close the installer.</p></div>
      <div class="next">${items.join("")}</div>
      <div class="row"><button class="btn ghost" id="quit" type="button">Close the installer</button></div>`;
  }

  function steps() {
    if (!S.steps || !S.steps.length) return "";
    return `<ul class="steps">${S.steps.map((s) => `<li class="${s.state}"><span class="s">${s.state === "doing" ? spin : s.state === "done" ? "✓" : "✕"}</span><span>${esc(s.text)}</span></li>`).join("")}</ul>`;
  }

  function installing() {
    const t = S.dl_total, d = S.dl_done;
    // a status strip: the verb, a meter, the figure (docs/WAITING.md in core)
    const dl = d > 0 && t > 0 && d < t ? `<div class="wt-strip" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow="${Math.round((100 * d) / t)}">
      <span class="wt-state">${spin}Downloading</span><span class="wt-meter"><i style="width:${((100 * d) / t).toFixed(1)}%"></i></span><span class="wt-fig">${mb(d)} of ${mb(t)}</span></div>` : "";
    return `<p class="kicker">Step ${n("install")}</p><h1>${S.removing ? (move() ? "Removing Pung Sync" : "Removing Pung") : "Installing"}</h1>${steps()}${dl}
      <p class="sub">${mac() ? "Keep this page open. It takes a minute." : move() ? "Keep the Move on and this page open. It takes a minute." : "Keep the Push on and this page open. It takes a minute or two."}</p>`;
  }

  // restartStrip: Live restarting, as every surface says a hold (docs/WAITING.md in core): what happens now, its time,
  // late past five minutes, and what not to touch
  function restartStrip() {
    const s = S.live_since ? Math.max(0, Math.round(Date.now() / 1000 - S.live_since)) : 0;
    const late = s > 300;
    const fig = late ? "taking longer than usual, still working" : `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
    return `<div class="wt-strip" role="status"><span class="wt-state">${spin}${esc(S.live_phase || "Pung is starting again")}</span><span class="wt-meter moving"><i></i></span><span class="wt-fig">${fig}</span></div>
      <p class="sub">Don't press anything on the Push until Live is back. It usually takes a few minutes; Live's question is answered from here.</p>`;
  }

  let vst3Turned = false; // the last step turned VST3 scanning on (vst3.go)
  function done() {
    const p = S.push || {}, did = S.did || [];
    const port = p.pung_port || 7720;
    if (did.includes("reactivated")) {
      const live = S.live_ready
        ? `<div class="alert ok"><p>Push Hack and Pung run again, and Live is back with your Set. You can close the installer.</p></div>`
        : `<div class="alert"><p>Push Hack and Pung run again, but Live did not answer Pung yet. On the Push, in Live's settings: MIDI → Control Surface, choose <b>PushHack</b>.</p></div>`;
      return `<p class="kicker">Done</p><h1>Pung is back on</h1>${steps()}${live}
        <div class="next"><div class="item"><span class="n">1</span><div><p><b>The next time Ableton offers an update,</b> Pung's own page can get the Push ready for it first: Setup, <i>Before an Ableton update</i>. It is not needed; it is the safer way.</p>
          <div class="row"><a class="btn" href="http://${esc(p.addr)}:${port}/#setup" target="_blank" rel="noopener">Pung on your Push ↗</a></div></div></div></div>
        <div class="row"><button class="btn ghost" id="quit" type="button">Close the installer</button></div>`;
    }
    const items = [];
    if (did.includes("push-hack")) items.push(`<div class="item"><span class="n">${items.length + 1}</span><div><p><b>Turn on the PushHack control surface.</b> On the Push, in Live's settings: MIDI → Control Surface, choose <b>PushHack</b>. Pung reads Live's tracks and devices through it.</p></div></div>`);
    // Live's VST3 scanning off (a factory-reset Push): Live would load no Pung device, so this step turns it
    // on, which restarts Live as well (vst3.go)
    const v3 = p.vst3 === "off" && !S.live_restarted;
    items.push(`<div class="item"><span class="n">${items.length + 1}</span><div>${v3
      ? `<p><b>Turn on VST3 scanning.</b> Live on this Push does not load VST3 plugins yet, so Pung's devices would say "has no parameters". This turns it on in Live's settings; the installer saves your Set first, Live restarts and reopens it.</p>`
      : `<p><b>Restart Live once,</b> so Pung's devices appear in Push's browser. Save your Set first; Live reopens it.</p>`}
      <div class="row">${S.live_restarted ? `<p class="done-line">✓ ${p.vst3 === "on" && vst3Turned ? "VST3 scanning is on and Live restarted." : "Live restarted."} Pung's devices are in Push's browser.</p>` : `<button class="btn primary" id="restart" type="button" ${S.live_restarting ? "disabled" : ""}>${S.live_restarting ? spin + (v3 ? " Turning it on…" : " Restarting…") : v3 ? "Turn on VST3 scanning (Live restarts)" : "Restart Live now"}</button>${S.live_restarting ? restartStrip() : ""}`}</div></div></div>`);
    // the Push's address, read on the Push: the one thing a player cannot find without knowing what a
    // router is (a player on Discord, 2026-12-02, with push.local that did not resolve). Handed to
    // pung.live's Deployments page the way Pung's own page hands it over (#add=, pushlink.js: arrived).
    const at = p.ip4 || p.addr, here = at + (port !== 7720 ? ":" + port : "");
    items.push(`<div class="item"><span class="n">${items.length + 1}</span><div><p><b>Connect it on pung.live.</b> Your Push answers at <b>${esc(at)}</b>, port ${port}: keep that address, it is what the Deployments page asks for. This button hands it over, nothing to type.</p>
      <div class="row"><a class="btn primary" href="https://pung.live/deployments.html#add=${encodeURIComponent(here)}" target="_blank" rel="noopener">Connect it on pung.live ↗</a></div></div></div>`);
    items.push(`<div class="item"><span class="n">${items.length + 1}</span><div><p><b>Add instruments.</b> Pung's page on your Push, or pung.live, installs them in one press.</p>
      <div class="row"><a class="btn" href="http://${esc(p.addr)}:${port}/#modules" target="_blank" rel="noopener">Pung on your Push ↗</a><a class="btn" href="https://pung.live/instruments/" target="_blank" rel="noopener">Instruments on pung.live ↗</a></div></div></div>`);
    return `<p class="kicker">Done</p><h1>Pung ${esc(p.pung)} is on your Push</h1>${steps()}
      <div class="alert ok"><p>Pung runs on your Push${p.push_hack ? `, on Push Hack ${esc(p.push_hack)}` : ""}. You can close the installer, or keep it for the steps below.</p></div>
      <div class="next">${items.join("")}</div>
      <div class="row"><button class="btn ghost" id="quit" type="button">Close the installer</button></div>`;
  }

  function wire() {
    const on = (id, f) => { const el = $(id); if (el) el.onclick = f; };
    if ($("find")) $("find").onsubmit = (e) => { e.preventDefault(); act("find", { addr: $("addr").value }); };
    if ($("code-form")) $("code-form").onsubmit = (e) => { e.preventDefault(); act("code", { code: $("code").value }); };
    on("again", () => act("find", { addr: S.addr }));
    on("pick-move", () => act("target", { target: "move" }));
    on("forget", () => act("forget"));
    on("back", () => act("back"));
    on("install", () => {
      const r = document.getElementById("opt-rack");
      act("install", r ? { rack: r.checked } : {});
    });
    on("recheck", () => act("recheck"));
    on("rescan", () => act("discover"));
    document.querySelectorAll(".pick-push").forEach((b) => { b.onclick = () => act("find", { addr: b.dataset.addr }); });
    // the find step looks for Pushes (or a Move) by itself, once for each (discover.go)
    if (S.phase === "find" && (S.target === "push" || S.target === "move") && !S.searched && !S.scanning && searchedFor !== S.target) { searchedFor = S.target; call("discover").catch(() => {}); }
    on("reactivate", () => act("reactivate"));
    on("copy", async () => {
      try { await navigator.clipboard.writeText(S.pubkey); } catch (e) {
        const r = document.createRange(); r.selectNodeContents($("pub")); const sel = getSelection(); sel.removeAllRanges(); sel.addRange(r); document.execCommand("copy");
      }
      $("copy").textContent = "Copied ✓";
      setTimeout(() => { if ($("copy")) $("copy").textContent = "Copy"; }, 2000);
    });
    on("restart", () => {
      const v3 = (S.push || {}).vst3 === "off";
      if (!confirm(v3 ? "Turn on VST3 scanning on your Push now? Your Set is saved first; then the Push's software and Live restart, and Live reopens the Set." : "Restart Live on your Push now? Save your Set first: Live reopens it.")) return;
      vst3Turned = v3;
      act("restart-live");
    });
    on("pick-push", () => act("target", { target: "push" }));
    on("pick-mac", () => act("target", { target: "mac" }));
    on("where", () => act("target", { target: mac() || move() ? "" : "mac" }));
    const removeMove = () => {
      if (confirm("Remove Pung Sync from this Move? Schwung, your presets and every file in Schwung's folders stay, and nothing restarts.")) act("remove-move");
    };
    on("remove-move", removeMove);
    on("remove-push", async () => {
      if (!confirm("Remove Pung from this Push? Its devices in your Sets fall silent, and it leaves your Pung account. Push Hack stays.")) return;
      const all = confirm("Also remove everything Pung kept on this Push (its sounds, ROMs, settings) and this computer's key? Choose this for a Push you give away. Cancel keeps them for a later install.");
      act("remove-push", { everything: all });
    });
    on("remove-move-again", () => act("remove-move"));
    on("remove-mac", () => {
      if (confirm("Remove Pung from this " + here() + "? Its devices in your Sets stay silent until Pung is installed again. Your sounds and settings are kept; its place in your Pung account goes with it.")) act("remove-mac");
    });
    // Close waits while Live restarts (its question is answered from here) or a step runs: the button says so, and
    // the installer refuses the call itself (closeWaits in main.go) for a page that pressed it anyway
    const q = $("quit"), qWaits = S.live_restarting ? "Close waits until Live is back: its question is answered from here."
      : /ing$/.test(S.phase || "") ? "Close waits until this step is done." : "";
    if (q && qWaits) {
      q.disabled = true; q.title = qWaits;
      if (!q.nextElementSibling) q.insertAdjacentHTML("afterend", `<span class="sub">${esc(qWaits)}</span>`);
    }
    on("quit", async () => {
      try { await call("quit"); } catch (e) { return; } // refused: the state's next read says why
      closed = true; setTimeout(finished, 400);
    });
    // the key step waits by itself
    if (S.phase === "key") call("wait-key").catch(() => {});
  }

  if (!KEY) { gone(); return; }
  // the footer's report: what the installer did, saved as a file to send when asking for help (report.go)
  const rep = $("report");
  if (rep) rep.onclick = async () => {
    try {
      const r = await fetch("/api/report", { method: "POST", headers: { "X-Pung-Key": KEY } });
      const a = document.createElement("a");
      a.href = URL.createObjectURL(new Blob([await r.text()], { type: "text/plain" }));
      a.download = "pung-installer-report.txt";
      document.body.appendChild(a); a.click(); a.remove();
    } catch (e) { gone(); }
  };
  tick();
})();
