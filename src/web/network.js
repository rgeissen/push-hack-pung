// network.js: the open instrument network, on this deployment's own page
// (docs/OPEN-NETWORK.md).
//
// What the player decides here: whether this deployment is in the network
// at all, what they are called in it, and whether their stacks and presets
// travel. Modules and their updates travel from the moment it is on: that
// is what joining means, and the page says so rather than offering a switch
// that is not there.
//
// Nothing moves unless something travels (UX-GUIDELINES.md): the page reads
// often while a file is on its way and every few seconds otherwise.
(function () {
  const $ = (id) => document.getElementById(id);
  const api = async (path, opts) => {
    const r = await fetch(path, opts);
    const j = await r.json().catch(() => ({ ok: false, error: r.statusText }));
    if (!r.ok && j.ok !== false) j.ok = false;
    return j;
  };
  const post = (path, body) => api(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body || {}) });
  const del = (path) => api(path, { method: "DELETE" });
  const toast = (t, bad) => (window.PungToast ? PungToast(t, bad) : null);
  const ask = (t, yes, danger) => (window.PungConfirm ? PungConfirm(t, yes, danger) : Promise.resolve(true));
  const esc = (s) => String(s == null ? "" : s).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

  const S = { n: null, busy: false, fast: 0, tried: false };

  function bytes(n) {
    if (!n) return "0";
    if (n >= 1 << 30) return (n / (1 << 30)).toFixed(1) + " GB";
    if (n >= 1 << 20) return (n / (1 << 20)).toFixed(1) + " MB";
    return Math.max(1, Math.round(n / 1024)) + " KB";
  }
  function ago(iso) {
    const s = (Date.now() - new Date(iso).getTime()) / 1000;
    if (isNaN(s)) return "";
    if (s < 90) return "just now";
    if (s < 3600) return `${Math.round(s / 60)} min ago`;
    if (s < 86400 * 2) return `${Math.round(s / 3600)} h ago`;
    return `${Math.round(s / 86400)} days ago`;
  }

  async function read() {
    const v = await api("/api/network");
    S.tried = true;
    if (v.ok === false && v.error) { S.n = null; show(false); return; }
    S.n = v;
    show(true);
    render();
  }

  function show(yes) {
    const b = document.querySelector('.views button[data-view="network"]');
    if (b) b.hidden = !yes;
  }

  function render() {
    const n = S.n;
    if (!n) return;
    $("net-on").checked = !!n.on;
    const state = !n.on ? "off" : n.member ? "a member" : "waiting for pung.live";
    $("net-state").textContent = state;
    $("net-state").className = "kicker " + (n.on && n.member ? "ok" : "");
    const badge = $("view-network-count");
    if (badge) {
      const waiting = (n.incoming || []).length;
      badge.textContent = waiting || "";
      badge.hidden = !waiting;
    }
    $("net-err").hidden = !(n.on && !n.member);
    if (n.on && !n.member) {
      $("net-err").innerHTML = `This deployment is not a member yet. ${esc(n.directory_error || "Add it to your account on pung.live, signed in, and it joins by itself.")} <a href="https://pung.live/deployments.html" target="_blank" rel="noopener">pung.live ↗</a>`;
    }
    $("net-body").innerHTML = n.on ? body(n) : off(n);
    wire();
  }

  function off(n) {
    return `<div class="net-off">
      <p class="lede">Switched on, this deployment joins the players who are in the network. <b>Modules and their updates travel both ways</b> from that moment: what you install comes from whoever is nearest, and what you have, you pass on. Your stacks and presets travel only if you say so.</p>
      <ul class="net-facts">
        <li><b>Nothing of your firmware, your ROMs or your factory sounds is ever in it.</b> Those stay between your own deployments.</li>
        <li>A module is taken only when it carries the registry's signature, so a stranger can hand you an instrument and nothing else.</li>
        <li>You are a fingerprint and a name you choose. No address of yours is shown to anyone but the deployments you exchange with.</li>
      </ul>
      <p class="note">It needs an account: sign in on pung.live and add this deployment, then switch this on.</p>
    </div>`;
  }

  function body(n) {
    const sh = n.shares || {};
    const inc = n.incoming || [];
    return `
    <div class="net-grid">
      <section class="card">
        <p class="kicker">This deployment</p>
        <h2>${n.nick ? esc(n.nick) : "No name yet"}</h2>
        <div class="rk-f"><label for="net-nick">What you are called in the network</label>
          <input type="text" id="net-nick" maxlength="40" spellcheck="false" placeholder="a name, or nothing at all" value="${esc(n.nick || "")}"></div>
        <p class="note">${n.member ? `A member until ${esc(String(n.expires || "").slice(0, 10))}.` : "Not a member yet."}
          Known as <code>${esc(n.short)}</code>.</p>
        <p class="note">${reach(n)}</p>
      </section>

      <section class="card">
        <p class="kicker">What travels</p>
        <h2>Modules, both ways</h2>
        <p class="note">Every module and every update, from whoever has it. ${n.packages} package${n.packages === 1 ? "" : "s"} here (${bytes(n.bytes)}), ${n.wanted} wanted.${n.pack ? ` The pack of ${esc(String(n.pack).slice(0, 10))}.` : ""}</p>
        <label class="switch wide"><input type="checkbox" role="switch" id="net-stacks"${sh.stacks ? " checked" : ""}>
          <span class="track" aria-hidden="true"></span><span class="lb">Share my stacks</span></label>
        <label class="switch wide"><input type="checkbox" role="switch" id="net-presets"${sh.presets ? " checked" : ""}>
          <span class="track" aria-hidden="true"></span><span class="lb">Share my presets</span></label>
        <p class="note"><b>Off is off both ways:</b> what you do not share, you do not receive. Nothing of a module that needs a firmware of yours is ever shared, whatever these say, and what you took in from the network is not passed on: you share what you made here.</p>
        ${n.offering ? `<p class="note">You offer ${n.offering.stack || 0} stack${n.offering.stack === 1 ? "" : "s"} and ${n.offering.preset || 0} preset${n.offering.preset === 1 ? "" : "s"}.</p>` : ""}
      </section>

      <section class="card">
        <p class="kicker">Members</p>
        <h2>${(n.members || []).length} within reach</h2>
        ${(n.members || []).length ? `<ul class="net-members">${n.members.map((m) => `
          <li><span class="nm">${esc(m.nick || m.short)}</span>
            <span class="tags">${m.seeder ? '<span class="tag seed">seeds</span>' : ""}${m.shares && m.shares.stacks ? '<span class="tag">stacks</span>' : ""}${m.shares && m.shares.presets ? '<span class="tag">presets</span>' : ""}</span>
            <span class="when">${m.seen ? esc(ago(m.seen)) : m.reachable ? "not greeted yet" : "cannot be called"}</span></li>`).join("")}</ul>`
          : `<p class="note">None yet. The directory names members as they announce themselves; a seeder is always among them.</p>`}
        <p class="note">${n.announced ? `pung.live's directory, last spoken to ${esc(ago(n.announced))}.` : "The directory has not answered yet."}${n.directory_error ? ` <span class="bad">${esc(n.directory_error)}</span>` : ""}</p>
      </section>

      ${inc.length ? `<section class="card wide">
        <p class="kicker">From the network</p>
        <h2>${inc.length} waiting for you</h2>
        <p class="note">Nothing from the network is put into your library by itself. Look at it, and take in what you want.</p>
        <ul class="net-inbox">${inc.map((it) => `
          <li><span class="kind ${esc(it.kind)}">${esc(it.kind)}</span>
            <span class="nm">${esc(it.name)}</span>
            <span class="for">${esc((it.modules || [it.module]).filter(Boolean).join(", "))}</span>
            <span class="by">${it.by ? "from " + esc(it.by) : ""}</span>
            <button type="button" class="btn" data-add="${esc(it.kind)}/${esc(it.id)}">Take it in</button>
            <button type="button" class="rk-sq" data-drop="${esc(it.kind)}/${esc(it.id)}" title="Drop it">✕</button></li>`).join("")}</ul>
      </section>` : ""}

      ${(n.recent || []).length ? `<section class="card wide">
        <p class="kicker">Lately</p>
        <h2>What came and went</h2>
        <ul class="net-recent">${n.recent.slice().reverse().slice(0, 12).map((t) => `
          <li><span class="way ${t.way}">${t.way === "in" ? "↓" : "↑"}</span>
            <span class="what">${esc(t.what)}</span><span class="kind">${esc(t.kind)}</span>
            <span class="who">${t.who ? esc(t.who) : ""}</span><span class="size">${t.size ? esc(bytes(t.size)) : ""}</span>
            <span class="when">${esc(ago(t.at))}</span></li>`).join("")}</ul>
      </section>` : ""}

      <section class="card">
        <p class="kicker">Seeding</p>
        <h2>${n.seeder ? "This deployment seeds the pack" : "An ordinary member"}</h2>
        <label class="switch wide"><input type="checkbox" role="switch" id="net-seed"${n.seeder ? " checked" : ""}>
          <span class="track" aria-hidden="true"></span><span class="lb">Hold every module of the pack and serve it</span></label>
        <p class="note">What pung.live runs so that the network always has somebody to ask. On a machine that is always on and has the room, you can run one too.</p>
      </section>
    </div>`;
  }

  function reach(n) {
    if (!n.listens) return "This deployment does not listen for members: it calls them, takes what it wants, and gives nothing back.";
    if (n.public) return `Members reach it at <code>${esc(n.public)}</code>${n.mapped && n.mapped.indexOf("no:") !== 0 ? ` (${esc(n.mapped.split(" ")[0])})` : ""}.`;
    if (n.mapped && n.mapped.indexOf("no:") === 0) return `Your router gave no port: ${esc(n.mapped.slice(4))}. This deployment still takes what it wants; to give back, allow UPnP on the router, or forward port ${n.port}.`;
    return `Listening on port ${n.port}. The address the world sees is learned from the directory.`;
  }

  function wire() {
    const nick = $("net-nick");
    if (nick) {
      const save = async () => {
        const v = await post("/api/network/nick", { nick: nick.value });
        if (v.ok !== false) { S.n = v; toast("You are called " + (v.nick || "nothing") + " in the network"); }
      };
      nick.onchange = save;
      nick.onkeydown = (e) => { if (e.key === "Enter") { e.preventDefault(); nick.blur(); } };
    }
    const shares = async () => {
      const v = await post("/api/network/shares", { stacks: $("net-stacks").checked, presets: $("net-presets").checked });
      if (v.ok === false) { toast(v.error, true); return; }
      S.n = v; render();
    };
    if ($("net-stacks")) $("net-stacks").onchange = shares;
    if ($("net-presets")) $("net-presets").onchange = shares;
    if ($("net-seed")) $("net-seed").onchange = async (e) => {
      if (e.target.checked && !(await ask("Hold every module of the pack on this deployment? It will use the disk it needs and serve them to the network.", "Seed"))) {
        e.target.checked = false; return;
      }
      const v = await post("/api/network/seed", { seed: e.target.checked });
      if (v.ok === false) { toast(v.error, true); return; }
      S.n = v; render();
    };
    document.querySelectorAll("[data-add]").forEach((b) => (b.onclick = async () => {
      const [kind, id] = b.dataset.add.split("/");
      const v = await post(`/api/network/incoming/${kind}/${id}/add`, {});
      if (v.ok === false) { toast(v.error, true); return; }
      toast(`Taken in as “${v.name}”`);
      S.n = v.network; render();
    }));
    document.querySelectorAll("[data-drop]").forEach((b) => (b.onclick = async () => {
      const [kind, id] = b.dataset.drop.split("/");
      const v = await del(`/api/network/incoming/${kind}/${id}`);
      if (v.ok !== false) { S.n = v; render(); }
    }));
  }

  $("net-on").onchange = async (e) => {
    if (!e.target.checked && !(await ask("Leave the network? What you have stays; nothing more comes or goes.", "Leave", true))) {
      e.target.checked = true; return;
    }
    const v = await post("/api/network/on", { on: e.target.checked });
    if (v.ok === false) { toast(v.error, true); e.target.checked = !e.target.checked; return; }
    S.n = v; render();
    if (e.target.checked) post("/api/network/now", {}); //nolint
  };

  // the page reads often while something is on its way, and slowly otherwise
  async function loop() {
    for (;;) {
      const view = document.body.dataset.view;
      const busy = S.n && ((S.n.wanted || 0) > 0 || (S.n.incoming || []).length > 0);
      if (view === "network" || !S.tried) await read();
      await new Promise((r) => setTimeout(r, view === "network" ? (busy ? 3000 : 8000) : 60000));
    }
  }
  window.addEventListener("pung:view", (e) => { if (e.detail && e.detail.view === "network") read(); });
  loop();
})();
