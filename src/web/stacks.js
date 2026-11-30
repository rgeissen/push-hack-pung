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

  const S = { kept: [], playing: null, reading: false };

  async function read() {
    if (S.reading) return;
    S.reading = true;
    try {
      const r = await fetch("/api/stacks").then((x) => x.json()).catch(() => null);
      if (r && r.ok) {
        S.kept = r.kept || [];
        S.playing = r.playing || null;
      }
    } finally {
      S.reading = false;
    }
    draw();
  }

  function draw() {
    const box = $("stk-list");
    if (!box) return;
    const n = S.kept.length;
    const st = $("stk-status");
    if (st) st.textContent = n ? `${n} stack${n === 1 ? "" : "s"} kept here` : "";
    if (!n) {
      box.innerHTML = `<p class="note nb-none">No stacks here yet. A device hands its stack over when you take it
        (Devices → a device → Take its stack), and Global holds the ones other players share.</p>`;
      return;
    }
    box.innerHTML = S.kept.map((x) => {
      const mods = (x.modules || []).filter(Boolean);
      const why = x.asleep
        ? `<span class="nb-flagged" title="It came from the open instrument network, which this deployment has left. Nothing was deleted: rejoin and it plays again.">asleep · rejoin the network</span>`
        : x.ready ? `<span class="nb-here">ready</span>`
          : `<span class="nb-locked" title="${esc(x.why || "something it names is not here")}">${esc(x.why || "not ready")}</span>`;
      return `<article class="nb-row" data-name="${esc(x.name)}" data-id="${esc(x.id || "")}">
        <span class="nb-kind stack">stack</span>
        <span class="nb-name">${esc(x.name || "(no name)")}</span>
        <span class="nb-what">${mods.map(esc).join(", ")}</span>
        <span class="nb-offers">${mods.length} instrument${mods.length === 1 ? "" : "s"}</span>
        <span class="nb-by"></span>
        ${why}
        <button type="button" class="rk-sq" data-drop="${esc(x.name)}" title="This deployment keeps it no longer">✕</button>
      </article>`;
    }).join("");
    box.querySelectorAll("[data-drop]").forEach((b) => (b.onclick = async () => {
      const name = b.dataset.drop;
      if (!(await ask(`Keep the stack “${name}” no longer? What it names stays installed.`, "Drop it", true))) return;
      const r = await fetch("/api/stacks/remove", { method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ name }) }).then((x) => x.json()).catch(() => ({ ok: false }));
      if (r.ok === false) { toast(r.error || "That did not work.", true); return; }
      toast(`“${name}” is not kept here any more`);
      read();
    }));
  }

  window.addEventListener("pung:view", (e) => { if (e.detail && e.detail.view === "stacks") read(); });
  if (document.body.dataset.view === "stacks") read();
})();
