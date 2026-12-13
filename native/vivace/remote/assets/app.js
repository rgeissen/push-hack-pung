// Vivace's page in a host's browser view (Schwung's Remote UI). docs/NATIVE-MODULES.md, "Vivace's page".
//
// What the host gives a page decides its shape. It hands over the plain fields of the engine's state, once and a
// quarter of a second after every write, and nothing else: no question can be asked of the engine. So every
// control's value comes as one field (ui, in params.js' order), what only a load changes comes from a file of the
// engine's under the module's folder (ui_file, fetched when ui_rev moves), and a sound that is still on its way in
// (ui_busy) is asked after again with a write that does nothing (ui_poke). The page never calls resubscribe: the
// host answers that by building this frame anew.
(function () {
  "use strict";
  var VV = window.VV, P = VV.P, L = VV.L, G = VV.G, R = window.schwungRemote;
  var comp = (R && R.component) || "synth", pre = comp + ":";
  var IDX = {};
  P.forEach(function (p, i) { IDX[p[0]] = i; });
  var val = new Float32Array(P.length), known = false;
  var st = {}, live = null, liveRev = -1, fetching = -1;
  var watchers = {};          // key -> the functions that show it
  var held = {};              // key -> until when the page's own hand rules (a drag, and a moment after)
  var SECTIONS = [["sounds", "Sounds", "play"], ["play", "Play", "play"], ["osc", "Osc", "osc"], ["filter", "Filter", "filter"],
                  ["env", "Env", "mod"], ["lfo", "LFO", "mod"], ["fx", "FX", "fx"], ["matrix", "Matrix", "mod"], ["voice", "Voice", "play"]];
  var COLOR = { play: "#ff8a1f", osc: "#aa88ff", filter: "#ffb74d", mod: "#1de9b6", fx: "#6ab7ff" };
  var store = {
    get: function (k, d) { try { var v = localStorage.getItem("vivace." + k); return v === null ? d : JSON.parse(v); } catch (e) { return d; } },
    set: function (k, v) { try { localStorage.setItem("vivace." + k, JSON.stringify(v)); } catch (e) { /* a private window */ } }
  };
  var tab = store.get("tab", "osc"), favs = store.get("favs", {}), onlyFavs = false, bankShown = -1, query = "";
  function $(id) { return document.getElementById(id); }
  function el(tag, cls, text) { var e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; }
  function clamp(x, a, b) { return x < a ? a : x > b ? b : x; }

  // ---- a control's value in the synth's own words ---------------------------------------------
  function textOf(i, v) {
    var p = P[i], lst = p[6] >= 0 ? L[p[6]] : null;
    if (lst) return lst[clamp(Math.round(v - p[4]), 0, lst.length - 1)];
    if (p[3] === "r") return String(Math.round(v));
    var n = Math.round(v);
    return (p[0].indexOf("transpose") >= 0 && n > 0 ? "+" : "") + n + (p[7] ? " " + p[7] : "");
  }
  function seconds(key) {       // a time control, from its own text ("125 ms", "1.04 s")
    var i = IDX[key]; if (i == null) return 0;
    var m = /^([\d.]+)\s*(ms|s)$/.exec(textOf(i, val[i]));
    return m ? parseFloat(m[1]) * (m[2] === "ms" ? 0.001 : 1) : 0;
  }
  function hertz(key) {
    var i = IDX[key]; if (i == null) return 0;
    var m = /^([\d.]+)\s*(k?Hz)$/.exec(textOf(i, val[i]));
    return m ? parseFloat(m[1]) * (m[2] === "kHz" ? 1000 : 1) : 0;
  }
  function v(key) { var i = IDX[key]; return i == null ? 0 : val[i]; }
  function norm(key) { var i = IDX[key]; return i == null ? 0 : (val[i] - P[i][4]) / ((P[i][5] - P[i][4]) || 1); }

  // ---- to and from the engine ----------------------------------------------------------------
  // A Move's host (Schwung's chain host) knows 256 of a module's parameters and no more, and a write of a key it
  // does not know costs the Move a dropout (it reads the module's whole list again inside the audio callback: 47 ms,
  // measured 2026-12-13). So the engine says which parameters its host is told of (ui_nat, one digit a parameter):
  // those are written by their own key, so that the host's modulation and step locks follow; every other goes
  // through the one declared key "ui_set" as "key=value;key=value". Where the engine says nothing (Pung's own
  // page), every parameter is written by its own key.
  var NAT = null;
  function viaSet(key) { return NAT !== null && IDX[key] != null && NAT.charAt(IDX[key]) !== "1"; }
  var out = {}, outTimer = null;
  function flush() {
    outTimer = null;
    var carried = "";
    for (var k in out) {
      if (!viaSet(k)) { R.setParam(pre + k, out[k]); continue; }
      var one = k + "=" + out[k];
      if (carried && carried.length + 1 + one.length > 200) { R.setParam(pre + "ui_set", carried); carried = ""; }
      carried += (carried ? ";" : "") + one;
    }
    if (carried) R.setParam(pre + "ui_set", carried);
    out = {};
    for (var r in rtOut) { R.setParam(pre + r.slice(0, r.indexOf(":")), rtOut[r]); }
    rtOut = {};
  }
  function send(key, x) {       // the page shows it at once; the engine hears it thirty times a second at most
    var i = IDX[key], p = P[i];
    x = clamp(x, p[4], p[5]);
    if (p[3] !== "p" && p[3] !== "r") x = Math.round(x);
    if (val[i] === x) return;
    val[i] = x;
    held[key] = Date.now() + 600;
    show(key);
    out[key] = p[3] === "p" ? x.toFixed(2) : String(Math.round(x));
    if (!outTimer) outTimer = setTimeout(flush, 33);
  }
  function show(key) { (watchers[key] || []).forEach(function (f) { f(); }); }
  function watch(keys, f) { keys.forEach(function (k) { (watchers[k] = watchers[k] || []).push(f); }); }
  var poke = 0, pokeTimers = [];
  function askAgain(delays) {   // a write that does nothing makes the host read the state again
    pokeTimers.forEach(clearTimeout);
    pokeTimers = delays.map(function (ms) { return setTimeout(function () { R.setParam(pre + "ui_poke", ++poke); }, ms); });
  }
  function take(params) {
    var all = false, now = Date.now();
    for (var full in params) {
      if (full.indexOf(pre) !== 0) continue;
      var k = full.slice(pre.length), x = params[full];
      if (k === "ui") {
        var a = String(x).split(",");
        if (a.length === P.length) {
          for (var i = 0; i < a.length; i++) if (!(held[P[i][0]] > now)) val[i] = parseFloat(a[i]) || 0;
          known = all = true;
        }
      } else if (IDX[k] != null) {
        if (!(held[k] > now)) { val[IDX[k]] = parseFloat(x) || 0; if (!all) show(k); }
      } else st[k] = x;
    }
    if (typeof st.ui_nat === "string" && st.ui_nat.length === P.length) NAT = st.ui_nat;
    if (all) for (var key in watchers) show(key);
    takeUiMod();
    var rev = parseInt(st.ui_rev, 10);
    if (st.ui_file && rev >= 0 && rev !== liveRev && rev !== fetching) fetchLive(rev);
    if (String(st.ui_busy) === "1") askAgain([400, 900, 1600, 2600, 4000]);
    else if (expect && st.name === expect.name && (liveRev === rev || expect.bank < 0)) expect = null;
    head();
    if (all && !built) build();
  }
  function fetchLive(rev) {
    fetching = rev;
    fetch(st.ui_file + "?r=" + rev, { cache: "no-store" }).then(function (r) { return r.json(); }).then(function (d) {
      live = d; liveRev = rev; fetching = -1;
      if (bankShown < 0 || expect) bankShown = d.bank >= 0 ? d.bank : 0;
      expect = null;
      head(); liveChanged();
    }).catch(function () { fetching = -1; setTimeout(function () { if (liveRev !== rev) fetchLive(rev); }, 800); });
  }

  // ---- the head ------------------------------------------------------------------------------
  var expect = null;            // the sound asked for, until the engine says it has it
  var drops0 = -1;              // the engine's dropouts when this page first heard of them
  function head() {
    var info = (live && live.info) || {};
    var name = expect ? expect.name : (st.name || info.preset_name || "");
    $("sound-name").textContent = name || " ";
    var bank = live && live.banks && live.banks[expect ? expect.bank : live.bank];
    var sub = [bank && bank.name, !expect && info.author, !expect && info.preset_style].filter(Boolean).join("  ·  ");
    $("sound-sub").textContent = sub || " ";
    var s = $("status"), heldTo = parseInt(st.ui_held, 10) || 0;
    s.textContent = "";
    var dbg = String(st.ui_dbg || "").split(","), drops = parseInt(dbg[0], 10) || 0;
    if (drops0 < 0 && dbg.length > 1) drops0 = drops;
    $("status").title = dbg.length > 5 ? "Dropouts since Vivace was loaded: " + drops + ". Longest block " + (dbg[1] / 1000).toFixed(1) + " ms, " + dbg[2] +
      "% of real time while a voice sounds, the host takes " + dbg[3] + " frames at a time, " + (dbg[4] < 0 ? "none taken since" : dbg[4] + " were ready at the least") + ", " + dbg[5] + " are kept." : "";
    if (String(st.ui_busy) === "1" || expect) s.appendChild(el("span", "busy", "Loading"));
    else if (drops0 >= 0 && drops > drops0) s.appendChild(el("span", "held", (drops - drops0) + (drops - drops0 === 1 ? " dropout" : " dropouts")));
    else if (heldTo > 0) {
      var h = el("span", "held", "Held to " + heldTo + " voices");
      h.title = "This sound asks for more than this machine can play at once, so it plays with " + heldTo + " voices instead of dropping out.";
      s.appendChild(h);
    }
  }
  function place() { return live ? { b: live.bank, n: live.preset } : null; }
  function load(b, n) {
    var bank = live && live.banks[b];
    if (!bank || n < 0 || n >= bank.sounds.length) return;
    expect = { bank: b, n: n, name: bank.sounds[n] };
    live.bank = b; live.preset = n;
    R.setParam(pre + "load", b + ":" + n);
    askAgain([350, 800, 1400, 2200, 3200, 4500, 6000]);
    var asked = expect;
    setTimeout(function () { if (expect === asked) { expect = null; head(); } }, 9000);   // (a load that never came: say what is there)
    head(); if (tab === "sounds") drawSounds();
  }
  function stepSound(d) {
    var at = place(); if (!at || at.b < 0) return;
    var n = live.banks[at.b].sounds.length;
    if (n) load(at.b, (at.n + d + n) % n);
  }

  // ---- the controls ---------------------------------------------------------------------------
  var A0 = -225, A1 = 45;       // a knob's sweep, degrees (0 points right)
  function pt(r, deg) { var a = deg * Math.PI / 180; return (24 + r * Math.cos(a)).toFixed(2) + " " + (24 + r * Math.sin(a)).toFixed(2); }
  function arc(r, a, b) {
    if (Math.abs(b - a) < 0.5) return "";
    if (b < a) { var t = a; a = b; b = t; }
    return "M" + pt(r, a) + " A" + r + " " + r + " 0 " + (b - a > 180 ? 1 : 0) + " 1 " + pt(r, b);
  }
  function knob(key) {
    var i = IDX[key], p = P[i], lo = p[4], hi = p[5], bipolar = lo < 0 && -lo === hi;
    var NS = "http://www.w3.org/2000/svg";
    var svg = document.createElementNS(NS, "svg");
    svg.setAttribute("viewBox", "0 0 48 48"); svg.setAttribute("class", "knob"); svg.setAttribute("tabindex", "0");
    svg.setAttribute("role", "slider"); svg.setAttribute("aria-label", p[1]);
    svg.innerHTML = '<path class="trk" d="' + arc(19, A0, A1) + '"/><path class="arc"/><circle class="cap" cx="24" cy="24" r="13.5"/><line class="ptr"/>';
    var arcEl = svg.querySelector(".arc"), ptr = svg.querySelector(".ptr");
    function draw() {
      var t = (val[i] - lo) / ((hi - lo) || 1), a = A0 + (A1 - A0) * t;
      arcEl.setAttribute("d", bipolar ? arc(19, (A0 + A1) / 2, a) : arc(19, A0, a));
      var q = pt(12, a).split(" "), q0 = pt(6.5, a).split(" ");
      ptr.setAttribute("x1", q0[0]); ptr.setAttribute("y1", q0[1]); ptr.setAttribute("x2", q[0]); ptr.setAttribute("y2", q[1]);
      svg.setAttribute("aria-valuetext", textOf(i, val[i]));
    }
    var y0 = 0, v0 = 0, dragging = false;
    svg.addEventListener("pointerdown", function (e) {
      dragging = true; y0 = e.clientY; v0 = val[i]; svg.setPointerCapture(e.pointerId); svg.classList.add("drag"); e.preventDefault(); svg.focus();
    });
    svg.addEventListener("pointermove", function (e) {
      if (!dragging) return;
      held[key] = Date.now() + 600;
      send(key, v0 + (y0 - e.clientY) * (hi - lo) / (e.shiftKey ? 1600 : 180));
    });
    function up() { dragging = false; svg.classList.remove("drag"); }
    svg.addEventListener("pointerup", up); svg.addEventListener("pointercancel", up);
    svg.addEventListener("wheel", function (e) {
      if (document.activeElement !== svg) return;   // a wheel over the page scrolls the page
      e.preventDefault(); send(key, val[i] + (e.deltaY < 0 ? 1 : -1) * stepOf(p) * (e.shiftKey ? 0.1 : 1));
    }, { passive: false });
    svg.addEventListener("keydown", function (e) {
      var s = stepOf(p), d = { ArrowUp: s, ArrowRight: s, ArrowDown: -s, ArrowLeft: -s, PageUp: s * 8, PageDown: -s * 8 }[e.key];
      if (e.key === "Home") send(key, lo); else if (e.key === "End") send(key, hi); else if (d) send(key, val[i] + d); else return;
      e.preventDefault();
    });
    svg.addEventListener("dblclick", function () { if (bipolar) send(key, 0); });
    watch([key], draw); draw();
    return svg;
  }
  function stepOf(p) { return p[3] === "r" ? (p[5] - p[4]) / 128 : 1; }
  function control(key, wide, full) {   // full: its short name is another control's too in this card
    var i = IDX[key], p = P[i], c = el("div", "c" + (wide ? " wide" : "")), lst = p[6] >= 0 ? L[p[6]] : null;
    var lab = el("div", "l", full ? p[1].replace(/ (On|Output|Key Track|Delay)$/, "") || p[1] : p[2] || p[1]); lab.title = p[1]; c.appendChild(lab);
    if ((p[3] === "e" || p[3] === "t") && lst && lst.length === 2 && lst[0] === "Off") {
      var sw = el("button", "sw"); sw.setAttribute("role", "switch"); sw.setAttribute("aria-label", p[1]);
      sw.addEventListener("click", function () { send(key, val[i] > p[4] ? p[4] : p[5]); });
      var tx = el("div", "v");
      watch([key], function () { var on = val[i] > p[4]; sw.setAttribute("aria-checked", on ? "true" : "false"); tx.textContent = on ? "On" : "Off"; });
      c.appendChild(sw); c.appendChild(tx);
    } else if (p[3] === "e" || p[3] === "t") {
      var w = el("div", "selw"), sel = el("select"); sel.setAttribute("aria-label", p[1]);
      lst.forEach(function (name, n) { var o = el("option", null, name); o.value = n + p[4]; sel.appendChild(o); });
      sel.addEventListener("change", function () { send(key, parseInt(sel.value, 10)); });
      watch([key], function () { sel.value = String(Math.round(val[i])); });
      w.appendChild(sel); c.appendChild(w); c.classList.add("wide");
    } else {
      c.appendChild(knob(key));
      var t = el("div", "v");
      watch([key], function () { t.textContent = textOf(i, val[i]); });
      c.appendChild(t);
    }
    return c;
  }

  // ---- the pictures --------------------------------------------------------------------------
  var pics = [];
  function picture(cls, keys, paint) {
    var cv = el("canvas", "pic" + (cls ? " " + cls : "")), due = false;
    function draw() {
      due = false;
      var w = cv.clientWidth, h = cv.clientHeight, d = window.devicePixelRatio || 1;
      if (!w || !h) return;
      if (cv.width !== Math.round(w * d) || cv.height !== Math.round(h * d)) { cv.width = Math.round(w * d); cv.height = Math.round(h * d); }
      var g = cv.getContext("2d");
      g.setTransform(d, 0, 0, d, 0, 0); g.clearRect(0, 0, w, h); g.lineJoin = "round"; g.lineCap = "round";
      paint(g, w, h);
    }
    function later() { if (!due) { due = true; requestAnimationFrame(draw); } }
    watch(keys, later); pics.push(later);
    return cv;
  }
  function label(g, s, x, y, color, align) {
    g.font = '10px "Plex Mono", ui-monospace, monospace'; g.fillStyle = color || "#8a8d90"; g.textAlign = align || "left"; g.fillText(s, x, y);
  }
  function wavePic(n, color, note) {
    var keys = ["osc_" + n + "_wave_frame", "osc_" + n + "_on"];
    return picture("tall", keys, function (g, w, h) {
      var t = live && live.wave && live.wave.tables && live.wave.tables[n - 1];
      if (!t || !t.w) { label(g, "NO TABLE", w / 2, h / 2 + 3, "#5c5f62", "center"); return; }
      var k = t.k, on = v("osc_" + n + "_on") > 0, at = Math.round(clamp(v("osc_" + n + "_wave_frame") / 256, 0, 1) * (k - 1));
      var dx = k > 1 ? Math.min(5, (w * 0.28) / (k - 1)) : 0, dy = k > 1 ? Math.min(3.2, (h * 0.42) / (k - 1)) : 0;
      var ww = w - 20 - dx * (k - 1), hh = h - 22 - dy * (k - 1), amp = hh / 2;
      function frame(f, stroke, width) {
        var x0 = 10 + dx * f, y0 = h - 11 - dy * f - amp;
        g.beginPath();
        for (var i = 0; i < 64; i++) {
          var s = (parseInt(t.w.substr((f * 64 + i) * 2, 2), 16) - 128) / 127;
          var x = x0 + ww * i / 63, y = y0 - s * amp * 0.92;
          if (i) g.lineTo(x, y); else g.moveTo(x, y);
        }
        g.strokeStyle = stroke; g.lineWidth = width; g.stroke();
      }
      for (var f = k - 1; f >= 0; f--) if (f !== at) frame(f, on ? "rgba(170,136,255,0.22)" : "rgba(140,140,140,0.16)", 1);
      frame(at, on ? color : "#5c5f62", 1.8);
      note.textContent = k > 1 ? "Frame " + Math.round(v("osc_" + n + "_wave_frame")) + " of 256" : "One frame";
    });
  }
  function filterPic(n, color, note) {
    var b = "filter_" + n + "_", keys = ["type", "cutoff", "resonance", "blend", "on"].map(function (k) { return b + k; });
    return picture("", keys, function (g, w, h) {
      var type = Math.round(v(b + "type")), on = v(b + "on") > 0, fc = hertz(b + "cutoff") || 1000;
      var q = 0.6 + Math.pow(norm(b + "resonance"), 1.6) * 14, blend = norm(b + "blend") * 2, style = type % 5;
      var fmin = Math.log(16), fmax = Math.log(21000);
      function X(f) { return 8 + (w - 16) * (Math.log(f) - fmin) / (fmax - fmin); }
      g.strokeStyle = "#2a2e32"; g.lineWidth = 1;
      [100, 1000, 10000].forEach(function (f) { g.beginPath(); g.moveTo(X(f), 6); g.lineTo(X(f), h - 6); g.stroke(); });
      note.textContent = textOf(IDX[b + "type"], type) + "  \u00b7  " + textOf(IDX[b + "cutoff"], v(b + "cutoff"));
      if (type >= 20) { label(g, textOf(IDX[b + "type"], type).toUpperCase(), w / 2, h / 2 + 3, on ? color : "#5c5f62", "center"); return; }
      function mag(f) {
        var x = f / fc, d = Math.sqrt(Math.pow(1 - x * x, 2) + Math.pow(x / q, 2)) || 1e-9;
        var lp = 1 / d, hp = x * x / d, bp = (x / q) / d, no = Math.abs(1 - x * x) / d, m;
        function mix(a, c, t) { return a + (c - a) * t; }
        if (style === 2) m = blend < 1 ? mix(lp, no, blend) : mix(no, hp, blend - 1);
        else if (style === 3) { var s = 1 + blend * 0.9, x1 = x * s, x2 = x / s;
          m = Math.abs(1 - x1 * x1) / Math.sqrt(Math.pow(1 - x1 * x1, 2) + Math.pow(x1 / q, 2)) * Math.abs(1 - x2 * x2) / Math.sqrt(Math.pow(1 - x2 * x2, 2) + Math.pow(x2 / q, 2)); }
        else if (style === 4) m = blend < 1 ? mix(bp, bp + 0.5, blend) : mix(bp + 0.5, no, blend - 1);
        else { m = blend < 1 ? mix(lp, bp, blend) : mix(bp, hp, blend - 1); if (style === 1) m = m * m / Math.max(1, q * 0.5); }
        return m;
      }
      var line = new Path2D(), area = new Path2D(), pen = false, lastX = 8;   // under the picture's floor nothing is drawn
      area.moveTo(8, h);
      for (var i = 0; i <= w - 16; i += 2) {
        var f = Math.exp(fmin + (fmax - fmin) * i / (w - 16)), db = 20 * Math.log10(Math.max(1e-5, mag(f)));
        var y = Math.max(4, h * 0.42 - db * (h / 84)), x = 8 + i;
        area.lineTo(x, Math.min(y, h)); lastX = x;
        if (y > h - 3) { pen = false; continue; }
        if (pen) line.lineTo(x, y); else line.moveTo(x, y);
        pen = true;
      }
      area.lineTo(lastX, h); area.closePath();
      g.fillStyle = on ? "rgba(255,183,77,0.10)" : "rgba(140,140,140,0.06)"; g.fill(area);
      g.strokeStyle = on ? color : "#5c5f62"; g.lineWidth = 1.8; g.stroke(line);
    });
  }
  function envPic(n, color, note) {
    var b = "env_" + n + "_", parts = ["delay", "attack", "hold", "decay", "sustain", "release", "attack_power", "decay_power", "release_power"];
    return picture("", parts.map(function (k) { return b + k; }), function (g, w, h) {
      var t = [seconds(b + "delay"), seconds(b + "attack"), seconds(b + "hold"), seconds(b + "decay"), 0, seconds(b + "release")];
      var sus = norm(b + "sustain"), total = t[0] + t[1] + t[2] + t[3] + t[5];
      var span = Math.max(total / 0.82, 0.05), hold = span - total;   // the held note: what is left of the width
      var x = 8, top = 10, bot = h - 10, W = w - 16;
      function sx(sec) { return W * sec / span; }
      function curve(x0, x1, y0, y1, pw) {
        var k = -pw * 0.4;     // the synth's "power": 0 a straight line
        for (var i = 1; i <= 24; i++) {
          var u = i / 24, s = Math.abs(k) < 0.01 ? u : (Math.exp(k * u) - 1) / (Math.exp(k) - 1);
          g.lineTo(x0 + (x1 - x0) * u, y0 + (y1 - y0) * s);
        }
      }
      var ys = bot - (bot - top) * sus, pa = (v(b + "attack_power")), pd = v(b + "decay_power"), pr = v(b + "release_power");
      var pmin = P[IDX[b + "attack_power"]][4], pmid = (pmin + P[IDX[b + "attack_power"]][5]) / 2, psc = 20 / (pmid - pmin || 1);
      g.beginPath(); g.moveTo(x, bot);
      var xa = x + sx(t[0]); g.lineTo(xa, bot);
      var xb = xa + sx(t[1]); curve(xa, xb, bot, top, (pa - pmid) * psc);
      var xc = xb + sx(t[2]); g.lineTo(xc, top);
      var xd = xc + sx(t[3]); curve(xc, xd, top, ys, (pd - pmid) * psc);
      var xe = xd + sx(hold); g.lineTo(xe, ys);
      var xf = xe + sx(t[5]); curve(xe, xf, ys, bot, (pr - pmid) * psc);
      g.strokeStyle = color; g.lineWidth = 1.8; g.stroke();
      g.lineTo(x, bot); g.closePath(); g.fillStyle = "rgba(29,233,182,0.09)"; g.fill();
      g.strokeStyle = "#3a3e42"; g.lineWidth = 1; g.setLineDash([2, 3]);
      g.beginPath(); g.moveTo(xe, top - 2); g.lineTo(xe, bot); g.stroke(); g.setLineDash([]);
      note.textContent = (total >= 1 ? total.toFixed(2) + " s" : Math.round(total * 1000) + " ms") + " and the note";
    });
  }
  var SHAPES = {
    triangle: function (u) { return u < 0.5 ? u * 2 : 2 - u * 2; }, sin: function (u) { return 0.5 - 0.5 * Math.cos(u * 2 * Math.PI); },
    "saw up": function (u) { return u; }, "saw down": function (u) { return 1 - u; }, square: function (u) { return u < 0.5 ? 1 : 0; }
  };
  SHAPES.sine = SHAPES.sin; SHAPES.saw = SHAPES["saw up"]; SHAPES.ramp = SHAPES["saw up"];
  function lfoPic(n, color, note) {
    var b = "lfo_" + n + "_";
    return picture("", [b + "phase", b + "sync", b + "frequency", b + "tempo"], function (g, w, h) {
      var name = (live && live.lfos && live.lfos[n - 1]) || "", f = SHAPES[String(name).toLowerCase()];
      var sync = Math.round(v(b + "sync")), rate = sync === 0 ? textOf(IDX[b + "frequency"], v(b + "frequency")) : textOf(IDX[b + "tempo"], v(b + "tempo"));
      note.textContent = (name ? name + "  \u00b7  " : "") + rate;
      if (!f) { label(g, String(name || "SHAPE").toUpperCase(), w / 2, h / 2 + 3, color, "center"); label(g, "ITS OWN SHAPE", w / 2, h / 2 + 17, "#5c5f62", "center"); return; }
      var ph = norm(b + "phase");
      g.beginPath();
      for (var i = 0; i <= w - 16; i++) {
        var u = (i / (w - 16) * 2 + ph) % 1, y = h - 12 - f(u) * (h - 28);
        if (i) g.lineTo(8 + i, y); else g.moveTo(8 + i, y);
      }
      g.strokeStyle = color; g.lineWidth = 1.8; g.stroke();
    });
  }

  // ---- the sections --------------------------------------------------------------------------
  var built = false, panes = {};
  function card(page, color) {
    var c = el("section", "card"), h = el("h2", null, page[1]), keys = page[2].filter(Boolean), m;
    c.style.setProperty("--acc", color); c.appendChild(h);
    var more = el("span", "more"); h.appendChild(more);
    if ((m = /^Osc (\d)$/.exec(page[1]))) {
      c.appendChild(wavePic(+m[1], color, more));
      c.appendChild(tablePicker(+m[1]));
      onOff(c, "osc_" + m[1] + "_on");
    } else if ((m = /^Filter (\d)$/.exec(page[1]))) { c.appendChild(filterPic(+m[1], color, more)); onOff(c, "filter_" + m[1] + "_on"); }
    else if ((m = /^Env (\d)$/.exec(page[1]))) c.appendChild(envPic(+m[1], color, more));
    else if ((m = /^LFO (\d)$/.exec(page[1]))) c.appendChild(lfoPic(+m[1], color, more));
    else if (IDX[keys[0]] != null && /_on$/.test(keys[0]) && page[0] === "fx") onOff(c, keys[0]);
    var grid = el("div", "ctl"), shorts = {};
    keys.forEach(function (k) { if (IDX[k] != null) { var s = P[IDX[k]][2]; shorts[s] = (shorts[s] || 0) + 1; } });
    keys.forEach(function (k) { if (IDX[k] != null) grid.appendChild(control(k, false, shorts[P[IDX[k]][2]] > 1)); });
    c.appendChild(grid);
    return c;
  }
  function onOff(c, key) {
    if (IDX[key] == null) return;
    watch([key], function () { c.classList.toggle("off", !(v(key) > 0)); });
  }
  var liveFns = [];
  function liveWatch(f) { liveFns.push(f); f(); }
  function liveChanged() {
    liveFns.forEach(function (f) { f(); });
    pics.forEach(function (f) { f(); });
    if (tab === "sounds") drawSounds();
    if (tab === "matrix") drawRoutes();
    macroNames();
  }
  function tablePicker(n) {
    var w = el("div", "selw"), sel = el("select"); sel.setAttribute("aria-label", "Osc " + n + " wavetable");
    w.style.margin = "0 0 8px";
    function fill() {
      var lib = live && live.wt_lib && live.wt_lib.categories, cur = (live && live.tables && live.tables[n - 1]) || "";
      sel.textContent = "";
      var first = el("option", null, cur ? "Table: " + cur : "Choose a wavetable"); first.value = ""; sel.appendChild(first);
      (lib || []).forEach(function (cat, ci) {
        var og = document.createElement("optgroup"); og.label = cat.name;
        cat.tables.forEach(function (t, ti) { var o = el("option", null, t); o.value = (ci + 1) + ":" + ti; og.appendChild(o); });
        sel.appendChild(og);
      });
      sel.value = "";
    }
    sel.addEventListener("change", function () {
      if (!sel.value) return;
      var a = sel.value.split(":");
      R.setParam(pre + "osc_" + n + "_wt_class", a[0]); R.setParam(pre + "osc_" + n + "_wt", a[1]);
      askAgain([300, 700, 1300, 2200]);
    });
    liveWatch(fill); w.appendChild(sel);
    return w;
  }
  var macroLabels = [];
  function macroNames() {
    var info = (live && live.info) || {};
    macroLabels.forEach(function (l, i) { var nm = info["macro" + (i + 1)]; l.textContent = nm && !/^MACRO \d$/i.test(nm) ? nm : "Macro " + (i + 1); });
  }
  function build() {
    built = true;
    var tabs = $("tabs"), main = $("main");
    main.textContent = "";
    SECTIONS.forEach(function (s) {
      var b = el("button", "tab", s[1]); b.setAttribute("role", "tab"); b.dataset.tab = s[0]; b.style.setProperty("--tabc", COLOR[s[2]]);
      b.addEventListener("click", function () { go(s[0]); });
      tabs.appendChild(b);
      var pane = el("div", s[0] === "sounds" ? "sounds" : s[0] === "matrix" ? "" : "cards"); pane.hidden = true; pane.dataset.pane = s[0];
      if (s[0] !== "sounds") G.forEach(function (page) { if (page[0] === s[0] && s[0] !== "matrix") pane.appendChild(card(page, COLOR[s[2]])); });
      panes[s[0]] = pane; main.appendChild(pane);
    });
    panes.play.querySelectorAll(".c .l").forEach(function (l, i) { if (i < 4) macroLabels.push(l); });
    for (var key in watchers) show(key);
    go(panes[tab] ? tab : "osc");
    liveChanged();
  }
  function go(t) {
    tab = t; store.set("tab", t);
    for (var k in panes) panes[k].hidden = k !== t;
    document.querySelectorAll(".tab").forEach(function (b) { b.setAttribute("aria-selected", b.dataset.tab === t ? "true" : "false"); });
    if (t === "sounds") drawSounds();
    if (t === "matrix") drawRoutes();
    requestAnimationFrame(function () { pics.forEach(function (f) { f(); }); });
  }

  // ---- the network, where Pung runs on this Move --------------------------------------------------------
  // Pung Sync beside Schwung answers on this Move's port 7720 and lets a page of Schwung's manager ask it for the
  // network's sounds (src/schwungslots.go, sitecors.go). Only Vivace's are asked for: a sound for another instrument
  // is no sound here. Taken, it lands among the host's presets for Vivace (the Library bank) and is loaded by name.
  var NET = { ok: false, base: "", index: "", shares: true, objs: [], total: 0, q: "", sort: "rank", cert: true, busy: false, err: "", gen: 0, audio: null, playing: "" };
  function netBase() { return location.protocol + "//" + location.hostname + ":7720"; }
  function netCall(path, body) {
    return fetch(NET.base + path, body ? { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) } : {})
      .then(function (r) { return r.json().catch(function () { return { ok: false, error: r.statusText }; }).then(function (j) { if (!r.ok) j.ok = false; return j; }); });
  }
  function netProbe() {
    NET.base = netBase();
    netCall("/api/network").then(function (v) {
      if (!v || v.ok === false || !v.member) return;
      NET.ok = true; NET.index = String(v.index_url || "").replace(/\/+$/, ""); NET.shares = !!(v.shares && v.shares.presets);
      if (tab === "sounds") drawSounds();
    }).catch(function () { /* no Pung here, or an older one: no Network bank */ });
  }
  function netFind() {
    var gen = ++NET.gen; NET.busy = true; NET.err = "";
    var p = "kind=preset&module=vivace&limit=200&sort=" + NET.sort + (NET.cert ? "&certified=1" : "") + (NET.q ? "&q=" + encodeURIComponent(NET.q) : "");
    netCall("/api/network/find?" + p).then(function (v) {
      if (gen !== NET.gen) return;
      NET.busy = false;
      if (v.ok === false) { NET.err = v.error || "The network did not answer"; NET.objs = []; }
      else { NET.objs = (v.objects || []).filter(function (o) { return o.module === "vivace"; }); NET.total = v.total || NET.objs.length; }
      if (tab === "sounds" && bankShown === NETBANK) drawSounds();
    }).catch(function () { if (gen === NET.gen) { NET.busy = false; NET.err = "The network did not answer"; drawSounds(); } });
  }
  function netHear(o, btn) {
    if (!NET.audio) { NET.audio = new Audio(); NET.audio.addEventListener("ended", function () { NET.playing = ""; drawSounds(); }); }
    if (NET.playing === o.id) { NET.audio.pause(); NET.playing = ""; drawSounds(); return; }
    NET.audio.src = NET.index + "/v1/index/clip/" + encodeURIComponent(o.id) + ".aac";
    NET.audio.play().then(function () { NET.playing = o.id; drawSounds(); }).catch(function () { NET.playing = ""; if (btn) btn.textContent = "–"; });
  }
  function netTake(o, btn) {
    btn.disabled = true; btn.textContent = o.here ? "Loading" : "Taking";
    netCall("/api/network/take", { kind: "preset", id: o.id }).then(function (v) {
      if (v.ok === false) { btn.disabled = false; btn.textContent = "Not now"; btn.title = v.error || ""; return; }
      o.here = true;
      expect = { bank: -1, n: -1, name: v.name };
      R.setParam(pre + "load_library", v.name);
      askAgain([500, 1100, 1800, 2600, 3600, 5000, 7000]);
      var asked = expect;
      setTimeout(function () { if (expect === asked) { expect = null; head(); } }, 10000);
      head(); drawSounds();
    }).catch(function () { btn.disabled = false; btn.textContent = "Not now"; });
  }
  var NETBANK = 1000;   // (the Network's place among the banks: never a bank of the engine's)

  // ---- the sounds ----------------------------------------------------------------------------
  function favKey(b, name) { return (live.banks[b] ? live.banks[b].name : "") + "/" + name; }
  function drawSounds() {
    var pane = panes.sounds; if (!pane) return;
    if (!live || !live.banks) { pane.textContent = ""; pane.appendChild(el("div", "wait", "Reading the sounds")); return; }
    if (bankShown !== NETBANK && (bankShown < 0 || bankShown >= live.banks.length)) bankShown = live.bank >= 0 ? live.bank : 0;
    if (bankShown === NETBANK && !NET.ok) bankShown = live.bank >= 0 ? live.bank : 0;
    var keep = pane.querySelector("input"), focused = keep && document.activeElement === keep, caret = keep ? keep.selectionStart : 0;
    pane.textContent = "";
    var banks = el("div", "banks");
    live.banks.forEach(function (b, i) {
      var bt = el("button", "bank", b.name); bt.appendChild(el("span", null, String(b.sounds.length)));
      bt.setAttribute("aria-selected", i === bankShown && !query && !onlyFavs ? "true" : "false");
      bt.addEventListener("click", function () { bankShown = i; query = ""; onlyFavs = false; drawSounds(); });
      banks.appendChild(bt);
    });
    if (NET.ok) {
      var nb = el("button", "bank net", "Network"); nb.appendChild(el("span", null, NET.objs.length ? String(NET.total) : ""));
      nb.title = "Vivace's sounds from every player who shares theirs, through Pung on this Move";
      nb.setAttribute("aria-selected", bankShown === NETBANK ? "true" : "false");
      nb.addEventListener("click", function () { bankShown = NETBANK; query = ""; onlyFavs = false; if (!NET.objs.length && !NET.busy) netFind(); drawSounds(); });
      banks.appendChild(nb);
    }
    if (bankShown === NETBANK) {
      pane.appendChild(banks); pane.appendChild(netList(keep && focused, caret));
      return;
    }
    var list = el("div", "list"), find = el("div", "find"), inp = el("input");
    inp.type = "search"; inp.placeholder = "Find a sound in every bank"; inp.value = query; inp.setAttribute("aria-label", "Find a sound");
    inp.addEventListener("input", function () { query = inp.value; drawSounds(); });
    var fb = el("button", "favs", "★ Kept"); fb.setAttribute("aria-pressed", onlyFavs ? "true" : "false");
    fb.addEventListener("click", function () { onlyFavs = !onlyFavs; drawSounds(); });
    var rows = el("div", "rows"), q = query.trim().toLowerCase(), n = 0, cur = place();
    live.banks.forEach(function (b, bi) {
      if (!q && !onlyFavs && bi !== bankShown) return;
      b.sounds.forEach(function (name, si) {
        if (q && name.toLowerCase().indexOf(q) < 0) return;
        if (onlyFavs && !favs[favKey(bi, name)]) return;
        n++;
        var r = el("div", "row" + (cur && cur.b === bi && cur.n === si ? " cur" : "")), goB = el("button", "go", name);
        goB.title = name + (q || onlyFavs ? "  (" + b.name + ")" : "");
        goB.addEventListener("click", function () { load(bi, si); });
        var star = el("button", "star", "★"), fk = favKey(bi, name);
        star.setAttribute("aria-pressed", favs[fk] ? "true" : "false"); star.setAttribute("aria-label", "Keep " + name);
        star.addEventListener("click", function () { if (favs[fk]) delete favs[fk]; else favs[fk] = 1; store.set("favs", favs); star.setAttribute("aria-pressed", favs[fk] ? "true" : "false"); });
        r.appendChild(goB); r.appendChild(star); rows.appendChild(r);
      });
    });
    if (!n) rows.appendChild(el("div", "none", q ? "No sound of that name" : onlyFavs ? "Nothing kept yet: the star beside a sound keeps it" : "This bank is empty"));
    find.appendChild(inp); find.appendChild(fb); find.appendChild(el("span", "cnt", n + (n === 1 ? " sound" : " sounds")));
    list.appendChild(find); list.appendChild(rows);
    pane.appendChild(banks); pane.appendChild(list);
    if (focused) { inp.focus(); try { inp.setSelectionRange(caret, caret); } catch (e) { /* a search field that will not */ } }
  }

  function netList(refocus, caret) {
    var list = el("div", "list"), find = el("div", "find"), inp = el("input");
    inp.type = "search"; inp.placeholder = "Find a sound in the network"; inp.value = NET.q; inp.setAttribute("aria-label", "Find a sound in the network");
    var t = 0;
    inp.addEventListener("input", function () { NET.q = inp.value.trim(); clearTimeout(t); t = setTimeout(netFind, 250); });
    var cb = el("button", "favs", "Certified"); cb.setAttribute("aria-pressed", NET.cert ? "true" : "false");
    cb.title = "Only what pung.live has certified";
    cb.addEventListener("click", function () { NET.cert = !NET.cert; netFind(); drawSounds(); });
    find.appendChild(inp); find.appendChild(cb);
    find.appendChild(el("span", "cnt", NET.busy ? "asking" : NET.objs.length + (NET.objs.length === 1 ? " sound" : " sounds")));
    list.appendChild(find);
    var rows = el("div", "rows net");
    if (NET.err) rows.appendChild(el("div", "none", NET.err));
    else if (!NET.objs.length) rows.appendChild(el("div", "none", NET.busy ? "Asking the network" : NET.q ? "No sound of that name" : "No sound for Vivace yet"));
    NET.objs.forEach(function (o) {
      var r = el("div", "row nrow" + (expect && expect.name === o.name ? " cur" : "")), play = el("button", "play" + (NET.playing === o.id ? " on" : ""), NET.playing === o.id ? "❚❚" : "▶");
      play.setAttribute("aria-label", "Hear " + (o.name || "it"));
      if (o.clip && NET.index) play.addEventListener("click", function () { netHear(o, play); });
      else { play.disabled = true; play.title = "No recording of it yet"; }
      var who = el("div", "who"), nm = el("b", null, o.name || o.id.slice(0, 8));
      who.appendChild(nm);
      who.appendChild(el("small", null, [o.by ? "from " + o.by : "", o.certified ? "certified" : "", o.ratings ? "★ " + (o.stars || 0).toFixed(1) : ""].filter(Boolean).join("  ·  ")));
      var go = el("button", "take", o.here ? "Load" : "Take & load");
      if (!o.here && !NET.shares) { go.disabled = true; go.textContent = "Share yours"; go.title = "On the network sharing is both ways: share your presets in Pung's Setup and you can take others'"; }
      else go.addEventListener("click", function () { netTake(o, go); });
      r.appendChild(play); r.appendChild(who); r.appendChild(go); rows.appendChild(r);
    });
    list.appendChild(rows);
    if (refocus) setTimeout(function () { inp.focus(); try { inp.setSelectionRange(caret, caret); } catch (e) { /* */ } }, 0);
    return list;
  }

  // ---- the routes ----------------------------------------------------------------------------
  // ---- the routes: the modulation matrix ---------------------------------------------------------
  // The routes as the engine has them come with the page's file (live.routes: slot, source, knob, their names) and
  // what may start one and where it may lead (live.mod_sources, live.mod_dests); every route's depth and polarity
  // with the state (ui_mod, all 64 slots: the host's controls reach the first 16). A route is made with mod_set
  // (its source, its knob, a depth), emptied by its slot with mod_clear, its depth and polarity set by slot with
  // mod_amount and mod_bipolar. A new route, or one moved to another source or knob, is the engine's once the page's
  // file says so: until then the page shows what was asked, and the engine's answer replaces it either way.
  var MAXR = 64, rtv = {}, rtUiMod = null, rtPaint = [], rtOut = {}, rtHeld = {};
  var rtAsk = null;             // {gone: {slot: 1}, adding: [[src, dst]], rev, until}: what was asked, until the file follows
  function parseUiMod(x) {
    rtv = {};
    String(x || "").split(";").forEach(function (e) {
      var f = e.split(":"); if (f.length < 2) return;
      rtv[+f[0]] = { a: parseFloat(f[1]) || 0, b: f[2] === "1" };
    });
  }
  function takeUiMod() {
    if (st.ui_mod === rtUiMod) return;
    var now = Date.now(), mine = {};
    for (var k in rtHeld) if (rtHeld[k] > now && rtv[k]) mine[k] = rtv[k];
    rtUiMod = st.ui_mod; parseUiMod(st.ui_mod);
    for (var s in mine) rtv[s] = mine[s];        // (the page's own hand rules a moment after a drag)
    rtPaint.forEach(function (f) { f(); });
  }
  function rtSend(slot, what, x) {               // depth and polarity: the newest of each slot, thirty times a second at most
    rtOut[what + ":" + slot] = slot + "," + x;
    rtHeld[slot] = Date.now() + 900;
    if (!outTimer) outTimer = setTimeout(flush, 33);
  }
  function rtStructure(key, value) {             // a route made, moved or removed: sent at once and in order
    if (outTimer) { clearTimeout(outTimer); flush(); }
    R.setParam(pre + key, value);
  }
  function srcName(id) {
    var m = /^macro_control_(\d)$/.exec(id), info = (live && live.info) || {};
    if (m) { var nm = info["macro" + m[1]]; return nm && !/^MACRO \d$/i.test(nm) ? nm : "Macro " + m[1]; }
    var l = (live && live.mod_sources) || [];
    for (var i = 0; i < l.length; i++) if (l[i][0] === id) return l[i][1];
    return id;
  }
  function dstName(key) { var i = IDX[key]; return i == null ? key : P[i][1]; }
  var SRCGROUPS = [["LFOs", /^lfo_/], ["Envelopes", /^env_/], ["Macros", /^macro_control_/], ["Random", /^random(_\d)?$/],
                   ["Playing", /./]];
  function srcSelect(cur, curName) {
    var sel = el("select"), l = (live && live.mod_sources) || [], had = false, placed = {};
    sel.setAttribute("aria-label", "Modulation source");
    var first = el("option", null, "From"); first.value = ""; first.disabled = true; sel.appendChild(first);
    SRCGROUPS.forEach(function (g) {
      var og = document.createElement("optgroup"); og.label = g[0];
      l.forEach(function (s) {
        if (placed[s[0]] || !g[1].test(s[0])) return;
        var o = el("option", null, srcName(s[0])); o.value = s[0]; og.appendChild(o); placed[s[0]] = 1;
        if (s[0] === cur) had = true;
      });
      if (og.children.length) sel.appendChild(og);
    });
    if (cur && !had) { var o = el("option", null, curName || cur); o.value = cur; sel.insertBefore(o, sel.children[1]); }
    sel.value = cur || "";
    return sel;
  }
  function dstSelect(cur, curName) {
    var sel = el("select"), ok = {}, seen = {}, had = false;
    sel.setAttribute("aria-label", "Modulation target");
    ((live && live.mod_dests) || []).forEach(function (k) { ok[k] = 1; });
    var first = el("option", null, "To"); first.value = ""; first.disabled = true; sel.appendChild(first);
    function add(og, k) { var o = el("option", null, dstName(k)); o.value = k; og.appendChild(o); seen[k] = 1; if (k === cur) had = true; }
    G.forEach(function (page) {
      if (page[0] === "matrix") return;
      var og = document.createElement("optgroup"); og.label = page[1];
      page[2].forEach(function (k) { if (k && ok[k] && !seen[k]) add(og, k); });
      if (og.children.length) sel.appendChild(og);
    });
    var rest = document.createElement("optgroup"); rest.label = "More";
    Object.keys(ok).forEach(function (k) { if (!seen[k]) add(rest, k); });
    if (rest.children.length) sel.appendChild(rest);
    if (cur && !had) { var o = el("option", null, curName || cur); o.value = cur; sel.insertBefore(o, sel.children[1]); }
    sel.value = cur || "";
    return sel;
  }
  function selWrap(sel) { var w = el("div", "selw"); w.appendChild(sel); return w; }
  function routeOf(src, dst) {
    var r = ((live && live.routes) || []).filter(function (x) { return x.src === src && x.dst === dst && !(rtAsk && rtAsk.gone[x.i]); });
    return r.length ? r[0] : null;
  }
  function asked(what) {                         // the file follows within a second or two; if it never does, show what is
    var rev = liveRev;
    rtAsk = rtAsk && rtAsk.rev === rev ? rtAsk : { gone: {}, adding: [], rev: rev };
    what(rtAsk);
    rtAsk.until = Date.now() + 5000;
    var mine = rtAsk;
    askAgain([300, 700, 1300, 2200, 3500]);
    setTimeout(function () { if (rtAsk === mine) { rtAsk = null; drawRoutes(); } }, 5200);
    drawRoutes();
  }
  function makeRoute(src, dst, amount, bip) {
    var j = { src: src, dst: dst, amount: amount, make: true };
    if (bip != null) j.bipolar = !!bip;
    rtStructure("mod_set", JSON.stringify(j));
  }
  function bar(slot) {                           // a route's depth: drag across, the middle is none; a double press, none
    var b = el("div", "bar"), fill = el("i");
    b.appendChild(fill);
    b.setAttribute("role", "slider"); b.setAttribute("aria-valuemin", "-100"); b.setAttribute("aria-valuemax", "100"); b.tabIndex = 0;
    function set(x) { x = clamp(Math.round(x * 100) / 100, -1, 1); (rtv[slot] = rtv[slot] || { a: 0, b: false }).a = x; rtSend(slot, "mod_amount", x.toFixed(2)); rtPaint.forEach(function (f) { f(); }); }
    function at(e) { var r = b.getBoundingClientRect(); return (clamp((e.clientX - r.left) / r.width, 0, 1) - 0.5) * 2; }
    var down = false;
    b.addEventListener("pointerdown", function (e) { down = true; b.setPointerCapture(e.pointerId); set(at(e)); });
    b.addEventListener("pointermove", function (e) { if (down) set(at(e)); });
    b.addEventListener("pointerup", function () { down = false; }); b.addEventListener("pointercancel", function () { down = false; });
    b.addEventListener("dblclick", function () { set(0); });
    b.addEventListener("keydown", function (e) {
      var d = e.key === "ArrowRight" || e.key === "ArrowUp" ? 1 : e.key === "ArrowLeft" || e.key === "ArrowDown" ? -1 : 0;
      if (!d) return; e.preventDefault(); set(((rtv[slot] && rtv[slot].a) || 0) + d * (e.shiftKey ? 0.1 : 0.01));
    });
    b.paint = function () {
      var t = ((rtv[slot] && rtv[slot].a) || 0) / 2 + 0.5;
      fill.style.left = (Math.min(t, 0.5) * 100) + "%"; fill.style.width = (Math.abs(t - 0.5) * 100) + "%";
      b.setAttribute("aria-valuenow", String(Math.round(((rtv[slot] && rtv[slot].a) || 0) * 100)));
    };
    return b;
  }
  function pct(a) { var n = Math.round(a * 100); return (n > 0 ? "+" : "") + n + "%"; }
  var rtDrawn = null;                            // what the list was drawn from: drawn again only when that changes
  function drawRoutes() {
    var pane = panes.matrix; if (!pane) return;
    if (rtAsk && rtAsk.rev !== liveRev) rtAsk = null;   // (the engine's file has followed: it is the truth again)
    var info = (live && live.info) || {};
    var sig = JSON.stringify([(live && live.routes) || [], (live && live.mod_sources) || [], (live && live.mod_dests) || [], rtAsk,
                              [1, 2, 3, 4].map(function (i) { return info["macro" + i] || ""; })]);
    if (sig === rtDrawn && pane.firstChild) { rtPaint.forEach(function (f) { f(); }); return; }   // (a drag in hand stays in hand)
    rtDrawn = sig;
    rtPaint = [];
    var all = (live && live.routes) || [], gone = (rtAsk && rtAsk.gone) || {}, adding = (rtAsk && rtAsk.adding) || [];
    var routes = all.filter(function (r) { return !gone[r.i]; });
    var used = routes.length + adding.length, full = used >= MAXR;
    pane.textContent = "";
    var box = el("div", "routes");

    // a new route
    var nr = el("div", "rt new"), ns = srcSelect(store.get("rt.src", "lfo_1")), nd = dstSelect(store.get("rt.dst", ""));
    var addb = el("button", "add", "Add"), why = el("div", "why");
    nr.appendChild(el("div", "i", "+")); nr.appendChild(selWrap(ns)); nr.appendChild(el("div", "to", "→")); nr.appendChild(selWrap(nd));
    var nc = el("div", "ctl"); nc.appendChild(addb);
    nr.appendChild(why); nr.appendChild(nc);
    function check() {
      var had = ns.value && nd.value ? routeOf(ns.value, nd.value) : null;
      addb.disabled = full || !ns.value || !nd.value || !!had;
      why.textContent = full ? "All " + MAXR + " slots are in use" : had ? "Already routed, #" + had.i : !nd.value ? "Choose where it goes" : "";
    }
    ns.addEventListener("change", function () { store.set("rt.src", ns.value); check(); });
    nd.addEventListener("change", function () { store.set("rt.dst", nd.value); check(); });
    addb.addEventListener("click", function () {
      if (addb.disabled) return;
      var src = ns.value, dst = nd.value;
      makeRoute(src, dst, 0.5, null);
      asked(function (q) { q.adding.push([src, dst]); });
    });
    check();
    box.appendChild(nr);

    var head = el("div", "rt h");
    ["#", "From", "", "To", "Amount", used + " of " + MAXR].forEach(function (t) { head.appendChild(el("div", null, t)); });
    head.children[4].className = "bar"; head.lastChild.className = "cnt";
    box.appendChild(head);
    if (!routes.length && !adding.length) box.appendChild(el("div", "none", "This sound routes nothing yet: choose where from and where to above, then Add"));

    routes.forEach(function (r) {
      var slot = r.i, row = el("div", "rt"), s = srcSelect(r.src, r.source), d = dstSelect(r.dst, r.dest);
      var b = bar(slot), ctl = el("div", "ctl"), amt = el("div", "amt"), pol = el("button", "pol"), del = el("button", "del", "×");
      b.setAttribute("aria-label", (r.source || r.src) + " to " + (r.dest || r.dst) + ", amount");
      pol.setAttribute("aria-label", "Bipolar: both ways around the knob");
      pol.title = "Unipolar: the source moves the knob one way. Bipolar: both ways around where it stands";
      del.setAttribute("aria-label", "Remove " + (r.source || r.src) + " to " + (r.dest || r.dst)); del.title = "Remove this route";
      row.appendChild(el("div", "i", String(slot))); row.appendChild(selWrap(s)); row.appendChild(el("div", "to", "→")); row.appendChild(selWrap(d));
      ctl.appendChild(amt); ctl.appendChild(pol); ctl.appendChild(del);
      row.appendChild(b); row.appendChild(ctl);
      function paint() {
        var v = rtv[slot] || { a: 0, b: false };
        b.paint(); amt.textContent = v.b ? "±" + Math.abs(Math.round(v.a * 100)) + "%" : pct(v.a);
        pol.textContent = v.b ? "BI" : "UNI"; pol.setAttribute("aria-pressed", v.b ? "true" : "false");
      }
      rtPaint.push(paint); paint();
      pol.addEventListener("click", function () { var v = rtv[slot] = rtv[slot] || { a: 0, b: false }; v.b = !v.b; rtSend(slot, "mod_bipolar", v.b ? 1 : 0); paint(); });
      del.addEventListener("click", function () { rtStructure("mod_clear", String(slot)); asked(function (q) { q.gone[slot] = 1; }); });
      function move() {                          // another source or knob: the route emptied and made again, as it was
        if (!s.value || !d.value || (s.value === r.src && d.value === r.dst)) return;
        if (routeOf(s.value, d.value)) { s.value = r.src; d.value = r.dst; amt.textContent = "Already routed"; setTimeout(paint, 1500); return; }
        var v = rtv[slot] || { a: 0.5, b: false };
        rtStructure("mod_clear", String(slot));
        makeRoute(s.value, d.value, v.a, v.b ? 1 : 0);
        var to = [s.value, d.value];
        asked(function (q) { q.gone[slot] = 1; q.adding.push(to); });
      }
      s.addEventListener("change", move); d.addEventListener("change", move);
      box.appendChild(row);
    });
    adding.forEach(function (x) {
      var row = el("div", "rt asked");
      row.appendChild(el("div", "i", "…")); row.appendChild(el("div", "src", srcName(x[0]))); row.appendChild(el("div", "to", "→"));
      row.appendChild(el("div", "dst", dstName(x[1]))); row.appendChild(el("div", "wait", "Making the route…"));
      box.appendChild(row);
    });
    pane.appendChild(box);
  }

  // ---- begin ---------------------------------------------------------------------------------
  $("main").appendChild(el("div", "wait", "Waiting for Vivace"));
  $("prev").addEventListener("click", function () { stepSound(-1); });
  $("next").addEventListener("click", function () { stepSound(1); });
  $("sound").addEventListener("click", function () { if (built) go("sounds"); });
  window.addEventListener("resize", function () { pics.forEach(function (f) { f(); }); });
  if (document.fonts && document.fonts.ready) document.fonts.ready.then(function () { pics.forEach(function (f) { f(); }); });
  if (!R) { $("main").firstChild.textContent = "This page is Vivace's in Schwung's Remote UI: open it from there."; return; }
  R.onParamChange(take);
  // In Pung's own page (a Push, a Mac, a PC: the page is served from Pung's /modules/) Pung is the host, and the
  // network's sounds are its page's own browser: asked for only beside Schwung, where Pung Sync answers on 7720
  if (!/^\/modules\//.test(location.pathname)) netProbe();
  // (a host that seeds late: ask once more, a moment after the page stands)
  setTimeout(function () { if (!known) R.setParam(pre + "ui_poke", ++poke); }, 1500);
})();
