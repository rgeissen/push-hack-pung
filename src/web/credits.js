// credits.js: who made an instrument, said the same way wherever one is shown (the owner, 2026-12-22, from a mockup):
//
//   the line    "Created by X · brought over by Y", under the instrument's name
//   the sheet   everybody, by what they did; a press on the line opens it
//   everybody   the Acknowledgments: every maker whose work is in this Pung (Setup, on a deployment's own page)
//
// Who did what is the catalog's word (scripts/credits.py), read from GET /api/credits, which knows it without a network
// too, and on pung.live from the catalog itself. One file for both: site/build.py copies it. Its styles are in app.css
// (.cr-*), which both have. The apps' own Rack says the same in the same words: ios/shared/Rack/Credits.swift,
// android/.../rack/Credits.kt. Change one, change all three (site/build.py's maker_links writes the pages' line).
//
//   PungCredits.line(x)        the line as HTML, its names marked; x: {credits, author} (names link where links is set)
//   PungCredits.text(x)        the same as plain words
//   PungCredits.of(id)         the line that opens the sheet, for an instrument known by its id: filled once the index is read
//   PungCredits.roles(x)       everybody by role, as HTML (an instrument's own sheet holds it)
//   PungCredits.open(id | x)   the sheet
//   PungCredits.everybody()    the Acknowledgments
(function () {
  "use strict";
  if (window.PungCredits) return;
  const esc = (s) => String(s == null ? "" : s).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
  const ROLES = [["created", "Created by", "created"], ["brought", "Brought over by", "brought over"], ["refined", "Refined by", "refined"], ["interface", "Screens by", "screens of"]];
  const data = () => (document.body && document.body.dataset) || {};
  const AT = () => data().creditsAt || "/api/credits"; // (pung.live's pages say where the catalog is)
  // a maker's page is on pung.live: there a step on this site, from a deployment a page of its own
  const makerAt = (n) => (data().makers || "https://pung.live/maker.html?m=") + encodeURIComponent(n);
  const away = () => (data().makers ? "" : ' target="_blank" rel="noopener"');
  const inRole = (x, role) => ((x && x.credits) || []).filter((c) => (c.roles || []).includes(role));

  function said(x, name) {
    const made = inRole(x, "created"), port = inRole(x, "brought").filter((c) => !made.includes(c));
    const list = (cs) => cs.map((c) => name(c.name)).join(", ");
    if (made.length) return "Created by " + list(made) + (port.length ? " · brought over by " + list(port) : "");
    if (port.length) return "By " + list(port);
    return x && x.author ? "By " + name(x.author) : "";
  }
  const text = (x) => said(x, String);
  const line = (x, links) => said(x, (n) => (links && inRoleOf(x, n) ? `<a class="maker" href="${esc(makerAt(n))}"${away()}><b>${esc(n)}</b></a>` : `<b>${esc(n)}</b>`));
  const inRoleOf = (x, n) => ((x && x.credits) || []).some((c) => c.name === n);

  // everybody, by what they did
  function roles(x) {
    const rows = ROLES.map(([r, w]) => {
      const cs = inRole(x, r);
      return !cs.length ? "" : `<div class="cr-role"><dt>${w}</dt><dd>${cs.map((c) =>
        `<a class="cr-name" href="${esc(makerAt(c.name))}"${away()}><span>${esc(c.name)}</span></a>${c.of && r === "created" ? `<span class="cr-of">${esc(c.of)}</span>` : ""}`).join("")}</dd></div>`;
    }).join("");
    return rows ? `<dl class="cr-roles">${rows}</dl>` : x && x.author ? `<dl class="cr-roles"><div class="cr-role"><dt>Its author</dt><dd><span class="cr-plain">${esc(x.author)}</span></dd></div></dl>` : "";
  }
  // (said where it is true: an instrument somebody else created)
  const thanks = (x) => (inRole(x, "created").some((c) => c.name !== "rgeissen") ? "Thank you. Pung plays their work; it did not make it." : "");

  // ---- the index: read once, and again when an instrument turns up that it does not name (one installed by hand)
  let byID = null, reading = null, readAt = 0;
  function load() {
    if (!reading) {
      readAt = Date.now();
      reading = fetch(AT())
        .then((r) => (r.ok ? r.json() : Promise.reject(new Error(r.status)))).then((d) => {
          byID = {};
          (d.instruments || d.modules || []).forEach((x) => (byID[x.id] = x));
          return byID;
        }).catch(() => { reading = null; return byID || {}; });
    }
    return reading;
  }
  const know = (id) => (byID && byID[id]) || null;
  const inner = (x) => line(x);
  function of(id, cls) {
    const x = know(id);
    if (!id) return "";
    if (!x && (!byID || Date.now() - readAt > 20000)) { if (byID) reading = null; load().then(fill); }
    const says = x ? inner(x) : "";
    return `<button type="button" class="cr-line${cls ? " " + cls : ""}" data-credits="${esc(id)}"${says ? "" : " hidden"} title="Everybody who worked on it">${says}</button>`;
  }
  // (what was drawn before the index was there)
  function fill() {
    document.querySelectorAll("[data-credits][hidden]").forEach((b) => { const x = know(b.dataset.credits), says = x ? inner(x) : ""; if (says) { b.innerHTML = says; b.hidden = false; } });
  }

  // ---- the sheet, and everybody
  let dlg = null;
  function box(cls, label) {
    if (!dlg) {
      dlg = document.createElement("dialog");
      dlg.tabIndex = -1; dlg.autofocus = true; // (the sheet has the focus, not its cross: no ring where nobody pressed a key)
      dlg.addEventListener("click", (e) => { if (e.target === dlg || e.target.closest("[data-cr-close]")) dlg.close(); });
      dlg.addEventListener("close", () => { if (dlg.classList.contains("cr-back")) { dlg.classList.remove("cr-back"); everybody(kept); } });
      document.body.appendChild(dlg);
    }
    dlg.className = "cr-box " + cls;
    dlg.setAttribute("aria-label", label);
    return dlg;
  }
  const X = '<button type="button" class="cr-x" data-cr-close aria-label="Close">✕</button>';
  const show = () => { if (!dlg.open) dlg.showModal(); dlg.scrollTop = 0; };

  async function open(what, back) {
    const x = typeof what === "string" ? (know(what) || (await load())[what]) : what;
    if (!x) return;
    const lic = x.license && x.license.spdx ? x.license.spdx : typeof x.license === "string" ? x.license : "";
    const d = box("cr-sheet" + (back ? " cr-back" : ""), "Who made " + (x.name || x.id)), t = thanks(x);
    d.innerHTML = `<header><div><h2>${esc(x.name || x.id)}</h2><p>${[lic, x.version ? "version " + String(x.version).replace(/^v/, "") : ""].filter(Boolean).map(esc).join(" · ")}</p></div>${X}</header>
      ${roles(x)}${x.credit_note ? `<p class="cr-note">It stands ${esc(x.credit_note)}.</p>` : ""}${t ? `<p class="cr-note">${t}</p>` : ""}${pageOf(x)}`;
    show();
  }

  // its page on pung.live: its licence and its source code (an app carries no catalog that would name them)
  const pageOf = (x) => (x.page || data().creditsAt ? `<p class="cr-note"><a href="${esc((data().creditsAt || "https://pung.live/modules/catalog.json").replace(/modules\/catalog\.json$/, "instruments/") + encodeURIComponent(x.id))}/"${away()}>Licence and source code</a></p>` : "");

  // people: [{name, does: {created: [instrument]}}], by name
  function people(all) {
    const by = {};
    Object.values(all || {}).forEach((x) => (x.credits || []).forEach((c) => (c.roles || []).forEach((r) => {
      const p = by[c.name] || (by[c.name] = { name: c.name, does: {} });
      (p.does[r] || (p.does[r] = [])).push(x);
    })));
    return Object.values(by).sort((a, b) => a.name.localeCompare(b.name, undefined, { sensitivity: "base" }));
  }

  let kept = null; // (what stood in the list when an instrument was opened from it: closing goes back there)
  async function everybody(was) {
    const d = box("cr-all", "Acknowledgments");
    d.innerHTML = `<header><div><h2>Acknowledgments</h2><p>Everyone whose work is in this Pung.</p></div>${X}</header>
      <div class="cr-find"><input type="search" placeholder="Search a name or an instrument" aria-label="Search the acknowledgments" autocomplete="off" spellcheck="false"><span role="status"></span></div>
      <ol></ol><p class="cr-note">Thank you. What Pung itself is built on, and by whom: <a href="https://pung.live/vision.html#open" target="_blank" rel="noopener">pung.live</a>.</p>`;
    show();
    const all = people(await load()), input = d.querySelector("input"), ol = d.querySelector("ol"), cnt = d.querySelector("[role=status]"), whole = new Set();
    if (!ol) return; // (closed meanwhile)
    const FEW = 8;
    const draw = () => {
      const q = input.value.trim().toLowerCase();
      let n = 0;
      ol.innerHTML = all.map((p) => {
        const mine = p.name.toLowerCase().includes(q), hit = (x) => String(x.name).toLowerCase().includes(q);
        if (q && !mine && !Object.values(p.does).flat().some(hit)) return "";
        n++;
        return `<li><a class="cr-name" href="${esc(makerAt(p.name))}"${away()}><span>${esc(p.name)}</span></a><div>${ROLES.map(([r, , w]) => {
          let xs = (p.does[r] || []).slice().sort((a, b) => String(a.name).localeCompare(String(b.name), undefined, { sensitivity: "base" }));
          if (q && !mine) xs = xs.filter(hit); // (an instrument was looked for: that one, not all its maker made)
          if (!xs.length) return "";
          const key = p.name + "/" + r, cut = xs.length > FEW && !whole.has(key) ? xs.slice(0, FEW - 1) : xs;
          return `<p><em>${w}</em>${cut.map((x) => `<button type="button" data-cr-one="${esc(x.id)}">${esc(x.name)}</button>`).join(", ")}${cut.length < xs.length ? ` <button type="button" class="cr-more" data-cr-more="${esc(key)}">and ${xs.length - cut.length} more</button>` : ""}</p>`;
        }).join("")}</div></li>`;
      }).join("") || `<li class="cr-none">Nobody by that name, and no such instrument.</li>`;
      cnt.textContent = !all.length ? "They could not be read just now." : n === all.length ? `${n} people and teams` : `${n} of ${all.length}`;
    };
    input.oninput = draw;
    ol.onclick = (e) => {
      const more = e.target.closest("[data-cr-more]"), one = e.target.closest("[data-cr-one]");
      if (more) { whole.add(more.dataset.crMore); draw(); }
      if (one) { kept = { q: input.value, top: ol.scrollTop, whole: [...whole] }; open(one.dataset.crOne, true); }
    };
    if (was) { input.value = was.q; was.whole.forEach((k) => whole.add(k)); }
    draw();
    if (was) ol.scrollTop = was.top;
  }

  document.addEventListener("click", (e) => {
    const b = e.target.closest && e.target.closest("[data-credits]");
    if (b) { e.preventDefault(); e.stopPropagation(); open(b.dataset.credits); return; }
    if (e.target.closest && e.target.closest("[data-cr-everybody]")) everybody();
  }, true);

  window.PungCredits = { line, text, roles, thanks, of, open, everybody, load, people, know };
})();
