// moves.js: what the modulation is on a page of strips (src/modhand.go).
//
//   PungMoves.bar(root, {done, inline}) -> {show(hand)}: the source in the player's hand, the control it was last turned on,
//     how far, and Done.
//   PungMoves.card({root, device, key, top, said, close}) -> {now(n), stop()}: a control's card: how it is set, from where to
//     where everything can take it, where each voice has it now, and each source that moves it, a row each: how far, what
//     scales it, for all voices or each its own, on or off. Everything on it is a control a keyboard and a screen reader have.
(() => {
  "use strict";
  const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]);
  const NS = "http://www.w3.org/2000/svg";
  // a source's sign: the wave of an LFO, an envelope, a finger, a wheel
  const SIGNS = {
    lfo: "M1 6C3 1 5 1 7 6S11 11 13 6", env: "M1 10 4 2 7 5.5H10L13 10", vel: "M7 1V7M4 4.5 7 7.5 10 4.5M2 10.5H12", key: "M4 1H10V11H4ZM7 1V6", bend: "M1 10C6 10 9 8 13 2",
    slide: "M7 1V11M4.5 3.5 7 1 9.5 3.5M4.5 8.5 7 11 9.5 8.5", press: "M7 2A4.4 4.4 0 1 1 6.9 2M7 6.4H7.1", wheel: "M7 2A4.4 4.4 0 1 1 6.9 2M7 2V5", macro: "M7 2A4.4 4.4 0 1 1 6.9 2M7 6.4 10 3.6", voice: "M2.5 9H2.6M7 4H7.1M11.5 7H11.6", rnd: "M1 7H3.5V3H6V9H8.5V5H11V8H13" };
  const sign = (id) => { const s = id.replace(/^p_/, ""); const k = /^lfo/.test(s) ? "lfo" : /^(amp|flt|env)/.test(s) ? "env" : /^m\d/.test(s) ? "macro" : /^(vel|rel)/.test(s) ? "vel" : /^(rnd|alt|gate|const)/.test(s) ? "rnd" : /^(voice|stack)/.test(s) ? "voice" : /^press/.test(s) ? "press" : SIGNS[s] ? s : "macro"; return `<svg class="msign" viewBox="0 0 14 12" aria-hidden="true"><path d="${SIGNS[k]}"/></svg>`; };
  const pm = (x) => (x > 0 ? "+" : x < 0 ? "\u2212" : "") + (Math.abs(x) % 1 ? Math.abs(x).toFixed(1) : Math.abs(x));

  function bar(root, o) {
    let el = null, was = "null";
    return {
      show(h) {
        const j = JSON.stringify(h || null);
        if (j === was) return;
        was = j;
        root.classList.toggle("inhand", !!h);
        if (!h) { if (el) el.remove(); el = null; return; }
        if (!el) {
          el = document.createElement("div");
          el.className = "phand" + (o.inline ? " inline" : ""); el.setAttribute("role", "status");
          el.innerHTML = '<span class="s"></span><b></b><span class="to"></span><i></i><small></small><button>Done</button>';
          el.querySelector("button").onclick = o.done;
          root.appendChild(el);
        }
        el.classList.toggle("pung", !!h.pung);
        el.querySelector(".s").innerHTML = sign(h.src);
        el.querySelector("b").textContent = h.name;
        el.querySelector(".to").textContent = h.dst ? "\u203a " + h.dst : "Turn any control: how far it moves it";
        el.querySelector("i").textContent = h.dst ? h.amount.replace("-", "\u2212") : "";
        el.querySelector("small").textContent = h.routes === 1 ? "1 route" : h.routes + " routes";
      },
    };
  }

  // the big knob: its setting in orange, the band in cyan outside it, a tick for each voice
  const A0 = 0.75 * Math.PI, SW = 1.5 * Math.PI, at = (f) => A0 + SW * Math.max(0, Math.min(1, f)), P = (r, a) => (70 + Math.cos(a) * r).toFixed(2) + " " + (70 + Math.sin(a) * r).toFixed(2);
  const arc = (r, a, b) => (b - a < 0.01 ? "" : `M${P(r, a)}A${r} ${r} 0 ${b - a > Math.PI ? 1 : 0} 1 ${P(r, b)}`);
  const tick = (a, r0, r1) => `M${P(r0, a)}L${P(r1, a)}`;

  function card(o) {
    const url = `/api/devices/${o.device.n}`, el = document.createElement("div");
    let doc = null, held = null, dead = false, sending = null, busy = false, again = 0;
    el.className = "pmoves"; el.setAttribute("role", "dialog"); el.setAttribute("aria-label", "What moves this control");
    el.style.top = o.top + "px";
    o.root.appendChild(el);
    const back = document.activeElement;
    async function get() { const r = await fetch(`${url}/strips/moves?key=${encodeURIComponent(o.key)}`, { cache: "no-store" }); const d = await r.json(); if (!d.ok) throw new Error(d.error || "it is not there"); return d; }
    // one word at a time to Pung, and of a depth being drawn only the last one
    function send(m) { const same = sending && sending.src === m.src && !sending.remove; sending = same ? Object.assign(sending, m) : (sending && later.push(sending), m); go(); }
    const later = [];
    async function go() {
      if (busy || dead) return;
      const m = later.shift() || sending;
      if (!m) return;
      if (m === sending) sending = null;
      busy = true;
      try {
        if (m.param) await fetch(`${url}/param`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ key: "synth:" + m.param, value: String(m.value) }) });
        else { const r = await fetch(`${url}/strips/moves`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(Object.assign({ key: o.key }, m)) }), d = await r.json(); if (!d.ok) throw new Error(d.error || "not set"); if (!held && !sending && !later.length) show(d); }
      } catch (e) { if (o.say) o.say(String((e && e.message) || e)); } finally { busy = false; }
      if (later.length || sending) go();
    }
    const opts = (list, on) => list.map((s) => `<option value="${esc(s.id)}"${s.id === on ? " selected" : ""}>${esc(s.pung ? "Pung " + s.name : s.name)}</option>`).join("");
    function row(r, i) {
      const own = !!r.key, lo = own ? r.min : -100, hi = own ? r.max : 100, v = own ? r.value : Math.round(r.amount * 1000) / 10, full = doc.full && !r.pung && !own;
      return `<li data-i="${i}" class="${r.pung ? "pung" : ""}${r.on ? "" : " off"}">${sign(r.src)}<b>${esc(r.pung ? "Pung " + r.name : r.name)}${own && r.knob !== r.name ? `<small>${esc(r.knob)}</small>` : ""}</b>` +
        `<span class="sl"><i class="mid" style="left:${(-lo / (hi - lo)) * 100}%"></i><i class="fill"></i><input type="range" min="${lo}" max="${hi}" step="0.5" value="${v}" aria-label="${esc(r.name)}, how far"></span><output>${pm(v)}</output>` +
        (full ? `<select data-by aria-label="${esc(r.name)}, scaled by"><option value="">None</option>${opts(doc.scalers, r.by)}</select><button data-all aria-pressed="${r.all}" aria-label="${esc(r.name)}, one value for all voices">${r.all ? "All" : "Each"}</button><button data-on role="switch" aria-checked="${r.on}" aria-label="${esc(r.name)}, on"><i></i></button>` : `<span class="at">${own ? "a knob of the panel" : "for the whole sound"}</span>`) +
        (own ? '<span class="x"></span>' : `<button class="x" data-x aria-label="Remove ${esc(r.name)}"><svg viewBox="0 0 12 12" aria-hidden="true"><path d="M2.5 2.5l7 7M9.5 2.5l-7 7"/></svg></button>`) + "</li>";
    }
    function fill(li) { const s = li.querySelector("input"), f = li.querySelector(".fill"), lo = +s.min, hi = +s.max, m = -lo / (hi - lo), x = (s.value - lo) / (hi - lo); f.style.left = Math.min(m, x) * 100 + "%"; f.style.width = Math.abs(x - m) * 100 + "%"; li.querySelector("output").textContent = pm(+s.value); }
    function show(d) {
      if (dead) return;
      doc = d;
      const foc = document.activeElement && el.contains(document.activeElement) ? [document.activeElement.closest("li") && document.activeElement.closest("li").dataset.i, document.activeElement.getAttribute("aria-label")] : null;
      el.innerHTML = `<div class="mk"><svg viewBox="0 0 140 128" role="img" aria-label="${esc(d.name)}"><path class="t"/><path class="v"/><path class="b"/><path class="pb"/><path class="n"/><path class="vs"/><path class="v0"/><circle class="cap" cx="70" cy="70" r="33"/><path class="hand"/></svg><p><b></b><span></span></p><small class="cnt"></small><small class="rng"></small></div>` +
        `<div class="ml"><header><h2>${esc(d.name)}</h2><small>${esc(d.section)}</small><button class="done">Done</button></header>` +
        (d.routes.length ? `<div class="hd" aria-hidden="true"><span>Moved by</span><span>Depth</span>${d.full ? "<span>Scaled by</span><span>Voices</span><span>On</span>" : ""}</div><ul>${d.routes.map(row).join("")}</ul>` : '<p class="none">Nothing moves it yet.</p>') +
        (d.sources.length ? `<label class="add"><svg viewBox="0 0 12 12" aria-hidden="true"><path d="M6 1.5v9M1.5 6h9"/></svg>Add a source<select data-add aria-label="Add a source"><option value="">Choose one</option>${opts(d.sources)}</select></label>` : "") + "</div>";
      el.querySelectorAll("li").forEach(fill);
      if (foc) { const q = [...el.querySelectorAll("[aria-label]")].find((x) => x.getAttribute("aria-label") === foc[1]); if (q) q.focus({ preventScroll: true }); }
      now(d.now);
      if (o.said) o.said();
    }
    function now(n) {
      if (dead || !n || n.key !== o.key || !doc) return;
      const q = (c) => el.querySelector(".mk ." + c), d = (c, p) => q(c).setAttribute("d", p);
      d("t", arc(50, A0, A0 + SW)); d("v", arc(50, at(Math.min(n.mid, n.frac)), at(Math.max(n.mid, n.frac)))); d("hand", tick(at(n.frac), 13, 28));
      d("b", n.has ? arc(60, at(n.lo), at(n.hi)) + (n.hi >= 0.999 ? tick(at(1), 55, 65) : "") + (n.lo <= 0.001 ? tick(at(0), 55, 65) : "") : ""); d("pb", n.phas ? arc(66, at(n.plo), at(n.phi)) : "");
      d("vs", n.voices.slice(1).map((f) => tick(at(f), 44, 63)).join("")); d("v0", n.voices.length ? tick(at(n.voices[0]), 44, 63) : "");
      el.querySelector(".mk p b").textContent = n.text; el.querySelector(".mk p span").textContent = n.unit;
      el.querySelector(".cnt").textContent = n.voices.length ? "Now \u00b7 " + (n.voices.length === 1 ? "1 voice" : n.voices.length + " voices") : "Set";
      el.querySelector(".rng").textContent = n.range;
    }
    const of = (e) => { const li = e.target.closest("li"); return li && doc.routes[+li.dataset.i]; };
    el.addEventListener("input", (e) => {
      const r = of(e);
      if (!r || e.target.type !== "range") return;
      const li = e.target.closest("li"); let v = +e.target.value;
      if (!r.key && Math.abs(v) < 1.5) e.target.value = v = 0; // (nothing is easy to find)
      fill(li);
      if (r.key) send({ src: r.src, param: r.key, value: v }); else { r.amount = v / 100; send({ src: r.src, amount: v / 100 }); }
    });
    el.addEventListener("pointerdown", (e) => { if (e.target.type === "range") held = e.target; });
    const free = () => { held = null; }; window.addEventListener("pointerup", free); window.addEventListener("pointercancel", free);
    el.addEventListener("dblclick", (e) => { const r = of(e); if (r && e.target.type === "range" && !r.key) { e.target.value = 0; fill(e.target.closest("li")); send({ src: r.src, amount: 0 }); } });
    el.addEventListener("change", (e) => {
      if (e.target.matches("[data-add]")) { if (e.target.value) send({ src: e.target.value, amount: 0.2 }); return; }
      const r = of(e); if (r && e.target.matches("[data-by]")) send({ src: r.src, by: e.target.value });
    });
    el.addEventListener("click", (e) => {
      const b = e.target.closest("button"); if (!b) return;
      if (b.classList.contains("done")) { o.close(); return; }
      const r = of(e); if (!r) return;
      if ("all" in b.dataset) send({ src: r.src, all: !r.all }); else if ("on" in b.dataset) send({ src: r.src, on: !r.on }); else if ("x" in b.dataset) send({ src: r.src, remove: true });
    });
    const key = (e) => { if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); o.close(); } };
    document.addEventListener("keydown", key, true);
    const away = (e) => { if (!el.contains(e.target)) o.close(); };
    setTimeout(() => { if (!dead) document.addEventListener("pointerdown", away, true); }, 0);
    // the list again now and then: a route made on the panel, on another strip, on the Push
    const look = async () => { if (dead) return; try { if (!held && !busy && !sending && !(document.activeElement && document.activeElement.tagName === "SELECT" && el.contains(document.activeElement))) { const d = await get(); if (!held && !busy && !sending) { if (!doc || JSON.stringify([d.routes, d.sources]) !== JSON.stringify([doc.routes, doc.sources])) { const first = !doc; show(d); if (first) { const b = el.querySelector(".done"); b.focus({ preventScroll: true }); if (el.scrollIntoView && !o.native) el.scrollIntoView({ block: "nearest", behavior: "smooth" }); } } } } } catch (e) { if (!doc) { if (o.say) o.say(String((e && e.message) || e)); o.close(); return; } } again = setTimeout(look, 900); };
    look();
    return {
      el, now,
      places: () => [...el.querySelectorAll("input,select,button")].map((x) => { const r = x.getBoundingClientRect(); return [r.left - 6, r.top - 8, r.width + 12, r.height + 16]; }),
      stop() { dead = true; clearTimeout(again); document.removeEventListener("keydown", key, true); document.removeEventListener("pointerdown", away, true); window.removeEventListener("pointerup", free); window.removeEventListener("pointercancel", free); el.remove(); if (back && back.focus) back.focus({ preventScroll: true }); },
    };
  }
  window.PungMoves = { bar, card };
})();
