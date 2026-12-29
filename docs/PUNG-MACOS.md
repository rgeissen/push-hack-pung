# Pung in Live on macOS

**Released with Pung 0.6.6 (2026-11-29)**; the Rack with 0.8.0, Audio Units with 0.17.0. This began as a design
(2026-11-28), and its first sections are kept as they were written: what was built since stands in the later ones ("The
device's window", "Audio Units" and after), and they win where the two differ.

## The two ambitions

1. **A Set made on a Push with Pung devices opens and plays in Live on a Mac, and the other way round.**
   The same devices, the same sounds, automation and mappings on the same controls.
2. **The same Pung experience in Live on the Mac as on the Push**: in Live itself (the device's own window),
   and on a Push connected to that Live in control mode.

## What it rests on (measured)

- **Live knows a VST3 device by its kind and class id alone.** Live 13.0b27 on the owner's Mac files every
  scanned plugin as `device:vst3:<instr|audiofx>:<class id>`, and one bundle may hold several devices
  (its plugin database, 2026-11-28). Pung's class id is `md5(namespace:kind:module id)`
  (`livedevice.ClassUID`): the same on every machine. So a Mac plugin that answers with the Push's class
  ids is, to Live, the same device. **To be proven first** (below): that Live on the Mac takes it so.
- **Live remembers a bundle by its size and date** (the same database: `fingerprint`), and scans it again
  when they change. Pung on the Push touches its plugin to be scanned again; the same will do on a Mac.
- **What Live loads on the Push** is a VST3 plugin without a window (core's `livedevice`, Steinberg's SDK
  3.8.1, about 1,100 lines), installed as `Pung.vst3`. It holds no instrument: each block it hands Pung the
  events, parameters and input through shared memory, wakes Pung, and waits at most half a block for the
  sound. Pung, a process of its own, renders (`rtloop.c`, one realtime thread a device).
- **A device's parameters are numbered by their place** (0..255), with four hidden ones at 1000..1003 (pitch
  bend, mod wheel, pressure, sustain). Live stores automation and mappings by place.
- **A device's saved state** is text Pung writes (`{"pung_device":1,"midi_fx","out_ch","chain",
  "pung_mod","sound","sound_hash"}`); the plugin only frames it (a length, then the bytes).
- **Modules render 128 frames at 44.1 kHz.** Nothing on the Push resamples or tells Live a latency: the
  design document that says so is ahead of the code.
- **The owner's Mac**: an M3, macOS 26, Live 13.0b27 (the Push runs 13.0b25), Apple's compiler; no Go, no
  CMake. A Set saved by the newer Live may not open in the older: both ends want the same Live.
- **The connected Push**: Live 13 on the Mac carries its own `Push3.app` (the Push's scripts, its pictures,
  libusb): in control mode that program decides what the Push's screen shows. Ableton's Extensions SDK
  (JavaScript, public beta since June 2026) acts on a Set's contents; nothing public says it can draw on a
  Push. The owner has heard that Ableton will open that way.
- **A device's lock under load** (2026-12-05, after the PC lost blocks to it: `docs/PUNG-WINDOWS.md`):
  `macos/lock-check.sh` is the Mac's `windows/lock-check.sh` (a copy of the development build under a launch
  agent of its own on 7743, Braids in `build/macos/playtest` in real time, its window streaming, chords
  through the API, all eight cores busy). Five runs of 40 to 60 s: no block late or skipped, the realtime
  thread waited 107 µs at most for its lock, no holder past 0.5 ms but the block itself. The Mac's
  try-and-nap lock (`sb_slot_lock_until`) stays as it is. The same on the Push in Live (two minutes, the
  window, Pung's view, four busy processes): no late block, 25 µs at most.
- **A screen's draw is timed by its thread's own clock** (`threadcpu_darwin.go`,
  `CLOCK_THREAD_CPUTIME_ID`), as on Linux and Windows, from 0.10.1; before, the wall's clock (it switched
  Braids' panel off as too slow on a busy PC). `TestThreadCPUIsTheThreadsOwn` fails against a wall clock.

## The shape

The same two parts as on the Push, so that one code base serves both:

```
Live on the Mac                         Pung (a service beside Live)
┌──────────────────────┐   shared      ┌───────────────────────────────────┐
│ Pung.vst3            │   memory,     │ the device server (core's, ported) │
│  one class a module  │◄─ a wake ────►│ one realtime thread a device       │
│  the device's window │   word, a     │ the chain host, the modules        │
│  (a web view)        │   socket      │ the view, the page, the catalog    │
└──────────────────────┘               └───────────────────────────────────┘
```

**Why beside and not inside** (chosen before the Mac, confirmed for it): the modules are other
people's code and stay out of Live's process (a module that crashes takes Pung's device, not the Set);
every module names the Push's folders, which Pung can answer in its own process and never in Live's; the
view, the page and the catalog are the same program everywhere. That a helper process can render realtime
audio for a host on macOS is how plugin hosts that isolate plugins work. **To be proven on this Mac** before
anything is built on it (the proof, P2). The way back if it does not hold: the realtime half (`rtloop.c`,
the bridge, the chain host, the modules) inside the plugin, the rest of Pung reaching it through the same
shared memory. That is a large change to how Pung reads and sets a module's parameters; it is named, not
planned.

### What changes underneath

| On the Push (Linux) | On the Mac |
|---|---|
| A file in `/dev/shm` for each device | `shm_open` (a name of at most 31 letters) |
| A futex on the request and done words | `os_sync_wait_on_address` and its wake, shared between processes (macOS 14.4 and later) |
| `SCHED_FIFO` 70 for a device's thread | A time-constraint thread that joins the audio device's workgroup (so an Apple chip runs it on the fast cores, with Live's own audio thread) |
| The socket at `/data/push-hack/data/pung/devices.sock` | A socket in Pung's folder (a short path: macOS allows 104 letters) |
| The plugin finds its settings inside its own bundle | Outside it, in Pung's folder: a signed bundle may not change |
| `/proc`, process groups, priority-inheriting locks with a deadline | Their macOS counterparts, or done without (the Push's are for a Live Pung restarts; on a Mac Pung never restarts Live) |
| Pung restarts Live to make it scan | Pung never touches Live on a computer: it says "restart Live", and (below) needs it far less often |

### Where things live on a Mac

All of it in the player's own folders: nothing asks for an administrator.

| | |
|---|---|
| The plugin | `~/Library/Audio/Plug-Ins/VST3/Pung.vst3`, and `Pung.classes.json` beside it (Pung puts both there at its start) |
| Pung itself, as its package carries it | `~/Library/Application Support/Pung/app/` (the Pung Installer's) |
| Its data: states, sounds, installed modules, the socket | `~/Library/Application Support/Pung/` |
| The player's presets | `~/Library/Application Support/Pung/presets/`, with `app/presets` a link to it (from 0.13.2: below) |
| What stands for the Push's `/data/UserData` | `~/Library/Application Support/Pung/UserData/` ("The Push's folders on a Mac") |
| What keeps it running | `~/Library/LaunchAgents/live.pung.plist` ("Kept running") |
| Its log | `~/Library/Logs/Pung/pung.log` (turned over by Pung at 8 MB) |
| The page | `http://127.0.0.1:7720`, as on the Push, but for that Mac alone |

### The player's presets outlive an update (0.13.2)

Until 0.13.1 the sound store was the program's folder's `presets/` (`app/presets`), because modules look for
their presets where a Move has them, `/data/UserData/schwung/presets`, and that is the program's folder on a
Mac as on a Push. A Push's update writes over its program's folder; **the Pung Installer on a computer replaces
it** (the new one unpacked, the running one put aside as `.app-old` and removed once the new Pung answers). So
every update deleted every preset saved on a Mac or a PC, and the first tier then counted them as taken away by
the player and never fetched them back from their other Pungs (found 2026-12-09: 108 of the owner's Vivace
presets and 20 of Braids' gone from his Air after 0.13.1, while his Push still held them).

From 0.13.2 the store is the data folder's `presets/` (`src/presetkeep.go`). At its start, before a module is
loaded and before it answers anybody, the Pung that does the work brings over what an earlier Pung kept in the
program's folder (its own `app/presets` and the installer's `.app-old/presets`: hard links, else copies with their
time; nothing in the store is replaced, a file of another content under the same name comes as "Name (2)"),
turns `app/presets` into a link to the store (a junction on a PC), renames the old paths in its own records
(the first tier's checksums, the network's sums, taken and held items), and forgets, once, what the first tier
remembered as taken away from presets that are not there: the player's other Pungs send it again. Where no link
can be made the store stays where it was and what the installer put aside is copied into it. The installer's
Remove leaves the presets now, as it always said it did.

Held by `TestAnUpdateKeepsThePlayersPresetsOnAComputer` and `TestPresetsStayWhereTheyWereWhenNoLinkCanBeMade`
(run on Linux, on this Mac's APFS and on the PC's NTFS, the junction removed by Go's `RemoveAll` as the installer
removes `.app-old`), and by the real installer on a staged home: 0.13.1 installed, presets and a favourite put in
its program's folder, updated to 0.13.2 and once more, every file the same bytes and time, the favourites kept.

## Ambition 1: the same Set on both

The five clauses of the Set contract (`docs/SET-CONTRACT.md`), and what the Mac asks of each.

1. **Identity.** Holds by construction (above). The Mac plugin gives each class the Push's id, name, kind
   and category.
2. **Parameter positions.** The contract must be on, on both ends, before Sets are exchanged, and its layout
   must be the one that fits what Live shows (`docs/SET-CONTRACT.md`, "What the Push said": the module's own
   first 96, the MIDI effect selector at 96, thirty slots, then the rest). **This is the open decision that
   blocks everything else here.** Whether Live on a computer also stops at 127 is measured in the proof.
3. **State.** Two repairs, both needed before a Set crosses:
   - *The MIDI effect* is named by its number in the registry, not by its place in one machine's list (the
     contract's classes do this already).
   - *Files* (samples, sound files) are written into the state as the Push's path, and stay so: **the Push's
     path is the name, each deployment answers it.** On a Mac every module is built so that a path under
     `/data/UserData/UserLibrary`, `/data/UserData/schwung` and Live's packs is opened in the Mac's own
     User Library, Pung's folder and Live's packs. The state is then the same text on both machines, and
     forty-one modules that name those folders in their own code need no change of their own.
     Whether the file is there is the fifth clause's.
4. **Versions.** As everywhere: a module must read what its last version wrote. A test for that belongs to
   the pack's build, not to the Mac.
5. **What lies outside the Set.** The stack check (`POST /api/stack/check`) already says what a Set needs
   and what is missing; a Mac is one more deployment it is asked of. Files a Set's sounds use are added to
   what it lists. Firmware never travels: it is named.

**A class for every module in the pack, installed or not.** On a Push a module that is not installed has no
class, and a Set that uses it meets a missing plugin. On a computer Pung cannot restart Live to add one. So
the Mac plugin lists a class for every module of the pack (the pack carries each module's layout: names,
kinds, ranges). A device whose module is not installed says so and what to install, keeps its state, and
plays once the module is there. Live then needs a new scan only when the pack itself grows. The same is
right for the Push and can follow there.

**Rate and block.** Live on a computer runs at any rate and block size. A device renders 128 frames at
44.1 kHz; the service converts where Live runs at another rate, and the plugin tells Live the latency (the
128 frames it must gather, plus the converter's). The shared block gains the rate. Without this a Set at
48 kHz plays sharp: it is part of the first build, not an extra.

**The modules, built for the Mac.** Each of the 132 is built from its source for Apple silicon (Intel only
if asked for), packaged beside its Push build under the same version. A survey comes first: which build as
they are, which need work, which cannot. What the survey must expect:
- The chain host uses glibc's `dlinfo` and names the Push's folders: it is built with the Mac's own answers.
- The emulators (gearmulator) come from a desktop project and build for the Mac. Their helper processes use
  Linux's memory files, shared semaphores and parent-death signal: each has a macOS counterpart. Their
  compiled code needs the Mac's permission for it (a signing entitlement).
- A module that cannot be built yet is the placeholder above, not a broken Set.

## A limit is the deployment's own

Decided and built on 2026-11-28 (the owner: "each deployment option carries its own limits"). What a Push
may not do is not what Pung may not do (`src/deployment.go`):

| | A Push 3 | A Mac |
|---|---|---|
| Emulators that run at once | Two (three left it unreachable, 2026-11-21) | No count of its own |
| Room kept for an emulator by what it costs | Yes, by costs measured on a Push | No: those numbers are a Push's. A Mac gets its own once they are measured there |
| An emulator of one kind twice | One runs, the second waits (the engine's own lock) | The same, until the engines are taught otherwise |
| Rest in silence | Yes | Yes: a laptop's battery is worth as much |

**The governor is ported with it** (2026-11-28). What it does to save work was already there, being shared
code: a device rests in silence, the realtime loop does not render a rested module, the view draws only what
changed. What it *measures* came from Linux's `/proc` and is now read through macOS's own calls
(`src/sysread_darwin.go`): a process's and a thread's processor time, the machine's load, memory, the
battery, the system's version, the list of processes (an emulator's engine, Live itself). So on a Mac
`GET /api/governor` says what every device costs and `GET /api/system` shows the machine at a glance, as on
a Push. Measured here with Braids playing at 48 kHz: its device thread takes 1.3 percent of one core, 0.6 of
it rendering; Pung as a whole 6.9. The room check stays off on a Mac until an emulator has been built and
measured there: the governor is now the tool that measures it. A Mac's eight cores are not all alike
(four fast, four slow on the owner's M3): a rule that counts free cores will have to know that.

Pung says which kind it is and what that carries (`GET /api/system`: `kind`, `limits`; the catalog's
`deployment`), and a module's card words its limits from that: on a Mac no sentence about two emulators and
no cost in a Push's cores. **What follows for a Set**: one made on a Mac may hold more emulators than a Push
plays. That is not found out by a Set that stays silent: the stack's check against a deployment says it
(`emulators`: wanted, and how many play at once there).

## Ambition 2: the same experience

Pung's view needs two things from where it runs: **somewhere to put a 960 by 160 picture, and the controls'
events** (eight encoders, two rows of buttons, the pages). On the standalone Push, Push Hack gives it both.
The design keeps the view exactly so and gives it other places to stand.

**In Live on the Mac: the device's window is the instrument's panel** (the owner, 2026-11-28; "The
device's window", below, has the design). First written here as a Push in a window, its picture streamed
and encoders to click under it; that is no longer the plan.

**On a Push connected to Live on the Mac**, two levels:
- **Push native, by construction.** Live's own device view on the Push shows a Pung device's parameters in
  banks of eight, with Pung's names and units, in the order of Pung's pages: the contract's layout puts a
  module's first pages first. No hack, nothing to break.
- **The Pung view, when Ableton opens the way.** The same surface as the window above is handed the Push's
  screen and controls in place of the window. What is needed from Ableton is exactly the two things the view
  asks for. Until that exists Pung does not hook Ableton's program on the Mac: that would mean changing a
  signed application, which a product must not do. (On a Push 3 Standalone in control mode the Push's own
  system still runs; whether Push Hack's hook there could show a view fed from the Mac is a question for a
  spike, not a promise.)

## Pung.app: the door into the rack (built 2026-11-30)

The rack is inside Pung and Pung runs in the background (a launch agent), so without this the way into it
is typing an address into a browser. `macos/app/main.m` is the window onto it: **one Objective-C file,
clang, no project and no dependency**, built by `macos/build-app.sh` into `build/macos/Pung.app` and
shipped by `macos/package.sh`. The installer's "This Mac" puts it in Applications and takes it away with
Pung (`installer/mac_darwin.go`).

- It is a WKWebView on Pung's own page at `/#rack`, with the menus a Mac expects: open and save a rack
  (which is a stack: `/api/rack/stack`), Export Audio (`/api/rack/takes`), Open Recent, a settings sheet
  for the audio device, the buffer and the MIDI sources, and a rack file dropped on the window.
- **A web view refuses `window.open` unless its host answers for it.** Every "open its panel" button did
  nothing until `WKUIDelegate` answered them with a real window.
- **A panel's window is six to one** (`contentAspectRatio`), because the page draws the panel to the
  window's WIDTH and anything taller is black below the instrument. It is a child window of the rack's,
  so it stays above the rack it is played in and travels with it.
  From 2026-12-22 the page opens an instrument's strips in it (`strips.html`), as tall as what is shown: such a window is
  dragged freely and scrolls; only one asked for at six to one keeps that shape. The menu's "Open the Chosen
  Instrument in a Window" asks the page which (`PungRack.chosenDevice`); it had looked for a mark the page no longer had.
- **It has a title bar of its own.** It began with `NSWindowStyleMaskFullSizeContentView` and a
  transparent bar: the close, minimise and zoom buttons then sat on Pung's own logo, and there was
  nothing left to drag the window by (the owner, 2026-11-30). The bar follows the page's own light or
  dark, asked of the page along with the rack.
- **It drives itself**: `PUNG_APP_CHECK=1` walks the menus, the sheet, the panel windows and the page's
  own `window.open`, and prints a line per check; `PUNG_APP_SHOT=<dir>` draws the settings sheet;
  `PUNG_APP_PORT` points it at a Pung other than 7720, which is how it is tried without touching the
  owner's own. It is **not signed with a developer identity**, so macOS asks the first time.

## The device's window

**Since 2026-12-22 a device's window in a host is the page an iPad shows** (`web/strips.html`; the owner: "make sure that
the vst/au versions have the same polish as the ones on ios"): the compartments the player chose, one under the other,
with their bar, the list of all of them, Panel | Sounds, light and dark; VST3 and Audio Unit alike, on a Mac, a PC and
Linux. What a strip sets is the host's own gesture (`?host=1` on the page's stream). The page says its height, the
window keeps those proportions, and everything in it goes with the width (`strips.js`, `hostWindow`; `--s` in
`strips.css`): 82 % of the screen's height at most, then it scrolls. A host's window can count as hidden while it is seen
(Max's always does): nothing there may wait for an animation. The one strip of before (`window.html`) is what stands in
Live's device chain, whose height is Live's: every compartment is in its foot.

**A panel's stream is a WebSocket** (`src/evstream.go`): a browser has six connections for all its pages of one address,
and from the seventh Pung screen in one browser on, screens stayed black and no press on any of them arrived.

What follows is the window's record from before.

The owner's requirements (2026-11-28): the window in a host shows **what the Push's display shows**, moving
as it does there; its elements are **adjusted with the mouse directly**; the window **has the size of the
screen** and **scales**; Shift and Select mean what they mean on the Push; and it is to be best in class.
His word for it: a new hardware interface (a computer in a host), not a second design. Ableton has been
asked for early access to its custom device view, which could one day show a device inside Live's own
device view in place of a window ("The switch", below).

**It is not only a window any more** (2026-11-30). The same panel is shown in the Pung Rack's dock, a
band at the foot of the chains (`docs/PUNG-RACK.md`), so `src/web/window.js` is a thing to MOUNT rather
than a page: `PungWindow.mount({canvas, device, faces, ...})` puts the panel on any canvas with its
stream, its pointer and its keys, and the window page is now the smaller of its two callers (it mounts
itself when it finds its own `#panel`). What is the window's alone is marked `page` in the options: the
host's channel, the page's title, Command and +/- for the size, and the scale it is remembered at. There
is **one drawing of an instrument in Pung**, and anything that draws a second one is a bug.

### How it is built (2026-11-29)

**The window is a Push of its own for one device.** Nothing about the instrument is decided in the window.

- **Pung's own view runs once more, for that device** (`src/winview.go`). It is the code that draws for the
  Push (`surface.go`, `view.go`, `segments.go`, `assign.go`), given the one device in place of Live's
  selection, a place for its frames in place of the Push's display, and a say in how a value is written.
  So a window has every page of every module, the default pages, a panel's segments, the modulation
  screen, notices and the card over a touched control, because the Push has them. **The sound browser is
  in the window too, drawn for a pointer** (`src/sounds_win.go`, from 0.7.1): it is the same browser
  (what it holds, hearing a sound before it is kept, the way back to the one from before), but where the
  Push's hands go through it a level at a time with the jog wheel, a window shows the sources, the banks
  and the sounds side by side and each is pressed where it is. The ways in are Enter (the jog's press), a
  tag over the panel's corner that is there while the pointer is in the window (its arrows step to the
  sound before and after), and a double click on a front panel's picture. The file browser is a view
  with the Push's controls all through it and is **not offered in a window yet**: a file is chosen on
  Pung's page.
- **A window draws when there is something to draw, at once** (0.7.1): what the pointer did and a value
  the host set wake the loop that draws (`surface.wake`; on a Push the loop goes by its 16 ms ticks), and
  the page draws a frame when it arrives, not at its next animation frame, which a host or a computer
  saving energy hands out slowly. Measured in a browser engine against a stand-in, a drag on a control:
  23 ms from the move to the picture before, 8 ms after. **Not measured inside Live**, so the page says
  how it fares (frames and drawings a second, the animation clock's rate, the time from an input to the
  frame that shows it): `GET /api/devices/{n}/window/state`, "page", while a window is open.
- **A frame is sent as the steps that drew it** (`src/oprec.go`). Everything Pung draws goes through a
  handful of routines (a rectangle, a ring segment, a disc, a line, the two text routines, a module's
  screen laid into the frame, a kept layer, three places that touch pixels one by one). Each says what it
  did where its picture is recorded; the pixels are drawn all the same, so a recorded frame is the Push's
  frame. A module's screen that did not change and a layer are named, not sent again; Pung keeps count of
  what a window holds and says what it may forget.
- **The window draws the steps again as vectors** (`web/panel.js`, `replayer`; `web/window.js`), at the
  window's size times the display's density: sharp at every size. Pung's value faces are handed over as
  outlines and advances (`src/winfaces.go`, `GET /api/window/faces`), so a text sits where Pung measured
  it, in the font Pung has. No module code runs in the window.
- **What a pointer or a key does is said to Pung as it is** (a press at a place, a drag, a key:
  `POST /api/devices/{n}/window/input`) and turned there into what the Push's controls would have done.
  Where things are on the screen is the Push's own layout: eight columns, the upper and the lower
  buttons' rows, between them the controls the encoders play; on a front panel its sections where the
  panel says they are, and its controls' row under them.
- **A drag is the host's gesture.** In a host the view hands a value to the window, the window to the
  plugin, and the plugin makes it the host's own (`beginEdit`, `performEdit`, `endEdit`: one automation
  move, one undo). The host then sets it in Pung as it sets any value, and the view keeps its own value
  until that has arrived (`winWrote`). Without a host (the same page in a browser) Pung sets it itself.
- **The window is the screen, and scales.** 960 by 160, at 150 per cent until the player leaves it
  otherwise; the plugin opens it so from its first moment, keeps its proportions between 75 and 200 per
  cent when its corner is dragged, takes Command with + and - for a step, and remembers the size by the
  device's class (`editor_mac.mm`).
- **Motion follows the Push's rule**: pictures move while the device sounds and for a moment after
  (UX-GUIDELINES.md); at rest a window is drawn only when something changes.

### The pointer and the keys

The grammar is the Push's (UX-GUIDELINES.md, "One grammar of gestures"), which has the table. In short:
a drag or the wheel on a control is its encoder (a choice goes one option every stretch of the way, not by
the hand's speed); Shift is Shift (fine; in ASSIGN both ways); Command is Select (in ASSIGN the control
itself); a double click, or Delete held and a click, is Delete and the encoder's touch (the default, or a
route removed); a click on a name over or under the screen is that button; a click on a panel's section is
that segment; the other mouse button or the right arrow is the jog wheel nudged right (one level deeper: a
segment, then ASSIGN for its controls, or ASSIGN for the page's); Escape or the left arrow is one level
back, never out of the device; the wheel elsewhere and the up and down keys are the jog wheel. The
pointer's shape says what is under it (`hit` in the stream).

### How it is held to the Push

- **Every frame**: `TestFrameParity` draws every page of every module of the pack (137), a control
  touched, a notice, a panel's segments, ASSIGN from a segment and from a page, MORE, ROUTES and an LFO's
  settings with Pung's own view, and writes the pixels and the recorded steps of each.
  `scripts/frame-parity.py` replays the steps in WebKit and compares: 2934 frames, all within tolerance
  (mean 0.011 % of pixels more than 32 of 255 apart: edges; a module's screen on a light page keeps the
  dark rim Pung gives a soft edge there). At 2 and 3 times the size the geometry is the grid's.
- **Every control**: `TestWindowEveryControl` drags every control on every page of every module (8777
  controls on 1676 pages) through the window's own input; `TestWindowZones`, `TestWindowInput` and
  `TestWindowFramesAndHits` hold the layout, the grammar and what is sent.
- **With a real pointer**: `scripts/window-check.py <a Pung's address>` drives the page in WebKit with
  real mouse and key input and reads after each gesture what changed in Pung (a drag, Shift, a double
  click, the wheel, a section, ASSIGN and a depth, both ways, the control itself, a source, MORE, a route
  removed, Escape, a page's name, the arrows, three window sizes, a module without a screen file).
- **In the plugin's own web view, with a playing host**: `macos/window-check.py <class> <key>` opens the
  installed plugin's window in the test host, which there runs audio blocks, holds a note and hands the
  plugin's edits to the device as a host does. Seen 2026-11-29 for Braids and for Freeverb: the window
  opens at 1440 x 240 with a picture of 2880 x 480; 31 frames a second arrive while the note sounds; a
  drag of 50 points is heard by the host as "begin, ten values, end" and arrives in Pung through the host
  as 20 detents exactly (0.500 to 0.656).
- **In Live on this Mac**: the Set opens, the device loads with this plugin, audio runs, and what ended
  Pung on 2026-11-28 (a test device made and dropped beside Live's own, then Live gone) leaves it up.
  **Not seen: the window on Live's own screen.** Live does not open a device's window by itself and
  nothing here may press a key or a button in Live. What is left to look at there: that the window opens
  at the screen's size, that its corner can be dragged, and that a drag in it with automation armed
  records one move.

### The switch

If Ableton opens its device view to plugins, the same stream of frames and the same input go there: the
view in Pung does not know where its frames are drawn. What a host draws natively would take the steps
(`oprec.go`) in place of a web view; nothing in a module changes.

### Not built

- The file browser in a window (above); in the sounds' list, a taller list and a search by typing (which
  keys a host lets through to a plug-in's window is not known).
- A control taken where a panel draws it (a section's own knob under the pointer): today a section is
  entered and its controls are in the row under it, as on the Push. A panel would have to say where each
  control is drawn.
- Pung kept running on a Mac without a hand (no supervisor there; an installer's work).

## Audio Units: GarageBand and Logic (built 2026-12-15, released in Pung 0.17.0)

Logic, GarageBand and MainStage take Audio Units and no VST3. Pung's instruments reach them as Audio Units
that are the same plugin underneath: nothing of the device layer is written twice, and a device made through
an Audio Unit is the same device in Pung, with the same window, sounds, modulation and state.

**What it is made of.** Steinberg's VST3 SDK carries a wrapper that presents one VST3 class as an Audio Unit
(`public.sdk/source/vst/auwrapper`), built against Apple's AudioUnitSDK (1.1.0: the last in C++17, which the
wrapper is written in). Pung's plugin is one VST3 with a class per instrument, and the wrapper takes the first
class it finds, so it carries Pung's patch (`macos/au/auwrapper-pung.patch`):

- the class is the one the unit's **type and code** name, read from the wrapper's own Info.plist
  ("Pung Classes": `aumuAlzy` is Braids), read from the file each time, since Pung writes it anew when an
  instrument is installed;
- the plugin and its factory **stay loaded** for the life of the host. A host that opens a unit, closes it and
  opens it again (Apple's validator does) had the wrapper unload a plugin whose threads were still about, and
  the plugin hand out a factory that was gone: a crash at the second open;
- a plugin named by its whole path is taken from there (the wrapper's own test for that never held), and the
  channels an instrument or an effect has are its own, not one list for the whole host.

**Two parts, written by Pung at its start** (`src/audiounit.go`), as it writes the VST3:

| | where | what |
|---|---|---|
| the wrapper, once | `<data>/audiounit/PungAudioUnit.bundle` | `audiounit.so` from beside Pung; its Info.plist says which class each unit is and where `Pung.vst3` stands |
| a component per instrument | `~/Library/Audio/Plug-Ins/Components/Pung <name>.component` | `audiounit-entry.so` (`macos/au/entry.c`, a few kilobytes: it loads the wrapper and hands the call on) and the unit's Info.plist |

Why not one component for everything, and why not the wrapper in each: a host validates an Audio Unit when
its component changes, so a component holds nothing that changes with another instrument or a new Pung; and
the wrapper's Objective-C classes may be in a host only once (a copy in each component was "implemented in
both … may cause mysterious crashes" in Reaper's log with three instruments open).

**A unit's identity is for good.** A project saves a unit's type, its code and the manufacturer `Pung`. The
code is made from the class's identifier (`auCode`), which the Set contract fixed, so it is the same on every
Mac; `TestEveryAudioUnitHasACodeOfItsOwn` holds every module of the registry to a code of its own within its
type, and `TestAnAudioUnitsCodeIsForGood` the codes themselves. Only the contract's classes become Audio
Units. An instrument is `aumu`, an audio effect `aufx`, a MIDI device `aumi` (Logic's MIDI FX slot).
A unit says it is **not sandbox-safe**: it reaches Pung through a socket and shared memory of the player's.

**A Pung that was given a plugin folder of its own writes no Audio Units** (`audioUnitDir`): a check's Pung,
a stand-in or one run by hand must never appear in the player's hosts. `-au-dir` names a folder for a test.

**How it is checked without Logic.** `macos/au/build.sh` (run by `macos/build.sh`) builds both files and
`build/macos/auplay`, a host test of Pung's own (`macos/au/test/auplay.mm`): it makes the unit as a host does,
plays notes into an instrument or a tone through an effect, counts the notes a MIDI effect gives back, then
sets a control, takes the unit's state, closes it, makes a second unit from that state and reads the control.
`macos/au/check.py` runs Apple's validator (`auval`, which Logic and GarageBand run on a unit before they
offer it) and `auplay` over every unit of Pung's the Mac lists.

**What was seen (2026-12-15, the owner's Air, a Pung of its own on port 7743):**

- nine units (Braids, Dexed, OB-Xd, Plaits, Surge XT, Vivace, Freeverb, Arpeggiator Track, Chord Track): each
  validated by `auval`, sounding or giving notes, its control back after a state round trip;
- **Reaper as an Audio Unit host** (7.86, driven by a script): Braids into Freeverb rendered with sound and no
  late block; the project saved and opened again with the control as set; three instruments from three
  components open at once, each window showing its own page, and no word from the Objective-C runtime.

**GarageBand, by the owner's hand (2026-12-15, GarageBand 10.4.15, the same Air and test Pung).** At its
start GarageBand went through all nine units in twelve seconds (each made in Pung and closed again) and
refused none. Braids on a software instrument track: GarageBand asked to lower its security settings for the
unit, as it does for every Audio Unit that is not sandbox-safe, and after the yes the unit played, 29 notes
from Musical Typing arriving in Pung with no late block, and its window showed Pung's page. GarageBand is
sandboxed and hosts the unit in Apple's own process for Audio Units (`AUHostingServiceXPC`), and from there
the unit reaches Pung's socket and shared memory: the one thing that could not be known without it.

A project saved and opened again brought Braids back as it was left (another engine, Timbre at 0.867:
"restored in 4ms" in Pung's log).

**The owner's own Pung on that Air, the same day** (this build put in place of 0.16.1): thirteen components
written at its start, and all thirteen units hold in `check.py`, the three emulators with the player's
firmware among them (Xenia, OsTIrus, JE-8086: validated, sounding, a control back with the state). Two things
the check itself had wrong first: it set a control that has one setting only (Tablor's table selector with no
table but "Init"), so `auplay` now takes the first control whose two ends have different names; and TinySID
is silent in it by design (it plays while a host's transport runs, and the test runs none).

**Not seen: Logic and MainStage** (neither is on that Mac), and in GarageBand not yet: an audio effect and
an emulator. What only Logic can show: a MIDI
device in its MIDI FX slot (GarageBand has no such slot) and its validation with many instruments. **A public
text names a host the day it was seen playing a device: GarageBand may be named, Logic not yet**; the owner
decided on 2026-12-16 that 0.17.0's release note announces them in that wording (GarageBand and Reaper seen,
Logic and MainStage not yet), with the advice to export a project that plays an emulator in real time.

## Installing, and what a player must never do

The rule of `docs/SECURE-LINK.md` holds: nothing after the installer. **Built 2026-11-29**: the Pung
Installer has a second target, "this Mac" (`installer/mac_darwin.go`). On a Mac its first question is where
Pung goes. For this Mac it checks the machine (Apple silicon, macOS 14.4), fetches the Mac's package of the
newest release, checks it against the checksum `release.json` names, unpacks it beside the Pung that is
there, swaps the two, and has Pung install its launch agent (`pung -agent install`). The Pung of before is
back if the new one does not answer within two minutes. It updates the same way, under a playing Set, and
it removes Pung again (program, plugin and agent; sounds and settings stay). Live finds the plugin at its
next start. pung.live's Deployments knows the kind (`KINDS`): a Mac is a deployment like a Push, at
`127.0.0.1`, for the browser on that Mac.

**No Apple identity is needed for what the installer puts down.** macOS holds back what a browser
downloaded and nobody signed; the package is fetched by the installer itself, which marks nothing, and
every program in it is signed ad hoc (Apple silicon runs nothing unsigned). The one thing a browser
downloads is the installer, which a Mac asks about once, as it does for the Push's (the Deployments page
says how). An identity and notarisation would take that question away; it is still the owner's to decide.

### The Push's folders on a Mac

About seventy of the pack's modules name `/data/UserData` in their code: where Pung is
(`/data/UserData/schwung`, `userdata.go`), the player's samples (`/data/UserData/UserLibrary`), folders of
their own. A Push has no such folders either, and Pung makes links there. A Mac cannot have them: its root
is read-only, and making a folder appear there takes an administrator and a restart (what the chain host's own desktop
build asks for). Pung asks nobody. It is linked with a small library (`macos/paths/pungpaths.c`,
`libpungpaths.dylib` beside the program) that stands in front of the C library's calls that take a path;
a path that starts with `/data/UserData` is looked for under `<data>/UserData` instead, and `/dev/shm`
(where the emulators keep the lock by which one runs at a time) under `<data>/UserData/.shm`. macOS binds
the calls of everything loaded later through it, because the library is there when the process starts:
a module's C, its C++ streams and `std::filesystem`, Rust's files. Pung's own Go code goes through it too,
so `userdata.go` and `files.go` make the same links as on a Push, there.

**The names stay Move's.** A module is told, and saves, a sample's path as a Push has it, so a Set made
on one opens on the other where the same sample is in Live's User Library. That library is found where
Live's settings name it (`Library.cfg` of the Live last used: the owner's is not in `~/Music/Ableton`).

**The player's Documents, Desktop and Downloads are answered from Pung's folder too**
(`<data>/UserData/.home/…`). A module compiled for a Mac takes its Mac branches, and Surge XT then lists
`~/Documents/Surge XT` as it starts. macOS guards those three folders: a background program that opens one
is held until the player answers "pung would like to access files in your Documents folder". Under the
launch agent Surge's install test ran out of time waiting for an answer nobody was asked in a way they
would connect with a synth (2026-11-29), while the same test passed in a check started from a terminal,
which macOS treats as another program. No module may make macOS ask that. Live's User Library stays the
player's own where it lies in one of the three: its samples are what Pung is there to read. **And the check
runs its Pung under a launch agent of its own since** (`live.pung.check`): what is tested is what is
installed.

One more thing the library answers, which is not a path: **a new thread's stack**. Linux gives a thread
8 MB unless told otherwise, a Mac 512 KB; Forge keeps a table on a thread's stack and faulted on a Mac the
moment it was loaded ("Thread stack size exceeded"). A thread made without a word about its stack gets
Linux's size in Pung's process.

### Kept running

On a Push a service starts Pung and Pung's own watcher starts it again (`supervisor.go`). On a Mac macOS
does both: a launch agent of the player's (`src/agent_darwin.go`; `pung -agent install | remove | status`),
started at login and again whenever Pung ends, two seconds apart at the least, as an interactive process
(it renders a host's audio and must not be slowed as a background job is). **Measured 2026-11-29**: Pung
ended with `kill -9` under a Braids that was playing in the test host with its window open answered again
0.5 s later; the plugin made its device again, with the value changed a moment before (the state Pung
files while it runs), and the window showed it again by itself.

**In Live itself** (13.0b28, the released 0.6.6 installed by the installer, a Set with a Braids open,
2026-11-29): Pung ended with `kill -9` was another process six seconds later, the device was back with its
blocks running and none late. But the two controls changed a moment before were back at the Set's values:
Pung trusts the states it keeps only while Live is the same process, and it recognised Live by reading
`/proc`, which a Mac has not. `macLive` (`sysread_darwin.go`) answers that on a Mac since 0.6.7 (the
running Live's pid and start, for `keptstate.go`, `classlock.go` and `contractold.go`): the same test then
gave both controls back as changed, and "Take them in" on the Modules page (Plaits installed, Pung
restarted, Live untouched) left the playing device with its edit. The host test had not shown it: a host
that holds no state for a device never asks Pung to choose.

**A device's sound across a restart of Pung, in every host** (2026-12-27; `src/hostproc.go`, `src/keptstate.go`). Pung files each
device's whole state for its next start, for as long as the program the device is in runs. That was Live alone, known by its name:
in REAPER, Bitwig, Logic and every other host a Pung that started anew (an update, a crash) gave a device what its project had
last saved, and what was changed since was gone. The device layer now says which process is at the other end of a device's
connection (`HostSetter`, `macos/patches/core-darwin.patch`; Linux and Windows have it through the same patch), and a state is
filed for that process. A program started again gets its project's own sounds. On a Push the layer is upstream's, which does not
say it, and Live is the only host: as before. Held by `TestStatesAreKeptForEveryHost`; tried in REAPER 7 with Vivace and MrSample
(another preset, a control, another sample after the project was saved; Pung ended and killed; the project opened again).

That last part was a fault before: **a device's window loaded its page once**, with the device's number in
the address, and Pung numbers anew when it starts. A window stayed white until it was closed and opened.
The window now asks the plugin for its page's address twice a second and loads it when it has changed;
with no device it says "Pung is not running. It starts by itself." (the Mac patch of the device layer,
`editor_mac.mm`).

### Who may ask

A Mac's Pung listens on `127.0.0.1` only (a computer is carried into networks that are not its owner's).
A browser is still a way in: any page a player has open can have their browser send a request to an address
on the computer. `src/guard.go` (every Pung's, a Push's too): a request that changes something is taken from
a browser only when the page that sends it is Pung's own or pung.live making a call it may make
(`sitecors.go`); and a Mac's Pung answers only to the computer's own names, so a name pointed at 127.0.0.1
is no way round it (`TestGuard`).

### A Mac's page on the home network (designed 2026-12-01; built otherwise 2026-12-04, released with 0.10.0)

**What was built** (`src/pagehome.go`; the owner, 2026-12-04: "we are already synchronizing ... why do i need a second
switch?"): no switch. Where a Mac or a PC is in an account and at home (the peer port's own test), Pung answers its
page on its home addresses too, but only to a browser pung.live vouches for: one signed in to THAT account arrives
with a ticket the account service signs (`POST /v1/deployments/{id}/page`, the grant's key under `pung-page-v1`, two
minutes, taken once) and is given a cookie for thirty days. A guest on the home network is shown the way to
pung.live; pung.live's own reads stay open, as on a Push. Being let into an account stays a press at the computer
itself (`fromThisMachine`). The place switcher and Deployments open such a page with one press. The design below
is kept as it was written; where it differs, this paragraph holds.

**The need.** A Mac that runs as a service, such as a Mac mini that seeds the pack, is managed through
Screen Sharing every time: its page is on that Mac alone, and pung.live's Deployments page on another
Mac can only say "in step · its page is on that Mac". The owner, seeing exactly that for his mini: agreed
that an option is worth it.

**The design, in one sentence.** A switch on the Mac's own page, off by default and turned on only there:
*Answer my page on the home network too.* With it on, the page is also reachable at the Mac's home address,
but **only while the Mac is at home**, by the same gate the peer port already uses (`homeGate` in
`peerapi.go`, the network known by its range and its router's hardware address in `netid.go`). In a café
the page is on 127.0.0.1 as before. The two listeners are opened and closed with the gate, exactly as the
peer port is.

**What changes, and where.**

- `place_darwin.go`: `listenAddr` stays loopback; a second listener binds the home interface's own address
  (never `0.0.0.0`), opened by the gate while at home and the switch is on.
- `guard.go`: the Mac's own names grow by that address and its `.local` name, so a page served from it is
  Pung's own; a public name pointed at it is still no way in.
- `sitecors.go`: pung.live may call the Mac at that address as it calls a Push; nothing new is opened to
  the site.
- **The claim stays a press at the machine**: today `pressedHere` is simply "on a Mac", because whoever has
  the page open is at it. With the page on the network that is no longer true, so the claim's yes is taken
  only from a request that arrived on the **loopback** listener. Screen Sharing is at the machine; a browser
  on the Air is not. Every other call (switches, installs, sounds, playing) is taken from both listeners,
  which is what a Push's page allows the home network already.
- The site: `KINDS.mac` gets an address like a Push's, "Another Mac" becomes "A Mac on your home network"
  with its address, and the fleet connects it. **No typing where it can be helped**: the other deployments
  already know the Mac's home address from the roster (`peers.go`), so the Deployments page can be handed it
  by the Push or the Air and connect the mini without an address typed. Chrome asks its local-network
  question for it as for a Push; Safari and an iPad need the secure link, as for a Push.
- The installer does not change. The manual's Mac section and the dialog's words do.

**What is given up, said plainly.** With the switch on, anyone on the home network can open that Mac's
page: install and remove instruments, change its switches, play its devices. That is what a Push's page
gives the home network today, and the switch is off until somebody at that Mac turns it on. What is not
given up: being let into an account (loopback only), the peer port's rule, and any reach from outside the
home.

**How it is proven.** A stand-in Mac under a launch agent of its own on this Mac with the switch on,
reached from a browser at its home address and from the Push's roster address; the claim refused from the
network listener and taken from loopback; the listener closed when the router's reading changes
(`netid_test.go` has the way to fake a café). Then the owner's mini, from the Air.

**Size.** About a day for core and the site together. The owner's word of 2026-12-01 (it waits for the Audio Unit
and ships with it in 0.9.0) was overtaken: it shipped in 0.10.0 without a switch (above), and the Audio Unit was
built on 2026-12-15 ("Audio Units", above).

### What the page says on a Mac

Pung tells its page what it runs on (`web.go` writes `data-kind` into the page; `.on-push` and `.on-mac` in
`app.css`). On a Mac: no "Show on Push", no "Follow Live" (that is the Remote Script's, which a Mac has
not), "Load a Pung device in Live" in place of the Push's browser, and an Apply that restarts Pung alone:
**Pung never touches Live on a computer**, it says "restart Live, and they are in its browser"
(`modroutes.go`, `afterStart`).

### How it is tried without touching the real install

A release staged on this Mac (`python3 -m http.server` on a folder with the package, `release.json` and an
`install.json`), the installer started with `PUNG_INSTALL_JSON=<its address> PUNG_INSTALL_HOME=<a short
folder> PUNG_AGENT_LABEL=live.pung.test PUNG_AGENT_LOG=<a file> pung-installer -no-browser -target mac
-listen 127.0.0.1:<port>` and driven through its calls (the scratch `inst.py`). The home must be short: a
socket's path has 104 letters. The plist is written into the real `~/Library/LaunchAgents` under the test
label; the installer's Remove takes it away. Done 2026-11-29: install, three modules from the Mac's pack
installed and heard through the host test, an update under a playing Dexed (back by itself, its changed
algorithm kept), removal (program, plugin and agent gone, data kept).

## The proof, in order

Each step answers one question and has a result that is either there or not. Step 1 costs days; nothing
after it is started before it holds.

| | Question | Done when |
|---|---|---|
| **P1** | Does Live on the Mac take Pung's plugin, with the Push's class ids? | A build of the plugin for the Mac passes Steinberg's validator and Live lists its devices |
| **P2** | Does realtime hold between Live and Pung beside it on an Apple chip? | One module plays in Live at 64, 128 and 256 frames, 44.1 and 48 kHz, for ten minutes without a late block, beside a busy Set |
| **P3** | Does a device saved on the Push open on the Mac? | A rack Pung wrote on the Push, with a sound in it, loads in Live on the Mac and sounds the same |
| **P4** | How many parameters does Live on a computer show, and does a changed bundle get scanned? | Measured, and written into `docs/SET-CONTRACT.md` |
| **P5** | Does a whole Set cross, both ways? | A Set with a Pung device, automation and a mapped Macro, saved on the Push, plays the same on the Mac; saved there, the same on the Push |

P5 needs the contract's new layout and someone at both machines; P1 to P4 need neither.

### What the proof has shown (2026-11-28, the owner's Mac, Live 13.0b27 and then 13.0b28)

Built by `macos/build.sh`: core's plugin with a macOS port (`macos/patches/core-darwin.patch`: shared memory
by `shm_open`, the wake word by `os_sync_wait_on_address`, a time-constraint thread, the bundle's layout and
its signature), Steinberg's validator, and `pungstub` (`macos/cmd/pungstub`), a placeholder service that
answers Live for every class of a Pung: it keeps a device's state, an instrument plays a sine.

- **P1 holds.** With the 104 classes of the owner's Push (its `classes-known.json`) the validator passes
  4,888 tests, none failed. Installed as `~/Library/Audio/Plug-Ins/VST3/Pung.vst3`, Live lists all 104
  (81 instruments, 23 audio effects, vendor Pung); Braids is `device:vst3:instr:e968acf7-…-21ebcda983ed`,
  the Push's id to the letter.
- **Live scans the player's own VST3 folder** (it says so in `PluginScanner.txt`: "(user)"), in a scanner
  process of its own, at start. No administrator is needed to install.
- **A bundle must be signed as it stands.** Live refused the first install: "invalid Info.plist (plist or
  signature have been modified)". The plugin's built-in signature names the description file it was built
  beside. The install step signs the bundle again after writing it (ad hoc here), and remembers which
  source binary it came from, so that an unchanged plugin is not a new one to Live at every start. Live
  rescans a bundle whose size or date changed (its database's `fingerprint`), at its next start.
- **P3, the mechanism.** A rack as Pung writes it for Live's browser (core's `WritePresets`, the same code as
  on the Push) opens in Live on the Mac: "plugin processor successfully loaded: Pung 'Braids' (cid:
  {E968ACF7-…})", "parameter count is 201" (Braids' 197 and the four hidden ones). A rack with a Pung state
  written into it as Pung writes a sound's rack hands that state to the service whole (283 bytes: its
  module and its sound's name read back). Not yet done with a file the Push itself wrote (it was switched
  off), nor with a real module, so nothing has been heard.
- **P2, a first number only.** One placeholder device in Live at 48 kHz and 512 frames: 11,495 blocks in
  two minutes, none late; a service that is restarted is found again by the plugin and the device is made
  again with its state. This is the easy case (a large block, an idle machine, no module). The question
  stays open until a module renders on its own thread at 64 frames beside a busy Set.
- **P4, half.** Live reads all 201 parameters of the class; how many it shows and automates is not measured
  (it needs someone at Live, or its script).
- **Live updated itself** from 13.0b27 to 13.0b28 when it was restarted for the scan. The Push runs 13.0b25:
  the two ends drift apart by themselves, and a Set saved by the newer Live may not open in the older.

### Pung itself on the Mac (the same night)

- **Pung builds and runs on macOS from the same source** (`macos/build.sh`): its bridge to the modules and
  its realtime loop are ported behind compile-time switches (`src/bridge.c`, `src/rtloop.c`: the wake word,
  a time-constraint thread, a lock tried until its deadline where Linux has one that waits, the lock files
  of a forked child found without `/proc`). Everything Push-only fails softly, as it does on a stand-in:
  no ALSA, no Push surface, no Remote Script, no `/data`. The Push's build and its tests are unchanged.
- **The chain host and the first modules are built for the Mac** (`macos/build-modules.sh`): the chain
  host from its source's branch `worktree-vst`, Freeverb, the arpeggiator, Chord, the line input, Pung's MIDI sink,
  and Braids from the source the Push's build uses. A Mach-O library keeps the name `dsp.so`.
- **A real module sounds.** Through a host test (`playtest`, core's, built for the Mac): Braids at a peak of
  0.31 with every block sounding, Freeverb passing its tone, the arpeggiator 15 notes in and 20 out;
  Steinberg's validator passes on Pung's own devices (188 tests). **And in Live**: with the Mac-built Pung
  behind the Braids device that was open in Live, a chord played from Pung's interface peaked at -12.9 dB at
  the device, no block late (48 kHz, 512 frames; the Mac's output muted meanwhile).
- **A device at the host's rate** (`src/ratebridge.c`, in the shared loop; on a Push, at 44.1 kHz, it does
  nothing): the module renders its share of frames at 44.1 kHz and a windowed sinc of 32 points makes the
  host's of them; an effect's input goes the other way first. The plugin says the host's rate when it makes
  the device and when it changes, and tells the host the delay, which follows from rate and kind alone
  (17 frames for an instrument at 48 kHz, 42 for an effect). Tested (`TestRateBridge…`): 440 Hz stays
  440 Hz at five rates and five block sizes, at its level; 21 kHz taken down to 32 kHz is 40 dB down; an
  effect's round trip arrives after exactly the delay told. Measured through the whole chain with Braids
  holding A4: 440.18 Hz at 44.1 kHz, 440.09 at 48 kHz (blocks of 512 and of 64) and at 88.2 kHz, 439.72 at
  96 kHz (the measurement's own resolution).
- **A device has a window** (ambition 2, in Live on the Mac): the plugin's window is a web view
  (`editor_mac.mm`) on Pung's own page for that device (`?embed=1&device=<its id>`: the device alone, no bar,
  no list). It shows what the page shows on a Push's side: the front panel as the Push draws it, the encoder
  row, the pages, the sound browser. Opened by a test host that photographs it (`viewtest`), with Braids
  and with Freeverb; not yet opened in Live by hand. Still to come: the encoders and buttons of the Push
  under the screen, to turn with the mouse (today the page's sliders do that work), and "Show on Push"
  taken off where there is no Push.
- **P2: good numbers, not the last word.** Braids held for a minute at 48 kHz in blocks of 64 frames (1.3 ms
  each), the plugin's own count of blocks it gave up on: **none late in 25,618 blocks on an idle Mac, none in
  19,679 beside eight busy loops** (one a core), a block taking Pung at most 0.17 ms. Handing a block over
  and back takes about 50 microseconds. The host test that plays those blocks is an ordinary program and
  was itself held up by the busy loops (its own worst wait was 18 ms), so it says what Pung does, not what
  Live's audio thread sees. Still to do: the same count in Live at 64 frames beside a busy Set; and two
  things known to be weaker than on the Push, to be taken up if that count is not zero: a device's thread
  does not join the audio hardware's workgroup, and the lock it shares with Pung's other threads has no
  priority inheritance on a Mac.
- **The class file stands beside the bundle** (`Pung.classes.json` in the VST3 folder): written into a signed
  bundle it breaks the seal ("a sealed resource is missing or invalid").
- **The chain host's source has a desktop branch of its own** (`worktree-vst`, `desktop/`, its author's,
  September 2026):
  the chain host as one VST3 and AU plugin for Live (JUCE), one chain an instance, 512 macros bound to the
  loaded module's parameters, a rate bridge, a script that builds modules for the Mac, and Move's folders
  made to exist on a Mac by a system setting that needs an administrator. It is another shape than Pung's
  (no device a module, no fixed parameter order, no Set that crosses), but its module builds and its
  findings are directly useful, and its author should hear of this work early.
- **In Live with the new plugin** (after Live was closed and started again): the device says "host_rate
  48000" to Pung, Live reads 49 parameters (Braids' 45 beside two MIDI effects, and the four hidden ones), a
  chord sounds at the device at -12.8 dB, no block late.
- **Closing Live on the Mac without anyone at it.** Asked to quit with unsaved changes, Live asks about
  saving and stays; a key press cannot be sent to it (macOS wants the owner's permission for that). Ended as
  a process, Live asks at its next start whether to recover the Set. With the owner's word that the Set may
  go: end the process, then move `BaseFiles`, `Undo`, `Undo.lock`, `CrashRecoveryInfo.cfg` and
  `CrashDetection.cfg` out of `~/Library/Preferences/Ableton/Live <ver>/` (into its `Crash` folder, kept).
  Live then starts as after a clean exit.

Left on the Mac by the proof: `~/Library/Audio/Plug-Ins/VST3/Pung.vst3` and `Pung.classes.json` beside it,
`~/Library/Application Support/Pung/` (Pung's data, the socket), Pung running from `build/macos/dist`
(its page on 127.0.0.1:7733). Live is closed; two folders `set-aside-…` in its `Crash` folder hold the test
Sets' recovery data and can be deleted. Stopping Pung and removing the
bundle and the class file undoes it; Live then lists no Pung device.

## The pack on a Mac (released with 0.6.6, 2026-11-29)

`macos/build-pack.py` builds the pack's modules for an Apple-silicon Mac from the very recipes the Push
builds use (the recipe's Linux folders pointed at the checkout, GNU's compilers stood in for by Apple's
clang). What Linux has and a Mac has not is in `macos/compat/`, a header put in front of every C file:
thread priorities and pinning (a thread that asks for a realtime policy gets the Mac's highest ordinary
class), a file's times by their Linux names, and, since the emulators were brought over, memory with a
descriptor and no name (`memfd_create`), semaphores a module makes itself (macOS has none: here a count
waited on with the system's wait-on-address calls, which reach across processes), a process that ends with
its parent (`prctl`), and a few calls for starting a process. Nothing of a module's source code is changed. Two
of Pung's own sources were spelled so that clang reads them too (one line of the Waldorf engine; a Mac
branch in Vivace's build, which uses JUCE's own Mac files), and one file is derived for the build: Frodhes's
coroutine switch, which its Push recipe (x86-64) never needed.

**A module goes into the Mac's pack only when it was played** (`macos/check-pack.py`): as a device of
Pung's plugin in a host (core's `playtest`), through a Pung that has every module, and then with an older
device of it kept while two more come and go, freed memory scribbled over. **And when it is what it is on a
Push** (`macos/parity-with-push.py`): the same host test, built for Linux from the same source, runs on the
Push against the Push's own Pung, and the two answers are compared.

Of the 132 modules of the 0.6.6 pack, on the owner's Mac:

| | |
|---|---|
| Built | 123 |
| In the Mac's pack | **116** |
| of those, compared with the Push and the same | 85: 73 sound at the Push's level or give notes as there (Braids 0.267 on both, Frodhes 0.210, Vavra 0.305 with the same sounds beside it; Beat Bank 12 notes on both, Euclidrum 23, Genera 10), 12 are silent on both (samplers and drum machines without a sample) |
| of those, heard on the Mac alone (not installed on the owner's Push) | 31 |
| Ended Pung under the come-and-go test | none of the 116 |
| Built, and left out | 7: Osirus (it starts its emulator by forking Pung's own process, which ends Pung on a Mac; OsTIrus, whose engine is a program of its own, is in), Smack In and Work In (they play the line input, which a Mac's Pung has not), and AirPlay, Radio Garden, StreamRTSP and Webstream (they reach for the network, which this Mac does not give a new program: not played, so not shipped) |
| Not built | 9: three need Rust (Schimera, Model-72, the Multisampler), two zig (Bizar, Quark), Helm and Vial are built on JUCE's Linux half, Chiptune wants `objcopy`, Fork an assembler directive |

**The emulators run.** Nodal Red 2X, OsTIrus, Vavra, Xenia and JE-8086 start their engines (processes of
their own, sharing memory with the module), take their firmware and sound, with no block late and no
underrun in the engine (Nodal Red: a block in 0.18 ms; OsTIrus 0.25 ms). Mini-JV plays too. The firmware is
the player's, added on the Mac's Modules page as on a Push; for the check the owner's was linked in from a
scratch folder (`--roms`) and taken out again.

**What the comparison caught**, which a load test and a listen on the Mac alone had not: Frodhes was silent
on the Mac (the missing coroutine switch); Vavra was ten times quieter (the Push's had its player's sounds
beside the firmware and started on another sound: with the same sounds, the same level to three places);
and five sequencers "gave no notes" on the Mac, which was the check's fault, not theirs: a MIDI device's
notes leave through Pung's built-in MIDI sink, and the check's module tree had no built-ins. And the other
way round: the Push "gave no notes" for five sequencers the script itself had removed there an hour before,
because a removed module's class stays in the class file. A comparison is only as good as both sides being
what one thinks they are.

## Decisions for the owner

1. **The contract's layout** (`docs/SET-CONTRACT.md`): the go for the one that fits Live's 127. Nothing of
   ambition 1 can be finished without it.
2. **Whose the plugin is.** Today it is Push Hack's, for Linux. For the Mac either the changes go upstream
   (one plugin for everybody, on their schedule), or Pung carries its own (what the independence from Push
   Hack asks for anyway). Recommended: Pung's own, kept source-compatible, offered upstream.
3. **An Apple Developer identity**, when others are to install it.
4. **Intel Macs**: left out unless asked for.

## Not in this design

Windows (the same shape, other system calls); other hosts than Live; accounts.

## How a Set gets from a Push to the Mac

By Live's own way (the owner, 2026-11-28): a Push that Live on the computer can see has an entry in Live's
browser, with its Sets, and a Set is dragged from there into Live. Live copies the Set and what it
collected. Pung moves no Set file and never reads one. What Pung must make true is what the Set finds when
it opens: the same devices under the same ids (holds), every parameter at its number (the Set contract,
`docs/SET-CONTRACT.md`), a state that means the same, and the modules, sounds and samples the devices name,
present on the Mac. **Seen once, 2026-11-28**, with the Set's file copied from the Push's disk (the file Live's own way moves): a
contract Braids with the Arpeggiator, a hand-set Attack and three automations opened in Live on this Mac
under the same identity, at the same numbers, with its state as saved (`docs/SET-CONTRACT.md`, "A Set crossed").
Not seen: the drag from Push's entry in Live's browser itself, and the automation playing here.

## An instrument that sends notes

A module may say `"notes_out": true` in its `module.json` capabilities (`src/notesout.go`). Its device then has an event
output beside its audio in every VST3 host, and what the module sends with `midi_send_external` (its sequencer's or
arpeggiator's notes) goes out there, on the channels it was sent on, at the start of the block it was made in. Every other
instrument's class is written exactly as before: an output added to one would make it another device in the Sets it is saved
in. The word an older module may carry, `midi_out`, means nothing here. The Audio Unit and a Push's plugin (core's own
build, which has no such field) send nothing yet; the Rack has nowhere to send them.

## While the host renders a file

A block has a deadline only while somebody listens. When a host renders (VST3's offline mode) the plugin waits for a block as
long as it takes, up to ten seconds, and Pung waits for a device that is held; until 2026-12-26 both gave up after half a
block, as when playing, and each block given up on was a hole in the exported file (measured with Pung halted for 50 ms eight
times: 268 blocks of silence before, none now). A module that says `"knows_offline": true` in its capabilities is told:
`offline` is set to 1, and to 0 when it plays again (`src/notesout.go`, `rtloop.c`). A Push's plugin is core's own build and
does not have this yet.
