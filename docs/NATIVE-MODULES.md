# Pung-native modules

Status: 2026-12-22. Five are in the published instrument catalog: Nodal Red 2X, OsTIrus, Vavra, Xenia and Vivace, on a
Push, a Mac, a PC (from 0.13.0) and a Linux computer (from 0.19.0), and Vivace on an Ableton Move as well. Sextant is built
and not released. They were written for the Push first, and the rules below are the Push's, the strictest.

## Two kinds of module

| | From another source | Pung-native |
|---|---|---|
| Source code | the module's own repository, listed in its source's `module-catalog.json` | `native/<id>/` in this repository, listed in `native/catalog.json` |
| Built for | Move (ARM) by its author, and for every kind of Pung by Pung | the Push first (x86-64), then every computer; Vivace also for a Move |
| Build | a recipe read from the module's build script, never run (`docs/push-module-builds.md`) | its own CMake and a hand recipe, `scripts/recipes/<id>.sh` |
| Limits | Move's processor, Move's 128x64 screen, Move's `ui.js` | the Push's: four cores, its screen, its eight encoders |
| Updates | follow the author's releases; what Pung adds sits in layers on top | released with Pung's catalog |

A module is native when it would not run on a Move, or has no reason to be shaped by one. Nodal Red 2X
emulates two DSPs and a 68k at 98.2 kHz, which a Move cannot do.

## What stays the same

A native module is loaded by the same chain host through the same plugin API (`plugin_api_v2`,
`move_plugin_init_v2`), and answers the same keys: `chain_params`, `ui_hierarchy`, `state`, `preset`,
`preset_count`, `preset_name`, `is_loading`, `loading_status`, `load_error`. So SOUNDS, the web page, Live's
parameters, a Set's saved state, the catalog and the module manager work with it unchanged. What Pung
adds for a module (`push_ui.js`, the file browser, sound names) is used the same way.

It is not a new plugin format. Only where the source lives and what it may assume are different.

## Rules for a native module

1. **Render off the audio thread when a block can take long.** `render_block` runs on the device's
   audio thread with 1.45 ms to answer. An emulator renders on its own thread into a ring, and
   `render_block` only reads the ring (Nodal Red: 7 ms ahead).
   **An emulator runs in a process of its own** (OsTIrus since 2026-11-23, `ostirus-engine`): the
   plugin keeps the sound and starts the engine with `posix_spawn` (never `fork` in Pung), a memory
   file (`memfd_create`) as its descriptor 3 holding the ring, a queue of MIDI and sound dumps, status
   and what the engine reads from the emulator (wavetables). The engine dies with its parent
   (`PR_SET_PDEATHSIG`); a stop asks, then kills; an engine that dies is started again (3 a minute).
   Emulators hung Pung four times in a week while they booted or shut down; in its own process one
   never can. Its executables link for the Push's loader, `/lib/ld-linux-x86-64.so.2`.
2. **Set the priority of your own threads.** Below the host's audio threads (FIFO 70) and the engine
   (60), above ordinary work. Nodal Red: FIFO 45, set on the thread that creates the emulator's threads,
   so they inherit it.
3. **Keep `dsp.so` unloadable:** `-fno-gnu-unique`, `-Wl,--exclude-libs,ALL`, static libstdc++.
4. **No firmware in the package.** ROMs are the user's; `module.json` `assets` says which files.
5. **Ship every licence text** of what is linked in, in `licenses/`.
6. **A parameter keeps its place** (`stablelayout.go`, 2026-11-23). Live saves what is made against a
   parameter (automation, clip envelopes, Macro and MIDI mappings) by its position in the class, and an
   inserted parameter used to move the rest: measured, a Set opened with its automation on the inserted
   parameter and its neighbour. Now a class keeps the layout it was last written with
   (`classes-known.json`): a parameter at its old position, one that is gone a placeholder, a new one
   after all of them (on an instrument, past the ~165 MIDI-effect parameters, so beyond the 128 Live
   shows: Pung's view plays it in its page). Measured: the same Set with two parameters inserted opened
   with the automation where it was recorded. Ids of their own (core `Param.ID`, branch
   `wip/param-ids`) were tried and dropped: Live 13.0b25 asserts (`flip/src/Float.cpp:114`) opening a
   Set whose automated device has a parameter at another position, whatever its id. Taking a parameter
   out of `chain_params` before this (Nodal Red's bank knob) made the device vanish from an open Set.
7. **Sounds by the contract:** a bank chooser is a level with `items_param` (rows of a number and a label,
   `[{"index":0,"label":"Factory"}]`: with plain names a host shows "Item 1"; `scripts/bank-rows.py` asks
   the builds) and `select_param`, and the
   list answers `preset_names` (every name of the bank) and `preset_name_<n>`. `bank_sounds_<row>` answers any bank's
   names, open or not (`docs/PRESETS.md`, "Every bank, whole"), and a bank chosen loads its first sound. Then SOUNDS shows banks and
   names without loading a sound. A bank as a plain knob gives a list of one bank.
8. **Envelopes, filters and LFOs through Pung's pictures**, `g.envelope`, `g.filter` and `g.lfo`, in the
   instrument's colours (`color`) inside its own panel: they then move with the sound (a note's dot on
   each envelope, the spectrum behind each filter, an LFO's playhead or restart). A curve drawn by hand
   stands still; Vavra's and Xenia's did, until `TestNativeScreensMove` caught it.
9. **An emulator rests while nobody hears it** (2026-11-25, `docs/GOVERNOR.md`). An emulated DSP runs
   whether a voice sounds or not: Vavra's took 41% of a core in silence, Xenia's 67%, OsTIrus's 84%,
   Nodal Red 2X's 179%. Each now takes none. The contract, the same in all four:
   - `set_param("rest_after_ms", N)`: Pung's governor says after how long a silence it may rest (0:
     never). Not the sound's: it is in no state. `get_param("rest_after_ms")` answers it (a module
     that answers nothing is not told again), `get_param("resting")` answers `1` at rest.
   - **Going to rest is `render_block`'s decision** (`Host::heard`, `emu_host.h`; OsTIrus has its own
     copy): the block it just read was silence (within 2 of 32768), whole, with no key held, for the
     time given, nothing was sent to the engine in that time, nothing waits in its queue. It then
     answers silence and stops reading the ring.
   - **The engine stops by itself**: it renders only to keep the ring ahead, and the ring is full. It
     then waits for an entry (`rest_wait`, `emu_shm.h`) instead of waking every 2 ms, and reads nothing
     from the emulator. gearmulator's DSP thread sleeps when nobody asks it for audio.
   - **Whatever is sent ends the rest first** (`Host::send` calls `wake`): a note, a knob, a sound. The
     engine takes it with the ring as far ahead as awake, so a first note is as on time as any other.
     Never make the ring deeper on waking: the notes after the first would be later than it.
   - The two sides can decide at the same moment: `heard` looks at `lastSend` again after it sets the
     flag, `wake` stores `lastSend` before it clears it. One of the two always ends a rest begun then.
   - Reading (`get_param`: a state, a value) never wakes it. The synth's time stands still at rest: a
     free-running LFO goes on from where it was.

   - **Measure the first note awake and rested turn about**, 20 pairs or more: two series one after
     the other differ by several ms on their own. OsTIrus was 3.5 ms late after a rest though its ring
     was as far ahead (`note_lead` in `debug_info`): the emulated Virus gathers more rendered silence
     at rest than it keeps while played. Its engine drops three blocks of that silence as it wakes
     (`WAKE_DROP`), never one that sounds. An emulator added later is measured the same way.

   Measured on a Push for each (docs/GOVERNOR.md has the table): at rest the engine takes 0.0% of a
   core; a note after a rest is never later than awake (Vavra 15.4 ms against 15.7, Nodal Red 14.9
   against 14.8, Xenia 27.1 against 33.1, OsTIrus 13.7 against 15.2); its level is the same within
   about 1 dB; a knob wakes it and holds; another sound loaded at rest plays; a state read leaves it
   at rest; no underrun and no late block, a rest of minutes included
   (`scripts/governor.sh <ip> rest <module>`). Run it again when a module's engine or `render_block`
   changes.

10. **A cold engine keeps its ring deep** (2026-11-25, `Cold` in `emu_shm.h` and `ostirus_shm.h`;
    `docs/GOVERNOR.md`, part 7). The emulator compiles code the first time it runs it, so the first
    notes of a sound an engine has not played underran a ring 7 ms deep (a fresh Vavra: ten on one
    chord), sometimes one 29 ms deep, and never one 44 ms deep (`AHEAD_COLD`, ten cold starts). An engine calls `cold.sound()` when it gives the synth a new
    sound (and starts cold), `cold.note_on()` for every note-on it passes on, `cold.block()` with each
    block's time, and renders `AHEAD_COLD` ahead while `cold.deep()` says so. An engine whose first
    three sounds' first notes bring no slow block switches it off by itself (Xenia, Nodal Red 2X);
    one that had one keeps it (Vavra, OsTIrus). A new engine does the same and finds out which it is.

## Dropouts: where they came from (2026-11-21)

Played on a Push 3 (OsTIrus, chords, sound changes, knobs, Pung's pages), most dropouts were not the
emulator's. Live's plugin waits half a block (1.45 ms) for Pung; a block later than that is silence,
counted as `late` in `/api/devices`. Pung served blocks from a Go goroutine, and Go stopped it now and
then: its garbage collector (twice a second at Go's default), and its scheduler, which takes even a
realtime goroutine off its processor and gives it back only through an ordinary thread. Both waited
for Pung's threads at nice 19, behind the emulators and Live.

| Played, 2 to 3 min | Late blocks | Slowest block in Pung |
|---|---|---|
| Go loop, GOGC 100, nice 19 | about 2.5 a minute | 2.3 ms |
| Go loop, GOGC 800, nice 19 | 5 in 2 min | 2.3 ms |
| Go loop, GOGC 800, nice 0 | 2 in 2 min | 2.1 ms |
| C thread (`rtloop.c`) | 0 in 3 min | 0.12 ms |

The emulator's own misses (`underruns` in `debug_info`) are rarer: OsTIrus renders a chord about 1.2
times as fast as it must, and once in 3 minutes of play one of its blocks took 83 ms (a sound's DSP
code compiled on first use, or RT throttling). Every engine now fades a short block out over 32 frames
and the next one in (a dip, not a click), and keeps the ring deep (1280 frames) for 3 s after a miss.

`scripts/render-check.sh` runs the container with `--shm-size=1g`: OsTIrus died with a bus error in
Docker's 64 MB.

## Layout

```
native/catalog.json          the native modules: the catalogue's entry shape, plus native, modsrc, deps
native/<id>/module.json
native/<id>/CMakeLists.txt
native/<id>/dsp/...
scripts/recipes/<id>.sh      the recipe (required)
scripts/sync-native.sh       native/<id> -> build/modsrc/<modsrc>, its deps beside it; build/catalog-merged.json
```

`deps` names source trees the module is built with, each pinned to a commit. They are synced into the
module's folder under `build/modsrc`, so the module is built, and its source archived for the catalog, from
one folder like every other module. Nodal Red's one dep is gearmulator (`rgeissen/gearmulator`, the fork
JE-8086 is built from).

```bash
scripts/build-push-modules.sh nodalred                       # build and package
python3 scripts/build-catalog.py --base-url "" nodalred      # into the catalog (build/catalog)
```

## Nodal Red 2X

`native/nodalred/dsp/nodalred_plugin.cpp`, on gearmulator's `n2xLib`.

- **Threads:** one emulator thread renders 64 frames at a time through `synthLib::Plugin` (which resamples
  98.2 kHz to 44.1 kHz) into a ring. The emulator's two DSP threads and its 68k thread inherit FIFO 45.
- **The sound is kept in the module** as the synth's own dumps, one multi and four singles. Every change
  goes through the module, so nothing is read back from the emulator. `state` is the multi dump.
- **Slots:** `slot` picks the slot the parameters edit, `slot_a`..`slot_d` put slots into the layer. Slots
  that are on listen on MIDI channel 1, the others on none. A controller for one slot goes past the
  emulator's channel translation (`createPacketSkipTranslation`).
- **Parameters:** 83, of which 75 belong to the synth and 8 to the module (sound, bank, slots, gain). 42
  have a MIDI controller and are sent as one. The filter type and the 25 morph ranges exist only in a
  dump: the slot's single dump is sent, at most one every 120 ms. The 7 performance parameters send the
  multi dump.
- **Sounds:** the emulated synth has none of its own. `banks/*.syx` are read at start; each file is a
  bank, each program or performance dump in it a sound. A program loads into the edited slot, a
  performance replaces all four. The Nord stores no names: `<file>.txt` beside a bank names its sounds,
  one a line. Percussion kits (1063-byte dumps) are skipped.
- **Clavia's factory library** (4 program banks, 100 performances, as `.syx`) was played through on the
  Push, two notes per sound: 494 of 496 sound, the other two want the mod wheel. A sound change costs one
  or two short underruns. Program banks 4 to 9 and performance banks 1 to 3 are in the firmware itself
  and cannot be reached yet.
- **Incoming controllers** other than the wheel, the pedals and all-notes-off are dropped: every other
  controller is a knob of the synth and would change the sound behind the parameters.

- **A controller right after a dump is lost** (measured): the synth is still receiving the dump, at MIDI
  speed, and the dump's value wins. So while a dump is on its way, or waiting, a change goes out in the
  next dump instead of as a controller, and dumps are sent one at a time.
- **The emulator's logs are switched off:** the 68k core writes every register access to stderr.

### Measured on a Push 3 (i3-1115G4, 2 cores, 4 threads), 2026-11-18

In a harness that calls `render_block` every 2.9 ms, beside a running Live:

| | |
|---|---|
| Boot | 1.8 s |
| DSP A, DSP B threads | 50 to 58 % of a logical core each, whether 0 or 20 voices sound |
| Emulator thread | about 11 % |
| A 64-frame block (1.45 ms of audio) | 0.78 to 1.06 ms, at most 1.51 ms |
| Underruns, 20 voices in 4 slots | 0 |
| C4 | 261.5 Hz |

The emulator runs about 1.5 times as fast as it must. The DSP clock setting gearmulator offers changed
nothing here (tried 30 to 100 %), so it is not a parameter.

Checked by spectrum: the four waveforms of each oscillator, the mix, filter types 1 to 4 (LP 12, LP 24,
HP 24, BP), cutoff, a program and a performance loaded from a bank file, state save and restore. Filter
type 5 looks like notch plus low pass; type 6 can only be set by a dump and is not on the real panel.

### The shutdown crash

On the Push the module crashed in `~JitBlockChain` on 6 of 8 shutdowns. gearmulator's `MmuArray` unmapped
a block and mapped it again; another thread's `mmap` could take the address in between. The Nord has two
DSP threads. `native/nodalred/patches/0001-mmu-remap-atomically.patch` replaces the mapping in one step:
18 of 18 shutdowns clean. The patch is applied by the recipe and has not been sent upstream.

### Its own process (0.1.3, 2026-11-23)

The emulator runs in `nodalred-engine` (`dsp/nodalred_engine.cpp`), with `dsp/emu_shm.h` and
`dsp/emu_host.h` (shared by the modules that followed). The plugin's run thread starts and watches it
and does what the sound needs: the master volume and the whole sound once the engine runs, dumps at the
synth's pace (`flush_dumps`), the ring deep around a sound change (`wantDeep`, `deepUntil`), and the
firmware's sounds read once, their answers coming back through the engine's queue. On the Push, as a
device without Live: the engine killed with `kill -9` was back ("Ready") in 8 s, a destroyed device
left no engine; offline (`render-check`) a chord at -16 dB, no underruns. gearmulator looks for files
beside its program: the engine is started under its full path. Its log is silenced in the engine
(`Logging::setLogFunc`), as it was in the plugin.

### In Live on the Push, 2026-11-18

Loaded on a MIDI track through the Remote Script. Notes sound (-14 dB for a four-note chord), the audio
thread's part takes 0.06 to 0.6 ms a block, no late blocks while playing. SOUNDS lists six banks and a
bank's 99 names; a sound auditioned and cancelled comes back. The seven parameter pages draw with Pung's
standard pictures (filter curve, envelopes). An edit and the chosen sound survive a restart of Pung.

### Its screens (`native/nodalred/push_ui.js`)

![The panel](shots/nodalred-panel.png)

![The Nord's screens on the Push](shots/nodalred-design.png)

The Nord has no menus, its panel is the instrument, so the compartments are the panel's sections, each
with a picture of what its knobs do together:

| Compartment | The picture |
|---|---|
| Panel | the whole Push screen as the instrument's front panel, in its red: every knob where the hardware has it, standing where the sound has it; the slot display and buttons, the selectors as lit legends. A front panel; the encoders play slot, cutoff, resonance, envelope amount, mix, attack, release, portamento |
| Slots | the four slots as tiles over their on/off knobs: the sound, the waves, the filter, which are layered, which one the knobs edit |
| Oscillators | both waveforms as they are (pulse width, the interval, hard sync, FM), and their mix or ring modulation |
| Filter | the response of the chosen type, where the envelope takes the cutoff, the envelope |
| Amplifier | the envelope, and how keys are played, in words |
| Modulation | who moves what: LFO 1, LFO 2 or the arpeggiator, the mod envelope and the wheel on the left, their destinations on the right, a line as strong as the amount |
| Morph | every morph range on its own knob: the line is where the knob stands, the arc where velocity or the wheel takes it |

Every other screen carries the red as a bar at its left edge. The name on the panel is the emulator's
(Nodal Red 2X), never Clavia's.

Three things it needed:

- **`slots_info`**: one read that says all four slots (the parameters only say the edited one).
- **A selector** (`"selector": true` on `slot` in `chain_params`): turning it from Live changes what the
  other parameters read, so Pung reads them back within 60 ms (`devices.go`, `wantResync`).
- **Cached curves.** The first version took 9 ms a frame on the Push, whose processor the emulator is
  already using, and Pung switched it off (the limit is 8 ms). Every curve is now computed when what it
  shows changes: 2 to 5 ms a frame.

### One emulator at a time

2026-11-18: after a restart of Live, its recovery brought back a Set with two Nodal Red devices. Two
emulators are six threads at realtime priority wanting three cores; the Push has two. It stood still
for seven minutes, until it was switched off and on.

The module now takes a system lock (`flock` on `/dev/shm/pung-nodalred.lock`) before it starts the
emulator. An instance that finds it taken stays silent, says "Waiting: another Nodal Red 2X is running",
and starts when the other is gone. The lock also holds between Pung and the child processes that probe a
module. Checked on the Push with two instances at once: one set of emulator threads, the second started
the moment the first closed.

Rule 8 for a native module: **what cannot run twice must refuse to run twice by itself.** A Set, Live's
recovery or a duplicated track can always ask for a second one.

**One of each is the Push's limit, not the emulator's** (2026-12-08; the owner: "I think we can remove the lock that
we have on the push for PC and Mac"). Two of one emulator share nothing: each has its engine in a process of its own
and its own memory. So the lock became places (`dsp/emu_permit.h`, the same file in all four): as many as the Pung
the module runs in says (`PUNG_EMULATORS_EACH` in its environment, `deployment.go`: one on a Push, and one where
nothing is said, a Pung from before this), each place a record lock as the one lock was, the first of them the
very file it had. On a Mac and a PC there is no count: the governor lets an emulator start while the machine has
room for it (`govrest.go`), by what one of its kind was seen to take on that very machine (`govcost.go`:
`<data>/emulator-costs.json`; the least of three readings in a row, an engine's start counted, never lowered),
with a whole core kept free. A machine's first emulator of a kind has no number yet: the next one waits about ten
seconds for it. `scripts/emulators-at-once.py <firmware folder> <id> <n>` asks for n at once and reports each.
On an M3 (8 cores), 2026-12-08: four OsTIrus at once and three Nodal Reds at once sounded, each with its own
engine, with one underrun among them while the others started; of eight OsTIrus asked for, five ran (one was read
at 1.0 of a core) and three waited, "the Mac is too busy for it now … it starts when there is room".
`TestOneOfEachIsThePushsLimit`, `TestAComputerKeepsRoomByWhatItSawItself`,
`TestAnEmulatorTakesAsManyPlacesAsItsPungSays` (the header itself, as two processes).

### A knob and the screen

Reported 2026-11-18: a turn showed on the screen with a long lag. Measured on the Push, from the turn
to the frame sent (`/api/surface/state`, `turn_to_screen_ms`): 60 to 110 ms. A CPU profile of Pung
(`/api/debug/profile`) named three causes, none of them the emulator:

| Cause | Fix | Share |
|---|---|---|
| Pung read and parsed every module's `module.json` many times a frame (`findModule`) | the list is kept while the module folders are unchanged (`scanModules`) | over half of Pung's own processor time |
| the panel drew its ground, frames and legends every frame, in JavaScript | `g.layer`: drawn once, copied after that | 26 ms a frame down to 3 |
| a frame waited for a 33 ms clock, and filling rectangles blended pixel by pixel | a 16 ms clock; solid fills written straight into the pixels | 25 ms and 5 ms |

After: 8 to 16 ms on the panel, 13 to 23 ms on the filter page. The first cause slowed every module's
view, and grew with every module installed.

### The firmware's own sounds

Program banks 4 to 9 and performance banks 1 to 3 are part of the firmware. The synth sends any of them
when asked (a dump request), so on its first start the module asks for all 890, one at a time, and writes
them into `banks/` as `ROM Programs 4.syx` and so on. In Live on the Push that took 200 seconds, with
dropouts while it ran; it happens once. A request's type is the dump's plus 14 (a program) or plus 10 (a
performance); type 20 also means "send all controllers" for slots 0 to 3, so the first four programs of
bank 5 cannot be asked for.

### Every option name, measured

The manual lists a selector's options top to bottom and the synth counts them from the bottom. Each was
checked on the Push by spectrum or pitch track: the oscillator waves, the filter types and key tracking,
the LFO 1 waves (Random, Saw, Triangle, Square, Soft Random) and destinations (PW, Filter, Osc 2, Osc 1+2,
FM), LFO 2 and the arpeggiator in one parameter (Arp Down, Arp Up, Arp Up/Down, LFO Amp, LFO Osc 1+2, Arp
Random, Echo, LFO Filter, Off), the mod envelope's destinations (Osc 2, FM, PW, None), the voice modes
(Mono, Legato, Poly). LFO 2's mode only settles when it arrives in a dump, not as a controller after an
arpeggiator mode.

### Not verified yet

- A Set saved in Live and opened again.
- The pressure and pedal destinations' names (taken from gearmulator's list).
- Turning Edit Slot on a Push encoder (the selector's read-back), by hand.
- Four slots layered at full level clip; whether the default output gain should be lower.

## Options that cannot be chosen now

A list parameter may name a key that says which of its options can be chosen at the moment:
`"available_param": "slot_available"` in its `chain_params` entry, and the module answers that key with
one character an option (`"1010"`). A turn on the Push passes over the others, so the value never shows
one of them, and the web page greys their buttons. Nodal Red 2X uses it for the edit slot: only the slots
that are on.

## OsTIrus (Access Virus TI)

gearmulator's Virus TI (`virusLib`), measured on a Push before it was built: the TI and TI2 at 2.3x real
time under load (about 77% of one core at real time), the Snow at 3.1x (about 40%). Nodal Red 2X's
foundations: the emulator on its own threads feeding a ring, 6 dB of headroom and a soft limiter, one
instance at a time (`/dev/shm/pung-ostirus.lock`).

- **One firmware, three synths.** The installer's `.bin` holds the TI, the TI2 and the Snow; `model`
  starts the emulator again as the other. Its factory banks are the banks, their names read from it.
- **A parameter is a byte of the single.** The 512-byte single (pages A, B, 6E, 6F) is the state; a
  turned knob changes its byte and sends that byte as a parameter change, so the dump is always the
  sound as it is.
- **The layout is generated, the design is not.** `tools/gen_params.py` reads gearmulator's own
  descriptions (`parameterDescriptions_TI.json`: pages, ranges, value texts) and lays them out by the
  table at its top: one page one thought, eight knobs, the same knob doing the same job on sibling pages
  (Attack knob 1 of every envelope, Rate knob 1 of every LFO). 234 parameters on 32 pages: of a single's
  563 bytes, about 300 are not for a player (arpeggiator steps, name characters, controllers).
  Names are twelve characters at most, so the encoder row shows them whole.
- **Numbers name their values.** A long value list (a send level in dB, 124 matrix destinations) is a
  number that shows its text (`value_labels` by reference into `value_lists`): an enum steps one
  option a gesture, and inline lists would not fit chain_params.
- **The front panel is the Soft Knobs.** Every TI patch points three knobs at what matters in it and
  names them; the device opens on a front panel whose first three encoders are those knobs under the
  patch's names, beside cutoff, resonance, filter envelope and the two sends. Above them the display
  and what the patch is made of: oscillator models, filter modes and routing, the effects that are on.
- **The screens draw the real wavetables** (2026-11-22). The TI's tables are in its DSP's memory after
  boot: a directory of 100 entries (two words each: the table, and where the DSP builds its waves once a
  voice plays it), found by its shape, not an address; each table a header (log2 of harmonics a wave,
  waves, a flag, a gain) and its waves as harmonic spectra, a byte a harmonic. A wave is
  sum (b_h/127)^2 (-1)^h sin(2 pi h (n+0.5)/N): sample for sample the waves the DSP builds (tables 1, 2, 4,
  9, 12, 33, 61, 92, 99; the flag-1 tables within 3%). Index i plays the crossfade at i (waves-1)/127
  (fitted from rendered notes). `read_tables()` runs in the engine after boot (patch 0002:
  `Device::getDspA()`), `wave_view_1`/`_2` hand a table to the screens (`"<waves>:<hex>"`). Not modelled:
  what Wave PWM does to the wave, the step between waves at Interpolation 127; the Classic model's
  "spectral waves", Osc 3's waves and Grain/Formant still draw a stand-in.
- **Its own process** (0.1.3, 2026-11-23): `dsp/ostirus_engine.cpp` is the emulator thread that was,
  `dsp/ostirus_shm.h` what the two share. On the Push: the engine killed with `kill -9` was back
  playing in 6 s; a model switch is a new engine; a Pung restart leaves none behind; a minute of chords
  1 underrun, 0 late blocks.
- **Not yet:** the TI's multi mode (16 parts), the vocoder and input (an instrument has no input).

## Vavra (Waldorf microQ)

gearmulator's microQ (`mqLib`): a 68000 running Waldorf's OS beside one DSP56300, about 22% of one core
on a Push. Its engine is `waldorf_engine.cpp`, shared with Xenia (the Microwave II/XT, `xtLib`, below):
OsTIrus's design, the emulator on its own thread into a ring, one instance at a
time (`/dev/shm/pung-vavra.lock`), the firmware found by gearmulator's own loader in `roms/`.

- **The OS carries no sounds.** A microQ keeps them in flash, so they come from sound sets: Waldorf's
  sysex dumps in `sounds/` (the factory set `mQ_factory2001.mid`, 300 sounds), read with gearmulator's
  MIDI file reader. A sound loads as a dump into the edit buffer, with the ring deep (as OsTIrus).
- **A parameter is bits of a byte.** 341 of them (`tools/gen_params.py` writes `dsp/mq_params.h` and the
  page lists in `push_ui.js`); a turned knob sends the whole byte, so a parameter sharing it (voice mode
  and unison, an envelope's mode and trigger, an arp step's type, glide and accent) is kept.
- **The effects reuse their bytes.** What byte 130 means depends on the effect in the slot, so the
  effect knobs are neutral (`fx1_p1`..) and a table per effect type says what each is. In Live they are
  "FX1 Param N"; the effects panel names them (`fx1_labels`, `fx1_values`).
- **The front panel is the edit matrix**, seven rows of eight, the lower buttons lighting a row
  (`draws_tabs`). Live keeps those rows, the oscillators and the mixer: Live pads every page to eight,
  so a short page costs slots.
- **Warmed up before it is heard**, as OsTIrus: the first chords after a start underran the ring while
  the emulator compiled (seven in a minute, a block of 22 ms), none after.
- **Heard without Live**: `scripts/render-check.sh vavra <assets>` loads the shipping `dsp.so` as the
  chain host does and measures a chord. Measured 2026-11-20: every bank plays, the pitches are right
  (C3 at 130.5 Hz), closing Filter 1 moves the chord from -26 to -49 dB.
- **In Live, 2026-11-20**: 128 entries in Live's list, 97 of them Vavra's (the rest "Device On" and page padding); a parameter set from Live reaches the synth; beside OsTIrus
  and Braids, all three playing, the Push 53% idle and no dropout of Vavra's own; a sound and its edits
  survive a restart of Pung.

### Vavra and Xenia in processes of their own (Vavra 0.1.4, Xenia 0.1.3, 2026-11-23)

`waldorf_emu.cpp` (identical in both, with `waldorf_family.h`) is the engine, `vavra-engine` or
`xenia-engine`: it boots the synth from the roms folder, asks it for its sounds when the plugin found no
sound set (`ASK_LIBRARY`; each dump back through the queue, then `LIBRARY_DONE`), plays the warm-up chord
with the plugin's sound and renders. Xenia's engine publishes the DSP's wave memory every 100 ms; the
plugin reads a computed table from two snapshots that agree, and asks the synth for a stored table's
waves through the queues as before. On the Push, as devices without Live: Xenia (256 sounds asked of
the synth) and Vavra (the factory set) up in about 3 s, back after `kill -9` in 2-3 s, nothing left
after a destroy; offline both play, and Xenia's tables draw.

## Xenia (Waldorf Microwave II/XT)

gearmulator's Microwave II/XT (`xtLib`): a 68000 running Waldorf's OS 2.33 beside one DSP56300, on the
engine Vavra uses (`waldorf_engine.cpp`, built with `WALDORF_XT`; one instance at a time,
`/dev/shm/pung-xenia.lock`). It boots in about 0.6 s.

- **The ROM is two halves, or one dump.** The XT keeps its wavetables and factory sounds in ROM, so an
  OS update `.mid` alone cannot run it; beside a ROM it updates it. gearmulator's loader finds the
  files in `roms/` by content: a 256 KB dump, or the two 128 KB Am29F010 halves.
- **The sounds come from the synth.** 256 factory sounds in banks A and B, asked for one by one
  (0.6 s, `fam::BANKS`). gearmulator answered bank B with bank A (`m_romSingles[_loc + 100]`;
  `patches/0003-xt-bank-b-index.patch` reads `_loc + 128`), and its 68000 printed every LCD update to
  stderr (`patches/0002`, quiet unless `PUNG_MC68K_LOG`).
- **It boots in Multi mode**, which ignores a single dump; a Single-mode dump right after boot
  (`fam::BOOT`) puts it where a sound can be loaded. It is silent while it takes a sound in, so
  `render-check` waits longer before the chord (`RENDER_SETTLE_MS`).
- **214 parameters on 32 pages** (`tools/gen_params.py` writes `dsp/xt_params.h` and the page lists in
  `push_ui.js`). An enum whose options are not its raw values in order is a `rawmap`: the XT's effect
  types are 0..7 and 32..34.
- **The screens draw the real wavetable.** The front panel and the Waves page show the sound's table as
  a landscape of its waves, the two start positions lit, the three fixed waves every table ends in
  (61..63: triangle, square, saw) beside it. The waves are the synth's: when the sound's table changes
  the engine asks for it (`F0 3E 0E 7F 03 hh ll F7`, a 64-slot table) and then for each key wave in it
  (`02`), one at a time because the XT drops a burst of requests, parsed by `xt::State`. A slot between
  two key waves is their crossfade, as the synth plays it. `get_param("wave_view")` hands the screen
  positions 0, 4 .. 60, 32 points each, as hex: `""` while the waves are coming.
- **The tables the synth computes (28..51, 64..95) are drawn too** (2026-11-22). They cannot be asked for
  over sysex, but the 68000 writes the sound's whole table (key waves, crossfades and computed waves) into
  the DSP's Y memory at 0x24000 in Single mode, 256 words a slot (128 samples, then halved copies), a
  sample in bits 16..23, the cycle starting 3 samples early. Checked: tables 0 and 5 there equal their
  sysex waves exactly; zeroing the block under a held note drops the level to 40% (it is what plays).
  The engine reads it off the audio thread (patch 0004: `Device::getXt()`) once two reads 100 ms apart
  agree and slot 61 is the exact triangle; `"algo"` only if that check fails for 3 s.
- **The effect panel names A, B and C** by the effect (Delay: Time, Feedback, Mix).
- **Heard without Live**: `RENDER_SETTLE_MS=1500 scripts/render-check.sh xenia <assets>` (`?wave_view`
  reads the table after the chord). Measured 2026-11-20: of ten sounds, nine give nine different
  chords at the right pitch and one (A50 "Tsching") is silent for a held chord; closing the cutoff
  moves the spectrum from 4883 Hz to 638 Hz; an effect type set by name reads back as itself.
- **On the Push, 2026-11-20**: every page walked with the real values; tables 0 (Resonant), 3, 5, 13,
  100 drawn from the synth's waves and 40 named as computed; beside Vavra and Tablor no dropout of its
  own (one late block a minute on all three at once); its sound survives a restart of Pung.
- **In Live, after an Apply, 2026-11-21**: Live keeps 119 of the 214 parameters (128 entries with
  "Device On" and page padding): every page up to LFO Shape, so all but the play parameters, the
  modulation matrix and the arpeggiator. **Count on a device inserted after the Apply**: the one
  inserted before it took Xenia's names but kept its old list's length (90 entries), which read as
  "89 kept" until a fresh instance showed 119. A value set in Live reaches the synth (F1 Cutoff 76, then 25), a wavetable chosen in Live brings its waves to the
  screens, and an edit in Pung shows in Live. The state round-trips with its edits (`state` read, the
  sound changed, `state` written back: the sound and its cutoff return). An Apply before Xenia could
  read its parameters had registered Pung's own 89 instead: install a ROM-needing module's ROM before
  the Apply that brings it into Live.


### Xenia's modulation, live (2026-11-24)

Where the sound has its cutoff and its two waves now (`live_mod`; UX-GUIDELINES.md, Live pictures,
*Modulation*), read from the DSP's memory. Found with `native/xenia/tools/xt_scan.cpp` (CMake target
`xenia-scan`, never shipped): it boots the XT from the firmware, holds notes with a modulation on and off
and reports the words that follow it (`scan <target> [chord|stagger|stagger12]`), records given words
while notes start one at a time (`watch`), or dumps low memory after each note (`dump`). In Single mode
on one DSP:

- five voices; the k-th note takes voice k-1, later notes take voice 0 again;
- `Y:0x60 + 28 v`: the voice's oscillator phase increment (twice the value an octave up). The engine
  tells which voice a note took by which increment moved most in the 80 ms after it;
- `Y:0xEC + 14 v`: the voice's cutoff with all that moves it (LFO, filter envelope, keytrack), the same in
  `Y:0xF3 + 14 v`; idle, a voice holds the knob's. A semitone a knob step up to about 90, closer above
  (`XT_CUT` in `waldorf_engine.cpp`, measured over the knob's travel, reads it back as the knob);
- `X:0x61 + 28 v` and `X:0x68 + 28 v`: Wave 1 and Wave 2 as `Y:0x24000 + 256 * wave`, the slot of the
  wave memory the oscillator plays (whole waves).

The engine publishes the newest voice's three every 10 ms in `aux` (`LIVE_*`, `waldorf_family.h`); the
plugin answers `live_mod` with them in knob units while a note is held or let go less than 3 s ago.
Xenia's panel lights the waves played now over the table and puts a dot on the knobs they move; the
filter pages follow through Pung's `g.filter`. Checked offline (render-check, a filter envelope from
knob 40: the cutoff rose to 111, held, fell back through 86).

### Assigning modulation on Xenia and Vavra (2026-11-24)

Pung's ASSIGN screen (`mod_map`, `mod_set`) on the synths' own matrix (`waldorf_engine.cpp`, both): the
slots in the sound's bytes (XT: sixteen, source, amount, destination from byte 192; microQ: its eight
standard slots, source, destination, amount from 285; 3 bytes a slot. **The microQ's bytes after its
eighth slot are the arpeggiator's**: reading sixteen there, until 2026-11-24, showed arp bytes as routes
and could have written a route into them; its eight fast slots, 261..284, have lists of their own and are
not offered). The sources are the synth's own list (ids `s<n>`, its number), the destinations the knobs
the matrix destinations move (`kModDest`): an oscillator's pitch is its semitone knob (the root the route
moves it from), and the destinations with no knob are named (`kModNames`, `names` in `mod_map`): the
pitch of every oscillator, and on the XT each LFO's level. An amount is the slot's byte
around 64, -1..1. A new route takes the first slot whose source is Off, a route at 0 frees its slot; each
byte goes to the synth as a knob's does, and the routes are the sound's (saved with it). No polarity: the
matrix has none. Checked offline: a route made, listed next to the sound's own, and removed.

### Assigning modulation on OsTIrus (2026-11-24)

The Virus's six assign slots (`ostirus_plugin.cpp`, `kAsSlots`): each one source and up to three
destinations with an amount, so a route on the screen is one destination of a slot. The sources are the
Virus's own, an LFO once (`l1`..`l3`): its bipolar and unipolar sources (21..23, 29..31) are that source's
two polarities, the turn's polarity on Pung's screen choosing between them. The destinations are the knobs
the Virus destinations move (`kAsDest`, generated from the destination names, 65 of 128; the pitches and
the slots' own amounts stay off). A new route joins a slot of its source and polarity with a free
destination, else takes a slot that drives nothing (no source, or every destination off or at 64), whose
other destinations are cleared; a slot that drives anything, even a destination with no knob, is never
taken. A route whose polarity changes moves to a slot of that polarity; at 0 it is removed, and a slot left
with nothing is freed. Factory sounds often use all six: Pung's screen says so when a new route is not
taken ("NO FREE MODULATION SLOT"). Checked offline: made bipolar, turned unipolar, removed.

### Nodal Red's modulation, live (2026-11-24)

Where the sound has its cutoff now (`live_mod`), read from the DSPs (`native/nodalred/tools/n2x_scan.cpp`,
target `nodalred-scan`, never shipped; `patches/0002` gives the research and the engine
`n2x::Device::getHardware`). In poly mode the first ten notes take DSP B's voices, the next DSP A's;
voice k of each holds at `Y:0x12 + 22 k` (and the next word) its filter cutoff with LFO 1, the filter
envelope and keytrack in it: `5152 * 2^(knob / 12)`, a semitone a knob step over the whole travel
(`nodalred_live.h`). The engine takes the newest voice as the one whose cutoff moved most in the 80 ms
after a note-on (a note that moves none, as an LFO moves all alike, keeps the voice) and publishes its
word every 10 ms in `aux`; the plugin answers `{"cutoff": knob}` while a key is held or let go less than
3 s ago. With slots layered the newest voice may be another slot's than the one edited. The panel's knobs
and encoder row draw it (`modMark` in `push_ui.js`). Checked offline: a filter envelope from knob 40 rose
to 108 and fell back to 40.02.

### Assigning modulation on Nodal Red (2026-11-24)

The Nord's routes are fixed: LFO 1 to the pulse width, the filter, osc 2's pitch or FM; LFO 2 to the filter;
the mod envelope to osc 2's pitch, FM or the pulse width; one destination a source, the edited slot's. Its
`mod_map` lists each source with the knobs it can reach (`"dests"` on the source; Pung shows the others
FIXED for it), its `mod_set` sets the source's destination and amount (a route to another destination moves
the source there; 0 removes it). The mod envelope's amount goes both ways, the LFOs' one. Checked offline.

### Vavra's modulation, live (2026-11-24)

Where the newest voice has Filter 1's cutoff now (`live_mod`, `{"f1_cutoff": knob}`), from a hook in the
microQ DSP's program. Found with `native/vavra/tools/mq_scan.cpp` (target `vavra-scan`, never shipped):

- **The first search was wrong, not the synth.** It "cleared" sixteen modulation slots from byte 287: the
  microQ has eight, and slots 9 to 16 wrote 64 into the arpeggiator's bytes, Arp Mode among them (byte
  311). Every run played an arpeggio, not a held note, so no word could follow the LFO. The tool now
  clears eight slots and sets Arp Mode off.
- **The 68000 sends no modulation.** Its words to the DSP (HDI08, tapped in the emulator) are batches of
  parameters, about 50 a second, each opened by host command `$80` and closed by `$82` (a four-word batch
  `c00000 1c0000 080fe0 081001` before each); the cutoff knob is word 38 of the 57-word batch, `0` at knob
  64, and it does not move with an LFO. LFOs, envelopes and the matrix are the DSP's.
- **The DSP keeps no voice's modulated values.** For each voice (`func_000382`, the voices in the list at
  `X:$2F2`, newest first, the place being played at `X:$13`; a voice's record in external memory from
  `$80F44`, `$92` words apart) it rebuilds the voice's parameters at `Y:$20..$3F`, adds the modulation
  matrix into them (`$3D6..$3E0`: each route `y:(r1) += source * amount`) and plays the voice from there:
  Filter 1's cutoff is `Y:$34`, `(knob - 64) * 2^17`, linear over the knob's travel, LFO, envelopes and
  matrix in it. Read at any moment it is the voice played last (the oldest) or, mid-loop, another one:
  nothing else in internal or external memory follows the modulation.
- **The hook** (`waldorf_emu.cpp`, `WALDORF_MQ`): the two instructions after the matrix (`$3E1`, `$3E2`:
  `move y:$26,a`, `move y:$20,y0`) become `jsr >$1400`, and a stub in the program memory the firmware
  leaves free (`$1400` on; the emulator fills it with `debug`) copies `Y:$34` to `Y:$7F000` + the
  voice's place in the list, then runs the two moved instructions and returns (it uses `b` and `r7`,
  which the program sets again right after). `Y:$7F000` is internal memory the real DSP does not have:
  nothing of the firmware's is there. The engine writes the patch from a thread of its own (ordinary
  priority) between two of the DSP thread's batches: that thread holds its lock through each batch and
  while it waits for its audio to be taken, so only a `try_lock` from another thread, while the engine
  goes on rendering, finds it free. It patches only where the two words are the measured ones (another
  firmware: no live cutoff, said once in the log), checks once a second that the hook is still in, and
  puts it back after the 68000 has loaded the program anew. Every 10 ms it publishes `Y:$7F000` while a
  voice sounds; the plugin answers `live_mod` with it, in knob units, while a key is held or let go less
  than 3 s ago.
- **Checked offline** (`vavra-scan hook`): five notes a quarter-second apart with a filter envelope from
  knob 40 each start at 111 and fall back to 40 as the newest, while `Y:$34` jumps between voices; LFO 1
  on the cutoff draws its triangle, 24 to 104 around 64; the knob alone reads back 20, 64 and 110.
  Vavra's encoder row draws the arc and dot (`nowOf` in `push_ui.js`), the filter pages through `g.filter`.

### OsTIrus's modulation, live (2026-11-25)

Where the newest voice has Filter 1's cutoff now (`live_mod`, `{"cutoff": knob}`), from a hook in the
Virus DSP's program, as Vavra's. Found with `native/ostirus/tools/ti_scan.cpp` (target `ostirus-scan`,
never shipped; run it with Docker's `--shm-size=1g`, as render-check does: the emulator maps its memory
through /dev/shm, and the default 64 MB is a bus error; modes `pdis`, `hook`, `SCAN_BOOTSOUND`):

- **The earlier "fast LFOs act elsewhere" was the scan's sound, not the synth.** Its plain sound left LFO
  2 in envelope mode (byte 81): one cycle and then still, the faster the rate the sooner. With the LFO
  looping, the cutoff the program works out follows it at every rate (1 Hz at rate 60, 3.6 at 90, 11 at
  110, about 86 at 127), the audio's brightness in step (correlation 0.67 at 10 ms).
- **Where.** Filter 1's cutoff is worked out a voice at a time in `func_000938` (P:$938; the analog
  filter models, modes 4 to 7, in `func_04ffd2` in external program memory), the part's record in r1 and
  the voice's in r0 (X:$50 + $32 k; the TI's second DSP runs the same program for its share of the
  voices), and stored with `mac y0,x0,b  a,y:>$46ac9` (P:$95D, P:$4FFF2): 256 + 7680 c, c held to 0..1
  (the knob k alone is 1361 + 60 k: fully open from k = 110), knob, keytrack, filter envelope, LFO 2's
  cutoff amount, an LFO's assign and the matrix in it. `Y:$46AC9` is the next voice's a moment later, and
  read from outside it was any voice's, or something else's. A record of another kind (X:$B59) is worked
  out too, always open, hundreds of times a second: not a voice.
- **The hook** (`ostirus_engine.cpp`, live cutoff; `patches/0003` exposes the DSP's thread): both stores
  become `jsr >$1F000`, a stub in the program memory the firmware leaves free (it ends at $1BFC) that
  writes each (value, r0) into a ring at Y:$1E000 (a modulo buffer, $2000 words, in internal memory the
  real DSP does not have) and then does the store. While it borrows r7 and m7 it masks interrupts (an
  interrupt routine keeps r7 as its own pointer: without the mask that routine's pointer and the ring
  were both corrupted), gives the SR back before the store (whose flags the program goes on with), and
  waits two instructions after loading an address register (the address unit's pipeline: the old r7 was
  used). It goes in from a thread of its own at ordinary priority that spins on the DSP thread's lock
  with a yield (it is free only between batches, briefly: a 50 µs sleep between tries missed it for
  seconds), only where both stores are the measured words and the PC is not in the way, on each DSP,
  checked once a second and put back if the program is loaded anew (with the ring reset).
- **The newest voice.** Every 10 ms the engine reads the rings: a voice written more than 100 times a
  second over the last 100 ms sounds (a DSP's voices share about 3000 writes a second, a silent one gets
  about 40); the newest is the one whose cutoff moved most in the 80 ms after a note began (a new voice,
  or one taken over), as Nodal Red's; a note that moves none keeps it. The plugin answers `live_mod` in
  knob units while a key is held or let go less than 3 s ago; at the top (7935) a knob above 110 is the
  sound, not a modulation. The encoder row draws the arc and dot (`modMark`); the filter pictures follow
  through `g.filter`.
- **Checked offline**, through the shipping plugin and engine (render-check, `RENDER_WATCH=live_mod`):
  LFO 2 at rate 90 sweeps 0..102 and back; a filter envelope from knob 40 opens fully and falls back
  through 100, 89, 77 ... 46; the knob alone reads itself (scan: knob 0, 20, 40, 64, 90 exactly); an
  analog filter (Badmouth, mode 5) reads 72..86 around its knob 81; `{}` once the voices end. Hooked and
  unhooked audio match (level, peak, largest step, brightness spread); underruns are the container's
  (the same 7 to 9 with and without the hook: no realtime priority there).
- **Found on the way, not live_mod's:** a knob turned right after a sound loads can be lost. The engine
  applies the sound's dump when its ring is deep, after the knob's change that came later (render-check
  `preset=17 cutoff=40` and `cutoff=90` sound alike, and the reading shows the sound's own cutoff).

## Vivace (a spectral warping wavetable synth)

Not an emulator: a port of an open-source (GPLv3) software synth's engine, built unchanged from its
repository at the commit pinned in `native/catalog.json` (`deps`), with JUCE reduced to six modules (core,
events, audio_basics, data_structures, audio_formats with every codec off, dsp). The original's name
appears nowhere (its licence forbids naming a build after it); the source is credited, as GPLv3 asks, in
`licenses/NOTICE.txt` only. Its factory presets may not be shipped either: the 12 factory sounds are
Vivace's own, written by the engine at build time (`vivace-export factory`, `dsp/vivace_factory.cpp`).

- **The Push's build**: `-march=x86-64-v3` (AVX2), fast math (a Mac's and a PC's by their own builders, a
  Move's below). The `dsp.so` unloads cleanly
  (`-fno-gnu-unique`, `--exclude-libs`, static libstdc++).
- **The engine pattern without an emulator.** The engine renders on its own thread (`vivace`, FIFO 45)
  into a ring, 64 frames at a time, 256 kept ready, 1024 for 3 s after a miss; 6 dB of headroom and a soft
  limiter; a short block fades out and in. A second, ordinary thread (`vivace-io`) builds the engine and
  loads sounds (75 to 220 ms) while the ring plays silence: a sound change is a short gap, never an
  underrun. Knobs write the engine directly and MIDI goes through a lock-free queue: the host's calls
  never wait. LFOs follow Live's tempo and beat. **No one-instance lock**: two Vivaces run side by side.
- **The state names the sound, it does not carry it.** A sound with its wavetables is about 200 KB and
  the chain host drops a state over 16 KB (`MAX_SYNTH_STATE_LEN`): the state is the preset file the
  sound came from plus every control that differs from it (159 bytes for a typical edited sound).
- **Your own sounds**: `.vital` files (the original's JSON preset format, wavetables inside) in the
  module's `presets/` asset folder; each folder a bank in SOUNDS. A sound asking for more than 16
  voices or more than 2x oversampling is played with 16 and 2x.
- **444 parameters on 61 pages**, from the engine's own definitions: `vivace-export params` writes
  `tools/engine_params.json`, `tools/gen_params.py` turns it into `dsp/vivace_params.h` and the page list
  in `push_ui.js`. Knobs read in the synth's units (Hz, s, dB, %, cents, degrees) through 64 value lists;
  each filter's model and style are one 32-entry type list, as the synth's menu offers them. The first 15
  pages (120 parameters: Play, Osc 1-3, Sources, Filter 1-2, Env 1-3, LFO 1-2, the effects most used)
  are the ones a limited list in Live keeps.
- **Measured on a Push 3, 2026-11-22**, the engine thread's share of one logical core beside a running
  Live (2x oversampling): an init sound 9% at 8 voices, 15% at 16; a pad of 5 unison voices with a second
  oscillator 8.5% / 19% / 33% at 1 / 8 / 16 voices; the worst case (three oscillators at 16 unison, the
  sample, both filters, all nine effects) 15% / 37% / 65%, its slowest block 3.7 ms of 5.8 ms buffered, no
  underrun. About 1.6% of a core a voice plus 7%; 1x oversampling costs a fifth less.
- **In Live**: played about 6.5 minutes in three runs with nine sound changes, 0 late blocks, 0
  underruns; an edited sound returned intact after a restart of Pung.
- **Heard without Live**: `scripts/render-check.sh vivace <empty dir> 3 preset=2` (Sync Lead: peak
  -16.3 dB); all 12 factory sounds pass (peaks -3.4 to -20 dB).

### Vivace on a Move (built 2026-12-08; on a Move through Schwung's custom install and Pung Sync's Instruments page since Pung 0.16.1)

The same instrument and the same sounds on an Ableton Move (a Cortex-A72 at 1.5 GHz, four cores, about a sixth
of a Push's core for this engine), in the module format Schwung loads there. Unchanged, it built for the Move
without a line touched and played only its light sounds: of Lucy Blake's 468 presets most needed more than a
whole core. A light version was not made, on purpose: presets and stacks belong to an instrument, and a second
instrument would have none of them. Instead the one Vivace renders **within the machine's means** (`MEANS` in
`dsp/vivace_plugin.cpp`, chosen by the build: `-DVIVACE_MOVE=ON`, `move/build-vivace.sh`). **Nothing of this
is on in the Push's, the Mac's or the PC's build**; each part is a switch of its own.

Where the time went, measured on the Move with `perf` (it is installed there; `perf record -e cpu-clock -g`
around the test host, `perf script` counted by function: `perf report`'s own percentages were wrong with a
thread filter): no single culprit. Oscillators 20 to 50%, the engine's walk through its processors and its
control-rate work 13 to 35%, modulation sums 10 to 16%, the reverb up to 20%, and an FFT for every oscillator
of every voice on every block 8 to 21%.

- **The engine's own 1x, in blocks of 128** (a Push renders at 2x in blocks of 64). 1x is the quality setting
  the original offers as its lightest; 128 frames is the most the engine takes at once. Half the samples and
  half the blocks, which is what its work is counted in. A state crosses machines untouched: the sound's own
  oversampling is its file's, the machine's limit is applied when it loads (`fit_sound`) and is no edit.
- **A vectorised FFT** (`patches/0001`, `dsp/pffft/`: PFFFT, NEON) in place of JUCE's plain one, which is all
  JUCE has outside a Mac. An inverse transform of 2048 takes a tenth of the time and gives the same wave to
  4e-7 (`dsp/vivace_ffttest.cpp`, run by the build, which stops when it fails).
- **A router runs the processors that are on** (`patches/0002`). Nine of ten processors a sound's routers
  visit are switched off (a bare sound: 1.7 million skipped against 189,000 run in six seconds), and to learn
  that of one the loop waits for two places in memory: an eighth of the engine's time on a Move, on one
  instruction. Each router keeps the list of its processors that are on; a count of every switch anywhere
  tells it to make the list again (73 to 204 times in six seconds of playing), and a block in which a switch
  happens is finished the engine's own way. **Every sample is the same as without it**: `move/check-vivace.sh`
  plays the 12 factory sounds with it and without it and compares the files (asking for the processors ahead
  of time, tried first, gained nothing).
- **The rest.** A silent Vivace still works through its effects and modulation: a quarter of a core on a
  Move, on a battery, for as long as it is loaded. After two seconds with no voice and every sample given to
  the host zero, the engine is left alone until a note, a knob or a sound comes; its clock goes on, so a free
  LFO is where it would have been. Dry sounds rest 3 s after the last voice, long reverb tails within 20 s.
- **Voices held to what fits** (`keep_within`). A sound whose blocks take more than 97% of real time is held
  to two voices fewer (the engine computes voices in pairs: one fewer saves nothing), never under two, for
  that sound until it changes, and gets them back when the sound at its limit shows room for two more. The
  number the player set, the screen and a state keep the player's own; `debug_info` says `held=`.

**Measured on a Move, 2026-12-08** (the owner's, firmware 2.2.0b1, beside its own running program;
`move/measure-vivace.sh`: each sound loaded, three seconds to come in, a chord of four held notes for six
seconds from a realtime thread, the engine's thread at its FIFO 45): of the 468 presets **466 played with no
dropout**, 453 as the sound asks and 15 held to two voices (two of those dropped out on their first chord, one
block and five, before the hold took). The engine's share of one core while a voice sounds: median 39%, 385 sounds under
60%, none over 87%. Five heavy sounds of the first dozen profiled, before and after: more than a core each
(dropouts throughout) to 40 to 47% of a core's time by `perf`. A sound loads in 0.4 s (median) to 2.2 s there (75 to 220 ms on a Push), and
the first block after a load is long (up to 17 ms): measure only after the sound is in.

**A test's exact run: `VIVACE_SYNC=1`.** No render thread: the engine renders inside the host's call, once a
sound was asked for and when it is in, so the same calls give the same samples and two builds can be compared
byte for byte (with the render thread a note falls into whichever block the machine's timing gives it).
Never a player's setting. `scripts/render-check.c` plays from a realtime thread with `RENDER_RT=<priority>`.

**Not done**: it has run under the test host only, never inside Schwung on a Move (its thread asks FIFO 45
inside Move's own process there; Move's audio threads are FIFO 70); nobody has heard it. How it reaches a
Move (Schwung's store is Schwung's; `docs/PUNG-MOVE.md`, "Later: modules") is not decided. The rest and the
kept list would save a Push, a Mac and a PC work too: not switched on there, not measured there.

### What a Move's host is told of: 256 parameters, and one key for the rest (Vivace 0.1.7, 2026-12-13)

**The fault.** The owner, on his Move: "as soon as i use the web interface to change sounds i am getting drop
outs". Schwung's own frame table (`/system/cpu/values` on its manager; `[spi_timing]` in `debug.log` once
`debug_log_on` exists) showed its "Param requests" step taking **47 ms** at every sound change, where a frame is
2.7 ms. Vivace itself took no part of it: a build that times every call of its host's (kept: `slow.log` in the
module's folder names any call over a millisecond, written by the io thread) recorded none. One write at a time,
five seconds apart: nothing written 80 µs; a declared parameter up to the 254th nothing; the 262nd, the 300th, the
440th, `ui_poke`, `load` and a made-up key 47 ms, every time.

**Why.** Schwung's chain host keeps the first 256 parameters a module declares (`MAX_CHAIN_PARAMS`). On a write
whose key is not among them its automation lanes look the key up (`lane_on_set_param`, `find_param_by_key`), and a
miss asks the module for `chain_params` again and parses the answer, at most every 250 ms, **inside the audio
callback** (`chain_mod_refresh_target_param_cache`). Vivace declared 452. The page's sound change wrote `load` and
then `ui_poke` seven times (its "ask again"), each a dropout of the whole device; so did any control of the later
parameters, on the page and on the Move's own later pages. The Remote UI's writes go through a ring of their own
(`shadow_drain_web_param_set`), outside Schwung's "param-slow" warning, which is why its log named no key. And at
load the chain host takes a module's parameters from its **module.json**, not from the module: Vivace's had none,
so the first write after every load parsed as well (found by the check below, not on the Move).

**What holds since** (`dsp/vivace_plugin.cpp`, "what a Move's host is told of"; only where `MEANS.remote`):

- `chain_params` is 256 entries: `preset`, `gain`, the keys that are no parameter (`kMoveControls`: `ui_poke`,
  `ui_set`, `load`, `load_library`, `mod_set`, `mod_amount`, `mod_bipolar`, `mod_clear`, `bank_select`; typed
  `int`, so the chain host smooths none of them), each oscillator's two table keys, and the 239 parameters of
  `kMovePages`. `move/build-vivace.sh` writes the engine's own answer into the Move package's `module.json` (35 KB;
  Schwung reads none over 64 KB) and refuses a list over 256 or without the control keys.
- **The Move's own screen shows 30 pages, not 61** (`ui_hierarchy`: only pages whose every knob is declared): Play,
  Osc 1-3, Sources, Osc Shape and Unison, Filter 1, 2 and Filter 1 +, Env 1-3, LFO 1-4, Chorus, Delay, Reverb,
  Distortion, EQ, Flanger, Phaser, Matrix 1-8, Voice. The others are the page's. (They stalled before, and their
  knobs had no metadata in the host.)
- **`ui_set`** (`"key=value;key=value"`) carries every parameter the host is not told of. The state's `ui_nat` (a
  digit a parameter) tells the page which go by their own key (`remote/assets/app.js`, `viaSet`): those do, so
  that the host's modulation bases and step locks follow them. Where the engine says no `ui_nat` (Pung's own page)
  every parameter is written by its own key, as before.
- `debug_info` carries `cp_asks` (how often the host asked for `chain_params`) and `calls`.

**The check** (`move/check-vivace-keys.sh`, `scripts/chain-keys-check.c`; `PUNG_SCHWUNG_SRC` names a Schwung
checkout of 1.10 or later, never kept here): Schwung's own chain host is built from its source, the Move's build of
Vivace put under it with the chain's lanes switched on (`lanes:enabled`, as the shim sets them: with them off the
host looks nothing up, and the check would pass anything), and every key is written 300 ms apart: all 444
parameters as the page writes them, the page's own keys, the screen's. `cp_asks` must stand still, and a key nobody
declared must move it. **Run it after any change to the page's writes, to `kMoveControls` or `kMovePages`, and for
a new Schwung.**

**Measured on the owner's Move after** (Schwung 1.10.0): the same single writes 80 to 115 µs; twelve sound changes
with the page's own buttons, the "param" step at most 330 µs and the worst frame's work 1.1 ms of the 2.4 ms a
frame has; a fresh load of Vivace into a slot and its first writes 0.7 ms. A key nobody declared still stalls
(19 ms with the shorter list): a new key of the page's goes into `kMoveControls`, never straight to the host.

**Pung's own chain host** (a Push, a Mac, a PC) is an older Schwung's, from before the lanes: a write looks no key
up there, and the same check holds it to that (`scripts/check-chain-host-keys.sh`: Vivace's Push build under
`build/modules/chain/dsp.so`, all 444 parameters by their own key, the page's keys and a made-up one, `cp_asks`
still; green on 2026-12-13). It keeps the same 256 for what it knows of a module; nothing of Pung's goes by that
list (Pung lays a device out by its registry). The page's own test (`tools/remote_test.py`) holds the page's
half: no key written that the engine's `chain_params` does not name, a later control (LFO 6 Sync) sent through
`ui_set` and landed, a known one by its own key.

**Not done**: the Move's own screen has not been seen with the 30 pages; the 5 ms the engine takes to make its
`chain_params` answer the first time it is asked (Schwung 1.10's loader thread, not the callback: the callback's
timing shows none of it).

### Vivace's page in Schwung (built 2026-12-08 with the Move's build; not on a Move yet)

The owner: "please also create a web interface for schwung", "world-class in regard to form and function".
Schwung's manager on a Move shows a module's own page (`web_ui.html` beside `module.json`, its files under
`assets/`) in its Remote UI, `http://move.local:7700/remote-ui`, when the module is in a slot; a page talks to the
engine through the manager's bridge (`schwungRemote`: `setParam`, `onParamChange`; Schwung's `docs/MODULES.md`).
`native/vivace/remote/` is that page; `move/build-vivace.sh` puts it into the build with Pung's two typefaces.

**What the manager gives a page decides the design** (read in its source, `schwung-manager/remote_ui.go`): the
plain fields of the module's `state`, once and a quarter of a second after the last write of a gesture; single keys
when a knob moves on the Move; any file under the module's folder. It answers no question of the page's and never
polls. And Schwung's own parameter path carries 64 KB, its chain host 16 KB of state. So, in the Move's build
(`MEANS.remote`):

- **The state carries every control's value as one field** (`ui`: 444 numbers in `vv::kParams`' order, a
  hundredth exact, 1.7 KB), with `ui_rev`, `ui_file`, `ui_busy`, `ui_held`. A state that is loaded ignores them.
- **What only a load changes is a file of the instance's own** (`remote/live-<pid>-<n>.json`, written by the io
  thread when it changed, removed with the instance): the sound's info and macro names, 17 frames of each
  oscillator's table, the LFO shapes, the routes, the wavetable library, every bank with its sounds. The page
  fetches it when `ui_rev` moves.
- **The Library.** A player's presets reach a Move as files (`<schwung>/presets/vivace/*.json`, Pung Sync), each
  with its whole sound, one to three megabytes: Schwung itself cannot load one. So that folder is a bank of
  Vivace's own, "Library", read by Vivace (`rescan`, `load_preset`): on the Move's own screen as on the page.
  A sound loaded from it is filed under `carried/` once, as a shared preset's is, so the slot's saved state
  finds it again. `load=<bank>:<sound>` is the page's one write a sound; `ui_poke` does nothing and is how a
  page has the manager read the state again while a sound is on its way in (0.4 to 2 s on a Move).
- **The page**: SOUNDS (every bank, one search across all, kept sounds, before and next in the head), then the
  nine sections of the Push's pages, all 444 controls, each page a card: a knob, a switch or a list by the
  control's kind, its value in the synth's own words (`assets/params.js`, generated from `dsp/vivace_params.h`
  by `tools/gen_remote.py`, so page and engine cannot disagree; the build checks it). Pictures from the values:
  each oscillator's table with the frame it plays, a filter's curve where the type has one, the envelopes with
  their curves and times, an LFO's shape where it has a name, the routes with their amounts. The head says when a
  sound is held to fewer voices. A wide screen shows cards side by side, a phone one column; nothing is asked of
  another host (the two typefaces travel with it). It never calls `resubscribe` (the manager would build the
  frame anew: the JE-8086 page's lesson, `../schwung-je8086/docs/REMOTE_UI.md`).
- **One page wherever Vivace runs** (Vivace 0.1.5, the owner: "In all vivace web ux - regardless if Schwung or
  pung"). The same `web_ui.html` ships in the Push's package (the recipe copies `remote/`, with Pung's typefaces that
  `sync-native.sh` puts beside it), so the Mac's and the PC's have it too, and Pung's own page shows it for a Vivace
  device as it shows any module's page (`app.js`, the bridge that answers as Schwung's manager does). The engine's
  switch is split: `MEANS.page` (the page is fed: its fields, the routes' depths, the page's file) is on everywhere;
  `MEANS.remote` (every answer prepared ahead, the host's presets as a "Library" bank) is a Move's alone: on a Pung
  the player's presets are Pung's sound browser's. **The page's fields are never in the state a host saves on a
  Pung**: `ui_dbg` changes at every reading, and Pung tells an edited sound by its state's hash and the network a
  preset by its checksum, so there they are answered as `ui_state` (prepared by the io thread four times a second),
  and Pung's bridge hands a page the fields of `ui_state` beside the state's (`componentValues`, `addPlainFields`;
  any module may answer one). On a Move they stay in the state, the only thing Schwung reads. Two more things the
  bridge does as Schwung's manager does since: **a page's command is never merged with another or reordered** (a
  write of a key the module does not declare in `chain_params`: sent one after the other, `sendInOrder`; a
  parameter's writes are still merged, the newest winning), and **a page may fetch what its engine wrote for it**
  (`remote/*.json` answer any origin, the page being sandboxed; nothing else of a module's folder does:
  `pageDataFile`, `TestOnlyAPagesOwnDataIsOpenToItsSandbox`). Inside Pung the page asks no Pung on 7720 for the
  network: Pung's page has its own browser. Held by `tools/pung_page_test.py` on a Mac (a Pung of its own, a device
  made by core's test host, Pung's page in WebKit: the page's fields beside a clean state, a sound of 58 routes, a
  route beyond slot 16, made, its polarity, moved, two removed in quick succession).
- **The modulation matrix is edited on the page** (Vivace 0.1.5, the owner: "Hold the release and build it first
  properly"). The Matrix tab lists every route of the sound (all 64 slots: the host's controls, and so a Push's
  Matrix pages, reach the first 16, and 37 of the 102 Library sounds on the owner's Move use more), with its source
  and knob as lists that move the route, its depth as a bar, its polarity (UNI, or BI with the depth read "±"), and a
  remove; a row above makes a new one (From, To, Add, at +50% one way; the same route twice and a 65th are refused
  and say why). The engine's side: `mod_set` as Pung's ASSIGN sends it (with `"make": true` a depth of 0 makes
  the route instead of removing it), `mod_clear=<slot>` (whatever the slot holds, wherever it leads),
  `mod_amount=<slot>,<-1..1>` and `mod_bipolar=<slot>,<0|1>`; the depths and polarities come with the state as
  `ui_mod` (`<slot>:<depth>[:1];...`, the edits keep room for it under the chain host's 16 KB), what may start a
  route and where it may lead with the page's file (`mod_sources`, `mod_dests`). **A slot made or emptied is left at
  the synth's defaults** (`init_slot`: a straight curve, power, polarity, stereo and bypass at 0, as the original
  editor does): the engine's own disconnect empties the names alone, so a route made in a slot used before took over
  the old route's curve and switches, on the page and through Pung's ASSIGN alike (found building this).
  Schwung's manager writes a page's values unchanged through a lossless ring (`shmwebring.go`, 256 bytes a value),
  so a route as JSON arrives whole. Held by `tools/remote_test.py` (a sound of all 64 slots refuses a new route; a
  route beyond slot 16 takes its depth; a route made, its depth dragged, its polarity, moved to another knob with
  both, removed, made again in the freed slot at its defaults, the state keeping the routes).
- **No live motion.** The manager does not poll, so nothing of the sounding engine reaches a page: no playhead,
  no level, no modulated value. The pictures follow the controls, not the sound. What would give it: a way for
  a slot's page to pull a small key often (Schwung's tools have one, `rui_poll`), which is Schwung's to offer.

**Held by a test with a real pointer and the real engine, no Move**: `tools/remote_test.py <built module> <a
folder of presets>` is a stand-in for the manager (the same fields, the same quarter second, the module's files)
with the Move's engine behind it in its container (`remote/dev/console.c`), and WebKit pressing the page: the page
builds (59 cards, 428 controls and the routes), a knob dragged is the engine's value, a switch and a list are, a
Library sound loads with what it carries and the head follows, the pictures draw, a phone has nothing sticking
out, no script error. `tools/remote_preview.py` makes a folder to look at with no engine at all.
**In Schwung on the owner's Move, 2026-12-08**: installed on his word, loaded into a slot without a restart, the
page in the manager's frame (Slot 4: the Remote UI opens on Slot 1). Two faults found there and fixed, neither of
which any test before had: **dropouts**, with only 256 frames kept ready while the Move's own audio threads stand
ahead of the engine's (512 on a Move, `MEANS.ahead`); and **clicks at every sound change**: Schwung answers a
module's parameter requests inside the Move's audio callback, one a frame (`shadow_inprocess_handle_param_request`),
and Vivace built `chain_params`, `ui_hierarchy` and `value_lists` when asked (0.3 to 2 ms on a fast machine, several
times that on a Move: the frame overran). In the Move's build those are made once and the state is prepared by the
io thread (`prepare_answers`); every answer is a copy of 3 to 48 us. **A rule for any module on a Move: answer
`get_param` in microseconds, never build an answer when asked.** The owner, after both: "it works". Ruled out on the
way, by measurement: the ring (no underrun counted), Schwung's frame budget (its `/system/cpu` page), realtime
throttling (`rt_time` per core), the transport clock (`render-check` `RENDER_CLOCK=<bpm>`), Schwung's idle gate.
`ui_dbg` in the state says how Vivace runs there, and the page's head shows any dropout.
**Not seen yet**: a second browser beside it, a knob turned on the Move while the page is open.

### Tables and samples stored once (Vivace 0.1.6, built 2026-12-10, released with Pung 0.15.0)

A Vivace sound carries its wavetables and its sample whole, so the same "Basic Shapes" stood in most presets of a
library: on the owner's machines 153 sounds took 138 MB for 56 distinct tables and 80 samples (~61 MB stored once), on
the seeder 468 took 439 MB (~136 MB). Pung now stores them once at rest (`src/soundpieces.go`, the owner's choices of
2026-12-10: whole on the wire, presets and carried sounds and the seeder in one round):

- In a preset of Pung's store (`presets/vivace/*.json`, the sound under `state.sound`) and in a sound Vivace carried
  (`<vivace>/carried/**/*.vital`), a table or sample of 4 KB or more stands as `{"pung_piece":"<sha256>"}`; its bytes,
  exactly as they stood, are in `presets/vivace/.pieces/<sha256>`. A round 45 s after Pung starts and every three
  minutes stores what is whole (a file quiet for 10 s), keeps each file's time, and lets go of a piece no file names an
  hour after. Nothing is written that does not give the file back byte for byte.
- Everything reads a sound whole: Pung's sound store, the network's checksum and items, the first tier's manifest
  (the whole file's checksum and length; the length on disk is `hashEntry.Disk`) and what it sends (`answerFile`), the
  zip export; and Vivace's engine from 0.1.6 (`read_sound_text`, `expand_pieces` in `vivace_plugin.cpp`: read_preset,
  a host preset loaded by path, a state). So the wire, a certified preset's id and an older Pung see what they saw.
- **Only while every Vivace installed reads sounds stored once** (0.1.6 or newer; none installed counts as yes, as on
  the seeder). A Vivace before it: the round makes every file whole again (a Move would otherwise lose its Library).
- Held by `soundpieces_test.go` (byte-for-byte back, the round, the gate, the clean-up, two deployments where the one
  stored once is sent whole and takes the other's later edit) and by ear: a real preset (407,719 bytes, 26,805 stored
  once) rendered through the new engine at the same peak and RMS whole and stored once, Init's without its pieces.
- **On the owner's four machines, 2026-12-10** (Vivace 0.1.6 and the branch's Pung, the libraries backed up first in
  `<data>/vivace-backup-20261210`): the Mac 141 sounds (129 MB -> 56 MB with its pieces), the Push 102 (85 -> 45), the
  Move 130 (107 -> 45), the PC 102 (85 -> 45); every file read back byte for byte against its backup (an independent
  reader); no preset moved between them afterwards and all stayed in step; a stored-once preset asked of the Mac's peer
  port with the PC's certificate came whole under the whole file's checksum, a range of it exactly; the network's
  facts of a stored-once copy the same as of the whole file; a new preset travelled whole, was stored once on all four,
  and an edit on the Mac replaced the stored-once copies everywhere with no copy beside. The engine played a
  stored-once preset at the level of the whole one on the Mac and on the Move (on the Move a render varies by a few
  tenths of a dB from run to run, whole as stored once). The seeder's 468 (a copy, offline): 439 MB -> 136 MB, all
  byte for byte. **Not seen**: Vivace on a PC reading a stored-once file itself (the PC has no carried sound; Pung
  hands it whole sounds), Schwung's own browser on the Move picking a Library preset (the same read, through the
  render check on the Move), the seeder and a 0.14.0 member live.

### A sound change makes no click (Vivace 0.1.4, 2026-12-09)

The owner heard clicks on his Move after changing a sound. Measured with the render check's new `RENDER_SWITCH`
(a chord held while sounds change every 2.5 s, struck anew 300 ms after each; the recording searched for a jump
from sound to exact silence in one sample, a "hard cut"), on the Move beside Schwung with a realtime thread:
the released build cut the sound at 13 of 24 changes, up to 0.23 of full scale; there were three causes, on
every platform:

- **A block of zeros whenever the engine was held** by another thread (a sound going in, a route, a table): the
  render thread wrote silence at once instead of letting the ring play on. Now it writes nothing and tries again;
  a short hold is covered by the ring, a long one runs it dry and the host's call fades out what was there.
- **The load itself**: a sound load kills the engine's voices and resets its effects at once, and the render
  thread rendered the reset engine between the load's steps. Now the io thread hushes first (`hush`: the render
  thread fades the sound out over one block, then writes silence and leaves the engine alone) and the first block
  after the load fades in (`unhush`). Notes played meanwhile wait in the queue.
- **On a Move, the new sound's first notes were slow** (memory touched for the first time) and dropped out (2-3
  underruns in a run of twelve library sounds): the unheard warm-up chord the first sound gets at the start is
  given there to every sound that goes in (`warm`, an eighth of a second; `MEANS.warmLoad`, on for a Move only,
  `VIVACE_WARM` for a measurement). It leaves the engine a little changed (a sound's first seconds measured up to
  3 dB apart), so a Push, a Mac and a PC, whose first blocks never dropped out, do not warm up: there a sound
  starts exactly as it always has.

A gap that begins while the engine is held is meant and no longer counted as a dropout, and the engine's clock goes
on through the frames the host was given as silence (`lostFrames`: a free LFO stands where it would have). Fades are
64 samples. Measured after the fix: no hard cut at any sound change on the Move, the Push and this Mac, no underrun
on the Move; the Push's and the Mac's builds give every factory sound and 40 of Lucy Blake's presets the same RMS
as the released Vivace 0.1.3 (two runs each build). What is left is the load's own silence (0.3-0.7 s on a Move,
75-220 ms on a Push), faded at both ends. **Found on the way**: the Mac's and the PC's pack builds
compiled `build/modsrc/pung-vivace` as they found it, and only the Push's and the Move's builds refreshed it from
`native/vivace`: two builds tested here were the source before the edit. Both pack builds now bring a native
instrument's source up to date first (`scripts/nativesync.py`).

How Vivace 0.1.4 performs, measured 2026-12-09 night with the final builds (a 4-note chord, each sound loaded first):
on the owner's Move beside Schwung, realtime priorities, all 102 of his presets: no dropout, 2 held to fewer voices,
43 % of a core at the median, 84 % at most, loads 0.5 s at the median and 2 s at most; on his Push beside a running
Live, 12 factory sounds and 40 of Lucy Blake's: 12 % of a core at the median, 35 % at most, one underrun in one run
as with 0.1.3; on this Mac (M-series Air): 3.7 % and 8.5 %, none; on the PC, the pack check's factory sound: the
hand-off 0.1 ms on average, 0.85 ms at worst in a block of 2.9.

### Its wavetable library (Vivace 0.1.1, 2026-11-24)

- **187 tables in 14 types** (Basic, Analog, Digital, Drive & Fold, FM, Vocal, Harmonic & Organ, Keys &
  Plucks, Strings & Winds, Bass, Chip & Game, Spectral, Texture, Collection), 2788 frames, 11 MB in the
  package (`wavetables/`). Built with the package (`vivace-export wavetables`, `dsp/vivace_wtbuild.cpp`):
  43 computed (classic morphs, pulse width, hard sync, folds, FM ratios, Peterson-Barney vowel formants,
  drawbars, spectral combs), 144 from the Adventure Kid single cycles (AKWF-FREE, CC0, a dep in
  `native/catalog.json` that `sync-native.sh` trims to its `paths`). Each AKWF cycle is analysed by DFT,
  phase-aligned, rendered band-limited to 2048 samples, deduplicated by its harmonic profile and ordered
  dark to bright by nearest neighbour; a table holds at most 16 frames, spread over the oscillator's 257
  positions as keyframes the engine morphs between in the frequency domain (no cancelling between two
  frames). Format: `vivace_wavetables.h`.
- **Two parameters an oscillator**: `osc_N_wt_class` ("Osc N Table Type": Preset, the 14 types, From
  Presets; a selector, so Live reads the table back at once) and `osc_N_wt` ("Osc N Table", 0..191: an
  int up to 191 steps one a detent in Pung). Preset (0, the default) is the sound's own table: a Set made
  before them loses nothing. They are the module's, not the engine's: no generated page has them; the
  screen file puts an "Osc N Table" page after each "Osc N".
- **From Presets**: every distinct table the sound files carry (the Factory bank's and the user's
  `presets/`, up to 192), named "<table> (<sound>)", read at start and when the banks change. A sound
  made in the original synth keeps its tables (they are in its file); From Presets offers them to any
  other sound.
- **The state names the table**, not its frames: `"tables":[[type, name], ...]`, From Presets as
  `"<table>|<file in the module's folder>|<oscillator>"`. A table that is gone falls back to the
  sound's own, said in the log.
- **Where the sound plays** (`wave_pos`, a `live_keys` of the panel and the oscillators): after each
  block the engine's `osc_N_wave_frame` modulation readouts (mono, plus poly while a voice sounds) as
  0..1 of the table, 2 when the oscillator is off. The screens light that frame in the stack and put a
  teal head on the frame track; a table of one frame has none. Checked on the Push with Glass Pad: the
  head swept 12% to 45% in 4 s with one held note.
- **Its modulation, live** (`live_mod`, UX-GUIDELINES.md, Live pictures, *Modulation*): every control a
  route reaches (up to 64, each once) is tapped when the routes change (`set_taps`, the engine held) and
  read after each block from the engine's mono plus poly readouts, in the knob's units, clamped to its
  range; `{}` while no voice sounds. Checked on the Push, 2026-11-24: Sync Wobble's LFO sweeps the
  filter's response on the panel and the filter page, Sync Lead's envelope bends the warped frame.
- **The tables as they play** (`wave_play`, a `live_keys`): the io thread draws each table's 17 view
  frames through the spectral morph and the warp with the engine's own functions
  (`SynthOscillator::runSpectralMorph`, `adjustPhase`, `getPhaseWindow`, as the synth's editor does in
  `Wavetable3d`), at their values with what modulates them, every 40 ms while anything of it changed. The
  screens draw the whole stack and the 2D frame from it, the raw frame (`wave_view`) faint behind.
- **A readout is stale where nothing modulates.** The engine switches off the modulation processor of a
  control no route reaches, and its readout keeps an old value: read the knob then (`total()`, as the
  editor's `getOutputsTotal` checks `owner->enabled()`). The frame drawn sat still while the frame knob
  turned until this was found (reported by the user, 2026-11-24).
- **Each oscillator's Table page** plays the table and everything that shapes it, each knob under its
  picture: type and table over the lists, frame, spectral and warp over the table, the morph's and the
  warp's modes and the warp's phase over the frame as it plays.
- **Assigning modulation** (`mod_map`, `mod_set`; Pung's ASSIGN screen): 32 sources (the LFOs, envelopes,
  randoms, macros and the performance sources, the most used first), every knob with a modulation readout a
  destination (290). A route's depth or polarity on a route the sound has is its slot's control
  (`modulation_N_amount`, `_bipolar`), set at once; a new or removed route goes to the io thread, which
  connects it with the engine held (`connectModulation`, the first free of the 64 slots). The state keeps the
  routes where they differ from the file's (`"mods": [[slot, source, destination], ...]`; depths and
  polarities are in `edits` already); restoring changes only the slots that differ, so the file's
  modulation curves stay. `mod_map` is about 7 KB: it answers its full length when the buffer is short.
- **Its class is full** (255 of 256 entries, 23 placeholders): the six new parameters took placeholder
  slots (`stablelayout.go`: when appending would pass 256), so nothing else moved.

## Sextant (six-operator FM)

Pung's own FM instrument (`native/sextant`, Apache-2.0): six operators, 32 algorithms, one file, no library. It is
no emulator: it needs nothing from its player and reads their `.syx` banks (32 packed voices or single ones; each
file in `banks/` is a bank).

- **Where it comes from.** The laws of `dsp/sx_core.h` (envelopes, scaling, frequencies, LFO, pitch envelope, the
  algorithm table) are from Google's music-synthesizer-for-android (Apache 2.0, f67d41d), named in
  `licenses/NOTICE.txt`. Nothing of Dexed, of its Schwung port or of any GPL synth is in it, and nothing may enter:
  it is meant for stores the GPL cannot go to. No sound of a cartridge ships; its own are in `dsp/sx_factory.h`.
- **What is its own**: floating point, four times oversampled; eight operator waves; a filter with envelope in every
  voice; unison; chorus, delay, reverb; Brightness, Attack, Decay and Release over any sound.
- **Held against the original** (32 random voices, one per algorithm, the original run at the 49096 Hz it was made
  for): level within 0.10 dB in the middle case, spectra alike to 0.9999. At 44.1 kHz the original's envelopes run
  a tenth slow; Sextant's do not.
- **And with a real bank** (the 32 voices beside Google's source, played in a scratch folder, never shipped; two notes each):
  all 32 read with their names; spectra alike to 1.0000 in the middle case, 0.984 at worst, level within 0.13 dB, with
  both engines starting their operators in step (a voice with key sync off runs free, as on the original, so no two notes of
  it are alike). It found what made-up voices had not: **a transposed voice scaled its operators by the key pressed**, where
  the original's firmware adds the transpose first. `tools/dx7_check.py <built dsp>` holds it.
  Compare with everything below 20 Hz taken out: Google's engine gives out the DC of two drifting operators.
- **What of a DX7 it does not do**: system exclusive over MIDI (banks come as files), writing `.syx`, the performance
  settings (wheel, breath, portamento) of a function dump, the DX7II's additions, four-operator banks.
- **Measured on a Mac**: aliases 98 to 111 dB down (notes 84 to 103), tuning within a cent, 3 to 11 % of one core with eight
  notes held.
- **Its sounds are voiced by measurement**: `tools/voice_sounds.py <built dsp> [--write] [--volumes]` levels them to
  one loudness and moves the modulators to a brightness; `tools/sounds.py` plays each and says what it did. After a
  change to the controls: `tools/probe.py <built dsp>` writes the record its screens are drawn from.
- **Its screen**: an operator is as large as it is set and lights as far as it sounds; the lower buttons are the six
  operators, and one in focus has its eight controls on the encoders and its wave, its share of the harmonics and its
  envelope in place. `partials` is what the harmonics are drawn from: the reader's thread (never the audio's) plays
  eight cycles seven times over, once whole and once without each operator, with the newest voice's levels and phases,
  at most twenty times a second. Held against the rendered sound of all 38 (`preset` by `preset`, effects off): 1.1 dB
  in the middle case; what a fast random LFO moves is further off. The filter is in it, Drive and the effects are not.
- A tap on one of the 32 algorithms picks it: `g.grip`'s `pick`, which a Pung up to 0.19.0 does not know (there a tap only
  selects). Give the module its `min_pung` in `scripts/catalog-policy.json` when it is released.
- `op_live` (six levels, operator 1 first, as their knobs count) and `scope` (96 points of the output) are what the
  screen moves by; `live_mod` says cutoff and brightness where the sound has them.
- `push_ui.js` keeps a copy of the algorithm table and of the level, rate and scaling laws: a change in `sx_core.h`
  is made there too.

## Channels, and MPE (2026-12-27)

A host sends what MPE says of one note (its bend, pressure and slide, CC 74) on a channel of that note's own; the plug-in passes all
sixteen channels on. **An instrument that reads channels says `"default_forward_channel": -2` in its `capabilities`** and gets them as they
come. It must then treat channel 1 as speaking for every note, because a wheel arrives there while notes may be on any channel, also without
MPE. One with an MPE switch of its own makes the channels one while the switch is off, by the rule of `src/mpefold.h` (Vivace holds a copy;
`TestTheFoldIsTheSameEverywhere`).

Every other instrument hears one channel, on which **the newest finger still down leads** (`mpefold.h`, used by `rtloop.c`): its bend is added to
channel 1's, and a new note never takes over another's bend. Values pass as they came: a controller set to 48 semitones bends such an
instrument by its own range, often 2.

Until then nothing of this arrived, and no pitch bend at all: `getMidiControllerAssignment` compared the host's controller with this file's own
`kPitchBend` (1000) in place of the SDK's (129). Upstream's proxy has the same line.
