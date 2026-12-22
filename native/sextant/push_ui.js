// Sextant's screen: a six-operator FM instrument, drawn as what it is, six operators wired to one another.
//
//   PANEL       the algorithm as it is wired: what is heard at the foot (cream), what shapes it above (violet). An operator
//               is as large as its level is set and lights as far as the newest note has it now; a wire is as thick as the
//               modulation it carries. Beside it the wave, and the harmonics: each in the colour and with the number of the
//               operator that makes it (the engine works the sound out again with each operator silenced). Then filter, LFO.
//   IN FOCUS    a lower button is an operator: its eight controls on the encoders, and in place its own wave, what it adds
//               to the harmonics (what would be left without it stays grey) and its envelope.
//   ALGORITHM   touched, all 32 stand side by side; a page of its own too, where a tap picks one.
//   OP 1..6     everything else of an operator: TONE, ENVELOPE (on the engine's times), KEYS (its level over the keyboard).
//
// The laws are dsp/sx_core.h's: levels in 1/256 octaves, 99 = an index of 2 cycles, carriers divided by their number.

var BG = "#13111a", PLATE = "#1d1a27", PLATE2 = "#282436", LINE = "#3a344d", INK = "#f3ecdc", DIM = "#a59eb8", FAINT = "#6a6380";
var CAR = "#f2e2b6", MODU = "#a78dff", LIVE = "#3cc8e6";
var OPS = [1, 2, 3, 4, 5, 6];

// ---- values -------------------------------------------------------------------------------------------------------
function known(v, k) { return !!(v[k] && v[k].known); }
function num(v, k, d) { if (!known(v, k)) return d; var n = parseFloat(v[k].value); return isNaN(n) ? d : n; }
function pick(v, k, names, d) { // a choice by its place, whether the module says its number or its name
  if (!known(v, k)) return d;
  var s = String(v[k].value), i = names.indexOf(s); if (i >= 0) return i;
  var n = parseInt(s, 10); return isNaN(n) ? d : Math.max(0, Math.min(names.length - 1, n));
}
function raw(v, k) { return v[k] ? String(v[k].value || "") : ""; }
function up(s) { return String(s).toUpperCase(); }
function clamp(x, a, b) { return x < a ? a : x > b ? b : x; }
function hex2(n) { var s = Math.round(clamp(n, 0, 255)).toString(16); return s.length < 2 ? "0" + s : s; }
function mix(a, b, t) {
  var r = "#"; for (var i = 1; i < 7; i += 2) { var p = parseInt(a.substr(i, 2), 16), q = parseInt(b.substr(i, 2), 16); r += hex2(p + (q - p) * t); }
  return r;
}
var CAR_DK = mix(PLATE, CAR, 0.32), MODU_DK = mix(PLATE, MODU, 0.42);
function list(v, k, n) { var a = raw(v, k).split(","), r = []; for (var i = 0; i < n; i++) r.push(parseFloat(a[i]) || 0); return r; }
var CACHE = {}, HELD = 0;
function cached(key, make) { if (key in CACHE) return CACHE[key]; if (++HELD > 80) { CACHE = {}; HELD = 1; } return (CACHE[key] = make()); }

// ---- the engine's laws -----------------------------------------------------------------------------------------------
var WAVES = ["Sine", "Half", "Full", "Pulse", "Saw", "Square", "Double", "Rounded"], MODES = ["Ratio", "Fixed"], CURVES = ["-Lin", "-Exp", "+Exp", "+Lin"];
var ALG = ("c11111140114 01111114c114 c11114011114 411194011114 c11401140114 419401140114 c11105140114 0111c5140114 01110514c114 010514c11114 " +
  "c10514011114 01050514c114 c10505140114 c10511140114 01051114c114 c11102250514 01110225c514 011111c50514 c11414011114 010514c11414 " +
  "011414c11414 c11414140114 c11414011404 c11414140404 c11414040404 c10514011404 010514c11404 04c111140114 c11401140404 04c111140404 " +
  "c11404040404 c40404040404").split(" ");
function wiring(a) { // what drives what, and where each stands: carriers at the foot, each modulator over what it shapes
  return cached("w" + a, function () {
    var f = [], bus = [[], [], []], into = {}, to = {}, out = [], fi = 0, fo = 0;
    for (var e = 0; e < 6; e++) {
      var b = parseInt(ALG[a].substr(e * 2, 2), 16), op = 6 - e, ib = (b >> 4) & 3, ob = b & 3;
      f.push(b); into[op] = ib ? bus[ib].slice() : []; to[op] = to[op] || [];
      into[op].forEach(function (m) { to[m].push(op); });
      if (b & 0x40) fi = op; if (b & 0x80) fo = op;
      if (b & 4) bus[ob].push(op); else bus[ob] = [op];
      if (!ob) out.push(op);
    }
    var col = {}, row = {}, next = 0;
    function place(op) {
      var own = into[op].filter(function (m) { return to[m].length === 1; }).sort();
      if (!own.length) { col[op] = next++; return; }
      own.forEach(place); col[op] = own.reduce(function (s, m) { return s + col[m]; }, 0) / own.length;
    }
    out.sort().forEach(place);
    function lift(op, r) { row[op] = Math.max(row[op] || 0, r); into[op].forEach(function (m) { lift(m, r + 1); }); }
    out.forEach(function (o) { lift(o, 0); });
    for (var pass = 0; pass < 3; pass++) OPS.forEach(function (o) { if (col[o] === undefined && to[o].every(function (t) { return col[t] !== undefined; })) col[o] = to[o].reduce(function (s, t) { return s + col[t]; }, 0) / to[o].length; });
    var rows = 1; OPS.forEach(function (o) { rows = Math.max(rows, row[o] + 1); });
    return { flags: f, into: into, out: out, fi: fi, fo: fo, col: col, row: row, cols: next, rows: rows };
  });
}
function algo(v) { return clamp(Math.round(num(v, "algorithm", 1)) - 1, 0, 31); }
var LOW = [0, 5, 9, 13, 17, 20, 23, 25, 27, 29, 31, 33, 35, 37, 39, 41, 42, 43, 45, 46];
function outLevel(l) { return l >= 20 ? 28 + l : LOW[Math.max(0, Math.round(l))]; }
function gainOf(l) { return l <= 0 ? 0 : Math.pow(2, (outLevel(l) * 32 + 4032 - 4256) / 256 - 14); }
function ratio(c, f) { return (c || 0.5) * (1 + f / 100); }
function fixedHz(c, f) { return Math.pow(10, (c & 3) + f / 100); }
function trim(n, d) { var t = n.toFixed(d); return t.indexOf(".") < 0 ? t : t.replace(/\.?0+$/, ""); }
function hz(f) { return f >= 1000 ? [trim(f / 1000, f >= 10000 ? 1 : 2), "kHz"] : [trim(f, f < 10 ? 2 : f < 100 ? 1 : 0), "Hz"]; }
function secs(s) { return s < 1 ? [s < 0.01 ? trim(s * 1000, 1) : String(Math.round(s * 1000)), "ms"] : [trim(s, 2), "s"]; }
function isFixed(v, o) { return pick(v, "op" + o + "_mode", MODES, 0) === 1; }
function pitchText(v, o) { // "14", "1.41", "250Hz"
  var c = num(v, "op" + o + "_coarse", 1), f = num(v, "op" + o + "_fine", 0);
  if (isFixed(v, o)) { var h = hz(fixedHz(c, f)); return h[0] + (h[1] === "kHz" ? "k" : "Hz"); }
  return "x" + trim(ratio(c, f), 2);
}
function osc(w, x) { // one operator's wave, x in cycles (sx_core.h, wave)
  var s = Math.sin(6.283185307 * x);
  switch (w) {
  case 1: return Math.max(0, s) * 1.27 - 0.4043;
  case 2: return Math.abs(s) * 1.6 - 1.0186;
  case 3: var p = s * 0.5 + 0.5; p *= p; return p * p * 1.5 - 0.4102;
  case 4: return Math.sin(6.283185307 * (x + s * 0.18));
  case 5: var y = s * 2.2; return y / (1 + Math.abs(y)) * 1.4;
  case 6: return (s + Math.sin(12.566370614 * x)) * 0.57;
  case 7: return s * Math.abs(s);
  }
  return s;
}
function cycle(v) { // one cycle of a C3 as a note begins, worked out operator by operator
  var a = algo(v), fb = Math.round(num(v, "feedback", 0)), br = num(v, "brightness", 0), t = [], key = "c" + a + "," + fb + "," + br;
  for (var o = 6; o >= 1; o--) {
    var k = "op" + o + "_", q = [num(v, k + "level", 0), num(v, k + "coarse", 1), num(v, k + "fine", 0), pick(v, k + "wave", WAVES, 0), isFixed(v, o) ? 1 : 0, num(v, k + "level1", 99)];
    t.push(q); key += "|" + q.join(",");
  }
  return cached(key, function () {
    var w = wiring(a), N = 188, pts = [], g = [], r = [], h1 = 0, h2 = 0, k = fb ? Math.pow(2, fb - 9) : 0, pk = 1e-6;
    for (var e = 0; e < 6; e++) {
      var car = (w.flags[e] & 7) === 4;
      g.push(gainOf(t[e][0]) * Math.pow(2, (outLevel(t[e][5]) >> 1) / 4 - 63 / 4) * (car ? 1 : Math.pow(2, br / 50 * 3)));
      r.push((t[e][4] ? fixedHz(t[e][1], t[e][2]) / 130.8 : ratio(t[e][1], t[e][2])) / N);
    }
    for (var i = fb ? -N : 0; i <= N; i++) {
      var bus = [0, 0, 0], tap = 0;
      for (e = 0; e < 6; e++) {
        var f = w.flags[e], ib = (f >> 4) & 3, ob = f & 3;
        var y = g[e] > 0 ? osc(t[e][3], r[e] * i + (ib ? bus[ib] : 0) + (f & 0x40 ? (h1 + h2) * k : 0)) * g[e] : 0;
        if (f & 0x80) tap = y;
        bus[ob] = f & 4 ? bus[ob] + y : y;
      }
      h2 = h1; h1 = tap;
      if (i >= 0 && i % 2 === 0) { pts.push(bus[0]); pk = Math.max(pk, Math.abs(bus[0])); }
    }
    return pts.map(function (y) { return y / pk; });
  });
}
function scaling(note, bp, ld, rd, lc, rc) { // an operator's level over the keyboard, in its own steps (sx_core.h, scale_level)
  var EX = [0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 11, 14, 16, 19, 23, 27, 33, 39, 47, 56, 66, 80, 94, 110, 126, 142, 158, 174, 190, 206, 222, 238, 250];
  var o = note - bp - 17, g = Math.floor(Math.abs(o) / 3), d = o >= 0 ? rd : ld, c = o >= 0 ? rc : lc;
  var s = c === 0 || c === 3 ? (g * d * 329) >> 12 : (EX[Math.min(g, 32)] * d * 329) >> 15;
  return c < 2 ? -s : s;
}

// ---- pictures ----------------------------------------------------------------------------------------------------------
function force(l) { return l <= 0 ? 0 : Math.pow(2, (l - 99) / 16); } // a level as the eye should weigh it: 16 steps are half
// the algorithm; lit: the operator it is about (0: none, all alike); segs: each is a section of the panel
function algorithm(g, v, x, y, w, h, lit, segs) {
  var W = wiring(algo(v)), live = list(v, "op_live", 6), fb = Math.round(num(v, "feedback", 0));
  var cw = Math.min((w - 8) / W.cols, 128), rh = Math.min((h - 5) / W.rows, 38), mw = Math.min(cw - 10, 104), mh = Math.min(rh - (W.rows > 3 ? 5 : W.rows > 2 ? 7 : 12), 29);
  var x0 = x + (w - 6 - cw * W.cols) / 2, foot = Math.round(y + h - 3 - Math.max(0, (h - 5 - rh * W.rows) / 2)), B = {};
  OPS.forEach(function (o) {
    var f = force(num(v, "op" + o + "_level", 0)), bw = Math.round(Math.min(mw, 46) + (mw - Math.min(mw, 46)) * f), bh = Math.round(Math.min(mh, 13) + (mh - Math.min(mh, 13)) * f);
    var cx = Math.round(x0 + cw * (W.col[o] + 0.5)), cy = foot - 4 - rh * (W.row[o] + 0.5) + 2;
    B[o] = { cx: cx, x: cx - Math.round(bw / 2), y: Math.round(cy - bh / 2), w: bw, h: bh, set: f, on: Math.sqrt(Math.min(1, force(live[o - 1]))), car: W.out.indexOf(o) >= 0 };
  });
  var halo = clamp(Math.floor((rh - mh - 1) / 2) - 1, 1, 3), l = 1e9, r = 0; // (its light never covers a wire)
  W.out.forEach(function (o) { // what is heard, as strong as it is
    var b = B[o], t = 1 + Math.round(4 * b.set); l = Math.min(l, b.cx); r = Math.max(r, b.cx);
    g.fill(b.cx - t / 2, b.y + b.h, t, foot - b.y - b.h, b.on > 0.02 ? mix(CAR_DK, CAR, 0.3 + 0.7 * b.on) : b.set ? mix(LINE, CAR, 0.55) : LINE);
  });
  g.fill(l - 12, foot, r - l + 24, 2, CAR);
  OPS.forEach(function (o) {
    W.into[o].forEach(function (m) {
      var a = B[m], b = B[o];
      g.line(a.cx, a.y + a.h, b.cx, b.y, a.set ? 1.5 + 5.5 * a.set : 1, a.on > 0.02 ? mix(MODU_DK, LIVE, 0.2 + 0.8 * a.on) : a.set ? mix(LINE, MODU, 0.2 + 0.5 * a.set) : LINE);
    });
  });
  OPS.forEach(function (o) {
    var k = "op" + o + "_", b = B[o], col = b.car ? CAR : MODU, dk = b.car ? CAR_DK : MODU_DK, hot = v.$touched && v.$touched.indexOf(k) === 0;
    if (b.on > 0.02) for (var i = halo; i >= 1; i--) g.fill(b.x - i - 1, b.y - i - 1, b.w + 2 * i + 2, b.h + 2 * i + 2, mix(PLATE, LIVE, b.on * (1 - 0.75 * i / halo * (halo > 1 ? 1 : 0.6)))); // its light
    g.fill(b.x - 1, b.y - 1, b.w + 2, b.h + 2, hot ? "slot" : lit === o ? INK : b.set ? col : LINE);
    var body = b.set ? mix(mix(PLATE, dk, 0.35 + 0.65 * b.set), col, b.on) : PLATE, dark = b.on > 0.45;
    g.fill(b.x, b.y, b.w, b.h, body);
    if (lit === o) { g.fill(b.x, b.y, b.w, 1, INK); g.fill(b.x, b.y + b.h - 1, b.w, 1, INK); }
    var ty = b.y + Math.round(b.h / 2) + 4;
    g.text(b.x + 4, ty, String(o), b.set ? dark ? BG : col : FAINT, -1);
    if (known(v, k + "coarse")) g.text(b.x + b.w - 3, ty, pitchText(v, o), b.set ? dark ? BG : INK : FAINT, 1, b.w - 14);
    if (segs) g.segment("op" + o, b.x - 1, b.y - 1, b.w + 2, b.h + 2);
    g.grip(b.x, b.y, b.w, b.h, { up: k + "level", across: k + "coarse", travel: 120 });
  });
  if (W.fi) { // the way back round, and how much
    var p = B[W.fi], q = B[W.fo], fx = Math.max(p.x + p.w, q.x + q.w) + 2, t = fb ? 1 + fb * 0.45 : 1, fc = v.$touched === "feedback" ? "slot" : fb ? mix(mix(LINE, MODU, 0.4 + 0.08 * fb), LIVE, 0.7 * p.on) : LINE;
    g.poly([[q.x + q.w + 1, q.y + q.h - 3], [fx + 6, q.y + q.h - 3], [fx + 6, p.y + 3], [p.x + p.w + 1, p.y + 3]], t, fc);
  }
}
// all 32, each as it is wired
function thumb(g, a, x, y, w, h, col, dim) {
  var W = wiring(a), cw = Math.min(w / W.cols, 11), rh = Math.min(h / W.rows, 9), x0 = x + (w - cw * W.cols) / 2, foot = y + h;
  function X(o) { return Math.round(x0 + cw * (W.col[o] + 0.5)); }
  function Y(o) { return Math.round(foot - 5 - rh * W.row[o]); }
  OPS.forEach(function (o) { W.into[o].forEach(function (m) { g.line(X(m), Y(m), X(o), Y(o), 1, dim); }); });
  OPS.forEach(function (o) { g.fill(X(o) - 2, Y(o) - 2, 5, 5, W.out.indexOf(o) >= 0 ? col || CAR : col || MODU); });
  if (W.fi) g.fill(X(W.fi) + 4, Y(W.fi) - 2, 1, 5, col || DIM);
}
function chooser(g, v, x, y, w, h, base, low, corner) { // base: draws what lies under it, once; taps end at low, and at the right begin at corner (a window's own places)
  var cw = w / 16, ch = h / 2, now = algo(v);
  function at(a) { return [Math.round(x + cw * (a % 16)), Math.round(y + ch * (a >> 4)), Math.round(cw) - 3, Math.round(ch) - 3]; }
  g.layer("choose" + h, function () {
    base();
    for (var a = 0; a < 32; a++) {
      var q = at(a); g.fill(q[0], q[1], q[2], q[3], PLATE);
      g.text(q[0] + 3, q[1] + 10, String(a + 1), FAINT, -1); thumb(g, a, q[0] + 13, q[1] + 2, q[2] - 17, q[3] - 4, null, LINE);
    }
  });
  var q = at(now);
  if (known(v, "algorithm")) {
    g.fill(q[0] - 1, q[1] - 1, q[2] + 2, q[3] + 2, v.$touched === "algorithm" ? "slot" : INK); g.fill(q[0] + 1, q[1] + 1, q[2] - 2, q[3] - 2, PLATE2);
    g.text(q[0] + 3, q[1] + 10, String(now + 1), INK, -1); thumb(g, now, q[0] + 13, q[1] + 2, q[2] - 17, q[3] - 4, null, DIM);
  }
  for (var a = 0; a < 32; a++) { q = at(a); var t0 = q[0] + q[2] > 848 ? Math.max(q[1], corner) : q[1]; g.grip(q[0], t0, q[2], Math.min(q[1] + q[3], low) - t0, { across: "algorithm", travel: cw * 31, pick: a + 1 }); }
}
// the harmonics, on octaves from half the note to its 32nd: who makes each, and with an operator in focus what it adds
var SIGN = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz-_";
function parts(v) {
  var s = raw(v, "partials");
  return cached("h" + s, function () {
    var r = []; for (var i = 1; i + 8 < s.length; i += 9) { var c = []; for (var j = 0; j < 9; j++) c.push(SIGN.indexOf(s.charAt(i + j))); r.push({ at: c[0] * 2 + (c[1] >> 5), l: (c[1] & 31) / 31, by: c[2], w: c.slice(3) }); }
    return { live: s.charAt(0) === "L", p: r };
  });
}
function harmonics(g, v, x, y, w, h, o) {
  var H = parts(v), foot = Math.round(y + h - 11), top = y + (o ? 3 : 11), dx = (w - 10) / 96, tall = foot - top, i, said = [];
  function X(at) { return Math.round(x + 4 + dx * at); }
  for (i = 0; i <= 96; i += 16) { g.fill(X(i), foot, 1, 4, FAINT); if (i) g.text(X(i) + (i === 96 ? 3 : 0), y + h, String(Math.pow(2, i / 16 - 1)), FAINT, i === 96 ? 1 : 0); }
  g.fill(x, foot, w, 1, LINE);
  H.p.forEach(function (q) {
    var hh = Math.max(1, Math.round(tall * q.l)), px = X(q.at) - 1, col = o ? roleOf(v, o) : q.by ? roleOf(v, q.by) : FAINT;
    if (!o) g.fill(px, foot - hh, 3, hh, col);
    else {
      var left = Math.round(tall * q.w[o - 1] / 63);
      if (left < hh) g.fill(px, foot - hh, 3, hh - left, col);
      if (left > 0) g.fill(px, foot - Math.min(left, hh), 3, Math.min(left, hh), FAINT);
      if (left > hh + 1) g.fill(px, foot - left, 3, 1, col); // (it takes some away: so high it would stand)
    }
    if (H.live) g.fill(px, foot - hh, 3, 2, LIVE);
  });
  if (!o) H.p.slice().sort(function (a, b) { return b.l - a.l; }).slice(0, 12).forEach(function (q) { // the strongest say whose they are
    var px = X(q.at); if (!q.by || said.length > 7 || said.some(function (z) { return Math.abs(z - px) < 9; })) return;
    said.push(px); g.text(px + 1, foot - Math.round(tall * q.l) - 2, String(q.by), roleOf(v, q.by), 0);
  });
  return H.live;
}
function ownWave(g, v, o, x, y, w, h) { // one operator's wave, as loud as it is set
  var k = "op" + o + "_", n = pick(v, k + "wave", WAVES, 0), a = 0.25 + 0.75 * force(num(v, k + "level", 0)), col = roleOf(v, o), mid = y + h / 2, pts = [], i;
  g.fill(x, Math.round(mid), w, 1, LINE);
  for (i = 0; i <= 64; i++) pts.push([x + w * i / 64, mid - (h / 2 - 3) * clamp(osc(n, i / 64), -1.05, 1.05) * a]);
  g.area(pts, mid, mix(PLATE, col, 0.22)); g.poly(pts, 2, col);
}
function waveform(g, v, x, y, w, h) {
  var s = list(v, "scope", 96), on = false, pts = [], i, mid = y + h / 2, a = h / 2 - 3;
  for (i = 0; i < 96; i++) if (s[i]) { on = true; break; }
  g.fill(x, Math.round(mid), w, 1, LINE);
  if (on) for (i = 0; i < 96; i++) pts.push([x + w * i / 95, mid - a * s[i] / 99]);
  else {
    if (!known(v, "op1_level")) return;
    var c = cycle(v); for (i = 0; i < c.length; i++) pts.push([x + w * i / (c.length - 1), mid - a * c[i]]);
  }
  g.area(pts, mid, mix(BG, on ? LIVE : MODU, 0.2)); g.poly(pts, 2, on ? LIVE : INK);
  return on;
}
var FTYPES = ["Off", "LP 12 dB", "LP 24 dB", "Band Pass", "High Pass"];
function filterPic(g, v, x, y, w, h) {
  if (!pick(v, "filter_type", FTYPES, 0)) {
    g.fill(x, y + 14, w, 2, FAINT); g.text(x + w / 2, y + h / 2 + 6, "OPEN", FAINT, 0); return;
  }
  g.filter(x, y, w, h, { cutoff: "cutoff", resonance: "resonance", type: "filter_type", color: CAR });
}

// ---- the panel --------------------------------------------------------------------------------------------------------
var R = { ops: [6, 20, 372, 80], wave: [386, 34, 112, 66], harm: [506, 34, 226, 66], flt: [740, 34, 112, 66], lfo: [860, 34, 94, 66] };
var ENV = [740, 34, 214, 66];
function head(g, r, s, more, c) { g.text(r[0] + 2, 30, s, c || DIM, -1); if (more) g.text(r[0] + r[2] - 2, 30, more, FAINT, 1, r[2] - 10 - g.measure(s)); }
function focusOf(v) { var m = /^op(\d)$/.exec(v.$segment || ""); return m ? +m[1] : 0; }
function panel(g, v) {
  var o = focusOf(v), choose = v.$touched === "algorithm";
  function ground() { g.fill(0, 0, 960, 160, BG); g.text(954, 13, "SEXTANT", FAINT, 1); }
  if (choose) chooser(g, v, 6, 20, 950, 80, ground, 100, 43);
  else g.layer("panel" + (o ? 1 : 0), function () {
    ground(); [R.ops, R.wave, R.harm].concat(o ? [ENV] : [R.flt, R.lfo]).forEach(function (q) { g.fill(q[0], q[1], q[2], q[3], PLATE); });
  });
  var name = raw(v, "preset_name") || "", n = Math.round(num(v, "live_voices", 0));
  g.value(8, 15, name, INK, -1, 220);
  if (n > 0) g.text(880, 13, n + (n > 1 ? " VOICES" : " VOICE"), LIVE, 1);
  if (known(v, "algorithm")) g.text(376, 13, "ALGORITHM " + (algo(v) + 1), choose ? "slot" : DIM, 1);
  if (!choose) {
    algorithm(g, v, R.ops[0] + 4, R.ops[1] + 1, R.ops[2] - 8, R.ops[3] - 2, o, true);
    var W = R.wave, on = false;
    if (o) { ownWave(g, v, o, W[0] + 4, W[1] + 2, W[2] - 8, W[3] - 4); head(g, W, "OP " + o, up(WAVES[pick(v, "op" + o + "_wave", WAVES, 0)]), roleOf(v, o)); }
    else { on = waveform(g, v, W[0] + 4, W[1] + 2, W[2] - 8, W[3] - 4); head(g, W, "WAVE", on ? "NOW" : "ONE CYCLE"); }
    on = harmonics(g, v, R.harm[0] + 4, R.harm[1] + 2, R.harm[2] - 8, R.harm[3] - 3, o);
    head(g, R.harm, o ? "WHAT OP " + o + " ADDS" : "HARMONICS", o ? "REST GREY" : on ? "NOW" : "BY OPERATOR", o ? roleOf(v, o) : null);
    if (o) {
      var e = eg(o); e.color = roleOf(v, o); g.envelope(ENV[0] + 4, ENV[1] + 3, ENV[2] - 8, ENV[3] - 6, e);
      head(g, ENV, "ENVELOPE", "R1  R2  R3  R4");
    } else {
      head(g, R.flt, "FILTER", up(FTYPES[pick(v, "filter_type", FTYPES, 0)]));
      filterPic(g, v, R.flt[0] + 4, R.flt[1] + 3, R.flt[2] - 8, R.flt[3] - 6);
      head(g, R.lfo, "LFO", v.lfo_speed && known(v, "lfo_speed") ? up(v.lfo_speed.display + (v.lfo_speed.unit ? " " + v.lfo_speed.unit : "")) : "");
      g.lfo(R.lfo[0] + 4, R.lfo[1] + 4, R.lfo[2] - 8, R.lfo[3] - 8, { shape: "lfo_wave", rate: "lfo_speed", trig: "lfo_sync", color: MODU });
    }
  }
  var colors = {}; OPS.forEach(function (q) { colors["op" + q + "_level"] = colors["op" + q + "_coarse"] = roleOf(v, q); });
  if (o) focus(o).forEach(function (k) { colors[k] = roleOf(v, o); });
  g.knobs({ colors: colors, names: o ? ["LEVEL", "RATIO", "FINE", "WAVE", "RATE 1", "RATE 2", "LEVEL 3", "RATE 4"] : [], top: v.$segmode ? 100 : 104, accent: CAR, ground: BG, label: DIM, track: LINE });
}

// ---- an operator's pages -----------------------------------------------------------------------------------------------
function toneScreen(o) {
  var k = "op" + o + "_";
  return function (g, v) {
    g.fill(0, 0, 952, 86, BG);
    g.fill(4, 2, 316, 82, PLATE); g.fill(328, 2, 236, 82, PLATE); g.fill(572, 2, 376, 82, PLATE);
    algorithm(g, v, 8, 3, 308, 80, o);
    var car = wiring(algo(v)).out.indexOf(o) >= 0, col = car ? CAR : MODU, w = pick(v, k + "wave", WAVES, 0), a = num(v, k + "level", 0) / 99, pts = [], i;
    g.text(334, 15, up(WAVES[w]) + " WAVE", v.$touched === k + "wave" ? "slot" : DIM, -1);
    g.fill(334, 49, 224, 1, LINE);
    for (i = 0; i <= 96; i++) pts.push([334 + 224 * i / 96, 49 - 28 * clamp(osc(w, i / 48), -1.05, 1.05) * (0.2 + 0.8 * a)]);
    g.area(pts, 49, mix(PLATE, col, 0.22)); g.poly(pts, 2, col);
    g.text(580, 15, "WHAT IT ADDS", DIM, -1);
    if (known(v, k + "coarse")) g.value(940, 17, pitchText(v, o), v.$touched === k + "coarse" || v.$touched === k + "fine" ? "slot" : INK, 1);
    harmonics(g, v, 580, 18, 360, 65, o);
  };
}
function keysScreen(o) {
  var k = "op" + o + "_";
  return function (g, v) {
    g.fill(0, 0, 952, 86, BG); g.fill(4, 2, 944, 82, PLATE);
    var lo = 21, hi = 108, bp = num(v, k + "break", 39), ld = num(v, k + "left_depth", 0), rd = num(v, k + "right_depth", 0);
    var lc = pick(v, k + "left_curve", CURVES, 0), rc = pick(v, k + "right_curve", CURVES, 0), lev = num(v, k + "level", 0), base = outLevel(lev), tr = num(v, "transpose", 0); // (a transposed sound is scaled by the key it sounds at)
    function X(n) { return 12 + 938 * (n - lo) / (hi - lo + 1); }
    function Y(l) { return 58 - 50 * clamp(l, 0, 127) / 127; }
    function L(n) { return Math.min(127, base + scaling(clamp(n + tr, 0, 127), bp, ld, rd, lc, rc)); }
    var n, pts = [], car = wiring(algo(v)).out.indexOf(o) >= 0, col = car ? CAR : MODU, b = clamp(bp + 17 - tr, lo, hi);
    for (n = lo; n <= hi; n++) pts.push([X(n) + 5, Y(L(n))]);
    g.area(pts, 58, mix(PLATE, col, 0.2));
    g.fill(12, Y(base), 938, 1, LINE);
    g.fill(X(b) + 5, 6, 1, 55, v.$touched === k + "break" ? "slot" : DIM);
    g.poly(pts, 2, col);
    g.fill(12, 61, 938, 11, "#8d86a3"); // the keyboard, each C by name
    for (n = lo; n <= hi; n++) {
      var p = n % 12;
      if (p === 1 || p === 3 || p === 6 || p === 8 || p === 10) g.fill(X(n) + 1, 61, 8, 7, "#0c0a11");
      else if (p === 0 || p === 5) g.fill(X(n), 61, 1, 11, "#0c0a11");
      if (p === 0 && n < hi) g.text(X(n), 82, "C" + (n / 12 - 2), DIM, -1);
    }
    g.text(X(b) + 11, 54, "BREAK", v.$touched === k + "break" ? "slot" : DIM, -1);
    ((v.$live && v.$live.voices) || []).forEach(function (q) { if (q.held && q.note >= lo && q.note <= hi) g.dot(X(q.note) + 4, Y(L(q.note)), 4, LIVE); });
  };
}

// an operator's envelope on the engine's own times, and beside it where all six stand now
function eg(o) { var k = "op" + o + "_", e = {}; for (var i = 1; i <= 4; i++) { e["rate" + i] = k + "rate" + i; e["level" + i] = k + "level" + i; } return e; }
function roleOf(v, o) { return wiring(algo(v)).out.indexOf(o) >= 0 ? CAR : MODU; }
function envScreen(o) {
  return function (g, v) {
    g.fill(0, 0, 952, 86, BG); g.fill(4, 2, 708, 82, PLATE); g.fill(720, 2, 228, 82, PLATE);
    var e = eg(o), live = list(v, "op_live", 6), col = roleOf(v, o); e.color = col; e.labels = true;
    g.envelope(10, 6, 696, 76, e);
    g.text(728, 15, "LEVEL NOW", DIM, -1);
    OPS.forEach(function (q) {
      var x = 732 + (q - 1) * 36, c = roleOf(v, q), set = num(v, "op" + q + "_level", 0) / 99, on = live[q - 1] / 99;
      g.fill(x, 22, 24, 46, LINE);
      if (set > 0) g.fill(x, 68 - Math.round(46 * set), 24, 1, c);
      if (on > 0.01) g.fill(x, 68 - Math.round(46 * Math.min(1, on)), 24, Math.round(46 * Math.min(1, on)), LIVE);
      g.text(x + 12, 81, String(q), q === o ? INK : FAINT, 0);
    });
  };
}
// all six at once: how the tone opens and closes, each operator's part of it
function sixScreen(g, v) {
  g.fill(0, 0, 952, 86, BG);
  OPS.forEach(function (o, i) {
    var x = 4 + i * 158, car = roleOf(v, o) === CAR, set = num(v, "op" + o + "_level", 0), e = eg(o);
    g.fill(x, 2, 154, 82, PLATE); e.color = set > 0 ? roleOf(v, o) : FAINT; if (set <= 0) e.still = true;
    g.envelope(x + 4, 18, 146, 62, e);
    g.text(x + 5, 13, o + (car ? " HEARD" : " SHAPES"), set > 0 ? e.color : FAINT, -1);
    if (known(v, "op" + o + "_coarse")) g.text(x + 149, 13, set > 0 ? pitchText(v, o) : "OFF", set > 0 ? DIM : FAINT, 1);
  });
}
function pitchScreen(g, v) {
  var e = { color: MODU, labels: true, signed: Math.round(num(v, "pitch_level4", 50)) === 50 };
  for (var i = 1; i <= 4; i++) { e["rate" + i] = "pitch_rate" + i; e["level" + i] = "pitch_level" + i; }
  g.fill(0, 0, 952, 86, BG); g.fill(4, 2, 944, 82, PLATE); g.envelope(10, 6, 932, 76, e);
}

// ---- cards, where there is room for a finger ------------------------------------------------------------------------------
function opsCard(g, v) { algorithm(g, v, 0, 0, g.w, g.h, focusOf(v), true); g.tag("NO. " + (algo(v) + 1)); }
function harmCard(g, v) { var o = focusOf(v), on = harmonics(g, v, 0, 0, g.w, g.h, o); g.tag(o ? "OP " + o + " ADDS" : on ? "NOW" : "BY OPERATOR"); }
function shapeCard(g, v) { // an operator's envelope; with none in focus, the wave
  var o = focusOf(v); if (!o) return waveCard(g, v);
  var e = eg(o); e.color = roleOf(v, o); g.envelope(0, 2, g.w, g.h - 4, e); g.tag("OP " + o + " ENVELOPE");
}
function waveCard(g, v) { g.tag(waveform(g, v, 2, 2, g.w - 4, g.h - 4) ? "NOW" : "ONE CYCLE"); }

// the pitch envelope: its rates (21.3 of them an octave a second) and its levels in 1/32 octaves
var PITCH_R = [1, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7, 8, 8, 9, 9, 10, 10, 11, 11, 12, 12, 13, 13, 14, 14, 15, 16, 16, 17, 18, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 30, 31, 33, 34, 36, 37, 38, 39, 41, 42, 44, 46, 47, 49, 51, 53, 54, 56, 58, 60, 62, 64, 66, 68, 70, 72, 74, 76, 79, 82, 85, 88, 91, 94, 98, 102, 106, 110, 115, 120, 125, 130, 135, 141, 147, 153, 159, 165, 171, 178, 185, 193, 202, 211, 232, 243, 254, 255];
var PITCH_L = [-128, -116, -104, -95, -85, -76, -68, -61, -56, -52, -49, -46, -43, -41, -39, -37, -35, -33, -32, -31, -30, -29, -28, -27, -26, -25, -24, -23, -22, -21, -20, -19, -18, -17, -16, -15, -14, -13, -12, -11, -10, -9, -8, -7, -6, -5, -4, -3, -2, -1, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35, 38, 40, 43, 46, 49, 53, 58, 65, 73, 82, 92, 103, 115, 127];

// ---- how the values read ---------------------------------------------------------------------------------------------------
function knobSecs(x) { return 0.001 * Math.pow(10000, x / 100); }
function signed(n, d) { return (n >= 0 ? "+" : "-") + trim(Math.abs(n), d || 0); }
function two(a) { return { value: a[0], unit: a[1] }; }
push.display(function (key, rv) {
  var n = parseFloat(rv); if (isNaN(n)) return;
  if (/^(brightness|attack|decay|release|transpose)$/.test(key) || /_detune$/.test(key)) return key === "transpose" ? { value: signed(n), unit: "st" } : signed(n);
  if (/^pitch_level\d$/.test(key)) { var st = PITCH_L[clamp(Math.round(n), 0, 99)] * 0.375; return { value: signed(st, Math.abs(st) < 10 ? 1 : 0), unit: "st" }; }
  if (key === "cutoff") return two(hz(20 * Math.pow(1000, n / 100)));
  if (/^filter_(attack|decay|release)$/.test(key)) return two(secs(knobSecs(n)));
  if (key === "glide") return n <= 0 ? "Off" : two(secs(0.01 * Math.pow(300, n / 100)));
  if (key === "chorus_rate") return two(hz(0.08 * Math.pow(80, n / 100)));
  if (key === "reverb_decay") return two(secs(0.35 * Math.pow(40, n / 100)));
  if (key === "delay_tone") return two(hz(600 * Math.pow(28, n / 100)));
  if (key === "lfo_speed") { var s = n === 0 ? 1 : (165 * n) >> 6; s *= s < 160 ? 11 : 11 + ((s - 160) >> 4); return two(hz(25190424 * s / 4294967296)); }
  if (/_coarse$/.test(key)) return n === 0 ? "x0.5" : "x" + n;
  if (/^op\d_fine$/.test(key)) return { value: "+" + n, unit: "%" };
  if (/^op\d_break$/.test(key)) { var m = n + 17; return ["C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"][m % 12] + (Math.floor(m / 12) - 2); }
});
push.short(function (key, name) {
  var m = /^op\d_(.*)$/.exec(key), S = { break: "Break", left_depth: "Left", right_depth: "Right", left_curve: "L Curve", right_curve: "R Curve", rate_scale: "Rates", amp_mod: "Amp Mod" };
  if (m) return S[m[1]] || name.replace(/^Op \d /, "");
  if (/^pitch_(rate|level)\d$/.test(key)) return name.replace(/^Pitch (.)\w+ /, "$1");
});

// Pung's envelopes on the engine's own times (sx_core.h, Env): a level in octaves, a rate in octaves a second
push.envelopeTimes(function (env) {
  function rateOf(r) { var q = Math.min(63, (r * 41) >> 6); return (4 + (q & 3)) * Math.pow(2, 8 + (q >> 2)) / 16777216 * 49096 / 64; }
  return env.stages.map(function (s) {
    var m = /^op(\d)_rate(\d)$/.exec(s.key || ""), p = /^pitch_rate(\d)$/.exec(s.key || ""), f = /^filter_(attack|decay|release)$/.exec(s.key || "");
    if (s.plateau || s.raw === null || s.raw === undefined) return null;
    if (f) return knobSecs(parseFloat(s.raw));
    if (p) { // straight, in octaves
      var i = +p[1], oct = function (j) { return PITCH_L[clamp(Math.round(parseFloat(env.value("pitch_level" + j)) || 0), 0, 99)] / 32; };
      return Math.max(0.001, Math.abs(oct(i) - oct(i === 1 ? 4 : i - 1)) / (PITCH_R[clamp(Math.round(parseFloat(s.raw)), 0, 99)] / 21.3));
    }
    if (!m) return null;
    var k = "op" + m[1] + "_", n = +m[2], out = outLevel(parseFloat(env.value(k + "level")) || 0) * 32;
    function lev(i) { return Math.max(16, ((outLevel(parseFloat(env.value(k + "level" + i)) || 0) >> 1) << 6) + out - 4256) / 256; }
    var a = lev(n === 1 ? 4 : n - 1), b = lev(n), r = rateOf(parseFloat(s.raw)), t = 0;
    var x = Math.pow(2, (parseFloat(env.value(n === 1 ? "attack" : n === 4 ? "release" : "decay")) || 0) / 10);
    if (b <= a) return Math.max(0.001, (a - b) / r * x);
    for (a = Math.max(a, 6.7); a < b - 1e-6;) { var to = Math.min(b, Math.floor(a + 1 + 1e-9)); t += (to - a) / (r * Math.max(1, Math.floor(17 - a - 1e-9))); a = to; } // up, slower the nearer the top
    return Math.max(0.001, t * x);
  });
});

// ---- the compartments --------------------------------------------------------------------------------------------------------
push.theme({ ground: BG, panel: PLATE2, ink: INK, dim: DIM, rule: LINE, faint: PLATE2, accent: CAR, fill: "#3a3344", knob: "ring" });
function six(s) { return OPS.map(function (o) { return "op" + o + "_" + s; }); }
var VOICE_KEYS = ["algorithm", "feedback", "brightness"].concat(six("level"), six("coarse"), six("fine"), six("wave"), six("mode"), six("level1"));
var LFO_KEYS = ["lfo_wave", "lfo_speed", "lfo_delay", "lfo_pitch", "lfo_amp", "pitch_sens", "filter_lfo", "lfo_sync"];
var FLT_KEYS = ["filter_type", "cutoff", "resonance", "filter_env", "filter_key", "filter_velocity", "filter_lfo", "drive"];
function focus(o) { return ["level", "coarse", "fine", "wave", "rate1", "rate2", "level3", "rate4"].map(function (s) { return "op" + o + "_" + s; }); }
var EGS = []; OPS.forEach(function (o) { for (var i = 1; i <= 4; i++) EGS.push("op" + o + "_rate" + i, "op" + o + "_level" + i); });
var PLACE = [[300, 60], [230, 60], [170, 60], [110, 60], [60, 60], [20, 60]]; // (where they stand is said while drawing)
push.compartment({
  id: "panel", label: "Panel", group: "The voice", front_panel: true, cards: true, shown: true, screen: panel,
  extra_keys: VOICE_KEYS.concat(EGS, ["preset_name", "filter_type", "cutoff", "resonance", "lfo_wave", "lfo_speed", "lfo_sync", "attack", "decay", "release"]), live_keys: ["op_live", "scope", "live_voices", "partials"],
  pages: [
    { label: "Play", keys: ["algorithm", "feedback", "brightness", "attack", "decay", "release", "chorus", "reverb"] },
    { label: "Levels", keys: six("level").concat(["cutoff", "volume"]) },
    { label: "Ratios", keys: six("coarse").concat(["transpose", "converter"]) },
    { label: "Space", keys: ["chorus", "chorus_rate", "delay", "delay_time", "delay_feedback", "reverb", "reverb_decay", "reverb_damp"] }
  ],
  segments: OPS.map(function (o) {
    return { id: "op" + o, label: "Op " + o, rect: [PLACE[o - 1][0], PLACE[o - 1][1], 46, 20], keys: focus(o),
      card: o > 1 ? { with: "op1" } : [{ weight: 372, label: "Operators", draw: opsCard, keys: VOICE_KEYS.concat(["op_live"]) },
        { weight: 226, label: "Harmonics", draw: harmCard, keys: ["algorithm", "partials"] },
        { weight: 160, label: "Shape", draw: shapeCard, keys: VOICE_KEYS.concat(EGS, ["scope", "attack", "decay", "release"]) }] };
  }).concat([
    { id: "filter", label: "Filter", rect: R.flt, keys: FLT_KEYS, card: { weight: 112 } },
    { id: "lfo", label: "LFO", rect: R.lfo, keys: LFO_KEYS, card: { weight: 94 } }
  ]),
  assign_pages: [{ label: "Op Levels", keys: six("level") }]
});
push.compartment({
  id: "algo", label: "Algorithm", group: "The voice", extra_keys: ["algorithm"],
  pages: [{ label: "Algorithm", keys: ["algorithm", "feedback", "brightness", "osc_sync", "velocity", "transpose"], screen: function (g, v) { chooser(g, v, 2, 2, 950, 84, function () { g.fill(0, 0, 952, 86, BG); }, 76, 17); } }]
});
push.compartment({
  id: "env", label: "Envelopes", group: "The voice", extra_keys: VOICE_KEYS.concat(EGS),
  pages: [{ label: "Envelopes", keys: ["attack", "decay", "release", "brightness", "velocity", "feedback", "algorithm", "volume"], screen: sixScreen }]
});
push.compartment({ id: "filter", label: "Filter", group: "The voice", pages: [{ label: "Filter", keys: FLT_KEYS }, { label: "Filter Env", keys: ["filter_attack", "filter_decay", "filter_sustain", "filter_release", "filter_env", "filter_velocity"] }] });
push.compartment({ id: "mod", label: "Motion", group: "The voice", pages: [{ label: "LFO", keys: LFO_KEYS }, { label: "Pitch Env", keys: ["pitch_rate1", "pitch_rate2", "pitch_rate3", "pitch_rate4", "pitch_level1", "pitch_level2", "pitch_level3", "pitch_level4"], screen: pitchScreen }] });
push.compartment({ id: "voice", label: "Voice", group: "The voice", pages: [
  { label: "Voice", keys: ["voice_mode", "unison", "detune", "spread", "glide", "osc_sync", "velocity", "volume"] },
  { label: "Expression", keys: ["wheel_vibrato", "wheel_bright", "press_vibrato", "press_bright", "transpose", "bend_range", "velocity"] }] });
push.compartment({ id: "fx", label: "Effects", group: "The voice", pages: [
  { label: "Chorus Delay", keys: ["chorus", "chorus_rate", "chorus_depth", "delay", "delay_time", "delay_feedback", "delay_tone"] },
  { label: "Reverb", keys: ["reverb", "reverb_decay", "reverb_damp", "volume", "converter"] }] });
OPS.forEach(function (o) {
  var k = "op" + o + "_";
  push.compartment({
    id: "op" + o, label: "Op " + o, group: "Operators", extra_keys: VOICE_KEYS.concat(["transpose"]), live_keys: ["op_live", "partials"],
    pages: [
      { label: "Op " + o, keys: [k + "level", k + "coarse", k + "fine", k + "detune", k + "wave", k + "mode", k + "velocity", k + "amp_mod"], screen: toneScreen(o) },
      { label: "Op " + o + " Env", keys: [k + "rate1", k + "rate2", k + "rate3", k + "rate4", k + "level1", k + "level2", k + "level3", k + "level4"], screen: envScreen(o) },
      { label: "Op " + o + " Keys", keys: [k + "break", k + "left_depth", k + "left_curve", k + "right_curve", k + "right_depth", k + "rate_scale", k + "level"], screen: keysScreen(o) }
    ]
  });
});
