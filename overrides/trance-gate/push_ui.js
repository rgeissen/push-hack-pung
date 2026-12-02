// NI Trance Gate (neon-ingvy, GPL-3.0) on Push: a step gate locked to song position. On Move its pattern
// is drawn on the pads; on Push the first page's band shows that pattern, which no knob can: the steps,
// which are on and which are tied to the one before, the step the encoders edit, and where the song is.
// Everything on it comes from the module's own answers (engines/trance-gate/crates/tg-core/src/params.rs):
//   pattern, ties  hex masks, step 1 in the lowest bit of the LAST character (set_pattern_hex)
//   phase          the playhead, in steps (0 .. length), re-read every frame ("live")
//   cursor         the step the Step encoder points at (its label, "1" for the first)
// Its look is its web interface's (web/kit/src/tokens.gen.css): the night ground, the UV ink and purple.
// Its amber is left out: it is too close to the slot's orange, which means "touched".
var GROUND = "#060410", PANEL = "#1d1533", LINE = "#3a2a66", DOT = "#2a1e4a", INK = "#efe3ff", MUTED = "#b9a3e6", UV = "#a259ff";
push.theme({ ground: GROUND, panel: PANEL, ink: INK, dim: MUTED, rule: LINE, faint: DOT, accent: UV, knob: "ring" });

function bits(hex) {   // step i on, read as the module reads it: from the end of the string
  var out = [];
  if (typeof hex !== "string") return out;
  var bit = 0;
  for (var i = hex.length - 1; i >= 0; i--) {
    var c = parseInt(hex.charAt(i), 16);
    if (isNaN(c)) continue;
    for (var k = 0; k < 4; k++) { out[bit] = (c >> k) & 1; bit++; }
  }
  return out;
}

function drawPattern(g, v) {
  var known = v.pattern && v.pattern.known && v.length && v.length.known;
  var n = known ? parseInt(v.length.display, 10) : 16;
  if (!(n > 0)) n = 16;
  var on = known ? bits(v.pattern.value) : [], tie = known && v.ties && v.ties.known ? bits(v.ties.value) : [];
  // the edited step as the module names it (its Step list reads "1" for the first step; the raw answer is
  // that label on a Push, so the display is what is read: seen on the Push, 2026-12-02)
  var cur = v.cursor && v.cursor.known ? parseInt(v.cursor.display, 10) - 1 : -1;
  if (isNaN(cur)) cur = -1;
  var ph = v.phase && v.phase.known ? Math.floor(+v.phase.value) : -1;

  // up to 32 steps at once: the 32 that hold the edited step
  var base = cur >= 0 ? Math.floor(cur / 32) * 32 : 0;
  var count = Math.min(32, n - base);
  var rows = count > 16 ? 2 : 1, per = 16;
  var cw = g.w / per, top = 16, ch = rows === 1 ? 52 : 30, gap = rows === 1 ? 0 : 6;
  if (n > 32) g.text(g.w, 11, "STEPS " + (base + 1) + "-" + (base + count) + " OF " + n, MUTED, 1);
  else g.text(g.w, 11, n + " STEPS", MUTED, 1);
  for (var i = 0; i < count; i++) {
    var s = base + i, r = Math.floor(i / per), c = i % per;
    var x = c * cw, y = top + r * (ch + gap);
    var lit = on[s] === 1, tied = lit && tie[s] === 1 && i % per !== 0;
    if (!known) g.fill(x + 3, y, cw - 6, ch, PANEL);
    else if (lit) {
      g.fill(x + (tied ? 0 : 3), y, cw - (tied ? 3 : 6), ch, s === ph ? INK : UV);
    } else {
      g.fill(x + 3, y, cw - 6, ch, PANEL);
      if (s === ph) g.fill(x + 3, y + ch - 4, cw - 6, 4, INK);
    }
    if (s === cur) {   // the step the encoders edit: framed in ink
      g.fill(x + 3, y - 3, cw - 6, 2, INK); g.fill(x + 3, y + ch + 1, cw - 6, 2, INK);
    }
    if (s % 4 === 0) g.text(x + 6, y + ch - 5, String(s + 1), lit ? GROUND : MUTED, -1);
  }
}

push.compartment({
  id: "gate", label: "Gate",
  pages: [
    { label: "Play", keys: ["slot", "step_amount", "length", "rate", "cursor", "step", "legato", "time_mode"],
      screen: function (g, v, t) { drawPattern(g, v); } },
    { label: "Envelope", keys: ["curve", "attack", "decay", "sustain", "release", "hold", "amount", "fade"] },
    { label: "Fade", keys: ["fade_soft", "fade_dir", "randomize"] }
  ],
  extra_keys: ["pattern", "ties", "phase"],
  live_keys: ["phase"]
});

// Not controls: the pattern, ties and playhead (drawn above), the canvas key Move's pads hang on, and the
// web interface's state string (params.rs: read-only answers).
push.unused(["pattern", "ties", "phase", "gate", "web_ui"]);
