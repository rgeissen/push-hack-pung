// TinySID (fleshinachair, MIT) on Push: a 6502 + SID emulation that plays C64 .sid tunes. Its pages are
// its own; what this file adds is the Commodore 64's look, and the module's own Piano Roll, which on Move
// is a canvas of its own and on Push a band screen over its first page.
//
// The Piano Roll shows what no knob can: which note the SID is playing right now, the notes it just
// played, how far off pitch the tune is, the song's key, and how loud each of the three voices sounds.
// Everything on it comes from the module's own feeds (src/dsp/tinysid.c, snoop_feed and mix_feed):
//   snoop_feed  K,<note>,<voice 0..3>,<key 0..24>,<cents>,<level %>,<recent notes, newest first>
//               voice: the voice followed (0..2; 3 = whichever was gated last); key = tonic*2 + minor, 24 unknown
//   mix_feed    M,<level 1>,<level 2>,<level 3>,<mute mask>,<transpose>   (levels 0..100, 0 while muted)

// The C64's start screen: light blue letters on its blue.
var BLUE = "#352879", DEEP = "#271d5e", LIGHT = "#a69ef0", INK = "#e2deff", DIM = "#8b82d6", RULE = "#5b50b3";
var NOW = "#70d4e0";   // the note sounding now: the C64's cyan, apart from the blues and the slot's orange
push.theme({ ground: BLUE, panel: DEEP, ink: INK, dim: DIM, rule: RULE, faint: "#43399a", accent: LIGHT, knob: "ring" });

var NAMES = ["C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"];
var KEYS = ["C Maj", "C Min", "C# Maj", "C# Min", "D Maj", "D Min", "D# Maj", "D# Min", "E Maj", "E Min", "F Maj", "F Min",
            "F# Maj", "F# Min", "G Maj", "G Min", "G# Maj", "G# Min", "A Maj", "A Min", "A# Maj", "A# Min", "B Maj", "B Min"];
var LO = 36, HI = 96;      // the keyboard: C2 to C7, where a SID tune lives
var BLACK = { 1: 1, 3: 1, 6: 1, 8: 1, 10: 1 };

function noteName(n) { return NAMES[n % 12] + (Math.floor(n / 12) - 1); }
function nums(s, tag) {
  if (typeof s !== "string" || s.charAt(0) !== tag) return null;
  var p = s.split(","), out = [];
  for (var i = 1; i < p.length; i++) out.push(parseInt(p[i], 10));
  return out;
}

// where a note sits on the keyboard: white keys evenly, black keys between their neighbours
function keyX(n, x0, ww) {
  var oct = Math.floor((n - LO) / 12), pc = (n - LO) % 12;
  var whiteBefore = [0, 1, 1, 2, 2, 3, 4, 4, 5, 5, 6, 6][pc];
  var x = x0 + (oct * 7 + whiteBefore) * ww;
  return BLACK[pc] ? x - ww * 0.3 : x;
}

function drawRoll(g, v) {
  var sn = v.snoop_feed && v.snoop_feed.known ? nums(v.snoop_feed.value, "K") : null;
  var mx = v.mix_feed && v.mix_feed.known ? nums(v.mix_feed.value, "M") : null;

  // the three voices, a meter each (the module's mix feed)
  var mw = 22, mh = 62, my = 6;
  for (var i = 0; i < 3; i++) {
    var x = 10 + i * (mw + 14);
    g.fill(x, my, mw, mh, DEEP);
    var muted = mx && ((mx[3] >> i) & 1);
    var lv = mx ? Math.max(0, Math.min(100, mx[i])) / 100 : 0;
    if (mx && !muted && lv > 0) g.fill(x, my + mh - Math.round(mh * lv), mw, Math.round(mh * lv), LIGHT);
    g.text(x + mw / 2, my + mh + 12, muted ? "MUTE" : "V" + (i + 1), muted ? DIM : INK, 0);
  }

  // the keyboard: C2..C7, the note now in cyan, the notes just played in the dim blue
  var x0 = 136, kw = g.w - x0 - 8, whites = Math.round((HI - LO) / 12 * 7) + 1, ww = kw / whites;
  var ky = 40, kh = 40;
  var now = sn && sn[0] > 0 ? sn[0] : -1, trail = {};
  if (sn) for (var k = 5; k < sn.length; k++) if (sn[k] > 0) trail[sn[k]] = 1;
  for (var n = LO; n <= HI; n++) {
    if (BLACK[(n - LO) % 12]) continue;
    var wx = keyX(n, x0, ww);
    g.fill(wx + 1, ky, ww - 2, kh, n === now ? NOW : trail[n] ? RULE : "#cfcaf2");
  }
  for (var b = LO; b <= HI; b++) {
    if (!BLACK[(b - LO) % 12]) continue;
    var bx = keyX(b, x0, ww);
    g.fill(bx, ky, ww * 0.6, kh * 0.6, b === now ? NOW : trail[b] ? RULE : DEEP);
  }
  if (now >= 0 && (now < LO || now > HI)) g.text(now < LO ? x0 : x0 + kw, ky - 4, now < LO ? "<" : ">", INK, now < LO ? -1 : 1);

  // above it, in words: the note, its tuning, the voice followed, the key
  if (!sn) { g.value(x0, 26, "--", DIM, -1); return; }
  var head = now >= 0 ? noteName(now) : "--";
  g.value(x0, 26, head, now >= 0 ? INK : DIM, -1);
  var hw = g.measure(head, "value");
  if (now >= 0) g.text(x0 + hw + 10, 26, (sn[3] > 0 ? "+" : "") + sn[3] + " CT", DIM, -1);
  var vtxt = sn[1] >= 0 && sn[1] < 3 ? "VOICE " + (sn[1] + 1) : "ALL VOICES";
  g.text(x0 + kw / 2, 26, vtxt, DIM, 0);
  g.text(x0 + kw, 26, sn[2] >= 0 && sn[2] < 24 ? "KEY " + KEYS[sn[2]].toUpperCase() : "KEY --", DIM, 1, 200);
}

push.compartment({
  id: "roll", label: "Piano Roll",
  pages: [{ label: "Mixer", keys: ["v1_vol", "v2_vol", "v3_vol", "sync_mode", "tempo_trim", "song_bpm", "song_key"] }],
  extra_keys: ["snoop_feed", "mix_feed"],
  live_keys: ["snoop_feed", "mix_feed"],
  screen: function (g, v, t) { drawRoll(g, v); }
});

// Not controls: the canvas key Move's own piano roll hangs on (drawn above on Push), and the two feeds
// that roll reads (src/dsp/tinysid.c: read-only strings for the canvas).
push.unused(["piano_roll", "snoop_feed", "mix_feed"]);
