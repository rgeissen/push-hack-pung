# The Pung Rack

A design (2026-11-29). Pung as an instrument of its own on a Mac: a MIDI keyboard in, sound out, no DAW
in between. **Nothing here is built.** What is measured says so; everything else is a plan.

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
- **A panic**: all notes off, everywhere, one press.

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

A **Rack** section in Pung's own page, beside Devices, Sounds, Modules and Setup. One row per chain:
its name and module, what it listens to, its level and meter, and the four buttons it needs (open, sound,
mute, solo). A head with the audio device, the tempo, the master meter and the panic. A foot for the
master chain. "Add a chain" at the end.

A chain's editor is the window that exists: the Push's panel for that module, with the pointer and the
keys, and its sounds in it.

**The rules of Pung's pages hold** (`docs/UX-GUIDELINES.md`): nothing moves unless something sounds; the
same in light and dark; it works on a phone on the home network; nothing is loaded from another host.

**The design imperative** (the owner, 2026-11-29: "world class, in regard to form and function"). What
that means here, in the order it was decided in the mockup:

- **A player sees in one glance whether it is working.** The four facts across the head (output, MIDI in,
  tempo, load) and, on every chain, a dot that flashes with the MIDI arriving and a meter that moves with
  what it makes. "Why do I hear nothing" is answered by looking, not by hunting.
- **A split is seen, not read.** Every chain's key range is drawn as the keyboard it is, so two chains
  sharing a channel show their split at a glance; the note being played lights up in it.
- **One row, one chain, and the row opens.** The list stays readable at three chains and at thirty; what
  a chain is made of (MIDI effects → instrument → audio effects) is its own line in the opened row, in
  Pung's own colours for the three kinds.
- **What is played with the hands looks like it**: volume and pan are faders, not fields.
- **Nothing new to learn.** It is Pung's page, its bar, its type, its colours, light and dark; a chain's
  editor is the window that already exists.

## What is saved

- **The rack's patch**: every chain (module, state, sound, MIDI, strip), the master chain, the tempo.
  One file, portable between Macs, the same shape as a Set's stack (`setstack.go`), so a rack can later
  be carried into Live and back.
- **Snapshots** inside a patch: the mixer and the sounds as they stood, recalled while playing.
- Pung keeps the current rack as it goes, as it already keeps devices' states, so an unexpected stop
  loses nothing but the last seconds.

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

## What I do not know yet, and will measure before building on it

- **CoreAudio from Go.** Pung is Go with cgo; the output unit's render callback is a realtime C thread
  that must not call into Go. The plan is the same shape as the plugin's: C holds the callback, wakes the
  chains' threads, mixes, and never touches Go. **To be proven first** (a few hundred lines, before
  anything else).
- **How many chains a Mac plays.** The governor's costs were measured on a Push. An M-series Mac will
  carry far more, but "unlimited" needs a number to show the player.
- **Whether the rack and Live can hold the same audio device** on the owner's Mac.
- **Latency end to end**: a key pressed to the sound heard, at 128 and 256 frames, measured, not guessed.
