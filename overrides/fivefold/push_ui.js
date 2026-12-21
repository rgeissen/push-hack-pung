// 5Fold (legsmechanical, MIT): a west coast wavefolder, five folding cells in parallel after the
// classic 259 timbre circuit. An overlay shipped with Pung (the module ships no push_ui.js).
//
// What the screen shows that knobs cannot: what the folder does to a wave. The transfer curve (the
// circuit's law, input volts across, output up) with the stretch of it the signal swings over now, the
// wave that comes out, and the five cells lighting as the swing reaches each one, on the side it
// reaches it (SYMMETRY folds one side before the other). Drawn in the 200-series panel language:
// brushed aluminium, black legends, blue-capped knobs, red lamps, thin sectioned frames.
//
// Everything is the engine's own arithmetic (dsp/fivefold.c, dsp/fivefold.h), never a guess:
//
// - The law (Esqueda et al., DAFx-17, eqs. 13-18): y = 5 v + sum over the cells reached of
//   g_k (a_k v - b_k sgn v); cell k is reached past T_k = b_k / a_k (0.600, 1.800, 2.994, 4.080,
//   5.460 V, in that order), and past the rail (9.513 V) the law is held flat where it got to.
// - The swing: the folder is fed v = x * 10^(INPUT/20) / 0.25 * volts + SYM/100 * min(volts, 9.513/2),
//   where volts = 0.6 * (10/0.6)^(FOLD/100) and x is the band above DRY LOW. So a sound peaking at
//   -12 dBFS with INPUT at 0 swings to exactly FOLD's volts; that is what is drawn at rest.
// - Live: the module's own level follower (its in_peak, read every frame: Pung's fork adds it;
//   linear, the louder side, 50 ms hold then its release) is the x that peak is taken at. Without it
//   (a build that does not answer it) the screen stays on the -12 dBFS picture and says so.
// - After the folder a DC blocker (10 Hz) takes out what SYM put there: the drawn wave's mean is
//   marked, as the level the output centres on. Its level is then made back to the input's own (a
//   table of the maker's measurements), so the wave is drawn for its shape on the law's own scale.
// - TONE is a one-pole low pass, 200 Hz .. 20 kHz exponential in the knob, out of circuit at 100 %
//   (the circuit's own 1.33 kHz sits at 41 %); DRY LOW a Linkwitz-Riley (LR4) crossover, 20 Hz ..
//   1 kHz, off at 0: the band below it is never folded and rejoins after TONE.
// - The output meter is the device's own output (Pung's v.$live.db).
//
// The picture is the message; every word on the panel has a job. The folded wave is the hero (the
// brightest trace, the most room); the curve inset says how hard the folder is driven (the swing in
// the circuit's volts, RAIL when it is held flat); the lamps carry only their numbers (the next cell's
// volts while FOLD, SYMMETRY or INPUT is touched); INPUT's red tick, named FOLD, is the input level
// FOLD is set for; at rest the wave says it is drawn for -12 dBFS; CLEAN names the band never folded;
// the meters show a figure only while something passes. The values are in the knob row.
// The Timbre segment carries INPUT beside FOLD and SYMMETRY: the swing is FOLD's volts times INPUT,
// so the two turn the same picture the same way, and a player shaping the fold wants both in hand.

// ---- the engine's numbers -------------------------------------------------------------------
var KA = [0.8333, 0.5743, 0.3768, 0.2673, 0.2829];        // the cells in threshold order: V1 V4 V2 V5 V3
var KB = [0.5000, 1.0338, 1.1281, 1.0907, 1.5446];
var KG = [-12.000, 17.647, -27.777, 36.363, -21.428];
var KT = [], i0;
for (i0 = 0; i0 < 5; i0++) KT.push(KB[i0] / KA[i0]);
var RAIL = 9.513, VMIN = 0.6, VMAX = 10, NOMINAL = 0.25, K_DIRECT = 5;
var EDGES = KT.concat([RAIL]);                            // where the law bends, one side

function law(v) {
  var s = v < 0 ? -1 : 1, m = Math.abs(v);
  if (m > RAIL) { v = s * RAIL; m = RAIL; }               // the rail: held flat
  var y = K_DIRECT * v;
  for (var k = 0; k < 5 && m > KT[k]; k++) y += KG[k] * (KA[k] * v - KB[k] * s);
  return y;
}
function foldVolts(fold) { var p = clamp(fold / 100, 0, 1); return VMIN * Math.pow(VMAX / VMIN, p); }
function toneHz(p) { return 200 * Math.pow(100, p / 100); }
function lowHz(p) { return 20 * Math.pow(50, p / 100); }

// ---- values ---------------------------------------------------------------------------------
function clamp(x, a, b) { return x < a ? a : (x > b ? b : x); }
function known(v, k) { return !!(v[k] && v[k].known); }
function raw(v, k, d) { if (!known(v, k)) return d; var n = parseFloat(v[k].value); return isNaN(n) ? d : n; }
// where the sound has a control now: modulation's place (v[k].now) where something moves it
function cur(v, k, d) {
  var e = v[k];
  if (e && e.known && typeof e.now === "number") return e.min + clamp(e.now, 0, 1) * (e.max - e.min);
  return raw(v, k, d);
}
function signed1(n) { return (n > 0.04 ? "+" : "") + n.toFixed(1); }
function hzTxt(f) { return f >= 1000 ? [(f / 1000).toFixed(f >= 10000 ? 0 : 1), "KHZ"] : [String(Math.round(f)), "HZ"]; }
function dbfs(x) { return x > 1e-9 ? 20 * Math.log(x) / Math.LN10 : -200; }
function fmt(k, x) {
  switch (k) {
  case "in": case "out": return [signed1(x), "DB"];
  case "sym": return [(x > 0.5 ? "+" : "") + Math.round(x), "%"];
  case "tone": return x >= 99.99 ? ["OPEN", ""] : hzTxt(toneHz(x));
  case "low": return x <= 0.01 ? ["OFF", ""] : hzTxt(lowHz(x));
  case "fold": return [String(Math.round(x * 2) / 2), "%"];
  case "mix": return [String(Math.round(x)), "%"];
  }
  return null;
}
function val(v, k) { return known(v, k) ? (fmt(k, raw(v, k, 0)) || [String(v[k].display || ""), ""]) : ["--", ""]; }

// TONE and DRY LOW are knob positions the engine maps to Hz: say the Hz, on every page
push.display(function (key, rv) {
  if (key !== "tone" && key !== "low") return;
  var n = parseFloat(rv);
  if (isNaN(n)) return;
  var f = fmt(key, n);
  return { value: f[0], unit: f[1] };
});

// ---- the panel's colours: brushed aluminium, black legends, blue caps, red lamps ----------------
var ALU = "#c4c6c2", ALU_DK = "#afb1ad";
var INK = "#111214", LEG = "#26282b", DIM = "#55585a", RULE = "#6f7270", FAINT = "#9a9d99";
var BLUE = "#1d4f9c", BLUE_DK = "#173f7d";
var RED = "#e0161f", RED_SET = "#c97a7e", LAMP_OFF = "#4a4c4e", LAMP_RIM = "#1c1d1f";
var KNOB_SKIRT = "#18191b", KNOB_CAP = "#2457a8";
// the display windows the pictures sit in (Pung's pictures are drawn for a dark ground)
var WIN = "#0a0c0f", WIN_GRID = "#23272d", WIN_LAW = "#59606a", WIN_TXT = "#a9afb7", WIN_INK = "#e8eaec";
// the folded wave is the hero: the brightest trace on the panel; the curve inset is in support
var HERO = "#d2e7ff", HERO_SET = "#7ea8e4", HERO_FILL = "#1d3a63", TRACE = "#86b8ff", TRACE_SET = "#5d84bd";
var LOW_FILL = "#30343a", METER = "#86b8ff";

// ---- the layout (960 x 160) ------------------------------------------------------------------
// title 0..20 | INPUT 4..100 | TIMBRE 104..700 | TONE 704..856 | OUTPUT 860..956, y 22..103 |
// the knob row 104..160
var SEC = {
  input: [4, 22, 96, 81], timbre: [104, 22, 596, 81], tone: [704, 22, 152, 81], output: [860, 22, 96, 81]
};
var CB = { x: 110, y: 32, w: 98, h: 66 };      // the transfer curve (supporting)
var WB = { x: 214, y: 32, w: 400, h: 66 };     // the folded wave (the hero)
var TB = { x: 710, y: 32, w: 140, h: 66 };     // TONE and DRY LOW
var LX = 620;                                  // the cells' lamps

function frame(g, r, title) {
  // a 200-series section: a thin black frame, its name set into the top line
  var x = r[0], y = r[1], w = r[2], h = r[3];
  g.fill(x, y + 4, w, 1, INK); g.fill(x, y + h - 1, w, 1, INK);
  g.fill(x, y + 4, 1, h - 4, INK); g.fill(x + w - 1, y + 4, 1, h - 4, INK);
  var tw = g.measure(title) + 8;
  g.fill(x + 6, y + 1, tw, 8, ALU);
  g.text(x + 10, y + 9, title, INK, -1);
}

function ground(g, seg) {
  g.fill(0, 0, 960, 160, ALU);
  // the title, heavy (who this is), and what it is
  g.value(8, 16, "5FOLD", INK, -1); g.value(9, 16, "5FOLD", INK, -1);
  g.text(72, 15, "WEST COAST WAVEFOLDER", LEG, -1);
  g.fill(0, 19, 960, 1, INK);
  frame(g, SEC.input, "INPUT");
  frame(g, SEC.timbre, "TIMBRE");
  frame(g, SEC.tone, "TONE / DRY LOW");
  frame(g, SEC.output, "OUTPUT");
  g.fill(CB.x, CB.y, CB.w, CB.h, WIN);
  g.fill(WB.x, WB.y, WB.w, WB.h, WIN);
  g.fill(TB.x, TB.y, TB.w, TB.h, WIN);
  g.fill(CB.x + CB.w / 2, CB.y + 2, 1, CB.h - 4, WIN_GRID);
  g.fill(CB.x + 2, CB.y + CB.h / 2, CB.w - 4, 1, WIN_GRID);
  g.fill(WB.x + 2, WB.y + WB.h / 2, WB.w - 4, 1, WIN_GRID);
  // the meters' wells
  g.fill(44, 32, 12, 66, INK);
  g.fill(872, 32, 12, 66, INK);
  for (var db = 0; db >= -48; db -= 12) {
    var my = Math.round(97 - (db + 48) / 48 * 64);
    g.fill(57, my, 3, 1, INK); g.fill(885, my, 3, 1, INK);
  }
  // the knob row: a darker strip, a black rule
  g.fill(0, 104, 960, 56, ALU_DK);
  g.fill(0, 104, 960, 1, INK);
  for (var c = 1; c < 8; c++) g.fill(c * 120, 110, 1, seg ? 28 : 44, FAINT);
}
function meterY(db) { return 97 - clamp((db + 48) / 48, 0, 1) * 64; }

// ---- the fold: what the knobs and the signal make of it ------------------------------------------
// The swing the folder is driven to: amp (the sine's peak, V) about off (SYM's offset, V).
function drive(v) {
  var vol = foldVolts(cur(v, "fold", 50)), gin = Math.pow(10, cur(v, "in", 0) / 20) / NOMINAL;
  var off = cur(v, "sym", 0) / 100 * Math.min(vol, RAIL / 2);
  var pk = known(v, "in_peak") ? parseFloat(v.in_peak.value) : NaN;
  var live = !isNaN(pk) && pk > 0.001;           // above -60 dBFS: something is being folded
  var x = live ? pk : NOMINAL;
  return { amp: x * gin * vol, off: off, live: live, peak: pk, measured: !isNaN(pk), volts: vol };
}
// the window shown: up to the next cell the swing has not reached (it waits at the edge), so the
// curve is drawn where it matters and moves only when a new cell is reached
function windowOf(D) {
  var p = D.amp + Math.abs(D.off);
  for (var i = 0; i < EDGES.length; i++) if (EDGES[i] > p) return EDGES[i] * 1.12;
  return 10.6;
}
// the law across [-W, W], exactly: it is straight between its bends
function lawPoints(W, x0, x1, ym, ys, from, to) {
  var bends = [from];
  for (var i = EDGES.length - 1; i >= 0; i--) if (-EDGES[i] > from && -EDGES[i] < to) bends.push(-EDGES[i]);
  for (i = 0; i < EDGES.length; i++) if (EDGES[i] > from && EDGES[i] < to) bends.push(EDGES[i]);
  bends.push(to);
  var pts = [];
  for (i = 0; i < bends.length; i++) {
    var u = bends[i];
    pts.push(x0 + (u + W) / (2 * W) * (x1 - x0), ym - law(u) * ys);
  }
  return pts;
}
function yScaleOf(W) {
  var m = Math.abs(law(W));
  for (var i = 0; i < EDGES.length; i++) if (EDGES[i] < W) m = Math.max(m, Math.abs(law(EDGES[i])));
  return Math.max(m, 0.1) * 1.08;
}

var WAVE = { key: "", pts: null, mean: 0 };
function wavePoints(D, W, Y) {
  var key = D.amp.toFixed(4) + "|" + D.off.toFixed(4) + "|" + W.toFixed(3);
  if (WAVE.key === key) return WAVE;
  var x0 = WB.x + 3, w = WB.w - 6, ym = WB.y + WB.h / 2, ys = (WB.h / 2 - 4) / Y;
  var n = Math.round(w / 1.5), pts = [], sum = 0;
  for (var j = 0; j <= n; j++) {
    var ph = 2 * Math.PI * 2 * j / n;                       // two cycles
    var y = law(D.off + D.amp * Math.sin(ph));
    if (j < n) sum += y;
    pts.push(x0 + w * j / n, ym - y * ys);
  }
  WAVE.key = key; WAVE.pts = pts; WAVE.mean = sum / n; WAVE.ys = ys; WAVE.ym = ym;
  return WAVE;
}
function voltTxt(a) { return (a >= 10 ? String(Math.round(a)) : a.toFixed(a >= 1 ? 1 : 2)) + " V"; }

function timbre(g, v, t) {
  var ok = known(v, "fold") && known(v, "sym") && known(v, "in");
  var D = drive(v), W = windowOf(D), Y = yScaleOf(W);
  var hotF = t === "fold", hotS = t === "sym", hotI = t === "in", hot = hotF || hotS || hotI;
  var x0 = CB.x + 2, x1 = CB.x + CB.w - 2, ym = CB.y + CB.h / 2, ys = (CB.h / 2 - 4) / Y;
  function X(u) { return x0 + (u + W) / (2 * W) * (x1 - x0); }
  // the transfer curve: the cells' bends faint, the law thin, the stretch the signal swings over
  for (var i = 0; i < EDGES.length; i++) {
    if (EDGES[i] >= W) break;
    g.fill(X(EDGES[i]), CB.y + 2, 1, CB.h - 4, WIN_GRID);
    g.fill(X(-EDGES[i]), CB.y + 2, 1, CB.h - 4, WIN_GRID);
  }
  g.poly(lawPoints(W, x0, x1, ym, ys, -W, W), 1.2, ok ? WIN_LAW : WIN_GRID);
  if (!ok) return lamps(g, null, false, false);
  var lo = clamp(D.off - D.amp, -W, W), hi = clamp(D.off + D.amp, -W, W);
  var col = hotF || hotI ? "slot" : D.live ? TRACE : TRACE_SET;
  if (hi - lo > 1e-4) g.poly(lawPoints(W, x0, x1, ym, ys, lo, hi), 2, col);
  g.fill(X(lo), CB.y + CB.h - 4, Math.max(1, X(hi) - X(lo)), 2, col);
  g.fill(X(clamp(D.off, -W, W)) - 1, CB.y + CB.h - 8, 2, 6, hotS ? "slot" : WIN_INK);   // SYM's offset
  // how hard the folder is driven, in the circuit's volts (what FOLD and INPUT set); RAIL past the top
  g.text(CB.x + 4, CB.y + 10, voltTxt(D.amp), hotF || hotI ? "slot" : WIN_TXT, -1, CB.w - 8);
  if (D.off + D.amp > RAIL || D.off - D.amp < -RAIL) g.text(CB.x + CB.w - 4, CB.y + CB.h - 8, "RAIL", WIN_INK, 1);
  // the wave that comes out, on the law's own scale: the hero
  // (filled to its own mean: what leaves the DC blocker, the wave as it is heard)
  var WV = wavePoints(D, W, Y), mean = Math.round(WV.ym - WV.mean * WV.ys);
  if (D.live) g.area(WV.pts, mean, HERO_FILL);
  g.poly(WV.pts, 2.5, hot ? "slot" : D.live ? HERO : HERO_SET);
  if (Math.abs(WV.mean * WV.ys) >= 1.5) {          // the DC the blocker takes out: the output's centre
    for (var d = WB.x + 4; d < WB.x + WB.w - 4; d += 8) g.fill(d, mean, 4, 1, hotS ? "slot" : WIN_TXT);
  }
  // at rest the picture is the calibration case, not the signal: it says so
  if (!D.live) g.text(WB.x + WB.w - 5, WB.y + 10, "AT -12 DBFS IN", WIN_TXT, 1);
  lamps(g, { hi: D.off + D.amp, lo: D.off - D.amp }, D.live, hot);
}
// in a window, each control where it is drawn (g.grip): FOLD up the transfer curve and the wave,
// SYMMETRY across the curve's foot, where its offset is marked
function timbreGrips(g) {
  g.grip(CB.x, CB.y, CB.w, CB.h - 12, { up: "fold", travel: 120 });
  g.grip(CB.x, CB.y + CB.h - 12, CB.w, 12, { across: "sym", travel: CB.w - 4 });
  g.grip(WB.x, WB.y, WB.w, WB.h, { up: "fold", travel: 120 });
}

// the cells, in the order they fold: a lamp's upper half lights for the swing's upper side, its lower
// half for the lower side; the rail last. Touching FOLD, SYMMETRY or INPUT names the next cell's volts.
function lamps(g, lit, live, hot) {
  var next = -1;
  for (var i = 0; i < 6; i++) {
    var cy = 38 + 11 * i, cx = LX + 8;
    var up = !!lit && lit.hi > EDGES[i], dn = !!lit && lit.lo < -EDGES[i], on = live ? RED : RED_SET;
    if (lit && next < 0 && !(up && dn)) next = i;
    g.dot(cx, cy, 5, LAMP_RIM);
    g.dot(cx, cy, 4, LAMP_OFF);
    if (up) g.fill(cx - 3, cy - 4, 7, 4, on);
    if (dn) g.fill(cx - 3, cy, 7, 4, on);
    g.text(LX + 18, cy + 4, i < 5 ? String(i + 1) : "RAIL", up || dn ? INK : LEG, -1);
    if (hot && i === next) g.text(LX + 76, cy + 4, EDGES[i].toFixed(1) + "V", "slot", 1);
  }
}

// ---- INPUT: the level coming in, and the level FOLD is set for -----------------------------------
function inputSec(g, v, t) {
  var D = drive(v), hot = t === "in";
  if (D.live) { var yy = meterY(dbfs(D.peak)); g.fill(45, yy, 10, 97 - yy, METER); }
  // the input level that swings the folder to FOLD's volts: -12 dBFS, less INPUT
  if (known(v, "in")) {
    var setDb = -12 - cur(v, "in", 0), sy = Math.round(meterY(setDb));
    g.fill(40, sy - 1, 20, 2, hot ? "slot" : RED);
    g.text(37, clamp(sy + 4, 41, 99), "FOLD", hot ? "slot" : LEG, 1);
  }
  g.grip(8, 30, 56, 70, { up: "in", travel: -120 }); // the gain in, on its meter (FOLD's tick goes down as it rises)
  // the peak, in large figures, only while something comes in
  if (D.live) {
    g.value(96, 66, String(Math.round(dbfs(D.peak))), INK, 1, 32);
    g.text(96, 78, "DB", LEG, 1);
  }
}

// ---- TONE and DRY LOW: the folded band through TONE, the clean band under DRY LOW ------------------
var FLT_TOP = 21, FLT_BOT = -39; // Pung's filter picture's dB axis
function toneSec(g, v, t) {
  var x = TB.x, y = TB.y, w = TB.w, h = TB.h, tone = cur(v, "tone", 100), low = cur(v, "low", 0);
  var fc = tone >= 99.99 ? 20000 : toneHz(tone);
  var hotT = t === "tone", hotL = t === "low";
  g.filter(x, y, w, h, { cutoff: "tone", type: "LP 6 dB", at: clamp(Math.log(fc / 20) / Math.log(1000), 0, 1),
    color: hotT ? "slot" : TRACE });
  var fx0 = x + 6, fx1 = x + w - 6, top = y + 6, base = y + h - 6;
  function FX(f) { return fx0 + (fx1 - fx0) * clamp(Math.log(f / 20) / Math.log(1000), 0, 1); }
  function DY(db) { return top + (FLT_TOP - clamp(db, FLT_BOT, FLT_TOP)) / (FLT_TOP - FLT_BOT) * (base - top); }
  if (low > 0.01) {
    // the LR4 low side: |H| = 1 / (1 + (f/fc)^4), never folded
    var fl = lowHz(low), pts = [];
    for (var j = 0; j <= 40; j++) {
      var f = 20 * Math.pow(1000, j / 40), m = 1 / (1 + Math.pow(f / fl, 4));
      pts.push(FX(f), DY(20 * Math.log(Math.max(m, 1e-4)) / Math.LN10));
    }
    g.area(pts, base, LOW_FILL);
    g.poly(pts, 1.5, hotL ? "slot" : WIN_INK);
    g.text(x + 6, y + h - 9, "CLEAN", hotL ? "slot" : WIN_INK, -1);   // the band that is never folded
  }
  // DRY LOW across the foot of Pung's filter (which holds TONE): its corner, 20 Hz .. 1 kHz
  g.grip(x, y + h - 20, w, 20, { across: "low", travel: Math.round((fx1 - fx0) * Math.log(50) / Math.log(1000)) });
}

// ---- OUTPUT: what leaves (the device's own output) -----------------------------------------------
function outputSec(g, v, t) {
  var L = v.$live || {}, lv = L.known && typeof L.db === "number" ? L.db : null;
  if (lv === null || lv <= -48) return;                       // at rest: the meter empty, nothing said
  var yy = meterY(lv);
  g.fill(873, yy, 10, 97 - yy, METER);
  g.value(950, 66, String(Math.round(lv)), INK, 1, 56);
  g.text(950, 78, "DB", LEG, 1);
}

// ---- the knob row: the 200-series knob, a black skirt and a blue cap --------------------------------
var NAMES = { in: "INPUT", fold: "FOLD", sym: "SYMMETRY", tone: "TONE", low: "DRY LOW", mix: "MIX", out: "OUTPUT" };
function knob(g, cx, cy, r, f, hot, ok, bip) {
  var a0 = 0.75 * Math.PI, sw = 1.5 * Math.PI, c = hot ? "slot" : BLUE_DK;
  g.arc(cx, cy, r + 3, a0, sw, 2.5, FAINT);
  if (ok) {
    if (bip) {
      var m = a0 + sw / 2, e = a0 + sw * f;
      if (Math.abs(e - m) > 0.02) g.arc(cx, cy, r + 3, Math.min(m, e), Math.abs(e - m), 2.5, c);
    } else if (f > 0.005) g.arc(cx, cy, r + 3, a0, sw * f, 2.5, c);
  }
  g.dot(cx, cy, r, KNOB_SKIRT);
  g.dot(cx, cy, r - 3.5, hot ? "slot" : KNOB_CAP);
  var a = a0 + sw * (ok ? f : 0.5);
  g.line(cx + Math.cos(a) * (r - 5), cy + Math.sin(a) * (r - 5), cx + Math.cos(a) * r, cy + Math.sin(a) * r, 2, "#ffffff");
}
function knobRow(g, v, seg) {
  var kn = v.$knobs || [], t = v.$touched || "";
  var cy = seg ? 124 : 132, r = seg ? 10 : 13, ny = seg ? 119 : 123, vy = seg ? 138 : 146;
  for (var c = 0; c < 8; c++) {
    var k = kn[c] || "";
    if (!k) continue;
    var x = c * 120, hot = k === t, ok = known(v, k), f = ok ? clamp(v[k].frac, 0, 1) : 0.5;
    knob(g, x + 22, cy, r, f, hot, ok, k === "sym");
    if (ok && typeof v[k].now === "number") {   // where modulation has it now
      var a = 0.75 * Math.PI + 1.5 * Math.PI * clamp(v[k].now, 0, 1);
      g.dot(x + 22 + Math.cos(a) * (r + 3), cy + Math.sin(a) * (r + 3), 2.5, "mod");
    }
    g.text(x + 42, ny, NAMES[k] || String((v[k] && v[k].name) || k).toUpperCase(), hot ? "slot" : LEG, -1, 74);
    var fv = val(v, k), vw = g.measure(fv[0], "value");
    g.value(x + 42, vy, fv[0], hot ? "slot" : ok ? INK : DIM, -1, 74);
    if (fv[1] && vw + 4 + g.measure(fv[1]) <= 76) g.text(x + 42 + vw + 4, vy, fv[1], hot ? "slot" : LEG, -1);
  }
  var ps = v.$pages || [];
  if (!seg && ps.length > 1) g.text(952, 15, ((v.$page || 0) + 1) + "/" + ps.length, LEG, 1);
}

function panel(g, v) {
  var seg = !!v.$segmode, t = v.$touched || "";
  g.layer("fivefold|" + (seg ? 1 : 0), function () { ground(g, seg); });
  inputSec(g, v, t);
  timbre(g, v, t);
  timbreGrips(g);
  toneSec(g, v, t);
  outputSec(g, v, t);
  knobRow(g, v, seg);
}

push.theme({ ground: ALU, panel: KNOB_CAP, ink: INK, dim: LEG, rule: RULE, faint: FAINT, accent: BLUE, knob: "pointer" });
push.compartment({
  id: "panel", label: "5Fold", front_panel: true,
  pages: [{ label: "Fold", keys: ["in", "fold", "sym", "tone", "low", "out", "mix"] }],
  segments: [
    { id: "input", label: "Input", rect: SEC.input, keys: ["in"] },
    { id: "timbre", label: "Timbre", rect: SEC.timbre, keys: ["fold", "sym", "in"] },
    { id: "tone", label: "Tone", rect: SEC.tone, keys: ["tone", "low"] },
    { id: "output", label: "Output", rect: SEC.output, keys: ["out", "mix"] }
  ],
  extra_keys: ["in_peak"],
  live_keys: ["in_peak"],
  screen: panel
});
