// places.js: the place switcher. One control, in the same place on pung.live and on every deployment's own
// page: it names where you are (pung.live, or the deployment by its name with its state) and opens the list
// of where you can go: pung.live, and every deployment this browser knows. One press switches, in the same
// tab, to where the visitor last was there.
//
// The same file serves both: Pung has it built in (its own page: <div data-places="deployment">), and
// pung.live's build copies it (site/build.py: <div data-places="site" data-here="<page>" data-up="<to the
// site's root>">). It brings its own styles, in the colours of whichever stylesheet the page has.
//
// What each side knows:
//   pung.live      the visitor's deployments, kept in their browser by pushlink.js ("pung.devices"); where
//                  pushlink.js runs (Modules, Stacks, Deployments) also which of them answer.
//   a deployment   itself, and pung.live. Its siblings only once pung.live has handed them over: switching to
//                  a deployment carries the list along (?places=…), and its page keeps it ("pung.places").
//                  A list from a link is taken for names and home-network addresses, nothing else.
//   signed in      on pung.live, also every deployment of the player's account (account.js), wherever it was
//                  connected. A computer's page (a Mac's, a PC's) opens on the home network only to a browser
//                  pung.live vouches for: the switch asks the account for a ticket and goes with it (core:
//                  pagehome.go). From a deployment's page the way to another computer is through pung.live.
(function () {
  "use strict";
  const box = document.querySelector("[data-places]");
  if (!box) return;
  const SITE = "https://pung.live/";
  const onSite = box.dataset.places === "site";
  // every kind a Pung says it runs on (deployment.go: TestEveryKindIsNamedOnThePage). A kind this page does
  // not know (a newer Pung's, or one pung.live knows of) is never taken for a Push: it keeps its own word, and
  // is called what pung.live handed over with it ("label"), or a "deployment".
  const KINDS = { push: { label: "Ableton Push 3", short: "Push", port: "7720" }, mac: { label: "Mac", short: "Mac", port: "7720", ticket: true },
    pc: { label: "PC", short: "PC", port: "7720", ticket: true }, move: { label: "Ableton Move", short: "Move", port: "7720" } };
  // a computer's page, from another machine: only with pung.live's ticket (on the computer itself: as it is)
  const loop = (a) => /^(127\.|localhost|\[::1\])/i.test(String(a || ""));
  const ticketed = (d) => !!(KINDS[d.kind] && KINDS[d.kind].ticket) && !loop(d.addr);
  const kindOf = (k) => (/^[a-z]{1,16}$/.test(k || "") ? k : "push");
  const kindInfo = (d) => KINDS[d.kind] || { label: d.label || "Deployment", short: d.label || "deployment", port: "7720" };
  // HERE: what this page's own Pung runs on (a deployment's page says so: web.go)
  const HERE = onSite ? "push" : kindOf(document.documentElement.dataset.kind);
  const HEREINFO = kindInfo({ kind: HERE });
  const esc = (s) => String(s ?? "").replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
  const PP = window.PungPush || null;

  // ---- addresses ---------------------------------------------------------------------------------------
  // a deployment with a certificate has a name under one of these and answers there over https (secure.go)
  const SECURE = ["d.pung.live"];
  const secure = (host) => SECURE.some((s) => String(host).toLowerCase().endsWith("." + s));
  // a name or an address on a home network, with or without a port: what a deployment's address may be
  function home(a) {
    a = String(a || "");
    if (!/^(\[[0-9a-f:]+\]|[a-z0-9.-]+)(:\d{2,5})?$/i.test(a) || a.length > 80) return false;
    const host = a.replace(/:\d+$/, "");
    return /^\[/.test(host) || /\.local$/i.test(host) || /^(10\.|192\.168\.|169\.254\.|127\.|172\.(1[6-9]|2\d|3[01])\.)/.test(host) || !host.includes(".") || secure(host);
  }
  function baseOf(d) {
    const a = d.addr, port = kindInfo(d).port;
    const m = /^\[([^\]]+)\](?::(\d+))?$/.exec(a) || (/^[^:]+:(\d+)$/.test(a) ? [a, a.replace(/:\d+$/, ""), a.split(":").pop()] : null);
    const host = m ? m[1] : a, tls = secure(host), p = (m && m[2]) || (tls ? String(+port + 1) : port);
    return `${tls ? "https" : "http"}://${host.includes(":") ? "[" + host + "]" : host}:${p}`;
  }
  const enc = (o) => btoa(unescape(encodeURIComponent(JSON.stringify(o)))).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
  const dec = (s) => JSON.parse(decodeURIComponent(escape(atob(String(s).replace(/-/g, "+").replace(/_/g, "/")))));
  // only what a list may hold: an id, a name, a kind this page knows, a home-network address
  function clean(list) {
    const out = [];
    for (const d of Array.isArray(list) ? list.slice(0, 64) : []) {
      if (!d || !home(d.addr)) continue;
      out.push({ id: String(d.id || d.addr).slice(0, 72), name: String(d.name || "").slice(0, 60), kind: kindOf(d.kind), addr: String(d.addr),
        ...(/^[0-9a-f]{64}$/.test(d.fp || "") ? { fp: d.fp } : {}),
        ...(KINDS[kindOf(d.kind)] || !d.label ? {} : { label: String(d.label).slice(0, 30) }) });
    }
    return out;
  }

  // ---- the deployments this page knows --------------------------------------------------------------------
  // a page of pung.live, as a switch names it: "" (the front page), "modules/", or "<name>.html"; nothing else
  const sitePage = (v) => (typeof v === "string" && /^(modules\/|[a-z]+\.html)?$/.test(v) ? v : null);
  let kept = { list: [], self: "", from: null };   // a deployment's page: what pung.live handed over, and its page then
  if (!onSite) {
    try { kept = JSON.parse(localStorage.getItem("pung.places") || "null") || kept; } catch (e) { /* none kept */ }
    const q = new URLSearchParams(location.search).get("places");
    if (q) {
      try {
        const got = dec(q);
        kept = { list: clean(got.list), self: String(got.at || "").slice(0, 40), from: sitePage(got.from) ?? sitePage(kept.from) };
        localStorage.setItem("pung.places", JSON.stringify(kept));
      } catch (e) { /* not a list: the page opens as it would without one */ }
      history.replaceState(null, "", location.pathname + location.hash);
    }
    kept.list = clean(kept.list);
    kept.from = sitePage(kept.from);
  } else if (!PP && /^#add=/.test(location.hash)) history.replaceState(null, "", location.pathname + location.search); // (a page that connects nothing: the hand-off's mark goes)
  // unique: one entry per deployment. By its certificate where an entry names it, else by its kind and its
  // address (a computer's own 127.0.0.1 is that computer: one Pung answers there). The first entry stays, and
  // learns what a twin knew (its certificate, an address). Before, an entry this browser connected before it
  // knew the deployment's certificate came again from the account's list, and a deployment's own page listed
  // itself under its other address (the owner's Push, 2026-12-07: Push, Mac Air and Move twice each).
  function unique(list) {
    const out = [], byFp = new Map(), byAddr = new Map();
    const at = (d) => (d.addr ? d.kind + "|" + String(d.addr).toLowerCase().replace(/:7720$/, "") : "");
    for (const d of list) {
      const a = at(d), twin = (d.fp && byFp.get(d.fp)) || (a && byAddr.get(a)) || null;
      if (twin) {
        if (!twin.fp && d.fp) { twin.fp = d.fp; byFp.set(d.fp, twin); }
        if (!twin.addr && d.addr) { twin.addr = d.addr; byAddr.set(at(twin), twin); }
        continue;
      }
      out.push(d);
      if (d.fp) byFp.set(d.fp, d);
      if (a) byAddr.set(a, d);
    }
    return out;
  }
  // this page's own Pung, by its certificate (peers.go: /api/peers/identity), so that it is never listed as
  // another deployment under another address
  let selfFp = "";
  // and what this Pung knows of its player's deployments, in their own words: each one's kind and name as it says
  // them (the roster: peers.go), which beats what a browser was handed. Without it a Move called itself "Your Push"
  // and a PC was listed as an Ableton Push 3 (the owner, 2026-12-08), from names and kinds a browser had guessed
  // before those kinds existed.
  const roster = new Map(); // fingerprint -> {name, kind}
  let selfName = "";
  if (!onSite) {
    fetch("/api/peers/identity").then((r) => r.json()).then((v) => {
      if (v && /^[0-9a-f]{64}$/.test(v.id || "")) { selfFp = v.id; draw(); }
    }).catch(() => { /* an older Pung: by address alone */ });
    fetch("/api/peers").then((r) => r.json()).then((v) => {
      const me = (v && v.self) || {};
      if (typeof me.name === "string") selfName = me.name.slice(0, 60);
      if (!selfFp && /^[0-9a-f]{64}$/.test(me.id || "")) selfFp = me.id;
      for (const p of (v && v.peers) || []) {
        if (/^[0-9a-f]{64}$/.test(p.id || "")) roster.set(p.id, { name: String(p.name || "").slice(0, 60), kind: /^[a-z]{1,16}$/.test(p.kind || "") ? p.kind : "" });
      }
      draw();
    }).catch(() => { /* an older Pung, or one in no account: what the browser was handed */ });
  }
  // an entry as its own Pung's roster has it (by its certificate), where it does
  const fromRoster = (d) => {
    const r = d.fp && roster.get(d.fp);
    if (!r) return d;
    const o = { ...d, kind: r.kind || d.kind };
    if (r.name) o.name = r.name;
    if (r.kind && r.kind !== d.kind) delete o.label; // (a label was the old kind's word)
    return o;
  };
  function deployments() {
    if (onSite) {
      // its dot: what this page knows (it is connected: pushlink.js), else what the deployment answered when
      // this page asked (below); never "not answering" for one this page has not asked
      const ids = known("pung.account.ids", {});   // (which deployment each entry of this browser's is: deployments.js)
      let mine;
      // (an entry set aside while somebody is signed in, another account's or one of long ago, is not offered: pushlink.js, foreign)
      if (PP) mine = PP.devices.filter((d) => !(PP.foreign && PP.foreign(d))).map((d) => ({ id: d.id, fp: ids[d.id] || "", name: PP.nameOf(d), kind: d.kind, label: PP.kindLabel ? PP.kindLabel(d.kind) : "", addr: d.addr, state: d.state === "on" || d.state === "trying" ? d.state : reach[d.id] || "", version: d.version, behind: PP.behind(d) }));
      else mine = clean(known("pung.devices", [])).map((d) => ({ ...d, fp: ids[d.id] || "", name: d.name || "Your " + kindInfo(d).short, state: reach[d.id] || "" }));
      // (the same rule where pushlink.js is not on the page: signed in, an entry is offered when the account holds it
      // or it answered here; another account's, or an address of long ago, is not)
      const me = AC();
      if (!PP && me && me.signed_in) {
        const theirs = new Set((me.deployments || []).map((x) => x.id));
        mine = mine.filter((d) => (d.fp && theirs.has(d.fp)) || d.state === "on");
      }
      return unique([...mine, ...ofAccount(mine)]).map(vouched);
    }
    const mine = kept.list.find((d) => d.id === kept.self) || kept.list.find((d) => baseOf(d) === location.origin) ||
      (selfFp && kept.list.find((d) => d.fp === selfFp));
    const self = { id: mine ? mine.id : "self", name: selfName || (mine && mine.name) || "This " + HEREINFO.short, kind: HERE,
      addr: location.host.replace(/:7720$/, ""), state: "on", self: true, ...(selfFp || (mine && mine.fp) ? { fp: selfFp || mine.fp } : {}) };
    return unique([self, ...kept.list.filter((d) => d !== mine && !(selfFp && d.fp === selfFp)).map(fromRoster)
      .map((d) => ({ ...d, name: d.name || "A " + kindInfo(d).short, state: reach[d.id] || "" }))]);
  }

  // vouched: one this browser may not ask (Safari, every browser on an iPad, asks a home address only over https) is
  // in step by the word of a Pung it does reach, as Deployments says it (deployments.js, standing): green, and said
  // so, instead of a grey dot that read as "not there" (the owner's iPad, 2026-12-10: one green dot here, four there)
  const vouch = {};   // fingerprint -> the name of the Pung that says it is in step
  const vouched = (d) => (!d.state || d.state === "trying") && d.fp && vouch[d.fp] ? { ...d, state: "step", by: vouch[d.fp] } : d;
  async function askPeers() {
    if (!PP || !PP.jsonOf) return;
    await Promise.all(PP.devices.filter((d) => d.state === "on").map(async (d) => {
      try {
        const j = await PP.jsonOf(d, "/api/peers");
        if (!j || !j.registered) return;
        for (const q of j.peers || []) {
          if (/^[0-9a-f]{64}$/.test(q.id || "") && ["in step", "calls", "awaited", "syncing"].includes(q.state)) vouch[q.id] = PP.nameOf(d);
        }
      } catch (e) { /* an older Pung, or one that went: nothing said */ }
    }));
    if (!box.querySelector(".pls-find:focus")) draw();
  }

  function known(key, none) {
    try { return JSON.parse(localStorage.getItem(key) || "null") || none; } catch (e) { return none; }
  }
  // the signed-in player's deployments that this browser has not connected: at the home address they told
  // their account (a page answers two below its peer port), Push or computer alike
  const AC = () => (window.PungAccount && window.PungAccount.me && window.PungAccount.me()) || null;
  function ofAccount(mine) {
    const me = AC();
    if (!me || !me.signed_in) return [];
    const have = new Set(mine.map((d) => d.fp).filter(Boolean));
    return (me.deployments || []).filter((x) => /^[0-9a-f]{64}$/.test(x.id) && !have.has(x.id)).map((x) => {
      const a = (x.addrs || []).find((y) => /^[\d.]+$/.test(y)) || (x.addrs || [])[0] || "", page = x.port > 2 ? x.port - 2 : 7720;
      const kind = kindOf(x.kind);
      return { id: "acct-" + x.id, fp: x.id, account: true, name: x.name || "Your " + kindInfo({ kind }).short, kind, label: PP && PP.kindLabel ? PP.kindLabel(kind) : "",
        addr: a && home(a) ? (a.includes(":") ? "[" + a + "]" : a) + ":" + page : "", state: reach["acct-" + x.id] || "" };
    });
  }
  // a ticket from pung.live for a computer's page (account.js)
  async function ticket(fp) {
    const r = window.PungAccount && window.PungAccount.pageTicket ? await window.PungAccount.pageTicket(fp) : null;
    return r && r.pt && r.ps ? r : null;
  }
  let said = "";   // why the last press went nowhere, under the list
  // toward: the section of a deployment's page the next press opens (pung.live's makers' pages: a step of the way
  // names the place on the player's Pung where it is done, PungPlaces.choose). "" opens where the visitor last was.
  // A deployment's page opens the section its address names (modules.js, route); one older than that opens its own.
  let toward = "";
  const TOWARD = { setup: "Setup", library: "Presets, My library", stacks: "Stacks", devices: "Live" };
  const aim = (url) => (toward ? url.split("#")[0] + "#" + toward : url);
  let saidTo = "";  // and where it would have gone (a browser that may not ask, Safari, may still go there)
  // go: to a deployment's page, by its entry in the list
  async function go(d, all) {
    if (!d || d.self) { open = false; draw(); return; }
    saidTo = "";
    if (!d.addr) { said = `pung.live does not know where ${d.name} is yet: it says so itself once it is on.`; open = true; draw(); return; }
    if (ticketed(d)) {
      // another computer's page: pung.live's word that this browser is its player's
      if (!onSite) { location.href = `${SITE}deployments.html#open=${encodeURIComponent(d.fp || "")}`; return; }
      const t = d.fp ? await ticket(d.fp) : null;
      if (!t) { said = `Sign in to pung.live with the account ${d.name} is in, then press it again.`; open = true; draw(); return; }
      const to = aim(`${toDeployment(d, all)}&pt=${encodeURIComponent(t.pt)}&ps=${encodeURIComponent(t.ps)}`);
      // (a computer whose Pung opens no page on the home network, or that is away: said, not a browser's error).
      // Where this browser may not ask (Safari, an iPad), a failed ping says nothing, and opening the page is
      // allowed all the same: it is opened, not doubted ("try anyway" was every press on an iPad)
      if (mayAsk(d) && !(await ping(baseOf(d) + "/api/status", 2500))) {
        said = `${d.name} does not answer from here. A computer's page opens on your home network while it is on and at home, with a Pung newer than 0.9.0.`;
        saidTo = to; open = true; draw(); return;
      }
      location.href = to;
      return;
    }
    location.href = aim(toDeployment(d, all));
  }
  // pung.live's Deployments, with "#open=<fingerprint>": a deployment's page sent the visitor here for the
  // ticket a computer's page needs; and the same for the fleet's own links (deployments.js)
  function openByFp(fp) {
    const d = deployments().find((x) => x.fp === fp || x.id === fp);
    if (d) { go(d, deployments()); return true; }
    return false;
  }
  // choose: a step of the makers' way sends the player to a place on their Pung (section: setup, library,
  // stacks, devices). One Pung that pung.live knows where to find is gone to at once; with more, the list opens
  // and says what will open. False where there is nothing to choose from (the page then says where to add one).
  function choose(section) {
    toward = TOWARD[section] ? section : "";
    const all = deployments(), ds = all.filter((d) => !d.self && d.addr);
    if (!all.length) { toward = ""; return false; }
    if (ds.length === 1 && all.length === 1) { go(ds[0], all); return true; }
    open = true; find = ""; said = ""; saidTo = "";
    ask();
    draw();
    const b = box.querySelector(".pls-btn");
    if (b) { b.scrollIntoView({ block: "nearest" }); b.focus({ preventScroll: true }); }
    return true;
  }
  if (onSite) {
    window.PungPlaces = { open: openByFp, choose };
    const m = /^#open=([0-9a-f]{64})$/.exec(location.hash);
    if (m) {
      history.replaceState(null, "", location.pathname + location.search);
      let tries = 0;
      const tryOpen = () => { if (!openByFp(m[1]) && ++tries < 40) setTimeout(tryOpen, 250); };
      setTimeout(tryOpen, 0);   // (once this script has run: the list is drawn below)
    }
    if (window.PungAccount && window.PungAccount.on) window.PungAccount.on(() => { if (!box.querySelector(".pls-find:focus")) draw(); });
  }

  // ---- who answers (asked when the page has loaded and when the list is opened) -------------------------------
  const reach = {};
  let siteUp = onSite ? true : null;
  function ping(url, ms) {
    const c = new AbortController(), t = setTimeout(() => c.abort(), ms);
    return fetch(url, { mode: "no-cors", cache: "no-store", signal: c.signal }).then(() => true, () => false).finally(() => clearTimeout(t));
  }
  // pung.live asks a deployment only where the browser lets it without putting a question to the visitor: where
  // the visitor has allowed the home network (Chrome, Edge, Firefox on a computer ask for that, for a secure
  // address too), or, in a browser with no such permission (Safari, everything on an iPad), a secure address.
  // What it may not ask keeps a grey dot: not known, which is not "not answering".
  async function allowed() {
    for (const name of ["local-network", "local-network-access"]) {
      try { return (await navigator.permissions.query({ name })).state; } catch (e) { /* no such permission by that name */ }
    }
    return "none";
  }
  // What the browser says of the home network: "prompt" until somebody lets pung.live ask (Chrome lists the
  // permission in a site's settings only once the site has asked, so there is nothing a visitor could find
  // and switch on: the owner, 2026-12-04, on a PC where every dot but the PC's own stayed grey). Then the list
  // offers the question itself, on a press, and never puts it without one.
  let lan = "";
  // mayAsk: this page can find out whether d answers (a secure address, a plain page, or the home network allowed)
  const mayAsk = (d) => { try { return new URL(baseOf(d)).protocol === "https:" || location.protocol === "http:" || lan === "granted"; } catch (e) { return false; } };
  const greyForLan = () => onSite && lan === "prompt" || onSite && lan === "denied" ? deployments().some((d) => d.addr && !loop(d.addr) && d.state !== "on") : false;
  async function letLan() {
    // one request to each: the first puts the browser's question; whatever is answered, the dots follow
    const ds = deployments().filter((d) => d.addr && !loop(d.addr) && d.state !== "on");
    await Promise.all(ds.map((d) => {
      const c = new AbortController(), t = setTimeout(() => c.abort(), 30000);   // (the question waits for the visitor)
      return fetch(baseOf(d) + "/api/status", { mode: "no-cors", cache: "no-store", signal: c.signal }).then(() => true, () => false).finally(() => clearTimeout(t));
    }));
    askSite();
  }
  async function askSite() {
    askPeers();
    const perm = await allowed();
    if (perm !== lan) { lan = perm; if (!box.querySelector(".pls-find:focus")) draw(); }
    for (const d of deployments().filter((x) => x.addr)) {
      if (PP && PP.devices.some((x) => x.id === d.id && (x.state === "on" || x.state === "trying"))) continue;
      const url = new URL(baseOf(d)), tls = url.protocol === "https:", h = url.hostname;
      if (!(perm === "granted" || (perm === "none" && (tls || location.protocol === "http:")))) { delete reach[d.id]; continue; }
      const far = tls || /\.local$/i.test(h) || /^[\d.]+$/.test(h) || h.includes(":") ? {} : { targetAddressSpace: "local" };   // (as pushlink.js, reach)
      const c = new AbortController(), t = setTimeout(() => c.abort(), 3000);
      fetch(baseOf(d) + "/api/status", { ...far, mode: "no-cors", cache: "no-store", signal: c.signal }).then(() => true, () => false).then((ok) => {
        clearTimeout(t); reach[d.id] = ok ? "on" : "lost"; if (!box.querySelector(".pls-find:focus")) draw();
      });
    }
  }
  if (onSite) { if (document.readyState === "complete") askSite(); else addEventListener("load", () => askSite()); }
  function ask() {
    if (onSite) { askSite(); return; }
    ping(SITE + "install.json", 5000).then((ok) => { siteUp = ok; draw(); });
    for (const d of kept.list) {
      if (baseOf(d) === location.origin) continue;
      ping(baseOf(d) + "/api/status", 3000).then((ok) => { reach[d.id] = ok ? "on" : "lost"; draw(); });
    }
  }

  // ---- where a switch lands: where the visitor last was there (the owner, 2026-11-27) -----------------------------
  // A deployment's page keeps its own last section in its browser ("pung.view", modules.js) and opens it when a
  // switch arrives. pung.live's page is carried along: named when the visitor leaves it ("from"), kept by the
  // deployment's page, and gone back to. Without one (the deployment's page was opened by itself): Deployments.
  const pageNow = () => (/\/modules\/(index\.html)?$/.test(location.pathname) ? "modules/" : (/([a-z]+\.html)$/.exec(location.pathname) || ["", ""])[1]);
  function toDeployment(d, all) {
    const list = all.filter((x) => !x.site && x.addr).map((x) => ({ id: x.id, name: x.name, kind: x.kind, addr: x.addr, ...(x.fp ? { fp: x.fp } : {}), ...(x.label ? { label: x.label } : {}) }));
    return `${baseOf(d)}/?places=${enc({ v: 1, at: d.id, list, from: onSite ? pageNow() : kept.from })}`;
  }
  // this deployment's secure address, where it has a certificate: what pung.live is given, so that a browser
  // that refuses plain http from a secure page (Safari, every browser on an iPad) can still talk to it
  let mine = "";
  // pung.live sent the visitor here for that address (pushlink.js, handOver: "?back=<its page>"): a browser that
  // lets no page reach the home network can still be sent to a deployment's page and straight back. Only
  // pung.live's own pages are gone back to; a deployment without a secure address says so and stays.
  const back = !onSite && /^(modules\/|[a-z]+\.html)?$/.exec(new URLSearchParams(location.search).get("back") ?? "\n");
  if (back) history.replaceState(null, "", location.pathname + location.hash);
  function stays() {
    const n = document.createElement("div");
    n.className = "pls-stay"; n.setAttribute("role", "status");
    n.innerHTML = `<p><b>pung.live cannot reach this deployment from this browser.</b> It has no secure address yet, and this browser lets a web page talk to a home network only over one. This is the deployment's own page; from a computer, Chrome, Edge and Firefox connect pung.live to it.</p><button type="button" aria-label="Close">×</button>`;
    n.querySelector("button").onclick = () => n.remove();
    document.body.appendChild(n);
  }
  if (!onSite) fetch("/api/status").then((r) => r.json()).then((j) => {
    const sec = j && j.secure;
    if (sec && secure(sec.name)) mine = sec.name + (String(sec.port) === "7721" ? "" : ":" + sec.port);
    if (back && mine) location.replace(`${SITE}${back[1] || ""}#add=${encodeURIComponent(mine)}`);
    else if (back) stays();
  }).catch(() => { if (back) stays(); });
  function toSite() {
    const here = mine || (location.port && location.port !== "7720" ? location.hostname + ":" + location.port : location.hostname);
    return `${SITE}${kept.from ?? "deployments.html"}#add=${encodeURIComponent(here)}`;
  }

  // ---- the control ----------------------------------------------------------------------------------------------
  const GLOBE = `<svg class="pls-glyph" viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c3 3.2 3 14.8 0 18M12 3c-3 3.2-3 14.8 0 18"/></svg>`;
  const CARET = `<svg class="pls-car" viewBox="0 0 12 12" aria-hidden="true"><path d="M2.5 4.5 6 8l3.5-3.5"/></svg>`;
  const led = (st) => `<i class="pls-led ${st === "on" || st === "step" ? "on" : st === "lost" || st === "off" ? "off" : ""}" aria-hidden="true"></i>`;
  let open = false, find = "";
  function sub(d) {
    const k = kindInfo(d).label, parts = [k, d.addr || "where, not known yet"];
    if (d.version) parts.push("Pung " + d.version);
    if (d.state === "lost" || d.state === "off") parts.push("not answering");
    if (d.state === "step") parts.push("in step, says " + d.by);
    return parts.join(" · ");
  }
  function draw() {
    const ds = deployments(), here = onSite ? null : ds.find((d) => d.self);
    const shown = ds.filter((d) => !find || d.name.toLowerCase().includes(find.toLowerCase()) || d.addr.toLowerCase().includes(find.toLowerCase()));
    const siteRow = `<button type="button" class="pls-item" role="menuitem" data-site aria-current="${onSite}" ${!onSite && siteUp === false ? "disabled" : ""}>${GLOBE}
        <span><b>pung.live</b><small>${!onSite && siteUp === false ? "Not reachable from here right now" : "All your deployments, modules, stacks, the manual"}</small></span>${onSite ? `<span class="pls-tag here">Here</span>` : "<span></span>"}</button>`;
    const rows = shown.map((d) => `<button type="button" class="pls-item" role="menuitem" data-go="${esc(d.id)}" aria-current="${!!d.self}">${led(d.state)}
        <span><b>${esc(d.name)}</b><small>${esc(sub(d))}</small></span>${d.self ? `<span class="pls-tag here">Here</span>` : d.behind ? `<span class="pls-tag upd">Update</span>` : "<span></span>"}</button>`).join("");
    const none = onSite ? `<p class="pls-note">None yet. Add your Push on the Deployments page.</p>`
      : `<p class="pls-note">Your other deployments appear here when you come from pung.live.</p>`;
    box.innerHTML = `<button type="button" class="pls-btn" aria-haspopup="menu" aria-expanded="${open}" aria-label="You are on ${esc(onSite ? "pung.live" : here.name)}. Switch place">
        ${onSite ? GLOBE : led("on")}<span class="pls-name">${esc(onSite ? "pung.live" : here.name)}</span>${CARET}</button>
      <div class="pls-menu" role="menu" ${open ? "" : "hidden"}>
        <p class="pls-k">Switch to</p>${siteRow}
        <hr><p class="pls-k">Your deployments</p>${toward ? `<p class="pls-note pls-toward">Its ${esc(TOWARD[toward])} opens.</p>` : ""}
        ${ds.length > 6 ? `<input class="pls-find" type="search" placeholder="Find a deployment" aria-label="Find a deployment" value="${esc(find)}">` : ""}
        ${greyForLan() ? lan === "denied"
          ? `<p class="pls-note pls-lan">This browser keeps pung.live off your home network, so it cannot tell which ones are on. To change that: the icon left of the address, Site settings, Local network access.</p>`
          : `<button type="button" class="pls-item pls-lan" data-lan><span></span><span><b>Show which ones are on</b><small>Your browser asks once to let pung.live see your home network</small></span><span></span></button>` : ""}
        ${rows || (find ? `<p class="pls-note">None by that name.</p>` : "")}${!onSite && ds.length < 2 || onSite && !ds.length ? none : ""}${said ? `<p class="pls-note" role="status">${esc(said)}${saidTo ? ` <a href="${esc(saidTo)}">Try anyway</a>` : ""}</p>` : ""}
        <hr><a class="pls-item" role="menuitem" href="${onSite ? esc((box.dataset.up || "") + "deployments.html") : SITE + "deployments.html"}"><span></span><span><b>Add a deployment</b><small>On pung.live, Deployments</small></span><span></span></a>
      </div>`;
    const btn = box.querySelector(".pls-btn"), menu = box.querySelector(".pls-menu");
    btn.onclick = (e) => { e.stopPropagation(); open = !open; find = ""; said = ""; saidTo = ""; toward = ""; if (open) ask(); draw(); };
    if (open) place(btn, menu);
    const lanBtn = box.querySelector("[data-lan]");
    if (lanBtn) lanBtn.onclick = (e) => { e.stopPropagation(); lanBtn.disabled = true; lanBtn.querySelector("small").textContent = "Answer your browser's question"; letLan(); };
    const site = box.querySelector("[data-site]");
    site.onclick = () => { if (onSite) { open = false; draw(); } else location.href = toSite(); };
    box.querySelectorAll("[data-go]").forEach((b) => (b.onclick = (e) => { e.stopPropagation(); go(ds.find((x) => x.id === b.dataset.go), ds); }));
    const f = box.querySelector(".pls-find");
    if (f) {
      f.onclick = (e) => e.stopPropagation();
      f.oninput = () => { find = f.value; const at = f.selectionStart; draw(); const g = box.querySelector(".pls-find"); if (g) { g.focus(); g.setSelectionRange(at, at); } };
    }
  }
  // the list hangs under the control, inside the window whatever stands beside it
  function place(btn, menu) {
    const r = btn.getBoundingClientRect(), w = Math.min(380, innerWidth - 24);
    menu.style.width = w + "px";
    const left = r.left > innerWidth / 2 ? r.right - w : r.left;
    menu.style.left = Math.min(Math.max(12, left), innerWidth - w - 12) + "px";
    menu.style.top = r.bottom + 8 + "px";
    menu.style.maxHeight = Math.max(160, innerHeight - r.bottom - 20) + "px";
  }
  const shut = () => { if (open) { open = false; toward = ""; draw(); } };
  document.addEventListener("click", (e) => { if (!e.target.closest("[data-places]")) shut(); });
  document.addEventListener("keydown", (e) => { if (e.key === "Escape") shut(); });
  addEventListener("resize", shut);
  addEventListener("scroll", shut, { passive: true });
  if (PP && PP.on) PP.on(() => { if (!box.querySelector(".pls-find:focus")) draw(); });

  // ---- its looks: the page's own colours (pung.css: --ink is the text; Pung's app.css: --fg is, --ink the ground) ----
  const css = document.createElement("style");
  css.textContent = `
[data-places] { position: relative; flex: none; --pls-fg: var(--fg, var(--ink)); --pls-bg: var(--panel, var(--surface)); --pls-ground: var(--ground, var(--ink));
  --pls-acc: var(--amber, var(--pung)); --pls-cyan: var(--mod, var(--cyan)); font-family: var(--sans, var(--body, system-ui, sans-serif)); }
.pls-btn { display: inline-flex; align-items: center; gap: 9px; height: 32px; padding: 0 10px 0 12px; border: 1px solid var(--line); border-radius: 999px;
  background: var(--pls-bg); color: var(--pls-fg); cursor: pointer; max-width: min(46vw, 260px); font: inherit; font-size: 14px; -webkit-tap-highlight-color: transparent; }
.pls-btn:hover, .pls-btn[aria-expanded="true"] { border-color: var(--pls-acc); }
.pls-btn:focus-visible, .pls-item:focus-visible, .pls-find:focus-visible { outline: 2px solid var(--pls-acc); outline-offset: 2px; }
.pls-name { font-weight: 650; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.pls-car { width: 10px; height: 10px; flex: none; fill: none; stroke: var(--muted); stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
.pls-led { width: 8px; height: 8px; border-radius: 50%; background: var(--muted); flex: none; display: block; }
.pls-led.on { background: var(--ok); box-shadow: 0 0 0 3px color-mix(in srgb, var(--ok) 22%, transparent); }
.pls-led.off { background: transparent; border: 1.5px solid var(--muted); }
.pls-glyph { width: 14px; height: 14px; flex: none; fill: none; stroke: var(--pls-acc); stroke-width: 1.8; stroke-linecap: round; stroke-linejoin: round; }
.pls-menu { position: fixed; z-index: 80; box-sizing: border-box; overflow-y: auto; background: var(--pls-bg); color: var(--pls-fg); border: 1px solid var(--line); border-radius: 12px;
  box-shadow: 0 24px 60px #0007; padding: 8px; display: grid; gap: 2px; text-align: left; line-height: 1.4; }
.pls-menu[hidden] { display: none; }
.pls-k { margin: 0; padding: 10px 10px 6px; font: 500 10.5px/1.3 var(--mono); letter-spacing: .14em; text-transform: uppercase; color: var(--muted); }
.pls-note { margin: 0; padding: 4px 10px 10px; color: var(--muted); font-size: 13px; }
.pls-item { display: grid; grid-template-columns: 18px minmax(0, 1fr) auto; align-items: center; gap: 4px 10px; width: 100%; box-sizing: border-box; text-align: left; padding: 10px;
  border: 0; border-radius: 8px; background: transparent; color: inherit; cursor: pointer; font: inherit; font-size: 14px; text-decoration: none; }
.pls-item:hover { background: var(--raise); }
.pls-item[aria-current="true"] { background: color-mix(in srgb, var(--pls-acc) 12%, transparent); }
.pls-item[disabled] { opacity: .6; cursor: default; }
.pls-item.pls-lan b { color: var(--pls-acc); }
.pls-item.pls-lan small { white-space: normal; }
.pls-item .pls-led, .pls-item .pls-glyph { justify-self: center; }
.pls-item b { font-weight: 650; display: block; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.pls-item small { display: block; color: var(--muted); font: 500 11.5px/1.4 var(--mono); letter-spacing: .03em; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.pls-tag { font: 600 10px/1 var(--mono); letter-spacing: .1em; text-transform: uppercase; padding: 4px 6px; border-radius: 4px; border: 1px solid var(--line); color: var(--muted); }
.pls-tag.here { border-color: var(--pls-acc); color: var(--pls-acc); }
.pls-tag.upd { border-color: var(--pls-cyan); color: var(--pls-cyan); }
.pls-menu hr { border: 0; border-top: 1px solid var(--line); margin: 6px 4px; width: auto; }
.pls-find { margin: 2px 6px 6px; display: block; width: calc(100% - 12px); box-sizing: border-box; height: 34px; border-radius: 8px; border: 1px solid var(--line);
  background: var(--pls-ground); color: var(--pls-fg); padding: 0 10px; font: inherit; font-size: 14px; }
.pls-stay { position: fixed; z-index: 90; left: 50%; bottom: 20px; transform: translateX(-50%); box-sizing: border-box; width: min(640px, calc(100vw - 24px)); display: flex; gap: 12px; align-items: flex-start;
  padding: 14px 14px 14px 18px; border: 1px solid var(--amber, var(--pung)); border-radius: 12px; background: var(--panel, var(--surface)); color: var(--fg, var(--ink)); box-shadow: 0 24px 60px #0007;
  font: 14px/1.5 var(--sans, var(--body, system-ui, sans-serif)); }
.pls-stay p { margin: 0; }
.pls-stay button { flex: none; width: 30px; height: 30px; border: 1px solid var(--line); border-radius: 8px; background: transparent; color: inherit; font-size: 18px; line-height: 1; cursor: pointer; }
`;
  document.head.appendChild(css);
  draw();
  if (!onSite) ask();
})();
