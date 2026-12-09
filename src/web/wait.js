// wait.js: every wait on Pung's page, told one way (docs/WAITING.md).
//
// The machine keeps the tasks (GET /api/tasks, task.go and taskboard.go); this page is a view of them, so a reload, a
// second tab and another computer show the same wait. Three classes:
//
//   inline  you can go on: the pressed control becomes its own progress (PungWait.strip, PungWait.run)
//   band    Pung is busy: a band under the bar on every section, as long as the task runs; a control it would collide
//           with stays in sight, quiet, and says what it waits for (data-needs="live" | "instruments")
//   hold    please wait: a panel over the page where the sound stops (Pung, Live or the Push's software restarting):
//           what happens, what is safe already, what not to touch, the steps, the usual time; it cannot be closed while
//           it runs, and ends with the outcome and one button
//
// A status strip is three places in a row: the state (its verb and mark, in its colour), a meter, the figure (mono,
// tabular, right-aligned). Never facts strung together with dots.
window.PungWait = (function () {
  "use strict";
  const esc = (s) => String(s ?? "").replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
  const onPush = () => ["", "push"].includes(document.documentElement.dataset.kind || ""); // (app.js sets it from /api/status)
  let tasks = [], down = false, timer = 0, kept = null, seen = 0;
  const subs = [];
  // outcomes the player has read (by id and words), kept for this tab: a reload does not ask for the same OK again
  const gone = new Set((() => { try { return JSON.parse(sessionStorage.getItem("pung.wait.read") || "[]"); } catch (e) { return []; } })());
  const read = (k) => { gone.add(k); try { sessionStorage.setItem("pung.wait.read", JSON.stringify([...gone].slice(-40))); } catch (e) { /* private mode */ } };

  // ---- time, in the player's words -----------------------------------------------------------------------------
  const clock = (s) => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
  function left(t) {
    if (t.late) return "taking longer than usual, still working";
    if (!t.usual_s) return t.elapsed_s >= 5 ? clock(t.elapsed_s) : "";
    const l = t.usual_s - t.elapsed_s;
    if (l > 90) return `about ${Math.round(l / 60)} min`;
    if (l > 5) return `about ${l} s`;
    return "almost done";
  }
  const running = (t) => t && t.state === "running";
  const key = (t) => t.id + "|" + t.name + "|" + (t.result || "") + "|" + (t.ended || ""); // (which ending: two alike are two)

  // ---- the status strip ------------------------------------------------------------------------------------------
  const mark = { running: '<i class="wt-spin" aria-hidden="true"></i>', done: '<i class="wt-tick" aria-hidden="true">✓</i>',
    failed: '<i class="wt-x" aria-hidden="true">!</i>', waits: '<i class="wt-clock" aria-hidden="true"></i>' };
  // strip: verb (with its mark), meter, figure. o: {state, verb, share (0..1, or null for a moving bar), segs: [n, of],
  // fig}
  function strip(o) {
    const st = o.state || "running";
    let meter = "";
    if (o.segs && o.segs[1] > 1 && o.segs[1] <= 12) {
      const [n, of] = o.segs;
      meter = `<span class="wt-segs" style="--n:${of}">${Array.from({ length: of }, (_, i) => `<i class="${i < n ? "d" : i === n && st === "running" ? "n" : ""}"></i>`).join("")}</span>`;
    } else if (st !== "waits") {
      const share = o.segs && o.segs[1] ? o.segs[0] / o.segs[1] : o.share;
      meter = `<span class="wt-meter s-${st}${share == null && st === "running" ? " moving" : ""}"><i style="width:${share == null ? (st === "running" ? 30 : 100) : Math.round(share * 100)}%"></i></span>`;
    } else meter = `<span class="wt-for">${esc(o.for || "")}</span>`;
    return `<div class="wt-strip" role="status"><span class="wt-state s-${st}">${mark[st] || ""}${esc(o.verb)}</span>${meter}<span class="wt-fig">${esc(o.fig || "")}</span></div>`;
  }
  // stripOf: a task of the board as a strip
  function stripOf(t) {
    const fig = running(t) ? (t.of > 1 ? `${t.n} of ${t.of}` : left(t)) : "just now";
    return strip({ state: t.state, verb: running(t) ? t.name : t.result || t.name, segs: t.of > 1 ? [t.n, t.of] : null, fig });
  }

  // ---- the band ----------------------------------------------------------------------------------------------------
  function band() {
    let el = document.getElementById("wt-band");
    const list = tasks.filter((t) => t.class === "band" && (running(t) || !gone.has(key(t))));
    if (!list.length) { if (el) el.remove(); return; }
    if (!el) {
      el = document.createElement("div");
      el.id = "wt-band";
      el.className = "wt-bands";
      el.setAttribute("aria-live", "polite");
      const main = document.getElementById("main");
      (main || document.body).insertBefore(el, main ? main.firstChild : null);
    }
    const html = list.map((t) => {
      if (!running(t)) {
        return `<div class="wt-band s-${t.state}"><div class="wt-head"><b>${mark[t.state] || ""}${esc(t.result || t.name)}</b>
          <button type="button" class="btn small" data-wt-read="${esc(key(t))}">OK</button></div></div>`;
      }
      const segs = t.of > 1 && t.of <= 12
        ? `<div class="wt-segs" style="--n:${t.of}">${Array.from({ length: t.of }, (_, i) => `<i class="${i < t.n ? "d" : i === t.n ? "n" : ""}"></i>`).join("")}</div>`
        : `<div class="wt-meter s-running${t.of ? "" : " moving"}"><i style="width:${t.of ? Math.round((t.n / t.of) * 100) : 30}%"></i></div>`;
      return `<div class="wt-band s-running"><div class="wt-head"><b>${mark.running}${esc(t.name)}</b><span class="wt-fig">${esc(left(t))}</span></div>
        ${segs}<div class="wt-sub"><span>${t.step ? esc(t.step) : "Pung is busy: everything else goes on"}</span><span class="wt-fig">${t.of > 1 ? `${t.n} of ${t.of}` : ""}</span></div></div>`;
    }).join("");
    if (el.dataset.html !== html) {
      el.innerHTML = html;
      el.dataset.html = html;
      el.querySelectorAll("[data-wt-read]").forEach((b) => (b.onclick = () => { read(b.dataset.wtRead); render(); }));
    }
  }

  // ---- the hold ----------------------------------------------------------------------------------------------------
  function hold() {
    let t = tasks.find((x) => x.class === "hold" && (running(x) || !gone.has(key(x))));
    // Pung itself restarts in an Apply: the hold stays, its step "Starting Pung again" alive, until Pung answers
    if (!t && down && kept && running(kept)) {
      t = { ...kept, elapsed_s: kept.elapsed_s + Math.round((Date.now() - seen) / 1000) };
      const i = (t.steps || []).indexOf("Starting Pung again");
      if (i >= 0) t.at = Math.max(t.at, i), t.step = t.steps[t.at];
    }
    // a hold that vanishes with no outcome said (a Pung just started again, before it has taken its task up) is kept
    // for half a minute, read fast, rather than dropped in the middle of the task
    if (!t && kept && running(kept) && !down && !tasks.some((x) => x.id === kept.id) && Date.now() - seen < 30000) {
      t = { ...kept, elapsed_s: kept.elapsed_s + Math.round((Date.now() - seen) / 1000) };
    } else if (t && running(t)) { kept = t; seen = Date.now(); } else if (!down) kept = null;
    let el = document.getElementById("wt-hold");
    if (!t) { if (el) el.remove(); document.body.classList.remove("wt-holding"); return; }
    if (!el) {
      el = document.createElement("div");
      el.id = "wt-hold";
      el.className = "wt-hold";
      el.setAttribute("role", "alertdialog");
      el.setAttribute("aria-modal", "true");
      el.setAttribute("aria-labelledby", "wt-hold-h");
      document.body.appendChild(el);
    }
    document.body.classList.add("wt-holding");
    const steps = (t.steps || []).map((s, i) => {
      const c = !running(t) ? (t.state === "failed" && i === t.at - 1 ? "x" : "d") : i < t.at ? "d" : i === t.at ? "n" : "";
      return `<li class="${c}"><span class="m" aria-hidden="true"></span>${esc(s)}</li>`;
    }).join("");
    const saved = (t.steps || [])[0] === "Saving your Set" && (t.at > 0 || !running(t));
    const safe = running(t) ? `<div class="wt-safe">${saved ? "<b>Your Set is saved.</b> " : ""}<span class="no">${onPush()
      ? "Don't press anything on the Push until Live is back." : "Keep this page open: it shows when it is done."}</span></div>` : "";
    const usual = t.usual_s ? `usually ${clock(t.usual_s)}` : "";
    const time = running(t) ? `<div class="wt-time"><span>${clock(t.elapsed_s || 0)}</span><span class="${t.late ? "late" : ""}">${t.late ? "taking longer than usual, still working" : usual}</span></div>
      <div class="wt-track"><i style="width:${t.usual_s ? Math.min(100, Math.round(((t.elapsed_s || 0) / t.usual_s) * 100)) : 30}%"></i></div>` : "";
    const end = running(t) ? "" : `<div class="wt-result s-${t.state}">${mark[t.state] || ""}<span>${esc(t.result || (t.state === "done" ? "Done" : "It did not finish"))}</span></div>
      <div class="wt-acts"><button type="button" class="btn primary" data-wt-read="${esc(key(t))}">OK</button></div>`;
    const html = `<div class="wt-card"><h2 id="wt-hold-h">${esc(t.name)}</h2>${steps ? `<ul class="wt-steps">${steps}</ul>` : ""}${safe}${time}${end}</div>`;
    if (el.dataset.html !== html) {
      el.innerHTML = html;
      el.dataset.html = html;
      const ok = el.querySelector("[data-wt-read]");
      if (ok) { ok.onclick = () => { read(ok.dataset.wtRead); render(); }; ok.focus(); }
    }
  }

  // ---- what waits --------------------------------------------------------------------------------------------------
  // a control that needs what a running task holds: disabled, with a strip under it that says what it waits for; given
  // back when the task ends (only what this module took)
  function waits() {
    document.querySelectorAll("[data-needs]").forEach((b) => {
      const needs = b.dataset.needs.split(/\s+/);
      const t = tasks.find((x) => running(x) && x.holds && needs.includes(x.holds));
      let s = b.nextElementSibling && b.nextElementSibling.classList.contains("wt-waits") ? b.nextElementSibling : null;
      if (t) {
        if (!b.disabled) { b.disabled = true; b.dataset.wtTook = "1"; }
        const html = strip({ state: "waits", verb: "Waits", for: "for " + t.name, fig: left(t) });
        if (!s) { s = document.createElement("div"); s.className = "wt-waits"; b.insertAdjacentElement("afterend", s); }
        if (s.innerHTML !== html) s.innerHTML = html;
      } else {
        if (b.dataset.wtTook) { b.disabled = false; delete b.dataset.wtTook; }
        if (s) s.remove();
      }
    });
  }

  function render() {
    band(); hold(); waits();
    subs.forEach((f) => { try { f(tasks, down); } catch (e) { /* a view's fault is its own */ } });
  }

  // ---- reading the board -------------------------------------------------------------------------------------------
  async function poll() {
    clearTimeout(timer);
    try {
      const r = await fetch("/api/tasks", { cache: "no-store" });
      if (!r.ok) throw new Error(String(r.status));
      const j = await r.json();
      tasks = j.tasks || [];
      down = false;
    } catch (e) { down = true; }
    render();
    const busy = tasks.some(running) || !!kept;
    timer = setTimeout(poll, busy ? 500 : document.hidden ? 30000 : 10000);
  }
  document.addEventListener("visibilitychange", () => { if (!document.hidden) poll(); });
  // a press that starts a task is seen at once, not at the next round
  const kick = () => setTimeout(poll, 150);

  // run: a wait the browser has itself (a request): the control says the verb with its mark and cannot be pressed
  // again; it is given back with the outcome. Returns the promise's value.
  async function run(btn, verb, promise) {
    const was = btn ? btn.innerHTML : "";
    if (btn) { btn.disabled = true; btn.classList.add("wt-busy"); btn.innerHTML = `${mark.running}${esc(verb)}…`; }
    try { return await promise; } finally { if (btn) { btn.disabled = false; btn.classList.remove("wt-busy"); btn.innerHTML = was; } kick(); }
  }

  // ---- files sent from this computer ------------------------------------------------------------------------------
  // send: files sent one at a time, said in the status element el as a strip ("Sending Pads.zip", the bytes, "2 of 5");
  // files dropped while some are being sent join the same queue (before, a second drop ran beside the first); closing
  // the page meanwhile is asked about; the outcome is one line, and what was refused a row each (file, why), never a
  // dot-strung list. one(file, progress) does the sending and answers {ok, error, note}. words: {added: (n) => "3 files
  // added"}. Returns when the queue is empty.
  const queues = new WeakMap();
  // boxFor: a strip is a block: beside an inline status line (a span, a paragraph) it gets a box of its own after it
  function boxFor(el) {
    if (el.tagName === "DIV") return el;
    let box = el.nextElementSibling;
    if (!box || !box.classList.contains("wt-send")) { box = document.createElement("div"); box.className = "wt-send"; el.insertAdjacentElement("afterend", box); }
    el.textContent = "";
    el.hidden = true;
    return box;
  }
  // shown: an outcome said again where a view redrew its status line (an instrument's sheet after an upload)
  const shown = (el, q) => { if (el && q && q.html) { const b = boxFor(el); b.innerHTML = q.html; b.hidden = false; } };
  let sending = 0;
  addEventListener("beforeunload", (e) => { if (sending) { e.preventDefault(); e.returnValue = ""; } });
  function send(el, files, one, words) {
    files = Array.from(files || []);
    el = boxFor(el);
    let q = queues.get(el);
    if (q) { q.files.push(...files); q.total += files.length; draw(el, q); return q.done; }
    q = { files, total: files.length, n: 0, ok: 0, notes: [], refused: [], bytes: 0, of: 0, name: "" };
    queues.set(el, q);
    sending++;
    q.done = (async () => {
      try {
        while (q.files.length) {
          const f = q.files.shift();
          q.name = f.name; q.bytes = 0; q.of = f.size || 0;
          draw(el, q);
          let r;
          try { r = await one(f, (b, of) => { q.bytes = b; q.of = of || q.of; draw(el, q); }); } catch (e) { r = { ok: false, error: (e && e.message) || "not sent" }; }
          q.n++;
          if (r && r.ok) { q.ok++; if (r.note) q.notes.push([f.name, r.note]); } else q.refused.push([f.name, (r && r.error) || "not sent"]);
        }
      } finally { sending--; queues.delete(el); }
      const head = strip({ state: q.refused.length && !q.ok ? "failed" : "done", verb: (words && words.added ? words.added(q.ok) : `${q.ok} added`), fig: q.total > 1 ? `${q.ok} of ${q.total}` : "" });
      const rows = q.notes.concat(q.refused.map(([n, why]) => [n, why, true]));
      q.html = head + (rows.length ? `<table class="wt-rows"><tbody>${rows.slice(0, 12).map(([n, w, bad]) => `<tr class="${bad ? "bad" : ""}"><th scope="row">${esc(n)}</th><td>${esc(w)}</td></tr>`).join("")}${rows.length > 12 ? `<tr><th scope="row"></th><td>and ${rows.length - 12} more</td></tr>` : ""}</tbody></table>` : "");
      el.innerHTML = q.html;
      el.hidden = false;
      return q;
    })();
    return q.done;
  }
  const mb = (n) => (n >= 1048576 ? `${(n / 1048576).toFixed(1)} MB` : `${Math.max(1, Math.round(n / 1024))} KB`);
  function draw(el, q) {
    const share = q.of ? q.bytes / q.of : null;
    const fig = q.total > 1 ? `${q.n + 1} of ${q.total}` : q.of ? `${mb(q.bytes)} of ${mb(q.of)}` : "";
    el.innerHTML = strip({ state: "running", verb: `Sending ${q.name}`, share, fig }) +
      `<p class="wt-note">Keep this page open until it is done.${q.files.length ? ` ${q.files.length} more after this one.` : ""}</p>`;
    el.hidden = false;
  }
  // during: a wait the browser has for one answer, said in the status element el as a strip with its seconds, then its
  // outcome there (done: the words for it). Answers the answer.
  async function during(el, verb, promise, done) {
    const box = boxFor(el), t0 = Date.now();
    const show = () => { const sec = Math.round((Date.now() - t0) / 1000); box.innerHTML = strip({ state: "running", verb, share: null, fig: sec >= 2 ? `${sec} s` : "" }); box.hidden = false; };
    show();
    const tick = setInterval(show, 1000);
    let r;
    try { r = await promise; } catch (e) { r = { ok: false, error: (e && e.message) || "" }; } finally { clearInterval(tick); }
    box.innerHTML = r && r.ok !== false ? strip({ state: "done", verb: done ? done(r) : "Done", fig: "just now" })
      : strip({ state: "failed", verb: (r && r.error) || "It did not work", fig: "" });
    return r;
  }

  // upload: one file sent with its progress (XMLHttpRequest: fetch says nothing of bytes sent); the answer's JSON
  function upload(method, url, file, progress) {
    return new Promise((res) => {
      const x = new XMLHttpRequest();
      x.open(method, url);
      x.upload.onprogress = (e) => progress && progress(e.loaded, e.lengthComputable ? e.total : 0);
      x.onload = () => { let j = {}; try { j = JSON.parse(x.responseText || "{}"); } catch (e) { /* none */ } if (x.status >= 400 && j.ok === undefined) j.ok = false; if (!j.error && x.status >= 400) j.error = `the answer was ${x.status}`; res(j); };
      x.onerror = () => res({ ok: false, error: "Pung did not answer" });
      x.send(file);
    });
  }

  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", poll); else poll();
  return {
    get tasks() { return tasks.slice(); },
    held: (what) => tasks.find((t) => running(t) && t.holds === what) || null,
    on: (f) => subs.push(f),
    poll: kick, strip, stripOf, left, run, render, send, upload, shown, during,
  };
})();
