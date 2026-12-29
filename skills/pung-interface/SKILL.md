---
name: pung-interface
description: Design and write an instrument's screen for Pung, its screen file (push_ui.js) - its designed hardware interface, written once and shown by every hardware interface Pung has (a Push 3, a device's window in a VST3 or Audio Unit host, the Pung Rack, an iPad, Live's device chain, a Push 3 in Control mode) - the instrument's theme, readable values, compartments and pages, strips and cards, controls taken where they are drawn, widgets, band screens, front panels with segments, Pung's live envelope, filter and LFO pictures and modulation display. Use when asked to create, improve or review a module's screen, front panel, widget, theme, compartments or page layout for Pung, or to check one against Pung's UX guidelines.
---

# An instrument's screen

In the **Open Instrument format** an instrument is an engine with two interfaces on it: a hardware
interface, one per kind of hardware, and a web interface. Every kind Pung draws shows the same thing: **the
instrument's screen**, 960 x 160, with eight controls under it. They show it in two ways, and one file serves both:

- **As a Push shows it**: one compartment at a time, under eight encoders and two rows of buttons. A Push 3, a Push 3
  in Control mode beside a computer, and Live's device chain (through Pung's Max for Live device).
- **As strips**: a compartment is a strip, several stand one under the other as the player chose them, and every control
  is taken where it is drawn, with a finger or a pointer. An iPad, the Pung Rack, and a device's window in a VST3 or
  Audio Unit host on a Mac, a PC or a Linux computer. (On computers from the Pung after 0.19.0.)

More kinds may come.

An instrument gets a complete, playable screen from Pung with no code at all: **Pung Default**. A screen file
named `push_ui.js` (the name is the first hardware's, kept) adds to it, up to a front panel that draws the
whole instrument: **Pung Custom**. It is the instrument's **designed hardware interface**, written once: you
write nothing for any one kind, and a kind that comes later shows it too. Two of the format's rules decide
most questions here: an interface adds no meaning (every name, section and control it shows is the engine's),
and what belongs to an interface (a panel's layout, its segments) is never something a Set or a sound may
depend on.

Your work is that one file. It only draws: Pung owns every control and value.

One kind is not Pung's to draw: **an Ableton Move**, where an engine in the module format plays under Schwung
(built on Schwung, MIT). Schwung draws the instrument there, with a Move interface of the module's own (`ui.js`,
in Schwung's format, documented by Schwung) or its default. This skill does not write one.

Say "the instrument's screen" or "its screen file" for it, never "the Push's screen": the Push is one kind of
hardware interface, named where a sentence is true of it alone (its encoders, putting a file onto one). One
kind asks something of the drawing: a Push in Control mode, outside the Push's edit mode, squeezes the frame
into the 140 rows above Live's track names, so keep the smallest text and lines readable (UX-GUIDELINES,
section 3).

## Read first

- `references/OPEN-INSTRUMENT.md`: how Pung looks at an instrument (Pung's own, a draft): what an
  interface is and is not.
- `references/overrides.md`: the whole API (`push.*`, `g.*`, `v`), with every option. Read it before
  writing any code; do not guess a call from its name. *In a strip* and *Touched where it is seen* are the two
  sections older screen files knew nothing of.
- `references/UX-GUIDELINES.md`: what good looks like. For a screen file read section 1 (compartments, strips and
  segments: three words, never mixed), section 3 (the screen: its
  geometry, colour, type; "The controls" only for a front panel), in section 4 "Recognized structures"
  and "States", section 5 (custom screens: the bar and the rules), in section 7 "Live pictures", and
  section 8 (the review checklist). The rest is about Pung's own pages and its web page: skip it.
- `examples/theme-only.js`: the smallest useful file. `examples/theme-and-values.js`: a theme, and the
  module's bare numbers given their units. `examples/front-panel.js`: a complete front panel with
  segments, as shipped.

The references are copies of documents in Pung's repository (`docs/`); where they cite another document
or a source file, it is there: https://github.com/rgeissen/push-hack-pung

## What you need to know about the module

Its parameters (`chain_params`: each key with its name, type, range, options) and its pages
(`ui_hierarchy`). They are what the module answers; take them from

- the module's source code (it builds these two answers), or
- `scripts/screens/probes.json` in Pung's repository, which holds both for every module of Pung's instrument catalog
  (`<id>` > `probe` > `meta`), or
- a Pung that has the module: `module-screen.json` in its data folder ("On a Pung", below), the same shape.

And the instrument itself: how the original is laid out and how it speaks of its parts.

## Look at the default first

Before writing anything, see what the module already has. In a clone of Pung, on a Mac, a PC or Linux, with Docker
(`make image` once builds the image):

```sh
docker run --rm --platform linux/amd64 -v "$PWD":/w -v push-hack-pung-gomod:/root/go/pkg/mod \
  -w /w/src push-hack-pung-builder sh -c 'PUNG_GALLERY=/w/build/gallery \
  PUNG_GALLERY_CACHE=/w/scripts/screens/probes.json PUNG_GALLERY_ONLY=<id> \
  CGO_ENABLED=1 go test -count=1 -run "TestGallery\$" .'
```

It writes every page of the module as a Push shows it (`build/gallery/<id>-NN-<PAGE>.png`, the whole
960 x 160 frame, the module's real parameters and the values it starts with), with the module's screen file where
`overrides/<id>/push_ui.js` holds one and Pung's own pages where it does not. Pictures of other instruments are written
beside it: yours begin with its id. A module is drawn only if it has a record in the cache file; for one that is not in
`probes.json`, give a Pung's `module-screen.json` as `PUNG_GALLERY_CACHE`.
`PUNG_GALLERY_VALUES=<dir>` with a `<id>.json` (`{"key": "raw value"}`) draws other values: use it to
look at the ends of the ranges.

Run this again after every change. It is the check for everything up to compartments.

## Decide how far to go

Go one step at a time, look at the gallery, and stop where the next step would add nothing.

1. **Nothing.** Pung builds pages from the module's parameters and draws its own live pictures for the
   envelopes, filters, LFOs and mixers it recognizes among the keys.
2. **A theme** (`push.theme`): the module's own ground, ink and knob style on Pung's pages, on a Push's
   display (windows, the Rack and the apps draw those pages alike for every instrument). Every module
   should have one, an effect as much as an instrument; it is four lines. Keep `accent` apart from
   the slot's colour, which means "touched" (orange in the gallery; another device has another): an
   accent close to it makes every knob look touched.
3. **Readable values** (`push.display`, `push.short`, `push.unused`). Pung shows a unit only where
   `chain_params` states one or the name and range tell it. A page of `0.40` and `400` needs
   `push.display` (a unit that stands only in `ui_hierarchy` is such a case). Short names for the row
   under a screen; no page of knobs that turn nothing, said from the module's source code, never guessed.
4. **Compartments** (`push.compartment` with `pages`): the instrument's own sections, in its own words
   and order. Not for a module whose one page is already right. They are the step that pays most: a compartment is
   a screen on a Push, a strip the player can put beside others everywhere else, and a section of the web page
   ("Compartments and strips", below).
5. **A widget or a band screen** (952 x 86 above the encoders' names and values): only for what knobs
   side by side cannot show: a relationship, the whole at once, the instrument's own vocabulary.
6. **A front panel** (`front_panel: true`, all 960 x 160) with **segments**: the instrument as an
   object. It replaces Pung's elements, so it must draw their jobs (below).

The bar for 5 and 6 has two parts. **Say in one sentence what the screen shows that the default
cannot.** And **draw only what is true**: a picture claims how the engine behaves (how a feedback
falls, what a knob does while another is on). If you cannot read that from the module's source code or
measure it, stop at 4: a picture that lies is worse than knobs.

## Rules for every file

- **Names and order are the instrument's**, and the same as on its web page.
- **A value Pung cannot name is left out**, not shown as a number that means nothing.
- **Early pages are full and repeat nothing**: the first pages are also what Live itself lists of the
  device.
- Text is ASCII. A script that throws switches the module's file off (`MODULE UI OFF`).

## Rules for a screen (steps 5 and 6)

- **Envelopes, filters, LFOs and mixers are drawn with `g.envelope`, `g.filter`, `g.lfo`, `g.mix`**, never
  by hand. Only Pung's pictures move with the sound (note dots on an envelope, the spectrum behind a
  filter, an LFO's playhead), and the player knows them from every other module. `color` keeps your
  palette. A page of envelope knobs needs no screen at all: Pung draws its envelope by itself. Their
  points are taken with a pointer in a device's window by themselves.
- **Every control drawn by hand on a front panel gets a `g.grip`** where it is drawn (a fader, a switch, a
  slider): in a window it is then dragged where it stands, a switch turned over by a tap (overrides.md,
  *Touched where it is seen*). It draws nothing and costs nothing on the Push.
- **Motion comes from the sound or the module's state** (`v.$live`, `live_keys`, `v[key].now`), never as
  decoration.
- **The touched control** (`v.$touched`) is drawn in the slot's colour (`"slot"`), and the slot's colour is
  used for nothing else.
- **Unknown is shown as unknown**: check `v[key].known` and draw a neutral shape until a value arrives.
- **A module whose controls follow its sound** (Esspee's six knobs are other controls with each effect):
  `v[key]` is the control the sound has now (`name`, `type`, `min`, `max`, `options`), and a key the sound
  lacks has no `type`. Draw what you find on every frame, never one meaning of a key; `push.display(key,
  raw, control)` is handed the control of the moment as its third argument (`references/overrides.md`, *Values*).
- **Every value is readable as text somewhere** on the screen; fit every text by measuring (`g.text` and
  `g.value` with a width, `g.measure`).
- **A screen gets only its own pages' keys.** A key from another page must be named in `extra_keys`, or
  it silently reads as a default.
- **`g.layer(key, fn)` replaces everything drawn so far**: one layer per frame, drawn first, with
  everything it depends on in its key.
- **Budget: 8 ms a frame for a band screen, 14 ms for a front panel**, measured on a Push, the slowest kind. One
  `g.poly` per curve; what never changes goes into the layer; thousands of `g.fill` calls only inside
  it. Three slow frames in a row switch the picture off.
- **A front panel draws the encoder row**: each encoder's name and value, the touched one, which page
  of how many. `g.knobs({})` draws that row in Pung's standard form, from `v.$knobs`; the shipped
  panels draw their own in the instrument's look (`examples/front-panel.js`), also from `v.$knobs`,
  never from a fixed list. The row is the bottom 56 pixels (y 104 to
  160), where the hands expect it.
- **Segments**: declare each section's `rect` and `keys`; Pung draws the bar over the active one, the
  same on every panel. Do not dim, frame or underline a segment yourself, and leave the 3 pixels above
  its rect free of text.
- 16-bit colour on a Push: flat colours and 2-pixel lines, no gradients.

## Compartments and strips

A **compartment** is a section of the instrument (its oscillators, its filter, its effects) with a name, a place in the
order and its controls. **Pages** divide a compartment, eight controls each. A **segment** is a place on a front panel
that brings eight controls under the hands. Three things, three words: do not use one for another.

Outside a Push a compartment is a **strip**: your drawing, then the row of eight, then Pung's foot (the compartment's
name, the ones before and after it, its pages and segments as tabs). The player adds, hides and reorders strips from a
list, on each instrument for itself, and the choice follows them to their other Pungs. **Every screen file works in a
strip as it is.** These make it good there (`references/overrides.md`, *In a strip*, has every option):

- **Name compartments, pages and segments as a player would search for them**: the list is searched by all three.
- **`shown: true`** on the compartments the instrument should open with; without it, the first one alone.
- **`group: "Effects"`** on every compartment once there are more than about eight: its heading in the list. Neighbours
  together, each heading once.
- **A tab says something new.** A page that only repeats a segment gets no tab; give a page that gathers more a name
  that says what more it has.
- **Begin the names of one element's pages with the element**: `Osc 1`, `Osc 1 Table`, `Osc 1 Shape`. Where a strip's names
  do not all fit they stand under `Osc 1`, and a press on it goes to the next; `Table 1` would stand alone.
- **Nothing of a panel below row 140**: on a Push in Control mode Live's track names are there.
- **Leave `y` above 142 free** of your own row whenever `v.$segmode` is set: Pung's foot stands there.
- **A `g.grip` over every control you drew by hand**, as large as it can be without lying over its neighbour's.
- **`card`** where a panel or page is a dashboard of pictures and not a faceplate: one picture per segment or page, on
  Pung's ground, in Pung's two colours. Cyan (`"mod"`) is the sound, orange (`"slot"`) is what the player set.
  A faceplate, the instrument as an object, stays a front panel and keeps its look.
- **`row(v, keys)`** where controls mean other things with a mode: names written out in full ("Wave position").
- **Keep nothing between two drawings** (a page, a mode, what was touched) in a variable: several compartments are on
  the screen at once, drawn by the one script. What is shown is in `v`.
- **On a light page** Pung turns the colours itself. Draw for a dark ground, look at it once in the light, and use
  `push.theme({ light: "own" })` only where its guess is wrong.

A compartment's choice and place are the player's: nothing a Set or a sound needs may depend on them.

## Looking at a screen with no hardware

The gallery above draws the screens as a Push shows them. **As strips**, the same test with the look named, then a page
that draws what it recorded, as an iPad and a computer's window do:

```sh
docker run --rm --platform linux/amd64 -v "$PWD":/w -v push-hack-pung-gomod:/root/go/pkg/mod \
  -w /w/src push-hack-pung-builder sh -c 'PUNG_LOOK=strip PUNG_GALLERY_LOOK=strip PUNG_GALLERY=/w/build/strips \
  PUNG_GALLERY_CACHE=/w/scripts/screens/probes.json PUNG_GALLERY_ONLY=<id> \
  CGO_ENABLED=1 go test -count=1 -run "TestGallery\$" .'
python3 -m http.server 8011 --bind 127.0.0.1     # in the repository's root
```

Then open `http://127.0.0.1:8011/scripts/look-view.html?d=build/strips&f=<id>-00-<PAGE>&s=1,2` (`f`: the names of the
`.json` files written, without the ending, separated by commas; `s`: the sizes; `&light=1`: on a light page, `light=2`: the
faceplate light too). This run may end in `FAIL` over Vavra's segments: a known limit of the test, not your file's; what
it says of your own id counts.

A second test draws each screen and widget
alone, with made-up values, and fails on a script error:

```sh
docker run --rm --platform linux/amd64 -v "$PWD":/w -v push-hack-pung-gomod:/root/go/pkg/mod \
  -w /w/src push-hack-pung-builder \
  sh -c 'PUNG_SHOTS=/w/build/shots CGO_ENABLED=1 go test -count=1 -run TestShippedOverlaysDraw .'
```

It draws every shipped file, yours among them: `build/shots/<id>-<compartment>-false.png` (nothing
touched), `-true.png` (a key touched), `-mod.png` (every value moved by modulation), `-pageN.png` (a
page's own screen), `<id>-widgetN-...png`. A file with no screen or widget writes no picture here; that
it loaded without an error is what the test says of it. The values are numbers where the module would
give names, so a filter type or an LFO shape may draw empty: the test's limit, not the screen's.
Timing on a computer says nothing about a Push, the slowest kind.

Look at every picture: text that is cut, overlaps, an empty shape where a value was expected.

## On a Pung

Your own screen file wins over the one Pung ships. Put it in Pung's data folder, at `overrides/<id>/push_ui.js`,
and **restart Pung**: it keeps a screen file loaded.

| Where Pung runs | Its data folder | Restart |
|---|---|---|
| A Mac | `~/Library/Application Support/Pung` | `launchctl kickstart -k gui/$(id -u)/live.pung` |
| A PC | `%LOCALAPPDATA%\Pung` | `%LOCALAPPDATA%\Pung\app\pung.exe -agent restart` |
| A Linux computer | `~/.local/share/Pung` | `systemctl --user restart live.pung` |
| A Push | `/data/push-hack/data/pung` | `/etc/init.d/push-hack-pung restart` |

- On a Mac, a PC or a Linux computer, open the device's window in a host, or its panel in the Pung Rack: add every
  compartment from the list, press every tab, drag every control where it is drawn, play a note through the pages that
  should move. On a Mac or a PC with Max for Live, look at Live's device chain too: it shows the Push's way.
- On a Push, the screen as it shows it: `GET http://<push>:7701/api/display/mirror/frame` (a 1920 x 320 PNG);
  how long your draw takes: `module_ui_draw_us` in `GET http://<push>:7720/api/surface/state`. Walk every page,
  turn every encoder, play a note through the pages that should move.

## When you hand it over

Describe the instrument's hardware interface as the format does ("default" or "designed": one screen,
shown by every kind). Say what step you stopped at and why, the one sentence for each screen, what you
rendered and looked at, on which kinds you saw it, and what you could not check (timing on a Push, real
values, motion with sound). Then go
through the review checklist (UX-GUIDELINES section 8) and name the lines you could not verify.
