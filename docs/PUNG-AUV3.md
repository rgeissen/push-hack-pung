# Pung as an AUv3: Logic and GarageBand on a Mac, then the iPad

*A design, written 2026-12-05 at Pung 0.10.1, before any work. Nothing here is built or measured. Where a fact
about Apple's platforms is not checked yet, it says "to check": those are the proof's questions (the last
section), and none of the design below is to be built on before its question is answered.*

**Where it stands (2026-12-15).** The Mac half was answered another way first: an **AUv2** (a component per
instrument, the VST3 SDK's wrapper around Pung's own plugin, not sandboxed, a door into the running Pung like the
VST3) was built on branch `audio-unit` and released in Pung 0.17.0 (`docs/PUNG-MACOS.md`, "Audio Units"). It answers the Mac's
need without an app extension: validated by `auval`, played in Reaper and, by the owner's hand, in GarageBand
(which hosts it in Apple's `AUHostingServiceXPC` and reaches Pung's socket and shared memory from there); Logic not
seen. So A1 to A3 below are no longer what the Mac waits for, and the sandbox questions of section 1 are an AUv3's
and an iPad's alone. What this document says about the iPad (sections 1 to 4 where they say "an iPad", A4 to A6)
stands as written: an AUv2 does not run there.

## Why AUv3

Two things are owed or asked for, and one plugin format serves both:

- **Logic and GarageBand on a Mac** take Audio Units only. "Next" on pung.live, in the README and in the
  0.8.1 note; settled for 0.9.0 on 2026-12-01 and not started then (built as an AUv2 on 2026-12-15 and released in 0.17.0: above).
- **An iPad** (the owner, 2026-12-05: "could pung run on ios?"). Its hosts (Logic Pro for iPad, GarageBand,
  AUM, Loopy Pro, Cubasis, Drambo) take AUv3 and nothing else.

The VST3 SDK's AU wrapper makes an AUv2, which is a Mac-only format: it would answer Logic and leave the iPad
where it is. **An AUv3 answers both**: Logic and GarageBand on a Mac load it, and on an iPad it is the
only kind of plugin there is. So the Audio Unit is built as an AUv3 from the start, and the Mac is where it is
proven, with Pung as it is, before anything is asked of an iPad.

What it is not: a second Pung. The engine, the modules, the drawing, the window's page, the state's text and
the Set contract's numbers are the ones the VST3 and the Push use. Only the frame around them is new.

## What fits

| Pung | AUv3 |
|---|---|
| Three types: Sound, Audio FX, MIDI FX | Three component types: an instrument (`aumu`), an effect (`aufx`), a MIDI processor (`aumi`, which Logic offers as a MIDI FX slot) |
| A parameter's number for good (`registry.json`, `docs/SET-CONTRACT.md`) | `AUParameterAddress`, a 64-bit number a host stores automation by. The registry's number is the address; no 127-entry list like Live's |
| A device's state, text Pung writes (`{"pung_device":1,…}`) | `fullState`, a dictionary the host saves in its project: the same text under one key |
| The device's window: Pung's own view replayed in a web view (`web/window.js`, `winview.go`) | The AU's view controller, a `WKWebView` on the same page. Web views work inside an extension (to check on an iPad: the replay's cost and the extension's memory with it) |
| Pung.app (`macos/app/main.m`): a Mac's window onto the rack | The **container app** an AUv3 must ship in. On the Mac it is Pung.app, which grows the extension; on an iPad, a new app of the same kind |
| A class's identity: `md5(namespace:kind:module id)` (`livedevice.ClassUID`) | A component's identity: type, a four-letter subtype and a four-letter manufacturer. The subtype is taken from the module id the same way (a hash, its collisions refused at the catalog build as the registry refuses a reordering) |

## What is different from the VST3

### 1. An AU runs in a process of its own, not the host's

On an iPad every AUv3 runs in an extension process, never inside the host; Logic on a Mac does the same by
default. One extension process serves all of one host's instances of that extension.

**On a Mac this changes little.** The VST3 is already a thin client: it hands Pung's process the events,
parameters and input through shared memory, wakes it and waits up to half a block (`docs/PUNG-MACOS.md`, "The
shape"). The AU's render block does the same from the extension process, with one difference: an app extension
is sandboxed. Two things then have to live where the sandbox allows them:

- **The socket** moves from `~/Library/Application Support/Pung/devices.sock` into an App Group container
  shared by Pung and the extension (`~/Library/Group Containers/<team>.live.pung/`). Pung's process is not
  sandboxed and can make it there. *To check*: that a Developer-ID extension reaches a Unix socket in its group
  container, and the path's length (104 letters at most).
- **The shared memory**: a sandboxed process may only open POSIX shared memory whose name begins with its
  App Group's id, and `shm_open` names stop at 31 letters. The team id and a group name leave little room for
  the device's part. *To check*; the way round is a file in the group container, mapped by both.

The VST3 and the AU are then two doors into the same Pung: a Set in Live and a project in Logic on the same
Mac play the same modules, draw the same window and keep the same sounds.

**On an iPad there is no Pung beside it** (below, "No program beside the host"), so the extension process is
where Pung runs: the realtime half (`rtloop.c`'s block, the bridge, the chain host, the modules) called from
the AU's render block on the host's audio thread, and the rest of Pung (the view's drawing for the window, the
sounds, the state) in the same process. `docs/PUNG-MACOS.md` named this as "the way back" if a process beside
the host had not held on a Mac. It did hold there; the iPad needs it anyway. **This is the large piece of
work**: how Pung reads and sets a module's parameters today goes through the slot and its lock from Go, and
on an iPad it has to be called in-process from the render block without anything that allocates or waits.

### 2. The list of instruments is fixed when the app is signed

A host sees the components the extension's `Info.plist` names (`AudioComponents`), read when the extension is
installed. The VST3 lists whatever the running Pung has installed, and Pung rewrites its class file when that
changes. An AU cannot follow that: the list is inside a signed bundle, and rewriting it means signing again.
The same holds for an AUv2, so this is the Audio Unit's limit, not AUv3's.

- **On an iPad it costs nothing**: the instruments are built into the app (below), so the list is the app's.
- **On a Mac, two ways**, to be chosen after the proof:
  - **A few general units**: "Pung Sound", "Pung Audio FX", "Pung MIDI FX". The instrument is chosen inside
    the unit, from the window or from a host's preset list, and the unit's parameters become that instrument's
    (addresses from the registry; the tree changes when the instrument does). *To check*: which hosts follow a
    parameter tree that changes after the unit is made. Logic is the one that matters.
  - **One unit per instrument**, the list written into the extension and signed again whenever an instrument is
    installed or removed. *To check*: whether that is possible at all without breaking the Developer-ID
    signature and the notarization the app carries. Pung already signs the VST3 bundle again after writing its
    class file, but that bundle is ad-hoc signed and no extension; an extension may be refused by `pluginkit`
    once its signature is not the developer's.
  - Possibly both: the instruments of Pung's release as units of their own, and a general unit for what was
    installed since.

### 3. No program beside the host, and no code fetched later (an iPad only)

- **No background program.** There is no always-running Pung serving a page on 7720 and peers on 7722. The
  container app and the extension are alive while somebody uses them, and iOS suspends them otherwise.
- **No code that did not ship in the app.** An app may only run code it was signed with. The catalog's whole
  way of working (download a module, check its checksum against the signed pack, load it) does not exist on an
  iPad. Every instrument is compiled into the app, and a new instrument is a new version of the app.
- **No helper processes.** The emulators run as engine processes of their own (`<id>-engine`,
  NATIVE-MODULES.md rule 1), and Osirus starts a copy of Pung's process. Neither is possible.
- **No JIT.** iOS does not let an app make code at run time. gearmulator's DSP emulation is built to use one;
  without it the emulators are expected to be too slow for an iPad. Not measured.
- **How a module is loaded.** Pung loads a module with `dlopen` and calls its plugin interface by name. Every
  module exports the same names, so they cannot simply be linked into one program. Each module goes into the
  app as an embedded framework of its own (signed with the app, which iOS allows to be loaded) and is opened as
  on a Mac. *To check*: that the App Store takes 80-odd embedded frameworks in one app, and the time an
  extension takes to start with them.
- **The Push's folders.** Modules name `/data/UserData/...`; on a Mac a library in front of the C library's
  path calls answers them (`macos/paths/pungpaths.c`). *To check*: whether that way of standing in front works
  inside an iOS extension. If not, the modules that write files get Pung's folder through a change in Pung's
  build of them, never in their source.
- **Memory.** An extension has a limit of its own, lower than an app's. Pung's Go side sets a 1 GiB limit
  (`setGC`) that becomes the extension's limit minus the modules'. *To check*: the limit on current iPads,
  and the big sample instruments against it.

Go itself is not in the way: it builds for iOS as a library (`GOOS=ios`, `-buildmode=c-archive`), with cgo.

### 4. What may go into an App Store app (an iPad only)

The FSF's position is that the GPL and the App Store's terms do not go together (VLC was taken out of the App
Store over it in 2011). Pung itself, core's device layer, Schwung's chain host and the VST3 SDK are MIT. The
catalog of 2026-12-05 (136 modules):

| Licence | Modules | In an App Store app |
|---|---|---|
| MIT, BSD | 87 | Yes, with their notices in the app |
| GPL-2.0, GPL-3.0, AGPL-3.0 (gearmulator's four, Vivace, most of what came from Schwung) | 43 | No |
| LGPL (2.1, 3.0, and MIT/LGPL) | 5 | Not while linked into a signed app the player cannot relink: left out unless each is looked at |
| Non-commercial (Nuked-SC55) | 1 | No |

Of the 87, those that need files of their player's (firmware, a library) or a process of their own are out
for the reasons above; the rest are the first iPad catalog. **The Mac is not affected**: the AU there is a
door into the installed Pung, which keeps its whole catalog under each module's own licence, as today.

The EU's alternative marketplaces (iOS 17.4 and later) have their own terms, which may not carry the App
Store's conflict with the GPL. *Not looked at*: a question for when the App Store version stands.

## An iPad as a deployment

- **It joins an account by the sign-in**, as a computer does (`peerclaim.go`; the owner's word of 2026-12-04:
  computers join by the sign-in, a Push and a Move while in no account). A new kind in `site/pushlink.js`
  `KINDS`, with its platform named to the network's directory (it is asked for no package: it installs none).
- **It only calls**: no peer port and no page on the home network, like a computer away from home. Its
  presets, stacks and sounds go both ways while the app is open, through the other deployments' rounds as a
  Mac's did before it could be called ("Peers" in CLAUDE.md).
- **What travels**: the player's own presets for the instruments it has. Firmware never: it has no emulators.
- **The rack** (`docs/PUNG-RACK.md`) is a natural use of the container app on its own, without a host. Later.

## What is not this

**The iPad as a screen and controller for a Pung that runs elsewhere** (a Push's or a Mac's) needs none of the
above: it is the secure link (`docs/SECURE-LINK.md`), half built, and Pung's own page. It is smaller, it does
not wait for the AU, and it is worth doing whichever way this note goes.

## The proof, in order

Each step answers a question before the next is built on it. The first three are on a Mac with Pung as it is.

| | The question | Answered when |
|---|---|---|
| **A1** | Does Logic on the Mac load an AUv3 that is a door into the running Pung? | Pung.app with an extension holding one unit, Braids: Logic lists it, plays it, saves and reopens the project with its state; no late block (`late`, `proc_max_us` in `/api/devices`) in the sandboxed extension process |
| **A2** | Do the socket and the shared memory work from the sandbox, signed with the Developer ID and notarized? | A1 with the app signed and notarized as a player would get it (the Developer ID the Pung Installer is signed with), on a Mac that has never seen a development build |
| **A3** | Which way does the Mac's instrument list go? | Logic, GarageBand and one other AUv3 host on a Mac with a general unit whose parameter tree changes, and with an extension whose list was written and signed again |
| **A4** | Does Pung's realtime half run inside the AU, with no Pung beside it? | The same Braids unit on a Mac with Pung's process stopped: the render block calls the module directly; no late block, nothing allocated on the audio thread |
| **A5** | Does it hold on an iPad? | A4 as an iPad app through TestFlight: Braids in AUM and in Logic for iPad, its window, its state, the extension's memory, the start time with the frameworks embedded |
| **A6** | Is it an iPad deployment? | Signed in, in an account, a preset made on the iPad on the owner's Mac and Push, and one from them on the iPad |

A1 to A3 were the Audio Unit for Logic that was owed; the AUv2 of 2026-12-15 stands in their place on a Mac (above),
and they come back only if the Mac's unit is ever to be an AUv3 too. A4 to A6 are the iPad's own.
