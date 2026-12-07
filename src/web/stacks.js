/* stacks.js: the Stacks section of a deployment's own page - Local (the
 * stacks your Pungs keep) beside Global (every stack players share, which is
 * the finder: scopes.js).
 *
 * A stack is what one project uses of Pung: its devices, their modules and
 * what each one holds. Local says, for each, whether this deployment can play
 * it now - every module there, every file there - and what is missing where
 * it cannot.
 *
 * Until 2026-11-30 a deployment's own page had no stack list at all (stacks
 * were pung.live's). The owner's three sections - Modules, Stacks, Presets,
 * the same words everywhere - put it here as well.
 */
(function () {
  const $ = (id) => document.getElementById(id);
  const esc = (s) => String(s == null ? "" : s).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
  const toast = (t, bad) => (window.PungToast ? PungToast(t, bad) : null);
  const ask = (t, yes, danger) => (window.PungConfirm ? PungConfirm(t, yes, danger) : Promise.resolve(true));

  const S = { kept: [], playing: null, reading: false, shots: null, names: null,
    set: null, sets: [], ways: {}, bringing: null, name: "", poll: 0 };

  // what a tile shows: an instrument's own screen and its name (the screens' index and the catalog, read once)
  function know() {
    if (!S.shots) { S.shots = {}; fetch("/screens/index.json").then((r) => (r.ok ? r.json() : {})).then((j) => { S.shots = j || {}; draw(); }).catch(() => {}); }
    if (!S.names) { S.names = {}; fetch("/api/catalog").then((r) => r.json()).then((j) => { ((j && j.modules) || []).forEach((x) => (S.names[x.id] = { name: x.name, type: x.component_type })); draw(); }).catch(() => {}); }
  }
  const KIND = { sound_generator: "Sound", audio_fx: "Audio FX", midi_fx: "MIDI FX" };
  const nameOf = (id) => (S.names && S.names[id] && S.names[id].name) || id;
  const kindOf = (id) => KIND[(S.names && S.names[id] && S.names[id].type) || ""] || "";
  function tile(id, sub, cls) {
    const sh = S.shots && S.shots[id], pic = sh && (sh.panel || sh.default);
    return `<span class="lx-dev${cls ? " " + cls : ""}">${pic ? `<img src="/screens/${encodeURIComponent(id)}/${encodeURIComponent(pic)}" alt="">` : `<span class="lx-dev-nopic"></span>`}
      <span class="lx-dev-b"><b>${esc(nameOf(id))}</b><span>${esc(sub || kindOf(id))}</span></span></span>`;
  }
  const chain = (tiles) => `<div class="lx-chain">${tiles.join('<span class="lx-wire"></span>')}</div>`;
  const plural = (n, one, many) => `${n} ${n === 1 ? one : many || one + "s"}`;
  const json = (u, o) => fetch(u, o).then((x) => x.json()).catch(() => null);
  const post = (u, body) => json(u, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body || {}) });

  // a project drawn by its lines: a track in Live, a chain in a rack, each a run of devices
  function linesHTML(lines, lacks) {
    return `<div class="lx-lines">` + (lines || []).map((l) => {
      const tiles = [];
      (l.devices || []).forEach((d) => {
        (d.front || []).forEach((f) => tiles.push(tile(f, "MIDI FX", lacks && lacks.has(f) ? "missing" : "")));
        tiles.push(tile(d.module, d.sound || "", lacks && lacks.has(d.module) ? "missing" : ""));
      });
      return `<div class="lx-line"><span class="lx-line-n" title="${esc(l.name)}">${esc(l.name)}</span>${chain(tiles)}</div>`;
    }).join("") + `</div>`;
  }
  const today = () => { const d = new Date(), z = (n) => String(n).padStart(2, "0"); return `Set ${d.getFullYear()}-${z(d.getMonth() + 1)}-${z(d.getDate())}`; };

  async function read() {
    if (S.reading) return;
    S.reading = true;
    know();
    try {
      const [r, now, kept] = await Promise.all([json("/api/stacks"), json("/api/stack/lines"), json("/api/stack/kept")]);
      if (r && r.ok) {
        S.kept = r.kept || [];
        S.playing = r.playing || null;
      }
      S.set = now && now.ok ? now : null;
      if (kept && kept.ok) {
        S.sets = kept.kept || [];
        S.ways = kept.bring || {};
        S.bringing = kept.bringing || null;
      }
    } finally {
      S.reading = false;
    }
    draw();
    watch();
  }

  // while a Set is on its way into Live the page says how far it is
  function watch() {
    clearTimeout(S.poll);
    if (!S.bringing || S.bringing.state !== "running") return;
    S.poll = setTimeout(async () => {
      const r = await json("/api/stack/bring");
      if (r && r.ok) S.bringing = r.bringing;
      if (S.bringing && S.bringing.state !== "running") { read(); return; }
      draw();
      watch();
    }, 700);
  }

  // keep: the stack a device in the Set is playing, kept here (and on the player's other Pungs within seconds)
  async function keep(n, b) {
    if (b) b.disabled = true;
    const got = await json(`/api/stacks/playing/${n}`);
    if (!got || got.ok === false || !got.stack) { toast((got && got.error) || "That device did not hand its stack over.", true); if (b) b.disabled = false; return; }
    const r = (await post("/api/stacks", { stack: got.stack })) || { ok: false };
    if (r.ok === false) { toast(r.error || "That did not work.", true); if (b) b.disabled = false; return; }
    toast(`“${r.name || got.stack.name}” is kept, here and on your other Pungs`);
    read();
  }

  // keepSet: the whole Set as one stack, under the name in the field
  async function keepSet(b) {
    const name = (S.name || today()).trim();
    if (!name) { toast("Give the stack a name.", true); return; }
    b.disabled = true;
    let r = (await post("/api/stack/keep", { name })) || { ok: false };
    if (r.exists) {
      if (!(await ask(`A stack named “${name}” is kept here already. Put this Set in its place?`, "Replace it"))) { b.disabled = false; return; }
      r = (await post("/api/stack/keep", { name, replace: true })) || { ok: false };
    }
    b.disabled = false;
    if (r.ok === false) { toast(r.error || "That did not work.", true); return; }
    S.name = "";
    toast(`“${r.name}” is kept: ${plural(r.devices, "device")} on ${plural(r.lines, "track")}, here and on your other Pungs`);
    read();
  }

  async function bring(name, b) {
    if (!(await ask(`Bring “${name}” into Live? Pung adds its tracks at the end of your Set. Nothing in the Set is replaced.`, "Bring it in"))) return;
    b.disabled = true;
    const r = (await post("/api/stack/bring", { name })) || { ok: false };
    if (r.ok === false) { toast(r.error || "That did not work.", true); b.disabled = false; return; }
    S.bringing = r.bringing;
    draw();
    watch();
  }

  async function openInRack(name, b) {
    if (!(await ask(`Open “${name}” in the Pung Rack? It takes the place of what the Rack holds now.`, "Open it"))) return;
    b.disabled = true;
    const r = (await post(`/api/rack/saved/${encodeURIComponent(name)}/open`, {})) || { ok: false };
    b.disabled = false;
    if (r.ok === false) { toast(r.error || "That did not work.", true); return; }
    toast(`“${name}” is in the Rack`);
    location.hash = "#rack";
  }

  // what a kept Set says under its tracks: what is missing, or how it comes to play
  function setFoot(x) {
    const mods = x.modules || [], not = mods.filter((m) => m.state !== "ready");
    const meter = `<span class="lx-meter">${mods.map((m) => `<i class="${m.state !== "ready" ? "no" : ""}"></i>`).join("")}</span>`;
    const br = S.bringing && S.bringing.name === x.name ? S.bringing : null;
    if (x.asleep) return `<p><b>Asleep.</b> It came from the open instrument network, which this deployment has left. Nothing was deleted: rejoin and it plays again.</p>`;
    if (br && br.state === "running") {
      const pct = br.total ? Math.round((100 * br.done) / br.total) : 0;
      return `<p class="lx-prog"><span class="lx-bar"><i style="width:${pct}%"></i></span><b>Bringing it into Live</b> ${br.done} of ${br.total}${br.step ? " · " + esc(br.step) : ""}</p>`;
    }
    let done = "";
    if (br && br.state === "done") {
      const left = br.left || [];
      done = `<p class="lx-came"><b>It is in your Set:</b> ${plural((br.tracks || []).length, "new track")} at the end.${left.length ? " Left out: " + left.map(esc).join("; ") + "." : ""}</p>`;
    } else if (br && br.state === "failed") {
      done = `<p class="lx-came bad"><b>It did not come:</b> ${esc(br.error || "")}${(br.tracks || []).length ? ` (${plural(br.tracks.length, "track")} made before that)` : ""}</p>`;
    }
    if (not.length) {
      const says = not.map((m) => {
        const link = m.state === "install" || m.state === "update" ? `<a href="#modules/${encodeURIComponent(m.module)}">${esc(m.name)}</a>` : esc(m.name);
        return ({ install: `${link} is not installed here`, update: `${link} is older here than the Set was kept with`,
          restart: `${link} becomes a device when Live restarts`, firmware: `${link} needs files of your own`,
          pung: `${link} needs Pung ${esc(m.detail || "")} or later`, unknown: `no instrument catalog names “${esc(m.module)}”` })[m.state] || link;
      });
      return `${done}<p>${meter}You have <b>${mods.length - not.length} of ${mods.length}</b> instruments. ${says.join("; ")}.</p>`;
    }
    const act = S.ways.live ? `<button type="button" class="btn primary" data-bring="${esc(x.name)}">Bring into Live</button>`
      : S.ways.rack ? `<button type="button" class="btn primary" data-rack="${esc(x.name)}">Open in the Rack</button>` : "";
    const how = S.ways.live ? "One press puts it on new tracks in your Set." : S.ways.rack ? "The Pung Rack plays it without a DAW."
      : "On a Push, one press brings it into Live. Here, load each instrument from Live's browser.";
    return `${done}<p>${meter}<b>Ready.</b> ${how}${x.too_large ? " Too large for the network to carry (your own Pungs have it)." : ""}</p>${act}`;
  }

  function draw() {
    const box = $("stk-list");
    if (!box) return;
    if (box.contains(document.activeElement) && document.activeElement.id === "stk-set-name") return; // (the player is typing a name)
    const n = S.kept.length + S.sets.length, playing = S.playing || [];
    const st = $("stk-status");
    if (st) st.textContent = n ? `${plural(n, "stack")} kept here` : "";
    let html = "";
    // in the host right now: the whole Set as one stack, and each device of it as one of its own
    const lines = (S.set && S.set.lines) || [];
    if (lines.length) {
      const where = S.set.host && S.set.host.kind === "rack" ? "In the Rack right now" : "In Live right now";
      html += `<h2 class="lx-sec">${where}</h2>
        <article class="lx-stack lx-set now"><header><h3>Your Set</h3><p>${plural(S.set.devices, "Pung device")} on ${plural(lines.length, "track")}</p></header>
          ${linesHTML(lines)}
          <footer><p>Keep the whole Set as one stack: every device with its sound, track by track. It is on your other Pungs within seconds.</p>
            <input type="text" id="stk-set-name" class="lx-name" maxlength="60" value="${esc(S.name || today())}" aria-label="The stack's name" spellcheck="false">
            <button type="button" class="btn primary" id="stk-keep-set">Keep the whole Set</button></footer>
          ${playing.length ? `<div class="lx-ones"><span>Or one device alone:</span>${playing.map((d) => `<button type="button" class="btn" data-keep="${d.n}">${esc(d.sound || d.name || nameOf(d.module))}</button>`).join("")}</div>` : ""}
        </article>`;
    } else if (playing.length) {
      html += `<h2 class="lx-sec">In Live right now</h2><div class="lx-stacks">` + playing.map((d) => {
        const tiles = [];
        if (d.midi_fx) tiles.push(tile(d.midi_fx, "MIDI FX"));
        tiles.push(tile(d.module, d.sound || ""));
        return `<article class="lx-stack now"><header><h3>${esc(d.name || nameOf(d.module))}</h3><p>${esc(d.sound ? "playing " + d.sound : "a device in your Set")}</p></header>
          ${chain(tiles)}
          <footer><p>Keep it and it is on your other Pungs within seconds.</p><button type="button" class="btn primary" data-keep="${d.n}">Keep its stack</button></footer></article>`;
      }).join("") + `</div>`;
    }
    html += `<h2 class="lx-sec">Kept here</h2>`;
    if (!n) {
      html += `<p class="note nb-none lx-none">No stacks here yet. ${lines.length || playing.length ? "Keep your Set above," : "Put Pung devices in a Set and it appears here to keep,"} or take one that players share under Global.</p>`;
    }
    // whole Sets first: each a stack of several tracks
    if (S.sets.length) {
      html += `<div class="lx-sets">` + S.sets.map((x) => {
        const lacks = new Set((x.modules || []).filter((m) => m.state !== "ready" && m.state !== "restart").map((m) => m.module));
        const ls = x.lines || [], from = x.made_on && x.made_on.name ? ` · kept on ${esc(x.made_on.name)}` : "";
        return `<article class="lx-stack lx-set" data-set="${esc(x.name)}">
          <header><h3>${esc(x.name)}</h3><p>${plural(x.devices, "device")} on ${plural(ls.length, x.host === "rack" ? "chain" : "track")}${from}</p>
            <button type="button" class="lx-x" data-drop-set="${esc(x.name)}" title="This deployment keeps it no longer" aria-label="Drop ${esc(x.name)}">✕</button></header>
          ${linesHTML(ls, lacks)}
          <footer>${setFoot(x)}</footer></article>`;
      }).join("") + `</div>`;
    }
    if (S.kept.length) {
      html += (S.sets.length ? `<h2 class="lx-sec lx-sub">One device each</h2>` : "") + `<div class="lx-stacks">` + S.kept.map((x) => {
        const mods = (x.modules || []).filter(Boolean), unmet = x.unmet || [];
        const lacks = new Set(unmet.map((u) => u.module));
        const says = x.asleep ? `<p><b>Asleep.</b> It came from the open instrument network, which this deployment has left. Nothing was deleted: rejoin and it plays again.</p>`
          : x.ready ? `<p><span class="lx-meter">${mods.map(() => "<i></i>").join("")}</span><b>Ready.</b>${x.where ? " In Push's browser under " + esc(x.where) + "." : ""}</p>`
          : `<p><span class="lx-meter">${mods.map((id) => `<i class="${lacks.has(id) ? "no" : ""}"></i>`).join("")}</span>You have <b>${mods.length - [...lacks].filter((id) => mods.includes(id)).length} of ${mods.length}</b> instruments. ${unmet.map((u) => esc(why(u))).join("; ")}.</p>`;
        return `<article class="lx-stack" data-name="${esc(x.name)}" data-id="${esc(x.id || "")}">
          <header><h3>${esc(x.name || "(no name)")}</h3><p>${plural(mods.length, "instrument")}</p>
            <button type="button" class="lx-x" data-drop="${esc(x.name)}" title="This deployment keeps it no longer" aria-label="Drop ${esc(x.name)}">✕</button></header>
          ${chain(mods.map((id) => tile(id, "", lacks.has(id) ? "missing" : "")))}
          <footer>${says}</footer></article>`;
      }).join("") + `</div>`;
    }
    html += `<h2 class="lx-sec">How a stack is made</h2>
      <ol class="lx-steps"><li><b>Play a Set</b>with Pung devices in it, on a Push, a Mac or a PC.</li>
      <li><b>Keep the whole Set</b>as one stack, or one device alone. Nothing leaves your machines.</li>
      <li><b>Share your stacks</b>in Setup, and players find them under Global and bring them in.</li></ol>`;
    box.innerHTML = html;
    const nm = $("stk-set-name");
    if (nm) nm.oninput = () => (S.name = nm.value);
    const ks = $("stk-keep-set");
    if (ks) ks.onclick = () => keepSet(ks);
    box.querySelectorAll("[data-keep]").forEach((b) => (b.onclick = () => keep(+b.dataset.keep, b)));
    box.querySelectorAll("[data-bring]").forEach((b) => (b.onclick = () => bring(b.dataset.bring, b)));
    box.querySelectorAll("[data-rack]").forEach((b) => (b.onclick = () => openInRack(b.dataset.rack, b)));
    box.querySelectorAll("[data-drop-set]").forEach((b) => (b.onclick = async () => {
      const name = b.dataset.dropSet;
      if (!(await ask(`Keep the stack “${name}” no longer? What it names stays installed, and a Set it was brought into stays as it is.`, "Drop it", true))) return;
      const r = (await post("/api/stack/kept/remove", { name })) || { ok: false };
      if (r.ok === false) { toast(r.error || "That did not work.", true); return; }
      toast(`“${name}” is not kept here any more`);
      read();
    }));
    box.querySelectorAll("[data-drop]").forEach((b) => (b.onclick = async () => {
      const name = b.dataset.drop;
      if (!(await ask(`Keep the stack “${name}” no longer? What it names stays installed.`, "Drop it", true))) return;
      const r = (await post("/api/stacks/remove", { name })) || { ok: false };
      if (r.ok === false) { toast(r.error || "That did not work.", true); return; }
      toast(`“${name}” is not kept here any more`);
      read();
    }));
  }
  // why: what a stack lacks here, in the player's words (stacks.go, stackWhy)
  function why(u) {
    const name = u.name || nameOf(u.module);
    switch (u.why) {
      case "install": return `${name} is not installed here`;
      case "restart": return `${name} becomes a device when Live restarts`;
      case "pung": return `${name || "it"} needs Pung ${u.detail || ""} or later`;
      case "firmware": return `${name} needs its ${u.detail || "firmware"}, which is your own`;
      case "unknown": return `no instrument catalog names “${u.module}”`;
    }
    return u.detail || "something it names is not here";
  }

  window.addEventListener("pung:view", (e) => { if (e.detail && e.detail.view === "stacks") read(); });
  if (document.body.dataset.view === "stacks") read();
})();
