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
    // (a request that never came back - the page reloaded, the deployment restarted - is an answer like any
    // other, never a failure nobody catches: the list's search waits for the members, often across a reload)
    const r = await fetch(path, opts).catch(() => null);
    if (!r) return { ok: false, error: "the deployment did not answer" };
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

  // ---- one finder, two places -------------------------------------------------
  //
  // This finder is the network's list wherever it is shown, so that a player
  // who learns it on pung.live knows it on their Push and the other way
  // round. It differs in two ways only, and both are read here rather than
  // in the drawing:
  //
  //	WHERE THE ROWS COME FROM   on a deployment, that deployment's own index
  //	                           (/api/network/find). On pung.live, the
  //	                           registry's index: the page defines
  //	                           PungFinderSource before this file runs
  //	                           (site/netpublic.js).
  //	WHAT MAY BE DONE           on a deployment: take it in, rate it, report
  //	                           it. On pung.live: Get, which keeps the press
  //	                           with the player's account for their own Pungs
  //	                           to take the thing by themselves (the owner,
  //	                           2026-12-15: nothing may stand between seeing
  //	                           a thing and having it; site/netpublic.js,
  //	                           GETS). Until then it was nothing: it showed
  //	                           the objects, and taking one was a press on
  //	                           the deployment that would hold it (the owner,
  //	                           2026-11-30: "this is just to showcase the
  //	                           objects - the actual deployment is happening
  //	                           on the individual deployment pages").
  const PUBLIC = !!(document.body && document.body.dataset && document.body.dataset.public);
  const SRC = window.PungFinderSource || { find: (qs) => api("/api/network/find?" + qs) };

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
    recalled();
  }

  // WHAT PUNG.LIVE'S WORD DID HERE, SAID. A thing that was not its sharer's to share is taken back from whoever
  // took it (netdown.go): the copy is set aside, not deleted, and a file that goes without a word is what ends
  // the trust in a library. So it is said at the head of the page, whatever section the player is in, with the
  // reason and until when the copy is kept; and a player whose own thing is no longer offered is told that too.
  // Read once, it stays away until something more happens.
  let recalledAsk = 0;
  async function recalled() {
    const n = S.n, main = document.getElementById("main");
    const mine = ++recalledAsk;
    let box = document.getElementById("net-recalled");
    if (!n || !main || (!n.set_aside && !n.not_offered)) { if (box) box.remove(); return; }
    const v = await api("/api/network/recalled");
    if (!v || v.ok === false || mine !== recalledAsk) return; // (asked again meanwhile: that one draws it, once)
    box = document.getElementById("net-recalled");
    const aside = v.set_aside || [], own = v.not_offered || [];
    const sig = JSON.stringify([aside.map((e) => e.kind + "/" + e.name + "/" + e.set), own.map((e) => e.kind + "/" + e.name)]);
    let seen = "";
    try { seen = localStorage.getItem("pung.recalled.seen") || ""; } catch (e) { /* no storage: said every time */ }
    if (seen === sig || (!aside.length && !own.length)) { if (box) box.remove(); return; }
    const list = (xs) => xs.slice(0, 6).map((e) => `<b>${esc(e.name)}</b>`).join(", ") + (xs.length > 6 ? ` and ${xs.length - 6} more` : "");
    const whys = (xs) => [...new Set(xs.map((e) => e.why).filter(Boolean))].map(esc).join("; ");
    const day = (t) => { const d = new Date(t); return isNaN(d) ? "" : d.toLocaleDateString(undefined, { day: "numeric", month: "long" }); };
    const until = aside.length ? day(aside.map((e) => e.until).sort()[0]) : "";
    const parts = [];
    if (aside.length) {
      parts.push(`<p><strong>pung.live took down ${aside.length === 1 ? "something" : aside.length + " things"} you had from the network:</strong> ${list(aside)}.${whys(aside) ? " Why: " + whys(aside) + "." : ""}
        ${aside.length === 1 ? "It is" : "They are"} set aside, not deleted: kept here${until ? " until " + esc(until) : ` for ${v.kept_days || 30} days`}, and back by ${aside.length === 1 ? "itself" : "themselves"} if pung.live changes its word. A sound you changed since you took it is yours and was not touched.</p>`);
    }
    if (own.length) {
      parts.push(`<p><strong>${own.length === 1 ? "One of your own is" : own.length + " of your own are"} no longer offered to other players:</strong> ${list(own)}.${whys(own) ? " Why: " + whys(own) + "." : ""} ${own.length === 1 ? "It is" : "They are"} still yours, on your Pungs.</p>`);
    }
    if (!box) { box = document.createElement("aside"); box.id = "net-recalled"; box.className = "net-recalled"; box.setAttribute("role", "status"); main.prepend(box); }
    box.innerHTML = `<div>${parts.join("")}</div><button type="button" class="btn" id="net-recalled-ok">Understood</button>`;
    box.querySelector("#net-recalled-ok").onclick = () => { try { localStorage.setItem("pung.recalled.seen", sig); } catch (e) { /* said again next time */ } box.remove(); };
  }

  // the network is part of Setup (the owner, 2026-11-30): what it HOLDS is
  // in Modules, Stacks and Presets under Global; what is shown here is who
  // this deployment is in it, beside the inner circle's own card.
  function show(yes) {
    // (the circle stands whether or not this deployment is in an account: its
    // switch is disabled and one line says what to do; hidden only where
    // Pung has no network at all)
    const sec = $("net-section");
    if (sec) sec.hidden = !yes;
  }

  function render() {
    const n = S.n;
    if (!n) return;
    const signedIn = !!n.signed_in;
    $("net-on").checked = !!n.on;
    $("net-on").disabled = !signedIn;
    const sh = n.shares || {};
    if (document.activeElement !== $("net-presets")) $("net-presets").checked = !!sh.presets;
    if (document.activeElement !== $("net-stacks")) $("net-stacks").checked = !!sh.stacks;
    // (usable whenever signed in: ticking one while out is how a player comes in, with presets: core's sharingRule)
    $("net-presets").disabled = $("net-stacks").disabled = !signedIn;
    $("net-subs").classList.toggle("dimmed", !signedIn);
    const state = !signedIn ? "the open instrument network" : !n.on ? "off" : n.member ? "a member" : "waiting for pung.live";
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
    // once, for a Pung that was in the network with nothing ticked before presets became its price (core: ruleNotice;
    // the owner, 2026-12-20): said above the dimmed card, never inside it
    let rn = $("net-rule");
    if (!rn && $("net-body")) {
      rn = document.createElement("div");
      rn.id = "net-rule"; rn.className = "peers-claim"; rn.setAttribute("role", "status");
      $("net-body").before(rn);
    }
    if (rn) {
      rn.hidden = !n.rule_notice;
      if (n.rule_notice) {
        rn.innerHTML = `<p><b>The network now needs your presets shared.</b> Since this update this Pung is out of it. Switch it on to take part again.</p>` +
          `<p><button type="button" class="btn" data-rule="on">Switch it on</button> <button type="button" class="btn quiet" data-rule="later">Not now</button></p>`;
        rn.querySelector('[data-rule="on"]').onclick = async () => {
          const v = await post("/api/network/on", { on: true });
          if (v.ok === false) { toast(v.error, true); return; }
          S.n = v; render(); post("/api/network/now", {}); //nolint
        };
        rn.querySelector('[data-rule="later"]').onclick = async () => {
          const v = await post("/api/network/told", {});
          if (v.ok !== false) { S.n = v; render(); }
        };
      }
    }
    $("net-body").innerHTML = !signedIn ? signIn(n) : n.on ? body(n) : off(n);
    $("net-body").classList.toggle("dimmed", !(n.on && signedIn));
    wire();
    wireBarOnce();
    const nb = $("net-browser");
    if (nb && nb.parentElement && nb.parentElement.classList.contains("global")) {
      // browse always: a signed-in Pung out of the network sees what the network holds (pung.live's public index,
      // core's showcase) and is offered the switch where a take would be
      const see = signedIn && (!n.on || n.member);
      nb.hidden = !see;
      if (see) browse();
    }
  }

  // off: the circle is off. What it would give stands dimmed under one line
  // (the mockup of 2026-12-01: a player sees what turning it on gives them)
  function off(n) {
    return `${asleepLine(n)}<p class="note">Off: nothing goes to other players, and nothing comes from them. Your firmware, ROMs and factory sounds are never shared.</p>${status(n)}${seeding(n)}`;
  }

  // signIn: no account yet: both circles need one
  function signIn(n) {
    // in the Pung app on an iPad: its own sign-in, here (app.js, APP; docs/PUNG-IOS.md, 5a)
    if (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.pungApp)
      return `<p class="note">It needs an account: <a href="#setup" onclick="event.preventDefault(); window.webkit.messageHandlers.pungApp.postMessage({ do: 'join' })">sign in with pung.live</a>, then switch this on.</p>`;
    // (the same words on every Pung; only where the press leads differs)
    return `<p class="note">It needs an account: <a href="https://pung.live/deployments.html" target="_blank" rel="noopener">sign in with pung.live ↗</a>, then switch this on.</p>`;
  }

  // status: who this deployment is in the network, in one line
  function status(n) {
    const port = n.listens ? `` : ` <span title="This deployment does not listen for members: it calls them, takes what it wants, and gives nothing back.">calls only</span>`;
    return `<div class="status">
      <span>${n.member ? "a member" : n.on ? "waiting for pung.live" : "not in it"}</span>
      <span><b>${(n.members || []).length}</b> within reach</span>
      <span>known as <code>${esc(n.short || "")}</code></span>
      <span class="nick">name: <input type="text" id="net-nick" maxlength="40" spellcheck="false" placeholder="${n.nick || !n.shown ? "a name, or nothing" : "choose a name"}" value="${esc(n.nick || "")}" aria-label="What you are called in the network"></span>${port}
    </div>${unnamed(n)}`;
  }

  // a player who shares under no name: what others see instead, and the field above to change it (pung.live shows
  // them by a pseudonym worked out from their account, netpseudonym.go; the owner, 2026-12-16)
  function unnamed(n) {
    const sh = n.shares || {};
    if (n.nick || !n.shown || !n.member || !(sh.presets || sh.stacks)) return "";
    return `<p class="unnamed">Other players see what you share under <b>${esc(n.shown)}</b>. Give yourself a name above, and it stands on everything you share, on every Pung of yours.</p>`;
  }

  // seeding: the last, quiet line of the circle (for a machine that is always on)
  function seeding(n) {
    // a Move holds no catalog: Schwung installs its instruments, and Pung
    // there gives none (the owner, 2026-12-08: "this option is not valid -
    // we should grey it out on the move")
    if (document.documentElement.dataset.kind === "move") {
      return `<div class="quiet dimmed">
      <label class="switch"><input type="checkbox" role="switch" id="net-seed" disabled><span class="track" aria-hidden="true"></span><span class="vis">Hold the whole catalog</span></label>
      <span><b>Not on a Move.</b> Schwung installs the instruments here, so there is no catalog for this Move to hold and give: a seeder is a computer that is always on and has the room; pung.live runs one.</span>
    </div>`;
    }
    return `<div class="quiet">
      <label class="switch"><input type="checkbox" role="switch" id="net-seed"${n.seeder ? " checked" : ""}><span class="track" aria-hidden="true"></span><span class="vis">Hold the whole catalog</span></label>
      <span>${n.seeder ? "<b>Gives every instrument of the catalog.</b>" : "<b>Gives the instruments installed here.</b>"} Hold the whole catalog${n.pack_count ? ` (${n.pack_count} instruments, ${bytes(n.pack_bytes || 0)})` : ""}, so anyone can get any instrument here: a seeder, the machine the network can always ask. For a computer that is always on and has the room; pung.live runs one.</span>
    </div>`;
  }

  function asleepLine(n) {
    const a = n.asleep;
    if (!a) return "";
    const bits = [];
    if (a.modules) bits.push(`${a.modules} instrument${a.modules === 1 ? "" : "s"}`);
    if (a.presets) bits.push(`${a.presets} preset${a.presets === 1 ? "" : "s"}`);
    if (a.stacks) bits.push(`${a.stacks} stack${a.stacks === 1 ? "" : "s"}`);
    return `<p class="net-asleep"><b>${bits.join(", ")} asleep.</b> What the network gave you does not play
      while you are out of it. Nothing was deleted: switch the network on and it all wakes.</p>`;
  }

  function body(n) {
    const rec = n.recent || [];
    return `
    ${asleepLine(n)}
    ${status(n)}
    ${rec.length ? `<details class="lately"><summary>What came and went lately</summary>
      <ul class="net-recent">${rec.slice().reverse().slice(0, 12).map((t) => `
        <li><span class="way ${t.way}">${t.way === "in" ? "↓" : "↑"}</span>
          <span class="what">${esc(t.what)}</span><span class="kind">${esc(t.kind)}</span>
          <span class="who">${t.who ? esc(t.who) : ""}</span><span class="size">${t.size ? esc(bytes(t.size)) : ""}</span>
          <span class="when">${esc(ago(t.at))}</span></li>`).join("")}</ul></details>` : ""}
    <p class="note reach">${reach(n)}</p>
    ${seeding(n)}`;
  }

  // ---- the finder: everything the network holds ---------------------------
  //
  // The network is meant to hold millions of presets, so nothing here reads
  // "everything": the deployment filters and counts, this page asks for the
  // rows it is about to draw, and the list is windowed - the rows in view
  // are in the page and no others. A hundred thousand rows scroll the same
  // as ten.
  //
  // What is shown is what this deployment has been shown by the members it
  // asked. The foot says so rather than pretending to be the whole world.
  const ROWH = 56;       // one row, border included (app.css)
  const PAGE = 100;      // rows asked for at a time
  const OVER = 6;        // rows drawn above and below the view

  const B = { q: "", kind: "all", sort: "rank", module: "", maker: "", tag: "", mq: "",
    plays: true, stars: 0, days: 0, cert: true,
    pages: new Map(), total: 0, kinds: {}, mods: [], makers: [], tags: [], at: -1,
    asked: 0, answered: 0, gen: -1, want: 0, first: 0, hold: 0, said: "", rest: 0,
    // the makers' side of pung.live (site/makers.js): "Made by" is headed by You and All makers, and says
    // where it stands (side: the options mount was given; you: the name the signed-in player shares under)
    side: null, you: "" };
  const byYou = () => !!(B.side && B.you && B.maker === B.you);

  function filterKey() {
    return [B.q, B.kind, B.sort, B.module, B.maker, B.tag, B.plays, B.stars, B.days, B.cert, B.collection || ""].join("\u0001");
  }

  function params(offset, extra) {
    const p = new URLSearchParams();
    if (B.q) p.set("q", B.q);
    if (B.kind !== "all") p.set("kind", B.kind);
    p.set("sort", B.sort);
    if (B.module) p.set("module", B.module);
    if (B.tag) p.set("tag", B.tag);
    if (B.maker) p.set("maker", B.maker);
    if (B.collection) p.set("collection", B.collection); // (what one collection holds, in its order: pung.live's index)
    if (B.plays) p.set("plays", "1");
    if (B.cert) p.set("certified", "1");
    if (B.stars) p.set("stars", String(B.stars));
    if (B.days) p.set("days", String(B.days));
    p.set("offset", String(offset));
    p.set("limit", String(PAGE));
    for (const k in extra || {}) p.set(k, extra[k]);
    return p.toString();
  }

  // ask: one page of rows. ask=1 also puts the query to the members; wait=1
  // waits for them (the first read of a query, so the first view is full).
  async function page(offset, opts) {
    const key = filterKey();
    const v = await SRC.find(params(offset, opts || {}));
    if (v.ok === false) {
      // a service that is down and a network that is empty are not the same
      // thing, and a page that cannot tell them apart teaches nothing
      B.said = v.error || "That could not be read.";
      draw();
      return null;
    }
    B.said = "";
    if (key !== filterKey()) return null;
    B.total = v.total || 0;
    B.kinds = v.kinds || {};
    B.mods = v.modules || [];
    if (v.names) B.names = v.names; // (pung.live: the catalog's names, netpublic.js)
    B.makers = v.makers || [];
    B.tags = v.tags || [];
    if (v.asked !== undefined) { B.asked = v.asked; B.answered = v.answered; }
    B.rest = v.rest || 0; // what the certified filter is keeping out of this list
    B.gen = (v.index || {}).gen;
    const rows = (v.objects || []).filter((o) => !B.maker || o.by === B.maker || (o.credits || []).some((c) => c.name === B.maker));
    B.pages.set(Math.floor(offset / PAGE), rows);
    // (pung.live: which of these the player's own Pungs hold already is asked once, and said in their rows)
    if (PUBLIC && SRC && SRC.gets && SRC.gets.seen) SRC.gets.seen(rows);
    if (B.pages.size > 40) { // (what was scrolled past is asked again if needed)
      for (const k of B.pages.keys()) { if (B.pages.size <= 40) break; if (k !== Math.floor(offset / PAGE)) B.pages.delete(k); }
    }
    return v;
  }

  // fresh: the filters moved. Everything held is of the old question.
  async function fresh(wait) {
    watchTakes(); // (a collection still coming in from before the page was opened shows its bar)
    B.pages.clear(); B.at = -1;
    const sc = $("nb-scroll");
    if (sc) sc.scrollTop = 0;
    B.first = 0;
    draw();
    await page(0, wait ? { wait: "1" } : {});
    draw();
    rail();
    if (!wait) later();
  }

  // later: the members were asked beside the answer; their answers arrive
  // within a few seconds, so the page looks again - twice, and no more.
  function later() {
    clearTimeout(B.hold);
    B.hold = setTimeout(async () => {
      const was = B.gen;
      await page(pageOf(B.first), { ask: "0" });
      if (B.gen !== was) { B.pages.clear(); await page(pageOf(B.first), { ask: "0" }); rail(); }
      draw();
      B.hold = setTimeout(async () => {
        const w2 = B.gen;
        await page(pageOf(B.first), { ask: "0" });
        if (B.gen !== w2) { B.pages.clear(); await page(pageOf(B.first), { ask: "0" }); rail(); }
        draw();
      }, 2600);
    }, 1400);
  }

  const pageOf = (i) => Math.floor(i / PAGE) * PAGE;
  const rowAt = (i) => {
    const p = B.pages.get(Math.floor(i / PAGE));
    return p ? p[i % PAGE] : undefined;
  };

  const KINDS = { module: "instrument", stack: "stack", preset: "preset", collection: "collection" };
  const plural = (n, one) => `${n} ${one}${n === 1 ? "" : "s"}`;

  function stars(o, big) {
    let out = "";
    const full = Math.round(o.stars || 0);
    for (let i = 1; i <= 5; i++) {
      const on = (o.mine ? i <= o.mine : i <= full) ? " on" : "";
      // on pung.live they are a reading, not a vote: a span, not a button, so
      // nothing here offers a press that would have to be refused
      out += PUBLIC
        ? `<span class="st${on}" aria-hidden="true">★</span>`
        : `<button type="button" class="st${on}${o.mine ? " mine" : ""}" data-rate="${i}" title="${i} star${i === 1 ? "" : "s"}">★</button>`;
    }
    const label = o.ratings ? `${(o.stars || 0).toFixed(1)} of 5 from ${o.ratings} vote${o.ratings === 1 ? "" : "s"}` : "not rated yet";
    return `<span class="nb-stars${big ? " big" : ""}${PUBLIC ? " read" : ""}" data-for="${esc(o.kind)}/${esc(o.id)}"${PUBLIC ? ` role="img" aria-label="${esc(label)}"` : ""}>${out}</span>`;
  }

  // cert: pung.live has looked at this and signed its checksum. It is shown
  // the same way everywhere, and it is a fact about the object rather than a
  // recommendation: what is NOT certified says so in its own words, and is
  // never dressed up to look as though it were.
  function cert(o) {
    return o.certified
      ? `<span class="nb-cert" title="Certified: pung.live has looked at this">✓</span>`
      : "";
  }

  // ---- hearing it ----------------------------------------------------------------
  //
  // A preset is heard before it is taken (the owner, 2026-12-07: "We need a
  // play button to hear the sounds"): the dock plays it (player.js). On a
  // deployment through a device of its instrument in the Set, as the Push
  // plays a sound of the network: nothing is saved until Keep it, and Put
  // back gives the device its sound of before. Where the Set has none, and on
  // pung.live, the clip the index has (a few seconds the sharer's Pung made:
  // clips.go), drawn by the waveform the index keeps with it.
  const PL = window.PungPlayer || null;
  const D = { list: [], at: 0 };
  async function devicesHere() {
    if (PUBLIC) return [];
    if (Date.now() - D.at < 5000) return D.list;
    const v = await api("/api/pung-devices").catch(() => ({}));
    D.list = (v && v.devices) || [];
    D.at = Date.now();
    return D.list;
  }
  function clipURL(o) {
    if (!o || !o.clip) return "";
    if (PUBLIC) return SRC.clip ? SRC.clip(o.id) : "";
    const base = String((S.n && S.n.index_url) || "").replace(/\/+$/, "");
    return base ? `${base}/v1/index/clip/${encodeURIComponent(o.id)}.aac` : "";
  }
  const modName = (id) => (B.names && B.names[id]) || ((B.mods || []).find((m) => m.id === id) || {}).name || id || "";
  // on pung.live nothing is taken: the place switcher goes to the deployment that will hold it
  function openPlaces() {
    const b = document.querySelector("[data-places] .pls-btn");
    if (b) setTimeout(() => { b.scrollIntoView({ block: "nearest" }); b.click(); }, 0);
  }
  // hearable: there is a way to hear it here (on pung.live only a clip is one)
  const hearable = (o) => !!(PL && o && o.kind === "preset" && (!PUBLIC || o.clip));
  function itemOf(o, devs) {
    const it = { key: `preset/${o.id}`, name: o.name || o.id.slice(0, 8), tags: o.tags || [], wave: o.wave || "", seconds: 6, kept: !!o.here,
      sub: [modName(o.module), o.by ? "from " + o.by : "", PL.leaf(o.tags)].filter(Boolean).join(" · ") };
    const url = clipURL(o);
    if (url) it.clip = url;
    if (PUBLIC) { it.link = { label: "Open on your Pung", go: openPlaces }; return it; }
    const d = (devs || []).find((x) => x.module === o.module);
    if (d) it.device = { n: d.n, name: d.name || d.module, track: d.track || "", ref: { source: "network", name: o.id, label: o.name || "" } };
    else if (!url) it.why = `Put ${modName(o.module) || "its instrument"} in your Set to hear it here: there is no recording of it yet`;
    if (!o.here && canTake(o)) it.keep = async (item, tried) => {
      const v = tried ? await post(`/api/devices/${tried.n}/sounds/keep`, {}) : await post("/api/network/take", { kind: "preset", id: o.id });
      if (v.ok === false) { toast(v.error, true); return false; }
      toast(`“${o.name}” is yours now`);
      await read();
      B.pages.clear();
      await page(pageOf(B.first), { ask: "0" });
      draw();
      return true;
    };
    return it;
  }
  // hear: this one, standing among the rows held around it (previous, next, Keep playing)
  async function hear(o, i) {
    const key = `preset/${o.id}`;
    if (PL.key() === key) { PL.toggle(); return; }
    const devs = await devicesHere();
    const q = [];
    const at = i === undefined ? Math.max(0, B.at) : i;
    for (let k = Math.max(0, at - 20); k < Math.min(B.total, at + 80); k++) { const x = rowAt(k); if (hearable(x)) q.push(itemOf(x, devs)); }
    PL.play(q.find((x) => x.key === key) || itemOf(o, devs), q.length ? q : null);
  }
  function playBig(o) {
    if (!hearable(o)) return "";
    const on = PL.key() === `preset/${o.id}` && PL.active();
    return `<button type="button" class="btn nb-play-big${on ? " on" : ""}" data-play>${on ? "Pause" : "Hear it"}</button>`;
  }
  // waves: the rows in view, each drawn by its sound; the one playing shows how far it is
  function waves() {
    if (!PL) return;
    document.querySelectorAll("#nb-list canvas[data-wf]").forEach((cv) => {
      const o = rowAt(+cv.dataset.wf);
      if (!o) return;
      const c = PL.css(PL.hueVar(o.tags)) || "#888", on = PL.key() === `preset/${o.id}`;
      PL.wave(cv, o.wave || "", on ? PL.frac() : 1, on ? PL.css("--amber") : c, on ? c + "66" : c);
    });
  }
  if (PL) {
    PL.on(() => { if ($("nb-list")) draw(); });
    PL.frame(() => {
      const cv = document.querySelector("#nb-list .nb-row.on canvas[data-wf]");
      if (!cv) return;
      const o = rowAt(+cv.dataset.wf);
      if (o) PL.wave(cv, o.wave || "", PL.frac(), PL.css("--amber"), (PL.css(PL.hueVar(o.tags)) || "#888") + "66");
    });
  }

  // ---- on a Move: the network in your slots (schwungslots.go) -----------------------------------------------
  // Schwung's four slots and what is in each (its own saved files), as a bar over the list: a press narrows the
  // list to exactly that instrument's sounds, and a sound can then go straight into that slot, as Schwung's own
  // preset browser loads one. Whatever is taken is in that instrument's My Presets on the Move as well.
  const MOVE = !PUBLIC && document.documentElement.dataset.kind === "move";
  const SL = { slots: [], set: "", ctx: null, at: 0, err: "", chose: false }; // chose: the player picked (or cleared) a slot
  const KINDWORD = { sound: "", audio_fx: "audio fx", midi_fx: "midi fx" };
  async function slotsRead() {
    if (!MOVE || Date.now() - SL.at < 4000) return;
    SL.at = Date.now();
    const v = await api("/api/schwung/slots").catch(() => ({ ok: false }));
    SL.err = v.ok === false ? (v.error || "Schwung's slots cannot be read") : "";
    SL.slots = v.slots || [];
    SL.set = v.set || "";
    // an instrument's name from Schwung's module.json (a Move has no catalog of its own to name them by)
    B.names = B.names || {};
    for (const x of SL.slots) for (const c of x.comps || []) if (c.name && c.name !== c.module) B.names[c.module] = c.name;
    // the list opens on what is in your slots (the owner, 2026-12-08): the first slot's instrument, until the player
    // picks another or Every instrument
    if (!SL.chose && !SL.ctx) {
      const x = SL.slots.find((y) => (y.comps || []).length);
      if (x) {
        const c = x.comps.find((y) => y.comp === "synth") || x.comps[0];
        SL.ctx = { slot: x.slot, comp: c.comp, module: c.module, name: c.name };
        B.module = c.module;
        if (document.querySelector("#net-browser .nb-bar [data-kind=preset]")) {
          B.kind = "preset";
          document.querySelectorAll("#net-browser .nb-bar [data-kind]").forEach((y) => y.setAttribute("aria-pressed", String(y.dataset.kind === "preset")));
        }
        fresh(true);
      }
    }
    // a slot that no longer holds the chosen instrument there: nothing chosen
    if (SL.ctx && !SL.slots.some((x) => x.slot === SL.ctx.slot && (x.comps || []).some((c) => c.comp === SL.ctx.comp && c.module === SL.ctx.module))) {
      SL.ctx = null;
      if (B.module) { B.module = ""; fresh(true); }
    }
    slotsDraw();
  }
  function slotsDraw() {
    if (!MOVE) return;
    const nb = $("net-browser"), bar = nb && nb.querySelector(".nb-bar");
    if (!bar) return;
    let el = $("nb-slots");
    if (!el) {
      el = document.createElement("div");
      el.id = "nb-slots";
      el.className = "nb-slots";
      bar.parentNode.insertBefore(el, bar);
    }
    const chips = [];
    for (const x of SL.slots) for (const c of x.comps || []) chips.push({ slot: x.slot, ...c });
    el.innerHTML = `<p class="kicker">In your slots${SL.set ? ` · ${esc(SL.set)}` : ""}</p>` + (chips.length
      ? `<div class="nb-kinds" role="group" aria-label="Sounds for what is in a slot">${chips.map((c) => {
          const on = SL.ctx && SL.ctx.slot === c.slot && SL.ctx.comp === c.comp;
          return `<button type="button" data-slot="${c.slot}" data-comp="${esc(c.comp)}" data-mod="${esc(c.module)}" data-name="${esc(c.name)}" aria-pressed="${!!on}">
            Slot ${c.slot} · ${esc(c.name)}${KINDWORD[c.kind] ? ` <i>${KINDWORD[c.kind]}</i>` : ""}</button>`;
        }).join("")}<button type="button" data-every aria-pressed="${!SL.ctx}">Every instrument</button></div>`
      : `<p class="note">${esc(SL.err || "Nothing in Schwung's slots yet. Put an instrument in a slot on the Move and it appears here.")}</p>`);
    const every = el.querySelector("[data-every]");
    if (every) every.onclick = () => { SL.chose = true; if (!SL.ctx) return; SL.ctx = null; B.module = ""; slotsDraw(); fresh(true); };
    el.querySelectorAll("[data-slot]").forEach((b) => (b.onclick = () => {
      SL.chose = true;
      const same = SL.ctx && SL.ctx.slot === +b.dataset.slot && SL.ctx.comp === b.dataset.comp;
      SL.ctx = same ? null : { slot: +b.dataset.slot, comp: b.dataset.comp, module: b.dataset.mod, name: b.dataset.name };
      B.module = SL.ctx ? SL.ctx.module : "";
      if (SL.ctx && B.kind !== "preset" && document.querySelector('#net-browser [data-kind="preset"]') && !document.querySelector("#net-browser .nb-kinds[hidden]")) {
        B.kind = "preset";
        document.querySelectorAll("#net-browser .nb-bar [data-kind]").forEach((x) => x.setAttribute("aria-pressed", String(x.dataset.kind === "preset")));
      }
      slotsDraw();
      fresh(true);
    }));
  }
  const loadable = (o) => MOVE && SL.ctx && o && o.kind === "preset" && o.module === SL.ctx.module && (o.here || canTake(o));
  const loadWord = () => `Load into Slot ${SL.ctx.slot}`;
  async function loadIt(b, o) {
    const c = SL.ctx;
    if (!c) return;
    if (b) { b.disabled = true; b.textContent = o.here ? "loading…" : "taking…"; }
    const v = await post("/api/schwung/load", { slot: c.slot, comp: c.comp, module: c.module, id: o.id });
    if (b) { b.disabled = false; b.textContent = loadWord(); }
    if (v.ok === false) { toast(v.error, true); return; }
    toast(`“${v.name}” is in Slot ${c.slot} now${o.here ? "" : `, and in ${c.name}'s My Presets on the Move`}`);
    if (!o.here) {
      await read();
      B.pages.clear();
      await page(pageOf(B.first), { ask: "0" });
      draw();
    }
  }
  if (MOVE) setInterval(() => { if ($("nb-slots") && document.visibilityState === "visible") slotsRead(); }, 5000);

  function canTake(o) {
    const sh = (S.n && S.n.shares) || {};
    // (a collection is its presets: it is taken where presets are)
    return o.kind === "module" ? true : o.kind === "stack" ? !!sh.stacks : !!sh.presets;
  }

  // getHTML: on pung.live, what a signed-in player asks for is taken by their own Pungs (the site's netpublic.js,
  // core's wants.go): the press, and how it stands
  function getHTML(o, big) {
    const G = SRC && SRC.gets;
    if (!G || !G.can(o)) return big ? "" : `<span class="nb-look" aria-hidden="true"></span>`;
    const w = G.state(o.id);
    if (w && w.state === "got") return `<span class="nb-here"${w.with ? ` title="${esc("It came with " + w.with)}"` : w.by ? ` title="${esc("Taken by " + w.by + "; your other Pungs have it from there")}"` : ""}>on your Pungs</span>`;
    if (w && w.why) return `<span class="nb-locked nb-why" title="${esc((w.why_by ? w.why_by + ": " : "") + w.why)}">not yet${big ? ": " + esc(w.why) : ""}</span>`;
    // (an account with no Pung in it yet: the thing is kept, and "on its way" would be to nowhere)
    if (w && G.kept && G.kept()) return `<a class="nb-coming nb-kept" href="deployments.html" title="It is kept for you. Add a Pung to your account, and it arrives there by itself.">kept for you${big ? ": add a Pung to your account and it arrives there" : ""}</a>`;
    if (w) return `<span class="nb-coming">on its way</span>`;
    return `<button type="button" class="btn${big ? " primary" : ""}" data-get="${esc(o.id)}">Get${big ? " it" : ""}</button>`;
  }

  // (the makers' side, and a maker's own page: a thing the signed-in player made is theirs, nothing to get. Their name
  // is their account's alone, the pseudonym too, so the name says it. B.you is set there alone: PungFinder.you)
  const yours = (o) => !!(B.you && o.by === B.you);
  function act(o) {
    if (yours(o)) return `<span class="nb-here nb-yours">yours</span>`;
    if (PUBLIC) return getHTML(o, false);
    if (loadable(o)) return `<button type="button" class="btn primary" data-load="${esc(o.id)}">${loadWord()}</button>`;
    if (TAKES.has(o.id)) return takingHTML(o.id); // (a take running, of any kind: Pung's state, not this page's)
    if (o.kind === "collection" && o.here && o.missing > 0) return `<button type="button" class="btn" data-take="collection/${esc(o.id)}" title="${esc(plural(o.missing, "preset"))} of it could not be had when it was taken">${missingWord(o.missing)}</button>`;
    if (o.here) return `<span class="nb-here">here</span>`;
    if (o.kind === "module") return `<a class="btn" href="#modules/${encodeURIComponent(o.id)}">Install</a>`;
    // out of the network: what it holds is shown all the same, and one press brings this Pung in (presets are the price)
    if (S.n && !S.n.on) return `<button type="button" class="btn" data-switch-on>Switch on to take it in</button>`;
    if (!canTake(o)) return `<span class="nb-locked" title="Sharing is both ways: share yours and you can take others'">share yours</span>`;
    return `<button type="button" class="btn" data-take="${esc(o.kind)}/${esc(o.id)}">${takeWord(o.kind)}</button>`;
  }

  // the network switched on from the finder of a Pung that is out: presets and stacks with it (core's sharingRule),
  // for all of the player's Pungs (netchoice.go); then the list is read again as a member's
  async function switchOn() {
    const v = await post("/api/network/on", { on: true });
    if (v.ok === false) { toast(v.error, true); return; }
    S.n = v; render();
    toast("You are in the network: your presets and stacks are shared, and you can take what others share");
    post("/api/network/now", {}); //nolint
  }

  const takeWord = (kind) => (kind === "collection" ? "Take the collection" : "Take it in");
  const missingWord = (n) => (n === 1 ? "Get the 1 missing" : `Get the ${n} missing`);

  // ---- a collection coming in: its bar (nettake.go) ---------------------------
  // The job runs on the deployment whether or not this page stays open; the
  // page asks how far it is twice a second while one runs, and draws the
  // count where the row's button was.
  const TAKES = new Map(); // collection id -> its job, while it runs
  let takesTimer = null;
  function takingHTML(id) {
    const j = TAKES.get(id) || { state: "fetching" };
    const pct = j.total ? Math.round((100 * j.done) / j.total) : null;
    if (window.PungWait) {
      // a status strip (wait.js): the verb, a meter, the figure; what else there is to say on a line of its own, never
      // strung on with dots (the owner, 2026-12-09)
      const pause = j.state === "waiting" ? Math.max(0, Math.ceil((new Date(j.until) - Date.now()) / 1000)) : 0;
      const fig = j.total ? `${j.done} of ${j.total}` : "";
      const note = j.state === "waiting" ? `A holder asked for a pause: about ${pause} s more`
        : j.missed && j.missed.length ? `${j.missed.length} could not be had` : "";
      return `<span class="nb-taking wt-inline" data-taking="${esc(id)}">${PungWait.strip({ state: "running", verb: "Taking it in", share: pct === null ? null : pct / 100, fig })}${note ? `<span class="wt-note">${esc(note)}</span>` : ""}</span>`;
    }
    let say = j.total ? "" : "Taking it in";
    if (j.state === "waiting") {
      const s = Math.max(0, Math.ceil((new Date(j.until) - Date.now()) / 1000));
      say = `${j.done} of ${j.total}, a holder asks for a pause, ${s} s`;
    } else if (j.total) say = `${j.done} of ${j.total}${j.missed && j.missed.length ? `, ${j.missed.length} not had` : ""}`;
    return `<span class="nb-taking" data-taking="${esc(id)}">
      <span class="progress" role="progressbar" aria-label="Taking the collection in"${pct !== null ? ` aria-valuenow="${pct}" aria-valuemin="0" aria-valuemax="100"` : ""}><i style="width:${pct !== null ? pct : 100}%" class="${pct === null ? "indet" : ""}${j.state === "waiting" ? " paused" : ""}"></i></span>
      <span class="pstate">${esc(say)}</span></span>`;
  }
  async function watchTakes() {
    if (PUBLIC || takesTimer) return;
    const tick = async () => {
      try {
        const v = await api("/api/network/take/progress").catch(() => ({}));
        const running = (v.jobs || []).filter((j) => j.state !== "done" && j.state !== "failed");
        const was = new Set(TAKES.keys());
        TAKES.clear();
        running.forEach((j) => TAKES.set(j.id, j));
        TAKES.forEach((_, id) => document.querySelectorAll(`[data-taking="${CSS.escape(id)}"]`).forEach((el) => (el.outerHTML = takingHTML(id))));
        // a job that ended while this page watched: the row is drawn again
        if ([...was].some((id) => !TAKES.has(id))) { B.pages.clear(); await page(pageOf(B.first), { ask: "0" }); draw(); }
      } catch (e) { /* (a request a reload cut off: the next page asks again) */ }
      takesTimer = TAKES.size ? setTimeout(tick, 500) : null;
    };
    takesTimer = setTimeout(tick, 0);
  }

  // chip: what a thing is, in one word - the leaf of its most specific
  // Sounds tag, which is what a player looks for first (sndtags.go)
  function chip(o) {
    const t = (o.tags || []).filter((x) => /^(Sounds|Drums)\|/.test(x)).sort((a, b) => b.length - a.length)[0]
      || (o.tags || [])[0];
    if (!t) return "";
    const leaf = t.slice(t.lastIndexOf("|") + 1);
    return `<span class="nb-tag" title="${esc(t)}">${esc(leaf)}</span>`;
  }

  // madeWith: a stack that says which sounds it was made with (core: stackplays.go). Shown where the index is
  // asked directly (pung.live's pages): a Pung's own finder asks the members too, who answer no such question.
  const madeWith = (o) => PUBLIC && o && o.kind === "stack" && o.count > 0;
  function showMadeWith(o) {
    B.collection = o.id; B.collName = o.name || "this stack"; B.collStack = true;
    const dlg = $("nb-sheet");
    if (dlg && dlg.open) dlg.close();
    fresh(true);
  }

  function rowHTML(o, i) {
    if (!o) return `<article class="nb-row" data-i="${i}"><span class="nb-kind"> </span><span class="nb-name"><b style="opacity:.35">…</b></span></article>`;
    const key = `${o.kind}/${o.id}`, on = !!PL && PL.key() === key;
    let what = o.kind === "module"
      ? (o.by ? esc(o.by) : "")
      : (o.modules && o.modules.length ? o.modules : [o.module]).filter(Boolean).map((m) => esc(modName(m))).join(", ");
    if (o.kind === "collection" && o.count) what = `${esc(plural(o.count, "preset"))} · ${what}`;
    if (o.kind !== "module" && o.by && !(B.side && B.maker)) what += ` · from ${makerLink(o.by, true)}`; // (narrowed to one maker, the page says whose; the name leads to their page where there is one)
    // (a stack whose maker offers the sounds it was made with: one press shows them, each to hear and to get)
    if (madeWith(o)) what += ` · <button type="button" class="nb-with" data-with>made with ${esc(plural(o.count, "sound"))}${o.by ? " of " + esc(o.by) + "’s" : ""}</button>`;
    const name = o.name || o.id.slice(0, 8), leaf = PL ? PL.leaf(o.tags) : "";
    const first = hearable(o)
      ? `<button type="button" class="nb-pp" data-play aria-label="Hear ${esc(name)}">${on && PL.active() ? PL.PAUSE : PL.PLAY}</button><canvas class="nb-wf" data-wf="${i}" aria-hidden="true"></canvas>`
      : `<span class="nb-kind ${esc(o.kind)}">${esc(KINDS[o.kind] || o.kind)}${o.kind === "preset" ? "<small>no recording yet</small>" : ""}</span>`;
    // what the players said, each in a column of its own (the owner, 2026-12-07: "the terms are all over the place
    // ... we should have columns for that"): the stars and how many voted, how many players have it
    const rate = o.ratings ? `<b>★ ${(o.stars || 0).toFixed(1)}</b><small>${o.ratings}</small>` : "";
    const have = o.kind === "module" ? "" : String(o.offers || 0);
    if (o.flags) what += ` · <span class="nb-flagged" title="Members flagged this">⚑ ${o.flags}</span>`;
    // (a list item, not an option: ARIA makes everything inside an option presentational, so Hear, Take it in and About
    // were one unpressable element for VoiceOver on every Pung and on pung.live; the iPad's sync check found it,
    // 2026-12-20. The row the keys are on is the current one)
    return `<article class="nb-row${i === B.at ? " at" : ""}${on ? " on" : ""}" data-i="${i}" data-id="${esc(key)}" role="listitem"${i === B.at ? ' aria-current="true"' : ""}>
      ${first}
      <span class="nb-name"><b>${cert(o)}${esc(name)}</b><small>${what}</small></span>
      <span class="nb-tagc">${leaf ? `<i style="background:var(${PL.hueVar(o.tags)})"></i>${esc(leaf)}` : ""}</span>
      <span class="nb-rate" title="${o.ratings ? esc(`${(o.stars || 0).toFixed(1)} of 5 from ${plural(o.ratings, "vote")}`) : "not rated yet"}">${rate}</span>
      <span class="nb-have" title="${have ? esc(plural(+have, "player") + (have === "1" ? " has it" : " have it")) : ""}">${have}</span>
      ${act(o)}
      <button type="button" class="nb-more" data-more aria-label="About ${esc(name)}">›</button>
    </article>`;
  }

  // draw: the rows in view, and only those
  function draw() {
    const sc = $("nb-scroll"), box = $("nb-list"), tall = $("nb-tall");
    if (!sc || !box) return;
    // the box is as tall as its rows, up to what the stylesheet allows. A
    // fixed height put one stack in six hundred pixels of empty grey.
    fit(sc);
    const set = (k, n) => {
      const b = document.querySelector(`#net-browser [data-kind="${k}"] i`);
      if (b) b.textContent = n === undefined || n === null ? "" : n.toLocaleString();
    };
    set("module", B.kinds.module); set("preset", B.kinds.preset); set("stack", B.kinds.stack);
    set("collection", B.kinds.collection);
    const word = { preset: "preset", stack: "stack", module: "instrument", collection: "collection" }[B.kind] || "thing";
    $("nb-count").textContent = B.total ? `${B.total.toLocaleString()} ${word}${B.total === 1 ? "" : "s"}` : "nothing to show";
    // (nothing to show: the sentence is the whole list, so the box is as tall as the sentence. Held at 0 px with the
    // rows laid over it, the words were never seen, on any page: found 2026-12-17 with a maker's empty list)
    tall.style.height = B.total ? `${B.total * ROWH}px` : "";
    box.classList.toggle("nb-said", !B.total);
    if (!B.total) {
      box.style.transform = "translateY(0)";
      box.innerHTML = `<p class="note nb-none">${esc(empty())}</p>`;
      foot();
      both();
      certLine();
      return;
    }
    const view = sc.clientHeight || 520;
    const first = Math.max(0, Math.floor(sc.scrollTop / ROWH) - OVER);
    const last = Math.min(B.total - 1, first + Math.ceil(view / ROWH) + 2 * OVER);
    B.first = first;
    box.style.transform = `translateY(${first * ROWH}px)`;
    let html = "";
    const need = new Set();
    for (let i = first; i <= last; i++) {
      const o = rowAt(i);
      if (o === undefined) need.add(pageOf(i));
      html += rowHTML(o, i);
    }
    box.innerHTML = html;
    wireRows();
    waves();
    foot();
    both();
    certLine();
    for (const off of need) fill(off);
  }

  // fit: the list's height, from the rows it has. Read from the stylesheet
  // once (its min and max are the design's), then set per draw.
  let bounds = null;
  function fit(sc) {
    if (!bounds) {
      const cs = getComputedStyle(sc);
      bounds = { min: parseFloat(cs.minHeight) || 132, max: sc.clientHeight || 620 };
      if (bounds.max < bounds.min) bounds.max = bounds.min;
    }
    if (!B.total) {
      // nothing to show: the words are the whole of it. A floor here left an
      // empty grey slab under the sentence.
      sc.style.height = "auto";
      return;
    }
    sc.style.height = Math.max(bounds.min, Math.min(bounds.max, B.total * ROWH + 2)) + "px";
  }

  let filling = new Set();
  async function fill(offset) {
    if (filling.has(offset)) return;
    filling.add(offset);
    await page(offset, { ask: "0" });
    filling.delete(offset);
    draw();
  }

  function empty() {
    if (B.said) return B.said;
    if (!PUBLIC && (!S.n || !S.n.member)) return "This deployment is not a member yet.";
    if (byYou() && !(B.q || B.module || B.tag || B.stars || B.days)) return (B.side && B.side.emptyYou) || "Nothing you made is shared yet.";
    // (what the certified filter holds back is said first: with words typed, "nothing answers that" hid a preset the
    // network held and the finder had counted; the iPad's sync check met it, 2026-12-20)
    if (B.cert && B.rest) return "Nothing certified answers that. There is more that nobody at pung.live has looked at.";
    if (B.q || B.module || B.maker || B.tag || B.stars || B.days) return "Nothing here answers that. Try fewer words, or let go of a filter.";
    if (!PUBLIC && B.plays && B.kind === "preset") return "No presets yet for the instruments installed here. Switch off “only what plays here” to see the rest.";
    if (PUBLIC) return "Nothing here yet. Players publish to the network from their own deployments, and what they offer appears here.";
    return "Nothing has been heard of yet. The members tell each other what they can answer as they meet; a moment after joining, this fills.";
  }

  // both: one line saying what sharing nothing costs, where it costs
  // something - instead of the same words on every row
  function both() {
    const el = $("nb-both");
    if (!el) return;
    if (PUBLIC) { el.hidden = true; return; } // nothing is taken here, so nothing is owed here
    const sh = (S.n && S.n.shares) || {};
    const want = B.kind === "stack" ? "stacks" : B.kind === "preset" || B.kind === "collection" ? "presets" : "";
    const none = !sh.stacks && !sh.presets;
    let msg = "";
    if (B.kind === "module") msg = "";
    else if (want === "presets" && !sh.presets) msg = "presets";
    else if (want === "stacks" && !sh.stacks) msg = "stacks";
    else if (!want && none) msg = "stacks or presets";
    el.hidden = !msg;
    if (msg) {
      el.innerHTML = `You share no ${esc(msg)}, so you can look at every one here and take none.
        <b>It is both ways or neither.</b> <button type="button" id="nb-share">Share mine</button>`;
      const b = $("nb-share");
      if (b) b.onclick = () => {
        const t = document.getElementById(B.kind === "stack" ? "net-stacks" : "net-presets");
        if (t) { t.scrollIntoView({ block: "center", behavior: "smooth" }); t.focus(); }
      };
    }
  }

  // certLine: the one sentence the default filter owes its reader. A filter
  // that is on by default and silent is a filter that lies, so this says
  // what it is keeping out, in numbers, with the press that shows it - and
  // when it is off it says how much of what you see nobody has looked at.
  function certLine() {
    const el = $("nb-cert-line");
    if (!el) return;
    // (narrowed to what one collection holds: the line says so, with the way back to everything)
    if (B.collection) {
      el.hidden = false;
      el.innerHTML = B.collStack
        ? `The sounds <b>${esc(B.collName)}</b> was made with, each to hear and to have by itself. <button type="button" id="nb-coll-all">Show everything</button>`
        : `The presets of <b>${esc(B.collName || "this collection")}</b>, in its own order. <button type="button" id="nb-coll-all">Show everything</button>`;
      $("nb-coll-all").onclick = () => { B.collection = ""; B.collName = ""; B.collStack = false; fresh(true); };
      return;
    }
    if (!B.rest) { el.hidden = true; return; }
    el.hidden = false;
    el.innerHTML = B.cert
      ? `Showing what pung.live has certified. <b>${B.rest.toLocaleString()} more</b>
         ${B.rest === 1 ? "has" : "have"} not been looked at.
         <button type="button" id="nb-cert-all">Show ${B.rest === 1 ? "it" : "them"} too</button>`
      : byYou() ? `Everything you share, certified or not: pung.live has not looked at <b>${B.rest.toLocaleString()}</b> of these yet.
         <button type="button" id="nb-cert-all">Certified only</button>`
      : `Everything the network holds, certified or not: <b>${B.rest.toLocaleString()}</b> of these
         ${B.rest === 1 ? "has" : "have"} not been looked at by anybody at pung.live.
         <button type="button" id="nb-cert-all">Certified only</button>`;
    const b = $("nb-cert-all");
    if (b) b.onclick = () => {
      B.cert = !B.cert;
      const sw = $("nb-cert");
      if (sw) sw.checked = B.cert;
      fresh(true);
    };
  }

  function foot() {
    const parts = [];
    if (PUBLIC) {
      if (B.total) parts.push(`${B.total.toLocaleString()} of what the network holds`);
      parts.push("pung.live's own index of what members offer, whether they are online now or not");
      parts.push("Get puts a thing on every Pung you are signed in on");
      $("nb-foot").textContent = parts.join(" · ");
      return;
    }
    if (B.asked) parts.push(`${B.answered} of ${B.asked} member${B.asked === 1 ? "" : "s"} answered`);
    const mem = ((S.n || {}).index || {}).members;
    if (mem) parts.push(`${mem} member${mem === 1 ? "" : "s"} known`);
    const seen = ((S.n || {}).index || {}).seen;
    if (seen) parts.push(`${seen.toLocaleString()} things remembered here`);
    parts.push("what you see is what the members you asked answered, not a central catalogue");
    $("nb-foot").textContent = parts.join(" · ");
  }

  // rail: the facets. Their counts are of everything that passes the other
  // filters, so a count never promises an empty list.
  function rail() {
    const mods = $("nb-mods"), makers = $("nb-makers"), tags = $("nb-tags");
    if (!mods) return;
    tags.innerHTML = B.tags.slice(0, 40).map((m) => `<li><button type="button" data-tag="${esc(m.id)}" aria-pressed="${B.tag === m.id}">
      ${PL ? `<i class="hue" style="background:var(${PL.hueVar([m.id])})"></i>` : ""}<span>${esc(m.name)}</span><span class="n">${m.count}</span></button></li>`).join("")
      || `<li><span class="n" style="padding:4px 6px">nothing tagged yet</span></li>`;
    tags.querySelectorAll("[data-tag]").forEach((b) => (b.onclick = () => {
      B.tag = B.tag === b.dataset.tag ? "" : b.dataset.tag;
      fresh(true);
    }));
    const q = B.mq.toLowerCase();
    const list = B.mods.filter((m) => !q || m.name.toLowerCase().includes(q) || m.id.includes(q));
    mods.innerHTML = list.slice(0, 200).map((m) => `<li><button type="button" data-mod="${esc(m.id)}" aria-pressed="${B.module === m.id}">
      <span class="dot${m.here ? "" : " no"}" title="${m.here ? "installed here" : "not installed here"}"></span>
      <span>${esc(m.name)}</span><span class="n">${m.count}</span></button></li>`).join("")
      || `<li><span class="n" style="padding:4px 6px">nothing to narrow by</span></li>`;
    // on the makers' side the list is headed by the player themselves and by everybody (the owner, 2026-12-17:
    // "a switch in made by you to show all makers"): one control for mine, everyone's and one maker's
    const others = B.side && B.you ? B.makers.filter((m) => m.id !== B.you) : B.makers;
    const mine = B.makers.find((m) => m.id === B.you);
    const youN = mine ? mine.count : byYou() ? B.total : "";
    const head = !B.side ? "" : (B.you ? `<li class="nb-you"><button type="button" data-maker="${esc(B.you)}" aria-pressed="${byYou()}">
      <span>You <small>${esc(B.you)}</small></span><span class="n">${youN === "" ? "" : youN}</span></button></li>` : "")
      + `<li class="nb-all"><button type="button" data-maker="" aria-pressed="${!B.maker}"><span>All makers</span><span class="n"></span></button></li>`;
    makers.innerHTML = head + (others.slice(0, 24).map((m) => `<li><button type="button" data-maker="${esc(m.id)}" aria-pressed="${B.maker === m.id}">
      <span>${esc(m.name)}</span><span class="n">${m.count}</span></button></li>`).join("")
      || (B.side ? "" : `<li><span class="n" style="padding:4px 6px">nobody yet</span></li>`));
    mods.querySelectorAll("[data-mod]").forEach((b) => (b.onclick = () => {
      B.module = B.module === b.dataset.mod ? "" : b.dataset.mod;
      fresh(true);
    }));
    makers.querySelectorAll("[data-maker]").forEach((b) => (b.onclick = () => {
      // (the makers' side: a press chooses, as a switch does; elsewhere a second press lets go)
      B.maker = B.side ? b.dataset.maker : B.maker === b.dataset.maker ? "" : b.dataset.maker;
      fresh(false);
      if (B.side && B.side.changed) B.side.changed(B.maker);
    }));
  }

  function wireRows() {
    document.querySelectorAll("#nb-list .nb-row").forEach((el) => {
      el.onclick = (e) => {
        const i = +el.dataset.i, o = rowAt(i);
        if (!o) return;
        if (e.target.closest("[data-with]")) { showMadeWith(o); return; }
        if (e.target.closest("[data-more]")) { sheet(o); return; }
        if (e.target.closest("button, a") && !e.target.closest("[data-play]")) return;
        if (hearable(o)) { B.at = i; hear(o, i); } else sheet(o);
      };
    });
    document.querySelectorAll("#nb-list [data-get]").forEach((b) => (b.onclick = (e) => {
      e.stopPropagation();
      const o = rowAt(+b.closest(".nb-row").dataset.i);
      if (o && SRC && SRC.gets) { b.disabled = true; SRC.gets.get(o).finally(() => { b.disabled = false; }); }
    }));
    document.querySelectorAll("#nb-list .nb-kept").forEach((a) => (a.onclick = (e) => e.stopPropagation())); // (its own way: to Deployments)
    document.querySelectorAll("#nb-list [data-take]").forEach((b) => (b.onclick = (e) => { e.stopPropagation(); take(b, b.dataset.take); }));
    document.querySelectorAll("#nb-list [data-switch-on]").forEach((b) => (b.onclick = (e) => { e.stopPropagation(); switchOn(); }));
    document.querySelectorAll("#nb-list [data-load]").forEach((b) => (b.onclick = (e) => {
      e.stopPropagation();
      const o = rowAt(+b.closest(".nb-row").dataset.i);
      if (o) loadIt(b, o);
    }));
  }

  async function take(b, what) {
    const [kind, id] = what.split("/");
    // its status where the button was, for as long as it comes in: drawn from Pung's own state (a job it runs to its end
    // whatever this page does), so neither the page's refresh nor a reload turns it back into a button meanwhile
    TAKES.set(id, { id, state: kind === "collection" ? "fetching" : "taking", single: kind !== "collection" });
    if (b) b.outerHTML = takingHTML(id);
    watchTakes();
    const v = await post("/api/network/take", { kind, id });
    if (v.ok === false) {
      toast(v.error, true);
      TAKES.delete(id);
      if (b && b.isConnected) { b.disabled = false; b.textContent = takeWord(kind); }
      B.pages.clear(); await page(pageOf(B.first), { ask: "0" }); draw();
      return;
    }
    const missed = v.missed || [];
    const few = missed.length > 5 ? `${missed.slice(0, 5).join(", ")} and ${missed.length - 5} more` : missed.join(", ");
    toast(kind === "collection"
      ? (missed.length
        ? `“${v.name}”: ${v.done} of ${v.total} presets are here; ${plural(missed.length, "preset")} could not be had (${few}). “${missingWord(missed.length)}” brings them when a holder can give them.`
        : `“${v.name}” is among your collections, all ${plural(v.total || 0, "preset")} of it`)
      : `Taken in as “${v.name}”`, missed.length > 0);
    await read();
    B.pages.clear();
    await page(pageOf(B.first), { ask: "0" });
    draw();
  }

  async function rate(what, n) {
    const [kind, id] = what.split("/");
    const o = rowAt(B.at) || {};
    const v = await post("/api/network/rate", { kind, object: id, stars: n, name: o.id === id ? o.name : "" });
    if (v.ok === false) { toast(v.error, true); return; }
    B.pages.clear();
    await page(pageOf(B.first), { ask: "0" });
    draw();
    if ($("nb-sheet").open) {
      const cur = rowAt(B.at);
      if (cur && cur.kind === kind && cur.id === id) sheet(cur);
    }
  }

  // ---- a thing's own page ----------------------------------------------------
  function sheet(o) {
    const dlg = $("nb-sheet"), body = $("nb-sheet-body");
    const mods = (o.modules && o.modules.length ? o.modules : [o.module]).filter(Boolean);
    const cls = o.kind === "module" ? "" : o.kind; // its own page wears its row's colour (app.css)
    const names = mods.map(modName);               // (an instrument by its name: the index knows it by its id alone)
    const hears = hearable(o), leaf = (PL && PL.leaf(o.tags)) || "";
    // a preset's own page opens on its sound: the waveform in the colour of what it is, and the press that plays it
    const stage = o.kind !== "preset" ? "" : hears
      ? `<div class="nb-sheet-stage lx-stage"><button type="button" class="nb-sheet-play nb-play-big" data-play aria-label="Hear it" title="Hear it">${PL.PLAY}</button>
          <canvas class="nb-sheet-wf" aria-hidden="true"></canvas><span class="nb-sheet-len">${esc(leaf || "Hear it")}</span></div>`
      : `<div class="nb-sheet-stage lx-stage mute"><span class="nb-sheet-none">No recording of it yet. Its sharer's Pung makes one when it is idle.</span></div>`;
    // a stack's own page opens on what it holds: its tracks where this page knows them (pung.live's stack in the
    // spotlight, drawn by the site's build), else its instruments by name
    const spot = o.kind === "stack" ? document.getElementById("pub-stack-spot") : null;
    const lines = spot && spot.dataset.name === o.name && spot.querySelector(".lx-lines");
    const holds = o.kind !== "stack" || !names.length ? ""
      : lines ? `<div class="nb-sheet-lines lx-stage">${lines.outerHTML}</div>`
      : `<div class="nb-sheet-devs lx-stage">${names.map((n) => `<span class="nb-sheet-dev"><b>${esc(n)}</b></span>`).join('<i></i>')}</div>`;
    // who made what it is built from, or the instrument it is a sound of (credits.js; a press says everybody)
    const C = window.PungCredits, made = !C || !mods.length ? "" : o.kind === "module" ? `<p class="cr-under">${C.of(mods[0])}</p>`
      : `<ul class="lx-made" aria-label="Who made its instruments">${mods.map((id, i) => `<li><b>${esc(names[i])}</b>${C.of(id)}</li>`).join("")}</ul>`;
    body.innerHTML = `
      <header class="sheet-head ${cls}">
        <p class="kind"><span>${esc(KINDS[o.kind] || o.kind)}</span>${o.here ? '<span class="nb-here">here</span>' : ""}${o.flags ? `<span class="nb-flagged">⚑ ${o.flags} flagged</span>` : ""}</p>
        <h2 id="nb-sheet-title">${esc(o.name || o.id.slice(0, 8))}</h2>
        <p class="by">${[o.by ? "from " + makerLink(o.by) : "", o.kind === "preset" && names[0] ? "for " + esc(names[0]) : ""].filter(Boolean).join(" · ")}</p>
      </header>
      ${stage}${holds}
      ${made}
      <div class="nb-sheet-facts">
        <div><dt>Certified</dt><dd>${o.certified
          ? `By pung.live${o.certified_at ? `<small>${esc(String(o.certified_at).slice(0, 10))}</small>` : ""}`
          : "Not yet"}</dd></div>
        ${o.kind === "module" ? "" : `<div><dt>Held by</dt><dd>${o.offers || 0} member${o.offers === 1 ? "" : "s"}</dd></div>`}
        ${o.kind === "collection" && o.count ? `<div><dt>Presets</dt><dd>${o.count}</dd></div>` : ""}
        ${madeWith(o) ? `<div><dt>Made with</dt><dd><button type="button" class="nb-with" data-sheet-with>${esc(plural(o.count, "sound"))}${o.by ? " of " + esc(o.by) + "’s" : ""}</button></dd></div>` : ""}
        ${names.length && !holds ? `<div><dt>${o.kind === "preset" ? "For" : "Instruments"}</dt><dd>${names.map(esc).join(", ")}</dd></div>` : ""}
        ${holds ? `<div><dt>Instruments</dt><dd>${names.length}</dd></div>` : ""}
        ${o.size ? `<div><dt>Size</dt><dd>${esc(bytes(o.size))}</dd></div>` : ""}
        ${o.made ? `<div><dt>Made</dt><dd>${esc(ago(o.made))}</dd></div>` : ""}
      </div>
      ${!(o.why || []).length && (o.tags || []).length ? `<p class="kicker">What it is</p>
      <p class="nb-plaintags">${o.tags.slice(0, 12).map((t) => `<span class="nb-tag">${esc(t.slice(t.lastIndexOf("|") + 1))}</span>`).join("")}</p>
      <p class="note">Tags are Live's own, so they mean the same here, in Live's browser and on the Push.</p>` : ""}
      ${(o.why || []).length ? `<p class="kicker">What it is</p>
      <ul class="nb-why">${o.why.map((t) => `<li><span class="t">${esc(t.tag.slice(t.tag.lastIndexOf("|") + 1))}</span>
        <span class="g">${esc(t.tag.split("|")[0])}</span><span class="w">${esc(t.why || "")}</span></li>`).join("")}</ul>
      <p class="note">Tags are Live's own, so they mean the same here, in Live's browser and on the Push. A tag its maker gave it is their word; the others are worked out from the name and the instrument, and say so.</p>` : ""}
      <p class="kicker">${PUBLIC ? "What the players say" : "Your vote"}</p>
      <p class="nb-sheet-rate">${stars(o, true)}<span>${o.ratings ? `${(o.stars || 0).toFixed(1)} of 5, ${o.ratings} vote${o.ratings === 1 ? "" : "s"}` : "not rated yet"}</span></p>
      <p class="note">${PUBLIC
        ? "One account, one vote. The stars are cast on the players' own deployments and travel the network signed; this page only reads them."
        : "One account, one vote. Your stars travel the network signed with your deployment's own key, and the order everyone sees is worked out on their own machine from what they have heard."}</p>
      <div class="sheet-actions">
        ${stage ? "" : playBig(o)}
        ${PUBLIC
          ? (SRC && SRC.gets && SRC.gets.can(o)
            ? `${getHTML(o, true)}<span class="note nb-where">It arrives on your Pungs by itself: nothing to download, nothing to find again there.</span>`
            : `<p class="note nb-where">This page shows what the network holds. ${o.kind === "module"
              ? `Install it on one of your deployments, on its own page.`
              : `Take it in on the deployment that is to hold it, on its own page.`}</p>`)
          : `${loadable(o) ? `<button type="button" class="btn primary" data-sheet-load>${loadWord()}</button>` : ""}${o.kind === "collection" && o.here && o.missing > 0
          ? `<button type="button" class="btn primary" data-sheet-take="collection/${esc(o.id)}">${missingWord(o.missing)}</button><span class="note">${esc(plural(o.missing, "preset"))} of it could not be had when it was taken.</span>`
          : o.here ? '<span class="nb-here">in your library</span>'
          : loadable(o) ? ""
          : o.kind === "module" ? `<a class="btn primary" href="#modules/${encodeURIComponent(o.id)}">Install it</a>`
          : S.n && !S.n.on ? `<button type="button" class="btn primary" data-switch-on>Switch on to take it in</button>`
          : canTake(o) ? `<button type="button" class="btn primary" data-sheet-take="${esc(o.kind)}/${esc(o.id)}">${takeWord(o.kind)}</button>`
          : `<span class="nb-locked">Share your ${o.kind === "stack" ? "stacks" : "presets"} and you can take others'</span>`}
        ${o.kind === "collection" && !o.here && canTake(o) ? `<span class="note">Its presets come in, and the collection stands among yours with its maker's name.</span>` : ""}
        <span class="grow"></span>
        <button type="button" class="btn" data-sheet-flag="${esc(o.kind)}/${esc(o.id)}">Report it</button>`}
      </div>`;
    body.querySelectorAll(".nb-stars [data-rate]").forEach((b) => (b.onclick = () => rate(`${o.kind}/${o.id}`, +b.dataset.rate)));
    const pb = body.querySelector("[data-play]");
    if (pb) pb.onclick = () => { hear(o); dlg.close(); };
    const wf = body.querySelector(".nb-sheet-wf");
    const drawWf = () => { if (wf && PL) { const c = PL.css(PL.hueVar(o.tags)) || "#8b929b"; PL.wave(wf, o.wave || "", 1, c, c); } };
    const ld = body.querySelector("[data-sheet-load]");
    if (ld) ld.onclick = async () => { await loadIt(ld, o); dlg.close(); };
    const gt = body.querySelector("[data-get]");
    if (gt) gt.onclick = async () => { gt.disabled = true; await SRC.gets.get(o); if (dlg.open) sheet(o); };
    const so = body.querySelector("[data-switch-on]");
    if (so) so.onclick = async () => { await switchOn(); dlg.close(); };
    const t = body.querySelector("[data-sheet-take]");
    if (t) t.onclick = async () => { await take(t, t.dataset.sheetTake); dlg.close(); };
    const mw = body.querySelector("[data-sheet-with]");
    if (mw) mw.onclick = () => showMadeWith(o);
    if (body.querySelector("[data-sheet-flag]")) body.querySelector("[data-sheet-flag]").onclick = async () => {
      if (!(await ask("Say this should not be in the network? Every member hears it, with your account behind it.", "Report it", true))) return;
      const v = await post("/api/network/flag", { kind: o.kind, object: o.id, why: "wrong" });
      if (v.ok === false) { toast(v.error, true); return; }
      toast("Reported. Every member hears it.");
      dlg.close();
      B.pages.clear();
      await page(pageOf(B.first), { ask: "0" });
      draw();
    };
    if (!dlg.open) dlg.showModal();
    drawWf(); // (once it is shown: a canvas in a closed dialog has no size)
  }

  // ---- the bar, the rail and the keys ----------------------------------------
  function wireBar() {
    const q = $("nb-q");
    let t = 0;
    q.oninput = () => { clearTimeout(t); t = setTimeout(() => { B.q = q.value.trim(); fresh(!!B.q); }, 220); };
    const mq = $("nb-mq");
    mq.oninput = () => { B.mq = mq.value.trim(); rail(); };
    document.querySelectorAll("#net-browser [data-kind]").forEach((b) => (b.onclick = () => {
      B.kind = b.dataset.kind;
      document.querySelectorAll("#net-browser [data-kind]").forEach((x) => x.setAttribute("aria-pressed", String(x === b)));
      fresh(true);
    }));
    document.querySelectorAll("#net-browser [data-sort]").forEach((b) => (b.onclick = () => {
      B.sort = b.dataset.sort;
      document.querySelectorAll("#net-browser [data-sort]").forEach((x) => x.setAttribute("aria-pressed", String(x === b)));
      fresh(false);
    }));
    if ($("nb-cert")) $("nb-cert").onchange = (e) => { B.cert = e.target.checked; fresh(true); };
    if ($("nb-plays")) $("nb-plays").onchange = (e) => { B.plays = e.target.checked; fresh(false); };
    if ($("nb-stars")) $("nb-stars").onchange = (e) => { B.stars = e.target.checked ? 4 : 0; fresh(false); };
    if ($("nb-new")) $("nb-new").onchange = (e) => { B.days = e.target.checked ? 7 : 0; fresh(false); };
    const sc = $("nb-scroll");
    let raf = 0;
    sc.onscroll = () => { if (!raf) raf = requestAnimationFrame(() => { raf = 0; draw(); }); };
    sc.onkeydown = (e) => {
      if (e.key !== "ArrowDown" && e.key !== "ArrowUp" && e.key !== "Enter") return;
      e.preventDefault();
      if (e.key === "Enter") { const o = rowAt(B.at); if (o) sheet(o); return; }
      B.at = Math.max(0, Math.min(B.total - 1, (B.at < 0 ? -1 : B.at) + (e.key === "ArrowDown" ? 1 : -1)));
      const top = B.at * ROWH, bot = top + ROWH;
      if (top < sc.scrollTop) sc.scrollTop = top;
      else if (bot > sc.scrollTop + sc.clientHeight) sc.scrollTop = bot - sc.clientHeight;
      draw();
      // where the hand rests is heard, as in the Push's own browser (150 ms: a run through the list plays nothing)
      clearTimeout(restT);
      const at = B.at;
      restT = setTimeout(() => { const o = rowAt(at); if (at === B.at && hearable(o) && PL.key() !== `preset/${o.id}`) hear(o, at); }, 150);
    };
  }
  let restT = 0;
  let wired = false;
  function wireBarOnce() {
    if (wired || !$("nb-q")) return;
    wired = true;
    wireBar();
    if (PUBLIC && SRC && SRC.gets) SRC.gets.on(() => draw()); // (what was asked for here, as it comes to stand: getHTML)
    if (MOVE) { slotsDraw(); slotsRead(); }
    const close = $("nb-sheet-close");
    if (close) close.onclick = () => $("nb-sheet").close();
  }

  // makerLink: a maker's name, leading to their page where the page that shows it knows of one (pung.live's
  // pages say where in data-makers; a deployment's own page has no such page and shows the name alone)
  // plain: in a row's second line, where the thing's own name is the row's one bold word (and is read as such)
  function makerLink(by, plain) {
    const at = document.body && document.body.dataset.makers;
    const name = plain ? esc(by) : `<b>${esc(by)}</b>`;
    return at ? `<a class="maker" href="${esc(at + encodeURIComponent(by))}">${name}</a>` : name;
  }

  // PungFinder: the finder, mounted in a section's Global half with its kind
  // fixed by that section (scopes.js). The Network section no longer browses:
  // the things are where the things are.
  window.PungFinder = {
    // narrow: the finder narrowed to one maker's sounds and, where asked, the first of them heard (pung.live's
    // spotlight on a maker: site/netpublic.js)
    // all: everything that maker offers, certified or not (a maker's own page on pung.live: site/maker.js);
    // still: the page stays where it is (the finder is what the page is, not something to be led to)
    // collection, name: the presets one collection holds, in its order (a maker's page: site/maker.js)
    async narrow(by) {
      B.maker = (by && by.maker) || ""; B.tag = ""; B.q = (by && by.q) || ""; // (q: one thing by its name: the stack in the spotlight)
      B.collection = (by && by.collection) || ""; B.collName = (by && by.name) || ""; B.collStack = false;
      if (by && by.all) {
        B.cert = false;
        const sw = $("nb-cert");
        if (sw) sw.checked = false;
      }
      const q = $("nb-q");
      if (q) q.value = B.q;
      await fresh(true);
      const sc = $("nb-scroll");
      if (sc && !(by && by.still)) sc.scrollIntoView({ block: "center", behavior: "smooth" });
      const o = rowAt(0);
      if (by && by.play && hearable(o)) { B.at = 0; draw(); hear(o, 0); }
    },
    // presetCounts: how many certified presets the network has for each instrument (the Instruments page says so
    // on a card and offers to play them)
    async presetCounts() {
      if (!PUBLIC && !S.n) await read();
      if (!PUBLIC && !(S.n && S.n.member)) return {};
      const v = await SRC.find("kind=preset&certified=1&sort=rank&offset=0&limit=1" + (PUBLIC ? "" : "&ask=0"));
      const out = {};
      ((v && v.modules) || []).forEach((x) => (out[x.id] = x.count));
      return out;
    },
    // hearModule: the network's presets for one instrument, played through the dock, best first
    async hearModule(id, name) {
      if (!PL) return 0;
      if (!PUBLIC && !S.n) await read();
      const v = await SRC.find(`kind=preset&module=${encodeURIComponent(id)}&certified=1&sort=rank&offset=0&limit=60` + (PUBLIC ? "" : "&ask=0"));
      if (name && !(B.mods || []).some((x) => x.id === id)) B.mods = (B.mods || []).concat([{ id, name, count: 0 }]);
      // what opens an instrument is a sound that carries on any speaker: keys, a pad or a lead before a rhythm, and
      // a bass last (a bass alone, on a tablet's speakers, was the first thing heard of Vivace: the owner, 2026-12-07,
      // "the hear it sound for vivace is ugly"). Within each, the order the players' stars give.
      const FIRST = ["--t-keys", "--t-pad", "--t-lead", "--t-rhy", "--t-perc", "--t-none", "--t-bass"];
      const place = (o) => { const i = FIRST.indexOf(PL.hueVar(o.tags || [])); return i < 0 ? FIRST.length : i; };
      const rows = ((v && v.objects) || []).filter(hearable).map((o, i) => [place(o), i, o]).sort((a, b) => a[0] - b[0] || a[1] - b[1]).map((x) => x[2]);
      if (!rows.length) { toast(`No presets for ${name || id} can be heard yet`, true); return 0; }
      const devs = await devicesHere();
      const q = rows.map((o) => itemOf(o, devs));
      PL.play(q[0], q);
      return q.length;
    },
    // side: the makers' side of pung.live (site/makers.js): { you: the name the signed-in player shares under,
    // by: the maker to begin with ("" for all),
    // changed(maker): told when the player chooses another, emptyYou: what an empty list of their own says }.
    // Everything is shown, certified or not: a maker looks at their own work, and at others', as it stands.
    mount(kind, side) {
      wireBarOnce();
      if (PUBLIC) B.plays = false; // nothing plays "here": there is no deployment
      B.kind = kind || "all";
      B.module = B.maker = B.tag = "";
      B.side = side || null;
      if (B.side) {
        B.maker = B.side.by || "";
        B.you = B.side.you || "";
        B.cert = false;
        const sw = $("nb-cert");
        if (sw) sw.checked = false;
      }
      B.q = "";
      const q = $("nb-q");
      if (q) q.value = "";
      // Presets' Global half has collections beside the presets, a switch
      // between the two; elsewhere the section fixes the kind (pung.live's
      // index holds no collections, so its pages keep theirs fixed)
      const pair = kind === "preset" && !PUBLIC;
      const kinds = document.querySelector("#net-browser .nb-kinds");
      if (kinds) {
        kinds.hidden = !!kind && !pair;
        kinds.querySelectorAll("[data-kind]").forEach((x) => {
          x.hidden = pair ? x.dataset.kind !== "preset" && x.dataset.kind !== "collection" : x.dataset.kind === "collection" && PUBLIC;
          x.setAttribute("aria-pressed", String(x.dataset.kind === B.kind));
        });
      }
      const head = document.querySelector("#net-browser .nb-head");
      if (head) head.hidden = !!kind;
      B.pages.clear();
      fresh(true);
    },
    // you: the name the signed-in player shares under ("" when nobody is signed in); by: choose a maker ("" for
    // all of them), as a press in the list does. Both for the makers' side (site/makers.js).
    you(name, choose) {
      B.you = name || "";
      if (choose !== undefined) B.maker = choose;
      fresh(true);
    },
    by(maker) {
      if (B.maker === (maker || "")) return;
      B.maker = maker || "";
      fresh(true);
    },
    maker: () => B.maker,
  };

  // browse: called when the panel was read. The finder asks for itself.
  async function browse(force) {
    const n = S.n;
    if (!n || !n.member) return;
    if (force || !B.pages.size) { await fresh(true); return; }
    const gen = (n.index || {}).gen;
    if (gen !== B.gen) {
      B.pages.clear();
      await page(pageOf(B.first), { ask: "0" });
      rail();
    }
    draw();
  }

  function reach(n) {
    if (!n.listens) return "This deployment does not listen for members: it calls them, takes what it wants, and gives nothing back.";
    if (n.public) return `Members reach it at <code>${esc(n.public)}</code>${n.mapped && n.mapped.indexOf("no:") !== 0 ? ` (${esc(n.mapped.split(" ")[0])})` : ""}.`;
    if (n.mapped && n.mapped.indexOf("no:") === 0) {
      // the router's answer after the colon only where it says more than "no"
      const why = n.mapped.slice(4);
      return `Your router gave no port${/did not offer a port/.test(why) ? "" : `: ${esc(why)}`}. This deployment still takes what it wants; to give back, allow UPnP on the router, or forward port ${n.port}.`;
    }
    return `Listening on port ${n.port}. The address the world sees is learned from the directory.`;
  }

  function wire() {
    const nick = $("net-nick");
    if (nick) {
      // The name is the account's, one for all of the player's Pungs and nobody else's: pung.live says whether
      // it is free, and this Pung asks it at the press (a second or two: the field waits, and says so).
      const save = async () => {
        nick.disabled = true; nick.setAttribute("aria-busy", "true");
        let v;
        try { v = await post("/api/network/nick", { nick: nick.value }); } finally { nick.disabled = false; nick.removeAttribute("aria-busy"); }
        if (v.ok === false) return;
        S.n = v;
        nick.value = v.nick || ""; // (the name this Pung has now: the one asked for, or the account's where that was not free)
        if (v.nick_error) toast(v.nick_error, true);
        else if (v.nick) toast("You are called " + v.nick + " in the network, on every Pung of yours");
        else toast(v.shown ? "You have no name of your own now: other players see you as " + v.shown : "You have no name in the network now");
      };
      nick.onchange = save;
      nick.onkeydown = (e) => { if (e.key === "Enter") { e.preventDefault(); nick.blur(); } };
    }
    // a switch is on only while something under it is, and presets are the network's price (the owner, 2026-12-20;
    // core's sharingRule decides it for every page)
    const shares = async (e) => {
      const p = $("net-presets").checked, st = $("net-stacks").checked;
      // presets unticked while in: the Pung leaves (presets are the price of the network), so it is asked
      if (!p && S.n && S.n.on && e && e.target && e.target.id === "net-presets" && !(await ask("Without your presets this Pung leaves the network. Leave?", "Leave", true))) {
        e.target.checked = true;
        return;
      }
      const v = await post("/api/network/shares", { stacks: st, presets: p });
      if (v.ok === false) { toast(v.error, true); return; }
      S.n = v; render();
    };
    if ($("net-stacks")) $("net-stacks").onchange = shares;
    if ($("net-presets")) $("net-presets").onchange = shares;
    if ($("net-seed")) $("net-seed").onchange = async (e) => {
      if (e.target.checked && !(await ask("Download every instrument of the catalog onto this deployment and keep them, so that any player can get any of them here? It uses the disk it needs.", "Seed"))) {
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

  // "what the network holds is in Modules, Stacks and Presets": those links
  // switch the section rather than reloading the page
  document.querySelectorAll("#net-section [data-goto]").forEach((a) => (a.onclick = (e) => {
    e.preventDefault();
    const b = document.querySelector(`.views button[data-view="${a.dataset.goto}"]`);
    if (b) b.click();
  }));

  if ($("net-on")) $("net-on").onchange = async (e) => {
    if (!e.target.checked && !(await ask("Leave the network? What you have stays; nothing more comes or goes.", "Leave", true))) {
      e.target.checked = true; return;
    }
    let v = await post("/api/network/on", { on: e.target.checked });
    if (v.ok === false) { toast(v.error, true); e.target.checked = !e.target.checked; return; }
    // on: presets and stacks come on with it (the owner, 2026-12-01: "auto selected - user can uncheck them"); core
    // does it (sharingRule), for every page and every deployment
    S.n = v; render();
    if (e.target.checked) post("/api/network/now", {}); //nolint
  };

  // the page reads often while something is on its way, and slowly otherwise
  async function loop() {
    for (;;) {
      const view = document.body.dataset.view;
      const here = view === "setup" || document.querySelector(".view .global:not([hidden]) #net-browser");
      const busy = S.n && ((S.n.wanted || 0) > 0 || (S.n.incoming || []).length > 0);
      if (here || !S.tried) await read();
      await new Promise((r) => setTimeout(r, here ? (busy ? 3000 : 8000) : 60000));
    }
  }
  window.addEventListener("pung:view", (e) => { if (e.detail && e.detail.view === "setup") read(); });
  // On pung.live there is no deployment to read, no switch to show and
  // nothing to poll: the finder is mounted by the page and that is all.
  if (!PUBLIC) loop();
})();
