// TinyPro5 (fleshinachair, MIT), a Prophet-5 Rev 2 style VA, on Push. Its own seven pages are right as
// they stand (Filter, Osc, Amp+Mix, Voice+Sys, More 1, More 2, Velocity), and Pung already draws its
// filter, both envelopes and its LFO live. What this file adds: the Prophet's look on those pages, and
// the module's bare numbers read as what they are.

// The Prophet-5's panel: black, white legends, black knobs with a white pointer. The accent is an
// ivory, kept well away from the slot's orange, which means "touched".
push.theme({ ground: "#121110", panel: "#1e1d1b", ink: "#f1ede4", dim: "#9b968c", rule: "#3d3b37",
             faint: "#272522", accent: "#e8dcc0", knob: "pointer" });

// What the numbers mean, from the module's source (src/tinypro5.c):
//   osca_wave  oscillator A blends sawtooth (0) into pulse (1)            aout = (1-w)*saw + w*pulse
//   oscb_wave  oscillator B: sawtooth (0), triangle (0.5), pulse (1),
//              each half a blend of its two neighbours
//   osca_pitch / oscb_pitch  semitones (-12..36, -48..60); oscb_fine  cents (-50..50)
function pct(x) { return Math.round(x * 100); }
function blend(a, b, t) {   // "SAW", "PULSE", or both with their shares
  if (t <= 0.02) return a;
  if (t >= 0.98) return b;
  return a.charAt(0) + pct(1 - t) + " " + b.charAt(0) + pct(t);
}
push.display(function (key, raw) {
  var x = parseFloat(raw);
  if (isNaN(x)) return undefined;
  if (key === "osca_wave") return blend("Saw", "Pulse", x);
  if (key === "oscb_wave") return x < 0.5 ? blend("Saw", "Tri", 2 * x) : blend("Tri", "Pulse", 2 * x - 1);
  if (key === "osca_pitch" || key === "oscb_pitch") return { value: (x > 0 ? "+" : "") + Math.round(x), unit: "st" };
  if (key === "oscb_fine") return { value: (x > 0 ? "+" : "") + Math.round(x), unit: "ct" };
  return undefined;
});
