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
  // on a Move the project is Schwung's Set, its lines its slots (src/schwungslots.go)
  const ON_ANDROID = document.documentElement.dataset.kind === "android"; // (no Live there: what is kept is the Rack)
  const ON_MOVE = document.documentElement.dataset.kind === "move";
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
  // who made what a project is built from: each instrument once, with its line (credits.js; a press says everybody)
  function madeOf(mods) {
    if (!window.PungCredits || !mods.length) return "";
    return `<ul class="lx-made" aria-label="Who made its instruments">${mods.map((id) => `<li><b>${esc(nameOf(id))}</b>${PungCredits.of(id)}</li>`).join("")}</ul>`;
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
    if (window.PungWait && b && !b.classList.contains("wt-busy")) return PungWait.run(b, "Keeping", keep(n, null).then(() => {}));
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
    const was = b.innerHTML;
    b.innerHTML = `<i class="wt-spin" aria-hidden="true"></i>Keeping the Set…`; b.classList.add("wt-busy"); // (seconds: said, not a silent button)
    const back = () => { b.disabled = false; b.innerHTML = was; b.classList.remove("wt-busy"); };
    let r = (await post("/api/stack/keep", { name })) || { ok: false };
    if (r.exists) {
      if (!(await ask(`A stack named “${name}” is kept here already. Put this Set in its place?`, "Replace it"))) { back(); return; }
      r = (await post("/api/stack/keep", { name, replace: true })) || { ok: false };
    }
    back();
    if (r.ok === false) { toast(r.error || "That did not work.", true); return; }
    S.name = "";
    toast(`“${r.name}” is kept: ${plural(r.devices, "device")} on ${plural(r.lines, "track")}, here and on your other Pungs`);
    read();
  }

  async function bring(name, b) {
    if (S.ways.schwung) return bringSchwung(name, b);
    if (!(await ask(`Bring “${name}” into Live? Pung adds its tracks at the end of your Set. Nothing in the Set is replaced.`, "Bring it in"))) return;
    b.disabled = true;
    const r = (await post("/api/stack/bring", { name })) || { ok: false };
    if (r.ok === false) { toast(r.error || "That did not work.", true); b.disabled = false; return; }
    S.bringing = r.bringing;
    draw();
    watch();
  }

  // a Move: into Schwung's four slots, which it REPLACES (schwungbring.go): the question says slot by slot what goes
  // where and what is left out, and that the Set as it is is kept first
  async function bringSchwung(name, b) {
    const plan = await json(`/api/stack/bring/plan?name=${encodeURIComponent(name)}`);
    if (!plan || plan.ok === false) { toast((plan && plan.error) || "Pung could not plan it.", true); return; }
    const slots = plan.slots || [], left = plan.left || [];
    if (!slots.length) { toast(`Nothing of “${name}” can go into Schwung's slots here${left.length ? ": " + left[0] : ""}.`, true); return; }
    const lines = slots.map((s) => `Slot ${s.slot}: ${s.with} (${s.line})${s.now.length ? `, in place of ${s.now.join(", ")}` : ""}`);
    const q = `Bring “${name}” into Schwung? ${lines.join("; ")}.${left.length ? ` Left out: ${left.join("; ")}.` : ""} Your Set${plan.set ? ` “${plan.set}”` : ""} is kept as a stack first, so nothing is lost.`;
    if (!(await ask(q, "Bring it in"))) return;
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
      return `<p class="lx-prog"><span class="lx-bar"><i style="width:${pct}%"></i></span><b>Bringing it into ${br.into === "schwung" ? "Schwung" : "Live"}</b> ${br.done} of ${br.total}${br.step ? " · " + esc(br.step) : ""}</p>`;
    }
    let done = "";
    if (br && br.state === "done") {
      const left = br.left || [];
      done = br.into === "schwung"
        ? `<p class="lx-came"><b>It is in Schwung:</b> ${(br.tracks || []).map(esc).join(", ") || "nothing"}.${br.kept ? ` Your Set as it was is kept as “${esc(br.kept)}”.` : ""}${left.length ? " Left out: " + left.map(esc).join("; ") + "." : ""}</p>`
        : `<p class="lx-came"><b>It is in your Set:</b> ${plural((br.tracks || []).length, "new track")} at the end.${left.length ? " Left out: " + left.map(esc).join("; ") + "." : ""}</p>`;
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
    const act = S.ways.schwung ? `<button type="button" class="btn primary" data-bring="${esc(x.name)}">Bring into Schwung</button>`
      : S.ways.live ? `<button type="button" class="btn primary" data-bring="${esc(x.name)}" data-needs="live">Bring into Live</button>`
      : S.ways.rack ? `<button type="button" class="btn primary" data-rack="${esc(x.name)}">Open in the Rack</button>` : "";
    const how = S.ways.schwung ? "One press puts its first four tracks into Schwung's four slots, your Set kept first."
      : S.ways.live ? "One press puts it on new tracks in your Set." : S.ways.rack ? "The Pung Rack plays it without a DAW."
      : ON_MOVE ? "On a Push, one press brings it into Live, a track a slot; on a Mac the Rack plays it."
      : "On a Push, one press brings it into Live. Here, load each instrument from Live's browser.";
    return `${done}<p>${meter}<b>Ready.</b> ${how}${x.too_large ? " Too large for the network to carry (your own Pungs have it)." : ""}</p>${act}`;
  }

  // ---- the page: pung.live's Stacks page, for this deployment ------------------
  // (the owner, 2026-12-08: "the stacks local site is missing the same layout" as
  // Global; "the faceplates ... could be shown through a click on a stack - and in
  // the list view we can show the relevant stats"; "align it with pung.live stacks").
  // So: one stack in the spotlight, its tracks as faceplates (your Set as it plays
  // now, until a row is pressed), and under it the finder Global and pung.live
  // have - the search, the order, what narrows it, and the list in columns.
  const F = { q: "", sort: "new", mod: "", on: "", plays: false };
  if (S.sel === undefined) S.sel = "";

  const ago = (t) => {
    const d = t ? new Date(t) : null;
    if (!d || isNaN(d)) return "";
    const sameYear = d.getFullYear() === new Date().getFullYear();
    return d.toLocaleDateString(undefined, sameYear ? { day: "numeric", month: "short" } : { day: "numeric", month: "short", year: "numeric" });
  };
  const uniq = (a) => [...new Set(a.filter(Boolean))];

  // madeOn: where a stack was made, as a player says it: "here", or the kind of Pung it was made on (a Push, a Mac,
  // a PC, a Move: its machine's own name is a hostname nobody chose). Not where it is kept: a stack is kept on every
  // Pung of its player's within seconds
  const MADE = { push: "Push", mac: "Mac", pc: "PC", move: "Move" };
  const madeOn = (x) => (x.made_here ? "here" : x.made_on ? MADE[x.made_on.kind] || x.made_on.name || "" : "");

  // rows: every stack kept here, a whole Set or one device, in one shape
  function rows() {
    const sets = S.sets.map((x) => {
      const mods = uniq((x.modules || []).map((m) => m.module));
      const not = (x.modules || []).filter((m) => m.state !== "ready");
      return { key: "set:" + x.name, kind: "set", name: x.name, x, mods, lines: (x.lines || []).length,
        linesWord: x.host === "rack" ? "chain" : "track", devices: x.devices || 0,
        on: madeOn(x), at: x.taken || "", asleep: !!x.asleep, share: x.share || "", why: x.share_why || "",
        have: (x.modules || []).length - not.length, of: (x.modules || []).length, ready: !x.asleep && !not.length };
    });
    const ones = S.kept.map((x) => {
      const mods = (x.modules || []).filter(Boolean), lacks = new Set((x.unmet || []).map((u) => u.module));
      return { key: "one:" + (x.id || x.name), kind: "one", name: x.name || "(no name)", x, mods, lines: 1, linesWord: "device",
        devices: 1, on: madeOn(x), at: x.taken || "", asleep: !!x.asleep, share: x.share || "", why: x.share_why || "",
        have: mods.filter((m) => !lacks.has(m)).length, of: mods.length, ready: !x.asleep && !!x.ready };
    });
    return sets.concat(ones);
  }
  const hay = (r) => [r.name, r.on, ...r.mods.map(nameOf), ...((r.x.lines || []).map((l) => l.name))].join(" ").toLowerCase();
  function shown(all) {
    const q = F.q.trim().toLowerCase();
    let out = all.filter((r) => (!q || hay(r).includes(q)) && (!F.mod || r.mods.includes(F.mod)) && (!F.on || r.on === F.on) && (!F.plays || r.ready));
    const by = { new: (a, b) => (b.at || "").localeCompare(a.at || ""), name: (a, b) => a.name.localeCompare(b.name, undefined, { sensitivity: "base" }),
      size: (a, b) => b.devices - a.devices || a.name.localeCompare(b.name) }[F.sort];
    return out.sort(by);
  }

  // what plays here, in the list's column: the instruments' meter and one word
  function playsCell(r) {
    const br = S.bringing && r.kind === "set" && S.bringing.name === r.name ? S.bringing : null;
    if (br && br.state === "running") return `<span class="stk-plays going"><span class="progress"><i style="width:${br.total ? Math.round((100 * br.done) / br.total) : 0}%"></i></span>into ${br.into === "schwung" ? "Schwung" : "Live"}</span>`;
    if (r.asleep) return `<span class="stk-plays asleep" title="It came from the network, which this deployment has left. Nothing was deleted.">asleep</span>`;
    const meter = `<span class="lx-meter">${Array.from({ length: Math.min(r.of, 12) }, (_, i) => `<i class="${i >= r.have ? "no" : ""}"></i>`).join("")}</span>`;
    return r.ready ? `<span class="stk-plays ok">${meter}ready</span>`
      : `<span class="stk-plays lack" title="${r.of - r.have} of its instruments are not here as it needs them">${meter}${r.have} of ${r.of}</span>`;
  }

  // shareCell: whether other players are offered a stack, in a column of its own, as a preset's in My library
  // (library.js, shareOf): only what was created with the network is, and the reason is the cell's title
  // One of the player's own, which could be offered, has a choice there instead of a word, as a preset has
  // (library.js; keepfor.go): their own Pungs alone, or everybody.
  const SHARE = { shared: ["shared", "on"], can: ["not shared", "can"], home: ["stays with you", "home"], maker: ["its maker's", "mk"] };
  function shareCell(r) {
    if (r.share === "shared" || r.share === "mine") {
      const mine = r.share === "mine";
      return `<span class="lib-share lib-for stk-share" role="group" aria-label="Who may have ${esc(r.name)}">` +
        `<button type="button" data-for="mine" data-name="${esc(r.name)}" aria-pressed="${mine}" title="Only your own Pungs have it">My Pungs</button>` +
        `<button type="button" data-for="" data-name="${esc(r.name)}" aria-pressed="${!mine}" title="Other players can take it">Everyone</button></span>`;
    }
    const s = SHARE[r.share];
    return s ? `<span class="lib-share stk-share ${s[1]}" title="${esc(r.why)}">${s[0]}</span>` : `<span class="lib-share stk-share"></span>`;
  }
  // (heard before the row's own press, which would show the stack: this is a choice about it, not a look at it)
  document.addEventListener("click", async (e) => {
    const b = e.target && e.target.closest && e.target.closest("#stk-list .lib-for [data-for]");
    if (!b) return;
    e.preventDefault(); e.stopPropagation();
    if (b.getAttribute("aria-pressed") === "true") return;
    const mine = b.dataset.for === "mine", name = b.dataset.name;
    b.disabled = true;
    const r = (await post("/api/stacks/for", { name, for: mine ? "mine" : "" })) || { ok: false };
    if (r.ok === false) { toast(r.error || "That did not work.", true); b.disabled = false; return; }
    toast(mine ? `“${name}” is for your own Pungs alone now` : `“${name}” is for everybody again`);
    read();
  }, true);
  const shareSays = (r) => (r.share === "home" && r.why ? `<p class="sub stk-home"><b>Stays with you.</b> ${esc(r.why)}</p>` : "");

  function rowHTML(r) {
    const what = r.mods.map(nameOf).join(", ");
    return `<article class="nb-row stk-row${S.sel === r.key ? " at" : ""}" data-key="${esc(r.key)}" role="listitem"${S.sel === r.key ? ' aria-current="true"' : ""} tabindex="-1">
      <span class="nb-kind stack">${r.kind === "set" ? "Whole Set" : "One device"}</span>
      <span class="nb-name"><b>${esc(r.name)}</b><small>${esc(what)}</small></span>
      <span class="stk-num" title="${esc(plural(r.lines, r.linesWord))}">${r.kind === "set" ? r.lines : "–"}</span>
      <span class="stk-num">${r.devices}</span>
      <span class="stk-on" title="${r.on ? (r.on === "here" ? "Made on this Pung" : "Made on a " + esc(r.on)) : ""}">${esc(r.on)}</span>
      <span class="stk-at">${esc(ago(r.at))}</span>
      ${shareCell(r)}
      ${playsCell(r)}
      <button type="button" class="nb-more" data-more aria-label="Show ${esc(r.name)}">›</button>
    </article>`;
  }

  // the frame: drawn once, so the search keeps its focus while the list changes under it
  function frame(box) {
    if (box.querySelector("#stk-finder")) return;
    box.innerHTML = `<div id="stk-finder">
        <div class="nb-bar">
          <input type="search" id="stk-q" placeholder="Look for a stack, an instrument, a track" spellcheck="false" aria-label="Look in the stacks kept here">
          <div class="nb-sorts" role="group" aria-label="In which order">
            <button type="button" data-stk-sort="new" aria-pressed="true">New</button>
            <button type="button" data-stk-sort="name" aria-pressed="false">Name</button>
            <button type="button" data-stk-sort="size" aria-pressed="false">Most devices</button>
          </div>
          <span class="grow"></span>
          <p class="kicker" id="stk-count"></p>
        </div>
        <div class="nb-rail" aria-label="Narrow it down">
          <label class="nb-check only-dep"><input type="checkbox" id="stk-plays"><span>Only what plays here</span></label>
          <div class="nb-facet"><p class="kicker">For an instrument</p><ul id="stk-mods"></ul></div>
          <div class="nb-facet"><p class="kicker">Made on</p><ul id="stk-ons"></ul></div>
        </div>
        <div class="nb-pane">
          <div class="nb-cols stk-cols" aria-hidden="true"><span></span><span></span><span>Name</span><span class="num">Tracks</span><span class="num">Devices</span><span>Made on</span><span>Made</span><span>Who may have it</span><span>Plays here</span><span></span></div>
          <div class="nb-scroll stk-scroll" style="height: auto"><div class="stk-rows" id="stk-rows" role="list" aria-label="The stacks kept here"></div></div>
          <p class="nb-foot" id="stk-foot"></p>
        </div>
      </div>
      <div id="stk-steps"></div>`;
    const q = $("stk-q");
    q.oninput = () => { F.q = q.value; list(); };
    box.querySelectorAll("[data-stk-sort]").forEach((b) => (b.onclick = () => {
      F.sort = b.dataset.stkSort;
      box.querySelectorAll("[data-stk-sort]").forEach((x) => x.setAttribute("aria-pressed", String(x === b)));
      list();
    }));
    $("stk-plays").onchange = (e) => { F.plays = e.target.checked; list(); };
  }

  // the spotlight: the stack pressed in the list, else your Set as it plays now
  function spot() {
    const el = $("stk-spot");
    if (!el) return;
    if (el.contains(document.activeElement) && document.activeElement.id === "stk-set-name") return; // (the player is typing a name)
    const lines = (S.set && S.set.lines) || [], playing = S.playing || [];
    const all = rows(), r = all.find((x) => x.key === S.sel);
    let html = "";
    if (r && r.kind === "set") {
      const x = r.x, ls = x.lines || [];
      const lacks = new Set((x.modules || []).filter((m) => m.state !== "ready" && m.state !== "restart").map((m) => m.module));
      html = `<div class="lx-spot-copy"><p class="kicker">${r.on === "here" ? "Made here" : r.on ? "Made on " + esc(r.on) : "Kept here"}${r.at ? " · " + esc(ago(r.at)) : ""}</p><h2>${esc(r.name)}</h2>
          <p class="sub"><b>${plural(ls.length, r.linesWord)}, ${plural(r.devices, "device")}.</b> ${esc(r.mods.map(nameOf).join(", "))}</p>
          ${shareSays(r)}
          <div class="stk-spot-foot">${setFoot(x)}</div>
          <div class="lx-spot-act">${lines.length ? `<button type="button" class="btn on-stage" data-now>Your Set now</button>` : ""}
            <button type="button" class="btn on-stage" data-drop-set="${esc(x.name)}">Keep it no longer</button></div></div>
        ${linesHTML(ls, lacks)}${madeOf(r.mods)}`;
    } else if (r && r.kind === "one") {
      const x = r.x, lacks = new Set((x.unmet || []).map((u) => u.module));
      const says = x.asleep ? `<p class="sub"><b>Asleep.</b> It came from the open instrument network, which this deployment has left. Nothing was deleted: rejoin and it plays again.</p>`
        : x.ready ? `<p class="sub"><b>Ready.</b>${x.where ? " In Push's browser under " + esc(x.where) + "." : ""}</p>`
        : `<p class="sub">You have <b>${r.have} of ${r.of}</b> instruments. ${(x.unmet || []).map((u) => esc(why(u))).join("; ")}.</p>`;
      html = `<div class="lx-spot-copy"><p class="kicker">One device${r.on === "here" ? " · made here" : r.on ? " · made on " + esc(r.on) : ""}${r.at ? " · " + esc(ago(r.at)) : ""}</p><h2>${esc(r.name)}</h2>
          <p class="sub"><b>${plural(r.mods.length, "instrument")}.</b></p>${says}${shareSays(r)}
          <div class="lx-spot-act">${lines.length ? `<button type="button" class="btn on-stage" data-now>Your Set now</button>` : ""}
            <button type="button" class="btn on-stage" data-drop="${esc(x.name)}">Keep it no longer</button></div></div>
        <div class="lx-lines"><div class="lx-line"><span class="lx-line-n">Device</span>${chain(r.mods.map((id) => tile(id, "", lacks.has(id) ? "missing" : "")))}</div></div>${madeOf(r.mods)}`;
    } else if (lines.length) {
      const where = ON_MOVE ? "In Schwung right now" : S.set.host && S.set.host.kind === "rack" ? "In the Rack right now" : "In Live right now";
      const all2 = lines.flatMap((l) => l.devices || []), inst = all2.filter((d) => d.kind === "instrument").length, fx = all2.length - inst;
      const stats = ON_MOVE ? `${plural(inst, "instrument")}${fx ? ` and ${plural(fx, "effect")}` : ""} in ${plural(lines.length, "slot")}.`
        : `${plural(lines.length, "track")}, ${plural(S.set.devices, "Pung device")}.`;
      html = `<div class="lx-spot-copy"><p class="kicker">${where}</p><h2>${ON_MOVE && S.set.name ? esc(S.set.name) : "Your Set"}</h2>
          <p class="sub"><b>${stats}</b> ${ON_MOVE ? "Keep it as one stack: every slot with its sounds and effects. On a Push it comes into Live as tracks, on a Mac into the Rack."
            : "Keep it as one stack: every device with its sound, track by track."} It is on your other Pungs within seconds.</p>
          <div class="lx-spot-act"><input type="text" id="stk-set-name" class="lx-name" maxlength="60" value="${esc(S.name || today())}" aria-label="The stack's name" spellcheck="false">
            <button type="button" class="btn primary" id="stk-keep-set">Keep the whole Set</button></div>
          ${playing.length ? `<div class="lx-ones"><span>Or one device alone:</span>${playing.map((d) => `<button type="button" class="btn on-stage" data-keep="${d.n}">${esc(d.sound || d.name || nameOf(d.module))}</button>`).join("")}</div>` : ""}</div>
        ${linesHTML(lines)}${madeOf(uniq(all2.flatMap((d) => [...(d.front || []), d.module])))}`;
    } else if (playing.length) {
      html = `<div class="lx-spot-copy"><p class="kicker">In Live right now</p><h2>Your Set</h2>
          <p class="sub"><b>${plural(playing.length, "Pung device")}.</b> Keep one and it is on your other Pungs within seconds.</p>
          <div class="lx-ones">${playing.map((d) => `<button type="button" class="btn primary" data-keep="${d.n}">Keep ${esc(d.sound || d.name || nameOf(d.module))}</button>`).join("")}</div></div>
        <div class="lx-lines">${playing.map((d) => `<div class="lx-line"><span class="lx-line-n">${esc(d.name || nameOf(d.module))}</span>${chain([...(d.midi_fx ? [tile(d.midi_fx, "MIDI FX")] : []), tile(d.module, d.sound || "")])}</div>`).join("")}</div>${madeOf(uniq(playing.flatMap((d) => [d.midi_fx, d.module])))}`;
    }
    el.hidden = !html;
    el.innerHTML = html;
    const nm = $("stk-set-name");
    if (nm) nm.oninput = () => (S.name = nm.value);
    const ks = $("stk-keep-set");
    if (ks) ks.onclick = () => keepSet(ks);
    el.querySelectorAll("[data-now]").forEach((b) => (b.onclick = () => { S.sel = ""; spot(); list(); }));
    el.querySelectorAll("[data-keep]").forEach((b) => (b.onclick = () => keep(+b.dataset.keep, b)));
    el.querySelectorAll("[data-bring]").forEach((b) => (b.onclick = () => bring(b.dataset.bring, b)));
    el.querySelectorAll("[data-rack]").forEach((b) => (b.onclick = () => openInRack(b.dataset.rack, b)));
    el.querySelectorAll("[data-drop-set]").forEach((b) => (b.onclick = async () => {
      const name = b.dataset.dropSet;
      if (!(await ask(`Keep the stack “${name}” no longer? What it names stays installed, and a Set it was brought into stays as it is.`, "Drop it", true))) return;
      const r2 = (await post("/api/stack/kept/remove", { name })) || { ok: false };
      if (r2.ok === false) { toast(r2.error || "That did not work.", true); return; }
      toast(`“${name}” is not kept here any more`);
      S.sel = "";
      read();
    }));
    el.querySelectorAll("[data-drop]").forEach((b) => (b.onclick = async () => {
      const name = b.dataset.drop;
      if (!(await ask(`Keep the stack “${name}” no longer? What it names stays installed.`, "Drop it", true))) return;
      const r2 = (await post("/api/stacks/remove", { name })) || { ok: false };
      if (r2.ok === false) { toast(r2.error || "That did not work.", true); return; }
      toast(`“${name}” is not kept here any more`);
      S.sel = "";
      read();
    }));
  }

  // the facets: each a chip with its count, pressed again for all
  function facets(all) {
    const chips = (id, vals, cur, label, set) => {
      const ul = $(id);
      if (!ul) return;
      const n = {};
      all.forEach((r) => vals(r).forEach((v) => (n[v] = (n[v] || 0) + 1)));
      const keys = Object.keys(n).sort((a, b) => n[b] - n[a] || label(a).localeCompare(label(b)));
      ul.closest(".nb-facet").hidden = !keys.length;
      ul.innerHTML = keys.map((k) => `<li><button type="button" data-v="${esc(k)}" aria-pressed="${cur() === k}">${esc(label(k))}<span class="n">${n[k]}</span></button></li>`).join("");
      ul.querySelectorAll("button").forEach((b) => (b.onclick = () => { set(cur() === b.dataset.v ? "" : b.dataset.v); facets(all); list(); }));
    };
    chips("stk-mods", (r) => r.mods, () => F.mod, nameOf, (v) => (F.mod = v));
    chips("stk-ons", (r) => (r.on ? [r.on] : []), () => F.on, (v) => v, (v) => (F.on = v));
  }

  function list() {
    const box = $("stk-rows");
    if (!box) return;
    const all = rows(), got = shown(all);
    $("stk-count").textContent = all.length ? `${got.length === all.length ? "" : got.length + " of "}${plural(all.length, "stack")}` : "";
    $("stk-finder").hidden = !all.length;
    box.innerHTML = got.length ? got.map(rowHTML).join("")
      : `<p class="note nb-none">Nothing kept here is like that.${F.q || F.mod || F.on || F.plays ? " Clear the search or a filter to see them all." : ""}</p>`;
    box.querySelectorAll(".stk-row").forEach((el) => (el.onclick = () => {
      S.sel = el.dataset.key;
      spot();
      box.querySelectorAll(".stk-row").forEach((x) => { const on = x === el; x.classList.toggle("at", on); if (on) x.setAttribute("aria-current", "true"); else x.removeAttribute("aria-current"); });
      const sp = $("stk-spot");
      if (sp && sp.getBoundingClientRect().top < 0) sp.scrollIntoView({ behavior: "smooth", block: "start" });
    }));
    $("stk-foot").textContent = all.length ? `${plural(all.filter((r) => r.ready).length, "stack")} of them play${all.filter((r) => r.ready).length === 1 ? "s" : ""} here as they are · a whole Set or one device, kept here and on your other Pungs` : "";
  }

  function draw() {
    const box = $("stk-list");
    if (!box) return;
    frame(box);
    const all = rows();
    if (S.sel && !all.some((r) => r.key === S.sel)) S.sel = "";
    const lines = (S.set && S.set.lines) || [], playing = S.playing || [];
    if (!S.sel && !lines.length && !playing.length && all.length) S.sel = shown(all)[0].key; // (nothing playing: the newest kept stack stands in the spotlight)
    const st = $("stk-status");
    if (st) st.textContent = all.length ? `${plural(all.length, "stack")} kept here` : "";
    spot();
    facets(all);
    list();
    $("stk-steps").innerHTML = all.length ? "" : `<p class="note nb-none lx-none">No stacks here yet. ${ON_ANDROID ? "Save your Rack and it is here, and on your other Pungs," : lines.length || playing.length ? "Keep your Set above," : "Put Pung devices in a Set and it appears here to keep,"} or take one that players share under Global.</p>
      <h2 class="lx-sec">How a stack is made</h2>
      <ol class="lx-steps"><li><b>${ON_ANDROID ? "Play the Rack" : "Play a Set"}</b>${ON_ANDROID ? "with as many chains as you like, or a Set with Pung devices in it on a Push, a Mac or a PC." : ON_MOVE ? "in Schwung's slots on this Move, or with Pung devices in it on a Push, a Mac or a PC." : "with Pung devices in it, on a Push, a Mac or a PC."}</li>
      <li><b>${ON_ANDROID ? "Save it" : "Keep the whole Set"}</b>as one stack, or one device alone. Nothing leaves your machines.</li>
      <li><b>Share your stacks</b>in Setup, and players find them under Global and bring them in.</li></ol>`;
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
