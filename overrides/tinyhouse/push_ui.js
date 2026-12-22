// TinyHouse (a three-oscillator wavetable synth after Serum, by athousanddetails) on Pung.
//
// TinyHouse is three wavetable oscillators, three sample slots that can turn
// granular, a sub and a noise, two filters, four envelopes, a rack of twelve
// effects in an order of its own, and eight macros a preset names. Its own
// remote panel (src/web_ui.html) is black glass with one green: the tables as
// waterfalls, the frame that plays lit glow-white. Pung's screens keep that
// look and draw the engine's own state, never a stand-in:
//
//   PANEL      the three oscillators, each its table as a waterfall and in
//              front of it the one cycle it plays NOW (wtN_frame: the engine's
//              own read, the two frames either side of Position blended,
//              bent, formant-shifted, synced and shaped), moving as an envelope
//              or LFO moves Position; the filter (Pung's response, the sound's
//              spectrum behind it), the envelope the hands are on, the mix of
//              sub, noise and samples, and the effects rack in the order the
//              sound goes through it
//   OSC 1-3    one oscillator the band wide: the table, the frame it plays,
//              what is done to it after the read (warps from other sources,
//              its route into the filters, the buses)
//   SAMPLE 1-3 the sample, its scan range and loop, and in its Granular kind
//              every grain sounding (smpN_grains: where it reads, how far
//              through its window), the window as the engine draws it
//   MACROS     what each macro is called and which controls it moves, how far
//   FILTER     both filters and how they are wired (serial, parallel, out)
//   ENVELOPES  all four at once, and where the two spare ones point
//   FX         the rack in its order, each effect's picture where its law is
//              in the source (delay taps, reverb decay, compressor curve,
//              Filter FX response)
//   MIX        every source, its level and where it goes
//
// The laws are the engine's (src/dsp/param_map.h, voice.h, engine.cpp, fx.h,
// src/ported/wt_oscillator.h, granular.h); where they read a hidden switch
// this file cannot see (Vital's laws), the Serum law is drawn and said.

// ---- TinyHouse's colours (web_ui.html :root, FXCOLOR) ----------------------------------------
var BG = "#0a0b0c", PANEL = "#101213", LINE = "#1c1f21", LINE2 = "#272b2e", TXT = "#d2d8d3", DIM = "#9aa39d";
var FAINT = "#7b847e", G = "#5be584", G2 = "#2f8f50", G3 = "#173d27", HI = "#d9ffe4", TRACK = "#1f2326", WELL = "#080909";
var FXC = { hyp: "#c48eeb", dst: "#ec7b69", ffx: "#ecd751", cmp: "#f1a355", cho: "#7eb0f1", fln: "#9c94f0", pha: "#e28ddb",
  wid: "#59cfab", dly: "#75d178", dl2: "#a2d369", rev: "#68cbdf", eq: "#ea86ae" };

// ---- values --------------------------------------------------------------------------------------
function known(v, k) { return !!(v[k] && v[k].known); }
function num(v, k, d) { if (!known(v, k)) return d; var n = parseFloat(v[k].value); return isNaN(n) ? d : n; }
function fr(v, k, d) { return known(v, k) ? v[k].frac : d; }
function txt(v, k) { return v[k] ? String(v[k].display || v[k].value || "") : ""; }
function up(s) { return String(s).toUpperCase(); }
function clamp(x, a, b) { return x < a ? a : (x > b ? b : x); }
function hot(v, k) { return v.$touched === k; }
function anyHot(v, ks) { for (var i = 0; i < ks.length; i++) if (v.$touched === ks[i]) return true; return false; }
// where the sound has a key now (TinyHouse's live_mod, the newest voice), 0..1; null: nothing moves it
function nowOf(v, k) { return known(v, k) && typeof v[k].now === "number" ? clamp(v[k].now, 0, 1) : null; }
function moved(v, k) { var n = nowOf(v, k); return n !== null && Math.abs(n - fr(v, k, 0)) > 0.004; }
function numNow(v, k, d, lo, hi) { var n = nowOf(v, k); return n === null ? num(v, k, d) : lo + n * (hi - lo); }
// an enum's option: the module answers its name; a bare number is its index
var OPTM = {}, OPTN = 0;
function opt(v, k, names) {
  if (!known(v, k)) return -1;
  var s = txt(v, k), mk = k + "=" + s;
  if (mk in OPTM) return OPTM[mk];
  var n = parseInt(s, 10), r = -1;
  if (!isNaN(n) && String(n) === s) r = n >= 0 && n < names.length ? n : -1;
  else for (var i = 0; i < names.length; i++) if (up(names[i]) === up(s)) { r = i; break; }
  if (++OPTN > 400) { OPTM = {}; OPTN = 0; }
  OPTM[mk] = r;
  return r;
}
function isOn(v, k) { var s = txt(v, k); return s === "On" || s === "ON" || s === "1"; }
function hex2(n) { var s = Math.round(clamp(n, 0, 255)).toString(16); return s.length < 2 ? "0" + s : s; }
function mix(a, b, t) {
  var pa = [parseInt(a.substr(1, 2), 16), parseInt(a.substr(3, 2), 16), parseInt(a.substr(5, 2), 16)];
  var pb = [parseInt(b.substr(1, 2), 16), parseInt(b.substr(3, 2), 16), parseInt(b.substr(5, 2), 16)];
  return "#" + hex2(pa[0] + (pb[0] - pa[0]) * t) + hex2(pa[1] + (pb[1] - pa[1]) * t) + hex2(pa[2] + (pb[2] - pa[2]) * t);
}
var memo = {}, memoN = 0;
function cached(key, make) { if (!(key in memo)) { if (++memoN > 160) { memo = {}; memoN = 1; } memo[key] = make(); } return memo[key]; }

// ---- the engine's laws (param_map.h, engine.cpp, fx.h) ----------------------------------------
function pot01(x) { return clamp(x / 127, 0, 1); }
function potBi(x) { return clamp((x - 64) / 63, -1, 1); }
function attackSecs(x) { var f = pot01(x); return Math.max(0.003, 0.0005 + 10 * f * f * f * f * f); } // potAttackTime
function envSecs(x) { return Math.pow(10, pot01(x) * 4 - 3); }                                         // potEnvTime
function noteHz(n) { return 440 * Math.pow(2, (n - 69) / 12); }
function cutHz(x) { return noteHz(8 + pot01(x) * 127); }                                                // potFilterNote
function eqHz(x) { return 20 * Math.pow(1000, pot01(x)); }
function eqDb(x) { return (x - 64) / 63 * 24; }
function shelfDb(x) { return x >= 64 ? (x - 64) / 63 * 12 : (x - 64) / 64 * 12; }
function delayMs(x) { return Math.pow(1500, pot01(x)); }
function revT60(x) { return 0.2 * Math.pow(150, pot01(x)); }
function rate3(x) { var f = pot01(x); return 20 * f * f * f; }
function compThresh(x) { return -90 + 120 * pot01(x); }
function compRatio(x) { return Math.pow(100, pot01(x)); }
function compKnee(x) { return 48 * pot01(x); }
function compMakeup(x) { return 24 * pot01(x); }
function compBandDb(x) { return x >= 64 ? (x - 64) / 63 * 24 : (x - 64) / 64 * 24; }
// Pung's filter axis is three decades from 20 Hz: where a cutoff stands on it
function axisAt(hz) { return clamp(Math.log(hz / 20) / Math.LN10 / 3, 0, 1); }
function fltAt(v, k) { return axisAt(cutHz(numNow(v, k, 127, 0, 127))); }

// ---- how the values read (push.display), everywhere ---------------------------------------------
function hzText(f) { return f >= 1000 ? [(f / 1000).toFixed(f >= 10000 ? 1 : 2), "kHz"] : [f >= 100 ? String(Math.round(f)) : f.toFixed(1), "Hz"]; }
function sText(t) { if (t >= 1) return [t.toFixed(t >= 10 ? 1 : 2), "s"]; var m = t * 1000; return [m >= 100 ? String(Math.round(m)) : m >= 10 ? m.toFixed(1) : m.toFixed(2), "ms"]; }
function dbText(x) { return [(x > 0.05 ? "+" : "") + x.toFixed(1), "dB"]; }
function signed(n) { return (n > 0 ? "+" : "") + n; }
function readout(k, rawS) {
  var r = parseFloat(rawS);
  if (isNaN(r)) return null;
  if (/^(vca|flt|me[12])_a$/.test(k)) return sText(attackSecs(r));
  if (/^(vca|flt|me[12])_[dr]$/.test(k)) return sText(envSecs(r));
  if (/^(vca|flt|me[12])_s$/.test(k)) return [String(Math.round(pot01(r) * 100)), "%"];
  if (/^(flt2?|fxf)_freq$/.test(k)) return hzText(cutHz(r));
  if (/^flt2?_gain$/.test(k)) return dbText(24 * pot01(r));
  if (/^(eq[ms]?\d|dist_pre|dist2_pre)_freq$/.test(k) || /^(dly2?_(lo|hi)|rev_damp|rev_lo|chor_filt|phas_freq|split_freq)$/.test(k)) return hzText(eqHz(r));
  if (/^eq[ms]?\d_gain$/.test(k)) return dbText(eqDb(r));
  if (/^(lo|hi)_shelf$/.test(k)) return dbText(shelfDb(r));
  if (/^dly2?_time(r)?$/.test(k)) return sText(delayMs(r) / 1000);
  if (/^dly2?_fb$/.test(k)) return [String(Math.round(Math.min(pot01(r), 0.97) * 100)), "%"];
  if (/^(chor|flan|phas)_fb$/.test(k)) return [String(Math.round(0.8 * pot01(r) * 100)), "%"];
  if (/^(chor|flan|phas)_rate$/.test(k)) return [rate3(r).toFixed(2), "Hz"];
  if (/^chor_d[12]$/.test(k)) return [(30 * pot01(r)).toFixed(1), "ms"];
  if (k === "rev_decay") return sText(revT60(r));
  if (k === "rev_predelay") return sText(0.3 * pot01(r));
  if (k === "fx_wrate") return [(0.05 * Math.pow(100, pot01(r))).toFixed(2), "Hz"];
  if (k === "glide") return sText(0.001 * Math.pow(2000, pot01(r)));
  if (/^comp_thresh\d?$/.test(k)) return dbText(compThresh(r));
  if (k === "comp_ratio") return [compRatio(r).toFixed(1), ":1"];
  if (k === "comp_knee") return [String(Math.round(compKnee(r))), "dB"];
  if (k === "comp_attack") return sText(0.0001 * Math.pow(1000, pot01(r)));
  if (k === "comp_release") return sText(0.01 * Math.pow(300, pot01(r)));
  if (k === "comp_makeup") return dbText(compMakeup(r));
  if (/^comp_gain\d$/.test(k)) return dbText(compBandDb(r));
  if (/^(wt\d|sub|smp\d?)_tune$/.test(k) || k === "pb_range") return [signed(Math.round(r)), "st"];
  if (/^wt\d_sync$/.test(k)) return r <= 0 ? ["OFF", ""] : ["+" + (pot01(r) * 36).toFixed(1), "st"]; // kSyncRangeSemis
  // a level knob is a fader whose gain is its square (potSquared): its gain in dB
  if (/^(wt\d|sub|noise|smp\d?)_level$/.test(k)) return r <= 0 ? ["OFF", ""] : dbText(40 * Math.log(pot01(r)) / Math.LN10);
  if (/^wt\d_pan$/.test(k)) { var p = Math.round(potBi(r) * 100); return [p === 0 ? "C" : (p < 0 ? "L" + (-p) : "R" + p), ""]; }
  if (/^wt\d_(bend|formant)$/.test(k) || /^(flt2?|fxf)_env$/.test(k) || /^me[12]_amt$/.test(k)) return [signed(Math.round(potBi(r) * 100)), ""];
  // a source's filter balance: wholly into Filter 1 at 0, into Filter 2 at 127, shared between (voice.h route)
  if (/_bal$/.test(k)) { var t = clamp(r / 63.5 - 1, -1, 1), b = Math.round(50 * (1 + t)); return [b <= 0 ? "F1" : b >= 100 ? "F2" : (100 - b) + "/" + b, ""]; }
  if (/^(flt2?|fxf)_res$/.test(k) || /^wt\d_spread$/.test(k) || k === "mwidth") return [String(Math.round(pot01(r) * 100)), "%"];
  return null;
}
push.display(function (key, raw) { var r = readout(key, raw); return r ? { value: r[0], unit: r[1] } : undefined; });

// ---- what the encoders are called in a section that already says whose they are (push.short) ---
var SHORTS = [
  [/^wt\d_select$/, "TABLE"], [/^wt\d_table$/, "FILE"], [/^wt\d_pos$/, "POSITION"], [/^wt\d_level$/, "LEVEL"], [/^wt\d_tune$/, "TUNE"],
  [/^wt\d_pan$/, "PAN"], [/^wt\d_bal$/, "F1/F2"], [/^wt\d_fixed$/, "PITCH"], [/^wt\d_uni$/, "UNISON"], [/^wt\d_detune$/, "DETUNE"],
  [/^wt\d_spread$/, "SPREAD"], [/^wt\d_sync$/, "SYNC"], [/^wt\d_bend$/, "BEND"], [/^wt\d_formant$/, "FORMANT"], [/^wt\d_phs$/, "PHASE"],
  [/^wt\d_rph$/, "RAND PHASE"], [/^wt\d_xw$/, "WARP"], [/^wt\d_xs$/, "FROM"], [/^wt\d_xa$/, "AMOUNT"], [/^wt\d_xw2$/, "WARP 2"],
  [/^wt\d_xs2$/, "FROM 2"], [/^wt\d_xa2$/, "AMOUNT 2"], [/^wt\d_wshape$/, "SHAPER"], [/^wt\d_sgain$/, "SHP GAIN"], [/^wt\d_sout$/, "SHP OUT"],
  [/^eq_on$/, "EQ"], [/^wide_on$/, "WIDTH"], [/^dly_on$/, "DELAY"], [/^rev_on$/, "REVERB"], [/^comp_on$/, "COMPRESSOR"], [/^fx_on$/, "RACK"],
  [/^chor_on$/, "CHORUS"], [/^flan_on$/, "FLANGER"], [/^phas_on$/, "PHASER"], [/^fxf_on$/, "FILTER FX"],
  [/_post$/, "ROUTE"], [/_bus1$/, "BUS 1"], [/_bus2$/, "BUS 2"],
  [/^smp\d?_level$/, "LEVEL"], [/^smp\d?_tune$/, "TUNE"], [/^smp\d?_fine$/, "FINE"], [/^smp\d?_fixed$/, "PITCH"], [/^smp\d?_uni$/, "UNISON"],
  [/^smp\d?_det$/, "DETUNE"], [/^smp\d?_spread$/, "SPREAD"], [/^smp\d?_pan$/, "PAN"], [/^smp\d?_kind$/, "KIND"], [/^smp\d?_gdens$/, "DENSITY"],
  [/^smp\d?_glen$/, "LENGTH"], [/^smp\d?_gscan$/, "SCAN"], [/^smp\d?_gstart$/, "START"], [/^smp\d?_gend$/, "END"], [/^smp\d?_gman$/, "MANUAL"],
  [/^smp\d?_gpos$/, "POSITION"], [/^smp\d?_gloop$/, "LOOP"], [/^smp\d?_gloops$/, "LOOP START"], [/^smp\d?_gloope$/, "LOOP END"],
  [/^smp\d?_gwin$/, "WINDOW"], [/^smp\d?_gwinp$/, "WIN PARAM"], [/^smp\d?_gskew$/, "WIN SKEW"], [/^smp\d?_gscx$/, "SCAN RANGE"],
  [/^smp\d?_gscm$/, "SCAN MODE"], [/^smp\d?_gbase$/, "BASE TEMPO"], [/^smp\d?_gsbr$/, "RATE STEP"], [/^smp\d?_glenm$/, "LEN MODE"],
  [/^smp\d?_gdenm$/, "DENS MODE"], [/^smp\d?_grdir$/, "RND DIR"], [/^smp\d?_grgain$/, "RND GAIN"], [/^smp\d?_grpitch$/, "RND PITCH"],
  [/^smp\d?_groff$/, "RND OFFSET"], [/^smp\d?_grlen$/, "RND LENGTH"], [/^smp\d?_grpan$/, "RND PAN"], [/^smp\d?_bal$/, "F1/F2"],
  [/^(flt2?)_type$/, "TYPE"], [/^(flt2?)_freq$/, "CUTOFF"], [/^(flt2?)_res$/, "RESO"], [/^(flt2?)_drive$/, "DRIVE"],
  [/^(flt2?)_gain$/, "GAIN"], [/^(flt2?)_key$/, "KEY TRACK"], [/^flt_vel$/, "VELOCITY"], [/^(flt2?)_cfine$/, "COMB TUNE"], [/^(flt2?)_loop$/, "COMB LOOP"],
  [/^flt\d_out$/, "OUTPUT"], [/^flt\d_bus1$/, "BUS 1"], [/^flt\d_bus2$/, "BUS 2"],
  [/^(vca|flt|me[12])_a$/, "ATTACK"], [/^(vca|flt|me[12])_d$/, "DECAY"], [/^(vca|flt|me[12])_s$/, "SUSTAIN"], [/^(vca|flt|me[12])_r$/, "RELEASE"],
  [/^(flt2?|fxf)_env$/, "ENV AMT"], [/^(flt2?|fxf)_env$/, "ENV AMT"], [/^me[12]_dst$/, "DESTINATION"], [/^me[12]_amt$/, "AMOUNT"], [/^vca_vel$/, "VELOCITY"], [/^vca_vlaw$/, "VEL LAW"],
  [/^sub_wave$/, "WAVE"], [/^noise_type$/, "TYPE"], [/^noise_hp$/, "HIGH-PASS"], [/^noise_lp$/, "LOW-PASS"],
  [/^(sub|noise)_level$/, "LEVEL"], [/^sub_tune$/, "TUNE"], [/^(sub|noise)_bal$/, "F1/F2"]
];
var SHORTM = {};
function shortOf(key) {
  if (key in SHORTM) return SHORTM[key];
  var r = "";
  for (var i = 0; i < SHORTS.length; i++) if (SHORTS[i][0].test(key)) { r = SHORTS[i][1]; break; }
  SHORTM[key] = r;
  return r;
}
push.short(function (key) {
  if (shortOf(key)) return shortOf(key);
  var m = /^(chor|flan|phas|dly2?|rev|comp|dist2?|fxf|hyd|eq[ms]?\d)_(.+)$/.exec(key);
  if (m) {
    var w = { mix: "MIX", rate: "RATE", depth: "DEPTH", depth2: "DEPTH 2", fb: "FEEDBACK", phase: "PHASE", sync: "TEMPO SYNC", on: "ON",
      d1: "DELAY 1", d2: "DELAY 2", filt: "FILTER", fmode: "FILTER MODE", freq: "FREQ", poles: "POLES", time: "TIME L", timer: "TIME R",
      lo: "LO CUT", hi: "HI CUT", mode: "MODE", decay: "DECAY", damp: "DAMP", width: "WIDTH", predelay: "PRE-DELAY", vital: "TYPE",
      vsize: "SIZE", vlocut: "LOW FREQ", vlogain: "LOW GAIN", vhicut: "HIGH FREQ", vhigain: "HIGH GAIN", vchorus: "CHORUS", vchorusf: "CHORUS RATE",
      thresh: "THRESH", ratio: "RATIO", knee: "KNEE", attack: "ATTACK", release: "RELEASE", makeup: "MAKEUP", multi: "MULTIBAND",
      thresh2: "THRESH MID", thresh3: "THRESH HIGH", gain1: "GAIN LOW", gain2: "GAIN MID", gain3: "GAIN HIGH", below: "BELOW", boost: "BOOST CAP",
      drive: "DRIVE", out: "WET GAIN", level: "LEVEL", cal: "LAW", pre: "PRE-FILTER", pre_freq: "PRE FREQ", pre_q: "PRE Q", pre_morph: "PRE MORPH",
      pos: "POSITION", flt: "FILTER", flt_cut: "FLT CUTOFF", flt_res: "FLT RES", flt_blend: "FLT BLEND", type: "TYPE", res: "RESONANCE",
      env: "ENV AMT", wet: "WET", uni: "VOICES", det: "DETUNE", gain: "GAIN", q: "Q" }[m[2]];
    if (w) return w;
  }
  return undefined;
});

// The envelopes' times, as the engine runs them: attack on potAttackTime, decay and release on
// potEnvTime; the Decay macro moves the amp and filter decays by the same pot steps (voice.h)
push.envelopeTimes(function (env) {
  var dOff = 0;
  var dv = env.value ? env.value("decay") : null;
  if (dv !== null && dv !== undefined && !isNaN(parseFloat(dv))) dOff = parseFloat(dv) - 64;
  return env.stages.map(function (s) {
    if (s.plateau || s.raw === null || s.raw === undefined) return null;
    var raw = parseFloat(s.raw);
    if (isNaN(raw)) return null;
    if (s.role === "attack") return attackSecs(raw);
    if (s.role === "decay" && /^(vca|flt)_/.test(s.key || "")) return envSecs(clamp(raw + dOff, 0, 127));
    return envSecs(raw);
  });
});

// Strings the module answers for its pictures and its own pages: no control, no page (the screens
// read the shapes, names and routes they need as extra or live keys)
push.unused(["macro_names", "macro_routes", "smp_gv", "smp2_gv", "smp3_gv", "wt1_shape", "wt2_shape", "wt3_shape",
  "smp_shape", "smp2_shape", "smp3_shape", "wt_on", "data_feed", "demo_now", "preset_now", "macro_edit"]);

push.theme({ ground: BG, panel: PANEL, ink: TXT, dim: DIM, rule: LINE2, faint: TRACK, accent: G, fill: G3, knob: "pointer" });

// ---- the module's digests ------------------------------------------------------------------------
// 64 levels a character, as the module writes them (kQ)
var KQ = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz-_", LUT = [];
for (var q0 = 0; q0 < 128; q0++) LUT.push(-1);
for (var q1 = 0; q1 < KQ.length; q1++) LUT[KQ.charCodeAt(q1)] = q1;
function lv(c) { var q = LUT[c & 127]; return q < 0 ? 31.5 : q; }
// wtN_shape: "<frames>,<samples>,<data>", the loaded table, at most 24 frames of 64
var shapeSeen = {}, shapeOut = {};
function table(v, o) {
  var k = "wt" + o + "_shape", s = known(v, k) ? String(v[k].value || "") : "";
  if (shapeSeen[o] === s) return shapeOut[o];
  shapeSeen[o] = s; shapeOut[o] = null;
  var c1 = s.indexOf(","), c2 = s.indexOf(",", c1 + 1);
  if (c1 < 0 || c2 < 0) return null;
  var nf = parseInt(s.substring(0, c1), 10), ns = parseInt(s.substring(c1 + 1, c2), 10), d0 = c2 + 1;
  if (!(nf > 0) || !(ns > 1) || s.length - d0 < nf * ns) return null;
  var frames = [];
  for (var f = 0; f < nf; f++) {
    var row = [];
    for (var i = 0; i < ns; i++) row.push(lv(s.charCodeAt(d0 + f * ns + i)) / 63 * 2 - 1);
    frames.push(row);
  }
  shapeOut[o] = { frames: frames, nf: nf, ns: ns, id: o + ":" + s.length + ":" + s.substr(-24) + s.substr(s.length >> 1, 24) };
  return shapeOut[o];
}
// wtN_frame: "128,<data>", the cycle the oscillator plays now (null until it answers)
function frameNow(v, o) {
  var k = "wt" + o + "_frame";
  if (!known(v, k)) return null;
  var s = String(v[k].value || ""), c = s.indexOf(",");
  if (c < 0) return null;
  var n = parseInt(s.substring(0, c), 10);
  if (!(n > 1) || s.length - c - 1 < n) return null;
  return cached("fr" + o + s, function () {
    var out = [];
    for (var i = 0; i < n; i++) out.push(lv(s.charCodeAt(c + 1 + i)) / 63 * 2 - 1);
    return out;
  });
}
// smpN_shape: "96,<data>", the loudest sample of each stretch of the slot's sample, 0..1
function smpShape(v, p) {
  var k = p + "_shape", s = known(v, k) ? String(v[k].value || "") : "", c = s.indexOf(",");
  if (c < 0 || s.length < c + 3) return null;
  return cached("ss" + s, function () { var out = []; for (var i = c + 1; i < s.length; i++) out.push(lv(s.charCodeAt(i)) / 63); return out; });
}
// smpN_grains: "<n>,<pos><level>...", every grain sounding: where it reads (0..1) and its window's level
function grains(v, p) {
  var k = p + "_grains", s = known(v, k) ? String(v[k].value || "") : "", c = s.indexOf(",");
  if (c < 0) return [];
  var n = parseInt(s.substring(0, c), 10), out = [];
  for (var i = 0; i < n && c + 2 + 2 * i < s.length; i++) out.push([lv(s.charCodeAt(c + 1 + 2 * i)) / 63, lv(s.charCodeAt(c + 2 + 2 * i)) / 63]);
  return out;
}
function tableName(v, o) {
  var s = txt(v, "wt" + o + "_select");
  if (/^\d+$/.test(s)) { var p = txt(v, "wt" + o + "_table"); s = p ? p.replace(/^.*\//, "").replace(/\.[^.]*$/, "") : (s === "0" ? "Init" : ""); }
  return up(s || "--");
}

// ---- the waterfall: a table back (frame 0) to front (the last), as the remote panel draws it -----
function wfGeo(x, y, w, h, nf) {
  var dx = Math.min(w * 0.2, 90), dy = h * 0.34, fw = w - dx, fh = h - dy;
  return { amp: fh * 0.44, nf: nf, at: function (t) { // t 0..1, back to front
    return { x0: x + dx * (1 - t), x1: x + dx * (1 - t) + fw, ym: y + dy * (1 - t) + fh * 0.5, base: y + dy * (1 - t) + fh };
  } };
}
function wfPts(gm, t, data, stride) {
  var r = gm.at(t), n = data.length, st = stride || 1, pts = [];
  for (var i = 0; i < n; i += st) pts.push(r.x0 + (r.x1 - r.x0) * i / (n - 1), r.ym - data[i] * gm.amp);
  if ((n - 1) % st) pts.push(r.x1, r.ym - data[n - 1] * gm.amp);
  return pts;
}
// in the layer: each frame hides the ones behind it, the far ones dim
function drawTable(g, tb, x, y, w, h, stride) {
  if (!tb) return;
  var gm = wfGeo(x, y, w, h, tb.nf);
  for (var f = 0; f < tb.nf; f++) {
    var t = tb.nf > 1 ? f / (tb.nf - 1) : 1, pts = wfPts(gm, t, tb.frames[f], stride);
    g.area(pts, gm.at(t).base, WELL);
    g.poly(pts, 1, mix(G, WELL, 0.9 - 0.55 * t));
  }
}
// the cycle that plays, at its place in the table, glow-white over a green halo
function drawPlayed(g, data, pos, x, y, w, h, nf, lit, quiet) {
  if (!data) return;
  var gm = wfGeo(x, y, w, h, nf || 24), pts = wfPts(gm, clamp(pos, 0, 1), data, data.length > 96 ? 2 : 1);
  if (!quiet && !lit) g.poly(pts, 4, G2);
  g.poly(pts, 2, lit ? "slot" : (quiet ? FAINT : HI));
}
// a cycle flat across a box (the "as played" picture)
function cyclePts(data, x, y, w, h, cycles) {
  var n = data.length, pts = [], c = cycles || 1, m = n * c;
  for (var i = 0; i <= m; i++) pts.push(x + w * i / m, y + h / 2 - data[i % n] * (h / 2 - 1));
  return pts;
}

// ---- knobs, as the remote panel's: a dark well, the value as a green arc, a glow-white pointer ---
var A0 = Math.PI * 0.75, SWEEP = Math.PI * 1.5;
var BIPOLAR = /_(tune|pan|bend|formant|env|amt|gskew)$|^(lo|hi)_shelf$|^eq[ms]?\d_gain$|^comp_gain\d$|^smp\d?_(fine|pan)$/;
function knob(g, cx, cy, r, f, ok, on, bip, now) {
  g.arc(cx, cy, r, A0, SWEEP, 3, TRACK);
  if (!ok) return;
  var a = A0 + SWEEP * f, col = on ? "slot" : G;
  if (bip) { var m = A0 + SWEEP / 2; if (Math.abs(a - m) > 0.02) g.arc(cx, cy, r, Math.min(a, m), Math.abs(a - m), 3, col); }
  else if (f > 0.004) g.arc(cx, cy, r, A0, SWEEP * f, 3, col);
  g.line(cx + Math.cos(a) * r * 0.3, cy + Math.sin(a) * r * 0.3, cx + Math.cos(a) * r * 0.78, cy + Math.sin(a) * r * 0.78, 2, on ? "slot" : HI);
  if (now === null || now === undefined || Math.abs(now - f) <= 0.004) return;
  var an = A0 + SWEEP * now; // where the sound has it: beside the knob's arc, in the modulation colour
  g.arc(cx, cy, r + 4, A0 + SWEEP * Math.min(f, now), SWEEP * Math.abs(now - f), 1.5, "mod");
  g.dot(cx + Math.cos(an) * (r + 4), cy + Math.sin(an) * (r + 4), 2.6, "mod");
}
var ROW_NAMES = { wt1_pos: "OSC 1 POS", wt2_pos: "OSC 2 POS", wt3_pos: "OSC 3 POS", vca_a: "AMP ATTACK", vca_r: "AMP RELEASE",
  flt_freq: "CUTOFF", flt_res: "RESONANCE", flt_env: "FILTER ENV", fx_wide: "WIDTH", fx_space: "SPACE", hi_shelf: "HIGH SHELF",
  volume: "MASTER", drive: "DRIVE", decay: "DECAY", sub_level: "SUB", bank: "BANK" };
var SEG_NAMES = /^(wt\d|sub|noise|smp\d?|vca|flt)_/;
function rowName(v, k, seg) {
  if (/^mac[1-8]$/.test(k)) { var nm = macroName(v, +k.charAt(3)); return nm || "MACRO " + k.charAt(3); }
  if (!seg && ROW_NAMES[k]) return ROW_NAMES[k];
  return shortOf(k) || up(v[k] && v[k].name || k);
}
function shown(v, k) {
  if (!known(v, k)) return ["--", ""];
  if (/^wt\d_select$/.test(k)) return [tableName(v, k.charAt(2)).replace(/^AKWP /, ""), ""];
  return [txt(v, k), v[k].unit || ""];
}
// the encoder row (y 104..160): each encoder's name, knob and value, from v.$knobs
function encoderRow(g, v) {
  var knobs = v.$knobs || [], seg = !!v.$segmode, inSeg = v.$segmode === "segment";
  g.fill(0, 103, 960, 1, LINE);
  for (var c = 1; c < 8; c++) g.fill(c * 120, 108, 1, seg ? 32 : 46, LINE);
  for (var i = 0; i < 8; i++) {
    var k = knobs[i];
    if (!k || !v[k]) continue;
    var on = hot(v, k), x0 = i * 120;
    g.text(x0 + 8, seg ? 114 : 116, rowName(v, k, inSeg), on ? "slot" : DIM, -1, 108);
    knob(g, x0 + 21, seg ? 128 : 137, seg ? 8 : 11, fr(v, k, 0), known(v, k), on, BIPOLAR.test(k), nowOf(v, k));
    var s = shown(v, k), uw = s[1] ? g.measure(s[1]) + 3 : 0, vy = seg ? 135 : 145;
    g.value(x0 + 40, vy, s[0], on ? "slot" : TXT, -1, 74 - uw);
    if (s[1]) g.text(x0 + 40 + Math.min(74 - uw, g.measure(s[0], "value")) + 3, vy, up(s[1]), DIM, -1);
  }
}

// ---- macros: the names and routes the preset gives -----------------------------------------------
function macroNames(v) { return known(v, "macro_names") ? String(v.macro_names.value || "").split("|") : []; }
function macroName(v, m) { var n = macroNames(v)[m - 1]; return n ? up(n) : ""; }
// "macro:key:travel,..." (travel: how far the control moves over the macro's whole turn, -127..127)
function macroRoutes(v) {
  var s = known(v, "macro_routes") ? String(v.macro_routes.value || "") : "";
  return cached("mr" + s, function () {
    var out = [[], [], [], [], [], [], [], [], []];
    s.split(",").forEach(function (e) {
      var p = e.split(":");
      if (p.length < 3) return;
      var m = parseInt(p[0], 10), t = parseFloat(p[2]);
      if (m >= 1 && m <= 8 && p[1] && !isNaN(t)) out[m].push({ key: p[1], travel: t });
    });
    return out;
  });
}
// a control's name where the screen is not handed its metadata: the key read the way the remote panel names it
var KEYWORD = { wt1: "WT1", wt2: "WT2", wt3: "WT3", flt: "FILTER", flt2: "FILTER 2", smp: "SMP 1", smp2: "SMP 2", smp3: "SMP 3", me1: "ENV 1", me2: "ENV 2",
  vca: "AMP", sub: "SUB", noise: "NOISE", chor: "CHORUS", flan: "FLANGER", phas: "PHASER", dly: "DELAY", dly2: "DELAY 2", rev: "REVERB", comp: "COMP",
  dist: "DIST", dist2: "DIST 2", fxf: "FX FILTER", hyd: "HYPER", eq1: "EQ1", eq2: "EQ2", eq3: "EQ3", eq4: "EQ4", fx: "FX" };
var KEYREST = { pos: "POS", level: "LEVEL", tune: "TUNE", freq: "FREQ", res: "RES", drive: "DRIVE", gain: "GAIN", mix: "MIX", wet: "WET",
  detune: "DETUNE", spread: "SPREAD", pan: "PAN", bend: "BEND", formant: "FORMANT", sync: "SYNC", env: "ENV AMT", a: "ATTACK", d: "DECAY",
  s: "SUSTAIN", r: "RELEASE", time: "TIME", fb: "FEEDBACK", decay: "DECAY", rate: "RATE", depth: "DEPTH", wide: "WIDTH", space: "SPACE",
  gdens: "DENSITY", glen: "LENGTH", gscan: "SCAN", gstart: "START", xa: "WARP", thresh: "THRESH", uni: "UNISON", out: "OUT", bal: "FLT BAL" };
function keyName(v, k) {
  if (v[k] && v[k].name) return up(v[k].name);
  if (/^mac\d$/.test(k)) return "MACRO " + k.charAt(3);
  var m = /^([a-z]+\d?)_(.+)$/.exec(k);
  if (m && KEYWORD[m[1]] && KEYREST[m[2]]) return KEYWORD[m[1]] + " " + KEYREST[m[2]];
  if (k === "volume") return "MASTER GAIN";
  return up(k.replace(/_/g, " "));
}

// ---- the effects rack: Hyper first, then FX Order's seven stages (fx.h process, setFxOrder) -----
// a stage holds one or more effects; each effect: [id, label, its colour, is it switched on, does it sound]
function fxOrder(v) {
  var rank = clamp(Math.round(num(v, "fx_order", 0)), 0, 5039), pool = [0, 1, 2, 3, 4, 5, 6], seq = [], f = 720;
  for (var k = 0; k < 7; k++) {
    var d = Math.floor(rank / f);
    rank %= f;
    seq.push(pool[d]); pool.splice(d, 1);
    if (k < 6) f /= (6 - k);
  }
  return seq;
}
function rackEffects(v) {
  var all = isOn(v, "fx_on"), p = function (k) { return num(v, k, 0) > 0; }, on = function (k) { return isOn(v, k); };
  var cal = opt(v, "dist_cal", ["Off", "On", "Vital", "Vital 2x"]) >= 1;
  var eqAny = false;
  for (var b = 1; b <= 4; b++) if (opt(v, "eq" + b + "_type", EQ_TYPES) > 0) eqAny = true;
  var E = {
    hyp: ["hyp", "HYP", num(v, "hyd_wet", 0) > 0, num(v, "hyd_wet", 0) > 0 && num(v, "hyd_uni", 1) > 1],
    dst: ["dst", "DIST", p("dist_mix") || p("dist2_mix"), (p("dist_mix") && (cal || p("dist_drive"))) || p("dist2_mix")],
    ffx: ["ffx", "FLT", on("fxf_on"), on("fxf_on") && p("fxf_wet")],
    cmp: ["cmp", "COMP", on("comp_on"), on("comp_on") && p("comp_mix")],
    cho: ["cho", "CHOR", on("chor_on"), on("chor_on") && p("chor_mix")],
    fln: ["fln", "FLAN", on("flan_on"), on("flan_on") && p("flan_mix")],
    pha: ["pha", "PHAS", on("phas_on"), on("phas_on") && p("phas_mix")],
    wid: ["wid", "WIDE", on("wide_on"), on("wide_on") && p("fx_wide")],
    dly: ["dly", "DLY", on("dly_on"), on("dly_on") && p("dly_mix") && p("fx_space")],
    dl2: ["dl2", "DLY2", on("dly_on") && p("dly2_mix"), on("dly_on") && p("dly2_mix") && p("fx_space")],
    rev: ["rev", "VERB", on("rev_on"), on("rev_on") && p("rev_mix") && p("fx_space")],
    eq: ["eq", "EQ", on("eq_on"), on("eq_on") && eqAny]
  };
  var STAGES = [["dst"], ["ffx"], ["cmp"], ["cho", "fln", "pha", "wid"], ["dly", "dl2"], ["rev"], ["eq"]];
  var out = [E.hyp], seq = fxOrder(v);
  for (var s = 0; s < 7; s++) STAGES[seq[s]].forEach(function (id) { out.push(E[id]); });
  return out.map(function (e) { return { id: e[0], label: e[1], short: FXSHORT[e[0]], col: FXC[e[0]], on: all && e[2], sounds: all && e[3] }; });
}
var FXSHORT = { hyp: "HYP", dst: "DST", ffx: "FLT", cmp: "CMP", cho: "CHO", fln: "FLN", pha: "PHA", wid: "WID", dly: "DLY", dl2: "DL2", rev: "REV", eq: "EQ" };
var EQ_TYPES = ["Off", "Bell", "Lo Shelf", "Hi Shelf", "Hi Pass", "Lo Pass", "V LoSh", "V Bell", "V HiSh", "V HP", "V LP", "V Notch"];
// the chips, left to right as the sound goes: lit where the effect sounds, outlined where it is on but its mix is 0
function rackChips(g, v, x, y, w, h, focus, lineOf) {
  var fx = rackEffects(v), n = fx.length, cw = Math.floor((w - (n - 1) * 2) / n);
  for (var i = 0; i < n; i++) {
    var e = fx[i], cx = x + i * (cw + 2), lit = focus && focus[e.id];
    if (e.sounds) g.fill(cx, y, cw, h, mix(e.col, BG, lit ? 0.15 : 0.45));
    else { g.fill(cx, y, cw, h, lit ? LINE2 : PANEL); if (e.on) { g.fill(cx, y, cw, 1, e.col); g.fill(cx, y + h - 1, cw, 1, e.col); } }
    g.text(cx + cw / 2, y + h / 2 + 4, lineOf ? lineOf(e) : e.label, e.sounds ? BG : (e.on ? e.col : (lit ? TXT : FAINT)), 0, cw - 2);
  }
  return fx;
}

// ---- the front panel ------------------------------------------------------------------------------
var P = { top: 18, bot: 101, oscW: 200 };
var OSCX = [4, 208, 412];
var R1 = { x: 616, w: 168 }, R2 = { x: 788, w: 168 }, ROWA = { y: 18, h: 47 }, ROWB = { y: 68, h: 33 };
function boxHead(g, x, y, w, title) {
  g.fill(x, y, w, 11, LINE);
  g.text(x + 6, y + 9, title, DIM, -1);
}
// What the panel's layer holds besides the tables: the values that change seldom (a table, a switch,
// an effect on or off, the order of the rack), read raw, so a frame only builds a short string to know
// whether its ground still stands. A knob that turns continuously is never in it.
var SIG_KEYS = ["wt1_select", "wt2_select", "wt3_select", "sub_wave", "noise_type", "smp_kind", "smp2_kind", "smp3_kind", "flt1_out", "flt2_out",
  "fx_on", "fx_order", "dist_cal", "fxf_on", "comp_on", "chor_on", "flan_on", "phas_on", "wide_on", "dly_on", "rev_on", "eq_on",
  "eq1_type", "eq2_type", "eq3_type", "eq4_type", "hyd_uni"];
var SIG_ON = ["wt1_level", "wt2_level", "wt3_level", "smp_level", "smp2_level", "smp3_level", "noise_level", "sub_level",
  "hyd_wet", "dist_mix", "dist2_mix", "dist_drive", "fxf_wet", "comp_mix", "chor_mix", "flan_mix", "phas_mix", "fx_wide", "dly_mix", "dly2_mix", "rev_mix", "fx_space",
  "wt1_bal", "wt2_bal", "wt3_bal", "sub_bal", "noise_bal", "smp_bal", "smp2_bal", "smp3_bal"];
function rawOf(v, k) { return v[k] && v[k].known ? v[k].value : "?"; }
function panelSig(v) {
  var s = "";
  for (var i = 0; i < SIG_KEYS.length; i++) s += rawOf(v, SIG_KEYS[i]) + "|";
  for (var j = 0; j < SIG_ON.length; j++) s += (num(v, SIG_ON[j], 0) > 0 ? "1" : "0");
  return s;
}
function panelGround(g, v, t1, t2, t3) {
  g.layer("th|" + (t1 ? t1.id : "-") + "|" + (t2 ? t2.id : "-") + "|" + (t3 ? t3.id : "-") + "|" + panelSig(v), function () {
    g.fill(0, 0, 960, 160, BG);
    wordmark(g, 8, 12);
    var ts = [t1, t2, t3];
    for (var o = 0; o < 3; o++) {
      var x = OSCX[o], silent = num(v, "wt" + (o + 1) + "_level", 0) <= 0;
      g.fill(x, P.top, P.oscW, P.bot - P.top, PANEL);
      boxHead(g, x, P.top, P.oscW, "");
      g.text(x + 6, P.top + 9, "OSC " + (o + 1), silent ? FAINT : TXT, -1);
      g.text(x + P.oscW - 6, P.top + 9, tableName(v, o + 1), silent ? FAINT : G, 1, P.oscW - 50);
      g.fill(x + 3, P.top + 13, P.oscW - 6, 58, WELL);
      drawTable(g, ts[o], x + 8, P.top + 16, P.oscW - 16, 52, 2);
    }
    [[R1.x, ROWA], [R2.x, ROWA], [R1.x, ROWB], [R2.x, ROWB]].forEach(function (b) { g.fill(b[0], b[1].y, 168, b[1].h, PANEL); boxHead(g, b[0], b[1].y, 168, ""); });
    g.text(R1.x + 6, ROWA.y + 9, filter2Used(v) ? "FILTER 1+2" : "FILTER", TXT, -1);
    // the mix's sources, and the rack's effects in two rows of six, as the sound goes through them
    g.text(R1.x + 6, ROWB.y + 9, "SUB  NOISE  SAMPLE", TXT, -1);
    var tags = [subTag(v), up(txt(v, "noise_type") || ""), sampleTag(v)], ons = [num(v, "sub_level", 0) > 0, num(v, "noise_level", 0) > 0, true];
    for (var i = 0; i < 3; i++) g.text(R1.x + 6 + i * 54, ROWB.y + 29, tags[i], ons[i] ? DIM : FAINT, -1, 50);
    var all = isOn(v, "fx_on");
    g.text(R2.x + 6, ROWB.y + 9, all ? "FX" : "FX BYPASSED", all ? TXT : FAINT, -1);
    var fx = rackEffects(v), cw = 26;
    for (var j = 0; j < fx.length; j++) {
      var e = fx[j], cx = R2.x + 4 + (j % 6) * (cw + 1.6), cy = ROWB.y + 13 + Math.floor(j / 6) * 10;
      if (e.sounds) g.fill(Math.round(cx), cy, cw, 9, mix(e.col, BG, 0.3));
      else if (e.on) g.fill(Math.round(cx), cy + 8, cw, 1, e.col);
      g.text(cx + cw / 2, cy + 8, e.short, e.sounds ? BG : (e.on ? e.col : mix(FAINT, BG, 0.35)), 0, cw);
    }
    g.fill(0, 103, 960, 1, LINE);
  });
}
// the wordmark: TINY in white, HOUSE in green, spaced as the remote panel's
function wordmark(g, x, y) {
  var s = "TINYHOUSE";
  for (var i = 0; i < s.length; i++) g.text(x + i * 10, y, s.charAt(i), i < 4 ? HI : G, -1);
  return x + s.length * 10;
}
function oscBox(g, v, o, tb, segOn) {
  var x = OSCX[o - 1], p = "wt" + o + "_", w = P.oscW;
  var silent = num(v, p + "level", 0) <= 0;
  if (segOn) g.text(x + 6, P.top + 9, "OSC " + o, G, -1);
  if (hot(v, p + "select")) g.text(x + w - 6, P.top + 9, tableName(v, o), "slot", 1, w - 50);
  // the cycle it plays, where it plays it
  var pos = pot01(numNow(v, p + "pos", 0, 0, 127)), data = frameNow(v, o);
  if (!data && tb) data = cached("df" + tb.id + pos.toFixed(3), function () { // a build without wtN_frame: the table's own frames at Position
    var fp = pos * (tb.nf - 1), a = Math.floor(fp), b = Math.min(tb.nf - 1, a + 1), u = fp - a, out = [];
    for (var i = 0; i < tb.ns; i++) out.push(tb.frames[a][i] * (1 - u) + tb.frames[b][i] * u);
    return out;
  });
  drawPlayed(g, data, pos, x + 8, P.top + 16, w - 16, 52, tb ? tb.nf : 24, anyHot(v, [p + "pos", p + "select", p + "bend", p + "formant", p + "sync"]), silent);
  // the rail: Position on its knob's scale, and where the sound has it now
  var ry = P.bot - 9, rx = x + 8, rw = 96, k = pot01(num(v, p + "pos", 0));
  g.fill(rx, ry, rw, 1, LINE2);
  if (known(v, p + "pos")) g.fill(Math.round(rx + rw * k) - 1, ry - 3, 3, 7, hot(v, p + "pos") ? "slot" : HI);
  if (moved(v, p + "pos")) { var nx = rx + rw * nowOf(v, p + "pos"); g.fill(Math.min(nx, rx + rw * k), ry, Math.abs(nx - rx - rw * k), 1, "mod"); g.dot(nx, ry + 0.5, 2.6, "mod"); }
  g.text(x + w - 6, P.bot - 5, oscTags(v, o), silent ? FAINT : DIM, 1, 90);
  // in a window (g.grip): the table by its name and its well, Position along its rail, the level by its tag
  g.grip(x + 3, 20, w - 6, 64, { up: p + "select", travel: 240 });
  g.grip(x + 3, 84, rw + 12, 17, { across: p + "pos", travel: rw });
  g.grip(x + rw + 15, 84, w - rw - 17, 17, { up: p + "level", travel: 120 });
}
function oscTags(v, o) {
  var p = "wt" + o + "_", out = [];
  var l = num(v, p + "level", 0);
  out.push(l <= 0 ? "OFF" : Math.round(40 * Math.log(pot01(l)) / Math.LN10) + "DB");
  var tu = Math.round(num(v, p + "tune", 0)); if (tu) out.push(signed(tu));
  var u = Math.round(num(v, p + "uni", 1)); if (u > 1) out.push("X" + u);
  return out.join(" ");
}
function filterBox(g, v, segOn) {
  var x = R1.x, w = R1.w, y = ROWA.y;
  if (segOn) g.text(x + 6, y + 9, filter2Used(v) ? "FILTER 1+2" : "FILTER", G, -1);
  g.text(x + w - 6, y + 9, up(txt(v, "flt_type") || "--"), hot(v, "flt_type") ? "slot" : G, 1, 80);
  g.grip(x + w - 86, 20, 84, y + 11 - 20, { up: "flt_type", travel: 160 }); // the cutoff and resonance are the response's point
  g.filter(x + 2, y + 12, w - 4, ROWA.h - 13, { cutoff: "flt_freq", at: fltAt(v, "flt_freq"), resonance: "flt_res", type: "flt_type", color: G });
  cutMark(g, v, "flt_freq", x + 2, y + 12, w - 4, ROWA.h - 13);
}
// the filter picture stands at the sound's cutoff (at): the knob's place marked at its foot, the way between in the modulation colour
function cutMark(g, v, k, x, y, w, h) {
  if (!moved(v, k)) return;
  var xk = x + w * axisAt(cutHz(num(v, k, 127))), xn = x + w * fltAt(v, k), yb = y + h - 2;
  g.fill(Math.round(xk), yb - 5, 2, 6, HI);
  g.fill(Math.min(xk, xn), yb - 1, Math.abs(xn - xk), 2, "mod");
  g.dot(xn, yb, 2.8, "mod");
}
function filter2Used(v) {
  if (opt(v, "flt1_out", FOUT) === 3 || opt(v, "flt2_out", FOUT) === 3) return true;
  var srcs = ["wt1", "wt2", "wt3", "sub", "noise", "smp", "smp2", "smp3"];
  for (var i = 0; i < srcs.length; i++) if (num(v, srcs[i] + "_bal", 0) > 0 && routeOf(v, srcs[i]) === 0 && levelOf(v, srcs[i]) > 0) return true;
  return false;
}
var ROUTES = ["Filter", "Direct", "None", "Out"];
function routeOf(v, s) { var r = opt(v, s + "_post", ROUTES); return r < 0 ? 0 : r; }
function levelOf(v, s) { return num(v, s + "_level", 0); }
var ENV_SETS = { amp: ["vca", "AMP"], filter: ["flt", "FILTER ENV"], me1: ["me1", "ENV 1"], me2: ["me2", "ENV 2"] };
function envBox(g, v, which, segOn) {
  var x = R2.x, w = R2.w, y = ROWA.y, e = ENV_SETS[which], p = e[0] + "_";
  g.text(x + 6, y + 9, e[1], segOn ? G : TXT, -1);
  if (which === "amp") { var d = Math.round(num(v, "decay", 64) - 64); if (d) g.text(x + w - 6, y + 9, "DECAY " + signed(d), hot(v, "decay") ? "slot" : DIM, 1); }
  else if (which === "filter") { var a = Math.round(potBi(num(v, "flt_env", 64)) * 100); g.text(x + w - 6, y + 9, "AMT " + signed(a), hot(v, "flt_env") ? "slot" : DIM, 1); }
  g.envelope(x + 3, y + 13, w - 6, ROWA.h - 14, { attack: p + "a", decay: p + "d", sustain: p + "s", release: p + "r", labels: true, color: G });
}
var MIXK = ["sub_level", "noise_level"];
function mixBox(g, v, segOn) {
  var x = R1.x, y = ROWB.y;
  if (segOn) g.text(x + 6, y + 9, "SUB  NOISE  SAMPLE", G, -1);
  for (var i = 0; i < 2; i++) {
    var cx = x + 6 + i * 54, by = y + 16, k = MIXK[i], l = pot01(num(v, k, 0));
    g.fill(cx, by, 48, 3, TRACK);
    if (l > 0) g.fill(cx, by, Math.max(2, Math.round(48 * l)), 3, hot(v, k) ? "slot" : G);
    if (moved(v, k)) g.dot(cx + 48 * nowOf(v, k), by + 1.5, 2.4, "mod");
    // in a window: the level along its bar, the wave (the noise's colour) by its name under it
    g.grip(cx - 3, y + 2, 54, 20, { across: k, travel: 48 });
    g.grip(cx - 3, y + 22, 54, 11, i ? { up: "noise_type", travel: 70 } : { up: "sub_wave", travel: 84 });
  }
  for (var s = 0; s < 3; s++) {
    var sk = (s ? "smp" + (s + 1) : "smp") + "_level", sl = pot01(num(v, sk, 0)), sx = x + 114;
    g.fill(sx, y + 16 + s * 2, 48, 1, TRACK);
    if (sl > 0) g.fill(sx, y + 16 + s * 2, Math.max(2, Math.round(48 * sl)), 1, hot(v, sk) ? "slot" : G);
  }
}
var SUB_W = ["Sine", "Triangle", "Saw", "Square", "Pulse", "Pulse Tr"];
function subTag(v) { var w = opt(v, "sub_wave", SUB_W); return w < 0 ? "" : up(["SINE", "TRI", "SAW", "SQUARE", "PULSE", "PLS TR"][w]); }
function sampleTag(v) {
  var n = 0, gr = 0;
  ["smp", "smp2", "smp3"].forEach(function (p) { if (num(v, p + "_level", 0) > 0) { n++; if (opt(v, p + "_kind", ["Sample", "Granular"]) === 1) gr++; } });
  return n === 0 ? "NONE" : (gr ? (gr === n ? "GRAIN" : "MIXED") : "PLAIN") + (n > 1 ? " X" + n : "");
}
function fxBox(g, v, segOn) {
  var x = R2.x, w = R2.w, y = ROWB.y;
  if (segOn) g.text(x + 6, y + 9, isOn(v, "fx_on") ? "FX" : "FX BYPASSED", G, -1);
  g.text(x + w - 6, y + 9, "SPACE " + Math.round(num(v, "fx_space", 100)), hot(v, "fx_space") ? "slot" : DIM, 1);
  // in a window: the rack's switch by its name, the space by its value, each effect by its chip (a tap turns
  // a switch over; the ones without a switch are dragged up for their mix)
  g.grip(x + 2, y, 84, 12, { up: "fx_on", travel: 28 });
  g.grip(x + w - 74, y, 72, 12, { up: "fx_space", travel: 120 });
  var fx = rackEffects(v), cw = 26;
  for (var j = 0; j < fx.length; j++) {
    var ck = FXKEY[fx[j].id];
    if (ck) g.grip(Math.round(x + 4 + (j % 6) * (cw + 1.6)), y + 12 + Math.floor(j / 6) * 10, 27, 10, /_on$/.test(ck) ? { up: ck, travel: 28 } : { up: ck, travel: 120 });
  }
}
var FXKEY = { hyp: "hyd_wet", dst: "dist_mix", ffx: "fxf_on", cmp: "comp_on", cho: "chor_on", fln: "flan_on", pha: "phas_on", wid: "wide_on",
  dly: "dly_on", dl2: "dly2_mix", rev: "rev_on", eq: "eq_on" };
// segments in the panel's idiom: the active section's heading lit green (Pung's bar lies above it)
var SEGMENTS = [
  { id: "osc1", label: "Osc 1", rect: [4, 18, 200, 83], keys: ["wt1_select", "wt1_pos", "wt1_level", "wt1_tune", "wt1_bend", "wt1_formant", "wt1_uni", "wt1_detune"],
    assign: ["wt1_sync", "wt1_pos", "wt1_level", "wt1_tune", "wt1_bend", "wt1_formant", "wt1_spread", "wt1_detune"] },
  { id: "osc2", label: "Osc 2", rect: [208, 18, 200, 83], keys: ["wt2_select", "wt2_pos", "wt2_level", "wt2_tune", "wt2_bend", "wt2_formant", "wt2_uni", "wt2_detune"],
    assign: ["wt2_sync", "wt2_pos", "wt2_level", "wt2_tune", "wt2_bend", "wt2_formant", "wt2_spread", "wt2_detune"] },
  { id: "osc3", label: "Osc 3", rect: [412, 18, 200, 83], keys: ["wt3_select", "wt3_pos", "wt3_level", "wt3_tune", "wt3_sync", "wt3_uni", "wt3_detune", "wt3_spread"],
    assign: ["wt3_pan", "wt3_pos", "wt3_level", "wt3_tune", "wt3_sync", "wt3_bal", "wt3_detune", "wt3_spread"] },
  { id: "filter", label: "Filter", rect: [616, 18, 168, 47], keys: ["flt_freq", "flt_res", "flt_type", "flt_env", "flt_a", "flt_d", "flt_s", "flt_r"],
    assign: ["flt_freq", "flt_res", "flt_drive", "flt_env", "flt_a", "flt_d", "flt_s", "flt_r"] },
  { id: "amp", label: "Amp", rect: [788, 18, 168, 47], keys: ["vca_a", "vca_d", "vca_s", "vca_r", "vca_vel", "decay", "drive", "volume"] },
  { id: "mix", label: "Mix", rect: [616, 68, 168, 33], keys: ["sub_level", "sub_wave", "sub_tune", "noise_level", "noise_type", "smp_level", "smp2_level", "smp3_level"],
    assign: ["sub_level", "sub_bal", "sub_tune", "noise_level", "noise_lp", "smp_level", "smp2_level", "smp3_level"] },
  { id: "fx", label: "FX", rect: [788, 68, 168, 33], keys: ["fx_on", "fx_space", "fx_wide", "dist_mix", "chor_mix", "phas_mix", "dly_mix", "rev_mix"],
    assign: ["rev_decay", "fx_space", "fx_wide", "dist_mix", "chor_mix", "phas_mix", "dly_mix", "rev_mix"] }
];
function panelEnv(v) {
  if (v.$segment === "filter") return "filter";
  var t = v.$touched || "";
  if (/^flt_[adsr]$/.test(t)) return "filter";
  return "amp";
}
push.compartment({
  id: "panel", group: "The panel", label: "TinyHouse", front_panel: true, draws_segments: true, segments: SEGMENTS,
  // the maker's own two performance pages (ui_hierarchy: Main, Tone)
  pages: [
    { label: "Main", keys: ["flt_freq", "flt_res", "flt_env", "decay", "sub_level", "fx_wide", "fx_space", "bank"] },
    { label: "Tone", keys: ["wt1_pos", "wt2_pos", "wt3_pos", "vca_a", "vca_r", "drive", "hi_shelf", "volume"] }
  ],
  extra_keys: ["wt1_shape", "wt2_shape", "wt3_shape", "wt1_table", "wt2_table", "wt3_table",
    "flt_freq", "flt_res", "flt_env", "decay", "sub_level", "fx_wide", "fx_space", "wt1_pos", "wt2_pos", "wt3_pos", "vca_a", "vca_r",
    "wt1_level", "wt2_level", "wt3_level", "wt1_tune", "wt2_tune", "wt3_tune", "wt1_uni", "wt2_uni", "wt3_uni", "wt1_select", "wt2_select", "wt3_select",
    "flt_type", "flt1_out", "flt2_out", "vca_d", "vca_s", "flt_a", "flt_d", "flt_s", "flt_r",
    "wt1_bal", "wt2_bal", "wt3_bal", "sub_bal", "noise_bal", "smp_bal", "smp2_bal", "smp3_bal",
    "wt1_post", "wt2_post", "wt3_post", "sub_post", "noise_post", "smp_post", "smp2_post", "smp3_post",
    "noise_level", "sub_wave", "noise_type", "smp_level", "smp2_level", "smp3_level", "smp_kind", "smp2_kind", "smp3_kind",
    "fx_on", "fx_order", "hyd_wet", "hyd_uni", "dist_mix", "dist2_mix", "dist_drive", "dist_cal", "fxf_on", "fxf_wet", "comp_on", "comp_mix",
    "chor_on", "chor_mix", "flan_on", "flan_mix", "phas_on", "phas_mix", "wide_on", "dly_on", "dly_mix", "dly2_mix", "rev_on", "rev_mix",
    "eq_on", "eq1_type", "eq2_type", "eq3_type", "eq4_type"],
  live_keys: ["wt1_frame", "wt2_frame", "wt3_frame"],
  screen: function (g, v) {
    var t1 = table(v, 1), t2 = table(v, 2), t3 = table(v, 3), seg = v.$segmode === "segment" ? v.$segment : "";
    panelGround(g, v, t1, t2, t3);
    var x = 98;
    if (v.$name && up(v.$name) !== "TINYHOUSE") g.text(x + 12, 12, up(v.$name), DIM, -1, 420);
    var ps = v.$pages || [];
    if (ps.length > 1 && !v.$segmode) g.text(952, 12, up(ps[v.$page] || "") + "  " + ((v.$page || 0) + 1) + "/" + ps.length, DIM, 1);
    for (var o = 1; o <= 3; o++) oscBox(g, v, o, [t1, t2, t3][o - 1], seg === "osc" + o);
    filterBox(g, v, seg === "filter");
    envBox(g, v, panelEnv(v), seg === "amp" || seg === "filter");
    mixBox(g, v, seg === "mix");
    fxBox(g, v, seg === "fx");
    encoderRow(g, v);
  }
});

// ---- OSC 1-3: one oscillator the band wide ------------------------------------------------------
// left the table with the cycle that plays, then that cycle twice over as it is heard (wtN_frame),
// then what happens to it after the read: the warps another source feeds, its route and sends
var WARPS = ["Off", "Filter LP", "Filter HP", "FM", "PD", "RM", "AM", "SelfPD", "Bend+", "Bend-"];
var FROM = ["Sub", "Osc A", "Osc B", "Osc C", "Noise"];
var SHAPERS = ["Off", "-", "Clip", "Softsign", "Cubic", "Curve"];
function warpLine(v, p, n) {
  var w = opt(v, p + "xw" + n, WARPS), a = num(v, p + "xa" + n, 0);
  if (w <= 0 || a <= 0) return "";
  var s = up(WARPS[w]);
  if (w >= 3 && w <= 6) s += " FROM " + up(FROM[clamp(opt(v, p + "xs" + n, FROM), 0, 4)] || "");
  return s + " " + Math.round(a / 10) + "%";
}
function oscBand(o) {
  var p = "wt" + o + "_";
  return function (g, v) {
    var tb = table(v, o), data = frameNow(v, o), pos = pot01(numNow(v, p + "pos", 0, 0, 127)), silent = num(v, p + "level", 0) <= 0;
    g.layer("ob" + o + (tb ? tb.id : "-"), function () {
      g.fill(0, 0, 952, 86, BG);
      g.fill(0, 0, 330, 86, WELL);
      drawTable(g, tb, 8, 14, 314, 64, 1);
      g.fill(338, 0, 1, 86, LINE);
      g.fill(640, 0, 1, 86, LINE);
    });
    var lit = anyHot(v, [p + "pos", p + "select"]);
    g.text(8, 10, tableName(v, o), hot(v, p + "select") ? "slot" : G, -1, 240);
    g.text(322, 10, "POS " + Math.round(num(v, p + "pos", 0)), hot(v, p + "pos") ? "slot" : DIM, 1);
    if (!tb) g.text(165, 50, "NO TABLE YET", FAINT, 0);
    drawPlayed(g, data, pos, 8, 14, 314, 64, tb ? tb.nf : 24, lit, silent);
    // the rail under it
    var k = pot01(num(v, p + "pos", 0));
    g.fill(8, 82, 314, 1, LINE2);
    g.fill(Math.round(8 + 314 * k) - 1, 79, 3, 7, hot(v, p + "pos") ? "slot" : HI);
    if (moved(v, p + "pos")) { var nx = 8 + 314 * nowOf(v, p + "pos"); g.fill(Math.min(nx, 8 + 314 * k), 82, Math.abs(nx - 8 - 314 * k), 1, "mod"); g.dot(nx, 82.5, 2.8, "mod"); }
    // as heard: two cycles of what the oscillator reads now
    var shp = opt(v, p + "wshape", SHAPERS), sy = num(v, p + "sync", 0);
    var hl = anyHot(v, [p + "bend", p + "formant", p + "sync", p + "wshape", p + "sgain", p + "sout"]);
    g.text(348, 10, "AS IT PLAYS", hl ? "slot" : DIM, -1);
    var tags = [];
    if (o < 3) { var b = Math.round(potBi(num(v, p + "bend", 64)) * 100), f = Math.round(potBi(num(v, p + "formant", 64)) * 100); if (b) tags.push("BEND " + signed(b)); if (f) tags.push("FORM " + signed(f)); }
    if (sy > 0) tags.push("SYNC +" + (pot01(sy) * 36).toFixed(0) + "ST");
    if (shp >= 2) tags.push(up(SHAPERS[shp]));
    g.text(632, 10, tags.join("  "), hl ? "slot" : DIM, 1, 180);
    g.fill(348, 48, 284, 1, LINE);
    if (data) g.poly(cached("ap" + o + v[p + "frame"].value, function () { return cyclePts(data, 348, 16, 284, 64, 2); }), 2, hl ? "slot" : (silent ? FAINT : HI));
    else g.text(490, 52, known(v, p + "frame") ? "" : "--", FAINT, 0);
    // after the read: the warps that act on the stack, the route, the sends
    var x = 650, y = 10;
    g.text(x, y, "THEN", DIM, -1);
    var w1 = warpLine(v, p, ""), w2 = warpLine(v, p, "2"), whot = anyHot(v, [p + "xw", p + "xa", p + "xs", p + "xw2", p + "xa2", p + "xs2"]);
    if (!w1 && !w2) g.text(x + 40, y, "NO WARP FROM ANOTHER SOURCE", FAINT, -1, 250);
    else { g.text(x + 40, y, w1 || w2, whot ? "slot" : TXT, -1, 250); if (w1 && w2) g.text(x + 40, y + 12, w2, whot ? "slot" : TXT, -1, 250); }
    sourceRoute(g, v, "wt" + o, x, 46, 296);
  };
}
// where one source goes: into the filters (and how it is shared between them), straight to the amp,
// to the buses only, or past the effects; and what it sends to Bus 1 and 2 (voice.h addSource, route)
function sourceRoute(g, v, s, x, y, w) {
  var r = routeOf(v, s), lit = anyHot(v, [s + "_post", s + "_bal", s + "_bus1", s + "_bus2"]);
  var b1 = pot01(num(v, s + "_bus1", 0)), b2 = pot01(num(v, s + "_bus2", 0));
  g.text(x, y, "ROUTE", DIM, -1);
  var words = ["INTO THE FILTERS", "PAST THE FILTERS, TO THE AMP", "ONLY TO THE BUSES", "PAST THE EFFECTS"][r];
  g.text(x + 46, y, words, lit ? "slot" : TXT, -1, w - 46);
  if (r === 0) {
    var t = clamp(num(v, s + "_bal", 0) / 63.5 - 1, -1, 1), wb = 0.5 * (1 + t), bw = w - 92;
    g.text(x + 46, y + 16, "F1", wb < 1 ? TXT : FAINT, -1);
    g.text(x + w, y + 16, "F2", wb > 0 ? TXT : FAINT, 1);
    g.fill(x + 64, y + 12, bw, 3, TRACK);
    g.fill(x + 64, y + 12, Math.round(bw * (1 - wb)), 3, G);
    g.fill(x + 64 + Math.round(bw * (1 - wb)), y + 12, bw - Math.round(bw * (1 - wb)), 3, G2);
  }
  g.text(x, y + 32, "BUS 1", DIM, -1); g.text(x + w / 2, y + 32, "BUS 2", DIM, -1);
  g.fill(x + 40, y + 29, w / 2 - 50, 2, TRACK); if (b1 > 0) g.fill(x + 40, y + 29, Math.max(2, Math.round((w / 2 - 50) * b1)), 2, G);
  g.fill(x + w / 2 + 40, y + 29, w / 2 - 40, 2, TRACK); if (b2 > 0) g.fill(x + w / 2 + 40, y + 29, Math.max(2, Math.round((w / 2 - 40) * b2)), 2, G);
}
function oscComp(o) {
  var p = "wt" + o + "_";
  var uni = o < 3 ? [p + "uni", p + "detune", p + "spread", p + "sync", p + "bend", p + "formant", p + "phs", p + "rph"]
                  : [p + "uni", p + "detune", p + "spread", p + "sync", p + "phs", p + "rph"];
  return {
    id: "osc" + o, group: "Oscillators", label: "Osc " + o,
    pages: [
      { label: "Osc " + o, keys: [p + "select", p + "pos", p + "level", p + "tune", p + "pan", p + "bal", p + "fixed", p + "table"] },
      { label: "Unison " + o, keys: uni },
      { label: "Warps " + o, keys: [p + "xw", p + "xs", p + "xa", p + "xw2", p + "xs2", p + "xa2"] },
      { label: "Shaper " + o, keys: [p + "wshape", p + "sgain", p + "sout", p + "post", p + "bus1", p + "bus2"] }
    ],
    extra_keys: [p + "shape", p + "table", p + "select", p + "pos", p + "level", p + "sync", p + "wshape", p + "sgain", p + "sout",
      p + "xw", p + "xa", p + "xs", p + "xw2", p + "xa2", p + "xs2", p + "post", p + "bal", p + "bus1", p + "bus2"].concat(o < 3 ? [p + "bend", p + "formant"] : []),
    live_keys: [p + "frame"],
    screen: oscBand(o)
  };
}
push.compartment(oscComp(1));
push.compartment(oscComp(2));
push.compartment(oscComp(3));

// ---- SAMPLE 1-3: the sample, its range, and its grains -----------------------------------------
var KINDS = ["Sample", "Granular"], GLOOP = ["Off", "Forward", "PingPong"], GWIN = ["Tukey", "ExpDec", "Triangle", "BlackmanHarris", "Gaussian"];
// the grain window, the engine's grainWindow (granular.h): shape, Param 0..100, Skew -100..100, x 0..1
function grainWin(shape, param, skew, x) {
  var a = clamp(param, 0, 100) * 0.01;
  if (shape !== 1) {
    var c = 0.5 + clamp(skew, -100, 100) / 200;
    if (c <= 0) x = 0.5 + 0.5 * x; else if (c >= 1) x = 0.5 * x; else x = x < c ? 0.5 * x / c : 0.5 + 0.5 * (x - c) / (1 - c);
  }
  var pi = Math.PI;
  switch (shape) {
  case 1: { var k = param * 0.1; return Math.exp(-k * k * x); }
  case 2: return (1 - a) + a * (1 - Math.abs(2 * x - 1));
  case 3: return (1 - a) + a * (0.35875 - 0.48829 * Math.cos(2 * pi * x) + 0.14128 * Math.cos(4 * pi * x) - 0.01168 * Math.cos(6 * pi * x));
  case 4: { if (param <= 0) return 1; var d = x - 0.5; return Math.exp(-d * d / (2 * (0.05 / param))); }
  default: {
    if (a <= 0) return 1;
    var h = a * 0.5;
    if (x < h) return 0.5 * (1 - Math.cos(pi * x / h));
    if (x > 1 - h) return 0.5 * (1 - Math.cos(pi * (1 - x) / h));
    return 1;
  }
  }
}
function sampleBand(si) {
  var p = si === 1 ? "smp" : "smp" + si;
  return function (g, v) {
    var sh = smpShape(v, p), gran = opt(v, p + "_kind", KINDS) === 1, lvl = num(v, p + "_level", 0);
    var x = 8, y = 16, w = 620, h = 62, mid = y + h / 2;
    g.fill(0, 0, 952, 86, BG);
    g.fill(x - 4, y - 2, w + 8, h + 4, WELL);
    g.text(8, 10, "SAMPLE " + si, lvl > 0 ? G : FAINT, -1);
    g.text(76, 10, gran ? "GRANULAR" : "PLAIN", hot(v, p + "_kind") ? "slot" : DIM, -1);
    g.text(628, 10, lvl <= 0 ? "LEVEL OFF" : "LEVEL " + txt(v, p + "_level") + " " + up((v[p + "_level"] || {}).unit || ""), hot(v, p + "_level") ? "slot" : DIM, 1);
    if (!sh) { g.text(x + w / 2, mid + 4, "NO SAMPLE IN THIS SLOT: THE PRESET BRINGS ONE", FAINT, 0); }
    else {
      // the scan's range (Start..End) and its loop, under the sample
      var st = num(v, p + "_gstart", 0) / 100, en = num(v, p + "_gend", 100) / 100, lm = opt(v, p + "_gloop", GLOOP);
      if (gran) {
        g.fill(Math.round(x + w * st), y - 2, Math.max(1, Math.round(w * (en - st))), h + 4, G3);
        if (lm > 0) {
          var ls = num(v, p + "_gloops", 0) / 100, le = num(v, p + "_gloope", 100) / 100;
          g.fill(Math.round(x + w * ls), y + h + 3, Math.max(1, Math.round(w * (le - ls))), 2, anyHot(v, [p + "_gloop", p + "_gloops", p + "_gloope"]) ? "slot" : G);
        }
      }
      var n = sh.length, top = [], bot = [];
      for (var i = 0; i < n; i++) { var xx = x + w * i / (n - 1); top.push(xx, mid - sh[i] * (h / 2 - 2)); bot.push(xx, mid + sh[i] * (h / 2 - 2)); }
      g.poly(top, 1.5, lvl > 0 ? G : FAINT); g.poly(bot, 1.5, lvl > 0 ? G : FAINT);
      if (gran) {
        g.fill(Math.round(x + w * st), y - 2, 2, h + 4, hot(v, p + "_gstart") ? "slot" : HI);
        g.fill(Math.round(x + w * en) - 2, y - 2, 2, h + 4, hot(v, p + "_gend") ? "slot" : DIM);
        if (isOn(v, p + "_gman")) { var mp = num(v, p + "_gpos", 0) / 100; g.fill(Math.round(x + w * mp) - 1, y - 2, 3, h + 4, hot(v, p + "_gpos") ? "slot" : "mod"); }
        // every grain sounding now: where it reads, as tall as its window has it
        var gs = grains(v, p);
        for (var j = 0; j < gs.length; j++) {
          var gx = x + w * gs[j][0], gh = Math.max(2, (h / 2 - 2) * gs[j][1]);
          g.fill(Math.round(gx), Math.round(mid - gh), 2, Math.round(2 * gh), HI);
        }
        if (gs.length) g.text(628, 84, gs.length + " GRAINS NOW", HI, 1);
      }
    }
    // right: the window every grain is shaped by, and the density and length
    var rx = 650, rw = 294;
    g.fill(rx - 10, 0, 1, 86, LINE);
    if (gran) {
      var ws = opt(v, p + "_gwin", GWIN), wp = num(v, p + "_gwinp", 100), sk = num(v, p + "_gskew", 0);
      var wl = anyHot(v, [p + "_gwin", p + "_gwinp", p + "_gskew"]);
      g.text(rx, 10, "WINDOW  " + up(GWIN[Math.max(0, ws)] || ""), wl ? "slot" : DIM, -1);
      var pts = cached("gw" + ws + "," + wp + "," + sk, function () { var o = []; for (var q = 0; q <= 64; q++) o.push(rx + 130 * q / 64, 74 - grainWin(Math.max(0, ws), wp, sk, q / 64) * 54); return o; });
      g.area(pts, 74, G3); g.poly(pts, 2, wl ? "slot" : G);
      g.fill(rx, 74, 130, 1, LINE2);
      var kd = pot01(numNow(v, p + "_gdens", 32, 0, 127)), kl = pot01(numNow(v, p + "_glen", 64, 0, 127));
      var N = 30 * kd, T = 10 * kl * kl * kl * kl; // granular.h grainDensityN, grainLengthSeconds (Free mode)
      var dl = anyHot(v, [p + "_gdens", p + "_glen"]);
      g.text(rx + 150, 30, "DENSITY", DIM, -1); g.value(rx + 150, 48, N.toFixed(1), dl ? "slot" : TXT, -1, 64);
      g.text(rx + 222, 30, "LENGTH", DIM, -1); var ts = sText(T); g.value(rx + 222, 48, ts[0], dl ? "slot" : TXT, -1, 50); g.text(rx + 222, 60, up(ts[1]), DIM, -1);
      g.text(rx + 150, 60, "AT ONCE", DIM, -1);
      g.text(rx + 150, 78, "SCAN " + Math.round(num(v, p + "_gscan", 100)) + "%", hot(v, p + "_gscan") ? "slot" : DIM, -1, 144);
    } else {
      g.text(rx, 10, "A PLAIN SAMPLE", DIM, -1);
      g.text(rx, 30, "PLAYED AT THE KEY'S PITCH" + (opt(v, p + "_fixed", ["Track", "Fixed"]) === 1 ? " (FIXED)" : ""), TXT, -1, rw);
      g.text(rx, 48, "SWITCH KIND TO GRANULAR", FAINT, -1, rw);
      g.text(rx, 60, "FOR THE GRAIN CLOUD", FAINT, -1, rw);
    }
  };
}
function sampleComp(si) {
  var p = si === 1 ? "smp" : "smp" + si;
  var k = function (s) { return p + "_" + s; };
  return {
    id: "sample" + si, group: "Samples", label: "Sample " + si,
    pages: [
      { label: "Sample " + si, keys: [k("level"), k("kind"), k("tune"), k("fine"), k("fixed"), k("pan"), k("uni"), k("det")] },
      { label: "Grain " + si, keys: [k("gdens"), k("glen"), k("gscan"), k("gstart"), k("gend"), k("gman"), k("gpos"), k("spread")] },
      { label: "Loop " + si, keys: [k("gloop"), k("gloops"), k("gloope"), k("gwin"), k("gwinp"), k("gskew"), k("gscx")] },
      { label: "Random " + si, keys: [k("grdir"), k("grgain"), k("grpitch"), k("groff"), k("grlen"), k("grpan")] },
      { label: "Tempo " + si, keys: [k("gscm"), k("gbase"), k("gsbr"), k("glenm"), k("gdenm")] },
      { label: "Route " + si, keys: [k("post"), k("bal"), k("bus1"), k("bus2")] }
    ],
    extra_keys: [k("shape"), k("kind"), k("level"), k("gstart"), k("gend"), k("gloop"), k("gloops"), k("gloope"), k("gman"), k("gpos"),
      k("gwin"), k("gwinp"), k("gskew"), k("gdens"), k("glen"), k("gscan"), k("fixed")],
    live_keys: [k("grains")],
    screen: sampleBand(si)
  };
}
push.compartment(sampleComp(1));
push.compartment(sampleComp(2));
push.compartment(sampleComp(3));

// ---- MACROS: what each is called and what it moves ----------------------------------------------
push.compartment({
  id: "macros", group: "Shaping", label: "Macros",
  pages: [{ label: "Macros", keys: ["mac1", "mac2", "mac3", "mac4", "mac5", "mac6", "mac7", "mac8"] }],
  extra_keys: ["macro_names", "macro_routes"],
  screen: function (g, v) {
    var routes = macroRoutes(v), any = false;
    for (var m = 1; m <= 8; m++) {
      var x0 = (m - 1) * 119, x = x0 + 6, cw = 107, on = hot(v, "mac" + m), rs = routes[m], nm = macroName(v, m);
      if (m > 1) g.fill(x0, 4, 1, 78, LINE);
      g.text(x, 10, nm || "MACRO " + m, on ? "slot" : (rs.length ? G : FAINT), -1, cw);
      if (!rs.length) { g.text(x, 28, "MOVES NOTHING", FAINT, -1, cw); continue; }
      any = true;
      var pos = pot01(num(v, "mac" + m, 0));
      for (var i = 0; i < rs.length && i < 4; i++) {
        var r = rs[i], y = 24 + i * 15, t = clamp(r.travel / 127, -1, 1);
        g.text(x, y, keyName(v, r.key), on ? TXT : DIM, -1, cw);
        // how far it moves the control over the macro's turn, and how far it has taken it now
        var bx = x, bw = cw, c0 = t >= 0 ? bx : bx + bw;
        g.fill(bx, y + 3, bw, 2, TRACK);
        g.fill(Math.round(Math.min(c0, c0 + bw * t)), y + 3, Math.max(1, Math.round(Math.abs(bw * t))), 2, G2);
        g.fill(Math.round(Math.min(c0, c0 + bw * t * pos)), y + 3, Math.round(Math.abs(bw * t * pos)), 2, on ? "slot" : G);
      }
      if (rs.length > 4) g.text(x + cw, 84, "+" + (rs.length - 4) + " MORE", DIM, 1);
    }
    if (!any && !known(v, "macro_routes")) g.text(476, 50, "THE PRESET NAMES ITS MACROS AND WHAT THEY MOVE", FAINT, 0);
  }
});

// ---- FILTER: both filters, and how they are wired -----------------------------------------------
var FOUT = ["Master", "None", "Out", "Filter"];
function filterHalf(g, v, n, x, w) {
  var p = n === 1 ? "flt_" : "flt2_", used = n === 1 || filter2Used(v);
  var lit = anyHot(v, [p + "freq", p + "res", p + "type", p + "drive", p + "gain", p + "key"]);
  g.text(x, 10, "FILTER " + n, used ? (lit ? "slot" : TXT) : FAINT, -1);
  g.text(x + w, 10, up(txt(v, p + "type") || "--") + "  " + (known(v, p + "freq") ? txt(v, p + "freq") + " " + up(v[p + "freq"].unit || "") : ""), used ? G : FAINT, 1, w - 70);
  g.filter(x, 14, w, 70, { cutoff: p + "freq", at: fltAt(v, p + "freq"), resonance: p + "res", type: p + "type", color: used ? G : FAINT });
  cutMark(g, v, p + "freq", x, 14, w, 70);
}
push.compartment({
  id: "filter", group: "Shaping", label: "Filter",
  pages: [
    { label: "Filter 1", keys: ["flt_type", "flt_freq", "flt_res", "flt_drive", "flt_gain", "flt_env", "flt_key", "flt_vel"] },
    { label: "Filter 2", keys: ["flt2_type", "flt2_freq", "flt2_res", "flt2_drive", "flt2_gain", "flt2_env", "flt2_key"] },
    { label: "Comb", keys: ["flt_cfine", "flt_loop", "flt2_cfine", "flt2_loop", "flt_vdl"] },
    { label: "Outputs", keys: ["flt1_out", "flt1_bus1", "flt1_bus2", "flt2_out", "flt2_bus1", "flt2_bus2"] }
  ],
  extra_keys: ["flt_type", "flt_freq", "flt_res", "flt2_type", "flt2_freq", "flt2_res", "flt1_out", "flt2_out",
    "wt1_bal", "wt2_bal", "wt3_bal", "sub_bal", "noise_bal", "smp_bal", "smp2_bal", "smp3_bal",
    "wt1_post", "wt2_post", "wt3_post", "sub_post", "noise_post", "smp_post", "smp2_post", "smp3_post",
    "wt1_level", "wt2_level", "wt3_level", "sub_level", "noise_level", "smp_level", "smp2_level", "smp3_level"],
  screen: function (g, v) {
    g.fill(0, 0, 952, 86, BG);
    filterHalf(g, v, 1, 4, 370);
    filterHalf(g, v, 2, 578, 370);
    // the wiring between them (voice.h: Filter 1's output Filter runs it into Filter 2; Filter 2's
    // Filter runs it first, into Filter 1)
    var o1 = opt(v, "flt1_out", FOUT), o2 = opt(v, "flt2_out", FOUT), x = 386, w = 180, lit = anyHot(v, ["flt1_out", "flt2_out"]);
    g.fill(x - 6, 0, 1, 86, LINE); g.fill(x + w + 6, 0, 1, 86, LINE);
    g.text(x + w / 2, 10, "WIRING", DIM, 0);
    // voice.h: Filter 2's output Filter runs it first, into Filter 1; else Filter 1's runs it into Filter 2.
    // Master is the amp and the rack, None the buses only, Out past the rack.
    var OUTW = ["MASTER", "THE BUSES ONLY", "OUT, PAST FX", "NOWHERE BUT THE BUSES"], desc;
    if (o2 === 3) desc = ["FILTER 2", "INTO FILTER 1", "TO " + OUTW[Math.max(0, o1)]];
    else if (o1 === 3) desc = ["FILTER 1", "INTO FILTER 2", "TO " + OUTW[Math.max(0, o2)]];
    else desc = ["SIDE BY SIDE", "F1 TO " + OUTW[Math.max(0, o1)], filter2Used(v) ? "F2 TO " + OUTW[Math.max(0, o2)] : "F2 UNUSED"];
    for (var i = 0; i < 3; i++) g.text(x + w / 2, 28 + i * 13, desc[i], lit ? "slot" : (i ? TXT : G), 0, w);
    // which sources feed the filters, and each one's share of Filter 1 (green) and Filter 2 (dark green)
    var srcs = [["wt1", "1"], ["wt2", "2"], ["wt3", "3"], ["sub", "S"], ["noise", "N"], ["smp", "A"], ["smp2", "B"], ["smp3", "C"]];
    var cw = w / 8;
    g.text(x + w / 2, 70, "INTO THE FILTERS", DIM, 0);
    for (var j = 0; j < 8; j++) {
      var s = srcs[j][0], on = levelOf(v, s) > 0 && routeOf(v, s) === 0, t = clamp(num(v, s + "_bal", 0) / 63.5 - 1, -1, 1);
      var cx = Math.round(x + cw * j + 3);
      g.text(cx + 4, 84, srcs[j][1], on ? TXT : FAINT, -1);
      if (on) { var h1 = Math.round(14 * (1 - t) / 2); g.fill(cx + 13, 72, 3, 14, TRACK); g.fill(cx + 13, 72, 3, h1, G); g.fill(cx + 13, 72 + h1, 3, 14 - h1, G2); }
    }
  }
});

// ---- ENVELOPES: all four at once ----------------------------------------------------------------
function envPanel(g, v, set, x, w, title, foot, lit) {
  var p = set + "_";
  g.text(x, 10, title, lit ? G : DIM, -1);
  g.envelope(x, 14, w, 56, { attack: p + "a", decay: p + "d", sustain: p + "s", release: p + "r", labels: true, color: lit ? G : mix(G, BG, 0.45) });
  if (foot) g.text(x, 84, foot[0], foot[1] ? (lit ? TXT : DIM) : FAINT, -1, w);
}
push.compartment({
  id: "envelopes", group: "Shaping", label: "Envelopes",
  pages: [
    { label: "Amp", keys: ["vca_a", "vca_d", "vca_s", "vca_r", "vca_vel", "vca_vlaw", "decay"] },
    { label: "Filter Env", keys: ["flt_a", "flt_d", "flt_s", "flt_r", "flt_env", "flt2_env"] },
    { label: "Env 1", keys: ["me1_a", "me1_d", "me1_s", "me1_r", "me1_dst", "me1_amt"] },
    { label: "Env 2", keys: ["me2_a", "me2_d", "me2_s", "me2_r", "me2_dst", "me2_amt"] }
  ],
  extra_keys: ["vca_a", "vca_d", "vca_s", "vca_r", "flt_a", "flt_d", "flt_s", "flt_r", "me1_a", "me1_d", "me1_s", "me1_r", "me2_a", "me2_d", "me2_s", "me2_r",
    "me1_dst", "me1_amt", "me2_dst", "me2_amt", "flt_env", "flt2_env", "decay", "vca_vel"],
  screen: function (g, v) {
    g.fill(0, 0, 952, 86, BG);
    var page = v.$page || 0, w = 226;
    var d = Math.round(num(v, "decay", 64) - 64);
    envPanel(g, v, "vca", 4, w, "AMP" + (d ? "  DECAY " + signed(d) : ""), ["VELOCITY " + Math.round(pot01(num(v, "vca_vel", 100)) * 100) + "%", true], page === 0);
    var a1 = Math.round(potBi(num(v, "flt_env", 64)) * 100), a2 = Math.round(potBi(num(v, "flt2_env", 64)) * 100);
    envPanel(g, v, "flt", 242, w, "FILTER", ["F1 " + signed(a1) + "  F2 " + signed(a2), a1 !== 0 || a2 !== 0], page === 1);
    for (var e = 1; e <= 2; e++) {
      var dst = txt(v, "me" + e + "_dst"), amt = Math.round(potBi(num(v, "me" + e + "_amt", 64)) * 100);
      var off = !dst || up(dst) === "NONE" || dst === "0" || amt === 0;
      envPanel(g, v, "me" + e, 242 + 238 * e, w, "ENV " + e, [off ? "POINTS NOWHERE" : "TO " + up(dst) + " " + signed(amt), !off], page === e + 1);
    }
    for (var c = 1; c < 4; c++) g.fill(4 + 238 * c - 6, 2, 1, 82, LINE);
  }
});

// ---- FX: the rack in its order, and the effect the page is on ----------------------------------
var FX_PAGES = {}; // page label -> effect id
function fxPage(label, id, keys) { FX_PAGES[label] = id; return { label: label, keys: keys }; }
function delayPic(g, v, set, x, y, w, h) {
  var bpm = v.$live && v.$live.bpm > 0 ? v.$live.bpm : 120, sc = isOn(v, "dly_sync") ? 120 / bpm : 1;
  var l = delayMs(num(v, set + "_time", 94)) * sc, r = delayMs(num(v, set + "_timer", 94)) * sc, f = Math.min(pot01(num(v, set + "_fb", 50)), 0.97);
  var ping = opt(v, set + "_mode", ["Stereo", "Ping-Pong"]) === 1, taps = [], span = 1;
  for (var k = 1; k <= 24; k++) {
    var a = Math.pow(f, k - 1);
    if (a < 0.03) break;
    if (ping) taps.push([k * l, a, k % 2 ? 0 : 1]); else { taps.push([k * l, a, 0]); taps.push([k * r, a, 1]); }
  }
  taps.forEach(function (t) { span = Math.max(span, t[0]); });
  span *= 1.05;
  var mid = y + h / 2, col = FXC[set === "dly" ? "dly" : "dl2"];
  g.fill(x, mid, w, 1, LINE2);
  g.fill(x, y + 2, 3, h / 2 - 3, HI);
  g.text(x + 8, y + 10, "L", DIM, -1); g.text(x + 8, y + h - 2, "R", DIM, -1);
  taps.forEach(function (t) { var tx = x + 6 + t[0] / span * (w - 12), th = t[1] * (h / 2 - 4); g.fill(Math.round(tx), t[2] ? mid + 2 : Math.round(mid - 1 - th), 3, Math.round(th), t[2] ? mix(col, BG, 0.4) : col); });
  var st = sText(span / 1000);
  g.text(x + w, y + h - 2, st[0] + " " + up(st[1]) + (sc !== 1 ? " AT " + Math.round(bpm) + " BPM" : ""), DIM, 1);
}
function reverbPic(g, v, x, y, w, h) {
  var T = revT60(num(v, "rev_decay", 70)), pre = 0.3 * pot01(num(v, "rev_predelay", 0)), span = (T + pre) * 1.1, pts = [];
  for (var i = 0; i <= 80; i++) {
    var t = span * i / 80, a = t < pre ? 0 : Math.exp(-6.9078 * (t - pre) / T);
    pts.push(x + w * i / 80, y + h - a * (h - 4));
  }
  g.area(pts, y + h, mix(FXC.rev, BG, 0.75)); g.poly(pts, 2, FXC.rev);
  var s = sText(T);
  g.text(x + w, y + 10, "T60 " + s[0] + " " + up(s[1]), DIM, 1);
}
function compPic(g, v, x, y, w, h) {
  var lo = -72, hi = 6, T = compThresh(num(v, "comp_thresh", 127)), R = compRatio(num(v, "comp_ratio", 0)), K = Math.max(compKnee(num(v, "comp_knee", 32)), 0.1), M = compMakeup(num(v, "comp_makeup", 0));
  function X(db) { return x + (db - lo) / (hi - lo) * w; }
  function Y(db) { return y + h - (clamp(db, lo, hi) - lo) / (hi - lo) * h; }
  var pts = [];
  for (var i = 0; i <= 78; i++) {
    var xi = lo + (hi - lo) * i / 78, over = xi - T, gr; // fx.h processComp
    if (over <= -0.5 * K) gr = 0; else if (over >= 0.5 * K) gr = (1 - 1 / R) * over; else { var kk = over + 0.5 * K; gr = (1 - 1 / R) * kk * kk / (2 * K); }
    pts.push(X(xi), Y(xi - gr + M));
  }
  g.line(X(lo), Y(lo), X(hi), Y(hi), 1, LINE2);
  g.poly(pts, 2, FXC.cmp);
  if (T > lo && T < hi) g.fill(Math.round(X(T)), y, 1, h, mix(FXC.cmp, BG, 0.6));
  if (opt(v, "comp_multi", ["Off", "On", "Vital", "Vital 2x"]) >= 1) g.text(x + w, y + 10, "MULTIBAND: THE LOW BAND", DIM, 1);
}
var FX_PIC = {
  dly: function (g, v, x, y, w, h) { delayPic(g, v, "dly", x, y, w, h); },
  dl2: function (g, v, x, y, w, h) { delayPic(g, v, "dly2", x, y, w, h); },
  rev: reverbPic, cmp: compPic,
  ffx: function (g, v, x, y, w, h) { g.filter(x, y, w, h, { cutoff: "fxf_freq", at: fltAt(v, "fxf_freq"), resonance: "fxf_res", type: "fxf_type", color: FXC.ffx }); cutMark(g, v, "fxf_freq", x, y, w, h); }
};
function fxBand(g, v) {
  g.fill(0, 0, 952, 86, BG);
  var label = (v.$pages || [])[v.$page || 0] || "", ids = (FX_PAGES[label] || "").split(" "), id = ids.length === 1 ? ids[0] : "", focus = {};
  ids.forEach(function (i) { if (i) focus[i] = true; });
  g.text(4, 10, isOn(v, "fx_on") ? "THE RACK, AS THE SOUND GOES THROUGH IT" : "FX ENABLE IS OFF: THE RACK IS BYPASSED", isOn(v, "fx_on") ? DIM : FAINT, -1);
  var fx = rackChips(g, v, 4, 14, 944, 16, focus), e = null;
  for (var i = 0; i < fx.length; i++) if (fx[i].id === id) e = fx[i];
  if (!e) {
    if (ids.length > 1) return;
    // the rack's own pages: what Space and FX Order do (engine.cpp, fx.h setFxOrder)
    g.text(4, 50, "SPACE " + Math.round(num(v, "fx_space", 100)) + ": SCALES THE DELAY AND REVERB MIXES", anyHot(v, ["fx_space"]) ? "slot" : DIM, -1);
    g.text(4, 64, "FX ORDER " + Math.round(num(v, "fx_order", 0)) + ": WHICH OF THE 5040 ORDERS THE SEVEN STAGES RUN IN (HYPER IS ALWAYS FIRST)", hot(v, "fx_order") ? "slot" : DIM, -1, 944);
    return;
  }
  var x = 4, y = 36, pic = FX_PIC[id];
  g.text(x, y + 8, up(label), e.col, -1);
  g.text(x, y + 22, e.sounds ? "SOUNDS" : (e.on ? "ON, MIX AT 0" : "OFF"), e.sounds ? TXT : FAINT, -1);
  if (id === "dly" || id === "dl2" || id === "rev") g.text(x, y + 36, "SPACE SCALES ITS MIX", FAINT, -1);
  if (pic) pic(g, v, 200, y, 744, 48);
}
var FX_EXTRA = ["fx_on", "fx_order", "fx_space", "hyd_wet", "hyd_uni", "dist_mix", "dist2_mix", "dist_drive", "dist_cal", "fxf_on", "fxf_wet", "fxf_freq", "fxf_res", "fxf_type",
  "comp_on", "comp_mix", "comp_thresh", "comp_ratio", "comp_knee", "comp_makeup", "comp_multi",
  "chor_on", "chor_mix", "flan_on", "flan_mix", "phas_on", "phas_mix", "wide_on", "fx_wide", "dly_on", "dly_mix", "dly2_mix", "rev_on", "rev_mix",
  "dly_time", "dly_timer", "dly_fb", "dly_mode", "dly_sync", "dly2_time", "dly2_timer", "dly2_fb", "dly2_mode", "rev_decay", "rev_predelay",
  "eq_on", "eq1_type", "eq2_type", "eq3_type", "eq4_type"];
push.compartment({
  id: "fx", group: "Effects", label: "FX",
  pages: [
    // the maker's own Effects page: the switches, the delay's time and the reverb's decay
    fxPage("Effects", "", ["eq_on", "wide_on", "dly_on", "rev_on", "comp_on", "fx_on", "dly_time", "rev_decay"]),
    fxPage("Rack", "", ["fx_space", "fx_order", "util_out", "conv_mix", "split_band", "split_freq", "split_stages"]),
    fxPage("Hyper", "hyp", ["hyd_uni", "hyd_det", "hyd_rate", "hyd_wet"]),
    fxPage("Distortion", "dst", ["dist_mode", "dist_cal", "dist_drive", "dist_mix", "dist_out", "dist_level", "dist_pre", "dist_pre_freq"]),
    fxPage("Dist Filter", "dst", ["dist_pre_q", "dist_pre_morph", "dist_flt", "dist_flt_cut", "dist_flt_res", "dist_flt_blend"]),
    fxPage("Distortion 2", "dst", ["dist2_mix", "dist2_mode", "dist2_pos", "dist2_drive", "dist2_out", "dist2_level"]),
    fxPage("Dist 2 Filter", "dst", ["dist2_pre", "dist2_pre_freq", "dist2_pre_q", "dist2_pre_morph"]),
    fxPage("Filter FX", "ffx", ["fxf_on", "fxf_type", "fxf_freq", "fxf_res", "fxf_env", "fxf_wet", "fxf_drive"]),
    fxPage("Compressor", "cmp", ["comp_mix", "comp_thresh", "comp_ratio", "comp_knee", "comp_attack", "comp_release", "comp_makeup", "comp_multi"]),
    fxPage("Comp Bands", "cmp", ["comp_thresh2", "comp_thresh3", "comp_gain1", "comp_gain2", "comp_gain3", "comp_below", "comp_boost"])
  ],
  extra_keys: FX_EXTRA,
  screen: fxBand
});
push.compartment({
  id: "modfx", group: "Effects", label: "Mod FX",
  pages: [
    // the maker's own Mod FX page
    fxPage("Mod FX", "cho fln pha", ["chor_on", "flan_on", "phas_on", "chor_rate", "chor_mix", "flan_mix", "phas_mix", "chor_depth"]),
    fxPage("Chorus", "cho", ["chor_sync", "chor_d1", "chor_d2", "chor_fb", "chor_filt", "chor_fmode"]),
    fxPage("Flanger", "fln", ["flan_rate", "flan_sync", "flan_depth", "flan_fb", "flan_phase"]),
    fxPage("Phaser", "pha", ["phas_rate", "phas_sync", "phas_depth", "phas_depth2", "phas_freq", "phas_fb", "phas_phase", "phas_poles"]),
    fxPage("Width", "wid", ["fx_wide", "fx_wrate", "fx_wdepth"])
  ],
  extra_keys: FX_EXTRA,
  screen: fxBand
});
push.compartment({
  id: "space", group: "Effects", label: "Delay & Reverb",
  pages: [
    fxPage("Delay", "dly", ["dly_mix", "dly_time", "dly_timer", "dly_fb", "dly_mode", "dly_sync", "dly_lo", "dly_hi"]),
    fxPage("Delay 2", "dl2", ["dly2_mix", "dly2_time", "dly2_timer", "dly2_fb", "dly2_mode", "dly2_lo", "dly2_hi"]),
    fxPage("Reverb", "rev", ["rev_mix", "rev_decay", "rev_damp", "rev_lo", "rev_width", "rev_predelay", "rev_vital"]),
    fxPage("Vital Reverb", "rev", ["rev_vsize", "rev_vlocut", "rev_vlogain", "rev_vhicut", "rev_vhigain", "rev_vchorus", "rev_vchorusf"])
  ],
  extra_keys: FX_EXTRA,
  screen: fxBand
});
function eqKeys(set, a, b) { var o = []; [a, b].forEach(function (n) { ["type", "freq", "gain", "q"].forEach(function (s) { o.push(set + n + "_" + s); }); }); return o; }
push.compartment({
  id: "eq", group: "Effects", label: "EQ",
  pages: [
    fxPage("EQ 1-2", "eq", eqKeys("eq", 1, 2)), fxPage("EQ 3-4", "eq", eqKeys("eq", 3, 4)),
    fxPage("Mid 1-2", "eq", eqKeys("eqm", 1, 2)), fxPage("Mid 3-4", "eq", eqKeys("eqm", 3, 4)),
    fxPage("Side 1-2", "eq", eqKeys("eqs", 1, 2)), fxPage("Side 3-4", "eq", eqKeys("eqs", 3, 4))
  ],
  extra_keys: FX_EXTRA,
  screen: fxBand
});

// ---- MIX: every source, its level, and where it goes --------------------------------------------
var SOURCES = [["wt1", "OSC 1"], ["wt2", "OSC 2"], ["wt3", "OSC 3"], ["sub", "SUB"], ["noise", "NOISE"], ["smp", "SMP 1"], ["smp2", "SMP 2"], ["smp3", "SMP 3"]];
push.compartment({
  id: "mix", group: "Mix and globals", label: "Mix",
  pages: [
    { label: "Sub", keys: ["sub_wave", "sub_tune", "sub_level", "sub_bal", "sub_post", "sub_bus1", "sub_bus2"] },
    { label: "Noise", keys: ["noise_type", "noise_level", "noise_hp", "noise_lp", "noise_bal", "noise_post", "noise_bus1", "noise_bus2"] }
  ],
  extra_keys: (function () { var o = []; SOURCES.forEach(function (s) { ["level", "post", "bal", "bus1", "bus2"].forEach(function (k) { o.push(s[0] + "_" + k); }); }); return o.concat(["sub_wave", "noise_type"]); })(),
  screen: function (g, v) {
    g.fill(0, 0, 952, 86, BG);
    // a column a source: its level as a fader (gain = knob squared), then where it goes
    var cw = 119, labels = ["INTO FILTERS", "PAST FILTERS", "BUSES ONLY", "PAST FX"];
    for (var i = 0; i < 8; i++) {
      var s = SOURCES[i][0], x0 = i * cw, x = x0 + 8, l = pot01(num(v, s + "_level", 0)), on = l > 0, r = routeOf(v, s);
      var lit = anyHot(v, [s + "_level", s + "_post", s + "_bal", s + "_bus1", s + "_bus2", s + "_wave", s + "_type", s + "_tune"]);
      if (i) g.fill(x0, 4, 1, 78, LINE);
      g.text(x, 10, SOURCES[i][1], lit ? "slot" : (on ? G : FAINT), -1);
      var tag = s === "sub" ? subTag(v) : s === "noise" ? up(txt(v, "noise_type")) : "";
      if (tag) g.text(x0 + cw - 6, 10, tag, on ? DIM : FAINT, 1, 56);
      g.fill(x, 18, 6, 48, TRACK);
      if (on) g.fill(x, 18 + Math.round(48 * (1 - l)), 6, Math.round(48 * l), hot(v, s + "_level") ? "slot" : G);
      if (moved(v, s + "_level")) g.dot(x + 3, 18 + 48 * (1 - nowOf(v, s + "_level")), 2.6, "mod");
      g.text(x + 12, 26, on ? txt(v, s + "_level") + " " + up((v[s + "_level"] || {}).unit || "") : "OFF", on ? TXT : FAINT, -1, 90);
      g.text(x + 12, 44, labels[r], on ? (hot(v, s + "_post") ? "slot" : TXT) : FAINT, -1, 90);
      if (r === 0) g.text(x + 12, 56, readout(s + "_bal", String(num(v, s + "_bal", 0)))[0], on ? DIM : FAINT, -1, 90);
      var b1 = num(v, s + "_bus1", 0), b2 = num(v, s + "_bus2", 0);
      if (b1 > 0 || b2 > 0) g.text(x + 12, 68, "BUS " + (b1 > 0 ? "1 " : "") + (b2 > 0 ? "2" : ""), on ? DIM : FAINT, -1, 90);
    }
  }
});

// ---- the rest: the voice, the output, the library, the demo -------------------------------------
push.compartment({
  id: "globals", group: "Mix and globals", label: "Globals",
  pages: [
    { label: "Voice", keys: ["voice_mode", "voices", "uni_cap", "legato", "glide_mode", "glide", "pb_range", "xchain"] },
    { label: "Output", keys: ["volume", "decay", "drive", "lo_shelf", "hi_shelf", "mwidth", "monohz"] },
    { label: "Library", keys: ["bank", "preset", "wt_pack", "rescan"] }
  ]
});
push.compartment({ id: "demo", group: "Mix and globals", label: "Demo", pages: [{ label: "Demo", keys: ["demo_on", "demo_pack", "demo_part"] }] });
