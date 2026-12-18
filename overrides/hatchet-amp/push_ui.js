// Hatchet AMP (legsmechanical): the guitar amp and cabinet of the Hatchet suite (PLAYER -> Hatchet -> AMP),
// five amps from Guitarix's tube, tone-stack and cabinet models. No screen of its own: a picture of an
// amp would be decoration, and the module reports nothing a picture could move with.
//
// The look is the suite's: CHONK's palette with its violet (see overrides/hatchet-player/push_ui.js).
push.theme({ ground: "#454545", panel: "#e5e5e5", ink: "#ffffff", dim: "#c4c4c4", rule: "#141414",
             faint: "#3a3a3a", accent: "#b583f5", knob: "pointer" });

// The amp, as the module lays out its knobs (Move shows the same eight); then the two stages after
// the cabinet and level (amp_plugin.cpp: Width, then Room), which Pung otherwise calls "More 1".
push.compartment({ id: "amp", label: "Amp",
  pages: [{ label: "Amp", keys: ["voice", "gain", "bass", "mid", "treble", "presence", "cab", "level"] }] });
push.compartment({ id: "output", label: "Output",
  pages: [{ label: "Output", keys: ["width", "room"] }] });

push.display(function (key, raw) {
  var x = parseFloat(raw);
  if (isNaN(x)) return undefined;
  var n = Math.round(x);
  // Level: -24 .. +12 dB around the amp's matched loudness
  if (key === "level") return { value: (n > 0 ? "+" : "") + n, unit: "dB" };
  // Width 0 is mono, one miked cabinet (width.h); Room 0 is dry, out of the circuit (room.h)
  if (key === "width" && n === 0) return { value: "Mono", unit: "" };
  if (key === "room" && n === 0) return { value: "Dry", unit: "" };
  return undefined;
});
