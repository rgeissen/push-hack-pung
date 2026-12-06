/* Pung on Push: Presets, the library over every module (docs/PRESETS.md).
 *
 * Every module's own presets and favourites, starred, renamed and deleted
 * without a device, loaded onto any Pung device in Live running that
 * module; the whole library exported as the folder a Move keeps, and
 * imported back sorted by module.
 *
 * Tags (soundtags.go): each preset shows its tags, the player's own solid,
 * Pung's suggestions dashed with a tick and a cross, its maker's apart. A
 * filter by group works as Ableton's on the Push: one tag a group, the groups
 * narrowing each other, the picks standing until Clear; the search reads
 * names and tags, and offers a tag as soon as the letters fit one. */
(function () {
  "use strict";
  const $ = (id) => document.getElementById(id);
  const api = (path, opts) => fetch(path, opts).then((r) => r.json());
  const post = (path, body) => api(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body || {}) });
  const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
  // the three types of instrument (modules.js has the words)
  const KIND = { sound_generator: ["Sound", ""], audio_fx: ["Audio FX", "afx"], midi_fx: ["MIDI FX", "midi"] };

  let mods = [], devices = [], q = "", show = "mine", ask = "", renaming = "";
  // the tag filter: one tag a group (group -> tag), and whether suggestions count
  let picks = {}, onlyPeople = false, vocab = [];
  const GROUPS = ["Sounds", "Character", "Type"];
  const groupOf = (t) => t.split("|")[0];
  const tagLabel = (t) => t.split("|").slice(1).join(" › ");
  const leaf = (t) => t.split("|").pop();
  const SUGG = { name: true, instrument: true };
  const MOVE_LIB = document.documentElement.dataset.kind === "move"; // (a Move: Schwung's My Presets are these)
  let rowsByKey = {}; // what each row's buttons act on

  async function load() {
    try {
      const [l, d, v] = await Promise.all([api("/api/library"), api("/api/pung-devices").catch(() => ({ devices: [] })),
        vocab.length ? Promise.resolve(null) : api("/api/library/tags").catch(() => null)]);
      mods = l.modules || [];
      devices = d.devices || [];
      if (v && v.groups) vocab = v.groups;
    } catch (e) { $("lib-status").textContent = "Pung is not answering"; return; }
    render();
  }

  // a row's key, as it reads back from an attribute (a control character
  // does not: it comes back as U+FFFD, and no button found its row)
  const key = (m, name) => `${m}||${name}`;

  // a preset's tags that count now (the player's and makers' only, when asked)
  const counted = (u) => (u.tagged || []).filter((t) => !(onlyPeople && SUGG[t.kind]));
  const hasTag = (u, tag) => counted(u).some((t) => t.tag === tag || t.tag.startsWith(tag + "|"));
  const fitsPicks = (u, except) => GROUPS.every((g) => g === except || !picks[g] || hasTag(u, picks[g])) &&
    (!onlyPeople || counted(u).length > 0 || !Object.keys(picks).length);
  const fitsQ = (m, u, needle) => !needle || u.name.toLowerCase().includes(needle) || m.name.toLowerCase().includes(needle) ||
    (u.tagged || []).some((t) => leaf(t.tag).toLowerCase().startsWith(needle));

  // the filter's rows: a group's tags with how many presets each would leave
  function renderFilter(needle) {
    const box = $("lib-filter");
    if (!box) return;
    const all = [];
    mods.forEach((m) => m.user.forEach((u) => all.push([m, u])));
    if (!all.length) { box.innerHTML = ""; return; }
    let html = "";
    // tags that fit the letters typed, offered first
    if (needle) {
      const offer = [];
      vocab.forEach((g) => g.tags.forEach((t) => {
        if (picks[g.group] === t || !leaf(t).toLowerCase().startsWith(needle)) return;
        const n = all.filter(([m, u]) => hasTag(u, t)).length;
        if (n) offer.push(`<button type="button" class="tagpick offer" data-pick="${esc(t)}">${esc(g.group)} › ${esc(tagLabel(t))}<span class="n">${n}</span></button>`);
      }));
      if (offer.length) html += `<div class="lib-frow"><span class="lb">Tags that fit</span>${offer.slice(0, 8).join("")}</div>`;
    }
    GROUPS.forEach((g) => {
      const tags = (vocab.find((x) => x.group === g) || { tags: [] }).tags;
      const chips = tags.map((t) => {
        const on = picks[g] === t;
        const n = all.filter(([m, u]) => fitsPicks(u, g) && fitsQ(m, u, needle) && hasTag(u, t)).length;
        if (!n && !on) return "";
        return `<button type="button" class="tagpick${on ? " on" : ""}" data-pick="${esc(t)}" aria-pressed="${on}">${esc(t.split("|").length > 2 ? "› " + leaf(t) : tagLabel(t))}<span class="n">${n}</span></button>`;
      }).join("");
      if (chips) html += `<div class="lib-frow" role="group" aria-label="${esc(g)}"><span class="lb">${esc(g)}</span>${chips}</div>`;
    });
    const nPicks = Object.keys(picks).length;
    html += `<div class="lib-frow foot"><label class="lib-only"><input type="checkbox" id="lib-only"${onlyPeople ? " checked" : ""}> Only tags you or a maker gave</label>` +
      (nPicks ? `<button type="button" class="tool small" data-act="clear-picks">Clear</button>` : "") + `</div>`;
    box.innerHTML = html;
  }

  // one preset's tags: the player's solid, a maker's apart, suggestions dashed with a tick and a cross
  function tagChips(mid, u, k) {
    const chips = (u.tagged || []).map((t) => {
      const sugg = !!SUGG[t.kind], who = sugg ? "Suggested" : t.kind === "maker" ? "Its maker's" : "Yours";
      const title = `${who}: ${groupOf(t.tag)} › ${tagLabel(t.tag)}${t.why && sugg ? ` (${t.why})` : ""}`;
      return `<span class="stag ${sugg ? "sugg" : t.kind === "maker" ? "maker" : "mine"}" title="${esc(title)}">${esc(tagLabel(t.tag))}` +
        (sugg || t.kind === "maker" ? `<button type="button" class="tg yes" data-act="tag-yes" data-k="${esc(k)}" data-tag="${esc(t.tag)}" aria-label="Confirm ${esc(leaf(t.tag))} on ${esc(u.name)}">✓</button>` : "") +
        `<button type="button" class="tg no" data-act="tag-no" data-k="${esc(k)}" data-tag="${esc(t.tag)}" aria-label="Remove ${esc(leaf(t.tag))} from ${esc(u.name)}">×</button></span>`;
    }).join("");
    const have = new Set((u.tagged || []).map((t) => t.tag));
    const opts = vocab.map((g) => `<optgroup label="${esc(g.group)}">` + g.tags.filter((t) => !have.has(t)).map((t) => `<option value="${esc(t)}">${esc(tagLabel(t))}</option>`).join("") + `</optgroup>`).join("");
    const add = vocab.length ? `<select class="tag-add" data-k="${esc(k)}" aria-label="Add a tag to ${esc(u.name)}"><option value="">+ tag</option>${opts}</select>` : "";
    return `<span class="lib-tags">${chips}${add}</span>`;
  }

  function render() {
    rowsByKey = {};
    const list = $("lib-list");
    const needle = q.trim().toLowerCase();
    const total = mods.reduce((n, m) => n + m.user.length, 0);
    const nmods = mods.filter((m) => m.user.length).length;
    $("lib-status").textContent = `${total} preset${total === 1 ? "" : "s"} of yours, in ${nmods} instrument${nmods === 1 ? "" : "s"}`;
    $("lib-export").hidden = !total;
    let html = "";
    let shown = 0;
    mods.forEach((m) => {
      // a module's rows: its own presets, then its favourite factory presets
      let rows = m.user.filter((u) => fitsPicks(u) && fitsQ(m, u, needle))
        .map((u) => ({ kind: "user", name: u.name, fav: u.fav, ref: { source: "user", name: u.name }, u: u }));
      const filtering = Object.keys(picks).length > 0;
      m.favourites.filter((f) => f.source === "factory").forEach((f) => rows.push({
        kind: "factory", name: f.name || `#${f.index + 1}`, fav: true, ref: f, src: `Factory${f.bank ? " · " + f.bank : ""} · ${f.index + 1}`,
      }));
      if (filtering) rows = rows.filter((r) => r.kind === "user");
      else if (needle) rows = rows.filter((r) => r.kind === "user" || r.name.toLowerCase().includes(needle) || m.name.toLowerCase().includes(needle));
      if (!rows.length && (needle || filtering || show === "mine")) return;
      shown++;
      const [kind, cls] = KIND[m.type] || ["Instrument", ""];
      const devs = devices.filter((d) => m.devices.includes(d.n));
      const sub = [`${m.user.length} of yours`, m.favourites.length ? `${m.favourites.length} favourites` : "",
        m.named ? `${m.named} names known` : "", m.installed ? "" : "not installed"].filter(Boolean).join(" · ");
      html += `<section class="lib-mod ${cls}" data-module="${esc(m.id)}"><header><h3>${esc(m.name)}</h3><span class="sub">${esc(kind)} · ${esc(sub)}</span>` +
        `<span class="acts">${m.user.length ? `<a class="tool" href="/api/sounds/${encodeURIComponent(m.id)}/export" download>Export</a>` : ""}` +
        `<label class="tool file">Import…<input type="file" data-import="${esc(m.id)}" accept=".zip,.json,application/zip,application/json" multiple></label></span></header>`;
      if (!rows.length) { html += `<p class="sub">No presets of yours yet: ${MOVE_LIB ? "one saved in Schwung on this Move, or on another of your Pungs, appears here." : "Save As in the device's Preset section, or on the Push, keeps one."}</p></section>`; return; }
      html += `<ul class="lib-sounds">`;
      rows.forEach((r) => {
        const k = key(m.id, r.ref.source === "user" ? r.name : `f:${r.ref.bank}:${r.ref.index}`);
        const loadBtns = devs.map((d) => `<button type="button" class="tool small" data-act="load" data-dev="${d.n}" data-k="${esc(k)}" title="Load on ${esc(d.track || d.name)}">Load on ${esc(d.track || d.name)}</button>`).join("");
        let line;
        if (renaming === k) {
          line = `<input class="rename" data-k="${esc(k)}" value="${esc(r.name)}" aria-label="New name for ${esc(r.name)}"><button type="button" class="tool small" data-act="rename-ok" data-k="${esc(k)}">Rename</button><button type="button" class="tool small" data-act="rename-no">Cancel</button>`;
        } else if (ask === k) {
          line = `<span class="nm">${esc(r.name)}</span><span class="ask">Delete for good?</span><button type="button" class="ico" data-act="delete-no" id="lib-no">No</button><button type="button" class="ico yes" data-act="delete-yes" data-k="${esc(k)}">Yes</button>`;
        } else {
          line = `<span class="nm">${esc(r.name)}${r.src ? `<span class="src">${esc(r.src)}</span>` : ""}</span>${r.u ? tagChips(m.id, r.u, k) : ""}${loadBtns}` +
            (r.kind === "user" ? `<button type="button" class="ico" data-act="rename" data-k="${esc(k)}" title="Rename" aria-label="Rename ${esc(r.name)}">Ren</button>` +
                                 `<button type="button" class="ico" data-act="delete" data-k="${esc(k)}" title="Delete" aria-label="Delete ${esc(r.name)}">Del</button>` : "") +
            `<button type="button" class="ico star" data-act="fav" data-k="${esc(k)}" aria-pressed="${r.fav}" aria-label="Favourite ${esc(r.name)}">${r.fav ? "★" : "☆"}</button>`;
        }
        html += `<li>${line}</li>`;
        rowsByKey[k] = { module: m.id, row: r };
      });
      html += `</ul></section>`;
    });
    // the suggestions waiting on what is shown, and a way to take them all
    let waiting = 0;
    Object.values(rowsByKey).forEach((it) => { if (it.row.u) waiting += (it.row.u.tagged || []).filter((t) => SUGG[t.kind]).length; });
    const wbox = $("lib-waiting");
    if (wbox) {
      wbox.hidden = !waiting;
      wbox.innerHTML = waiting ? `<span><span class="stag sugg">${waiting}</span> tag${waiting === 1 ? " is" : "s are"} suggested on the presets shown. Confirm what is right, remove what is not.</span><button type="button" class="btn" data-act="confirm-all">Confirm all shown</button>` : "";
    }
    renderFilter(needle);
    if (!shown) html = `<div class="lib-empty">${needle || Object.keys(picks).length ? "Nothing matches." : (MOVE_LIB ? "No presets of yours yet. One saved in Schwung on this Move, or on another of your Pungs, appears here." : "No presets of yours yet. Save As on a device keeps one; Import brings them from a Move or another Push.")}</div>`;
    list.innerHTML = html;
    const inp = list.querySelector("input.rename");
    if (inp) { inp.focus(); inp.select(); }
    const no = $("lib-no");
    if (no) no.focus();
  }
  async function act(path, body, msg) {
    const r = await post(path, body);
    if (!r.ok) { $("lib-status").textContent = r.error || "That did not work."; return; }
    if (r.modules) mods = r.modules;
    render();
    if (msg) $("lib-status").textContent = msg;
  }

  async function onClick(e) {
    const b = e.target.closest("button[data-act]");
    if (!b) return;
    const k = b.dataset.k, it = rowsByKey[k];
    const m = it && it.module, r = it && it.row;
    switch (b.dataset.act) {
      case "fav": return act(`/api/library/${encodeURIComponent(m)}/fav`, r.ref);
      case "rename": renaming = k; ask = ""; return render();
      case "rename-no": renaming = ""; return render();
      case "rename-ok": {
        const v = (document.querySelector("input.rename") || {}).value || "";
        renaming = "";
        if (v.trim() && v.trim() !== r.name) return act(`/api/library/${encodeURIComponent(m)}/rename`, { name: r.name, to: v.trim() }, "Renamed");
        return render();
      }
      case "delete": ask = k; renaming = ""; return render();
      case "delete-no": ask = ""; return render();
      case "delete-yes": ask = ""; return act(`/api/library/${encodeURIComponent(m)}/delete`, { name: r.name }, `Deleted ${r.name}`);
      case "tag-yes": return tagEdit(m, r, { confirm: [b.dataset.tag] });
      case "tag-no": return tagEdit(m, r, { remove: [b.dataset.tag] });
      case "load": {
        const res = await post(`/api/devices/${b.dataset.dev}/sounds/keep`, r.ref);
        $("lib-status").textContent = res.ok ? `Loaded ${r.name}` : res.error || "Could not load it";
        return;
      }
    }
  }

  // the player's word on one preset's tags: into its file (soundtags.go)
  async function tagEdit(module, r, edit) {
    const res = await post(`/api/library/${encodeURIComponent(module)}/tags`, Object.assign({ source: "user", name: r.name }, edit));
    if (!res.ok) { $("lib-status").textContent = res.error || "That did not work."; return; }
    const m = mods.find((x) => x.id === module), u = m && m.user.find((x) => x.name === r.name);
    if (u) { u.tagged = res.tagged; u.tags = res.tagged.map((t) => t.tag); }
    render();
  }
  async function confirmAll() {
    const jobs = [];
    Object.values(rowsByKey).forEach((it) => {
      const s = it.row.u && (it.row.u.tagged || []).filter((t) => SUGG[t.kind]).map((t) => t.tag);
      if (s && s.length) jobs.push([it.module, it.row, s]);
    });
    let n = 0;
    for (const [mod, r, s] of jobs) {
      const res = await post(`/api/library/${encodeURIComponent(mod)}/tags`, { source: "user", name: r.name, confirm: s });
      if (res.ok) {
        n += s.length;
        const m = mods.find((x) => x.id === mod), u = m && m.user.find((x) => x.name === r.name);
        if (u) { u.tagged = res.tagged; u.tags = res.tagged.map((t) => t.tag); }
      }
    }
    render();
    $("lib-status").textContent = `${n} tag${n === 1 ? "" : "s"} confirmed`;
  }

  async function importTo(module, files) {
    let added = 0, skipped = [];
    for (const f of files) {
      const url = module ? `/api/sounds/${encodeURIComponent(module)}/import` : "/api/library/import";
      const res = await fetch(url, { method: "POST", body: f }).then((x) => x.json()).catch(() => ({ ok: false }));
      if (!res.ok) { skipped.push(`${f.name}: ${res.error || "not read"}`); continue; }
      added += module ? res.added.length : res.count;
      skipped = skipped.concat(res.skipped || []);
    }
    await load();
    $("lib-status").textContent = `${added} preset${added === 1 ? "" : "s"} added` + (skipped.length ? ` · left out: ${skipped.slice(0, 5).join("; ")}${skipped.length > 5 ? "…" : ""}` : "");
  }

  function wire() {
    $("lib-list").addEventListener("click", onClick);
    $("lib-list").addEventListener("keydown", (e) => {
      if (e.target.matches("input.rename")) {
        if (e.key === "Enter") { e.preventDefault(); const ok = e.target.parentElement.querySelector('[data-act="rename-ok"]'); if (ok) ok.click(); }
        if (e.key === "Escape") { e.preventDefault(); renaming = ""; render(); }
      }
    });
    $("lib-list").addEventListener("change", (e) => {
      const t = e.target;
      if (t.matches("select.tag-add") && t.value) {
        const it = rowsByKey[t.dataset.k];
        if (it) tagEdit(it.module, it.row, { add: [t.value] });
        return;
      }
      if (t.dataset.import && t.files.length) { importTo(t.dataset.import, [...t.files]); t.value = ""; }
    });
    $("lib-import").addEventListener("change", (e) => { if (e.target.files.length) importTo("", [...e.target.files]); e.target.value = ""; });
    $("lib-search").addEventListener("input", (e) => { q = e.target.value; render(); });
    const fbox = $("lib-filter");
    if (fbox) {
      fbox.addEventListener("click", (e) => {
        const b = e.target.closest("button");
        if (!b) return;
        if (b.dataset.act === "clear-picks") { picks = {}; return render(); }
        const t = b.dataset.pick;
        if (!t) return;
        const g = groupOf(t);
        if (picks[g] === t) delete picks[g]; else picks[g] = t; // (one tag a group: a second replaces the first)
        if (b.classList.contains("offer")) { q = ""; $("lib-search").value = ""; }
        render();
      });
      fbox.addEventListener("change", (e) => { if (e.target.id === "lib-only") { onlyPeople = e.target.checked; render(); } });
    }
    const wbox = $("lib-waiting");
    if (wbox) wbox.addEventListener("click", (e) => { if (e.target.closest("[data-act=confirm-all]")) confirmAll(); });
    document.querySelectorAll("#lib-shows button").forEach((b) => (b.onclick = () => {
      show = b.dataset.show;
      document.querySelectorAll("#lib-shows button").forEach((o) => o.setAttribute("aria-pressed", String(o === b)));
      render();
    }));
    window.addEventListener("pung:view", (e) => { if (e.detail.view === "library") load(); });
  }
  wire();
})();
