# The Pung Rack

Pung as an instrument of its own on a computer: a MIDI keyboard in, sound out, no DAW in between.
**Built**: on a Mac on 2026-11-30 (released with Pung 0.8.0), and on a PC with Pung 0.10.0 ("On Windows",
below, and `docs/PUNG-WINDOWS.md`). What follows began as a design (2026-11-29), written before anything was
built; "What was built, and where it is" and the sections after it say what was built and measured.

## The ambition

> "A standalone rack for Pung on macOS that is world class and includes all the relevant bells and
> whistles. It can be optionally installed with the Pung macOS installer. The ambition is that it can be
> used by any MIDI device connected to macOS. It should support unlimited instrument chains where each
> chain is assigned a MIDI channel." (the owner, 2026-11-29)
>
> "Keep the rack design open in a way that we can offer it also as a VST in Ableton later on."
>
> "It should also come with a built-in piano keyboard that is visible on demand."
>
> "Whatever you design, I expect you to create a world-class UX experience, in regard to form and
> function. This is a design imperative."

So: plug a keyboard into a Mac, open Pung, play. No Live, no plugin, no Push. And the same rack, later,
as one plugin inside a DAW.

## Where the rack lives, and what is actually missing (the owner asked)

The owner asked whether the rack belongs in the web interface, or whether the web interface covers it
already. The answer has two halves, and they fall differently.

- **The interface is not missing.** Pung's own page already lists devices, opens each one's panel in a
  window (`winview.go`: the Push's screens with a pointer), browses sounds, installs modules and holds
  the settings. The rack needs **one more section on that page**, not a program of its own. No second
  interface, no native window, no menu bar app.
- **The engine is missing.** Nothing today makes a Mac produce sound unless Live asks for it. The plugin
  is the only thing that ever calls a device's `Process`. There is no audio output, no MIDI input, no
  mixer, no transport of Pung's own on a Mac. That is the work.

**So the Pung Rack is an engine, and a section in the page that is already there.** That also keeps the
VST path clean: a plugin later brings its own blocks and MIDI to the same engine, and shows the same page
in its window.

## What it is, in Live's words (the owner asked)

> "In Ableton a track contains an instrument chain, correct? And the instrument chain can contain
> multiple Pung devices, or am I mistaken?" (the owner, 2026-11-29)

Not mistaken. In Live a track has a **device chain**: MIDI effects, then one instrument, then audio
effects, and each of those may be a Pung device — Pung Arp → Pung Braids → Pung CloudSeed is three Pung
devices on one track. Live's **Instrument Rack** goes one level up: it holds several **chains**, each with
its own devices and its own **key zone** and **velocity zone**.

**The Pung Rack is that Instrument Rack, with Pung's own modules and a MIDI channel per chain.** The words
are Live's, deliberately:

| Live | The Pung Rack |
|---|---|
| An Instrument Rack on a track | The rack: everything the page shows |
| A chain in it, with its key and velocity zones | A chain: a MIDI source and channel, a key zone, a velocity zone |
| The devices in that chain | The Pung devices in that chain: MIDI effects, an instrument, audio effects |
| The rack's chain mixer (volume, pan, mute, solo) | The same, on every chain's row |
| The track's output | The master chain, then the audio device |

So a chain **does** hold several Pung devices; that is what the three zones in the open row are. My first
draft called them by the chain host's names, which is where the confusion came from.

**How the engine holds them is still open**, and does not change any of the above:

- **One chain-host instance per chain**, holding its modules (the host does that natively, 8 MIDI effects,
  one instrument, 8 audio effects, with `fx:insert/move`). Fewer threads, fewer locks, one state string a
  chain. Pung has never used those verbs in anger, though Move does.
- **One instance per device**, chained by the rack (each is exactly a Pung device as Live knows it, and
  `sb_render(slot, out, in, frames)` already takes an input). Every path is one Pung uses today, and a
  chain maps one-to-one onto a Live track's devices. More instances, and the rack passes audio and MIDI
  from one to the next.

**I lean to the second** for the first version: it is the same device Pung ships, so a chain carries into
Live and back without a conversion, and nothing rests on code Pung has not exercised. I will measure what
a chain of three devices costs against one instance holding three modules before fixing it.

## What it rests on (in the code today)

- **A chain is a slot** (`slots.go`, `bridge.h`): one instance of the chain host, which holds up to 8 MIDI
  effects, one instrument and 8 audio effects, with its own parameters, state and sounds. A chain is what
  a Pung device in Live already is.
- **A slot renders on a realtime thread of its own** (`rtloop.c`, FIFO 70 on a Push, a time-constraint
  thread on a Mac). The plugin's `Process` wakes it and waits at most half a block. **Several chains
  render in parallel, each on its own thread.** The rack mixes what they give.
- **Modules render 128 frames at 44.1 kHz, always.** Any other rate goes through `ratebridge.c`
  (a windowed sinc, 32 points, a known latency). A rack at 48 kHz costs 16 module frames of delay.
- **`SB_MAX_SLOTS` is 64** (`bridge.h`): 64 chains at once, Pung's own constant, not the chain host's.
- **The governor** measures what every chain costs and rests what is silent (`governor.go`, `govrest.go`).
  A Mac has no emulator limit (`deployment.go`).
- **A device's window is a Push of its own** (`winview.go`, `web/window.js`), with its sounds in it since
  0.7.1. A chain's editor already exists, in a browser and in a plugin window.
- **Pung keeps states, sounds and modules** per device and writes them back (`kept-states.json`,
  `sounds_device.go`). A rack's patch is of the same shape as a Set's stack (`setstack.go`).

## The shape: one engine, three drivers

```
          ┌──────────────── the rack engine (new, Pung's own) ───────────────┐
          │  chains 1..N: MIDI filter → chain host instance → strip → mix    │
          │  master chain, transport, patch, metering                        │
          └───────▲───────────────────────────────────────────▲──────────────┘
                  │ blocks, MIDI, transport                   │ blocks, MIDI, transport
    ┌─────────────┴──────────────┐              ┌─────────────┴──────────────────┐
    │ the standalone driver      │              │ Pung Rack.vst3 (later)         │
    │ CoreAudio out/in, CoreMIDI │              │ one instance = one rack in Live│
    │ its own tempo              │              │ the host's blocks and tempo    │
    └────────────────────────────┘              └────────────────────────────────┘
```

A third driver already exists in all but name: **Pung.vst3**, one plugin per module, which is a rack of
one chain without a mixer. It stays as it is.

**The rule that keeps the VST open**: the engine never speaks to CoreAudio, CoreMIDI or a window. It is
given, each block: how many frames, at what rate, the MIDI that arrived with their offsets, the transport,
and where to write the stereo output. Everything else it owns. A driver is 300 lines; the engine is the
project.

## A chain

| What | Why |
|---|---|
| **MIDI effects before, an instrument, audio effects after** | A chain, not a slot for one module |
| **MIDI in**: a source (any, or one named device), a channel (any, or 1–16) | The owner's ask: a channel per chain |
| **Key range and velocity range** | Splits and layers: the reason unlimited chains means anything |
| **Transpose, octave, pitch-bend range, sustain** | Playing from a keyboard that does not have them |
| **Volume, pan, mute, solo, a meter** | A mixer strip |
| **Output: the master, or an output pair of the interface** | A rack into a mixing desk |
| **Its sound**, its state, its own window | What a Pung device already has |

### How a chain is built (the owner asked: "how do we allow MIDI fx and audio fx in a chain?")

**The engine already does it; nothing in Pung shows it yet.** One chain-host instance holds **up to 8 MIDI
effects, one instrument and up to 8 audio effects** (`MAX_MIDI_FX`, `MAX_AUDIO_FX`: `docs/DESIGN.md`), and
the shape is changed while it plays by verbs the slot already passes through (`slots.go`):
`midi_fx:insert`, `midi_fx:remove`, `midi_fx:move`, `fx:insert`, `fx:remove`, `fx:move` — a permutation,
not a reload, so a chain keeps playing while it is rebuilt. A Pung device in Live exposes one instrument
and one MIDI generator of that; the rack exposes the whole chain.

In the page a chain is drawn as the signal travels it, down a line, in three named zones in Pung's own
colours (MIDI violet, instrument orange, audio effect green):

```
┌ MIDI EFFECTS · BEFORE    [⠿ Euclidrum ◉ ✕] [⠿ Chord ◉ ✕] [+ MIDI effect]
├ INSTRUMENT               [⠿ Surge XT ◉ ✕]
└ AUDIO EFFECTS · AFTER    [⠿ CloudSeed ◉ ✕] [⠿ Magneto ◉ ✕] [+ audio effect]
```

- **A chip is one module.** Its name opens its own panel (the window Pung already draws); the circle
  switches it off and keeps it in the chain (`bypass`); the cross takes it out; the handle drags it along
  its zone, which is `fx:move`.
- **"+" is offered in each zone and nowhere else**, and the picker it opens lists only what may stand
  there, from the installed modules. A zone that is full says so rather than offering a ninth.
- **The instrument may be empty**: then it is an effect chain, and what it works on is the rack's audio
  input (a guitar, a line in).
- **The collapsed row says what a chain is made of without words**: one small square per module, in the
  zone's colour, beside the chain's name.
- **The master is a chain too** (audio effects only), drawn the same way.

Because a rack chain and a Pung device in Live are the same chain, a chain carries into a Set and back,
which is what makes the patch and the later plugin worth anything.

**Unlimited** in the interface sense: as many as the machine can play. Today the engine is bounded at 64
chains by one constant, and in practice by the processor. Two chains on one MIDI channel is a layer, two
with different key ranges is a split: channels are not the limit, so "unlimited" and "a channel per chain"
do not fight.

## Pung's own keyboard

A keyboard built into the page, shown on demand (a press, or **K**), docked under the rack so nothing
above it moves. It makes the rack playable with nothing plugged in: on the Mac's own screen, on a tablet
on the home network, on a phone.

- **Three octaves**, moved by its two buttons or by **Z** and **X**; the range is written between them.
- **Played** with the pointer (a drag slides from key to key, as a finger does), with a touch screen, or
  with the computer's keys in the mapping every DAW uses (A W S E D …).
- **Velocity** on a slider, and **Hold** for a chord that stays while both hands are elsewhere.
- **It is a MIDI source like any other**, named "Pung's keyboard": a chain that listens to "any" hears it,
  and a chain can be set to hear only it. So it is also how a chain is auditioned while another plays.
- **What arrives from a real keyboard lights up on it too** (in the live colour, not the played colour),
  so it doubles as the answer to "is my keyboard reaching this chain?".

## MIDI

- **Every source CoreMIDI offers**, kept by name, so a keyboard that is unplugged and plugged back in is
  the same source. New sources appear while Pung runs.
- A chain takes a source and a channel, or "any".
- **MIDI learn** on any control of any chain, and on the mixer: turn a knob on the keyboard, it is bound.
  Pung's own modulation (LFO A/B, wheel, pressure) is already there and stays.
- **Clock**: internal tempo, or MIDI clock from a source, or sent out. Sequencers and arpeggiators in the
  pack need it (`transport` in `slots.go` has the clock already).
- **A panic**: all notes off, everywhere, one press: every instrument and MIDI effect is told by itself (`hush`, `rack_rt.c`), so a
  note an arpeggiator left in one ends too.
- **What a note's source is** (`rack_rt.h`): a number for a MIDI input; `RACK_SRC_HOST` for what a host or an app hands over, whose
  channel counts; `RACK_SRC_OWN` for Pung's own keyboard, which is on no channel. Until 2026-12-29 a host's notes came as Pung's
  own, so on an iPad every chain heard every channel (the owner, in AUM; `TestAHostsNotesKeepTheirChannel`, and the test host).
- **A key ends as it was struck**, whatever its chain's channel, source or transpose were set to meanwhile (`TestAKeyEndsAsItWasStruck`). The keys that are down go with their chain when
  chains are taken out or moved (`follow_chains`, `TestHeldKeysGoWithTheirChain`): they were kept by its place in the rack.
- **A fader is heard while it moves**, on the page and on an iPad: the newest value thirty times a second at most, each move of the hand
  with a number of its own (`drag`), so it is one step of undo however long the hand rests. The engine lets every level, pan, mute and
  the master glide to where they are put (`glide_to`, 5 ms; `TestALevelMovesWithoutAStep`).

## Audio

- **Output**: any CoreAudio device, its own rate and buffer, chosen on the page and remembered. Default:
  the Mac's current output.
- **Input**: one stereo input pair, for effect chains (a guitar through CloudSeed). The modules that take
  the line input exist (`Smack In`, `Work In`); on a Mac they have nothing to take today.
- **Rate**: whatever the device runs at; `ratebridge.c` already does the conversion and knows its latency.
- **Mix**: chains are summed, then the master chain (up to 8 audio effects), then a limiter and the
  master volume. The sum is float; nothing clips before the limiter.
- **Record** the master to a WAV while playing, and keep the last minutes in a ring so a take that was not
  armed can still be saved.

## What the player sees

A **Rack** section in Pung's own page, beside Live, Instruments, Presets, Stacks and Setup, as tall as the window. Its bar
holds the rack's name, three views of it, what it plays through in a line (output, MIDI in, tempo, load: each a press to its
settings), the switch, Pung's keyboard, Panic and Save. **The same place for everything as on an iPad** (the owner,
2026-12-22, chosen from a mockup, `site/docs/panel-strip/rack-computer.html`, over today's page with a band that grows;
the band at the foot, "the dock", was the page from 2026-11-30 to then):

- **Chain**: the chains at the side, each with what it is made of, its level, M and S, the master last with its record
  button; the list folds to names. Beside it the chain chosen: its name and how it is played (Channel & keys opens source,
  channel, key zone, velocity, transpose, name and the way to remove it), its path from the MIDI FX through the Sound to
  the Audio FX with a + at each end, the panel of the device chosen, and its volume and pan.
- **Rack**: every chain in a row: what it listens to, the keys it answers drawn as a keyboard, its level, K (Pung's keyboard
  plays this chain alone), M and S; the master, and what was recorded. A press on a row opens its chain.
- **Keys**: every chain's zone, one keyboard under the other; its ends are dragged to a key, or walked with the arrows.

**A device's panel is the page of strips** (`web/strips.js`, `PungStrips.mount`): the instrument's compartments the player
chose, one under the other, added and hidden there, with its sounds in their place (Panel | Sounds; Enter in a strip opens
them, Escape or Enter in them closes them). It is the page an iPad shows and the window "Own window" opens
(`strips.html`); there is no second drawing of an instrument. It is mounted once for a device and left alone while
anything else on the page changes: every part of the page is drawn again only when it says something else (`put`), so a
press never loses the button it began on. Light and dark follow the page's own choice, and whether faceplates are light on
a light page is chosen beside it (Appearance).

**Pung's keyboard** plays the chain shown in the Chain view and the rack by its zones in the others, as on an iPad; or, by a
row's K, that chain alone.

**The keys walk it**: up and down along the chains (the master is the last), left and right along the path, Enter into the
panel, Escape back out. While the panel has the focus the arrows are the instrument's own.

**It is held by** `macos/rack-check.sh <a scratch Pung>`: the whole of it played by a hand in this Mac's own WebKit, the
engine of Pung.app, at three widths, dark and light, every press where the thing is seen.

**The rules of Pung's pages hold** (`docs/UX-GUIDELINES.md`): nothing moves unless something sounds; the
same in light and dark; it works on a phone on the home network; nothing is loaded from another host.

**The design imperative** (the owner, 2026-11-29: "world class, in regard to form and function"). What
that means here, in the order it was decided in the mockup:

- **A player sees in one glance whether it is working.** The four facts in the bar (output, MIDI in,
  tempo, load) and, on every chain, a dot that flashes with the MIDI arriving and a meter that moves with
  what it makes. "Why do I hear nothing" is answered by looking, not by hunting.
- **A split is seen, not read.** Every chain's key range is drawn as the keyboard it is, so two chains
  sharing a channel show their split at a glance; the note being played lights up in it.
- **One row, one chain.** A list stays readable at three chains and at thirty because every chain is a line of its own,
  always; what it is made of (MIDI effects → instrument → audio effects) stands under its name, in Pung's own
  colours for the three kinds.
- **What is played with the hands looks like it**: volume and pan are faders, not fields.
- **Nothing new to learn.** It is Pung's page, its bar, its type, its colours, light and dark; and an
  instrument is edited in the panel that already exists, whether it is in the rack or in a window.

### A silent device is not asked for sound

A chain that is silent used to cost what it costs playing: an instrument from another source computes silence at about 1.5 %
of a core, a reverb more. An instrument that has been silent for ten seconds, and an effect that has had silence in and out
for twenty (in a chain or on the master), is not rendered but for one block every half second; a key, a sound coming in or a
turned control wakes it in the same block (`rack_rt.c`, `rackrests.go`). Only what was checked rests: `scripts/rest-check.c`
(instruments) and `scripts/fx-rest-check.c` with its `.py` (effects) play a chord, let it rest exactly so, and compare the
next chord with one that never rested; 49 instruments and 28 effects are the same. What keeps the sound to play it again (a
looper, a granulator, a freeze) never rests: silence has to go through it. `TestTheRackRestsASilentEffect` holds the rule with
real modules (the second chord differs from a rack that never rests by 79 dB less than its own level).

### The rest: a quiet rack gives its audio device back (0.13.2)

A rack that was on kept its audio device running for good, playing silence; macOS then held the Mac awake, and
with some devices its screen too (the owner's Mac Mini, 2026-12-09: "it doesn't automatically turn the screen off
since we installed pung"; its power log showed coreaudiod holding "prevent display sleep" for 732 hours). Marking
the process inaudible to CoreAudio (`kAudioHardwarePropertyProcessIsAudible`) was tried and holds nothing back.

So (`rack.go`, "the rest"): after three minutes with no note, controller or bend played, no voice sounding and no
recording, the device is given back (`audioStop`; chains, sounds and MIDI stay) and the page says "resting · wakes
on the next note". What a player plays wakes it: a note from a MIDI device or Pung's own keyboard waits in the ring
and is played the moment the device runs again. Clock and active sensing are not counted as playing
(`rack_midi_played`, apart from `rack_midi_seen`) and are not kept in the ring while it rests (`rack_rt_resting`),
or hours of clock would fill it and the waking note would be dropped. `PUNG_RACK_REST_S` shortens the three minutes
for a test.

Seen on this Mac with a Pung of the test's own (rest after 6 s, the output muted): the device given back and
coreaudiod's assertion gone with it; a note from Pung's keyboard woke it in 25 ms and was recorded; 55 s of MIDI
clock into the IAC bus (2640 messages, more than the ring's 2048) woke nothing, and the note after them woke it in
26 ms and sounded from the first meter reading. **Found on the way, and fixed the same night**: a virtual
MIDI source another program made after Pung started was not seen by the rack at all (`rack_midi_rescan` found a USB
keyboard plugged in later, not that). CoreMIDI tells a client that the setup changed on the run loop it was made on,
and Pung's had none: the client lives on a thread of its own now that runs one (`midi_main`, "pung-midi"), and the
list is scanned under a lock, from there and from a page asking. Seen: a source made by another program 3 s earlier
listed and listened to, and its note woke a resting rack in 27 ms.

## What is saved: a rack is a stack (built 2026-11-30, the owner asked)

**A rack is saved and opened as a stack**, the owner's own word on the matter being the one that
settles its shape: *"a stack is one per project, and nothing in the stack's own design may be Live's
alone"* (CLAUDE.md, Words). A rack is a second kind of project, so there is one format and one reader
for both:

| | A Live Set | A rack |
|---|---|---|
| `pung_stack` | 2 | 2 |
| `host.kind` | `live` | `rack` |
| Where each device sits | `live`: the track and the device's path on it | `rack`: the chain and its place in it (`-1`: the master) |
| The host's own arrangement | the Set's, which Pung never writes | `rack`: the chains with their MIDI, zones, transpose and strip, the master's gain and limiter, the tempo |
| Each device | `patch`: its modules, their states, its sound, what it needs | the same |

- **A stack is what is played, not what it is played on.** The audio device, its block size and whether
  the rack is playing are this deployment's own and are not in the file (`TestRackStackCarriesNoMachine`).
- `GET /api/rack/stack` hands the rack over as one; `POST /api/rack/stack` makes the rack become one.
  The racks kept here are `<data>/racks/<name>.json`: `GET/POST /api/rack/saved`,
  `POST /api/rack/saved/{name}/open`, `GET /api/rack/saved/{name}` (the file itself, to carry away),
  `GET …/check` (what this deployment lacks to play it, `setStackCheck`), `DELETE`, and
  `POST /api/rack/clear` for an empty one. `src/rackstack.go`.
- **A name is a name, never a path** (`rackFileName`), and a rack that is opened gets new chain and
  device ids: nothing of the file's numbering survives into the running rack.
- **What does not fit is named, not dropped**: a hand-edited file with two instruments in one chain
  comes back with the first, and the answer lists what was left out (`Left`) and which modules are not
  installed here (`Missing`).
- On the page the rack's name is the first of the facts, and its panel is the library: Save, New rack,
  and every kept rack with what it holds, when it was saved, Open, the file, and delete.
- **Pung also keeps the rack as it goes** (`rack.json`), as it keeps devices' states: that is the one
  rack being played, so an unexpected stop loses nothing but the last seconds. The kept racks are the
  player's own, saved on purpose.
- Still to come: **snapshots** inside a rack (the mixer and the sounds as they stood, recalled while
  playing), and carrying a rack into Live as a Set's stack and back (the format is ready for it; what
  places devices on tracks is not written).

**Two faults this found, both older than the rack** (2026-11-30, both fixed, both proven by ear):

- **A saved chain lost its MIDI effect.** The chain host named each effect in a saved chain by the first
  `"type"` inside its element, and a module's own state travels in that same element: the Chord Track's
  `"type":"major"` was read as the module's name, `major` was dlopened, failed, and the chain came back
  without its Chord Track - silently, the notes passing straight through. It was never the rack's: every
  host that reloads a saved chain had it, Live included ("the MIDI generator gone", 2026-11-28, was most
  likely this). Fixed in Pung's build of the chain host
  (`scripts/patches/chain-host-an-effects-own-type.patch`), held by
  `TestASavedChainKeepsAnEffectWhoseStateNamesAType`, which fails against a host built without it.
  Proven: Chord Track -> Braids, one C3 played in, the master recorded. Before: C3 alone. After: C3, E3, G3.
- **A MIDI generator's patch named Pung's own MIDI sink as its instrument.** `midi-sink` is how such a
  device's notes leave it (`sinkMIDI`), not a module the player chose; in a stack it became the stack's
  lead, so no class could play that stack and the generator's own settings were dropped. Left out of a
  patch now (`stackFromState`), with `TestAMidiGeneratorsPatchIsItsOwnModule`. Proven on the running
  rack: a Chord Track set to min7/open, saved, changed to major/close, opened again - min7/open.

## Installing it

The Pung Installer's "This Mac" gets one more question: **"Also play Pung without a DAW?"** On yes, the
rack is switched on in the settings and starts with Pung. The plugin for Live is unaffected: both can be
there, and the rack takes an audio device only while it is on.

There is **one thing to decide** that no design can hide: while the rack holds the audio device, Live may
not have it (macOS shares most devices, but not all, and never an exclusive one). The rack therefore has
a switch on its page and an "off while Live runs" setting.

## The order of the work

1. **The engine's spine**: a rack object, chains made and removed, the block call, the mixer, the master.
   Driven by a test driver (a file in, a file out) with no audio hardware at all.
2. **The standalone driver**: CoreAudio out, CoreMIDI in, the transport. Sound from a keyboard.
3. **The page**: the Rack section, the chains, the mixer, the audio and MIDI settings.
4. **The bells**: splits and layers, MIDI learn, the master chain, recording, snapshots, audio input.
5. **The patch**: save, recall, carry.
6. **Later, not now**: `Pung Rack.vst3`, one instance a rack, the same engine and the same page in its
   window.

## What was built, and where it is (2026-11-30)

Everything above but the Pung Rack VST3 is built and runs on this Mac. The files:

| What | Where |
|---|---|
| The block: the plan, the chains, the mixer, the master, the limiter, the recording ring | `src/rack_rt.c`, `src/rack_rt.h` (C, the audio thread never enters Go) |
| Go's side of it | `src/rack_rt.go` |
| CoreAudio out and CoreMIDI in | `src/rackaudio_darwin.c`, `src/rack_audio_darwin.go`; `src/rack_audio_other.go` where there is no such device (a Push) |
| What the rack is: chains, devices, what is saved | `src/rack.go` |
| A device of the rack's (a Pung device in a slot of its own) | `src/rackdev.go` |
| What the page asks | `src/rackweb.go` |
| A rack saved and opened as a stack, and the racks kept here | `src/rackstack.go` |
| Recording what it plays, as a WAV | `src/rackrec.go` |
| The page, the keyboard | `src/web/rack.js`, the Rack section in `src/web/index.html`, the styles at the end of `src/web/app.css` |
| The tests | `src/rack_test.go` (13), `src/rackstack_test.go` (10), `src/chainload_test.go` (1, against the chain host) |

**A device of the rack's is a Pung device.** It is made the same way Live's are (`newRackDevice`), so its
panel is the window Pung already draws (`window.html?n=<slot>`), its sounds are in that window (0.7.1),
Pung's own modulation works on it, and `/api/devices/{n}/param` edits it. The provider keeps the two
apart (`p.rackDevs`), so the Devices page stays what it says it is: what Live has.

**What moves and what does not.** The page reads the whole rack only when it changes (a counter,
`gen`), and `GET /api/rack/moving` - meters, the keys each chain holds, the load, 300 bytes - often
while something sounds and twice a second when nothing does.

## What was measured (this Mac, MacBook Air, 2026-11-30)

Through the built-in speakers at 44100 Hz, with the output muted. "Load" is the share of a block's time;
"worst" the longest block since the last reading.

| | load | worst block | late |
|---|---|---|---|
| 10 chains, 40 voices, 512 frames | 15.3 % | 1991 µs | 0 |
| 2 chains, 8 voices, 512 frames | 7.0 % | 842 µs | 0 |
| the same at 256 frames (9.0 ms out) | 1.9 % | 119 µs | 0 |
| the same at 128 frames (6.1 ms out) | 1.9 % | 65 µs | 0 |
| the same at 64 frames (4.6 ms out) | 2.9 % | 90 µs | 0 |

**A smaller block is both quicker and cheaper here**, which is not what one expects: at 512 frames a
frame costs five times what it costs at 256 (1.52 µs against 0.285 µs). The likely reason is the
scheduler - a long burst eighty-eight times a second is served differently from a short one three
hundred and fifty times a second on Apple silicon - but it is not proven. What follows from it is in the
code: **the rack asks a new device for 256 frames** rather than taking the 512 the speakers offer
(`newRack`), and a device that will not have 256 keeps its own.

Sound was proved by recording the master, not by a meter: a C major triad through Braids reads back from
the WAV as C4, E4, G4 with their octaves; one C3 through the Chord Track MIDI effect comes back as
C3-E3-G3, which is the MIDI effect's notes reaching the instrument; an audio effect in the chain shows
in the recording as a tail and a left-right difference. Mute, solo, volume and pan were checked against
the master's meter, which is post-mix: muting a chain drops the master to exactly the other chain's
level, and -12 dB on a chain reading 0.083 gives 0.021 (0.083 x 0.251).

### A rack device's pictures stood still (found and fixed 2026-11-30)

The owner opened Vivace's window from the rack and saw "no animation at all"; moving pictures elsewhere
looked laggy. Pung's live pictures - the envelopes, the filter's spectrum, an LFO's playhead, the note
dots, the meter - are drawn from two facts kept per slot (`livestate.go`): the notes a module was given
and the samples it made. In Live the device's own pump takes those from `rtloop.c` 500 times a second.
**A rack device has no pump**: its blocks are `rack_rt.c`'s, and nothing took them up, so the live state
of a rack device was empty while it played. Measured on the real rack, one chain holding Vivace, three
notes played:

| | before | after |
|---|---|---|
| frames saying the sound moves | 0 of 13 | 114 of 119 |
| loudest the device reported | -120 dB (silence) | -7.6 dB |
| keys held at once | 0 | 3 |
| voices seen | 0 | 3 |
| the window's frames a second, a note held | 2.5 (its resting rate) | 31.5 |

That resting rate is the whole of the "lag": with nothing moving, the view draws only when a value
changes (`surface.go`, `frames`), which is right - there was simply never anything moving to see.

`rack_rt.c` now records, for a device **somebody is looking at**, the MIDI it was given and the samples
it made, in rings of its own; `rackwatch.go` takes them up every 2 ms, as the Push's pump does, and makes
them the slot's live state (and Pung's Wheel and Pressure sources with them). "Looking" is the live
session (`livehub.go`), which runs exactly while a window or a page watches and stops when the last of
them goes - so a rack of a hundred devices copies nothing for the ones nobody sees, and at most
`RACK_WATCH` (8) are recorded at once. `rackwatch_test.go` holds the table and the rule; the numbers
above are the proof of the rest, which needs a module making sound.

## What I do not know yet, and will measure before building on it

- ~~**CoreAudio from Go.**~~ Done and proved: the callback is C and calls `rack_rt_render` alone.
- ~~**How many chains a Mac plays.**~~ Measured above; ten chains of forty voices is 15 % of a block at
  512 frames and no late block. No limit is imposed on a Mac (`src/deployment.go`), and the page shows
  the load so the player sees the cost.
- ~~**Whether the rack and Live can hold the same audio device.**~~ They can: measured 2026-11-30 on
  this Mac, the rack and Live both on the built-in speakers at the same time, both heard.
- **Latency end to end**: a key pressed to the sound heard. The block's own part is known (4.6 ms at 64
  frames, 6.1 at 128, 9.0 at 256, 14.8 at 512, as the device reports it); what a USB keyboard and
  CoreMIDI add was not measured - there was no keyboard to press here.
- ~~**A MIDI keyboard of real hardware.**~~ Played by the owner on 2026-11-30: an Arturia MiniLab 3,
  146 notes counted on its source. It found the fault that a keyboard plugged in AFTER Pung started was
  not in the list at all: CoreMIDI tells a process its list changed only on a thread running a
  CFRunLoop, and Pung has none, so the list is asked of CoreMIDI afresh each time it is read
  (`rack_midi_rescan`). **Still not measured: the latency a USB keyboard and CoreMIDI add**, which is
  the other half of the line above.
- **An audio interface of its own** (not the built-in speakers): untried, and it is where a block size
  really matters.

## What a driver that does not answer taught us (2026-11-29)

BlackHole 2ch would not open: `AudioUnitSetProperty` stopped inside coreaudiod's
`_TellServerAboutStreamUsage` and never came back, for an hour. It was not the driver. **macOS asks for
the microphone before a process may open a device that also records** - a loopback driver, an interface,
a webcam - and a Pung started by its launch agent has nowhere to show that question. The moment the
owner answered it, the same device opened in 0.1 s.

Two things came of it, and both are in the code:

- opening a device happens **under a watch** (`audioStartWatched`, five seconds), and the message names
  the microphone question instead of blocking Pung's API;
- the attempt that did not answer is **given up on** (`rack_audio_abandon`): it carries a number, and
  one that comes back to find the number changed drops its own unit and touches nothing shared. So a
  stuck driver costs one leaked thread and nothing else. Measured afterwards: BlackHole, the speakers,
  BlackHole, the speakers - 0.1 s, 0.0, 0.0, 0.0.

## On Windows (built 2026-12-04)

The engine is the Mac's (`rack.go`, `rack_rt.c`, `rackdev.go`, unchanged); the driver is Windows' own,
`src/rackaudio_windows.c` behind the same calls (`rackaudio_windows.h`, `rack_audio_windows.go`). No library
beyond Windows' (`ole32`, `avrt`, `winmm`; `windows/build.sh` refuses any other import).

- **Sound: WASAPI in shared mode**, never exclusive: Live, a browser and the rack play through one device at
  once, as on a Mac. One thread per session opens the device itself, says it is ready, and lives on the
  device's event. Where the device mixes in 32-bit float, `IAudioClient3` gives the shortest period the
  driver offers; anywhere else the rack asks for float stereo with `AUTOCONVERTPCM` and Windows converts. The
  thread runs under MMCSS "Pro Audio" (`AvSetMmThreadCharacteristics`), and renders in the engine's own
  slices (512 frames at most) whatever the device asks for. A device's number is FNV-1a of its endpoint id,
  Windows' own name for it, so a rack plays through the same interface after a restart.
- **A device that goes away** (unplugged, its driver restarted) ends the session with `AUDCLNT_E_DEVICE_INVALIDATED`;
  the rack says so on its page ("the audio device went away ...") and tries again every second until it is
  back (`watchAudio`, `keepTrying` in `rack.go`). The watch from the Mac stays: an open that does not come
  back in five seconds is given up on by its number.
- **MIDI: WinMM's input** (every Windows has it, every class-compliant keyboard is there). A source is known by
  its name and, for two of one name, by which of them it is; the list is read again whenever it is asked for,
  so a keyboard plugged in later is opened then. **Windows lets one program have a MIDI input**: a keyboard
  Live holds is listed as "(in use by another program)" and opened the moment Live lets go; one unplugged
  says "(away)" and comes back by itself. (Windows MIDI Services, which shares inputs, is Windows 11's newest
  and not on most machines yet: the next step, not this one.)
- **The installer's "This PC"** asks "Play without a DAW too" as "This Mac" does, and leaves `rack-on` in
  Pung's data folder (`installer/rack_windows_test.go`).
- **The Pung app is the door, as Pung.app is on a Mac** (`windows/app/main.cpp`; `docs/PUNG-WINDOWS.md`,
  "The Pung app"): one C++ file, WebView2 on `/#rack`, the Mac's menus in the Mac's words and order (File
  holds Settings and Exit, Ctrl stands for Command: Windows' habits, not a second design), the settings sheet
  (output, buffer, MIDI inputs) in Pung's own type and colours, an instrument's panel as an owned window six
  to one, the menu bar and the title bar following the page's light and dark. "Pung" in the Start menu, and a
  `.pungstack` opened from Explorer.

**Tests.** `src/rackaudio_windows_test.go` (nine): the outputs listed, playing and stopping six times with no
handle left behind, a device that is not float (the conversion path forced), what is not there said, a
clean start after an abandoned one, the thread under MMCSS, and MIDI through a stand-in for WinMM (plugged
in later, unplugged and back, held by another program, two of one name told apart; with the unplug handling
taken out the test fails). `windows/rack-check.sh` is the whole of it by ear: a development Pung of its own
(port 7733, never the installed one), Braids in a chain, and what Windows plays out of the device heard back
through WASAPI loopback (`windows/tools/loopback-level.c`): silence before, the chord, a MIDI message, the
rack's recording, quiet when off, on again; with `PUNG_TEST_PY` naming a Python with Playwright it also
presses the page in Chrome (`windows/rack-page-check.py`: the tab, a chain through the picker, the switch,
Pung's keyboard with the mouse and with the computer's keys, each heard at the device). All held on the
owner's PC on 2026-12-04, through its only output, "Remote Audio" (the PC is used over Remote Desktop:
44100 Hz, 441 frames, 10 ms).

**Not seen yet**: a real sound card or USB interface, and the short periods `IAudioClient3` gives one;
a real MIDI keyboard (the logic is held by the stand-in, the WinMM calls themselves are not); a device
unplugged while it plays (the path is written, not walked); a device that mixes in integers (only the
forced path).

## Undo in the Rack (2026-12-24)

Every change of the Rack itself is a step (`src/rackundo.go`): chains and devices added, removed, moved, copied, switched off, a
chain's name, zone, channel and level, the master, the tempo, a rack opened or emptied. A step back puts the rack's shape
in place again: a device that still stands plays on untouched, one that was removed is made again from the state it held as it went, with its
sound's name and its own steps (`src/undo.go`). Sixty steps, for as long as Pung runs. `POST /api/rack/undo {"redo", "last"}`; `last`: the
last thing done anywhere in the rack, a device's sound too (the keyboard's Cmd Z).

## The keyboard, finger by finger (2026-12-27, `src/rackkeys.go`)

`POST /api/rack/keys` `{hand, chain, mpe, range, ev: [{f, note, vel, on} | {f, bend} | {f, off}]}` follows fingers in the order they moved; bends are in
semitones. `{hand, lift: true}` lets a hand's keys go. `POST /api/rack/keys/expression` `{chain, mpe?}` answers how the chain's instrument hears a single
finger (`on`, `off`, `none`; `range`: its `note_bend`) and turns its own MPE switch (`mpe_enabled`, `mpe`, or the family's `midi_channels`). Pung gives
each finger a member channel (2 to 15) at that range or 48 semitones, or folds them at 2.
**Pung keeps the notes, not the instrument and not the app**: `hold` (`off`, `on`: until pressed again, `one`: until another key, `next`: until something
new is played with no finger down) and `sustain` are the hand's, so a note is let go when the hand is (`lift`), whatever happened to its screen. `wheel: {bend, mod}` is for
every note. **A slide or a pressure is always heard**: `/keys/expression` with `slide` and `press` asks whether the sound does something of its own with them
(a route of its matrix, a control such as `at_cut` above nothing: `soundUses`); where it does not, Pung shapes what comes out of the instrument (`src/racktone.h`: a shelf from
1 kHz, 11 dB up, 15 down; pressure 5 dB louder and brighter). It is one value for the whole sound, the newest finger's; at rest it touches no sample, and nothing of it is saved. The iPad's keys use all of it (`ios/shared/Rack/RackPlayKeys.swift`, site `docs/KEYBOARD.md`): nothing goes into them that is already in the synth (the owner,
2026-12-27). The strength of a strike comes from the iPad's motion sensor (`KeyStrike`), which a simulator does not have.
