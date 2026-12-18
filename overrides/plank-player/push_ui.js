// Plank PLAYER (legsmechanical): the bass player of the Plank suite (PLAYER -> Plank -> AMP). A MIDI
// effect: it makes no sound and reports no state a picture could move with, so it has no screen of its
// own. Its pages are the module's (Main, Song, Hands, Touch, with its 38 rig presets as its sounds).
//
// The look is the suite's: Plank is Punk Labs' OneTrick CHONK carried on (its README), so Plank PLAYER,
// Plank and Plank AMP wear CHONK's palette (Palette::new(8), as overrides/chonk draws it): its grey,
// white legends, light pointer knobs, and its teal for what is set.
push.theme({ ground: "#454545", panel: "#e5e5e5", ink: "#ffffff", dim: "#c4c4c4", rule: "#141414",
             faint: "#3a3a3a", accent: "#55f2e9", knob: "pointer" });

// A note number, as Ableton names it (60 is C3).
var NOTE = ["C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"];
function noteName(n) { return NOTE[((n % 12) + 12) % 12] + (Math.floor(n / 12) - 2); }

push.display(function (key, raw) {
  var x = parseFloat(raw);
  if (isNaN(x)) return undefined;
  // Pop Above: Shape with Slap pops the notes from this one up (player.cpp: note >= pop_split)
  if (key === "pop_split") return { value: noteName(Math.round(x)), unit: "" };
  // Palm Mute: "0 is off" (README; player.cpp mutes only while mute > 0)
  if (key === "mute" && Math.round(x) === 0) return { value: "Off", unit: "" };
  return undefined;
});

// The knob beside Pattern (key "groove") chooses the same pattern by its name in the style's list
// (README: "(pattern name)"); the module names both "Pattern" and gives the second a blank short name,
// because its own widget draws the two as one cell. Pung draws two cells, so the second says what it is.
push.short(function (key) {
  if (key === "groove") return "Pattern Name";
  return undefined;
});
