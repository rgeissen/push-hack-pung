// compartments.js: the list of an instrument's compartments, to choose which are shown (strips.js, src/strips.go): each as
// it looks now, how much is in it, and whether it is shown; a press adds it or takes it away, and the list stays open.
// Under the headings its maker gave them (push.compartment's group); a search finds one by its name, its heading or what its pages
// are called.
//
//   PungCompartments.mount({root, device, faces, changed, maker, close})  close: a Done of its own (the list has the window)
//      maker(before): back to the maker's view, from these
(() => {
  "use strict";
  const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]);
  const n1 = (n, w) => `${n} ${w}${n === 1 ? "" : "s"}`;
  function mount(o) {
    const root = o.root, url = `/api/devices/${o.device.n}/strips`;
    root.classList.add("pcomps");
    root.setAttribute("role", "dialog"); root.setAttribute("aria-label", "Compartments");
    root.innerHTML = '<header><div><h1>Compartments</h1><button class="pmaker" hidden>The maker\'s view</button></div><input type="search" placeholder="Search" aria-label="Search the compartments" autocapitalize="off" autocomplete="off" autocorrect="off" spellcheck="false"></header><main></main>';
    if (o.close) { const x = document.createElement("button"); x.className = "pdone"; x.textContent = "Done"; x.onclick = o.close; root.querySelector("header div").appendChild(x); }
    const main = root.querySelector("main"), input = root.querySelector("input"), mk = root.querySelector(".pmaker");
    let doc = null, pics = null, dead = false;
    const canvases = new Map(); // id -> its picture, drawn once for each look
    const lightNow = window.PungWindow.light, onLight = () => { canvases.clear(); draw(); };
    lightNow.addEventListener("change", onLight);
    const faces = Object.assign({}, o.faces, { look: "strip" });
    function picture(id) {
      let c = canvases.get(id);
      if (c) return c;
      c = document.createElement("canvas");
      c.width = 522; c.height = 87; c.setAttribute("aria-hidden", "true");
      if (pics && pics[id]) { const R = window.PungPanel.replayer(faces); R.light(lightNow.matches, !!o.plates); if (o.place) R.place(o.place); R.frame(c.getContext("2d"), pics[id], 522 / 960, 960, 160); canvases.set(id, c); }
      return c;
    }
    function draw() {
      if (!doc) return;
      const f = input.value.trim().toLowerCase(), at = main.scrollTop;
      const groups = [];
      doc.comps.forEach((c) => { const g = c.group || ""; let q = groups.find((x) => x.g === g); if (!q) groups.push(q = { g, l: [] }); q.l.push(c); });
      main.replaceChildren();
      for (const g of groups) {
        const l = g.l.filter((c) => !f || [c.label, g.g, ...(c.names || [])].some((x) => x.toLowerCase().includes(f)));
        if (!l.length) continue;
        if (g.g) { const h = document.createElement("h2"); h.textContent = g.g; main.appendChild(h); }
        for (const c of l) {
          const on = doc.view.includes(c.id), last = on && doc.view.length < 2, b = document.createElement("button");
          b.className = "pit" + (on ? " on" : ""); b.dataset.id = c.id; b.setAttribute("aria-pressed", String(on)); b.disabled = last;
          b.setAttribute("aria-label", c.label + (last ? ", the one shown" : on ? ", shown. Press to hide" : ". Press to add"));
          const by = f && !c.label.toLowerCase().includes(f) && !g.g.toLowerCase().includes(f) ? (c.names || []).filter((x) => x.toLowerCase().includes(f)) : []; // (found by its pages: which)
          b.innerHTML = `<span>${esc(c.label)}<small>${by.length ? esc(by.slice(0, 3).join(", ")) + "</small><small>" : ""}${c.segments ? n1(c.segments, "segment") : n1(c.pages, "page")} · ${n1(c.controls, "control")}</small></span><em aria-hidden="true"><svg viewBox="0 0 14 14"><path d="${on ? "M2.5 7.5 5.7 10.6 11.6 3.6" : "M7 2v10M2 7h10"}"/></svg></em>`;
          b.prepend(picture(c.id));
          b.onclick = () => put(on ? doc.view.filter((x) => x !== c.id) : doc.view.concat([c.id]));
          main.appendChild(b);
        }
      }
      if (!main.firstChild) { const p = document.createElement("p"); p.textContent = "Nothing is called that."; main.appendChild(p); }
      main.scrollTop = at;
      mk.hidden = JSON.stringify(doc.view) === JSON.stringify(doc.maker);
    }
    async function put(view) {
      try {
        const d = await (await fetch(url, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ view }) })).json();
        if (d.ok) { doc = d; draw(); if (o.changed) o.changed(d); }
      } catch (e) { /* the list stands as it was */ }
    }
    mk.onclick = async () => { const was = doc.view; await put([]); if (o.maker && JSON.stringify(was) !== JSON.stringify(doc.view)) o.maker(was); };
    input.oninput = draw;
    root.addEventListener("keydown", (e) => { // up and down go through the list
      if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
      const all = [input, ...main.querySelectorAll("button:not(:disabled)")], i = all.indexOf(document.activeElement);
      const to = all[Math.max(0, Math.min(all.length - 1, i + (e.key === "ArrowDown" ? 1 : -1)))];
      if (to) { to.focus(); e.preventDefault(); }
    });
    const read = async () => { try { const d = await (await fetch(url, { cache: "no-store" })).json(); if (!dead && d.ok && JSON.stringify(d) !== JSON.stringify(doc)) { doc = d; draw(); } } catch (e) { /* asked again */ } };
    (async () => {
      await read();
      try { pics = await (await fetch(url + "/pictures", { cache: "no-store" })).json(); } catch (e) { pics = {}; }
      if (document.fonts && document.fonts.load) await Promise.all(['500 12px "IBM Plex Mono"', '600 12px "Plus Jakarta Sans"', '700 15px "Plus Jakarta Sans"'].map((f) => document.fonts.load(f).catch(() => null)));
      if (!dead) draw();
    })();
    const again = setInterval(() => { if (!root.isConnected) { dead = true; clearInterval(again); lightNow.removeEventListener("change", onLight); } else read(); }, 2000); // (a strip's arrow meanwhile)
    return { stop() { dead = true; clearInterval(again); } };
  }
  window.PungCompartments = { mount };

  const root = document.getElementById("compartments"); // the page itself (compartments.html: an app's popover)
  if (!root) return;
  if ((location.protocol === "pung:" || window.PungInApp)) document.documentElement.classList.add("inapp");
  (async () => {
    const dev = await window.PungWindow.find({ id: "", n: new URLSearchParams(location.search).get("n") });
    const app = window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.strips;
    if (dev) mount({ root, device: dev, faces: await window.PungWindow.faces(), plates: new URLSearchParams(location.search).get("plates") === "1", maker: app ? (was) => app.postMessage({ op: "maker", was }) : null });
  })();
})();
