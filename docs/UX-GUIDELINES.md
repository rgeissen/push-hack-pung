# Pung UX guidelines: the instrument's screen and the web, hand in hand

For anyone who draws a Pung interface: Pung itself (the default view), makers writing an instrument's
screen (`push_ui.js`, shown by every kind of hardware interface: a Push 3, a device's window in any VST3 host,
Live's device chain, a Push 3 in Control mode; `OPEN-INSTRUMENT.md`), and makers whose `web_ui.html` sits
beside it. Where these rules speak of the Push, its encoders and its buttons, they speak of the screen's own
controls, which every other kind reaches in its own way ("One grammar of gestures"). The design principles these rules
serve are in `DESIGN-v2.md` ("Design principles"); how to write the code is in `overrides.md`. This file
says what good looks like, and what a review checks.

## 1. One instrument, two surfaces

A module has one structure: its **compartments** (one compartment = one Push screen = one strip in a window = one web
section).
The Push and the web page are two views of that one structure, and each one does what the other cannot:

| | Push | Web page |
|---|---|---|
| Shows | one compartment at a time, under the hands | every compartment at once |
| Changes values with | 8 encoders, with touch | sliders, menus, dragging the pictures |
| Strength | playing: eyes on the music, hands on the knobs | overview, precise entry, editing away from the device |

**What a compartment means is the module's; how it is shown is the hardware's** (the owner, 2026-11-28).
The Push and the web page are the first two of more: a computer's plugin window, a tablet, other hardware
with other screens and other numbers of controls. A compartment is the same thing on all of them: its
identity, its name, its place in the order, the controls that belong to it and what they mean. Each kind
of hardware shows it in its own way (one screen of eight encoders here, a panel with everything at once
there, two pages of four knobs somewhere else). So a module says once what its compartments are, and a
drawing for one hardware (a Push screen's pixels, a front panel's segment positions) never decides what a
compartment is or which controls it has. Today both stand in one file, `push_ui.js`; when a second kind
of hardware gets drawings of its own, they go beside the Push's, under the same compartments.

**Where there is room, a compartment is a strip, and the player chooses the strips** (2026-12-21 and 22; the design and
what was decided: `overrides.md`, "In a strip", for makers; `src/strip.go`, `src/strips.go`). On an iPad, in the Rack
and in a device's window on a computer:

- One strip per compartment, 960 x 160 in its proportions at any size, never laid out differently for a display.
- A strip is the pictures (a front panel, or cards), the row of eight, and the foot: the compartment's name (a press lists
  all of them), the ones before and after it, its pages and segments as tabs.
  Where the names do not all fit, the pages of one element stand under one name (Osc 1 for Osc 1, Osc 1 Table, Osc 1 Shape), with
  a small 1/4 at the one shown: a press on it goes to its next page, round to the first. Where they fit nothing of this is seen
  (the owner, 2026-12-27; `strip_row.go`, `tabGroups`).
- Over the strips, a bar: a chip for each one shown (its cross hides it, with Undo; a drag, or Alt and the arrows, moves
  it), **Add**, a map of every compartment, *The maker's view*, and *Panel | Sounds*.
- An instrument opens with what its maker named (`shown`), else its first compartment. The choice is the player's, per
  instrument, on all their deployments; it is never in a Set, a sound or a stack.
- **Every element is taken where it is seen**: a drag moves the value from where it stands, Shift is finer, a double click
  is the default, a tap does what the element says (turns a switch over, opens a list, selects a section).
- Undo and Redo stand on every instrument's page (two arrows beside its head's control, or in the bar) and name what they take
  back; Cmd or Ctrl Z, with Shift forward again. In a host's window the keys are the host's, the arrows work there too.
  The Rack has two of its own in its bar, for chains, devices, zones and levels; there Cmd Z takes back the last thing done, in the
  Rack or on a device.
  On a Push the Undo button is Pung's while Pung's view is up (Shift + Undo: again), lit while there is a step, and Live's everywhere else.
- Two colours carry it: orange is what the player set and touches, cyan is the sound now. Pung's own modulation is magenta.
- A Push shows one compartment at a time and has them all; the strips chosen elsewhere change nothing there.

**Segments are the hardware's** (the owner, 2026-11-28): a segment groups single controls so that a hand
reaches them easily, eight at a time because a Push has eight encoders, at a place on a panel of 960 by
160. Another hardware groups otherwise, or not at all (a pointer reaches every control). A segment's name
comes from the instrument's vocabulary, but it is not part of what the module is: nothing that must hold
everywhere (a Set, a patch, a parameter's identity) may name a segment.

**The rules that keep them together:**

1. **Same names, same order.** A compartment, page or parameter has one name, used on both surfaces. The
   Push writes it in capitals; that is the only difference. Never rename on one surface only.
2. **Same pictures.** A structure Pung recognizes (§4) is drawn from one rule set, in Go for the Push
   (`src/visuals.go`, `src/visuals_shapes.go`) and in JavaScript for the web (`src/web/visuals.js`). The
   files carry the same constants. A change to one is a change to both, in the same commit;
   `make test-visuals` checks them against each other on every page of the fleet.
3. **Same state.** A value turned on the Push moves on the page within half a second, and the other way
   round. The compartment the Push shows is marked on the page, and clicking a section's title turns the
   Push to it.
4. **Same touch.** The stage of an envelope under a finger on the Push is drawn hot; on the page, the
   stage under the pointer or keyboard focus is drawn hot the same way.
5. **A module's own web page follows the compartments too.** Its panels should be its compartments, in
   the same order and under the same names as its `push_ui.js` declares. It is sent
   `{type: "compartment", id}` when the Push turns (go there), `{type: "compartments", enabled: [ids]}`
   when the pills change (show only those), and may send `{type: "showCompartment", id}`.
6. **The compartments are pills over the panel**, each switching its section on or off (remembered per
   module in the browser); a double click (or Alt+click) shows only that one, *All* brings every one
   back. With one on, the Push turns to it when it shows this device. A dot marks the pill the Push
   shows. A pill never moves the Push by itself being switched on alongside others: the page is the
   page, the Push is the Push.

### One interface on every hardware (the owner, 2026-11-28)

**What a module's interface offers, every hardware interface of Pung's offers in the same way**: its
compartments, a custom compartment's screen, the segments a custom front panel is split into, and
modulation on the controls of the selected segment. A player who has learned it on the Push finds it in a
window, and the other way round.

Segments are a custom front panel's, as they have been (`docs/overrides.md`): a module without one has
Pung's default pages and no segments, on every hardware. Nothing is made up for it. (Written wrongly here
for some hours on 2026-11-28: "each page of eight is a segment" was my over-reading of the owner's
sentence, never his.)

Pung holds this as one description of a device (its compartments, a panel's segments, each segment's
controls and destinations, the sources and routes: `src/iface.go`), and its interfaces only show it: the
Push's view with buttons, encoders and the wheel, a window with the pointer (`docs/PUNG-MACOS.md`, "The
device's window"). An interface never has a capability another lacks.

**Default behaviour is core's, custom behaviour is the hardware interface's** (the owner, the same day).
How Pung's own elements behave is decided once, in core, without a word about any hardware: the default
pages, the knob row, the envelope, filter and LFO pictures, segments, the modulation screens, what a source
may reach and why not, how a depth is kept, what Shift, Select and Delete do (`src/iface.go` for the
description and the routes; the table below for the gestures). A hardware interface maps its own inputs
onto that and shows it; it never decides it again. What an instrument's designed panel draws, and how its
own elements respond, is that hardware interface's, for that hardware.
**This is what the Set contract rests on** (`docs/SET-CONTRACT.md`, clause 3): everything a project keeps
(a parameter's value under its number, the device's state, Pung's routes) is written by core's behaviour.
A custom element reads and sets parameters and routes through core and keeps nothing of its own, so a Set
made on a panel on a Push opens the same in a window on a Mac or a PC and on a deployment that has only the
default pages.

**One grammar of gestures** (the owner, the same day: Shift and Select work in a window as on the Push,
"but we must be consistent"). A modifier means on a keyboard what its button means on the Push, in the
same situation, and nothing else. The Push's side is what `surface.go` and `assign.go` do today.

| | On the Push | In a window | A parameter | Modulation, a source chosen |
|---|---|---|---|---|
| Plain | turn an encoder | drag the control up or down, or the wheel over it | sets it | sets that source's depth on it, one way from the knob |
| **Shift** | Shift + turn | Shift + drag | fine steps | the depth both ways around the knob |
| **Select** | Select + turn | Command + drag | (nothing more) | moves the control itself, the root the routes start from |
| **Delete** | Delete + the encoder's touch | a double click, or Delete held + a click | back to its default | removes that route |
| A button | an upper or a lower button | a click on its name over or under the screen | | the source under the screen; MORE, ROUTES, EXIT over it |
| A segment | upper 7, then its lower button | a click on the panel's section | its controls on the encoders | |
| Deeper | the jog wheel nudged right | the other mouse button, or the right arrow key | into a segment | ASSIGN for the eight controls in hand |
| Back | the jog wheel nudged left | Escape, or the left arrow key | out of a segment | out of ASSIGN |
| The wheel | the jog wheel turned | the wheel away from a control, the up and down keys | the next page, or segment | MORE's and ROUTES' pages |
| Shift on ROUTES | Shift + ROUTES | Shift + a click on ROUTES | | every source's routes, not only the chosen one's |

Select has no key on a computer: Command stands for it everywhere (Control where a keyboard has no
Command). No other modifier is given a meaning; a new gesture is added on the Push and in the
window together, in this table first. **The window's side is decided in core** (`src/winview.go`): the
window says what the pointer did and where, and that is turned into the Push's control there. Two things
are a pointer's own and have no counterpart on the Push: a choice (a list, a switch) goes one option
every stretch of the pointer's way, not one a detent with a pause between, and a window is its device:
the way back leads out of a level, never out of the device.

Of the 132 modules of the pack, 56 have a front panel with segments. The other 76 (67 with no screen
file, 9 with one) have none, and until that day had no way to assign modulation, Pung's own sources
included. They have the same way now, on the page shown ("Assigning modulation", below): no segments
were made up for them.

## 2. Three levels on the Push

1. **Push native**: Push's own device view of the Live device. Always there; the fallback.
2. **Pung default**: built from the module's parameters, for every module, with no code from the
   author. It includes Pung's own pictures for structures it recognizes (§4) and any widgets the module
   adds (`push.widget`).
3. **Custom screen**: a module draws a compartment, or one page of it, itself, only where it is
   substantially better than level 2 (§5). Three sizes:
   - a **page screen**: the band over the encoders, for one page (a JV-880 envelope over its eight knobs);
   - a **band screen**: the band, for every page of a compartment (Osirus's filter routing);
   - a **front panel**: the whole panel; Pung draws none of its own elements (JE-8086's Patch, Mini-JV's
     Macros, Dexed's Algorithm).

Most modules should never need level 3. **The default must be world class on its own**, because it is
what nearly every module will show.

## 3. The Push screen

### Geometry (960 x 160)

| Band | y | Holds |
|---|---|---|
| Header | 0 to 22 | the device's name box (left); on the right the track, `COMPARTMENT / PAGE`, the level meter and the page indicator `< 4/34 >` |
| Picture band | 26 to 112 | knob cells, widgets, Pung's pictures, a custom screen (952 x 86 at x 4) |
| Name and value row | about 112 to 128 | under a picture: each encoder's name and value |
| Bottom row | 138 to 160 | the chain or Live's tracks |

Eight columns of 120 pixels, one per encoder. **A picture covering columns 3 to 6 is about encoders 3 to
6**: place things over the knob that changes them. A custom screen may break the columns, but the name and
value row below it never does.

**The same frame is shown in more places than the Push's own screen** (Pung 0.9.0): a device's window on a
Mac or a PC, Live's device chain through the Max for Live device, and a Push 3 in Control mode beside a
Mac or a PC
(`docs/PUNG-LIVE-WRAPPER.md`). There, outside the Push's edit mode for the device, Live draws its row of track
names over the last twenty rows. Pung's bar stands there on a Push by itself; it is left out, and the rest is
shown to the pixel, one row higher (`faceRows`, 2026-12-27; before, the whole frame was squeezed and blurred).
A screen writes nothing for that, but **nothing of a panel may stand below row 140**: what does is Live's there.

### Colour

The panel has 16-bit colour and no alpha. Gradients show steps; a translucent fill does not exist. To
fade a colour, mix it toward black (`mixColor` in Go; `color-mix(in srgb, var(--slot) 28%, #000)` on the
web).

| Token | Go | Web | Means |
|---|---|---|---|
| slot | `slotColor(i)` | `--slot` | this device's identity; **the thing being touched or edited** |
| fg | `cFg` | `--fg` | values, lines, the shape itself |
| dim | `cDim` | `--muted` | names, labels, secondary text |
| line | `cLine` | `--line` | baselines, separators |
| faint | `cFaint` | `--raise` | column rules, empty areas |
| mod | `cMod` | (cyan) | a second trace beside the first (filter 2 next to filter 1), modulation |
| warn | `cWarn` | `--warn` | errors only (`MODULE UI OFF`) |

Slot colour is precious: it means "this is yours, now". Use it for the touched element and the
selection, and for fills at 28% toward black. Never use it for decoration.

### Type, lines, shapes

- Labels: Tamzen capitals, 7 px a character (`g.text`). Values: the value face (`g.value`), 16 px.
- Lines: 2 to 2.2 px at rest, 3.5 px when touched. Handles: 3 px dots at rest, 4.5 px when touched.
- Fills: flat, under their line, the slot colour mixed toward black.
- Guides (a level, a centre line): 1 px, dashed or dim.
- Text is ASCII. Room is short: **truncate a name, never a value**.
- **Text is fitted by measuring it, never by counting letters.** The value faces are proportional; a
  count of 7 px a letter let `Bank Sel +.` cross its box. Pung's helpers (`draw.go`) and a widget's
  `g.text`/`g.value` with a `maxWidth` do it:
  - a label is cut, ending in `.`;
  - a value goes to a smaller value face first, and is cut only where that does not hold it either;
  - **a number is never cut** (`-240.` reads as another number): it is shortened, `-24000` to `-24K`,
    or not shown. A range's two ends are shortened together (`-24K` and `24K`, not `-24K` and `24000`).
- Neighbouring columns keep 16 px between their texts, so a row of values reads as columns.

### The controls: Push's own device view

Pung's view works as Push 3's device view does. This was **measured on a Push** (standalone, with Meld
and a chain of nine devices, 2026-11-16), not taken from a manual, and `src/controls_test.go` pins it:

| | Upper display buttons | Lower display buttons |
|---|---|---|
| **Chain level** | the track's devices, the selected one filled, then `+` | Live's tracks |
| **Device open** (the earlier look) | button 1: `< NAME`, back; button 7: `SEGMENTS` / `EXIT` (a front panel with segments); button 8: `SOUNDS` | the device's pages, the shown one filled; in segment mode the panel's segments |

- **A device's button selects it; the selected one's opens and closes it.** Another device or track
  selected: back at chain level.
- **A front panel opens with its device**: when the page shown is a module's full-panel screen
  (`front_panel`), selecting the device opens it at once, so the panel is what you see first. Button 1
  still goes back to chain level, and it stays there until another device is selected.
- **The encoders edit at both levels**: at chain level they show the selected device's last page.
- **Segments: any part of a front panel under the hands.** A front panel shows the whole instrument; the
  screen file may cut it into segments (`segments` in `push.compartment`, overrides.md), each a place on
  the panel and up to eight keys. In the open device upper button 7 then reads `SEGMENTS` (lit):
  1. Press it: **select mode**. The lower buttons name the segments, and Pung outlines each one on the
     panel with its number and name, so the hand sees which button is which part. Upper 7 again, upper 1
     or a jog nudge left: back to the overview.
  2. Press a lower button: **segment mode**. The encoders play that segment's keys (names, values, touch,
     Delete + touch, through Live as always), the panel's encoder row relabels itself, and a bar in the
     slot colour lies along the active segment's top edge (its heading may light up too, in the panel's
     idiom). Nothing is dimmed: the rest of the instrument stays in view. The lower
     buttons keep naming the segments, the active one white: another segment is one press away.
  3. **The jog wheel walks them without a look at the buttons**: in segment mode (choosing or in one)
     turning it steps to the next or previous segment (it stops at the ends); a nudge right goes into
     the first segment from the overview, then on to the next (after the last, the first again); from
     the overview **Shift + the wheel** goes straight in (right the first, left the last). In the
     overview the wheel alone steps pages, as always. A nudge left goes back out.
  4. Upper 7 is EXIT: back to the overview's encoders and page tabs (a jog nudge left too: right is
     one level in, left one level out, as Push's jog). Choosing, it reads `EXIT`; in a segment Pung
     draws **no top row at all** (the device's name, SOUNDS and EXIT say nothing there, and the jog
     turned does not bring them): upper 7's white light and the filled segment name below say the
     mode. Upper 1 leaves the device, as always; leaving it, a page of another compartment or another
     device leave segment mode too.

  Upper 7 is lit where the panel has segments and white while the mode is on; the lower buttons are lit
  for the segments then. While the mode is on, the bottom 18 pixels (the segments' names) are Pung's.
- **Rows scroll as Push's do**: an arrow on the last button while more follow, on the first once
  scrolled, one step a press (`rowSlots`).
- **The jog wheel** (the earlier look; what it does in the new one, which a Push shows by itself: *The new look*, below): at chain level a focus along the devices (framed), its press opens the focused one;
  in an open device it steps the pages, and past the last page goes on to the next device in the chain
  (before the first page, the one before), as Push's own jog moves through devices and their banks in
  Live 13; a nudge left goes back. In a device's window, which is the one device, the jog stops at its ends
  and a nudge left on its top level stays; in Live, Pung's Max for Live device moves Live's selection on.
- **One level further in, for a device with something inside**: a module may name what a page is about as
  a key that can be walked (`wheel` in `push.compartment`: Stacks names the chord the knobs edit). In the
  open device a nudge right goes in: the wheel walks that key, its press sets `wheel_press` (Stacks: hear the
  chord), a nudge left comes back to the pages. The same grammar as Push's own levels; a module that names
  nothing has no such level. The screen is told (`v.$wheel`) and must show which level the wheel is on.
- **The two small encoders left of the display stay Live's** (volume, tempo), in every view. A shortcut on
  the volume encoder was tried for the walk and taken out again (2026-11-19): everything goes through the jog
  wheel, as on Push.
- **D-pad left / right are the tracks**, at both levels.
- **How a turn feels** (the owner, 2026-12-28; `src/encfeel.go`), for a hand on an encoder only: a pointer's drag in a window is
  what it was. A **frequency or a time** (a unit of Hz, kHz, ms or s, from 0 or a hundredfold range) is walked by ratio, so
  a step is as far to the ear at the bottom as at the top, at most 2.5 % for a slow one; Pung goes by the unit the module declares. A **list of more than 16
  entries** goes one by one. That is all, unless the player switched on **Encoder acceleration** (`encoder_acceleration` in
  `settings.json`, off by default: the owner, 2026-12-29). With it, a long list moves several at a time once a fast turn lasts a
  quarter of a second, and a **fast turn** covers up to four times as much of a range; a slow one is as before, and Shift is never faster.
  **Every such turn starts slow**: letting go of the encoder, a pause or turning back ends it, and the next builds up again. From
  which speed on a turn is fast (`gainFrom`, `gainFull`) is a guess until it is measured with a hand on a Push.
- **Push's verbs**: Shift fine; Delete + touch resets a parameter to its default (the module's own, else
  Live's); Mute + a device's button switches it off and on, and its parameters grey out; Delete + a
  device's button removes it; Mute or Solo + a track's button is that track's.
- **Mute, Solo and Delete stay Live's buttons** (the pads need them: Delete + pad, Mute + pad). Pung only
  reads them. Push takes a Mute or Solo let go within about 0.4 s as a tap on the selected track; when
  the press was used with one of Pung's buttons, Pung puts that track back.
- **A button that offers something is lit; one that does nothing is dark.** The lights are Push's own
  (read off the Push): the chosen device, page or track white, every other option lit in a dimmed version
  of its track's colour, the arrows too. Never a colour so dark it reads as off: Pung's first version lit
  the options in the palette's near-black, and they looked dead.
- **Pung's own additions**, where Push has nothing: in an open device, upper button 8 (`SOUNDS`) and the
  jog press (in the new look Shift + the press) open the sounds (Push puts a device's own actions on those upper buttons); Save saves the
  sound in one press (`docs/SAVING.md`); Page < > step the pages (Push leaves them unused in its device view).
- **Add and Swap are never Pung's.** Swap is Push's Hot-Swap, which can replace the device itself: a view
  that took it for its sounds would take away the way to swap one Pung device for another.
- **`+` after the last device**, as on Push: it hands the screen to Push and presses Add there (adding a
  device is Push's own browser); backing out of the browser returns to Pung's view.
- **Not there yet**: the upper buttons 2 to 6 of an open device (Push puts a page's switches there), automation dots, moving a
  device by holding its button.
- **A full-panel screen** (a front panel, §5) belongs to the open device. It hides the two rows, so they are
  drawn over it for a moment on opening, on a page turn and while the jog wheel is touched: the way back
  is never hidden for good.

### The header

Laid out from the right, each part only where it fits whole, never crossing the device or bank row:

1. **The page indicator**, `< 4/34 >`: where the jog wheel (in an open device) and Page < and Page > go. An arrow is bright where its button goes
   somewhere (the button is lit then too), faint where not. It always gets its room first.
2. **The level meter**: the device's own output. At rest a floor line, not ten dim blocks (those read as
   an indicator that does not work).
3. A warning (`MODULE UI OFF`), whole or not at all; then `COMPARTMENT / PAGE`; then the track, each cut
   to what is left.

### The new look (what a Push shows; a switch in Setup brings the earlier one back: `src/pushlook.go`)

The windows' look on the Push's display (the owner, 2026-12-26: "of course the buttons and encoders need to line up - but I really like
the new look & feel"; of a filled page name: "can't we do that a bit more classy"). The look comes from the windows, the positions from
the hardware: whatever is turned or pressed stands in its encoder's and its buttons' column, and nothing is drawn that asks for a finger.

- **The bar (the foot, 18 px) names one kind of thing at a time**: the instrument's compartments; while SEGMENTS is on, the panel's
  segments; an instrument of one compartment has its pages there. Never two kinds together (a first version put a panel's pages and
  segments in one row, and the owner was "totally confused about compartments and segments", 2026-12-26). The one shown is white over a
  short line in Pung's orange, the rest quiet, never a filled block.
- **The jog wheel goes along what stands in the bar** and stops at both ends, the button under a name opens it, and Page < > turns the pages inside the
  compartment shown ("OPERATOR 1 2/3"). SEGMENTS is as in the Push's own look.
- **Upper button 1 changes the rows, not the picture** (the owner, 2026-12-28): the instrument's panel stays, the track's devices come over
  the upper buttons and Live's tracks over the lower ones; its button or the wheel's press goes back in. (In the Push's own look that
  level shows a panel's page as knobs.)
- **A device's button names the instrument in it**: Push's Swap puts another one into the rack and Live keeps the rack's name, so an
  OB-Xd stood under XENIA (2026-12-28; `loadedIn`). A name its player or a preset gave holds. In both looks.
- **A compartment opens on the page it was left on**, by the wheel and by its button, for each device by itself, until Pung starts
  again (the owner, 2026-12-28).
- **Shift + the wheel is about the whole device** (the owner, 2026-12-28; `src/devhop.go`): turned, the track's devices come up and the
  wheel goes along them, and Shift let go opens the one it stands on (the same one: everything as it was, a segment too); pressed, the
  device's presets. In the Push's own look Shift + the wheel still walks the segments.
- **The wheel pressed goes one level in, nudged left one level out**: a compartment's pages come into the bar and the wheel turns through
  them and stops at the ends; on one of a single page nothing happens. It no longer opens the presets, which are Sounds' button (the owner,
  2026-12-26), or Shift + the wheel's press (for a Push in Control mode, whose buttons can be Live's). In a list (presets, files) and on the track's devices the press is what it was.
- **A nudge right is the segments', and nothing else**: into the first, and there the wheel turned goes on to the next; where a compartment has none it says "No segments
  here" and stays (in the Push's own look it goes on into ASSIGN, and the owner fell out of the instrument: "if i nudge right on a topic
  that doesn't have segments I am ending up on the pung native view", 2026-12-26). The bar says beforehand: the line under a name is in
  three pieces where the compartment has segments, faint where it is not the one shown.
- **What a window has as a button in a page's row is an encoder's turn here** (`modhand.go`, `cellTurn`): a word for what it is, and in orange
  what a turn does, once a gesture. "Route it" opens Modulation with that source chosen, "Add point" does it, "Go to" opens the
  page of the control it names. Never their keys: "arm:lfo1" and "goto:hand" stood there until 2026-12-30.
- **Modulation (ASSIGN) has a button of its own**, upper 6, beside Segments (7) and Sounds (8), on every instrument, page and segment;
  pressed again it leads back.
- **Pung's colours are Pung's, an instrument's are its maker's drawings'** (the owner, 2026-12-26: "we must be consistent with colors, so we
  shouldn't use instrument colors unless custom faceplates"): the bar, its line, a segment's marker and the controls are orange on every
  instrument, Pung's pictures cyan, modulation magenta. A compartment its maker has in cards is drawn in them, as in the windows.
- Buttons are lit white: bright what is shown, dim what can be pressed. Orange is a control's arc, the level and what is touched.
- A maker's panel or band has the display to itself; the head comes for a moment when the page changes. On pages Pung draws it stays.
- **An instrument whose picture has the display to itself is open once it is loaded or selected** (a front panel, cards, a maker's band):
  the rows are over it for a moment and go. Only front panels opened, so the track's devices stood over the top of every instrument
  in cards for good (the owner, 2026-12-30). Upper button 1 still leads out, and it stays out until another device is selected.
- A maker writes nothing for it: the panel's row in its tighter form (as in segment mode) is what stands over the foot.

## 4. Pung default

### What every module gets

The knob cells (a gauge, the value, its unit), enum boxes with their option dots, the header, the device
and bank rows, the detail card when an encoder is touched, and **Pung's pictures**.

### Pages: from what the module says

Pages come from the module itself, in this order of preference:

1. its `push_ui.js` compartments (§5);
2. its `ui_hierarchy`: the root's sections, or, for a hierarchy with modes and no root (JE-8086, Mini-JV),
   the sections of the first mode's editing level, reached the way Move's browser walks it;
3. its keys grouped by what their names say (`amp_*`, `filter_*`, `lfo1_*`, `cutoff` with the filter), in
   the module's order, never splitting a group that fits a page.

**Every parameter has a page.** Keys no section names follow the sections, grouped by name. Numbered pages
(`PAGE 1..24`) are a failure: a page's name says what is on it.

### Recognized structures: Pung's pictures

Where a page's keys describe a structure Pung knows, Pung draws it over those knobs, for any module:

| Structure | Recognized when | Drawn as |
|---|---|---|
| **Envelope** | adjacent keys with one shared prefix (`amp_`, `f_`, `fenv_`, `macro_`...), in any order, naming its stages: by word (`attack` `atk` `att`, `decay` `dcy` `dec`, `hold` `hld`, `sustain` `sus`, `release` `rel`, `delay` after a prefix), with a unit or kind after it (`amp_attack_ms`, `env_sustain_level`), or by letter after an underscore (`fenv_a`, `vca_r`); `sustain_time` beside a sustain is a sustain slope. Or NUMBERED, after a prefix ending in `env` or `eg`: Roland's `time1..4` / `level1..4` (`tvaenvtime1`), Yamaha's `r1..4` / `l1..4` (`op1_eg_r1`), whole on the page | **one picture for every envelope** (see *Envelopes* below): the shape, filled; handles where segments meet; the plateau's level as a guide; the stage bar under it |
| **Filter** | a cutoff (`cutoff`, `cutofffrequency`, or `freq` after a filter's name: `flt_freq`) beside its resonance (`resonance`, `reso`, `res`, `q`) or its type, the same filter named (`filter1_cutoff`, `filter1_resonance`). A type on the page that names a filter (`filter_type`, `filter1_mode`, `ftype`) gives the response, and joins the picture when it sits beside it; without one the filter is a 12 dB lowpass. A `macro_cutoff` is not a filter | the response over three decades, filled; the cutoff a handle on the curve; 0 dB dashed. The type's slope is read from its name (`LP 24 dB`, `LP12`, `Analog 4P`, `Ladder`). A type Pung cannot read (`Comb`) draws no curve, only its name |
| **LFO** | a wave (`shape`, `wave`, `waveform`) beside its rate (`rate`, `speed`, `freq`), sharing a prefix that names an LFO (`lfo1_`, `lfo_`) | the wave around a centre line, filled toward it, 1 to 5 cycles as the rate knob goes. A wave Pung does not know exactly (`Skewed Sine`, `Wave 3`) is drawn as its name |
| **Mix** | three or more adjacent levels of different sources, named alike (`saw_level`, `pulse_level`, `sub_level`; `level_o1`, `level_o2`, `level_noise`; `mix_1`...). Not an envelope's levels, an FM operator's (a modulator's level is a depth), or effects' | a fader over each source's knob, and across the top each source's share of the whole |

The rules for a recognized structure:

- **Recognize by name and adjacency, never by guess.** The parts must sit side by side on the page,
  with nothing else between them.
- **Draw only what is true.** An attack and a release alone are a compressor's or a gate's timing, not
  an envelope, so no envelope is drawn for them. A picture that lies is worse than knobs.
- **Draw in the knob's terms.** Times are drawn in proportion to their knob, not to scale in
  milliseconds: the shape is what the hand turns, and a 10-second release would squeeze everything else
  to a line. Without a sustain, stages are drawn against their longest, so short means short.

#### Envelopes: one model, one picture

Every envelope Pung draws, on every module, on the default view, a module's screen (`g.envelope`) and the
web page, is the same thing (`src/envmodel.go`; `web/visuals.js` copies it constant for constant, and
`make test-visuals` checks every envelope of the fleet number for number):

- **A start level, then SEGMENTS** in the order a note goes through them: the timed stages, each a line to
  its level; at most one **plateau**, where a held key waits; after it the **release** stages, which run
  from the let-go. That covers every envelope the fleet has: ADSR, AD, AHD, DAHDSR, delay-AR (the MS-20's
  EG1), the Virus's sustain slope, Roland's T1-T4 / L1-L4 (Mini-JV), Yamaha's R1-R4 / L1-L4 (Dexed).
  - Named stages: delay, attack (to the top), hold, decay (to the sustain, or to nothing), the plateau (a
    sustain; or a release with no sustain, where the level holds at its peak), release.
  - Numbered stages: the last is the release and the key waits at the level before it. Roland's start
    from nothing, Yamaha's from their last level (the one their release returns to). A pitch envelope's
    levels swing about the middle.
- **A segment is as wide as its time knob has travelled** (a rate knob the other way round: high is
  short); the plateau takes the rest of the width.
- **A note's dot crosses a segment in the stage's real time** and reaches its corner as the stage ends,
  waits on the plateau while the key is held, and runs the release from the let-go, starting where the
  release line has the level the note had. Shape is what the hand turns; motion is what the sound does.
- **The stage bar** under it has one segment per drawn segment, exactly as wide, named in the module's
  terms (`A D S R`, `DL A S R`, `T1 T2 T3 S T4`, `R1 R2 R3 S R4`), lit while a note's dot is in it, and
  outlined in slot colour while one of its knobs is touched.
- **A module never draws an envelope itself.** What only a module can know is how long its stages take,
  and it says that, not a picture: `push.envelopeTimes` (overrides.md).
- **A module's own widget wins** over Pung's picture for the same columns.
- **What the fleet gets**: `src/testdata/fleet-pictures.txt` lists every picture Pung draws on every
  page of the 100 modules captured for it (`TestFleetPictures`), so a rule's change shows module by
  module. `make test-visuals` checks that the web page finds the same pictures on all of them.

### States

| State | Look |
|---|---|
| At rest | the shape in fg, the fill in slot colour mixed toward black |
| Touched | the touched stage thick and in slot colour, its handle large, its letter in slot colour; the name under the encoder in fg with a slot underline |
| Value unknown | a neutral shape in dim. **A read that did not answer never becomes a picture** |
| Overlay failed | the default view, and `MODULE UI OFF` in warn at the top centre |

**The touched cell says it all, in place.** Move opens a large detail card on every touch, because its whole
screen is one small LCD. On the Push every encoder has a 120-pixel column, so the card only hides the
neighbouring knobs. The touched cell instead shows:

- its name in fg over a slot-colour underline, and a thicker gauge on a lighter track;
- the **range** at the ends of the gauge's arc (`0` and `127`, `-50` and `+50`);
- for a list, its box outlined in slot colour and the **neighbouring options** (`<BPF`, `SAW>`): where a
  turn goes next, either way;
- **fine adjustment** where Shift changes the step: `FINE` beside the dial, lit in slot colour while
  Shift is held.

With the earlier look the card stays available as a setting (web page, **Push display > Detail card on touch**; `touch_card` in
`settings.json`), off by default, and never opens over a picture. Turning a page shows no notice either:
the header names the page (a front panel draws its own indicator), and a box over the knobs hid two of them
for 2.5 s on every page turn. Notices are for what the screen does not already say.

### Moving between devices

Live decides which device is shown; Pung and Push hand the screen to each other as the selection moves.
What the user sees must always be one device, whole:

- **A frame never mixes two devices.** A device is drawn once Live has resolved it and its own parameters
  are read; until then the last frame stays (at most 0.7 s, then what there is). Measured before this
  rule: the new track's name over the last device's parameters, and one device's values on another's dials.
- **A device seen before is drawn at once**, from what it was left as, and its lookup confirms it behind
  the frame (a lookup in Live takes 300 ms and more).
- **A knob writes only to the device shown**, and only once Live has confirmed it: a turn during a switch is
  dropped, never sent with the last device's parameter index to the new one.
- **Each device keeps its page**, as on Push: back on JE-8086, its page 11 is there again.
- **Leaving for a device that is not Pung's, Pung goes quiet at once**: no frame, no light, until Push has
  the screen back. A light written after the hand-over stays wrong (Live repaints only what changes).
- Push itself takes about 0.3 s to report a new device, and shows its own view meanwhile; Pung's first
  frame comes 40 to 60 ms after it gets the surface.

### Sounds

Every module's sounds are browsed the same way (`docs/PRESETS.md`): in the open device, `SOUNDS` (upper
button 8) or a jog press (in the new look Shift + the press) opens the sound browser. Its rules, which any screen that changes a device's sound
follows:

- **The jog is Push's.** Turn moves, press selects, a nudge left goes back (at the top, out of the browser
  with the sound from before), a nudge right opens the highlighted item's options, as in Push's own browser;
  a hand that knows Push knows Pung.
- **Hearing is not choosing.** A sound plays where the cursor rests; it becomes the device's only on Load or
  a jog press. Every other way out puts back the sound from before, exactly.
- **Looking is not hearing.** Switching a source, a tab or a page of the list changes nothing you hear;
  only the cursor does.
- **Nothing can be overwritten by accident.** Save writes over the player's own preset only, and Undo and Keep both
  follow it (`docs/SAVING.md`); in the list it is off while another sound is auditioned, Save As never overwrites, Delete
  asks twice.
- **Never a guessed name.** A sound not heard yet is its number and a dash.
- **A button with nothing to do is dim** and says why when pressed.

### Files

A parameter that holds a file (a sample, a wavetable, a kit) is chosen in the file browser
(`docs/SAMPLES.md`), the sound browser's sibling: the same row of places on top, the same jog, the same
rule that hearing is not choosing. Its cell on a page is the file's outline and name, never a knob, and
turning its encoder only opens the browser.

## 5. Custom screens

### The bar

A custom screen ships only if it is **substantially better than the default** and **true to the
instrument**. It earns its place by showing what knobs side by side cannot:

- **Relationships**: a signal path (the Virus's filter routing: serial, parallel, split), two curves on
  one axis (both filters' responses), a modulation and its target.
- **The whole at once**: both envelopes, all of a compartment's pages, while the encoders edit one page.
- **The instrument's own vocabulary**: its section names, its display (a JV-880's LCD and tones), its way
  of describing itself ("sustain falls while held", not "sustain time 25").

If it only restyles the default page, it does not ship.

### Rules

0. **A custom screen costs no more than Pung's own.** It is a principle of the design, and Pung keeps it
   for the author (`override.go`, `render`): a screen is a function of its values, so its script runs
   only when a value it shows, the touched knob or the page changes. Every other frame is a copy of the
   last picture. Only a picture that moves by itself is drawn every frame: one that reads the time (the
   draw's third argument), or shows an envelope while notes sound. Measured on a Push 3 with an emulator
   running, while a knob turns: Pung's own pages 0.1 to 0.5 ms a frame, Nodal Red's panel 1.3 ms, its
   oscillator screen 0.8 ms, its filter screen 2.5 ms, JE-8086's Patch front panel 2.5 ms. While nothing
   turns: no script runs at all. Keep a changing frame cheap too: what never changes goes into
   `g.layer`, curves are cached, and nothing is computed that the frame does not show.
1. **Reuse Pung's pictures** for the structures Pung knows: `g.envelope`, `g.filter`, `g.lfo`, `g.mix`,
   not hand-drawn ones. The
   user has learned the picture on every other module, and it is the picture the web page draws.
2. **Respect the bands.** Draw in your band (952 x 86). The header and the name and value row belong to
   Pung.
3. **Show the touch.** Whatever is under a finger (`v.$touched`) is drawn in slot colour, as in §4.
4. **Show unknown honestly.** Check `v[key].known`; draw a neutral shape until values arrive.
5. **Fit the budget**: 8 ms a frame, 14 ms for a front panel (§7). One `g.poly` per curve; cache what does
   not change. What a screen draws the same every frame (a panel's ground, frames, legends) goes into
   `g.layer(key, fn)`: drawn once, copied after that. Nodal Red's panel went from 26 ms to 3 ms a frame. `/api/surface/state` reports `module_ui_draw_us`: measure on the device.
6. **A front panel replaces Pung's elements, so it owns their jobs**: every encoder's name and value
   (`v.$knobs`), the touched one in slot colour, which page of how many. The bottom 56 pixels are the
   encoder row, by convention (y 104 to 160), so that the hands find their values where they always are.
   Draw that row from `v.$knobs`, never from a fixed list: with segments (§3, The controls) they are the
   active segment's keys, and while segment mode is on the row ends at y 142 (Pung names the segments
   under it; `g.knobs` does both by itself).
7. **A picture over knobs is aligned with them** where the parts are places (a keyboard's break point
   over its knob). An envelope is not drawn by a module at all (rule 1): Pung's envelope draws each
   segment as wide as its knob has turned, and names it in the stage bar, on every module alike.
8. **The web side.** A custom screen's compartment is a section of the module's web page, with the same
   name. If the screen shows a relationship, the page should show it too. Without a web page of its own,
   Pung's page shows the screen itself (drawn by the same code).
9. **The way back is Push's**: upper button 1 or a jog nudge left leaves the open device, and at chain
   level the page shows as plain knobs. A front panel never hides that for good (§3, The controls).

### Showcase

Every instrument below opens on a front panel in its own idiom (its sections, colours, words and the way
it presents itself; never a maker's logo or name), with the encoder row drawn as that instrument's
controls, and its segments marked for segment mode. Pages of plain knobs stay on the default view. The
screens are `overrides/<id>/push_ui.js` and `native/<id>/push_ui.js`; `PUNG_GALLERY` draws them all.

| Module | Its face (front panel) | Segments |
|---|---|---|
| 303 | the silver panel: one knob row in the 303's order, the waveform switch, accent, slide and the sweep of the resonant filter; the Devilfish additions | 6 |
| 6W6 | the small silver box: eight instruments side by side, each over its lower button, a red LED as it is hit, the voice drawn as it sounds | 4 |
| 8W8 | the wall of sixteen instruments on warm grey: cream (or orange, alternate voice) name plates, orange knobs, the coloured button row | 7 |
| 9W9 | the light panel of headed instrument sections, each with its knobs in two rows | 6 |
| Aphex | the black semi-modular panel: sections left, the patch panel right, its cables drawn from what each jack has plugged in | 5 |
| Bouba-Kiki | the contour itself, from round to spiky, drawn with the module's own geometry, and what it makes of the sound | 3 |
| Braids | the four-letter LED display naming the algorithm, TIMBRE and COLOR named as the algorithm means them | 3 |
| Chiptune | the chip, pixel for pixel: pulses at their duty and 4-bit level, the triangle's stairs, the wave table, the noise register, in the chip's palette | 7 |
| Chordism | the chord the engine builds: four voices wired to the keys they play, the scale marked | 6 |
| CW-78 | the wooden rhythm box: voice sliders with trim pots and lamps, the coloured rhythm buttons, the A/B lever | 8 |
| Denis | the Serge wall on dark blue: the fixed patch's modules and the 4 x 8 modulation matrix | 7 |
| Dexed | the DX7's brown chassis: LED, LCD, the cartridge as membrane keys, the algorithm as the DX7 prints it, six operator envelopes | 8 |
| Essaim | the swarm: 32 voices, each at its pitch, speed and filter mode, read from the module's state | 5 |
| Fizzik | a physics notebook: the bodies in section, strike and pickup, their modes and partials | 6 |
| Forge | a smithy: Kit A in cold steel, Kit B molten, the morph between them, sixteen pads as hot as it has taken them | 5 |
| MrHyde (freak) | the small white-on-black type screen with its macros, the filter, the copper touch plates' matrix | 4 |
| Hank | what each of its eight macros does, over its own knob: the partials the ratio and index make, the modulator's wave | 2 |
| Helm | its dark panel of titled sections with their live displays: both oscillators, filter, envelopes, LFOs | 8 |
| Hera | the Juno-60's fader row under coloured section strips, the encoders as faders | 5 |
| Hush One | the SH-101's boxed slider sections, left to right as the signal goes | 7 |
| JE-8086 | the slate panel: the LCD (P:A11, the name, the parameter turned), MODE and PANEL SELECT buttons with LEDs, waves, filter, envelope, LFO | 6 |
| KrautDrums | the late-sixties organ-top unit: teak, rhythm tabs, drawbars for the voice levels, a red jewel lamp | 3 |
| Maze Voice | one signal path: two oscillators, the mixer, the ORDER of folder and filter (their places follow it, `g.segment`), the two decays | 5 |
| Mini-JV | the one-unit rack: LCD, PATCH / PERFORM with LEDs, the four tones at a glance | 5 |
| MonkSynth | the character singing: its portrait from the module's rig, the mouth shaped by the vowel, the twelve characters | 4 |
| Mono Voice | the machine's graphic LCD: four-letter names that change with the machine, three-digit values | 6 |
| RaffoSynth (moog) | the classic mono between wooden cheeks: controllers, four oscillators, mixer, ladder filter, contours | 7 |
| NoiseMaker | its macro page as the instrument's panel: the oscillators' summed wave, the filter, both envelopes | 6 |
| NuSaw | the fan of detuned saws in the stereo field, from the engine's own laws, and the scope | 4 |
| OB-Xd | the long black panel of knob rows cut by its legends, push buttons with red LEDs | 7 |
| Osirus | the classic Virus's red-brown panel with printed frames and its two-line display | 4 |
| Plaits | the engine as one lit LED in a column of eight in its bank's colour, the three knobs named as the engine means them | 3 |
| Sophie | liquid chrome on black: sixteen pads, each model in its own acid colour | 8 |
| Surge XT | Surge's dark panel in its orange: sliders, the oscillator display, the filter configuration as Surge draws it | 12 |
| Tablor | the real wavetable as a waterfall, the playing frame lit | 4 |
| Weird Dreams | a night: eight voices in the colours of their kinds, each one's strike | 8 |
| Wurl | the reed bar over the keyboard on the piano's black lid, the vibrato and the amplifier | 4 |
| Amino | the edited layer's two 8-bit waves sample for sample (the module's own table), dirt, drive, filter and amp, the four layers at a glance in their colours | 5 |
| Clementine-XT | the orange plate and green LCD in a red bezel: the wavetable as a filmstrip of its key slots, each oscillator's start and reach, the 8-bit waves stepped as the data steps | 7 |
| Crest | graphite, cream and signal red: three oscillators from the real tables, the FM strip, mixer, filter, amp envelope and the effects in series | 8 |
| CHONK | the bass's neck: the string stopped at its fret, where it is plucked and picked up, the tone control, EQ and saturator after it | 5 |
| DubStarMooniCon | a night sky of partials: every tap each oscillator reads off its phase, at its stepped ratio of the key | 4 |
| Frodhes | the black stage piano: how the tine is struck (hammer, tine modes, pickup field, output) or the mallet, bar and tube; how notes die away; the effects chain lit | 6 |
| Gresil | the brushed-silver granular box: the recorded buffer with its grains, their density and envelope, the random amounts, the quality LEDs | 4 |
| Model-72 | the classic mono between walnut cheeks, everything from the CA-72 light model's laws: the waves as the circuit makes them, the ladder, both contours at the circuit's levels | 6 |
| Omega | the kick: its pitch dive, one beat of the waveform from the engine's equations, the engine's own picture (FM4's algorithms, FM2's partials) | 3 |
| Quark | the case as built: the atmos registration (divide-down stops or table), the ensemble's three taps, filter and envelope; the melody's wave and ladder; the output | 8 |
| Schimera | a phonetics plate: the folds' glottal pulses, the tract in section, the air from glottis to lips, the formants on the vowel chart, the lyric lit as it is sung | 5 |
| setBfree | the organ's console: nine drawbars in their three colours with the registration as organists write it, vibrato / chorus, percussion and the cabinet's half-moon | 5 |
| SIMIAN | ten drums side by side, each one's strike from drum.dsp, the Move's sixteen pads as a hexagon map of which drum each plays | 8 |
| Tenebrae | its six macro pages as six lit tiles (wave, filter, amp, LFO, motion, space), blood red for the sound, night blue for the dressing | 6 |
| TinyK | the small charcoal synth between wooden cheeks: the red three-digit program LED, genre and program keys, the matrix's sections in order | 7 |
| Nodal Red 2X | the red panel's sections: slots, oscillators, filter, envelopes, LFOs | 6 |
| OsTIrus | the TI's display naming the patch's three Soft Knobs over the first encoders, beside the five every player reaches for | 4 |
| Vavra | the microQ's matrix on charcoal with amber legends and red row LEDs, beside the green dot-matrix display | 9 |
| Vivace | the three wavetables in three dimensions, the playing frame lit, the filter and what modulates what | 4 |
| Xenia | the XT's orange body: the 2 x 40 display, the real wavetable in a dark window, the start positions | 9 |

## 6. The web page

- **Pung's page draws the default.** Each compartment is a section, a custom screen's compartment headed by
  that screen (as a picture, refreshed with the values; click it to turn the Push to it); a recognized structure is a card with
  the picture over its controls, the controls in a row in the order of the encoders.
- **Pictures are direct.** On the web, a picture's handles can be dragged: attack's peak sideways, the
  decay point sideways and up or down (the sustain level), release's end sideways. The slider below moves
  with it, and the Push follows.
- **The keyboard path is the controls.** Every value has a slider or a menu, reachable with Tab; a
  picture is never the only way to a value. A picture has an `aria-label` naming its values.
- **Phone widths.** Cards stack, a picture keeps its proportion, a row of controls folds to two columns.
- **A module's own `web_ui.html`** runs in a sandbox under a strip of its compartments. It decides its
  own look, but follows §1. It is sent what it is sent where it came from: the declared parameters, the values
  its widgets name (`viz.extra_keys`), and the fields of its `state` when that is a JSON object
  (JE-8086's panel is built on `state.temp`, the emulator's whole patch image).

## 7. Motion and performance

### Live pictures: the sound as it plays

Pung's pictures are not only the patch: while a device sounds, they show what its sound is doing
(`src/livestate.go`, `src/livefx.go`). **Nothing moves unless the sound moves, and nothing moves that
Pung cannot stand behind.** A movement is measured from the sound, exact from the notes, Live's
transport or a unit the module states, or read from the module itself; where none of those knows, the
picture stays still. No movement is decoration, and none is a guess.

What Pung knows of every device, on the audio thread, lock-free: each note as it is delivered (with its
time), the loudest sample of each block, the last 4096 samples of the output, and Live's transport.

| Picture | What moves | From |
|---|---|---|
| **Envelope** (every one a synth or a MIDI effect has) | each note a dot running along the lines **on its own clock**: it crosses each segment in that stage's time and reaches its corner as the stage ends, waits on the plateau while the key is held, and runs the release from the moment the key is let go, from where the release line has the level the note had. A short trail behind each dot; the newest note's segment lit up to its dot with a hairline to the base. Under the shape, **the stage bar**: one segment per drawn segment, exactly as wide, lit while a note's dot is in it (and outlined in slot colour while one of its knobs is touched) | the notes (when each went down and was let go) and each stage's time: **the module's** where its overlay knows its engine (`push.envelopeTimes`: Mini-JV, Dexed); **exact** where the module states it (`250 ms`, `1.2 s`, a key ending in `_ms`); **from the knob's range** where that range is seconds (`0.001 .. 3`; Surge's `-8 .. 5` is log2 of seconds); otherwise **Pung's curve** on the knob's travel (2 ms .. 10 s). For the amplitude envelope (no prefix, `amp`, `vca`, `tva`, `aeg`...) the output's level then says when a stage really ends, for a note held alone: the dot waits at the attack's corner until the sound peaks, at the decay's until it settles, at the release's end until it is silent (-60 dB under where it was let go), and later notes' times are scaled by what was measured |
| **Envelope** of an audio effect (a gate's, a ducker's), or a looping one (`cycle_`, `loop_`) | still | it runs on the audio it hears, or on a phase of its own: no note shows where it is |
| every envelope | its start flashes as a note begins it again | the notes |
| **Filter** | the sound's spectrum behind the response (1/6-octave smoothing, tilted 3 dB an octave about 1 kHz, falling at most 36 dB a second) | measured: the output itself. It is the whole device's sound, after every filter and effect, so a static cutoff with a bright spectrum says the envelope or key follow is opening it |
| **LFO** synced to the beat with a rate in note values (`1/8.`, `1/4T`) | a playhead running through the drawn cycles, a trail | exact: Live's beat, while Live plays |
| **LFO** restarted by notes with a rate in Hz | the same | exact: the time since the last note |
| **LFO** restarted by notes (`trig`, `retrig`, `keytrig`, `synchro`...), any rate | its start flashes as a note restarts it | the notes |
| **LFO** free running, or a rate with no unit | still | its phase cannot be known |
| a module's screen | its envelopes, filters and LFOs exactly as above, when it draws them with `g.envelope`, `g.filter` and `g.lfo` (in its own colours if it likes: `color`); whatever else it draws from `v.$live` and its `live_keys` (overrides.md). A curve a screen draws itself is still: Vavra and Xenia lost every moving picture that way, and OsTIrus and Nodal Red their filters' and LFOs' (`g.filter` and `g.lfo` were not live on a screen until 2026-11-21); `TestNativeScreensMove` now plays a note through each of their pages | the module |

#### Modulation: every synth shows its modulation moving

**A design imperative (2026-11-24): modulation animation is a core part of every synth's interface,
not an extra.** Wherever a picture shows a control that something modulates (an LFO, an envelope, the
modulation matrix, a macro, velocity), it shows where the sound has that control now, as it plays. A
screen whose modulated controls stand still is not finished.

- **From the module, never guessed.** A module that knows answers `get_param("live_mod")` with every
  control a modulation moves and where the sound has it now, in the parameter's own raw units:
  `{"filter_1_cutoff": 74.2, "osc_1_wave_frame": 128}`, and `{}` while nothing sounds (overrides.md,
  `live_mod`). It must be cheap and lock-free: Pung asks every frame while someone watches. Pung asks a
  module that answers nothing again every 5 s (`src/livemod.go`).
- **Every knob of Pung's own pages** draws it (`modMark`, `src/draw.go`): outside the ring an arc in the
  modulation colour from where the knob stands to where the sound has it, and a playhead dot there
  (beside a fader, upright); the encoder row under a band or a widget, a short track with the knob's
  tick and the sound's dot. The knob's own arc and hand stay where the hand put them: the two never mix.
- **Pung's pictures follow the sound**: a filter's response sits at its modulated cutoff and resonance,
  the knob's cutoff marked on the base, the way between in the modulation colour.
- **A module's screen** gets it as `v[key].now` (0..1 of the range, absent when nothing moves it) and
  draws its pictures from it (Vivace: its warp, its unison, its vowel pad, every bar and knob of its
  panel), with the knob's own mark kept where the knob is.
- Vivace answers it from its engine's modulation readouts (every route's destination, after each block);
  its wavetable position moves on every page that draws a table (`wave_pos`).
- **Who answers it (2026-11-26).** Pung's five emulators (NATIVE-MODULES.md) and 45 modules from another source,
  from the forks in `scripts/local-sources.json`: 303, amino, aphex, bizar, braids, chimera,
  chiptune, chordism, clementine-xt, concat, crest, denis, dubstarmoonicon, essaim, fizzik, freak,
  frodhes, granny, hank, helm, hera, hush1, JE-8086 (each voice's cutoff from the H8S's ASIC writes),
  maze-voice, Mini-JV (each tone's TVF cutoff from the PCM chip, its slot's tone from the firmware's RAM),
  model-72, monksynth, mono-voice, moog, mrsample, noisemaker, nusaw, obxd, omega, Osirus (Filter 1 of the
  newest voice from a hook on the A/B/C DSP program, as OsTIrus's), plaits,
  quark, signal, Surge, tablor, tenebrae, tinyhouse, tinyk, tinyscratch, Vial. Each reports what the synth's
  own code computes (the newest sounding voice, the knob's units, its own clamps), and each build was
  checked against upstream: the same audio. Not done: quilt and strut (their licence forbids changes);
  the drum machines, players and samplers whose
  modulation is a per-hit offset or a few milliseconds of sweep have nothing a frame could show.
- **A screen that computes `at` for `g.filter` or draws a mark of its own reads `.now` itself**: given
  `at`, Pung cannot place the modulated cutoff on the screen's own curve. Pung draws a new picture
  whenever a `.now` changes (`frameSig`), so a mark that moves only with the modulation is never stale.

#### Assigning modulation (`src/assign.go`)

**Every module reaches modulation the same way** (the owner, 2026-11-28: Pung's modulation layer is for
all modules, "as option, but always consistent"): **a jog nudge right, one level below the eight controls
on the encoders, opens ASSIGN for those eight.** (The earlier look; in the new one ASSIGN has a button of its own.) On a front panel with segments that is a segment (the
nudge goes into a segment first, the next one opens ASSIGN on it). On every other page (Pung's default
pages, a band screen's page, a front panel without segments) it is the page shown, after the page's own
wheel level where it has one. It is the same screen in both: the first view over upper 2 carries the
segment's name or the page's, the same lights, MORE, ROUTES and sources; a nudge left or upper 7 EXIT
goes back to where it was opened. The wheel moves on to the next segment's controls, or the next page's.
Nothing changes for a player who never nudges right. Until that day a module without a segmented panel
(76 of the pack's 132) had no way in at all.

In a front panel's segment, **a jog nudge right opens ASSIGN** for the segment's controls (Push's
grammar: right goes deeper; a nudge left comes back, upper 7 EXIT leaves both). It is source first, the
way the best software instruments work: the lower buttons are the module's modulation sources (the
chosen one filled; one that already reaches a control here marked with a dot; seven to a page and the
eighth turns it when there are more), and **each encoder sets the chosen source's depth on the control
above it**, a percent of its range a detent: turning up from 0 adds a route, turning changes it, turning
back to 0 (or Delete + the encoder's touch) removes it. **The turn says the polarity**: a turn alone is
additive, the source pushing the control one way from the knob (`+20%`); a turn with Shift is bipolar,
both ways around it (`+-20%`), and a turn either way changes an existing route's polarity to match.
Each is drawn as the engine plays it. **With Select held, a turn moves the control itself** (the root the
routes start from), and its sweep moves with it.

**What Pung's sources may move was read through for every module** when the screen opened on all of them
(`TestPungModAuditEveryModule`, from the probe records kept for the pictures): on the modules that never
had a panel, LFO A would have reached 38 controls that are no levels (a random seed, which draws a new
pattern at every tick; a load or a save drawn as a knob; a slot, a bank or a patch picked by number).
They are FIXED now (`pmodNotLevel`), and nothing that was a level before is not one now.

Beyond the segment: **MORE** (upper 3) puts the encoders on every other control a route may reach, eight at
a time by the module's own pages (the wheel also goes on past the last segment into them and back), and
**ROUTES** (upper 4) on the chosen source's routes wherever they are, with Shift on every source's, each
named under its knob: a route is changed or removed there without looking for its control. Upper 2 is the
segment again. **The wheel still walks the segments and the source stays chosen**: hold LFO 1 and dial it into
the oscillators, the filter and the amp in one pass.

Over each encoder: its name, its knob as it stands, the range the chosen source sweeps it through as a
modulation-coloured arc from the knob, where the sound has it now (live, while a note sounds), the depth
(`+20%`), and the other sources that reach it. A control no route can reach (a switch, a menu, or what the
synth's matrix does not offer) is drawn faint, FIXED. The screen is Pung's own, the same on every synth, in
the module's theme.

**The destinations that matter are in their segment, never only in MORE.** What sound designers modulate,
most first (the mod matrices of the big wavetable and virtual-analogue instruments, and what presets
actually route):

1. filter cutoff;
2. pitch: of the whole voice (vibrato, a pitch envelope) and of one oscillator (drift, sync sweeps);
3. the timbre an oscillator plays: wavetable position, wave, shape, warp, spectral morph;
4. pulse width;
5. level: the voice's (tremolo, velocity) and each oscillator's, the noise's and the ring modulator's;
6. resonance, filter envelope amount, drive;
7. FM amount, sync;
8. pan and stereo spread;
9. the modulators themselves: an LFO's rate and depth, an envelope's times (velocity to attack);
10. the effects: their mix or send, a delay's time, a chorus's depth.

Every segment's ASSIGN offers its section's share of that list in the encoders' places. Where the
segment's knobs are switches no route moves (an oscillator's model, an octave, a filter type), the
screen file's `assign` list for the segment puts the section's destinations there instead (an
oscillator's pulse width under its shape); where the synth modulates something that has no knob (the
Waldorfs' and the Nord's pitch of every oscillator, an LFO's level), the module names it (`names` in
`mod_map`) and the segment places it: drawn as a depth around the middle, no knob to stand on. What the
panel has no section for (a second filter, the LFOs' rates, the effects) comes first in MORE, by the
screen file's `assign_pages`, before the module's own pages. A control the synth's own matrix cannot
reach stays FIXED: ASSIGN never pretends.

A module offers it by answering `mod_map` and taking `mod_set` (overrides.md, *Assigning modulation*); a
module without it keeps the nudge for the next segment.

#### Pung's own modulation (`src/pungmod.go`)

Every Pung device has four sources of Pung's own, after the module's on ASSIGN's lower buttons: **LFO A**,
**LFO B**, **Wheel** (the mod wheel, staying where it is left) and **Pressure** (the newest held key's own
pressure, or the channel's; 0 once no key is held, whether or not a last 0 came). They reach any
numeric control of any module, so a module with no matrix of its own (most modules) gets ASSIGN
too, and a synth's FIXED controls (the Nord's resonance, the XT's effects) can still move. They are
drawn in a colour of their own, **magenta** (the module's own are cyan), and the header says `PUNG LFO A`:
the player can tell at a glance which modulation is the synth's and which is Pung's.

**Levels, not choices.** Pung's sources move a control that has a range to move through: a number the
module takes from outside, with more than eight settings, not a selector. Everything else is FIXED for
them, and a turn on it says why (`4-POLE IS A CHOICE, NOT A LEVEL`):
- an on/off, a mode, an octave switch, a voice count (it cuts the notes), a float stepped 0/1;
- whatever is named as a pick or an action, by whole words of its key or name:
  - a sound: a preset number, the Nord's "Sound";
  - a randomizer or a reset drawn as a knob;
  - MIDI routing: a channel, a trigger note;
  - the module's own screen focus.

Words, not parts of words: Mini-JV's Patch Level, a closed hi-hat's `ch_level` and the Virus's
`filter_bank_mix` are levels. The engine refuses a route to a choice whoever asks. A module's own
matrix decides for itself what its sources reach. `TestPungModAudit` (with `PUNG_GALLERY_CACHE`) walks
every shipped panel as LFO A sees it: no control it reaches may be named like a choice (a wider net than
the rule, with the levels it was reviewed to catch listed), and MORE must start with a page that holds a
destination that matters.

**MORE starts with what matters**, for every source: the panel's `assign_pages`, then the module's pages
by the destination that matters most on each (its rank in the list above, by the words of the keys:
`destRank` in `assign.go`), the pages with none last, each rank in the module's order. LFO A's MORE opens
on Nodal Red's Morph Filter, not its slots' output gain and bend range, and on OB-Xd's pitch envelope, not
its voices' pans.

**What it is, honestly: one value for the whole sound.** Pung moves the control itself, writing the
knob's own setting plus the modulation 100 times a second (50 on an emulator: every write is a message
to the emulated synth, and its parameters have 128 steps, so a fast sweep steps as it would from a
hardware controller). Every voice moves together, like a "global" LFO; a module's own sources are per
voice and stay first. No envelopes: one envelope for a chord retriggers on every note.

**An LFO's settings**: its button pressed again (the chosen one) puts them on the encoders: SYNC (Free,
1/32 to 4 bars, on Live's beat while it plays, at its tempo while it does not), RATE (0.02 to 30 Hz, an
octave in 24 detents; turning it frees the LFO), SHAPE (sine, triangle, saw, square, random), and its
shape drawn with where it is now. Pressed again: back to the segment. On an emulator, from 4 Hz up (a synced LFO at Live's
tempo), a line under the encoders says `STEPS: AN EMULATOR TAKES 50 CHANGES A SECOND`: the synth takes about
that many parameter changes a second, so a faster sweep is a staircase however often Pung writes
(measured on Vavra: as smooth as the synth's own LFO to about 3 Hz, clearly stepped at 10 Hz; an ordinary
module, written 100 times a second, stays smooth at 10 Hz; `pmodEmuSmoothHz`).

**The knob keeps its own setting.** Everything but the module's ears reads the knob as it stands: the
view, the web page, what Live shows and automates, a saved state (read with the knobs in place, the
modulation put back in the same hold of the chain's lock: no block is rendered between). Whatever sets
the control sets that root: its knob in Pung or in Live, automation, a preset or a state loading (a value
Pung did not write); the modulation goes on around it. The live dot shows where the modulation has it,
merged with the module's own `live_mod` (the module's wins: it already includes Pung's knob).

**Kept with the device, not the sound**: the routes and the LFOs' settings are in the device's state in
Live's Set (`pung_mod`), so a route stays through a preset change. A route removed, the control is given
its own setting back. Vivace has it (its 64 routes; a route made here is
kept in the device's state), Xenia and Vavra (their matrices, sixteen slots and eight, kept in the sound) and
OsTIrus (its six assign slots of three destinations; an LFO's polarity is the Virus's own bipolar or
unipolar source) and Nodal Red 2X (its fixed routes: a source reaches only its own destinations, the others
FIXED, and a route to another moves the source). A synth whose matrix is full takes no new route, and the screen says so.

**Where it runs**: one live session per sound (`src/livehub.go`), shared by the Push view and every web
page watching it: it is the only reader of the sound's state, so the two can never tell two stories. It
ticks at 30 frames a second while someone watches and stops when no one does.

**On the web page**: `GET /api/devices/<n>/live` (or `/api/slots/<n>/live`) streams the session's frames
as Server-Sent Events (`?comp=synth&pics=<json of the page's pictures>&keys=<the module's live keys>`).
The page asks only for the pictures of the sections it shows, only while it is visible, and draws the same
live layers as the Push (`web/visuals.js`: `PungVisuals.live(frame)`); a frame the page is too slow for is
dropped, never queued. A module's own page (an iframe) gets every frame as `{type: "live", frame}`
(overrides.md). Measured: about 2 frames a second at rest, 30 while the sound moves, each a few hundred
bytes plus 240 spectrum values.

**An instrument's own times**: two overlays tell Pung what their engines make of their stage knobs
(`push.envelopeTimes`), so their dots run as the engine does. Their envelopes are otherwise Pung's own,
exactly as every other module's.

- **Mini-JV**: its time values (0..127) have no unit, so the seconds were **measured off the emulated
  JV-880**: a note played through each stage while the chip's envelope was read every 128-sample block
  until it settled (`JV_TIME` in `overrides/minijv/push_ui.js`). T1, T2/T3 and T4 have different scales
  (T = 80 is 2.6 s as an attack, 3.5 s as a second stage, 4.5 s as a release), a stage takes its time
  whatever levels it moves between, and keyfollow and velocity time sense moved it by under 3% in the
  measurement. The pitch and filter envelopes run on the same envelope generator and use the same table.
- **Dexed**: its overlay runs msfa's own envelope code (`env.cc` with `ACCURATE_ENVELOPE`, as the module
  is built; `pitchenv.cc`) on the patch's rates and levels: a falling stage steps down by the rate's
  increment every 64 samples, a rising one approaches its ceiling exponentially, a stage that does not
  move waits msfa's fixed time. The operator's output level sets where its levels sit, and so its attack's
  pace; it is read from the operator's page. Rate 99 attacks in 1.5 ms, rate 50 in 0.17 s, rate 0 in 44 s.
  Velocity and keyboard rate scaling are not in it (both default to none in a DX7 patch).

The JV chip's voices (`live_voices`, v2: each voice's TVA envelope, amplitude, TVF coefficient and pan)
are read for the Macros screen and the module's own web page, which show every voice's level and filter
cutoff live. They do not place the envelope dots: the chip's level is not linear in the patch's L values
(L 64 reads 0.11 of L 127), so a dot placed by level could not move in time.

**The look**: live marks are in the modulation colour (`mod`), so they never read as a touch (slot
colour) or as the patch (fg). A playhead is a mod dot ringed in black with a dashed hairline to the base;
its trail is the last nine positions, fading toward black; nothing eases or bounces. The spectrum is a
neutral grey laid under the curve that shapes it, lighter where it is louder, never over the curve.

**When**: the view redraws at 30 frames a second while a note is down, the device sounds (above
-72 dBFS), for 1.5 s after the last note or sound, and while Live plays if a picture follows the beat.
Otherwise it draws only on change, as before.

**What the fleet can give**: 35 of the 100 captured modules have envelopes Pung recognizes on their own
pages (119 envelopes, 307 time knobs; `src/testdata/fleet-pictures.txt`). 54 of the knobs state a unit
(milliseconds, or a key ending in `_ms`), 95 have a range in seconds (Surge's among them), and 158 are
0..1, 0..127 or 0..100 with no unit. Of those, Dexed's 24 operator rates get msfa's times from its
overlay (and Mini-JV's, on its overlay's pages); the rest run on Pung's curve, which the amplitude
envelope's sound corrects. The curve is the one estimate a live picture makes; a module that states its
times in ms or s gets exact dots for nothing. One LFO rate in the fleet is in Hz.

**Cost**, measured on the device (`frame_draw_us`, `frame_push_us` in `GET /api/surface/state`): a page
of plain knobs draws in about 7.4 ms and hands over in about 1.8 ms; the spectrum adds about 1 ms, a
playhead nothing measurable; Mini-JV's Macros with its voices about 10.4 ms. A 30 fps frame is 33 ms.

- Things move only when the instrument moves: an LFO's phase, a meter. A static value is drawn still.
- The Push redraws many times a second. A widget or a screen gets **8 ms**, a front panel **14 ms**; three
  slow frames in a row, or one over 40 ms, switch it off for the session. Measured on the device:
  JE-8086's Patch front panel draws in 2.6 to 4.1 ms, Mini-JV's Macros in about 2.7 ms. Pung's own pictures are drawn in Go, outside the module's budget.
- The web page polls values every 500 ms and redraws only what changed.

## 8. Review checklist

Before a screen, widget or web section ships:

- [ ] Names and order match on the Push and the web page (§1).
- [ ] It is a compartment, or lives inside one; its title on the web turns the Push to it.
- [ ] Pung's pictures are used for the structures Pung knows (§4, §5.1).
- [ ] In a strip: every control drawn by hand has its `g.grip`; more than about eight compartments have a `group`; the names
      are ones a player would search for (`overrides.md`, "In a strip").
- [ ] The touched element is in slot colour; slot colour is used for nothing else.
- [ ] Unknown values draw a neutral shape, never a guess.
- [ ] Every value is readable as text somewhere on the screen (the row under a picture counts).
- [ ] Nothing covers a knob that is not being turned: no card, no notice the header already gives.
- [ ] Nothing is drawn outside its band; the header and the name and value row are untouched.
- [ ] Every text is fitted to its room by measuring (`g.text`/`g.value` with a width); no number is cut.
      `TestCellsKeepTheirText` and its siblings check Pung's own elements this way (`PUNG_GALLERY=dir`
      writes the frames).
- [ ] It stays under 8 ms a frame **on the device** (`module_ui_draw_us`). `TestShippedOverlaysDraw` renders it
      without a Push (screenshots with `PUNG_SHOTS=dir go test`); a computer's timing says nothing of the Push's.
- [ ] For a custom screen: one sentence saying what it shows that the default cannot. If there is no such
      sentence, it does not ship.
- [ ] For a front panel: the encoder row (names, values, the touched one) and the page are on it; it was
      measured on the device (`module_ui_draw_us`) under 14 ms.
- [ ] Where the module has a web panel: the compartments are its panels, in its order, under its names.
