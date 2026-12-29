# Pung

*Where players and makers become one.*

**Open · Instrument · Network.** Community-made instruments, at home wherever you play. Pung distributes open instruments, audio effects and MIDI generators, keeps
them in step across your machines, and gives each one a designed interface wherever it plays: on the hardware
under your hands, in your DAW, or standalone.

Today it runs on **Ableton Push 3**, in Ableton Live: more than 140 instruments, each a device in Live
with its automation, its screen under your hands, and a page in a browser. And, from 0.6.6, on a
**Mac as a VST3 plugin** (Apple silicon): the same instruments as devices in Ableton Live, Reaper, Bitwig or any
VST3 host, a device's window showing the instrument's screen, played with the pointer; from 0.17.0 every instrument
there is an Audio Unit as well, for the hosts that take Audio Units only (seen in GarageBand). And, from 0.10.0, on a
**PC with Windows** (10 or 11, Intel or AMD): the same, in Ableton Live, Reaper, Bitwig or any VST3 host. And, from 0.19.0, on a
**Linux computer** (Intel, AMD or Arm, glibc 2.35 or later), in REAPER or any VST3 host. On all three it also plays
**without a DAW at all** — the Pung
Rack: chains with their own MIDI channel and key zone, the audio device opened by Pung itself, and every
instrument's panel in them. From 0.9.0, with Max for Live, every instrument is also a Max for Live
device whose Pung screen stands in Live's device chain and, with a Push 3 connected to the computer in Control
mode, on the Push. And beside Schwung on an **Ableton Move**, as **Pung Sync for Ableton Move**: it plays nothing
itself (Schwung does), keeps the instruments' files and the player's presets in step with their other Pungs, and
opens a Move Set in Live with its Schwung slots. Pung Sync is Pung's own project, built on Schwung (MIT): it is not part
of Schwung, and not endorsed or supported by Schwung or its author. On an **iPad** the Pung Rack is in beta, by
invitation, as an app and as an Audio Unit (AUv3) inside other music apps ([pung.live/ipad.html](https://pung.live/ipad.html)),
and on an **Android** phone or tablet as an app with nearly the whole instrument catalog
([pung.live/android.html](https://pung.live/android.html)).

Instruments reach Pung from **sources**. Most of today's come from **Schwung**, six from Pung itself
([Standing on](#standing-on) has the credit), and each is the work of its maker, who is named with it. A
problem that shows on a Push, a Mac, a PC, a Linux computer, an iPad or an Android device, or with Pung Sync on a Move, is Pung's to hear of, whoever made the
module: [tell Pung](https://github.com/rgeissen/push-hack-pung/issues), never Schwung's repositories or Discord.

**[pung.live](https://pung.live)** has the pictures, every module, the manual and the installer.

## What Pung gives every module

- **A host.** A module becomes a device in the host: on the Push in Live, in Push's browser, on a track,
  saved with the Set; on a Mac or a PC in Ableton Live, Reaper, Bitwig or any VST3
  host, on a Linux computer in REAPER or any VST3 host. Modules run in Pung, not
  in the host: if one fails, the host goes on.
- **An interface in two levels.** *Pung Default* is built from a module's parameters alone: pages of eight,
  real names and units, and live pictures of the envelopes, filters and LFOs Pung recognizes. *Pung Custom*
  is a front panel in the instrument's own design language, where an instrument deserves one.
- **Compartments: an instrument in its own sections.** Every instrument is divided into compartments (its oscillators,
  its filter, its effects), the same ones under the same names everywhere. A Push shows one at a time under its
  encoders; on an iPad, on an Android device and in a computer's windows each is a strip, and the player chooses which strips stand one under
  the other, and takes every control where it is drawn.
- **Modulation you can see.** Every synth shows its modulation moving, and Pung adds its own on any control:
  two LFOs, the mod wheel and pressure.
- **A governor.** It measures what every device costs and lets an emulator rest while nothing sounds, so the
  Push's processor and battery go to what plays.
- **An instrument catalog.** Every release carries all its instruments, and a Pung takes newer ones from
  [the catalog on pung.live](https://pung.live/instruments/), signed. Installing one is a press on the Instruments page.
- **Pung's own instruments**, written for what the Push's processor can do: Nodal Red 2X (Clavia Nord
  Lead 2X), OsTIrus (Access Virus TI), Vavra (Waldorf microQ), Xenia (Waldorf Microwave II/XT), Vivace, a
  wavetable synth, and Sextant, an FM synth. The emulators need their synth's firmware, which you bring yourself.

## Get it

The **Pung Installer** ([pung.live/deployments.html](https://pung.live/deployments.html#install); macOS,
Windows, Linux) finds your Push on your network and installs everything Pung needs; on a Mac it also
installs Pung on that Mac, on a PC on that PC, and on a Linux computer on that computer; it also puts Pung Sync on an
Ableton Move. Pung is also in Push Hack Catalog. The [Manual](https://pung.live/manual.html) has the steps and every control, with pictures.

**Troubleshooting.** A Pung device on a Push that says "has no parameters" and stays silent means Live's
VST3 scanning is off (as on a factory-reset Push): Live then never loads Pung's plugin. Pung's page says so
in its Live section and turns it on in one press (Live restarts; the Set is saved first), and so does the
Pung Installer's last step. When you ask for help, Setup on Pung's page and the installer's footer save a
report to send, with nothing private in it.

## Read

- **[Manual](https://pung.live/manual.html)**: installing Pung, the Pung view and its controls, sounds,
  modules, the web page.
- **[Vision](https://pung.live/vision.html)**: what Pung is and where it is going.
- **[Design](https://pung.live/design.html)**: the design principles of the Pung view and of a module's own
  screens.
- **[Performance](https://pung.live/performance.html)**: the governor, and the measurements behind it.

In this repository: [docs/UX-GUIDELINES.md](docs/UX-GUIDELINES.md) (the rules behind the Design page),
[docs/overrides.md](docs/overrides.md) (a module's own screens), [docs/PRESETS.md](docs/PRESETS.md) and
[docs/SAMPLES.md](docs/SAMPLES.md) (sounds and files), [docs/NATIVE-MODULES.md](docs/NATIVE-MODULES.md)
(Pung's own instruments), [docs/GOVERNOR.md](docs/GOVERNOR.md) (what devices cost),
[docs/SET-CONTRACT.md](docs/SET-CONTRACT.md) (a Set that opens the same on every Pung),
[docs/PUNG-MACOS.md](docs/PUNG-MACOS.md) (Pung on a Mac, as a VST3 and in the Rack: the design, and how it is built and installed),
[docs/PUNG-LIVE-WRAPPER.md](docs/PUNG-LIVE-WRAPPER.md) (the Max for Live devices and a Push in Control mode),
[docs/PUNG-WINDOWS.md](docs/PUNG-WINDOWS.md) (Pung on a PC: the port, its pack and how it is built),
[docs/PUNG-LINUX.md](docs/PUNG-LINUX.md) (Pung on a Linux computer),
[docs/PUNG-RACK.md](docs/PUNG-RACK.md) (playing without a DAW),
[docs/PUNG-IOS.md](docs/PUNG-IOS.md) (the iPad), [docs/PUNG-ANDROID.md](docs/PUNG-ANDROID.md) (Android),
[docs/OPEN-NETWORK.md](docs/OPEN-NETWORK.md) (what players share, and how it travels) and
[docs/DESIGN-v2.md](docs/DESIGN-v2.md) (how Pung is built).

## Develop

Pung is open, and every module on it is somebody's work. [pung.live/make.html](https://pung.live/make.html)
is the way in, and its guides have every step in detail: [instruments](https://pung.live/guide-instruments.html), [presets](https://pung.live/guide-presets.html) and [stacks](https://pung.live/guide-stacks.html).

- **An instrument comes from a source**: a catalogue, a module format, or both. A module from a source Pung
  knows is played as it is, so one codebase can serve Pung and where it came from.
- **The Open Instrument format** ([docs/OPEN-INSTRUMENT.md](docs/OPEN-INSTRUMENT.md); Pung's own, a draft) is
  how Pung looks at an instrument, whatever its source: an engine of five layers, a hardware interface and a
  web interface. Pung gives every engine both interfaces for nothing; a designed one replaces the default.
- **A module** is how an instrument travels: a small folder with a description, the compiled engine and
  what it needs beside it.
- **Its designed hardware interface** is its screen, one file (`push_ui.js`): from the instrument's own colours
  on Pung's pages up to a front panel with its sections under your hands, written once and shown by every kind
  of hardware interface: a Push 3, a device's window in any VST3 host, Live's device chain, a Push 3 in Control
  mode, and any that comes later ([docs/overrides.md](docs/overrides.md)).
- **Skills for your AI assistant** are in [`skills/`](skills/): what an assistant needs to know to design an
  instrument's screen (`pung-interface`) or to make, port and check an engine (`pung-module`). Opened with Claude Code,
  this repository has them in place.
- **One module, built and heard with no hardware**: `scripts/dev-module.sh <the module's working copy>`, then
  `scripts/render-check.sh` ([docs/push-module-builds.md](docs/push-module-builds.md)).

Pull requests are welcome. A module keeps its own licence and its author's name. No firmware, ROMs or factory
sounds that are not yours to give, in a module, a package or a pull request.

## Build from source

On a Mac or Linux computer with Docker; nothing else is installed.

```sh
make image                    # the builder (Ubuntu 22.04: the Push's glibc)
make build                    # Pung, and the plugin Live loads
make test
make deploy HOST=<push-ip>    # copies it to the Push and restarts Pung, not Live
```

`make modules` builds the host that plays a device's modules (`SCHWUNG=<a checkout of its source>`).
On the Push, Pung is a hack for Push Hack and needs its push-manager and push-display. `macos/` builds Pung
and its instrument catalog for a Mac, `windows/` for a PC, `linux/` for a Linux computer, `ios/` the iPad's app, `android/` Android's. [CLAUDE.md](CLAUDE.md) is the working memory of the project: the commands that work
and the mistakes not to repeat.

## How it is built

- **`src/`** is Pung: one service (Go) that plays every device's modules and draws the Push view, the web
  page and the pictures.
- **Live loads one plugin**, which hands each device's audio and parameters to Pung. A module never runs
  inside Live.
- **Each device renders on a realtime thread of its own.** A call into a module that does not return
  restarts Pung and brings the sounds back; a module that hangs twice is refused.
- **Emulators run in processes of their own**, and rest in silence.
- **A parameter keeps its place**, so automation in a saved Set stays on its control.

## Standing on

Pung is built on open work, and says so:

- **[Schwung](https://github.com/charlesvestal/schwung)** by Charles Vestal, a module platform for Ableton
  Move: the source most of Pung's modules come from, many of them brought to it by him and its community.
  Pung plays them unchanged, through Schwung's plugin interface, which every engine in Pung is loaded
  through today, and with its host for a chain of modules. On an Ableton Move, Schwung is a whole platform
  of its own.
- **[Push Hack](https://github.com/federico-pepe/ableton-push-hack)**: what lets a program like Pung run on a
  Push, and the plugin layer Live loads.
- **[gearmulator](https://github.com/dsp56300/gearmulator)**: the emulation Pung's hardware instruments are
  built on.

Each module is the work of its maker and keeps its licence; the Modules page names who made each one and
who brought it over. Pung is not made, approved or supported by
Ableton. Ableton, Push, Move and Live are trademarks of Ableton AG.

## Code signing policy

The Pung Installer for Windows is built from this repository on GitHub's own runners
(`.github/workflows/installer-windows.yml`) and signed there, never on a developer's machine. The Mac's installer
is signed with the maintainer's Apple Developer ID and notarized by Apple.

Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by
[SignPath Foundation](https://signpath.org). *Applied for: until SignPath Foundation accepts the project, the
Windows installer is not signed.*

- Committers and reviewers: [the repository's maintainer](https://github.com/rgeissen)
- Approvers: [the repository's owner](https://github.com/rgeissen)

Privacy: the installer fetches what it installs from pung.live and GitHub (Pung's release, Push Hack's files),
looks for a Push on your home network, and talks to the machine you install on. It sends nothing about you
anywhere. Pung's own data handling is in [pung.live's privacy policy](https://pung.live/privacy.html).

## License

MIT. `src/third_party/schwung` (the plugin API header) and `src/web/static/schwung-remote-api.js` are from
Schwung, MIT, Copyright (c) 2025-2026 Charles Vestal. Modules keep their own licenses, which ship with them.
