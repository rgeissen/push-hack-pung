/* Pung on Push: the Presets section (docs/PRESETS.md, "On the web page").
 *
 * The selected device's presets, as on the Push: Factory, User, Favourites,
 * Recent; a bank, a search; a preset plays where the cursor rests, Load keeps
 * it, Cancel puts back the preset from before. A list of 4133 is drawn as a
 * window of rows (the ones in view), never as 4133 elements. */
(function () {
  "use strict";
  const $ = (id) => document.getElementById(id);
  const api = (path, opts) => fetch(path, opts).then((r) => r.json());
  const post = (path, body) => api(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body || {}) });
  const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
  const ROW = 32, AUDITION_MS = 150;
  const SOURCES = [["factory", "Factory"], ["user", "User"], ["favourites", "Favourites"], ["recent", "Recent"]];

  let dev = -1, devName = "", v = null, source = "factory", filter = "", cursor = 0, sig = "", timer = null, compare = false;
  let rows = [];
  let askDelete = -1; // the row asking "Delete?"
  let formDo = null;  // what the name form does on Save

  const refKey = (r) => (r.source === "user" ? "u:" + r.name : `f:${r.bank || ""}:${r.index}`);
  const same = (a, b) => a && b && a.source === b.source && (a.source === "user" ? a.name === b.name : (a.bank || "") === (b.bank || "") && a.index === b.index);

  // lookAt: the instrument's bank that is looked into (its index), and shelf its list, where that is not the one the device
  // is in (sounds_banks.go: a bank is chosen on the instrument only with a sound of it). null: the device's own. A long
  // list's category is always a shelf: the list's part that is it.
  let lookAt = null, shelf = null, part = null;
  const fac = () => (v ? (shelf || v.factory) : null);

  // ubank: which of the player's own banks the User source shows -
  // "" everything, a bank's name, or UNFILED (sounds_store.go)
  let ubank = "";
  // a token no bank can be called: cleanBankName (sounds_store.go) strips
  // "*" out of a name, so this can never collide with one
  const UNFILED = "*unfiled*";

  // What the player brought in is theirs (sounds_yours.go): a folder of theirs that the instrument lists as a bank stands under
  // User. folder: the one User is open on (its index in the instrument's list), null: their saved presets.
  let folder = null;
  const FOLDER = "*folder*";
  const allBanks = () => ((v && v.factory && v.factory.banks) || []);
  const yours = () => allBanks().filter((b) => b.yours), owns = () => allBanks().filter((b) => !b.yours);
  const listed = () => source === "factory" || (source === "user" && folder !== null); // the rows are of the instrument's list
  // asked: the bank whose list is wanted: the folder open, or the instrument's own bank looked into. The device may stand in a
  // folder of the player's: Factory then opens on the first of the instrument's own.
  function asked() {
    if (source === "user" && folder !== null) return folder;
    if (lookAt !== null || source !== "factory" || !yours().length) return lookAt;
    const f = v.factory, here = allBanks().find((b) => b.name === f.bank);
    return here && here.yours && owns().length ? owns()[0].index : null;
  }

  function buildRows() {
    if (!v) return [];
    const favs = new Set((v.favourites || []).map(refKey));
    let out = [];
    if (listed() && v.factory && !(asked() !== null && !shelf)) {
      const f = fac(), names = f.names || {};
      const from = part ? part.from : 0, to = part ? Math.min(f.count, from + part.shown) : f.count;
      for (let i = from; i < Math.max(0, to); i++) {
        const ref = { source: "factory", bank: f.bank || "", index: i, name: names[i] || "" };
        out.push({ ref, num: i + 1, name: names[i] || "", fav: favs.has(refKey(ref)) });
      }
    } else if (source === "user" && folder === null) {
      let list = v.user || [];
      if (ubank === UNFILED) list = list.filter((u) => !u.bank);
      else if (ubank) list = list.filter((u) => u.bank === ubank);
      out = list.map((u, i) => ({ ref: { source: "user", name: u.name }, num: i + 1, name: u.name,
        fav: !!u.fav, user: true, asleep: !!u.asleep, tag: u.asleep ? "asleep" : ubank ? "" : u.bank || "" }));
    } else if (source === "favourites" || source === "recent") {
      out = ((source === "recent" ? v.recent : v.favourites) || []).map((r) => ({
        ref: r, num: r.source === "factory" ? r.index + 1 : 0, name: r.name || "", fav: favs.has(refKey(r)),
        tag: r.source === "user" ? "User" : (r.bank || "Factory"), user: r.source === "user",
      }));
    }
    const q = filter.trim().toLowerCase();
    if (q) out = out.filter((r) => r.name.toLowerCase().includes(q) || String(r.num) === q);
    return out;
  }

  // ---- reading -----------------------------------------------------------
  async function load(keepCursor) {
    if (dev < 0) return;
    let r;
    const at = dev, look = asked();
    try { r = await api(`/api/devices/${dev}/sounds${look !== null ? "?bank=" + look : ""}`); } catch (e) { return; }
    if (at !== dev || look !== asked()) return; // (another device or bank since: its own answer is on its way)
    if (!r.ok) { hide(); return; }
    const first = !v || v.module !== r.sounds.module;
    v = r.sounds;
    shelf = r.shelf || null;
    part = shelf && r.shown ? { from: r.from, shown: r.shown } : null;
    if (!shelf) { lookAt = null; folder = null; }
    if (first) {
      lookAt = null; shelf = null; part = null; folder = null;
      source = v.factory ? "factory" : "user";
      if (v.current && v.current.source === "user") source = "user";
      filter = ""; $("snd-search").value = "";
      const c = v.current || (v.factory && v.factory.index >= 0 ? { source: "factory", bank: v.factory.bank } : null);
      const own = c && c.source === "factory" && yours().find((b) => b.name === c.bank); // the sound it has is of a folder of theirs
      if (own) { source = "user"; folder = own.index; }
      if (asked() !== null) { await load(false); return; }
    }
    render(first || !keepCursor);
  }

  function hide() { $("sounds").hidden = true; tell(null); }
  // the device's preset, for the unit's header (app.js)
  function tell(view) { window.dispatchEvent(new CustomEvent("pung:sound", { detail: { v: view } })); }

  // ---- drawing -----------------------------------------------------------
  function render(placeCursor) {
    const sec = $("sounds");
    if (!v || (!v.factory && !v.has_state)) { sec.hidden = true; tell(null); return; }
    sec.hidden = false;
    tell(v);
    $("snd-title").textContent = devName || "Sound";
    const cur = v.current;
    $("snd-cur").innerHTML = cur && cur.name ? `${v.edited ? '<span class="edited" title="Changed since">*</span> ' : ""}${esc(cur.name)}` : '<span class="muted">no sound chosen yet</span>';
    // the sources
    const seg = $("snd-sources");
    seg.innerHTML = "";
    SOURCES.forEach(([id, label]) => {
      if (id === "factory" && !v.factory) return;
      const b = document.createElement("button");
      b.type = "button";
      b.textContent = label;
      b.setAttribute("aria-pressed", id === source ? "true" : "false");
      b.onclick = async () => {
        const was = asked();
        source = id; cursor = 0;
        if (asked() !== was) { shelf = null; part = null; render(true); await load(false); } else render(true);
        $("snd-list").focus();
      };
      seg.appendChild(b);
    });
    // the bank. A FACTORY bank is the module's own and is chosen through
    // the module; a USER bank is the player's, made here (sounds_store.go).
    const sel = $("snd-bank");
    const f = fac();
    const holds = (b) => (b.count >= 0 ? ` (${b.count})` : "");
    const banks = source === "factory" && f && owns().length ? owns() : null;
    const mine = source === "user" && ((v.banks || []).length || yours().length) ? v.banks || [] : null;
    sel.hidden = !(banks || mine);
    sel.dataset.mine = mine ? "1" : "";
    if (banks) {
      const at = bankIndex(f, banks);
      sel.innerHTML = banks.map((b, i) => `<option value="${b.index}"${i === at ? " selected" : ""}>${esc(b.name)}${holds(b)}</option>`).join("") +
        (at < 0 ? `<option value="" selected disabled>${esc(f.bank || "Bank")}</option>` : "");
    } else if (mine) {
      const theirs = yours();
      sel.innerHTML = `<option value=""${ubank === "" && folder === null ? " selected" : ""}>${theirs.length ? "Saved" : "All my presets"}${theirs.length ? ` (${v.user.length})` : ""}</option>` +
        mine.map((b) => `<option value="${esc(b.name)}"${folder === null && ubank === b.name ? " selected" : ""}>${esc(b.name)} (${b.count})</option>`).join("") +
        (v.unfiled && mine.length ? `<option value="${UNFILED}"${folder === null && ubank === UNFILED ? " selected" : ""}>In no bank (${v.unfiled})</option>` : "") +
        (theirs.length ? `<optgroup label="Brought in">${theirs.map((b) => `<option value="${FOLDER}${b.index}"${folder === b.index ? " selected" : ""}>${esc(b.name)}${holds(b)}</option>`).join("")}</optgroup>` : "");
    }
    $("snd-newbank").hidden = source !== "user" || !v.has_state;
    // the actions that need a preset of the player's
    const canSave = cur && cur.source === "user" && !v.browsing;
    $("snd-save").disabled = !canSave;
    $("snd-saveas").disabled = !v.has_state;
    $("snd-export").hidden = !(v.user && v.user.length);
    $("snd-export").href = `/api/sounds/${encodeURIComponent(v.module)}/export`;
    $("snd-cancel").disabled = !v.browsing;
    rows = buildRows();
    if (placeCursor) {
      cursor = 0;
      const want = listed() && f ? f.index : -1;
      const i = rows.findIndex((r) => (want >= 0 ? r.ref.index === want : cur && same(r.ref, cur)));
      if (i >= 0) cursor = i;
    }
    cursor = Math.max(0, Math.min(rows.length - 1, cursor));
    drawList(placeCursor);
    $("snd-status").textContent = status();
  }

  function bankIndex(f, banks) {
    let at = banks.findIndex((b) => b.name === f.bank || (f.bank_index >= 0 && b.index === f.bank_index));
    if (at < 0 && f.bank) at = banks.findIndex((b) => b.name.toLowerCase().includes(f.bank.toLowerCase()));
    return at;
  }

  function status() {
    if (!v) return "";
    const f = fac();
    if (listed() && f) {
      if (asked() !== null && !shelf) return "Reading\u2026";
      if (f.count < 0) return "The instrument is still loading its presets.";
      const named = Object.keys(f.names || {}).length;
      const tail = f.all_named || named >= f.count ? "" : ` · reading the names (${named} of ${f.count})`;
      const match = filter.trim() ? `${rows.length} of ` : "", n = part ? part.shown : f.count;
      return `${match}${n} presets${f.mode ? " · " + f.mode + " mode" : ""}${tail}`;
    }
    if (source === "user" && v.asleep) return `${v.asleep} of these came from the network and are asleep while you are out of it \u00b7 rejoin and they play again`;
    if (source === "user") return v.user.length ? `${v.user.length} preset${v.user.length === 1 ? "" : "s"} of yours · kept in the instrument's own format: an Ableton Move opens them too` : "";
    return "";
  }

  function emptyText() {
    if (filter.trim()) return "Nothing matches.";
    if (source === "user") return v.has_state ? "No presets of yours yet: Save As keeps the device's." : "This instrument cannot save its preset.";
    if (source === "favourites") return "No favourites yet: the star on a sound adds it.";
    if (source === "recent") return "Nothing chosen yet.";
    return "This instrument has no presets of its own.";
  }

  function drawList(scrollTo) {
    const box = $("snd-list"), inner = $("snd-inner");
    if (!rows.length) {
      inner.style.height = "auto";
      inner.innerHTML = `<div class="snd-empty">${esc(emptyText())}</div>`;
      box.removeAttribute("aria-activedescendant");
      return;
    }
    inner.style.height = rows.length * ROW + "px";
    if (scrollTo) {
      const top = cursor * ROW, h = box.clientHeight || 320;
      if (top < box.scrollTop || top + ROW > box.scrollTop + h) box.scrollTop = Math.max(0, top - h / 2);
    }
    const first = Math.max(0, Math.floor(box.scrollTop / ROW) - 6);
    const last = Math.min(rows.length, first + Math.ceil((box.clientHeight || 320) / ROW) + 12);
    const playing = v.browsing ? v.applied : null;
    let html = "";
    for (let i = first; i < last; i++) {
      const r = rows[i];
      const on = i === cursor;
      let st = "";
      if (playing && same(r.ref, playing)) st = "playing";
      else if (v.current && same(r.ref, v.current)) st = v.edited ? "edited" : "current";
      html += `<div class="snd-row${on ? " on" : ""}${r.asleep ? " asleep" : ""}" role="option" id="snd-r${i}" aria-selected="${on}" data-i="${i}" style="top:${i * ROW}px">` +
        `<span class="num">${r.num || ""}</span>` +
        `<span class="nm${r.name ? "" : " unknown"}">${r.name ? esc(r.name) : "–"}</span>` +
        (r.tag ? `<span class="tg">${esc(r.tag)}</span>` : "") +
        (st ? `<span class="st">${st}</span>` : "") +
        (r.user && askDelete === i ? `<span class="ask">Delete?</span><button type="button" class="ico" data-act="delete-no" data-i="${i}" id="snd-no">No</button>` +
                  `<button type="button" class="ico yes" data-act="delete-yes" data-i="${i}">Yes</button>` :
         r.user ? `<button type="button" class="ico" data-act="bank" data-i="${i}" title="Put it in a bank" aria-label="Put ${esc(r.name)} in a bank">Bank</button>` +
                  `<button type="button" class="ico" data-act="rename" data-i="${i}" title="Rename" aria-label="Rename ${esc(r.name)}">Ren</button>` +
                  `<button type="button" class="ico" data-act="delete" data-i="${i}" title="Delete" aria-label="Delete ${esc(r.name)}">Del</button>` : "") +
        `<button type="button" class="ico star" data-act="fav" data-i="${i}" aria-pressed="${r.fav}" title="Favourite" aria-label="Favourite ${esc(r.name || "#" + r.num)}">${r.fav ? "★" : "☆"}</button>` +
        `</div>`;
    }
    inner.innerHTML = html;
    box.setAttribute("aria-activedescendant", "snd-r" + cursor);
  }

  // ---- doing ---------------------------------------------------------------
  function move(to, play) {
    if (!rows.length) return;
    cursor = Math.max(0, Math.min(rows.length - 1, to));
    drawList(true);
    if (play) audition();
  }

  function audition() {
    const r = rows[cursor];
    if (!r) return;
    clearTimeout(timer);
    timer = setTimeout(async () => {
      await post(`/api/devices/${dev}/sounds/try`, r.ref);
      setTimeout(() => load(true), 400); // its name, learned as it plays
    }, AUDITION_MS);
  }

  async function act(path, body, msg) {
    const r = await post(`/api/devices/${dev}/sounds/${path}`, body);
    if (!r.ok) { say(r.error || "That did not work."); return r; }
    if (r.sounds) { v = r.sounds; render(false); }
    if (msg) say(msg);
    return r;
  }

  function say(t) { $("snd-status").textContent = t; }

  async function keep() {
    clearTimeout(timer);
    const r = rows[cursor];
    const res = await act("keep", r ? r.ref : null, r && r.name ? `Kept: ${r.name}` : "Kept");
    if (res && res.ok) {
      if (window.PungDrawer) PungDrawer.close();
      if (window.PungToast && r) PungToast(`Loaded ${r.name || "sound " + r.num}`);
    }
  }

  // step: the next or the previous factory sound, from the unit's header
  let stepping = false;
  async function step(d) {
    if (!v || !v.factory || v.factory.count < 2 || stepping) return;
    const f = v.factory;
    const from = f.index >= 0 ? f.index : (d > 0 ? -1 : 0);
    const i = ((from + d) % f.count + f.count) % f.count;
    const ref = { source: "factory", bank: f.bank || "", index: i, name: (f.names || {})[i] || "" };
    stepping = true;
    try {
      await post(`/api/devices/${dev}/sounds/try`, ref);
      const r = await post(`/api/devices/${dev}/sounds/keep`, ref);
      if (r.ok && r.sounds) { // (shown where it stands: a folder of the player's is under User)
        v = r.sounds; lookAt = null;
        const own = yours().find((b) => b.name === ref.bank);
        source = own ? "user" : "factory"; folder = own ? own.index : null;
        await load(false);
      }
      else if (!r.ok && window.PungToast) PungToast(r.error || "That sound could not be loaded.", true);
    } catch (e) { if (window.PungToast) PungToast("Pung did not answer.", true); }
    stepping = false;
    setTimeout(() => load(true), 600); // its name, learned as it loads
  }
  window.PungSounds = { step, save: () => { if (dev >= 0) PungSave(dev); } };
  window.addEventListener("pung:saved", (e) => { if (e.detail.n === dev) load(false); });

  async function cancel() {
    clearTimeout(timer);
    const had = v && v.browsing;
    await act("cancel", {}, "The sound from before is back.");
    render(true);
    if (window.PungDrawer) PungDrawer.close();
    if (had && window.PungToast) PungToast("The sound from before is back.");
  }

  // the name form: Save As and Rename, in place (no browser dialog)
  function askName(label, value, ok, fn) {
    $("snd-form-label").textContent = label;
    $("snd-form-ok").textContent = ok;
    $("snd-name").value = value;
    $("snd-form").hidden = false;
    formDo = fn;
    $("snd-name").focus();
    $("snd-name").select();
  }
  function closeForm() { $("snd-form").hidden = true; formDo = null; }

  function saveAs() {
    // as the Push: the sound it came from, else the device and the date
    const suggest = (v.current && v.current.name) || `${devName || v.module} ${new Date().toISOString().slice(0, 10)}`;
    askName("Save the device's sound as", suggest, "Save", async (name) => {
      const r = await act("save", { as: true, name });
      if (r.ok && r.sounds) {
        source = "user"; folder = null;
        filter = ""; $("snd-search").value = ""; // the sound saved, never hidden by a search
        v = r.sounds;
        render(true);
        say(`Saved as ${v.current ? v.current.name : name}`);
      }
    });
  }

  async function rowAction(kind, i) {
    const r = rows[i];
    if (!r) return;
    if (kind === "fav") return act("fav", r.ref);
    if (kind === "rename") {
      askName(`Rename "${r.name}" to`, r.name, "Rename", (to) => {
        if (to !== r.name) act("rename", { name: r.name, to }, "Renamed");
      });
    }
    if (kind === "bank") return putInBank(r.name);
    if (kind === "delete") { askDelete = i; drawList(false); const no = $("snd-no"); if (no) no.focus(); }
    if (kind === "delete-no") { askDelete = -1; drawList(false); $("snd-list").focus(); }
    if (kind === "delete-yes") { askDelete = -1; act("delete", { name: r.name }, `Deleted ${r.name}`); }
  }

  // putInBank: which of the player's banks this preset of theirs goes in.
  // The banks are the player's; the module is never asked (sounds_store.go).
  function putInBank(preset) {
    const mine = v.banks || [];
    const now = (v.user || []).find((u) => u.name === preset);
    const box = document.createElement("div");
    box.className = "snd-bankpick";
    box.innerHTML = `<p>Put <b>${esc(preset)}</b> in</p>` +
      mine.map((b) => `<button type="button" class="btn" data-b="${esc(b.name)}"${now && now.bank === b.name ? " disabled" : ""}>${esc(b.name)}</button>`).join("") +
      (now && now.bank ? `<button type="button" class="btn" data-b="">Out of ${esc(now.bank)}</button>` : "") +
      `<button type="button" class="btn primary" data-new="1">A new bank\u2026</button>` +
      `<button type="button" class="btn" data-x="1">Cancel</button>`;
    const host = $("snd-list").parentElement;
    const old = host.querySelector(".snd-bankpick");
    if (old) old.remove();
    host.appendChild(box);
    box.onclick = async (e) => {
      const b = e.target.closest("button");
      if (!b) return;
      box.remove();
      if (b.dataset.x) return;
      if (b.dataset.new) {
        askName(`A new bank for "${preset}", called`, "Bank", "Make it", async (name) => {
          const r = await act("banks", { name });
          if (r && r.ok) { await act("banks/put", { preset, bank: name }); await load(true); say(`${preset} is in ${name}.`); }
        });
        return;
      }
      await act("banks/put", { preset, bank: b.dataset.b });
      await load(true);
      say(b.dataset.b ? `${preset} is in ${b.dataset.b}.` : `${preset} is in no bank.`);
    };
  }

  async function importFiles(files) {
    if (!v) return;
    if (window.PungWait) {
      let added = 0;
      const mod = v.module;
      await PungWait.send($("snd-status"), files, async (f, progress) => {
        const r = await PungWait.upload("POST", `/api/sounds/${encodeURIComponent(mod)}/import`, f, progress);
        if (!r.ok) return { ok: false, error: r.error || "not read" };
        added += (r.added || []).length;
        const left = (r.skipped || []).length;
        return { ok: true, note: `${(r.added || []).length} sound${(r.added || []).length === 1 ? "" : "s"}${left ? `, ${left} left out` : ""}` };
      }, { added: () => `${added} sound${added === 1 ? "" : "s"} added` });
      source = "user"; folder = null;
      await load(false);
      return;
    }
    let added = 0, skipped = [];
    for (const f of files) {
      const res = await fetch(`/api/sounds/${encodeURIComponent(v.module)}/import`, { method: "POST", body: f }).then((x) => x.json()).catch(() => ({ ok: false }));
      if (!res.ok) { skipped.push(`${f.name}: ${res.error || "not read"}`); continue; }
      added += res.added.length;
      skipped = skipped.concat(res.skipped || []);
    }
    source = "user"; folder = null;
    await load(false);
    say(`${added} sound${added === 1 ? "" : "s"} added` + (skipped.length ? ` · left out: ${skipped.join("; ")}` : ""));
  }

  // ---- wiring ----------------------------------------------------------------
  function wire() {
    const box = $("snd-list");
    box.addEventListener("scroll", () => drawList(false));
    box.addEventListener("click", (e) => {
      const b = e.target.closest("button[data-act]");
      if (b) { rowAction(b.dataset.act, +b.dataset.i); return; }
      const row = e.target.closest(".snd-row");
      if (row) move(+row.dataset.i, true);
    });
    box.addEventListener("dblclick", (e) => { if (e.target.closest(".snd-row") && !e.target.closest("button")) keep(); });
    box.addEventListener("keydown", (e) => {
      const page = Math.max(1, Math.floor(box.clientHeight / ROW) - 1);
      const k = { ArrowDown: 1, ArrowUp: -1, PageDown: page, PageUp: -page }[e.key];
      if (k) { e.preventDefault(); move(cursor + k, true); return; }
      if (e.key === "Home") { e.preventDefault(); move(0, true); }
      else if (e.key === "End") { e.preventDefault(); move(rows.length - 1, true); }
      else if (e.key === "Enter") { e.preventDefault(); keep(); }
      else if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); cancel(); }
      else if (e.key === "f" || e.key === "*") { e.preventDefault(); rowAction("fav", cursor); }
    });
    $("snd-search").addEventListener("input", (e) => { filter = e.target.value; cursor = 0; rows = buildRows(); drawList(true); $("snd-status").textContent = status(); });
    $("snd-bank").addEventListener("change", async (e) => {
      if (e.target.dataset.mine) { // the player's own banks: nobody is asked
        cursor = 0;
        if (e.target.value.startsWith(FOLDER)) { // a folder of theirs: the instrument is not asked, and what you hear stays
          folder = +e.target.value.slice(FOLDER.length); shelf = null; part = null;
          await load(false);
          return;
        }
        ubank = e.target.value;
        folder = null; shelf = null; part = null;
        rows = buildRows();
        drawList(true);
        $("snd-status").textContent = status();
        return;
      }
      if (e.target.value === "") return;
      const b = (v.factory.banks || []).find((x) => x.index === +e.target.value);
      if (b && b.known) { // its list is known: the instrument is not asked, and what you hear stays
        lookAt = b.index;
        await load(false);
        if (source === "factory" && !rows.some((r) => v.current && same(r.ref, v.current))) { cursor = 0; drawList(true); }
        return;
      }
      lookAt = null; shelf = null; part = null;
      await act("bank", { index: +e.target.value });
      setTimeout(() => load(false), 500); // the list follows the bank
    });
    $("snd-newbank").onclick = () => askName("A new bank, called", "Bank", "Make it", async (name) => {
      const r = await act("banks", { name });
      if (r && r.ok) { await load(true); say(`The bank ${name} is there.`); }
    });
    $("snd-load").onclick = keep;
    $("snd-cancel").onclick = cancel;
    $("snd-save").onclick = () => act("save", {}, "Saved");
    $("snd-saveas").onclick = saveAs;
    const cmp = $("snd-compare");
    const hold = (on) => { if (on === compare) return; compare = on; cmp.setAttribute("aria-pressed", String(on)); post(`/api/devices/${dev}/sounds/compare`, { before: on }); };
    cmp.addEventListener("pointerdown", () => hold(true));
    ["pointerup", "pointerleave", "pointercancel"].forEach((t) => cmp.addEventListener(t, () => hold(false)));
    cmp.addEventListener("keydown", (e) => { if (e.key === " " || e.key === "Enter") { e.preventDefault(); hold(true); } });
    cmp.addEventListener("keyup", (e) => { if (e.key === " " || e.key === "Enter") hold(false); });
    $("snd-form").addEventListener("submit", (e) => {
      e.preventDefault();
      const name = $("snd-name").value.trim();
      const fn = formDo;
      closeForm();
      if (name && fn) fn(name);
      $("snd-list").focus();
    });
    $("snd-form-cancel").onclick = () => { closeForm(); $("snd-list").focus(); };
    $("snd-name").addEventListener("keydown", (e) => { if (e.key === "Escape") { e.preventDefault(); closeForm(); $("snd-list").focus(); } });
    $("snd-import").addEventListener("change", (e) => { if (e.target.files.length) importFiles([...e.target.files]); e.target.value = ""; });
    // the device the page shows (app.js)
    window.addEventListener("pung:device", (e) => {
      if (e.detail.mode !== "devices" || e.detail.n < 0) { dev = -1; v = null; hide(); return; }
      devName = e.detail.name || devName;
      if (e.detail.n !== dev) { dev = e.detail.n; v = null; load(false); }
    });
    // the drawer opens on the sound the device has
    window.addEventListener("pung:drawer", (e) => { if (e.detail.open) { askDelete = -1; load(false); } });
    // the Push browses too: follow what it does, unless the hands are here
    setInterval(() => {
      if (dev < 0 || document.hidden || $("sounds").hidden) return;
      if (document.activeElement === $("snd-search") || !$("snd-form").hidden || askDelete >= 0) return;
      load(true);
    }, 2000);
  }
  wire();
})();
