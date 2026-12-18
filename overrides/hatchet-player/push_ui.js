// Hatchet PLAYER (legsmechanical): the guitarist of the Hatchet suite (PLAYER -> Hatchet -> AMP). A MIDI
// effect: it makes no sound and reports no state a picture could move with, so it has no screen of its
// own. Its pages are the module's (Main, Song, Hands, Muting, with its rig presets as its sounds).
//
// The look is the suite's. Hatchet's strings come from Punk Labs' OneTrick CHONK (its README), and the
// suite has no colours of its own (on a Move it is drawn in one colour), so Hatchet PLAYER, Hatchet and
// Hatchet AMP wear CHONK's palette as the Plank suite does, with that palette's violet where Plank has
// its teal: one lineage, the guitar rig told from the bass rig at a glance.
push.theme({ ground: "#454545", panel: "#e5e5e5", ink: "#ffffff", dim: "#c4c4c4", rule: "#141414",
             faint: "#3a3a3a", accent: "#b583f5", knob: "pointer" });

// A note number, as Ableton names it (60 is C3).
var NOTE = ["C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"];
function noteName(n) { return NOTE[((n % 12) + 12) % 12] + (Math.floor(n / 12) - 2); }

push.display(function (key, raw) {
  var x = parseFloat(raw);
  if (isNaN(x)) return undefined;
  // Voice Split: where Low Voicing hands over to High (player.cpp: note < voice_split is low);
  // Mute Below: the note under which Low Muted mutes (note < split)
  if (key === "voice_split" || key === "split") return { value: noteName(Math.round(x)), unit: "" };
  // Stab Length: "0 lets it ring" (README; player.cpp chokes only while choke > 0)
  if (key === "choke" && Math.round(x) === 0) return { value: "Off", unit: "" };
  return undefined;
});

// The knob beside Pattern (key "groove") chooses the same pattern by its name in the style's list; the
// module names both "Pattern" and gives the second a blank short name, because its own widget draws
// the two as one cell. Pung draws two cells, so the second says what it is.
push.short(function (key) {
  if (key === "groove") return "Pattern Name";
  return undefined;
});
