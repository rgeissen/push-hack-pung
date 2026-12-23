# The Open Instrument format

**Draft** (2026-11-28; makers and sources, 2026-11-29). How Pung describes an instrument and what it builds
around one. Most of it describes what exists; what does not exist yet says so, in "What holds today" at the
end.

**The format is Pung's own.** It says what an instrument is, wherever it comes from. Who made an instrument,
which source it reaches Pung from and what that source brings are said in one place, "Makers and sources".
Nothing in this document changes anything for a module that does not choose it: every layer above the first
is optional.

![One instrument, three parts](open-instrument/picture.png)

## The word

**The Open Instrument format** is Pung's name for how it looks at an instrument: its parts, what each one
holds, and what each one may rely on. An instrument here is a module: one instrument, audio effect or MIDI
generator.

## One instrument, three parts

| Part | What it is | How many |
|---|---|---|
| **Engine** | The instrument itself: how it sounds, what its controls are, what a project saves, how it is divided, what it is doing now | One, the same on every Pung, in every host, on every hardware |
| **Hardware interface** | The instrument under the hands: a hardware's screen, its encoders, its buttons; or a computer's screen, pointer and keys, in a host's own window for the device | One per kind of hardware |
| **Web interface** | The instrument in a browser: on a computer, on a tablet, wherever a page opens | One, independent of the hardware |

Three rules hold the parts together.

1. **The engine knows nothing of an interface.** It can be played, saved and automated with no interface
   at all.
2. **The two interfaces are independent of each other.** Neither is a version of the other; a web page
   need not follow a hardware's layout, and a hardware's panel need not mirror the web page.
3. **An interface adds no meaning.** It reaches the instrument only through what the engine says of itself.
   A name, a section, a control or a range that exists in an interface and not in the engine is a fault.

Every part can be supplied by default. A platform builds a hardware interface and a web interface from the
engine alone, so an engine that runs is already a whole instrument. A designed interface replaces the
default where someone has made a better one.

## The engine: five layers

Each layer rests on the one below. An engine may stop at any layer and still plays. **Layer 1 is what
every engine does to be played; layers 2 to 5 are what Pung reads above it**, from what a module already
answers and from optional keys. Each layer says what of it comes from the module and what Pung adds: the
Sound layer is the module's entirely, and Pung's share grows with every layer above it.

### 1. Sound

The functions a host calls, and the rules of realtime.

**Comes from** the module: all of it.

- An instrument's functions: make an instance, destroy it, take MIDI, set a parameter, answer a parameter,
  answer an error, render a block. An audio effect and a MIDI generator have their own entry points with
  the same shape.
- Every instance is independent of every other.
- Rendering is realtime: no allocation, no file, no lock another thread may hold for long, no logging.
- A host may make every call into an instance wait on the block being rendered, so no call may be slow.
  What must be read from a disk is read on a thread of the engine's own and handed over.

The format fixes no sample format, rate or block size and no function names: those belong to the module
format an engine is written in, which its source brings ("Makers and sources"; "What holds today" says which
one is in use).

### 2. Parameters

Each control's identity, for good.

**Comes from** the module: its keys, names, ranges and units. From Pung: the number that holds everywhere,
and a readable name or unit where a module's own cannot be shown.

- A parameter has a **key**, a name, a type, a range, a unit where it has one, and for a choice its options
  by name.
- **A key never changes its name or its meaning.** Projects, automation and saved sounds name it.
- **One key for one control.** Two keys for the same thing fight when a state is restored.
- A parameter has a **number** that is the same on every installation, in every host
  (`docs/SET-CONTRACT.md`): what a host stores against a control still points at it elsewhere.
- New parameters are added at the end. One that is gone leaves its place empty.
- **Every deployment knows them alike: the parameter table.** What Pung knows of an instrument's controls (each
  one's key, number, name, type, range, unit, options, declared default, and what it is in the row: a knob, a switch,
  a list, a stepper or a fact) is written down once per instrument and carried, signed, by the instrument catalog
  (`src/paramtable.go`). Every Pung compares what its own module answers with it and says where it differs
  (`GET /api/params`); a page or an app reads it (`GET /api/params/{id}`). It holds what a module declares, never a
  value a player owns.
- **A control may follow the sound**, where an instrument is several in one: Esspee's six keys are other
  controls with each of its 48 effects (a name, a range, a switch, one to six of them), a PLAYER's Pattern
  Name lists the patterns of the Style chosen. The module answers its controls anew (`chain_params`,
  `ui_hierarchy`) and, where it can, says so by `is_loading` falling from 1 to 0, as Schwung's own pages
  expect. The key stays the slot; what is in it is the sound's. A host is given such a key as a neutral
  parameter whose name holds for every sound (the registry's `varies`: `docs/SET-CONTRACT.md`).

### 3. State

Everything a project must bring back.

**Comes from** the module: its state and its sounds. From Pung: the round trip as the test.

- An engine answers its state and takes it back. What is not in the state is lost when a project is opened
  again.
- **The round trip is the test**: set values, take the state, give it to a fresh instance, ask the values.
  Every one comes back.
- A state means the same on another installation: it names nothing by its place in one machine's lists.
- A sound is a state with a name (`docs/PRESETS.md`).

### 4. Structure

The instrument's own sections and pages, in its own words and order.

**Comes from** the module: its pages. From Pung: its compartments, where the module names none (today they are
stated in the instrument's screen file: "What holds today").

- **Compartments** are the instrument's sections (oscillators, filter, envelopes): each has an identity, a
  name, a place in the order and the controls that belong to it. **Pages** divide a compartment.
- A compartment is neither a page nor a **segment**: a segment is a place on a front panel that brings eight controls
  under the hands, and belongs to the interface. The three words are never mixed.
- An interface shows one compartment (a Push) or as many as its player chooses, one **strip** each ("The hardware
  interface"). That choice is the player's: it is in no Set, no sound and no stack.
- Structure is meaning, not layout: it is the same in every interface. How a compartment is shown is the
  interface's (`docs/UX-GUIDELINES.md`, section 1).
- Every parameter belongs somewhere. Early pages hold what is played most.

### 5. Live signals

What the sound is doing now.

**Comes from** Pung: the keys are its own. A module answers them where its maker wrote the answer, or where
Pung did in its build of that module.

- Which controls the engine's own modulation moves, and where the sound has each at this moment
  (`live_mod`).
- Its modulation routes: sources, destinations, amounts, and a way to set one (`mod_map`, `mod_set`).
- These three are optional keys of Pung's own.
  A module without them is whole: Pung draws its envelopes, filters and LFOs from its parameters alone.
- Values of its own that an interface may show moving (a voice's level, an LFO's phase: `live_keys`).
- These are asked many times a second: their answers are cheap and wait on nothing.

## The hardware interface

One per kind of hardware. It is made for that hardware's screen and controls and for nothing else.

**The kinds Pung has today** (2026-12-17, brought up to 2026-12-22; the owner: "we must do this abstraction consistent, as more hardware
interfaces may come in future"), each a hardware interface of its own:

| Kind | Where | Since |
|---|---|---|
| A Push 3 | Pung's own view on the Push, standalone | the first release |
| A computer in a host: a window | the device's window in any VST3 host on a Mac or a PC (Live, Reaper, Bitwig) or a Linux computer (REAPER), and in an Audio Unit host on a Mac (GarageBand) | 0.6.6 (Mac), 0.10.0 (PC), 0.17.0 (Audio Units), 0.19.0 (Linux) |
| A computer without a host: the Pung Rack | the panel in a chain of the Rack, or in a window of its own (`docs/PUNG-RACK.md`) | 0.8.0 (Mac), 0.10.0 (PC), 0.19.0 (Linux) |
| An iPad | the panel in a chain of the Pung Rack, the app's or the Audio Unit's (AUv3) inside another app (`docs/PUNG-IOS.md`) | a beta by invitation, 2026-12-21 |
| An Android phone or tablet | the panel in a chain of the Pung Rack, in Pung's app (`docs/PUNG-ANDROID.md`) | a beta by invitation, 2026-12-23 |
| A computer in a host: Live's device chain | inline in the chain, through Pung's Max for Live device (`docs/PUNG-LIVE-WRAPPER.md`) | 0.9.0 |
| A Push 3 in Control mode | the Push's display beside a Mac or a PC, through the same Max for Live device (Live 13) | 0.9.0 |
| An Ableton Move | under Schwung (built on Schwung, MIT), the platform where the module format began: Schwung draws the instrument there, with the module's own Move interface (`ui.js`, in Schwung's format) or Schwung's default. Pung draws nothing on a Move | before Pung |

A new kind joins this table, and nothing an instrument's maker wrote changes for it. The owner added the Move on
2026-12-17: an engine in the module format plays there as it is, so whatever a maker builds for Pung can reach
Move players through Schwung. Schwung is the platform on the Move, not one of Pung's interfaces: what it draws, and
how a module is built and installed there, are Schwung's (its own documents), and a problem with Pung on a Move is
Pung's to hear of.

**One compartment, one strip.** A Push shows one compartment at a time on its display. An iPad, an Android device, the Rack and a device's
window on a computer show a compartment as a **strip**: the same 960 x 160 in the same proportions, drawn as vectors and
real type, with the compartment's name, the way to its neighbours and its pages and segments as tabs at its foot. Several
compartments are several strips, one under the other: the player adds, hides and reorders them, an instrument opens with
the ones its maker named (`shown`) or its first, and the choice is kept per instrument and carried to the player's other
deployments. Every element is taken where it is drawn. A strip needs nothing from a maker; what a screen file can say
about it is in `docs/overrides.md`, "In a strip". (On an iPad and an Android device in their betas; on a Mac and a Linux computer from 0.20.0, on
a PC with its next release. A Push and a Max for Live device's face keep the Push's own look.)

**One screen, shown by every kind Pung draws.** What a maker designs is **the instrument's screen**: written once, in a
screen file (`push_ui.js`, `docs/overrides.md`; the name is the first hardware's, which drew it first, and is kept),
for a screen 960 x 160 with eight controls under it and a row of buttons above and below. That geometry is the
format's screen, not one machine's: each kind shows the screen and reaches its controls in its own way (an
encoder, a pointer, a key; the frame squeezed into 140 rows where a Push in Control mode shows Live's track
names). **In every public text and every skill the thing a maker writes is "the instrument's screen" or "its
screen file", never "the Push's screen" or "a screen for the Push"**; the Push is named where a sentence is
true of the Push alone (its processor, its encoders, putting a file onto one).

- **Default**: built by the platform from layers 2 to 5. On every kind this is *Pung Default*: pages of eight,
  real names and units, live pictures of the envelopes, filters and LFOs it recognizes.
- **Designed**: made for one instrument. Today that is *Pung Custom*, the instrument's screen file
  (`docs/overrides.md`): from the instrument's own colours on the default pages up to a front panel, shown by
  every kind. A kind may one day take a design of its own (a large window laid out otherwise); none does yet.
- **A computer in a host is a kind of hardware too** (2026-11-28): a screen of any size, a pointer and a
  keyboard, in the window the host opens for a device. That it is drawn by a web view there is the
  technique, not the part: it is sized as the instrument's panel, takes the host's gestures (a drag is one
  automation move and one undo) and would move into a host's own device view where one is offered. It is
  not a second design: **what an instrument's maker described once (compartments, their screens, a panel's
  segments, what can be modulated) is shown by every hardware interface**, each in its own way, and a control means
  the same under an encoder and under a pointer. A modifier means on a keyboard what its button means on
  the Push (`docs/UX-GUIDELINES.md`, "One grammar of gestures").
- **How the platform's default elements behave is the platform's, decided once for every hardware; how a
  designed interface's own elements behave is that interface's.** A designed element reads and sets
  parameters and routes and keeps nothing of its own, so nothing a project keeps depends on the hardware
  it was made on.
- **Segments** are the sections a designed front panel is split into: up to eight controls that belong
  together, under one name, and where modulation is assigned. They are stated once, with the panel. What
  a segment holds is the same on every hardware that shows that panel; how it is reached (a Push's lower
  button and its eight encoders, a place on the panel under a pointer) is that hardware's. An instrument
  without a designed panel has none. Nothing that must hold everywhere (a sound, a project) may depend on
  a layout.
- A designed interface ships only where it shows what the default cannot (`docs/UX-GUIDELINES.md`,
  section 5).

## The web interface

One, independent of the hardware: the same wherever there is a browser.

- **Default**: the platform's own page for the instrument, built from layers 2 to 5.
- **Designed**: a page of the instrument's own.

Four rules make a designed web interface something that can be handed on to anyone who hosts the same
engine:

1. It reaches the engine only through one remote interface that any host can serve: read and set a
   parameter, read the state, the structure and the live signals.
2. It lives with the module, or in an open repository.
3. It carries a licence the module's maker can accept.
4. What one platform adds (Pung's stream of live pictures, for one) is optional: the page works without it.

## The package

How an instrument travels. It is the plate, not a layer.

- An identity that never changes, a name, a version that changes whenever the package does.
- A licence that allows shipping, as a text in the package, and the source code it was built from, public at a
  commit.
- What the player must bring (samples, sounds of their own), named, with the place it goes.
- **Never firmware, ROMs or factory sounds that are not the maker's to give.** An emulator names what the
  player must bring.

## What stands around an instrument

The format says what an instrument is. What hosts one is a platform, and is not in the picture: a host that
loads it (a music program), and the platform's own services. Pung's are the **governor** (it measures what
every instrument costs and lets one rest while nothing sounds: `docs/GOVERNOR.md`), its own modulation over
any control, the sound browser, the instrument catalog and the limits of the hardware it runs on.

An instrument owes a platform three statements, so that such services need no list of their own:

- **whether it may rest**: an engine that is silent may be left unrendered or told to sleep, and comes back
  clean on the next note;
- **how many of it may run**: any number, or one at a time (an emulator of one machine);
- **what it needs** that the package does not hold: firmware, samples.

What it *costs* is not the instrument's to say: that is measured, on each kind of hardware, by the platform.

## Describing a module

Three parts are present in every instrument a platform hosts, so "complete" says nothing. A module is
described by how far it goes:

- **the engine, to a layer**: 1 to 5;
- **the hardware interface**, for each kind of hardware: default or designed;
- **the web interface**: default or designed.

> Engine to layer 5 · designed hardware interface (its own screen) · default web interface

## Makers and sources

An instrument is made by its **maker**: whoever wrote it, and whoever brought it into a module format. A
maker is named with the instrument wherever it is shown, and the instrument keeps its maker's licence.

What each did is a role, and no role stands above another. One maker can have several, and several makers one:

| Role | What it is |
|---|---|
| `created` | The engine, or the design it stands on |
| `brought` | Brought it into a module format |
| `refined` | Changed how it sounds or plays |
| `interface` | Designed its screens |

An instrument says so in its `module.json`, with `of` where a part is meant and not the whole:

```json
"credits": [
  {"name": "Emilie Gillet", "roles": ["created"]},
  {"name": "Mara Lind", "roles": ["brought", "interface"]},
  {"name": "Jo Beck", "roles": ["created"], "of": "the filter"}
]
```

Without it, Pung's catalog reads the roles from the `author` line ("Emilie Gillet (port: Mara Lind)"). Building
and packaging a module earns no credit, and a credit is not a permission: the licence says what may be done.

A module reaches a platform from a **source**: where modules come from. A source is a catalogue, a
module format, or both. The engine's five layers are the same whatever the source, and a platform that knows
a source plays its modules as they are, built for the machine it runs on.

| Source | Its catalogue | Its module format |
|---|---|---|
| **Schwung** | Its own: modules by its author and its community | Its own |
| **Pung** | Its own pack: instruments built for Pung | The same one, today |
| *More can come* | | |

What Pung reads above a module format (parameter numbers, compartments, live signals) and what it adds (a
hardware interface, a web interface) a host that does not know them ignores, and a module that does not
answer an optional key loses nothing it had.

### Credit

**[Schwung](https://github.com/charlesvestal/schwung)**, by Charles Vestal (MIT), is a module platform for
Ableton Move and the source most of Pung's modules come from, many of them brought to it by him and its
community. Its plugin interface (`plugin_api_v1.h`), unchanged, is the module format every engine in Pung is
written in today: 16-bit stereo at 44.1 kHz in blocks of 128 frames, parameters as text, with Schwung's own
`docs/MODULES.md` as its reference; and Schwung's host plays a chain of modules inside Pung. The same code
built for a Move runs there under Schwung: one codebase for both, kept by its maker. On a Move, Schwung is a
platform of its own, far more than a screen for a module (skipback, song mode, overtake modules, audio
routing and more), and what a module carries for it is Schwung's to describe, not this document's. Pung does
not change that interface and does not call it its own.

## What holds today

| | Today |
|---|---|
| Sound | Holds. Every engine is written in one module format today ("Makers and sources", Credit). |
| Parameters | Keys hold. The numbers hold where a module is in the registry (`src/registry.json`): `docs/SET-CONTRACT.md`. A module the registry does not name yet keeps a local order. **Controls that follow the sound** are read again per device (`src/follow.go`): after a sound, a state, a list choice or a selector Pung makes (500 ms after the last, until two readings agree), and on `is_loading`'s fall where a module answers it (after a write from any side, the host's automation too). Pung's view, a screen's `v`, the device's window and web page, the API and the host's values follow; a module whose controls never change costs two readings after a sound and nothing more. **A host shows such a parameter under its neutral name**, 0 to 100 %: the module's name of the moment (TIME, CUTOFF) is not carried to it (below, *Open*). |
| Structure (with the sound) | A device's pages are its module's as they are now: a page of an effect with three controls shows three, and the compartments a screen file declares keep only the keys the sound has. |
| State | Holds for most modules; nothing checks the round trip for every module of the instrument catalog. A device from before the Set contract still names its MIDI generator by its place in one machine's list. |
| Structure | Pages come from the engine. **Compartments are declared in the instrument's screen file**, not in the engine: the format puts them in the engine, and moving them is not done. |
| Live signals | Many modules answer `live_mod`; fewer answer `mod_map`. |
| Hardware interface | Eight kinds ("The hardware interface"): seven that Pung draws, a Push 3, a device's window in a host on a Mac (`docs/PUNG-MACOS.md`, "The device's window"), a PC (`docs/PUNG-WINDOWS.md`) or a Linux computer (`docs/PUNG-LINUX.md`), the Pung Rack, an iPad (a beta), an Android device (a beta), Live's device chain and a Push 3 in Control mode (`docs/PUNG-LIVE-WRAPPER.md`), and an Ableton Move under Schwung, which draws there itself. On Pung's seven: default for every module, designed for some: one screen, the same on every kind, with the pointer and the keys where there are no encoders. Segments, and modulation by segment, where a front panel declares them (63 screen files, 2026-12-22). |
| Web interface | A module's own page keeps rule 1 (it talks to the remote interface its source defines, which Pung serves unchanged). **Pung's default page does not**: it talks to Pung's own interface. |
| What stands around | The governor knows which instruments rest, which run one at a time and what each costs from **a list of its own, by module** (`src/limits.go`), not from what the instrument says. |
| Describing a module | No tool yet says how far a module goes. `scripts/dev-module.sh` and `scripts/render-check.sh` build one, play it and round-trip its state. |

## Open

- Whether sounds are part of the state layer, as written here, or a layer of their own.
- The part's name: "hardware interface" here; "device" is avoided because it is a host's word for what a
  module becomes on a track.
- Segments and a segment's modulation destinations are stated in the instrument's screen file today, with the
  compartments; they are meaning (the same on every hardware interface) and belong beside the structure.
- Where an instrument says whether it may rest and how many of it may run: in its package, or in its engine.
- A check that reads a module and states its description.
- A second module format: what it takes to play an engine that is not written in today's (the place in
  Pung's code where a source plugs in).
- A host's name for a control that follows the sound. VST3 has the means (`IComponentHandler::restartComponent`
  with `kParamTitlesChanged`, and with `kParamValuesChanged` for the values), but the plugin Pung's devices are
  (core's `livedevice`, upstream's) reads its classes once and never calls it, nothing carries a name from Pung
  to it, and whether Live 13 honours it is not known: Live 13 crashed once when parameters moved under their
  ids (`docs/NATIVE-MODULES.md`, rule 6). Until it is tried there, the names stay neutral.
