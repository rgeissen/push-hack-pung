// modules.js: the Modules page. Installs, updates and removes modules from
// Pung's catalog, and takes the files a module needs that no package carries
// (ROMs). The API is src/modroutes.go; the rules are docs/UX-GUIDELINES.md.
//
// The same page is pung.live's Modules page (site/modules.html, <body
// data-public="1">): the release's catalog from catalog.json beside it, the
// pictures from screens/, everything read-only. A module is installed on
// the Push: connected to it (Connect your Push), this page installs, updates
// and restarts Live there itself, as Pung's own page does (src/sitecors.go;
// the browser asks the visitor first); else its buttons say how.
(function () {
  "use strict";
  // MAC: this page is a Pung's own, on a computer, a Mac or a PC (web.go says so in the page it serves; never
  // on pung.live); HERE: its name in a sentence
  const MAC = ["mac", "pc", "linux", "ipad", "android"].includes(document.documentElement.dataset.kind);
  const HERE = { pc: "PC", linux: "Linux computer", ipad: "iPad", android: "device" }[document.documentElement.dataset.kind] || "Mac";
  const $ = (id) => document.getElementById(id);
  const esc = (s) => String(s ?? "").replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
  // THE WORDS (the owner, 2026-11-30). An INSTRUMENT is the thing that is
  // built, signed, installed and shared - whatever it does; it is what the
  // open instrument network is named after. A DEVICE is what one becomes
  // on a track in a host, which is
  // Live's word and only that. And an instrument is of one of three types:
  //
  //    sound      it makes sound      (the catalog's own word: sound_generator)
  //    audio fx   it works on audio
  //    midi fx    it works on notes
  //
  // "Module" stays in the code, the catalog's JSON and the API, as
  // "device" stays in the browser's keys for a deployment: a name a player
  // never reads is not a word this rule is about.
  const TYPE = {
    sound_generator: { label: "Sound", plural: "Sound", cls: "inst" },
    audio_fx: { label: "Audio FX", plural: "Audio FX", cls: "afx" },
    midi_fx: { label: "MIDI FX", plural: "MIDI FX", cls: "midi" },
  };
  const STATE = { queued: "Waiting", downloading: "Downloading", verifying: "Checking", unpacking: "Unpacking", testing: MAC ? `Testing on this ${HERE}` : "Testing on the Push" };
  const KIND_ORDER = ["sound_generator", "audio_fx", "midi_fx"];   // (the order every page names the three types in)
  const PUBLIC = document.body.dataset.public === "1";
  // MOVE: Pung Sync on an Ableton Move beside Schwung (docs/PUNG-MOVE.md). The instruments are Schwung's:
  // installed, updated and removed in Schwung Manager, where each has its page; Pung lists them and keeps
  // their files in step, and installs nothing
  const MOVE = !PUBLIC && document.documentElement.dataset.kind === "move";
  // IPAD: Pung in the Pung app on an iPad (docs/PUNG-IOS.md). Its instruments are the app's own, built into it (App
  // Review 2.5.2: nothing native is installed afterwards): none is installed, updated or removed here; a new one, or a
  // new version, comes with an update of the app.
  // The app on Android is the same in this (docs/PUNG-ANDROID.md).
  const IPAD = !PUBLIC && ["ipad", "android"].includes(document.documentElement.dataset.kind);
  const schwungPage = (x) => `http://${location.hostname}:7700/modules/${encodeURIComponent(x.id)}`;
  // what Pung itself offers on a Move: an instrument of its own, built for the Move and named in the Move's catalog
  // (Vivace). Its row has Install or Update, and Pung Sync puts it among Schwung's instruments (movemodules.go);
  // every other instrument there is Schwung's to install. Once it is there and current, it is a row like any.
  const moveOffers = (x) => MOVE && x.in_catalog && (x.status === "available" || x.status === "update" || (x.job && x.job.state !== "done"));
  // what this deployment is called in a sentence ("on this Push"); the kind the page was served for (deployment.go)
  const DEPLOY_WORD = { push: "Push", mac: "Mac", pc: "PC", linux: "computer", move: "Move", ipad: "iPad", android: "device" }[document.documentElement.dataset.kind] || "Pung";
  const MOVE_RESTART = "A slot that plays it goes on with the one it loaded. It plays the new one after your Move's next start.";
  // where the catalog and the screens are. On a deployment they are Pung's
  // own, at the root; on pung.live they are beside the page, or - since this
  // page is served as /instruments/ while a Push reads /modules/catalog.json
  // and must go on doing so - wherever data-data says (site/build.py).
  const DBASE = PUBLIC ? String(document.body.dataset.data || "") : "/";
  // pung.live's Modules page is the catalog alone (the owner, 2026-11-27: nothing about one Pung install on
  // pung.live outside Deployments). It asks no deployment anything; once the site is launched it knows the
  // visitor's deployments by their names (their browser's list, site/pushlink.js) for the place switcher,
  // which leads to a deployment's own page, where modules are installed.
  const CONNECT = PUBLIC && document.body.dataset.connect === "1";
  const setText = (id, v) => { const el = $(id); if (el) el.textContent = v; };
  // source: where a module comes from, as a visitor may choose it ("Source": Schwung or Pung). The owner,
  // 2026-11-29, after Schwung's author asked that Schwung be named clearly on pung.live: "a distribution
  // channel filter on the module page"; "we could also call it Source". Two today; more sources later.
  // (A module's code is "source code" on this page, never "source" alone: the two stand side by side.)
  const m = { data: null, filter: "all", show: "all", source: "all", runs: "all", q: "", by: "", mq: "", open: null, timer: null, down: false, busy: {}, shots: {}, face: 0 };

  async function api(path, opts) {
    const r = await fetch(path, opts);
    const j = await r.json().catch(() => ({ ok: false, error: r.statusText }));
    if (!r.ok && j.ok !== false) j.ok = false;
    return j;
  }

  // ---- data ----------------------------------------------------------------------
  // the pictures of each module's own interface (make screens; src/web.go
  // serves them from beside Pung): {id: {panel, segments, pages: [{file, label}]}}
  let shotsAsked = false;
  function loadShots() {
    if (shotsAsked) return;
    shotsAsked = true;
    // (asked for afresh each time, and each picture named by the index it came with: a browser that kept
    // an older one would show the pictures of before, or none)
    fetch(DBASE + "screens/index.json", { cache: "no-cache" }).then((r) => {
      shotsV = ((r.headers.get("etag") || r.headers.get("last-modified") || "").match(/[0-9a-z]+/gi) || []).join("").slice(-16);
      return r.ok ? r.json() : {};
    }).then((j) => { m.shots = j || {}; render(); }).catch(() => {}).finally(() => shotsNow());
  }
  // (what asks which instrument has a screen of its own waits for the pictures' index too: PungCatalog.of)
  let shotsNow;
  const shotsRead = new Promise((r) => (shotsNow = r));
  let shotsV = "";
  const shotsOf = (x) => m.shots[x.id];
  // a module with a front panel of its own ("custom interface"), against one Pung draws its own pages for
  const customOf = (x) => { const sh = shotsOf(x); return sh && sh.panel ? sh : null; };
  const shotURL = (x, f) => `${DBASE}screens/${encodeURIComponent(x.id)}/${encodeURIComponent(f)}${shotsV ? "?v=" + shotsV : ""}`;

  async function load(refresh) {
    loadShots();
    let d;
    if (PUBLIC) {
      if (!m.site) { try { m.site = await (await fetch(DBASE + "catalog.json", { cache: "no-cache" })).json(); } catch (e) { m.site = null; } }
      d = m.data = m.site;
      if (d && m.wantOpen && d.modules.some((x) => x.id === m.wantOpen)) { const id = m.wantOpen; m.wantOpen = null; render(); openSheet(id); }
      render();
      return;
    }
    try { d = await api("/api/catalog" + (refresh ? "?refresh=1" : "")); } catch (e) { d = null; }
    if (!d || !d.modules) {
      m.down = true; // Pung is starting again (Apply), or gone
      render();
      schedule(1000);
      return;
    }
    m.down = false; if (!d.restarting) m.applying = false;
    m.data = d;
    if (m.wantOpen && d.modules.some((x) => x.id === m.wantOpen)) { const id = m.wantOpen; m.wantOpen = null; render(); openSheet(id); }
    render();
    const active = d.restarting || d.modules.some((x) => x.job && !["done", "failed"].includes(x.job.state)) ||
      (d.apply && d.apply.state === "restarting-live");
    schedule(active ? 700 : 10000);
  }
  function schedule(ms) {
    clearTimeout(m.timer);
    if (!$("modules-view") || $("modules-view").hidden) return;
    m.timer = setTimeout(() => load(false), ms);
  }

  // ---- the page ------------------------------------------------------------------
  function rows() {
    const all = (m.data && m.data.modules || []).filter((x) => x.supported);
    const q = m.q.trim().toLowerCase();
    return all.filter((x) =>
      (m.filter === "all" || x.component_type === m.filter) &&
      (m.source === "all" || (m.source === "pung") === fromPung(x)) &&
      (m.runs === "all" || (x.runs_on || []).includes(m.runs)) &&
      (m.show === "all" || (m.show === "installed" && x.installed) || (m.show === "updates" && x.status === "update") || (m.show === "face" && customOf(x))) &&
      (!m.by || madeBy(x, m.by)) &&
      (!q || [x.name, x.id, x.author, x.description, x.license && x.license.spdx].join(" ").toLowerCase().includes(q)));
  }

  // Written for Pung itself. Only that is marked (the owner, 2026-11-27: where a module's code came from is its
  // credit, in its sheet, not a category of the page; a module from another source carries no mark).
  // (a catalog from 2026-12-17 says it: an instrument Pung's catalog takes from its maker is source Pung, not native)
  const native = (x) => (x.native !== undefined ? !!x.native : x.origin === "pung");
  // its source, as the Source filter counts it: Pung's catalog (native, or from its maker) or Schwung's
  const fromPung = (x) => x.origin === "pung";
  // a takeover: its surface on the Push is an app of its own
  const surfaceChip = (x) => (x.surface_app
    ? `<span class="surface-kind${x.surface_app_installed ? "" : " missing"}" title="${x.surface_app_installed ? "Its surface on the Push is the " + esc(x.surface_app) + " app" : "Its surface is the " + esc(x.surface_app) + " app, which is not installed on this Push: Pung's own view opens"}">Takeover</span>`
    : "");
  // Where an instrument runs (pung.live alone: site/build.py marks each row by the signed pack each platform is
  // served, the owner's yes of 2026-12-05). A platform whose pack is not published is in no row. The Move is a mark
  // since 2026-12-10 (the owner): every instrument from Schwung's catalog runs there. It says "Ableton Move" and no more:
  // the Source already names Schwung (the owner). The Push's and the Move's marks are the fleet's pictures, small. The words are the instrument page's (build.py, runs_on_words).
  const RUNS = {
    push: { name: "Push", says: "Ableton Push 3, as a device in Live",
      icon: '<rect x="1.75" y="0.9" width="12.5" height="14.2" rx="1.6"/><g fill="currentColor" stroke="none"><rect x="3.95" y="2.9" width="8.1" height="1.4" rx=".4"/><rect x="3.95" y="5.4" width="1.5" height="1.5" rx=".3"/><rect x="6.15" y="5.4" width="1.5" height="1.5" rx=".3"/><rect x="8.35" y="5.4" width="1.5" height="1.5" rx=".3"/><rect x="10.55" y="5.4" width="1.5" height="1.5" rx=".3"/><rect x="3.95" y="7.6" width="1.5" height="1.5" rx=".3"/><rect x="6.15" y="7.6" width="1.5" height="1.5" rx=".3"/><rect x="8.35" y="7.6" width="1.5" height="1.5" rx=".3"/><rect x="10.55" y="7.6" width="1.5" height="1.5" rx=".3"/><rect x="3.95" y="9.8" width="1.5" height="1.5" rx=".3"/><rect x="6.15" y="9.8" width="1.5" height="1.5" rx=".3"/><rect x="8.35" y="9.8" width="1.5" height="1.5" rx=".3"/><rect x="10.55" y="9.8" width="1.5" height="1.5" rx=".3"/><rect x="3.95" y="12" width="1.5" height="1.5" rx=".3"/><rect x="6.15" y="12" width="1.5" height="1.5" rx=".3"/><rect x="8.35" y="12" width="1.5" height="1.5" rx=".3"/><rect x="10.55" y="12" width="1.5" height="1.5" rx=".3"/></g>' },
    mac: { name: "Mac", says: "a Mac, in Ableton Live, Reaper, Bitwig, GarageBand or any VST3 or Audio Unit host",
      icon: '<path d="M3.25 4.25h9.5v6.5h-9.5zM1 12.75h14"/>' },
    pc: { name: "PC", says: "a PC, in Ableton Live or any VST3 host",
      icon: '<path d="M1.75 3.25h12.5v8.5H1.75zM5.5 14.25h5M8 11.75v2.5"/>' },
    linux: { name: "Linux", says: "a Linux computer, in Reaper",
      icon: '<path d="M1.75 3.25h12.5v8.5H1.75zM5.5 14.25h5M8 11.75v2.5M4.25 5.5l1.75 1.5-1.75 1.5M7.25 8.75h3.5"/>' },
    move: { name: "Move", says: "Ableton Move",
      icon: '<rect x="0.75" y="4.25" width="14.5" height="7.5" rx="1.5"/><g fill="currentColor" stroke="none"><rect x="2.4" y="5.6" width="2.9" height="1.2" rx=".3"/><circle cx="7" cy="6.2" r=".6"/><circle cx="8.65" cy="6.2" r=".6"/><circle cx="10.3" cy="6.2" r=".6"/><circle cx="11.95" cy="6.2" r=".6"/><circle cx="13.6" cy="6.2" r=".6"/><rect x="2.55" y="8" width="1.4" height="1.05" rx=".25"/><rect x="4.45" y="8" width="1.4" height="1.05" rx=".25"/><rect x="6.35" y="8" width="1.4" height="1.05" rx=".25"/><rect x="8.25" y="8" width="1.4" height="1.05" rx=".25"/><rect x="10.15" y="8" width="1.4" height="1.05" rx=".25"/><rect x="12.05" y="8" width="1.4" height="1.05" rx=".25"/><rect x="2.55" y="9.7" width="1.4" height="1.05" rx=".25"/><rect x="4.45" y="9.7" width="1.4" height="1.05" rx=".25"/><rect x="6.35" y="9.7" width="1.4" height="1.05" rx=".25"/><rect x="8.25" y="9.7" width="1.4" height="1.05" rx=".25"/><rect x="10.15" y="9.7" width="1.4" height="1.05" rx=".25"/><rect x="12.05" y="9.7" width="1.4" height="1.05" rx=".25"/></g>' },
  };
  const RUN_ORDER = ["mac", "pc", "linux", "push", "move"]; // (computers first, then the devices: the owner, 2026-12-10; build.py the same)
  const runsOf = (x) => RUN_ORDER.filter((k) => (x.runs_on || []).includes(k));
  const runIcon = (k) => `<svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.4">${RUNS[k].icon}</svg>`;
  // the card's marks: icons, each named in its title; the group says them all to a screen reader
  const runsMarks = (x) => {
    const r = runsOf(x);
    return r.length ? `<span class="runs" role="img" aria-label="Runs on ${r.map((k) => RUNS[k].name).join(", ")}">${r.map((k) => `<span class="run ${k}" title="Runs on ${esc(RUNS[k].says)}">${runIcon(k)}</span>`).join("")}</span>` : "";
  };
  const originChip = (x) => (native(x) ? `<span class="origin pung" title="Written for Pung alone">Pung native</span>` : "");

  function render() {
    const root = $("modules-view");
    if (!root || root.hidden) return;
    const d = m.data;
    renderStatus(d);
    renderBanner(d);
    const list = rows();
    const all = (d && d.modules || []).filter((x) => x.supported);
    const counts = { installed: all.filter((x) => x.installed).length, updates: all.filter((x) => x.status === "update").length };
    setText("mod-count-installed", counts.installed);
    setText("mod-count-pung", all.filter(fromPung).length);
    setText("mod-count-schwung", all.filter((x) => !fromPung(x)).length);
    setText("mod-count-updates", counts.updates);
    // Runs on (pung.live): a button for each platform whose pack was read, the group only when there is a choice
    const plats = (d && d.catalog && d.catalog.platforms) || [];
    if ($("mod-runs")) {
      $("mod-runs").hidden = plats.length < 2;
      RUN_ORDER.forEach((k) => {
        const b = document.querySelector(`#mod-runs button[data-runs="${k}"]`);
        if (b) b.hidden = !plats.includes(k);
        setText("mod-count-run-" + k, all.filter((x) => (x.runs_on || []).includes(k)).length);
      });
    }
    if ($("mod-count-face")) $("mod-count-face").textContent = all.filter((x) => customOf(x)).length || "";
    renderMade(all);
    $("mod-search").placeholder = `Search ${all.length} instruments`;
    askCounts();
    if (d) renderHero(all);
    const grid = $("mod-grid");
    // (on pung.live the grid's cards stand in the page before this runs - a crawler's grid, site/build.py - and stay until the catalog is read)
    if (!d) { if (!(PUBLIC && grid.querySelector(".mod"))) grid.innerHTML = `<div class="empty">${PUBLIC && m.tried ? "The catalog could not be read." : "Reading the catalog…"}</div>`; return; }
    if (!list.length) {
      grid.innerHTML = `<div class="empty">${!all.length ? "The catalog is empty or could not be read."
        : SIDE.on && m.by && m.by === SIDE.you && !m.q.trim() && m.filter === "all" && m.show === "all" && m.source === "all" && m.runs === "all" ? esc(SIDE.emptyYou)
        : m.by ? `No instrument by ${esc(m.by)} matches.` : "No instrument matches."}</div>`;
    } else {
      // keep the cards (and the focus) where they are; replace what changed
      const keep = new Map([...grid.querySelectorAll(".mod")].map((el) => [el.dataset.id, el]));
      grid.innerHTML = "";
      // by kind, while every kind is shown (the owner, 2026-12-18: the Instruments pages and a maker's page "by kind",
      // "make it a worldclass ux experience"): a section each, the kind in its colour with how many, the cards by name.
      // One kind chosen is its own heading already: no section then.
      const grouped = m.filter === "all";
      const byName = (a, b) => String(a.name).localeCompare(String(b.name), undefined, { sensitivity: "base" });
      const order = grouped
        ? KIND_ORDER.concat([...new Set(list.map((x) => x.component_type))].filter((k) => !KIND_ORDER.includes(k)))
          .flatMap((k) => list.filter((x) => x.component_type === k).sort(byName))
        : list.slice().sort(byName);
      let kindNow = null;
      order.forEach((x) => {
        if (grouped && x.component_type !== kindNow) {
          kindNow = x.component_type;
          const t = TYPE[kindNow] || { plural: String(kindNow || "Other"), cls: "" };
          const n = list.filter((y) => y.component_type === kindNow).length;
          const h = document.createElement("h3");
          h.className = "mod-kind " + t.cls;
          h.innerHTML = `<span>${esc(t.plural)}</span><em>${n}</em>`;
          grid.appendChild(h);
        }
        const html = card(x);
        let el = keep.get(x.id);
        if (!el || el.dataset.sig !== html) {
          const t = document.createElement("template");
          t.innerHTML = html.trim();
          el = t.content.firstChild;
          el.dataset.sig = html;
          wireCard(el, x);
        }
        grid.appendChild(el);
      });
    }
    const hidden = (d.modules || []).filter((x) => !x.supported).length;
    $("mod-foot").textContent = hidden ? `${hidden} Move tools are not listed: Pung runs instruments and effects.` : "";
    const badge = $("view-modules-badge");
    if (badge) { badge.textContent = counts.updates || ""; badge.hidden = !counts.updates; }
    renderUpdateAll(all);
    if (m.open) renderSheet();
  }

  function renderStatus(d) {
    const s = $("mod-status");
    if (!s) return; // (the makers' Instruments has the maker's numbers in its head instead: site/way.js)
    if (PUBLIC) {
      const c = (d && d.catalog) || {};
      s.textContent = d ? `${c.pung ? "Pung " + c.pung + " · " : ""}${(d.modules || []).length} modules · catalog of ${c.generated_at ? fmtDate(c.generated_at.slice(0, 10)) : "?"}` : "";
      return;
    }
    if (m.down) { s.innerHTML = m.applying ? `<span class="warn">Pung is starting again…</span>` : ""; return; }
    if (!d) { s.textContent = ""; return; }
    if (IPAD) {
      const n = (d.modules || []).filter((x) => x.installed).length;
      s.textContent = `${n} instrument${n === 1 ? "" : "s"} in the Pung app on this ${HERE} · new ones come with updates of the app`;
      s.title = ""; return;
    }
    if (MOVE) {
      const n = (d.modules || []).filter((x) => x.installed).length, o = (d.modules || []).filter((x) => moveOffers(x)).length;
      s.textContent = `${n} instrument${n === 1 ? "" : "s"} in Schwung on this Move` + (o ? ` · ${o} of Pung's own to install or update` : "");
      s.title = ""; return;
    }
    const c = d.catalog || {};
    const when = c.fetched_at ? ago(new Date(c.fetched_at)) : "";
    // A player reads what it MEANS; the machine's own words are kept for
    // whoever needs them (the title, and the log). "Get \"http://…\": dial
    // tcp …: connect: connection refused" in a view head is a developer
    // talking to himself (the owner saw one, 2026-11-30).
    if (c.offline && c.have) {
      s.innerHTML = `<span class="warn">Offline</span> · your instruments are all here; this list was read ${esc(when)}`;
      s.title = c.error || "";
    } else if (c.offline) {
      s.innerHTML = `<span class="warn">pung.live cannot be reached</span> · the instruments on this deployment are unaffected`;
      s.title = c.error || "";
    }
    else {
      // where the pack is from (modpack.go): pung.live's, or the one that came with Pung
      const when = c.generated_at ? ago(new Date(c.generated_at)) : "?";
      const from = c.source === "pung.live" ? "Instruments from pung.live" : c.source === "pung" ? "The instruments that came with Pung" : "Catalog";
      s.textContent = `${from} · updated ${when}`;
      s.title = c.source === "pung" && c.pack_error ? `pung.live was not read (${c.pack_error}): Pung goes on with its own instruments` : "";
    }
  }

  // Update all: every module with an update, queued at once (each installs as
  // its own Update does, one after another); while they install, how far
  function renderUpdateAll(all) {
    const b = $("mod-update-all");
    if (!b) return;
    const ups = all.filter((x) => x.status === "update");
    const busy = (x) => x.job && !["done", "failed"].includes(x.job.state);
    const going = ups.filter(busy).length, left = ups.length - going;
    b.hidden = !ups.length || m.down;
    if (!ups.length) return;
    b.disabled = !left;
    b.textContent = left ? `Update all (${left})` : `Updating ${going}…`;
    b.title = left ? `Update the ${left} instrument${left === 1 ? "" : "s"} with a newer version in the catalog` : "";
  }

  function renderBanner(d) {
    const b = $("mod-banner");
    if (!b) return;
    if (!b) return;
    if (PUBLIC) { b.hidden = true; return; }
    const ap = d && d.apply;
    // the board says an Apply as it runs and how it ended, on every section and in every tab (wait.js: a hold on a
    // Push, a band on a computer); this banner says only what is ready for Live
    const board = !!window.PungWait;
    if (m.down && !m.applying) { b.hidden = true; return; } // the page's own bar says Pung is not answering
    if (board && (m.down || (d && d.restarting) || (ap && ap.state === "restarting-live"))) { b.hidden = true; return; }
    if (m.down || (d && d.restarting)) {
      b.hidden = false;
      b.className = "mod-banner busy";
      b.innerHTML = MAC ? `<div><b>Applying.</b> Pung is starting again with the new instruments. Its devices in Live pause for a few seconds and come back as they were.</div><span class="spin" aria-hidden="true"></span>`
        : `<div><b>Applying.</b> Pung is starting again with the new instruments, then Live restarts and opens your Set again.</div><span class="spin" aria-hidden="true"></span>`;
      return;
    }
    if (ap && ap.state === "restarting-live") {
      b.hidden = false;
      b.className = "mod-banner busy";
      b.innerHTML = `<div><b>Live is restarting.</b> It opens your Set again in a few seconds: the new instruments are in its browser under Pung.</div><span class="spin" aria-hidden="true"></span>`;
      return;
    }
    const pend = (d && d.pending) || [];
    if (pend.length) {
      b.hidden = false;
      b.className = "mod-banner";
      // a Mac: Pung never touches Live on a computer. It takes the modules in itself, and says what is the player's to do.
      b.innerHTML = MAC ? `<div><b>Ready for Live:</b> ${pend.map(esc).join(", ")}.<br>
        <span class="sub">Pung starts again to take them in: its devices in Live pause for a few seconds and come back as they were. Live lists new instruments after you have restarted it.</span></div>
        <button type="button" class="primary" id="mod-apply" data-needs="live instruments">Take them in</button>`
        : `<div><b>Ready for Live:</b> ${pend.map(esc).join(", ")}.<br>
        <span class="sub">Live shows new instruments after it restarts. It reopens your Set as it is now, unsaved changes included.</span></div>
        <button type="button" class="primary" id="mod-apply" data-needs="live instruments">Restart Live now</button>`;
      $("mod-apply").onclick = apply;
      if (board) PungWait.render(); // (it waits, with its reason, while another task holds Live or instruments install)
      return;
    }
    if (board && ap && (ap.state === "done" || ap.state === "failed")) { b.hidden = true; return; } // (the board says it)
    if (ap && ap.state === "done" && Date.now() - new Date(ap.at) < 120000) {
      b.hidden = false;
      b.className = "mod-banner ok";
      b.innerHTML = ap.live === "yours" ? `<div><b>Pung has them:</b> ${esc((ap.applied || []).join(", "))}. Restart Live, and they are in its browser under Plug-Ins, Pung.</div>`
        : `<div><b>Done.</b> ${esc((ap.applied || []).join(", "))}: Live has them now.</div>`;
      return;
    }
    if (ap && ap.state === "failed") {
      b.hidden = false;
      b.className = "mod-banner bad";
      b.innerHTML = `<div><b>Live did not restart:</b> ${esc(ap.error || "")}. Restart it from the Push to see the new instruments.</div>`;
      return;
    }
    b.hidden = true;
  }

  function badges(x) {
    const out = [];
    if (customOf(x)) out.push(`<span class="tag iface" title="It opens on a front panel of its own, drawn in its own design language: the same on a Push, in Live's device chain and in a plug-in's window">Custom interface</span>`);
    if (x.license && x.license.spdx) out.push(`<span class="tag" title="Licence: ${esc(x.license.from || "")}">${esc(shortLicence(x.license.spdx))}</span>`);
    if (x.license && x.license.noncommercial) out.push(`<span class="tag" title="May not be sold or used commercially">Non-commercial</span>`);
    if (needsFiles(x)) out.push(`<span class="tag need" title="${esc(needText(x))}">${x.installed && !x.assets_ready ? "ROM missing" : "Needs ROM"}</span>`);
    if (x.in_use) out.push(`<span class="tag">In your Set${x.in_use > 1 ? " ×" + x.in_use : ""}</span>`);
    const l = x.limits || {};
    if (l.one) out.push(`<span class="tag limit" title="${esc(oneText(l))}">One at a time</span>`);
    if (l.emulator) out.push(`<span class="tag limit" title="${esc(emuText(l))}">Emulator</span>`);
    return out.join("");
  }
  // a module's limits (limits.go), in words
  // The limits are a deployment's own (deployment.go): its Pung says what it runs on and what that carries.
  // pung.live's catalog has no deployment: it speaks of the Push, the hardware the numbers were measured on.
  const dep = () => (m.data && m.data.deployment) || { kind: "push", name: "Push", limits: { emulators: 2 } };
  function oneText(l) {
    return l.one === "refuses"
      ? "One instance at a time: a second one in the Set reports an error and stays silent. Remove the first to use it."
      : "One instance at a time: a second one in the Set stays silent and says Waiting; it starts the moment the first is removed.";
  }
  // what an emulator costs and when it costs nothing (limits.go: cost in percent of one core, rests)
  function emuText(l) {
    const d = dep(), push = d.kind === "push", n = d.limits && d.limits.emulators;
    const cores = l.cost ? (l.cost / 100).toFixed(1).replace(/\.0$/, "") : "";
    // what it costs was measured on a Push: said only there (and on pung.live, as the Push's)
    const cost = !push ? "An emulated hardware DSP."
      : cores ? `An emulated hardware DSP: about ${cores} of the Push's four processor cores while it plays.` : "An emulated hardware DSP: it takes most of a processor core.";
    const rest = l.rests ? " In silence it rests and takes none, and wakes with the next note, on time."
      : l.host_rests ? " In silence it rests and takes next to none, and wakes with the next note, on time." : "";
    const count = { 2: "Two", 3: "Three", 4: "Four" }[n] || n;
    // a Push carries a count; a Mac and a PC run as many as they have room for, of one kind too (deployment.go,
    // govcost.go: what one takes is read on the machine itself)
    const many = n ? ` ${count} emulators run at once on a ${d.name}, and only while it has room for them: another waits, silent, and starts by itself when there is.`
      : !push ? ` As many run at once as this ${d.name} has room for, several of this one too: one more waits, silent, and starts by itself when there is room.` : "";
    return cost + rest + many;
  }

  // on pung.live a module is shown, not installed (the owner, 2026-11-27: no install button there, on a card
  // or in a module's sheet): that is done on a deployment's own page, one press away in the place switcher
  function action(x) {
    if (PUBLIC) return "";
    if (IPAD) return x.installed ? `<span class="done" title="It comes with the Pung app: a new version arrives with an update of the app">In the app</span>` : "";
    if (MOVE && !moveOffers(x)) return `<a class="act" href="${esc(schwungPage(x))}" target="schwung-manager" rel="noopener" title="${x.restart ? esc(MOVE_RESTART) + " " : ""}Its page in Schwung Manager: installed, updated and removed there">${x.restart ? "After the next start · " : ""}In Schwung ↗</a>`;
    const j = x.job;
    if (j && !["done", "failed"].includes(j.state)) {
      const pct = j.state === "downloading" && j.total ? Math.round((100 * j.done) / j.total) : null;
      return `<div class="progress" role="progressbar" aria-label="${esc(STATE[j.state] || j.state)}" ${pct !== null ? `aria-valuenow="${pct}" aria-valuemin="0" aria-valuemax="100"` : ""}>
        <i style="width:${pct !== null ? pct : 100}%" class="${pct === null ? "indet" : ""}"></i></div>
        <span class="pstate">${esc(STATE[j.state] || j.state)}${pct !== null ? " " + pct + "%" : "…"}</span>`;
    }
    if (j && j.state === "failed") return `<button type="button" class="act retry" data-act="install">Try again</button>`;
    if (x.status === "needs-pung") return `<a class="act" href="${PUBLIC ? "../manual.html#update" : "https://pung.live/manual.html#update"}" ${PUBLIC ? "" : 'target="_blank" rel="noopener"'} title="This instrument needs Pung ${esc(x.needs_pung)} or later: update Pung first">Needs Pung ${esc(x.needs_pung)}</a>`;
    if (x.status === "update") return `<button type="button" class="act primary" data-act="install"${x.repacked ? ' title="The same version, packed again by Pung with files the first package left out"' : ""}>${x.repacked ? "Update (new build)" : "Update to " + esc(x.version)}</button>`;
    if (x.status === "installed" && x.asleep) {
      // asleep for one of two reasons, each with its own way back (netdormant.go)
      const earned = /share/.test(x.asleep_why || "");
      return earned
        ? `<button type="button" class="act mod-asleep" data-act="earn" title="${esc(x.asleep_why)}. Nothing was deleted: share both again and it plays.">Asleep \u00b7 share both to wake it</button>`
        : `<span class="done mod-asleep" title="It came over the open instrument network, which this deployment has left. Nothing was deleted: rejoin the network and it plays again.">Asleep \u00b7 rejoin the network</span>`;
    }
    if (x.status === "installed") return `<span class="done">Installed ${esc(x.installed || "")}</span>`;
    if (x.status === "builtin") return `<span class="done">Built into Pung</span>`;
    // Pung's own instruments come through the network, to players who share
    // both their presets and their stacks (network.go, earned by sharing). The card
    // says so where Install would be, and the press is the two switches.
    if (x.status === "earn") {
      if (PUBLIC) return `<span class="done mod-earn" title="${EARN_WHY}">Through the network</span>`;
      return `<button type="button" class="act mod-earn" data-act="earn" title="${EARN_WHY}">Share both and it is yours</button>`;
    }
    return `<button type="button" class="act" data-act="install">Install</button>`;
  }

  // EARN_WHY: the one sentence, the same on the card, in the sheet and in
  // Pung's own refusal (network.go, whyNotGiven)
  const EARN_WHY = "Pung's own instruments come through the open instrument network, to players who share their presets and stacks. Switch both on in Setup and it is yours; switch one off and it sleeps until both are back.";

  // the category's name, as the catalogues and Pung's site name it
  // who made it, and who brought it over (the catalog keeps both in one line: "X (port: Y)", "X (Pung module: Y)")
  function makers(by) {
    by = String(by || "");
    let k = /^(.*?)\s*\(Pung module:\s*([^)]+)\)\s*$/.exec(by);
    if (k) return { maker: k[1], port: k[2], pung: true };
    k = /^(.*?)\s*\(port:\s*([^)]+)\)\s*$/.exec(by) || /^(.*?)\s*·\s*port:\s*(.+)$/.exec(by);
    if (k) return { maker: k[1], port: k[2] };
    k = /^(\S+) \(Pung module\),? ?(.*)$/.exec(by);
    if (k) return { maker: k[1], port: "", note: k[2] };
    return { maker: by, port: "" };
  }
  // On pung.live every maker named is a link to their page there (the owner, 2026-12-17: "on all the assets in the
  // player pages for instruments, presets, stacks i must be able to link to the makers page"). The site's catalog
  // data names each instrument's makers as its credits spell them (x.makers, site/makers.json); who of them brought
  // it over is whoever the catalog's "port" names. A deployment's own page has no makers' pages: the names alone.
  const MAKERS_AT = String((document.body && document.body.dataset.makers) || "");
  const norm = (s) => String(s || "").toLowerCase().replace(/[^a-z0-9]/g, "");
  const maker = (n) => (MAKERS_AT ? `<a class="maker" href="${esc(MAKERS_AT + encodeURIComponent(n))}"><b>${esc(n)}</b></a>` : `<b>${esc(n)}</b>`);
  function whoMade(x) {
    const k = makers(x.author);
    if (!k.maker) return "";
    const names = Array.isArray(x.makers) ? x.makers : [];
    if (names.length) {
      // (who brought it over: the site works it out, aliases and all: build.py, brought_over)
      const p = norm(k.port);
      const port = Array.isArray(x.brought) ? names.filter((n) => x.brought.includes(n)) : p ? names.filter((n) => p.includes(norm(n))) : [];
      const made = names.filter((n) => !port.includes(n));
      return `${(made.length ? made : names).map(maker).join(", ")}${k.note ? ", " + esc(k.note) : ""}${port.length && made.length ? (k.pung ? " · a Pung instrument by " : " · brought over by ") + port.map(maker).join(", ") : ""}`;
    }
    return `<b>${esc(k.maker)}</b>${k.note ? ", " + esc(k.note) : ""}${k.port ? (k.pung ? ` · a Pung instrument by ${esc(k.port)}` : ` · brought over by ${esc(k.port)}`) : ""}`;
  }
  const byLine = (x) => { const w = whoMade(x); return w ? "by " + w : ""; };

  // ---- the makers' side of pung.live (site/makers.js, make.html) ----------------------------------------------------
  // The players' Instruments page seen from a maker's side, as the makers' Presets and Stacks are the players'
  // finder seen from there (the owner, 2026-12-17: "it should show the makers specific perspective - as the makers
  // preset page and stacks page are"; "Consistency is key across pages"). "Made by" heads the narrowing, in the
  // finder's own form (a row of pills: You, All makers, then each maker with how many), and the page opens on the
  // player's own. An instrument is a maker's when the maker is among the names its credits give (x.makers, and who
  // brought it over, x.brought): a maker's name in the catalog is kept for that maker's account (the account
  // service's reserved names), so "You" can go by the name.
  const SIDE = { on: false, you: "", changed: null, emptyYou: "" };
  const INST_AT = String((document.body && document.body.dataset.instruments) || "");
  const creditsOf = (x) => {
    const names = (Array.isArray(x.makers) ? x.makers : []).concat(Array.isArray(x.brought) ? x.brought : []);
    if (names.length) return names;
    const k = makers(x.author);
    return [k.maker, k.port].filter(Boolean);
  };
  const madeBy = (x, name) => { const n = norm(name); return !!n && creditsOf(x).some((c) => norm(c) === n); };
  function renderMade(all) {
    const box = $("mod-made"), ul = $("mod-makers");
    if (!box || !ul) return;
    const tally = new Map();
    all.forEach((x) => [...new Set(creditsOf(x))].forEach((c) => tally.set(c, (tally.get(c) || 0) + 1)));
    const mine = SIDE.you ? all.filter((x) => madeBy(x, SIDE.you)).length : 0;
    const q = m.mq.trim().toLowerCase();
    const others = [...tally.entries()].filter(([c]) => !SIDE.you || norm(c) !== norm(SIDE.you))
      .sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0])).filter(([c]) => !q || c.toLowerCase().includes(q));
    // (a maker chosen by the address and not among the first shown still has their pill)
    const shown = others.slice(0, q ? 60 : 24);
    if (m.by && (!SIDE.you || norm(m.by) !== norm(SIDE.you)) && !shown.some(([c]) => c === m.by)) shown.unshift([m.by, all.filter((x) => madeBy(x, m.by)).length]);
    const head = (SIDE.on && SIDE.you ? `<li class="nb-you"><button type="button" data-maker="${esc(SIDE.you)}" aria-pressed="${m.by === SIDE.you}"><span>You <small>${esc(SIDE.you)}</small></span><span class="n">${mine}</span></button></li>` : "")
      + `<li class="nb-all"><button type="button" data-maker="" aria-pressed="${!m.by}"><span>All makers</span><span class="n"></span></button></li>`;
    const sig = head + JSON.stringify(shown) + m.by;
    if (ul.dataset.sig === sig) return;
    ul.dataset.sig = sig;
    ul.innerHTML = head + shown.map(([c, n]) => `<li><button type="button" data-maker="${esc(c)}" aria-pressed="${m.by === c}"><span>${esc(c)}</span><span class="n">${n}</span></button></li>`).join("")
      + (q && !shown.length ? `<li><span class="n" style="padding:4px 6px">no maker by that name</span></li>` : "");
    ul.querySelectorAll("[data-maker]").forEach((b) => (b.onclick = () => choose(b.dataset.maker)));
  }
  function choose(by) {
    m.by = by;
    render();
    if (SIDE.changed) SIDE.changed(m.by);
  }
  // what site/makers.js drives, in the finder's own words (network.js: mount, you, maker)
  window.PungCatalog = {
    mount(kind, o) {
      o = o || {};
      SIDE.on = true;
      SIDE.you = o.you || "";
      SIDE.changed = o.changed || null;
      SIDE.emptyYou = o.emptyYou || "";
      m.by = o.by || "";
      const mq = $("mod-mq");
      if (mq) mq.oninput = (e) => { m.mq = e.target.value; render(); };
      render();
    },
    you(name, choose) {
      SIDE.you = name || "";
      if (choose !== undefined) m.by = choose || "";
      render();
    },
    maker: () => m.by,
    // of: what a maker has in the catalog, once it is read (site/way.js: where they stand, their numbers)
    of: (name) => Promise.all([loaded, shotsRead]).then(() => (m.data && m.data.modules || []).filter((x) => x.supported && madeBy(x, name))
      .map((x) => ({ id: x.id, name: x.name, version: x.version, updated: x.updated || x.released || "", custom: !!customOf(x) }))),
  };
  let readyNow;
  const loaded = new Promise((r) => (readyNow = r));

  // ---- hearing an instrument, and the hero (site/docs/LIBRARY-UX.md) -------------------------------------------
  // The network's presets for an instrument are what it sounds like: a card says how many there are and plays
  // them (the dock, player.js). The page opens on one of Pung's own instruments, its screen large: on pung.live
  // the site's own picture and film of it, with a sound in it (data-hero), on a deployment its front panel.
  const FINDER = () => window.PungFinder || null;
  // (a deployment has the five pictures itself, src/web/hero/; the films are pung.live's alone)
  const HEROFILMS = String(document.body.dataset.hero || "");
  const HEROPICS = HEROFILMS || (PUBLIC ? "" : "/hero/");
  const H = { at: "", counts: null, asked: false };
  function askCounts() {
    if (H.asked || !FINDER() || !FINDER().presetCounts) return;
    H.asked = true;
    FINDER().presetCounts().then((c) => { H.counts = c || {}; render(); }).catch(() => { H.counts = {}; });
  }
  const presetsOf = (x) => (H.counts && H.counts[x.id]) || 0;
  const hearBtn = (x, cls) => (presetsOf(x) ? `<button type="button" class="${cls}" data-hear="${esc(x.id)}" aria-label="Hear ${esc(x.name)}: ${presetsOf(x)} presets"><svg viewBox="0 0 16 16" aria-hidden="true"><path d="M4 2l10 6-10 6z"/></svg>${cls === "lx-hear" ? presetsOf(x) + " presets" : "Hear it"}</button>` : "");
  function hear(id) { const x = (m.data && m.data.modules || []).find((r) => r.id === id); if (x && FINDER()) FINDER().hearModule(x.id, x.name); }
  function renderHero(all) {
    const tb = $("mod-search") && $("mod-search").closest(".toolbar");
    let box = $("mod-hero");
    const own = all.filter((x) => native(x) && customOf(x));
    const plain = !m.q.trim() && m.filter === "all" && m.show === "all" && m.source === "all" && m.runs === "all";
    if (!tb || !own.length || !plain || MOVE || SIDE.on) { if (box) box.hidden = true; return; }
    if (!box) {
      box = document.createElement("section");
      box.id = "mod-hero"; box.className = "lx-hero lx-stage";
      tb.parentNode.insertBefore(box, tb);
      box.addEventListener("click", (e) => {
        const b = e.target.closest("[data-hero],[data-hear],[data-open]");
        if (!b) return;
        if (b.dataset.hero) { H.at = b.dataset.hero; box.dataset.sig = ""; render(); }
        else if (b.dataset.hear) hear(b.dataset.hear);
        else if (b.dataset.open) openSheet(b.dataset.open);
      });
    }
    box.hidden = false;
    const x = own.find((r) => r.id === H.at) || own.find((r) => r.id === "vivace") || own[0];
    H.at = x.id;
    const sig = [x.id, own.map((r) => r.id).join(","), presetsOf(x), shotsV].join("|");
    if (box.dataset.sig === sig) return;
    box.dataset.sig = sig;
    const t = TYPE[x.component_type] || { label: "" };
    const pic = (r) => (HEROPICS ? `${HEROPICS}${encodeURIComponent(r.id)}.png` : shotURL(r, shotsOf(r).panel));
    const first = String(x.description || "").split(":")[0].split(" (")[0];
    box.innerHTML = `<div class="lx-hero-top">
        <div class="lx-hero-copy">
          <p class="kicker">Pung native · ${esc(t.label)}</p>
          <h2>${esc(x.name)}</h2>
          <p class="lede">${esc(first)}.</p>
          <p class="mk">${whoMade(x)}</p>
          <div class="lx-hero-act">${hearBtn(x, "btn primary")}<button type="button" class="btn on-stage" data-open="${esc(x.id)}">Open ${esc(x.name)}</button>
            <span class="has">${presetsOf(x) ? `${presetsOf(x)} presets in the network` : needsFiles(x) ? "its sounds are your own firmware's" : ""}</span></div>
        </div>
        <div class="lx-hero-pick" role="group" aria-label="Pung's own instruments"><p class="kicker">Written for Pung</p>
          ${own.map((r) => `<button type="button" data-hero="${esc(r.id)}" aria-pressed="${r.id === x.id}"><img src="${pic(r)}" alt="" onerror="this.src='${shotURL(r, shotsOf(r).panel)}'; this.onerror=null">${esc(r.name)}</button>`).join("")}
        </div>
      </div>
      <div><div class="lx-screen"><img src="${pic(x)}" alt="${esc(x.name)}'s screen" onerror="this.src='${shotURL(x, shotsOf(x).panel)}'; this.onerror=null">${HEROFILMS ? `<video src="${HEROFILMS}${encodeURIComponent(x.id)}.mp4" muted loop playsinline autoplay aria-hidden="true" onerror="this.remove()"></video>` : ""}</div>
        <div class="lx-encoders" aria-hidden="true">${"<i></i>".repeat(8)}</div></div>`;
  }

  function catLabel(x) {
    const tax = (m.data && m.data.catalog && m.data.catalog.taxonomy) || {};
    const f = ((tax.subcategories || {})[x.component_type] || []).find((c) => c.id === x.subcategory);
    return f ? f.label : (x.subcategory || "").replace(/-/g, " ");
  }

  function card(x) {
    const t = TYPE[x.component_type] || { label: x.component_type, cls: "" };
    const err = x.job && x.job.state === "failed" ? `<p class="err" role="alert">${esc(x.job.error)}</p>` : "";
    const cat = catLabel(x);
    const tags = (x.tags || []).filter((g) => g !== "needs-assets").slice(0, 3);
    const sh = shotsOf(x);
    // its own interface, edge to edge, as every interface shows it: what it looks like is the first thing told
    const pic = sh && (sh.panel || sh.default);
    const second = pic && ((sh.pages || []).map((pg) => pg.file).find((f) => f !== pic));
    const face = pic ? `<figure class="face"><img src="${shotURL(x, pic)}" alt="${esc(x.name)}'s screen: ${sh.panel ? "its front panel" : "its first page"}" width="960" height="160" loading="lazy" decoding="async">${second ? `<img class="f2" src="${shotURL(x, second)}" alt="" width="960" height="160" loading="lazy" decoding="async">` : ""}</figure>` : "";
    return `<article class="mod ${t.cls}${native(x) ? " native" : ""}${pic ? " has-face" : ""}" data-id="${esc(x.id)}" tabindex="0" aria-label="${esc(x.name)}, ${esc(t.label)}${native(x) ? ", Pung native" : ""}${sh && sh.panel ? ", custom interface" : ""}">
      ${face}<div class="top"><h3>${PUBLIC ? `<a class="mod-link" href="${esc(INST_AT)}${encodeURIComponent(x.id)}/">${esc(x.name)}</a>` : esc(x.name)}</h3><span class="chips">${surfaceChip(x)}${originChip(x)}</span></div>
      <span class="badges"><span class="badge kind">${esc(t.label)}</span>${cat ? `<span class="badge cat">${esc(cat)}</span>` : ""}</span>
      <p class="by"><span title="${esc(x.author || "")}">${byLine(x)}</span><span class="ver">v${esc(String(x.installed && x.status !== "update" ? x.installed : x.version).replace(/^v/, ""))}</span></p>
      <p class="desc" title="${esc(x.description || "")}">${esc(x.description || "")}</p>
      ${tags.length ? `<div class="pills">${tags.map((g) => `<span class="pill">${esc(g)}</span>`).join("")}</div>` : ""}
      <div class="tags">${badges(x)}</div>${err}
      <footer>${hearBtn(x, "lx-hear") || (x.updated ? `<span class="date">Updated ${esc(fmtDate(x.updated))}</span>` : "")}${PUBLIC ? runsMarks(x) : ""}${action(x)}</footer>
    </article>`;
  }
  function fmtDate(s) {
    const d = new Date(s.length === 10 ? s + "T12:00:00Z" : s);
    return isNaN(d) ? s : d.toLocaleDateString("en-US", { month: "short", day: "2-digit", year: "numeric" });
  }

  function wireCard(el, x) {
    el.addEventListener("click", (e) => {
      if (e.target.closest("a.maker")) return; // (a maker's name goes to their page)
      const hb = e.target.closest("button[data-hear]");
      if (hb) { e.stopPropagation(); hear(x.id); return; }
      const b = e.target.closest("button[data-act]");
      if (b) { e.stopPropagation(); if (b.dataset.act === "earn") earn(x); else install(x.id); return; }
      // on pung.live the name is a link to the instrument's own page (for a crawler, and for "open in a new
      // tab"): a plain click on it opens the sheet here, as a click anywhere on the card does
      if (e.target.closest("a.mod-link") && !e.metaKey && !e.ctrlKey && !e.shiftKey && e.button === 0) e.preventDefault();
      openSheet(x.id);
    });
    el.addEventListener("keydown", (e) => { if ((e.key === "Enter" || e.key === " ") && e.target === el) { e.preventDefault(); openSheet(x.id); } });
  }

  // ---- the detail sheet ------------------------------------------------------------
  function openSheet(id) {
    if (m.open !== id) m.face = 0;
    m.open = id;
    if (PUBLIC && location.hash !== "#" + encodeURIComponent(id)) history.replaceState(null, "", "#" + encodeURIComponent(id)); // a link to it
    renderSheet();
    const dlg = $("mod-sheet");
    if (!dlg.open) dlg.showModal();
  }

  function renderSheet() {
    const x = (m.data && m.data.modules || []).find((r) => r.id === m.open);
    const body = $("mod-sheet-body");
    if (!x) { $("mod-sheet").close(); return; }
    const t = TYPE[x.component_type] || { label: x.component_type, cls: "" };
    const base = (m.data.catalog && m.data.catalog.base_url) || "";
    const src = x.source || {};
    const strip = body.querySelector(".face-strip"), stripAt = strip ? strip.scrollLeft : 0; // kept over a refresh
    const facts = [
      ["Version", x.installed ? (x.status === "update" ? (x.repacked ? `${x.installed} installed, a new build of it available` : `${x.installed} installed, ${x.version} available`) : x.installed) : x.version],
      ["Category", catLabel(x) || "—"],
      ["Released", x.released ? fmtDate(x.released) : "—"],
      ["Updated", x.updated ? fmtDate(x.updated) : "—"],
      ["Licence", x.license && x.license.spdx ? `${x.license.spdx}${x.license.noncommercial && !/commercial/i.test(x.license.spdx) ? " (non-commercial)" : ""}` : "—"],
      ["Size", x.size ? bytes(x.size) : "—"],
    ];
    // where the module comes from, and what its module format gives the player, said as that
    facts.push(["Source", native(x) ? "Pung" : "Schwung"]);
    if (x.earned) facts.push(["How it comes", "Through the network, to players who share their presets and stacks - the only way. It sleeps if the sharing stops, and wakes when both are back."]);
    if (PUBLIC && runsOf(x).length) facts.push(["Runs on", runsOf(x).map((k) => RUNS[k].says).join("; ")]);
    if (MOVE) facts.push(["On this Move", x.installed ? "Schwung plays it. Pung Sync keeps its files and your presets for it in step with your other Pungs."
      : "Not on this Move yet. It is one of Pung's own instruments, built for the Move: Install puts it among Schwung's instruments, and Schwung plays it in its slots."]);
    if (IPAD) facts.push([`On this ${HERE}`, x.installed ? "It comes with the Pung app. A new version arrives with an update of the app."
      : `Not in the Pung app on this ${HERE} yet.`]);
    if (MOVE && x.restart) facts.push(["Updated", MOVE_RESTART]);
    else if (PUBLIC && runsOf(x).includes("move")) facts.push(["With a Move", "Presets you save for it on your Move and in Pung move between the two, with Pung Sync for Ableton Move."]);
    else if (!native(x)) facts.push(["Also runs on", "Ableton Move. Presets you save move between the two."]);
    const links = [];
    if (src.repo) links.push(`<a href="${esc(src.repo)}" target="_blank" rel="noopener">Repository</a>`);
    // a full address (a bundled catalog keeps its sources on GitHub), or one under the catalog's
    const srcURL = /^https?:\/\//.test(src.archive || "") ? src.archive : base + "/" + src.archive;
    if (src.archive) links.push(`<a href="${esc(srcURL)}">Source code of this build${src.archive_size ? ` (${bytes(src.archive_size)})` : ""}</a>`);
    // where a problem goes: what shows on a Push or a Mac is Pung's to hear of, whoever wrote the module
    // (Schwung's author, 2026-11-29: "Push-related issues should go to Pung")
    if (!MOVE) links.push(`<a href="https://github.com/rgeissen/push-hack-pung/issues" target="_blank" rel="noopener">Report a problem to Pung</a>`);
    body.innerHTML = `
      <header class="sheet-head ${t.cls}">
        <span class="kind">${esc(t.label)} ${originChip(x)} ${surfaceChip(x)}</span>
        <h2 id="mod-sheet-title">${esc(x.name)}</h2>
        <p class="by" title="${esc(x.author || "")}">${byLine(x)}</p>
        ${hearBtn(x, "btn primary lx-sheet-hear")}
      </header>
      ${facesSection(x)}
      <p class="desc">${esc(x.description || "")}</p>
      ${x.surface_app ? `<p class="note">${x.surface_app_installed
        ? `<b>Takeover.</b> On the Push, opening this device hands the screen, the pads and the buttons to the <b>${esc(x.surface_app)}</b> app, which edits it. That app's own way back to Live ends it.`
        : `<b>Takeover, but its app is missing.</b> Its surface on the Push is the <b>${esc(x.surface_app)}</b> app, a Push Hack that is not installed on this Push. Until it is, opening the device shows Pung's own view.`}</p>` : ""}
      ${x.limits && (x.limits.one || x.limits.emulator) ? `<p class="note limit"><b>Limits.</b> ${[x.limits.one ? oneText(x.limits) : "", x.limits.emulator ? emuText(x.limits) : ""].filter(Boolean).map(esc).join(" ")}</p>` : ""}
      <dl class="facts">${facts.filter(([, v]) => !(MOVE && v === "—")).map(([k, v]) => `<dt>${esc(k)}</dt><dd>${esc(v)}</dd>`).join("")}</dl>
      ${links.length ? `<p class="links">${links.join(" · ")}</p>` : ""}
      <section class="controls" id="mod-controls" hidden></section>
      ${x.requires && !specs(x).length && !(x.asset_state || []).length ? `<p class="req">${esc(x.requires)}</p>` : ""}
      ${assetsSection(x)}
      ${x.job && x.job.state === "failed" ? `<p class="err" role="alert">${esc(x.job.error)}</p>` : ""}
      <div class="sheet-actions">
        ${x.managed && !PUBLIC && !MOVE && !IPAD ? (x.job && !["done", "failed"].includes(x.job.state)
          // (never beside its own install or update: the server refuses it too)
          ? `<span class="wt-waits">${window.PungWait ? PungWait.strip({ state: "waits", verb: "Remove waits", for: `for its ${x.job.action === "install" ? "install" : "update"}`, fig: "" }) : ""}</span>`
          : `<button type="button" class="danger" id="mod-remove">Remove</button>`) : ""}
        <span class="grow"></span>
        ${MOVE ? (moveOffers(x) ? action(x) : "") + (x.installed ? `<a class="btn${moveOffers(x) ? "" : " primary"}" href="${esc(schwungPage(x))}" target="schwung-manager" rel="noopener">Open in Schwung Manager ↗</a>` : "") : action(x)}
      </div>
      <p class="err" id="mod-sheet-msg" role="alert" hidden></p>`;
    $("mod-sheet").classList.toggle("wide", !!shotsOf(x));
    if (body.querySelector(".face-strip")) body.querySelector(".face-strip").scrollLeft = stripAt;
    wireFaces(x);
    body.querySelectorAll("button[data-act]").forEach((b) => (b.onclick = () => (b.dataset.act === "earn" ? earn(x) : install(x.id))));
    const hb = body.querySelector("button[data-hear]");
    if (hb) hb.onclick = () => hear(x.id);
    if ($("mod-remove")) $("mod-remove").onclick = () => remove(x);
    body.querySelectorAll(".drop").forEach((z) => wireDrop(z, x));
    body.querySelectorAll("button[data-del]").forEach((b) => (b.onclick = () => delAsset(x, b.dataset.path, b.dataset.del)));
    controlsSection(x);
  }

  // ---- its controls, as its parameter table says them (src/paramtable.go) -------------
  // pung.live reads the table the catalog names beside its packages; a deployment's own page asks its Pung, which
  // also says whether the module there answers as the table says
  const ELEMENT = { knob: "Knob", switch: "Switch", list: "List", stepper: "Stepper", fact: "Fact" };
  function rangeOf(r) {
    const u = r.unit ? " " + r.unit : "";
    if (r.options && r.options.length) return r.options.length <= 6 ? r.options.join(", ") : `${r.options.length} options: ${r.options.slice(0, 4).join(", ")} …`;
    if (r.labels && r.labels.length) return r.labels.length <= 6 ? r.labels.join(", ") : `${r.labels.length} values: ${r.labels[0]} … ${r.labels[r.labels.length - 1]}`;
    if (r.type === "bool") return "Off, On";
    if (r.shown) return r.shown; // (as Pung shows it: "0 to 100 %")
    if (r.min != null && r.max != null) return `${r.min} to ${r.max}${u}`;
    return r.type === "string" ? "text" : "—";
  }
  async function controlsSection(x) {
    const box = $("mod-controls");
    if (!box) return;
    let got = null;
    try {
      if (PUBLIC) {
        const base = (m.data.catalog && m.data.catalog.base_url) || "";
        if (!x.params || !base) return;
        const r = await fetch(`${base}/params/${x.params}`);
        if (r.ok) got = { table: await r.json() };
      } else {
        const r = await fetch(`/api/params/${encodeURIComponent(x.id)}`);
        if (r.ok) got = await r.json();
      }
    } catch (e) { return; }
    const t = got && got.table;
    if (!t || !t.params || !t.params.length || m.open !== x.id || !$("mod-controls")) return;
    const counts = {};
    t.params.forEach((r) => (counts[r.element] = (counts[r.element] || 0) + 1));
    const sum = Object.keys(ELEMENT).filter((k) => counts[k]).map((k) => `${counts[k]} ${ELEMENT[k].toLowerCase()}${counts[k] > 1 ? (k === "switch" ? "es" : "s") : ""}`).join(", ");
    let here = "";
    if (!PUBLIC && got.answered) {
      here = got.same
        ? `<p class="note">Its module on this ${esc(DEPLOY_WORD)} answers exactly as its table says.</p>`
        : `<p class="note limit"><b>Its module on this ${esc(DEPLOY_WORD)} answers otherwise in ${got.differences.length} place${got.differences.length > 1 ? "s" : ""}.</b> A newer or older build than the catalog's, or one that is missing its files, says so here.</p>
           <ul class="ctl-diff">${got.differences.slice(0, 12).map((d) => `<li>${esc(d)}</li>`).join("")}${got.differences.length > 12 ? `<li>and ${got.differences.length - 12} more</li>` : ""}</ul>`;
    }
    box.innerHTML = `<details>
        <summary><b>Its ${t.params.length} controls</b> <span class="muted">${esc(sum)}</span></summary>
        ${here}
        <div class="ctl-wrap"><table class="ctl-table">
          <thead><tr><th scope="col">No.</th><th scope="col">Control</th><th scope="col">Is a</th><th scope="col">Values</th></tr></thead>
          <tbody>${t.params.map((r) => `<tr><td>${r.number != null ? r.number + 1 : "—"}</td><td>${esc(r.name)}${r.read_only ? ' <span class="muted">(read only)</span>' : ""}</td><td>${esc(ELEMENT[r.element] || r.element)}</td><td>${esc(rangeOf(r))}</td></tr>`).join("")}</tbody>
        </table></div>
        <p class="muted small">The number is the control's in every host, for good: what a host saves against it still points at it on every Pung.</p>
      </details>`;
    box.hidden = false;
    if (!PUBLIC && got.answered && !got.same) box.querySelector("details").open = true;
  }

  // ---- its own interface, in the sheet ------------------------------------------------
  // the front panel large, then every screen of its own: a strip of them to
  // step through (click, or the arrow keys as Page < > on the Push)
  function faceList(x) {
    const sh = shotsOf(x);
    if (!sh) return [];
    if (!sh.panel) {
      // Pung's own pages for it: its controls, eight to a page
      return (sh.pages || []).map((p, i) => ({ file: p.file, label: p.label || "Page " + (i + 1),
        note: i ? "A page of its controls." : "What the instrument shows when its device opens: its first eight controls, in Pung's own view." }));
    }
    const l = [{ file: sh.panel, label: "Front panel", note: "What the instrument shows when its device opens. The row along its foot is its eight controls." }];
    if (sh.segments) l.push({ file: sh.segments, label: "Segment mode", note: "The panel's sections, each named: the eight controls play the one chosen." });
    (sh.pages || []).forEach((p) => l.push({ file: p.file, label: p.label, note: "A page of its own." }));
    return l;
  }
  function facesSection(x) {
    const l = faceList(x);
    if (!l.length) return "";
    if (m.face >= l.length) m.face = 0;
    const cur = l[m.face];
    return `<section class="faces" aria-label="${esc(x.name)}'s screen">
      <figure class="face-main"><img id="face-main" src="${shotURL(x, cur.file)}" alt="${esc(x.name)}'s screen: ${esc(cur.label)}" width="960" height="160">
        <figcaption><b id="face-label">${esc(cur.label)}</b> <span id="face-count">${m.face + 1} of ${l.length}</span><span id="face-note">${esc(cur.note)}</span></figcaption></figure>
      ${l.length > 1 ? `<div class="face-strip" role="listbox" aria-label="Its screens" tabindex="0">${l.map((f, i) =>
        `<button type="button" role="option" class="thumb" data-face="${i}" aria-selected="${i === m.face}" title="${esc(f.label)}"><img src="${shotURL(x, f.file)}" alt="" width="960" height="160" loading="lazy" decoding="async"><span>${esc(f.label)}</span></button>`).join("")}</div>` : ""}
    </section>`;
  }
  function wireFaces(x) {
    const l = faceList(x);
    if (!l.length) return;
    const show = (i) => {
      m.face = (i + l.length) % l.length;
      const f = l[m.face];
      $("face-main").src = shotURL(x, f.file);
      $("face-main").alt = `${x.name}'s screen: ${f.label}`;
      $("face-label").textContent = f.label;
      $("face-count").textContent = `${m.face + 1} of ${l.length}`;
      $("face-note").textContent = f.note;
      document.querySelectorAll(".face-strip .thumb").forEach((b) => b.setAttribute("aria-selected", String(+b.dataset.face === m.face)));
      const sel = document.querySelector(`.face-strip .thumb[data-face="${m.face}"]`);
      if (sel) sel.scrollIntoView({ block: "nearest", inline: "nearest" });
    };
    document.querySelectorAll(".face-strip .thumb").forEach((b) => (b.onclick = () => show(+b.dataset.face)));
    const strip = document.querySelector(".faces");
    if (strip) strip.onkeydown = (e) => {
      if (e.key === "ArrowRight" || e.key === "ArrowDown") { e.preventDefault(); show(m.face + 1); }
      if (e.key === "ArrowLeft" || e.key === "ArrowUp") { e.preventDefault(); show(m.face - 1); }
    };
  }

  function needsFiles(x) {
    const st = x.asset_state;
    if (st && st.length) return x.assets_missing > 0;
    return specs(x).some((a) => (a.files || []).some((f) => f.required));
  }
  function specs(x) { const a = x.assets; return !a ? [] : Array.isArray(a) ? a : [a]; }
  function needText(x) {
    return specs(x).map((a) => a.description || a.label).filter(Boolean).join(" ");
  }

  function assetsSection(x) {
    const st = x.asset_state || [];
    if (!x.installed) {
      const sp = specs(x).filter((a) => (a.files || []).some((f) => f.required) || a.description);
      if (!sp.length) return "";
      return `<section class="assets"><h3>Files it needs</h3>${sp.map((a) =>
        `<p>${esc(a.description || a.label)}</p>`).join("")}<p class="sub">${PUBLIC ? "Add them where the instrument is installed, on that deployment's own Instruments page." : "Install it first; then add them here."} Pung never downloads them: they are yours to add.</p></section>`;
    }
    if (!st.length) return "";
    return `<section class="assets"><h3>Files it needs</h3>${st.map((a) => `
      <div class="asset">
        <h4>${esc(a.label || a.path)}${a.optional ? ` <span class="sub">optional</span>` : ""}</h4>
        ${a.description ? `<p>${esc(a.description)}</p>` : ""}
        ${(a.files || []).length ? `<ul class="files">${a.files.map((f) => `
          <li class="${f.ok ? "ok" : f.present ? "bad" : f.required ? "miss" : "opt"}">
            <span class="dot" aria-hidden="true"></span>
            <span class="fname">${esc(f.label || f.filename)}</span>
            <span class="fstate">${f.ok ? "present" : f.present ? esc(f.problem || "wrong file") : f.required ? "missing" : "optional"}</span>
            ${f.present ? `<button type="button" class="ghost small" data-path="${esc(a.path)}" data-del="${esc(f.filename)}" aria-label="Remove ${esc(f.label || f.filename)}">Remove</button>` : ""}
          </li>`).join("")}</ul>` : ""}
        ${(a.others || []).length ? `<p class="sub">Also in this folder: ${a.others.map(esc).join(", ")}</p>` : ""}
        <label class="drop" data-path="${esc(a.path)}" tabindex="0">
          <input type="file" multiple ${a.extensions && a.extensions.length ? `accept="${esc(a.extensions.join(","))}"` : ""}>
          <span>Drop ${esc((a.extensions || []).join(" ") || "files")} here, or <u>choose</u></span>
        </label>
        ${a.hint ? `<p class="sub">${esc(a.hint)}</p>` : ""}
      </div>`).join("")}</section>`;
  }

  function wireDrop(z, x) {
    const input = z.querySelector("input");
    const send = (files) => upload(x, z.dataset.path, [...files]);
    input.onchange = () => send(input.files);
    z.addEventListener("dragover", (e) => { e.preventDefault(); z.classList.add("over"); });
    z.addEventListener("dragleave", () => z.classList.remove("over"));
    z.addEventListener("drop", (e) => { e.preventDefault(); z.classList.remove("over"); send(e.dataTransfer.files); });
  }

  async function upload(x, path, files) {
    if (window.PungWait && $("mod-sheet-msg")) {
      // one queue with its progress (wait.js): a firmware file is tens of megabytes, and the sheet said nothing until
      // all were in; the outcome a row per file
      let reloaded = 0;
      $("mod-sheet-msg").classList.remove("err");
      const q = await PungWait.send($("mod-sheet-msg"), files, async (f, progress) => {
        const r = await PungWait.upload("PUT", `/api/catalog/${encodeURIComponent(x.id)}/assets/${encodeURIComponent(path)}/${encodeURIComponent(f.name)}`, f, progress);
        if (!r.ok) return r;
        if (r.missing === 0 && r.reloaded) reloaded = r.reloaded;
        return { ok: true, note: r.stored_as && r.stored_as !== f.name ? `recognised, stored as ${r.stored_as}` : "added" };
      }, { added: (n) => `${n} file${n === 1 ? "" : "s"} added` + (reloaded ? `: every file is there, and ${reloaded} device${reloaded > 1 ? "s" : ""} in your Set load it again` : "") });
      await load(false);
      PungWait.shown($("mod-sheet-msg"), q); // (the sheet drew itself again: its outcome stays said)
      return;
    }
    const msg = [];
    for (const f of files) {
      say(`Adding ${f.name}…`);
      const r = await api(`/api/catalog/${encodeURIComponent(x.id)}/assets/${encodeURIComponent(path)}/${encodeURIComponent(f.name)}`, { method: "PUT", body: f });
      if (!r.ok) msg.push(`${f.name}: ${r.error}`);
      else {
        msg.push(r.stored_as && r.stored_as !== f.name ? `${f.name}: recognised, stored as ${r.stored_as}` : `${f.name}: added`);
        if (r.missing === 0 && r.reloaded) msg.push(`all files are there: ${r.reloaded} device${r.reloaded > 1 ? "s" : ""} in your Set load it again`);
      }
    }
    await load(false);
    say(msg.join(". ") + ".", msg.some((t) => !/added|recognised|load it again/.test(t)));
  }

  async function delAsset(x, path, name) {
    if (!(await PungConfirm(`Remove ${name} from ${x.name}?`, "Remove", true))) return;
    const r = await api(`/api/catalog/${encodeURIComponent(x.id)}/assets/${encodeURIComponent(path)}/${encodeURIComponent(name)}`, { method: "DELETE" });
    if (!r.ok) say(r.error, true);
    await load(false);
  }

  function say(text, bad) {
    const p = $("mod-sheet-msg");
    if (!p) return;
    p.hidden = !text;
    p.textContent = text || "";
    p.className = bad ? "err" : "note";
  }

  // ---- actions ---------------------------------------------------------------------
  async function install(id) {
    const r = await api(`/api/catalog/${encodeURIComponent(id)}/install`, { method: "POST" });
    if (!r.ok) PungToast(r.error || "It could not be installed.", true);
    load(false);
  }
  // earn: the two switches on, then the install - or, where this deployment
  // is in no account yet, the way to Setup, which says what signing in gives
  async function earn(x) {
    const st = await api("/api/network").catch(() => null);
    if (!st || !st.member) {
      PungToast("Sign in with pung.live first: Setup says how.", true);
      const go = document.querySelector('.views button[data-view="setup"]');
      if (go) go.click();
      return;
    }
    if (!(await PungConfirm(`Share your presets and your stacks with the network, and ${x.name} is yours. ` +
      "Both switches go on; what you share is what you made, never a factory bank or a firmware.", "Share both"))) return;
    const r = await api("/api/network/shares", { method: "POST", body: JSON.stringify({ stacks: true, presets: true }) });
    if (!r.ok) { PungToast(r.error || "The switches did not take.", true); return; }
    if (x.status === "earn") await install(x.id); else load(false);
  }
  async function updateAll() {
    const ups = ((m.data && m.data.modules) || []).filter((x) => x.supported && x.status === "update" &&
      !(x.job && !["done", "failed"].includes(x.job.state)));
    if (!ups.length) return;
    const size = ups.reduce((n, x) => n + (x.size || 0), 0);
    const names = ups.slice(0, 6).map((x) => x.name).join(", ") + (ups.length > 6 ? ` and ${ups.length - 6} more` : "");
    if (!(await PungConfirm(`Update ${ups.length} instrument${ups.length === 1 ? "" : "s"}${size ? ` (${bytes(size)})` : ""}: ${names}? ` +
      "They install one after another; Live sees them once it restarts, which this page then offers.", "Update all"))) return;
    $("mod-update-all").disabled = true;
    const r = await api("/api/catalog/update-all", { method: "POST" });
    const failed = Object.entries((r && r.failed) || {});
    if (failed.length) PungToast(failed.map(([id, e]) => `${id}: ${e}`).join("; "), true);
    else if (!r || r.error) PungToast((r && r.error) || "The updates could not be started.", true);
    load(false);
  }
  async function remove(x) {
    if (!(await PungConfirm(`Remove ${x.name}? Its files (ROMs, banks) are kept, and come back if you install it again.`, "Remove", true))) return;
    const r = await api(`/api/catalog/${encodeURIComponent(x.id)}/remove`, { method: "POST" });
    if (!r.ok) { say(r.error, true); return; }
    load(false);
  }
  async function apply() {
    const btn = $("mod-apply");
    if (btn) btn.disabled = true;
    const asked = api("/api/catalog/apply", { method: "POST" });
    if (window.PungWait) PungWait.poll(); // (the hold is the machine's from the first second, "Saving your Set" first)
    let r = await asked;
    if (!r.ok && r.unsaved && (await PungConfirm(r.error, "Restart anyway", true))) {
      r = await api("/api/catalog/apply", { method: "POST", body: JSON.stringify({ force: true }) });
    }
    if (!r.ok) { if (!r.unsaved) PungToast(r.error || "Live could not be restarted.", true); if (btn) btn.disabled = false; return; }
    m.down = true; m.applying = true;
    render();
    schedule(1500);
  }

  // ---- helpers ---------------------------------------------------------------------
  function ago(d) {
    const s = (Date.now() - d.getTime()) / 1000;
    if (isNaN(s)) return "";
    if (s < 90) return "just now";
    if (s < 3600) return `${Math.round(s / 60)} min ago`;
    if (s < 86400 * 2) return `${Math.round(s / 3600)} h ago`;
    return `${Math.round(s / 86400)} days ago`;
  }
  function bytes(n) { return n >= 1048576 ? `${(n / 1048576).toFixed(1)} MB` : `${Math.max(1, Math.round(n / 1024))} KB`; }
  function shortLicence(s) { return s.replace(/^LicenseRef-/, "").replace(/-only$|-or-later$/, ""); }

  // ---- the view switch ---------------------------------------------------------------
  function show(view) {
    const mods = view === "modules";
    // the view as a class on the page, never each section's own hidden: that
    // un-hid what the devices view keeps hidden (the module picker, a sound
    // browser with no device) on every switch back
    document.body.dataset.view = view;
    try { localStorage.setItem("pung.view", view); } catch (e) { /* remembered for this visit only */ }
    ["devices", "rack", "library", "stacks", "modules", "setup"].forEach((v) => { const el = $(v + "-view"); if (el) el.hidden = v !== view; });
    if (view !== "devices" && window.PungDrawer) PungDrawer.close();
    const P = MOVE ? "Pung Sync" : "Pung";
    document.title = { devices: P, rack: "Rack · " + P, library: "Presets · " + P, stacks: "Stacks · " + P, modules: "Instruments · " + P, setup: "Setup · " + P }[view] || P;
    document.querySelectorAll(".views button").forEach((b) => b.setAttribute("aria-current", b.dataset.view === view ? "page" : "false"));
    const want = view === "devices" ? "" : "#" + view;
    if (!(want && location.hash.startsWith(want)) && !(!want && !location.hash)) history.replaceState(null, "", want || location.pathname);
    if (mods) load(false);
    window.dispatchEvent(new CustomEvent("pung:view", { detail: { view } }));
  }

  function route() {
    const h = location.hash.match(/^#modules(?:\/(.+))?$/);
    if (h && h[1]) { m.wantOpen = decodeURIComponent(h[1]); if (m.data && m.data.modules.some((x) => x.id === m.wantOpen)) { const id = m.wantOpen; m.wantOpen = null; openSheet(id); } }
    let v = h ? "modules"
      : location.hash.startsWith("#rack") ? "rack"
      : location.hash.startsWith("#presets") || location.hash.startsWith("#library") ? "library"
      : location.hash.startsWith("#stacks") ? "stacks"
      : location.hash.startsWith("#network") || location.hash.startsWith("#setup") ? "setup"
      : "devices";
    // a Move has no Rack (Schwung plays its instruments); its Live is Schwung's Set (movelive.js)
    if (MOVE && v === "rack") v = "devices";
    show(v);
    return h;
  }

  // ---- pung.live: the visitor's deployments, by name (site/pushlink.js keeps the list in their browser) ----
  const PP = window.PungPush || null;

  // pung.live: one view; #<id> opens a module's sheet
  function bootPublic() {
    const want = () => { const id = decodeURIComponent(location.hash.slice(1)); if (!id) return;
      if (m.data && m.data.modules.some((x) => x.id === id)) openSheet(id); else m.wantOpen = id; };
    $("mod-search").oninput = (e) => { m.q = e.target.value; render(); };
    document.querySelectorAll("#mod-types button").forEach((b) => (b.onclick = () => {
      m.filter = b.dataset.type;
      document.querySelectorAll("#mod-types button").forEach((o) => o.setAttribute("aria-pressed", String(o === b)));
      render();
    }));
    // ?kind=audio_fx opens the catalog on one kind (the front page's kinds lead here, 2026-12-18)
    const kind = new URLSearchParams(location.search).get("kind");
    if (kind && TYPE[kind]) {
      m.filter = kind;
      document.querySelectorAll("#mod-types button").forEach((o) => o.setAttribute("aria-pressed", String(o.dataset.type === kind)));
      // and the page's own cards (built in, until the catalog is read) narrow at once: no other kind shows meanwhile
      const g = $("mod-grid");
      if (g) {
        g.querySelectorAll(".mod-kind").forEach((h) => h.remove());
        g.querySelectorAll(".mod").forEach((el) => { if ((el.classList.contains("afx") ? "audio_fx" : el.classList.contains("midi") ? "midi_fx" : "sound_generator") !== kind) el.remove(); });
      }
    }
    document.querySelectorAll("#mod-shows button").forEach((b) => (b.onclick = () => {
      m.show = m.show === b.dataset.show ? "all" : b.dataset.show;
      document.querySelectorAll("#mod-shows button").forEach((o) => o.setAttribute("aria-pressed", String(o.dataset.show === m.show)));
      render();
    }));
    // Local and Global (scopes.js): Local is what is installed and plays
    window.addEventListener("pung:scope", (e) => {
      if (!e.detail || e.detail.of !== "mod") return;
      m.show = e.detail.scope === "local" ? "installed" : "all";
      document.querySelectorAll("#mod-shows button").forEach((o) => o.setAttribute("aria-pressed", String(o.dataset.show === m.show)));
      render();
    });
    document.querySelectorAll("#mod-source button").forEach((b) => (b.onclick = () => {
      m.source = m.source === b.dataset.source ? "all" : b.dataset.source; // (pressed again: every source)
      document.querySelectorAll("#mod-source button").forEach((o) => o.setAttribute("aria-pressed", String(o.dataset.source === m.source)));
      render();
    }));
    document.querySelectorAll("#mod-runs button").forEach((b) => (b.onclick = () => {
      m.runs = m.runs === b.dataset.runs ? "all" : b.dataset.runs; // (pressed again: everywhere)
      document.querySelectorAll("#mod-runs button").forEach((o) => o.setAttribute("aria-pressed", String(o.dataset.runs === m.runs)));
      render();
    }));
    $("mod-sheet-close").onclick = () => $("mod-sheet").close();
    $("mod-sheet").addEventListener("close", () => { m.open = null; if (location.hash) history.replaceState(null, "", location.pathname); });
    $("mod-sheet").addEventListener("click", (e) => { if (e.target === $("mod-sheet")) $("mod-sheet").close(); });
    window.addEventListener("hashchange", want);   // (no Update all here: that is the deployment's own page's)
    want();
    loadShots();
    load(false).then(() => {
      m.tried = true; render();
      readyNow();
      // a visitor sent here by a deployment's own page: that one joins the place switcher's list; nothing else is asked
      if (PP && CONNECT) PP.resume("arrival");
    });
  }

  function boot() {
    if (PUBLIC) { bootPublic(); return; }
    // a view is a place in the history: Back leaves it, a link opens it
    document.querySelectorAll(".views button").forEach((b) => (b.onclick = () => {
      const v = b.dataset.view, want = v === "devices" ? location.pathname : "#" + v;
      if (document.body.dataset.view !== v) history.pushState(null, "", want);
      show(v);
    }));
    window.addEventListener("popstate", route);
    window.addEventListener("hashchange", route);
    $("mod-search").oninput = (e) => { m.q = e.target.value; render(); };
    document.querySelectorAll("#mod-types button").forEach((b) => (b.onclick = () => {
      m.filter = b.dataset.type;
      document.querySelectorAll("#mod-types button").forEach((o) => o.setAttribute("aria-pressed", String(o === b)));
      render();
    }));
    document.querySelectorAll("#mod-shows button").forEach((b) => (b.onclick = () => {
      m.show = m.show === b.dataset.show ? "all" : b.dataset.show;
      document.querySelectorAll("#mod-shows button").forEach((o) => o.setAttribute("aria-pressed", String(o.dataset.show === m.show)));
      render();
    }));
    // Local and Global (scopes.js): Local is what is installed and plays
    window.addEventListener("pung:scope", (e) => {
      if (!e.detail || e.detail.of !== "mod") return;
      m.show = e.detail.scope === "local" ? "installed" : "all";
      document.querySelectorAll("#mod-shows button").forEach((o) => o.setAttribute("aria-pressed", String(o.dataset.show === m.show)));
      render();
    });
    document.querySelectorAll("#mod-source button").forEach((b) => (b.onclick = () => {
      m.source = m.source === b.dataset.source ? "all" : b.dataset.source; // (pressed again: every source)
      document.querySelectorAll("#mod-source button").forEach((o) => o.setAttribute("aria-pressed", String(o.dataset.source === m.source)));
      render();
    }));
    // (a press says it checks, and a second press is not another ten-second fetch: wait.js)
    $("mod-refresh").onclick = (e) => window.PungWait ? PungWait.run(e.currentTarget, "Checking", load(true)) : load(true);
    $("mod-update-all").onclick = updateAll;
    $("mod-sheet-close").onclick = () => $("mod-sheet").close();
    $("mod-sheet").addEventListener("close", () => (m.open = null));
    $("mod-sheet").addEventListener("click", (e) => { if (e.target === $("mod-sheet")) $("mod-sheet").close(); });
    // a switch from pung.live or another deployment (places.js, "?places="): the section the visitor was last
    // on here, not the first one (the owner, 2026-11-27)
    if (new URLSearchParams(location.search).has("places") && !location.hash) {
      let last = "";
      try { last = localStorage.getItem("pung.view") || ""; } catch (e) { last = ""; }
      if (last === "network") last = "setup"; // (the network moved into Setup)
      if (["rack", "library", "stacks", "modules", "setup"].includes(last)) history.replaceState(null, "", location.pathname + location.search + "#" + last);
    }
    // #modules, or #modules/<id>: a module's sheet, to link to
    const h = route();
    // the updates badge, even while the Devices view is shown
    if (!h) api("/api/catalog").then((d) => {
      const n = (d.modules || []).filter((x) => x.supported && x.status === "update").length;
      const b = $("view-modules-badge");
      if (b) { b.textContent = n || ""; b.hidden = !n; }
    }).catch(() => {});
  }
  boot();
})();
