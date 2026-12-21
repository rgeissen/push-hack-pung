// Hatchet (a physically modelled six-string electric guitar) on Push.
// An overlay shipped with Pung (the module ships a Move screen, ui.js, not a push_ui.js).
//
// Hatchet is legsmechanical's guitar on the string of Punk Labs' OneTrick CHONK:
// six waveguides, each one string tuned E A D G B e (src/dsp/faust/guitar.dsp),
// picked at a point part-way along it, heard through magnetic pickups that sit
// elsewhere on it, and the hands' mechanics around them (hatchet_plugin.cpp):
// which string a note goes to, strums, the fretting hand's position, hammer-ons
// and slides, palm and fret-hand mutes, chokes, vibrato. Plank's sibling, in the
// same family of panels: a dark ground, colour-coded sections, CHONK's knobs; its
// own guitar on it. The one sentence the screens are built on: where on the string
// it is struck, where the pickup listens and where the hand frets: positions, not
// numbers.
//
//   PANEL    the front panel is the guitar: the headstock (MIDI), the neck at its real
//            fret spacing (LEFT HAND: every string stopped where the hand frets it,
//            the hand's span under the low string), the pick's travel over the body
//            (PICK), the strings swinging from the hand to the bridge as loud as they
//            sound, shaped by where each was picked, each string's own pick point,
//            the chosen guitar's pickups where they sit, the chosen ones lit (STRUM:
//            a strum crosses the strings there, string by string), the palm on the
//            bridge while muted (MUTE), the guitar's controls as their positions: the
//            selector's lever, volume and tone (PICKUPS); one line of state under it
//   STRUM    the last strum as it crossed the strings, in time; how long a string
//            rings held and let go, and what the palm and the fret hand take off it
//   PICKUPS  the last picked string's harmonics as the pick point, the pickups and
//            the tone let them through, the tone as Pung's filter with the sound's
//            spectrum live behind it, and where the pickups listen on every string
//
// Everything is the model's own arithmetic, never a guess:
//
// - A string is one waveguide from its open key (40 45 50 55 59 64) up 24 frets
//   (the low one down to 38, drop D); fret n at 2^(-n/12) of the open length from
//   the bridge. Which string plays a note, the strum's order and timing, the hand's
//   position (the lowest fret of the five it covers, h to h+4; Up Neck keeps it at 5 and
//   above) are the wrapper's (choose_string, strum_gap_ms, move_hand): Pung's fork
//   tells them (get_param "live_strings"), the screen does not guess them.
// - The pick point is pickFrac = 7..30% of the OPEN string from the bridge by Pick
//   Pos, times 1 +- 0.3 x Loose for each pick (Rnd_0), never past the middle of the
//   sounding length.
// - The pickups are taps at fixed fractions of the open string from the bridge
//   (Strat 648 mm: bridge 41 mm, slanted 1% either way across the strings, middle
//   98, neck 162; humbucker coils 9 mm either side of 38 and 148 mm on 628 mm; P90s
//   at 6.2% and 23.6%), each a comb x(t) - x(t - 2d/c): harmonic n through a coil
//   at d (of the sounding length) is |1 - e^(-j 2 pi n d)|; a pickup's coils add;
//   then its loaded resonance (pickupHz, pickupQ: a resonant lowpass) and the tone
//   knob, a one-pole low pass from 700 Hz to 9 kHz (in note space).
// - The swing: the pick's release is the triangle's 1/n harmonic series (the
//   maker's own words: a plectrum lets go of a string pulled into a triangle), so a
//   string swings as Helmholtz has it: inside the triangle on its pick point and
//   the mirror one under it, the stroke deciding which side (pickSign). Its size is
//   the string's own output (live_strings' l, -48..-6 dBFS).
// - A held string loses lerp(Sustain, 60, its own rate) dB a second (6..8 dB/s over
//   the neck, x1.15 wound, x0.9 plain, x1.3 fretted), plus a palm mute's
//   depth^2 x 900 and a fret-hand mute's 1500; let go it damps toward 0.5 a bounce,
//   Ring moving it geometrically in the decay rate back to the held one.
// - A strum's strings follow each other by 12 - 8 x (velocity - 0.3)/0.7 ms
//   (x2 .. x0.5 by Strum Speed, x0.8 up), or Roll if longer; down from the low
//   string, up from the high.
// - A move on a string (a hammer-on, a pull-off, a slide) travels at so many ms a
//   fret (0.6 a hammer: it jumps; Slide Time a slide), fretted, settling in 4 ms.
//
// Without Pung's fork the screen draws the guitar, the pickups, the pick zone and
// the hand from the settings alone, and no string it cannot place.

// ---- the model's numbers ------------------------------------------------------------------
var OPEN = [40, 45, 50, 55, 59, 64], SNAME = ["E", "A", "D", "G", "B", "E"], FRETS = 24;
var PICKUPS = ["Strat Bridge", "Strat Br+Mid", "Strat Middle", "Strat Mid+Nk", "Strat Neck",
  "HB Bridge", "HB Both", "HB Neck", "P90 Bridge", "P90 Both", "P90 Neck"];
var PU_HZ = [3300, 4500, 3300, 4500, 3200, 2300, 3000, 2200, 2700, 3400, 2600];
var PU_Q = [2.2, 1.6, 2.2, 1.6, 2.2, 1.5, 1.4, 1.5, 1.8, 1.6, 1.8];
var NOTE = ["C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"];
function noteName(k) { var r = Math.round(k); return NOTE[((r % 12) + 12) % 12] + (Math.floor(r / 12) - 1); }
function keyHz(k) { return 440 * Math.pow(2, (k - 69) / 12); }

function known(v, k) { return !!(v[k] && v[k].known); }
function raw(v, k, d) { if (!known(v, k)) return d; var n = parseFloat(v[k].value); return isNaN(n) ? d : n; }
function on(v, k) { return raw(v, k, 0) >= 0.5; }
function clamp(x, a, b) { return x < a ? a : (x > b ? b : x); }
function lerp(t, a, b) { return a + t * (b - a); }
function txt(v, k) { return v[k] ? String(v[k].display || v[k].value || "") : ""; }

// the coils of a guitar type (Strat 0..4, HB 5..7, P90 8..10): [position on the open
// string, which configurations use it]; the Strat's bridge coil slants by string
function coils(cfg) {
  if (cfg <= 4) return [["SB", [0, 1]], [0.151, [1, 2, 3]], [0.250, [3, 4]]];
  if (cfg <= 7) return [[0.046, [5, 6]], [0.074, [5, 6]], [0.221, [6, 7]], [0.249, [6, 7]]];
  return [[0.062, [8, 9]], [0.236, [9, 10]]];
}
function coilPos(c, s) { // the Strat's bridge pickup: the bass side further out
  return c === "SB" ? 0.063 + (clamp((OPEN[s] - 40) / 24, 0, 1) - 0.5) * -0.02 : c;
}
// guitar.dsp's taps for a configuration: [[position, gain], ...] for string s
function taps(cfg, s) {
  var SB = coilPos("SB", s), SM = 0.151, SN = 0.250;
  var P = [[SB, 1], [SB, 0.5, SM, 0.5], [SM, 1], [SM, 0.5, SN, 0.5], [SN, 1],
    [0.046, 0.75, 0.074, 0.75], [0.046, 0.375, 0.074, 0.375, 0.221, 0.375, 0.249, 0.375], [0.221, 0.75, 0.249, 0.75],
    [0.062, 1.25], [0.062, 0.625, 0.236, 0.625], [0.236, 1.25]][clamp(cfg, 0, 10)];
  var out = [];
  for (var i = 0; i < P.length; i += 2) out.push([P[i], P[i + 1]]);
  return out;
}
function toneHz(t01) { return keyHz(lerp(clamp(t01, 0, 1), 12 * Math.log(700 / 440) / Math.LN2 + 69, 12 * Math.log(9000 / 440) / Math.LN2 + 69)); }
function pickOpen(v, rnd0) { // guitar.dsp's pickFrac, of the open string
  return lerp(raw(v, "pickpos", 40) / 100, 0.07, 0.30) * (1 + 0.30 * (rnd0 || 0) * raw(v, "loose", 60) / 100);
}
// how long string s rings at key k (a T60 in seconds): held, and let go
function ringOf(v, s, k, mute, dead) {
  var f = keyHz(k), n01 = clamp((k - 38) / (88 - 38), 0, 1), fretted = k - OPEN[s] > 0.5;
  var open = lerp(n01, 6, 8) * (OPEN[s] < 53 ? 1.15 : 0.9) * (fretted ? 1.3 : 1);
  var heldDb = lerp(raw(v, "sustain", 100) / 100, 60, open) + mute * mute * 900 + dead * 1500;
  // per bounce, as rates: dBps2eff(r) = 10^(-(r/20)/(2f)); muted 0.5 a bounce
  var rOpen = heldDb / 20 * Math.LN10 / (2 * f), rMuted = Math.LN2;
  var rRel = Math.exp(lerp(raw(v, "ring", 0) / 100, Math.log(rMuted), Math.log(rOpen)));
  var LN = Math.log(1000);
  return { held: LN / (2 * rOpen * f), rel: LN / (2 * rRel * f) };
}
function gapMs(v, vel, up) { // strum_gap_ms
  var speed = Math.pow(2, (50 - raw(v, "strum_spd", 50)) / 50);
  var gap = (12 - 8 * clamp((vel - 0.3) / 0.7, 0, 1)) * speed * (up ? 0.8 : 1);
  return Math.max(gap, raw(v, "roll", 0));
}

// ---- what the strings are doing: Pung's fork answers live_strings -----------------------------
var LIVE = { src: "", obj: null };
function liveStrings(v) {
  if (!known(v, "live_strings")) return null;
  var s = String(v.live_strings.value || "");
  if (s !== LIVE.src) {
    LIVE.src = s; LIVE.obj = null;
    try {
      var o = JSON.parse(s);
      if (o && o.s && o.s.length === 6) {
        var str = [];
        for (var i = 0; i < 6; i++) {
          var a = o.s[i];
          str.push({ k: a[0], k0: a[1], kt: a[2], gm: a[3], f: a[4], l: a[5], up: a[6], b: a[7], p: a[8], m: a[9], d: a[10], t: a[11] });
        }
        LIVE.obj = { h: o.h, ls: o.ls, s: str };
      }
    } catch (e) { LIVE.obj = null; }
  }
  return LIVE.obj;
}
function fretted(q) { var w = Math.floor(q), f = q - w; return w + clamp((f - 0.4125) / 0.175, 0, 1); }
// where string S is stopped now: a hammer or a slide travels at gm ms a fret, fretted
function keyNow(S) {
  if (!(S.gm > 0) || S.k0 < 0 || S.kt < 0 || S.k0 === S.k) return S.k;
  if (S.gm < 2) return S.k; // a hammer-on or pull-off does not travel
  var d = S.k - S.k0, ad = Math.abs(d), rate = 1000 / S.gm, T = ad / rate, tau = 0.004, t = S.kt, y;
  if (t < T) y = S.k0 + (d < 0 ? -1 : 1) * rate * (t - tau * (1 - Math.exp(-t / tau)));
  else y = S.k + (S.k0 + (d < 0 ? -1 : 1) * rate * (T - tau * (1 - Math.exp(-T / tau))) - S.k) * Math.exp(-(t - T) / tau);
  return fretted(y);
}

// ---- units ------------------------------------------------------------------------------------
function secs(s) { return s >= 10 ? Math.round(s) + " S" : s >= 1 ? s.toFixed(1) + " S" : Math.round(s * 1000) + " MS"; }
function hzTxt(f) { return f >= 1000 ? (f / 1000).toFixed(1) + " KHZ" : Math.round(f) + " HZ"; }
function signed(n) { return (n > 0 ? "+" : "") + n; }
var ENUMS = { pickup: PICKUPS, stroke: ["ALTERNATE", "DOWN ONLY"], strum_rng: ["ALL", "LOW 3", "HIGH 4"], up_rng: ["ALL", "HIGH 3"],
  position: ["OPEN", "UP NECK"], bend_to: ["LAST STRING", "ALL STRINGS"] };
function fmt(k, x) {
  if (ENUMS[k]) return [String(ENUMS[k][clamp(Math.round(x), 0, ENUMS[k].length - 1)]).toUpperCase(), ""];
  switch (k) {
  case "tone": var f = toneHz(x / 100); return f >= 1000 ? [(f / 1000).toFixed(1), "KHZ"] : [String(Math.round(f)), "HZ"];
  case "gain": return x <= -60 ? ["OFF", ""] : [signed(Math.round(x)), "DB"];
  case "pw_range": return [String(Math.round(x * 10) / 10), "ST"];
  case "roll": case "vib_dly": case "choke": case "slide_ms": return [String(Math.round(x)), "MS"];
  case "vib_rate": return [String(Math.round(x * 10) / 10), "HZ"];
  case "strum": case "drones": case "mute": case "dead": case "legato": case "handpos": return [x >= 0.5 ? "ON" : "OFF", ""];
  case "loose": case "pickpos": case "bright": case "sustain": case "strike": case "depth": case "vel_bite": case "ring":
  case "strum_spd": case "mute_dep": case "vib": case "sens": case "noise":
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

// ---- the palette: CHONK's family, a guitar of its own -------------------------------------------
// the suite's ground (CHONK's grey, white print, light knobs); its colour is CHONK's violet
var GROUND = "#454545", DARK = "#262626", BLACK = "#141414", KNOB = "#e5e5e5", RULE = "#5a5a5a", FAINT = "#3a3a3a";
var INK = "#ffffff", LEG = "#c4c4c4", DIM = "#8a8a8a";
var MAPLE = "#d9b57e", MAPLE_DOT = "#3a2a1c", ROSE = "#6e3f2c", ROSE_DOT = "#e8dcc8", FRETW = "#c8c3b8";
var BODY = "#5c1f16", BODY_EDGE = "#3d140e", GUARD = "#161414", HEAD = "#2a2422";
var NICKEL = "#ececec", WOUND = "#c9c1b4", CHROME = "#b5b5b5", BONE = "#eee6d2", FINGER = "#d8b49a";
var COVER_S = "#f4efe6", COVER_HB = "#c9c9c9", COVER_P90 = "#e9dcb6", COVER_OFF = "#6c6560";
var VIOLET_L = "#b583f5", CORAL = "#f2555e", GOLD = "#f2c155", MINT = "#6fd3a8", SKY = "#55c8f2", ORANGE = "#f28a55";
var CORAL_D = "#7a3236", MINT_D = "#3c7a5f";
var SEC = { left: VIOLET_L, pick: CORAL, pickups: GOLD, strum: MINT, ring: SKY, midi: ORANGE };
var KEYSEC = {
  legato: "left", handpos: "left", position: "left", vib: "left", vib_rate: "left", vib_dly: "left", noise: "left", slide_ms: "left",
  pickpos: "pick", strike: "pick", vel_bite: "pick", depth: "pick", loose: "pick",
  pickup: "pickups", tone: "pickups", bright: "pickups", gain: "pickups",
  stroke: "strum", strum: "strum", strum_spd: "strum", strum_rng: "strum", up_rng: "strum", roll: "strum", drones: "strum",
  sustain: "ring", ring: "ring", mute: "ring", mute_dep: "ring", dead: "ring", choke: "ring",
  pw_range: "midi", sens: "midi", bend_to: "midi"
};
var NAMES = {
  pickup: "PICKUP", tone: "TONE", bright: "BRIGHT", loose: "LOOSE", pickpos: "PICK POS", sustain: "SUSTAIN", strike: "PICK HARD",
  gain: "VOLUME", depth: "PICK DEPTH", vel_bite: "VEL BITE", ring: "RING", stroke: "STROKE", strum: "STRUM", strum_spd: "STRUM SPD",
  strum_rng: "STRUM RNG", up_rng: "UP RANGE", roll: "ROLL", drones: "DRONES", mute: "PALM MUTE", mute_dep: "MUTE DEPTH",
  dead: "DEAD NOTES", choke: "CHOKE", legato: "LEGATO", handpos: "HAND POS", position: "POSITION", vib: "VIBRATO",
  vib_rate: "VIB RATE", vib_dly: "VIB DELAY", noise: "NOISE", slide_ms: "SLIDE TIME", pw_range: "BEND RANGE", sens: "VEL SENS",
  bend_to: "BEND"
};
var TOGGLES = { strum: 1, drones: 1, mute: 1, dead: 1, legato: 1, handpos: 1 };
var LISTS = { pickup: 11, stroke: 2, strum_rng: 3, up_rng: 2, position: 2, bend_to: 2 };

var CACHE = {}, CACHED = 0;
function cached(key, make) {
  if (CACHE[key]) return CACHE[key];
  if (++CACHED > 96) { CACHE = {}; CACHED = 1; }
  return (CACHE[key] = make());
}
function tag(g, x, y, s, col) {
  var w = g.measure(s) + 10;
  g.fill(x, y, w, 11, col);
  g.text(x + 5, y + 9, s, "#000000", -1);
  return w;
}
// ---- the guitar: G = {nut, br (the saddles), end (the body's end), y (string 0..5 -> y)} ------------
function fretX(G, n) { return G.br - (G.br - G.nut) * Math.pow(2, -n / 12); }
function openX(G, pos) { return G.br - (G.br - G.nut) * pos; } // a point given on the open string
function guitarGround(G, g, cfg) {
  var type = cfg <= 4 ? 0 : cfg <= 7 ? 1 : 2, top = G.y(5) - 5, bot = G.y(0) + 5, h = bot - top, i;
  var board = type === 0 ? MAPLE : ROSE, dot = type === 0 ? MAPLE_DOT : ROSE_DOT, xe = fretX(G, FRETS + 0.5);
  // the headstock and its six tuners, each named for its string
  var hw = G.head ? G.nut - G.head : 26;
  g.fill(G.nut - hw, top + 2, hw, h - 4, HEAD);
  for (i = 0; i < 6; i++) g.text(G.nut - hw / 2, G.y(i) + 3, SNAME[i], LEG, 0);
  // the body, the guard under the pickups (a Strat's white, a P90's black)
  g.fill(xe, top - 3, G.end - xe, h + 6, BODY);
  g.fill(G.end - 2, top - 3, 2, h + 6, BODY_EDGE);
  if (type !== 1) g.fill(xe + 4, top - 1, G.br - xe - 30, h + 2, GUARD); // a black guard: a Strat's and a P90's
  // the board, its frets and inlays
  g.fill(G.nut, top, xe - G.nut, h, board);
  var my = (top + bot) / 2;
  for (i = 1; i <= FRETS; i++) {
    var x = fretX(G, i), xp = fretX(G, i - 1), mx = (x + xp) / 2;
    g.fill(x, top, 1, h, FRETW);
    if (i % 12 === 3 || i % 12 === 5 || i % 12 === 7 || i % 12 === 9) g.dot(mx, my, 2, dot);
    if (i % 12 === 0) { g.dot(mx, my - 10, 2, dot); g.dot(mx, my + 10, 2, dot); }
  }
  g.fill(G.nut - 1, top, 3, h, BONE);
  // the bridge: a saddle per string
  g.fill(G.br - 1, top + 1, 10, h - 2, "#6a6461");
  for (i = 0; i < 6; i++) g.fill(G.br, G.y(i) - 2, 8, 4, CHROME);
}
// the pickups of the chosen guitar where they sit, the chosen ones lit
function drawPickups(G, g, cfg, hot) {
  var cs = coils(cfg), type = cfg <= 4 ? 0 : cfg <= 7 ? 1 : 2, top = G.y(5) - 6, bot = G.y(0) + 6, i, s;
  var cover = type === 0 ? COVER_S : type === 1 ? COVER_HB : COVER_P90, w = type === 2 ? 9 : 6;
  for (i = 0; i < cs.length; i++) {
    var lit = cs[i][1].indexOf(cfg) >= 0, x0 = openX(G, coilPos(cs[i][0], 0)), x5 = openX(G, coilPos(cs[i][0], 5));
    var col = hot && lit ? "slot" : lit ? cover : COVER_OFF;
    if (cs[i][0] === "SB") { // slanted: a strip a string at a time
      for (s = 0; s < 6; s++) { var xs = openX(G, coilPos("SB", s)); g.fill(xs - w / 2, G.y(s) - 5, w, 10, col); }
    } else g.fill(x0 - w / 2, top, w, bot - top, col);
    for (s = 0; s < 6; s++) { // a pole piece under every string
      var xp = openX(G, coilPos(cs[i][0], s));
      g.dot(xp, G.y(s), 1.3, lit ? "#55504b" : "#4a4440");
    }
    if (lit && !hot) { var xm = (x0 + x5) / 2; g.fill(xm - 3, bot + 1, 6, 2, GOLD); } // the switch's lamp under it
  }
}
// a string's swing between xf (where it is stopped) and the bridge: the Helmholtz
// triangles on its pick point p (of the sounding length) and its mirror, `px` at most
function drawSwing(g, G, y, xf, p, px, sg, col, fill) {
  var xp = G.br - p * (G.br - xf), xm = G.br - (1 - p) * (G.br - xf);
  var top = [xf, y, xp, y - sg * px, G.br, y], bot = [xf, y, xm, y + sg * px, G.br, y];
  g.area(top, y, fill); g.area(bot, y, fill);
  g.poly(top, 1, col); g.poly(bot, 1, col);
}
// every string, from the settings and live_strings: [key now, ...]
function stringsNow(v, LS) {
  var out = [];
  for (var s = 0; s < 6; s++) {
    var S = LS ? LS.s[s] : null, k = S && S.k >= 0 ? keyNow(S) : -1;
    var db = S && S.l > 1e-6 ? 20 * Math.log(S.l) / Math.LN10 : -120;
    out.push({ S: S, k: k, amp: clamp((db + 48) / 42, 0, 1) });
  }
  return out;
}
function drawStrings(G, g, v, LS, ST, t) {
  var hotPick = t === "pickpos" || t === "loose", s;
  for (s = 0; s < 6; s++) {
    var y = G.y(s), S = ST[s].S, wound = OPEN[s] < 53, sc = wound ? WOUND : NICKEL, thick = wound ? 3 : 2;
    var k = ST[s].k, fret = k >= 0 ? k - OPEN[s] : 0, xf = k >= 0 ? clamp(fretX(G, fret), G.nut - 8, G.br) : G.nut;
    g.fill(G.nut, y + 1, G.br - G.nut, 1, "#3a3634"); // its shadow on the board
    if (k < 0 || !S) { g.fill(G.nut, y - 1, G.br - G.nut, thick, sc); continue; }
    var f = S.f || 0, held = !!(f & 1), pedal = !!(f & 2), drone = !!(f & 4), gate = !!(f & 8);
    var push = clamp(Math.abs(S.b || 0) * 2.2, 0, 7) * ((S.b || 0) < 0 ? 1 : -1);
    var pOpen = S.p > 0 ? S.p : pickOpen(v, 0), p = Math.min(pOpen * keyHz(k) / keyHz(OPEN[s]), 0.5);
    // behind the hand: the dead length
    if (xf > G.nut + 2) g.fill(G.nut + 2, y, xf - G.nut - 2, 1, RULE);
    // the speaking length and its swing
    var px = ST[s].amp * 4;
    if (px >= 0.6) drawSwing(g, G, y, xf, p, Math.max(1, px), S.up ? -1 : 1, s === LS.ls ? INK : "#d8d8d8", s === LS.ls ? "#9a9a9a" : "#787878");
    if (push !== 0 && gate) g.line(xf, y + push, G.br, y, thick, sc);
    else g.fill(xf, y - 1, G.br - xf, thick, sc);
    // where this string was picked, this pick
    var xpk = G.br - p * (G.br - xf);
    g.fill(xpk - 1, y - 4, 3, 9, hotPick ? "slot" : (S.t >= 0 && S.t < 0.12 ? INK : CORAL));
    // the fretting finger: on its fret while held and sounding; lifted when the gate
    // dropped (a choke); hollow on a fret-hand mute; dim held by the pedal; an open
    // string (or a drone) has none, a ring at the nut instead
    if (fret > 0.5 && (held || pedal) && gate) {
      var fx = xf - 3;
      if (S.d > 0.05) { g.dot(fx, y + push, 4.5, FINGER); g.dot(fx, y + push, 2.5, DARK); }
      else g.dot(fx, y + push, 4.5, pedal ? "#8a7464" : FINGER);
    } else if ((drone || (held && fret <= 0.5)) && gate) {
      g.dot(G.nut - 4, y, 2.5, FINGER); g.dot(G.nut - 4, y, 1.3, HEAD);
    }
  }
}
// the palm on the strings by the bridge while any is muted (Palm Mute, PLAYER's
// per-note mutes); as wide as it presses
function drawPalm(G, g, v, LS, hot) {
  var lo = -1, hi = -1, m = 0;
  for (var s = 0; s < 6; s++) {
    var ms = LS ? LS.s[s].m : (on(v, "mute") ? raw(v, "mute_dep", 48) / 100 : 0);
    if (ms > 0.02) { if (lo < 0) lo = s; hi = s; if (ms > m) m = ms; }
  }
  if (lo < 0) return;
  // the edge of the hand on the strings just in front of the saddles, as wide as it presses
  var w = 5 + 9 * m, x = G.br - 3 - w, y0 = G.y(hi) - 4, y1 = G.y(lo) + 4, c = hot ? "slot" : FINGER;
  g.fill(x, y0 + 2, w, y1 - y0 - 4, c);
  g.dot(x + w / 2, y0 + 2, w / 2, c); g.dot(x + w / 2, y1 - 2, w / 2, c);
  if (G === PG) g.grip(G.br - 34, y0 - 2, 34, Math.max(24, y1 - y0 + 4), { up: "mute_dep", travel: 120 }); // in a window: the palm, as hard as it mutes (the front panel's)
}
// over the board: the hand's span (the frets it covers without moving), and the pick's
// travel (Pick Pos 0..100%) with how far Loose scatters it
function drawHandAndPickZone(G, g, v, LS, t) {
  var yy = G.handY || G.y(5) - 7, py = G.pickY || yy;
  var h = LS ? LS.h : (raw(v, "position", 0) >= 0.5 ? 5 : 0), hotH = t === "position" || t === "handpos";
  if (on(v, "handpos") || LS) {
    var xa = h > 0 ? fretX(G, h - 1) : G.nut, xb = fretX(G, h + 4);
    g.fill(xa, yy, xb - xa, 2, hotH ? "slot" : VIOLET_L);
    g.fill(xa, yy - 3, 1, 4, hotH ? "slot" : VIOLET_L); g.fill(xb - 1, yy - 3, 1, 4, hotH ? "slot" : VIOLET_L);
  }
  var hotP = t === "pickpos", hotL = t === "loose";
  var k = raw(v, "pickpos", 40) / 100, ls = raw(v, "loose", 60) / 100;
  var p = lerp(k, 0.07, 0.30), x0 = openX(G, 0.07), x1 = openX(G, 0.30);
  var sa = openX(G, p * (1 + 0.3 * ls)), sb = openX(G, p * (1 - 0.3 * ls));
  g.fill(x1, py, x0 - x1, 1, hotP ? "slot" : CORAL_D);
  g.fill(sa, py - 1, Math.max(1, sb - sa), 3, hotL ? "slot" : CORAL);
  g.fill(openX(G, p) - 1, py - 3, 3, 7, hotP ? "slot" : INK);
  return sa;
}

// ---- the PICKUPS' harmonics: pick comb x pickups x resonance x tone, in dB ------------------------
function harmonicsDb(v, cfg, s, k, pOpen, fc, n) {
  var f = keyHz(k), fOpen = keyHz(OPEN[s]), p = Math.min(pOpen * f / fOpen, 0.5), T = taps(cfg, s);
  var fn = n * f, re = 0, im = 0;
  for (var i = 0; i < T.length; i++) {
    var d = Math.min(T[i][0] * f / fOpen, 0.5), ph = 2 * Math.PI * n * d;
    re += T[i][1] * (1 - Math.cos(ph)); im += T[i][1] * Math.sin(ph);
  }
  var pu = Math.sqrt(re * re + im * im) / 2;                       // the coils' comb
  var pk = Math.abs(Math.sin(n * Math.PI * p));                      // where it was picked
  var r = fn / PU_HZ[cfg], q = PU_Q[cfg];                            // the coil's loaded resonance
  var res = 1 / Math.sqrt(Math.pow(1 - r * r, 2) + Math.pow(r / q, 2));
  var tone = 1 / Math.sqrt(1 + Math.pow(fn / fc, 2));
  return 20 * Math.log(Math.max(pu * pk * res * tone / n, 1e-5)) / Math.LN10; // the pick's 1/n series
}

// ---- the encoder row: CHONK's knobs (a black well, the section's arc, a light cap) -----------------
function knob(g, cx, cy, r, f, col, hot, ok) {
  g.dot(cx, cy, r + 4, BLACK);
  var a0 = 0.75 * Math.PI, sw = 1.5 * Math.PI, c = hot ? "slot" : ok ? col : DIM;
  g.arc(cx, cy, r + 1.5, a0, sw, 3, DARK);
  if (ok && f > 0.005) g.arc(cx, cy, r + 1.5, a0, sw * f, 3, c);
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
    var x = c * 120, hot = k === t, ok = known(v, k), col = SEC[KEYSEC[k]] || VIOLET_L, cx = x + 22;
    if (TOGGLES[k]) {
      var lit = ok && on(v, k);
      g.fill(cx - 12, cy - 9, 24, 18, BLACK);
      g.fill(cx - 9, cy - 6, 18, 12, lit ? (hot ? "slot" : col) : DARK);
    } else if (LISTS[k]) {
      var n = LISTS[k];
      knob(g, cx, cy, r, ok ? clamp(Math.round(raw(v, k, 0)), 0, n - 1) / (n - 1) : 0.5, col, hot, ok);
    } else knob(g, cx, cy, r, ok ? clamp(v[k].frac, 0, 1) : 0.5, col, hot, ok);
    g.text(x + 42, ny, NAMES[k] || String((v[k] && v[k].name) || k).toUpperCase(), hot ? "slot" : LEG, -1, 74);
    var fv = val(v, k), vw = g.measure(fv[0], "value");
    g.value(x + 42, vy, fv[0], hot ? "slot" : ok ? INK : DIM, -1, 74);
    if (fv[1] && vw + 4 + g.measure(fv[1]) <= 76) g.text(x + 42 + vw + 4, vy, fv[1], hot ? "slot" : LEG, -1);
  }
}

// ---- the front panel -------------------------------------------------------------------------
// The instrument is the face: the headstock (MIDI), the neck (LEFT HAND: where the hand
// frets, its span under the low string), the pick's zone over the body (PICK), the strings
// over the body where the pick crosses them and the pickups listen (STRUM), the bridge with
// the palm (MUTE), the guitar's controls (PICKUPS: the selector, volume and tone as their
// positions); a marker on each region, the state in one line under it.
var PG = { head: 4, nut: 60, br: 846, end: 956, y: function (s) { return 86 - s * 10; }, handY: 93, pickY: 25 };
var MARK_Y = 29, STATE_Y = 102, X24 = 650;
function panelGround(g, seg, cfg) {
  g.fill(0, 0, 960, 160, GROUND);
  g.fill(0, 0, 960, 20, DARK);
  g.value(8, 16, "HATCHET", INK, -1); g.value(9, 16, "HATCHET", INK, -1);
  guitarGround(PG, g, cfg);
  // the controls' plate
  var type = cfg <= 4 ? 0 : cfg <= 7 ? 1 : 2;
  g.fill(868, 34, 84, 54, type === 1 ? "#3a1410" : GUARD);
  // the regions' markers
  g.text(8, MARK_Y, "MIDI", SEC.midi, -1);
  g.text(PG.nut + 4, MARK_Y, "LEFT HAND", SEC.left, -1);
  g.text(X24 + 4, STATE_Y, "STRUM", SEC.strum, -1);
  g.text(824, MARK_Y, "MUTE", SEC.ring, -1);
  g.text(870, MARK_Y, "PICKUPS", SEC.pickups, -1);
  g.fill(0, 104, 960, 56, DARK);
  g.fill(0, 104, 960, 2, BLACK);
  for (var c = 1; c < 8; c++) g.fill(c * 120, 110, 1, seg ? 28 : 44, FAINT);
}
// the guitar's controls: the pickup selector (its slot, the lever at the chosen position:
// five on a Strat, three on the others), and volume and tone as knobs at their positions
function controls(g, v, cfg, t) {
  var type = cfg <= 4 ? 0 : cfg <= 7 ? 1 : 2, n = type === 0 ? 5 : 3, at = cfg - (type === 0 ? 0 : type === 1 ? 5 : 8);
  var hot = t === "pickup", x0 = 876, x1 = 944, y = 44, i;
  g.fill(x0, y - 1, x1 - x0, 3, BLACK);
  for (i = 0; i < n; i++) g.fill(x0 + (x1 - x0) * i / (n - 1) - 1, y + 4, 2, 3, RULE);
  if (known(v, "pickup")) {
    var lx = x0 + (x1 - x0) * at / (n - 1);
    g.fill(lx - 3, y - 7, 6, 11, hot ? "slot" : (type === 1 ? CHROME : COVER_S));
  }
  g.grip(868, 42, 84, 18, { up: "pickup", travel: 154 }); // in a window: the selector, eleven guitars
  function ctl(cx, k) {
    var hk = t === k, f = known(v, k) ? clamp(v[k].frac, 0, 1) : 0.5, a0 = 0.75 * Math.PI, a = a0 + 1.5 * Math.PI * f;
    g.dot(cx, 72, 11, hk ? "slot" : (type === 1 ? "#d8b44a" : COVER_S));
    g.dot(cx, 72, 8, hk ? "slot" : (type === 1 ? "#b8922e" : "#dcd6cc"));
    g.line(cx + Math.cos(a) * 2, 72 + Math.sin(a) * 2, cx + Math.cos(a) * 9, 72 + Math.sin(a) * 9, 2, BLACK);
  }
  ctl(891, "gain"); ctl(929, "tone");
  g.grip(870, 60, 40, 26, { up: "gain", travel: 120 });
  g.grip(910, 60, 40, 26, { up: "tone", travel: 120 });
}
// one line of state under the instrument: the pickups chosen, where the hand is, the last
// strum, how it is muted; fitted by measuring, a part that does not fit whole is left out
function stateLine(g, v, LS, t) {
  var parts = [], cfg = clamp(Math.round(raw(v, "pickup", 4)), 0, 10);
  if (known(v, "pickup")) parts.push([PICKUPS[cfg].toUpperCase(), t === "pickup" ? "slot" : GOLD, "pickup", 154]);
  var h = LS ? LS.h : (raw(v, "position", 0) >= 0.5 ? 5 : 0);
  parts.push([on(v, "handpos") ? (h > 0 ? "HAND AT FRETS " + h + "-" + (h + 4) : "HAND IN OPEN POSITION") : "LOWEST FRET FIRST",
    t === "handpos" || t === "position" ? "slot" : VIOLET_L, "handpos", 28]);
  var st = lastStrum(v, LS);
  if (st) parts.push([(st.up ? "STRUMMED UP" : "STRUMMED DOWN") + (st.n > 1 ? " IN " + Math.round(st.span * 1000) + " MS" : ""), MINT]);
  if (on(v, "dead")) parts.push(["DEAD NOTES", t === "dead" ? "slot" : SKY, "dead", 28]);
  var x = 8, room = X24 - 8;
  for (var i = 0; i < parts.length; i++) {
    var w = g.measure(parts[i][0]);
    if (x + w > room) break;
    g.text(x, STATE_Y, parts[i][0], parts[i][1], -1);
    if (parts[i][2]) g.grip(x - 4, 90, w + 8, 14, { up: parts[i][2], travel: parts[i][3] }); // in a window: the word is its switch
    x += w + 16;
  }
}
// the last strum, from each string's pick time: the strings picked together with the
// newest one (within a strum's reach: six strings at Roll's gap), when the newest was
// less than 3 s ago
function lastStrum(v, LS) {
  if (!LS) return null;
  var tmin = 1e9, s, grp = [];
  for (s = 0; s < 6; s++) if (LS.s[s].t >= 0 && LS.s[s].t < tmin) tmin = LS.s[s].t;
  if (tmin >= 3) return null;
  var win = Math.max(0.25, 6 * raw(v, "roll", 0) / 1000 + 0.05);
  for (s = 0; s < 6; s++) { var S = LS.s[s]; if (S.t >= 0 && S.t - tmin <= win) grp.push([S.t, s, S.up]); }
  grp.sort(function (a, b) { return b[0] - a[0]; }); // the earliest pick first
  return { grp: grp, n: grp.length, span: grp[0][0] - grp[grp.length - 1][0], up: grp[0][2] };
}

function panel(g, v) {
  var seg = !!v.$segmode, t = v.$touched || "", cfg = clamp(Math.round(raw(v, "pickup", 4)), 0, 10);
  var LS = liveStrings(v), ST = stringsNow(v, LS);
  g.layer("hatchet|" + (seg ? 1 : 0) + "|" + cfg, function () { panelGround(g, seg, cfg); });
  g.text(112, 14, txt(v, "preset_name").toUpperCase(), GOLD, -1, 600);
  var ps = v.$pages || [];
  if (!seg && ps.length > 1) g.text(952, 14, ((v.$page || 0) + 1) + "/" + ps.length, LEG, 1);
  drawPickups(PG, g, cfg, t === "pickup");
  var sa = drawHandAndPickZone(PG, g, v, LS, t);
  // in a window: the pick's travel, dragged along it (toward the neck, to the left, as it rises)
  g.grip(openX(PG, 0.30), 20, openX(PG, 0.07) - openX(PG, 0.30), 13, { across: "pickpos", travel: -(openX(PG, 0.07) - openX(PG, 0.30)) });
  g.text(Math.min(sa, X24 + 120) - 6, MARK_Y, "PICK", SEC.pick, 1);
  drawStrings(PG, g, v, LS || { ls: -1 }, ST, t);
  drawPalm(PG, g, v, LS, t === "mute" || t === "mute_dep");
  controls(g, v, cfg, t);
  stateLine(g, v, LS, t);
  encoderRow(g, v, seg);
}

// Hatchet's own pages (its ui_hierarchy)
var PAGES = [
  { label: "Hatchet", keys: ["pickup", "tone", "bright", "loose", "pickpos", "sustain", "strike", "gain"] },
  { label: "Strum", keys: ["stroke", "strum", "strum_spd", "strum_rng", "up_rng", "roll", "drones"] },
  { label: "Muting", keys: ["mute", "mute_dep", "dead", "choke"] },
  { label: "Left Hand", keys: ["legato", "handpos", "position", "vib", "vib_rate", "vib_dly", "noise", "slide_ms"] },
  { label: "Pick", keys: ["strike", "vel_bite", "depth", "ring"] },
  { label: "MIDI", keys: ["pw_range", "sens", "bend_to"] }
];
var ALL = ["pickup", "tone", "bright", "loose", "pickpos", "sustain", "strike", "gain", "stroke", "strum", "strum_spd", "strum_rng",
  "up_rng", "roll", "drones", "mute", "mute_dep", "dead", "choke", "legato", "handpos", "position", "vib", "vib_rate", "vib_dly",
  "noise", "slide_ms", "vel_bite", "depth", "ring", "pw_range", "sens", "bend_to"];

// the names in the row under a band screen and on Pung's own pages, short enough to stand whole
var SHORT = { strum_spd: "SPEED", strum_rng: "RANGE", up_rng: "UP RANGE", vel_bite: "BITE", mute_dep: "DEPTH", pickpos: "PICK POS",
  bright: "BRIGHT", depth: "DEPTH", strike: "PICK HARD", vib_rate: "VIB RATE", vib_dly: "VIB DELAY", slide_ms: "SLIDE",
  pw_range: "BEND RNG", bend_to: "BEND", handpos: "HAND POS" };
push.short(function (key) { return SHORT[key]; });
push.theme({ ground: GROUND, panel: KNOB, ink: INK, dim: LEG, rule: BLACK, faint: FAINT, accent: VIOLET_L, knob: "pointer" });
push.compartment({
  id: "panel", label: "Panel", front_panel: true,
  segments: [
    { id: "midi", label: "MIDI", rect: [4, 21, 54, 82], keys: ["pw_range", "sens", "bend_to"] },
    { id: "left", label: "Left Hand", rect: [60, 21, 588, 82], keys: ["legato", "handpos", "position", "vib", "vib_rate", "vib_dly", "noise", "slide_ms"],
      assign: ["", "", "", "vib", "vib_rate", "vib_dly", "noise", "slide_ms"] },
    { id: "pick", label: "Pick", rect: [650, 21, 160, 9], keys: ["pickpos", "strike", "vel_bite", "depth", "loose"] },
    { id: "strum", label: "Strum", rect: [650, 33, 160, 70], keys: ["stroke", "strum", "strum_spd", "strum_rng", "up_rng", "roll", "drones"],
      assign: ["", "", "strum_spd", "", "", "roll", ""] },
    { id: "ring", label: "Mute", rect: [812, 21, 54, 82], keys: ["mute", "mute_dep", "dead", "choke", "sustain", "ring"],
      assign: ["", "mute_dep", "", "choke", "sustain", "ring"] },
    { id: "pickups", label: "Pickups", rect: [866, 21, 90, 82], keys: ["pickup", "tone", "bright", "gain"],
      assign: ["", "tone", "bright", "gain"] }
  ],
  pages: PAGES,
  extra_keys: ["preset_name", "octave_transpose"].concat(ALL),
  live_keys: ["live_strings"],
  screen: panel
});

// ---- STRUM: the last strum as it crossed the strings; how long a string rings and what stops it --
push.compartment({
  id: "strum", label: "Strum",
  pages: [{ label: "Strum", keys: ["stroke", "strum", "strum_spd", "strum_rng", "up_rng", "roll", "drones"] },
    { label: "Ring", keys: ["sustain", "ring", "mute", "mute_dep", "dead", "choke"] }],
  extra_keys: ["vel_bite", "position", "handpos"],
  live_keys: ["live_strings"],
  screen: function (g, v) {
    var t = v.$touched || "", LS = liveStrings(v), s, i;
    g.layer("b-strum", function () {
      g.fill(0, 0, g.w, g.h, GROUND);
      tag(g, 4, 1, "THE STRUM ACROSS THE STRINGS", MINT);
      tag(g, 600, 1, "HOW LONG A STRING RINGS", SKY);
    });
    // the six strings, high on top; each string's pick at its moment
    var x0 = 34, x1 = 580, yy = function (s) { return 80 - s * 12; };
    for (s = 0; s < 6; s++) {
      g.fill(x0, yy(s), x1 - x0, OPEN[s] < 53 ? 2 : 1, OPEN[s] < 53 ? WOUND : NICKEL);
      g.text(24, yy(s) + 3, SNAME[s], LEG, 0);
    }
    var st = lastStrum(v, LS), pts = [], hot = t === "strum_spd" || t === "roll" || t === "stroke" || t === "strum", label;
    if (st && st.n >= 2) {
      var span = Math.max(0.02, st.span), t0 = st.grp[0][0];
      for (i = 0; i < st.n; i++) pts.push(x0 + 10 + (x1 - x0 - 20) * (t0 - st.grp[i][0]) / span, yy(st.grp[i][1]));
      label = "THE LAST STRUM, " + (st.up ? "UP" : "DOWN") + ": " + Math.round(st.span * 1000) + " MS";
    } else if (on(v, "strum")) {
      var gap = gapMs(v, 100 / 127, false);
      for (s = 0; s < 6; s++) pts.push(x0 + 10 + (x1 - x0 - 20) * s / 5, yy(s));
      label = "AT VELOCITY 100: " + (Math.round(gap * 10) / 10) + " MS A STRING, " + Math.round(gap * 5) + " MS IN ALL";
    } else {
      for (s = 0; s < 6; s++) pts.push(x0 + 10, yy(s));
      label = "STRUM OFF: A CHORD SOUNDS AT ONCE";
    }
    if (pts.length > 2) g.poly(pts, 2, hot ? "slot" : MINT);
    for (i = 0; i < pts.length; i += 2) g.dot(pts[i], pts[i + 1], 3.5, hot ? "slot" : INK);
    if (g.measure(label) <= 360) g.text(x1, 10, label, hot ? "slot" : INK, 1);
    // how long the last string rings, held and let go (10 ms .. 60 s)
    var sl = LS && LS.ls >= 0 ? LS.ls : 0, S = LS ? LS.s[sl] : null, k = S && S.k >= 0 ? S.k : OPEN[sl];
    var R = ringOf(v, sl, k, on(v, "mute") ? raw(v, "mute_dep", 48) / 100 : 0, on(v, "dead") ? 1 : 0);
    var tx0 = 600, tx1 = 944, hh = t === "sustain", rh = t === "ring", hm = t === "mute" || t === "mute_dep" || t === "dead";
    function tX(q) { return tx0 + (tx1 - tx0) * clamp(Math.log(q / 0.01) / Math.log(6000), 0, 1); }
    g.text(tx1, 10, noteName(k) + " ON " + (sl === 5 ? "HIGH E" : sl === 0 ? "LOW E" : SNAME[sl]), LEG, 1);
    g.text(tx0, 26, "HELD" + (on(v, "mute") ? ", PALM MUTED" : "") + (on(v, "dead") ? ", DEAD" : ""), hh || hm ? "slot" : LEG, -1);
    g.text(tx1, 26, secs(R.held), hh ? "slot" : INK, 1);
    g.fill(tx0, 30, Math.max(2, tX(R.held) - tx0), 6, hh || hm ? "slot" : SKY);
    g.text(tx0, 48, "LET GO", rh ? "slot" : LEG, -1); g.text(tx1, 48, secs(R.rel), rh ? "slot" : INK, 1);
    g.fill(tx0, 52, Math.max(2, tX(R.rel) - tx0), 6, rh ? "slot" : CORAL);
    g.fill(tx0, 64, tx1 - tx0, 1, RULE);
    var marks = [[0.01, "10 MS"], [0.1, "0.1 S"], [1, "1 S"], [10, "10 S"], [60, "60 S"]];
    for (i = 0; i < marks.length; i++) {
      var mxx = tX(marks[i][0]);
      g.fill(mxx, 63, 1, 3, RULE);
      g.text(mxx, 75, marks[i][1], LEG, i === 0 ? -1 : i === marks.length - 1 ? 1 : 0);
    }
  }
});

// ---- PICKUPS: where the pickups listen on every string, and what the last string makes of it ------
var BG = { nut: 26, br: 512, end: 540, y: function (s) { return 74 - s * 9; } };
push.compartment({
  id: "pickups", label: "Pickups",
  pages: [{ label: "Pickups", keys: ["pickup", "tone", "bright", "pickpos", "loose", "strike", "sustain", "gain"] }],
  extra_keys: ["vel_bite", "depth", "mute", "mute_dep", "dead", "ring", "position", "handpos"],
  live_keys: ["live_strings"],
  screen: function (g, v) {
    var t = v.$touched || "", cfg = clamp(Math.round(raw(v, "pickup", 4)), 0, 10), LS = liveStrings(v), ST = stringsNow(v, LS), i;
    g.layer("b-pu|" + cfg, function () {
      g.fill(0, 0, g.w, g.h, GROUND);
      tag(g, 4, 1, "THE STRINGS AND THE PICKUPS", GOLD);
      tag(g, 560, 1, "WHAT THE LAST STRING SOUNDS", GOLD);
      guitarGround(BG, g, cfg);
    });
    drawPickups(BG, g, cfg, t === "pickup");
    drawStrings(BG, g, v, LS || { ls: -1 }, ST, t);
    drawPalm(BG, g, v, LS, t === "mute");
    g.text(276, 10, PICKUPS[cfg].toUpperCase(), t === "pickup" ? "slot" : GOLD, -1);
    // the last string's harmonics through where it was picked, the pickups, their
    // resonance and the tone; the tone as Pung's filter, the sound live behind it
    var s = LS && LS.ls >= 0 ? LS.ls : 0, S = LS ? LS.s[s] : null, k = S && S.k >= 0 ? ST[s].k : OPEN[s];
    var pO = S && S.p > 0 ? S.p : pickOpen(v, 0), fc = toneHz(raw(v, "tone", 85) / 100);
    var fx = 556, fw = 396, fy = 14, fh = 70;
    g.filter(fx, fy, fw, fh, { cutoff: "tone", type: "LP 6 dB", at: Math.log(fc / 20) / Math.log(1000), color: GOLD });
    var x0 = fx + 6, x1 = fx + fw - 6, top = fy + 6, base = fy + fh - 6, f0 = keyHz(k);
    var bars = cached("pu|" + [cfg, s, k.toFixed(2), pO.toFixed(4), fc.toFixed(0)].join("|"), function () {
      var out = [], ref = -1e9, n, db = [];
      for (n = 1; n <= 40 && n * f0 < 20000; n++) { db.push(harmonicsDb(v, cfg, s, k, pO, fc, n)); if (db[n - 1] > ref) ref = db[n - 1]; }
      for (n = 1; n <= db.length; n++) {
        var lv = clamp(1 + (db[n - 1] - ref) / 48, 0, 1);
        out.push([x0 + (x1 - x0) * Math.log(n * f0 / 20) / Math.log(1000), lv]);
      }
      return out;
    });
    var hot = t === "pickpos" || t === "pickup" || t === "loose";
    for (i = 0; i < bars.length; i++) if (bars[i][1] > 0) g.fill(bars[i][0] - 1, base - bars[i][1] * (base - top), 2, bars[i][1] * (base - top), hot ? "slot" : GOLD);
    g.text(fx + 6, fy + 12, noteName(k) + " ON THE " + SNAME[s] + " STRING, 48 DB", LEG, -1);
    g.text(x1, fy + 12, "TONE " + hzTxt(fc) + "  COIL " + hzTxt(PU_HZ[cfg]), t === "tone" ? "slot" : INK, 1);
  }
});
