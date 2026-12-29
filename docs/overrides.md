# An instrument's screen (`push_ui.js`)

An instrument's screen is its designed hardware interface (`OPEN-INSTRUMENT.md`, "The hardware interface"):
written once, and shown by every kind of hardware interface Pung has, a Push 3, a device's window in any VST3
host on a Mac, a PC or a Linux computer, the Pung Rack, an iPad, Live's device chain and a Push 3 in Control mode, and by
any kind that comes later. The
file is named after the first hardware that drew it; nothing in it is that hardware's alone. The screen is
960 x 160 with eight controls under it and a row of buttons above and below; each kind reaches them in its
own way (an encoder, a pointer, a key). Where this document says "encoder", read "the control under the
screen", whichever way it is turned.

A module gets a complete page with no code at all: Pung builds it from the module's `chain_params` and
`ui_hierarchy`. A module can also draw its own widgets on that page. This file is for makers. What good looks
like, on the screen and the web page together: `UX-GUIDELINES.md`.

## Where the file goes

The first file found wins:

1. `push_ui.js` in the module's own folder, next to `module.json`. Move ignores this file.
2. `overrides/<module id>/push_ui.js` in Pung's data folder: your own overlay. The data folder is
   `~/Library/Application Support/Pung` on a Mac, `%LOCALAPPDATA%\Pung` on a PC, `/data/push-hack/data/pung` on a
   Push.
3. `overrides/<module id>/push_ui.js` beside Pung's program: the screens that ship with Pung (or a newer one the
   instrument catalog carries).

## A widget

```js
push.widget({
  keys: ["attack", "decay", "sustain", "release"],
  draw: function (g, v, t) {
    // draw here
  }
});
```

`keys` are parameter keys of the module (without the `synth:` prefix). When a bank shows these keys side by
side, in this order, the widget gets the space above their columns: 120 pixels per key, 86 pixels high. The
native page still shows each key's name and value under the widget, and the encoders still change the
values. A widget only draws: it cannot take input.

A file can register several widgets. A key belongs to the first widget that claims it on a bank.

## Drawing (`g`)

The frame starts at the widget's top left. Nothing you draw can leave it.

| Call | Draws |
|---|---|
| `g.w`, `g.h` | the frame's width and height |
| `g.fill(x, y, w, h, color)` | a rectangle |
| `g.line(x1, y1, x2, y2, width, color)` | a smooth line |
| `g.arc(cx, cy, r, from, sweep, width, color)` | a ring segment; radians, 0 is 3 o'clock, clockwise |
| `g.dot(x, y, r, color)` | a filled circle |
| `g.poly(points, width, color)` | a curve through `[[x, y], ...]` (or `[x0, y0, x1, y1, ...]`) in one call |
| `g.curve(points)` | keeps a curve on Pung's side and gives a stand-in for it: `g.poly`, `g.area` and `g.grip(curve, {up, ...})` (held anywhere along it) take it in the points' place, and `g.bead(curve, 0..1, r, color)` puts a dot that far along it. For a picture of many curves that stand still: hand each over once, keep it, and a frame costs a call a curve |
| `g.area(points, baseY, color)` | the area between such a curve and the line `y = baseY`, filled |
| `g.envelope(x, y, w, h, {keys: [...], labels})` | Pung's envelope, the one picture every envelope gets (UX-GUIDELINES.md, *Envelopes*): Pung finds the envelope among the keys by its own rules, draws it, and runs it live (every note a dot on its clock). Or name the stages: `{attack, decay, hold, sustain, slope, release, delay}` or `{time1.., rate1.., level1..}`, each a key (its value and touch are read for you) or a number 0..1. `labels: true` adds the stage bar. `color` draws it in the module's own colour (its live marks stay in the modulation colour). `still: true` where the module knows its envelope does not run as a held note would (a one-shot, a loop): the shape, no dots. `curves: {attack, decay, release, ...}`: each stage's bend as the synth makes it: a number or a key whose value is one (the level runs (e^(c t)-1)/(e^c-1) of its way at time t, 0 straight: Vivace's curve knobs), `{exp: c}` the same, or `{root: n}` (the level's n-th root runs straight in time: Surge's Quadratic and Cubic stages, n=0.5 its Convex attack), or an array: how far along its levels the stage is at evenly spaced times, 0..1, for any curve the engine computes (SIMIAN's slope); 9 to 33 points draw smooth. The line, its fill and the note dots follow it. `signed: true`: the levels swing about the middle and each note starts there, where the keys' names and ranges do not say so (Clementine-XT's free envelope, 64 the middle). `levels: {sustain: 0.17, ...}`: where a stage's level is drawn when the module's level is not its knob's (TinyK hears its envelope squared); the stage keeps its key, so its time, its touch and the live dots stay. Returns whether it drew one A sustain given as a number (it always falls to nothing: `0`; it stays up while the key is held: `1`) runs like any other; a time given as a number stands still |
| `g.filter(x, y, w, h, {cutoff, resonance, type, at})` | Pung's filter response. `at` (0..1): where the response really stands, when the engine maps its knob unevenly (a 303's cutoff); `cutoff` stays the key, so the spectrum stays live behind it. `cutoff` and `resonance` are keys or numbers 0..1; `type` is a key or a name (`"LP 24 dB"`, `"HP"`, `"BandPass"`); without a type, a lowpass. With `cutoff` a key it is live: the sound's spectrum stands behind the curve while it plays, as on Pung's own pages. `color` as for the envelope |
| `g.spectrum(x, y, w, h)` | what the sound has now, over the same axis as `g.filter` (20 Hz to 20 kHz, evenly by octaves), for a picture of your own that stands on it: a filter effect's response, an equalizer. Draw it first, the curve over it. Gives `false`, and draws nothing, while there is no sound. New in Pung 0.22: write `if (g.spectrum) g.spectrum(...)` |
| `g.lfo(x, y, w, h, {shape, rate, sync, div, trig})` | Pung's LFO: `shape` a key or a name (`"Sine"`, `"Saw Up"`, `"S&H"`), or an array: one cycle as the engine makes it, -1..1 at evenly spaced phases (a pump, a module's own shape; it runs live like any other), `rate` a key or a number 0..1 (1 to 5 cycles). Live where its phase can be known (UX-GUIDELINES.md, *Live pictures*): a rate in note values runs on Live's beat, a rate in Hz from the last note when `trig` says notes restart it, and a restart flashes. `sync`, `div` and `trig` are keys (`trig` read as on or off), or `trig` is `true`/`false` where no key says it in words (the Virus's key trigger is Off or a phase). `color` as for the envelope |
| `g.mix(x, y, w, h, [levels][, {color}])` | Pung's mixer: a fader per level (a key or a number 0..1), and each one's share of the whole across the top; `color` as for the envelope |
| `g.text(x, y, s, color, align[, maxWidth])` | small capitals (the label face); `y` is the baseline; align -1 left, 0 center, 1 right; with `maxWidth`, cut to fit it (ending in `.`) |
| `g.value(x, y, s, color, align[, maxWidth])` | the larger value face; with `maxWidth`, a smaller face before a cut, and a number is never cut (`-24000` becomes `-24K`) |
| `g.measure(s[, "value"])` | the width of `s` in pixels, in the label face or the value face |
| `g.layer(key, fn)` | the part of a screen that does not change: `fn` draws it once, and while `key` stays the same the kept picture is copied in instead (a dot-matrix display of a thousand dots costs a copy). The layer **replaces the frame drawn so far**, so a screen has one, and it comes first; a second layer wipes the first. Put everything the key decides into the one layer and its key (Xenia's front panel: the display's two lines, the wavetable and the start positions) |
| `g.knobs({accent, colors, top, names, values, tabs, ground})` | a front panel's encoder row, the same on every instrument: under each encoder its name, a ring with its value, and the value with its unit, the touched one in the slot's colour; drawn from `v.$knobs`, so it follows pages and segments by itself. Every option may be left out. `accent`: the rings' colour, the instrument's. `colors`: `{key: colour}` for single knobs. `top`: where the row begins (104: the bottom 56 pixels). `names`, `values`: eight strings where the panel says what a knob is (`""` leaves Pung's). `tabs`: the lower buttons too, under a tighter row (a panel with `draws_tabs`). `ground`: a colour behind the row; a panel with a ground of its own may give `label` (the names' colour), `track` (the rings' unlit part) and `rules: false` (it draws the row's lines itself) |
| `g.grip(x, y, w, h, {up, across, travel, pick, lock, stops, octave})` | draws nothing: says that this place of your own drawing holds a control (a fader, a slider, a switch drawn by hand), so that in a device's window it is dragged where it stands (*Touched where it is seen*, below). `up`, `across`: the keys a way up and a way across move (`lock: true`: one of the two at a time, the way the pointer goes first, so that a slanted drag for the one does not shift the other: an operator's level up, its ratio across); `travel`: the pixels the whole range takes (else the place's height up, its width across; `rise`: the same for the way up alone, where a wide picture's two ways are not equally long: a band's point that has to stay under the finger; give `travel` where the place is small: about 120 for an amount, 14 an option for a choice, the fader's own length for a fader you draw; below 0 where your drawing grows the other way, down or to the left: a drawbar, a list that runs downward). A choice is never walked faster than an option every 4 pixels, and is written no more than eleven times a second, as an encoder steps through one (a drag through a hundred presets loads them in turn, and the one let go on stays). A tap on a control of two states turns it over; on any other it only selects. `pick`: the value a tap sets instead, for a place that stands for one option among several drawn side by side (Sextant's 32 algorithms); a Pung before the release that added it only selects. A key the screen was not given is ignored `of`, `item`, `at`: the thing is one of a list (a route, a step, a place in a row): taking hold of it sets the control `of` to `item`, and `up` (or, with no `up`, `across`) then starts at `at`. `tap`: a switch a tap turns over, whatever a drag of the place moves (a place in a row: dragged it moves, tapped it is on or off); with `tapAt`, where that switch stands for this `item`. `paint: true` with `lo` and `hi` (what the foot and the head of the place stand for): one stroke goes on into the neighbouring places of the same `of` and sets each to where the pointer is in it, a sequencer's lane drawn in one go; a tap still only taps `stops: [values]`: a drag across goes from one of these to the next, in the control's own units; Shift moves freely. `octave: px`: a drag across is even in octaves, so many pixels each, for an axis drawn that way. `tapTo: value`: a tap sets the tapped key to this value. |
| `g.segment(id, x, y, w, h)` | this frame the segment `id` sits here, not at its declared `rect`: for a panel that moves a section with a value (Maze Voice's ORDER swaps the folder and the filter). Pung's bar and the outlines while choosing follow it; call it on every frame it applies |

**The strip's row says each thing once.** In a window a front panel's pages and segments stand in one row of tabs. A page
that only repeats a segment has no tab there: every control of it is in some segment, and it holds one of them whole, has
its name, or is three quarters of it (the first page only gives way to a segment with exactly its controls). A page
that gathers controls from many sections stays, for that is a way to play. A page with the name of a segment and more
controls than it is written with a plus ("Effects +"): better, give it a name that says what more it has.

### Touched where it is seen

In a device's window (a computer's, an iPad's) every element is taken where it is drawn. Pung's pictures do it by
themselves: an envelope's corners (across its stage's time, up its level: the decay's corner is the sustain; the release where it
begins, the plateau's end, to the left longer, for its end always stands at the picture's edge) and its plateau anywhere
along the line (up and down the sustain), the
filter's point (across the cutoff, up the resonance), the end of an LFO's first cycle (across its rate, the cycle drawn shorter being faster; up its wave), each fader of `g.mix` anywhere on its travel. Your own
drawing does it through `g.grip`. A drag moves the value from where it stood (the point stays under the pointer;
Shift is four times finer); under 3 pixels of travel it is a tap; a double click puts the point back to its
default. A point in a section that is not the encoders' makes that section theirs first, so the same control
lights in the row, and while it is held its name and value stand on a plate beside it. A point under the sound's
tag has the tag step aside while the pointer is on it. The Push has no pointer: nothing of this reaches it, and
`g.grip` costs nothing there.

Colors: `"#rrggbb"`, a Push palette name (`"orange"`, `"sky"`, ...), or `"slot"` (the slot's color), `"fg"`,
`"dim"`, `"faint"`, `"line"`, `"mod"`, `"warn"`, `"black"`. Text is ASCII only.

A draw has 8 ms. Draw a curve with one `g.poly` rather than hundreds of `g.line` calls: each call from the
script into Pung costs time, and the screen is drawn many times a second.

## Compartments (`push.compartment`)

A module's interface is cut into compartments (`DESIGN-v2.md`, "Design principles"): one compartment is one
screen, on every hardware interface, and one section of the web page. Declare them in order:

```js
push.compartment({
  id: "filter", label: "Filters",
  pages: [                                   // the encoder pages (else: keys, 8 to a page)
    { label: "Filter 1", keys: ["cutoff", "filter1_resonance", "filter1_mode"] },
    { label: "Routing",  keys: ["filter_routing", "saturation_curve"] }
  ],
  screen: function (g, v, t) { /* optional: a custom screen */ }
});
```

- **Without `screen`** the compartment uses Pung's default view, with any widgets that fit its pages.
- **With `screen`** the compartment draws the whole band itself (`g.w` 952, `g.h` 86), on every page of the
  compartment, with the values of all its keys in `v`. The encoders' names and values stay under it, and
  the native layer still owns every encoder.
- **A page's own `screen`** (`pages: [{label, keys, screen}]`) draws the band for that page only; the other
  pages keep the default view. Use it where one page needs a picture (a keyboard's level scaling) and
  the rest are fine as knobs. Never for an envelope: a page of envelope knobs gets Pung's envelope by
  itself, the same as every module's.
- **`front_panel: true`** (with `screen`) (first called `takeover`, still read): the screen draws **all of the panel** (`g.w` 960, `g.h` 160), and Pung
  draws none of its own elements, only its notices on top. The screen must then show what those elements
  showed: the encoders' names and values (`v.$knobs`, the eight keys the encoders turn now, `""` for an
  empty one), the touched one, and which page it is (`v.$page`, the index into `v.$pages`, the page
  labels). `v.$name` is the device's name and `v.$track` Live's track. Leaving the open device (upper button 1, a jog nudge left) and any
  failure bring Pung's default view back. A front panel's budget is 14 ms (it draws what Pung's own elements
  would have).
- **`draws_tabs: true`** (a front panel with pages): the screen names the lower buttons itself. Pung
  hands it the buttons as it maps them: `v.$tabs`, eight strings (a page's name, `"<"` or `">"` for the
  arrows that move the row along the module's pages, `""` for none), and `v.$tab`, the lit one (-1 when
  the page shown is off the row). On a page turn Pung then shows only its header for a moment (the way
  back, Sounds), not its page row over the panel's own. Vavra's matrix and effects panels.
- **`segments`** (a front panel): the panel's sections, each one press away. See *Segments* below.
- **`extra_keys`**: values a screen shows that no encoder edits (a patch name, a mode); they are read with
  the compartment's keys and given in `v`, even without metadata.
- **`wheel`** (a key) and **`wheel_press`** (a key): for a compartment whose page is about one thing among
  several that can be walked (Stacks: the chord the knobs edit). Inside the open device a jog nudge right
  goes in and the wheel then walks that key's values, a nudge left comes back; a press of the wheel sets
  the `wheel_press` key to `"on"` (Stacks: hear the chord). Few modules need it.
- Band screens and page screens also get `v.$page`, `v.$pages` and `v.$knobs`.
- The header says `COMPARTMENT / PAGE`. The jog wheel and Page < > step through the pages; the open device's lower row lists them.
- Parameters no compartment names stay reachable after the compartments, on the generic banks.
- A module that declares none: each of its banks is a compartment.

The bar for a `screen`: substantially better than the default view, and true to the instrument (its
structure, its vocabulary). Otherwise leave it out.

### Segments (segment mode)

A front panel shows the whole instrument, but its encoders play one page at a time. **Segments** put any
section of the panel under the hands: the panel names its sections, where each one sits and which keys
its encoders play.

```js
push.compartment({
  id: "panel", label: "Panel", front_panel: true,
  pages: [{ label: "Main", keys: ["cutoff", "resonance", "amp_attack", "amp_release"] }],
  segments: [
    { id: "osc", label: "Osc",    rect: [8, 26, 300, 74],   keys: ["osc1_wave", "osc1_tune", "", "osc_mix"] },
    { id: "vcf", label: "Filter", rect: [318, 26, 300, 74], keys: ["cutoff", "resonance", "filter_env"] }
  ],
  screen: function (g, v) { /* ... the encoder row from v.$knobs, as always ... */ }
});
```

- `id` (unique), `label` (else the id), `rect: [x, y, w, h]` where it sits on the panel (960 x 160; a panel
  that moves it says so while it draws, `g.segment`), and
  `keys`: 1 to 8, the encoders in order, `""` for an empty one. A key need not be on a page; give it
  metadata (it is in `chain_params`), or its encoder says READ ONLY. At most 8 segments (one a lower
  button); only on a `front_panel`. A mistake fails the file's load, as any other.
- `assign` (optional, up to 8): what ASSIGN puts on the encoders in this segment when it is not `keys`
  (UX-GUIDELINES.md, *The destinations that matter*): the section's modulation destinations where its knobs
  are switches no route moves, in the same places where they can (`["o1_pulse_width", "o1_fm_amount",
  "o1_semi", "pitch", ...]` for `["o1_shape", "o1_octave", "o1_semi", "o1_detune", ...]`); `""` leaves an
  encoder empty. A key may be a destination the module names with no knob (`names` in `mod_map`).
- `assign_pages` (on the compartment, optional): `[{label, keys: [...up to 8]}]`, ASSIGN's first pages
  in MORE: the instrument's key destinations the panel has no section for (a second filter, the LFOs'
  rates, the effects' mix), before the module's own pages. A key a segment offers, or one the module
  cannot route, is left out.
- **On the Push** (UX-GUIDELINES.md, *The controls*): in the open device upper button 7 reads `SEGMENTS`.
  Pressed, the lower buttons name the segments and Pung outlines each one's `rect` on the panel with its
  number and name (select mode); upper 7 again, upper 1 or a jog nudge left go back. A lower button then
  puts that segment's keys on the encoders (segment mode): turning, touching, Delete + touch, Live's
  automation, all as on a page. The lower buttons keep naming the segments, the active one lit, and upper
  7, lit white, is EXIT, back to the overview's encoders and page tabs (a jog nudge left too). In a
  segment Pung draws no top row over the panel at all (no device name, SOUNDS or EXIT label, not even
  with the jog turned): the panel keeps the screen. The jog wheel in
  segment mode walks the segments in their declared order, and a nudge right from the overview goes into the
  first (in the Push's earlier look nudges right go on round them, and Shift + the wheel walks them from the overview too); a panel with segments takes the nudge right from a compartment's `wheel`: declare them in the order
  the eye reads the panel. Leaving the device, a page of another
  compartment, or another device leave the mode. Pages of the same panel keep it.
- **What the screen is told**: `v.$segmode` (`""`, `"select"` or `"segment"`; in a strip `"page"` in place of `""`), `v.$segment` (the active
  id, `""` none), `v.$segments` (`[{id, label, rect, keys}]`, always). In a segment `v.$knobs` are the
  segment's keys, so an encoder row drawn from `v.$knobs` relabels itself, and `v` holds their values (a
  compartment's screen is given every segment's keys). While the mode is on, `v.$tabs` are the segments'
  names and `v.$tab` the active one (-1 while choosing).
- **The bottom 18 pixels are Pung's while the mode is on** (y 142 to 160): the segments' names over the
  lower buttons. `g.knobs` takes its tighter form by itself then; a panel that draws its own encoder row
  moves its values above y 142 when `v.$segmode` is set, or they are cut.
- **The highlight**: in segment mode Pung draws a bar in the slot colour just above the active segment's
  `rect` (3 px, outside it: it covers none of the segment's heading; on the top row, along the edge
  inside), on every panel alike: the same colour as the active segment's name below. Nothing is dimmed or framed: the rest of the
  panel stays in view, as the player still reads it. A panel may add a touch in its own idiom from
  `v.$segment` and say **`draws_segments: true`**: the section's heading or legend lit, a segment's LED.
  Never dim the rest, and no outline or underline of its own beside Pung's bar. Select mode's outlines and
  numbers are always Pung's: they say which button is which. Leave the 3 pixels above a segment's `rect` free
  of text: the bar goes there.
- Everything Pung draws for segments is its own, outside the screen's budget. `GET
  /api/devices/<n>/compartments` lists each compartment's `segments` (`id`, `label`, `keys`, `rect`) and
  `draws_segments`; `GET /api/surface/state` says the mode (`segments`). The gallery (`PUNG_GALLERY`,
  `src/gallery_test.go`) writes `<id>-<compartment>-segments.png` and one
  `<id>-<compartment>-segment-<segment>.png` per segment.

## In a strip: cards, and the row's words

An iPad, the Pung Rack and a device's window on a Mac, a PC or a Linux computer show a compartment as a **strip**: the same
960 x 160, drawn for a finger and a pointer, several compartments one under the other as the player chose them. (A Push,
and a Max for Live device's face in Live's chain or on a Push in Control mode, show the Push's screen.) Nothing here is needed;
every screen file works in a strip as it is:

- a **front panel** is shown as you drew it, `y` 0 to 142; the bottom is Pung's (the compartment's name, the way to the
  ones before and after it, its pages and segments as tabs; where the names do not all fit, the pages of one element
  share a name, so begin each with the element's: `Osc 1`, `Osc 1 Table`, `Osc 1 Shape`, never `Table 1`). `v.$segmode` is `"page"` while a page is shown and
  `"segment"` in a segment, never `""`: a panel that takes its tighter row whenever `v.$segmode` is set needs no change;
- a page with a **band screen** keeps the screen, whole, over Pung's own row of eight;
- a page **without one** is a card in Pung's colours: the envelope, filter, LFO or mix Pung finds in its keys, and a bar
  to drag for every other control. A page with few controls stands beside its neighbours.

**Cards.** A front panel that is a dashboard of pictures, and any page, can be cards of your own drawing instead: the
picture of one segment or page on a plate about 60 pixels high, the one the row plays lit under Pung's orange bar.

```js
push.compartment({
  id: "panel", label: "Panel", front_panel: true, screen: panel, cards: true,      // a strip shows the segments as cards
  segments: [
    { id: "osc", label: "Osc 1", rect: [4, 22, 214, 78], keys: OSC, card: { weight: 214, draw: waveCard, keys: ["wave_view"] } },
    { id: "lfo1", label: "LFO 1", rect: [...], keys: L1, card: { weight: 288, label: "LFO", draw: lfosCard, keys: ALL_LFO } },
    { id: "lfo2", label: "LFO 2", rect: [...], keys: L2, card: { with: "lfo1" } }     // one picture for both
  ]
});
```

- `card` on a segment or a page (no `cards: true` needed for pages: the pages that have one stand in a line): `draw(g, v,
  t)`; `keys`: values the picture shows beside its own; `label`: its heading, else the segment's; `weight`: its share of
  the width; `with`: another card (a segment's id, a page's label) stands for this one too. `card: [{...}, {...}]`: two
  pictures for one page. `bare: true`: no heading, the picture has the card's whole height (with `tag: true` what it says of itself, `g.tag`, stands over its right end all the same). `own: true`: the page's cards stand by themselves
  while it is played (a map, an LFO and what it moves), not in one line with the other pages'. `card: {weight: 1}` without `draw`: Pung's own picture of the keys, beside the others.
- In a card the ground is Pung's: draw nothing behind. `"fg"` is the ink, `"dim"` quiet, `"mod"` cyan: **the sound** (a
  wave, a curve, a level, where a value is now); `"slot"` orange: **what the player set**. A colour of your own only
  where it means something (Amino's four layers). `v.$on`: it is the lit one; `v.$segment` the segment the row plays.
- `g.text` is 8 pixels high there and `g.value` 11. `g.poly(points, width, color, {glow: 0..1, dash: pixels})`: a curve
  in one stroke, with a light around it or dashed (dashed orange: where a value is set, when the sound has it
  elsewhere); `g.area` fades toward its base; `"#rrggbbaa"` is a colour with an alpha. `g.bar(x, y, w, h, 0..1, color)`:
  a level with round ends. `g.ring(x, y, hot)`: a point to take hold of (give it its `g.grip`). `g.note(x, y)`: a sounding
  note. `g.tag(text)`: what the card says of itself at its heading's right ("LP24");
  `g.tag(text, key)`: a press on it opens that choice's list over the panel (a filter's circuit), with a small arrow beside it. `g.filter` takes `{at, set}`: where
  the response is, and where its knob has it. `g.segment(id, x, y, w, h)` in a card that stands for several: which
  part is whose. `g.envelope`, `g.filter` and `g.lfo` draw as everywhere and bring their points and their life along.
- **Every control one can see in a card is taken there**: a `g.grip` over each, as big as it can be without lying over
  its neighbour's.

**`row(v, keys)`** on a compartment: what the row says of the controls it plays, where they mean another thing with a
mode (Mono Voice's eight change with its machine): one `{name, value, unit}` for each key, or `null` for Pung's own; a
name of `"-"` leaves the place empty. Names are written out in full there ("Wave position", not WPOS), and `keys`'
values are in `v` with the compartment's. It runs when a value changes, not every frame.

**`group` and `shown`** on a compartment: where there is room for several strips (an iPad, the Rack, a device's window), a player chooses which
compartments stand one under the other, from a list. `group: "Effects"` is the heading a compartment stands under
there; give one to every compartment once there are more than about eight, neighbours together, each heading once.
`shown: true`: it is on the screen when the instrument is first opened (without it, the first compartment alone is). The
player's own choice goes over it, and `segments`' and pages' names are searched too: name them as a player would.
`GET /api/devices/<n>/strips` says what a list shows of an instrument (`src/strips.go`).

**The head** (`push.head({ control: "life" })`, once in a file): over the strips stand Pung's mark, its dot moving with the
sound, the sound's name (a press opens the sounds) and the one control of the instrument that belongs to no strip alone. A
Pung before it has no `push.head`: write `if (push.head) push.head(...)`, or nothing of the file loads there. The page
draws it; what moves in it comes over the page's stream (`src/stripshead.go`). A Push shows one strip and has no head: the
control must stand in a compartment too.

**On a light page** (an iPad in the light, the Rack's page on a computer) Pung turns the colours as the page draws: its own to its light ones, yours to
the same hue at the lightness that has the same part there, and a word until it reads on its ground as it did in the
dark. Draw for a dark ground as always. A front panel stays as you drew it unless the player chose "Light faceplates"
beside the mode; a screen on a light or coloured ground of its own is never turned. Where Pung's guess is wrong:
`push.theme({ light: "own" })`: none of your screens is ever turned; `{ light: "turn" }`: they can be, whatever their
ground. See it: `scripts/look-view.html?light=1` (a front panel too: `light=2`), and `scripts/light-check.html` says
which words lost.

**The colours of a place** (`push.theme({ place: { name, dark, light } })`): an instrument can have neutral tones of its own, in
the dark and in the light. `dark` and `light` are five colours each (`"#rrggbb"`), from the ground to the ink: ground, card, rule,
quiet words, words. Draw your cards in Pung's own tones as always; the page turns what is a tone (a grey, or nearly one) into yours
as it draws, and the frame around the strips with it. What means something keeps its colour on every instrument: orange for
what the player has in hand, cyan for what sounds, magenta for Pung's modulation, and any colour of your own; unless the place says otherwise: `accents: {
"#ff8a1f": "#e0673f", "#3cc8e6": "#7fd0ae" }` (up to eight, Pung's colour first) gives the place's own for them, everywhere on the instrument, its knobs and
frame too, with their shades. Draw in Pung's colours all the same: that is what makes the player's choice hold for your pictures. Magenta stays. An instrument stands in
Pung's colours until its player chooses *Their own colours* (Appearance), for every instrument at once: look at yours in both. The quiet words need 4.5 : 1 on the
ground and on the card, in both. A Push's own screen shows Pung's tones for now.

- Every compartment can be on the screen at the same time, each drawn by its own `screen` through the one script:
  keep nothing of one drawing in a variable for the next (a page, a mode, what was touched). What is shown is in `v`.

## The instrument's look on Pung's pages (`push.theme`)

A custom screen is the instrument; Pung's default pages (every page without a screen of its own: its
cells, knobs, enum boxes, and the envelopes, filters, LFOs and mixers it recognizes) are drawn in Pung's
grey unless the screen file says how its instrument looks. **This is a Push's display**: a window, the Rack and the apps
draw Pung's own pages alike for every instrument, light or dark as the player has it (`light`, above, is what they read):

```js
push.theme({ ground: "#d4740f", panel: "#2a221d", ink: "#2b1606", dim: "#5a2e08", rule: "#a85a0b",
             faint: "#b8640e", accent: "#f0dfb8", knob: "pointer" });
```

- `ground`: the band between Push's two rows. `ink`: values and curves. `dim`: names. `rule`: lines,
  boxes, a knob's rim. `faint`: tracks, dividers. `panel`: a pointer knob's cap, a fader's cap. `accent`:
  a value's arc and a curve's fill (left out: the slot's colour, as on Pung's own pages). `fill`: the area under an envelope, a filter or an LFO, where the accent mixed into the ground would go muddy. Colours as in
  `g.*`. Only `ground` and `ink` are needed: the rest is mixed from them.
- `knob`: `"ring"` (Pung's), `"pointer"` (a hardware knob: a cap with its pointer, the value as an arc
  around it), `"fader"` (a slot and its cap).
- On a themed page a band screen's named colours are the theme's (`"fg"` its ink, `"dim"`, `"faint"`,
  `"line"`), and a `g.envelope`, `g.filter`, `g.lfo` or `g.mix` without a `color` takes its accent. A
  pointer's line and a fader cap's line are drawn in whichever of ink and ground stands out on the cap.
- The touched control stays in the slot's colour, as on every front panel; Push's two rows (the device,
  the pages) stay Push's. A front panel and a page's own screen draw themselves: the theme is for the
  pages Pung draws. Choose it from the front panel's and band screens' own colours, so a page turn stays
  in the same instrument.

## How the module's values read (`push.display`)

A module that answers bare numbers (Surge's attack as a log2 of seconds, a cutoff 0..1) shows them
as such wherever Pung writes a value: its own pages, the name and value row under a screen, the
values a screen gets in `v[k].display`. The screen file, which knows what they mean, says it once:

```js
push.display(function (key, raw) {
  if (key === "amp_attack") return { value: Math.round(1000 * Math.pow(2, +raw)) + "", unit: "ms" };
  if (key === "cutoff") return Math.round(20 * Math.pow(1000, +raw)) + " Hz";
  // nothing: Pung's own
});
```

`raw` is the module's own answer, a string. A third argument, where Pung knows it, is the control as the
device has it now: `{name, type, min, max, unit, options}`. A module whose controls follow its sound (Esspee's
six are other controls with each effect: see *Values*) reads one raw value one way under one sound and another
under the next; read `p.name` or `p.options` rather than assuming one meaning of a key. The function returns a text (the whole reading, as it is to
stand), or `{ value, unit }` (the two apart, as Pung has them for its own values: `v[k].display` and
`v[k].unit`; Pung sets the unit small beside the value, in capitals whatever its case here), or nothing
for Pung's own text. Pung shows a unit by itself only where `chain_params` states one or the parameter's
name and range tell it: a unit that stands only in `ui_hierarchy` needs this.

It is asked once per key, value and control (remembered), never while a frame of the module's own is being
drawn (then Pung's own text stands), and a script error means Pung's own text.

### What the encoders are called (`push.short`)

In the row under a band screen a value shares its column with the name, so a long name is cut ("Kick
Pitch" reads "KICK PI."). Where the page already says what its knobs belong to, the screen file names
them: `push.short(function (key, name) { ... })` returns the name for that row and for Pung's default
pages, or nothing for the module's own (its `short` name in the row, else its name). The detail of a
touched knob keeps the module's full name. Asked once per key and name (a control that follows its sound is
asked again when its name changes), like `push.display`.

```js
// SIMIAN: a drum's band says "KICK / BD TONE", so its knobs are PITCH, DECAY, ...
push.short(function (key) { return /^pad\d+_/.test(key) ? nameOf(key) : undefined; });
```

### Keys that do nothing (`push.unused`)

The parameters no compartment names get pages of leftovers after the compartments. A module may declare
keys that turn nothing: a switch its engine no longer reads, the keys of an engine its list never offers.
`push.unused(["grv_type", "gen_seed", ...])` gives them no page in Pung's view (Live and the web page still
list them). Say why beside it, from the module's source. A read-only value a compartment draws live
(`live_keys`, Omega's sequencer step) gets no page of its own either; it needs no entry here.

## An engine's envelope times (`push.envelopeTimes`)

Pung runs every note through an envelope in time (UX-GUIDELINES.md, *Envelopes*). Where a knob says its
time (`250 ms`, a key ending in `_ms`, a range in seconds) Pung knows it; where it does not, Pung
estimates. An overlay that knows the engine says it instead, and draws nothing for it:

```js
push.envelopeTimes(function (env) {
  // env.stages: one per drawn segment, in order: {role, label, key, raw,
  //   level_key, level, plateau}; raw and level are the knobs' raw values (null: unread)
  // env.rates: the stage knobs are rates; env.value(key): any knob's raw value
  return env.stages.map(function (s) { return s.plateau ? null : secondsFor(s); }); // null: Pung's estimate
});
```

It is called when an envelope is drawn or watched (never on the live clock's tick) for every envelope
Pung recognizes on the module's pages, its screens' `g.envelope` and the web page alike. Mini-JV's gives
the JV-880's measured tables; Dexed's runs msfa's envelope on the patch (memoised: the same rates and
levels give the same answer).

**On the web page.** `GET /api/devices/<n>/compartments` lists them, with the one the Push shows now
(`shown`); `POST /api/devices/<n>/compartment {"id": ...}` turns the Push to one. Pung's own page shows them as
its sections, and a strip over a module's own `web_ui.html`. On Pung's own page a compartment with a
`screen` shows that screen at the top of its section, drawn by the same code from the device's values:
`GET /api/devices/<n>/compartments/<id>/screen.png` (a web render never counts against the Push's budget). A module's own page is sent
`{type: "compartment", id, label, keys}` when the Push turns to another compartment, and may send
`{type: "showCompartment", id}` to turn the Push.

## Values (`v`)

`v[key]` has `value` (the raw string from the module), `frac` (0..1 in its range), `display` and `unit` (as
the native page shows them), `name`, `type` (`float`, `int`, `enum`...), `min` and `max` (the range the module states), `options` (an enum's choices, in order), and `known` (false until a value has been read: then `frac` is 0 and
means nothing, so draw a neutral shape). `v.$touched` is the key under a finger, or `""`. `t` is a time in
seconds, for motion.

**The device's controls, as they are now.** Name, type, range and options are what the device's module
says now, not what it said when it was first read. Nearly every module says its controls once; a few say
them anew with the sound (Esspee: the effect chosen from its list decides what each of its six controls is,
its range, whether it is a switch, and how many there are; a PLAYER's Style decides the list its Pattern Name
chooses from). Pung reads a device's controls again after a sound, a state or a list choice, and where the
module answers `is_loading`, on its fall from 1 to 0 (`src/follow.go`); the screen is then drawn from them.
So a screen for such a module reads `v[k].name`, `v[k].max` and `v[k].options` on every frame and draws the
control it finds. A key the current sound does not have comes with no `type` (only `value`, `name` = the key,
`known`): leave its place empty. Pung's own pages show only the controls the sound has, and a compartment's
key the sound lacks gets no encoder.

**The sound, live (`v.$live`)**: a widget or a screen is told what the device's sound is doing (see
UX-GUIDELINES.md, "Live pictures"). `known` (false: no device sound to tell of); `level` (the output,
0..1 of the loudest of the last seconds) and `db` (dBFS); `held` (notes down) and `notes` (note-ons
ever: a change says a note began); `since_on` and `since_off` (seconds, -1 never); `voices` (each held
note and each let go in the last 6 s: `{note, vel, held, age, released}`, seconds); `playing`, `beat`,
`bpm` (Live's transport). While the sound moves, Pung draws 30 frames a second; draw motion only from
these or from your module's own state, never as decoration.

**Values your module drives (`live_keys`)**: `push.compartment({..., live_keys: ["live_voices"]})`
names keys of the module's own state (a voice's level, an LFO's phase) that Pung reads **every frame**
while that compartment shows, and gives in `v` like any other. Keep the module's `get_param` for them
cheap and lock-free: it is asked 30 times a second.

**Modulation, live (`live_mod`, `v[key].now`)**: every synth shows its modulation moving (UX-GUIDELINES.md,
Live pictures, *Modulation*: a design imperative). A module answers `get_param("live_mod")` with the
controls its modulation moves and where the sound has each now, in the parameter's raw units, `{}` at
rest; cheap and lock-free (Pung asks every frame while the sound is watched). Pung's own knobs, its
filter pictures and the encoder row under a screen draw it by themselves. A screen gets `v[key].now`
(0..1 of the range, `undefined` when nothing moves the key): draw a picture from it (the shape the sound
has) and leave the knob's own mark where the knob is, with the sound's place beside it in the modulation
colour. Only a key the screen was given (its pages' and `extra_keys`) has it.

**How far, and every voice (`mod_live`)**: a module that answers `get_param("mod_live")` with, for each control something moves,
from where to where all of it together can take it and where each sounding voice has it now, the newest first
(`{"cutoff": [21.5, 80, 50.2, 64], ...}`, the parameter's raw units; without a note the two alone), has it drawn on every
knob of its strips: a band beside the arc, a tick a voice. A picture gets the same as `v[key].reach` (`[lo, hi]`, 0..1) and
`v[key].voices`. As cheap as `live_mod`: it is asked every frame a strip is looked at.

**Reads that never hold the sound up (`reads_beside_sound`)**: every read of a module is made under the lock its realtime
thread takes, so a panel that reads a lot can cost a block now and then (the system sets the reading thread aside in the
middle of one). An instrument that answers `"1"` to `get_param("reads_beside_sound")` is read without it, while it renders: it
promises that `get_param` touches nothing `render_block` may free or move, and works on a copy of what changes under it. `set_param`,
loading and unloading never run beside a read. Say it only when it is so.

**Undo and redo (`undo_keys`)**: Pung takes back what was done to any module by itself (`src/undo.go`): a gesture is a step, a
control goes back by its value (and what it moved along with it), a route by the route, a sound by the state. A module
may say more with `get_param("undo_keys")`, and has to where it has **buttons** (Empty, Clear, Random, Copy) or controls that
edit whatever is in hand (a step, a place, a layer): such a control's own value is not what it did, and a step back by it does
nothing. The answer is one object; a key in it is a name, or a beginning that ends in `_`:

| | |
|---|---|
| `"skip": ["map_", ...]` | only says what is looked at or listened to, or writes a file: never a step |
| `"state": ["rt_", "seq_", ...]` | edits something behind it, or is a button: the whole state goes back |
| `"where": ["ly_edit", "seq_step", ...]` | chooses what the other controls are about, in the order to set them: no step by itself; a step back takes that thing in hand again first |
| `"plain": ["seq_keep", ...]` | goes back by its own value though `state` or `whole` would have it: a setting the state does not carry |
| `"sets": {"tap": "tempo"}` | a button that sets another control: that one goes back |
| `"lasts": ["seq_record"]` | a switch while which playing changes the sound: its step waits for what is played |
| `"whole": true` | everything goes back by the state for now (one hand on two layers) |
| `"with": "state_smooth"` | a key that takes a state as `state` does but lets the notes that sound go on |

It is asked at each new step, so it may depend on how the instrument stands. Do not count on Pung seeing what a control moved
along: it looks at the controls a host knows (256 at most); a control that moves another belongs in `state`. A check that turns
every control, takes it back and compares the state is worth more than any list written by hand.

**A page that is there while a control says so (`when: "key=Value"`, `"key!=Value"`)**: a tab of a strip, with its card, only
while that control has (or has not) the value, said as the option's name or its number: the pages of the effect that stands in the
open place of a row, a list to choose from while the place is empty (a row of effects). The control is read with the
compartment's; while it is not read yet its own first state stands for it. When the page played stops being there, the first of
those that are takes its place. A Push has every page. A card may say `quiet: true`: it is never the lit one (it stands beside what
its page plays: the row beside the open place), and `with: "*"`: the card before it, whichever page's that is now, stands for this
page too (a last page every effect has alike).

**A page without a tab (`strip: false`)**: a page of a compartment that a strip leaves out because its controls are taken elsewhere there
(in the head, in a card); the Push still has it. **A number that is counted** (a stack's voices, a bend range) says `"stepper": true` in
`chain_params`: a minus and a plus in the row however many values it has (without it: up to seven).

**A source in the hand (strips)**: a page's row may hold two cells that are no control. `"arm:<source>"` ("Touch a control") puts
that source of the `mod_map` into the player's hand: every strip marks what it can move, and a control turned is a route,
as deep as the turn; Done, Escape or the cell again ends it. (`"arm:look"`: the source the page looks at,
`"look"` in the `mod_map`: a page of several sources with a list to choose one. `"arm:look:<key>"`: another such page, whose list is that control: `"looks": {"<key>": "<source>"}`.) `"goto:hand"` ("Go to") leads to the control the module's route
in hand moves (`"hand": {"src", "dst"}` in the `mod_map`), `"goto:<key>"` to that one. `"do:<key>|<word>"` is a button: the key's name over it, the word on it; a press gives the key 1 (`"do:trim_shuffle|Shuffle"`: a new draw of a synth's voices). A picture has `g.grip(x, y, w, h, {arm: "<source>"})` for the same press, `v.$hand`
(the source in the hand, or "") and `v.$pung` (Pung's own routes: `source, name, key, amount, both, now`). A Push shows
neither cell: it has ASSIGN. A control's card (the other button, or a finger held still) lists what moves it. With `"full": true`
in the `mod_map` its routes carry `"by"` (a second source that scales it), `"floor"`, `"shape"`, `"all"` (one value for all voices) and `"on"`, and `mod_set`
takes them, each alone or together, `"amount"` left out where it does not change, and `"keep": true` for a depth of 0 that is on its way through nothing. `"knobs":
[{"src", "dst", "key"}]`: depths that are controls of the panel's own (a filter's envelope amount), shown on the card and turned there.

**Assigning modulation (`mod_map`, `mod_set`)**: Pung's ASSIGN screen (UX-GUIDELINES.md, *Assigning
modulation*) asks the module for `get_param("mod_map")`:
`{"sources": [{"id", "name", "dests"?}, ...], "dests": [keys a route may reach] (absent: every knob; a
source's own "dests" narrow them for it, a synth of fixed routes),
"routes": [{"src", "dst", "amount", "bipolar"}, ...], "names": {"pitch": "Pitch", ...}}` (bipolar: both
ways around the knob; leave it out where the synth has no such choice; names: destinations with no knob of
their own, by the name the screen gives them: put them in `dests` too), an amount being -1..1 of the
destination's range, the sources in the order a player reaches for them. A destination that moves a knob
from where it stands is that knob (an oscillator's pitch: its semitone knob, the root of the route). It sets one route with `set_param("mod_set",
"{\"src\":..,\"dst\":..,\"amount\":..}")` (and `"bipolar"` when the screen flips it), 0 removing it; the module finds a slot of its own matrix for a
new one and keeps routes it was given in its state. Answer with the full length when the buffer is too
small (`snprintf`'s way): Pung asks again with room for it. **Leave whole JSON in the buffer all the same**
(the entries that fit, and `"truncated": true`): the chain host reads the buffer as text whatever the
length says, and an answer that wrote nothing hands it leftover bytes. **Nothing in a read may allocate
or do work that grows with the instrument**: on a Move every read is served on the audio thread
(the module format's `docs/MODULES.md`). Surge's first `mod_map` built a `std::string` and asked the synth for every
control from every source: 176 to 262 microseconds and nine allocations a read on a Push; read from the
synth's own route lists it is 15 to 18 and none (2026-11-28). And answer `<key>:effective` with the
number `live_mod` gives for that key: it is how the module format's own pictures ask for a value a module moves.

**A module's own web page, live**: while it is shown, Pung's page streams the sound and posts every frame
to it as `{type: "live", frame}`: `frame.info` is `v.$live` above, `frame.keys` the module's `live_keys`
(as `"synth:<key>"`), `frame.envs` / `frame.lfos` / `frame.spec` what Pung's own pictures show, `active`
whether the sound moves. Frames come 30 times a second while it moves and now and then at rest; none come
while the page is hidden. Mini-JV's page draws its chip's voices from `frame.keys["synth:live_voices"]`.

## Rules

- **Earn the pixels.** A picture must be substantially better than the native page and reflect the nature
  and spirit of the instrument. Otherwise leave the native page alone. Where widgets fit in the larger
  standard (compartments, custom screens): `DESIGN-v2.md`, "Design principles".

- A draw has **8 ms** a frame. One slower frame is allowed (curves computed the first time); three in a row
  over 8 ms, a draw over 40 ms, or a script that throws switch the picture off until Pung restarts. The
  native page comes back and the top bar says `MODULE UI OFF`. The log says why.
- The panel has 16-bit color: gradients show steps. Use flat colors and 2-pixel lines.
- **A user can always get back**: a front panel shows only while the device is open, and the way back and the page row are drawn over it on opening, on a page turn and while the jog wheel is touched.
