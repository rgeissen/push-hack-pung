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
 * names and tags, and offers a tag as soon as the letters fit one.
 *
 * Collections (collections.go): Favourites first, then the player's own, each
 * a name and a colour; a preset in several. Shown by collection, marked on
 * every preset with a panel of its collections, and a group of the filter. */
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
  // collections: the list, the one shown, the preset whose panel is open, the one being renamed
  let colls = [], mode = "inst", collAt = "favourites", collPanel = "", collRen = "", collAsk = "";
  const COLOUR = { white: "#eceef0", red: "#ff5a4e", orange: "#ff8a1f", yellow: "#f5d33c", green: "#33d1a4", cyan: "#3cc8e6", violet: "#a391ff", pink: "#ff7ae2", grey: "#8b929b" };
  const collsOf = (module, name) => colls.filter((c) => c.items.some((it) => it.kind === "preset" && it.module === module && it.name === name));
  // CHOOSING SEVERAL AT ONCE (the mockup the owner approved, 2026-12-15: "tick what belongs together, name it
  // once"). A tick on each preset that belongs together, and a bar at the foot of the list makes a collection of
  // them or adds them to one: until then a collection was built one preset at a time, each through its own
  // panel. What is chosen stays chosen while the list is searched and narrowed (chosen: key -> what it is).
  const chosen = new Map();
  let chosenNaming = false;
  function paintChosen() {
    let bar = $("lib-chosen");
    if (!bar) {
      bar = document.createElement("div");
      bar.id = "lib-chosen"; bar.className = "lib-chosen";
      bar.setAttribute("role", "region"); bar.setAttribute("aria-label", "Chosen presets");
      $("lib-list").insertAdjacentElement("afterend", bar);
      const make = async () => {
        const inp = $("lib-chosen-name"), name = inp && inp.value.trim();
        if (!name) { if (inp) inp.focus(); return; }
        const items = [...chosen.values()], n = items.length;
        chosenNaming = false;
        if (await collAct("/api/collections", { name, items }, `${name}, with ${n} preset${n === 1 ? "" : "s"} in it`)) { chosen.clear(); render(); }
      };
      bar.addEventListener("click", (e) => {
        const b = e.target.closest("button[data-chosen]");
        if (!b) return;
        switch (b.dataset.chosen) {
          case "new": chosenNaming = true; paintChosen(); { const i = $("lib-chosen-name"); if (i) i.focus(); } break;
          case "back": chosenNaming = false; paintChosen(); break;
          case "make": make(); break;
          case "clear": chosen.clear(); chosenNaming = false; render(); break;
        }
      });
      bar.addEventListener("keydown", (e) => {
        if (e.target.id !== "lib-chosen-name") return;
        if (e.key === "Enter") { e.preventDefault(); make(); }
        if (e.key === "Escape") { e.preventDefault(); chosenNaming = false; paintChosen(); }
      });
      bar.addEventListener("change", async (e) => {
        if (e.target.id !== "lib-chosen-to" || !e.target.value) return;
        const c = colls.find((x) => x.id === e.target.value), items = [...chosen.values()], n = items.length;
        if (!c) return;
        if (await collAct(`/api/collections/${encodeURIComponent(c.id)}/items`, { add: items }, `${n} preset${n === 1 ? "" : "s"} added to ${c.name}`)) { chosen.clear(); render(); }
      });
    }
    const n = chosen.size;
    bar.hidden = !n || mode === "coll";
    if (bar.hidden) return;
    const own = colls.filter((c) => !c.by && !c.deleted); // (the player's own: one taken from a maker is that maker's)
    bar.innerHTML = `<b>${n} chosen</b>` + (chosenNaming
      ? `<input type="text" id="lib-chosen-name" maxlength="60" placeholder="Name the collection" aria-label="Name of the new collection" autocomplete="off">` +
        `<button type="button" class="btn primary" data-chosen="make">Make it</button><button type="button" class="btn" data-chosen="back">Cancel</button>`
      : `<button type="button" class="btn primary" data-chosen="new">New collection</button>` +
        (own.length ? `<select id="lib-chosen-to" aria-label="Add them to a collection"><option value="">Add to…</option>${own.map((c) => `<option value="${esc(c.id)}">${esc(c.name)}</option>`).join("")}</select>` : "") +
        `<button type="button" class="btn" data-chosen="clear">Clear</button>`);
  }
  const mark = (c) => c.id === "favourites" ? `<span class="cmark star" title="Favourites" aria-label="In Favourites"></span>` : `<span class="cmark" style="background:${COLOUR[c.colour] || COLOUR.grey}" title="${esc(c.name)}" aria-label="In ${esc(c.name)}"></span>`;
  const GROUPS = ["Sounds", "Drums", "Character", "Type"];
  const groupOf = (t) => t.split("|")[0];
  const tagLabel = (t) => t.split("|").slice(1).join(" › ");
  const leaf = (t) => t.split("|").pop();
  const SUGG = { sound: true, name: true, instrument: true };
  const MOVE_LIB = document.documentElement.dataset.kind === "move"; // (a Move: Schwung's My Presets are these)
  let rowsByKey = {}; // what each row's buttons act on

  // ---- on a Move: what is in Schwung's slots (schwungslots.go) ---------------------------------------------
  // A Move has no device to hear a preset through and makes no recordings: a preset is heard by putting it into
  // the slot that holds its instrument, as Schwung's own preset browser does. So the list opens on the instruments
  // in your slots (the owner, 2026-12-08: "show only those instruments that are actively loaded into schwung - or
  // have a switch"), and Play is off, with the reason, for one in no slot.
  let slots = [], slotsAt = 0;
  const slotNow = {}; // slot -> the row last put there from this page
  const slotOf = (id) => { for (const x of slots) for (const c of x.comps || []) if (c.module === id) return { slot: x.slot, comp: c.comp }; return null; };
  // every slot that holds the instrument (two Vivaces in two slots: the player chooses which)
  const slotsOf = (id) => { const out = []; for (const x of slots) for (const c of x.comps || []) if (c.module === id) out.push({ slot: x.slot, comp: c.comp }); return out; };
  async function readSlots(force) {
    if (!MOVE_LIB || (!force && Date.now() - slotsAt < 4000)) return;
    slotsAt = Date.now();
    const v = await api("/api/schwung/slots").catch(() => null);
    const was = JSON.stringify(slots);
    slots = (v && v.slots) || [];
    if (JSON.stringify(slots) !== was && !$("library-view").hidden) render();
  }
  if (MOVE_LIB) {
    show = "slots";
    setInterval(() => { if (!$("library-view").hidden && document.visibilityState === "visible") readSlots(); }, 5000);
  }
  async function slotPlay(k, b, to) {
    const it = rowsByKey[k];
    const at = to || (it && slotOf(it.module));
    if (!at || it.row.kind !== "user") return;
    if (b) b.disabled = true;
    const v = await post("/api/schwung/load", { slot: at.slot, comp: at.comp, module: it.module, name: it.row.name }).catch(() => ({ ok: false }));
    if (b) b.disabled = false;
    $("lib-status").textContent = v.ok ? `“${it.row.name}” is in Slot ${at.slot}: play it on the Move` : (v.error || "Schwung did not take it");
    if (v.ok) { slotNow[at.slot] = k; render(); }
  }


  // ---- hearing one's own presets (player.js; site/docs/LIBRARY-UX.md) ---------------------------------------
  // A preset of the player's is heard from its row: through a device of its instrument where the Set has one
  // (the device tries it; Load it keeps it there, Put back gives the device its own again), else by the
  // recording this Pung made of it (clipstore.go). Its waveform is its face. The page asks for the clips of
  // the presets it shows; what is not made yet arrives a little later.
  const PL = window.PungPlayer || null;
  let clipBy = {};           // row key -> { id, state, wave, seconds, why }
  let clipT = 0, clipTries = 0, shots = null;
  async function askClips() {
    if (!PL) return;
    clearTimeout(clipT);
    const items = [], keys = [];
    Object.keys(rowsByKey).forEach((k) => { const it = rowsByKey[k]; if (it.row.kind === "user" && items.length < 200) { items.push({ module: it.module, name: it.row.name }); keys.push(k); } });
    if (!items.length) return;
    let v;
    try { v = await post("/api/clips/want", { items }); } catch (e) { return; }
    if (!v || !v.clips) return;
    let making = 0;
    v.clips.forEach((c, i) => { clipBy[keys[i]] = c; if (c.state === "making") making++; });
    paintWaves();
    if (MOVE_LIB) {
      // a recording that came after the list was drawn makes its row's press one that plays it
      document.querySelectorAll("#lib-list [data-mute-k]").forEach((b) => {
        const k = b.dataset.muteK;
        if (!moveRec(k)) { const it = rowsByKey[k]; if (it) b.title = noRecWhy(k, { id: it.module }, slotOf(it.module)); return; }
        b.disabled = false; b.removeAttribute("data-mute-k"); b.dataset.act = "play"; b.dataset.k = k; b.title = "Its recording";
      });
    }
    if (making && clipTries++ < 40 && !$("library-view").hidden) clipT = setTimeout(askClips, 5000);
  }
  const tagsOf = (r) => (r.u && (r.u.tags || [])) || [];
  // loadControl: putting a preset on the instrument that plays it - a device in Live, or on a Move a slot that holds
  // its instrument (the play button is for hearing it, in the player at the foot). One place: its button. Several
  // (two Vivaces on two tracks, in two slots): one menu of them, so the row never grows past its column.
  function loadControl(k, r, devs, inSlots) {
    const to = devs.map((d) => ({ v: `dev:${d.n}`, say: `Load on ${d.track || d.name}`, name: d.track || d.name }))
      .concat(inSlots.map((a) => ({ v: `slot:${a.slot}:${a.comp}`, say: `Load into Slot ${a.slot}`, name: `Slot ${a.slot}` })));
    if (!to.length) return "";
    if (to.length === 1) {
      const [kind, n, comp] = to[0].v.split(":");
      return kind === "dev"
        ? `<button type="button" class="tool small" data-act="load" data-dev="${n}" data-k="${esc(k)}" title="${esc(to[0].say)}">${esc(to[0].say)}</button>`
        : `<button type="button" class="tool small" data-act="slotplay" data-slot="${n}" data-comp="${esc(comp)}" data-k="${esc(k)}" title="${esc(to[0].say)}, to play it on the Move">${esc(to[0].say)}</button>`;
    }
    return `<select class="tool small lib-load" data-k="${esc(k)}" aria-label="Load ${esc(r.name)} into">
      <option value="">${MOVE_LIB ? "Load into…" : "Load on…"}</option>${to.map((t) => `<option value="${esc(t.v)}">${esc(t.name)}</option>`).join("")}</select>`;
  }
  const moveRec = (k) => { const c = clipBy[k]; return !!(PL && c && c.state === "kept" && (c.url || c.id)); };
  const noRecWhy = (k, m, at) => { const c = clipBy[k] || {};
    return (c.why || "No recording of it here yet") + (at ? `. Load it into Slot ${at.slot} to play it on the Move` : ""); };
  // madeBy: who made a preset, in a column of its own (the owner, 2026-12-08: "should we mark original unchanged
  // presets taken from the global network"): its maker and the network's mark for one taken as it came, "you" for
  // the player's own and for one they changed, the factory for an instrument's own
  function madeBy(r) {
    if (r.kind === "factory") return `<span class="lib-made fac">factory</span>`;
    const md = r.u && r.u.made;
    if (!md) return `<span class="lib-made you">you</span>`;
    return `<span class="lib-made net" title="Taken from the network as it came: ${esc(md.by ? md.by + "'s" : "its maker's")} sound. Change it and it is yours"><i class="net-mark" aria-label="from the network"></i>${esc(md.by || "the network")}</span>`;
  }
  // shareOf: whether other players are offered a preset, in a column of its own (the owner, 2026-12-13: only what
  // was created with the network is shared, and Pung decides it by itself): "shared", "not shared" while the player
  // shares no presets, "stays with you" with the reason for what was brought in, and its maker's for a copy
  // One of the player's own, which could be offered, has a CHOICE there instead of a word (the owner, 2026-12-15:
  // one choice for each thing you made, who may have it): their own Pungs alone, or everybody, as it starts
  // (keepfor.go). What stays home for another reason, or is its maker's, has no choice to make and says why.
  const SHARE = { shared: ["shared", "on"], can: ["not shared", "can"], home: ["stays with you", "home"], maker: ["its maker's", "mk"] };
  function shareOf(r, k) {
    const sh = r.kind === "user" && r.u && r.u.share;
    if (sh === "shared" || sh === "mine") {
      const mine = sh === "mine";
      return `<span class="lib-share lib-for" role="group" aria-label="Who may have ${esc(r.name)}">` +
        `<button type="button" data-act="for" data-for="mine" data-k="${esc(k)}" aria-pressed="${mine}" title="Only your own Pungs have it">My Pungs</button>` +
        `<button type="button" data-act="for" data-for="" data-k="${esc(k)}" aria-pressed="${!mine}" title="Other players can take it">Everyone</button></span>`;
    }
    const s = sh && SHARE[sh];
    if (!s) return `<span class="lib-share"></span>`;
    return `<span class="lib-share ${s[1]}" title="${esc(r.u.share_why || "")}" tabindex="0">${s[0]}</span>`;
  }
  function paintWaves() {
    if (!PL) return;
    document.querySelectorAll("#lib-list canvas.lib-wf").forEach((cv) => {
      const k = cv.dataset.k, it = rowsByKey[k], c = clipBy[k] || {};
      if (!it) return;
      const hue = PL.css(PL.hueVar(tagsOf(it.row))) || "#888", on = PL.key() === "lib/" + k;
      cv.classList.toggle("none", !c.wave);
      PL.wave(cv, c.wave || "", on ? PL.frac() : 1, on ? PL.css("--amber") : hue, on ? hue + "66" : c.wave ? hue : PL.css("--line2"));
    });
  }
  function itemOfRow(k) {
    const it = rowsByKey[k];
    if (!it) return null;
    const m = mods.find((x) => x.id === it.module) || { name: it.module, devices: [] }, r = it.row, c = clipBy[k] || {};
    const d = devices.find((x) => m.devices.includes(x.n));
    const out = { key: "lib/" + k, name: r.name, tags: tagsOf(r), wave: c.wave || "", seconds: c.seconds || 6,
      sub: [m.name, r.kind === "factory" ? "a factory sound" : "yours", PL.leaf(tagsOf(r))].filter(Boolean).join(" · ") };
    if (c.state === "kept" && c.id) out.clip = c.url || `/api/clips/${c.id}.wav`; // (url: its maker's, from the index)
    if (c.from === "maker" && r.u && r.u.made && r.u.made.by) out.sub = [m.name, `${r.u.made.by}'s recording`, PL.leaf(tagsOf(r))].filter(Boolean).join(" · ");
    if (d) {
      out.device = { n: d.n, name: d.name || m.name, track: d.track || "", ref: r.ref };
      out.keepLabel = "Load it"; out.keptLabel = `✓ Loaded on ${d.track || d.name || m.name}`;
      out.keep = async (item, tried) => {
        const res = await loading(r.name, post(`/api/devices/${(tried || d).n}/sounds/keep`, tried ? {} : r.ref));
        return !!res.ok;
      };
    } else if (!out.clip) out.why = c.state === "making" ? "Its recording is being made: a moment, and press again" : `Put ${m.name} in your Set to hear it: this Pung has no recording of it`;
    return out;
  }
  function hearRow(k) {
    if (!PL) return;
    if (PL.key() === "lib/" + k) { PL.toggle(); return; }
    const it = rowsByKey[k];
    const q2 = Object.keys(rowsByKey).filter((x) => rowsByKey[x].module === it.module).map(itemOfRow).filter(Boolean);
    PL.play(q2.find((x) => x.key === "lib/" + k) || itemOfRow(k), q2);
  }
  function markPlaying() {
    if (!PL) return;
    document.querySelectorAll("#lib-list li[data-k]").forEach((li) => {
      const on = PL.key() === "lib/" + li.dataset.k;
      li.classList.toggle("on", on);
      const b = li.querySelector(".lib-pp");
      if (b) b.innerHTML = on && PL.active() ? PL.PAUSE : PL.PLAY;
    });
    paintWaves();
  }
  if (PL) {
    PL.on(markPlaying);
    PL.frame(() => {
      const cv = document.querySelector("#lib-list li.on canvas.lib-wf");
      if (!cv) return;
      const k = cv.dataset.k, it = rowsByKey[k], c = clipBy[k] || {};
      if (it) PL.wave(cv, c.wave || "", PL.frac(), PL.css("--amber"), (PL.css(PL.hueVar(tagsOf(it.row))) || "#888") + "66");
    });
  }

  async function load() {
    if (!shots) fetch("/screens/index.json").then((r) => (r.ok ? r.json() : {})).then((j) => { shots = j || {}; if (!$("library-view").hidden) render(); }).catch(() => { shots = {}; });
    try {
      const [l, d, v, cl] = await Promise.all([api("/api/library"), api("/api/pung-devices").catch(() => ({ devices: [] })),
        vocab.length ? Promise.resolve(null) : api("/api/library/tags").catch(() => null),
        api("/api/collections").catch(() => null)]);
      if (cl && cl.collections) colls = cl.collections;
      mods = l.modules || [];
      devices = d.devices || [];
      if (v && v.groups) vocab = v.groups;
    } catch (e) { $("lib-status").textContent = "Pung is not answering"; return; }
    await readSlots(true);
    render();
  }

  // a row's key, as it reads back from an attribute (a control character
  // does not: it comes back as U+FFFD, and no button found its row)
  const key = (m, name) => `${m}||${name}`;

  // a preset's tags that count now (the player's and makers' only, when asked)
  const counted = (u) => (u.tagged || []).filter((t) => !(onlyPeople && SUGG[t.kind]));
  const hasTag = (u, tag) => counted(u).some((t) => t.tag === tag || t.tag.startsWith(tag + "|"));
  const inColl = (m, u, id) => colls.some((c) => c.id === id && c.items.some((it) => it.kind === "preset" && it.module === m && it.name === u.name));
  // the picks that filter by tag or collection (an instrument picked is a choice of where to look, not a filter of tags)
  const tagPicks = () => Object.keys(picks).filter((k) => k !== "Instrument").length;
  const fitsPicks = (u, except, m) => GROUPS.every((g) => g === except || !picks[g] || hasTag(u, picks[g])) &&
    (except === "Collection" || !picks.Collection || m === undefined || inColl(m, u, picks.Collection)) &&
    (except === "Instrument" || !picks.Instrument || m === undefined || m === picks.Instrument) &&
    (!onlyPeople || counted(u).length > 0 || !tagPicks());
  const fitsQ = (m, u, needle) => !needle || u.name.toLowerCase().includes(needle) || m.name.toLowerCase().includes(needle) ||
    (u.tagged || []).some((t) => leaf(t.tag).toLowerCase().startsWith(needle));

  // the filter's rows: a group's tags with how many presets each would leave
  function renderFilter(needle) {
    const box = $("lib-filter");
    if (!box) return;
    const all = [];
    mods.filter((m) => picks.Instrument ? m.id === picks.Instrument : (show !== "slots" || slotOf(m.id)))
      .forEach((m) => m.user.forEach((u) => all.push([m, u]))); // (what is listed: the instrument picked, else on a Move what is in your slots)
    // the instruments, a row of their own (the owner, 2026-12-09: "I also cannot filter by instrument as on the global
    // page"): every instrument with presets of yours, whatever the view shows, with how many each would list
    const withPresets = mods.filter((m) => m.user.length);
    if (!all.length && !withPresets.length) { box.innerHTML = ""; return; }
    let html = "";
    if (withPresets.length > 1 || picks.Instrument) {
      const chips = withPresets.map((m) => {
        const on = picks.Instrument === m.id;
        const n = m.user.filter((u) => fitsPicks(u, "Instrument", m.id) && fitsQ(m, u, needle)).length;
        if (!n && !on) return "";
        const here = MOVE_LIB && show === "slots" && !slotOf(m.id) ? ` title="Not in a slot now"` : "";
        return `<button type="button" class="tagpick${on ? " on" : ""}" data-instr="${esc(m.id)}" aria-pressed="${on}"${here}>${esc(m.name)}<span class="n">${n}</span></button>`;
      }).join("");
      if (chips) html += `<div class="lib-frow" role="group" aria-label="Instrument"><span class="lb">Instrument</span>${chips}</div>`;
    }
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
    // the collections, a group of their own: one at a time, as a tag group
    if (colls.length) {
      const chips = colls.map((c) => {
        const on = picks.Collection === c.id;
        const n = all.filter(([m, u]) => fitsPicks(u, "Collection", m.id) && fitsQ(m, u, needle) && inColl(m.id, u, c.id)).length;
        if (!n && !on) return "";
        return `<button type="button" class="tagpick${on ? " on" : ""}" data-coll="${esc(c.id)}" aria-pressed="${on}">${mark(c)}${esc(c.name)}<span class="n">${n}</span></button>`;
      }).join("");
      if (chips) html += `<div class="lib-frow" role="group" aria-label="Collection"><span class="lb">Collection</span>${chips}</div>`;
    }
    GROUPS.forEach((g) => {
      const tags = (vocab.find((x) => x.group === g) || { tags: [] }).tags;
      const chips = tags.map((t) => {
        const on = picks[g] === t;
        const n = all.filter(([m, u]) => fitsPicks(u, g, m.id) && fitsQ(m, u, needle) && hasTag(u, t)).length;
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
    const byColl = mode === "coll";
    ["lib-list", "lib-filter", "lib-waiting"].forEach((id) => { const el = $(id); if (el) el.style.display = byColl ? "none" : ""; });
    const cbox = $("lib-colls");
    if (cbox) cbox.hidden = !byColl;
    if (byColl) { renderColls(); paintChosen(); return; }
    rowsByKey = {};
    const list = $("lib-list");
    const needle = q.trim().toLowerCase();
    const total = mods.reduce((n, m) => n + m.user.length, 0);
    const nmods = mods.filter((m) => m.user.length).length;
    $("lib-export").hidden = !total;
    let html = "";
    let shown = 0, shownPresets = 0;
    mods.forEach((m) => {
      // a module's rows: its own presets, then its favourite factory presets
      let rows = m.user.filter((u) => fitsPicks(u, "", m.id) && fitsQ(m, u, needle))
        .map((u) => ({ kind: "user", name: u.name, fav: u.fav, ref: { source: "user", name: u.name }, u: u }));
      const filtering = tagPicks() > 0;
      m.favourites.filter((f) => f.source === "factory").forEach((f) => rows.push({
        kind: "factory", name: f.name || `#${f.index + 1}`, fav: true, ref: f, src: `Factory${f.bank ? " · " + f.bank : ""} · ${f.index + 1}`,
      }));
      if (filtering) rows = rows.filter((r) => r.kind === "user");
      else if (needle) rows = rows.filter((r) => r.kind === "user" || r.name.toLowerCase().includes(needle) || m.name.toLowerCase().includes(needle));
      if (picks.Instrument && m.id !== picks.Instrument) return;
      if (!rows.length && (needle || filtering || show === "mine")) return;
      if (show === "slots" && !slotOf(m.id) && picks.Instrument !== m.id) return;
      shown++;
      shownPresets += rows.filter((r) => r.kind === "user").length;
      const [kind, cls] = KIND[m.type] || ["Instrument", ""];
      const devs = devices.filter((d) => m.devices.includes(d.n));
      const sub = [`${m.user.length} of yours`, m.favourites.length ? `${m.favourites.length} favourites` : "",
        m.named ? `${m.named} names known` : "", m.installed ? "" : "not installed"].filter(Boolean).join(" · ");
      const shot = shots && shots[m.id] && (shots[m.id].panel || shots[m.id].default);
      const loads = devs.length > 0 || (MOVE_LIB && slotsOf(m.id).length > 0); // (a wider last column: loadControl)
      html += `<section class="lib-mod ${cls}${loads ? " has-load" : ""}" data-module="${esc(m.id)}"><header>${shot ? `<img class="lib-shot" src="/screens/${encodeURIComponent(m.id)}/${encodeURIComponent(shot)}" alt="">` : ""}<h3>${esc(m.name)}</h3><span class="sub">${esc(kind)} · ${esc(sub)}</span>` +
        `<span class="acts">${m.user.length ? `<a class="tool" href="/api/sounds/${encodeURIComponent(m.id)}/export" download>Export</a>` : ""}` +
        `<label class="tool file">Import…<input type="file" data-import="${esc(m.id)}" accept=".zip,.json,application/zip,application/json" multiple></label></span></header>`;
      if (!rows.length) { html += `<p class="sub">No presets of yours yet: ${MOVE_LIB ? "one saved in Schwung on this Move, or on another of your Pungs, appears here." : "Save As in the device's Preset section, or on the Push, keeps one."}</p></section>`; return; }
      html += `<div class="lib-cols" aria-hidden="true"><span></span><span></span><span>Name</span><span>Tags</span><span>Made by</span><span>Who may have it</span><span></span><span></span></div><ul class="lib-sounds">`;
      rows.forEach((r) => {
        const k = key(m.id, r.ref.source === "user" ? r.name : `f:${r.ref.bank}:${r.ref.index}`);
        const loadBtns = loadControl(k, r, devs, MOVE_LIB && r.kind === "user" ? slotsOf(m.id) : []);
        let line, cols = false;
        if (renaming === k) {
          line = `<input class="rename" data-k="${esc(k)}" value="${esc(r.name)}" aria-label="New name for ${esc(r.name)}"><button type="button" class="tool small" data-act="rename-ok" data-k="${esc(k)}">Rename</button><button type="button" class="tool small" data-act="rename-no">Cancel</button>`;
        } else if (ask === k) {
          line = `<span class="nm">${esc(r.name)}</span><span class="ask">Delete for good?</span><button type="button" class="ico" data-act="delete-no" id="lib-no">No</button><button type="button" class="ico yes" data-act="delete-yes" data-k="${esc(k)}">Yes</button>`;
        } else {
          const cs = r.kind === "user" ? collsOf(m.id, r.name) : [];
          const at = MOVE_LIB ? slotOf(m.id) : null;
          // a Move: the press plays its recording in the player at the foot, as on every Pung (its maker's, for a
          // preset taken as it came: clipstore.go, makersClip; one of the player's other Pungs made, for their own:
          // peerclips.go); where there is none yet, the press waits for one. Load into Slot n is beside it.
          const wf = PL ? `<canvas class="lib-wf" data-k="${esc(k)}" aria-hidden="true"></canvas>` : `<span class="lib-wf"></span>`;
          const hear = MOVE_LIB ? (r.kind === "user"
            ? (moveRec(k) ? `<button type="button" class="nb-pp lib-pp" data-act="play" data-k="${esc(k)}" aria-label="Hear ${esc(r.name)}" title="Its recording">${PL.key() === "lib/" + k && PL.active() ? PL.PAUSE : PL.PLAY}</button>${wf}`
                  : `<button type="button" class="nb-pp lib-pp" data-mute-k="${esc(k)}" disabled aria-label="No recording of ${esc(r.name)} here yet" title="${esc(noRecWhy(k, m, at))}">${PL ? PL.PLAY : "▶"}</button>${wf}`)
            : '<span></span><span></span>')
            : PL && (r.kind === "user" || devs.length)
            ? `<button type="button" class="nb-pp lib-pp" data-act="play" data-k="${esc(k)}" aria-label="Hear ${esc(r.name)}">${PL.key() === "lib/" + k && PL.active() ? PL.PAUSE : PL.PLAY}</button>` +
              (r.kind === "user" ? `<canvas class="lib-wf" data-k="${esc(k)}" aria-hidden="true"></canvas>` : `<span class="lib-wf"></span>`) : "";
          // a row in columns: play, waveform, name, its tags, what can be done, the star
          const tick = r.kind === "user" ? `<input type="checkbox" class="lib-pick" data-pick="${esc(k)}"${chosen.has(k) ? " checked" : ""} aria-label="Choose ${esc(r.name)}" title="Choose it, to make a collection of several">` : "";
          line = `${hear || '<span></span><span></span>'}<span class="nm">${tick}${esc(r.name)}${cs.length ? `<span class="cmarks">${cs.map(mark).join("")}</span>` : ""}${r.src ? `<span class="src">${esc(r.src)}</span>` : ""}</span>` +
            `${r.u ? tagChips(m.id, r.u, k) : '<span class="lib-tags"></span>'}${madeBy(r)}${shareOf(r, k)}<span class="lib-acts">${loadBtns}` +
            (r.kind === "user" ? `<button type="button" class="ico" data-act="colls" data-k="${esc(k)}" aria-expanded="${collPanel === k}" aria-label="Collections of ${esc(r.name)}" title="Its collections">Collect</button>` : "") +
            (r.kind === "user" ? `<button type="button" class="ico" data-act="rename" data-k="${esc(k)}" title="Rename" aria-label="Rename ${esc(r.name)}">Rename</button>` +
                                 `<button type="button" class="ico" data-act="delete" data-k="${esc(k)}" title="Delete" aria-label="Delete ${esc(r.name)}">Delete</button>` : "") +
            `</span><button type="button" class="ico star" data-act="fav" data-k="${esc(k)}" aria-pressed="${r.fav}" aria-label="Favourite ${esc(r.name)}">${r.fav ? "★" : "☆"}</button>`;
          cols = true;
        }
        if (collPanel === k && r.kind === "user") line += collPanelHTML(m.id, r.name, k);
        const inSlot = MOVE_LIB && slotOf(m.id) && slotNow[slotOf(m.id).slot] === k; // (on a Move: the one now in its slot, marked as a playing row is)
        html += `<li data-k="${esc(k)}" class="${cols ? "cols" : ""}${(PL && PL.key() === "lib/" + k) || inSlot ? " on" : ""}">${line}</li>`;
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
    // what the count says is what is listed: all of yours, and how many of them are shown and why fewer (the owner,
    // 2026-12-09: "Why does it say in 4 instruments and then i only see vivace presets")
    const allSaid = `${total} preset${total === 1 ? "" : "s"} of yours, in ${nmods} instrument${nmods === 1 ? "" : "s"}`;
    const pickedName = picks.Instrument ? ((mods.find((m) => m.id === picks.Instrument) || {}).name || picks.Instrument) : "";
    const why = pickedName ? ` (${pickedName})` : MOVE_LIB && show === "slots" ? " (what is in your slots; With presets lists every instrument)" : "";
    $("lib-status").textContent = shownPresets < total ? `${allSaid} · ${shownPresets} shown${why}` : allSaid;
    if (!shown && MOVE_LIB && show === "slots" && !needle && !Object.keys(picks).length) html = `<div class="lib-empty">${slots.some((x) => (x.comps || []).length)
      ? "No presets of yours for what is in your slots yet. Take one from the network (Global), or see every instrument."
      : "Nothing is in Schwung's slots yet. Put an instrument in a slot on the Move and its presets appear here."}</div>`;
    else if (!shown) html = `<div class="lib-empty">${needle || Object.keys(picks).length ? "Nothing matches." : (MOVE_LIB ? "No presets of yours yet. One saved in Schwung on this Move, or on another of your Pungs, appears here." : "No presets of yours yet. Save As on a device keeps one; Import brings them from a Move or another Push.")}</div>`;
    list.innerHTML = html;
    const inp = list.querySelector("input.rename");
    if (inp) { inp.focus(); inp.select(); }
    const no = $("lib-no");
    if (no) no.focus();
    paintChosen();
    paintWaves();
    clipTries = 0;
    askClips();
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
      case "play": return hearRow(k);
      case "slotplay": return slotPlay(k, b, b.dataset.slot ? { slot: +b.dataset.slot, comp: b.dataset.comp } : null);
      case "fav": return act(`/api/library/${encodeURIComponent(m)}/fav`, r.ref);
      case "rename": renaming = k; ask = ""; return render();
      case "rename-no": renaming = ""; return render();
      case "rename-ok": {
        const v = (document.querySelector("input.rename") || {}).value || "";
        renaming = "";
        if (v.trim() && v.trim() !== r.name) return act(`/api/library/${encodeURIComponent(m)}/rename`, { name: r.name, to: v.trim() }, "Renamed");
        return render();
      }
      case "for": {
        const mine = b.dataset.for === "mine";
        if ((r.u && r.u.share === "mine") === mine) return; // (as it is)
        return act(`/api/library/${encodeURIComponent(m)}/for`, { name: r.name, for: mine ? "mine" : "" },
          mine ? `${r.name} is for your own Pungs alone now` : `${r.name} is for everybody again`);
      }
      case "delete": ask = k; renaming = ""; return render();
      case "delete-no": ask = ""; return render();
      case "delete-yes": ask = ""; return act(`/api/library/${encodeURIComponent(m)}/delete`, { name: r.name }, `Deleted ${r.name}`);
      case "colls": collPanel = collPanel === k ? "" : k; return render();
      case "coll-new-for": {
        const inp = document.getElementById("coll-new-name");
        const name = inp && inp.value.trim();
        if (!name) { if (inp) inp.focus(); return; }
        return collAct("/api/collections", { name, items: [{ kind: "preset", module: m, name: r.name }] }, `${name}, with ${r.name} in it`);
      }
      case "tag-yes": return tagEdit(m, r, { confirm: [b.dataset.tag] });
      case "tag-no": return tagEdit(m, r, { remove: [b.dataset.tag] });
      case "load": {
        await loading(r.name, post(`/api/devices/${b.dataset.dev}/sounds/keep`, r.ref));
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

  // ---- collections -----------------------------------------------------------

  // the panel of one preset's collections: a box each, and a new one with it
  function collPanelHTML(module, name, k) {
    const boxes = colls.map((c) => {
      const on = c.items.some((it) => it.kind === "preset" && it.module === module && it.name === name);
      return `<label class="coll-box"><input type="checkbox" data-coll-toggle="${esc(c.id)}" data-k="${esc(k)}"${on ? " checked" : ""}>${mark(c)}${esc(c.name)}</label>`;
    }).join("");
    return `<div class="coll-panel" role="group" aria-label="Collections of ${esc(name)}">${boxes}` +
      `<span class="coll-new"><input id="coll-new-name" type="text" placeholder="A new collection" aria-label="A new collection with ${esc(name)} in it" maxlength="40">` +
      `<button type="button" class="tool small" data-act="coll-new-for" data-k="${esc(k)}">Make it</button></span></div>`;
  }

  async function collAct(path, body, msg) {
    const r = await post(path, body);
    if (!r.ok) { $("lib-status").textContent = r.error || "That did not work."; return false; }
    colls = r.collections || colls;
    render();
    if (msg) $("lib-status").textContent = msg;
    return true;
  }

  // the Collections view: the list down the side, the one chosen beside it
  function renderColls() {
    const box = $("lib-colls");
    if (!colls.find((c) => c.id === collAt)) collAt = "favourites";
    const c = colls.find((x) => x.id === collAt) || colls[0];
    if (!c) { box.innerHTML = `<div class="lib-empty">Pung is not answering.</div>`; return; }
    const side = colls.map((x) => `<button type="button" class="coll-pick" data-pick-coll="${esc(x.id)}" aria-current="${x.id === c.id}">${mark(x)}<span class="nm">${esc(x.name)}</span><span class="n">${x.count}</span></button>`).join("") +
      `<span class="coll-new"><input id="coll-make" type="text" placeholder="A new collection" aria-label="A new collection" maxlength="40"><button type="button" class="tool small" data-coll-act="make">Make</button></span>`;
    const own = c.id !== "favourites";
    const label = (mid) => { const m = mods.find((x) => x.id === mid); return m ? m.name : mid; };
    const items = c.items.map((it) => {
      const what = it.kind === "preset" ? "Preset" : it.kind === "factory" ? `Factory ${it.bank ? it.bank + " · " : ""}#${it.index + 1}` : "Sample";
      const nm = it.kind === "sample" ? it.path.split("/").pop() : (it.name || `#${it.index + 1}`);
      return `<li><span class="cmod">${esc(label(it.module))}</span><span class="nm">${esc(nm)}</span><span class="src">${esc(what)}${it.kind === "sample" ? " · your Pungs only" : ""}</span>` +
        `<button type="button" class="ico" data-coll-act="out" data-item="${esc(JSON.stringify(it))}" aria-label="Take ${esc(nm)} out of ${esc(c.name)}">×</button></li>`;
    }).join("");
    let head = `<div class="coll-head">${mark(c)}`;
    if (collRen === c.id) head += `<input id="coll-ren" type="text" value="${esc(c.name)}" aria-label="New name for ${esc(c.name)}" maxlength="40"><button type="button" class="tool small" data-coll-act="ren-ok">Rename</button><button type="button" class="tool small" data-coll-act="ren-no">Cancel</button>`;
    else head += `<h2>${esc(c.name)}</h2><span class="sub">${c.count} in it</span>` + (own ? `<span class="acts"><button type="button" class="tool small" data-coll-act="ren">Rename</button>` +
      (collAsk === c.id ? `<span class="ask">Delete the collection? What is in it stays.</span><button type="button" class="tool small" data-coll-act="del-no">No</button><button type="button" class="tool small" data-coll-act="del-yes">Yes</button>` : `<button type="button" class="tool small" data-coll-act="del">Delete</button>`) + `</span>` : "");
    head += `</div>`;
    const colours = own ? `<div class="coll-colours" role="radiogroup" aria-label="Colour">` + Object.keys(COLOUR).filter((k) => k !== "white").map((k) =>
      `<button type="button" role="radio" aria-checked="${c.colour === k}" aria-label="${k}" data-coll-colour="${k}" style="background:${COLOUR[k]}"></button>`).join("") + `</div>` : `<p class="sub">Favourites is the first collection: the star on the Push and on every page.</p>`;
    const share = own ? `<label class="coll-share"><input type="checkbox" data-coll-act="share"${c.shared ? " checked" : ""}><span><b>Share it on the network</b><span class="sub">Its presets go, as one collection players can take. Its samples stay with you and your own Pungs.</span></span></label>` : "";
    box.innerHTML = `<nav class="coll-side" aria-label="Collections">${side}</nav><section class="coll-main" aria-label="${esc(c.name)}">${head}${colours}${share}` +
      (items ? `<ul class="lib-sounds coll-items">${items}</ul>` : `<p class="lib-empty">Nothing in it yet. Coll on any preset or sample puts it in; on the Push, COLLECT.</p>`) + `</section>`;
    const ren = document.getElementById("coll-ren");
    if (ren) { ren.focus(); ren.select(); }
  }

  async function onCollClick(e) {
    const t = e.target.closest("[data-pick-coll],[data-coll-act],[data-coll-colour]");
    if (!t) return;
    const c = colls.find((x) => x.id === collAt);
    if (t.dataset.pickColl) { collAt = t.dataset.pickColl; collRen = collAsk = ""; return render(); }
    if (t.dataset.collColour) return collAct(`/api/collections/${c.id}`, { colour: t.dataset.collColour });
    switch (t.dataset.collAct) {
      case "make": {
        const v = ($("coll-make").value || "").trim();
        if (!v) return $("coll-make").focus();
        const before = new Set(colls.map((x) => x.id));
        if (await collAct("/api/collections", { name: v }, `${v} is a new collection`)) {
          const made = colls.find((x) => !before.has(x.id));
          if (made) { collAt = made.id; render(); }
        }
        return;
      }
      case "ren": collRen = c.id; return render();
      case "ren-no": collRen = ""; return render();
      case "ren-ok": { const v = ($("coll-ren").value || "").trim(); collRen = ""; return v && v !== c.name ? collAct(`/api/collections/${c.id}`, { name: v }, "Renamed") : render(); }
      case "del": collAsk = c.id; return render();
      case "del-no": collAsk = ""; return render();
      case "del-yes": collAsk = ""; collAt = "favourites"; return collAct(`/api/collections/${c.id}`, { deleted: true }, `${c.name} is deleted; what was in it stays`);
      case "out": return collAct(`/api/collections/${c.id}/items`, { remove: [JSON.parse(t.dataset.item)] });
      case "share": return collAct(`/api/collections/${c.id}`, { shared: t.checked }, t.checked ? `${c.name} is shared on the network` : `${c.name} is no longer shared`);
    }
  }

  // loading: a preset going into a device, said while it goes in (an emulator takes seconds) and how it ended
  async function loading(name, asked) {
    if (!window.PungWait) {
      const res = await asked;
      $("lib-status").textContent = res.ok ? `Loaded ${name}` : res.error || "Could not load it";
      return res;
    }
    const res = await PungWait.during($("lib-status"), `Loading ${name}`, asked.then((x) => (x && x.ok ? x : { ok: false, error: (x && x.error) || "It could not be loaded" })), () => `Loaded ${name}`);
    return res;
  }

  async function importTo(module, files) {
    if (window.PungWait) {
      // one queue with its progress (wait.js); what was left out a row each, never strung with dots
      let added = 0;
      await PungWait.send($("lib-status"), files, async (f, progress) => {
        const r = await PungWait.upload("POST", module ? `/api/sounds/${encodeURIComponent(module)}/import` : "/api/library/import", f, progress);
        if (!r.ok) return { ok: false, error: r.error || "not read" };
        const n = module ? (r.added || []).length : r.count || 0;
        added += n;
        const left = (r.skipped || []).length;
        return { ok: true, note: `${n} preset${n === 1 ? "" : "s"}${left ? `, ${left} left out: ${(r.skipped || []).slice(0, 3).join("; ")}${left > 3 ? "…" : ""}` : ""}` };
      }, { added: () => `${added} preset${added === 1 ? "" : "s"} added` });
      await load();
      return;
    }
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
    $("lib-list").addEventListener("change", async (e) => {
      const t = e.target;
      if (t.matches("input.lib-pick")) { // (a tick: chosen, to be made a collection of with the others)
        const it = rowsByKey[t.dataset.pick];
        if (t.checked && it) chosen.set(t.dataset.pick, { kind: "preset", module: it.module, name: it.row.name });
        else chosen.delete(t.dataset.pick);
        paintChosen();
        return;
      }
      if (t.matches("select.lib-load") && t.value) {
        // the menu of where to load it: a device in Live, or a slot on a Move (loadControl)
        const [kind, n, comp] = t.value.split(":"), k = t.dataset.k, it = rowsByKey[k];
        t.value = "";
        if (!it) return;
        if (kind === "slot") { await slotPlay(k, null, { slot: +n, comp }); return; }
        await loading(it.row.name, post(`/api/devices/${n}/sounds/keep`, it.row.ref));
        return;
      }
      if (t.matches("select.tag-add") && t.value) {
        const it = rowsByKey[t.dataset.k];
        if (it) tagEdit(it.module, it.row, { add: [t.value] });
        return;
      }
      if (t.dataset.import && t.files.length) { importTo(t.dataset.import, [...t.files]); t.value = ""; }
    });
    $("lib-import").addEventListener("change", (e) => { if (e.target.files.length) importTo("", [...e.target.files]); e.target.value = ""; });
    $("lib-search").addEventListener("input", (e) => { q = e.target.value; render(); });
    document.querySelectorAll("#lib-mode button").forEach((b) => (b.onclick = () => {
      mode = b.dataset.mode;
      document.querySelectorAll("#lib-mode button").forEach((o) => o.setAttribute("aria-pressed", String(o === b)));
      render();
    }));
    const cbox = $("lib-colls");
    if (cbox) {
      cbox.addEventListener("click", onCollClick);
      cbox.addEventListener("keydown", (e) => {
        if (e.key !== "Enter") return;
        if (e.target.id === "coll-make") { e.preventDefault(); cbox.querySelector('[data-coll-act="make"]').click(); }
        if (e.target.id === "coll-ren") { e.preventDefault(); cbox.querySelector('[data-coll-act="ren-ok"]').click(); }
      });
    }
    $("lib-list").addEventListener("change", (e) => {
      const t = e.target;
      if (!t.dataset.collToggle) return;
      const it = rowsByKey[t.dataset.k];
      if (!it) return;
      collAct(`/api/collections/${t.dataset.collToggle}/items`, { [t.checked ? "add" : "remove"]: [{ kind: "preset", module: it.module, name: it.row.name }] });
    });
    const fbox = $("lib-filter");
    if (fbox) {
      fbox.addEventListener("click", (e) => {
        const b = e.target.closest("button");
        if (!b) return;
        if (b.dataset.act === "clear-picks") { picks = {}; return render(); }
        if (b.dataset.coll) { if (picks.Collection === b.dataset.coll) delete picks.Collection; else picks.Collection = b.dataset.coll; return render(); }
        if (b.dataset.instr) { if (picks.Instrument === b.dataset.instr) delete picks.Instrument; else picks.Instrument = b.dataset.instr; return render(); }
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
    if (MOVE_LIB && $("lib-shows") && !$("lib-shows").querySelector('[data-show="slots"]')) {
      const sb = document.createElement("button");
      sb.type = "button"; sb.dataset.show = "slots"; sb.textContent = "In your slots";
      $("lib-shows").insertBefore(sb, $("lib-shows").firstChild);
      $("lib-shows").querySelectorAll("button").forEach((o) => o.setAttribute("aria-pressed", String(o === sb)));
    }
    document.querySelectorAll("#lib-shows button").forEach((b) => (b.onclick = () => {
      show = b.dataset.show;
      document.querySelectorAll("#lib-shows button").forEach((o) => o.setAttribute("aria-pressed", String(o === b)));
      render();
    }));
    window.addEventListener("pung:view", (e) => { if (e.detail.view === "library") load(); });
  }
  wire();
})();
