// Plank AMP (legsmechanical): the bass amp and cabinet of the Plank suite (PLAYER -> Plank -> AMP), its
// voices from Guitarix's models (GxSVT, Bass21) and its own. No screen of its own: a picture of an amp
// would be decoration, and the module reports nothing a picture could move with.
//
// The look is the suite's: CHONK's palette (see overrides/plank-player/push_ui.js).
push.theme({ ground: "#454545", panel: "#e5e5e5", ink: "#ffffff", dim: "#c4c4c4", rule: "#141414",
             faint: "#3a3a3a", accent: "#55f2e9", knob: "pointer" });

// The amp, as the module lays out its knobs (Move shows the same eight); then what comes after the
// cabinet (amp_plugin.cpp: the cabinet, then level, Width, Room), which Pung otherwise calls "More 1".
push.compartment({ id: "amp", label: "Amp",
  pages: [{ label: "Amp", keys: ["voice", "gain", "bass", "mid", "treble", "blend", "comp", "cab"] }] });
push.compartment({ id: "output", label: "Output",
  pages: [{ label: "Output", keys: ["level", "width", "room"] }] });

push.display(function (key, raw) {
  var x = parseFloat(raw);
  if (isNaN(x)) return undefined;
  var n = Math.round(x);
  // Level: -24 .. +12 dB around the voice's matched loudness
  if (key === "level") return { value: (n > 0 ? "+" : "") + n, unit: "dB" };
  // Comp 0 "is out of the circuit" (amp_plugin.cpp)
  if (key === "comp" && n === 0) return { value: "Off", unit: "" };
  // Blend: below 200 Hz the amp's lows crossfade to a clean DI; the value is the DI's share
  if (key === "blend") return { value: String(n), unit: "% DI" };
  // Width 0 is mono, one miked cabinet (width.h); Room 0 is dry, out of the circuit (room.h)
  if (key === "width" && n === 0) return { value: "Mono", unit: "" };
  if (key === "room" && n === 0) return { value: "Dry", unit: "" };
  return undefined;
});
