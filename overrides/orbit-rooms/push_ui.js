// Orbit Rooms (OnjMusic; AGPL-3.0): a sound placed around you, or moving around you, in a room.
// An overlay shipped with Pung (the module ships no push_ui.js).
//
// The screen shows where the sound is around you (its path, its place, the room), which eight
// knobs cannot. One front panel in the plugin's own look (its editor is JUCE's dark slate with white
// text and the blue of its sliders; an accessibility-first plugin: every state is said, not only drawn).
// One title says what moves the sound and in which room; below it, largest, the field:
//
//   the floor around you from above, you in it with headphones on or two speakers ahead (the
//   listening mode). While a path moves the sound, the half ahead (no path goes behind you): the
//   path the engine moves it along, from its own equations, and the sound itself where the engine
//   has it NOW (live_position, from Pung's fork of the module) with the way it came. A fixed place:
//   the whole floor, and its height from the side beside it. The angle, the distance and the pitch
//   Doppler gives it now, large, in the sound's colour.
//   Beside it one figure of the path over time: the distance and the Doppler pitch, the sound's
//   place in it; and the room's answer to a click (its echogram): the direct sound, the early
//   reflections at their times and levels, the tail falling at the room's decay, lows and highs.
//   Width, mix and gain, and the choices, are in the encoder row under it: nothing is said twice.
//
// Everything is the engine's own arithmetic (Source/Engine.h, Model.h), never a guess:
//
// - The engine places a sound by four cues: pan (-1..1, a sine law), distance (0..1: level down by
//   0.34 x distance x Dist, a little toward its head-shadow filter), rear and height (tone, with
//   headphones only). Fixed: pan = 0.94 sin(azimuth) cos(elevation), distance = Source distance,
//   rear = max(0, -cos(azimuth)), height = sin(elevation). A path: pan = x depth 0.0094, distance =
//   away depth 0.0094, rear = height = 0, so every path stays ahead of you: the field draws a cue
//   set where a fixed place with the same cues would stand (lateral = pan / 0.94, ahead =
//   sqrt(1 - lateral^2), the radius by distance). The same sound is the same place.
// - The paths (x, away over a cycle's phase): Circular sin a, .5 - .5 cos a; Fly-by
//   .72 sin a - .27 sin 2a, .5 + .5 cos a; Zigzag .88 (1 - 4 |phase - .5|), .5 + .5 cos 2a; Meander
//   .65 sin(a/2 + pi (leg mod 2)) + .28 sin 2a, .45 + .22 cos a (two cycles a figure); Random glides
//   (smoothstep) from a hashed place to the next each cycle (the engine's own hash: the places to
//   come are known); Figure Eight .9 sin 2a, .5 - .48 cos a; Pendulum sin a, .12 + .72 x^2; Breathing
//   Orbit b sin a, .5 - .5 b cos a with b = .67 + .30 cos(a/2 + pi (leg mod 2)).
// - Doppler: the direct sound is delayed by distance x Doppler x 19 ms, so its pitch is
//   1 - (how fast that delay grows): 1 - 0.019 Doppler depth' speed d(away)/d(phase).
// - The rooms (the plugin's table, after the Nokia N86's): first reflection earlyMs x Size, its
//   taps at 1, 1.19, 1.63 and 2.11 of it (levels 1, .62, .39, .53 x .33 x 10^((room+early mB)/2000)
//   x Early); the tail from lateMs x Size through four lines of 29.7..43.7 ms x Size, falling 60 dB
//   in decay x Decay scale, its highs in that x max(.06, trebleDecay (1 - .68 Damping)).

// ---- the plugin's look (JUCE's dark scheme, as its editor draws) ---------------------------------
var GROUND = "#323e44", WELL = "#263238", DEEP = "#1d272b", LINE = "#3f4f56", RULE = "#56676e";
var OUTLINE = "#8e989b", SOFT = "#c3ccd0", INK = "#ffffff", BLUE = "#42a2c8", BLUE_D = "#2c5668", BLUE_F = "#2a4350";
var HEAD = "#d7dee1", LABEL = "#a9b5ba"; // LABEL: small names, light enough for the Push's darker screen
function hex2(n) { var s = Math.round(Math.max(0, Math.min(255, n))).toString(16); return s.length < 2 ? "0" + s : s; }
function mixHex(a, b, f) { // a toward b by f (16-bit colour: no alpha, a fade is a mix)
  var A = [parseInt(a.substr(1, 2), 16), parseInt(a.substr(3, 2), 16), parseInt(a.substr(5, 2), 16)];
  var B = [parseInt(b.substr(1, 2), 16), parseInt(b.substr(3, 2), 16), parseInt(b.substr(5, 2), 16)];
  return "#" + hex2(A[0] + (B[0] - A[0]) * f) + hex2(A[1] + (B[1] - A[1]) * f) + hex2(A[2] + (B[2] - A[2]) * f);
}
var MODC = "#3cc8e6"; // Pung's modulation colour: what the sound does now
var TRAIL = [];
for (var ti = 0; ti < 8; ti++) TRAIL.push(mixHex(MODC, WELL, 0.25 + ti * 0.09));

// ---- the module's words ------------------------------------------------------------------------
var MOTIONS = ["Still", "Circular", "Fly-by", "Zigzag", "Meander", "Random"];
var LISTEN = ["Speakers", "Headphones"];
var ROOMS = ["Off", "Living Room", "Cave", "Railway Station", "Forest", "Duct", "Underwater"];
var PLACES = ["Motion", "Fixed", "Extra curve"];
var CURVES = ["Figure Eight", "Pendulum", "Breathing Orbit"];
var OPTS = { motion: MOTIONS, listening: LISTEN, room: ROOMS, placement: PLACES, extra_curve: CURVES };
// the rooms: decaySeconds, earlyMs, lateMs, earlyMb, lateMb, roomMb, trebleMb, trebleDecay, density
var SPACES = [
  [0.50, 3, 4, -1376, -1104, -1000, -6000, 0.10, 1], [0.50, 3, 4, -1376, -1104, -1000, -6000, 0.10, 1],
  [2.91, 15, 22, -602, -302, -1000, 0, 1.30, 1], [3.92, 20, 29, -1230, -2, -1000, -500, 0.70, 1],
  [1.49, 50, 10, -2560, -613, -1000, -3300, 0.54, 1], [2.81, 14, 21, 429, 648, -1000, -1000, 0.14, 0.60],
  [1.49, 7, 11, -449, 1700, -1000, -4000, 0.10, 1]];
var LINES = [0.0297, 0.0371, 0.0411, 0.0437];

// names in the encoder row: the module's, a shorter one where the long does not fit
var NAMES = {
  motion: ["MOTION"], speed: ["SPEED"], depth: ["MOTION DEPTH", "DEPTH"], doppler: ["DOPPLER"],
  listening: ["LISTENING MODE", "LISTENING"], width: ["STEREO WIDTH", "WIDTH"], mix: ["EFFECT MIX", "MIX"],
  output: ["OUTPUT GAIN", "OUTPUT"], room: ["ROOM"], room_mix: ["ROOM MIX"], size: ["ROOM SIZE", "SIZE"],
  decay: ["DECAY SCALE", "DECAY"], early: ["EARLY REFLECTIONS", "REFLECTIONS"], tail: ["REVERB TAIL", "TAIL"],
  damping: ["HIGH DAMPING", "DAMPING"], distance: ["DISTANCE EFFECT", "DIST EFFECT"], placement: ["PLACEMENT"],
  azimuth: ["AZIMUTH"], source_distance: ["SOURCE DISTANCE", "SOURCE DIST"], elevation: ["ELEVATION"],
  extra_curve: ["EXTRA CURVE", "CURVE"]
};
var CENTRED = { azimuth: 1, elevation: 1 }; // drawn from the middle: minus is left (below), plus right (above)

// ---- values --------------------------------------------------------------------------------------
function known(v, k) { return !!(v[k] && v[k].known); }
function clamp(x, a, b) { return x < a ? a : (x > b ? b : x); }
function lerp(a, b, t) { return a + (b - a) * t; }
function num(v, k, d) { if (!known(v, k)) return d; var n = parseFloat(v[k].value); return isNaN(n) ? d : n; }
function pick(v, k, d) { // an enum, by its number or its name
  if (!known(v, k)) return d;
  var s = String(v[k].value), n = parseFloat(s);
  if (!isNaN(n)) return Math.round(n);
  var i = (OPTS[k] || []).indexOf(s);
  return i >= 0 ? i : d;
}
// where the sound has a control now (Pung's own modulation moves it), else the knob
function eff(v, k, d) {
  var e = v[k];
  if (e && e.known && typeof e.now === "number" && e.max > e.min) return e.min + e.now * (e.max - e.min);
  return num(v, k, d);
}
function signed(n) { return (n > 0 ? "+" : "") + n; }
function fmt(k, x) {
  if (OPTS[k]) { var o = OPTS[k][clamp(Math.round(x), 0, OPTS[k].length - 1)]; return [o.toUpperCase(), ""]; }
  switch (k) {
  case "speed": return [x.toFixed(2), "HZ"];
  case "output": var r = Math.round(x * 10) / 10; return [(r > 0 ? "+" : "") + r.toFixed(1), "DB"];
  case "azimuth": case "elevation": return [signed(Math.round(x)), "DEG"];
  }
  return [String(Math.round(x)), "%"];
}
function val(v, k) { return known(v, k) ? (fmt(k, OPTS[k] ? pick(v, k, 0) : num(v, k, 0))) : ["--", ""]; }
push.display(function (key, raw) {
  if (key !== "azimuth" && key !== "elevation") return; // the module's units read well; degrees signed
  var n = parseFloat(raw);
  if (isNaN(n)) return;
  return { value: signed(Math.round(n)), unit: "DEG" };
});

// the engine's place now (live_position, Pung's fork): its own cues, as the last block left them
function livePos(v) {
  if (!known(v, "live_position")) return null;
  try {
    var o = JSON.parse(String(v.live_position.value));
    return typeof o.pan === "number" ? o : null;
  } catch (e) { return null; }
}

// ---- the engine's paths --------------------------------------------------------------------------
var TAU = 2 * Math.PI;
function hashPos(seg) { // positionFor: repeatable places, the engine's integer hash
  var x = (seg + 0x9e3779b9) >>> 0;
  x = Math.imul(x ^ (x >>> 16), 0x7feb352d) >>> 0;
  x = Math.imul(x ^ (x >>> 15), 0x846ca68b) >>> 0;
  return ((x ^ (x >>> 16)) >>> 8) / 8388607.5 - 1;
}
// fam 0: Motion's paths (kind 1..5), fam 1: the extra curves (kind 0..2); leg, phase 0..1
function pathAt(fam, kind, leg, ph) {
  var a = TAU * ph, x = 0, away = 0, odd = ((leg % 2) + 2) % 2;
  if (fam === 1) {
    if (kind === 0) { x = 0.9 * Math.sin(2 * a); away = 0.5 - 0.48 * Math.cos(a); }
    else if (kind === 1) { x = Math.sin(a); away = 0.12 + 0.72 * x * x; }
    else { var b = 0.67 + 0.30 * Math.cos(0.5 * a + odd * Math.PI); x = b * Math.sin(a); away = 0.5 - 0.5 * b * Math.cos(a); }
  } else if (kind === 1) { x = Math.sin(a); away = 0.5 - 0.5 * Math.cos(a); }
  else if (kind === 2) { x = 0.72 * Math.sin(a) - 0.27 * Math.sin(2 * a); away = 0.5 + 0.5 * Math.cos(a); }
  else if (kind === 3) { x = 0.88 * (1 - 4 * Math.abs(ph - 0.5)); away = 0.5 + 0.5 * Math.cos(2 * a); }
  else if (kind === 4) { x = 0.65 * Math.sin(a * 0.5 + odd * Math.PI) + 0.28 * Math.sin(2 * a); away = 0.45 + 0.22 * Math.cos(a); }
  else if (kind === 5) {
    var gl = ph * ph * (3 - 2 * ph), L = leg >>> 0;
    x = lerp(hashPos(L), hashPos((L + 1) >>> 0), gl);
    away = 0.5 + 0.35 * lerp(hashPos((L + 129) >>> 0), hashPos((L + 130) >>> 0), gl);
  }
  return [x, away];
}
// how many cycles make the whole figure: Meander and Breathing Orbit alternate their halves
function legsOf(fam, kind) { return (fam === 0 && kind === 4) || (fam === 1 && kind === 2) ? 2 : 1; }

// the mode as the engine reads it: "fixed", "still", or a path {fam, kind}
function modeOf(v) {
  var place = pick(v, "placement", 0), m = pick(v, "motion", 1);
  if (place === 1) return { fixed: true };
  if (m === 0) return { still: true, fam: place === 2 ? 1 : 0, kind: place === 2 ? pick(v, "extra_curve", 0) : 0 };
  return place === 2 ? { fam: 1, kind: clamp(pick(v, "extra_curve", 0), 0, 2) } : { fam: 0, kind: clamp(m, 1, 5) };
}

// ---- the field: a set of cues to a place on it ---------------------------------------------------
// The field is the floor around you seen from above, stretched sideways (left and right are what the
// engine places most strongly: its pan). A path never goes behind you, so while one moves the sound
// the field is the half ahead, you at its foot; a fixed place may be anywhere, so then the whole
// floor, you in its middle, with the height seen from the side beside it.
// G: {cx, cy, rx, ry} the listener and the radii of full distance; distance 0 is just off the head.
var HEADR = 0.13; // where distance 0 stands, of the full radius
var GPATH = { cx: 200, cy: 93, rx: 150, ry: 76 };
var GFIX = { cx: 176, cy: 59, rx: 94, ry: 42 };
var SIDE = { cx: 318, cy: 59, r: 40 }; // the height, from the side: you facing right
function toField(lat, ahead, dist, G) {
  var r = HEADR + clamp(dist, 0, 1) * (1 - HEADR);
  return [G.cx + r * lat * G.rx, G.cy - r * ahead * G.ry];
}
function cueToField(pan, dist, rear, height, G) {
  var lat = clamp(pan / 0.94, -1, 1), cosEl = Math.sqrt(Math.max(0, 1 - height * height));
  var ahead = rear > 1e-4 ? -rear * cosEl : Math.sqrt(Math.max(0, cosEl * cosEl - lat * lat));
  return toField(lat, ahead, dist, G);
}
function pathToField(xy, amount, G) {
  var lat = clamp(xy[0] * amount / 0.94, -1, 1);
  return toField(lat, Math.sqrt(Math.max(0, 1 - lat * lat)), xy[1] * amount, G);
}
function fixedToField(az, dist, el, G) {
  var a = az * Math.PI / 180, e = el * Math.PI / 180;
  return toField(Math.sin(a) * Math.cos(e), Math.cos(a) * Math.cos(e), dist, G);
}
function toSide(dist, el) { // the side view: ahead to the right, up
  var r = (HEADR + clamp(dist, 0, 1) * (1 - HEADR)) * SIDE.r, e = el * Math.PI / 180;
  return [SIDE.cx + r * Math.cos(e), SIDE.cy - r * Math.sin(e)];
}

var CACHE = {}, CACHED = 0;
function cached(key, make) {
  if (CACHE[key]) return CACHE[key];
  if (++CACHED > 96) { CACHE = {}; CACHED = 1; }
  return (CACHE[key] = make());
}
// one leg of a path as points on the field
function legPts(fam, kind, leg, amount, G, n) {
  return cached(["leg", fam, kind, leg, amount.toFixed(4), G.cx, G.cy, n].join("|"), function () {
    var p = [];
    for (var j = 0; j <= n; j++) { var q = pathToField(pathAt(fam, kind, leg, j / n), amount, G); p.push(q[0], q[1]); }
    return p;
  });
}
function ellipse(G, f, from, to, n) { // points along the field's ring at f of full distance, angle from..to
  var p = [], r = HEADR + f * (1 - HEADR);
  for (var j = 0; j <= n; j++) { var a = from + (to - from) * j / n; p.push(G.cx + r * G.rx * Math.cos(a), G.cy - r * G.ry * Math.sin(a)); }
  return p;
}

// ---- the listener: a head from above, ahead up; headphones over it, or two speakers ahead ---------
function listener(g, G, phones, hot) {
  var cx = G.cx, cy = G.cy, c = hot ? "slot" : HEAD;
  g.dot(cx, cy, 8, c);
  g.area([cx - 4, cy - 7, cx, cy - 13, cx + 4, cy - 7], cy - 7, c); // the nose: ahead
  if (phones) {
    var b = hot ? "slot" : BLUE;
    g.arc(cx, cy, 11, Math.PI, Math.PI, 3, b);
    g.fill(cx - 14, cy - 4, 5, 9, b); g.fill(cx + 9, cy - 4, 5, 9, b);
  } else {
    g.fill(cx - 10, cy - 2, 2, 6, c); g.fill(cx + 8, cy - 2, 2, 6, c); // ears
    var s = hot ? "slot" : SOFT;
    for (var i = -1; i <= 1; i += 2) { // the stereo pair, ahead at 30 degrees, as level panning assumes
      var sx = G.cx + i * 0.5 * 0.42 * G.rx, sy = G.cy - 0.866 * 0.42 * G.ry;
      g.fill(sx - 4, sy - 4, 8, 9, s);
      g.dot(sx, sy + 1, 2, WELL);
    }
  }
}

// ---- the panel's ground: what changes only with the kind of field -----------------------------------
function ground(g, seg, fixed, phones) {
  g.fill(0, 0, 960, 160, GROUND);
  g.fill(0, 0, 960, 13, DEEP);
  g.fill(403, 18, 1, 84, LINE); g.fill(643, 18, 1, 84, LINE);
  var G = fixed ? GFIX : GPATH;
  if (fixed) { // the whole floor; on speakers the half behind sounds as the half ahead: shaded
    g.area(ellipse(G, 1, 0, Math.PI, 32), G.cy, WELL);
    g.area(ellipse(G, 1, Math.PI, TAU, 32), G.cy, phones ? WELL : DEEP);
    g.poly(ellipse(G, 1, 0, TAU, 64), 1, LINE);
    g.poly(ellipse(G, 0.5, 0, TAU, 48), 1, LINE);
    g.fill(G.cx - G.rx, G.cy, 2 * G.rx, 1, LINE); g.fill(G.cx, G.cy - G.ry, 1, 2 * G.ry, LINE);
    // the side view: the height
    g.arc(SIDE.cx, SIDE.cy, SIDE.r, -Math.PI / 3, 2 * Math.PI / 3, 1, LINE);
    g.fill(SIDE.cx, SIDE.cy, SIDE.r + 4, 1, LINE);
    g.dot(SIDE.cx, SIDE.cy, 5, HEAD);
    g.fill(SIDE.cx + 4, SIDE.cy - 2, 4, 3, HEAD); // facing ahead
  } else { // the half ahead: where every path stays
    g.area(ellipse(G, 1, 0, Math.PI, 48), G.cy, WELL);
    g.poly(ellipse(G, 1, 0, Math.PI, 48), 1, LINE);
    g.poly(ellipse(G, 0.5, 0, Math.PI, 32), 1, LINE);
    g.fill(G.cx - G.rx, G.cy, 2 * G.rx, 1, LINE); g.fill(G.cx, G.cy - G.ry, 1, G.ry, LINE);
  }
  g.text(G.cx - G.rx - 3, G.cy + 3, "L", LABEL, 1); g.text(G.cx + G.rx + 4, G.cy + 3, "R", LABEL, -1);
  // the echogram's grid: 10 ms, 100 ms, 1 s; -20 and -40 dB
  for (var d = 1; d <= 3; d++) g.fill(ex(Math.pow(10, d)), EY0, 1, EY1 - EY0, LINE);
  g.fill(EX0, ey(-20), EX1 - EX0, 1, DEEP); g.fill(EX0, ey(-40), EX1 - EX0, 1, DEEP);
  g.fill(EX0, EY1, EX1 - EX0, 1, RULE);
  g.text(ex(10) + 3, EY0 + 8, "10 MS", LABEL, -1); g.text(ex(100) + 3, EY0 + 8, "100 MS", LABEL, -1); g.text(ex(1000) + 3, EY0 + 8, "1 S", LABEL, -1);
  // the encoder row
  g.fill(0, 104, 960, 56, WELL);
  g.fill(0, 104, 960, 1, LINE);
  for (var c = 1; c < 8; c++) g.fill(c * 120, 110, 1, seg ? 30 : 44, LINE);
}

// a number a musician reads at arm's length: its name small, the number large, in the sound's colour
function reading(g, x, y, label, value, unit, col, align) {
  g.text(x, y - 15, label, LABEL, align);
  var w = g.measure(value, "value"), uw = unit ? g.measure(unit) + 4 : 0;
  var x0 = align < 0 ? x : x - w - uw;
  g.value(x0, y, value, col, -1);
  if (unit) g.text(x0 + w + 4, y, unit, col === "slot" ? "slot" : LABEL, -1);
}

// ---- the field ----------------------------------------------------------------------------------------
function field(g, v, t, M, L) {
  var phones = pick(v, "listening", 1) === 1, amount = eff(v, "depth", 90) * 0.0094, G = M.fixed ? GFIX : GPATH;
  var hotPath = t === "motion" || t === "extra_curve" || t === "depth" || t === "placement", i;
  // the path: the whole figure, the leg the sound is on bright; Random: where it glides next
  if (!M.fixed && !M.still && known(v, "depth")) {
    var legs = legsOf(M.fam, M.kind), leg = L ? L.leg : 0;
    if (M.fam === 0 && M.kind === 5) {
      for (i = 2; i >= -1; i--) {
        if (leg + i < 0) continue;
        g.poly(legPts(0, 5, leg + i, amount, G, 32), i === 0 ? 3 : 1.5, i === 0 ? (hotPath ? "slot" : INK) : i === 1 ? LABEL : RULE);
      }
      for (i = 1; i <= 3; i++) {
        var wp = pathToField(pathAt(0, 5, leg + i, 0), amount, G);
        g.arc(wp[0], wp[1], 3.5, 0, TAU, 1.5, i === 1 ? SOFT : LABEL);
      }
    } else {
      for (i = legs - 1; i >= 0; i--) {
        var lp = legs === 2 ? (leg + i) % 2 : 0;
        g.poly(legPts(M.fam, M.kind, lp, amount, G, 64), i === 0 ? 3 : 1.5, hotPath ? "slot" : i === 0 ? INK : LABEL);
      }
    }
  }
  // a fixed place, from its knobs: the ray from you and a ring where it stands; its height beside
  var az = eff(v, "azimuth", 0), rng = eff(v, "source_distance", 0) / 100, el = eff(v, "elevation", 0);
  if (M.fixed && known(v, "azimuth")) {
    var p = fixedToField(az, rng, el, G), hotA = t === "azimuth", hotD = t === "source_distance", hotE = t === "elevation";
    if (hotD) g.poly(ellipse(G, rng, 0, TAU, 48), 2, "slot");
    g.line(G.cx, G.cy, p[0], p[1], hotA ? 3 : 1.5, hotA ? "slot" : LABEL);
    g.arc(p[0], p[1], 7, 0, TAU, 2.5, hotA || hotD || hotE || hotPath ? "slot" : INK);
    var s = toSide(rng, el);
    g.line(SIDE.cx, SIDE.cy, s[0], s[1], hotE ? 3 : 1.5, hotE ? "slot" : LABEL);
    g.arc(s[0], s[1], 7, 0, TAU, 2.5, hotE || hotD ? "slot" : INK);
  }
  listener(g, G, phones, t === "listening" || t === "width" || t === "mix" || t === "output");
  // the sound now, where the engine has it, and the way it came (the same path, a frame apart)
  if (L) {
    if (!M.fixed && !M.still) {
      var sp = eff(v, "speed", 0.29), legsN = legsOf(M.fam, M.kind);
      for (var k = 7; k >= 0; k--) {
        var ph = L.phase - (k + 1) * sp / 30, lg = L.leg;
        while (ph < 0) { ph += 1; lg -= 1; }
        if (lg < 0 && M.kind === 5) continue;
        var q = pathToField(pathAt(M.fam, M.kind, legsN === 2 ? ((lg % 2) + 2) % 2 : lg, ph), amount, G);
        g.dot(q[0], q[1], 2 + 0.4 * (7 - k), TRAIL[k]);
      }
    }
    var sounding = !(v.$live && v.$live.known) || (v.$live.level || 0) > 0.0005;
    var dots = [cueToField(L.pan, L.distance, L.rear, L.height, G)];
    if (M.fixed) dots.push(toSide(L.distance, Math.asin(clamp(L.height, -1, 1)) * 180 / Math.PI));
    for (i = 0; i < dots.length; i++) {
      g.dot(dots[i][0], dots[i][1], 8, "#000000");
      if (sounding) g.dot(dots[i][0], dots[i][1], 6, MODC);
      else g.arc(dots[i][0], dots[i][1], 5, 0, TAU, 2.5, MODC); // no sound comes in: where it would be heard
    }
  }
  // the numbers a musician needs: the angle and distance, the pitch Doppler gives it now (the engine's, live;
  // a fixed place's from its knobs). A fixed place's knob turned while a path moves it says it does nothing.
  var angle = "--", dist = "--", colN = M.fixed ? INK : MODC;
  if (M.fixed) {
    if (known(v, "azimuth")) angle = signed(Math.round(az));
    if (known(v, "source_distance")) dist = String(Math.round(rng * 100));
  } else if (L) {
    angle = signed(Math.round(Math.asin(clamp(L.pan / 0.94, -1, 1)) * 180 / Math.PI));
    dist = String(Math.round(L.distance * 100));
  }
  var aCol = t === "azimuth" ? "slot" : colN, dCol = t === "source_distance" || t === "distance" ? "slot" : colN;
  if (!M.fixed && (t === "azimuth" || t === "source_distance" || t === "elevation")) {
    g.text(8, 26, "ONLY WITH FIXED", "slot", -1);
    g.text(8, 37, "PLACEMENT", "slot", -1);
  } else {
    reading(g, 8, 37, "ANGLE", angle, angle === "--" ? "" : "DEG", aCol, -1);
    var dUnit = dist === "--" ? "" : "%";
    reading(g, 8, 68, "DISTANCE", dist, dUnit, dCol, -1);
  }
  if (M.fixed) {
    var eTxt = known(v, "elevation") ? signed(Math.round(el)) : "--";
    reading(g, 398, 98, "HEIGHT", eTxt, eTxt === "--" ? "" : "DEG", t === "elevation" ? "slot" : INK, 1);
  }
  // the sound's level at this distance as the Dist effect makes it, while its knobs are under a finger
  // (in the pitch's place: the one number the hand is asking about then)
  if ((t === "distance" || t === "source_distance") && known(v, "distance")) {
    var dd = M.fixed ? rng : (L ? L.distance : 1), D = eff(v, "distance", 45) / 100;
    reading(g, 398, 37, "LEVEL HERE", (20 * Math.log(1 - 0.34 * dd * D) / Math.LN10).toFixed(1), "DB", "slot", 1);
  } else if (!M.fixed && L && !M.still && eff(v, "doppler", 0) > 0) {
    reading(g, 398, 37, "PITCH", signed(Math.round(L.cents)), "CENTS", t === "doppler" ? "slot" : MODC, 1);
  }
}

// ---- motion: one figure's distance and Doppler pitch, and where the sound is in it --------------------
var TX0 = 410, TX1 = 636, TY0 = 30, TY1 = 98;
function motion(g, v, t, M, L) {
  var tw = TX1 - TX0;
  g.fill(TX0, TY1, tw, 1, RULE);
  var amount = eff(v, "depth", 90) * 0.0094, sp = eff(v, "speed", 0.29), dop = eff(v, "doppler", 0) / 100;
  if (M.fixed || M.still) { // it does not move: the distance stands, the pitch with it (dim)
    var dd = M.fixed ? eff(v, "source_distance", 0) / 100 : 0, yy = TY1 - dd * (TY1 - TY0);
    g.text(TX0, 26, "DISTANCE", RULE, -1);
    g.fill(TX0, Math.round(yy), tw, 2, RULE);
    return;
  }
  var legs2 = M.fam === 0 && M.kind === 5 ? 2 : legsOf(M.fam, M.kind), leg0 = L ? L.leg : 0;
  var base = M.fam === 0 && M.kind === 5 ? leg0 : (legs2 === 2 ? leg0 - (((leg0 % 2) + 2) % 2) : 0);
  var curves = cached(["tl", M.fam, M.kind, base, amount.toFixed(4), sp.toFixed(3), dop.toFixed(3)].join("|"), function () {
    var dist = [], pitch = [], n = 80, peak = 0, k;
    for (k = 0; k <= n; k++) {
      var u = k / n * legs2, lg = base + Math.min(legs2 - 1, Math.floor(u)), ph = u - (lg - base);
      var a = pathAt(M.fam, M.kind, lg, ph), e = 1e-3, pa = Math.max(0, ph - e), pb = Math.min(1, ph + e);
      var dAway = (pathAt(M.fam, M.kind, lg, pb)[1] - pathAt(M.fam, M.kind, lg, pa)[1]) / (pb - pa);
      var ratio = Math.max(0.01, 1 - 0.019 * dop * amount * sp * dAway), cents = 1200 * Math.log(ratio) / Math.LN2;
      dist.push(a[1] * amount); pitch.push(cents); peak = Math.max(peak, Math.abs(cents));
    }
    var dp = [TX0, TY1], pp = [], mid = (TY0 + TY1) / 2, half = (TY1 - TY0) / 2 - 2;
    for (k = 0; k <= n; k++) {
      var xx = TX0 + tw * k / n;
      dp.push(xx, TY1 - dist[k] * (TY1 - TY0));
      if (peak >= 0.5) pp.push(xx, mid - pitch[k] / peak * half);
    }
    dp.push(TX1, TY1);
    return { dist: dp, line: dp.slice(2, dp.length - 2), pitch: pp };
  });
  g.area(curves.dist, TY1, BLUE_F);
  g.poly(curves.line, 2, t === "depth" ? "slot" : BLUE);
  g.text(TX0, 26, "DISTANCE", t === "depth" ? "slot" : BLUE, -1);
  if (curves.pitch.length) {
    g.fill(TX0, (TY0 + TY1) / 2, tw, 1, RULE);
    g.poly(curves.pitch, 2, t === "doppler" ? "slot" : SOFT);
    g.text(TX1, 26, "PITCH", t === "doppler" ? "slot" : SOFT, 1);
  }
  if (legs2 === 2) g.fill(TX0 + tw / 2, TY1 - 4, 1, 5, LABEL); // where the second cycle begins
  var span = legs2 / Math.max(0.01, sp);
  g.text(TX1 - 2, TY1 - 3, (span >= 10 ? Math.round(span) : span.toFixed(1)) + " S", t === "speed" ? "slot" : LABEL, 1);
  if (L) {
    var u = legs2 === 2 ? ((M.fam === 0 && M.kind === 5 ? 0 : ((L.leg % 2) + 2) % 2) + L.phase) / 2 : L.phase;
    var px = Math.round(TX0 + tw * clamp(u, 0, 1));
    g.fill(px, TY0 - 2, 2, TY1 - TY0 + 2, MODC);
    g.dot(px + 1, TY1 - L.distance * (TY1 - TY0), 4, MODC);
  }
}

// ---- the room's answer to a click, as configureRoom sets it -------------------------------------------
// times on a log axis (1 ms .. 10 s), levels against the direct sound (0 to -60 dB)
var EX0 = 652, EX1 = 950, EY0 = 30, EY1 = 98;
function ex(ms) { return EX0 + (EX1 - EX0) * clamp(Math.log(Math.max(ms, 1)) / Math.LN10 / 4, 0, 1); }
function ey(db) { return EY0 + (EY1 - EY0) * clamp(-db / 60, 0, 1); }
function dbOf(a) { return a > 1e-9 ? 20 * Math.log(a) / Math.LN10 : -200; }
function roomModel(v) {
  var room = clamp(pick(v, "room", 0), 0, 6), S = SPACES[room];
  var scale = eff(v, "size", 100) / 100, decay = S[0] * eff(v, "decay", 100) / 100, absorb = eff(v, "damping", 20) / 100;
  var mixA = room === 0 ? 0 : eff(v, "room_mix", 40) / 100, lvl = function (mb) { return Math.pow(10, mb / 2000); };
  var first = S[1] * scale, late = S[2] * scale;
  var early = 0.33 * lvl(S[5] + S[3]) * eff(v, "early", 100) / 100 * mixA;
  var tail = 0.43 * Math.sqrt(lvl(S[5] + S[4])) * eff(v, "tail", 100) / 100 * mixA;
  var tone = clamp(Math.sqrt(lvl(S[6])) * (1 - 0.65 * absorb), 0.07, 1);
  var line0 = 1000 * LINES[0] * scale * (0.72 + 0.28 * S[8]);
  return { room: room, first: first, taps: [[first, early], [first * 1.19, 0.62 * early], [first * 1.63, 0.39 * early], [first * 2.11, 0.53 * early]],
    t0: late + line0, tail: 0.32 * tail, rt: decay, rtHi: decay * Math.max(0.06, S[7] * (1 - 0.68 * absorb)), tone: tone };
}
function secs(s) { return s >= 10 ? String(Math.round(s)) : s.toFixed(s < 1 ? 2 : 1); }
function room(g, v, t) {
  var R = roomModel(v), on = R.room !== 0;
  picto(g, R.room, EX1 - 36, 16, t === "room" ? "slot" : on ? SOFT : LABEL);
  g.fill(EX0, EY0, 2, EY1 - EY0, INK); // the direct sound
  if (!on) { g.text((EX0 + EX1) / 2, 70, "NO ROOM", LABEL, 0); return; }
  var tl = cached(["tail", R.t0.toFixed(2), R.tail.toFixed(6), R.rt.toFixed(3), R.rtHi.toFixed(3), R.tone.toFixed(3)].join("|"), function () {
    var lo = [], hi = [], L0 = dbOf(R.tail), H0 = L0 + dbOf(R.tone), n = 32, k;
    var tEnd = R.t0 + 1000 * R.rt * (L0 + 60) / 60, hEnd = R.t0 + 1000 * R.rtHi * (H0 + 60) / 60;
    for (k = 0; k <= n; k++) {
      var tt = R.t0 + (Math.max(tEnd, R.t0 + 1) - R.t0) * Math.pow(k / n, 2);
      lo.push(ex(tt), ey(L0 - 60 * (tt - R.t0) / (1000 * R.rt)));
      var th = R.t0 + (Math.max(hEnd, R.t0 + 1) - R.t0) * Math.pow(k / n, 2);
      hi.push(ex(th), ey(H0 - 60 * (th - R.t0) / (1000 * R.rtHi)));
    }
    return { lo: lo, hi: hi, area: [ex(R.t0), EY1].concat(lo, [lo[lo.length - 2], EY1]) };
  });
  g.area(tl.area, EY1, BLUE_F);
  g.poly(tl.hi, 1.5, t === "damping" ? "slot" : SOFT);
  g.poly(tl.lo, 2, t === "decay" || t === "tail" || t === "size" || t === "room_mix" ? "slot" : BLUE);
  var hotE = t === "early" || t === "size" || t === "room_mix";
  for (var i = 0; i < 4; i++) {
    var tx = ex(R.taps[i][0]), ty = ey(dbOf(R.taps[i][1]));
    if (ty < EY1) g.fill(tx - 1, ty, 3, EY1 - ty, hotE ? "slot" : INK);
  }
  // how long it rings: the one number of the room a musician turns for
  reading(g, EX0 + 10, 50, "DECAY", secs(R.rt), "S", t === "decay" ? "slot" : INK, -1);
}

// ---- the title: what moves the sound, and where ------------------------------------------------------------
function title(g, v, t, M) {
  var hotP = t === "motion" || t === "extra_curve" || t === "placement";
  var what = M.fixed ? "FIXED PLACE" : M.still ? "STILL" : (M.fam === 1 ? CURVES[M.kind] : MOTIONS[M.kind]).toUpperCase();
  var r = clamp(pick(v, "room", 0), 0, 6), where = r === 0 ? "NO ROOM" : ROOMS[r].toUpperCase();
  var x = 104;
  g.text(x, 10, what, hotP ? "slot" : INK, -1);
  x += g.measure(what) + 8;
  g.dot(x + 1, 6, 1.5, LABEL);
  x += 8;
  g.text(x, 10, where, t === "room" ? "slot" : INK, -1);
  x += g.measure(where) + 16;
  if (known(v, "mix") && num(v, "mix", 100) <= 0) g.text(x, 10, "MIX 0: THE INPUT PASSES DRY", t === "mix" ? "slot" : SOFT, -1);
}

// ---- the room, drawn small --------------------------------------------------------------------------------
function picto(g, room, x, y, c) { // the room, drawn small (34 x 22 from x, y)
  var cx = x + 17;
  switch (room) {
  case 0: g.arc(cx, y + 11, 9, 0, TAU, 1.5, c); g.line(cx - 6, y + 17, cx + 6, y + 5, 1.5, c); break;
  case 1: // a living room: the sofa
    g.fill(x + 7, y + 6, 20, 8, c); g.fill(x + 5, y + 13, 24, 5, c);
    g.fill(x + 3, y + 10, 4, 9, c); g.fill(x + 27, y + 10, 4, 9, c);
    g.fill(x + 6, y + 19, 2, 3, c); g.fill(x + 26, y + 19, 2, 3, c); break;
  case 2: // a cave: the vault and what hangs from it
    g.arc(cx, y + 22, 16, Math.PI, Math.PI, 2, c); g.fill(x, y + 21, 34, 1, c);
    g.area([cx - 8, y + 9, cx - 6, y + 15, cx - 4, y + 8], y + 8, c);
    g.area([cx + 1, y + 6, cx + 3, y + 13, cx + 5, y + 6], y + 6, c);
    g.area([cx - 12, y + 21, cx - 10, y + 16, cx - 8, y + 21], y + 21, c); break;
  case 3: // a railway station: the hall's arched roof, its ribs, the rails
    g.arc(cx, y + 16, 15, Math.PI, Math.PI, 2, c);
    g.fill(x + 2, y + 16, 2, 6, c); g.fill(x + 30, y + 16, 2, 6, c);
    g.line(cx, y + 1, cx, y + 16, 1, c); g.line(cx - 10, y + 5, cx - 7, y + 16, 1, c); g.line(cx + 10, y + 5, cx + 7, y + 16, 1, c);
    g.fill(x + 6, y + 19, 22, 1, c); g.fill(x + 4, y + 22, 26, 1, c);
    for (var s = 0; s < 4; s++) g.fill(x + 8 + s * 6, y + 19, 1, 4, c); break;
  case 4: // a forest: three trees
    for (var tr = 0; tr < 3; tr++) {
      var tx = x + 6 + tr * 11, th = tr === 1 ? 2 : 6;
      g.area([tx - 5, y + 17, tx, y + th, tx + 5, y + 17], y + 17, c);
      g.fill(tx - 1, y + 17, 2, 5, c);
    } break;
  case 5: // a duct: the pipe, looking down it
    g.arc(cx, y + 11, 10, 0, TAU, 2, c); g.arc(cx, y + 11, 4, 0, TAU, 1, c);
    g.line(cx - 7, y + 4, cx - 3, y + 8, 1, c); g.line(cx + 7, y + 4, cx + 3, y + 8, 1, c);
    g.line(cx - 7, y + 18, cx - 3, y + 14, 1, c); g.line(cx + 7, y + 18, cx + 3, y + 14, 1, c); break;
  case 6: // underwater: the surface above, bubbles rising
    var w = [];
    for (var j = 0; j <= 16; j++) w.push(x + j * 34 / 16, y + 4 + 2 * Math.sin(j * Math.PI / 4));
    g.poly(w, 1.5, c);
    g.arc(cx - 6, y + 18, 2.5, 0, TAU, 1, c); g.arc(cx + 2, y + 13, 2, 0, TAU, 1, c); g.arc(cx + 7, y + 19, 3, 0, TAU, 1, c);
    g.fill(x, y + 22, 34, 1, c); break;
  }
}
// the room's answer to a click, as configureRoom sets it: times on a log axis (1 ms .. 10 s),
// levels against the direct sound (0 to -60 dB)
// ---- the encoder row: the plugin's own controls (a horizontal slider, a box for a choice) ---------------------
function nameOf(g, k, w) {
  var n = NAMES[k] || [String(k).toUpperCase()];
  return g.measure(n[0]) <= w || n.length < 2 ? n[0] : n[1];
}
function encoderRow(g, v, seg) {
  var kn = v.$knobs || [], t = v.$touched || "";
  var ny = seg ? 115 : 118, sy = seg ? 124 : 131, vy = seg ? 140 : 154;
  for (var c = 0; c < 8; c++) {
    var k = kn[c] || "";
    if (!k) continue;
    var x = c * 120, hot = k === t, ok = known(v, k), cx = x + 60;
    g.text(cx, ny, nameOf(g, k, 108), hot ? "slot" : SOFT, 0, 110);
    var fv = val(v, k);
    if (OPTS[k]) { // a choice: the plugin's combo box
      var by = seg ? sy - 6 : sy - 4, bh = seg ? 20 : 26;
      g.fill(x + 8, by, 104, bh, hot ? "slot" : RULE);
      g.fill(x + 9, by + 1, 102, bh - 2, DEEP);
      g.area([x + 100, by + bh / 2 - 2, x + 104, by + bh / 2 + 2, x + 108, by + bh / 2 - 2], by + bh / 2 - 2, hot ? "slot" : OUTLINE);
      var bc = hot ? "slot" : ok ? INK : OUTLINE;
      var sp2 = fv[0].indexOf(" ");
      if (g.measure(fv[0], "value") <= 86) g.value(x + 55, by + bh / 2 + 6, fv[0], bc, 0, 86);
      else if (g.measure(fv[0]) <= 86 || sp2 < 0) g.text(x + 55, by + bh / 2 + 4, fv[0], bc, 0, 86);
      else { // a long name on two lines, whole (RAILWAY / STATION)
        g.text(x + 55, by + bh / 2 - 1, fv[0].substr(0, sp2), bc, 0, 86);
        g.text(x + 55, by + bh / 2 + 8, fv[0].substr(sp2 + 1), bc, 0, 86);
      }
      continue;
    }
    var e = v[k], f = ok ? clamp(e.frac, 0, 1) : 0.5, tx0 = x + 12, tw = 96;
    g.fill(tx0, sy - 2, tw, 4, DEEP);
    if (ok) {
      var from = CENTRED[k] ? 0.5 : 0, a = tx0 + tw * from, b = tx0 + tw * f;
      if (Math.abs(b - a) >= 1) g.fill(Math.min(a, b), sy - 2, Math.abs(b - a), 4, hot ? "slot" : BLUE);
      if (typeof e.now === "number") g.dot(tx0 + tw * clamp(e.now, 0, 1), sy, 2.5, MODC);
    }
    g.dot(tx0 + tw * f, sy, hot ? 6 : 5, hot ? "slot" : ok ? BLUE : RULE);
    g.dot(tx0 + tw * f, sy, 2, hot ? "#000000" : ok ? INK : DEEP);
    var vw = g.measure(fv[0], "value"), uw = fv[1] ? g.measure(fv[1]) + 4 : 0;
    g.value(cx - uw / 2, vy, fv[0], hot ? "slot" : ok ? INK : OUTLINE, 0, 100);
    if (fv[1] && vw + uw <= 106) g.text(cx - uw / 2 + vw / 2 + 4, vy, fv[1], hot ? "slot" : SOFT, -1);
  }
}

// ---- the panel ------------------------------------------------------------------------------------------------
function panel(g, v) {
  var seg = !!v.$segmode, t = v.$touched || "";  // (set in the segment mode and in a strip: the foot is Pung's, the row stands higher)
  var M = modeOf(v), L = livePos(v), phones = pick(v, "listening", 1) === 1;
  g.layer("orbit|" + (seg ? 1 : 0) + (M.fixed ? 1 : 0) + (phones ? 1 : 0), function () { ground(g, seg, !!M.fixed, phones); });
  g.text(8, 10, "ORBIT ROOMS", LABEL, -1);
  title(g, v, t, M);
  var ps = v.$pages || [];
  if (!seg && ps.length > 1) g.text(952, 10, String(ps[v.$page || 0] || "").toUpperCase() + "  " + ((v.$page || 0) + 1) + "/" + ps.length, LABEL, 1, 200);
  // the listener is the output: where it stands this frame
  var G = M.fixed ? GFIX : GPATH;
  g.segment("output", G.cx - 42, G.cy - 16, 84, M.fixed ? 30 : 26);
  field(g, v, t, M, L);
  motion(g, v, t, M, L);
  room(g, v, t);
  grips(g, v, M, G);
  encoderRow(g, v, seg);
}

// in a window, each control where the panel draws it (g.grip): never two over one place
function grips(g, v, M, G) {
  var ly = G.cy - 15;
  g.grip(G.cx - 18, ly, 36, Math.min(26, 103 - ly), { up: "listening", travel: 28 }); // the listener: a tap, speakers or phones
  if (M.fixed) { // the place on the floor, around the listener: across its angle, up its distance
    var fx = G.cx - G.rx, fw = 2 * G.rx, pl = { across: "azimuth", up: "source_distance", travel: 120 };
    g.grip(fx, 20, fw, ly - 20, pl);
    g.grip(fx, ly + 26, fw, 102 - ly - 26, pl);
    g.grip(fx, ly, G.cx - 18 - fx, 26, pl);
    g.grip(G.cx + 18, ly, fx + fw - G.cx - 18, 26, pl);
    g.grip(SIDE.cx - 26, 20, 76, 60, { up: "elevation", travel: 120 }); // the height, from the side
    g.grip(330, 80, 70, 22, { up: "elevation", travel: 120 });
    g.grip(4, 22, 74, 20, { up: "azimuth", travel: 120 });
    g.grip(4, 53, 74, 20, { up: "source_distance", travel: 120 });
    g.grip(TX0, TY0 - 10, TX1 - TX0, TY1 - TY0 + 12, { up: "source_distance", travel: TY1 - TY0 }); // its distance, standing
  } else if (!M.still) { // the path's size over the half ahead; its distance and pitch over time; how long a round takes
    g.grip(G.cx - G.rx + 20, 20, 2 * G.rx - 40, ly - 20, { up: "depth", travel: 120 });
    g.grip(TX0, TY0 - 10, 110, TY1 - TY0 - 4, { up: "depth", travel: 120 });
    g.grip(TX0 + 110, TY0 - 10, TX1 - TX0 - 110, TY1 - TY0 - 4, { up: "doppler", travel: 120 });
    g.grip(TX0, TY1 - 14, TX1 - TX0, 17, { up: "speed", travel: 120 });
  }
  // the room: its decay's number, the reflections where they fall, the tail after them
  var R = roomModel(v);
  if (R.room === 0) { g.grip(EX0 + 60, 56, 180, 26, { up: "room", travel: 98 }); return; }
  g.grip(EX0 + 4, EY0 + 2, 70, 24, { up: "decay", travel: 120 });
  var e0 = Math.max(EX0 + 4, Math.round(ex(R.taps[0][0])) - 10), e1 = Math.min(EX1 - 40, Math.max(e0 + 24, Math.round(ex(R.taps[3][0])) + 10));
  g.grip(e0, EY0 + 26, e1 - e0, EY1 - EY0 - 24, { up: "early", travel: 120 });
  g.grip(e1, EY0 + 26, EX1 - e1, EY1 - EY0 - 24, { up: "tail", travel: 120 });
}

push.theme({ ground: GROUND, panel: SOFT, ink: INK, dim: SOFT, rule: RULE, faint: LINE, accent: BLUE, knob: "ring" });
push.compartment({
  id: "panel", label: "Orbit Rooms", front_panel: true,
  // the module's three pages, in its order and words
  pages: [
    { label: "Motion", keys: ["motion", "speed", "depth", "doppler", "listening", "width", "mix", "output"] },
    { label: "Room", keys: ["room", "room_mix", "size", "decay", "early", "tail", "damping", "distance"] },
    { label: "Placement", keys: ["placement", "azimuth", "source_distance", "elevation", "extra_curve"] }
  ],
  // the panel's sections, each one press away, as the eye reads them: the field (where), its
  // motion over time, the room, and the listener (what reaches the ears: listening, width, mix, gain)
  segments: [
    { id: "placement", label: "Placement", rect: [4, 16, 396, 87], keys: ["placement", "azimuth", "source_distance", "elevation", "extra_curve"] },
    { id: "motion", label: "Motion", rect: [406, 16, 234, 87], keys: ["motion", "extra_curve", "speed", "depth", "doppler"] },
    { id: "room", label: "Room", rect: [648, 16, 308, 87], keys: ["room", "room_mix", "size", "decay", "early", "tail", "damping", "distance"] },
    { id: "output", label: "Output", rect: [158, 77, 84, 26], keys: ["listening", "width", "mix", "output"] }
  ],
  live_keys: ["live_position"],
  screen: panel
});
