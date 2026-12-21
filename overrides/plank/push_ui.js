// Plank (a physically modelled electric bass: one waveguide string) on Push.
// An overlay shipped with Pung (the module ships a Move screen, ui.js, not a push_ui.js).
//
// Plank is legsmechanical's port of Punk Labs' OneTrick CHONK, grown up: the same
// string (src/dsp/faust/bass.dsp), stopped at a fret and terminated at the bridge,
// plucked and picked up at ONE point part-way along it (strikePickup is one
// junction), then a passive tone control, an EQ and a saturator; around it the
// player's hands (Noise), slides at so many ms a fret, alternate picking, and the
// articulation pads under the playing range. Its face keeps CHONK's: a dark panel,
// the neck in rosewood with gold trim, colour-coded sections. The one sentence
// the screens are built on: where on the string it is struck, where the pickup
// listens and where the hand frets: positions, not numbers.
//
//   PANEL    the front panel is the instrument: its headstock (MIDI), the whole neck
//            at its real fret spacing (FRETTING: the hand on the fret it stops,
//            moving as the string moves), the string from there to the bridge
//            swinging as loud as it sounds, shaped by where it is plucked, what
//            plucks it (ATTACK, above) and the pickup at that same point (STRING,
//            below, with its travel for this note), the palm while muted, the
//            bridge and the output jack (OUTPUT); one line of state under it
//   STRING   the harmonics the pluck point lets through, standing in the tone
//            control (Pung's filter, the sound's spectrum live behind it); both
//            ring times on one time line
//   OUTPUT   level and pan, the saturator's curve, the EQ's response with each
//            band's handle over its knob
//
// Everything is the model's own arithmetic (bass.dsp, params.lib, output.dsp,
// onetrick.lib, plank_plugin.cpp), never a guess:
//
// - MIDI note m plays the string at key m - 24 (C3 sounds C1, 32.7 Hz), keys 24..67
//   (MIDI 48..91); the module's octave shift moves the notes first. The neck is
//   that one string: open at key 24, 43 frets, fret n at 2^(-n/12) of the open
//   length from the bridge.
// - The pickup, where the pluck also goes in, is 12..20 cm from the bridge by the
//   knob, times 3 on the lowest key falling to times 1 on the highest, of a string
//   f2l(f) / 2 long (343 m/s / f / 2): 8% of the string on a low C at the knob's
//   middle, 34% on a high G.
// - Plucked and picked up at x of the string, harmonic n comes through as
//   sin^2(n pi x): the position's comb, with its gaps at n = 1/x, 2/x...
// - The swing: the exciter (onetrick.lib stringPluck) puts in the string's first
//   four partials at 1, 1/2, 1/3, 1/4, together, at the pluck point; as a plucked
//   string's swing that is sin(n pi x) / n^2 of mode n. The outline drawn is the
//   furthest the sum of those four modes goes over one period, at each point of
//   the string; its size is the string's own output (live_string's lv, -48..-8
//   dBFS), its side the stroke (an upstroke pushes the other way: pickSign).
// - A move from one key to the next goes as bass.dsp's stringSlide: a slide at
//   Slide Time ms a fret (Slide_Rate), a one-pole of Glide Time (Glide or Legato
//   on), the slide pads' travel added, then frets (each semitone held, a
//   0.175-semitone ramp between). The hand runs on that law from when the key moved.
// - Each round trip the wave bounces twice: efficiency 0.9945..0.9999 over the
//   range (linear in Hz), times 0.98..1 by Sustain, times 0.75..0.95 muted. A
//   released note damps toward 0.5 a bounce, Ring moving it geometrically in the
//   decay rate back to the held one. Ring time T60 = ln 1000 / (2 rate f).
// - Tone is a one-pole low pass, 300 Hz..2.5 kHz (exponential in the knob).
// - A style replaces Strike Hardness (Finger 0, Pick 50%, Slap 100%): the state
//   line names the style in force, a pad's or PLAYER's as much as the knob's.
// - The EQ: a low shelf at 100 Hz, peaks (Q 0.71) at 250, 500, 1500 Hz, a high
//   shelf at 3 kHz; the saturator is the urchin waveshaper at 0.75 x Sat.
//
// What moves comes from the module (Pung's fork: get_param "live_string", read every
// frame): the key the string is stopped at and the one it moved from, the slide
// pads, the bend, the stroke, the style, mute, legato and ring in force, the last
// pluck, the string's level. A build without it draws the newest note Pung delivered
// (v.$live) and the output's level, and nothing it cannot know.

// ---- the model's numbers ------------------------------------------------------------------
var KEY_LO = 24, KEY_HI = 67, MIDI_LO = 48, MIDI_HI = 91, SPEED = 343, FRETS_N = KEY_HI - KEY_LO;
function keyHz(k) { return 440 * Math.pow(2, (k - 69) / 12); }
var F_LO = keyHz(KEY_LO), F_HI = keyHz(KEY_HI);
var NOTE = ["C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"];
function noteName(k) { var r = Math.round(k); return NOTE[((r % 12) + 12) % 12] + (Math.floor(r / 12) - 1); }
var REST_KEY = 28; // E1, the bass's open E: the string drawn until a note is played
var STYLE = ["OFF", "FINGER", "PICK", "SLAP"];

function known(v, k) { return !!(v[k] && v[k].known); }
function raw(v, k, d) { if (!known(v, k)) return d; var n = parseFloat(v[k].value); return isNaN(n) ? d : n; }
function on(v, k) { return raw(v, k, 0) >= 0.5; }
function clamp(x, a, b) { return x < a ? a : (x > b ? b : x); }
function lerp(t, a, b) { return a + t * (b - a); }
function txt(v, k) { return v[k] ? String(v[k].display || v[k].value || "") : ""; }

// the string for a (continuous) key and the knobs: its frequency, where the pickup is,
// how long it rings held and let go
function stringOf(v, key) {
  var f = keyHz(key) * Math.pow(2, raw(v, "fine", 0) / 1200);
  var n01 = clamp((key - KEY_LO) / (KEY_HI - KEY_LO), 0, 1), f01 = clamp((f - F_LO) / (F_HI - F_LO), 0, 1);
  var len = SPEED / f / 2, mult = lerp(n01, 3, 1);
  function at(p01) { return clamp((lerp(p01, 12, 20) * mult / 100) / len, 0, 0.98); }
  var muted = on(v, "mute"), mute = muted ? lerp(f01, 0.75, 0.95) : 1;
  var eOpen = lerp(f01, 0.9945, 0.9999) * lerp(raw(v, "sustain", 100) / 100, 0.98, 1) * mute;
  var rOpen = Math.max(1e-6, -Math.log(eOpen)), rMuted = -Math.log(0.5);
  var rRel = Math.exp(lerp(raw(v, "ring", 0) / 100, Math.log(rMuted), Math.log(rOpen)));
  var LN = Math.log(1000);
  return { key: key, f: f, x: at(raw(v, "pickup", 50) / 100), x0: at(0), x1: at(1),
    held: LN / (2 * rOpen * f), rel: LN / (2 * rRel * f), muted: muted };
}
function toneHz(t01) { return 300 * Math.pow(2500 / 300, clamp(t01, 0, 1)); }
// ---- what the string is doing: Pung's fork answers live_string; else the notes -----------------
var LIVE = { src: "", obj: null };
function liveString(v) {
  if (!known(v, "live_string")) return null;
  var s = String(v.live_string.value || "");
  if (s !== LIVE.src) {
    LIVE.src = s;
    try { LIVE.obj = JSON.parse(s); } catch (e) { LIVE.obj = null; }
    if (LIVE.obj && typeof LIVE.obj.k !== "number") LIVE.obj = null;
  }
  return LIVE.obj;
}
// one key's move, as stringSlide makes it: the target k from k0, t seconds after the
// key moved, a slide's semitones a second (rate; Infinity: none), the glide's time
// constant (tau; 0: none)
function moved(k0, k, t, rate, tau) {
  var d = k - k0, ad = Math.abs(d), sg = d < 0 ? -1 : 1;
  if (ad === 0 || t < 0) return k;
  var T = isFinite(rate) ? ad / rate : 0;
  if (tau < 1e-4) return t >= T ? k : k0 + sg * rate * t;
  if (!isFinite(rate)) return k - d * Math.exp(-t / tau);
  if (t < T) return k0 + sg * rate * (t - tau * (1 - Math.exp(-t / tau)));
  var yT = k0 + sg * rate * (T - tau * (1 - Math.exp(-T / tau)));
  return k + (yT - k) * Math.exp(-(t - T) / tau);
}
function fretted(q) { // ot.quantizeFrets: a soft step at each semitone, 0.175 wide
  var w = Math.floor(q), f = q - w;
  return w + clamp((f - 0.4125) / 0.175, 0, 1);
}
// the string now: where it is stopped (a continuous key on the string), bend, level, ...
var LAST = { key: -1 };
function stringNow(v) {
  var L = liveString(v);
  if (L) {
    if (L.k < 0) return { key: LAST.key >= 0 ? LAST.key : REST_KEY, played: LAST.key >= 0, live: true, amp: 0, L: L };
    var rate = L.sr > 0 ? 1000 / L.sr : Infinity;
    var q = L.k0 >= 0 && L.kt >= 0 ? moved(L.k0, L.k, L.kt, rate, L.gl) : L.k;
    q += L.sk || 0;
    if (on(v, "frets")) q = fretted(q);
    q = clamp(q - 24, KEY_LO, KEY_HI);
    LAST.key = Math.round(q);
    var db = L.lv > 1e-6 ? 20 * Math.log(L.lv) / Math.LN10 : -120;
    return { key: q, played: true, live: true, amp: clamp((db + 48) / 40, 0, 1), L: L };
  }
  // no live_string: the newest note Pung delivered (one string: the newest held note
  // has it; with none held, the newest let go rings out), the output's level
  var lv = v.$live || {}, vs = lv.voices || [], best = null, ot = Math.round(raw(v, "octave_transpose", 0));
  for (var i = 0; i < vs.length; i++) {
    var m = vs[i].note + 12 * ot;
    if (m < MIDI_LO || m > MIDI_HI) continue; // a keyswitch, or out of the string's range
    var held = !!vs[i].held;
    if (!best || (held && !best.held) || (held === best.held && vs[i].age < best.age)) best = { m: m, age: vs[i].age, held: held };
  }
  if (best) LAST.key = best.m - 24;
  var sounding = !!(lv.known && lv.level > 0.01);
  return { key: LAST.key >= 0 ? LAST.key : REST_KEY, played: LAST.key >= 0, live: false,
    amp: sounding ? 0.15 + 0.85 * clamp(lv.level || 0, 0, 1) : 0, L: null };
}

// ---- units: a value as it reads on the panel -----------------------------------------------
function secs(s) { return s >= 10 ? Math.round(s) + " S" : s >= 1 ? s.toFixed(1) + " S" : Math.round(s * 1000) + " MS"; }
function hzTxt(f) { return f >= 1000 ? (f / 1000).toFixed(1) + " KHZ" : Math.round(f) + " HZ"; }
function signed(n) { return (n > 0 ? "+" : "") + n; }
function fmt(k, x) {
  switch (k) {
  case "tone": var f = toneHz(x / 100); return f >= 1000 ? [(f / 1000).toFixed(1), "KHZ"] : [String(Math.round(f)), "HZ"];
  case "gain": return x <= -60 ? ["OFF", ""] : [signed(Math.round(x)), "DB"];
  case "pan": var p = Math.round(x); return [p === 0 ? "C" : (p < 0 ? "L" : "R") + Math.abs(p), ""];
  case "eq1": case "eq2": case "eq3": case "eq4": case "eq5": return [signed(Math.round(x * 2) / 2), "DB"];
  case "fine": return [signed(Math.round(x)), "CENT"];
  case "at_range": return [signed(Math.round(x * 10) / 10), "ST"];
  case "pw_range": return [String(Math.round(x * 10) / 10), "ST"];
  case "glide_ms": case "slide_ms": return [String(Math.round(x)), "MS"];
  case "style": return [STYLE[clamp(Math.round(x), 0, 3)], ""];
  case "mute": case "legato": case "glide": case "frets": case "altpick": case "retrig": return [x >= 0.5 ? "ON" : "OFF", ""];
  case "pickup": case "sustain": case "bright": case "strike": case "thump": case "ring": case "sat": case "sens": case "depth": case "noise":
    return [String(Math.round(x)), "%"];
  }
  return null;
}
push.display(function (key, rv) {
  if (key !== "tone") return; // the module's own units read well; Tone reads as its corner
  var n = parseFloat(rv);
  if (isNaN(n)) return;
  var f = fmt(key, n);
  return { value: f[0], unit: f[1] };
});
function val(v, k) {
  if (!known(v, k)) return ["--", ""];
  return fmt(k, raw(v, k, 0)) || [txt(v, k).toUpperCase(), ""];
}

// ---- the palette: CHONK's (its Palette::new(8): shift .49, saturation .65, levels .15..95) ----------
var GROUND = "#454545", DARK = "#262626", BLACK = "#141414", KNOB = "#e5e5e5", RULE = "#5a5a5a", FAINT = "#3a3a3a";
var INK = "#ffffff", LEG = "#c4c4c4", DIM = "#8a8a8a";
var NECK = "#8c523f", BODY = "#232323", TRIM = "#f2c155", NICKEL = "#ececec", CHROME = "#b5b5b5";
var FRETW = "#c9a58f", INLAY = "#e8dcc8", FINGER = "#d8b49a", BONE = "#eee6d2";
var TEAL = "#55f2e9", CORAL = "#f2555e", GOLD = "#f2c155", ORANGE = "#f28a55";
var TEAL_D = "#2f8a85", VIOLET_L = "#b583f5";
var SEC = { string: TEAL, attack: CORAL, fretting: VIOLET_L, output: GOLD, midi: ORANGE };
var KEYSEC = {
  pickup: "string", bright: "string", tone: "string", thump: "string", sustain: "string", ring: "string",
  style: "attack", strike: "attack", mute: "attack", altpick: "attack", depth: "attack", noise: "attack",
  legato: "fretting", glide: "fretting", glide_ms: "fretting", frets: "fretting", retrig: "fretting", slide_ms: "fretting",
  gain: "output", pan: "output", sat: "output", eq1: "output", eq2: "output", eq3: "output", eq4: "output", eq5: "output",
  fine: "midi", pw_range: "midi", at_range: "midi", sens: "midi"
};
var NAMES = {
  pickup: "PICKUP", bright: "BRIGHT", tone: "TONE", thump: "THUMP", sustain: "SUSTAIN", ring: "RING",
  style: "STYLE", strike: "STRIKE", mute: "MUTE", altpick: "ALT PICK", depth: "PICK DEPTH", noise: "NOISE",
  legato: "LEGATO", glide: "GLIDE", glide_ms: "GLIDE TIME", frets: "FRETS", retrig: "RETRIGGER", slide_ms: "SLIDE TIME",
  gain: "VOLUME", pan: "PAN", sat: "SATURATE", eq1: "EQ 100", eq2: "EQ 250", eq3: "EQ 500", eq4: "EQ 1.5K", eq5: "EQ 3K",
  fine: "FINE TUNE", pw_range: "BEND", at_range: "AFTERTOUCH", sens: "VEL SENS"
};
var TOGGLES = { mute: 1, legato: 1, glide: 1, frets: 1, altpick: 1, retrig: 1 };
var BIPOLAR = { pan: 1, eq1: 1, eq2: 1, eq3: 1, eq4: 1, eq5: 1, fine: 1, at_range: 1 };

var CACHE = {}, CACHED = 0;
function cached(key, make) {
  if (CACHE[key]) return CACHE[key];
  if (++CACHED > 96) { CACHE = {}; CACHED = 1; }
  return (CACHE[key] = make());
}

// a section's tag: CHONK's subheading, its colour behind black capitals
function tag(g, x, y, s, col) {
  var w = g.measure(s) + 10;
  g.fill(x, y, w, 11, col);
  g.text(x + 5, y + 9, s, "#000000", -1);
  return w;
}
// ---- the neck: one string, open at key 24, its 43 frets where they are -------------------------
// N = {nut, br (the bridge's saddle), end (the body's end), y0, y1, ys (the string), k (the scale
// of the hand, the pickup and what plucks)}
function keyX(N, q) { return N.br - (N.br - N.nut) * Math.pow(2, -(q - KEY_LO) / 12); }
// the part that never changes: headstock and its peg, fretboard, frets, inlays, trim, nut,
// body, bridge
function neckGround(g, N) {
  var h = N.y1 - N.y0, xe = keyX(N, KEY_HI + 0.6), k = N.k || 1, i;
  var hx = N.head || N.nut - 10;
  g.fill(hx, N.y0 + 2, N.nut - hx, h - 4, "#3a2a22"); // the headstock
  if (N.head) { // its one tuning peg, the string wound on it
    g.dot(hx + 12, N.ys, 6, CHROME); g.dot(hx + 12, N.ys, 3, "#6a6a6a");
    g.fill(hx + 12, N.ys - 1, N.nut - hx - 12, 2, RULE);
  }
  g.fill(N.nut, N.y0, xe - N.nut, h, NECK);
  g.fill(xe, N.y0, N.end - xe, h, BODY);
  var off = Math.round(h * 0.28);
  for (i = 1; i <= FRETS_N; i++) {
    var x = keyX(N, KEY_LO + i), xp = keyX(N, KEY_LO + i - 1), mx = (x + xp) / 2, fn = i % 12;
    g.fill(x, N.y0, k > 1 ? 2 : 1, h, FRETW);
    if (x - xp >= 5) {
      if (fn === 3 || fn === 5 || fn === 7 || fn === 9) g.dot(mx, N.ys + off, 1.6 * k, INLAY);
      if (fn === 0) { g.dot(mx, N.ys - off, 1.6 * k, INLAY); g.dot(mx, N.ys + off, 1.6 * k, INLAY); }
    }
  }
  g.fill(hx, N.y0 - 2, N.end - hx, 2, TRIM); g.fill(hx, N.y1, N.end - hx, 2, TRIM);
  g.fill(N.nut - 1, N.y0, 3 * k, h, BONE);
  g.fill(N.br, N.y0 + 4 * k, 10 * k, h - 8 * k, CHROME);
  g.fill(N.br + 2, N.ys - k, 6 * k, 2 * k + 1, "#8a8a8a");
}
// the four-mode swing of a string plucked at x (of its length, from the bridge): the
// furthest it goes over one period at each of P points, bridge first; [top, bottom]
// in -1..1 of the largest, the stroke's sign on top
var SW_P = 48, SW_T = 32;
function swingShape(x) {
  return cached("sw|" + x.toFixed(3), function () {
    var b = [], n, i, j, top = [], bot = [], mx = 1e-9;
    for (n = 1; n <= 4; n++) b.push(Math.sin(n * Math.PI * x) / (n * n));
    for (i = 0; i <= SW_P; i++) {
      var s = i / SW_P, hi = -1e9, lo = 1e9, m = [];
      for (n = 1; n <= 4; n++) m.push(b[n - 1] * Math.sin(n * Math.PI * s));
      for (j = 0; j < SW_T; j++) {
        var th = 2 * Math.PI * j / SW_T, y = 0;
        for (n = 1; n <= 4; n++) y += m[n - 1] * Math.cos(n * th);
        if (y > hi) hi = y; if (y < lo) lo = y;
      }
      top.push(hi); bot.push(lo);
      if (hi > mx) mx = hi; if (-lo > mx) mx = -lo;
    }
    for (i = 0; i <= SW_P; i++) { top[i] /= mx; bot[i] /= mx; }
    return [top, bot];
  });
}
// the string's swing between xf (where it is stopped) and the bridge, `px` pixels at its
// widest, the stroke's sign `sg`
function drawSwing(g, N, xf, x, px, sg) {
  var S = swingShape(x), top = [], bot = [], i, L = N.br - xf;
  for (i = 0; i <= SW_P; i++) {
    var xx = N.br - L * i / SW_P;
    top.push(xx, N.ys - sg * S[0][i] * px);
    bot.push(xx, N.ys - sg * S[1][i] * px);
  }
  g.area(top, N.ys, TEAL_D);
  g.area(bot, N.ys, TEAL_D);
  g.poly(top, 2, TEAL);
  g.poly(bot, 2, TEAL);
}
// what plucks the string at xp, from above: a fingertip, a pick, a thumb to slap; white for
// the first 120 ms of a pluck; an arrow says the stroke where picking alternates
function drawPlucker(g, N, xp, style, hot, lit, dim, stroke) {
  var k = N.k || 1, ys = N.ys, c = hot ? "slot" : lit ? INK : dim ? RULE : CORAL, y = ys - 7 * k;
  if (style === 2) g.area([xp - 5 * k, y - 8 * k, xp, y + 2 * k, xp + 5 * k, y - 8 * k], y - 8 * k, c);
  else { g.dot(xp, y - 3 * k, (style === 3 ? 4.5 : 3.5) * k, c); }
  if (stroke) { // which way it travels: down (toward the floor) or up
    var ax = xp + 10 * k, up = stroke < 0, a0 = y - 9 * k, a1 = y + 1 * k;
    g.fill(ax - 1, a0, 2, a1 - a0, c);
    if (up) g.area([ax - 4 * k, a0 + 4 * k, ax, a0 - 1, ax + 4 * k, a0 + 4 * k], a0 + 4 * k, c);
    else g.area([ax - 4 * k, a1 - 4 * k, ax, a1 + 1, ax + 4 * k, a1 - 4 * k], a1 - 4 * k, c);
  }
}
// the pickup under the string at xp (the pluck goes in at the same point: one junction)
function drawPickup(g, N, xp, hot) {
  var k = N.k || 1, w = 20 * k, h = 9 * k, y = N.ys + 3 * k;
  g.fill(xp - w / 2, y, w, h, hot ? "slot" : "#5e5e5e");
  g.fill(xp - w / 2 + 1, y + 1, w - 2, h - 2, hot ? "slot" : BLACK);
  g.dot(xp - 4 * k, y + h / 2, 1.8 * k, CHROME);
  g.dot(xp + 4 * k, y + h / 2, 1.8 * k, CHROME);
}
// everything on the neck that moves: the hand on its fret, the dead length behind it,
// the string from there to the bridge and its swing, the palm on it while muted, the
// pickup and what plucks it
function neckLive(g, v, N, SN, swingPx, t) {
  var S = stringOf(v, SN.key), L = SN.L, hotPos = t === "pickup", k = N.k || 1;
  var xf = keyX(N, SN.key), xp = N.br - S.x * (N.br - xf);
  // the fret that stops it, lit
  if (SN.key > KEY_LO + 0.02) {
    var fw = Math.round(SN.key);
    if (Math.abs(SN.key - fw) < 0.02) g.fill(keyX(N, fw) - 1, N.y0, 2 + k, N.y1 - N.y0, TRIM);
  }
  var bend = L ? L.b || 0 : 0, push = clamp(Math.abs(bend) * 2.5 * k, 0, 9 * k) * (bend < 0 ? -1 : 1);
  // the dead length behind the hand, then the speaking length and its swing
  if (xf > N.nut + 2) g.fill(N.nut + 2, N.ys - 1, xf - N.nut - 2, 1 + (k > 1 ? 1 : 0), RULE);
  if (SN.amp > 0 && swingPx > 0) drawSwing(g, N, xf, S.x, Math.max(1, SN.amp * swingPx), L && L.up ? -1 : 1);
  g.fill(xf, N.ys - k, N.br - xf, 2 * k, NICKEL);
  // the pickup's travel for this note (the knob's 0..100%), and the pickup at its place
  var xa = N.br - S.x0 * (N.br - xf), xb = N.br - S.x1 * (N.br - xf), ty = N.ys + 15 * k, tc = hotPos ? "slot" : TRIM;
  g.fill(xb, ty, xa - xb + 1, 1, tc); g.fill(xb, ty - 2, 1, 5, tc); g.fill(xa, ty - 2, 1, 5, tc);
  drawPickup(g, N, xp, hotPos);
  // the palm, resting on the string by the bridge while muted (Mute, a pad, PLAYER)
  var mu = L ? L.mu : (on(v, "mute") ? 1 : 0);
  if (mu > 0.05) {
    var pw = 16 * k, px0 = N.br - 3 - pw, c = t === "mute" ? "slot" : FINGER;
    g.fill(px0, N.ys - 6 * k, pw, 6 * k, c);
    g.dot(px0, N.ys - 3 * k, 3 * k, c);
  }
  var style = L ? L.st : Math.round(raw(v, "style", 0));
  var lit = !!(L && L.t >= 0 && L.t < 0.12), stroke = 0;
  if (L && (on(v, "altpick") || L.up)) stroke = L.up ? -1 : 1;
  drawPlucker(g, N, xp, style, t === "style" || t === "strike", lit, !!(L && L.lg), stroke);
  // the hand: a fingertip on the string behind its fret, pushed across it by a bend
  g.dot(xf - 4 * k, N.ys - push, 4.5 * k, FINGER);
  g.fill(xf - 8 * k, N.ys - push - 9 * k, 7 * k, 5 * k, FINGER);
  return { S: S, xf: xf, xp: xp, style: style };
}

// ---- the harmonics that the pluck point and the tone let through ---------------------------------
var FLT_TOP = 21, FLT_BOT = -39; // Pung's filter picture's dB axis
function drawTone(g, x, y, w, h, S, v, toneHot, posHot) {
  var fc = toneHz(raw(v, "tone", 50) / 100), at = Math.log(fc / 20) / Math.log(1000);
  g.filter(x, y, w, h, { cutoff: "tone", type: "LP 6 dB", at: at, color: GOLD });
  var x0 = x + 6, x1 = x + w - 6, top = y + 6, base = y + h - 6;
  var lines = cached("harm|" + S.f.toFixed(2) + "|" + S.x.toFixed(4) + "|" + fc.toFixed(1) + "|" + [x, y, w, h].join(","), function () {
    var out = [];
    for (var n = 1; n <= 48; n++) {
      var f = n * S.f;
      if (f > 20000) break;
      var c = Math.pow(Math.sin(n * Math.PI * S.x), 2), db = 20 * Math.log(Math.max(c, 1e-4)) / Math.LN10 - 10 * Math.log(1 + Math.pow(f / fc, 2)) / Math.LN10;
      var yy = top + (FLT_TOP - clamp(db, FLT_BOT, FLT_TOP)) / (FLT_TOP - FLT_BOT) * (base - top);
      out.push([x0 + (x1 - x0) * Math.log(f / 20) / Math.log(1000), yy, c < 0.03]);
    }
    return out;
  });
  for (var i = 0; i < lines.length; i++) {
    var L = lines[i];
    if (base - L[1] < 1) continue;
    g.fill(L[0] - 1, L[1], 2, base - L[1], posHot ? "slot" : L[2] ? RULE : TEAL);
  }
}
// ---- the EQ and the saturator -----------------------------------------------------------------
var EQ_HZ = [100, 250, 500, 1500, 3000];
// gain in dB at f, as Faust's filters make it: Butterworth shelves of order 3 (fi.low_shelf,
// fi.high_shelf: |H|^2 = (A^2 + q)/(1 + q), q = (f/fx)^6) and fi.peak_eq_cq's second-order
// section (s^2 + g a s + 1)/(s^2 + a s + 1), a = pi (fx/Q) T / sin(2 pi fx T), Q 0.71, g the
// band's gain (a cut swaps the two). Checked against CHONK's compiled output.dsp, which
// Plank's is (2026-11-23): every band alone within 0.05 dB, all five within 0.1 dB.
var EQ_SR = 44100;
function eqDb(gains, f) {
  var db = 0, i;
  for (i = 0; i < 5; i++) {
    var gdb = gains[i];
    if (Math.abs(gdb) < 0.01) continue;
    var r = f / EQ_HZ[i];
    if (i === 0 || i === 4) {
      var A2 = Math.pow(10, gdb / 10), q = Math.pow(i === 0 ? r : 1 / r, 6);
      db += 10 * Math.log((A2 + q) / (1 + q)) / Math.LN10;
    } else {
      var fx = EQ_HZ[i], a = Math.PI * (fx / 0.71) / EQ_SR / Math.sin(2 * Math.PI * fx / EQ_SR);
      var g = Math.pow(10, Math.abs(gdb) / 20), u = (1 - r * r) * (1 - r * r);
      var ratio = (u + Math.pow(g * a * r, 2)) / (u + Math.pow(a * r, 2));
      db += (gdb > 0 ? 1 : -1) * 10 * Math.log(ratio) / Math.LN10;
    }
  }
  return db;
}
function eqCurve(v, x0, x1, mid, half) {
  var gains = [], i;
  for (i = 0; i < 5; i++) gains.push(raw(v, "eq" + (i + 1), 0));
  return cached("eq|" + gains.join(",") + "|" + [x0, x1, mid, half].join(","), function () {
    var pts = [], n = Math.round((x1 - x0) / 4);
    for (var j = 0; j <= n; j++) {
      var f = 20 * Math.pow(1000, j / n), db = clamp(eqDb(gains, f), -15, 15);
      pts.push(x0 + (x1 - x0) * j / n, mid - db / 12 * half);
    }
    return pts;
  });
}
function eqX(f, x0, x1) { return x0 + (x1 - x0) * Math.log(f / 20) / Math.log(1000); }
// the urchin waveshaper (onetrick.lib) at s = 0.75 x Sat
function urchin(x, s) {
  var h = clamp(lerp(s, 0.5, 0.9), 0.001, 0.999), t = Math.abs(x);
  return (t / ((1 / h - 2) * (1 - t) + 1)) * (x < 0 ? -1 : 1) * lerp(s, 1, 0.3);
}

// ---- the encoder row: CHONK's knobs (a black well, the colour arc, a light cap) -------------------
function knob(g, cx, cy, r, f, col, hot, ok, bip) {
  g.dot(cx, cy, r + 4, BLACK);
  var a0 = 0.75 * Math.PI, sw = 1.5 * Math.PI, c = hot ? "slot" : ok ? col : DIM;
  g.arc(cx, cy, r + 1.5, a0, sw, 3, DARK);
  if (ok) {
    if (bip) {
      var m = a0 + sw / 2, e = a0 + sw * f;
      if (Math.abs(e - m) > 0.02) g.arc(cx, cy, r + 1.5, Math.min(m, e), Math.abs(e - m), 3, c);
    } else if (f > 0.005) g.arc(cx, cy, r + 1.5, a0, sw * f, 3, c);
  }
  g.dot(cx, cy, r - 2, KNOB);
  var a = a0 + sw * (ok ? f : 0.5);
  g.line(cx + Math.cos(a) * 2, cy + Math.sin(a) * 2, cx + Math.cos(a) * (r - 3), cy + Math.sin(a) * (r - 3), 2, DARK);
}
function encoderRow(g, v, seg) {
  var kn = v.$knobs || [], t = v.$touched || "";
  var cy = seg ? 123 : 132, r = seg ? 9 : 12, ny = seg ? 118 : 124, vy = seg ? 138 : 146;
  for (var c = 0; c < 8; c++) {
    var k = kn[c] || "";
    if (!k) continue;
    var x = c * 120, hot = k === t, ok = known(v, k), col = SEC[KEYSEC[k]] || TEAL, cx = x + 22;
    if (TOGGLES[k]) { // a switch: CHONK's lit button
      var lit = ok && on(v, k);
      g.fill(cx - 12, cy - 9, 24, 18, BLACK);
      g.fill(cx - 9, cy - 6, 18, 12, lit ? (hot ? "slot" : col) : DARK);
    } else if (k === "style") { // four positions round a dark knob
      var s = Math.round(raw(v, k, 0));
      knob(g, cx, cy, r, s / 3, col, hot, ok, false);
    } else {
      var f = ok ? clamp(v[k].frac, 0, 1) : 0.5;
      knob(g, cx, cy, r, f, col, hot, ok, !!BIPOLAR[k]);
    }
    g.text(x + 42, ny, NAMES[k] || String((v[k] && v[k].name) || k).toUpperCase(), hot ? "slot" : LEG, -1, 74);
    var fv = val(v, k), vw = g.measure(fv[0], "value");
    g.value(x + 42, vy, fv[0], hot ? "slot" : ok ? INK : DIM, -1, 74);
    if (fv[1] && vw + 4 + g.measure(fv[1]) <= 76) g.text(x + 42 + vw + 4, vy, fv[1], hot ? "slot" : LEG, -1);
  }
}

// ---- the front panel -------------------------------------------------------------------------
// The instrument is the face: the headstock (MIDI: its tuning), the neck (FRETTING: where the
// hand stops the string), the pluck point's zone (ATTACK above the string, the STRING's pickup
// under it), the bridge and output (OUTPUT); a marker over each, the state in one line under it.
var PN = { head: 6, nut: 60, br: 882, end: 906, y0: 31, y1: 93, ys: 62, k: 2 };
var ZONE = PN.br - 0.115 * (PN.br - PN.nut); // the pluck point never goes further from the bridge (11.4%)
var MARK_Y = 29, STATE_Y = 102;
function panelGround(g, seg) {
  g.fill(0, 0, 960, 160, GROUND);
  g.fill(0, 0, 960, 20, DARK);
  g.value(8, 16, "PLANK", INK, -1); g.value(9, 16, "PLANK", INK, -1);
  neckGround(g, PN);
  // the output: a plate with its jack
  g.fill(912, PN.ys - 14, 36, 28, CHROME); g.fill(914, PN.ys - 12, 32, 24, "#9a9a9a");
  g.dot(930, PN.ys, 7, BLACK); g.dot(930, PN.ys, 4, "#4a4a4a");
  // the regions' markers
  g.text(8, MARK_Y, "MIDI", SEC.midi, -1);
  g.text(PN.nut + 4, MARK_Y, "FRETTING", SEC.fretting, -1);
  g.text(ZONE + 4, MARK_Y, "ATTACK", SEC.attack, -1);
  g.text(ZONE + 4, STATE_Y, "STRING", SEC.string, -1);
  g.text(912, MARK_Y, "OUTPUT", SEC.output, -1);
  // the encoder row
  g.fill(0, 104, 960, 56, DARK);
  g.fill(0, 104, 960, 2, BLACK);
  for (var c = 1; c < 8; c++) g.fill(c * 120, 110, 1, seg ? 28 : 44, FAINT);
}
// one line of state under the instrument: the style in force, where the hand is, where it
// is plucked, and what changes the sound now (a mute, a bend); fitted by measuring, a part
// that does not fit whole is left out
function stateLine(g, v, SN, R, t) {
  var parts = [], fret = Math.round(SN.key - KEY_LO), L = SN.L;
  parts.push([STYLE[clamp(R.style, 0, 3)] === "OFF" ? "STRIKE " + Math.round(raw(v, "strike", 0)) + "%" : STYLE[clamp(R.style, 0, 3)],
    t === "style" || t === "strike" ? "slot" : CORAL]);
  parts.push([noteName(SN.key) + (fret > 0 ? " ON FRET " + fret : " OPEN") + (SN.played ? "" : ", NO NOTE YET"), INK]);
  parts.push(["PLUCKED AND PICKED UP " + Math.round(R.S.x * 100) + "% FROM THE BRIDGE", t === "pickup" ? "slot" : TEAL]);
  if (L ? L.mu > 0.05 : on(v, "mute")) parts.push(["MUTED", t === "mute" ? "slot" : FINGER]);
  if (L && Math.abs(L.b || 0) >= 0.05) parts.push(["BEND " + signed(Math.round(L.b * 10) / 10), INK]);
  var x = 8, room = ZONE - 12;
  for (var i = 0; i < parts.length; i++) {
    var w = g.measure(parts[i][0]);
    if (x + w > room) break;
    g.text(x, STATE_Y, parts[i][0], parts[i][1], -1);
    x += w + 16;
  }
}

function panel(g, v) {
  var seg = !!v.$segmode, t = v.$touched || "", SN = stringNow(v);
  g.layer("plank|" + (seg ? 1 : 0), function () { panelGround(g, seg); });
  g.text(84, 14, txt(v, "preset_name").toUpperCase(), GOLD, -1, 600);
  var ps = v.$pages || [];
  if (!seg && ps.length > 1) g.text(952, 14, ((v.$page || 0) + 1) + "/" + ps.length, LEG, 1);
  var R = neckLive(g, v, PN, SN, 28, t);
  stateLine(g, v, SN, R, t);
  // in a window, each control where the panel draws it (g.grip): what plucks, over the string; the pickup
  // over its travel for this note, under it, dragged leftward as it rises (a travel below 0: it runs away
  // from the bridge); the style named first in the line of state
  var xa = PN.br - R.S.x0 * (PN.br - R.xf), xb = PN.br - R.S.x1 * (PN.br - R.xf);
  g.grip(R.xp - 14, PN.ys - 28, 28, 26, { up: "style", travel: 56 });
  g.grip(Math.min(xb - 14, R.xp - 14), PN.ys + 4, Math.max(xa + 14, R.xp + 14) - Math.min(xb - 14, R.xp - 14), 28, { across: "pickup", travel: -Math.max(20, xa - xb) });
  g.grip(4, 91, g.measure(STYLE[clamp(R.style, 0, 3)] === "OFF" ? "STRIKE 100%" : STYLE[clamp(R.style, 0, 3)]) + 8, 12, { up: "style", travel: 56 });
  encoderRow(g, v, seg);
}

// Plank's own pages (its ui_hierarchy): the string first, then by hand
var PAGES = [
  { label: "Plank", keys: ["pickup", "bright", "tone", "thump", "sustain", "ring", "sat", "gain"] },
  { label: "Attack", keys: ["style", "strike", "mute", "altpick", "depth", "noise"] },
  { label: "Fretting", keys: ["legato", "glide", "glide_ms", "frets", "retrig", "slide_ms"] },
  { label: "Output", keys: ["gain", "pan", "sat", "eq1", "eq2", "eq3", "eq4", "eq5"] },
  { label: "MIDI", keys: ["fine", "pw_range", "at_range", "sens"] }
];
var ALL = ["pickup", "bright", "tone", "thump", "sustain", "ring", "style", "strike", "mute", "altpick", "depth", "noise",
  "legato", "glide", "glide_ms", "frets", "retrig", "slide_ms", "gain", "pan", "sat", "eq1", "eq2", "eq3", "eq4", "eq5",
  "fine", "pw_range", "at_range", "sens"];

// the names in the row under a band screen and on Pung's own pages, short enough to stand whole
var SHORT = { pickup: "PICKUP", bright: "BRIGHT", strike: "STRIKE", depth: "DEPTH", glide_ms: "GLIDE", slide_ms: "SLIDE",
  pw_range: "BEND", at_range: "AT RANGE", sens: "VEL SENS", fine: "FINE", sat: "SATURATE" };
push.short(function (key) { return SHORT[key]; });
push.theme({ ground: GROUND, panel: KNOB, ink: INK, dim: LEG, rule: BLACK, faint: FAINT, accent: TEAL, knob: "pointer" });
push.compartment({
  id: "panel", label: "Panel", front_panel: true,
  segments: [
    { id: "midi", label: "MIDI", rect: [4, 21, 54, 82], keys: ["fine", "pw_range", "at_range", "sens"] },
    { id: "fretting", label: "Fretting", rect: [60, 21, 726, 82], keys: ["legato", "glide", "glide_ms", "frets", "retrig", "slide_ms"],
      assign: ["", "", "glide_ms", "", "", "slide_ms"] },
    { id: "attack", label: "Attack", rect: [788, 21, 92, 44], keys: ["style", "strike", "mute", "altpick", "depth", "noise"],
      assign: ["", "strike", "", "", "depth", "noise"] },
    { id: "string", label: "String", rect: [788, 66, 92, 37], keys: ["pickup", "bright", "tone", "thump", "sustain", "ring"] },
    { id: "output", label: "Output", rect: [884, 21, 72, 82], keys: ["gain", "pan", "sat", "eq1", "eq2", "eq3", "eq4", "eq5"] }
  ],
  pages: PAGES,
  extra_keys: ["preset_name", "octave_transpose"].concat(ALL),
  live_keys: ["live_string"],
  screen: panel
});

// ---- the band screens: CHONK's ground, a tag per part --------------------------------------------
function bandGround(g, key, tags, draw) {
  g.layer(key, function () {
    g.fill(0, 0, g.w, g.h, GROUND);
    for (var i = 0; i < tags.length; i++) tag(g, tags[i][0], 1, tags[i][1], tags[i][2]);
    if (draw) draw();
  });
}

// ---- STRING: what the string makes of the note: the harmonics its pluck point lets through,
// in the tone control (Pung's filter, the sound live behind it); how long it rings ----------------
push.compartment({
  id: "string", label: "String",
  pages: [{ label: "String", keys: ["pickup", "bright", "tone", "thump", "sustain", "ring"] }],
  extra_keys: ["octave_transpose", "fine", "mute", "style", "altpick", "frets", "strike"],
  live_keys: ["live_string"],
  screen: function (g, v) {
    var t = v.$touched || "", SN = stringNow(v), S = stringOf(v, SN.key), i;
    bandGround(g, "b-string", [[4, "HARMONICS", TEAL], [600, "HOW LONG IT RINGS", CORAL]]);
    var head = noteName(SN.key) + " " + Math.round(S.f) + " HZ, PLUCKED AND PICKED UP " + Math.round(S.x * 100) + "% FROM THE BRIDGE";
    if (g.measure(head) <= 500) g.text(84, 10, head, t === "pickup" ? "slot" : INK, -1);
    drawTone(g, 0, 14, 588, 72, S, v, t === "tone", t === "pickup");
    // how long it rings, held and let go, on one time line (10 ms .. 60 s)
    var tx0 = 600, tx1 = 944;
    function tX(s) { return tx0 + (tx1 - tx0) * clamp(Math.log(s / 0.01) / Math.log(6000), 0, 1); }
    var hh = t === "sustain", rh = t === "ring";
    g.text(tx0, 26, "HELD", hh ? "slot" : LEG, -1); g.text(tx1, 26, secs(S.held), hh ? "slot" : INK, 1);
    g.fill(tx0, 30, Math.max(2, tX(S.held) - tx0), 6, hh ? "slot" : TEAL);
    g.text(tx0, 48, "LET GO" + (S.muted ? ", MUTED" : ""), rh ? "slot" : LEG, -1); g.text(tx1, 48, secs(S.rel), rh ? "slot" : INK, 1);
    g.fill(tx0, 52, Math.max(2, tX(S.rel) - tx0), 6, rh ? "slot" : CORAL);
    g.fill(tx0, 64, tx1 - tx0, 1, RULE);
    var marks = [[0.01, "10 MS"], [0.1, "0.1 S"], [1, "1 S"], [10, "10 S"], [60, "60 S"]];
    for (i = 0; i < marks.length; i++) {
      var mxx = tX(marks[i][0]);
      g.fill(mxx, 63, 1, 3, RULE);
      g.text(mxx, 75, marks[i][1], LEG, i === 0 ? -1 : i === marks.length - 1 ? 1 : 0);
    }
  }
});

// ---- OUTPUT: level and pan, the saturator's curve, the EQ over its knobs ------------------------------
push.compartment({
  id: "output", label: "Output",
  pages: [{ label: "Output", keys: ["gain", "pan", "sat", "eq1", "eq2", "eq3", "eq4", "eq5"] }],
  screen: function (g, v) {
    var t = v.$touched || "", i;
    bandGround(g, "b-out", [[4, "LEVEL AND PAN", GOLD], [244, "SATURATE", GOLD], [364, "EQ", GOLD]]);
    // level (a bar from -60 to +6 dB) and pan (where it stands between the sides)
    var gn = raw(v, "gain", 0), gh = t === "gain", px = raw(v, "pan", 0) / 100, ph = t === "pan";
    g.fill(14, 22, 8, 60, DARK);
    var lv = clamp((gn + 60) / 66, 0, 1);
    g.fill(14, 82 - 60 * lv, 8, 60 * lv, gh ? "slot" : GOLD);
    g.fill(10, 82 - 60 * (60 / 66), 16, 1, INK); // 0 dB
    g.text(30, 30, val(v, "gain").join(" "), gh ? "slot" : INK, -1);
    g.fill(130, 52, 100, 2, DARK);
    g.fill(180, 46, 1, 14, RULE);
    g.dot(180 + 50 * clamp(px, -1, 1), 53, ph ? 5 : 4, ph ? "slot" : GOLD);
    g.text(130, 72, "L", DIM, -1); g.text(230, 72, "R", DIM, 1);
    // the urchin waveshaper at 0.75 x Sat, its input -1..1 against what comes out
    var s = raw(v, "sat", 0) / 100 * 0.75, sh = t === "sat", cx = 300, cy = 50, r = 30;
    g.fill(cx - r, cy, 2 * r, 1, RULE); g.fill(cx, cy - r, 1, 2 * r, RULE);
    var sp = cached("urchin|" + s.toFixed(3), function () {
      var p = [];
      for (var j = 0; j <= 40; j++) { var xx = -1 + j / 20; p.push(cx + xx * r, cy - urchin(xx, s) * r); }
      return p;
    });
    g.poly([cx - r, cy + r, cx + r, cy - r], 1, FAINT);
    g.poly(sp, 2, sh ? "slot" : GOLD);
    // the EQ: its response, each band's handle over its knob
    var x0 = 372, x1 = 944, mid = 44, half = 26;
    for (var db = -12; db <= 12; db += 6) g.fill(x0, mid - db / 12 * half, x1 - x0, 1, db === 0 ? RULE : FAINT);
    var hotEq = /^eq/.test(t);
    g.poly(eqCurve(v, x0, x1, mid, half), 2, hotEq ? "slot" : GOLD);
    for (i = 0; i < 5; i++) {
      var k = "eq" + (i + 1), bx = eqX(EQ_HZ[i], x0, x1), by = mid - clamp(raw(v, k, 0), -12, 12) / 12 * half;
      var kx = 360 + 60 + 120 * i, hot = t === k;
      g.line(bx, by, kx, 84, 1, hot ? "slot" : RULE);
      g.dot(bx, by, hot ? 4 : 3, hot ? "slot" : INK);
    }
  }
});
